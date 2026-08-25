// Package version manages config publish lifecycle and rollback.
package version

import (
	"errors"
	"fmt"

	"github.com/dyl-05/configc/internal/audit"
	"github.com/dyl-05/configc/internal/cache"
	"github.com/dyl-05/configc/internal/clock"
	"github.com/dyl-05/configc/internal/hub"
	"github.com/dyl-05/configc/internal/idgen"
	"github.com/dyl-05/configc/internal/metrics"
	"github.com/dyl-05/configc/internal/model"
	"github.com/dyl-05/configc/internal/store"
	"github.com/dyl-05/configc/internal/validation"
)

// Sentinel errors returned by the version manager.
var (
	ErrVersionNotFound = errors.New("target version not found")
	ErrConflict        = errors.New("publish conflict")
)

// Manager owns publish, rollback and notification wiring.
type Manager struct {
	store      *store.ConfigStore
	hub        *hub.Hub
	cache      *cache.Cache
	clock      clock.Clock
	idgen      *idgen.Generator
	metrics    *metrics.Metrics
	audit      *audit.Log
	operator   string
}

// NewManager wires the version lifecycle.
func NewManager(st *store.ConfigStore, h *hub.Hub, c *cache.Cache, clk clock.Clock, gen *idgen.Generator, m *metrics.Metrics, alog *audit.Log, operator string) *Manager {
	return &Manager{store: st, hub: h, cache: c, clock: clk, idgen: gen, metrics: m, audit: alog, operator: operator}
}

// Publish validates and publishes a new value for a config.
func (m *Manager) Publish(name, value, operator string) (*model.ConfigItem, error) {
	item, err := m.store.Get(name)
	if err != nil {
		return nil, err
	}
	if item.State != model.StateDraft && item.State != model.StatePublished {
		return nil, store.ErrNotPublished
	}
	if err := validation.ValidateValue(item.Kind, value); err != nil {
		return nil, err
	}
	next := m.store.NextVersionNumber(item.ID) + 1
	rec := &model.VersionRecord{
		ID:          m.idgen.Next("ver"),
		ConfigID:    item.ID,
		Number:      next,
		Value:       value,
		State:       model.StatePublished,
		PublishedAt: m.clock.Now(),
		Operator:    operator,
	}
	if err := m.store.AppendVersion(rec); err != nil {
		return nil, err
	}
	updated, ok, err := m.store.Transition(name, item.State, model.StatePublished, item.Version)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrConflict
	}
	if err := m.store.SetValue(name, value); err != nil {
		return nil, err
	}
	m.metrics.VersionsPublished.Add(1)
	m.audit.Record(audit.Entry{At: m.clock.Now(), Operator: m.operator, Action: "publish", Target: name, Detail: value})
	m.hub.Notify(name, next)
	m.cache.InvalidateRefs(m.store, name)
	return updated, nil
}

// Rollback restores a config to a previous historical value.
func (m *Manager) Rollback(name string, toVersion int64, operator string) (*model.ConfigItem, error) {
	item, err := m.store.Get(name)
	if err != nil {
		return nil, err
	}
	if item.State != model.StatePublished {
		return nil, store.ErrNotPublished
	}
	history := m.store.Versions(item.ID)
	var target *model.VersionRecord
	for _, rec := range history {
		if rec.Number == toVersion {
			target = rec
			break
		}
	}
	if target == nil {
		return nil, ErrVersionNotFound
	}
	now := m.clock.Now()
	m.store.MarkRolledBack(item.ID, item.Version, now)
	// Rollback creates a new history record carrying the old value but must not
	// reuse the target version number, or it collides with the existing record
	// and breaks monotonicity for audit reconciliation. Derive the next number
	// the same way Publish does: highest historical number + 1.
	next := m.store.NextVersionNumber(item.ID) + 1
	rec := &model.VersionRecord{
		ID:          m.idgen.Next("ver"),
		ConfigID:    item.ID,
		Number:      next,
		Value:       target.Value,
		State:       model.StatePublished,
		PublishedAt: now,
		Operator:    operator,
	}
	if err := m.store.AppendVersion(rec); err != nil {
		return nil, err
	}
	updated, ok, err := m.store.Transition(name, model.StatePublished, model.StatePublished, item.Version)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrConflict
	}
	if err := m.store.SetValue(name, target.Value); err != nil {
		return nil, err
	}
	m.metrics.Rollbacks.Add(1)
	m.audit.Record(audit.Entry{At: now, Operator: m.operator, Action: "rollback", Target: name, Detail: fmt.Sprintf("to %d", toVersion)})
	m.hub.Notify(name, next)
	m.cache.InvalidateRefs(m.store, name)
	return updated, nil
}
