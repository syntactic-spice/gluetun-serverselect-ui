package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"serverselect/internal/catalog"
	"serverselect/internal/vpn"
)

type event struct {
	Time    string `json:"time"`
	Message string `json:"message"`
}

type saved struct {
	Favorites []string             `json:"favorites"`
	Recent    []string             `json:"recent"`
	History   []event              `json:"history"`
	Latency   map[string]int       `json:"latency"`
	Measured  map[string]time.Time `json:"measured"`
	Last      string               `json:"last"`
}

type dashboard struct {
	saved
	Status vpn.Status `json:"status"`
	Since  string     `json:"since"`
	Busy   string     `json:"busy"`
	Error  string     `json:"error"`
	Source string     `json:"source"`
	Mock   bool       `json:"mock"`
	Auth   string     `json:"auth"`
}

type controller interface {
	Status(context.Context) (vpn.Status, error)
	Switch(context.Context, vpn.Selection) error
	Control(context.Context, string) error
}

type application struct {
	mu          sync.Mutex
	jobs        sync.WaitGroup
	state       dashboard
	client      controller
	path, file  string
	concurrency int
	servers     []catalog.Server
	changed     chan struct{}
	lastLoad    time.Time
	restored    bool
	pollError   string
}

func newApp(c controller, dir, path string, mock bool, auth string, concurrency int) (*application, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	a := &application{client: c, path: path, file: filepath.Join(dir, "state.json"), concurrency: concurrency, changed: make(chan struct{}), servers: []catalog.Server{}}
	s := &a.state
	s.Auth, s.Mock, s.Status.State = auth, mock, "connecting"
	s.saved = saved{Favorites: []string{}, Recent: []string{}, History: []event{}, Latency: map[string]int{}, Measured: map[string]time.Time{}}
	b, err := os.ReadFile(a.file)
	if err == nil {
		if json.Unmarshal(b, &s.saved) != nil || s.Latency == nil || s.Measured == nil || s.History == nil || s.Favorites == nil || s.Recent == nil {
			return nil, errors.New("invalid state.json, refusing to overwrite it")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	a.expire()
	return a, nil
}

func (a *application) save() error {
	data, err := json.MarshalIndent(a.state.saved, "", "  ")
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(a.file), ".state-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(append(data, '\n'))
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), a.file)
}

func (a *application) persist() {
	if err := a.save(); err != nil {
		log.Printf("cannot save state.json: %v", err)
		a.state.Error = "Cannot save state.json. Check data directory permissions."
	}
}

func (a *application) expire() {
	for id := range a.state.Latency {
		if time.Since(a.state.Measured[id]) > 15*time.Minute {
			delete(a.state.Latency, id)
			delete(a.state.Measured, id)
		}
	}
}

func (a *application) notify() { close(a.changed); a.changed = make(chan struct{}) }
func now() string              { return time.Now().UTC().Format(time.RFC3339) }
func (a *application) record(msg string) {
	h := append([]event{{now(), msg}}, a.state.History...)
	a.state.History = h[:min(100, len(h))]
}

func (a *application) poll(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		a.syncStatus(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (a *application) syncStatus(ctx context.Context) {
	a.mu.Lock()
	if a.state.Busy != "" {
		a.mu.Unlock()
		return
	}
	generation := a.changed
	a.mu.Unlock()
	deadline, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	status, err := a.client.Status(deadline)
	a.mu.Lock()
	defer a.mu.Unlock()
	if generation != a.changed {
		return
	}
	defer a.notify()
	a.expire()
	s := &a.state
	if err != nil {
		a.pollError = err.Error()
		s.Status.Healthy = false
		s.Status.State = "unknown"
		s.Status.IP = ""
		s.Status.Port = 0
		s.Since = ""
		return
	}
	a.pollError = ""
	changed := s.Status.Provider != status.Provider || s.Status.Protocol != status.Protocol
	if changed {
		a.lastLoad = time.Time{}
		a.servers = []catalog.Server{}
		s.Source = ""
	}
	if changed || time.Since(a.lastLoad) > time.Minute {
		rows, source, e := catalog.Load(a.path, status.Provider, status.Protocol, s.Mock)
		if e != nil {
			a.pollError = fmt.Sprintf("Server list unavailable: %v", e)
		} else {
			a.servers, s.Source, a.lastLoad = rows, source, time.Now()
		}
	}
	if status.State != "connected" {
		s.Since = ""
	} else if s.Since == "" || s.Status.IP != status.IP || s.Status.Hostname != status.Hostname {
		s.Since = now()
	}
	if status.State != s.Status.State {
		a.record("VPN " + status.State)
		a.persist()
	}
	// Public-IP providers can omit the city and region. Use the selected
	// catalog entry only when geolocation is entirely unavailable.
	if status.Hostname != "" && status.Country == "" && status.Region == "" && status.City == "" {
		for _, row := range a.servers {
			if row.Hostname == status.Hostname {
				status.Country, status.Region, status.City = row.Country, row.Region, row.City
				break
			}
		}
	}
	s.Status = status
	// Reapply a saved target once on startup or after Gluetun resets its
	// settings. Never turn on a deliberately stopped VPN in the background.
	if s.Last != "" && status.State == "connected" && len(a.servers) > 0 {
		row, ok := a.lookup(s.Last)
		if ok && status.Selection.Hostname == row.Hostname {
			a.restored = false
		} else if ok && !a.restored {
			a.restored = true
			a.start("restore", row, nil)
		}
	}
}

func (a *application) lookup(id string) (catalog.Server, bool) {
	for _, s := range a.servers {
		if s.ID == id {
			return s, true
		}
	}
	return catalog.Server{}, false
}

func (a *application) start(action string, row catalog.Server, probes []catalog.Server) {
	a.state.Busy = action
	a.state.Error = ""
	a.notify()
	a.jobs.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var err error
		var results map[string]int
		switch action {
		case "switch", "restore", "random":
			target := vpn.Selection{Hostname: row.Hostname}
			if a.state.Mock {
				target.Country = row.Country
				target.Region = row.Region
				target.City = row.City
			}
			err = a.client.Switch(ctx, target)
		case "probe":
			results = catalog.Probe(ctx, probes, a.concurrency)
		default:
			err = a.client.Control(ctx, action)
		}
		a.mu.Lock()
		s := &a.state
		if err != nil {
			s.Error = err.Error()
			a.record(action + " failed: " + s.Error)
		} else if action == "probe" {
			for k, v := range results {
				s.Latency[k] = v
				s.Measured[k] = time.Now()
			}
		} else if row.ID != "" {
			s.Last = row.ID
			recent := append([]string{row.ID}, slices.DeleteFunc(s.Recent, func(id string) bool { return id == row.ID })...)
			s.Recent = recent[:min(len(recent), 12)]
			s.Since = now()
			a.record("Connected to " + row.Hostname)
		} else {
			if action == "refresh" {
				a.lastLoad = time.Time{}
			} else {
				s.Since = ""
			}
			a.record(action + " completed")
		}
		a.persist()
		s.Busy = ""
		a.mu.Unlock()
		a.syncStatus(context.Background())
	})
}
