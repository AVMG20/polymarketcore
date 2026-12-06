package accounts

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/db"

	"app/appurls"
	"app/economy"
	"app/ledger"
	"app/models"
	"app/support/apierr"
	"app/support/check"
	"app/support/random"
)

// NameMaxLength is the longest display name.
const NameMaxLength = 30

// Control characters and bidi overrides would let a name pose as someone else's.
var nameForbidden = regexp.MustCompile(`[\p{Cc}\x{202a}-\x{202e}\x{2066}-\x{2069}]`)

// FitName cleans a sign-up name: no control characters, trimmed to NameMaxLength characters.
func FitName(name string) string {
	clean := strings.TrimSpace(nameForbidden.ReplaceAllString(name, ""))
	runes := []rune(clean)
	if len(runes) > NameMaxLength {
		runes = runes[:NameMaxLength]
	}

	return strings.TrimSpace(string(runes))
}

// CheckName refuses an empty, too long or spoofing name.
func CheckName(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return apierr.BadRequest("Name is required")
	case nameForbidden.MatchString(name):
		return apierr.BadRequest("Name must not contain control characters")
	case len([]rune(strings.TrimSpace(name))) > NameMaxLength:
		return apierr.BadRequest(fmt.Sprintf("Name must be %d characters or fewer", NameMaxLength))
	}

	return nil
}

// CheckImage allows an https image URL (http only on localhost), or empty to clear it.
func CheckImage(image *string) error {
	if image == nil || *image == "" {
		return nil
	}
	if _, problem := appurls.ImageURL(*image, "image"); problem != "" {
		return apierr.BadRequest(problem)
	}

	return nil
}

// CheckPassword enforces better-auth's length rules.
func CheckPassword(password string) error {
	switch {
	case len([]rune(password)) < MinPasswordLength:
		return apierr.BadRequest("Password too short")
	case len([]rune(password)) > MaxPasswordLength:
		return apierr.BadRequest("Password too long")
	}

	return nil
}

var errInvalidLogin = apierr.Unauthorized("Invalid email or password")

// NewUser is a player to create.
type NewUser struct {
	Name          string
	Email         string
	EmailVerified bool
	Image         *string
}

// CreateUser creates a player: name fitted, claimed through yesterday (so day
// one is claimable). The welcome grant runs afterwards (GrantWelcome).
func CreateUser(ctx context.Context, in NewUser) (models.User, error) {
	name := FitName(in.Name)
	if err := CheckName(name); err != nil {
		return models.User{}, err
	}
	if err := CheckImage(in.Image); err != nil {
		return models.User{}, err
	}
	yesterday := economy.AddDays(economy.Day(time.Now()), -1)

	return db.SelectOne[models.User](ctx, `insert into "user" as u (id, name, email, email_verified, image, gems, role, claimed_through)
		values (?, ?, ?, ?, ?, 0, 'player', ?::date) returning `+models.UserColumns,
		random.Alphanumeric(32), name, strings.ToLower(in.Email), in.EmailVerified, in.Image, yesterday)
}

// SignUp creates a credential account (better-auth's /sign-up/email), with
// an optional avatar URL.
func SignUp(ctx context.Context, name, email, password string, image *string) (models.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if _, err := check.Root(email).String("", check.Email()); err != nil {
		return models.User{}, apierr.BadRequest("Invalid email")
	}
	if err := CheckPassword(password); err != nil {
		return models.User{}, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return models.User{}, err
	}
	user, err := db.TransactionValue(ctx, func(ctx context.Context) (models.User, error) {
		exists, err := db.SelectOne[bool](ctx, `select exists(select 1 from "user" where email = ?)`, email)
		if err != nil {
			return models.User{}, err
		}
		if exists {
			return models.User{}, apierr.New(http.StatusUnprocessableEntity, "User already exists. Use another email.")
		}
		user, err := CreateUser(ctx, NewUser{Name: name, Email: email, Image: image})
		if db.IsUniqueViolation(err) {
			return models.User{}, apierr.New(http.StatusUnprocessableEntity, "User already exists. Use another email.")
		}
		if err != nil {
			return models.User{}, err
		}
		_, err = db.Exec(ctx, `insert into account (id, account_id, provider_id, user_id, password) values (?, ?, 'credential', ?, ?)`,
			random.Alphanumeric(32), user.ID, user.ID, hash)

		return user, err
	})
	if err != nil {
		return models.User{}, err
	}
	welcome(ctx, user.ID)

	return user, nil
}

// welcome pays the welcome grant after the sign-up committed; a failure is
// retried by the next page load (GrantWelcome is claim-then-reward).
func welcome(ctx context.Context, userID string) {
	_, _ = ledger.GrantWelcome(ctx, userID)
}

// SignIn checks an email and password (better-auth's /sign-in/email).
func SignIn(ctx context.Context, email, password string) (models.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	type row struct {
		models.User
		Password *string `db:"password"`
	}
	found, err := db.SelectOne[row](ctx, `select `+models.UserColumns+`, a.password from "user" u
		left join account a on a.user_id = u.id and a.provider_id = 'credential' where u.email = ?`, email)
	if db.IsNotFound(err) {
		// Hash anyway, so the answer takes as long as for a real account.
		_, _ = HashPassword(password)

		return models.User{}, errInvalidLogin
	}
	if err != nil {
		return models.User{}, err
	}
	if found.Password == nil || !VerifyPassword(*found.Password, password) {
		return models.User{}, errInvalidLogin
	}

	return found.User, nil
}

// ChangePassword checks the current password and stores the new one.
func ChangePassword(ctx context.Context, userID, current, next string) error {
	if err := CheckPassword(next); err != nil {
		return err
	}
	stored, err := db.SelectOne[*string](ctx, `select password from account where user_id = ? and provider_id = 'credential'`, userID)
	if db.IsNotFound(err) || (err == nil && stored == nil) {
		return apierr.BadRequest("Credential account not found")
	}
	if err != nil {
		return err
	}
	if !VerifyPassword(*stored, current) {
		return apierr.BadRequest("Invalid password")
	}
	hash, err := HashPassword(next)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, `update account set password = ?, updated_at = now() where user_id = ? and provider_id = 'credential'`, hash, userID)

	return err
}

// ResetTTL is how long a reset link works.
const ResetTTL = time.Hour

// ResetLink makes a one-time password reset link for a player (there is no
// email provider: admins hand it over). It opens /reset-password.
func ResetLink(ctx context.Context, email, hubURL string) (string, error) {
	userID, err := db.SelectOne[string](ctx, `select id from "user" where email = ?`, strings.ToLower(email))
	if db.IsNotFound(err) {
		return "", apierr.NotFound("No player with email " + email)
	}
	if err != nil {
		return "", err
	}
	token := random.Alphanumeric(24)
	if _, err := db.Exec(ctx, `insert into verification (id, identifier, value, expires_at) values (?, ?, ?, ?)`,
		random.Alphanumeric(32), "reset-password:"+token, userID, time.Now().Add(ResetTTL)); err != nil {
		return "", err
	}

	return hubURL + "/reset-password?token=" + token, nil
}

var errInvalidToken = apierr.BadRequest("Invalid token")

// ResetPassword uses a reset token once: it sets the password (creating the
// credential account for a Discord-only player) and signs the player out
// everywhere. The token is consumed by the delete, so it can't be used twice.
func ResetPassword(ctx context.Context, token, password string) error {
	if token == "" {
		return errInvalidToken
	}
	if err := CheckPassword(password); err != nil {
		return err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}

	return db.Transaction(ctx, func(ctx context.Context) error {
		userID, err := db.SelectOne[string](ctx, `delete from verification where identifier = ? and expires_at > now() returning value`, "reset-password:"+token)
		if db.IsNotFound(err) {
			return errInvalidToken
		}
		if err != nil {
			return err
		}
		res, err := db.Exec(ctx, `update account set password = ?, updated_at = now() where user_id = ? and provider_id = 'credential'`, hash, userID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			if _, err := db.Exec(ctx, `insert into account (id, account_id, provider_id, user_id, password) values (?, ?, 'credential', ?, ?)`,
				random.Alphanumeric(32), userID, userID, hash); err != nil {
				return err
			}
		}

		return RevokeSessions(ctx, userID, "")
	})
}

// UpdateProfile sets the player's name and avatar URL.
func UpdateProfile(ctx context.Context, userID string, name *string, image *string, setImage bool) error {
	sets, args := []string{"updated_at = now()"}, []any{}
	if name != nil {
		if err := CheckName(*name); err != nil {
			return err
		}
		sets, args = append(sets, "name = ?"), append(args, strings.TrimSpace(*name))
	}
	if setImage {
		if err := CheckImage(image); err != nil {
			return err
		}
		if image != nil && *image == "" {
			image = nil
		}
		sets, args = append(sets, "image = ?"), append(args, image)
	}
	_, err := db.Exec(ctx, `update "user" set `+strings.Join(sets, ", ")+` where id = ?`, append(args, userID)...)

	return err
}

// Providers lists the login methods linked to a player: credential, discord.
func Providers(ctx context.Context, userID string) ([]string, error) {
	return db.Select[string](ctx, `select provider_id from account where user_id = ? order by created_at`, userID)
}
