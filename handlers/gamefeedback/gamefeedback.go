// Package gamefeedback is the session API of the feedback threads on a game
// (/api/games/:slug/feedback).
package gamefeedback

import (
	"net/http"

	"go.laravel.com/web"

	"app/access"
	"app/feedback"
	"app/readmodel"
	"app/requests"
	"app/services"
	"app/support/apierr"
	"app/support/ratelimit"
)

// Index lists a game's open (default) or closed threads (?status, ?before=<id>).
func Index(r *web.Request) *web.Response {
	if _, err := access.User(r); err != nil {
		return web.Fail(err)
	}
	page, err := requests.ParseFeedbackPage(access.Query(r))
	if err != nil {
		return web.Fail(err)
	}
	list, err := feedback.Threads(r, access.Viewer(r), r.PathValue("slug"), page.Open, page.Before)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(list)
}

// Store opens a thread and answers with it.
func Store(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	slug := r.PathValue("slug")
	thread, err := requests.ParseNewFeedback(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	if _, err := readmodel.VisibleGame(r, access.Viewer(r), slug); err != nil {
		return web.Fail(err)
	}
	if err := services.From(r).Limiter.Enforce("feedback:"+u.ID, ratelimit.Feedback); err != nil {
		return web.Fail(err)
	}
	id, err := feedback.Open(r, u.ID, slug, thread)
	if err != nil {
		return web.Fail(err)
	}

	return show(r, slug, id, http.StatusCreated)
}

// Show is one thread with its replies.
func Show(r *web.Request) *web.Response {
	if _, err := access.User(r); err != nil {
		return web.Fail(err)
	}

	return show(r, r.PathValue("slug"), r.PathValue("id"), http.StatusOK)
}

// Update closes ({ open: false }) or reopens ({ open: true }) a thread.
func Update(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	slug, id := r.PathValue("slug"), r.PathValue("id")
	open, err := requests.ParseFeedbackOpen(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	thread, err := feedback.Find(r, access.Viewer(r), slug, id)
	if err != nil {
		return web.Fail(err)
	}
	if !thread.CanClose {
		return web.Fail(apierr.Forbidden("Only the author, the game's maker and admins can close or reopen feedback"))
	}
	if err := feedback.SetOpen(r, u.ID, id, open); err != nil {
		return web.Fail(err)
	}

	return show(r, slug, id, http.StatusOK)
}

// Destroy deletes a thread and its replies.
func Destroy(r *web.Request) *web.Response {
	if _, err := access.User(r); err != nil {
		return web.Fail(err)
	}
	id := r.PathValue("id")
	thread, err := feedback.Find(r, access.Viewer(r), r.PathValue("slug"), id)
	if err != nil {
		return web.Fail(err)
	}
	if !thread.Post.CanDelete {
		return web.Fail(apierr.Forbidden("Only the author and admins can delete feedback"))
	}
	if err := feedback.Delete(r, id); err != nil {
		return web.Fail(err)
	}

	return web.JSON(map[string]bool{"deleted": true})
}

func show(r *web.Request, slug, id string, status int) *web.Response {
	thread, err := feedback.Find(r, access.Viewer(r), slug, id)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(thread).WithStatus(status)
}
