#!/usr/bin/env bash
set -euo pipefail

# 模拟 GitHub API，全程离线。
function gh() {
  case "$2" in
    */branches/selfhost) echo '{"protected":true,"commit":{"sha":"abc"}}' ;;
    */pulls) echo '[{"base":{"repo":{"full_name":"example/demo"},"ref":"selfhost"},"merged_at":"today","merge_commit_sha":"abc"}]' ;;
    */actions/runs*) echo '{"workflow_runs":[{"path":".github/workflows/selfhost-ci.yml","head_sha":"abc","head_branch":"selfhost","event":"push","run_number":1,"conclusion":"'"${RESULT:-success}"'"}]}' ;;
    *) return 1 ;;
  esac
}
export -f gh
export GITHUB_REPOSITORY=example/demo GITHUB_REF_TYPE=tag GITHUB_REF_PROTECTED=true
export GITHUB_REF_NAME=v1.0.0-rc.53-selfhost.1 GITHUB_SHA=abc
bash .github/check-release.sh
GITHUB_REF_NAME=v1.0.0-selfhost.2 bash .github/check-release.sh
for invalid in RESULT=failure RESULT=cancelled GITHUB_REF_TYPE=branch GITHUB_REF_PROTECTED=false GITHUB_SHA=def \
  GITHUB_REPOSITORY=example/other GITHUB_REF_NAME=v1-selfhost.1 GITHUB_REF_NAME=v1.0.0-selfhost.0; do
  if env "$invalid" bash .github/check-release.sh; then
    echo "错误放行 $invalid" >&2
    exit 1
  fi
done
