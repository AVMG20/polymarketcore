package live

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"app/presence"
)

const hubOrigin = "http://hub.test"

// server runs the presence handler with the player id taken from a test header.
func server(t *testing.T) (*httptest.Server, *presence.Hub) {
	t.Helper()
	hub := presence.New()
	t.Cleanup(hub.Reset)
	srv := httptest.NewServer(Handler{
		User:   func(r *http.Request) string { return r.Header.Get("X-Test-User") },
		Hub:    func(*http.Request) *presence.Hub { return hub },
		Origin: func(_ *http.Request, origin string) bool { return origin == hubOrigin },
		Unread: func(*http.Request, string) (int, error) { return 3, nil },
	})
	t.Cleanup(srv.Close)

	return srv, hub
}

func dial(t *testing.T, srv *httptest.Server, user string) *websocket.Conn {
	t.Helper()
	conn, err := dialRaw(srv, user, hubOrigin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.CloseNow() })

	return conn
}

func dialRaw(srv *httptest.Server, user, origin string) (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	header := http.Header{"Origin": {origin}}
	if user != "" {
		header.Set("X-Test-User", user)
	}
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http"), &websocket.DialOptions{HTTPHeader: header})

	return conn, err
}

func send(t *testing.T, conn *websocket.Conn, text string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := conn.Write(ctx, websocket.MessageText, []byte(text)); err != nil {
		t.Fatal(err)
	}
}

// reader collects a socket's counts messages in the background.
type reader struct {
	messages chan map[string]int
	closed   chan error
}

func read(conn *websocket.Conn) *reader {
	r := &reader{messages: make(chan map[string]int, 64), closed: make(chan error, 1)}
	go func() {
		for {
			_, data, err := conn.Read(context.Background())
			if err != nil {
				r.closed <- err

				return
			}
			var msg struct {
				Counts map[string]int `json:"counts"`
			}
			if json.Unmarshal(data, &msg) == nil {
				r.messages <- msg.Counts
			}
		}
	}()

	return r
}

// await waits until the socket receives exactly want.
func (r *reader) await(t *testing.T, want map[string]int) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	var last map[string]int
	for {
		select {
		case got := <-r.messages:
			last = got
			if reflect.DeepEqual(got, want) {
				return
			}
		case err := <-r.closed:
			t.Fatalf("socket closed waiting for %v: %v", want, err)
		case <-deadline:
			t.Fatalf("never received %v (last %v)", want, last)
		}
	}
}

func TestTwoTabsOfOnePlayerCountOnceAndASecondPlayerMakesTwo(t *testing.T) {
	srv, _ := server(t)
	alice1, alice2, bob := dial(t, srv, "alice"), dial(t, srv, "alice"), dial(t, srv, "bob")
	watch := read(bob)
	watch.await(t, map[string]int{})
	read(alice1)
	read(alice2)
	send(t, alice1, `{"play":"casino","active":true}`)
	send(t, alice2, `{"play":"casino","active":true}`)
	watch.await(t, map[string]int{"casino": 1})
	send(t, bob, `{"play":"casino"}`)
	watch.await(t, map[string]int{"casino": 2})
	alice1.Close(websocket.StatusNormalClosure, "")
	send(t, bob, `{"play":null}`)
	watch.await(t, map[string]int{"casino": 1})
	alice2.Close(websocket.StatusNormalClosure, "")
	watch.await(t, map[string]int{})
}

func TestASignedOutSocketIsClosedWith4401(t *testing.T) {
	srv, hub := server(t)
	conn := dial(t, srv, "")
	r := read(conn)
	select {
	case err := <-r.closed:
		if status := websocket.CloseStatus(err); status != 4401 {
			t.Fatalf("close status %d (%v), want 4401", status, err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("signed-out socket stayed open")
	}
	if counts := hub.Counts(); len(counts) != 0 {
		t.Fatalf("signed-out socket counted: %v", counts)
	}
}

func TestAForeignOriginIsRefused(t *testing.T) {
	srv, _ := server(t)
	_, err := dialRaw(srv, "alice", "https://evil.example")
	if err == nil || !strings.Contains(err.Error(), "403") {
		t.Fatalf("foreign origin: %v, want a 403", err)
	}
}

func TestASlowSocketNeverBlocksTheOthers(t *testing.T) {
	// A full queue is refused at once instead of waited for, and the socket is closed.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p := &peer{id: "slow", out: make(chan string, sendBuffer), done: make(chan struct{}), cancel: cancel}
	for range sendBuffer {
		if err := p.Send("x"); err != nil {
			t.Fatal(err)
		}
	}
	start := time.Now()
	if err := p.Send("x"); !errors.Is(err, errSlow) {
		t.Fatalf("full queue: %v, want errSlow", err)
	}
	if time.Since(start) > 50*time.Millisecond {
		t.Fatal("Send blocked on a full queue")
	}
	if ctx.Err() == nil {
		t.Fatal("a socket too slow to keep up must be closed, so its client reconnects")
	}

	// End to end: a socket that never reads doesn't hold up the broadcasts.
	srv, _ := server(t)
	dial(t, srv, "stuck") // never read
	alice := dial(t, srv, "alice")
	watch := read(alice)
	watch.await(t, map[string]int{})
	for _, game := range []string{"casino", "arcade", "daily"} {
		send(t, alice, `{"play":"`+game+`"}`)
		watch.await(t, map[string]int{game: 1})
	}
}

func TestPingsKeepAnIdleSocketOpen(t *testing.T) {
	old := PingEvery
	PingEvery = 50 * time.Millisecond
	t.Cleanup(func() { PingEvery = old })
	srv, hub := server(t)
	alice := dial(t, srv, "alice")
	watch := read(alice) // reading answers the pings
	watch.await(t, map[string]int{})
	time.Sleep(10 * PingEvery)
	select {
	case err := <-watch.closed:
		t.Fatalf("idle socket dropped: %v", err)
	default:
	}
	send(t, alice, `{"play":"casino"}`)
	watch.await(t, map[string]int{"casino": 1})
	if got := hub.Counts()["casino"]; got != 1 {
		t.Fatalf("count %d", got)
	}
}
