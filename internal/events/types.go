// Package events turns successive snapshots of a watched resource into state-change events.
package events

import "time"

// EventType identifies the kind of state change detected.
type EventType string

// Event types a watch emits; AnyEvent matches every type in --exit-on.
const (
	AnyEvent                EventType = "any"
	InitialState            EventType = "initial-state"
	CIAllPassed             EventType = "ci-passed"
	CIFailed                EventType = "ci-failed"
	Check                   EventType = "check"
	ChecksSettled           EventType = "checks-settled"
	ReviewSubmitted         EventType = "review-submitted"
	CommentAdded            EventType = "comment-added"
	MergeConflictChanged    EventType = "merge-conflict-changed"
	MergeQueueEntered       EventType = "merge-queue-entered"
	MergeQueueStatusChanged EventType = "merge-queue-status-changed"
	MergeQueueRemoved       EventType = "merge-queue-removed"
	PRMerged                EventType = "pr-merged"
	PRClosed                EventType = "pr-closed"
	PRReopened              EventType = "pr-reopened"
	PRPushed                EventType = "pr-pushed"
	ReviewRequested         EventType = "review-requested"
	ReadyForReview          EventType = "ready-for-review"
	ConvertedToDraft        EventType = "converted-to-draft"
	Labeled                 EventType = "labeled"
	Unlabeled               EventType = "unlabeled"
	AutoMergeEnabled        EventType = "auto-merge-enabled"
	AutoMergeDisabled       EventType = "auto-merge-disabled"
	ReviewThreadResolved    EventType = "review-thread-resolved"
	NewCommit               EventType = "new-commit"
	BranchDeleted           EventType = "branch-deleted"
	TagCreated              EventType = "tag-created"
	ReleaseCreated          EventType = "release-created"
	ReleasePublished        EventType = "release-published"
	AssetUploaded           EventType = "asset-uploaded"
	AssetRemoved            EventType = "asset-removed"
	ReleaseBuildFailed      EventType = "release-build-failed"
	ReleaseReady            EventType = "release-ready"
	ReleaseIncomplete       EventType = "release-incomplete"
	Timeout                 EventType = "timeout"
	WatchError              EventType = "watch-error"
)

// Event represents a detected state change.
type Event struct {
	Timestamp time.Time `json:"timestamp"`
	// ID is the same for the same underlying fact across runs, so consumers can deduplicate.
	ID      string                 `json:"id"`
	Event   EventType              `json:"event"`
	Summary string                 `json:"summary"`
	Actor   string                 `json:"actor,omitempty"`
	Details map[string]interface{} `json:"details"`
}

// ExitCode is the exit code when e ends a watch: 1 for outcomes that did not end well, else 0.
func ExitCode(e Event) int {
	switch e.Event { //nolint:exhaustive // only failure events set a non-zero exit code; every other event exits 0
	case CIFailed, PRClosed, ReleaseBuildFailed, ReleaseIncomplete:
		return 1
	case ChecksSettled:
		if e.Details["outcome"] == "failed" {
			return 1
		}
	}
	return 0
}
