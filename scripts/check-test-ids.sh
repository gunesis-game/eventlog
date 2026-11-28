#!/usr/bin/env bash
# Checks that every Go test names the acceptance scenario it verifies, as the
# Testing Standard requires and docs/project/testing-strategy.md#test-traceability
# defines.
#
# A test complies when the first line of the comment directly above its
# `func TestXxx(t *testing.T)` starts with a comma-separated list of IDs
# followed by a colon, for example:
#
#   // MD-07, R-02: two devices' changes converge.
#   // API-03/04/06, D-050: ...
#
# The list must contain at least one acceptance ID that exists in
# docs/project/acceptance.md. `API-03/04/06` is shorthand for API-03, API-04 and
# API-06. Decision IDs (D-NNN) may appear in the list but do not satisfy it.
#
# Tests that do not comply must be listed in
# docs/project/test-traceability-backlog.md. The check fails when a
# non-compliant test is missing from the backlog, or when the backlog lists a
# test that now complies or no longer exists, so the backlog only shrinks.
#
# Usage: scripts/check-test-ids.sh            check (exit 1 on failure)
#        scripts/check-test-ids.sh --list     print every non-compliant test
set -u

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root" || exit 2
acceptance="docs/project/acceptance.md"
backlog="docs/project/test-traceability-backlog.md"

known="$(mktemp)"
found="$(mktemp)"
listed="$(mktemp)"
trap 'rm -f "$known" "$found" "$listed"' EXIT

# Acceptance IDs are the first column of the acceptance tables.
sed -nE 's/^\| ([A-Z]+-[0-9]{2}) \|.*/\1/p' "$acceptance" | sort -u >"$known"

# Print "path TestName" for every test whose comment does not comply.
git ls-files '*_test.go' | while read -r file; do
	awk -v file="$file" -v known="$known" '
		BEGIN { while ((getline id < known) > 0) ok[id] = 1 }
		/^\/\// { if (first == "") first = $0; next }
		/^func Test[A-Za-z0-9_]*\(t \*testing\.T\)/ {
			name = $2; sub(/\(.*/, "", name)
			if (!complies(first)) print file " " name
			first = ""; next
		}
		{ first = "" }
		function complies(line,    list, n, items, i, item, prefix, parts, j, good) {
			if (line !~ /^\/\/ [A-Z]/) return 0
			list = substr(line, 4)
			if (index(list, ":") == 0) return 0
			list = substr(list, 1, index(list, ":") - 1)
			n = split(list, items, /, /)
			good = 0
			for (i = 1; i <= n; i++) {
				item = items[i]
				if (item ~ /^D-[0-9][0-9][0-9](\/D-[0-9][0-9][0-9])*$/) continue
				if (item !~ /^[A-Z]+-[0-9][0-9](\/[0-9][0-9])*$/) return 0
				prefix = item; sub(/-.*/, "", prefix)
				split(substr(item, length(prefix) + 2), parts, /\//)
				for (j in parts) {
					if (!((prefix "-" parts[j]) in ok)) return 0
				}
				good = 1
			}
			return good
		}
	' "$file"
done | sort >"$found"

if [ "${1:-}" = "--list" ]; then
	cat "$found"
	exit 0
fi

# Backlog rows are "| `path` | `TestName` | classification |".
sed -nE 's/^\| `([^`]+)` \| `([^`]+)` \|.*/\1 \2/p' "$backlog" | sort >"$listed"

status=0
missing="$(comm -23 "$found" "$listed")"
stale="$(comm -13 "$found" "$listed")"
if [ -n "$missing" ]; then
	echo "Tests that name no acceptance ID and are not in $backlog:"
	echo "$missing" | sed 's/^/  /'
	status=1
fi
if [ -n "$stale" ]; then
	echo "Backlog entries that now comply or no longer exist (remove them from $backlog):"
	echo "$stale" | sed 's/^/  /'
	status=1
fi
if [ "$status" -eq 0 ]; then
	echo "Test traceability: $(wc -l <"$found" | tr -d ' ') backlog tests, no new untraced tests."
fi
exit "$status"
