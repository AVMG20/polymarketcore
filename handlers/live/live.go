// Package live serves /api/presence, the WebSocket behind the "playing now"
// counts: signed-in players receive {"counts": {"<slug>": players}}, and a
// /play page sends {"play": "<slug>", "active": bool} (or {"play": null}).
// It also carries the player's notifications: {"unread": n} when it opens and
// whenever that changes, with "notification" when a new one came in.
package live

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"app/access"
	"app/models"
	"app/notifications"
	"app/presence"
	"app/services"
)

// PingEvery keeps idle sockets alive through the proxy, which closes quiet
// connections (Nitro's crossws relied on the browser's own traffic).
var PingEvery = 25 * time.Second

const (
	// sendBuffer is how many messages may wait for a slow socket before it is closed.
	sendBuffer   = 16
	writeTimeout = 10 * time.Second
	maxMessage   = 1024
)

var ids atomic.Int64

// Handler upgrades signed-in players' requests to the presence socket.
type Handler struct {
	// User returns the signed-in player's id for the request, or "".
	User func(r *http.Request) string
	// Hub returns this process's presence hub.
	Hub func(r *http.Request) *presence.Hub
	// Origin reports whether a browser Origin may open the socket.
	Origin func(r *http.Request, origin string) bool
	// Unread counts the player's unread notifications.
	Unread func(r *http.Request, userID string) (int, error)
}

// Presence is the handler wired to the session cookie, the services' hub
// and the hub's trusted origins.
func Presence() http.Handler {
	return Handler{
		User: func(r *http.Request) string {
			if u := models.CurrentUser(r.Context()); u != nil {
				return u.ID
			}

			return ""
		},
		Hub:    func(r *http.Request) *presence.Hub { return services.From(r.Context()).Presence },
		Origin: access.TrustedOrigin,
		Unread: func(r *http.Request, userID string) (int, error) { return notifications.Unread(r.Context(), userID) },
	}
}

type peer struct {
	id   string
	out  chan string
	done chan struct{}
	// cancel ends the socket's read loop, which closes the connection.
	cancel context.CancelFunc
}

func (p *peer) ID() string { return p.id }

// Send queues a message; a socket too slow to keep up is closed rather than
// waited for, so its client reconnects and starts over with fresh counts.
func (p *peer) Send(text string) error {
	select {
	case p.out <- text:
		return nil
	case <-p.done:
		return http.ErrServerClosed
	default:
		if p.cancel != nil {
			p.cancel()
		}

		return errSlow
	}
}

type slowError struct{}

func (slowError) Error() string { return "presence: socket too slow" }

var errSlow = slowError{}

func (h Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if origin := r.Header.Get("Origin"); origin != "" && !h.Origin(r, origin) {
		http.Error(w, "Cross-site request refused", http.StatusForbidden)

		return
	}
	userID := h.User(r)
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	if userID == "" {
		conn.Close(4401, "Unauthorized")

		return
	}
	conn.SetReadLimit(maxMessage)

	hub := h.Hub(r)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := &peer{id: strconv.FormatInt(ids.Add(1), 10), out: make(chan string, sendBuffer), done: make(chan struct{}), cancel: cancel}
	defer close(p.done)
	go p.write(ctx, conn, cancel)
	hub.Open(p, userID)
	defer hub.Close(p)
	// Counted after Open: one that comes in meanwhile is pushed by itself.
	if unread, err := h.Unread(r, userID); err != nil {
		slog.ErrorContext(r.Context(), "presence: counting unread notifications failed", "error", err)
	} else {
		_ = p.Send(`{"unread":` + strconv.Itoa(unread) + `}`)
	}

	for {
		kind, data, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if kind == websocket.MessageText {
			hub.Message(p, string(data))
		}
	}
}

// write sends queued messages and pings; any failure ends the socket.
func (p *peer) write(ctx context.Context, conn *websocket.Conn, stop context.CancelFunc) {
	defer stop()
	ping := time.NewTicker(PingEvery)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case text := <-p.out:
			wctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Write(wctx, websocket.MessageText, []byte(text))
			cancel()
			if err != nil {
				return
			}
		case <-ping.C:
			pctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := conn.Ping(pctx)
			cancel()
			if err != nil {
				return
			}
		}
	}
}
