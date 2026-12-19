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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	mwfrDefaultRadius = 0.02
	mwfrDefaultSides  = 6
	mwfrMinSides      = 3
	mwfrMaxSides      = 24
	mwfrWeldScale     = 1e5
	mwfrMinTriArea    = 1e-12
	mwfrMinEdgeLen    = 1e-7
	mwfrHubScale      = 1.15
	mwfrEps           = 1e-12
)

// MeshWireframeOptions configures WireframeMeshBuilt and WireframeMeshGLB.
type MeshWireframeOptions struct {
	// Radius is the strut cross-section radius in metres (> 0, default 0.02).
	Radius float64
	// Sides is the cross-section polygon side count per strut (3..24, default 6).
	Sides int
	// CreaseAngleDeg skips internal edges whose adjacent face normals differ by
	// less than CreaseAngleDeg degrees when > 0 (range 0..180, default 0).
	CreaseAngleDeg float64
	// BoundaryOnly emits struts only along open boundary edges (default false).
	BoundaryOnly bool
	// Replace replaces original mesh faces with the wireframe cage; false keeps
	// the original solid mesh overlaid with the wireframe struts (default true).
	Replace bool
	// Hubs places low-poly octahedral joint hubs at every active vertex so
	// mitered strut corners connect without gaps (default true).
	Hubs bool
}

// DefaultMeshWireframeOptions returns the default wireframe modifier options.
func DefaultMeshWireframeOptions() MeshWireframeOptions {
	return MeshWireframeOptions{
		Radius:         mwfrDefaultRadius,
		Sides:          mwfrDefaultSides,
		CreaseAngleDeg: 0,
		BoundaryOnly:   false,
		Replace:        true,
		Hubs:           true,
	}
}

// MeshWireframeReport summarizes a WireframeMeshBuilt or WireframeMeshGLB run.
type MeshWireframeReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	EdgesTotal          int        `json:"edgesTotal"`
	EdgesEmitted        int        `json:"edgesEmitted"`
	HubsEmitted         int        `json:"hubsEmitted"`
	TrianglesBefore     int        `json:"trianglesBefore"`
	TrianglesAfter      int        `json:"trianglesAfter"`
	Radius              float64    `json:"radius"`
	Sides               int        `json:"sides"`
	CreaseAngleDeg      float64    `json:"creaseAngleDeg,omitempty"`
	BoundaryOnly        bool       `json:"boundaryOnly,omitempty"`
	Replace             bool       `json:"replace"`
	Hubs                bool       `json:"hubs"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

func mwfrValidateOptions(o MeshWireframeOptions) error {
	if !mwfrIsFinite(o.Radius) || o.Radius <= 0 {
		return fmt.Errorf("meshwireframe: radius must be finite and > 0, got %v", o.Radius)
	}
	if o.Sides < mwfrMinSides || o.Sides > mwfrMaxSides {
		return fmt.Errorf("meshwireframe: sides must be in [%d, %d], got %d", mwfrMinSides, mwfrMaxSides, o.Sides)
	}
	if !mwfrIsFinite(o.CreaseAngleDeg) || o.CreaseAngleDeg < 0 || o.CreaseAngleDeg > 180 {
		return fmt.Errorf("meshwireframe: crease angle must be finite and in [0, 180], got %v", o.CreaseAngleDeg)
	}
	return nil
}

// WireframeMeshBuilt converts the edges of all visible drawable primitives in b
// into solid 3D polygonal struts and optional corner hub joints in place.
func WireframeMeshBuilt(b *scenemodel.Built, opts MeshWireframeOptions) (MeshWireframeReport, error) {
	if b == nil {
		return MeshWireframeReport{}, errors.New("meshwireframe: nil built scene")
	}
	if err := mwfrValidateOptions(opts); err != nil {
		return MeshWireframeReport{}, err
	}

	rep := MeshWireframeReport{
		Radius:         mwfrCleanZero64(opts.Radius),
		Sides:          opts.Sides,
		CreaseAngleDeg: mwfrCleanZero64(opts.CreaseAngleDeg),
		BoundaryOnly:   opts.BoundaryOnly,
		Replace:        opts.Replace,
		Hubs:           opts.Hubs,
	}

	var maxMeshID uint32
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			if d.Parts[pi].MeshID > maxMeshID {
				maxMeshID = d.Parts[pi].MeshID
			}
		}
	}

	ident := math3d.Mat4Identity()
	var finalMin, finalMax [3]float64
	hasFinalBounds := false
	addedPart := false

	for _, d := range b.Drawables {
		if d == nil || len(d.Parts) == 0 {
			continue
		}
		if d.Node != nil && !mwfrNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}

		origCount := len(d.Parts)
		if opts.Replace {
			kept := make([]scenemodel.Part, 0, origCount)
			for pi := range origCount {
				p := d.Parts[pi]
				if len(p.Mesh.Positions) == 0 {
					continue
				}
				rep.PrimitivesProcessed++
				wireMesh, stats := mwfrBuildPartWireframe(&p.Mesh, opts)
				rep.EdgesTotal += stats.edgesTotal
				rep.EdgesEmitted += stats.edgesEmitted
				rep.HubsEmitted += stats.hubsEmitted
				rep.TrianglesBefore += stats.trianglesBefore

				if targets := d.MorphTargets(pi); len(targets) > 0 {
					_ = d.SetMorphTargets(pi, nil)
				}
				if len(wireMesh.Positions) > 0 {
					p.Mesh = wireMesh
					p.LODs = nil
					kept = append(kept, p)
				}
			}
			d.Parts = kept
		} else {
			extras := make([]scenemodel.Part, 0, origCount)
			for pi := range origCount {
				p := &d.Parts[pi]
				if len(p.Mesh.Positions) == 0 {
					continue
				}
				rep.PrimitivesProcessed++
				wireMesh, stats := mwfrBuildPartWireframe(&p.Mesh, opts)
				rep.EdgesTotal += stats.edgesTotal
				rep.EdgesEmitted += stats.edgesEmitted
				rep.HubsEmitted += stats.hubsEmitted
				rep.TrianglesBefore += stats.trianglesBefore

				if len(wireMesh.Positions) > 0 {
					maxMeshID++
					extras = append(extras, scenemodel.Part{
						Mesh:       wireMesh,
						MeshID:     maxMeshID,
						MaterialID: p.MaterialID,
						Material:   p.Material,
					})
					addedPart = true
				}
			}
			if len(extras) > 0 {
				d.Parts = append(d.Parts, extras...)
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			rep.TrianglesAfter += mwfrTriCount(&p.Mesh)
			mwfrAccumulateBounds(p.Mesh.Positions, wm, isIdent, &finalMin, &finalMax, &hasFinalBounds)
		}
	}

	if addedPart && int(maxMeshID)+1 > b.Meshes {
		b.Meshes = int(maxMeshID) + 1
	}

	if hasFinalBounds {
		rep.BoundsMin = mwfrCleanVec3_64(finalMin)
		rep.BoundsMax = mwfrCleanVec3_64(finalMax)
	}
	return rep, nil
}

// WireframeMeshGLB loads inPath, converts its mesh edges into 3D polygonal
// struts and optional corner hubs, updates bounds while preserving materials,
// and writes the resulting deterministic GLB atomically to outPath.
func WireframeMeshGLB(inPath, outPath string, opts MeshWireframeOptions) (MeshWireframeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshWireframeReport{}, errors.New("meshwireframe: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshWireframeReport{}, errors.New("meshwireframe: output path is required")
	}
	if err := mwfrValidateOptions(opts); err != nil {
		return MeshWireframeReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshWireframeReport{}, fmt.Errorf("meshwireframe: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshWireframeReport{}, fmt.Errorf("meshwireframe: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshWireframeReport{}, fmt.Errorf("meshwireframe: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshWireframeReport{}, fmt.Errorf("meshwireframe: load %s: %s", inPath, d.Message)
			}
		}
		return MeshWireframeReport{}, fmt.Errorf("meshwireframe: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := WireframeMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshWireframeReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshWireframeReport{}, fmt.Errorf("meshwireframe: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshWireframeReport{}, fmt.Errorf("meshwireframe: mkdir: %w", err)
	}
	if err := mwfrWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshWireframeReport{}, fmt.Errorf("meshwireframe: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Edge extraction, filtering, and tube/hub builders ---

type mwfrPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mwfrEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type mwfrEdgeRecord struct {
	key     mwfrEdgeKey
	normals [][3]float64
}

type mwfrPartStats struct {
	edgesTotal      int
	edgesEmitted    int
	hubsEmitted     int
	trianglesBefore int
}

type mwfrMeshBuilder struct {
	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	indices   []uint32
}

func (mb *mwfrMeshBuilder) AddVertex(pos, nrm [3]float64, uv [2]float64) uint32 {
	idx := uint32(len(mb.positions))
	mb.positions = append(mb.positions, math3d.Vec3{
		X: mwfrCleanZero32(float32(pos[0])),
		Y: mwfrCleanZero32(float32(pos[1])),
		Z: mwfrCleanZero32(float32(pos[2])),
	})
	mb.normals = append(mb.normals, math3d.Vec3{
		X: mwfrCleanZero32(float32(nrm[0])),
		Y: mwfrCleanZero32(float32(nrm[1])),
		Z: mwfrCleanZero32(float32(nrm[2])),
	})
	mb.uvs = append(mb.uvs, math3d.Vec2{
		X: mwfrCleanZero32(float32(uv[0])),
		Y: mwfrCleanZero32(float32(uv[1])),
	})
	return idx
}

func (mb *mwfrMeshBuilder) AddTri(i0, i1, i2 uint32) {
	mb.indices = append(mb.indices, i0, i1, i2)
}

func (mb *mwfrMeshBuilder) build() render3d.Mesh {
	return render3d.Mesh{
		Positions: mb.positions,
		Normals:   mb.normals,
		UVs:       mb.uvs,
		Indices:   mb.indices,
	}
}

func mwfrBuildPartWireframe(src *render3d.Mesh, opts MeshWireframeOptions) (render3d.Mesh, mwfrPartStats) {
	tris := mwfrExtractTriangles(src)
	stats := mwfrPartStats{
		trianglesBefore: len(tris),
	}
	if len(tris) == 0 {
		return render3d.Mesh{}, stats
	}

	// Weld coincident vertex positions at 1e-5 tolerance.
	keyToID := make(map[mwfrPosKey]int, len(src.Positions))
	vertToWelded := make([]int, len(src.Positions))
	var posSum [][3]float64
	var posCnt []int

	for i, p := range src.Positions {
		px, py, pz := float64(p.X), float64(p.Y), float64(p.Z)
		key := mwfrQuantizePos(px, py, pz)
		wid, ok := keyToID[key]
		if !ok {
			wid = len(posSum)
			keyToID[key] = wid
			posSum = append(posSum, [3]float64{px, py, pz})
			posCnt = append(posCnt, 1)
		} else {
			posSum[wid][0] += px
			posSum[wid][1] += py
			posSum[wid][2] += pz
			posCnt[wid]++
		}
		vertToWelded[i] = wid
	}

	weldedPos := make([][3]float64, len(posSum))
	for i := range posSum {
		inv := 1.0 / float64(posCnt[i])
		weldedPos[i] = [3]float64{posSum[i][0] * inv, posSum[i][1] * inv, posSum[i][2] * inv}
	}

	// Collect unique edges and adjacent face normals.
	edgeMap := make(map[mwfrEdgeKey]*mwfrEdgeRecord, len(tris)*2)
	for _, tri := range tris {
		v0 := vertToWelded[tri[0]]
		v1 := vertToWelded[tri[1]]
		v2 := vertToWelded[tri[2]]
		if v0 == v1 || v1 == v2 || v2 == v0 {
			continue
		}
		fn, area := mwfrTriangleNormalArea(weldedPos[v0], weldedPos[v1], weldedPos[v2])
		if area <= mwfrMinTriArea {
			continue
		}
		pairs := [3][2]int{{v0, v1}, {v1, v2}, {v2, v0}}
		for _, pair := range pairs {
			a, b := pair[0], pair[1]
			if a > b {
				a, b = b, a
			}
			ek := mwfrEdgeKey{A: a, B: b}
			rec, ok := edgeMap[ek]
			if !ok {
				rec = &mwfrEdgeRecord{key: ek}
				edgeMap[ek] = rec
			}
			rec.normals = append(rec.normals, fn)
		}
	}

	edges := make([]*mwfrEdgeRecord, 0, len(edgeMap))
	for _, rec := range edgeMap {
		edges = append(edges, rec)
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].key.A != edges[j].key.A {
			return edges[i].key.A < edges[j].key.A
		}
		return edges[i].key.B < edges[j].key.B
	})

	stats.edgesTotal = len(edges)
	if len(edges) == 0 {
		return render3d.Mesh{}, stats
	}

	// Filter surviving edges.
	surviving := make([]mwfrEdgeKey, 0, len(edges))
	for _, rec := range edges {
		if opts.BoundaryOnly {
			if len(rec.normals) != 1 {
				continue
			}
		} else if opts.CreaseAngleDeg > 0 && len(rec.normals) >= 2 {
			if mwfrMaxDihedralDeg(rec.normals) < opts.CreaseAngleDeg {
				continue
			}
		}
		pA := weldedPos[rec.key.A]
		pB := weldedPos[rec.key.B]
		if mwfrDist(pA, pB) <= mwfrMinEdgeLen {
			continue
		}
		surviving = append(surviving, rec.key)
	}

	if len(surviving) == 0 {
		return render3d.Mesh{}, stats
	}

	activeVerts := make(map[int]struct{}, len(surviving))
	var mb mwfrMeshBuilder

	for _, ek := range surviving {
		mwfrEmitStrut(&mb, weldedPos[ek.A], weldedPos[ek.B], opts.Radius, opts.Sides)
		stats.edgesEmitted++
		activeVerts[ek.A] = struct{}{}
		activeVerts[ek.B] = struct{}{}
	}

	if opts.Hubs && len(activeVerts) > 0 {
		hubIDs := make([]int, 0, len(activeVerts))
		for vid := range activeVerts {
			hubIDs = append(hubIDs, vid)
		}
		sort.Ints(hubIDs)
		hubRadius := opts.Radius * mwfrHubScale
		for _, vid := range hubIDs {
			mwfrEmitOctaHub(&mb, weldedPos[vid], hubRadius)
			stats.hubsEmitted++
		}
	}

	return mb.build(), stats
}

// mwfrEmitStrut emits a closed, outward-facing polygonal tube from pA to pB
// with smooth radial side normals, flat end-cap normals, and clean UVs.
func mwfrEmitStrut(mb *mwfrMeshBuilder, pA, pB [3]float64, radius float64, sides int) {
	dx, dy, dz := pB[0]-pA[0], pB[1]-pA[1], pB[2]-pA[2]
	edgeLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if edgeLen <= mwfrMinEdgeLen {
		return
	}
	w := [3]float64{dx / edgeLen, dy / edgeLen, dz / edgeLen}

	// Deterministic right-handed orthonormal basis (u, v, w) with u x v = w.
	ref := [3]float64{0, 1, 0}
	if math.Abs(w[1]) >= 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	u := mwfrNormalize(mwfrCross(ref, w))
	v := mwfrCross(w, u)

	ringRad := make([][3]float64, sides+1)
	ringA := make([][3]float64, sides+1)
	ringB := make([][3]float64, sides+1)
	ringCos := make([]float64, sides+1)
	ringSin := make([]float64, sides+1)

	for k := range sides + 1 {
		angle := 2.0 * math.Pi * float64(k%sides) / float64(sides)
		c := math.Cos(angle)
		s := math.Sin(angle)
		rad := [3]float64{
			c*u[0] + s*v[0],
			c*u[1] + s*v[1],
			c*u[2] + s*v[2],
		}
		ringCos[k] = c
		ringSin[k] = s
		ringRad[k] = rad
		ringA[k] = [3]float64{
			pA[0] + radius*rad[0],
			pA[1] + radius*rad[1],
			pA[2] + radius*rad[2],
		}
		ringB[k] = [3]float64{
			pB[0] + radius*rad[0],
			pB[1] + radius*rad[1],
			pB[2] + radius*rad[2],
		}
	}

	// Side wall vertices (two rings of sides+1 vertices for clean UV seam).
	baseA := make([]uint32, sides+1)
	baseB := make([]uint32, sides+1)
	invSides := 1.0 / float64(sides)
	for k := range sides + 1 {
		uCoord := float64(k) * invSides
		baseA[k] = mb.AddVertex(ringA[k], ringRad[k], [2]float64{uCoord, 0})
		baseB[k] = mb.AddVertex(ringB[k], ringRad[k], [2]float64{uCoord, edgeLen})
	}
	for k := range sides {
		a0, a1 := baseA[k], baseA[k+1]
		b0, b1 := baseB[k], baseB[k+1]
		mb.AddTri(a0, a1, b1)
		mb.AddTri(a0, b1, b0)
	}

	// Start cap at pA (outward normal -w).
	negW := [3]float64{-w[0], -w[1], -w[2]}
	centerA := mb.AddVertex(pA, negW, [2]float64{0.5, 0.5})
	capA := make([]uint32, sides)
	for k := range sides {
		capA[k] = mb.AddVertex(ringA[k], negW, [2]float64{0.5 + 0.5*ringCos[k], 0.5 + 0.5*ringSin[k]})
	}
	for k := range sides {
		kn := (k + 1) % sides
		mb.AddTri(centerA, capA[kn], capA[k])
	}

	// End cap at pB (outward normal +w).
	centerB := mb.AddVertex(pB, w, [2]float64{0.5, 0.5})
	capB := make([]uint32, sides)
	for k := range sides {
		capB[k] = mb.AddVertex(ringB[k], w, [2]float64{0.5 + 0.5*ringCos[k], 0.5 + 0.5*ringSin[k]})
	}
	for k := range sides {
		kn := (k + 1) % sides
		mb.AddTri(centerB, capB[k], capB[kn])
	}
}

// mwfrEmitOctaHub emits a closed, outward-facing octahedral joint hub centered at c.
func mwfrEmitOctaHub(mb *mwfrMeshBuilder, c [3]float64, radius float64) {
	dirs := [6][3]float64{
		{1, 0, 0},  // 0: +X
		{-1, 0, 0}, // 1: -X
		{0, 1, 0},  // 2: +Y
		{0, -1, 0}, // 3: -Y
		{0, 0, 1},  // 4: +Z
		{0, 0, -1}, // 5: -Z
	}
	uvs := [6][2]float64{
		{0.75, 0.5},
		{0.25, 0.5},
		{0.5, 1.0},
		{0.5, 0.0},
		{0.5, 0.5},
		{0.0, 0.5},
	}
	var idx [6]uint32
	for i := range 6 {
		d := dirs[i]
		p := [3]float64{c[0] + radius*d[0], c[1] + radius*d[1], c[2] + radius*d[2]}
		idx[i] = mb.AddVertex(p, d, uvs[i])
	}

	// Upper hemisphere (+Y = 2).
	mb.AddTri(idx[2], idx[4], idx[0]) // (+Y, +Z, +X)
	mb.AddTri(idx[2], idx[0], idx[5]) // (+Y, +X, -Z)
	mb.AddTri(idx[2], idx[5], idx[1]) // (+Y, -Z, -X)
	mb.AddTri(idx[2], idx[1], idx[4]) // (+Y, -X, +Z)

	// Lower hemisphere (-Y = 3).
	mb.AddTri(idx[3], idx[0], idx[4]) // (-Y, +X, +Z)
	mb.AddTri(idx[3], idx[5], idx[0]) // (-Y, -Z, +X)
	mb.AddTri(idx[3], idx[1], idx[5]) // (-Y, -X, -Z)
	mb.AddTri(idx[3], idx[4], idx[1]) // (-Y, +Z, -X)
}

// --- Math, topology, and I/O helpers ---

func mwfrNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mwfrQuantizePos(x, y, z float64) mwfrPosKey {
	return mwfrPosKey{
		X: int64(math.Round(x * mwfrWeldScale)),
		Y: int64(math.Round(y * mwfrWeldScale)),
		Z: int64(math.Round(z * mwfrWeldScale)),
	}
}

func mwfrExtractTriangles(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	if len(m.Indices) >= 3 {
		tris := make([][3]int, 0, len(m.Indices)/3)
		for i := 0; i+2 < len(m.Indices); i += 3 {
			i0, i1, i2 := int(m.Indices[i]), int(m.Indices[i+1]), int(m.Indices[i+2])
			if i0 >= 0 && i0 < n && i1 >= 0 && i1 < n && i2 >= 0 && i2 < n {
				tris = append(tris, [3]int{i0, i1, i2})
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

func mwfrTriCount(m *render3d.Mesh) int {
	if len(m.Indices) >= 3 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func mwfrTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mwfrEps || !mwfrIsFinite(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mwfrMaxDihedralDeg(normals [][3]float64) float64 {
	maxDeg := 0.0
	for i := range len(normals) {
		for j := i + 1; j < len(normals); j++ {
			dot := normals[i][0]*normals[j][0] + normals[i][1]*normals[j][1] + normals[i][2]*normals[j][2]
			if dot < -1 {
				dot = -1
			} else if dot > 1 {
				dot = 1
			}
			deg := math.Acos(dot) * 180.0 / math.Pi
			if deg > maxDeg {
				maxDeg = deg
			}
		}
	}
	return maxDeg
}

func mwfrCross(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mwfrNormalize(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= mwfrEps {
		return [3]float64{1, 0, 0}
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}
}

func mwfrDist(a, b [3]float64) float64 {
	dx, dy, dz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func mwfrAccumulateBounds(positions []math3d.Vec3, wm math3d.Mat4, isIdent bool, bMin, bMax *[3]float64, hasBounds *bool) {
	for _, pos := range positions {
		wp := pos
		if !isIdent {
			wp = wm.TransformPoint(pos)
		}
		x, y, z := float64(wp.X), float64(wp.Y), float64(wp.Z)
		if !mwfrIsFinite(x) || !mwfrIsFinite(y) || !mwfrIsFinite(z) {
			continue
		}
		p := [3]float64{x, y, z}
		if !*hasBounds {
			*bMin = p
			*bMax = p
			*hasBounds = true
			continue
		}
		bMin[0] = min(bMin[0], p[0])
		bMin[1] = min(bMin[1], p[1])
		bMin[2] = min(bMin[2], p[2])
		bMax[0] = max(bMax[0], p[0])
		bMax[1] = max(bMax[1], p[1])
		bMax[2] = max(bMax[2], p[2])
	}
}

func mwfrIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mwfrCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mwfrCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mwfrCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mwfrCleanZero64(v[0]),
		mwfrCleanZero64(v[1]),
		mwfrCleanZero64(v[2]),
	}
}

func mwfrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshwireframe-*.tmp")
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
