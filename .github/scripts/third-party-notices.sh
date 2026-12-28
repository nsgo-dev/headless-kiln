#!/usr/bin/env bash
# Prints the third-party notices the release archives carry beside LICENSE: the license file of every package under apps/ that ports or follows code under another license, then the license files of every module the two binaries link, Go's own included. Binary redistribution under the BSD, MIT, TOST and Apache licenses those carry requires their notices to travel with the binaries.
#
# Usage: third-party-notices.sh > THIRD_PARTY_NOTICES.txt (from the repository root, with Go on PATH)
set -euo pipefail

rule() { printf '\n%s\n%s\n\n' "================================================================================" "$1"; }

echo "Third-party notices for Kiln. Kiln itself is licensed under the Apache License, Version 2.0 (see LICENSE)."

# Package license files, which name what each package ports and carry the original licenses.
while IFS= read -r f; do
	rule "${f%/LICENSE}"
	cat "$f"
done < <(find apps -name LICENSE -not -path '*/testdata/*' | LC_ALL=C sort)

rule "Go (the standard library and runtime linked into both binaries)"
cat "$(go env GOROOT)/LICENSE"

# The modules both binaries link, outside this repository, each with the license, copying and notice files at its root.
mods=$(for m in kiln:./cmd/kiln preview:./cmd/kiln-preview; do
	(cd "apps/${m%%:*}" && go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}@{{.Version}} {{.Dir}}{{end}}{{end}}' "${m#*:}")
done | grep -v '^github.com/nsgo-dev/headless-kiln/' | LC_ALL=C sort -u)
while read -r mod dir; do
	files=$(find "$dir" -maxdepth 1 -type f \( -iname 'LICENSE*' -o -iname 'UNLICENSE*' -o -iname 'LICENCE*' -o -iname 'COPYING*' -o -iname 'NOTICE*' \) | LC_ALL=C sort)
	if [ -z "$files" ]; then
		echo "third-party-notices: $mod has no license file at its root" >&2
		exit 1
	fi
	rule "$mod"
	for f in $files; do
		cat "$f"
	done
done <<< "$mods"
