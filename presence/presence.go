// Package presence knows who is playing what right now: one entry per open
// /play page socket (/api/presence). It lives in memory (one container), so a
// restart starts from zero and the pages reconnect and report again. A player
// counts once per game however many tabs they have open; signed-out sockets
// only listen. The same sockets carry a player's notifications (SendTo).
//
// Play sessions are per player and game, not per socket, so they can't be
// inflated:
//   - every tab of the same game shares one session;
//   - a session closed less than ResumeAfter ago resumes on reopen, so a
//     refresh (or a dropped socket reconnecting) is not a new open;
//   - a player's time counts in one game at a time (the one they focused
//     last), and at most MaxSession per session;
//   - nothing is written per message: sessions and peaks are saved every
//     minute (Save, a tick) and on shutdown.
package presence

import (
	"context"
	"encoding/json"
	"log/slog"
	"regexp"
	"sync"
	"time"

	"app/economy"
	"app/support/random"
)

const (
	// ResumeAfter: a session closed less than this ago resumes on reopen.
	ResumeAfter = 10 * time.Minute
	// MaxSession caps the time one session counts.
	MaxSession = 4 * time.Hour
	// RateLimit is how many messages a socket may send per RateWindow; the rest are ignored.
	RateLimit  = 60
	RateWindow = time.Minute
	// BroadcastDelay batches changes: at most one broadcast a second.
	BroadcastDelay = time.Second
)

// Peer is one socket.
type Peer interface {
	ID() string
	Send(text string) error
}

// SessionRow is a play session as stored in play_sessions.
type SessionRow struct {
	ID            string
	Game          string
	UserID        string
	StartedAt     time.Time
	EndedAt       time.Time
	ActiveSeconds int
}

// PeakRow is the most players active in a game at once on an Amsterdam day.
type PeakRow struct {
	Game string
	Day  string
	Peak int
}

// Store is where sessions and peaks go (the database; tests use memory).
type Store interface {
	SaveSessions(ctx context.Context, rows []SessionRow) error
	SavePeaks(ctx context.Context, rows []PeakRow) error
}

type session struct {
	id            string
	game          string
	userID        string
	startedAt     time.Time
	active        time.Duration
	countingSince *time.Time
	peers         map[string]bool
	activePeers   map[string]bool
	activeAt      time.Time
	closedAt      *time.Time
	dirty         bool
}

type entry struct {
	peer     Peer
	userID   string
	game     string
	active   bool
	window   time.Time
	messages int
}

type peak struct {
	peak  int
	dirty bool
}

// Hub is the presence state of this process.
type Hub struct {
	mu       sync.Mutex
	now      func() time.Time
	peers    map[string]*entry
	sessions map[string]*session
	peaks    map[string]*peak
	flush    *time.Timer
	// evicted are sessions dropped before their last save, written by the next Save.
	evicted []SessionRow
	// Store saves sessions and peaks; set it before the first Save.
	Store Store
}

// New makes an empty hub on the wall clock.
func New() *Hub {
	return &Hub{now: time.Now, peers: map[string]*entry{}, sessions: map[string]*session{}, peaks: map[string]*peak{}}
}

// SetClock replaces the clock (tests).
func (h *Hub) SetClock(now func() time.Time) { h.now = now }

func (s *session) counted(now time.Time) time.Duration {
	total := s.active
	if s.countingSince != nil {
		total += now.Sub(*s.countingSince)
	}

	return min(MaxSession, total)
}

func (s *session) row(now time.Time) SessionRow {
	ended := now
	if s.closedAt != nil {
		ended = *s.closedAt
	}

	return SessionRow{ID: s.id, Game: s.game, UserID: s.userID, StartedAt: s.startedAt, EndedAt: ended, ActiveSeconds: int(s.counted(now) / time.Second)}
}

// settle counts time in at most one of the player's games: the active one they turned to last.
func (h *Hub) settle(userID string, now time.Time) {
	var lead *session
	var mine []*session
	for _, s := range h.sessions {
		if s.userID != userID {
			continue
		}
		mine = append(mine, s)
		if len(s.activePeers) > 0 && (lead == nil || s.activeAt.After(lead.activeAt)) {
			lead = s
		}
	}
	for _, s := range mine {
		counting := s == lead
		if counting == (s.countingSince != nil) {
			continue
		}
		if counting {
			at := now
			s.countingSince = &at
		} else {
			s.active = s.counted(now)
			s.countingSince = nil
		}
		s.dirty = true
	}
}

func (h *Hub) notePeak(game string, now time.Time) {
	active := 0
	for _, s := range h.sessions {
		if s.game == game && s.countingSince != nil {
			active++
		}
	}
	key := game + "|" + economy.Day(now)
	if cur := h.peaks[key]; cur == nil || active > cur.peak {
		h.peaks[key] = &peak{peak: active, dirty: active > 0}
	}
}

// Save writes every changed or open session and any raised peak, and forgets
// sessions too old to resume. It runs every minute and on shutdown.
func (h *Hub) Save(ctx context.Context) error {
	h.mu.Lock()
	now := h.now()
	rows := h.evicted
	h.evicted = nil
	for key, s := range h.sessions {
		if s.dirty || s.closedAt == nil {
			rows = append(rows, s.row(now))
		}
		s.dirty = false
		if s.closedAt != nil && now.Sub(*s.closedAt) >= ResumeAfter {
			delete(h.sessions, key)
		}
	}
	today := economy.Day(now)
	var peaks []PeakRow
	for key, p := range h.peaks {
		game, day := split(key)
		if p.dirty {
			peaks = append(peaks, PeakRow{Game: game, Day: day, Peak: p.peak})
		}
		p.dirty = false
		if day < today {
			delete(h.peaks, key)
		}
	}
	store := h.Store
	h.mu.Unlock()

	if store == nil {
		return nil
	}
	if len(rows) > 0 {
		if err := store.SaveSessions(ctx, rows); err != nil {
			slog.ErrorContext(ctx, "presence: saving play sessions failed", "error", err)
		}
	}
	if len(peaks) > 0 {
		if err := store.SavePeaks(ctx, peaks); err != nil {
			slog.ErrorContext(ctx, "presence: saving peaks failed", "error", err)
		}
	}

	return nil
}

func split(key string) (string, string) {
	for i := len(key) - 1; i >= 0; i-- {
		if key[i] == '|' {
			return key[:i], key[i+1:]
		}
	}

	return key, ""
}

func (h *Hub) leave(e *entry, now time.Time) {
	if e.game == "" || e.userID == "" {
		return
	}
	s := h.sessions[e.userID+"|"+e.game]
	if s == nil {
		return
	}
	delete(s.peers, e.peer.ID())
	delete(s.activePeers, e.peer.ID())
	if len(s.peers) == 0 {
		at := now
		s.closedAt = &at
		s.dirty = true
	}
	h.settle(e.userID, now)
}

func (h *Hub) join(e *entry, now time.Time) {
	if e.game == "" || e.userID == "" {
		return
	}
	key := e.userID + "|" + e.game
	s := h.sessions[key]
	if s != nil && s.closedAt != nil && now.Sub(*s.closedAt) >= ResumeAfter {
		delete(h.sessions, key)
		if s.dirty {
			h.evicted = append(h.evicted, s.row(now))
		}
		s = nil
	}
	if s == nil {
		s = &session{id: random.ID(), game: e.game, userID: e.userID, startedAt: now, peers: map[string]bool{}, activePeers: map[string]bool{}, dirty: true}
		h.sessions[key] = s
	}
	s.closedAt = nil
	s.peers[e.peer.ID()] = true
	if e.active {
		s.activePeers[e.peer.ID()] = true
		s.activeAt = now
	}
	h.settle(e.userID, now)
}

func (h *Hub) setActive(e *entry, active bool, now time.Time) {
	if active == e.active {
		return
	}
	e.active = active
	if e.game == "" || e.userID == "" {
		return
	}
	s := h.sessions[e.userID+"|"+e.game]
	if s == nil {
		return
	}
	if active {
		s.activePeers[e.peer.ID()] = true
		s.activeAt = now
	} else {
		delete(s.activePeers, e.peer.ID())
	}
	h.settle(e.userID, now)
}

// Counts is the number of players with a game open, per game.
func (h *Hub) Counts() map[string]int {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.counts()
}

func (h *Hub) counts() map[string]int {
	counts := map[string]int{}
	for _, s := range h.sessions {
		if len(s.peers) > 0 {
			counts[s.game]++
		}
	}

	return counts
}

func (h *Hub) message() string {
	raw, _ := json.Marshal(struct {
		Counts map[string]int `json:"counts"`
	}{h.counts()})

	return string(raw)
}

func (h *Hub) scheduleBroadcast() {
	if h.flush != nil {
		return
	}
	h.flush = time.AfterFunc(BroadcastDelay, func() {
		h.mu.Lock()
		h.flush = nil
		message := h.message()
		peers := make([]Peer, 0, len(h.peers))
		for _, e := range h.peers {
			peers = append(peers, e.peer)
		}
		h.mu.Unlock()
		h.send(peers, message)
	})
}

func (h *Hub) send(peers []Peer, message string) {
	for _, p := range peers {
		if err := p.Send(message); err != nil {
			h.Close(p)
		}
	}
}

// SendTo sends a message to every open page of one player.
func (h *Hub) SendTo(userID, message string) {
	h.mu.Lock()
	var peers []Peer
	for _, e := range h.peers {
		if e.userID == userID {
			peers = append(peers, e.peer)
		}
	}
	h.mu.Unlock()
	h.send(peers, message)
}

// Open registers a signed-in player's socket and sends it the counts.
func (h *Hub) Open(peer Peer, userID string) {
	h.mu.Lock()
	h.peers[peer.ID()] = &entry{peer: peer, userID: userID, window: h.now()}
	message := h.message()
	h.mu.Unlock()
	_ = peer.Send(message)
}

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// Message handles {"play": "<slug>", "active": bool} while a game is open
// (active: the page is visible and focused; missing means active) and
// {"play": null} when it closes.
func (h *Hub) Message(peer Peer, text string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	e := h.peers[peer.ID()]
	if e == nil || e.userID == "" || len(text) > 200 {
		return
	}
	now := h.now()
	if now.Sub(e.window) >= RateWindow {
		e.window, e.messages = now, 0
	}
	e.messages++
	if e.messages > RateLimit {
		return
	}
	var msg struct {
		Play   any `json:"play"`
		Active any `json:"active"`
	}
	if err := json.Unmarshal([]byte(text), &msg); err != nil {
		return
	}
	game := ""
	if s, ok := msg.Play.(string); ok && slugPattern.MatchString(s) {
		game = s
	}
	active := game != "" && msg.Active != false
	if game != e.game {
		h.leave(e, now)
		e.game, e.active = game, active
		h.join(e, now)
		h.scheduleBroadcast()
	} else {
		h.setActive(e, active, now)
	}
	if game != "" {
		h.notePeak(game, now)
	}
}

// Close forgets a socket; its session closes with its last socket.
func (h *Hub) Close(peer Peer) {
	h.mu.Lock()
	defer h.mu.Unlock()
	e := h.peers[peer.ID()]
	if e == nil {
		return
	}
	h.leave(e, h.now())
	delete(h.peers, peer.ID())
	if e.game != "" {
		h.scheduleBroadcast()
	}
}

// Reset forgets everything (tests).
func (h *Hub) Reset() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.peers, h.sessions, h.peaks = map[string]*entry{}, map[string]*session{}, map[string]*peak{}
	if h.flush != nil {
		h.flush.Stop()
		h.flush = nil
	}
}
