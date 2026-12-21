package main

import "testing"

func TestResolvePR(t *testing.T) {
	t.Setenv("GH_HOST", "enterprise.example")
	for _, tt := range []struct {
		arg, repo string
		want      prRef
	}{
		{"https://github.com/example-org/demo.repo/pull/42", "", prRef{"github.com", "example-org", "demo.repo", 42}},
		{"https://github.com/o/r/pull/23/?q=1#discussion_r123", "other/repo", prRef{"github.com", "o", "r", 23}},
		{"owner/repo#1424", "", prRef{"", "owner", "repo", 1424}},
		{"owner/repo#12", "other/repo", prRef{"", "owner", "repo", 12}},
		{"42", "other/repo", prRef{"", "other", "repo", 42}},
	} {
		t.Run(tt.arg, func(t *testing.T) {
			got, err := resolvePR([]string{tt.arg}, tt.repo)
			if err != nil || got != tt.want {
				t.Fatalf("got %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestResolvePRInvalid(t *testing.T) {
	for _, arg := range []string{
		"https://github.com/o/r/issues/42",
		"https://github.com/o/r/pull/bad",
		"https://github.com/o/r/pull/42/files",
		"https://example.org/o/r/pull/42",
		"o/r#", "/r#1", "o/#2", "o/r/x#3", "o/r#0", "o/r#-1", "o/r with spaces#4", "bad",
	} {
		if _, err := resolvePR([]string{arg}, "github.com/other/repo"); err == nil {
			t.Errorf("expected error for %q", arg)
		}
	}
}
