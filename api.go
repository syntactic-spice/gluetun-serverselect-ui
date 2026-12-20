package main

import (
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"mime"
	"net/http"
	"slices"
	"time"

	"serverselect/internal/catalog"
	"serverselect/internal/vpn"
)

type request struct {
	Filters vpn.Filters `json:"filters"`
	Action  string      `json:"action"`
	ID      string      `json:"id"`
	IDs     []string    `json:"ids"`
	Country string      `json:"country"`
	Region  string      `json:"region"`
	City    string      `json:"city"`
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
	if a.state.Busy != "" {
		fail(409, "An operation is already running")
		return
	}
	var row catalog.Server
	var probes []catalog.Server
	switch q.Action {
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
		count := 0
		matches := matcher(q.Filters)
		for _, candidate := range a.servers {
			if matches(candidate) && (q.Country == "" || candidate.Country == q.Country) && (q.Region == "" || candidate.Region == q.Region) && (q.City == "" || candidate.City == q.City) {
				count++
				if rand.IntN(count) == 0 {
					row = candidate
				}
			}
		}
		if count == 0 {
			fail(400, "No matching servers")
			return
		}
	case "probe":
		if len(q.IDs) == 0 || len(q.IDs) > 100 {
			fail(400, "Select 1–100 servers")
			return
		}
		ids := map[string]bool{}
		for _, id := range q.IDs {
			ids[id] = true
		}
		for _, s := range a.servers {
			if ids[s.ID] {
				probes = append(probes, s)
			}
		}
		if len(probes) != len(ids) {
			fail(400, "Unknown server")
			return
		}
	case "connect", "disconnect", "reconnect", "refresh":
	default:
		fail(400, "Unknown action")
		return
	}
	var target vpn.Filters
	if row.ID != "" {
		var ok bool
		target, ok = selectionFor(a.servers, row, q.Filters)
		if !ok {
			fail(400, "Cannot identify this server with the selected filters. Reset the filters or refresh the list.")
			return
		}
	}
	a.start(q.Action, row, probes, target)
	w.WriteHeader(http.StatusAccepted)
	io.WriteString(w, "{}")
}
