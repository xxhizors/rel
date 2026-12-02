package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"rel/research/domain"
)

type memQuestions struct{ saved []*domain.Question }

func (m *memQuestions) Create(_ context.Context, q *domain.Question) error {
	m.saved = append(m.saved, q)
	return nil
}
func (m *memQuestions) List(_ context.Context, deckID string) ([]*domain.Question, error) {
	var out []*domain.Question
	for _, q := range m.saved {
		if deckID == "" || q.DeckID == deckID {
			out = append(out, q)
		}
	}
	return out, nil
}

func TestRecordQuestion(t *testing.T) {
	repo := &memQuestions{}
	now := time.Unix(1_800_000_000, 0)
	s := NewQuestionService(repo, func() time.Time { return now }, func() string { return "q-1" })

	q, err := s.RecordQuestion(context.Background(), &RecordQuestionRequest{CardID: "c1", CardVersion: 2, DeckID: "d1", TrackID: "t1", Text: "  Why keys?  "})
	if err != nil {
		t.Fatal(err)
	}
	if q.ID != "q-1" || q.CreatedAt != now.Unix() || len(repo.saved) != 1 {
		t.Fatalf("question = %+v", q)
	}

	_, err = s.RecordQuestion(context.Background(), &RecordQuestionRequest{CardID: "c1", CardVersion: 2, DeckID: "d1", Text: ""})
	if !errors.Is(err, domain.ErrInvalid) || len(repo.saved) != 1 {
		t.Fatalf("an empty question is refused and not stored: %v", err)
	}

	list, _ := s.ListQuestions(context.Background(), "d1")
	if len(list) != 1 {
		t.Fatalf("list = %v", list)
	}
}
