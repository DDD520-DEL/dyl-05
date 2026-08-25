// Package api exposes the config center control plane over HTTP.
package api

import "net/http"

// Routes registers all config center endpoints on the mux.
func Routes(h *Handler) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("PUT /api/configs", h.PutConfig)
	mux.HandleFunc("PUT /api/configs/batch", h.PutConfigBatch)
	mux.HandleFunc("POST /api/configs/publish", h.Publish)
	mux.HandleFunc("POST /api/configs/rollback", h.Rollback)
	mux.HandleFunc("POST /api/configs/purge-versions", h.PurgeVersions)
	mux.HandleFunc("GET /api/configs", h.ListConfigs)
	mux.HandleFunc("GET /api/configs/{name}", h.GetConfig)
	mux.HandleFunc("GET /api/configs/resolved/{name}", h.GetResolved)
	mux.HandleFunc("GET /api/configs/versions/{name}", h.ListVersions)
	mux.HandleFunc("POST /api/configs/delete", h.DeleteConfig)
	mux.HandleFunc("POST /api/subscriptions", h.Subscribe)
	mux.HandleFunc("POST /api/subscriptions/heartbeat", h.Heartbeat)
	mux.HandleFunc("POST /api/subscriptions/pull", h.Pull)
	mux.HandleFunc("POST /api/subscriptions/deliver", h.Deliver)
	mux.HandleFunc("POST /api/subscriptions/refresh", h.Refresh)
	mux.HandleFunc("GET /api/snapshot", h.Snapshot)
	mux.HandleFunc("POST /api/snapshot/restore", h.Restore)
	mux.HandleFunc("GET /api/stats", h.Stats)
	mux.HandleFunc("GET /api/audit", h.Audit)
	mux.HandleFunc("GET /api/health", h.Health)
	return mux
}
