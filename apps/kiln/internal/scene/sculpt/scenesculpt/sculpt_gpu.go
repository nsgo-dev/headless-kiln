package scenesculpt

import (
	"math"
)

// The records below are what kiln's GPU sculpt sampler reads (sceneclothedit2/sculpt_gpu.go and sculpt_gpu_wgsl.go).

// TubeGPUFloats is the number of float32s PackGPU writes for each sub-segment.
const TubeGPUFloats = 40

// PackGPU appends the tube's sub-segments to dst, TubeGPUFloats float32s each: a and b2; ba and curl; sa and inv; ds and ta; the radii and half-widths; the gather's flag, omega, depth and flare; its falloff, phase and wmin, and tb; na and qa; nb and qb; and the length along the tube to a, for a detail's flow, and b. A lens or ellipse sub-segment has -1 less its section and mitres (1 for an ellipse, 2 for a mitre at a, 4 for one at b) for curl, which no stadium has below 0. It also returns the factor the tube's gather scales its distance by, 1 without one.
func (t *compiledTube) PackGPU(dst []float32) ([]float32, float32) {
	arc := 0.0
	for i := range t.Segs {
		s := &t.Segs[i]
		var g [7]float32
		if s.g != nil {
			g = [7]float32{1, float32(s.g.omega), float32(s.g.depth), float32(s.g.flare), float32(s.g.falloff), float32(s.g.phase), float32(s.g.wmin)}
		}
		curl := float32(s.curl)
		if s.sec != tubeStadium {
			curl = -1
			if s.sec == tubeEllipse {
				curl--
			}
			if s.mitreA {
				curl -= 2
			}
			if s.mitreB {
				curl -= 4
			}
		}
		dst = append(dst,
			float32(s.A[0]), float32(s.A[1]), float32(s.A[2]), float32(s.B2),
			float32(s.Ba[0]), float32(s.Ba[1]), float32(s.Ba[2]), curl,
			float32(s.Sa[0]), float32(s.Sa[1]), float32(s.Sa[2]), float32(s.inv),
			float32(s.ds[0]), float32(s.ds[1]), float32(s.ds[2]), float32(s.ta),
			float32(s.Ra), float32(s.Rb), float32(s.Wa), float32(s.Wb),
			g[0], g[1], g[2], g[3], g[4], g[5], g[6], float32(s.tb),
			float32(s.na[0]), float32(s.na[1]), float32(s.na[2]), float32(s.qa),
			float32(s.nb[0]), float32(s.nb[1]), float32(s.nb[2]), float32(s.qb),
			float32(arc), float32(s.B[0]), float32(s.B[1]), float32(s.B[2]),
		)
		arc += math.Sqrt(s.B2)
	}
	scale := float32(1)
	if t.Gather != nil {
		scale = float32(t.Gather.inv)
	}
	return dst, scale
}

func f32Bits(v float64) uint32 { return math.Float32bits(float32(v)) }

// sculptGPUMaxCells is the most lattice cells of a detail's finest octave from its frame's origin that the GPU reads: farther out, float32 holds a point's place in its cell to less than a thousandth of the cell.
const sculptGPUMaxCells = 1 << 14

// PackGPU appends the detail's record to recs, whose length is a multiple of 4, and returns the vec4 it starts at, or 0 when no layer moves the surface, as when normals leaves the normal layers out of a detail of nothing else. region appends the primitive record of a layer's region and returns its index; segBase and segCount are the sub-segments of the primitive's own tube, which a tube flow follows; lo and hi are the box the field is read in. It reports false for noise so fine across that box that float32 cannot place a point in its cells.
func (c *CompiledDetail) PackGPU(recs []uint32, normals bool, region func(*CompiledPrim) uint32, segBase, segCount uint32, lo, hi [3]float64) ([]uint32, uint32, bool) {
	// far is how far, in the frame's units, the box reaches from the frame's origin or, folded, from its reflection.
	var far float64
	for k := range 3 {
		far += Sq(math.Abs(c.Origin[k]) + max(math.Abs(lo[k]), math.Abs(hi[k])))
	}
	far = math.Sqrt(far) / c.S
	var layers []uint32
	n := uint32(0)
	for i := range c.Layers {
		l := &c.Layers[i]
		if (l.Normal && !normals) || l.amp == 0 {
			continue
		}
		n++
		// kind is 0 for Perlin noise, 1 for stripes, 2 for a cellular pattern and 3 for cracks, and flags adds 4 for folding it into ridges, 8 for inverting it, 16 times the flow and 64 times the octaves.
		kind, fold := uint32(0), l.ridge
		switch l.Kind {
		case detailRidged:
			fold = true
		case detailStripes:
			kind = 1
		case detailVoronoi:
			kind, fold = 2, false
			if l.ridge {
				kind = 3
			}
		case detailCracks:
			kind, fold = 3, false
		}
		flags := kind | uint32(l.flow)<<4 | uint32(l.Octaves)<<6
		if fold {
			flags |= 4
		}
		if l.invert {
			flags |= 8
		}
		lac, gain := l.Lacunarity, l.gain
		if lac == 0 {
			lac = 2
		}
		if gain == 0 {
			gain = 0.5
		}
		dir := l.dir
		if l.flow != flowNone {
			dir = l.Fdir
		}
		d := [3]uint32{f32Bits(dir[0]), f32Bits(dir[1]), f32Bits(dir[2])}
		if l.flow == flowTube {
			d = [3]uint32{segBase, segCount, 0}
			if l.tube.Closed {
				d[2] = 1
			}
		}
		reach := far
		switch l.flow {
		case flowToward:
			reach += Norm3(l.Fdir) + l.fr
		case flowTube:
			last := len(l.Arc) - 1
			reach = max(reach, (l.Arc[last]+math.Sqrt(l.tube.Segs[last].B2))/c.S)
		}
		if reach*l.inv*math.Pow(lac, float64(l.Octaves-1)) > sculptGPUMaxCells {
			return recs, 0, false
		}
		reg := uint32(0)
		if l.Region != nil {
			reg = region(l.Region)
		}
		layers = append(layers,
			flags, f32Bits(l.amp), f32Bits(l.inv), f32Bits(lac),
			f32Bits(gain), f32Bits(l.squash), f32Bits(l.fr), f32Bits(l.Falloff),
			d[0], d[1], d[2], reg)
		for _, s := range l.seeds {
			layers = append(layers, uint32(s), uint32(s>>32))
		}
	}
	if n == 0 {
		return recs, 0, true
	}
	at := uint32(len(recs) / 4)
	meta := n << 3
	if c.fold >= 0 {
		meta |= uint32(c.fold)
	} else {
		meta |= 3
	}
	if c.rotated {
		meta |= 4
	}
	r := &c.rot
	recs = append(recs,
		f32Bits(c.Origin[0]), f32Bits(c.Origin[1]), f32Bits(c.Origin[2]), meta,
		f32Bits(r[0][0]), f32Bits(r[0][1]), f32Bits(r[0][2]), f32Bits(c.S),
		f32Bits(r[1][0]), f32Bits(r[1][1]), f32Bits(r[1][2]), f32Bits(c.MaxReach(normals)),
		f32Bits(r[2][0]), f32Bits(r[2][1]), f32Bits(r[2][2]), 0)
	return append(recs, layers...), at, true
}

// PackGPU appends the panel's record to recs, whose length is a multiple of 4, and returns the vec4 it starts at. It reports false for a panel conforming to a body, whose grid the GPU does not hold.
func (pn *compiledPanel) PackGPU(recs []uint32) ([]uint32, uint32, bool) {
	if pn.Body != nil || pn.pleats != nil || pn.hem > 0 {
		return recs, 0, false
	}
	at := uint32(len(recs) / 4)
	recs = append(recs,
		f32Bits(pn.half), f32Bits(pn.aspect), f32Bits(pn.Lip), f32Bits(pn.Scale),
		uint32(len(pn.Poly)), uint32(max(len(pn.Wrap)-1, 0)), uint32(max(len(pn.reach)-1, 0)), f32Bits(pn.roll),
		f32Bits(pn.Lo[0]), f32Bits(pn.Lo[1]), f32Bits(pn.Lo[2]), f32Bits(pn.skirt),
		f32Bits(pn.Hi[0]), f32Bits(pn.Hi[1]), f32Bits(pn.Hi[2]), 0)
	edge := func(a, b [2]float64) {
		recs = append(recs, f32Bits(a[0]), f32Bits(a[1]), f32Bits(b[0]), f32Bits(b[1]))
	}
	for i, b := range pn.Poly {
		edge(pn.Poly[(i+len(pn.Poly)-1)%len(pn.Poly)], b)
	}
	for k, b := range pn.Wrap {
		var off [2]float64
		if k > 0 {
			// The end of the edge from a to b as meridian computes it.
			a := pn.Wrap[k-1]
			dr, dy := b[0]-a[0], b[1]-a[1]
			l := math.Hypot(dr, dy)
			off = [2]float64{a[0] + dr/l*l - b[0], a[1] + dy/l*l - b[1]}
		}
		edge(b, off)
	}
	for k := 1; k < len(pn.reach); k++ {
		edge(pn.reach[k-1], pn.reach[k])
	}
	return recs, at, true
}
