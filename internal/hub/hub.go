// Package hub manages subscriptions and change push events.
package hub

import (
	"errors"
	"sync"
	"time"

	"github.com/dyl-05/configc/internal/clock"
	"github.com/dyl-05/configc/internal/idgen"
	"github.com/dyl-05/configc/internal/metrics"
	"github.com/dyl-05/configc/internal/model"
)

// ErrNotSubscribed is returned when a client is unknown.
var ErrNotSubscribed = errors.New("client not subscribed")

// Hub tracks subscriptions and per-client push queues.
type Hub struct {
	mu      sync.Mutex
	subs    map[string]*model.Subscription
	byConfig map[string][]string
	events  map[string][]*model.PushEvent
	clock   clock.Clock
	idgen   *idgen.Generator
	metrics *metrics.Metrics
	window  time.Duration
}

// NewHub creates an empty subscription hub.
func NewHub(c clock.Clock, gen *idgen.Generator, m *metrics.Metrics, window time.Duration) *Hub {
	return &Hub{
		subs:     make(map[string]*model.Subscription),
		byConfig: make(map[string][]string),
		events:   make(map[string][]*model.PushEvent),
		clock:    c,
		idgen:    gen,
		metrics:  m,
		window:   window,
	}
}

// Subscribe registers or replaces a client subscription for a config.
func (h *Hub) Subscribe(configName, clientID, address string) (*model.Subscription, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.clock.Now()
	existing, ok := h.subs[clientID]
	if ok {
		existing.ConfigName = configName
		existing.Address = address
		existing.LastHeartbeat = now
		existing.Generation++
		existing.Active = true
		return existing.Clone(), nil
	}
	sub := &model.Subscription{
		ID:            h.idgen.Next("sub"),
		ConfigName:    configName,
		ClientID:      clientID,
		Address:       address,
		LastHeartbeat: now,
		RegisteredAt:  now,
		Generation:    1,
		Active:        true,
	}
	h.subs[clientID] = sub
	h.byConfig[configName] = append(h.byConfig[configName], clientID)
	return sub.Clone(), nil
}

// Heartbeat refreshes a client liveness and marks the subscription active.
func (h *Hub) Heartbeat(clientID string, now time.Time) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	sub, ok := h.subs[clientID]
	if !ok {
		return ErrNotSubscribed
	}
	sub.LastHeartbeat = now
	sub.Active = true
	return nil
}

// Offline returns client ids whose heartbeat is older than the window.
func (h *Hub) Offline(now time.Time, window time.Duration) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	cutoff := now.Add(-window)
	var out []string
	for id, sub := range h.subs {
		if sub.LastHeartbeat.Before(cutoff) {
			out = append(out, id)
		}
	}
	return out
}

// ReconnectInfo reports whether the next heartbeat for clientID is a reconnect
// and, when it is, the config the client is subscribed to. A client is
// reconnecting when its last heartbeat predates the liveness window — the same
// staleness Notify uses to skip offline subscribers — meaning it may have
// missed publishes while away and needs the current full version replayed.
// Callers resolve the published version themselves and feed it to Reconnect.
// A missing subscription reports no reconnect.
func (h *Hub) ReconnectInfo(clientID string, now time.Time) (configName string, reconnected bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	sub, ok := h.subs[clientID]
	if !ok {
		return "", false
	}
	return sub.ConfigName, now.Sub(sub.LastHeartbeat) > h.window
}

// Notify enqueues a change event for every active subscription of a config.
func (h *Hub) Notify(configName string, version int64) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.clock.Now()
	enqueued := 0
	for _, clientID := range h.byConfig[configName] {
		sub, ok := h.subs[clientID]
		if !ok || !sub.Active || now.Sub(sub.LastHeartbeat) > h.window {
			continue
		}
		h.events[clientID] = append(h.events[clientID], &model.PushEvent{
			ID:         h.idgen.Next("evt"),
			ConfigName: configName,
			ClientID:   clientID,
			Version:    version,
			CreatedAt:  now,
		})
		enqueued++
	}
	h.metrics.PushesDelivered.Add(int64(enqueued))
	return enqueued
}

// RequeueExpired re-queues unacked events older than maxAge and drops exhausted ones.
func (h *Hub) RequeueExpired(maxAge time.Duration, maxAttempts int) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.clock.Now()
	requeued := 0
	for clientID, list := range h.events {
		kept := list[:0]
		for _, ev := range list {
			if !ev.AckedAt.IsZero() {
				kept = append(kept, ev)
				continue
			}
			if now.Sub(ev.CreatedAt) > maxAge {
				ev.Attempts++
				if ev.Attempts >= maxAttempts {
					h.metrics.PushesDropped.Add(1)
					continue
				}
				ev.CreatedAt = now
				requeued++
			}
			kept = append(kept, ev)
		}
		if len(kept) == 0 {
			delete(h.events, clientID)
		} else {
			h.events[clientID] = kept
		}
	}
	return requeued
}

// Reconnect enqueues the current full version for a client after it returns.
func (h *Hub) Reconnect(clientID, configName string, version int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.clock.Now()
	h.events[clientID] = append(h.events[clientID], &model.PushEvent{
		ID:         h.idgen.Next("evt"),
		ConfigName: configName,
		ClientID:   clientID,
		Version:    version,
		CreatedAt:  now,
	})
}

// Deliver pops all pending events for a client.
func (h *Hub) Deliver(clientID string) []*model.PushEvent {
	h.mu.Lock()
	defer h.mu.Unlock()
	pending := h.events[clientID]
	h.events[clientID] = nil
	out := make([]*model.PushEvent, 0, len(pending))
	for _, ev := range pending {
		cp := *ev
		cp.AckedAt = h.clock.Now()
		out = append(out, &cp)
	}
	return out
}

// Remove deletes a subscription and its queued events.
func (h *Hub) Remove(clientID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	sub, ok := h.subs[clientID]
	if !ok {
		return ErrNotSubscribed
	}
	delete(h.subs, clientID)
	list := h.byConfig[sub.ConfigName]
	filtered := list[:0]
	for _, id := range list {
		if id != clientID {
			filtered = append(filtered, id)
		}
	}
	if len(filtered) == 0 {
		delete(h.byConfig, sub.ConfigName)
	} else {
		h.byConfig[sub.ConfigName] = filtered
	}
	delete(h.events, clientID)
	return nil
}

// Subscriptions returns a snapshot of the registry.
func (h *Hub) Subscriptions() []*model.Subscription {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]*model.Subscription, 0, len(h.subs))
	for _, sub := range h.subs {
		cp := sub.Clone()
		out = append(out, cp)
	}
	return out
}

// CountSubscriptions returns the size of the subscription registry.
func (h *Hub) CountSubscriptions() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

// StatConfig returns the subscriber count for one config.
func (h *Hub) StatConfig(configName string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.byConfig[configName])
}

// Pending returns the number of queued events for a client.
func (h *Hub) Pending(clientID string) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.events[clientID])
}

// TotalPending returns the sum of all queued push events.
func (h *Hub) TotalPending() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	total := 0
	for _, list := range h.events {
		total += len(list)
	}
	return total
}
