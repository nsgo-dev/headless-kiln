package sewing

import (
	"errors"
	"fmt"
	"math"
)

// Options steer Build; zero values take the defaults.
type Options struct {
	// EdgeLength is the triangles' target edge length in centimetres.
	EdgeLength float64
	// Thickness is the clearance the cloth keeps from the body, in metres.
	Thickness float64
	// SewSteps are the steps the seams take to close before they weld; MaxSteps bounds the whole drape.
	SewSteps, MaxSteps int
	// TexelDensity is the texture's pixels per centimetre of cloth, on a square texture TextureSize pixels wide.
	TexelDensity float64
	TextureSize  int
}

// Defaults of Options.
const (
	DefaultEdgeLength   = 2.5
	DefaultThickness    = 0.004
	DefaultSewSteps     = 120
	DefaultMaxSteps     = 600
	DefaultTexelDensity = 10
	DefaultTextureSize  = 2048
	// the solver's fixed settings, so a drape is the same on every run
	stepDT     = 1.0 / 60
	substeps   = 4
	iterations = 4
	gravity    = 9.81
	// uvPadding is the gap between UV islands in centimetres.
	uvPadding = 2
	// maxVertices bounds a garment's mesh.
	maxVertices = 200000
)

func (o *Options) defaults() error {
	if o.EdgeLength == 0 {
		o.EdgeLength = DefaultEdgeLength
	}
	if o.Thickness == 0 {
		o.Thickness = DefaultThickness
	}
	if o.SewSteps == 0 {
		o.SewSteps = DefaultSewSteps
	}
	if o.MaxSteps == 0 {
		o.MaxSteps = DefaultMaxSteps
	}
	if o.TexelDensity == 0 {
		o.TexelDensity = DefaultTexelDensity
	}
	if o.TextureSize == 0 {
		o.TextureSize = DefaultTextureSize
	}
	switch {
	case math.IsNaN(o.EdgeLength) || o.EdgeLength < 0.5 || o.EdgeLength > 50:
		return fmt.Errorf("edge length must be in [0.5, 50] cm, got %v", o.EdgeLength)
	case math.IsNaN(o.Thickness) || o.Thickness < 0 || o.Thickness > 0.1:
		return fmt.Errorf("thickness must be in [0, 0.1] m, got %v", o.Thickness)
	case o.SewSteps < 0 || o.MaxSteps < 1 || o.MaxSteps > 100000:
		return fmt.Errorf("sew steps must be at least 0 and max steps in [1, 100000]")
	case math.IsNaN(o.TexelDensity) || o.TexelDensity <= 0 || o.TextureSize < 1:
		return fmt.Errorf("texel density and texture size must be positive")
	}
	return nil
}

// PanelResult is one draped panel: its own mesh, with UVs the pattern's coordinates scaled to the texel density and moved to the panel's island.
type PanelResult struct {
	Name   string
	Fabric Fabric
	// Color is the panel's sRGB colour.
	Color     [3]float64
	Positions []v3
	Normals   []v3
	UVs       [][2]float64
	// Pattern is each vertex's point in the panel's plane, in centimetres.
	Pattern []v2
	// Tris are counter-clockwise seen from outside the garment.
	Tris [][3]int
	// Particle is each vertex's particle in the welded garment, shared by the vertices a seam joins.
	Particle []int
	// UVOrigin is the UV of the pattern point (MinX, MaxY): UV = UVOrigin + UVScale * (x - MinX, MaxY - y).
	UVOrigin   [2]float64
	MinX, MaxY float64
}

// Report is what a drape measured.
type Report struct {
	Panels    int `json:"panels"`
	Seams     int `json:"seams"`
	Folds     int `json:"folds"`
	Pins      int `json:"pins"`
	Vertices  int `json:"vertices"`
	Triangles int `json:"triangles"`
	// SewGap is the widest gap a seam still had when it welded, MaxSeamGap the widest after, in metres.
	SewGap     float64 `json:"sewGap"`
	MaxSeamGap float64 `json:"maxSeamGap"`
	// MaxPenetration is how deep any vertex or triangle centre lies inside the body, in metres.
	MaxPenetration float64 `json:"maxPenetration"`
	// MaxStretch is the largest ratio of a cloth edge's length to its length in the pattern.
	MaxStretch float64 `json:"maxStretch"`
	Steps      int     `json:"steps"`
	Stable     bool    `json:"stable"`
	// UVScale is the UV units per centimetre; UVSize the islands' extent in UV units, over 1 when they overflow the texture.
	UVScale float64    `json:"uvScale"`
	UVSize  [2]float64 `json:"uvSize"`
	// Mass is the garment's weight in kilograms.
	Mass float64 `json:"mass"`
}

// Result is a draped garment.
type Result struct {
	Panels []PanelResult
	Report Report
}

// placed is one panel ready to drape.
type placed struct {
	pn     *Panel
	mesh   *panelMesh
	fabric Fabric
	color  [3]float64
	base   int
	flip   bool
}

// Build drapes pattern p on body: triangulates its panels with seam edges sampled alike, places each on its arrangement surface, sews and simulates, and measures the result.
func Build(p *Pattern, body *Body, o Options) (*Result, error) {
	if err := o.defaults(); err != nil {
		return nil, err
	}
	if err := p.Validate(); err != nil {
		return nil, err
	}
	if len(body.Tris) == 0 || len(body.Regions) != len(body.Tris) {
		return nil, errors.New("the body has no triangles")
	}
	lm, err := findLandmarks(body.Joints)
	if err != nil {
		return nil, err
	}
	h := o.EdgeLength
	byName := map[string]int{}
	paths := make([][][]v2, len(p.Panels))
	lengths := make([][]float64, len(p.Panels))
	counts := make([][]int, len(p.Panels))
	for i := range p.Panels {
		pn := &p.Panels[i]
		byName[pn.Name] = i
		if paths[i], err = edgePaths(pn); err != nil {
			return nil, err
		}
		for e, path := range paths[i] {
			l := pathLength(path)
			if l < 1e-6 {
				return nil, fmt.Errorf("panel %q edge %d has no length", pn.Name, e)
			}
			lengths[i] = append(lengths[i], l)
			counts[i] = append(counts[i], max(1, int(math.Round(l/h))))
		}
	}
	// A seam's sides get the same number of pieces, shared among each side's edges by length.
	for _, s := range p.Seams {
		la, lb := 0.0, 0.0
		for _, e := range s.A.Edges {
			la += lengths[byName[s.A.Panel]][e]
		}
		for _, e := range s.B.Edges {
			lb += lengths[byName[s.B.Panel]][e]
		}
		n := max(int(math.Round(max(la, lb)/h)), len(s.A.Edges), len(s.B.Edges), 1)
		for _, side := range []SeamSide{s.A, s.B} {
			pi := byName[side.Panel]
			ls := make([]float64, len(side.Edges))
			for j, e := range side.Edges {
				ls[j] = lengths[pi][e]
			}
			for j, c := range apportion(ls, n) {
				counts[pi][side.Edges[j]] = c
			}
		}
	}

	// Body regions per vertex, for fitting the surfaces.
	verts := make([]v3, 0, 3*len(body.Tris))
	regions := make([]Region, 0, 3*len(body.Tris))
	for i, t := range body.Tris {
		verts = append(verts, t[0], t[1], t[2])
		regions = append(regions, body.Regions[i], body.Regions[i], body.Regions[i])
	}

	lm.topOfShoulders(verts, regions)

	var panels []placed
	total := 0
	for i := range p.Panels {
		pn := &p.Panels[i]
		m, err := triangulatePanel(pn, paths[i], counts[i], h)
		if err != nil {
			return nil, err
		}
		fab, _ := LookupFabric(pn.Fabric)
		if pn.Fabric == "" {
			fab, _ = LookupFabric(p.Fabric)
		}
		col := fab.Color
		if pn.Color != "" {
			col, _ = ParseColor(pn.Color)
		}
		panels = append(panels, placed{pn: pn, mesh: m, fabric: fab, color: col, base: total, flip: pn.Placement.Mirror})
		total += len(m.pts)
		if total > maxVertices {
			return nil, fmt.Errorf("the garment would have more than %d vertices; raise -edge", maxVertices)
		}
	}

	s := newSim(total, newCollider(body.Tris), o.Thickness)
	// Place every panel on its surface.
	for _, pl := range panels {
		pn := pl.pn
		sf, err := lm.surface(pn.Placement.Surface)
		if err != nil {
			return nil, fmt.Errorf("panel %q: %w", pn.Name, err)
		}
		sf.wrap = sf.wrap || pn.Placement.Wrap
		local := make([]v2, len(pl.mesh.pts))
		rot := pn.Placement.Rotate * math.Pi / 180
		cr, sr := math.Cos(rot), math.Sin(rot)
		for k, q := range pl.mesh.pts {
			if pn.Placement.Mirror {
				q[0] = -q[0]
			}
			q = v2{cr*q[0] - sr*q[1], sr*q[0] + cr*q[1]}
			q = add2(q, pn.Placement.Offset)
			local[k] = scale2(q, 0.01)
		}
		d := DefaultDistance
		if pn.Placement.Distance > 0 {
			d = pn.Placement.Distance
		}
		lf := sf.fit(verts, regions, local, d*0.01)
		for k, q := range local {
			s.x[pl.base+k] = lf.at(&sf, q[0], q[1])
		}
	}
	// Masses, stretch and bend constraints from the 2D rest shape.
	for _, pl := range panels {
		addPanelConstraints(s, pl)
		for _, pin := range pl.mesh.pins {
			s.pins = append(s.pins, pl.base+pin)
		}
	}
	// Seams: pair the vertices of each side in order.
	for _, sm := range p.Seams {
		a := seamVerts(panels[byName[sm.A.Panel]], sm.A)
		b := seamVerts(panels[byName[sm.B.Panel]], sm.B)
		if len(a) != len(b) {
			return nil, fmt.Errorf("internal: seam sides of %d and %d vertices", len(a), len(b))
		}
		for k := range a {
			s.seams = append(s.seams, [2]int{a[k], b[k]})
			s.gap0 = append(s.gap0, len3(sub3(s.x[a[k]], s.x[b[k]])))
		}
		addSeamBends(s, panels[byName[sm.A.Panel]], panels[byName[sm.B.Panel]], a, b)
	}
	steps, stable, sewGap := s.run(stepOptions{dt: stepDT, substeps: substeps, iterations: iterations, sewSteps: o.SewSteps, maxSteps: o.MaxSteps, gravity: gravity})
	for i := range s.x {
		s.x[i] = s.x[s.node[i]]
	}
	return finish(p, panels, s, o, steps, stable, sewGap)
}

// addPanelConstraints gives a panel's particles their mass and the panel's edges and bends their constraints, each edge's stiffness between the fabric's shear, on the bias, and its stretch, along or across the grain.
func addPanelConstraints(s *sim, pl placed) {
	m := pl.mesh
	g := v2{0, 1}
	if pl.pn.Grain != nil {
		g = scale2(*pl.pn.Grain, 1/len2(*pl.pn.Grain))
	}
	pt := func(i int) v2 { return scale2(m.pts[i], 0.01) }
	type side struct{ tri, opp int }
	edges := map[[2]int][]side{}
	var order [][2]int
	for ti, t := range m.tris {
		a := cross2(sub2(pt(t[1]), pt(t[0])), sub2(pt(t[2]), pt(t[0]))) / 2
		for k := range 3 {
			s.mass[pl.base+t[k]] += pl.fabric.Density * math.Abs(a) / 3
			s.friction[pl.base+t[k]] = pl.fabric.Friction
			e := [2]int{min(t[k], t[(k+1)%3]), max(t[k], t[(k+1)%3])}
			if _, ok := edges[e]; !ok {
				order = append(order, e)
			}
			edges[e] = append(edges[e], side{ti, t[(k+2)%3]})
		}
	}
	for i := range m.pts {
		if s.mass[pl.base+i] <= 0 {
			s.mass[pl.base+i] = 1e-6
		}
		s.w[pl.base+i] = 1 / s.mass[pl.base+i]
	}
	for _, e := range order {
		d := sub2(pt(e[1]), pt(e[0]))
		c := dot2(d, g) / len2(d)
		along := math.Abs(2*c*c - 1) // |cos 2θ|: 1 along or across the grain, 0 on the bias
		k := pl.fabric.Shear + (pl.fabric.Stretch-pl.fabric.Shear)*along
		s.cons = append(s.cons, dist{a: pl.base + e[0], b: pl.base + e[1], rest: len2(d), k: k, stretchOne: true})
		sides := edges[e]
		if len(sides) != 2 {
			continue
		}
		angle, fold := m.folds[e]
		k = pl.fabric.Bend
		if fold {
			k = max(k, 0.5)
		}
		rest := hingeRest(pt(e[0]), pt(e[1]), pt(sides[0].opp), pt(sides[1].opp), angle)
		s.cons = append(s.cons, dist{a: pl.base + sides[0].opp, b: pl.base + sides[1].opp, rest: rest, k: k})
	}
}

// hingeRest is the rest distance of bend points c and d either side of edge a-b, the hinge bent by angle radians from flat.
func hingeRest(a, b, c, d v2, angle float64) float64 {
	ab := sub2(b, a)
	l := len2(ab)
	u := scale2(ab, 1/l)
	lc, ld := dot2(sub2(c, a), u), dot2(sub2(d, a), u)
	hc, hd := math.Abs(cross2(u, sub2(c, a))), math.Abs(cross2(u, sub2(d, a)))
	return hingeDist(lc, ld, hc, hd, angle)
}

func hingeDist(lc, ld, hc, hd, angle float64) float64 {
	return math.Sqrt(max(0, (lc-ld)*(lc-ld)+hc*hc+hd*hd+2*hc*hd*math.Cos(angle)))
}

// seamVerts are a seam side's particles in its order.
func seamVerts(pl placed, side SeamSide) []int {
	var out []int
	for j, e := range side.Edges {
		vs := pl.mesh.edgeVerts[e]
		if j > 0 {
			vs = vs[1:]
		}
		for _, v := range vs {
			out = append(out, pl.base+v)
		}
	}
	if side.Reverse {
		for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
			out[i], out[j] = out[j], out[i]
		}
	}
	return out
}

// addSeamBends stiffens a seam against folding with a bend constraint across each of its pieces, between the two panels' triangles there, as though the panels lay flat side by side.
func addSeamBends(s *sim, pa, pb placed, a, b []int) {
	opp := func(pl placed, u, v int) (int, bool) {
		u, v = u-pl.base, v-pl.base
		for _, t := range pl.mesh.tris {
			for k := range 3 {
				if (t[k] == u && t[(k+1)%3] == v) || (t[k] == v && t[(k+1)%3] == u) {
					return t[(k+2)%3], true
				}
			}
		}
		return 0, false
	}
	pt := func(pl placed, i int) v2 { return scale2(pl.mesh.pts[i-pl.base], 0.01) }
	geom := func(pl placed, u, v, c int) (float64, float64) {
		a, b, q := pt(pl, u), pt(pl, v), pt(pl, c)
		ab := sub2(b, a)
		un := scale2(ab, 1/len2(ab))
		return dot2(sub2(q, a), un), math.Abs(cross2(un, sub2(q, a)))
	}
	k := min(pa.fabric.Bend, pb.fabric.Bend)
	for i := 1; i < len(a); i++ {
		ca, ok1 := opp(pa, a[i-1], a[i])
		cb, ok2 := opp(pb, b[i-1], b[i])
		if !ok1 || !ok2 {
			continue
		}
		lc, hc := geom(pa, a[i-1], a[i], ca+pa.base)
		ld, hd := geom(pb, b[i-1], b[i], cb+pb.base)
		s.cons = append(s.cons, dist{a: pa.base + ca, b: pb.base + cb, rest: hingeDist(lc, ld, hc, hd, 0), k: k})
	}
}

// finish builds the panels' meshes from the draped particles and measures the drape.
func finish(p *Pattern, panels []placed, s *sim, o Options, steps int, stable bool, sewGap float64) (*Result, error) {
	rep := Report{Panels: len(p.Panels), Seams: len(p.Seams), Pins: len(s.pins), Steps: steps, Stable: stable, SewGap: sewGap}
	for _, pn := range p.Panels {
		rep.Folds += len(pn.Folds)
	}
	// Normals per particle, so the two sides of a seam shade as one.
	nrm := make([]v3, len(s.x))
	for _, pl := range panels {
		for _, t := range pl.mesh.tris {
			a, b, c := s.node[pl.base+t[0]], s.node[pl.base+t[1]], s.node[pl.base+t[2]]
			if pl.flip {
				b, c = c, b
			}
			f := cross3(sub3(s.x[b], s.x[a]), sub3(s.x[c], s.x[a]))
			for _, v := range [3]int{a, b, c} {
				nrm[v] = add3(nrm[v], f)
			}
		}
	}
	scale := o.TexelDensity / float64(o.TextureSize)
	rep.UVScale = scale
	// UV islands: the panels' bounds in shelves, left to right and top to bottom.
	area, widest := 0.0, 0.0
	type box struct{ x0, y0, x1, y1 float64 }
	boxes := make([]box, len(panels))
	for i, pl := range panels {
		b := box{math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)}
		for _, q := range pl.mesh.pts {
			b = box{min(b.x0, q[0]), min(b.y0, q[1]), max(b.x1, q[0]), max(b.y1, q[1])}
		}
		boxes[i] = b
		area += (b.x1 - b.x0 + uvPadding) * (b.y1 - b.y0 + uvPadding)
		widest = max(widest, b.x1-b.x0+uvPadding)
	}
	shelf := max(widest, math.Sqrt(area)*1.2)
	cx, cy, rowH, extW := 0.0, 0.0, 0.0, 0.0
	origins := make([][2]float64, len(panels))
	for i, b := range boxes {
		w, hh := b.x1-b.x0+uvPadding, b.y1-b.y0+uvPadding
		if cx > 0 && cx+w > shelf {
			cx, cy, rowH = 0, cy+rowH, 0
		}
		origins[i] = [2]float64{cx + uvPadding/2, cy + uvPadding/2}
		cx += w
		rowH = max(rowH, hh)
		extW = max(extW, cx)
	}
	rep.UVSize = [2]float64{extW * scale, (cy + rowH) * scale}

	res := &Result{}
	for i, pl := range panels {
		m := pl.mesh
		b := boxes[i]
		pr := PanelResult{Name: pl.pn.Name, Fabric: pl.fabric, Color: pl.color, MinX: b.x0, MaxY: b.y1, UVOrigin: [2]float64{origins[i][0] * scale, origins[i][1] * scale}}
		for v, q := range m.pts {
			id := s.node[pl.base+v]
			pr.Positions = append(pr.Positions, s.x[id])
			pr.Normals = append(pr.Normals, norm3(nrm[id]))
			pr.Pattern = append(pr.Pattern, q)
			pr.Particle = append(pr.Particle, id)
			pr.UVs = append(pr.UVs, [2]float64{(origins[i][0] + q[0] - b.x0) * scale, (origins[i][1] + b.y1 - q[1]) * scale})
		}
		for _, t := range m.tris {
			if pl.flip {
				t[1], t[2] = t[2], t[1]
			}
			pr.Tris = append(pr.Tris, t)
		}
		rep.Vertices += len(pr.Positions)
		rep.Triangles += len(pr.Tris)
		res.Panels = append(res.Panels, pr)
	}
	for _, pr := range s.seams {
		rep.MaxSeamGap = max(rep.MaxSeamGap, len3(sub3(s.x[pr[0]], s.x[pr[1]])))
	}
	for _, c := range s.cons {
		if c.stretchOne && c.rest > 0 {
			rep.MaxStretch = max(rep.MaxStretch, len3(sub3(s.x[c.b], s.x[c.a]))/c.rest)
		}
	}
	depth := func(q v3) {
		if sd, _, _ := s.coll.query(q); sd < 0 {
			rep.MaxPenetration = max(rep.MaxPenetration, -sd)
		}
	}
	for i := range s.x {
		if s.active[i] {
			depth(s.x[i])
			rep.Mass += s.mass[i]
		}
	}
	for _, pr := range res.Panels {
		for _, t := range pr.Tris {
			depth(scale3(add3(add3(pr.Positions[t[0]], pr.Positions[t[1]]), pr.Positions[t[2]]), 1.0/3))
		}
	}
	res.Report = rep
	return res, nil
}
