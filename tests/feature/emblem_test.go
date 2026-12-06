package feature_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"go.laravel.com/db"

	"app/emblem"
	"app/readmodel"
	"app/services"
	"app/tests"
)

// drawingJSON is a distinct valid emblem per n, serialized as the Nuxt client did.
func drawingJSON(n int) string {
	return fmt.Sprintf(`{"version":1,"background":"#312e81","elements":[{"kind":"shape","shape":"circle","color":"#ffffff","x":%d,"y":50,"size":10,"rotation":0}]}`, n%100)
}

// drawing is that emblem as a decoded JSON body.
func drawing(n int) any {
	var v any
	if err := json.Unmarshal([]byte(drawingJSON(n)), &v); err != nil {
		panic(err)
	}

	return v
}

func saveEmblem(t *testing.T, ctx context.Context, id string, input any) emblem.Saved {
	t.Helper()
	saved, err := emblem.Save(ctx, id, input, true)
	tests.NoErr(t, err)

	return saved
}

func savedEmblem(t *testing.T, ctx context.Context, id string) *string {
	t.Helper()
	v, err := db.SelectOne[*string](ctx, `select emblem from "user" where id = ?`, id)
	tests.NoErr(t, err)

	return v
}

func historyCount(t *testing.T, ctx context.Context, id string) int {
	t.Helper()
	n, err := db.SelectOne[int](ctx, `select count(*)::int from emblem_history where user_id = ?`, id)
	tests.NoErr(t, err)

	return n
}

func emblemHistory(t *testing.T, ctx context.Context, id string) []emblem.HistoryEntry {
	t.Helper()
	h, err := emblem.History(ctx, id)
	tests.NoErr(t, err)

	return h
}

func TestSavingAnEmblemStoresItAndAHistoryRow(t *testing.T) {
	ctx := tests.New(t).Context()
	id := tests.CreatePlayer(t, ctx, 0)
	res := saveEmblem(t, ctx, id, drawing(1))
	tests.Equal(t, *res.Emblem, drawingJSON(1))
	tests.Equal(t, *savedEmblem(t, ctx, id), *res.Emblem)
	history := emblemHistory(t, ctx, id)
	tests.Equal(t, len(history), 1)
	tests.Equal(t, history[0].ID, *res.HistoryID)
	tests.Equal(t, history[0].Emblem, *res.Emblem)
}

func TestASerializedEmblemIsAcceptedAndTheNewestSaveIsNotRepeated(t *testing.T) {
	ctx := tests.New(t).Context()
	id := tests.CreatePlayer(t, ctx, 0)
	first := saveEmblem(t, ctx, id, drawingJSON(2))
	again := saveEmblem(t, ctx, id, drawing(2))
	tests.Equal(t, *again.HistoryID, *first.HistoryID)
	tests.Equal(t, historyCount(t, ctx, id), 1)
}

func TestInvalidEmblemsAndAMissingFieldTouchNothing(t *testing.T) {
	ctx := tests.New(t).Context()
	id := tests.CreatePlayer(t, ctx, 0)
	saveEmblem(t, ctx, id, drawing(3))
	_, err := emblem.Save(ctx, id, map[string]any{"version": float64(1), "background": "red", "elements": []any{}}, true)
	tests.WantStatus(t, err, 400)
	_, err = emblem.Save(ctx, id, "nope", true)
	tests.WantStatus(t, err, 400)
	_, err = emblem.Save(ctx, id, nil, false)
	tests.WantStatus(t, err, 400)
	tests.Equal(t, *savedEmblem(t, ctx, id), drawingJSON(3))
	tests.Equal(t, historyCount(t, ctx, id), 1)
}

func TestTheHistoryKeepsTheNewestSaves(t *testing.T) {
	ctx := tests.New(t).Context()
	id := tests.CreatePlayer(t, ctx, 0)
	for i := range emblem.HistoryLimit + 3 {
		saveEmblem(t, ctx, id, drawing(i))
	}
	history := emblemHistory(t, ctx, id)
	tests.Equal(t, len(history), emblem.HistoryLimit)
	tests.Equal(t, historyCount(t, ctx, id), emblem.HistoryLimit)
	tests.Equal(t, history[0].Emblem, drawingJSON(emblem.HistoryLimit+2))
	tests.Equal(t, history[len(history)-1].Emblem, drawingJSON(3))
}

func TestParallelEmblemSavesNeverLeaveMoreThanTheLimit(t *testing.T) {
	ctx := tests.New(t).Context()
	id := tests.CreatePlayer(t, ctx, 0)
	out := tests.Burst(emblem.HistoryLimit+10, func(i int) (emblem.Saved, error) { return emblem.Save(ctx, id, drawing(i), true) })
	tests.Equal(t, len(out.Failed), 0)
	tests.Equal(t, len(out.OK), emblem.HistoryLimit+10)
	tests.Equal(t, historyCount(t, ctx, id), emblem.HistoryLimit)
}

func TestClearingTheEmblemKeepsTheHistory(t *testing.T) {
	ctx := tests.New(t).Context()
	id := tests.CreatePlayer(t, ctx, 0)
	saveEmblem(t, ctx, id, drawing(4))
	cleared := saveEmblem(t, ctx, id, nil)
	if cleared.Emblem != nil || cleared.HistoryID != nil {
		t.Fatalf("want {null, null}, got %+v", cleared)
	}
	if savedEmblem(t, ctx, id) != nil {
		t.Fatal("emblem not cleared")
	}
	tests.Equal(t, historyCount(t, ctx, id), 1)
}

func TestEmblemHistoryIsPerPlayer(t *testing.T) {
	ctx := tests.New(t).Context()
	a := tests.CreatePlayer(t, ctx, 0)
	b := tests.CreatePlayer(t, ctx, 0)
	saveEmblem(t, ctx, a, drawing(5))
	history := emblemHistory(t, ctx, b)
	if history == nil || len(history) != 0 {
		t.Fatalf("want [], got %#v", history)
	}
}

func TestReadModelsCarryTheEmblemAndPrestige(t *testing.T) {
	ctx := tests.New(t).Context()
	id := tests.CreatePlayer(t, ctx, 0)
	_, err := db.Exec(ctx, `update "user" set prestige = 2 where id = ?`, id)
	tests.NoErr(t, err)
	saved := saveEmblem(t, ctx, id, drawing(6))
	profile, err := readmodel.PlayerProfile(ctx, id, nil)
	tests.NoErr(t, err)
	tests.Equal(t, *profile.Player.Emblem, *saved.Emblem)
	tests.Equal(t, profile.Player.Prestige, 2)
	if _, err := db.Exec(ctx, `update "user" set prestige = 5 where id = ?`, id); err == nil {
		t.Fatal("prestige 5 was accepted")
	}
	feed, err := readmodel.Feed(ctx, readmodel.FeedFilter{Limit: 200})
	tests.NoErr(t, err)
	for _, event := range feed {
		raw, err := json.Marshal(event.Player)
		tests.NoErr(t, err)
		var fields map[string]any
		tests.NoErr(t, json.Unmarshal(raw, &fields))
		if _, ok := fields["emblem"]; !ok {
			t.Fatalf("feed player without emblem: %s", raw)
		}
		if _, ok := fields["prestige"].(float64); !ok {
			t.Fatalf("feed player prestige is not a number: %s", raw)
		}
	}
}

// tokenImage is the image claim of a launch token.
func tokenImage(t *testing.T, ctx context.Context, userID, appID string) any {
	t.Helper()
	token, err := services.From(ctx).Keys.For(ctx, userID, appID, tests.HubURL)
	tests.NoErr(t, err)
	parts := strings.Split(token, ".")
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	tests.NoErr(t, err)
	var claims map[string]any
	tests.NoErr(t, json.Unmarshal(payload, &claims))

	return claims["image"]
}

func TestTheEmblemRendersAsSVGAndLeadsUserImageOnLaunchTokens(t *testing.T) {
	ctx := tests.New(t).Context()
	id := tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 3)
	fallback := "https://cdn.example/fallback.png"
	_, err := db.Exec(ctx, `update "user" set image = ? where id = ?`, fallback, id)
	tests.NoErr(t, err)

	// Before an emblem is saved, launch tokens carry user.image and no SVG exists.
	svg, _, err := emblem.PlayerSVG(ctx, id)
	tests.NoErr(t, err)
	tests.Equal(t, svg, "")
	tests.Equal(t, tokenImage(t, ctx, id, app.AppID), any(fallback))

	// Saving an emblem switches the avatar URL to the versioned SVG endpoint.
	first := saveEmblem(t, ctx, id, drawing(7))
	svg, version, err := emblem.PlayerSVG(ctx, id)
	tests.NoErr(t, err)
	tests.Equal(t, version, emblem.VersionOf(*first.Emblem))
	if !strings.Contains(svg, `<svg xmlns="http://www.w3.org/2000/svg"`) {
		t.Fatalf("not an svg: %.80s", svg)
	}
	withEmblem := tokenImage(t, ctx, id, app.AppID)
	tests.Equal(t, withEmblem, any(*emblem.AvatarURL(tests.HubURL, id, &fallback, first.Emblem)))
	if !regexp.MustCompile(`/emblems/` + regexp.QuoteMeta(id) + `\.svg\?v=` + version + `$`).MatchString(withEmblem.(string)) {
		t.Fatalf("unexpected avatar URL %v", withEmblem)
	}

	// Updating the emblem bumps the cache-busting query param.
	second := saveEmblem(t, ctx, id, drawing(8))
	updated := tokenImage(t, ctx, id, app.AppID)
	if updated == withEmblem || !strings.Contains(updated.(string), "?v="+emblem.VersionOf(*second.Emblem)) {
		t.Fatalf("avatar URL not bumped: %v", updated)
	}

	// Clearing the emblem falls back to user.image again.
	saveEmblem(t, ctx, id, nil)
	svg, _, err = emblem.PlayerSVG(ctx, id)
	tests.NoErr(t, err)
	tests.Equal(t, svg, "")
	tests.Equal(t, tokenImage(t, ctx, id, app.AppID), any(fallback))
}
