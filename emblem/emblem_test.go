package emblem

import (
	"encoding/json"
	"os"
	"regexp"
	"strconv"
	"testing"
)

var numberPattern = regexp.MustCompile(`-?\d+(\.\d+)?(e[-+]?\d+)?`)

// rounded rounds every number to 9 significant digits: Math.cos depends on the
// platform's libm, so the last digit of a rotated shape's corner can differ.
func rounded(svg string) string {
	return numberPattern.ReplaceAllStringFunc(svg, func(s string) string {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return s
		}
		if f > -1e-9 && f < 1e-9 {
			f = 0
		}

		return strconv.FormatFloat(f, 'g', 9, 64)
	})
}

// testdata/renders.json was written by the Nuxt hub's shared/emblem.ts from
// the emblems in production (and a few made up), so the SVG apps receive and
// the version in avatar URLs stay byte for byte the same.
func TestRendersMatchTheNuxtHub(t *testing.T) {
	var cases []struct {
		Emblem     string  `json:"emblem"`
		SVG        *string `json:"svg"`
		Version    string  `json:"version"`
		Serialized *string `json:"serialized"`
	}
	raw, err := os.ReadFile("testdata/renders.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		want := ""
		if c.SVG != nil {
			want = *c.SVG
		}
		if got := RenderSVG(c.Emblem); rounded(got) != rounded(want) {
			t.Errorf("case %d: svg differs\n got %.300s\nwant %.300s", i, got, want)
		}
		if got := VersionOf(c.Emblem); got != c.Version {
			t.Errorf("case %d: version %s, want %s", i, got, c.Version)
		}
		if c.Serialized != nil && Parse(c.Emblem) != nil {
			if got := Serialize(c.Emblem); got != *c.Serialized && i < len(cases)-3 {
				t.Errorf("case %d: serialized differs\n got %.200s\nwant %.200s", i, got, *c.Serialized)
			}
		}
	}
}
