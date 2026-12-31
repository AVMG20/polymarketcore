package ratelimit

import (
	"net/http"
	"testing"
	"time"

	"app/support/apierr"
)

func TestLimiterAllowsLimitHitsPerWindowThenReportsTheWait(t *testing.T) {
	now := time.UnixMilli(1_000_000)
	limiter := New(func() time.Time { return now })
	for range 3 {
		if wait := limiter.Hit("k", 3, 10*time.Second); wait != 0 {
			t.Fatalf("hit within limit waited %v", wait)
		}
	}
	now = now.Add(4 * time.Second)
	if wait := limiter.Hit("k", 3, 10*time.Second); wait != 6*time.Second {
		t.Fatalf("over limit: wait %v, want 6s", wait)
	}
	if wait := limiter.Hit("other", 3, 10*time.Second); wait != 0 {
		t.Fatalf("other key waited %v", wait)
	}
	now = now.Add(6 * time.Second)
	if wait := limiter.Hit("k", 3, 10*time.Second); wait != 0 {
		t.Fatalf("new window waited %v", wait)
	}
}

func TestEnforceAnswers429WithRetryAfter(t *testing.T) {
	now := time.UnixMilli(1_000_000)
	limiter := New(func() time.Time { return now })
	rule := Rule{Limit: 1, Per: 10 * time.Second, Label: "app casino"}
	if err := limiter.Enforce("k", rule); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2500 * time.Millisecond)
	err := limiter.Enforce("k", rule)
	e, ok := err.(*apierr.Error)
	if !ok {
		t.Fatalf("want *apierr.Error, got %T", err)
	}
	if e.Status != http.StatusTooManyRequests || e.Header.Get("Retry-After") != "8" ||
		e.Message != "Rate limit: app casino may make 1 requests per 10 s; retry in 8 s" {
		t.Fatalf("got %d %q Retry-After=%s", e.Status, e.Message, e.Header.Get("Retry-After"))
	}
}

func TestAShortRuleDoesNotEndALongerWindow(t *testing.T) {
	now := time.UnixMilli(1_000_000)
	limiter := New(func() time.Time { return now })
	limiter.Hit("long", 1, 10*time.Minute)
	now = now.Add(2 * time.Minute)
	limiter.Hit("short", 1, 10*time.Second)
	if wait := limiter.Hit("long", 1, 10*time.Minute); wait != 8*time.Minute {
		t.Fatalf("long window waited %v, want 8m", wait)
	}
}
