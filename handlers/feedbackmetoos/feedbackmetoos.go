// Package feedbackmetoos is the session API of "me too" on a reported bug
// (/api/games/:slug/feedback/:id/me-too). Both answer with the thread.
package feedbackmetoos

import (
	"go.laravel.com/web"

	"app/access"
	"app/feedback"
)

// Update says the player has the bug too; it is safe to repeat.
func Update(r *web.Request) *web.Response { return set(r, true) }

// Destroy takes it back.
func Destroy(r *web.Request) *web.Response { return set(r, false) }

func set(r *web.Request, meToo bool) *web.Response {
	if _, err := access.User(r); err != nil {
		return web.Fail(err)
	}
	detail, err := feedback.MeToo(r, access.Viewer(r), r.PathValue("slug"), r.PathValue("id"), meToo)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(detail)
}
