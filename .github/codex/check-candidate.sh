#!/usr/bin/env bash
# Dispatch the repository checks on the task branch. Only count runs for the published SHA.
set -euo pipefail
workflows=(go-ci)
for platform in $MOBILE; do
  case "$platform" in android|ios) workflows+=("$platform");; *) exit 1;; esac
done
for workflow in "${workflows[@]}"; do
  gh workflow run "$workflow.yml" --ref "$BRANCH"
done
status=PASS
links=()
diagnostics="$RUNNER_TEMP/failed-checks"
: > "$diagnostics"
for workflow in "${workflows[@]}"; do
  run=''
  for ((i=0; i<30; i++)); do
    run=$(gh run list --workflow "$workflow.yml" --branch "$BRANCH" --commit "$CANDIDATE" \
      --event workflow_dispatch --json databaseId --limit 1 --jq '.[0].databaseId // empty')
    [[ -n "$run" ]] && break
    sleep 5
  done
  [[ -n "$run" ]] || { echo "::error::Missing $workflow run for $CANDIDATE"; exit 1; }
  while :; do
    details=$(gh run view "$run" --json status,conclusion)
    [[ $(jq -r .status <<< "$details") == completed ]] && break
    sleep 20
  done
  if [[ $(jq -r .conclusion <<< "$details") != success ]]; then
    status=FAIL
    gh run view "$run" --log-failed > "$RUNNER_TEMP/log" || true
    tail -c 4000 "$RUNNER_TEMP/log" >> "$diagnostics"
  fi
  links+=("$workflow $GITHUB_SERVER_URL/$GITHUB_REPOSITORY/actions/runs/$run")
done
echo "result=$status — ${links[*]}" >> "$GITHUB_OUTPUT"
echo "diagnostics=$(jq -Rs -c . < "$diagnostics")" >> "$GITHUB_OUTPUT"
