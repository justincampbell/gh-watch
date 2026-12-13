# gh-watch

A [gh](https://cli.github.com/) CLI extension that watches GitHub resources for state changes.

## Installation

```
gh extension install justincampbell/gh-watch
```

## Using with Claude Code

This repo ships a [Claude Code plugin](https://docs.claude.com/en/docs/claude-code/plugins) with skills that let Claude watch PRs, commits, branches, tags, and releases on your behalf.

### Install

Add the marketplace, then install the plugin:

```
/plugin marketplace add justincampbell/gh-watch
/plugin install gh-watch@gh-watch
```

The `gh-watch` CLI extension must also be installed (see [Installation](#installation) above) — the skills shell out to `gh watch`.

### Skills

| Skill | When to use |
|-------|-------------|
| `/watch-pr` | Wait for a PR's CI, reviews, comments, or merge state to change |
| `/watch-commit` | Wait for CI checks to finish on a specific SHA |
| `/watch-branch` | Wait for new commits to land on a branch (e.g. `main` merges) |
| `/watch-tag` | Wait for a new tag, or for a tag that includes a specific commit |
| `/watch-release` | Wait until a release is published, its release builds passed and its assets are uploaded |

Claude will invoke the right skill automatically when you ask things like *"watch PR 42 and let me know when CI passes"* or *"wait for the build on this commit"*. You can also invoke a skill explicitly by typing its slash command.

### Hook

For agents running in [hc](https://github.com/srnnkls/herdr) terminals, `gh watch hook` starts the right watch after each shell command, without the agent asking. Register it as a `PostToolUse` hook on the shell tool:

```json
{"hooks": {"PostToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "gh watch hook", "timeout": 10}]}]}}
```

See [`gh watch hook`](#gh-watch-hook) for what it watches.

## Usage

```
gh watch <command> [flags]
```

### Commands

#### `gh watch pr [<number>] [flags]`

Watch a pull request for state changes. If no PR number is given, the PR for the current branch is detected automatically.

After the PR is merged it keeps being watched for `--after-merge` (bots comment late), after it is closed for `--after-close` (it may be reopened), counted from the merge or close time; then the watch exits 0 for a merge and 1 for a close. A PR that is already merged or closed when watching begins starts with `initial-state` and follows the same rule, so a PR closed long ago exits right away. A reopened PR (`pr-reopened`) is watched as before.

| Flag | Description | Default |
|------|-------------|---------|
| `--after-merge` | Keep watching this long after the merge; `0` exits immediately | `1h` |
| `--after-close` | Keep watching this long after closing; `0` exits immediately | `24h` |
| `--events` | `auto` listens to GitHub event streams (`gh event listen --follow`) and polls right after a review, state change, push, merge conflict or completed check suite; `off` only polls on the interval | `auto` |
| `--since` | On start, also report what happened after this time: a duration ago (`2h`) or an RFC3339 time | none |

Event streams are a GitHub preview: events are only a wake-up signal, every change is still read and reported by polling, and comments have no stream events. When `gh event listen` is unavailable (older `gh`, preview not enabled for the account, 403) the watch silently falls back to interval polling. Listening creates or reuses an event subscription for the PR, which expires after 24 hours.

`--since` (on `pr` and `commit`) follows `initial-state` with the events newer than the given time, then continues live: comments, inline comments, reviews, timeline events, merge or close, checks that started or completed since, and a push when the head commit was committed since (the commit date stands in for the push time). Review thread resolutions carry no timestamp and are not replayed. With `--state` and an existing state file, the saved snapshot takes precedence over `--since`.

#### `gh watch commit <sha-or-url> [flags]`

Watch a commit for CI status changes. Exits after the first `ci-failed` (as soon as any check fails, without waiting for the rest) or after `ci-passed` (every check completed successfully). If the commit already has a verdict when watching begins, it is reported right after `initial-state`.

Accepts a bare SHA or a full GitHub commit URL. For a bare SHA without `-R` or `GH_REPO`, the repository is the current one if one of its remote branches contains the commit, else the first remote that has such a branch: in a fork's checkout, a commit pushed only to the fork is watched in the fork, where its CI runs.

```
gh watch commit abc1234
gh watch commit https://github.com/owner/repo/commit/abc1234
```

| Flag | Description | Default |
|------|-------------|---------|
| `--since` | On start, also report check changes after this time: a duration ago (`2h`) or an RFC3339 time | none |

#### `gh watch branch <name> [flags]`

Watch a branch for new commits pushed to it.

#### `gh watch tag [flags]`

Watch a repository's tags for newly created tags. Use `--match` to filter tag names by glob, and `--contains` to report only tags whose commit includes a given commit. In `--contains` mode, if a matching tag already exists when watching begins, it is reported immediately (with `"preexisting": true`) so `--exit` / `--exit-on tag-created` can fire.

```
gh watch tag --match 'v*'
gh watch tag --match 'v*' --contains abc1234
```

| Flag | Description | Default |
|------|-------------|---------|
| `--match` | Glob to filter tag names (`*`, `?`, `[…]`) | all tags |
| `--contains` | Only report tags whose commit contains this commit SHA | |

#### `gh watch release [<tag>] [flags]`

Watch a release until it is ready: published (not a draft), every run of its release workflows on the tagged commit completed successfully or was skipped, and its assets uploaded. Exits 0 on `release-ready`, and 1 as soon as a release build fails (`release-build-failed`, without waiting for the rest) or when the builds passed but assets are still missing `--asset-grace` after the release was published and its last build finished (`release-incomplete`). A release that already has a verdict reports it right after `initial-state`.

The release is given in one of three ways:

- by tag: `gh watch release v1.2.0`; the tag and its release may appear later, and a draft is followed until it is published;
- by commit: `gh watch release --commit <sha>` watches the release whose tag points at the commit, annotated tags peeled. The tag may not exist yet: release-please creates it only after the release PR merged, so the watch waits for a release whose tag lands on the commit. A short SHA is resolved, and the repository is found as for `commit`;
- by time: `gh watch release --latest-after 1h` (or an RFC3339 time) watches the newest release created after then.

Once found, the release is followed by ID, so renaming its tag or publishing a draft does not lose it.

```
gh watch release v1.2.0
gh watch release --commit "$(git rev-parse HEAD)" --expect 'linux-*' --expect 'darwin-*'
gh watch release --latest-after 30m --timeout 1h
```

| Flag | Description | Default |
|------|-------------|---------|
| `--commit` | Watch the release whose tag points at this commit | |
| `--latest-after` | Watch the newest release created after this duration ago (`1h`) or RFC3339 time | |
| `--expect` | Glob an asset name must match; repeatable, every glob needs at least one uploaded asset | |
| `--min-assets` | Uploaded assets the release needs; `0` lets a release without assets be ready | `1` |
| `--asset-grace` | How long assets may lag behind the published release and its passed builds before `release-incomplete` | `2m` |
| `--workflow` | Workflow, by name or file name (`release.yml`), whose runs build the release; repeatable, replaces the default selection | release workflows |

Release readiness counts only the runs of the workflows that build the release, not every check on the tagged commit. By default these are the workflow runs on the tagged commit that were triggered by a `release` event or for the tag itself (a tag push), and those of workflows whose name or file name contains `release`, such as `release.yml` or release-please's workflow, whose job uploads the assets after creating the release. The regular CI on the branch commit that became the release is a different question: it ran before the release existed, it gates merging, and its flaky or cancelled jobs (a CI run cancelled by the next push, say) say nothing about the release's artifacts, so it neither blocks nor fails a release. Statuses and checks from other apps are not counted either. Use `--workflow` when the release is built by a workflow the default does not recognise; to wait on the regular CI too, watch the commit with `gh watch commit`.

#### `gh watch hook`

Reads a Claude Code or Codex `PostToolUse` event on stdin and, when the agent runs in an hc terminal (`HC_TERMINAL_ID`), starts a watch for what its shell command just did:

| Command | Watch |
|---------|-------|
| `git push` (also with `git -C <dir>` or after `cd <dir>`) | CI of the pushed commit, unless the branch's PR is already watched; a tag push watches its release instead |
| `gh pr create`, `gh pr ready [<pr>]` | The open PR: CI verdicts, reviews, review requests, comments, merge, close, reopen, draft, auto-merge and merge-queue changes, and force pushes |
| `gh pr merge`, `gh-merge` | CI of the merge commit, merged within the last 10 minutes; for a `release-plz-*` or `release-please--*` branch, also the release it creates |

Pushes and merges are watched only in repositories with GitHub Actions workflows. Each watch runs as `gh watch … --format element --send <agent>` in a background hc terminal under the agent's, labelled so a second identical command does not start a second watch; CI and release watches use `--verdict` and give up after 2h and 3h. PR watches keep their state under `$XDG_STATE_HOME/gh-watch/pr/`. The hook answers with `additionalContext` telling the agent the result will arrive and not to poll. It always exits 0: a failure is logged to stderr and never blocks the agent.

### Flags

| Flag | Description | Default |
|------|-------------|---------|
| `-R`, `--repo` | Repository as `[HOST/]OWNER/REPO` | current repository |
| `--interval` | Polling interval | `60s` |
| `--exit` | Exit after any state change | `false` |
| `--exit-on` | Exit after specific event types (comma-separated) | |
| `--once` | Exit after the first event other than `initial-state` | `false` |
| `--timeout` | Give up after this duration (e.g. `30m`) and exit 124 | none |
| `--exclude-self` | Drop events whose `actor` is the authenticated user (events without a known actor are kept) | `false` |
| `--state` | State file: the last snapshot and ETags are saved after each poll; on start, an existing file for the same resource is diffed against instead of emitting `initial-state` | none |
| `--only` | Report only these event types (comma-separated); `TYPE:KIND` keeps only events whose `details.kind` is `KIND`, such as `pr-pushed:force` | all |
| `--format` | `json`, or `element` for [`<gh-watch>` elements](#elements) | `json` |
| `--verdict` | Report a single event once the watch ends: the one that settled it (`ci-passed`, `ci-failed`, `pr-merged`, `pr-closed`, the `release-*` verdicts, or the `--exit-on`/`--once` event), else `timeout` or `watch-error` | `false` |
| `--send` | Also send each report to this hc terminal with `hc send` | none |

Set `GH_WATCH_DEBUG=1` to log each poll to stderr: the resource and its state, the events found, and the next poll or the exit. Stdout keeps carrying only the JSON events.

With `--state`, events that happened while the watcher was down (sleep, restart) are reported once on the next start: not lost, and not repeated. A state file written for a different resource is ignored and overwritten. Without `--state`, every start emits a fresh `initial-state`.

### Exit codes

| Code | Meaning |
|------|---------|
| `0` | The watched condition ended well: `ci-passed` for `commit`, `pr-merged` for `pr`, `release-ready` for `release`, or an `--exit`/`--exit-on`/`--once` event other than those below |
| `1` | It ended badly: `ci-failed` for `commit`, `pr-closed` (closed without merging) for `pr`, `release-build-failed` or `release-incomplete` for `release`, or one of these or a `failed` `checks-settled` as the `--exit`/`--exit-on`/`--once` event |
| `2` | Bad arguments, or the resource cannot be read (not found, no permission, not authenticated) |
| `3` | GitHub stayed unreachable after retrying (see [Errors](#errors)) |
| `124` | `--timeout` elapsed (while a merged or closed PR is still being watched, its own code is used instead) |
| `130` | Interrupted (SIGINT or SIGTERM) |

### Examples

Watch PR #42 with default polling:

```
gh watch pr 42
```

Watch the current branch's PR, polling every 30 seconds:

```
gh watch pr --interval 30s
```

Wait for CI to pass, then exit:

```
gh watch pr 42 --exit-on ci-passed
```

Exit on any change:

```
gh watch pr 42 --exit
```

Watch a commit's CI from another repo:

```
gh watch commit https://github.com/owner/repo/commit/abc1234
gh watch commit abc1234 -R owner/repo
```

Watch CI after pushing straight to main, giving up after 30 minutes:

```
git push && gh watch commit "$(git rev-parse HEAD)" --timeout 30m
```

Wait for a release tag that includes a merged commit, then exit:

```
gh watch tag --match 'v*' --contains abc1234 --exit-on tag-created
```

Wait until the release cut from a merged release PR has its binaries:

```
gh watch release --commit "$(gh pr view 12 --json mergeCommit --jq .mergeCommit.oid)" --timeout 30m
```

## Output Format

Each event is printed as a single line of JSON to **stdout**:

```json
{
  "timestamp": "2026-04-13T10:30:00Z",
  "id": "ci-passed:3f2c…:9a41c0d27be5e310",
  "event": "ci-passed",
  "summary": "All CI checks passed",
  "details": {"checks": 4}
}
```

| Field | Description |
|-------|-------------|
| `timestamp` | When the change was detected |
| `id` | Stable identity of the underlying fact: the same fact gets the same `id` across runs and restarts, so consumers can deduplicate (e.g. `comment:<id>`, `review:<id>`, `ci-failed:<sha>:<checks>`, `check:<sha>:<name>:<outcome>:<run>`) |
| `event` | Event type (see below) |
| `summary` | One-line human-readable description |
| `actor` | Login of the user who caused the event, when known (comments, reviews, PR timeline events); omitted otherwise |
| `details` | Event-specific fields |

### Elements

With `--format element`, each event is a `<gh-watch>` element, written for an agent to read:

```
<gh-watch repo="acme/rocket" sha="3f2c1a9" event="ci-failed" summary="1 of 4 checks failed" url="https://github.com/acme/rocket/actions/runs/12">
CI for 3f2c1a9 fix the fuel pump
test · go test  https://github.com/acme/rocket/actions/runs/12/job/34
  --- FAIL: TestPump (0.01s)
</gh-watch>
```

The attributes name the resource (`repo` and `pr`, `sha`, `branch` or `tag`), then `event`, `actor`, `summary` and `url`; empty ones are left out. The body holds a title for commit and release watches, a comment's or review's body (up to 600 characters), each failed job with its log excerpt, and a ready release's assets.

### Event Types

The first event emitted is always `initial-state` — a snapshot of the resource at the moment watching began. Subsequent events are state changes.

| Event | Description |
|-------|-------------|
| `initial-state` | Snapshot of current state, including `status` (`open`, `merged`, `closed`) for PRs (always first, never triggers `--exit`, `--exit-on` or `--once`) |
| `ci-passed` | Every check on the head commit completed with `success`, `skipped` or `neutral`; queued, running and waiting checks never count as passed |
| `ci-failed` | A check on the head commit concluded `failure`, `timed_out`, `cancelled` or `startup_failure`; emitted on the first failure without waiting for the remaining checks, and once per head commit (again after a re-run fails anew) |
| `check` | A check run, commit status or check-less workflow run changed outcome; `details.outcome` is `running`, `waiting` (awaiting approval or environment protection, `action_required`), `passed` or `failed` |
| `checks-settled` | No check on the head commit has been running for 30s; `details.outcome` is `failed`, `waiting` or `passed`. Fires again after a re-run or for a new head commit |
| `review-submitted` | A review was submitted |
| `comment-added` | A new comment was posted; inline review comments carry `inline: true`, `path`, `line` and `in_reply_to` |
| `pr-pushed` | The PR's head moved; `kind` is `normal` (the new head descends from the old one) or `force` (diverged, behind, or the old head is gone), `before`/`after` hold the SHAs |
| `review-requested` | A review was requested from a user or team (`reviewer`) |
| `ready-for-review` | The draft PR was marked ready for review |
| `converted-to-draft` | The PR was converted to a draft |
| `labeled` / `unlabeled` | A label was added or removed (`label`) |
| `auto-merge-enabled` / `auto-merge-disabled` | Auto-merge was turned on or off (`reason` when GitHub gives one) |
| `review-thread-resolved` | A review thread was resolved (`path`, `line`, `resolved_by`) |
| `merge-conflict-changed` | The PR's mergeable state changed |
| `merge-queue-entered` | The PR was added to the merge queue |
| `merge-queue-status-changed` | The PR's merge queue entry changed state (e.g. `AWAITING_CHECKS` → `UNMERGEABLE`) |
| `merge-queue-removed` | The PR left the merge queue without merging (e.g. kicked out on failure) |
| `pr-merged` | The PR was merged (the watch ends `--after-merge` later) |
| `pr-closed` | The PR was closed without merging (the watch ends `--after-close` later) |
| `pr-reopened` | The closed PR was reopened |
| `new-commit` | A new commit was pushed to a watched branch |
| `tag-created` | A new tag appeared (in `--contains` mode, only tags including the target commit; `"preexisting": true` if it already existed at watch start) |
| `release-created` | The watched release appeared, draft or not (`draft`; `"preexisting": true` if it existed at watch start) |
| `release-published` | The release was published: created published, or a draft made public (`"preexisting": true` if already published at watch start) |
| `asset-uploaded` / `asset-removed` | A release asset finished uploading or was deleted (`name`, `size`, `url`) |
| `release-build-failed` | A run of a release workflow on the tagged commit failed; `details.failures` carries the same failure excerpts as `ci-failed` |
| `release-ready` | The release is published, its release builds passed and its assets satisfy `--expect` and `--min-assets` |
| `release-incomplete` | The release builds passed but assets are missing `--asset-grace` after the release was published and its last build finished (`missing` globs, `min_assets`) |
| `timeout` | With `--verdict`: `--timeout` elapsed before an event settled the watch |
| `watch-error` | With `--verdict`: the watch ended without settling, for example because the resource could not be read; `summary` says why |

Checks cover check runs (latest per name), commit statuses (latest per context), and workflow runs that have no jobs yet: queued runs, runs awaiting approval (e.g. from bot branches or first-time contributors) and runs that failed to start. `ci-passed` and `ci-failed` remain the aggregate verdict; `check` and `checks-settled` add detail.

### `ci-failed` details

`ci-failed` lists every failed check under `details.failures`, earliest failure first; `details.name` and `details.url` repeat the first one. For up to three failed GitHub Actions jobs, a failure also carries the failed step and an excerpt of its log: the section of the step that failed (from the last `Run` group before the first `##[error]` up to it), with timestamps and ANSI escapes stripped, reduced to at most 15 deduplicated error lines (`FAILED`, `error`, `Warning (`, `file:line:`, `unexpected`, `panicked`, `not found`). Statuses and checks from other apps carry name and URL only. Fetching an excerpt never fails the watch; a failed fetch is reported in `excerpt_error`.

```json
{"name": "lint", "url": "https://github.com/o/r/actions/runs/1/job/2", "step": "Checkdoc",
 "excerpt": ["memex-evil.el:102: Symbols t and nil should not appear in single quotes"]}
```

## API usage

Check runs, commit statuses, reviews and comments are read over the REST API with conditional requests: each endpoint's `ETag` is sent back as `If-None-Match`, and a `304 Not Modified` reuses the cached body without counting against the rate limit. Pull request metadata (state, mergeability, merge queue) is read over GraphQL, which has no conditional requests. When GitHub sends an `X-Poll-Interval` larger than `--interval`, the larger interval is used.

Every interval gets up to 10% random jitter so parallel watchers spread out. When the remaining core REST quota drops below 15%, the interval is stretched 3x, below 5% 10x. A `Retry-After` header is honoured, and an exhausted primary rate limit (`X-RateLimit-Remaining: 0`) is waited out until `X-RateLimit-Reset`.

## Errors

Transient GitHub failures are retried automatically with jittered exponential backoff, up to a 30-minute budget per poll — long enough to ride out a GitHub incident instead of aborting the watch. Treated as transient:

- HTTP 5xx and 429
- Secondary rate limits (403 with a `Retry-After` header, whose delay is honored)
- An exhausted primary rate limit (403 or 429 with `X-RateLimit-Remaining: 0`, retried after `X-RateLimit-Reset`)
- GraphQL `INTERNAL` errors, which GitHub returns with HTTP 200
- Network errors, DNS failures, and request timeouts
- Truncated or non-JSON response bodies

Retries and recovery are logged to **stderr** so the JSON event stream on stdout stays clean. When the retry budget runs out, the watch exits 3. Everything else — 401, 404, genuine 403 permission errors, invalid arguments — exits 2 immediately.

## Development

Build and install from local source:

```
gh extension install .
go build -o ./gh-watch .
```

Run after making changes:

```
go build -o ./gh-watch . && gh watch pr
```

## Releasing

Push a version tag to trigger the release workflow, which cross-compiles binaries for all platforms via `cli/gh-extension-precompile`:

```
git tag v0.2.0
git push origin v0.2.0
```

Tags with hyphens (e.g. `v0.2.0-rc.1`) are published as prereleases.

## License

MIT
