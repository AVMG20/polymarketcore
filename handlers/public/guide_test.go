package public

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"app/economy"
)

func TestGuideFillsEveryPlaceholder(t *testing.T) {
	out, err := Guide("https://core.example.com/")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "{{") {
		t.Error("an unfilled placeholder is left")
	}
	if !strings.Contains(out, "https://core.example.com/developers.md") {
		t.Error("the hub URL is not filled in")
	}
	if !regexp.MustCompile(`at most\s+` + strconv.Itoa(economy.UnverifiedDailySpendCap) + ` gems`).MatchString(out) {
		t.Error("the unverified spend cap is not filled in")
	}
}

func TestGuideRefusesUnknownPlaceholders(t *testing.T) {
	if _, err := renderGuide("{{NOPE}}", "x"); err == nil {
		t.Fatal("an unknown placeholder was accepted")
	}
}
