package main

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"serverselect/internal/catalog"
	"serverselect/internal/vpn"
)

type request struct {
	ThemeOverride    *string     `json:"themeOverride"`
	ThemeMode        *string     `json:"themeMode"`
	LabelOverride    *string     `json:"labelOverride"`
	RestoreOnStartup *bool       `json:"restoreOnStartup"`
	Confirmed        int         `json:"confirmed"`
	Force            bool        `json:"force"`
	Filters          vpn.Filters `json:"filters"`
	Action           string      `json:"action"`
	ID               string      `json:"id"`
	IDs              []string    `json:"ids"`
	Country          string      `json:"country"`
	Region           string      `json:"region"`
	City             string      `json:"city"`
}

func (a *application) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		b, _ := a.snapshot()
		w.Header().Set("Content-Type", "application/json")
		w.Write(b)
	})
	mux.HandleFunc("GET /api/servers", func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		rows := a.servers
		a.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(rows)
	})
	mux.HandleFunc("GET /api/events", a.events)
	mux.HandleFunc("POST /api/action", a.action)
	mux.Handle("GET /", frontend())
	return mux
}

func (a *application) snapshot() ([]byte, <-chan struct{}) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.state
	if s.RestoreOnStartup && s.Previous.compatible(s) && s.Previous.Filters.Equal(s.Status.Filters) {
		s.Browse = s.Previous.Browse
	}
	s.Previous = nil
	if a.pollError != "" {
		s.Error = a.pollError
	}
	b, _ := json.Marshal(s)
	return b, a.changed
}

func (a *application) events(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("X-Accel-Buffering", "no")
	rc := http.NewResponseController(w)
	for {
		b, changed := a.snapshot()
		_ = rc.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := fmt.Fprintf(w, "data: %s\n\n", b); err != nil || rc.Flush() != nil {
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-changed:
		case <-time.After(20 * time.Second):
		}
	}
}

func (a *application) action(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fail := func(code int, msg string) {
		w.WriteHeader(code)
		json.NewEncoder(w).Encode(map[string]string{"error": msg})
	}
	media, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if media != "application/json" {
		fail(415, "Expected JSON")
		return
	}
	var q request
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	d.DisallowUnknownFields()
	if d.Decode(&q) != nil || d.Decode(new(any)) != io.EOF {
		fail(400, "Invalid request")
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if q.Action == "cancel-probe" {
		if a.cancelProbe != nil {
			a.cancelProbe()
		}
		io.WriteString(w, "{}")
		return
	}
	if a.state.Busy != "" {
		fail(409, "An operation is already running")
		return
	}
	var row catalog.Server
	var target vpn.Filters
	switch q.Action {
	case "settings":
		if q.RestoreOnStartup == nil && q.LabelOverride == nil && q.ThemeOverride == nil && q.ThemeMode == nil {
			fail(400, "Missing settings")
			return
		}
		old := a.state.saved
		next := old
		if q.ThemeOverride != nil {
			if !slices.Contains([]string{"", "Gruvbox", "Midnight", "Orchid", "Evergreen", "Ember", "Glacier", "Rosewater"}, *q.ThemeOverride) {
				fail(400, "Unknown palette")
				return
			}
			next.ThemeOverride = *q.ThemeOverride
		}
		if q.ThemeMode != nil {
			if !slices.Contains([]string{"light", "dark", "system"}, *q.ThemeMode) {
				fail(400, "Unknown appearance mode")
				return
			}
			next.ThemeMode = *q.ThemeMode
		}
		if q.LabelOverride != nil {
			label := strings.TrimSpace(*q.LabelOverride)
			if utf8.RuneCountInString(label) > 64 || strings.ContainsAny(label, "\r\n") {
				fail(400, "Use a single line of up to 64 characters")
				return
			}
			next.LabelOverride = label
		}
		if q.RestoreOnStartup != nil {
			next.RestoreOnStartup = *q.RestoreOnStartup
		}
		a.state.saved = next
		if err := a.save(); err != nil {
			a.state.saved = old
			fail(500, "Could not save settings")
			return
		}
		if !a.state.RestoreOnStartup {
			a.restorePending = false
		}
		a.notify()
		io.WriteString(w, "{}")
		return
	case "favorite", "switch":
		var ok bool
		row, ok = a.lookup(q.ID)
		if !ok {
			fail(400, "Unknown server")
			return
		}
		if q.Action == "favorite" {
			f := slices.Clone(a.state.Favorites)
			if i := slices.Index(f, q.ID); i >= 0 {
				f = slices.Delete(f, i, i+1)
			} else {
				f = append(f, q.ID)
			}
			old := a.state.Favorites
			a.state.Favorites = f
			if err := a.save(); err != nil {
				a.state.Favorites = old
				fail(500, "Could not save favorites")
				return
			}
			a.notify()
			io.WriteString(w, "{}")
			return
		}
	case "random":
		// Also accept the legacy single-location fields.
		if q.Country != "" {
			q.Filters.Countries = []string{q.Country}
		}
		if q.Region != "" {
			q.Filters.Regions = []string{q.Region}
		}
		if q.City != "" {
			q.Filters.Cities = []string{q.City}
		}
		var ok bool
		target, ok = randomFilters(a.servers, q.Filters, q.IDs)
		if !ok {
			fail(400, "Gluetun cannot match this selection. Clear search or adjust the filters.")
			return
		}
	case "probe":
		a.requestProbe(w, q, fail)
		return
	case "connect", "disconnect", "reconnect", "refresh":
	default:
		fail(400, "Unknown action")
		return
	}
	var browse *vpn.Filters
	if row.ID != "" {
		browse = &q.Filters
		var ok bool
		target, ok = selectionFor(a.servers, row, q.Filters)
		if !ok {
			fail(400, "Cannot identify this server with the selected filters. Reset the filters or refresh the list.")
			return
		}
	}
	a.start(q.Action, row, target, browse)
	w.WriteHeader(http.StatusAccepted)
	io.WriteString(w, "{}")
}
