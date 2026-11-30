package domain

// Domain events published by the review service. The knowledge service
// consumes them to publish versions and relations, or return them to draft.

// SubmissionApproved: every version and relation in the submission is approved
// and may be published together.
type SubmissionApproved struct {
	SubmissionID string       `json:"submissionId"`
	Versions     []VersionRef `json:"versions"`
	RelationIDs  []string     `json:"relationIds,omitempty"`
	ReviewerID   string       `json:"reviewerId"`
	SelfReviewed bool         `json:"selfReviewed"`
	DecidedAt    int64        `json:"decidedAt"`
}

// SubmissionRejected: the submission was rejected; its versions and relations
// go back to draft.
type SubmissionRejected struct {
	SubmissionID string       `json:"submissionId"`
	Versions     []VersionRef `json:"versions"`
	RelationIDs  []string     `json:"relationIds,omitempty"`
	ReviewerID   string       `json:"reviewerId"`
	Comment      string       `json:"comment"`
	DecidedAt    int64        `json:"decidedAt"`
}
