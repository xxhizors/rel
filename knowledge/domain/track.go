package domain

import (
	"errors"
	"fmt"
	"strings"
)

// Track is the identity of a named, ordered sequence of steps, each a deck or
// another track. Tracks nest: a series is a track of decks on one subject
// (Part 1, Part 2, ...); a learning path is a track of tracks and decks. Its
// content lives in track versions, which are reviewed like decks.
type Track struct {
	ID        string `json:"id" bson:"id"`
	AuthorID  string `json:"authorId" bson:"authorId"`
	CreatedAt int64  `json:"createdAt" bson:"createdAt"`
}

func (t *Track) Validate() error {
	if t.ID == "" {
		return errors.New("track: id is required")
	}
	if t.AuthorID == "" {
		return fmt.Errorf("track %s: author id is required", t.ID)
	}
	return nil
}

// StepKind is what a track step points at.
type StepKind string

const (
	StepDeck  StepKind = "deck"
	StepTrack StepKind = "track"
)

func (k StepKind) IsValid() bool { return k == StepDeck || k == StepTrack }

// TrackStep is one step of a track: a deck or a track, by id.
type TrackStep struct {
	Kind StepKind `json:"kind" bson:"kind"`
	ID   string   `json:"id" bson:"id"`
}

func DeckStep(id string) TrackStep    { return TrackStep{Kind: StepDeck, ID: id} }
func TrackStepOf(id string) TrackStep { return TrackStep{Kind: StepTrack, ID: id} }

// TrackVersion is one snapshot of a track: its title and its steps in order.
// Steps are referenced by id, not pinned: each deck and track version is
// itself reviewed, and learners always get the latest published version.
type TrackVersion struct {
	TrackID     string        `json:"trackId" bson:"trackId"`
	Version     int           `json:"version" bson:"version"`
	Status      VersionStatus `json:"status" bson:"status"`
	ContentHash string        `json:"contentHash,omitempty" bson:"contentHash,omitempty"`
	Title       string        `json:"title" bson:"title"`
	Steps       []TrackStep   `json:"steps" bson:"steps"`
	CreatedBy   string        `json:"createdBy" bson:"createdBy"`
	CreatedAt   int64         `json:"createdAt" bson:"createdAt"`
	PublishedAt int64         `json:"publishedAt,omitempty" bson:"publishedAt,omitempty"`
}

// ValidateDraft checks what every saved draft must satisfy: identity, a
// version >= 1, a known status, and well-formed steps that do not point at
// the track itself. The title and steps may be missing.
func (v *TrackVersion) ValidateDraft() error {
	if v.TrackID == "" {
		return errors.New("track version: track id is required")
	}
	if v.Version < 1 {
		return fmt.Errorf("track %s: version must be >= 1", v.TrackID)
	}
	if !v.Status.IsValid() {
		return fmt.Errorf("track %s v%d: unknown status %q", v.TrackID, v.Version, v.Status)
	}
	if v.Status != StatusDraft && v.ContentHash == "" {
		return fmt.Errorf("track %s v%d: a %s version needs a content hash", v.TrackID, v.Version, v.Status)
	}
	for i, s := range v.Steps {
		if !s.Kind.IsValid() || s.ID == "" {
			return fmt.Errorf("track %s v%d: step %d needs a kind (deck or track) and an id", v.TrackID, v.Version, i+1)
		}
		if s.Kind == StepTrack && s.ID == v.TrackID {
			return fmt.Errorf("track %s v%d: a track cannot contain itself", v.TrackID, v.Version)
		}
	}
	return nil
}

// Validate checks that the version is ready for review: everything
// ValidateDraft checks, plus a title, at least one step and no repeated step.
// Nested tracks, cycles and reading order are checked separately with
// ExpandTrack and ValidateTrackOrder, which need the published tracks.
func (v *TrackVersion) Validate() error {
	if err := v.ValidateDraft(); err != nil {
		return err
	}
	if strings.TrimSpace(v.Title) == "" {
		return fmt.Errorf("track %s v%d: title is required", v.TrackID, v.Version)
	}
	if len(v.Steps) == 0 {
		return fmt.Errorf("track %s v%d: at least one step is required", v.TrackID, v.Version)
	}
	seen := make(map[TrackStep]bool, len(v.Steps))
	for _, s := range v.Steps {
		if seen[s] {
			return fmt.Errorf("track %s v%d: %s %s appears more than once", v.TrackID, v.Version, s.Kind, s.ID)
		}
		seen[s] = true
	}
	return nil
}

// ExpandTrack flattens a track into its decks in reading order, following
// nested tracks depth first. stepsOf returns a nested track's steps (its
// latest published version) and false when it has none. It fails on a track
// that contains itself (directly or through other tracks), on a nested track
// with no published version, and on a deck reached twice.
func ExpandTrack(trackID string, steps []TrackStep, stepsOf func(trackID string) ([]TrackStep, bool)) ([]string, error) {
	var decks []string
	seenDeck := map[string]string{} // deck -> track it was reached through
	onPath := map[string]bool{trackID: true}
	var walk func(owner string, steps []TrackStep) error
	walk = func(owner string, steps []TrackStep) error {
		for _, s := range steps {
			switch s.Kind {
			case StepDeck:
				if via, ok := seenDeck[s.ID]; ok {
					return fmt.Errorf("deck %s appears more than once (in track %s and in track %s)", s.ID, via, owner)
				}
				seenDeck[s.ID] = owner
				decks = append(decks, s.ID)
			case StepTrack:
				if onPath[s.ID] {
					return fmt.Errorf("track %s contains itself through track %s", s.ID, owner)
				}
				nested, ok := stepsOf(s.ID)
				if !ok {
					return fmt.Errorf("track %s has no published version", s.ID)
				}
				onPath[s.ID] = true
				if err := walk(s.ID, nested); err != nil {
					return err
				}
				delete(onPath, s.ID)
			}
		}
		return nil
	}
	if err := walk(trackID, steps); err != nil {
		return nil, err
	}
	return decks, nil
}

// ValidateTrackOrder checks the reading order respects requires relations: if
// a deck in the track requires another deck in the track, the required deck
// comes first. Steps need no relation to the step before them; the order is
// the author's, checked in review.
func ValidateTrackOrder(decks []string, relations []*Relation) error {
	pos := make(map[string]int, len(decks))
	for i, id := range decks {
		pos[id] = i
	}
	for _, e := range readingOrderEdges(relations, NodeDeck) {
		from, okFrom := pos[e[0]]
		to, okTo := pos[e[1]]
		if okFrom && okTo && to > from {
			return fmt.Errorf("deck %s requires deck %s, so %s must come first in the track", e[0], e[1], e[1])
		}
	}
	return nil
}
