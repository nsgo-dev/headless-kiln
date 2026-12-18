package scene

// scatterLayerRule is one placement layer's limits, shared by kiln ecosystem's and kiln biome's preset layers and the user-written layers of kiln scatter -rules. Each placer reads the fields that apply to it: ecosystem sizes layers by per100M2 and biome by baseCount, both bound elevation by normalized height, and scatter -rules by count or density and absolute heights.
type scatterLayerRule struct {
	per100M2       float64 // base target instances per 100 m^2 at density 1.0
	baseCount      int     // base instance count at density 1.0
	minSpacing     float64 // Poisson-disk minimum spacing in metres between instances of the layer
	minNormH       float64 // minimum normalized elevation [0, 1]
	maxNormH       float64 // maximum normalized elevation [0, 1]
	minSlopeDeg    float64 // minimum slope angle from +Y in degrees
	maxSlopeDeg    float64 // maximum slope angle from +Y in degrees
	waterClearance float64 // minimum vertical clearance above water level in metres
	scaleMin       float64
	scaleMax       float64
	normalAlign    float64 // 0 = upright (+Y), 1 = full terrain surface normal
}

// scatterDisc is the XZ clearance a placed instance claims: a tree trunk, a boulder's footprint, or any rules layer's footprint scaled with the instance.
type scatterDisc struct {
	x, z   float64
	radius float64
}

// within reports whether (x, z) lies closer than radius plus margin to the disc's centre.
func (d scatterDisc) within(x, z, margin float64) bool {
	dx := x - d.x
	dz := z - d.z
	r := d.radius + margin
	return dx*dx+dz*dz < r*r
}

// insideAnyDisc reports whether (x, z) lies inside any of discs.
func insideAnyDisc(x, z float64, discs []scatterDisc) bool {
	for _, d := range discs {
		if d.within(x, z, 0) {
			return true
		}
	}
	return false
}

// scatterOptions returns the ScatterPoints options the rule's spacing, slope, scale and alignment limits set.
func (r scatterLayerRule) scatterOptions() ScatterOptions {
	return ScatterOptions{
		MinDist:     r.minSpacing,
		MinSlopeDeg: r.minSlopeDeg,
		MaxSlopeDeg: r.maxSlopeDeg,
		MaxSlopeSet: true,
		ScaleMin:    r.scaleMin,
		ScaleMax:    r.scaleMax,
		NormalAlign: r.normalAlign,
	}
}
