package sceneclothedit2

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// tubeParam is the fraction of prim i's tube length nearest (x, y, z), on the tube or, for a mirrored primitive, on whichever of it and its reflection is nearer.
func (f *SculptField) tubeParam(i int, x, y, z float64) float64 {
	p := &f.Prims[i]
	t, d := p.Tube.ParamAt(x, y, z)
	if p.MirrorAxis != "" {
		q := [3]float64{x, y, z}
		ax := scenesculpt.AxisIdx(p.MirrorAxis)
		q[ax] = -q[ax]
		if tm, dm := p.Tube.ParamAt(q[0], q[1], q[2]); dm < d {
			t = tm
		}
	}
	return t
}

// primColorAt is primitive i's own linear colour at (x, y, z): its colour, or its ramp's or trim's there.
func (f *SculptField) primColorAt(i int, x, y, z float64) [3]float64 {
	if c, ok := f.eyeColor(i, [3]float64{x, y, z}); ok {
		return c
	}
	pc := f.Prims[i].Color
	if tb := f.Prims[i].Tube; tb != nil && tb.Colors != nil {
		pc = tb.Colors.At(f.tubeParam(i, x, y, z))
	}
	if r := f.Prims[i].Tint; r != nil {
		c := f.rampAt(i, r, [3]float64{x, y, z})
		pc = math3d.Vec4{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2]), W: 1}
	}
	if tr := f.Prims[i].Trim; tr != nil {
		if s := float32(tr.Share(f.trimDepth(i, x, y, z))); s > 0 {
			pc = math3d.Vec4{X: pc.X + (tr.Color.X-pc.X)*s, Y: pc.Y + (tr.Color.Y-pc.Y)*s, Z: pc.Z + (tr.Color.Z-pc.Z)*s, W: 1}
		}
	}
	c := [3]float64{float64(pc.X), float64(pc.Y), float64(pc.Z)}
	if len(f.Prims[i].Coats) > 0 {
		return f.coatColor(i, [3]float64{x, y, z}, c)
	}
	return c
}

// blendColorAt is blendColor at (x, y, z) in sculpt space, where a tube with a colour ramp gives the ramp's colour at the nearest point of its length.
func (f *SculptField) BlendColorAt(w []float64, x, y, z float64) [3]float64 {
	var c [3]float64
	for i, wi := range w {
		if wi == 0 {
			continue
		}
		pc := f.primColorAt(i, x, y, z)
		c[0] += wi * pc[0]
		c[1] += wi * pc[1]
		c[2] += wi * pc[2]
	}
	return c
}

// rampPoint takes p back to where primitive i was written, for the gradient or the glow it wears: before the deforms, and for its own one (own) on a reflection, back across the mirror.
func (f *SculptField) rampPoint(i int, own bool, p [3]float64) [3]float64 {
	if f.deform != nil {
		p[0], p[1], p[2] = f.deform.Inv(p[0], p[1], p[2])
	}
	if g := f.Prims[i].Group; g >= 0 {
		if d := f.Groups[g].Deform; d != nil {
			p[0], p[1], p[2] = d.Inv(p[0], p[1], p[2])
		}
	}
	if own {
		if a := f.reflected(i, p); a >= 0 {
			p[a] = -p[a]
		}
	}
	return p
}

// rampAt is the value at p of the ramp r that primitive i wears, across its lobes too.
func (f *SculptField) rampAt(i int, r *scenesculpt.SculptRamp, p [3]float64) [3]float64 {
	q := f.rampPoint(i, r.Space.Own, p)
	v := r.At(q)
	if cp := &f.Prims[i]; r.Edged() && cp.Panels() != nil {
		if !r.Space.Own {
			q = f.rampPoint(i, true, p)
		}
		v = r.Across(v, cp.Turn(q[0], q[1], q[2]))
	}
	return v
}

// HasGradients reports whether a painting primitive wears a gradient, a glow or a surface that lets its light through unevenly, its own or its material's, or an ornament: the sculpts whose baked maps carry their light, and what else of their paints differs, texel by texel.
func (f *SculptField) HasGradients() bool {
	for i := range f.Prims {
		if cp := &f.Prims[i]; cp.Paints && (cp.Tint != nil || cp.Light != nil || cp.Glow != nil || cp.Inlay() != nil || f.glowsWithin(i)) {
			return true
		}
	}
	return false
}

// glowsWithin reports whether the light primitive i gives off comes from inside its surface and shows through it unevenly.
func (f *SculptField) glowsWithin(i int) bool {
	cp := &f.Prims[i]
	m := &f.Materials[cp.Mat]
	return m.Look != nil && m.Look.Kind.Glows() && (cp.Light != nil || cp.Glow != nil || m.Mat.Emissive != (math3d.Vec3{}))
}

// HasPanelShade reports whether a gradient fades across the lobes of what wears it, steeply enough to show the seams of a small map.
func (f *SculptField) HasPanelShade() bool {
	return slices.ContainsFunc(f.Prims, func(cp scenesculpt.CompiledPrim) bool {
		return cp.Paints && (cp.Tint.Edged() || cp.Light.Edged()) && cp.Panels() != nil
	})
}

// HasLight reports whether a sculpt with gradients gives off any light.
func (f *SculptField) HasLight() bool {
	if !f.HasGradients() {
		return false
	}
	for i := range f.Prims {
		if cp := &f.Prims[i]; cp.Paints && (cp.Light != nil || cp.Glow != nil || f.Materials[cp.Mat].Mat.Emissive != (math3d.Vec3{})) {
			return true
		}
	}
	return false
}

// GlossVaries reports whether the materials painting primitives use differ in roughness or metalness, which a map has to carry for an edge between them to run through the triangles rather than along them.
func (f *SculptField) GlossVaries() bool {
	used := f.UsedMaterials()
	for _, m := range used[1:] {
		if a, b := &f.Materials[used[0]].Mat, &f.Materials[m].Mat; a.Roughness != b.Roughness || a.Metallic != b.Metallic {
			return true
		}
	}
	return false
}

// primLightAt is the linear light primitive i gives off at p: its gradient's, or its material's emissive, and its lamp's.
func (f *SculptField) primLightAt(i int, p [3]float64) [3]float64 {
	cp := &f.Prims[i]
	e := f.Materials[cp.Mat].Mat.Emissive
	l := [3]float64{float64(e.X), float64(e.Y), float64(e.Z)}
	if cp.Light != nil {
		l = f.rampAt(i, cp.Light, p)
	}
	if cp.Glow != nil {
		g := cp.Glow.At(f.rampPoint(i, cp.Glow.Own, p))
		for c := range 3 {
			l[c] += g[c]
		}
	}
	if f.glowsWithin(i) {
		q := f.rampPoint(i, true, p)
		g := cp.Grain(q[0], q[1], q[2])
		in := scenelook.Point{P: [3]float64{g.Q[0], g.Q[1], g.Long}, Along: g.Along, Base: f.primColorAt(i, p[0], p[1], p[2])}
		if cp.Tube != nil && cp.Tube.Colors != nil {
			in.Along = -1
		}
		k := f.Materials[cp.Mat].Look.Glow(&in, l)
		for c := range 3 {
			l[c] *= k
		}
	}
	return l
}

// blendLightAt is the light at p on the surface sf, whose colour weights there are w. A paint that says nothing of light lets that of what it covers shine through, tinted by its own colour: ground is room for the weights under those, and keep and minK are what w was folded with.
func (f *SculptField) blendLightAt(sf *SculptField, keep *scenesculpt.SculptKeep, p [3]float64, minK float64, w, ground []float64) [3]float64 {
	through := [3]float64{1, 1, 1}
	under := w
	for i, wi := range w {
		if wi == 0 || !f.Prims[i].Sheer {
			continue
		}
		c := f.primColorAt(i, p[0], p[1], p[2])
		for a := range 3 {
			through[a] -= wi * (1 - min(c[a], 1))
		}
		if len(under) == 0 || &under[0] != &ground[0] {
			under = ground
			sf.BlendOf(keep, p[0], p[1], p[2], minK, ground, nil, scenesculpt.BlendLight)
		}
	}
	var l [3]float64
	for i, wi := range under {
		if wi == 0 {
			continue
		}
		e := f.primLightAt(i, p)
		for a := range 3 {
			l[a] += wi * e[a]
		}
	}
	for a := range 3 {
		l[a] *= max(through[a], 0)
	}
	return l
}

// LightAt is the light the surface sf gives off at p in sculpt space, folding the primitives keep lists (nil for all); w and ground are room for a weight of every primitive.
func (f *SculptField) LightAt(sf *SculptField, keep *scenesculpt.SculptKeep, p [3]float64, w, ground []float64) [3]float64 {
	sf.BlendOf(keep, p[0], p[1], p[2], 0, w, nil, scenesculpt.BlendColour)
	return f.blendLightAt(sf, keep, p, 0, w, ground)
}
