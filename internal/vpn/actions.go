package vpn

import (
	"context"
	"errors"
	"fmt"
	"time"
)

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
func (c *Client) verify(ctx context.Context, running bool) error {
	return c.wait(ctx, func() (bool, error) {
		state, err := c.state(ctx)
		if err != nil {
			return false, err
		}
		if !running {
			return state == "stopped", nil
		}
		if state != "running" {
			return false, nil
		}
		var ip publicIP
		if err := c.call(ctx, "publicip/ip", nil, &ip); err != nil {
			return false, err
		}
		return validIP(ip.IP), nil
	})
}

func (c *Client) setRunning(ctx context.Context, running bool) error {
	desired := "stopped"
	if running {
		desired = "running"
	}
	if err := c.call(ctx, "vpn/status", loop{desired}, nil); err != nil {
		return err
	}
	return c.verify(ctx, running)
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

func (c *Client) apply(ctx context.Context, desired filters, running, restart bool) error {
	ctx, cancel := context.WithTimeout(ctx, c.attempt)
	defer cancel()
	// A changed PUT already restarts the VPN. Unchanged settings leave it
	// untouched, so an explicit restart is needed when retrying the same target.
	patch := map[string]any{"provider": map[string]any{"server_selection": desired.normalized()}}
	if err := c.call(ctx, "vpn/settings", patch, nil); err != nil {
		return err
	}
	cfg, err := c.settings(ctx)
	if err != nil {
		return err
	}
	if !cfg.Provider.Filters.equal(desired) {
		return errors.New("Gluetun did not apply the requested server filters")
	}
	if !running {
		return c.setRunning(ctx, false)
	}
	if restart {
		if err := c.setRunning(ctx, false); err != nil {
			return err
		}
	}
	state, err := c.state(ctx)
	if err != nil {
		return err
	}
	if state == "stopped" {
		return c.setRunning(ctx, true)
	}
	return c.verify(ctx, true)
}

func rejected(err error) bool {
	var re responseError
	return errors.As(err, &re) && re.method == "PUT" && re.path == "vpn/settings" && re.code >= 400 && re.code < 500
}

// Switch retries once and restores the original multi-value filters on failure.
// Rollback has its own deadline so that closing the browser cannot abort it.
func (c *Client) Switch(ctx context.Context, s Selection) error {
	if s == (Selection{}) {
		return errors.New("choose a server or location")
	}
	c.mutations.Lock()
	defer c.mutations.Unlock()
	before, err := c.settings(ctx)
	if err != nil {
		return err
	}
	state, err := c.state(ctx)
	if err != nil {
		return err
	}
	previous, target := *before.Provider.Filters, s.filters()
	err = c.apply(ctx, target, true, false)
	if err == nil || rejected(err) {
		return err
	}
	if ctx.Err() == nil {
		err = c.apply(ctx, target, true, true)
		if err == nil {
			return nil
		}
	}
	if rollback := c.apply(context.WithoutCancel(ctx), previous, state != "stopped", false); rollback != nil {
		return fmt.Errorf("switch failed (%w), restoring previous selection failed (%v)", err, rollback)
	}
	return fmt.Errorf("switch failed (%w), previous selection restored", err)
}
