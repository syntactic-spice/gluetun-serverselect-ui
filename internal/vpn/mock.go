package vpn

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
)

// The mock implements Gluetun's HTTP contract in memory. The UI and the
// control client use exactly the same code paths in demo and live modes.
type mockTransport struct {
	mu    sync.Mutex
	cfg   settings
	state string
}

func newMock() *mockTransport {
	m := &mockTransport{state: "running"}
	m.cfg.Type = "wireguard"
	m.cfg.Provider.Name = "windscribe"
	m.cfg.Provider.Selection = &serverSelection{}
	return m
}

func (m *mockTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if req.Body != nil {
		defer req.Body.Close()
	}
	var body any
	switch req.Method + " " + req.URL.Path {
	case "GET /v1/vpn/settings":
		body = m.cfg
	case "PUT /v1/vpn/settings":
		var patch settings
		if err := json.NewDecoder(req.Body).Decode(&patch); err != nil {
			return nil, err
		}
		if patch.Provider.Selection != nil {
			m.cfg.Provider.Selection.Filters = patch.Provider.Selection.Filters
			m.state = "running"
		}
		body = "running"
	case "GET /v1/vpn/status":
		body = loop{m.state}
	case "PUT /v1/vpn/status":
		var l loop
		if err := json.NewDecoder(req.Body).Decode(&l); err != nil {
			return nil, err
		}
		m.state = l.Status
		body = l
	case "GET /v1/publicip/ip":
		s := m.cfg.Provider.Selection.selection()
		if s == (Selection{}) {
			s.Region, s.City = "Netherlands", "Amsterdam"
		}
		ip := publicIP{}
		if m.state == "running" {
			ip = publicIP{"203.0.113.42", s.Country, s.Region, s.City}
		}
		body = ip
	case "GET /v1/portforward":
		body = map[string]int{"port": 45212}
	case "PUT /v1/updater/status", "GET /v1/updater/status":
		body = loop{"completed"}
	default:
		return &http.Response{StatusCode: 404, Body: http.NoBody}, nil
	}
	data, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(string(data)))}, nil
}
