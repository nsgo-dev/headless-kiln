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
	g   *grid
	res int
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
	// torso holds, per layer from the crotch up, the components connected to the legs through the layers below.
	torso map[int][]int
	// cx is the torso's centre in voxel units along i; hw the torso's half-width at each armpit, in voxels, for the left [0] and right [1] sides.
	cx      float64
	armpitJ [2]int
	hw      [2]float64
	neckJ   int
	topJ    int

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
	f := &fitter{g: g, res: res, body: make([]bool, len(lab)), over: over, lm: map[string]Landmark{}, torso: map[int][]int{}}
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
	f.checkFacing()
	return nil
}

// sideName is the landmark suffix of side s: 0 is the character's left (+X), 1 its right.
func sideName(s int) string { return [2]string{".L", ".R"}[s] }

// sign is +1 for the left side and -1 for the right.
func sign(s int) float64 { return [2]float64{1, -1}[s] }

// fitLegs follows the two legs up from the feet, through the components of each layer that overlap the leg's components in the layer below, until they join at the crotch, and marks their voxels. When the legs do not stand apart, the crotch is estimated at 47% of the height and the legs split at the body's centre.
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
			crotch = j
			break
		}
		left, right = l, r
		legs[j] = [2][]int{l, r}
	}
	if crotch < 0 {
		tracked = false
	}
	if tracked {
		for j := jb - 1; j >= f.j0; j-- {
			up := legs[j+1]
			legs[j] = [2][]int{f.overlapping(j, j+1, up[0]), f.overlapping(j, j+1, up[1])}
		}
	}
	if o, ok := f.over["crotch"]; ok {
		crotch = f.layerOf(o[1])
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
		for k := range g.nz {
			for i := range g.nx {
				v := g.idx(i, j, k)
				if !f.body[v] {
					continue
				}
				c := int(f.lab[v])
				switch {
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

// fitTorso follows the torso up from the crotch to the top of the head, finds each armpit where the torso's reach to that side jumps as an arm joins it, and the neck at the narrowest cross-section between the armpits and the widest layer of the head.
func (f *fitter) fitTorso() {
	f.topJ = f.crotchJ
	for j := f.crotchJ + 1; j <= f.j1; j++ {
		t := f.overlapping(j, j-1, f.torso[j-1])
		if len(t) == 0 {
			break
		}
		f.torso[j] = t
		f.topJ = j
	}
	reach := func(j, s int) float64 {
		r := math.Inf(-1)
		for _, c := range f.torso[j] {
			cp := f.comps[c]
			if s == 0 {
				r = math.Max(r, float64(cp.maxI)-f.xb)
			} else {
				r = math.Max(r, f.xb-float64(cp.minI))
			}
		}
		return r
	}
	start := min(f.crotchJ+f.frac(0.10), f.topJ)
	jump := 0.025 * float64(f.j1-f.j0+1)
	for s := range 2 {
		f.armpitJ[s] = -1
		for j := start + 1; j <= f.topJ; j++ {
			if reach(j, s)-reach(j-1, s) > jump {
				f.armpitJ[s] = j
				break
			}
		}
	}
	// The torso's centre: the mean centroid of its layers between the crotch and the lower armpit.
	lowArm := f.topJ
	for s := range 2 {
		if f.armpitJ[s] >= 0 {
			lowArm = min(lowArm, f.armpitJ[s])
		}
	}
	var sum float64
	n := 0
	for j := f.crotchJ; j < lowArm; j++ {
		area, si := 0, 0
		for _, c := range f.torso[j] {
			area += f.comps[c].area
			si += f.comps[c].sumI
		}
		if area > 0 {
			sum += float64(si) / float64(area)
			n++
		}
	}
	f.cx = f.xb
	if n > 0 {
		f.cx = sum / float64(n)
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

// fitSpine places the crotch, armpits, hips, spine, chest, neck, head and head top.
func (f *fitter) fitSpine() {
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
	f.set("head", at(ny+float64(0.08*(ty-ny))), Detected)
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
	si, sk := 0, 0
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
		}
	}
	if n == 0 {
		return 0, 0, 0, 0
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
			for j := f.j0; j < f.j0+legLen/2; j++ {
				_, _, d0, n0 := f.legStats(j, s)
				_, _, d1, n1 := f.legStats(j+1, s)
				if n0 > 0 && n1 > 0 && float64(d0) <= 1.3*shin && float64(d1) <= 1.3*shin {
					ankleJ = j
					break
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

// fitArm finds side s's hand at the body voxel beside the torso, below the neck and off the legs, farthest through the body from the core of the chest, follows the medial path from the chest to it, and places the shoulder where that path leaves the torso, the wrist where the arm thins past the forearm and the elbow at a clear bend, or 53% of the way to the wrist when the arm is nearly straight.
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
	// The core: the deepest torso voxel near the centre, 85% of the way from the crotch to the neck, at the height of the shoulders.
	jc := f.layerOf(f.y(float64(f.crotchJ)) + 0.85*(f.y(float64(f.neckJ))-f.y(float64(f.crotchJ))))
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
	if core >= 0 {
		path, depth = f.armPath(s, core)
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
	}
	arc := make([]float64, len(arm))
	for i := 1; i < len(arm); i++ {
		arc[i] = arc[i-1] + length(sub(arm[i], arm[i-1]))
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
	// The wrist: the first point between 60% and 85% of the arm where it thins to 70% of the greatest depth since 40%, where a hand flatter than its forearm begins; else 74% of the way, a human hand's share of the arm.
	wrist, wristSource, wristT := at(0.74), Estimated, 0.74
	deepest := 0.0
	for i := range arm {
		t := arc[i] / total
		if t > 0.85 {
			break
		}
		if t >= 0.4 {
			deepest = math.Max(deepest, armDepth[i])
		}
		if t >= 0.6 && armDepth[i] < 0.7*deepest {
			wrist, wristSource, wristT = arm[i], Detected, t
			break
		}
	}
	if wristSource == Estimated {
		f.warn(Estimated, fmt.Sprintf("the %s arm does not narrow at the wrist, so the wrist was placed 74%% of the way from the shoulder to the hand tip; set the wrist landmark to place it", [2]string{"left", "right"}[s]), "wrist"+suffix)
	}
	// The elbow: the point between shoulder and wrist farthest from the line joining them, when it lies more than a fifth of that length off it (a bend of about 45 degrees), else 53% of the way.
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
	elbow := at(0.53 * wristT)
	if ei >= 0 && dev > 0.2*cl {
		elbow = arm[ei]
	}
	f.set(names[0], shoulder, Detected)
	f.set(names[1], elbow, Detected)
	f.set(names[2], wrist, wristSource)
	f.set(names[3], arm[len(arm)-1], Detected)
	return nil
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

// armPath returns the medial path through the body from core to side s's hand tip, smoothed, with the body's depth in voxels along it, or nil when that side has no hand.
func (f *fitter) armPath(s, core int) ([][3]float64, []float64) {
	g := f.g
	geo := g.geodesic(f.body, []seed{{core, 0}}, nil, nil)
	tip := -1
	for v, on := range f.body {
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
	return f.medialPath(core, tip, func(d float64) float64 { return 1 + 6/float64(d*d) })
}

// medialPath returns the medial path through the body from voxel from to voxel to, the cheapest path when a step through a voxel costs stepCost of its depth in voxels (at least 1), which falls as the depth grows, smoothed, with the body's depth in voxels along it; it ends at to's own centre. It returns nil when the two are not connected.
func (f *fitter) medialPath(from, to int, stepCost func(depth float64) float64) ([][3]float64, []float64) {
	g := f.g
	cost := make([]float64, len(f.body))
	for v, on := range f.body {
		if on {
			cost[v] = stepCost(math.Max(f.dt[v], 1))
		}
	}
	pred := make([]int32, len(f.body))
	g.geodesic(f.body, []seed{{to, 0}}, cost, pred)
	var vox []int
	for v := from; v >= 0; v = int(pred[v]) {
		vox = append(vox, v)
		if v == to {
			break
		}
	}
	if len(vox) == 0 || vox[len(vox)-1] != to {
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

// regions returns the body region of every voxel: an arm's beside the torso below the neck and off the legs, as the hand is searched for, a leg's below the crotch, the torso's for the rest of the body and regionNone for solid off it.
func (f *fitter) regions() []int8 {
	g := f.g
	out := make([]int8, len(f.body))
	for v := range out {
		switch {
		case !f.body[v]:
			out[v] = regionNone
		case f.legSide[v] == 1:
			out[v] = regionLegL
		case f.legSide[v] == 2:
			out[v] = regionLegR
		default:
			i, j, _ := g.coords(v)
			out[v] = regionTorso
			if j < f.neckJ {
				for s := range 2 {
					if sign(s)*(float64(i)-f.cx) > f.hw[s] {
						out[v] = regionArmL + int8(s)
					}
				}
			}
		}
	}
	return out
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
