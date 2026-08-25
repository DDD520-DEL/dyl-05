// Package cache tracks per-client config versions for invalidation.
package cache

import (
	"sync"

	"github.com/dyl-05/configc/internal/store"
)

// Cache keeps the last version each client observed per config.
type Cache struct {
	mu      sync.Mutex
	entries map[string]map[string]int64
}

// New returns an empty cache index.
func New() *Cache {
	return &Cache{entries: make(map[string]map[string]int64)}
}

// Get returns the cached version of a config for a client.
func (c *Cache) Get(clientID, configName string) (int64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	v, ok := c.entries[clientID][configName]
	return v, ok
}

// Set records the observed version.
func (c *Cache) Set(clientID, configName string, version int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries[clientID] == nil {
		c.entries[clientID] = make(map[string]int64)
	}
	c.entries[clientID][configName] = version
}

// Invalidate removes a config from every client's cache.
func (c *Cache) Invalidate(configName string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, entry := range c.entries {
		delete(entry, configName)
	}
}

// InvalidateOne removes one config from one client's cache.
func (c *Cache) InvalidateOne(clientID, configName string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries[clientID], configName)
}

// InvalidateRefs invalidates a config plus every config that references it.
func (c *Cache) InvalidateRefs(st *store.ConfigStore, configName string) {
	names := append([]string{configName}, st.InverseRefs(configName)...)
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, name := range names {
		for _, entry := range c.entries {
			delete(entry, name)
		}
	}
}

// InvalidateAll clears every cached entry for a client.
func (c *Cache) InvalidateAll(clientID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, clientID)
}

// Count returns the number of cached client-config pairs.
func (c *Cache) Count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	total := 0
	for _, entry := range c.entries {
		total += len(entry)
	}
	return total
}
