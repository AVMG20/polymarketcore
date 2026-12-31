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
	"app/support/apierr"
)

// Store adds a reply.
func Store(r *web.Request) *web.Response {
	if _, err := access.User(r); err != nil {
		return web.Fail(err)
	}
	body, err := requests.ParseFeedbackReply(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	detail, err := feedback.Answer(r, access.Viewer(r), r.PathValue("slug"), r.PathValue("id"), body)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(detail).WithStatus(http.StatusCreated)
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

	detail, err = feedback.Find(r, access.Viewer(r), slug, id)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(detail)
}
