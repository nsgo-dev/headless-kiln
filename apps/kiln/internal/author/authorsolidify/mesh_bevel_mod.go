package authorsolidify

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mbvlModDefaultWidth    = 0.05
	mbvlModDefaultAngleDeg = 30.0
	mbvlModWeldScale       = 1e5
	mbvlModClampEdgeRatio  = 0.45
	mbvlModMaxMiterRatio   = 2.5
	mbvlModMinTriArea      = 1e-12
	mbvlModEps             = 1e-12
)

// MeshBevelOptions configures BevelMeshBuilt and BevelMeshGLB
// (Blender Bevel / Edge Chamfer Modifier semantics).
type MeshBevelOptions struct {
	// Width is the bevel inset/chamfer distance in metres (> 0, default 0.05).
	Width float64
	// AngleDeg is the dihedral angle threshold in degrees (0..180, default 30.0);
	// only manifold edges steeper than AngleDeg are beveled.
	AngleDeg float64
	// ClampOverlap automatically clamps bevel offsets per face/edge to prevent
	// overlapping or inverted triangles (default true).
	ClampOverlap bool
	// SmoothNormals recomputes area-weighted smooth normals across bevel strips;
	// false keeps crisp flat face normals and averaged bevel strip normals (default false).
	SmoothNormals bool
}

// DefaultMeshBevelOptions returns the default Blender Bevel Modifier options.
func DefaultMeshBevelOptions() MeshBevelOptions {
	return MeshBevelOptions{
		Width:         mbvlModDefaultWidth,
		AngleDeg:      mbvlModDefaultAngleDeg,
		ClampOverlap:  true,
		SmoothNormals: false,
	}
}

// MeshBevelReport summarizes a BevelMeshBuilt or BevelMeshGLB run.
type MeshBevelReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	CreaseEdgesBeveled  int        `json:"creaseEdgesBeveled"`
	CornersFilled       int        `json:"cornersFilled"`
	TrianglesBefore     int        `json:"trianglesBefore"`
	TrianglesAfter      int        `json:"trianglesAfter"`
	Width               float64    `json:"width"`
	AngleDeg            float64    `json:"angleDeg"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

func mbvlModNormalizeOptions(o *MeshBevelOptions) error {
	if !mbvlModIsFiniteFloat(o.Width) || o.Width <= 0 {
		return fmt.Errorf("meshbevel: width must be finite and > 0, got %v", o.Width)
	}
	if !mbvlModIsFiniteFloat(o.AngleDeg) || o.AngleDeg < 0 || o.AngleDeg > 180 {
		return fmt.Errorf("meshbevel: angle must be finite and in [0, 180], got %v", o.AngleDeg)
	}
	return nil
}

type mbvlModPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mbvlModEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type mbvlModPartStats struct {
	creaseEdges   int
	cornersFilled int
	trisBefore    int
	trisAfter     int
}

type mbvlModTri struct {
	v      [3]int // original vertex indices
	s      [3]int // welded spatial vertex IDs
	normal [3]float64
	area   float64
	minE   float64
}

type mbvlModHalfEdge struct {
	triIdx int
	dir    int // +1 if tri traverses a->b, -1 if b->a
	slotA  int // corner index (0..2) in tri for vertex a
	slotB  int // corner index (0..2) in tri for vertex b
}

type mbvlModCreaseEdge struct {
	key  mbvlModEdgeKey
	heA  mbvlModHalfEdge // dir == +1 (u -> v)
	heB  mbvlModHalfEdge // dir == -1 (v -> u)
	secA [2]int          // sector IDs for tA at (u, v)
	secB [2]int          // sector IDs for tB at (u, v)
}

type mbvlModCornerEdge struct {
	fromSec int
	toSec   int
}

type mbvlModVertexAttr struct {
	uv      math3d.Vec2
	vcolor  math3d.Vec4
	joints  [4]uint16
	weights math3d.Vec4
}

type mbvlModBuilder struct {
	hasUV     bool
	hasVColor bool
	hasSkin   bool

	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	vcolors   []math3d.Vec4
	joints    [][4]uint16
	weights   []math3d.Vec4
	indices   []uint32
}

func (b *mbvlModBuilder) AddVertex(pos, nrm math3d.Vec3, attr mbvlModVertexAttr) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, pos)
	b.normals = append(b.normals, nrm)
	if b.hasUV {
		b.uvs = append(b.uvs, attr.uv)
	}
	if b.hasVColor {
		b.vcolors = append(b.vcolors, attr.vcolor)
	}
	if b.hasSkin {
		b.joints = append(b.joints, attr.joints)
		b.weights = append(b.weights, attr.weights)
	}
	return idx
}

func (b *mbvlModBuilder) AddTri(
	p0, p1, p2 math3d.Vec3,
	n0, n1, n2 math3d.Vec3,
	a0, a1, a2 mbvlModVertexAttr,
) {
	i0 := b.AddVertex(p0, n0, a0)
	i1 := b.AddVertex(p1, n1, a1)
	i2 := b.AddVertex(p2, n2, a2)
	b.indices = append(b.indices, i0, i1, i2)
}

// BevelMeshBuilt applies Blender's Bevel / Edge Chamfer Modifier to all visible
// drawable parts in b in place: detects sharp crease edges exceeding opts.AngleDeg,
// insets adjacent face vertices along their face planes by opts.Width, and stitches
// chamfer quads along every crease edge plus corner fill polygons at multi-crease vertices.
func BevelMeshBuilt(b *scenemodel.Built, opts MeshBevelOptions) (MeshBevelReport, error) {
	if b == nil {
		return MeshBevelReport{}, errors.New("meshbevel: nil built scene")
	}
	if err := mbvlModNormalizeOptions(&opts); err != nil {
		return MeshBevelReport{}, err
	}

	rep := MeshBevelReport{
		Width:    mbvlModCleanZero64(opts.Width),
		AngleDeg: mbvlModCleanZero64(opts.AngleDeg),
	}

	ident := math3d.Mat4Identity()
	var finalMin, finalMax [3]float64
	hasBounds := false

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mbvlModNodeVisible(d.Node) {
			continue
		}

		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		m3 := wm.Mat3()
		invM3 := math3d.Mat3Identity()
		if !isIdent {
			if inv, ok := m3.Inverse(); ok {
				invM3 = inv
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}

			stats := mbvlModBevelMeshInPlace(&p.Mesh, &p.VertexColors, p.Skin, wm, m3, invM3, isIdent, opts)
			rep.PrimitivesProcessed++
			rep.CreaseEdgesBeveled += stats.creaseEdges
			rep.CornersFilled += stats.cornersFilled
			rep.TrianglesBefore += stats.trisBefore
			rep.TrianglesAfter += stats.trisAfter

			for _, pos := range p.Mesh.Positions {
				wp := pos
				if !isIdent {
					wp = wm.TransformPoint(pos)
				}
				if mbvlModIsFiniteVec3(wp) {
					mbvlModIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &finalMin, &finalMax, &hasBounds)
				}
			}

			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				mbvlModBevelMeshInPlace(&lod.Mesh, nil, lod.Skin, wm, m3, invM3, isIdent, opts)
			}
		}
	}

	if hasBounds {
		rep.BoundsMin = mbvlModCleanVec3_64(finalMin)
		rep.BoundsMax = mbvlModCleanVec3_64(finalMax)
	}
	return rep, nil
}

// BevelMeshGLB loads inPath, applies Blender's Bevel / Edge Chamfer Modifier to
// sharp crease edges exceeding opts.AngleDeg, and writes the resulting GLB
// atomically to outPath.
func BevelMeshGLB(inPath, outPath string, opts MeshBevelOptions) (MeshBevelReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshBevelReport{}, errors.New("meshbevel: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshBevelReport{}, errors.New("meshbevel: output path is required")
	}
	if err := mbvlModNormalizeOptions(&opts); err != nil {
		return MeshBevelReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshBevelReport{}, fmt.Errorf("meshbevel: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshBevelReport{}, fmt.Errorf("meshbevel: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshBevelReport{}, fmt.Errorf("meshbevel: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshBevelReport{}, fmt.Errorf("meshbevel: load %s: %s", inPath, d.Message)
			}
		}
		return MeshBevelReport{}, fmt.Errorf("meshbevel: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := BevelMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshBevelReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshBevelReport{}, fmt.Errorf("meshbevel: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshBevelReport{}, fmt.Errorf("meshbevel: mkdir: %w", err)
	}
	if err := mbvlModWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshBevelReport{}, fmt.Errorf("meshbevel: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Core bevel geometry ---

func mbvlModBevelMeshInPlace(
	m *render3d.Mesh,
	partVColors *[]math3d.Vec4,
	skin *scenemodel.PartSkin,
	wm math3d.Mat4,
	m3, invM3 math3d.Mat3,
	isIdent bool,
	opts MeshBevelOptions,
) mbvlModPartStats {
	origN := len(m.Positions)
	rawTris := mbvlModExtractTriangles(m)
	stats := mbvlModPartStats{
		trisBefore: len(rawTris),
		trisAfter:  len(rawTris),
	}
	if origN == 0 || len(rawTris) == 0 {
		return stats
	}

	// Step 1: Weld coincident vertex positions in world space (1e-5 quantization).
	worldPos := make([][3]float64, origN)
	spatialIDs := make([]int, origN)
	keyToSpatial := make(map[mbvlModPosKey]int, origN)
	var spatialSum [][3]float64
	var spatialCount []int
	var spatialRepVert []int

	for i, pos := range m.Positions {
		wp := pos
		if !isIdent {
			wp = wm.TransformPoint(pos)
		}
		wx, wy, wz := float64(wp.X), float64(wp.Y), float64(wp.Z)
		worldPos[i] = [3]float64{wx, wy, wz}
		key := mbvlModQuantizePos(wx, wy, wz)
		sid, ok := keyToSpatial[key]
		if !ok {
			sid = len(spatialSum)
			keyToSpatial[key] = sid
			spatialSum = append(spatialSum, [3]float64{wx, wy, wz})
			spatialCount = append(spatialCount, 1)
			spatialRepVert = append(spatialRepVert, i)
		} else {
			spatialSum[sid][0] += wx
			spatialSum[sid][1] += wy
			spatialSum[sid][2] += wz
			spatialCount[sid]++
		}
		spatialIDs[i] = sid
	}

	numSpatial := len(spatialSum)
	spatialPosW := make([][3]float64, numSpatial)
	for sid := 0; sid < numSpatial; sid++ {
		inv := 1.0 / float64(spatialCount[sid])
		spatialPosW[sid] = [3]float64{
			spatialSum[sid][0] * inv,
			spatialSum[sid][1] * inv,
			spatialSum[sid][2] * inv,
		}
	}

	// Step 2: Build valid triangle list and spatial edge adjacency.
	tris := make([]mbvlModTri, 0, len(rawTris))
	edgeMap := make(map[mbvlModEdgeKey][]mbvlModHalfEdge, len(rawTris)*2)

	for _, rt := range rawTris {
		s0, s1, s2 := spatialIDs[rt[0]], spatialIDs[rt[1]], spatialIDs[rt[2]]
		if s0 == s1 || s1 == s2 || s2 == s0 {
			continue
		}
		p0, p1, p2 := spatialPosW[s0], spatialPosW[s1], spatialPosW[s2]
		n, area := mbvlModTriangleNormalArea(p0, p1, p2)
		if area <= mbvlModMinTriArea {
			continue
		}
		e01 := mbvlModDist(p0, p1)
		e12 := mbvlModDist(p1, p2)
		e20 := mbvlModDist(p2, p0)
		minE := min(e01, min(e12, e20))

		ti := len(tris)
		tris = append(tris, mbvlModTri{
			v:      rt,
			s:      [3]int{s0, s1, s2},
			normal: n,
			area:   area,
			minE:   minE,
		})

		corners := [3][2]int{{0, 1}, {1, 2}, {2, 0}}
		for _, c := range corners {
			sa, sb := tris[ti].s[c[0]], tris[ti].s[c[1]]
			if sa < sb {
				k := mbvlModEdgeKey{A: sa, B: sb}
				edgeMap[k] = append(edgeMap[k], mbvlModHalfEdge{
					triIdx: ti, dir: +1, slotA: c[0], slotB: c[1],
				})
			} else {
				k := mbvlModEdgeKey{A: sb, B: sa}
				edgeMap[k] = append(edgeMap[k], mbvlModHalfEdge{
					triIdx: ti, dir: -1, slotA: c[1], slotB: c[0],
				})
			}
		}
	}

	if len(tris) == 0 {
		return stats
	}

	// Step 3: Detect crease edges whose dihedral angle exceeds opts.AngleDeg.
	edgeKeys := make([]mbvlModEdgeKey, 0, len(edgeMap))
	for k := range edgeMap {
		edgeKeys = append(edgeKeys, k)
	}
	sort.Slice(edgeKeys, func(i, j int) bool {
		if edgeKeys[i].A != edgeKeys[j].A {
			return edgeKeys[i].A < edgeKeys[j].A
		}
		return edgeKeys[i].B < edgeKeys[j].B
	})

	creaseSet := make(map[mbvlModEdgeKey]bool)
	var creaseEdges []mbvlModCreaseEdge

	for _, k := range edgeKeys {
		hes := edgeMap[k]
		if len(hes) != 2 {
			continue
		}
		// Require opposite half-edge orientations for a clean manifold crease.
		var hePos, heNeg mbvlModHalfEdge
		if hes[0].dir == +1 && hes[1].dir == -1 {
			hePos, heNeg = hes[0], hes[1]
		} else if hes[0].dir == -1 && hes[1].dir == +1 {
			hePos, heNeg = hes[1], hes[0]
		} else {
			continue
		}

		nA := tris[hePos.triIdx].normal
		nB := tris[heNeg.triIdx].normal
		dot := mbvlModClamp(mbvlModDot(nA, nB), -1.0, 1.0)
		angleDeg := math.Acos(dot) * (180.0 / math.Pi)
		if angleDeg > opts.AngleDeg+1e-6 {
			creaseSet[k] = true
			creaseEdges = append(creaseEdges, mbvlModCreaseEdge{
				key: k,
				heA: hePos,
				heB: heNeg,
			})
		}
	}

	if len(creaseEdges) == 0 {
		// Nothing to bevel; leave primitive untouched.
		return stats
	}

	// Step 4: Partition triangles incident to each spatial vertex into smooth sectors
	// (connected components across non-crease edges incident to that vertex).
	incidentTris := make([][]int, numSpatial)
	for ti, tr := range tris {
		incidentTris[tr.s[0]] = append(incidentTris[tr.s[0]], ti)
		incidentTris[tr.s[1]] = append(incidentTris[tr.s[1]], ti)
		incidentTris[tr.s[2]] = append(incidentTris[tr.s[2]], ti)
	}

	// triSector[ti][slot] gives the sector index at spatial vertex tris[ti].s[slot].
	triSector := make([][3]int, len(tris))
	sectorCount := make([]int, numSpatial)
	sectorTris := make([][][]int, numSpatial)

	for sid := 0; sid < numSpatial; sid++ {
		inc := incidentTris[sid]
		if len(inc) == 0 {
			continue
		}
		// Build local adjacency among incident triangles via non-crease edges touching sid.
		localIdx := make(map[int]int, len(inc))
		for i, ti := range inc {
			localIdx[ti] = i
		}
		adj := make([][]int, len(inc))
		for i, ti := range inc {
			tr := tris[ti]
			slot := mbvlModTriSlot(tr, sid)
			neighbors := [2]int{tr.s[(slot+1)%3], tr.s[(slot+2)%3]}
			for _, other := range neighbors {
				ek := mbvlModMakeEdgeKey(sid, other)
				if creaseSet[ek] {
					continue
				}
				for _, he := range edgeMap[ek] {
					if he.triIdx == ti {
						continue
					}
					if j, ok := localIdx[he.triIdx]; ok {
						adj[i] = append(adj[i], j)
					}
				}
			}
		}

		visited := make([]bool, len(inc))
		for i := range inc {
			if visited[i] {
				continue
			}
			secID := sectorCount[sid]
			sectorCount[sid]++
			var comp []int
			queue := []int{i}
			visited[i] = true
			for len(queue) > 0 {
				cur := queue[0]
				queue = queue[1:]
				ti := inc[cur]
				comp = append(comp, ti)
				slot := mbvlModTriSlot(tris[ti], sid)
				triSector[ti][slot] = secID
				for _, nb := range adj[cur] {
					if !visited[nb] {
						visited[nb] = true
						queue = append(queue, nb)
					}
				}
			}
			sort.Ints(comp)
			sectorTris[sid] = append(sectorTris[sid], comp)
		}
	}

	// Record sector IDs on each crease edge.
	for i := range creaseEdges {
		ce := &creaseEdges[i]
		ce.secA[0] = triSector[ce.heA.triIdx][ce.heA.slotA]
		ce.secA[1] = triSector[ce.heA.triIdx][ce.heA.slotB]
		ce.secB[0] = triSector[ce.heB.triIdx][ce.heB.slotA]
		ce.secB[1] = triSector[ce.heB.triIdx][ce.heB.slotB]
	}

	// Step 5: Compute retracted offset vector for every (spatialVertex, sector).
	sectorOffset := make([][][3]float64, numSpatial)
	sectorNormal := make([][][3]float64, numSpatial)
	sectorMinEdge := make([][]float64, numSpatial)

	for sid := 0; sid < numSpatial; sid++ {
		k := sectorCount[sid]
		if k == 0 {
			continue
		}
		sectorOffset[sid] = make([][3]float64, k)
		sectorNormal[sid] = make([][3]float64, k)
		sectorMinEdge[sid] = make([]float64, k)

		for sec := 0; sec < k; sec++ {
			tList := sectorTris[sid][sec]
			var nSum [3]float64
			minE := math.Inf(1)
			for _, ti := range tList {
				tr := tris[ti]
				nSum[0] += tr.normal[0] * tr.area
				nSum[1] += tr.normal[1] * tr.area
				nSum[2] += tr.normal[2] * tr.area
				if tr.minE < minE {
					minE = tr.minE
				}
			}
			secN := mbvlModNormalize64(nSum)
			sectorNormal[sid][sec] = secN
			sectorMinEdge[sid][sec] = minE

			// Collect unique crease edges bounding this sector at sid.
			type creaseBound struct {
				other int
				inDir [3]float64
			}
			var bounds []creaseBound
			seenBound := make(map[int]bool)

			for _, ti := range tList {
				tr := tris[ti]
				slot := mbvlModTriSlot(tr, sid)
				// Outgoing edge: sid -> sNext
				sNext := tr.s[(slot+1)%3]
				if creaseSet[mbvlModMakeEdgeKey(sid, sNext)] && !seenBound[sNext] {
					seenBound[sNext] = true
					d := mbvlModSub(spatialPosW[sNext], spatialPosW[sid])
					dp := mbvlModProjectOntoPlane(d, secN)
					if mbvlModLen(dp) > mbvlModEps {
						inDir := mbvlModNormalize64(mbvlModCross(secN, dp))
						bounds = append(bounds, creaseBound{other: sNext, inDir: inDir})
					}
				}
				// Incoming edge: sPrev -> sid
				sPrev := tr.s[(slot+2)%3]
				if creaseSet[mbvlModMakeEdgeKey(sid, sPrev)] && !seenBound[sPrev] {
					seenBound[sPrev] = true
					d := mbvlModSub(spatialPosW[sPrev], spatialPosW[sid])
					dp := mbvlModProjectOntoPlane(d, secN)
					if mbvlModLen(dp) > mbvlModEps {
						inDir := mbvlModNormalize64(mbvlModCross(dp, secN))
						bounds = append(bounds, creaseBound{other: sPrev, inDir: inDir})
					}
				}
			}

			if len(bounds) == 0 {
				continue
			}

			var off [3]float64
			w := opts.Width
			if len(bounds) == 1 {
				off = mbvlModScale(bounds[0].inDir, w)
			} else if len(bounds) == 2 {
				off = mbvlModSolveCornerOffset(secN, bounds[0].inDir, bounds[1].inDir, w)
			} else {
				var sumIn [3]float64
				for _, b := range bounds {
					sumIn = mbvlModAdd(sumIn, b.inDir)
				}
				if mbvlModLen(sumIn) > mbvlModEps {
					off = mbvlModScale(mbvlModNormalize64(sumIn), w)
				} else {
					off = mbvlModScale(bounds[0].inDir, w)
				}
			}

			if opts.ClampOverlap && mbvlModIsFiniteFloat(minE) {
				maxLen := mbvlModClampEdgeRatio * minE
				if ol := mbvlModLen(off); ol > maxLen && ol > mbvlModEps {
					off = mbvlModScale(off, maxLen/ol)
				}
			}
			sectorOffset[sid][sec] = off
		}
	}

	// Step 6: Iterative non-inversion & edge-overlap clamping when ClampOverlap is enabled.
	if opts.ClampOverlap {
		for iter := 0; iter < 8; iter++ {
			adjusted := false
			for ti, tr := range tris {
				s0, s1, s2 := tr.s[0], tr.s[1], tr.s[2]
				sec0, sec1, sec2 := triSector[ti][0], triSector[ti][1], triSector[ti][2]

				p0, p1, p2 := spatialPosW[s0], spatialPosW[s1], spatialPosW[s2]
				q0 := mbvlModAdd(p0, sectorOffset[s0][sec0])
				q1 := mbvlModAdd(p1, sectorOffset[s1][sec1])
				q2 := mbvlModAdd(p2, sectorOffset[s2][sec2])

				needShrink := false
				// Check triangle orientation preservation.
				newCross := mbvlModCross(mbvlModSub(q1, q0), mbvlModSub(q2, q0))
				if mbvlModDot(newCross, tr.normal) <= 1e-6*tr.area {
					needShrink = true
				}
				// Check each edge does not flip or collapse below 5% of original length.
				if !needShrink {
					origPairs := [3][2][3]float64{{p0, p1}, {p1, p2}, {p2, p0}}
					newPairs := [3][2][3]float64{{q0, q1}, {q1, q2}, {q2, q0}}
					for ei := 0; ei < 3; ei++ {
						oe := mbvlModSub(origPairs[ei][1], origPairs[ei][0])
						ne := mbvlModSub(newPairs[ei][1], newPairs[ei][0])
						oeLenSq := mbvlModDot(oe, oe)
						if mbvlModDot(ne, oe) <= 0.05*oeLenSq {
							needShrink = true
							break
						}
					}
				}
				if needShrink {
					sectorOffset[s0][sec0] = mbvlModScale(sectorOffset[s0][sec0], 0.5)
					sectorOffset[s1][sec1] = mbvlModScale(sectorOffset[s1][sec1], 0.5)
					sectorOffset[s2][sec2] = mbvlModScale(sectorOffset[s2][sec2], 0.5)
					adjusted = true
				}
			}
			if !adjusted {
				break
			}
		}
	}

	// Precompute retracted world & local positions for every (sid, sec).
	sectorPosW := make([][][3]float64, numSpatial)
	sectorPosL := make([][]math3d.Vec3, numSpatial)
	for sid := 0; sid < numSpatial; sid++ {
		k := sectorCount[sid]
		if k == 0 {
			continue
		}
		sectorPosW[sid] = make([][3]float64, k)
		sectorPosL[sid] = make([]math3d.Vec3, k)
		repOrigLocal := m.Positions[spatialRepVert[sid]]
		repOrigWorld := worldPos[spatialRepVert[sid]]
		baseDeltaW := mbvlModSub(spatialPosW[sid], repOrigWorld)

		for sec := 0; sec < k; sec++ {
			pw := mbvlModAdd(spatialPosW[sid], sectorOffset[sid][sec])
			sectorPosW[sid][sec] = pw
			totalDeltaW := mbvlModAdd(baseDeltaW, sectorOffset[sid][sec])
			sectorPosL[sid][sec] = mbvlModApplyWorldDeltaLocal(repOrigLocal, totalDeltaW, invM3, isIdent)
		}
	}

	// Precompute representative attributes (UV, vertex color, skin) per (sid, sec).
	hasUV := len(m.UVs) == origN
	hasVColor := partVColors != nil && len(*partVColors) == origN
	hasSkin := skin != nil && len(skin.Joints) == origN && len(skin.Weights) == origN

	readOrigAttr := func(vi int) mbvlModVertexAttr {
		var a mbvlModVertexAttr
		if hasUV {
			a.uv = m.UVs[vi]
		}
		if hasVColor {
			a.vcolor = (*partVColors)[vi]
		}
		if hasSkin {
			a.joints = skin.Joints[vi]
			a.weights = skin.Weights[vi]
		}
		return a
	}

	interpTriAttr := func(tr mbvlModTri, targetW [3]float64, fallbackSlot int) mbvlModVertexAttr {
		a0 := readOrigAttr(tr.v[0])
		a1 := readOrigAttr(tr.v[1])
		a2 := readOrigAttr(tr.v[2])
		if !hasUV && !hasVColor {
			return readOrigAttr(tr.v[fallbackSlot])
		}
		b0, b1, b2, ok := mbvlModBarycentric(targetW, spatialPosW[tr.s[0]], spatialPosW[tr.s[1]], spatialPosW[tr.s[2]])
		if !ok {
			return readOrigAttr(tr.v[fallbackSlot])
		}
		out := readOrigAttr(tr.v[fallbackSlot])
		if hasUV {
			out.uv = math3d.Vec2{
				X: mbvlModCleanZero32(float32(b0*float64(a0.uv.X) + b1*float64(a1.uv.X) + b2*float64(a2.uv.X))),
				Y: mbvlModCleanZero32(float32(b0*float64(a0.uv.Y) + b1*float64(a1.uv.Y) + b2*float64(a2.uv.Y))),
			}
		}
		if hasVColor {
			out.vcolor = math3d.Vec4{
				X: mbvlModCleanZero32(float32(b0*float64(a0.vcolor.X) + b1*float64(a1.vcolor.X) + b2*float64(a2.vcolor.X))),
				Y: mbvlModCleanZero32(float32(b0*float64(a0.vcolor.Y) + b1*float64(a1.vcolor.Y) + b2*float64(a2.vcolor.Y))),
				Z: mbvlModCleanZero32(float32(b0*float64(a0.vcolor.Z) + b1*float64(a1.vcolor.Z) + b2*float64(a2.vcolor.Z))),
				W: mbvlModCleanZero32(float32(b0*float64(a0.vcolor.W) + b1*float64(a1.vcolor.W) + b2*float64(a2.vcolor.W))),
			}
		}
		return out
	}

	sectorAttr := make([][]mbvlModVertexAttr, numSpatial)
	for sid := 0; sid < numSpatial; sid++ {
		k := sectorCount[sid]
		if k == 0 {
			continue
		}
		sectorAttr[sid] = make([]mbvlModVertexAttr, k)
		for sec := 0; sec < k; sec++ {
			tList := sectorTris[sid][sec]
			ti := tList[0]
			tr := tris[ti]
			slot := mbvlModTriSlot(tr, sid)
			sectorAttr[sid][sec] = interpTriAttr(tr, sectorPosW[sid][sec], slot)
		}
	}

	// Step 7: Emit inset face triangles, chamfer edge quads, and corner fill polygons.
	estTris := len(tris) + len(creaseEdges)*2 + numSpatial
	bldr := mbvlModBuilder{
		hasUV:     hasUV,
		hasVColor: hasVColor,
		hasSkin:   hasSkin,
		positions: make([]math3d.Vec3, 0, estTris*3),
		normals:   make([]math3d.Vec3, 0, estTris*3),
		indices:   make([]uint32, 0, estTris*3),
	}
	if hasUV {
		bldr.uvs = make([]math3d.Vec2, 0, estTris*3)
	}
	if hasVColor {
		bldr.vcolors = make([]math3d.Vec4, 0, estTris*3)
	}
	if hasSkin {
		bldr.joints = make([][4]uint16, 0, estTris*3)
		bldr.weights = make([]math3d.Vec4, 0, estTris*3)
	}

	// 7a. Emit inset face triangles.
	for ti, tr := range tris {
		s0, s1, s2 := tr.s[0], tr.s[1], tr.s[2]
		sec0, sec1, sec2 := triSector[ti][0], triSector[ti][1], triSector[ti][2]

		p0 := sectorPosL[s0][sec0]
		p1 := sectorPosL[s1][sec1]
		p2 := sectorPosL[s2][sec2]

		a0 := interpTriAttr(tr, sectorPosW[s0][sec0], 0)
		a1 := interpTriAttr(tr, sectorPosW[s1][sec1], 1)
		a2 := interpTriAttr(tr, sectorPosW[s2][sec2], 2)

		nrmL := mbvlModWorldNormalToLocal(tr.normal, m3, isIdent)
		bldr.AddTri(p0, p1, p2, nrmL, nrmL, nrmL, a0, a1, a2)
	}

	// 7b. Emit chamfer quads along every crease edge, and collect corner edges at each endpoint.
	cornerEdges := make([][]mbvlModCornerEdge, numSpatial)
	creaseCountAtVert := make([]int, numSpatial)

	for _, ce := range creaseEdges {
		u, v := ce.key.A, ce.key.B
		creaseCountAtVert[u]++
		creaseCountAtVert[v]++

		secAu, secAv := ce.secA[0], ce.secA[1]
		secBu, secBv := ce.secB[0], ce.secB[1]

		pAuL, pAvL := sectorPosL[u][secAu], sectorPosL[v][secAv]
		pBuL, pBvL := sectorPosL[u][secBu], sectorPosL[v][secBv]

		pAuW, pAvW := sectorPosW[u][secAu], sectorPosW[v][secAv]
		pBuW, pBvW := sectorPosW[u][secBu], sectorPosW[v][secBv]

		// Averaged normal of the two adjacent faces, falling back to quad geometric normal.
		nAvgW := mbvlModAdd(tris[ce.heA.triIdx].normal, tris[ce.heB.triIdx].normal)
		if mbvlModLen(nAvgW) > mbvlModEps {
			nAvgW = mbvlModNormalize64(nAvgW)
		} else {
			nAvgW, _ = mbvlModTriangleNormalArea(pAuW, pBuW, pBvW)
		}
		nrmL := mbvlModWorldNormalToLocal(nAvgW, m3, isIdent)

		trA := tris[ce.heA.triIdx]
		trB := tris[ce.heB.triIdx]
		aAu := interpTriAttr(trA, pAuW, ce.heA.slotA)
		aAv := interpTriAttr(trA, pAvW, ce.heA.slotB)
		aBu := interpTriAttr(trB, pBuW, ce.heB.slotA)
		aBv := interpTriAttr(trB, pBvW, ce.heB.slotB)

		// Chamfer quad (A_u, B_u, B_v, A_v) split into two triangles:
		// (A_u, B_u, B_v) and (A_u, B_v, A_v).
		bldr.AddTri(pAuL, pBuL, pBvL, nrmL, nrmL, nrmL, aAu, aBu, aBv)
		bldr.AddTri(pAuL, pBvL, pAvL, nrmL, nrmL, nrmL, aAu, aBv, aAv)

		// Chamfer quad emitted directed edge A_u -> B_u at u, and B_v -> A_v at v.
		if secAu != secBu {
			cornerEdges[u] = append(cornerEdges[u], mbvlModCornerEdge{fromSec: secAu, toSec: secBu})
		}
		if secBv != secAv {
			cornerEdges[v] = append(cornerEdges[v], mbvlModCornerEdge{fromSec: secBv, toSec: secAv})
		}
	}

	// 7c. Emit corner fill polygons at every spatial vertex where >= 3 crease edges meet.
	cornersFilled := 0
	for sid := 0; sid < numSpatial; sid++ {
		if creaseCountAtVert[sid] < 3 || sectorCount[sid] < 3 {
			continue
		}
		// Compute averaged outward normal at this corner vertex.
		var avgNW [3]float64
		for sec := 0; sec < sectorCount[sid]; sec++ {
			avgNW = mbvlModAdd(avgNW, sectorNormal[sid][sec])
		}
		if mbvlModLen(avgNW) > mbvlModEps {
			avgNW = mbvlModNormalize64(avgNW)
		} else {
			avgNW = [3]float64{0, 1, 0}
		}

		loop := mbvlModOrderCornerLoop(sid, cornerEdges[sid], sectorPosW[sid], avgNW)
		if len(loop) < 3 {
			continue
		}

		nrmL := mbvlModWorldNormalToLocal(avgNW, m3, isIdent)
		s0 := loop[0]
		p0 := sectorPosL[sid][s0]
		a0 := sectorAttr[sid][s0]

		emittedAny := false
		for i := 1; i < len(loop)-1; i++ {
			s1, s2 := loop[i], loop[i+1]
			p1, p2 := sectorPosL[sid][s1], sectorPosL[sid][s2]
			a1, a2 := sectorAttr[sid][s1], sectorAttr[sid][s2]
			bldr.AddTri(p0, p1, p2, nrmL, nrmL, nrmL, a0, a1, a2)
			emittedAny = true
		}
		if emittedAny {
			cornersFilled++
		}
	}

	// Step 8: Optional area-weighted smooth normals across bevel strips.
	if opts.SmoothNormals {
		mbvlModRecomputeSmoothNormals(&bldr, wm, m3, isIdent)
	}

	// Commit rebuilt mesh back in place.
	m.Positions = bldr.positions
	m.Normals = bldr.normals
	m.Indices = bldr.indices
	m.Tangents = nil
	if hasUV {
		m.UVs = bldr.uvs
	} else {
		m.UVs = nil
	}
	if hasVColor {
		*partVColors = bldr.vcolors
	}
	if hasSkin {
		skin.Joints = bldr.joints
		skin.Weights = bldr.weights
	}

	stats.creaseEdges = len(creaseEdges)
	stats.cornersFilled = cornersFilled
	stats.trisAfter = len(bldr.indices) / 3
	return stats
}

// mbvlModOrderCornerLoop orders the retracted sector vertices around a multi-crease
// corner in CCW outward order. It prefers the exact reverse topological cycle of
// the incident chamfer edges (guaranteeing watertight edge matching) and falls back
// to angular sorting around avgNW when the edges do not form a single simple cycle.
func mbvlModOrderCornerLoop(
	sid int,
	edges []mbvlModCornerEdge,
	secPosW [][3]float64,
	avgNW [3]float64,
) []int {
	// Chamfer quads emitted fromSec -> toSec; the corner polygon must traverse toSec -> fromSec.
	if len(edges) >= 3 {
		revNext := make(map[int]int, len(edges))
		inDeg := make(map[int]int, len(edges))
		outDeg := make(map[int]int, len(edges))
		nodes := make([]int, 0, len(edges))
		nodeSet := make(map[int]bool, len(edges))
		ambiguous := false

		for _, e := range edges {
			u, v := e.toSec, e.fromSec
			if _, exists := revNext[u]; exists {
				ambiguous = true
				break
			}
			revNext[u] = v
			outDeg[u]++
			inDeg[v]++
			if !nodeSet[u] {
				nodeSet[u] = true
				nodes = append(nodes, u)
			}
			if !nodeSet[v] {
				nodeSet[v] = true
				nodes = append(nodes, v)
			}
		}

		if !ambiguous && len(nodes) >= 3 {
			sort.Ints(nodes)
			allSimple := true
			for _, n := range nodes {
				if inDeg[n] != 1 || outDeg[n] != 1 {
					allSimple = false
					break
				}
			}
			if allSimple {
				start := nodes[0]
				loop := make([]int, 0, len(nodes))
				cur := start
				for step := 0; step < len(nodes); step++ {
					loop = append(loop, cur)
					cur = revNext[cur]
				}
				if cur == start && len(loop) == len(nodes) {
					return loop
				}
			}
		}
	}

	// Fallback: angular sort of distinct sectors around avgNW.
	_ = sid
	k := len(secPosW)
	if k < 3 {
		return nil
	}
	var centroid [3]float64
	for i := 0; i < k; i++ {
		centroid = mbvlModAdd(centroid, secPosW[i])
	}
	centroid = mbvlModScale(centroid, 1.0/float64(k))

	uAxis, vAxis := mbvlModTangentBasis(avgNW)
	type angSec struct {
		sec int
		ang float64
	}
	items := make([]angSec, k)
	for i := 0; i < k; i++ {
		d := mbvlModSub(secPosW[i], centroid)
		items[i] = angSec{
			sec: i,
			ang: math.Atan2(mbvlModDot(d, vAxis), mbvlModDot(d, uAxis)),
		}
	}
	sort.Slice(items, func(i, j int) bool {
		if math.Abs(items[i].ang-items[j].ang) > 1e-9 {
			return items[i].ang < items[j].ang
		}
		return items[i].sec < items[j].sec
	})
	loop := make([]int, k)
	for i, it := range items {
		loop[i] = it.sec
	}
	return loop
}

func mbvlModSolveCornerOffset(secN, in1, in2 [3]float64, width float64) [3]float64 {
	uAxis, vAxis := mbvlModTangentBasis(secN)
	a1 := mbvlModDot(in1, uAxis)
	b1 := mbvlModDot(in1, vAxis)
	a2 := mbvlModDot(in2, uAxis)
	b2 := mbvlModDot(in2, vAxis)

	det := a1*b2 - b1*a2
	if math.Abs(det) > 0.15 {
		ox := width * (b2 - b1) / det
		oy := width * (a1 - a2) / det
		off := mbvlModAdd(mbvlModScale(uAxis, ox), mbvlModScale(vAxis, oy))
		maxMiter := mbvlModMaxMiterRatio * width
		if ol := mbvlModLen(off); ol > maxMiter && ol > mbvlModEps {
			off = mbvlModScale(off, maxMiter/ol)
		}
		return off
	}

	avg := mbvlModAdd(in1, in2)
	if mbvlModLen(avg) > mbvlModEps {
		return mbvlModScale(mbvlModNormalize64(avg), width)
	}
	return mbvlModScale(in1, width)
}

func mbvlModRecomputeSmoothNormals(bldr *mbvlModBuilder, wm math3d.Mat4, m3 math3d.Mat3, isIdent bool) {
	nVerts := len(bldr.positions)
	if nVerts == 0 || len(bldr.indices) < 3 {
		return
	}

	posW := make([][3]float64, nVerts)
	vSpatial := make([]int, nVerts)
	keyMap := make(map[mbvlModPosKey]int, nVerts)
	var accum [][3]float64

	for i, p := range bldr.positions {
		wp := p
		if !isIdent {
			wp = wm.TransformPoint(p)
		}
		wx, wy, wz := float64(wp.X), float64(wp.Y), float64(wp.Z)
		posW[i] = [3]float64{wx, wy, wz}
		key := mbvlModQuantizePos(wx, wy, wz)
		sid, ok := keyMap[key]
		if !ok {
			sid = len(accum)
			keyMap[key] = sid
			accum = append(accum, [3]float64{})
		}
		vSpatial[i] = sid
	}

	for i := 0; i+2 < len(bldr.indices); i += 3 {
		i0, i1, i2 := int(bldr.indices[i]), int(bldr.indices[i+1]), int(bldr.indices[i+2])
		n, area := mbvlModTriangleNormalArea(posW[i0], posW[i1], posW[i2])
		if area <= mbvlModMinTriArea {
			continue
		}
		wn := mbvlModScale(n, area)
		for _, vi := range [3]int{i0, i1, i2} {
			sid := vSpatial[vi]
			accum[sid] = mbvlModAdd(accum[sid], wn)
		}
	}

	smoothL := make([]math3d.Vec3, len(accum))
	for sid, sum := range accum {
		if mbvlModLen(sum) > mbvlModEps {
			smoothL[sid] = mbvlModWorldNormalToLocal(mbvlModNormalize64(sum), m3, isIdent)
		} else {
			smoothL[sid] = math3d.Vec3{Y: 1}
		}
	}

	for i := 0; i < nVerts; i++ {
		bldr.normals[i] = smoothL[vSpatial[i]]
	}
}

// --- Math & helper utilities ---

func mbvlModExtractTriangles(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	if n == 0 {
		return nil
	}
	if len(m.Indices) >= 3 {
		tris := make([][3]int, 0, len(m.Indices)/3)
		for i := 0; i+2 < len(m.Indices); i += 3 {
			a, b, c := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
			if a >= 0 && a < n && b >= 0 && b < n && c >= 0 && c < n {
				tris = append(tris, [3]int{a, b, c})
			}
		}
		return tris
	}
	tris := make([][3]int, 0, n/3)
	for i := 0; i+2 < n; i += 3 {
		tris = append(tris, [3]int{i, i + 1, i + 2})
	}
	return tris
}

func mbvlModTriSlot(tr mbvlModTri, sid int) int {
	if tr.s[0] == sid {
		return 0
	}
	if tr.s[1] == sid {
		return 1
	}
	return 2
}

func mbvlModMakeEdgeKey(a, b int) mbvlModEdgeKey {
	if a < b {
		return mbvlModEdgeKey{A: a, B: b}
	}
	return mbvlModEdgeKey{A: b, B: a}
}

func mbvlModQuantizePos(x, y, z float64) mbvlModPosKey {
	return mbvlModPosKey{
		X: int64(math.Round(x * mbvlModWeldScale)),
		Y: int64(math.Round(y * mbvlModWeldScale)),
		Z: int64(math.Round(z * mbvlModWeldScale)),
	}
}

func mbvlModNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mbvlModAdd(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func mbvlModSub(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mbvlModScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mbvlModDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mbvlModCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mbvlModLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mbvlModDist(a, b [3]float64) float64 {
	return mbvlModLen(mbvlModSub(b, a))
}

func mbvlModNormalize64(a [3]float64) [3]float64 {
	l := mbvlModLen(a)
	if l <= mbvlModEps || !mbvlModIsFiniteFloat(l) {
		return [3]float64{0, 1, 0}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mbvlModProjectOntoPlane(v, n [3]float64) [3]float64 {
	return mbvlModSub(v, mbvlModScale(n, mbvlModDot(v, n)))
}

func mbvlModTangentBasis(n [3]float64) ([3]float64, [3]float64) {
	ref := [3]float64{1, 0, 0}
	if math.Abs(n[0]) > 0.9 {
		ref = [3]float64{0, 1, 0}
	}
	u := mbvlModNormalize64(mbvlModCross(n, ref))
	v := mbvlModNormalize64(mbvlModCross(n, u))
	return u, v
}

func mbvlModTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	c := mbvlModCross(mbvlModSub(p1, p0), mbvlModSub(p2, p0))
	l := mbvlModLen(c)
	if l <= mbvlModEps || !mbvlModIsFiniteFloat(l) {
		return [3]float64{0, 1, 0}, 0
	}
	return [3]float64{c[0] / l, c[1] / l, c[2] / l}, 0.5 * l
}

func mbvlModBarycentric(p, a, b, c [3]float64) (float64, float64, float64, bool) {
	v0 := mbvlModSub(b, a)
	v1 := mbvlModSub(c, a)
	v2 := mbvlModSub(p, a)
	d00 := mbvlModDot(v0, v0)
	d01 := mbvlModDot(v0, v1)
	d11 := mbvlModDot(v1, v1)
	d20 := mbvlModDot(v2, v0)
	d21 := mbvlModDot(v2, v1)
	denom := d00*d11 - d01*d01
	if math.Abs(denom) <= mbvlModEps {
		return 0, 0, 0, false
	}
	v := (d11*d20 - d01*d21) / denom
	w := (d00*d21 - d01*d20) / denom
	u := 1.0 - v - w
	if !mbvlModIsFiniteFloat(u) || !mbvlModIsFiniteFloat(v) || !mbvlModIsFiniteFloat(w) {
		return 0, 0, 0, false
	}
	return u, v, w, true
}

func mbvlModApplyWorldDeltaLocal(origLocal math3d.Vec3, deltaW [3]float64, invM3 math3d.Mat3, isIdent bool) math3d.Vec3 {
	dv := math3d.Vec3{X: float32(deltaW[0]), Y: float32(deltaW[1]), Z: float32(deltaW[2])}
	if !isIdent {
		dv = invM3.MulVec3(dv)
	}
	return math3d.Vec3{
		X: mbvlModCleanZero32(origLocal.X + dv.X),
		Y: mbvlModCleanZero32(origLocal.Y + dv.Y),
		Z: mbvlModCleanZero32(origLocal.Z + dv.Z),
	}
}

func mbvlModWorldNormalToLocal(n [3]float64, m3 math3d.Mat3, isIdent bool) math3d.Vec3 {
	v := math3d.Vec3{X: float32(n[0]), Y: float32(n[1]), Z: float32(n[2])}
	if !isIdent {
		v = m3.Transpose().MulVec3(v)
	}
	return mbvlModNormalizeVec3(v)
}

func mbvlModNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	x, y, z := float64(v.X), float64(v.Y), float64(v.Z)
	l := math.Sqrt(x*x + y*y + z*z)
	if l <= mbvlModEps || !mbvlModIsFiniteFloat(l) {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{
		X: mbvlModCleanZero32(float32(x / l)),
		Y: mbvlModCleanZero32(float32(y / l)),
		Z: mbvlModCleanZero32(float32(z / l)),
	}
}

func mbvlModClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func mbvlModIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mbvlModIsFiniteVec3(v math3d.Vec3) bool {
	return mbvlModIsFiniteFloat(float64(v.X)) &&
		mbvlModIsFiniteFloat(float64(v.Y)) &&
		mbvlModIsFiniteFloat(float64(v.Z))
}

func mbvlModCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mbvlModCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mbvlModCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mbvlModCleanZero64(v[0]),
		mbvlModCleanZero64(v[1]),
		mbvlModCleanZero64(v[2]),
	}
}

func mbvlModIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mbvlModWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshbevel-*.tmp")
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
