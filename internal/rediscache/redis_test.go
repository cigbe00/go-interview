package rediscache

import (
	"testing"
	"time"
)

func TestValidateBusinessTTLRejectsNonPositiveValues(t *testing.T) {
	for _, ttl := range []time.Duration{0, -1 * time.Second} {
		if err := validateBusinessTTL(ttl); err == nil {
			t.Fatalf("expected invalid ttl %v to be rejected", ttl)
		}
	}
	if err := validateBusinessTTL(5 * time.Minute); err != nil {
		t.Fatalf("expected valid ttl to pass: %v", err)
	}
}

func TestBusinessCacheKeyIsNamespacedByBusinessID(t *testing.T) {
	if got, want := key("biz_1"), "maoni:business:biz_1"; got != want {
		t.Fatalf("key mismatch: got %q want %q", got, want)
	}
}
