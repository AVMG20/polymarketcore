package feature_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/economy"
	"app/readmodel"
	"app/registry"
	"app/tests"
)

func listedSlugs(t *testing.T, ctx context.Context, viewer *readmodel.Viewer, slug string) []string {
	t.Helper()
	list, err := readmodel.Games(ctx, viewer, readmodel.GameFilter{Slug: slug})
	tests.NoErr(t, err)
	out := []string{}
	for _, g := range list {
		out = append(out, g.Slug)
	}

	return out
}

func TestAnUnverifiedAppsPublicGameIsListedOnlyForItsOwner(t *testing.T) {
	ctx := tests.New(t).Context()
	owner := tests.CreatePlayer(t, ctx, 0)
	other := tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{Unverified: true, OwnerUserID: owner})
	want := []string{app.Game}
	tests.Equal(t, slices.Equal(listedSlugs(t, ctx, &readmodel.Viewer{ID: owner}, app.Game), want), true, "owner")
	tests.Equal(t, len(listedSlugs(t, ctx, &readmodel.Viewer{ID: other}, app.Game)), 0, "other")
	tests.Equal(t, len(listedSlugs(t, ctx, nil, app.Game)), 0, "visitor")
	tests.Equal(t, slices.Equal(listedSlugs(t, ctx, &readmodel.Viewer{ID: other, Admin: true}, app.Game), want), true, "admin")
	_, err := db.Exec(ctx, `update apps set verified = true where id = ?`, app.AppID)
	tests.NoErr(t, err)
	tests.Equal(t, slices.Equal(listedSlugs(t, ctx, &readmodel.Viewer{ID: other}, app.Game), want), true, "other after verify")
	tests.Equal(t, slices.Equal(listedSlugs(t, ctx, nil, app.Game), want), true, "visitor after verify")
}

func setOwnStatus(t *testing.T, ctx context.Context, owner, appID, status string) (*string, error) {
	t.Helper()
	app, err := registry.SetOwnStatus(ctx, owner, appID, status)
	if err != nil {
		return nil, err
	}

	return &app.Status, nil
}

func TestTheOwnerSwitchesTheirAppOffAndOn(t *testing.T) {
	ctx := tests.New(t).Context()
	owner := tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: owner})
	status, err := setOwnStatus(t, ctx, owner, app.AppID, "disabled")
	tests.NoErr(t, err)
	tests.Equal(t, *status, "disabled")
	status, err = setOwnStatus(t, ctx, owner, app.AppID, "active")
	tests.NoErr(t, err)
	tests.Equal(t, *status, "active")
	stranger := tests.CreatePlayer(t, ctx, 0)
	_, err = setOwnStatus(t, ctx, stranger, app.AppID, "disabled")
	tests.WantStatus(t, err, http.StatusNotFound)
}

func TestAnAdminDisabledAppStaysOff(t *testing.T) {
	ctx := tests.New(t).Context()
	owner := tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: owner})
	row := appRow(t, ctx, app.AppID)
	_, err := registry.Update(ctx, &row, registry.Changes{Status: ptr("disabled"), DisabledByAdmin: ptr(true)})
	tests.NoErr(t, err)
	_, err = setOwnStatus(t, ctx, owner, app.AppID, "active")
	tests.WantStatus(t, err, http.StatusForbidden)
	row = appRow(t, ctx, app.AppID)
	_, err = registry.Update(ctx, &row, registry.Changes{Status: ptr("active"), DisabledByAdmin: ptr(false)})
	tests.NoErr(t, err)
	tests.Equal(t, appRow(t, ctx, app.AppID).Status, "active")
}

func TestEnablingAnAppCountsTowardTheActiveAppLimit(t *testing.T) {
	ctx := tests.New(t).Context()
	owner := tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: owner})
	_, err := setOwnStatus(t, ctx, owner, app.AppID, "disabled")
	tests.NoErr(t, err)
	for range economy.MaxDeveloperApps {
		tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: owner})
	}
	_, err = setOwnStatus(t, ctx, owner, app.AppID, "active")
	tests.WantStatus(t, err, http.StatusBadRequest)
}

func as(t *testing.T, client *laraveltest.Client, ctx context.Context, id string) *laraveltest.Client {
	t.Helper()
	user := loadUser(t, ctx, id)

	return client.ActingAs(&user)
}

func TestOnlyTheOwnerSetsAndClearsTheRepoURL(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner := tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: owner})
	as(t, client, ctx, owner).PatchJSON("/api/me/apps/"+app.AppID, map[string]any{"repoUrl": "https://github.com/me/my-game"}).AssertOK()
	tests.Equal(t, deref(appRow(t, ctx, app.AppID).RepoURL), "https://github.com/me/my-game")
	as(t, client, ctx, tests.CreatePlayer(t, ctx, 0)).PatchJSON("/api/me/apps/"+app.AppID, map[string]any{"repoUrl": nil}).AssertNotFound()
	as(t, client, ctx, owner).PatchJSON("/api/me/apps/"+app.AppID, map[string]any{"repoUrl": nil}).AssertOK()
	tests.Equal(t, appRow(t, ctx, app.AppID).RepoURL == nil, true)
}

type ownedGameResponse struct {
	Game registry.OwnedGame `json:"game"`
}

func TestTheOwnerEditsTheirGameAndOthersOrRetiredGamesAreBlocked(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner := tests.CreatePlayer(t, ctx, 0)
	stranger := tests.CreatePlayer(t, ctx, 0)
	app := tests.CreateAppWithGame(t, ctx, 2, tests.AppOptions{OwnerUserID: owner, Visibility: "public"})
	path := "/api/me/apps/" + app.AppID + "/games/" + app.Game

	updated := as(t, client, ctx, owner).PatchJSON(path, map[string]any{
		"name":        "Renamed Game",
		"tagline":     "Fresh tagline",
		"description": "## Rules\nHave fun",
		"playPath":    "/play",
		"icon":        "lucide:rocket",
		"cover":       "https://example.com/banner.png",
		"video":       "https://youtu.be/cuH7JPnvHY0",
		"accent":      "#7c5cff",
		"visibility":  "draft",
	}).AssertOK().JSON[ownedGameResponse]().Game
	tests.Equal(t, updated.Slug, app.Game)
	tests.Equal(t, updated.Name, "Renamed Game")
	tests.Equal(t, deref(updated.Tagline), "Fresh tagline")
	tests.Equal(t, deref(updated.Description), "## Rules\nHave fun")
	tests.Equal(t, updated.PlayPath, "/play")
	tests.Equal(t, deref(updated.Icon), "lucide:rocket")
	tests.Equal(t, deref(updated.Cover), "https://example.com/banner.png")
	tests.Equal(t, deref(updated.Video), "https://youtu.be/cuH7JPnvHY0")
	tests.Equal(t, deref(updated.Accent), "#7c5cff")
	tests.Equal(t, updated.Visibility, "draft")
	tests.Equal(t, updated.Counts, false)

	listed, err := registry.OwnedGames(ctx, app.AppID, tests.HubURL)
	tests.NoErr(t, err)
	tests.Equal(t, len(listed), 1)
	tests.Equal(t, listed[0].Visibility, "draft")

	as(t, client, ctx, stranger).PatchJSON(path, map[string]any{"visibility": "public"}).AssertNotFound()

	republished := as(t, client, ctx, owner).PatchJSON(path, map[string]any{"visibility": "public"}).AssertOK().JSON[ownedGameResponse]().Game
	tests.Equal(t, republished.Visibility, "public")
	tests.Equal(t, republished.Counts, true)

	_, err = registry.ApplyManifest(ctx, app.AppID, registry.Manifest{Games: []registry.ManifestGame{}})
	tests.NoErr(t, err)
	as(t, client, ctx, owner).PatchJSON(path, map[string]any{"name": "After retire"}).AssertBadRequest()
}

type appsResponse struct {
	Apps []registry.AppWithGames `json:"apps"`
}

func TestAnAdminReviewsPublishesAndManagesAnyApp(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	owner := tests.CreatePlayer(t, ctx, 0)
	admin := tests.CreatePlayer(t, ctx, 0)
	_, err := db.Exec(ctx, `update "user" set role = 'admin' where id = ?`, admin)
	tests.NoErr(t, err)
	app := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{Unverified: true, OwnerUserID: owner, Visibility: "draft"})

	mine := as(t, client, ctx, owner).Get("/api/me/apps").AssertOK().JSON[appsResponse]().Apps
	tests.Equal(t, len(mine), 1)
	tests.Equal(t, mine[0].GameList[0].Slug, app.Game)

	find := func() *registry.AppWithGames {
		apps := as(t, client, ctx, admin).Get("/api/admin/apps").AssertOK().JSON[appsResponse]().Apps
		i := slices.IndexFunc(apps, func(a registry.AppWithGames) bool { return a.ID == app.AppID })
		if i < 0 {
			t.Fatal("the admin list misses the app")
		}

		return &apps[i]
	}
	tests.Equal(t, find().GameList[0].Visibility, "draft")

	as(t, client, ctx, owner).PostJSON("/api/admin/apps/"+app.AppID+"/verify", map[string]any{"publish": true}).AssertForbidden()
	as(t, client, ctx, admin).PostJSON("/api/admin/apps/"+app.AppID+"/verify", map[string]any{"publish": true}).AssertOK()
	reviewed := find()
	tests.Equal(t, reviewed.Verified, true)
	tests.Equal(t, reviewed.GameList[0].Counts, true)

	path := "/api/me/apps/" + app.AppID
	as(t, client, ctx, admin).PatchJSON(path+"/games/"+app.Game, map[string]any{"name": "By an admin"}).AssertOK()
	as(t, client, ctx, admin).PatchJSON(path, map[string]any{"status": "disabled"}).AssertOK()
	as(t, client, ctx, owner).PatchJSON(path, map[string]any{"status": "active"}).AssertForbidden()
	as(t, client, ctx, admin).PatchJSON(path, map[string]any{"status": "active"}).AssertOK()
	as(t, client, ctx, tests.CreatePlayer(t, ctx, 0)).Get(path).AssertNotFound()
}

func TestVerifyingWithoutPublishKeepsDrafts(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	admin := tests.CreatePlayer(t, ctx, 0)
	_, err := db.Exec(ctx, `update "user" set role = 'admin' where id = ?`, admin)
	tests.NoErr(t, err)
	app := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{Unverified: true, Visibility: "draft"})
	as(t, client, ctx, admin).Post("/api/admin/apps/"+app.AppID+"/verify", nil).AssertOK()
	tests.Equal(t, ownedGame(t, ctx, app.AppID, app.Game).Visibility, "draft")
}
