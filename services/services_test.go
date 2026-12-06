package services

import (
	"slices"
	"testing"
)

func TestTrustedHostsCoverEveryConfiguredURLAndTheExtraPatterns(t *testing.T) {
	got := TrustedHostsFor("https://polymarket.avmg.nl", "https://polymarket.avmg.nl/", []string{"https://casino.example.com", "not a url"}, "core.avmg.nl, *.preview.test ,")
	want := []string{"*.bitploy.nl", "localhost", "127.0.0.1", "[::1]", "polymarket.avmg.nl", "*.polymarket.avmg.nl", "casino.example.com", "*.casino.example.com", "core.avmg.nl", "*.preview.test"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v\nwant %v", got, want)
	}
}
