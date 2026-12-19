package scenecore2

// fpRect is an axis-aligned rectangle in metres on the XZ plane.
type FpRect struct {
	X0, Z0, X1, Z1 float64 `json:"-" yaml:"-" xml:"-"`
}

func (r FpRect) Empty() bool { return r.X1 <= r.X0+1e-9 || r.Z1 <= r.Z0+1e-9 }

func (r FpRect) Overlaps(o FpRect) bool {
	return r.X0 < o.X1-1e-9 && o.X0 < r.X1-1e-9 && r.Z0 < o.Z1-1e-9 && o.Z0 < r.Z1-1e-9
}

func (r FpRect) Contains(x, z float64) bool { return x > r.X0 && x < r.X1 && z > r.Z0 && z < r.Z1 }

func (r FpRect) Grow(d float64) FpRect { return FpRect{r.X0 - d, r.Z0 - d, r.X1 + d, r.Z1 + d} }

func (r FpRect) Center() (float64, float64) { return (r.X0 + r.X1) / 2, (r.Z0 + r.Z1) / 2 }
