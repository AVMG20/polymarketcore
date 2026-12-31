// Package feedbackreplies is the session API of the replies to a feedback
// thread (/api/games/:slug/feedback/:id/replies). Both answer with the thread.
package feedbackreplies

import (
	"net/http"
	"slices"

	"go.laravel.com/web"

	"app/access"
	"app/feedback"
	"app/requests"
	"app/services"
	"app/support/apierr"
	"app/support/ratelimit"
)

// Store adds a reply.
func Store(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	slug, id := r.PathValue("slug"), r.PathValue("id")
	body, err := requests.ParseFeedbackReply(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	if _, err := feedback.Find(r, access.Viewer(r), slug, id); err != nil {
		return web.Fail(err)
	}
	if err := services.From(r).Limiter.Enforce("feedback-reply:"+u.ID, ratelimit.FeedbackReply); err != nil {
		return web.Fail(err)
	}
	if err := feedback.Reply(r, u.ID, id, body); err != nil {
		return web.Fail(err)
	}

	return thread(r, slug, id, http.StatusCreated)
}

// Destroy deletes a reply.
func Destroy(r *web.Request) *web.Response {
	if _, err := access.User(r); err != nil {
		return web.Fail(err)
	}
	slug, id, replyID := r.PathValue("slug"), r.PathValue("id"), r.PathValue("reply")
	detail, err := feedback.Find(r, access.Viewer(r), slug, id)
	if err != nil {
		return web.Fail(err)
	}
	i := slices.IndexFunc(detail.Replies, func(p feedback.Post) bool { return p.ID == replyID })
	if i < 0 {
		return web.Fail(apierr.NotFound("Reply not found"))
	}
	if !detail.Replies[i].CanDelete {
		return web.Fail(apierr.Forbidden("Only the author and admins can delete a reply"))
	}
	if err := feedback.DeleteReply(r, replyID); err != nil {
		return web.Fail(err)
	}

	return thread(r, slug, id, http.StatusOK)
}

func thread(r *web.Request, slug, id string, status int) *web.Response {
	detail, err := feedback.Find(r, access.Viewer(r), slug, id)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(detail).WithStatus(status)
}
