package cadcompile

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadjoin"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadlay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
)

// fastenSpec is an evaluated fasten entry.
type fastenSpec struct {
	cadjoin.Want
	to       []string
	along    string
	material string
	// from is the group the entry stands in, whose parts it names first.
	from string
	span cadcore.Span
	obj  string
}

// partFasten gives the parts under a declaration its fasten entry, unless one below it has said otherwise.
func (c *compiler) partFasten(items []CompiledPart, pd *cadcore.PartDecl, vars map[string]float64, from, obj string) bool {
	e := &pd.Fasten
	f := &fastenSpec{Want: cadjoin.Want{Off: e.Off, Kind: cadjoin.Kind(e.Kind)}, to: e.To, along: e.Along, material: e.Material, from: from, span: e.Span, obj: obj}
	var ok bool
	if f.Size, ok = c.evalOpt(e.Size, 0, vars, "fasten.size", obj); !ok {
		return false
	}
	if f.Count, ok = c.evalIntOpt(e.Count, 0, vars, "fasten.count", obj); !ok {
		return false
	}
	if f.Gap, ok = c.evalOpt(e.Gap, 0, vars, "fasten.gap", obj); !ok {
		return false
	}
	if e.Gap.Set && f.Gap <= 0 {
		c.err(diag.CodeCADGeometry, e.Span, "fasten.gap", obj, "the gap between two heads must be positive", "leave it out for what suits their size")
		return false
	}
	f.Along = e.Along != ""
	if e.Size.Set && f.Size <= 0 || e.Count.Set && (f.Count < 1 || f.Count > 200) {
		c.err(diag.CodeCADGeometry, e.Span, "fasten", obj, "fasten takes a positive size, the width of a head, and a count of 1 to 200 heads a face", "leave both out for what suits the parts")
		return false
	}
	if e.Material != "" && !c.knowMaterials([]string{e.Material}, e.Span, "fasten.material", obj) {
		return false
	}
	for i := range items {
		if items[i].fasten == nil {
			items[i].fasten = f
		}
	}
	return true
}

// outlines keeps the edges that rows of heads go along, as they are before they are rounded.
func outlines(built []CompiledPart) {
	for i := range built {
		if f := built[i].fasten; f != nil && f.Along {
			built[i].rims = cadlay.Outlines(built[i].Mesh, f.along)
		}
	}
}

// presetStuff is what a material with a texture preset is made of, whatever it is called.
var presetStuff = map[string]cadjoin.Stuff{
	"brushed-metal": cadjoin.Steel, "painted-metal": cadjoin.Steel, "metal-plate": cadjoin.Steel, "hex-scifi": cadjoin.Steel,
	"wood": cadjoin.Wood, "planks": cadjoin.Wood, "bark": cadjoin.Living,
	"leather": cadjoin.Soft,
	"stone":   cadjoin.Stone, "brick": cadjoin.Stone, "tiles": cadjoin.Stone, "cobblestone": cadjoin.Stone, "concrete": cadjoin.Stone,
}

// stuffs tells what every material is made of.
func (c *compiler) stuffs() map[string]cadjoin.Stuff {
	out := make(map[string]cadjoin.Stuff, len(c.materials))
	preset := map[string]string{}
	for _, md := range c.doc.Materials {
		if md.Texture != nil {
			preset[md.Name] = md.Texture.Preset
		}
	}
	for _, m := range c.materials {
		mat := m.Material
		mat.Name = m.Name
		if s, ok := presetStuff[preset[m.Name]]; ok {
			out[m.Name] = s
		} else if c.opts.Stuff != nil {
			out[m.Name] = c.opts.Stuff(&mat)
		} else if mat.Metallic >= .5 {
			out[m.Name] = cadjoin.Steel
		}
	}
	return out
}

// joinParts are the built parts as package cadjoin takes them, with what the file's fasten entries want of them when wants is set.
func (c *compiler) joinParts(built []CompiledPart, plan *partnodes.Plan, stuff map[string]cadjoin.Stuff, wants bool) []cadjoin.Part {
	moved := map[string]bool{}
	for _, clip := range plan.Clips {
		for _, t := range clip.Tracks {
			moved[t.Node] = true
		}
	}
	above := make([]string, len(plan.Nodes))
	in := map[string]string{}
	for i, n := range plan.Nodes {
		if n.Parent >= 0 {
			above[i] = above[n.Parent]
		}
		if moved[n.Name] {
			above[i] += "/" + n.Name
		}
		for _, p := range n.Parts {
			in[p] = above[i]
		}
	}
	number := map[string]int{}
	out := make([]cadjoin.Part, len(built))
	for i := range built {
		p := &built[i]
		key := in[p.Name]
		for _, l := range p.path {
			if l.pivot {
				key += "|" + suffixed(l.full, l.copies)
			}
		}
		if _, ok := number[key]; !ok {
			number[key] = len(number)
		}
		out[i] = cadjoin.Part{Mesh: p.Mesh, Stuff: stuff[p.Material], Moves: number[key], Lapped: p.lapped, Edges: p.rims}
		if p.fasten == nil || !wants && !p.fasten.Off {
			continue
		}
		w := p.fasten.Want
		w.Round = stuff[p.fasten.material] == cadjoin.Brass
		if len(p.fasten.to) > 0 {
			w.To = make([]bool, len(built))
			for k := range built {
				w.To[k] = k != i && slices.ContainsFunc(p.fasten.to, func(name string) bool { return built[k].isCalled(name, p.fasten.from) })
			}
		}
		out[i].Want = &w
	}
	return out
}

// planks tells the parts that are drawn as several boards where those meet, so that no head stands on a seam.
func (c *compiler) planks(built []CompiledPart, parts []cadjoin.Part, unitScale float64) {
	if c.opts.Planks == nil {
		return
	}
	look := map[string]*scenemodel.Material{}
	for i := range c.materials {
		m := c.materials[i].Material
		m.Name = c.materials[i].Name
		look[m.Name] = &m
	}
	for _, md := range c.doc.Materials {
		if md.Texture != nil {
			delete(look, md.Name)
		}
	}
	all := cadcore.EmptyBBox()
	for i := range built {
		all.ExpandBox(built[i].Mesh.Bounds())
	}
	size := all.Size()
	for i := range parts {
		m := look[built[i].Material]
		if m == nil || parts[i].Stuff != cadjoin.Wood {
			continue
		}
		var tri []cadcore.Vec3
		for _, t := range parts[i].Mesh.Triangles() {
			for _, v := range t {
				tri = append(tri, v.Scale(unitScale))
			}
		}
		if p := c.opts.Planks(m, tri, unitScale*max(size.X, size.Y, size.Z)); p != nil {
			p.At, p.Width = p.At/unitScale, p.Width/unitScale
			parts[i].Planks = p
		}
	}
}

// isCalled reports whether p is, or is in, the part that the group from calls name.
func (p *CompiledPart) isCalled(name, from string) bool {
	for {
		full := strings.TrimPrefix(from+"."+name, ".")
		if slices.ContainsFunc(p.path, func(l level) bool { return l.full == full }) {
			return true
		}
		if from == "" {
			return false
		}
		// Else one further up, as in the group around from.
		from = from[:max(strings.LastIndexByte(from, '.'), 0)]
	}
}

// join lays what holds the parts together, each kind on a node as a part of its own.
func (c *compiler) join(built []CompiledPart, plan *partnodes.Plan, unitScale float64) []CompiledPart {
	asked := slices.ContainsFunc(built, func(p CompiledPart) bool { return p.fasten != nil && !p.fasten.Off })
	if !c.doc.Joints && !asked {
		return built
	}
	stuff := c.stuffs()
	steel, brass := c.metals(built, stuff)
	parts := c.joinParts(built, plan, stuff, true)
	c.planks(built, parts, unitScale)
	joints := cadjoin.Join(parts, cadjoin.Options{All: c.doc.Joints, Metal: steel != "", Round: stuff[steel] == cadjoin.Brass, Metre: 1 / unitScale})
	nodeOf := map[string]int{}
	names := map[string]bool{}
	for i, n := range plan.Nodes {
		for _, p := range n.Parts {
			nodeOf[p] = i
			names[p] = true
		}
	}
	type key struct {
		node     int
		kind     cadjoin.Kind
		material string
	}
	at := map[key]int{}
	done := map[*fastenSpec]bool{}
	for _, jt := range joints {
		a := &built[jt.A]
		mat := steel
		if jt.A == jt.B && jt.Like < 0 && brass != "" {
			// A row along an edge is there to be seen.
			mat = brass
		} else if jt.Like >= 0 {
			mat = built[jt.Like].Material
		} else if parts[jt.A].Stuff == cadjoin.Soft || parts[jt.B].Stuff == cadjoin.Soft {
			mat = brass
		}
		for _, p := range []int{jt.B, jt.A} {
			if f := built[p].fasten; f != nil && parts[p].Want != nil && f.Along == (jt.A == jt.B) && (parts[p].Want.To == nil || parts[p].Want.To[jt.A+jt.B-p]) {
				done[f] = true
				if f.material != "" {
					mat = f.material
				}
			}
		}
		if mat == "" {
			mat = a.Material
		}
		k := key{nodeOf[a.Name], jt.Kind, mat}
		i, ok := at[k]
		if !ok {
			i = len(built)
			at[k] = i
			base := plan.Nodes[k.node].Name + "_" + string(jt.Kind) + "s"
			name := base
			for n := 2; names[name]; n++ {
				name = base + "_" + strconv.Itoa(n)
			}
			names[name] = true
			built = append(built, CompiledPart{Name: name, Material: mat, Mesh: cadcore.NewPolyMesh(), Span: built[jt.A].Span, joint: true})
			plan.Nodes[k.node].Parts = append(plan.Nodes[k.node].Parts, name)
		}
		if a.bend != nil {
			built[i].heads = append(built[i].heads, head{len(built[i].Mesh.Verts), built[jt.A].bend, jt.Feet})
		}
		built[i].Mesh.Merge(jt.Mesh)
	}
	for i := range parts {
		f := built[i].fasten
		if f == nil || f.Off || done[f] {
			continue
		}
		done[f] = true
		c.warnUnjoined(built[:len(parts)], parts, i, f)
	}
	return built
}

// head is one joint in the mesh of those of its kind, from the vertex from on, the warps on what it holds and where its heads stand, facing which way.
type head struct {
	from int
	bend *mover
	feet [][2]cadcore.Vec3
}

// heads takes the joints along with the warps: each keeps its shape and goes with what it holds.
func (c *compiler) heads(built []CompiledPart) {
	for i := range built {
		hs := built[i].heads
		if len(hs) == 0 {
			continue
		}
		m := built[i].Mesh
		// The pieces of the mesh, by their first vertex: what bent it by hand may have added vertices at the end.
		first := make([]int, len(m.Verts))
		for v := range first {
			first[v] = v
		}
		find := func(v int) int {
			for first[v] != v {
				first[v] = first[first[v]]
				v = first[v]
			}
			return v
		}
		for _, f := range m.Faces {
			for _, v := range f.Verts[1:] {
				a, b := find(f.Verts[0]), find(v)
				first[max(a, b)] = min(a, b)
			}
		}
		box := map[int]*cadcore.BBox{}
		for v, p := range m.Verts {
			r := find(v)
			if box[r] == nil {
				e := cadcore.EmptyBBox()
				box[r] = &e
			}
			box[r].Expand(p)
		}
		put := map[int]func(cadcore.Vec3) cadcore.Vec3{}
		for v, p := range m.Verts {
			r := find(v)
			if put[r] == nil {
				k, _ := slices.BinarySearchFunc(hs, r+1, func(h head, v int) int { return cmp.Compare(h.from, v) })
				h, mid := &hs[max(k-1, 0)], box[r].Center()
				out, near := cadcore.Vec3{}, math.Inf(1)
				for _, f := range h.feet {
					if d := f[0].Sub(mid).LenSq(); d < near {
						out, near = f[1], d
					}
				}
				put[r] = stiff(h.bend.at, mid, box[r].Size().Len(), out)
			}
			m.Verts[v] = put[r](p)
		}
	}
}

// warnUnjoined says why the fasten entry f, which part i has, holds nothing.
func (c *compiler) warnUnjoined(built []CompiledPart, parts []cadjoin.Part, i int, f *fastenSpec) {
	to := "any other part"
	if len(f.to) > 0 {
		to = strings.Join(f.to, ", ")
		if !slices.Contains(parts[i].Want.To, true) {
			c.warn(diag.CodeCADNoEffect, f.span, "fasten.to", f.obj, fmt.Sprintf("fasten holds nothing: no part is called %s; there are %s", to, c.partNames(built)), "name a part of the file, its group first where two share a name")
			return
		}
	}
	if f.Along {
		c.warn(diag.CodeCADNoEffect, f.span, "fasten.along", f.obj, fmt.Sprintf("fasten lays no row along the edge of its face %s: there is none that is free and wide enough for a head", f.along), "name another of its faces, such as top, front or sides, or give a smaller size")
		return
	}
	what, fix := "no flat face of it, or of the other part, bears on the other with room for a head", "let the parts touch over more than the width of a head, or give a smaller size"
	if f.Kind == cadjoin.Collar || f.Kind == cadjoin.Weld {
		what, fix = "it is no rod that runs into the other part with surface all round it", "let it go into the other part, or use screw, bolt or rivet where flat faces meet"
	}
	c.warn(diag.CodeCADNoEffect, f.span, "fasten", f.obj, fmt.Sprintf("fasten holds nothing on %s: %s", to, what), fix)
}

// metals are the materials of the file's parts that nails and tacks are made of.
func (c *compiler) metals(built []CompiledPart, stuff map[string]cadjoin.Stuff) (steel, brass string) {
	used := map[string]bool{}
	for i := range built {
		used[built[i].Material] = true
	}
	for _, want := range []bool{true, false} {
		for _, m := range c.materials {
			if used[m.Name] != want {
				continue
			}
			switch stuff[m.Name] {
			case cadjoin.Steel:
				if steel == "" {
					steel = m.Name
				}
			case cadjoin.Brass:
				if brass == "" {
					brass = m.Name
				}
			}
		}
	}
	if steel == "" {
		steel = brass
	}
	if brass == "" {
		brass = steel
	}
	return steel, brass
}

// bareTries is how many pairs of parts BareJoints looks at: working out how one is held takes as long as building many parts, and the line it writes must cost next to nothing.
const bareTries = 32

// BareJoints says in one line that nothing shows what holds the parts together, in a file that says nothing of it and where joints: true would lay something, and names up to three places.
func (a *CompiledAssembly) BareJoints() []diag.Diagnostic {
	if a == nil || a.from == nil {
		return nil
	}
	named, _ := a.bareJoints()
	if len(named) == 0 {
		return nil
	}
	such := named[0]
	if n := len(named) - 1; n > 0 {
		such = strings.Join(named[:n], ", ") + " and " + named[n]
	}
	return []diag.Diagnostic{{
		Severity: diag.Info, Code: diag.CodeCADJointsBare, Stage: diag.StageCAD, File: a.from.doc.File, Field: "joints",
		Message: "nothing shows what holds the parts together, such as " + such,
		Fix:     "add joints: true at the top of the file for screws, pegs, rivets, collars and welds there, or fasten: {to: part} on one part",
	}}
}

// bareJoints names the first places where joints: true would hold two parts together, three at most, and counts the pairs it worked out for it.
func (a *CompiledAssembly) bareJoints() (named []string, tried int) {
	c, built, plan := a.from, a.Parts, a.Nodes
	if c.doc.JointsSet || slices.ContainsFunc(built, func(p CompiledPart) bool { return p.fasten != nil && !p.fasten.Off }) {
		return nil, 0
	}
	stuff := c.stuffs()
	steel, _ := c.metals(built, stuff)
	name := func(i int) string { return built[i].path[len(built[i].path)-1].full }
	seen := map[[2]string]bool{}
	tried = cadjoin.First(c.joinParts(built, plan, stuff, false), cadjoin.Options{All: true, Metal: steel != ""}, bareTries, func(a, b int) bool {
		// Copies of a pattern have one name and lie alike.
		pair := [2]string{min(name(a), name(b)), max(name(a), name(b))}
		again := seen[pair]
		seen[pair] = true
		return again
	}, func(jt cadjoin.Joint) bool {
		in := " on "
		if jt.Kind == cadjoin.Collar || jt.Kind == cadjoin.Weld {
			in = " in "
		}
		named = append(named, name(jt.A)+in+name(jt.B))
		return len(named) == 3
	})
	return named, tried
}
