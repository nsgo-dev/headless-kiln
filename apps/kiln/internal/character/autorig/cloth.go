package autorig

import (
	"cmp"
	"fmt"
	"math"
	"slices"
)

// The secondary chains Options.Chains may ask for.
const (
	ChainHair  = "hair"
	ChainSkirt = "skirt"
)

// ChainKinds lists the secondary chains in the order kiln names them.
var ChainKinds = []string{ChainHair, ChainSkirt}

// Chain is one secondary bone chain the fit added for a spring to swing: its joints from the root to the tip, which only marks where the last segment ends. A hair chain's root is a child of Head; a skirt chain's is the child of its Helper, a joint under Hips at the root's place that carries the skirt's top where it blends into the chain and that no spring turns, for clips to key, as game rigs' skirt helper bones are, so a raised thigh lifts the skirt in every engine, including one that simulates the chain's own joints.
type Chain struct {
	Kind   string
	Joints []string
	Helper string
}

// spatialReach is how far, in voxels, apply blends the weights of a skirt's vertices with those of the skirt's other vertices near them, joined to them or not.
const spatialReach = 3

// Sectors of the secondary chains: skirt chains all around the hips, hair chains every eighth of the way round the head but the front, where the face is: the locks framing the face, the sides and the back, each Hair<k> at k eighths of a turn from the front toward the character's left.
var (
	skirtAngles = func() (a []float64) {
		for c := range 8 {
			a = append(a, float64(c)*math.Pi/4)
		}
		return a
	}()
	hairAngles = func() (a []float64) {
		for k := range 8 {
			a = append(a, float64(k)*math.Pi/4)
		}
		return a
	}()
)

// clothing is what hangs loose off a humanoid's body, found after its regions: which voxels are skirt or hair, the skirt's shape, and the chains asked for.
type clothing struct {
	// class marks each voxel clothSkirt, clothHair or 0; coreDist is each voxel's distance in voxels to the core the skirt hangs off, and skirtDist a trunk voxel's distance to the skirt (+Inf on the arms, so a hand on the skirt keeps its own weights).
	class     []int8
	coreDist  []float64
	skirtDist []float64
	// axis is the skirt's vertical axis (x, z) and top its highest point; hem gives the skirt's lowest point per skirtSector.
	axis [2]float64
	top  float64
	hem  []float64
	// hairAxis and hairRoot give the hair chains' axis and root height.
	hairAxis [2]float64
	// skin marks the mesh's vertices of bare skin (Options.Skin), nil when none are marked; face is whether the marks cover the face, which gives the locks beside it chains of their own.
	skin   []bool
	face   bool
	chains []chainFit
	// first is each chain's root joint's index among the bones chainBones adds.
	first []int
}

const (
	clothSkirt int8 = 1
	clothHair  int8 = 2
	// clothLock marks a lock of hair standing out from the rest, such as an ahoge, which hangs from its own chain.
	clothLock int8 = 3
)

// lockChain names the chain of a lock standing out from the hair: Hair9, numbered apart from the eight sectors' so no sector's chain counts as its neighbour.
const lockChain = "Hair9"

// chainFit is one fitted chain: its kind, its angle about its axis (0 toward +Z, π/2 toward +X), its root, middle and tip, and the parent bone's name. A lock's chain takes the vertices of its lock alone, whatever their angle.
type chainFit struct {
	kind   string
	name   string
	angle  float64
	parent string
	pts    [3][3]float64
	lock   bool
}

// skirtSectors is how many sectors about the hips the skirt's hem height is measured in.
const skirtSectors = 16

// angleOf is the angle of p about the vertical axis through (ax, az): 0 toward +Z (the front), π/2 toward +X (the character's left), in [0, 2π).
func angleOf(p [3]float64, axis [2]float64) float64 {
	a := math.Atan2(p[0]-axis[0], p[2]-axis[1])
	if a < 0 {
		a += 2 * math.Pi
	}
	return a
}

// angleDiff is the unsigned difference of two angles, in [0, π].
func angleDiff(a, b float64) float64 {
	d := math.Mod(math.Abs(a-b), 2*math.Pi)
	return math.Min(d, 2*math.Pi-d)
}

func smoothstep(e0, e1, x float64) float64 {
	t := math.Min(math.Max((x-e0)/(e1-e0), 0), 1)
	return float64(t*t) * (3 - 2*t)
}

// clothing finds the skirt and, when asked for chains, the hair, and fits the chains asked for. The skirt is the solid below the spine and above the knees, off the arms, outside the core of the body without its arms (opened by a ball of about 2% of its height, which keeps the torso and legs and drops thin sheets), in parts that hang at least 5% of the body's height; the hair is the head's solid outside the skull's core (the head opened by half the skull's depth), the parts of it hanging off the skull.
func (f *fitter) clothing(region []int8, m Mesh, o Options) *clothing {
	g := f.g
	c := &clothing{class: make([]int8, len(f.body)), skin: o.Skin}
	// The core of the body without its arms, so cloth a hand rests on is not taken into the core through the hand.
	trunk := make([]bool, len(f.body))
	for v, on := range f.body {
		trunk[v] = on && region[v] != regionArmL && region[v] != regionArmR
	}
	core := largest(g, g.opening(trunk, g.distanceTransform(trunk), math.Max(2, 0.022*float64(f.j1-f.j0+1))))
	spineY := f.lm["spine"].Pos[1]
	armpitY := math.Min(f.lm["armpit.L"].Pos[1], f.lm["armpit.R"].Pos[1])
	notCore := make([]bool, len(core))
	for v, on := range core {
		notCore[v] = !on
	}
	c.coreDist = g.distanceTransform(notCore)
	kneeY := math.Max(f.lm["knee.L"].Pos[1], f.lm["knee.R"].Pos[1])
	loose := make([]bool, len(f.body))
	for v, on := range f.body {
		if !on || core[v] {
			continue
		}
		y := g.center(v)[1]
		switch region[v] {
		case regionTorso:
		case regionLegL, regionLegR:
			// Petticoat frills resting on a thigh join the leg's layers but not its core.
			if y <= kneeY {
				continue
			}
		default:
			continue
		}
		if y <= spineY && y < armpitY {
			loose[v] = true
		}
	}
	lab, sizes := g.components(loose)
	low := make([]float64, len(sizes))
	high := make([]float64, len(sizes))
	for id := range low {
		low[id], high[id] = math.Inf(1), math.Inf(-1)
	}
	for v, l := range lab {
		if l > 0 {
			y := g.center(v)[1]
			low[l], high[l] = math.Min(low[l], y), math.Max(high[l], y)
		}
	}
	h := f.height()
	keep := make([]bool, len(sizes))
	for id := 1; id < len(sizes); id++ {
		keep[id] = high[id]-low[id] >= 0.05*h && float64(sizes[id]) >= 0.002*float64(countTrue(f.body))
	}
	hips := f.lm["hips"].Pos
	c.axis = [2]float64{f.x(f.cx), hips[2]}
	c.top = math.Inf(-1)
	c.hem = make([]float64, skirtSectors)
	for s := range c.hem {
		c.hem[s] = math.Inf(1)
	}
	n := 0
	for v, l := range lab {
		if l == 0 || !keep[l] {
			continue
		}
		c.class[v] = clothSkirt
		n++
		p := g.center(v)
		c.top = math.Max(c.top, p[1])
		s := int(angleOf(p, c.axis)/(2*math.Pi)*skirtSectors) % skirtSectors
		c.hem[s] = math.Min(c.hem[s], p[1])
	}
	drapes := n > 0 && f.drapes(c.hem)
	if n > 0 {
		// A sector the skirt leaves bare, as at a slit, takes the hem of its nearest neighbours.
		for s := range c.hem {
			if math.IsInf(c.hem[s], 1) {
				for d := 1; d < skirtSectors; d++ {
					if a, b := c.hem[(s+d)%skirtSectors], c.hem[(s-d+skirtSectors)%skirtSectors]; !math.IsInf(a, 1) || !math.IsInf(b, 1) {
						c.hem[s] = math.Min(a, b)
						break
					}
				}
			}
		}
	}
	if n > 0 {
		notSkirt := make([]bool, len(c.class))
		for v, k := range c.class {
			notSkirt[v] = k != clothSkirt
		}
		c.skirtDist = g.distanceTransform(notSkirt)
		for v, on := range trunk {
			if !on {
				c.skirtDist[v] = math.Inf(1)
			}
		}
	}
	if n > 0 && (slices.Contains(o.Chains, ChainSkirt) || o.AutoSkirt && drapes) {
		c.fitSkirtChains(f, o.CompactSkirt)
	}
	if slices.Contains(o.Chains, ChainHair) {
		c.fitHair(f, region, m, o.CompactHair)
	}
	return c
}

// drapes reports whether a skirt whose hem hangs at hem in each sector, +Inf where there is none, covers the upper third of the thighs over at least five eighths of the way round.
func (f *fitter) drapes(hem []float64) bool {
	hip := math.Min(f.lm["hip.L"].Pos[1], f.lm["hip.R"].Pos[1])
	knee := math.Max(f.lm["knee.L"].Pos[1], f.lm["knee.R"].Pos[1])
	n := 0
	for _, y := range hem {
		if y < hip-(hip-knee)/3 {
			n++
		}
	}
	return 8*n >= 5*len(hem)
}

// skinVoxels marks the voxels of the body nearer the triangles of m whose corners are all skin than any other triangle: a voxel both cross is not skin, so hair lying on the skin keeps the voxels it shares with it.
func (f *fitter) skinVoxels(m Mesh, skin []bool) []bool {
	g := f.g
	var bare, other [][3]int32
	for _, t := range m.Triangles {
		if skin[t[0]] && skin[t[1]] && skin[t[2]] {
			bare = append(bare, t)
		} else {
			other = append(other, t)
		}
	}
	onSkin := make([]bool, len(f.body))
	onOther := make([]bool, len(f.body))
	g.mark(m, bare, onSkin)
	g.mark(m, other, onOther)
	for v := range onSkin {
		onSkin[v], onOther[v] = !onSkin[v], !onOther[v]
	}
	toSkin, toOther := g.distanceTransform(onSkin), g.distanceTransform(onOther)
	out := make([]bool, len(f.body))
	for v, on := range f.body {
		out[v] = on && toSkin[v] < toOther[v]
	}
	return out
}

func countTrue(b []bool) int {
	n := 0
	for _, x := range b {
		if x {
			n++
		}
	}
	return n
}

// largest returns the largest 26-connected component of set.
func largest(g *grid, set []bool) []bool {
	lab, sizes := g.components(set)
	best := 0
	for id := 1; id < len(sizes); id++ {
		if best == 0 || sizes[id] > sizes[best] {
			best = id
		}
	}
	out := make([]bool, len(set))
	for v, l := range lab {
		out[v] = best > 0 && int(l) == best
	}
	return out
}

// hemAt is the skirt's hem height at angle a, interpolated between sectors.
func (c *clothing) hemAt(a float64) float64 {
	t := a/(2*math.Pi)*skirtSectors - 0.5
	s0 := int(math.Floor(t))
	w := t - float64(s0)
	h0, h1 := c.hem[(s0+skirtSectors)%skirtSectors], c.hem[(s0+1)%skirtSectors]
	return h0 + (h1-h0)*w
}

// sectorPoint is the centroid of the voxels of class within a sector half-width of angle a about axis and within two voxels of height y, or false when there are none.
func (f *fitter) sectorPoint(class []int8, kind int8, axis [2]float64, a, half, y float64) ([3]float64, bool) {
	g := f.g
	j := f.layerOf(y)
	var sum [3]float64
	n := 0
	for jj := max(j-2, 0); jj <= min(j+2, g.ny-1); jj++ {
		for k := range g.nz {
			for i := range g.nx {
				v := g.idx(i, jj, k)
				if class[v] != kind {
					continue
				}
				p := g.center(v)
				if angleDiff(angleOf(p, axis), a) <= half {
					sum = add(sum, p)
					n++
				}
			}
		}
	}
	if n == 0 {
		return [3]float64{}, false
	}
	return scale(sum, 1/float64(n)), true
}

// fitSkirtChains fits a chain to each selected eighth of the skirt that has cloth: root at the skirt's top, middle and tip through the middle of the cloth halfway down and at the hem.
func (c *clothing) fitSkirtChains(f *fitter, compact bool) {
	half := math.Pi / 8
	for i, a := range skirtAngles {
		if compact && i%2 == 0 {
			continue
		}
		hem := c.hemAt(a)
		if !(hem < c.top-2*f.g.h) {
			continue
		}
		var pts [3][3]float64
		ok := true
		for q, t := range []float64{0.08, 0.5, 0.97} {
			y := c.top - t*(c.top-hem)
			p, found := f.sectorPoint(c.class, clothSkirt, c.axis, a, half, y)
			if !found {
				ok = false
				break
			}
			// The middle of the cloth in that direction, at that height.
			p[1] = y
			pts[q] = p
		}
		if ok {
			c.chains = append(c.chains, chainFit{kind: ChainSkirt, name: fmt.Sprintf("Skirt%d", i), angle: a, parent: "Hips", pts: pts})
		}
	}
}

// hairHang is how far below the head's pivot a sector's hair must reach for fitHair to give it a chain, and lockHang how far once the hair at the back reaches hairHang, both as shares of the pivot's depth under the top of the head. Ears, jowls and other parts sticking out of a bald head beside the skull's core reach at most a little below the pivot, about as far as a bob's locks beside the face, but not at the back, where hair hangs down the nape; once the back says it is hair, a bob ending at the jaw gives every sector it covers a chain. neckHang is how far below the joint the head turns about hair must reach as well, in voxels, over most of the sector (see hangs): the height of the jaw is a guess on a face whose chin hangs over its neck, and where it comes out too high the jaw's own corners hang below it.
const (
	hairHang = 0.25
	lockHang = 0.08
	neckHang = 1.2
)

// lockReach is how far out from the skull's core, in voxels, hair stands at a lock fitHair gives a chain of its own: farther than the hair lying on the scalp, as an ahoge or a swept-up fringe stands.
const lockReach = 3

// fitHair marks the hair, what of the head stands out of the skull's core but skin (Options.Skin), and fits a chain to each eighth of it round the head whose hair hangs below the head's pivot (see hairHang), root halfway up the skull, middle and tip through the middle of the hair halfway down and at its ends; but the front, the face's, and the two either side of it, the locks lying against the cheeks, unless the skin marks the face. Once it has a chain, or the hair at the back hangs well below the pivot, it fits one more to the largest lock standing out from the upper half of the head (see lockReach), from its foot to its top, so the hair's locks, sides and back swing apart rather than as one piece; a bald head with no chain gets none, as its ears would pass for a lock.
func (c *clothing) fitHair(f *fitter, region []int8, m Mesh, compact bool) {
	g := f.g
	head := make([]bool, len(f.body))
	deepest := 0.0
	for v, r := range region {
		if r == regionHead {
			head[v] = true
			deepest = math.Max(deepest, f.dt[v])
		}
	}
	skull := largest(g, g.opening(head, g.distanceTransform(head), math.Max(2, 0.5*deepest)))
	pivot := f.lm["head"].Pos
	c.hairAxis = [2]float64{pivot[0], pivot[2]}
	if f.neck != nil {
		// The head turns about the top of the neck, below the jaw's line, over which the hair is measured.
		pivot[1] = f.hairY
	}
	var skin []bool
	if c.skin != nil {
		skin = f.skinVoxels(m, c.skin)
	}
	for v, on := range head {
		switch {
		case !on:
		case skin != nil && skin[v]:
			// Skin on the head in front of the pivot is the face's.
			c.face = c.face || angleDiff(angleOf(g.center(v), c.hairAxis), 0) < math.Pi/2
		case !skull[v]:
			c.class[v] = clothHair
		}
	}
	headLen := f.lm["headTop"].Pos[1] - pivot[1]
	rootY := pivot[1] + 0.5*headLen
	half := math.Pi / 8
	lows := make([]float64, len(hairAngles))
	counts := make([]int, len(hairAngles))
	for i, a := range hairAngles {
		lows[i] = math.Inf(1)
		for v, k := range c.class {
			if k == clothHair && angleDiff(angleOf(g.center(v), c.hairAxis), a) <= half {
				lows[i] = math.Min(lows[i], g.center(v)[1])
				counts[i]++
			}
		}
	}
	margin := math.Max(2*g.h, hairHang*headLen)
	back := math.Min(lows[3], math.Min(lows[4], lows[5]))
	long := back < pivot[1]-margin && (c.hangs(f, hairAngles[3], half) || c.hangs(f, hairAngles[4], half) || c.hangs(f, hairAngles[5], half))
	if long {
		margin = math.Max(g.h, lockHang*headLen)
	}
	for i, a := range hairAngles {
		lowY := lows[i]
		if i == 0 || ((compact || !c.face) && (i == 1 || i == 7)) || counts[i] < 20 || !(lowY < pivot[1]-margin) || !long && !c.hangs(f, a, half) {
			continue
		}
		var pts [3][3]float64
		ok := true
		for q, t := range []float64{0, 0.5, 0.97} {
			y := rootY - t*(rootY-lowY)
			p, found := f.sectorPoint(c.class, clothHair, c.hairAxis, a, half, y)
			if !found {
				ok = false
				break
			}
			p[1] = y
			pts[q] = p
		}
		if ok {
			c.chains = append(c.chains, chainFit{kind: ChainHair, name: fmt.Sprintf("Hair%d", i), angle: a, parent: "Head", pts: pts})
		}
	}
	if !compact && (long || slices.ContainsFunc(c.chains, func(ch chainFit) bool { return ch.kind == ChainHair })) {
		c.fitLock(f, skull, rootY, headLen)
	}
}

// hangs reports whether the hair within half of the direction a from the head's axis hangs past the joint of the neck (see neckHang) in most slices of that sector. A jaw's corner that looks round the sector's side does so in one or two. Without a neck to tell it by it does.
func (c *clothing) hangs(f *fitter, a, half float64) bool {
	if f.neck == nil {
		return true
	}
	var low [5]bool
	for v, k := range c.class {
		if (k != clothHair || f.neck.disc[v]) && (f.neck.over == nil || !f.neck.over[v]) {
			continue
		}
		p := f.g.center(v)
		d := math.Remainder(angleOf(p, c.hairAxis)-a, 2*math.Pi)
		if p[1] < f.neck.joint[1]-float64(neckHang*f.g.h) && math.Abs(d) < half {
			low[min(int((d+half)/(2*half)*float64(len(low))), len(low)-1)] = true
		}
	}
	n := 0
	for _, on := range low {
		if on {
			n++
		}
	}
	return 2*n > len(low)
}

// fitLock marks the largest lock of hair standing lockReach voxels or more out from the skull above rootY, at least three voxels tall and topping out in the upper half of the head above it, as clothLock, and fits lockChain to it: root at its foot, middle at its centre, tip at its top.
func (c *clothing) fitLock(f *fitter, skull []bool, rootY, headLen float64) {
	g := f.g
	notSkull := make([]bool, len(skull))
	for v, on := range skull {
		notSkull[v] = !on
	}
	out := g.distanceTransform(notSkull)
	far := make([]bool, len(skull))
	for v, k := range c.class {
		far[v] = k == clothHair && g.center(v)[1] > rootY && out[v] >= lockReach
	}
	lab, sizes := g.components(far)
	best := 0
	for id := 1; id < len(sizes); id++ {
		if best == 0 || sizes[id] > sizes[best] {
			best = id
		}
	}
	if best == 0 || sizes[best] < 6 {
		return
	}
	var lo, hi, mid [3]float64
	lo[1], hi[1] = math.Inf(1), math.Inf(-1)
	n := 0
	for v, l := range lab {
		if int(l) != best {
			continue
		}
		p := g.center(v)
		if p[1] < lo[1] {
			lo = p
		}
		if p[1] > hi[1] {
			hi = p
		}
		mid = add(mid, p)
		n++
	}
	if hi[1]-lo[1] < 3*g.h || hi[1] < rootY+0.25*headLen {
		return
	}
	// The lock is the hair within lockReach of the part standing farthest out, down to its foot: its skin and the hair round its base, whose vertices fall in the voxels about it.
	notLock := make([]bool, len(lab))
	for v, l := range lab {
		notLock[v] = int(l) != best
	}
	near := g.distanceTransform(notLock)
	for v, k := range c.class {
		if k == clothHair && near[v] < lockReach && g.center(v)[1] >= lo[1] {
			c.class[v] = clothLock
		}
	}
	mid = scale(mid, 1/float64(n))
	c.chains = append(c.chains, chainFit{kind: ChainHair, name: lockChain, angle: angleOf(mid, c.hairAxis), parent: "Head", pts: [3][3]float64{lo, mid, hi}, lock: true})
}

// chainBones returns the bones of the chains, three joints each named <chain>_0 to <chain>_2 under the chain's parent in bones, a skirt chain's under a helper <chain>_root at its root's place, and the chains as Fit reports them.
func (c *clothing) chainBones(bones []Bone) ([]Bone, []Chain) {
	index := map[string]int{}
	for i, b := range bones {
		index[b.Name] = i
	}
	var out []Bone
	var chains []Chain
	c.first = c.first[:0]
	for _, ch := range c.chains {
		parent := index[ch.parent]
		ci := Chain{Kind: ch.kind}
		if ch.kind == ChainSkirt {
			ci.Helper = ch.name + "_root"
			out = append(out, Bone{Name: ci.Helper, Parent: parent, Head: ch.pts[0], Tail: ch.pts[1]})
			parent = len(bones) + len(out) - 1
		}
		c.first = append(c.first, len(out))
		for q := range 3 {
			name := fmt.Sprintf("%s_%d", ch.name, q)
			tail := ch.pts[min(q+1, 2)]
			if q == 2 {
				tail = add(ch.pts[2], scale(sub(ch.pts[2], ch.pts[1]), 0.25))
			}
			b := Bone{Name: name, Parent: parent, Head: ch.pts[q], Tail: tail}
			parent = len(bones) + len(out)
			out = append(out, b)
			ci.Joints = append(ci.Joints, name)
		}
		chains = append(chains, ci)
	}
	return out, chains
}

// alongWeights shares a vertex u of the way down a chain among its three joints: the root joint's bone down to the middle, the middle's below it, blended over a band about the middle, and the tip joint, which turns as the middle's bone, at the very end.
func alongWeights(u float64) [3]float64 {
	b1, b2 := smoothstep(0.4, 0.6, u), smoothstep(0.85, 1, u)
	return [3]float64{1 - b1, b1 * (1 - b2), b1 * b2}
}

// weights is a sparse set of bone weights being mixed.
type weights map[uint16]float64

func (w weights) addInfluence(in Influence, s float64) {
	for k := range 4 {
		if in.Weights[k] > 0 {
			w[in.Joints[k]] += s * float64(in.Weights[k])
		}
	}
}

// influence keeps w's four heaviest bones, ties by lower index, drops those under minWeight of the total and normalises the rest as bindWeights does.
func (w weights) influence() Influence {
	type jw struct {
		j uint16
		w float64
	}
	var all []jw
	for j, x := range w {
		if x > 0 {
			all = append(all, jw{j, x})
		}
	}
	slices.SortFunc(all, func(a, b jw) int {
		if c := cmp.Compare(b.w, a.w); c != 0 {
			return c
		}
		return cmp.Compare(a.j, b.j)
	})
	// Summed in sorted order, not the map's, so the result is the same at every run.
	sum := 0.0
	for _, x := range all {
		sum += x.w
	}
	all = all[:min(len(all), 4)]
	kept := 0.0
	for i := range all {
		if all[i].w < minWeight*sum {
			all[i].w = 0
		}
		kept += all[i].w
	}
	var in Influence
	for k, x := range all {
		if x.w > 0 {
			in.Joints[k] = x.j
			in.Weights[k] = float32(x.w / kept)
		}
	}
	var s float32
	for k := 1; k < 4; k++ {
		s += in.Weights[k]
	}
	in.Weights[0] = 1 - s
	return in
}

// chainShare spreads share over the chains of kind about angle a: between the two chains on either side, by angle, or beyond the last chain on a side, as across the face between the hair's chains either side of it, to the nearest chain fading out over 45 degrees, or 22.5 across a face whose locks have chains, whose rest returns to the parent. It returns the chains with their shares and the share left to the parent.
func (c *clothing) chainShare(kind string, a float64) (idx []int, share []float64, rest float64) {
	var cs []int
	for i, ch := range c.chains {
		if ch.kind == kind && !ch.lock {
			cs = append(cs, i)
		}
	}
	if len(cs) == 0 {
		return nil, nil, 1
	}
	if len(cs) == 1 {
		f := 1 - smoothstep(0, math.Pi/4, angleDiff(a, c.chains[cs[0]].angle))
		return cs, []float64{f}, 1 - f
	}
	// Chains sorted by angle; a gap wider than 90 degrees between neighbours is bare, and so is the hair's gap across the front, the face's, however close the locks either side of it come: the last chain's to the first, as no hair chain lies at the front.
	slices.SortFunc(cs, func(x, y int) int { return cmp.Compare(c.chains[x].angle, c.chains[y].angle) })
	for k := range cs {
		a0, a1 := c.chains[cs[k]].angle, c.chains[cs[(k+1)%len(cs)]].angle
		span := math.Mod(a1-a0+2*math.Pi, 2*math.Pi)
		off := math.Mod(a-a0+2*math.Pi, 2*math.Pi)
		if off > span || span > math.Pi/2+1e-9 || (kind == ChainHair && k == len(cs)-1) {
			continue
		}
		t := off / span
		return []int{cs[k], cs[(k+1)%len(cs)]}, []float64{1 - t, t}, 0
	}
	near := cs[0]
	for _, i := range cs {
		if angleDiff(a, c.chains[i].angle) < angleDiff(a, c.chains[near].angle) {
			near = i
		}
	}
	// The locks either side of the face come within 45 degrees of its middle, so the fringe over it fades out of them twice as fast, and stays with the head.
	fade := math.Pi / 4
	if kind == ChainHair && c.face {
		fade = math.Pi / 8
	}
	f := 1 - smoothstep(0, fade, angleDiff(a, c.chains[near].angle))
	return []int{near}, []float64{f}, 1 - f
}

// apply reweights the skirt's and hair's vertices of m, given their geodesic weights in infl: to their chains when there are any, or else a skirt to Hips alone, so a raised knee passes through the skirt rather than tearing its layers apart; and then smooths the weights of those vertices and their neighbours along the mesh's edges, so no edge spans a jump in weight, and with the skirt's vertices near them, so layers of cloth lying close together but not joined, including cloth resting on the body that keeps the body's weights, move together. chainBase is the index of the first chain bone in the result's bones.
func (c *clothing) apply(g *grid, body []bool, m Mesh, bones []Bone, chainBase int, infl []Influence) {
	index := map[string]uint16{}
	for i, b := range bones {
		index[b.Name] = uint16(i)
	}
	hasChains := map[string]bool{}
	for _, ch := range c.chains {
		hasChains[ch.kind] = true
	}
	touched := make([]bool, len(m.Positions))
	// skirt marks the touched vertices of the skirt, which spatialSmooth blends with what lies near them.
	skirt := make([]bool, len(m.Positions))
	any := false
	for v, p := range m.Positions {
		vox := nearestVoxel(g, body, p)
		if vox < 0 {
			continue
		}
		near := 0.0
		if c.skirtDist != nil {
			near = 1 - smoothstep(0, 3, c.skirtDist[vox])
		}
		w := weights{}
		switch {
		case (c.class[vox] == clothHair || c.class[vox] == clothLock) && c.skin != nil && c.skin[v]:
			// Skin the hair lies against stays with the body.
			continue
		case c.class[vox] == clothHair:
			if !hasChains[ChainHair] {
				continue
			}
			c.hairAlong(w, p, angleOf(p, c.hairAxis), index["Head"], chainBase)
		case c.class[vox] == clothLock:
			ci := slices.IndexFunc(c.chains, func(ch chainFit) bool { return ch.lock })
			if ci < 0 {
				continue
			}
			lo, hi := c.chains[ci].pts[0][1], c.chains[ci].pts[2][1]
			u := math.Min(math.Max((p[1]-lo)/math.Max(hi-lo, g.h), 0), 1)
			c.chainJoints(w, ci, 1, u, u, index["Head"], chainBase)
		case near > 0:
			// The skirt's weights fade into the body's own over a few voxels around the skirt, whatever voxel a vertex falls in, so layers of cloth that lie close together but are not joined move together; and they fade where the cloth lies on the body.
			b := near * smoothstep(0, 2, c.coreDist[vox])
			sw := weights{index["Hips"]: 1}
			if hasChains[ChainSkirt] {
				a := angleOf(p, c.axis)
				u := math.Min(math.Max((c.top-p[1])/math.Max(c.top-c.hemAt(a), g.h), 0), 1)
				sw = weights{}
				// Cloth near a leg hangs from the chains as deep as it hangs: lifted with the thigh by the chain's root and held off it by the spring's colliders, it clears the leg better than cloth weighted higher up the chain, which stays with the hips while the knee comes through it.
				c.chainWeights(sw, ChainSkirt, a, u, index["Hips"], chainBase)
			}
			if b == 0 {
				// Cloth lying on the body keeps the body's weights but is smoothed with the cloth around it.
				touched[v] = c.class[vox] == clothSkirt
				skirt[v] = touched[v]
				continue
			}
			w.addInfluence(infl[v], 1-b)
			for j, x := range sw {
				w[j] += b * x
			}
			skirt[v] = true
		default:
			continue
		}
		if len(w) == 0 {
			continue
		}
		infl[v] = w.influence()
		touched[v] = true
		any = true
	}
	if any {
		smoothWeights(m, infl, touched, 2*g.h, 3)
		spatialSmooth(m, infl, skirt, spatialReach*g.h, 3)
		c.foldBleed(infl, touched, bones, chainBase)
		// One more pass smooths what the folding moved into its neighbours, so no edge joins a vertex hanging from a chain's root to one hanging from its tip.
		smoothWeights(m, infl, touched, 2*g.h, 1)
		c.settleHair(infl, bones, chainBase)
	}
}

// settleHair keeps hair and the skin beside it apart: smoothing gives the nape's skin some of the hair's weight and the hair's ends some of the neck's, so the hair drags the neck as it swings, and the head turning leaves the hair's ends behind with the neck. On a vertex weighted to both a hair chain and a bone of the body other than Head, the lesser of the two moves onto Head, by a share rising smoothly from an even split, so the hair follows the head and its chains and the skin the head and the neck. A vertex then left on Head and a chain's tip has the tip's weight moved onto its middle joint, as foldBleed does, since the two are three bones apart.
func (c *clothing) settleHair(infl []Influence, bones []Bone, chainBase int) {
	head := -1
	for i, b := range bones {
		if b.Name == "Head" {
			head = i
		}
	}
	depth := map[uint16]int{}
	for ci, ch := range c.chains {
		if ch.kind == ChainHair {
			for q := range 3 {
				depth[uint16(chainBase+c.first[ci]+q)] = q
			}
		}
	}
	if head < 0 || len(depth) == 0 {
		return
	}
	isChain := func(j uint16) bool { return int(j) >= chainBase }
	for v, in := range infl {
		var hair, body, held float64
		for k := range 4 {
			j, x := in.Joints[k], float64(in.Weights[k])
			if x <= 0 {
				continue
			}
			_, h := depth[j]
			switch {
			case h:
				hair += x
			case int(j) == head:
				held += x
			case !isChain(j):
				body += x
			}
		}
		if hair == 0 || (body == 0 && held == 0) {
			continue
		}
		// toHead is the share of the body's weight that moves onto Head; the rest of the move takes the hair's.
		toHead := smoothstep(0.5, 0.8, hair/(hair+body))
		w := weights{}
		for k := range 4 {
			j, x := in.Joints[k], float64(in.Weights[k])
			if x <= 0 {
				continue
			}
			d, h := depth[j]
			switch {
			case h && body > 0:
				w[uint16(head)] += (1 - toHead) * x
				x *= toHead
			case !h && int(j) != head && !isChain(j):
				w[uint16(head)] += toHead * x
				x *= 1 - toHead
			}
			if h && d == 2 {
				if s := smoothstep(0.02, 0.15, held+body*toHead); s > 0 {
					w[j-1] += s * x
					x *= 1 - s
				}
			}
			w[j] += x
		}
		infl[v] = w.influence()
	}
}

// foldBleed keeps every touched vertex within two bones: on a vertex weighted to a bone of the body other than the chains' parents, such as a leg or the neck, it moves the weight of a chain's lower joints onto the chain's root, and on one weighted to a chain's parent, Hips or Head, or to a skirt chain's helper, which rests with Hips, the weight of the chain's tip onto its middle joint. Smoothing mixes cloth resting on a thigh, which keeps the leg's weight, or cloth beside the outermost chain, which shares the parent's, with the cloth hanging next to it, and a vertex on two bones three apart tears when one turns and the other swings. The share it moves grows smoothly with the body's or the parent's weight, between foldFrom and foldTo (skirtFrom and skirtTo for a skirt's fold onto its roots), so a vertex just under the threshold and its neighbour just over it still hang from nearly the same depth of the chain; a hard cut there would trade the bleed for an edge joining a chain's root to its tip.
func (c *clothing) foldBleed(infl []Influence, touched []bool, bones []Bone, chainBase int) {
	const foldFrom, foldTo = 0.02, 0.15
	// A skirt folds onto its chains' roots only where a leg holds much of the cloth: cloth resting on a thigh that swings with the chain's lower joints, kept off the leg by its colliders, passes through the thigh far less often than cloth pinned to the root, which only follows the thigh's swing in part.
	const skirtFrom, skirtTo = 0.05, 0.25
	parent := map[string]uint16{}
	for i, b := range bones {
		switch b.Name {
		case "Hips":
			parent[ChainSkirt] = uint16(i)
		case "Head":
			parent[ChainHair] = uint16(i)
		}
	}
	// link is each chain joint's chain and depth; a skirt chain's helper, which rests with Hips, holds weight as Hips does.
	type link struct{ chain, depth int }
	chainOf := map[uint16]link{}
	helperOf := map[uint16]string{}
	for ci, ch := range c.chains {
		for q := range 3 {
			chainOf[uint16(chainBase+c.first[ci]+q)] = link{ci, q}
		}
		if ch.kind == ChainSkirt {
			helperOf[uint16(chainBase+c.first[ci]-1)] = ch.kind
		}
	}
	for v, t := range touched {
		if !t {
			continue
		}
		in := infl[v]
		// body is the weight on bones of the body other than the chains' parents, such as a leg under a skirt or the neck under hair; held that on each chain kind's parent.
		body, held := 0.0, map[uint16]float64{}
		for k := range 4 {
			j, x := in.Joints[k], float64(in.Weights[k])
			_, chain := chainOf[j]
			switch {
			case x <= 0 || chain:
			case j == parent[ChainSkirt] || j == parent[ChainHair]:
				held[j] += x
			case helperOf[j] != "":
				held[parent[helperOf[j]]] += x
			default:
				body += x
			}
		}
		toRoot := map[string]float64{ChainHair: smoothstep(foldFrom, foldTo, body), ChainSkirt: smoothstep(skirtFrom, skirtTo, body)}
		w := weights{}
		moved := false
		for k := range 4 {
			j, x := in.Joints[k], float64(in.Weights[k])
			if x <= 0 {
				continue
			}
			l, chain := chainOf[j]
			if !chain {
				w[j] += x
				continue
			}
			depth := l.depth
			root := j - uint16(depth)
			if f := toRoot[c.chains[l.chain].kind]; depth > 0 && f > 0 {
				w[root] += f * x
				x *= 1 - f
				moved = true
			}
			if p, ok := parent[c.chains[l.chain].kind]; ok && depth == 2 {
				if s := smoothstep(foldFrom, foldTo, held[p]); s > 0 {
					w[root+1] += s * x
					x *= 1 - s
					moved = true
				}
			}
			w[j] += x
		}
		if moved {
			infl[v] = w.influence()
		}
	}
}

// chainWeights adds to w the weights of a vertex at angle a and u of the way down the chains of kind, the root fifth of the way blending from parent, or a skirt chain's helper, into the chains. A vertex whose weight the chains share with parent, beside the outermost chain, takes the chains' joints as though it hung higher, by the square of the chains' share, so it never weighs on both parent and a chain's tip joint, three bones apart.
func (c *clothing) chainWeights(w weights, kind string, a, u float64, parent uint16, chainBase int) {
	idx, share, rest := c.chainShare(kind, a)
	w[parent] += rest
	for k, ci := range idx {
		c.chainJoints(w, ci, share[k], u, u*(1-rest)*(1-rest), parent, chainBase)
	}
}

// chainJoints adds to w share of the weights of a vertex u of the way down chain ci, the root fifth of the way blending from parent, or a skirt chain's helper, into the chain, and shared among the chain's joints as one deep of the way down.
func (c *clothing) chainJoints(w weights, ci int, share, u, deep float64, parent uint16, chainBase int) {
	root := smoothstep(0, 0.2, u)
	along := alongWeights(deep)
	// The blend from the parent goes to a skirt chain's helper, which rests with Hips but turns the whole chain, so the skirt's top turns with the cloth below it.
	top := parent
	if c.chains[ci].kind == ChainSkirt {
		top = uint16(chainBase + c.first[ci] - 1)
	}
	w[top] += share * (1 - root)
	for q := range 3 {
		if x := share * root * along[q]; x > 0 {
			w[uint16(chainBase+c.first[ci]+q)] += x
		}
	}
}

// hairAlong sets w to the weights of a hair vertex at p and angle a: how far down it hangs is measured from its chains' root height to their tips, interpolated between the chains as their shares are.
func (c *clothing) hairAlong(w weights, p [3]float64, a float64, head uint16, chainBase int) {
	idx, share, _ := c.chainShare(ChainHair, a)
	if len(idx) == 0 {
		w[head] = 1
		return
	}
	var top, tip, sum float64
	for k, ci := range idx {
		s := math.Max(share[k], 1e-6)
		top += s * c.chains[ci].pts[0][1]
		tip += s * c.chains[ci].pts[2][1]
		sum += s
	}
	top, tip = top/sum, tip/sum
	u := (top - p[1]) / math.Max(top-tip, 1e-6)
	if u <= 0 {
		w[head] = 1
		return
	}
	c.chainWeights(w, ChainHair, a, math.Min(u, 1), head, chainBase)
}

// nearestVoxel returns the voxel of body nearest p among the eight whose centres surround it, else the one holding p, or -1 when that is not body either.
func nearestVoxel(g *grid, body []bool, p [3]float64) int {
	fi := (p[0]-g.org[0])/g.h - 0.5
	fj := (p[1]-g.org[1])/g.h - 0.5
	fk := (p[2]-g.org[2])/g.h - 0.5
	i0, j0, k0 := int(math.Floor(fi)), int(math.Floor(fj)), int(math.Floor(fk))
	best, bd := -1, math.Inf(1)
	for dj := range 2 {
		for dk := range 2 {
			for di := range 2 {
				i, j, k := i0+di, j0+dj, k0+dk
				if i < 0 || j < 0 || k < 0 || i >= g.nx || j >= g.ny || k >= g.nz {
					continue
				}
				v := g.idx(i, j, k)
				if !body[v] {
					continue
				}
				if d := length(sub(g.center(v), p)); d < bd {
					best, bd = v, d
				}
			}
		}
	}
	if best < 0 {
		i, j, k := g.cell(p)
		if v := g.idx(i, j, k); body[v] {
			best = v
		}
	}
	return best
}

// smoothWeights averages, iterations times, the weights of every touched vertex and its neighbours along the edges of m no longer than reach half with the mean of their neighbours', in vertex order from the previous iteration's weights so the result does not depend on the order. Longer edges, of a coarse mesh, would carry weights across the whole part.
func smoothWeights(m Mesh, infl []Influence, touched []bool, reach float64, iterations int) {
	adj := map[int32][]int32{}
	link := func(a, b int32) {
		if !slices.Contains(adj[a], b) {
			adj[a] = append(adj[a], b)
		}
	}
	for _, t := range m.Triangles {
		for e := range 3 {
			a, b := t[e], t[(e+1)%3]
			if (touched[a] || touched[b]) && length(sub(m.Positions[a], m.Positions[b])) <= reach {
				link(a, b)
				link(b, a)
			}
		}
	}
	verts := make([]int32, 0, len(adj))
	for v := range adj {
		verts = append(verts, v)
	}
	slices.Sort(verts)
	next := make([]Influence, len(verts))
	for range iterations {
		for i, v := range verts {
			w := weights{}
			w.addInfluence(infl[v], 0.5)
			nb := adj[v]
			for _, u := range nb {
				w.addInfluence(infl[u], 0.5/float64(len(nb)))
			}
			next[i] = w.influence()
		}
		for i, v := range verts {
			infl[v] = next[i]
		}
	}
}

// spatialSmooth averages, iterations times, the weights of every vertex of set with those of the other vertices of set within radius of it, joined to it or not, so layers of cloth lying close together keep together; the body under the cloth, outside set, keeps its own weights.
func spatialSmooth(m Mesh, infl []Influence, set []bool, radius float64, iterations int) {
	type key [3]int
	cell := func(p [3]float64) key {
		return key{int(math.Floor(p[0] / radius)), int(math.Floor(p[1] / radius)), int(math.Floor(p[2] / radius))}
	}
	var verts []int32
	grid := map[key][]int32{}
	for v, on := range set {
		if on {
			verts = append(verts, int32(v))
			c := cell(m.Positions[v])
			grid[c] = append(grid[c], int32(v))
		}
	}
	adj := make([][]int32, len(verts))
	for i, v := range verts {
		p := m.Positions[v]
		c := cell(p)
		for dx := -1; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				for dz := -1; dz <= 1; dz++ {
					for _, u := range grid[key{c[0] + dx, c[1] + dy, c[2] + dz}] {
						if u != v && length(sub(m.Positions[u], p)) <= radius {
							adj[i] = append(adj[i], u)
						}
					}
				}
			}
		}
		slices.Sort(adj[i])
	}
	next := make([]Influence, len(verts))
	for range iterations {
		for i, v := range verts {
			w := weights{}
			w.addInfluence(infl[v], 0.5)
			for _, u := range adj[i] {
				w.addInfluence(infl[u], 0.5/float64(len(adj[i])))
			}
			if len(adj[i]) == 0 {
				w.addInfluence(infl[v], 0.5)
			}
			next[i] = w.influence()
		}
		for i, v := range verts {
			infl[v] = next[i]
		}
	}
}
