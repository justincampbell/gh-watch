package hook

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	sha    = "0123456789abcdef0123456789abcdef01234567"
	agent  = "t7"
	origin = "git@github.com:acme/rocket.git"
)

var now = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

// fakeShell answers commands from a table and records the hc terminals started.
type fakeShell struct {
	answers map[string]string
	dirs    []string
	started [][]string
}

func (f *fakeShell) run(dir, name string, args ...string) (string, error) {
	f.dirs = append(f.dirs, dir)
	line := strings.Join(append([]string{name}, args...), " ")
	if name == "hc" && len(args) > 0 && args[0] == "run" {
		f.started = append(f.started, args)
		return "", nil
	}
	if out, ok := f.answers[line]; ok {
		return out, nil
	}
	return "", errors.New("unexpected: " + line)
}

func repoWithWorkflows(t *testing.T) string {
	t.Helper()
	top := t.TempDir()
	if err := os.MkdirAll(filepath.Join(top, ".github", "workflows"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(top, ".github", "workflows", "ci.yml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	return top
}

func handle(t *testing.T, shell *fakeShell, cwd, command string) string {
	t.Helper()
	in, err := json.Marshal(map[string]any{"cwd": cwd, "tool_input": map[string]string{"command": command}})
	if err != nil {
		t.Fatal(err)
	}
	h := Hook{Terminal: agent, Run: shell.run, Now: func() time.Time { return now }, StateDir: "/state"}
	var out bytes.Buffer
	if err := h.Handle(bytes.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	if out.Len() == 0 {
		return ""
	}
	var answer struct {
		HookSpecificOutput struct {
			HookEventName     string `json:"hookEventName"`
			AdditionalContext string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out.Bytes(), &answer); err != nil {
		t.Fatalf("answer %q: %v", out.String(), err)
	}
	if answer.HookSpecificOutput.HookEventName != "PostToolUse" {
		t.Errorf("hookEventName = %q", answer.HookSpecificOutput.HookEventName)
	}
	return answer.HookSpecificOutput.AdditionalContext
}

func pushedHead(top string) map[string]string {
	return map[string]string{
		"git rev-parse --show-toplevel":                                        top,
		"git rev-parse HEAD":                                                   sha,
		"git rev-parse @{push}":                                                sha,
		"git rev-parse --symbolic-full-name @{push}":                           "refs/remotes/origin/feat/x",
		"git remote get-url origin":                                            origin,
		"gh pr view feat/x --json url,state":                                   `{"url":"https://github.com/acme/rocket/pull/9","state":"CLOSED"}`,
		"hc ls --json --label watch=ci --label sha=" + sha + " --label for=t7": `{"terminals":[]}`,
	}
}

func watchArgs(started []string) []string {
	i := slices.Index(started, "--")
	return started[i+1:]
}

func TestPushWatchesTheCommitsCI(t *testing.T) {
	top := repoWithWorkflows(t)
	shell := &fakeShell{answers: pushedHead(top)}

	note := handle(t, shell, top, "git push")

	if len(shell.started) != 1 {
		t.Fatalf("started %d watches, want 1", len(shell.started))
	}
	want := []string{"gh", "watch", "commit", sha, "--timeout", "2h", "--verdict", "-R", "acme/rocket", "--format", "element", "--send", agent}
	if got := watchArgs(shell.started[0]); !slices.Equal(got, want) {
		t.Errorf("watch = %q\nwant      %q", got, want)
	}
	for _, label := range []string{"watch=ci", "sha=" + sha, "for=" + agent} {
		if !slices.Contains(shell.started[0], label) {
			t.Errorf("labels miss %s: %q", label, shell.started[0])
		}
	}
	if !strings.Contains(note, "CI for 0123456 on feat/x is being watched") {
		t.Errorf("note = %q", note)
	}
}

func TestPushRunsWhereTheCommandChangedDirectory(t *testing.T) {
	top := repoWithWorkflows(t)
	shell := &fakeShell{answers: pushedHead(top)}

	handle(t, shell, "/", "cd "+top+" && git push origin")

	if len(shell.started) != 1 {
		t.Fatalf("started %d watches, want 1", len(shell.started))
	}
	if shell.dirs[0] != top {
		t.Errorf("ran in %q, want %q", shell.dirs[0], top)
	}
}

func TestPushSkipsWhatAlreadyRunsOrIsNotPushed(t *testing.T) {
	top := repoWithWorkflows(t)
	tests := map[string]struct {
		command string
		change  func(map[string]string)
		noted   bool
	}{
		"deleting a branch": {command: "git push origin --delete feat/x"},
		"a watch of the commit runs": {command: "git push", change: func(a map[string]string) {
			a["hc ls --json --label watch=ci --label sha="+sha+" --label for=t7"] = `{"terminals":[{"id":"t9"}]}`
		}, noted: true},
		"the PR's watch reports its CI": {command: "git push", change: func(a map[string]string) {
			a["gh pr view feat/x --json url,state"] = `{"url":"https://github.com/acme/rocket/pull/9","state":"OPEN"}`
			a["hc ls --json --label watch=pr --label pr=acme/rocket/9 --label for=t7"] = `{"terminals":[{"id":"t9"}]}`
		}},
		"HEAD is not what was pushed": {command: "git push", change: func(a map[string]string) {
			a["git rev-parse @{push}"] = "fedcba"
		}},
		"a directory only a shell knows": {command: "cd $REPO && git push"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			answers := pushedHead(top)
			if tt.change != nil {
				tt.change(answers)
			}
			shell := &fakeShell{answers: answers}
			if note := handle(t, shell, top, tt.command); (note != "") != tt.noted {
				t.Errorf("note = %q, want one: %t", note, tt.noted)
			}
			if len(shell.started) != 0 {
				t.Errorf("started %q", shell.started)
			}
		})
	}
}

func TestTagPushWatchesTheRelease(t *testing.T) {
	top := repoWithWorkflows(t)
	shell := &fakeShell{answers: map[string]string{
		"git show-ref -q --verify refs/tags/v1.2.0": "",
		"git remote get-url origin":                 origin,
		"hc ls --json --label watch=release --label release=acme/rocket:v1.2.0 --label for=t7": `{"terminals":[]}`,
	}}

	note := handle(t, shell, top, "git push origin v1.2.0")

	if len(shell.started) != 1 {
		t.Fatalf("started %d watches, want 1", len(shell.started))
	}
	want := []string{"gh", "watch", "release", "v1.2.0", "-R", "acme/rocket", "--timeout", "3h", "--verdict", "--format", "element", "--send", agent}
	if got := watchArgs(shell.started[0]); !slices.Equal(got, want) {
		t.Errorf("watch = %q\nwant      %q", got, want)
	}
	if !strings.Contains(note, "Release v1.2.0 in acme/rocket is being watched") {
		t.Errorf("note = %q", note)
	}
}

func TestPRCreateWatchesThePR(t *testing.T) {
	shell := &fakeShell{answers: map[string]string{
		"gh pr view --json url,state":                                            `{"url":"https://github.com/acme/rocket/pull/12","state":"OPEN"}`,
		"hc ls --json --label watch=pr --label pr=acme/rocket/12 --label for=t7": `{"terminals":[]}`,
	}}

	note := handle(t, shell, "/repo", `gh pr create --title "x" --body "y"`)

	if len(shell.started) != 1 {
		t.Fatalf("started %d watches, want 1", len(shell.started))
	}
	got := watchArgs(shell.started[0])
	want := []string{"gh", "watch", "pr", "12", "-R", "acme/rocket", "--state", "/state/pr/acme_rocket_12.json", "--only"}
	if !slices.Equal(got[:len(want)], want) {
		t.Errorf("watch = %q\nwant prefix %q", got, want)
	}
	if !strings.Contains(got[len(want)], "pr-pushed:force") {
		t.Errorf("--only %q misses forced pushes", got[len(want)])
	}
	if !strings.Contains(note, "PR acme/rocket/12 is being watched") {
		t.Errorf("note = %q", note)
	}
}

func TestPRReadyNamesThePR(t *testing.T) {
	shell := &fakeShell{answers: map[string]string{
		"gh pr view 12 --json url,state":                                         `{"url":"https://github.com/acme/rocket/pull/12","state":"OPEN"}`,
		"hc ls --json --label watch=pr --label pr=acme/rocket/12 --label for=t7": `{"terminals":[{"id":"t8"}]}`,
	}}

	note := handle(t, shell, "/repo", "gh pr ready 12")

	if len(shell.started) != 0 {
		t.Errorf("started %q while a watch runs", shell.started)
	}
	if note == "" {
		t.Error("no note while the PR is watched")
	}
}

func TestMergeOfAReleasePRWatchesCIAndTheRelease(t *testing.T) {
	top := repoWithWorkflows(t)
	merged := map[string]any{
		"state": "MERGED", "url": "https://github.com/acme/rocket/pull/30", "headRefName": "release-please--branches--main",
		"mergedAt": now.Add(-time.Minute), "mergeCommit": map[string]string{"oid": sha},
	}
	view, err := json.Marshal(merged)
	if err != nil {
		t.Fatal(err)
	}
	shell := &fakeShell{answers: map[string]string{
		"gh pr view 30 -R acme/rocket --json state,url,headRefName,mergeCommit,mergedAt": string(view),
		"git rev-parse --show-toplevel":                                                                      top,
		"hc ls --json --label watch=ci --label sha=" + sha + " --label for=t7":                               `{"terminals":[]}`,
		"hc ls --json --label watch=release --label release=acme/rocket:--commit " + sha + " --label for=t7": `{"terminals":[]}`,
	}}

	note := handle(t, shell, top, "gh pr merge 30 --squash -R acme/rocket")

	if len(shell.started) != 2 {
		t.Fatalf("started %d watches, want CI and release", len(shell.started))
	}
	if got := watchArgs(shell.started[1]); !slices.Equal(got[:5], []string{"gh", "watch", "release", "--commit", sha}) {
		t.Errorf("release watch = %q", got)
	}
	if !strings.Contains(note, "Release --commit "+sha+" in acme/rocket is being watched") {
		t.Errorf("note = %q", note)
	}
}

func TestOldMergeIsNotWatched(t *testing.T) {
	top := repoWithWorkflows(t)
	view, err := json.Marshal(map[string]any{
		"state": "MERGED", "url": "https://github.com/acme/rocket/pull/30", "headRefName": "feat/x",
		"mergedAt": now.Add(-time.Hour), "mergeCommit": map[string]string{"oid": sha},
	})
	if err != nil {
		t.Fatal(err)
	}
	shell := &fakeShell{answers: map[string]string{
		"gh pr view --json state,url,headRefName,mergeCommit,mergedAt": string(view),
		"git rev-parse --show-toplevel":                                top,
	}}

	if note := handle(t, shell, top, "gh-merge"); note != "" || len(shell.started) != 0 {
		t.Errorf("note %q, started %q", note, shell.started)
	}
}

func TestOutsideHCNothingHappens(t *testing.T) {
	shell := &fakeShell{}
	h := Hook{Run: shell.run, Now: time.Now}
	var out bytes.Buffer
	if err := h.Handle(strings.NewReader(`{"tool_input":{"command":"git push"}}`), &out); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 || len(shell.dirs) != 0 {
		t.Errorf("answered %q after running %d commands", out.String(), len(shell.dirs))
	}
}
