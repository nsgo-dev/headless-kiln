package blendhair

// Particle systems and their hair. This file was written from Blender's manual (Physics > Particles > Hair) and from the hair paths Blender 5.2 draws for the fixture testdata/gen/make_hair.py makes, read through ParticleSystem.co_hair, together with files saved with each setting changed and files with single hair keys moved, which showed the settings' stored values, the face frame a hair grows in and the weights its keys are interpolated with; no Blender source was read to write it.

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Stored settings of a particle system, as saving files from Blender with each option set shows them.
const (
	// ParticleSettings.type: an emitter and hair; a fluid domain's liquid particles were seen as 4.
	TypeEmitter = 0
	TypeHair    = 2
	// ParticleSettings.ren_as
	RenderNone       = 0
	RenderHalo       = 1
	RenderPath       = 6
	RenderObject     = 7
	RenderCollection = 8
	// ParticleSettings.flag: unborn and dead particles shown, and B-Spline interpolation of the hair keys.
	settingsUnborn  = 0x20
	settingsDead    = 0x40
	settingsBSpline = 0x400
	// ParticleSystem.flag: the hair is simulated by hair dynamics, and the hair has been edited in Particle Edit mode, without which Blender grows it anew from its distribution and ignores the keys the file stores.
	systemDynamics = 0x4
	systemEdited   = 0x800
	// maxSteps is the most Render Steps Blender takes.
	maxSteps = 20
)

// Modifiers evaluates the Particle System modifier on a mesh, which leaves the mesh as it is: its hair is drawn apart (System.Strands); the Particle Instance modifier, which copies the mesh onto another object's particles; and the Explode modifier, which needs what the file does not keep (explode).
var Modifiers = map[string]func(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error){
	"particlesystem":   func(_ *blend.Object, m *blend.Mesh, _ blend.Modifier) (*blend.Mesh, error) { return m, nil },
	"particleinstance": particleInstance,
	"explode":          explode,
}

// cardinalTension is the tension of the cardinal spline Blender draws hair through its keys with, 0.5 being Catmull-Rom's, fitted to the paths Blender draws for single keys moved.
const cardinalTension = 0.71

// System is one particle system of a mesh object as its Particle System modifier stores it.
type System struct {
	// Name is the particle system's name.
	Name string
	// Type is the kind of system, such as TypeEmitter or TypeHair, and Hair whether it is TypeHair.
	Type int
	Hair bool
	// Render is how it renders, ParticleSettings.ren_as: RenderPath for hair drawn as strands, RenderNone for nothing, RenderObject and RenderCollection for copies of an object or a collection's objects (Instancing), others for halos or lines.
	Render int
	// Instancing is what a system rendered as an object or a collection copies onto its particles, nil for other systems.
	Instancing *Instancing
	// Edited is whether its hair was edited in Particle Edit mode, so the file stores the hair Blender draws; Blender grows unedited hair anew from its seeded distribution.
	Edited bool
	// Dynamics is whether hair dynamics simulate it, and Children whether it grows child hairs around its own.
	Dynamics bool
	Children bool
	// BSpline is whether its keys are interpolated with a B-spline instead of the cardinal spline through them.
	BSpline bool
	// Steps is its Render Steps: each hair is drawn with 2^Steps segments.
	Steps int
	// Material is the object's material slot it renders with, from 1.
	Material int
	// Particles are the hairs the file stores, nil for an unedited system that has never been edited.
	Particles []Particle
	// Count is the number of particles an emitter emits, from frame Start to frame End, each living Lifetime frames; RandomLifetime and RandomSize are how much their lifetimes and sizes vary at random from Lifetime and Size.
	Count                int
	Start, End, Lifetime float64
	Size                 float64
	RandomLifetime       float64
	RandomSize           float64
	// ShowUnborn and ShowDead are whether the emitter shows its particles before they are born and after they die.
	ShowUnborn, ShowDead bool
	// Cache is the system's point cache (blendsim.Open reads it).
	Cache blend.Value
}

// Particle is one hair as the file stores it.
type Particle struct {
	// Face indexes the faces of the emitter mesh as Blender's particles number them (see faceCorners), and Weights are the root's weights at that face's corners.
	Face    int
	Weights [4]float32
	// Keys are the hair's keys in the space of its face (see Strands), root first.
	Keys [][3]float32
}

// ReadSystem returns the particle system of Particle System modifier md, nil when it has none.
func ReadSystem(md blend.Modifier) *System {
	ps := md.Value.Get("psys")
	if !ps.Valid() {
		return nil
	}
	part := ps.Get("part")
	s := &System{Name: ps.String("name")}
	flag := ps.Int("flag")
	s.Edited, s.Dynamics = flag&systemEdited != 0, flag&systemDynamics != 0
	if part.Valid() {
		s.Type = int(part.Int("type"))
		s.Hair = s.Type == TypeHair
		s.Render = int(part.Int("ren_as"))
		s.Children = part.Int("childtype") != 0
		s.BSpline = part.Int("flag")&settingsBSpline != 0
		s.Steps = min(max(int(part.Int("ren_step")), 0), maxSteps)
		s.Material = int(part.Int("omat"))
		s.Count = int(part.Int("totpart"))
		s.Start, s.End, s.Lifetime = part.Float("sta"), part.Float("end"), part.Float("lifetime")
		s.Size, s.RandomLifetime, s.RandomSize = part.Float("size"), part.Float("randlife"), part.Float("randsize")
		s.ShowUnborn, s.ShowDead = part.Int("flag")&settingsUnborn != 0, part.Int("flag")&settingsDead != 0
	}
	if s.Render == RenderObject || s.Render == RenderCollection {
		s.Instancing = readInstancing(md, part, s.Render)
	}
	s.Cache = ps.Get("pointcache")
	for _, p := range ps.Elems("particles") {
		q := Particle{Face: int(p.Int("num"))}
		for i, w := range p.Floats("fuv") {
			if i < len(q.Weights) {
				q.Weights[i] = float32(w)
			}
		}
		for _, k := range p.Elems("hair") {
			if co := k.Floats("co"); len(co) == 3 {
				q.Keys = append(q.Keys, [3]float32{float32(co[0]), float32(co[1]), float32(co[2])})
			}
		}
		s.Particles = append(s.Particles, q)
	}
	return s
}

// Strands are hair strands at the points Blender draws them through, in their object's space.
type Strands struct {
	// Offsets bounds the strands' points: strand c has points Offsets[c] up to Offsets[c+1].
	Offsets   []int32
	Positions [][3]float32
	// Skipped counts the hairs left out: those with fewer than two keys, or on a face mesh does not have or one with no area.
	Skipped int
}

// Strands returns the hairs of system s grown from mesh m, the emitter's mesh where the particle system modifier is evaluated. A hair is drawn with 2^Steps segments over its keys, uniformly in the key index, through the keys on the cardinal spline of tension cardinalTension, or near them on the uniform cubic B-spline, either with the first and last key repeated to bound the ends. Its keys are in the frame of its face: the root, where the face's corners meet with Weights, at the origin, Y along the face's first edge, from its first corner to its second, Z along the normal of its first three corners and X their cross product, Y × Z.
func (s *System) Strands(m *blend.Mesh) *Strands {
	out := &Strands{Offsets: []int32{0}}
	faces, _ := faceCorners(m)
	segs := 1 << s.Steps
	weight := cardinal
	if s.BSpline {
		weight = bspline
	}
	for _, p := range s.Particles {
		if len(p.Keys) < 2 || p.Face < 0 || p.Face >= len(faces) {
			out.Skipped++
			continue
		}
		root, x, y, z, ok := frame(m, faces[p.Face], p.Weights)
		if !ok {
			out.Skipped++
			continue
		}
		n := len(p.Keys)
		key := func(i int) [3]float64 {
			k := p.Keys[min(max(i, 0), n-1)]
			return [3]float64{float64(k[0]), float64(k[1]), float64(k[2])}
		}
		for st := 0; st <= segs; st++ {
			u := float64(st) * float64(n-1) / float64(segs)
			i := min(int(u), n-2)
			w := weight(u - float64(i))
			var c [3]float64
			for j := range 4 {
				k := key(i - 1 + j)
				for a := range 3 {
					c[a] += w[j] * k[a]
				}
			}
			var pt [3]float32
			for a := range 3 {
				pt[a] = float32(root[a] + c[0]*x[a] + c[1]*y[a] + c[2]*z[a])
			}
			out.Positions = append(out.Positions, pt)
		}
		out.Offsets = append(out.Offsets, int32(len(out.Positions)))
	}
	return out
}

// cardinal returns the weights of four consecutive keys at t between the middle two on the cardinal spline of tension cardinalTension.
func cardinal(t float64) [4]float64 {
	c, t2, t3 := cardinalTension, t*t, t*t*t
	return [4]float64{-c*t + 2*c*t2 - c*t3, 1 + (c-3)*t2 + (2-c)*t3, c*t + (3-2*c)*t2 + (c-2)*t3, -c*t2 + c*t3}
}

// bspline returns the weights of four consecutive keys at t between the middle two on the uniform cubic B-spline.
func bspline(t float64) [4]float64 {
	t2, t3 := t*t, t*t*t
	return [4]float64{(1 - 3*t + 3*t2 - t3) / 6, (4 - 6*t2 + 3*t3) / 6, (1 + 3*t + 3*t2 - 3*t3) / 6, t3 / 6}
}

// faceCorners returns the vertices of mesh m's faces as Blender's particles number them, and the face of m each one is or is part of: a triangle as it is, a quad as it is unless vertex 0 is its third or fourth corner, when it starts from its third corner instead, and a larger face as the triangles Blender draws it with, each one face.
func faceCorners(m *blend.Mesh) (out [][]int32, src []int) {
	for f := 0; f+1 < len(m.FaceOffsets); f++ {
		a, b := m.Face(f)
		cv := m.CornerVerts[a:b]
		switch len(cv) {
		case 3:
			out, src = append(out, cv), append(src, f)
		case 4:
			if cv[2] == 0 || cv[3] == 0 {
				cv = []int32{cv[2], cv[3], cv[0], cv[1]}
			}
			out, src = append(out, cv), append(src, f)
		default:
			for _, t := range m.Triangles(f) {
				out, src = append(out, []int32{m.CornerVerts[t[0]], m.CornerVerts[t[1]], m.CornerVerts[t[2]]}), append(src, f)
			}
		}
	}
	return out, src
}

// frame returns the root of a hair on the face of vertices vs at weights w, and the X, Y and Z axes of the face's frame; false for a face with no area or a vertex m does not have.
func frame(m *blend.Mesh, vs []int32, w [4]float32) (root, x, y, z [3]float64, ok bool) {
	pos := func(i int) ([3]float64, bool) {
		if vs[i] < 0 || int(vs[i]) >= len(m.Positions) {
			return [3]float64{}, false
		}
		p := m.Positions[vs[i]]
		return [3]float64{float64(p[0]), float64(p[1]), float64(p[2])}, true
	}
	var v [4][3]float64
	for i := range vs {
		if v[i], ok = pos(i); !ok {
			return
		}
		for a := range 3 {
			root[a] += float64(w[i]) * v[i][a]
		}
	}
	e1, e2 := sub(v[1], v[0]), sub(v[2], v[0])
	y, z = unit(e1), unit(cross(e1, e2))
	if y == ([3]float64{}) || z == ([3]float64{}) {
		return root, x, y, z, false
	}
	return root, cross(y, z), y, z, true
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// unit returns a scaled to length 1, or zero when it has no length.
func unit(a [3]float64) [3]float64 {
	l := math.Sqrt(a[0]*a[0] + a[1]*a[1] + a[2]*a[2])
	if l == 0 {
		return [3]float64{}
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}
