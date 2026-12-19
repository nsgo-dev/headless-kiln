package authormeshchair

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultMeshSymmetryDirection is the default symmetry direction for SymmetrizeMeshBuilt and SymmetrizeMeshGLB.
	DefaultMeshSymmetryDirection = "+x-to--x"
	// DefaultMeshSymmetryWeldEpsilon is the default center-plane snap tolerance in metres.
	DefaultMeshSymmetryWeldEpsilon = 1e-4

	msymMinPlaneEps = 1e-7
	msymMinWeldTol  = 1e-5
	msymMinNormLen  = 1e-12
	msymMinAreaSq   = 1e-20
)

// MeshSymmetryOptions configures SymmetrizeMeshBuilt and SymmetrizeMeshGLB.
type MeshSymmetryOptions struct {
	// Direction selects the kept half-space and mirrored target:
	// "+x-to--x", "-x-to-+x", "+y-to--y", "-y-to-+y", "+z-to--z", or "-z-to-+z" (default "+x-to--x").
	Direction string
	// Offset is the symmetry plane coordinate along the chosen axis (default 0).
	Offset float64
	// WeldEpsilon snaps vertices within WeldEpsilon of the symmetry plane directly onto Offset (>= 0, default 1e-4).
	WeldEpsilon float64
	// WeldEpsilonSet distinguishes an explicit WeldEpsilon of 0 from an unset zero value.
	WeldEpsilonSet bool
	// MirrorUV mirrors U (u' = 1 - u) on the mirrored half when true.
	MirrorUV bool
	// ShiftUV adds an optional U offset (e.g. +1.0) to the mirrored half's UVs.
	ShiftUV float64
	// RecomputeNormals recomputes smooth area-weighted normals across the welded center seam.
	RecomputeNormals bool
	// Bones selects whether the mirrored half of a skinned part binds to the opposite-side joints; the zero value rebinds a half mirrored across X.
	Bones MirrorBones
}

// DefaultMeshSymmetryOptions returns the default options for SymmetrizeMeshBuilt and SymmetrizeMeshGLB.
func DefaultMeshSymmetryOptions() MeshSymmetryOptions {
	return MeshSymmetryOptions{
		Direction:        DefaultMeshSymmetryDirection,
		Offset:           0,
		WeldEpsilon:      DefaultMeshSymmetryWeldEpsilon,
		WeldEpsilonSet:   true,
		MirrorUV:         false,
		ShiftUV:          0,
		RecomputeNormals: false,
	}
}

// ParseMeshSymmetryDirection validates and normalizes a symmetry direction string.
func ParseMeshSymmetryDirection(s string) (string, error) {
	dir := strings.ToLower(strings.TrimSpace(s))
	switch dir {
	case "+x-to--x", "-x-to-+x", "+y-to--y", "-y-to-+y", "+z-to--z", "-z-to-+z":
		return dir, nil
	default:
		return "", fmt.Errorf("meshsymmetry: invalid direction %q (want +x-to--x, -x-to-+x, +y-to--y, -y-to-+y, +z-to--z, or -z-to-+z)", s)
	}
}

// MeshSymmetryReport summarizes a SymmetrizeMeshBuilt or SymmetrizeMeshGLB run.
type MeshSymmetryReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	Direction           string     `json:"direction"`
	Offset              float64    `json:"offset"`
	InputTriangles      int        `json:"inputTriangles"`
	KeptHalfTriangles   int        `json:"keptHalfTriangles"`
	OutputTriangles     int        `json:"outputTriangles"`
	CenterSnappedVerts  int        `json:"centerSnappedVerts"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
	MirrorBonesReport
}

func msymDirectionAxisSign(dir string) (axis int, keepSign float64) {
	switch dir {
	case "+x-to--x":
		return 0, 1
	case "-x-to-+x":
		return 0, -1
	case "+y-to--y":
		return 1, 1
	case "-y-to-+y":
		return 1, -1
	case "+z-to--z":
		return 2, 1
	case "-z-to-+z":
		return 2, -1
	default:
		return 0, 1
	}
}

func msymNormalizeOptions(o *MeshSymmetryOptions) error {
	if strings.TrimSpace(o.Direction) == "" {
		o.Direction = DefaultMeshSymmetryDirection
	} else {
		dir, err := ParseMeshSymmetryDirection(o.Direction)
		if err != nil {
			return err
		}
		o.Direction = dir
	}
	if !msymIsFinite(o.Offset) {
		return fmt.Errorf("meshsymmetry: offset must be finite, got %v", o.Offset)
	}
	if !o.WeldEpsilonSet && o.WeldEpsilon == 0 {
		o.WeldEpsilon = DefaultMeshSymmetryWeldEpsilon
	}
	if !msymIsFinite(o.WeldEpsilon) || o.WeldEpsilon < 0 {
		return fmt.Errorf("meshsymmetry: weld must be >= 0 and finite, got %v", o.WeldEpsilon)
	}
	if !msymIsFinite(o.ShiftUV) {
		return fmt.Errorf("meshsymmetry: shift-uv must be finite, got %v", o.ShiftUV)
	}
	return nil
}

type msymPrimRef struct {
	part     *scenemodel.Part
	jointMap []uint16
	hasWM    bool
	wm       math3d.Mat4
	invWM    math3d.Mat4
	hasInvWM bool
}

type msymVert struct {
	pos      [3]float64
	norm     [3]float64
	uv       [2]float64
	uv2      [2]float64
	tangent  [4]float64
	color    core.Color
	linColor math3d.Vec4
	vColor   math3d.Vec4
	joints   [4]uint16
	weights  math3d.Vec4
}

type msymTri struct {
	v [3]msymVert
}

type msymPartStats struct {
	inputTris     int
	keptHalfTris  int
	outputTris    int
	centerSnapped int
	remapped      int
}

// SymmetrizeMeshBuilt clips all mesh primitives in b to the kept half-space defined by
// opts.Direction and opts.Offset, discards the opposite half, snaps near-plane vertices
// onto the symmetry plane, mirrors the kept half with reversed triangle winding and
// reflected normals, and optionally mirrors/shifts UVs and recomputes smooth normals.
func SymmetrizeMeshBuilt(b *scenemodel.Built, opts MeshSymmetryOptions) (MeshSymmetryReport, error) {
	if b == nil {
		return MeshSymmetryReport{}, errors.New("meshsymmetry: nil built scene")
	}
	if err := msymNormalizeOptions(&opts); err != nil {
		return MeshSymmetryReport{}, err
	}

	axis, keepSign := msymDirectionAxisSign(opts.Direction)
	rep := MeshSymmetryReport{
		Direction: opts.Direction,
		Offset:    msymCleanZero64(opts.Offset),
	}

	bones := NewMirrorBoneMaps(opts.Bones, &rep.MirrorBonesReport)
	ident := math3d.Mat4Identity()
	prims := make([]msymPrimRef, 0)
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		var wm, invWM math3d.Mat4
		hasWM := false
		hasInvWM := false
		if d.Node != nil {
			m := d.Node.WorldMatrix()
			if m != ident {
				wm = m
				hasWM = true
				if inv, ok := m.Inverse(); ok {
					invWM = inv
					hasInvWM = true
				}
			}
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			prims = append(prims, msymPrimRef{
				part:     p,
				jointMap: bones.Part(d, p, axis),
				hasWM:    hasWM,
				wm:       wm,
				invWM:    invWM,
				hasInvWM: hasInvWM,
			})
		}
	}

	rep.PrimitivesProcessed = len(prims)
	if len(prims) == 0 {
		return rep, nil
	}

	var bMin, bMax [3]float64
	hasBounds := false

	for pi := range prims {
		pr := &prims[pi]
		p := pr.part
		stats := msymSymmetrizePart(p, axis, keepSign, opts, pr.jointMap, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
		rep.InputTriangles += stats.inputTris
		rep.KeptHalfTriangles += stats.keptHalfTris
		rep.OutputTriangles += stats.outputTris
		rep.CenterSnappedVerts += stats.centerSnapped
		rep.RemappedVertices += stats.remapped

		for li := range p.LODs {
			lodPart := mirrorLODPart(p, &p.LODs[li])
			msymSymmetrizePart(&lodPart, axis, keepSign, opts, pr.jointMap, pr.hasWM, pr.hasInvWM, pr.wm, pr.invWM)
			setMirroredLOD(&p.LODs[li], &lodPart)
		}

		for _, pos := range p.Mesh.Positions {
			wp := pos
			if pr.hasWM {
				wp = pr.wm.TransformPoint(pos)
			}
			if msymIsFiniteVec3(wp) {
				msymIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &bMin, &bMax, &hasBounds)
			}
		}
	}

	if hasBounds {
		rep.BoundsMin = msymCleanVec3_64(bMin)
		rep.BoundsMax = msymCleanVec3_64(bMax)
	}
	return rep, nil
}

// SymmetrizeMeshGLB loads inPath, symmetrizes all mesh primitives according to opts,
// and writes the resulting deterministic GLB atomically to outPath.
func SymmetrizeMeshGLB(inPath, outPath string, opts MeshSymmetryOptions) (MeshSymmetryReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshSymmetryReport{}, errors.New("meshsymmetry: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshSymmetryReport{}, errors.New("meshsymmetry: output path is required")
	}
	if err := msymNormalizeOptions(&opts); err != nil {
		return MeshSymmetryReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshSymmetryReport{}, fmt.Errorf("meshsymmetry: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshSymmetryReport{}, fmt.Errorf("meshsymmetry: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshSymmetryReport{}, fmt.Errorf("meshsymmetry: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshSymmetryReport{}, fmt.Errorf("meshsymmetry: load %s: %s", inPath, d.Message)
			}
		}
		return MeshSymmetryReport{}, fmt.Errorf("meshsymmetry: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := SymmetrizeMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshSymmetryReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshSymmetryReport{}, fmt.Errorf("meshsymmetry: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSymmetryReport{}, fmt.Errorf("meshsymmetry: mkdir: %w", err)
	}
	if err := msymWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSymmetryReport{}, fmt.Errorf("meshsymmetry: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func msymSymmetrizePart(
	p *scenemodel.Part,
	axis int,
	keepSign float64,
	opts MeshSymmetryOptions,
	jointMap []uint16,
	hasWM, hasInvWM bool,
	wm, invWM math3d.Mat4,
) msymPartStats {
	m := &p.Mesh
	origN := len(m.Positions)
	tris := msymExtractTriangles(m)
	stats := msymPartStats{
		inputTris: len(tris),
	}
	if origN == 0 || len(tris) == 0 {
		return stats
	}

	hasNormals := len(m.Normals) == origN
	hasUV := len(m.UVs) == origN
	hasUV2 := len(m.UV2s) == origN
	hasTangents := len(m.Tangents) == origN
	hasColors := len(m.Colors) == origN
	hasLinColors := len(m.LinearColors) == origN
	hasVtxColors := len(p.VertexColors) == origN
	hasSkin := p.Skin != nil && len(p.Skin.Joints) == origN && len(p.Skin.Weights) == origN

	var normToWorld math3d.Mat3
	if hasWM && hasInvWM {
		normToWorld = invWM.Mat3().Transpose()
	}

	// Unpack source vertices into world space.
	srcVerts := make([]msymVert, origN)
	for i := range origN {
		pos := m.Positions[i]
		if hasWM {
			pos = wm.TransformPoint(pos)
		}
		v := msymVert{
			pos: [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)},
		}
		if hasNormals {
			n := m.Normals[i]
			if hasWM && hasInvWM {
				n = normToWorld.MulVec3(n)
			}
			if u, ok := msymNormalize3([3]float64{float64(n.X), float64(n.Y), float64(n.Z)}); ok {
				v.norm = u
			} else {
				v.norm = [3]float64{float64(n.X), float64(n.Y), float64(n.Z)}
			}
		}
		if hasUV {
			v.uv = [2]float64{float64(m.UVs[i].X), float64(m.UVs[i].Y)}
		}
		if hasUV2 {
			v.uv2 = [2]float64{float64(m.UV2s[i].X), float64(m.UV2s[i].Y)}
		}
		if hasTangents {
			t := m.Tangents[i]
			dir := math3d.Vec3{X: t.X, Y: t.Y, Z: t.Z}
			if hasWM {
				dir = msymTransformDir(wm, dir)
			}
			if u, ok := msymNormalize3([3]float64{float64(dir.X), float64(dir.Y), float64(dir.Z)}); ok {
				v.tangent = [4]float64{u[0], u[1], u[2], float64(t.W)}
			} else {
				v.tangent = [4]float64{float64(t.X), float64(t.Y), float64(t.Z), float64(t.W)}
			}
		}
		if hasColors {
			v.color = m.Colors[i]
		}
		if hasLinColors {
			v.linColor = m.LinearColors[i]
		}
		if hasVtxColors {
			v.vColor = p.VertexColors[i]
		}
		if hasSkin {
			v.joints = p.Skin.Joints[i]
			v.weights = p.Skin.Weights[i]
		}
		srcVerts[i] = v
	}

	planeEps := opts.WeldEpsilon
	if planeEps < msymMinPlaneEps {
		planeEps = msymMinPlaneEps
	}

	keptTris := make([]msymTri, 0, len(tris))
	for _, tIdx := range tris {
		v0, v1, v2 := srcVerts[tIdx[0]], srcVerts[tIdx[1]], srcVerts[tIdx[2]]
		d0 := (v0.pos[axis] - opts.Offset) * keepSign
		d1 := (v1.pos[axis] - opts.Offset) * keepSign
		d2 := (v2.pos[axis] - opts.Offset) * keepSign

		in0 := d0 >= -planeEps
		in1 := d1 >= -planeEps
		in2 := d2 >= -planeEps

		// Discard triangles completely outside the kept half-space.
		if !in0 && !in1 && !in2 {
			continue
		}
		// Discard triangles lying coplanar on the symmetry plane to avoid internal double walls.
		if d0 <= planeEps && d1 <= planeEps && d2 <= planeEps {
			continue
		}

		if in0 && in1 && in2 {
			keptTris = append(keptTris, msymTri{v: [3]msymVert{v0, v1, v2}})
			continue
		}

		poly := msymClipTriangleHalf(v0, v1, v2, d0, d1, d2, planeEps, axis, opts.Offset, hasNormals, hasTangents)
		for k := 1; k+1 < len(poly); k++ {
			tri := msymTri{v: [3]msymVert{poly[0], poly[k], poly[k+1]}}
			if msymTriAreaSq(tri.v[0].pos, tri.v[1].pos, tri.v[2].pos) > msymMinAreaSq {
				keptTris = append(keptTris, tri)
			}
		}
	}

	if len(keptTris) == 0 {
		m.Positions = nil
		m.Normals = nil
		m.UVs = nil
		m.UV2s = nil
		m.Tangents = nil
		m.Colors = nil
		m.LinearColors = nil
		m.Indices = nil
		if hasVtxColors {
			p.VertexColors = nil
		}
		if hasSkin {
			p.Skin.Joints = nil
			p.Skin.Weights = nil
		}
		return stats
	}

	// Build deduplicated kept-half vertex buffer while snapping near-plane vertices onto Offset.
	type msymVertKey struct {
		px, py, pz int64
		nx, ny, nz int64
		u, v       int64
		u2, v2     int64
		onPlane    bool
	}
	quantize := func(x float64) int64 {
		return int64(math.Round(x * 1e6))
	}

	keptVerts := make([]msymVert, 0, len(keptTris)*3)
	keptIndices := make([]uint32, 0, len(keptTris)*3)
	vertMap := make(map[msymVertKey]uint32, len(keptTris)*2)
	centerSnapped := 0

	for ti := range keptTris {
		var triIdx [3]uint32
		for c := range 3 {
			v := keptTris[ti].v[c]
			onPlane := math.Abs(v.pos[axis]-opts.Offset) <= opts.WeldEpsilon
			if onPlane {
				v.pos[axis] = opts.Offset
			}
			key := msymVertKey{
				px:      quantize(v.pos[0]),
				py:      quantize(v.pos[1]),
				pz:      quantize(v.pos[2]),
				onPlane: onPlane,
			}
			if hasNormals {
				key.nx = quantize(v.norm[0])
				key.ny = quantize(v.norm[1])
				key.nz = quantize(v.norm[2])
			}
			if hasUV {
				key.u = quantize(v.uv[0])
				key.v = quantize(v.uv[1])
			}
			if hasUV2 {
				key.u2 = quantize(v.uv2[0])
				key.v2 = quantize(v.uv2[1])
			}
			if idx, ok := vertMap[key]; ok {
				triIdx[c] = idx
			} else {
				idx = uint32(len(keptVerts))
				keptVerts = append(keptVerts, v)
				vertMap[key] = idx
				triIdx[c] = idx
				if onPlane {
					centerSnapped++
				}
			}
		}
		if triIdx[0] == triIdx[1] || triIdx[1] == triIdx[2] || triIdx[2] == triIdx[0] {
			continue
		}
		keptIndices = append(keptIndices, triIdx[0], triIdx[1], triIdx[2])
	}

	keptHalfTris := len(keptIndices) / 3
	if keptHalfTris == 0 {
		m.Positions = nil
		m.Normals = nil
		m.UVs = nil
		m.UV2s = nil
		m.Tangents = nil
		m.Colors = nil
		m.LinearColors = nil
		m.Indices = nil
		if hasVtxColors {
			p.VertexColors = nil
		}
		if hasSkin {
			p.Skin.Joints = nil
			p.Skin.Weights = nil
		}
		return stats
	}

	keptVCount := len(keptVerts)
	totalV := keptVCount * 2

	var normToLocal math3d.Mat3
	if hasWM && hasInvWM {
		normToLocal = wm.Mat3().Transpose()
	}

	outPositions := make([]math3d.Vec3, totalV)
	var outNormals []math3d.Vec3
	if hasNormals {
		outNormals = make([]math3d.Vec3, totalV)
	}
	var outUVs []math3d.Vec2
	if hasUV {
		outUVs = make([]math3d.Vec2, totalV)
	}
	var outUV2s []math3d.Vec2
	if hasUV2 {
		outUV2s = make([]math3d.Vec2, totalV)
	}
	var outTangents []math3d.Vec4
	if hasTangents {
		outTangents = make([]math3d.Vec4, totalV)
	}
	var outColors []core.Color
	if hasColors {
		outColors = make([]core.Color, totalV)
	}
	var outLinColors []math3d.Vec4
	if hasLinColors {
		outLinColors = make([]math3d.Vec4, totalV)
	}
	var outVtxColors []math3d.Vec4
	if hasVtxColors {
		outVtxColors = make([]math3d.Vec4, totalV)
	}
	var outJoints [][4]uint16
	var outWeights []math3d.Vec4
	if hasSkin {
		outJoints = make([][4]uint16, totalV)
		outWeights = make([]math3d.Vec4, totalV)
	}

	toLocalPos := func(wp [3]float64) math3d.Vec3 {
		v := math3d.Vec3{X: float32(wp[0]), Y: float32(wp[1]), Z: float32(wp[2])}
		if hasWM && hasInvWM {
			v = invWM.TransformPoint(v)
		}
		return msymCleanVec3(v)
	}
	toLocalNorm := func(wn [3]float64) math3d.Vec3 {
		v := math3d.Vec3{X: float32(wn[0]), Y: float32(wn[1]), Z: float32(wn[2])}
		if hasWM && hasInvWM {
			v = normToLocal.MulVec3(v)
			v = msymNormalizeVec3(v, v)
		}
		return msymCleanVec3(v)
	}
	toLocalDir := func(wd [3]float64) math3d.Vec3 {
		v := math3d.Vec3{X: float32(wd[0]), Y: float32(wd[1]), Z: float32(wd[2])}
		if hasWM && hasInvWM {
			v = msymTransformDir(invWM, v)
			v = msymNormalizeVec3(v, v)
		}
		return msymCleanVec3(v)
	}

	for i, kv := range keptVerts {
		// Kept half vertex.
		outPositions[i] = toLocalPos(kv.pos)
		// Mirrored half vertex reflected across Offset along axis.
		mp := kv.pos
		mp[axis] = 2.0*opts.Offset - mp[axis]
		outPositions[keptVCount+i] = toLocalPos(mp)

		if hasNormals {
			outNormals[i] = toLocalNorm(kv.norm)
			mn := kv.norm
			mn[axis] = -mn[axis]
			outNormals[keptVCount+i] = toLocalNorm(mn)
		}
		if hasUV {
			outUVs[i] = math3d.Vec2{
				X: msymCleanZero(float32(kv.uv[0])),
				Y: msymCleanZero(float32(kv.uv[1])),
			}
			mu := kv.uv[0]
			if opts.MirrorUV {
				mu = 1.0 - mu
			}
			if opts.ShiftUV != 0 {
				mu += opts.ShiftUV
			}
			outUVs[keptVCount+i] = math3d.Vec2{
				X: msymCleanZero(float32(mu)),
				Y: msymCleanZero(float32(kv.uv[1])),
			}
		}
		if hasUV2 {
			uv2 := math3d.Vec2{
				X: msymCleanZero(float32(kv.uv2[0])),
				Y: msymCleanZero(float32(kv.uv2[1])),
			}
			outUV2s[i] = uv2
			outUV2s[keptVCount+i] = uv2
		}
		if hasTangents {
			kd := toLocalDir([3]float64{kv.tangent[0], kv.tangent[1], kv.tangent[2]})
			outTangents[i] = math3d.Vec4{X: kd.X, Y: kd.Y, Z: kd.Z, W: msymCleanZero(float32(kv.tangent[3]))}
			md := [3]float64{kv.tangent[0], kv.tangent[1], kv.tangent[2]}
			md[axis] = -md[axis]
			ld := toLocalDir(md)
			outTangents[keptVCount+i] = math3d.Vec4{X: ld.X, Y: ld.Y, Z: ld.Z, W: msymCleanZero(float32(-kv.tangent[3]))}
		}
		if hasColors {
			outColors[i] = kv.color
			outColors[keptVCount+i] = kv.color
		}
		if hasLinColors {
			outLinColors[i] = kv.linColor
			outLinColors[keptVCount+i] = kv.linColor
		}
		if hasVtxColors {
			outVtxColors[i] = kv.vColor
			outVtxColors[keptVCount+i] = kv.vColor
		}
		if hasSkin {
			outJoints[i] = kv.joints
			outJoints[keptVCount+i] = kv.joints
			outWeights[i] = kv.weights
			outWeights[keptVCount+i] = kv.weights
			// A centre-seam vertex's copy keeps the original's joints, so the seam it shares with it does not tear.
			if jointMap != nil && math.Abs(kv.pos[axis]-opts.Offset) > opts.WeldEpsilon && MirrorRemapJoints(&outJoints[keptVCount+i], kv.weights, jointMap) {
				stats.remapped++
			}
		}
	}

	outIndices := make([]uint32, keptHalfTris*6)
	copy(outIndices, keptIndices)
	vOff := uint32(keptVCount)
	for t := range keptHalfTris {
		src := t * 3
		dst := (keptHalfTris + t) * 3
		i0 := keptIndices[src]
		i1 := keptIndices[src+1]
		i2 := keptIndices[src+2]
		// Reverse triangle winding (i0, i1, i2) -> (i0, i2, i1) so mirrored face normals point outward.
		outIndices[dst] = vOff + i0
		outIndices[dst+1] = vOff + i2
		outIndices[dst+2] = vOff + i1
	}

	m.Positions = outPositions
	m.Normals = outNormals
	m.UVs = outUVs
	m.UV2s = outUV2s
	m.Tangents = outTangents
	m.Colors = outColors
	m.LinearColors = outLinColors
	m.Indices = outIndices
	if hasVtxColors {
		p.VertexColors = outVtxColors
	}
	if hasSkin {
		p.Skin.Joints = outJoints
		p.Skin.Weights = outWeights
	}

	if opts.RecomputeNormals && len(m.Positions) > 0 && len(m.Indices) >= 3 {
		weldTol := opts.WeldEpsilon
		if weldTol < msymMinWeldTol {
			weldTol = msymMinWeldTol
		}
		msymRecomputeAreaWeightedNormals(m, weldTol)
	}

	stats.keptHalfTris = keptHalfTris
	stats.outputTris = keptHalfTris * 2
	stats.centerSnapped = centerSnapped
	return stats
}

// msymClipTriangleHalf clips a triangle against the half-space d >= 0 using
// Sutherland-Hodgman polygon clipping, interpolating all vertex attributes.
func msymClipTriangleHalf(
	v0, v1, v2 msymVert,
	d0, d1, d2 float64,
	planeEps float64,
	axis int,
	offset float64,
	hasNormals, hasTangents bool,
) []msymVert {
	verts := [3]msymVert{v0, v1, v2}
	dists := [3]float64{d0, d1, d2}
	out := make([]msymVert, 0, 4)

	for i := range 3 {
		j := (i + 1) % 3
		a, b := verts[i], verts[j]
		da, db := dists[i], dists[j]
		aIn := da >= -planeEps
		bIn := db >= -planeEps

		switch {
		case aIn && bIn:
			out = append(out, b)
		case aIn && !bIn:
			if da > planeEps {
				t := da / (da - db)
				out = append(out, msymLerpVert(a, b, t, axis, offset, hasNormals, hasTangents))
			}
		case !aIn && bIn:
			if db > planeEps {
				t := da / (da - db)
				out = append(out, msymLerpVert(a, b, t, axis, offset, hasNormals, hasTangents))
			}
			out = append(out, b)
		}
	}
	return out
}

func msymLerpVert(a, b msymVert, t float64, axis int, offset float64, hasNormals, hasTangents bool) msymVert {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	s := 1.0 - t
	var out msymVert
	out.pos = [3]float64{
		a.pos[0]*s + b.pos[0]*t,
		a.pos[1]*s + b.pos[1]*t,
		a.pos[2]*s + b.pos[2]*t,
	}
	out.pos[axis] = offset

	if hasNormals {
		n := [3]float64{
			a.norm[0]*s + b.norm[0]*t,
			a.norm[1]*s + b.norm[1]*t,
			a.norm[2]*s + b.norm[2]*t,
		}
		if u, ok := msymNormalize3(n); ok {
			out.norm = u
		} else {
			out.norm = a.norm
		}
	}

	out.uv = [2]float64{
		a.uv[0]*s + b.uv[0]*t,
		a.uv[1]*s + b.uv[1]*t,
	}
	out.uv2 = [2]float64{
		a.uv2[0]*s + b.uv2[0]*t,
		a.uv2[1]*s + b.uv2[1]*t,
	}

	if hasTangents {
		td := [3]float64{
			a.tangent[0]*s + b.tangent[0]*t,
			a.tangent[1]*s + b.tangent[1]*t,
			a.tangent[2]*s + b.tangent[2]*t,
		}
		if u, ok := msymNormalize3(td); ok {
			out.tangent = [4]float64{u[0], u[1], u[2], a.tangent[3]}
		} else {
			out.tangent = a.tangent
		}
	}

	ft := float32(t)
	fs := float32(s)
	out.color = msymLerpColor(a.color, b.color, s, t)
	out.linColor = msymLerpVec4(a.linColor, b.linColor, fs, ft)
	out.vColor = msymLerpVec4(a.vColor, b.vColor, fs, ft)

	// Pick nearest endpoint's skinning weights to avoid merging unrelated joint indices.
	if t < 0.5 {
		out.joints = a.joints
		out.weights = a.weights
	} else {
		out.joints = b.joints
		out.weights = b.weights
	}
	return out
}

func msymLerpColor(a, b core.Color, s, t float64) core.Color {
	lerpByte := func(ca, cb uint32) uint32 {
		v := math.Round(float64(ca)*s + float64(cb)*t)
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint32(v)
	}
	r := lerpByte((uint32(a)>>24)&0xff, (uint32(b)>>24)&0xff)
	g := lerpByte((uint32(a)>>16)&0xff, (uint32(b)>>16)&0xff)
	bl := lerpByte((uint32(a)>>8)&0xff, (uint32(b)>>8)&0xff)
	al := lerpByte(uint32(a)&0xff, uint32(b)&0xff)
	return core.Color((r << 24) | (g << 16) | (bl << 8) | al)
}

func msymLerpVec4(a, b math3d.Vec4, s, t float32) math3d.Vec4 {
	return math3d.Vec4{
		X: a.X*s + b.X*t,
		Y: a.Y*s + b.Y*t,
		Z: a.Z*s + b.Z*t,
		W: a.W*s + b.W*t,
	}
}

type msymCellKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type msymDSU struct {
	parent []int
	rank   []uint8
}

func msymNewDSU(n int) *msymDSU {
	p := make([]int, n)
	for i := range n {
		p[i] = i
	}
	return &msymDSU{parent: p, rank: make([]uint8, n)}
}

func (d *msymDSU) Find(x int) int {
	for d.parent[x] != x {
		d.parent[x] = d.parent[d.parent[x]]
		x = d.parent[x]
	}
	return x
}

func (d *msymDSU) Union(a, b int) {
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

// msymRecomputeAreaWeightedNormals computes smooth area-weighted vertex normals
// across spatially welded vertex positions (including across the center seam).
func msymRecomputeAreaWeightedNormals(m *render3d.Mesh, weldTol float64) {
	n := len(m.Positions)
	tc := len(m.Indices) / 3
	if n == 0 || tc == 0 {
		return
	}

	dsu := msymNewDSU(n)
	invCell := 1.0 / weldTol
	tolSq := weldTol * weldTol
	grid := make(map[msymCellKey][]int, n)
	lpos := make([][3]float64, n)
	for i, pos := range m.Positions {
		lp := [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)}
		lpos[i] = lp
		if !msymIsFinite3(lp) {
			continue
		}
		cell := msymCellKey{
			X: int64(math.Floor(lp[0] * invCell)),
			Y: int64(math.Floor(lp[1] * invCell)),
			Z: int64(math.Floor(lp[2] * invCell)),
		}
		matched := false
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					nb := msymCellKey{X: cell.X + dx, Y: cell.Y + dy, Z: cell.Z + dz}
					for _, repV := range grid[nb] {
						if msymDistSq3(lp, lpos[repV]) <= tolSq {
							dsu.Union(i, repV)
							matched = true
						}
					}
				}
			}
		}
		if !matched {
			grid[cell] = append(grid[cell], i)
		}
	}

	accum := make([][3]float64, n)
	for t := range tc {
		base := t * 3
		i0, i1, i2 := m.Indices[base], m.Indices[base+1], m.Indices[base+2]
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		p0, p1, p2 := lpos[i0], lpos[i1], lpos[i2]
		// Unnormalized cross product has magnitude 2 * triangle_area (area-weighted normal).
		areaNorm := msymCross3(msymSub3(p1, p0), msymSub3(p2, p0))
		if !msymIsFinite3(areaNorm) {
			continue
		}
		for _, vi := range [3]uint32{i0, i1, i2} {
			r := dsu.Find(int(vi))
			accum[r][0] += areaNorm[0]
			accum[r][1] += areaNorm[1]
			accum[r][2] += areaNorm[2]
		}
	}

	outNorms := make([]math3d.Vec3, n)
	for i := range n {
		r := dsu.Find(i)
		if unit, ok := msymNormalize3(accum[r]); ok {
			outNorms[i] = math3d.Vec3{
				X: msymCleanZero(float32(unit[0])),
				Y: msymCleanZero(float32(unit[1])),
				Z: msymCleanZero(float32(unit[2])),
			}
		} else if len(m.Normals) == n {
			outNorms[i] = msymCleanVec3(m.Normals[i])
		} else {
			outNorms[i] = math3d.Vec3{Y: 1}
		}
	}
	m.Normals = outNorms
}

func msymExtractTriangles(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	if n < 3 {
		return nil
	}
	if len(m.Indices) >= 3 {
		tc := len(m.Indices) / 3
		tris := make([][3]int, 0, tc)
		for t := range tc {
			i0 := int(m.Indices[t*3])
			i1 := int(m.Indices[t*3+1])
			i2 := int(m.Indices[t*3+2])
			if i0 >= n || i1 >= n || i2 >= n {
				continue
			}
			tris = append(tris, [3]int{i0, i1, i2})
		}
		return tris
	}
	tc := n / 3
	tris := make([][3]int, tc)
	for t := range tc {
		tris[t] = [3]int{t * 3, t*3 + 1, t*3 + 2}
	}
	return tris
}

func msymTransformDir(m math3d.Mat4, v math3d.Vec3) math3d.Vec3 {
	p0 := m.TransformPoint(math3d.Vec3{})
	p1 := m.TransformPoint(v)
	return math3d.Vec3{X: p1.X - p0.X, Y: p1.Y - p0.Y, Z: p1.Z - p0.Z}
}

func msymNormalizeVec3(v, fallback math3d.Vec3) math3d.Vec3 {
	if u, ok := msymNormalize3([3]float64{float64(v.X), float64(v.Y), float64(v.Z)}); ok {
		return math3d.Vec3{X: float32(u[0]), Y: float32(u[1]), Z: float32(u[2])}
	}
	return fallback
}

func msymSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func msymCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func msymTriAreaSq(a, b, c [3]float64) float64 {
	cr := msymCross3(msymSub3(b, a), msymSub3(c, a))
	return cr[0]*cr[0] + cr[1]*cr[1] + cr[2]*cr[2]
}

func msymDistSq3(a, b [3]float64) float64 {
	dx, dy, dz := a[0]-b[0], a[1]-b[1], a[2]-b[2]
	return dx*dx + dy*dy + dz*dz
}

func msymNormalize3(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if !msymIsFinite(l) || l <= msymMinNormLen {
		return [3]float64{}, false
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}, true
}

func msymIncludeBounds(v [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
	if !*hasBounds {
		*bMin = v
		*bMax = v
		*hasBounds = true
		return
	}
	for i := range 3 {
		if v[i] < bMin[i] {
			bMin[i] = v[i]
		}
		if v[i] > bMax[i] {
			bMax[i] = v[i]
		}
	}
}

func msymIsFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func msymIsFinite3(v [3]float64) bool {
	return msymIsFinite(v[0]) && msymIsFinite(v[1]) && msymIsFinite(v[2])
}

func msymIsFiniteVec3(v math3d.Vec3) bool {
	return msymIsFinite(float64(v.X)) && msymIsFinite(float64(v.Y)) && msymIsFinite(float64(v.Z))
}

func msymCleanZero(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func msymCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func msymCleanVec3(v math3d.Vec3) math3d.Vec3 {
	return math3d.Vec3{
		X: msymCleanZero(v.X),
		Y: msymCleanZero(v.Y),
		Z: msymCleanZero(v.Z),
	}
}

func msymCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		msymCleanZero64(v[0]),
		msymCleanZero64(v[1]),
		msymCleanZero64(v[2]),
	}
}

func msymWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".kiln-meshsymmetry-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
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
	ok = true
	return nil
}
