package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"rel/learning/domain"
)

type memSessions struct {
	byID map[string]*domain.DeckSession
}

func (m *memSessions) Save(_ context.Context, s *domain.DeckSession) error {
	m.byID[s.ID] = s
	return nil
}

func (m *memSessions) List(_ context.Context, learner string, decks []string) ([]*domain.DeckSession, error) {
	want := map[string]bool{}
	for _, d := range decks {
		want[d] = true
	}
	var out []*domain.DeckSession
	for _, s := range m.byID {
		if s.LearnerID == learner && (len(decks) == 0 || want[s.DeckID]) {
			out = append(out, s)
		}
	}
	return out, nil
}

type env struct {
	svc   *ProgressService
	repo  *memSessions
	clock *time.Time
}

func newEnv() *env {
	now := time.Unix(1_800_000_000, 0)
	e := &env{repo: &memSessions{byID: map[string]*domain.DeckSession{}}, clock: &now}
	n := 0
	e.svc = NewProgressService(e.repo, func() time.Time { return *e.clock }, func() string { n++; return fmt.Sprintf("s%d", n) })
	return e
}

func (e *env) tick(sec int64) { *e.clock = e.clock.Add(time.Duration(sec) * time.Second) }

var cards = []string{"c1", "c2", "c3"}

func (e *env) at(t *testing.T, learner, deck, card string, secs int64, finish bool) *domain.DeckState {
	t.Helper()
	e.tick(1)
	st, err := e.svc.RecordProgress(context.Background(), learner, &RecordProgressRequest{
		DeckID: deck, DeckVersion: 1, CardIDs: cards, CardID: card, SecondsOnCard: secs, Finish: finish,
	})
	if err != nil {
		t.Fatalf("at %s: %v", card, err)
	}
	return st
}

func TestReadingADeck(t *testing.T) {
	e := newEnv()
	st := e.at(t, "l1", "d1", "c1", 0, false)
	if st.Read || st.Open == nil || st.Open.Position != 0 || st.Open.CompletedCount() != 0 {
		t.Fatalf("opening a deck starts a reading on card 1: %+v", st)
	}
	st = e.at(t, "l1", "d1", "c2", 40, false)
	if st.Open.Position != 1 || st.Open.CompletedCount() != 1 || st.Open.TimeOnCard["c1"] != 40 {
		t.Fatalf("next completes the card left: %+v", st.Open)
	}
	if len(e.repo.byID) != 1 {
		t.Fatal("page turns move the same reading")
	}
	st = e.at(t, "l1", "d1", "c3", 30, false)
	st = e.at(t, "l1", "d1", "c3", 20, true)
	if !st.Read || st.Open != nil {
		t.Fatalf("finish on the last card reads the deck: %+v", st)
	}

	st = e.at(t, "l1", "d1", "c1", 0, false)
	if !st.Read || st.Open == nil || len(e.repo.byID) != 2 {
		t.Fatalf("reading again starts a new reading and the deck stays read: %+v", st)
	}
}

func TestJumpsCompleteNothing(t *testing.T) {
	e := newEnv()
	e.at(t, "l1", "d1", "c1", 0, false)
	st := e.at(t, "l1", "d1", "c3", 5, false)
	if st.Open.CompletedCount() != 0 || st.Open.Position != 2 {
		t.Fatalf("jumping ahead completes nothing: %+v", st.Open)
	}
	st = e.at(t, "l1", "d1", "c3", 0, true)
	if !st.Read {
		t.Fatal("finish after a jump still finishes")
	}
}

func TestRecordProgressRefusals(t *testing.T) {
	e := newEnv()
	ctx := context.Background()
	for name, req := range map[string]*RecordProgressRequest{
		"card not in deck":       {DeckID: "d1", DeckVersion: 1, CardIDs: cards, CardID: "c9"},
		"finish not on the last": {DeckID: "d1", DeckVersion: 1, CardIDs: cards, CardID: "c2", Finish: true},
		"no version":             {DeckID: "d1", CardIDs: cards, CardID: "c1"},
	} {
		if _, err := e.svc.RecordProgress(ctx, "l1", req); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if _, err := e.svc.RecordProgress(ctx, "", &RecordProgressRequest{DeckID: "d1", DeckVersion: 1, CardIDs: cards, CardID: "c1"}); !errors.Is(err, ErrInvalid) {
		t.Error("a learner is required")
	}
}

func TestANewVersionStartsANewReading(t *testing.T) {
	e := newEnv()
	e.at(t, "l1", "d1", "c2", 0, false)
	st, err := e.svc.RecordProgress(context.Background(), "l1", &RecordProgressRequest{DeckID: "d1", DeckVersion: 2, CardIDs: []string{"c1", "c4"}, CardID: "c4", SecondsOnCard: 99})
	if err != nil {
		t.Fatal(err)
	}
	if st.Open.DeckVersion != 2 || st.Open.Position != 1 || st.Open.TimeOnCard["c1"] != 0 || len(e.repo.byID) != 2 {
		t.Fatalf("new version: %+v", st.Open)
	}
}

func TestTimeOnCardIsCapped(t *testing.T) {
	e := newEnv()
	e.at(t, "l1", "d1", "c1", 0, false)
	st := e.at(t, "l1", "d1", "c2", 10*3600, false)
	if st.Open.TimeOnCard["c1"] != maxSecondsOnCard {
		t.Fatalf("time on card = %d", st.Open.TimeOnCard["c1"])
	}
}

func TestStatesTracksAndInProgress(t *testing.T) {
	e := newEnv()
	ctx := context.Background()
	e.at(t, "l1", "d1", "c1", 0, false)
	e.at(t, "l1", "d1", "c3", 0, true) // d1 read
	e.at(t, "l1", "d2", "c2", 0, false)
	e.at(t, "l1", "d3", "c1", 0, false) // d3 most recent
	e.at(t, "l2", "d4", "c1", 0, false) // another learner

	states, _ := e.svc.DeckStates(ctx, "l1", []string{"d4", "d1", "d2"})
	if states[0].Started() || !states[1].Read || states[2].Open == nil {
		t.Fatalf("states = %+v %+v %+v", states[0], states[1], states[2])
	}

	tracks, _ := e.svc.TrackProgress(ctx, "l1", []TrackDecks{{TrackID: "t1", DeckIDs: []string{"d1", "d2", "d5"}}})
	if p := tracks[0]; p.DecksFinished != 1 || p.DecksStarted != 2 || p.NextDeckID != "d2" || p.DecksTotal != 3 {
		t.Fatalf("track = %+v", p)
	}

	open, _ := e.svc.InProgress(ctx, "l1", 5)
	if len(open) != 2 || open[0].DeckID != "d3" || open[1].DeckID != "d2" {
		t.Fatalf("in progress, newest first, read decks left out: %v", open)
	}
	if none, _ := e.svc.InProgress(ctx, "", 5); len(none) != 0 {
		t.Fatal("no learner, nothing to resume")
	}
	if none, _ := e.svc.DeckStates(ctx, "", []string{"d1"}); none[0].Started() {
		t.Fatal("no learner: every deck unread")
	}
}
