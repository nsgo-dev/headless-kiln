package scenecore

import (
	"math"
	"strconv"
)

// uniqueName returns name, or fallback when name is empty, made unique in used with a _2, _3 suffix, and records it.
func UniqueName(used map[string]bool, name, fallback string) string {
	if name == "" {
		name = fallback
	}
	out := name
	for n := 2; used[out]; n++ {
		out = name + "_" + strconv.Itoa(n)
	}
	used[out] = true
	return out
}

// usdFloat writes v as the shortest decimal that names its float32 value, without a negative zero.
func UsdFloat(v float32) string {
	if v == 0 || v != v {
		return "0"
	}
	if math.IsInf(float64(v), 0) {
		if v > 0 {
			return "inf"
		}
		return "-inf"
	}
	return strconv.FormatFloat(float64(v), 'g', -1, 32)
}
