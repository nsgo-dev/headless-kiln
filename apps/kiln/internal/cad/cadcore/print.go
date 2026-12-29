package cadcore

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
)

// PrintProcess is the design limits of one additive manufacturing process, in metres and degrees.
type PrintProcess struct {
	Name string
	// LayerHeight sets how close to the lowest point a downward face must lie to rest on the build plate: half a layer.
	LayerHeight float64
	// MinWall is the thinnest wall the process prints.
	MinWall float64
	// MinPin is the thinnest pin or other feature thin in two directions that survives printing and cleanup.
	MinPin float64
	// MinHole is the narrowest hole that stays open.
	MinHole float64
	// MaxOverhang is how far from vertical a downward face may lean without support; 90 means the process needs no support at all.
	MaxOverhang float64
	// MaxBridge is the longest flat span printed between two supports without support; 0 means the process supports every flat underside.
	MaxBridge float64
	// MinClearance is the gap separate parts printed in place need so they do not fuse.
	MinClearance float64
	// BuildVolume is the printable extent along x, y (up, the build direction) and z.
	BuildVolume Vec3
}

// PrintProcesses are the built-in process presets, with typical design-guide limits for a common machine of each kind.
var PrintProcesses = []PrintProcess{
	{Name: "fdm", LayerHeight: 0.0002, MinWall: 0.0008, MinPin: 0.002, MinHole: 0.002, MaxOverhang: 45, MaxBridge: 0.01, MinClearance: 0.0004, BuildVolume: Vec3{0.25, 0.22, 0.21}},
	{Name: "sla", LayerHeight: 0.00005, MinWall: 0.0005, MinPin: 0.0005, MinHole: 0.0005, MaxOverhang: 45, MaxBridge: 0, MinClearance: 0.0005, BuildVolume: Vec3{0.145, 0.185, 0.145}},
	{Name: "sls", LayerHeight: 0.0001, MinWall: 0.0007, MinPin: 0.0008, MinHole: 0.0015, MaxOverhang: 90, MaxBridge: 0, MinClearance: 0.0003, BuildVolume: Vec3{0.165, 0.3, 0.165}},
}

// LookupPrintProcess returns the preset named name, case-insensitively.
func LookupPrintProcess(name string) (PrintProcess, bool) {
	for _, p := range PrintProcesses {
		if strings.EqualFold(p.Name, name) {
			return p, true
		}
	}
	return PrintProcess{}, false
}

// PrintUp is a candidate print orientation: the direction of the model, as authored, that points up the build direction.
type PrintUp struct {
	Label string
	Dir   Vec3
}

// PrintUps are the orientations automatic orientation tries, in the order that breaks ties: the six axes, as authored first, then the twelve 45-degree tilts between two of them.
var PrintUps = func() []PrintUp {
	axes := []struct {
		l string
		v Vec3
	}{{"+y", Vec3{0, 1, 0}}, {"-y", Vec3{0, -1, 0}}, {"+x", Vec3{1, 0, 0}}, {"-x", Vec3{-1, 0, 0}}, {"+z", Vec3{0, 0, 1}}, {"-z", Vec3{0, 0, -1}}}
	out := make([]PrintUp, 0, 18)
	for _, a := range axes {
		out = append(out, PrintUp{a.l, a.v})
	}
	for i := 0; i < len(axes); i += 2 {
		for j := i + 2; j < len(axes); j += 2 {
			for _, a := range axes[i : i+2] {
				for _, b := range axes[j : j+2] {
					out = append(out, PrintUp{a.l + b.l, a.v.Add(b.v).Norm()})
				}
			}
		}
	}
	return out
}()

// ParsePrintUp returns the candidate orientation labelled label, such as +y, -z or a tilt between two axes written in either order, +x+y or +y+x.
func ParsePrintUp(label string) (PrintUp, bool) {
	l := strings.ToLower(strings.TrimSpace(label))
	for _, u := range PrintUps {
		if u.Label == l || (len(l) == 4 && u.Label == l[2:]+l[:2]) {
			return u, true
		}
	}
	return PrintUp{}, false
}

// PrintPart is one separately printed body of a model, in world space with +Y up.
type PrintPart struct {
	Name string
	Mesh *PolyMesh
}

// PrintFlag marks what a triangle needs or lacks to print.
type PrintFlag uint8

const (
	// PrintSupport marks a downward face that needs support.
	PrintSupport PrintFlag = 1 << iota
	// PrintLongBridge marks the underside of a bridge longer than the process spans.
	PrintLongBridge
	// PrintThin marks a face whose wall is thinner than the process prints.
	PrintThin
	// PrintSmallHole marks a face of a hole narrower than the process keeps open.
	PrintSmallHole
	// PrintThinPin marks a face of a pin thinner than the process prints.
	PrintThinPin
)

// PrintFeature is the smallest hole or thinnest pin under a process's limit: its size, a point on it and how many wall thickness samples lie on such features.
type PrintFeature struct {
	Size    float64
	At      Vec3
	Samples int
}

// PrintRegion is one connected area of faces that need support or one too-long bridge: its area projected on the build plate, its longest unsupported span for a bridge, and its area-weighted centre.
type PrintRegion struct {
	Area   float64
	Span   float64
	Center Vec3
}

// PrintPartReport is one part's printability at the chosen orientation.
type PrintPartReport struct {
	Name     string
	Topology TopologyReport
	// SupportArea is the area of the faces that need support, projected on the build plate.
	SupportArea float64
	// Supports are the connected areas that need support, largest first.
	Supports []PrintRegion
	// LongBridges are the flat undersides spanning two supports farther than the process bridges, longest first.
	LongBridges []PrintRegion
	Hole        *PrintFeature
	Pin         *PrintFeature
	// Tris and Flags are the part's triangles, as authored, and what each needs, for a heatmap.
	Tris  [][3]Vec3
	Flags []PrintFlag
}

// PrintOrientation is how the whole model prints with one side up.
type PrintOrientation struct {
	Up PrintUp
	// Axis and Degrees rotate the model as authored so Up points up.
	Axis    Vec3
	Degrees float64
	// Size is the model's extent along the build x, y (up) and z once rotated.
	Size        Vec3
	Fits        bool
	SupportArea float64
}

// PrintReport is the printability of a model of one or more parts.
type PrintReport struct {
	Process     PrintProcess
	Orientation PrintOrientation
	// Orientations are every candidate, best first: fitting the build volume, then least support area, then lowest.
	Orientations []PrintOrientation
	// Scale is the largest uniform scale under 1 at which the model fits the build volume at the chosen orientation; 1 when it fits.
	Scale float64
	Parts []PrintPartReport
}

// printMesh is a part triangulated once for every orientation.
type printMesh struct {
	name     string
	verts    []Vec3
	tris     [][3]int
	normals  []Vec3
	areas    []float64
	edgeTris map[EdgeKey][]int
	bvh      *TriBVH
	topo     TopologyReport
}

func newPrintMesh(p PrintPart) *printMesh {
	m := p.Mesh
	// The triangles are the wall thickness BVH's, in its order, so a sample's face is an index into tris.
	pm := &printMesh{name: p.Name, verts: m.Verts, edgeTris: make(map[EdgeKey][]int), topo: m.CheckTopology(), bvh: BuildMeshBVH(m)}
	for _, f := range m.Faces {
		for _, t := range m.TriangulateFace(f.Verts) {
			p0, p1, p2 := m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]]
			cr := p1.Sub(p0).Cross(p2.Sub(p0))
			i := len(pm.tris)
			pm.tris = append(pm.tris, t)
			pm.normals = append(pm.normals, cr.Norm())
			pm.areas = append(pm.areas, 0.5*cr.Len())
			if cr.LenSq() < 1e-30 {
				continue
			}
			for k := range 3 {
				key := MakeEdgeKey(t[k], t[(k+1)%3])
				pm.edgeTris[key] = append(pm.edgeTris[key], i)
			}
		}
	}
	return pm
}

func (pm *printMesh) centroid(t int) Vec3 {
	tr := pm.tris[t]
	return pm.verts[tr[0]].Add(pm.verts[tr[1]]).Add(pm.verts[tr[2]]).Scale(1.0 / 3.0)
}

// printRotation rotates the model so up points along +Y, by Degrees about Axis.
type printRotation struct {
	axis Vec3
	c, s float64
}

func newPrintRotation(up Vec3) printRotation {
	y := Vec3{0, 1, 0}
	k := up.Cross(y)
	c := up.Dot(y)
	if k.LenSq() < 1e-24 {
		if c > 0 {
			return printRotation{axis: Vec3{1, 0, 0}, c: 1}
		}
		return printRotation{axis: Vec3{1, 0, 0}, c: -1}
	}
	return printRotation{axis: k.Norm(), c: snapUnit(c), s: snapUnit(k.Len())}
}

// snapUnit removes the rounding noise of cosines and sines of multiples of 45 degrees so axis-aligned orientations rotate exactly.
func snapUnit(x float64) float64 {
	for _, v := range []float64{0, 1, -1} {
		if math.Abs(x-v) < 1e-12 {
			return v
		}
	}
	return x
}

func (r printRotation) apply(p Vec3) Vec3 {
	// Rodrigues' rotation formula.
	k := r.axis
	return p.Scale(r.c).Add(k.Cross(p).Scale(r.s)).Add(k.Scale(k.Dot(p) * (1 - r.c)))
}

func (r printRotation) degrees() float64 {
	return math.Atan2(r.s, r.c) * 180 / math.Pi
}

// printFrame is the whole model rotated to one orientation.
type printFrame struct {
	rot    printRotation
	rv     [][]Vec3 // rotated vertices per part
	plateY float64
	bounds BBox
}

func newPrintFrame(meshes []*printMesh, up Vec3) printFrame {
	f := printFrame{rot: newPrintRotation(up), bounds: EmptyBBox()}
	f.rv = make([][]Vec3, len(meshes))
	for i, pm := range meshes {
		used := make([]bool, len(pm.verts))
		for _, t := range pm.tris {
			used[t[0]], used[t[1]], used[t[2]] = true, true, true
		}
		f.rv[i] = make([]Vec3, len(pm.verts))
		for vi, v := range pm.verts {
			f.rv[i][vi] = f.rot.apply(v)
			if used[vi] {
				f.bounds.Expand(f.rv[i][vi])
			}
		}
	}
	f.plateY = f.bounds.Min.Y
	return f
}

// fitScale is the largest uniform scale, at most 1, at which size fits vol, turning the model a quarter turn about the build direction when that fits better.
func fitScale(size, vol Vec3) float64 {
	ratio := func(a, b float64) float64 {
		if a <= 0 {
			return math.Inf(1)
		}
		return b / a
	}
	straight := min(ratio(size.X, vol.X), ratio(size.Y, vol.Y), ratio(size.Z, vol.Z))
	turned := min(ratio(size.Z, vol.X), ratio(size.Y, vol.Y), ratio(size.X, vol.Z))
	return min(1, max(straight, turned))
}

// bridgeTiltCos is the cosine of the steepest lean from horizontal a downward face may have to count as the underside of a bridge.
const bridgeTiltCos = 0.98480775

// cos 10 degrees

// support marks the faces of part pi that need support in frame f, and returns its support regions and too-long bridges.
func (pm *printMesh) support(proc PrintProcess, f printFrame, pi int, flags []PrintFlag) (area float64, supports, bridges []PrintRegion) {
	if proc.MaxOverhang >= 90 {
		return 0, nil, nil
	}
	rv := f.rv[pi]
	sinMax := math.Sin(proc.MaxOverhang * math.Pi / 180)
	plateTol := max(proc.LayerHeight/2, 1e-7)
	down := make([]float64, len(pm.tris))
	need := make([]bool, len(pm.tris))
	for t, tr := range pm.tris {
		d := -f.rot.apply(pm.normals[t]).Y
		down[t] = d
		if d <= sinMax+1e-12 {
			continue
		}
		if max(rv[tr[0]].Y, rv[tr[1]].Y, rv[tr[2]].Y) <= f.plateY+plateTol {
			continue // rests on the build plate
		}
		need[t] = true
	}
	if proc.MaxBridge > 0 {
		cand := func(t int) bool { return need[t] && down[t] >= bridgeTiltCos }
		for _, comp := range pm.components(cand) {
			span, ok := pm.bridgeSpan(comp, rv, need)
			if !ok {
				continue // cantilevered: needs support
			}
			if span <= proc.MaxBridge {
				for _, t := range comp {
					need[t] = false
				}
				continue
			}
			r := pm.Region(comp, down)
			r.Span = span
			bridges = append(bridges, r)
			for _, t := range comp {
				flags[t] |= PrintLongBridge
			}
		}
	}
	for t := range pm.tris {
		if need[t] {
			flags[t] |= PrintSupport
			area += pm.areas[t] * down[t]
		}
	}
	for _, comp := range pm.components(func(t int) bool { return need[t] }) {
		supports = append(supports, pm.Region(comp, down))
	}
	slices.SortStableFunc(supports, func(a, b PrintRegion) int { return cmp.Compare(b.Area, a.Area) })
	slices.SortStableFunc(bridges, func(a, b PrintRegion) int { return cmp.Compare(b.Span, a.Span) })
	return area, supports, bridges
}

// components groups the triangles in, in order of their first triangle, into sets connected through shared edges.
func (pm *printMesh) components(in func(int) bool) [][]int {
	seen := make([]bool, len(pm.tris))
	var out [][]int
	for start := range pm.tris {
		if seen[start] || !in(start) {
			continue
		}
		seen[start] = true
		comp := []int{start}
		for i := 0; i < len(comp); i++ {
			tr := pm.tris[comp[i]]
			for k := range 3 {
				for _, n := range pm.edgeTris[MakeEdgeKey(tr[k], tr[(k+1)%3])] {
					if !seen[n] && in(n) {
						seen[n] = true
						comp = append(comp, n)
					}
				}
			}
		}
		slices.Sort(comp)
		out = append(out, comp)
	}
	return out
}

// region measures a set of downward faces: projected area and area-weighted centre.
func (pm *printMesh) Region(comp []int, down []float64) PrintRegion {
	var r PrintRegion
	var wsum float64
	for _, t := range comp {
		r.Area += pm.areas[t] * down[t]
		r.Center = r.Center.Add(pm.centroid(t).Scale(pm.areas[t]))
		wsum += pm.areas[t]
	}
	if wsum > 0 {
		r.Center = r.Center.Scale(1 / wsum)
	}
	return r
}

type seg2 struct {
	a, b   Vec2
	anchor bool
}

// bridgeSpan measures a flat downward region in frame coordinates rv: from points across it, the shortest line through each that ends on supporting walls at both ends, and the longest of those. ok is false when some point has no such line, so the region hangs off one side as a cantilever.
func (pm *printMesh) bridgeSpan(comp []int, rv []Vec3, need []bool) (span float64, ok bool) {
	in := make(map[int]bool, len(comp))
	for _, t := range comp {
		in[t] = true
	}
	var segs []seg2
	for _, t := range comp {
		tr := pm.tris[t]
		for k := range 3 {
			a, b := tr[k], tr[(k+1)%3]
			key := MakeEdgeKey(a, b)
			inside, anchor := 0, false
			for _, n := range pm.edgeTris[key] {
				if in[n] {
					inside++
					continue
				}
				if need[n] {
					continue // hangs too
				}
				nt := pm.tris[n]
				opp := nt[0] + nt[1] + nt[2] - a - b
				if opp < 0 || opp >= len(rv) {
					continue
				}
				if rv[opp].Y < 0.5*(rv[a].Y+rv[b].Y)-1e-9 {
					anchor = true // the neighbouring wall goes down from this edge
				}
			}
			if inside == 1 {
				segs = append(segs, seg2{Vec2{rv[a].X, rv[a].Z}, Vec2{rv[b].X, rv[b].Z}, anchor})
			}
		}
	}
	const maxSamples = 128
	stride := max(1, (len(comp)+maxSamples-1)/maxSamples)
	const dirs = 16
	for i := 0; i < len(comp); i += stride {
		tr := pm.tris[comp[i]]
		c := rv[tr[0]].Add(rv[tr[1]]).Add(rv[tr[2]]).Scale(1.0 / 3.0)
		p := Vec2{c.X, c.Z}
		best := math.Inf(1)
		for k := range dirs {
			th := math.Pi * float64(k) / dirs
			d := Vec2{math.Cos(th), math.Sin(th)}
			t1, a1 := castSeg2(p, d, segs)
			t2, a2 := castSeg2(p, d.Scale(-1), segs)
			if a1 && a2 {
				best = min(best, t1+t2)
			}
		}
		if math.IsInf(best, 1) {
			return 0, false
		}
		span = max(span, best)
	}
	return span, true
}

// castSeg2 returns the distance along the ray p + t*d to the nearest segment and whether that segment is an anchor.
func castSeg2(p, d Vec2, segs []seg2) (float64, bool) {
	best, anchor := math.Inf(1), false
	for _, s := range segs {
		e := s.b.Sub(s.a)
		den := d.Cross(e)
		if math.Abs(den) < 1e-18 {
			continue
		}
		w := s.a.Sub(p)
		t := w.Cross(e) / den
		u := w.Cross(d) / den
		if t > 1e-12 && u >= -1e-9 && u <= 1+1e-9 && t < best {
			best, anchor = t, s.anchor
		}
	}
	return best, anchor
}

// features finds the part's holes and pins under the process limits from the wall thickness samples: the inward ray across the material measures pins and walls, and an outward ray across the air in front of the sample measures holes. A thin wall or narrow gap counts as a pin or hole when a line through its middle, across the ray, is also at most twice as long: it is narrow in two directions. The sides of a pin need not lie across from each other, as those of a wall must: a pin of three or five sides has none that do.
func (pm *printMesh) features(proc PrintProcess, flags []PrintFlag) (hole, pin *PrintFeature) {
	b := pm.bvh
	if len(b.tris) == 0 {
		return nil, nil
	}
	reach := func(p, dir Vec3) float64 {
		h := b.Raycast(p, dir, 1e-12, math.Inf(1))
		if !h.Hit {
			return math.Inf(1)
		}
		return h.Dist
	}
	narrow := func(mid, n Vec3, size float64) bool {
		a := perpendicular(n)
		c := n.Cross(a)
		const lines = 8
		for k := range lines {
			th := math.Pi * float64(k) / lines
			d := a.Scale(math.Cos(th)).Add(c.Scale(math.Sin(th)))
			if reach(mid, d)+reach(mid, d.Neg()) <= 2*size {
				return true
			}
		}
		return false
	}
	note := func(f **PrintFeature, size float64, at Vec3) {
		if *f == nil {
			*f = &PrintFeature{Size: size, At: at}
		} else if size < (*f).Size {
			(*f).Size, (*f).At = size, at
		}
		(*f).Samples++
	}
	mark := func(s wallSample, f PrintFlag) {
		if s.tri >= 0 {
			flags[s.tri] |= f
		}
	}
	limit := max(proc.MinWall, proc.MinPin)
	for _, s := range wallSamples(b) {
		if th, across, ok := b.wallAcross(s.p, s.n.Neg(), 1); ok && th < limit {
			switch {
			case th < proc.MinPin && narrow(s.p.Sub(s.n.Scale(th/2)), s.n, th):
				mark(s, PrintThinPin)
				note(&pin, th, s.p)
			case across && th < proc.MinWall:
				mark(s, PrintThin)
			}
		}
		if g, _, ok := b.wallAcross(s.p, s.n, -1); ok && g < proc.MinHole && narrow(s.p.Add(s.n.Scale(g/2)), s.n, g) {
			mark(s, PrintSmallHole)
			note(&hole, g, s.p)
		}
	}
	return hole, pin
}

// perpendicular returns a unit vector perpendicular to n, chosen the same way every time.
func perpendicular(n Vec3) Vec3 {
	ax := Vec3{1, 0, 0}
	if math.Abs(n.X) > 0.6 {
		ax = Vec3{0, 1, 0}
	}
	return n.Cross(ax).Norm()
}

// AnalyzePrint checks parts, printed together, against proc with up pointing up the build direction, or, when up is nil, with the orientation that needs the least support.
func AnalyzePrint(parts []PrintPart, proc PrintProcess, up *PrintUp) (PrintReport, error) {
	if len(parts) == 0 {
		return PrintReport{}, fmt.Errorf("nothing to print: the model draws no triangles")
	}
	meshes := make([]*printMesh, len(parts))
	for i, p := range parts {
		meshes[i] = newPrintMesh(p)
	}
	rep := PrintReport{Process: proc}
	var total float64
	for _, pm := range meshes {
		for _, a := range pm.areas {
			total += a
		}
	}
	quantum := max(total*1e-9, 1e-18)
	type scored struct {
		o     PrintOrientation
		index int
	}
	cands := make([]scored, len(PrintUps))
	for i, u := range PrintUps {
		cands[i] = scored{orientationOf(meshes, proc, u), i}
	}
	slices.SortStableFunc(cands, func(a, b scored) int {
		if a.o.Fits != b.o.Fits {
			if a.o.Fits {
				return -1
			}
			return 1
		}
		if c := cmp.Compare(math.Round(a.o.SupportArea/quantum), math.Round(b.o.SupportArea/quantum)); c != 0 {
			return c
		}
		if c := cmp.Compare(math.Round(a.o.Size.Y/1e-9), math.Round(b.o.Size.Y/1e-9)); c != 0 {
			return c
		}
		return cmp.Compare(a.index, b.index)
	})
	for _, c := range cands {
		rep.Orientations = append(rep.Orientations, c.o)
	}
	chosen := rep.Orientations[0].Up
	if up != nil {
		chosen = *up
	}
	f := newPrintFrame(meshes, chosen.Dir)
	rep.Orientation = orientationOf(meshes, proc, chosen)
	rep.Scale = fitScale(rep.Orientation.Size, proc.BuildVolume)
	for i, pm := range meshes {
		flags := make([]PrintFlag, len(pm.tris))
		pr := PrintPartReport{Name: pm.name, Topology: pm.topo, Flags: flags}
		pr.SupportArea, pr.Supports, pr.LongBridges = pm.support(proc, f, i, flags)
		pr.Hole, pr.Pin = pm.features(proc, flags)
		pr.Tris = make([][3]Vec3, len(pm.tris))
		for t, tr := range pm.tris {
			pr.Tris[t] = [3]Vec3{pm.verts[tr[0]], pm.verts[tr[1]], pm.verts[tr[2]]}
		}
		rep.Parts = append(rep.Parts, pr)
	}
	return rep, nil
}

// Rotate turns point p of the model as authored to where it is printed with o.Up up.
func (o PrintOrientation) Rotate(p Vec3) Vec3 { return newPrintRotation(o.Up.Dir).apply(p) }

// orientationOf measures the whole model printed with u up.
func orientationOf(meshes []*printMesh, proc PrintProcess, u PrintUp) PrintOrientation {
	f := newPrintFrame(meshes, u.Dir)
	o := PrintOrientation{Up: u, Axis: f.rot.axis, Degrees: f.rot.degrees(), Size: f.bounds.Size()}
	o.Fits = fitScale(o.Size, proc.BuildVolume) >= 1
	for i, pm := range meshes {
		a, _, _ := pm.support(proc, f, i, make([]PrintFlag, len(pm.tris)))
		o.SupportArea += a
	}
	return o
}
