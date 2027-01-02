#!/usr/bin/env bash
# Decides which test legs besides Linux on amd64 a pull request needs, and which packages each of them tests. It prints one reason per platform-sensitive change to stderr and these lines to stdout: per leg, the go test patterns it runs in apps/kiln, empty when it is not needed, and whether the macOS leg also tests apps/preview:
#
#   macos=./pkg/previewipc/... ./pkg/kilncli/... ./internal/gen
#   macos_preview=false
#   windows=./...
#   arm64=
#
# Usage: desktop-scope.sh <base> <head>, from the repository root with <head> checked out. Any failure exits non-zero, and the workflow then runs every leg.
#
# Test (ubuntu-latest) runs every test a pull request can alter (affected.sh), so a change can only fail elsewhere if it reaches code that behaves differently there:
#
# - macOS, whose minutes cost the most: files built for it, cgo, the GPU (Metal), raw system calls and runtime.GOOS branches, and the packages that exist to differ per system. It tests only those packages. Processes and signals behave there as on Linux, so os/exec alone does not count.
# - Windows: the same, plus processes and signals, checkout itself (eol rules, file names it cannot hold). It tests every changed package.
# - arm64: golden output and code that names the architecture, as arm64 fuses multiply-adds. Go's output depends on GOARCH and not on the system, so a Linux arm64 machine checks it instead of a Mac. It tests every changed package.
#
# A change to CI, the module graph or line endings can break any package: Windows and arm64 then run the whole suite. Pushes to main run the whole suite on macOS, Windows and Linux, so whatever slips past this list surfaces on the merged commit.
set -euo pipefail

base=$1
head=$2

app=apps/kiln
per_system='./pkg/previewipc/... ./pkg/kilncli/...'

# unix and other are not file name constraints to Go, but this repository names its per-system files that way.
mac_suffix_re='_(darwin|ios|unix|other)(_[a-z0-9]+)?\.go$'
win_suffix_re='_(windows|other)(_[a-z0-9]+)?\.go$'
arm_suffix_re='_arm64(_test)?\.go$'
mac_build_re='^//(go:build|[[:space:]]*\+build).*(^|[^A-Za-z0-9_])(darwin|ios|unix|cgo)([^A-Za-z0-9_]|$)'
win_build_re='^//(go:build|[[:space:]]*\+build).*(^|[^A-Za-z0-9_])(windows|unix|cgo)([^A-Za-z0-9_]|$)'
arm_build_re='^//(go:build|[[:space:]]*\+build).*(^|[^A-Za-z0-9_])(arm64|amd64)([^A-Za-z0-9_]|$)'
# Read over the whole file, at the base and at the head, so removing the last use still counts.
system_re='^import "C"|^[[:space:]]+"C"$|"syscall"|"golang\.org/x/sys/|runtime\.GOOS'
process_re='"os/exec"|"os/signal"'
# Read over the changed lines only: internal/cli/cli.go links the GPU backend but is edited mostly to register commands, and most commands report runtime.GOARCH in their JSON.
gpu_re='nsgo/gpu|(^|[^A-Za-z0-9_])gpu\.[A-Z]'
arch_re='runtime\.GOARCH'
# Packages that exist to differ per system: the preview IPC endpoint (named pipe or Unix socket), the kilncli link and argv[0] dispatch, the GPU backend import, the kiln executable, and kiln gen's shell and upload handling.
dirs_re='^apps/kiln/(pkg/previewipc|pkg/kilncli|pkg/kiln/gpu|cmd/kiln|internal/gen)/'
native_re='\.(c|h|cc|cpp|cxx|hpp|m|mm|swift|s|S|syso)$'
# Names Windows cannot check out: reserved characters, a component ending in a dot or space, or a reserved device name.
winname_re='[:*?"<>|\\]|[. ]$|^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\..*)?$'

macos=false macos_preview=false windows=false arm64=false everything=false
mac_paths=()

# need <reason> <path> <leg>...
need() {
	local why=$1 path=$2 leg
	shift 2
	echo "$*: $path: $why" >&2
	for leg in "$@"; do
		case $leg in
		macos)
			macos=true
			mac_paths+=("$path")
			# The viewer is where the module graph's NSGo and the system's windowing meet.
			case $path in apps/preview/* | */go.mod | */go.sum | .github/*) macos_preview=true ;; esac
			;;
		windows) windows=true ;;
		arm64) arm64=true ;;
		esac
	done
}

# Prints the packages under apps/kiln holding the paths read from stdin.
packages() {
	local path dir
	while IFS= read -r path; do
		case $path in "$app"/*) ;; *) continue ;; esac
		dir=$(dirname "$path")
		# A golden or fixture under testdata belongs to the package above it, or, where that directory holds no package, as internal/cli, to the packages below it that share it.
		case $dir in
		*/testdata | */testdata/*)
			dir=${dir%%/testdata*}
			if [ -d "$dir" ] && ! compgen -G "$dir/*.go" >/dev/null; then
				echo ".${dir#"$app"}/..."
				continue
			fi
			;;
		esac
		while [ "$dir" != "$app" ] && ! compgen -G "$dir/*.go" >/dev/null; do dir=$(dirname "$dir"); done
		if compgen -G "$dir/*.go" >/dev/null; then echo ".${dir#"$app"}"; fi
	done | sort -u | tr '\n' ' '
}

# Fails on a revision git cannot resolve, so the caller falls back to every leg.
git rev-parse --verify --quiet "$base^{commit}" >/dev/null
git rev-parse --verify --quiet "$head^{commit}" >/dev/null

changes=$(git diff --no-renames --name-status "$base" "$head")

while IFS=$'\t' read -r status path; do
	[ -n "$path" ] || continue
	name=${path##*/}
	case $path in
	.github/workflows/ci.yml | .github/scripts/desktop-scope.sh | .github/scripts/test-shard.sh) everything=true; need "CI configuration" "$path" macos windows arm64; continue ;;
	.github/*) continue ;;
	esac
	case $name in
	go.mod | go.sum | go.work | go.work.sum) everything=true; need "module graph" "$path" macos windows arm64; continue ;;
	.gitattributes) everything=true; need "checkout line endings" "$path" windows; continue ;;
	esac
	if [ "$status" = A ]; then
		lower=$(printf '%s' "$path" | tr '[:upper:]' '[:lower:]')
		IFS=/ read -r -a parts <<<"$lower"
		for part in "${parts[@]}"; do
			if [[ $part =~ $winname_re ]]; then need "name Windows cannot check out" "$path" windows; break; fi
		done
	fi
	if [[ $path =~ $native_re ]]; then need "native source" "$path" macos windows arm64; continue; fi
	if [[ $path =~ $dirs_re ]]; then need "per-system package" "$path" macos windows; continue; fi
	case $path in
	*/testdata/golden/* | */testdata/golden-*/*) need "golden output" "$path" arm64; continue ;;
	esac
	case $name in
	*.go) ;;
	*) continue ;;
	esac
	if [[ $name =~ $mac_suffix_re ]]; then need "per-system file name" "$path" macos; fi
	if [[ $name =~ $win_suffix_re ]]; then need "per-system file name" "$path" windows; fi
	if [[ $name =~ $arm_suffix_re ]]; then need "per-architecture file name" "$path" arm64; fi
	content=""
	if [ "$status" != A ]; then content=$(git show "$base:$path"); fi
	if [ "$status" != D ]; then content+=$'\n'$(git show "$head:$path"); fi
	if grep -Eq "$mac_build_re" <<<"$content"; then need "system build constraint" "$path" macos; fi
	if grep -Eq "$win_build_re" <<<"$content"; then need "system build constraint" "$path" windows; fi
	if grep -Eq "$arm_build_re" <<<"$content"; then need "architecture build constraint" "$path" arm64; fi
	if grep -Eq "$system_re" <<<"$content"; then need "system API" "$path" macos windows; fi
	if grep -Eq "$process_re" <<<"$content"; then need "process API" "$path" windows; fi
	# Captured first: under pipefail, grep -q closing the pipe early would make a match read as a miss.
	lines=$(git diff --no-renames -U0 "$base" "$head" -- "$path" | sed -n '/^@@/,$p' | grep -E '^[-+]' || true)
	if grep -Eq "$gpu_re" <<<"$lines"; then need "GPU code" "$path" macos windows; fi
	if grep -Eq "$arch_re" <<<"$lines"; then need "architecture" "$path" arm64; fi
done <<<"$changes"

# Two paths that differ only in case cannot both be checked out on Windows or on macOS's default file system.
collisions=$(git ls-tree -r --name-only "$head" | tr '[:upper:]' '[:lower:]' | sort | uniq -d)
if [ -n "$collisions" ]; then
	while IFS= read -r path; do need "paths differ only in case" "$path" macos windows; done <<<"$collisions"
fi

changed=./...
if [ "$everything" = false ]; then changed="$per_system $(git diff --no-renames --name-only "$base" "$head" | packages)"; fi

echo "macos=$(if [ "$macos" = true ]; then echo "$per_system $(printf '%s\n' "${mac_paths[@]}" | packages)"; fi)"
echo "macos_preview=$macos_preview"
echo "windows=$(if [ "$windows" = true ]; then echo "$changed"; fi)"
echo "arm64=$(if [ "$arm64" = true ]; then echo "$changed"; fi)"
