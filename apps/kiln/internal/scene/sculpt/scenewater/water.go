// Package scenewater tells where water stands and runs on a model, which is where metals corrode: it gathers in the hollows, runs down from there by gravity, hangs at lower edges, drips on what lies below, and keeps off what hands and weather rub. It reads triangles alone, cut up into patches of one size, so how a model is meshed, unwrapped or divided into pieces does not show.
package scenewater

import (
	"cmp"
	"context"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/raytree"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenehollow"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

const (
	// A patch is this share of the model's longest side wide, or wider where there would be more than mostPatches.
	fineness    = 1.0 / 320
	mostPatches = 160_000
	// skyRays are the looks a patch takes round it.
	skyRays = 24
	// A run fades over fade of the longest side, on an underside over hangFade of that, a puddle spreads over pool, and above a lower edge the drops that hang there keep the surface wet over drops.
	fade     = 0.13
	hangFade = 0.25
	pool     = 0.03
	drops    = 0.02
	poolings = 24
	// A drop falls at most fall of the longest side, and dropped of it stays where it lands.
	fall    = 0.9
	dropped = 0.5
	// rain is what an open wall gathers by itself over the distance a run fades in.
	rain = 0.16
	// rubbing is the number of times the patches' places are averaged to find what stands proud.
	rubbing = 14
	// broad is how many times wider the cells are in which whole limbs and bulges stand proud rather than edges.
	broad = 4
)

// Film is how wet a place is, each from 0 to 1: Source is water that gathers there, Run what has come down from above, Hang the drops that hang at a lower edge, Rub how far the place stands proud of what is round it, as an edge or a tip does, and Worn how far it does as a whole limb or bulge: hands and weather take away there what the water leaves.
type Film struct{ Source, Run, Hang, Rub, Worn float64 }

// patch is a piece of the surface about a cell wide.
type patch struct {
	p, n  [3]float64
	area  float64
	tri   int32
	mat   int32
	next  int32 // the next patch in the same cell, or -1
	shut  float64
	rub   float64
	worn  float64
	level float64
}

// Model is a model's surface in patches, ready to have water run over it.
type Model struct {
	span    float64
	cell    float64
	lo      [3]float64
	patches []patch
	first   map[uint64]int32
	tree    *raytree.Tree
	// beside are each patch's neighbours, those of patch i from from[i] to from[i+1], and order the patches from the top down.
	beside []int32
	from   []int32
	order  []int32
}

// New cuts up the surface of tris. reach is how wide a gap in metres counts as a hollow, and mat gives the material at a point of triangle tri.
func New(ctx context.Context, tris []scenehollow.Tri, reach float64, mat func(p [3]float64, tri int) int32) (*Model, error) {
	m := &Model{first: map[uint64]int32{}}
	if len(tris) == 0 {
		return m, nil
	}
	lo, hi := tris[0].V[0], tris[0].V[0]
	area := 0.0
	for i := range tris {
		v := &tris[i].V
		for k := range 3 {
			lo[k], hi[k] = min(lo[k], v[0][k], v[1][k], v[2][k]), max(hi[k], v[0][k], v[1][k], v[2][k])
		}
		_, a := facing(v)
		area += a
	}
	m.lo = lo
	m.span = max(hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2])
	if m.span <= 0 || area <= 0 {
		return m, nil
	}
	m.cell = max(m.span*fineness, math.Sqrt(1.5*area/mostPatches))
	m.cut(tris)
	ids := make([]int, len(tris))
	for i := range ids {
		ids[i] = i
	}
	m.tree = raytree.Build(ids, func(id int) (a, b, c [3]float64) { v := &tris[id].V; return v[0], v[1], v[2] })
	if err := scenesculpt.ParallelCtx(ctx, len(m.patches), func(i int) {
		q := &m.patches[i]
		q.shut = m.shelter(tris, q, reach)
		if mat != nil {
			q.mat = mat(q.p, int(q.tri))
		}
	}); err != nil {
		return nil, err
	}
	m.join()
	m.rub()
	wide := &Model{first: map[uint64]int32{}, span: m.span, cell: broad * m.cell, lo: m.lo}
	wide.cut(tris)
	wide.join()
	wide.rub()
	dry := wide.dry()
	if err := scenesculpt.ParallelCtx(ctx, len(m.patches), func(i int) {
		q := &m.patches[i]
		q.worn = dry.At(q.p, q.n).Rub
	}); err != nil {
		return nil, err
	}
	return m, nil
}

// facing is the unit normal of a triangle and its area.
func facing(v *[3][3]float64) (n [3]float64, area float64) {
	a := [3]float64{v[1][0] - v[0][0], v[1][1] - v[0][1], v[1][2] - v[0][2]}
	b := [3]float64{v[2][0] - v[0][0], v[2][1] - v[0][1], v[2][2] - v[0][2]}
	n = [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
	l := math.Sqrt(dot(n, n))
	if l < 1e-18 {
		return [3]float64{}, 0
	}
	return [3]float64{n[0] / l, n[1] / l, n[2] / l}, l / 2
}

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func clamp01(v float64) float64 { return min(1, max(0, v)) }

// at are the coordinates of the cell p lies in, and key the cell's number.
func (m *Model) at(p [3]float64) (c [3]int) {
	for k := range 3 {
		c[k] = int(math.Floor((p[k]-m.lo[k])/m.cell)) + 1
	}
	return c
}

func key(x, y, z int) uint64 { return uint64(x)<<42 | uint64(y)<<21 | uint64(z) }

// side is which of the six ways along an axis n faces most.
func side(n [3]float64) int {
	k := 0
	for a := 1; a < 3; a++ {
		if math.Abs(n[a]) > math.Abs(n[k]) {
			k = a
		}
	}
	if n[k] < 0 {
		return 2*k + 1
	}
	return 2 * k
}

// cut gathers the surface into patches: what lies in one cell and faces the same way, so that the two sides of a thin sheet stay apart.
func (m *Model) cut(tris []scenehollow.Tri) {
	for t := range tris {
		v := &tris[t].V
		n, area := facing(v)
		if area == 0 {
			continue
		}
		long := 0.0
		for k := range 3 {
			d := sub(v[(k+1)%3], v[k])
			long = max(long, dot(d, d))
		}
		cuts := max(1, int(math.Ceil(2*math.Sqrt(long)/m.cell)))
		share := area / float64(cuts*cuts)
		way := side(n)
		put := func(a, b float64) {
			var p [3]float64
			for k := range 3 {
				p[k] = v[0][k] + a*(v[1][k]-v[0][k]) + b*(v[2][k]-v[0][k])
			}
			c := m.at(p)
			cell := key(c[0], c[1], c[2])
			head, ok := m.first[cell]
			i := int32(-1)
			if ok {
				for i = head; i >= 0 && side(m.patches[i].n) != way; i = m.patches[i].next {
				}
			} else {
				head = -1
			}
			if i < 0 {
				i = int32(len(m.patches))
				m.patches = append(m.patches, patch{tri: int32(t), next: head})
				m.first[cell] = i
			}
			q := &m.patches[i]
			for k := range 3 {
				q.p[k] += share * p[k]
				q.n[k] += share * n[k]
			}
			q.area += share
		}
		step := 1 / float64(cuts)
		for i := range cuts {
			for j := range cuts - i {
				put((float64(i)+1.0/3)*step, (float64(j)+1.0/3)*step)
				if j < cuts-i-1 {
					put((float64(i)+2.0/3)*step, (float64(j)+2.0/3)*step)
				}
			}
		}
	}
	for i := range m.patches {
		q := &m.patches[i]
		l := math.Sqrt(dot(q.n, q.n))
		for k := range 3 {
			q.p[k] /= q.area
			q.n[k] /= max(l, 1e-300)
		}
	}
}

// sky are directions spread evenly over the cosine-weighted half space above +Z.
var sky = func() (d [skyRays][3]float64) {
	for i := range d {
		r := math.Sqrt((float64(i) + 0.5) / skyRays)
		sin, cos := math.Sincos(float64(i) * math.Pi * (3 - math.Sqrt(5)))
		d[i] = [3]float64{r * cos, r * sin, math.Sqrt(1 - r*r)}
	}
	return d
}()

// buried marks a patch inside the model, which no water reaches.
const buried = -1

// shelter is how much of the sky above q the model hides within reach, near things more than far ones, or buried.
func (m *Model) shelter(tris []scenehollow.Tri, q *patch, reach float64) float64 {
	u, v := scenesculpt.OrthoBasis(q.n)
	o := q.p
	for k := range 3 {
		o[k] += 0.3 * m.cell * q.n[k]
	}
	shut, inside := 0.0, 0
	for i := range sky {
		s := &sky[i]
		var d [3]float64
		for k := range 3 {
			d[k] = s[0]*u[k] + s[1]*v[k] + s[2]*q.n[k]
		}
		hit, ok := m.tree.Closest(o, d, 0, max(reach, 0.25*m.span), nil)
		if !ok {
			continue
		}
		if n, _ := facing(&tris[hit.ID].V); dot(n, d) > 0 {
			inside++
			shut++
			continue
		}
		shut += max(0, 1-hit.T/reach)
	}
	if inside > skyRays*3/4 {
		return buried
	}
	return shut / skyRays
}

// join finds the neighbours of every patch, and the order in which water reaches them.
func (m *Model) join() {
	m.from = make([]int32, 1, len(m.patches)+1)
	most := 2.1 * m.cell
	for i := range m.patches {
		q := &m.patches[i]
		c := m.at(q.p)
		if q.shut != buried {
			m.around(c, func(j int32) {
				r := &m.patches[j]
				if int(j) == i || r.shut == buried || dot(q.n, r.n) < -0.25 {
					return
				}
				if d := sub(r.p, q.p); dot(d, d) < most*most {
					m.beside = append(m.beside, j)
				}
			})
		}
		m.from = append(m.from, int32(len(m.beside)))
	}
	m.order = make([]int32, len(m.patches))
	for i := range m.order {
		m.order[i] = int32(i)
	}
	slices.SortFunc(m.order, func(a, b int32) int {
		return cmp.Or(cmp.Compare(m.patches[b].p[1], m.patches[a].p[1]), cmp.Compare(a, b))
	})
}

// around calls fn with every patch in the cell c and the 26 next to it.
func (m *Model) around(c [3]int, fn func(i int32)) {
	for x := c[0] - 1; x <= c[0]+1; x++ {
		for y := c[1] - 1; y <= c[1]+1; y++ {
			for z := c[2] - 1; z <= c[2]+1; z++ {
				if i, ok := m.first[key(x, y, z)]; ok {
					for ; i >= 0; i = m.patches[i].next {
						fn(i)
					}
				}
			}
		}
	}
}

func (m *Model) next(i int32) []int32 { return m.beside[m.from[i]:m.from[i+1]] }

// rub finds what stands proud: the places averaged over their neighbours again and again sink below edges, tips and bulges and rise above hollows.
func (m *Model) rub() {
	at, to := make([][3]float64, len(m.patches)), make([][3]float64, len(m.patches))
	for i := range m.patches {
		at[i] = m.patches[i].p
	}
	for range rubbing {
		for i := range at {
			sum, n := at[i], 1.0
			for _, j := range m.next(int32(i)) {
				for k := range 3 {
					sum[k] += at[j][k]
				}
				n++
			}
			to[i] = [3]float64{sum[0] / n, sum[1] / n, sum[2] / n}
		}
		at, to = to, at
	}
	wide := m.cell * math.Sqrt(rubbing)
	for i := range m.patches {
		q := &m.patches[i]
		d := sub(q.p, at[i])
		out := dot(d, q.n)
		along := math.Sqrt(max(0, dot(d, d)-out*out))
		q.rub = clamp01((out+0.35*along)/(0.45*wide) - 0.1)
		q.level = clamp01((q.n[1] - 0.6) / 0.3)
	}
}

// Wet is the model with water on it.
type Wet struct {
	m                 *Model
	source, run, hang []float32
}

func (m *Model) dry() *Wet {
	n := len(m.patches)
	return &Wet{m: m, source: make([]float32, n), run: make([]float32, n), hang: make([]float32, n)}
}

// Run lets water gather on the materials that from accepts, and run from there over everything.
func (m *Model) Run(from func(mat int32) bool) *Wet {
	w := m.dry()
	in := make([]float64, len(m.patches))
	long := fade * m.span
	hang := make([]float64, len(m.patches))
	var shares []float64
	for _, i := range m.order {
		q := &m.patches[i]
		if q.shut == buried {
			continue
		}
		wet := in[i]
		if from(q.mat) {
			s := clamp01((q.shut - 0.1) / 0.45)
			w.source[i] = float32(s)
			wet += s + rain*m.cell/long*clamp01(0.4+q.n[1])
		}
		wet = min(1.15, wet)
		if wet < 1e-4 {
			continue
		}
		// It goes down the steepest ways, and clings to an underside only for a while.
		near := m.next(i)
		shares = shares[:0]
		sum := 0.0
		for _, j := range near {
			d := sub(m.patches[j].p, q.p)
			down := -d[1] / math.Sqrt(max(dot(d, d), 1e-300))
			s := 0.0
			if down > 0.08 && m.patches[j].p[1] < q.p[1] {
				s = down * down * down
			}
			shares = append(shares, s)
			sum += s
		}
		lasts := long
		if q.n[1] < -0.3 {
			lasts *= hangFade
			if from(q.mat) {
				hang[i] = clamp01(2.5*wet) * (1 - q.worn)
			}
		}
		if sum > 0 {
			for k, j := range near {
				if shares[k] > 0 {
					d := sub(m.patches[j].p, q.p)
					in[j] += wet * shares[k] / sum * math.Exp(-math.Sqrt(dot(d, d))/lasts)
				}
			}
		} else if q.level == 0 {
			// A drop hangs here, leaves more behind than what ran past, and falls.
			in[i] = min(1.15, 1.6*in[i])
			if j := m.below(q); j >= 0 {
				in[j] += dropped * wet
			}
		}
	}
	m.spread(in, pool, func(q *patch) float64 { return q.level })
	m.spread(hang, drops, func(*patch) float64 { return 1 })
	for i := range in {
		w.run[i] = float32(clamp01(in[i]))
		if from(m.patches[i].mat) {
			w.hang[i] = float32(hang[i])
		}
	}
	return w
}

// below is the patch a drop from q lands on, or -1.
func (m *Model) below(q *patch) int32 {
	o := q.p
	for k := range 3 {
		o[k] += 0.3 * m.cell * q.n[k]
	}
	o[1] -= 0.5 * m.cell
	hit, ok := m.tree.Closest(o, [3]float64{0, -1, 0}, 0, fall*m.span, &[3]float64{0, 1, 0})
	if !ok {
		return -1
	}
	o[1] -= hit.T
	best, near := int32(-1), math.Inf(1)
	m.around(m.at(o), func(i int32) {
		r := &m.patches[i]
		if d := sub(r.p, o); r.shut != buried && r.n[1] > 0 && r.p[1] < q.p[1] && dot(d, d) < near {
			best, near = i, dot(d, d)
		}
	})
	return best
}

// spread lets what is on a patch reach the ones round it, over the share far of the longest side and by as much as takes of each.
func (m *Model) spread(in []float64, far float64, takes func(*patch) float64) {
	far *= m.span
	to := slices.Clone(in)
	for range poolings {
		for i := range in {
			q := &m.patches[i]
			k := takes(q)
			if k == 0 || q.shut == buried {
				continue
			}
			v := in[i]
			for _, j := range m.next(int32(i)) {
				if in[j] > v {
					d := sub(m.patches[j].p, q.p)
					v = max(v, k*in[j]*math.Exp(-math.Sqrt(dot(d, d))/far))
				}
			}
			to[i] = v
		}
		copy(in, to)
	}
}

// At is the film at p, where the surface faces n.
func (w *Wet) At(p, n [3]float64) Film {
	m := w.m
	if len(m.patches) == 0 {
		return Film{}
	}
	wide := 1.7 * m.cell
	var f Film
	sum := 0.0
	m.around(m.at(p), func(i int32) {
		q := &m.patches[i]
		if q.shut == buried {
			return
		}
		facing := dot(q.n, n)
		if facing <= 0 {
			return
		}
		d := sub(q.p, p)
		k := 1 - dot(d, d)/(wide*wide)
		if k <= 0 {
			return
		}
		k *= k * facing * facing
		sum += k
		f.Source += k * float64(w.source[i])
		f.Run += k * float64(w.run[i])
		f.Hang += k * float64(w.hang[i])
		f.Rub += k * q.rub
		f.Worn += k * q.worn
	})
	if sum <= 0 {
		return Film{}
	}
	return Film{Source: f.Source / sum, Run: f.Run / sum, Hang: f.Hang / sum, Rub: f.Rub / sum, Worn: f.Worn / sum}
}
