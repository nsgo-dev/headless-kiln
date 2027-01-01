package authormeshdecimate

import (
	"container/heap"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/atomicfile"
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
	mdcmDefaultRatio   = 0.5
	mdcmMinRatio       = 0.01
	mdcmMaxRatio       = 1.0
	mdcmWeldScale      = 1e5
	mdcmEps            = 1e-12
	mdcmBoundaryWeight = 1000.0
	mdcmMinNormalDot   = 0.1
)

// MeshDecimateOptions configures DecimateMeshBuilt and DecimateMeshGLB.
type MeshDecimateOptions struct {
	// Ratio is the target fraction of original triangles to retain in [0.01, 1.0] (default 0.5).
	// Ignored when TargetTris > 0.
	Ratio float64
	// TargetTris is an optional explicit target triangle count (>= 0).
	// When > 0, it overrides Ratio.
	TargetTris int
	// MaxError is an optional maximum quadric error threshold (>= 0).
	// When > 0, decimation stops early once the cheapest remaining collapse exceeds MaxError.
	MaxError float64
	// PreserveBorders locks open boundary edges and adds boundary wall quadrics
	// so terrain tiles and open skirts keep crisp perimeters (default true).
	PreserveBorders bool
	// RecomputeNormals recomputes smooth weighted vertex normals after decimation (default true).
	RecomputeNormals bool
	// Symmetry is Blender's Collapse "Symmetry" axis, x, y or z: each collapse and its mirror image across the mesh's local plane run together, so a mirror-symmetric mesh stays symmetric. Empty disables it.
	Symmetry string
	// VGroup is a per-vertex weight channel, joint:<name> or color:r|g|b|a; weighted vertices resist collapse, their cost scaled by 1 + VGroupFactor*(w0+w1).
	VGroup string
	// VGroupFactor is the strength of VGroup (Blender's vertex group factor, default 1).
	VGroupFactor float64
	// InvertVGroup uses 1 - w for the VGroup weights.
	InvertVGroup bool
	// AttrWeight > 0 adds UV, normal and vertex colour quadrics (Hoppe 1999) to the cost: an attribute error of 1% of its range costs as much as moving the surface 1% of the mesh's diagonal at weight 1. It also locks UV and colour seams and part (material) borders unless AllowSeams.
	AttrWeight float64
	// AllowSeams lets attribute-aware collapses cross UV seams and part borders.
	AllowSeams bool
	// LockPartBorders keeps every vertex at a position another part also has a vertex at, so parts that meet stay joined along the same edges whatever the attribute options.
	LockPartBorders bool
}

// DefaultMeshDecimateOptions returns the default QEM decimation options.
func DefaultMeshDecimateOptions() MeshDecimateOptions {
	return MeshDecimateOptions{
		Ratio:            mdcmDefaultRatio,
		TargetTris:       0,
		MaxError:         0,
		PreserveBorders:  true,
		RecomputeNormals: true,
		VGroupFactor:     1,
	}
}

// MeshDecimateReport summarizes a DecimateMeshBuilt or DecimateMeshGLB run.
type MeshDecimateReport struct {
	// Warnings name the clips that lost their shape keys.
	Warnings            []diag.Diagnostic `json:"-" yaml:"-" xml:"-"`
	Input               string            `json:"input,omitempty"`
	Output              string            `json:"output,omitempty"`
	PrimitivesProcessed int               `json:"primitivesProcessed"`
	VerticesBefore      int               `json:"verticesBefore"`
	VerticesAfter       int               `json:"verticesAfter"`
	TrianglesBefore     int               `json:"trianglesBefore"`
	TrianglesAfter      int               `json:"trianglesAfter"`
	ReductionRatio      float64           `json:"reductionRatio"`
	EdgesCollapsed      int               `json:"edgesCollapsed"`
	MaxCollapseError    float64           `json:"maxCollapseError"`
	LockedVertices      int               `json:"lockedVertices,omitempty"`
	BoundsMin           [3]float64        `json:"boundsMin"`
	BoundsMax           [3]float64        `json:"boundsMax"`
}

type mdcmPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mdcmEdge struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type mdcmTriKey struct {
	a, b, c int
}

type mdcmOutVertKey struct {
	spatial int
	attr    int
}

// mdcmQuadric stores a symmetric 4x4 Garland-Heckbert quadric matrix in upper-triangular order:
// [a00, a01, a02, a03, a11, a12, a13, a22, a23, a33].
type mdcmQuadric [10]float64

func mdcmPlaneQuadric(a, b, c, d, w float64) mdcmQuadric {
	return mdcmQuadric{
		w * a * a, w * a * b, w * a * c, w * a * d,
		w * b * b, w * b * c, w * b * d,
		w * c * c, w * c * d,
		w * d * d,
	}
}

func (q *mdcmQuadric) Add(o mdcmQuadric) {
	for i := range 10 {
		q[i] += o[i]
	}
}

func mdcmAddQuadrics(a, b mdcmQuadric) mdcmQuadric {
	var out mdcmQuadric
	for i := range 10 {
		out[i] = a[i] + b[i]
	}
	return out
}

func (q mdcmQuadric) Eval(p [3]float64) float64 {
	x, y, z := p[0], p[1], p[2]
	val := q[0]*x*x + 2*q[1]*x*y + 2*q[2]*x*z + 2*q[3]*x +
		q[4]*y*y + 2*q[5]*y*z + 2*q[6]*y +
		q[7]*z*z + 2*q[8]*z +
		q[9]
	if val < 0 {
		return 0
	}
	return val
}

// solve solves the 3x3 upper-left linear system A*p = -b for the optimal collapse point.
func (q mdcmQuadric) Solve() ([3]float64, bool) {
	a00, a01, a02 := q[0], q[1], q[2]
	a11, a12 := q[4], q[5]
	a22 := q[7]

	// Cofactors of the symmetric 3x3 matrix.
	c00 := a11*a22 - a12*a12
	c01 := -(a01*a22 - a12*a02)
	c02 := a01*a12 - a11*a02
	det := a00*c00 + a01*c01 + a02*c02
	if math.Abs(det) <= mdcmEps {
		return [3]float64{}, false
	}

	c11 := a00*a22 - a02*a02
	c12 := -(a00*a12 - a01*a02)
	c22 := a00*a11 - a01*a01

	b0, b1, b2 := -q[3], -q[6], -q[8]
	invDet := 1.0 / det
	px := (c00*b0 + c01*b1 + c02*b2) * invDet
	py := (c01*b0 + c11*b1 + c12*b2) * invDet
	pz := (c02*b0 + c12*b1 + c22*b2) * invDet
	if !mdcmIsFiniteFloat(px) || !mdcmIsFiniteFloat(py) || !mdcmIsFiniteFloat(pz) {
		return [3]float64{}, false
	}
	return [3]float64{px, py, pz}, true
}

type mdcmCollapse struct {
	v0, v1     int
	rev0, rev1 int
	err        float64
	pos        [3]float64
	t          float64
}

type mdcmHeap []mdcmCollapse

func (h mdcmHeap) Len() int { return len(h) }

func (h mdcmHeap) Less(i, j int) bool {
	if h[i].err != h[j].err {
		return h[i].err < h[j].err
	}
	if h[i].v0 != h[j].v0 {
		return h[i].v0 < h[j].v0
	}
	return h[i].v1 < h[j].v1
}

func (h mdcmHeap) Swap(i, j int) { h[i], h[j] = h[j], h[i] }

func (h *mdcmHeap) Push(x any) { *h = append(*h, x.(mdcmCollapse)) }

func (h *mdcmHeap) Pop() any {
	old := *h
	n := len(old)
	item := old[n-1]
	*h = old[:n-1]
	return item
}

type mdcmTri struct {
	v     [3]int
	a     [3]int
	alive bool
}

type mdcmAttrPool struct {
	hasNormals      bool
	hasUVs          bool
	hasUV2s         bool
	hasColors       bool
	hasLinearColors bool
	hasSkin         bool

	normals      []math3d.Vec3
	uvs          []math3d.Vec2
	uv2s         []math3d.Vec2
	colors       []core.Color
	linearColors []math3d.Vec4
	skinJoints   [][4]uint16
	skinWeights  []math3d.Vec4
}

func (p *mdcmAttrPool) blendInto(dst, src int, t float64) {
	if dst == src {
		return
	}
	w0 := 1.0 - t
	w1 := t
	if p.hasNormals {
		na, nb := p.normals[dst], p.normals[src]
		nx := w0*float64(na.X) + w1*float64(nb.X)
		ny := w0*float64(na.Y) + w1*float64(nb.Y)
		nz := w0*float64(na.Z) + w1*float64(nb.Z)
		if l := math.Sqrt(nx*nx + ny*ny + nz*nz); l > mdcmEps {
			p.normals[dst] = math3d.Vec3{
				X: mdcmCleanZero32(float32(nx / l)),
				Y: mdcmCleanZero32(float32(ny / l)),
				Z: mdcmCleanZero32(float32(nz / l)),
			}
		}
	}
	if p.hasUVs {
		ua, ub := p.uvs[dst], p.uvs[src]
		p.uvs[dst] = math3d.Vec2{
			X: mdcmCleanZero32(float32(w0*float64(ua.X) + w1*float64(ub.X))),
			Y: mdcmCleanZero32(float32(w0*float64(ua.Y) + w1*float64(ub.Y))),
		}
	}
	if p.hasUV2s {
		ua, ub := p.uv2s[dst], p.uv2s[src]
		p.uv2s[dst] = math3d.Vec2{
			X: mdcmCleanZero32(float32(w0*float64(ua.X) + w1*float64(ub.X))),
			Y: mdcmCleanZero32(float32(w0*float64(ua.Y) + w1*float64(ub.Y))),
		}
	}
	if p.hasColors {
		ca, cb := uint32(p.colors[dst]), uint32(p.colors[src])
		r := uint32(math.Round(w0*float64((ca>>24)&0xff) + w1*float64((cb>>24)&0xff)))
		g := uint32(math.Round(w0*float64((ca>>16)&0xff) + w1*float64((cb>>16)&0xff)))
		b := uint32(math.Round(w0*float64((ca>>8)&0xff) + w1*float64((cb>>8)&0xff)))
		a := uint32(math.Round(w0*float64(ca&0xff) + w1*float64(cb&0xff)))
		p.colors[dst] = core.Color((min(r, 255) << 24) | (min(g, 255) << 16) | (min(b, 255) << 8) | min(a, 255))
	}
	if p.hasLinearColors {
		ca, cb := p.linearColors[dst], p.linearColors[src]
		p.linearColors[dst] = math3d.Vec4{
			X: mdcmCleanZero32(float32(w0*float64(ca.X) + w1*float64(cb.X))),
			Y: mdcmCleanZero32(float32(w0*float64(ca.Y) + w1*float64(cb.Y))),
			Z: mdcmCleanZero32(float32(w0*float64(ca.Z) + w1*float64(cb.Z))),
			W: mdcmCleanZero32(float32(w0*float64(ca.W) + w1*float64(cb.W))),
		}
	}
	if p.hasSkin {
		p.skinJoints[dst], p.skinWeights[dst] = mdcmBlendSkin(
			p.skinJoints[dst], p.skinWeights[dst],
			p.skinJoints[src], p.skinWeights[src],
			w0, w1,
		)
	}
}

func mdcmNormalizeOptions(o *MeshDecimateOptions) error {
	if o.TargetTris < 0 {
		return fmt.Errorf("meshdecimate: target-tris must be >= 0, got %d", o.TargetTris)
	}
	if !mdcmIsFiniteFloat(o.Ratio) {
		return fmt.Errorf("meshdecimate: ratio must be finite, got %v", o.Ratio)
	}
	if o.TargetTris == 0 {
		if o.Ratio < mdcmMinRatio || o.Ratio > mdcmMaxRatio {
			return fmt.Errorf("meshdecimate: ratio must be in [%.2f, %.2f], got %v", mdcmMinRatio, mdcmMaxRatio, o.Ratio)
		}
	} else if o.Ratio != 0 && (o.Ratio < mdcmMinRatio || o.Ratio > mdcmMaxRatio) {
		return fmt.Errorf("meshdecimate: ratio must be in [%.2f, %.2f], got %v", mdcmMinRatio, mdcmMaxRatio, o.Ratio)
	}
	if !mdcmIsFiniteFloat(o.MaxError) || o.MaxError < 0 {
		return fmt.Errorf("meshdecimate: max-error must be finite and >= 0, got %v", o.MaxError)
	}
	return mdcmNormalizeCollapseOptions(o)
}

type mdcmPartRef struct {
	d        *scenemodel.Drawable
	part     *scenemodel.Part
	wm       math3d.Mat4
	isIdent  bool
	triCount int
}

// DecimateMeshBuilt applies Garland-Heckbert QEM edge-collapse decimation to all
// visible drawable parts in b in place.
func DecimateMeshBuilt(b *scenemodel.Built, opts MeshDecimateOptions) (MeshDecimateReport, error) {
	if b == nil {
		return MeshDecimateReport{}, errors.New("meshdecimate: nil built scene")
	}
	if err := mdcmNormalizeOptions(&opts); err != nil {
		return MeshDecimateReport{}, err
	}

	ident := math3d.Mat4Identity()
	var parts []mdcmPartRef
	totalTris := 0
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mdcmNodeVisible(d.Node) {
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
			tc := len(mdcmExtractTriangles(&p.Mesh))
			parts = append(parts, mdcmPartRef{
				d:        d,
				part:     p,
				wm:       wm,
				isIdent:  isIdent,
				triCount: tc,
			})
			totalTris += tc
		}
	}

	partTargets := mdcmComputePartTargets(parts, totalTris, opts)
	exts, err := mdcmBuildExts(parts, opts)
	if err != nil {
		return MeshDecimateReport{}, err
	}

	var rep MeshDecimateReport
	var bMin, bMax [3]float64
	hasBounds := false

	for i, ref := range parts {
		p := ref.part
		vBefore, tBefore, vAfter, tAfter, collapsed, maxErr := mdcmDecimateMesh(&p.Mesh, &p.VertexColors, p.Skin, partTargets[i], opts, exts.Part(i))
		if e := exts.Part(i); e != nil {
			rep.LockedVertices += e.locked
		}
		rep.PrimitivesProcessed++
		rep.VerticesBefore += vBefore
		rep.TrianglesBefore += tBefore
		rep.VerticesAfter += vAfter
		rep.TrianglesAfter += tAfter
		rep.EdgesCollapsed += collapsed
		if maxErr > rep.MaxCollapseError {
			rep.MaxCollapseError = maxErr
		}

		for _, pos := range p.Mesh.Positions {
			wp := pos
			if !ref.isIdent {
				wp = ref.wm.TransformPoint(pos)
			}
			if mdcmIsFiniteVec3(wp) {
				mdcmIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &bMin, &bMax, &hasBounds)
			}
		}

		for li := range p.LODs {
			lod := &p.LODs[li]
			if len(lod.Mesh.Positions) == 0 {
				continue
			}
			lodTris := len(mdcmExtractTriangles(&lod.Mesh))
			lodTarget := mdcmSingleTarget(lodTris, opts)
			mdcmDecimateMesh(&lod.Mesh, nil, lod.Skin, lodTarget, opts, exts.lod(i, li))
		}
	}

	if rep.TrianglesBefore > 0 {
		rep.ReductionRatio = mdcmCleanZero64(float64(rep.TrianglesAfter) / float64(rep.TrianglesBefore))
	} else {
		rep.ReductionRatio = 1.0
	}
	rep.MaxCollapseError = mdcmCleanZero64(rep.MaxCollapseError)
	if hasBounds {
		rep.BoundsMin = mdcmCleanVec3_64(bMin)
		rep.BoundsMax = mdcmCleanVec3_64(bMax)
	}
	return rep, nil
}

// DecimateMeshGLB loads inPath, applies QEM edge-collapse decimation, updates
// normals and bounds, and writes the resulting GLB atomically to outPath.
func DecimateMeshGLB(inPath, outPath string, opts MeshDecimateOptions) (MeshDecimateReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshDecimateReport{}, errors.New("meshdecimate: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshDecimateReport{}, errors.New("meshdecimate: output path is required")
	}
	if err := mdcmNormalizeOptions(&opts); err != nil {
		return MeshDecimateReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshDecimateReport{}, fmt.Errorf("meshdecimate: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshDecimateReport{}, fmt.Errorf("meshdecimate: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshDecimateReport{}, fmt.Errorf("meshdecimate: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshDecimateReport{}, fmt.Errorf("meshdecimate: load %s: %s", inPath, d.Message)
			}
		}
		return MeshDecimateReport{}, fmt.Errorf("meshdecimate: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	decimate := DecimateMeshBuilt
	if mdcmPainted(sc.Built, opts) {
		decimate = mdcmDecimatePainted
	}
	rep, err := decimate(sc.Built, opts)
	if err != nil {
		return MeshDecimateReport{}, err
	}

	rep.Warnings = scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "meshdecimate")
	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshDecimateReport{}, fmt.Errorf("meshdecimate: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshDecimateReport{}, fmt.Errorf("meshdecimate: mkdir: %w", err)
	}
	if err := mdcmWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshDecimateReport{}, fmt.Errorf("meshdecimate: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mdcmSingleTarget(triCount int, opts MeshDecimateOptions) int {
	if triCount <= 0 {
		return 0
	}
	if opts.TargetTris > 0 {
		if opts.TargetTris >= triCount {
			return triCount
		}
		return opts.TargetTris
	}
	if opts.Ratio >= 1.0 {
		return triCount
	}
	t := int(math.Floor(float64(triCount) * opts.Ratio))
	if t < 1 {
		t = 1
	}
	return t
}

func mdcmComputePartTargets(parts []mdcmPartRef, totalTris int, opts MeshDecimateOptions) []int {
	targets := make([]int, len(parts))
	if len(parts) == 0 {
		return targets
	}
	if opts.TargetTris <= 0 || len(parts) == 1 || totalTris <= opts.TargetTris {
		for i, ref := range parts {
			targets[i] = mdcmSingleTarget(ref.triCount, opts)
		}
		return targets
	}

	assigned := 0
	for i, ref := range parts {
		if ref.triCount == 0 {
			continue
		}
		t := int(math.Round(float64(opts.TargetTris) * float64(ref.triCount) / float64(totalTris)))
		if t < 1 {
			t = 1
		}
		if t > ref.triCount {
			t = ref.triCount
		}
		targets[i] = t
		assigned += t
	}
	// Adjust rounding residual deterministically across parts with headroom.
	for assigned > opts.TargetTris {
		changed := false
		for i := range parts {
			if targets[i] > 1 && assigned > opts.TargetTris {
				targets[i]--
				assigned--
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	for assigned < opts.TargetTris {
		changed := false
		for i, ref := range parts {
			if targets[i] < ref.triCount && assigned < opts.TargetTris {
				targets[i]++
				assigned++
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	return targets
}

func mdcmDecimateMesh(m *render3d.Mesh, partVColors *[]math3d.Vec4, skin *scenemodel.PartSkin, targetTris int, opts MeshDecimateOptions, ext *mdcmExt) (vBefore, tBefore, vAfter, tAfter, collapsed int, maxErr float64) {
	origN := len(m.Positions)
	rawTris := mdcmExtractTriangles(m)
	vBefore = origN
	tBefore = len(rawTris)
	if origN == 0 || len(rawTris) == 0 {
		return vBefore, tBefore, origN, len(rawTris), 0, 0
	}

	hadTangents := len(m.Tangents) == origN && len(m.Tangents) > 0
	hadNormals := len(m.Normals) == origN && len(m.Normals) > 0
	hasPartVC := partVColors != nil && len(*partVColors) == origN
	hasMeshLC := len(m.LinearColors) == origN

	// Fast path: nothing to collapse.
	if targetTris >= len(rawTris) {
		if opts.RecomputeNormals {
			mdcmRecalcSmoothNormals(m)
			if hadTangents {
				mdcmRefreshTangents(m)
			}
		}
		return vBefore, tBefore, len(m.Positions), len(rawTris), 0, 0
	}

	// Build attribute pool indexed by original vertex index.
	pool := mdcmAttrPool{
		hasNormals:      hadNormals,
		hasUVs:          len(m.UVs) == origN,
		hasUV2s:         len(m.UV2s) == origN,
		hasColors:       len(m.Colors) == origN,
		hasLinearColors: hasPartVC || hasMeshLC,
		hasSkin:         skin != nil && len(skin.Joints) == origN && len(skin.Weights) == origN,
	}
	if pool.hasNormals {
		pool.normals = append([]math3d.Vec3(nil), m.Normals...)
	}
	if pool.hasUVs {
		pool.uvs = append([]math3d.Vec2(nil), m.UVs...)
	}
	if pool.hasUV2s {
		pool.uv2s = append([]math3d.Vec2(nil), m.UV2s...)
	}
	if pool.hasColors {
		pool.colors = append([]core.Color(nil), m.Colors...)
	}
	if hasPartVC {
		pool.linearColors = append([]math3d.Vec4(nil), (*partVColors)...)
	} else if hasMeshLC {
		pool.linearColors = append([]math3d.Vec4(nil), m.LinearColors...)
	}
	if pool.hasSkin {
		pool.skinJoints = append([][4]uint16(nil), skin.Joints...)
		pool.skinWeights = append([]math3d.Vec4(nil), skin.Weights...)
	}

	// Weld coincident vertex positions into spatial vertices.
	spatialID, spatialPos := mdcmWeldPositions(m.Positions)
	sCount := len(spatialPos)

	// Build triangle list and spatial adjacency.
	tris := make([]mdcmTri, 0, len(rawTris))
	vertTris := make([][]int, sCount)
	edgeTriCount := make(map[mdcmEdge]int, len(rawTris)*3/2)
	edgeFirstTri := make(map[mdcmEdge]int, len(rawTris)*3/2)

	for _, rt := range rawTris {
		s0, s1, s2 := spatialID[rt[0]], spatialID[rt[1]], spatialID[rt[2]]
		if s0 == s1 || s1 == s2 || s2 == s0 {
			continue
		}
		ti := len(tris)
		tris = append(tris, mdcmTri{
			v:     [3]int{s0, s1, s2},
			a:     [3]int{int(rt[0]), int(rt[1]), int(rt[2])},
			alive: true,
		})
		vertTris[s0] = append(vertTris[s0], ti)
		vertTris[s1] = append(vertTris[s1], ti)
		vertTris[s2] = append(vertTris[s2], ti)

		for _, e := range [3]mdcmEdge{mdcmMakeEdge(s0, s1), mdcmMakeEdge(s1, s2), mdcmMakeEdge(s2, s0)} {
			if edgeTriCount[e] == 0 {
				edgeFirstTri[e] = ti
			}
			edgeTriCount[e]++
		}
	}

	liveTris := len(tris)
	if liveTris == 0 || targetTris >= liveTris {
		return vBefore, tBefore, origN, tBefore, 0, 0
	}

	// Compute per-vertex fundamental quadrics from adjacent triangle planes.
	quadrics := make([]mdcmQuadric, sCount)
	triNormals := make([][3]float64, len(tris))
	for ti, tri := range tris {
		p0, p1, p2 := spatialPos[tri.v[0]], spatialPos[tri.v[1]], spatialPos[tri.v[2]]
		fn, area := mdcmTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		triNormals[ti] = fn
		d := -(fn[0]*p0[0] + fn[1]*p0[1] + fn[2]*p0[2])
		q := mdcmPlaneQuadric(fn[0], fn[1], fn[2], d, 1.0)
		quadrics[tri.v[0]].Add(q)
		quadrics[tri.v[1]].Add(q)
		quadrics[tri.v[2]].Add(q)
	}

	// Detect open boundary edges and add perpendicular boundary wall quadrics.
	isBoundary := make([]bool, sCount)
	edges := make([]mdcmEdge, 0, len(edgeTriCount))
	for e := range edgeTriCount {
		edges = append(edges, e)
	}
	sort.Slice(edges, func(i, j int) bool {
		if edges[i].A != edges[j].A {
			return edges[i].A < edges[j].A
		}
		return edges[i].B < edges[j].B
	})

	for _, e := range edges {
		if edgeTriCount[e] == 1 {
			isBoundary[e.A] = true
			isBoundary[e.B] = true
			if opts.PreserveBorders {
				ti := edgeFirstTri[e]
				fn := triNormals[ti]
				pa, pb := spatialPos[e.A], spatialPos[e.B]
				ex, ey, ez := pb[0]-pa[0], pb[1]-pa[1], pb[2]-pa[2]
				// Wall normal perpendicular to both edge and triangle normal.
				wx := ey*fn[2] - ez*fn[1]
				wy := ez*fn[0] - ex*fn[2]
				wz := ex*fn[1] - ey*fn[0]
				if wl := math.Sqrt(wx*wx + wy*wy + wz*wz); wl > mdcmEps {
					wx /= wl
					wy /= wl
					wz /= wl
					wd := -(wx*pa[0] + wy*pa[1] + wz*pa[2])
					wq := mdcmPlaneQuadric(wx, wy, wz, wd, mdcmBoundaryWeight)
					quadrics[e.A].Add(wq)
					quadrics[e.B].Add(wq)
				}
			}
		}
	}

	alive := make([]bool, sCount)
	for i := range alive {
		alive[i] = true
	}
	rev := make([]int, sCount)

	// The Blender Collapse options (symmetry, vertex group, attribute-aware cost, seam locks) live in xs; nil keeps the plain geometric path.
	xs := newMdcmExtState(ext, m, &pool, spatialID, spatialPos, tris, isBoundary, opts.PreserveBorders)
	eval := func(a, b int) (mdcmCollapse, bool) {
		if xs == nil {
			return mdcmEvalCollapse(a, b, rev, spatialPos, quadrics, isBoundary, opts.PreserveBorders, nil)
		}
		return xs.Eval(a, b, rev, spatialPos, quadrics)
	}

	// Initialize deterministic min-heap of candidate edge collapses.
	pq := make(mdcmHeap, 0, len(edges))
	for _, e := range edges {
		if c, ok := eval(e.A, e.B); ok {
			pq = append(pq, c)
		}
	}
	heap.Init(&pq)

	// execute merges v1 into v0 at pos; undo, when non-nil, records the state it changes so a failed mirror collapse can be rolled back.
	execute := func(v0, v1 int, pos [3]float64, t float64, undo *mdcmUndo) {
		if undo != nil {
			undo.capture(v0, v1, tris, vertTris, spatialPos, quadrics, isBoundary, rev, liveTris, xs)
		}
		p0, p1 := spatialPos[v0], spatialPos[v1]
		attrRemap := make(map[int]int, 4)
		blendedDst := make(map[int]bool, 4)

		for _, ti := range vertTris[v0] {
			t0 := &tris[ti]
			if !t0.alive {
				continue
			}
			i0, i1 := mdcmTriCorner(t0.v, v0), mdcmTriCorner(t0.v, v1)
			if i0 >= 0 && i1 >= 0 {
				a0, a1 := t0.a[i0], t0.a[i1]
				if a0 != a1 {
					if _, exists := attrRemap[a1]; !exists {
						attrRemap[a1] = a0
						if !blendedDst[a0] {
							if undo != nil {
								undo.saveAttr(&pool, a0)
							}
							pool.blendInto(a0, a1, t)
							blendedDst[a0] = true
						}
					}
				}
				t0.alive = false
				liveTris--
			}
		}

		// Update v0 state and retire v1.
		spatialPos[v0] = pos
		quadrics[v0].Add(quadrics[v1])
		isBoundary[v0] = isBoundary[v0] || isBoundary[v1]
		rev[v0]++
		alive[v1] = false

		// Redirect surviving triangles from v1 to v0 and compact v0's incident triangle list.
		seenTri := make(map[int]bool, len(vertTris[v0])+len(vertTris[v1]))
		nextIncident := make([]int, 0, len(vertTris[v0])+len(vertTris[v1]))
		for _, ti := range vertTris[v0] {
			if !tris[ti].alive || seenTri[ti] {
				continue
			}
			seenTri[ti] = true
			for c := range 3 {
				if mapped, ok := attrRemap[tris[ti].a[c]]; ok {
					tris[ti].a[c] = mapped
				}
			}
			nextIncident = append(nextIncident, ti)
		}
		fromV1 := len(nextIncident)
		for _, ti := range vertTris[v1] {
			t1 := &tris[ti]
			if !t1.alive || seenTri[ti] {
				continue
			}
			for c := range 3 {
				if t1.v[c] == v1 {
					t1.v[c] = v0
				}
				if mapped, ok := attrRemap[t1.a[c]]; ok {
					t1.a[c] = mapped
				}
			}
			// Guard against any degenerate triangle.
			if t1.v[0] == t1.v[1] || t1.v[1] == t1.v[2] || t1.v[2] == t1.v[0] {
				t1.alive = false
				liveTris--
				continue
			}
			seenTri[ti] = true
			nextIncident = append(nextIncident, ti)
		}
		vertTris[v0] = nextIncident
		vertTris[v1] = nil
		if xs != nil {
			xs.merged(v0, v1, p0, p1, pos, attrRemap, nextIncident, fromV1, tris, &pool, undo)
		}
	}

	// Push updated collapse candidates for all edges incident to v0 in deterministic order.
	pushNeighbors := func(v0 int) {
		nbSet := make(map[int]struct{}, len(vertTris[v0])*2)
		for _, ti := range vertTris[v0] {
			tv := tris[ti].v
			for c := range 3 {
				u := tv[c]
				if u != v0 && alive[u] {
					nbSet[u] = struct{}{}
				}
			}
		}
		nbs := make([]int, 0, len(nbSet))
		for u := range nbSet {
			nbs = append(nbs, u)
		}
		sort.Ints(nbs)
		for _, u := range nbs {
			a, b := v0, u
			if a > b {
				a, b = b, a
			}
			if c, ok := eval(a, b); ok {
				heap.Push(&pq, c)
			}
		}
	}

	canCollapse := func(a, b int, pos [3]float64) bool {
		return mdcmCanCollapse(a, b, pos, tris, vertTris, spatialPos, liveTris) && (xs == nil || xs.keepsFixed(a, b, tris, vertTris))
	}

	// Main QEM collapse loop.
	for liveTris > targetTris && pq.Len() > 0 {
		item := heap.Pop(&pq).(mdcmCollapse)
		v0, v1 := item.v0, item.v1
		if !alive[v0] || !alive[v1] || rev[v0] != item.rev0 || rev[v1] != item.rev1 {
			continue
		}
		if opts.MaxError > 0 && item.err > opts.MaxError {
			break
		}
		if opts.PreserveBorders && isBoundary[v0] && isBoundary[v1] {
			continue
		}
		if xs != nil && xs.fixed != nil && xs.fixed[v0] && xs.fixed[v1] {
			continue
		}

		if xs == nil || xs.axis < 0 {
			// Verify edge (v0, v1) still exists and check topology + foldover constraints.
			if !canCollapse(v0, v1, item.pos) {
				continue
			}
			execute(v0, v1, item.pos, item.t, nil)
			collapsed++
			if item.err > maxErr {
				maxErr = item.err
			}
			pushNeighbors(v0)
			continue
		}

		// Symmetry: collapse the edge and its mirror image together so the result stays mirror-symmetric.
		m0, m1 := xs.mirror[v0], xs.mirror[v1]
		pos, t := item.pos, item.t
		if m0 < 0 || m1 < 0 {
			if !canCollapse(v0, v1, pos) {
				continue
			}
			execute(v0, v1, pos, t, nil)
			xs.unpair(v0, v1, m0, m1)
			collapsed++
			maxErr = max(maxErr, item.err)
			pushNeighbors(v0)
			continue
		}
		self := (m0 == v0 && m1 == v1) || (m0 == v1 && m1 == v0)
		shares := m0 == v0 || m0 == v1 || m1 == v0 || m1 == v1
		if shares {
			// Both halves end at one vertex, which must lie on the mirror plane.
			if math.Abs(pos[xs.axis]) > mdcmSymTol && (xs.isFixed(v0) || xs.isFixed(v1)) {
				continue
			}
			pos[xs.axis] = 0
			if m0 == v1 {
				t = 0.5
			}
		}
		if !canCollapse(v0, v1, pos) {
			continue
		}
		if self {
			execute(v0, v1, pos, t, nil)
			xs.mirror[v0] = v0
			collapsed++
			maxErr = max(maxErr, item.err)
			pushNeighbors(v0)
			continue
		}
		var undo mdcmUndo
		execute(v0, v1, pos, t, &undo)
		a, b := xs.Find(m0), xs.Find(m1)
		t2 := t
		if a > b {
			a, b = b, a
			t2 = 1 - t
		}
		pos2 := pos
		pos2[xs.axis] = -pos2[xs.axis]
		if a == b || !alive[a] || !alive[b] || !canCollapse(a, b, pos2) {
			liveTris = undo.Restore(tris, vertTris, spatialPos, quadrics, isBoundary, rev, alive, &pool, xs)
			continue
		}
		execute(a, b, pos2, t2, nil)
		xs.mirror[v0], xs.mirror[a] = a, v0
		collapsed += 2
		maxErr = max(maxErr, item.err)
		pushNeighbors(v0)
		if a != v0 {
			pushNeighbors(a)
		}
	}

	// Emit compacted output mesh.
	outVertIndex := make(map[mdcmOutVertKey]uint32, origN)
	var outPositions []math3d.Vec3
	var outNormals []math3d.Vec3
	var outUVs []math3d.Vec2
	var outUV2s []math3d.Vec2
	var outColors []core.Color
	var outLinearColors []math3d.Vec4
	var outSkinJoints [][4]uint16
	var outSkinWeights []math3d.Vec4
	outIndices := make([]uint32, 0, liveTris*3)

	getOutVert := func(sv, av int) uint32 {
		key := mdcmOutVertKey{spatial: sv, attr: av}
		if idx, ok := outVertIndex[key]; ok {
			return idx
		}
		idx := uint32(len(outPositions))
		outVertIndex[key] = idx
		p := spatialPos[sv]
		outPositions = append(outPositions, math3d.Vec3{
			X: mdcmCleanZero32(float32(p[0])),
			Y: mdcmCleanZero32(float32(p[1])),
			Z: mdcmCleanZero32(float32(p[2])),
		})
		if pool.hasNormals {
			outNormals = append(outNormals, pool.normals[av])
		}
		if pool.hasUVs {
			outUVs = append(outUVs, pool.uvs[av])
		}
		if pool.hasUV2s {
			outUV2s = append(outUV2s, pool.uv2s[av])
		}
		if pool.hasColors {
			outColors = append(outColors, pool.colors[av])
		}
		if pool.hasLinearColors {
			outLinearColors = append(outLinearColors, pool.linearColors[av])
		}
		if pool.hasSkin {
			outSkinJoints = append(outSkinJoints, pool.skinJoints[av])
			outSkinWeights = append(outSkinWeights, pool.skinWeights[av])
		}
		return idx
	}

	for _, t := range tris {
		if !t.alive {
			continue
		}
		i0 := getOutVert(t.v[0], t.a[0])
		i1 := getOutVert(t.v[1], t.a[1])
		i2 := getOutVert(t.v[2], t.a[2])
		if i0 == i1 || i1 == i2 || i2 == i0 {
			continue
		}
		outIndices = append(outIndices, i0, i1, i2)
	}

	m.Positions = outPositions
	m.Indices, m.Faces = outIndices, nil
	m.Normals = outNormals
	m.UVs = outUVs
	m.UV2s = outUV2s
	m.Colors = outColors
	if pool.hasLinearColors {
		m.LinearColors = outLinearColors
		if partVColors != nil && hasPartVC {
			*partVColors = outLinearColors
		}
	} else {
		m.LinearColors = nil
		if partVColors != nil && hasPartVC {
			*partVColors = nil
		}
	}
	if pool.hasSkin {
		skin.Joints = outSkinJoints
		skin.Weights = outSkinWeights
	}

	if opts.RecomputeNormals {
		mdcmRecalcSmoothNormals(m)
	}
	if hadTangents {
		mdcmRefreshTangents(m)
	} else {
		m.Tangents = nil
	}

	return vBefore, tBefore, len(m.Positions), len(m.Indices) / 3, collapsed, maxErr
}

// extra, when non-nil, adds an attribute cost for placing the merged vertex at pos with attributes blended by t.
func mdcmEvalCollapse(v0, v1 int, rev []int, spatialPos [][3]float64, quadrics []mdcmQuadric, isBoundary []bool, preserveBorders bool, extra func(pos [3]float64, t float64) float64) (mdcmCollapse, bool) {
	if v0 == v1 {
		return mdcmCollapse{}, false
	}
	if v0 > v1 {
		v0, v1 = v1, v0
	}
	b0, b1 := isBoundary[v0], isBoundary[v1]
	if preserveBorders && b0 && b1 {
		return mdcmCollapse{}, false
	}

	q := mdcmAddQuadrics(quadrics[v0], quadrics[v1])
	p0, p1 := spatialPos[v0], spatialPos[v1]

	var bestPos [3]float64
	var bestErr float64
	var bestT float64

	if preserveBorders && b0 {
		bestPos = p0
		bestErr = q.Eval(p0)
		bestT = 0.0
		if extra != nil {
			bestErr += extra(p0, 0)
		}
	} else if preserveBorders && b1 {
		bestPos = p1
		bestErr = q.Eval(p1)
		bestT = 1.0
		if extra != nil {
			bestErr += extra(p1, 1)
		}
	} else {
		mid := [3]float64{0.5 * (p0[0] + p1[0]), 0.5 * (p0[1] + p1[1]), 0.5 * (p0[2] + p1[2])}
		errMid := q.Eval(mid)
		err0 := q.Eval(p0)
		err1 := q.Eval(p1)
		if extra != nil {
			errMid += extra(mid, 0.5)
			err0 += extra(p0, 0)
			err1 += extra(p1, 1)
		}

		bestPos = mid
		bestErr = errMid
		bestT = 0.5
		if err0+1e-15 < bestErr {
			bestPos = p0
			bestErr = err0
			bestT = 0.0
		}
		if err1+1e-15 < bestErr {
			bestPos = p1
			bestErr = err1
			bestT = 1.0
		}

		if pOpt, ok := q.Solve(); ok {
			// Guard against wildly displaced solutions from near-singular quadrics.
			dx, dy, dz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
			edgeLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
			mx, my, mz := pOpt[0]-mid[0], pOpt[1]-mid[1], pOpt[2]-mid[2]
			distFromMid := math.Sqrt(mx*mx + my*my + mz*mz)
			if distFromMid <= 2.0*edgeLen+1e-3 {
				errOpt := q.Eval(pOpt)
				optT := 0.5
				if len2 := dx*dx + dy*dy + dz*dz; len2 > mdcmEps {
					proj := ((pOpt[0]-p0[0])*dx + (pOpt[1]-p0[1])*dy + (pOpt[2]-p0[2])*dz) / len2
					optT = max(0.0, min(1.0, proj))
				}
				if extra != nil {
					errOpt += extra(pOpt, optT)
				}
				if errOpt+1e-15 < bestErr {
					bestPos = pOpt
					bestErr = errOpt
					bestT = optT
				}
			}
		}
	}

	return mdcmCollapse{
		v0:   v0,
		v1:   v1,
		rev0: rev[v0],
		rev1: rev[v1],
		err:  bestErr,
		pos:  bestPos,
		t:    bestT,
	}, true
}

// mdcmCanCollapse validates that collapsing (v0, v1) to pNew preserves topology
// (link condition, no duplicate triangles, at least one surviving triangle) and
// does not flip or degenerate any adjacent triangle normal.
func mdcmCanCollapse(v0, v1 int, pNew [3]float64, tris []mdcmTri, vertTris [][]int, spatialPos [][3]float64, liveTris int) bool {
	// Collect opposite vertices of triangles containing edge (v0, v1) and neighbors of v0.
	nb0 := make(map[int]struct{}, len(vertTris[v0])*2)
	opp := make(map[int]struct{}, 4)
	removedCount := 0

	for _, ti := range vertTris[v0] {
		t := &tris[ti]
		if !t.alive {
			continue
		}
		hasV1 := false
		for c := range 3 {
			if t.v[c] == v1 {
				hasV1 = true
				break
			}
		}
		if hasV1 {
			removedCount++
			for c := range 3 {
				u := t.v[c]
				if u != v0 && u != v1 {
					opp[u] = struct{}{}
				}
			}
		} else {
			for c := range 3 {
				u := t.v[c]
				if u != v0 {
					nb0[u] = struct{}{}
				}
			}
		}
	}

	// Edge must belong to at least one live triangle and leave at least one triangle alive.
	if removedCount == 0 || liveTris-removedCount < 1 {
		return false
	}

	// Link condition: every common neighbor of v0 and v1 must be an opposite vertex of (v0, v1).
	for _, ti := range vertTris[v1] {
		t := &tris[ti]
		if !t.alive {
			continue
		}
		if mdcmTriCorner(t.v, v0) >= 0 {
			continue
		}
		for c := range 3 {
			u := t.v[c]
			if u != v1 {
				if _, shared := nb0[u]; shared {
					if _, isOpp := opp[u]; !isOpp {
						return false
					}
				}
			}
		}
	}

	// Check for duplicate triangles after collapse and triangle normal foldover.
	seenKeys := make(map[mdcmTriKey]struct{}, len(vertTris[v0])+len(vertTris[v1]))
	checkIncident := func(list []int) bool {
		for _, ti := range list {
			t := &tris[ti]
			if !t.alive {
				continue
			}
			// Skip triangles that will be removed by this collapse.
			if mdcmTriCorner(t.v, v0) >= 0 && mdcmTriCorner(t.v, v1) >= 0 {
				continue
			}

			// Compute post-collapse vertex triple and reject duplicates (e.g. tetrahedron collapse).
			nv := t.v
			for c := range 3 {
				if nv[c] == v1 {
					nv[c] = v0
				}
			}
			key := mdcmMakeTriKey(nv[0], nv[1], nv[2])
			if _, dup := seenKeys[key]; dup {
				return false
			}
			seenKeys[key] = struct{}{}

			// Foldover check: compare pre-collapse and post-collapse triangle normals.
			op0, op1, op2 := spatialPos[t.v[0]], spatialPos[t.v[1]], spatialPos[t.v[2]]
			oldN, oldArea := mdcmTriangleNormalArea(op0, op1, op2)
			if oldArea <= 0 {
				continue
			}
			var np [3][3]float64
			for c := range 3 {
				if t.v[c] == v0 || t.v[c] == v1 {
					np[c] = pNew
				} else {
					np[c] = spatialPos[t.v[c]]
				}
			}
			newN, newArea := mdcmTriangleNormalArea(np[0], np[1], np[2])
			if newArea <= mdcmEps {
				return false
			}
			dot := oldN[0]*newN[0] + oldN[1]*newN[1] + oldN[2]*newN[2]
			if dot < mdcmMinNormalDot {
				return false
			}
		}
		return true
	}

	if !checkIncident(vertTris[v0]) {
		return false
	}
	if !checkIncident(vertTris[v1]) {
		return false
	}
	return true
}

func mdcmTriCorner(v [3]int, target int) int {
	if v[0] == target {
		return 0
	}
	if v[1] == target {
		return 1
	}
	if v[2] == target {
		return 2
	}
	return -1
}

func mdcmMakeEdge(a, b int) mdcmEdge {
	if a > b {
		a, b = b, a
	}
	return mdcmEdge{A: a, B: b}
}

func mdcmMakeTriKey(a, b, c int) mdcmTriKey {
	if a > b {
		a, b = b, a
	}
	if b > c {
		b, c = c, b
	}
	if a > b {
		a, b = b, a
	}
	return mdcmTriKey{a: a, b: b, c: c}
}

func mdcmBlendSkin(ja [4]uint16, wa math3d.Vec4, jb [4]uint16, wb math3d.Vec4, w0, w1 float64) ([4]uint16, math3d.Vec4) {
	type jw struct {
		joint  uint16
		weight float64
	}
	accum := make(map[uint16]float64, 8)
	waArr := [4]float32{wa.X, wa.Y, wa.Z, wa.W}
	wbArr := [4]float32{wb.X, wb.Y, wb.Z, wb.W}
	for i := range 4 {
		if waArr[i] > 0 {
			accum[ja[i]] += w0 * float64(waArr[i])
		}
		if wbArr[i] > 0 {
			accum[jb[i]] += w1 * float64(wbArr[i])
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
	if sum > mdcmEps {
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

func mdcmWeldPositions(positions []math3d.Vec3) ([]int, [][3]float64) {
	n := len(positions)
	spatialID := make([]int, n)
	keyToSpatial := make(map[mdcmPosKey]int, n)
	var sums [][3]float64
	var counts []int

	for i, p := range positions {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		key := mdcmQuantizePos(x, y, z)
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

func mdcmNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mdcmQuantizePos(x, y, z float64) mdcmPosKey {
	return mdcmPosKey{
		X: int64(math.Round(x * mdcmWeldScale)),
		Y: int64(math.Round(y * mdcmWeldScale)),
		Z: int64(math.Round(z * mdcmWeldScale)),
	}
}

func mdcmExtractTriangles(m *render3d.Mesh) [][3]uint32 {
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

func mdcmTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := uy*vz - uz*vy
	cy := uz*vx - ux*vz
	cz := ux*vy - uy*vx
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= mdcmEps {
		return [3]float64{}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mdcmCornerAngle(a, b, c [3]float64) float64 {
	ux, uy, uz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
	vx, vy, vz := c[0]-a[0], c[1]-a[1], c[2]-a[2]
	lu := math.Sqrt(ux*ux + uy*uy + uz*uz)
	lv := math.Sqrt(vx*vx + vy*vy + vz*vz)
	if lu <= mdcmEps || lv <= mdcmEps {
		return 0
	}
	dot := (ux*vx + uy*vy + uz*vz) / (lu * lv)
	dot = max(-1.0, min(1.0, dot))
	return math.Acos(dot)
}

func mdcmRecalcSmoothNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	tris := mdcmExtractTriangles(m)
	if len(tris) == 0 {
		return
	}

	vertToSpatial, spatialPos := mdcmWeldPositions(m.Positions)
	sCount := len(spatialPos)

	acc := make([][3]float64, sCount)
	fallback := make([][3]float64, sCount)
	hasFallback := make([]bool, sCount)

	for _, tri := range tris {
		p0 := [3]float64{float64(m.Positions[tri[0]].X), float64(m.Positions[tri[0]].Y), float64(m.Positions[tri[0]].Z)}
		p1 := [3]float64{float64(m.Positions[tri[1]].X), float64(m.Positions[tri[1]].Y), float64(m.Positions[tri[1]].Z)}
		p2 := [3]float64{float64(m.Positions[tri[2]].X), float64(m.Positions[tri[2]].Y), float64(m.Positions[tri[2]].Z)}
		fn, area := mdcmTriangleNormalArea(p0, p1, p2)
		if area <= 0 {
			continue
		}
		angles := [3]float64{
			mdcmCornerAngle(p0, p1, p2),
			mdcmCornerAngle(p1, p2, p0),
			mdcmCornerAngle(p2, p0, p1),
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
		if l := math.Sqrt(sx*sx + sy*sy + sz*sz); l > mdcmEps {
			groupNorm[s] = math3d.Vec3{
				X: mdcmCleanZero32(float32(sx / l)),
				Y: mdcmCleanZero32(float32(sy / l)),
				Z: mdcmCleanZero32(float32(sz / l)),
			}
		} else if hasFallback[s] {
			fn := fallback[s]
			groupNorm[s] = math3d.Vec3{
				X: mdcmCleanZero32(float32(fn[0])),
				Y: mdcmCleanZero32(float32(fn[1])),
				Z: mdcmCleanZero32(float32(fn[2])),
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

func mdcmRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
	m.Tangents = nil
}

func mdcmIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mdcmIsFiniteVec3(v math3d.Vec3) bool {
	return mdcmIsFiniteFloat(float64(v.X)) &&
		mdcmIsFiniteFloat(float64(v.Y)) &&
		mdcmIsFiniteFloat(float64(v.Z))
}

func mdcmCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mdcmCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mdcmCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mdcmCleanZero64(v[0]),
		mdcmCleanZero64(v[1]),
		mdcmCleanZero64(v[2]),
	}
}

func mdcmIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mdcmWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".meshdecimate-*.tmp")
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
