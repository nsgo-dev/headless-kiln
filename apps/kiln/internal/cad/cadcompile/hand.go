package cadcompile

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadhand"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
)

// handSpec is an evaluated handmade entry.
type handSpec struct {
	set    bool
	amount float64
	seed   int64
}

// clothSpec are the evaluated folds and hem entries of one declaration.
type clothSpec struct {
	folds    *cadhand.Folds
	hem      bool
	width    float64
	material string
	span     cadcore.Span
	obj      string
}

func (c *compiler) evalHand(e cadcore.HandDecl, vars map[string]float64, obj string) (handSpec, bool) {
	if !e.Set || e.Off {
		return handSpec{set: e.Set}, true
	}
	a, ok := c.evalOpt(e.Amount, 1, vars, "handmade.amount", obj)
	if ok && (a < 0 || a > 5) {
		c.err(diag.CodeCADGeometry, e.Span, "handmade", obj, fmt.Sprintf("handmade takes an amount of 0 to 5, got %g", a), "1 is the work of a careful hand, 3 that of a clumsy one")
		ok = false
	}
	return handSpec{true, a, int64(e.Seed)}, ok
}

// partFinish gives the parts under a declaration what its handmade, folds and hem entries say, unless one below it has said otherwise.
func (c *compiler) partFinish(items []CompiledPart, pd *cadcore.PartDecl, vars map[string]float64, obj string) bool {
	if pd.Handmade.Set {
		h, ok := c.evalHand(pd.Handmade, vars, obj)
		if !ok {
			return false
		}
		for i := range items {
			if !items[i].hand.set {
				items[i].hand = h
			}
		}
	}
	folds, hem := pd.Folds.Set && !pd.Folds.Off, pd.Hem.Set && !pd.Hem.Off
	if !folds && !hem {
		return true
	}
	s := &clothSpec{hem: hem, material: pd.Hem.Material, span: pd.Folds.Span, obj: obj}
	if hem {
		s.span = pd.Hem.Span
		var ok bool
		if s.width, ok = c.evalOpt(pd.Hem.Width, 0, vars, "hem.width", obj); !ok {
			return false
		}
		if pd.Hem.Width.Set && s.width <= 0 {
			c.err(diag.CodeCADGeometry, s.span, "hem", obj, "hem takes a positive width", "leave it out for what suits the cloth")
			return false
		}
		if s.material != "" && !c.knowMaterials([]string{s.material}, s.span, "hem.material", obj) {
			return false
		}
	}
	if folds {
		f := &cadhand.Folds{Seed: int64(pd.Folds.Seed)}
		var ok, ok2 bool
		f.Count, ok = c.evalOpt(pd.Folds.Count, 0, vars, "folds.count", obj)
		f.Depth, ok2 = c.evalOpt(pd.Folds.Depth, 0, vars, "folds.depth", obj)
		if !ok || !ok2 {
			return false
		}
		if pd.Folds.Count.Set && (f.Count < 1 || f.Count > 60) || pd.Folds.Depth.Set && f.Depth <= 0 {
			c.err(diag.CodeCADGeometry, pd.Folds.Span, "folds", obj, "folds takes a count of 1 to 60 and a positive depth, how far a fold stands out", "leave both out for what suits the cloth")
			return false
		}
		if a := pd.Folds.Along; a != "" {
			f.Along = c.axisDir(a)
		}
		s.folds = f
	}
	for i := range items {
		if items[i].cloth == nil {
			items[i].cloth = s
			if !items[i].edges.set {
				// A bevel on so thin a border is neither seen nor leaves the sheet whole when it is laid in folds.
				items[i].edges = finishSpec{set: true, off: true}
			}
		}
	}
	return true
}

// drape lays the thin parts with folds in them and turns the border of those with a hem, which becomes a part of its own.
func (c *compiler) drape(built []CompiledPart, plan *partnodes.Plan) []CompiledPart {
	all := cadcore.EmptyBBox()
	count := len(built)
	for i := range built {
		all.ExpandBox(built[i].Mesh.Bounds())
	}
	near := 1e-4 * all.Size().Len()
	sheets := make([]*cadhand.Sheet, count)
	said := map[*clothSpec]bool{}
	for i := range built {
		s := built[i].cloth
		if s == nil {
			continue
		}
		if sheets[i] = cadhand.NewSheet(built[i].Mesh); sheets[i] == nil && !said[s] {
			said[s] = true
			c.warn(diag.CodeCADNoEffect, s.span, "folds", built[i].Name, fmt.Sprintf("folds and hem make cloth of a thin sheet, and %q is none", built[i].Name), "give it a hundredth of its width as thickness, or leave them out")
		}
	}
	done := make([]bool, count)
	for i := range count {
		s := built[i].cloth
		if sheets[i] == nil || done[i] {
			continue
		}
		// The pieces of one cloth, such as the stripes of an awning, touch each other and fall as one.
		piece := []int{i}
		done[i] = true
		for k := 0; k < len(piece); k++ {
			for q := range count {
				if !done[q] && sheets[q] != nil && built[q].cloth == s && cadcore.BoxesOverlap(built[piece[k]].Mesh.Bounds(), built[q].Mesh.Bounds(), near) {
					done[q] = true
					piece = append(piece, q)
				}
			}
		}
		if s.folds != nil {
			ss := make([]*cadhand.Sheet, len(piece))
			for k, q := range piece {
				ss[k] = sheets[q]
			}
			f := *s.folds
			f.Name = built[i].Name
			cadhand.Fold(ss, f)
			for _, q := range piece {
				built[q].Mesh = sheets[q].Body()
				outlines(built[q : q+1])
			}
		}
		if !s.hem {
			continue
		}
		for _, q := range piece {
			h := sheets[q].Hem(s.width)
			if h == nil {
				if !said[s] {
					said[s] = true
					c.warn(diag.CodeCADNoEffect, s.span, "hem", built[q].Name, fmt.Sprintf("the border of %q has no room for a hem", built[q].Name), "give a smaller width, or a border with fewer and longer sides")
				}
				continue
			}
			p := built[q]
			p.Name, p.Mesh, p.cloth = built[q].Name+"_hem", h, nil
			if s.material != "" {
				p.Material = s.material
			}
			for n := range plan.Nodes {
				if slices.Contains(plan.Nodes[n].Parts, built[q].Name) {
					plan.Nodes[n].Parts = append(plan.Nodes[n].Parts, p.Name)
					break
				}
			}
			built = append(built, p)
		}
	}
	return built
}

// handmade puts the parts that ask for it, or all of them where the file does, out of true. What lies on a moving node goes with the node, so that it still turns about its axle.
func (c *compiler) handmade(built []CompiledPart, plan *partnodes.Plan, unitScale float64) {
	all, ok := c.evalHand(c.doc.Handmade, c.vars, "")
	if !ok {
		return
	}
	box := cadcore.EmptyBBox()
	some := all.amount > 0
	for i := range built {
		box.ExpandBox(built[i].Mesh.Bounds())
		some = some || built[i].hand.amount > 0
	}
	if !some {
		return
	}
	leans := map[handSpec]*cadhand.Lean{}
	lean := func(h handSpec) *cadhand.Lean {
		if leans[h] == nil {
			leans[h] = cadhand.NewLean(box, h.amount, h.seed)
		}
		return leans[h]
	}
	moved := map[string]bool{}
	for _, clip := range plan.Clips {
		for _, t := range clip.Tracks {
			moved[t.Node] = true
		}
	}
	shift := map[string]*cadcore.Vec3{}
	under := make([]*cadcore.Vec3, len(plan.Nodes))
	for i := range plan.Nodes {
		n := &plan.Nodes[i]
		if n.Parent >= 0 {
			under[i] = under[n.Parent]
		}
		o := cadcore.Vec3{X: n.Origin[0], Y: n.Origin[1], Z: n.Origin[2]}.Scale(1 / unitScale)
		if moved[n.Name] && under[i] == nil {
			s := lean(all).At(o)
			under[i] = &s
		}
		if under[i] != nil {
			o = o.Add(*under[i]).Scale(unitScale)
			n.Origin = [3]float64{o.X, o.Y, o.Z}
		}
		for _, p := range n.Parts {
			shift[p] = under[i]
		}
	}
	for i := range built {
		p := &built[i]
		h := p.hand
		if !h.set {
			h = all
		}
		s := shift[p.Name]
		switch {
		case h.amount == 0 && s == nil:
			continue
		case h.amount == 0:
			// A part that is true still stands on one that leans as the file says.
			p.Mesh = p.Mesh.Clone()
			p.Mesh.Translate(*s)
			continue
		}
		p.Mesh = lean(h).Shape(p.Mesh, p.Name, p.joint || p.asIs && !p.piece, s)
	}
}
