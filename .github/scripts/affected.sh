#!/usr/bin/env bash
# Prints the packages whose tests or vet a change can alter, one import path a line, or ./... when it can alter any of them. Reads the changed paths, relative to the repository root, one a line.
#
# Usage: git diff --no-renames --name-only <base> <head> | affected.sh (from apps/kiln, with Go on PATH and <head> checked out)
#
# A package is affected when it or anything it or its tests import, directly or not, holds a changed file. A file that is not Go counts for every package above it, as one of them may embed it or read it as testdata. Packages whose tests read files outside their own directory, such as examples, docs or another package's testdata, or run the go command, always count: no import says what they read. main tests every package (main.yml), so what slips past this shows on the merged commit.
set -euo pipefail

app=apps/kiln
changed=$(mktemp)
readers=$(mktemp)
trap 'rm -f "$changed" "$readers"' EXIT
module=$(go list -m)

while IFS= read -r path; do
	case $path in
	.github/workflows/ci.yml | .github/scripts/affected.sh | .github/scripts/test-shard.sh | "$app"/go.mod | "$app"/go.sum)
		echo ./... >&3
		exit 0
		;;
	"$app"/*) ;;
	*) continue ;;
	esac
	dir=$(dirname "${path#"$app"/}")
	case $path in
	*.go) echo "$module/$dir" ;;
	*)
		while [ "$dir" != . ]; do
			echo "$module/$dir"
			dir=$(dirname "$dir")
		done
		;;
	esac
done 3>&1 > "$changed"

# shellcheck disable=SC2016 # The backtick is part of the pattern.
# Without a match grep exits 1, which means the pattern is stale.
grep -rlE --include='*_test.go' '["`/]\.\.["`/]|runtime\.Caller|os\.Getwd|exec\.Command[A-Za-z]*\([^)]*"(go|git)"' . | xargs -n 1 dirname | sort -u | sed "s|^\.|$module|" > "$readers"

go list -test -f '{{.ImportPath}}|{{join .Deps "|"}}' ./... | awk -v changed="$changed" -v readers="$readers" '
	BEGIN {
		FS = "|"
		while ((getline line < changed) > 0) hit[line] = 1
		while ((getline line < readers) > 0) always[line] = 1
	}
	{
		# A test lists as "pkg.test", and as "pkg [pkg.test]" and "pkg_test [pkg.test]".
		for (i = 1; i <= NF; i++) sub(/ .*/, "", $i)
		name = $1
		sub(/(_test|\.test)$/, "", name)
		if (!(name in affected)) { affected[name] = name in always; order[++n] = name }
		if (affected[name]) next
		for (i = 1; i <= NF; i++) if ($i in hit) { affected[name] = 1; next }
	}
	END { for (i = 1; i <= n; i++) if (affected[order[i]]) print order[i] }
'
