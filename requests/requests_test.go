package requests

import (
	"encoding/json"
	"os"
	"testing"
)

// testdata/validation.json holds what the Nuxt hub's zod schemas answered for
// these inputs: the first issue as "path: message", or that the input passed.
func TestMessagesMatchTheNuxtHubsZodSchemas(t *testing.T) {
	var cases map[string][]struct {
		Input  any `json:"input"`
		Result struct {
			OK      bool   `json:"ok"`
			Message string `json:"message"`
		} `json:"result"`
	}
	raw, err := os.ReadFile("testdata/validation.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	parsers := map[string]func(any) error{
		"spend":          func(v any) error { _, err := ParseSpend(v); return err },
		"refund":         func(v any) error { _, err := ParseRefund(v); return err },
		"stars":          func(v any) error { _, err := ParseStars(v); return err },
		"starsQuery":     func(v any) error { _, err := ParseStarsQuery(v); return err },
		"testLaunch":     func(v any) error { _, err := ParseTestLaunch(v); return err },
		"devToken":       func(v any) error { _, err := ParseTokenName(v); return err },
		"gameOrder":      func(v any) error { _, err := ParseGameOrder(v); return err },
		"meAppPatch":     func(v any) error { _, err := ParseOwnAppUpdate(v); return err },
		"updateApp":      func(v any) error { _, err := ParseUpdateApp(v); return err },
		"adminUpdateApp": func(v any) error { _, err := ParseAdminUpdateApp(v); return err },
		"registerApp":    func(v any) error { _, err := ParseRegisterApp(v); return err },
		"pwReset":        func(v any) error { _, err := ParsePasswordReset(v); return err },
		"adminPlayers":   func(v any) error { _, err := ParseAdminPlayers(v); return err },
		"history":        func(v any) error { _, err := ParseHistory(v); return err },
		"stats":          func(v any) error { _, err := ParseStatsRange(v); return err },
		"leaderboard":    func(v any) error { _, err := ParseLeaderboard(v); return err },
		"feed":           func(v any) error { _, err := ParseFeedBefore(v); return err },
		"search":         func(v any) error { _, err := ParseSearch(v); return err },
		"adminSetAdmin":  func(v any) error { _, err := ParseSetAdmin(v); return err },
		"ownedGame":      func(v any) error { _, err := ParseOwnedGame(v); return err },
		"manifest":       func(v any) error { _, err := ParseManifest(v); return err },
	}
	for name, list := range cases {
		parse := parsers[name]
		if parse == nil {
			t.Errorf("no parser for %s", name)

			continue
		}
		for _, c := range list {
			err := parse(c.Input)
			got := ""
			if err != nil {
				got = err.Error()
			}
			input, _ := json.Marshal(c.Input)
			if c.Result.OK && err != nil {
				t.Errorf("%s %.80s: got %q, want it to pass", name, input, got)
			}
			if !c.Result.OK && got != c.Result.Message {
				t.Errorf("%s %.80s:\n got %q\nwant %q", name, input, got, c.Result.Message)
			}
		}
	}
}
