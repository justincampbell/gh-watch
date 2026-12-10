package events

import "time"

// EventType identifies the kind of state change detected.
type EventType string

const (
	AnyEvent                EventType = "any"
	InitialState            EventType = "initial-state"
	CIAllPassed             EventType = "ci-passed"
	CIFailed                EventType = "ci-failed"
	ReviewSubmitted         EventType = "review-submitted"
	CommentAdded            EventType = "comment-added"
	MergeConflictChanged    EventType = "merge-conflict-changed"
	MergeQueueEntered       EventType = "merge-queue-entered"
	MergeQueueStatusChanged EventType = "merge-queue-status-changed"
	MergeQueueRemoved       EventType = "merge-queue-removed"
	PRMerged                EventType = "pr-merged"
	PRClosed                EventType = "pr-closed"
	NewCommit               EventType = "new-commit"
	BranchDeleted           EventType = "branch-deleted"
	TagCreated              EventType = "tag-created"
	IssueClosed             EventType = "issue-closed"
	IssueReopened           EventType = "issue-reopened"
	LabelAdded              EventType = "label-added"
	LabelRemoved            EventType = "label-removed"
	AssigneeChanged         EventType = "assignee-changed"
	IssueLinkedPR           EventType = "issue-linked-pr"
)

// Event represents a detected state change.
type Event struct {
	Timestamp time.Time              `json:"timestamp"`
	Event     EventType              `json:"event"`
	Summary   string                 `json:"summary"`
	Details   map[string]interface{} `json:"details"`
}
