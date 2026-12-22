package scenesculpt

// TubeGPUFloats is the number of float32s PackGPU writes for each sub-segment.
const TubeGPUFloats = 28

// PackGPU appends the tube's sub-segments to dst, TubeGPUFloats float32s each, in the layout kiln's GPU sculpt sampler reads (sceneclothedit2/sculpt_gpu.go), and the factor its gather scales the distance by, 1 without one. It appends nothing and reports false when a sub-segment has a lens or ellipse section, which that sampler does not evaluate.
func (t *compiledTube) PackGPU(dst []float32) ([]float32, float32, bool) {
	for i := range t.Segs {
		if t.Segs[i].sec != tubeStadium {
			return dst, 0, false
		}
	}
	for i := range t.Segs {
		s := &t.Segs[i]
		var g [8]float32
		if s.g != nil {
			g = [8]float32{1, float32(s.g.omega), float32(s.g.depth), float32(s.g.flare), float32(s.g.falloff), float32(s.g.phase), float32(s.g.wmin), 0}
		}
		dst = append(dst,
			float32(s.A[0]), float32(s.A[1]), float32(s.A[2]), float32(s.B2),
			float32(s.Ba[0]), float32(s.Ba[1]), float32(s.Ba[2]), float32(s.curl),
			float32(s.Sa[0]), float32(s.Sa[1]), float32(s.Sa[2]), float32(s.inv),
			float32(s.ds[0]), float32(s.ds[1]), float32(s.ds[2]), float32(s.ta),
			float32(s.Ra), float32(s.Rb), float32(s.Wa), float32(s.Wb),
			g[0], g[1], g[2], g[3], g[4], g[5], g[6], float32(s.tb),
		)
	}
	scale := float32(1)
	if t.Gather != nil {
		scale = float32(t.Gather.inv)
	}
	return dst, scale, true
}
