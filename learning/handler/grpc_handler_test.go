package handler

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "rel/contracts/gen/go/rel/learning/v1"
	"rel/learning/domain"
	"rel/learning/service"
)

type memSessions struct{ all []*domain.DeckSession }

func (m *memSessions) Save(_ context.Context, s *domain.DeckSession) error {
	for i, x := range m.all {
		if x.ID == s.ID {
			m.all[i] = s
			return nil
		}
	}
	m.all = append(m.all, s)
	return nil
}

func (m *memSessions) List(_ context.Context, learner string, _ []string) ([]*domain.DeckSession, error) {
	var out []*domain.DeckSession
	for _, s := range m.all {
		if s.LearnerID == learner {
			out = append(out, s)
		}
	}
	return out, nil
}

func TestHandlerUsesTheCallerAsLearner(t *testing.T) {
	h := NewLearningHandler(service.NewProgressService(&memSessions{}, time.Now, func() string { return "s1" }))
	ctx := metadata.NewIncomingContext(context.Background(), metadata.Pairs(LearnerHeader, "l1"))
	res, err := h.RecordProgress(ctx, &pb.RecordProgressRequest{DeckId: "d1", DeckVersion: 1, CardIds: []string{"c1", "c2"}, CardId: "c2"})
	if err != nil {
		t.Fatal(err)
	}
	if st := res.GetState(); !st.GetOpen() || st.GetPosition() != 1 || st.GetCardsTotal() != 2 {
		t.Fatalf("state = %+v", st)
	}
	other, _ := h.GetDeckStates(context.Background(), &pb.GetDeckStatesRequest{DeckIds: []string{"d1"}})
	if other.GetStates()[0].GetOpen() {
		t.Fatal("without a learner, nothing is started")
	}
	_, err = h.RecordProgress(context.Background(), &pb.RecordProgressRequest{DeckId: "d1", DeckVersion: 1, CardIds: []string{"c1"}, CardId: "c1"})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("no learner: %v", err)
	}
}
