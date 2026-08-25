// Package api exposes the config center control plane over HTTP.
package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/dyl-05/configc/internal/audit"
	"github.com/dyl-05/configc/internal/cache"
	"github.com/dyl-05/configc/internal/client"
	"github.com/dyl-05/configc/internal/clock"
	"github.com/dyl-05/configc/internal/config"
	"github.com/dyl-05/configc/internal/hub"
	"github.com/dyl-05/configc/internal/idgen"
	"github.com/dyl-05/configc/internal/metrics"
	"github.com/dyl-05/configc/internal/model"
	"github.com/dyl-05/configc/internal/policy"
	"github.com/dyl-05/configc/internal/retention"
	"github.com/dyl-05/configc/internal/store"
	"github.com/dyl-05/configc/internal/validation"
	"github.com/dyl-05/configc/internal/version"
)

// Handler exposes JSON endpoints for config and subscription management.
type Handler struct {
	store     *store.ConfigStore
	hub       *hub.Hub
	cache     *cache.Cache
	versions  *version.Manager
	retention *retention.Retention
	metrics   *metrics.Metrics
	policy    *policy.Policy
	audit     *audit.Log
	clock     clock.Clock
	idgen     *idgen.Generator
	cfg       config.Config
	operator  string
}

// NewHandler builds the HTTP facade.
func NewHandler(st *store.ConfigStore, h *hub.Hub, c *cache.Cache, vm *version.Manager, alog *audit.Log, clk clock.Clock, gen *idgen.Generator, cfg config.Config, m *metrics.Metrics, operator string) *Handler {
	return &Handler{
		store: st, hub: h, cache: c, versions: vm,
		retention: retention.New(st, clk, cfg.RetentionKeep),
		metrics:   m,
		policy:    policy.New(),
		audit:     alog, clock: clk, idgen: gen, cfg: cfg, operator: operator,
	}
}

type configBody struct {
	Name  string   `json:"name"`
	Env   string   `json:"env"`
	Kind  string   `json:"kind"`
	Value string   `json:"value"`
	Refs  []string `json:"refs"`
}

// PutConfig creates or updates a config after validation.
func (h *Handler) PutConfig(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	var req configBody
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	existing, _ := h.store.Get(req.Name)
	item := &model.ConfigItem{
		ID:    h.idgen.Next("cfg"),
		Name:  req.Name,
		Env:   req.Env,
		Kind:  req.Kind,
		Value: req.Value,
		Refs:  append([]string(nil), req.Refs...),
		State: model.StateDraft,
	}
	if existing != nil {
		item.ID = existing.ID
		item.State = existing.State
	}
	if err := h.policy.CheckName(item.Name); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := h.policy.CheckValue(item.Value); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := validation.ValidateValue(item.Kind, item.Value); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := validation.ValidateRefs(item.Refs, h.store); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := h.store.Save(item); err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	h.metrics.ConfigsWritten.Add(1)
	h.audit.Record(audit.Entry{At: h.clock.Now(), Operator: h.operator, Action: "put-config", Target: item.Name})
	writeJSON(w, http.StatusOK, item)
}

// PutConfigBatch atomically writes a group of configs.
func (h *Handler) PutConfigBatch(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4<<20))
	var req struct {
		Configs []configBody `json:"configs"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if len(req.Configs) == 0 || len(req.Configs) > h.cfg.MaxBatchSize {
		writeError(w, http.StatusBadRequest, errors.New("batch size out of range"))
		return
	}
	built := make([]*model.ConfigItem, 0, len(req.Configs))
	for _, c := range req.Configs {
		item := &model.ConfigItem{ID: h.idgen.Next("cfg"), Name: c.Name, Env: c.Env, Kind: c.Kind, Value: c.Value, Refs: append([]string(nil), c.Refs...), State: model.StateDraft}
		if err := h.policy.CheckName(item.Name); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := h.policy.CheckValue(item.Value); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		if err := validation.ValidateItem(item, h.store); err != nil {
			writeError(w, http.StatusBadRequest, err)
			return
		}
		built = append(built, item)
	}
	saved := make([]string, 0, len(built))
	for _, item := range built {
		if err := h.store.Save(item); err != nil {
			for _, name := range saved {
				_ = h.store.Delete(name)
			}
			writeError(w, http.StatusConflict, err)
			return
		}
		saved = append(saved, item.Name)
	}
	for _, name := range saved {
		h.metrics.ConfigsWritten.Add(1)
		h.audit.Record(audit.Entry{At: h.clock.Now(), Operator: h.operator, Action: "put-config-batch", Target: name})
	}
	writeJSON(w, http.StatusOK, map[string]any{"saved": saved})
}

// Publish validates and publishes a new config value.
func (h *Handler) Publish(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	var req struct {
		Name     string `json:"name"`
		Value    string `json:"value"`
		Operator string `json:"operator"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, errors.New("config name is required"))
		return
	}
	item, err := h.versions.Publish(req.Name, req.Value, req.Operator)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

// Rollback restores a previous published version.
func (h *Handler) Rollback(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	var req struct {
		Name      string `json:"name"`
		ToVersion int64  `json:"to_version"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, errors.New("config name is required"))
		return
	}
	item, err := h.versions.Rollback(req.Name, req.ToVersion, h.operator)
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

// GetConfig returns the current config.
func (h *Handler) GetConfig(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/api/configs/")
	if name == "" || strings.Contains(name, "/") {
		writeError(w, http.StatusBadRequest, errors.New("invalid config name"))
		return
	}
	item, err := h.store.Get(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, item)
}

// GetResolved returns a config plus referenced config values for a client.
func (h *Handler) GetResolved(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/api/configs/resolved/")
	if name == "" || strings.Contains(name, "/") {
		writeError(w, http.StatusBadRequest, errors.New("invalid config name"))
		return
	}
	clientID := r.URL.Query().Get("client_id")
	if clientID == "" {
		clientID = "anon"
	}
	cl := client.New(h.hub, h.cache, h.store, h.clock, clientID)
	resolved, configVersion, err := cl.PullResolved(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	cached, _ := cl.CachedVersion(name)
	writeJSON(w, http.StatusOK, map[string]any{"config": name, "version": configVersion, "cached_version": cached, "resolved": resolved})
}

// ListConfigs returns all configs.
func (h *Handler) ListConfigs(w http.ResponseWriter, r *http.Request) {
	if q := r.URL.Query().Get("q"); q != "" {
		writeJSON(w, http.StatusOK, map[string]any{"configs": h.store.Search(q)})
		return
	}
	if env := r.URL.Query().Get("env"); env != "" {
		writeJSON(w, http.StatusOK, map[string]any{"configs": h.store.ListByEnv(env)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"configs": h.store.List()})
}

// ListVersions returns the version history of a config.
func (h *Handler) ListVersions(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/api/configs/versions/")
	if name == "" || strings.Contains(name, "/") {
		writeError(w, http.StatusBadRequest, errors.New("invalid config name"))
		return
	}
	item, err := h.store.Get(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"versions": h.store.Versions(item.ID)})
}

// DeleteConfig removes a config and its name binding.
func (h *Handler) DeleteConfig(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	var req struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		writeError(w, http.StatusBadRequest, errors.New("config name is required"))
		return
	}
	if err := h.store.Delete(req.Name); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	h.cache.Invalidate(req.Name)
	h.audit.Record(audit.Entry{At: h.clock.Now(), Operator: h.operator, Action: "delete-config", Target: req.Name})
	writeJSON(w, http.StatusOK, map[string]any{"deleted": req.Name})
}

// Subscribe registers a client for watch push.
func (h *Handler) Subscribe(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	var req struct {
		ConfigName string `json:"config_name"`
		ClientID   string `json:"client_id"`
		Address    string `json:"address"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.ClientID) == "" {
		writeError(w, http.StatusBadRequest, errors.New("client_id is required"))
		return
	}
	sub, err := h.hub.Subscribe(req.ConfigName, req.ClientID, req.Address)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, sub)
}

// Heartbeat refreshes client liveness and replays current versions on reconnect.
func (h *Handler) Heartbeat(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	var req struct {
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.ClientID) == "" {
		writeError(w, http.StatusBadRequest, errors.New("client_id is required"))
		return
	}
	now := h.clock.Now()
	// Read the reconnect signal before Heartbeat refreshes LastHeartbeat,
	// otherwise staleness is masked by the refresh and replay never fires.
	configName, reconnected := h.hub.ReconnectInfo(req.ClientID, now)
	if err := h.hub.Heartbeat(req.ClientID, now); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	// On reconnect (heartbeat was stale, i.e. the client was offline long
	// enough that Notify skipped it) replay the subscribed config's current
	// full version so publishes missed during the outage are not lost. A
	// successful Heartbeat also makes the sub non-sweepable, so Reconnect
	// here cannot race with the offline sweeper.
	if reconnected {
		if item, err := h.store.Get(configName); err == nil && item.State == model.StatePublished {
			h.hub.Reconnect(req.ClientID, configName, item.Version)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// Pull resolves the current value and records the client cache.
func (h *Handler) Pull(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	var req struct {
		ClientID   string `json:"client_id"`
		ConfigName string `json:"config_name"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	item, err := h.store.Get(req.ConfigName)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	if item.State != model.StatePublished {
		writeError(w, http.StatusConflict, errors.New("config not published"))
		return
	}
	h.cache.Set(req.ClientID, req.ConfigName, item.Version)
	writeJSON(w, http.StatusOK, item)
}

// Deliver returns pending push events for a client.
func (h *Handler) Deliver(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	var req struct {
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.ClientID) == "" {
		writeError(w, http.StatusBadRequest, errors.New("client_id is required"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"events": h.hub.Deliver(req.ClientID)})
}

// Refresh pulls a config for a client and reports whether it changed.
func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	var req struct {
		ClientID   string `json:"client_id"`
		ConfigName string `json:"config_name"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	cl := client.New(h.hub, h.cache, h.store, h.clock, req.ClientID)
	changed, configVersion, err := cl.Refresh(req.ConfigName)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"config": req.ConfigName, "version": configVersion, "changed": changed})
}

// Snapshot exports the full repository state.
func (h *Handler) Snapshot(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/octet-stream")
	checksum, err := store.Export(h.store, w)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("X-Snapshot-Sha256", checksum)
}

// Restore imports a previously exported snapshot.
func (h *Handler) Restore(w http.ResponseWriter, r *http.Request) {
	if err := store.Import(h.store, r.Body); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"restored": true})
}

// PurgeVersions removes history published before a cutoff.
func (h *Handler) PurgeVersions(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
	var req struct {
		ConfigName string `json:"config_name"`
		Before     string `json:"before"`
	}
	if err := json.Unmarshal(body, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	cutoff, err := time.Parse(time.RFC3339, req.Before)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	removed, err := h.retention.Purge(req.ConfigName, cutoff)
	if err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": removed})
}

// Stats returns operation counters and repository sizes.
func (h *Handler) Stats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"configs":       h.store.Count(),
		"versions":      h.store.CountVersions(),
		"cache_entries": h.cache.Count(),
		"subscriptions": h.hub.CountSubscriptions(),
		"subscribers_by_config": h.subscriberCounts(),
		"metrics": map[string]int64{
			"configs_written":    h.metrics.ConfigsWritten.Load(),
			"versions_published": h.metrics.VersionsPublished.Load(),
			"rollbacks":          h.metrics.Rollbacks.Load(),
			"pushes_delivered":   h.metrics.PushesDelivered.Load(),
			"pushes_dropped":     h.metrics.PushesDropped.Load(),
		},
	})
}

// Health returns liveness information for probes.
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "ok",
		"time":          h.clock.Now().Format(time.RFC3339),
		"configs":       h.store.Count(),
		"subscriptions": h.hub.CountSubscriptions(),
		"pending_pushes": h.hub.TotalPending(),
	})
}

func (h *Handler) subscriberCounts() map[string]int {
	out := make(map[string]int)
	for _, item := range h.store.List() {
		out[item.Name] = h.hub.StatConfig(item.Name)
	}
	return out
}

// Audit returns the audit trail since an optional cutoff.
func (h *Handler) Audit(w http.ResponseWriter, r *http.Request) {
	since := h.clock.Now().Add(-24 * time.Hour)
	if raw := r.URL.Query().Get("since"); raw != "" {
		if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
			since = parsed
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": h.audit.List(since)})
}
