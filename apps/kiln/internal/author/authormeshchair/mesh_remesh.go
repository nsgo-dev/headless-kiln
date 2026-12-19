package authormeshchair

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
	mrmshDefaultTargetEdge      = 0.0
	mrmshDefaultIterations      = 3
	mrmshMinIterations          = 1
	mrmshMaxIterations          = 12
	mrmshDefaultSmooth          = 0.25
	mrmshMinSmooth              = 0.0
	mrmshMaxSmooth              = 0.8
	mrmshDefaultMaxTriangles    = 50000
	mrmshMinMaxTriangles        = 100
	mrmshMaxMaxTriangles        = 250000
	mrmshSplitRatio             = 4.0 / 3.0
	mrmshCollapseRatio          = 4.0 / 5.0
	mrmshFlipCreaseCosThreshold = 0.7
	mrmshNormalFlipDotThreshold = 0.2
	mrmshWeldScale              = 1e5
	mrmshEps                    = 1e-12
)

// MeshRemeshOptions configures RemeshMeshBuilt and RemeshMeshGLB.
type MeshRemeshOptions struct {
	// TargetEdge is the desired edge length in meters (>= 0).
	// When 0, automatically uses 0.5 * meanEdgeLength of the input mesh.
	TargetEdge float64
	// Iterations is the number of split-collapse-flip-relax passes (1..12, default 3).
	Iterations int
	// Smooth is the tangential Laplacian relaxation weight per pass (0.0..0.8, default 0.25).
	Smooth float64
	// PreserveBorders locks open boundary vertices during collapse and smoothing
	// so borders remain geometrically exact (default true).
	PreserveBorders bool
	// MaxTriangles caps the triangle count during splitting (100..250000, default 50000).
	MaxTriangles int
	// RecomputeNormals recomputes smooth area-and-angle-weighted vertex normals
	// after remeshing (default true).
	RecomputeNormals bool
}

// DefaultMeshRemeshOptions returns the default isotropic remeshing options.
func DefaultMeshRemeshOptions() MeshRemeshOptions {
	return MeshRemeshOptions{
		TargetEdge:       mrmshDefaultTargetEdge,
		Iterations:       mrmshDefaultIterations,
		Smooth:           mrmshDefaultSmooth,
		PreserveBorders:  true,
		MaxTriangles:     mrmshDefaultMaxTriangles,
		RecomputeNormals: true,
	}
}

// MeshRemeshReport summarizes a RemeshMeshBuilt or RemeshMeshGLB run.
type MeshRemeshReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	TargetEdge          float64    `json:"targetEdge"`
	Iterations          int        `json:"iterations"`
	Smooth              float64    `json:"smooth"`
	PreserveBorders     bool       `json:"preserveBorders"`
	MaxTriangles        int        `json:"maxTriangles"`
	RecomputeNormals    bool       `json:"recomputeNormals"`
	VerticesBefore      int        `json:"verticesBefore"`
	VerticesAfter       int        `json:"verticesAfter"`
	TrianglesBefore     int        `json:"trianglesBefore"`
	TrianglesAfter      int        `json:"trianglesAfter"`
	EdgesSplit          int        `json:"edgesSplit"`
	EdgesCollapsed      int        `json:"edgesCollapsed"`
	EdgesFlipped        int        `json:"edgesFlipped"`
	MeanEdgeBefore      float64    `json:"meanEdgeBefore"`
	MeanEdgeAfter       float64    `json:"meanEdgeAfter"`
	MaxEdgeAfter        float64    `json:"maxEdgeAfter"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

type mrmshPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mrmshEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type mrmshEdgeCandidate struct {
	key    mrmshEdgeKey
	length float64
}

type mrmshVert struct {
	pos         [3]float64
	normal      math3d.Vec3
	uv          math3d.Vec2
	uv2         math3d.Vec2
	color       core.Color
	linearColor math3d.Vec4
	skinJoints  [4]uint16
	skinWeights math3d.Vec4
	alive       bool
}

type mrmshTri struct {
	v     [3]int
	alive bool
}

type mrmshMesh struct {
	verts          []mrmshVert
	tris           []mrmshTri
	activeTris     int
	hasNormal      bool
	hasUV          bool
	hasUV2         bool
	hasColor       bool
	hasLinearColor bool
	hasSkin        bool
}

type mrmshPartStats struct {
	vBefore        int
	tBefore        int
	vAfter         int
	tAfter         int
	edgesSplit     int
	edgesCollapsed int
	edgesFlipped   int
	edgeSumBefore  float64
	edgeCntBefore  int
	edgeSumAfter   float64
	edgeCntAfter   int
	maxEdgeAfter   float64
}

func mrmshNormalizeOptions(o *MeshRemeshOptions) error {
	if !mrmshIsFiniteFloat(o.TargetEdge) || o.TargetEdge < 0 {
		return fmt.Errorf("meshremesh: target-edge must be finite and >= 0, got %v", o.TargetEdge)
	}
	if o.Iterations < mrmshMinIterations || o.Iterations > mrmshMaxIterations {
		return fmt.Errorf("meshremesh: iterations must be in [%d, %d], got %d", mrmshMinIterations, mrmshMaxIterations, o.Iterations)
	}
	if !mrmshIsFiniteFloat(o.Smooth) || o.Smooth < mrmshMinSmooth || o.Smooth > mrmshMaxSmooth {
		return fmt.Errorf("meshremesh: smooth must be in [%g, %g], got %v", mrmshMinSmooth, mrmshMaxSmooth, o.Smooth)
	}
	if o.MaxTriangles < mrmshMinMaxTriangles || o.MaxTriangles > mrmshMaxMaxTriangles {
		return fmt.Errorf("meshremesh: max-triangles must be in [%d, %d], got %d", mrmshMinMaxTriangles, mrmshMaxMaxTriangles, o.MaxTriangles)
	}
	return nil
}

// RemeshMeshBuilt applies uniform isotropic edge-length remeshing (Botsch &
// Kobbelt split/collapse/flip/tangential-relax passes) to all visible drawable
// parts in b in place.
func RemeshMeshBuilt(b *scenemodel.Built, opts MeshRemeshOptions) (MeshRemeshReport, error) {
	if b == nil {
		return MeshRemeshReport{}, errors.New("meshremesh: nil built scene")
	}
	if err := mrmshNormalizeOptions(&opts); err != nil {
		return MeshRemeshReport{}, err
	}

	// First pass: measure global mean edge length so automatic TargetEdge=0
	// is consistent across all visible parts.
	var totalEdgeSumBefore float64
	var totalEdgeCntBefore int
	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !mrmshNodeVisible(d.Node)) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			wm := mrmshBuildWorkingMesh(&p.Mesh, &p.VertexColors, p.Skin)
			sum, cnt, _ := wm.edgeStats()
			totalEdgeSumBefore += sum
			totalEdgeCntBefore += cnt
		}
	}

	meanEdgeBefore := 0.0
	if totalEdgeCntBefore > 0 {
		meanEdgeBefore = totalEdgeSumBefore / float64(totalEdgeCntBefore)
	}
	targetEdge := opts.TargetEdge
	if targetEdge == 0 && meanEdgeBefore > mrmshEps {
		targetEdge = 0.5 * meanEdgeBefore
	}

	rep := MeshRemeshReport{
		TargetEdge:       mrmshCleanZero64(targetEdge),
		Iterations:       opts.Iterations,
		Smooth:           mrmshCleanZero64(opts.Smooth),
		PreserveBorders:  opts.PreserveBorders,
		MaxTriangles:     opts.MaxTriangles,
		RecomputeNormals: opts.RecomputeNormals,
		MeanEdgeBefore:   mrmshCleanZero64(meanEdgeBefore),
	}

	ident := math3d.Mat4Identity()
	var bMin, bMax [3]float64
	hasBounds := false
	var totalEdgeSumAfter float64
	var totalEdgeCntAfter int
	var maxEdgeAfter float64

	remainingBudget := opts.MaxTriangles

	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !mrmshNodeVisible(d.Node)) {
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

			partBudget := max(remainingBudget, 0)
			st := mrmshRemeshMesh(&p.Mesh, &p.VertexColors, p.Skin, targetEdge, opts, partBudget)
			rep.PrimitivesProcessed++
			rep.VerticesBefore += st.vBefore
			rep.TrianglesBefore += st.tBefore
			rep.VerticesAfter += st.vAfter
			rep.TrianglesAfter += st.tAfter
			rep.EdgesSplit += st.edgesSplit
			rep.EdgesCollapsed += st.edgesCollapsed
			rep.EdgesFlipped += st.edgesFlipped
			totalEdgeSumAfter += st.edgeSumAfter
			totalEdgeCntAfter += st.edgeCntAfter
			if st.maxEdgeAfter > maxEdgeAfter {
				maxEdgeAfter = st.maxEdgeAfter
			}
			remainingBudget -= st.tAfter

			for _, pos := range p.Mesh.Positions {
				wp := pos
				if !isIdent {
					wp = wm.TransformPoint(pos)
				}
				if mrmshIsFiniteVec3(wp) {
					mrmshIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &bMin, &bMax, &hasBounds)
				}
			}

			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				mrmshRemeshMesh(&lod.Mesh, nil, lod.Skin, targetEdge, opts, opts.MaxTriangles)
			}
		}
	}

	if totalEdgeCntAfter > 0 {
		rep.MeanEdgeAfter = mrmshCleanZero64(totalEdgeSumAfter / float64(totalEdgeCntAfter))
	}
	rep.MaxEdgeAfter = mrmshCleanZero64(maxEdgeAfter)
	if hasBounds {
		rep.BoundsMin = mrmshCleanVec3_64(bMin)
		rep.BoundsMax = mrmshCleanVec3_64(bMax)
	}
	return rep, nil
}

// RemeshMeshGLB loads inPath, applies uniform isotropic remeshing, updates
// normals and bounds, and writes the resulting GLB atomically to outPath.
func RemeshMeshGLB(inPath, outPath string, opts MeshRemeshOptions) (MeshRemeshReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshRemeshReport{}, errors.New("meshremesh: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshRemeshReport{}, errors.New("meshremesh: output path is required")
	}
	if err := mrmshNormalizeOptions(&opts); err != nil {
		return MeshRemeshReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshRemeshReport{}, fmt.Errorf("meshremesh: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshRemeshReport{}, fmt.Errorf("meshremesh: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshRemeshReport{}, fmt.Errorf("meshremesh: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshRemeshReport{}, fmt.Errorf("meshremesh: load %s: %s", inPath, d.Message)
			}
		}
		return MeshRemeshReport{}, fmt.Errorf("meshremesh: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := RemeshMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshRemeshReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshRemeshReport{}, fmt.Errorf("meshremesh: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshRemeshReport{}, fmt.Errorf("meshremesh: mkdir: %w", err)
	}
	if err := mrmshWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshRemeshReport{}, fmt.Errorf("meshremesh: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mrmshRemeshMesh(m *render3d.Mesh, partVColors *[]math3d.Vec4, skin *scenemodel.PartSkin, targetEdge float64, opts MeshRemeshOptions, maxTris int) mrmshPartStats {
	origN := len(m.Positions)
	origTris := mrmshExtractTriangles(m)
	st := mrmshPartStats{
		vBefore: origN,
		tBefore: len(origTris),
	}
	if origN == 0 || len(origTris) == 0 {
		st.vAfter = origN
		st.tAfter = len(origTris)
		return st
	}

	hadTangents := len(m.Tangents) == origN && len(m.Tangents) > 0
	hasPartVC := partVColors != nil && len(*partVColors) == origN

	wm := mrmshBuildWorkingMesh(m, partVColors, skin)
	st.edgeSumBefore, st.edgeCntBefore, _ = wm.edgeStats()

	if targetEdge > mrmshEps && wm.activeTris > 0 {
		highLen := mrmshSplitRatio * targetEdge
		lowLen := mrmshCollapseRatio * targetEdge
		for range opts.Iterations {
			st.edgesSplit += wm.splitLongEdges(highLen, maxTris)
			st.edgesCollapsed += wm.collapseShortEdges(lowLen, highLen, opts.PreserveBorders)
			st.edgesFlipped += wm.flipValenceEdges(highLen)
			if opts.Smooth > 0 {
				wm.tangentialSmooth(opts.Smooth, opts.PreserveBorders)
			}
		}
	}

	st.edgeSumAfter, st.edgeCntAfter, st.maxEdgeAfter = wm.edgeStats()
	wm.writeToRenderMesh(m, partVColors, hasPartVC, skin)

	if opts.RecomputeNormals {
		mrmshRecalcSmoothNormals(m)
	}
	if hadTangents {
		mrmshRefreshTangents(m)
	} else {
		m.Tangents = nil
	}

	st.vAfter = len(m.Positions)
	st.tAfter = len(m.Indices) / 3
	return st
}

func mrmshBuildWorkingMesh(m *render3d.Mesh, partVColors *[]math3d.Vec4, skin *scenemodel.PartSkin) *mrmshMesh {
	n := len(m.Positions)
	tris := mrmshExtractTriangles(m)

	wm := &mrmshMesh{
		hasNormal:      len(m.Normals) == n && n > 0,
		hasUV:          len(m.UVs) == n && n > 0,
		hasUV2:         len(m.UV2s) == n && n > 0,
		hasColor:       len(m.Colors) == n && n > 0,
		hasLinearColor: (partVColors != nil && len(*partVColors) == n && n > 0) || (len(m.LinearColors) == n && n > 0),
		hasSkin:        skin != nil && len(skin.Joints) == n && len(skin.Weights) == n && n > 0,
	}

	var srcLinearColors []math3d.Vec4
	if partVColors != nil && len(*partVColors) == n {
		srcLinearColors = *partVColors
	} else if len(m.LinearColors) == n {
		srcLinearColors = m.LinearColors
	}

	// Weld coincident positions (1e-5 tolerance) so faces sharing seams are connected.
	vertToWelded := make([]int, n)
	keyToWelded := make(map[mrmshPosKey]int, n)
	var counts []int

	for i, p := range m.Positions {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		key := mrmshQuantizePos(x, y, z)
		wid, ok := keyToWelded[key]
		if !ok {
			wid = len(wm.verts)
			keyToWelded[key] = wid
			v := mrmshVert{
				pos:   [3]float64{x, y, z},
				alive: true,
			}
			if wm.hasNormal {
				v.normal = m.Normals[i]
			}
			if wm.hasUV {
				v.uv = m.UVs[i]
			}
			if wm.hasUV2 {
				v.uv2 = m.UV2s[i]
			}
			if wm.hasColor {
				v.color = m.Colors[i]
			}
			if wm.hasLinearColor {
				v.linearColor = srcLinearColors[i]
			}
			if wm.hasSkin {
				v.skinJoints = skin.Joints[i]
				v.skinWeights = skin.Weights[i]
			}
			wm.verts = append(wm.verts, v)
			counts = append(counts, 1)
		} else {
			wm.verts[wid].pos[0] += x
			wm.verts[wid].pos[1] += y
			wm.verts[wid].pos[2] += z
			counts[wid]++
		}
		vertToWelded[i] = wid
	}

	for i := range wm.verts {
		if counts[i] > 1 {
			inv := 1.0 / float64(counts[i])
			wm.verts[i].pos[0] *= inv
			wm.verts[i].pos[1] *= inv
			wm.verts[i].pos[2] *= inv
		}
	}

	wm.tris = make([]mrmshTri, 0, len(tris))
	for _, t := range tris {
		a := vertToWelded[t[0]]
		b := vertToWelded[t[1]]
		c := vertToWelded[t[2]]
		if a == b || b == c || c == a {
			continue
		}
		wm.tris = append(wm.tris, mrmshTri{v: [3]int{a, b, c}, alive: true})
		wm.activeTris++
	}

	return wm
}

func (wm *mrmshMesh) edgeStats() (sum float64, count int, maxLen float64) {
	seen := make(map[mrmshEdgeKey]struct{}, wm.activeTris*3/2)
	for _, t := range wm.tris {
		if !t.alive {
			continue
		}
		for i := range 3 {
			ek := mrmshMakeEdgeKey(t.v[i], t.v[(i+1)%3])
			if _, ok := seen[ek]; ok {
				continue
			}
			seen[ek] = struct{}{}
			l := mrmshDist(wm.verts[ek.A].pos, wm.verts[ek.B].pos)
			sum += l
			count++
			if l > maxLen {
				maxLen = l
			}
		}
	}
	return sum, count, maxLen
}

func (wm *mrmshMesh) buildEdgeTris() map[mrmshEdgeKey][]int {
	edgeTris := make(map[mrmshEdgeKey][]int, wm.activeTris*3/2)
	for ti, t := range wm.tris {
		if !t.alive {
			continue
		}
		for i := range 3 {
			ek := mrmshMakeEdgeKey(t.v[i], t.v[(i+1)%3])
			edgeTris[ek] = append(edgeTris[ek], ti)
		}
	}
	return edgeTris
}

func (wm *mrmshMesh) buildVertTris() [][]int {
	vt := make([][]int, len(wm.verts))
	for ti, t := range wm.tris {
		if !t.alive {
			continue
		}
		vt[t.v[0]] = append(vt[t.v[0]], ti)
		vt[t.v[1]] = append(vt[t.v[1]], ti)
		vt[t.v[2]] = append(vt[t.v[2]], ti)
	}
	return vt
}

func (wm *mrmshMesh) addMidpointVert(a, b int) int {
	va, vb := wm.verts[a], wm.verts[b]
	mv := mrmshVert{
		pos: [3]float64{
			0.5 * (va.pos[0] + vb.pos[0]),
			0.5 * (va.pos[1] + vb.pos[1]),
			0.5 * (va.pos[2] + vb.pos[2]),
		},
		alive: true,
	}
	if wm.hasNormal {
		nx := float64(va.normal.X) + float64(vb.normal.X)
		ny := float64(va.normal.Y) + float64(vb.normal.Y)
		nz := float64(va.normal.Z) + float64(vb.normal.Z)
		if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > mrmshEps {
			mv.normal = math3d.Vec3{
				X: mrmshCleanZero32(float32(nx / l)),
				Y: mrmshCleanZero32(float32(ny / l)),
				Z: mrmshCleanZero32(float32(nz / l)),
			}
		} else {
			mv.normal = va.normal
		}
	}
	if wm.hasUV {
		mv.uv = math3d.Vec2{
			X: mrmshCleanZero32(0.5 * (va.uv.X + vb.uv.X)),
			Y: mrmshCleanZero32(0.5 * (va.uv.Y + vb.uv.Y)),
		}
	}
	if wm.hasUV2 {
		mv.uv2 = math3d.Vec2{
			X: mrmshCleanZero32(0.5 * (va.uv2.X + vb.uv2.X)),
			Y: mrmshCleanZero32(0.5 * (va.uv2.Y + vb.uv2.Y)),
		}
	}
	if wm.hasColor {
		ca, cb := uint32(va.color), uint32(vb.color)
		r := (((ca >> 24) & 0xff) + ((cb >> 24) & 0xff) + 1) / 2
		g := (((ca >> 16) & 0xff) + ((cb >> 16) & 0xff) + 1) / 2
		bl := (((ca >> 8) & 0xff) + ((cb >> 8) & 0xff) + 1) / 2
		al := ((ca & 0xff) + (cb & 0xff) + 1) / 2
		mv.color = core.Color((r << 24) | (g << 16) | (bl << 8) | al)
	}
	if wm.hasLinearColor {
		mv.linearColor = math3d.Vec4{
			X: mrmshCleanZero32(0.5 * (va.linearColor.X + vb.linearColor.X)),
			Y: mrmshCleanZero32(0.5 * (va.linearColor.Y + vb.linearColor.Y)),
			Z: mrmshCleanZero32(0.5 * (va.linearColor.Z + vb.linearColor.Z)),
			W: mrmshCleanZero32(0.5 * (va.linearColor.W + vb.linearColor.W)),
		}
	}
	if wm.hasSkin {
		mv.skinJoints, mv.skinWeights = mrmshBlendSkin(va.skinJoints, va.skinWeights, vb.skinJoints, vb.skinWeights)
	}
	idx := len(wm.verts)
	wm.verts = append(wm.verts, mv)
	return idx
}

func (wm *mrmshMesh) splitLongEdges(highLen float64, maxTris int) int {
	if wm.activeTris >= maxTris {
		return 0
	}
	edgeTris := wm.buildEdgeTris()

	candidates := make([]mrmshEdgeCandidate, 0, len(edgeTris))
	for ek := range edgeTris {
		l := mrmshDist(wm.verts[ek.A].pos, wm.verts[ek.B].pos)
		if l > highLen {
			candidates = append(candidates, mrmshEdgeCandidate{key: ek, length: l})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].length != candidates[j].length {
			return candidates[i].length > candidates[j].length
		}
		if candidates[i].key.A != candidates[j].key.A {
			return candidates[i].key.A < candidates[j].key.A
		}
		return candidates[i].key.B < candidates[j].key.B
	})

	splits := 0
	for _, cand := range candidates {
		ek := cand.key
		inc := edgeTris[ek]
		// Filter to still-alive triangles that still contain ek.
		liveInc := inc[:0]
		for _, ti := range inc {
			if wm.tris[ti].alive && mrmshTriHasEdge(wm.tris[ti].v, ek.A, ek.B) {
				liveInc = append(liveInc, ti)
			}
		}
		if len(liveInc) == 0 {
			continue
		}
		if wm.activeTris+len(liveInc) > maxTris {
			continue
		}
		if mrmshDist(wm.verts[ek.A].pos, wm.verts[ek.B].pos) <= highLen {
			continue
		}

		mid := wm.addMidpointVert(ek.A, ek.B)
		delete(edgeTris, ek)

		for _, ti := range liveInc {
			tv := wm.tris[ti].v
			wm.tris[ti].alive = false
			wm.activeTris--

			var t1, t2 [3]int
			switch {
			case (tv[0] == ek.A && tv[1] == ek.B) || (tv[0] == ek.B && tv[1] == ek.A):
				t1 = [3]int{tv[0], mid, tv[2]}
				t2 = [3]int{mid, tv[1], tv[2]}
			case (tv[1] == ek.A && tv[2] == ek.B) || (tv[1] == ek.B && tv[2] == ek.A):
				t1 = [3]int{tv[0], tv[1], mid}
				t2 = [3]int{tv[0], mid, tv[2]}
			default:
				t1 = [3]int{tv[0], tv[1], mid}
				t2 = [3]int{mid, tv[1], tv[2]}
			}

			i1 := len(wm.tris)
			wm.tris = append(wm.tris, mrmshTri{v: t1, alive: true})
			i2 := len(wm.tris)
			wm.tris = append(wm.tris, mrmshTri{v: t2, alive: true})
			wm.activeTris += 2

			for i := range 3 {
				e1 := mrmshMakeEdgeKey(t1[i], t1[(i+1)%3])
				edgeTris[e1] = append(edgeTris[e1], i1)
				e2 := mrmshMakeEdgeKey(t2[i], t2[(i+1)%3])
				edgeTris[e2] = append(edgeTris[e2], i2)
			}
		}
		splits++
	}
	return splits
}

func (wm *mrmshMesh) classifyVertices() (isBoundary, isNonManifold []bool) {
	n := len(wm.verts)
	isBoundary = make([]bool, n)
	isNonManifold = make([]bool, n)
	edgeCount := make(map[mrmshEdgeKey]int, wm.activeTris*3/2)
	for _, t := range wm.tris {
		if !t.alive {
			continue
		}
		for i := range 3 {
			ek := mrmshMakeEdgeKey(t.v[i], t.v[(i+1)%3])
			edgeCount[ek]++
		}
	}
	for ek, cnt := range edgeCount {
		if cnt == 1 {
			isBoundary[ek.A] = true
			isBoundary[ek.B] = true
		} else if cnt > 2 {
			isNonManifold[ek.A] = true
			isNonManifold[ek.B] = true
		}
	}
	return isBoundary, isNonManifold
}

func (wm *mrmshMesh) collapseShortEdges(lowLen, highLen float64, preserveBorders bool) int {
	edgeTris := wm.buildEdgeTris()
	vertTris := wm.buildVertTris()
	isBoundary, isNonManifold := wm.classifyVertices()

	candidates := make([]mrmshEdgeCandidate, 0, len(edgeTris))
	for ek := range edgeTris {
		l := mrmshDist(wm.verts[ek.A].pos, wm.verts[ek.B].pos)
		if l < lowLen {
			candidates = append(candidates, mrmshEdgeCandidate{key: ek, length: l})
		}
	}
	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].length != candidates[j].length {
			return candidates[i].length < candidates[j].length
		}
		if candidates[i].key.A != candidates[j].key.A {
			return candidates[i].key.A < candidates[j].key.A
		}
		return candidates[i].key.B < candidates[j].key.B
	})

	collapses := 0
	for _, cand := range candidates {
		a, b := cand.key.A, cand.key.B
		if !wm.verts[a].alive || !wm.verts[b].alive || a == b {
			continue
		}
		if isNonManifold[a] || isNonManifold[b] {
			continue
		}
		if mrmshDist(wm.verts[a].pos, wm.verts[b].pos) >= lowLen {
			continue
		}

		// Collect live incident triangles for a and b.
		var trisA, trisB, sharedTris []int
		for _, ti := range vertTris[a] {
			if !wm.tris[ti].alive {
				continue
			}
			trisA = append(trisA, ti)
			if mrmshTriHasVert(wm.tris[ti].v, b) {
				sharedTris = append(sharedTris, ti)
			}
		}
		if len(sharedTris) == 0 || len(sharedTris) > 2 {
			continue
		}
		for _, ti := range vertTris[b] {
			if wm.tris[ti].alive {
				trisB = append(trisB, ti)
			}
		}
		// Never collapse if it would remove all remaining triangles.
		if wm.activeTris-len(sharedTris) < 1 {
			continue
		}

		// Boundary protection.
		bA, bB := isBoundary[a], isBoundary[b]
		if preserveBorders && (bA || bB) {
			continue
		}
		if !preserveBorders && bA && bB && len(sharedTris) != 1 {
			// Pinching two non-adjacent boundary vertices across an interior edge.
			continue
		}

		// Link condition: common neighbors of a and b must match the opposite
		// vertices of sharedTris exactly.
		nbrA := make(map[int]struct{}, len(trisA)*2)
		for _, ti := range trisA {
			for _, v := range wm.tris[ti].v {
				if v != a && v != b {
					nbrA[v] = struct{}{}
				}
			}
		}
		sharedOpps := make(map[int]struct{}, len(sharedTris))
		for _, ti := range sharedTris {
			for _, v := range wm.tris[ti].v {
				if v != a && v != b {
					sharedOpps[v] = struct{}{}
				}
			}
		}
		nbrB := make(map[int]struct{}, len(trisB)*2)
		for _, ti := range trisB {
			for _, v := range wm.tris[ti].v {
				if v != a && v != b {
					nbrB[v] = struct{}{}
				}
			}
		}
		linkOK := true
		for v := range nbrB {
			if _, inA := nbrA[v]; inA {
				if _, isOpp := sharedOpps[v]; !isOpp {
					linkOK = false
					break
				}
			}
		}
		if !linkOK {
			continue
		}

		// Determine target merged position and blend weight t (0=a, 0.5=mid, 1=b).
		blendT := 0.5
		if bA && !bB {
			blendT = 0.0
		} else if bB && !bA {
			blendT = 1.0
		}
		pNew := [3]float64{
			(1.0-blendT)*wm.verts[a].pos[0] + blendT*wm.verts[b].pos[0],
			(1.0-blendT)*wm.verts[a].pos[1] + blendT*wm.verts[b].pos[1],
			(1.0-blendT)*wm.verts[a].pos[2] + blendT*wm.verts[b].pos[2],
		}

		// Guard 1: do not create edges longer than highLen.
		longOK := true
		for v := range nbrA {
			if mrmshDist(pNew, wm.verts[v].pos) > highLen {
				longOK = false
				break
			}
		}
		if longOK {
			for v := range nbrB {
				if mrmshDist(pNew, wm.verts[v].pos) > highLen {
					longOK = false
					break
				}
			}
		}
		if !longOK {
			continue
		}

		// Guard 2: no foldovers or degenerate triangles in surviving 1-ring.
		foldOK := true
		checkTri := func(ti int) bool {
			tv := wm.tris[ti].v
			if mrmshTriHasVert(tv, a) && mrmshTriHasVert(tv, b) {
				return true
			}
			oldN, oldArea := mrmshTriangleNormalArea(wm.verts[tv[0]].pos, wm.verts[tv[1]].pos, wm.verts[tv[2]].pos)
			if oldArea <= mrmshEps {
				return true
			}
			var np [3][3]float64
			for k := range 3 {
				if tv[k] == a || tv[k] == b {
					np[k] = pNew
				} else {
					np[k] = wm.verts[tv[k]].pos
				}
			}
			newN, newArea := mrmshTriangleNormalArea(np[0], np[1], np[2])
			if newArea <= mrmshEps {
				return false
			}
			if mrmshDot(oldN, newN) < mrmshNormalFlipDotThreshold {
				return false
			}
			return true
		}
		for _, ti := range trisA {
			if !checkTri(ti) {
				foldOK = false
				break
			}
		}
		if foldOK {
			for _, ti := range trisB {
				if !checkTri(ti) {
					foldOK = false
					break
				}
			}
		}
		if !foldOK {
			continue
		}

		// Execute collapse: merge b into a.
		wm.blendVertexInto(a, b, pNew, blendT)
		if bB {
			isBoundary[a] = true
		}
		for _, ti := range sharedTris {
			wm.tris[ti].alive = false
			wm.activeTris--
		}
		for _, ti := range trisB {
			if !wm.tris[ti].alive {
				continue
			}
			for k := range 3 {
				if wm.tris[ti].v[k] == b {
					wm.tris[ti].v[k] = a
				}
			}
			vertTris[a] = append(vertTris[a], ti)
		}
		wm.verts[b].alive = false
		vertTris[b] = nil
		collapses++
	}
	return collapses
}

func (wm *mrmshMesh) blendVertexInto(a, b int, pNew [3]float64, t float64) {
	va := &wm.verts[a]
	vb := wm.verts[b]
	va.pos = pNew
	if t <= 0 {
		return
	}
	if t >= 1 {
		va.normal = vb.normal
		va.uv = vb.uv
		va.uv2 = vb.uv2
		va.color = vb.color
		va.linearColor = vb.linearColor
		va.skinJoints = vb.skinJoints
		va.skinWeights = vb.skinWeights
		return
	}
	w0 := float32(1.0 - t)
	w1 := float32(t)
	if wm.hasNormal {
		nx := float64(va.normal.X)*(1-t) + float64(vb.normal.X)*t
		ny := float64(va.normal.Y)*(1-t) + float64(vb.normal.Y)*t
		nz := float64(va.normal.Z)*(1-t) + float64(vb.normal.Z)*t
		if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > mrmshEps {
			va.normal = math3d.Vec3{
				X: mrmshCleanZero32(float32(nx / l)),
				Y: mrmshCleanZero32(float32(ny / l)),
				Z: mrmshCleanZero32(float32(nz / l)),
			}
		}
	}
	if wm.hasUV {
		va.uv = math3d.Vec2{
			X: mrmshCleanZero32(w0*va.uv.X + w1*vb.uv.X),
			Y: mrmshCleanZero32(w0*va.uv.Y + w1*vb.uv.Y),
		}
	}
	if wm.hasUV2 {
		va.uv2 = math3d.Vec2{
			X: mrmshCleanZero32(w0*va.uv2.X + w1*vb.uv2.X),
			Y: mrmshCleanZero32(w0*va.uv2.Y + w1*vb.uv2.Y),
		}
	}
	if wm.hasColor {
		ca, cb := uint32(va.color), uint32(vb.color)
		r := uint32(math.Round(float64((ca>>24)&0xff)*(1-t) + float64((cb>>24)&0xff)*t))
		g := uint32(math.Round(float64((ca>>16)&0xff)*(1-t) + float64((cb>>16)&0xff)*t))
		bl := uint32(math.Round(float64((ca>>8)&0xff)*(1-t) + float64((cb>>8)&0xff)*t))
		al := uint32(math.Round(float64(ca&0xff)*(1-t) + float64(cb&0xff)*t))
		va.color = core.Color((r << 24) | (g << 16) | (bl << 8) | al)
	}
	if wm.hasLinearColor {
		va.linearColor = math3d.Vec4{
			X: mrmshCleanZero32(w0*va.linearColor.X + w1*vb.linearColor.X),
			Y: mrmshCleanZero32(w0*va.linearColor.Y + w1*vb.linearColor.Y),
			Z: mrmshCleanZero32(w0*va.linearColor.Z + w1*vb.linearColor.Z),
			W: mrmshCleanZero32(w0*va.linearColor.W + w1*vb.linearColor.W),
		}
	}
	if wm.hasSkin {
		va.skinJoints, va.skinWeights = mrmshBlendSkin(va.skinJoints, va.skinWeights, vb.skinJoints, vb.skinWeights)
	}
}

func (wm *mrmshMesh) flipValenceEdges(highLen float64) int {
	edgeTris := wm.buildEdgeTris()
	isBoundary, isNonManifold := wm.classifyVertices()

	valence := make([]int, len(wm.verts))
	edgeSet := make(map[mrmshEdgeKey]struct{}, len(edgeTris))
	keys := make([]mrmshEdgeKey, 0, len(edgeTris))
	for ek, inc := range edgeTris {
		edgeSet[ek] = struct{}{}
		valence[ek.A]++
		valence[ek.B]++
		if len(inc) == 2 {
			keys = append(keys, ek)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].A != keys[j].A {
			return keys[i].A < keys[j].A
		}
		return keys[i].B < keys[j].B
	})

	optValence := func(v int) int {
		if isBoundary[v] {
			return 4
		}
		return 6
	}

	flips := 0
	for _, ek := range keys {
		inc := edgeTris[ek]
		if len(inc) != 2 {
			continue
		}
		t1Idx, t2Idx := inc[0], inc[1]
		if !wm.tris[t1Idx].alive || !wm.tris[t2Idx].alive {
			continue
		}
		if isNonManifold[ek.A] || isNonManifold[ek.B] {
			continue
		}
		// Ensure both triangles still share edge ek (a prior flip might have changed them).
		if !mrmshTriHasEdge(wm.tris[t1Idx].v, ek.A, ek.B) || !mrmshTriHasEdge(wm.tris[t2Idx].v, ek.A, ek.B) {
			continue
		}

		// Extract oriented shared edge a->b in t1 and opposite vertices c (in t1), d (in t2).
		a, b, c, ok1 := mrmshTriDirectedOpposite(wm.tris[t1Idx].v, ek.A, ek.B)
		if !ok1 {
			continue
		}
		a2, b2, d, ok2 := mrmshTriDirectedOpposite(wm.tris[t2Idx].v, ek.A, ek.B)
		if !ok2 || c == d {
			continue
		}
		// Confirm consistent opposite orientation (t1 has a->b, t2 has b->a).
		if !(a2 == b && b2 == a) {
			continue
		}

		newEK := mrmshMakeEdgeKey(c, d)
		if _, exists := edgeSet[newEK]; exists {
			continue
		}

		// Check valence improvement.
		devBefore := mrmshAbsInt(valence[a]-optValence(a)) +
			mrmshAbsInt(valence[b]-optValence(b)) +
			mrmshAbsInt(valence[c]-optValence(c)) +
			mrmshAbsInt(valence[d]-optValence(d))
		devAfter := mrmshAbsInt(valence[a]-1-optValence(a)) +
			mrmshAbsInt(valence[b]-1-optValence(b)) +
			mrmshAbsInt(valence[c]+1-optValence(c)) +
			mrmshAbsInt(valence[d]+1-optValence(d))
		if devAfter >= devBefore {
			continue
		}

		// Preserve sharp creases and prevent foldovers.
		n1, area1 := mrmshTriangleNormalArea(wm.verts[a].pos, wm.verts[b].pos, wm.verts[c].pos)
		n2, area2 := mrmshTriangleNormalArea(wm.verts[b].pos, wm.verts[a].pos, wm.verts[d].pos)
		if area1 <= mrmshEps || area2 <= mrmshEps {
			continue
		}
		if mrmshDot(n1, n2) < mrmshFlipCreaseCosThreshold {
			continue
		}
		if mrmshDist(wm.verts[c].pos, wm.verts[d].pos) > 1.5*highLen {
			continue
		}

		// New triangles preserving CCW winding: (c, a, d) and (d, b, c).
		nn1, na1 := mrmshTriangleNormalArea(wm.verts[c].pos, wm.verts[a].pos, wm.verts[d].pos)
		nn2, na2 := mrmshTriangleNormalArea(wm.verts[d].pos, wm.verts[b].pos, wm.verts[c].pos)
		if na1 <= mrmshEps || na2 <= mrmshEps {
			continue
		}
		if mrmshDot(nn1, n1) < mrmshNormalFlipDotThreshold || mrmshDot(nn1, n2) < mrmshNormalFlipDotThreshold ||
			mrmshDot(nn2, n1) < mrmshNormalFlipDotThreshold || mrmshDot(nn2, n2) < mrmshNormalFlipDotThreshold {
			continue
		}

		wm.tris[t1Idx].v = [3]int{c, a, d}
		wm.tris[t2Idx].v = [3]int{d, b, c}

		delete(edgeSet, ek)
		edgeSet[newEK] = struct{}{}
		valence[a]--
		valence[b]--
		valence[c]++
		valence[d]++
		flips++
	}
	return flips
}

func (wm *mrmshMesh) tangentialSmooth(weight float64, preserveBorders bool) {
	n := len(wm.verts)
	isBoundary, isNonManifold := wm.classifyVertices()
	vertTris := wm.buildVertTris()

	// Accumulate area-weighted smooth vertex normals and 1-ring neighbor sums.
	normAcc := make([][3]float64, n)
	for _, t := range wm.tris {
		if !t.alive {
			continue
		}
		fn, area := mrmshTriangleNormalArea(wm.verts[t.v[0]].pos, wm.verts[t.v[1]].pos, wm.verts[t.v[2]].pos)
		if area <= mrmshEps {
			continue
		}
		for k := range 3 {
			v := t.v[k]
			normAcc[v][0] += fn[0] * area
			normAcc[v][1] += fn[1] * area
			normAcc[v][2] += fn[2] * area
		}
	}

	nbrs := make([]map[int]struct{}, n)
	for _, t := range wm.tris {
		if !t.alive {
			continue
		}
		for i := range 3 {
			u, v := t.v[i], t.v[(i+1)%3]
			if nbrs[u] == nil {
				nbrs[u] = make(map[int]struct{}, 8)
			}
			if nbrs[v] == nil {
				nbrs[v] = make(map[int]struct{}, 8)
			}
			nbrs[u][v] = struct{}{}
			nbrs[v][u] = struct{}{}
		}
	}

	newPos := make([][3]float64, n)
	moved := make([]bool, n)

	for v := range n {
		if !wm.verts[v].alive {
			continue
		}
		p := wm.verts[v].pos
		newPos[v] = p
		if isNonManifold[v] || (preserveBorders && isBoundary[v]) {
			continue
		}
		ring := nbrs[v]
		if len(ring) == 0 {
			continue
		}
		var sum [3]float64
		for u := range ring {
			sum[0] += wm.verts[u].pos[0]
			sum[1] += wm.verts[u].pos[1]
			sum[2] += wm.verts[u].pos[2]
		}
		inv := 1.0 / float64(len(ring))
		dx := sum[0]*inv - p[0]
		dy := sum[1]*inv - p[1]
		dz := sum[2]*inv - p[2]

		nx, ny, nz := normAcc[v][0], normAcc[v][1], normAcc[v][2]
		nl := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if nl > mrmshEps {
			nx /= nl
			ny /= nl
			nz /= nl
			proj := dx*nx + dy*ny + dz*nz
			dx -= proj * nx
			dy -= proj * ny
			dz -= proj * nz
		}

		cand := [3]float64{
			p[0] + weight*dx,
			p[1] + weight*dy,
			p[2] + weight*dz,
		}

		// Foldover guard against current incident triangles.
		ok := true
		for _, ti := range vertTris[v] {
			if !wm.tris[ti].alive {
				continue
			}
			tv := wm.tris[ti].v
			oldN, oldArea := mrmshTriangleNormalArea(wm.verts[tv[0]].pos, wm.verts[tv[1]].pos, wm.verts[tv[2]].pos)
			if oldArea <= mrmshEps {
				continue
			}
			var np [3][3]float64
			for k := range 3 {
				if tv[k] == v {
					np[k] = cand
				} else {
					np[k] = wm.verts[tv[k]].pos
				}
			}
			newN, newArea := mrmshTriangleNormalArea(np[0], np[1], np[2])
			if newArea <= mrmshEps || mrmshDot(oldN, newN) < mrmshNormalFlipDotThreshold {
				ok = false
				break
			}
		}
		if ok {
			newPos[v] = cand
			moved[v] = true
		}
	}

	for v := range n {
		if moved[v] {
			wm.verts[v].pos = newPos[v]
		}
	}
}

func (wm *mrmshMesh) writeToRenderMesh(m *render3d.Mesh, partVColors *[]math3d.Vec4, hasPartVC bool, skin *scenemodel.PartSkin) {
	remap := make([]int, len(wm.verts))
	for i := range remap {
		remap[i] = -1
	}

	var usedVerts []int
	for _, t := range wm.tris {
		if !t.alive {
			continue
		}
		for k := range 3 {
			v := t.v[k]
			if remap[v] < 0 {
				remap[v] = len(usedVerts)
				usedVerts = append(usedVerts, v)
			}
		}
	}

	nv := len(usedVerts)
	positions := make([]math3d.Vec3, nv)
	var normals []math3d.Vec3
	var uvs []math3d.Vec2
	var uv2s []math3d.Vec2
	var colors []core.Color
	var linearColors []math3d.Vec4
	var skinJoints [][4]uint16
	var skinWeights []math3d.Vec4

	if wm.hasNormal {
		normals = make([]math3d.Vec3, nv)
	}
	if wm.hasUV {
		uvs = make([]math3d.Vec2, nv)
	}
	if wm.hasUV2 {
		uv2s = make([]math3d.Vec2, nv)
	}
	if wm.hasColor {
		colors = make([]core.Color, nv)
	}
	if wm.hasLinearColor {
		linearColors = make([]math3d.Vec4, nv)
	}
	if wm.hasSkin {
		skinJoints = make([][4]uint16, nv)
		skinWeights = make([]math3d.Vec4, nv)
	}

	for i, oldIdx := range usedVerts {
		v := wm.verts[oldIdx]
		positions[i] = math3d.Vec3{
			X: mrmshCleanZero32(float32(v.pos[0])),
			Y: mrmshCleanZero32(float32(v.pos[1])),
			Z: mrmshCleanZero32(float32(v.pos[2])),
		}
		if wm.hasNormal {
			normals[i] = v.normal
		}
		if wm.hasUV {
			uvs[i] = v.uv
		}
		if wm.hasUV2 {
			uv2s[i] = v.uv2
		}
		if wm.hasColor {
			colors[i] = v.color
		}
		if wm.hasLinearColor {
			linearColors[i] = v.linearColor
		}
		if wm.hasSkin {
			skinJoints[i] = v.skinJoints
			skinWeights[i] = v.skinWeights
		}
	}

	indices := make([]uint32, 0, wm.activeTris*3)
	for _, t := range wm.tris {
		if !t.alive {
			continue
		}
		indices = append(indices, uint32(remap[t.v[0]]), uint32(remap[t.v[1]]), uint32(remap[t.v[2]]))
	}

	m.Positions = positions
	m.Indices = indices
	m.Normals = normals
	m.UVs = uvs
	m.UV2s = uv2s
	m.Colors = colors
	if len(linearColors) == nv && nv > 0 {
		m.LinearColors = linearColors
		if partVColors != nil && hasPartVC {
			*partVColors = linearColors
		}
	} else {
		m.LinearColors = nil
		if partVColors != nil && hasPartVC {
			*partVColors = nil
		}
	}
	if skin != nil && len(skinJoints) == nv && nv > 0 {
		skin.Joints = skinJoints
		skin.Weights = skinWeights
	}
}

func mrmshTriHasVert(tv [3]int, v int) bool {
	return tv[0] == v || tv[1] == v || tv[2] == v
}

func mrmshTriHasEdge(tv [3]int, a, b int) bool {
	return mrmshTriHasVert(tv, a) && mrmshTriHasVert(tv, b)
}

func mrmshTriDirectedOpposite(tv [3]int, ea, eb int) (a, b, opp int, ok bool) {
	for i := range 3 {
		u := tv[i]
		v := tv[(i+1)%3]
		if (u == ea && v == eb) || (u == eb && v == ea) {
			return u, v, tv[(i+2)%3], true
		}
	}
	return 0, 0, 0, false
}

func mrmshMakeEdgeKey(a, b int) mrmshEdgeKey {
	if a > b {
		a, b = b, a
	}
	return mrmshEdgeKey{A: a, B: b}
}

func mrmshDist(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return math.Sqrt(dx*dx + dy*dy + dz*dz)
}

func mrmshDot(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mrmshAbsInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func mrmshQuantizePos(x, y, z float64) mrmshPosKey {
	return mrmshPosKey{
		X: int64(math.Round(x * mrmshWeldScale)),
		Y: int64(math.Round(y * mrmshWeldScale)),
		Z: int64(math.Round(z * mrmshWeldScale)),
	}
}

func mrmshNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mrmshExtractTriangles(m *render3d.Mesh) [][3]uint32 {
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

func mrmshTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := uy*vz - uz*vy
	cy := uz*vx - ux*vz
	cz := ux*vy - uy*vx
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mrmshEps {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mrmshCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= mrmshEps || lv <= mrmshEps {
		return 0
	}
	dot := (ux*vx + uy*vy + uz*vz) / (lu * lv)
	dot = max(-1.0, min(1.0, dot))
	return math.Acos(dot)
}

func mrmshRecalcSmoothNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	tris := mrmshExtractTriangles(m)
	if len(tris) == 0 {
		return
	}

	acc := make([][3]float64, n)
	fallback := make([][3]float64, n)
	hasFallback := make([]bool, n)

	for _, tri := range tris {
		p0 := [3]float64{float64(m.Positions[tri[0]].X), float64(m.Positions[tri[0]].Y), float64(m.Positions[tri[0]].Z)}
		p1 := [3]float64{float64(m.Positions[tri[1]].X), float64(m.Positions[tri[1]].Y), float64(m.Positions[tri[1]].Z)}
		p2 := [3]float64{float64(m.Positions[tri[2]].X), float64(m.Positions[tri[2]].Y), float64(m.Positions[tri[2]].Z)}
		fn, area := mrmshTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mrmshCornerAngle(p0, p1, p2),
			mrmshCornerAngle(p1, p2, p0),
			mrmshCornerAngle(p2, p0, p1),
		}
		for c := range 3 {
			idx := tri[c]
			w := area * angles[c]
			if w <= 1e-18 {
				w = angles[c]
			}
			if w <= 1e-18 {
				w = area
			}
			acc[idx][0] += fn[0] * w
			acc[idx][1] += fn[1] * w
			acc[idx][2] += fn[2] * w
			if !hasFallback[idx] {
				fallback[idx] = fn
				hasFallback[idx] = true
			}
		}
	}

	outNorm := make([]math3d.Vec3, n)
	for i := range n {
		sx, sy, sz := acc[i][0], acc[i][1], acc[i][2]
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mrmshEps {
			outNorm[i] = math3d.Vec3{
				X: mrmshCleanZero32(float32(sx / l)),
				Y: mrmshCleanZero32(float32(sy / l)),
				Z: mrmshCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[i] {
			fn := fallback[i]
			outNorm[i] = math3d.Vec3{
				X: mrmshCleanZero32(float32(fn[0])),
				Y: mrmshCleanZero32(float32(fn[1])),
				Z: mrmshCleanZero32(float32(fn[2])),
			}
		} else {
			outNorm[i] = math3d.Vec3{Y: 1}
		}
	}
	m.Normals = outNorm
}

func mrmshRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
	m.Tangents = nil
}

func mrmshBlendSkin(ja [4]uint16, wa math3d.Vec4, jb [4]uint16, wb math3d.Vec4) ([4]uint16, math3d.Vec4) {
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
	if sum > mrmshEps {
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

func mrmshIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrmshIsFiniteVec3(v math3d.Vec3) bool {
	return mrmshIsFiniteFloat(float64(v.X)) &&
		mrmshIsFiniteFloat(float64(v.Y)) &&
		mrmshIsFiniteFloat(float64(v.Z))
}

func mrmshCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mrmshCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mrmshCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mrmshCleanZero64(v[0]),
		mrmshCleanZero64(v[1]),
		mrmshCleanZero64(v[2]),
	}
}

func mrmshIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mrmshWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshremesh-*.tmp")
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
