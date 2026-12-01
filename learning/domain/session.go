package domain

import (
	"errors"
	"fmt"
	"maps"
)

// DeckSession is one learner reading one pinned deck version. It keeps the
// deck's card order as it was when the session started, so later deck versions
// never change a session in progress. A finished session is never changed;
// reading the deck again starts a new session.
//
// All functions that change a session return a new session; the input is
// never modified.
type DeckSession struct {
	ID          string   `json:"id" bson:"id"`
	LearnerID   string   `json:"learnerId" bson:"learnerId"`
	DeckID      string   `json:"deckId" bson:"deckId"`
	DeckVersion int      `json:"deckVersion" bson:"deckVersion"`
	CardIDs     []string `json:"cardIds" bson:"cardIds"`
	// Position is the index in CardIDs of the card the learner is on.
	Position int `json:"position" bson:"position"`
	// Completed holds the ids of completed cards.
	Completed map[string]bool `json:"completed" bson:"completed"`
	// TimeOnCard is seconds spent on each card, across visits.
	TimeOnCard   map[string]int64 `json:"timeOnCard" bson:"timeOnCard"`
	StartedAt    int64            `json:"startedAt" bson:"startedAt"`
	LastActiveAt int64            `json:"lastActiveAt" bson:"lastActiveAt"`
	FinishedAt   int64            `json:"finishedAt,omitempty" bson:"finishedAt,omitempty"`
}

// StartSession begins a session on the first card of a deck version.
func StartSession(id, learnerID, deckID string, deckVersion int, cardIDs []string, now int64) (*DeckSession, error) {
	s := &DeckSession{
		ID:           id,
		LearnerID:    learnerID,
		DeckID:       deckID,
		DeckVersion:  deckVersion,
		CardIDs:      append([]string(nil), cardIDs...),
		Completed:    map[string]bool{},
		TimeOnCard:   map[string]int64{},
		StartedAt:    now,
		LastActiveAt: now,
	}
	if err := s.Validate(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *DeckSession) Validate() error {
	if s.ID == "" {
		return errors.New("deck session: id is required")
	}
	if s.LearnerID == "" {
		return fmt.Errorf("deck session %s: learner id is required", s.ID)
	}
	if s.DeckID == "" {
		return fmt.Errorf("deck session %s: deck id is required", s.ID)
	}
	if s.DeckVersion < 1 {
		return fmt.Errorf("deck session %s: deck version must be >= 1", s.ID)
	}
	if len(s.CardIDs) == 0 {
		return fmt.Errorf("deck session %s: at least one card is required", s.ID)
	}
	seen := make(map[string]bool, len(s.CardIDs))
	for _, id := range s.CardIDs {
		if id == "" {
			return fmt.Errorf("deck session %s: card id is required", s.ID)
		}
		if seen[id] {
			return fmt.Errorf("deck session %s: card %s appears more than once", s.ID, id)
		}
		seen[id] = true
	}
	if s.Position < 0 || s.Position >= len(s.CardIDs) {
		return fmt.Errorf("deck session %s: position %d is out of range", s.ID, s.Position)
	}
	if s.StartedAt == 0 {
		return fmt.Errorf("deck session %s: start time is required", s.ID)
	}
	return nil
}

func (s *DeckSession) IsFinished() bool { return s.FinishedAt != 0 }

func (s *DeckSession) isLastCard() bool { return s.Position == len(s.CardIDs)-1 }

// CurrentCardID is the card the learner is on.
func (s *DeckSession) CurrentCardID() string { return s.CardIDs[s.Position] }

// CompletedCount is how many of the deck's cards are completed.
func (s *DeckSession) CompletedCount() int {
	n := 0
	for _, id := range s.CardIDs {
		if s.Completed[id] {
			n++
		}
	}
	return n
}

// MoveForward completes the current card and moves to the next one. It is the
// only way, besides Finish, to complete a card. secondsOnCard is the time spent
// on the current card during this visit.
func MoveForward(s *DeckSession, secondsOnCard, now int64) (*DeckSession, error) {
	if err := checkActive(s, secondsOnCard); err != nil {
		return nil, err
	}
	if s.isLastCard() {
		return nil, fmt.Errorf("deck session %s: on the last card, use Finish deck", s.ID)
	}
	next := withTime(s, secondsOnCard, now)
	next.Completed[s.CurrentCardID()] = true
	next.Position++
	return next, nil
}

// Finish completes the last card and the deck. It is only allowed from the last
// card.
func Finish(s *DeckSession, secondsOnCard, now int64) (*DeckSession, error) {
	if err := checkActive(s, secondsOnCard); err != nil {
		return nil, err
	}
	if !s.isLastCard() {
		return nil, fmt.Errorf("deck session %s: Finish deck is only available on the last card", s.ID)
	}
	next := withTime(s, secondsOnCard, now)
	next.Completed[s.CurrentCardID()] = true
	next.FinishedAt = now
	return next, nil
}

// JumpTo moves to any card without completing anything: jumping ahead does not
// complete skipped cards, and going back never undoes completion.
func JumpTo(s *DeckSession, position int, secondsOnCard, now int64) (*DeckSession, error) {
	if err := checkActive(s, secondsOnCard); err != nil {
		return nil, err
	}
	if position < 0 || position >= len(s.CardIDs) {
		return nil, fmt.Errorf("deck session %s: position %d is out of range", s.ID, position)
	}
	next := withTime(s, secondsOnCard, now)
	next.Position = position
	return next, nil
}

func checkActive(s *DeckSession, secondsOnCard int64) error {
	if s == nil {
		return fmt.Errorf("deck session is required")
	}
	if s.IsFinished() {
		return fmt.Errorf("deck session %s is finished", s.ID)
	}
	if secondsOnCard < 0 {
		return fmt.Errorf("deck session %s: time on card cannot be negative", s.ID)
	}
	return nil
}

// withTime returns a new copy of s with its slices and maps cloned, time added
// to the current card, and the activity time updated. s is not modified.
func withTime(s *DeckSession, secondsOnCard, now int64) *DeckSession {
	c := *s
	next := &c
	next.CardIDs = append([]string(nil), s.CardIDs...)
	next.Completed = maps.Clone(s.Completed)
	if next.Completed == nil {
		next.Completed = map[string]bool{}
	}
	next.TimeOnCard = maps.Clone(s.TimeOnCard)
	if next.TimeOnCard == nil {
		next.TimeOnCard = map[string]int64{}
	}
	next.TimeOnCard[s.CurrentCardID()] += secondsOnCard
	next.LastActiveAt = now
	return next
}
