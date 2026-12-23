package blendhair

// Particles rendered as an object or a collection. This file was written from Blender's manual (Physics > Particles > Render > Object and Collection) and from the world matrices Blender 5.2 gives the copies it instances (Depsgraph.object_instances) for the fixture testdata/gen/make_instances.py makes, matched against each particle's location, rotation and size and the copied objects' world transforms, together with files saved with each option set, and for hair those testdata/gen/make_hair_instances.py records, matched against the hairs' keys and the emitter's normals; no Blender source was read to write it.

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

// Instances returns the copies system s makes on the particles sh shows, each in the particle's frame: at its place, turned by its rotation and scaled by its size (see copies).
func (s *System) Instances(sh *Shown) []Instance {
	frames := make([]blend.Mat4, len(sh.Index))
	for k := range sh.Index {
		p, q, size := sh.Positions[k], sh.Rotations[k], float64(sh.Size[k])
		frames[k] = polymesh.Translate([3]float64{float64(p[0]), float64(p[1]), float64(p[2])}).Mul(polymesh.Quat(float64(q[1]), float64(q[2]), float64(q[3]), float64(q[0]))).Mul(polymesh.Scale([3]float64{size, size, size}))
	}
	return s.copies(sh.Index, frames)
}

// HairInstances returns the copies hair system s, grown from mesh m of an object at world transform world, makes on its hairs (see copies), and how many hairs it leaves out as Strands does. A hair's frame is at its root, turned so that its X axis runs along the hair, from root to tip, its Y axis lies along the emitter's surface, at right angles to the hair and to the surface's world normal at the root (Y = normal × X), and its Z axis is X × Y, and scaled by Size times the hair's length from root to tip in world space. The normal is the face's, or on a face shaded smooth its corners' vertex normals mixed by the root's weights, taken into world space as a normal; the root's weights are where the hair grew, so a root moved in Particle Edit mode keeps the normal it was combed from.
func (s *System) HairInstances(m *blend.Mesh, world blend.Mat4) ([]Instance, int) {
	faces, src := faceCorners(m)
	var vn [][3]float32
	var index []int
	var frames []blend.Mat4
	skipped := 0
	for i, p := range s.Particles {
		if len(p.Keys) < 2 || p.Face < 0 || p.Face >= len(faces) {
			skipped++
			continue
		}
		root, x, y, z, ok := frame(m, faces[p.Face], p.Weights)
		if !ok {
			skipped++
			continue
		}
		key := func(k [3]float32) [3]float64 {
			var c [3]float64
			for a := range 3 {
				c[a] = root[a] + float64(k[0])*x[a] + float64(k[1])*y[a] + float64(k[2])*z[a]
			}
			return world.Point(c)
		}
		base, tip := key(p.Keys[0]), key(p.Keys[len(p.Keys)-1])
		along := sub(tip, base)
		length := math.Sqrt(along[0]*along[0] + along[1]*along[1] + along[2]*along[2])
		n := z
		if f := src[p.Face]; f >= len(m.SharpFaces) || !m.SharpFaces[f] {
			if vn == nil {
				vn = m.VertexNormals()
			}
			n = [3]float64{}
			for c, v := range faces[p.Face] {
				for a := range 3 {
					n[a] += float64(p.Weights[c]) * float64(vn[v][a])
				}
			}
		}
		ax := unit(along)
		ay := unit(cross(world.Normal(n), ax))
		if length == 0 || ay == ([3]float64{}) {
			skipped++
			continue
		}
		az := cross(ax, ay)
		turn := blend.Mat4{ax[0], ax[1], ax[2], 0, ay[0], ay[1], ay[2], 0, az[0], az[1], az[2], 0, base[0], base[1], base[2], 1}
		size := s.Size * length
		index = append(index, i)
		frames = append(frames, turn.Mul(polymesh.Scale([3]float64{size, size, size})))
	}
	return s.copies(index, frames), skipped
}

// copies returns the copies system s makes on particles index in their frames, the frame of particle index[k] being frames[k]. A copy of one object is turned by the object's world rotation (Rotate) or else by particleAxes, scaled by the object's world scale (Scale) and moved by its world location (Global); a whole collection is copied as it stands in the world, around its offset, whatever those say. A system that copies nothing makes no copies.
func (s *System) copies(index []int, frames []blend.Mat4) []Instance {
	in := s.Instancing
	if in == nil || len(in.Objects) == 0 {
		return nil
	}
	var out []Instance
	for k, i := range index {
		frame := frames[k]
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
