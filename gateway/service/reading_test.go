package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"

	pb "rel/contracts/gen/go/rel/gateway/v1"
	lpb "rel/contracts/gen/go/rel/learning/v1"
)

const reader = "0b8f6c1e-5a2d-4f7b-9c3e-2d1a6b8e4f90"

// fakeLearning: the reader has read r1, is on card 2 of r2 (version 3) and
// opened intro. Tracks are worked out from those decks.
type fakeLearning struct {
	err      error
	learners []string
}

var fakeStates = map[string]*lpb.DeckState{
	"r1":    {DeckId: "r1", Read: true},
	"r2":    {DeckId: "r2", Open: true, DeckVersion: 3, Position: 1, CardsCompleted: 1, CardsTotal: 2, LastActiveAt: 200},
	"intro": {DeckId: "intro", Open: true, DeckVersion: 1, CardsTotal: 6, LastActiveAt: 100},
}

func (f *fakeLearning) seen(ctx context.Context) {
	md, _ := metadata.FromOutgoingContext(ctx)
	f.learners = append(f.learners, strings.Join(md.Get("x-learner-id"), ","))
}

func (f *fakeLearning) RecordProgress(ctx context.Context, _ *lpb.RecordProgressRequest, _ ...grpc.CallOption) (*lpb.RecordProgressResponse, error) {
	f.seen(ctx)
	return &lpb.RecordProgressResponse{}, f.err
}

func (f *fakeLearning) GetDeckStates(ctx context.Context, in *lpb.GetDeckStatesRequest, _ ...grpc.CallOption) (*lpb.GetDeckStatesResponse, error) {
	f.seen(ctx)
	if f.err != nil {
		return nil, f.err
	}
	res := &lpb.GetDeckStatesResponse{}
	for _, id := range in.GetDeckIds() {
		st, ok := fakeStates[id]
		if !ok {
			st = &lpb.DeckState{DeckId: id}
		}
		res.States = append(res.States, st)
	}
	return res, nil
}

func (f *fakeLearning) GetTrackProgress(ctx context.Context, in *lpb.GetTrackProgressRequest, _ ...grpc.CallOption) (*lpb.GetTrackProgressResponse, error) {
	f.seen(ctx)
	if f.err != nil {
		return nil, f.err
	}
	res := &lpb.GetTrackProgressResponse{}
	for _, t := range in.GetTracks() {
		p := &lpb.TrackProgress{TrackId: t.GetTrackId(), DecksTotal: int32(len(t.GetDeckIds()))}
		for _, id := range t.GetDeckIds() {
			st := fakeStates[id]
			if st.GetRead() {
				p.DecksRead++
			} else if p.NextDeckId == "" {
				p.NextDeckId = id
			}
			if st.GetRead() || st.GetOpen() {
				p.DecksStarted++
			}
		}
		res.Tracks = append(res.Tracks, p)
	}
	return res, nil
}

func (f *fakeLearning) ListInProgress(ctx context.Context, _ *lpb.ListInProgressRequest, _ ...grpc.CallOption) (*lpb.ListInProgressResponse, error) {
	f.seen(ctx)
	if f.err != nil {
		return nil, f.err
	}
	return &lpb.ListInProgressResponse{Decks: []*lpb.DeckState{fakeStates["r2"], fakeStates["intro"], {DeckId: "gone", Open: true}}}, nil
}

func getAs(t *testing.T, learning *fakeLearning, learner, name string, params map[string]string) *pb.Screen {
	t.Helper()
	ctx := WithLearner(context.Background(), learner)
	screen, err := NewScreenService(sampleKnowledge()).WithLearning(learning).GetScreen(ctx, Client{Catalogue: 1}, name, params)
	if err != nil {
		t.Fatalf("GetScreen(%s): %v", name, err)
	}
	return screen
}

func TestHomeShowsWhatTheReaderRead(t *testing.T) {
	l := &fakeLearning{}
	screen := getAs(t, l, reader, ScreenHome, nil)
	if got := ids(screen); !equal(got, []string{"continue", "track:learn", "more"}) {
		t.Fatalf("widgets = %v", got)
	}
	cont := screen.GetWidgets()[0].GetShelf()
	if cont.GetTitle() != "Continue reading" || len(cont.GetItems()) != 2 {
		t.Fatalf("continue row = %+v (unpublished decks are left out)", cont)
	}
	lag := cont.GetItems()[0].GetDeck()
	if lag.GetDeckId() != "r2" || lag.GetAction().GetOpenScreen().GetParams()[ParamTrackID] != "series" {
		t.Fatalf("most recent first, opened in its track: %+v", lag)
	}
	if rs := lag.GetReadState(); !rs.GetInProgress() || rs.GetDone() != 1 || rs.GetTotal() != 2 || rs.GetLabel() != "1 of 2 read" {
		t.Fatalf("in progress: %+v", rs)
	}
	if rs := cont.GetItems()[1].GetDeck().GetReadState(); rs.GetLabel() != "Started" {
		t.Fatalf("opened, nothing completed: %+v", rs)
	}

	row := screen.GetWidgets()[1].GetShelf()
	series := row.GetItems()[1].GetTrack().GetReadState()
	if !series.GetInProgress() || series.GetRead() || series.GetLabel() != "1 of 2 read" {
		t.Fatalf("series tile = %+v", series)
	}
	if row.GetItems()[2].GetDeck().GetReadState() != nil {
		t.Fatal("an unopened deck has no read state")
	}
	for _, who := range l.learners {
		if who != reader {
			t.Fatalf("every Learning call carries the reader: %v", l.learners)
		}
	}
}

func TestTrackShowsProgressAndContinues(t *testing.T) {
	screen := getAs(t, &fakeLearning{}, reader, ScreenTrack, map[string]string{ParamTrackID: "series"})
	header := screen.GetWidgets()[0].GetHeader()
	if !strings.HasSuffix(header.GetSubtitle(), "· 1 of 2 read") {
		t.Fatalf("subtitle = %q", header.GetSubtitle())
	}
	if a := header.GetAction(); a.GetLabel() != "Continue: Lag" || a.GetAction().GetOpenScreen().GetParams()[ParamDeckID] != "r2" {
		t.Fatalf("continue = %+v", a)
	}
	steps := screen.GetWidgets()[1].GetStepList().GetSteps()
	if !steps[0].GetReadState().GetRead() || !steps[1].GetReadState().GetInProgress() {
		t.Fatalf("steps = %+v", steps)
	}
}

func TestDeckResumesWhereTheReaderLeftOff(t *testing.T) {
	reader := func(learner string) *pb.DeckReaderWidget {
		return getAs(t, &fakeLearning{}, learner, ScreenDeck, map[string]string{ParamDeckID: "r2"}).GetWidgets()[0].GetDeckReader()
	}
	if got := reader("0b8f6c1e-5a2d-4f7b-9c3e-2d1a6b8e4f90").GetStartIndex(); got != 1 {
		t.Fatalf("start index = %d", got)
	}
	if got := reader("").GetStartIndex(); got != 0 {
		t.Fatalf("no reader: start at card 1, got %d", got)
	}
}

func TestScreensWithoutAReaderOrWithLearningDown(t *testing.T) {
	for name, tc := range map[string]struct {
		learner string
		err     error
	}{
		"no reader":     {"", nil},
		"learning down": {reader, errors.New("unavailable")},
	} {
		l := &fakeLearning{err: tc.err}
		home := getAs(t, l, tc.learner, ScreenHome, nil)
		if got := ids(home); !equal(got, []string{"track:learn", "more"}) {
			t.Errorf("%s: widgets = %v", name, got)
		}
		if home.GetWidgets()[0].GetShelf().GetItems()[0].GetDeck().GetReadState() != nil {
			t.Errorf("%s: everything shows unread", name)
		}
		if tc.learner == "" && len(l.learners) != 0 {
			t.Errorf("%s: Learning is not asked", name)
		}
	}
}

func TestParseLearner(t *testing.T) {
	for in, want := range map[string]string{reader: reader, "": "", "short": "", "a b c d e f g h i j k": "", strings.Repeat("a", 65): ""} {
		if got := ParseLearner(in); got != want {
			t.Errorf("ParseLearner(%q) = %q", in, got)
		}
	}
}
