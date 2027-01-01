package autorig

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
)

// layerComp is one 8-connected component of the body in a horizontal layer of voxels.
type layerComp struct {
	layer      int
	area       int
	sumI, sumK int
	minI, maxI int
	minK, maxK int
}

// fitter finds the landmarks of a humanoid in a voxelised body.
type fitter struct {
	// tall is the height of the figure with all it wears where the grid holds less, 0 otherwise.
	tall float64
	g    *grid
	res  int
	// body is the largest 26-connected component of the solid, which the landmarks are found on.
	body []bool
	// dt is each body voxel's distance in voxels to the outside.
	dt []float64
	// lab is each body voxel's layer component, an index into comps; -1 outside the body.
	lab        []int32
	comps      []layerComp
	layerComps [][]int
	// j0 and j1 are the lowest and highest layers holding body voxels; xb is the body's bounding box centre in voxel units along i.
	j0, j1 int
	xb     float64
	// legSide marks the body voxels below the crotch that belong to the left (1) or right (2) leg.
	legSide []int8
	crotchJ int
	// torso holds, per layer from the crotch up, the components connected to the legs through the layers below; trunk the one of them that carries the torso itself, the largest over the trunk below.
	torso map[int][]int
	trunk map[int]int
	// wrap holds, per layer, the components going all the way round the trunk, the hem of a coat or a robe, which count toward its reach.
	wrap map[int][]int
	// armTop is the topmost layer of an arm separateArms followed and cut loose from the body on each side, or 0: it leaves nothing of the arm in the trunk below the armpit.
	armTop [2]int
	// split gives the layers between where the thighs first touch and the crotch the column that parts the legs.
	split map[int]float64
	// stubs is the lower part of a body that plump found no legs on, nil for any other.
	stubs *stubs
	// byTrunk marks a side whose armpit was found from the trunk alone (see fitTorso), as it is unless the trunk's reach jumps nowhere.
	byTrunk [2]bool
	// cx is the torso's centre in voxel units along i; hw the torso's half-width at each armpit, in voxels, for the left [0] and right [1] sides.
	cx      float64
	armpitJ [2]int
	hw      [2]float64
	neckJ   int
	topJ    int
	// jawJ is the layer of the jaw line, above which the body is the head's; neckR is the neck's radius in voxels and neckZ the depth of its centre in metres. noChin says no chin juts out, so the jaw is taken to slope down forward from the head joint at 45 degrees instead (see regions).
	jawJ   int
	noChin bool
	// arms holds what fitArm measured on each side, and wristT, when over 0, the share of the arm at which it puts the wrist instead of looking for it (see agreeWrists).
	arms   [2]armFit
	wristT float64
	neckR  float64
	neckZ  float64
	// neck is the neck findNeck found, nil when the body has none to tell.
	neck *neckCut
	// hairY is, where neck is found, the height at the jaw that fitHair measures the hair from.
	hairY float64
	// core is the body opened by a ball of about 2% of its height: the torso, legs and head whole, without the sheets and strands of cloth and hair hanging off them; nil until coreOf.
	core []bool

	over     map[string][3]float64
	lm       map[string]Landmark
	warnings []Warning
}

func newFitter(g *grid, res int, over map[string][3]float64) (*fitter, error) {
	lab, sizes := g.components(g.solid)
	best := 0
	for id := 1; id < len(sizes); id++ {
		if best == 0 || sizes[id] > sizes[best] {
			best = id
		}
	}
	if best == 0 || sizes[best] < 64 {
		return nil, errors.New("autorig: the mesh encloses too little volume to fit a skeleton; raise the resolution or close the mesh")
	}
	f := &fitter{g: g, res: res, body: make([]bool, len(lab)), over: over, lm: map[string]Landmark{}, torso: map[int][]int{}, trunk: map[int]int{}, wrap: map[int][]int{}, split: map[int]float64{}}
	minI, maxI := g.nx, -1
	f.j0, f.j1 = g.ny, -1
	for v, l := range lab {
		if int(l) != best {
			continue
		}
		f.body[v] = true
		i, j, _ := g.coords(v)
		minI, maxI = min(minI, i), max(maxI, i)
		f.j0, f.j1 = min(f.j0, j), max(f.j1, j)
	}
	f.xb = float64(minI+maxI) / 2
	f.dt = g.distanceTransform(f.body)
	f.layers()
	return f, nil
}

// layers labels the 8-connected components of every layer of the body.
func (f *fitter) layers() {
	g := f.g
	f.lab = make([]int32, len(f.body))
	for v := range f.lab {
		f.lab[v] = -1
	}
	f.layerComps = make([][]int, g.ny)
	var stack []int
	for j := range g.ny {
		for k := range g.nz {
			for i := range g.nx {
				v := g.idx(i, j, k)
				if !f.body[v] || f.lab[v] >= 0 {
					continue
				}
				id := len(f.comps)
				c := layerComp{layer: j, minI: i, maxI: i, minK: k, maxK: k}
				f.lab[v] = int32(id)
				stack = append(stack[:0], v)
				for len(stack) > 0 {
					u := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					ui, _, uk := g.coords(u)
					c.area++
					c.sumI += ui
					c.sumK += uk
					c.minI, c.maxI = min(c.minI, ui), max(c.maxI, ui)
					c.minK, c.maxK = min(c.minK, uk), max(c.maxK, uk)
					for dk := -1; dk <= 1; dk++ {
						for di := -1; di <= 1; di++ {
							a, b := ui+di, uk+dk
							if a < 0 || b < 0 || a >= g.nx || b >= g.nz {
								continue
							}
							w := g.idx(a, j, b)
							if f.body[w] && f.lab[w] < 0 {
								f.lab[w] = int32(id)
								stack = append(stack, w)
							}
						}
					}
				}
				f.comps = append(f.comps, c)
				f.layerComps[j] = append(f.layerComps[j], id)
			}
		}
	}
}

// overlapping returns the components of layer j that share a column (i, k) with a component of set in layer from, in ascending order.
func (f *fitter) overlapping(j, from int, set []int) []int {
	if len(set) == 0 || from < 0 || from >= f.g.ny {
		return nil
	}
	in := map[int32]bool{}
	for _, c := range set {
		in[int32(c)] = true
	}
	found := map[int]bool{}
	g := f.g
	for k := range g.nz {
		for i := range g.nx {
			v, u := g.idx(i, j, k), g.idx(i, from, k)
			if f.body[v] && f.body[u] && in[f.lab[u]] {
				found[int(f.lab[v])] = true
			}
		}
	}
	out := make([]int, 0, len(found))
	for c := range found {
		out = append(out, c)
	}
	sort.Ints(out)
	return out
}

func (f *fitter) x(i float64) float64 { return f.g.org[0] + float64((i+0.5)*f.g.h) }
func (f *fitter) y(j float64) float64 { return f.g.org[1] + float64((j+0.5)*f.g.h) }
func (f *fitter) z(k float64) float64 { return f.g.org[2] + float64((k+0.5)*f.g.h) }

// layerOf is the layer holding height y, clamped to the body.
func (f *fitter) layerOf(y float64) int {
	return min(max(int(math.Floor((y-f.g.org[1])/f.g.h)), f.j0), f.j1)
}

// height is the body's height in metres.
func (f *fitter) height() float64 { return float64(f.j1-f.j0+1) * f.g.h }

// frac is n voxels for a share s of the body's height, at least 1.
func (f *fitter) frac(s float64) int { return max(1, int(math.Round(s*float64(f.j1-f.j0+1)))) }

func (f *fitter) set(name string, p [3]float64, source string) {
	if o, ok := f.over[name]; ok {
		p, source = o, Override
	}
	f.lm[name] = Landmark{Name: name, Pos: p, Source: source}
}

func (f *fitter) warn(kind, msg string, names ...string) {
	f.warnings = append(f.warnings, Warning{Kind: kind, Landmarks: names, Message: msg})
}

// fit places every landmark.
func (f *fitter) fit() error {
	f.fitLegs()
	f.fitTorso()
	f.fitSpine()
	f.placeLegs()
	for s := range 2 {
		if err := f.fitArm(s); err != nil {
			return err
		}
	}
	if err := f.agreeWrists(); err != nil {
		return err
	}
	f.agreeShoulders()
	f.placeClavicles()
	f.checkFacing()
	return nil
}

// sideName is the landmark suffix of side s: 0 is the character's left (+X), 1 its right.
func sideName(s int) string { return [2]string{".L", ".R"}[s] }

// sign is +1 for the left side and -1 for the right.
func sign(s int) float64 { return [2]float64{1, -1}[s] }

// fitLegs follows the two legs up from the feet, through the components of each layer that overlap the leg's components in the layer below, until they join at the crotch, and marks their voxels. When the legs do not stand apart, the crotch is estimated, low where the body has none (see plump) and else at 47% of the height, and the legs split at the body's centre.
func (f *fitter) fitLegs() {
	jb := min(f.j0+f.frac(0.02), f.j1)
	var left, right []int
	for _, c := range f.layerComps[jb] {
		ci := float64(f.comps[c].sumI) / float64(f.comps[c].area)
		if ci >= f.xb {
			left = append(left, c)
		} else {
			right = append(right, c)
		}
	}
	legs := map[int][2][]int{jb: {left, right}}
	tracked := len(left) > 0 && len(right) > 0
	crotch := -1
	top := f.layerOf(f.y(float64(f.j0)) + 0.75*f.height())
	for j := jb + 1; tracked && j <= top; j++ {
		l := f.overlapping(j, j-1, left)
		r := f.overlapping(j, j-1, right)
		if len(l) == 0 || len(r) == 0 {
			tracked = false
			break
		}
		if slices.ContainsFunc(l, func(c int) bool { return slices.Contains(r, c) }) {
			a, b := f.middle(left), f.middle(right)
			apart, pl, pr := f.partAgain(j, min(top, f.j0+f.frac(0.5)), l, r, a, b)
			if apart < 0 {
				crotch = j
				break
			}
			// Boots or the bands round two calves that touch are no crotch: the legs part again above them.
			both := f.union(l, r)
			for ; j < apart; j++ {
				f.split[j] = (a + b) / 2
				legs[j] = [2][]int{both, both}
				both = f.overlapping(j+1, j, both)
			}
			l, r = pl, pr
		}
		left, right = l, r
		legs[j] = [2][]int{l, r}
	}
	if crotch < 0 || crotch-f.j0 < f.frac(legsLeast) {
		// What joins at once is no crotch but two shoes side by side under legs that touch.
		tracked = false
	}
	if tracked {
		// Thighs that touch below the crotch, as a stout or a big-headed figure's do, are still two as long as the body is shallow between them.
		a, b := f.middle(left), f.middle(right)
		both := f.overlapping(crotch, crotch-1, append(slices.Clone(left), right...))
		limit := min(crotch+f.frac(grooveReach), top)
		if crotch-f.j0 < f.frac(grooveLeast) {
			limit = crotch
		}
		for ; crotch < limit; crotch++ {
			mid, ok := f.groove(crotch, both, a, b)
			if !ok {
				break
			}
			f.split[crotch] = mid
			legs[crotch] = [2][]int{both, both}
			both = f.overlapping(crotch+1, crotch, both)
		}
		for j := jb - 1; j >= f.j0; j-- {
			up := legs[j+1]
			legs[j] = [2][]int{f.overlapping(j, j+1, up[0]), f.overlapping(j, j+1, up[1])}
		}
	}
	low, plump := 0, false
	if !tracked || crotch-f.j0 < f.frac(feetJoin) {
		low, plump = f.plump()
	}
	if o, ok := f.over["crotch"]; ok {
		if crotch = f.layerOf(o[1]); crotch > 2*low-f.j0 {
			f.stubs = nil
		} else if plump {
			tracked = false
		}
	} else if plump {
		tracked = false
		crotch = low
		f.warn(Estimated, "the body stands on its feet without legs, so the crotch was placed low, a third of the way up to the middle of the belly, and the legs split at the body's centre; set the crotch landmark to place it", "crotch")
	} else if !tracked {
		crotch = f.layerOf(f.y(float64(f.j0)) + 0.47*f.height())
		f.warn(Estimated, "the legs do not stand apart, so the crotch was placed at 47% of the height and the legs split at the body's centre; set the crotch landmark to place it", "crotch")
	}
	f.crotchJ = crotch
	// Untracked layers below the crotch take every component connected to the feet, split at the centre.
	all := slices.Clone(f.layerComps[f.j0])
	f.legSide = make([]int8, len(f.body))
	g := f.g
	for j := f.j0; j < crotch; j++ {
		if j > f.j0 {
			all = f.overlapping(j, j-1, all)
		}
		sides, ok := legs[j]
		mid, split := f.split[j]
		for k := range g.nz {
			for i := range g.nx {
				v := g.idx(i, j, k)
				if !f.body[v] {
					continue
				}
				c := int(f.lab[v])
				switch {
				case split && slices.Contains(sides[0], c):
					f.legSide[v] = 2
					if float64(i) >= mid {
						f.legSide[v] = 1
					}
				case ok && tracked && slices.Contains(sides[0], c):
					f.legSide[v] = 1
				case ok && tracked && slices.Contains(sides[1], c):
					f.legSide[v] = 2
				case (!ok || !tracked) && slices.Contains(all, c):
					f.legSide[v] = 2
					if float64(i) >= f.xb {
						f.legSide[v] = 1
					}
				}
			}
		}
	}
	f.torso[crotch] = f.overlapping(crotch, crotch-1, all)
	if len(f.torso[crotch]) == 0 {
		f.torso[crotch] = slices.Clone(f.layerComps[crotch])
	}
}

// fitTorso follows the torso up from the crotch to the top of the head, finds each armpit where the torso's reach to that side jumps as an arm joins it, and the neck at the narrowest cross-section between the armpits and the widest layer of the head. The reach is the trunk's, the torso's largest component in each layer over the trunk below: an arm whose hand rests on the hip or the thigh joins the torso there, below the armpit, and rises beside the trunk as part of the torso, so the reach of the whole torso jumps nowhere, or only where the arm's own outline does. When the trunk's reach jumps nowhere either, the whole torso's is used.
func (f *fitter) fitTorso() {
	// over returns the components of layer j that lie over, in any of the bridgeGap layers below it, the components of(that layer) names: a lay figure's segments stand a layer or two apart where they meet only at their ball joint or elsewhere, as the waist above the pelvis does, and the fit follows the body up across such a gap as bridgeGaps joins parts across one.
	over := func(j int, of func(int) []int) []int {
		var out []int
		for d := 1; d <= bridgeGap && j-d >= f.crotchJ; d++ {
			for _, c := range f.overlapping(j, j-d, of(j-d)) {
				if !slices.Contains(out, c) {
					out = append(out, c)
				}
			}
		}
		slices.Sort(out)
		return out
	}
	f.topJ = f.crotchJ
	for j := f.crotchJ + 1; j <= f.j1; j++ {
		t := over(j, func(j int) []int { return f.torso[j] })
		if len(t) == 0 {
			break
		}
		f.torso[j] = t
		f.topJ = j
	}
	largestOf := func(cs []int) int {
		best := -1
		for _, c := range cs {
			if best < 0 || f.comps[c].area > f.comps[best].area {
				best = c
			}
		}
		return best
	}
	f.trunk[f.crotchJ] = largestOf(f.torso[f.crotchJ])
	for j := f.crotchJ + 1; j <= f.topJ; j++ {
		t := largestOf(over(j, func(j int) []int { return []int{f.trunk[j]} }))
		if t < 0 {
			t = largestOf(f.torso[j])
		}
		f.trunk[j] = t
	}
	for j := f.crotchJ; j <= f.topJ; j++ {
		f.wrap[j] = f.wraps(j, f.trunk[j])
	}
	reachOf := func(cs []int, s int) float64 {
		r := math.Inf(-1)
		for _, c := range cs {
			cp := f.comps[c]
			if s == 0 {
				r = math.Max(r, float64(cp.maxI)-f.xb)
			} else {
				r = math.Max(r, f.xb-float64(cp.minI))
			}
		}
		return r
	}
	reach := func(j, s int) float64 {
		if f.byTrunk[s] {
			return reachOf(append([]int{f.trunk[j]}, f.wrap[j]...), s)
		}
		return reachOf(f.torso[j], s)
	}
	start := min(f.crotchJ+f.frac(0.10), f.topJ)
	jump := 0.025 * float64(f.j1-f.j0+1)
	for s := range 2 {
		f.armpitJ[s] = -1
		for _, byTrunk := range []bool{true, false} {
			f.byTrunk[s] = byTrunk
			first := start + 1
			if f.armTop[s] > 0 {
				// The arm is known, so what stands out lower is clothing.
				first = max(first, f.armTop[s]-f.frac(lobeFused)-1)
			}
			for j := first; j <= f.topJ; j++ {
				if len(f.wrap[j]) > 0 && len(f.wrap[j-1]) == 0 && reachOf([]int{f.trunk[j]}, s)-reach(j-1, s) <= jump {
					// The hem of a coat starts here, not an arm.
					continue
				}
				if reach(j, s)-reach(j-1, s) > jump {
					f.armpitJ[s] = j
					break
				}
			}
			if f.armpitJ[s] >= 0 {
				break
			}
		}
		if f.armpitJ[s] < 0 {
			f.byTrunk[s] = false
			if f.armTop[s] > 0 {
				f.byTrunk[s], f.armpitJ[s] = true, min(f.armTop[s]+1, f.topJ)
			}
		}
	}
	// The torso's centre: the median centroid of its layers between the crotch and the lower armpit, of the trunk alone when an armpit was found from it, so an arm that rises beside it from the hip does not pull the centre over, nor a bag or holster worn on one side the layers it hangs over.
	lowArm := f.topJ
	for s := range 2 {
		if f.armpitJ[s] >= 0 {
			lowArm = min(lowArm, f.armpitJ[s])
		}
	}
	var mids []float64
	for j := f.crotchJ; j < lowArm; j++ {
		area, si := 0, 0
		cs := f.torso[j]
		if f.byTrunk[0] || f.byTrunk[1] {
			cs = []int{f.trunk[j]}
		}
		for _, c := range cs {
			area += f.comps[c].area
			si += f.comps[c].sumI
		}
		if area > 0 {
			mids = append(mids, float64(si)/float64(area))
		}
	}
	f.cx = f.xb
	if n := len(mids); n > 0 {
		slices.Sort(mids)
		f.cx = (mids[(n-1)/2] + mids[n/2]) / 2
	}
	for s := range 2 {
		name := "armpit" + sideName(s)
		if o, ok := f.over[name]; ok {
			f.armpitJ[s] = f.layerOf(o[1])
			f.hw[s] = math.Abs(o[0]-f.x(f.cx)) / f.g.h
			continue
		}
		if f.armpitJ[s] < 0 {
			f.armpitJ[s] = f.layerOf(f.y(float64(f.crotchJ)) + 0.45*(f.y(float64(f.topJ))-f.y(float64(f.crotchJ))))
			f.warn(Estimated, fmt.Sprintf("no arm joins the torso on the %s side, so the armpit was placed from body proportions; set the %s landmark, or pose the arms apart from the body", [2]string{"left", "right"}[s], name), name)
		}
		r := reach(max(f.armpitJ[s]-1, f.crotchJ), s)
		f.hw[s] = math.Max(r+(f.xb-f.cx)*sign(s), 1)
	}
	area := func(j int) float64 {
		a := 0
		for _, c := range f.torso[j] {
			a += f.comps[c].area
		}
		return float64(a)
	}
	smooth := func(j int) float64 {
		var s float64
		n := 0
		for d := -2; d <= 2; d++ {
			if jj := j + d; jj >= f.crotchJ && jj <= f.topJ {
				s += area(jj)
				n++
			}
		}
		return s / float64(n)
	}
	ja := max(f.armpitJ[0], f.armpitJ[1])
	mid := (ja + f.topJ) / 2
	headMax := mid
	for j := mid; j <= f.topJ; j++ {
		if area(j) > area(headMax) {
			headMax = j
		}
	}
	f.neckJ = -1
	for j := ja; j <= headMax; j++ {
		if f.neckJ < 0 || smooth(j) < smooth(f.neckJ) {
			f.neckJ = j
		}
	}
	if headMax-ja < 3 || f.neckJ < 0 {
		f.neckJ = ja + (f.topJ-ja)/3
		f.warn(Estimated, "the neck is not narrower than the head and shoulders, so it was placed from body proportions; set the neck and head landmarks to place them", "neck", "head")
	}
}

// torsoCenter is the centre of the torso in layer j: x at the torso's centre and z at the centroid of its voxels within 60% of the narrower armpit half-width of that centre, which keeps arms out.
func (f *fitter) torsoCenter(j int) [3]float64 {
	g := f.g
	half := 0.6 * math.Min(f.hw[0], f.hw[1])
	sumK, n := 0, 0
	in := map[int]bool{}
	for _, c := range f.torso[j] {
		in[c] = true
	}
	for k := range g.nz {
		for i := range g.nx {
			v := g.idx(i, j, k)
			if f.body[v] && in[int(f.lab[v])] && math.Abs(float64(i)-f.cx) <= half {
				sumK += k
				n++
			}
		}
	}
	zc := float64(g.nz) / 2
	if n > 0 {
		zc = float64(sumK) / float64(n)
	}
	return [3]float64{f.x(f.cx), f.y(float64(j)), f.z(zc)}
}

// flank returns what tells whether the surface at p, below the armpit on side s, is the trunk's and not that of an arm beside it: the body voxel nearest to it in its layer is one of the trunk. Where the trunk's reach jumps on the way down from the armpit, as at a hand on the hip, the trunk goes only as far as it did above.
func (f *fitter) flank(s int) func(p [3]float64) bool {
	top := min(f.armpitJ[s]-1, f.topJ)
	if top < f.crotchJ {
		return nil
	}
	trunk := make([]map[int32]bool, top-f.crotchJ+1)
	reach := make([]float64, len(trunk))
	last := f.hw[s]
	for j := top; j >= f.crotchJ; j-- {
		r, of := math.Inf(-1), map[int32]bool{}
		for _, c := range append([]int{f.trunk[j]}, f.wrap[j]...) {
			if c < 0 {
				continue
			}
			of[int32(c)] = true
			if s == 0 {
				r = math.Max(r, float64(f.comps[c].maxI)-f.cx)
			} else {
				r = math.Max(r, f.cx-float64(f.comps[c].minI))
			}
		}
		if math.Abs(r-last) <= 0.025*float64(f.j1-f.j0+1) {
			last, trunk[j-f.crotchJ] = r, of
		}
		reach[j-f.crotchJ] = last
	}
	const far = 6
	return func(p [3]float64) bool {
		i, j, k := f.g.cell(p)
		j = min(max(j, f.crotchJ), top)
		at := j - f.crotchJ
		if trunk[at] == nil {
			return (p[0]-f.x(f.cx))*sign(s) <= (reach[at]+0.5)*f.g.h
		}
		best, in := far*far+1, false
		for dk := -far; dk <= far; dk++ {
			for di := -far; di <= far; di++ {
				d := di*di + dk*dk
				if d >= best || i+di < 0 || k+dk < 0 || i+di >= f.g.nx || k+dk >= f.g.nz {
					continue
				}
				if c := f.lab[f.g.idx(i+di, j, k+dk)]; c >= 0 {
					best, in = d, trunk[at][c]
				}
			}
		}
		return in
	}
}

// fitSpine places the crotch, armpits, hips, spine, chest, neck, head and head top.
func (f *fitter) fitSpine() {
	if f.neck = f.findNeck(); f.neck != nil {
		f.hairY = f.neck.joint[1]
		if f.fitJaw() {
			jy, top := f.y(float64(f.jawJ))-f.g.h/2, f.y(float64(f.topJ)+0.5)
			f.hairY = jy + float64(0.1*(top-jy))
		}
		f.neckJ = f.layerOf(f.neck.at[1])
		// fitTorso saw no neck in the layers; this one is no guess.
		f.warnings = slices.DeleteFunc(f.warnings, func(w Warning) bool { return slices.Contains(w.Landmarks, "neck") })
	}
	crotch := f.torsoCenter(f.crotchJ)
	crotch[1] -= f.g.h / 2
	f.set("crotch", crotch, Detected)
	for s := range 2 {
		j := f.armpitJ[s]
		p := f.torsoCenter(max(j-1, f.crotchJ))
		p[0] = f.x(f.cx + sign(s)*f.hw[s])
		p[1] = f.y(float64(j)) - f.g.h/2
		f.set("armpit"+sideName(s), p, Detected)
	}
	cy := f.lm["crotch"].Pos[1]
	ny := f.y(float64(f.neckJ))
	ty := f.g.org[1] + float64(float64(f.topJ+1)*f.g.h)
	at := func(y float64) [3]float64 {
		p := f.torsoCenter(f.layerOf(y))
		p[1] = y
		return p
	}
	span := ny - cy
	f.set("hips", at(cy+float64(0.22*span)), Detected)
	f.set("spine", at(cy+float64(0.42*span)), Detected)
	f.set("chest", at(cy+float64(0.68*span)), Detected)
	f.set("neck", at(cy+float64(0.90*span)), Detected)
	// The head turns about the skull base, just above the jaw line and behind the jaw over the neck's centre, so the whole face turns with it. Without a chin, as on a head that leans forward off a thick neck, it turns a little above the neck, and the head's region starts there, so the mouth turns with the head.
	if n := f.neck; n != nil {
		f.jawJ, f.neckR, f.neckZ = f.layerOf(n.joint[1]), n.radius/f.g.h, n.at[2]
		head := n.joint
		head[0] = f.x(f.cx)
		f.set("head", head, Detected)
	} else if f.fitJaw() {
		jy := f.y(float64(f.jawJ)) - f.g.h/2
		head := at(jy + float64(0.1*(ty-jy)))
		head[2] = f.neckZ
		f.set("head", head, Detected)
	} else {
		head := at(ny + float64(0.08*(ty-ny)))
		f.jawJ, f.noChin = f.layerOf(head[1]), true
		f.set("head", head, Detected)
	}
	// The head top: the centroid of the top 3% of the torso's layers, at the top of the highest.
	var si, sk, n int
	for j := max(f.topJ-f.frac(0.03), f.crotchJ); j <= f.topJ; j++ {
		for _, c := range f.torso[j] {
			si += f.comps[c].sumI
			sk += f.comps[c].sumK
			n += f.comps[c].area
		}
	}
	top := [3]float64{f.x(f.cx), ty, f.lm["head"].Pos[2]}
	if n > 0 {
		top[0], top[2] = f.x(float64(si)/float64(n)), f.z(float64(sk)/float64(n))
	}
	f.set("headTop", top, Detected)
}

// legStats returns the centroid of side s's leg voxels in layer j, in voxel units, their front-to-back extent in voxels and their count.
func (f *fitter) legStats(j, s int) (ci, ck float64, depth, n int) {
	g := f.g
	minK, maxK := g.nz, -1
	si, sk, over := 0, 0, 0
	deepest := 0.0
	for k := range g.nz {
		for i := range g.nx {
			v := g.idx(i, j, k)
			if f.legSide[v] != int8(s+1) {
				continue
			}
			si += i
			sk += k
			n++
			minK, maxK = min(minK, k), max(maxK, k)
			if s < 2 && sign(s)*(float64(i)-f.xb) < 0 {
				over++
			} else {
				deepest = math.Max(deepest, f.dt[v])
			}
		}
	}
	if n == 0 {
		return 0, 0, 0, 0
	}
	if 5*over > n {
		// A leg that touches the inside of a robe comes with the cloth all round both legs: its middle is that of the deep part on its own side.
		var ri, rk, c int
		for k := range g.nz {
			for i := range g.nx {
				if v := g.idx(i, j, k); f.legSide[v] == int8(s+1) && sign(s)*(float64(i)-f.xb) >= 0 && f.dt[v] >= 0.5*deepest {
					ri, rk, c = ri+i, rk+k, c+1
				}
			}
		}
		if c > 0 {
			return float64(ri) / float64(c), float64(rk) / float64(c), maxK - minK + 1, n
		}
	}
	return float64(si) / float64(n), float64(sk) / float64(n), maxK - minK + 1, n
}

// placeLegs places each leg's hip 4.5% of the height above the crotch over the leg's centroid below it, the ankle where the foot stops reaching out in front, the knee 48% of the way from ankle to hip, and the toe at the foot's front.
func (f *fitter) placeLegs() {
	cy := f.lm["crotch"].Pos[1]
	h := f.height()
	for s := range 2 {
		suffix := sideName(s)
		at := func(j int) ([3]float64, bool) {
			ci, ck, _, n := f.legStats(j, s)
			if n == 0 {
				return [3]float64{}, false
			}
			return [3]float64{f.x(ci), f.y(float64(j)), f.z(ck)}, true
		}
		jh := max(f.crotchJ-f.frac(0.03), f.j0)
		hip, ok := at(jh)
		if !ok {
			hip = [3]float64{f.x(f.cx + sign(s)*0.5*f.hw[s]), 0, f.lm["crotch"].Pos[2]}
		}
		hip[1] = cy + float64(0.045*h)
		f.set("hip"+suffix, hip, Detected)
		// The shin's depth: the median front-to-back extent between 25% and 60% of the way up the leg.
		legLen := f.crotchJ - f.j0
		var depths []int
		for j := f.j0 + legLen/4; j <= f.j0+legLen*3/5; j++ {
			if _, _, d, n := f.legStats(j, s); n > 0 {
				depths = append(depths, d)
			}
		}
		ankleJ := -1
		if len(depths) > 0 {
			slices.Sort(depths)
			shin := float64(depths[len(depths)/2])
			// Find the deepest layer of the foot near the sole so rounded soles whose bottom voxel is narrower than 1.3*shin still register before the narrowing at the ankle.
			footPeakJ, footPeakD := -1, 0
			for j := f.j0; j <= f.j0+legLen/4; j++ {
				if _, _, d, n := f.legStats(j, s); n > 0 && d > footPeakD {
					footPeakJ, footPeakD = j, d
				}
			}
			if footPeakJ >= 0 && float64(footPeakD) > 1.3*shin {
				for j := footPeakJ + 1; j < f.j0+legLen/2; j++ {
					_, _, d0, n0 := f.legStats(j, s)
					_, _, d1, n1 := f.legStats(j+1, s)
					if n0 > 0 && n1 > 0 && float64(d0) <= 1.3*shin && float64(d1) <= 1.3*shin {
						ankleJ = j
						break
					}
				}
			}
		}
		source := Detected
		if ankleJ <= f.j0 {
			ankleJ = f.layerOf(f.y(float64(f.j0)) + 0.045*h)
			source = Estimated
			f.warn(Estimated, "the foot does not reach out in front of the leg, so the ankle was placed at 4.5% of the height; set the ankle landmark to place it", "ankle"+suffix)
		}
		ankle, ok := at(ankleJ)
		if !ok {
			ankle = [3]float64{hip[0], f.y(float64(ankleJ)), hip[2]}
		}
		f.set("ankle"+suffix, ankle, source)
		ky := float64(ankle[1] + float64(0.48*(f.lm["hip"+suffix].Pos[1]-ankle[1])))
		knee, ok := at(f.layerOf(ky))
		if !ok {
			knee = lerp(ankle, hip, 0.48)
		}
		knee[1] = ky
		f.set("knee"+suffix, knee, Detected)
		// The toe: the centroid of the foot's foremost voxels.
		g := f.g
		bk, si, sj, n := -1, 0, 0, 0
		for j := f.j0; j < ankleJ; j++ {
			for k := range g.nz {
				for i := range g.nx {
					v := g.idx(i, j, k)
					if f.legSide[v] != int8(s+1) || k < bk {
						continue
					}
					if k > bk {
						bk, si, sj, n = k, 0, 0, 0
					}
					si += i
					sj += j
					n++
				}
			}
		}
		toe := add(ankle, [3]float64{0, -0.03 * h, 0.06 * h})
		if n > 0 {
			toe = [3]float64{f.x(float64(si) / float64(n)), f.y(float64(sj) / float64(n)), f.z(float64(bk))}
		}
		f.set("toe"+suffix, toe, source)
	}
}

// fitArm finds side s's hand at the body voxel beside the torso, below the neck and off the legs, farthest through the body from the core of the chest, follows the medial path from the chest to it, and places the shoulder where the upper arm's axis leaves the torso, the wrist where a sleeve ends or the arm is narrowest before the palm (see wristAt) and the elbow at a clear bend, or 55% of the way to the wrist when the arm is nearly straight.
func (f *fitter) fitArm(s int) error {
	suffix := sideName(s)
	names := []string{"shoulder" + suffix, "elbow" + suffix, "wrist" + suffix, "handTip" + suffix}
	allSet := true
	for _, n := range names {
		if _, ok := f.over[n]; !ok {
			allSet = false
		}
	}
	g := f.g
	// The core: the deepest torso voxel near the centre, 85% of the way from the crotch to the neck's narrowest layer, or 80% to its narrowest place, which lies higher, at the height of the shoulders, and not under the armpit, where armMask leaves the torso out.
	up := 0.85
	if f.neck != nil {
		up = 0.8
	}
	jc := f.layerOf(f.y(float64(f.crotchJ)) + up*(f.y(float64(f.neckJ))-f.y(float64(f.crotchJ))))
	jc = max(jc, min(f.armpitJ[s], f.neckJ-1))
	core := -1
	half := 0.5 * math.Min(f.hw[0], f.hw[1])
	for k := range g.nz {
		for i := range g.nx {
			v := g.idx(i, jc, k)
			if f.body[v] && math.Abs(float64(i)-f.cx) <= half && (core < 0 || f.dt[v] > f.dt[core]) {
				core = v
			}
		}
	}
	var path [][3]float64
	var depth []float64
	var mask []bool
	through := false
	if core >= 0 {
		mask = f.armMask(s)
		path, depth = f.armPath(s, core, mask, 2)
		if len(path) < 4 {
			path, depth = f.armPath(s, core, mask, 0)
		}
		if len(path) < 4 && !allSet {
			// No arm leaves the torso at the shoulders: follow the farthest part beside the torso as before, and say the arm is a guess.
			path, depth = f.armPath(s, core, f.body, 0)
			through = len(path) >= 4
			mask = nil
		}
	}
	if len(path) < 4 {
		if allSet {
			for _, n := range names {
				f.set(n, [3]float64{}, Override)
			}
			return nil
		}
		return fmt.Errorf("autorig: found no %s arm beside the torso below the neck; set the landmarks %s, %s, %s and %s", [2]string{"left", "right"}[s], names[0], names[1], names[2], names[3])
	}
	// The shoulder: where the path from the core first reaches the torso's half-width at the armpit.
	cxm := f.x(f.cx)
	edge := f.hw[s] * g.h
	sh := len(path) - 1
	for i, p := range path {
		if sign(s)*(p[0]-cxm) >= edge {
			sh = i
			break
		}
	}
	arm, armDepth := path[sh:], depth[sh:]
	if len(arm) < 4 {
		arm, armDepth = path[len(path)-4:], depth[len(path)-4:]
	}
	if hung, hungDepth, ok := f.hangingArm(s, arm, armDepth); ok {
		arm, armDepth = hung, hungDepth
	} else {
		arm = slices.Clone(arm)
		arm[0] = f.armAxis(s, arm, armDepth, cxm, edge)
	}
	// A forearm or hand lying against the hip or the thigh is cut off where it meets them, which the mask leaves out: follow it on through the solid.
	rests, tipSource := false, Detected
	// measured counts the points whose depth is the arm's own, and not that of the body the hand rests on.
	measured := len(arm)
	if mask != nil && f.restsOn(arm[len(arm)-1], mask) {
		arm, armDepth, measured = f.extendArm(arm, armDepth)
		rests, tipSource = true, Estimated
		f.warn(Estimated, fmt.Sprintf("the %s hand rests on the body, so the arm was followed straight on along the forearm to find the hand tip; set the wrist and handTip landmarks to place them", [2]string{"left", "right"}[s]), "handTip"+suffix)
	}
	arc := make([]float64, len(arm))
	for i := 1; i < len(arm); i++ {
		arc[i] = arc[i-1] + length(sub(arm[i], arm[i-1]))
	}
	// An arm that runs on past where any arm ends has followed what its hand holds: the arm ends there.
	if limit := armReach * f.height(); arc[len(arc)-1] > limit {
		n := max(4, slices.IndexFunc(arc, func(a float64) bool { return a > limit }))
		arm, armDepth, arc = arm[:n], armDepth[:n], arc[:n]
	}
	total := arc[len(arc)-1]
	at := func(t float64) [3]float64 {
		target := float64(t * total)
		for i := 1; i < len(arc); i++ {
			if arc[i] >= target {
				seg := arc[i] - arc[i-1]
				if seg <= 0 {
					return arm[i]
				}
				return lerp(arm[i-1], arm[i], (target-arc[i-1])/seg)
			}
		}
		return arm[len(arm)-1]
	}
	// Where the arm shows no wrist, it is put 75% of the way, a human hand taking the last quarter of the arm.
	wristT, shown := f.wristAt(arm, arc, armDepth, measured)
	if f.wristT > 0 {
		wristT, shown = f.wristT, true
	}
	f.arms[s] = armFit{length: total, shoulder: arm[0], tip: arm[len(arm)-1], wristT: wristT, shown: shown}
	wristSource := Detected
	if !shown {
		wristT, wristSource = 0.75, Estimated
		f.warn(Estimated, fmt.Sprintf("the %s arm does not narrow at the wrist, so the wrist was placed 75%% of the way from the shoulder to the hand tip; set the wrist landmark to place it", [2]string{"left", "right"}[s]), "wrist"+suffix)
	}
	wrist := at(wristT)
	// The elbow: the point between shoulder and wrist farthest from the line joining them, when it lies more than a fifth of that length off it (a bend of about 45 degrees), else 55% of the way.
	shoulder := arm[0]
	chord := sub(wrist, shoulder)
	cl := length(chord)
	ei, dev := -1, 0.0
	for i := range arm {
		if arc[i]/total >= wristT {
			break
		}
		if d := segmentDist(arm[i], shoulder, wrist); d > dev {
			ei, dev = i, d
		}
	}
	elbow := at(0.55 * wristT)
	if ei >= 0 && dev > 0.2*cl {
		elbow = arm[ei]
	}
	f.set(names[0], shoulder, Detected)
	f.set(names[1], elbow, Detected)
	f.set(names[2], wrist, wristSource)
	f.set(names[3], arm[len(arm)-1], tipSource)
	f.checkArm(s, through, rests)
	return nil
}

// armLength is a human arm's length from the shoulder to the finger tips, as a share of the height.
const armLength = 0.44

// extendArm continues arm, the path from the shoulder to where it meets the body the arm mask leaves out, straight on through the solid along the forearm from nine tenths of the way, until it leaves the solid, runs into a part half again as thick as the arm below the shoulder, or makes the arm armLength long: a hand by the thigh ends at its finger tips beside it, a hand on the hip where it meets the hip.
func (f *fitter) extendArm(arm [][3]float64, depth []float64) ([][3]float64, []float64, int) {
	g := f.g
	total := 0.0
	arc := make([]float64, len(arm))
	for i := 1; i < len(arm); i++ {
		total += length(sub(arm[i], arm[i-1]))
		arc[i] = total
	}
	// The medial path curls out to the surface at its end: follow on from nine tenths of the way, along the forearm from half the way there.
	index := func(t float64) int {
		return max(0, slices.IndexFunc(arc, func(a float64) bool { return a >= t*total }))
	}
	cut := index(0.9)
	end := arm[cut]
	dir := sub(end, arm[index(0.5)])
	l := length(dir)
	if l <= 0 {
		return arm, depth, len(arm)
	}
	dir = scale(dir, 1/l)
	// The arm is no thicker past the elbow than its thickest there.
	thick := 0.0
	for i := index(0.4); i <= cut; i++ {
		thick = math.Max(thick, depth[i])
	}
	arm, depth = slices.Clone(arm[:cut+1]), slices.Clone(depth[:cut+1])
	limit := armLength*f.height() - arc[cut]
	for t := g.h / 2; t <= limit; t += g.h / 2 {
		p := add(end, scale(dir, t))
		i, j, k := g.cell(p)
		v := g.idx(i, j, k)
		if !f.body[v] || f.dt[v] > 1.5*thick {
			break
		}
		arm = append(arm, p)
		depth = append(depth, f.dt[v])
	}
	return arm, depth, cut + 1
}

// restsOn says the arm's end at p lies against the body that mask leaves out, the torso below the armpit or a leg, as a hand on the hip or the thigh does.
func (f *fitter) restsOn(p [3]float64, mask []bool) bool {
	g := f.g
	i, j, k := g.cell(p)
	r := 2
	for dj := -r; dj <= r; dj++ {
		for dk := -r; dk <= r; dk++ {
			for di := -r; di <= r; di++ {
				a, b, c := i+di, j+dj, k+dk
				if a < 0 || b < 0 || c < 0 || a >= g.nx || b >= g.ny || c >= g.nz {
					continue
				}
				if v := g.idx(a, b, c); f.body[v] && !mask[v] {
					return true
				}
			}
		}
	}
	return false
}

// armMask is the body without the torso's layers below side s's armpit, so a path from the chest reaches only what leaves the torso at the shoulders: a skirt, a coat's tails or a hand resting on the hip, joined to the torso below the armpit, are out of reach, while an arm hanging clear of the body below the armpit is not part of those layers. On a side whose armpit the trunk gave (see fitTorso), only the trunk's layers are, and of them only what is thick enough to survive opening the body by the ball coreOf opens it by, so an arm rising beside the trunk from a hand on the hip, and a forearm lying against the hip, stay in reach. Every thick part counts, not only coreOf's largest: a lay figure's pelvis stands apart from its waist once opened, and left open the path ran over it from one hip to the other.
func (f *fitter) armMask(s int) []bool {
	mask := slices.Clone(f.body)
	blocked, round := map[int32]bool{}, map[int32]bool{}
	for j := f.crotchJ; j < f.armpitJ[s]-1; j++ {
		for _, c := range f.wrap[j] {
			round[int32(c)] = true
		}
		if f.byTrunk[s] {
			blocked[int32(f.trunk[j])] = true
			continue
		}
		for _, c := range f.torso[j] {
			blocked[int32(c)] = true
		}
	}
	var core []bool
	if f.byTrunk[s] && f.armTop[s] == 0 {
		core = f.g.opening(f.body, f.dt, f.coreRadius())
	}
	for v, on := range mask {
		if on && (round[f.lab[v]] || blocked[f.lab[v]] && (core == nil || core[v]) || f.legSide[v] != 0) {
			mask[v] = false
		}
	}
	return mask
}

// checkArm turns side s's arm landmarks into estimates, with a warning, when the arm the fit followed cannot be an arm: one reached only through the torso below the armpit (through), a shoulder below the armpit, or a hand tip on a leg or below the knee, which is where a skirt's hem or a boot, not a hand, would be, unless the hand rests on the body (rests), when its tip was placed on along the forearm and may lie on the thigh.
func (f *fitter) checkArm(s int, through, rests bool) {
	suffix := sideName(s)
	side := [2]string{"left", "right"}[s]
	estimate := func(msg string, names ...string) {
		var hit []string
		for _, n := range names {
			if l := f.lm[n+suffix]; l.Source != Override {
				l.Source = Estimated
				f.lm[n+suffix] = l
				hit = append(hit, n+suffix)
			}
		}
		if len(hit) > 0 {
			f.warn(Estimated, msg, hit...)
		}
	}
	if through {
		estimate(fmt.Sprintf("no %s arm leaves the torso at the shoulder, so the arm was followed to the farthest part beside the torso, which may be clothing; set the shoulder, elbow, wrist and handTip landmarks, or pose the arms apart from the body", side), "shoulder", "elbow", "wrist", "handTip")
		return
	}
	g := f.g
	sh := f.lm["shoulder"+suffix].Pos
	if sh[1] < f.lm["armpit"+suffix].Pos[1]-2*g.h {
		estimate(fmt.Sprintf("the %s shoulder was found below the armpit, so the arm the fit followed is likely clothing; set the shoulder, elbow, wrist and handTip landmarks", side), "shoulder", "elbow", "wrist", "handTip")
		return
	}
	tip := f.lm["handTip"+suffix].Pos
	i, j, k := g.cell(tip)
	if !rests && (f.legSide[g.idx(i, j, k)] != 0 || tip[1] < f.lm["knee"+suffix].Pos[1]) {
		estimate(fmt.Sprintf("the %s hand tip was found on a leg or below the knee, which is likely clothing or a boot; set the wrist and handTip landmarks", side), "wrist", "handTip")
	}
}

// placeClavicles places each clavicle, the head of the shoulder bone, a fifth of the way from the torso's centre to the shoulder at the shoulder's height, at the torso's front-to-back centre there.
func (f *fitter) placeClavicles() {
	cxm := f.x(f.cx)
	for s := range 2 {
		sh := f.lm["shoulder"+sideName(s)]
		c := f.torsoCenter(min(max(f.layerOf(sh.Pos[1]), f.crotchJ), f.topJ))
		c[0] = cxm + 0.2*(sh.Pos[0]-cxm)
		c[1] = sh.Pos[1]
		source := Detected
		if sh.Source == Estimated {
			source = Estimated
		}
		f.set("clavicle"+sideName(s), c, source)
	}
}

// fitJaw finds the jaw line, the lowest layer above the neck where the head juts forward of the neck's front by half the neck's radius (the chin), looking only along a strip as wide as the neck at the torso's centre so hair beside the face does not count, and the neck's radius and the depth of its centre, which the head turns over. It reports false when no chin juts out within the lower 40% of the way from the neck to the head top, above which what juts out is a nose or a brow.
func (f *fitter) fitJaw() bool {
	g := f.g
	area := 0
	for _, c := range f.torso[f.neckJ] {
		area += f.comps[c].area
	}
	r := math.Max(math.Sqrt(float64(area)/math.Pi), 1)
	strip := func(j int) (front int, meanK float64) {
		in := map[int32]bool{}
		for _, c := range f.torso[j] {
			in[int32(c)] = true
		}
		front = -1
		sum, n := 0, 0
		for k := range g.nz {
			for i := range g.nx {
				v := g.idx(i, j, k)
				if f.body[v] && in[f.lab[v]] && math.Abs(float64(i)-f.cx) <= r {
					front = max(front, k)
					sum += k
					n++
				}
			}
		}
		if n > 0 {
			meanK = float64(sum) / float64(n)
		}
		return front, meanK
	}
	front0, neckK := strip(f.neckJ)
	f.neckR, f.neckZ = r, f.z(neckK)
	for j := f.neckJ + 1; j <= f.neckJ+int(0.4*float64(f.topJ-f.neckJ)); j++ {
		if fr, _ := strip(j); fr >= 0 && float64(fr-front0) >= math.Max(0.5*r, 1.5) {
			f.jawJ = j
			return true
		}
	}
	return false
}

// coreOf returns the body's core, computing it once: the largest part of the body opened by a ball of coreRadius.
func (f *fitter) coreOf() []bool {
	if f.core == nil {
		f.core = largest(f.g, f.g.opening(f.body, f.dt, f.coreRadius()))
	}
	return f.core
}

// coreRadius is the radius in voxels of the ball coreOf opens the body by: 2.2% of its height, at least two voxels.
func (f *fitter) coreRadius() float64 {
	return math.Max(2, 0.022*float64(f.j1-f.j0+1))
}

// hangingArm refits an arm that hangs within 25 degrees of straight down, as in an I-pose. Such an arm joins the torso at the armpit, below the shoulder, so the path's first point past the torso's side is too low: the shoulder is instead on the arm's axis, extended up from where the arm first hangs free below the armpit, one arm's radius below where that axis leaves the top of the shoulder. It returns the arm from that shoulder to the hand tip with its depths, or false for an arm held out from the body.
func (f *fitter) hangingArm(s int, arm [][3]float64, depth []float64) ([][3]float64, []float64, bool) {
	reach := sub(arm[len(arm)-1], arm[0])
	if l := length(reach); l <= 0 || -reach[1]/l < math.Cos(25*math.Pi/180) {
		return nil, nil, false
	}
	g := f.g
	below := f.y(float64(f.armpitJ[s])) - g.h
	a := slices.IndexFunc(arm, func(p [3]float64) bool { return p[1] < below })
	if a < 0 || len(arm)-a < 6 {
		return nil, nil, false
	}
	axis := sub(arm[a], arm[a+(len(arm)-a)/3])
	al := length(axis)
	if al <= 0 {
		return nil, nil, false
	}
	up := scale(axis, 1/al)
	top := arm[a]
	for step := 1; step <= f.res; step++ {
		p := add(arm[a], scale(up, float64(step)*g.h/2))
		i, j, k := g.cell(p)
		if !f.body[g.idx(i, j, k)] || j >= f.neckJ {
			break
		}
		top = p
	}
	shoulder := sub(top, scale(up, depth[a]*g.h))
	if shoulder[1] <= arm[a][1]+g.h {
		return nil, nil, false
	}
	return append([][3]float64{shoulder}, arm[a:]...), append([]float64{depth[a]}, depth[a:]...), true
}

// armPath returns the medial path through mask from core to side s's hand tip, smoothed, with the body's depth in voxels along it, or nil when that side has no hand. The tip is found in two steps when minDepth is above 0: the voxel beside the torso, below the neck and off the legs farthest from core through the part of mask at least minDepth voxels deep, which a sheet of cloth the hand touches is too thin to carry the search into, and then, within a few of its own depths of it, the voxel of mask farthest from core in a straight line, the end of the fingers.
func (f *fitter) armPath(s, core int, mask []bool, minDepth float64) ([][3]float64, []float64) {
	g := f.g
	if !mask[core] {
		return nil, nil
	}
	search := mask
	if minDepth > 0 {
		search = make([]bool, len(mask))
		for v, on := range mask {
			search[v] = on && f.dt[v] >= minDepth
		}
		search[core] = true
	}
	geo := g.geodesic(search, []seed{{core, 0}}, nil)
	tip := -1
	for v, on := range search {
		if !on || f.legSide[v] != 0 || math.IsInf(geo[v], 1) {
			continue
		}
		i, j, _ := g.coords(v)
		if j >= f.neckJ || sign(s)*(float64(i)-f.cx) <= f.hw[s] {
			continue
		}
		if tip < 0 || geo[v] > geo[tip] {
			tip = v
		}
	}
	if tip < 0 || geo[tip] < 0.1*f.height() {
		return nil, nil
	}
	if minDepth > 0 {
		reach := (2*f.dt[tip] + 2) * g.h
		near := g.geodesicWithin(mask, tip, reach)
		c := g.center(core)
		best, bd := tip, length(sub(g.center(tip), c))
		for _, v := range near {
			if f.legSide[v] != 0 {
				continue
			}
			if d := length(sub(g.center(v), c)); d > bd {
				best, bd = v, d
			}
		}
		tip = best
	}
	return f.medialPathIn(mask, core, tip, func(d float64) float64 { return 1 + 6/float64(d*d) })
}

// medialPath is medialPathIn through the whole body.
func (f *fitter) medialPath(from, to int, stepCost func(depth float64) float64) ([][3]float64, []float64) {
	return f.medialPathIn(f.body, from, to, stepCost)
}

// medialPathIn returns the medial path through mask from voxel from to voxel to, the cheapest path when a step through a voxel costs stepCost of its depth in voxels (at least 1), which falls as the depth grows, smoothed, with the body's depth in voxels along it; it ends at to's own centre. It returns nil when the two are not connected.
func (f *fitter) medialPathIn(mask []bool, from, to int, stepCost func(depth float64) float64) ([][3]float64, []float64) {
	g := f.g
	cost := make([]float64, len(mask))
	for v, on := range mask {
		if on {
			cost[v] = stepCost(math.Max(f.dt[v], 1))
		}
	}
	vox := g.cheapest(mask, from, to, cost)
	if vox == nil {
		return nil, nil
	}
	w := max(1, f.res/80)
	path := make([][3]float64, len(vox))
	depth := make([]float64, len(vox))
	for i := range vox {
		var p [3]float64
		var d float64
		n := 0
		for o := -w; o <= w; o++ {
			if ii := i + o; ii >= 0 && ii < len(vox) {
				p = add(p, g.center(vox[ii]))
				d += f.dt[vox[ii]]
				n++
			}
		}
		path[i] = scale(p, 1/float64(n))
		depth[i] = d / float64(n)
	}
	path[len(path)-1] = g.center(to)
	return path, depth
}

// regions returns the body region of every voxel: an arm's within the tube around that arm's bones beside the torso below the neck, so a skirt or a flared hem beside the torso stays the torso's; a leg's below the crotch; the head's above the jaw line and, between the neck joint and the jaw, for what hangs from the head, such as hair, either joined to nothing below or hanging from it outside the neck (see hanging), as hair resting on the shoulders does; the torso's for the rest of the body; and regionNone for solid off it.
func (f *fitter) regions() []int8 {
	g := f.g
	out := make([]int8, len(f.body))
	var tubes [2]armTube
	for s := range 2 {
		tubes[s] = f.armTube(s)
	}
	neckJ := f.layerOf(f.lm["neck"].Pos[1])
	hang := f.hanging(neckJ)
	headP := f.lm["head"].Pos
	torso := map[int32]bool{}
	for j := neckJ; j < f.jawJ; j++ {
		for _, c := range f.torso[j] {
			torso[int32(c)] = true
		}
	}
	for v := range out {
		switch {
		case !f.body[v]:
			out[v] = regionNone
		case f.neck != nil && f.neck.head[v]:
			out[v] = regionHead
		case f.legSide[v] == 1:
			out[v] = regionLegL
		case f.legSide[v] == 2:
			out[v] = regionLegR
		default:
			i, j, _ := g.coords(v)
			out[v] = regionTorso
			switch {
			case f.neck == nil && j >= f.jawJ || (j >= neckJ && (!torso[f.lab[v]] || hang[v] || f.noChin && f.aboveJaw(g.center(v), headP))):
				out[v] = regionHead
			case j < f.neckJ:
				for s := range 2 {
					if sign(s)*(float64(i)-f.cx) > f.hw[s] && tubes[s].holds(g.center(v)) {
						out[v] = regionArmL + int8(s)
					}
				}
			}
		}
	}
	// Keep of each arm's region only what joins its bones within it, so cloth under a hand, inside the tube but apart from the hand, stays the torso's.
	for s := range 2 {
		arm := regionArmL + int8(s)
		in := make([]bool, len(out))
		for v, r := range out {
			in[v] = r == arm
		}
		lab, _ := g.components(in)
		keep := map[int32]bool{}
		t := tubes[s]
		for b := 0; b+1 < len(t.pts); b++ {
			steps := max(1, int(math.Ceil(length(sub(t.pts[b+1], t.pts[b]))/(g.h/2))))
			for q := 0; q <= steps; q++ {
				i, j, k := g.cell(lerp(t.pts[b], t.pts[b+1], float64(q)/float64(steps)))
				if l := lab[g.idx(i, j, k)]; l > 0 {
					keep[l] = true
				}
			}
		}
		for v, l := range lab {
			if l > 0 && !keep[l] {
				out[v] = regionTorso
			}
		}
	}
	f.wholeArms(out)
	return out
}

// wholeArms gives each arm what of the torso's region hangs together only through it, such as the finger tips past the hand's bones or the flare of a sleeve, so nothing beyond the wrist is taken for loose cloth.
func (f *fitter) wholeArms(region []int8) {
	g := f.g
	rest := make([]bool, len(region))
	var arms [2]int
	for v, r := range region {
		rest[v] = r == regionTorso
		if r == regionArmL || r == regionArmR {
			arms[r-regionArmL]++
		}
	}
	lab, sizes := g.components(rest)
	trunk := 0
	for id := 1; id < len(sizes); id++ {
		if trunk == 0 || sizes[id] > sizes[trunk] {
			trunk = id
		}
	}
	// touches is the arm each part touches, 0 for none and -1 for both or a part that touches a leg or the head too.
	touches := make([]int8, len(sizes))
	for v, l := range lab {
		if l == 0 || int(l) == trunk {
			continue
		}
		g.neighbours26(v, func(u int, _ float64) {
			r := region[u]
			if r == regionTorso || r == regionNone {
				return
			}
			if r != regionArmL && r != regionArmR || touches[l] != 0 && touches[l] != r {
				touches[l] = -1
				return
			}
			touches[l] = r
		})
	}
	for v, l := range lab {
		if l > 0 && int(l) != trunk && touches[l] > 0 && sizes[l] <= arms[touches[l]-regionArmL] {
			region[v] = touches[l]
		}
	}
}

// aboveJaw says p, below the head joint at head on a head without a chin line, is above the jaw taken to slope down forward from the head joint at 45 degrees: a chin that hangs over the neck, as on a hunched character, turns with the head.
func (f *fitter) aboveJaw(p, head [3]float64) bool {
	return p[1] >= head[1]-math.Max(p[2]-head[2], 0)
}

// hanging marks the body voxels between layers from and the jaw that hang straight down from the head outside the neck, as hair does: in each column outside one and a half neck radii of the neck's axis, the run of thin voxels (as thin as the column's voxel at the jaw line, or 1.5 voxels deep) down from the jaw line, which stops at the core, short of a shoulder the hair rests on.
func (f *fitter) hanging(from int) []bool {
	g := f.g
	out := make([]bool, len(f.body))
	cxm := f.x(f.cx)
	core := f.coreOf()
	for k := range g.nz {
		for i := range g.nx {
			v := g.idx(i, f.jawJ, k)
			p := g.center(v)
			if !f.body[v] || math.Hypot(p[0]-cxm, p[2]-f.neckZ) <= 1.5*f.neckR*g.h {
				continue
			}
			thin := math.Max(1.5*f.dt[v], 1.5)
			for j := f.jawJ - 1; j >= from; j-- {
				u := g.idx(i, j, k)
				if !f.body[u] || f.dt[u] > thin || core[u] {
					break
				}
				out[u] = true
			}
		}
	}
	return out
}

// armTube is the space around an arm's bones that its region may take: within radius of each segment of the polyline through its joints.
type armTube struct {
	pts    [][3]float64
	radius []float64
}

// armTube returns side s's arm tube: each bone's radius is one and a half times the deepest the body gets along it, plus a voxel, so a puffed sleeve around the bone is the arm's but a skirt beside it is not.
func (f *fitter) armTube(s int) armTube {
	g := f.g
	var t armTube
	for _, n := range []string{"shoulder", "elbow", "wrist", "handTip"} {
		t.pts = append(t.pts, f.lm[n+sideName(s)].Pos)
	}
	for b := 0; b+1 < len(t.pts); b++ {
		a, e := t.pts[b], t.pts[b+1]
		steps := max(1, int(math.Ceil(length(sub(e, a))/(g.h/2))))
		deepest := 0.0
		for q := 0; q <= steps; q++ {
			i, j, k := g.cell(lerp(a, e, float64(q)/float64(steps)))
			deepest = math.Max(deepest, f.dt[g.idx(i, j, k)])
		}
		t.radius = append(t.radius, (1.5*deepest+1)*g.h)
	}
	return t
}

func (t armTube) holds(p [3]float64) bool {
	for b, r := range t.radius {
		if segmentDist(p, t.pts[b], t.pts[b+1]) <= r {
			return true
		}
	}
	return false
}

// checkFacing warns when the feet reach backward, the sign of a mesh facing -Z.
func (f *fitter) checkFacing() {
	var reach float64
	for s := range 2 {
		reach += f.lm["toe"+sideName(s)].Pos[2] - f.lm["ankle"+sideName(s)].Pos[2]
	}
	if reach < -0.02*f.height() {
		f.warn("orientation", "the feet reach toward -Z, so the mesh seems to face -Z rather than +Z; give its facing axis")
	}
}
