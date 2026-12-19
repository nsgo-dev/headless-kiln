package scenecore3

import (
	"math"
)

type QuantVert struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type TopoEdge struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

func Round4Topo(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}
