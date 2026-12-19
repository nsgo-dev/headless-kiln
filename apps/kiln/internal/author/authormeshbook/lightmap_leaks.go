package authormeshbook

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// Light-leak checks of a baked lightmap: texels whose sample point sits inside geometry (Unity's backface tolerance, Bakery's leak check), texels whose chart passes under an occluder within the texel's footprint, charts two of which write the same texel, and charts sampled below the target texel density (Unreal Engine's lightmap density view).

const (
	// lbLeakRays is the number of hemisphere rays a texel casts to find back faces around its sample point.
	lbLeakRays = 16
	// lbLeakBackfaceShare is the share of hemisphere rays hitting a back face above which a texel samples inside geometry: Unity's default backface tolerance of 90% front faces.
	lbLeakBackfaceShare = 0.1
	// lbLeakTangentRays is the number of rays a texel casts along its surface to find the occluders its footprint crosses.
	lbLeakTangentRays = 8
	// lbUndersampledRatio is the share of the target texel density below which a chart counts as under-sampled.
	lbUndersampledRatio = 0.5
	// lbLeakSeedSalt separates the leak check's random sequence from the bake's.
	lbLeakSeedSalt = 0x6c65616b
)

// Per-texel finding bits, drawn in the debug overlay.
const (
	lbFlagInside uint8 = 1 << iota
	lbFlagStraddle
	lbFlagOverlap
	lbFlagUndersampled
	lbFlagFixed
	lbFlagSeam
)

// LightmapLeakReport summarizes the light-leak checks of a BakeLightmap run.
type LightmapLeakReport struct {
	// LeakDistance is the ray length in world units within which a back face makes a texel's sample point count as inside geometry.
	LeakDistance float64 `json:"leakDistance"`
	// TargetTexelsPerUnit is the texel density charts are held to: the requested one, or the area-weighted median of the charts.
	TargetTexelsPerUnit float64 `json:"targetTexelsPerUnit"`
	// InsideTexels counts texels whose sample point sits inside or behind geometry.
	InsideTexels int `json:"insideTexels"`
	// PushedTexels counts inside texels whose sample point FixLeaks moved out to the nearest outside face.
	PushedTexels int `json:"pushedTexels,omitempty"`
	// FilledTexels counts inside texels FixLeaks filled from their valid neighbours when no outside face was near.
	FilledTexels int `json:"filledTexels,omitempty"`
	// StraddleTexels counts texels whose footprint crosses an occluder their chart passes under.
	StraddleTexels int `json:"straddleTexels"`
	// OverlapTexels counts texels covered by more than one chart.
	OverlapTexels int `json:"overlapTexels"`
	// OverlappingChartPairs counts the pairs of charts that write the same texels.
	OverlappingChartPairs int `json:"overlappingChartPairs"`
	// UndersampledCharts counts charts below half the target texel density.
	UndersampledCharts int `json:"undersampledCharts"`
	// OverlapPairs lists the pairs of charts that write the same texels.
	OverlapPairs []LightmapOverlapPair `json:"overlapPairs,omitempty"`
	// Meshes holds the findings of every baked mesh part, in bake order.
	Meshes []LightmapMeshLeaks `json:"meshes"`
}

// LightmapMeshLeaks is one baked mesh part's light-leak findings.
type LightmapMeshLeaks struct {
	Mesh               string `json:"mesh"`
	Part               int    `json:"part"`
	Charts             int    `json:"charts"`
	Texels             int    `json:"texels"`
	InsideTexels       int    `json:"insideTexels"`
	FixedTexels        int    `json:"fixedTexels,omitempty"`
	StraddleTexels     int    `json:"straddleTexels"`
	OverlapTexels      int    `json:"overlapTexels"`
	UndersampledCharts int    `json:"undersampledCharts"`
	// Findings lists the charts with any finding, by their index within the mesh part.
	Findings []LightmapChartLeaks `json:"findings,omitempty"`
}

// LightmapChartLeaks is one lightmap chart's light-leak findings.
type LightmapChartLeaks struct {
	Chart          int     `json:"chart"`
	Texels         int     `json:"texels"`
	TexelsPerUnit  float64 `json:"texelsPerUnit"`
	Undersampled   bool    `json:"undersampled,omitempty"`
	InsideTexels   int     `json:"insideTexels,omitempty"`
	FixedTexels    int     `json:"fixedTexels,omitempty"`
	StraddleTexels int     `json:"straddleTexels,omitempty"`
	OverlapTexels  int     `json:"overlapTexels,omitempty"`
}

// LightmapOverlapPair is two charts that cover the same texel centres, and how many.
type LightmapOverlapPair struct {
	A      LightmapChartRef `json:"a"`
	B      LightmapChartRef `json:"b"`
	Texels int              `json:"texels"`
}

// LightmapChartRef names a chart of a mesh part.
type LightmapChartRef struct {
	Mesh  string `json:"mesh"`
	Part  int    `json:"part"`
	Chart int    `json:"chart"`
}

// lbChart is one lightmap chart: triangles of a mesh part joined by edges whose positions and UVs both match.
type lbChart struct {
	mesh      int32
	index     int     // index within the mesh part
	worldArea float64 // world-space surface area
	uvArea    float64 // area in normalized UV space
}

// texelsPerUnit returns the chart's lightmap texel density for a size x size lightmap, or 0 for a chart without UV area.
func (c *lbChart) texelsPerUnit(size int) float64 {
	if c.worldArea <= 1e-18 || c.uvArea <= 0 {
		return 0
	}
	return math.Sqrt(c.uvArea*float64(size)*float64(size)) / math.Sqrt(c.worldArea)
}

// lbVertKey identifies a triangle corner by its quantized position and, for chart labelling, its quantized lightmap UV.
type lbVertKey struct {
	p  [3]int64
	uv [2]int64
}

func lbQuantPos(p [3]float64, q float64) [3]int64 {
	return [3]int64{int64(math.Round(p[0] / q)), int64(math.Round(p[1] / q)), int64(math.Round(p[2] / q))}
}

func lbQuantUV(uv [2]float64) [2]int64 {
	return [2]int64{int64(math.Round(uv[0] * 1e6)), int64(math.Round(uv[1] * 1e6))}
}

func lbVertKeyLess(a, b lbVertKey) bool {
	for i := range 3 {
		if a.p[i] != b.p[i] {
			return a.p[i] < b.p[i]
		}
	}
	if a.uv[0] != b.uv[0] {
		return a.uv[0] < b.uv[0]
	}
	return a.uv[1] < b.uv[1]
}

// lbPosQuantum is the distance within which two corners count as one position: split vertices of one surface.
func lbPosQuantum(sceneDiag float64) float64 {
	return max(sceneDiag*1e-6, 1e-9)
}

func (t *LbTri) corner(k int) ([3]float64, [2]float64, [3]float64) {
	switch k {
	case 0:
		return t.P0, t.uv0, t.n0
	case 1:
		return t.P1, t.uv1, t.n1
	default:
		return t.P2, t.uv2, t.n2
	}
}

// lbLabelCharts sets every triangle's chart, joining triangles of one mesh part that share an edge with the same positions and UVs, and returns the charts in order of their first triangle.
func lbLabelCharts(tris []LbTri, sceneDiag float64) []lbChart {
	q := lbPosQuantum(sceneDiag)
	parent := make([]int32, len(tris))
	for i := range parent {
		parent[i] = int32(i)
	}
	var find func(int32) int32
	find = func(x int32) int32 {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	type edgeKey struct {
		mesh int32
		a, b lbVertKey
	}
	first := make(map[edgeKey]int32, len(tris)*3/2)
	for i := range tris {
		t := &tris[i]
		var keys [3]lbVertKey
		for k := range 3 {
			p, uv, _ := t.corner(k)
			keys[k] = lbVertKey{p: lbQuantPos(p, q), uv: lbQuantUV(uv)}
		}
		for k := range 3 {
			a, b := keys[k], keys[(k+1)%3]
			if lbVertKeyLess(b, a) {
				a, b = b, a
			}
			ek := edgeKey{mesh: t.mesh, a: a, b: b}
			if j, ok := first[ek]; ok {
				ri, rj := find(int32(i)), find(j)
				if ri != rj {
					if ri < rj {
						parent[rj] = ri
					} else {
						parent[ri] = rj
					}
				}
				continue
			}
			first[ek] = int32(i)
		}
	}
	var charts []lbChart
	rootChart := make(map[int32]int32)
	perMesh := map[int32]int{}
	for i := range tris {
		t := &tris[i]
		r := find(int32(i))
		c, ok := rootChart[r]
		if !ok {
			c = int32(len(charts))
			rootChart[r] = c
			charts = append(charts, lbChart{mesh: t.mesh, index: perMesh[t.mesh]})
			perMesh[t.mesh]++
		}
		t.chart = c
		ch := &charts[c]
		ch.worldArea += 0.5 * LbLen3(LbCross3(t.E1, t.E2))
		ch.uvArea += 0.5 * math.Abs((t.uv1[0]-t.uv0[0])*(t.uv2[1]-t.uv0[1])-(t.uv2[0]-t.uv0[0])*(t.uv1[1]-t.uv0[1]))
	}
	return charts
}

// orientedNormal returns the triangle's face normal turned to the side its vertex normals face, which is the side light arrives from.
func (t *LbTri) orientedNormal() [3]float64 {
	if LbDot3(t.geoN, LbAdd3(LbAdd3(t.n0, t.n1), t.n2)) < 0 {
		return LbScale3(t.geoN, -1)
	}
	return t.geoN
}

// hit returns the nearest triangle accept takes along the ray orig + t*dir for t in (0, tMax), and its distance; with firstOnly it returns the first one found.
func (b *lbBVH) hit(orig, dir [3]float64, tMax float64, accept func(*LbTri) bool, firstOnly bool) (*LbTri, float64) {
	if len(b.nodes) == 0 {
		return nil, 0
	}
	var invDir [3]float64
	for a := range 3 {
		if math.Abs(dir[a]) < 1e-18 {
			invDir[a] = math.Inf(1)
		} else {
			invDir[a] = 1.0 / dir[a]
		}
	}
	var best *LbTri
	bestT := tMax
	var stack [64]int32
	sp := 1
	for sp > 0 {
		sp--
		node := &b.nodes[stack[sp]]
		if !lbRayAABB(orig, invDir, node.bmin, node.bmax, 0, bestT) {
			continue
		}
		if node.count > 0 {
			start := int(node.left)
			for i := start; i < start+int(node.count); i++ {
				tri := &b.tris[i]
				if !accept(tri) {
					continue
				}
				if t, ok := lbRayTriT(orig, dir, tri, 0, bestT); ok {
					best, bestT = tri, t
					if firstOnly {
						return best, bestT
					}
				}
			}
			continue
		}
		if sp+2 <= len(stack) {
			stack[sp] = node.left
			stack[sp+1] = node.right
			sp += 2
		}
	}
	return best, bestT
}

// lbRayTriT is a two-sided Möller-Trumbore ray-triangle test returning the hit distance t, and whether t lies in (tMin, tMax).
func lbRayTriT(orig, dir [3]float64, tri *LbTri, tMin, tMax float64) (float64, bool) {
	pvec := LbCross3(dir, tri.E2)
	det := LbDot3(tri.E1, pvec)
	if math.Abs(det) < 1e-12 {
		return 0, false
	}
	invDet := 1.0 / det
	tvec := LbSub3(orig, tri.P0)
	u := LbDot3(tvec, pvec) * invDet
	if u < -1e-6 || u > 1.0+1e-6 {
		return 0, false
	}
	qvec := LbCross3(tvec, tri.E1)
	v := LbDot3(dir, qvec) * invDet
	if v < -1e-6 || u+v > 1.0+1e-6 {
		return 0, false
	}
	t := LbDot3(tri.E2, qvec) * invDet
	return t, t > tMin && t < tMax
}

// lbLeakJob holds what the per-texel leak checks read.
type lbLeakJob struct {
	size       int
	texels     []lbTexel
	tris       []LbTri
	charts     []lbChart
	bvh        *lbBVH
	leakDist   float64
	rayBias    float64
	texelWorld []float64 // per chart: world-space side of one texel
	seed       uint64
}

// insideShare returns the share of hemisphere rays from p over normal n whose nearest hit within the leak distance is a back face.
func (j *lbLeakJob) insideShare(p, n [3]float64, ignore int32, rng *lbRNG) float64 {
	origin := LbAdd3(p, LbScale3(n, j.rayBias))
	nT, nB := lbBasis(n)
	notSelf := func(t *LbTri) bool { return t.Id != ignore }
	back := 0
	for s := range lbLeakRays {
		u1 := (float64(s) + rng.NextFloat64()) / lbLeakRays
		u2 := rng.NextFloat64()
		r := math.Sqrt(u1)
		phi := 2.0 * math.Pi * u2
		dir := LbNorm3(LbAdd3(
			LbAdd3(LbScale3(nT, r*math.Cos(phi)), LbScale3(nB, r*math.Sin(phi))),
			LbScale3(n, math.Sqrt(max(0, 1-u1))),
		))
		if tri, _ := j.bvh.hit(origin, dir, j.leakDist, notSelf, false); tri != nil && LbDot3(dir, tri.orientedNormal()) > 0 {
			back++
		}
	}
	return float64(back) / lbLeakRays
}

// classify returns the texel's findings and, for a texel inside geometry, where along its surface the nearest outside face is.
func (j *lbLeakJob) classify(idx int) (flags uint8, outside [3]float64, canPush bool) {
	tex := &j.texels[idx]
	chart := j.tris[tex.triID].chart
	n := tex.geoN
	rng := newLBRNG(j.seed^lbLeakSeedSalt, uint64(idx))
	inside := j.insideShare(tex.pos, n, tex.triID, &rng) > lbLeakBackfaceShare
	if inside {
		flags |= lbFlagInside
	}

	origin := LbAdd3(tex.pos, LbScale3(n, j.rayBias))
	tT, tB := lbBasis(n)
	footprint := j.texelWorld[chart] * math.Sqrt2 * 0.5
	reach := footprint
	if inside {
		reach = max(j.leakDist, footprint)
	}
	notSelf := func(t *LbTri) bool { return t.Id != tex.triID && t.chart != chart }
	onChart := func(t *LbTri) bool { return t.chart == chart }
	bestT := math.Inf(1)
	var bestDir [3]float64
	for k := range lbLeakTangentRays {
		a := 2 * math.Pi * float64(k) / lbLeakTangentRays
		dir := LbAdd3(LbScale3(tT, math.Cos(a)), LbScale3(tB, math.Sin(a)))
		tri, t := j.bvh.hit(origin, dir, reach, notSelf, false)
		if tri == nil {
			continue
		}
		if inside {
			if LbDot3(dir, tri.orientedNormal()) > 0 && t < bestT {
				bestT, bestDir = t, dir
			}
			continue
		}
		if flags&lbFlagStraddle != 0 {
			continue
		}
		// The footprint crosses this occluder only when the chart's surface carries on beyond it.
		beyond := LbAdd3(origin, LbScale3(dir, t+4*j.rayBias))
		probe := LbAdd3(beyond, LbScale3(n, 8*j.rayBias))
		if hit, _ := j.bvh.hit(probe, LbScale3(n, -1), 16*j.rayBias, onChart, true); hit != nil {
			flags |= lbFlagStraddle
		}
	}
	if inside && !math.IsInf(bestT, 1) {
		push := max(4*j.rayBias, 0.01*j.texelWorld[chart])
		outside = LbAdd3(tex.pos, LbScale3(bestDir, bestT+push))
		check := newLBRNG(j.seed^lbLeakSeedSalt, uint64(idx)+uint64(len(j.texels)))
		canPush = j.insideShare(outside, n, tex.triID, &check) <= lbLeakBackfaceShare
	}
	return flags, outside, canPush
}

// lbLeakResult is what lbCheckLeaks found: per-texel findings and where FixLeaks may move inside texels.
type lbLeakResult struct {
	flags   []uint8
	outside [][3]float64
	canPush []bool
	target  float64
}

// lbCheckLeaks classifies every covered texel and marks overlapping and under-sampled charts.
func lbCheckLeaks(j *lbLeakJob, conflicts []lbConflict, targetTPU float64) lbLeakResult {
	n := j.size * j.size
	res := lbLeakResult{flags: make([]uint8, n), outside: make([][3]float64, n), canPush: make([]bool, n)}

	workers := min(max(runtime.GOMAXPROCS(0), 1), j.size)
	rows := (j.size + workers - 1) / workers
	var wg sync.WaitGroup
	for w := range workers {
		y0, y1 := w*rows, min(j.size, (w+1)*rows)
		if y0 >= y1 {
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := y0 * j.size; idx < y1*j.size; idx++ {
				if j.texels[idx].valid {
					res.flags[idx], res.outside[idx], res.canPush[idx] = j.classify(idx)
				}
			}
		}()
	}
	wg.Wait()

	for _, c := range conflicts {
		res.flags[c.idx] |= lbFlagOverlap
	}

	res.target = targetTPU
	if res.target <= 0 {
		res.target = lbMedianDensity(j.charts, j.size)
	}
	if res.target > 0 {
		for idx := range n {
			tex := &j.texels[idx]
			if !tex.valid {
				continue
			}
			if d := j.charts[j.tris[tex.triID].chart].texelsPerUnit(j.size); d < lbUndersampledRatio*res.target {
				res.flags[idx] |= lbFlagUndersampled
			}
		}
	}
	return res
}

// lbMedianDensity returns the world-area-weighted median texel density of the charts with UV area.
func lbMedianDensity(charts []lbChart, size int) float64 {
	type dens struct{ d, w float64 }
	var ds []dens
	total := 0.0
	for i := range charts {
		if d := charts[i].texelsPerUnit(size); d > 0 {
			ds = append(ds, dens{d, charts[i].worldArea})
			total += charts[i].worldArea
		}
	}
	if len(ds) == 0 {
		return 0
	}
	sort.SliceStable(ds, func(a, b int) bool { return ds[a].d < ds[b].d })
	acc := 0.0
	for _, x := range ds {
		acc += x.w
		if acc >= 0.5*total {
			return x.d
		}
	}
	return ds[len(ds)-1].d
}

// lbLeakReport tallies the findings per mesh part and chart.
func lbLeakReport(j *lbLeakJob, meshes []lbMesh, res *lbLeakResult, conflicts []lbConflict, pushed, filled int) *LightmapLeakReport {
	rep := &LightmapLeakReport{
		LeakDistance:        j.leakDist,
		TargetTexelsPerUnit: res.target,
		PushedTexels:        pushed,
		FilledTexels:        filled,
		Meshes:              make([]LightmapMeshLeaks, len(meshes)),
	}
	chartRows := make([]LightmapChartLeaks, len(j.charts))
	for i := range j.charts {
		chartRows[i] = LightmapChartLeaks{Chart: j.charts[i].index, TexelsPerUnit: j.charts[i].texelsPerUnit(j.size)}
		if res.target > 0 && chartRows[i].TexelsPerUnit < lbUndersampledRatio*res.target {
			chartRows[i].Undersampled = true
		}
	}
	for idx, f := range res.flags {
		tex := &j.texels[idx]
		if !tex.valid {
			continue
		}
		c := &chartRows[j.tris[tex.triID].chart]
		c.Texels++
		if f&lbFlagInside != 0 {
			c.InsideTexels++
			rep.InsideTexels++
		}
		if f&lbFlagFixed != 0 {
			c.FixedTexels++
		}
		if f&lbFlagStraddle != 0 {
			c.StraddleTexels++
			rep.StraddleTexels++
		}
		if f&lbFlagOverlap != 0 {
			rep.OverlapTexels++
		}
	}
	type pair struct{ a, b int32 }
	var pairs []pair
	count := map[pair]int{}
	for _, cf := range conflicts {
		chartRows[cf.chartA].OverlapTexels++
		chartRows[cf.chartB].OverlapTexels++
		p := pair{min(cf.chartA, cf.chartB), max(cf.chartA, cf.chartB)}
		if count[p] == 0 {
			pairs = append(pairs, p)
		}
		count[p]++
	}
	slices.SortFunc(pairs, func(x, y pair) int {
		if x.a != y.a {
			return int(x.a - y.a)
		}
		return int(x.b - y.b)
	})
	rep.OverlappingChartPairs = len(pairs)
	ref := func(c int32) LightmapChartRef {
		m := meshes[j.charts[c].mesh]
		return LightmapChartRef{Mesh: m.name, Part: m.part, Chart: j.charts[c].index}
	}
	for _, p := range pairs {
		rep.OverlapPairs = append(rep.OverlapPairs, LightmapOverlapPair{A: ref(p.a), B: ref(p.b), Texels: count[p]})
	}
	for mi, m := range meshes {
		rep.Meshes[mi] = LightmapMeshLeaks{Mesh: m.name, Part: m.part}
	}
	for ci := range j.charts {
		c := &chartRows[ci]
		m := &rep.Meshes[j.charts[ci].mesh]
		m.Charts++
		m.Texels += c.Texels
		m.InsideTexels += c.InsideTexels
		m.FixedTexels += c.FixedTexels
		m.StraddleTexels += c.StraddleTexels
		m.OverlapTexels += c.OverlapTexels
		if c.Undersampled {
			m.UndersampledCharts++
			rep.UndersampledCharts++
		}
		if c.Undersampled || c.InsideTexels > 0 || c.StraddleTexels > 0 || c.OverlapTexels > 0 {
			m.Findings = append(m.Findings, *c)
		}
	}
	return rep
}

// lbOverlay draws the lightmap dimmed to grey with each texel's finding over it: overlap magenta, inside red, fixed green, straddle orange, under-sampled blue and stitched seam texels cyan.
func lbOverlay(size int, light [][3]float64, covered []bool, flags []uint8) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, size, size))
	for idx := range size * size {
		x, y := idx%size, idx/size
		f := flags[idx]
		var c color.RGBA
		switch {
		case f&lbFlagOverlap != 0:
			c = color.RGBA{230, 0, 230, 255}
		case f&lbFlagFixed != 0:
			c = color.RGBA{40, 200, 80, 255}
		case f&lbFlagInside != 0:
			c = color.RGBA{230, 40, 40, 255}
		case f&lbFlagStraddle != 0:
			c = color.RGBA{255, 160, 0, 255}
		case f&lbFlagUndersampled != 0:
			c = color.RGBA{60, 110, 255, 255}
		case f&lbFlagSeam != 0:
			c = color.RGBA{0, 200, 230, 255}
		case covered[idx]:
			l := light[idx]
			g := uint8(math.Round(40 + 120*LinearToSRGBChannel(0.2126*l[0]+0.7152*l[1]+0.0722*l[2])))
			c = color.RGBA{g, g, g, 255}
		default:
			c = color.RGBA{0, 0, 0, 255}
		}
		img.SetRGBA(x, y, c)
	}
	return img
}

// LightmapLeakFindings turns a leak report into diagnostics for file: one warning per mesh part for texels left inside geometry, texels straddling an occluder and under-sampled charts, and one error per pair of charts writing the same texels.
func LightmapLeakFindings(file string, rep *LightmapLeakReport) []diag.Diagnostic {
	if rep == nil {
		return nil
	}
	var out []diag.Diagnostic
	add := func(sev, code, msg, fix string) {
		out = append(out, diag.Diagnostic{Severity: sev, Code: code, Stage: diag.StageBake, File: file, Message: msg, Fix: fix})
	}
	label := func(mesh string, part int) string {
		if part > 0 {
			return fmt.Sprintf("%s part %d", mesh, part)
		}
		return mesh
	}
	charts := func(fs []LightmapChartLeaks, n func(LightmapChartLeaks) int) string {
		var parts []string
		for _, c := range fs {
			if k := n(c); k > 0 {
				parts = append(parts, fmt.Sprintf("chart %d: %d", c.Chart, k))
			}
		}
		return strings.Join(parts, ", ")
	}
	for _, m := range rep.Meshes {
		if left := m.InsideTexels - m.FixedTexels; left > 0 {
			add(diag.Warning, diag.CodeLightmapLeak,
				fmt.Sprintf("mesh %s: %d lightmap texels sample inside or behind geometry (%s)", label(m.Mesh, m.Part), left, charts(m.Findings, func(c LightmapChartLeaks) int { return c.InsideTexels - c.FixedTexels })),
				"pass -fix-leaks to move their samples out of the geometry, or end the surface where it enters the other mesh")
		}
		if m.StraddleTexels > 0 {
			add(diag.Warning, diag.CodeLightmapStraddle,
				fmt.Sprintf("mesh %s: %d lightmap texels straddle an occluder their chart passes under (%s)", label(m.Mesh, m.Part), m.StraddleTexels, charts(m.Findings, func(c LightmapChartLeaks) int { return c.StraddleTexels })),
				"split the surface where the occluder meets it so each side gets a chart of its own, or raise -size")
		}
		if m.UndersampledCharts > 0 {
			var parts []string
			for _, c := range m.Findings {
				if c.Undersampled {
					parts = append(parts, fmt.Sprintf("chart %d: %.3g", c.Chart, c.TexelsPerUnit))
				}
			}
			add(diag.Warning, diag.CodeLightmapUndersampled,
				fmt.Sprintf("mesh %s: %d lightmap charts have under half the target %.3g texels per unit (%s)", label(m.Mesh, m.Part), m.UndersampledCharts, rep.TargetTexelsPerUnit, strings.Join(parts, ", ")),
				"scale those charts up in TEXCOORD_1, or pass -auto-uv2 to pack every chart at one density")
		}
	}
	for _, p := range rep.OverlapPairs {
		add(diag.Error, diag.CodeLightmapUVOverlap,
			fmt.Sprintf("mesh %s chart %d and mesh %s chart %d write the same %d lightmap texels", label(p.A.Mesh, p.A.Part), p.A.Chart, label(p.B.Mesh, p.B.Part), p.B.Chart, p.Texels),
			"give every chart texels of its own: pass -auto-uv2, or repack TEXCOORD_1 with kiln lightmapuv")
	}
	return out
}
