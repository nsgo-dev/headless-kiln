package cadcompile

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
)

// maxPatternCopies is the most copies one pattern makes.
const maxPatternCopies = 4096

// patternPlace is where copy i of a pattern goes: put moves dst, a copy of src that may already have strayed, there. size scales the copy, about the part's origin when about is nil.
type patternPlace struct {
	i    int
	cell [3]int
	size float64
	put  func(src, dst *cadcore.PolyMesh)
}

// shifted is the place that moves a copy by delta.
func shifted(i int, delta cadcore.Vec3) patternPlace {
	return patternPlace{i: i, size: 1, put: func(_, dst *cadcore.PolyMesh) { dst.Translate(delta) }}
}

// places lays out the copies of pattern pat, before any is left out.
func (c *compiler) places(pat *cadcore.PatternSpec, vars map[string]float64, obj string) ([]patternPlace, bool) {
	var out []patternPlace
	checkCount := func(n int, sp cadcore.Span) bool {
		if n < 1 {
			c.err(diag.CodeCADGeometry, sp, "pattern.count", obj, fmt.Sprintf("pattern count must be >= 1, got %d", n), "")
			return false
		}
		if n > maxPatternCopies {
			c.err(diag.CodeCADGeometry, sp, "pattern.count", obj, fmt.Sprintf("pattern count %d exceeds limit %d", n, maxPatternCopies), "")
			return false
		}
		return true
	}
	var step cadcore.Vec3
	if pat.Step.Set {
		v, ok := c.evalVec3(pat.Step, vars, "pattern.step", obj)
		if !ok {
			return nil, false
		}
		step = c.pt(v)
	}
	var center cadcore.Vec3
	if pat.CenterPoint.Set && (pat.Kind == "radial" || pat.Kind == "mirror") {
		v, ok := c.evalVec3(pat.CenterPoint, vars, "pattern.center", obj)
		if !ok {
			return nil, false
		}
		center = c.pt(v)
	}
	count := 1
	if pat.Kind == "linear" || pat.Kind == "radial" || pat.Kind == "along" {
		var ok bool
		if count, ok = c.evalIntOpt(pat.Count, 1, vars, "pattern.count", obj); !ok || !checkCount(count, pat.Count.Span) {
			return nil, false
		}
	}

	switch pat.Kind {
	case "points":
		if !checkCount(len(pat.Points), pat.Span) {
			return nil, false
		}
		pts, ok := c.evalVec3Slice(pat.Points, vars, "pattern.points", obj)
		if !ok {
			return nil, false
		}
		for i, p := range pts {
			pl := shifted(i, c.pt(p))
			if pl.size, ok = c.evalOpt(pat.PointScales[i], 1, vars, fmt.Sprintf("pattern.points[%d][3]", i), obj); !ok {
				return nil, false
			}
			out = append(out, pl)
		}

	case "grid":
		cv, ok := c.evalVec3(pat.Counts, vars, "pattern.count", obj)
		if !ok {
			return nil, false
		}
		cv = c.extent(cv)
		var n [3]int
		for a := range 3 {
			f := cv.Axis(a)
			if f != math.Trunc(f) {
				c.err(diag.CodeCADGeometry, pat.Counts.Span, "pattern.count", obj, fmt.Sprintf("grid counts must be whole numbers, got %g", f), "")
				return nil, false
			}
			n[a] = int(f)
			if !checkCount(n[a], pat.Counts.Span) {
				return nil, false
			}
		}
		if !checkCount(n[0]*n[1]*n[2], pat.Counts.Span) {
			return nil, false
		}
		var startOff cadcore.Vec3
		if pat.CenterLinear {
			for a := range 3 {
				startOff.SetAxis(a, -0.5*float64(n[a]-1)*step.Axis(a))
			}
		}
		for ix := range n[0] {
			for iy := range n[1] {
				for iz := range n[2] {
					pl := shifted(len(out), startOff.Add(cadcore.Vec3{X: float64(ix) * step.X, Y: float64(iy) * step.Y, Z: float64(iz) * step.Z}))
					pl.cell = [3]int{ix, iy, iz}
					out = append(out, pl)
				}
			}
		}

	case "linear":
		startOff := cadcore.Vec3{}
		if pat.CenterLinear && count > 1 {
			startOff = step.Scale(-0.5 * float64(count-1))
		}
		for i := range count {
			out = append(out, shifted(i, startOff.Add(step.Scale(float64(i)))))
		}

	case "radial":
		rad, okR := c.evalOpt(pat.Radius, 0, vars, "pattern.radius", obj)
		startAng, okS := c.evalAngle(pat.StartAngle, pat.StartAngleDeg, 0, vars, "pattern.startAngle", obj)
		sweepAng, okA := c.evalAngle(pat.Angle, pat.AngleDeg, 2*math.Pi, vars, "pattern.angle", obj)
		if !okR || !okS || !okA {
			return nil, false
		}
		fullCircle := math.Abs(sweepAng-2*math.Pi) < 1e-9
		// The first copy sits along +X, or along the up axis when turning about X.
		axisName := cmp.Or(pat.Axis, c.upAxis())
		axisVec, radDir := c.axisDir(axisName), cadcore.Vec3{X: 1, Y: 0, Z: 0}
		if axisName == "x" {
			radDir = c.axisDir(c.upAxis())
		}
		denom := float64(count)
		if !fullCircle && count > 1 {
			denom = float64(count - 1)
		}
		for i := range count {
			th := startAng + sweepAng*float64(i)/denom
			rotM := cadcore.Mat4RotateAxisAngle(axisVec, th)
			radOff := rotM.TransformPoint(radDir.Scale(rad))
			pl := patternPlace{i: i, size: 1}
			if pat.Rotate == nil || *pat.Rotate {
				// Rotate around center, then apply radial offset.
				tMat := cadcore.Mat4Translate(center.Add(radOff)).Mul(rotM).Mul(cadcore.Mat4Translate(center.Neg()))
				pl.put = func(_, dst *cadcore.PolyMesh) { dst.Transform(tMat) }
			} else {
				// Translate copy around center without changing part orientation.
				pl.put = func(src, dst *cadcore.PolyMesh) {
					curC := src.Bounds().Center()
					rel := curC.Sub(center)
					newC := center.Add(rotM.TransformPoint(rel)).Add(radOff)
					dst.Translate(newC.Sub(curC))
				}
			}
			out = append(out, pl)
		}

	case "along":
		path, closed := []cadcore.Vec3(nil), false
		var ok bool
		if pat.PathCurve.Set {
			path, closed, ok = c.curvePoints(pat.PathCurve, vars, false, obj)
		} else if path, ok = c.evalVec3Slice(pat.Path, vars, "pattern.along", obj); ok {
			for i := range path {
				path[i] = c.pt(path[i])
			}
		}
		if !ok {
			return nil, false
		}
		frames, ok := alongFrames(path, closed, count)
		if !ok {
			c.err(diag.CodeCADGeometry, pat.Span, "pattern.along", obj, "the path of a pattern needs two different points", "")
			return nil, false
		}
		for i, m := range frames {
			if pat.Rotate != nil && !*pat.Rotate {
				m = cadcore.Mat4Translate(m.TransformPoint(cadcore.Vec3{}))
			}
			out = append(out, patternPlace{i: i, size: 1, put: func(_, dst *cadcore.PolyMesh) { dst.Transform(m) }})
		}

	case "mirror":
		k := 0
		if pat.Axis != "" {
			k, _ = c.axisIndex(slices.Index([]string{"x", "y", "z"}, pat.Axis))
		}
		flip := cadcore.Vec3{X: 1, Y: 1, Z: 1}
		flip.SetAxis(k, -1)
		m := cadcore.Mat4Translate(center).Mul(cadcore.Mat4Scale(flip)).Mul(cadcore.Mat4Translate(center.Neg()))
		out = append(out, shifted(0, cadcore.Vec3{}), patternPlace{i: 1, size: 1, put: func(_, dst *cadcore.PolyMesh) { dst.Transform(m) }})
	}
	return out, true
}

// left removes the copies pat skips.
func (c *compiler) left(pls []patternPlace, pat *cadcore.PatternSpec, vars map[string]float64, obj string) ([]patternPlace, bool) {
	for k, sk := range pat.Skip {
		field := fmt.Sprintf("pattern.skip[%d]", k)
		var hit func(pl patternPlace) bool
		sp := sk.Index.Span
		if sk.Index.Set {
			v, ok := c.eval(sk.Index, vars, field, obj)
			if !ok {
				return nil, false
			}
			hit = func(pl patternPlace) bool { return float64(pl.i) == v }
		} else {
			v, ok := c.evalVec3(sk.Cell, vars, field, obj)
			if !ok {
				return nil, false
			}
			sp, v = sk.Cell.Span, c.extent(v)
			hit = func(pl patternPlace) bool {
				return pat.Kind == "grid" && float64(pl.cell[0]) == v.X && float64(pl.cell[1]) == v.Y && float64(pl.cell[2]) == v.Z
			}
		}
		n := len(pls)
		if pls = slices.DeleteFunc(pls, hit); len(pls) == n {
			c.err(diag.CodeCADGeometry, sp, field, obj, "no copy of the pattern has this number", "copies count from 0; a grid's also as [i, j, k] along x, y and z")
			return nil, false
		}
	}
	if len(pls) == 0 {
		c.err(diag.CodeCADGeometry, pat.Span, "pattern.skip", obj, "every copy is left out", "")
		return nil, false
	}
	return pls, true
}

// strays is a pattern's jitter with its amounts in kiln's frame.
type strays struct {
	offset, rot, scale cadcore.Vec3
	seed               int64
	key                string
}

// strays evaluates pattern k's jitter, nil when it has none. What a copy draws depends on the seed, the part's name and the copy's number, so neither another part nor the count changes it.
func (c *compiler) strays(pat *cadcore.PatternSpec, k int, vars map[string]float64, obj string) (*strays, bool) {
	j := &pat.Jitter
	st := &strays{seed: int64(j.Seed), key: obj + "#" + strconv.Itoa(k)}
	for _, f := range []struct {
		key string
		e   cadcore.Vec3Expr
		to  *cadcore.Vec3
		by  float64
	}{{"offset", j.Offset, &st.offset, 1}, {"rot", j.Rot, &st.rot, 1}, {"rotDeg", j.RotDeg, &st.rot, math.Pi / 180}, {"scale", j.Scale, &st.scale, 1}} {
		if !f.e.Set {
			continue
		}
		v, ok := c.evalVec3(f.e, vars, "pattern.jitter."+f.key, obj)
		if !ok {
			return nil, false
		}
		if v.X < 0 || v.Y < 0 || v.Z < 0 || f.key == "scale" && max(v.X, v.Y, v.Z) >= 1 {
			c.err(diag.CodeCADGeometry, f.e.Span, "pattern.jitter."+f.key, obj, "jitter is how far a copy may stray either way: a positive amount, and below 1 for scale", "")
			return nil, false
		}
		*f.to = c.extent(v.Scale(f.by))
	}
	return st, true
}

// at is the change of copy i of a part whose middle is ctr.
func (s *strays) at(i int, ctr cadcore.Vec3, uniform bool) cadcore.Mat4 {
	rnd := func(comp int) float64 { return 2*expr.Unit(s.key, s.seed, uint64(i)<<8|uint64(comp)) - 1 }
	v := func(a cadcore.Vec3, comp int) cadcore.Vec3 {
		return cadcore.Vec3{X: a.X * rnd(comp), Y: a.Y * rnd(comp+1), Z: a.Z * rnd(comp+2)}
	}
	sc := v(s.scale, 6)
	if uniform {
		sc.Y, sc.Z = sc.X, sc.X
	}
	return cadcore.Mat4Translate(ctr.Add(v(s.offset, 0))).Mul(cadcore.Mat4RotateEuler(v(s.rot, 3))).Mul(cadcore.Mat4Scale(sc.Add(cadcore.Vec3{X: 1, Y: 1, Z: 1}))).Mul(cadcore.Mat4Translate(ctr.Neg()))
}

// applyPattern repeats items by pattern k of its part, whose own material is mat. A pattern with parameters of its own has built each copy by itself: built holds them by number, and items is nil.
func (c *compiler) applyPattern(items []CompiledPart, built map[int][]CompiledPart, pat *cadcore.PatternSpec, k int, vars map[string]float64, mat, obj string) []CompiledPart {
	pls, ok := c.places(pat, vars, obj)
	if !ok {
		return nil
	}
	all := len(pls)
	if pls, ok = c.left(pls, pat, vars, obj); !ok {
		return nil
	}
	var stray *strays
	if pat.Jitter.Set {
		if stray, ok = c.strays(pat, k, vars, obj); !ok {
			return nil
		}
	}
	end, ok := c.evalOpt(pat.Scale, 1, vars, "pattern.scale", obj)
	if !ok {
		return nil
	}
	if end <= 0 || slices.ContainsFunc(pls, func(pl patternPlace) bool { return pl.size <= 0 }) {
		c.err(diag.CodeCADGeometry, pat.Span, "pattern.scale", obj, "a copy's scale must be positive", "")
		return nil
	}
	mats, ok := c.copyMaterials(pls, pat, k, obj)
	if !ok {
		return nil
	}
	// Copies set on points or along a path grow from the part's origin, which stands there, and others about their middle.
	origin := pat.Kind == "points" || pat.Kind == "along"
	var ctr cadcore.Vec3
	if stray != nil || end != 1 {
		if built == nil {
			ctr = combinedBounds(items).Center()
		}
	}
	js := pat.Jitter.Scale
	uniform := js.X == js.Y && js.Y == js.Z
	var out []CompiledPart
	dressed := false
	for p, pl := range pls {
		src := items
		if built != nil {
			src = built[pl.i]
			ctr = combinedBounds(src).Center()
		}
		if all > 1 {
			pl.size *= 1 + (end-1)*float64(pl.i)/float64(all-1)
		}
		change, changed := cadcore.Mat4Identity(), false
		if pl.size != 1 {
			about := ctr
			if origin {
				about = cadcore.Vec3{}
			}
			change, changed = cadcore.Mat4Translate(about).Mul(cadcore.Mat4Scale(cadcore.Vec3{X: pl.size, Y: pl.size, Z: pl.size})).Mul(cadcore.Mat4Translate(about.Neg())), true
		}
		if stray != nil {
			change, changed = change.Mul(stray.at(pl.i, ctr, uniform)), true
		}
		for _, it := range src {
			cp := it
			cp.Name = fmt.Sprintf("%s_%d", it.Name, pl.i)
			cp.Mesh = it.Mesh.Clone()
			cp.path = copied(it.path, pl.i)
			if changed {
				cp.Mesh.Transform(change)
			}
			pl.put(it.Mesh, cp.Mesh)
			if mats != nil && it.Material == mat {
				cp.Material, dressed = mats[p], true
			}
			out = append(out, cp)
		}
	}
	c.markCopies(out, items, built, pat, vars, obj)
	if mats != nil && !dressed {
		c.warn(diag.CodeCADRef, pat.Span, "pattern.materials", obj, "every part of a copy has a material of its own, so the pattern's materials colour nothing", "leave material out of the parts they should colour")
	}
	return out
}

// copyMaterials is the material of each place, nil when the pattern names none: the list in order when it has one for every copy, else a draw that gives no copy the one before it.
func (c *compiler) copyMaterials(pls []patternPlace, pat *cadcore.PatternSpec, k int, obj string) ([]string, bool) {
	if len(pat.Materials) == 0 {
		return nil, true
	}
	if !c.knowMaterials(pat.Materials, pat.Span, "pattern.materials", obj) {
		return nil, false
	}
	out := make([]string, len(pls))
	last := -1
	for p, pl := range pls {
		i := p
		if len(pat.Materials) < len(pls) {
			i = drawOther(expr.Unit(obj+"#"+strconv.Itoa(k)+"/material", int64(pat.Jitter.Seed), uint64(pl.i)), len(pat.Materials), last)
		}
		out[p], last = pat.Materials[i], i
	}
	return out, true
}

// drawOther is the choice out of n that u from 0 to 1 makes, or the next one when that is last: two neighbours of one colour would read as one piece.
func drawOther(u float64, n, last int) int {
	i := min(int(u*float64(n)), n-1)
	if i == last {
		i = (i + 1) % n
	}
	return i
}

// knowMaterials reports whether the file declares every material of names.
func (c *compiler) knowMaterials(names []string, sp cadcore.Span, field, obj string) bool {
	for _, m := range names {
		if _, ok := c.matMap[m]; !ok {
			c.err(diag.CodeCADRef, sp, field, obj, fmt.Sprintf("unknown material %q", m), "declare it under top-level materials:")
			return false
		}
	}
	return true
}

// buildCopies builds part pd once for every copy of its first pattern, each with the values the pattern's with gives it, and lays them out.
func (c *compiler) buildCopies(pd cadcore.PartDecl, name string, vars map[string]float64, scope map[string]placed, namePrefix, inheritedMat string, depth int) []CompiledPart {
	pats, full := pd.Patterns, name
	if namePrefix != "" {
		full = namePrefix + "." + name
	}
	for k := range pats[1:] {
		if len(pats[k+1].With) > 0 {
			c.err(diag.CodeSchema, pats[k+1].Span, "pattern.with", full, "only the first of several patterns takes with", "put the pattern whose copies differ first")
			return nil
		}
	}
	pat := &pats[0]
	pls, ok := c.places(pat, vars, full)
	if !ok {
		return nil
	}
	n := len(pls)
	if pls, ok = c.left(pls, pat, vars, full); !ok {
		return nil
	}
	pd.Patterns, pd.Name = nil, name
	built := make(map[int][]CompiledPart, len(pls))
	for _, pl := range pls {
		own := maps.Clone(vars)
		own["i"], own["n"], own["t"] = float64(pl.i), float64(n), 0
		if n > 1 {
			own["t"] = float64(pl.i) / float64(n-1)
		}
		one := pd
		one.With = slices.Clone(pd.With)
		for _, w := range pat.With {
			e := w.Expr
			if len(w.List) > 0 {
				e = w.List[pl.i%len(w.List)]
			}
			v, err := expr.Eval(e.Raw, own, expr.Seeded(int64(pat.Jitter.Seed), full+"/"+w.Name+"#"+strconv.Itoa(pl.i)))
			if err != nil {
				c.err(diag.CodeCADExpr, e.Span, "pattern.with."+w.Name, full, err.Error(), "")
				return nil
			}
			own[w.Name] = v
			if pd.Use != "" {
				// A template's own default would hide the value otherwise.
				one.With = slices.DeleteFunc(one.With, func(p cadcore.ParamDecl) bool { return p.Name == w.Name })
				one.With = append(one.With, cadcore.ParamDecl{Name: w.Name, Expr: cadcore.Expr{Raw: number(v), Set: true, Span: w.Span}, Span: w.Span})
			}
		}
		if built[pl.i] = c.buildPart(one, own, scope, namePrefix, inheritedMat, depth); built[pl.i] == nil {
			return nil
		}
	}
	mat := cmp.Or(pd.Material, inheritedMat)
	items := c.applyPattern(nil, built, pat, 0, vars, mat, full)
	for k := 1; k < len(pats) && items != nil; k++ {
		items = c.applyPattern(items, nil, &pats[k], k, vars, mat, full)
	}
	return items
}

// number writes v as an expression that evaluates to it.
func number(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }

// alongFrames are n places at equal steps along the path, from its first point to its last or all the way round a closed one: each turns +X ahead and carries +Y, which starts as nearly upright as the path allows, without twisting it.
func alongFrames(path []cadcore.Vec3, closed bool, n int) ([]cadcore.Mat4, bool) {
	pts := slices.CompactFunc(slices.Clone(path), func(a, b cadcore.Vec3) bool { return a.Sub(b).Len() < 1e-12 })
	if closed && len(pts) > 2 {
		pts = append(pts, pts[0])
	}
	if len(pts) < 2 {
		return nil, false
	}
	cum := make([]float64, len(pts))
	dirs := make([]cadcore.Vec3, len(pts)-1)
	for i := range dirs {
		d := pts[i+1].Sub(pts[i])
		cum[i+1], dirs[i] = cum[i]+d.Len(), d.Norm()
	}
	// A corner looks halfway between its two stretches.
	heads := make([]cadcore.Vec3, len(pts))
	for i := range heads {
		a, b := dirs[max(i-1, 0)], dirs[min(i, len(dirs)-1)]
		if closed && (i == 0 || i == len(pts)-1) {
			a, b = dirs[len(dirs)-1], dirs[0]
		}
		if heads[i] = a.Add(b); heads[i].Len() < 1e-9 {
			heads[i] = b
		}
		heads[i] = heads[i].Norm()
	}
	ups := make([]cadcore.Vec3, len(pts))
	ups[0] = firstUp(heads)
	for i := 1; i < len(ups); i++ {
		// The least turn from one heading to the next carries up along.
		ups[i] = across(turnBetween(heads[i-1], heads[i]).TransformPoint(ups[i-1]), heads[i])
	}
	total, steps := cum[len(cum)-1], float64(max(n-1, 1))
	if closed {
		steps = float64(n)
	}
	out := make([]cadcore.Mat4, n)
	for k := range out {
		s := total * float64(k) / steps
		i, _ := slices.BinarySearch(cum, s)
		i = min(max(i, 1), len(cum)-1)
		t := min(max((s-cum[i-1])/(cum[i]-cum[i-1]), 0), 1)
		x := heads[i-1].Lerp(heads[i], t).Norm()
		y := across(ups[i-1].Lerp(ups[i], t), x)
		out[k] = basis(x, y, x.Cross(y), pts[i-1].Lerp(pts[i], t))
	}
	return out, true
}

// firstUp is the direction +Y takes at the start of a path with these headings: up, or away from where the path leads when it starts straight up or down, so that an arch's copies stand outwards.
func firstUp(heads []cadcore.Vec3) cadcore.Vec3 {
	h, up := heads[0], cadcore.Vec3{Y: 1}
	if math.Abs(h.Y) < 1-1e-6 {
		return across(up, h)
	}
	for _, d := range heads {
		if flat := (cadcore.Vec3{X: d.X, Z: d.Z}); flat.Len() > 1e-6 {
			return across(flat.Scale(-h.Y), h)
		}
	}
	return cadcore.Vec3{X: -h.Y}
}

// across is the unit part of v square to the unit vector n.
func across(v, n cadcore.Vec3) cadcore.Vec3 { return v.Sub(n.Scale(v.Dot(n))).Norm() }

// turnBetween is the least rotation taking unit vector a to b.
func turnBetween(a, b cadcore.Vec3) cadcore.Mat4 {
	ax := a.Cross(b)
	if ax.Len() < 1e-9 {
		return cadcore.Mat4Identity()
	}
	return cadcore.Mat4RotateAxisAngle(ax.Norm(), math.Atan2(ax.Len(), a.Dot(b)))
}

// basis is the placement with these axes at o.
func basis(x, y, z, o cadcore.Vec3) cadcore.Mat4 {
	return cadcore.Mat4{{x.X, y.X, z.X, o.X}, {x.Y, y.Y, z.Y, o.Y}, {x.Z, y.Z, z.Z, o.Z}, {0, 0, 0, 1}}
}
