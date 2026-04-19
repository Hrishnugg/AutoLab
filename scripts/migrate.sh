#!/usr/bin/env bash

set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
env_file="${AUTOLAB_ENV_FILE:-$repo_root/.env}"
migrations_root="$repo_root/migrations"
database_url="${DATABASE_URL:-postgres://lab:lab@localhost:5432/autolab?sslmode=disable}"
admin_database_url="${AUTOLAB_ADMIN_DATABASE_URL:-postgres://lab:lab@localhost:5432/postgres?sslmode=disable}"
container_name="${AUTOLAB_POSTGRES_CONTAINER:-autolab-postgres}"
mode="${1:-apply}"

usage() {
	echo "usage: $0 [apply|audit]" >&2
	exit 1
}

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

if [[ $# -gt 1 ]]; then
	usage
fi

case "$mode" in
apply|audit)
	;;
*)
	usage
	;;
esac

if [[ -n "${AUTOLAB_ENV_FILE:-}" && ! -f "$env_file" ]]; then
	echo "env file not found: $env_file" >&2
	exit 1
fi

if [[ -f "$env_file" ]]; then
	load_env_file "$env_file"
	database_url="${DATABASE_URL:-$database_url}"
	admin_database_url="${AUTOLAB_ADMIN_DATABASE_URL:-$admin_database_url}"
	container_name="${AUTOLAB_POSTGRES_CONTAINER:-$container_name}"
fi

shopt -s nullglob
migration_files=( "$migrations_root"/*.up.sql )
shopt -u nullglob

if [[ ${#migration_files[@]} -eq 0 ]]; then
	echo "no migration files found in $migrations_root" >&2
	exit 1
fi

have_local_psql=false
have_local_pg_dump=false
have_container=false

if command -v psql >/dev/null 2>&1; then
	have_local_psql=true
fi
if command -v pg_dump >/dev/null 2>&1; then
	have_local_pg_dump=true
fi
if docker ps --format '{{.Names}}' | grep -qx "$container_name"; then
	have_container=true
fi

if [[ "$have_local_psql" != true && "$have_container" != true ]]; then
	echo "psql is unavailable and container $container_name is not running" >&2
	exit 1
fi

normalize_schema_dump() {
	grep -v '^--' | grep -v '^\\restrict ' | grep -v '^\\unrestrict '
}

run_psql_stdin() {
	local url="$1"

	if [[ "$have_local_psql" == true ]]; then
		psql "$url" -v ON_ERROR_STOP=1 -f -
	else
		docker exec -i "$container_name" psql "$url" -v ON_ERROR_STOP=1 -f -
	fi
}

run_psql_query() {
	local url="$1"
	local sql="$2"

	if [[ "$have_local_psql" == true ]]; then
		psql "$url" -v ON_ERROR_STOP=1 -At -F $'\t' -c "$sql"
	else
		printf '%s\n' "$sql" | docker exec -i "$container_name" psql "$url" -v ON_ERROR_STOP=1 -At -F $'\t' -f -
	fi
}

run_pg_dump_schema() {
	local url="$1"

	if [[ "$have_local_pg_dump" == true ]]; then
		pg_dump -s --no-owner --no-privileges --exclude-table=schema_migrations "$url"
	else
		docker exec -i "$container_name" pg_dump -s --no-owner --no-privileges --exclude-table=schema_migrations "$url"
	fi
}

trim_output() {
	tr -d '[:space:]'
}

derive_database_url() {
	local source_url="$1"
	local database_name="$2"
	local prefix query base

	prefix="${source_url%%\?*}"
	query=""
	if [[ "$source_url" == *\?* ]]; then
		query="${source_url#*\?}"
	fi
	base="${prefix%/*}"

	if [[ -n "$query" ]]; then
		printf '%s/%s?%s\n' "$base" "$database_name" "$query"
	else
		printf '%s/%s\n' "$base" "$database_name"
	fi
}

sha256_file() {
	local path="$1"

	if command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$path" | awk '{print $1}'
	elif command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$path" | awk '{print $1}'
	else
		openssl dgst -sha256 "$path" | awk '{print $NF}'
	fi
}

ensure_metadata_table() {
	run_psql_query "$database_url" "
		CREATE TABLE IF NOT EXISTS schema_migrations (
		  version TEXT PRIMARY KEY,
		  filename TEXT NOT NULL UNIQUE,
		  checksum TEXT NOT NULL,
		  applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		);
	" >/dev/null
}

drop_database_quietly() {
	local database_name="$1"

	set +e
	run_psql_query "$admin_database_url" "
		SELECT pg_terminate_backend(pid)
		FROM pg_stat_activity
		WHERE datname = '$database_name'
		  AND pid <> pg_backend_pid();
		DROP DATABASE IF EXISTS $database_name;
	" >/dev/null 2>&1
	set -e
}

audit_schema() {
	local tmpdb canonical_dump current_dump diff_output tmp_url

	tmpdb="autolab_schema_audit_$(date +%s)_$RANDOM"
	canonical_dump="$(mktemp)"
	current_dump="$(mktemp)"
	diff_output="$(mktemp)"
	tmp_url="$(derive_database_url "$database_url" "$tmpdb")"

	cleanup() {
		rm -f "$canonical_dump" "$current_dump" "$diff_output"
		drop_database_quietly "$tmpdb"
	}
	trap 'cleanup; trap - RETURN' RETURN

	run_psql_query "$admin_database_url" "CREATE DATABASE $tmpdb;" >/dev/null

	for path in "${migration_files[@]}"; do
		cat "$path" | run_psql_stdin "$tmp_url" >/dev/null
	done

	run_pg_dump_schema "$tmp_url" | normalize_schema_dump > "$canonical_dump"
	run_pg_dump_schema "$database_url" | normalize_schema_dump > "$current_dump"

	if diff -u "$canonical_dump" "$current_dump" > "$diff_output"; then
		return 0
	fi

	cat "$diff_output"
	return 1
}

baseline_schema_migrations() {
	{
		printf 'BEGIN;\n'
		printf "SELECT pg_advisory_xact_lock(26041936);\n"
		for path in "${migration_files[@]}"; do
			local filename version checksum

			filename="$(basename "$path")"
			version="${filename%%_*}"
			checksum="$(sha256_file "$path")"
			printf "INSERT INTO schema_migrations (version, filename, checksum)\n"
			printf "VALUES ('%s', '%s', '%s')\n" "$version" "$filename" "$checksum"
			printf "ON CONFLICT (version) DO NOTHING;\n"
		done
		printf 'COMMIT;\n'
	} | run_psql_stdin "$database_url" >/dev/null
}

apply_recorded_migration() {
	local path="$1"
	local filename version checksum

	filename="$(basename "$path")"
	version="${filename%%_*}"
	checksum="$(sha256_file "$path")"

	{
		printf 'BEGIN;\n'
		printf "SELECT pg_advisory_xact_lock(26041936);\n"
		cat "$path"
		printf "\nINSERT INTO schema_migrations (version, filename, checksum)\n"
		printf "VALUES ('%s', '%s', '%s');\n" "$version" "$filename" "$checksum"
		printf 'COMMIT;\n'
	} | run_psql_stdin "$database_url" >/dev/null
}

metadata_count() {
	run_psql_query "$database_url" "SELECT COUNT(*) FROM schema_migrations;" | trim_output
}

public_table_count() {
	run_psql_query "$database_url" "
		SELECT COUNT(*)
		FROM pg_catalog.pg_tables
		WHERE schemaname = 'public'
		  AND tablename <> 'schema_migrations';
	" | trim_output
}

apply_mode() {
	local tracked_count live_table_count

	ensure_metadata_table
	tracked_count="$(metadata_count)"
	live_table_count="$(public_table_count)"

	if [[ "$tracked_count" == "0" && "$live_table_count" != "0" ]]; then
		echo "schema_migrations is empty; checking whether the live schema already matches migrations..."
		if audit_schema >/dev/null; then
			echo "live schema matches migrations; baselining schema_migrations"
			baseline_schema_migrations
		else
			echo "live schema does not match the canonical migration state" >&2
			echo "run $0 audit to inspect the diff, reconcile the database, then rerun migrate" >&2
			exit 1
		fi
	fi

	for path in "${migration_files[@]}"; do
		local filename version checksum existing_checksum

		filename="$(basename "$path")"
		version="${filename%%_*}"
		checksum="$(sha256_file "$path")"
		existing_checksum="$(run_psql_query "$database_url" "SELECT checksum FROM schema_migrations WHERE version = '$version';" | trim_output)"

		if [[ -n "$existing_checksum" ]]; then
			if [[ "$existing_checksum" != "$checksum" ]]; then
				echo "checksum mismatch for $filename: database has $existing_checksum, file has $checksum" >&2
				exit 1
			fi
			echo "skipping $filename"
			continue
		fi

		echo "applying $filename"
		apply_recorded_migration "$path"
	done

	echo "migrations are up to date"
}

audit_mode() {
	echo "auditing live schema against a clean migration build"
	if audit_schema; then
		echo "live schema matches migrations"
	else
		echo "live schema differs from migrations" >&2
		exit 1
	fi
}

cd "$repo_root"

case "$mode" in
apply)
	apply_mode
	;;
audit)
	audit_mode
	;;
esac
