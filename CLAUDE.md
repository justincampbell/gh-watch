# gh-watch

A `gh` CLI extension that watches GitHub resources for state changes. See README.md for usage, flags, event types, and output format.

## Architecture

- `main.go` — CLI entry point (cobra). Root command + `pr`, `commit`, `branch`, `tag`, `release` and `hook` subcommands; `--verdict` reports the settling event once the watch ends.
- `internal/checks/` — Shared `CheckRun` type, CI summary helpers, and StatusContext mappers used by both PR and commit.
- `internal/pr/` — PR state snapshot types and GraphQL fetcher (via go-gh SDK).
- `internal/commit/` — Commit CI state snapshot types and GraphQL fetcher.
- `internal/branch/` — Branch head-commit snapshot types and GraphQL fetcher.
- `internal/tag/` — Tag list snapshot types and fetcher. Lists tags via GraphQL; for `--contains`, resolves ancestry via the REST compare API (`api.DefaultRESTClient`) — the only REST usage in the repo — memoized per tag SHA.
- `internal/release/` — Release snapshot, readiness rules (`Rules.Evaluate`), and REST fetcher: finds the release by tag, tagged commit or creation time, peels annotated tags, and keeps the runs of the release workflows on the tagged commit.
- `internal/events/` — Event types and diffing logic. `ci.go` has shared CI diff logic; `diff.go` adds PR-specific events (reviews, comments, merge conflicts); `commit_diff.go` handles commit initial state; `branch_diff.go` emits `new-commit`; `tag_diff.go` emits `tag-created`; `release_diff.go` emits the release, asset and readiness events.
- `internal/poller/` — Generic poller using Go generics (`Config[S any]`). Pluggable strategy interface (currently `FixedStrategy`). Wraps `Fetch` in `cenkalti/backoff/v5` to retry transient errors (default 30min budget per poll, so a watch outlives a GitHub incident).
- `internal/retry/` — Classifies API errors as transient (`IsTransient`): GitHub 5xx/429, secondary rate limits (403 + `Retry-After`, surfaced via `RetryAfter`), GraphQL `INTERNAL` errors returned with HTTP 200, network errors, timeouts, and malformed bodies.
- `internal/output/` — Writes events as JSON lines or `<gh-watch>` elements (`Element`), filtered by `--only`, to stdout and, with `--send`, to an hc terminal.
- `internal/hook/` — `gh watch hook`: reads an agent's PostToolUse event and starts CI, PR and release watches in background hc terminals, deduplicated by hc labels.
- `plugin/` — Claude Code plugin: provides skills for monitoring PRs, commits, branches, tags, and releases.

## Key design decisions

- Named `gh-watch` (not `gh-watch-pr`) to support future subcommands like `gh watch commit`, `gh watch branch`.
- Poller uses generics so it's reusable for future watch targets beyond PRs.
- Only aggregate CI events are emitted (`ci-passed`, `ci-failed`) — individual check transitions are noise.
- Dependencies: `go-gh/v2` (GitHub API/auth), `cobra` (CLI), `cenkalti/backoff/v5` (retry). Auth is inherited from `gh` automatically.

## Development

```
go build -o ./gh-watch . && gh watch pr
```

## Testing

```
go test ./...
```

Tests live in `internal/events/` (diffing logic), `internal/poller/` (retry integration), and `internal/retry/` (transient-error classifier).

## Releasing

Tag-triggered via `cli/gh-extension-precompile` which cross-compiles for all platforms:

```
git tag vX.Y.Z && git push origin vX.Y.Z
```
