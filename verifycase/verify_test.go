package verifycase

import (
	"testing"
	"time"

	"github.com/dyl-05/configc/internal/harness"
	"github.com/dyl-05/configc/internal/model"
)

func TestRollbackMissingVersionKeepsPublished(t *testing.T) {
	t0 := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	w := harness.New(t0)
	_ = w.PutDraft("a", "text", "x", nil)
	if _, err := w.Versions.Publish("a", "x", "op"); err != nil {
		t.Fatalf("publish1: %v", err)
	}
	if _, err := w.Versions.Publish("a", "y", "op"); err != nil {
		t.Fatalf("publish2: %v", err)
	}
	_, _ = w.Versions.Rollback("a", 99, "op")
	item, err := w.Store.Get("a")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if item.State != model.StatePublished {
		t.Fatalf("state %s after failed rollback, want published", item.State)
	}
}
