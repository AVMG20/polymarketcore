package presence

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// Ported from the Nuxt hub's test/presence.spec.ts.

type fakePeer struct {
	id   string
	mu   sync.Mutex
	sent []string
}

func (p *fakePeer) ID() string { return p.id }

func (p *fakePeer) Send(text string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.sent = append(p.sent, text)

	return nil
}

func (p *fakePeer) received() []map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]map[string]any, len(p.sent))
	for i, s := range p.sent {
		_ = json.Unmarshal([]byte(s), &out[i])
	}

	return out
}

// memoryStore keeps the latest write of each session, and every peak write.
type memoryStore struct {
	mu       sync.Mutex
	sessions map[string]SessionRow
	order    []string
	peaks    []PeakRow
}

func (m *memoryStore) SaveSessions(_ context.Context, rows []SessionRow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, r := range rows {
		if _, ok := m.sessions[r.ID]; !ok {
			m.order = append(m.order, r.ID)
		}
		m.sessions[r.ID] = r
	}

	return nil
}

func (m *memoryStore) SavePeaks(_ context.Context, rows []PeakRow) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.peaks = append(m.peaks, rows...)

	return nil
}

func (m *memoryStore) rows() []SessionRow {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]SessionRow, 0, len(m.order))
	for _, id := range m.order {
		out = append(out, m.sessions[id])
	}

	return out
}

func (m *memoryStore) game(t *testing.T, game string) SessionRow {
	t.Helper()
	for _, r := range m.rows() {
		if r.Game == game {
			return r
		}
	}
	t.Fatalf("no session for %s", game)

	return SessionRow{}
}

type world struct {
	hub   *Hub
	store *memoryStore
	now   time.Time
	n     int
}

func setup(t *testing.T) *world {
	w := &world{hub: New(), store: &memoryStore{sessions: map[string]SessionRow{}}, now: time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)}
	w.hub.Store = w.store
	w.hub.SetClock(func() time.Time { return w.now })
	t.Cleanup(w.hub.Reset)

	return w
}

func (w *world) peer() *fakePeer {
	w.n++

	return &fakePeer{id: fmt.Sprintf("p%d", w.n)}
}

func (w *world) advance(d time.Duration) { w.now = w.now.Add(d) }

func (w *world) save(t *testing.T) {
	t.Helper()
	if err := w.hub.Save(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func play(slug any, active ...bool) string {
	m := map[string]any{"play": slug}
	if len(active) > 0 {
		m["active"] = active[0]
	}
	raw, _ := json.Marshal(m)

	return string(raw)
}

func wantCounts(t *testing.T, h *Hub, want map[string]int) {
	t.Helper()
	if got := h.Counts(); !reflect.DeepEqual(got, want) {
		t.Fatalf("counts %v, want %v", got, want)
	}
}

func TestCountsEachSignedInPlayerOncePerGame(t *testing.T) {
	w := setup(t)
	a1, a2, b, anon := w.peer(), w.peer(), w.peer(), w.peer()
	w.hub.Open(a1, "alice")
	w.hub.Open(a2, "alice")
	w.hub.Open(b, "bob")
	w.hub.Open(anon, "")
	for _, p := range []*fakePeer{a1, a2, b, anon} {
		w.hub.Message(p, play("casino"))
	}
	wantCounts(t, w.hub, map[string]int{"casino": 2})

	w.hub.Message(b, play(nil))
	w.hub.Close(a1)
	wantCounts(t, w.hub, map[string]int{"casino": 1})
	w.hub.Close(a2)
	wantCounts(t, w.hub, map[string]int{})
}

func TestIgnoresJunkAndBadSlugs(t *testing.T) {
	w := setup(t)
	p := w.peer()
	w.hub.Open(p, "carol")
	w.hub.Message(p, "not json")
	w.hub.Message(p, play("../x"))
	w.hub.Message(p, play(strings.Repeat("a", 300)))
	wantCounts(t, w.hub, map[string]int{})
}

func TestSendsCountsOnOpenAndBatchesBroadcasts(t *testing.T) {
	w := setup(t)
	watcher, p := w.peer(), w.peer()
	w.hub.Open(watcher, "")
	w.hub.Open(p, "dave")
	if got := watcher.received(); len(got) != 1 || !reflect.DeepEqual(got[0], map[string]any{"counts": map[string]any{}}) {
		t.Fatalf("on open: %v", got)
	}
	w.hub.Message(p, play("arcade"))
	w.hub.Message(p, play("casino"))
	// The broadcast timer runs on the wall clock.
	time.Sleep(BroadcastDelay + 300*time.Millisecond)
	want := []map[string]any{{"counts": map[string]any{}}, {"counts": map[string]any{"casino": 1.0}}}
	if got := watcher.received(); !reflect.DeepEqual(got, want) {
		t.Fatalf("broadcasts %v, want %v", got, want)
	}
}

func TestSavesEachOpenGameAsASessionWithItsActiveTime(t *testing.T) {
	w := setup(t)
	p := w.peer()
	w.hub.Open(p, "erin")
	w.hub.Message(p, play("casino", true))
	if len(w.store.rows()) != 0 {
		t.Fatal("written per message")
	}
	w.save(t)
	if rows := w.store.rows(); len(rows) != 1 || rows[0].Game != "casino" || rows[0].UserID != "erin" || rows[0].ActiveSeconds != 0 {
		t.Fatalf("first save: %+v", rows)
	}

	w.advance(30 * time.Second)
	w.hub.Message(p, play("casino", false))
	w.advance(60 * time.Second) // hidden: not counted
	w.hub.Message(p, play("casino", true))
	w.advance(10 * time.Second)
	w.hub.Close(p)
	w.save(t)
	rows := w.store.rows()
	if len(rows) != 1 || rows[0].ActiveSeconds != 40 || rows[0].EndedAt.Sub(rows[0].StartedAt) != 100*time.Second {
		t.Fatalf("after close: %+v", rows)
	}
}

func TestResumesASessionOnRefreshInsteadOfOpeningANewOne(t *testing.T) {
	w := setup(t)
	for range 20 {
		p := w.peer()
		w.hub.Open(p, "rita")
		w.hub.Message(p, play("casino"))
		w.advance(5 * time.Second)
		w.hub.Close(p)
		w.advance(time.Second)
	}
	w.save(t)
	if rows := w.store.rows(); len(rows) != 1 || rows[0].Game != "casino" || rows[0].ActiveSeconds != 100 {
		t.Fatalf("refreshes: %+v", rows)
	}

	w.advance(ResumeAfter)
	p := w.peer()
	w.hub.Open(p, "rita")
	w.hub.Message(p, play("casino"))
	w.save(t)
	if n := len(w.store.rows()); n != 2 {
		t.Fatalf("sessions after a long break: %d, want 2", n)
	}
}

func TestSharesOneSessionBetweenTabsAndCountsOneGameAtATime(t *testing.T) {
	w := setup(t)
	a, b, c := w.peer(), w.peer(), w.peer()
	for _, p := range []*fakePeer{a, b, c} {
		w.hub.Open(p, "sam")
	}
	w.hub.Message(a, play("casino"))
	w.hub.Message(b, play("casino"))
	w.advance(10 * time.Second)
	w.hub.Message(c, play("arcade")) // focused last: only this one counts
	w.advance(20 * time.Second)
	w.save(t)
	if n := len(w.store.rows()); n != 2 {
		t.Fatalf("sessions: %d, want 2", n)
	}
	if got := w.store.game(t, "casino").ActiveSeconds; got != 10 {
		t.Fatalf("casino: %d s", got)
	}
	if got := w.store.game(t, "arcade").ActiveSeconds; got != 20 {
		t.Fatalf("arcade: %d s", got)
	}

	w.hub.Close(c) // back to the casino tabs
	w.advance(5 * time.Second)
	w.save(t)
	if got := w.store.game(t, "casino").ActiveSeconds; got != 15 {
		t.Fatalf("casino after closing arcade: %d s", got)
	}
}

func TestCapsASessionAndIgnoresMessageFloods(t *testing.T) {
	w := setup(t)
	p := w.peer()
	w.hub.Open(p, "tom")
	w.hub.Message(p, play("casino"))
	w.advance(MaxSession + time.Hour)
	for i := range RateLimit {
		w.hub.Message(p, play("casino", i%2 == 0))
	}
	w.hub.Message(p, play("arcade"))
	w.save(t)
	if rows := w.store.rows(); len(rows) != 1 || rows[0].Game != "casino" || rows[0].ActiveSeconds != int(MaxSession/time.Second) {
		t.Fatalf("flood: %+v", rows)
	}
}

func TestStartsANewSessionWhenTheGameChangesNoneSignedOut(t *testing.T) {
	w := setup(t)
	p, anon := w.peer(), w.peer()
	w.hub.Open(p, "finn")
	w.hub.Open(anon, "")
	w.hub.Message(p, play("casino"))
	w.hub.Message(p, play("arcade"))
	w.hub.Message(anon, play("casino"))
	w.save(t)
	var games []string
	for _, r := range w.store.rows() {
		games = append(games, r.Game)
	}
	slices.Sort(games)
	if !slices.Equal(games, []string{"arcade", "casino"}) {
		t.Fatalf("games %v", games)
	}
	for _, r := range w.store.rows() {
		if r.UserID != "finn" {
			t.Fatalf("a signed-out session was saved: %+v", r)
		}
	}
}

func TestKeepsTheMostPlayersActiveAtOnce(t *testing.T) {
	w := setup(t)
	a, b, c := w.peer(), w.peer(), w.peer()
	w.hub.Open(a, "gail")
	w.hub.Open(b, "hank")
	w.hub.Open(c, "ivy")
	w.hub.Message(a, play("casino", true))
	w.hub.Message(b, play("casino", true))
	w.hub.Message(c, play("casino", false))
	w.hub.Close(a)
	w.save(t)
	if len(w.store.peaks) != 1 || w.store.peaks[0].Game != "casino" || w.store.peaks[0].Peak != 2 {
		t.Fatalf("peaks %+v", w.store.peaks)
	}
	w.save(t)
	if len(w.store.peaks) != 1 {
		t.Fatalf("peak written again: %+v", w.store.peaks)
	}
}
