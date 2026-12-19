package authormeshbook

import (
	"math"
	"slices"
)

// Seam stitching: where one smooth surface is cut into two lightmap charts, the texels either side of the cut are sampled at different points, so bilinear lookups along the cut disagree and the seam shows. Following Sloan's "Stitching" (as Bakery's seam fixer and Unity's Stitch Seams do), points along every such edge are sampled bilinearly in both charts, and the texels those samples read are solved by least squares so both lookups match while staying near their baked values.

const (
	// lbSeamCosLimit is the cosine of the largest angle between the two sides' vertex normals at which an edge counts as one smooth surface; harder edges are lit differently on purpose.
	lbSeamCosLimit = 0.9
	// lbSeamSamplesPerTexel is the number of points sampled along an edge per texel of its longer side.
	lbSeamSamplesPerTexel = 4
	// lbSeamPrior weighs keeping each texel near its baked value against matching the two sides.
	lbSeamPrior = 1e-4
	// lbSeamMaxIter bounds the conjugate-gradient iterations of each channel's solve.
	lbSeamMaxIter = 1000
)

// LightmapSeamReport summarizes seam stitching. Errors are the differences in luminance, in the lightmap's encoding, between bilinear lookups on the two sides of the seams, before and after stitching.
type LightmapSeamReport struct {
	Edges          int     `json:"edges"`
	SamplePoints   int     `json:"samplePoints"`
	Texels         int     `json:"texels"`
	MaxErrorBefore float64 `json:"maxErrorBefore"`
	MaxErrorAfter  float64 `json:"maxErrorAfter"`
	RMSErrorBefore float64 `json:"rmsErrorBefore"`
	RMSErrorAfter  float64 `json:"rmsErrorAfter"`
}

// lbSeam is one edge shared in 3D by two charts' triangles, with each side's lightmap UVs at its two ends.
type lbSeam struct {
	a0, a1, b0, b1 [2]float64
}

// lbSeamEdge is one triangle edge keyed by its quantized end positions, low end first.
type lbSeamEdge struct {
	lo, hi   [3]int64
	uvLo     [2]float64
	uvHi     [2]float64
	nLo, nHi [3]float64
}

func lbPosLess(a, b [3]int64) bool {
	for i := range 3 {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

// lbFindSeams returns every edge two triangles share in 3D, with matching vertex normals at both ends, where their lightmap UVs differ.
func lbFindSeams(tris []LbTri, sceneDiag float64) []lbSeam {
	q := lbPosQuantum(sceneDiag)
	edges := make([]lbSeamEdge, 0, len(tris)*3)
	for i := range tris {
		t := &tris[i]
		for k := range 3 {
			p0, uv0, n0 := t.corner(k)
			p1, uv1, n1 := t.corner((k + 1) % 3)
			e := lbSeamEdge{lo: lbQuantPos(p0, q), hi: lbQuantPos(p1, q), uvLo: uv0, uvHi: uv1, nLo: n0, nHi: n1}
			if e.lo == e.hi {
				continue
			}
			if lbPosLess(e.hi, e.lo) {
				e.lo, e.hi = e.hi, e.lo
				e.uvLo, e.uvHi = e.uvHi, e.uvLo
				e.nLo, e.nHi = e.nHi, e.nLo
			}
			edges = append(edges, e)
		}
	}
	slices.SortStableFunc(edges, func(a, b lbSeamEdge) int {
		switch {
		case lbPosLess(a.lo, b.lo):
			return -1
		case lbPosLess(b.lo, a.lo):
			return 1
		case lbPosLess(a.hi, b.hi):
			return -1
		case lbPosLess(b.hi, a.hi):
			return 1
		}
		return 0
	})
	const uvEps = 1e-6
	sameUV := func(a, b [2]float64) bool { return math.Abs(a[0]-b[0]) <= uvEps && math.Abs(a[1]-b[1]) <= uvEps }
	var seams []lbSeam
	for start := 0; start < len(edges); {
		end := start + 1
		for end < len(edges) && edges[end].lo == edges[start].lo && edges[end].hi == edges[start].hi {
			end++
		}
		group := edges[start:end]
		used := make([]bool, len(group))
		for a := range group {
			for b := a + 1; b < len(group) && !used[a]; b++ {
				if used[b] {
					continue
				}
				ea, eb := &group[a], &group[b]
				if LbDot3(ea.nLo, eb.nLo) < lbSeamCosLimit || LbDot3(ea.nHi, eb.nHi) < lbSeamCosLimit {
					continue
				}
				used[a], used[b] = true, true
				if sameUV(ea.uvLo, eb.uvLo) && sameUV(ea.uvHi, eb.uvHi) {
					continue // an edge inside one chart
				}
				seams = append(seams, lbSeam{a0: ea.uvLo, a1: ea.uvHi, b0: eb.uvLo, b1: eb.uvHi})
			}
		}
		start = end
	}
	return seams
}

// lbBilinear returns the four texels a bilinear lookup of uv reads in a size x size lightmap and their weights, clamping at the borders.
func lbBilinear(uv [2]float64, size int) ([4]int, [4]float64) {
	x := uv[0]*float64(size) - 0.5
	y := uv[1]*float64(size) - 0.5
	x0, y0 := math.Floor(x), math.Floor(y)
	fx, fy := x-x0, y-y0
	clamp := func(v int) int { return min(max(v, 0), size-1) }
	ix0, iy0 := clamp(int(x0)), clamp(int(y0))
	ix1, iy1 := clamp(int(x0)+1), clamp(int(y0)+1)
	return [4]int{iy0*size + ix0, iy0*size + ix1, iy1*size + ix0, iy1*size + ix1},
		[4]float64{(1 - fx) * (1 - fy), fx * (1 - fy), (1 - fx) * fy, fx * fy}
}

// lbSeamRow is one sample point: the bilinear weights of side A minus those of side B over the solve's unknowns, so its dot product with the texels is the seam's mismatch there.
type lbSeamRow struct {
	v [8]int32
	w [8]float64
}

// lbStitchSeams stitches every seam of tris in place across the light, AO and direct buffers and returns its report and the texels it changed. Unless linear is set the light and direct texels are matched as they are written, sRGB-encoded, since that is the space an 8-bit texture is filtered in.
func lbStitchSeams(tris []LbTri, size int, sceneDiag float64, linear bool, light [][3]float64, ao []float64, direct [][3]float64) (*LightmapSeamReport, []int) {
	seams := lbFindSeams(tris, sceneDiag)
	rep := &LightmapSeamReport{Edges: len(seams)}
	if len(seams) == 0 {
		return rep, nil
	}
	varOf := map[int]int32{}
	var texels []int
	variable := func(idx int) int32 {
		if v, ok := varOf[idx]; ok {
			return v
		}
		v := int32(len(texels))
		varOf[idx] = v
		texels = append(texels, idx)
		return v
	}
	var rows []lbSeamRow
	fs := float64(size)
	for _, s := range seams {
		lenPx := max(math.Hypot((s.a1[0]-s.a0[0])*fs, (s.a1[1]-s.a0[1])*fs), math.Hypot((s.b1[0]-s.b0[0])*fs, (s.b1[1]-s.b0[1])*fs))
		n := max(2, int(math.Ceil(lenPx*lbSeamSamplesPerTexel)))
		for k := range n {
			t := (float64(k) + 0.5) / float64(n)
			ua := [2]float64{s.a0[0] + (s.a1[0]-s.a0[0])*t, s.a0[1] + (s.a1[1]-s.a0[1])*t}
			ub := [2]float64{s.b0[0] + (s.b1[0]-s.b0[0])*t, s.b0[1] + (s.b1[1]-s.b0[1])*t}
			ia, wa := lbBilinear(ua, size)
			ib, wb := lbBilinear(ub, size)
			var r lbSeamRow
			for c := range 4 {
				r.v[c], r.w[c] = variable(ia[c]), wa[c]
				r.v[4+c], r.w[4+c] = variable(ib[c]), -wb[c]
			}
			rows = append(rows, r)
		}
	}
	rep.SamplePoints = len(rows)
	rep.Texels = len(texels)

	enc, dec := LinearToSRGBChannel, SrgbToLinearChannel
	if linear {
		enc, dec = LbClamp01, LbClamp01
	}
	lum := func(c [3]float64) float64 { return 0.2126*enc(c[0]) + 0.7152*enc(c[1]) + 0.0722*enc(c[2]) }
	nv := len(texels)
	x := make([]float64, nv)
	measure := func() (maxErr, rms float64) {
		for i, idx := range texels {
			x[i] = lum(light[idx])
		}
		for _, r := range rows {
			d := 0.0
			for c := range 8 {
				d += r.w[c] * x[r.v[c]]
			}
			maxErr = max(maxErr, math.Abs(d))
			rms += d * d
		}
		return maxErr, math.Sqrt(rms / float64(len(rows)))
	}
	rep.MaxErrorBefore, rep.RMSErrorBefore = measure()

	type channel struct {
		get func(int) float64
		set func(int, float64)
	}
	var channels []channel
	for _, buf := range [][][3]float64{light, direct} {
		for c := range 3 {
			channels = append(channels, channel{
				func(i int) float64 { return enc(buf[i][c]) },
				func(i int, v float64) { buf[i][c] = dec(v) },
			})
		}
	}
	channels = append(channels, channel{func(i int) float64 { return ao[i] }, func(i int, v float64) { ao[i] = LbClamp01(v) }})
	x0 := make([]float64, nv)
	for _, ch := range channels {
		for i, idx := range texels {
			x0[i] = ch.get(idx)
		}
		lbSolveSeams(rows, x0, x)
		for i, idx := range texels {
			ch.set(idx, x[i])
		}
	}
	rep.MaxErrorAfter, rep.RMSErrorAfter = measure()
	return rep, texels
}

// lbSolveSeams writes into x the minimizer of sum over rows of (row . x)^2 + lbSeamPrior * |x - x0|^2, by conjugate gradients on its normal equations (A^T A + lbSeamPrior I) x = lbSeamPrior x0 starting from x0.
func lbSolveSeams(rows []lbSeamRow, x0, x []float64) {
	n := len(x0)
	apply := func(in, out []float64) {
		for i := range out {
			out[i] = lbSeamPrior * in[i]
		}
		for _, r := range rows {
			d := 0.0
			for c := range 8 {
				d += r.w[c] * in[r.v[c]]
			}
			for c := range 8 {
				out[r.v[c]] += r.w[c] * d
			}
		}
	}
	copy(x, x0)
	res := make([]float64, n)
	p := make([]float64, n)
	ap := make([]float64, n)
	apply(x, ap)
	rr, bb := 0.0, 0.0
	for i := range n {
		b := lbSeamPrior * x0[i]
		res[i] = b - ap[i]
		p[i] = res[i]
		rr += res[i] * res[i]
		bb += b * b
	}
	tol := max(bb, 1e-300) * 1e-20
	for range lbSeamMaxIter {
		if rr <= tol {
			return
		}
		apply(p, ap)
		pap := 0.0
		for i := range n {
			pap += p[i] * ap[i]
		}
		if pap <= 0 {
			return
		}
		alpha := rr / pap
		next := 0.0
		for i := range n {
			x[i] += alpha * p[i]
			res[i] -= alpha * ap[i]
			next += res[i] * res[i]
		}
		beta := next / rr
		rr = next
		for i := range n {
			p[i] = res[i] + beta*p[i]
		}
	}
}
