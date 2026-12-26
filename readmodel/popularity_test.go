package readmodel

import (
	"testing"
	"time"
)

func TestPopularityBoostsNewcomersBrieflyAndPenalisesOfflineGames(t *testing.T) {
	now := time.Now()
	daysAgo := func(d float64) time.Time { return now.Add(-time.Duration(d * 24 * float64(time.Hour))) }

	fresh := popularity(0, 10, now, false, now)
	if fresh != NewcomerBoost*10 {
		t.Fatalf("a game listed just now starts at %v, want %v", fresh, NewcomerBoost*10)
	}
	if fresh >= popularity(10, 10, daysAgo(90), false, now) {
		t.Fatal("the boost alone must not beat the most played game")
	}
	if old := popularity(0, 10, daysAgo(14), false, now); old > 0.2 {
		t.Fatalf("two weeks on the boost should be gone, got %v", old)
	}
	if on, off := popularity(8, 10, daysAgo(90), false, now), popularity(8, 10, daysAgo(90), true, now); off != on*OfflinePenalty {
		t.Fatalf("offline score %v, want half of %v", off, on)
	}
	if popularity(0, 0, now, false, now) != 0 {
		t.Fatal("without any play every score is zero")
	}
}
