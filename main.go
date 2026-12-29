package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"serverselect/internal/vpn"
)

func env(name, fallback string) string {
	if s := os.Getenv(name); s != "" {
		return s
	}
	return fallback
}

func secret(name string) string {
	if path := os.Getenv(name + "_FILE"); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			log.Fatalf("cannot read %s_FILE", name)
		}
		return strings.TrimRight(string(b), "\r\n")
	}
	return os.Getenv(name)
}

type authConfig struct {
	mode, password string
	proxies        []netip.Prefix
}

func (a authConfig) authorized(r *http.Request) bool {
	switch a.mode {
	case "none":
		return true
	case "basic":
		user, pw, ok := r.BasicAuth()
		given, want := sha256.Sum256([]byte(pw)), sha256.Sum256([]byte(a.password))
		return ok && user == "admin" && a.password != "" && subtle.ConstantTimeCompare(given[:], want[:]) == 1
	case "forward":
		addr, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || strings.TrimSpace(r.Header.Get("X-Forwarded-User")) == "" {
			return false
		}
		for _, p := range a.proxies {
			if p.Contains(addr.Addr().Unmap()) {
				return true
			}
		}
	}
	return false
}

func (a authConfig) protect(next http.Handler) http.Handler {
	safe := http.NewCrossOriginProtection().Handler(next)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-store")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if !a.authorized(r) {
			if a.mode == "basic" {
				h.Set("WWW-Authenticate", `Basic realm="Gluetun ServerSelect", charset="UTF-8"`)
			}
			http.Error(w, "Authentication required", http.StatusUnauthorized)
			return
		}
		safe.ServeHTTP(w, r)
	})
}

func main() {
	mock, err := strconv.ParseBool(env("MOCK", "false"))
	if err != nil {
		log.Fatal("invalid MOCK")
	}
	auth := authConfig{mode: env("AUTH_MODE", "basic"), password: secret("UI_PASSWORD")}
	switch auth.mode {
	case "basic":
		if auth.password == "" {
			log.Fatal("set UI_PASSWORD or UI_PASSWORD_FILE")
		}
	case "forward":
		for _, raw := range strings.Split(os.Getenv("TRUSTED_PROXIES"), ",") {
			p, err := netip.ParsePrefix(strings.TrimSpace(raw))
			if err != nil || p.Bits() == 0 {
				log.Fatal("set TRUSTED_PROXIES to specific proxy CIDRs")
			}
			auth.proxies = append(auth.proxies, p)
		}
	case "none":
	default:
		log.Fatal("AUTH_MODE must be basic, forward or none")
	}
	endpoint := env("GLUETUN_URL", "http://gluetun:8000")
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		log.Fatal("invalid GLUETUN_URL")
	}
	key := secret("GLUETUN_API_KEY")
	if key == "" && !mock {
		log.Fatal("set GLUETUN_API_KEY or GLUETUN_API_KEY_FILE")
	}
	concurrency, err := strconv.Atoi(env("PROBE_CONCURRENCY", "16"))
	if err != nil || concurrency < 1 || concurrency > 32 {
		log.Fatal("PROBE_CONCURRENCY must be 1 to 32")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	app, err := newApp(vpn.New(endpoint, key, mock), env("DATA_DIR", "data"), env("SERVERS_PATH", "/gluetun"), mock, auth.mode, concurrency)
	if err != nil {
		log.Fatal(err)
	}
	app.state.InstanceLabel = strings.TrimSpace(os.Getenv("INSTANCE_LABEL"))
	app.state.InstanceTheme = strings.TrimSpace(os.Getenv("INSTANCE_THEME"))
	app.probeContext = ctx
	go app.poll(ctx)
	server := http.Server{Addr: env("LISTEN_ADDR", ":8090"), Handler: auth.protect(app.routes()), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, IdleTimeout: 90 * time.Second, BaseContext: func(net.Listener) context.Context { return ctx }}
	go func() {
		<-ctx.Done()
		deadline, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(deadline)
	}()
	log.Printf("Gluetun ServerSelect listening on %s (mock=%t)", server.Addr, mock)
	if err := server.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(fmt.Errorf("listen: %w", err))
	}
	app.jobs.Wait()
}
