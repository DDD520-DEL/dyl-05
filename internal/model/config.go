// Package model defines the domain types for the distributed config center.
package model

import "time"

// ConfigState is the publish lifecycle state of a config item.
type ConfigState string

const (
	StateDraft      ConfigState = "draft"
	StatePublished  ConfigState = "published"
	StateRolledBack ConfigState = "rolled_back"
)

// ConfigItem is one named configuration entry.
type ConfigItem struct {
	ID        string
	Name      string
	Env       string
	Kind      string // "int", "bool", "json" or "text"
	Value     string
	Version   int64
	State     ConfigState
	Refs      []string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Clone returns a deep copy safe for concurrent readers.
func (c *ConfigItem) Clone() *ConfigItem {
	if c == nil {
		return nil
	}
	cp := *c
	cp.Refs = append([]string(nil), c.Refs...)
	return &cp
}

// VersionRecord is one immutable publish history entry.
type VersionRecord struct {
	ID           string
	ConfigID     string
	Number       int64
	Value        string
	State        ConfigState
	PublishedAt  time.Time
	RolledBackAt time.Time
	Operator     string
}

// Subscription binds a client to a watched config.
type Subscription struct {
	ID            string
	ConfigName    string
	ClientID      string
	Address       string
	LastHeartbeat time.Time
	RegisteredAt  time.Time
	Generation    int64
	Active        bool
}

// Clone returns a deep copy safe for concurrent readers.
func (s *Subscription) Clone() *Subscription {
	if s == nil {
		return nil
	}
	cp := *s
	return &cp
}

// PushEvent is a pending change notification for a subscriber.
type PushEvent struct {
	ID        string
	ConfigName string
	ClientID  string
	Version   int64
	CreatedAt time.Time
	AckedAt   time.Time
	Attempts  int
}
