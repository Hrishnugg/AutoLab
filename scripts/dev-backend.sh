#!/usr/bin/env bash

set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
env_file="${AUTOLAB_ENV_FILE:-$repo_root/.env}"

load_env_file() {
	local file="$1"
	local line trimmed key value

	while IFS= read -r line || [[ -n "$line" ]]; do
		line="${line%$'\r'}"
		trimmed="${line#"${line%%[![:space:]]*}"}"

		if [[ -z "$trimmed" || "${trimmed:0:1}" == "#" ]]; then
			continue
		fi
		if [[ "$trimmed" != *=* ]]; then
			echo "warning: skipping malformed env line: $trimmed" >&2
			continue
		fi

		key="${trimmed%%=*}"
		key="${key%"${key##*[![:space:]]}"}"
		value="${trimmed#*=}"

		if [[ -z "$key" ]]; then
			continue
		fi
		if [[ -n "${!key+x}" ]]; then
			continue
		fi

		export "$key=$value"
	done < "$file"
}

if [[ -n "${AUTOLAB_ENV_FILE:-}" && ! -f "$env_file" ]]; then
	echo "env file not found: $env_file" >&2
	exit 1
fi

if [[ -f "$env_file" ]]; then
	load_env_file "$env_file"
fi

cd "$repo_root"
exec go run ./cmd/lab "$@"
