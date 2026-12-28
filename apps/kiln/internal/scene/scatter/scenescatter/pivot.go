package scenescatter

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// PivotOrigin selects which reference point of a model is moved to the world origin (0, 0, 0).
type PivotOrigin string

const (
	PivotOriginNone         PivotOrigin = ""
	PivotOriginBoundsCenter PivotOrigin = "bounds-center"
	PivotOriginBottomCenter PivotOrigin = "bottom-center"
	PivotOriginTopCenter    PivotOrigin = "top-center"
	PivotOriginMassCenter   PivotOrigin = "mass-center"
	PivotOriginCursor       PivotOrigin = "cursor"
)

// ParsePivotOrigin parses a -origin flag value into a PivotOrigin.
func ParsePivotOrigin(s string) (PivotOrigin, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "":
		return PivotOriginNone, nil
	case string(PivotOriginBoundsCenter):
		return PivotOriginBoundsCenter, nil
	case string(PivotOriginBottomCenter):
		return PivotOriginBottomCenter, nil
	case string(PivotOriginTopCenter):
		return PivotOriginTopCenter, nil
	case string(PivotOriginMassCenter):
		return PivotOriginMassCenter, nil
	case string(PivotOriginCursor):
		return PivotOriginCursor, nil
	default:
		return PivotOriginNone, fmt.Errorf("want bounds-center, bottom-center, top-center, mass-center or cursor, got %q", s)
	}
}

// PivotOptions configures ApplyPivot.
type PivotOptions struct {
	// Origin selects which point of the model moves to world origin (0, 0, 0).
	Origin PivotOrigin
	// Cursor is the world-space point moved to (0, 0, 0) when Origin is PivotOriginCursor.
	Cursor math3d.Vec3
	// ApplyTransforms bakes every visible drawable's world translation, rotation and scale into its mesh vertices (transforming normals by the inverse-transpose and flipping winding on negative determinant) and resets node transforms to identity.
	ApplyTransforms bool
	// SnapGrid, when > 0, quantizes vertex coordinates to the nearest multiple of SnapGrid and recomputes normals cleanly.
	SnapGrid float64
}

// PivotReport summarizes the bounds, pivot shift, transform bake and grid snap performed by ApplyPivot.
type PivotReport struct {
	Origin          string          `json:"origin,omitempty"`
	OldBounds       *scenecore4.Box `json:"oldBounds,omitempty"`
	NewBounds       *scenecore4.Box `json:"newBounds,omitempty"`
	PivotShift      scenecore2.Vec  `json:"pivotShift"`
	TransformsBaked bool            `json:"transformsBaked"`
	FlippedParts    int             `json:"flippedParts,omitempty"`
	SnapGrid        float64         `json:"snapGrid,omitempty"`
	TotalVertices   int             `json:"totalVertices"`
	SnappedVertices int             `json:"snappedVertices,omitempty"`
	MaxSnapDelta    float64         `json:"maxSnapDelta,omitempty"`
}

// restWorldMassCenter computes the volume-weighted center of mass of b's visible triangles in rest world space, falling back to the triangle-area-weighted centroid for open or zero-volume meshes and to bounds.Center() when all triangles are degenerate.
func RestWorldMassCenter(b *scenemodel.Built, bounds math3d.AABB) math3d.Vec3 {
	c := bounds.Center()
	ref := [3]float64{float64(c.X), float64(c.Y), float64(c.Z)}

	var volSum float64
	var volMoment [3]float64
	var areaSum float64
	var areaMoment [3]float64

	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for pi := range d.Parts {
			p := &d.Parts[pi]
			nPos := len(p.Mesh.Positions)
			if nPos < 3 {
				continue
			}
			worldPos := make([][3]float64, nPos)
			skinned := scenecore2.PartSkinned(d, p) && scenecore2.SkinLengthsMatch(p)
			if !skinned {
				for v, pos := range p.Mesh.Positions {
					wp := wm.TransformPoint(pos)
					worldPos[v] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				}
			} else if d.Skin.WorldSpace {
				for v, pos := range p.Mesh.Positions {
					worldPos[v] = [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)}
				}
			} else {
				jm, ok := jms[d.Skin]
				if !ok {
					jm = scenecore2.SkinRestJointMatrices(d.Skin)
					jms[d.Skin] = jm
				}
				for v, pos := range p.Mesh.Positions {
					wp := scenecore2.BlendRestMatrix(p.Skin.Joints[v], p.Skin.Weights[v], jm).TransformPoint(pos)
					worldPos[v] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				}
			}

			indexed := len(p.Mesh.Indices) >= 3
			triCount := scenecore2.TriangleCount(p.Mesh)
			for t := range triCount {
				var i0, i1, i2 int
				if indexed {
					i0 = int(p.Mesh.Indices[t*3])
					i1 = int(p.Mesh.Indices[t*3+1])
					i2 = int(p.Mesh.Indices[t*3+2])
				} else {
					i0, i1, i2 = t*3, t*3+1, t*3+2
				}
				if i0 >= nPos || i1 >= nPos || i2 >= nPos {
					continue
				}
				a, bv, cv := worldPos[i0], worldPos[i1], worldPos[i2]

				// Area-weighted centroid contribution.
				e1 := [3]float64{bv[0] - a[0], bv[1] - a[1], bv[2] - a[2]}
				e2 := [3]float64{cv[0] - a[0], cv[1] - a[1], cv[2] - a[2]}
				cr := [3]float64{
					e1[1]*e2[2] - e1[2]*e2[1],
					e1[2]*e2[0] - e1[0]*e2[2],
					e1[0]*e2[1] - e1[1]*e2[0],
				}
				area := 0.5 * math.Sqrt(cr[0]*cr[0]+cr[1]*cr[1]+cr[2]*cr[2])
				if area > 0 {
					areaSum += area
					areaMoment[0] += area * (a[0] + bv[0] + cv[0]) / 3.0
					areaMoment[1] += area * (a[1] + bv[1] + cv[1]) / 3.0
					areaMoment[2] += area * (a[2] + bv[2] + cv[2]) / 3.0
				}

				// Signed tetrahedron volume contribution relative to ref.
				p0 := [3]float64{a[0] - ref[0], a[1] - ref[1], a[2] - ref[2]}
				p1 := [3]float64{bv[0] - ref[0], bv[1] - ref[1], bv[2] - ref[2]}
				p2 := [3]float64{cv[0] - ref[0], cv[1] - ref[1], cv[2] - ref[2]}
				c12 := [3]float64{
					p1[1]*p2[2] - p1[2]*p2[1],
					p1[2]*p2[0] - p1[0]*p2[2],
					p1[0]*p2[1] - p1[1]*p2[0],
				}
				vol := (p0[0]*c12[0] + p0[1]*c12[1] + p0[2]*c12[2]) / 6.0
				volSum += vol
				volMoment[0] += vol * (p0[0] + p1[0] + p2[0]) / 4.0
				volMoment[1] += vol * (p0[1] + p1[1] + p2[1]) / 4.0
				volMoment[2] += vol * (p0[2] + p1[2] + p2[2]) / 4.0
			}
		}
	}

	if math.Abs(volSum) > 1e-12 {
		vc := [3]float64{
			ref[0] + volMoment[0]/volSum,
			ref[1] + volMoment[1]/volSum,
			ref[2] + volMoment[2]/volSum,
		}
		sz := bounds.Size()
		diag := math.Sqrt(float64(sz.X*sz.X + sz.Y*sz.Y + sz.Z*sz.Z))
		eps := max(diag*1e-3, 1e-4)
		if vc[0] >= float64(bounds.Min.X)-eps && vc[0] <= float64(bounds.Max.X)+eps &&
			vc[1] >= float64(bounds.Min.Y)-eps && vc[1] <= float64(bounds.Max.Y)+eps &&
			vc[2] >= float64(bounds.Min.Z)-eps && vc[2] <= float64(bounds.Max.Z)+eps {
			return math3d.Vec3{X: float32(vc[0]), Y: float32(vc[1]), Z: float32(vc[2])}
		}
	}

	if areaSum > 1e-12 {
		return math3d.Vec3{
			X: float32(areaMoment[0] / areaSum),
			Y: float32(areaMoment[1] / areaSum),
			Z: float32(areaMoment[2] / areaSum),
		}
	}
	return c
}

// snapGridCoord quantizes v to the nearest multiple of step, normalizing -0 to +0.
func SnapGridCoord(v float32, step float64) float32 {
	q := math.Round(float64(v)/step) * step
	if q == 0 {
		q = 0
	}
	return float32(q)
}

// recomputePivotNormals recomputes area-weighted vertex normals for indexed meshes (preserving hard edges on split-vertex faces and smooth shading on shared vertices) and flat normals for unindexed meshes.
func RecomputePivotNormals(m *render3d.Mesh) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	prev := m.Normals
	out := make([]math3d.Vec3, n)
	fallback := func(v int) math3d.Vec3 {
		if v < len(prev) && prev[v].LenSq() > 1e-12 {
			return prev[v].Norm()
		}
		return math3d.Vec3{Y: 1}
	}

	if len(m.Indices) >= 3 {
		acc := make([][3]float64, n)
		for t := 0; t+2 < len(m.Indices); t += 3 {
			i0, i1, i2 := int(m.Indices[t]), int(m.Indices[t+1]), int(m.Indices[t+2])
			if i0 >= n || i1 >= n || i2 >= n {
				continue
			}
			p0, p1, p2 := m.Positions[i0], m.Positions[i1], m.Positions[i2]
			e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
			e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
			nx := e1y*e2z - e1z*e2y
			ny := e1z*e2x - e1x*e2z
			nz := e1x*e2y - e1y*e2x
			acc[i0][0] += nx
			acc[i0][1] += ny
			acc[i0][2] += nz
			acc[i1][0] += nx
			acc[i1][1] += ny
			acc[i1][2] += nz
			acc[i2][0] += nx
			acc[i2][1] += ny
			acc[i2][2] += nz
		}
		for v := range n {
			a := acc[v]
			l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
			if l > 1e-12 {
				out[v] = math3d.Vec3{X: float32(a[0] / l), Y: float32(a[1] / l), Z: float32(a[2] / l)}
			} else {
				out[v] = fallback(v)
			}
		}
		m.Normals = out
		return
	}

	for i := 0; i+2 < n; i += 3 {
		p0, p1, p2 := m.Positions[i], m.Positions[i+1], m.Positions[i+2]
		e1x, e1y, e1z := float64(p1.X-p0.X), float64(p1.Y-p0.Y), float64(p1.Z-p0.Z)
		e2x, e2y, e2z := float64(p2.X-p0.X), float64(p2.Y-p0.Y), float64(p2.Z-p0.Z)
		nx := e1y*e2z - e1z*e2y
		ny := e1z*e2x - e1x*e2z
		nz := e1x*e2y - e1y*e2x
		l := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if l > 1e-12 {
			fn := math3d.Vec3{X: float32(nx / l), Y: float32(ny / l), Z: float32(nz / l)}
			out[i], out[i+1], out[i+2] = fn, fn, fn
		} else {
			out[i], out[i+1], out[i+2] = fallback(i), fallback(i+1), fallback(i+2)
		}
	}
	for i := (n / 3) * 3; i < n; i++ {
		out[i] = fallback(i)
	}
	m.Normals = out
}
