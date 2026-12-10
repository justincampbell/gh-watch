package issue

import "time"

// State represents a snapshot of an issue's current state.
type State struct {
	Number      int
	Title       string
	URL         string
	Status      string // "open", "closed"
	StateReason string // "COMPLETED", "NOT_PLANNED", "DUPLICATE", "REOPENED", or ""

	Labels    []string
	Assignees []string
	Comments  []Comment

	// LinkedPRs are pull requests that reference or will close the issue.
	LinkedPRs []PullRequest

	// ClosedBy is what closed the issue, from its most recent closed event;
	// nil while open or when closed by hand.
	ClosedBy *Closer
}

type Comment struct {
	ID        string
	Author    string
	Body      string
	URL       string
	CreatedAt time.Time
}

type PullRequest struct {
	Number int
	Repo   string // owner/name
	Title  string
	URL    string
	State  string // "OPEN", "CLOSED", "MERGED"
}

// Closer is the pull request or commit that closed an issue.
type Closer struct {
	Type   string // "PullRequest" or "Commit"
	URL    string
	Number int    // pull request number; 0 for a commit
	Repo   string // owner/name, for a pull request
	SHA    string // commit SHA, for a commit
}
