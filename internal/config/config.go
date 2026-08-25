// Package config loads runtime settings for the config center service.
package config

import "time"

// Config holds service-wide tuning parameters.
type Config struct {
	Addr            string
	TickInterval    time.Duration
	HeartbeatWindow time.Duration
	MaxBatchSize    int
	RetentionKeep   time.Duration
}

// Default returns the production defaults.
func Default() Config {
	return Config{
		Addr:            ":8095",
		TickInterval:    500 * time.Millisecond,
		HeartbeatWindow: 10 * time.Second,
		MaxBatchSize:    100,
		RetentionKeep:   24 * time.Hour,
	}
}
