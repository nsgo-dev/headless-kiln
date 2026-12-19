package authormeshcolorbake

import (
	"bytes"
	"encoding/json"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// ColliderShape selects the physics collision primitive fitting strategy.
type ColliderShape string

const (
	ColliderShapeAABB     ColliderShape = "aabb"
	ColliderShapeOBB      ColliderShape = "obb"
	ColliderShapeSphere   ColliderShape = "sphere"
	ColliderShapeCapsule  ColliderShape = "capsule"
	ColliderShapeMultiBox ColliderShape = "multi-box"
)

const (
	// DefaultColliderShape is the default physics collider fitting strategy.
	DefaultColliderShape = ColliderShapeAABB
	// DefaultColliderMargin is the default outward inflation margin in metres.
	DefaultColliderMargin = 0.0
	// DefaultColliderMaxBoxes is the default maximum box count for multi-box decomposition.
	DefaultColliderMaxBoxes = 8
	// DefaultColliderSegments is the default radial segment count for sphere/capsule preview meshes.
	DefaultColliderSegments = 16

	cldrWeldTol = 1e-5
	cldrEps     = 1e-12
)

// ListColliderShapes returns all supported collider shapes in canonical order.
func ListColliderShapes() []string {
	return []string{
		string(ColliderShapeAABB),
		string(ColliderShapeOBB),
		string(ColliderShapeSphere),
		string(ColliderShapeCapsule),
		string(ColliderShapeMultiBox),
	}
}

// ParseColliderShape parses a collider shape name (case-insensitive). Empty string defaults to aabb.
func ParseColliderShape(raw string) (ColliderShape, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ColliderShapeAABB, nil
	}
	switch ColliderShape(s) {
	case ColliderShapeAABB, ColliderShapeOBB, ColliderShapeSphere, ColliderShapeCapsule, ColliderShapeMultiBox:
		return ColliderShape(s), nil
	default:
		return "", fmt.Errorf("unknown collider shape %q (want one of: %s)", raw, strings.Join(ListColliderShapes(), ", "))
	}
}

// ColliderOptions configures GenerateColliderGLB.
type ColliderOptions struct {
	// Shape selects the primitive strategy: aabb, obb, sphere, capsule or multi-box (default aabb).
	Shape ColliderShape
	// Margin inflates each fitted primitive outward in metres (>= 0, default 0).
	Margin float64
	// MaxBoxes caps the number of boxes produced in multi-box mode (default 8).
	MaxBoxes int
	// Segments controls radial tessellation for sphere and capsule visual preview meshes (default 16).
	Segments int
}

// DefaultColliderOptions returns the default physics collider generation options.
func DefaultColliderOptions() ColliderOptions {
	return ColliderOptions{
		Shape:    DefaultColliderShape,
		Margin:   DefaultColliderMargin,
		MaxBoxes: DefaultColliderMaxBoxes,
		Segments: DefaultColliderSegments,
	}
}

// ColliderPrimitive describes one fitted physics collision primitive in world space.
type ColliderPrimitive struct {
	Type        string     `json:"type"`
	Center      [3]float64 `json:"center"`
	HalfExtents [3]float64 `json:"halfExtents"`
	Rotation    [4]float64 `json:"rotation"`
	Radius      float64    `json:"radius,omitempty"`
	Height      float64    `json:"height,omitempty"`
	Volume      float64    `json:"volume"`
}

// ColliderReport summarizes a GenerateColliderGLB run and is also written to jsonOutPath when set.
type ColliderReport struct {
	Input          string              `json:"input,omitempty"`
	Output         string              `json:"output,omitempty"`
	JSONOut        string              `json:"jsonOut,omitempty"`
	Shape          ColliderShape       `json:"shape"`
	PrimitiveCount int                 `json:"primitiveCount"`
	TotalVolume    float64             `json:"totalVolume"`
	MeshVolumeEst  float64             `json:"meshVolumeEst"`
	TightnessRatio float64             `json:"tightnessRatio"`
	Primitives     []ColliderPrimitive `json:"primitives"`
}

// GenerateColliderGLB loads a GLB mesh from inPath, fits lightweight physics collider primitives
// according to opts, and optionally writes a translucent green visual proxy GLB to outPath and/or
// an engine-ready JSON descriptor to jsonOutPath.
func GenerateColliderGLB(inPath, outPath, jsonOutPath string, opts ColliderOptions) (ColliderReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return ColliderReport{}, errors.New("collider: input path is required")
	}
	if err := cldrNormalizeOptions(&opts); err != nil {
		return ColliderReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return ColliderReport{}, fmt.Errorf("collider: %w", err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return ColliderReport{}, fmt.Errorf("collider: %w", err)
	}

	mDir := filepath.Dir(absIn)
	mStem := cldrSanitizeStem(strings.TrimSuffix(filepath.Base(absIn), filepath.Ext(absIn)))
	wrapper := filepath.Join(mDir, "_kiln_collider_wrapper.scene.yaml")
	sc, ds, err := sceneclothedit1.LoadBytes(wrapper, scenecore8.WrapModelYAML(mStem, mStem, filepath.Base(absIn)), scenecore2.LoadOptions{
		FS:                os.DirFS(mDir),
		SkipAutoLightmaps: true,
	})
	if err != nil && sc == nil {
		return ColliderReport{}, fmt.Errorf("collider: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return ColliderReport{}, fmt.Errorf("collider: load %s: %s", inPath, d.Message)
			}
		}
		return ColliderReport{}, fmt.Errorf("collider: failed to load %s", inPath)
	}

	verts, tris := cldrExtractWorldGeometry(sc.Built)
	if len(verts) == 0 {
		return ColliderReport{}, errors.New("collider: input model contains no valid geometry")
	}

	var prims []ColliderPrimitive
	switch opts.Shape {
	case ColliderShapeAABB:
		prims = []ColliderPrimitive{cldrFitAABB(verts, opts.Margin)}
	case ColliderShapeOBB:
		prims = []ColliderPrimitive{cldrFitOBB(verts, opts.Margin)}
	case ColliderShapeSphere:
		prims = []ColliderPrimitive{cldrFitSphere(verts, opts.Margin)}
	case ColliderShapeCapsule:
		prims = []ColliderPrimitive{cldrFitCapsule(verts, opts.Margin)}
	case ColliderShapeMultiBox:
		prims = cldrFitMultiBox(verts, tris, opts.MaxBoxes, opts.Margin)
	default:
		return ColliderReport{}, fmt.Errorf("collider: unsupported shape %q", opts.Shape)
	}

	meshVol := cldrEstimateMeshVolume(verts, tris)
	totalVol := 0.0
	for _, p := range prims {
		totalVol += p.Volume
	}
	tightness := 0.0
	if totalVol > cldrEps {
		tightness = meshVol / totalVol
	}

	report := ColliderReport{
		Input:          inPath,
		Output:         outPath,
		JSONOut:        jsonOutPath,
		Shape:          opts.Shape,
		PrimitiveCount: len(prims),
		TotalVolume:    cldrCleanZero(totalVol),
		MeshVolumeEst:  cldrCleanZero(meshVol),
		TightnessRatio: cldrCleanZero(tightness),
		Primitives:     prims,
	}

	if strings.TrimSpace(outPath) != "" {
		built, err := cldrBuildPreviewScene(prims, opts.Segments)
		if err != nil {
			return ColliderReport{}, fmt.Errorf("collider: build preview scene: %w", err)
		}
		glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return ColliderReport{}, fmt.Errorf("collider: export %s: %w", outPath, err)
		}
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return ColliderReport{}, fmt.Errorf("collider: mkdir: %w", err)
		}
		if err := cldrWriteFileAtomic(outPath, glbBytes); err != nil {
			return ColliderReport{}, fmt.Errorf("collider: write %s: %w", outPath, err)
		}
	}

	if strings.TrimSpace(jsonOutPath) != "" {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(report); err != nil {
			return ColliderReport{}, fmt.Errorf("collider: encode json: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(jsonOutPath), 0o755); err != nil {
			return ColliderReport{}, fmt.Errorf("collider: mkdir: %w", err)
		}
		if err := cldrWriteFileAtomic(jsonOutPath, buf.Bytes()); err != nil {
			return ColliderReport{}, fmt.Errorf("collider: write %s: %w", jsonOutPath, err)
		}
	}

	return report, nil
}

func cldrNormalizeOptions(opts *ColliderOptions) error {
	shape, err := ParseColliderShape(string(opts.Shape))
	if err != nil {
		return fmt.Errorf("collider: %w", err)
	}
	opts.Shape = shape

	if math.IsNaN(opts.Margin) || math.IsInf(opts.Margin, 0) || opts.Margin < 0 {
		return fmt.Errorf("collider: margin must be finite and >= 0, got %v", opts.Margin)
	}
	if opts.MaxBoxes < 0 {
		return fmt.Errorf("collider: max-boxes must be >= 1, got %d", opts.MaxBoxes)
	}
	if opts.MaxBoxes == 0 {
		opts.MaxBoxes = DefaultColliderMaxBoxes
	}
	if opts.Segments < 0 {
		return fmt.Errorf("collider: segments must be >= 4, got %d", opts.Segments)
	}
	if opts.Segments == 0 {
		opts.Segments = DefaultColliderSegments
	}
	if opts.Segments < 4 {
		return fmt.Errorf("collider: segments must be >= 4, got %d", opts.Segments)
	}
	return nil
}

type cldrVec3 [3]float64

func cldrAdd(a, b cldrVec3) cldrVec3 {
	return cldrVec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]}
}

func cldrSub(a, b cldrVec3) cldrVec3 {
	return cldrVec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func cldrScale(a cldrVec3, s float64) cldrVec3 {
	return cldrVec3{a[0] * s, a[1] * s, a[2] * s}
}

func cldrDot(a, b cldrVec3) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func cldrCross(a, b cldrVec3) cldrVec3 {
	return cldrVec3{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func cldrLenSq(a cldrVec3) float64 {
	return cldrDot(a, a)
}

func cldrLen(a cldrVec3) float64 {
	return math.Sqrt(cldrLenSq(a))
}

func cldrNorm(a cldrVec3) cldrVec3 {
	l := cldrLen(a)
	if l <= cldrEps {
		return cldrVec3{0, 1, 0}
	}
	return cldrScale(a, 1.0/l)
}

func cldrCleanZero(v float64) float64 {
	if math.Abs(v) < 1e-15 {
		return 0
	}
	return v
}

func cldrCleanVec3(v cldrVec3) [3]float64 {
	return [3]float64{cldrCleanZero(v[0]), cldrCleanZero(v[1]), cldrCleanZero(v[2])}
}

func cldrCleanQuat(q [4]float64) [4]float64 {
	return [4]float64{cldrCleanZero(q[0]), cldrCleanZero(q[1]), cldrCleanZero(q[2]), cldrCleanZero(q[3])}
}

func cldrNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func cldrExtractWorldGeometry(b *scenemodel.Built) ([]cldrVec3, [][3]int) {
	var verts []cldrVec3
	var tris [][3]int

	for _, d := range b.Drawables {
		if d == nil || (d.Node != nil && !cldrNodeVisible(d.Node)) {
			continue
		}
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		isIdent := wm == math3d.Mat4Identity()
		flip := !isIdent && cldrMat3Det(wm) < 0

		for pi := range d.Parts {
			p := &d.Parts[pi]
			nPos := len(p.Mesh.Positions)
			if nPos == 0 {
				continue
			}
			base := len(verts)
			for _, pos := range p.Mesh.Positions {
				wp := pos
				if !isIdent {
					wp = wm.TransformPoint(pos)
				}
				verts = append(verts, cldrVec3{float64(wp.X), float64(wp.Y), float64(wp.Z)})
			}
			indexed := len(p.Mesh.Indices) >= 3
			triCount := len(p.Mesh.Indices) / 3
			if !indexed {
				triCount = nPos / 3
			}
			for t := range triCount {
				var i0, i1, i2 int
				if indexed {
					i0 = int(p.Mesh.Indices[3*t])
					i1 = int(p.Mesh.Indices[3*t+1])
					i2 = int(p.Mesh.Indices[3*t+2])
				} else {
					i0, i1, i2 = 3*t, 3*t+1, 3*t+2
				}
				if i0 >= nPos || i1 >= nPos || i2 >= nPos || i0 == i1 || i1 == i2 || i2 == i0 {
					continue
				}
				if flip {
					i1, i2 = i2, i1
				}
				tris = append(tris, [3]int{base + i0, base + i1, base + i2})
			}
		}
	}
	return verts, tris
}

func cldrMat3Det(m math3d.Mat4) float64 {
	return float64(m[0])*(float64(m[5])*float64(m[10])-float64(m[9])*float64(m[6])) -
		float64(m[4])*(float64(m[1])*float64(m[10])-float64(m[9])*float64(m[2])) +
		float64(m[8])*(float64(m[1])*float64(m[6])-float64(m[5])*float64(m[2]))
}

func cldrEstimateMeshVolume(verts []cldrVec3, tris [][3]int) float64 {
	if len(tris) == 0 {
		return 0
	}
	signed6 := 0.0
	for _, t := range tris {
		signed6 += cldrDot(verts[t[0]], cldrCross(verts[t[1]], verts[t[2]]))
	}
	vol := math.Abs(signed6) / 6.0
	if vol > cldrEps {
		return vol
	}
	// Open or planar meshes have near-zero signed volume; fall back to tight AABB volume.
	lo, hi := cldrBounds(verts)
	return (hi[0] - lo[0]) * (hi[1] - lo[1]) * (hi[2] - lo[2])
}

func cldrBounds(verts []cldrVec3) (cldrVec3, cldrVec3) {
	lo := verts[0]
	hi := verts[0]
	for _, v := range verts[1:] {
		for k := range 3 {
			if v[k] < lo[k] {
				lo[k] = v[k]
			}
			if v[k] > hi[k] {
				hi[k] = v[k]
			}
		}
	}
	return lo, hi
}

func cldrBoxFromBounds(lo, hi cldrVec3, margin float64) ColliderPrimitive {
	c := cldrVec3{
		0.5 * (lo[0] + hi[0]),
		0.5 * (lo[1] + hi[1]),
		0.5 * (lo[2] + hi[2]),
	}
	he := cldrVec3{
		0.5*(hi[0]-lo[0]) + margin,
		0.5*(hi[1]-lo[1]) + margin,
		0.5*(hi[2]-lo[2]) + margin,
	}
	vol := 8.0 * he[0] * he[1] * he[2]
	return ColliderPrimitive{
		Type:        "box",
		Center:      cldrCleanVec3(c),
		HalfExtents: cldrCleanVec3(he),
		Rotation:    [4]float64{0, 0, 0, 1},
		Volume:      cldrCleanZero(vol),
	}
}

func cldrFitAABB(verts []cldrVec3, margin float64) ColliderPrimitive {
	lo, hi := cldrBounds(verts)
	return cldrBoxFromBounds(lo, hi, margin)
}

func cldrFitOBB(verts []cldrVec3, margin float64) ColliderPrimitive {
	// Deduplicate exact positions so split-normal / UV seam vertices do not bias PCA.
	uniq := cldrDeduplicateVerts(verts)
	n := float64(len(uniq))
	var mean cldrVec3
	for _, v := range uniq {
		mean = cldrAdd(mean, v)
	}
	mean = cldrScale(mean, 1.0/n)

	// 3x3 symmetric covariance matrix.
	var cov [3][3]float64
	for _, v := range uniq {
		d := cldrSub(v, mean)
		cov[0][0] += d[0] * d[0]
		cov[0][1] += d[0] * d[1]
		cov[0][2] += d[0] * d[2]
		cov[1][1] += d[1] * d[1]
		cov[1][2] += d[1] * d[2]
		cov[2][2] += d[2] * d[2]
	}
	invN := 1.0 / n
	cov[0][0] *= invN
	cov[0][1] *= invN
	cov[0][2] *= invN
	cov[1][1] *= invN
	cov[1][2] *= invN
	cov[2][2] *= invN
	cov[1][0] = cov[0][1]
	cov[2][0] = cov[0][2]
	cov[2][1] = cov[1][2]

	axes := cldrJacobiEigen3x3(cov)

	// Project all original vertices onto the principal axes.
	minP := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxP := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, v := range verts {
		for k := range 3 {
			proj := cldrDot(v, axes[k])
			if proj < minP[k] {
				minP[k] = proj
			}
			if proj > maxP[k] {
				maxP[k] = proj
			}
		}
	}

	var center cldrVec3
	var he cldrVec3
	for k := range 3 {
		lc := 0.5 * (minP[k] + maxP[k])
		center = cldrAdd(center, cldrScale(axes[k], lc))
		he[k] = 0.5*(maxP[k]-minP[k]) + margin
	}
	q := cldrAxesToQuat(axes)
	vol := 8.0 * he[0] * he[1] * he[2]
	return ColliderPrimitive{
		Type:        "box",
		Center:      cldrCleanVec3(center),
		HalfExtents: cldrCleanVec3(he),
		Rotation:    cldrCleanQuat(q),
		Volume:      cldrCleanZero(vol),
	}
}

func cldrDeduplicateVerts(verts []cldrVec3) []cldrVec3 {
	type qkey [3]int64
	const scale = 1e6
	seen := make(map[qkey]struct{}, len(verts))
	out := make([]cldrVec3, 0, len(verts))
	for _, v := range verts {
		k := qkey{
			int64(math.Round(v[0] * scale)),
			int64(math.Round(v[1] * scale)),
			int64(math.Round(v[2] * scale)),
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, v)
	}
	if len(out) == 0 {
		return verts
	}
	return out
}

// cldrJacobiEigen3x3 computes a deterministic right-handed orthonormal eigenbasis for a 3x3 symmetric matrix.
func cldrJacobiEigen3x3(a [3][3]float64) [3]cldrVec3 {
	v := [3][3]float64{
		{1, 0, 0},
		{0, 1, 0},
		{0, 0, 1},
	}
	for range 50 {
		// Find largest off-diagonal element.
		p, q := 0, 1
		maxOff := math.Abs(a[0][1])
		if abs02 := math.Abs(a[0][2]); abs02 > maxOff {
			p, q, maxOff = 0, 2, abs02
		}
		if abs12 := math.Abs(a[1][2]); abs12 > maxOff {
			p, q, maxOff = 1, 2, abs12
		}
		if maxOff < 1e-15 {
			break
		}

		app, aqq, apq := a[p][p], a[q][q], a[p][q]
		tau := (aqq - app) / (2.0 * apq)
		var t float64
		if tau >= 0 {
			t = 1.0 / (tau + math.Sqrt(1.0+tau*tau))
		} else {
			t = -1.0 / (-tau + math.Sqrt(1.0+tau*tau))
		}
		c := 1.0 / math.Sqrt(1.0+t*t)
		s := t * c

		// Update diagonal elements and zero apq.
		a[p][p] = app - t*apq
		a[q][q] = aqq + t*apq
		a[p][q] = 0
		a[q][p] = 0

		r := 3 - p - q
		arp, arq := a[r][p], a[r][q]
		a[r][p] = c*arp - s*arq
		a[p][r] = a[r][p]
		a[r][q] = s*arp + c*arq
		a[q][r] = a[r][q]

		// Accumulate eigenvectors (columns of v).
		for i := range 3 {
			vip, viq := v[i][p], v[i][q]
			v[i][p] = c*vip - s*viq
			v[i][q] = s*vip + c*viq
		}
	}

	type eig struct {
		val float64
		vec cldrVec3
	}
	eigs := [3]eig{
		{val: a[0][0], vec: cldrNorm(cldrVec3{v[0][0], v[1][0], v[2][0]})},
		{val: a[1][1], vec: cldrNorm(cldrVec3{v[0][1], v[1][1], v[2][1]})},
		{val: a[2][2], vec: cldrNorm(cldrVec3{v[0][2], v[1][2], v[2][2]})},
	}
	// Sort by descending eigenvalue.
	for i := range 3 {
		for j := i + 1; j < 3; j++ {
			if eigs[j].val > eigs[i].val {
				eigs[i], eigs[j] = eigs[j], eigs[i]
			}
		}
	}

	e0 := cldrCanonSign(eigs[0].vec)
	e1 := cldrNorm(cldrSub(eigs[1].vec, cldrScale(e0, cldrDot(eigs[1].vec, e0))))
	e1 = cldrCanonSign(e1)
	e2 := cldrNorm(cldrCross(e0, e1))
	return [3]cldrVec3{e0, e1, e2}
}

func cldrCanonSign(v cldrVec3) cldrVec3 {
	for k := range 3 {
		if math.Abs(v[k]) > 1e-12 {
			if v[k] < 0 {
				return cldrScale(v, -1)
			}
			return v
		}
	}
	return v
}

// cldrAxesToQuat converts an orthonormal right-handed basis (columns e0, e1, e2) to a unit xyzw quaternion.
func cldrAxesToQuat(axes [3]cldrVec3) [4]float64 {
	m00, m01, m02 := axes[0][0], axes[1][0], axes[2][0]
	m10, m11, m12 := axes[0][1], axes[1][1], axes[2][1]
	m20, m21, m22 := axes[0][2], axes[1][2], axes[2][2]

	var x, y, z, w float64
	trace := m00 + m11 + m22
	switch {
	case trace > 0:
		s := 2.0 * math.Sqrt(trace+1.0)
		w = 0.25 * s
		x = (m21 - m12) / s
		y = (m02 - m20) / s
		z = (m10 - m01) / s
	case m00 > m11 && m00 > m22:
		s := 2.0 * math.Sqrt(1.0+m00-m11-m22)
		w = (m21 - m12) / s
		x = 0.25 * s
		y = (m01 + m10) / s
		z = (m02 + m20) / s
	case m11 > m22:
		s := 2.0 * math.Sqrt(1.0+m11-m00-m22)
		w = (m02 - m20) / s
		x = (m01 + m10) / s
		y = 0.25 * s
		z = (m12 + m21) / s
	default:
		s := 2.0 * math.Sqrt(1.0+m22-m00-m11)
		w = (m10 - m01) / s
		x = (m02 + m20) / s
		y = (m12 + m21) / s
		z = 0.25 * s
	}

	l := math.Sqrt(x*x + y*y + z*z + w*w)
	if l <= cldrEps {
		return [4]float64{0, 0, 0, 1}
	}
	x, y, z, w = x/l, y/l, z/l, w/l
	// Canonicalize sign so w >= 0 (or first non-zero component > 0).
	if w < -1e-12 || (math.Abs(w) <= 1e-12 && (x < -1e-12 || (math.Abs(x) <= 1e-12 && (y < -1e-12 || (math.Abs(y) <= 1e-12 && z < 0))))) {
		x, y, z, w = -x, -y, -z, -w
	}
	return [4]float64{x, y, z, w}
}

func cldrFitSphere(verts []cldrVec3, margin float64) ColliderPrimitive {
	// Candidate 1: Ritter's bounding sphere from extremal axis pairs.
	minIdx := [3]int{0, 0, 0}
	maxIdx := [3]int{0, 0, 0}
	for i, v := range verts {
		for k := range 3 {
			if v[k] < verts[minIdx[k]][k] {
				minIdx[k] = i
			}
			if v[k] > verts[maxIdx[k]][k] {
				maxIdx[k] = i
			}
		}
	}

	bestAxis := 0
	bestDistSq := -1.0
	for k := range 3 {
		d2 := cldrLenSq(cldrSub(verts[maxIdx[k]], verts[minIdx[k]]))
		if d2 > bestDistSq {
			bestDistSq = d2
			bestAxis = k
		}
	}
	pA, pB := verts[minIdx[bestAxis]], verts[maxIdx[bestAxis]]
	rCenter := cldrScale(cldrAdd(pA, pB), 0.5)
	rRadius := 0.5 * math.Sqrt(bestDistSq)

	for _, v := range verts {
		diff := cldrSub(v, rCenter)
		d2 := cldrLenSq(diff)
		if d2 > rRadius*rRadius {
			d := math.Sqrt(d2)
			newR := 0.5 * (rRadius + d)
			shift := (newR - rRadius) / d
			rCenter = cldrAdd(rCenter, cldrScale(diff, shift))
			rRadius = newR
		}
	}
	rRadius = cldrMaxDist(verts, rCenter, rRadius)

	// Candidate 2: AABB-center / centroid sphere; pick whichever yields the tighter radius.
	lo, hi := cldrBounds(verts)
	cCenter := cldrScale(cldrAdd(lo, hi), 0.5)
	cRadius := cldrMaxDist(verts, cCenter, 0)

	center, radius := rCenter, rRadius
	if cRadius < rRadius {
		center, radius = cCenter, cRadius
	}
	radius += margin
	vol := (4.0 / 3.0) * math.Pi * radius * radius * radius

	return ColliderPrimitive{
		Type:     "sphere",
		Center:   cldrCleanVec3(center),
		Rotation: [4]float64{0, 0, 0, 1},
		Radius:   cldrCleanZero(radius),
		Volume:   cldrCleanZero(vol),
	}
}

func cldrMaxDist(verts []cldrVec3, center cldrVec3, floor float64) float64 {
	maxSq := floor * floor
	for _, v := range verts {
		if d2 := cldrLenSq(cldrSub(v, center)); d2 > maxSq {
			maxSq = d2
		}
	}
	return math.Sqrt(maxSq)
}

func cldrFitCapsule(verts []cldrVec3, margin float64) ColliderPrimitive {
	// Fit tight 2D XZ bounding circle for the Y-aligned axis.
	lo, hi := cldrBounds(verts)
	cx := 0.5 * (lo[0] + hi[0])
	cz := 0.5 * (lo[2] + hi[2])

	rXZ := 0.0
	for _, v := range verts {
		dx := v[0] - cx
		dz := v[2] - cz
		if d := math.Sqrt(dx*dx + dz*dz); d > rXZ {
			rXZ = d
		}
	}

	// Compute the tightest Y-segment [yBot, yTop] such that hemispheres of radius rXZ enclose every vertex:
	// for each vertex (x, y, z) with radial distance d <= rXZ:
	//   (y - yTop)^2 + d^2 <= rXZ^2  =>  yTop >= y - sqrt(rXZ^2 - d^2)
	//   (yBot - y)^2 + d^2 <= rXZ^2  =>  yBot <= y + sqrt(rXZ^2 - d^2)
	yTop := math.Inf(-1)
	yBot := math.Inf(1)
	rSq := rXZ * rXZ
	for _, v := range verts {
		dx := v[0] - cx
		dz := v[2] - cz
		rem := rSq - (dx*dx + dz*dz)
		if rem < 0 {
			rem = 0
		}
		capDy := math.Sqrt(rem)
		if t := v[1] - capDy; t > yTop {
			yTop = t
		}
		if b := v[1] + capDy; b < yBot {
			yBot = b
		}
	}

	radius := rXZ
	if yTop < yBot {
		// Shorter than a sphere of radius rXZ: collapse segment to midpoint and ensure full enclosure.
		midY := 0.5 * (lo[1] + hi[1])
		yBot, yTop = midY, midY
		for _, v := range verts {
			dx := v[0] - cx
			dy := v[1] - midY
			dz := v[2] - cz
			if d := math.Sqrt(dx*dx + dy*dy + dz*dz); d > radius {
				radius = d
			}
		}
	}

	radius += margin
	cylH := yTop - yBot
	if cylH < 0 {
		cylH = 0
	}
	totalH := cylH + 2.0*radius
	center := cldrVec3{cx, 0.5 * (yBot + yTop), cz}
	vol := math.Pi*radius*radius*cylH + (4.0/3.0)*math.Pi*radius*radius*radius

	return ColliderPrimitive{
		Type:     "capsule",
		Center:   cldrCleanVec3(center),
		Rotation: [4]float64{0, 0, 0, 1},
		Radius:   cldrCleanZero(radius),
		Height:   cldrCleanZero(totalH),
		Volume:   cldrCleanZero(vol),
	}
}

type cldrDSU struct {
	parent []int
	rank   []uint8
}

func cldrNewDSU(n int) *cldrDSU {
	p := make([]int, n)
	for i := range n {
		p[i] = i
	}
	return &cldrDSU{parent: p, rank: make([]uint8, n)}
}

func (d *cldrDSU) Find(x int) int {
	for d.parent[x] != x {
		d.parent[x] = d.parent[d.parent[x]]
		x = d.parent[x]
	}
	return x
}

func (d *cldrDSU) Union(a, b int) {
	ra, rb := d.Find(a), d.Find(b)
	if ra == rb {
		return
	}
	if d.rank[ra] < d.rank[rb] {
		ra, rb = rb, ra
	}
	d.parent[rb] = ra
	if d.rank[ra] == d.rank[rb] {
		d.rank[ra]++
	}
}

type cldrBoxCluster struct {
	lo, hi cldrVec3
	tris   [][3]int
}

func cldrClusterVol(c *cldrBoxCluster) float64 {
	return (c.hi[0] - c.lo[0]) * (c.hi[1] - c.lo[1]) * (c.hi[2] - c.lo[2])
}

func cldrUnionBounds(aLo, aHi, bLo, bHi cldrVec3) (cldrVec3, cldrVec3) {
	var lo, hi cldrVec3
	for k := range 3 {
		lo[k] = math.Min(aLo[k], bLo[k])
		hi[k] = math.Max(aHi[k], bHi[k])
	}
	return lo, hi
}

func cldrFitMultiBox(verts []cldrVec3, tris [][3]int, maxBoxes int, margin float64) []ColliderPrimitive {
	if len(tris) == 0 {
		return []ColliderPrimitive{cldrFitAABB(verts, margin)}
	}

	// Step 1: Decompose disconnected shells via spatial vertex welding + triangle connectivity.
	clusters := cldrFindShellClusters(verts, tris)
	if len(clusters) == 0 {
		return []ColliderPrimitive{cldrFitAABB(verts, margin)}
	}

	// Step 2: If there is only 1 connected shell and maxBoxes > 1, apply spatial longest-axis
	// splitting whenever it meaningfully reduces total bounding volume (e.g. L-shaped meshes).
	if len(clusters) == 1 && maxBoxes > 1 {
		clusters = cldrSplitConcaveClusters(verts, clusters, maxBoxes)
	}

	// Step 3: If there are more clusters than maxBoxes, greedily merge pairs with smallest volume increase.
	for len(clusters) > maxBoxes {
		bestI, bestJ := 0, 1
		bestDelta := math.Inf(1)
		for i := range clusters {
			vi := cldrClusterVol(clusters[i])
			for j := i + 1; j < len(clusters); j++ {
				vj := cldrClusterVol(clusters[j])
				uLo, uHi := cldrUnionBounds(clusters[i].lo, clusters[i].hi, clusters[j].lo, clusters[j].hi)
				uVol := (uHi[0] - uLo[0]) * (uHi[1] - uLo[1]) * (uHi[2] - uLo[2])
				delta := uVol - (vi + vj)
				if delta < bestDelta-1e-12 {
					bestDelta = delta
					bestI, bestJ = i, j
				}
			}
		}
		uLo, uHi := cldrUnionBounds(clusters[bestI].lo, clusters[bestI].hi, clusters[bestJ].lo, clusters[bestJ].hi)
		clusters[bestI].lo = uLo
		clusters[bestI].hi = uHi
		clusters[bestI].tris = append(clusters[bestI].tris, clusters[bestJ].tris...)
		clusters = append(clusters[:bestJ], clusters[bestJ+1:]...)
	}

	prims := make([]ColliderPrimitive, len(clusters))
	for i, c := range clusters {
		prims[i] = cldrBoxFromBounds(c.lo, c.hi, margin)
	}
	sort.Slice(prims, func(i, j int) bool {
		if math.Abs(prims[i].Volume-prims[j].Volume) > 1e-12 {
			return prims[i].Volume > prims[j].Volume
		}
		for k := range 3 {
			if math.Abs(prims[i].Center[k]-prims[j].Center[k]) > 1e-12 {
				return prims[i].Center[k] < prims[j].Center[k]
			}
		}
		return false
	})
	return prims
}

func cldrFindShellClusters(verts []cldrVec3, tris [][3]int) []*cldrBoxCluster {
	nVerts := len(verts)
	dsu := cldrNewDSU(nVerts)

	type gridCell struct {
		X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
	}
	invTol := 1.0 / cldrWeldTol
	tolSq := cldrWeldTol * cldrWeldTol
	grid := make(map[gridCell][]int, nVerts)

	for i, pos := range verts {
		gx := int64(math.Floor(pos[0] * invTol))
		gy := int64(math.Floor(pos[1] * invTol))
		gz := int64(math.Floor(pos[2] * invTol))
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					cell := gridCell{gx + dx, gy + dy, gz + dz}
					for _, other := range grid[cell] {
						if dsu.Find(i) == dsu.Find(other) {
							continue
						}
						if cldrLenSq(cldrSub(pos, verts[other])) <= tolSq {
							dsu.Union(i, other)
						}
					}
				}
			}
		}
		center := gridCell{gx, gy, gz}
		grid[center] = append(grid[center], i)
	}

	for _, t := range tris {
		dsu.Union(t[0], t[1])
		dsu.Union(t[1], t[2])
	}

	byRoot := make(map[int]*cldrBoxCluster)
	var clusters []*cldrBoxCluster
	for _, t := range tris {
		root := dsu.Find(t[0])
		c, ok := byRoot[root]
		if !ok {
			c = &cldrBoxCluster{
				lo: cldrVec3{math.Inf(1), math.Inf(1), math.Inf(1)},
				hi: cldrVec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
			}
			byRoot[root] = c
			clusters = append(clusters, c)
		}
		c.tris = append(c.tris, t)
		for _, vi := range t {
			v := verts[vi]
			for k := range 3 {
				if v[k] < c.lo[k] {
					c.lo[k] = v[k]
				}
				if v[k] > c.hi[k] {
					c.hi[k] = v[k]
				}
			}
		}
	}
	return clusters
}

func cldrSplitConcaveClusters(verts []cldrVec3, clusters []*cldrBoxCluster, maxBoxes int) []*cldrBoxCluster {
	for len(clusters) < maxBoxes {
		// Pick the largest-volume cluster that can be split with >= 15% volume reduction.
		bestIdx := -1
		bestSaving := 0.0
		var bestLeft, bestRight *cldrBoxCluster

		for idx, c := range clusters {
			if len(c.tris) < 2 {
				continue
			}
			parentVol := cldrClusterVol(c)
			if parentVol <= cldrEps {
				continue
			}
			// Try splitting along each axis at the bounding box midpoint and pick best saving.
			for axis := range 3 {
				mid := 0.5 * (c.lo[axis] + c.hi[axis])
				left := &cldrBoxCluster{
					lo: cldrVec3{math.Inf(1), math.Inf(1), math.Inf(1)},
					hi: cldrVec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
				}
				right := &cldrBoxCluster{
					lo: cldrVec3{math.Inf(1), math.Inf(1), math.Inf(1)},
					hi: cldrVec3{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
				}
				for _, t := range c.tris {
					cent := (verts[t[0]][axis] + verts[t[1]][axis] + verts[t[2]][axis]) / 3.0
					dst := right
					if cent < mid {
						dst = left
					}
					dst.tris = append(dst.tris, t)
					for _, vi := range t {
						v := verts[vi]
						for k := range 3 {
							if v[k] < dst.lo[k] {
								dst.lo[k] = v[k]
							}
							if v[k] > dst.hi[k] {
								dst.hi[k] = v[k]
							}
						}
					}
				}
				if len(left.tris) == 0 || len(right.tris) == 0 {
					continue
				}
				saving := parentVol - (cldrClusterVol(left) + cldrClusterVol(right))
				if saving > 0.15*parentVol && saving > bestSaving {
					bestSaving = saving
					bestIdx = idx
					bestLeft = left
					bestRight = right
				}
			}
		}

		if bestIdx < 0 {
			break
		}
		clusters[bestIdx] = bestLeft
		clusters = append(clusters, bestRight)
	}
	return clusters
}

func cldrBuildPreviewScene(prims []ColliderPrimitive, segments int) (*scenemodel.Built, error) {
	root := scene3d.NewNode("main")
	objects := make(map[string]*scene3d.Node, len(prims))
	drawables := make([]*scenemodel.Drawable, 0, len(prims))

	greenMat := scenemodel.Material{
		Name:        "collider_preview",
		BaseColor:   math3d.Vec4{X: 0.10, Y: 0.85, Z: 0.25, W: 0.35},
		Roughness:   0.55,
		AlphaMode:   render3d.AlphaBlend,
		DoubleSided: true,
	}

	for i, prim := range prims {
		var mesh render3d.Mesh
		switch prim.Type {
		case "box":
			mesh = cldrBuildBoxMesh(prim)
		case "sphere":
			mesh = cldrBuildSphereMesh(prim, segments)
		case "capsule":
			mesh = cldrBuildCapsuleMesh(prim, segments)
		default:
			return nil, fmt.Errorf("unsupported primitive type %q", prim.Type)
		}

		nodeName := fmt.Sprintf("collider_%02d", i)
		node := scene3d.NewNode(nodeName)
		if err := root.AddChild(node); err != nil {
			return nil, err
		}
		aabb := math3d.AABBEmpty()
		for _, p := range mesh.Positions {
			aabb = aabb.ExpandPoint(p)
		}
		node.SetLocalBounds(aabb)
		objects[nodeName] = node

		id := uint32(i + 1)
		mat := greenMat
		mat.Name = "mat_" + nodeName
		drawables = append(drawables, &scenemodel.Drawable{
			Node:   node,
			Object: nodeName,
			Parts: []scenemodel.Part{{
				Mesh:       mesh,
				MeshID:     id,
				MaterialID: id,
				Material:   mat,
			}},
		})
	}

	return &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   objects,
		Drawables: drawables,
		Meshes:    len(drawables),
		Materials: len(drawables),
	}, nil
}

func cldrRotateByQuat(v cldrVec3, q [4]float64) cldrVec3 {
	qx, qy, qz, qw := q[0], q[1], q[2], q[3]
	uvx := qy*v[2] - qz*v[1]
	uvy := qz*v[0] - qx*v[2]
	uvz := qx*v[1] - qy*v[0]
	uuvx := qy*uvz - qz*uvy
	uuvy := qz*uvx - qx*uvz
	uuvz := qx*uvy - qy*uvx
	return cldrVec3{
		v[0] + 2.0*(qw*uvx+uuvx),
		v[1] + 2.0*(qw*uvy+uuvy),
		v[2] + 2.0*(qw*uvz+uuvz),
	}
}

func cldrBuildBoxMesh(p ColliderPrimitive) render3d.Mesh {
	hx, hy, hz := p.HalfExtents[0], p.HalfExtents[1], p.HalfExtents[2]
	c := cldrVec3(p.Center)
	q := p.Rotation

	type face struct {
		n cldrVec3
		v [4]cldrVec3
	}
	faces := [6]face{
		{n: cldrVec3{1, 0, 0}, v: [4]cldrVec3{{hx, -hy, hz}, {hx, -hy, -hz}, {hx, hy, -hz}, {hx, hy, hz}}},
		{n: cldrVec3{-1, 0, 0}, v: [4]cldrVec3{{-hx, -hy, -hz}, {-hx, -hy, hz}, {-hx, hy, hz}, {-hx, hy, -hz}}},
		{n: cldrVec3{0, 1, 0}, v: [4]cldrVec3{{-hx, hy, hz}, {hx, hy, hz}, {hx, hy, -hz}, {-hx, hy, -hz}}},
		{n: cldrVec3{0, -1, 0}, v: [4]cldrVec3{{-hx, -hy, -hz}, {hx, -hy, -hz}, {hx, -hy, hz}, {-hx, -hy, hz}}},
		{n: cldrVec3{0, 0, 1}, v: [4]cldrVec3{{-hx, -hy, hz}, {hx, -hy, hz}, {hx, hy, hz}, {-hx, hy, hz}}},
		{n: cldrVec3{0, 0, -1}, v: [4]cldrVec3{{hx, -hy, -hz}, {-hx, -hy, -hz}, {-hx, hy, -hz}, {hx, hy, -hz}}},
	}

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	indices := make([]uint32, 0, 36)

	for _, f := range faces {
		base := uint32(len(positions))
		wn := cldrNorm(cldrRotateByQuat(f.n, q))
		n3 := math3d.Vec3{X: float32(wn[0]), Y: float32(wn[1]), Z: float32(wn[2])}
		for _, lv := range f.v {
			wp := cldrAdd(c, cldrRotateByQuat(lv, q))
			positions = append(positions, math3d.Vec3{X: float32(wp[0]), Y: float32(wp[1]), Z: float32(wp[2])})
			normals = append(normals, n3)
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	return render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		Indices:   indices,
	}
}

func cldrBuildSphereMesh(p ColliderPrimitive, segments int) render3d.Mesh {
	rings := max(8, segments/2)
	r := p.Radius
	c := p.Center

	positions := make([]math3d.Vec3, 0, (rings+1)*(segments+1))
	normals := make([]math3d.Vec3, 0, (rings+1)*(segments+1))
	indices := make([]uint32, 0, rings*segments*6)

	for iy := 0; iy <= rings; iy++ {
		phi := math.Pi * float64(iy) / float64(rings)
		sinPhi := math.Sin(phi)
		cosPhi := math.Cos(phi)
		for ix := 0; ix <= segments; ix++ {
			theta := 2.0 * math.Pi * float64(ix) / float64(segments)
			nx := sinPhi * math.Cos(theta)
			ny := cosPhi
			nz := sinPhi * math.Sin(theta)
			positions = append(positions, math3d.Vec3{
				X: float32(c[0] + r*nx),
				Y: float32(c[1] + r*ny),
				Z: float32(c[2] + r*nz),
			})
			normals = append(normals, math3d.Vec3{
				X: float32(nx),
				Y: float32(ny),
				Z: float32(nz),
			})
		}
	}

	stride := segments + 1
	for iy := range rings {
		for ix := range segments {
			a := uint32(iy*stride + ix)
			b := uint32((iy+1)*stride + ix)
			cc := uint32((iy+1)*stride + ix + 1)
			d := uint32(iy*stride + ix + 1)
			if iy > 0 {
				indices = append(indices, a, d, b)
			}
			if iy < rings-1 {
				indices = append(indices, d, cc, b)
			}
		}
	}

	return render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		Indices:   indices,
	}
}

func cldrBuildCapsuleMesh(p ColliderPrimitive, segments int) render3d.Mesh {
	hemiRings := max(4, segments/4)
	r := p.Radius
	halfCyl := 0.5 * math.Max(0, p.Height-2.0*r)
	c := p.Center

	type ringSpec struct {
		yOffset float64
		phi     float64
	}
	rings := make([]ringSpec, 0, 2*hemiRings+2)
	// Top hemisphere: phi from 0 (north pole) to pi/2 (top equator).
	for i := 0; i <= hemiRings; i++ {
		phi := (0.5 * math.Pi) * float64(i) / float64(hemiRings)
		rings = append(rings, ringSpec{yOffset: halfCyl, phi: phi})
	}
	// Bottom hemisphere: phi from pi/2 (bottom equator) to pi (south pole).
	for i := 0; i <= hemiRings; i++ {
		phi := 0.5*math.Pi + (0.5*math.Pi)*float64(i)/float64(hemiRings)
		rings = append(rings, ringSpec{yOffset: -halfCyl, phi: phi})
	}

	positions := make([]math3d.Vec3, 0, len(rings)*(segments+1))
	normals := make([]math3d.Vec3, 0, len(rings)*(segments+1))
	indices := make([]uint32, 0, (len(rings)-1)*segments*6)

	for _, rs := range rings {
		sinPhi := math.Sin(rs.phi)
		cosPhi := math.Cos(rs.phi)
		for ix := 0; ix <= segments; ix++ {
			theta := 2.0 * math.Pi * float64(ix) / float64(segments)
			nx := sinPhi * math.Cos(theta)
			ny := cosPhi
			nz := sinPhi * math.Sin(theta)
			positions = append(positions, math3d.Vec3{
				X: float32(c[0] + r*nx),
				Y: float32(c[1] + rs.yOffset + r*ny),
				Z: float32(c[2] + r*nz),
			})
			normals = append(normals, math3d.Vec3{
				X: float32(nx),
				Y: float32(ny),
				Z: float32(nz),
			})
		}
	}

	stride := segments + 1
	lastRing := len(rings) - 1
	for iy := range lastRing {
		for ix := range segments {
			a := uint32(iy*stride + ix)
			b := uint32((iy+1)*stride + ix)
			cc := uint32((iy+1)*stride + ix + 1)
			d := uint32(iy*stride + ix + 1)
			if iy > 0 {
				indices = append(indices, a, d, b)
			}
			if iy < lastRing-1 {
				indices = append(indices, d, cc, b)
			}
		}
	}

	return render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		Indices:   indices,
	}
}

func cldrSanitizeStem(s string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(s) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	res := strings.Trim(b.String(), "_-")
	if res == "" {
		return "model"
	}
	return res
}

func cldrWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-collider-*.tmp")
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
