package feature_test

import (
	"net/http"
	"strings"
	"testing"

	"go.laravel.com/db"

	"app/registry"
	"app/requests"
	"app/tests"
)

func parseManifest(t *testing.T, body map[string]any) registry.Manifest {
	t.Helper()
	m, err := requests.ParseManifest(body)
	tests.NoErr(t, err)

	return m
}

func oneGame(slug string, extra map[string]any) map[string]any {
	g := map[string]any{"slug": slug, "name": "G"}
	for k, v := range extra {
		g[k] = v
	}

	return map[string]any{"games": []any{g}}
}

func TestManifestRefusesReservedSlugsAndAHashInPlayPath(t *testing.T) {
	for _, slug := range []string{"admin", "daily", "welcome"} {
		_, err := requests.ParseManifest(oneGame(slug, nil))
		if err == nil || !strings.Contains(err.Error(), "reserved") {
			t.Fatalf("slug %s: want a reserved error, got %v", slug, err)
		}
	}
	if _, err := requests.ParseManifest(oneGame("ok-slug", map[string]any{"playPath": "/play#x"})); err == nil {
		t.Fatal("playPath with # accepted")
	}
	if _, err := requests.ParseManifest(oneGame("ok-slug", map[string]any{"playPath": "/play?x=1"})); err != nil {
		t.Fatalf("playPath with query refused: %v", err)
	}
}

func TestManifestTakesListedIconsAndImagesAndRefusesOthers(t *testing.T) {
	parse := func(icon string) error {
		_, err := requests.ParseManifest(oneGame("ok-slug", map[string]any{"icon": icon}))

		return err
	}
	tests.NoErr(t, parse("lucide:crosshair"))
	tests.NoErr(t, parse("https://example.com/icon.png"))
	if err := parse("lucide:not-an-icon"); err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("want not available, got %v", err)
	}
	svg := func(body string) string {
		return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 64 64">` + body + `</svg>`
	}
	tests.NoErr(t, parse(svg(`<rect width="64" height="64" fill="#123"/>`)))
	for _, bad := range []string{svg(`<script>alert(1)</script>`), svg(`<rect onload="x()"/>`), svg(`<!--` + strings.Repeat("x", 17_000) + `-->`)} {
		if parse(bad) == nil {
			t.Fatalf("svg accepted: %.60s", bad)
		}
	}
}

func TestParallelManifestsClaimingOneSlugLeaveOneOwner(t *testing.T) {
	ctx := tests.New(t).Context()
	a := tests.CreateAppWithGame(t, ctx, 3)
	b := tests.CreateAppWithGame(t, ctx, 3)
	slug := slugID("race", 8)
	// Each app also keeps its own game, so the race manifest doesn't retire it.
	manifest := func(own string) registry.Manifest {
		return parseManifest(t, map[string]any{"games": []any{
			map[string]any{"slug": own, "name": "Own"},
			map[string]any{"slug": slug, "name": "Race"},
		}})
	}
	ma, mb := manifest(a.Game), manifest(b.Game)
	out := tests.Burst(10, func(i int) ([]registry.ManifestGameResult, error) {
		if i%2 == 1 {
			return registry.ApplyManifest(ctx, a.AppID, ma)
		}

		return registry.ApplyManifest(ctx, b.AppID, mb)
	})
	winner, err := db.SelectOne[string](ctx, `select app_id from games where slug = ?`, slug)
	tests.NoErr(t, err)
	tests.Equal(t, tests.AllStatus(out.Failed, http.StatusForbidden), true)
	tests.Equal(t, len(out.OK), 5)
	tests.Equal(t, len(out.Failed), 5)
	// The loser can't take it over later either.
	loser := a
	if winner == a.AppID {
		loser = b
	}
	_, err = registry.ApplyManifest(ctx, loser.AppID, parseManifest(t, oneGame(slug, nil)))
	tests.WantStatus(t, err, http.StatusForbidden)
}
