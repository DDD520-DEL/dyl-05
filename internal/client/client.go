// Package client implements the config client pull and watch behaviour.
package client

import (
	"errors"

	"github.com/dyl-05/configc/internal/cache"
	"github.com/dyl-05/configc/internal/clock"
	"github.com/dyl-05/configc/internal/hub"
	"github.com/dyl-05/configc/internal/model"
	"github.com/dyl-05/configc/internal/store"
)

// ErrNotPublished is returned when pulling a non-published config.
var ErrNotPublished = errors.New("config not published")

// Client pulls published configs and consumes watch events.
type Client struct {
	hub      *hub.Hub
	cache    *cache.Cache
	store    *store.ConfigStore
	clock    clock.Clock
	clientID string
}

// New creates a client bound to the given id.
func New(h *hub.Hub, c *cache.Cache, st *store.ConfigStore, clk clock.Clock, clientID string) *Client {
	return &Client{hub: h, cache: c, store: st, clock: clk, clientID: clientID}
}

// Pull returns the current published config and records the observed version.
func (c *Client) Pull(configName string) (*model.ConfigItem, error) {
	item, err := c.store.Get(configName)
	if err != nil {
		return nil, err
	}
	if item.State != model.StatePublished {
		return nil, ErrNotPublished
	}
	c.cache.Set(c.clientID, configName, item.Version)
	return item, nil
}

// Refresh pulls a config and reports whether its version changed.
func (c *Client) Refresh(configName string) (bool, int64, error) {
	before, had := c.cache.Get(c.clientID, configName)
	item, err := c.Pull(configName)
	if err != nil {
		return false, 0, err
	}
	if !had {
		return true, item.Version, nil
	}
	return item.Version != before, item.Version, nil
}

// Watch delivers pending events and applies cache invalidation.
func (c *Client) Watch(fn func(configName string, version int64)) int {
	events := c.hub.Deliver(c.clientID)
	for _, ev := range events {
		c.cache.InvalidateOne(c.clientID, ev.ConfigName)
		if fn != nil {
			fn(ev.ConfigName, ev.Version)
		}
	}
	return len(events)
}

// PullResolved returns the config plus the values of every referenced config.
func (c *Client) PullResolved(configName string) (map[string]string, int64, error) {
	item, err := c.Pull(configName)
	if err != nil {
		return nil, 0, err
	}
	resolved := map[string]string{configName: item.Value}
	for _, ref := range item.Refs {
		refItem, err := c.store.Get(ref)
		if err != nil {
			return nil, 0, err
		}
		if refItem.State != model.StatePublished {
			return nil, 0, ErrNotPublished
		}
		resolved[ref] = refItem.Value
	}
	return resolved, item.Version, nil
}

// CachedVersion exposes the client cache for observability.
func (c *Client) CachedVersion(configName string) (int64, bool) {
	return c.cache.Get(c.clientID, configName)
}
