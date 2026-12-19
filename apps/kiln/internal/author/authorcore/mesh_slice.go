package authorcore

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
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
	"github.com/nsgo-dev/nsgo/core"
)

const (
	mslcDefaultAxis   = "y"
	mslcDefaultKeep   = "above"
	mslcPlaneEps      = 1e-6
	mslcWeldScale     = 1e5
	mslcEps           = 1e-12
	mslcCollinearEps  = 1e-10
	mslcMinLoopArea2D = 1e-10
)

// MeshSliceOptions configures SliceMeshBuilt and SliceMeshGLB for planar mesh
// bisection and optional cut-face capping.
type MeshSliceOptions struct {
	// Axis selects the cutting plane normal axis: "x", "y", "z", or "custom"
	// (case-insensitive, default "y"). When Normal is non-zero, Axis is treated
	// as "custom".
	Axis string
	// Normal is an explicit 3D cutting plane normal (normalized automatically)
	// used when Axis is "custom" or when Normal is non-zero.
	Normal [3]float64
	// Offset is the signed distance along the plane normal in metres (default 0).
	// The cutting plane is dot(p, n) = Offset.
	Offset float64
	// Keep selects which half-space(s) to keep: "above" (dot(p,n) >= Offset),
	// "below" (dot(p,n) <= Offset), or "both" (default "above").
	Keep string
	// Gap separates the two halves along +/-Normal when Keep is "both"
	// (must be >= 0, default 0).
	Gap float64
	// Cap triangulates closed cut-plane boundary loops with outward-facing
	// normals and planar UVs (default true).
	Cap bool
	// RecomputeNormals recomputes vertex normals (and refreshes tangents when
	// present) after slicing (default false).
	RecomputeNormals bool
}

// DefaultMeshSliceOptions returns the default options for SliceMeshBuilt and SliceMeshGLB.
func DefaultMeshSliceOptions() MeshSliceOptions {
	return MeshSliceOptions{
		Axis:             mslcDefaultAxis,
		Offset:           0,
		Keep:             mslcDefaultKeep,
		Gap:              0,
		Cap:              true,
		RecomputeNormals: false,
	}
}

// ParseMeshSliceAxis validates and normalizes a slice axis ("x", "y", "z", or "custom").
func ParseMeshSliceAxis(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "x":
		return "x", nil
	case "y":
		return "y", nil
	case "z":
		return "z", nil
	case "custom":
		return "custom", nil
	default:
		return "", fmt.Errorf("meshslice: axis %q must be x, y, z or custom", s)
	}
}

// ParseMeshSliceKeep validates and normalizes a slice keep mode ("above", "below", or "both").
func ParseMeshSliceKeep(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "above":
		return "above", nil
	case "below":
		return "below", nil
	case "both":
		return "both", nil
	default:
		return "", fmt.Errorf("meshslice: keep %q must be above, below or both", s)
	}
}

// ParseMeshSliceNormal parses a "nx,ny,nz" 3D normal vector string and returns
// its normalized unit vector.
func ParseMeshSliceNormal(s string) ([3]float64, error) {
	trimmed := strings.TrimSpace(s)
	parts := strings.Split(trimmed, ",")
	if len(parts) != 3 {
		return [3]float64{}, fmt.Errorf("meshslice: normal must be \"nx,ny,nz\", got %q", s)
	}
	var v [3]float64
	for i := range 3 {
		val, err := strconv.ParseFloat(strings.TrimSpace(parts[i]), 64)
		if err != nil || !mslcIsFiniteFloat(val) {
			return [3]float64{}, fmt.Errorf("meshslice: invalid normal component %q in %q", parts[i], s)
		}
		v[i] = val
	}
	length := mslcVecLen(v)
	if length <= mslcEps {
		return [3]float64{}, errors.New("meshslice: normal must be non-zero")
	}
	return mslcCleanVec3_64([3]float64{v[0] / length, v[1] / length, v[2] / length}), nil
}

// MeshSliceReport summarizes a SliceMeshBuilt or SliceMeshGLB run.
type MeshSliceReport struct {
	Input               string     `json:"input,omitempty"`
	Output              string     `json:"output,omitempty"`
	PrimitivesProcessed int        `json:"primitivesProcessed"`
	InputTriangles      int        `json:"inputTriangles"`
	OutputTriangles     int        `json:"outputTriangles"`
	SplitTriangles      int        `json:"splitTriangles"`
	CapTriangles        int        `json:"capTriangles"`
	CutLoops            int        `json:"cutLoops"`
	Keep                string     `json:"keep"`
	Axis                string     `json:"axis"`
	Normal              [3]float64 `json:"normal"`
	Offset              float64    `json:"offset"`
	Gap                 float64    `json:"gap"`
	BoundsMin           [3]float64 `json:"boundsMin"`
	BoundsMax           [3]float64 `json:"boundsMax"`
}

func mslcNormalizeOptions(o *MeshSliceOptions) ([3]float64, error) {
	for i, c := range o.Normal {
		if !mslcIsFiniteFloat(c) {
			return [3]float64{}, fmt.Errorf("meshslice: normal[%d] must be finite, got %v", i, c)
		}
	}
	if !mslcIsFiniteFloat(o.Offset) {
		return [3]float64{}, fmt.Errorf("meshslice: offset must be finite, got %v", o.Offset)
	}
	if !mslcIsFiniteFloat(o.Gap) || o.Gap < 0 {
		return [3]float64{}, fmt.Errorf("meshslice: gap must be finite and >= 0, got %v", o.Gap)
	}

	if strings.TrimSpace(o.Keep) == "" {
		o.Keep = mslcDefaultKeep
	} else {
		keep, err := ParseMeshSliceKeep(o.Keep)
		if err != nil {
			return [3]float64{}, err
		}
		o.Keep = keep
	}

	normLen := mslcVecLen(o.Normal)
	hasCustomNormal := normLen > mslcEps

	if strings.TrimSpace(o.Axis) == "" {
		if hasCustomNormal {
			o.Axis = "custom"
		} else {
			o.Axis = mslcDefaultAxis
		}
	} else {
		axis, err := ParseMeshSliceAxis(o.Axis)
		if err != nil {
			return [3]float64{}, err
		}
		o.Axis = axis
	}

	var normal [3]float64
	if o.Axis == "custom" {
		if !hasCustomNormal {
			return [3]float64{}, errors.New("meshslice: normal must be non-zero when axis is custom")
		}
		normal = mslcCleanVec3_64([3]float64{o.Normal[0] / normLen, o.Normal[1] / normLen, o.Normal[2] / normLen})
		o.Normal = normal
	} else if hasCustomNormal {
		o.Axis = "custom"
		normal = mslcCleanVec3_64([3]float64{o.Normal[0] / normLen, o.Normal[1] / normLen, o.Normal[2] / normLen})
		o.Normal = normal
	} else {
		switch o.Axis {
		case "x":
			normal = [3]float64{1, 0, 0}
		case "y":
			normal = [3]float64{0, 1, 0}
		case "z":
			normal = [3]float64{0, 0, 1}
		}
	}
	return normal, nil
}

// SliceMeshBuilt bisects all visible drawable parts in b along a world-space
// plane in place, optionally capping cut faces and separating halves.
func SliceMeshBuilt(b *scenemodel.Built, opts MeshSliceOptions) (MeshSliceReport, error) {
	if b == nil {
		return MeshSliceReport{}, errors.New("meshslice: nil built scene")
	}
	normal, err := mslcNormalizeOptions(&opts)
	if err != nil {
		return MeshSliceReport{}, err
	}

	rep := MeshSliceReport{
		Keep:   opts.Keep,
		Axis:   opts.Axis,
		Normal: normal,
		Offset: mslcCleanZero64(opts.Offset),
		Gap:    mslcCleanZero64(opts.Gap),
	}

	ident := math3d.Mat4Identity()
	var finalMin, finalMax [3]float64
	hasFinalBounds := false

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil && !mslcNodeVisible(d.Node) {
			continue
		}

		wm := ident
		invWM := ident
		isIdent := true
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
			isIdent = wm == ident
			if !isIdent {
				if inv, ok := wm.Inverse(); ok {
					invWM = inv
				}
			}
		}
		m3 := wm.Mat3()

		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}

			stats := mslcSliceMeshInPlace(
				&p.Mesh, &p.VertexColors, p.Skin,
				wm, invWM, m3, isIdent,
				normal, opts,
			)
			rep.PrimitivesProcessed++
			rep.InputTriangles += stats.inputTris
			rep.OutputTriangles += stats.outputTris
			rep.SplitTriangles += stats.splitTris
			rep.CapTriangles += stats.capTris
			rep.CutLoops += stats.cutLoops

			for _, pos := range p.Mesh.Positions {
				wp := pos
				if !isIdent {
					wp = wm.TransformPoint(pos)
				}
				if mslcIsFiniteVec3(wp) {
					mslcIncludeBounds([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, &finalMin, &finalMax, &hasFinalBounds)
				}
			}

			for li := range p.LODs {
				lod := &p.LODs[li]
				if len(lod.Mesh.Positions) == 0 {
					continue
				}
				mslcSliceMeshInPlace(
					&lod.Mesh, nil, lod.Skin,
					wm, invWM, m3, isIdent,
					normal, opts,
				)
			}
		}
	}

	if hasFinalBounds {
		rep.BoundsMin = mslcCleanVec3_64(finalMin)
		rep.BoundsMax = mslcCleanVec3_64(finalMax)
	}
	return rep, nil
}

// SliceMeshGLB loads inPath, slices its meshes along the configured plane, and
// writes the resulting GLB atomically to outPath.
func SliceMeshGLB(inPath, outPath string, opts MeshSliceOptions) (MeshSliceReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return MeshSliceReport{}, errors.New("meshslice: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return MeshSliceReport{}, errors.New("meshslice: output path is required")
	}
	if _, err := mslcNormalizeOptions(&opts); err != nil {
		return MeshSliceReport{}, err
	}

	absIn, err := filepath.Abs(inPath)
	if err != nil {
		return MeshSliceReport{}, fmt.Errorf("meshslice: resolve %s: %w", inPath, err)
	}
	if _, err := os.Stat(absIn); err != nil {
		return MeshSliceReport{}, fmt.Errorf("meshslice: %w", err)
	}

	sc, ds, err := sceneclothedit1.LoadModelFS(os.DirFS(filepath.Dir(absIn)), filepath.Base(absIn), scenecore2.ImportOptions{})
	if err != nil {
		return MeshSliceReport{}, fmt.Errorf("meshslice: load %s: %w", inPath, err)
	}
	if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return MeshSliceReport{}, fmt.Errorf("meshslice: load %s: %s", inPath, d.Message)
			}
		}
		return MeshSliceReport{}, fmt.Errorf("meshslice: load %s: empty scene", inPath)
	}

	var modelAnims []scenemodel.GLBAnimation
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	for _, mc := range clips {
		modelAnims = append(modelAnims, mc.Animation)
	}

	rep, err := SliceMeshBuilt(sc.Built, opts)
	if err != nil {
		return MeshSliceReport{}, err
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(sc.Built, modelAnims)
	if err != nil {
		return MeshSliceReport{}, fmt.Errorf("meshslice: export glb: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return MeshSliceReport{}, fmt.Errorf("meshslice: mkdir: %w", err)
	}
	if err := mslcWriteFileAtomic(outPath, glbBytes); err != nil {
		return MeshSliceReport{}, fmt.Errorf("meshslice: write %s: %w", outPath, err)
	}

	rep.Input = inPath
	rep.Output = outPath
	return rep, nil
}

// --- Core planar slicing and capping ---

type mslcPartStats struct {
	inputTris  int
	outputTris int
	splitTris  int
	capTris    int
	cutLoops   int
}

type mslcVert struct {
	pos      [3]float64
	norm     [3]float64
	uv       [2]float64
	uv2      [2]float64
	color    core.Color
	linColor math3d.Vec4
	vColor   math3d.Vec4
	joints   [4]uint16
	weights  math3d.Vec4
}

type mslcTri struct {
	v [3]mslcVert
}

type mslcPosKey struct {
	X, Y, Z int64 `json:"-" yaml:"-" xml:"-"`
}

type mslcEdgeKey struct {
	A, B int `json:"-" yaml:"-" xml:"-"`
}

type mslcHalfBuilder struct {
	tris []mslcTri
}

func mslcSliceMeshInPlace(
	m *render3d.Mesh,
	partVColors *[]math3d.Vec4,
	skin *scenemodel.PartSkin,
	wm, invWM math3d.Mat4,
	m3 math3d.Mat3,
	isIdent bool,
	normal [3]float64,
	opts MeshSliceOptions,
) mslcPartStats {
	origN := len(m.Positions)
	tris := mslcExtractTriangles(m)
	stats := mslcPartStats{
		inputTris: len(tris),
	}
	if origN == 0 || len(tris) == 0 {
		return stats
	}

	hasNormals := len(m.Normals) == origN
	hasUV := len(m.UVs) == origN
	hasUV2 := len(m.UV2s) == origN
	hasColors := len(m.Colors) == origN
	hasLinColors := len(m.LinearColors) == origN
	hasPartVColors := partVColors != nil && len(*partVColors) == origN
	hasSkin := skin != nil && len(skin.Joints) == origN && len(skin.Weights) == origN
	hadTangents := len(m.Tangents) > 0

	// Compute normal transform matrix for local -> world: (inv(m3))^T.
	var normToWorld math3d.Mat3
	if !isIdent {
		normToWorld = invWM.Mat3().Transpose()
	}

	// Unpack source vertices into world space.
	srcVerts := make([]mslcVert, origN)
	for i := range origN {
		p := m.Positions[i]
		if !isIdent {
			p = wm.TransformPoint(p)
		}
		v := mslcVert{
			pos: [3]float64{float64(p.X), float64(p.Y), float64(p.Z)},
		}
		if hasNormals {
			n := m.Normals[i]
			if !isIdent {
				n = normToWorld.MulVec3(n)
			}
			v.norm = mslcNormalize3([3]float64{float64(n.X), float64(n.Y), float64(n.Z)})
		}
		if hasUV {
			v.uv = [2]float64{float64(m.UVs[i].X), float64(m.UVs[i].Y)}
		}
		if hasUV2 {
			v.uv2 = [2]float64{float64(m.UV2s[i].X), float64(m.UV2s[i].Y)}
		}
		if hasColors {
			v.color = m.Colors[i]
		}
		if hasLinColors {
			v.linColor = m.LinearColors[i]
		}
		if hasPartVColors {
			v.vColor = (*partVColors)[i]
		}
		if hasSkin {
			v.joints = skin.Joints[i]
			v.weights = skin.Weights[i]
		}
		srcVerts[i] = v
	}

	keepAbove := opts.Keep == "above" || opts.Keep == "both"
	keepBelow := opts.Keep == "below" || opts.Keep == "both"

	var above, below mslcHalfBuilder

	for _, tIdx := range tris {
		v0, v1, v2 := srcVerts[tIdx[0]], srcVerts[tIdx[1]], srcVerts[tIdx[2]]
		d0 := mslcDot3(v0.pos, normal) - opts.Offset
		d1 := mslcDot3(v1.pos, normal) - opts.Offset
		d2 := mslcDot3(v2.pos, normal) - opts.Offset

		s0 := mslcClassify(d0)
		s1 := mslcClassify(d1)
		s2 := mslcClassify(d2)

		hasPos := s0 > 0 || s1 > 0 || s2 > 0
		hasNeg := s0 < 0 || s1 < 0 || s2 < 0

		switch {
		case !hasPos && !hasNeg:
			// Coplanar triangle lying directly on the cutting plane.
			// Assign by face normal direction: facing +normal belongs to below, facing -normal belongs to above.
			fn := mslcCross3(mslcSub3(v1.pos, v0.pos), mslcSub3(v2.pos, v0.pos))
			if mslcDot3(fn, normal) >= 0 {
				if keepBelow {
					below.tris = append(below.tris, mslcTri{v: [3]mslcVert{v0, v1, v2}})
				}
			} else {
				if keepAbove {
					above.tris = append(above.tris, mslcTri{v: [3]mslcVert{v0, v1, v2}})
				}
			}
		case !hasNeg:
			if keepAbove {
				above.tris = append(above.tris, mslcTri{v: [3]mslcVert{v0, v1, v2}})
			}
		case !hasPos:
			if keepBelow {
				below.tris = append(below.tris, mslcTri{v: [3]mslcVert{v0, v1, v2}})
			}
		default:
			// Triangle straddles the plane.
			stats.splitTris++
			if keepAbove {
				poly := mslcClipTriangleHalf(v0, v1, v2, d0, d1, d2, s0, s1, s2, +1, normal, opts.Offset)
				mslcAppendFan(&above.tris, poly)
			}
			if keepBelow {
				poly := mslcClipTriangleHalf(v0, v1, v2, d0, d1, d2, s0, s1, s2, -1, normal, opts.Offset)
				mslcAppendFan(&below.tris, poly)
			}
		}
	}

	// Generate cut-face caps on the unshifted cutting plane before applying gap offsets.
	if opts.Cap {
		if keepAbove && len(above.tris) > 0 {
			capNorm := mslcNeg3(normal)
			capTris, loops := mslcBuildCap(above.tris, normal, opts.Offset, capNorm)
			stats.capTris += len(capTris)
			stats.cutLoops += loops
			above.tris = append(above.tris, capTris...)
		}
		if keepBelow && len(below.tris) > 0 {
			capNorm := normal
			capTris, loops := mslcBuildCap(below.tris, normal, opts.Offset, capNorm)
			stats.capTris += len(capTris)
			stats.cutLoops += loops
			below.tris = append(below.tris, capTris...)
		}
	}

	// Apply separation gap when keeping both halves.
	if opts.Keep == "both" && opts.Gap > 0 {
		halfShift := 0.5 * opts.Gap
		posShift := mslcScale3(normal, halfShift)
		negShift := mslcScale3(normal, -halfShift)
		mslcShiftTris(above.tris, posShift)
		mslcShiftTris(below.tris, negShift)
	}

	// Combine output triangles.
	totalTris := len(above.tris) + len(below.tris)
	stats.outputTris = totalTris

	if totalTris == 0 {
		m.Positions = nil
		m.Indices = nil
		m.Normals = nil
		m.UVs = nil
		m.UV2s = nil
		m.Colors = nil
		m.LinearColors = nil
		m.Tangents = nil
		if partVColors != nil {
			*partVColors = nil
		}
		if skin != nil {
			skin.Joints = nil
			skin.Weights = nil
		}
		return stats
	}

	outN := totalTris * 3
	outPos := make([]math3d.Vec3, 0, outN)
	outIdx := make([]uint32, 0, outN)
	var outNorm []math3d.Vec3
	if hasNormals || opts.RecomputeNormals || (opts.Cap && stats.capTris > 0) {
		outNorm = make([]math3d.Vec3, 0, outN)
	}
	var outUV []math3d.Vec2
	if hasUV {
		outUV = make([]math3d.Vec2, 0, outN)
	}
	var outUV2 []math3d.Vec2
	if hasUV2 {
		outUV2 = make([]math3d.Vec2, 0, outN)
	}
	var outColors []core.Color
	if hasColors {
		outColors = make([]core.Color, 0, outN)
	}
	var outLinColors []math3d.Vec4
	if hasLinColors {
		outLinColors = make([]math3d.Vec4, 0, outN)
	}
	var outPartVColors []math3d.Vec4
	if hasPartVColors {
		outPartVColors = make([]math3d.Vec4, 0, outN)
	}
	var outJoints [][4]uint16
	var outWeights []math3d.Vec4
	if hasSkin {
		outJoints = make([][4]uint16, 0, outN)
		outWeights = make([]math3d.Vec4, 0, outN)
	}

	// Normal transform matrix from world -> local: m3^T.
	var normToLocal math3d.Mat3
	if !isIdent {
		normToLocal = m3.Transpose()
	}

	emitTris := func(list []mslcTri) {
		for _, tri := range list {
			// Fallback geometric face normal if source had no normals.
			var faceNorm [3]float64
			if outNorm != nil && !hasNormals {
				faceNorm = mslcNormalize3(mslcCross3(
					mslcSub3(tri.v[1].pos, tri.v[0].pos),
					mslcSub3(tri.v[2].pos, tri.v[0].pos),
				))
			}
			base := uint32(len(outPos))
			for k := range 3 {
				v := tri.v[k]
				lp := math3d.Vec3{X: float32(v.pos[0]), Y: float32(v.pos[1]), Z: float32(v.pos[2])}
				if !isIdent {
					lp = invWM.TransformPoint(lp)
				}
				outPos = append(outPos, math3d.Vec3{
					X: mslcCleanZero32(lp.X),
					Y: mslcCleanZero32(lp.Y),
					Z: mslcCleanZero32(lp.Z),
				})
				if outNorm != nil {
					vn := v.norm
					if mslcVecLen(vn) <= mslcEps {
						vn = faceNorm
					}
					ln := math3d.Vec3{X: float32(vn[0]), Y: float32(vn[1]), Z: float32(vn[2])}
					if !isIdent {
						ln = normToLocal.MulVec3(ln)
					}
					lnNorm := mslcNormalize3([3]float64{float64(ln.X), float64(ln.Y), float64(ln.Z)})
					outNorm = append(outNorm, math3d.Vec3{
						X: mslcCleanZero32(float32(lnNorm[0])),
						Y: mslcCleanZero32(float32(lnNorm[1])),
						Z: mslcCleanZero32(float32(lnNorm[2])),
					})
				}
				if hasUV {
					outUV = append(outUV, math3d.Vec2{X: float32(v.uv[0]), Y: float32(v.uv[1])})
				}
				if hasUV2 {
					outUV2 = append(outUV2, math3d.Vec2{X: float32(v.uv2[0]), Y: float32(v.uv2[1])})
				}
				if hasColors {
					outColors = append(outColors, v.color)
				}
				if hasLinColors {
					outLinColors = append(outLinColors, v.linColor)
				}
				if hasPartVColors {
					outPartVColors = append(outPartVColors, v.vColor)
				}
				if hasSkin {
					outJoints = append(outJoints, v.joints)
					outWeights = append(outWeights, v.weights)
				}
			}
			outIdx = append(outIdx, base, base+1, base+2)
		}
	}

	emitTris(above.tris)
	emitTris(below.tris)

	m.Positions = outPos
	m.Indices = outIdx
	m.Normals = outNorm
	m.UVs = outUV
	m.UV2s = outUV2
	m.Colors = outColors
	m.LinearColors = outLinColors
	m.Tangents = nil
	if hasPartVColors {
		*partVColors = outPartVColors
	}
	if hasSkin {
		skin.Joints = outJoints
		skin.Weights = outWeights
	}

	if opts.RecomputeNormals {
		mslcRecomputeNormals(m)
	}
	if hadTangents && len(m.Normals) == len(m.Positions) && len(m.UVs) == len(m.Positions) {
		GenerateGLTFAwareTangents(m)
	}

	return stats
}

func mslcClassify(d float64) int {
	if d > mslcPlaneEps {
		return 1
	}
	if d < -mslcPlaneEps {
		return -1
	}
	return 0
}

// mslcClipTriangleHalf clips triangle (v0, v1, v2) against sign*d >= 0 using
// Sutherland-Hodgman, preserving winding order and interpolating all vertex
// attributes cleanly.
func mslcClipTriangleHalf(
	v0, v1, v2 mslcVert,
	d0, d1, d2 float64,
	s0, s1, s2 int,
	sign int,
	normal [3]float64,
	offset float64,
) []mslcVert {
	verts := [3]mslcVert{v0, v1, v2}
	dists := [3]float64{d0, d1, d2}
	sides := [3]int{s0 * sign, s1 * sign, s2 * sign}

	out := make([]mslcVert, 0, 4)
	for i := range 3 {
		j := (i + 1) % 3
		sa, sb := sides[i], sides[j]
		va, vb := verts[i], verts[j]
		da, db := dists[i], dists[j]

		aIn := sa >= 0
		bIn := sb >= 0

		switch {
		case aIn && bIn:
			out = append(out, vb)
		case aIn && !bIn:
			if sa > 0 {
				out = append(out, mslcIntersectVert(va, vb, da, db, normal, offset))
			}
		case !aIn && bIn:
			if sb > 0 {
				out = append(out, mslcIntersectVert(va, vb, da, db, normal, offset))
			}
			out = append(out, vb)
		}
	}
	return out
}

func mslcIntersectVert(a, b mslcVert, da, db float64, normal [3]float64, offset float64) mslcVert {
	denom := da - db
	t := 0.5
	if math.Abs(denom) > mslcEps {
		t = da / denom
	}
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	invT := 1.0 - t

	pos := [3]float64{
		a.pos[0]*invT + b.pos[0]*t,
		a.pos[1]*invT + b.pos[1]*t,
		a.pos[2]*invT + b.pos[2]*t,
	}
	// Project strictly onto the cutting plane to eliminate floating-point drift.
	errDist := mslcDot3(pos, normal) - offset
	pos[0] -= errDist * normal[0]
	pos[1] -= errDist * normal[1]
	pos[2] -= errDist * normal[2]

	norm := mslcNormalize3([3]float64{
		a.norm[0]*invT + b.norm[0]*t,
		a.norm[1]*invT + b.norm[1]*t,
		a.norm[2]*invT + b.norm[2]*t,
	})
	if mslcVecLen(norm) <= mslcEps {
		norm = a.norm
	}

	uv := [2]float64{
		a.uv[0]*invT + b.uv[0]*t,
		a.uv[1]*invT + b.uv[1]*t,
	}
	uv2 := [2]float64{
		a.uv2[0]*invT + b.uv2[0]*t,
		a.uv2[1]*invT + b.uv2[1]*t,
	}

	ca, cb := uint32(a.color), uint32(b.color)
	r := uint32(math.Round(float64((ca>>24)&0xff)*invT + float64((cb>>24)&0xff)*t))
	g := uint32(math.Round(float64((ca>>16)&0xff)*invT + float64((cb>>16)&0xff)*t))
	bl := uint32(math.Round(float64((ca>>8)&0xff)*invT + float64((cb>>8)&0xff)*t))
	al := uint32(math.Round(float64(ca&0xff)*invT + float64(cb&0xff)*t))
	col := core.Color((r << 24) | (g << 16) | (bl << 8) | al)
	linCol := math3d.Vec4{
		X: float32(float64(a.linColor.X)*invT + float64(b.linColor.X)*t),
		Y: float32(float64(a.linColor.Y)*invT + float64(b.linColor.Y)*t),
		Z: float32(float64(a.linColor.Z)*invT + float64(b.linColor.Z)*t),
		W: float32(float64(a.linColor.W)*invT + float64(b.linColor.W)*t),
	}
	vCol := math3d.Vec4{
		X: float32(float64(a.vColor.X)*invT + float64(b.vColor.X)*t),
		Y: float32(float64(a.vColor.Y)*invT + float64(b.vColor.Y)*t),
		Z: float32(float64(a.vColor.Z)*invT + float64(b.vColor.Z)*t),
		W: float32(float64(a.vColor.W)*invT + float64(b.vColor.W)*t),
	}

	joints := a.joints
	weights := a.weights
	if t >= 0.5 {
		joints = b.joints
		weights = b.weights
	}

	return mslcVert{
		pos:      pos,
		norm:     norm,
		uv:       uv,
		uv2:      uv2,
		color:    col,
		linColor: linCol,
		vColor:   vCol,
		joints:   joints,
		weights:  weights,
	}
}

func mslcAppendFan(dst *[]mslcTri, poly []mslcVert) {
	if len(poly) < 3 {
		return
	}
	for i := 1; i+1 < len(poly); i++ {
		*dst = append(*dst, mslcTri{v: [3]mslcVert{poly[0], poly[i], poly[i+1]}})
	}
}

func mslcShiftTris(tris []mslcTri, delta [3]float64) {
	for i := range tris {
		for k := range 3 {
			tris[i].v[k].pos[0] += delta[0]
			tris[i].v[k].pos[1] += delta[1]
			tris[i].v[k].pos[2] += delta[2]
		}
	}
}

// --- Cut-face boundary loop extraction and ear-clipping triangulation ---

func mslcBuildCap(tris []mslcTri, planeNormal [3]float64, offset float64, capNormal [3]float64) ([]mslcTri, int) {
	// Collect all directed edges lying on the cutting plane from kept triangles.
	// Opposite twin edges (from an existing coplanar face) cancel out so we only
	// cap truly open cut cross-sections.
	keyToID := make(map[mslcPosKey]int)
	var idToPos [][3]float64
	var idToSample []mslcVert

	intern := func(v mslcVert) int {
		k := mslcQuantizePos(v.pos)
		if id, ok := keyToID[k]; ok {
			return id
		}
		id := len(idToPos)
		keyToID[k] = id
		idToPos = append(idToPos, v.pos)
		idToSample = append(idToSample, v)
		return id
	}

	edgeCounts := make(map[mslcEdgeKey]int)
	for _, tri := range tris {
		var onPlane [3]bool
		for k := range 3 {
			d := mslcDot3(tri.v[k].pos, planeNormal) - offset
			onPlane[k] = math.Abs(d) <= mslcPlaneEps*10
		}
		for k := range 3 {
			nk := (k + 1) % 3
			if onPlane[k] && onPlane[nk] {
				a := intern(tri.v[k])
				b := intern(tri.v[nk])
				if a != b {
					edgeCounts[mslcEdgeKey{A: a, B: b}]++
				}
			}
		}
	}

	// Build directed cap edges (reversed relative to kept side-face edges).
	adj := make(map[int][]int)
	totalCapEdges := 0
	for ek, cnt := range edgeCounts {
		twinCnt := edgeCounts[mslcEdgeKey{A: ek.B, B: ek.A}]
		net := cnt - twinCnt
		if net > 0 {
			// Kept face has ek.a -> ek.b, so cap needs ek.b -> ek.a.
			for range net {
				adj[ek.B] = append(adj[ek.B], ek.A)
				totalCapEdges++
			}
		}
	}
	if totalCapEdges < 3 {
		return nil, 0
	}

	// Sort adjacency lists and starting vertex IDs for deterministic traversal.
	startIDs := make([]int, 0, len(adj))
	for u := range adj {
		sort.Ints(adj[u])
		startIDs = append(startIDs, u)
	}
	sort.Ints(startIDs)

	// Orthonormal tangent basis (uAxis, vAxis) such that cross(uAxis, vAxis) == capNormal.
	uAxis, vAxis := mslcPlaneBasis(capNormal)
	project2D := func(p [3]float64) [2]float64 {
		return [2]float64{mslcDot3(p, uAxis), mslcDot3(p, vAxis)}
	}

	// Chain directed edges into closed loops.
	type capLoop struct {
		ids  []int
		pts  [][2]float64
		area float64
	}
	var loops []capLoop

	used := make(map[int][]bool, len(adj))
	for u, nexts := range adj {
		used[u] = make([]bool, len(nexts))
	}

	pickNext := func(u, prev int) (int, bool) {
		nexts := adj[u]
		uUsed := used[u]
		bestIdx := -1
		if prev >= 0 && len(nexts) > 1 {
			// At a pinch vertex with multiple outgoing edges, prefer the sharpest left turn.
			pPrev := project2D(idToPos[prev])
			pCurr := project2D(idToPos[u])
			inDir := [2]float64{pCurr[0] - pPrev[0], pCurr[1] - pPrev[1]}
			bestAngle := math.Inf(1)
			for idx, v := range nexts {
				if uUsed[idx] {
					continue
				}
				pNext := project2D(idToPos[v])
				outDir := [2]float64{pNext[0] - pCurr[0], pNext[1] - pCurr[1]}
				ang := math.Atan2(inDir[0]*outDir[1]-inDir[1]*outDir[0], inDir[0]*outDir[0]+inDir[1]*outDir[1])
				if ang < bestAngle {
					bestAngle = ang
					bestIdx = idx
				}
			}
		} else {
			for idx := range nexts {
				if !uUsed[idx] {
					bestIdx = idx
					break
				}
			}
		}
		if bestIdx < 0 {
			return -1, false
		}
		uUsed[bestIdx] = true
		return nexts[bestIdx], true
	}

	for _, start := range startIDs {
		for {
			next, ok := pickNext(start, -1)
			if !ok {
				break
			}
			chain := []int{start, next}
			visitedIdx := map[int]int{start: 0, next: 1}
			closed := false

			for {
				curr := chain[len(chain)-1]
				if curr == start {
					chain = chain[:len(chain)-1]
					closed = true
					break
				}
				prev := chain[len(chain)-2]
				nxt, ok := pickNext(curr, prev)
				if !ok {
					break
				}
				if nxt == start {
					closed = true
					break
				}
				if pos, seen := visitedIdx[nxt]; seen {
					// Extracted a sub-loop starting at pos.
					sub := append([]int(nil), chain[pos:]...)
					if len(sub) >= 3 {
						pts := make([][2]float64, len(sub))
						for i, id := range sub {
							pts[i] = project2D(idToPos[id])
						}
						sub, pts = mslcSimplifyLoop2D(sub, pts)
						if len(sub) >= 3 {
							area := mslcSignedArea2D(pts)
							if math.Abs(area) > mslcMinLoopArea2D {
								loops = append(loops, capLoop{ids: sub, pts: pts, area: area})
							}
						}
					}
					chain = chain[:pos+1]
					visitedIdx = make(map[int]int, len(chain))
					for i, id := range chain {
						visitedIdx[id] = i
					}
					continue
				}
				visitedIdx[nxt] = len(chain)
				chain = append(chain, nxt)
			}

			if closed && len(chain) >= 3 {
				pts := make([][2]float64, len(chain))
				for i, id := range chain {
					pts[i] = project2D(idToPos[id])
				}
				chain, pts = mslcSimplifyLoop2D(chain, pts)
				if len(chain) >= 3 {
					area := mslcSignedArea2D(pts)
					if math.Abs(area) > mslcMinLoopArea2D {
						loops = append(loops, capLoop{ids: chain, pts: pts, area: area})
					}
				}
			}
		}
	}

	if len(loops) == 0 {
		return nil, 0
	}

	// Separate outer loops (CCW, area > 0) and hole loops (CW, area < 0).
	var outers []capLoop
	var holes []capLoop
	for _, lp := range loops {
		if lp.area > 0 {
			outers = append(outers, lp)
		} else {
			holes = append(holes, lp)
		}
	}
	if len(outers) == 0 {
		return nil, 0
	}

	// Compute 2D UV bounding box across all outer loops for normalized planar UVs.
	uMin, vMin := math.Inf(1), math.Inf(1)
	uMax, vMax := math.Inf(-1), math.Inf(-1)
	for _, lp := range outers {
		for _, p := range lp.pts {
			uMin = min(uMin, p[0])
			vMin = min(vMin, p[1])
			uMax = max(uMax, p[0])
			vMax = max(vMax, p[1])
		}
	}
	uSpan := uMax - uMin
	vSpan := vMax - vMin
	if uSpan <= mslcEps {
		uSpan = 1
	}
	if vSpan <= mslcEps {
		vSpan = 1
	}

	// Assign each hole to the smallest enclosing outer loop, then merge holes via bridges.
	outerHoles := make([][]capLoop, len(outers))
	for _, hole := range holes {
		bestOuter := -1
		bestArea := math.Inf(1)
		for oi, outer := range outers {
			if outer.area > math.Abs(hole.area) && outer.area < bestArea && mslcPointInPoly2D(hole.pts[0], outer.pts) {
				bestOuter = oi
				bestArea = outer.area
			}
		}
		if bestOuter >= 0 {
			outerHoles[bestOuter] = append(outerHoles[bestOuter], hole)
		}
	}

	makeCapVert := func(id int) mslcVert {
		sample := idToSample[id]
		p3 := idToPos[id]
		p2 := project2D(p3)
		uv := [2]float64{
			(p2[0] - uMin) / uSpan,
			(p2[1] - vMin) / vSpan,
		}
		return mslcVert{
			pos:      p3,
			norm:     capNormal,
			uv:       uv,
			uv2:      uv,
			color:    core.Color(0xffffffff),
			linColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
			vColor:   math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
			joints:   sample.joints,
			weights:  sample.weights,
		}
	}

	var capTris []mslcTri
	for oi, outer := range outers {
		ids := append([]int(nil), outer.ids...)
		pts := append([][2]float64(nil), outer.pts...)

		// Merge holes from rightmost to leftmost so bridges do not cross remaining holes.
		if len(outerHoles[oi]) > 0 {
			hList := outerHoles[oi]
			sort.Slice(hList, func(a, b int) bool {
				return mslcMaxU(hList[a].pts) > mslcMaxU(hList[b].pts)
			})
			for _, hole := range hList {
				ids, pts = mslcBridgeHole2D(ids, pts, hole.ids, hole.pts)
			}
		}

		triIndices := mslcEarClip2D(pts)
		for _, tri := range triIndices {
			v0 := makeCapVert(ids[tri[0]])
			v1 := makeCapVert(ids[tri[1]])
			v2 := makeCapVert(ids[tri[2]])
			capTris = append(capTris, mslcTri{v: [3]mslcVert{v0, v1, v2}})
		}
	}

	return capTris, len(outers)
}

func mslcPlaneBasis(n [3]float64) (uAxis, vAxis [3]float64) {
	ref := [3]float64{0, 1, 0}
	if math.Abs(n[1]) > 0.9 {
		ref = [3]float64{1, 0, 0}
	}
	uAxis = mslcNormalize3(mslcCross3(ref, n))
	vAxis = mslcNormalize3(mslcCross3(n, uAxis))
	return uAxis, vAxis
}

func mslcSimplifyLoop2D(ids []int, pts [][2]float64) ([]int, [][2]float64) {
	n := len(ids)
	if n < 3 {
		return ids, pts
	}
	outIDs := make([]int, 0, n)
	outPts := make([][2]float64, 0, n)
	for i := range n {
		if len(outIDs) > 0 && ids[i] == outIDs[len(outIDs)-1] {
			continue
		}
		outIDs = append(outIDs, ids[i])
		outPts = append(outPts, pts[i])
	}
	for len(outIDs) >= 2 && outIDs[0] == outIDs[len(outIDs)-1] {
		outIDs = outIDs[:len(outIDs)-1]
		outPts = outPts[:len(outPts)-1]
	}
	// Remove strictly collinear vertices.
	changed := true
	for changed && len(outIDs) >= 3 {
		changed = false
		m := len(outIDs)
		nextIDs := make([]int, 0, m)
		nextPts := make([][2]float64, 0, m)
		for i := range m {
			prev := outPts[(i+m-1)%m]
			curr := outPts[i]
			next := outPts[(i+1)%m]
			c := mslcCross2D(prev, curr, next)
			if math.Abs(c) <= mslcCollinearEps {
				// Only remove if curr lies between prev and next (not a 180-degree spike).
				d1 := [2]float64{curr[0] - prev[0], curr[1] - prev[1]}
				d2 := [2]float64{next[0] - curr[0], next[1] - curr[1]}
				if d1[0]*d2[0]+d1[1]*d2[1] >= -mslcCollinearEps {
					changed = true
					continue
				}
			}
			nextIDs = append(nextIDs, outIDs[i])
			nextPts = append(nextPts, outPts[i])
		}
		outIDs = nextIDs
		outPts = nextPts
	}
	return outIDs, outPts
}

func mslcSignedArea2D(pts [][2]float64) float64 {
	n := len(pts)
	if n < 3 {
		return 0
	}
	sum := 0.0
	for i := range n {
		j := (i + 1) % n
		sum += pts[i][0]*pts[j][1] - pts[j][0]*pts[i][1]
	}
	return 0.5 * sum
}

func mslcCross2D(a, b, c [2]float64) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

func mslcPointInTri2D(p, a, b, c [2]float64) bool {
	c1 := mslcCross2D(a, b, p)
	c2 := mslcCross2D(b, c, p)
	c3 := mslcCross2D(c, a, p)
	return c1 >= -mslcEps && c2 >= -mslcEps && c3 >= -mslcEps
}

func mslcPointInPoly2D(p [2]float64, poly [][2]float64) bool {
	inside := false
	n := len(poly)
	for i, j := 0, n-1; i < n; j, i = i, i+1 {
		yi, yj := poly[i][1], poly[j][1]
		if (yi > p[1]) != (yj > p[1]) {
			xIntersect := poly[i][0] + (p[1]-yi)*(poly[j][0]-poly[i][0])/(yj-yi)
			if p[0] < xIntersect {
				inside = !inside
			}
		}
	}
	return inside
}

func mslcMaxU(pts [][2]float64) float64 {
	best := math.Inf(-1)
	for _, p := range pts {
		if p[0] > best {
			best = p[0]
		}
	}
	return best
}

// mslcBridgeHole2D connects a CW hole loop to a CCW outer loop with a zero-width
// bridge so the combined polygon can be ear-clipped as a single simple loop.
func mslcBridgeHole2D(outerIDs []int, outerPts [][2]float64, holeIDs []int, holePts [][2]float64) ([]int, [][2]float64) {
	// Find rightmost vertex in hole.
	holeIdx := 0
	for i := 1; i < len(holePts); i++ {
		if holePts[i][0] > holePts[holeIdx][0] {
			holeIdx = i
		}
	}
	m := holePts[holeIdx]

	// Cast ray +u from m to find the closest visible outer vertex.
	bestOuter := 0
	bestDist := math.Inf(1)
	nOuter := len(outerPts)
	for i := range nOuter {
		a := outerPts[i]
		b := outerPts[(i+1)%nOuter]
		if (a[1] <= m[1] && b[1] > m[1]) || (b[1] <= m[1] && a[1] > m[1]) {
			t := (m[1] - a[1]) / (b[1] - a[1])
			ix := a[0] + t*(b[0]-a[0])
			if ix >= m[0]-mslcEps && ix-m[0] < bestDist {
				bestDist = ix - m[0]
				if a[0] >= b[0] {
					bestOuter = i
				} else {
					bestOuter = (i + 1) % nOuter
				}
			}
		}
	}

	// Splice hole into outer at bestOuter -> holeIdx -> ... -> holeIdx -> bestOuter.
	nHole := len(holeIDs)
	resIDs := make([]int, 0, nOuter+nHole+2)
	resPts := make([][2]float64, 0, nOuter+nHole+2)

	resIDs = append(resIDs, outerIDs[:bestOuter+1]...)
	resPts = append(resPts, outerPts[:bestOuter+1]...)

	for k := range nHole {
		idx := (holeIdx + k) % nHole
		resIDs = append(resIDs, holeIDs[idx])
		resPts = append(resPts, holePts[idx])
	}
	resIDs = append(resIDs, holeIDs[holeIdx], outerIDs[bestOuter])
	resPts = append(resPts, holePts[holeIdx], outerPts[bestOuter])

	resIDs = append(resIDs, outerIDs[bestOuter+1:]...)
	resPts = append(resPts, outerPts[bestOuter+1:]...)
	return resIDs, resPts
}

// mslcEarClip2D triangulates a simple CCW 2D polygon into vertex index triples.
func mslcEarClip2D(pts [][2]float64) [][3]int {
	n := len(pts)
	if n < 3 {
		return nil
	}
	if n == 3 {
		return [][3]int{{0, 1, 2}}
	}

	idx := make([]int, n)
	for i := range n {
		idx[i] = i
	}

	tris := make([][3]int, 0, n-2)
	for len(idx) > 3 {
		m := len(idx)
		earFound := false
		for i := range m {
			iPrev := idx[(i+m-1)%m]
			iCurr := idx[i]
			iNext := idx[(i+1)%m]
			a, b, c := pts[iPrev], pts[iCurr], pts[iNext]

			if mslcCross2D(a, b, c) <= mslcEps {
				continue
			}

			containsOther := false
			for j := range m {
				ij := idx[j]
				if ij == iPrev || ij == iCurr || ij == iNext {
					continue
				}
				p := pts[ij]
				if (p[0] == a[0] && p[1] == a[1]) || (p[0] == b[0] && p[1] == b[1]) || (p[0] == c[0] && p[1] == c[1]) {
					continue
				}
				if mslcPointInTri2D(p, a, b, c) {
					containsOther = true
					break
				}
			}
			if containsOther {
				continue
			}

			tris = append(tris, [3]int{iPrev, iCurr, iNext})
			idx = append(idx[:i], idx[i+1:]...)
			earFound = true
			break
		}

		if !earFound {
			// Fallback for nearly degenerate polygons: clip the convex vertex with largest positive cross product.
			bestI := 0
			bestCross := math.Inf(-1)
			for i := range m {
				a := pts[idx[(i+m-1)%m]]
				b := pts[idx[i]]
				c := pts[idx[(i+1)%m]]
				cr := mslcCross2D(a, b, c)
				if cr > bestCross {
					bestCross = cr
					bestI = i
				}
			}
			iPrev := idx[(bestI+m-1)%m]
			iCurr := idx[bestI]
			iNext := idx[(bestI+1)%m]
			tris = append(tris, [3]int{iPrev, iCurr, iNext})
			idx = append(idx[:bestI], idx[bestI+1:]...)
		}
	}

	if len(idx) == 3 {
		tris = append(tris, [3]int{idx[0], idx[1], idx[2]})
	}
	return tris
}

// --- Normal recomputation and helpers ---

func mslcRecomputeNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	accum := make([][3]float64, n)
	tris := mslcExtractTriangles(m)
	for _, t := range tris {
		p0 := m.Positions[t[0]]
		p1 := m.Positions[t[1]]
		p2 := m.Positions[t[2]]
		e1 := [3]float64{float64(p1.X - p0.X), float64(p1.Y - p0.Y), float64(p1.Z - p0.Z)}
		e2 := [3]float64{float64(p2.X - p0.X), float64(p2.Y - p0.Y), float64(p2.Z - p0.Z)}
		fn := mslcCross3(e1, e2)
		for _, vi := range t {
			accum[vi][0] += fn[0]
			accum[vi][1] += fn[1]
			accum[vi][2] += fn[2]
		}
	}
	norms := make([]math3d.Vec3, n)
	for i := range n {
		vn := mslcNormalize3(accum[i])
		if mslcVecLen(vn) <= mslcEps {
			vn = [3]float64{0, 1, 0}
		}
		norms[i] = math3d.Vec3{
			X: mslcCleanZero32(float32(vn[0])),
			Y: mslcCleanZero32(float32(vn[1])),
			Z: mslcCleanZero32(float32(vn[2])),
		}
	}
	m.Normals = norms
}

func mslcExtractTriangles(m *render3d.Mesh) [][3]int {
	n := len(m.Positions)
	if n < 3 {
		return nil
	}
	if len(m.Indices) >= 3 {
		count := len(m.Indices) / 3
		tris := make([][3]int, 0, count)
		for i := range count {
			a := int(m.Indices[i*3])
			b := int(m.Indices[i*3+1])
			c := int(m.Indices[i*3+2])
			if a < 0 || b < 0 || c < 0 || a >= n || b >= n || c >= n {
				continue
			}
			tris = append(tris, [3]int{a, b, c})
		}
		return tris
	}
	count := n / 3
	tris := make([][3]int, count)
	for i := range count {
		tris[i] = [3]int{i * 3, i*3 + 1, i*3 + 2}
	}
	return tris
}

func mslcNodeVisible(n *scene3d.Node) bool {
	for cur := n; cur != nil; cur = cur.Parent() {
		if !cur.Visible {
			return false
		}
	}
	return true
}

func mslcQuantizePos(p [3]float64) mslcPosKey {
	return mslcPosKey{
		X: int64(math.Round(p[0] * mslcWeldScale)),
		Y: int64(math.Round(p[1] * mslcWeldScale)),
		Z: int64(math.Round(p[2] * mslcWeldScale)),
	}
}

func mslcDot3(a, b [3]float64) float64 {
	return a[0]*b[0] + a[1]*b[1] + a[2]*b[2]
}

func mslcSub3(a, b [3]float64) [3]float64 {
	return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func mslcScale3(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func mslcNeg3(a [3]float64) [3]float64 {
	return mslcCleanVec3_64([3]float64{-a[0], -a[1], -a[2]})
}

func mslcCross3(a, b [3]float64) [3]float64 {
	return [3]float64{
		a[1]*b[2] - a[2]*b[1],
		a[2]*b[0] - a[0]*b[2],
		a[0]*b[1] - a[1]*b[0],
	}
}

func mslcVecLen(a [3]float64) float64 {
	return math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
}

func mslcNormalize3(a [3]float64) [3]float64 {
	l := mslcVecLen(a)
	if l <= mslcEps {
		return [3]float64{}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

func mslcIsFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func mslcIsFiniteVec3(v math3d.Vec3) bool {
	return mslcIsFiniteFloat(float64(v.X)) &&
		mslcIsFiniteFloat(float64(v.Y)) &&
		mslcIsFiniteFloat(float64(v.Z))
}

func mslcCleanZero32(v float32) float32 {
	if v == 0 {
		return 0
	}
	return v
}

func mslcCleanZero64(v float64) float64 {
	if v == 0 {
		return 0
	}
	return v
}

func mslcCleanVec3_64(v [3]float64) [3]float64 {
	return [3]float64{
		mslcCleanZero64(v[0]),
		mslcCleanZero64(v[1]),
		mslcCleanZero64(v[2]),
	}
}

func mslcIncludeBounds(p [3]float64, bMin, bMax *[3]float64, hasBounds *bool) {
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

func mslcWriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meshslice-*.tmp")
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
