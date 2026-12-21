package main

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"serverselect/internal/catalog"
)

type probeProgress struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

type probeEstimate struct {
	Servers int `json:"servers"`
	Probes  int `json:"probes"`
	Minutes int `json:"minutes"`
}

// The request supplies only catalog IDs. Rebuild the plan on confirmation
// because another client could have tested servers or the cache could expire.
func (a *application) requestProbe(w http.ResponseWriter, q request, fail func(int, string)) {
	if a.cancelProbe != nil {
		fail(409, "A latency test is already running")
		return
	}
	if len(q.IDs) == 0 || len(q.IDs) > len(a.servers) || q.Force && len(q.IDs) != 1 {
		fail(400, "Invalid server selection")
		return
	}
	ids := make(map[string]bool, len(q.IDs))
	for _, id := range q.IDs {
		ids[id] = true
	}
	rows := make([]catalog.Server, 0, len(ids))
	for _, s := range a.servers {
		if ids[s.ID] {
			rows = append(rows, s)
		}
	}
	if len(rows) != len(ids) {
		fail(400, "Unknown server")
		return
	}

	a.expire()
	groups, unavailable := catalog.GroupEndpoints(rows)
	pending := groups[:0]
	cached := map[string]string{}
	count := 0
	for _, group := range groups {
		source := ""
		if !q.Force {
			for _, id := range group.IDs {
				if ms, ok := a.state.Latency[id]; ok && ms >= 0 && (source == "" || a.state.Measured[id].After(a.state.Measured[source])) {
					source = id
				}
			}
		}
		if source != "" {
			for _, id := range group.IDs {
				if id != source {
					cached[id] = source
				}
			}
			continue
		}
		count += len(group.IDs)
		pending = append(pending, group)
	}
	if count > 100 && q.Confirmed < len(pending) {
		rounds := (len(pending) + a.concurrency - 1) / a.concurrency
		minutes := int((time.Duration(rounds)*catalog.ProbeTimeout + time.Minute - 1) / time.Minute)
		json.NewEncoder(w).Encode(map[string]probeEstimate{"confirm": {Servers: count, Probes: len(pending), Minutes: minutes}})
		return
	}
	for id, source := range cached {
		a.state.Latency[id] = a.state.Latency[source]
		a.state.Measured[id] = a.state.Measured[source]
	}
	for _, id := range unavailable {
		a.state.Latency[id] = -1
		a.state.Measured[id] = time.Now()
	}
	if len(pending) > 0 {
		a.startProbe(pending, count)
	} else if len(cached)+len(unavailable) > 0 {
		a.persist()
		a.notify()
	}
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(struct{}{})
}

// Probe progress is independent of VPN operations. Publish at most twice a
// second, and persist once on completion or cancellation.
func (a *application) startProbe(groups []catalog.ProbeGroup, total int) {
	ctx, cancel := context.WithCancel(a.probeContext)
	a.cancelProbe = cancel
	a.state.Probe = &probeProgress{Total: total}
	a.notify()
	a.jobs.Go(func() {
		defer cancel()
		last := time.Now()
		catalog.Probe(ctx, groups, a.concurrency, func(ids []string, ms int) {
			a.mu.Lock()
			defer a.mu.Unlock()
			if ctx.Err() != nil {
				return
			}
			now := time.Now()
			for _, id := range ids {
				a.state.Latency[id] = ms
				a.state.Measured[id] = now
			}
			a.state.Probe.Done += len(ids)
			if now.Sub(last) >= 500*time.Millisecond {
				last = now
				a.notify()
			}
		})
		a.mu.Lock()
		defer a.mu.Unlock()
		a.cancelProbe = nil
		a.state.Probe = nil
		a.expire()
		a.persist()
		a.notify()
	})
}
