package authormeshchest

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
	muvpDefaultMode  = "box"
	muvpDefaultAxis  = "y"
	muvpDefaultScale = 1.0
	muvpEps          = 1e-12
	muvpSeamThresh   = 0.5
)

// MeshUVProjectOptions configures UVProjectMeshBuilt and UVProjectMeshGLB.
type MeshUVProjectOptions struct {
	// Mode selects the UV projection method: "box", "planar", "cylindrical", or "spherical" (default "box").
	Mode string
	// Axis selects the primary projection axis: "x", "y", or "z" (default "y", used by planar, cylindrical, spherical).
	Axis string
	// Scale is the world-space UV tiling scale in tiles per metre (> 0, default 1.0).
	Scale float64
	// Normalize remaps projected UVs into [0, 1]^2 (default false).
	Normalize bool
	// RecomputeTangents refreshes per-vertex TANGENT attributes after UV projection (default true).
	RecomputeTangents bool
}

// DefaultMeshUVProjectOptions returns the default UV projection options.
func DefaultMeshUVProjectOptions() MeshUVProjectOptions {
	return MeshUVProjectOptions{
		Mode:              muvpDefaultMode,
		Axis:              muvpDefaultAxis,
		Scale:             muvpDefaultScale,
		Normalize:         false,
		RecomputeTangents: true,
	}
}

// ParseMeshUVProjectMode validates and canonicalizes a UV projection mode string.
func ParseMeshUVProjectMode(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "box", "planar", "cylindrical", "spherical":
		return v, nil
	default:
		return "", fmt.Errorf("meshuvproject: invalid mode %q (allowed: box, planar, cylindrical, spherical)", s)
	}
}

// ParseMeshUVProjectAxis validates and canonicalizes a UV projection axis string.
func ParseMeshUVProjectAxis(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "x", "y", "z":
		return v, nil
	default:
		return "", fmt.Errorf("meshuvproject: invalid axis %q (allowed: x, y, z)", s)
	}
}

// MeshUVProjectReport summarizes a UVProjectMeshBuilt or UVProjectMeshGLB run.
type MeshUVProjectReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	VerticesBefore      int        `json:"verticesBefore"`
	VerticesAfter       int        `json:"verticesAfter"`
	Triangles           int        `json:"triangles"`
	Mode                string     `json:"mode"`
	Axis                string     `json:"axis"`
	UVMin               [2]float64 `json:"uvMin"`
	UVMax               [2]float64 `json:"uvMax"`
}

func muvpNormalizeOptions(o *MeshUVProjectOptions) error {
	if strings.TrimSpace(o.Mode) == "" {
		o.Mode = muvpDefaultMode
	} else {
		mode, err := ParseMeshUVProjectMode(o.Mode)
		if err != nil {
			return err
		}
		o.Mode = mode
	}

	if strings.TrimSpace(o.Axis) == "" {
		o.Axis = muvpDefaultAxis
	} else {
		axis, err := ParseMeshUVProjectAxis(o.Axis)
		if err != nil {
			return err
		}
		o.Axis = axis
	}

	if !muvpIsFiniteFloat(o.Scale) || o.Scale <= 0 {
		return fmt.Errorf("meshuvproject: scale must be finite and > 0, got %v", o.Scale)
	}
	return nil
}

// UVProjectMeshBuilt projects clean TEXCOORD_0 UVs (and optionally refreshes TANGENT attributes)
// across every primitive of b in place.
func UVProjectMeshBuilt(b *scenemodel.Built, opts MeshUVProjectOptions) (MeshUVProjectReport, error) {
	if b == nil {
		return MeshUVProjectReport{}, errors.New("meshuvproject: nil built scene")
	}
	if err := muvpNormalizeOptions(&opts); err != nil {
		return MeshUVProjectReport{}, err
	}

	rep := MeshUVProjectReport{
		Mode: opts.Mode,
		Axis: opts.Axis,
	}
	hasUVBounds := false

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			rep.PrimitivesProcessed++
			rep.VerticesBefore += len(p.Mesh.Positions)
			tris := muvpProjectPart(p, opts)
			rep.VerticesAfter += len(p.Mesh.Positions)
			rep.Triangles += tris

			for _, uv := range p.Mesh.UVs {
				u, v := float64(uv.X), float64(uv.Y)
				if !hasUVBounds {
					rep.UVMin = [2]float64{u, v}
					rep.UVMax = [2]float64{u, v}
					hasUVBounds = true
				} else {
					if u < rep.UVMin[0] {
						rep.UVMin[0] = u
					}
					if v < rep.UVMin[1] {
						rep.UVMin[1] = v
					}
					if u > rep.UVMax[0] {
						rep.UVMax[0] = u
					}
					if v > rep.UVMax[1] {
						rep.UVMax[1] = v
					}
				}
			}

			for li := range p.LODs {
				lm := &p.LODs[li].Mesh
				if len(lm.Positions) == 0 {
					continue
				}
				muvpProjectMesh(lm, nil, p.LODs[li].Skin, opts)
			}
		}
	}

	if opts.RecomputeTangents {
		if _, err := ComputeMeshTangentsBuilt(b, DefaultMeshTangentsOptions()); err != nil {
			return MeshUVProjectReport{}, fmt.Errorf("meshuvproject: recompute tangents: %w", err)
		}
	}

	rep.UVMin[0] = muvpCleanZero64(rep.UVMin[0])
	rep.UVMin[1] = muvpCleanZero64(rep.UVMin[1])
	rep.UVMax[0] = muvpCleanZero64(rep.UVMax[0])
	rep.UVMax[1] = muvpCleanZero64(rep.UVMax[1])
	return rep, nil
}

// UVProjectMeshGLB loads inPath, projects TEXCOORD_0 UVs according to opts, optionally
// recomputes TANGENT attributes, and writes the resulting deterministic GLB atomically to outPath.
func UVProjectMeshGLB(inPath, outPath string, opts MeshUVProjectOptions) (MeshUVProjectReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshUVProjectReport{}, errors.New("meshuvproject: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshUVProjectReport{}, errors.New("meshuvproject: output path is required")
	}
	if err := muvpNormalizeOptions(&opts); err != nil {
		return MeshUVProjectReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshUVProjectReport{}, fmt.Errorf("meshuvproject: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshUVProjectReport{}, fmt.Errorf("meshuvproject: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshUVProjectReport{}, fmt.Errorf("meshuvproject: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshUVProjectReport{}, fmt.Errorf("meshuvproject: load %s: %s", inPath, d.Message)
			}
		}
		return MeshUVProjectReport{}, fmt.Errorf("meshuvproject: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := UVProjectMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshUVProjectReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshUVProjectReport{}, fmt.Errorf("meshuvproject: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshUVProjectReport{}, fmt.Errorf("meshuvproject: mkdir: %w", err)
	}
	if err := muvpWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshUVProjectReport{}, fmt.Errorf("meshuvproject: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

func muvpProjectPart(p *scenemodel.Part, opts MeshUVProjectOptions) int {
	vc, tris := muvpProjectMesh(&p.Mesh, p.VertexColors, p.Skin, opts)
	if p.VertexColors != nil {
		p.VertexColors = vc
	}
	return tris
}

type muvpSplitBuilder struct {
	src        *render3d.Mesh
	srcVCol    []math3d.Vec4
	srcSkin    *scenemodel.PartSkin
	sameVCol   bool
	hasNorm    bool
	hasUV2     bool
	hasCol     bool
	hasLinCol  bool
	hasTan     bool
	hasVCol    bool
	hasJoints  bool
	hasWeights bool

	positions []math3d.Vec3
	normals   []math3d.Vec3
	uvs       []math3d.Vec2
	uv2s      []math3d.Vec2
	colors    []core.Color
	linColors []math3d.Vec4
	tangents  []math3d.Vec4
	vcols     []math3d.Vec4
	joints    [][4]uint16
	weights   []math3d.Vec4
	indices   []uint32
}

func muvpNewSplitBuilder(m *render3d.Mesh, vcol []math3d.Vec4, skin *scenemodel.PartSkin, capVerts, capIdx int) *muvpSplitBuilder {
	n := len(m.Positions)
	sameVC := len(vcol) > 0 && len(m.LinearColors) == len(vcol) && &vcol[0] == &m.LinearColors[0]
	b := &muvpSplitBuilder{
		src:        m,
		srcVCol:    vcol,
		srcSkin:    skin,
		sameVCol:   sameVC,
		hasNorm:    len(m.Normals) == n,
		hasUV2:     len(m.UV2s) == n,
		hasCol:     len(m.Colors) == n,
		hasLinCol:  len(m.LinearColors) == n,
		hasTan:     len(m.Tangents) == n,
		hasVCol:    len(vcol) == n,
		hasJoints:  skin != nil && len(skin.Joints) == n,
		hasWeights: skin != nil && len(skin.Weights) == n,
		positions:  make([]math3d.Vec3, 0, capVerts),
		uvs:        make([]math3d.Vec2, 0, capVerts),
		indices:    make([]uint32, 0, capIdx),
	}
	if b.hasNorm {
		b.normals = make([]math3d.Vec3, 0, capVerts)
	}
	if b.hasUV2 {
		b.uv2s = make([]math3d.Vec2, 0, capVerts)
	}
	if b.hasCol {
		b.colors = make([]core.Color, 0, capVerts)
	}
	if b.hasLinCol {
		b.linColors = make([]math3d.Vec4, 0, capVerts)
	}
	if b.hasTan {
		b.tangents = make([]math3d.Vec4, 0, capVerts)
	}
	if b.hasVCol && !sameVC {
		b.vcols = make([]math3d.Vec4, 0, capVerts)
	}
	if b.hasJoints {
		b.joints = make([][4]uint16, 0, capVerts)
	}
	if b.hasWeights {
		b.weights = make([]math3d.Vec4, 0, capVerts)
	}
	return b
}

func (b *muvpSplitBuilder) InternalAppendVertex(orig uint32, uv math3d.Vec2) uint32 {
	idx := uint32(len(b.positions))
	b.positions = append(b.positions, b.src.Positions[orig])
	b.uvs = append(b.uvs, uv)
	if b.hasNorm {
		b.normals = append(b.normals, b.src.Normals[orig])
	}
	if b.hasUV2 {
		b.uv2s = append(b.uv2s, b.src.UV2s[orig])
	}
	if b.hasCol {
		b.colors = append(b.colors, b.src.Colors[orig])
	}
	if b.hasLinCol {
		b.linColors = append(b.linColors, b.src.LinearColors[orig])
	}
	if b.hasTan {
		b.tangents = append(b.tangents, b.src.Tangents[orig])
	}
	if b.hasVCol && !b.sameVCol {
		b.vcols = append(b.vcols, b.srcVCol[orig])
	}
	if b.hasJoints {
		b.joints = append(b.joints, b.srcSkin.Joints[orig])
	}
	if b.hasWeights {
		b.weights = append(b.weights, b.srcSkin.Weights[orig])
	}
	return idx
}

func (b *muvpSplitBuilder) Commit() []math3d.Vec4 {
	b.src.Positions = b.positions
	b.src.UVs = b.uvs
	b.src.Indices = b.indices
	if b.hasNorm {
		b.src.Normals = b.normals
	}
	if b.hasUV2 {
		b.src.UV2s = b.uv2s
	}
	if b.hasCol {
		b.src.Colors = b.colors
	}
	if b.hasLinCol {
		b.src.LinearColors = b.linColors
	}
	if b.hasTan {
		b.src.Tangents = b.tangents
	}
	if b.srcSkin != nil {
		if b.hasJoints {
			b.srcSkin.Joints = b.joints
		}
		if b.hasWeights {
			b.srcSkin.Weights = b.weights
		}
	}
	if b.sameVCol {
		return b.linColors
	}
	if b.hasVCol {
		return b.vcols
	}
	return b.srcVCol
}

func muvpProjectMesh(m *render3d.Mesh, vcol []math3d.Vec4, skin *scenemodel.PartSkin, opts MeshUVProjectOptions) ([]math3d.Vec4, int) {
	n := len(m.Positions)
	if n == 0 {
		return vcol, 0
	}
	tc := muvpTriCount(m)

	var outVCol []math3d.Vec4
	switch opts.Mode {
	case "box":
		outVCol = muvpProjectBox(m, vcol, skin, tc, opts.Scale)
	case "planar":
		muvpProjectPlanar(m, opts.Axis, opts.Scale)
		outVCol = vcol
	case "cylindrical":
		outVCol = muvpProjectCylindrical(m, vcol, skin, tc, opts.Axis, opts.Scale)
	case "spherical":
		outVCol = muvpProjectSpherical(m, vcol, skin, tc, opts.Axis)
	default:
		outVCol = vcol
	}

	if opts.Normalize {
		muvpNormalizeUVs(m.UVs)
	}
	return outVCol, tc
}

// muvpBoxPlane classifies a triangle normal into one of six outward cube projection planes:
// 0: +X, 1: -X, 2: +Y, 3: -Y, 4: +Z, 5: -Z.
func muvpBoxPlane(fn [3]float64) int {
	ax := math.Abs(fn[0])
	ay := math.Abs(fn[1])
	az := math.Abs(fn[2])
	if ax >= ay && ax >= az {
		if fn[0] >= 0 {
			return 0
		}
		return 1
	}
	if ay >= ax && ay >= az {
		if fn[1] >= 0 {
			return 2
		}
		return 3
	}
	if fn[2] >= 0 {
		return 4
	}
	return 5
}

// muvpBoxPlaneUV projects a 3D position onto the specified outward cube plane with positive winding.
func muvpBoxPlaneUV(p math3d.Vec3, plane int, scale float64) math3d.Vec2 {
	x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
	var u, v float64
	switch plane {
	case 0: // +X
		u, v = -z, y
	case 1: // -X
		u, v = z, y
	case 2: // +Y
		u, v = x, -z
	case 3: // -Y
		u, v = x, z
	case 4: // +Z
		u, v = x, y
	default: // -Z
		u, v = -x, y
	}
	return math3d.Vec2{
		X: muvpCleanZero32(float32(u * scale)),
		Y: muvpCleanZero32(float32(v * scale)),
	}
}

type muvpBoxKey struct {
	orig  uint32
	plane int
}

func muvpProjectBox(m *render3d.Mesh, vcol []math3d.Vec4, skin *scenemodel.PartSkin, tc int, scale float64) []math3d.Vec4 {
	n := len(m.Positions)
	if tc == 0 {
		m.UVs = make([]math3d.Vec2, n)
		for i, p := range m.Positions {
			plane := 2
			if len(m.Normals) == n {
				plane = muvpBoxPlane(muvpVec3To64(m.Normals[i]))
			}
			m.UVs[i] = muvpBoxPlaneUV(p, plane, scale)
		}
		return vcol
	}

	b := muvpNewSplitBuilder(m, vcol, skin, n, tc*3)
	vertMap := make(map[muvpBoxKey]uint32, n)

	for t := range tc {
		i0, i1, i2 := muvpTriIndices(m, t)
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		fn := muvpTriNormal(m, i0, i1, i2)
		plane := muvpBoxPlane(fn)

		for _, orig := range [3]uint32{i0, i1, i2} {
			key := muvpBoxKey{orig: orig, plane: plane}
			newIdx, ok := vertMap[key]
			if !ok {
				uv := muvpBoxPlaneUV(m.Positions[orig], plane, scale)
				newIdx = b.InternalAppendVertex(orig, uv)
				vertMap[key] = newIdx
			}
			b.indices = append(b.indices, newIdx)
		}
	}
	return b.Commit()
}

func muvpProjectPlanar(m *render3d.Mesh, axis string, scale float64) {
	n := len(m.Positions)
	uvs := make([]math3d.Vec2, n)
	for i, p := range m.Positions {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		var u, v float64
		switch axis {
		case "x":
			u, v = -z, y
		case "z":
			u, v = x, y
		default: // "y"
			u, v = x, -z
		}
		uvs[i] = math3d.Vec2{
			X: muvpCleanZero32(float32(u * scale)),
			Y: muvpCleanZero32(float32(v * scale)),
		}
	}
	m.UVs = uvs
}

type muvpSeamKey struct {
	orig  uint32
	uBits uint32
	vBits uint32
}

func muvpCylUV(p math3d.Vec3, center [3]float64, axis string, scale float64) (u, v float64, onAxis bool) {
	dx := float64(p.X) - center[0]
	dy := float64(p.Y) - center[1]
	dz := float64(p.Z) - center[2]

	var a, b, coord float64
	switch axis {
	case "x":
		a, b, coord = dz, dy, float64(p.X)
	case "z":
		a, b, coord = dx, dy, float64(p.Z)
	default: // "y"
		a, b, coord = dx, dz, float64(p.Y)
	}
	if a*a+b*b <= muvpEps*muvpEps {
		return 0.5, coord * scale, true
	}
	u = math.Atan2(a, b)/(2*math.Pi) + 0.5
	return u, coord * scale, false
}

func muvpProjectCylindrical(m *render3d.Mesh, vcol []math3d.Vec4, skin *scenemodel.PartSkin, tc int, axis string, scale float64) []math3d.Vec4 {
	n := len(m.Positions)
	center := muvpBoundsCenter(m.Positions)

	rawU := make([]float64, n)
	rawV := make([]float64, n)
	onAxis := make([]bool, n)
	for i, p := range m.Positions {
		rawU[i], rawV[i], onAxis[i] = muvpCylUV(p, center, axis, scale)
	}

	if tc == 0 {
		m.UVs = make([]math3d.Vec2, n)
		for i := range n {
			m.UVs[i] = math3d.Vec2{
				X: muvpCleanZero32(float32(rawU[i])),
				Y: muvpCleanZero32(float32(rawV[i])),
			}
		}
		return vcol
	}

	return muvpBuildSeamSplitMesh(m, vcol, skin, tc, rawU, rawV, onAxis)
}

func muvpSphereUV(p math3d.Vec3, center [3]float64, axis string) (u, v float64, onPole bool) {
	rx := float64(p.X) - center[0]
	ry := float64(p.Y) - center[1]
	rz := float64(p.Z) - center[2]

	var dx, dy, dz float64
	switch axis {
	case "x":
		dx, dy, dz = rz, rx, ry
	case "z":
		dx, dy, dz = rx, rz, ry
	default: // "y"
		dx, dy, dz = rx, ry, rz
	}

	r := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if r <= muvpEps {
		return 0.5, 0.5, true
	}
	cosTheta := dy / r
	if cosTheta < -1 {
		cosTheta = -1
	} else if cosTheta > 1 {
		cosTheta = 1
	}
	v = math.Acos(cosTheta) / math.Pi
	if dx*dx+dz*dz <= muvpEps*muvpEps {
		return 0.5, v, true
	}
	u = math.Atan2(dx, dz)/(2*math.Pi) + 0.5
	return u, v, false
}

func muvpProjectSpherical(m *render3d.Mesh, vcol []math3d.Vec4, skin *scenemodel.PartSkin, tc int, axis string) []math3d.Vec4 {
	n := len(m.Positions)
	center := muvpBoundsCenter(m.Positions)

	rawU := make([]float64, n)
	rawV := make([]float64, n)
	onPole := make([]bool, n)
	for i, p := range m.Positions {
		rawU[i], rawV[i], onPole[i] = muvpSphereUV(p, center, axis)
	}

	if tc == 0 {
		m.UVs = make([]math3d.Vec2, n)
		for i := range n {
			m.UVs[i] = math3d.Vec2{
				X: muvpCleanZero32(float32(rawU[i])),
				Y: muvpCleanZero32(float32(rawV[i])),
			}
		}
		return vcol
	}

	return muvpBuildSeamSplitMesh(m, vcol, skin, tc, rawU, rawV, onPole)
}

func muvpBuildSeamSplitMesh(
	m *render3d.Mesh,
	vcol []math3d.Vec4,
	skin *scenemodel.PartSkin,
	tc int,
	rawU, rawV []float64,
	singular []bool,
) []math3d.Vec4 {
	n := len(m.Positions)
	b := muvpNewSplitBuilder(m, vcol, skin, n, tc*3)
	vertMap := make(map[muvpSeamKey]uint32, n)

	for t := range tc {
		i0, i1, i2 := muvpTriIndices(m, t)
		if int(i0) >= n || int(i1) >= n || int(i2) >= n {
			continue
		}
		verts := [3]uint32{i0, i1, i2}
		us := [3]float64{rawU[i0], rawU[i1], rawU[i2]}
		vs := [3]float64{rawV[i0], rawV[i1], rawV[i2]}
		sing := [3]bool{singular[i0], singular[i1], singular[i2]}

		// Resolve seam wrap-around across non-singular vertices first.
		minU := math.Inf(1)
		maxU := math.Inf(-1)
		nonSingCount := 0
		for c := range 3 {
			if !sing[c] {
				if us[c] < minU {
					minU = us[c]
				}
				if us[c] > maxU {
					maxU = us[c]
				}
				nonSingCount++
			}
		}
		if nonSingCount >= 2 && maxU-minU > muvpSeamThresh {
			for c := range 3 {
				if !sing[c] && us[c] < muvpSeamThresh {
					us[c] += 1.0
				}
			}
		}

		// Assign pole/axis vertices the average U of the non-singular corners in this triangle.
		if nonSingCount > 0 && nonSingCount < 3 {
			sumU := 0.0
			for c := range 3 {
				if !sing[c] {
					sumU += us[c]
				}
			}
			avgU := sumU / float64(nonSingCount)
			for c := range 3 {
				if sing[c] {
					us[c] = avgU
				}
			}
		}

		for c := range 3 {
			uf := muvpCleanZero32(float32(us[c]))
			vf := muvpCleanZero32(float32(vs[c]))
			key := muvpSeamKey{
				orig:  verts[c],
				uBits: math.Float32bits(uf),
				vBits: math.Float32bits(vf),
			}
			newIdx, ok := vertMap[key]
			if !ok {
				newIdx = b.InternalAppendVertex(verts[c], math3d.Vec2{X: uf, Y: vf})
				vertMap[key] = newIdx
			}
			b.indices = append(b.indices, newIdx)
		}
	}
	return b.Commit()
}

func muvpNormalizeUVs(uvs []math3d.Vec2) {
	if len(uvs) == 0 {
		return
	}
	uMin, uMax := float64(uvs[0].X), float64(uvs[0].X)
	vMin, vMax := float64(uvs[0].Y), float64(uvs[0].Y)
	for _, uv := range uvs[1:] {
		u, v := float64(uv.X), float64(uv.Y)
		if u < uMin {
			uMin = u
		}
		if u > uMax {
			uMax = u
		}
		if v < vMin {
			vMin = v
		}
		if v > vMax {
			vMax = v
		}
	}
	uSpan := uMax - uMin
	vSpan := vMax - vMin
	for i, uv := range uvs {
		u := 0.5
		if uSpan > muvpEps {
			u = (float64(uv.X) - uMin) / uSpan
			if u < 0 {
				u = 0
			} else if u > 1 {
				u = 1
			}
		}
		v := 0.5
		if vSpan > muvpEps {
			v = (float64(uv.Y) - vMin) / vSpan
			if v < 0 {
				v = 0
			} else if v > 1 {
				v = 1
			}
		}
		uvs[i] = math3d.Vec2{
			X: muvpCleanZero32(float32(u)),
			Y: muvpCleanZero32(float32(v)),
		}
	}
}

func muvpBoundsCenter(positions []math3d.Vec3) [3]float64 {
	if len(positions) == 0 {
		return [3]float64{}
	}
	minX, maxX := float64(positions[0].X), float64(positions[0].X)
	minY, maxY := float64(positions[0].Y), float64(positions[0].Y)
	minZ, maxZ := float64(positions[0].Z), float64(positions[0].Z)
	for _, p := range positions[1:] {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		if x < minX {
			minX = x
		}
		if x > maxX {
			maxX = x
		}
		if y < minY {
			minY = y
		}
		if y > maxY {
			maxY = y
		}
		if z < minZ {
			minZ = z
		}
		if z > maxZ {
			maxZ = z
		}
	}
	return [3]float64{
		0.5 * (minX + maxX),
		0.5 * (minY + maxY),
		0.5 * (minZ + maxZ),
	}
}

func muvpTriNormal(m *render3d.Mesh, i0, i1, i2 uint32) [3]float64 {
	p0 := muvpVec3To64(m.Positions[i0])
	p1 := muvpVec3To64(m.Positions[i1])
	p2 := muvpVec3To64(m.Positions[i2])
	e1 := [3]float64{p1[0] - p0[0], p1[1] - p0[1], p1[2] - p0[2]}
	e2 := [3]float64{p2[0] - p0[0], p2[1] - p0[1], p2[2] - p0[2]}
	cr := [3]float64{
		e1[1]*e2[2] - e1[2]*e2[1],
		e1[2]*e2[0] - e1[0]*e2[2],
		e1[0]*e2[1] - e1[1]*e2[0],
	}
	if cr[0]*cr[0]+cr[1]*cr[1]+cr[2]*cr[2] > muvpEps*muvpEps {
		return cr
	}
	if len(m.Normals) == len(m.Positions) {
		n0 := muvpVec3To64(m.Normals[i0])
		n1 := muvpVec3To64(m.Normals[i1])
		n2 := muvpVec3To64(m.Normals[i2])
		avg := [3]float64{n0[0] + n1[0] + n2[0], n0[1] + n1[1] + n2[1], n0[2] + n1[2] + n2[2]}
		if avg[0]*avg[0]+avg[1]*avg[1]+avg[2]*avg[2] > muvpEps*muvpEps {
			return avg
		}
	}
	return [3]float64{0, 1, 0}
}

func muvpTriCount(m *render3d.Mesh) int {
	if len(m.Indices) > 0 {
		return len(m.Indices) / 3
	}
	return len(m.Positions) / 3
}

func muvpTriIndices(m *render3d.Mesh, tri int) (uint32, uint32, uint32) {
	base := tri * 3
	if len(m.Indices) >= base+3 {
		return m.Indices[base], m.Indices[base+1], m.Indices[base+2]
	}
	return uint32(base), uint32(base + 1), uint32(base + 2)
}

func muvpVec3To64(v math3d.Vec3) [3]float64 {
	return [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
}

func muvpIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func muvpCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func muvpCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func muvpWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshuvproject-*.tmp")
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
