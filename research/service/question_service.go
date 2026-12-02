package service

import (
	"context"
	"time"

	"rel/research/domain"
	"rel/research/repository"
)

// RecordQuestionRequest is a reader's question about a card.
type RecordQuestionRequest struct {
	CardID      string
	CardVersion int
	DeckID      string
	TrackID     string
	Text        string
}

// QuestionService records readers' questions and lists them for creators.
type QuestionService struct {
	repo  repository.BaseQuestionRepository
	now   func() time.Time
	newID func() string
}

func NewQuestionService(repo repository.BaseQuestionRepository, now func() time.Time, newID func() string) *QuestionService {
	return &QuestionService{repo: repo, now: now, newID: newID}
}

// RecordQuestion validates and stores a question. Input errors wrap
// domain.ErrInvalid.
func (s *QuestionService) RecordQuestion(ctx context.Context, req *RecordQuestionRequest) (*domain.Question, error) {
	q := &domain.Question{
		ID: s.newID(), CardID: req.CardID, CardVersion: req.CardVersion,
		DeckID: req.DeckID, TrackID: req.TrackID, Text: req.Text, CreatedAt: s.now().Unix(),
	}
	if err := q.Validate(); err != nil {
		return nil, err
	}
	if err := s.repo.Create(ctx, q); err != nil {
		return nil, err
	}
	return q, nil
}

// ListQuestions returns questions newest first, optionally for one deck.
func (s *QuestionService) ListQuestions(ctx context.Context, deckID string) ([]*domain.Question, error) {
	return s.repo.List(ctx, deckID)
}
