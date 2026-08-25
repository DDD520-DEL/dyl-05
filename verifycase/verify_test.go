package verifycase

import (
	"testing"
	"time"

	"github.com/dyl-05/configc/internal/harness"
)

func TestRollbackKeepsMonotonicVersion(t *testing.T) {
	t0 := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	w := harness.New(t0)
	item := w.PutDraft("a", "text", "x", nil)
	if _, err := w.Versions.Publish("a", "x", "op"); err != nil {
		t.Fatalf("publish1: %v", err)
	}
	if _, err := w.Versions.Publish("a", "y", "op"); err != nil {
		t.Fatalf("publish2: %v", err)
	}
	if _, err := w.Versions.Rollback("a", 1, "op"); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	hist := w.Store.Versions(item.ID)
	last := hist[len(hist)-1]
	if last.Number != 3 {
		t.Fatalf("latest version number %d, want 3", last.Number)
	}
}
