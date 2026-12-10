package events

import (
	"fmt"
	"strings"
	"time"

	"github.com/justincampbell/gh-watch/internal/issue"
)

// DiffIssue compares old and new issue states and returns detected events.
// If old is nil, this is the initial fetch: it reports initial-state, followed by
// issue-closed (with "preexisting": true) when the issue is already closed, so
// --exit-on issue-closed fires immediately.
func DiffIssue(old, new *issue.State) []Event {
	now := time.Now()

	if old == nil {
		out := []Event{issueInitialStateEvent(new, now)}
		if new.Status == "closed" {
			out = append(out, issueClosedEvent(new, now, true))
		}
		return out
	}

	var out []Event

	// Comments, keyed by ID so the event survives the oldest comment falling
	// out of the fetched window.
	oldComments := make(map[string]bool, len(old.Comments))
	for _, c := range old.Comments {
		oldComments[c.ID] = true
	}
	for _, c := range new.Comments {
		if oldComments[c.ID] {
			continue
		}
		out = append(out, Event{
			Timestamp: now,
			Event:     CommentAdded,
			Summary:   fmt.Sprintf("Comment from %s: %s", c.Author, truncate(c.Body, 80)),
			Details: map[string]interface{}{
				"author": c.Author,
				"body":   truncate(c.Body, 200),
				"url":    c.URL,
			},
		})
	}

	// Labels
	added, removed := setDiff(old.Labels, new.Labels)
	for _, l := range added {
		out = append(out, Event{
			Timestamp: now,
			Event:     LabelAdded,
			Summary:   fmt.Sprintf("Label added: %s", l),
			Details:   map[string]interface{}{"label": l, "labels": nonNil(new.Labels)},
		})
	}
	for _, l := range removed {
		out = append(out, Event{
			Timestamp: now,
			Event:     LabelRemoved,
			Summary:   fmt.Sprintf("Label removed: %s", l),
			Details:   map[string]interface{}{"label": l, "labels": nonNil(new.Labels)},
		})
	}

	// Assignees
	added, removed = setDiff(old.Assignees, new.Assignees)
	if len(added) > 0 || len(removed) > 0 {
		var parts []string
		if len(added) > 0 {
			parts = append(parts, "+"+strings.Join(added, ", +"))
		}
		if len(removed) > 0 {
			parts = append(parts, "-"+strings.Join(removed, ", -"))
		}
		out = append(out, Event{
			Timestamp: now,
			Event:     AssigneeChanged,
			Summary:   fmt.Sprintf("Assignees changed: %s", strings.Join(parts, ", ")),
			Details: map[string]interface{}{
				"added":     nonNil(added),
				"removed":   nonNil(removed),
				"assignees": nonNil(new.Assignees),
			},
		})
	}

	// Linked pull requests
	oldPRs := make(map[string]bool, len(old.LinkedPRs))
	for _, p := range old.LinkedPRs {
		oldPRs[p.URL] = true
	}
	for _, p := range new.LinkedPRs {
		if oldPRs[p.URL] {
			continue
		}
		out = append(out, Event{
			Timestamp: now,
			Event:     IssueLinkedPR,
			Summary:   fmt.Sprintf("Linked PR %s#%d: %s", p.Repo, p.Number, p.Title),
			Details: map[string]interface{}{
				"number": p.Number,
				"repo":   p.Repo,
				"title":  p.Title,
				"url":    p.URL,
				"state":  p.State,
			},
		})
	}

	// State changes last, so a closing comment or PR is reported before the close.
	switch {
	case old.Status != "closed" && new.Status == "closed":
		out = append(out, issueClosedEvent(new, now, false))
	case old.Status == "closed" && new.Status != "closed":
		out = append(out, Event{
			Timestamp: now,
			Event:     IssueReopened,
			Summary:   fmt.Sprintf("Issue #%d was reopened", new.Number),
			Details:   map[string]interface{}{"number": new.Number, "url": new.URL},
		})
	}

	return out
}

func issueClosedEvent(state *issue.State, now time.Time, preexisting bool) Event {
	reason := strings.ToLower(strings.ReplaceAll(state.StateReason, "_", " "))
	summary := fmt.Sprintf("Issue #%d was closed", state.Number)
	if reason != "" {
		summary += " as " + reason
	}

	details := map[string]interface{}{
		"number":       state.Number,
		"url":          state.URL,
		"state_reason": state.StateReason,
	}
	if c := state.ClosedBy; c != nil {
		details["closed_by_type"] = c.Type
		details["closed_by_url"] = c.URL
		switch c.Type {
		case "PullRequest":
			details["closed_by_number"] = c.Number
			details["closed_by_repo"] = c.Repo
			summary += fmt.Sprintf(" by %s#%d", c.Repo, c.Number)
		case "Commit":
			details["closed_by_sha"] = c.SHA
			summary += " by commit " + shortSHA(c.SHA)
		}
	}
	if preexisting {
		details["preexisting"] = true
	}

	return Event{
		Timestamp: now,
		Event:     IssueClosed,
		Summary:   summary,
		Details:   details,
	}
}

func issueInitialStateEvent(state *issue.State, now time.Time) Event {
	var parts []string
	parts = append(parts, state.Status)
	if len(state.Comments) > 0 {
		parts = append(parts, fmt.Sprintf("%d comments", len(state.Comments)))
	}
	if len(state.Labels) > 0 {
		parts = append(parts, "labels: "+strings.Join(state.Labels, ", "))
	}
	if len(state.Assignees) > 0 {
		parts = append(parts, "assigned to "+strings.Join(state.Assignees, ", "))
	}
	if len(state.LinkedPRs) > 0 {
		parts = append(parts, fmt.Sprintf("%d linked PRs", len(state.LinkedPRs)))
	}

	linked := make([]string, 0, len(state.LinkedPRs))
	for _, p := range state.LinkedPRs {
		linked = append(linked, p.URL)
	}

	return Event{
		Timestamp: now,
		Event:     InitialState,
		Summary:   fmt.Sprintf("Issue #%d: %s — %s", state.Number, state.Title, strings.Join(parts, ", ")),
		Details: map[string]interface{}{
			"number":       state.Number,
			"title":        state.Title,
			"url":          state.URL,
			"status":       state.Status,
			"state_reason": state.StateReason,
			"labels":       nonNil(state.Labels),
			"assignees":    nonNil(state.Assignees),
			"comments":     len(state.Comments),
			"linked_prs":   linked,
		},
	}
}

// setDiff returns the elements of new not in old, and of old not in new,
// each in its original order.
func setDiff(old, new []string) (added, removed []string) {
	inOld := make(map[string]bool, len(old))
	for _, s := range old {
		inOld[s] = true
	}
	inNew := make(map[string]bool, len(new))
	for _, s := range new {
		inNew[s] = true
		if !inOld[s] {
			added = append(added, s)
		}
	}
	for _, s := range old {
		if !inNew[s] {
			removed = append(removed, s)
		}
	}
	return added, removed
}

// nonNil keeps empty lists as [] rather than null in JSON output.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
