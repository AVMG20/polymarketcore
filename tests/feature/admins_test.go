package feature_test

import (
	"context"
	"net/http"
	"testing"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"

	"app/readmodel"
	"app/services"
	"app/tests"
)

func roleOf(t *testing.T, ctx context.Context, id string) string {
	t.Helper()
	role, err := db.SelectOne[string](ctx, `select role from "user" where id = ?`, id)
	tests.NoErr(t, err)

	return role
}

func listedForAdmin(t *testing.T, ctx context.Context, id string) readmodel.AdminPlayer {
	t.Helper()
	list, err := readmodel.PlayersForAdmin(ctx, id, 5, 0, services.From(ctx).IsAdminEmail)
	tests.NoErr(t, err)
	for _, p := range list.Players {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("player %s not listed", id)

	return readmodel.AdminPlayer{}
}

// adminClient is a client signed in as a fresh admin.
func adminClient(t *testing.T, client *laraveltest.Client) (*laraveltest.Client, string) {
	t.Helper()
	ctx := client.Context()
	actor := tests.CreatePlayer(t, ctx, 0)
	_, err := db.Exec(ctx, `update "user" set role = 'admin' where id = ?`, actor)
	tests.NoErr(t, err)

	return tests.ActingAs(t, client, actor), actor
}

func TestAnAdminMakesAndUnmakesAnotherAdmin(t *testing.T) {
	client := tests.New(t)
	ctx := client.Context()
	admin, _ := adminClient(t, client)
	target := tests.CreatePlayer(t, ctx, 0)

	admin.PutJSON("/api/admin/players/"+target+"/admin", map[string]any{"admin": true}).AssertOK().AssertJSON(map[string]any{"admin": true})
	tests.Equal(t, roleOf(t, ctx, target), "admin")
	p := listedForAdmin(t, ctx, target)
	tests.Equal(t, p.Admin, true)
	tests.Equal(t, p.AdminFixed, false)

	admin.PutJSON("/api/admin/players/"+target+"/admin", map[string]any{"admin": false}).AssertOK()
	tests.Equal(t, roleOf(t, ctx, target), "player")
}

func TestAdminRolesRefuseYourselfUnknownPlayersAndAdminEmails(t *testing.T) {
	probe := tests.New(t)
	fixed := tests.CreatePlayer(t, probe.Context(), 0)
	client := tests.New(t, laraveltest.Env(map[string]string{"ADMIN_EMAILS": fixed + "@test.local"}))
	ctx := client.Context()
	admin, actor := adminClient(t, client)

	admin.PutJSON("/api/admin/players/"+actor+"/admin", map[string]any{"admin": false}).AssertStatus(http.StatusBadRequest)
	admin.PutJSON("/api/admin/players/nobody/admin", map[string]any{"admin": true}).AssertStatus(http.StatusNotFound)
	p := listedForAdmin(t, ctx, fixed)
	tests.Equal(t, p.Admin, true)
	tests.Equal(t, p.AdminFixed, true)
	admin.PutJSON("/api/admin/players/"+fixed+"/admin", map[string]any{"admin": false}).AssertStatus(http.StatusBadRequest)
}

func TestThePlayerListMasksEmails(t *testing.T) {
	ctx := tests.New(t).Context()
	tests.Equal(t, readmodel.MaskEmail("rijstenpap1234@hotmail.com"), "rij****@hotmail.com")
	tests.Equal(t, readmodel.MaskEmail("ab@x.nl"), "ab****@x.nl")
	id := tests.CreatePlayer(t, ctx, 0)
	tests.Equal(t, listedForAdmin(t, ctx, id).Email, id[:3]+"****@test.local")
}
