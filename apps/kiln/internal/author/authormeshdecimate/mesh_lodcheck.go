package authormeshdecimate

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mlckDefaultSamples = 512
	mlckMinSamples     = 16
	mlckMaxSamples     = 8192
	mlckGLBMagic       = uint32(0x46546C67) // "glTF"
	mlckGLBVersion     = uint32(2)
	mlckChunkJSON      = uint32(0x4E4F534A) // "JSON"
)

// MeshLODCheckOptions configures CheckMeshLODs QA gates and surface sampling.
type MeshLODCheckOptions struct {
	// RequireMonotonic fails if tris[i] >= tris[i-1] for any i >= 1.
	RequireMonotonic bool
	// MaxErrorPct fails if any LOD's MaxErrorPct exceeds this threshold (0 disables).
	MaxErrorPct float64
	// MaxBoundsDrift fails if any LOD's BoundsDrift exceeds this threshold (0 disables).
	MaxBoundsDrift float64
	// RequireSameMaterials fails if any LOD's Materials differs from LOD0.
	RequireSameMaterials bool
	// Samples is the deterministic surface sample count per LOD in [16, 8192].
	Samples int
	// Look fails a LOD that does not look like LOD0 from the distance its triangles are for: small parts gone, folded faces, corners pulled out of the surface, holes, or an outline or shading too far off.
	Look bool
}

// DefaultMeshLODCheckOptions returns the default LOD chain validation options.
func DefaultMeshLODCheckOptions() MeshLODCheckOptions {
	return MeshLODCheckOptions{
		RequireMonotonic: true,
		Samples:          mlckDefaultSamples,
		Look:             true,
	}
}

// MeshLODCheckLevel holds per-level geometry, reduction, bounds drift, and surface error metrics.
type MeshLODCheckLevel struct {
	Level              int     `json:"level"`
	Path               string  `json:"path"`
	FileBytes          int64   `json:"fileBytes"`
	FileSizeSavingsPct float64 `json:"fileSizeSavingsPct"`
	Triangles          int     `json:"triangles"`
	Vertices           int     `json:"vertices"`
	Materials          int     `json:"materials"`
	TriangleRatio      float64 `json:"triangleRatio"`
	StepReductionPct   float64 `json:"stepReductionPct"`
	BoundsDrift        float64 `json:"boundsDrift"`
	MaxErrorPct        float64 `json:"maxErrorPct"`
	RMSErrorPct        float64 `json:"rmsErrorPct"`
	// Look is how the level differs from LOD0 to the eye, nil for LOD0, for a level of cards whose texture holds the picture, and where the look is not checked.
	Look *MeshLODLook `json:"look,omitempty"`
}

// MeshLODCheckReport summarizes the validation results across an ordered LOD chain.
type MeshLODCheckReport struct {
	LevelCount   int                 `json:"levelCount"`
	LOD0Diagonal float64             `json:"lod0Diagonal"`
	Levels       []MeshLODCheckLevel `json:"levels"`
	Violations   []string            `json:"violations,omitempty"`
	Pass         bool                `json:"pass"`
}

type mlckTri struct {
	v0, v1, v2 [3]float64
	bmin, bmax [3]float64
	area       float64
}

type mlckMeshData struct {
	path      string
	fileBytes int64
	vertices  int
	triangles int
	materials int
	hasBounds bool
	bmin      [3]float64
	bmax      [3]float64
	tris      []mlckTri
	built     *scenemodel.Built
}

type mlckGLTFDoc struct {
	Materials []json.RawMessage `json:"materials"`
}

func mlckValidateOptions(opts MeshLODCheckOptions) error {
	if opts.Samples < mlckMinSamples || opts.Samples > mlckMaxSamples {
		return fmt.Errorf("meshlodcheck: samples must be between %d and %d, got %d",
			mlckMinSamples, mlckMaxSamples, opts.Samples)
	}
	if !mlckIsFinite(opts.MaxErrorPct) || opts.MaxErrorPct < 0 {
		return fmt.Errorf("meshlodcheck: max-error-pct must be finite and >= 0, got %v", opts.MaxErrorPct)
	}
	if !mlckIsFinite(opts.MaxBoundsDrift) || opts.MaxBoundsDrift < 0 {
		return fmt.Errorf("meshlodcheck: max-bounds-drift must be finite and >= 0, got %v", opts.MaxBoundsDrift)
	}
	return nil
}

// CheckMeshLODs validates an ordered chain of LOD GLB files (LOD0, LOD1, ...)
// for monotonic triangle reduction, bounding-box drift, material parity,
// file-size savings, and symmetric surface-to-surface geometric error.
// Returns (report, nil) even when Pass is false so callers can emit the full
// report before exiting non-zero.
func CheckMeshLODs(lodPaths []string, opts MeshLODCheckOptions) (MeshLODCheckReport, error) {
	if len(lodPaths) < 2 {
		return MeshLODCheckReport{}, fmt.Errorf("meshlodcheck: at least 2 LOD files are required, got %d", len(lodPaths))
	}
	if err := mlckValidateOptions(opts); err != nil {
		return MeshLODCheckReport{}, err
	}

	meshes := make([]mlckMeshData, len(lodPaths))
	for i, p := range lodPaths {
		if strings.TrimSpace(p) == "" {
			return MeshLODCheckReport{}, fmt.Errorf("meshlodcheck: LOD%d path is empty", i)
		}
		md, err := mlckLoadGLB(p)
		if err != nil {
			return MeshLODCheckReport{}, fmt.Errorf("meshlodcheck: LOD%d: %w", i, err)
		}
		meshes[i] = md
	}

	lod0 := &meshes[0]
	var lod0Diag float64
	if lod0.hasBounds {
		lod0Diag = mlckLen(mlckSub(lod0.bmax, lod0.bmin))
	}

	lod0Grid := mlckNewTriGrid(lod0.tris, lod0.bmin, lod0.bmax)

	var look *lookReference
	if opts.Look && lod0Diag > 0 && len(lod0.tris) > 0 {
		look = newLookReference(newLookMesh(lod0.built))
		look.painted = lookPainted(lod0.built)
	}
	// What no picture shows, such as the washers under bolt heads, is no loss where a level leaves it out.
	seen := lod0.tris
	if look != nil {
		seen = look.shown()
	}
	lod0Samples := mlckSampleMesh(seen, opts.Samples)

	levels := make([]MeshLODCheckLevel, len(meshes))
	var violations []string

	for i := range meshes {
		m := &meshes[i]
		lv := MeshLODCheckLevel{
			Level:     i,
			Path:      m.path,
			FileBytes: m.fileBytes,
			Triangles: m.triangles,
			Vertices:  m.vertices,
			Materials: m.materials,
		}

		if i == 0 {
			if lod0.triangles > 0 {
				lv.TriangleRatio = 1.0
			}
			levels[i] = lv
			continue
		}

		prev := &meshes[i-1]
		if lod0.triangles > 0 {
			lv.TriangleRatio = float64(m.triangles) / float64(lod0.triangles)
		}
		if prev.triangles > 0 {
			lv.StepReductionPct = (1.0 - float64(m.triangles)/float64(prev.triangles)) * 100.0
		}
		if lod0.fileBytes > 0 {
			lv.FileSizeSavingsPct = (1.0 - float64(m.fileBytes)/float64(lod0.fileBytes)) * 100.0
		}

		if lod0Diag > 0 && lod0.hasBounds && m.hasBounds {
			lv.BoundsDrift = mlckBoundsDrift(lod0.bmin, lod0.bmax, m.bmin, m.bmax, lod0Diag)
		}

		if lod0Diag > 0 && len(lod0.tris) > 0 && len(m.tris) > 0 {
			lodSamples := mlckSampleMesh(m.tris, opts.Samples)
			lodGrid := mlckNewTriGrid(m.tris, m.bmin, m.bmax)

			maxA, sumSqA, countA := mlckDirectedError(lodSamples, lod0Grid)
			maxB, sumSqB, countB := mlckDirectedError(lod0Samples, lodGrid)

			maxDist := max(maxA, maxB)
			totalCount := countA + countB
			var rmsDist float64
			if totalCount > 0 {
				rmsDist = math.Sqrt((sumSqA + sumSqB) / float64(totalCount))
			}

			lv.MaxErrorPct = mlckCleanZero((maxDist / lod0Diag) * 100.0)
			lv.RMSErrorPct = mlckCleanZero((rmsDist / lod0Diag) * 100.0)
		}

		lv.TriangleRatio = mlckCleanZero(lv.TriangleRatio)
		lv.StepReductionPct = mlckCleanZero(lv.StepReductionPct)
		lv.FileSizeSavingsPct = mlckCleanZero(lv.FileSizeSavingsPct)
		lv.BoundsDrift = mlckCleanZero(lv.BoundsDrift)
		levels[i] = lv

		if opts.RequireMonotonic && lv.Triangles >= prev.triangles {
			violations = append(violations, fmt.Sprintf(
				"LOD%d (%s) is not monotonically reduced: %d triangles >= LOD%d %d triangles",
				i, lv.Path, lv.Triangles, i-1, prev.triangles,
			))
		}
		if opts.MaxErrorPct > 0 && lv.MaxErrorPct > opts.MaxErrorPct {
			violations = append(violations, fmt.Sprintf(
				"LOD%d (%s) max surface error %.4f%% exceeds max-error-pct %.4f%%",
				i, lv.Path, lv.MaxErrorPct, opts.MaxErrorPct,
			))
		}
		if opts.MaxBoundsDrift > 0 && lv.BoundsDrift > opts.MaxBoundsDrift {
			violations = append(violations, fmt.Sprintf(
				"LOD%d (%s) bounds drift %.4f exceeds max-bounds-drift %.4f",
				i, lv.Path, lv.BoundsDrift, opts.MaxBoundsDrift,
			))
		}
		if opts.RequireSameMaterials && lv.Materials != lod0.materials {
			violations = append(violations, fmt.Sprintf(
				"LOD%d (%s) material count %d differs from LOD0 material count %d",
				i, lv.Path, lv.Materials, lod0.materials,
			))
		}
		if look != nil && len(m.tris) > 0 && lv.Triangles <= lod0.triangles && (look.painted || !lookPainted(m.built)) {
			l := look.compare(newLookMesh(m.built), lv.TriangleRatio)
			levels[i].Look = &l
			for _, v := range l.violations(lv.TriangleRatio) {
				violations = append(violations, fmt.Sprintf("LOD%d (%s) %s", i, lv.Path, v))
			}
		}
	}

	return MeshLODCheckReport{
		LevelCount:   len(levels),
		LOD0Diagonal: mlckCleanZero(lod0Diag),
		Levels:       levels,
		Violations:   violations,
		Pass:         len(violations) == 0,
	}, nil
}

func mlckLoadGLB(inPath string) (mlckMeshData, error) {
	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return mlckMeshData{}, fmt.Errorf("resolve %s: %w", inPath, err)
	}
	raw, err := os.ReadFile(absIn)
	if err != nil {
		return mlckMeshData{}, err
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return mlckMeshData{}, fmt.Errorf("load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return mlckMeshData{}, fmt.Errorf("load %s: %s", inPath, d.Message)
			}
		}
		return mlckMeshData{}, fmt.Errorf("load %s: empty scene", inPath)
	}

	md := mlckExtractMeshData(inPath, int64(len(raw)), sc.Built)
	md.built = sc.Built
	if matCount, ok := mlckParseGLBMaterialCount(raw); ok {
		md.materials = matCount
	}
	return md, nil
}

func mlckExtractMeshData(path string, fileBytes int64, b *scenemodel.Built) mlckMeshData {
	md := mlckMeshData{
		path:      path,
		fileBytes: fileBytes,
		materials: b.Materials,
	}
	ident := math3d.Mat4Identity()
	matNames := make(map[string]struct{})

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var wm math3d.Mat4
		hasWM := false
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			if m != ident {
				wm = m
				hasWM = true
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if n == 0 {
				continue
			}
			md.vertices += n

			if name := strings.TrimSpace(p.Material.Name); name != "" {
				matNames[name] = struct{}{}
			}

			worldPos := make([][3]float64, n)
			validPos := make([]bool, n)
			for i, pos := range p.Mesh.Positions {
				wp := pos
				if hasWM {
					wp = wm.TransformPoint(pos)
				}
				if !mlckIsFiniteVec3(wp) {
					continue
				}
				v := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				worldPos[i] = v
				validPos[i] = true
				mlckIncludeBounds(v, &md.bmin, &md.bmax, &md.hasBounds)
			}

			addTri := func(i0, i1, i2 int) {
				if i0 < 0 || i1 < 0 || i2 < 0 || i0 >= n || i1 >= n || i2 >= n {
					return
				}
				md.triangles++
				if !validPos[i0] || !validPos[i1] || !validPos[i2] {
					return
				}
				v0, v1, v2 := worldPos[i0], worldPos[i1], worldPos[i2]
				area := 0.5 * mlckLen(mlckCross(mlckSub(v1, v0), mlckSub(v2, v0)))
				if !mlckIsFinite(area) {
					area = 0
				}
				tmin := [3]float64{
					min(v0[0], min(v1[0], v2[0])),
					min(v0[1], min(v1[1], v2[1])),
					min(v0[2], min(v1[2], v2[2])),
				}
				tmax := [3]float64{
					max(v0[0], max(v1[0], v2[0])),
					max(v0[1], max(v1[1], v2[1])),
					max(v0[2], max(v1[2], v2[2])),
				}
				md.tris = append(md.tris, mlckTri{
					v0: v0, v1: v1, v2: v2,
					bmin: tmin, bmax: tmax,
					area: area,
				})
			}

			if len(p.Mesh.Indices) > 0 {
				for i := 0; i+2 < len(p.Mesh.Indices); i += 3 {
					addTri(int(p.Mesh.Indices[i]), int(p.Mesh.Indices[i+1]), int(p.Mesh.Indices[i+2]))
				}
			} else {
				for i := 0; i+2 < n; i += 3 {
					addTri(i, i+1, i+2)
				}
			}
		}
	}

	if md.materials == 0 && len(matNames) > 0 {
		md.materials = len(matNames)
	}
	return md
}

func mlckParseGLBMaterialCount(glb []byte) (int, bool) {
	if len(glb) < 12 {
		return 0, false
	}
	magic := binary.LittleEndian.Uint32(glb[0:4])
	version := binary.LittleEndian.Uint32(glb[4:8])
	totalLen := binary.LittleEndian.Uint32(glb[8:12])
	if magic != mlckGLBMagic || version != mlckGLBVersion || int(totalLen) > len(glb) {
		return 0, false
	}
	offset := 12
	for offset+8 <= int(totalLen) {
		chunkLen := int(binary.LittleEndian.Uint32(glb[offset : offset+4]))
		chunkType := binary.LittleEndian.Uint32(glb[offset+4 : offset+8])
		offset += 8
		if chunkLen < 0 || offset+chunkLen > int(totalLen) {
			return 0, false
		}
		chunkData := glb[offset : offset+chunkLen]
		offset += chunkLen
		if chunkType == mlckChunkJSON {
			var doc mlckGLTFDoc
			if err := json.Unmarshal(chunkData, &doc); err != nil {
				return 0, false
			}
			return len(doc.Materials), true
		}
	}
	return 0, false
}

// mlckBoundsDrift computes the maximum L2 displacement across all 8 corresponding
// AABB corners between (aMin, aMax) and (bMin, bMax), normalized by diag.
func mlckBoundsDrift(aMin, aMax, bMin, bMax [3]float64, diag float64) float64 {
	if diag <= 0 {
		return 0
	}
	var maxDisp float64
	for mask := 0; mask < 8; mask++ {
		var ca, cb [3]float64
		for axis := 0; axis < 3; axis++ {
			if (mask & (1 << axis)) == 0 {
				ca[axis] = aMin[axis]
				cb[axis] = bMin[axis]
			} else {
				ca[axis] = aMax[axis]
				cb[axis] = bMax[axis]
			}
		}
		d := mlckLen(mlckSub(cb, ca))
		if d > maxDisp {
			maxDisp = d
		}
	}
	return maxDisp / diag
}

// mlckHalton returns the index-th element (1-based) of the van der Corput / Halton sequence in base b.
func mlckHalton(index, base int) float64 {
	f := 1.0
	r := 0.0
	i := index
	for i > 0 {
		f /= float64(base)
		r += f * float64(i%base)
		i /= base
	}
	return r
}

// mlckSampleMesh produces up to targetSamples deterministic area-weighted surface points.
func mlckSampleMesh(tris []mlckTri, targetSamples int) [][3]float64 {
	if len(tris) == 0 || targetSamples <= 0 {
		return nil
	}

	cumArea := make([]float64, len(tris))
	totalArea := 0.0
	for i, t := range tris {
		totalArea += t.area
		cumArea[i] = totalArea
	}

	samples := make([][3]float64, targetSamples)
	useArea := totalArea > 0
	for k := 0; k < targetSamples; k++ {
		var ti int
		if useArea {
			u := (float64(k) + 0.5) / float64(targetSamples) * totalArea
			ti = sort.SearchFloat64s(cumArea, u)
			if ti >= len(tris) {
				ti = len(tris) - 1
			}
		} else {
			ti = (k * len(tris)) / targetSamples
		}

		r1 := mlckHalton(k+1, 2)
		r2 := mlckHalton(k+1, 3)
		sr1 := math.Sqrt(r1)
		b0 := 1.0 - sr1
		b1 := sr1 * (1.0 - r2)
		b2 := sr1 * r2

		t := tris[ti]
		samples[k] = [3]float64{
			b0*t.v0[0] + b1*t.v1[0] + b2*t.v2[0],
			b0*t.v0[1] + b1*t.v1[1] + b2*t.v2[1],
			b0*t.v0[2] + b1*t.v1[2] + b2*t.v2[2],
		}
	}
	return samples
}

type mlckTriGrid struct {
	tris    []mlckTri
	bmin    [3]float64
	bmax    [3]float64
	dims    [3]int
	cellSz  [3]float64
	invCell [3]float64
	cells   [][]int
	visited []uint32
	queryID uint32
	useGrid bool
}

func mlckNewTriGrid(tris []mlckTri, bmin, bmax [3]float64) *mlckTriGrid {
	g := &mlckTriGrid{
		tris: tris,
		bmin: bmin,
		bmax: bmax,
	}
	if len(tris) <= 64 {
		return g
	}

	ext := mlckSub(bmax, bmin)
	maxExt := max(ext[0], max(ext[1], ext[2]))
	if maxExt <= 0 {
		return g
	}

	baseRes := int(math.Round(math.Cbrt(float64(len(tris)))))
	if baseRes < 4 {
		baseRes = 4
	}
	if baseRes > 24 {
		baseRes = 24
	}

	var dims [3]int
	var cellSz, invCell [3]float64
	for axis := 0; axis < 3; axis++ {
		if ext[axis] <= 1e-12*maxExt {
			dims[axis] = 1
			cellSz[axis] = max(ext[axis], 1.0)
			invCell[axis] = 0
		} else {
			d := int(math.Round(float64(baseRes) * (ext[axis] / maxExt)))
			if d < 1 {
				d = 1
			}
			if d > 24 {
				d = 24
			}
			dims[axis] = d
			cellSz[axis] = ext[axis] / float64(d)
			invCell[axis] = float64(d) / ext[axis]
		}
	}

	totalCells := dims[0] * dims[1] * dims[2]
	cells := make([][]int, totalCells)
	for ti, t := range tris {
		ix0, ix1 := mlckCellRange(t.bmin[0], t.bmax[0], bmin[0], invCell[0], dims[0])
		iy0, iy1 := mlckCellRange(t.bmin[1], t.bmax[1], bmin[1], invCell[1], dims[1])
		iz0, iz1 := mlckCellRange(t.bmin[2], t.bmax[2], bmin[2], invCell[2], dims[2])
		for iz := iz0; iz <= iz1; iz++ {
			zOff := iz * dims[1] * dims[0]
			for iy := iy0; iy <= iy1; iy++ {
				yOff := zOff + iy*dims[0]
				for ix := ix0; ix <= ix1; ix++ {
					cells[yOff+ix] = append(cells[yOff+ix], ti)
				}
			}
		}
	}

	g.dims = dims
	g.cellSz = cellSz
	g.invCell = invCell
	g.cells = cells
	g.visited = make([]uint32, len(tris))
	g.useGrid = true
	return g
}

func mlckCellRange(minV, maxV, origin, invCell float64, dim int) (int, int) {
	if dim <= 1 || invCell == 0 {
		return 0, 0
	}
	c0 := int(math.Floor((minV - origin) * invCell))
	c1 := int(math.Floor((maxV - origin) * invCell))
	if c0 < 0 {
		c0 = 0
	}
	if c0 >= dim {
		c0 = dim - 1
	}
	if c1 < 0 {
		c1 = 0
	}
	if c1 >= dim {
		c1 = dim - 1
	}
	return c0, c1
}

func (g *mlckTriGrid) cellIndex(ix, iy, iz int) int {
	return (iz*g.dims[1]+iy)*g.dims[0] + ix
}

func (g *mlckTriGrid) NearestDistSq(p [3]float64) float64 {
	if len(g.tris) == 0 {
		return 0
	}
	if !g.useGrid {
		bestSq := math.Inf(1)
		for i := range g.tris {
			t := &g.tris[i]
			if mlckPointAABBMinDistSq(p, t.bmin, t.bmax) >= bestSq {
				continue
			}
			dSq := mlckPointTriDistSq(p, t.v0, t.v1, t.v2)
			if dSq < bestSq {
				bestSq = dSq
			}
		}
		return bestSq
	}

	g.queryID++
	if g.queryID == 0 {
		for i := range g.visited {
			g.visited[i] = 0
		}
		g.queryID = 1
	}
	qid := g.queryID

	var cx, cy, cz int
	cx, _ = mlckCellRange(p[0], p[0], g.bmin[0], g.invCell[0], g.dims[0])
	cy, _ = mlckCellRange(p[1], p[1], g.bmin[1], g.invCell[1], g.dims[1])
	cz, _ = mlckCellRange(p[2], p[2], g.bmin[2], g.invCell[2], g.dims[2])

	maxR := max(
		max(cx, g.dims[0]-1-cx),
		max(max(cy, g.dims[1]-1-cy), max(cz, g.dims[2]-1-cz)),
	)

	bestSq := math.Inf(1)
	for r := 0; r <= maxR; r++ {
		if r > 0 && !math.IsInf(bestSq, 1) {
			if g.minDistSqOutsideShell(p, cx, cy, cz, r-1) >= bestSq {
				break
			}
		}

		ix0, ix1 := max(0, cx-r), min(g.dims[0]-1, cx+r)
		iy0, iy1 := max(0, cy-r), min(g.dims[1]-1, cy+r)
		iz0, iz1 := max(0, cz-r), min(g.dims[2]-1, cz+r)

		for iz := iz0; iz <= iz1; iz++ {
			zBound := iz == cz-r || iz == cz+r
			for iy := iy0; iy <= iy1; iy++ {
				yBound := iy == cy-r || iy == cy+r
				for ix := ix0; ix <= ix1; ix++ {
					if r > 0 && !zBound && !yBound && ix != cx-r && ix != cx+r {
						continue
					}
					trisInCell := g.cells[g.cellIndex(ix, iy, iz)]
					if len(trisInCell) == 0 {
						continue
					}
					if !math.IsInf(bestSq, 1) {
						cmin := [3]float64{
							g.bmin[0] + float64(ix)*g.cellSz[0],
							g.bmin[1] + float64(iy)*g.cellSz[1],
							g.bmin[2] + float64(iz)*g.cellSz[2],
						}
						cmax := [3]float64{
							cmin[0] + g.cellSz[0],
							cmin[1] + g.cellSz[1],
							cmin[2] + g.cellSz[2],
						}
						if mlckPointAABBMinDistSq(p, cmin, cmax) >= bestSq {
							continue
						}
					}
					for _, ti := range trisInCell {
						if g.visited[ti] == qid {
							continue
						}
						g.visited[ti] = qid
						t := &g.tris[ti]
						if mlckPointAABBMinDistSq(p, t.bmin, t.bmax) >= bestSq {
							continue
						}
						dSq := mlckPointTriDistSq(p, t.v0, t.v1, t.v2)
						if dSq < bestSq {
							bestSq = dSq
						}
					}
				}
			}
		}
	}

	return bestSq
}

// minDistSqOutsideShell returns a guaranteed lower bound on the squared distance
// from p to any grid cell outside Chebyshev radius prevR around (cx, cy, cz).
func (g *mlckTriGrid) minDistSqOutsideShell(p [3]float64, cx, cy, cz, prevR int) float64 {
	// Distance along each axis from p to the nearest unvisited slab (if one exists).
	minAxisDist := math.Inf(1)
	coords := [3]int{cx, cy, cz}
	for axis := 0; axis < 3; axis++ {
		c := coords[axis]
		if c-prevR > 0 {
			loBound := g.bmin[axis] + float64(c-prevR)*g.cellSz[axis]
			d := max(0.0, p[axis]-loBound)
			if d < minAxisDist {
				minAxisDist = d
			}
		}
		if c+prevR < g.dims[axis]-1 {
			hiBound := g.bmin[axis] + float64(c+prevR+1)*g.cellSz[axis]
			d := max(0.0, hiBound-p[axis])
			if d < minAxisDist {
				minAxisDist = d
			}
		}
	}
	if math.IsInf(minAxisDist, 1) {
		return math.Inf(1)
	}
	return minAxisDist * minAxisDist
}

func mlckDirectedError(samples [][3]float64, target *mlckTriGrid) (maxDist, sumSq float64, count int) {
	for _, p := range samples {
		dSq := target.NearestDistSq(p)
		if dSq < 0 {
			dSq = 0
		}
		d := math.Sqrt(dSq)
		if d > maxDist {
			maxDist = d
		}
		sumSq += dSq
		count++
	}
	return maxDist, sumSq, count
}

func mlckPointAABBMinDistSq(p, bmin, bmax [3]float64) float64 {
	var dSq float64
	for i := 0; i < 3; i++ {
		if p[i] < bmin[i] {
			d := bmin[i] - p[i]
			dSq += d * d
		} else if p[i] > bmax[i] {
			d := p[i] - bmax[i]
			dSq += d * d
		}
	}
	return dSq
}

// mlckPointTriDistSq computes the exact squared Euclidean distance from point p
// to triangle (a, b, c) using Ericson's Voronoi-region closest-point algorithm.
func mlckPointTriDistSq(p, a, b, c [3]float64) float64 {
	ab := mlckSub(b, a)
	ac := mlckSub(c, a)
	ap := mlckSub(p, a)

	d1 := mlckDot(ab, ap)
	d2 := mlckDot(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return mlckDistSq(p, a)
	}

	bp := mlckSub(p, b)
	d3 := mlckDot(ab, bp)
	d4 := mlckDot(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return mlckDistSq(p, b)
	}

	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		denom := d1 - d3
		var v float64
		if denom != 0 {
			v = d1 / denom
		}
		q := [3]float64{a[0] + v*ab[0], a[1] + v*ab[1], a[2] + v*ab[2]}
		return mlckDistSq(p, q)
	}

	cp := mlckSub(p, c)
	d5 := mlckDot(ab, cp)
	d6 := mlckDot(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return mlckDistSq(p, c)
	}

	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		denom := d2 - d6
		var w float64
		if denom != 0 {
			w = d2 / denom
		}
		q := [3]float64{a[0] + w*ac[0], a[1] + w*ac[1], a[2] + w*ac[2]}
		return mlckDistSq(p, q)
	}

	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		denom := (d4 - d3) + (d5 - d6)
		var w float64
		if denom != 0 {
			w = (d4 - d3) / denom
		}
		q := [3]float64{b[0] + w*(c[0]-b[0]), b[1] + w*(c[1]-b[1]), b[2] + w*(c[2]-b[2])}
		return mlckDistSq(p, q)
	}

	denom := va + vb + vc
	if denom == 0 {
		return min(mlckDistSq(p, a), min(mlckDistSq(p, b), mlckDistSq(p, c)))
	}
	inv := 1.0 / denom
	v := vb * inv
	w := vc * inv
	q := [3]float64{
		a[0] + ab[0]*v + ac[0]*w,
		a[1] + ab[1]*v + ac[1]*w,
		a[2] + ab[2]*v + ac[2]*w,
	}
	return mlckDistSq(p, q)
}

func mlckSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mlckDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mlckCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mlckLen(v [3]float64) float64 {
	return math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
}

func mlckDistSq(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

func mlckIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mlckIsFiniteVec3(v math3d.Vec3) bool {
	return mlckIsFinite(float64(v.X)) &&
		mlckIsFinite(float64(v.Y)) &&
		mlckIsFinite(float64(v.Z))
}

func mlckCleanZero(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mlckIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
	if !*hasBounds {
		*bMin = p
		*bMax = p
		*hasBounds = true
		return
	}
	bMin[0] = min(bMin[0], p[0])
	bMin[1] = min(bMin[1], p[1])
	bMin[2] = min(bMin[2], p[2])
	bMax[0] = max(bMax[0], p[0])
	bMax[1] = max(bMax[1], p[1])
	bMax[2] = max(bMax[2], p[2])
}
