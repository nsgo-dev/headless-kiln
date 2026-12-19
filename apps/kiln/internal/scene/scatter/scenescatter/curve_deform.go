package scenescatter

import (
	"math"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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

// curveArcEvaluator evaluates position, rotation-minimizing frame, and cross-section scale at any arc length s.
type curveArcEvaluator struct {
	samples  []InternalCurveSample
	frames   []CurveFrame
	scales   []float64
	totalLen float64
	closed   bool
}

func NewCurveArcEvaluator(samples []InternalCurveSample, frames []CurveFrame, scaleAt func(float64) float64, closed bool) *curveArcEvaluator {
	totalLen := samples[len(samples)-1].ArcLen
	scales := make([]float64, len(samples))
	for i, smp := range samples {
		t := smp.ArcLen / totalLen
		scales[i] = smp.Radius * scaleAt(t)
	}
	return &curveArcEvaluator{
		samples:  samples,
		frames:   frames,
		scales:   scales,
		totalLen: totalLen,
		closed:   closed,
	}
}

func (e *curveArcEvaluator) AtArcLen(s float64) ([3]float64, CurveFrame, float64) {
	n := len(e.samples)
	if e.closed {
		s = math.Mod(s, e.totalLen)
		if s < 0 {
			s += e.totalLen
		}
	} else {
		if s <= 0 {
			fr := e.frames[0]
			p0 := e.samples[0].Pos
			return [3]float64{
				p0[0] + s*fr.Tangent[0],
				p0[1] + s*fr.Tangent[1],
				p0[2] + s*fr.Tangent[2],
			}, fr, e.scales[0]
		}
		if s >= e.totalLen {
			last := n - 1
			ds := s - e.totalLen
			fr := e.frames[last]
			pL := e.samples[last].Pos
			return [3]float64{
				pL[0] + ds*fr.Tangent[0],
				pL[1] + ds*fr.Tangent[1],
				pL[2] + ds*fr.Tangent[2],
			}, fr, e.scales[last]
		}
	}

	// Binary search for largest i with samples[i].arcLen <= s.
	idx := sort.Search(n, func(i int) bool {
		return e.samples[i].ArcLen > s
	}) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= n-1 {
		idx = n - 2
	}

	s0 := e.samples[idx].ArcLen
	s1 := e.samples[idx+1].ArcLen
	var alpha float64
	if ds := s1 - s0; ds > 1e-12 {
		alpha = (s - s0) / ds
		if alpha < 0 {
			alpha = 0
		} else if alpha > 1 {
			alpha = 1
		}
	}

	pos := scenecore1.CVecLerp(e.samples[idx].Pos, e.samples[idx+1].Pos, alpha)
	scale := e.scales[idx] + (e.scales[idx+1]-e.scales[idx])*alpha
	fr := interpCurveFrame(e.frames[idx], e.frames[idx+1], alpha)
	return pos, fr, scale
}

// interpCurveFrame smoothly interpolates two orthonormal right-handed frames (R, U, T),
// preserving exact roll even under large per-segment twist.
func interpCurveFrame(f0, f1 CurveFrame, alpha float64) CurveFrame {
	if alpha <= 0 {
		return f0
	}
	if alpha >= 1 {
		return f1
	}
	t := CVecNormalize(scenecore1.CVecLerp(f0.Tangent, f1.Tangent, alpha))
	// Transport f0.right to f1.tangent to measure the exact roll delta between f0 and f1.
	r0At1 := ParallelTransportVec(f0.Right, f0.Tangent, f1.Tangent)
	rollDelta := math.Atan2(CVecDot(r0At1, f1.Up), CVecDot(r0At1, f1.Right))

	// Transport f0.right to the interpolated tangent, orthogonalize, then apply alpha*rollDelta.
	r := ParallelTransportVec(f0.Right, f0.Tangent, t)
	dotRT := CVecDot(r, t)
	r = CVecNormalize([3]float64{
		r[0] - dotRT*t[0],
		r[1] - dotRT*t[1],
		r[2] - dotRT*t[2],
	})
	u := CVecNormalize(SVecCross(t, r))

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
	return CurveFrame{Tangent: t, Right: r, Up: u}
}

// decomposeDeformAxis maps a 3D coordinate or vector (x, y, z) into (u, v, w) where:
//   - u is the forward coordinate along the curve tangent T
//   - v is the right coordinate along frame R
//   - w is the up coordinate along frame U
//
// All three axis mappings have determinant +1 so triangle winding is always preserved.
func DecomposeDeformAxis(p [3]float64, axis string) (u, v, w float64) {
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

func AddAlongDeformAxis(p [3]float64, axis string, delta float64) [3]float64 {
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
	Mesh         render3d.Mesh       `json:"-" yaml:"-" xml:"-"`
	Material     scenemodel.Material `json:"-" yaml:"-" xml:"-"`
	MaterialID   uint32
	VertexColors []math3d.Vec4
}

func ExtractWorldDeformParts(b *scenemodel.Built, axis string) ([]worldDeformPart, float64, float64) {
	var parts []worldDeformPart
	minU := math.Inf(1)
	maxU := math.Inf(-1)

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		nMat := scenecore1.NormalMatrix3(wm)
		flip := scenecore1.Mat3Det(wm) < 0

		for pi := range d.Parts {
			p := &d.Parts[pi]
			nV := len(p.Mesh.Positions)
			if nV == 0 {
				continue
			}
			m := scenecore2.CloneMesh(p.Mesh)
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
				u, _, _ := DecomposeDeformAxis([3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}, axis)
				if u < minU {
					minU = u
				}
				if u > maxU {
					maxU = u
				}
			}
			if len(m.Normals) == nV {
				for i, nrm := range m.Normals {
					wn := scenecore1.MulMat3Vec3(nMat, nrm)
					if wn.LenSq() > 1e-12 {
						m.Normals[i] = wn.Norm()
					} else {
						m.Normals[i] = math3d.Vec3{Y: 1}
					}
				}
			}
			if flip {
				vc = scenecore2.FlipMeshWinding(&m, vc)
			}
			parts = append(parts, worldDeformPart{
				Mesh:         m,
				Material:     p.Material,
				MaterialID:   p.MaterialID,
				VertexColors: vc,
			})
		}
	}
	return parts, minU, maxU
}

func ClampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
