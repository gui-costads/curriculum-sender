#!/bin/sh
# Runs the Go tests. Meant to be run inside WSL/Linux (see CLAUDE.md):
#
#   sh scripts/test.sh               # unit tests
#   sh scripts/test.sh integration   # unit + integration tests (needs Postgres)
#
# For integration tests, DATABASE_URL_TEST is read from .env when it is not
# already set. Reading it here (instead of in the caller's command line)
# avoids shell-quoting differences between PowerShell, cmd and bash.
set -eu
cd "$(dirname "$0")/.."

if [ "${1:-}" = "integration" ]; then
	if [ -z "${DATABASE_URL_TEST:-}" ] && [ -f .env ]; then
		# cut -f2- keeps everything after the first "="; tr drops Windows CR.
		DATABASE_URL_TEST=$(grep -E '^DATABASE_URL_TEST=' .env | cut -d= -f2- | tr -d '\r')
		export DATABASE_URL_TEST
	fi
	exec go test -tags=integration ./...
fi

exec go test ./...
