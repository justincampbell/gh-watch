package events

import (
	"reflect"
	"strings"
	"testing"

	"github.com/justincampbell/gh-watch/internal/issue"
)

func eventTypes(evts []Event) []EventType {
	out := make([]EventType, 0, len(evts))
	for _, e := range evts {
		out = append(out, e.Event)
	}
	return out
}

func TestDiffIssue_NilOld_Open(t *testing.T) {
	state := &issue.State{
		Number:    12,
		Title:     "Add feature",
		Status:    "open",
		Labels:    []string{"enhancement"},
		Assignees: []string{"alice"},
		Comments:  []issue.Comment{{ID: "c1"}, {ID: "c2"}},
	}
	evts := DiffIssue(nil, state)
	if got := eventTypes(evts); !reflect.DeepEqual(got, []EventType{InitialState}) {
		t.Fatalf("got %v", got)
	}
	e := evts[0]
	if e.Details["comments"] != 2 || e.Details["status"] != "open" {
		t.Errorf("unexpected details: %v", e.Details)
	}
	for _, want := range []string{"Issue #12: Add feature", "2 comments", "enhancement", "alice"} {
		if !strings.Contains(e.Summary, want) {
			t.Errorf("summary %q missing %q", e.Summary, want)
		}
	}
}

func TestDiffIssue_NilOld_AlreadyClosed(t *testing.T) {
	state := &issue.State{Number: 12, Status: "closed", StateReason: "COMPLETED"}
	evts := DiffIssue(nil, state)
	if got := eventTypes(evts); !reflect.DeepEqual(got, []EventType{InitialState, IssueClosed}) {
		t.Fatalf("got %v", got)
	}
	if evts[1].Details["preexisting"] != true {
		t.Errorf("expected preexisting, got %v", evts[1].Details)
	}
}

func TestDiffIssue_NoChange(t *testing.T) {
	s := &issue.State{
		Number:    1,
		Status:    "open",
		Labels:    []string{"bug"},
		Assignees: []string{"alice"},
		Comments:  []issue.Comment{{ID: "c1"}},
		LinkedPRs: []issue.PullRequest{{URL: "u1"}},
	}
	if evts := DiffIssue(s, s); len(evts) != 0 {
		t.Fatalf("expected no events, got %v", eventTypes(evts))
	}
}

func TestDiffIssue_ClosedByPR(t *testing.T) {
	old := &issue.State{Number: 12, Status: "open"}
	new := &issue.State{
		Number:      12,
		Status:      "closed",
		StateReason: "COMPLETED",
		ClosedBy: &issue.Closer{
			Type:   "PullRequest",
			URL:    "https://github.com/o/r/pull/13",
			Number: 13,
			Repo:   "o/r",
		},
	}
	evts := DiffIssue(old, new)
	if got := eventTypes(evts); !reflect.DeepEqual(got, []EventType{IssueClosed}) {
		t.Fatalf("got %v", got)
	}
	e := evts[0]
	if e.Details["closed_by_url"] != "https://github.com/o/r/pull/13" {
		t.Errorf("expected closed_by_url, got %v", e.Details)
	}
	if e.Details["state_reason"] != "COMPLETED" {
		t.Errorf("expected state_reason COMPLETED, got %v", e.Details["state_reason"])
	}
	if _, ok := e.Details["preexisting"]; ok {
		t.Error("preexisting should not be set on a live close")
	}
	if e.Summary != "Issue #12 was closed as completed by o/r#13" {
		t.Errorf("unexpected summary %q", e.Summary)
	}
}

func TestDiffIssue_ClosedNotPlanned(t *testing.T) {
	old := &issue.State{Number: 12, Status: "open"}
	new := &issue.State{Number: 12, Status: "closed", StateReason: "NOT_PLANNED"}
	evts := DiffIssue(old, new)
	if len(evts) != 1 || evts[0].Summary != "Issue #12 was closed as not planned" {
		t.Fatalf("got %+v", evts)
	}
}

func TestDiffIssue_Reopened(t *testing.T) {
	old := &issue.State{Number: 12, Status: "closed"}
	new := &issue.State{Number: 12, Status: "open"}
	if got := eventTypes(DiffIssue(old, new)); !reflect.DeepEqual(got, []EventType{IssueReopened}) {
		t.Fatalf("got %v", got)
	}
}

func TestDiffIssue_CommentAdded_ByID(t *testing.T) {
	// The oldest comment drops out of the fetched window as a new one arrives;
	// only the new one is reported.
	old := &issue.State{Comments: []issue.Comment{{ID: "c1"}, {ID: "c2"}}}
	new := &issue.State{Comments: []issue.Comment{
		{ID: "c2"},
		{ID: "c3", Author: "bob", Body: "done!", URL: "https://example/c3"},
	}}
	evts := DiffIssue(old, new)
	if got := eventTypes(evts); !reflect.DeepEqual(got, []EventType{CommentAdded}) {
		t.Fatalf("got %v", got)
	}
	if evts[0].Details["author"] != "bob" || evts[0].Details["url"] != "https://example/c3" {
		t.Errorf("unexpected details: %v", evts[0].Details)
	}
}

func TestDiffIssue_Labels(t *testing.T) {
	old := &issue.State{Labels: []string{"bug", "triage"}}
	new := &issue.State{Labels: []string{"bug", "accepted"}}
	evts := DiffIssue(old, new)
	if got := eventTypes(evts); !reflect.DeepEqual(got, []EventType{LabelAdded, LabelRemoved}) {
		t.Fatalf("got %v", got)
	}
	if evts[0].Details["label"] != "accepted" || evts[1].Details["label"] != "triage" {
		t.Errorf("unexpected labels: %v / %v", evts[0].Details, evts[1].Details)
	}
}

func TestDiffIssue_Assignees(t *testing.T) {
	old := &issue.State{Assignees: []string{"alice"}}
	new := &issue.State{Assignees: []string{"bob"}}
	evts := DiffIssue(old, new)
	if got := eventTypes(evts); !reflect.DeepEqual(got, []EventType{AssigneeChanged}) {
		t.Fatalf("got %v", got)
	}
	d := evts[0].Details
	if !reflect.DeepEqual(d["added"], []string{"bob"}) || !reflect.DeepEqual(d["removed"], []string{"alice"}) {
		t.Errorf("unexpected details: %v", d)
	}
	if evts[0].Summary != "Assignees changed: +bob, -alice" {
		t.Errorf("unexpected summary %q", evts[0].Summary)
	}
}

func TestDiffIssue_LinkedPR(t *testing.T) {
	old := &issue.State{LinkedPRs: []issue.PullRequest{{URL: "u1", Number: 1}}}
	new := &issue.State{LinkedPRs: []issue.PullRequest{
		{URL: "u1", Number: 1},
		{URL: "u2", Number: 2, Repo: "o/r", Title: "Fix it", State: "OPEN"},
	}}
	evts := DiffIssue(old, new)
	if got := eventTypes(evts); !reflect.DeepEqual(got, []EventType{IssueLinkedPR}) {
		t.Fatalf("got %v", got)
	}
	if evts[0].Details["url"] != "u2" || evts[0].Summary != "Linked PR o/r#2: Fix it" {
		t.Errorf("unexpected event: %+v", evts[0])
	}
}

func TestDiffIssue_CloseReportedAfterOtherChanges(t *testing.T) {
	old := &issue.State{Number: 1, Status: "open"}
	new := &issue.State{
		Number:    1,
		Status:    "closed",
		Comments:  []issue.Comment{{ID: "c1"}},
		LinkedPRs: []issue.PullRequest{{URL: "u1"}},
	}
	got := eventTypes(DiffIssue(old, new))
	want := []EventType{CommentAdded, IssueLinkedPR, IssueClosed}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
