package main

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"serverselect/internal/catalog"
)

func TestProbeConfirmationAndCache(t *testing.T) {
	a := demo(t, t.TempDir())
	sample := a.servers[0]
	a.servers = nil
	a.concurrency = 16
	ids := make([]string, 182)
	for i := range ids {
		sample.ID = fmt.Sprint(i)
		ids[i] = sample.ID
		a.servers = append(a.servers, sample)
	}
	// 181 probes need 12 rounds of up to six seconds each. An expired
	// measurement and an unavailable result both need a retry.
	fresh := time.Now()
	for _, id := range ids[:3] {
		a.state.Latency[id] = 777
		a.state.Measured[id] = fresh
	}
	a.state.Latency["1"] = -1
	a.state.Measured["2"] = fresh.Add(-16 * time.Minute)
	body := func(confirmed int) string {
		data, err := json.Marshal(request{Action: "probe", IDs: ids, Confirmed: confirmed})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for _, confirmed := range []int{0, 180} {
		r := httptest.NewRequest("POST", "/api/action", strings.NewReader(body(confirmed)))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		a.routes().ServeHTTP(w, r)
		var result struct{ Confirm probeEstimate }
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.Confirm != (probeEstimate{Servers: 181, Probes: 181, Minutes: 2}) {
			t.Fatalf("unexpected estimate: %d %s", w.Code, w.Body)
		}
		if a.state.Probe != nil || a.state.Latency["1"] != -1 {
			t.Fatal("started before confirmation")
		}
	}
	post(t, a, body(181), 202)
	if len(a.state.Latency) != 182 || a.state.Latency["0"] != 777 || a.state.Latency["1"] <= 0 || a.state.Latency["2"] == 777 || a.state.Probe != nil {
		t.Fatal("unexpected probe results")
	}
	post(t, a, body(0), 202)
	if !a.state.Measured["0"].Equal(fresh) {
		t.Fatal("cached measurement was refreshed")
	}
	post(t, a, `{"action":"probe","ids":["0"],"force":true}`, 202)
	if a.state.Latency["0"] == 777 {
		t.Fatal("row retest skipped")
	}
	post(t, a, `{"action":"probe","ids":["0","1"],"force":true}`, 400)
	ids[0] = "unknown"
	post(t, a, body(182), 400)
}

func TestBackgroundProbeCancellation(t *testing.T) {
	a := demo(t, t.TempDir())
	groups, _ := catalog.GroupEndpoints(a.servers)
	// Hold the lock until cancellation so even instant mock measurements
	// cannot race ahead of the assertions.
	a.mu.Lock()
	a.startProbe(groups, len(a.servers))
	progress := *a.state.Probe
	busy := a.state.Busy
	a.cancelProbe()
	a.mu.Unlock()
	a.jobs.Wait()
	if busy != "" || progress.Total != len(a.servers) || progress.Done != 0 || a.state.Probe != nil || len(a.state.Latency) != 0 {
		t.Fatalf("unexpected probe state: %+v", a.state)
	}
	post(t, a, `{"action":"cancel-probe"}`, 200)
	post(t, a, fmt.Sprintf(`{"action":"probe","ids":[%q]}`, a.servers[0].ID), 202)
	if len(a.state.Latency) != 1 {
		t.Fatal("could not restart after cancellation")
	}
}

func TestDuplicateProbeIDs(t *testing.T) {
	a := demo(t, t.TempDir())
	// Use only a cached measurement. No network connection is needed.
	a.servers = []catalog.Server{a.servers[0], a.servers[1]}
	a.state.Latency[a.servers[0].ID] = 42
	a.state.Measured[a.servers[0].ID] = time.Now()
	post(t, a, fmt.Sprintf(`{"action":"probe","ids":[%q,%q]}`, a.servers[0].ID, a.servers[0].ID), 202)
	if len(a.state.Latency) != 1 {
		t.Fatal("duplicate IDs created extra results")
	}
}
