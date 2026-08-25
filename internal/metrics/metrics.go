// Package metrics records lightweight counters for config center operations.
package metrics

import "sync/atomic"

// Metrics aggregates atomic counters.
type Metrics struct {
	ConfigsWritten  atomic.Int64
	VersionsPublished atomic.Int64
	Rollbacks       atomic.Int64
	PushesDelivered atomic.Int64
	PushesDropped   atomic.Int64
}

// New returns an empty metrics set.
func New() *Metrics {
	return &Metrics{}
}
