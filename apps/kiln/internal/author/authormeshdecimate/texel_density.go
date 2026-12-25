package authormeshdecimate

import (
	"cmp"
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

const (
	// DefaultTexelTexSize is the default reference texture resolution (pixels per side) for texel density calculations.
	DefaultTexelTexSize = 1024
	// DefaultTexelTolerance is the default relative tolerance around a target texel density (±20%).
	DefaultTexelTolerance = 0.2

	tdAreaEps      = 1e-12
	tdCompareEps   = 1e-6
	tdRepackGutter = 2.0
)

// TexelMode selects the operation performed by ProcessBuiltTexelDensity.
type TexelMode string

const (
	TexelModeCheck    TexelMode = "check"
	TexelModeEqualize TexelMode = "equalize"
	TexelModeSet      TexelMode = "set"
)

// ParseTexelMode parses a -mode flag value for texel density operations.
func ParseTexelMode(s string) (TexelMode, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "check":
		return TexelModeCheck, nil
	case "equalize":
		return TexelModeEqualize, nil
	case "set":
		return TexelModeSet, nil
	default:
		return "", fmt.Errorf("unknown texel mode %q (want check, equalize or set)", s)
	}
}

// TexelDensityOptions configures ProcessBuiltTexelDensity.
type TexelDensityOptions struct {
	// Mode selects check (default), equalize, or set.
	Mode TexelMode
	// TexSize is the reference texture size in pixels per side (defaults to DefaultTexelTexSize when <= 0).
	TexSize int
	// Target is the desired texel density in px/m (required for set mode; optional QA target for check mode).
	Target float64
	// Tolerance is the relative tolerance around Target in [0, 1) (defaults to DefaultTexelTolerance when == 0).
	Tolerance float64
	// Repack translates scaled UV islands into a non-overlapping shelf layout without changing their texel density (equalize/set modes only).
	Repack bool
}

// TexelIslandStats records texel density metrics for a single connected UV island.
type TexelIslandStats struct {
	Island       int     `json:"island"`
	Object       string  `json:"object,omitempty"`
	Part         int     `json:"part"`
	Triangles    int     `json:"triangles"`
	WorldArea    float64 `json:"worldArea"`
	UVArea       float64 `json:"uvArea"`
	TexelDensity float64 `json:"texelDensity"`
	ScaleApplied float64 `json:"scaleApplied,omitempty"`
	Status       string  `json:"status,omitempty"`
}

// TexelDensityStats summarizes texel density across all triangles and UV islands of a scene.
type TexelDensityStats struct {
	TriangleCount       int                `json:"triangleCount"`
	ValidTriangles      int                `json:"validTriangles"`
	DegenerateTriangles int                `json:"degenerateTriangles"`
	ZeroUVTriangles     int                `json:"zeroUVTriangles"`
	IslandCount         int                `json:"islandCount"`
	ValidIslands        int                `json:"validIslands"`
	TotalWorldArea      float64            `json:"totalWorldArea"`
	TotalUVArea         float64            `json:"totalUVArea"`
	MeanTD              float64            `json:"meanTD"`
	MinTD               float64            `json:"minTD"`
	MaxTD               float64            `json:"maxTD"`
	MedianTD            float64            `json:"medianTD"`
	VarianceRatio       float64            `json:"varianceRatio"`
	UnderSampledIslands int                `json:"underSampledIslands,omitempty"`
	OnTargetIslands     int                `json:"onTargetIslands,omitempty"`
	OverSampledIslands  int                `json:"overSampledIslands,omitempty"`
	Islands             []TexelIslandStats `json:"islands,omitempty"`
}

// TexelDensityReport summarizes a texel density check, equalize, or set operation.
type TexelDensityReport struct {
	Mode      TexelMode          `json:"mode"`
	TexSize   int                `json:"texSize"`
	TargetTD  float64            `json:"targetTD,omitempty"`
	Tolerance float64            `json:"tolerance,omitempty"`
	Repacked  bool               `json:"repacked,omitempty"`
	Passed    bool               `json:"passed"`
	Before    *TexelDensityStats `json:"before,omitempty"`
	// Left is the maps the mesh could not keep; see sceneuvsets.ToFirst.
	Left []sceneuvsets.Left `json:"-"`
	TexelDensityStats
}

type tdIsland struct {
	id           int
	object       string
	partIdx      int
	mesh         *render3d.Mesh
	verts        []int
	tris         [][3]int
	worldPos     [][3]float64
	worldArea    float64
	uvArea       float64
	td           float64
	scaleApplied float64
}

type tdQuantKey struct {
	px, py, pz int64
	u, v       int64
}

type tdEdgeKey struct {
	a, b tdQuantKey
}

type tdExtraction struct {
	islands        []tdIsland
	totalTriangles int
	validTriangles int
	degenTriangles int
	zeroUVTris     int
}

// ProcessBuiltTexelDensity audits, equalizes, or sets TEXCOORD_0 UV texel density (in px/m)
// across all visible mesh UV islands in b while preserving all non-UV mesh attributes.
func ProcessBuiltTexelDensity(b *scenemodel.Built, opts TexelDensityOptions) (TexelDensityReport, error) {
	if b == nil {
		return TexelDensityReport{}, errors.New("texel: nil built scene")
	}
	mode := opts.Mode
	if mode == "" {
		mode = TexelModeCheck
	}
	if _, err := ParseTexelMode(string(mode)); err != nil {
		return TexelDensityReport{}, fmt.Errorf("texel: %w", err)
	}
	texSize := opts.TexSize
	if texSize <= 0 {
		texSize = DefaultTexelTexSize
	}
	if math.IsNaN(opts.Target) || math.IsInf(opts.Target, 0) || opts.Target < 0 {
		return TexelDensityReport{}, fmt.Errorf("texel: target must be >= 0, got %v", opts.Target)
	}
	if mode == TexelModeSet && opts.Target <= 0 {
		return TexelDensityReport{}, errors.New("texel: set mode requires target > 0")
	}
	tol := opts.Tolerance
	if math.IsNaN(tol) || math.IsInf(tol, 0) || tol < 0 || tol >= 1 {
		return TexelDensityReport{}, fmt.Errorf("texel: tolerance must be in [0, 1), got %v", tol)
	}
	if tol == 0 {
		tol = DefaultTexelTolerance
	}

	// The density is that of the coordinates the base colour is read at, which are the ones to scale and pack.
	left := sceneuvsets.ToFirst(b, nil)
	ext := tdExtractIslands(b, texSize)
	if ext.totalTriangles == 0 {
		return TexelDensityReport{}, errors.New("texel: no visible mesh triangles found")
	}

	beforeStats := tdComputeStats(&ext, texSize, opts.Target, tol)

	rep := TexelDensityReport{
		Mode:    mode,
		TexSize: texSize,
		Left:    left,
	}
	if opts.Target > 0 {
		rep.TargetTD = tdRound4(opts.Target)
		rep.Tolerance = tdRound4(tol)
	}

	if mode == TexelModeCheck {
		rep.TexelDensityStats = beforeStats
		rep.Passed = tdStatsPassed(beforeStats, opts.Target)
		return rep, nil
	}

	if beforeStats.ValidIslands == 0 {
		return TexelDensityReport{}, errors.New("texel: no valid UV islands with non-zero 3D and UV area found")
	}

	var goalTD float64
	switch mode {
	case TexelModeEqualize:
		goalTD = beforeStats.MeanTD
	case TexelModeSet:
		goalTD = opts.Target
	}
	if !(goalTD > 0) {
		return TexelDensityReport{}, errors.New("texel: computed target texel density must be positive")
	}

	for i := range ext.islands {
		isl := &ext.islands[i]
		if isl.worldArea <= tdAreaEps || isl.uvArea <= tdAreaEps || isl.td <= 0 {
			continue
		}
		scale := goalTD / isl.td
		tdScaleIsland(isl, scale)
		isl.scaleApplied = scale
	}

	if opts.Repack {
		tdRepackIslands(ext.islands, texSize)
		rep.Repacked = true
	}

	tdRefreshAfterEdit(&ext, texSize)
	afterStats := tdComputeStats(&ext, texSize, opts.Target, tol)
	rep.Before = &beforeStats
	rep.TexelDensityStats = afterStats
	rep.Passed = tdStatsPassed(afterStats, opts.Target)
	return rep, nil
}

func tdStatsPassed(st TexelDensityStats, target float64) bool {
	if target <= 0 {
		return true
	}
	if st.ValidIslands == 0 {
		return false
	}
	return st.UnderSampledIslands == 0 && st.OverSampledIslands == 0
}

func tdNodeChainVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func tdSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func tdCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func tdNorm3(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func tdTriArea3D(p0, p1, p2 [3]float64) float64 {
	return 0.5 * tdNorm3(tdCross3(tdSub3(p1, p0), tdSub3(p2, p0)))
}

func tdTriAreaUV(u0, u1, u2 math3d.Vec2) float64 {
	dx1 := float64(u1.X) - float64(u0.X)
	dy1 := float64(u1.Y) - float64(u0.Y)
	dx2 := float64(u2.X) - float64(u0.X)
	dy2 := float64(u2.Y) - float64(u0.Y)
	return 0.5 * math.Abs(dx1*dy2-dy1*dx2)
}

func tdMakeQuantKey(p [3]float64, uv math3d.Vec2) tdQuantKey {
	return tdQuantKey{
		px: int64(math.Round(p[0] * 1e5)),
		py: int64(math.Round(p[1] * 1e5)),
		pz: int64(math.Round(p[2] * 1e5)),
		u:  int64(math.Round(float64(uv.X) * 1e5)),
		v:  int64(math.Round(float64(uv.Y) * 1e5)),
	}
}

func tdLessQuantKey(a, b tdQuantKey) bool {
	if a.px != b.px {
		return a.px < b.px
	}
	if a.py != b.py {
		return a.py < b.py
	}
	if a.pz != b.pz {
		return a.pz < b.pz
	}
	if a.u != b.u {
		return a.u < b.u
	}
	return a.v < b.v
}

func tdExtractIslands(b *scenemodel.Built, texSize int) tdExtraction {
	var ext tdExtraction
	texF := float64(texSize)

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !tdNodeChainVisible(d.Node) {
			continue
		}
		objName := d.Object
		if objName == "" {
			objName = d.Node.Name
		}
		wm := d.Node.WorldMatrix()

		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			n := len(m.Positions)
			if n < 3 {
				continue
			}
			indexed := len(m.Indices) >= 3
			nt := n / 3
			if indexed {
				nt = len(m.Indices) / 3
			}
			if nt == 0 {
				continue
			}

			worldPos := make([][3]float64, n)
			for i, v := range m.Positions {
				w := wm.TransformPoint(v)
				worldPos[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
			}

			hasUVs := len(m.UVs) == n
			if !hasUVs {
				for t := range nt {
					i0, i1, i2 := tdTriIndices(m, indexed, t)
					if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= n || i1 >= n || i2 >= n {
						continue
					}
					ext.totalTriangles++
					a3d := tdTriArea3D(worldPos[i0], worldPos[i1], worldPos[i2])
					if a3d <= tdAreaEps {
						ext.degenTriangles++
					} else {
						ext.zeroUVTris++
					}
				}
				continue
			}

			parent := make([]int32, n)
			for i := range parent {
				parent[i] = int32(i)
			}
			find := func(x int32) int32 {
				for parent[x] != x {
					parent[x] = parent[parent[x]]
					x = parent[x]
				}
				return x
			}
			union := func(a, b int32) {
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

			used := make([]bool, n)
			tris := make([][3]int, 0, nt)
			edgeOwners := make(map[tdEdgeKey]int32, nt*3)

			for t := range nt {
				i0, i1, i2 := tdTriIndices(m, indexed, t)
				if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= n || i1 >= n || i2 >= n {
					continue
				}
				used[i0], used[i1], used[i2] = true, true, true
				union(int32(i0), int32(i1))
				union(int32(i0), int32(i2))
				tris = append(tris, [3]int{i0, i1, i2})

				ks := [3]tdQuantKey{
					tdMakeQuantKey(worldPos[i0], m.UVs[i0]),
					tdMakeQuantKey(worldPos[i1], m.UVs[i1]),
					tdMakeQuantKey(worldPos[i2], m.UVs[i2]),
				}
				vs := [3]int32{int32(i0), int32(i1), int32(i2)}
				for e := range 3 {
					ka, kb := ks[e], ks[(e+1)%3]
					if tdLessQuantKey(kb, ka) {
						ka, kb = kb, ka
					}
					ek := tdEdgeKey{a: ka, b: kb}
					if prev, ok := edgeOwners[ek]; ok {
						union(prev, vs[e])
					} else {
						edgeOwners[ek] = vs[e]
					}
				}
			}

			compIdx := make(map[int32]int)
			base := len(ext.islands)
			for v := range n {
				if !used[v] {
					continue
				}
				r := find(int32(v))
				idx, ok := compIdx[r]
				if !ok {
					idx = len(ext.islands)
					compIdx[r] = idx
					ext.islands = append(ext.islands, tdIsland{
						id:       idx,
						object:   objName,
						partIdx:  pi,
						mesh:     m,
						worldPos: worldPos,
					})
				}
				ext.islands[idx].verts = append(ext.islands[idx].verts, v)
			}

			for _, tr := range tris {
				idx := compIdx[find(int32(tr[0]))]
				isl := &ext.islands[idx]
				isl.tris = append(isl.tris, tr)

				a3d := tdTriArea3D(worldPos[tr[0]], worldPos[tr[1]], worldPos[tr[2]])
				aUV := tdTriAreaUV(m.UVs[tr[0]], m.UVs[tr[1]], m.UVs[tr[2]])
				ext.totalTriangles++
				if a3d <= tdAreaEps {
					ext.degenTriangles++
					continue
				}
				isl.worldArea += a3d
				if aUV <= tdAreaEps {
					ext.zeroUVTris++
					continue
				}
				isl.uvArea += aUV
				ext.validTriangles++
			}

			for idx := base; idx < len(ext.islands); idx++ {
				isl := &ext.islands[idx]
				if isl.worldArea > tdAreaEps && isl.uvArea > tdAreaEps {
					isl.td = texF * math.Sqrt(isl.uvArea/isl.worldArea)
				}
			}
		}
	}

	return ext
}

func tdTriIndices(m *render3d.Mesh, indexed bool, t int) (int, int, int) {
	if indexed {
		return int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])
	}
	return 3 * t, 3*t + 1, 3*t + 2
}

func tdRefreshAfterEdit(ext *tdExtraction, texSize int) {
	texF := float64(texSize)
	ext.validTriangles = 0
	ext.degenTriangles = 0
	ext.zeroUVTris = 0

	for i := range ext.islands {
		isl := &ext.islands[i]
		isl.worldArea = 0
		isl.uvArea = 0
		isl.td = 0
		uvs := isl.mesh.UVs
		for _, tr := range isl.tris {
			a3d := tdTriArea3D(isl.worldPos[tr[0]], isl.worldPos[tr[1]], isl.worldPos[tr[2]])
			aUV := tdTriAreaUV(uvs[tr[0]], uvs[tr[1]], uvs[tr[2]])
			if a3d <= tdAreaEps {
				ext.degenTriangles++
				continue
			}
			isl.worldArea += a3d
			if aUV <= tdAreaEps {
				ext.zeroUVTris++
				continue
			}
			isl.uvArea += aUV
			ext.validTriangles++
		}
		if isl.worldArea > tdAreaEps && isl.uvArea > tdAreaEps {
			isl.td = texF * math.Sqrt(isl.uvArea/isl.worldArea)
		}
	}
}

func tdComputeStats(ext *tdExtraction, texSize int, target, tol float64) TexelDensityStats {
	st := TexelDensityStats{
		TriangleCount:       ext.totalTriangles,
		ValidTriangles:      ext.validTriangles,
		DegenerateTriangles: ext.degenTriangles,
		ZeroUVTriangles:     ext.zeroUVTris,
		IslandCount:         len(ext.islands),
		Islands:             make([]TexelIslandStats, 0, len(ext.islands)),
	}

	var (
		validTDs       []float64
		weightedTDSum  float64
		validWorldArea float64
		minTD          = math.Inf(1)
		maxTD          = 0.0
		lo             = target * (1.0 - tol)
		hi             = target * (1.0 + tol)
	)

	for i := range ext.islands {
		isl := &ext.islands[i]
		st.TotalWorldArea += isl.worldArea
		st.TotalUVArea += isl.uvArea

		status := ""
		if isl.worldArea <= tdAreaEps {
			status = "degenerate"
		} else {
			if isl.uvArea > tdAreaEps && isl.td > 0 {
				st.ValidIslands++
				validTDs = append(validTDs, isl.td)
				weightedTDSum += isl.worldArea * isl.td
				validWorldArea += isl.worldArea
				if isl.td < minTD {
					minTD = isl.td
				}
				if isl.td > maxTD {
					maxTD = isl.td
				}
			}
			if target > 0 {
				switch {
				case isl.td < lo-tdCompareEps:
					status = "under-sampled"
					st.UnderSampledIslands++
				case isl.td > hi+tdCompareEps:
					status = "over-sampled"
					st.OverSampledIslands++
				default:
					status = "on-target"
					st.OnTargetIslands++
				}
			}
		}

		st.Islands = append(st.Islands, TexelIslandStats{
			Island:       isl.id,
			Object:       isl.object,
			Part:         isl.partIdx,
			Triangles:    len(isl.tris),
			WorldArea:    tdRound4(isl.worldArea),
			UVArea:       tdRound4(isl.uvArea),
			TexelDensity: tdRound4(isl.td),
			ScaleApplied: tdRound4(isl.scaleApplied),
			Status:       status,
		})
	}

	st.TotalWorldArea = tdRound4(st.TotalWorldArea)
	st.TotalUVArea = tdRound4(st.TotalUVArea)

	if len(validTDs) > 0 && validWorldArea > 0 {
		slices.Sort(validTDs)
		st.MeanTD = tdRound4(weightedTDSum / validWorldArea)
		st.MinTD = tdRound4(minTD)
		st.MaxTD = tdRound4(maxTD)
		mid := len(validTDs) / 2
		if len(validTDs)%2 == 1 {
			st.MedianTD = tdRound4(validTDs[mid])
		} else {
			st.MedianTD = tdRound4(0.5 * (validTDs[mid-1] + validTDs[mid]))
		}
		if minTD > 0 {
			st.VarianceRatio = tdRound4(maxTD / minTD)
		}
	}

	_ = texSize
	return st
}

func tdScaleIsland(isl *tdIsland, scale float64) {
	if len(isl.verts) == 0 || isl.mesh == nil || len(isl.mesh.UVs) == 0 {
		return
	}
	uvs := isl.mesh.UVs
	var cu, cv float64
	for _, vi := range isl.verts {
		cu += float64(uvs[vi].X)
		cv += float64(uvs[vi].Y)
	}
	invN := 1.0 / float64(len(isl.verts))
	cu *= invN
	cv *= invN

	for _, vi := range isl.verts {
		u := cu + (float64(uvs[vi].X)-cu)*scale
		v := cv + (float64(uvs[vi].Y)-cv)*scale
		uvs[vi] = math3d.Vec2{X: float32(u), Y: float32(v)}
	}
}

// tdRepackIslands translates islands into a deterministic non-overlapping shelf layout
// without altering their scale so their exact texel density is preserved.
func tdRepackIslands(islands []tdIsland, texSize int) {
	if len(islands) == 0 {
		return
	}
	type repackEntry struct {
		isl        *tdIsland
		minU, minV float64
		w, h       float64
	}
	entries := make([]repackEntry, 0, len(islands))
	maxWidth := 1.0
	gutter := tdRepackGutter / float64(texSize)

	for i := range islands {
		isl := &islands[i]
		if len(isl.verts) == 0 || isl.mesh == nil || len(isl.mesh.UVs) == 0 {
			continue
		}
		uvs := isl.mesh.UVs
		minU, maxU := math.Inf(1), math.Inf(-1)
		minV, maxV := math.Inf(1), math.Inf(-1)
		for _, vi := range isl.verts {
			u, v := float64(uvs[vi].X), float64(uvs[vi].Y)
			minU, maxU = min(minU, u), max(maxU, u)
			minV, maxV = min(minV, v), max(maxV, v)
		}
		w := max(0, maxU-minU)
		h := max(0, maxV-minV)
		if w+2*gutter > maxWidth {
			maxWidth = w + 2*gutter
		}
		entries = append(entries, repackEntry{
			isl:  isl,
			minU: minU,
			minV: minV,
			w:    w,
			h:    h,
		})
	}

	slices.SortFunc(entries, func(a, b repackEntry) int {
		if c := cmp.Compare(b.h, a.h); c != 0 {
			return c
		}
		if c := cmp.Compare(b.w, a.w); c != 0 {
			return c
		}
		return cmp.Compare(a.isl.id, b.isl.id)
	})

	cursorU := gutter
	cursorV := gutter
	rowH := 0.0

	for _, e := range entries {
		if cursorU > gutter && cursorU+e.w+gutter > maxWidth {
			cursorU = gutter
			cursorV += rowH + gutter
			rowH = 0
		}
		du := cursorU - e.minU
		dv := cursorV - e.minV
		uvs := e.isl.mesh.UVs
		for _, vi := range e.isl.verts {
			uvs[vi] = math3d.Vec2{
				X: float32(float64(uvs[vi].X) + du),
				Y: float32(float64(uvs[vi].Y) + dv),
			}
		}
		cursorU += e.w + gutter
		if e.h > rowH {
			rowH = e.h
		}
	}
}

func tdRound4(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return math.Round(v*1e4) / 1e4
}
