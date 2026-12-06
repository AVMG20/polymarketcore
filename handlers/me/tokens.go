package me

import (
	"go.laravel.com/web"

	"app/access"
	"app/economy"
	"app/registry"
	"app/requests"
)

// Tokens lists the player's developer tokens (never the tokens themselves).
func Tokens(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	tokens, err := registry.ListTokens(r, u.ID)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Tokens []registry.DeveloperToken `json:"tokens"`
		Max    int                       `json:"max"`
	}{tokens, economy.MaxDeveloperTokens})
}

// CreateToken creates a developer token; the secret is in this response only.
func CreateToken(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	name, err := requests.ParseTokenName(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	token, secret, err := registry.CreateToken(r, u.ID, name)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Token  registry.DeveloperToken `json:"token"`
		Secret string                  `json:"secret"`
	}{token, secret})
}

// RevokeToken revokes one of the player's tokens; it stops working at once.
func RevokeToken(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	if err := registry.RevokeToken(r, u.ID, r.PathValue("id")); err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Revoked bool `json:"revoked"`
	}{true})
}
