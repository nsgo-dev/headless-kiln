package sceneclothedit2

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneeyes"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefeather"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneplume"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenetailor"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// conformPanel lays cp's panel on the main solid before it or, where that is out of its reach, on the nearest separate group before it, so that a patch lies on a hat as it does on a coat.
func conformPanel(cp *scenesculpt.CompiledPrim, snapper *snapContext, field string, gap float64) error {
	first := conformTo(cp, snapper, field, gap, -1)
	if first == nil {
		return nil
	}
	pn := cp.Panel
	mid := cp.World([3]float64{(pn.Lo[0] + pn.Hi[0]) / 2, (pn.Lo[1] + pn.Hi[1]) / 2, (pn.Lo[2] + pn.Hi[2]) / 2})
	type body struct {
		group int
		dist  float64
	}
	var near []body
	for g := range snapper.groups {
		if !snapper.groups[g].Separate || int32(g) == cp.Group {
			continue
		}
		if t, err := snapper.Target(&scenesculpt.ResolvedSnap{Field: field, To: g}); err == nil {
			near = append(near, body{g, math.Abs(t.Sdf(mid))})
		}
	}
	slices.SortStableFunc(near, func(a, b body) int { return cmp.Compare(a.dist, b.dist) })
	for _, b := range near {
		if conformTo(cp, snapper, field, gap, b.group) == nil {
			return nil
		}
	}
	if len(near) > 0 {
		return scenesculpt.SculptFieldErrFix(field, "move the panel's pos or wrap onto the body it lies on", "the sheet %v m off the solid built so far never meets the panel's outline; the nearest group, %q, is %.3g m from the panel's middle", gap, snapper.groups[near[0].group].Name, near[0].dist)
	}
	return first
}

// conformTo samples the solid before cp (through snapper's target to, without detail) over cp's panel's box widened by the margin, then shrinks the box to the cells the sheet can reach.
func conformTo(cp *scenesculpt.CompiledPrim, snapper *snapContext, field string, gap float64, to int) error {
	if err := scenesculpt.CheckFinite(field, gap); err != nil {
		return err
	}
	t, err := snapper.Target(&scenesculpt.ResolvedSnap{Field: field, To: to})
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

// refuseLayKeys refuses the keys of a band, a beard and a layer on any other shape; a layer, an eye, a garment and feathers may name the body they are on.
func refuseLayKeys(p *scenesculpt.SculptPrimitive, field func(parts ...any) string, lies bool) error {
	for _, k := range []struct {
		key, shapes string
		set         bool
	}{{"on", "a band, a beard, a layer, an eye, a garment or feathers", p.On != "" && !lies}, {"around", "a band", p.Around != nil}, {"line", "a beard", p.Line != nil}, {"tips", "a beard", p.Tips != nil}, {"tufts", "a beard", p.Tufts != nil}, {"fullness", "a beard", p.Fullness != nil}, {"ragged", "a layer", p.Ragged != nil && !strings.EqualFold(strings.TrimSpace(p.Shape), "layer")}} {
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
		{"line", band && p.Line != nil}, {"tips", band && p.Tips != nil}, {"tufts", band && p.Tufts != nil}, {"fullness", band && p.Fullness != nil}, {"around", !band && p.Around != nil}, {"ragged", p.Ragged != nil},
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
		if under := unsleeved(s.f.Prims, b.on, cp.Pos); under != nil {
			c, f := *s, *s.f
			f.Prims, c.f = under, &f
			c.bound()
			c.divide(side)
			s = &c
		}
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
		if le.Near != nil && xf == nil {
			near := *le.Near
			for k := range near {
				near[k] = math.Round(near[k]*1e3)/1e3 + 0
			}
			le.Fix = fmt.Sprintf("pos: [%g, %g, %g] is the nearest place inside the body; turn the band's Y axis along the body there with rot", near[0], near[1], near[2])
		}
		return scenesculpt.SculptFieldErrFix(at, le.Fix, "%s", le.Msg)
	}
	if slices.ContainsFunc(b.on, func(m int32) bool { return s.f.Prims[m].Panels() != nil }) {
		switch l := lay.(type) {
		case *scenelay.Band:
			l.Creased = true
		case *scenelay.Beard:
			l.Creased = true
		}
	}
	laidOn(lay, s)
	cp.Lay, cp.Under = lay, b.on
	// A painted band is on its body already.
	cp.Kept = op == "paint"
	pos := cp.Pos
	cp.Relay = func(prims []scenesculpt.CompiledPrim) scenelay.Layer {
		c, f := *s, *s.f
		if under := unsleeved(prims, b.on, pos); cp.Shape == "band" && under != nil {
			prims = under
		}
		f.Prims, c.f = prims, &f
		c.divide(side)
		over := lay.Over(c.dist)
		laidOn(over, &c)
		return over
	}
	return nil
}

// unsleeved is prims with every garment of on that has sleeves cut off at the armholes, nil when none has or pos lies in one: a belt goes round the trunk of a shirt, not round its sleeves beside that as well.
func unsleeved(prims []scenesculpt.CompiledPrim, on []int32, pos [3]float64) []scenesculpt.CompiledPrim {
	var out []scenesculpt.CompiledPrim
	for _, m := range on {
		if g, ok := prims[m].Lay.(*scenelay.Garment); ok {
			if b := g.Bodice(pos); b != nil {
				if out == nil {
					out = slices.Clone(prims)
				}
				out[m].Lay = b
			}
		}
	}
	return out
}

// laidOn tells a band what the solid under it is made of, for the GPU to fold.
func laidOn(lay scenelay.Layer, s *coverSolid) {
	if b, ok := lay.(*scenelay.Band); ok {
		b.On = s
	}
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

// wearOrnament lays the ornament of primitive p, compiled as cp and next after prims, or its trim's: a painted band becomes its ornament, and for any other wearer, or a painted band that is the ground of an ornament with a color of its own, it returns the paint to follow it. nil without one.
func wearOrnament(sub func(parts ...any) string, doc *scenesculpt.SculptDoc, p *scenesculpt.SculptPrimitive, cp *scenesculpt.CompiledPrim, at int, scale float64, prims []scenesculpt.CompiledPrim, groups []scenesculpt.CompiledGroup, surfaces []scenesculpt.SculptSurface, matByName map[string]int) (*scenesculpt.CompiledPrim, error) {
	o, keys := scenesculpt.OrnamentOf(p)
	if o == nil {
		return nil, nil
	}
	field := func(parts ...any) string { return sub(append(slices.Clone(keys), parts...)...) }
	if p.Trim != nil && p.Trim.Ornament != nil && p.Ornament != nil {
		return nil, scenesculpt.SculptFieldErrFix(field(), "keep the band's ornament, or its trim's", "the band already has an ornament over its whole face")
	}
	extra, err := ornamentLift(field, doc, cp, groups)
	if err != nil {
		return nil, err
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
	if cp.Op == "paint" && !o.Named() {
		*cp = *out
		return nil, nil
	}
	return out, nil
}

// ornamentLift is how far detail and blends may lift the surface of cp over its own, for the ornament at field to lie on it.
func ornamentLift(field func(parts ...any) string, doc *scenesculpt.SculptDoc, cp *scenesculpt.CompiledPrim, groups []scenesculpt.CompiledGroup) (float64, error) {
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
			return 0, scenesculpt.SculptFieldErrFix(field(), "take the "+cp.Shape+" out of the group, or the deform off it", "group %q has a deform, which moves its members' surface but not an ornament", g.Name)
		}
		if g.Detail != nil {
			extra += g.Detail.Amp
		}
		extra += g.K / 4
	}
	return extra, nil
}

// garmentPrim cuts the garment p to the body the primitives before it make.
func garmentPrim(cp *scenesculpt.CompiledPrim, doc *scenesculpt.SculptDoc, p *scenesculpt.SculptPrimitive, xf *scenesculpt.RepeatXform, prims []scenesculpt.CompiledPrim, groups []scenesculpt.CompiledGroup, srcs []int, src int, groupByName map[string]int, field func(parts ...any) string) ([]scenesculpt.SculptNote, error) {
	for _, k := range []struct {
		key string
		set bool
	}{
		{"snap", p.Snap != nil}, {"radius", p.Radius != 0}, {"radii", p.Radii != [3]float64{}}, {"size", p.Size != [3]float64{}}, {"a", p.A != [3]float64{}}, {"b", p.B != [3]float64{}}, {"tubeRadius", p.TubeRadius != 0}, {"pos", p.Pos != [3]float64{}}, {"rot", p.Rot != [3]float64{}}, {"ornament", p.Ornament != nil}, {"repeat", p.Repeat != nil}, {"frame", xf != nil},
	} {
		if k.set {
			fix := "drop " + k.key + ": the body gives a garment its shape, and cut changes that"
			if k.key == "ornament" {
				fix = "write cut: {back: cloud}, chest or hemBand for an ornament on the cloth, or trim: {width: .02, ornament: fret} for one along its edges"
			}
			return nil, scenesculpt.SculptFieldErrFix(field(k.key), fix, "a garment takes no %s", k.key)
		}
	}
	if err := scenesculpt.CheckFinite(field("thickness"), p.Thickness, p.Roll); err != nil {
		return nil, err
	}
	f := &SculptField{Prims: prims[:len(prims):len(prims)], Groups: slices.Clone(groups), noDetail: true}
	body := &scenetailor.Body{Doc: doc, Prims: prims, Groups: groups, Srcs: srcs, Src: src, Field: field}
	if g := cp.Group; g >= 0 && groups[g].Separate && doc.Groups[g].Resolution != nil {
		body.Resolution = *doc.Groups[g].Resolution
	}
	body.Solid = func(members []int32) scenelay.Solid {
		// Parts of one group melt into each other; those of different ones only meet.
		var solids []*coverSolid
		for at := 0; at < len(members); {
			g := prims[members[at]].Group
			var own, rest []int32
			for _, m := range members[at:] {
				if prims[m].Group == g {
					own = append(own, m)
				} else {
					rest = append(rest, m)
				}
			}
			s := coverSolidOf(f, own, g, false)
			size := 0.0
			for k := range 3 {
				size = max(size, s.hi[k]-s.lo[k])
			}
			s.divide(size / 64)
			solids = append(solids, s)
			members, at = rest, 0
		}
		if len(solids) == 1 {
			return solids[0].dist
		}
		return func(p [3]float64) float64 {
			d := math.Inf(1)
			for _, s := range solids {
				d = min(d, s.dist(p))
			}
			return d
		}
	}
	body.Find = func(key, name string) ([]int32, error) {
		on, g, err := scenesculpt.BodyTarget(doc, key, name, scenetailor.Shape, src, srcs, groupByName)
		if err == nil && g >= 0 {
			on = groups[g].Members
		}
		return on, err
	}
	g, under, notes, err := scenetailor.Fit(body, p)
	if err != nil {
		if le, ok := errors.AsType[*scenelay.Error](err); ok {
			key := field("cut", le.Key)
			if slices.Contains([]string{"style", "on", "thickness", "roll"}, le.Key) || le.Key == "folds" && p.Folds != nil || le.Key == "hem" && p.Hem != nil && (p.Cut == nil || p.Cut.Hem == nil) {
				key = field(le.Key)
			}
			return nil, scenesculpt.SculptFieldErrFix(key, le.Fix, "%s", le.Msg)
		}
		return nil, err
	}
	cp.Lay, cp.Under = g, under
	return notes, nil
}

// hemMaterial gives the hem cp of p the material it names, or leaves it that of the cloth.
func hemMaterial(e *scenesculpt.ExpandedPrim, p *scenesculpt.SculptPrimitive, cp *scenesculpt.CompiledPrim, surfaces []scenesculpt.SculptSurface, matByName map[string]int) error {
	name := strings.TrimSpace(p.Hem.Material)
	if name == "" {
		return nil
	}
	m, ok := matByName[name]
	if !ok {
		return scenesculpt.SculptFieldErrFix(e.Sub("hem", "material"), "write the name of one of the sculpt's materials", "unknown material %q", name)
	}
	cp.Mat, cp.Color, cp.Tint = m, surfaces[m].Mat.BaseColor, surfaces[m].Tint
	return nil
}

// panelHem is the turned edge of the panel cp, a part that follows it in the list.
func panelHem(e *scenesculpt.ExpandedPrim, p *scenesculpt.SculptPrimitive, cp *scenesculpt.CompiledPrim, width float64, surfaces []scenesculpt.SculptSurface, matByName map[string]int) (*scenesculpt.CompiledPrim, error) {
	if cp.Op != "union" || p.Cover != nil || e.Plate {
		return nil, scenesculpt.SculptFieldErrFix(e.Sub("hem"), "drop hem", "only a sheet of cloth that is added to the sculpt has a hem")
	}
	hem := *cp
	// It lies on the sheet, and does not melt into it. A trim of the sheet is along the edge, so the hem has that too.
	hem.Detail, hem.K, hem.Cb = nil, 0, 0
	var err error
	if hem.Panel, err = cp.Panel.Hemmed(e.Sub, width); err != nil {
		return nil, err
	}
	return &hem, hemMaterial(e, p, &hem, surfaces, matByName)
}

// garmentCarries are the paints that follow garment cp, number at, in the list: its buttons, and the ornaments on its back, its chest and along its hem.
func garmentCarries(e *scenesculpt.ExpandedPrim, doc *scenesculpt.SculptDoc, p *scenesculpt.SculptPrimitive, cp *scenesculpt.CompiledPrim, at int, groups []scenesculpt.CompiledGroup, surfaces []scenesculpt.SculptSurface, matByName map[string]int) ([]scenesculpt.ExpandedPrim, error) {
	g := cp.Lay.(*scenelay.Garment)
	field := func(parts ...any) string { return e.Sub(append([]any{"cut"}, parts...)...) }
	cut := p.Cut
	if cut == nil {
		cut = &scenelay.CutSpec{}
	}
	var out []scenesculpt.ExpandedPrim
	if s := g.Strip(); s != nil {
		hem := *cp
		hem.Lay, hem.K, hem.Cb = s, 0, 0
		hem.Relay = func(prims []scenesculpt.CompiledPrim) scenelay.Layer { return s.On(prims[at].Lay.(*scenelay.Garment)) }
		if err := hemMaterial(e, p, &hem, surfaces, matByName); err != nil {
			return nil, err
		}
		out = append(out, e.WornBy(&hem)...)
	}
	relay := func(c *scenelay.Patch) func([]scenesculpt.CompiledPrim) scenelay.Layer {
		return func(prims []scenesculpt.CompiledPrim) scenelay.Layer { return c.On(prims[at].Lay.(*scenelay.Garment)) }
	}
	ornament := func(key, motif string, c *scenelay.Patch) error {
		extra, err := ornamentLift(func(...any) string { return field(key) }, doc, cp, groups)
		if err != nil {
			return err
		}
		wearer := *cp
		wearer.Lay, wearer.Relay, wearer.Pos, wearer.Trim = c, relay(c), c.At(), nil
		o := &scenesculpt.SculptOrnament{Motif: motif, Color: cut.MotifColor}
		if _, ok := matByName[strings.TrimSpace(cut.MotifColor)]; ok {
			o.Color, o.Material = "", cut.MotifColor
		}
		worn, err := scenesculpt.CompileOrnament(func(parts ...any) string {
			if len(parts) > 0 && parts[0] != "motif" {
				return field("motifColor")
			}
			return field(key)
		}, o, &scenesculpt.SculptTrim{Width: c.Width()}, 1, &wearer, -1, nil, extra, surfaces, matByName)
		if err != nil {
			return err
		}
		out = append(out, e.WornBy(worn)...)
		return nil
	}
	if m := strings.TrimSpace(cut.HemBand); m != "" {
		from := .2 * g.HemWidth()
		if p.Trim != nil {
			from = max(from, p.Trim.Inset+p.Trim.Width+.1*g.HemWidth())
		}
		if err := ornament("hemBand", m, g.Hem(from, g.HemWidth())); err != nil {
			return nil, err
		}
	}
	for _, r := range []struct {
		key, motif string
		back       bool
	}{{"back", cut.Back, true}, {"chest", cut.Chest, false}} {
		motif := strings.TrimSpace(r.motif)
		if motif == "" {
			continue
		}
		for _, ring := range []struct {
			motif     string
			part, run float64
		}{{motif, 1, .42}, {"petals", .46, .96}} {
			c, err := g.Round(r.back, ring.part, ring.run)
			if le, ok := errors.AsType[*scenelay.Error](err); ok {
				return nil, scenesculpt.SculptFieldErrFix(field(le.Key), le.Fix, "%s", le.Msg)
			} else if err != nil {
				return nil, err
			}
			if err := ornament(r.key, ring.motif, c); err != nil {
				return nil, err
			}
		}
	}
	if c := g.Studs(); c != nil {
		paint := &scenesculpt.CompiledPrim{Shape: scenetailor.Shape, Op: "paint", Pos: c.At(), Bone: -1, MirrorBone: -1, Group: -1, Paints: true, Kept: true, Lay: c, Under: cp.Under, Relay: relay(c)}
		if m, ok := matByName[strings.TrimSpace(cut.ButtonColor)]; ok {
			paint.Mat = m
			paint.Color, paint.Tint = surfaces[m].Mat.BaseColor, surfaces[m].Tint
		} else {
			c, err := scenesculpt.ParseSculptColor(field("buttonColor"), cut.ButtonColor)
			if err != nil {
				return nil, err
			}
			paint.Color = c
		}
		out = append(out, e.WornBy(paint)...)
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

// onPlane reports whether the eye p lies across the plane its copy xf is mirrored in, normal to axis ax.
func onPlane(p *scenesculpt.SculptPrimitive, xf *scenesculpt.RepeatXform, ax int) bool {
	at, r := p.Pos, p.Radius
	if xf != nil {
		at, r = xf.Point(at), xf.InternalLength(r)
	}
	return math.Abs(at[ax]) < .3*r
}

// eyePrim lays the eye p on the surface nearest it of what was built before it: the main solid, or a separate group that stands nearer, or the body its on names.
func eyePrim(cp *scenesculpt.CompiledPrim, doc *scenesculpt.SculptDoc, p *scenesculpt.SculptPrimitive, xf *scenesculpt.RepeatXform, c *snapContext, srcs []int, src int, groupByName map[string]int, field func(parts ...any) string, mirror string) error {
	if err := sceneeyes.Refuse(p, field); err != nil {
		return err
	}
	if g := cp.Group; cp.Op != "paint" && g >= 0 && !(c.groups[g].Separate && c.groups[g].PerMember) {
		return scenesculpt.SculptFieldErrFix(field("group"), "drop group: kiln gives the eyes one, with a surface for each", "an eye is a surface of its own, and group %q melts its members together", c.groups[g].Name)
	}
	art, bulge, err := sceneeyes.Art(p, cp.Color, field)
	if err != nil {
		return err
	}
	place := scenelay.EyePlace{Pos: p.Pos, Up: [3]float64{0, 1, 0}, Half: p.Radius, Bulge: bulge, Axis: -1, Blinks: p.Eye != nil && p.Eye.Blink}
	if xf != nil {
		place.Pos, place.Up, place.Half = xf.Point(p.Pos), xf.Dir(place.Up), xf.InternalLength(p.Radius)
	}
	if mirror != "" {
		place.Axis = scenesculpt.AxisIdx(mirror)
	}
	if c.i == 0 {
		return scenesculpt.SculptFieldErrFix(field("shape"), "write the head first and the eye after it", "an eye sits on a face, and nothing is built before it")
	}
	var solid scenelay.Solid
	if strings.TrimSpace(p.On) != "" {
		b, err := layBodyOf(doc, c.prims, c.groups, src, srcs, groupByName, p.On, "eye", field("on"))
		if err != nil {
			return err
		}
		solid, cp.Under = b.solid.dist, b.on
	} else {
		across, up := art.Reach()
		solid, cp.Under = c.face(place.Pos, place.Half*max(across, up))
	}
	if solid == nil {
		return scenesculpt.SculptFieldErrFix(field("shape"), "write the head first and the eye after it", "an eye sits on a face, and nothing is built before it")
	}
	lay, err := scenelay.NewEye(solid, art, place)
	if err != nil {
		if le, ok := errors.AsType[*scenelay.Error](err); ok {
			return scenesculpt.SculptFieldErrFix(field(le.Key), le.Fix, "%s", le.Msg)
		}
		return err
	}
	cp.Lay, cp.Pos = lay, lay.Ground(place.Pos)
	cp.Kept = cp.Op == "paint"
	return nil
}

// face is the surface an eye near p, r in size, sits on, and the primitives it is made of: the main solid's, or that of a separate group of more than eyes which is nearer by more than a quarter of the eye.
func (c *snapContext) face(p [3]float64, r float64) (scenelay.Solid, []int32) {
	var solid scenelay.Solid
	var under []int32
	best := math.Inf(1)
	for g := -1; g < len(c.groups); g++ {
		if g >= 0 && (!c.groups[g].Separate || !slices.ContainsFunc(c.groups[g].Members, func(m int32) bool { return int(m) < c.i && !c.prims[m].OwnMesh() })) {
			continue
		}
		t, err := c.Target(&scenesculpt.ResolvedSnap{To: g})
		if err != nil {
			continue
		}
		d := math.Abs(t.Sdf(p))
		cost := d
		if g >= 0 {
			cost += .25 * r
		}
		if cost >= best {
			continue
		}
		best = cost
		members := t.f.order
		if g >= 0 {
			members = t.f.Groups[g].Members
		}
		under = nil
		for _, m := range members {
			if c.prims[m].Op == "union" {
				under = append(under, m)
			}
		}
		solid = t.Sdf
		if g < 0 {
			// Only the primitives about the eye count there.
			keep := &scenesculpt.SculptKeep{}
			ball := d + 8*r
			t.f.Bound(p[0], p[1], p[2], ball, keep)
			solid = func(q [3]float64) float64 {
				if scenesculpt.Dist3(p, q) > .99*ball {
					return t.Sdf(q)
				}
				return t.f.SdfOf(keep, q[0], q[1], q[2])
			}
		}
	}
	return solid, under
}

// Lens is the eye that makes up the surface tag names, nil for any other surface and for the main solid.
func (f *SculptField) Lens(tag int32) *sceneeyes.Lens {
	if tag <= 0 || f.Shells[tag-1].Member < 0 {
		return nil
	}
	cp := &f.Prims[f.Shells[tag-1].Member]
	e, ok := cp.Lay.(*scenelay.Eye)
	if !ok || e.Painted() {
		return nil
	}
	l := &sceneeyes.Lens{Eye: e, Axis: -1}
	if cp.MirrorAxis != "" {
		l.Axis = scenesculpt.AxisIdx(cp.MirrorAxis)
	}
	if d := f.Groups[cp.Group].Deform; d != nil {
		l.Deforms = append(l.Deforms, d)
	}
	if f.deform != nil {
		l.Deforms = append(l.Deforms, f.deform)
	}
	return l
}

// Vanes are the feathers that make up the surface tag names, nil for any other surface and for the main solid.
func (f *SculptField) Vanes(tag int32) *scenefeather.Vanes {
	if tag <= 0 || int(tag) > len(f.Shells) || f.Shells[tag-1].Member < 0 {
		return nil
	}
	return f.vanesOf(int(f.Shells[tag-1].Member))
}

// vanesOf are the feathers of primitive i, nil when it has none.
func (f *SculptField) vanesOf(i int) *scenefeather.Vanes {
	cp := &f.Prims[i]
	pl, ok := cp.Lay.(*sceneplume.Plumage)
	if !ok {
		return nil
	}
	v := &scenefeather.Vanes{Plumage: pl, Axis: -1}
	if int(cp.Mat) < len(f.Materials) {
		m := &f.Materials[cp.Mat]
		v.Cast = m.Mat.Metallic >= 0.5 || m.Look != nil && m.Look.Kind.Carved()
	}
	if cp.MirrorAxis != "" {
		v.Axis = scenesculpt.AxisIdx(cp.MirrorAxis)
	}
	if cp.Group >= 0 {
		if d := f.Groups[cp.Group].Deform; d != nil {
			v.Deforms = append(v.Deforms, d)
		}
	}
	if f.deform != nil {
		v.Deforms = append(v.Deforms, f.deform)
	}
	return v
}

// FitFeathers makes the feathers of at most budget triangles, none when it is 0, or of ratio of those they have without one when that is over 0, and returns how many they take.
func (f *SculptField) FitFeathers(budget int, ratio float64) (int, error) {
	var all []*sceneplume.Plumage
	var count []int
	for tag := range f.Shells {
		v := f.Vanes(int32(tag + 1))
		if v == nil {
			continue
		}
		n := 1
		if v.Axis >= 0 {
			n = 2
		}
		if k := slices.Index(all, v.Plumage); k >= 0 {
			count[k] += n
			continue
		}
		all, count = append(all, v.Plumage), append(count, n)
	}
	if len(all) == 0 {
		return 0, nil
	}
	total := func() (n int) {
		for k, p := range all {
			n += count[k] * p.Triangles()
		}
		return n
	}
	if err := sceneplume.Fit(all, count, budget); err != nil {
		return 0, err
	}
	if budget <= 0 && ratio > 0 {
		if err := sceneplume.Fit(all, count, max(int(ratio*float64(total())), 1)); err != nil {
			return 0, err
		}
	}
	return total(), nil
}

// ownMesh makes the mesh of the surface tag names when that brings its own, an eye or feathers, and is nil for any other.
func (f *SculptField) ownMesh(tag int32) func() render3d.Mesh {
	if l := f.Lens(tag); l != nil {
		return func() render3d.Mesh { return l.Mesh(f.Draft) }
	}
	if v := f.Vanes(tag); v != nil {
		return v.Mesh
	}
	return nil
}

// featherPrim lays the feathers p on the body its on names, or, a folded wing, on the main solid built before it, and reports whether they are whole as they are, with no reflection to make.
func featherPrim(cp *scenesculpt.CompiledPrim, doc *scenesculpt.SculptDoc, p *scenesculpt.SculptPrimitive, xf *scenesculpt.RepeatXform, c *snapContext, bones []scenesculpt.InternalSculptBone, srcs []int, src int, groupByName map[string]int, field func(parts ...any) string) (whole bool, err error) {
	if g := cp.Group; g >= 0 && !(c.groups[g].Separate && c.groups[g].PerMember) {
		return false, scenesculpt.SculptFieldErrFix(field("group"), "drop group: kiln gives the feathers one, with a surface for each", "feathers are a surface of their own, and group %q melts its members together", c.groups[g].Name)
	}
	coat := cp.Shape == "plumage"
	var bodies []scenefeather.Body
	// The feathers may be laid again for a budget of triangles, when c is further on.
	now := *c
	if coat || strings.TrimSpace(p.On) != "" {
		on, g, err := scenesculpt.BodyTarget(doc, field("on"), p.On, cp.Shape, src, srcs, groupByName)
		if err != nil {
			return false, err
		}
		lie, err := coverBodies(c.prims, c.groups, bones, on, g, field("on"))
		if err != nil {
			return false, err
		}
		if g >= 0 {
			on = slices.Clone(c.groups[g].Members)
		}
		cp.Under = on
		whole = coat
		for k := range lie {
			b := &lie[k]
			whole = whole && b.Side < 0
			body := scenefeather.Body{Dist: b.Dist, Skin: b.Dist, Lo: b.Lo, Hi: b.Hi, Line: b.Line, Blocked: b.Blocked, Bare: now.eyesAt, Hidden: now.feathersOver, Over: now.wingOver}
			for _, m := range on {
				body.Coated = body.Coated || len(c.prims[m].Coats) > 0
			}
			if b.Solid < 0 || !c.groups[b.Solid].PerMember {
				// Where the body flows into another part its surface is that of both, and each has the feathers of its own half.
				if t, err := c.Target(&scenesculpt.ResolvedSnap{To: b.Solid}); err == nil {
					body.Skin = t.Sdf
					body.Blocked = func(p [3]float64) bool { return b.Blocked(p) || b.Beside(p) }
				}
			}
			bodies = append(bodies, body)
		}
	} else if c.i > 0 {
		if t, err := c.Target(&scenesculpt.ResolvedSnap{To: -1}); err == nil {
			for _, m := range t.f.order {
				if c.prims[m].Op == "union" {
					cp.Under = append(cp.Under, m)
				}
			}
			if cp.Shape == "wing" && p.Feathers != nil && p.Feathers.Fold > 0 {
				bodies = append(bodies, scenefeather.Body{Dist: t.Sdf, Skin: t.Sdf})
			}
		}
	}
	lay, err := scenefeather.Lay(p, xf, bodies, cp.Color, field)
	if err != nil {
		return false, err
	}
	cp.Lay = lay
	if coat {
		for _, m := range cp.Under {
			c.prims[m].Coats = append(c.prims[m].Coats, int32(c.i))
		}
	}
	if cp.MirrorAxis != "" && (cp.Shape == "fan" || cp.Shape == "plume") {
		// A tail or a crest in the middle of the bird is the only one.
		ax := scenesculpt.AxisIdx(cp.MirrorAxis)
		lo, hi := lay.Bounds()
		whole = lo[ax] < 0 && hi[ax] > 0 && math.Abs(lo[ax]+hi[ax]) < .5*(hi[ax]-lo[ax])
	}
	return whole, nil
}

// eyesAt reports whether p is in an eye built before.
func (c *snapContext) eyesAt(p [3]float64) bool {
	for i := range c.prims[:c.i] {
		if cp := &c.prims[i]; cp.Shape == "eye" && cp.Op != "paint" {
			if cp.Lay.Dist(p) < 0 {
				return true
			}
			if cp.MirrorAxis != "" {
				q := p
				ax := scenesculpt.AxisIdx(cp.MirrorAxis)
				if q[ax] = -q[ax]; cp.Lay.Dist(q) < 0 {
					return true
				}
			}
		}
	}
	return false
}

// feathersOver reports whether feathers laid before cover the place p of a body whose way out is n.
func (c *snapContext) feathersOver(p, n [3]float64) bool {
	for i := range c.prims[:c.i] {
		pl, ok := c.prims[i].Lay.(*sceneplume.Plumage)
		if !ok || pl.Shape == "plumage" {
			continue
		}
		reach := .07 * pl.Size()
		if pl.Covers(p, n, reach) {
			return true
		}
		if m := c.prims[i].MirrorAxis; m != "" {
			ax := scenesculpt.AxisIdx(m)
			q, r := p, n
			q[ax], r[ax] = -q[ax], -r[ax]
			if pl.Covers(q, r, reach) {
				return true
			}
		}
	}
	return false
}

// wingOver is how high a folded wing laid before stands over the place p of a body whose way out is n, and how much the plumage there goes over it.
func (c *snapContext) wingOver(p, n [3]float64) (high, share float64) {
	for i := range c.prims[:c.i] {
		pl, ok := c.prims[i].Lay.(*sceneplume.Plumage)
		if !ok || pl.Shape != "wing" {
			continue
		}
		h, s := pl.Tucked(p, n)
		if m := c.prims[i].MirrorAxis; m != "" && s == 0 {
			ax := scenesculpt.AxisIdx(m)
			p[ax], n[ax] = -p[ax], -n[ax]
			h, s = pl.Tucked(p, n)
			p[ax], n[ax] = -p[ax], -n[ax]
		}
		high, share = max(high, h), max(share, s)
	}
	return high, share
}

// coatColor is c, the colour of primitive i at p, or under a plumage that of the feathers there, so that what shows between them when they move is no other colour.
func (f *SculptField) coatColor(i int, p, c [3]float64) [3]float64 {
	var over [3]float64
	best := 0.0
	for _, k := range f.Prims[i].Coats {
		if pl, ok := f.Prims[k].Lay.(*sceneplume.Plumage); ok {
			if t, share := pl.Beneath(f.rampPoint(int(k), true, p)); share > best {
				over, best = t, share
			}
		}
	}
	for a := range c {
		c[a] += float64((over[a] - c[a]) * best)
	}
	return c
}

// eyeColor is the colour of primitive i at p when it is an eye or feathers.
func (f *SculptField) eyeColor(i int, p [3]float64) ([3]float64, bool) {
	if pl, ok := f.Prims[i].Lay.(*sceneplume.Plumage); ok {
		return pl.Color(f.rampPoint(i, true, p)), true
	}
	e, ok := f.Prims[i].Lay.(*scenelay.Eye)
	if !ok {
		return [3]float64{}, false
	}
	p = f.rampPoint(i, false, p)
	a := f.reflected(i, p)
	if a >= 0 {
		p[a] = -p[a]
	}
	return e.Color(p, a >= 0), true
}
