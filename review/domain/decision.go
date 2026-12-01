package domain

import (
	"fmt"
	"strings"
)

// Outcome is a reviewer's verdict on a submission.
type Outcome string

const (
	OutcomeApprove Outcome = "approve"
	OutcomeReject  Outcome = "reject"
)

func (o Outcome) IsValid() bool {
	return o == OutcomeApprove || o == OutcomeReject
}

// ChecklistResult is a reviewer's verdict on one checklist item.
type ChecklistResult struct {
	ItemID string `json:"itemId" bson:"itemId"`
	Passed bool   `json:"passed" bson:"passed"`
	Note   string `json:"note,omitempty" bson:"note,omitempty"`
}

// Decision is the recorded result of reviewing one submission.
type Decision struct {
	SubmissionID    string             `json:"submissionId" bson:"submissionId"`
	ReviewerID      string             `json:"reviewerId" bson:"reviewerId"`
	Outcome         Outcome            `json:"outcome" bson:"outcome"`
	StandardVersion int                `json:"standardVersion" bson:"standardVersion"`
	Checklist       []*ChecklistResult `json:"checklist" bson:"checklist"`
	Comment         string             `json:"comment,omitempty" bson:"comment,omitempty"`
	// SelfReviewed is true when the reviewer is also the author. Self-review
	// is allowed, and always recorded.
	SelfReviewed bool  `json:"selfReviewed" bson:"selfReviewed"`
	DecidedAt    int64 `json:"decidedAt" bson:"decidedAt"`
}

// DecideInput is everything a reviewer provides to decide a submission.
type DecideInput struct {
	ReviewerID string
	IsReviewer bool
	Outcome    Outcome
	Checklist  []*ChecklistResult
	Comment    string
	Now        int64
}

// Decide applies a reviewer's verdict to an open submission. It returns the
// decision and a new copy of the submission in its decided state; s itself is
// not modified. Rules:
//
//   - only a user with the reviewer role may decide;
//   - if the submission is assigned, only the assigned reviewer may decide;
//   - the checklist must cover every item of the standard exactly once;
//   - approving requires every item to pass;
//   - rejecting requires a comment explaining why;
//   - the author may review their own submission; it is marked self-reviewed.
func Decide(s *Submission, standard *ReviewStandard, in *DecideInput) (*Decision, *Submission, error) {
	if s == nil || standard == nil || in == nil {
		return nil, nil, fmt.Errorf("decide: submission, standard and input are required")
	}
	if s.Status != StatusOpen {
		return nil, nil, fmt.Errorf("submission %s is %s, not open", s.ID, s.Status)
	}
	if in.ReviewerID == "" {
		return nil, nil, fmt.Errorf("submission %s: reviewer id is required", s.ID)
	}
	if !in.IsReviewer {
		return nil, nil, fmt.Errorf("submission %s: user %s does not have the reviewer role", s.ID, in.ReviewerID)
	}
	if s.ReviewerID != "" && s.ReviewerID != in.ReviewerID {
		return nil, nil, fmt.Errorf("submission %s is assigned to %s", s.ID, s.ReviewerID)
	}
	if !in.Outcome.IsValid() {
		return nil, nil, fmt.Errorf("submission %s: unknown outcome %q", s.ID, in.Outcome)
	}
	if err := checkCoverage(standard, in.Checklist); err != nil {
		return nil, nil, fmt.Errorf("submission %s: %w", s.ID, err)
	}
	if in.Outcome == OutcomeApprove {
		for _, r := range in.Checklist {
			if !r.Passed {
				return nil, nil, fmt.Errorf("submission %s: cannot approve, checklist item %s did not pass", s.ID, r.ItemID)
			}
		}
	}
	if in.Outcome == OutcomeReject && strings.TrimSpace(in.Comment) == "" {
		return nil, nil, fmt.Errorf("submission %s: a rejection needs a comment", s.ID)
	}

	d := &Decision{
		SubmissionID:    s.ID,
		ReviewerID:      in.ReviewerID,
		Outcome:         in.Outcome,
		StandardVersion: standard.Version,
		Checklist:       in.Checklist,
		Comment:         in.Comment,
		SelfReviewed:    in.ReviewerID == s.AuthorID,
		DecidedAt:       in.Now,
	}
	decided := *s
	decided.ReviewerID = in.ReviewerID
	decided.DecidedAt = in.Now
	decided.Status = StatusApproved
	if in.Outcome == OutcomeReject {
		decided.Status = StatusRejected
	}
	return d, &decided, nil
}

// checkCoverage ensures results cover every item of the standard exactly once
// and nothing else.
func checkCoverage(standard *ReviewStandard, results []*ChecklistResult) error {
	want := make(map[string]bool, len(standard.Items))
	for _, it := range standard.Items {
		want[it.ID] = true
	}
	seen := make(map[string]bool, len(results))
	for i, r := range results {
		if r == nil {
			return fmt.Errorf("checklist result %d is missing", i)
		}
		if !want[r.ItemID] {
			return fmt.Errorf("checklist item %s is not in review standard v%d", r.ItemID, standard.Version)
		}
		if seen[r.ItemID] {
			return fmt.Errorf("checklist item %s is answered more than once", r.ItemID)
		}
		seen[r.ItemID] = true
	}
	for _, it := range standard.Items {
		if !seen[it.ID] {
			return fmt.Errorf("checklist item %s is not answered", it.ID)
		}
	}
	return nil
}
