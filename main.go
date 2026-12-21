package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/cli/go-gh/v2"
	"github.com/cli/go-gh/v2/pkg/repository"
	"github.com/justincampbell/gh-watch/internal/branch"
	"github.com/justincampbell/gh-watch/internal/commit"
	"github.com/justincampbell/gh-watch/internal/events"
	"github.com/justincampbell/gh-watch/internal/issue"
	"github.com/justincampbell/gh-watch/internal/output"
	"github.com/justincampbell/gh-watch/internal/poller"
	"github.com/justincampbell/gh-watch/internal/pr"
	"github.com/justincampbell/gh-watch/internal/tag"
	"github.com/spf13/cobra"
)

func main() {
	var (
		interval time.Duration
		exit     bool
		exitOn   []string
		tagMatch string
		contains string
		repoFlag string
	)

	rootCmd := &cobra.Command{
		Use:   "watch",
		Short: "Watch GitHub resources for state changes",
	}

	rootCmd.PersistentFlags().DurationVar(&interval, "interval", 60*time.Second, "Polling interval")
	rootCmd.PersistentFlags().BoolVar(&exit, "exit", false, "Exit after any state change (shorthand for --exit-on any)")
	rootCmd.PersistentFlags().StringSliceVar(&exitOn, "exit-on", nil, `Exit after specific event types (e.g. --exit-on ci-passed,ci-failed)`)
	rootCmd.PersistentFlags().StringVarP(&repoFlag, "repo", "R", "", "Repository to watch, as [HOST/]OWNER/REPO (default: current repository)")
	rootCmd.SilenceUsage = true

	prCmd := &cobra.Command{
		Use:   "pr [<number>|<url>|<owner/repo#number>]",
		Short: "Watch a pull request for state changes",
		Long:  "Monitors a pull request by number, GitHub URL, or owner/repo#number. With no argument, watches the current branch's PR.",
		Args:  cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ref, err := resolvePR(args, repoFlag)
			if err != nil {
				return err
			}

			writer := &output.Writer{JSON: os.Stdout}

			ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
			defer cancel()

			fetcher := pr.NewFetcher(ref.host)

			return poller.Run(ctx, poller.Config[pr.State]{
				Fetch: func() (*pr.State, error) {
					return fetcher.Fetch(ref.owner, ref.repo, ref.number)
				},
				Diff: func(old, new *pr.State) []events.Event {
					return events.Diff(old, new)
				},
				IsTerminal: func(e events.Event) bool {
					return e.Event == events.PRMerged || e.Event == events.PRClosed
				},
				Strategy: &poller.FixedStrategy{
					Duration: interval,
				},
				OnEvents: writer.WriteEvents,
				ExitOn:   buildExitOnEvents(exit, exitOn),
			})
		},
	}

	commitCmd := &cobra.Command{
		Use:   "commit <sha-or-url>",
		Short: "Watch a commit for CI status changes",
		Long:  "Monitors a commit's CI checks, polling for changes and printing updates as they occur.\nAccepts a SHA or a GitHub commit URL (https://github.com/owner/repo/commit/sha).",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var owner, repoName, sha string

			parsed, err := parseCommitURL(args[0])
			if err == nil {
				owner = parsed.owner
				repoName = parsed.repo
				sha = parsed.sha
			} else {
				sha = args[0]
				repo, err := resolveRepo(repoFlag)
				if err != nil {
					return fmt.Errorf("detecting repository: %w", err)
				}
				owner = repo.Owner
				repoName = repo.Name
			}

			writer := &output.Writer{JSON: os.Stdout}

			ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
			defer cancel()

			fetcher := commit.NewFetcher()

			return poller.Run(ctx, poller.Config[commit.State]{
				Fetch: func() (*commit.State, error) {
					return fetcher.Fetch(owner, repoName, sha)
				},
				Diff: func(old, new *commit.State) []events.Event {
					return events.DiffCommit(old, new)
				},
				IsTerminal: func(e events.Event) bool {
					return e.Event == events.CIAllPassed || e.Event == events.CIFailed
				},
				Strategy: &poller.FixedStrategy{
					Duration: interval,
				},
				OnEvents: writer.WriteEvents,
				ExitOn:   buildExitOnEvents(exit, exitOn),
			})
		},
	}

	branchCmd := &cobra.Command{
		Use:   "branch <name>",
		Short: "Watch a branch for new commits",
		Long:  "Monitors a branch, polling for new commits pushed to it.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			repo, err := resolveRepo(repoFlag)
			if err != nil {
				return fmt.Errorf("detecting repository: %w", err)
			}

			owner := repo.Owner
			repoName := repo.Name
			branchName := args[0]

			writer := &output.Writer{JSON: os.Stdout}

			ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
			defer cancel()

			fetcher := branch.NewFetcher()

			return poller.Run(ctx, poller.Config[branch.State]{
				Fetch: func() (*branch.State, error) {
					return fetcher.Fetch(owner, repoName, branchName)
				},
				Diff: func(old, new *branch.State) []events.Event {
					return events.DiffBranch(old, new)
				},
				Strategy: &poller.FixedStrategy{
					Duration: interval,
				},
				OnEvents: writer.WriteEvents,
				ExitOn:   buildExitOnEvents(exit, exitOn),
			})
		},
	}

	tagCmd := &cobra.Command{
		Use:   "tag",
		Short: "Watch for new tags",
		Long: "Monitors a repository's tags, polling for new tags as they are created.\n" +
			"Use --match to filter tag names by glob, and --contains to report only\n" +
			"tags whose commit includes a given commit (reporting immediately if such\n" +
			"a tag already exists).",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			repo, err := resolveRepo(repoFlag)
			if err != nil {
				return fmt.Errorf("detecting repository: %w", err)
			}

			owner := repo.Owner
			repoName := repo.Name

			writer := &output.Writer{JSON: os.Stdout}

			ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
			defer cancel()

			fetcher := tag.NewFetcher()

			return poller.Run(ctx, poller.Config[tag.State]{
				Fetch: func() (*tag.State, error) {
					return fetcher.Fetch(owner, repoName, tagMatch, contains)
				},
				Diff: func(old, new *tag.State) []events.Event {
					return events.DiffTag(old, new)
				},
				Strategy: &poller.FixedStrategy{
					Duration: interval,
				},
				OnEvents: writer.WriteEvents,
				ExitOn:   buildExitOnEvents(exit, exitOn),
			})
		},
	}
	tagCmd.Flags().StringVar(&tagMatch, "match", "", "Glob to filter tag names (default: all tags)")
	tagCmd.Flags().StringVar(&contains, "contains", "", "Only report tags whose commit contains this commit SHA")

	issueCmd := &cobra.Command{
		Use:   "issue <number-or-url>",
		Short: "Watch an issue for comments and state changes",
		Long: "Monitors an issue, polling for comments, labels, assignees, linked pull\n" +
			"requests, and closing or reopening. Accepts an issue number or a GitHub\n" +
			"issue URL (https://github.com/owner/repo/issues/123).\n\n" +
			"issue-closed does not end the watch on its own, so a reopen can still be\n" +
			"seen; use --exit-on issue-closed to stop when the issue closes.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			var owner, repoName string
			var number int

			if ref, err := parseIssueURL(args[0]); err == nil {
				owner, repoName, number = ref.owner, ref.repo, ref.number
			} else {
				number, err = strconv.Atoi(strings.TrimPrefix(args[0], "#"))
				if err != nil {
					return fmt.Errorf("invalid issue number or URL: %s", args[0])
				}
				repo, err := resolveRepo(repoFlag)
				if err != nil {
					return fmt.Errorf("detecting repository: %w", err)
				}
				owner, repoName = repo.Owner, repo.Name
			}

			writer := &output.Writer{JSON: os.Stdout}

			ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
			defer cancel()

			fetcher := issue.NewFetcher()

			return poller.Run(ctx, poller.Config[issue.State]{
				Fetch: func() (*issue.State, error) {
					return fetcher.Fetch(owner, repoName, number)
				},
				Diff: func(old, new *issue.State) []events.Event {
					return events.DiffIssue(old, new)
				},
				Strategy: &poller.FixedStrategy{
					Duration: interval,
				},
				OnEvents: writer.WriteEvents,
				ExitOn:   buildExitOnEvents(exit, exitOn),
			})
		},
	}

	rootCmd.AddCommand(prCmd)
	rootCmd.AddCommand(issueCmd)
	rootCmd.AddCommand(commitCmd)
	rootCmd.AddCommand(branchCmd)
	rootCmd.AddCommand(tagCmd)

	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func buildExitOnEvents(exit bool, exitOn []string) []events.EventType {
	var exitOnEvents []events.EventType
	if exit && len(exitOn) == 0 {
		exitOnEvents = []events.EventType{events.AnyEvent}
	}
	for _, e := range exitOn {
		exitOnEvents = append(exitOnEvents, events.EventType(e))
	}
	return exitOnEvents
}

// resolveRepo returns the repository named by --repo, or else the current
// repository (which honors GH_REPO).
func resolveRepo(flag string) (repository.Repository, error) {
	if flag != "" {
		return repository.Parse(flag)
	}
	return repository.Current()
}

type prRef struct {
	host   string
	owner  string
	repo   string
	number int
}

var (
	prURL       = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9-]+)/([A-Za-z0-9_.-]+)/pull/([0-9]+)/?([?#].*)?$`)
	prShorthand = regexp.MustCompile(`^([A-Za-z0-9-]+)/([A-Za-z0-9_.-]+)#([0-9]+)$`)
)

func resolvePR(args []string, repoFlag string) (prRef, error) {
	var ref prRef
	if len(args) == 1 {
		s := args[0]
		// Qualified references work outside a checkout, even without -R.
		parts := prURL.FindStringSubmatch(s)
		if parts != nil {
			// A github.com URL must not be redirected by GH_HOST.
			ref.host = "github.com"
		} else {
			parts = prShorthand.FindStringSubmatch(s)
		}
		if parts != nil {
			ref.owner, ref.repo, s = parts[1], parts[2], parts[3]
		}
		number, err := strconv.Atoi(s)
		if err != nil || number <= 0 {
			return prRef{}, fmt.Errorf("invalid PR reference: %s", args[0])
		}
		ref.number = number
		if ref.owner != "" {
			return ref, nil
		}
	}

	repo, err := resolveRepo(repoFlag)
	if err != nil {
		return prRef{}, fmt.Errorf("detecting repository: %w", err)
	}
	ref.owner, ref.repo = repo.Owner, repo.Name
	if len(args) == 0 {
		ref.number, err = detectPRForCurrentBranch()
	}
	return ref, err
}

type issueRef struct {
	owner  string
	repo   string
	number int
}

func parseIssueURL(s string) (*issueRef, error) {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("not a URL")
	}

	// Expected: /owner/repo/issues/123
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 4 || parts[2] != "issues" {
		return nil, fmt.Errorf("not an issue URL")
	}
	number, err := strconv.Atoi(parts[3])
	if err != nil {
		return nil, fmt.Errorf("invalid issue number in URL: %s", parts[3])
	}

	return &issueRef{owner: parts[0], repo: parts[1], number: number}, nil
}

type commitRef struct {
	owner string
	repo  string
	sha   string
}

func parseCommitURL(s string) (*commitRef, error) {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("not a URL")
	}

	// Expected: /owner/repo/commit/sha
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) != 4 || parts[2] != "commit" {
		return nil, fmt.Errorf("not a commit URL")
	}

	return &commitRef{
		owner: parts[0],
		repo:  parts[1],
		sha:   parts[3],
	}, nil
}

func detectPRForCurrentBranch() (int, error) {
	stdout, _, err := gh.Exec("pr", "view", "--json", "number", "--jq", ".number")
	if err != nil {
		return 0, fmt.Errorf("detecting PR for current branch: %w\nTip: pass a PR number as an argument, or run from a branch with an open PR", err)
	}
	num, err := strconv.Atoi(strings.TrimSpace(stdout.String()))
	if err != nil {
		return 0, fmt.Errorf("parsing PR number from gh output: %w", err)
	}
	return num, nil
}
