package authormeshdecimate

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	msbdModDefaultMode   = "loop"
	msbdModDefaultLevels = 1
	msbdModMinLevels     = 1
	msbdModMaxLevels     = 4
	msbdModWeldScale     = 1e5
	msbdModEps           = 1e-12
)

// MeshSubdivOptions configures SubdivMeshBuilt and SubdivMeshGLB.
type MeshSubdivOptions struct {
	// Mode selects the subdivision algorithm: "loop" (default) or "simple".
	Mode string
	// Levels is the number of subdivision iterations (1..4, default 1).
	// Each level multiplies triangle count by 4.
	Levels int
	// PinBoundaries locks open boundary vertex positions in "loop" mode so
	// terrain patches and open shells stay flush along their borders.
	PinBoundaries bool
	// RecomputeNormals recomputes smooth welded vertex normals after "loop"
	// subdivision (and fills missing normals in "simple" mode).
	RecomputeNormals bool
}

// DefaultMeshSubdivOptions returns the default subdivision surface options.
func DefaultMeshSubdivOptions() MeshSubdivOptions {
	return MeshSubdivOptions{
		Mode:             msbdModDefaultMode,
		Levels:           msbdModDefaultLevels,
		PinBoundaries:    false,
		RecomputeNormals: true,
	}
}

// ParseMeshSubdivMode validates and canonicalizes a meshsubdiv mode name.
func ParseMeshSubdivMode(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "loop":
		return "loop", nil
	case "simple":
		return "simple", nil
	default:
		return "", fmt.Errorf("unknown mode %q (want loop or simple)", s)
	}
}

// MeshSubdivReport summarizes a SubdivMeshBuilt or SubdivMeshGLB run.
type MeshSubdivReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	Levels              int        `json:"levels"`
	Mode                string     `json:"mode"`
	PinBoundaries       bool       `json:"pinBoundaries,omitempty"`
	RecomputeNormals    bool       `json:"recomputeNormals,omitempty"`
	VerticesBefore      int        `json:"verticesBefore"`
	VerticesAfter       int        `json:"verticesAfter"`
	TrianglesBefore     int        `json:"trianglesBefore"`
	TrianglesAfter      int        `json:"trianglesAfter"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

type msbdModPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type msbdModSpatialEdge struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type msbdModAttrEdge struct {
	A, B uint32 `json:"-" yaml:"-" xml:"-"`
}

type msbdModEdgeInfo struct {
	edge msbdModSpatialEdge
	opps []int
}

type msbdModMeshData struct {
	positions    []math3d.Vec3
	normals      []math3d.Vec3
	uvs          []math3d.Vec2
	uv2s         []math3d.Vec2
	colors       []core.Color
	linearColors []math3d.Vec4
	skinJoints   [][4]uint16
	skinWeights  []math3d.Vec4
	indices      []uint32
}

func msbdModNormalizeOptions(o *MeshSubdivOptions) error {
	mode, err := ParseMeshSubdivMode(o.Mode)
	if err != nil {
		return fmt.Errorf("meshsubdiv: %w", err)
	}
	o.Mode = mode
	if o.Levels < msbdModMinLevels || o.Levels > msbdModMaxLevels {
		return fmt.Errorf("meshsubdiv: levels must be in [%d, %d], got %d", msbdModMinLevels, msbdModMaxLevels, o.Levels)
	}
	return nil
}

// SubdivMeshBuilt applies Loop or Simple 1-to-4 subdivision to all visible
// drawable parts in b in place. Coincident vertices across UV or hard-edge
// splits share the same welded position key so seams remain watertight.
func SubdivMeshBuilt(b *scenemodel.Built, opts MeshSubdivOptions) (MeshSubdivReport, error) {
	if b == nil {
		return MeshSubdivReport{}, errors.New("meshsubdiv: nil built scene")
	}
	if err := msbdModNormalizeOptions(&opts); err != nil {
		return MeshSubdivReport{}, err
	}

	rep := MeshSubdivReport{
		Levels:           opts.Levels,
		Mode:             opts.Mode,
		PinBoundaries:    opts.PinBoundaries,
		RecomputeNormals: opts.RecomputeNormals,
	}

	ident := math3d.Mat4Identity()
	var bMin, bMax [3]float64
	hasBounds := false

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !msbdModNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}

			vBefore, tBefore, vAfter, tAfter := msbdModSubdivPart(p, opts)
			rep.PrimitivesProcessed++
			rep.VerticesBefore += vBefore
			rep.TrianglesBefore += tBefore
			rep.VerticesAfter += vAfter
			rep.TrianglesAfter += tAfter

			for _, pos := range p.Mesh.Positions {
				wp := pos
				if !isIdent {
					wp = wm.TransformPoint(pos)
				}
				if msbdModIsFiniteVec3(wp) {
					msbdModIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &bMin, &bMax, &hasBounds)
				}
			}

			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				msbdModSubdivMesh(&lod.Mesh, nil, lod.Skin, opts)
			}
		}
	}

	if hasBounds {
		rep.BoundsMin = msbdModCleanVec3_64(bMin)
		rep.BoundsMax = msbdModCleanVec3_64(bMax)
	}
	return rep, nil
}

// SubdivMeshGLB loads inPath, applies Loop or Simple subdivision, updates
// normals and bounds, and writes the resulting GLB atomically to outPath.
func SubdivMeshGLB(inPath, outPath string, opts MeshSubdivOptions) (MeshSubdivReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshSubdivReport{}, errors.New("meshsubdiv: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshSubdivReport{}, errors.New("meshsubdiv: output path is required")
	}
	if err := msbdModNormalizeOptions(&opts); err != nil {
		return MeshSubdivReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshSubdivReport{}, fmt.Errorf("meshsubdiv: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshSubdivReport{}, fmt.Errorf("meshsubdiv: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshSubdivReport{}, fmt.Errorf("meshsubdiv: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshSubdivReport{}, fmt.Errorf("meshsubdiv: load %s: %s", inPath, d.Message)
			}
		}
		return MeshSubdivReport{}, fmt.Errorf("meshsubdiv: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := SubdivMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshSubdivReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshSubdivReport{}, fmt.Errorf("meshsubdiv: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSubdivReport{}, fmt.Errorf("meshsubdiv: mkdir: %w", err)
	}
	if err := msbdModWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSubdivReport{}, fmt.Errorf("meshsubdiv: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func msbdModSubdivPart(p *scenemodel.Part, opts MeshSubdivOptions) (vBefore, tBefore, vAfter, tAfter int) {
	return msbdModSubdivMesh(&p.Mesh, &p.VertexColors, p.Skin, opts)
}

func msbdModSubdivMesh(m *render3d.Mesh, partVColors *[]math3d.Vec4, skin *scenemodel.PartSkin, opts MeshSubdivOptions) (vBefore, tBefore, vAfter, tAfter int) {
	origN := len(m.Positions)
	tris := msbdModExtractTriangles(m)
	vBefore = origN
	tBefore = len(tris)
	if origN == 0 || len(tris) == 0 {
		return vBefore, tBefore, origN, len(tris)
	}

	hadTangents := len(m.Tangents) == origN && len(m.Tangents) > 0
	hadNormals := len(m.Normals) == origN && len(m.Normals) > 0

	// Build working mesh data with explicit triangle indices.
	data := msbdModMeshData{
		positions: append([]math3d.Vec3(nil), m.Positions...),
		indices:   make([]uint32, 0, len(tris)*3),
	}
	for _, t := range tris {
		data.indices = append(data.indices, t[0], t[1], t[2])
	}
	if hadNormals {
		data.normals = append([]math3d.Vec3(nil), m.Normals...)
	}
	if len(m.UVs) == origN {
		data.uvs = append([]math3d.Vec2(nil), m.UVs...)
	}
	if len(m.UV2s) == origN {
		data.uv2s = append([]math3d.Vec2(nil), m.UV2s...)
	}
	if len(m.Colors) == origN {
		data.colors = append([]core.Color(nil), m.Colors...)
	}
	// Prefer Part.VertexColors when present; otherwise use Mesh.LinearColors.
	hasPartVC := partVColors != nil && len(*partVColors) == origN
	hasMeshLC := len(m.LinearColors) == origN
	if hasPartVC {
		data.linearColors = append([]math3d.Vec4(nil), (*partVColors)...)
	} else if hasMeshLC {
		data.linearColors = append([]math3d.Vec4(nil), m.LinearColors...)
	}
	if skin != nil && len(skin.Joints) == origN && len(skin.Weights) == origN {
		data.skinJoints = append([][4]uint16(nil), skin.Joints...)
		data.skinWeights = append([]math3d.Vec4(nil), skin.Weights...)
	}

	for range opts.Levels {
		if opts.Mode == "simple" {
			data = msbdModSubdivStepSimple(data)
		} else {
			data = msbdModSubdivStepLoop(data, opts.PinBoundaries)
		}
	}

	m.Positions = data.positions
	m.Indices = data.indices
	m.Normals = data.normals
	m.UVs = data.uvs
	m.UV2s = data.uv2s
	m.Colors = data.colors
	if len(data.linearColors) == len(data.positions) {
		m.LinearColors = data.linearColors
		if partVColors != nil && hasPartVC {
			*partVColors = data.linearColors
		}
	} else {
		m.LinearColors = nil
		if partVColors != nil && hasPartVC {
			*partVColors = nil
		}
	}
	if skin != nil && len(data.skinJoints) == len(data.positions) {
		skin.Joints = data.skinJoints
		skin.Weights = data.skinWeights
	}

	// Recompute normals for Loop mode when requested, or for Simple mode when input lacked normals.
	if opts.RecomputeNormals && (opts.Mode == "loop" || !hadNormals) {
		msbdModRecalcSmoothNormals(m)
	}
	if hadTangents {
		msbdModRefreshTangents(m)
	} else {
		m.Tangents = nil
	}

	return vBefore, tBefore, len(m.Positions), len(m.Indices) / 3
}

func msbdModSubdivStepSimple(in msbdModMeshData) msbdModMeshData {
	n := len(in.positions)
	triCount := len(in.indices) / 3
	spatialID, spatialPos := msbdModWeldPositions(in.positions)

	out := msbdModInitNextData(in, n, triCount)
	edgeMid := make(map[msbdModAttrEdge]uint32, triCount*3/2)

	getMid := func(va, vb uint32) uint32 {
		ek := msbdModMakeAttrEdge(va, vb)
		if idx, ok := edgeMid[ek]; ok {
			return idx
		}
		sa, sb := spatialID[va], spatialID[vb]
		pa, pb := spatialPos[sa], spatialPos[sb]
		pos := math3d.Vec3{
			X: msbdModCleanZero32(float32(0.5 * (pa[0] + pb[0]))),
			Y: msbdModCleanZero32(float32(0.5 * (pa[1] + pb[1]))),
			Z: msbdModCleanZero32(float32(0.5 * (pa[2] + pb[2]))),
		}
		idx := msbdModAppendMidpoint(&out, in, va, vb, pos)
		edgeMid[ek] = idx
		return idx
	}

	for t := range triCount {
		v0 := in.indices[t*3]
		v1 := in.indices[t*3+1]
		v2 := in.indices[t*3+2]
		m01 := getMid(v0, v1)
		m12 := getMid(v1, v2)
		m20 := getMid(v2, v0)
		out.indices = append(out.indices,
			v0, m01, m20,
			m01, v1, m12,
			m20, m12, v2,
			m01, m12, m20,
		)
	}
	return out
}

func msbdModSubdivStepLoop(in msbdModMeshData, pinBoundaries bool) msbdModMeshData {
	n := len(in.positions)
	triCount := len(in.indices) / 3
	spatialID, spatialPos := msbdModWeldPositions(in.positions)
	sCount := len(spatialPos)

	// Collect unique spatial edges in deterministic insertion order.
	edgeIndex := make(map[msbdModSpatialEdge]int, triCount*3/2)
	edges := make([]msbdModEdgeInfo, 0, triCount*3/2)

	addEdge := func(sa, sb, sOpp int) {
		if sa == sb {
			return
		}
		ek := msbdModMakeSpatialEdge(sa, sb)
		idx, ok := edgeIndex[ek]
		if !ok {
			idx = len(edges)
			edgeIndex[ek] = idx
			edges = append(edges, msbdModEdgeInfo{edge: ek})
		}
		edges[idx].opps = append(edges[idx].opps, sOpp)
	}

	for t := range triCount {
		s0 := spatialID[in.indices[t*3]]
		s1 := spatialID[in.indices[t*3+1]]
		s2 := spatialID[in.indices[t*3+2]]
		addEdge(s0, s1, s2)
		addEdge(s1, s2, s0)
		addEdge(s2, s0, s1)
	}

	// Build vertex neighborhoods and compute odd (edge) vertex positions.
	neighbors := make([][]int, sCount)
	boundaryNeighbors := make([][]int, sCount)
	isBoundary := make([]bool, sCount)
	edgePos := make([][3]float64, len(edges))

	for ei, info := range edges {
		a, b := info.edge.A, info.edge.B
		neighbors[a] = append(neighbors[a], b)
		neighbors[b] = append(neighbors[b], a)

		pa, pb := spatialPos[a], spatialPos[b]
		if len(info.opps) == 2 {
			pc, pd := spatialPos[info.opps[0]], spatialPos[info.opps[1]]
			edgePos[ei] = [3]float64{
				(3.0*(pa[0]+pb[0]) + (pc[0] + pd[0])) * 0.125,
				(3.0*(pa[1]+pb[1]) + (pc[1] + pd[1])) * 0.125,
				(3.0*(pa[2]+pb[2]) + (pc[2] + pd[2])) * 0.125,
			}
		} else {
			// Open boundary (len==1) or non-manifold crease (len>2): exact midpoint.
			edgePos[ei] = [3]float64{
				0.5 * (pa[0] + pb[0]),
				0.5 * (pa[1] + pb[1]),
				0.5 * (pa[2] + pb[2]),
			}
			if len(info.opps) == 1 {
				isBoundary[a] = true
				isBoundary[b] = true
				boundaryNeighbors[a] = append(boundaryNeighbors[a], b)
				boundaryNeighbors[b] = append(boundaryNeighbors[b], a)
			}
		}
	}

	// Compute even (original) vertex positions using Loop/Warren weights.
	newSpatialPos := make([][3]float64, sCount)
	for s := range sCount {
		p := spatialPos[s]
		if isBoundary[s] {
			if pinBoundaries || len(boundaryNeighbors[s]) != 2 {
				newSpatialPos[s] = p
			} else {
				b0 := spatialPos[boundaryNeighbors[s][0]]
				b1 := spatialPos[boundaryNeighbors[s][1]]
				newSpatialPos[s] = [3]float64{
					0.75*p[0] + 0.125*(b0[0]+b1[0]),
					0.75*p[1] + 0.125*(b0[1]+b1[1]),
					0.75*p[2] + 0.125*(b0[2]+b1[2]),
				}
			}
			continue
		}

		nb := neighbors[s]
		k := len(nb)
		if k < 3 {
			newSpatialPos[s] = p
			continue
		}
		var beta float64
		if k == 3 {
			beta = 3.0 / 16.0
		} else {
			beta = 3.0 / (8.0 * float64(k))
		}
		selfW := 1.0 - float64(k)*beta
		var sumX, sumY, sumZ float64
		for _, u := range nb {
			sumX += spatialPos[u][0]
			sumY += spatialPos[u][1]
			sumZ += spatialPos[u][2]
		}
		newSpatialPos[s] = [3]float64{
			selfW*p[0] + beta*sumX,
			selfW*p[1] + beta*sumY,
			selfW*p[2] + beta*sumZ,
		}
	}

	out := msbdModInitNextData(in, n, triCount)
	// Update original attribute vertex positions from welded newSpatialPos.
	for i := range n {
		np := newSpatialPos[spatialID[i]]
		out.positions[i] = math3d.Vec3{
			X: msbdModCleanZero32(float32(np[0])),
			Y: msbdModCleanZero32(float32(np[1])),
			Z: msbdModCleanZero32(float32(np[2])),
		}
	}

	edgeMid := make(map[msbdModAttrEdge]uint32, triCount*3/2)
	getMid := func(va, vb uint32) uint32 {
		ek := msbdModMakeAttrEdge(va, vb)
		if idx, ok := edgeMid[ek]; ok {
			return idx
		}
		sa, sb := spatialID[va], spatialID[vb]
		var mp [3]float64
		if sa == sb {
			mp = spatialPos[sa]
		} else if ei, ok := edgeIndex[msbdModMakeSpatialEdge(sa, sb)]; ok {
			mp = edgePos[ei]
		} else {
			pa, pb := spatialPos[sa], spatialPos[sb]
			mp = [3]float64{0.5 * (pa[0] + pb[0]), 0.5 * (pa[1] + pb[1]), 0.5 * (pa[2] + pb[2])}
		}
		pos := math3d.Vec3{
			X: msbdModCleanZero32(float32(mp[0])),
			Y: msbdModCleanZero32(float32(mp[1])),
			Z: msbdModCleanZero32(float32(mp[2])),
		}
		idx := msbdModAppendMidpoint(&out, in, va, vb, pos)
		edgeMid[ek] = idx
		return idx
	}

	for t := range triCount {
		v0 := in.indices[t*3]
		v1 := in.indices[t*3+1]
		v2 := in.indices[t*3+2]
		m01 := getMid(v0, v1)
		m12 := getMid(v1, v2)
		m20 := getMid(v2, v0)
		out.indices = append(out.indices,
			v0, m01, m20,
			m01, v1, m12,
			m20, m12, v2,
			m01, m12, m20,
		)
	}
	return out
}

func msbdModInitNextData(in msbdModMeshData, n, triCount int) msbdModMeshData {
	estVerts := n + triCount*3/2 + 8
	out := msbdModMeshData{
		positions: make([]math3d.Vec3, n, estVerts),
		indices:   make([]uint32, 0, triCount*12),
	}
	copy(out.positions, in.positions)
	if len(in.normals) == n {
		out.normals = make([]math3d.Vec3, n, estVerts)
		copy(out.normals, in.normals)
	}
	if len(in.uvs) == n {
		out.uvs = make([]math3d.Vec2, n, estVerts)
		copy(out.uvs, in.uvs)
	}
	if len(in.uv2s) == n {
		out.uv2s = make([]math3d.Vec2, n, estVerts)
		copy(out.uv2s, in.uv2s)
	}
	if len(in.colors) == n {
		out.colors = make([]core.Color, n, estVerts)
		copy(out.colors, in.colors)
	}
	if len(in.linearColors) == n {
		out.linearColors = make([]math3d.Vec4, n, estVerts)
		copy(out.linearColors, in.linearColors)
	}
	if len(in.skinJoints) == n && len(in.skinWeights) == n {
		out.skinJoints = make([][4]uint16, n, estVerts)
		copy(out.skinJoints, in.skinJoints)
		out.skinWeights = make([]math3d.Vec4, n, estVerts)
		copy(out.skinWeights, in.skinWeights)
	}
	return out
}

func msbdModAppendMidpoint(out *msbdModMeshData, in msbdModMeshData, va, vb uint32, pos math3d.Vec3) uint32 {
	idx := uint32(len(out.positions))
	out.positions = append(out.positions, pos)

	if len(out.normals) > 0 {
		na, nb := in.normals[va], in.normals[vb]
		nx := float64(na.X) + float64(nb.X)
		ny := float64(na.Y) + float64(nb.Y)
		nz := float64(na.Z) + float64(nb.Z)
		if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > msbdModEps {
			out.normals = append(out.normals, math3d.Vec3{
				X: msbdModCleanZero32(float32(nx / l)),
				Y: msbdModCleanZero32(float32(ny / l)),
				Z: msbdModCleanZero32(float32(nz / l)),
			})
		} else {
			out.normals = append(out.normals, na)
		}
	}
	if len(out.uvs) > 0 {
		ua, ub := in.uvs[va], in.uvs[vb]
		out.uvs = append(out.uvs, math3d.Vec2{
			X: msbdModCleanZero32(0.5 * (ua.X + ub.X)),
			Y: msbdModCleanZero32(0.5 * (ua.Y + ub.Y)),
		})
	}
	if len(out.uv2s) > 0 {
		ua, ub := in.uv2s[va], in.uv2s[vb]
		out.uv2s = append(out.uv2s, math3d.Vec2{
			X: msbdModCleanZero32(0.5 * (ua.X + ub.X)),
			Y: msbdModCleanZero32(0.5 * (ua.Y + ub.Y)),
		})
	}
	if len(out.colors) > 0 {
		ca, cb := uint32(in.colors[va]), uint32(in.colors[vb])
		r := (((ca >> 24) & 0xff) + ((cb >> 24) & 0xff) + 1) / 2
		g := (((ca >> 16) & 0xff) + ((cb >> 16) & 0xff) + 1) / 2
		b := (((ca >> 8) & 0xff) + ((cb >> 8) & 0xff) + 1) / 2
		a := ((ca & 0xff) + (cb & 0xff) + 1) / 2
		out.colors = append(out.colors, core.Color((r<<24)|(g<<16)|(b<<8)|a))
	}
	if len(out.linearColors) > 0 {
		ca, cb := in.linearColors[va], in.linearColors[vb]
		out.linearColors = append(out.linearColors, math3d.Vec4{
			X: msbdModCleanZero32(0.5 * (ca.X + cb.X)),
			Y: msbdModCleanZero32(0.5 * (ca.Y + cb.Y)),
			Z: msbdModCleanZero32(0.5 * (ca.Z + cb.Z)),
			W: msbdModCleanZero32(0.5 * (ca.W + cb.W)),
		})
	}
	if len(out.skinJoints) > 0 {
		j, w := msbdModBlendSkin(in.skinJoints[va], in.skinWeights[va], in.skinJoints[vb], in.skinWeights[vb])
		out.skinJoints = append(out.skinJoints, j)
		out.skinWeights = append(out.skinWeights, w)
	}
	return idx
}

func msbdModBlendSkin(ja [4]uint16, wa math3d.Vec4, jb [4]uint16, wb math3d.Vec4) ([4]uint16, math3d.Vec4) {
	type jw struct {
		joint  uint16
		weight float64
	}
	accum := make(map[uint16]float64, 8)
	waArr := [4]float32{wa.X, wa.Y, wa.Z, wa.W}
	wbArr := [4]float32{wb.X, wb.Y, wb.Z, wb.W}
	for i := range 4 {
		if waArr[i] > 0 {
			accum[ja[i]] += 0.5 * float64(waArr[i])
		}
		if wbArr[i] > 0 {
			accum[jb[i]] += 0.5 * float64(wbArr[i])
		}
	}
	list := make([]jw, 0, len(accum))
	for j, w := range accum {
		list = append(list, jw{joint: j, weight: w})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].weight != list[j].weight {
			return list[i].weight > list[j].weight
		}
		return list[i].joint < list[j].joint
	})
	if len(list) > 4 {
		list = list[:4]
	}
	var sum float64
	for _, item := range list {
		sum += item.weight
	}
	var outJ [4]uint16
	var outW [4]float32
	if sum > msbdModEps {
		for i, item := range list {
			outJ[i] = item.joint
			outW[i] = float32(item.weight / sum)
		}
	} else {
		outJ[0] = ja[0]
		outW[0] = 1
	}
	return outJ, math3d.Vec4{X: outW[0], Y: outW[1], Z: outW[2], W: outW[3]}
}

func msbdModWeldPositions(positions []math3d.Vec3) ([]int, [][3]float64) {
	n := len(positions)
	spatialID := make([]int, n)
	keyToSpatial := make(map[msbdModPosKey]int, n)
	var sums [][3]float64
	var counts []int

	for i, p := range positions {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		key := msbdModQuantizePos(x, y, z)
		sid, ok := keyToSpatial[key]
		if !ok {
			sid = len(sums)
			keyToSpatial[key] = sid
			sums = append(sums, [3]float64{x, y, z})
			counts = append(counts, 1)
		} else {
			sums[sid][0] += x
			sums[sid][1] += y
			sums[sid][2] += z
			counts[sid]++
		}
		spatialID[i] = sid
	}
	for s := range sums {
		if counts[s] > 1 {
			inv := 1.0 / float64(counts[s])
			sums[s][0] *= inv
			sums[s][1] *= inv
			sums[s][2] *= inv
		}
	}
	return spatialID, sums
}

func msbdModMakeSpatialEdge(a, b int) msbdModSpatialEdge {
	if a > b {
		a, b = b, a
	}
	return msbdModSpatialEdge{A: a, B: b}
}

func msbdModMakeAttrEdge(a, b uint32) msbdModAttrEdge {
	if a > b {
		a, b = b, a
	}
	return msbdModAttrEdge{A: a, B: b}
}

func msbdModNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func msbdModQuantizePos(x, y, z float64) msbdModPosKey {
	return msbdModPosKey{
		X: int64(math.Round(x * msbdModWeldScale)),
		Y: int64(math.Round(y * msbdModWeldScale)),
		Z: int64(math.Round(z * msbdModWeldScale)),
	}
}

func msbdModExtractTriangles(m *render3d.Mesh) [][3]uint32 {
	n := len(m.Positions)
	if len(m.Indices) >= 3 {
		tris := make([][3]uint32, 0, len(m.Indices)/3)
		for i := 0; i+2 < len(m.Indices); i += 3 {
			i0, i1, i2 := m.Indices[i], m.Indices[i+1], m.Indices[i+2]
			if int(i0) < n && int(i1) < n && int(i2) < n {
				tris = append(tris, [3]uint32{i0, i1, i2})
			}
		}
		return tris
	}
	tris := make([][3]uint32, 0, n/3)
	for i := 0; i+2 < n; i += 3 {
		tris = append(tris, [3]uint32{uint32(i), uint32(i + 1), uint32(i + 2)})
	}
	return tris
}

func msbdModTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := uy*vz - uz*vy
	cy := uz*vx - ux*vz
	cz := ux*vy - uy*vx
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= msbdModEps {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func msbdModCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= msbdModEps || lv <= msbdModEps {
		return 0
	}
	dot := (ux*vx + uy*vy + uz*vz) / (lu * lv)
	dot = max(-1.0, min(1.0, dot))
	return math.Acos(dot)
}

func msbdModRecalcSmoothNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	tris := msbdModExtractTriangles(m)
	if len(tris) == 0 {
		return
	}

	vertToSpatial, spatialPos := msbdModWeldPositions(m.Positions)
	sCount := len(spatialPos)

	acc := make([][3]float64, sCount)
	fallback := make([][3]float64, sCount)
	hasFallback := make([]bool, sCount)

	for _, tri := range tris {
		p0 := [3]float64{float64(m.Positions[tri[0]].X), float64(m.Positions[tri[0]].Y), float64(m.Positions[tri[0]].Z)}
		p1 := [3]float64{float64(m.Positions[tri[1]].X), float64(m.Positions[tri[1]].Y), float64(m.Positions[tri[1]].Z)}
		p2 := [3]float64{float64(m.Positions[tri[2]].X), float64(m.Positions[tri[2]].Y), float64(m.Positions[tri[2]].Z)}
		fn, area := msbdModTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			msbdModCornerAngle(p0, p1, p2),
			msbdModCornerAngle(p1, p2, p0),
			msbdModCornerAngle(p2, p0, p1),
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

	groupNorm := make([]math3d.Vec3, sCount)
	for s := range sCount {
		sx, sy, sz := acc[s][0], acc[s][1], acc[s][2]
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > msbdModEps {
			groupNorm[s] = math3d.Vec3{
				X: msbdModCleanZero32(float32(sx / l)),
				Y: msbdModCleanZero32(float32(sy / l)),
				Z: msbdModCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: msbdModCleanZero32(float32(fn[0])),
				Y: msbdModCleanZero32(float32(fn[1])),
				Z: msbdModCleanZero32(float32(fn[2])),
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

func msbdModRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
	m.Tangents = nil
}

func msbdModIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msbdModIsFiniteVec3(v math3d.Vec3) bool {
	return msbdModIsFiniteFloat(float64(v.X)) &&
		msbdModIsFiniteFloat(float64(v.Y)) &&
		msbdModIsFiniteFloat(float64(v.Z))
}

func msbdModCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func msbdModCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func msbdModCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		msbdModCleanZero64(v[0]),
		msbdModCleanZero64(v[1]),
		msbdModCleanZero64(v[2]),
	}
}

func msbdModIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func msbdModWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshsubdiv-*.tmp")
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
