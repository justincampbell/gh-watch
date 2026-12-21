package main

import "testing"

func TestParseIssueRef(t *testing.T) {
	want := issueRef{owner: "example-org", repo: "demo.repo_v2", number: 12}
	for _, input := range []string{
		"example-org/demo.repo_v2#12",
		"https://github.com/example-org/demo.repo_v2/issues/12#issuecomment-34",
	} {
		got, err := parseIssueRef(input)
		if err != nil || got == nil || *got != want {
			t.Errorf("parsing %q: got %+v, %v; want %+v", input, got, err, want)
		}
	}

	// Bare numbers are handled separately using -R or the current repository.
	for _, input := range []string{
		"12", "#12", "org#12", "/repo#12", "org/#12", "org/repo#",
		"org/repo#0", "org/repo#-1", "org/repo#abc", "org/repo#1#2",
		"org/repo/extra#12", "org/repo#1234567890123456789012",
	} {
		if _, err := parseIssueRef(input); err == nil {
			t.Errorf("unexpected repository-qualified issue: %q", input)
		}
	}
}
