// Package commands holds the hub's console commands: ./app <name>.
package commands

import (
	"context"
	"errors"
	"os"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/console"
	"go.laravel.com/db"

	"app/accounts"
	"app/registry"
	"app/services"
)

var All = []laravel.Command{RotateSigningKey{}, Seed{}}

// RotateSigningKey makes a new launch-token key sign; the old one stays in the
// JWKS for 10 minutes. Every process picks it up within a minute.
type RotateSigningKey struct{}

func (RotateSigningKey) Name() string        { return "signing-key:rotate" }
func (RotateSigningKey) Description() string { return "Rotate the launch-token signing key (the old key stays published for 10 minutes)" }

func (RotateSigningKey) Run(ctx context.Context, c *console.Console) error {
	s := services.From(ctx)
	if s.Keys.EnvJWK != "" {
		return errors.New("PNX_SIGNING_JWK is set: rotate by changing the environment variable instead")
	}
	kid, retired, err := s.Keys.Rotate(ctx)
	if err != nil {
		return err
	}
	c.Successf("New signing key %s; retired %v (still published for 10 minutes).", kid, retired)

	return nil
}

// Seed is the dev seed (contract "Local dev"), idempotent: an admin
// dev@polynux.local / devdevdev and the verified casino app with the key from
// SEED_CASINO_APP_KEY. It refuses to run in production, where the casino
// comes from BOOTSTRAP_APPS.
type Seed struct{}

func (Seed) Name() string        { return "hub:seed" }
func (Seed) Description() string { return "Seed the dev admin and the casino app (refuses in production)" }

const (
	devEmail    = "dev@polynux.local"
	devPassword = "devdevdev"
	defaultKey  = "pnx_dev_casino_key_change_me"
)

func (Seed) Run(ctx context.Context, c *console.Console) error {
	if config.From(ctx).App.Env == config.Production {
		return errors.New("refusing to seed in production: register apps through the developer API (see /developers.md)")
	}
	key := os.Getenv("SEED_CASINO_APP_KEY")
	if key == "" {
		key = defaultKey
	}
	exists, err := db.SelectOne[bool](ctx, `select exists(select 1 from "user" where email = ?)`, devEmail)
	if err != nil {
		return err
	}
	if !exists {
		if _, err := accounts.SignUp(ctx, "Dev", devEmail, devPassword); err != nil {
			return err
		}
		c.Successf("user %s: created", devEmail)
	}
	devID, err := db.SelectOne[string](ctx, `update "user" set role = 'admin' where email = ? returning id`, devEmail)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `insert into apps (id, name, base_url, return_url_prefixes, api_key_hash, status, owner_user_id, verified, verified_at)
		values ('casino', 'Polynux Casino', 'http://localhost:3200', '{http://localhost:3200/}', ?, 'active', ?, true, now())
		on conflict (id) do update set name = excluded.name, base_url = excluded.base_url, return_url_prefixes = excluded.return_url_prefixes,
			api_key_hash = excluded.api_key_hash, status = 'active', owner_user_id = excluded.owner_user_id, verified = true`,
		registry.HashKey(key), devID)
	if err != nil {
		return err
	}
	c.Successf("app casino: http://localhost:3200, verified, owner %s", devEmail)

	return nil
}
