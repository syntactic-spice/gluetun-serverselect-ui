package catalog

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCatalogFormats(t *testing.T) {
	root := t.TempDir()
	provider := `{"version":2,"servers":[
 {"vpn":"wireguard","city":"Amsterdam","region":"Netherlands","hostname":"nl.example","ips":["127.0.0.1"]},
 {"vpn":"wireguard","city":"Amsterdam","region":"Netherlands","hostname":"nl.example","ips":["::ffff:10.0.0.1","1.1.1.1"]},
 {"vpn":"openvpn","hostname":"other.example","ips":["1.0.0.1"]}]}`
	write := func(path, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var id string
	check := func(path string) {
		t.Helper()
		got, source, err := Load(path, "Windscribe", "WireGuard", false)
		if err != nil || source != "Gluetun" || len(got) != 1 {
			t.Fatalf("%q: %v %v (%s)", path, got, err, source)
		}
		server := got[0]
		if server.Hostname != "nl.example" || server.Region != "Netherlands" || server.addr.String() != "1.1.1.1" || server.ID == "" {
			t.Fatalf("%+v", server)
		}
		if id != "" && server.ID != id {
			t.Error("ID changed between formats")
		}
		id = server.ID
		raw, _ := json.Marshal(server)
		if bytes.Contains(raw, []byte("1.1.1.1")) {
			t.Error("endpoint address exposed")
		}
	}
	combined := filepath.Join(root, "servers.json")
	write(combined, `{"version":1,"windscribe":`+provider+`}`)
	check(root)
	check(combined)
	dir := filepath.Join(root, "servers")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write(combined, "invalid")
	if _, _, err := Load(root, "windscribe", "openvpn", false); err == nil {
		t.Error("ignored corrupt catalog")
	}
	file := filepath.Join(dir, "windscribe.json")
	write(file, provider)
	check(root)
	check(dir)
	check(file)
}

func TestBundled(t *testing.T) {
	archive, err := zip.NewReader(bytes.NewReader(bundled), int64(len(bundled)))
	if err != nil {
		t.Fatal(err)
	}
	if len(archive.File) < 24 {
		t.Fatal("incomplete catalog")
	}
	for _, file := range archive.File {
		if file.Name == "LICENSE" {
			continue
		}
		name := strings.TrimSuffix(file.Name, ".json")
		protocol := "openvpn"
		if name == "mullvad" || name == "windscribe" {
			protocol = "wireguard"
		}
		got, source, err := Load("", name, protocol, false)
		if err != nil || source != "Bundled" || len(got) == 0 {
			t.Errorf("%s: %s %v", name, source, err)
		}
	}
	for _, provider := range []string{"", "../windscribe", "unknown"} {
		if _, _, err := Load("", provider, "wireguard", false); err == nil {
			t.Errorf("accepted %q", provider)
		}
	}
}

func TestProbe(t *testing.T) {
	servers, source, err := Load("", "windscribe", "wireguard", true)
	if err != nil || source != "Mock" || len(servers) < 10 {
		t.Fatalf("%v %s", err, source)
	}
	got := Probe(t.Context(), servers, 3)
	for _, s := range servers {
		if got[s.ID] <= 0 {
			t.Fatal("missing mock measurement")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if Probe(ctx, servers, 1)[servers[0].ID] != -1 {
		t.Fatal("canceled probe")
	}
	if Probe(t.Context(), []Server{{ID: "offline"}}, 0)["offline"] != -1 {
		t.Fatal("no address")
	}
	var active atomic.Int32
	got = probe(t.Context(), servers, 3, func(context.Context, Server) int {
		if active.Add(1) > 3 {
			t.Error("concurrency exceeded")
		}
		defer active.Add(-1)
		time.Sleep(time.Millisecond)
		return 42
	})
	for _, s := range servers {
		if got[s.ID] != 42 {
			t.Fatal("missing result")
		}
	}
}

func TestLocalAddressesBlocked(t *testing.T) {
	for _, raw := range []string{"127.0.0.1", "0.0.0.0", "192.168.1.1", "100.70.0.1", "::1", "fc00::1", "169.254.169.254", "fe80::1", "224.0.0.1"} {
		if public(netip.MustParseAddr(raw)) {
			t.Errorf("allowed %s", raw)
		}
	}
}

func TestTransportAndSharedHostnames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "example.json")
	data := `{"servers":[
		{"vpn":"openvpn","udp":true,"hostname":"shared","server_name":"B","number":2,"premium":true,"owned":true,"port_forward":true,"stream":true,"dedicated":true},
		{"vpn":"openvpn","udp":true,"hostname":"shared","server_name":"A","number":1,"isp":"Atlas","categories":["test"],"free":true,"secure_core":true,"tor":true,"multihop":true,"wgpubkey":"secret","ips":["1.1.1.1"]},
		{"vpn":"openvpn","tcp":true,"hostname":"other"},
		{"vpn":"openvpn","udp":true,"id":"forged","server_name":"unselectable"},
		{"vpn":"wireguard","hostname":"wrong"}
	]}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	rows, _, err := Load(path, "example", "openvpn", false, "udp")
	if err != nil || len(rows) != 2 || rows[0].ID == rows[1].ID {
		t.Fatalf("UDP: %+v %v", rows, err)
	}
	a, b := rows[0], rows[1]
	if a.Name != "A" || a.Number != 1 || a.ISP != "Atlas" || len(a.Categories) != 1 || a.Categories[0] != "test" || !a.Free || !a.SecureCore || !a.Tor || !a.MultiHop {
		t.Fatalf("missing metadata: %+v", a)
	}
	if b.Name != "B" || b.Number != 2 || !b.Premium || !b.Owned || !b.Stream || !b.PortForward || !b.Dedicated {
		t.Fatalf("missing metadata: %+v", b)
	}
	encoded, err := json.Marshal(rows)
	if err != nil || bytes.Contains(encoded, []byte("secret")) || bytes.Contains(encoded, []byte("1.1.1.1")) {
		t.Fatalf("unsafe server response: %s %v", encoded, err)
	}
	tcp, _, err := Load(path, "example", "openvpn", false, "TCP")
	if err != nil || len(tcp) != 1 || tcp[0].Hostname != "other" {
		t.Fatalf("TCP: %+v %v", tcp, err)
	}
}

func TestBundledSelectionMetadata(t *testing.T) {
	rows, _, err := Load("", "protonvpn", "wireguard", false)
	if err != nil {
		t.Fatal(err)
	}
	foundFree := false
	for _, row := range rows {
		if row.Free && row.Name != "" {
			foundFree = true
			break
		}
	}
	if !foundFree {
		t.Fatal("no named ProtonVPN free servers in bundled catalog")
	}
	rows, _, err = Load("", "perfect privacy", "openvpn", false)
	if err != nil || len(rows) == 0 || rows[0].Hostname != "" || rows[0].City == "" {
		t.Fatalf("city-only servers: %+v %v", rows, err)
	}
	rows, _, err = Load("", "custom", "wireguard", false)
	if err != nil || rows == nil || len(rows) != 0 {
		t.Fatalf("custom provider: %+v %v", rows, err)
	}
}
