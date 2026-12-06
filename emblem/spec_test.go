package emblem

import (
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"testing"
)

// Ported from the Nuxt hub's test/emblem.spec.ts.

func shape(over map[string]any) map[string]any {
	m := map[string]any{"kind": "shape", "shape": "star", "color": "#ff0000", "x": 50.0, "y": 50.0, "size": 30.0, "rotation": 0.0}
	for k, v := range over {
		m[k] = v
	}

	return m
}

func stroke(over map[string]any) map[string]any {
	m := map[string]any{"kind": "stroke", "color": "#ffffff", "width": 6.0, "points": []any{[]any{10.0, 10.0}, []any{20.0, 30.0}}}
	for k, v := range over {
		m[k] = v
	}

	return m
}

func emblemOf(elements []any, over map[string]any) map[string]any {
	m := map[string]any{"version": 1.0, "background": "#312e81", "elements": elements}
	for k, v := range over {
		m[k] = v
	}

	return m
}

func points(n int, x, y float64) []any {
	out := make([]any, n)
	for i := range out {
		out[i] = []any{x, y}
	}

	return out
}

func TestEmblemAcceptsStrokesAndShapesAsAnObjectOrAString(t *testing.T) {
	text := `{"version":1,"background":"#312e81","elements":[` +
		`{"kind":"stroke","color":"#ffffff","width":6,"points":[[10,10],[20,30]]},` +
		`{"kind":"shape","shape":"star","color":"#ff0000","x":50,"y":50,"size":30,"rotation":0},` +
		`{"kind":"shape","shape":"circle","color":"#ff0000","x":50,"y":50,"size":30,"rotation":0},` +
		`{"kind":"shape","shape":"square","color":"#ff0000","x":50,"y":50,"size":30,"rotation":45},` +
		`{"kind":"shape","shape":"triangle","color":"#ff0000","x":50,"y":50,"size":30,"rotation":0}]}`
	var decoded any
	if err := json.Unmarshal([]byte(text), &decoded); err != nil {
		t.Fatal(err)
	}
	if Parse(decoded) == nil || Parse(text) == nil {
		t.Fatal("valid emblem refused")
	}
	if got := Serialize(decoded); got != text {
		t.Fatalf("Serialize(object) = %s", got)
	}
	if got := Serialize(text); got != text {
		t.Fatalf("Serialize(string) = %s", got)
	}
	empty := `{"version":1,"background":"#312e81","elements":[]}`
	if got := Serialize(empty); got != empty {
		t.Fatalf("empty emblem: %s", got)
	}
}

func TestEmblemRefusesAnythingThatIsNotAnEmblem(t *testing.T) {
	for _, bad := range []any{nil, "", "not json", 42.0, []any{}, map[string]any{},
		emblemOf([]any{}, map[string]any{"version": 2.0}),
		emblemOf([]any{}, map[string]any{"background": "red"}),
		emblemOf([]any{}, map[string]any{"elements": "x"})} {
		if Parse(bad) != nil {
			t.Errorf("accepted %#v", bad)
		}
	}
}

func TestEmblemChecksEveryElement(t *testing.T) {
	bad := []any{
		stroke(map[string]any{"color": "#fff"}),
		stroke(map[string]any{"width": 0.0}),
		stroke(map[string]any{"width": 19.0}),
		stroke(map[string]any{"points": []any{}}),
		stroke(map[string]any{"points": []any{[]any{101.0, 0.0}}}),
		stroke(map[string]any{"points": []any{[]any{1.0, 2.0, 3.0}}}),
		stroke(map[string]any{"points": points(MaxPointsPerStroke+1, 1, 1)}),
		shape(map[string]any{"shape": "hexagon"}),
		shape(map[string]any{"size": 3.0}),
		shape(map[string]any{"size": 81.0}),
		shape(map[string]any{"x": -1.0}),
		shape(map[string]any{"rotation": 181.0}),
		shape(map[string]any{"x": math.NaN()}),
		map[string]any{"kind": "text", "color": "#ffffff"},
	}
	for _, e := range bad {
		if Serialize(emblemOf([]any{e}, nil)) != "" {
			t.Errorf("accepted element %#v", e)
		}
	}
	if Serialize(emblemOf([]any{stroke(map[string]any{"points": points(MaxPointsPerStroke, 1, 1)})}, nil)) == "" {
		t.Error("refused a stroke with the maximum points")
	}
}

func TestEmblemCapsTheElementCountAndTheSerializedSize(t *testing.T) {
	shapes := func(n int) []any {
		out := make([]any, n)
		for i := range out {
			out[i] = shape(nil)
		}

		return out
	}
	if Serialize(emblemOf(shapes(MaxElements), nil)) == "" {
		t.Error("refused the maximum element count")
	}
	if Serialize(emblemOf(shapes(MaxElements+1), nil)) != "" {
		t.Error("accepted too many elements")
	}
	long := make([]any, 30)
	for i := range long {
		long[i] = stroke(map[string]any{"points": points(MaxPointsPerStroke, 12.34, 56.78)})
	}
	data := emblemOf(long, nil)
	text, _ := json.Marshal(data)
	if len(text) <= MaxSerializedLength {
		t.Fatalf("fixture too short: %d", len(text))
	}
	if Serialize(data) != "" || Parse(string(text)) != nil {
		t.Error("accepted an oversized emblem")
	}
}

func TestEmblemRendersValidEmblemsToStandaloneSVG(t *testing.T) {
	data := emblemOf([]any{
		stroke(nil),
		shape(map[string]any{"shape": "circle"}),
		shape(map[string]any{"shape": "square", "rotation": 45.0}),
		shape(map[string]any{"shape": "star"}),
		shape(map[string]any{"shape": "triangle"}),
	}, nil)
	text, _ := json.Marshal(data)
	svg := RenderSVG(string(text))
	if !regexp.MustCompile(`^<svg xmlns="http://www\.w3\.org/2000/svg" viewBox="0 0 100 100" width="100" height="100"`).MatchString(svg) {
		t.Fatalf("svg start: %.120s", svg)
	}
	for _, part := range []string{`<rect fill="#312e81" width="100" height="100"/>`, `<path d="M 10 10 L 20 30"`, `<circle cx="50" cy="50" r="15" fill="#ff0000"/>`, `transform="rotate(45 50 50)"`, `<polygon points=`} {
		if !strings.Contains(svg, part) {
			t.Errorf("svg lacks %s", part)
		}
	}
	if !strings.HasSuffix(svg, "</svg>") {
		t.Error("svg does not end with </svg>")
	}
	if RenderSVG("not json") != "" || RenderSVG(nil) != "" {
		t.Error("rendered an invalid emblem")
	}
}
