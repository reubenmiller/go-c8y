#!/usr/bin/env bash
# Fails when a public package exposes a resty type in an exported signature or
# field, embeds the internal HTTP core (which would promote its client), or
# gives a service method type parameters (services must stay mockable). Comment lines (indented by 4 spaces in `go doc` output) are ignored.
# There is no exception: Client.Resty() was removed, so no exported signature,
# field or error value names resty.
set -euo pipefail

status=0

# Utility packages which are internal to the module (round 4, PR 4a): they
# have no importer outside the SDK and no exported signature names their types,
# so they must not come back under pkg/ (the frozen surface of v2).
moved=(
	"pkg/proxy internal/pkg/proxy"
	"pkg/matcher internal/pkg/matcher"
	"pkg/wsurl internal/pkg/wsurl"
	"pkg/wsconnadapter internal/pkg/wsconnadapter"
	"pkg/zipUtilities internal/pkg/ziputil"
	"pkg/tools/microservice_builder internal/tools/microservice_builder"
)
for entry in "${moved[@]}"; do
	old=${entry%% *}
	new=${entry##* }
	if [ -e "$old" ]; then
		echo "$old is back under pkg/: it moved to $new and must stay internal"
		status=1
	fi
done
# Deleted: nothing imported them.
for old in pkg/encoding pkg/encrypt pkg/mapbuilder; do
	if [ -e "$old" ]; then
		echo "$old was deleted (no importer) and must not come back under pkg/"
		status=1
	fi
done
for pkg in $(go list ./pkg/... | grep -v '/internal/'); do
	matches=$(go doc -all "$pkg" 2>/dev/null \
		| grep -E 'resty\.' \
		| grep -vE '^    ' || true)
	if [ -n "$matches" ]; then
		echo "resty type in public API of $pkg:"
		echo "$matches" | sed 's/^/  /'
		status=1
	fi
	embedded=$(go doc -all "$pkg" 2>/dev/null \
		| grep -E $'(struct ?\\{ ?httpcore\\.|^\t+httpcore\\.[A-Za-z]+[[:space:]]*$)' || true)
	generic=$(go doc -all "$pkg" 2>/dev/null \
		| grep -E '^func \([a-z]+ \*?Service\) [A-Za-z0-9_]+\[' || true)
	if [ -n "$generic" ]; then
		echo "service method with type parameters in $pkg (services must stay mockable through interfaces):"
		echo "$generic" | sed 's/^/  /'
		status=1
	fi
	if [ -n "$embedded" ]; then
		echo "internal httpcore type embedded in public API of $pkg:"
		echo "$embedded" | sed 's/^/  /'
		status=1
	fi
done

if [ "$status" -eq 0 ]; then
	echo "No resty types, embedded httpcore types, or generic service methods in the public API."
fi
exit "$status"
