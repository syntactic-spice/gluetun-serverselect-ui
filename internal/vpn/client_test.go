package vpn

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (fn roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return fn(r) }
func response(code int, body string) (*http.Response, error) {
	return &http.Response{StatusCode: code, Body: io.NopCloser(strings.NewReader(body))}, nil
}

func TestMockControls(t *testing.T) {
	c := New("", "", true)
	for _, step := range []struct{ action, state string }{
		{"disconnect", "disconnected"}, {"connect", "connected"}, {"reconnect", "connected"}, {"refresh", "connected"},
	} {
		if err := c.Control(t.Context(), step.action); err != nil {
			t.Fatal(err)
		}
		status, err := c.Status(t.Context())
		if err != nil || status.State != step.state || status.Healthy != (step.state == "connected") {
			t.Fatalf("%s: %+v, %v", step.action, status, err)
		}
		if !status.Healthy && (status.IP != "" || status.Port != 0) {
			t.Fatal("stale connection info")
		}
	}
	if err := c.Control(t.Context(), "unknown"); err == nil {
		t.Fatal("invalid control accepted")
	}
	if err := c.Switch(t.Context(), Selection{}); err == nil {
		t.Fatal("empty selection accepted")
	}
}

func TestSettingsPatchAndStatus(t *testing.T) {
	c := New("http://example.invalid/", "secret", false)
	var patched bool
	c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("X-API-Key") != "secret" {
			t.Fatal("missing API key")
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /v1/vpn/settings":
			hosts := "null"
			if patched {
				hosts = `["new.example"]`
			}
			return response(200, `{"type":"openvpn","provider":{"name":"windscribe","server_selection":{"hostnames":`+hosts+`,"free_only":true}},"openvpn":{"password":"secret"}}`)
		case "PUT /v1/vpn/settings":
			data, err := io.ReadAll(r.Body)
			r.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if string(data) != `{"provider":{"server_selection":{"countries":[],"regions":[],"cities":[],"hostnames":["new.example"],"names":[],"numbers":[]}}}` {
				t.Fatalf("unexpected patch %s", data)
			}
			patched = true
			return response(200, "running")
		case "GET /v1/vpn/status":
			return response(200, `{"status":"running"}`)
		case "GET /v1/publicip/ip":
			return response(200, `{"public_ip":"203.0.113.1","hostname":"exit.example","country":"UK","city":"London"}`)
		case "GET /v1/portforward":
			return response(200, `{"ports":[2345]}`)
		default:
			t.Fatalf("unexpected request %v", r.URL)
			return nil, nil
		}
	})
	if err := c.Switch(t.Context(), Selection{Hostname: "new.example"}); err != nil {
		t.Fatal(err)
	}
	status, err := c.Status(t.Context())
	if err != nil || !status.Healthy || status.Hostname != "new.example" || status.Port != 2345 || status.City != "London" || status.Protocol != "openvpn" {
		t.Fatalf("%+v, %v", status, err)
	}
	data, _ := json.Marshal(status)
	if strings.Contains(string(data), "secret") {
		t.Fatal("credentials returned")
	}
}

func TestRetryRollback(t *testing.T) {
	for _, state := range []string{"running", "stopped"} {
		t.Run(state, func(t *testing.T) {
			c := New("", "", true)
			mock := c.http.Transport.(*mockTransport)
			mock.state = state
			initial := filters{Countries: []string{"UK", "Germany"}, Numbers: []uint16{1, 2}}
			mock.cfg.Provider.Filters = &initial
			writes := 0
			c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path == "/v1/vpn/settings" && r.Method == "PUT" {
					writes++
				}
				if r.URL.Path == "/v1/publicip/ip" && writes < 2 {
					return response(200, `{"public_ip":""}`)
				}
				return mock.RoundTrip(r)
			})
			c.attempt, c.poll = 40*time.Millisecond, time.Millisecond
			err := c.Switch(t.Context(), Selection{City: "Paris"})
			if err == nil || !strings.Contains(err.Error(), "public IP") || !strings.Contains(err.Error(), "previous selection restored") || writes != 2 || !mock.cfg.Provider.Filters.equal(initial) || mock.state != state {
				t.Fatalf("rollback: %v, %d writes, %s, %+v", err, writes, mock.state, *mock.cfg.Provider.Filters)
			}
		})
	}
}

func TestRejectUnauthorizedAndRedirect(t *testing.T) {
	for _, code := range []int{401, 302} {
		c := New("http://example.invalid", "secret", false)
		calls := 0
		c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			calls++
			res, _ := response(code, "secret")
			res.Header = http.Header{"Location": []string{"https://other.invalid"}}
			return res, nil
		})
		_, err := c.Status(t.Context())
		if err == nil || strings.Contains(err.Error(), "secret") || calls != 1 {
			t.Fatalf("unsafe error/redirect: %v, %d calls", err, calls)
		}
	}
}

func TestValidationErrorLeavesOriginalSelection(t *testing.T) {
	c := New("", "", true)
	mock := c.http.Transport
	calls := 0
	c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method == "PUT" {
			calls++
			return response(400, "secret")
		}
		return mock.RoundTrip(r)
	})
	err := c.Switch(t.Context(), Selection{Region: "missing"})
	if err == nil || strings.Contains(err.Error(), "secret") || calls != 1 {
		t.Fatalf("expected one rejected patch, got %d attempts and %v", calls, err)
	}
}

func TestUpdatedCatalogWait(t *testing.T) {
	c := New("", "", true)
	c.poll = time.Millisecond
	calls := 0
	c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/v1/updater/status" {
			t.Fatalf("wrong route %s", r.URL.Path)
		}
		calls++
		if calls == 1 && r.Method != "PUT" || calls > 1 && r.Method != "GET" {
			t.Fatal(r.Method)
		}
		if calls < 3 {
			return response(200, `{"status":"running"}`)
		}
		return response(200, `{"status":"completed"}`)
	})
	if err := c.Control(t.Context(), "refresh"); err != nil || calls != 3 {
		t.Fatalf("calls=%d, %v", calls, err)
	}
}

func TestRetryDoesNotInterruptStartup(t *testing.T) {
	for _, lost := range []bool{false, true} {
		c := New("", "", true)
		c.attempt, c.poll = 50*time.Millisecond, time.Millisecond
		mock := c.http.Transport
		writes, reads := 0, 0
		c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			switch r.Method + " " + r.URL.Path {
			case "PUT /v1/vpn/status":
				t.Fatal("interrupted Gluetun startup")
			case "PUT /v1/vpn/settings":
				writes++
				if lost {
					resp, err := mock.RoundTrip(r)
					if err != nil {
						t.Fatal(err)
					}
					resp.Body.Close()
					return response(502, "")
				}
			case "GET /v1/vpn/settings":
				reads++
			case "GET /v1/publicip/ip":
				if !lost && reads < 3 {
					return response(200, `{"public_ip":""}`)
				}
			}
			return mock.RoundTrip(r)
		})
		if err := c.Switch(t.Context(), Selection{Hostname: "new.example"}); err != nil || writes != 1 {
			t.Fatalf("lost=%v: %d settings writes, %v", lost, writes, err)
		}
	}
}

func TestRetryUnappliedWrite(t *testing.T) {
	c := New("", "", true)
	mock := c.http.Transport
	writes := 0
	c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Method == "PUT" {
			if r.URL.Path != "/v1/vpn/settings" {
				t.Fatal("unexpected VPN restart")
			}
			writes++
			if writes == 1 {
				return response(503, "")
			}
		}
		return mock.RoundTrip(r)
	})
	if err := c.Switch(t.Context(), Selection{Hostname: "new.example"}); err != nil || writes != 2 {
		t.Fatalf("%d writes, %v", writes, err)
	}
}

func TestRollbackRecoversStoppedVPN(t *testing.T) {
	for _, persistent := range []bool{false, true} {
		c := New("", "", true)
		c.attempt, c.poll = 40*time.Millisecond, time.Millisecond
		mock := c.http.Transport.(*mockTransport)
		previous := mock.cfg.Provider.Filters.selection()
		writes, starts, stopped := 0, 0, 0
		c.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			switch r.Method + " " + r.URL.Path {
			case "PUT /v1/vpn/settings":
				writes++
			case "GET /v1/publicip/ip":
				if writes == 1 {
					return response(200, `{"public_ip":""}`)
				}
			case "GET /v1/vpn/status":
				if writes == 2 && starts == 0 && (persistent || stopped < 2) {
					stopped++
					return response(200, `{"status":"stopped"}`)
				}
			case "PUT /v1/vpn/status":
				var req loop
				if json.NewDecoder(r.Body).Decode(&req) != nil || req.Status != "running" || stopped != 3 {
					t.Fatalf("unexpected status request %+v after %d stopped polls", req, stopped)
				}
				starts++
				return response(200, "running")
			}
			return mock.RoundTrip(r)
		})
		err := c.Switch(t.Context(), Selection{Hostname: "unreachable.example"})
		if err == nil || !strings.Contains(err.Error(), "previous selection restored") || writes != 2 || mock.cfg.Provider.Filters.selection() != previous || (persistent && starts != 1) || (!persistent && starts != 0) {
			t.Fatalf("persistent=%t writes=%d starts=%d err=%v", persistent, writes, starts, err)
		}
	}
}
