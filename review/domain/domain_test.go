package domain

import (
	"slices"
	"testing"
)

func openDeckSubmission() *Submission {
	return &Submission{
		ID:          "s1",
		Subject:     VersionRef{Kind: SubjectDeck, ID: "d1", Version: 2},
		NewCards:    []VersionRef{{Kind: SubjectCard, ID: "c1", Version: 1}},
		RelationIDs: []string{"r1"},
		AuthorID:    "author",
		Status:      StatusOpen,
		SubmittedAt: 100,
	}
}

func standard() *ReviewStandard {
	return &ReviewStandard{Version: 1, Items: []*ChecklistItem{
		{ID: "sources", Text: "Every claim has a primary source"},
		{ID: "no-teasers", Text: "No teasers, padding or cliffhangers"},
	}}
}

func allPassed() []*ChecklistResult {
	return []*ChecklistResult{{ItemID: "sources", Passed: true}, {ItemID: "no-teasers", Passed: true}}
}

func TestSubmissionValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*Submission)
		wantErr bool
	}{
		{"deck with new cards and relations", func(*Submission) {}, false},
		{"card submission", func(s *Submission) {
			s.Subject, s.NewCards = VersionRef{Kind: SubjectCard, ID: "c9", Version: 3}, nil
		}, false},
		{"track submission with relations", func(s *Submission) {
			s.Subject, s.NewCards = VersionRef{Kind: SubjectTrack, ID: "t1", Version: 1}, nil
		}, false},
		{"missing id", func(s *Submission) { s.ID = "" }, true},
		{"subject without version", func(s *Submission) { s.Subject.Version = 0 }, true},
		{"new cards on a card submission", func(s *Submission) { s.Subject = VersionRef{Kind: SubjectCard, ID: "c9", Version: 1} }, true},
		{"new cards on a track submission", func(s *Submission) { s.Subject = VersionRef{Kind: SubjectTrack, ID: "t1", Version: 1} }, true},
		{"new card that is a deck", func(s *Submission) { s.NewCards[0].Kind = SubjectDeck }, true},
		{"same card twice", func(s *Submission) { s.NewCards = append(s.NewCards, s.NewCards[0]) }, true},
		{"empty relation id", func(s *Submission) { s.RelationIDs = []string{""} }, true},
		{"same relation twice", func(s *Submission) { s.RelationIDs = []string{"r1", "r1"} }, true},
		{"missing author", func(s *Submission) { s.AuthorID = "" }, true},
		{"unknown status", func(s *Submission) { s.Status = "pending" }, true},
		{"decided without reviewer", func(s *Submission) { s.Status, s.DecidedAt = StatusApproved, 200 }, true},
		{"decided with reviewer and time", func(s *Submission) {
			s.Status, s.ReviewerID, s.DecidedAt = StatusRejected, "rev", 200
		}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openDeckSubmission()
			tt.mutate(s)
			if err := s.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestSubmissionVersions(t *testing.T) {
	s := openDeckSubmission()
	want := []VersionRef{s.Subject, s.NewCards[0]}
	if got := s.Versions(); !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestAssign(t *testing.T) {
	tests := []struct {
		name       string
		status     SubmissionStatus
		reviewer   string
		isReviewer bool
		wantErr    bool
	}{
		{"reviewer", StatusOpen, "rev", true, false},
		{"author may self-assign", StatusOpen, "author", true, false},
		{"not a reviewer", StatusOpen, "viewer", false, true},
		{"missing reviewer", StatusOpen, "", true, true},
		{"already decided", StatusApproved, "rev", true, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := openDeckSubmission()
			s.Status = tt.status
			got, err := Assign(s, tt.reviewer, tt.isReviewer)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if s.ReviewerID != "" {
				t.Fatal("Assign must not modify its input")
			}
			if err == nil && got.ReviewerID != tt.reviewer {
				t.Fatalf("reviewer = %q, want %q", got.ReviewerID, tt.reviewer)
			}
		})
	}
}

func TestDecide(t *testing.T) {
	approve := func() *DecideInput {
		return &DecideInput{ReviewerID: "rev", IsReviewer: true, Outcome: OutcomeApprove, Checklist: allPassed(), Now: 200}
	}
	tests := []struct {
		name       string
		submission func() *Submission
		input      func() *DecideInput
		wantErr    bool
		wantStatus SubmissionStatus
		wantSelf   bool
	}{
		{"approve", openDeckSubmission, approve, false, StatusApproved, false},
		{"self-approve is allowed and marked", openDeckSubmission, func() *DecideInput {
			in := approve()
			in.ReviewerID = "author"
			return in
		}, false, StatusApproved, true},
		{"reject with comment", openDeckSubmission, func() *DecideInput {
			in := approve()
			in.Outcome, in.Comment = OutcomeReject, "missing source for the latency figure"
			in.Checklist[0].Passed = false
			return in
		}, false, StatusRejected, false},
		{"reject without comment", openDeckSubmission, func() *DecideInput {
			in := approve()
			in.Outcome = OutcomeReject
			return in
		}, true, "", false},
		{"approve with a failed item", openDeckSubmission, func() *DecideInput {
			in := approve()
			in.Checklist[1].Passed = false
			return in
		}, true, "", false},
		{"not a reviewer", openDeckSubmission, func() *DecideInput {
			in := approve()
			in.IsReviewer = false
			return in
		}, true, "", false},
		{"assigned to someone else", func() *Submission {
			s := openDeckSubmission()
			s.ReviewerID = "other"
			return s
		}, approve, true, "", false},
		{"assigned reviewer decides", func() *Submission {
			s := openDeckSubmission()
			s.ReviewerID = "rev"
			return s
		}, approve, false, StatusApproved, false},
		{"already decided", func() *Submission {
			s := openDeckSubmission()
			s.Status, s.ReviewerID, s.DecidedAt = StatusApproved, "rev", 150
			return s
		}, approve, true, "", false},
		{"checklist item missing", openDeckSubmission, func() *DecideInput {
			in := approve()
			in.Checklist = in.Checklist[:1]
			return in
		}, true, "", false},
		{"checklist item not in standard", openDeckSubmission, func() *DecideInput {
			in := approve()
			in.Checklist = append(in.Checklist, &ChecklistResult{ItemID: "vibes", Passed: true})
			return in
		}, true, "", false},
		{"checklist item answered twice", openDeckSubmission, func() *DecideInput {
			in := approve()
			in.Checklist = append(in.Checklist, in.Checklist[0])
			return in
		}, true, "", false},
		{"missing checklist result", openDeckSubmission, func() *DecideInput {
			in := approve()
			in.Checklist = append(in.Checklist, nil)
			return in
		}, true, "", false},
		{"unknown outcome", openDeckSubmission, func() *DecideInput {
			in := approve()
			in.Outcome = "maybe"
			return in
		}, true, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.submission()
			before := *s
			d, got, err := Decide(s, standard(), tt.input())
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if s.Status != before.Status || s.ReviewerID != before.ReviewerID || s.DecidedAt != before.DecidedAt {
				t.Fatal("Decide must not modify its input")
			}
			if err != nil {
				if d != nil || got != nil {
					t.Fatal("on error Decide returns no decision and no submission")
				}
				return
			}
			if got.Status != tt.wantStatus {
				t.Fatalf("status = %q, want %q", got.Status, tt.wantStatus)
			}
			if d.SelfReviewed != tt.wantSelf {
				t.Fatalf("selfReviewed = %v, want %v", d.SelfReviewed, tt.wantSelf)
			}
			if d.StandardVersion != 1 || got.DecidedAt != 200 || got.ReviewerID != d.ReviewerID {
				t.Fatalf("decision not recorded on submission: %+v / %+v", d, got)
			}
			if err := got.Validate(); err != nil {
				t.Fatalf("decided submission is invalid: %v", err)
			}
		})
	}
}

func TestReviewStandardValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*ReviewStandard)
		wantErr bool
	}{
		{"valid", func(*ReviewStandard) {}, false},
		{"version zero", func(s *ReviewStandard) { s.Version = 0 }, true},
		{"no items", func(s *ReviewStandard) { s.Items = nil }, true},
		{"missing item", func(s *ReviewStandard) { s.Items[0] = nil }, true},
		{"blank text", func(s *ReviewStandard) { s.Items[0].Text = " " }, true},
		{"duplicate item", func(s *ReviewStandard) { s.Items[1].ID = s.Items[0].ID }, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := standard()
			tt.mutate(s)
			if err := s.Validate(); (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestAuditForDecision(t *testing.T) {
	tests := []struct {
		name       string
		decision   *Decision
		wantAction AuditAction
		wantNote   string
	}{
		{"approved", &Decision{SubmissionID: "s1", ReviewerID: "rev", Outcome: OutcomeApprove, DecidedAt: 5}, AuditApproved, ""},
		{"rejected", &Decision{SubmissionID: "s1", ReviewerID: "rev", Outcome: OutcomeReject, Comment: "no source", DecidedAt: 5}, AuditRejected, "no source"},
		{"self-approved", &Decision{SubmissionID: "s1", ReviewerID: "a", Outcome: OutcomeApprove, SelfReviewed: true, DecidedAt: 5}, AuditApproved, "self-reviewed"},
		{"self-rejected with comment", &Decision{SubmissionID: "s1", ReviewerID: "a", Outcome: OutcomeReject, SelfReviewed: true, Comment: "typo", DecidedAt: 5}, AuditRejected, "self-reviewed: typo"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := AuditForDecision(tt.decision)
			if e.Action != tt.wantAction || e.Note != tt.wantNote {
				t.Fatalf("got %+v, want action %q note %q", e, tt.wantAction, tt.wantNote)
			}
			if err := e.Validate(); err != nil {
				t.Fatalf("audit entry invalid: %v", err)
			}
		})
	}
}
