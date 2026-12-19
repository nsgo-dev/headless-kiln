package authormeshrocket

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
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
)

const (
	mrlxMethodTaubin    = "taubin"
	mrlxMethodLaplacian = "laplacian"

	mrlxDefaultIterations = 5
	mrlxMinIterations     = 1
	mrlxMaxIterations     = 100

	mrlxDefaultFactor  = 0.5
	mrlxMinFactor      = 0.01
	mrlxMaxFactor      = 1.0
	mrlxTaubinMuOffset = 0.03
	mrlxWeldScale      = 1e5
	mrlxEps            = 1e-12
)

// MeshRelaxOptions configures RelaxMeshBuilt and RelaxMeshGLB.
type MeshRelaxOptions struct {
	// Method selects the smoothing operator: "taubin" (volume-preserving
	// alternating shrink/inflate, default) or "laplacian" (classic umbrella).
	Method string
	// Iterations is the number of smoothing iterations (1..100, default 5).
	Iterations int
	// Factor is the smoothing step lambda (0.01..1.0, default 0.5).
	Factor float64
	// Axes selects which spatial axes receive smoothing: non-empty subset of
	// x, y, z (case-insensitive, default "xyz").
	Axes string
	// PinBoundaries locks open boundary edges (edges belonging to only 1
	// triangle) so terrain tiles, open shells, and skirts keep exact border
	// alignment (default true).
	PinBoundaries bool
	// RecomputeNormals recomputes smooth vertex normals (and refreshes
	// tangents when present) after relaxing (default true).
	RecomputeNormals bool
}

// DefaultMeshRelaxOptions returns the default mesh relaxation options.
func DefaultMeshRelaxOptions() MeshRelaxOptions {
	return MeshRelaxOptions{
		Method:           mrlxMethodTaubin,
		Iterations:       mrlxDefaultIterations,
		Factor:           mrlxDefaultFactor,
		Axes:             "xyz",
		PinBoundaries:    true,
		RecomputeNormals: true,
	}
}

// ParseMeshRelaxMethod validates and canonicalizes a relax method name.
func ParseMeshRelaxMethod(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case mrlxMethodTaubin:
		return mrlxMethodTaubin, nil
	case mrlxMethodLaplacian:
		return mrlxMethodLaplacian, nil
	default:
		return "", fmt.Errorf("meshrelax: invalid method %q (allowed: taubin, laplacian)", s)
	}
}

// ParseMeshRelaxAxes validates and canonicalizes an axis subset string (e.g. "ZX" -> "xz").
func ParseMeshRelaxAxes(s string) (string, error) {
	mask, err := mrlxParseAxesMask(s)
	if err != nil {
		return "", err
	}
	return mask.Canonical(), nil
}

// MeshRelaxReport summarizes a RelaxMeshBuilt or RelaxMeshGLB run.
type MeshRelaxReport struct {
	Input                  string     `json:"input,omitempty"`
	Output                 string     `json:"output,omitempty"`
	PrimitivesProcessed    int        `json:"primitivesProcessed"`
	VerticesProcessed      int        `json:"verticesProcessed"`
	UniquePositions        int        `json:"uniquePositions"`
	BoundaryVerticesPinned int        `json:"boundaryVerticesPinned"`
	Method                 string     `json:"method,omitempty"`
	Iterations             int        `json:"iterations"`
	Factor                 float64    `json:"factor"`
	Axes                   string     `json:"axes,omitempty"`
	PinBoundaries          bool       `json:"pinBoundaries"`
	RecomputeNormals       bool       `json:"recomputeNormals"`
	MaxDisplacement        float64    `json:"maxDisplacement"`
	MeanDisplacement       float64    `json:"meanDisplacement"`
	BoundsMin              [3]float64 `json:"boundsMin"`
	BoundsMax              [3]float64 `json:"boundsMax"`
}

type mrlxAxisMask struct {
	x, y, z bool
}

func (m mrlxAxisMask) Canonical() string {
	var b strings.Builder
	if m.x {
		b.WriteByte('x')
	}
	if m.y {
		b.WriteByte('y')
	}
	if m.z {
		b.WriteByte('z')
	}
	return b.String()
}

func mrlxParseAxesMask(s string) (mrlxAxisMask, error) {
	trimmed := strings.ToLower(strings.TrimSpace(s))
	if trimmed == "" {
		return mrlxAxisMask{}, fmt.Errorf("meshrelax: axes %q must contain at least one of x, y, z", s)
	}
	var mask mrlxAxisMask
	for i := range len(trimmed) {
		switch trimmed[i] {
		case 'x':
			mask.x = true
		case 'y':
			mask.y = true
		case 'z':
			mask.z = true
		default:
			return mrlxAxisMask{}, fmt.Errorf("meshrelax: invalid axis %q in %q (allowed: x, y, z)", string(trimmed[i]), s)
		}
	}
	return mask, nil
}

func mrlxNormalizeOptions(o *MeshRelaxOptions) (mrlxAxisMask, error) {
	if strings.TrimSpace(o.Method) == "" {
		o.Method = mrlxMethodTaubin
	} else {
		method, err := ParseMeshRelaxMethod(o.Method)
		if err != nil {
			return mrlxAxisMask{}, err
		}
		o.Method = method
	}

	if o.Iterations < mrlxMinIterations || o.Iterations > mrlxMaxIterations {
		return mrlxAxisMask{}, fmt.Errorf("meshrelax: iterations must be in [%d, %d], got %d",
			mrlxMinIterations, mrlxMaxIterations, o.Iterations)
	}
	if !mrlxIsFiniteFloat(o.Factor) || o.Factor < mrlxMinFactor || o.Factor > mrlxMaxFactor {
		return mrlxAxisMask{}, fmt.Errorf("meshrelax: factor must be finite and in [%.2f, %.2f], got %v",
			mrlxMinFactor, mrlxMaxFactor, o.Factor)
	}

	var mask mrlxAxisMask
	if strings.TrimSpace(o.Axes) == "" {
		mask = mrlxAxisMask{x: true, y: true, z: true}
		o.Axes = "xyz"
	} else {
		var err error
		mask, err = mrlxParseAxesMask(o.Axes)
		if err != nil {
			return mrlxAxisMask{}, err
		}
		o.Axes = mask.Canonical()
	}
	return mask, nil
}

type mrlxPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mrlxEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type mrlxPartRef struct {
	mesh        *render3d.Mesh
	wm          math3d.Mat4
	invM3       math3d.Mat3
	isIdentity  bool
	isLOD       bool
	spatialIDs  []int
	worldPos    [][3]float64
	needTangent bool
}

// RelaxMeshBuilt applies seam-welded Taubin or Laplacian smoothing to all
// visible drawable parts in b in place. Coincident vertices across UV or
// hard-edge splits share the same quantized position key and manifold
// adjacency, moving together without tearing open seams.
func RelaxMeshBuilt(b *scenemodel.Built, opts MeshRelaxOptions) (MeshRelaxReport, error) {
	if b == nil {
		return MeshRelaxReport{}, errors.New("meshrelax: nil built scene")
	}
	mask, err := mrlxNormalizeOptions(&opts)
	if err != nil {
		return MeshRelaxReport{}, err
	}

	rep := MeshRelaxReport{
		Method:           opts.Method,
		Iterations:       opts.Iterations,
		Factor:           mrlxCleanZero64(opts.Factor),
		Axes:             opts.Axes,
		PinBoundaries:    opts.PinBoundaries,
		RecomputeNormals: opts.RecomputeNormals,
	}

	ident := math3d.Mat4Identity()
	primaryRefs := make([]mrlxPartRef, 0)
	lodRefs := make([]mrlxPartRef, 0)

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mrlxNodeVisible(d.Node) {
			continue
		}
		wm := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
		}
		invM3 := math3d.Mat3Identity()
		if !isIdent {
			if inv, ok := wm.Mat3().Inverse(); ok {
				invM3 = inv
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			needTan := len(p.Mesh.Tangents) == len(p.Mesh.Positions) && len(p.Mesh.Tangents) > 0
			primaryRefs = append(primaryRefs, mrlxPartRef{
				mesh:        &p.Mesh,
				wm:          wm,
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
				lodRefs = append(lodRefs, mrlxPartRef{
					mesh:        &lod.Mesh,
					wm:          wm,
					invM3:       invM3,
					isIdentity:  isIdent,
					isLOD:       true,
					needTangent: lodNeedTan,
				})
			}
		}
	}

	rep.PrimitivesProcessed = len(primaryRefs)
	if len(primaryRefs) == 0 {
		return rep, nil
	}

	// Relax all primary parts together so multi-material and UV seams stay welded.
	stats := mrlxRelaxRefGroup(primaryRefs, opts, mask)
	rep.VerticesProcessed = stats.verticesProcessed
	rep.UniquePositions = stats.uniquePositions
	rep.BoundaryVerticesPinned = stats.boundaryVerticesPinned
	rep.MaxDisplacement = stats.maxDisplacement
	rep.MeanDisplacement = stats.meanDisplacement
	rep.BoundsMin = stats.boundsMin
	rep.BoundsMax = stats.boundsMax

	// Relax each LOD mesh independently so LOD topology never contaminates primary adjacency.
	for i := range lodRefs {
		mrlxRelaxRefGroup(lodRefs[i:i+1], opts, mask)
	}

	return rep, nil
}

type mrlxGroupStats struct {
	verticesProcessed      int
	uniquePositions        int
	boundaryVerticesPinned int
	maxDisplacement        float64
	meanDisplacement       float64
	boundsMin              [3]float64
	boundsMax              [3]float64
}

func mrlxRelaxRefGroup(refs []mrlxPartRef, opts MeshRelaxOptions, mask mrlxAxisMask) mrlxGroupStats {
	var stats mrlxGroupStats

	// Pass 1: weld vertices by 1e-5 quantized world position so UV and hard-edge splits share adjacency.
	keyToSpatial := make(map[mrlxPosKey]int)
	var posSum [][3]float64
	var posCount []int

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh
		n := len(m.Positions)
		ref.spatialIDs = make([]int, n)
		ref.worldPos = make([][3]float64, n)

		for i, pos := range m.Positions {
			wp := pos
			if !ref.isIdentity {
				wp = ref.wm.TransformPoint(pos)
			}
			wx, wy, wz := float64(wp.X), float64(wp.Y), float64(wp.Z)
			ref.worldPos[i] = [3]float64{wx, wy, wz}

			key := mrlxQuantizePos(wx, wy, wz)
			sid, ok := keyToSpatial[key]
			if !ok {
				sid = len(posSum)
				keyToSpatial[key] = sid
				posSum = append(posSum, [3]float64{wx, wy, wz})
				posCount = append(posCount, 1)
			} else {
				posSum[sid][0] += wx
				posSum[sid][1] += wy
				posSum[sid][2] += wz
				posCount[sid]++
			}
			ref.spatialIDs[i] = sid
		}
		stats.verticesProcessed += n
	}

	numSpatial := len(posSum)
	stats.uniquePositions = numSpatial
	if numSpatial == 0 {
		return stats
	}

	initPos := make([][3]float64, numSpatial)
	for sid := range numSpatial {
		c := float64(posCount[sid])
		initPos[sid] = [3]float64{
			posSum[sid][0] / c,
			posSum[sid][1] / c,
			posSum[sid][2] / c,
		}
	}

	// Pass 2: build welded triangle adjacency and count undirected edge incidence.
	edgeCounts := make(map[mrlxEdgeKey]int)
	for ri := range refs {
		ref := &refs[ri]
		tris := mrlxExtractTriangles(ref.mesh)
		for _, tri := range tris {
			s0 := ref.spatialIDs[tri[0]]
			s1 := ref.spatialIDs[tri[1]]
			s2 := ref.spatialIDs[tri[2]]
			if s0 == s1 || s1 == s2 || s2 == s0 {
				continue
			}
			edgeCounts[mrlxMakeEdge(s0, s1)]++
			edgeCounts[mrlxMakeEdge(s1, s2)]++
			edgeCounts[mrlxMakeEdge(s2, s0)]++
		}
	}

	neighbors := make([][]int, numSpatial)
	pinned := make([]bool, numSpatial)
	for edge, count := range edgeCounts {
		neighbors[edge.A] = append(neighbors[edge.A], edge.B)
		neighbors[edge.B] = append(neighbors[edge.B], edge.A)
		if opts.PinBoundaries && count == 1 {
			pinned[edge.A] = true
			pinned[edge.B] = true
		}
	}

	// Sort each vertex's neighbor list so floating-point summation is 100% deterministic.
	for sid := range numSpatial {
		if len(neighbors[sid]) > 1 {
			slices.Sort(neighbors[sid])
		}
		if pinned[sid] {
			stats.boundaryVerticesPinned++
		}
	}

	// Pass 3: iterative Taubin (shrink + inflate) or classic Laplacian smoothing.
	cur := make([][3]float64, numSpatial)
	copy(cur, initPos)
	scratch := make([][3]float64, numSpatial)

	lambda := opts.Factor
	mu := -lambda - mrlxTaubinMuOffset

	for range opts.Iterations {
		if opts.Method == mrlxMethodLaplacian {
			mrlxLaplacianStep(cur, scratch, neighbors, pinned, lambda, mask)
			cur, scratch = scratch, cur
		} else {
			// Taubin alternating pass: positive shrink followed by negative inflate.
			mrlxLaplacianStep(cur, scratch, neighbors, pinned, lambda, mask)
			mrlxLaplacianStep(scratch, cur, neighbors, pinned, mu, mask)
		}
	}

	spatialDelta := make([][3]float64, numSpatial)
	for sid := range numSpatial {
		if pinned[sid] {
			continue
		}
		spatialDelta[sid] = [3]float64{
			cur[sid][0] - initPos[sid][0],
			cur[sid][1] - initPos[sid][1],
			cur[sid][2] - initPos[sid][2],
		}
	}

	// Pass 4: map welded displacements back to split vertices, optionally recompute normals, and collect bounds.
	var finalMin, finalMax [3]float64
	hasFinalBounds := false
	var sumDisp, maxDisp float64
	dispCount := 0

	for ri := range refs {
		ref := &refs[ri]
		m := ref.mesh

		for i, sid := range ref.spatialIDs {
			deltaW := spatialDelta[sid]
			if deltaW[0] != 0 || deltaW[1] != 0 || deltaW[2] != 0 {
				var dlx, dly, dlz float64
				if ref.isIdentity {
					dlx, dly, dlz = deltaW[0], deltaW[1], deltaW[2]
				} else {
					dl := ref.invM3.MulVec3(math3d.Vec3{
						X: float32(deltaW[0]),
						Y: float32(deltaW[1]),
						Z: float32(deltaW[2]),
					})
					dlx, dly, dlz = float64(dl.X), float64(dl.Y), float64(dl.Z)
				}
				orig := m.Positions[i]
				m.Positions[i] = math3d.Vec3{
					X: mrlxCleanZero32(float32(float64(orig.X) + dlx)),
					Y: mrlxCleanZero32(float32(float64(orig.Y) + dly)),
					Z: mrlxCleanZero32(float32(float64(orig.Z) + dlz)),
				}
			}
		}

		if opts.RecomputeNormals {
			mrlxRecalcSmoothNormals(m)
			if ref.needTangent {
				mrlxRefreshTangents(m)
			}
		}

		for i, pos := range m.Positions {
			wp := pos
			if !ref.isIdentity {
				wp = ref.wm.TransformPoint(pos)
			}
			if mrlxIsFiniteVec3(wp) {
				w64 := [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				mrlxIncludeBounds(w64, &finalMin, &finalMax, &hasFinalBounds)
				ow := ref.worldPos[i]
				dx, dy, dz := w64[0]-ow[0], w64[1]-ow[1], w64[2]-ow[2]
				dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
				sumDisp += dist
				if dist > maxDisp {
					maxDisp = dist
				}
				dispCount++
			}
		}
	}

	stats.maxDisplacement = mrlxCleanZero64(maxDisp)
	if dispCount > 0 {
		stats.meanDisplacement = mrlxCleanZero64(sumDisp / float64(dispCount))
	}
	if hasFinalBounds {
		stats.boundsMin = mrlxCleanVec3_64(finalMin)
		stats.boundsMax = mrlxCleanVec3_64(finalMax)
	}
	return stats
}

func mrlxLaplacianStep(src, dst [][3]float64, neighbors [][]int, pinned []bool, weight float64, mask mrlxAxisMask) {
	for sid := range src {
		p := src[sid]
		nbs := neighbors[sid]
		if pinned[sid] || len(nbs) == 0 {
			dst[sid] = p
			continue
		}
		var ax, ay, az float64
		for _, nb := range nbs {
			q := src[nb]
			ax += q[0]
			ay += q[1]
			az += q[2]
		}
		invK := 1.0 / float64(len(nbs))
		ax *= invK
		ay *= invK
		az *= invK

		out := p
		if mask.x {
			out[0] = p[0] + weight*(ax-p[0])
		}
		if mask.y {
			out[1] = p[1] + weight*(ay-p[1])
		}
		if mask.z {
			out[2] = p[2] + weight*(az-p[2])
		}
		dst[sid] = out
	}
}

// RelaxMeshGLB loads inPath, applies seam-welded Taubin or Laplacian smoothing,
// updates bounds and optionally recomputes normals, and writes the resulting
// GLB atomically to outPath.
func RelaxMeshGLB(inPath, outPath string, opts MeshRelaxOptions) (MeshRelaxReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshRelaxReport{}, errors.New("meshrelax: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshRelaxReport{}, errors.New("meshrelax: output path is required")
	}
	if _, err := mrlxNormalizeOptions(&opts); err != nil {
		return MeshRelaxReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshRelaxReport{}, fmt.Errorf("meshrelax: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshRelaxReport{}, fmt.Errorf("meshrelax: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshRelaxReport{}, fmt.Errorf("meshrelax: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshRelaxReport{}, fmt.Errorf("meshrelax: load %s: %s", inPath, d.Message)
			}
		}
		return MeshRelaxReport{}, fmt.Errorf("meshrelax: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := RelaxMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshRelaxReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshRelaxReport{}, fmt.Errorf("meshrelax: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshRelaxReport{}, fmt.Errorf("meshrelax: mkdir: %w", err)
	}
	if err := mrlxWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshRelaxReport{}, fmt.Errorf("meshrelax: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Geometry, normal recalculation, and utility helpers ---

func mrlxNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mrlxQuantizePos(x, y, z float64) mrlxPosKey {
	return mrlxPosKey{
		X: int64(math.Round(x * mrlxWeldScale)),
		Y: int64(math.Round(y * mrlxWeldScale)),
		Z: int64(math.Round(z * mrlxWeldScale)),
	}
}

func mrlxMakeEdge(a, b int) mrlxEdgeKey {
	if a < b {
		return mrlxEdgeKey{A: a, B: b}
	}
	return mrlxEdgeKey{A: b, B: a}
}

func mrlxExtractTriangles(m *render3d.Mesh) [][3]int {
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

func mrlxTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	e1x, e1y, e1z := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	e2x, e2y, e2z := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := e1y*e2z - e1z*e2y
	cy := e1z*e2x - e1x*e2z
	cz := e1x*e2y - e1y*e2x
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mrlxEps || !mrlxIsFiniteFloat(l) {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mrlxCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= mrlxEps || lv <= mrlxEps {
		return 0
	}
	dot := (ux*vx + uy*vy + uz*vz) / (lu * lv)
	if dot < -1 {
		dot = -1
	} else if dot > 1 {
		dot = 1
	}
	return math.Acos(dot)
}

func mrlxRecalcSmoothNormals(m *render3d.Mesh) {
	tris := mrlxExtractTriangles(m)
	n := len(m.Positions)
	if n == 0 || len(tris) == 0 {
		return
	}

	vertToSpatial := make([]int, n)
	keyToSpatial := make(map[mrlxPosKey]int, n)
	nextSpatial := 0
	for i, p := range m.Positions {
		key := mrlxQuantizePos(float64(p.X), float64(p.Y), float64(p.Z))
		if sid, ok := keyToSpatial[key]; ok {
			vertToSpatial[i] = sid
		} else {
			keyToSpatial[key] = nextSpatial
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
		fn, area := mrlxTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mrlxCornerAngle(p0, p1, p2),
			mrlxCornerAngle(p1, p2, p0),
			mrlxCornerAngle(p2, p0, p1),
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
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mrlxEps {
			groupNorm[s] = math3d.Vec3{
				X: mrlxCleanZero32(float32(sx / l)),
				Y: mrlxCleanZero32(float32(sy / l)),
				Z: mrlxCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mrlxCleanZero32(float32(fn[0])),
				Y: mrlxCleanZero32(float32(fn[1])),
				Z: mrlxCleanZero32(float32(fn[2])),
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

func mrlxRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
}

func mrlxIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mrlxIsFiniteVec3(v math3d.Vec3) bool {
	return mrlxIsFiniteFloat(float64(v.X)) &&
		mrlxIsFiniteFloat(float64(v.Y)) &&
		mrlxIsFiniteFloat(float64(v.Z))
}

func mrlxCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mrlxCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mrlxCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mrlxCleanZero64(v[0]),
		mrlxCleanZero64(v[1]),
		mrlxCleanZero64(v[2]),
	}
}

func mrlxIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mrlxWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshrelax-*.tmp")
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
