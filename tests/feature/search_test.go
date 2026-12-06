package feature_test

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"

	"app/readmodel"
	"app/tests"
)

func namedPlayer(t *testing.T, ctx context.Context, name string) string {
	t.Helper()
	id := tests.CreatePlayer(t, ctx, 0)
	_, err := db.Exec(ctx, `update "user" set name = ? where id = ?`, name, id)
	tests.NoErr(t, err)

	return id
}

func TestSearchMatchesNamesWithExactAndPrefixHitsFirst(t *testing.T) {
	ctx := tests.New(t).Context()
	tag := "Zq" + strconv.FormatInt(time.Now().UnixNano(), 36)
	inside := namedPlayer(t, ctx, "Big"+tag+"fan")
	prefix := namedPlayer(t, ctx, tag+"ster")
	exact := namedPlayer(t, ctx, tag)
	found, err := readmodel.SearchPlayers(ctx, strings.ToLower(tag), 8)
	tests.NoErr(t, err)
	ids := []string{}
	for _, p := range found {
		ids = append(ids, p.ID)
	}
	if !slices.Equal(ids, []string{exact, prefix, inside}) {
		t.Fatalf("got %v, want %v", ids, []string{exact, prefix, inside})
	}
	found, err = readmodel.SearchPlayers(ctx, tag, 8)
	tests.NoErr(t, err)
	tests.Equal(t, found[0].ID, exact)
	tests.Equal(t, found[0].Stars, 0)
}

func TestSearchTreatsWildcardsLiterallyAndIgnoresBlanks(t *testing.T) {
	ctx := tests.New(t).Context()
	for _, q := range []string{"  ", "%_%_%_%"} {
		found, err := readmodel.SearchPlayers(ctx, q, 8)
		tests.NoErr(t, err)
		tests.Equal(t, len(found), 0, q)
		if found == nil {
			t.Fatalf("%q: want [], got nil", q)
		}
	}
}
