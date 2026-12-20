package ratelimit

import (
	"testing"
	"time"
)

func TestAllow(t *testing.T) {
	limit, err := New(time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if decision := limit.Allow("key"); !decision.Allowed {
		t.Fatal("first attempt was suppressed")
	}
	if decision := limit.Allow("key"); decision.Allowed {
		t.Fatal("repeated attempt was allowed")
	}
}

func TestSuppressedCount(t *testing.T) {
	limit, err := New(time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	if decision := limit.allowAt("key", now); !decision.Allowed {
		t.Fatal("first attempt was suppressed")
	}
	for i := 0; i < 3; i++ {
		if decision := limit.allowAt("key", now.Add(time.Second)); decision.Allowed {
			t.Fatal("repeated attempt was allowed")
		}
	}
	decision := limit.allowAt("key", now.Add(time.Minute))
	if !decision.Allowed || decision.Suppressed != 3 {
		t.Fatalf("allow after interval = %+v; want allowed with 3 suppressed", decision)
	}
}

func TestRollbackRestoresWindow(t *testing.T) {
	limit, err := New(time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	decision := limit.allowAt("key", now)
	if denied := limit.allowAt("key", now.Add(time.Second)); denied.Allowed {
		t.Fatal("repeated attempt was allowed")
	}
	limit.Rollback(decision)
	retry := limit.allowAt("key", now.Add(2*time.Second))
	if !retry.Allowed || retry.Suppressed != 1 {
		t.Fatalf("retry after rollback = %+v; want allowed with 1 suppressed", retry)
	}
}

func TestEvictsLeastRecentlyUsedKey(t *testing.T) {
	limit, err := New(time.Hour, WithMaxKeys(2))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	limit.allowAt("first", now)
	limit.allowAt("second", now)
	limit.allowAt("first", now.Add(time.Second))
	limit.allowAt("third", now.Add(2*time.Second))
	if _, ok := limit.entries["second"]; ok {
		t.Fatal("least recently used key was not evicted")
	}
	for _, key := range []string{"first", "third"} {
		if _, ok := limit.entries[key]; !ok {
			t.Fatalf("expected key %q was evicted", key)
		}
	}
	if limit.lru.Len() != 2 {
		t.Fatalf("LRU length = %d, want 2", limit.lru.Len())
	}
}

func TestExpiresIdleKeys(t *testing.T) {
	limit, err := New(time.Hour, WithIdleTTL(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	limit.allowAt("idle", now)
	limit.nextCleanup = now
	limit.allowAt("active", now.Add(2*time.Second))
	if _, ok := limit.entries["idle"]; ok {
		t.Fatal("idle key was not expired")
	}
}

func TestNewRejectsInvalidConfig(t *testing.T) {
	tests := []struct {
		name     string
		interval time.Duration
		options  []Option
	}{
		{name: "zero interval"},
		{name: "negative interval", interval: -time.Second},
		{name: "zero idle TTL", interval: time.Second, options: []Option{WithIdleTTL(0)}},
		{name: "negative max keys", interval: time.Second, options: []Option{WithMaxKeys(-1)}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := New(test.interval, test.options...); err == nil {
				t.Fatal("expected configuration error")
			}
		})
	}
}
