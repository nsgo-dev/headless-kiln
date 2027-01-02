package autorig

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

const (
	// twinSlack is how far, as a share of the height, the boxes of two solids that mirror each other may differ.
	twinSlack = 0.012
	// ownShare is the least share of a bone's length that makes the solid holding the most of it the bone's own.
	ownShare = 0.3
)

// dressed is a humanoid made of closed solids that lie on and in each other, as kiln sculpt's separate groups do: a tunic, a belt round it, boots, hands. A figure in one skin has one solid that all the bones run through; here every solid takes its weights from what it is.
type dressed struct {
	*pieceMesh
	*jointed
	mesh   Mesh
	at     [][3]float64
	height float64
	// mid is the figure's middle, from left to right.
	mid   float64
	names [][]string
	kind  []partKind
	// twin is each piece's mirror image, the piece itself when it is its own, or -1.
	twin []int
	// cover marks the hats, beards and the like among the head's pieces, which hide its shape.
	cover []bool
	// bone finds a bone of the skeleton by name, own is the piece each runs through or -1, and legRound marks the pieces that go round both legs.
	bone     map[string]int
	own      []int
	legRound []bool
	// clothed reports that the cross-sections found a skirt on the figure whose layers rest on the thighs. Under Options.AutoSkirt they do not: chains lift a long skirt, and a short hem hangs from the hips alone.
	clothed bool
	// body is the solid findBody found, and whole whether everything else is worn on it.
	body  int
	whole bool
	// head is the solid that is the head (see headOn), -1 for none; refine finds it. helm is the helmet that is one (see headGear), or -1.
	head, helm int
	// shod is the boot each piece is a part of, nil for one of no boot in several solids (see shoes).
	shod []*Piece
	// allow is the bones each piece may follow, nil for one that lies on another and takes its weights, on[i] then; garment marks those that hang from the trunk clear of it.
	allow   [][]bool
	garment []bool
	on      []int
	// limb marks the pieces lying on others that turned out to turn with an arm or a leg.
	limb []bool
	surf *surfaces
}

// coverWords are what of partHead hides the head's shape.
var coverWords = []string{"cap", "hat", "beret", "bonnet", "fedora", "helmet", "helm", "crown", "tiara", "turban", "horn", "antler", "antenna", "plume", "feather", "halo", "gill", "beard", "moustache", "mustache", "goatee", "veil"}

// dress sorts the pieces of pm by names and by their mirror images; nil for a mesh of one solid, or of open patches of one surface.
func dress(m Mesh, pm *pieceMesh, names []PartName) *dressed {
	if n := len(pm.pieces); n < 2 || n > 4096 || !pm.solid() {
		return nil
	}
	lo, hi := bounds(Mesh{Positions: pm.pos})
	d := &dressed{pieceMesh: pm, mesh: m, at: m.Positions, height: hi[1] - lo[1], head: -1, cover: make([]bool, len(pm.pieces)), on: make([]int, len(pm.pieces)), limb: make([]bool, len(pm.pieces)), names: pm.nameTheirs(names), kind: make([]partKind, len(pm.pieces)), twin: make([]int, len(pm.pieces))}
	if !(d.height > 0) {
		return nil
	}
	d.surf = newSurfaces(pm, 0.02*d.height)
	big := 0
	for i := range pm.pieces {
		d.on[i] = -1
		k := kindOf(d.names[i])
		if tall := pm.pieces[i].Max[1]-pm.pieces[i].Min[1] > 0.7*d.height; tall && (k == partLegs || k == partArm || k == partHand || k == partFoot) {
			k = partUnknown
		}
		if fitsPlace(k, (pm.pieces[i].Min[1]-lo[1])/d.height, (pm.pieces[i].Max[1]-lo[1])/d.height) {
			d.kind[i] = k
		}
		d.cover[i] = d.kind[i] == partHead && d.named(i, coverWords...)
		if boxVolume(&pm.pieces[i]) > boxVolume(&pm.pieces[big]) {
			big = i
		}
	}
	// The middle is that of the pieces about the middle of the bulkiest, which a staff on one side does not draw over.
	d.mid = (pm.pieces[big].Min[0] + pm.pieces[big].Max[0]) / 2
	var mids []float64
	for i := range pm.pieces {
		if m := (pm.pieces[i].Min[0] + pm.pieces[i].Max[0]) / 2; math.Abs(m-d.mid) < 0.03*d.height {
			mids = append(mids, m)
		}
	}
	slices.Sort(mids)
	d.mid = mids[len(mids)/2]
	slack := twinSlack * d.height
	for i := range pm.pieces {
		p := &pm.pieces[i]
		d.twin[i] = -1
		best := slack
		for j := range pm.pieces {
			q := &pm.pieces[j]
			off := math.Max(math.Abs(2*d.mid-p.Max[0]-q.Min[0]), math.Abs(2*d.mid-p.Min[0]-q.Max[0]))
			for a := 1; a < 3; a++ {
				off = math.Max(off, math.Max(math.Abs(p.Min[a]-q.Min[a]), math.Abs(p.Max[a]-q.Max[a])))
			}
			if off < best || off == best && i == j {
				d.twin[i], best = j, off
			}
		}
	}
	d.headGear()
	d.shoes()
	d.findBody()
	return d
}

// fitsPlace reports whether a piece from low to high up the figure, as shares of its height, may be of kind k: a shoe stands on the ground and a hat does not. A name that says otherwise names something else, as does one of a limb on a solid that is most of the figure.
func fitsPlace(k partKind, low, high float64) bool {
	mid := (low + high) / 2
	switch k {
	case partFoot:
		return low < 0.06 && high < 0.6
	case partHead:
		return mid > 0.45
	case partLegs:
		return mid < 0.6
	case partHand:
		return mid > 0.1
	case partTorso, partBelt, partPack, partCape, partHood:
		return mid > 0.12
	case partSkirt:
		return mid > 0.05 && mid < 0.75
	}
	return true
}

// named reports whether a name of piece i is or ends in one of words.
func (d *dressed) named(i int, words ...string) bool {
	return slices.ContainsFunc(d.names[i], func(n string) bool {
		ws := nameWords(n)
		return len(ws) > 0 && slices.ContainsFunc(words, func(w string) bool { return strings.TrimSuffix(ws[len(ws)-1], "s") == w })
	})
}

// extras marks the pieces that hide the body's shape rather than show it: what the names say is worn over it or carried, hats and beards, and a piece beside the middle without a mirror image, as a bag or a staff.
func (d *dressed) extras() []bool {
	out := make([]bool, len(d.pieces))
	for i := range d.pieces {
		p := &d.pieces[i]
		switch d.kind[i] {
		case partBelt, partPack, partBand, partPlate, partHeld, partCape:
			out[i] = true
		case partHead:
			out[i] = d.cover[i]
		case partUnknown:
			out[i] = d.twin[i] < 0 && (p.Min[0] > d.mid || p.Max[0] < d.mid)
		}
	}
	return out
}

// bareFit is a fit of the body without some of its solids, those out marks: the topmost layers of its arms (see fitApart) and the mesh it fitted.
type bareFit struct {
	*fitter
	out  []bool
	top  [2]int
	mesh Mesh
}

// fitBare fits the body without what hides it: what extras marks, and where joints are still guessed then, without all but the solid that runs from the feet to the neck and what lengthens it, or without each of the bulkiest in turn, as a cape over the arms or a stack of skirts hides them from the cross-sections. It returns the fit with the fewest guesses, the first of equals, or nil where nothing hides, or no body is left.
func (d *dressed) fitBare(m Mesh, res int, over map[string][3]float64) *bareFit {
	var best *bareFit
	try := func(out []bool) bool {
		if f := d.fitWithout(m, res, over, out); f != nil && (best == nil || guessed(f.fitter, over) < guessed(best.fitter, over)) {
			best = f
		}
		return best != nil && guessed(best.fitter, over) == 0
	}
	core := d.core()
	if d.whole && try(core) {
		return best
	}
	out := d.extras()
	if try(out) {
		return best
	}
	if core != nil && !d.whole && try(core) {
		return best
	}
	order := make([]int, 0, len(d.pieces))
	for i := range d.pieces {
		if d.twin[i] == i && !out[i] {
			order = append(order, i)
		}
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(boxVolume(&d.pieces[b]), boxVolume(&d.pieces[a])) })
	const most = 4
	for _, i := range order[:min(len(order), most)] {
		without := slices.Clone(out)
		without[i] = true
		if try(without) {
			break
		}
	}
	return best
}

func boxVolume(p *Piece) float64 {
	e := sub(p.Max, p.Min)
	return e[0] * e[1] * e[2]
}

// findBody finds the solid that runs from the shins to the shoulders with nothing of it between the shins, -1 for none, and whether it is all of the body from the soles to the hands, on which everything else is worn.
func (d *dressed) findBody() {
	body := -1
	for i := range d.pieces {
		p := &d.pieces[i]
		if d.twin[i] != i || p.Max[1]-p.Min[1] < 0.6*d.height || body >= 0 && p.Max[1]-p.Min[1] <= d.pieces[body].Max[1]-d.pieces[body].Min[1] {
			continue
		}
		// A robe's hem crosses the middle where legs do not.
		y := p.Min[1] + 0.15*(p.Max[1]-p.Min[1])
		crosses := false
		for _, t := range p.tris {
			for e := range 3 {
				a, b := d.pos[t[e]], d.pos[t[(e+1)%3]]
				crosses = crosses || (a[1] < y) != (b[1] < y) && (a[0] < d.mid) != (b[0] < d.mid)
			}
		}
		if !crosses {
			body = i
		}
	}
	d.body, d.whole = body, false
	if body < 0 {
		return
	}
	b := &d.pieces[body]
	floor, wide := math.Inf(1), 0.0
	for i := range d.pieces {
		p := &d.pieces[i]
		floor = math.Min(floor, p.Min[1])
		if j := d.twin[i]; j >= 0 && d.kind[i] != partHeld && p.Max[1] > b.Min[1]+0.35*d.height && p.Min[1] < b.Max[1] && p.Max[1]-p.Min[1] < 0.3*d.height {
			wide = math.Max(wide, math.Max(p.Max[0], d.pieces[j].Max[0])-math.Min(p.Min[0], d.pieces[j].Min[0]))
		}
	}
	d.whole = b.Min[1] < floor+0.04*d.height && b.Max[0]-b.Min[0] > max(0.3*d.height, 0.97*wide)
}

// core marks all but the bare body: the solid findBody found and what goes on past its ends, as a head, hands and shoes of their own do. It returns nil for a figure without such a solid.
func (d *dressed) core() []bool {
	if d.body < 0 {
		return nil
	}
	b := &d.pieces[d.body]
	out := make([]bool, len(d.pieces))
	for i := range d.pieces {
		c := d.pieces[i].Center
		// Boots over the ends of the legs reach lower than the body does.
		out[i] = i != d.body && d.pieces[i].Min[1] >= b.Min[1] && c[0] > b.Min[0] && c[0] < b.Max[0] && c[1] > b.Min[1]+0.05*d.height && c[1] < b.Max[1]
	}
	return out
}

// leastBody is the share of the figure's height that what fitWithout leaves of it stands at least: under that it is a hat or a pair of shoes, and as many voxels along its height as along a body's would fill memory to find no skeleton in it.
const leastBody = 0.25

// fitWithout fits the body without the pieces out marks, its pairs of solids parted across the middle, such as two boots that all but touch; nil where that changes nothing or leaves no body.
func (d *dressed) fitWithout(m Mesh, res int, over map[string][3]float64, out []bool) *bareFit {
	kept := Mesh{Positions: m.Positions}
	var twins, others [][3]int32
	for i := range d.pieces {
		if out[i] {
			continue
		}
		tris := d.pieces[i].Triangles(m)
		kept.Triangles = append(kept.Triangles, tris...)
		if j := d.twin[i]; j >= 0 && j != i {
			twins = append(twins, tris...)
		} else {
			others = append(others, tris...)
		}
	}
	if len(kept.Triangles) == 0 || len(twins) == 0 && !slices.Contains(out, true) {
		return nil
	}
	low, high := math.Inf(1), math.Inf(-1)
	for i := range d.pieces {
		if !out[i] {
			low, high = min(low, d.pieces[i].Min[1]), max(high, d.pieces[i].Max[1])
		}
	}
	if high-low < leastBody*d.height {
		return nil
	}
	// The grid is laid by where the vertices are, so those left out go where one that stays is.
	kept.Positions = slices.Clone(m.Positions)
	at := m.Positions[kept.Triangles[0][0]]
	for v, i := range d.of {
		if i < 0 || out[i] {
			kept.Positions[v] = at
		}
	}
	g, _ := newGrid(kept, res)
	if len(twins) > 0 {
		a, b := make([]bool, len(g.solid)), make([]bool, len(g.solid))
		g.mark(m, twins, a)
		g.mark(m, others, b)
		for v, on := range g.solid {
			if on && a[v] && !b[v] && math.Abs(g.center(v)[0]-d.mid) <= g.h {
				g.solid[v] = false
			}
		}
	}
	f, err := newFitter(g, res, over)
	if err != nil {
		return nil
	}
	f, top, err := fitApart(f, over)
	if err != nil {
		return nil
	}
	return &bareFit{fitter: f, out: out, top: top, mesh: kept}
}

// sure reports whether names say what hides the body.
func (d *dressed) sure() bool {
	for i, x := range d.extras() {
		if x && d.kind[i] != partUnknown {
			return true
		}
	}
	return false
}

// clearer reports whether bare, the fit of the figure without what hides it, shows more of it than whole: it guesses less, or as much where names say what was left out or its arms are more alike, as they are without the staff one hand holds.
func (d *dressed) clearer(bare, whole *fitter, over map[string][3]float64) bool {
	a, b := guessed(bare, over), guessed(whole, over)
	return a < b || a == b && (d.whole || d.sure() || d.askew(bare) < d.askew(whole)-0.05*d.height)
}

// askew is how far f's arms are from mirroring each other.
func (d *dressed) askew(f *fitter) float64 {
	sum := 0.0
	for _, name := range []string{"shoulder", "elbow", "wrist", "handTip"} {
		l, r := f.lm[name+".L"].Pos, f.lm[name+".R"].Pos
		r[0] = 2*d.mid - r[0]
		sum += length(sub(l, r))
	}
	return sum
}

// guessed counts the landmarks f guessed but for those over places and the crotch of a body seen to have no legs.
func guessed(f *fitter, over map[string][3]float64) int {
	n := 0
	for _, w := range unguessed(f.warnings, over) {
		if w.Kind == Estimated {
			n += len(w.Landmarks)
			if f.stubs != nil && slices.Contains(w.Landmarks, "crotch") {
				n--
			}
		}
	}
	return n
}

// apart numbers the places weld numbers anew so that places of two pieces are never one, and returns how many there are and the piece of each.
func (d *dressed) apart(weld []int32) ([]int32, int, []int32) {
	ids := map[[2]int32]int32{}
	out := make([]int32, len(weld))
	var of []int32
	for v, w := range weld {
		k := [2]int32{w, d.of[v]}
		id, ok := ids[k]
		if !ok {
			id = int32(len(of))
			ids[k] = id
			of = append(of, d.of[v])
		}
		out[v] = id
	}
	return out, len(of), of
}

// hides reports whether out leaves out something that may hang loose, as a skirt or hair does.
func (d *dressed) hides(out []bool) bool {
	for i := range d.pieces {
		if p := &d.pieces[i]; out[i] && p.Max[1]-p.Min[1] > 0.12*d.height && (!d.worn(i) || d.kind[i] == partCape || d.kind[i] == partHead) {
			return true
		}
	}
	return false
}

// dress fits the joints f found to g, the figure with all it wears; nil where that fails.
func (f *fitter) dress(g *grid) *fitter {
	at := map[string][3]float64{}
	for name, l := range f.lm {
		at[name] = l.Pos
	}
	w, err := newFitter(g, f.res, at)
	if err != nil {
		return nil
	}
	w.armTop = f.armTop
	if w.fit() != nil {
		return nil
	}
	return w
}

// blended marks the vertices whose weights the figure's own solid gives them: those of the pieces its bones run through, and with loose a skirt's that hangs on no chains.
func (d *dressed) blended(loose bool) []bool {
	out := make([]bool, len(d.of))
	for v, i := range d.of {
		out[v] = i >= 0 && d.allow[i] != nil && (!d.garment[i] || loose && d.clothed && d.legRound[i])
	}
	return out
}
