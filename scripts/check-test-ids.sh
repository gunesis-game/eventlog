#!/usr/bin/env bash
# docs/code/scripts.md#check-test-idssh
set -u

root="$(cd "$(dirname "$0")/.." && pwd)"
cd "$root" || exit 2
acceptance="docs/project/acceptance.md"
backlog="docs/project/test-traceability-backlog.md"

known="$(mktemp)"
scan="$(mktemp)"
found="$(mktemp)"
listed="$(mktemp)"
named="$(mktemp)"
claimed="$(mktemp)"
trap 'rm -f "$known" "$scan" "$found" "$listed" "$named" "$claimed"' EXIT

sed -nE 's/^\| ([A-Z]+-[0-9]{2}) \|.*/\1/p' "$acceptance" | sort -u >"$known"

git ls-files --cached --others --exclude-standard '*_test.go' | while read -r file; do
	awk -v file="$file" -v known="$known" '
		BEGIN { while ((getline id < known) > 0) ok[id] = 1 }
		{ sub(/\r$/, "") }
		/^\/\// { if (first == "") first = $0; next }
		/^func (Test[A-Za-z0-9_]*\(t \*testing\.T\)|Example[A-Za-z0-9_]*\(\))/ {
			name = $2; sub(/\(.*/, "", name)
			if (!complies(first, name)) print "N " file " " name
			first = ""; next
		}
		{ first = "" }
		function complies(line, name,    list, n, items, i, item, prefix, parts, j, good, pairs) {
			if (line !~ /^\/\/ [A-Z]/) return 0
			list = substr(line, 4)
			n = split(list, items, /, /)
			good = 0
			pairs = ""
			for (i = 1; i <= n; i++) {
				item = items[i]
				if (item ~ /^D-[0-9][0-9][0-9](\/D-[0-9][0-9][0-9])*$/) continue
				if (item !~ /^[A-Z]+-[0-9][0-9](\/[0-9][0-9])*$/) return 0
				prefix = item; sub(/-.*/, "", prefix)
				split(substr(item, length(prefix) + 2), parts, /\//)
				for (j in parts) {
					if (!((prefix "-" parts[j]) in ok)) return 0
					pairs = pairs "P " prefix "-" parts[j] " " name "\n"
				}
				good = 1
			}
			if (good) printf "%s", pairs
			return good
		}
	' "$file"
done >"$scan"

sed -n 's/^N //p' "$scan" | sort >"$found"
sed -n 's/^P //p' "$scan" | sort -u >"$named"

case "${1:-}" in
--list)
	cat "$found"
	exit 0
	;;
--pairs)
	cat "$named"
	exit 0
	;;
esac

sed -nE 's/^\| `([^`]+)` \| `([^`]+)` \|.*/\1 \2/p' "$backlog" | sort >"$listed"

status=0
columns="$(awk -F'|' '/^\| [A-Z]+-[0-9][0-9] \|/ { sub(/\r$/, ""); if (NF != 6) { gsub(/ /, "", $2); print $2 } }' "$acceptance")"
awk -F'|' '/^\| [A-Z]+-[0-9][0-9] \|/ {
	sub(/\r$/, "")
	if (NF != 6) next
	id = $2; gsub(/ /, "", id)
	cell = $5
	while (match(cell, /`[^`]+`/)) {
		print id " " substr(cell, RSTART + 1, RLENGTH - 2)
		cell = substr(cell, RSTART + RLENGTH)
	}
}' "$acceptance" | sort -u >"$claimed"

missing="$(comm -23 "$found" "$listed")"
stale="$(comm -13 "$found" "$listed")"
unlisted="$(comm -23 "$named" "$claimed")"
unnamed="$(comm -13 "$named" "$claimed")"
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
if [ -n "$columns" ]; then
	echo "Scenarios in $acceptance without exactly four columns (ID, Scenario, Pass condition, Tests):"
	echo "$columns" | sed 's/^/  /'
	status=1
fi
if [ -n "$unlisted" ]; then
	echo "Tests that name a scenario whose Tests column in $acceptance does not list them (scenario, test):"
	echo "$unlisted" | sed 's/^/  /'
	status=1
fi
if [ -n "$unnamed" ]; then
	echo "Tests listed in $acceptance that do not name that scenario or do not exist (scenario, test):"
	echo "$unnamed" | sed 's/^/  /'
	status=1
fi
if [ "$status" -eq 0 ]; then
	echo "Test traceability: $(wc -l <"$found" | tr -d ' ') backlog tests, no new untraced tests, and every scenario lists exactly the tests that name it."
fi
exit "$status"
