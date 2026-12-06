package economy

import (
	"testing"
	"time"
)

func at(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}

	return v
}

func ptr(s string) *string { return &s }

func TestDayRollsOverAtAmsterdamMidnight(t *testing.T) {
	cases := map[string]string{
		// Winter (UTC+1).
		"2026-01-14T22:59:59Z": "2026-01-14",
		"2026-01-14T23:00:00Z": "2026-01-15",
		// Summer (UTC+2).
		"2026-07-14T21:59:59Z": "2026-07-14",
		"2026-07-14T22:00:00Z": "2026-07-15",
		// Spring forward: 2026-03-29 02:00 CET -> 03:00 CEST.
		"2026-03-28T22:59:59Z": "2026-03-28",
		"2026-03-28T23:00:00Z": "2026-03-29",
		"2026-03-29T21:59:59Z": "2026-03-29",
		"2026-03-29T22:00:00Z": "2026-03-30",
		// Fall back: 2026-10-25 03:00 CEST -> 02:00 CET.
		"2026-10-24T21:59:59Z": "2026-10-24",
		"2026-10-24T22:00:00Z": "2026-10-25",
		"2026-10-25T22:59:59Z": "2026-10-25",
		"2026-10-25T23:00:00Z": "2026-10-26",
	}
	for in, want := range cases {
		if got := Day(at(t, in)); got != want {
			t.Errorf("Day(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestDayMathAcrossDSTAndMonthEnds(t *testing.T) {
	adds := []struct {
		day  string
		n    int
		want string
	}{
		{"2026-03-28", 2, "2026-03-30"},
		{"2026-10-24", 2, "2026-10-26"},
		{"2026-03-01", -1, "2026-02-28"},
		{"2026-12-31", 1, "2027-01-01"},
	}
	for _, c := range adds {
		if got := AddDays(c.day, c.n); got != c.want {
			t.Errorf("AddDays(%s, %d) = %s, want %s", c.day, c.n, got, c.want)
		}
	}
	diffs := []struct {
		from, to string
		want     int
	}{
		{"2026-03-28", "2026-03-30", 2},
		{"2026-10-24", "2026-10-26", 2},
		{"2026-10-26", "2026-10-24", -2},
	}
	for _, c := range diffs {
		if got := DaysBetween(c.from, c.to); got != c.want {
			t.Errorf("DaysBetween(%s, %s) = %d, want %d", c.from, c.to, got, c.want)
		}
	}
}

func TestClaimableDays(t *testing.T) {
	today := "2026-11-21"
	check := func(through, today string, want int) {
		t.Helper()
		if got := ClaimableDays(ptr(through), today); got != want {
			t.Errorf("ClaimableDays(%s, %s) = %d, want %d", through, today, got, want)
		}
	}
	// Day one is claimable for a new account (claimed through yesterday).
	check(AddDays(today, -1), today, 1)
	// Zero once claimed today, and never negative.
	check("2026-11-21", "2026-11-21", 0)
	check("2026-11-22", "2026-11-21", 0)
	// Piles up to ClaimMaxDays.
	check("2026-11-18", "2026-11-21", 3)
	check("2026-11-01", "2026-11-21", ClaimMaxDays)
	// Flips at Amsterdam midnight, not UTC midnight.
	check("2026-07-14", Day(at(t, "2026-07-14T21:59:00Z")), 0)
	check("2026-07-14", Day(at(t, "2026-07-14T22:01:00Z")), 1)
	// One day across the short spring-forward night.
	check(Day(at(t, "2026-03-28T12:00:00Z")), Day(at(t, "2026-03-28T23:30:00Z")), 1)
}

func TestTitlesUseFixedStarThresholds(t *testing.T) {
	cases := map[int]string{0: "Newcomer", 4: "Newcomer", 5: "Rookie", 10: "Regular", 29: "Contender", 30: "Veteran", 80: "Legend", 99: "Mythic", 100: "Immortal", 500: "Immortal"}
	for stars, want := range cases {
		if got := TitleFor(stars); got != want {
			t.Errorf("TitleFor(%d) = %s, want %s", stars, got, want)
		}
	}
	if got := NextTitleFor(3); got == nil || *got != (NextTitle{Name: "Rookie", Stars: 5, Remaining: 2}) {
		t.Errorf("NextTitleFor(3) = %+v", got)
	}
	if got := NextTitleFor(99); got == nil || *got != (NextTitle{Name: "Immortal", Stars: 100, Remaining: 1}) {
		t.Errorf("NextTitleFor(99) = %+v", got)
	}
	if got := NextTitleFor(100); got != nil {
		t.Errorf("NextTitleFor(100) = %+v, want nil", got)
	}
}

func TestClaimPileFillsTowardTheCap(t *testing.T) {
	if got := PileFor(ptr("2026-11-20"), "2026-11-21"); got != (ClaimPile{Days: 1, Gems: 10, Cap: ClaimCapGems, FullInDays: 9}) {
		t.Errorf("one day: %+v", got)
	}
	if got := PileFor(ptr("2026-11-01"), "2026-11-21"); got != (ClaimPile{Days: 10, Gems: ClaimCapGems, Cap: ClaimCapGems, FullInDays: 0}) {
		t.Errorf("full: %+v", got)
	}
	if got := PileFor(ptr("2026-11-21"), "2026-11-21"); got.Gems != 0 || got.FullInDays != 10 {
		t.Errorf("claimed today: %+v", got)
	}
}

func TestBountyForLevelsSumsTheNewLevelsOnly(t *testing.T) {
	cases := []struct{ paid, best, want int }{{0, 10, 55}, {3, 5, 4 + 5}, {5, 5, 0}, {5, 2, 0}}
	for _, c := range cases {
		if got := BountyForLevels(c.paid, c.best); got != c.want {
			t.Errorf("BountyForLevels(%d, %d) = %d, want %d", c.paid, c.best, got, c.want)
		}
	}
}

func TestStarBountyPaysNGemsForLevelN(t *testing.T) {
	cases := map[int]int{1: 1, 10: 10, 0: 0, 11: 0}
	for level, want := range cases {
		if got := StarBounty(level); got != want {
			t.Errorf("StarBounty(%d) = %d, want %d", level, got, want)
		}
	}
}
