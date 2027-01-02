package cadcompile

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadwarp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// level is one of the parts of the file that a built part is in, or the part itself.
type level struct {
	// name is its own name and full the one with those of the groups around it.
	name, full string
	// copies are the numbers of the pattern copies it is, one for each of its patterns.
	copies []int
	// pivot is whether the file gives it a pivot.
	pivot bool
	// warp is what bends it, once it stands where it belongs, and rigid whether it keeps its shape in the warps of the levels above it.
	warp  *cadwarp.Field
	rigid bool
}

// The marks of a level: its origin and a point along each of its axes, first its own and then those of all its copies together.
const (
	markFrame = 4
	markCount = 2 * markFrame
)

// mark puts the level of pd around items, which are still where they were drawn.
func (c *compiler) mark(items []CompiledPart, pd cadcore.PartDecl, vars map[string]float64, name, full string) bool {
	var at cadcore.Vec3
	if pd.Pivot.Set {
		v, ok := c.evalVec3(pd.Pivot, vars, "pivot", full)
		if !ok {
			return false
		}
		at = c.pt(v)
	}
	frame := []cadcore.Vec3{at, at.Add(c.pt(cadcore.Vec3{X: 1})), at.Add(c.pt(cadcore.Vec3{Y: 1})), at.Add(c.pt(cadcore.Vec3{Z: 1}))}
	for i := range items {
		it := &items[i]
		it.path = append([]level{{name: name, full: full, pivot: pd.Pivot.Set, rigid: pd.Rigid}}, it.path...)
		it.Mesh.Marks = slices.Concat(frame, frame, it.Mesh.Marks)
	}
	return true
}

func marksOf(items []CompiledPart) [][]cadcore.Vec3 {
	out := make([][]cadcore.Vec3, len(items))
	for i := range items {
		out[i] = items[i].Mesh.Marks
	}
	return out
}

// setMarks gives items the marks back that an op dropped.
func setMarks(items []CompiledPart, marks [][]cadcore.Vec3) {
	for i := range items {
		items[i].Mesh.Marks = marks[i]
	}
}

// copied is the path of copy i of a part with the path p.
func copied(p []level, i int) []level {
	if len(p) == 0 {
		return nil
	}
	p = slices.Clone(p)
	p[0].copies = append(slices.Clip(p[0].copies), i)
	return p
}

// markCopies puts the common origin of the copies out at the centre of a radial pattern and else in their middle. Its axes are those of the part that was copied, items, or of the first copy when built made each by itself.
func (c *compiler) markCopies(out, items []CompiledPart, built map[int][]CompiledPart, pat *cadcore.PatternSpec, vars map[string]float64, obj string) {
	if len(out) == 0 || len(out[0].path) == 0 {
		return
	}
	var at cadcore.Vec3
	if pat.Kind == "radial" {
		if pat.CenterPoint.Set {
			v, ok := c.evalVec3(pat.CenterPoint, vars, "pattern.center", obj)
			if !ok {
				return
			}
			at = c.pt(v)
		}
	} else {
		seen := map[int]bool{}
		for i := range out {
			if k := out[i].path[0].copies[len(out[i].path[0].copies)-1]; !seen[k] {
				seen[k] = true
				at = at.Add(out[i].Mesh.Marks[markFrame])
			}
		}
		at = at.Scale(1 / float64(len(seen)))
	}
	like := items
	if built != nil {
		like = built[slices.Min(slices.Collect(maps.Keys(built)))]
	}
	from := like[0].Mesh.Marks[markFrame:markCount]
	for i := range out {
		m := out[i].Mesh.Marks
		for k := range markFrame {
			m[markFrame+k] = at.Add(from[k].Sub(from[0]))
		}
	}
}

func suffixed(s string, copies []int) string {
	for _, i := range copies {
		s += "_" + strconv.Itoa(i)
	}
	return s
}

// nodes plans the nodes of the parts built: one for each part the file lists, in which the copies of a pattern and the parts of a group are together, and one of its own for every part further down with a pivot, a motion or a warp.
func (c *compiler) nodes(built []CompiledPart, ms []mover, unitScale float64) *partnodes.Plan {
	plan := &partnodes.Plan{}
	// What the tracks name.
	type hit struct{ whole, copy bool }
	moves := map[string]hit{}
	for _, m := range c.doc.Motions {
		for _, t := range m.Tracks {
			for i := range built {
				for _, l := range built[i].path {
					h := moves[l.full]
					h.whole = h.whole || names(t.Part, l.name, l.full)
					h.copy = h.copy || len(l.copies) > 0 && names(t.Part, suffixed(l.name, l.copies), suffixed(l.full, l.copies))
					moves[l.full] = h
				}
			}
		}
	}
	// A level whose copies have to be told apart: one of them moves, or has a node within.
	apart := map[string]bool{}
	for i := range built {
		p, within := built[i].path, false
		for k := len(p) - 1; k >= 0; k-- {
			l := &p[k]
			if len(l.copies) > 0 && (within || moves[l.full].copy || l.warp != nil) {
				apart[l.full] = true
				within = true
			}
			within = within || l.pivot || moves[l.full].whole || l.warp != nil
		}
	}
	type made struct {
		level level
		copy  bool
		frame [markFrame]cadcore.Vec3
	}
	index := map[string]int{}
	var all []made
	node := func(key string, parent int, l level, one bool, marks []cadcore.Vec3) int {
		if n, ok := index[key]; ok {
			return n
		}
		n := len(all)
		index[key] = n
		m := made{level: l, copy: one}
		copy(m.frame[:], marks)
		all = append(all, m)
		o := m.frame[0].Scale(unitScale)
		plan.Nodes = append(plan.Nodes, partnodes.Node{Parent: parent, Origin: [3]float64{o.X, o.Y, o.Z}})
		return n
	}
	// stand is where the warps take the frame of level k of part i.
	stand := func(i, k int, f []cadcore.Vec3) []cadcore.Vec3 {
		if ms == nil {
			return f
		}
		return ms[i].frame(k, f)
	}
	for i := range built {
		it := &built[i]
		at, key := -1, ""
		for k := range it.path {
			l, marks := it.path[k], it.Mesh.Marks[k*markCount:(k+1)*markCount]
			key += "/" + l.name
			if k == 0 || l.pivot || moves[l.full].whole || apart[l.full] || l.warp != nil {
				at = node(key, at, l, false, stand(i, k, marks[markFrame:]))
			}
			if apart[l.full] {
				key = suffixed(key, l.copies)
				at = node(key+"#", at, l, true, stand(i, k, marks[:markFrame]))
			}
		}
		if at >= 0 {
			n := &plan.Nodes[at]
			if n.Parts = append(n.Parts, it.Name); ms != nil && n.Warp == nil && ms[i].unit == len(it.path) {
				n.Warp = ms[i].path().Moved(unitScale, cadcore.Vec3{})
			}
		}
	}
	// A short name where there is one of it.
	label := func(m *made, full bool) string {
		s := m.level.name
		if full {
			s = m.level.full
		}
		if m.copy {
			s = suffixed(s, m.level.copies)
		}
		return s
	}
	count := map[string]int{}
	for i := range all {
		count[label(&all[i], false)]++
	}
	used := map[string]bool{}
	for i := range all {
		s := label(&all[i], count[label(&all[i], false)] > 1)
		for base, k := s, 2; used[s]; k++ {
			s = base + "~" + strconv.Itoa(k)
		}
		used[s] = true
		plan.Nodes[i].Name = s
	}
	for mi, m := range c.doc.Motions {
		field := "motion"
		if len(c.doc.Motions) > 1 {
			field = fmt.Sprintf("motion[%d]", mi)
		}
		clip := partnodes.Clip{Name: m.Name, Loop: !m.Once}
		ok := true
		number := func(e cadcore.Expr, def float64, f string) float64 {
			v, good := c.evalOpt(e, def, c.vars, f, m.Name)
			ok = ok && good
			return v
		}
		clip.Seconds = number(m.Seconds, 4, field+".seconds")
		for ti, t := range m.Tracks {
			f := fmt.Sprintf("%s.tracks[%d]", field, ti)
			var hits []int
			for i := range all {
				if names(t.Part, label(&all[i], false), label(&all[i], true)) {
					hits = append(hits, i)
				}
			}
			if len(hits) == 0 {
				c.err(diag.CodeCADRef, t.Span, f+".part", t.Part, fmt.Sprintf("motion %s: no part is called %s; there are %s", m.Name, t.Part, c.partNames(built)), "name a part of the file, its group first where two share a name (lid.handle), or wheel_* for each copy of a pattern")
				continue
			}
			track := partnodes.Track{Kind: t.Kind, Ease: t.Ease, Times: number(t.Times, 1, f+".times"), Phase: number(t.Phase, 0, f+".phase"), From: number(t.From, 0, f+".at"), To: number(t.To, 0, f+".at")}
			switch t.Kind {
			case partnodes.Spin:
				track.By, track.Times = number(t.Turns, 1, f+".turns"), 0
			case partnodes.Bob, partnodes.Slide:
				track.By = number(t.By, 0, f+".by") * unitScale
			default:
				track.By = number(t.By, 0, f+".by")
			}
			if t.Kind == partnodes.Turn || t.Kind == partnodes.Slide {
				track.Times = 0
			}
			phase := track.Phase
			for k, h := range hits {
				track.Node, track.Phase = plan.Nodes[h].Name, phase
				if t.Each {
					track.Phase = float64(k) / float64(len(hits))
				}
				var d cadcore.Vec3
				along, _ := partnodes.AxisOf(t.Axis)
				for a, s := range along {
					d = d.Add(all[h].frame[1+a].Sub(all[h].frame[0]).Scale(s))
				}
				d = d.Norm()
				track.Axis = [3]float64{d.X, d.Y, d.Z}
				clip.Tracks = append(clip.Tracks, track)
			}
		}
		if !ok || diag.HasErrors(c.diags) {
			continue
		}
		if slices.ContainsFunc(plan.Clips, func(o partnodes.Clip) bool { return o.Name == clip.Name }) {
			c.err(diag.CodeSchema, m.Span, field+".name", m.Name, fmt.Sprintf("two motions are called %s", m.Name), "give each a name of its own")
			continue
		}
		if err := clip.Check(); err != nil {
			c.err(diag.CodeSchema, m.Span, field, m.Name, fmt.Sprintf("motion %s: %v", m.Name, err), "")
			continue
		}
		for _, t := range clip.Jumps() {
			c.warn(diag.CodeCADNoEffect, m.Span, field, t.Node, fmt.Sprintf("motion %s loops, but the %s of %s does not end where it began, so it jumps", m.Name, t.Kind, t.Node), "give it a whole number of turns or times, or set loop: false")
		}
		plan.Clips = append(plan.Clips, clip)
	}
	return plan
}

// MotionLost warns, for an assembly that takes the model of file as one part, of the motion it leaves behind.
func (a *CompiledAssembly) MotionLost(file string) []diag.Diagnostic {
	if a == nil || a.Nodes == nil || len(a.Nodes.Clips) == 0 {
		return nil
	}
	return []diag.Diagnostic{{
		Severity: diag.Warning, Code: diag.CodeCADNoEffect, Stage: diag.StageMesh, File: file, Field: "motion",
		Message: "an assembly moves its parts as a whole, so the motion in this file is left out",
		Fix:     "make what moves a part of the assembly and give the assembly the motion",
	}}
}

// names reports whether the pattern of a track names a part by its own or its full name. A star stands for no more than one name of a full one.
func names(pattern, name, full string) bool {
	for _, s := range []string{name, full} {
		if ok, err := path.Match(strings.ReplaceAll(pattern, ".", "/"), strings.ReplaceAll(s, ".", "/")); ok && err == nil || pattern == s {
			return true
		}
	}
	return false
}

// partNames lists the parts of the file that a track can name, as far as a line holds them.
func (c *compiler) partNames(built []CompiledPart) string {
	var out []string
	for i := range built {
		for _, l := range built[i].path {
			s := l.full
			if len(l.copies) > 0 {
				s += " (each copy: " + l.name + "_*)"
			}
			if !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
	}
	const most = 24
	if len(out) > most {
		out = append(out[:most], "...")
	}
	return strings.Join(out, ", ")
}

func frameOfMarks(m []cadcore.Vec3) cadwarp.Frame {
	return cadwarp.Frame{O: m[0], X: m[1].Sub(m[0]), Y: m[2].Sub(m[0]), Z: m[3].Sub(m[0])}
}

// carry is what one warp does to a part: exact, which does as leg says, moves every point by itself, and rigid, unless it is nil, the part or what it is in as one piece. level is that of the warp on the part's path, or -1 for the file's. From the level own on the part belongs to a body that stands by itself (cadwarp.Field.Upright), and plain is what the warp does to what is around that.
type carry struct {
	level, own          int
	leg                 cadwarp.Leg
	plain, exact, rigid func(cadcore.Vec3) cadcore.Vec3
}

// mover are the warps on a part, the innermost first, with unit the level that keeps its shape, or the number of levels for none, and tol how far its faces may stand off their curve.
type mover struct {
	carries []carry
	unit    int
	tol     float64
}

// path is the warps of a part that does not keep its shape.
func (m *mover) path() cadwarp.Path {
	var out cadwarp.Path
	for _, e := range m.carries {
		out = append(out, e.leg)
	}
	return out
}

// at is where the warps take a point of the part.
func (m *mover) at(v cadcore.Vec3) cadcore.Vec3 {
	for i := range m.carries {
		if w := &m.carries[i]; w.rigid != nil {
			v = w.rigid(v)
		} else {
			v = w.exact(v)
		}
	}
	return v
}

// frame takes the frame of a level of the part's path along, which stays square.
func (m *mover) frame(level int, f []cadcore.Vec3) []cadcore.Vec3 {
	f = slices.Clone(f)
	for i := range m.carries {
		w := &m.carries[i]
		if w.level > level {
			continue
		}
		run := w.rigid
		switch size := f[1].Sub(f[0]).Len(); {
		case level < w.own:
			run = stiff(w.plain, f[0], size, cadcore.Vec3{})
		case run == nil || level < m.unit:
			run = stiff(w.exact, f[0], size, cadcore.Vec3{})
		}
		for k := range f {
			f[k] = run(f[k])
		}
	}
	return f
}

// stiff is what at makes of a body of about the given size round c that keeps its shape. One that stands on a surface facing out, unless that is zero, stays square to it.
func stiff(at func(cadcore.Vec3) cadcore.Vec3, c cadcore.Vec3, size float64, out cadcore.Vec3) func(cadcore.Vec3) cadcore.Vec3 {
	x, y, z := cadwarp.Turn(at, c, 1e-4*max(size, 1e-9))
	face := y.Cross(z).Scale(out.X).Add(z.Cross(x).Scale(out.Y)).Add(x.Cross(y).Scale(out.Z))
	// Newton's iteration to the nearest rotation.
	for range 24 {
		d := 1 / x.Dot(y.Cross(z))
		x, y, z = x.Add(y.Cross(z).Scale(d)).Scale(.5), y.Add(z.Cross(x).Scale(d)).Scale(.5), z.Add(x.Cross(y).Scale(d)).Scale(.5)
	}
	if face.LenSq() > 0 {
		by := turnBetween(x.Scale(out.X).Add(y.Scale(out.Y)).Add(z.Scale(out.Z)).Norm(), face.Norm())
		x, y, z = by.TransformPoint(x), by.TransformPoint(y), by.TransformPoint(z)
	}
	to := at(c)
	return func(v cadcore.Vec3) cadcore.Vec3 {
		v = v.Sub(c)
		return to.Add(x.Scale(v.X)).Add(y.Scale(v.Y)).Add(z.Scale(v.Z))
	}
}

// evalWarp makes the field of a warp over items, which stand in the frame f, from where the warps further in take them.
func (c *compiler) evalWarp(decls []cadcore.WarpDecl, items []CompiledPart, f cadwarp.Frame, vars map[string]float64, obj string) (*cadwarp.Field, bool) {
	names := map[string]int{"x": 0, "y": 1, "z": 2}
	up := names[c.upAxis()]
	var pts []cadcore.Vec3
	ms := c.movers(items, nil)
	for i := range items {
		for _, v := range items[i].Mesh.Verts {
			if ms != nil {
				v = ms[i].at(v)
			}
			pts = append(pts, f.From(v))
		}
	}
	box := cadcore.EmptyBBox()
	for _, p := range pts {
		box.Expand(p)
	}
	steps := make([]cadwarp.Step, len(decls))
	for i, d := range decls {
		field := fmt.Sprintf("warp[%d].%s", i, d.Kind)
		s := cadwarp.Step{Kind: d.Kind, Axis: up, Whole: d.Whole}
		flat := [2]int{0, 1 + up%2}
		if size := box.Size(); size.Axis(flat[1]) > size.Axis(flat[0]) {
			flat[0], flat[1] = flat[1], flat[0]
		}
		if d.Kind == cadwarp.Sag {
			s.Axis = flat[0]
		}
		if d.Axis != "" {
			s.Axis = names[d.Axis]
		}
		if d.Kind == cadwarp.Sag && s.Axis == up {
			c.err(diag.CodeSchema, d.Span, field, obj, "what sags is a span across, not the axis that points up", "set axis to the way the span runs")
			return nil, false
		}
		if s.Toward = (s.Axis + 1) % 3; d.Dir != "" {
			s.Toward, s.Back = names[strings.TrimLeft(d.Dir, "+-")], d.Dir[0] == '-'
		} else if s.Axis == up {
			s.Toward = 0
		}
		if s.Toward == s.Axis {
			c.err(diag.CodeSchema, d.Span, field, obj, fmt.Sprintf("a bend along %s leans to one of the other axes, not to %s", "xyz"[s.Axis:s.Axis+1], d.Dir), "set dir, or axis, to another one")
			return nil, false
		}
		if d.Line != nil {
			line, ok := c.evalVec3Slice(d.Line, vars, field, obj)
			if !ok {
				return nil, false
			}
			for k := range line[1:] {
				if line[k+1].Axis(s.Axis) <= line[k].Axis(s.Axis) {
					c.err(diag.CodeSchema, d.Span, field, obj, fmt.Sprintf("point %d of the centre line lies no further along %s than the one before it", k+1, "xyz"[s.Axis:s.Axis+1]), "go from the foot to the far end")
					return nil, false
				}
			}
			s.Line = line
		} else {
			v, ok := c.eval(d.Amount, vars, field, obj)
			if !ok {
				return nil, false
			}
			if limit := map[string]float64{cadwarp.Bend: 350, cadwarp.Twist: 1080}[d.Kind]; limit > 0 {
				if math.Abs(v) > limit {
					c.err(diag.CodeCADGeometry, d.Span, field, obj, fmt.Sprintf("%s takes degrees up to %g, got %g", d.Kind, limit, v), "")
					return nil, false
				}
				v *= math.Pi / 180
			}
			s.Amount = v
		}
		steps[i] = s
	}
	fl, err := cadwarp.New(steps, pts, up)
	var far *cadwarp.TooFar
	if errors.As(err, &far) {
		d, most := decls[far.Index], far.Most
		fix := fmt.Sprintf("bring its points to %.2g of their way to the side, or spread them along the axis", most)
		if d.Line == nil {
			if d.Kind == cadwarp.Bend || d.Kind == cadwarp.Twist {
				most *= 180 / math.Pi
			}
			bound := "at most"
			if (d.Kind == cadwarp.Taper || d.Kind == cadwarp.Swell) && far.Step.Amount < 1 || most < 0 {
				bound = "at least"
			}
			fix = fmt.Sprintf("use %s: %.3g, %s", d.Kind, most, bound)
		}
		c.err(diag.CodeCADGeometry, d.Span, fmt.Sprintf("warp[%d].%s", far.Index, d.Kind), obj, fmt.Sprintf("warp step %d, %s, goes so far that the part folds over itself", far.Index, d.Kind), fix)
	}
	return fl, err == nil
}

// stiffLevel is the outermost level of the part that keeps its shape in a warp: one the file says is rigid or whose motion spins it, or the part itself when it is a gear, a thread or a model from a file.
func (c *compiler) stiffLevel(it *CompiledPart) int {
	for k, l := range it.path {
		if l.rigid {
			return k
		}
		for _, m := range c.doc.Motions {
			for _, t := range m.Tracks {
				if t.Kind == partnodes.Spin && (names(t.Part, l.name, l.full) || len(l.copies) > 0 && names(t.Part, suffixed(l.name, l.copies), suffixed(l.full, l.copies))) {
					return k
				}
			}
		}
	}
	if it.stiff {
		return len(it.path) - 1
	}
	return len(it.path)
}

// movers are the warps on each of items, with the file's after the others when it has one, or nil when there are none.
func (c *compiler) movers(items []CompiledPart, file *cadwarp.Field) []mover {
	if file == nil && !slices.ContainsFunc(items, func(p CompiledPart) bool {
		return slices.ContainsFunc(p.path, func(l level) bool { return l.warp != nil })
	}) {
		return nil
	}
	out := make([]mover, len(items))
	box := map[string]*cadcore.BBox{}
	known, holds := map[string]bool{}, map[string]bool{}
	// within is the name of the level k of a part, with the copy it is.
	within := func(it *CompiledPart, k int) string {
		var s strings.Builder
		for _, l := range it.path[:k+1] {
			s.WriteString("/" + suffixed(l.name, l.copies))
		}
		return s.String()
	}
	for i := range items {
		it := &items[i]
		out[i].unit = c.stiffLevel(it)
		for k, l := range it.path {
			if k != out[i].unit && l.warp == nil {
				continue
			}
			key := within(it, k)
			if box[key] == nil {
				e := cadcore.EmptyBBox()
				box[key] = &e
			}
			box[key].ExpandBox(it.Mesh.Bounds())
		}
	}
	for i := range items {
		it, m := &items[i], &out[i]
		reach := math.Inf(1)
		add := func(k int, w *cadwarp.Field, f cadwarp.Frame) {
			wide := w.Reach() * f.X.Len()
			reach = min(reach, wide)
			cr := carry{level: k, leg: cadwarp.Leg{Frame: f, Field: w}}
			plain := cr.leg
			cr.plain = plain.At
			// A body of its own in what this warp bends: what keeps its shape, or a narrow group with a warp of its own, such as a chimney.
			own := m.unit
			for j := k + 1; j < min(own, len(it.path)); j++ {
				if it.path[j].warp == nil {
					continue
				}
				if s := box[within(it, j)].Size(); max(s.X, s.Z) < wide/4 {
					own = j
					break
				}
			}
			if k < own && own < len(it.path) {
				// It goes where the warps before this one took it.
				b := *box[within(it, own)]
				mid := b.Center()
				foot := cadcore.Vec3{X: mid.X, Y: b.Min.Y, Z: mid.Z}
				for _, e := range m.carries {
					if e.level < own {
						mid, foot = e.exact(mid), e.exact(foot)
					}
				}
				at := f.From(mid)
				around := cadcore.EmptyBBox()
				half := b.Size().Scale(.5)
				for c := range 8 {
					v := half
					for a := range 3 {
						if c>>a&1 == 1 {
							v.SetAxis(a, -v.Axis(a))
						}
					}
					around.Expand(f.From(mid.Add(v)))
				}
				cr.own = own
				if key := strconv.Itoa(k) + within(it, own); !known[key] {
					known[key], holds[key] = true, w.Holds(around, at)
				}
				if holds[strconv.Itoa(k)+within(it, own)] {
					cr.leg.Body = &at
				}
				if own == m.unit {
					// What stands on the foot of the warp keeps its sole there, and what hangs higher its middle.
					share := min(max((f.From(foot).Axis(w.Up())-w.Box().Min.Axis(w.Up()))/(w.Box().Size().Axis(w.Up())/4), 0), 1)
					leg := cr.leg
					cr.rigid = stiff(leg.At, foot.Add(mid.Sub(foot).Scale(share)), wide, cadcore.Vec3{})
				}
			}
			leg := cr.leg
			cr.exact = leg.At
			m.carries = append(m.carries, cr)
		}
		for k := len(it.path) - 1; k >= 0; k-- {
			if w := it.path[k].warp; w != nil {
				add(k, w, frameOfMarks(it.Mesh.Marks[k*markCount:]))
			}
		}
		if file != nil {
			add(-1, file, c.fileFrame())
		}
		if len(m.carries) == 0 {
			continue
		}
		size := it.Mesh.Bounds().Size()
		if m.tol = reach / 2500; max(size.X, size.Y, size.Z) < reach/12 {
			// A small piece may stand off its curve by a share of its own thickness.
			m.tol = max(m.tol, min(reach/1000, min(size.X, size.Y, size.Z)/10))
		}
	}
	return out
}

func (c *compiler) fileFrame() cadwarp.Frame {
	return cadwarp.Frame{X: c.pt(cadcore.Vec3{X: 1}), Y: c.pt(cadcore.Vec3{Y: 1}), Z: c.pt(cadcore.Vec3{Z: 1})}
}

// warp gives the level of pd, the outermost of items, its warp, which is done once every part is placed, finished and joined (bent): all that reads the straight parts, such as the bevels, the joints and the texture coordinates, is made on them and goes along.
func (c *compiler) warp(items []CompiledPart, pd *cadcore.PartDecl, vars map[string]float64, obj string) bool {
	f, ok := c.evalWarp(pd.Warp, items, frameOfMarks(items[0].Mesh.Marks), vars, obj)
	for i := range items {
		items[i].path[0].warp = f
	}
	return ok
}

// settled is items with their warps done, for what has to see or cut them as they are.
func (c *compiler) settled(items []CompiledPart) []CompiledPart {
	ms := c.movers(items, nil)
	if ms == nil {
		return items
	}
	items = slices.Clone(items)
	for i := range items {
		it, m := &items[i], &ms[i]
		if len(m.carries) == 0 {
			continue
		}
		marks := it.Mesh.Marks
		_, it.Mesh = cadwarp.Cut(it.Mesh, m.at, m.tol)
		it.settled = true
		it.Mesh.Marks = nil
		it.path = slices.Clone(it.path)
		for k := range it.path {
			for _, f := range [2]int{k * markCount, k*markCount + markFrame} {
				it.Mesh.Marks = append(it.Mesh.Marks, m.frame(k, marks[f:f+markFrame])...)
			}
			it.path[k].warp = nil
		}
	}
	return items
}

// bent does the warps on p, whose mesh is in metres of which its units are metres each, and keeps the straight mesh beside it.
func (p *CompiledPart) bent(m *mover, metres float64) {
	if len(m.carries) == 0 {
		return
	}
	p.Carry = func(v cadcore.Vec3) cadcore.Vec3 { return m.at(v.Scale(1 / metres)).Scale(metres) }
	if m.unit == len(p.path) {
		p.Warp = m.path().Moved(metres, cadcore.Vec3{})
	}
	p.loose = m.tol * metres
	p.Straight, p.Mesh = cadwarp.Cut(p.Mesh, p.Carry, m.tol*metres)
}

// warnCovered says which parts that were in view the warps put behind others, as a low eave does a window.
func (c *compiler) warnCovered(asm *CompiledAssembly) {
	seen := make([]cadwarp.Seen, len(asm.Parts))
	for i := range asm.Parts {
		p := &asm.Parts[i]
		seen[i] = cadwarp.Seen{Straight: p.Mesh, Moved: p.Mesh, Carry: p.Carry, Loose: p.loose, Watched: !p.piece && !p.lapped}
		if p.Carry != nil {
			seen[i].Straight = p.Straight
		}
	}
	for _, v := range cadwarp.Cover(seen, map[string]int{"x": 0, "y": 1, "z": 2}[c.upAxis()]) {
		p, by := &asm.Parts[v.Part], &asm.Parts[v.By]
		c.warn(diag.CodeCADCovered, p.Span, "warp", p.Name, fmt.Sprintf("the warp puts %q in front of %q, which loses %.0f %% of what was open to view", by.Name, p.Name, 100*v.Share), fmt.Sprintf("move %s clear of it, or warp less", p.Name))
	}
}

// Triangulate is the triangles of the part by material, with normals. Those of a warped part are made while it is straight and taken along, so that a bend shades as smoothly as its surface runs.
func (p *CompiledPart) Triangulate() []cadcore.TriangulatedPart {
	if p.Carry == nil {
		return p.Mesh.Triangulate(p.Material)
	}
	tris := p.Straight.Triangulate(p.Material)
	for i := range tris {
		tris[i].Mesh, tris[i].Surfaces = carried(tris[i].Mesh, p.Carry), nil
	}
	return tris
}

// carried is m, whose points and normals at moves.
func carried(m render3d.Mesh, at func(cadcore.Vec3) cadcore.Vec3) render3d.Mesh {
	box := cadcore.EmptyBBox()
	wide := func(v math3d.Vec3) cadcore.Vec3 {
		return cadcore.Vec3{X: float64(v.X), Y: float64(v.Y), Z: float64(v.Z)}
	}
	single := func(v cadcore.Vec3) math3d.Vec3 {
		return math3d.Vec3{X: float32(v.X), Y: float32(v.Y), Z: float32(v.Z)}
	}
	for _, v := range m.Positions {
		box.Expand(wide(v))
	}
	h := 1e-4 * box.Size().Len()
	pos, nrm := make([]math3d.Vec3, len(m.Positions)), slices.Clone(m.Normals)
	for i, v := range m.Positions {
		p := wide(v)
		pos[i] = single(at(p))
		if i >= len(nrm) {
			continue
		}
		n := wide(nrm[i])
		side := cadcore.Vec3{X: 1}
		if math.Abs(n.X) > .7 {
			side = cadcore.Vec3{Y: 1}
		}
		s := n.Cross(side).Norm()
		t := n.Cross(s)
		along := func(d cadcore.Vec3) cadcore.Vec3 { return at(p.Add(d.Scale(h))).Sub(at(p.Sub(d.Scale(h)))) }
		if w := along(s).Cross(along(t)).Norm(); w.LenSq() > 0 {
			nrm[i] = single(w)
		}
	}
	m.Positions, m.Normals = pos, nrm
	return m
}
