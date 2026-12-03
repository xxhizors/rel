package main

import "testing"

func TestReusable(t *testing.T) {
	for licence, want := range map[string]bool{
		"CC BY-SA 4.0":        true,
		"CC BY 2.0":           true,
		"CC0":                 true,
		"Public domain":       true,
		"PD-USGov":            true,
		"CC BY-NC-SA 2.0":     false,
		"CC BY-ND 4.0":        false,
		"Fair use":            false,
		"":                    false,
		"All rights reserved": false,
	} {
		if got := Reusable(licence); got != want {
			t.Errorf("Reusable(%q) = %v, want %v", licence, got, want)
		}
	}
}

func TestCreditFromCommonsHTML(t *testing.T) {
	artist := StripHTML(`<a href="//commons.wikimedia.org/wiki/User:X" title="User:X">Francesco   Paroni Sterbini</a>`)
	if got, want := Credit(artist, "CC BY 3.0"), "Francesco Paroni Sterbini, via Wikimedia Commons, CC BY 3.0"; got != want {
		t.Errorf("Credit = %q, want %q", got, want)
	}
	if got := Credit("", "CC0"); got != "Unknown author, via Wikimedia Commons, CC0" {
		t.Errorf("Credit without artist = %q", got)
	}
}
