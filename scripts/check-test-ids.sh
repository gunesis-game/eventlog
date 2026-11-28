#!/usr/bin/env bash
# docs/code/scripts.md#check-test-idssh
set -u

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root" || exit 2
acceptance="docs/project/acceptance.md"
backlog="docs/project/test-traceability-backlog.md"

known="$(mktemp)"
found="$(mktemp)"
listed="$(mktemp)"
trap 'rm -f "$known" "$found" "$listed"' EXIT

sed -nE 's/^\| ([A-Z]+-[0-9]{2}) \|.*/\1/p' "$acceptance" | sort -u >"$known"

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
			sub(/\r$/, "", line)
			if (line !~ /^\/\/ [A-Z]/) return 0
			list = substr(line, 4)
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
