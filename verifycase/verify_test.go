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

func TestPutConfigValidatesNewRefs(t *testing.T) {
	t0 := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	w := harness.New(t0)
	h := api.NewHandler(w.Store, w.Hub, w.Cache, w.Versions, w.Audit, w.Clock, w.IDGen, harness.Config(), w.Metrics, "verify")
	_ = w.PutDraft("b", "text", "vb", nil)
	put := map[string]any{"name": "a", "kind": "text", "value": "va", "refs": []string{"b"}}
	body, _ := json.Marshal(put)
	rec1 := httptest.NewRecorder()
	h.PutConfig(rec1, httptest.NewRequest(http.MethodPut, "/api/configs", bytes.NewReader(body)))
	if rec1.Code != http.StatusOK {
		t.Fatalf("initial put status %d: %s", rec1.Code, rec1.Body.String())
	}
	put2 := map[string]any{"name": "a", "kind": "text", "value": "va2", "refs": []string{"ghost"}}
	body2, _ := json.Marshal(put2)
	rec2 := httptest.NewRecorder()
	h.PutConfig(rec2, httptest.NewRequest(http.MethodPut, "/api/configs", bytes.NewReader(body2)))
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("update status %d, want 400", rec2.Code)
	}
}
