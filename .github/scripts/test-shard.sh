#!/usr/bin/env bash
# Prints the packages that one of several machines tests, one import path a line and the slowest first, so that the shards of a list hold each of its packages exactly once and take about equally long.
#
# Usage: test-shard.sh <shard> <shards> <package pattern>... (from apps/kiln, with Go on PATH; shard counts from 1)
#
# test-seconds.txt beside this script lists the packages that take 5 seconds or more, as "<seconds> <path under apps/kiln>": each goes to the shard with the least to do. Every other package, a new one too, goes to a shard chosen by its name, which keeps it in the same shard, and so beside its cached result, when packages come and go. The seconds only balance the shards, so a stale figure makes a run slower and never drops a package; refresh them from the "ok" lines of a run on main when one shard keeps finishing well after the others.
set -euo pipefail

shard=$1 shards=$2
shift 2
# Captured first, so a pattern that does not load fails here.
packages=$(go list "$@")

LC_ALL=C awk -v shard="$shard" -v shards="$shards" '
	FNR == NR { if (NF == 2) seconds[$2] = $1; next }
	{
		sub(/\r$/, "")
		if ($0 == "") next
		short = $0
		sub(/^.*\/apps\/kiln\//, "", short)
		if (short in seconds) {
			# Insertion sort: slowest first, then by name.
			for (i = ++slow; i > 1 && (seconds[short] > cost[i-1] || seconds[short] == cost[i-1] && $0 < path[i-1]); i--) {
				cost[i] = cost[i-1]
				path[i] = path[i-1]
			}
			cost[i] = seconds[short]
			path[i] = $0
			next
		}
		hash = 0
		for (i = 1; i <= length(short); i++) hash = (hash * 31 + index(letters, substr(short, i, 1))) % 1000003
		home = hash % shards + 1
		load[home]++
		if (home == shard) quick[++quicks] = $0
	}
	BEGIN { letters = "abcdefghijklmnopqrstuvwxyz0123456789_-/.ABCDEFGHIJKLMNOPQRSTUVWXYZ" }
	END {
		for (i = 1; i <= slow; i++) {
			least = 1
			for (s = 2; s <= shards; s++) if (load[s] + 0 < load[least] + 0) least = s
			load[least] += cost[i]
			if (least == shard) print path[i]
		}
		for (i = 1; i <= quicks; i++) print quick[i]
		for (s = 1; s <= shards; s++) printf "shard %d: about %d package seconds\n", s, load[s] > "/dev/stderr"
	}
' "${BASH_SOURCE[0]%/*}/test-seconds.txt" - <<<"$packages"
