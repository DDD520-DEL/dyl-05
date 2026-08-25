// Package store keeps config items, version history and snapshots.
package store

import (
	"errors"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dyl-05/configc/internal/clock"
	"github.com/dyl-05/configc/internal/model"
)

// Sentinel errors returned by the config store.
var (
	ErrNotFound      = errors.New("config not found")
	ErrDuplicateName = errors.New("config name already exists")
	ErrConflict      = errors.New("config state conflict")
	ErrNotPublished  = errors.New("config is not published")
)

// ConfigStore is the in-memory config repository.
type ConfigStore struct {
	mu       sync.Mutex
	items    map[string]*model.ConfigItem
	byName   map[string]string
	versions map[string][]*model.VersionRecord
	clock    clock.Clock
}

// NewConfigStore creates an empty store.
func NewConfigStore(c clock.Clock) *ConfigStore {
	return &ConfigStore{
		items:    make(map[string]*model.ConfigItem),
		byName:   make(map[string]string),
		versions: make(map[string][]*model.VersionRecord),
		clock:    c,
	}
}

// Save inserts a new config or overwrites an existing one.
func (s *ConfigStore) Save(item *model.ConfigItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if item.Name == "" {
		return errors.New("config name is required")
	}
	if owner, ok := s.byName[item.Name]; ok && owner != item.ID {
		return ErrDuplicateName
	}
	return s.applyLocked(item)
}

// applyLocked persists a single item assuming the lock is held and the name has
// already been checked for uniqueness. It is shared by Save and SaveBatch so
// the insert/update semantics stay identical across both entry points.
func (s *ConfigStore) applyLocked(item *model.ConfigItem) error {
	existing, ok := s.items[item.ID]
	if !ok {
		cp := item.Clone()
		if cp.Env == "" {
			cp.Env = "prod"
		}
		cp.CreatedAt = s.clock.Now()
		cp.UpdatedAt = cp.CreatedAt
		s.items[cp.ID] = cp
		s.byName[cp.Name] = cp.ID
		return nil
	}
	existing.Name = item.Name
	existing.Env = item.Env
	existing.Kind = item.Kind
	existing.Value = item.Value
	existing.Refs = append([]string(nil), item.Refs...)
	existing.UpdatedAt = s.clock.Now()
	s.byName[existing.Name] = existing.ID
	return nil
}

// SaveBatch atomically persists a group of configs. The whole batch is
// validated against the committed state and against itself before any item is
// written, so on the first name conflict (against an existing config or
// another item in the same batch) nothing is persisted and the store is left
// untouched. This keeps a batch import all-or-nothing instead of leaving the
// leading items behind when a later one collides.
func (s *ConfigStore) SaveBatch(items []*model.ConfigItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Validate every name up front: each must be unique both against the
	// committed store and against names already claimed earlier in this batch.
	claimed := make(map[string]string, len(items))
	for _, item := range items {
		if item == nil {
			return errors.New("config item is required")
		}
		if item.Name == "" {
			return errors.New("config name is required")
		}
		if owner, ok := s.byName[item.Name]; ok && owner != item.ID {
			return ErrDuplicateName
		}
		if owner, ok := claimed[item.Name]; ok && owner != item.ID {
			return ErrDuplicateName
		}
		claimed[item.Name] = item.ID
	}
	// All names checked out: commit the batch. applyLocked cannot fail for
	// uniqueness reasons here, so a partial write is impossible.
	for _, item := range items {
		if err := s.applyLocked(item); err != nil {
			return err
		}
	}
	return nil
}

// Get resolves a config by name.
func (s *ConfigStore) Get(name string) (*model.ConfigItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.byName[name]
	if !ok {
		return nil, ErrNotFound
	}
	return s.items[id].Clone(), nil
}

// List returns all configs sorted by name.
func (s *ConfigStore) List() []*model.ConfigItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*model.ConfigItem, 0, len(s.items))
	for _, item := range s.items {
		out = append(out, item.Clone())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Count returns the number of registered configs.
func (s *ConfigStore) Count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.items)
}

// ListByEnv returns configs belonging to an environment.
func (s *ConfigStore) ListByEnv(env string) []*model.ConfigItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []*model.ConfigItem
	for _, item := range s.items {
		if item.Env == env {
			out = append(out, item.Clone())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Search returns configs whose name, kind or value contains the query.
func (s *ConfigStore) Search(query string) []*model.ConfigItem {
	s.mu.Lock()
	defer s.mu.Unlock()
	q := strings.ToLower(strings.TrimSpace(query))
	var out []*model.ConfigItem
	for _, item := range s.items {
		if q == "" ||
			strings.Contains(strings.ToLower(item.Name), q) ||
			strings.Contains(strings.ToLower(item.Kind), q) ||
			strings.Contains(strings.ToLower(item.Value), q) {
			out = append(out, item.Clone())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Exists reports whether a config name is registered.
func (s *ConfigStore) Exists(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.byName[name]
	return ok
}

// Delete removes a config and its name binding.
func (s *ConfigStore) Delete(name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.byName[name]
	if !ok {
		return ErrNotFound
	}
	delete(s.items, id)
	delete(s.byName, name)
	return nil
}

// InverseRefs returns names of configs that reference the given name.
func (s *ConfigStore) InverseRefs(name string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for _, item := range s.items {
		for _, ref := range item.Refs {
			if ref == name {
				out = append(out, item.Name)
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// Transition performs a guarded state change with an optional version check.
func (s *ConfigStore) Transition(name string, from, to model.ConfigState, expectedVersion int64) (*model.ConfigItem, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.byName[name]
	if !ok {
		return nil, false, ErrNotFound
	}
	item := s.items[id]
	if item.State != from {
		return nil, false, nil
	}
	if expectedVersion >= 0 && item.Version != expectedVersion {
		return nil, false, nil
	}
	item.State = to
	item.Version++
	item.UpdatedAt = s.clock.Now()
	return item.Clone(), true, nil
}

// SetValue updates the current value of a config.
func (s *ConfigStore) SetValue(name, value string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.byName[name]
	if !ok {
		return ErrNotFound
	}
	s.items[id].Value = value
	s.items[id].UpdatedAt = s.clock.Now()
	return nil
}

// AppendVersion stores one immutable history record.
func (s *ConfigStore) AppendVersion(rec *model.VersionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.versions[rec.ConfigID] = append(s.versions[rec.ConfigID], rec)
	return nil
}

// Versions returns the full history of a config ordered by number.
func (s *ConfigStore) Versions(configID string) []*model.VersionRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.versions[configID]
	out := make([]*model.VersionRecord, 0, len(list))
	for _, rec := range list {
		cp := *rec
		out = append(out, &cp)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Number < out[j].Number })
	return out
}

// NextVersionNumber returns the highest historical version number of a config.
func (s *ConfigStore) NextVersionNumber(configID string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	var max int64
	for _, rec := range s.versions[configID] {
		if rec.Number > max {
			max = rec.Number
		}
	}
	return max
}

// MarkRolledBack stamps the given version record as rolled back.
func (s *ConfigStore) MarkRolledBack(configID string, number int64, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, rec := range s.versions[configID] {
		if rec.Number == number {
			rec.State = model.StateRolledBack
			rec.RolledBackAt = at
			return
		}
	}
}

// PurgeVersionsBefore removes history records published strictly before the cutoff.
func (s *ConfigStore) PurgeVersionsBefore(configID string, cutoff time.Time) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.versions[configID]
	kept := list[:0]
	removed := 0
	for _, rec := range list {
		if rec.PublishedAt.Before(cutoff) {
			removed++
			continue
		}
		kept = append(kept, rec)
	}
	if len(kept) == 0 {
		delete(s.versions, configID)
	} else {
		s.versions[configID] = kept
	}
	return removed
}

// CountVersions returns the total number of stored version records.
func (s *ConfigStore) CountVersions() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0
	for _, list := range s.versions {
		total += len(list)
	}
	return total
}

// Reset clears all configs and history; used by tests.
func (s *ConfigStore) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items = make(map[string]*model.ConfigItem)
	s.byName = make(map[string]string)
	s.versions = make(map[string][]*model.VersionRecord)
}
