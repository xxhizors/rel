package domain

import (
	"errors"
	"fmt"
)

// SubjectKind is the kind of content version under review.
type SubjectKind string

const (
	SubjectCard  SubjectKind = "card"
	SubjectDeck  SubjectKind = "deck"
	SubjectTrack SubjectKind = "track"
)

func (k SubjectKind) IsValid() bool {
	switch k {
	case SubjectCard, SubjectDeck, SubjectTrack:
		return true
	default:
		return false
	}
}

// VersionRef identifies one version of a card, deck or track held by the
// knowledge service. Review never holds the content itself.
type VersionRef struct {
	Kind    SubjectKind `json:"kind" bson:"kind"`
	ID      string      `json:"id" bson:"id"`
	Version int         `json:"version" bson:"version"`
}

func (r VersionRef) Validate() error {
	if !r.Kind.IsValid() {
		return fmt.Errorf("version ref: unknown kind %q", r.Kind)
	}
	if r.ID == "" {
		return fmt.Errorf("version ref: %s id is required", r.Kind)
	}
	if r.Version < 1 {
		return fmt.Errorf("version ref %s %s: version must be >= 1", r.Kind, r.ID)
	}
	return nil
}

// SubmissionStatus is where a submission is in review.
type SubmissionStatus string

const (
	StatusOpen     SubmissionStatus = "open"
	StatusApproved SubmissionStatus = "approved"
	StatusRejected SubmissionStatus = "rejected"
)

func (s SubmissionStatus) IsValid() bool {
	switch s {
	case StatusOpen, StatusApproved, StatusRejected:
		return true
	default:
		return false
	}
}

// Submission is what an author sends for review, approved or rejected as one
// unit:
//
//   - a card submission: one card version, edited on its own;
//   - a deck submission: one deck version plus every new or changed card
//     version it introduces (in NewCards);
//   - a track submission: one track version.
//
// Any submission may also carry the ids of relations it adds.
type Submission struct {
	ID          string           `json:"id" bson:"id"`
	Subject     VersionRef       `json:"subject" bson:"subject"`
	NewCards    []VersionRef     `json:"newCards,omitempty" bson:"newCards,omitempty"`
	RelationIDs []string         `json:"relationIds,omitempty" bson:"relationIds,omitempty"`
	AuthorID    string           `json:"authorId" bson:"authorId"`
	Status      SubmissionStatus `json:"status" bson:"status"`
	ReviewerID  string           `json:"reviewerId,omitempty" bson:"reviewerId,omitempty"`
	SubmittedAt int64            `json:"submittedAt" bson:"submittedAt"`
	DecidedAt   int64            `json:"decidedAt,omitempty" bson:"decidedAt,omitempty"`
}

func (s *Submission) Validate() error {
	if s.ID == "" {
		return errors.New("submission: id is required")
	}
	if err := s.Subject.Validate(); err != nil {
		return fmt.Errorf("submission %s: subject: %w", s.ID, err)
	}
	if len(s.NewCards) > 0 && s.Subject.Kind != SubjectDeck {
		return fmt.Errorf("submission %s: only a deck submission may include new cards", s.ID)
	}
	seenCards := make(map[string]bool, len(s.NewCards))
	for _, c := range s.NewCards {
		if err := c.Validate(); err != nil {
			return fmt.Errorf("submission %s: new card: %w", s.ID, err)
		}
		if c.Kind != SubjectCard {
			return fmt.Errorf("submission %s: new cards must be card versions, got %s", s.ID, c.Kind)
		}
		if seenCards[c.ID] {
			return fmt.Errorf("submission %s: card %s is included more than once", s.ID, c.ID)
		}
		seenCards[c.ID] = true
	}
	seenRelations := make(map[string]bool, len(s.RelationIDs))
	for _, id := range s.RelationIDs {
		if id == "" {
			return fmt.Errorf("submission %s: relation id is required", s.ID)
		}
		if seenRelations[id] {
			return fmt.Errorf("submission %s: relation %s is included more than once", s.ID, id)
		}
		seenRelations[id] = true
	}
	if s.AuthorID == "" {
		return fmt.Errorf("submission %s: author id is required", s.ID)
	}
	if !s.Status.IsValid() {
		return fmt.Errorf("submission %s: unknown status %q", s.ID, s.Status)
	}
	if s.Status != StatusOpen && (s.ReviewerID == "" || s.DecidedAt == 0) {
		return fmt.Errorf("submission %s: a decided submission needs a reviewer and a decision time", s.ID)
	}
	return nil
}

// Versions returns every content version this submission covers: the subject
// first, then any new cards.
func (s *Submission) Versions() []VersionRef {
	return append([]VersionRef{s.Subject}, s.NewCards...)
}

// Assign returns a new copy of the submission with reviewerID assigned; s
// itself is not modified. Only an open submission can be assigned, and only
// to a user with the reviewer role. The author may be assigned (self-review is
// allowed).
func Assign(s *Submission, reviewerID string, isReviewer bool) (*Submission, error) {
	if s == nil {
		return nil, fmt.Errorf("assign: submission is required")
	}
	if s.Status != StatusOpen {
		return nil, fmt.Errorf("submission %s is %s, not open", s.ID, s.Status)
	}
	if reviewerID == "" {
		return nil, fmt.Errorf("submission %s: reviewer id is required", s.ID)
	}
	if !isReviewer {
		return nil, fmt.Errorf("submission %s: user %s does not have the reviewer role", s.ID, reviewerID)
	}
	assigned := *s
	assigned.ReviewerID = reviewerID
	return &assigned, nil
}
