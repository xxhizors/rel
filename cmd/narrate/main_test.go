package main

import "testing"

func TestDurationMs(t *testing.T) {
	got, err := DurationMs("File type ID:   m4af\nData format:     1 ch,  22050 Hz, aac\nestimated duration: 2.275601 sec\n")
	if err != nil || got != 2276 {
		t.Fatalf("DurationMs = %d, %v; want 2276", got, err)
	}
	if _, err := DurationMs("no duration here"); err == nil {
		t.Error("missing duration must be an error")
	}
}

func TestVoiceName(t *testing.T) {
	if got := VoiceName("Samantha"); got != "macos-say:Samantha" {
		t.Errorf("VoiceName = %q", got)
	}
}
