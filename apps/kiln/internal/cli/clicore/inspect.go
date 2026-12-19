package clicore

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// parseIDs splits a comma-separated list of object ids, dropping blanks and repeats.
func ParseIDs(s string) ([]string, error) {
	var ids []string
	for part := range strings.SplitSeq(s, ",") {
		id := strings.TrimSpace(part)
		if id == "" {
			continue
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if s != "" && len(ids) == 0 {
		return nil, Usagef("-track %q names no object", s)
	}
	return ids, nil
}

func Round4(v float32) float64 {
	r := math.Round(float64(v)*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}

func FmtVec(v scenecore2.Vec) string {
	return fmt.Sprintf("[%g, %g, %g]", v[0], v[1], v[2])
}

func SortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
