// Package api is tested via the harness wiring plus httptest.
package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dyl-05/configc/internal/harness"
)

// TestHeartbeatReconnectReplaysCurrentVersion verifies that a client which
// was offline long enough for Notify to skip it gets the subscribed config's
// current full version replayed on its next heartbeat, so a publish missed
// during the outage is not lost until the next change.
func TestHeartbeatReconnectReplaysCurrentVersion(t *testing.T) {
	const window = time.Second
	w := harness.NewWith(time.Unix(1_700_000_000, 0), window)

	// Publish version 1 before anyone subscribes.
	w.PutDraft("app.timeout", "int", "30", nil)
	if _, err := w.Versions.Publish("app.timeout", "30", "op"); err != nil {
		t.Fatalf("publish v1: %v", err)
	}

	// Subscribe, then pull v1 so the client has a cached version to lose.
	if _, err := w.Hub.Subscribe("app.timeout", "c1", "addr"); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	cl := w.NewClient("c1")
	if _, err := cl.Pull("app.timeout"); err != nil {
		t.Fatalf("pull v1: %v", err)
	}

	// A healthy heartbeat within the window must not enqueue a replay.
	w.Clock.Advance(window / 2)
	heartbeatOK(t, w, "c1")
	if got := w.Hub.Pending("c1"); got != 0 {
		t.Fatalf("healthy heartbeat should not enqueue replay, got %d", got)
	}

	// Go offline beyond the window and publish v2. Notify must skip the
	// stale client, so nothing is queued for it yet.
	w.Clock.Advance(3 * window)
	if _, err := w.Versions.Publish("app.timeout", "60", "op"); err != nil {
		t.Fatalf("publish v2: %v", err)
	}
	if got := w.Hub.Pending("c1"); got != 0 {
		t.Fatalf("Notify should skip stale client, got %d pending", got)
	}

	// Reconnect via heartbeat: this must replay the current full version.
	heartbeatOK(t, w, "c1")
	if got := w.Hub.Pending("c1"); got != 1 {
		t.Fatalf("reconnect should replay 1 event, got %d", got)
	}

	// The delivered event must carry the current published version (2),
	// not the stale value the client had cached before the outage.
	events := w.Hub.Deliver("c1")
	if len(events) != 1 || events[0].Version != 2 || events[0].ConfigName != "app.timeout" {
		t.Fatalf("want one app.timeout event at version 2, got %+v", events)
	}
}

// TestHeartbeatReconnectSkipsUnpublished ensures a reconnect does not replay a
// stale version when the subscribed config is not currently published.
func TestHeartbeatReconnectSkipsUnpublished(t *testing.T) {
	const window = time.Second
	w := harness.NewWith(time.Unix(1_700_000_000, 0), window)

	w.PutDraft("app.flag", "bool", "true", nil) // stays draft, never published
	if _, err := w.Hub.Subscribe("app.flag", "c1", "addr"); err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	w.Clock.Advance(3 * window) // go offline
	heartbeatOK(t, w, "c1")     // reconnect; nothing published to replay
	if got := w.Hub.Pending("c1"); got != 0 {
		t.Fatalf("reconnect for unpublished config should not enqueue, got %d", got)
	}
}

func heartbeatOK(t *testing.T, w *harness.Wiring, clientID string) {
	t.Helper()
	h := NewHandler(w.Store, w.Hub, w.Cache, w.Versions, w.Audit, w.Clock, w.IDGen, harness.Config(), w.Metrics, "test")
	body, _ := json.Marshal(map[string]string{"client_id": clientID})
	req := httptest.NewRequest(http.MethodPost, "/api/subscriptions/heartbeat", bytes.NewReader(body))
	rec := httptest.NewRecorder()
	h.Heartbeat(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("heartbeat status: got %d, want %d (%s)", rec.Code, http.StatusOK, rec.Body.String())
	}
}
