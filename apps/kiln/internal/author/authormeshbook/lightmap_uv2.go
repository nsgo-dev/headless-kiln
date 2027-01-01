package authormeshbook

import (
	"cmp"
	"container/heap"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultLightmapUVResolution is the default target lightmap atlas resolution in pixels per side.
	DefaultLightmapUVResolution = 1024
	// DefaultLightmapUVMarginPx is the default bilinear gutter in texels between packed charts.
	DefaultLightmapUVMarginPx = 4
	// DefaultLightmapUVAngleDeg is the default normal angle threshold in degrees for planar chart partitioning (Blender Smart UV / Lightmap Pack default).
	DefaultLightmapUVAngleDeg = 66.0

	LmuvMinResolution  = 8
	lmuvMaxResolution  = 16384
	lmuvPosQuantScale  = 1e5
	lmuvPackEps        = 1e-6
	lmuvPackBinaryIter = 36

	// lmuvBilinearReachTexels is the spacing beyond the gutter that bilinear footprints and texel alignment take between two charts.
	lmuvBilinearReachTexels = 2.0
	// lmuvMinChartSlackTexels keeps the one-texel chart minimum clear of float32 rounding.
	lmuvMinChartSlackTexels = 1e-3
	// lmuvEstCoverage is the atlas coverage assumed when estimating the texel size before packing.
	lmuvEstCoverage = 0.5
	// lmuvSmallChartTexels is the estimated chart width in texels below which a chart merges under the relaxed angle bound.
	lmuvSmallChartTexels = 4.0
	// lmuvRelaxDeg widens the angle bound for small charts, capped at lmuvMaxRelaxDeg so the orthographic projection keeps every triangle at least cos(80 deg) of its area.
	lmuvRelaxDeg    = 20.0
	lmuvMaxRelaxDeg = 80.0
	// lmuvSubTexelCos bounds charts narrower than an estimated texel, which read their neighbour's texels anyway: any angle short of folding over in the projection is allowed.
	lmuvSubTexelCos = 0.02
	// lmuvRelaxIters bounds the variational refinement passes; partitions usually settle in a few.
	lmuvRelaxIters = 8
)

// LightmapUVOptions configures GenerateLightmapUV2.
type LightmapUVOptions struct {
	// Resolution is the target lightmap atlas resolution in pixels per side (defaults to 1024 when 0).
	Resolution int
	// MarginPx is the gutter in texels at Resolution that no chart samples bilinearly between any two charts, the atlas edge included when the atlas tiles (defaults to 4 when HasMargin is false and MarginPx == 0).
	MarginPx int
	// HasMargin indicates MarginPx was explicitly provided (allowing 0-pixel margins).
	HasMargin bool
	// AngleDeg is the maximum angle in degrees in (0, 90) between adjacent face normals in the same chart (defaults to 66.0 when 0).
	AngleDeg float64
	// Overwrite replaces existing lightmap coordinates when true; when false, primitives that already have the target channel are left untouched.
	Overwrite bool
	// UV0 writes the lightmap coordinates into TEXCOORD_0 instead of TEXCOORD_1, keeping any TEXCOORD_1 the primitives have.
	UV0 bool
}

// DefaultLightmapUVOptions returns Blender-style Lightmap Pack defaults (1024px, 4px margin, 66 deg, overwrite=true).
func DefaultLightmapUVOptions() LightmapUVOptions {
	return LightmapUVOptions{
		Resolution: DefaultLightmapUVResolution,
		MarginPx:   DefaultLightmapUVMarginPx,
		HasMargin:  true,
		AngleDeg:   DefaultLightmapUVAngleDeg,
		Overwrite:  true,
	}
}

// LightmapUVReport summarizes generated TEXCOORD_1 (UV2) lightmap packing metrics.
type LightmapUVReport struct {
	Charts     int     `json:"charts"`
	Resolution int     `json:"resolution"`
	MarginPx   int     `json:"marginPx"`
	AngleDeg   float64 `json:"angleDeg"`
	Coverage   float64 `json:"coverage"`
	// MinChartTexelGapPx is the smallest distance in texels between two charts' bounds, the atlas edge counting as a tiled neighbour; it is at least MarginPx+2, which leaves MarginPx texels that no chart samples bilinearly.
	MinChartTexelGapPx float64 `json:"minChartTexelGapPx"`
	// EnlargedCharts counts charts scaled up on an axis to the one-texel minimum, which no smooth neighbour could absorb.
	EnlargedCharts int `json:"enlargedCharts"`
	// SubTexelCharts counts charts left narrower than a texel because the atlas has no room for a texel and a gutter per chart; raise Resolution or lower MarginPx to clear it.
	SubTexelCharts    int `json:"subTexelCharts"`
	OutOfBoundsVerts  int `json:"outOfBoundsVerts"`
	VerticesBefore    int `json:"verticesBefore"`
	VerticesAfter     int `json:"verticesAfter"`
	Triangles         int `json:"triangles"`
	SkippedPrimitives int `json:"skippedPrimitives,omitempty"`
	// Channel is the UV channel the lightmap coordinates went into: 1 for TEXCOORD_1, or 0.
	Channel int `json:"channel"`
	// TexelDensity is the lightmap texels per world metre at Resolution, before charts are enlarged to a texel.
	TexelDensity float64 `json:"texelDensity"`
}

type lmuvPartRef struct {
	drawable *scenemodel.Drawable
	partIdx  int
	hadUV0   bool
	charts   []int // global chart index per output vertex
}

type lmuvChart struct {
	partRefIdx int
	verts      []int        // output vertex indices in the part mesh
	pts        [][2]float64 // OBB-aligned local 2D coordinates in world metres, origin at (0,0)
	width      float64
	height     float64
	worldArea  float64
}

// lmuvPartWork is one primitive to unwrap, with its triangles in world space.
type lmuvPartWork struct {
	drawable *scenemodel.Drawable
	partIdx  int
	worldPos []math3d.Vec3
	mirrored bool // by its node, so that its world normals, taken from the winding, point inwards
	tris     [][3]int
	normals  []math3d.Vec3
	areas    []float64
}

type lmuvPlacement struct {
	x       float64
	y       float64
	rotated bool
}

type lmuvPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type lmuvEdgeKey struct {
	a, b lmuvPosKey
}

// GenerateLightmapUV2 partitions all mesh primitives in b into angle-bounded planar charts,
// projects each chart orthographically with minimum-area OBB alignment, and packs all charts
// into strictly non-overlapping [0, 1] x [0, 1] TEXCOORD_1 (UV2) coordinates with uniform
// world-space texel density and exact pixel gutter margins. Existing TEXCOORD_0 (UVs),
// normals, tangents, colors, skinning, and morph targets are preserved intact.
func GenerateLightmapUV2(b *scenemodel.Built, opts LightmapUVOptions) (LightmapUVReport, error) {
	if b == nil {
		return LightmapUVReport{}, errors.New("lightmapuv: nil built scene")
	}
	res, marginPx, angleDeg, err := lmuvNormalizeOptions(opts)
	if err != nil {
		return LightmapUVReport{}, err
	}

	if !opts.UV0 {
		if err := sceneuvsets.FreeSecond(b, func(_ *scenemodel.Drawable, p *scenemodel.Part) bool {
			return lmuvTriCount(&p.Mesh) > 0 && (opts.Overwrite || len(p.Mesh.UV2s) != len(p.Mesh.Positions))
		}); err != nil {
			return LightmapUVReport{}, fmt.Errorf("lightmapuv: %w", err)
		}
	}

	var (
		refs              []lmuvPartRef
		allCharts         []lmuvChart
		totalVertsBefore  int
		totalVertsAfter   int
		totalTriangles    int
		skippedPrimitives int
		foundAnyGeom      bool
		work              []lmuvPartWork
		totalArea         float64
	)

	cosLimit := math.Cos(angleDeg * math.Pi / 180.0)

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nOrig := len(p.Mesh.Positions)
			triCount := lmuvTriCount(&p.Mesh)
			if nOrig < 3 || triCount == 0 {
				continue
			}
			foundAnyGeom = true
			totalVertsBefore += nOrig
			totalTriangles += triCount

			if !opts.Overwrite && len(lmuvTarget(&p.Mesh, opts.UV0)) == nOrig && nOrig > 0 {
				skippedPrimitives++
				totalVertsAfter += nOrig
				continue
			}

			w := lmuvPartWork{drawable: d, partIdx: pi, worldPos: make([]math3d.Vec3, nOrig), mirrored: wm.Det() < 0}
			for i, pos := range p.Mesh.Positions {
				w.worldPos[i] = wm.TransformPoint(pos)
			}
			w.tris = LmuvExtractTriangles(&p.Mesh)
			w.normals, w.areas = lmuvComputeTriNormals(w.worldPos, w.tris)
			for _, a := range w.areas {
				totalArea += a
			}
			work = append(work, w)
		}
	}

	// Charts narrower than a few texels at the target resolution are merged into a smooth neighbour under a looser angle bound. The texel size is estimated from the total surface area at the coverage a packed atlas typically reaches.
	smallSide := 0.0
	if totalArea > 0 {
		smallSide = lmuvSmallChartTexels / (math.Sqrt(lmuvEstCoverage/totalArea) * float64(res))
	}
	cosRelax := math.Cos(min(angleDeg+lmuvRelaxDeg, lmuvMaxRelaxDeg) * math.Pi / 180.0)

	for _, w := range work {
		d, pi := w.drawable, w.partIdx
		p := &d.Parts[pi]
		nOrig := len(p.Mesh.Positions)
		worldPos, tris, triNormals, triAreas := w.worldPos, w.tris, w.normals, w.areas
		adj := lmuvTriAdjacency(worldPos, tris)
		triChart, numCharts := lmuvPartitionCharts(adj, triNormals, triAreas, cosLimit)
		triChart, numCharts = lmuvRelaxCharts(adj, triNormals, triAreas, cosLimit, triChart, numCharts)
		triChart, numCharts = lmuvDissolveCharts(worldPos, tris, adj, triNormals, triAreas, triChart, numCharts, smallSide/lmuvSmallChartTexels)
		triChart, numCharts = lmuvMergeCharts(worldPos, tris, adj, triNormals, triAreas, triChart, numCharts, cosLimit, cosRelax, smallSide)

		chartMeta := lmuvProjectCharts(worldPos, tris, triNormals, triAreas, triChart, numCharts, w.mirrored)

		outMesh, srcIdx, vertLocalChart, hadUV0 := lmuvSplitVerticesForCharts(&p.Mesh, tris, triChart, opts.UV0)
		p.Mesh = outMesh
		if srcIdx != nil {
			p.VertexColors = lmuvExpandVec4(p.VertexColors, srcIdx, nOrig)
			if p.Skin != nil {
				p.Skin = lmuvExpandSkin(p.Skin, srcIdx)
			}
			if targets := d.MorphTargets(pi); len(targets) > 0 {
				expanded := lmuvExpandMorphTargets(targets, srcIdx, nOrig)
				if err := d.SetMorphTargets(pi, expanded); err != nil {
					return LightmapUVReport{}, fmt.Errorf("lightmapuv: %s part %d morph targets: %w", d.Object, pi, err)
				}
			}
		}

		totalVertsAfter += len(p.Mesh.Positions)

		refIdx := len(refs)
		baseChartIdx := len(allCharts)
		vertGlobalChart := make([]int, len(vertLocalChart))
		for v, lc := range vertLocalChart {
			vertGlobalChart[v] = baseChartIdx + lc
		}
		refs = append(refs, lmuvPartRef{
			drawable: d,
			partIdx:  pi,
			hadUV0:   hadUV0,
			charts:   vertGlobalChart,
		})

		// Collect per-chart vertex lists and local projected 2D coordinates.
		partCharts := make([]lmuvChart, numCharts)
		for lc := range numCharts {
			partCharts[lc] = lmuvChart{
				partRefIdx: refIdx,
				width:      chartMeta[lc].width,
				height:     chartMeta[lc].height,
				worldArea:  chartMeta[lc].worldArea,
			}
		}
		// Map each output vertex to its projected 2D coordinate using the local chart basis.
		for v := range len(p.Mesh.Positions) {
			lc := vertLocalChart[v]
			origV := v
			if srcIdx != nil {
				origV = srcIdx[v]
			}
			pt := lmuvProjectPoint(worldPos[origV], chartMeta[lc])
			partCharts[lc].verts = append(partCharts[lc].verts, v)
			partCharts[lc].pts = append(partCharts[lc].pts, pt)
		}
		allCharts = append(allCharts, partCharts...)
	}

	if !foundAnyGeom {
		return LightmapUVReport{}, errors.New("lightmapuv: no mesh geometry found")
	}

	rep := LightmapUVReport{
		Charts:            len(allCharts),
		Resolution:        res,
		MarginPx:          marginPx,
		AngleDeg:          angleDeg,
		VerticesBefore:    totalVertsBefore,
		VerticesAfter:     totalVertsAfter,
		Triangles:         totalTriangles,
		SkippedPrimitives: skippedPrimitives,
		Channel:           1,
	}
	if opts.UV0 {
		rep.Channel = 0
	}

	if len(allCharts) == 0 {
		return rep, nil
	}

	// Bilinear sampling inside a chart reads up to 1.5 texels past its edge, and texel alignment can cost one more, so charts sit margin+2 texels apart for margin texels that neither samples. Each chart's cell is centred in that spacing, leaving half of it at the atlas edge so a tiled atlas keeps the same gutter.
	packPad := (float64(marginPx)+lmuvBilinearReachTexels)/float64(res) + lmuvPackEps
	minSide := (1 + lmuvMinChartSlackTexels) / float64(res)
	scale, placements, err := lmuvPackCharts(allCharts, packPad, minSide)
	if err != nil {
		// No room for a texel per chart: keep the gutter and let small charts shrink with the shared scale.
		minSide = 0
		scale, placements, err = lmuvPackCharts(allCharts, packPad, minSide)
	}
	if err != nil {
		return LightmapUVReport{}, fmt.Errorf("lightmapuv: %w", err)
	}
	for _, ch := range allCharts {
		switch {
		case minSide > 0 && (ch.width*scale < minSide || ch.height*scale < minSide):
			rep.EnlargedCharts++
		case minSide == 0 && min(ch.width, ch.height)*scale*float64(res) < 1:
			rep.SubTexelCharts++
		}
	}

	rep.TexelDensity = scale * float64(res)

	// Write packed coordinates into each mesh's target channel, preserving the other one.
	for _, ref := range refs {
		m := &ref.drawable.Parts[ref.partIdx].Mesh
		if opts.UV0 {
			m.UVs = make([]math3d.Vec2, len(m.Positions))
		} else {
			m.UV2s = make([]math3d.Vec2, len(m.Positions))
		}
	}

	chartBoxes := make([][4]float64, len(allCharts))
	for ci, ch := range allCharts {
		pl := placements[ci]
		ref := refs[ch.partRefIdx]
		m := &ref.drawable.Parts[ref.partIdx].Mesh
		box := [4]float64{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
		sx, sy := lmuvChartScale(ch, scale, minSide)
		for i, v := range ch.verts {
			px := ch.pts[i][0] * sx
			py := ch.pts[i][1] * sy
			var u, vv float64
			if pl.rotated {
				// A quarter turn, not a transpose, so the chart keeps its winding.
				u = packPad/2 + pl.x + ch.height*sy - py
				vv = packPad/2 + pl.y + px
			} else {
				u = packPad/2 + pl.x + px
				vv = packPad/2 + pl.y + py
			}
			// Clamp tiny floating-point overshoot strictly inside [0, 1].
			if u < 0 && u > -1e-6 {
				u = 0
			} else if u > 1 && u < 1+1e-6 {
				u = 1
			}
			if vv < 0 && vv > -1e-6 {
				vv = 0
			} else if vv > 1 && vv < 1+1e-6 {
				vv = 1
			}
			uv2 := math3d.Vec2{X: float32(u), Y: float32(vv)}
			lmuvTarget(m, opts.UV0)[v] = uv2
			fu, fv := float64(uv2.X), float64(uv2.Y)
			box[0] = min(box[0], fu)
			box[1] = min(box[1], fv)
			box[2] = max(box[2], fu)
			box[3] = max(box[3], fv)
		}
		chartBoxes[ci] = box
	}

	// Ensure glTF 2.0 TEXCOORD_1 export succeeds for primitives that had no TEXCOORD_0 at all:
	// preserve existing TEXCOORD_0 100% untouched, and only synthesize zero TEXCOORD_0 when absent.
	for _, ref := range refs {
		if !ref.hadUV0 && !opts.UV0 {
			m := &ref.drawable.Parts[ref.partIdx].Mesh
			m.UVs = make([]math3d.Vec2, len(m.Positions))
		}
	}

	// Compute exact coverage, out-of-bounds count, and minimum chart/border texel gap.
	var totalUVArea float64
	outOfBounds := 0
	for _, ref := range refs {
		m := &ref.drawable.Parts[ref.partIdx].Mesh
		target := lmuvTarget(m, opts.UV0)
		for _, uv2 := range target {
			u, v := float64(uv2.X), float64(uv2.Y)
			if math.IsNaN(u) || math.IsInf(u, 0) || math.IsNaN(v) || math.IsInf(v, 0) || u < 0 || u > 1 || v < 0 || v > 1 {
				outOfBounds++
			}
		}
		tris := LmuvExtractTriangles(m)
		for _, tri := range tris {
			a, bb, c := target[tri[0]], target[tri[1]], target[tri[2]]
			area := 0.5 * math.Abs(float64(bb.X-a.X)*float64(c.Y-a.Y)-float64(bb.Y-a.Y)*float64(c.X-a.X))
			totalUVArea += area
		}
	}

	rep.Coverage = min(totalUVArea, 1.0)
	rep.OutOfBoundsVerts = outOfBounds
	rep.MinChartTexelGapPx = lmuvMinTexelGapPx(chartBoxes, res)
	return rep, nil
}

// lmuvTarget returns the channel the lightmap coordinates go into: TEXCOORD_0 when uv0, else TEXCOORD_1.
func lmuvTarget(m *render3d.Mesh, uv0 bool) []math3d.Vec2 {
	if uv0 {
		return m.UVs
	}
	return m.UV2s
}

// lmuvChartScale returns the world-to-UV scale of each chart axis: the shared atlas scale, raised per axis to minSide so that no chart is narrower than one texel.
func lmuvChartScale(ch lmuvChart, scale, minSide float64) (sx, sy float64) {
	return max(scale, minSide/ch.width), max(scale, minSide/ch.height)
}

func lmuvNormalizeOptions(opts LightmapUVOptions) (res int, marginPx int, angleDeg float64, err error) {
	res = opts.Resolution
	if res == 0 {
		res = DefaultLightmapUVResolution
	}
	if res < LmuvMinResolution || res > lmuvMaxResolution {
		return 0, 0, 0, fmt.Errorf("lightmapuv: resolution must be in [%d, %d], got %d", LmuvMinResolution, lmuvMaxResolution, res)
	}

	marginPx = opts.MarginPx
	if !opts.HasMargin && marginPx == 0 {
		marginPx = DefaultLightmapUVMarginPx
	}
	if marginPx < 0 || marginPx*2 >= res {
		return 0, 0, 0, fmt.Errorf("lightmapuv: margin %d must be in [0, %d) for %dpx resolution", marginPx, res/2, res)
	}

	angleDeg = opts.AngleDeg
	if angleDeg == 0 {
		angleDeg = DefaultLightmapUVAngleDeg
	}
	if math.IsNaN(angleDeg) || math.IsInf(angleDeg, 0) || angleDeg <= 0 || angleDeg >= 90 {
		return 0, 0, 0, fmt.Errorf("lightmapuv: angle must be in (0, 90) degrees, got %v", angleDeg)
	}
	return res, marginPx, angleDeg, nil
}

func lmuvTriCount(m *render3d.Mesh) int {
	if len(m.Indices) >= 3 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func LmuvExtractTriangles(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	indexed := len(m.Indices) >= 3
	nt := lmuvTriCount(m)
	tris := make([][3]int, 0, nt)
	for t := range nt {
		var i0, i1, i2 int
		if indexed {
			i0, i1, i2 = int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])
		} else {
			i0, i1, i2 = 3*t, 3*t+1, 3*t+2
		}
		if i0 < 0 || i0 >= n || i1 < 0 || i1 >= n || i2 < 0 || i2 >= n {
			continue
		}
		tris = append(tris, [3]int{i0, i1, i2})
	}
	return tris
}

func lmuvComputeTriNormals(pos []math3d.Vec3, tris [][3]int) ([]math3d.Vec3, []float64) {
	normals := make([]math3d.Vec3, len(tris))
	areas := make([]float64, len(tris))
	for i, tri := range tris {
		p0, p1, p2 := pos[tri[0]], pos[tri[1]], pos[tri[2]]
		e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		cx := e1y*e2z - e1z*e2y
		cy := e1z*e2x - e1x*e2z
		cz := e1x*e2y - e1y*e2x
		mag := math.Sqrt(cx*cx + cy*cy + cz*cz)
		areas[i] = 0.5 * mag
		if mag > 1e-12 {
			normals[i] = math3d.Vec3{X: float32(cx / mag), Y: float32(cy / mag), Z: float32(cz / mag)}
		} else {
			normals[i] = math3d.Vec3{Y: 1}
		}
	}
	return normals, areas
}

func lmuvQuantizePos(p math3d.Vec3) lmuvPosKey {
	return lmuvPosKey{
		X: int64(math.Round(float64(p.X) * lmuvPosQuantScale)),
		Y: int64(math.Round(float64(p.Y) * lmuvPosQuantScale)),
		Z: int64(math.Round(float64(p.Z) * lmuvPosQuantScale)),
	}
}

func lmuvPosKeyLess(a, b lmuvPosKey) bool {
	if a.X != b.X {
		return a.X < b.X
	}
	if a.Y != b.Y {
		return a.Y < b.Y
	}
	return a.Z < b.Z
}

func lmuvMakeEdgeKey(a, b lmuvPosKey) lmuvEdgeKey {
	if lmuvPosKeyLess(b, a) {
		return lmuvEdgeKey{a: b, b: a}
	}
	return lmuvEdgeKey{a: a, b: b}
}

func lmuvDot3(a, b math3d.Vec3) float64 {
	return float64(a.X)*float64(b.X) + float64(a.Y)*float64(b.Y) + float64(a.Z)*float64(b.Z)
}

// lmuvTriAdjacency lists, per triangle, the sorted triangles sharing an edge with it, matching corners by quantized world position.
func lmuvTriAdjacency(pos []math3d.Vec3, tris [][3]int) [][]int {
	nt := len(tris)
	posKeys := make([]lmuvPosKey, len(pos))
	for i, p := range pos {
		posKeys[i] = lmuvQuantizePos(p)
	}

	edgeTris := make(map[lmuvEdgeKey][]int, nt*3/2)
	for ti, tri := range tris {
		k0, k1, k2 := posKeys[tri[0]], posKeys[tri[1]], posKeys[tri[2]]
		for _, ek := range [3]lmuvEdgeKey{
			lmuvMakeEdgeKey(k0, k1),
			lmuvMakeEdgeKey(k1, k2),
			lmuvMakeEdgeKey(k2, k0),
		} {
			edgeTris[ek] = append(edgeTris[ek], ti)
		}
	}

	adj := make([][]int, nt)
	for ti, tri := range tris {
		k0, k1, k2 := posKeys[tri[0]], posKeys[tri[1]], posKeys[tri[2]]
		for _, ek := range [3]lmuvEdgeKey{
			lmuvMakeEdgeKey(k0, k1),
			lmuvMakeEdgeKey(k1, k2),
			lmuvMakeEdgeKey(k2, k0),
		} {
			for _, nb := range edgeTris[ek] {
				if nb != ti {
					adj[ti] = append(adj[ti], nb)
				}
			}
		}
		if len(adj[ti]) > 1 {
			slices.Sort(adj[ti])
			adj[ti] = slices.Compact(adj[ti])
		}
	}
	return adj
}

// lmuvPartitionCharts groups edge-adjacent triangles whose normals differ by <= angle
// (both pairwise and against the chart's area-weighted average normal to prevent curved shells from folding).
func lmuvPartitionCharts(adj [][]int, normals []math3d.Vec3, areas []float64, cosLimit float64) ([]int, int) {
	nt := len(adj)
	if nt == 0 {
		return nil, 0
	}
	triChart := make([]int, nt)
	for i := range triChart {
		triChart[i] = -1
	}
	return triChart, lmuvGrowCharts(adj, normals, areas, cosLimit, triChart, 0)
}

// lmuvGrowCharts assigns every triangle still at -1 in triChart to new charts numbered from numCharts, as lmuvPartitionCharts does, and returns the chart count.
func lmuvGrowCharts(adj [][]int, normals []math3d.Vec3, areas []float64, cosLimit float64, triChart []int, numCharts int) int {
	nt := len(adj)
	// Seed largest triangles first for stable, deterministic chart growth.
	order := make([]int, nt)
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		if areas[a] != areas[b] {
			if areas[a] > areas[b] {
				return -1
			}
			return 1
		}
		return cmp.Compare(a, b)
	})

	queue := make([]int, 0, 64)
	for _, seed := range order {
		if triChart[seed] >= 0 {
			continue
		}
		cid := numCharts
		numCharts++
		triChart[seed] = cid
		w := max(areas[seed], 1e-12)
		sumNX := float64(normals[seed].X) * w
		sumNY := float64(normals[seed].Y) * w
		sumNZ := float64(normals[seed].Z) * w

		queue = append(queue[:0], seed)
		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			curN := normals[cur]
			avgMag := math.Sqrt(sumNX*sumNX + sumNY*sumNY + sumNZ*sumNZ)
			var avgN math3d.Vec3
			if avgMag > 1e-12 {
				avgN = math3d.Vec3{X: float32(sumNX / avgMag), Y: float32(sumNY / avgMag), Z: float32(sumNZ / avgMag)}
			} else {
				avgN = curN
			}
			for _, nb := range adj[cur] {
				if triChart[nb] >= 0 {
					continue
				}
				nbN := normals[nb]
				if lmuvDot3(curN, nbN) < cosLimit || lmuvDot3(avgN, nbN) < cosLimit {
					continue
				}
				triChart[nb] = cid
				nw := max(areas[nb], 1e-12)
				sumNX += float64(nbN.X) * nw
				sumNY += float64(nbN.Y) * nw
				sumNZ += float64(nbN.Z) * nw
				queue = append(queue, nb)
			}
		}
	}
	return numCharts
}

// lmuvRelaxCharts refines a partition the way variational shape approximation does: each chart keeps its area-weighted average normal as a fixed proxy and regrows from its best-aligned triangle, all charts at once and cheapest triangle first, so neighbouring charts meet where their proxies are equally close instead of the first-grown chart taking all it can and stranding slivers. A triangle joins a chart across a smooth edge while it stays within the angle threshold of the proxy; triangles no chart reaches start new charts as lmuvPartitionCharts does.
func lmuvRelaxCharts(adj [][]int, normals []math3d.Vec3, areas []float64, cosLimit float64, triChart []int, numCharts int) ([]int, int) {
	nt := len(adj)
	next := make([]int, nt)
	for range lmuvRelaxIters {
		proxy := make([][3]float64, numCharts)
		for ti, c := range triChart {
			w := max(areas[ti], 1e-12)
			proxy[c][0] += float64(normals[ti].X) * w
			proxy[c][1] += float64(normals[ti].Y) * w
			proxy[c][2] += float64(normals[ti].Z) * w
		}
		dir := make([]math3d.Vec3, numCharts)
		for c, p := range proxy {
			if mag := math.Sqrt(p[0]*p[0] + p[1]*p[1] + p[2]*p[2]); mag > 1e-12 {
				dir[c] = math3d.Vec3{X: float32(p[0] / mag), Y: float32(p[1] / mag), Z: float32(p[2] / mag)}
			}
		}
		seed := make([]int, numCharts)
		best := make([]float64, numCharts)
		for c := range seed {
			seed[c], best[c] = -1, math.Inf(-1)
		}
		for ti, c := range triChart {
			if d := lmuvDot3(dir[c], normals[ti]); d > best[c] {
				seed[c], best[c] = ti, d
			}
		}

		for i := range next {
			next[i] = -1
		}
		// A triangle is settled when popped, so it goes to the chart whose proxy it matches best among those reaching it.
		var h lmuvGrowHeap
		for c, s := range seed {
			if s >= 0 {
				h = append(h, lmuvGrowItem{cost: 1 - best[c], tri: s, chart: c})
			}
		}
		heap.Init(&h)
		for h.Len() > 0 {
			it := heap.Pop(&h).(lmuvGrowItem)
			if next[it.tri] >= 0 {
				continue
			}
			next[it.tri] = it.chart
			for _, nb := range adj[it.tri] {
				if next[nb] >= 0 || lmuvDot3(normals[it.tri], normals[nb]) < cosLimit {
					continue
				}
				if d := lmuvDot3(dir[it.chart], normals[nb]); d >= cosLimit {
					heap.Push(&h, lmuvGrowItem{cost: 1 - d, tri: nb, chart: it.chart})
				}
			}
		}
		n := lmuvGrowCharts(adj, normals, areas, cosLimit, next, numCharts)
		n = lmuvCompactCharts(next, n)
		same := n == numCharts && slices.Equal(next, triChart)
		triChart, next = next, triChart
		numCharts = n
		if same {
			break
		}
	}
	return triChart, numCharts
}

// lmuvDissolveCharts hands the triangles of charts narrower than subSide in world units to the wider charts around them, one triangle at a time and best-aligned first, as long as each stays within lmuvSubTexelCos of its new chart's normal, crossing any edge that does not fold back on itself: a lightmap cannot show a hard edge narrower than a texel. A thin shell's rim, about square to both faces, cannot join either face whole but splits along its middle between them; such charts read their neighbours' texels anyway. Whatever remains of a dissolved chart is split into connected charts.
func lmuvDissolveCharts(pos []math3d.Vec3, tris [][3]int, adj [][]int, normals []math3d.Vec3, areas []float64, triChart []int, numCharts int, subSide float64) ([]int, int) {
	if subSide <= 0 {
		return triChart, numCharts
	}
	chartTris := make([][]int, numCharts)
	sumN := make([][3]float64, numCharts)
	for ti, c := range triChart {
		chartTris[c] = append(chartTris[c], ti)
		w := max(areas[ti], 1e-12)
		sumN[c][0] += float64(normals[ti].X) * w
		sumN[c][1] += float64(normals[ti].Y) * w
		sumN[c][2] += float64(normals[ti].Z) * w
	}
	thin := make([]bool, numCharts)
	dir := make([]math3d.Vec3, numCharts)
	anyThin := false
	for c := range numCharts {
		thin[c] = lmuvChartMinSide(pos, tris, chartTris[c], sumN[c]) < subSide
		anyThin = anyThin || thin[c]
		n := sumN[c]
		if mag := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2]); mag > 1e-12 {
			dir[c] = math3d.Vec3{X: float32(n[0] / mag), Y: float32(n[1] / mag), Z: float32(n[2] / mag)}
		}
	}
	if !anyThin {
		return triChart, numCharts
	}

	next := slices.Clone(triChart)
	var h lmuvGrowHeap
	push := func(ti, target int) {
		if d := lmuvDot3(dir[target], normals[ti]); d >= lmuvSubTexelCos {
			h = append(h, lmuvGrowItem{cost: 1 - d, tri: ti, chart: target})
		}
	}
	for ti, c := range triChart {
		if !thin[c] {
			continue
		}
		for _, nb := range adj[ti] {
			if t := triChart[nb]; !thin[t] && lmuvDot3(normals[ti], normals[nb]) >= lmuvSubTexelCos {
				push(ti, t)
			}
		}
	}
	heap.Init(&h)
	moved := make([]bool, len(tris))
	for h.Len() > 0 {
		it := heap.Pop(&h).(lmuvGrowItem)
		if moved[it.tri] {
			continue
		}
		moved[it.tri] = true
		next[it.tri] = it.chart
		for _, nb := range adj[it.tri] {
			if !moved[nb] && thin[triChart[nb]] && lmuvDot3(normals[it.tri], normals[nb]) >= lmuvSubTexelCos {
				heap.Push(&h, lmuvGrowItem{cost: 1 - lmuvDot3(dir[it.chart], normals[nb]), tri: nb, chart: it.chart})
			}
		}
	}

	// The absorbed triangles shift each chart's average normal; undo a chart's gains if that tilts any of its triangles past the bound.
	gainN := make([][3]float64, numCharts)
	gained := make([]bool, numCharts)
	for ti, c := range next {
		if c == triChart[ti] {
			continue
		}
		gained[c] = true
		w := max(areas[ti], 1e-12)
		gainN[c][0] += float64(normals[ti].X) * w
		gainN[c][1] += float64(normals[ti].Y) * w
		gainN[c][2] += float64(normals[ti].Z) * w
	}
	for c := range numCharts {
		if !gained[c] {
			continue
		}
		n := [3]float64{sumN[c][0] + gainN[c][0], sumN[c][1] + gainN[c][1], sumN[c][2] + gainN[c][2]}
		mag := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
		ok := mag > 1e-12
		if ok {
			avg := math3d.Vec3{X: float32(n[0] / mag), Y: float32(n[1] / mag), Z: float32(n[2] / mag)}
			old := 1.0
			for _, ti := range chartTris[c] {
				old = min(old, lmuvDot3(dir[c], normals[ti]))
			}
			for ti, nc := range next {
				if nc == c && lmuvDot3(avg, normals[ti]) < min(lmuvSubTexelCos, old)-1e-9 {
					ok = false
					break
				}
			}
		}
		if !ok {
			for ti, nc := range next {
				if nc == c && triChart[ti] != c {
					next[ti] = triChart[ti]
				}
			}
		}
	}
	return next, lmuvSplitDisconnected(adj, next)
}

// lmuvSplitDisconnected gives each edge-connected piece of a chart its own chart, numbered in order of first triangle, and returns the chart count.
func lmuvSplitDisconnected(adj [][]int, triChart []int) int {
	out := make([]int, len(triChart))
	for i := range out {
		out[i] = -1
	}
	n := 0
	queue := make([]int, 0, 64)
	for s := range triChart {
		if out[s] >= 0 {
			continue
		}
		out[s] = n
		queue = append(queue[:0], s)
		for head := 0; head < len(queue); head++ {
			for _, nb := range adj[queue[head]] {
				if out[nb] < 0 && triChart[nb] == triChart[s] {
					out[nb] = n
					queue = append(queue, nb)
				}
			}
		}
		n++
	}
	copy(triChart, out)
	return n
}

// lmuvCompactCharts renumbers the charts that own triangles in order of their first triangle and returns their count.
func lmuvCompactCharts(triChart []int, numCharts int) int {
	remap := make([]int, numCharts)
	for i := range remap {
		remap[i] = -1
	}
	n := 0
	for ti, c := range triChart {
		if remap[c] < 0 {
			remap[c] = n
			n++
		}
		triChart[ti] = remap[c]
	}
	return n
}

type lmuvGrowItem struct {
	cost  float64
	tri   int
	chart int
}

// lmuvGrowHeap orders growth steps by cost, then triangle, then chart, for a deterministic flood.
type lmuvGrowHeap []lmuvGrowItem

func (h lmuvGrowHeap) Len() int { return len(h) }

func (h lmuvGrowHeap) Less(i, j int) bool {
	if h[i].cost != h[j].cost {
		return h[i].cost < h[j].cost
	}
	if h[i].tri != h[j].tri {
		return h[i].tri < h[j].tri
	}
	return h[i].chart < h[j].chart
}

func (h lmuvGrowHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }

func (h *lmuvGrowHeap) Push(x any) { *h = append(*h, x.(lmuvGrowItem)) }

func (h *lmuvGrowHeap) Pop() any {
	old := *h
	it := old[len(old)-1]
	*h = old[:len(old)-1]
	return it
}

// lmuvMergeCharts folds charts into an edge-adjacent neighbour, smallest first, while every triangle of the merged chart stays within the angle bound of its average normal. Region growing strands slivers of one to a few triangles between the charts it grows, each costing a gutter and bleeding at lightmap scale; charts narrower than smallSide in world units merge under the looser cosRelax bound, and those under a texel under lmuvSubTexelCos. Only edges whose two faces are within the angle threshold join charts, so hard edges stay seams, except around charts under a texel, which a lightmap cannot resolve.
func lmuvMergeCharts(pos []math3d.Vec3, tris [][3]int, adj [][]int, normals []math3d.Vec3, areas []float64, triChart []int, numCharts int, cosLimit, cosRelax, smallSide float64) ([]int, int) {
	chartTris := make([][]int, numCharts)
	sumN := make([][3]float64, numCharts)
	area := make([]float64, numCharts)
	for ti, c := range triChart {
		chartTris[c] = append(chartTris[c], ti)
		w := max(areas[ti], 1e-12)
		sumN[c][0] += float64(normals[ti].X) * w
		sumN[c][1] += float64(normals[ti].Y) * w
		sumN[c][2] += float64(normals[ti].Z) * w
		area[c] += areas[ti]
	}
	// worst returns the smallest cosine between n and the normals of g.
	worst := func(g []int, n [3]float64) float64 {
		mag := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
		if mag <= 1e-12 {
			return -1
		}
		avg := math3d.Vec3{X: float32(n[0] / mag), Y: float32(n[1] / mag), Z: float32(n[2] / mag)}
		w := 1.0
		for _, ti := range g {
			w = min(w, lmuvDot3(avg, normals[ti]))
		}
		return w
	}
	// fits reports whether chart c can join t: c's triangles must be within bound of the merged normal, and t's within the stricter of bound and cosRelax unless they already were not, since region growing tests each triangle against a running average that keeps drifting.
	fits := func(c, t int, merged [3]float64, bound float64) bool {
		if worst(chartTris[c], merged) < bound {
			return false
		}
		return worst(chartTris[t], merged) >= min(bound, worst(chartTris[t], sumN[t]))-1e-9
	}

	order := make([]int, numCharts)
	for changed := true; changed; {
		changed = false
		order = order[:0]
		for c := range numCharts {
			if len(chartTris[c]) > 0 {
				order = append(order, c)
			}
		}
		slices.SortFunc(order, func(a, b int) int {
			if area[a] != area[b] {
				return cmp.Compare(area[a], area[b])
			}
			return cmp.Compare(a, b)
		})
		for _, c := range order {
			if len(chartTris[c]) == 0 {
				continue
			}
			bound, edge := cosLimit, cosLimit
			if smallSide > 0 {
				switch side := lmuvChartMinSide(pos, tris, chartTris[c], sumN[c]); {
				case side < smallSide/lmuvSmallChartTexels:
					bound, edge = lmuvSubTexelCos, lmuvSubTexelCos
				case side < smallSide:
					bound = cosRelax
				}
			}
			// Neighbours across smooth edges, by shared edge count, larger area, then id.
			var nbs [][2]int
			for _, ti := range chartTris[c] {
				for _, nb := range adj[ti] {
					t := triChart[nb]
					if t == c || lmuvDot3(normals[ti], normals[nb]) < edge {
						continue
					}
					if i := slices.IndexFunc(nbs, func(e [2]int) bool { return e[0] == t }); i >= 0 {
						nbs[i][1]++
					} else {
						nbs = append(nbs, [2]int{t, 1})
					}
				}
			}
			if len(nbs) == 0 {
				continue
			}
			slices.SortFunc(nbs, func(a, b [2]int) int {
				if a[1] != b[1] {
					return cmp.Compare(b[1], a[1])
				}
				if area[a[0]] != area[b[0]] {
					return cmp.Compare(area[b[0]], area[a[0]])
				}
				return cmp.Compare(a[0], b[0])
			})
			for _, e := range nbs {
				t := e[0]
				merged := [3]float64{sumN[c][0] + sumN[t][0], sumN[c][1] + sumN[t][1], sumN[c][2] + sumN[t][2]}
				if !fits(c, t, merged, bound) {
					continue
				}
				for _, ti := range chartTris[c] {
					triChart[ti] = t
				}
				chartTris[t] = append(chartTris[t], chartTris[c]...)
				chartTris[c] = nil
				sumN[t] = merged
				area[t] += area[c]
				area[c] = 0
				changed = true
				break
			}
		}
	}

	return triChart, lmuvCompactCharts(triChart, numCharts)
}

// lmuvChartMinSide returns the shorter side of the minimum-area bounding rectangle of chart's triangles projected along normal n.
func lmuvChartMinSide(pos []math3d.Vec3, tris [][3]int, chart []int, n [3]float64) float64 {
	u, v := lmuvPlaneBasis(n)
	verts := make([]int, 0, len(chart)*3)
	for _, ti := range chart {
		verts = append(verts, tris[ti][0], tris[ti][1], tris[ti][2])
	}
	slices.Sort(verts)
	verts = slices.Compact(verts)
	pts := make([][2]float64, len(verts))
	for i, vi := range verts {
		p := pos[vi]
		px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
		pts[i] = [2]float64{px*u[0] + py*u[1] + pz*u[2], px*v[0] + py*v[1] + pz*v[2]}
	}
	angle := lmuvMinAreaOBBAngle(pts)
	c, s := math.Cos(angle), math.Sin(angle)
	minX, minY, maxX, maxY := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, p := range pts {
		rx, ry := p[0]*c-p[1]*s, p[0]*s+p[1]*c
		minX, minY = min(minX, rx), min(minY, ry)
		maxX, maxY = max(maxX, rx), max(maxY, ry)
	}
	return min(maxX-minX, maxY-minY)
}

// lmuvPlaneBasis returns an orthonormal basis (u, v) of the plane perpendicular to n, which need not be normalized; a zero n projects along +Y. Seen from the tip of n, u is to the right and v down, as in an image, so charts read unmirrored.
func lmuvPlaneBasis(n [3]float64) (u, v [3]float64) {
	nx, ny, nz := n[0], n[1], n[2]
	mag := math.Sqrt(nx*nx + ny*ny + nz*nz)
	if mag > 1e-12 {
		nx, ny, nz = nx/mag, ny/mag, nz/mag
	} else {
		nx, ny, nz = 0, 1, 0
	}
	var ref [3]float64
	if math.Abs(ny) < 0.9 {
		ref = [3]float64{0, 1, 0}
	} else {
		ref = [3]float64{1, 0, 0}
	}
	ux := ref[1]*nz - ref[2]*ny
	uy := ref[2]*nx - ref[0]*nz
	uz := ref[0]*ny - ref[1]*nx
	umag := math.Sqrt(ux*ux + uy*uy + uz*uz)
	if umag > 1e-12 {
		ux, uy, uz = ux/umag, uy/umag, uz/umag
	} else {
		ux, uy, uz = 1, 0, 0
	}
	return [3]float64{ux, uy, uz}, [3]float64{nz*uy - ny*uz, nx*uz - nz*ux, ny*ux - nx*uy}
}

type lmuvChartProj struct {
	uAxis     [3]float64
	vAxis     [3]float64
	cosRot    float64
	sinRot    float64
	minU      float64
	minV      float64
	width     float64
	height    float64
	worldArea float64
}

func lmuvProjectPoint(p math3d.Vec3, proj lmuvChartProj) [2]float64 {
	px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
	u0 := px*proj.uAxis[0] + py*proj.uAxis[1] + pz*proj.uAxis[2]
	v0 := px*proj.vAxis[0] + py*proj.vAxis[1] + pz*proj.vAxis[2]
	ru := u0*proj.cosRot - v0*proj.sinRot - proj.minU
	rv := u0*proj.sinRot + v0*proj.cosRot - proj.minV
	if ru < 0 && ru > -1e-9 {
		ru = 0
	}
	if rv < 0 && rv > -1e-9 {
		rv = 0
	}
	return [2]float64{ru, rv}
}

func lmuvProjectCharts(pos []math3d.Vec3, tris [][3]int, normals []math3d.Vec3, areas []float64, triChart []int, numCharts int, mirrored bool) []lmuvChartProj {
	sumN := make([][3]float64, numCharts)
	chartArea := make([]float64, numCharts)
	chartVertSets := make([]map[int]struct{}, numCharts)
	for i := range numCharts {
		chartVertSets[i] = make(map[int]struct{})
	}
	for ti, tri := range tris {
		cid := triChart[ti]
		w := max(areas[ti], 1e-12)
		sumN[cid][0] += float64(normals[ti].X) * w
		sumN[cid][1] += float64(normals[ti].Y) * w
		sumN[cid][2] += float64(normals[ti].Z) * w
		chartArea[cid] += areas[ti]
		chartVertSets[cid][tri[0]] = struct{}{}
		chartVertSets[cid][tri[1]] = struct{}{}
		chartVertSets[cid][tri[2]] = struct{}{}
	}

	projs := make([]lmuvChartProj, numCharts)
	for cid := range numCharts {
		// Orthonormal basis (uAxis, vAxis) on the plane perpendicular to avgN.
		uAxis, vAxis := lmuvPlaneBasis(sumN[cid])
		if mirrored {
			uAxis = [3]float64{-uAxis[0], -uAxis[1], -uAxis[2]}
		}
		ux, uy, uz := uAxis[0], uAxis[1], uAxis[2]
		vx, vy, vz := vAxis[0], vAxis[1], vAxis[2]

		verts := make([]int, 0, len(chartVertSets[cid]))
		for v := range chartVertSets[cid] {
			verts = append(verts, v)
		}
		slices.Sort(verts)

		rawPts := make([][2]float64, len(verts))
		for i, v := range verts {
			p := pos[v]
			px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
			rawPts[i] = [2]float64{
				px*ux + py*uy + pz*uz,
				px*vx + py*vy + pz*vz,
			}
		}

		angle := lmuvMinAreaOBBAngle(rawPts)
		cosR, sinR := math.Cos(angle), math.Sin(angle)
		minU, minV := math.Inf(1), math.Inf(1)
		maxU, maxV := math.Inf(-1), math.Inf(-1)
		for _, pt := range rawPts {
			ru := pt[0]*cosR - pt[1]*sinR
			rv := pt[0]*sinR + pt[1]*cosR
			minU = min(minU, ru)
			minV = min(minV, rv)
			maxU = max(maxU, ru)
			maxV = max(maxV, rv)
		}
		if math.IsInf(minU, 1) {
			minU, minV, maxU, maxV = 0, 0, 0, 0
		}
		w := max(maxU-minU, 1e-6)
		h := max(maxV-minV, 1e-6)
		projs[cid] = lmuvChartProj{
			uAxis:     [3]float64{ux, uy, uz},
			vAxis:     [3]float64{vx, vy, vz},
			cosRot:    cosR,
			sinRot:    sinR,
			minU:      minU,
			minV:      minV,
			width:     w,
			height:    h,
			worldArea: chartArea[cid],
		}
	}
	return projs
}

// lmuvMinAreaOBBAngle finds the rotation angle (in radians) that minimizes the
// axis-aligned bounding box area of pts using its 2D convex hull edges.
func lmuvMinAreaOBBAngle(pts [][2]float64) float64 {
	if len(pts) < 2 {
		return 0
	}
	hull := lmuvConvexHull2D(pts)
	if len(hull) < 2 {
		return 0
	}
	bestAngle := 0.0
	bestArea := math.Inf(1)
	evalAngle := func(angle float64) {
		c, s := math.Cos(angle), math.Sin(angle)
		minX, minY := math.Inf(1), math.Inf(1)
		maxX, maxY := math.Inf(-1), math.Inf(-1)
		for _, p := range hull {
			rx := p[0]*c - p[1]*s
			ry := p[0]*s + p[1]*c
			minX = min(minX, rx)
			minY = min(minY, ry)
			maxX = max(maxX, rx)
			maxY = max(maxY, ry)
		}
		area := (maxX - minX) * (maxY - minY)
		if area+1e-12 < bestArea {
			bestArea = area
			bestAngle = angle
		}
	}
	evalAngle(0)
	for i := range hull {
		a := hull[i]
		b := hull[(i+1)%len(hull)]
		dx, dy := b[0]-a[0], b[1]-a[1]
		if dx*dx+dy*dy < 1e-18 {
			continue
		}
		evalAngle(-math.Atan2(dy, dx))
	}
	return bestAngle
}

func lmuvConvexHull2D(pts [][2]float64) [][2]float64 {
	sorted := slices.Clone(pts)
	slices.SortFunc(sorted, func(a, b [2]float64) int {
		if a[0] != b[0] {
			return cmp.Compare(a[0], b[0])
		}
		return cmp.Compare(a[1], b[1])
	})
	// Deduplicate identical points.
	uniq := sorted[:0]
	for _, p := range sorted {
		if len(uniq) > 0 && math.Abs(uniq[len(uniq)-1][0]-p[0]) < 1e-12 && math.Abs(uniq[len(uniq)-1][1]-p[1]) < 1e-12 {
			continue
		}
		uniq = append(uniq, p)
	}
	if len(uniq) <= 2 {
		return uniq
	}
	cross := func(o, a, b [2]float64) float64 {
		return (a[0]-o[0])*(b[1]-o[1]) - (a[1]-o[1])*(b[0]-o[0])
	}
	lower := make([][2]float64, 0, len(uniq))
	for _, p := range uniq {
		for len(lower) >= 2 && cross(lower[len(lower)-2], lower[len(lower)-1], p) <= 0 {
			lower = lower[:len(lower)-1]
		}
		lower = append(lower, p)
	}
	upper := make([][2]float64, 0, len(uniq))
	for i := len(uniq) - 1; i >= 0; i-- {
		p := uniq[i]
		for len(upper) >= 2 && cross(upper[len(upper)-2], upper[len(upper)-1], p) <= 0 {
			upper = upper[:len(upper)-1]
		}
		upper = append(upper, p)
	}
	return append(lower[:len(lower)-1], upper[:len(upper)-1]...)
}

// lmuvSplitVerticesForCharts duplicates vertices only where a vertex is shared
// across two or more distinct lightmap charts, preserving all vertex attributes.
// lmuvSplitVerticesForCharts splits the vertices of m that charts share. It keeps TEXCOORD_0 and, when keepUV2 (the coordinates go into TEXCOORD_0), TEXCOORD_1.
func lmuvSplitVerticesForCharts(m *render3d.Mesh, tris [][3]int, triChart []int, keepUV2 bool) (out render3d.Mesh, srcIdx []int, vertChart []int, hadUV0 bool) {
	nOrig := len(m.Positions)
	hasUV2 := keepUV2 && len(m.UV2s) == nOrig && nOrig > 0
	hasNorm := len(m.Normals) == nOrig && nOrig > 0
	hasTan := len(m.Tangents) == nOrig && nOrig > 0
	hadUV0 = len(m.UVs) == nOrig && nOrig > 0
	hasColor := len(m.Colors) == nOrig && nOrig > 0
	hasLinearColor := len(m.LinearColors) == nOrig && nOrig > 0

	// Fast path: check if every referenced vertex belongs to at most one chart.
	firstChart := make([]int, nOrig)
	for i := range firstChart {
		firstChart[i] = -1
	}
	needsSplit := false
	for ti, tri := range tris {
		cid := triChart[ti]
		for _, v := range tri {
			if firstChart[v] == -1 {
				firstChart[v] = cid
			} else if firstChart[v] != cid {
				needsSplit = true
			}
		}
	}

	if !needsSplit && len(m.Indices) == len(tris)*3 {
		out = *m
		vertChart = make([]int, nOrig)
		for i, cid := range firstChart {
			if cid < 0 {
				vertChart[i] = 0
			} else {
				vertChart[i] = cid
			}
		}
		return out, nil, vertChart, hadUV0
	}

	type splitKey struct {
		src   int
		chart int
	}
	welded := make(map[splitKey]uint32, nOrig)
	out.Positions = make([]math3d.Vec3, 0, nOrig)
	if hasNorm {
		out.Normals = make([]math3d.Vec3, 0, nOrig)
	}
	if hasTan {
		out.Tangents = make([]math3d.Vec4, 0, nOrig)
	}
	if hadUV0 {
		out.UVs = make([]math3d.Vec2, 0, nOrig)
	}
	if hasUV2 {
		out.UV2s = make([]math3d.Vec2, 0, nOrig)
	}
	if hasColor {
		out.Colors = make([]core.Color, 0, nOrig)
	}
	if hasLinearColor {
		out.LinearColors = make([]math3d.Vec4, 0, nOrig)
	}
	out.Indices = make([]uint32, 0, len(tris)*3)
	srcIdx = make([]int, 0, nOrig)
	vertChart = make([]int, 0, nOrig)

	for ti, tri := range tris {
		cid := triChart[ti]
		for _, src := range tri {
			key := splitKey{src: src, chart: cid}
			if idx, ok := welded[key]; ok {
				out.Indices = append(out.Indices, idx)
				continue
			}
			newIdx := uint32(len(out.Positions))
			welded[key] = newIdx
			srcIdx = append(srcIdx, src)
			vertChart = append(vertChart, cid)
			out.Positions = append(out.Positions, m.Positions[src])
			if hasNorm {
				out.Normals = append(out.Normals, m.Normals[src])
			}
			if hasTan {
				out.Tangents = append(out.Tangents, m.Tangents[src])
			}
			if hadUV0 {
				out.UVs = append(out.UVs, m.UVs[src])
			}
			if hasUV2 {
				out.UV2s = append(out.UV2s, m.UV2s[src])
			}
			if hasColor {
				out.Colors = append(out.Colors, m.Colors[src])
			}
			if hasLinearColor {
				out.LinearColors = append(out.LinearColors, m.LinearColors[src])
			}
			out.Indices = append(out.Indices, newIdx)
		}
	}
	meshfaces.Carry(&out, m)
	return out, srcIdx, vertChart, hadUV0
}

func lmuvExpandVec4(in []math3d.Vec4, srcIdx []int, origN int) []math3d.Vec4 {
	if len(in) != origN || origN == 0 {
		return in
	}
	out := make([]math3d.Vec4, len(srcIdx))
	for i, src := range srcIdx {
		out[i] = in[src]
	}
	return out
}

func lmuvExpandSkin(s *scenemodel.PartSkin, srcIdx []int) *scenemodel.PartSkin {
	if s == nil {
		return nil
	}
	out := &scenemodel.PartSkin{
		Joints:  make([][4]uint16, len(srcIdx)),
		Weights: make([]math3d.Vec4, len(srcIdx)),
	}
	for i, src := range srcIdx {
		if src < len(s.Joints) {
			out.Joints[i] = s.Joints[src]
		}
		if src < len(s.Weights) {
			out.Weights[i] = s.Weights[src]
		}
	}
	return out
}

func lmuvExpandMorphTargets(targets []scenemodel.MorphTarget, srcIdx []int, origN int) []scenemodel.MorphTarget {
	out := make([]scenemodel.MorphTarget, len(targets))
	for ti, mt := range targets {
		cp := scenemodel.MorphTarget{Name: mt.Name}
		if len(mt.Positions) == origN {
			cp.Positions = make([]math3d.Vec3, len(srcIdx))
			for i, src := range srcIdx {
				cp.Positions[i] = mt.Positions[src]
			}
		}
		if len(mt.Normals) == origN {
			cp.Normals = make([]math3d.Vec3, len(srcIdx))
			for i, src := range srcIdx {
				cp.Normals[i] = mt.Normals[src]
			}
		}
		out[ti] = cp
	}
	return out
}

type lmuvSkylineSeg struct {
	x float64
	y float64
	w float64
}

// lmuvPackCharts finds the maximum uniform world-to-UV scale factor s such that all charts, each at least minSide on both axes, fit in cells of the unit square that keep pad between every pair of charts and pad/2 along the border. Placements are cell corners; a chart starts pad/2 inside its cell.
func lmuvPackCharts(charts []lmuvChart, pad, minSide float64) (float64, []lmuvPlacement, error) {
	n := len(charts)
	if n == 0 {
		return 1, nil, nil
	}
	const binSize = 1.0
	usable := 1.0 - pad
	if usable <= minSide {
		return 0, nil, fmt.Errorf("margin leaves no usable atlas area")
	}

	// Deterministic chart ordering: largest dimension descending, then bounding area descending, then index.
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(a, b int) int {
		ma := max(charts[a].width, charts[a].height)
		mb := max(charts[b].width, charts[b].height)
		if ma != mb {
			if ma > mb {
				return -1
			}
			return 1
		}
		aa := charts[a].width * charts[a].height
		ab := charts[b].width * charts[b].height
		if aa != ab {
			if aa > ab {
				return -1
			}
			return 1
		}
		return cmp.Compare(a, b)
	})

	var sumRectArea, maxDim float64
	for _, ch := range charts {
		sumRectArea += ch.width * ch.height
		maxDim = max(maxDim, max(ch.width, ch.height))
	}
	hi := usable / max(maxDim, 1e-9)
	if sumRectArea > 1e-18 {
		areaBound := usable / math.Sqrt(sumRectArea)
		hi = min(hi, areaBound)
	}

	// Quick feasibility check at tiny scale.
	if _, ok := lmuvTrySkylinePack(charts, order, 1e-9, pad, minSide, binSize); !ok {
		return 0, nil, fmt.Errorf("%d charts cannot fit with a %.4f UV gutter; lower -margin or raise -resolution", n, pad)
	}

	lo := 0.0
	if bestPl, ok := lmuvTrySkylinePack(charts, order, hi, pad, minSide, binSize); ok {
		return hi, bestPl, nil
	}
	for range lmuvPackBinaryIter {
		mid := 0.5 * (lo + hi)
		if _, ok := lmuvTrySkylinePack(charts, order, mid, pad, minSide, binSize); ok {
			lo = mid
		} else {
			hi = mid
		}
	}
	placements, ok := lmuvTrySkylinePack(charts, order, lo, pad, minSide, binSize)
	if !ok {
		return 0, nil, fmt.Errorf("failed to pack %d charts", n)
	}
	return lo, placements, nil
}

func lmuvTrySkylinePack(charts []lmuvChart, order []int, scale, pad, minSide, binSize float64) ([]lmuvPlacement, bool) {
	skyline := make([]lmuvSkylineSeg, 1, 32)
	skyline[0] = lmuvSkylineSeg{x: 0, y: 0, w: binSize}
	placements := make([]lmuvPlacement, len(charts))

	for _, ci := range order {
		ch := charts[ci]
		cw := max(ch.width*scale, minSide)
		chh := max(ch.height*scale, minSide)
		rw0 := cw + pad
		rh0 := chh + pad
		rw1 := chh + pad
		rh1 := cw + pad

		bestIdx := -1
		bestX := 0.0
		bestY := math.Inf(1)
		bestTop := math.Inf(1)
		bestW := 0.0
		bestH := 0.0
		bestRot := false

		for rot := range 2 {
			rw, rh := rw0, rh0
			if rot == 1 {
				if math.Abs(rw0-rw1) < 1e-12 && math.Abs(rh0-rh1) < 1e-12 {
					continue
				}
				rw, rh = rw1, rh1
			}
			for i := range skyline {
				x := skyline[i].x
				if x+rw > binSize+1e-12 {
					continue
				}
				y, fits := lmuvSkylineFitY(skyline, i, rw, binSize)
				if !fits || y+rh > binSize+1e-12 {
					continue
				}
				top := y + rh
				if top+1e-12 < bestTop ||
					(math.Abs(top-bestTop) <= 1e-12 && (y+1e-12 < bestY || (math.Abs(y-bestY) <= 1e-12 && x < bestX))) {
					bestIdx = i
					bestX = x
					bestY = y
					bestTop = top
					bestW = rw
					bestH = rh
					bestRot = rot == 1
				}
			}
		}
		if bestIdx < 0 {
			return nil, false
		}
		placements[ci] = lmuvPlacement{x: bestX, y: bestY, rotated: bestRot}
		skyline = lmuvSkylineInsert(skyline, bestIdx, bestX, bestY+bestH, bestW)
	}
	return placements, true
}

func lmuvSkylineFitY(skyline []lmuvSkylineSeg, startIdx int, width, binSize float64) (float64, bool) {
	x := skyline[startIdx].x
	if x+width > binSize+1e-12 {
		return 0, false
	}
	rem := width
	maxY := skyline[startIdx].y
	for i := startIdx; i < len(skyline) && rem > 1e-12; i++ {
		if skyline[i].y > maxY {
			maxY = skyline[i].y
		}
		rem -= skyline[i].w
	}
	if rem > 1e-11 {
		return 0, false
	}
	return maxY, true
}

func lmuvSkylineInsert(skyline []lmuvSkylineSeg, idx int, x, newY, width float64) []lmuvSkylineSeg {
	newSeg := lmuvSkylineSeg{x: x, y: newY, w: width}
	// Insert newSeg at idx.
	skyline = append(skyline, lmuvSkylineSeg{})
	copy(skyline[idx+1:], skyline[idx:])
	skyline[idx] = newSeg

	// Clip or remove subsequent segments covered by [x, x+width].
	right := x + width
	for i := idx + 1; i < len(skyline); {
		seg := skyline[i]
		if seg.x < right-1e-12 {
			overlap := right - seg.x
			if overlap >= seg.w-1e-12 {
				skyline = append(skyline[:i], skyline[i+1:]...)
				continue
			}
			skyline[i].x += overlap
			skyline[i].w -= overlap
			break
		}
		break
	}

	// Merge adjacent segments with identical height.
	for i := 0; i+1 < len(skyline); {
		if math.Abs(skyline[i].y-skyline[i+1].y) <= 1e-12 {
			skyline[i].w += skyline[i+1].w
			skyline = append(skyline[:i+1], skyline[i+2:]...)
			continue
		}
		i++
	}
	return skyline
}

func lmuvMinTexelGapPx(boxes [][4]float64, res int) float64 {
	if len(boxes) == 0 {
		return 0
	}
	minGapUV := math.Inf(1)
	// Across the border, a chart's neighbour is the chart on the opposite edge of a tiled atlas.
	minU, minV, maxU, maxV := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for _, b := range boxes {
		minU, minV = min(minU, b[0]), min(minV, b[1])
		maxU, maxV = max(maxU, b[2]), max(maxV, b[3])
	}
	minGapUV = min(minGapUV, minU+1-maxU, minV+1-maxV)
	// Pairwise inter-chart AABB gaps.
	for i := range boxes {
		a := boxes[i]
		for j := i + 1; j < len(boxes); j++ {
			b := boxes[j]
			dx := max(0.0, max(a[0]-b[2], b[0]-a[2]))
			dy := max(0.0, max(a[1]-b[3], b[1]-a[3]))
			gap := math.Hypot(dx, dy)
			minGapUV = min(minGapUV, gap)
		}
	}
	if math.IsInf(minGapUV, 1) || minGapUV < 0 {
		return 0
	}
	return minGapUV * float64(res)
}
