package registry

import (
	"fmt"
	"regexp"
	"strings"

	"app/support/check"
)

// GameIconNames are the lucide icons a manifest may name as lucide:<name>
// (resources/js/shared/game-icons.ts maps them to components).
var GameIconNames = []string{
	"anchor", "atom", "axe", "bike", "biohazard", "bird", "blocks", "bomb", "bot", "brain", "bug", "building", "car",
	"castle", "cat", "cherry", "circle-dot", "club", "coins", "compass", "cpu", "crosshair", "crown", "diamond", "dices",
	"dog", "drum", "egg", "factory", "feather", "fish", "flag", "flame", "footprints", "gamepad", "gamepad-2", "gem",
	"ghost", "grid-3x3", "guitar", "hammer", "heart", "hourglass", "joystick", "key", "leaf", "lock", "map", "moon",
	"mountain", "music", "orbit", "palette", "pickaxe", "pizza", "plane", "puzzle", "rabbit", "rocket", "satellite",
	"shapes", "shell", "shield", "ship", "skull", "snowflake", "spade", "sparkles", "sprout", "star", "sun", "sword",
	"swords", "target", "tent", "timer", "tree-pine", "trophy", "turtle", "wand", "zap",
}

// MaxSVGIconLength is the most characters an inline SVG icon may have.
const MaxSVGIconLength = 16_384

// IsInlineSVG reports whether an icon is inline SVG markup.
func IsInlineSVG(icon string) bool {
	t := strings.TrimSpace(icon)

	return strings.HasPrefix(t, "<svg") && strings.HasSuffix(t, "</svg>")
}

var (
	svgOpen     = regexp.MustCompile(`^<svg[\s>]`)
	svgXMLNS    = regexp.MustCompile(`xmlns="http://www\.w3\.org/2000/svg"`)
	svgDangers  = regexp.MustCompile(`(?i)<script|<foreignObject|\son[a-z]+\s*=|javascript:`)
	svgTooLong  = fmt.Sprintf("an SVG icon must be at most %d characters", MaxSVGIconLength)
	svgNoXMLNS  = `an SVG icon must be an <svg> element with xmlns="http://www.w3.org/2000/svg"`
	svgNoScript = "an SVG icon must not contain scripts, event handlers or foreignObject"
)

// InlineSVGProblem says why inline SVG is refused, or "". Scripts, handlers
// and embedded HTML are refused even though <img> wouldn't run them.
func InlineSVGProblem(icon string) string {
	switch {
	case check.Len(icon) > MaxSVGIconLength:
		return svgTooLong
	case !svgOpen.MatchString(strings.TrimSpace(icon)) || !svgXMLNS.MatchString(icon):
		return svgNoXMLNS
	case svgDangers.MatchString(icon):
		return svgNoScript
	}

	return ""
}
