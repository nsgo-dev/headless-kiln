package scenescatter

// scatterLayerRule is one placement layer's limits, shared by kiln ecosystem's and kiln gen kit biome's preset layers and the user-written layers of kiln scatter -rules. Each placer reads the fields that apply to it: ecosystem sizes layers by per100M2 and biome by baseCount, both bound elevation by normalized height, and scatter -rules by count or density and absolute heights.
type ScatterLayerRule struct {
	Per100M2       float64 `json:"-" yaml:"-" xml:"-"` // base target instances per 100 m^2 at density 1.0
	BaseCount      int     `json:"-" yaml:"-" xml:"-"` // base instance count at density 1.0
	MinSpacing     float64 `json:"-" yaml:"-" xml:"-"` // Poisson-disk minimum spacing in metres between instances of the layer
	MinNormH       float64 `json:"-" yaml:"-" xml:"-"` // minimum normalized elevation [0, 1]
	MaxNormH       float64 `json:"-" yaml:"-" xml:"-"` // maximum normalized elevation [0, 1]
	MinSlopeDeg    float64 `json:"-" yaml:"-" xml:"-"` // minimum slope angle from +Y in degrees
	MaxSlopeDeg    float64 `json:"-" yaml:"-" xml:"-"` // maximum slope angle from +Y in degrees
	WaterClearance float64 `json:"-" yaml:"-" xml:"-"` // minimum vertical clearance above water level in metres
	ScaleMin       float64 `json:"-" yaml:"-" xml:"-"`
	ScaleMax       float64
	NormalAlign    float64 // 0 = upright (+Y), 1 = full terrain surface normal
}

// scatterDisc is the XZ clearance a placed instance claims: a tree trunk, a boulder's footprint, or any rules layer's footprint scaled with the instance.
type ScatterDisc struct {
	X, Z   float64 `json:"-" yaml:"-" xml:"-"`
	Radius float64
}

// within reports whether (x, z) lies closer than radius plus margin to the disc's centre.
func (d ScatterDisc) Within(x, z, margin float64) bool {
	dx := x - d.X
	dz := z - d.Z
	r := d.Radius + margin
	return dx*dx+dz*dz < r*r
}

// insideAnyDisc reports whether (x, z) lies inside any of discs.
func InsideAnyDisc(x, z float64, discs []ScatterDisc) bool {
	for _, d := range discs {
		if d.Within(x, z, 0) {
			return true
		}
	}
	return false
}

// scatterOptions returns the ScatterPoints options the rule's spacing, slope, scale and alignment limits set.
func (r ScatterLayerRule) ScatterOptions() ScatterOptions {
	return ScatterOptions{
		MinDist:     r.MinSpacing,
		MinSlopeDeg: r.MinSlopeDeg,
		MaxSlopeDeg: r.MaxSlopeDeg,
		MaxSlopeSet: true,
		ScaleMin:    r.ScaleMin,
		ScaleMax:    r.ScaleMax,
		NormalAlign: r.NormalAlign,
	}
}
