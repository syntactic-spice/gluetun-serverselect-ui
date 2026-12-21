package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"serverselect/internal/vpn"
)

func TestStartupPreference(t *testing.T) {
	dir := t.TempDir()
	a := demo(t, dir)
	post(t, a, `{"action":"settings"}`, 400)
	var id string
	for _, row := range a.servers {
		if row.City == "Rotterdam" && row.Free {
			id = row.ID
			break
		}
	}
	post(t, a, fmt.Sprintf(`{"action":"switch","id":%q,"filters":{"regions":["Netherlands"],"free_only":true}}`, id), 202)
	b := demo(t, dir)
	if b.state.RestoreOnStartup || !b.state.Status.Filters.Equal(vpn.Filters{}) {
		t.Fatal("restored without opt-in")
	}
	post(t, b, `{"action":"settings","restoreOnStartup":true}`, 200)
	if !b.state.Status.Filters.Equal(vpn.Filters{}) {
		t.Fatal("enabling changed running tunnel")
	}
	c := demo(t, dir)
	if c.state.ActiveID != id || !c.state.Status.Filters.Equal(a.state.Status.Filters) {
		t.Fatalf("missing pin or filters: %+v", c.state.Status)
	}
	data, _ := c.snapshot()
	var d dashboard
	if err := json.Unmarshal(data, &d); err != nil || d.Browse == nil || !d.Browse.FreeOnly || len(d.Browse.Hostnames) != 0 || len(d.Browse.Regions) != 1 {
		t.Fatal("saved pin narrowed the browsing filters")
	}
	if strings.Contains(string(data), `"previous":`) {
		t.Fatal("exposed saved selection")
	}
	post(t, c, `{"action":"settings","restoreOnStartup":false}`, 200)
	if !demo(t, dir).state.Status.Filters.Equal(vpn.Filters{}) {
		t.Fatal("disable did not persist")
	}
}

type offlineControl struct{ controller }

func (offlineControl) Status(context.Context) (vpn.Status, error) {
	return vpn.Status{}, errors.New("control API unavailable")
}

func TestRandomStartup(t *testing.T) {
	for _, filters := range []string{`{}`, `{"free_only":true}`, `{"regions":["Netherlands"],"free_only":true}`} {
		t.Run(filters, func(t *testing.T) {
			dir := t.TempDir()
			a := demo(t, dir)
			post(t, a, `{"action":"settings","restoreOnStartup":true}`, 200)
			post(t, a, fmt.Sprintf(`{"action":"switch","id":%q}`, a.servers[0].ID), 202)
			post(t, a, `{"action":"random","filters":`+filters+`}`, 202)
			want := a.state.Status.Filters
			defaults := vpn.Filters{Cities: []string{"Berlin"}}
			c := vpn.New("", "", true)
			change := func() {
				t.Helper()
				if err := c.Random(t.Context(), defaults, a.state.Status); err != nil {
					t.Fatal(err)
				}
			}
			change()
			b, err := newApp(c, dir, "", true, "none", 4)
			if err != nil {
				t.Fatal(err)
			}
			poll := func() { b.syncStatus(t.Context()); b.jobs.Wait() }
			check := func() {
				t.Helper()
				if b.state.Last != "" || len(b.state.Status.Filters.Hostnames) != 0 || !b.state.Status.Filters.Equal(want) {
					t.Fatalf("incorrect Random restore: %+v", b.state)
				}
			}
			poll()
			check()
			change()
			poll()
			if !b.state.Status.Filters.Equal(defaults) {
				t.Fatal("ordinary poll undid an external edit")
			}
			b.client = offlineControl{c}
			poll()
			b.client = c
			poll()
			check()
			change()
			if err := c.Control(t.Context(), "disconnect"); err != nil {
				t.Fatal(err)
			}
			b.client = offlineControl{c}
			poll()
			b.client = c
			poll()
			if b.state.Status.State != "disconnected" || !b.state.Status.Filters.Equal(defaults) {
				t.Fatal("restored a stopped tunnel")
			}
		})
	}
}

func TestStartupSkipsUnavailableSelection(t *testing.T) {
	for _, reason := range []string{"provider", "host", "filter"} {
		t.Run(reason, func(t *testing.T) {
			dir := t.TempDir()
			a := demo(t, dir)
			post(t, a, `{"action":"settings","restoreOnStartup":true}`, 200)
			post(t, a, `{"action":"random","filters":{"free_only":true}}`, 202)
			switch reason {
			case "provider":
				a.state.Previous.Provider = "another"
			case "host":
				a.state.Last = "removed"
			case "filter":
				a.state.Previous.Filters.Cities = []string{"unknown"}
			}
			if err := a.save(); err != nil {
				t.Fatal(err)
			}
			if !demo(t, dir).state.Status.Filters.Equal(vpn.Filters{}) {
				t.Fatal("invalid selection applied")
			}
		})
	}
}
