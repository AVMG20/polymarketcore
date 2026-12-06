// Package random is the only source of randomness for ids, keys and anything
// that decides value. It sits on crypto/rand; math/rand is never used.
package random

import (
	"crypto/rand"
	"encoding/base64"
	"math/big"
	"uuid"
)

// ID is a random v4 UUID, as crypto.randomUUID() made them.
func ID() string {
	return uuid.NewV4().String()
}

// Token is n random bytes as base64url without padding.
func Token(n int) string {
	buf := make([]byte, n)
	_, _ = rand.Read(buf)

	return base64.RawURLEncoding.EncodeToString(buf)
}

// Int is uniform in [min, max], both ends included.
func Int(min, max int) int {
	n, err := rand.Int(rand.Reader, big.NewInt(int64(max-min+1)))
	if err != nil {
		panic(err)
	}

	return min + int(n.Int64())
}

const alphanumeric = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// Alphanumeric is n random letters and digits, the shape of better-auth's ids
// and session tokens (user ids, account ids, session tokens).
func Alphanumeric(n int) string {
	out := make([]byte, n)
	for i := range out {
		out[i] = alphanumeric[Int(0, len(alphanumeric)-1)]
	}

	return string(out)
}
