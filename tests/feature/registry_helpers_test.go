package feature_test

import (
	"context"
	"strings"
	"testing"

	"go.laravel.com/db"

	"app/models"
	"app/support/random"
	"app/tests"
)

// slugID is a throwaway id like "<prefix>-xxxxxxxx" that matches [a-z0-9-].
func slugID(prefix string, n int) string {
	return prefix + "-" + strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}

		return 'x'
	}, strings.ToLower(random.Alphanumeric(n)))
}

func loadUser(t testing.TB, ctx context.Context, id string) models.User {
	t.Helper()
	u, err := db.SelectOne[models.User](ctx, `select `+models.UserColumns+` from "user" u where u.id = ?`, id)
	tests.NoErr(t, err)

	return u
}

func appRow(t testing.TB, ctx context.Context, id string) models.App {
	t.Helper()
	a, err := db.SelectOne[models.App](ctx, `select `+models.AppColumns+` from apps a where a.id = ?`, id)
	tests.NoErr(t, err)

	return a
}

func repoOf(t testing.TB, ctx context.Context, id string) *string {
	t.Helper()

	return appRow(t, ctx, id).RepoURL
}

func ptr[T any](v T) *T { return &v }

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}

	return *s
}
