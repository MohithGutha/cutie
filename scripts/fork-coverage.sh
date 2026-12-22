#!/bin/sh
# fork-coverage.sh COVERFILE BASE
#
# Fails when a coverage block on a line the fork adds or changes was run by no test.
# BASE is the upstream commit last merged, so upstream's own code keeps upstream's
# coverage while every line of the fork's is tested. COVERFILE comes from
#
#   go test -coverpkg=./... -coverprofile=COVERFILE ./...
#
# and the lines are those of `git diff BASE` on Go files other than tests, so run it from
# the repo, before committing as well as in CI:
#
#   scripts/fork-coverage.sh c.out "$(git merge-base HEAD upstream/main)"
set -eu

if [ $# -ne 2 ]; then
	echo "usage: $0 COVERFILE BASE" >&2
	exit 2
fi
cover=$1
base=$2
module=$(go list -m)
diff=$(mktemp)
trap 'rm -f "$diff"' EXIT
git diff -U0 --no-color --no-ext-diff "$base" -- '*.go' ':!*_test.go' >"$diff"
# A file git does not track yet is not in the diff: all of its lines are new.
git ls-files --others --exclude-standard -- '*.go' ':!*_test.go' | while IFS= read -r f; do
	printf '+++ b/%s\n@@ -0,0 +1,%d @@\n' "$f" "$(awk 'END { print NR }' "$f")"
done >>"$diff"

awk -v module="$module/" -v diff="$diff" '
FILENAME == diff {
	if (/^\+\+\+ /) { # +++ b/internal/ui/model.go, or /dev/null for a deleted file
		file = ($2 == "/dev/null") ? "" : substr($2, 3)
		next
	}
	if (/^@@ / && file != "") { # @@ -a,b +start,count @@: count is 1 when left out
		n = split(substr($3, 2), r, ",")
		count = (n == 1) ? 1 : r[2] + 0
		if (count > 0) {
			added[file] = added[file] " " r[1] "-" (r[1] + count - 1)
			lines += count
			if (!(file in seen)) { seen[file] = 1; files++ }
		}
	}
	next
}
FNR == 1 && /^mode:/ { next }
{
	# file:line.col,line.col statements count. -coverpkg lists a block once per test
	# binary, and it is covered when any of them ran it.
	block = $1
	if ($NF > 0) hit[block] = 1
	else if (!(block in hit)) hit[block] = 0
}
END {
	for (block in hit) {
		if (hit[block]) continue
		split(block, p, ":")
		file = p[1]
		if (index(file, module) == 1) file = substr(file, length(module) + 1)
		split(p[2], span, ",")
		split(span[1], from, ".")
		split(span[2], to, ".")
		k = split(added[file], ranges, " ")
		for (i = 1; i <= k; i++) {
			split(ranges[i], r, "-")
			if (from[1] + 0 <= r[2] + 0 && to[1] + 0 >= r[1] + 0) {
				print "not covered (fork line): " file ":" from[1] "-" to[1]
				bad++
				break
			}
		}
	}
	printf "%d uncovered fork blocks; %d fork lines in %d files\n", bad, lines, files
	exit (bad > 0)
}' "$diff" "$cover"
