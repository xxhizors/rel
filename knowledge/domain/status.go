package domain

import "fmt"

// VersionStatus is where a card, deck or track version is in its journey from
// creation to publish. Only a Review decision moves a version to published.
//
//	draft --submit--> in_review --approve--> published
//	                  in_review --reject---> draft
type VersionStatus string

const (
	StatusDraft     VersionStatus = "draft"
	StatusInReview  VersionStatus = "in_review"
	StatusPublished VersionStatus = "published"
)

func (s VersionStatus) IsValid() bool {
	switch s {
	case StatusDraft, StatusInReview, StatusPublished:
		return true
	default:
		return false
	}
}

// VersionAction is something that happens to a version.
type VersionAction string

const (
	ActionSubmit  VersionAction = "submit"
	ActionApprove VersionAction = "approve"
	ActionReject  VersionAction = "reject"
)

// NextStatus returns the status a version moves to when action happens in
// status current, or an error if the move is not allowed. Published versions
// are immutable, so no action applies to them.
func NextStatus(current VersionStatus, action VersionAction) (VersionStatus, error) {
	switch {
	case current == StatusDraft && action == ActionSubmit:
		return StatusInReview, nil
	case current == StatusInReview && action == ActionApprove:
		return StatusPublished, nil
	case current == StatusInReview && action == ActionReject:
		return StatusDraft, nil
	default:
		return current, fmt.Errorf("cannot %s a version in status %q", action, current)
	}
}
