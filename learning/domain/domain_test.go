package domain

import "testing"

func newSession(t *testing.T) *DeckSession {
	t.Helper()
	s, err := StartSession("s1", "learner", "d1", 2, []string{"c1", "c2", "c3"}, 100)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	return s
}

func TestStartSession(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		learner string
		deck    string
		version int
		cards   []string
		now     int64
		wantErr bool
	}{
		{"valid", "s1", "l", "d1", 1, []string{"c1", "c2"}, 100, false},
		{"single card", "s1", "l", "d1", 1, []string{"c1"}, 100, false},
		{"no cards", "s1", "l", "d1", 1, nil, 100, true},
		{"duplicate card", "s1", "l", "d1", 1, []string{"c1", "c1"}, 100, true},
		{"empty card id", "s1", "l", "d1", 1, []string{"c1", ""}, 100, true},
		{"missing learner", "s1", "", "d1", 1, []string{"c1"}, 100, true},
		{"missing deck", "s1", "l", "", 1, []string{"c1"}, 100, true},
		{"version zero", "s1", "l", "d1", 0, []string{"c1"}, 100, true},
		{"missing id", "", "l", "d1", 1, []string{"c1"}, 100, true},
		{"missing time", "s1", "l", "d1", 1, []string{"c1"}, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := StartSession(tt.id, tt.learner, tt.deck, tt.version, tt.cards, tt.now)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && (s.Position != 0 || s.CompletedCount() != 0 || s.IsFinished()) {
				t.Fatalf("new session should be on card 0 with nothing completed: %+v", s)
			}
		})
	}
}

func TestStartSessionCopiesCards(t *testing.T) {
	cards := []string{"c1", "c2"}
	s, _ := StartSession("s1", "l", "d1", 1, cards, 100)
	cards[0] = "changed"
	if s.CardIDs[0] != "c1" {
		t.Fatal("session must keep its own copy of the card order")
	}
}

func TestMoveForward(t *testing.T) {
	s := newSession(t)
	next, err := MoveForward(s, 40, 140)
	if err != nil {
		t.Fatalf("move forward: %v", err)
	}
	if !next.Completed["c1"] || next.Position != 1 || next.TimeOnCard["c1"] != 40 || next.LastActiveAt != 140 {
		t.Fatalf("unexpected session after move forward: %+v", next)
	}
	if s.Completed["c1"] || s.Position != 0 || s.TimeOnCard["c1"] != 0 {
		t.Fatal("MoveForward must not modify its input")
	}
}

func TestMoveForwardOnLastCard(t *testing.T) {
	s := newSession(t)
	s, _ = JumpTo(s, 2, 0, 110)
	if _, err := MoveForward(s, 10, 120); err == nil {
		t.Fatal("expected error moving forward from the last card")
	}
}

func TestFinish(t *testing.T) {
	s := newSession(t)
	if _, err := Finish(s, 10, 110); err == nil {
		t.Fatal("Finish must only be allowed on the last card")
	}
	s, _ = MoveForward(s, 30, 130)
	s, _ = MoveForward(s, 30, 160)
	done, err := Finish(s, 20, 180)
	if err != nil {
		t.Fatalf("finish: %v", err)
	}
	if !done.IsFinished() || done.FinishedAt != 180 || done.CompletedCount() != 3 || done.TimeOnCard["c3"] != 20 {
		t.Fatalf("unexpected finished session: %+v", done)
	}
	if _, err := MoveForward(done, 0, 190); err == nil {
		t.Fatal("a finished session must not change")
	}
	if _, err := JumpTo(done, 0, 0, 190); err == nil {
		t.Fatal("a finished session must not change")
	}
	if _, err := Finish(done, 0, 190); err == nil {
		t.Fatal("a finished session cannot be finished again")
	}
}

func TestJumpTo(t *testing.T) {
	tests := []struct {
		name          string
		setup         func(*DeckSession) *DeckSession
		to            int
		wantErr       bool
		wantCompleted int
	}{
		{"jumping ahead completes nothing", func(s *DeckSession) *DeckSession { return s }, 2, false, 0},
		{"going back keeps completion", func(s *DeckSession) *DeckSession {
			s, _ = MoveForward(s, 10, 110)
			s, _ = MoveForward(s, 10, 120)
			return s
		}, 0, false, 2},
		{"out of range", func(s *DeckSession) *DeckSession { return s }, 3, true, 0},
		{"negative", func(s *DeckSession) *DeckSession { return s }, -1, true, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.setup(newSession(t))
			next, err := JumpTo(s, tt.to, 5, 200)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil {
				return
			}
			if next.Position != tt.to || next.CompletedCount() != tt.wantCompleted {
				t.Fatalf("position %d completed %d, want %d and %d", next.Position, next.CompletedCount(), tt.to, tt.wantCompleted)
			}
		})
	}
}

func TestTimeOnCardAccumulatesAcrossVisits(t *testing.T) {
	s := newSession(t)
	s, _ = JumpTo(s, 1, 10, 110) // 10s on c1
	s, _ = JumpTo(s, 0, 15, 125) // 15s on c2
	s, _ = MoveForward(s, 20, 145)
	if s.TimeOnCard["c1"] != 30 || s.TimeOnCard["c2"] != 15 {
		t.Fatalf("time on card = %v, want c1=30 c2=15", s.TimeOnCard)
	}
}

func TestNegativeTimeRejected(t *testing.T) {
	if _, err := MoveForward(newSession(t), -1, 110); err == nil {
		t.Fatal("negative time on card must be rejected")
	}
}

func TestComputeTrackProgress(t *testing.T) {
	tests := []struct {
		name         string
		decks        []string
		finished     map[string]bool
		wantFinished int
		wantNext     string
		wantComplete bool
	}{
		{"nothing finished", []string{"d1", "d2"}, nil, 0, "d1", false},
		{"first finished", []string{"d1", "d2"}, map[string]bool{"d1": true}, 1, "d2", false},
		{"finished out of order", []string{"d1", "d2", "d3"}, map[string]bool{"d2": true}, 1, "d1", false},
		{"all finished", []string{"d1", "d2"}, map[string]bool{"d1": true, "d2": true}, 2, "", true},
		{"decks outside the track are ignored", []string{"d1"}, map[string]bool{"d9": true}, 0, "d1", false},
		{"empty track is never complete", nil, nil, 0, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := ComputeTrackProgress("t1", tt.decks, tt.finished, nil)
			if p.DecksFinished != tt.wantFinished || p.DecksStarted != tt.wantFinished || p.NextDeckID != tt.wantNext || p.IsComplete() != tt.wantComplete || p.DecksTotal != len(tt.decks) {
				t.Fatalf("got %+v", p)
			}
		})
	}
	started := ComputeTrackProgress("t1", []string{"d1", "d2", "d3"}, map[string]bool{"d1": true}, map[string]bool{"d2": true, "d9": true})
	if started.DecksStarted != 2 || started.DecksFinished != 1 {
		t.Fatalf("a deck read or in progress counts as started: %+v", started)
	}
}

func TestTrackEnrollmentValidate(t *testing.T) {
	tests := []struct {
		name    string
		e       TrackEnrollment
		wantErr bool
	}{
		{"valid", TrackEnrollment{LearnerID: "l", TrackID: "t", EnrolledAt: 1}, false},
		{"missing learner", TrackEnrollment{TrackID: "t", EnrolledAt: 1}, true},
		{"missing track", TrackEnrollment{LearnerID: "l", EnrolledAt: 1}, true},
		{"missing time", TrackEnrollment{LearnerID: "l", TrackID: "t"}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.e.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
