// Package retention prunes config version history beyond the keep window.
package retention

import (
	"time"

	"github.com/dyl-05/configc/internal/clock"
	"github.com/dyl-05/configc/internal/store"
)

// Retention removes old version records for every config.
type Retention struct {
	store     *store.ConfigStore
	clock     clock.Clock
	keepWindow time.Duration
}

// New creates a retention policy.
func New(st *store.ConfigStore, c clock.Clock, keepWindow time.Duration) *Retention {
	return &Retention{store: st, clock: c, keepWindow: keepWindow}
}

// PurgeAll removes version records published before now-keepWindow for all configs.
func (r *Retention) PurgeAll() int {
	cutoff := r.clock.Now().Add(-r.keepWindow)
	removed := 0
	for _, item := range r.store.List() {
		removed += r.store.PurgeVersionsBefore(item.ID, cutoff)
	}
	return removed
}

// Purge removes version records of one config before the given cutoff.
func (r *Retention) Purge(configName string, cutoff time.Time) (int, error) {
	item, err := r.store.Get(configName)
	if err != nil {
		return 0, err
	}
	return r.store.PurgeVersionsBefore(item.ID, cutoff), nil
}
