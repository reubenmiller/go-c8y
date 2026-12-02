#!/usr/bin/env bash
# Builds every example module under examples/ (each has its own go.mod, which
# points at this checkout with a replace directive) and checks that its go.mod
# and go.sum are tidy. The build is read-only (-mod=readonly), so a missing or
# stale go.sum entry fails instead of being fixed on the fly. Examples without
# a go.mod are packages of the root module, built by "go build ./...".
set -euo pipefail
cd "$(dirname "$0")/../.."

# an inherited GOFLAGS=-mod=mod would hide a stale go.mod or go.sum
unset GOFLAGS
export GOWORK=off

status=0
count=0
while IFS= read -r gomod; do
	dir=$(dirname "$gomod")
	count=$((count + 1))
	echo "== $dir"
	if ! (cd "$dir" && go build -mod=readonly ./... && go vet -mod=readonly ./...); then
		echo "error: $dir does not build" >&2
		status=1
	fi
	if ! (cd "$dir" && go mod tidy -diff); then
		echo "error: $dir/go.mod or go.sum is not tidy; run 'go mod tidy' in $dir" >&2
		status=1
	fi
done < <(find examples -name go.mod | sort)

echo "checked $count example module(s)"
exit $status
