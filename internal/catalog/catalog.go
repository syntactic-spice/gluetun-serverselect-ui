// Package catalog reads Gluetun's server lists without exposing their IP
// addresses or WireGuard configuration to clients.
package catalog

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Extracted from https://github.com/qdm12/gluetun/blob/v3.41.4-rc2/internal/storage/servers.json
// Only protocol, selection metadata and IPs are retained. The MIT license
// is included in both the compressed archive and LICENSE.servers.
//
//go:embed servers.zip
var bundled []byte

//go:embed mock.json
var sample []byte

type Server struct {
	ID          string   `json:"id"`
	Country     string   `json:"country"`
	Region      string   `json:"region"`
	City        string   `json:"city"`
	Hostname    string   `json:"hostname"`
	Name        string   `json:"name,omitempty"`
	Number      uint16   `json:"number,omitempty"`
	ISP         string   `json:"isp,omitempty"`
	Categories  []string `json:"categories,omitempty"`
	Free        bool     `json:"free,omitempty"`
	Owned       bool     `json:"owned,omitempty"`
	Stream      bool     `json:"stream,omitempty"`
	PortForward bool     `json:"port_forward,omitempty"`
	SecureCore  bool     `json:"secure_core,omitempty"`
	Tor         bool     `json:"tor,omitempty"`
	MultiHop    bool     `json:"multihop,omitempty"`
	Premium     bool     `json:"premium,omitempty"`
	Dedicated   bool     `json:"dedicated,omitempty"`
	addr        netip.Addr
	mockMS      int
}

type list struct {
	Servers []struct {
		Server
		VPN        string
		TCP, UDP   bool
		ServerName string `json:"server_name"`
		IPs        []string
		MockMS     int
		key        string
	}
}

// Load prefers per-provider files to the older combined database. A missing
// provider falls back to bundled data. Corrupt local files surface an error
// so a caller can keep its last good snapshot rather than silently replacing it.
func Load(path, provider, protocol string, mock bool, transport ...string) ([]Server, string, error) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	protocol = strings.ToLower(strings.TrimSpace(protocol))
	if provider == "pia" {
		provider = "private internet access"
	}
	if provider == "" || strings.ContainsAny(provider, "/\\") || protocol == "" {
		return nil, "", errors.New("VPN provider and protocol are required")
	}
	if provider == "custom" {
		return []Server{}, "None", nil
	}
	network := ""
	if protocol == "openvpn" && len(transport) > 0 {
		network = strings.ToLower(transport[0])
		if network != "" && network != "tcp" && network != "udp" {
			return nil, "", errors.New("invalid OpenVPN transport")
		}
	}
	data, source, err := read(path, provider, mock)
	if err != nil {
		return nil, source, err
	}
	var group list
	if err := json.Unmarshal(data, &group); err != nil {
		return nil, source, fmt.Errorf("invalid %s catalog: %w", source, err)
	}
	// Preserve existing favorites when the location and hostname already
	// identify a server. Some providers share both between named servers
	// with different features, so distinguish those before deduplication.
	type identity struct {
		name   string
		number uint16
	}
	first := make(map[string]identity)
	shared := make(map[string]bool)
	for i := range group.Servers {
		entry := &group.Servers[i]
		if !strings.EqualFold(entry.VPN, protocol) || (entry.Hostname == "" && entry.City == "") ||
			(network == "tcp" && !entry.TCP) || (network == "udp" && !entry.UDP) {
			continue
		}
		entry.Name = entry.ServerName
		key := strings.Join([]string{provider, protocol, entry.Country, entry.Region, entry.City, entry.Hostname}, "\x00")
		id := identity{entry.Name, entry.Number}
		if previous, ok := first[key]; ok && previous != id {
			shared[key] = true
		}
		first[key] = id
		entry.key = key
	}
	unique := make(map[string]Server)
	for _, entry := range group.Servers {
		key := entry.key
		if key == "" {
			continue
		}
		if shared[key] {
			key += fmt.Sprintf("\x00%s\x00%d", entry.Name, entry.Number)
		}
		sum := sha256.Sum256([]byte(key))
		id := fmt.Sprintf("%x", sum[:12])
		if prev, ok := unique[id]; ok && prev.addr.IsValid() {
			continue
		}
		server := entry.Server
		server.ID = id
		if mock {
			server.mockMS = entry.MockMS
		} else {
			for _, raw := range entry.IPs {
				if addr, err := netip.ParseAddr(raw); err == nil && public(addr.Unmap()) {
					server.addr = addr.Unmap()
					break
				}
			}
		}
		unique[id] = server
	}
	if len(unique) == 0 {
		return nil, source, fmt.Errorf("no %s servers found for %s", protocol, provider)
	}
	servers := make([]Server, 0, len(unique))
	for _, server := range unique {
		servers = append(servers, server)
	}
	sort.Slice(servers, func(i, j int) bool {
		a, b := servers[i], servers[j]
		if a.Country != b.Country {
			return a.Country < b.Country
		}
		if a.Region != b.Region {
			return a.Region < b.Region
		}
		if a.City != b.City {
			return a.City < b.City
		}
		if a.Hostname != b.Hostname {
			return a.Hostname < b.Hostname
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.Number < b.Number
	})
	return servers, source, nil
}

func read(path, provider string, mock bool) ([]byte, string, error) {
	if mock {
		return sample, "Mock", nil
	}
	if path == "" {
		return fallback(provider)
	}
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return fallback(provider)
	}
	if err != nil {
		return nil, "Gluetun", err
	}
	name := provider + ".json"
	if !info.IsDir() {
		data, err := os.ReadFile(path)
		if filepath.Base(path) == name || err != nil {
			return data, "Gluetun", err
		}
		return extract(data, provider)
	}
	// Opening relative to the mounted root prevents symlinks from
	// redirecting reads outside the catalog.
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, "Gluetun", err
	}
	defer root.Close()
	for _, file := range []string{filepath.Join("servers", name), name, "servers.json"} {
		data, err := root.ReadFile(file)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, "Gluetun", err
		}
		if file == "servers.json" {
			return extract(data, provider)
		}
		return data, "Gluetun", nil
	}
	return fallback(provider)
}

func extract(data []byte, provider string) ([]byte, string, error) {
	var providers map[string]json.RawMessage
	if err := json.Unmarshal(data, &providers); err != nil {
		return nil, "Gluetun", fmt.Errorf("invalid servers.json: %w", err)
	}
	if group, ok := providers[provider]; ok {
		return group, "Gluetun", nil
	}
	return fallback(provider)
}

func fallback(provider string) ([]byte, string, error) {
	archive, err := zip.NewReader(bytes.NewReader(bundled), int64(len(bundled)))
	if err != nil {
		return nil, "Bundled", err
	}
	data, err := fs.ReadFile(archive, provider+".json")
	if errors.Is(err, fs.ErrNotExist) {
		return nil, "Bundled", fmt.Errorf("no catalog available for %s", provider)
	}
	return data, "Bundled", err
}

// Do not open sockets to private, local or shared address ranges. Use a
// numeric address from the catalog only, never a hostname from an API call.
var sharedRange = netip.MustParsePrefix("100.64.0.0/10")

func public(ip netip.Addr) bool {
	return ip.Zone() == "" && ip.IsGlobalUnicast() && !ip.IsPrivate() && !sharedRange.Contains(ip)
}

const (
	probeSamples  = 3
	sampleTimeout = 2 * time.Second
	ProbeTimeout  = probeSamples * sampleTimeout
)

// ProbeGroup represents one set of latency samples, even if several selectable
// servers share its endpoint. Addresses never leave the catalog package.
type ProbeGroup struct {
	server Server
	IDs    []string
}

func GroupEndpoints(servers []Server) (groups []ProbeGroup, unavailable []string) {
	byIP := make(map[netip.Addr]int)
	for _, s := range servers {
		if s.addr.IsValid() {
			if i, found := byIP[s.addr]; found {
				groups[i].IDs = append(groups[i].IDs, s.ID)
				continue
			}
			byIP[s.addr] = len(groups)
		} else if s.mockMS <= 0 {
			unavailable = append(unavailable, s.ID)
			continue
		}
		groups = append(groups, ProbeGroup{server: s, IDs: []string{s.ID}})
	}
	return groups, unavailable
}

// Probe reports completed results as they arrive. Cancellation must not turn
// untested servers into cached failures.
func Probe(ctx context.Context, groups []ProbeGroup, concurrency int, report func([]string, int)) {
	probe(ctx, groups, concurrency, measure, report)
}

func probe(ctx context.Context, groups []ProbeGroup, concurrency int, measure func(context.Context, Server) int, report func([]string, int)) {
	jobs := make(chan ProbeGroup)
	var wg sync.WaitGroup
	for range min(len(groups), max(1, min(concurrency, 32))) {
		wg.Go(func() {
			for job := range jobs {
				if ctx.Err() != nil {
					return
				}
				ms := medianLatency(ctx, job.server, measure)
				if ctx.Err() == nil {
					report(job.IDs, ms)
				}
			}
		})
	}
	defer wg.Wait()
	defer close(jobs)
	for _, job := range groups {
		select {
		case <-ctx.Done():
			return
		case jobs <- job:
		}
	}
}

// Sample sequentially within each worker to keep the configured connection
// limit independent of the number of samples. Ignore failed handshakes.
func medianLatency(ctx context.Context, s Server, sample func(context.Context, Server) int) int {
	var samples [probeSamples]int
	n := 0
	for range probeSamples {
		if ctx.Err() != nil {
			return -1
		}
		if ms := sample(ctx, s); ms >= 0 {
			samples[n] = ms
			n++
		}
	}
	if n == 0 {
		return -1
	}
	sort.Ints(samples[:n])
	return (samples[(n-1)/2] + samples[n/2] + 1) / 2
}

func measure(ctx context.Context, s Server) int {
	if s.mockMS > 0 {
		return s.mockMS
	}
	if !s.addr.IsValid() {
		return -1
	}
	dialer := net.Dialer{Timeout: sampleTimeout}
	start := time.Now()
	conn, err := dialer.DialContext(ctx, "tcp", netip.AddrPortFrom(s.addr, 443).String())
	if err != nil {
		return -1
	}
	elapsed := time.Since(start)
	conn.Close()
	return max(1, int(elapsed.Milliseconds()))
}
