// Package policy enforces naming and size constraints on config payloads.
package policy

import (
	"errors"
	"strings"
)

// ErrPolicy is returned when a payload violates the config policy.
var ErrPolicy = errors.New("config violates policy")

// Policy validates config names and values before persistence.
type Policy struct {
	maxNameLen int
	maxValue   int
	blocked    map[string]struct{}
}

// New returns the default policy.
func New() *Policy {
	return &Policy{
		maxNameLen: 64,
		maxValue:   4096,
		blocked: map[string]struct{}{
			"internal": {}, "secret": {}, "credential": {},
		},
	}
}

// CheckName validates a config name against length and blocklist rules.
func (p *Policy) CheckName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > p.maxNameLen {
		return ErrPolicy
	}
	lower := strings.ToLower(name)
	for blocked := range p.blocked {
		if strings.Contains(lower, blocked) {
			return ErrPolicy
		}
	}
	return nil
}

// CheckValue validates a value against the maximum size.
func (p *Policy) CheckValue(value string) error {
	if len(value) > p.maxValue {
		return ErrPolicy
	}
	return nil
}

// MaxNameLen exposes the configured name length limit.
func (p *Policy) MaxNameLen() int {
	return p.maxNameLen
}
