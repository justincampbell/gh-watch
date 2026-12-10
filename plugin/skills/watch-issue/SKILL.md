---
name: watch-issue
description: Watch a GitHub issue for comments, closing/reopening, labels, assignees, and linked pull requests using the gh-watch extension. Use when the user wants to be notified when an issue is closed (e.g. a feature they filed lands), when someone replies on an issue, or to track an issue's progress.
argument-hint: "<issue number or URL>"
---

# Watch an Issue

Monitor an issue for state changes using the `gh watch` CLI extension. It polls GitHub and emits one JSON event per line to stdout, which makes it a natural fit for the **Monitor tool** — each event arrives in the conversation as a notification.

## Prerequisites

Check if the extension is installed:

```
gh watch --help
```

If not installed:

```
gh extension install justincampbell/gh-watch
```

## Usage

Run with the **Monitor tool** (not `Bash` with `run_in_background`). Each stdout line — starting with `initial-state` — is delivered as a notification.

The argument is an issue number (in the current repo, or the repo given with `-R owner/repo`) or a full issue URL (`https://github.com/owner/repo/issues/123`).

**Wait for the issue to be closed, then exit** — e.g. a feature being built elsewhere that this session will pull and use:

- `command`: `gh watch issue $ARGUMENTS --exit-on issue-closed`
- `description`: `Issue $ARGUMENTS closed`
- `persistent`: `false`
- `timeout_ms`: raise to match how long the work will take, or use `persistent: true`

If the issue is already closed when watching starts, `issue-closed` is reported immediately (with `"preexisting": true`) and the watch exits.

**Wait for a reply:**

- `command`: `gh watch issue $ARGUMENTS --exit-on comment-added,issue-closed`

**Wait for someone to open a PR for it:**

- `command`: `gh watch issue $ARGUMENTS --exit-on issue-linked-pr,issue-closed`

**Watch the issue for the rest of the session:**

- `command`: `gh watch issue $ARGUMENTS`
- `description`: `Issue $ARGUMENTS changes`
- `persistent`: `true` (no timeout — stop with `TaskStop` or end of session)

Unlike `pr-merged`/`pr-closed`, `issue-closed` does **not** end the watch on its own (so a reopen can still be seen). Pass `--exit-on issue-closed` when closing should stop it.

## Flags

| Flag | Description | Default |
|------|-------------|---------|
| `-R`, `--repo <owner/repo>` | Repository, when passing a bare issue number | current repo |
| `--interval <duration>` | Polling interval | `60s` |
| `--exit` | Exit after any state change | `false` |
| `--exit-on <events>` | Exit after specific event types (comma-separated) | |

## Event types

| Event | Description |
|-------|-------------|
| `initial-state` | Snapshot of the issue at the moment watching started (always emitted first) |
| `comment-added` | A new comment was posted (`author`, `body`, `url`) |
| `label-added` / `label-removed` | A label was added or removed (`label`, plus the full `labels` list) |
| `assignee-changed` | Assignees changed (`added`, `removed`, `assignees`) |
| `issue-linked-pr` | A pull request referencing or closing the issue appeared (`url`, `number`, `repo`, `title`, `state`) |
| `issue-closed` | The issue was closed, with `state_reason` (`COMPLETED`, `NOT_PLANNED`, `DUPLICATE`) and, when closed by a PR or commit, `closed_by_url` |
| `issue-reopened` | A closed issue was reopened |

## Output format

One JSON object per line on stdout. The **first line is always `initial-state`**:

```json
{"timestamp":"...","event":"initial-state","summary":"Issue #12: Add feature — open, 2 comments, labels: enhancement","details":{"number":12,"title":"Add feature","url":"...","status":"open","state_reason":"","labels":["enhancement"],"assignees":[],"comments":2,"linked_prs":[]}}
```

A close by a merged PR:

```json
{"timestamp":"...","event":"issue-closed","summary":"Issue #12 was closed as completed by owner/repo#13","details":{"number":12,"url":"...","state_reason":"COMPLETED","closed_by_type":"PullRequest","closed_by_url":"https://github.com/owner/repo/pull/13","closed_by_number":13,"closed_by_repo":"owner/repo"}}
```

## Interpreting the output

**The first notification is always `initial-state`.** Report it to the user immediately: open or closed, comment count, labels, assignees, linked PRs.

**On `issue-closed`**, check `state_reason` — `NOT_PLANNED` or `DUPLICATE` means the work won't land, so tell the user rather than proceeding. When `closed_by_url` points to a PR, that is the change: pull it (or read its diff) before continuing the dependent work.
