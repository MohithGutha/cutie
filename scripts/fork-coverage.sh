#!/bin/sh
# fork-coverage.sh COVERFILE BASE
#
# Fails when a coverage block the fork changed was run by no test: one with a line the
# fork adds or changes, or one the fork deleted lines from. BASE is the upstream commit
# last merged, so upstream's own code keeps upstream's coverage while every change of
# the fork's is tested. COVERFILE comes from
#
#   go test -count=1 -coverpkg=./... -coverprofile=COVERFILE ./...
#
# and the changes are those of `git diff BASE` on Go files other than tests, files git
# does not track yet included. Run it anywhere in the repo, before committing as well
# as in CI:
#
#   scripts/fork-coverage.sh c.out "$(git merge-base HEAD upstream/main)"
set -eu

if [ $# -ne 2 ]; then
	echo "usage: $0 COVERFILE BASE" >&2
	exit 2
fi
cover=$1
base=$2
case $cover in
/*) ;;
*) cover=$PWD/$cover ;;
esac
# Paths in the diff, the file list and the coverage profile all start at the top of the
# repo, and the options below pin what git's config could change: prefixes, renames,
# quoting of unusual names, and paths relative to a subfolder.
cd "$(git rev-parse --show-toplevel)"
module=$(go list -m)
diff=$(mktemp)
trap 'rm -f "$diff"' EXIT
git -c core.quotePath=false diff -U0 --no-color --no-ext-diff --no-textconv --no-relative \
	--src-prefix=a/ --dst-prefix=b/ --find-renames "$base" -- '*.go' ':!*_test.go' >"$diff"
# A file git does not track yet is not in the diff: all of its lines are new.
git -c core.quotePath=false ls-files --others --exclude-standard -- '*.go' ':!*_test.go' |
	while IFS= read -r f; do
		printf '+++ b/%s\n@@ -0,0 +1,%d @@\n' "$f" "$(awk 'END { print NR }' "$f")"
	done >>"$diff"

awk -v module="$module/" -v diff="$diff" '
FILENAME == diff {
	if (/^\+\+\+ /) { # +++ b/internal/ui/model.go, or /dev/null for a deleted file
		file = ($0 == "+++ /dev/null") ? "" : substr($0, 7)
		sub(/\t$/, "", file) # git ends a name that has a space with a tab
		next
	}
	if (/^@@ / && file != "") { # @@ -a,b +start,count @@: count is 1 when left out
		n = split(substr($3, 2), r, ",")
		count = (n == 1) ? 1 : r[2] + 0
		if (count > 0) {
			added[file] = added[file] " " r[1] "-" (r[1] + count - 1)
			lines += count
		} else { # lines deleted after line start
			deleted[file] = deleted[file] " " r[1]
			deletions++
		}
		if (!(file in seen)) { seen[file] = 1; files++ }
	}
	next
}
FNR == 1 && /^mode:/ { next }
{
	# path:line.col,line.col statements count, where the path may hold spaces. -coverpkg
	# lists a block once per test binary, and it is covered when any of them ran it.
	block = $0
	sub(/ [0-9]+ [0-9]+$/, "", block)
	if ($NF > 0) hit[block] = 1
	else if (!(block in hit)) hit[block] = 0
}
END {
	for (block in hit) {
		if (hit[block]) continue
		match(block, /:[0-9]+\.[0-9]+,[0-9]+\.[0-9]+$/)
		file = substr(block, 1, RSTART - 1)
		if (index(file, module) == 1) file = substr(file, length(module) + 1)
		split(substr(block, RSTART + 1), span, ",")
		split(span[1], from, ".")
		split(span[2], to, ".")
		changed = 0
		k = split(added[file], ranges, " ")
		for (i = 1; i <= k && !changed; i++) {
			split(ranges[i], r, "-")
			changed = from[1] + 0 <= r[2] + 0 && to[1] + 0 >= r[1] + 0
		}
		k = split(deleted[file], at, " ")
		for (i = 1; i <= k && !changed; i++) # the block held the lines on both sides
			changed = from[1] + 0 <= at[i] + 0 && to[1] + 0 >= at[i] + 1
		if (changed) {
			print "not covered (fork change): " file ":" from[1] "-" to[1]
			bad++
		}
	}
	printf "%d uncovered fork blocks; %d fork lines and %d deletions in %d files\n", bad, lines, deletions, files
	exit (bad > 0)
}' "$diff" "$cover"
