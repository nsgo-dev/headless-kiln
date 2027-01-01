package sceneclothedit2

import (
	"errors"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
)

// conformPanel samples the solid before cp (through snapper's target, the main solid without detail) over cp's panel's box widened by the margin, then shrinks the box to the cells the sheet can reach.
func conformPanel(cp *scenesculpt.CompiledPrim, snapper *snapContext, field string, gap float64) error {
	if err := scenesculpt.CheckFinite(field, gap); err != nil {
		return err
	}
	t, err := snapper.Target(&scenesculpt.ResolvedSnap{Field: field, To: -1})
	if err != nil {
		return err
	}
	pn := cp.Panel
	var span float64
	for c := range 3 {
		span = math.Max(span, pn.Hi[c]-pn.Lo[c])
	}
	margin := scenesculpt.SculptConformMargin*span + math.Abs(gap)/pn.Scale
	b := &scenesculpt.PanelBody{Cell: (span + 2*margin) / (scenesculpt.SculptConformMaxSide - 1), Gap: gap / pn.Scale, Inv: 1 / math.Sqrt(1+3*scenesculpt.Sq(pn.Lip))}
	for _, w := range pn.Wrap {
		b.Band = math.Max(b.Band, w[0])
	}
	if pn.Wrap == nil {
		for _, c := range pn.Poly {
			b.Band = math.Max(b.Band, math.Max(math.Abs(c[0]), math.Abs(c[1])))
		}
	}
	b.Band = scenesculpt.SculptConformBand*b.Band + math.Abs(gap)/pn.Scale
	for c := range 3 {
		b.Org[c] = pn.Lo[c] - margin
		b.Dims[c] = max(2, int(math.Ceil((pn.Hi[c]-pn.Lo[c]+2*margin)/b.Cell))+1)
	}
	b.Vals = make([]float64, b.Dims[0]*b.Dims[1]*b.Dims[2])
	// Each z slice is its own goroutine's, writing only its own samples, so the grid is the same however they are scheduled.
	var wg sync.WaitGroup
	for z := range b.Dims[2] {
		wg.Go(func() {
			for y := range b.Dims[1] {
				for x := range b.Dims[0] {
					q := [3]float64{b.Org[0] + float64(x)*b.Cell, b.Org[1] + float64(y)*b.Cell, b.Org[2] + float64(z)*b.Cell}
					b.Vals[(z*b.Dims[1]+y)*b.Dims[0]+x] = t.Sdf(cp.World(q)) / pn.Scale
				}
			}
		})
	}
	wg.Wait()
	pn.Body = b
	if !pn.ConformBounds() {
		return scenesculpt.SculptFieldErrFix(field, "move the panel's pos or wrap onto the body, or change conform", "the sheet %v m off the solid built so far never meets the panel's outline", gap)
	}
	return nil
}

// layBody is the solid a band or a beard lies on: the primitives its on names, with the cuts in them, and the group they are of, -1 for none.
type layBody struct {
	solid *coverSolid
	on    []int32
	group int32
}

// layBodyOf resolves on for a band or beard in primitive src. A body that is one of a mirrored pair is read as the file writes it, and what lies on it is mirrored with it, while one that spans the mirror plane is read whole.
func layBodyOf(doc *scenesculpt.SculptDoc, prims []scenesculpt.CompiledPrim, groups []scenesculpt.CompiledGroup, src int, srcs []int, groupByName map[string]int, name, what, field string) (*layBody, error) {
	if strings.TrimSpace(name) == "" {
		return nil, scenesculpt.SculptFieldErrFix(field, "name the primitive or group it goes on: give that a name, and set on to it", "a %s needs the body it lies on", what)
	}
	on, g, err := scenesculpt.BodyTarget(doc, field, name, what, src, srcs, groupByName)
	if err != nil {
		return nil, err
	}
	b := &layBody{on: on, group: int32(g)}
	f := &SculptField{Prims: prims[:len(prims):len(prims)], Groups: slices.Clone(groups), noDetail: true}
	if g >= 0 {
		b.on = slices.Clone(groups[g].Members)
		switch {
		case len(b.on) == 0:
			return nil, scenesculpt.SculptFieldErrFix(field, "move the "+what+" after the group's members", "group %q has no members before this %s, so there is nothing to lie on yet", groups[g].Name, what)
		case groups[g].Op != "union":
			return nil, scenesculpt.SculptFieldErrFix(field, "name the solid it changes", "group %q is a %s, not a solid", groups[g].Name, groups[g].Op)
		}
		b.solid = coverSolidOf(f, b.on, b.group, true)
	} else {
		b.group = prims[on[0]].Group
		b.solid = coverSolidOf(f, on, b.group, false)
	}
	if pairAxis(prims, b.on) >= 0 {
		b.solid.half = true
		b.solid.bound()
	}
	return b, nil
}

// refuseLayKeys refuses the keys of a band and a beard on any other shape.
func refuseLayKeys(p *scenesculpt.SculptPrimitive, field func(parts ...any) string) error {
	for _, k := range []struct {
		key, shapes string
		set         bool
	}{{"on", "a band or a beard", p.On != ""}, {"around", "a band", p.Around != nil}, {"line", "a beard", p.Line != nil}, {"tips", "a beard", p.Tips != nil}, {"tufts", "a beard", p.Tufts != nil}, {"fullness", "a beard", p.Fullness != nil}} {
		if k.set {
			return scenesculpt.SculptFieldErr(field(k.key), "only %s has %s, not a %s", k.shapes, k.key, p.Shape)
		}
	}
	return nil
}

// layPrim compiles the band or beard p onto its body.
func layPrim(cp *scenesculpt.CompiledPrim, doc *scenesculpt.SculptDoc, p *scenesculpt.SculptPrimitive, xf *scenesculpt.RepeatXform, b *layBody, field func(parts ...any) string, op string) error {
	band := cp.Shape == "band"
	if op != "union" && !(band && op == "paint") {
		return scenesculpt.SculptFieldErrFix(field("op"), "drop op, or use paint to only colour the body along a band", "a %s is laid over a body, so it is not a %s", cp.Shape, op)
	}
	for _, k := range []struct {
		key string
		set bool
	}{
		{"snap", p.Snap != nil}, {"radius", p.Radius != 0}, {"radii", p.Radii != [3]float64{}}, {"size", p.Size != [3]float64{}}, {"a", p.A != [3]float64{}}, {"b", p.B != [3]float64{}}, {"tubeRadius", p.TubeRadius != 0},
		{"pos", !band && p.Pos != [3]float64{}}, {"rot", !band && p.Rot != [3]float64{}},
		{"line", band && p.Line != nil}, {"tips", band && p.Tips != nil}, {"tufts", band && p.Tufts != nil}, {"fullness", band && p.Fullness != nil}, {"around", !band && p.Around != nil},
	} {
		if k.set {
			fix := "drop " + k.key + ": its body, pos, rot, width and thickness give a band its shape"
			if !band {
				fix = "drop " + k.key + ": its body, line, tips and thickness give a beard its shape"
			}
			return scenesculpt.SculptFieldErrFix(field(k.key), fix, "a %s takes no %s", cp.Shape, k.key)
		}
	}
	if b.group >= 0 && b.group != cp.Group && len(doc.Groups[b.group].Deform) > 0 {
		return scenesculpt.SculptFieldErrFix(field("on"), "put the "+cp.Shape+" in the same group, which then bends both", "group %q has a deform, which would move the body away from under the %s", doc.Groups[b.group].Name, cp.Shape)
	}
	scale := 1.0
	at := func(q [3]float64) [3]float64 { return q }
	rot := scenesculpt.SculptRotation(p.Rot)
	if xf != nil {
		scale, at = xf.InternalLength(1), xf.Point
		if xf.Geom && xf.Rotated {
			rot = scenesculpt.MulMat3(xf.R, rot)
		}
	}
	if err := scenesculpt.CheckFinite(field("thickness"), p.Thickness, p.Roll); err != nil {
		return err
	}
	s := b.solid
	// A layer reads its body only near its surface, where it is a few thicknesses deep.
	var size float64
	for k := range 3 {
		size = max(size, s.hi[k]-s.lo[k])
	}
	side := max(.75*p.Thickness*scale, size/256)
	s.divide(side)
	var lay scenelay.Layer
	var err error
	if band {
		if p.Width.Keys != nil {
			return scenesculpt.SculptFieldErrFix(field("width"), "give the width as one number", "a band is as wide all along")
		}
		if err := scenesculpt.CheckFinite(field("width"), p.Width.Num); err != nil {
			return err
		}
		if p.Around != nil {
			if err := scenesculpt.CheckFinite(field("around"), p.Around[:]...); err != nil {
				return err
			}
		}
		cp.Pos = at(p.Pos)
		cp.Rotated, cp.Rot = true, rot
		lay, err = scenelay.NewBand(s.dist, s.lo, s.hi, cp.Pos, rot, p.Width.Num*scale, p.Thickness*scale, p.Roll*scale, p.Around)
	} else {
		place := func(key string, pts [][3]float64) ([][3]float64, error) {
			out := make([][3]float64, len(pts))
			for k, q := range pts {
				if err := scenesculpt.CheckFinite(field(key, k), q[:]...); err != nil {
					return nil, err
				}
				out[k] = at(q)
			}
			return out, nil
		}
		line, lerr := place("line", p.Line)
		if lerr != nil {
			return lerr
		}
		tips, lerr := place("tips", p.Tips)
		if lerr != nil {
			return lerr
		}
		if doc.Mirror != "" && cp.MirrorAxis == "" && (p.Mirror == nil || *p.Mirror) && len(line) > 0 {
			line, tips = reflectBeard(line, tips, scenesculpt.AxisIdx(strings.ToLower(strings.TrimSpace(doc.Mirror))))
		}
		tufts, full := 12, 3.2
		if p.Tufts != nil {
			tufts = *p.Tufts
		}
		if p.Fullness != nil {
			full = *p.Fullness
		}
		if len(tips) > 0 {
			cp.Pos = tips[0]
		}
		lay, err = scenelay.NewBeard(s.dist, s.lo, s.hi, line, tips, p.Thickness*scale, full, tufts, int(doc.Seed))
	}
	if err != nil {
		var le *scenelay.Error
		if !errors.As(err, &le) {
			return err
		}
		at := field(le.Key)
		if le.Index >= 0 {
			at = field(le.Key, le.Index)
			if n := len(p.Line); le.Key == "line" && le.Index >= n {
				at = field(le.Key)
			}
			if n := len(p.Tips); le.Key == "tips" && le.Index >= n {
				at = field(le.Key)
			}
		}
		return scenesculpt.SculptFieldErrFix(at, le.Fix, "%s", le.Msg)
	}
	cp.Lay, cp.Under = lay, b.on
	// A painted band is on its body already.
	cp.Kept = op == "paint"
	cp.Relay = func(prims []scenesculpt.CompiledPrim) scenelay.Layer {
		c, f := *s, *s.f
		f.Prims, c.f = prims, &f
		c.divide(side)
		return lay.Over(c.dist)
	}
	return nil
}

// reflectBeard completes a beard written on one side of the mirror plane: its line runs on up the other cheek, and a tip off the plane gets its reflection.
func reflectBeard(line, tips [][3]float64, ax int) (l, t [][3]float64) {
	l = slices.Clone(line)
	for k := len(line) - 1; k >= 0; k-- {
		q := line[k]
		if k == len(line)-1 && math.Abs(q[ax]) < 1e-3 {
			continue
		}
		q[ax] = -q[ax]
		l = append(l, q)
	}
	for _, q := range tips {
		t = append(t, q)
		if math.Abs(q[ax]) > 1e-3 {
			q[ax] = -q[ax]
			t = append(t, q)
		}
	}
	return l, t
}

// layRibs are the tubes of the ribs e asks for, over the body its ribs name: every primitive of it that has lobes, or the first that can have some. room is how many primitives the sculpt still has room for.
func layRibs(doc *scenesculpt.SculptDoc, e *scenesculpt.ExpandedPrim, prims []scenesculpt.CompiledPrim, groups []scenesculpt.CompiledGroup, srcs []int, groupByName map[string]int, room int) ([]scenesculpt.ExpandedPrim, error) {
	field := e.Sub("ribs", "on")
	on, g, err := scenesculpt.BodyTarget(doc, field, e.P.Ribs.On, "rib", e.Src, srcs, groupByName)
	if err != nil {
		return nil, err
	}
	if g >= 0 {
		on = groups[g].Members
	}
	var members []int32
	for _, want := range []bool{true, false} {
		for _, m := range on {
			cp := &prims[m]
			if cp.Op == "union" && (cp.Shape == "sphere" || cp.Shape == "ellipsoid" || cp.Tube != nil) && (cp.Panels() != nil || !want && len(members) == 0) {
				members = append(members, m)
			}
		}
		if len(members) > 0 {
			break
		}
	}
	if len(members) == 0 {
		return nil, scenesculpt.SculptFieldErrFix(field, "name an ellipsoid, a sphere or a tube", "%q has no round body for ribs to run over", e.P.Ribs.On)
	}
	bodies, bones := make([]*scenesculpt.CompiledPrim, len(members)), make([]string, len(members))
	for k, m := range members {
		bodies[k], bones[k] = &prims[m], doc.Primitives[srcs[m]].Bone
	}
	out, err := scenesculpt.LayRibs(doc, e, bodies, bones, pairAxis(prims, members) >= 0)
	if err != nil {
		return nil, err
	}
	if len(out) > room {
		return nil, scenesculpt.SculptFieldErrFix(e.Sub("ribs", "count"), "use fewer ribs", "the sculpt expands to more than the %d primitives kiln compiles", scenesculpt.SculptMaxExpandedPrimitives)
	}
	return out, nil
}

// wearOrnament lays the ornament of primitive p, compiled as cp and next after prims, or its trim's: a painted band becomes its ornament, and for any other wearer it returns the paint to follow it. nil without one.
func wearOrnament(sub func(parts ...any) string, doc *scenesculpt.SculptDoc, p *scenesculpt.SculptPrimitive, cp *scenesculpt.CompiledPrim, at int, scale float64, prims []scenesculpt.CompiledPrim, groups []scenesculpt.CompiledGroup, surfaces []scenesculpt.SculptSurface, matByName map[string]int) (*scenesculpt.CompiledPrim, error) {
	o, keys := scenesculpt.OrnamentOf(p)
	if o == nil {
		return nil, nil
	}
	field := func(parts ...any) string { return sub(append(slices.Clone(keys), parts...)...) }
	if p.Trim != nil && p.Trim.Ornament != nil && p.Ornament != nil {
		return nil, scenesculpt.SculptFieldErrFix(field(), "keep the band's ornament, or its trim's", "the band already has an ornament over its whole face")
	}
	extra := cp.K / 4
	for _, d := range doc.Detail {
		extra += math.Abs(d.Amplitude)
	}
	if cp.Detail != nil {
		extra += cp.Detail.Amp
	}
	if cp.Group >= 0 {
		g := &groups[cp.Group]
		if len(doc.Groups[cp.Group].Deform) > 0 {
			return nil, scenesculpt.SculptFieldErrFix(field(), "take the "+cp.Shape+" out of the group, or the deform off it", "group %q has a deform, which moves its members' surface but not an ornament", g.Name)
		}
		if g.Detail != nil {
			extra += g.Detail.Amp
		}
		extra += g.K / 4
	}
	on := make([]*scenesculpt.CompiledPrim, len(cp.Under))
	for k, m := range cp.Under {
		on[k] = &prims[m]
	}
	var tr *scenesculpt.SculptTrim
	if p.Ornament == nil {
		tr = p.Trim
	}
	out, err := scenesculpt.CompileOrnament(field, o, tr, scale, cp, at, on, extra, surfaces, matByName)
	if err != nil {
		return nil, err
	}
	if cp.Op == "paint" {
		*cp = *out
		return nil, nil
	}
	return out, nil
}

// edgeNote warns that the gradient at field has an edge that no lobes show.
func edgeNote(src int, field string) scenesculpt.SculptNote {
	return scenesculpt.SculptNote{Src: src, Code: diag.CodeSculptKeyIgnored, Field: field + ".edge", Key: "edge", Why: "the gradient fades to its edge between the lobes of what wears it, and that has none", Fix: "give the body lobes, such as lobes: 14, or {count: 14, depth: 0} to leave it smooth"}
}

// materialEdgeNotes warns of the materials whose gradient has an edge that none of their wearers' lobes show.
func materialEdgeNotes(surfaces []scenesculpt.SculptSurface, prims []scenesculpt.CompiledPrim, srcs []int) []scenesculpt.SculptNote {
	var out []scenesculpt.SculptNote
	for m := 1; m < len(surfaces); m++ {
		if !surfaces[m].Tint.Edged() && !surfaces[m].Light.Edged() {
			continue
		}
		first, shown := -1, false
		for i := range prims {
			if cp := &prims[i]; cp.Mat == m && cp.Paints {
				shown = shown || cp.Panels() != nil
				if first < 0 {
					first = i
				}
			}
		}
		if first >= 0 && !shown {
			out = append(out, edgeNote(srcs[first], loaderr.Path("materials", m-1, "gradient")))
		}
	}
	return out
}
