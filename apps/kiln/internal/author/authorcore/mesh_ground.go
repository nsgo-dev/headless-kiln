package authorcore

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mgndDefaultMode = "drop"
	mgndWeldScale   = 1e5
	mgndEps         = 1e-12
	mgndBaryEps     = 1e-9
	mgndMaxGridDim  = 64
)

// MeshGroundOptions configures GroundMeshBuilt and GroundMeshGLB.
type MeshGroundOptions struct {
	// TerrainPath is an optional target terrain GLB path. When empty, a flat
	// horizontal ground plane at Y = GroundY is used.
	TerrainPath string
	// GroundY is the target flat ground elevation in metres when TerrainPath is
	// empty, and also the fallback height for queries outside the terrain footprint.
	GroundY float64
	// Mode selects the grounding strategy: "drop" (default) or "conform".
	Mode string
	// Sink is a vertical offset in metres applied after grounding (negative sinks
	// the base slightly into the ground to avoid floating gaps on slopes).
	Sink float64
	// AlignSlope blends prop orientation toward the terrain surface normal in [0, 1]
	// when Mode is "drop" and a terrain is supplied.
	AlignSlope float64
	// PerComponent grounds each disconnected loose component independently.
	PerComponent bool
	// CenterXZ centers the mesh XZ bounding box to (0, 0) before grounding when no
	// terrain is supplied.
	CenterXZ bool
}

// DefaultMeshGroundOptions returns the default mesh grounding options.
func DefaultMeshGroundOptions() MeshGroundOptions {
	return MeshGroundOptions{
		GroundY:      0,
		Mode:         mgndDefaultMode,
		Sink:         0,
		AlignSlope:   0,
		PerComponent: false,
		CenterXZ:     false,
	}
}

// ParseMeshGroundMode validates and canonicalizes a meshground mode name.
func ParseMeshGroundMode(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "drop":
		return "drop", nil
	case "conform":
		return "conform", nil
	default:
		return "", fmt.Errorf("unknown mode %q (want drop or conform)", s)
	}
}

// MeshGroundReport summarizes a GroundMeshBuilt or GroundMeshGLB run.
type MeshGroundReport struct {
	Input              string     `json:"input,omitempty"`
	Output             string     `json:"output,omitempty"`
	TerrainPath        string     `json:"terrainPath,omitempty"`
	Mode               string     `json:"mode"`
	UsedTerrain        bool       `json:"usedTerrain"`
	ComponentsGrounded int        `json:"componentsGrounded"`
	Vertices           int        `json:"vertices"`
	Triangles          int        `json:"triangles"`
	MinDeltaY          float64    `json:"minDeltaY"`
	MaxDeltaY          float64    `json:"maxDeltaY"`
	AvgDeltaY          float64    `json:"avgDeltaY"`
	TerrainHits        int        `json:"terrainHits"`
	BoundsBeforeMin    [3]float64 `json:"boundsBeforeMin"`
	BoundsAfterMin     [3]float64 `json:"boundsAfterMin"`
}

func mgndNormalizeOptions(o *MeshGroundOptions) error {
	mode, err := ParseMeshGroundMode(o.Mode)
	if err != nil {
		return fmt.Errorf("meshground: %w", err)
	}
	o.Mode = mode

	if !mgndIsFiniteFloat(o.GroundY) {
		return fmt.Errorf("meshground: ground-y must be finite, got %v", o.GroundY)
	}
	if !mgndIsFiniteFloat(o.Sink) {
		return fmt.Errorf("meshground: sink must be finite, got %v", o.Sink)
	}
	if !mgndIsFiniteFloat(o.AlignSlope) || o.AlignSlope < 0 || o.AlignSlope > 1 {
		return fmt.Errorf("meshground: align-slope must be in [0, 1], got %v", o.AlignSlope)
	}
	return nil
}

type mgndPartRef struct {
	mesh        *render3d.Mesh
	wm          math3d.Mat4
	m3          math3d.Mat3
	invM3       math3d.Mat3
	isIdentity  bool
	isLOD       bool
	worldPos    [][3]float64
	tris        [][3]int
	needTangent bool
}

type mgndVertID struct {
	part int
	vert int
}

// GroundMeshBuilt grounds all visible drawable parts in source in place onto either
// a flat ground plane at opts.GroundY or the target terrain scene surface.
func GroundMeshBuilt(source *scenemodel.Built, terrain *scenemodel.Built, opts MeshGroundOptions) (MeshGroundReport, error) {
	if source == nil {
		return MeshGroundReport{}, errors.New("meshground: nil source scene")
	}
	if err := mgndNormalizeOptions(&opts); err != nil {
		return MeshGroundReport{}, err
	}

	var grid *mgndTerrainGrid
	usedTerrain := terrain != nil
	if usedTerrain {
		tris := mgndCollectTerrainTriangles(terrain)
		if len(tris) == 0 {
			return MeshGroundReport{}, errors.New("meshground: terrain scene has no triangles")
		}
		grid = mgndBuildTerrainGrid(tris)
	}

	rep := MeshGroundReport{
		Mode:        opts.Mode,
		UsedTerrain: usedTerrain,
	}

	refs := mgndCollectSourceParts(source)
	if len(refs) == 0 {
		return rep, nil
	}

	var beforeMin, beforeMax [3]float64
	hasBefore := false
	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		n := len(m.Positions)
		ref.worldPos = make([][3]float64, n)
		ref.tris = mgndExtractTriangles(m)
		for i, pos := range m.Positions {
			wp := pos
			if !ref.isIdentity {
				wp = ref.wm.TransformPoint(pos)
			}
			w := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			ref.worldPos[i] = w
			if !ref.isLOD && mgndIsFiniteVec3(wp) {
				mgndIncludeBounds(w, &beforeMin, &beforeMax, &hasBefore)
			}
		}
		if !ref.isLOD {
			rep.Vertices += n
			rep.Triangles += len(ref.tris)
		}
	}
	if hasBefore {
		rep.BoundsBeforeMin = mgndCleanVec3_64(beforeMin)
	}
	if rep.Vertices == 0 {
		return rep, nil
	}

	// Optional XZ centering before grounding (flat ground mode only).
	centerDX, centerDZ := 0.0, 0.0
	if opts.CenterXZ && !usedTerrain && hasBefore {
		centerDX = -0.5 * (beforeMin[0] + beforeMax[0])
		centerDZ = -0.5 * (beforeMin[2] + beforeMax[2])
	}

	primaryIdx := make([]int, 0, len(refs))
	lodIdx := make([]int, 0)
	for ri := range refs {
		if refs[ri].isLOD {
			lodIdx = append(lodIdx, ri)
		} else {
			primaryIdx = append(primaryIdx, ri)
		}
	}

	// Build components for primary parts (and separately for LODs if any).
	primaryComps := mgndBuildComponents(refs, primaryIdx, opts.PerComponent)
	rep.ComponentsGrounded = len(primaryComps)

	var (
		afterMin, afterMax [3]float64
		hasAfter           bool
		minDY, maxDY       float64
		sumDY              float64
		dyCount            int
		terrainHits        int
	)

	primaryStats := mgndGroundComponents(refs, primaryComps, grid, opts, centerDX, centerDZ, true)
	terrainHits = primaryStats.terrainHits
	for ri := range refs {
		ref := &refs[ri]
		if ref.isLOD {
			continue
		}
		for i := range ref.worldPos {
			origY := ref.worldPos[i][1]
			wp := ref.mesh.Positions[i]
			if !ref.isIdentity {
				wp = ref.wm.TransformPoint(wp)
			}
			newW := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
			if mgndIsFiniteVec3(wp) {
				mgndIncludeBounds(newW, &afterMin, &afterMax, &hasAfter)
			}
			dy := newW[1] - origY
			if dyCount == 0 {
				minDY = dy
				maxDY = dy
			} else {
				if dy < minDY {
					minDY = dy
				}
				if dy > maxDY {
					maxDY = dy
				}
			}
			sumDY += dy
			dyCount++
		}
	}

	// Ground LOD parts consistently without affecting primary report counts.
	if len(lodIdx) > 0 {
		lodComps := mgndBuildComponents(refs, lodIdx, opts.PerComponent)
		mgndGroundComponents(refs, lodComps, grid, opts, centerDX, centerDZ, false)
	}

	rep.TerrainHits = terrainHits
	if dyCount > 0 {
		rep.MinDeltaY = mgndCleanZero64(minDY)
		rep.MaxDeltaY = mgndCleanZero64(maxDY)
		rep.AvgDeltaY = mgndCleanZero64(sumDY / float64(dyCount))
	}
	if hasAfter {
		rep.BoundsAfterMin = mgndCleanVec3_64(afterMin)
	}
	return rep, nil
}

// GroundMeshGLB loads inPath, grounds its meshes onto either a flat ground plane
// or opts.TerrainPath, and writes the resulting GLB atomically to outPath.
func GroundMeshGLB(inPath, outPath string, opts MeshGroundOptions) (MeshGroundReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshGroundReport{}, errors.New("meshground: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshGroundReport{}, errors.New("meshground: output path is required")
	}
	if err := mgndNormalizeOptions(&opts); err != nil {
		return MeshGroundReport{}, err
	}

	srcSc, err := mgndLoadGLB(inPath)
	if err != nil {
		return MeshGroundReport{}, err
	}

	var terrainBuilt *scenemodel.Built
	terrainPath := strings.TrimSpace(opts.TerrainPath)
	if terrainPath != "" {
		tSc, err := mgndLoadGLB(terrainPath)
		if err != nil {
			return MeshGroundReport{}, err
		}
		terrainBuilt = tSc.Built
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(srcSc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := GroundMeshBuilt(srcSc.Built, terrainBuilt, opts)
	if err != nil {
		return MeshGroundReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(srcSc.Built, modelAnims)
	if err != nil {
		return MeshGroundReport{}, fmt.Errorf("meshground: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshGroundReport{}, fmt.Errorf("meshground: mkdir: %w", err)
	}
	if err := mgndWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshGroundReport{}, fmt.Errorf("meshground: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	rep.TerrainPath = terrainPath
	return rep, nil
}

// --- Component grounding ---

type mgndGroundStats struct {
	terrainHits int
}

func mgndGroundComponents(
	refs []mgndPartRef,
	comps [][]mgndVertID,
	grid *mgndTerrainGrid,
	opts MeshGroundOptions,
	centerDX, centerDZ float64,
	countHits bool,
) mgndGroundStats {
	var stats mgndGroundStats
	touchedParts := make(map[int]bool)
	recalcParts := make(map[int]bool)

	for _, comp := range comps {
		if len(comp) == 0 {
			continue
		}
		var cMin, cMax [3]float64
		hasB := false
		for _, vid := range comp {
			p := refs[vid.part].worldPos[vid.vert]
			shifted := [3]float64{p[0] + centerDX, p[1], p[2] + centerDZ}
			mgndIncludeBounds(shifted, &cMin, &cMax, &hasB)
		}
		if !hasB {
			continue
		}

		if opts.Mode == "conform" {
			baseMinY := cMin[1]
			for _, vid := range comp {
				ref := &refs[vid.part]
				orig := ref.worldPos[vid.vert]
				sx := orig[0] + centerDX
				sz := orig[2] + centerDZ

				groundH := opts.GroundY
				if grid != nil {
					if hitY, _, ok := grid.Raycast(sx, sz); ok {
						groundH = hitY
						if countHits {
							stats.terrainHits++
						}
					}
				}
				newY := groundH + (orig[1] - baseMinY) + opts.Sink
				dx := sx - orig[0]
				dy := newY - orig[1]
				dz := sz - orig[2]
				mgndApplyWorldDelta(ref, vid.vert, dx, dy, dz)
				touchedParts[vid.part] = true
				if grid != nil {
					recalcParts[vid.part] = true
				}
			}
			continue
		}

		// Mode == "drop"
		cx := 0.5 * (cMin[0] + cMax[0])
		cz := 0.5 * (cMin[2] + cMax[2])
		pivot := [3]float64{cx, cMin[1], cz}

		targetY := opts.GroundY
		surfNorm := [3]float64{0, 1, 0}
		if grid != nil {
			if hitY, hitNorm, ok := grid.Raycast(cx, cz); ok {
				targetY = hitY
				surfNorm = hitNorm
				if countHits {
					stats.terrainHits++
				}
			}
		}

		rotMat, hasRot := mgndSlopeRotationMatrix(surfNorm, opts.AlignSlope)
		if grid == nil {
			hasRot = false
		}

		for _, vid := range comp {
			ref := &refs[vid.part]
			orig := ref.worldPos[vid.vert]
			sx := orig[0] + centerDX
			sz := orig[2] + centerDZ

			var finalW [3]float64
			if hasRot {
				rel := [3]float64{sx - pivot[0], orig[1] - pivot[1], sz - pivot[2]}
				rot := mgndMulMat3Vec3(rotMat, rel)
				finalW = [3]float64{
					cx + rot[0],
					targetY + opts.Sink + rot[1],
					cz + rot[2],
				}
			} else {
				finalW = [3]float64{
					sx,
					orig[1] - cMin[1] + targetY + opts.Sink,
					sz,
				}
			}

			dx := finalW[0] - orig[0]
			dy := finalW[1] - orig[1]
			dz := finalW[2] - orig[2]
			mgndApplyWorldDelta(ref, vid.vert, dx, dy, dz)

			if hasRot && vid.vert < len(ref.mesh.Normals) {
				mgndRotateVertexNormal(ref, vid.vert, rotMat)
				touchedParts[vid.part] = true
			}
		}
	}

	for pi := range recalcParts {
		ref := &refs[pi]
		mgndRecalcSmoothNormals(ref.mesh)
		if ref.needTangent {
			mgndRefreshTangents(ref.mesh)
		}
	}
	for pi := range touchedParts {
		if recalcParts[pi] {
			continue
		}
		ref := &refs[pi]
		if ref.needTangent {
			mgndRefreshTangents(ref.mesh)
		}
	}

	return stats
}

func mgndApplyWorldDelta(ref *mgndPartRef, vert int, dx, dy, dz float64) {
	deltaLocal := math3d.Vec3{X: float32(dx), Y: float32(dy), Z: float32(dz)}
	if !ref.isIdentity {
		deltaLocal = ref.invM3.MulVec3(deltaLocal)
	}
	p := ref.mesh.Positions[vert]
	ref.mesh.Positions[vert] = math3d.Vec3{
		X: mgndCleanZero32(p.X + deltaLocal.X),
		Y: mgndCleanZero32(p.Y + deltaLocal.Y),
		Z: mgndCleanZero32(p.Z + deltaLocal.Z),
	}
}

func mgndRotateVertexNormal(ref *mgndPartRef, vert int, rotMat [9]float64) {
	n := ref.mesh.Normals[vert]
	wn := n
	if !ref.isIdentity {
		wn = ref.m3.MulVec3(n)
	}
	rn := mgndMulMat3Vec3(rotMat, [3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)})
	outN := math3d.Vec3{X: float32(rn[0]), Y: float32(rn[1]), Z: float32(rn[2])}
	if !ref.isIdentity {
		outN = ref.invM3.MulVec3(outN)
	}
	l := math.Sqrt(float64(outN.X)*float64(outN.X) + float64(outN.Y)*float64(outN.Y) + float64(outN.Z)*float64(outN.Z))
	if l > mgndEps {
		ref.mesh.Normals[vert] = math3d.Vec3{
			X: mgndCleanZero32(float32(float64(outN.X) / l)),
			Y: mgndCleanZero32(float32(float64(outN.Y) / l)),
			Z: mgndCleanZero32(float32(float64(outN.Z) / l)),
		}
	}
}

// mgndSlopeRotationMatrix returns a 3x3 row-major rotation matrix rotating +Y
// toward surfNorm by angle * alignSlope.
func mgndSlopeRotationMatrix(surfNorm [3]float64, alignSlope float64) ([9]float64, bool) {
	ident := [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}
	if alignSlope <= 0 {
		return ident, false
	}
	nl := math.Sqrt(surfNorm[0]*surfNorm[0] + surfNorm[1]*surfNorm[1] + surfNorm[2]*surfNorm[2])
	if nl <= mgndEps {
		return ident, false
	}
	nx, ny, nz := surfNorm[0]/nl, surfNorm[1]/nl, surfNorm[2]/nl
	if ny < 0 {
		nx, ny, nz = -nx, -ny, -nz
	}
	dot := mgndClamp(ny, -1, 1)
	fullAngle := math.Acos(dot)
	angle := fullAngle * alignSlope
	if angle <= mgndEps {
		return ident, false
	}

	// axis = cross((0, 1, 0), (nx, ny, nz)) = (nz, 0, -nx)
	ax, ay, az := nz, 0.0, -nx
	al := math.Sqrt(ax*ax + ay*ay + az*az)
	if al <= mgndEps {
		return ident, false
	}
	ax /= al
	ay /= al
	az /= al

	c := math.Cos(angle)
	s := math.Sin(angle)
	t := 1.0 - c

	return [9]float64{
		t*ax*ax + c, t*ax*ay - s*az, t*ax*az + s*ay,
		t*ax*ay + s*az, t*ay*ay + c, t*ay*az - s*ax,
		t*ax*az - s*ay, t*ay*az + s*ax, t*az*az + c,
	}, true
}

func mgndMulMat3Vec3(m [9]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0]*v[0] + m[1]*v[1] + m[2]*v[2],
		m[3]*v[0] + m[4]*v[1] + m[5]*v[2],
		m[6]*v[0] + m[7]*v[1] + m[8]*v[2],
	}
}

// --- Loose connected components (spatial weld + triangle adjacency) ---

func mgndBuildComponents(refs []mgndPartRef, partIndices []int, perComponent bool) [][]mgndVertID {
	total := 0
	offsets := make([]int, len(partIndices))
	for i, pi := range partIndices {
		offsets[i] = total
		total += len(refs[pi].worldPos)
	}
	if total == 0 {
		return nil
	}

	if !perComponent {
		all := make([]mgndVertID, 0, total)
		for _, pi := range partIndices {
			n := len(refs[pi].worldPos)
			for v := range n {
				all = append(all, mgndVertID{part: pi, vert: v})
			}
		}
		return [][]mgndVertID{all}
	}

	parent := make([]int, total)
	for i := range parent {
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
		if ra != rb {
			if ra < rb {
				parent[rb] = ra
			} else {
				parent[ra] = rb
			}
		}
	}

	type posKey struct {
		X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
	}
	weldMap := make(map[posKey]int, total)

	for i, pi := range partIndices {
		ref := &refs[pi]
		base := offsets[i]
		for v, wp := range ref.worldPos {
			gid := base + v
			k := posKey{
				X: int64(math.Round(wp[0] * mgndWeldScale)),
				Y: int64(math.Round(wp[1] * mgndWeldScale)),
				Z: int64(math.Round(wp[2] * mgndWeldScale)),
			}
			if prev, ok := weldMap[k]; ok {
				union(prev, gid)
			} else {
				weldMap[k] = gid
			}
		}
		for _, tri := range ref.tris {
			union(base+tri[0], base+tri[1])
			union(base+tri[1], base+tri[2])
		}
	}

	rootToComp := make(map[int]int)
	comps := make([][]mgndVertID, 0)
	for i, pi := range partIndices {
		n := len(refs[pi].worldPos)
		base := offsets[i]
		for v := range n {
			r := find(base + v)
			ci, ok := rootToComp[r]
			if !ok {
				ci = len(comps)
				rootToComp[r] = ci
				comps = append(comps, nil)
			}
			comps[ci] = append(comps[ci], mgndVertID{part: pi, vert: v})
		}
	}
	return comps
}

// --- Terrain 2D XZ spatial grid & exact vertical ray-triangle intersection ---

type mgndTerrainTri struct {
	v0, v1, v2 [3]float64
	normal     [3]float64
	minX, maxX float64
	minZ, maxZ float64
}

type mgndTerrainGrid struct {
	tris       []mgndTerrainTri
	minX, maxX float64
	minZ, maxZ float64
	nx, nz     int
	invDX      float64
	invDZ      float64
	cells      [][]int
}

func mgndCollectTerrainTriangles(terrain *scenemodel.Built) []mgndTerrainTri {
	ident := math3d.Mat4Identity()
	tris := make([]mgndTerrainTri, 0)
	for _, d := range terrain.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mgndNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Positions) < 3 {
				continue
			}
			idxTris := mgndExtractTriangles(m)
			for _, it := range idxTris {
				p0 := m.Positions[it[0]]
				p1 := m.Positions[it[1]]
				p2 := m.Positions[it[2]]
				if !isIdent {
					p0 = wm.TransformPoint(p0)
					p1 = wm.TransformPoint(p1)
					p2 = wm.TransformPoint(p2)
				}
				v0 := [3]float64{float64(p0.X), float64(p0.Y), float64(p0.Z)}
				v1 := [3]float64{float64(p1.X), float64(p1.Y), float64(p1.Z)}
				v2 := [3]float64{float64(p2.X), float64(p2.Y), float64(p2.Z)}
				nrm, area := mgndTriangleNormalArea(v0, v1, v2)
				if area <= 0 {
					continue
				}
				if nrm[1] < 0 {
					nrm = [3]float64{-nrm[0], -nrm[1], -nrm[2]}
				}
				tris = append(tris, mgndTerrainTri{
					v0:     v0,
					v1:     v1,
					v2:     v2,
					normal: nrm,
					minX:   min(v0[0], min(v1[0], v2[0])),
					maxX:   max(v0[0], max(v1[0], v2[0])),
					minZ:   min(v0[2], min(v1[2], v2[2])),
					maxZ:   max(v0[2], max(v1[2], v2[2])),
				})
			}
		}
	}
	return tris
}

func mgndBuildTerrainGrid(tris []mgndTerrainTri) *mgndTerrainGrid {
	g := &mgndTerrainGrid{
		tris: tris,
		minX: tris[0].minX,
		maxX: tris[0].maxX,
		minZ: tris[0].minZ,
		maxZ: tris[0].maxZ,
	}
	for i := 1; i < len(tris); i++ {
		t := &tris[i]
		if t.minX < g.minX {
			g.minX = t.minX
		}
		if t.maxX > g.maxX {
			g.maxX = t.maxX
		}
		if t.minZ < g.minZ {
			g.minZ = t.minZ
		}
		if t.maxZ > g.maxZ {
			g.maxZ = t.maxZ
		}
	}

	dim := int(math.Ceil(math.Sqrt(float64(len(tris)) / 2.0)))
	if dim < 1 {
		dim = 1
	}
	if dim > mgndMaxGridDim {
		dim = mgndMaxGridDim
	}

	spanX := g.maxX - g.minX
	spanZ := g.maxZ - g.minZ
	if spanX <= mgndEps {
		g.nx = 1
		g.invDX = 0
	} else {
		g.nx = dim
		g.invDX = float64(g.nx) / spanX
	}
	if spanZ <= mgndEps {
		g.nz = 1
		g.invDZ = 0
	} else {
		g.nz = dim
		g.invDZ = float64(g.nz) / spanZ
	}

	g.cells = make([][]int, g.nx*g.nz)
	for ti := range tris {
		t := &tris[ti]
		ix0 := g.cellX(t.minX - mgndBaryEps)
		ix1 := g.cellX(t.maxX + mgndBaryEps)
		iz0 := g.cellZ(t.minZ - mgndBaryEps)
		iz1 := g.cellZ(t.maxZ + mgndBaryEps)
		for iz := iz0; iz <= iz1; iz++ {
			row := iz * g.nx
			for ix := ix0; ix <= ix1; ix++ {
				g.cells[row+ix] = append(g.cells[row+ix], ti)
			}
		}
	}
	return g
}

func (g *mgndTerrainGrid) cellX(x float64) int {
	if g.nx <= 1 || g.invDX == 0 {
		return 0
	}
	ix := int(math.Floor((x - g.minX) * g.invDX))
	if ix < 0 {
		return 0
	}
	if ix >= g.nx {
		return g.nx - 1
	}
	return ix
}

func (g *mgndTerrainGrid) cellZ(z float64) int {
	if g.nz <= 1 || g.invDZ == 0 {
		return 0
	}
	iz := int(math.Floor((z - g.minZ) * g.invDZ))
	if iz < 0 {
		return 0
	}
	if iz >= g.nz {
		return g.nz - 1
	}
	return iz
}

// raycast casts a vertical line at (x, z) against the terrain triangles and returns
// the highest hit Y elevation and its upward-oriented surface normal.
func (g *mgndTerrainGrid) Raycast(x, z float64) (float64, [3]float64, bool) {
	if x < g.minX-mgndBaryEps || x > g.maxX+mgndBaryEps || z < g.minZ-mgndBaryEps || z > g.maxZ+mgndBaryEps {
		return 0, [3]float64{0, 1, 0}, false
	}
	ix := g.cellX(x)
	iz := g.cellZ(z)
	bucket := g.cells[iz*g.nx+ix]

	found := false
	bestY := -math.MaxFloat64
	bestNorm := [3]float64{0, 1, 0}

	for _, ti := range bucket {
		t := &g.tris[ti]
		if x < t.minX-mgndBaryEps || x > t.maxX+mgndBaryEps || z < t.minZ-mgndBaryEps || z > t.maxZ+mgndBaryEps {
			continue
		}
		e1x := t.v1[0] - t.v0[0]
		e1z := t.v1[2] - t.v0[2]
		e2x := t.v2[0] - t.v0[0]
		e2z := t.v2[2] - t.v0[2]
		denom := e1x*e2z - e1z*e2x
		if math.Abs(denom) <= mgndEps {
			continue
		}
		dx := x - t.v0[0]
		dz := z - t.v0[2]
		invDenom := 1.0 / denom
		v := (dx*e2z - dz*e2x) * invDenom
		w := (e1x*dz - e1z*dx) * invDenom
		u := 1.0 - v - w
		if u < -mgndBaryEps || v < -mgndBaryEps || w < -mgndBaryEps {
			continue
		}
		hitY := u*t.v0[1] + v*t.v1[1] + w*t.v2[1]
		if !found || hitY > bestY {
			found = true
			bestY = hitY
			bestNorm = t.normal
		}
	}
	return bestY, bestNorm, found
}

// --- Scene loading, part collection, normals, and math utilities ---

func mgndLoadGLB(path string) (*sceneclothedit1.Scene, error) {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("meshground: resolve %s: %w", path, err)
	}
	if _, err := os.Stat(absPath); err != nil {
		return nil, fmt.Errorf("meshground: %w", err)
	}
	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absPath)), filepath.Base(absPath), scenecore2.ImportOptions{})
	if err != nil {
		return nil, fmt.Errorf("meshground: load %s: %w", path, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return nil, fmt.Errorf("meshground: load %s: %s", path, d.Message)
			}
		}
		return nil, fmt.Errorf("meshground: load %s: empty scene", path)
	}
	return sc, nil
}

func mgndCollectSourceParts(b *scenemodel.Built) []mgndPartRef {
	ident := math3d.Mat4Identity()
	refs := make([]mgndPartRef, 0)

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mgndNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		m3 := math3d.Mat3Identity()
		invM3 := math3d.Mat3Identity()
		if !isIdent {
			m3 = wm.Mat3()
			if inv, ok := m3.Inverse(); ok {
				invM3 = inv
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			needTan := len(p.Mesh.Tangents) == len(p.Mesh.Positions) && len(p.Mesh.Tangents) > 0
			refs = append(refs, mgndPartRef{
				mesh:        &p.Mesh,
				wm:          wm,
				m3:          m3,
				invM3:       invM3,
				isIdentity:  isIdent,
				isLOD:       false,
				needTangent: needTan,
			})
			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				lodNeedTan := len(lod.Mesh.Tangents) == len(lod.Mesh.Positions) && len(lod.Mesh.Tangents) > 0
				refs = append(refs, mgndPartRef{
					mesh:        &lod.Mesh,
					wm:          wm,
					m3:          m3,
					invM3:       invM3,
					isIdentity:  isIdent,
					isLOD:       true,
					needTangent: lodNeedTan,
				})
			}
		}
	}
	return refs
}

func mgndNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mgndExtractTriangles(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	if n < 3 {
		return nil
	}
	if len(m.Indices) >= 3 {
		tris := make([][3]int, 0, len(m.Indices)/3)
		for i := 0; i+2 < len(m.Indices); i += 3 {
			a, b, c := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
			if a < 0 || a >= n || b < 0 || b >= n || c < 0 || c >= n {
				continue
			}
			if a == b || b == c || c == a {
				continue
			}
			tris = append(tris, [3]int{a, b, c})
		}
		return tris
	}
	tris := make([][3]int, 0, n/3)
	for i := 0; i+2 < n; i += 3 {
		tris = append(tris, [3]int{i, i + 1, i + 2})
	}
	return tris
}

func mgndTriangleNormalArea(a, b, c [3]float64) ([3]float64, float64) {
	ab := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	ac := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
	cr := [3]float64{
		ab[1]*ac[2] - ab[2]*ac[1],
		ab[2]*ac[0] - ab[0]*ac[2],
		ab[0]*ac[1] - ab[1]*ac[0],
	}
	l := math.Sqrt(cr[0]*cr[0] + cr[1]*cr[1] + cr[2]*cr[2])
	if l <= mgndEps {
		return [3]float64{0, 1, 0}, 0
	}
	return [3]float64{cr[0] / l, cr[1] / l, cr[2] / l}, 0.5 * l
}

func mgndCornerAngle(a, b, c [3]float64) float64 {
	u := [3]float64{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	v := [3]float64{c[0] - a[0], c[1] - a[1], c[2] - a[2]}
	lu := math.Sqrt(u[0]*u[0] + u[1]*u[1] + u[2]*u[2])
	lv := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if lu <= mgndEps || lv <= mgndEps {
		return 0
	}
	dot := mgndClamp((u[0]*v[0]+u[1]*v[1]+u[2]*v[2])/(lu*lv), -1, 1)
	return math.Acos(dot)
}

func mgndRecalcSmoothNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	tris := mgndExtractTriangles(m)
	if len(tris) == 0 {
		return
	}

	type posKey struct {
		X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
	}
	spatialMap := make(map[posKey]int, n)
	vertToSpatial := make([]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		k := posKey{
			X: int64(math.Round(float64(p.X) * mgndWeldScale)),
			Y: int64(math.Round(float64(p.Y) * mgndWeldScale)),
			Z: int64(math.Round(float64(p.Z) * mgndWeldScale)),
		}
		if s, ok := spatialMap[k]; ok {
			vertToSpatial[i] = s
		} else {
			spatialMap[k] = nextSpatial
			vertToSpatial[i] = nextSpatial
			nextSpatial++
		}
	}

	acc := make([][3]float64, nextSpatial)
	fallback := make([][3]float64, nextSpatial)
	hasFallback := make([]bool, nextSpatial)

	for _, tri := range tris {
		p0 := [3]float64{float64(m.Positions[tri[0]].X), float64(m.Positions[tri[0]].Y), float64(m.Positions[tri[0]].Z)}
		p1 := [3]float64{float64(m.Positions[tri[1]].X), float64(m.Positions[tri[1]].Y), float64(m.Positions[tri[1]].Z)}
		p2 := [3]float64{float64(m.Positions[tri[2]].X), float64(m.Positions[tri[2]].Y), float64(m.Positions[tri[2]].Z)}
		fn, area := mgndTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mgndCornerAngle(p0, p1, p2),
			mgndCornerAngle(p1, p2, p0),
			mgndCornerAngle(p2, p0, p1),
		}
		for c := range 3 {
			s := vertToSpatial[tri[c]]
			w := area * angles[c]
			if w <= 1e-18 {
				w = angles[c]
			}
			if w <= 1e-18 {
				w = area
			}
			acc[s][0] += fn[0] * w
			acc[s][1] += fn[1] * w
			acc[s][2] += fn[2] * w
			if !hasFallback[s] {
				fallback[s] = fn
				hasFallback[s] = true
			}
		}
	}

	groupNorm := make([]math3d.Vec3, nextSpatial)
	for s := range nextSpatial {
		sx, sy, sz := acc[s][0], acc[s][1], acc[s][2]
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mgndEps {
			groupNorm[s] = math3d.Vec3{
				X: mgndCleanZero32(float32(sx / l)),
				Y: mgndCleanZero32(float32(sy / l)),
				Z: mgndCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mgndCleanZero32(float32(fn[0])),
				Y: mgndCleanZero32(float32(fn[1])),
				Z: mgndCleanZero32(float32(fn[2])),
			}
		} else {
			groupNorm[s] = math3d.Vec3{Y: 1}
		}
	}

	outNorm := make([]math3d.Vec3, n)
	for i := range n {
		outNorm[i] = groupNorm[vertToSpatial[i]]
	}
	m.Normals = outNorm
}

func mgndRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		_ = GenerateGLTFAwareTangents(m)
	}
}

func mgndClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mgndIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mgndIsFiniteVec3(v math3d.Vec3) bool {
	return mgndIsFiniteFloat(float64(v.X)) &&
		mgndIsFiniteFloat(float64(v.Y)) &&
		mgndIsFiniteFloat(float64(v.Z))
}

func mgndCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mgndCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mgndCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mgndCleanZero64(v[0]),
		mgndCleanZero64(v[1]),
		mgndCleanZero64(v[2]),
	}
}

func mgndIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mgndWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshground-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
