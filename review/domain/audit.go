package domain

import (
	"errors"
	"fmt"
)

// AuditAction is one step in a submission's history.
type AuditAction string

const (
	AuditSubmitted AuditAction = "submitted"
	AuditAssigned  AuditAction = "assigned"
	AuditApproved  AuditAction = "approved"
	AuditRejected  AuditAction = "rejected"
)

func (a AuditAction) IsValid() bool {
	switch a {
	case AuditSubmitted, AuditAssigned, AuditApproved, AuditRejected:
		return true
	default:
		return false
	}
}

// AuditEntry is one append-only record in the content audit trail: who did
// what to which submission, and when.
type AuditEntry struct {
	SubmissionID string      `json:"submissionId" bson:"submissionId"`
	Action       AuditAction `json:"action" bson:"action"`
	ActorID      string      `json:"actorId" bson:"actorId"`
	Note         string      `json:"note,omitempty" bson:"note,omitempty"`
	At           int64       `json:"at" bson:"at"`
}

func (e *AuditEntry) Validate() error {
	if e.SubmissionID == "" {
		return errors.New("audit entry: submission id is required")
	}
	if !e.Action.IsValid() {
		return fmt.Errorf("audit entry %s: unknown action %q", e.SubmissionID, e.Action)
	}
	if e.ActorID == "" {
		return fmt.Errorf("audit entry %s: actor id is required", e.SubmissionID)
	}
	if e.At == 0 {
		return fmt.Errorf("audit entry %s: time is required", e.SubmissionID)
	}
	return nil
}

// AuditForDecision returns the audit entry that records a decision.
func AuditForDecision(d *Decision) *AuditEntry {
	action := AuditApproved
	if d.Outcome == OutcomeReject {
		action = AuditRejected
	}
	note := d.Comment
	if d.SelfReviewed {
		note = "self-reviewed"
		if d.Comment != "" {
			note += ": " + d.Comment
		}
	}
	return &AuditEntry{SubmissionID: d.SubmissionID, Action: action, ActorID: d.ReviewerID, Note: note, At: d.DecidedAt}
}
