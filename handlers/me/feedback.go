package me

import (
	"go.laravel.com/web"

	"app/access"
	"app/feedback"
	"app/requests"
)

// Feedback lists the threads the player opened, on every game (?before=<id>).
func Feedback(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	before, err := requests.ParseBefore(access.Query(r))
	if err != nil {
		return web.Fail(err)
	}
	page, err := feedback.Search(r, access.Viewer(r), feedback.Filter{Author: u.ID, Before: before})
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(page)
}
