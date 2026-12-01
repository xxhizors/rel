package handler

import (
	"context"
	"fmt"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	pb "rel/contracts/gen/go/rel/research/v1"
	"rel/research/domain"
	"rel/research/service"
)

type fakeQuestions struct{ err error }

func (f fakeQuestions) RecordQuestion(_ context.Context, req *service.RecordQuestionRequest) (*domain.Question, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &domain.Question{ID: "q1", CardID: req.CardID, CardVersion: req.CardVersion, DeckID: req.DeckID, Text: req.Text}, nil
}
func (f fakeQuestions) ListQuestions(context.Context, string) ([]*domain.Question, error) {
	return []*domain.Question{{ID: "q1"}}, f.err
}

func TestRecordQuestionStatusCodes(t *testing.T) {
	res, err := NewResearchHandler(fakeQuestions{}).RecordQuestion(context.Background(), &pb.RecordQuestionRequest{CardId: "c1", CardVersion: 2, DeckId: "d1", Text: "Why?"})
	if err != nil || res.GetQuestion().GetCardVersion() != 2 {
		t.Fatalf("res = %v, err = %v", res, err)
	}
	_, err = NewResearchHandler(fakeQuestions{err: fmt.Errorf("%w: empty", domain.ErrInvalid)}).RecordQuestion(context.Background(), &pb.RecordQuestionRequest{})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %v", status.Code(err))
	}
	_, err = NewResearchHandler(fakeQuestions{err: fmt.Errorf("mongo down")}).ListQuestions(context.Background(), &pb.ListQuestionsRequest{})
	if status.Code(err) != codes.Internal || status.Convert(err).Message() == "mongo down" {
		t.Fatalf("storage errors are Internal and not leaked: %v", err)
	}
}
