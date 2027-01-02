package scenefeather

import (
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneeyes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneplume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// resolution is what the feathers' group is sampled at where something asks: their mesh is their own.
const resolution = 128

// Complete is doc with what its eyes (sceneeyes.Complete) and its feathers leave out filled in: feathers without a group get a group of surfaces of their own, and those without a material the sheen of feathers. A document without either comes back as it is, and so does one that is complete.
func Complete(doc *scenesculpt.SculptDoc) *scenesculpt.SculptDoc {
	doc = sceneeyes.Complete(doc)
	if doc == nil || !slices.ContainsFunc(doc.Primitives, func(p scenesculpt.SculptPrimitive) bool {
		return Is(&p) && (strings.TrimSpace(p.Group) == "" || strings.TrimSpace(p.Material) == "")
	}) {
		return doc
	}
	d := *doc
	d.Primitives = slices.Clone(doc.Primitives)
	group, material := "", ""
	for i := range d.Primitives {
		p := &d.Primitives[i]
		if !Is(p) {
			continue
		}
		if strings.TrimSpace(p.Group) == "" {
			if group == "" {
				group = sceneeyes.Free("feathers", func(n string) bool {
					return slices.ContainsFunc(d.Groups, func(g scenesculpt.SculptGroup) bool { return strings.TrimSpace(g.Name) == n })
				})
				res, none := resolution, 0
				d.Groups = append(slices.Clip(d.Groups), scenesculpt.SculptGroup{Name: group, Surface: "separate", Shells: "member", Resolution: &res, Smooth: &none})
			}
			p.Group = group
		}
		if strings.TrimSpace(p.Material) == "" {
			if material == "" {
				material = sceneeyes.Free("feather", func(n string) bool {
					return slices.ContainsFunc(d.Materials, func(m scenesculpt.SculptMaterial) bool { return strings.TrimSpace(m.Name) == n })
				})
				rough, zero := .66, 0.0
				d.Materials = append(slices.Clip(d.Materials), scenesculpt.SculptMaterial{Name: material, Color: doc.Color, Roughness: &rough, Metallic: &zero, CurvatureRoughness: &zero})
			}
			p.Material = material
		}
	}
	return &d
}

// Vanes are feathers as a sculpt's surfaces see them: Axis is the mirror axis their reflection is across, -1 for none, and Deforms what bends the sculpt after they were laid, the innermost first.
type Vanes struct {
	*sceneplume.Plumage
	Axis    int
	Deforms []*scenesculpt.CompiledDeform
}

func v3(p vec) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

// Mesh is every vane and its reflection, bent as the sculpt is.
func (v *Vanes) Mesh() render3d.Mesh {
	pos, nrm, idx := v.Plumage.Mesh()
	m := render3d.Mesh{Indices: slices.Clone(idx), Positions: make([]math3d.Vec3, len(pos)), Normals: make([]math3d.Vec3, len(pos))}
	for i := range pos {
		m.Positions[i], m.Normals[i] = v3(pos[i]), v3(nrm[i])
	}
	if v.Axis >= 0 {
		m = scenesculpt.WithReflection(m, v.Axis)
	}
	if len(v.Deforms) > 0 {
		v.bend(&m)
	}
	return m
}

func (v *Vanes) bend(m *render3d.Mesh) {
	at := make([]vec, len(m.Positions))
	for i, p := range m.Positions {
		q := scenecore3.V64(p)
		for _, d := range v.Deforms {
			q = d.Fwd(q)
		}
		at[i], m.Positions[i] = q, v3(q)
	}
	sum := make([]vec, len(at))
	for t := 0; t < len(m.Indices); t += 3 {
		a, b, c := m.Indices[t], m.Indices[t+1], m.Indices[t+2]
		n := scenecore3.Cross3(sub(at[b], at[a]), sub(at[c], at[a]))
		for _, k := range []uint32{a, b, c} {
			sum[k] = add(sum[k], n)
		}
	}
	for i, n := range sum {
		if scenesculpt.Norm3(n) > 0 {
			m.Normals[i] = v3(scenesculpt.Unit3(n))
		}
	}
}

// Normal is the normal the maps store at p, a place of the surface that looks along n, for texels of a size: that of the vane with its curve, its shaft and its barbs, all of which the mesh leaves out.
func (v *Vanes) Normal(p, n vec, texel float64) vec {
	q := p
	for i := len(v.Deforms) - 1; i >= 0; i-- {
		q[0], q[1], q[2] = v.Deforms[i].Inv(q[0], q[1], q[2])
	}
	bent := func(q vec) vec {
		for _, d := range v.Deforms {
			q = d.Fwd(q)
		}
		return q
	}
	const h = 1e-4
	flat := n
	if len(v.Deforms) > 0 {
		for k := range flat {
			a, b := q, q
			a[k], b[k] = a[k]-h, b[k]+h
			flat[k] = scenecore3.Dot3(sub(bent(b), bent(a)), n)
		}
		flat = scenesculpt.Unit3(flat)
	}
	flip := v.Axis >= 0 && v.Written(p)[v.Axis] != q[v.Axis]
	at := q
	if flip {
		at[v.Axis], flat[v.Axis] = -at[v.Axis], -flat[v.Axis]
	}
	out := v.Plumage.Normal(at, flat, texel)
	if flip {
		out[v.Axis] = -out[v.Axis]
	}
	if len(v.Deforms) == 0 {
		return out
	}
	t := scenecore3.Cross3(out, vec{1, 0, 0})
	if math.Abs(out[0]) > .8 {
		t = scenecore3.Cross3(out, vec{0, 1, 0})
	}
	u := scenecore3.Cross3(out, t)
	along := func(t vec) vec {
		return sub(bent(add(q, scenesculpt.Scale3(t, h))), bent(add(q, scenesculpt.Scale3(t, -h))))
	}
	if out = scenecore3.Cross3(along(t), along(u)); scenecore3.Dot3(out, n) < 0 {
		out = scenesculpt.Scale3(out, -1)
	}
	return scenesculpt.Unit3(out)
}

// Written takes p on the sculpt's surface back to where the feathers were laid, across the mirror when it is on the reflection.
func (v *Vanes) Written(p vec) vec {
	for i := len(v.Deforms) - 1; i >= 0; i-- {
		p[0], p[1], p[2] = v.Deforms[i].Inv(p[0], p[1], p[2])
	}
	if v.Axis < 0 {
		return p
	}
	q := p
	q[v.Axis] = -q[v.Axis]
	if math.Abs(v.Dist(q)) < math.Abs(v.Dist(p)) {
		return q
	}
	return p
}
