package clispatial

import (
	"math"
	"strings"
)

// The steps after the model turn it into a game asset, each by running another kiln command through sub on the newest model, p.cur.

// joinNums writes numbers as a comma-separated flag value.
func JoinNums(fs []float64) string {
	parts := make([]string, len(fs))
	for i, f := range fs {
		parts[i] = Num(f)
	}
	return strings.Join(parts, ",")
}

// vec3 writes a point as a flag value.
func Vec3(x, y, z float64) string {
	r := func(f float64) string { return Num(math.Round(f*1e4) / 1e4) }
	return r(x) + "," + r(y) + "," + r(z)
}
