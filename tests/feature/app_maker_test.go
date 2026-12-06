package feature_test

import (
	"context"
	"regexp"
	"testing"

	"go.laravel.com/db"

	"app/handlers/devapi"
	"app/readmodel"
	"app/registry"
	"app/requests"
	"app/tests"
)

const repo = "https://github.com/me/my-game"

// updateApp is PATCH /api/v1/developer/apps/:id: parse the body, apply the changes.
func updateApp(t *testing.T, ctx context.Context, app *registry.AppInfo, owner string, body map[string]any) {
	t.Helper()
	parsed, err := requests.ParseUpdateApp(body)
	tests.NoErr(t, err)
	owned, err := registry.OwnedApp(ctx, owner, app.ID)
	tests.NoErr(t, err)
	_, err = registry.Update(ctx, owned, devapi.Changes(parsed))
	tests.NoErr(t, err)
}

func TestAppRepoURLIsSetNormalisedAndClearedThroughTheDeveloperAPI(t *testing.T) {
	ctx := tests.New(t).Context()
	owner := tests.CreatePlayer(t, ctx, 0)
	id := slugID("m", 8)
	create, err := requests.ParseRegisterApp(map[string]any{"id": id, "name": "Dev app", "baseUrl": "http://localhost:3999", "repoUrl": repo})
	tests.NoErr(t, err)
	_, _, err = registry.Register(ctx, registry.NewApp{ID: create.ID, Name: create.Name, BaseURL: create.BaseURL, ReturnURLPrefixes: create.ReturnURLPrefixes,
		RepoURL: *create.RepoURL, OwnerUserID: owner, LimitOwner: true})
	tests.NoErr(t, err)
	info, err := registry.Info(ctx, id)
	tests.NoErr(t, err)
	tests.Equal(t, deref(info.RepoURL), repo)

	updateApp(t, ctx, &info, owner, map[string]any{"repoUrl": "https://GitLab.com/me/other"})
	info, err = registry.Info(ctx, id)
	tests.NoErr(t, err)
	tests.Equal(t, deref(info.RepoURL), "https://gitlab.com/me/other")
	// Other changes leave it alone.
	updateApp(t, ctx, &info, owner, map[string]any{"name": "Renamed"})
	tests.Equal(t, deref(repoOf(t, ctx, id)), "https://gitlab.com/me/other")
	updateApp(t, ctx, &info, owner, map[string]any{"repoUrl": nil})
	tests.Equal(t, repoOf(t, ctx, id) == nil, true)
	updateApp(t, ctx, &info, owner, map[string]any{"repoUrl": repo})
	updateApp(t, ctx, &info, owner, map[string]any{"repoUrl": ""})
	tests.Equal(t, repoOf(t, ctx, id) == nil, true)
}

func TestAppRepoURLRefusesAnythingButHTTPSAndNamesTheField(t *testing.T) {
	for _, value := range []any{"http://github.com/me/x", "javascript:alert(1)", "ftp://x.com/r", 42} {
		_, err := requests.ParseUpdateApp(map[string]any{"repoUrl": value})
		// The statusMessage is "<path>: <zod issue message>"; the issue message names the field.
		if err == nil || !regexp.MustCompile(`^repoUrl: repoUrl `).MatchString(err.Error()) {
			t.Fatalf("%v: want a repoUrl error, got %v", value, err)
		}
	}
}

func TestAppRepoURLIsSetByTheManifest(t *testing.T) {
	ctx := tests.New(t).Context()
	app := tests.CreateAppWithGame(t, ctx, 3)
	manifest := func(extra map[string]any) registry.Manifest {
		body := map[string]any{"games": []any{map[string]any{"slug": app.Game, "name": "G"}}}
		for k, v := range extra {
			body[k] = v
		}

		return parseManifest(t, body)
	}
	apply := func(m registry.Manifest) {
		_, err := registry.ApplyManifest(ctx, app.AppID, m)
		tests.NoErr(t, err)
	}
	apply(manifest(map[string]any{"repoUrl": repo}))
	tests.Equal(t, deref(repoOf(t, ctx, app.AppID)), repo)
	apply(manifest(nil))
	tests.Equal(t, deref(repoOf(t, ctx, app.AppID)), repo)
	apply(manifest(map[string]any{"repoUrl": nil}))
	tests.Equal(t, repoOf(t, ctx, app.AppID) == nil, true)

	_, err := requests.ParseManifest(map[string]any{"repoUrl": "http://x.com/r", "games": []any{}})
	tests.Equal(t, tests.Message(err), "repoUrl: repoUrl must be an https URL like https://github.com/me/my-game")
}

func TestGamesListTheirMakerAndRepo(t *testing.T) {
	ctx := tests.New(t).Context()
	owner := tests.CreatePlayer(t, ctx, 0)
	_, err := db.Exec(ctx, `update "user" set name = 'Maker', prestige = 2 where id = ?`, owner)
	tests.NoErr(t, err)
	app := tests.CreateAppWithGame(t, ctx, 3, tests.AppOptions{OwnerUserID: owner})
	_, err = db.Exec(ctx, `update apps set repo_url = ? where id = ?`, repo, app.AppID)
	tests.NoErr(t, err)

	list, err := readmodel.Games(ctx, nil, readmodel.GameFilter{Slug: app.Game})
	tests.NoErr(t, err)
	tests.Equal(t, len(list), 1)
	summary := list[0].App
	tests.Equal(t, summary.ID, app.AppID)
	tests.Equal(t, deref(summary.RepoURL), repo)
	if summary.Owner == nil {
		t.Fatal("no owner")
	}
	tests.Equal(t, *summary.Owner, readmodel.PlayerRef{ID: owner, Name: "Maker", Image: nil, Emblem: nil, Prestige: 2})

	detail, err := readmodel.Game(ctx, app.Game, nil)
	tests.NoErr(t, err)
	tests.Equal(t, detail.Game.App.Owner != nil && detail.Game.App.Owner.ID == owner, true)
	tests.Equal(t, deref(detail.Game.App.RepoURL), repo)

	profile, err := readmodel.PlayerProfile(ctx, owner, nil)
	tests.NoErr(t, err)
	tests.Equal(t, len(profile.Games), 1)
	tests.Equal(t, profile.Games[0].Slug, app.Game)
	tests.Equal(t, profile.Games[0].App.Owner != nil && profile.Games[0].App.Owner.ID == owner, true)

	// Players who own no apps list no games.
	none, err := readmodel.PlayerProfile(ctx, tests.CreatePlayer(t, ctx, 0), nil)
	tests.NoErr(t, err)
	tests.Equal(t, none.Games != nil && len(none.Games) == 0, true, "games is []")
}

func profileSlugs(t *testing.T, ctx context.Context, id string, viewer *readmodel.Viewer) []string {
	t.Helper()
	profile, err := readmodel.PlayerProfile(ctx, id, viewer)
	tests.NoErr(t, err)
	slugs := []string{}
	for _, g := range profile.Games {
		slugs = append(slugs, g.Slug)
	}

	return slugs
}

func TestGamesFallBackToNoOwnerAndShowDraftsOnlyToOwnerAndAdmins(t *testing.T) {
	ctx := tests.New(t).Context()
	orphan := tests.CreateAppWithGame(t, ctx, 3)
	list, err := readmodel.Games(ctx, nil, readmodel.GameFilter{Slug: orphan.Game})
	tests.NoErr(t, err)
	tests.Equal(t, len(list), 1)
	tests.Equal(t, list[0].App.Owner == nil, true)
	tests.Equal(t, list[0].App.RepoURL == nil, true)

	owner := tests.CreatePlayer(t, ctx, 0)
	draft := tests.CreateAppWithGame(t, ctx, 1, tests.AppOptions{OwnerUserID: owner, Visibility: "draft"})
	tests.Equal(t, len(profileSlugs(t, ctx, owner, nil)), 0)
	tests.Equal(t, len(profileSlugs(t, ctx, owner, &readmodel.Viewer{ID: tests.CreatePlayer(t, ctx, 0)})), 0)
	own := profileSlugs(t, ctx, owner, &readmodel.Viewer{ID: owner})
	tests.Equal(t, len(own) == 1 && own[0] == draft.Game, true, "owner sees the draft")
	admin := profileSlugs(t, ctx, owner, &readmodel.Viewer{ID: "someone", Admin: true})
	tests.Equal(t, len(admin) == 1 && admin[0] == draft.Game, true, "admin sees the draft")
}
