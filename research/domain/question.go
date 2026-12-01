package domain

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxQuestionLength is the longest question a reader can ask, in characters.
const MaxQuestionLength = 500

// Question is a reader's doubt about one card, asked while reading. REL does
// not answer it (the reader takes it to their own AI app); it is recorded so
// creators can see which ideas readers struggle with and improve the deck.
// No reader identity is stored until readers have accounts.
type Question struct {
	ID          string `json:"id" bson:"id"`
	CardID      string `json:"cardId" bson:"cardId"`
	CardVersion int    `json:"cardVersion" bson:"cardVersion"`
	// DeckID is the deck the card was read in; TrackID the track, if any.
	DeckID    string `json:"deckId" bson:"deckId"`
	TrackID   string `json:"trackId,omitempty" bson:"trackId,omitempty"`
	Text      string `json:"text" bson:"text"`
	CreatedAt int64  `json:"createdAt" bson:"createdAt"`
}

// ErrInvalid marks errors caused by bad input (as opposed to storage
// failures).
var ErrInvalid = errors.New("invalid")

func (q *Question) Validate() error {
	text := strings.TrimSpace(q.Text)
	switch {
	case q.ID == "":
		return fmt.Errorf("%w: question id is required", ErrInvalid)
	case q.CardID == "" || q.CardVersion < 1:
		return fmt.Errorf("%w: question %s needs the card and its version", ErrInvalid, q.ID)
	case q.DeckID == "":
		return fmt.Errorf("%w: question %s needs the deck it was asked in", ErrInvalid, q.ID)
	case text == "":
		return fmt.Errorf("%w: the question is empty", ErrInvalid)
	case utf8.RuneCountInString(text) > MaxQuestionLength:
		return fmt.Errorf("%w: a question can be at most %d characters", ErrInvalid, MaxQuestionLength)
	}
	return nil
}
