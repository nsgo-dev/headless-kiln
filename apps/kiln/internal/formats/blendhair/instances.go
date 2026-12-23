package blendhair

// Particles rendered as an object or a collection. This file was written from Blender's manual (Physics > Particles > Render > Object and Collection) and from the world matrices Blender 5.2 gives the copies it instances (Depsgraph.object_instances) for the fixture testdata/gen/make_instances.py makes, matched against each particle's location, rotation and size and the copied objects' world transforms, together with files saved with each option set; no Blender source was read to write it.

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// The bits of ParticleSettings.draw that say how a system copies an object or a collection onto its particles.
const (
	drawGlobal  = 1 << 1
	drawCount   = 1 << 6
	drawRotate  = 1 << 7
	drawRandom  = 1 << 10
	drawWhole   = 1 << 14
	drawNoScale = 1 << 16
)

// Instancing is what a particle system rendered as an object or a collection copies onto its particles.
type Instancing struct {
	// Objects are the objects copied. Particle i takes Objects[i % len(Objects)]: the instance object alone, or the collection's objects, its own and then its child collections', or, when the system uses the collection's counts, each of them as many times in turn as its count says. With Whole, each particle takes them all.
	Objects []*blend.Object
	Whole   bool
	// Random is whether the system picks the collection's objects at random, from a seed the file does not keep; Objects then lists them in turn.
	Random bool
	// Rotate, Scale and Global are whether a copy takes the object's world rotation, scale and location (Object Rotation, Object Scale and Global Coordinates).
	Rotate, Scale, Global bool
	// Offset is the collection's instance offset, which a whole collection is copied around.
	Offset [3]float64
}

// readInstancing reads what the system of Particle System modifier md with settings part copies onto its particles when it renders as render, RenderObject or RenderCollection.
func readInstancing(md blend.Modifier, part blend.Value, render int) *Instancing {
	draw := part.Int("draw")
	in := &Instancing{Rotate: draw&drawRotate != 0, Scale: draw&drawNoScale == 0, Global: draw&drawGlobal != 0}
	if render == RenderObject {
		if o := md.Objects["instance_object"]; o != nil {
			in.Objects = []*blend.Object{o}
		}
		return in
	}
	in.Objects = md.Collections["instance_collection"]
	if off := part.Get("instance_collection", "dup_group").Floats("instance_offset", "dupli_ofs"); len(off) == 3 {
		in.Offset = [3]float64{off[0], off[1], off[2]}
	}
	in.Whole, in.Random = draw&drawWhole != 0, draw&drawRandom != 0
	if in.Whole || draw&drawCount == 0 {
		return in
	}
	weights := part.List("instance_weights", "dupliweights")
	if len(weights) == 0 {
		return in
	}
	var counted []*blend.Object
	for _, w := range weights {
		b := w.Deref("ob")
		k := slices.IndexFunc(in.Objects, func(o *blend.Object) bool { return o.Value.Block() == b })
		for range max(w.Int("count"), 0) {
			if k >= 0 {
				counted = append(counted, in.Objects[k])
			}
		}
	}
	in.Objects = counted
	return in
}

// Instance is one copy of an object that a particle system makes on a particle: the object, the particle's index and the copy's world transform.
type Instance struct {
	Object   *blend.Object
	Particle int
	World    blend.Mat4
}

// particleAxes turns a copy that does not take its object's rotation so that its Y axis lies along the particle's X axis, the direction the particle rotates to, and its X axis along the particle's -Y.
var particleAxes = polymesh.Mat4{0, -1, 0, 0, 1, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}

// Instances returns the copies system s makes on the particles sh shows, each in the particle's frame: at its place, turned by its rotation and scaled by its size. A copy of one object is turned by the object's world rotation (Rotate) or else by particleAxes, scaled by the object's world scale (Scale) and moved by its world location (Global); a whole collection is copied as it stands in the world, around its offset, whatever those say. A system that copies nothing makes no copies.
func (s *System) Instances(sh *Shown) []Instance {
	in := s.Instancing
	if in == nil || len(in.Objects) == 0 {
		return nil
	}
	var out []Instance
	for k, i := range sh.Index {
		p, q, size := sh.Positions[k], sh.Rotations[k], float64(sh.Size[k])
		frame := polymesh.Translate([3]float64{float64(p[0]), float64(p[1]), float64(p[2])}).Mul(polymesh.Quat(float64(q[1]), float64(q[2]), float64(q[3]), float64(q[0]))).Mul(polymesh.Scale([3]float64{size, size, size}))
		if in.Whole {
			around := frame.Mul(polymesh.Translate([3]float64{-in.Offset[0], -in.Offset[1], -in.Offset[2]}))
			for _, o := range in.Objects {
				out = append(out, Instance{Object: o, Particle: i, World: around.Mul(o.World)})
			}
			continue
		}
		o := in.Objects[i%len(in.Objects)]
		loc, rot, scale := decompose(o.World)
		turn := particleAxes
		if in.Rotate {
			turn = rot
		}
		w := frame.Mul(turn)
		if in.Scale {
			w = w.Mul(polymesh.Scale(scale))
		}
		if in.Global {
			w = polymesh.Translate(loc).Mul(w)
		}
		out = append(out, Instance{Object: o, Particle: i, World: w})
	}
	return out
}

// decompose splits world transform m into its location, rotation and scale, the lengths of its axes; an axis of no length leaves the rotation's unscaled.
func decompose(m blend.Mat4) (loc [3]float64, rot blend.Mat4, scale [3]float64) {
	rot = blend.Identity()
	for c := range 3 {
		col := m[c*4 : c*4+3]
		scale[c] = math.Sqrt(col[0]*col[0] + col[1]*col[1] + col[2]*col[2])
		if scale[c] > 0 {
			for r := range 3 {
				rot[c*4+r] = col[r] / scale[c]
			}
		}
	}
	return [3]float64{m[12], m[13], m[14]}, rot, scale
}
