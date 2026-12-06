// Package emblem handles the players' drawn avatars: a small vector drawing
// (strokes and shapes on a 100x100 canvas) stored serialized in user.emblem.
// Every save goes through Serialize, which enforces the limits below;
// RenderSVG draws one as the standalone SVG served at /emblems/<id>.svg.
// resources/js/shared/emblem.ts holds the same rules for the editor.
package emblem

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"

	"app/support/check"
	"app/support/jsjson"
)

const (
	Version              = 1
	MaxElements          = 150
	HistoryLimit         = 30
	MaxPointsPerStroke   = 120
	MaxSerializedLength  = 30_000
	DefaultBackground    = "#312e81"
)

var Shapes = []string{"circle", "square", "triangle", "star"}

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Element is a stroke or a placed shape.
type Element struct {
	Kind     string
	Color    string
	Width    float64
	Points   [][2]float64
	Shape    string
	X        float64
	Y        float64
	Size     float64
	Rotation float64
}

// Data is a parsed emblem.
type Data struct {
	Background string
	Elements   []Element
}

func num(v any, lo, hi float64) (float64, bool) {
	f, ok := v.(float64)
	if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f < lo || f > hi {
		return 0, false
	}

	return f, true
}

func color(v any) (string, bool) {
	s, ok := v.(string)

	return s, ok && colorPattern.MatchString(s)
}

func element(v any) (Element, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return Element{}, false
	}
	var e Element
	var okColor bool
	switch m["kind"] {
	case "stroke":
		e.Kind = "stroke"
		e.Color, okColor = color(m["color"])
		width, okWidth := num(m["width"], 1, 18)
		points, okPoints := m["points"].([]any)
		if !okColor || !okWidth || !okPoints || len(points) < 1 || len(points) > MaxPointsPerStroke {
			return Element{}, false
		}
		e.Width = width
		for _, p := range points {
			pair, ok := p.([]any)
			if !ok || len(pair) != 2 {
				return Element{}, false
			}
			x, okX := num(pair[0], 0, 100)
			y, okY := num(pair[1], 0, 100)
			if !okX || !okY {
				return Element{}, false
			}
			e.Points = append(e.Points, [2]float64{x, y})
		}
	case "shape":
		e.Kind = "shape"
		shape, okShape := m["shape"].(string)
		e.Color, okColor = color(m["color"])
		var okX, okY, okSize, okRot bool
		e.X, okX = num(m["x"], 0, 100)
		e.Y, okY = num(m["y"], 0, 100)
		e.Size, okSize = num(m["size"], 4, 80)
		e.Rotation, okRot = num(m["rotation"], -180, 180)
		if !okShape || !slices.Contains(Shapes, shape) || !okColor || !okX || !okY || !okSize || !okRot {
			return Element{}, false
		}
		e.Shape = shape
	default:
		return Element{}, false
	}

	return e, true
}

// Parse reads an emblem from its serialized text, or from a decoded JSON
// value, or returns nil when it's not a valid emblem.
func Parse(value any) *Data {
	if s, ok := value.(string); ok {
		if s == "" || check.Len(s) > MaxSerializedLength {
			return nil
		}
		var decoded any
		if err := json.Unmarshal([]byte(s), &decoded); err != nil {
			return nil
		}
		if _, isString := decoded.(string); isString {
			return nil
		}

		return Parse(decoded)
	}
	m, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	if v, ok := m["version"].(float64); !ok || v != Version {
		return nil
	}
	background, ok := color(m["background"])
	if !ok {
		return nil
	}
	list, ok := m["elements"].([]any)
	if !ok || len(list) > MaxElements {
		return nil
	}
	data := &Data{Background: background, Elements: []Element{}}
	for _, item := range list {
		e, ok := element(item)
		if !ok {
			return nil
		}
		data.Elements = append(data.Elements, e)
	}
	if check.Len(data.serialize()) > MaxSerializedLength {
		return nil
	}

	return data
}

// Serialize checks an emblem and writes its canonical text, or "" when it's invalid.
func Serialize(value any) string {
	data := Parse(value)
	if data == nil {
		return ""
	}

	return data.serialize()
}

func (d *Data) serialize() string {
	var b strings.Builder
	fmt.Fprintf(&b, `{"version":%d,"background":%q,"elements":[`, Version, d.Background)
	for i, e := range d.Elements {
		if i > 0 {
			b.WriteByte(',')
		}
		if e.Kind == "stroke" {
			fmt.Fprintf(&b, `{"kind":"stroke","color":%q,"width":%s,"points":[`, e.Color, jsjson.Number(e.Width))
			for j, p := range e.Points {
				if j > 0 {
					b.WriteByte(',')
				}
				fmt.Fprintf(&b, "[%s,%s]", jsjson.Number(p[0]), jsjson.Number(p[1]))
			}
			b.WriteString("]}")

			continue
		}
		fmt.Fprintf(&b, `{"kind":"shape","shape":%q,"color":%q,"x":%s,"y":%s,"size":%s,"rotation":%s}`,
			e.Shape, e.Color, jsjson.Number(e.X), jsjson.Number(e.Y), jsjson.Number(e.Size), jsjson.Number(e.Rotation))
	}
	b.WriteString("]}")

	return b.String()
}

// Version is a short content hash for cache busting and the ETag of /emblems/:id.svg.
func VersionOf(serialized string) string {
	sum := sha256.Sum256([]byte(serialized))

	return hex.EncodeToString(sum[:])[:12]
}

func n(f float64) string { return jsjson.Number(f) }

func polygonPoints(e Element) string {
	count, start := 4, -45.0
	if e.Shape == "triangle" {
		count, start = 3, -90
	}
	points := make([]string, count)
	for i := range points {
		angle := ((start + e.Rotation + float64(i)*(360/float64(count))) * math.Pi) / 180
		radius := e.Size / 2
		points[i] = n(e.X+math.Cos(angle)*radius) + "," + n(e.Y+math.Sin(angle)*radius)
	}

	return strings.Join(points, " ")
}

func starPoints(e Element) string {
	points := make([]string, 10)
	for i := range points {
		angle := ((-90 + e.Rotation + float64(i)*36) * math.Pi) / 180
		radius := e.Size / 4.5
		if i%2 == 0 {
			radius = e.Size / 2
		}
		points[i] = n(e.X+math.Cos(angle)*radius) + "," + n(e.Y+math.Sin(angle)*radius)
	}

	return strings.Join(points, " ")
}

func strokePath(points [][2]float64) string {
	parts := make([]string, len(points))
	for i, p := range points {
		cmd := "M"
		if i > 0 {
			cmd = "L"
		}
		parts[i] = cmd + " " + n(p[0]) + " " + n(p[1])
	}

	return strings.Join(parts, " ")
}

// RenderSVG draws a valid emblem as a standalone 100x100 SVG document
// (matching the PnxEmblemSvg component), or "" when it isn't valid.
func RenderSVG(value any) string {
	data := Parse(value)
	if data == nil {
		return ""
	}
	var b strings.Builder
	for _, e := range data.Elements {
		switch {
		case e.Kind == "stroke":
			fmt.Fprintf(&b, `<path d="%s" stroke="%s" stroke-width="%s" fill="none" stroke-linecap="round" stroke-linejoin="round"/>`, strokePath(e.Points), e.Color, n(e.Width))
		case e.Shape == "circle":
			fmt.Fprintf(&b, `<circle cx="%s" cy="%s" r="%s" fill="%s"/>`, n(e.X), n(e.Y), n(e.Size/2), e.Color)
		case e.Shape == "square":
			fmt.Fprintf(&b, `<rect x="%s" y="%s" width="%s" height="%s" transform="rotate(%s %s %s)" fill="%s" rx="2"/>`,
				n(e.X-e.Size/2), n(e.Y-e.Size/2), n(e.Size), n(e.Size), n(e.Rotation), n(e.X), n(e.Y), e.Color)
		case e.Shape == "star":
			fmt.Fprintf(&b, `<polygon points="%s" fill="%s"/>`, starPoints(e), e.Color)
		default:
			fmt.Fprintf(&b, `<polygon points="%s" fill="%s"/>`, polygonPoints(e), e.Color)
		}
	}

	return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 100 100" width="100" height="100" preserveAspectRatio="xMidYMid slice"><rect fill="` +
		data.Background + `" width="100" height="100"/>` + b.String() + `</svg>`
}
