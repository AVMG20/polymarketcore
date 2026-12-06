// Package launch signs launch tokens (contract §1): ES256 JWTs for exactly
// one app, valid 300 s. The key pair comes from PNX_SIGNING_JWK (a private
// JWK as JSON) or is generated on first use and stored in signing_keys. A
// rotation retires the old key, which stays in the JWKS for 10 minutes.
package launch

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"sync"
	"time"

	"go.laravel.com/db"

	"app/support/jsjson"
)

// TokenTTL is how long a launch token lives.
const TokenTTL = 300 * time.Second

// RetiredKeyGrace is how long a retired key stays in the JWKS: longer than any token it signed lives.
const RetiredKeyGrace = 10 * time.Minute

const keyCacheFor = time.Minute

// JWK is an EC P-256 key as JSON Web Key.
type JWK struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
	D   string `json:"d,omitempty"`
	Kid string `json:"kid,omitempty"`
}

// Key is the key that signs launch tokens.
type Key struct {
	Kid     string
	Private *ecdsa.PrivateKey
	// Public is the public JWK as published, with kid, alg and use.
	Public json.RawMessage
}

// Keys loads and caches the signing key. One per process; services holds it.
type Keys struct {
	// EnvJWK is PNX_SIGNING_JWK, a private JWK as JSON; empty to use the database.
	EnvJWK string

	mu     sync.Mutex
	active *Key
	at     time.Time
}

func b64(i *big.Int, size int) string {
	return base64.RawURLEncoding.EncodeToString(i.FillBytes(make([]byte, size)))
}

// Thumbprint is the RFC 7638 SHA-256 thumbprint of an EC public key, as jose's calculateJwkThumbprint.
func Thumbprint(k JWK) string {
	sum := sha256.Sum256([]byte(`{"crv":"` + k.Crv + `","kty":"` + k.Kty + `","x":"` + k.X + `","y":"` + k.Y + `"}`))

	return base64.RawURLEncoding.EncodeToString(sum[:])
}

func privateKey(k JWK) (*ecdsa.PrivateKey, error) {
	if k.Kty != "EC" || k.Crv != "P-256" {
		return nil, errors.New("launch: the signing key must be an EC P-256 JWK")
	}
	d, err := base64.RawURLEncoding.DecodeString(k.D)
	if err != nil || len(d) == 0 {
		return nil, errors.New("launch: the signing JWK has no private part (d)")
	}
	priv, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), d)
	if err != nil {
		return nil, fmt.Errorf("launch: invalid signing JWK: %w", err)
	}

	return priv, nil
}

func publicJWK(k JWK, kid string) json.RawMessage {
	raw, _ := json.Marshal(struct {
		Kty string `json:"kty"`
		Crv string `json:"crv"`
		X   string `json:"x"`
		Y   string `json:"y"`
		Kid string `json:"kid"`
		Alg string `json:"alg"`
		Use string `json:"use"`
	}{k.Kty, k.Crv, k.X, k.Y, kid, "ES256", "sig"})

	return raw
}

// Active is the key that signs now, cached for a minute so every process
// picks up a rotation well within the grace period.
func (ks *Keys) Active(ctx context.Context) (*Key, error) {
	ks.mu.Lock()
	defer ks.mu.Unlock()
	if ks.active != nil && time.Since(ks.at) < keyCacheFor {
		return ks.active, nil
	}
	key, err := ks.load(ctx)
	if err != nil {
		return nil, err
	}
	ks.active, ks.at = key, time.Now()

	return key, nil
}

// Forget drops the cached key (after a rotation in this process).
func (ks *Keys) Forget() {
	ks.mu.Lock()
	ks.active = nil
	ks.mu.Unlock()
}

func (ks *Keys) load(ctx context.Context) (*Key, error) {
	if ks.EnvJWK != "" {
		var k JWK
		if err := json.Unmarshal([]byte(ks.EnvJWK), &k); err != nil {
			return nil, fmt.Errorf("launch: PNX_SIGNING_JWK is not a JWK: %w", err)
		}
		priv, err := privateKey(k)
		if err != nil {
			return nil, err
		}
		kid := k.Kid
		if kid == "" {
			kid = Thumbprint(k)
		}

		return &Key{Kid: kid, Private: priv, Public: publicJWK(k, kid)}, nil
	}

	type row struct {
		Kid        string
		PrivateJWK jsjson.Raw `db:"private_jwk"`
		PublicJWK  jsjson.Raw `db:"public_jwk"`
	}
	// An advisory lock makes first use race-free across requests and processes:
	// whoever holds it reads, and creates a key only when no active one exists.
	found, err := db.TransactionValue(ctx, func(ctx context.Context) (row, error) {
		if _, err := db.Exec(ctx, `select pg_advisory_xact_lock(hashtext('pnx_signing_keys'))`); err != nil {
			return row{}, err
		}
		existing, err := db.SelectOne[row](ctx, `select kid, private_jwk::text as private_jwk, public_jwk::text as public_jwk from signing_keys
			where retired_at is null order by created_at desc limit 1`)
		if err == nil || !db.IsNotFound(err) {
			return existing, err
		}
		kid, private, public, err := generate()
		if err != nil {
			return row{}, err
		}
		if _, err := db.Exec(ctx, `insert into signing_keys (kid, private_jwk, public_jwk) values (?, ?::jsonb, ?::jsonb)`, kid, string(private), string(public)); err != nil {
			return row{}, err
		}

		return row{Kid: kid, PrivateJWK: jsjson.Raw(private), PublicJWK: jsjson.Raw(public)}, nil
	})
	if err != nil {
		return nil, err
	}
	var k JWK
	if err := json.Unmarshal(found.PrivateJWK, &k); err != nil {
		return nil, err
	}
	priv, err := privateKey(k)
	if err != nil {
		return nil, err
	}
	public, err := found.PublicJWK.MarshalJSON()
	if err != nil {
		return nil, err
	}

	return &Key{Kid: found.Kid, Private: priv, Public: public}, nil
}

// generate makes a new P-256 key pair as stored in signing_keys.
func generate() (kid string, private, public json.RawMessage, err error) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", nil, nil, err
	}
	pub, err := priv.PublicKey.Bytes()
	if err != nil {
		return "", nil, nil, err
	}
	// Uncompressed point: 0x04 || X || Y.
	x, y := new(big.Int).SetBytes(pub[1:33]), new(big.Int).SetBytes(pub[33:])
	d, err := priv.Bytes()
	if err != nil {
		return "", nil, nil, err
	}
	k := JWK{Kty: "EC", Crv: "P-256", X: b64(x, 32), Y: b64(y, 32), D: base64.RawURLEncoding.EncodeToString(d)}
	kid = Thumbprint(k)
	private, _ = json.Marshal(struct {
		Kty string `json:"kty"`
		X   string `json:"x"`
		Y   string `json:"y"`
		Crv string `json:"crv"`
		D   string `json:"d"`
	}{k.Kty, k.X, k.Y, k.Crv, k.D})

	return kid, private, publicJWK(k, kid), nil
}

// Rotate makes a new key sign from now on; the old one stays in the JWKS for
// RetiredKeyGrace so tokens it signed still verify.
func (ks *Keys) Rotate(ctx context.Context) (string, []string, error) {
	type out struct {
		kid     string
		retired []string
	}
	res, err := db.TransactionValue(ctx, func(ctx context.Context) (out, error) {
		if _, err := db.Exec(ctx, `select pg_advisory_xact_lock(hashtext('pnx_signing_keys'))`); err != nil {
			return out{}, err
		}
		retired, err := db.Select[string](ctx, `update signing_keys set retired_at = now() where retired_at is null returning kid`)
		if err != nil {
			return out{}, err
		}
		kid, private, public, err := generate()
		if err != nil {
			return out{}, err
		}
		if _, err := db.Exec(ctx, `insert into signing_keys (kid, private_jwk, public_jwk) values (?, ?::jsonb, ?::jsonb)`, kid, string(private), string(public)); err != nil {
			return out{}, err
		}

		return out{kid, retired}, nil
	})
	ks.Forget()

	return res.kid, res.retired, err
}

// JWKS is the document at /.well-known/jwks.json: the active key plus keys
// retired in the last RetiredKeyGrace.
func (ks *Keys) JWKS(ctx context.Context) ([]byte, error) {
	key, err := ks.Active(ctx)
	if err != nil {
		return nil, err
	}
	keys := []json.RawMessage{key.Public}
	if ks.EnvJWK == "" {
		rows, err := db.Select[jsjson.Raw](ctx, `select public_jwk::text from signing_keys
			where retired_at is null or retired_at > now() - make_interval(mins => ?) order by created_at desc`, int(RetiredKeyGrace/time.Minute))
		if err != nil {
			return nil, err
		}
		keys = keys[:0]
		for _, r := range rows {
			compact, err := r.MarshalJSON()
			if err != nil {
				return nil, err
			}
			keys = append(keys, compact)
		}
	}
	doc := []byte(`{"keys":[`)
	for i, k := range keys {
		if i > 0 {
			doc = append(doc, ',')
		}
		doc = append(doc, k...)
	}

	return append(doc, "]}"...), nil
}
