#!/usr/bin/env bash
set -euo pipefail

if ! command -v opencode >/dev/null 2>&1; then
  echo "opencode is required on PATH" >&2
  exit 1
fi

if ! opencode providers list | grep -qi "OpenAI"; then
  echo "OpenCode does not have an OpenAI credential configured" >&2
  exit 1
fi

export AUTOLAB_RUN_DB_INTEGRATION="${AUTOLAB_RUN_DB_INTEGRATION:-1}"
export AUTOLAB_RUN_ENGINEER_E2E="${AUTOLAB_RUN_ENGINEER_E2E:-1}"
export AUTOLAB_E2E_ENGINEER_MODEL="${AUTOLAB_E2E_ENGINEER_MODEL:-openai/gpt-5.4-mini}"

go test -tags=e2e -v ./internal/engineer2 -run TestE2EFisher1936DiscriminantReproduction -timeout 20m -count=1
