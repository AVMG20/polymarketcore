// Package economy holds the hub's economy constants and the pure rules built
// on them (docs/platform-contract.md, "Economy constants"): titles, star
// bounties, the daily claim pile and Europe/Amsterdam calendar days. Only the
// hub creates gems: the welcome grant, the daily claim, star bounties and
// admin grants. Apps only spend them and refund their own spends.
//
// resources/js/shared/economy.ts holds the same values for the browser; keep
// the two in step.
package economy

import (
	"time"
	_ "time/tzdata"
)

const (
	StarterGems  = 50
	DailyGems    = 10
	ClaimCapGems = 100
	// ClaimMaxDays is how many days the pile takes to fill.
	ClaimMaxDays = ClaimCapGems / DailyGems
	// StarBountyBase: level n pays n × StarBountyBase gems the first time.
	StarBountyBase  = 1
	MaxStarsPerGame = 10

	// UnverifiedDailySpendCap is what an unverified app may spend per player per Amsterdam day.
	UnverifiedDailySpendCap = 10

	MaxDeveloperTokens = 10
	MaxDeveloperApps   = 5

	// StarFeedCollapseMinutes: star changes of one player in one game within this many minutes are one feed event.
	StarFeedCollapseMinutes = 10
	// AppOfflineAfterHours: an app unseen this long shows its games as "offline?".
	AppOfflineAfterHours = 24

	DayTimeZone = "Europe/Amsterdam"
)

// Amsterdam is the economy's clock: days start at Amsterdam midnight.
var Amsterdam = mustLoad(DayTimeZone)

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}

	return loc
}

// Title is a star title and the total it takes.
type Title struct {
	Name  string
	Stars int
}

// Titles by total stars, lowest first. Fixed counts, never percentages.
var Titles = []Title{
	{"Newcomer", 0},
	{"Rookie", 5},
	{"Regular", 10},
	{"Contender", 20},
	{"Veteran", 30},
	{"Expert", 40},
	{"Elite", 50},
	{"Master", 60},
	{"Champion", 70},
	{"Legend", 80},
	{"Mythic", 90},
	{"Immortal", 100},
}

// TitleFor is the title a player holds with stars total stars.
func TitleFor(stars int) string {
	title := Titles[0].Name
	for _, t := range Titles {
		if stars >= t.Stars {
			title = t.Name
		}
	}

	return title
}

// NextTitle is the next title up and how many stars it takes.
type NextTitle struct {
	Name      string `json:"name"`
	Stars     int    `json:"stars"`
	Remaining int    `json:"remaining"`
}

// NextTitleFor returns the next title, or nil at the top.
func NextTitleFor(stars int) *NextTitle {
	for _, t := range Titles {
		if t.Stars > stars {
			return &NextTitle{Name: t.Name, Stars: t.Stars, Remaining: t.Stars - stars}
		}
	}

	return nil
}

// StarBounty is what level (1-10) pays the first time a player reaches it.
func StarBounty(level int) int {
	if level < 1 || level > MaxStarsPerGame {
		return 0
	}

	return level * StarBountyBase
}

// BountyForLevels is what raising a personal best from paidBest to best pays:
// the sum of every new level's bounty, zero when best <= paidBest.
func BountyForLevels(paidBest, best int) int {
	gems := 0
	for level := max(0, paidBest) + 1; level <= min(best, MaxStarsPerGame); level++ {
		gems += StarBounty(level)
	}

	return gems
}

// Day returns the Amsterdam calendar date of t as YYYY-MM-DD.
func Day(t time.Time) string {
	return t.In(Amsterdam).Format(time.DateOnly)
}

func noon(day string) (time.Time, bool) {
	t, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return time.Time{}, false
	}

	return t.Add(12 * time.Hour), true
}

// AddDays shifts a YYYY-MM-DD day by days calendar days.
func AddDays(day string, days int) string {
	t, ok := noon(day)
	if !ok {
		return day
	}

	return t.AddDate(0, 0, days).Format(time.DateOnly)
}

// DaysBetween counts whole calendar days from from to to (negative when to is earlier).
func DaysBetween(from, to string) int {
	a, okA := noon(from)
	b, okB := noon(to)
	if !okA || !okB {
		return 0
	}

	return int(b.Sub(a).Round(24*time.Hour) / (24 * time.Hour))
}

// ClaimableDays is min(ClaimMaxDays, today - claimedThrough), never negative,
// and 1 for a player who never claimed.
func ClaimableDays(claimedThrough *string, today string) int {
	if claimedThrough == nil || *claimedThrough == "" {
		return 1
	}

	return max(0, min(ClaimMaxDays, DaysBetween(*claimedThrough, today)))
}

// ClaimPile is the daily pile for the claim UI: gems / cap ready, full in fullInDays days.
type ClaimPile struct {
	Days       int `json:"days"`
	Gems       int `json:"gems"`
	Cap        int `json:"cap"`
	FullInDays int `json:"fullInDays"`
}

// PileFor builds the pile of a player who claimed through claimedThrough.
func PileFor(claimedThrough *string, today string) ClaimPile {
	days := ClaimableDays(claimedThrough, today)

	return ClaimPile{
		Days:       days,
		Gems:       min(ClaimCapGems, days*DailyGems),
		Cap:        ClaimCapGems,
		FullInDays: max(0, ClaimMaxDays-days),
	}
}
