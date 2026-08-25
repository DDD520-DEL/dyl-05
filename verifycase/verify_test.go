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

func TestPutConfigBatchRollsBack(t *testing.T) {
	t0 := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	w := harness.New(t0)
	h := api.NewHandler(w.Store, w.Hub, w.Cache, w.Versions, w.Audit, w.Clock, w.IDGen, harness.Config(), w.Metrics, "verify")
	_ = w.PutDraft("dup", "text", "v", nil)
	batch := map[string]any{
		"configs": []map[string]any{
			{"name": "a1", "kind": "text", "value": "1"},
			{"name": "a2", "kind": "text", "value": "2"},
			{"name": "dup", "kind": "text", "value": "3"},
		},
	}
	body, _ := json.Marshal(batch)
	rec := httptest.NewRecorder()
	h.PutConfigBatch(rec, httptest.NewRequest(http.MethodPut, "/api/configs/batch", bytes.NewReader(body)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("status %d, want 409", rec.Code)
	}
	if got := w.Store.Count(); got != 1 {
		t.Fatalf("configs %d, want 1 after rollback", got)
	}
}
