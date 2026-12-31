// Package ratelimit is an in-memory fixed-window rate limiter. Enough for one
// container; with more than one replica each has its own budget.
package ratelimit

import (
	"fmt"
	"math"
	"net/http"
	"strconv"
	"sync"
	"time"

	"app/support/apierr"
)

// Limiter counts hits per key in fixed windows.
type Limiter struct {
	now       func() time.Time
	mu        sync.Mutex
	windows   map[string]*window
	lastSweep time.Time
}

type window struct {
	start time.Time
	per   time.Duration
	count int
}

// New makes a limiter reading the clock from now.
func New(now func() time.Time) *Limiter {
	return &Limiter{now: now, windows: map[string]*window{}}
}

// Hit counts one hit and returns how long to wait when key is over limit per window, else 0.
func (l *Limiter) Hit(key string, limit int, per time.Duration) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	t := l.now()
	l.sweep(t)
	w := l.windows[key]
	if w == nil || t.Sub(w.start) >= per {
		l.windows[key] = &window{start: t, per: per, count: 1}

		return 0
	}
	w.count++
	if w.count > limit {
		return w.start.Add(per).Sub(t)
	}

	return 0
}

func (l *Limiter) sweep(t time.Time) {
	if t.Sub(l.lastSweep) < time.Minute {
		return
	}
	l.lastSweep = t
	for key, w := range l.windows {
		if t.Sub(w.start) >= w.per {
			delete(l.windows, key)
		}
	}
}

// Rule is a limit per window, and who it limits for the message.
type Rule struct {
	Limit int
	Per   time.Duration
	// Label names who is limited: "app casino", "this developer token".
	Label string
}

// Limits per caller (contract: per 10 s for apps and developer tokens).
var (
	VerifiedApp    = Rule{Limit: 600, Per: 10 * time.Second}
	UnverifiedApp  = Rule{Limit: 60, Per: 10 * time.Second}
	DeveloperToken = Rule{Limit: 60, Per: 10 * time.Second}
	Claim          = Rule{Limit: 5, Per: 10 * time.Second}
	// Feedback and FeedbackReply are per player, over all games.
	Feedback      = Rule{Limit: 5, Per: 10 * time.Minute, Label: "you"}
	FeedbackReply = Rule{Limit: 10, Per: time.Minute, Label: "you"}
	// Auth is better-auth's rule for sign-in, sign-up and change-password: 3 per 10 s per IP.
	Auth = Rule{Limit: 3, Per: 10 * time.Second}
)

// Enforce returns a 429 with Retry-After and a precise message when key is over rule.
func (l *Limiter) Enforce(key string, rule Rule) error {
	wait := l.Hit(key, rule.Limit, rule.Per)
	if wait <= 0 {
		return nil
	}
	seconds := max(1, int(math.Ceil(wait.Seconds())))

	return &apierr.Error{
		Status:  http.StatusTooManyRequests,
		Message: fmt.Sprintf("Rate limit: %s may make %d requests per %d s; retry in %d s", rule.Label, rule.Limit, int(rule.Per/time.Second), seconds),
		Header:  http.Header{"Retry-After": {strconv.Itoa(seconds)}},
	}
}
