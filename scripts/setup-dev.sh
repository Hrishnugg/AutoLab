#!/usr/bin/env bash
#
# scripts/setup-dev.sh
#
# Idempotent dev environment bootstrap. Creates .env and web/.env.local if
# they don't exist, and generates a matching OPERATOR_ADMIN_TOKEN /
# VITE_OPERATOR_TOKEN pair if either is missing or empty. Safe to re-run.
#
# Usage: make setup-dev  (or bash scripts/setup-dev.sh directly)

set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
backend_env="$repo_root/.env"
frontend_env="$repo_root/web/.env.local"
example_env="$repo_root/.env.example"

if [[ ! -f "$example_env" ]]; then
	echo "error: $example_env missing; cannot seed .env" >&2
	exit 1
fi

# Step 1: ensure .env exists.
if [[ ! -f "$backend_env" ]]; then
	cp "$example_env" "$backend_env"
	echo "created $backend_env from .env.example"
fi

# Step 2: ensure web/.env.local exists.
if [[ ! -f "$frontend_env" ]]; then
	mkdir -p "$(dirname "$frontend_env")"
	touch "$frontend_env"
	echo "created $frontend_env"
fi

# Step 3: read the existing admin token from either file (whichever has it).
read_var() {
	local file="$1"
	local key="$2"
	[[ -f "$file" ]] || return 0
	# Match `KEY=value` at start-of-line; trim whitespace/quotes.
	awk -F= -v k="$key" '$1==k {
		sub(/^[^=]*=/, "");
		gsub(/^[[:space:]]+|[[:space:]]+$/, "");
		gsub(/^"|"$/, "");
		print;
		exit
	}' "$file"
}

backend_token="$(read_var "$backend_env" OPERATOR_ADMIN_TOKEN)"
frontend_token="$(read_var "$frontend_env" VITE_OPERATOR_TOKEN)"

# Step 4: if both match and are non-empty, we're done.
if [[ -n "$backend_token" && "$backend_token" == "$frontend_token" ]]; then
	echo "admin token already configured and matches (len=${#backend_token})"
	exit 0
fi

# Step 5: generate a new token if neither file has one.
if [[ -z "$backend_token" && -z "$frontend_token" ]]; then
	token="dev-operator-token-$(openssl rand -hex 12)"
	echo "generating new admin token (len=${#token})"
else
	# Use whichever side has a value as the source of truth.
	token="${backend_token:-$frontend_token}"
	echo "using existing token from $(if [[ -n "$backend_token" ]]; then echo .env; else echo web/.env.local; fi) to sync the other file"
fi

# Step 6: write the token into both files idempotently.
upsert_var() {
	local file="$1"
	local key="$2"
	local value="$3"
	if grep -qE "^${key}=" "$file"; then
		# macOS sed needs an empty arg after -i.
		if [[ "$(uname)" == "Darwin" ]]; then
			sed -i '' -E "s|^${key}=.*|${key}=${value}|" "$file"
		else
			sed -i -E "s|^${key}=.*|${key}=${value}|" "$file"
		fi
	else
		echo "${key}=${value}" >> "$file"
	fi
}

upsert_var "$backend_env" OPERATOR_ADMIN_TOKEN "$token"
upsert_var "$frontend_env" VITE_OPERATOR_TOKEN "$token"

echo "admin token synced to $backend_env and $frontend_env"
echo "restart backend + frontend to pick up the new value"
