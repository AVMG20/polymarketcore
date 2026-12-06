// Package accounts signs players up and in, keeping better-auth's tables and
// formats so existing accounts and sessions keep working: credential
// passwords in account.password, sessions in the session table behind the
// better-auth.session_token cookie, Discord logins in account rows with
// provider_id 'discord', and one-time reset tokens in verification.
package accounts

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"strings"

	"golang.org/x/crypto/scrypt"
	"golang.org/x/text/unicode/norm"
)

// better-auth's scrypt parameters. The salt is the hex salt string itself (its
// 32 characters as bytes), and the stored value is "<salt>:<128 hex key>".
const (
	scryptN      = 16384
	scryptR      = 16
	scryptP      = 1
	scryptKeyLen = 64
)

// MinPasswordLength and MaxPasswordLength are better-auth's defaults.
const (
	MinPasswordLength = 8
	MaxPasswordLength = 128
)

func derive(password, salt string) ([]byte, error) {
	return scrypt.Key([]byte(norm.NFKC.String(password)), []byte(salt), scryptN, scryptR, scryptP, scryptKeyLen)
}

// HashPassword hashes a password the way better-auth did.
func HashPassword(password string) (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	salt := hex.EncodeToString(raw)
	key, err := derive(password, salt)
	if err != nil {
		return "", err
	}

	return salt + ":" + hex.EncodeToString(key), nil
}

// VerifyPassword checks a password against a stored "<salt>:<key>" hash.
func VerifyPassword(hash, password string) bool {
	salt, want, ok := strings.Cut(hash, ":")
	if !ok || salt == "" || want == "" {
		return false
	}
	key, err := derive(password, salt)
	if err != nil {
		return false
	}

	return subtle.ConstantTimeCompare([]byte(hex.EncodeToString(key)), []byte(want)) == 1
}
