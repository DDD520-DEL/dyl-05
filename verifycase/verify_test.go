package verifycase

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dyl-05/configc/internal/api"
	"github.com/dyl-05/configc/internal/harness"
)

func TestReconnectReplaysCurrentVersion(t *testing.T) {
	t0 := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	w := harness.NewWith(t0, 10*time.Second)
	h := api.NewHandler(w.Store, w.Hub, w.Cache, w.Versions, w.Audit, w.Clock, w.IDGen, harness.Config(), w.Metrics, "verify")
	_ = w.PutDraft("a", "text", "x", nil)
	if _, err := w.Versions.Publish("a", "x", "op"); err != nil {
		t.Fatalf("publish1: %v", err)
	}
	if _, err := w.Hub.Subscribe("a", "c1", "addr"); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	w.Clock.Advance(11 * time.Second)
	if _, err := w.Versions.Publish("a", "y", "op"); err != nil {
		t.Fatalf("publish2: %v", err)
	}
	body, _ := json.Marshal(map[string]any{"client_id": "c1"})
	rec := httptest.NewRecorder()
	h.Heartbeat(rec, httptest.NewRequest(http.MethodPost, "/api/subscriptions/heartbeat", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("heartbeat status %d: %s", rec.Code, rec.Body.String())
	}
	events := w.Hub.Deliver("c1")
	if len(events) != 1 || events[0].Version != 2 {
		t.Fatalf("delivered %+v, want one event of version 2", events)
	}
}
