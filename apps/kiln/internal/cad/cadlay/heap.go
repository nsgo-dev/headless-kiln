package cadlay

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/expr"
)

// HeapSpec is what a heap is made of, its lengths in the file's units.
type HeapSpec struct {
	// Form is chunk, broken lumps with flat faces, or stone, rounded ones.
	Form string
	// Size is how long a piece is about, and Height how far the heap rises in its middle, below 0 for as steep as such pieces lie.
	Size, Height float64
	// Wide is the heap's extent along x and z and At its middle. Without Wide it fills the hollow of what it lies on, or covers the flat top, and without HasAt it lies in the middle.
	Wide   vec2
	At     vec2
	HasAt  bool
	Jitter float64
	Seed   int64
	Key    string
	OnName string
}

// Lump is one piece of a heap and how far out it lies, from 0 in the middle to 1 at the edge.
type Lump struct {
	Mesh *cadcore.PolyMesh
	Out  float64
}

// heapCells is how many cells the longer side of a heap's plan is divided into.
const heapCells = 72

// plan is a heap seen from above: over each node of a grid the height of what it lies on, whether the heap reaches there, how far in from its edge and the height of its surface.
type plan struct {
	lo     vec2
	step   float64
	nx, nz int
	under  []float64
	in     []bool
	deep   []float64
	top    []float64
	most   float64
	// high is how far the middle rises over the edge, and hollow whether the heap fills one.
	high   float64
	hollow bool
}

// steepEnd is how much steeper a heap is at its edge than on the whole.
const steepEnd = 1.3

func (g *plan) at(i, k int) int { return k*(g.nx+1) + i }

// read is what field f holds at (x, z), between its nodes.
func (g *plan) read(f []float64, x, z float64) float64 {
	u, v := (x-g.lo.X)/g.step, (z-g.lo.Y)/g.step
	i, k := min(max(int(u), 0), g.nx-1), min(max(int(v), 0), g.nz-1)
	a, b := min(max(u-float64(i), 0), 1), min(max(v-float64(k), 0), 1)
	return (f[g.at(i, k)]*(1-a)+f[g.at(i+1, k)]*a)*(1-b) + (f[g.at(i, k+1)]*(1-a)+f[g.at(i+1, k+1)]*a)*b
}

// Heap piles pieces on solids: a core that fills the heap and a layer of pieces over it, which is all of it that shows.
func Heap(solids []Solid, sp HeapSpec) (core *cadcore.PolyMesh, lumps []Lump, err error) {
	g, err := planHeap(solids, sp)
	if err != nil {
		return nil, nil, err
	}
	area := 0.0
	for _, in := range g.in {
		if in {
			area += g.step * g.step
		}
	}
	// The pieces stand close enough to hide the core.
	step := .68 * sp.Size
	if n := area / (step * step); n > MaxPieces {
		return nil, nil, fmt.Errorf("pieces of %.3g would be about %.0f, more than %d: give a larger size", sp.Size, n, MaxPieces)
	}
	rnd := func(comp int) float64 { return expr.Unit(sp.Key, sp.Seed, uint64(len(lumps))<<8|uint64(comp)) }
	far := make([]float64, len(g.deep)) // from each place of the plan to the nearest piece
	for i := range far {
		far[i] = math.Inf(1)
	}
	put := func(p vec2) error {
		p = p.Add(vec2{X: rnd(0) - .5, Y: rnd(1) - .5}.Scale(.5 * sp.Jitter * step))
		for i := range far {
			far[i] = min(far[i], g.place(i).Sub(p).Len())
		}
		deep := max(g.read(g.deep, p.X, p.Y), .3*sp.Size)
		// Towards the edge the pieces are smaller, so that none reaches far over it.
		long := min(sp.Size*(1+.5*sp.Jitter*(rnd(2)-.5)), 1.6*deep)
		y := g.read(g.top, p.X, p.Y) + .3*sp.Jitter*long*(rnd(3)-.5)
		y = max(y, g.read(g.under, p.X, p.Y)+.25*long)
		m, err := lump(sp.Form, long, sp.Jitter, func(comp int) float64 { return rnd(10 + comp) })
		if err != nil {
			return err
		}
		m.Transform(cadcore.Mat4Translate(vec{X: p.X, Y: y, Z: p.Y}).Mul(cadcore.Mat4RotateEuler(vec{X: 2 * math.Pi * rnd(4), Y: 2 * math.Pi * rnd(5), Z: 2 * math.Pi * rnd(6)})))
		lumps = append(lumps, Lump{m, 1 - min(deep/g.most, 1)})
		return nil
	}
	// They lie in rings one inside the other, closer seen from above where the heap is steep.
	level := .42 * sp.Size
	for level < g.most {
		for _, loop := range g.contours(level) {
			length := 0.0
			for i, p := range loop {
				length += loop[(i+1)%len(loop)].Sub(p).Len()
			}
			if length < .5*step {
				continue
			}
			n := max(int(math.Round(length/step)), 1)
			gap := length / float64(n)
			next, gone := gap*rnd(7), 0.0
			for i, p := range loop {
				way := loop[(i+1)%len(loop)].Sub(p)
				for l := way.Len(); next < gone+l && n > 0; n-- {
					if err := put(p.Add(way.Scale((next - gone) / l))); err != nil {
						return nil, nil, err
					}
					next += gap
				}
				gone += way.Len()
			}
		}
		slope := g.high / g.most * steepEnd * math.Pow(1-level/g.most, steepEnd-1)
		level += .9 * step / math.Sqrt(1+slope*slope)
	}
	// What the rings leave open, such as the line where the two sides of a long heap meet, takes pieces of its own.
	for {
		j := -1
		for i, d := range far {
			if g.deep[i] > .42*sp.Size && d > .72*step && (j < 0 || d > far[j]) {
				j = i
			}
		}
		if j < 0 && len(lumps) > 0 {
			break
		}
		if j < 0 {
			j = slices.Index(g.deep, g.most)
		}
		if err := put(g.place(j)); err != nil {
			return nil, nil, err
		}
	}
	least := .8 * sp.Size
	if g.hollow || g.most < 2*least {
		least = 0
	}
	return g.core(least, .35*sp.Size, .03*sp.Size), lumps, nil
}

// place is where the plan's point i lies.
func (g *plan) place(i int) vec2 {
	return vec2{X: g.lo.X + g.step*float64(i%(g.nx+1)), Y: g.lo.Y + g.step*float64(i/(g.nx+1))}
}

// contours are the closed lines along which the heap is level deep, by marching squares.
func (g *plan) contours(level float64) (loops [][]vec2) {
	// A point of a line lies on an edge of the grid, named by its lower node and whether it runs along z.
	type edge struct{ i, k, up int }
	on, next := map[edge]vec2{}, map[edge]edge{}
	var order []edge
	for k := range g.nz {
		for i := range g.nx {
			corner := [4][2]int{{i, k}, {i + 1, k}, {i + 1, k + 1}, {i, k + 1}}
			side := [4]edge{{i, k, 0}, {i + 1, k, 1}, {i, k + 1, 0}, {i, k, 1}}
			var d [4]float64
			for c, n := range corner {
				d[c] = g.deep[g.at(n[0], n[1])] - level
			}
			for c := range 4 {
				if e := (c + 1) % 4; !(d[c] > 0 && d[e] <= 0) {
					continue
				}
				// The line leaves through this side and comes back through the next one that leads in.
				for o := 1; o < 4; o++ {
					f := (c + o) % 4
					if h := (f + 1) % 4; d[f] <= 0 && d[h] > 0 {
						for _, s := range [2]int{c, f} {
							a, b := corner[s], corner[(s+1)%4]
							t := d[s] / (d[s] - d[(s+1)%4])
							on[side[s]] = vec2{X: g.lo.X + g.step*(float64(a[0])+t*float64(b[0]-a[0])), Y: g.lo.Y + g.step*(float64(a[1])+t*float64(b[1]-a[1]))}
						}
						next[side[c]] = side[f]
						order = append(order, side[c])
						break
					}
				}
			}
		}
	}
	for _, e := range order {
		var loop []vec2
		for f, ok := next[e]; ok; f, ok = next[e] {
			loop = append(loop, on[e])
			delete(next, e)
			e = f
		}
		if len(loop) > 2 {
			loops = append(loops, loop)
		}
	}
	return loops
}

// planHeap finds where the heap lies and how high.
func planHeap(solids []Solid, sp HeapSpec) (*plan, error) {
	bb := cadcore.EmptyBBox()
	bvhs := make([]*cadcore.TriBVH, len(solids))
	for i, s := range solids {
		bb.ExpandBox(s.Mesh.Bounds())
		bvhs[i] = cadcore.BuildMeshBVH(s.Mesh)
	}
	mid := vec2{X: bb.Center().X, Y: bb.Center().Z}
	if sp.HasAt {
		mid = sp.At
	}
	lo, hi := vec2{X: bb.Min.X, Y: bb.Min.Z}, vec2{X: bb.Max.X, Y: bb.Max.Z}
	if sp.Wide.X > 0 {
		lo, hi = mid.Sub(sp.Wide.Scale(.5)), mid.Add(sp.Wide.Scale(.5))
	}
	g := &plan{step: max(hi.X-lo.X, hi.Y-lo.Y) / heapCells}
	// A cell more on every side leaves the edge inside the grid.
	g.nx, g.nz = int(math.Ceil((hi.X-lo.X)/g.step-1e-9))+2, int(math.Ceil((hi.Y-lo.Y)/g.step-1e-9))+2
	g.lo = vec2{X: (lo.X+hi.X)/2 - g.step*float64(g.nx)/2, Y: (lo.Y+hi.Y)/2 - g.step*float64(g.nz)/2}
	n := (g.nx + 1) * (g.nz + 1)
	g.under, g.in, g.deep, g.top = make([]float64, n), make([]bool, n), make([]float64, n), make([]float64, n)
	sky, far := bb.Max.Y+bb.Size().Len(), 4*bb.Size().Len()
	ground := func(x, z float64) float64 {
		y := math.Inf(-1)
		for _, b := range bvhs {
			if h := b.Raycast(vec{X: x, Y: sky, Z: z}, vec{Y: -1}, 0, far); h.Hit {
				y = max(y, h.Point.Y)
			}
		}
		return y
	}
	// A hair off the grid keeps the rays clear of edges.
	hair := 1.3e-5 * g.step
	for k := range g.nz + 1 {
		for i := range g.nx + 1 {
			g.under[g.at(i, k)] = ground(g.lo.X+g.step*float64(i)+hair, g.lo.Y+g.step*float64(k)+1.7*hair)
		}
	}
	if sp.Wide.X > 0 {
		// Where joints meet, a second time closes what the first left open along one of them.
		g.bridge(sp.Size)
		g.bridge(sp.Size)
	}
	i0, k0 := int(math.Round((mid.X-g.lo.X)/g.step)), int(math.Round((mid.Y-g.lo.Y)/g.step))
	i0, k0 = min(max(i0, 1), g.nx-1), min(max(k0, 1), g.nz-1)
	floor := g.under[g.at(i0, k0)]
	if math.IsInf(floor, 0) {
		return nil, fmt.Errorf("nothing of %q lies under the middle of the heap: give at, [x, z]", sp.OnName)
	}
	round := func(x, z float64) bool {
		a, b := 2*(x-mid.X)/sp.Wide.X, 2*(z-mid.Y)/sp.Wide.Y
		return a*a+b*b < 1
	}
	if sp.Wide.X > 0 {
		// On uneven ground, such as a paving, its middle may lie over a joint: the height most of the ground reaches counts.
		var all []float64
		for k := range g.nz + 1 {
			for i := range g.nx + 1 {
				if y := g.under[g.at(i, k)]; !math.IsInf(y, 0) && round(g.lo.X+g.step*float64(i), g.lo.Y+g.step*float64(k)) {
					all = append(all, y)
				}
			}
		}
		slices.Sort(all)
		if len(all) > 0 {
			floor = all[len(all)/2]
		}
	}
	rim := slices.Max(g.under)
	// It fills a hollow up to just below the rim, and lies flat on a top.
	edge, hollow := floor, rim-floor > .8*sp.Size
	if hollow {
		edge = rim - .35*sp.Size
	}
	fits := func(j int, x, z float64) bool {
		switch {
		case math.IsInf(g.under[j], 0):
			return false
		case sp.Wide.X > 0:
			return round(x, z)
		case hollow:
			return g.under[j] < edge
		}
		return math.Abs(g.under[j]-floor) < .1*sp.Size
	}
	todo := [][2]int{{i0, k0}}
	for len(todo) > 0 {
		c := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		i, k := c[0], c[1]
		if i < 1 || k < 1 || i >= g.nx || k >= g.nz {
			continue
		}
		j := g.at(i, k)
		if g.in[j] || !fits(j, g.lo.X+g.step*float64(i), g.lo.Y+g.step*float64(k)) {
			continue
		}
		g.in[j] = true
		todo = append(todo, [2]int{i + 1, k}, [2]int{i - 1, k}, [2]int{i, k + 1}, [2]int{i, k - 1})
	}
	g.depths()
	if g.most < sp.Size/2 {
		return nil, fmt.Errorf("the heap on %q has no room for pieces of %.3g: give a smaller size, or wide", sp.OnName, sp.Size)
	}
	if sp.Wide.X > 0 && hollow {
		// In a hollow it reaches as high as the wall is where it ends.
		edge = floor
		for j, in := range g.in {
			if in && g.deep[j] < 1.5*g.step {
				edge = max(edge, g.under[j])
			}
		}
	}
	high := sp.Height
	if high < 0 {
		if high = .55 * g.most; hollow {
			high = .2 * g.most
		}
	}
	g.high, g.hollow = high, hollow
	for j := range g.top {
		t := min(g.deep[j]/g.most, 1)
		g.top[j] = edge + high*(1-math.Pow(1-t, steepEnd))
		if math.IsInf(g.under[j], 0) {
			g.under[j] = edge
		}
	}
	return g, nil
}

// bridge lays ground over the gaps in it that are no wider than reach either way, such as the joints of a paving.
func (g *plan) bridge(reach float64) {
	n := int(reach / g.step)
	was := slices.Clone(g.under)
	near := func(i, k, di, dk int) float64 {
		for range n {
			if i, k = i+di, k+dk; i < 0 || k < 0 || i > g.nx || k > g.nz {
				break
			}
			if y := was[g.at(i, k)]; !math.IsInf(y, 0) {
				return y
			}
		}
		return math.Inf(-1)
	}
	for k := range g.nz + 1 {
		for i := range g.nx + 1 {
			if j := g.at(i, k); math.IsInf(was[j], 0) {
				// Ground on one side alone gives -Inf, no ground.
				g.under[j] = max(min(near(i, k, 1, 0), near(i, k, -1, 0)), min(near(i, k, 0, 1), near(i, k, 0, -1)))
			}
		}
	}
}

// depths measures how far each node lies in from the heap's edge, smoothed so that no ridge shows.
func (g *plan) depths() {
	var edge [][2]int
	for k := range g.nz + 1 {
		for i := range g.nx + 1 {
			if g.in[g.at(i, k)] {
				continue
			}
			for _, d := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
				if a, b := i+d[0], k+d[1]; a >= 0 && b >= 0 && a <= g.nx && b <= g.nz && g.in[g.at(a, b)] {
					edge = append(edge, [2]int{i, k})
					break
				}
			}
		}
	}
	for k := range g.nz + 1 {
		for i := range g.nx + 1 {
			j := g.at(i, k)
			if !g.in[j] {
				continue
			}
			least := math.Inf(1)
			for _, e := range edge {
				least = min(least, math.Hypot(float64(i-e[0]), float64(k-e[1])))
			}
			g.deep[j] = (least - .5) * g.step
		}
	}
	for range 6 {
		next := slices.Clone(g.deep)
		for k := 1; k < g.nz; k++ {
			for i := 1; i < g.nx; i++ {
				if j := g.at(i, k); g.in[j] {
					next[j] = .5*g.deep[j] + .125*(g.deep[j-1]+g.deep[j+1]+g.deep[g.at(i, k-1)]+g.deep[g.at(i, k+1)])
				}
			}
		}
		g.deep = next
	}
	g.most = slices.Max(g.deep)
}

// core is the body of the heap under its pieces where it is least deep or more, sunk by down under its surface and by in into what it lies on.
func (g *plan) core(least, down, in float64) *cadcore.PolyMesh {
	full := make([]bool, g.nx*g.nz)
	cell := func(i, k int) bool { return i >= 0 && k >= 0 && i < g.nx && k < g.nz && full[k*g.nx+i] }
	for k := range g.nz {
		for i := range g.nx {
			full[k*g.nx+i] = true
			for _, j := range [4]int{g.at(i, k), g.at(i+1, k), g.at(i, k+1), g.at(i+1, k+1)} {
				full[k*g.nx+i] = full[k*g.nx+i] && g.in[j] && g.deep[j] >= least
			}
		}
	}
	// Two cells that touch only at a corner would share an edge with two others.
	for again := true; again; {
		again = false
		for k := 1; k < g.nz; k++ {
			for i := 1; i < g.nx; i++ {
				a, b, c, d := cell(i-1, k-1), cell(i, k-1), cell(i-1, k), cell(i, k)
				if a && d && !b && !c {
					full[k*g.nx+i], again = false, true
				}
				if b && c && !a && !d {
					full[k*g.nx+i-1], again = false, true
				}
			}
		}
	}
	m := cadcore.NewPolyMesh()
	tops, feet := map[int]int{}, map[int]int{}
	node := func(seen map[int]int, i, k int, y func(j int) float64) int {
		j := g.at(i, k)
		v, ok := seen[j]
		if !ok {
			v = m.AddVert(vec{X: g.lo.X + g.step*float64(i), Y: y(j), Z: g.lo.Y + g.step*float64(k)})
			seen[j] = v
		}
		return v
	}
	foot := func(j int) float64 { return g.under[j] - in }
	crown := func(j int) float64 {
		h := g.top[j] - down - g.under[j]
		if least > 0 {
			// It rises from nothing at its edge, so that no wall of it stands between the outermost pieces.
			h *= min((g.deep[j]-least)/least, 1)
		}
		return g.under[j] + max(h, in)
	}
	for k := range g.nz {
		for i := range g.nx {
			if !cell(i, k) {
				continue
			}
			ring := [][2]int{{i, k}, {i, k + 1}, {i + 1, k + 1}, {i + 1, k}}
			var up, down [4]int
			for c, q := range ring {
				up[c], down[c] = node(tops, q[0], q[1], crown), node(feet, q[0], q[1], foot)
			}
			for _, t := range [][3]int{{0, 1, 2}, {0, 2, 3}} {
				m.AddFace([]int{up[t[0]], up[t[1]], up[t[2]]}, "top", true)
				m.AddFace([]int{down[t[0]], down[t[2]], down[t[1]]}, "bottom", false)
			}
			for c, out := range [][2]int{{i - 1, k}, {i, k + 1}, {i + 1, k}, {i, k - 1}} {
				if d := (c + 1) % 4; !cell(out[0], out[1]) {
					m.AddFace([]int{up[c], down[c], down[d], up[d]}, "sides", false)
				}
			}
		}
	}
	if len(m.Faces) == 0 {
		return nil
	}
	m.EnsureOutwardWinding()
	return m
}

// lump is a loose piece about long across.
func lump(form string, long, jitter float64, u func(comp int) float64) (*cadcore.PolyMesh, error) {
	if form == "stone" {
		m, err := cadcore.Sphere(1, 10, 7)
		if err != nil {
			return nil, err
		}
		// A few shallow waves make each another pebble.
		var dir [3]vec
		for k := range dir {
			dir[k] = vec{X: u(3*k) - .5, Y: u(3*k+1) - .5, Z: u(3*k+2) - .5}.Norm()
		}
		size := vec{X: .52, Y: .38 + .1*u(9), Z: .3 + .1*u(10)}.Scale(long)
		for i, v := range m.Verts {
			s := 1.0
			for k := range dir {
				s += .16 * jitter * math.Sin(2.3*v.Dot(dir[k])+6.28*u(11+k))
			}
			m.Verts[i] = vec{X: v.X * s * size.X, Y: v.Y * s * size.Y, Z: v.Z * s * size.Z}
		}
		return m, nil
	}
	// A box with skewed sides and every corner broken off.
	pts := cadcore.NewPolyMesh()
	half := vec{X: .5, Y: .36 + .12*u(0), Z: .3 + .12*u(1)}.Scale(long)
	taper, skew := 1-.35*u(2), vec2{X: .25 * (u(3) - .5), Y: .25 * (u(4) - .5)}
	for c := range 8 {
		s := vec{X: float64(c&1)*2 - 1, Y: float64(c>>1&1)*2 - 1, Z: float64(c>>2&1)*2 - 1}
		w := 1.0
		if s.Y > 0 {
			w = taper
		}
		in := .3 + .3*jitter*u(5+c)
		for a := range 3 {
			p := s
			p.SetAxis(a, s.Axis(a)*(1-in*(.6+.8*u(13+3*c+a))))
			pts.AddVert(vec{X: (p.X*w + skew.X*p.Y) * half.X, Y: p.Y * half.Y, Z: (p.Z*w + skew.Y*p.Y) * half.Z})
		}
	}
	return cadcore.Hull([]*cadcore.PolyMesh{pts})
}
