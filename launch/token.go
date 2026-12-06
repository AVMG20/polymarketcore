package launch

import (
	"context"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"time"

	"app/support/random"
)

// Subject is the player a token is for: claims always carry their current name, avatar and title.
type Subject struct {
	ID    string
	Name  string
	Image *string
	Title string
}

// Mint signs a launch token for appID (the aud), issued by hubURL.
func (ks *Keys) Mint(ctx context.Context, player Subject, appID, hubURL string, now time.Time) (string, error) {
	key, err := ks.Active(ctx)
	if err != nil {
		return "", err
	}
	header, _ := json.Marshal(struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
		Typ string `json:"typ"`
	}{"ES256", key.Kid, "JWT"})
	iat := now.Unix()
	claims, _ := json.Marshal(struct {
		Name  string  `json:"name"`
		Image *string `json:"image"`
		Title string  `json:"title"`
		Iss   string  `json:"iss"`
		Aud   string  `json:"aud"`
		Sub   string  `json:"sub"`
		Iat   int64   `json:"iat"`
		Exp   int64   `json:"exp"`
		Jti   string  `json:"jti"`
	}{player.Name, player.Image, player.Title, hubURL, appID, player.ID, iat, iat + int64(TokenTTL/time.Second), random.ID()})

	signing := enc(header) + "." + enc(claims)
	sig, err := sign(key.Private, signing)
	if err != nil {
		return "", err
	}

	return signing + "." + enc(sig), nil
}

func enc(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// sign makes an ES256 signature: r || s, 32 bytes each.
func sign(priv *ecdsa.PrivateKey, signing string) ([]byte, error) {
	digest := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, priv, digest[:])
	if err != nil {
		return nil, err
	}
	out := make([]byte, 64)
	r.FillBytes(out[:32])
	s.FillBytes(out[32:])

	return out, nil
}
