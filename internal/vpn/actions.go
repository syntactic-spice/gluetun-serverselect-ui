package vpn

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// ErrStartupTimeout identifies a wait that a later healthy poll can resolve.
var ErrStartupTimeout = errors.New("timed out waiting for VPN startup")

func (c *Client) wait(ctx context.Context, ready func() (bool, error)) error {
	for {
		ok, err := ready()
		if err != nil {
			return err
		}
		if ok {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(c.poll):
		}
	}
}

// Gluetun marks its process running before the tunnel is usable, and clears
// public_ip on teardown. Wait for both signals before reporting success.
func (c *Client) verify(ctx context.Context, running, recoverStopped bool) error {
	stoppedPolls := 0
	waitingFor := "VPN status"
	err := c.wait(ctx, func() (bool, error) {
		state, err := c.state(ctx)
		if err != nil {
			return false, err
		}
		if !running {
			waitingFor = "VPN to stop"
			return state == "stopped", nil
		}
		// Gluetun can briefly report stopped while its health checker restarts
		// a tunnel. Only intervene after repeated stopped responses, once per
		// settings change. Never stop a tunnel that is starting or running.
		if state == "stopped" {
			stoppedPolls++
		} else {
			stoppedPolls = 0
		}
		if state != "running" {
			waitingFor = fmt.Sprintf("VPN to reach running state (last status: %.32s)", state)
			if recoverStopped && stoppedPolls >= 3 {
				recoverStopped = false
				if err := c.call(ctx, "vpn/status", loop{"running"}, nil); err != nil {
					return false, fmt.Errorf("starting stopped VPN: %w", err)
				}
			}
			return false, nil
		}
		waitingFor = "public IP after VPN startup (check Gluetun health, DNS and public IP logs)"
		var ip publicIP
		if err := c.call(ctx, "publicip/ip", nil, &ip); err != nil {
			return false, err
		}
		return validIP(ip.IP), nil
	})
	if errors.Is(err, context.DeadlineExceeded) {
		if running {
			return fmt.Errorf("%w (%s): %w", ErrStartupTimeout, waitingFor, err)
		}
		return fmt.Errorf("timed out waiting for %s: %w", waitingFor, err)
	}
	return err
}

func (c *Client) setRunning(ctx context.Context, running bool) error {
	desired := "stopped"
	if running {
		desired = "running"
	}
	if err := c.call(ctx, "vpn/status", loop{desired}, nil); err != nil {
		return err
	}
	return c.verify(ctx, running, false)
}

func (c *Client) Control(ctx context.Context, action string) error {
	c.mutations.Lock()
	defer c.mutations.Unlock()
	timeout := 45 * time.Second
	if action == "refresh" {
		timeout = 90 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	switch action {
	case "refresh":
		if err := c.call(ctx, "updater/status", loop{"running"}, nil); err != nil {
			return err
		}
		return c.wait(ctx, func() (bool, error) {
			var result loop
			if err := c.call(ctx, "updater/status", nil, &result); err != nil {
				return false, err
			}
			switch result.Status {
			case "completed":
				return true, nil
			case "starting", "running":
				return false, nil
			default:
				return false, errors.New("Gluetun server update failed")
			}
		})
	case "disconnect":
		return c.setRunning(ctx, false)
	case "reconnect":
		if err := c.setRunning(ctx, false); err != nil {
			return err
		}
		fallthrough
	case "connect":
		return c.setRunning(ctx, true)
	default:
		return errors.New("unknown VPN action")
	}
}

// Recheck the catalog identity before a switch, retry or rollback. Gluetun
// may have restarted with a different provider since the last dashboard poll.
type catalogIdentity struct {
	provider, protocol, transport string
}

func (id catalogIdentity) read(ctx context.Context, c *Client) (Filters, error) {
	cfg, err := c.settings(ctx)
	if err != nil {
		return Filters{}, err
	}
	if id.provider != cfg.Provider.Name || id.protocol != cfg.Type || id.transport != cfg.transport() {
		return Filters{}, errors.New("Gluetun provider or protocol changed, refresh the server list")
	}
	return cfg.Provider.Selection.Filters, nil
}

// Gluetun restarts automatically on settings changes. A lost PUT response
// can leave a restart in progress, so reconcile before repeating a write.
func (c *Client) apply(ctx context.Context, id catalogIdentity, desired Filters, running bool, known *Filters, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if known == nil {
		current, err := id.read(ctx, c)
		if err != nil {
			return fmt.Errorf("reading current filters: %w", err)
		}
		known = &current
	}
	if !known.Equal(desired) {
		patch := map[string]any{"provider": map[string]any{"server_selection": desired.normalized()}}
		if err := c.call(ctx, "vpn/settings", patch, nil); err != nil {
			return fmt.Errorf("applying server filters: %w", err)
		}
		current, err := id.read(ctx, c)
		if err != nil {
			return fmt.Errorf("checking server filters: %w", err)
		}
		if !current.Equal(desired) {
			return errors.New("Gluetun did not apply the requested server filters")
		}
	}
	if running {
		return c.verify(ctx, true, true)
	}
	state, err := c.state(ctx)
	if err != nil {
		return fmt.Errorf("checking VPN status: %w", err)
	}
	if state != "stopped" {
		return c.setRunning(ctx, false)
	}
	return nil
}

func rejected(err error) bool {
	var re responseError
	return errors.As(err, &re) && re.method == "PUT" && re.path == "vpn/settings" && re.code >= 400 && re.code < 500
}

// SwitchFiltered retries once and restores the original multi-value filters on failure.
// Rollback has its own deadline so that closing the browser cannot abort it.
func (c *Client) SwitchFiltered(ctx context.Context, target Filters, observed Status, restore bool) error {
	// Restoring Random also permits feature-only or empty filters.
 if !restore && target.selection() == (Selection{}) {
		return errors.New("choose a server or location")
	}
	return c.switchSettings(ctx, target, observed, restore, false)
}

// Random permits an empty selection (all servers) and feature-only filters.
func (c *Client) Random(ctx context.Context, target Filters, observed Status) error {
	return c.switchSettings(ctx, target, observed, false, true)
}

func (c *Client) switchSettings(ctx context.Context, target Filters, observed Status, restore, random bool) error {
	c.mutations.Lock()
	defer c.mutations.Unlock()
	id := catalogIdentity{observed.Provider, observed.Protocol, observed.Transport}
	previous, err := id.read(ctx, c)
	if err != nil {
		return err
	}
	state, err := c.state(ctx)
	if err != nil {
		return err
	}
	// An automatic restore must yield to an external configuration change
	// or disconnect since the dashboard's last successful poll.
	if restore && (state != "running" || !previous.Equal(observed.Filters)) {
		return errors.New("skipped restore because Gluetun settings or state changed")
	}
	// Gluetun ignores unchanged settings, so explicitly reconnect for a
	// fresh choice when Random is repeated with the same filters.
	if random && previous.Equal(target) {
		if state != "stopped" {
			err = c.setRunning(ctx, false)
		}
		if err == nil {
			err = c.setRunning(ctx, true)
		}
	} else {
		err = c.apply(ctx, id, target, true, &previous, c.attempt)
	}
	if err == nil || rejected(err) {
		return err
	}
	if ctx.Err() == nil {
		err = c.apply(ctx, id, target, true, nil, c.attempt)
		if err == nil {
			return nil
		}
	}
	if rollback := c.apply(context.WithoutCancel(ctx), id, previous, state != "stopped", nil, 2*c.attempt); rollback != nil {
		return fmt.Errorf("switch failed (%w), restoring previous selection failed (%v)", err, rollback)
	}
	return fmt.Errorf("switch failed (%w), previous selection restored", err)
}
