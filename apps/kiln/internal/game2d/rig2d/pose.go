package rig2d

import "math"

// Offset is a bone's change from its setup pose, as NSGo Game's and Spine's bone timelines key it: X and Y move its head in its parent's axes, in pixels (y down), Rotation turns it in radians clockwise on screen, and ScaleX and ScaleY scale it along and across its length.
type Offset struct {
	X, Y, Rotation, ScaleX, ScaleY float64
}

// NoOffset leaves a bone in its setup pose.
var NoOffset = Offset{ScaleX: 1, ScaleY: 1}

// IsZero reports whether o leaves its bone in the setup pose.
func (o Offset) IsZero() bool { return o == NoOffset }

// Affine is a bone's posed transform on the canvas: a point x along the bone and y across it (both in pixels from its head) lands at (A x + C y + X, B x + D y + Y). Rotation, ScaleX and ScaleY are the bone's world turn, in radians clockwise from +x, and scales.
type Affine struct {
	A, B, C, D, X, Y         float64
	Rotation, ScaleX, ScaleY float64
}

// Apply maps a point in the bone's space onto the canvas.
func (a Affine) Apply(v Vec) Vec { return Vec{a.A*v[0] + a.C*v[1] + a.X, a.B*v[0] + a.D*v[1] + a.Y} }

// Head is where the posed bone's head is on the canvas.
func (a Affine) Head() Vec { return Vec{a.X, a.Y} }

// Pose returns the bones' transforms on the canvas with offs applied, one per bone (nil for the setup pose), composed as NSGo Game's skeletal runtime composes them (pkg/skeletal, Skeleton.UpdateWorldTransforms): a child's head goes through its parent's whole transform, its turn adds to its parent's, and its scales multiply its parent's along its own axes. Spine composes a non-uniformly scaled bone's children through the whole matrix instead, so the two agree on them only where they lie along it.
func Pose(bones []Bone, offs []Offset) []Affine {
	fr := boneFrames(bones, false)
	o := bones[0].Head
	out := make([]Affine, len(bones))
	for i, b := range bones {
		off := NoOffset
		if offs != nil {
			off = offs[i]
		}
		lx, ly, la := fr[i].lx+off.X, fr[i].ly+off.Y, fr[i].la+off.Rotation
		w := Affine{X: o[0] + lx, Y: o[1] + ly, Rotation: la, ScaleX: off.ScaleX, ScaleY: off.ScaleY}
		if b.Parent >= 0 {
			p := out[b.Parent]
			w.X, w.Y = p.A*lx+p.C*ly+p.X, p.B*lx+p.D*ly+p.Y
			w.Rotation = p.Rotation + la
			if p.ScaleX*p.ScaleY < 0 {
				w.Rotation = p.Rotation - la
			}
			w.ScaleX, w.ScaleY = p.ScaleX*off.ScaleX, p.ScaleY*off.ScaleY
		}
		s, c := math.Sincos(w.Rotation)
		w.A, w.B, w.C, w.D = c*w.ScaleX, s*w.ScaleX, -s*w.ScaleY, c*w.ScaleY
		out[i] = w
	}
	return out
}

// Skin returns each mesh's vertices on the canvas with the bones posed at world (as Pose returns), blending each vertex's bones by its weights from where the setup pose puts it.
func (r *Rig) Skin(world []Affine) [][]Vec {
	rest := Pose(r.Bones, nil)
	out := make([][]Vec, len(r.Meshes))
	for mi, m := range r.Meshes {
		pos := make([]Vec, len(m.Vertices))
		for vi, v := range m.Vertices {
			for _, w := range m.Weights[vi] {
				b := rest[w.Bone]
				x, y := rotate(v[0]-b.X, v[1]-b.Y, -b.Rotation)
				p := world[w.Bone].Apply(Vec{x, y})
				pos[vi][0] += w.Weight * p[0]
				pos[vi][1] += w.Weight * p[1]
			}
		}
		out[mi] = pos
	}
	return out
}
