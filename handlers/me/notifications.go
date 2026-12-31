package me

import (
	"go.laravel.com/web"

	"app/access"
	"app/notifications"
	"app/requests"
)

// Notifications lists the player's notifications (?before=<id>).
func Notifications(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	before, err := requests.ParseBefore(access.Query(r))
	if err != nil {
		return web.Fail(err)
	}
	list, err := notifications.For(r, u.ID, before)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(list)
}

// ReadNotifications marks notifications read: { through: <id> } or { feedback: <thread id> }.
func ReadNotifications(r *web.Request) *web.Response {
	u, err := access.User(r)
	if err != nil {
		return web.Fail(err)
	}
	read, err := requests.ParseReadNotifications(access.Body(r))
	if err != nil {
		return web.Fail(err)
	}
	unread, err := notifications.MarkRead(r, u.ID, read.Through, read.Feedback)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(struct {
		Unread int `json:"unread"`
	}{unread})
}
