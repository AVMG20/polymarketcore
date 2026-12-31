// Package gamefeedback is the session API of the feedback threads on a game
// (/api/games/:slug/feedback).
package gamefeedback

import (
	"net/http"

	"go.laravel.com/web"

	"app/access"
	"app/feedback"
	"app/requests"
	"app/support/apierr"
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
	if _, err := access.User(r); err != nil {
		return web.Fail(err)
	}
	thread, err := requests.ParseNewFeedback(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	detail, err := feedback.Give(r, access.Viewer(r), r.PathValue("slug"), thread)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(detail).WithStatus(http.StatusCreated)
}

// Show is one thread with its replies.
func Show(r *web.Request) *web.Response {
	if _, err := access.User(r); err != nil {
		return web.Fail(err)
	}
	detail, err := feedback.Find(r, access.Viewer(r), r.PathValue("slug"), r.PathValue("id"))
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(detail)
}

// Update closes ({ open: false, outcome?, note? }) or reopens ({ open: true }) a thread.
func Update(r *web.Request) *web.Response {
	if _, err := access.User(r); err != nil {
		return web.Fail(err)
	}
	change, err := requests.ParseFeedbackChange(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	detail, err := feedback.Update(r, access.Viewer(r), r.PathValue("slug"), r.PathValue("id"), change)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(detail)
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
