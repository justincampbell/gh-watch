# gh-watch plugin

Watches GitHub resources for state changes — pull requests (CI, reviews, comments, merge conflicts), issues (comments, closing, labels, linked PRs), commits (CI status), branches (new commits), and tags (new tags, optionally ones including a specific commit).

## Requires

The `gh-watch` extension must be installed:

```
gh extension install justincampbell/gh-watch
```

## Usage

Use the `/watch-pr` skill to monitor a PR after pushing code or when waiting for CI/reviews.

Use the `/watch-issue` skill to monitor an issue — useful when waiting for an issue to be closed (e.g. a feature landing elsewhere) or for a reply.

Use the `/watch-commit` skill to monitor a commit's CI checks — useful when waiting for a build to finish on a specific SHA.

Use the `/watch-branch` skill to monitor a branch for new commits — useful when waiting for merges to main or tracking branch activity.

Use the `/watch-tag` skill to monitor a repository's tags — useful when waiting for a release tag, or for the tag that includes a specific merged commit.
