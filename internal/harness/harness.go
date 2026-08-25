// Package harness wires the full config center stack with an injectable clock.
package harness

import (
	"sync"
	"time"

	"github.com/dyl-05/configc/internal/audit"
	"github.com/dyl-05/configc/internal/cache"
	"github.com/dyl-05/configc/internal/client"
	"github.com/dyl-05/configc/internal/config"
	"github.com/dyl-05/configc/internal/hub"
	"github.com/dyl-05/configc/internal/idgen"
	"github.com/dyl-05/configc/internal/metrics"
	"github.com/dyl-05/configc/internal/model"
	"github.com/dyl-05/configc/internal/store"
	"github.com/dyl-05/configc/internal/version"
)

// Clock is a manually advanceable time source.
type Clock struct {
	mu  sync.Mutex
	now time.Time
}

// NewClock starts the fake clock at the given instant.
func NewClock(at time.Time) *Clock {
	return &Clock{now: at}
}

// Now returns the current fake time.
func (c *Clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

// Advance moves the fake clock forward.
func (c *Clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// Wiring holds every component of the config center stack.
type Wiring struct {
	Clock    *Clock
	Store    *store.ConfigStore
	Hub      *hub.Hub
	Cache    *cache.Cache
	Versions *version.Manager
	Metrics  *metrics.Metrics
	IDGen    *idgen.Generator
	Audit    *audit.Log
}

// New builds the stack with sensible defaults.
func New(at time.Time) *Wiring {
	return NewWith(at, 10*time.Second)
}

// NewWith builds the stack with an explicit heartbeat window.
func NewWith(at time.Time, heartbeatWindow time.Duration) *Wiring {
	clk := NewClock(at)
	gen := &idgen.Generator{}
	metric := metrics.New()
	st := store.NewConfigStore(clk)
	h := hub.NewHub(clk, gen, metric, heartbeatWindow)
	c := cache.New()
	alog := audit.NewLog(1000)
	vm := version.NewManager(st, h, c, clk, gen, metric, alog, "verify")
	return &Wiring{
		Clock:    clk,
		Store:    st,
		Hub:      h,
		Cache:    c,
		Versions: vm,
		Metrics:  metric,
		IDGen:    gen,
		Audit:    alog,
	}
}

// PutDraft registers a draft config directly in the store.
func (w *Wiring) PutDraft(name, kind, value string, refs []string) *model.ConfigItem {
	item := &model.ConfigItem{
		ID:    w.IDGen.Next("cfg"),
		Name:  name,
		Kind:  kind,
		Value: value,
		Refs:  append([]string(nil), refs...),
		State: model.StateDraft,
	}
	if err := w.Store.Save(item); err != nil {
		panic(err)
	}
	return item
}

// NewClient creates a client bound to an id.
func (w *Wiring) NewClient(clientID string) *client.Client {
	return client.New(w.Hub, w.Cache, w.Store, w.Clock, clientID)
}

// Config returns the default runtime configuration.
func Config() config.Config {
	return config.Default()
}
