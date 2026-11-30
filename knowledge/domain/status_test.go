package domain

import "testing"

func TestNextStatus(t *testing.T) {
	tests := []struct {
		name    string
		current VersionStatus
		action  VersionAction
		want    VersionStatus
		wantErr bool
	}{
		{"submit draft", StatusDraft, ActionSubmit, StatusInReview, false},
		{"approve in review", StatusInReview, ActionApprove, StatusPublished, false},
		{"reject in review returns to draft", StatusInReview, ActionReject, StatusDraft, false},
		{"cannot approve draft", StatusDraft, ActionApprove, StatusDraft, true},
		{"cannot reject draft", StatusDraft, ActionReject, StatusDraft, true},
		{"cannot resubmit in review", StatusInReview, ActionSubmit, StatusInReview, true},
		{"published is immutable: submit", StatusPublished, ActionSubmit, StatusPublished, true},
		{"published is immutable: reject", StatusPublished, ActionReject, StatusPublished, true},
		{"unknown action", StatusDraft, VersionAction("archive"), StatusDraft, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NextStatus(tt.current, tt.action)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
}
