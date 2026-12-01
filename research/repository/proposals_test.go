package repository

import (
	"path/filepath"
	"testing"
)

// Every proposal kept in the repository must load and be ready to apply once
// accepted, so a typo is caught before anyone runs relify.
func TestCommittedProposalsAreValid(t *testing.T) {
	files, _ := filepath.Glob("../proposals/*.yaml")
	if len(files) == 0 {
		t.Fatal("no proposals found")
	}
	for _, f := range files {
		p, err := LoadProposalFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if err := p.AcceptAll().ValidateApply(); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
}
