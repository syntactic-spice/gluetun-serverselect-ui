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

type savedSelection struct {
	// Keep the user's list separate from the selectors added to pin a row.
	Browse    *vpn.Filters `json:"browse,omitempty"`
	Provider  string       `json:"provider"`
	Protocol  string       `json:"protocol"`
	Transport string       `json:"transport"`
	Mock      bool         `json:"mock"`
	Filters   vpn.Filters  `json:"filters"`
}

type saved struct {
	ThemeOverride    string               `json:"themeOverride,omitempty"`
	ThemeMode        string               `json:"themeMode,omitempty"`
	LabelOverride    string               `json:"labelOverride,omitempty"`
	RestoreOnStartup bool                 `json:"restoreOnStartup"`
	Previous         *savedSelection      `json:"previous,omitempty"`
	Favorites        []string             `json:"favorites"`
	Recent           []string             `json:"recent"`
	History          []event              `json:"history"`
	Latency          map[string]int       `json:"latency"`
	Measured         map[string]time.Time `json:"measured"`
	Last             string               `json:"last"`
}

func (p *savedSelection) compatible(s dashboard) bool {
	return p != nil && p.Provider == s.Status.Provider && p.Protocol == s.Status.Protocol && p.Transport == s.Status.Transport && p.Mock == s.Mock
}

type dashboard struct {
	Browse *vpn.Filters `json:"browse,omitempty"`
	saved
	Probe           *probeProgress `json:"probe,omitempty"`
	ActiveID        string         `json:"activeId"`
	CatalogSession  uint64         `json:"catalogSession"`
	CatalogRevision uint64         `json:"catalogRevision"`
	Status          vpn.Status     `json:"status"`
	Since           string         `json:"since"`
	Busy            string         `json:"busy"`
	Error           string         `json:"error"`
	Source          string         `json:"source"`
	Mock            bool           `json:"mock"`
	InstanceLabel   string         `json:"instanceLabel,omitempty"`
	InstanceTheme   string         `json:"instanceTheme,omitempty"`
	Auth            string         `json:"auth"`
}

type controller interface {
	Status(context.Context) (vpn.Status, error)
	SwitchFiltered(context.Context, vpn.Filters, vpn.Status, bool) error
	Random(context.Context, vpn.Filters, vpn.Status) error
	Control(context.Context, string) error
}

type application struct {
	mu               sync.Mutex
	jobs             sync.WaitGroup
	state            dashboard
	client           controller
	path, file       string
	probeContext     context.Context
	cancelProbe      context.CancelFunc
	statusGeneration uint64
	concurrency      int
	servers          []catalog.Server
	changed          chan struct{}
	lastLoad         time.Time
	restorePending   bool
	controlOffline   bool
	pollError        string
	startupTimeout   bool
}

func newApp(c controller, dir, path string, mock bool, auth string, concurrency int) (*application, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	a := &application{probeContext: context.Background(), client: c, path: path, file: filepath.Join(dir, "state.json"), concurrency: concurrency, changed: make(chan struct{}), servers: []catalog.Server{}}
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
	a.restorePending = s.RestoreOnStartup && s.Previous != nil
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
		a.startupTimeout = false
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
	generation := a.statusGeneration
	a.mu.Unlock()
	deadline, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	status, err := a.client.Status(deadline)
	a.mu.Lock()
	defer a.mu.Unlock()
	if generation != a.statusGeneration {
		return
	}
	a.statusGeneration++
	defer a.notify()
	a.expire()
	s := &a.state
	if err != nil {
		// Losing the control API can indicate a Gluetun restart. A failed
		// public IP lookup alone is not a restart.
		if status.Provider == "" {
			a.controlOffline = true
			a.restorePending = s.RestoreOnStartup && s.Previous != nil
		}
		a.pollError = err.Error()
		s.Status.Healthy = false
		s.Status.State = "unknown"
		s.ActiveID = ""
		s.Status.IP = ""
		s.Status.Port = 0
		s.Since = ""
		return
	}
	a.pollError = ""
	// A healthy tunnel resolves a pending startup timeout. It cannot tell us
	// whether a switch succeeded or rolled back to a different server.
	if a.startupTimeout && status.State == "connected" && status.Healthy && status.IP != "" {
		a.startupTimeout = false
		s.Error = ""
	}
	changed := s.Status.Provider != status.Provider || s.Status.Protocol != status.Protocol || s.Status.Transport != status.Transport
	if changed || a.controlOffline {
		a.controlOffline = false
		if a.cancelProbe != nil {
			a.cancelProbe()
		}
		s.CatalogSession++
		a.lastLoad = time.Time{}
		a.servers = []catalog.Server{}
		s.Source = ""
	}
	if changed || time.Since(a.lastLoad) > time.Minute {
		rows, source, e := catalog.Load(a.path, status.Provider, status.Protocol, s.Mock, status.Transport)
		if e != nil {
			a.pollError = fmt.Sprintf("Server list unavailable: %v", e)
		} else {
			s.CatalogRevision++
			a.servers, s.Source, a.lastLoad = rows, source, time.Now()
		}
	}
	if s.Mock && status.State == "connected" {
		// Simulate the endpoint chosen by the mock tunnel without modifying
		// its settings. Keep the demo's initial Amsterdam connection stable.
		matches := matcher(status.Filters)
		for _, row := range a.servers {
			if !matches(row) {
				continue
			}
			status.Hostname = row.Hostname
			if row.Hostname == "nl-001.windscribe.example" {
				break
			}
		}
	}
	if status.State != "connected" {
		s.Since = ""
	} else if s.Since == "" || s.Status.IP != status.IP || s.Status.Hostname != status.Hostname || s.Status.Selection != status.Selection {
		s.Since = now()
	}
	if status.State != s.Status.State {
		a.record("VPN " + status.State)
		a.persist()
	}
	s.ActiveID = ""
	if status.State == "connected" {
		current := status.Filters
		if s.Mock && status.Hostname != "" {
			current.Hostnames = []string{status.Hostname}
		}
		if row, ok := uniqueMatch(a.servers, current); ok {
			s.ActiveID = row.ID
			if s.Mock || (status.Country == "" && status.Region == "" && status.City == "") {
				status.Country, status.Region, status.City = row.Country, row.Region, row.City
			}
		}
	}
	s.Status = status
	a.restoreSelection()
}

// Called under the application lock. Consume each startup once so that later
// edits through the Gluetun API remain in effect.
func (a *application) restoreSelection() {
	s := &a.state
	if !a.restorePending {
		return
	}
	status, prev := s.Status, s.Previous
	if status.State == "disconnected" || !s.RestoreOnStartup || prev == nil {
		a.restorePending = false
		return
	}
	if !status.Running || len(a.servers) == 0 {
		return
	}
	a.restorePending = false
	if !prev.compatible(*s) || prev.Filters.Equal(status.Filters) {
		return
	}
	var row catalog.Server
	var target vpn.Filters
	var ok bool
	if s.Last == "" {
		target, ok = randomFilters(a.servers, prev.Filters, nil)
	} else if row, ok = a.lookup(s.Last); ok {
		target, ok = selectionFor(a.servers, row, prev.Filters)
	}
	if !ok {
		a.record("Skipped startup restore because the selection is no longer available")
		a.persist()
		return
	}
	a.start("restore", row, target, nil)
}

func (a *application) lookup(id string) (catalog.Server, bool) {
	for _, s := range a.servers {
		if s.ID == id {
			return s, true
		}
	}
	return catalog.Server{}, false
}

func (a *application) start(action string, row catalog.Server, target vpn.Filters, browse *vpn.Filters) {
	status := a.state.Status
	a.statusGeneration++
	if action != "restore" && action != "refresh" {
		a.restorePending = false
	}
	a.state.Busy = action
	a.startupTimeout = false
	a.state.Error = ""
	a.notify()
	a.jobs.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		var err error
		switch action {
		case "random":
			err = a.client.Random(ctx, target, status)
		case "switch", "restore":
			err = a.client.SwitchFiltered(ctx, target, status, action == "restore")
		default:
			err = a.client.Control(ctx, action)
		}
		a.mu.Lock()
		s := &a.state
		if err == nil && (action == "switch" || action == "random") {
			s.Previous = &savedSelection{Browse: browse, Provider: status.Provider, Protocol: status.Protocol, Transport: status.Transport, Mock: s.Mock, Filters: target}
			s.Last = row.ID
		}
		if action == "restore" {
			s.CatalogSession++
		}
		if err != nil {
			s.Error = err.Error()
			a.startupTimeout = (action == "connect" || action == "reconnect") && errors.Is(err, vpn.ErrStartupTimeout)
			a.record(action + " failed: " + s.Error)
		} else if action == "restore" {
			s.Since = now()
			a.record("Restored previous server selection")
		} else if action == "random" {
			s.Since = now()
			a.record("Connected using Gluetun server selection")
		} else if row.ID != "" {
			recent := append([]string{row.ID}, slices.DeleteFunc(s.Recent, func(id string) bool { return id == row.ID })...)
			s.Recent = recent[:min(len(recent), 12)]
			s.Since = now()
			label := row.Hostname
			if label == "" {
				label = row.City
			} else if row.Name != "" {
				label += " (" + row.Name + ")"
			}
			a.record("Connected to " + label)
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
