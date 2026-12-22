package authorseamrepair

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BuiltMinY returns the lowest world Y of the visible drawable parts of b, leaving out their levels of detail, and whether there was any vertex.
func BuiltMinY(b *scenemodel.Built) (float64, bool) {
	minY := math.Inf(1)
	if b == nil {
		return minY, false
	}
	ident := math3d.Mat4Identity()
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			for _, v := range p.Mesh.Positions {
				if wm != ident {
					v = wm.TransformPoint(v)
				}
				if y := float64(v.Y); y < minY {
					minY = y
				}
			}
		}
	}
	return minY, !math.IsInf(minY, 1)
}

// ShiftBuiltY moves the visible drawable parts of b and their levels of detail by dy metres along world Y, as kiln's -keep-grounded does after a deformation to put the lowest vertex back on the floor it had.
func ShiftBuiltY(b *scenemodel.Built, dy float64) {
	if b == nil || dy == 0 {
		return
	}
	ident := math3d.Mat4Identity()
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		delta := math3d.Vec3{Y: float32(dy)}
		if wm := d.Node.WorldMatrix(); wm != ident {
			inv, ok := wm.Mat3().Inverse()
			if !ok {
				continue
			}
			delta = inv.MulVec3(delta)
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			shiftPositions(p.Mesh.Positions, delta)
			for li := range p.LODs {
				shiftPositions(p.LODs[li].Mesh.Positions, delta)
			}
		}
	}
}

// GroundBuilt moves the visible parts of b along Y so that their lowest vertex is back at floorY, and returns how far it moved them in metres; a shift under 1e-12 m moves nothing.
func GroundBuilt(b *scenemodel.Built, floorY float64) float64 {
	y, ok := BuiltMinY(b)
	if !ok {
		return 0
	}
	dy := floorY - y
	if math.Abs(dy) <= 1e-12 {
		return 0
	}
	ShiftBuiltY(b, dy)
	return dy
}

func shiftPositions(ps []math3d.Vec3, d math3d.Vec3) {
	for i := range ps {
		ps[i] = math3d.Vec3{X: ps[i].X + d.X, Y: ps[i].Y + d.Y, Z: ps[i].Z + d.Z}
	}
}
