package domain

import "testing"

func session(t *testing.T, id string, started int64, cards ...string) *DeckSession {
	t.Helper()
	s, err := StartSession(id, "l", "d1", 1, cards, started)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestComputeDeckState(t *testing.T) {
	if st := ComputeDeckState("d1", nil); st.Started() || st.Read || st.Open != nil {
		t.Fatalf("never opened: %+v", st)
	}

	open := session(t, "s1", 100, "c1", "c2")
	open, _ = MoveForward(open, 30, 130)
	st := ComputeDeckState("d1", []*DeckSession{open})
	if st.Read || st.Open != open || !st.Started() || st.LastActiveAt != 130 {
		t.Fatalf("in progress: %+v", st)
	}

	done, _ := Finish(open, 20, 150)
	st = ComputeDeckState("d1", []*DeckSession{done})
	if !st.Read || st.Open != nil {
		t.Fatalf("finished: %+v", st)
	}

	again := session(t, "s2", 200, "c1", "c2")
	st = ComputeDeckState("d1", []*DeckSession{again, done})
	if !st.Read || st.Open != again {
		t.Fatalf("read again: stays read, and the new session resumes: %+v", st)
	}

	stale := session(t, "s0", 50, "c1", "c2")
	st = ComputeDeckState("d1", []*DeckSession{stale, done})
	if st.Open != nil {
		t.Fatal("an older unfinished session is not resumed after a finish")
	}

	other := session(t, "s3", 300, "c1")
	other.DeckID = "d2"
	if ComputeDeckState("d1", []*DeckSession{other}).Started() {
		t.Fatal("sessions on other decks are ignored")
	}
}

func TestComputeDeckStatesKeepsOrder(t *testing.T) {
	s := session(t, "s1", 100, "c1")
	got := ComputeDeckStates([]string{"d2", "d1"}, []*DeckSession{s})
	if len(got) != 2 || got[0].DeckID != "d2" || got[0].Started() || !got[1].Started() {
		t.Fatalf("states = %+v %+v", got[0], got[1])
	}
}
