package verifycase

import (
	"testing"
	"time"

	"github.com/dyl-05/configc/internal/harness"
)

func TestRefChainCacheInvalidated(t *testing.T) {
	t0 := time.Date(2026, 8, 25, 0, 0, 0, 0, time.UTC)
	w := harness.New(t0)
	_ = w.PutDraft("a", "text", "va", []string{"b"})
	_ = w.PutDraft("b", "text", "vb", nil)
	if _, err := w.Versions.Publish("a", "va", "op"); err != nil {
		t.Fatalf("publish a: %v", err)
	}
	if _, err := w.Versions.Publish("b", "vb", "op"); err != nil {
		t.Fatalf("publish b: %v", err)
	}
	cl := w.NewClient("c1")
	if _, err := cl.Pull("a"); err != nil {
		t.Fatalf("pull a: %v", err)
	}
	if _, err := w.Versions.Publish("b", "vb2", "op"); err != nil {
		t.Fatalf("publish b2: %v", err)
	}
	if _, ok := cl.CachedVersion("a"); ok {
		t.Fatalf("cache entry for a survived b publish")
	}
}
