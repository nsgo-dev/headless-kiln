#!/usr/bin/env bash
# Decides whether a pull request needs the Windows and macOS test legs, which run on the organization's shared hosted runners. It prints one reason per platform-sensitive change to stderr and, as its last stdout line, desktop=true or desktop=false. Any failure exits non-zero, and the workflow then runs every leg.
#
# Usage: desktop-scope.sh <base> <head>
#
# Test (ubuntu-latest) runs every test on every pull request, so a change can only fail on Windows or macOS alone if it reaches code that behaves differently there: files built for some systems only, the OS-facing standard library, the GPU, cgo, the module graph, checkout itself (eol rules, file names Windows or a case-insensitive file system cannot hold), or output pinned per architecture (macos-latest is the only arm64 leg; arm64 fuses multiply-adds). Pushes to main still run all three legs, so whatever slips past this list surfaces on the merged commit.
set -euo pipefail

base=$1
head=$2

goos='aix|android|darwin|dragonfly|freebsd|hurd|illumos|ios|js|linux|nacl|netbsd|openbsd|plan9|solaris|wasip1|windows|zos'
goarch='386|amd64|arm|arm64|arm64be|armbe|loong64|mips|mips64|mips64le|mipsle|ppc64|ppc64le|riscv64|s390x|wasm'
# unix and other are not file name constraints to Go, but this repository names its per-system files that way.
suffix_re="_(${goos}|${goarch}|unix|other)(_test)?\\.go\$"
build_re="^//(go:build|[[:space:]]*\\+build).*(^|[^A-Za-z0-9_])(${goos}|${goarch}|unix|cgo)([^A-Za-z0-9_]|\$)"
# Read over the whole file, at the base and at the head, so removing the last use still counts.
file_re='^import "C"|^[[:space:]]+"C"$|"os/exec"|"os/signal"|"syscall"|"golang\.org/x/sys/|runtime\.GOOS|runtime\.GOARCH'
# Read over the changed lines only: internal/cli/cli.go links the GPU backend but is edited mostly to register commands.
line_re='nsgo/gpu|(^|[^A-Za-z0-9_])gpu\.[A-Z]'
# Packages that exist to differ per system: the preview IPC endpoint (named pipe or Unix socket), the kilncli link and argv[0] dispatch, the GPU backend import, the kiln executable, and kiln gen's shell and upload handling.
dirs_re='^apps/kiln/(pkg/previewipc|pkg/kilncli|pkg/kiln/gpu|cmd/kiln|internal/gen)/'
native_re='\.(c|h|cc|cpp|cxx|hpp|m|mm|swift|s|S|syso)$'
# Names Windows cannot check out: reserved characters, a component ending in a dot or space, or a reserved device name.
winname_re='[:*?"<>|\\]|[. ]$|^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\..*)?$'

desktop=false
reason() {
	echo "desktop: $1" >&2
	desktop=true
}

# Fails on a revision git cannot resolve, so the caller falls back to every leg.
git rev-parse --verify --quiet "$base^{commit}" >/dev/null
git rev-parse --verify --quiet "$head^{commit}" >/dev/null

changes=$(git diff --no-renames --name-status "$base" "$head")

while IFS=$'\t' read -r status path; do
	[ -n "$path" ] || continue
	name=${path##*/}
	case $path in
	.github/*) reason "$path: CI configuration"; continue ;;
	esac
	case $name in
	go.mod | go.sum | go.work | go.work.sum) reason "$path: module graph"; continue ;;
	.gitattributes) reason "$path: checkout line endings"; continue ;;
	esac
	if [[ $path =~ $native_re ]]; then reason "$path: native source"; continue; fi
	if [[ $path =~ $dirs_re ]]; then reason "$path: per-system package"; continue; fi
	case $path in
	*/testdata/golden/*) reason "$path: golden output, checked on arm64"; continue ;;
	esac
	if [ "$status" = A ]; then
		lower=$(printf '%s' "$path" | tr '[:upper:]' '[:lower:]')
		IFS=/ read -r -a parts <<<"$lower"
		for part in "${parts[@]}"; do
			if [[ $part =~ $winname_re ]]; then reason "$path: name Windows cannot check out"; continue 2; fi
		done
	fi
	case $name in
	*.go) ;;
	*) continue ;;
	esac
	if [[ $name =~ $suffix_re ]]; then reason "$path: per-system file name"; continue; fi
	content=""
	if [ "$status" != A ]; then content=$(git show "$base:$path"); fi
	if [ "$status" != D ]; then content+=$'\n'$(git show "$head:$path"); fi
	if grep -Eq "$build_re" <<<"$content"; then reason "$path: system build constraint"; continue; fi
	if grep -Eq "$file_re" <<<"$content"; then reason "$path: OS, process or architecture API"; continue; fi
	# Captured first: under pipefail, grep -q closing the pipe early would make a match read as a miss.
	lines=$(git diff -U0 "$base" "$head" -- "$path" | sed -n '/^@@/,$p' | grep -E '^[-+]' || true)
	if grep -Eq "$line_re" <<<"$lines"; then reason "$path: GPU code"; continue; fi
done <<<"$changes"

# Two paths that differ only in case cannot both be checked out on Windows or on macOS's default file system.
collisions=$(git ls-tree -r --name-only "$head" | tr '[:upper:]' '[:lower:]' | sort | uniq -d)
if [ -n "$collisions" ]; then
	while IFS= read -r path; do reason "$path: paths differ only in case"; done <<<"$collisions"
fi

echo "desktop=$desktop"
