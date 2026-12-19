package authormeshlightmap

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	mlmpDefaultUVChannel  = 1
	mlmpDefaultAngleLimit = 66.0
	mlmpDefaultResolution = 512
	mlmpDefaultPadPixels  = 4
	mlmpWeldEps           = 1e-5
	mlmpEps               = 1e-12
	mlmpPackMinDim        = 1e-6
	mlmpMaxFreeRects      = 512
)

// MeshLightmapOptions configures BuildMeshLightmapBuilt and BuildMeshLightmapGLB.
type MeshLightmapOptions struct {
	// UVChannel selects the destination UV attribute: 1 writes TEXCOORD_1 (default, preserving TEXCOORD_0),
	// 0 writes directly to TEXCOORD_0.
	UVChannel int
	// AngleLimit is the maximum face-normal deviation in degrees within a planar chart (range [1, 179], default 66).
	AngleLimit float64
	// Resolution is the target lightmap atlas resolution in pixels (range [16, 16384], default 512).
	Resolution int
	// PadPixels is the gutter padding between charts in pixels (>= 0, default 4).
	PadPixels int
}

// DefaultMeshLightmapOptions returns the default lightmap unwrap and pack options.
func DefaultMeshLightmapOptions() MeshLightmapOptions {
	return MeshLightmapOptions{
		UVChannel:  mlmpDefaultUVChannel,
		AngleLimit: mlmpDefaultAngleLimit,
		Resolution: mlmpDefaultResolution,
		PadPixels:  mlmpDefaultPadPixels,
	}
}

// MeshLightmapReport summarizes a BuildMeshLightmapBuilt or BuildMeshLightmapGLB run.
type MeshLightmapReport struct {
	Input        string     `json:"input,omitempty"`
	Output       string     `json:"output,omitempty"`
	UVChannel    int        `json:"uvChannel"`
	Resolution   int        `json:"resolution"`
	PadPixels    int        `json:"padPixels"`
	AngleLimit   float64    `json:"angleLimit"`
	ChartCount   int        `json:"chartCount"`
	Vertices     int        `json:"vertices"`
	Triangles    int        `json:"triangles"`
	Coverage     float64    `json:"coverage"`
	TexelDensity float64    `json:"texelDensity"`
	UVMin        [2]float64 `json:"uvMin"`
	UVMax        [2]float64 `json:"uvMax"`
}

func mlmpValidateOptions(opts MeshLightmapOptions) error {
	if opts.UVChannel != 0 && opts.UVChannel != 1 {
		return fmt.Errorf("meshlightmap: uv-channel must be 0 or 1, got %d", opts.UVChannel)
	}
	if !mlmpIsFiniteFloat(opts.AngleLimit) || opts.AngleLimit < 1 || opts.AngleLimit > 179 {
		return fmt.Errorf("meshlightmap: angle must be in [1, 179], got %v", opts.AngleLimit)
	}
	if opts.Resolution < 16 || opts.Resolution > 16384 {
		return fmt.Errorf("meshlightmap: resolution must be in [16, 16384], got %d", opts.Resolution)
	}
	if opts.PadPixels < 0 || opts.PadPixels*2 >= opts.Resolution {
		return fmt.Errorf("meshlightmap: pad-pixels must be >= 0 and < resolution/2, got %d (resolution %d)", opts.PadPixels, opts.Resolution)
	}
	return nil
}

type mlmpVec3 struct {
	x, y, z float64
}

func (v mlmpVec3) Sub(o mlmpVec3) mlmpVec3 {
	return mlmpVec3{v.x - o.x, v.y - o.y, v.z - o.z}
}

func (v mlmpVec3) Add(o mlmpVec3) mlmpVec3 {
	return mlmpVec3{v.x + o.x, v.y + o.y, v.z + o.z}
}

func (v mlmpVec3) Scale(s float64) mlmpVec3 {
	return mlmpVec3{v.x * s, v.y * s, v.z * s}
}

func (v mlmpVec3) Dot(o mlmpVec3) float64 {
	return v.x*o.x + v.y*o.y + v.z*o.z
}

func (v mlmpVec3) Cross(o mlmpVec3) mlmpVec3 {
	return mlmpVec3{
		v.y*o.z - v.z*o.y,
		v.z*o.x - v.x*o.z,
		v.x*o.y - v.y*o.x,
	}
}

func (v mlmpVec3) Length() float64 {
	return math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
}

func (v mlmpVec3) Normalized() (mlmpVec3, bool) {
	l := v.Length()
	if l <= mlmpEps {
		return mlmpVec3{}, false
	}
	return mlmpVec3{v.x / l, v.y / l, v.z / l}, true
}

type mlmpPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mlmpEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type mlmpTri struct {
	i0, i1, i2 uint32
	normal     mlmpVec3
	area       float64
}

type mlmpPartData struct {
	part     *scenemodel.Part
	worldPos []mlmpVec3
	tris     []mlmpTri
	chartOf  []int // global chart index per triangle
}

type mlmpChart struct {
	id      int
	partIdx int
	triIdxs []int
	uAxis   mlmpVec3
	vAxis   mlmpVec3
	minU    float64
	minV    float64
	width   float64
	height  float64
	packW   float64
	packH   float64
	area2D  float64
}

type mlmpRect struct {
	x, y, w, h float64
}

type mlmpPlacement struct {
	x, y    float64
	w, h    float64
	rotated bool
}

// BuildMeshLightmapBuilt partitions all meshes in b into non-overlapping planar charts by face-normal
// angle threshold, projects each chart onto its best-fit orthonormal tangent plane preserving world
// area ratios, and packs all charts into [0, 1]^2 with pixel-accurate gutter padding on opts.UVChannel.
func BuildMeshLightmapBuilt(b *scenemodel.Built, opts MeshLightmapOptions) (MeshLightmapReport, error) {
	if b == nil {
		return MeshLightmapReport{}, errors.New("meshlightmap: nil built scene")
	}
	if err := mlmpValidateOptions(opts); err != nil {
		return MeshLightmapReport{}, err
	}

	rep := MeshLightmapReport{
		UVChannel:  opts.UVChannel,
		Resolution: opts.Resolution,
		PadPixels:  opts.PadPixels,
		AngleLimit: opts.AngleLimit,
	}

	var parts []mlmpPartData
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
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			pd := mlmpExtractPart(p, wm)
			if len(pd.tris) == 0 {
				continue
			}
			parts = append(parts, pd)
		}
	}

	if len(parts) == 0 {
		return rep, nil
	}

	cosLimit := math.Cos(opts.AngleLimit * math.Pi / 180.0)
	var charts []mlmpChart

	for pi := range parts {
		pd := &parts[pi]
		partCharts := mlmpClusterPart(pd, pi, len(charts), cosLimit)
		charts = append(charts, partCharts...)
	}

	if len(charts) == 0 {
		return rep, nil
	}

	// Project each chart onto its area-weighted average-normal orthonormal tangent plane.
	for ci := range charts {
		mlmpProjectChart(&charts[ci], &parts[charts[ci].partIdx])
	}

	// Pack all charts globally into [0, 1]^2 via MaxRects BSSF + binary search on scale.
	margin := float64(opts.PadPixels) / float64(opts.Resolution)
	scale, effMargin, placements := mlmpPackCharts(charts, margin)
	halfPad := 0.5 * effMargin

	// Rewrite each part, splitting shared vertices along chart seams and writing target UV channel.
	hasUVBounds := false
	totalUVArea := 0.0

	for pi := range parts {
		pd := &parts[pi]
		vCount, tCount, uvArea, uvMin, uvMax, ok := mlmpApplyPart(pd, charts, placements, scale, halfPad, opts.UVChannel)
		rep.Vertices += vCount
		rep.Triangles += tCount
		totalUVArea += uvArea
		if ok {
			if !hasUVBounds {
				rep.UVMin = uvMin
				rep.UVMax = uvMax
				hasUVBounds = true
			} else {
				if uvMin[0] < rep.UVMin[0] {
					rep.UVMin[0] = uvMin[0]
				}
				if uvMin[1] < rep.UVMin[1] {
					rep.UVMin[1] = uvMin[1]
				}
				if uvMax[0] > rep.UVMax[0] {
					rep.UVMax[0] = uvMax[0]
				}
				if uvMax[1] > rep.UVMax[1] {
					rep.UVMax[1] = uvMax[1]
				}
			}
		}
	}

	rep.ChartCount = len(charts)
	if totalUVArea < 0 {
		totalUVArea = 0
	}
	if totalUVArea > 1 {
		totalUVArea = 1
	}
	rep.Coverage = mlmpCleanZero64(totalUVArea)
	rep.TexelDensity = mlmpCleanZero64(scale * float64(opts.Resolution))
	rep.UVMin[0] = mlmpCleanZero64(rep.UVMin[0])
	rep.UVMin[1] = mlmpCleanZero64(rep.UVMin[1])
	rep.UVMax[0] = mlmpCleanZero64(rep.UVMax[0])
	rep.UVMax[1] = mlmpCleanZero64(rep.UVMax[1])

	return rep, nil
}

// BuildMeshLightmapGLB loads inPath, unwraps and packs non-overlapping lightmap UVs according to opts,
// and writes the resulting deterministic GLB atomically to outPath.
func BuildMeshLightmapGLB(inPath, outPath string, opts MeshLightmapOptions) (MeshLightmapReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshLightmapReport{}, errors.New("meshlightmap: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshLightmapReport{}, errors.New("meshlightmap: output path is required")
	}
	if err := mlmpValidateOptions(opts); err != nil {
		return MeshLightmapReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshLightmapReport{}, fmt.Errorf("meshlightmap: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshLightmapReport{}, fmt.Errorf("meshlightmap: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshLightmapReport{}, fmt.Errorf("meshlightmap: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshLightmapReport{}, fmt.Errorf("meshlightmap: load %s: %s", inPath, d.Message)
			}
		}
		return MeshLightmapReport{}, fmt.Errorf("meshlightmap: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := BuildMeshLightmapBuilt(sc.Built, opts)
	if err != nil {
		return MeshLightmapReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshLightmapReport{}, fmt.Errorf("meshlightmap: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshLightmapReport{}, fmt.Errorf("meshlightmap: mkdir: %w", err)
	}
	if err := mlmpWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshLightmapReport{}, fmt.Errorf("meshlightmap: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mlmpExtractPart(p *scenemodel.Part, wm math3d.Mat4) mlmpPartData {
	m := &p.Mesh
	nVerts := len(m.Positions)
	worldPos := make([]mlmpVec3, nVerts)
	for i, pos := range m.Positions {
		wp := wm.TransformPoint(pos)
		worldPos[i] = mlmpVec3{float64(wp.X), float64(wp.Y), float64(wp.Z)}
	}

	var triCount int
	indexed := len(m.Indices) >= 3
	if indexed {
		triCount = len(m.Indices) / 3
	} else {
		triCount = nVerts / 3
	}

	tris := make([]mlmpTri, 0, triCount)
	for t := 0; t < triCount; t++ {
		var i0, i1, i2 uint32
		if indexed {
			i0 = m.Indices[t*3]
			i1 = m.Indices[t*3+1]
			i2 = m.Indices[t*3+2]
		} else {
			i0 = uint32(t * 3)
			i1 = uint32(t*3 + 1)
			i2 = uint32(t*3 + 2)
		}
		if int(i0) >= nVerts || int(i1) >= nVerts || int(i2) >= nVerts {
			continue
		}
		p0, p1, p2 := worldPos[i0], worldPos[i1], worldPos[i2]
		cross := p1.Sub(p0).Cross(p2.Sub(p0))
		mag := cross.Length()
		var normal mlmpVec3
		var area float64
		if mag > mlmpEps {
			normal = mlmpVec3{cross.x / mag, cross.y / mag, cross.z / mag}
			area = 0.5 * mag
		} else {
			normal = mlmpVec3{0, 1, 0}
			area = 0
		}
		tris = append(tris, mlmpTri{
			i0:     i0,
			i1:     i1,
			i2:     i2,
			normal: normal,
			area:   area,
		})
	}

	return mlmpPartData{
		part:     p,
		worldPos: worldPos,
		tris:     tris,
		chartOf:  make([]int, len(tris)),
	}
}

func mlmpClusterPart(pd *mlmpPartData, partIdx int, chartIDOffset int, cosLimit float64) []mlmpChart {
	nVerts := len(pd.worldPos)
	nTris := len(pd.tris)

	// Spatial vertex welding at mlmpWeldEps for robust adjacency across split hard-edge seams.
	weldID := make([]int, nVerts)
	posToWeld := make(map[mlmpPosKey]int, nVerts)
	nextWeld := 0
	for i, wp := range pd.worldPos {
		k := mlmpPosKey{
			X: int64(math.Round(wp.x / mlmpWeldEps)),
			Y: int64(math.Round(wp.y / mlmpWeldEps)),
			Z: int64(math.Round(wp.z / mlmpWeldEps)),
		}
		id, ok := posToWeld[k]
		if !ok {
			id = nextWeld
			posToWeld[k] = id
			nextWeld++
		}
		weldID[i] = id
	}

	edgeToTris := make(map[mlmpEdgeKey][]int, nTris*3)
	addEdge := func(a, b, triIdx int) {
		if a == b {
			return
		}
		if a > b {
			a, b = b, a
		}
		k := mlmpEdgeKey{A: a, B: b}
		edgeToTris[k] = append(edgeToTris[k], triIdx)
	}
	for t, tri := range pd.tris {
		w0, w1, w2 := weldID[tri.i0], weldID[tri.i1], weldID[tri.i2]
		addEdge(w0, w1, t)
		addEdge(w1, w2, t)
		addEdge(w2, w0, t)
	}

	adj := make([][]int, nTris)
	for _, list := range edgeToTris {
		if len(list) < 2 {
			continue
		}
		for i := 0; i < len(list); i++ {
			ti := list[i]
			for j := i + 1; j < len(list); j++ {
				tj := list[j]
				if ti == tj {
					continue
				}
				adj[ti] = append(adj[ti], tj)
				adj[tj] = append(adj[tj], ti)
			}
		}
	}
	for t := range adj {
		if len(adj[t]) > 1 {
			sort.Ints(adj[t])
			adj[t] = mlmpDedupeSortedInts(adj[t])
		}
	}

	for i := range pd.chartOf {
		pd.chartOf[i] = -1
	}

	var charts []mlmpChart
	queue := make([]int, 0, 64)

	for seed := 0; seed < nTris; seed++ {
		if pd.chartOf[seed] != -1 {
			continue
		}
		globalID := chartIDOffset + len(charts)
		pd.chartOf[seed] = globalID

		seedNormal := pd.tris[seed].normal
		seedWeight := math.Max(pd.tris[seed].area, mlmpEps)
		sumN := seedNormal.Scale(seedWeight)
		avgN := seedNormal

		triIdxs := []int{seed}
		queue = queue[:0]
		queue = append(queue, seed)

		for head := 0; head < len(queue); head++ {
			cur := queue[head]
			for _, nb := range adj[cur] {
				if pd.chartOf[nb] != -1 {
					continue
				}
				nbN := pd.tris[nb].normal
				if nbN.Dot(seedNormal) < cosLimit || nbN.Dot(avgN) < cosLimit {
					continue
				}
				pd.chartOf[nb] = globalID
				triIdxs = append(triIdxs, nb)
				queue = append(queue, nb)

				w := math.Max(pd.tris[nb].area, mlmpEps)
				sumN = sumN.Add(nbN.Scale(w))
				if norm, ok := sumN.Normalized(); ok {
					avgN = norm
				}
			}
		}

		charts = append(charts, mlmpChart{
			id:      globalID,
			partIdx: partIdx,
			triIdxs: triIdxs,
		})
	}

	return charts
}

func mlmpProjectChart(c *mlmpChart, pd *mlmpPartData) {
	var sumN mlmpVec3
	for _, ti := range c.triIdxs {
		tri := pd.tris[ti]
		w := math.Max(tri.area, mlmpEps)
		sumN = sumN.Add(tri.normal.Scale(w))
	}
	avgN, ok := sumN.Normalized()
	if !ok {
		avgN = mlmpVec3{0, 1, 0}
	}

	// Build deterministic right-handed orthonormal basis (uAxis, vAxis, avgN).
	ref := mlmpVec3{0, 1, 0}
	if math.Abs(avgN.y) >= 0.9 {
		ref = mlmpVec3{1, 0, 0}
	}
	uAxis, ok := ref.Cross(avgN).Normalized()
	if !ok {
		uAxis = mlmpVec3{1, 0, 0}
	}
	vAxis := avgN.Cross(uAxis)
	c.uAxis = uAxis
	c.vAxis = vAxis

	minU, minV := math.Inf(1), math.Inf(1)
	maxU, maxV := math.Inf(-1), math.Inf(-1)
	area2D := 0.0

	for _, ti := range c.triIdxs {
		tri := pd.tris[ti]
		p0, p1, p2 := pd.worldPos[tri.i0], pd.worldPos[tri.i1], pd.worldPos[tri.i2]
		u0, v0 := p0.Dot(uAxis), p0.Dot(vAxis)
		u1, v1 := p1.Dot(uAxis), p1.Dot(vAxis)
		u2, v2 := p2.Dot(uAxis), p2.Dot(vAxis)

		for _, uv := range [3][2]float64{{u0, v0}, {u1, v1}, {u2, v2}} {
			if uv[0] < minU {
				minU = uv[0]
			}
			if uv[0] > maxU {
				maxU = uv[0]
			}
			if uv[1] < minV {
				minV = uv[1]
			}
			if uv[1] > maxV {
				maxV = uv[1]
			}
		}

		triA := 0.5 * math.Abs((u1-u0)*(v2-v0)-(u2-u0)*(v1-v0))
		area2D += triA
	}

	if math.IsInf(minU, 1) {
		minU, maxU, minV, maxV = 0, 0, 0, 0
	}
	c.minU = minU
	c.minV = minV
	c.width = maxU - minU
	c.height = maxV - minV
	c.packW = math.Max(c.width, mlmpPackMinDim)
	c.packH = math.Max(c.height, mlmpPackMinDim)
	c.area2D = area2D
}

func mlmpPackCharts(charts []mlmpChart, margin float64) (float64, float64, []mlmpPlacement) {
	n := len(charts)
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	sort.Slice(order, func(i, j int) bool {
		ci, cj := &charts[order[i]], &charts[order[j]]
		mi := math.Max(ci.packW, ci.packH)
		mj := math.Max(cj.packW, cj.packH)
		if math.Abs(mi-mj) > mlmpEps {
			return mi > mj
		}
		ai := ci.packW * ci.packH
		aj := cj.packW * cj.packH
		if math.Abs(ai-aj) > mlmpEps {
			return ai > aj
		}
		return ci.id < cj.id
	})

	effMargin := margin
	if effMargin > 0 {
		// Ensure N charts with margin can fit inside [0, 1]^2 even for extreme chart counts.
		if _, ok := mlmpTryPackMaxRects(charts, order, 1e-9, effMargin); !ok {
			gridSide := math.Ceil(math.Sqrt(float64(n)))
			if gridSide < 1 {
				gridSide = 1
			}
			maxSafe := 0.5 / gridSide
			if maxSafe < effMargin {
				effMargin = maxSafe
			}
			for effMargin > 0 {
				if _, ok := mlmpTryPackMaxRects(charts, order, 1e-9, effMargin); ok {
					break
				}
				effMargin *= 0.5
				if effMargin < 1e-7 {
					effMargin = 0
					break
				}
			}
		}
	}

	totalArea := 0.0
	maxDim := 0.0
	for i := range charts {
		totalArea += charts[i].packW * charts[i].packH
		if charts[i].packW > maxDim {
			maxDim = charts[i].packW
		}
		if charts[i].packH > maxDim {
			maxDim = charts[i].packH
		}
	}

	hi := (1.0 - effMargin) / math.Max(maxDim, mlmpPackMinDim)
	if totalArea > mlmpEps {
		areaHi := math.Sqrt(1.0 / totalArea)
		if areaHi < hi {
			hi = areaHi
		}
	}
	if hi <= 0 || !mlmpIsFiniteFloat(hi) {
		hi = 1.0
	}

	// Guarantee a valid lower bound placement.
	lo := 0.0
	bestPlacements, ok := mlmpTryPackMaxRects(charts, order, hi, effMargin)
	if ok {
		return hi, effMargin, bestPlacements
	}

	for iter := 0; iter < 30; iter++ {
		mid := 0.5 * (lo + hi)
		if pl, fits := mlmpTryPackMaxRects(charts, order, mid, effMargin); fits {
			lo = mid
			bestPlacements = pl
		} else {
			hi = mid
		}
	}

	if bestPlacements == nil {
		// Fallback grid placement if numerical precision prevented fitting even at lo=0.
		bestPlacements = mlmpFallbackGridPack(n)
		lo = 0
		effMargin = 0
	}
	return lo, effMargin, bestPlacements
}

func mlmpFallbackGridPack(n int) []mlmpPlacement {
	side := int(math.Ceil(math.Sqrt(float64(n))))
	if side < 1 {
		side = 1
	}
	cell := 1.0 / float64(side)
	pl := make([]mlmpPlacement, n)
	for i := 0; i < n; i++ {
		r := i / side
		c := i % side
		pl[i] = mlmpPlacement{
			x: float64(c) * cell,
			y: float64(r) * cell,
			w: cell,
			h: cell,
		}
	}
	return pl
}

// mlmpTryPackMaxRects packs charts in sorted order into [0, 1]^2 using MaxRects Best Short Side Fit.
func mlmpTryPackMaxRects(charts []mlmpChart, order []int, scale, margin float64) ([]mlmpPlacement, bool) {
	freeRects := []mlmpRect{{x: 0, y: 0, w: 1, h: 1}}
	placements := make([]mlmpPlacement, len(charts))
	const fitEps = 1e-12

	for _, ci := range order {
		ch := &charts[ci]
		rw := ch.packW*scale + margin
		rh := ch.packH*scale + margin

		bestScore1 := math.Inf(1)
		bestScore2 := math.Inf(1)
		bestX, bestY := 0.0, 0.0
		bestW, bestH := 0.0, 0.0
		bestRot := false
		found := false

		for _, fr := range freeRects {
			// Unrotated
			if rw <= fr.w+fitEps && rh <= fr.h+fitEps {
				leftH := math.Abs(fr.w - rw)
				leftV := math.Abs(fr.h - rh)
				shortSide := math.Min(leftH, leftV)
				longSide := math.Max(leftH, leftV)
				if mlmpBetterPlacement(shortSide, longSide, fr.y, fr.x, bestScore1, bestScore2, bestY, bestX, found) {
					bestScore1, bestScore2 = shortSide, longSide
					bestX, bestY = fr.x, fr.y
					bestW, bestH = rw, rh
					bestRot = false
					found = true
				}
			}
			// Rotated 90 degrees
			if rh <= fr.w+fitEps && rw <= fr.h+fitEps {
				leftH := math.Abs(fr.w - rh)
				leftV := math.Abs(fr.h - rw)
				shortSide := math.Min(leftH, leftV)
				longSide := math.Max(leftH, leftV)
				if mlmpBetterPlacement(shortSide, longSide, fr.y, fr.x, bestScore1, bestScore2, bestY, bestX, found) {
					bestScore1, bestScore2 = shortSide, longSide
					bestX, bestY = fr.x, fr.y
					bestW, bestH = rh, rw
					bestRot = true
					found = true
				}
			}
		}

		if !found {
			return nil, false
		}

		placed := mlmpRect{x: bestX, y: bestY, w: bestW, h: bestH}
		placements[ci] = mlmpPlacement{
			x:       bestX,
			y:       bestY,
			w:       bestW,
			h:       bestH,
			rotated: bestRot,
		}

		// Split all overlapping free rectangles.
		nextFree := make([]mlmpRect, 0, len(freeRects)+4)
		for _, fr := range freeRects {
			if !mlmpRectsOverlap(fr, placed) {
				nextFree = append(nextFree, fr)
				continue
			}
			// Left split
			if placed.x > fr.x+fitEps && placed.x < fr.x+fr.w {
				nextFree = append(nextFree, mlmpRect{
					x: fr.x, y: fr.y, w: placed.x - fr.x, h: fr.h,
				})
			}
			// Right split
			if placed.x+placed.w < fr.x+fr.w-fitEps {
				nextFree = append(nextFree, mlmpRect{
					x: placed.x + placed.w, y: fr.y, w: (fr.x + fr.w) - (placed.x + placed.w), h: fr.h,
				})
			}
			// Bottom split
			if placed.y > fr.y+fitEps && placed.y < fr.y+fr.h {
				nextFree = append(nextFree, mlmpRect{
					x: fr.x, y: fr.y, w: fr.w, h: placed.y - fr.y,
				})
			}
			// Top split
			if placed.y+placed.h < fr.y+fr.h-fitEps {
				nextFree = append(nextFree, mlmpRect{
					x: fr.x, y: placed.y + placed.h, w: fr.w, h: (fr.y + fr.h) - (placed.y + placed.h),
				})
			}
		}

		freeRects = mlmpPruneFreeRects(nextFree)
		if len(freeRects) > mlmpMaxFreeRects {
			sort.Slice(freeRects, func(i, j int) bool {
				ai := freeRects[i].w * freeRects[i].h
				aj := freeRects[j].w * freeRects[j].h
				if math.Abs(ai-aj) > fitEps {
					return ai > aj
				}
				if math.Abs(freeRects[i].y-freeRects[j].y) > fitEps {
					return freeRects[i].y < freeRects[j].y
				}
				return freeRects[i].x < freeRects[j].x
			})
			freeRects = freeRects[:mlmpMaxFreeRects]
		}
	}

	return placements, true
}

func mlmpBetterPlacement(s1, s2, y, x, bs1, bs2, by, bx float64, found bool) bool {
	if !found {
		return true
	}
	const eps = 1e-12
	if math.Abs(s1-bs1) > eps {
		return s1 < bs1
	}
	if math.Abs(s2-bs2) > eps {
		return s2 < bs2
	}
	if math.Abs(y-by) > eps {
		return y < by
	}
	return x < bx
}

func mlmpRectsOverlap(a, b mlmpRect) bool {
	const eps = 1e-12
	if a.x >= b.x+b.w-eps || a.x+a.w <= b.x+eps {
		return false
	}
	if a.y >= b.y+b.h-eps || a.y+a.h <= b.y+eps {
		return false
	}
	return true
}

func mlmpRectContains(outer, inner mlmpRect) bool {
	const eps = 1e-12
	return inner.x >= outer.x-eps &&
		inner.y >= outer.y-eps &&
		inner.x+inner.w <= outer.x+outer.w+eps &&
		inner.y+inner.h <= outer.y+outer.h+eps
}

func mlmpPruneFreeRects(rects []mlmpRect) []mlmpRect {
	n := len(rects)
	if n <= 1 {
		return rects
	}
	drop := make([]bool, n)
	for i := 0; i < n; i++ {
		if drop[i] {
			continue
		}
		for j := i + 1; j < n; j++ {
			if drop[j] {
				continue
			}
			if mlmpRectContains(rects[j], rects[i]) {
				drop[i] = true
				break
			}
			if mlmpRectContains(rects[i], rects[j]) {
				drop[j] = true
			}
		}
	}
	out := rects[:0]
	for i, r := range rects {
		if !drop[i] {
			out = append(out, r)
		}
	}
	return out
}

type mlmpSplitKey struct {
	orig    uint32
	chartID int
}

type mlmpSplitBuilder struct {
	src        *render3d.Mesh
	srcVCol    []math3d.Vec4
	srcSkin    *scenemodel.PartSkin
	sameVCol   bool
	uvChannel  int
	hasNorm    bool
	hasUV0     bool
	hasUV2     bool
	hasCol     bool
	hasLinCol  bool
	hasTan     bool
	hasVCol    bool
	hasJoints  bool
	hasWeights bool

	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	uv2s      []math3d.Vec2
	colors    []core.Color
	linColors []math3d.Vec4
	tangents  []math3d.Vec4
	vcols     []math3d.Vec4
	joints    [][4]uint16
	weights   []math3d.Vec4
	indices   []uint32
}

func mlmpNewSplitBuilder(p *scenemodel.Part, uvChannel, capVerts, capIdx int) *mlmpSplitBuilder {
	m := &p.Mesh
	n := len(m.Positions)
	vcol := p.VertexColors
	skin := p.Skin
	sameVC := len(vcol) > 0 && len(m.LinearColors) == len(vcol) && &vcol[0] == &m.LinearColors[0]

	b := &mlmpSplitBuilder{
		src:        m,
		srcVCol:    vcol,
		srcSkin:    skin,
		sameVCol:   sameVC,
		uvChannel:  uvChannel,
		hasNorm:    len(m.Normals) == n,
		hasUV0:     len(m.UVs) == n,
		hasUV2:     len(m.UV2s) == n,
		hasCol:     len(m.Colors) == n,
		hasLinCol:  len(m.LinearColors) == n,
		hasTan:     len(m.Tangents) == n,
		hasVCol:    len(vcol) == n,
		hasJoints:  skin != nil && len(skin.Joints) == n,
		hasWeights: skin != nil && len(skin.Weights) == n,
		positions:  make([]math3d.Vec3, 0, capVerts),
		// Always populate UVs so glTF 2.0 export has TEXCOORD_0 before TEXCOORD_1.
		uvs:     make([]math3d.Vec2, 0, capVerts),
		indices: make([]uint32, 0, capIdx),
	}
	if b.hasNorm {
		b.normals = make([]math3d.Vec3, 0, capVerts)
	}
	if uvChannel == 1 || b.hasUV2 {
		b.uv2s = make([]math3d.Vec2, 0, capVerts)
	}
	if b.hasCol {
		b.colors = make([]core.Color, 0, capVerts)
	}
	if b.hasLinCol {
		b.linColors = make([]math3d.Vec4, 0, capVerts)
	}
	if b.hasTan {
		b.tangents = make([]math3d.Vec4, 0, capVerts)
	}
	if b.hasVCol && !sameVC {
		b.vcols = make([]math3d.Vec4, 0, capVerts)
	}
	if b.hasJoints {
		b.joints = make([][4]uint16, 0, capVerts)
	}
	if b.hasWeights {
		b.weights = make([]math3d.Vec4, 0, capVerts)
	}
	return b
}

func (b *mlmpSplitBuilder) InternalAppendVertex(orig uint32, lmUV math3d.Vec2) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, b.src.Positions[orig])

	if b.uvChannel == 0 {
		b.uvs = append(b.uvs, lmUV)
		if b.hasUV2 {
			b.uv2s = append(b.uv2s, b.src.UV2s[orig])
		}
	} else {
		if b.hasUV0 {
			b.uvs = append(b.uvs, b.src.UVs[orig])
		} else {
			b.uvs = append(b.uvs, math3d.Vec2{})
		}
		b.uv2s = append(b.uv2s, lmUV)
	}

	if b.hasNorm {
		b.normals = append(b.normals, b.src.Normals[orig])
	}
	if b.hasCol {
		b.colors = append(b.colors, b.src.Colors[orig])
	}
	if b.hasLinCol {
		b.linColors = append(b.linColors, b.src.LinearColors[orig])
	}
	if b.hasTan {
		b.tangents = append(b.tangents, b.src.Tangents[orig])
	}
	if b.hasVCol && !b.sameVCol {
		b.vcols = append(b.vcols, b.srcVCol[orig])
	}
	if b.hasJoints {
		b.joints = append(b.joints, b.srcSkin.Joints[orig])
	}
	if b.hasWeights {
		b.weights = append(b.weights, b.srcSkin.Weights[orig])
	}
	return idx
}

func (b *mlmpSplitBuilder) Commit(p *scenemodel.Part) {
	b.src.Positions = b.positions
	b.src.UVs = b.uvs
	b.src.Indices = b.indices
	if b.hasNorm {
		b.src.Normals = b.normals
	}
	if b.uvChannel == 1 || b.hasUV2 {
		b.src.UV2s = b.uv2s
	}
	if b.hasCol {
		b.src.Colors = b.colors
	}
	if b.hasLinCol {
		b.src.LinearColors = b.linColors
	}
	if b.hasTan {
		b.src.Tangents = b.tangents
	}
	if b.srcSkin != nil {
		if b.hasJoints {
			b.srcSkin.Joints = b.joints
		}
		if b.hasWeights {
			b.srcSkin.Weights = b.weights
		}
	}
	if b.sameVCol {
		p.VertexColors = b.linColors
	} else if b.hasVCol {
		p.VertexColors = b.vcols
	}
}

func mlmpApplyPart(
	pd *mlmpPartData,
	charts []mlmpChart,
	placements []mlmpPlacement,
	scale, halfPad float64,
	uvChannel int,
) (int, int, float64, [2]float64, [2]float64, bool) {
	nTris := len(pd.tris)
	if nTris == 0 {
		return 0, 0, 0, [2]float64{}, [2]float64{}, false
	}

	sb := mlmpNewSplitBuilder(pd.part, uvChannel, len(pd.worldPos), nTris*3)
	vertMap := make(map[mlmpSplitKey]uint32, len(pd.worldPos))
	uvBoundsInit := false
	var uvMin, uvMax [2]float64
	uvArea := 0.0

	projectPacked := func(orig uint32, chartID int) math3d.Vec2 {
		ch := &charts[chartID]
		pl := &placements[chartID]
		wp := pd.worldPos[orig]
		lu := wp.Dot(ch.uAxis) - ch.minU
		lv := wp.Dot(ch.vAxis) - ch.minV

		var u, v float64
		if !pl.rotated {
			u = pl.x + halfPad + lu*scale
			v = pl.y + halfPad + lv*scale
		} else {
			u = pl.x + halfPad + lv*scale
			v = pl.y + halfPad + (ch.width-lu)*scale
		}
		if u < 0 {
			u = 0
		} else if u > 1 {
			u = 1
		}
		if v < 0 {
			v = 0
		} else if v > 1 {
			v = 1
		}
		return math3d.Vec2{X: float32(u), Y: float32(v)}
	}

	getOrAdd := func(orig uint32, chartID int) (uint32, math3d.Vec2) {
		k := mlmpSplitKey{orig: orig, chartID: chartID}
		if idx, ok := vertMap[k]; ok {
			if uvChannel == 0 {
				return idx, sb.uvs[idx]
			}
			return idx, sb.uv2s[idx]
		}
		uv := projectPacked(orig, chartID)
		idx := sb.InternalAppendVertex(orig, uv)
		vertMap[k] = idx

		uf, vf := float64(uv.X), float64(uv.Y)
		if !uvBoundsInit {
			uvMin = [2]float64{uf, vf}
			uvMax = [2]float64{uf, vf}
			uvBoundsInit = true
		} else {
			if uf < uvMin[0] {
				uvMin[0] = uf
			}
			if vf < uvMin[1] {
				uvMin[1] = vf
			}
			if uf > uvMax[0] {
				uvMax[0] = uf
			}
			if vf > uvMax[1] {
				uvMax[1] = vf
			}
		}
		return idx, uv
	}

	for ti, tri := range pd.tris {
		cid := pd.chartOf[ti]
		n0, uv0 := getOrAdd(tri.i0, cid)
		n1, uv1 := getOrAdd(tri.i1, cid)
		n2, uv2 := getOrAdd(tri.i2, cid)
		sb.indices = append(sb.indices, n0, n1, n2)

		u0, v0 := float64(uv0.X), float64(uv0.Y)
		u1, v1 := float64(uv1.X), float64(uv1.Y)
		u2, v2 := float64(uv2.X), float64(uv2.Y)
		uvArea += 0.5 * math.Abs((u1-u0)*(v2-v0)-(u2-u0)*(v1-v0))
	}

	sb.Commit(pd.part)
	return len(sb.positions), nTris, uvArea, uvMin, uvMax, uvBoundsInit
}

func mlmpDedupeSortedInts(in []int) []int {
	if len(in) <= 1 {
		return in
	}
	out := in[:1]
	for _, v := range in[1:] {
		if v != out[len(out)-1] {
			out = append(out, v)
		}
	}
	return out
}

func mlmpIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mlmpCleanZero64(v float64) float64 {
	if math.Abs(v) < 1e-12 {
		return 0
	}
	return v
}

func mlmpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshlightmap-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	return nil
}
