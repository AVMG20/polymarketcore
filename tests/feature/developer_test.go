package feature_test

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"app/economy"
	"app/registry"
	"app/tests"
)

type createdToken struct {
	token  registry.DeveloperToken
	secret string
}

func TestParallelDeveloperTokenCreatesStopAtTheLimit(t *testing.T) {
	ctx := tests.New(t).Context()
	owner := tests.CreatePlayer(t, ctx, 0)
	out := tests.Burst(15, func(i int) (createdToken, error) {
		token, secret, err := registry.CreateToken(ctx, owner, fmt.Sprintf("t%d", i))

		return createdToken{token, secret}, err
	})
	tests.Equal(t, len(out.OK), economy.MaxDeveloperTokens)
	tests.Equal(t, tests.AllStatus(out.Failed, http.StatusBadRequest), true)
	for _, c := range out.OK {
		tests.Equal(t, strings.HasPrefix(c.secret, "pnxd_"), true, "secret prefix")
	}
	tests.NoErr(t, registry.RevokeToken(ctx, owner, out.OK[0].token.ID))
	tests.WantStatus(t, registry.RevokeToken(ctx, owner, out.OK[0].token.ID), http.StatusNotFound)
	listed, err := registry.ListTokens(ctx, owner)
	tests.NoErr(t, err)
	tests.Equal(t, len(listed), economy.MaxDeveloperTokens-1)
	_, _, err = registry.CreateToken(ctx, owner, "again")
	tests.NoErr(t, err)
}

func TestParallelDeveloperAppCreatesStopAtTheOwnerLimit(t *testing.T) {
	ctx := tests.New(t).Context()
	owner := tests.CreatePlayer(t, ctx, 0)
	prefix := slugID("d", 6)
	out := tests.Burst(8, func(i int) (string, error) {
		id, _, err := registry.Register(ctx, registry.NewApp{
			ID: fmt.Sprintf("%s-%d", prefix, i), Name: "Dev app", BaseURL: "http://localhost:3999", OwnerUserID: owner, LimitOwner: true,
		})

		return id, err
	})
	tests.Equal(t, len(out.OK), economy.MaxDeveloperApps)
	tests.Equal(t, tests.AllStatus(out.Failed, http.StatusBadRequest), true)
	info, err := registry.Info(ctx, out.OK[0])
	tests.NoErr(t, err)
	tests.Equal(t, slices.Equal(info.ReturnURLPrefixes, []string{"http://localhost:3999/"}), true)
}

func TestDeveloperAppRegistrationSaysWhichURLFieldToFix(t *testing.T) {
	ctx := tests.New(t).Context()
	owner := tests.CreatePlayer(t, ctx, 0)
	_, _, err := registry.Register(ctx, registry.NewApp{
		ID: slugID("d", 6), Name: "Bad", BaseURL: "https://game.example.com",
		ReturnURLPrefixes: []string{"https://elsewhere.example.com/"}, OwnerUserID: owner, LimitOwner: true,
	})
	tests.WantStatus(t, err, http.StatusBadRequest, "returnUrlPrefixes[0] must share the app's baseUrl origin (https://game.example.com)")
}
