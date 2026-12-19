// Package rig2d builds 2D skeletal mesh-deform rigs from sprites, as Spine's weighted meshes, Godot's Skeleton2D with Polygon2D and Unity's SpriteSkin do: a triangle mesh per part traced from its alpha, a bone hierarchy, per-vertex bone weights by heat diffusion over the mesh, and the files that carry them into each engine.
package rig2d

import (
	"cmp"
	"fmt"
	"image"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spritephysics"
)

// maxMeshVertices caps a part's mesh: the triangulator's cost grows with the square of its vertices, and engines skin far fewer.
const maxMeshVertices = 20000

// Vec is a point in pixels of the canvas from its top left, y down.
type Vec [2]float64

// Defaults of Options.
const (
	DefaultThreshold  = 0.5
	DefaultTolerance  = 2.0
	DefaultMinArea    = 4.0
	DefaultInfluences = 4
	DefaultMinWeight  = 0.01
)

// Options configures Build.
type Options struct {
	// Threshold is the alpha, as a fraction of full, a pixel must exceed to be inside a part's mesh; MinArea drops islands and holes of fewer square pixels; Tolerance is the farthest, in pixels, the mesh outline may stray from the traced one.
	Threshold, MinArea, Tolerance float64
	// Spacing is the distance in pixels between interior vertices and the longest outline edge; 0 picks a sixteenth of the part's longer side, at least 4.
	Spacing float64
	// Influences is the most bones that move a vertex, from 1 to 4.
	Influences int
	// MinWeight drops a vertex's influences below this weight before the rest are normalized.
	MinWeight float64
}

// DefaultOptions returns the defaults kiln rig2d uses.
func DefaultOptions() Options {
	return Options{Threshold: DefaultThreshold, MinArea: DefaultMinArea, Tolerance: DefaultTolerance, Influences: DefaultInfluences, MinWeight: DefaultMinWeight}
}

// Validate reports the first option out of range.
func (o Options) Validate() error {
	switch {
	case !(o.Threshold >= 0 && o.Threshold < 1):
		return fmt.Errorf("threshold must be from 0 up to 1, got %v", o.Threshold)
	case !(o.MinArea >= 0) || math.IsInf(o.MinArea, 0):
		return fmt.Errorf("min-area must be 0 or more square pixels, got %v", o.MinArea)
	case !(o.Tolerance >= 0) || o.Tolerance > 64:
		return fmt.Errorf("tolerance must be from 0 to 64 pixels, got %v", o.Tolerance)
	case !(o.Spacing == 0 || (o.Spacing >= 1 && o.Spacing <= 4096)):
		return fmt.Errorf("spacing must be 0 (auto) or from 1 to 4096 pixels, got %v", o.Spacing)
	case o.Influences < 1 || o.Influences > 4:
		return fmt.Errorf("influences must be from 1 to 4, got %d", o.Influences)
	case !(o.MinWeight >= 0 && o.MinWeight < 0.5):
		return fmt.Errorf("min-weight must be from 0 up to 0.5, got %v", o.MinWeight)
	}
	return nil
}

// Part is one layer of the character: its pixels on the whole canvas, drawn in the order the parts are given, back to front.
type Part struct {
	Name  string
	Image *image.NRGBA
}

// Bone is a bone in setup pose, from Head to Tail in canvas pixels; Parent indexes Bones, -1 for the root. Bones list parents before children.
type Bone struct {
	Name       string `json:"name"`
	ParentName string `json:"parent,omitempty"`
	Head       Vec    `json:"head"`
	Tail       Vec    `json:"tail"`
	Parent     int    `json:"-"`
}

// Length is the bone's length in pixels.
func (b Bone) Length() float64 { return math.Hypot(b.Tail[0]-b.Head[0], b.Tail[1]-b.Head[1]) }

// Angle is the bone's direction in radians, measured from +x toward +y (clockwise on screen, y down).
func (b Bone) Angle() float64 { return math.Atan2(b.Tail[1]-b.Head[1], b.Tail[0]-b.Head[0]) }

// Influence is one bone's weight on a vertex.
type Influence struct {
	Bone   int     `json:"bone"`
	Weight float64 `json:"weight"`
}

// Mesh is one part's triangle mesh, its islands one Region after another, largest first: each region's outline (in order around it), then its other vertices. Hull is the first region's outline length; triangles index Vertices; Weights holds each vertex's influences, heaviest first, summing to 1. Rect is the part's texture on the canvas and Image its pixels.
type Mesh struct {
	Name      string        `json:"name"`
	Bone      int           `json:"bone"`
	Rect      [4]int        `json:"rect"`
	Hull      int           `json:"hull"`
	Vertices  []Vec         `json:"vertices"`
	Triangles [][3]int      `json:"triangles"`
	Weights   [][]Influence `json:"weights"`
	Regions   []Region      `json:"regions"`
	// Loops are the traced outlines, islands' outer loops and their holes, which bound the triangles.
	Loops [][]Vec      `json:"-"`
	Image *image.NRGBA `json:"-"`
}

// Region is one island of a part's mesh: Vertices[First:End], the first Hull of them its outline in order, and Triangles[TriFirst:TriEnd], which index only the region's own vertices, so engines that take one outline per mesh can export each region on its own. Area is its outline's area less its holes', in square pixels.
type Region struct {
	First    int     `json:"first"`
	Hull     int     `json:"hull"`
	End      int     `json:"end"`
	TriFirst int     `json:"triFirst"`
	TriEnd   int     `json:"triEnd"`
	Area     float64 `json:"area"`
	// Loops are the region's outline and then its holes.
	Loops [][]Vec `json:"-"`
}

// Rig is a built rig: the canvas size, the bones and a mesh per part with pixels, back to front. Warnings name the islands left out of the meshes for being under Options.MinArea. Animations, which Build leaves empty, are the clips the Spine and NSGo Game files carry.
type Rig struct {
	Width      int         `json:"width"`
	Height     int         `json:"height"`
	Bones      []Bone      `json:"bones"`
	Meshes     []Mesh      `json:"meshes"`
	Skipped    []string    `json:"skipped,omitempty"`
	Warnings   []string    `json:"warnings,omitempty"`
	Animations []Animation `json:"-"`
}

// Origin is where the skeleton's origin sits on the canvas: the root bone's head.
func (r *Rig) Origin() Vec { return r.Bones[0].Head }

// Build meshes every part, weights it to the skeleton's bones and returns the rig. Every island of a part's alpha of at least Options.MinArea becomes a region of its mesh, and smaller ones are left out with a warning. Parts with no pixels above the threshold are skipped and listed in Rig.Skipped.
func Build(parts []Part, sk *Skeleton, opts Options) (*Rig, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	if len(parts) == 0 {
		return nil, fmt.Errorf("no parts")
	}
	b := parts[0].Image.Bounds()
	if b.Dx() > maxCoord || b.Dy() > maxCoord {
		return nil, fmt.Errorf("canvas %dx%d is larger than %d pixels a side", b.Dx(), b.Dy(), maxCoord)
	}
	bones, err := sk.resolve()
	if err != nil {
		return nil, err
	}
	r := &Rig{Width: b.Dx(), Height: b.Dy(), Bones: bones}
	seen := map[string]bool{}
	for _, p := range parts {
		if p.Image.Bounds() != b {
			return nil, fmt.Errorf("part %q is %v, not the canvas %v", p.Name, p.Image.Bounds(), b)
		}
		if seen[p.Name] {
			return nil, fmt.Errorf("two parts are named %q", p.Name)
		}
		seen[p.Name] = true
	}
	for name := range sk.Parts {
		if !seen[name] {
			return nil, fmt.Errorf("skeleton parts: no part named %q", name)
		}
	}
	for _, p := range parts {
		m, specks, ok, err := buildMesh(p, opts)
		if err != nil {
			return nil, fmt.Errorf("part %q: %w", p.Name, err)
		}
		for _, sp := range specks {
			r.Warnings = append(r.Warnings, fmt.Sprintf("part %q: left out an island of %v square pixels around (%v, %v), under the minimum area of %v", p.Name, round4(sp.Area), round4(sp.Center[0]), round4(sp.Center[1]), opts.MinArea))
		}
		if !ok {
			r.Skipped = append(r.Skipped, p.Name)
			continue
		}
		allowed, slot := sk.partBones(p.Name, bones)
		if err := weigh(&m, bones, allowed, opts); err != nil {
			return nil, fmt.Errorf("part %q: %w", p.Name, err)
		}
		m.Bone = slot
		if slot < 0 {
			m.Bone = dominantBone(&m, len(bones))
		}
		r.Meshes = append(r.Meshes, m)
	}
	if len(r.Meshes) == 0 {
		return nil, fmt.Errorf("no part has pixels above alpha %v", opts.Threshold)
	}
	return r, nil
}

// dominantBone is the bone carrying the most weight over the mesh, the slot's bone when the skeleton names none.
func dominantBone(m *Mesh, n int) int {
	sum := make([]float64, n)
	for _, ws := range m.Weights {
		for _, w := range ws {
			sum[w.Bone] += w.Weight
		}
	}
	best := 0
	for i := range sum {
		if sum[i] > sum[best]+1e-9 {
			best = i
		}
	}
	return best
}

// buildMesh traces the part's alpha into outlines and triangulates them with interior vertices, one region per island, and returns the islands too small to mesh; ok is false for a part with nothing above the threshold.
func buildMesh(p Part, opts Options) (Mesh, []spritephysics.Speck, bool, error) {
	b := p.Image.Bounds()
	po := spritephysics.DefaultOptions()
	po.Threshold, po.MinArea, po.Tolerance = opts.Threshold, opts.MinArea, opts.Tolerance
	sheet, err := spritephysics.Trace(p.Image, p.Name, spritephysics.WholeImage(p.Name, b.Dx(), b.Dy(), nil), po)
	if err != nil {
		return Mesh{}, nil, false, err
	}
	polys, specks := sheet.Frames[0].Polygons, sheet.Frames[0].Specks
	if len(polys) == 0 {
		return Mesh{}, specks, false, nil
	}
	toVec := func(loop [][2]float64) []Vec {
		out := make([]Vec, len(loop))
		for i, q := range loop {
			out[i] = Vec(q)
		}
		return out
	}
	type island struct {
		outer []Vec
		holes [][]Vec
		area  float64
	}
	isl := make([]island, len(polys))
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i, pl := range polys {
		isl[i] = island{outer: toVec(pl.Outer), area: math.Abs(loopArea(toVec(pl.Outer)))}
		for _, h := range pl.Holes {
			isl[i].holes = append(isl[i].holes, toVec(h))
		}
		for _, q := range isl[i].outer {
			x0, y0, x1, y1 = min(x0, q[0]), min(y0, q[1]), max(x1, q[0]), max(y1, q[1])
		}
	}
	slices.SortStableFunc(isl, func(a, b island) int { return cmp.Compare(b.area, a.area) })
	spacing := opts.Spacing
	if spacing == 0 {
		spacing = max(4, math.Round(max(x1-x0, y1-y0)/16))
	}
	// Outline points snap to the triangulator's grid here, so the loops bound exactly the triangles built on them.
	snap := func(loop []Vec) []Vec {
		loop = subdivide(loop, spacing)
		for i, v := range loop {
			loop[i] = Vec{math.Round(v[0]*gridScale) / gridScale, math.Round(v[1]*gridScale) / gridScale}
		}
		return loop
	}
	var loops [][]Vec
	// regionLoops[r] is the range of loops that bound island r: its outline, then its holes.
	regionLoops := make([][2]int, len(isl))
	for r, is := range isl {
		start := len(loops)
		loops = append(loops, snap(is.outer))
		for _, h := range is.holes {
			loops = append(loops, snap(h))
		}
		regionLoops[r] = [2]int{start, len(loops)}
	}
	m := Mesh{Name: p.Name, Loops: loops}
	rect := image.Rect(int(math.Floor(x0))-1, int(math.Floor(y0))-1, int(math.Ceil(x1))+1, int(math.Ceil(y1))+1).Intersect(b)
	m.Rect = [4]int{rect.Min.X, rect.Min.Y, rect.Dx(), rect.Dy()}
	m.Image = image.NewNRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
	for y := range rect.Dy() {
		copy(m.Image.Pix[y*m.Image.Stride:y*m.Image.Stride+4*rect.Dx()], p.Image.Pix[p.Image.PixOffset(rect.Min.X, rect.Min.Y+y):])
	}

	var pts []ipt
	index := map[ipt]int{}
	addPt := func(v Vec) int {
		q := ipt{int64(math.Round(v[0] * gridScale)), int64(math.Round(v[1] * gridScale))}
		if i, ok := index[q]; ok {
			return i
		}
		index[q] = len(pts)
		pts = append(pts, q)
		return len(pts) - 1
	}
	loopIdx := make([][]int, len(loops))
	var cons []edge
	for li, loop := range loops {
		for _, v := range loop {
			loopIdx[li] = append(loopIdx[li], addPt(v))
		}
		for i, a := range loopIdx[li] {
			if c := loopIdx[li][(i+1)%len(loopIdx[li])]; c != a {
				cons = append(cons, edge{a, c})
			}
		}
	}
	for _, v := range interiorPoints(loops, x0, y0, x1, y1, spacing) {
		addPt(v)
	}
	if len(pts) > maxMeshVertices {
		return Mesh{}, nil, false, fmt.Errorf("its mesh would have %d vertices, more than %d; raise -spacing or -tolerance", len(pts), maxMeshVertices)
	}
	tris, _, err := triangulate(pts, cons)
	if err != nil {
		return Mesh{}, nil, false, err
	}
	pos := func(i int) Vec { return Vec{float64(pts[i].x) / gridScale, float64(pts[i].y) / gridScale} }
	// Keep the triangles inside an island: with every outline edge in the triangulation each triangle lies wholly inside or outside, so its centroid decides, and which island's loops hold it is its region. Islands do not overlap, so at most one does.
	regionTris := make([][][3]int, len(isl))
	for _, tr := range tris {
		a, bb, c := pos(tr[0]), pos(tr[1]), pos(tr[2])
		ctr := Vec{(a[0] + bb[0] + c[0]) / 3, (a[1] + bb[1] + c[1]) / 3}
		for ri, rl := range regionLoops {
			if insideLoops(loops[rl[0]:rl[1]], ctr) {
				regionTris[ri] = append(regionTris[ri], tr)
				break
			}
		}
	}
	// Number each region's vertices on their own, its outline in order first, then every other vertex its triangles use in insertion order; a point two islands' outlines happen to share is given to each.
	used := make([]bool, len(pts))
	for ri, rt := range regionTris {
		if len(rt) == 0 {
			continue
		}
		rl := regionLoops[ri]
		rg := Region{First: len(m.Vertices), TriFirst: len(m.Triangles), Loops: loops[rl[0]:rl[1]]}
		for _, l := range rg.Loops {
			rg.Area += loopArea(l)
		}
		local := map[int]int{}
		add := func(v int) {
			if _, ok := local[v]; !ok {
				local[v] = len(m.Vertices)
				m.Vertices = append(m.Vertices, pos(v))
			}
		}
		for _, v := range loopIdx[rl[0]] {
			add(v)
		}
		rg.Hull = len(m.Vertices) - rg.First
		clear(used)
		for _, tr := range rt {
			for _, v := range tr {
				used[v] = true
			}
		}
		for i := range pts {
			if used[i] {
				add(i)
			}
		}
		for _, tr := range rt {
			m.Triangles = append(m.Triangles, [3]int{local[tr[0]], local[tr[1]], local[tr[2]]})
		}
		rg.End, rg.TriEnd = len(m.Vertices), len(m.Triangles)
		m.Regions = append(m.Regions, rg)
	}
	if len(m.Regions) == 0 {
		return Mesh{}, specks, false, nil
	}
	m.Hull = m.Regions[0].Hull
	return m, specks, true, nil
}

// loopArea is the shoelace area of a closed loop, positive clockwise on screen (y down).
func loopArea(p []Vec) float64 {
	s := 0.0
	for i := range p {
		a, b := p[i], p[(i+1)%len(p)]
		s += a[0]*b[1] - a[1]*b[0]
	}
	return s / 2
}

// subdivide splits every edge of a closed loop longer than step into equal pieces no longer than it.
func subdivide(loop []Vec, step float64) []Vec {
	var out []Vec
	for i, a := range loop {
		b := loop[(i+1)%len(loop)]
		out = append(out, a)
		n := int(math.Ceil(math.Hypot(b[0]-a[0], b[1]-a[1])/step - 1e-9))
		for k := 1; k < n; k++ {
			t := float64(k) / float64(n)
			out = append(out, Vec{a[0] + t*(b[0]-a[0]), a[1] + t*(b[1]-a[1])})
		}
	}
	return out
}

// insideLoops reports whether p lies inside the loops by the even-odd rule, so holes are outside.
func insideLoops(loops [][]Vec, p Vec) bool {
	in := false
	for _, loop := range loops {
		for i, j := 0, len(loop)-1; i < len(loop); j, i = i, i+1 {
			a, b := loop[i], loop[j]
			if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < a[0]+(p[1]-a[1])*(b[0]-a[0])/(b[1]-a[1]) {
				in = !in
			}
		}
	}
	return in
}

// segDist is the distance from p to the segment a-b, and the closest point on it.
func segDist(p, a, b Vec) (float64, Vec) {
	dx, dy := b[0]-a[0], b[1]-a[1]
	l2 := dx*dx + dy*dy
	t := 0.0
	if l2 > 0 {
		t = min(max(((p[0]-a[0])*dx+(p[1]-a[1])*dy)/l2, 0), 1)
	}
	q := Vec{a[0] + t*dx, a[1] + t*dy}
	return math.Hypot(p[0]-q[0], p[1]-q[1]), q
}

// interiorPoints lays a triangular lattice of the given spacing over the box and keeps the points inside the loops at least half a spacing from every outline edge, row by row from the top left.
func interiorPoints(loops [][]Vec, x0, y0, x1, y1, spacing float64) []Vec {
	var out []Vec
	dy := spacing * math.Sqrt(3) / 2
	for j := 0; ; j++ {
		y := y0 + dy/2 + float64(j)*dy
		if y >= y1 {
			break
		}
		off := 0.0
		if j%2 == 1 {
			off = spacing / 2
		}
		for x := x0 + spacing/2 + off; x < x1; x += spacing {
			p := Vec{x, y}
			if !insideLoops(loops, p) || nearLoops(loops, p, spacing/2) {
				continue
			}
			out = append(out, p)
		}
	}
	return out
}

func nearLoops(loops [][]Vec, p Vec, d float64) bool {
	for _, loop := range loops {
		for i, a := range loop {
			if dist, _ := segDist(p, a, loop[(i+1)%len(loop)]); dist < d {
				return true
			}
		}
	}
	return false
}
