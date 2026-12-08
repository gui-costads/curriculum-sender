#!/bin/sh
# Runs the Go tests. Meant to be run inside WSL/Linux (see CLAUDE.md):
#
#   sh scripts/test.sh               # unit tests
#   sh scripts/test.sh integration   # unit + integration tests (needs Postgres)
#   sh scripts/test.sh llm           # calls the real Claude API (costs tokens)
#
# Variables missing from the environment are read from .env. Reading them
# here (instead of in the caller's command line) avoids shell-quoting
# differences between PowerShell, cmd and bash.
set -eu
cd "$(dirname "$0")/.."

# from_env NAME exports NAME from .env when it is not already set.
from_env() {
	if eval "[ -z \"\${$1:-}\" ]" && [ -f .env ]; then
		# cut -f2- keeps everything after the first "="; tr drops Windows CR.
		value=$(grep -E "^$1=" .env | cut -d= -f2- | tr -d '\r') || true
		if [ -n "$value" ]; then
			export "$1=$value"
		fi
	fi
}

case "${1:-}" in
integration)
	from_env DATABASE_URL_TEST
	exec go test -tags=integration ./...
	;;
llm)
	from_env ANTHROPIC_API_KEY
	from_env ANTHROPIC_MODEL
	exec go test -tags=llm -count=1 -v -run Claude ./internal/infrastructure/llm/
	;;
esac

exec go test ./...
