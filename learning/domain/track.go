package domain

import (
	"errors"
	"fmt"
)

// TrackEnrollment records that a learner is following a track. Progress is not
// stored here; it is computed from the learner's finished deck sessions.
type TrackEnrollment struct {
	LearnerID  string `json:"learnerId" bson:"learnerId"`
	TrackID    string `json:"trackId" bson:"trackId"`
	EnrolledAt int64  `json:"enrolledAt" bson:"enrolledAt"`
}

func (e *TrackEnrollment) Validate() error {
	if e.LearnerID == "" {
		return errors.New("track enrollment: learner id is required")
	}
	if e.TrackID == "" {
		return fmt.Errorf("track enrollment: track id is required (learner %s)", e.LearnerID)
	}
	if e.EnrolledAt == 0 {
		return fmt.Errorf("track enrollment %s/%s: enrolment time is required", e.LearnerID, e.TrackID)
	}
	return nil
}

// TrackProgress is a learner's progress on one track.
type TrackProgress struct {
	TrackID       string `json:"trackId"`
	DecksFinished int    `json:"decksFinished"`
	DecksTotal    int    `json:"decksTotal"`
	// DecksStarted counts decks opened: read or in progress.
	DecksStarted int `json:"decksStarted"`
	// NextDeckID is the first deck in track order the learner has not
	// finished, or empty when the track is complete.
	NextDeckID string `json:"nextDeckId,omitempty"`
}

func (p *TrackProgress) IsComplete() bool {
	return p.DecksTotal > 0 && p.DecksFinished == p.DecksTotal
}

// ComputeTrackProgress counts how many of the track's decks the learner has
// finished (any version of the deck counts) and opened. The formula is decks
// finished / decks in the track; weighting by cards is deferred.
func ComputeTrackProgress(trackID string, trackDeckIDs []string, finishedDeckIDs, startedDeckIDs map[string]bool) *TrackProgress {
	p := &TrackProgress{TrackID: trackID, DecksTotal: len(trackDeckIDs)}
	for _, id := range trackDeckIDs {
		if startedDeckIDs[id] || finishedDeckIDs[id] {
			p.DecksStarted++
		}
		if finishedDeckIDs[id] {
			p.DecksFinished++
		} else if p.NextDeckID == "" {
			p.NextDeckID = id
		}
	}
	return p
}
