package collada

import (
	"fmt"
	"strconv"
)

// Morph is a morph controller: the names of its targets and their weights, which an animation may key.
type Morph struct {
	Name string
	// Method is NORMALIZED or RELATIVE; Mesh.Targets hold deltas either way.
	Method  string
	Targets []string
	Weights []float64
}

// Target is one morph target of a mesh: per vertex, the offset of its position, and of its normal or nil, from the mesh's.
type Target struct {
	Positions [][3]float64
	Normals   [][3]float64
}

// maxTargets bounds the targets of one morph controller.
const maxTargets = 1024

// morphController reads the morph element of controller ctrl once, nil (warned) when it holds no target the reader reads.
func (r *reader) morphController(ctrl *elem, cname string) *Morph {
	if m, ok := r.morphs[ctrl]; ok {
		return m.morph
	}
	r.morphs[ctrl] = &morphState{}
	me := ctrl.child("morph")
	mo := &Morph{Name: cname, Method: me.attr("method")}
	if mo.Method == "" {
		mo.Method = "NORMALIZED"
	}
	if mo.Method != "NORMALIZED" && mo.Method != "RELATIVE" {
		r.warn("morph", cname, fmt.Sprintf("method %s is read as NORMALIZED", mo.Method))
		mo.Method = "NORMALIZED"
	}
	var targets, weights *source
	for _, in := range me.path("targets").all("input") {
		s := r.readSource(r.ids[urlID(in.attr("source"))], cname)
		switch in.attr("semantic") {
		case "MORPH_TARGET":
			targets = s
		case "MORPH_WEIGHT":
			weights = s
			if s != nil {
				r.morphWeights[s.id] = ctrl
			}
		}
	}
	if targets == nil || targets.names == nil || targets.count == 0 {
		r.warn("morph", cname, "the morph names no targets; the base geometry is drawn")
		return nil
	}
	if targets.count > maxTargets {
		r.warn("morph", cname, fmt.Sprintf("%d targets; the first %d are kept", targets.count, maxTargets))
	}
	st := r.morphs[ctrl]
	used := map[string]bool{}
	for i := range min(targets.count, maxTargets) {
		id := targets.names[targets.offset+i*targets.stride]
		w := 0.0
		if v := weights.at(i); len(v) > 0 {
			w = v[0]
		}
		name := id
		if g := r.ids[id]; g != nil && g.attr("name") != "" {
			name = g.attr("name")
		}
		for k := 2; used[name]; k++ {
			name = id + "_" + strconv.Itoa(k)
		}
		used[name] = true
		mo.Targets = append(mo.Targets, name)
		mo.Weights = append(mo.Weights, w)
		st.ids = append(st.ids, id)
	}
	st.morph = mo
	return mo
}

// morphState is what the reader keeps of a morph controller: the morph and its targets' geometry ids.
type morphState struct {
	morph *Morph
	ids   []string
}

// positions returns the POSITION values of geometry id, nil when it has none.
func (r *reader) positions(id string) [][3]float64 {
	g := r.ids[id]
	if g == nil || g.name != "geometry" {
		return nil
	}
	for _, in := range g.path("mesh", "vertices").all("input") {
		if in.attr("semantic") != "POSITION" {
			continue
		}
		s := r.readSource(r.ids[urlID(in.attr("source"))], id)
		if s == nil || s.stride < 3 {
			return nil
		}
		out := make([][3]float64, s.count)
		for i := range out {
			v := s.at(i)
			out[i] = [3]float64{v[0], v[1], v[2]}
		}
		return out
	}
	return nil
}

// morphTargets returns base's targets for morph controller ctrl, each vertex's offsets read at the position it is welded from; a target that weighs fewer positions than base has, or whose geometry has none, is left out (warned) as zero offsets. Normal offsets are kept only for a NORMALIZED target whose geometry welds to the same vertices as base's.
func (r *reader) morphTargets(ctrl *elem, base *Mesh, cname string) []Target {
	st := r.morphs[ctrl]
	if st == nil || st.morph == nil {
		return nil
	}
	relative := st.morph.Method == "RELATIVE"
	out := make([]Target, len(st.ids))
	for ti, id := range st.ids {
		t := Target{Positions: make([][3]float64, len(base.Positions))}
		out[ti] = t
		pts := r.positions(id)
		short := pts == nil
		for _, p := range base.Points {
			short = short || p >= len(pts)
		}
		if short {
			r.warn("morph", cname, fmt.Sprintf("target %s has fewer positions than the base geometry; it is left out", id))
			continue
		}
		for i, p := range base.Points {
			d := pts[p]
			if !relative {
				d = sub(d, base.Positions[i])
			}
			t.Positions[i] = d
		}
		if base.Normals == nil || relative {
			continue
		}
		// The target's own geometry gives its normals; the polygons it counts are not drawn.
		polys := r.sc.Polygons
		tm := r.geometry(id, cname)
		r.sc.Polygons = polys
		if tm == nil || tm.Normals == nil || len(tm.Points) != len(base.Points) {
			continue
		}
		same := true
		for i := range tm.Points {
			same = same && tm.Points[i] == base.Points[i]
		}
		if !same {
			continue
		}
		t.Normals = make([][3]float64, len(base.Normals))
		for i, n := range tm.Normals {
			t.Normals[i] = sub(n, base.Normals[i])
		}
		out[ti] = t
	}
	return out
}
