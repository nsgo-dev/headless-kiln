package autorig

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
)

// QuadrupedLandmarkNames are the landmarks Quadruped reports, in report order: the spine from the pelvis to the nose, the tail from its base to its tip, then each leg from the top down, .L and .R the animal's own left and right.
var QuadrupedLandmarkNames = []string{
	"pelvis", "spine", "chest", "neck", "head", "nose",
	"tailBase", "tail1", "tail2", "tailTip",
	"scapula.L", "shoulder.L", "elbow.L", "wrist.L", "frontPaw.L", "frontToe.L",
	"scapula.R", "shoulder.R", "elbow.R", "wrist.R", "frontPaw.R", "frontToe.R",
	"hip.L", "knee.L", "hock.L", "hindPaw.L", "hindToe.L",
	"hip.R", "knee.R", "hock.R", "hindPaw.R", "hindToe.R",
}

// QuadrupedBones names the bones Quadruped fits: a spine of hips, spine, chest, neck and head, a tail of three bones, front legs of shoulder blade, upper leg, lower leg, foot and toe, and hind legs of upper leg, lower leg, foot and toe. The names are NSGo Game's anim3d quadruped roles, and the tail is that profile's Tail chain, so anim3d.GuessProfileBoneMap maps every bone. kiln retarget maps humanoid roles only, so a humanoid clip retargets onto the spine alone.
var QuadrupedBones = []BoneSpec{
	{"Hips", "", "pelvis", "spine", regionTorso},
	{"Spine", "Hips", "spine", "chest", regionTorso},
	{"Chest", "Spine", "chest", "neck", regionTorso},
	{"Neck", "Chest", "neck", "head", regionTorso},
	{"Head", "Neck", "head", "nose", regionTorso},
	{"Tail1", "Hips", "tailBase", "tail1", regionTorso},
	{"Tail2", "Tail1", "tail1", "tail2", regionTorso},
	{"Tail3", "Tail2", "tail2", "tailTip", regionTorso},
	{"FrontLeftShoulder", "Chest", "scapula.L", "shoulder.L", regionTorso},
	{"FrontLeftUpperLeg", "FrontLeftShoulder", "shoulder.L", "elbow.L", regionArmL},
	{"FrontLeftLowerLeg", "FrontLeftUpperLeg", "elbow.L", "wrist.L", regionArmL},
	{"FrontLeftFoot", "FrontLeftLowerLeg", "wrist.L", "frontPaw.L", regionArmL},
	{"FrontLeftToe", "FrontLeftFoot", "frontPaw.L", "frontToe.L", regionArmL},
	{"FrontRightShoulder", "Chest", "scapula.R", "shoulder.R", regionTorso},
	{"FrontRightUpperLeg", "FrontRightShoulder", "shoulder.R", "elbow.R", regionArmR},
	{"FrontRightLowerLeg", "FrontRightUpperLeg", "elbow.R", "wrist.R", regionArmR},
	{"FrontRightFoot", "FrontRightLowerLeg", "wrist.R", "frontPaw.R", regionArmR},
	{"FrontRightToe", "FrontRightFoot", "frontPaw.R", "frontToe.R", regionArmR},
	{"HindLeftUpperLeg", "Hips", "hip.L", "knee.L", regionLegL},
	{"HindLeftLowerLeg", "HindLeftUpperLeg", "knee.L", "hock.L", regionLegL},
	{"HindLeftFoot", "HindLeftLowerLeg", "hock.L", "hindPaw.L", regionLegL},
	{"HindLeftToe", "HindLeftFoot", "hindPaw.L", "hindToe.L", regionLegL},
	{"HindRightUpperLeg", "Hips", "hip.R", "knee.R", regionLegR},
	{"HindRightLowerLeg", "HindRightUpperLeg", "knee.R", "hock.R", regionLegR},
	{"HindRightFoot", "HindRightLowerLeg", "hock.R", "hindPaw.R", regionLegR},
	{"HindRightToe", "HindRightFoot", "hindPaw.R", "hindToe.R", regionLegR},
}

// The legs of a quadruped, in the order quadFitter indexes them; legSide holds a leg's index plus one.
const (
	legFrontLeft = iota
	legFrontRight
	legHindLeft
	legHindRight
)

var legWords = [4]string{"front left", "front right", "hind left", "hind right"}

// quadFitter finds the landmarks of a quadruped standing on four legs along +Y, its head toward +Z.
type quadFitter struct {
	*fitter
	// legTop is the layer where each leg joins the body, found reports the legs whose feet stand on the ground.
	legTop [4]int
	found  [4]bool
	// midX is the x of the spine at the chest, in metres.
	midX float64
	// wings reports a pair of wings, and wing the voxels findWings gave the left (1) and the right one (2).
	wings bool
	wing  []int8
}

func (q *quadFitter) fit() error {
	q.findLegs()
	q.findWings()
	if err := q.fitSpine(); err != nil {
		return err
	}
	for l := range 4 {
		if err := q.fitLeg(l); err != nil {
			return err
		}
	}
	q.placeWings()
	q.checkPairs()
	q.checkFacing()
	return nil
}

// findLegs splits the body's components just above the ground into four feet, by the side of the body's centre they stand on and whether they stand in front of or behind the middle of all feet, follows each foot up through the components that overlap it in the layer below, as fitLegs follows a humanoid's legs, until it meets the body, another leg or the belly, and marks the voxels below that layer as the leg's.
func (q *quadFitter) findLegs() {
	f := q.fitter
	jb := min(f.j0+f.frac(0.02), f.j1)
	minK, maxK := math.Inf(1), math.Inf(-1)
	for _, c := range f.layerComps[jb] {
		ck := float64(f.comps[c].sumK) / float64(f.comps[c].area)
		minK, maxK = math.Min(minK, ck), math.Max(maxK, ck)
	}
	zMid := (minK + maxK) / 2
	var cur [4][]int
	for _, c := range f.layerComps[jb] {
		cp := f.comps[c]
		l := legFrontLeft
		if float64(cp.sumK)/float64(cp.area) < zMid {
			l = legHindLeft
		}
		if float64(cp.sumI)/float64(cp.area) < f.xb {
			l++
		}
		cur[l] = append(cur[l], c)
	}
	legs := map[int][4][]int{jb: cur}
	var active [4]bool
	for l := range 4 {
		active[l] = len(cur[l]) > 0
		q.legTop[l] = -1
	}
	shares := func(a, b []int) bool {
		for _, c := range a {
			for _, d := range b {
				if c == d {
					return true
				}
			}
		}
		return false
	}
	// joined is the layer in which each leg last took in a component that is no leg's, which hangs from the body lower than any leg has reached, and limb is the leg's cross-section just below it: its area, summed depth and back edge. A joint that brings in little over the next few layers is a tuft, a claw or a tail and is forgotten, so a thigh is never held against a hock.
	near := f.frac(0.03)
	type section struct{ area, sumK, minK int }
	var limb [4]section
	var joined [4]int
	measure := func(comps []int) section {
		out := section{minK: f.g.nz}
		for _, c := range comps {
			out.area += f.comps[c].area
			out.sumK += f.comps[c].sumK
			out.minK = min(out.minK, f.comps[c].minK)
		}
		return out
	}
	// belly reports that leg l, whose components in layer j-1 are from and in layer j to, has grown into the belly or the rump: what it has taken in is larger than the leg itself, and, for a hind leg, lies no farther back than the leg's back edge, which leaves out a tail that rests against it. No belly hangs within a tenth of the body's height of the ground, where a foot's own parts join it.
	belly := func(j, l int, from, to []int) bool {
		if j < f.j0+f.frac(0.1) {
			return false
		}
		if joined[l] == 0 || j-joined[l] > near {
			joined[l] = 0
			if !slices.ContainsFunc(f.overlapping(j-1, j, to), func(c int) bool { return !slices.Contains(from, c) }) {
				return false
			}
			joined[l], limb[l] = j, measure(from)
		}
		in := measure(to)
		area := in.area - limb[l].area
		return area > limb[l].area && (l < legHindLeft || in.sumK-limb[l].sumK >= limb[l].minK*area)
	}
	// topOf is the layer leg l, which met the body in layer j, ends at: the first one just below j in which what it took in already made it more than a quarter larger, so the leg's top is its own and not the belly's.
	topOf := func(j, l int) int {
		top := j
		for joined[l] > 0 && top > max(joined[l], j-near) && 4*measure(legs[top-1][l]).area > 5*limb[l].area {
			top--
		}
		return top
	}
	// body holds the components, in the layer being tracked, of the legs that have met the body, carried up as the legs are.
	var body []int
	top := f.layerOf(f.y(float64(f.j0)) + 0.8*f.height())
	for j := jb + 1; j <= top; j++ {
		body = f.overlapping(j, j-1, body)
		var next [4][]int
		for l := range 4 {
			if active[l] {
				next[l] = f.overlapping(j, j-1, cur[l])
			}
		}
		var met [4]bool
		for l := range 4 {
			if !active[l] {
				continue
			}
			met[l] = len(next[l]) == 0 || shares(next[l], body) || belly(j, l, cur[l], next[l])
			for o := range 4 {
				if o != l && active[o] && shares(next[l], next[o]) {
					met[l] = true
				}
			}
		}
		still := false
		for l := range 4 {
			switch {
			case met[l]:
				active[l] = false
				q.legTop[l] = topOf(j, l)
				body = append(body, next[l]...)
			case active[l]:
				cur[l] = next[l]
				still = true
			}
		}
		legs[j] = cur
		if !still {
			break
		}
	}
	for l := range 4 {
		if active[l] {
			q.legTop[l] = top
		}
	}
	for j := jb - 1; j >= f.j0; j-- {
		up := legs[j+1]
		var down [4][]int
		for l := range 4 {
			down[l] = f.overlapping(j, j+1, up[l])
		}
		legs[j] = down
	}
	f.legSide = make([]int8, len(f.body))
	g := f.g
	for l := range 4 {
		q.found[l] = q.legTop[l] > jb
		if !q.found[l] {
			continue
		}
		for j := f.j0; j < q.legTop[l]; j++ {
			in := map[int32]bool{}
			for _, c := range legs[j][l] {
				in[int32(c)] = true
			}
			for k := range g.nz {
				for i := range g.nx {
					if v := g.idx(i, j, k); f.body[v] && f.legSide[v] == 0 && in[f.lab[v]] {
						f.legSide[v] = int8(l + 1)
					}
				}
			}
		}
	}
}

// legTopCentre is the centroid of leg l's voxels in the layer below where it meets the body, in metres.
func (q *quadFitter) legTopCentre(l int) ([3]float64, bool) {
	if !q.found[l] {
		return [3]float64{}, false
	}
	j := q.legTop[l] - 1
	ci, ck, _, n := q.legStats(j, l)
	if n == 0 {
		return [3]float64{}, false
	}
	return [3]float64{q.x(ci), q.y(float64(j)), q.z(ck)}, true
}

// fitSpine finds the nose at the front of the body off the legs and the tail tip at the body's farthest point behind its core through the inside, follows the medial path between them, and places along it the pelvis over the hind legs, the spine and the chest 40% and 80% of the way from there to the withers over the front legs, the neck where the path from the withers on thins to 70% of the torso's depth, the head at the narrowest point between the neck and the skull, and the tail's base where the path behind the pelvis thins to half the torso's depth, with its other joints evenly along it.
func (q *quadFitter) fitSpine() error {
	f := q.fitter
	g := f.g
	core := -1
	for v, on := range f.body {
		if on && f.legSide[v] == 0 && (core < 0 || f.dt[v] > f.dt[core]) {
			core = v
		}
	}
	if core < 0 {
		return errors.New("autorig: the quadruped has no body above its legs; set the pelvis, chest and nose landmarks")
	}
	_, _, coreK := g.coords(core)
	geo := g.geodesic(f.body, []seed{{core, 0}}, nil, nil)
	nose, tail, noseK := -1, -1, -1
	for v, on := range f.body {
		if !on || f.legSide[v] != 0 || math.IsInf(geo[v], 1) {
			continue
		}
		_, _, k := g.coords(v)
		if k > coreK && (k > noseK || (k == noseK && geo[v] > geo[nose])) {
			nose, noseK = v, k
		}
		if k < coreK && (tail < 0 || geo[v] > geo[tail]) {
			tail = v
		}
	}
	var path [][3]float64
	var depth []float64
	if nose >= 0 && tail >= 0 {
		// A step costs the cube of how many times shallower its voxel is than the core, which keeps the path on the spine through a torso far thicker than the limbs that the arm's path cost is tuned for.
		deepest := f.dt[core]
		path, depth = f.medialPath(tail, nose, func(d float64) float64 { r := deepest / d; return float64(r*r) * r })
	}
	if len(path) < 8 {
		return errors.New("autorig: found no body running front to back between the legs; check the mesh faces +Z with its legs along -Y, or set the spine and tail landmarks")
	}
	arc := make([]float64, len(path))
	for i := 1; i < len(path); i++ {
		arc[i] = arc[i-1] + length(sub(path[i], path[i-1]))
	}
	// at is the point of the path at arc length s.
	at := func(s float64) [3]float64 {
		for i := 1; i < len(arc); i++ {
			if arc[i] >= s {
				if seg := arc[i] - arc[i-1]; seg > 0 {
					return lerp(path[i-1], path[i], (s-arc[i-1])/seg)
				}
				return path[i]
			}
		}
		return path[len(path)-1]
	}
	last := len(path) - 1
	total := arc[last]
	// The last point of the path, from the nose back, no farther forward than z.
	over := func(z float64) int {
		for i := last; i >= 0; i-- {
			if path[i][2] <= z {
				return i
			}
		}
		return 0
	}
	zOf := func(a, b int) (float64, bool) {
		pa, oka := q.legTopCentre(a)
		pb, okb := q.legTopCentre(b)
		switch {
		case oka && okb:
			return (pa[2] + pb[2]) / 2, true
		case oka:
			return pa[2], true
		case okb:
			return pb[2], true
		}
		return 0, false
	}
	pelvis, chest := -1, -1
	if hz, ok := zOf(legHindLeft, legHindRight); ok {
		pelvis = over(hz)
	}
	if fz, ok := zOf(legFrontLeft, legFrontRight); ok {
		chest = over(fz)
	}
	if pelvis < 0 || chest < 0 || chest-pelvis < 3 {
		pelvis, chest = over(at(0.3 * total)[2]), over(at(0.65 * total)[2])
		f.warn(Estimated, "the legs do not stand apart front and back, so the pelvis and chest were placed at 30% and 65% of the way from the tail tip to the nose; set the pelvis and chest landmarks to place them", "pelvis", "chest")
	}
	q.midX = path[chest][0]
	f.set("pelvis", path[pelvis], Detected)
	f.set("spine", at(arc[pelvis]+0.4*(arc[chest]-arc[pelvis])), Detected)
	f.set("chest", at(arc[pelvis]+0.8*(arc[chest]-arc[pelvis])), Detected)

	// The torso's depth: the deepest point between the pelvis and the chest.
	torso := 0.0
	for i := pelvis; i <= chest; i++ {
		torso = math.Max(torso, depth[i])
	}
	neck := -1
	for i := chest; i < last-2; i++ {
		if depth[i] < 0.7*torso {
			neck = i
			break
		}
	}
	neckSource := Detected
	if neck < 0 {
		neck = chest + int(0.3*float64(last-chest))
		neckSource = Estimated
		f.warn(Estimated, "the neck is not narrower than the chest, so it was placed 30% of the way from the chest to the nose; set the neck landmark to place it", "neck")
	}
	f.set("neck", path[neck], neckSource)
	// The head: the narrowest point between the neck and the deepest point of the skull, the last 40% of the way to the nose; of a neck that keeps its width, the point nearest the skull.
	skull := -1
	for i := last - 1; i > neck && arc[i] >= arc[neck]+0.6*(total-arc[neck]); i-- {
		if skull < 0 || depth[i] > depth[skull] {
			skull = i
		}
	}
	head, narrowest := -1, math.Inf(1)
	for i := neck + 1; i < skull; i++ {
		narrowest = math.Min(narrowest, depth[i])
	}
	for i := skull - 1; i > neck; i-- {
		if depth[i] <= 1.1*narrowest {
			head = i
			break
		}
	}
	if skull < 0 || head < 0 || skull-neck < 3 {
		f.set("head", at(arc[neck]+0.65*(total-arc[neck])), Estimated)
		f.warn(Estimated, "the head is not set off from the neck, so it was placed 65% of the way from the neck to the nose; set the head landmark to place it", "head")
	} else {
		f.set("head", path[head], Detected)
	}
	f.set("nose", path[last], Detected)

	base := -1
	for i := pelvis - 1; i > 1; i-- {
		if depth[i] < 0.5*torso {
			base = i
			break
		}
	}
	tailSource := Detected
	if base < 0 || arc[base] < 4*g.h {
		base = over(at(arc[pelvis] / 2)[2])
		tailSource = Estimated
		f.warn(Estimated, "the body does not thin into a tail behind the pelvis, so the tail was placed between the pelvis and the back of the body; set the tail landmarks to place it", "tailBase", "tail1", "tail2", "tailTip")
	}
	f.set("tailBase", path[base], tailSource)
	f.set("tail1", at(arc[base]*2/3), tailSource)
	f.set("tail2", at(arc[base]/3), tailSource)
	f.set("tailTip", path[0], tailSource)
	return nil
}

// fitLeg places leg l's joints. The top joint, the shoulder or the hip, sits inside the body over the leg's centroid where it meets the body, 30% (shoulder) or 40% (hip) of the way up from there to the back, and a front leg's shoulder blade above and behind it, 85% of the way up. Below it the joints follow the leg's centroid at shares of the top joint's height above the ground: the elbow at 58%, the wrist at 27%, the knee at 62% and the hock at 30%, and the paw at 7%; the toe is at the front of the foot.
func (q *quadFitter) fitLeg(l int) error {
	f := q.fitter
	g := f.g
	front := l < legHindLeft
	suffix := sideName(l % 2)
	names := []string{"hip", "knee", "hock", "hindPaw", "hindToe"}
	shares := [3]float64{0.62, 0.30, 0.07}
	if front {
		names = []string{"scapula", "shoulder", "elbow", "wrist", "frontPaw", "frontToe"}
		shares = [3]float64{0.58, 0.27, 0.07}
	}
	for i := range names {
		names[i] += suffix
	}
	if !q.found[l] {
		for _, n := range names {
			if _, ok := f.over[n]; !ok {
				return fmt.Errorf("autorig: found no %s leg standing on the ground; set the landmarks %s", legWords[l], strings.Join(names, ", "))
			}
		}
		for _, n := range names {
			f.set(n, [3]float64{}, Override)
		}
		return nil
	}
	at := func(j int) ([3]float64, bool) {
		ci, ck, _, n := f.legStats(j, l)
		if n == 0 {
			return [3]float64{}, false
		}
		return [3]float64{f.x(ci), f.y(float64(j)), f.z(ck)}, true
	}
	topJ := q.legTop[l] - 1
	top, _ := q.legTopCentre(l)
	groundJ := f.j0
	for groundJ < topJ {
		if _, _, _, n := f.legStats(groundJ, l); n > 0 {
			break
		}
		groundJ++
	}
	ground := f.y(float64(groundJ)) - g.h/2
	// The back: the highest body voxel over the leg's top.
	ti, _, tk := g.cell(top)
	backJ := topJ
	for j := f.j1; j > topJ; j-- {
		if f.body[g.idx(ti, j, tk)] {
			backJ = j
			break
		}
	}
	belly, back := f.y(float64(topJ))+g.h/2, f.y(float64(backJ))
	joint := top
	if front {
		joint[1] = belly + 0.3*(back-belly)
		f.set(names[0], [3]float64{q.midX + 0.6*(top[0]-q.midX), belly + 0.85*(back-belly), top[2] - 0.25*(back-belly)}, Detected)
		f.set(names[1], joint, Detected)
		names = names[1:]
	} else {
		joint[1] = belly + 0.4*(back-belly)
		f.set(names[0], joint, Detected)
	}
	legLen := joint[1] - ground
	var paw [3]float64
	for i, s := range shares {
		y := ground + s*legLen
		p, ok := at(min(f.layerOf(y), topJ))
		if !ok {
			p = top
		}
		p[1] = y
		f.set(names[1+i], p, Detected)
		paw = p
	}
	// The toe: the centroid of the foot's foremost voxels below the paw.
	pawJ := f.layerOf(paw[1])
	bk, si, sj, n := -1, 0, 0, 0
	for j := groundJ; j <= pawJ; j++ {
		for k := range g.nz {
			for i := range g.nx {
				v := g.idx(i, j, k)
				if f.legSide[v] != int8(l+1) || k < bk {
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
	toe := add(paw, [3]float64{0, -0.5 * (paw[1] - ground), 0.1 * legLen})
	if n > 0 {
		toe = [3]float64{f.x(float64(si) / float64(n)), f.y(float64(sj) / float64(n)), f.z(float64(bk))}
	}
	f.set(names[len(names)-1], toe, Detected)
	return nil
}

// checkPairs warns when the two hips or the two shoulders lie at different heights or distances from the spine, by more than two voxels and 5% of the body's height: the legs stand unevenly, or one was followed too far into the body.
func (q *quadFitter) checkPairs() {
	limit := math.Max(2*q.g.h, 0.05*q.height())
	for i, name := range []string{"shoulder", "hip"} {
		l, r := q.lm[name+".L"], q.lm[name+".R"]
		if !q.found[2*i] || !q.found[2*i+1] || l.Source == Override || r.Source == Override {
			continue
		}
		up := math.Abs(l.Pos[1] - r.Pos[1])
		out := math.Abs(math.Abs(l.Pos[0]-q.midX) - math.Abs(r.Pos[0]-q.midX))
		if up > limit || out > limit {
			q.warn(Estimated, fmt.Sprintf("the left and right %ss do not mirror each other: they differ by %.3g m in height and %.3g m in distance from the spine; check them, and set their landmarks or change -voxels if they are wrong", name, up, out), name+".L", name+".R")
		}
	}
}

// checkFacing warns when the paws reach backward, the sign of a mesh facing -Z.
func (q *quadFitter) checkFacing() {
	var reach float64
	for l := range 4 {
		if !q.found[l] {
			continue
		}
		paw, toe := "hindPaw", "hindToe"
		if l < legHindLeft {
			paw, toe = "frontPaw", "frontToe"
		}
		s := sideName(l % 2)
		reach += q.lm[toe+s].Pos[2] - q.lm[paw+s].Pos[2]
	}
	if reach < -0.02*q.height() {
		q.warn("orientation", "the paws reach toward -Z, so the mesh seems to face -Z rather than +Z; give its facing axis")
	}
}

// regions returns the body region of every voxel: a wing's its own, a front leg's as an arm's and a hind leg's as a leg's below where each meets the body, the torso's for the rest of the body, tail and head included, and regionNone for solid off it.
func (q *quadFitter) regions() []int8 {
	f := q.fitter
	out := make([]int8, len(f.body))
	for v := range out {
		switch {
		case q.wing != nil && q.wing[v] > 0:
			out[v] = regionLimb + q.wing[v] - 1
		case !f.body[v]:
			out[v] = regionNone
		case f.legSide[v] > 0:
			out[v] = [4]int8{regionArmL, regionArmR, regionLegL, regionLegR}[f.legSide[v]-1]
		default:
			out[v] = regionTorso
		}
	}
	return out
}
