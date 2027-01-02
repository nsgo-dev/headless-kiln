package cadcompile

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
)

// level is one of the parts of the file that a built part is in, or the part itself.
type level struct {
	// name is its own name and full the one with those of the groups around it.
	name, full string
	// copies are the numbers of the pattern copies it is, one for each of its patterns.
	copies []int
	// pivot is whether the file gives it a pivot.
	pivot bool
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
		it.path = append([]level{{name: name, full: full, pivot: pd.Pivot.Set}}, it.path...)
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

// nodes plans the nodes of the parts built: one for each part the file lists, in which the copies of a pattern and the parts of a group are together, and one of its own for every part further down with a pivot or a motion.
func (c *compiler) nodes(built []CompiledPart, unitScale float64) *partnodes.Plan {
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
			if len(l.copies) > 0 && (within || moves[l.full].copy) {
				apart[l.full] = true
				within = true
			}
			within = within || l.pivot || moves[l.full].whole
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
	for i := range built {
		it := &built[i]
		at, key := -1, ""
		for k := range it.path {
			l, marks := it.path[k], it.Mesh.Marks[k*markCount:(k+1)*markCount]
			key += "/" + l.name
			if k == 0 || l.pivot || moves[l.full].whole || apart[l.full] {
				at = node(key, at, l, false, marks[markFrame:])
			}
			if apart[l.full] {
				key = suffixed(key, l.copies)
				at = node(key+"#", at, l, true, marks)
			}
		}
		if at >= 0 {
			plan.Nodes[at].Parts = append(plan.Nodes[at].Parts, it.Name)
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
