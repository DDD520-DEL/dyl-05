package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dyl-05/configc/internal/audit"
	"github.com/dyl-05/configc/internal/cache"
	"github.com/dyl-05/configc/internal/config"
	"github.com/dyl-05/configc/internal/harness"
	"github.com/dyl-05/configc/internal/hub"
	"github.com/dyl-05/configc/internal/idgen"
	"github.com/dyl-05/configc/internal/metrics"
	"github.com/dyl-05/configc/internal/model"
	"github.com/dyl-05/configc/internal/store"
	"github.com/dyl-05/configc/internal/version"
)

func TestPutConfigBatchHTTPRollsBack(t *testing.T) {
	clk := harness.NewClock(time.Unix(1, 0))
	gen := &idgen.Generator{}
	metric := metrics.New()
	st := store.NewConfigStore(clk)
	h := hub.NewHub(clk, gen, metric, 10*time.Second)
	c := cache.New()
	alog := audit.NewLog(1000)
	vm := version.NewManager(st, h, c, clk, gen, metric, alog, "verify")
	handler := NewHandler(st, h, c, vm, alog, clk, gen, config.Default(), metric, "verify")

	// Existing online config that collides with the third batch entry.
	st.Save(&model.ConfigItem{ID: "cfg-pre", Name: "dup-online", Kind: "text", Value: "prod", State: model.StateDraft})

	body, _ := json.Marshal(map[string]any{"configs": []map[string]string{
		{"name": "n1", "kind": "text", "value": "v"},
		{"name": "n2", "kind": "text", "value": "v"},
		{"name": "dup-online", "kind": "text", "value": "v"},
		{"name": "n3", "kind": "text", "value": "v"},
	}})
	req := httptest.NewRequest(http.MethodPut, "/api/configs/batch", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	handler.PutConfigBatch(rr, req)

	if rr.Code != http.StatusConflict {
		t.Fatalf("want 409 conflict, got %d", rr.Code)
	}
	if got := st.Count(); got != 1 {
		t.Fatalf("batch leaked through HTTP layer: want 1, got %d", got)
	}
	for _, name := range []string{"n1", "n2", "n3"} {
		if st.Exists(name) {
			t.Fatalf("%q persisted despite batch failure", name)
		}
	}
}
