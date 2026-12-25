package authorsolidify

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// FoliagePivotMode selects how each connected leaf island's pivot is encoded into TEXCOORD_1.
type FoliagePivotMode string

const (
	// FoliagePivotXZ encodes normalized local XZ pivot coordinates into TEXCOORD_1.
	FoliagePivotXZ FoliagePivotMode = "xz"
	// FoliagePivotHeightRadius encodes normalized pivot height (U) and trunk radial distance (V) into TEXCOORD_1.
	FoliagePivotHeightRadius FoliagePivotMode = "height-radius"

	// DefaultFoliageSwayPower is the default vertical root-to-canopy sway exponent (quadratic cantilever bend).
	DefaultFoliageSwayPower = 2.0
	// DefaultFoliageBendPower is the default radial trunk-to-tip branch bend exponent.
	DefaultFoliageBendPower = 1.0
	// DefaultFoliageNormalBlend is the default spherical canopy normal transfer blend factor.
	DefaultFoliageNormalBlend = 0.75
)

// FoliageWindOptions configures BakeFoliageWind.
type FoliageWindOptions struct {
	// SwayPower controls the vertical root-to-canopy sway curve (R = h^SwayPower).
	// Defaults to DefaultFoliageSwayPower (2.0) when 0.
	SwayPower float64
	// BendPower controls the radial trunk-to-tip branch bend curve (G = r^BendPower).
	// Defaults to DefaultFoliageBendPower (1.0) when 0.
	BendPower float64
	// Seed offsets the deterministic per-island phase hash written to the B channel.
	Seed int64
	// BakePivot encodes each connected leaf-card/clump pivot position into TEXCOORD_1 (Mesh.UV2s).
	BakePivot bool
	// PivotMode selects the TEXCOORD_1 encoding: "xz" (default) or "height-radius".
	PivotMode FoliagePivotMode
	// SphericalNormals blends vertex normals toward outward radial normals from the canopy center.
	SphericalNormals bool
	// NormalBlend is the blend factor between original normals (0) and spherical canopy normals (1).
	// Used when SphericalNormals is true; defaults to DefaultFoliageNormalBlend (0.75) when HasNormalBlend is false.
	NormalBlend    float64
	HasNormalBlend bool
	// PivotPainter builds a Pivot Painter 2 hierarchy of the connected elements, stores each vertex's element texel in TEXCOORD_1 and returns the pivot and X-vector textures in FoliageWindReport.PivotPainter. It cannot be combined with BakePivot.
	PivotPainter bool
}

// FoliageChannelStats summarizes min, mean and max values of one COLOR_0 channel.
type FoliageChannelStats struct {
	Min  float64 `json:"min"`
	Mean float64 `json:"mean"`
	Max  float64 `json:"max"`
}

// FoliageWindReport summarizes what BakeFoliageWind computed and wrote.
type FoliageWindReport struct {
	PartsProcessed   int                    `json:"partsProcessed"`
	TotalVertices    int                    `json:"totalVertices"`
	IslandCount      int                    `json:"islandCount"`
	RootY            float64                `json:"rootY"`
	CanopyTopY       float64                `json:"canopyTopY"`
	BoundsMin        [3]float64             `json:"boundsMin"`
	BoundsMax        [3]float64             `json:"boundsMax"`
	TrunkAxisXZ      [2]float64             `json:"trunkAxisXZ"`
	CanopyCenter     [3]float64             `json:"canopyCenter"`
	MaxRadius        float64                `json:"maxRadius"`
	BakedPivot       bool                   `json:"bakedPivot"`
	PivotMode        string                 `json:"pivotMode,omitempty"`
	SphericalNormals bool                   `json:"sphericalNormals"`
	NormalBlend      float64                `json:"normalBlend,omitempty"`
	Channels         [4]FoliageChannelStats `json:"channels"`
	PivotPainter     *PivotPainterReport    `json:"pivotPainter,omitempty"`
}

// ParseFoliagePivotMode validates and normalizes a pivot encoding mode string.
func ParseFoliagePivotMode(raw string) (FoliagePivotMode, error) {
	switch FoliagePivotMode(strings.ToLower(strings.TrimSpace(raw))) {
	case "", FoliagePivotXZ:
		return FoliagePivotXZ, nil
	case FoliagePivotHeightRadius:
		return FoliagePivotHeightRadius, nil
	default:
		return "", fmt.Errorf("unknown pivot mode %q (want xz or height-radius)", raw)
	}
}

type foliagePartData struct {
	part           *scenemodel.Part
	wPos           [][3]float64
	normalMat      math3d.Mat3
	localNormalMat math3d.Mat3
	flip           bool
}

type foliageIsland struct {
	verts         []int
	pivot         [3]float64
	anchor        [3]float64
	maxAnchorDist float64
	minV          float64
	maxV          float64
	hasVaryingUVY bool
	phase         float64
}

// BakeFoliageWind bakes GPU-ready foliage wind vertex colors (COLOR_0), optional per-island
// PivotPainter-style pivots (TEXCOORD_1), and optional spherical canopy normal transfer directly
// onto the visible mesh parts of built while preserving geometry, UV0, materials and textures.
func BakeFoliageWind(built *scenemodel.Built, opts FoliageWindOptions) (FoliageWindReport, error) {
	if built == nil {
		return FoliageWindReport{}, errors.New("foliage: nil built scene")
	}

	swayPower := opts.SwayPower
	if math.IsNaN(swayPower) || math.IsInf(swayPower, 0) || swayPower < 0 {
		return FoliageWindReport{}, fmt.Errorf("foliage: sway-power must be positive, got %v", swayPower)
	}
	if swayPower == 0 {
		swayPower = DefaultFoliageSwayPower
	}

	bendPower := opts.BendPower
	if math.IsNaN(bendPower) || math.IsInf(bendPower, 0) || bendPower < 0 {
		return FoliageWindReport{}, fmt.Errorf("foliage: bend-power must be positive, got %v", bendPower)
	}
	if bendPower == 0 {
		bendPower = DefaultFoliageBendPower
	}

	pivotMode, err := ParseFoliagePivotMode(string(opts.PivotMode))
	if err != nil {
		return FoliageWindReport{}, fmt.Errorf("foliage: %w", err)
	}

	if opts.BakePivot && opts.PivotPainter {
		return FoliageWindReport{}, errors.New("foliage: bake-pivot and pivot-painter both write TEXCOORD_1")
	}
	if opts.BakePivot || opts.PivotPainter {
		if err := sceneuvsets.FreeSecond(built, func(d *scenemodel.Drawable, _ *scenemodel.Part) bool {
			return d.Node != nil && foliageNodeVisible(d.Node)
		}); err != nil {
			return FoliageWindReport{}, fmt.Errorf("foliage: %w", err)
		}
	}

	normalBlend := DefaultFoliageNormalBlend
	if opts.HasNormalBlend {
		if math.IsNaN(opts.NormalBlend) || math.IsInf(opts.NormalBlend, 0) || opts.NormalBlend < 0 || opts.NormalBlend > 1 {
			return FoliageWindReport{}, fmt.Errorf("foliage: normal-blend must be between 0 and 1, got %v", opts.NormalBlend)
		}
		normalBlend = opts.NormalBlend
	}

	var parts []foliagePartData
	boundsMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	boundsMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	totalVerts := 0

	for _, d := range built.Drawables {
		if d == nil || d.Node == nil || !foliageNodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		m3 := wm.Mat3()
		normalMat := m3
		if inv, ok := m3.Inverse(); ok {
			normalMat = inv.Transpose()
		}
		localNormalMat := m3.Transpose()
		flip := foliageMat3Det(wm) < 0

		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			wPos := make([][3]float64, n)
			for i, pos := range p.Mesh.Positions {
				w := wm.TransformPoint(pos)
				wp := [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
				wPos[i] = wp
				for a := range 3 {
					boundsMin[a] = min(boundsMin[a], wp[a])
					boundsMax[a] = max(boundsMax[a], wp[a])
				}
			}
			totalVerts += n
			parts = append(parts, foliagePartData{
				part:           p,
				wPos:           wPos,
				normalMat:      normalMat,
				localNormalMat: localNormalMat,
				flip:           flip,
			})
		}
	}

	if totalVerts == 0 {
		return FoliageWindReport{}, errors.New("foliage: no visible mesh geometry to bake")
	}

	rootY := boundsMin[1]
	canopyTopY := boundsMax[1]
	spanX := boundsMax[0] - boundsMin[0]
	spanY := canopyTopY - rootY
	spanZ := boundsMax[2] - boundsMin[2]

	// Determine central trunk axis (X, Z) from the root region (bottom 15% of height).
	rootBandMaxY := rootY + 0.15*spanY
	var sumRootX, sumRootZ float64
	var rootCount int
	for _, pd := range parts {
		for _, wp := range pd.wPos {
			if spanY <= 1e-9 || wp[1] <= rootBandMaxY+1e-9 {
				sumRootX += wp[0]
				sumRootZ += wp[2]
				rootCount++
			}
		}
	}
	var axisX, axisZ float64
	if rootCount > 0 {
		axisX = sumRootX / float64(rootCount)
		axisZ = sumRootZ / float64(rootCount)
	} else {
		axisX = 0.5 * (boundsMin[0] + boundsMax[0])
		axisZ = 0.5 * (boundsMin[2] + boundsMax[2])
	}

	// Compute maximum horizontal radial distance from trunk axis.
	maxRadius := 0.0
	for _, pd := range parts {
		for _, wp := range pd.wPos {
			r := math.Hypot(wp[0]-axisX, wp[2]-axisZ)
			if r > maxRadius {
				maxRadius = r
			}
		}
	}

	canopyCenter := [3]float64{
		0.5 * (boundsMin[0] + boundsMax[0]),
		0.5 * (boundsMin[1] + boundsMax[1]),
		0.5 * (boundsMin[2] + boundsMax[2]),
	}

	// Track spatial hash buckets so coincident crossed leaf cards still get distinct phases.
	centroidBuckets := make(map[[3]int64]int)
	totalIslands := 0

	chMin := [4]float64{math.Inf(1), math.Inf(1), math.Inf(1), math.Inf(1)}
	chMax := [4]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	var chSum [4]float64
	var vertIslands [][]int
	var islandBase []int

	for pi := range parts {
		pd := &parts[pi]
		p := pd.part
		m := &p.Mesh
		n := len(m.Positions)

		islands := extractFoliageIslands(m, pd.wPos, axisX, axisZ, rootY, opts.Seed, centroidBuckets)
		islandBase = append(islandBase, totalIslands)
		totalIslands += len(islands)

		vertIsland := make([]int, n)
		for ii, isl := range islands {
			for _, vi := range isl.verts {
				vertIsland[vi] = ii
			}
		}
		vertIslands = append(vertIslands, vertIsland)

		dstColors := make([]math3d.Vec4, n)
		var uv2s []math3d.Vec2
		if opts.BakePivot {
			uv2s = make([]math3d.Vec2, n)
		}

		for vi := range n {
			wp := pd.wPos[vi]
			isl := &islands[vertIsland[vi]]

			// R: Trunk/Main Sway (0 pinned at ground root, smooth power ramp to 1 at canopy top).
			var rVal float64
			if spanY > 1e-12 {
				h := foliageClamp01((wp[1] - rootY) / spanY)
				rVal = math.Pow(h, swayPower)
			}

			// G: Branch Bend / Radial Distance (0 on trunk axis, ramping to 1 at outer branch tips).
			var gVal float64
			if maxRadius > 1e-12 {
				rn := foliageClamp01(math.Hypot(wp[0]-axisX, wp[2]-axisZ) / maxRadius)
				gVal = math.Pow(rn, bendPower)
			}

			// B: Per-Island / Per-Leaf Phase Offset.
			bVal := isl.phase

			// A: Edge Flutter / Detail Weight (higher at leaf card tips / outer edges).
			var edgeDist float64
			if isl.maxAnchorDist > 1e-9 {
				dx := wp[0] - isl.anchor[0]
				dy := wp[1] - isl.anchor[1]
				dz := wp[2] - isl.anchor[2]
				edgeDist = foliageClamp01(math.Sqrt(dx*dx+dy*dy+dz*dz) / isl.maxAnchorDist)
			}
			var aVal float64
			if isl.hasVaryingUVY {
				uvTip := foliageClamp01((float64(m.UVs[vi].Y) - isl.minV) / (isl.maxV - isl.minV))
				aVal = foliageClamp01(0.7*uvTip + 0.3*edgeDist)
			} else {
				aVal = edgeDist
			}

			c := math3d.Vec4{
				X: float32(rVal),
				Y: float32(gVal),
				Z: float32(bVal),
				W: float32(aVal),
			}
			dstColors[vi] = c

			vals := [4]float64{float64(c.X), float64(c.Y), float64(c.Z), float64(c.W)}
			for k := range 4 {
				chMin[k] = min(chMin[k], vals[k])
				chMax[k] = max(chMax[k], vals[k])
				chSum[k] += vals[k]
			}

			if opts.BakePivot {
				var u2, v2 float64
				switch pivotMode {
				case FoliagePivotHeightRadius:
					if spanY > 1e-12 {
						u2 = foliageClamp01((isl.pivot[1] - rootY) / spanY)
					}
					if maxRadius > 1e-12 {
						v2 = foliageClamp01(math.Hypot(isl.pivot[0]-axisX, isl.pivot[2]-axisZ) / maxRadius)
					}
				default: // FoliagePivotXZ
					if spanX > 1e-12 {
						u2 = foliageClamp01((isl.pivot[0] - boundsMin[0]) / spanX)
					} else {
						u2 = 0.5
					}
					if spanZ > 1e-12 {
						v2 = foliageClamp01((isl.pivot[2] - boundsMin[2]) / spanZ)
					} else {
						v2 = 0.5
					}
				}
				uv2s[vi] = math3d.Vec2{X: float32(u2), Y: float32(v2)}
			}
		}

		// Write COLOR_0 onto the part (and keep optional mesh color buffers in sync).
		hadLinear := len(m.LinearColors) == n
		hadPacked := len(m.Colors) == n
		p.VertexColors = dstColors
		if hadLinear || hadPacked {
			m.LinearColors = append(m.LinearColors[:0], dstColors...)
		}
		if hadPacked {
			m.Colors = nil
		}

		// Write TEXCOORD_1 if requested; ensure TEXCOORD_0 exists so glTF 2.0 emits TEXCOORD_1.
		if opts.BakePivot {
			m.UV2s = uv2s
			if len(m.UVs) != n {
				m.UVs = make([]math3d.Vec2, n)
			}
		}

		// Apply spherical / canopy normal transfer if requested.
		if opts.SphericalNormals {
			applySphericalNormals(m, pd.wPos, pd.normalMat, pd.localNormalMat, pd.flip, canopyCenter, normalBlend)
		}
	}

	var pp *PivotPainterReport
	if opts.PivotPainter {
		if pp, err = buildPivotPainter(parts, vertIslands, islandBase, totalIslands); err != nil {
			return FoliageWindReport{}, err
		}
	}

	var chStats [4]FoliageChannelStats
	for k := range 4 {
		chStats[k] = FoliageChannelStats{
			Min:  chMin[k],
			Mean: chSum[k] / float64(totalVerts),
			Max:  chMax[k],
		}
	}

	rep := FoliageWindReport{
		PartsProcessed:   len(parts),
		TotalVertices:    totalVerts,
		IslandCount:      totalIslands,
		RootY:            rootY,
		CanopyTopY:       canopyTopY,
		BoundsMin:        boundsMin,
		BoundsMax:        boundsMax,
		TrunkAxisXZ:      [2]float64{axisX, axisZ},
		CanopyCenter:     canopyCenter,
		MaxRadius:        maxRadius,
		BakedPivot:       opts.BakePivot,
		SphericalNormals: opts.SphericalNormals,
		Channels:         chStats,
		PivotPainter:     pp,
	}
	if opts.BakePivot {
		rep.PivotMode = string(pivotMode)
	}
	if opts.SphericalNormals {
		rep.NormalBlend = normalBlend
	}
	return rep, nil
}

// extractFoliageIslands groups connected mesh triangles (and position-welded duplicates) into
// deterministic islands, computing each island's world centroid pivot, attachment anchor, UV.y
// span and deterministic phase hash in [0, 1].
func extractFoliageIslands(
	m *render3d.Mesh,
	wPos [][3]float64,
	axisX, axisZ, rootY float64,
	seed int64,
	centroidBuckets map[[3]int64]int,
) []foliageIsland {
	n := len(wPos)
	parent := make([]int, n)
	for i := range n {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra == rb {
			return
		}
		if ra < rb {
			parent[rb] = ra
		} else {
			parent[ra] = rb
		}
	}

	// Weld vertices at identical quantized world positions so split hard-normal/UV seams stay one island.
	posMap := make(map[[3]int64]int, n)
	for i, wp := range wPos {
		key := [3]int64{
			int64(math.Round(wp[0] * 1e5)),
			int64(math.Round(wp[1] * 1e5)),
			int64(math.Round(wp[2] * 1e5)),
		}
		if prev, ok := posMap[key]; ok {
			union(prev, i)
		} else {
			posMap[key] = i
		}
	}

	// Union triangle vertices.
	foliageForEachTri(m, func(i0, i1, i2 int) {
		union(i0, i1)
		union(i1, i2)
	})

	// Collect islands in deterministic order of their lowest vertex index.
	groups := make(map[int][]int)
	var roots []int
	for i := range n {
		r := find(i)
		if _, ok := groups[r]; !ok {
			roots = append(roots, r)
		}
		groups[r] = append(groups[r], i)
	}
	slices.Sort(roots)

	hasUV0 := len(m.UVs) == n
	islands := make([]foliageIsland, len(roots))
	for idx, r := range roots {
		verts := groups[r]
		var sum [3]float64
		for _, vi := range verts {
			sum[0] += wPos[vi][0]
			sum[1] += wPos[vi][1]
			sum[2] += wPos[vi][2]
		}
		invN := 1.0 / float64(len(verts))
		pivot := [3]float64{sum[0] * invN, sum[1] * invN, sum[2] * invN}

		// Anchor point: vertex on the island closest to the trunk axis (with lowest Y tiebreaker).
		anchor := wPos[verts[0]]
		bestScore := math.Inf(1)
		minV, maxV := math.Inf(1), math.Inf(-1)
		for _, vi := range verts {
			wp := wPos[vi]
			rad := math.Hypot(wp[0]-axisX, wp[2]-axisZ)
			// Score prioritizes proximity to trunk axis, with a small Y component so ground-base
			// vertices win on vertical grass blades and trunks.
			score := rad + 0.25*(wp[1]-rootY)
			if score < bestScore {
				bestScore = score
				anchor = wp
			}
			if hasUV0 {
				v := float64(m.UVs[vi].Y)
				minV = min(minV, v)
				maxV = max(maxV, v)
			}
		}

		maxAnchorDist := 0.0
		for _, vi := range verts {
			wp := wPos[vi]
			dx := wp[0] - anchor[0]
			dy := wp[1] - anchor[1]
			dz := wp[2] - anchor[2]
			d := math.Sqrt(dx*dx + dy*dy + dz*dz)
			if d > maxAnchorDist {
				maxAnchorDist = d
			}
		}

		ckey := [3]int64{
			int64(math.Round(pivot[0] * 1e4)),
			int64(math.Round(pivot[1] * 1e4)),
			int64(math.Round(pivot[2] * 1e4)),
		}
		occ := centroidBuckets[ckey]
		centroidBuckets[ckey] = occ + 1

		islands[idx] = foliageIsland{
			verts:         verts,
			pivot:         pivot,
			anchor:        anchor,
			maxAnchorDist: maxAnchorDist,
			minV:          minV,
			maxV:          maxV,
			hasVaryingUVY: hasUV0 && (maxV-minV) > 1e-4,
			phase:         hashFoliageIslandPhase(seed, ckey, occ),
		}
	}
	return islands
}

// hashFoliageIslandPhase returns a deterministic phase offset in [0, 1] from the island's
// quantized world centroid, seed and occurrence counter.
func hashFoliageIslandPhase(seed int64, ckey [3]int64, occ int) float64 {
	h := uint64(seed) ^ 0x9e3779b97f4a7c15
	h = foliageMix64(h ^ uint64(ckey[0]))
	h = foliageMix64(h ^ uint64(ckey[1]))
	h = foliageMix64(h ^ uint64(ckey[2]))
	h = foliageMix64(h ^ uint64(occ))
	return float64(h&0xFFFFFF) / float64(0xFFFFFF)
}

func foliageMix64(z uint64) uint64 {
	z += 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

// applySphericalNormals blends each vertex's world normal toward the outward radial direction
// from canopyCenter and transforms the result back into local mesh space.
func applySphericalNormals(
	m *render3d.Mesh,
	wPos [][3]float64,
	normalMat, localNormalMat math3d.Mat3,
	flip bool,
	canopyCenter [3]float64,
	blend float64,
) {
	n := len(m.Positions)
	origWorld := computeFoliageWorldNormals(m, wPos, normalMat, flip)
	newNormals := make([]math3d.Vec3, n)

	for i := range n {
		dx := wPos[i][0] - canopyCenter[0]
		dy := wPos[i][1] - canopyCenter[1]
		dz := wPos[i][2] - canopyCenter[2]
		sphereN := foliageNorm3([3]float64{dx, dy, dz}, [3]float64{0, 1, 0})

		origN := origWorld[i]
		bx := (1.0-blend)*origN[0] + blend*sphereN[0]
		by := (1.0-blend)*origN[1] + blend*sphereN[1]
		bz := (1.0-blend)*origN[2] + blend*sphereN[2]
		worldN := foliageNorm3([3]float64{bx, by, bz}, sphereN)

		ln := localNormalMat.MulVec3(math3d.Vec3{
			X: float32(worldN[0]),
			Y: float32(worldN[1]),
			Z: float32(worldN[2]),
		})
		lArr := foliageNorm3([3]float64{float64(ln.X), float64(ln.Y), float64(ln.Z)}, [3]float64{0, 1, 0})
		newNormals[i] = math3d.Vec3{X: float32(lArr[0]), Y: float32(lArr[1]), Z: float32(lArr[2])}
	}
	m.Normals = newNormals

	// Re-orthogonalize existing tangents against the new normals when present.
	if len(m.Tangents) == n {
		for i := range n {
			nn := newNormals[i]
			t := m.Tangents[i]
			dot := t.X*nn.X + t.Y*nn.Y + t.Z*nn.Z
			tx := float64(t.X - nn.X*dot)
			ty := float64(t.Y - nn.Y*dot)
			tz := float64(t.Z - nn.Z*dot)
			lenSq := tx*tx + ty*ty + tz*tz
			if lenSq > 1e-12 {
				invL := 1.0 / math.Sqrt(lenSq)
				m.Tangents[i] = math3d.Vec4{
					X: float32(tx * invL),
					Y: float32(ty * invL),
					Z: float32(tz * invL),
					W: t.W,
				}
			}
		}
	}
}

func computeFoliageWorldNormals(m *render3d.Mesh, wPos [][3]float64, normalMat math3d.Mat3, flip bool) [][3]float64 {
	n := len(wPos)
	out := make([][3]float64, n)
	if len(m.Normals) == n {
		for i, nm := range m.Normals {
			wn := normalMat.MulVec3(nm)
			out[i] = foliageNorm3([3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)}, [3]float64{0, 1, 0})
		}
		return out
	}

	// Accumulate area-weighted face normals when the input mesh has no normals.
	foliageForEachTri(m, func(i0, i1, i2 int) {
		if flip {
			i1, i2 = i2, i1
		}
		p0, p1, p2 := wPos[i0], wPos[i1], wPos[i2]
		e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
		e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
		fn := [3]float64{
			e1[1]*e2[2] - e1[2]*e2[1],
			e1[2]*e2[0] - e1[0]*e2[2],
			e1[0]*e2[1] - e1[1]*e2[0],
		}
		for _, vi := range [3]int{i0, i1, i2} {
			out[vi][0] += fn[0]
			out[vi][1] += fn[1]
			out[vi][2] += fn[2]
		}
	})
	for i := range n {
		out[i] = foliageNorm3(out[i], [3]float64{0, 1, 0})
	}
	return out
}

func foliageForEachTri(m *render3d.Mesh, fn func(i0, i1, i2 int)) {
	n := len(m.Positions)
	if len(m.Indices) >= 3 {
		for i := 0; i+2 < len(m.Indices); i += 3 {
			i0, i1, i2 := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
			if i0 >= 0 && i0 < n && i1 >= 0 && i1 < n && i2 >= 0 && i2 < n {
				fn(i0, i1, i2)
			}
		}
		return
	}
	for i := 0; i+2 < n; i += 3 {
		fn(i, i+1, i+2)
	}
}

func foliageNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func foliageMat3Det(m math3d.Mat4) float64 {
	return float64(m[0])*(float64(m[5])*float64(m[10])-float64(m[9])*float64(m[6])) -
		float64(m[4])*(float64(m[1])*float64(m[10])-float64(m[9])*float64(m[2])) +
		float64(m[8])*(float64(m[1])*float64(m[6])-float64(m[5])*float64(m[2]))
}

func foliageNorm3(v, fallback [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 || math.IsNaN(l) || math.IsInf(l, 0) {
		return fallback
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}
}

func foliageClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
