package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"serverselect/internal/vpn"
)

func demo(t *testing.T, dir string) *application {
	t.Helper()
	a, err := newApp(vpn.New("", "", true), dir, "", true, "none", 4)
	if err != nil {
		t.Fatal(err)
	}
	a.syncStatus(context.Background())
	a.jobs.Wait()
	return a
}

func post(t *testing.T, a *application, data string, code int) {
	t.Helper()
	r := httptest.NewRequest("POST", "/api/action", strings.NewReader(data))
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	a.routes().ServeHTTP(w, r)
	if w.Code != code {
		t.Fatalf("%d: %s", w.Code, w.Body)
	}
	a.jobs.Wait()
}

func TestWorkflow(t *testing.T) {
	dir := t.TempDir()
	a := demo(t, dir)
	if len(a.servers) < 2 {
		t.Fatal("empty mock list")
	}
	target := a.servers[0]
	post(t, a, `{"action":"switch","id":"unlisted"}`, 400)
	post(t, a, `{"action":"probe","ids":["127.0.0.1"]}`, 400)
	post(t, a, fmt.Sprintf(`{"action":"probe","ids":[%q]}`, target.ID), 202)
	if _, ok := a.state.Latency[target.ID]; !ok {
		t.Fatal("missing probe")
	}
	post(t, a, fmt.Sprintf(`{"action":"favorite","id":%q}`, target.ID), 200)
	post(t, a, fmt.Sprintf(`{"action":"switch","id":%q}`, target.ID), 202)
	post(t, a, `{"action":"disconnect"}`, 202)
	if a.state.Status.Healthy || a.state.Since != "" {
		t.Fatal("disconnected status")
	}
	post(t, a, `{"action":"connect"}`, 202)
	post(t, a, `{"action":"settings","restoreOnStartup":true}`, 200)
	b := demo(t, dir)
	if b.state.Status.Hostname != target.Hostname || b.state.Favorites[0] != target.ID || b.state.Recent[0] != target.ID || !b.state.Status.Healthy {
		t.Fatalf("not restored: %+v", b.state)
	}
	data, _ := b.snapshot()
	if !json.Valid(data) || strings.Contains(string(data), "private_key") {
		t.Fatal("bad snapshot")
	}
	post(t, b, `{"action":"random","region":"Netherlands"}`, 202)
	if b.state.Status.Region != "Netherlands" {
		t.Fatal("wrong region")
	}
}

func TestAccess(t *testing.T) {
	for _, tt := range []struct {
		mode, peer, origin string
		authenticated      bool
		want               int
	}{
		{"basic", "192.0.2.1:123", "", false, 401},
		{"basic", "192.0.2.1:123", "", true, 204},
		{"forward", "192.0.2.1:123", "", true, 401},
		{"forward", "192.0.2.2:123", "", false, 401},
		{"forward", "192.0.2.2:123", "", true, 204},
		{"none", "192.0.2.1:123", "https://evil.example", false, 403},
		{"none", "192.0.2.1:123", "", false, 204},
	} {
		a := authConfig{tt.mode, "secret", []netip.Prefix{netip.MustParsePrefix("192.0.2.2/32")}}
		w := httptest.NewRecorder()
		r := httptest.NewRequest("POST", "http://ui.example/api/action", nil)
		r.RemoteAddr = tt.peer
		if tt.authenticated {
			r.SetBasicAuth("admin", "secret")
			r.Header.Set("X-Forwarded-User", "someone")
		}
		if tt.origin != "" {
			r.Header.Set("Origin", tt.origin)
		}
		a.protect(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(204) })).ServeHTTP(w, r)
		if w.Code != tt.want {
			t.Errorf("%+v got %d", tt, w.Code)
		}
	}
}

func TestRejectCorruptState(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := newApp(nil, dir, "", true, "none", 1); err == nil {
		t.Fatal("accepted corrupt state")
	}
}

type timedOutControl struct {
	controller
	status vpn.Status
}

func (c *timedOutControl) Control(context.Context, string) error {
	return fmt.Errorf("%w: %w", vpn.ErrStartupTimeout, context.DeadlineExceeded)
}

func (c *timedOutControl) Status(context.Context) (vpn.Status, error) {
	return c.status, nil
}

func TestLateConnectionClearsOnlyStartupTimeout(t *testing.T) {
	for _, action := range []string{"connect", "reconnect", "refresh"} {
		t.Run(action, func(t *testing.T) {
			a := demo(t, t.TempDir())
			healthy := a.state.Status
			c := &timedOutControl{controller: a.client, status: healthy}
			a.client = c
			c.status.State, c.status.IP, c.status.Healthy = "connecting", "", false
			post(t, a, fmt.Sprintf(`{"action":%q}`, action), 202)
			if a.state.Error == "" {
				t.Fatal("missing timeout during startup")
			}
			c.status = healthy
			a.syncStatus(t.Context())
			if (a.state.Error != "") != (action == "refresh") {
				t.Fatalf("wrong banner after recovery: %q", a.state.Error)
			}
			for _, event := range a.state.History {
				if strings.HasPrefix(event.Message, action+" failed:") {
					return
				}
			}
			t.Fatal("failure missing from activity")
		})
	}
}

func TestInstanceLabelOverride(t *testing.T) {
	dir := t.TempDir()
	a := demo(t, dir)
	a.state.InstanceLabel = "Default"
	post(t, a, `{"action":"settings","restoreOnStartup":true}`, 200)
	post(t, a, `{"action":"settings","labelOverride":"  Home & Office  "}`, 200)
	b := demo(t, dir)
	if b.state.LabelOverride != "Home & Office" || !b.state.RestoreOnStartup || b.state.InstanceLabel != "" {
		t.Fatal("expected only the override and startup preference to persist")
	}
	post(t, b, `{"action":"settings","labelOverride":"one\ntwo"}`, 400)
	post(t, b, fmt.Sprintf(`{"action":"settings","labelOverride":%q}`, strings.Repeat("a", 65)), 400)
	b.file = dir
	post(t, b, `{"action":"settings","labelOverride":"New"}`, 500)
	if b.state.LabelOverride != "Home & Office" {
		t.Fatal("failed save changed label")
	}
	post(t, a, `{"action":"settings","labelOverride":"   "}`, 200)
	if a.state.InstanceLabel != "Default" || demo(t, dir).state.LabelOverride != "" {
		t.Fatal("clearing the override should restore the configured default")
	}
}

func TestInstanceAppearance(t *testing.T) {
	dir := t.TempDir()
	a := demo(t, dir)
	a.state.InstanceTheme = "Midnight"
	post(t, a, `{"action":"settings","themeOverride":"Orchid"}`, 200)
	post(t, a, `{"action":"settings","themeMode":"system"}`, 200)
	post(t, a, `{"action":"settings","labelOverride":"Home"}`, 200)
	b := demo(t, dir)
	if b.state.ThemeOverride != "Orchid" || b.state.ThemeMode != "system" || b.state.InstanceTheme != "" {
		t.Fatal("saved palette and mode should survive restart independently of the configured default")
	}
	c := demo(t, t.TempDir())
	if c.state.ThemeOverride != "" || c.state.ThemeMode != "" {
		t.Fatal("another instance inherited preferences")
	}
	post(t, b, `{"action":"settings","themeOverride":"Unknown"}`, 400)
	post(t, b, `{"action":"settings","themeOverride":"Ember","themeMode":"invalid"}`, 400)
	if b.state.ThemeOverride != "Orchid" {
		t.Fatal("invalid request changed palette")
	}
	b.file = dir
	post(t, b, `{"action":"settings","themeOverride":"Ember","themeMode":"light"}`, 500)
	if b.state.ThemeOverride != "Orchid" || b.state.ThemeMode != "system" {
		t.Fatal("failed save changed appearance")
	}
	post(t, a, `{"action":"settings","themeOverride":""}`, 200)
	s := demo(t, dir).state
	if s.ThemeOverride != "" || s.ThemeMode != "system" || s.LabelOverride != "Home" || a.state.InstanceTheme != "Midnight" {
		t.Fatal("reset should clear only the palette override")
	}
}
