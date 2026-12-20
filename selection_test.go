package main

import (
	"fmt"
	"slices"
	"testing"

	"serverselect/internal/catalog"
	"serverselect/internal/vpn"
)

func TestEditableDefaults(t *testing.T) {
	a := demo(t, t.TempDir())
	count := len(a.servers)
	var free, paid catalog.Server
	for _, s := range a.servers {
		if s.City == "Amsterdam" {
			if s.Free {
				free = s
			} else {
				paid = s
			}
		}
	}
	post(t, a, fmt.Sprintf(`{"action":"switch","id":%q,"filters":{"regions":["netherlands","GERMANY"],"cities":["Amsterdam"],"free_only":true}}`, free.ID), 202)
	if a.state.ActiveID != free.ID || !a.state.Status.Filters.FreeOnly || len(a.state.Status.Filters.Regions) != 2 {
		t.Fatalf("missing defaults: %+v", a.state.Status)
	}
	post(t, a, `{"action":"refresh"}`, 202)
	if len(a.servers) != count {
		t.Fatal("defaults restricted catalog")
	}
	for _, invalid := range []string{`{"free_only":true}`, `{"cities":["Berlin"]}`, `{"cities":["Amsterdam","outside catalog"]}`, `{"hostnames":["unlisted"]}`, `{"wireguard":{}}`, `{"vpn":"openvpn"}`} {
		post(t, a, fmt.Sprintf(`{"action":"switch","id":%q,"filters":%s}`, paid.ID, invalid), 400)
	}
	post(t, a, fmt.Sprintf(`{"action":"switch","id":%q,"filters":{}}`, paid.ID), 202)
	f := a.state.Status.Filters
	if a.state.ActiveID != paid.ID || f.FreeOnly || len(f.Cities)+len(f.Regions) != 0 || !slices.Equal(f.Hostnames, []string{paid.Hostname}) {
		t.Fatalf("reset failed: %+v", f)
	}
	post(t, a, `{"action":"random","filters":{"free_only":true,"cities":["Rotterdam"]}}`, 202)
	if a.state.Status.City != "Rotterdam" || !a.state.Status.Filters.FreeOnly {
		t.Fatal("random ignored filters")
	}
}

func TestSelectionStrategy(t *testing.T) {
	rows := []catalog.Server{
		{ID: "a", Hostname: "shared", Name: "a", City: "Amsterdam"},
		{ID: "b", Hostname: "shared", Name: "b", City: "Amsterdam"},
		{ID: "c", City: "Berlin"},
		{ID: "d", City: "Tokyo"},
	}
	f, ok := selectionFor(rows, rows[1], vpn.Filters{})
	if !ok || !slices.Equal(f.Names, []string{"b"}) || !slices.Equal(f.Hostnames, []string{"shared"}) {
		t.Fatalf("shared: %+v", f)
	}
	f, ok = selectionFor(rows, rows[2], vpn.Filters{Cities: []string{"Berlin", "Tokyo"}})
	if !ok || !slices.Equal(f.Cities, []string{"Berlin"}) || len(f.Hostnames) != 0 {
		t.Fatalf("city: %+v", f)
	}
	if _, ok = selectionFor(rows, rows[3], f); ok {
		t.Fatal("conflicting city")
	}
	if _, ok = selectionFor(rows, rows[3], vpn.Filters{}); !ok {
		t.Fatal("couldn't clear city")
	}
	rows[0].Name = "b"
	if _, ok = selectionFor(rows, rows[1], vpn.Filters{}); ok {
		t.Fatal("ambiguous hostname accepted")
	}
}

func TestFilterCapabilities(t *testing.T) {
	s := catalog.Server{ID: "x", Hostname: "host", Name: "name", Number: 42, ISP: "abc", Categories: []string{"other", "feature"}, Dedicated: true, Owned: true, Stream: true, PortForward: true, MultiHop: true, Tor: true, SecureCore: true, Premium: true}
	if matcher(vpn.Filters{})(s) {
		t.Fatal("dedicated server selected implicitly")
	}
	f := vpn.Filters{Categories: []string{"FEATURE"}, Numbers: []uint16{42}, ISPs: []string{"ABC"}, Names: []string{"name"}, OwnedOnly: true, StreamOnly: true, PortForwardOnly: true, MultiHopOnly: true, TorOnly: true, SecureCoreOnly: true, PremiumOnly: true}
	if _, ok := selectionFor([]catalog.Server{s}, s, f); !ok {
		t.Fatal("expected matching features")
	}
	for _, change := range []func(*catalog.Server){
		func(r *catalog.Server) { r.Owned = false }, func(r *catalog.Server) { r.Stream = false }, func(r *catalog.Server) { r.PortForward = false }, func(r *catalog.Server) { r.MultiHop = false }, func(r *catalog.Server) { r.Tor = false }, func(r *catalog.Server) { r.SecureCore = false }, func(r *catalog.Server) { r.Premium = false }, func(r *catalog.Server) { r.Number = 12 }, func(r *catalog.Server) { r.ISP = "xyz" }, func(r *catalog.Server) { r.Categories = nil },
	} {
		row := s
		change(&row)
		if matcher(f)(row) {
			t.Fatalf("ignored filter: %+v", row)
		}
	}
}
