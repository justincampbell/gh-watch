package issue

import (
	"fmt"
	"time"

	"github.com/cli/go-gh/v2/pkg/api"
)

// Fetcher retrieves issue state from GitHub.
type Fetcher interface {
	Fetch(owner, repo string, number int) (*State, error)
}

// GraphQLFetcher uses the GitHub GraphQL API via go-gh.
type GraphQLFetcher struct{}

func NewFetcher() Fetcher {
	return &GraphQLFetcher{}
}

type prNode struct {
	Number     int
	URL        string `json:"url"`
	Title      string
	State      string
	Repository struct {
		NameWithOwner string
	}
}

type graphQLResponse struct {
	Repository struct {
		Issue *struct {
			Number      int
			Title       string
			URL         string `json:"url"`
			State       string
			StateReason string
			Labels      struct {
				Nodes []struct{ Name string }
			}
			Assignees struct {
				Nodes []struct{ Login string }
			}
			Comments struct {
				Nodes []struct {
					ID        string
					URL       string `json:"url"`
					Author    *struct{ Login string }
					Body      string
					CreatedAt time.Time
				}
			}
			ClosedByPullRequestsReferences struct {
				Nodes []prNode
			}
			TimelineItems struct {
				Nodes []struct {
					TypeName string `json:"__typename"`
					// CrossReferencedEvent
					Source *struct {
						TypeName string `json:"__typename"`
						prNode
					}
					// ClosedEvent
					Closer *struct {
						TypeName string `json:"__typename"`
						prNode
						OID string `json:"oid"`
					}
				}
			}
		}
	}
}

const query = `query IssueState($owner: String!, $repo: String!, $number: Int!) {
	repository(owner: $owner, name: $repo) {
		issue(number: $number) {
			number
			title
			url
			state
			stateReason
			labels(first: 100) { nodes { name } }
			assignees(first: 100) { nodes { login } }
			comments(last: 100) {
				nodes { id url author { login } body createdAt }
			}
			closedByPullRequestsReferences(first: 25, includeClosedPrs: true) {
				nodes { number url title state repository { nameWithOwner } }
			}
			timelineItems(itemTypes: [CROSS_REFERENCED_EVENT, CLOSED_EVENT], last: 100) {
				nodes {
					__typename
					... on CrossReferencedEvent {
						source {
							__typename
							... on PullRequest { number url title state repository { nameWithOwner } }
						}
					}
					... on ClosedEvent {
						closer {
							__typename
							... on PullRequest { number url title state repository { nameWithOwner } }
							... on Commit { oid url }
						}
					}
				}
			}
		}
	}
}`

func (f *GraphQLFetcher) Fetch(owner, repo string, number int) (*State, error) {
	client, err := api.DefaultGraphQLClient()
	if err != nil {
		return nil, fmt.Errorf("creating GraphQL client: %w", err)
	}

	variables := map[string]interface{}{
		"owner":  owner,
		"repo":   repo,
		"number": number,
	}

	var resp graphQLResponse
	if err := client.Do(query, variables, &resp); err != nil {
		return nil, fmt.Errorf("querying issue state: %w", err)
	}

	is := resp.Repository.Issue
	if is == nil {
		return nil, fmt.Errorf("issue #%d not found in %s/%s", number, owner, repo)
	}

	state := &State{
		Number:      is.Number,
		Title:       is.Title,
		URL:         is.URL,
		Status:      stateToStatus(is.State),
		StateReason: is.StateReason,
	}

	for _, l := range is.Labels.Nodes {
		state.Labels = append(state.Labels, l.Name)
	}
	for _, a := range is.Assignees.Nodes {
		state.Assignees = append(state.Assignees, a.Login)
	}
	for _, c := range is.Comments.Nodes {
		author := ""
		if c.Author != nil {
			author = c.Author.Login
		}
		state.Comments = append(state.Comments, Comment{
			ID:        c.ID,
			Author:    author,
			Body:      c.Body,
			URL:       c.URL,
			CreatedAt: c.CreatedAt,
		})
	}

	seen := map[string]bool{}
	addPR := func(n prNode) {
		if n.URL == "" || seen[n.URL] {
			return
		}
		seen[n.URL] = true
		state.LinkedPRs = append(state.LinkedPRs, PullRequest{
			Number: n.Number,
			Repo:   n.Repository.NameWithOwner,
			Title:  n.Title,
			URL:    n.URL,
			State:  n.State,
		})
	}
	for _, n := range is.ClosedByPullRequestsReferences.Nodes {
		addPR(n)
	}

	var lastCloser *Closer
	for _, item := range is.TimelineItems.Nodes {
		switch item.TypeName {
		case "CrossReferencedEvent":
			if item.Source != nil && item.Source.TypeName == "PullRequest" {
				addPR(item.Source.prNode)
			}
		case "ClosedEvent":
			lastCloser = nil
			if item.Closer == nil {
				continue
			}
			switch item.Closer.TypeName {
			case "PullRequest":
				lastCloser = &Closer{
					Type:   "PullRequest",
					URL:    item.Closer.URL,
					Number: item.Closer.Number,
					Repo:   item.Closer.Repository.NameWithOwner,
				}
				addPR(item.Closer.prNode)
			case "Commit":
				lastCloser = &Closer{
					Type: "Commit",
					URL:  item.Closer.URL,
					SHA:  item.Closer.OID,
				}
			}
		}
	}
	if state.Status == "closed" {
		state.ClosedBy = lastCloser
	}

	return state, nil
}

func stateToStatus(s string) string {
	if s == "CLOSED" {
		return "closed"
	}
	return "open"
}
