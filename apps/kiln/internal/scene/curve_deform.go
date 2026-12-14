package scene

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo/core"
)

// Supported forward axes for Curve Deform.
const (
	CurveDeformAxisX = "x"
	CurveDeformAxisY = "y"
	CurveDeformAxisZ = "z"
)

// CurveDeformOptions configures Blender-style Curve Deform and Array-Along-Curve.
type CurveDeformOptions struct {
	// Axis is the source mesh forward axis ("x", "y", or "z", default "z") mapped along curve arc length.
	Axis string
	// Offset shifts the starting arc-length position along the curve in metres.
	Offset float64
	// StretchToFit maps the source mesh (or tiled array) to span the full curve arc length.
	StretchToFit bool
	// ArrayFitCurve automatically tiles the mesh along the curve: count = floor(curveLen / (meshSpan + gap)).
	ArrayFitCurve bool
	// ArrayCount repeats the mesh an explicit number of times (> 0 overrides ArrayFitCurve count).
	ArrayCount int
	// ArrayGap adds spacing in metres between consecutive tiled instances along the curve.
	ArrayGap float64
	// RigidInstances places rigid, unbent instances oriented along the curve tangent instead of bending vertices.
	RigidInstances bool
}

// CurveDeformStats summarizes the output of DeformMeshAlongCurve.
type CurveDeformStats struct {
	Spline         string  `json:"spline"`
	DeformAxis     string  `json:"deformAxis"`
	Offset         float64 `json:"offset"`
	StretchToFit   bool    `json:"stretchToFit"`
	ArrayFitCurve  bool    `json:"arrayFitCurve"`
	ArrayCount     int     `json:"arrayCount"`
	ArrayGap       float64 `json:"arrayGap"`
	RigidInstances bool    `json:"rigidInstances"`
	ControlPoints  int     `json:"controlPoints"`
	SamplePoints   int     `json:"samplePoints"`
	ArcLength      float64 `json:"arcLength"`
	SourceSpan     float64 `json:"sourceSpan"`
	Parts          int     `json:"parts"`
	Vertices       int     `json:"vertices"`
	Triangles      int     `json:"triangles"`
	Closed         bool    `json:"closed"`
	HasTangents    bool    `json:"hasTangents"`
}

// LoadDeformMesh loads a standalone .glb, .gltf, .obj or .stl model file as a Scene
// preserving all materials, textures, UVs, vertex colors and node transforms.
func LoadDeformMesh(modelPath string) (*Scene, error) {
	absModel, err := filepath.Abs(modelPath)
	if err != nil {
		return nil, fmt.Errorf("scene: resolve deform mesh %q: %w", modelPath, err)
	}
	if _, err := os.Stat(absModel); err != nil {
		return nil, fmt.Errorf("scene: deform mesh %q: %w", modelPath, err)
	}
	mDir := filepath.Dir(absModel)
	base := filepath.Base(absModel)
	stem := sanitizeImportID(strings.TrimSuffix(base, filepath.Ext(base)))
	wrapper := filepath.Join(mDir, "_kiln_curve_deform_wrapper.scene.yaml")
	sc, ds, err := LoadBytes(wrapper, WrapModelYAML(stem, stem, base), LoadOptions{
		FS:                os.DirFS(mDir),
		SkipAutoLightmaps: true,
	})
	if err != nil {
		return nil, fmt.Errorf("scene: load deform mesh %q: %w", modelPath, err)
	}
	ds = WrappedModelDiagnostics(wrapper, modelPath, ds)
	if diag.HasErrors(ds) {
		for _, d := range ds {
			if d.Severity == diag.Error {
				return nil, fmt.Errorf("scene: load deform mesh %q: %s", modelPath, d.Message)
			}
		}
	}
	if sc == nil || sc.Built == nil {
		return nil, fmt.Errorf("scene: deform mesh %q produced an empty scene", modelPath)
	}
	return sc, nil
}

// curveArcEvaluator evaluates position, rotation-minimizing frame, and cross-section scale at any arc length s.
type curveArcEvaluator struct {
	samples  []curveSample
	frames   []curveFrame
	scales   []float64
	totalLen float64
	closed   bool
}

func newCurveArcEvaluator(samples []curveSample, frames []curveFrame, taper float64, closed bool) *curveArcEvaluator {
	totalLen := samples[len(samples)-1].arcLen
	scales := make([]float64, len(samples))
	for i, smp := range samples {
		t := smp.arcLen / totalLen
		sc := smp.radius * (1.0 + (taper-1.0)*t)
		if sc < 0 {
			sc = 0
		}
		scales[i] = sc
	}
	return &curveArcEvaluator{
		samples:  samples,
		frames:   frames,
		scales:   scales,
		totalLen: totalLen,
		closed:   closed,
	}
}

func (e *curveArcEvaluator) atArcLen(s float64) ([3]float64, curveFrame, float64) {
	n := len(e.samples)
	if e.closed {
		s = math.Mod(s, e.totalLen)
		if s < 0 {
			s += e.totalLen
		}
	} else {
		if s <= 0 {
			fr := e.frames[0]
			p0 := e.samples[0].pos
			return [3]float64{
				p0[0] + s*fr.tangent[0],
				p0[1] + s*fr.tangent[1],
				p0[2] + s*fr.tangent[2],
			}, fr, e.scales[0]
		}
		if s >= e.totalLen {
			last := n - 1
			ds := s - e.totalLen
			fr := e.frames[last]
			pL := e.samples[last].pos
			return [3]float64{
				pL[0] + ds*fr.tangent[0],
				pL[1] + ds*fr.tangent[1],
				pL[2] + ds*fr.tangent[2],
			}, fr, e.scales[last]
		}
	}

	// Binary search for largest i with samples[i].arcLen <= s.
	idx := sort.Search(n, func(i int) bool {
		return e.samples[i].arcLen > s
	}) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= n-1 {
		idx = n - 2
	}

	s0 := e.samples[idx].arcLen
	s1 := e.samples[idx+1].arcLen
	var alpha float64
	if ds := s1 - s0; ds > 1e-12 {
		alpha = (s - s0) / ds
		if alpha < 0 {
			alpha = 0
		} else if alpha > 1 {
			alpha = 1
		}
	}

	pos := cVecLerp(e.samples[idx].pos, e.samples[idx+1].pos, alpha)
	scale := e.scales[idx] + (e.scales[idx+1]-e.scales[idx])*alpha
	fr := interpCurveFrame(e.frames[idx], e.frames[idx+1], alpha)
	return pos, fr, scale
}

// interpCurveFrame smoothly interpolates two orthonormal right-handed frames (R, U, T),
// preserving exact roll even under large per-segment twist.
func interpCurveFrame(f0, f1 curveFrame, alpha float64) curveFrame {
	if alpha <= 0 {
		return f0
	}
	if alpha >= 1 {
		return f1
	}
	t := cVecNormalize(cVecLerp(f0.tangent, f1.tangent, alpha))
	// Transport f0.right to f1.tangent to measure the exact roll delta between f0 and f1.
	r0At1 := parallelTransportVec(f0.right, f0.tangent, f1.tangent)
	rollDelta := math.Atan2(cVecDot(r0At1, f1.up), cVecDot(r0At1, f1.right))

	// Transport f0.right to the interpolated tangent, orthogonalize, then apply alpha*rollDelta.
	r := parallelTransportVec(f0.right, f0.tangent, t)
	dotRT := cVecDot(r, t)
	r = cVecNormalize([3]float64{
		r[0] - dotRT*t[0],
		r[1] - dotRT*t[1],
		r[2] - dotRT*t[2],
	})
	u := cVecNormalize(sVecCross(t, r))

	// Note: rollDelta is signed from r0At1 toward f1.right, so rotating by -alpha*rollDelta moves toward f1.
	angle := -alpha * rollDelta
	if math.Abs(angle) > 1e-12 {
		c, s := math.Cos(angle), math.Sin(angle)
		nr := [3]float64{
			c*r[0] + s*u[0],
			c*r[1] + s*u[1],
			c*r[2] + s*u[2],
		}
		nu := [3]float64{
			-s*r[0] + c*u[0],
			-s*r[1] + c*u[1],
			-s*r[2] + c*u[2],
		}
		r, u = nr, nu
	}
	return curveFrame{tangent: t, right: r, up: u}
}

// decomposeDeformAxis maps a 3D coordinate or vector (x, y, z) into (u, v, w) where:
//   - u is the forward coordinate along the curve tangent T
//   - v is the right coordinate along frame R
//   - w is the up coordinate along frame U
//
// All three axis mappings have determinant +1 so triangle winding is always preserved.
func decomposeDeformAxis(p [3]float64, axis string) (u, v, w float64) {
	switch axis {
	case CurveDeformAxisX:
		// (v, w, u) = (-z, y, x): (-e_z) x e_y = +e_x (det +1, +Y stays up)
		return p[0], -p[2], p[1]
	case CurveDeformAxisY:
		// (v, w, u) = (x, -z, y): e_x x (-e_z) = +e_y (det +1)
		return p[1], p[0], -p[2]
	default: // CurveDeformAxisZ
		// (v, w, u) = (x, y, z): e_x x e_y = +e_z (det +1, +Y stays up)
		return p[2], p[0], p[1]
	}
}

func addAlongDeformAxis(p [3]float64, axis string, delta float64) [3]float64 {
	switch axis {
	case CurveDeformAxisX:
		p[0] += delta
	case CurveDeformAxisY:
		p[1] += delta
	default:
		p[2] += delta
	}
	return p
}

type worldDeformPart struct {
	mesh         render3d.Mesh
	material     scenemodel.Material
	materialID   uint32
	vertexColors []math3d.Vec4
}

func extractWorldDeformParts(b *scenemodel.Built, axis string) ([]worldDeformPart, float64, float64) {
	var parts []worldDeformPart
	minU := math.Inf(1)
	maxU := math.Inf(-1)

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		nMat := normalMatrix3(wm)
		flip := mat3Det(wm) < 0

		for pi := range d.Parts {
			p := &d.Parts[pi]
			nV := len(p.Mesh.Positions)
			if nV == 0 {
				continue
			}
			m := cloneMesh(p.Mesh)
			if len(p.Mesh.LinearColors) > 0 {
				m.LinearColors = append([]math3d.Vec4(nil), p.Mesh.LinearColors...)
			}
			var vc []math3d.Vec4
			if len(p.VertexColors) == nV {
				vc = append([]math3d.Vec4(nil), p.VertexColors...)
			}
			for i, pos := range m.Positions {
				wp := wm.TransformPoint(pos)
				m.Positions[i] = wp
				u, _, _ := decomposeDeformAxis([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, axis)
				if u < minU {
					minU = u
				}
				if u > maxU {
					maxU = u
				}
			}
			if len(m.Normals) == nV {
				for i, nrm := range m.Normals {
					wn := mulMat3Vec3(nMat, nrm)
					if wn.LenSq() > 1e-12 {
						m.Normals[i] = wn.Norm()
					} else {
						m.Normals[i] = math3d.Vec3{Y: 1}
					}
				}
			}
			if flip {
				vc = flipMeshWinding(&m, vc)
			}
			parts = append(parts, worldDeformPart{
				mesh:         m,
				material:     p.Material,
				materialID:   p.MaterialID,
				vertexColors: vc,
			})
		}
	}
	return parts, minU, maxU
}

// DeformMeshAlongCurve maps src's geometry along the 3D spline defined by spec,
// supporting Blender-style Curve Deform, Array-Fit-Curve tiling, stretch-to-fit,
// and rigid tangent-aligned instancing.
func DeformMeshAlongCurve(src *Scene, spec CurveMeshSpec, opts CurveDeformOptions) (*Scene, CurveDeformStats, error) {
	if src == nil || src.Built == nil {
		return nil, CurveDeformStats{}, errors.New("scene: curve deform source scene is nil")
	}

	axis := strings.ToLower(strings.TrimSpace(opts.Axis))
	if axis == "" {
		axis = CurveDeformAxisZ
	}
	switch axis {
	case CurveDeformAxisX, CurveDeformAxisY, CurveDeformAxisZ:
	default:
		return nil, CurveDeformStats{}, fmt.Errorf("scene: unsupported deform axis %q (want x, y or z)", opts.Axis)
	}
	if math.IsNaN(opts.Offset) || math.IsInf(opts.Offset, 0) {
		return nil, CurveDeformStats{}, fmt.Errorf("scene: deform offset must be finite, got %v", opts.Offset)
	}
	if math.IsNaN(opts.ArrayGap) || math.IsInf(opts.ArrayGap, 0) {
		return nil, CurveDeformStats{}, fmt.Errorf("scene: array gap must be finite, got %v", opts.ArrayGap)
	}
	if opts.ArrayCount < 0 {
		return nil, CurveDeformStats{}, fmt.Errorf("scene: array count must be >= 0, got %d", opts.ArrayCount)
	}

	norm, err := normalizeCurveSpec(spec)
	if err != nil {
		return nil, CurveDeformStats{}, err
	}
	samples, err := sampleCurveSpline(norm)
	if err != nil {
		return nil, CurveDeformStats{}, err
	}
	totalLen := samples[len(samples)-1].arcLen
	if totalLen <= 1e-9 || math.IsNaN(totalLen) || math.IsInf(totalLen, 0) {
		return nil, CurveDeformStats{}, errors.New("scene: curve has zero arc length")
	}

	frames := computeBishopFrames(samples, norm.Closed, norm.TwistDeg, totalLen)
	eval := newCurveArcEvaluator(samples, frames, *norm.Taper, norm.Closed)

	srcParts, minU, maxU := extractWorldDeformParts(src.Built, axis)
	if len(srcParts) == 0 {
		return nil, CurveDeformStats{}, errors.New("scene: curve deform source mesh has no geometry")
	}
	meshSpan := maxU - minU
	if meshSpan < 0 {
		meshSpan = 0
	}

	// Determine tile/instance count.
	count := 1
	stride := meshSpan + opts.ArrayGap
	if opts.ArrayCount > 0 {
		count = opts.ArrayCount
		if count > 1 && stride <= 1e-6 {
			return nil, CurveDeformStats{}, fmt.Errorf("scene: array stride (mesh span %.6f + gap %.6f) must be positive", meshSpan, opts.ArrayGap)
		}
	} else if opts.ArrayFitCurve {
		if stride <= 1e-6 {
			return nil, CurveDeformStats{}, fmt.Errorf("scene: array-fit-curve stride (mesh span %.6f + gap %.6f) must be positive", meshSpan, opts.ArrayGap)
		}
		count = int(math.Floor(totalLen / stride))
		if count < 1 {
			count = 1
		}
	}

	totalTiledSpan := float64(count)*meshSpan + float64(count-1)*opts.ArrayGap
	if opts.StretchToFit && !opts.RigidInstances && totalTiledSpan <= 1e-6 {
		return nil, CurveDeformStats{}, errors.New("scene: cannot stretch zero-span mesh along curve")
	}

	// Smooth deformation mapping F(p) from tiled source space to world space.
	evalSmoothPos := func(p [3]float64) [3]float64 {
		u, v, w := decomposeDeformAxis(p, axis)
		uRel := u - minU
		var s float64
		if opts.StretchToFit {
			s = opts.Offset + (uRel/totalTiledSpan)*totalLen
		} else {
			s = opts.Offset + uRel
		}
		cPos, fr, scale := eval.atArcLen(s)
		return [3]float64{
			cPos[0] + (fr.right[0]*v+fr.up[0]*w)*scale,
			cPos[1] + (fr.right[1]*v+fr.up[1]*w)*scale,
			cPos[2] + (fr.right[2]*v+fr.up[2]*w)*scale,
		}
	}

	// Finite-difference step for Jacobian normal transformation.
	jacEps := clampFloat(1e-4*totalLen, 1e-5, 1e-3)
	evalSmoothNormal := func(p [3]float64, n [3]float64) [3]float64 {
		inv2e := 0.5 / jacEps
		pxP := evalSmoothPos([3]float64{p[0] + jacEps, p[1], p[2]})
		pxM := evalSmoothPos([3]float64{p[0] - jacEps, p[1], p[2]})
		pyP := evalSmoothPos([3]float64{p[0], p[1] + jacEps, p[2]})
		pyM := evalSmoothPos([3]float64{p[0], p[1] - jacEps, p[2]})
		pzP := evalSmoothPos([3]float64{p[0], p[1], p[2] + jacEps})
		pzM := evalSmoothPos([3]float64{p[0], p[1], p[2] - jacEps})

		col0 := [3]float64{(pxP[0] - pxM[0]) * inv2e, (pxP[1] - pxM[1]) * inv2e, (pxP[2] - pxM[2]) * inv2e}
		col1 := [3]float64{(pyP[0] - pyM[0]) * inv2e, (pyP[1] - pyM[1]) * inv2e, (pyP[2] - pyM[2]) * inv2e}
		col2 := [3]float64{(pzP[0] - pzM[0]) * inv2e, (pzP[1] - pzM[1]) * inv2e, (pzP[2] - pzM[2]) * inv2e}

		// Cofactor matrix columns: cof(J) = det(J) * (J^-1)^T transforms surface normals accurately
		// across curvature, twist, and taper without dividing by det(J).
		c0 := sVecCross(col1, col2)
		c1 := sVecCross(col2, col0)
		c2 := sVecCross(col0, col1)

		out := [3]float64{
			n[0]*c0[0] + n[1]*c1[0] + n[2]*c2[0],
			n[0]*c0[1] + n[1]*c1[1] + n[2]*c2[1],
			n[0]*c0[2] + n[1]*c1[2] + n[2]*c2[2],
		}
		if sVecLen(out) > 1e-12 {
			return cVecNormalize(out)
		}

		// Fallback at degenerate zero-taper tips: rotate normal by local orthonormal frame.
		u, _, _ := decomposeDeformAxis(p, axis)
		uRel := u - minU
		var s float64
		if opts.StretchToFit {
			s = opts.Offset + (uRel/totalTiledSpan)*totalLen
		} else {
			s = opts.Offset + uRel
		}
		_, fr, _ := eval.atArcLen(s)
		nu, nv, nw := decomposeDeformAxis(n, axis)
		return cVecNormalize([3]float64{
			fr.right[0]*nv + fr.up[0]*nw + fr.tangent[0]*nu,
			fr.right[1]*nv + fr.up[1]*nw + fr.tangent[1]*nu,
			fr.right[2]*nv + fr.up[2]*nw + fr.tangent[2]*nu,
		})
	}

	// Precompute rigid instance centers when in rigid-instances mode.
	var rigidCenters []float64
	midU := 0.5 * (minU + maxU)
	if opts.RigidInstances {
		rigidCenters = make([]float64, count)
		for k := range count {
			if opts.StretchToFit {
				switch {
				case count == 1:
					rigidCenters[k] = opts.Offset + 0.5*totalLen
				case norm.Closed:
					rigidCenters[k] = opts.Offset + (float64(k)/float64(count))*totalLen
				case totalLen > meshSpan:
					step := (totalLen - meshSpan) / float64(count-1)
					rigidCenters[k] = opts.Offset + 0.5*meshSpan + float64(k)*step
				default:
					step := totalLen / float64(count)
					rigidCenters[k] = opts.Offset + (float64(k)+0.5)*step
				}
			} else {
				rigidCenters[k] = opts.Offset + float64(k)*stride + 0.5*meshSpan
			}
		}
	}

	outParts := make([]scenemodel.Part, 0, len(srcParts))
	matIDs := make(map[uint32]struct{}, len(srcParts))
	matNames := make(map[uint32]string, len(srcParts))
	totalVerts := 0
	totalTris := 0
	allHaveTangents := true

	for pi, sp := range srcParts {
		srcM := sp.mesh
		nV := len(srcM.Positions)
		srcIdx := modifierTriIndices(srcM)

		hasN := len(srcM.Normals) == nV
		hasUV := len(srcM.UVs) == nV
		hasUV2 := len(srcM.UV2s) == nV
		hasC := len(srcM.Colors) == nV
		hasLC := len(srcM.LinearColors) == nV
		hasVC := len(sp.vertexColors) == nV

		outVerts := nV * count
		outMesh := render3d.Mesh{
			Positions: make([]math3d.Vec3, 0, outVerts),
			Indices:   make([]uint32, 0, len(srcIdx)*count),
		}
		if hasN {
			outMesh.Normals = make([]math3d.Vec3, 0, outVerts)
		}
		if hasUV {
			outMesh.UVs = make([]math3d.Vec2, 0, outVerts)
		}
		if hasUV2 {
			outMesh.UV2s = make([]math3d.Vec2, 0, outVerts)
		}
		if hasC {
			outMesh.Colors = make([]core.Color, 0, outVerts)
		}
		if hasLC {
			outMesh.LinearColors = make([]math3d.Vec4, 0, outVerts)
		}
		var outVC []math3d.Vec4
		if hasVC {
			outVC = make([]math3d.Vec4, 0, outVerts)
		}

		for k := range count {
			base := uint32(k * nV)
			if opts.RigidInstances {
				cPos, fr, scale := eval.atArcLen(rigidCenters[k])
				invScale := 1.0
				if scale > 1e-9 {
					invScale = 1.0 / scale
				}
				for i, p := range srcM.Positions {
					u, v, w := decomposeDeformAxis([3]float64{float64(p.X), float64(p.Y), float64(p.Z)}, axis)
					du := u - midU
					wx := cPos[0] + fr.tangent[0]*du + (fr.right[0]*v+fr.up[0]*w)*scale
					wy := cPos[1] + fr.tangent[1]*du + (fr.right[1]*v+fr.up[1]*w)*scale
					wz := cPos[2] + fr.tangent[2]*du + (fr.right[2]*v+fr.up[2]*w)*scale
					outMesh.Positions = append(outMesh.Positions, math3d.Vec3{X: float32(wx), Y: float32(wy), Z: float32(wz)})
					if hasN {
						nrm := srcM.Normals[i]
						nu, nv, nw := decomposeDeformAxis([3]float64{float64(nrm.X), float64(nrm.Y), float64(nrm.Z)}, axis)
						nx := fr.right[0]*(nv*invScale) + fr.up[0]*(nw*invScale) + fr.tangent[0]*nu
						ny := fr.right[1]*(nv*invScale) + fr.up[1]*(nw*invScale) + fr.tangent[1]*nu
						nz := fr.right[2]*(nv*invScale) + fr.up[2]*(nw*invScale) + fr.tangent[2]*nu
						nn := cVecNormalize([3]float64{nx, ny, nz})
						outMesh.Normals = append(outMesh.Normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
					}
				}
			} else {
				tileShift := float64(k) * stride
				for i, p := range srcM.Positions {
					pTiled := addAlongDeformAxis([3]float64{float64(p.X), float64(p.Y), float64(p.Z)}, axis, tileShift)
					wp := evalSmoothPos(pTiled)
					outMesh.Positions = append(outMesh.Positions, math3d.Vec3{X: float32(wp[0]), Y: float32(wp[1]), Z: float32(wp[2])})
					if hasN {
						nrm := srcM.Normals[i]
						nn := evalSmoothNormal(pTiled, [3]float64{float64(nrm.X), float64(nrm.Y), float64(nrm.Z)})
						outMesh.Normals = append(outMesh.Normals, math3d.Vec3{X: float32(nn[0]), Y: float32(nn[1]), Z: float32(nn[2])})
					}
				}
			}

			if hasUV {
				outMesh.UVs = append(outMesh.UVs, srcM.UVs...)
			}
			if hasUV2 {
				outMesh.UV2s = append(outMesh.UV2s, srcM.UV2s...)
			}
			if hasC {
				outMesh.Colors = append(outMesh.Colors, srcM.Colors...)
			}
			if hasLC {
				outMesh.LinearColors = append(outMesh.LinearColors, srcM.LinearColors...)
			}
			if hasVC {
				outVC = append(outVC, sp.vertexColors...)
			}
			for _, idx := range srcIdx {
				outMesh.Indices = append(outMesh.Indices, base+idx)
			}
		}

		if !hasN {
			vertToWeld, nW := smoothGroups(outMesh)
			recomputeSmoothNormals(&outMesh, vertToWeld, nW)
		}
		if hasUV {
			if err := regeneratePartTangents(&outMesh); err != nil {
				return nil, CurveDeformStats{}, fmt.Errorf("scene: curve deform tangents: %w", err)
			}
		}
		if len(outMesh.Tangents) != len(outMesh.Positions) {
			allHaveTangents = false
		}

		matID := sp.materialID
		if matID == 0 {
			matID = uint32(pi + 1)
		}
		matIDs[matID] = struct{}{}
		if src.MaterialNames != nil {
			if name, ok := src.MaterialNames[matID]; ok && name != "" {
				matNames[matID] = name
			}
		}
		if _, ok := matNames[matID]; !ok {
			matNames[matID] = fmt.Sprintf("%s_mat_%d", norm.Name, matID)
		}

		outParts = append(outParts, scenemodel.Part{
			Mesh:         outMesh,
			MeshID:       uint32(pi + 1),
			MaterialID:   matID,
			Material:     sp.material,
			VertexColors: outVC,
		})
		totalVerts += len(outMesh.Positions)
		totalTris += len(outMesh.Indices) / 3
	}

	nodeName := norm.Name
	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode(nodeName)
	if err := root.AddChild(meshNode); err != nil {
		return nil, CurveDeformStats{}, err
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{nodeName: meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: nodeName,
			Parts:  outParts,
		}},
		Meshes:    len(outParts),
		Materials: len(matIDs),
	}

	outScene := &Scene{
		Path:          nodeName + ".curve.glb",
		Built:         built,
		MaterialNames: matNames,
	}
	stats := CurveDeformStats{
		Spline:         norm.Spline,
		DeformAxis:     axis,
		Offset:         round6(opts.Offset),
		StretchToFit:   opts.StretchToFit,
		ArrayFitCurve:  opts.ArrayFitCurve,
		ArrayCount:     count,
		ArrayGap:       round6(opts.ArrayGap),
		RigidInstances: opts.RigidInstances,
		ControlPoints:  len(norm.Points),
		SamplePoints:   len(samples),
		ArcLength:      round6(totalLen),
		SourceSpan:     round6(meshSpan),
		Parts:          len(outParts),
		Vertices:       totalVerts,
		Triangles:      totalTris,
		Closed:         norm.Closed,
		HasTangents:    allHaveTangents && len(outParts) > 0,
	}
	return outScene, stats, nil
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
