package domain

import (
	"errors"
	"strings"
	"testing"
)

func TestQuestionValidate(t *testing.T) {
	valid := func() *Question {
		return &Question{ID: "q1", CardID: "c1", CardVersion: 1, DeckID: "d1", Text: "Why are keys needed?"}
	}
	tests := []struct {
		name    string
		change  func(*Question)
		wantErr bool
	}{
		{"valid", func(*Question) {}, false},
		{"no track is fine", func(q *Question) { q.TrackID = "" }, false},
		{"empty text", func(q *Question) { q.Text = "   " }, true},
		{"too long", func(q *Question) { q.Text = strings.Repeat("é", MaxQuestionLength+1) }, true},
		{"exactly the limit, counted in characters", func(q *Question) { q.Text = strings.Repeat("é", MaxQuestionLength) }, false},
		{"no card", func(q *Question) { q.CardID = "" }, true},
		{"no card version", func(q *Question) { q.CardVersion = 0 }, true},
		{"no deck", func(q *Question) { q.DeckID = "" }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			q := valid()
			tt.change(q)
			err := q.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil && !errors.Is(err, ErrInvalid) {
				t.Fatal("input errors are marked invalid")
			}
		})
	}
}
