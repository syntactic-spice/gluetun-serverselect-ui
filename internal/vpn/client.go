// Package vpn exposes only the Gluetun fields needed by the server picker.
// In particular, /vpn/settings can contain VPN credentials. Never return its
// raw response or include control-server response bodies in user-facing errors.
package vpn

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

type Selection struct {
	Country  string `json:"country"`
	Region   string `json:"region"`
	City     string `json:"city"`
	Hostname string `json:"hostname"`
}

type Status struct {
	Provider  string    `json:"provider"`
	Protocol  string    `json:"protocol"`
	State     string    `json:"state"`
	IP        string    `json:"ip"`
	Hostname  string    `json:"hostname"`
	Country   string    `json:"country"`
	Region    string    `json:"region"`
	City      string    `json:"city"`
	Port      int       `json:"port"`
	Healthy   bool      `json:"healthy"`
	Selection Selection `json:"selection"`
}

// Only these filters are replaced. Do not change subscription restrictions,
// port forwarding, Secure Core, protocol or any other provider settings.
type filters struct {
	Countries []string `json:"countries"`
	Regions   []string `json:"regions"`
	Cities    []string `json:"cities"`
	Hostnames []string `json:"hostnames"`
	Names     []string `json:"names"`
	Numbers   []uint16 `json:"numbers"`
}

func list(s string) []string {
	if s == "" {
		return []string{}
	}
	return []string{s}
}

func (s Selection) filters() filters {
	return filters{list(s.Country), list(s.Region), list(s.City), list(s.Hostname), []string{}, []uint16{}}
}

func single(values []string) string {
	if len(values) == 1 {
		return values[0]
	}
	return ""
}

func (f filters) selection() Selection {
	return Selection{single(f.Countries), single(f.Regions), single(f.Cities), single(f.Hostnames)}
}

// Gluetun ignores null slices in a PUT, while [] clears the filter.
// Restoring a previously unset filter must also explicitly send [].
func (f filters) normalized() filters {
	if f.Countries == nil {
		f.Countries = []string{}
	}
	if f.Regions == nil {
		f.Regions = []string{}
	}
	if f.Cities == nil {
		f.Cities = []string{}
	}
	if f.Hostnames == nil {
		f.Hostnames = []string{}
	}
	if f.Names == nil {
		f.Names = []string{}
	}
	if f.Numbers == nil {
		f.Numbers = []uint16{}
	}
	return f
}

func (f filters) equal(other filters) bool {
	return slices.Equal(f.Countries, other.Countries) && slices.Equal(f.Regions, other.Regions) &&
		slices.Equal(f.Cities, other.Cities) && slices.Equal(f.Hostnames, other.Hostnames) &&
		slices.Equal(f.Names, other.Names) && slices.Equal(f.Numbers, other.Numbers)
}

type settings struct {
	Type     string `json:"type"`
	Provider struct {
		Name    string   `json:"name"`
		Filters *filters `json:"server_selection"`
	} `json:"provider"`
}

type loop struct {
	Status string `json:"status"`
}

type publicIP struct {
	IP      string `json:"public_ip"`
	Country string `json:"country"`
	Region  string `json:"region"`
	City    string `json:"city"`
}

type Client struct {
	base, key     string
	http          *http.Client
	mutations     sync.Mutex
	poll, attempt time.Duration
}

func New(baseURL, key string, mock bool) *Client {
	hc := &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if mock {
		hc.Transport = newMock()
		baseURL, key = "http://mock.invalid", ""
	}
	return &Client{base: strings.TrimRight(baseURL, "/") + "/v1/", key: key, http: hc, poll: time.Second, attempt: 30 * time.Second}
}

type responseError struct {
	method, path string
	code         int
}

func (e responseError) Error() string {
	return fmt.Sprintf("Gluetun %s /v1/%s returned HTTP %d", e.method, e.path, e.code)
}

func (c *Client) call(ctx context.Context, path string, body, out any) error {
	method := http.MethodGet
	var r io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		method, r = http.MethodPut, bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, r)
	if err != nil {
		return errors.New("invalid Gluetun control URL")
	}
	if c.key != "" {
		req.Header.Set("X-API-Key", c.key)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("cannot reach Gluetun /v1/%s", path)
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return responseError{method, path, res.StatusCode}
	}
	limited := io.LimitReader(res.Body, 1<<20)
	if out == nil {
		_, err = io.Copy(io.Discard, limited)
		return err
	}
	if json.NewDecoder(limited).Decode(out) != nil {
		return fmt.Errorf("invalid Gluetun /v1/%s response", path)
	}
	return nil
}

func (c *Client) settings(ctx context.Context) (settings, error) {
	var cfg settings
	err := c.call(ctx, "vpn/settings", nil, &cfg)
	if err == nil && (cfg.Provider.Filters == nil || cfg.Provider.Name == "" || cfg.Type == "") {
		err = errors.New("incomplete Gluetun VPN settings")
	}
	return cfg, err
}

func (c *Client) state(ctx context.Context) (string, error) {
	var l loop
	err := c.call(ctx, "vpn/status", nil, &l)
	if err == nil && l.Status == "" {
		err = errors.New("missing Gluetun VPN status")
	}
	return l.Status, err
}

func (c *Client) Status(ctx context.Context) (Status, error) {
	cfg, err := c.settings(ctx)
	if err != nil {
		return Status{}, err
	}
	state, err := c.state(ctx)
	if err != nil {
		return Status{}, err
	}
	s := Status{Provider: cfg.Provider.Name, Protocol: cfg.Type, State: "connecting", Selection: cfg.Provider.Filters.selection()}
	switch state {
	case "stopped", "crashed":
		s.State = "disconnected"
	case "running":
		var ip publicIP
		if err := c.call(ctx, "publicip/ip", nil, &ip); err != nil {
			return s, err
		}
		if validIP(ip.IP) {
			s.State, s.Healthy, s.IP = "connected", true, ip.IP
			s.Country, s.Region, s.City = ip.Country, ip.Region, ip.City
			// Exit IP reverse DNS is not necessarily the selected VPN hostname.
			s.Hostname = s.Selection.Hostname
			var pf struct {
				Port  int   `json:"port"`
				Ports []int `json:"ports"`
			}
			if c.call(ctx, "portforward", nil, &pf) == nil {
				s.Port = pf.Port
				if len(pf.Ports) > 0 {
					s.Port = pf.Ports[0]
				}
			}
		}
	}
	return s, nil
}

func validIP(ip string) bool {
	addr, err := netip.ParseAddr(ip)
	return err == nil && !addr.IsUnspecified()
}
