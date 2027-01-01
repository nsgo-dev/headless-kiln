package authormeshfiretruck

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	mextDefaultDistance = 0.1
	mextDefaultInset    = 0.0
	mextMaxInset        = 0.95
	mextDefaultSelect   = "all"
	mextDefaultMinDot   = 0.5
	mextDefaultRatio    = 0.5
	mextMinRatio        = 0.01
	mextMaxRatio        = 1.0
	mextDefaultJitter   = 0.0
	mextDefaultSeed     = int64(1)
	mextSidesMaxAbsY    = 0.5
	mextEps             = 1e-12
)

// MeshExtrudeOptions configures ExtrudeMeshBuilt and ExtrudeMeshGLB.
type MeshExtrudeOptions struct {
	// Distance is the base extrusion distance along each face's outward normal in metres
	// (positive protrudes outward, negative recesses inward; must be finite and non-zero, default 0.1).
	Distance float64
	// Inset tapers each extruded cap triangle toward its centroid in [0.0, 0.95]
	// (0.0 = straight prism, 0.5 = beveled frustum, 0.95 = sharp spike; default 0.0).
	Inset float64
	// Select filters which triangles are extruded: "all", "up", "down", "sides", or "random" (default "all").
	Select string
	// MinDot is the world-Y alignment threshold in [0.0, 1.0] for "up" and "down" selection (default 0.5).
	MinDot float64
	// Ratio is the fraction of triangles extruded in [0.01, 1.0] when Select == "random" (default 0.5).
	Ratio float64
	// Jitter is the deterministic seeded height variation factor in [0.0, 1.0]:
	// per-face distance = Distance * (1 + uniform(-Jitter, +Jitter)) (default 0.0).
	Jitter float64
	// Seed is the deterministic RNG seed for Select == "random" and Jitter (default 1).
	Seed int64
}

// DefaultMeshExtrudeOptions returns the default individual-face extrusion options.
func DefaultMeshExtrudeOptions() MeshExtrudeOptions {
	return MeshExtrudeOptions{
		Distance: mextDefaultDistance,
		Inset:    mextDefaultInset,
		Select:   mextDefaultSelect,
		MinDot:   mextDefaultMinDot,
		Ratio:    mextDefaultRatio,
		Jitter:   mextDefaultJitter,
		Seed:     mextDefaultSeed,
	}
}

// ParseMeshExtrudeSelect validates and canonicalizes a face selection mode.
func ParseMeshExtrudeSelect(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "all", "up", "down", "sides", "random":
		return v, nil
	default:
		return "", fmt.Errorf("meshextrude: invalid select mode %q (allowed: all, up, down, sides, random)", s)
	}
}

// MeshExtrudeReport summarizes an ExtrudeMeshBuilt or ExtrudeMeshGLB run.
type MeshExtrudeReport struct {
	// Warnings name the clips that lost their shape keys.
	Warnings            []diag.Diagnostic `json:"-" yaml:"-" xml:"-"`
	Input               string            `json:"input,omitempty"`
	Output              string            `json:"output,omitempty"`
	PrimitivesProcessed int               `json:"primitivesProcessed"`
	TrianglesBefore     int               `json:"trianglesBefore"`
	TrianglesAfter      int               `json:"trianglesAfter"`
	FacesExtruded       int               `json:"facesExtruded"`
	FacesUnchanged      int               `json:"facesUnchanged"`
	Distance            float64           `json:"distance"`
	Inset               float64           `json:"inset"`
	Select              string            `json:"select"`
	BoundsMin           [3]float64        `json:"boundsMin"`
	BoundsMax           [3]float64        `json:"boundsMax"`
}

func mextNormalizeOptions(o *MeshExtrudeOptions) error {
	if !mextIsFiniteFloat(o.Distance) || o.Distance == 0 {
		return fmt.Errorf("meshextrude: distance must be finite and non-zero, got %v", o.Distance)
	}
	if !mextIsFiniteFloat(o.Inset) || o.Inset < 0 || o.Inset > mextMaxInset {
		return fmt.Errorf("meshextrude: inset must be in [0, %.2f], got %v", mextMaxInset, o.Inset)
	}
	if strings.TrimSpace(o.Select) == "" {
		o.Select = mextDefaultSelect
	} else {
		sel, err := ParseMeshExtrudeSelect(o.Select)
		if err != nil {
			return err
		}
		o.Select = sel
	}
	if !mextIsFiniteFloat(o.MinDot) || o.MinDot < 0 || o.MinDot > 1 {
		return fmt.Errorf("meshextrude: min-dot must be in [0, 1], got %v", o.MinDot)
	}
	if o.Ratio == 0 && o.Select != "random" {
		o.Ratio = mextDefaultRatio
	}
	if !mextIsFiniteFloat(o.Ratio) || o.Ratio < mextMinRatio || o.Ratio > mextMaxRatio {
		return fmt.Errorf("meshextrude: ratio must be in [%.2f, %.2f], got %v", mextMinRatio, mextMaxRatio, o.Ratio)
	}
	if !mextIsFiniteFloat(o.Jitter) || o.Jitter < 0 || o.Jitter > 1 {
		return fmt.Errorf("meshextrude: jitter must be in [0, 1], got %v", o.Jitter)
	}
	return nil
}

type mextAttrFlags struct {
	hasNorm   bool
	hasUV     bool
	hasUV2    bool
	hasCol    bool
	hasLinCol bool
	hasTan    bool
	hasVCol   bool
	hasSkin   bool
}

type mextVertexData struct {
	pos    math3d.Vec3
	norm   math3d.Vec3
	uv     math3d.Vec2
	uv2    math3d.Vec2
	col    core.Color
	linCol math3d.Vec4
	tan    math3d.Vec4
	vcol   math3d.Vec4
	joints [4]uint16
	weight math3d.Vec4
}

type mextPartStats struct {
	trianglesBefore int
	trianglesAfter  int
	facesExtruded   int
	facesUnchanged  int
}

// ExtrudeMeshBuilt extrudes selected faces, the polygons a mesh keeps or its triangles, along their face normals across all
// visible drawable parts in b in place.
func ExtrudeMeshBuilt(b *scenemodel.Built, opts MeshExtrudeOptions) (MeshExtrudeReport, error) {
	if b == nil {
		return MeshExtrudeReport{}, errors.New("meshextrude: nil built scene")
	}
	if err := mextNormalizeOptions(&opts); err != nil {
		return MeshExtrudeReport{}, err
	}

	rep := MeshExtrudeReport{
		Distance: mextCleanZero64(opts.Distance),
		Inset:    mextCleanZero64(opts.Inset),
		Select:   opts.Select,
	}

	rng := mextNewRNG(opts.Seed)
	ident := math3d.Mat4Identity()
	var bMin, bMax [3]float64
	hasBounds := false

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mextNodeVisible(d.Node) {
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
		normalM3 := math3d.Mat3Identity()
		if !isIdent {
			if inv, ok := m3.Inverse(); ok {
				invM3 = inv
				normalM3 = inv.Transpose()
			} else {
				normalM3 = m3
			}
		}

		for pi := range d.Parts {
			p := &d.Parts[pi]
			origN := len(p.Mesh.Positions)
			if origN == 0 {
				continue
			}

			rep.PrimitivesProcessed++
			stats := mextExtrudePart(&p.Mesh, &p.VertexColors, &p.Skin, isIdent, invM3, normalM3, opts, rng)
			if len(p.VertexColors) == len(p.Mesh.Positions) && len(p.Mesh.LinearColors) == len(p.Mesh.Positions) {
				p.Mesh.LinearColors = p.VertexColors
			}
			if targets := d.MorphTargets(pi); len(targets) > 0 && len(p.Mesh.Positions) != origN {
				_ = d.SetMorphTargets(pi, nil)
			}

			rep.TrianglesBefore += stats.trianglesBefore
			rep.TrianglesAfter += stats.trianglesAfter
			rep.FacesExtruded += stats.facesExtruded
			rep.FacesUnchanged += stats.facesUnchanged

			var wmPtr *math3d.Mat4
			if !isIdent {
				wmPtr = &wm
			}
			mextAccumulateBounds(p.Mesh.Positions, wmPtr, &bMin, &bMax, &hasBounds)

			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				lodRNG := mextNewRNG(opts.Seed)
				mextExtrudePart(&lod.Mesh, &lod.VertexColors, &lod.Skin, isIdent, invM3, normalM3, opts, lodRNG)
				if len(lod.VertexColors) == len(lod.Mesh.Positions) && len(lod.Mesh.LinearColors) == len(lod.Mesh.Positions) {
					lod.Mesh.LinearColors = lod.VertexColors
				}
				lod.Vertices = uint32(len(lod.Mesh.Positions))
				lod.Triangles = uint32(len(lod.Mesh.Indices) / 3)
			}
		}
	}

	if hasBounds {
		rep.BoundsMin = mextCleanVec3_64(bMin)
		rep.BoundsMax = mextCleanVec3_64(bMax)
	}
	return rep, nil
}

// ExtrudeMeshGLB loads inPath, extrudes individual selected faces along their face
// normals with optional inset tapering and seeded jitter, updates bounds while
// preserving materials and animations, and writes the resulting GLB atomically to outPath.
func ExtrudeMeshGLB(inPath, outPath string, opts MeshExtrudeOptions) (MeshExtrudeReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshExtrudeReport{}, errors.New("meshextrude: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshExtrudeReport{}, errors.New("meshextrude: output path is required")
	}
	if err := mextNormalizeOptions(&opts); err != nil {
		return MeshExtrudeReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshExtrudeReport{}, fmt.Errorf("meshextrude: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshExtrudeReport{}, fmt.Errorf("meshextrude: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshExtrudeReport{}, fmt.Errorf("meshextrude: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshExtrudeReport{}, fmt.Errorf("meshextrude: load %s: %s", inPath, d.Message)
			}
		}
		return MeshExtrudeReport{}, fmt.Errorf("meshextrude: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := ExtrudeMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshExtrudeReport{}, err
	}

	rep.Warnings = scenefbx.ShapesDropped(sc.Built, modelAnims, inPath, "meshextrude")
	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshExtrudeReport{}, fmt.Errorf("meshextrude: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshExtrudeReport{}, fmt.Errorf("meshextrude: mkdir: %w", err)
	}
	if err := mextWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshExtrudeReport{}, fmt.Errorf("meshextrude: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func mextExtrudePart(
	m *render3d.Mesh,
	vertexColors *[]math3d.Vec4,
	skin **scenemodel.PartSkin,
	isIdent bool,
	invM3 math3d.Mat3,
	normalM3 math3d.Mat3,
	opts MeshExtrudeOptions,
	rng *rand.Rand,
) mextPartStats {
	origN := len(m.Positions)
	if origN == 0 {
		return mextPartStats{}
	}
	tris := mextExtractTriangles(m)
	stats := mextPartStats{
		trianglesBefore: len(tris),
	}
	if len(tris) == 0 {
		return stats
	}

	flags := mextAttrFlags{
		hasNorm:   len(m.Normals) == origN,
		hasUV:     len(m.UVs) == origN,
		hasUV2:    len(m.UV2s) == origN,
		hasCol:    len(m.Colors) == origN,
		hasLinCol: len(m.LinearColors) == origN,
		hasTan:    len(m.Tangents) == origN && len(m.Tangents) > 0,
		hasVCol:   vertexColors != nil && len(*vertexColors) == origN,
		hasSkin:   skin != nil && *skin != nil && len((*skin).Joints) == origN && len((*skin).Weights) == origN,
	}

	outVertCap := len(tris) * 15

	outPos := make([]math3d.Vec3, 0, outVertCap)
	outNorm := make([]math3d.Vec3, 0, outVertCap)
	var outUVs, outUV2s []math3d.Vec2
	if flags.hasUV {
		outUVs = make([]math3d.Vec2, 0, outVertCap)
	}
	if flags.hasUV2 {
		outUV2s = make([]math3d.Vec2, 0, outVertCap)
	}
	var outCols []core.Color
	if flags.hasCol {
		outCols = make([]core.Color, 0, outVertCap)
	}
	var outLinCols, outVCols []math3d.Vec4
	if flags.hasLinCol {
		outLinCols = make([]math3d.Vec4, 0, outVertCap)
	}
	if flags.hasVCol {
		outVCols = make([]math3d.Vec4, 0, outVertCap)
	}
	var outJoints [][4]uint16
	var outWeights []math3d.Vec4
	if flags.hasSkin {
		outJoints = make([][4]uint16, 0, outVertCap)
		outWeights = make([]math3d.Vec4, 0, outVertCap)
	}

	appendVert := func(v mextVertexData, n math3d.Vec3) uint32 {
		idx := uint32(len(outPos))
		outPos = append(outPos, v.pos)
		outNorm = append(outNorm, n)
		if flags.hasUV {
			outUVs = append(outUVs, v.uv)
		}
		if flags.hasUV2 {
			outUV2s = append(outUV2s, v.uv2)
		}
		if flags.hasCol {
			outCols = append(outCols, v.col)
		}
		if flags.hasLinCol {
			outLinCols = append(outLinCols, v.linCol)
		}
		if flags.hasVCol {
			outVCols = append(outVCols, v.vcol)
		}
		if flags.hasSkin {
			outJoints = append(outJoints, v.joints)
			outWeights = append(outWeights, v.weight)
		}
		return idx
	}

	var srcSkin *scenemodel.PartSkin
	if flags.hasSkin {
		srcSkin = *skin
	}
	var srcVCol []math3d.Vec4
	if flags.hasVCol {
		srcVCol = *vertexColors
	}

	inset := opts.Inset

	var faces meshfaces.Builder
	for _, face := range meshfaces.List(m) {
		n := len(face)
		pts := make([][3]float64, n)
		for k, v := range face {
			pts[k] = mextVec3To64(m.Positions[v])
		}
		fn, area := mextTriangleNormalArea(pts[0], pts[1], pts[2])
		if n > 3 {
			fn = meshfaces.Newell(pts)
			if area = math.Sqrt(fn[0]*fn[0] + fn[1]*fn[1] + fn[2]*fn[2]); area > 0 {
				fn = [3]float64{fn[0] / area, fn[1] / area, fn[2] / area}
			}
		}
		if area <= 0 {
			if flags.hasNorm {
				n0 := mextNormalizeVec3(m.Normals[face[0]])
				fn = [3]float64{float64(n0.X), float64(n0.Y), float64(n0.Z)}
			} else {
				fn = [3]float64{0, 1, 0}
			}
		}
		faceNorm := mextVec64To32(fn)

		worldNorm := fn
		if !isIdent {
			wn := normalM3.MulVec3(faceNorm)
			wn = mextNormalizeVec3(wn)
			worldNorm = [3]float64{float64(wn.X), float64(wn.Y), float64(wn.Z)}
		}

		selected := mextSelectFace(worldNorm, opts, rng)
		if !selected {
			same := make([]uint32, n)
			for k := range n {
				v := mextReadVertex(m, srcVCol, srcSkin, face[k], flags)
				nrm := faceNorm
				if flags.hasNorm {
					nrm = v.norm
				}
				same[k] = appendVert(v, nrm)
			}
			faces.Face(same, meshfaces.Positions(outPos))
			stats.facesUnchanged++
			continue
		}

		dist := opts.Distance
		if opts.Jitter > 0 {
			dist *= 1.0 + (rng.Float64()*2.0-1.0)*opts.Jitter
		}

		var localOff [3]float64
		if isIdent {
			localOff = [3]float64{fn[0] * dist, fn[1] * dist, fn[2] * dist}
		} else {
			wo := math3d.Vec3{
				X: float32(worldNorm[0] * dist),
				Y: float32(worldNorm[1] * dist),
				Z: float32(worldNorm[2] * dist),
			}
			lo := invM3.MulVec3(wo)
			localOff = [3]float64{float64(lo.X), float64(lo.Y), float64(lo.Z)}
		}

		var centroid [3]float64
		for i := range 3 {
			for _, q := range pts {
				centroid[i] += q[i]
			}
			centroid[i] /= float64(n)
		}

		basePos := pts
		baseV := make([]mextVertexData, n)
		capPos := make([][3]float64, n)
		capV := make([]mextVertexData, n)
		wSelf := 1.0 - (float64(n-1)/float64(n))*inset
		wOther := inset / float64(n)

		for k := range n {
			baseV[k] = mextReadVertex(m, srcVCol, srcSkin, face[k], flags)

			cx := basePos[k][0]*(1.0-inset) + centroid[0]*inset + localOff[0]
			cy := basePos[k][1]*(1.0-inset) + centroid[1]*inset + localOff[1]
			cz := basePos[k][2]*(1.0-inset) + centroid[2]*inset + localOff[2]
			capPos[k] = [3]float64{cx, cy, cz}

			bw := make([]float64, n)
			for j := range n {
				if j == k {
					bw[j] = wSelf
				} else {
					bw[j] = wOther
				}
			}
			capV[k] = mextBlendVertex(m, srcVCol, srcSkin, face, bw, math3d.Vec3{
				X: mextCleanZero32(float32(cx)),
				Y: mextCleanZero32(float32(cy)),
				Z: mextCleanZero32(float32(cz)),
			}, faceNorm, flags)
		}

		// Emit the extruded cap.
		top := make([]uint32, n)
		for k := range n {
			top[k] = appendVert(capV[k], faceNorm)
		}
		faces.Face(top, meshfaces.Positions(outPos))

		// Emit the outward-facing side wall quads.
		for e := range n {
			a := e
			b := (e + 1) % n

			qn, qArea := mextTriangleNormalArea(basePos[a], basePos[b], capPos[b])
			if qArea <= 0 {
				qn, qArea = mextTriangleNormalArea(basePos[a], capPos[b], capPos[a])
			}
			var wallNorm math3d.Vec3
			if qArea > 0 {
				wallNorm = mextVec64To32(qn)
			} else {
				wallNorm = faceNorm
			}

			vaIdx := appendVert(baseV[a], wallNorm)
			vbIdx := appendVert(baseV[b], wallNorm)
			cbIdx := appendVert(capV[b], wallNorm)
			caIdx := appendVert(capV[a], wallNorm)

			faces.Quad(vaIdx, vbIdx, cbIdx, caIdx)
		}

		stats.facesExtruded++
	}

	m.Positions = outPos
	m.Normals = outNorm
	m.UVs = outUVs
	m.UV2s = outUV2s
	m.Colors = outCols
	m.LinearColors = outLinCols
	m.Tangents = nil
	m.Indices, m.Faces = faces.Indices, faces.KeptIf(m.Faces)
	if flags.hasVCol {
		*vertexColors = outVCols
	}
	if flags.hasSkin {
		cp := **skin
		cp.Joints = outJoints
		cp.Weights = outWeights
		*skin = &cp
	}
	if flags.hasTan {
		mextRefreshTangents(m)
	}

	stats.trianglesAfter = len(m.Indices) / 3
	return stats
}

func mextSelectFace(worldNorm [3]float64, opts MeshExtrudeOptions, rng *rand.Rand) bool {
	switch opts.Select {
	case "all":
		return true
	case "up":
		return worldNorm[1] >= opts.MinDot
	case "down":
		return worldNorm[1] <= -opts.MinDot
	case "sides":
		return math.Abs(worldNorm[1]) < mextSidesMaxAbsY
	case "random":
		return rng.Float64() < opts.Ratio
	default:
		return false
	}
}

func mextNewRNG(seed int64) *rand.Rand {
	s1 := uint64(seed)
	s2 := s1 ^ 0x9e3779b97f4a7c15
	return rand.New(rand.NewPCG(s1, s2))
}

func mextReadVertex(m *render3d.Mesh, vcols []math3d.Vec4, skin *scenemodel.PartSkin, idx uint32, f mextAttrFlags) mextVertexData {
	v := mextVertexData{pos: m.Positions[idx]}
	if f.hasNorm {
		v.norm = m.Normals[idx]
	}
	if f.hasUV {
		v.uv = m.UVs[idx]
	}
	if f.hasUV2 {
		v.uv2 = m.UV2s[idx]
	}
	if f.hasCol {
		v.col = m.Colors[idx]
	}
	if f.hasLinCol {
		v.linCol = m.LinearColors[idx]
	}
	if f.hasVCol {
		v.vcol = vcols[idx]
	}
	if f.hasSkin {
		v.joints = skin.Joints[idx]
		v.weight = skin.Weights[idx]
	}
	return v
}

func mextBlendVertex(
	m *render3d.Mesh,
	vcols []math3d.Vec4,
	skin *scenemodel.PartSkin,
	face []uint32,
	bw []float64,
	pos math3d.Vec3,
	fallbackNorm math3d.Vec3,
	f mextAttrFlags,
) mextVertexData {
	v := mextVertexData{
		pos:  pos,
		norm: fallbackNorm,
	}

	if f.hasUV {
		var u, vv float64
		for k := range face {
			u += bw[k] * float64(m.UVs[face[k]].X)
			vv += bw[k] * float64(m.UVs[face[k]].Y)
		}
		v.uv = math3d.Vec2{X: float32(u), Y: float32(vv)}
	}
	if f.hasUV2 {
		var u, vv float64
		for k := range face {
			u += bw[k] * float64(m.UV2s[face[k]].X)
			vv += bw[k] * float64(m.UV2s[face[k]].Y)
		}
		v.uv2 = math3d.Vec2{X: float32(u), Y: float32(vv)}
	}
	if f.hasCol {
		var r, g, b, a float64
		for k := range face {
			c := uint32(m.Colors[face[k]])
			r += bw[k] * float64((c>>24)&0xff)
			g += bw[k] * float64((c>>16)&0xff)
			b += bw[k] * float64((c>>8)&0xff)
			a += bw[k] * float64(c&0xff)
		}
		packed := (uint32(math.Round(r)) << 24) |
			(uint32(math.Round(g)) << 16) |
			(uint32(math.Round(b)) << 8) |
			uint32(math.Round(a))
		v.col = core.Color(packed)
	}
	if f.hasLinCol {
		var x, y, z, w float64
		for k := range face {
			c := m.LinearColors[face[k]]
			x += bw[k] * float64(c.X)
			y += bw[k] * float64(c.Y)
			z += bw[k] * float64(c.Z)
			w += bw[k] * float64(c.W)
		}
		v.linCol = math3d.Vec4{X: float32(x), Y: float32(y), Z: float32(z), W: float32(w)}
	}
	if f.hasVCol {
		var x, y, z, w float64
		for k := range face {
			c := vcols[face[k]]
			x += bw[k] * float64(c.X)
			y += bw[k] * float64(c.Y)
			z += bw[k] * float64(c.Z)
			w += bw[k] * float64(c.W)
		}
		v.vcol = math3d.Vec4{X: float32(x), Y: float32(y), Z: float32(z), W: float32(w)}
	}
	if f.hasSkin {
		v.joints, v.weight = mextBlendSkinWeights(skin, face, bw)
	}
	return v
}

func mextBlendSkinWeights(skin *scenemodel.PartSkin, face []uint32, bw []float64) ([4]uint16, math3d.Vec4) {
	type mextJW struct {
		joint  uint16
		weight float64
	}
	acc := make(map[uint16]float64, 8)
	for c := range face {
		js := skin.Joints[face[c]]
		ws := skin.Weights[face[c]]
		wv := [4]float64{float64(ws.X), float64(ws.Y), float64(ws.Z), float64(ws.W)}
		for k := range 4 {
			if wv[k] > 0 && bw[c] > 0 {
				acc[js[k]] += bw[c] * wv[k]
			}
		}
	}
	if len(acc) == 0 {
		return skin.Joints[face[0]], skin.Weights[face[0]]
	}

	list := make([]mextJW, 0, len(acc))
	for j, w := range acc {
		list = append(list, mextJW{joint: j, weight: w})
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
	if sum <= mextEps {
		return [4]uint16{list[0].joint}, math3d.Vec4{X: 1}
	}

	var outJ [4]uint16
	var outW [4]float32
	for i, item := range list {
		outJ[i] = item.joint
		outW[i] = float32(item.weight / sum)
	}
	return outJ, math3d.Vec4{X: outW[0], Y: outW[1], Z: outW[2], W: outW[3]}
}

func mextNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mextExtractTriangles(m *render3d.Mesh) [][3]uint32 {
	n := len(m.Positions)
	if n == 0 {
		return nil
	}
	if len(m.Indices) > 0 {
		nt := len(m.Indices) / 3
		tris := make([][3]uint32, 0, nt)
		for i := range nt {
			a, b, c := m.Indices[i*3], m.Indices[i*3+1], m.Indices[i*3+2]
			if int(a) < n && int(b) < n && int(c) < n {
				tris = append(tris, [3]uint32{a, b, c})
			}
		}
		return tris
	}
	nt := n / 3
	tris := make([][3]uint32, nt)
	for i := range nt {
		tris[i] = [3]uint32{uint32(i * 3), uint32(i*3 + 1), uint32(i*3 + 2)}
	}
	return tris
}

func mextTriangleNormalArea(p0, p1, p2 [3]float64) ([3]float64, float64) {
	ux, uy, uz := p1[0]-p0[0], p1[1]-p0[1], p1[2]-p0[2]
	vx, vy, vz := p2[0]-p0[0], p2[1]-p0[1], p2[2]-p0[2]
	cx := uy*vz - uz*vy
	cy := uz*vx - ux*vz
	cz := ux*vy - uy*vx
	l := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if l <= 1e-18 || !mextIsFiniteFloat(l) {
		return [3]float64{0, 1, 0}, 0
	}
	return [3]float64{cx / l, cy / l, cz / l}, 0.5 * l
}

func mextNormalizeVec3(v math3d.Vec3) math3d.Vec3 {
	l := math.Sqrt(float64(v.X)*float64(v.X) + float64(v.Y)*float64(v.Y) + float64(v.Z)*float64(v.Z))
	if l <= mextEps || !mextIsFiniteFloat(l) {
		return math3d.Vec3{Y: 1}
	}
	return math3d.Vec3{
		X: mextCleanZero32(float32(float64(v.X) / l)),
		Y: mextCleanZero32(float32(float64(v.Y) / l)),
		Z: mextCleanZero32(float32(float64(v.Z) / l)),
	}
}

func mextVec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func mextVec64To32(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{
		X: mextCleanZero32(float32(v[0])),
		Y: mextCleanZero32(float32(v[1])),
		Z: mextCleanZero32(float32(v[2])),
	}
}

func mextRefreshTangents(m *render3d.Mesh) {
	n := len(m.Positions)
	if len(m.UVs) == n && len(m.Normals) == n {
		if err := authorcore.GenerateGLTFAwareTangents(m); err == nil && len(m.Tangents) == n {
			return
		}
	}
	if len(m.Tangents) > 0 {
		m.Tangents = nil
	}
}

func mextAccumulateBounds(positions []math3d.Vec3, wm *math3d.Mat4, bMin, bMax *[3]float64, hasBounds *bool) {
	for _, pos := range positions {
		p := pos
		if wm != nil {
			p = wm.TransformPoint(pos)
		}
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		if !mextIsFiniteFloat(x) || !mextIsFiniteFloat(y) || !mextIsFiniteFloat(z) {
			continue
		}
		if !*hasBounds {
			*bMin = [3]float64{x, y, z}
			*bMax = [3]float64{x, y, z}
			*hasBounds = true
		} else {
			bMin[0] = min(bMin[0], x)
			bMin[1] = min(bMin[1], y)
			bMin[2] = min(bMin[2], z)
			bMax[0] = max(bMax[0], x)
			bMax[1] = max(bMax[1], y)
			bMax[2] = max(bMax[2], z)
		}
	}
}

func mextIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mextCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mextCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mextCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mextCleanZero64(v[0]),
		mextCleanZero64(v[1]),
		mextCleanZero64(v[2]),
	}
}

func mextWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := atomicfile.CreateTemp(dir, ".kiln-meshextrude-*.tmp")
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
