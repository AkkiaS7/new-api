#!/usr/bin/env bash
set -euo pipefail

[[ $GITHUB_REF_TYPE == tag && $GITHUB_REF_PROTECTED == true ]]
[[ $GITHUB_REF_NAME =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[a-zA-Z]+(\.[0-9]+)?)?-selfhost\.[1-9][0-9]*$ ]]
(( ${#GITHUB_REF_NAME} <= 128 ))

api="repos/$GITHUB_REPOSITORY"
gh api "$api/branches/selfhost" |
  jq -e --arg sha "$GITHUB_SHA" '.protected and .commit.sha == $sha'
gh api "$api/commits/$GITHUB_SHA/pulls" |
  jq -e --arg sha "$GITHUB_SHA" --arg repo "$GITHUB_REPOSITORY" '
    any(.[]; .base.repo.full_name == $repo and .base.ref == "selfhost"
      and .merged_at != null and .merge_commit_sha == $sha)'
gh api "$api/actions/runs?event=push&branch=selfhost&head_sha=$GITHUB_SHA" |
  jq -e --arg sha "$GITHUB_SHA" '
    [.workflow_runs[] | select(.path == ".github/workflows/selfhost-ci.yml"
      and .head_sha == $sha and .head_branch == "selfhost" and .event == "push")]
    | max_by(.run_number) | .conclusion == "success"'
