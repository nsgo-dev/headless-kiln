package autorig

import (
	"cmp"
	"math"
	"slices"
	"strings"
)

const (
	// touchReach is how close, as a share of the height, a piece comes to what it lies on.
	touchReach = 0.012
	// farShare is the share of a piece that must hang clear of the body for it to be a garment, which hangs from the trunk as a whole, not something that lies on a surface and follows it.
	farShare = 0.35
)

// assign gives every solid the bones it may follow. A solid the bones run through follows those that do: a boot the foot, and the shin when it goes far enough up it, a hand the hand alone, a tunic the trunk and the arms in its sleeves but never the legs under its hem. A garment that only hangs round the body follows the trunk. What lies on another solid gets no bones here and takes the weights of the surface under it (see ride).
func (d *dressed) assign(held []int) {
	nb := len(d.bones)
	d.allow, d.garment = make([][]bool, len(d.pieces)), make([]bool, len(d.pieces))
	has := func(set []bool, name string) bool { b, ok := d.bone[name]; return ok && set[b] }
	for i := range d.pieces {
		set := make([]bool, nb)
		if held[i] >= 0 {
			set[held[i]] = true
			d.allow[i] = set
			continue
		}
		any := false
		for b, o := range d.own {
			if o == i {
				set[b], any = true, true
			}
		}
		if !any || d.kind[i] == partUnknown && d.onlyNeck(set) && d.head >= 0 && d.head != i {
			// A neck of its own, or a beard before one, lies on the head and the body as what is worn there does.
			continue
		}
		for b, bn := range d.bones {
			leg := strings.Contains(bn.Name, "Leg") || strings.Contains(bn.Name, "Foot")
			if leg && d.legRound[i] {
				// The layers of a skirt rest on the thighs.
				set[b] = d.clothed && strings.Contains(bn.Name, "UpperLeg")
				continue
			}
			beside := bn.Parent >= 0 && set[bn.Parent] || slices.ContainsFunc(d.children[b], func(c int) bool { return set[c] })
			if !set[b] && beside && d.share[i][b] >= 0.35 {
				set[b] = true
			}
		}
		for s := range 2 {
			side := sidePrefix(s)
			upper, lower, hand := d.bone[side+"UpperArm"], d.bone[side+"LowerArm"], d.bone[side+"Hand"]
			if set[hand] && !set[upper] && d.share[i][lower] < 0.6 {
				// A glove or a bare hand turns whole.
				set[lower] = false
			}
			if set[upper] && has(set, "Chest") {
				set[d.bone[side+"Shoulder"]] = true
			}
			thigh, shin, foot := d.bone[side+"UpperLeg"], d.bone[side+"LowerLeg"], d.bone[side+"Foot"]
			if set[foot] && set[shin] && !set[thigh] {
				if width, instep := d.boot(&d.pieces[i]); d.pieces[i].Max[1]-instep < shortShaft*width {
					set[shin] = false
				}
			}
		}
		if set[d.bone["LeftUpperLeg"]] && set[d.bone["RightUpperLeg"]] || d.legRound[i] || has(set, "Spine") && d.pieces[i].Min[1] < d.bones[d.bone["Hips"]].Head[1] {
			set[d.bone["Hips"]] = true
		}
		// What lies between two of its bones is its own too.
		for b := range d.bones {
			if !set[b] {
				continue
			}
			up := d.bones[b].Parent
			for up >= 0 && !set[up] {
				up = d.bones[up].Parent
			}
			if up >= 0 {
				for q := d.bones[b].Parent; q != up; q = d.bones[q].Parent {
					set[q] = true
				}
			}
		}
		d.allow[i] = set
	}
	d.assignHead()
	core := func(i int) bool { return d.allow[i] != nil }
	was := make([]bool, len(d.pieces))
	for i := range was {
		was[i] = core(i)
	}
	for i := range d.pieces {
		if was[i] {
			continue
		}
		p := &d.pieces[i]
		switch d.kind[i] {
		case partSkirt, partCape, partHood:
			// A speck of it floats with what it is next to.
			if d.across(i) < 0.08*d.height {
				continue
			}
		case partUnknown, partTorso, partArm, partLegs:
			if p.Max[1]-p.Min[1] < 0.12*d.height {
				continue
			}
		default:
			continue
		}
		waist := d.hangsFromWaist(i)
		named := d.kind[i] == partSkirt || d.kind[i] == partCape || d.kind[i] == partHood
		if !named && !waist && !d.legRound[i] && !d.roundTrunk(i) && !d.downTheBack(i) {
			continue
		}
		near := touchReach * d.height
		if d.kind[i] == partTorso && p.Min[1] > d.bones[d.bone["LeftUpperLeg"]].Head[1]-0.04*d.height {
			// A waistcoat or a short jacket is thick and has room under it, and moves with the trunk all the same.
			near *= 3
		}
		far, n := 0, 0
		for k := 0; k < len(p.verts); k += max(1, len(p.verts)/200) {
			n++
			if f, ok := d.surf.nearest(d.pos[p.verts[k]], near, func(q int) bool { return was[q] }); !ok || f.dist > near {
				far++
			}
		}
		if float64(far) < farShare*float64(n) && !(d.clothed && d.legRound[i]) {
			continue
		}
		skirt := d.kind[i] == partSkirt || waist
		set := make([]bool, nb)
		for _, name := range []string{"Hips", "Spine", "Chest", "Neck", "LeftShoulder", "RightShoulder"} {
			if !skirt || name == "Hips" || name == "Spine" {
				set[d.bone[name]] = true
			}
		}
		if top := d.bones[d.bone["Head"]]; !skirt && p.Max[1] > top.Head[1]+0.3*(top.Tail[1]-top.Head[1]) {
			// A hood is up over the head.
			set[d.bone["Head"]] = true
		}
		d.allow[i], d.garment[i] = set, true
	}
}

// roundTrunk reports whether piece i goes most of the way round the trunk, as a robe, a poncho or a cape does.
func (d *dressed) roundTrunk(i int) bool {
	p := &d.pieces[i]
	if p.Max[1]-p.Min[1] < 0.2*d.height {
		return false
	}
	low, high := d.bones[d.bone["Hips"]].Head, d.bones[d.bone["Neck"]].Head
	const steps, rays = 5, 12
	n, round := 0, 0
	for k := range steps {
		q := lerp(low, high, float64(k)/(steps-1))
		if q[1] < p.Min[1] || q[1] > p.Max[1] {
			continue
		}
		n++
		hit := 0
		for r := range rays {
			s, c := math.Sincos(2 * math.Pi * (float64(r) + 0.37) / rays)
			if !math.IsInf(d.hits(p, q, [3]float64{s, 0, c}), 1) {
				hit++
			}
		}
		if 12*hit >= 7*rays {
			round++
		}
	}
	return n >= 3 && 2*round >= n
}

// downTheBack reports a sheet that hangs from the shoulders or higher to below the hips across the middle, as a cape open in front does.
func (d *dressed) downTheBack(i int) bool {
	p := &d.pieces[i]
	return p.Max[1] > d.bones[d.bone["Chest"]].Head[1] && p.Min[1] < d.bones[d.bone["LeftUpperLeg"]].Head[1] && p.Min[0] < d.mid-0.05*d.height && p.Max[0] > d.mid+0.05*d.height
}

// hangsFromWaist reports a panel that hangs from the waist well past the hips, as one of a skirt's does.
func (d *dressed) hangsFromWaist(i int) bool {
	p := &d.pieces[i]
	hip := d.bones[d.bone["LeftUpperLeg"]].Head[1]
	return p.Max[1] > hip && p.Center[1] < d.bones[d.bone["Chest"]].Head[1] && p.Min[1] < hip-0.12*d.height && !d.stick(i)
}

// stick reports a long thin piece, such as a scabbard: one with little surface for how long it is.
func (d *dressed) stick(i int) bool {
	area := 0.0
	for _, t := range d.pieces[i].tris {
		a, b, c := d.pos[t[0]], d.pos[t[1]], d.pos[t[2]]
		area += length(cross(sub(b, a), sub(c, a))) / 2
	}
	l := d.across(i)
	return area < 0.35*l*l
}

// trunkOf reports whether set holds a bone of the trunk below the neck.
func (d *dressed) trunkOf(set []bool) bool {
	return set != nil && (set[d.bone["Hips"]] || set[d.bone["Spine"]] || set[d.bone["Chest"]])
}

// assignHead gives the head what is fixed to it by name: the face, the hair, a hat. Hair that hangs far down the back stays loose, and what a name puts on the head but lies nowhere near it does not follow it.
func (d *dressed) assignHead() {
	hb := d.bones[d.bone["Head"]]
	long := hb.Tail[1] - hb.Head[1]
	head := d.own[d.bone["Head"]]
	for i := range d.pieces {
		if d.kind[i] != partHead || d.allow[i] != nil && !d.trunkFree(d.allow[i]) {
			continue
		}
		p := &d.pieces[i]
		if p.Max[1] < hb.Head[1] {
			continue
		}
		if head >= 0 && head != i {
			near := false
			for k := 0; k < len(p.verts) && !near; k += max(1, len(p.verts)/64) {
				_, near = d.surf.nearest(d.pos[p.verts[k]], 0.06*d.height, func(q int) bool { return q == head })
			}
			if !near {
				continue
			}
		}
		set := make([]bool, len(d.bones))
		set[d.bone["Head"]] = true
		if p.Min[1] < d.bones[d.bone["Chest"]].Head[1] && p.Min[1] < hb.Head[1]-0.8*long && !d.cover[i] {
			for _, n := range []string{"Neck", "Chest", "Spine"} {
				set[d.bone[n]] = true
			}
		} else if i == head && d.share[i][d.bone["Neck"]] >= 0.35 {
			set[d.bone["Neck"]] = true
		}
		d.allow[i] = set
	}
}

// onlyNeck reports whether set holds the neck and nothing else.
func (d *dressed) onlyNeck(set []bool) bool {
	return set[d.bone["Neck"]] && !slices.ContainsFunc(d.bones, func(b Bone) bool { return b.Name != "Neck" && set[d.bone[b.Name]] })
}

// trunkFree reports whether set holds nothing but the head and the neck.
func (d *dressed) trunkFree(set []bool) bool {
	for b, on := range set {
		if n := d.bones[b].Name; on && n != "Head" && n != "Neck" {
			return false
		}
	}
	return true
}

// may reports whether piece i may follow bone b, one of bones, which beyond the skeleton's own has the chains hung on it: a skirt's only move what goes round the legs, the hair's only what is loose on the head.
func (d *dressed) may(bones []Bone, i int, b int) bool {
	set := d.allow[i]
	if b < len(set) {
		return set[b] || d.clothed && d.legRound[i] && strings.HasSuffix(bones[b].Name, "UpperLeg")
	}
	if strings.HasPrefix(bones[b].Name, "Skirt") {
		return d.legRound[i] || d.garment[i]
	}
	return set[d.bone["Head"]]
}

// adopt leaves what swings on chains, the hair and the skirt found by the cross-sections, to them.
func (d *dressed) adopt(bones []Bone, infl []Influence) {
	order := make([]int, len(d.pieces))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(boxVolume(&d.pieces[b]), boxVolume(&d.pieces[a])) })
	swings := make([]bool, len(d.pieces))
	for _, i := range order {
		if d.allow[i] != nil {
			continue
		}
		if p := &d.pieces[i]; !d.lames(i) && (d.worn(i) && d.kind[i] != partHead && d.kind[i] != partCape || p.Max[1]-p.Min[1] < 0.12*d.height) {
			continue
		}
		hair, skirt := 0, 0
		vs := d.pieces[i].Vertices
		for _, v := range vs {
			for k, x := range infl[v].Weights {
				if b := int(infl[v].Joints[k]); x >= 0.3 && b >= len(d.bones) {
					if strings.HasPrefix(bones[b].Name, "Skirt") {
						skirt++
					} else {
						hair++
					}
				}
			}
		}
		on := []string{"Head"}
		if skirt > hair {
			on = []string{"Hips", "Spine"}
		}
		if 5*(hair+skirt) < len(vs) || skirt > hair && d.hangsFromArm(i) {
			continue
		}
		if h := d.host(i, touchReach*d.height, swings); h >= 0 && boxVolume(&d.pieces[i]) < 0.25*boxVolume(&d.pieces[h]) {
			// A tassel or a trim swings as the cloth it is sewn to.
			continue
		}
		swings[i] = true
		d.allow[i] = make([]bool, len(d.bones))
		for _, n := range on {
			d.allow[i][d.bone[n]] = true
		}
		d.garment[i] = skirt > hair
	}
}

// lames reports whether piece i is armour or a belt that goes round the hips and down before the thighs, as the lower lames of a fauld do: it gives way to them as a skirt does.
func (d *dressed) lames(i int) bool {
	p := &d.pieces[i]
	hip := d.bones[d.bone["LeftUpperLeg"]].Head[1]
	return (d.kind[i] == partBelt || d.kind[i] == partPlate) && d.legRound[i] && p.Min[1] < hip-0.02*d.height && d.roundHips(i, (p.Min[1]+p.Max[1])/2)
}

// hangsFromArm reports whether the top of piece i lies nearer an arm than the trunk or a thigh: a wide sleeve beside the hips hangs in the cross-sections where a skirt would.
func (d *dressed) hangsFromArm(i int) bool {
	p := &d.pieces[i]
	arm, all := 0, 0
	for _, w := range p.verts {
		q := d.pos[w]
		if q[1] < p.Max[1]-0.2*(p.Max[1]-p.Min[1]) {
			continue
		}
		best, near := 0, math.Inf(1)
		for b, bn := range d.bones {
			if e := segmentDist(q, bn.Head, bn.Tail); e < near {
				best, near = b, e
			}
		}
		if all++; strings.HasSuffix(d.bones[best].Name, "Arm") || strings.HasSuffix(d.bones[best].Name, "Hand") {
			arm++
		}
	}
	return 2*arm > all
}

// restrict moves what a vertex weighs on bones its piece does not follow to the nearest along the skeleton that it does.
func (d *dressed) restrict(bones []Bone, infl []Influence) {
	d.adopt(bones, infl)
	dist := boneDist(bones)
	// to is, for each piece's set of bones, where every bone's weight goes.
	for i := range d.pieces {
		if d.allow[i] == nil {
			continue
		}
		to := make([]int, len(bones))
		for b := range bones {
			to[b] = -1
			for c := range bones {
				if d.may(bones, i, c) && c < len(d.bones) && (to[b] < 0 || dist[b][c] < dist[b][to[b]]) {
					to[b] = c
				}
			}
			if d.may(bones, i, b) {
				to[b] = b
			}
		}
		chained := false
		if d.garment[i] {
			for _, v := range d.pieces[i].Vertices {
				for k, x := range infl[v].Weights {
					chained = chained || x > 0 && int(infl[v].Joints[k]) >= len(d.bones)
				}
			}
		}
		for _, v := range d.pieces[i].Vertices {
			if d.garment[i] && !chained {
				if d.clothed && d.legRound[i] {
					continue
				}
				infl[v] = d.hang(i, d.pos[d.weld[v]])
				continue
			}
			in, moved := infl[v], false
			for k, x := range in.Weights {
				moved = moved || x > 0 && to[in.Joints[k]] != int(in.Joints[k])
			}
			if !moved {
				continue
			}
			w := weights{}
			for k, x := range in.Weights {
				if x > 0 {
					w[uint16(to[in.Joints[k]])] += float64(x)
				}
			}
			infl[v] = w.influence()
		}
	}
}

// boneName is the name of bone j of the body, empty for a chain's.
func (d *dressed) boneName(j int) string {
	if j < len(d.bones) {
		return d.bones[j].Name
	}
	return ""
}

// underPlates holds what lies inside a solid plate on the trunk, as the cloth under a cuirass, to the bone the plate is on, the more the deeper: a raised arm would pull it out through the plate.
func (d *dressed) underPlates(infl []Influence) {
	for i := range d.pieces {
		p := &d.pieces[i]
		if d.on[i] < 0 || d.kind[i] != partPlate && d.kind[i] != partUnknown || d.across(i) < 0.2*d.height {
			continue
		}
		first := infl[p.Vertices[0]]
		b := first.Joints[0]
		if name := d.boneName(int(b)); name != "Chest" && name != "Spine" || first.Weights[0] < 0.999 || slices.ContainsFunc(p.Vertices, func(v int32) bool { return infl[v] != first }) {
			continue
		}
		for v, q := range d.of {
			if q < 0 || d.allow[q] == nil || !d.allow[q][b] {
				continue
			}
			arm := 0.0
			for k, j := range infl[v].Joints {
				if d.armBone(int(j)) {
					arm += float64(infl[v].Weights[k])
				}
			}
			at := d.pos[d.weld[v]]
			if arm == 0 || at[0] < p.Min[0] || at[0] > p.Max[0] || at[1] < p.Min[1] || at[1] > p.Max[1] || at[2] < p.Min[2] || at[2] > p.Max[2] || !d.surf.inside(i, at) {
				continue
			}
			deep := 0.0
			if f, ok := d.surf.nearest(at, 0.05*d.height, func(q int) bool { return q == i }); ok {
				deep = smoothstep(0, 0.03*d.height, f.dist)
			} else {
				deep = 1
			}
			w := weights{}
			for k, j := range infl[v].Joints {
				if y := float64(infl[v].Weights[k]); y > 0 && d.armBone(int(j)) {
					w[j] += y * (1 - deep)
				} else if y > 0 {
					w[j] += y
				}
			}
			w[b] += arm * deep
			infl[v] = w.influence()
		}
	}
}

// armBone reports whether bone j is a shoulder or a bone of an arm.
func (d *dressed) armBone(j int) bool {
	name := d.boneName(j)
	return girdleBone(name) || LimbBone(name) && !strings.Contains(name, "Leg") && !strings.Contains(name, "Foot")
}

// flexBoots bends each boot that holds the shin too across its instep, as one on a foot does: all in front of the shaft goes with the foot, as does what is under the ankle, and the shaft with the shin. By their nearness alone the top of the toes, over a low ankle, went with the shin and caved in as the foot tilted.
func (d *dressed) flexBoots(infl []Influence) {
	for i := range d.pieces {
		if d.kind[i] != partFoot && d.kind[i] != partUnknown || d.allow[i] == nil || d.garment[i] || d.pieces[i].Max[1]-d.pieces[i].Min[1] > 0.35*d.height {
			continue
		}
		for s := range 2 {
			shin, foot := d.bone[sidePrefix(s)+"LowerLeg"], d.bone[sidePrefix(s)+"Foot"]
			if !d.allow[i][shin] || !d.allow[i][foot] {
				continue
			}
			width, _ := d.boot(&d.pieces[i])
			ankle, toe := d.bones[foot].Head, d.bones[foot].Tail
			fx, fz := toe[0]-ankle[0], toe[2]-ankle[2]
			if n := math.Hypot(fx, fz); n > 0 {
				fx, fz = fx/n, fz/n
			}
			for _, v := range d.pieces[i].Vertices {
				q := sub(d.pos[d.weld[v]], ankle)
				// The bend lies in the plane half way between the shin and the foot.
				ahead := math.Max((q[0]*fx+q[2]*fz-q[1])/math.Sqrt2, -q[1])
				w, x := weights{}, 0.0
				for k, j := range infl[v].Joints {
					if y := float64(infl[v].Weights[k]); int(j) == shin || int(j) == foot {
						x += y
					} else if y > 0 {
						w[j] += y
					}
				}
				if x == 0 {
					continue
				}
				f := x * smoothstep(-0.3*width, 0.3*width, ahead)
				if f > 0 {
					w[uint16(foot)] += f
				}
				if f < x {
					w[uint16(shin)] += x - f
				}
				infl[v] = w.influence()
			}
		}
	}
}

// tuck leaves what of the thighs is up in a short tunic to the hips as the tunic is, the more the higher, so the legs swing out from under its hem and do not come through its front. It starts a little below the hem, where the thigh would else push out the front of it.
func (d *dressed) tuck(infl []Influence) {
	hips := uint16(d.bone["Hips"])
	for i := range d.pieces {
		if !d.legRound[i] || d.allow[i] == nil {
			continue
		}
		p := &d.pieces[i]
		for s := range 2 {
			thigh := uint16(d.bone[sidePrefix(s)+"UpperLeg"])
			bn := d.bones[thigh]
			hip, hem := bn.Head[1], p.Min[1]
			if hip-hem < 0.02*d.height || hip-hem > math.Max(0.6*(hip-bn.Tail[1]), 0.1*d.height) {
				continue
			}
			low := hem - 0.4*math.Max(0, math.Min(hip-hem, hem-bn.Tail[1]))
			in := map[int32]bool{}
			for v, q := range d.of {
				if q < 0 || int(q) == i || d.allow[q] == nil || !d.allow[q][thigh] || d.legRound[q] {
					continue
				}
				w := d.weld[v]
				at := d.pos[w]
				if at[1] <= low || at[0] < p.Min[0] || at[0] > p.Max[0] || at[2] < p.Min[2] || at[2] > p.Max[2] {
					continue
				}
				x := 0.0
				for k, j := range infl[v].Joints {
					if j == thigh {
						x += float64(infl[v].Weights[k])
					}
				}
				if x == 0 {
					continue
				}
				hidden, known := in[w]
				if !known {
					up := [3]float64{at[0], math.Max(at[1], hem+0.002*d.height), at[2]}
					hidden = d.surf.inside(i, up) || d.ringed(i, up)
					in[w] = hidden
				}
				if !hidden {
					continue
				}
				keep := x * (1 - smoothstep(low, 0.5*(hem+hip), at[1]))
				to := weights{}
				for k, j := range infl[v].Joints {
					if j != thigh {
						to[j] += float64(infl[v].Weights[k])
					}
				}
				to[thigh] += keep
				to[hips] += x - keep
				infl[v] = to.influence()
			}
		}
	}
}

// ringed reports whether piece i goes all the way round the point at, as the thin shell of a skirt does round a thigh.
func (d *dressed) ringed(i int, at [3]float64) bool {
	const rays = 8
	for k := range rays {
		s, c := math.Sincos(2 * math.Pi * (float64(k) + 0.37) / rays)
		if math.IsInf(d.hits(&d.pieces[i], at, [3]float64{s, 0, c}), 1) {
			return false
		}
	}
	return true
}

// hang weighs a point of garment i among the bones it follows by how near they are, alike all the way round.
func (d *dressed) hang(i int, p [3]float64) Influence {
	var idx [4]uint16
	var top [4]float64
	near := math.Inf(1)
	for b, on := range d.allow[i] {
		if on {
			near = math.Min(near, segmentDist(p, d.bones[b].Head, d.bones[b].Tail))
		}
	}
	near = math.Max(near, 0.01*d.height)
	for b, on := range d.allow[i] {
		if on {
			r := near / math.Max(segmentDist(p, d.bones[b].Head, d.bones[b].Tail), near)
			insertTop4(&idx, &top, uint16(b), float64(r*r)*float64(r*r))
		}
	}
	w := weights{}
	for k, x := range top {
		if x > 0 {
			w[idx[k]] = x
		}
	}
	return w.influence()
}

// ride gives what lies on the figure's other solids the weights of the surface under it. What goes round what it lies on, a belt, a strap, a sleeve over an elbow, follows it point by point and bends with it; what lies to one side, a bag, a buckle, a pack, or goes round one part of a limb, a cuff, moves as one.
func (d *dressed) ride(bones []Bone, infl []Influence) {
	done := make([]bool, len(d.pieces))
	var left []int
	for i := range d.pieces {
		if done[i] = d.allow[i] != nil; !done[i] {
			left = append(left, i)
		}
	}
	// The bulky before the slight: a trim lies on its plate, not on what the plate lies on.
	slices.SortStableFunc(left, func(a, b int) int { return cmp.Compare(boxVolume(&d.pieces[b]), boxVolume(&d.pieces[a])) })
	crew := d.gear()
	for reach := touchReach * d.height; len(left) > 0 && reach <= 4*d.height; {
		var on []int
		for _, i := range left {
			if l := crew[i]; l != i {
				// The bulkiest of its crew comes first.
				if !done[l] {
					continue
				}
				if d.follow(i, l, infl) {
					done[i], d.limb[i] = true, d.limb[l]
					on = append(on, i)
					continue
				}
			}
			if h := d.host(i, reach, done); h >= 0 {
				d.rideOn(i, h, bones, infl)
				d.on[i] = h
				done[i], d.limb[i] = true, onLimb(infl[d.pieces[i].Vertices[0]], bones)
				on = append(on, i)
			}
		}
		if len(on) == 0 {
			// Nothing left touches anything: take what comes nearest.
			reach *= 2
			continue
		}
		left = slices.DeleteFunc(left, func(i int) bool { return done[i] })
	}
}

// host is the piece of on that most of piece i's surface within reach of one lies by; -1 for none. A hand that hangs beside a bag does not carry it, and what is worn on the trunk lies on the trunk where it touches it at all.
func (d *dressed) host(i int, reach float64, on []bool) int {
	p := &d.pieces[i]
	votes := make([]float64, len(d.pieces))
	for k := 0; k < len(p.verts); k += max(1, len(p.verts)/160) {
		if f, ok := d.surf.nearest(d.pos[p.verts[k]], reach, func(q int) bool { return q != i && on[q] }); ok {
			votes[f.piece]++
		}
	}
	best := -1
	most := 0.0
	for q, x := range votes {
		if x == 0 {
			continue
		}
		set := d.allow[q]
		if d.strap(i) && (d.limb[q] || set != nil && !d.trunkOf(set)) {
			// A strap hangs the plate of a limb from what does not turn with it.
			x *= 0.2
		}
		if set != nil {
			hand := set[d.bone["LeftHand"]] || set[d.bone["RightHand"]]
			if hand && !d.trunkOf(set) {
				x *= 0.3
			}
			if (d.kind[i] == partBelt || d.kind[i] == partPack || d.strap(i)) && !d.trunkOf(set) {
				x *= 0.2
			}
			if q == d.head && p.Max[1] > d.bones[d.bone["Head"]].Head[1] && d.across(i) > 0.06*d.height && !d.roundNeck(i) {
				// A beard or a plait that lies on the chest too grows from the head.
				x *= 2.5
			}
		}
		if x > most {
			best, most = q, x
		}
	}
	return best
}

// onLimb reports whether most of w goes to the bones of an arm or a leg.
func onLimb(w Influence, bones []Bone) bool {
	x := float32(0)
	for k, b := range w.Joints {
		if LimbBone(bones[b].Name) {
			x += w.Weights[k]
		}
	}
	return x > 0.5
}

// rideOn gives piece i the weights of the surface of host under it.
func (d *dressed) rideOn(i, host int, bones []Bone, infl []Influence) {
	p := &d.pieces[i]
	only := func(q int) bool { return q == host }
	take := func(w weights, f onFace, x float64) {
		t := d.pieces[host].of[f.tri]
		for k, s := range f.share {
			if s > 0 {
				w.addInfluence(infl[d.tri(t)[k]], s*x)
			}
		}
	}
	far := 4 * d.height
	at := make(map[int32]onFace, len(p.verts))
	order := make([]int32, 0, len(p.verts))
	for _, v := range p.verts {
		if f, ok := d.surf.nearest(d.pos[v], far, only); ok {
			at[v] = f
			order = append(order, v)
		}
	}
	slices.SortStableFunc(order, func(a, b int32) int { return cmp.Compare(at[a].dist, at[b].dist) })
	// What touches decides where the piece lies: all within reach of the nearest, a tenth of it at least.
	mean := weights{}
	n := 0
	for k, v := range order {
		if at[v].dist > at[order[0]].dist+touchReach*d.height && k >= len(order)/10+1 {
			break
		}
		take(mean, at[v], 1)
		n++
	}
	if n == 0 {
		return
	}
	trunk, whole, swings := 0.0, 0.0, 0.0
	for b := range bones {
		x := mean[uint16(b)]
		whole += x
		if b >= len(d.bones) {
			swings += x
		}
		if b >= len(d.bones) || !LimbBone(bones[b].Name) {
			trunk += x
		}
	}
	low, collar := p.Max[1] < d.bones[d.bone["Chest"]].Head[1], d.roundNeck(i)
	// A belt is at the waist or the hips: what goes round both lower down, as shoes that touch do, keeps to the legs.
	mid := (p.Min[1] + p.Max[1]) / 2
	waist := p.Max[1] > d.bones[d.bone["LeftUpperLeg"]].Head[1] && mid < d.bones[d.bone["Chest"]].Head[1] && d.roundHips(i, mid)
	// A strap or a hose over the shoulder runs close by the neck and does not turn with it.
	chest, nape := uint16(d.bone["Chest"]), uint16(d.bone["Neck"])
	over := !collar && mid < d.bones[nape].Head[1]+0.05*d.height && mean[uint16(d.bone["Head"])] < 0.1*whole
	keep := func(w weights) weights {
		if trunk < 0.6*whole && !waist {
			return w
		}
		// On the trunk an arm that hangs by it, or a sleeve sewn to it, does not pull at it, nor below the chest the shoulder: the chest takes their share.
		out, sum, spill := weights{}, 0.0, 0.0
		for b := range bones {
			x := w[uint16(b)]
			switch {
			case x <= 0:
			case b < len(d.bones) && (LimbBone(bones[b].Name) || low && girdleBone(bones[b].Name)):
				spill += x
			case collar && b < len(d.bones) && girdleBone(bones[b].Name):
				// The lapels of a collar give way to a raised shoulder and do not stand up with it.
				out[uint16(b)] += x / 2
				out[chest] += x / 2
				sum += x
			case over && uint16(b) == nape:
				out[chest] += x
				sum += x
			default:
				out[uint16(b)] += x
				sum += x
			}
		}
		if low && sum < 0.05 {
			return mean
		}
		if !low && spill > 0 {
			out[chest] += spill
		}
		return out
	}
	all := mean
	if mean = keep(mean); waist && trunk == 0 {
		// A belt that touches nothing but the sleeves beside it is still the hips'.
		mean = weights{uint16(d.bone["Hips"]): whole}
	}
	one := func(b uint16) {
		in := weights{b: 1}.influence()
		for _, v := range p.Vertices {
			infl[v] = in
		}
	}
	if b, ok := d.twinBone(i, bones, infl); ok {
		one(b)
		return
	}
	if b, ok := d.ringsLimb(i); ok {
		one(b)
		return
	}
	if b, ok := d.pastWrist(i); ok {
		one(b)
		return
	}
	if d.fromHead(i, len(bones), infl) {
		one(uint16(d.bone["Head"]))
		return
	}
	if d.onBack(i) && (d.kind[i] == partPack || trunk > 0.6*whole && swings < 0.3*whole && d.solidOn(i, host)) {
		// A pack hangs by its straps from the shoulders, all its pockets and tubes with it.
		one(uint16(d.bone["Chest"]))
		return
	}
	if d.bothSides(mean) {
		if d.pairOfFeet(i) {
			d.eachSide(i, "Foot", 0, infl)
			return
		}
		if thighs := mean[uint16(d.bone["LeftUpperLeg"])] + mean[uint16(d.bone["RightUpperLeg"])]; d.kind[i] == partPlate && thighs > 0.5*whole {
			d.eachSide(i, "UpperLeg", 0.02*d.height, infl)
			return
		}
	}
	if b, ok := d.overThigh(i, bones); ok {
		one(b)
		return
	}
	hips := uint16(d.bone["Hips"])
	if swings > 0.5*whole && d.roundHips(i, mid) && !d.roundHips(host, mid) {
		// A belt or a fauld goes round the trunk and not round the tail or the tabard it touches: it does not swing with that.
		one(hips)
		return
	}
	hb := uint16(d.bone["Head"])
	if d.kind[i] == partPlate && d.roundNeck(i) {
		// A gorget sits on the shoulders, clear of the head's turns.
		one(uint16(d.bone["Chest"]))
		return
	}
	if j, x := heaviest(mean, len(bones)); (j == hb && x >= 0.6 && !d.roundNeck(i) || d.allow[host] != nil && d.allow[host][hb] && d.trunkFree(d.allow[host])) && p.Min[1] > bones[d.bone["Spine"]].Head[1] {
		// The head turns as one with all that is on it.
		one(hb)
		return
	}
	if b, ok := d.onShoulder(i, all); ok {
		one(b)
		return
	}
	if j, x := heaviest(mean, len(bones)); !d.bothSides(mean) && (d.solidOn(i, host) || d.roundLimb(i, bones[j].Name, x)) {
		if int(j) >= len(d.bones) && (p.Min[1]+p.Max[1])/2 > bones[j].Head[1] {
			// A buckle above where a chain hangs from does not swing with it.
			j = hips
		}
		one(d.chestward(i, j))
		return
	}
	byPlace := make(map[int32]Influence, len(order))
	for _, v := range order {
		w := weights{}
		take(w, at[v], 1)
		byPlace[v] = keep(w).influence()
	}
	defer d.cinch(i, host, infl)
	for _, v := range p.Vertices {
		if in, ok := byPlace[d.weld[v]]; ok {
			infl[v] = in
		}
	}
	on := make([]bool, len(infl))
	for _, v := range p.Vertices {
		on[v] = true
	}
	soft := 0.012
	if over {
		// A thin one shows every kink.
		soft = 0.03
	}
	spatialSmooth(Mesh{Positions: d.at}, infl, on, soft*d.height, 2)
}

// onBack reports whether piece i, a pack or a part of one, lies behind the trunk between the waist and the neck.
func (d *dressed) onBack(i int) bool {
	p := &d.pieces[i]
	if d.kind[i] != partPack && d.kind[i] != partUnknown {
		return false
	}
	spine, chest, neck := d.bones[d.bone["Spine"]].Head, d.bones[d.bone["Chest"]].Head, d.bones[d.bone["Neck"]].Head
	mid := lerp(p.Min, p.Max, 0.5)
	return mid[1] > spine[1] && mid[1] < neck[1]+0.05*d.height && mid[2] < chest[2]-0.05*d.height && p.Max[2] < chest[2]
}

// overThigh is what swings the plate i that hangs before a thigh on one side between the hip and the knee, as a tasset does: the joint of a skirt's chain nearest its upper edge, or the thigh where no chains hang.
func (d *dressed) overThigh(i int, bones []Bone) (uint16, bool) {
	if d.kind[i] != partPlate || d.strap(i) {
		return 0, false
	}
	p := &d.pieces[i]
	mid := lerp(p.Min, p.Max, 0.5)
	for s := range 2 {
		b := uint16(d.bone[sidePrefix(s)+"UpperLeg"])
		bn := d.bones[b]
		if x := bn.Head[0] - d.mid; x*(mid[0]-d.mid) > 0 && (p.Min[0]-d.mid)*(p.Max[0]-d.mid) > 0 && mid[1] < bn.Head[1] && mid[1] > bn.Tail[1] {
			axis := lerp(bn.Head, bn.Tail, (bn.Head[1]-mid[1])/(bn.Head[1]-bn.Tail[1]))
			worn := math.Abs(axis[0]-mid[0]) < (p.Max[0]-p.Min[0])/2 && math.Abs(axis[2]-mid[2]) < (p.Max[2]-p.Min[2])/2
			if worn || p.Max[1] < bn.Head[1]-0.35*(bn.Head[1]-bn.Tail[1]) {
				// A cuisse round the thigh or a wing beside the knee is fixed to it.
				return b, true
			}
			top, near := [3]float64{mid[0], p.Max[1], mid[2]}, 0.08*d.height
			for c := len(d.bones); c < len(bones); c++ {
				if e := length(sub(bones[c].Head, top)); e < near && strings.HasPrefix(bones[c].Name, "Skirt") && !strings.HasSuffix(bones[c].Name, "_root") {
					b, near = uint16(c), e
				}
			}
			return b, true
		}
	}
	return 0, false
}

// strap reports a strap or its buckle, also where it is in the group of the plate it holds: it is fixed to what that hangs from.
func (d *dressed) strap(i int) bool { return d.named(i, "strap", "buckle") }

// ringsLimb is the bone of an arm or a leg that piece i, a plate or a cuff, goes all round and lies along: it turns with that, whatever other plates it touches. A cop, which is about the joint itself, is left to what it lies on.
func (d *dressed) ringsLimb(i int) (uint16, bool) {
	if d.kind[i] != partPlate && d.kind[i] != partBand {
		return 0, false
	}
	p := &d.pieces[i]
	mid := lerp(p.Min, p.Max, 0.5)
	for s := range 2 {
		for _, name := range [4]string{"UpperArm", "LowerArm", "UpperLeg", "LowerLeg"} {
			b := d.bones[d.bone[sidePrefix(s)+name]]
			way := sub(b.Tail, b.Head)
			l := length(way)
			if l == 0 {
				continue
			}
			dir := scale(way, 1/l)
			at := dot(sub(mid, b.Head), dir) / l
			if at < 0.15 || at > 0.85 {
				continue
			}
			lo, hi := math.Inf(1), math.Inf(-1)
			for _, w := range p.verts {
				t := dot(sub(d.pos[w], b.Head), dir) / l
				lo, hi = min(lo, t), max(hi, t)
			}
			if lo > -0.2 && hi < 1.2 && hi-lo < 1.1 && d.roundBone(i, lerp(b.Head, b.Tail, at), dir) {
				return uint16(d.bone[sidePrefix(s)+name]), true
			}
		}
	}
	return 0, false
}

// pastWrist is the hand that piece i, a plate of a glove, lies on or beside: a thumb's turns with it, though it touches the cuff. Where the fingers have bones of their own it says nothing.
func (d *dressed) pastWrist(i int) (uint16, bool) {
	if d.kind[i] != partHand {
		return 0, false
	}
	p := &d.pieces[i]
	mid := lerp(p.Min, p.Max, 0.5)
	for s := range 2 {
		hand := d.bone[sidePrefix(s)+"Hand"]
		wrist, tip := d.bones[hand].Head, d.bones[hand].Tail
		way := sub(tip, wrist)
		if l := length(way); len(d.children[hand]) == 0 && l > 0 && dot(sub(mid, wrist), way) > 0 && segmentDist(mid, wrist, tip) < l {
			return uint16(hand), true
		}
	}
	return 0, false
}

// roundHips reports whether piece i goes all the way round the middle of the hips, at the height y or as near to it as a tenth in from its ends.
func (d *dressed) roundHips(i int, y float64) bool {
	p := &d.pieces[i]
	in := 0.1 * (p.Max[1] - p.Min[1])
	h := d.bones[d.bone["Hips"]].Head
	return d.ringed(i, [3]float64{h[0], min(max(y, p.Min[1]+in), p.Max[1]-in), h[2]})
}

// fromHead reports whether piece i grows from the head: the upper third of it lies on what turns with the head, as that of a beard's strands does though they hang before the chest.
func (d *dressed) fromHead(i, bones int, infl []Influence) bool {
	p := &d.pieces[i]
	if d.kind[i] != partUnknown && d.kind[i] != partHead || p.Max[1] < d.bones[d.bone["Head"]].Head[1] || d.roundNeck(i) {
		return false
	}
	w := weights{}
	for _, v := range p.verts {
		if d.pos[v][1] < p.Max[1]-(p.Max[1]-p.Min[1])/3 {
			continue
		}
		f, ok := d.surf.nearest(d.pos[v], 0.06*d.height, func(q int) bool { return q != i && (d.allow[q] != nil || d.on[q] >= 0) })
		if !ok {
			continue
		}
		t := d.pieces[f.piece].of[f.tri]
		for k, s := range f.share {
			if s > 0 {
				w.addInfluence(infl[d.tri(t)[k]], s)
			}
		}
	}
	j, x := heaviest(w, bones)
	return int(j) == d.bone["Head"] && x >= 0.6
}

// twinBone is the mirror image of the one bone the mirror image of piece i follows, where that has its weights already.
func (d *dressed) twinBone(i int, bones []Bone, infl []Influence) (uint16, bool) {
	j := d.twin[i]
	if j < 0 || j == i || d.on[j] < 0 {
		return 0, false
	}
	first := infl[d.pieces[j].Vertices[0]]
	for _, v := range d.pieces[j].Vertices {
		if infl[v] != first || infl[v].Weights[0] < 0.999 {
			return 0, false
		}
	}
	if int(first.Joints[0]) >= len(d.bones) {
		// The chains of a skirt or hair have no such mirror images.
		return 0, false
	}
	name := bones[first.Joints[0]].Name
	for s := range 2 {
		if rest, ok := strings.CutPrefix(name, sidePrefix(s)); ok {
			b, ok := d.bone[sidePrefix(1-s)+rest]
			return uint16(b), ok
		}
	}
	return first.Joints[0], true
}

// onShoulder is the upper arm of the shoulder piece i caps, as a pauldron does: one about as wide as it is long with the joint within it.
func (d *dressed) onShoulder(i int, mean weights) (uint16, bool) {
	switch d.kind[i] {
	case partUnknown, partPlate, partBand:
	default:
		return 0, false
	}
	p := &d.pieces[i]
	e := sub(p.Max, p.Min)
	if max(e[0], e[1], e[2]) > 2*min(e[0], e[1], e[2]) {
		return 0, false
	}
	for s := range 2 {
		b := uint16(d.bone[sidePrefix(s)+"UpperArm"])
		q := sub(lerp(p.Min, p.Max, 0.5), d.bones[b].Head)
		if math.Abs(q[0]) < 0.35*e[0] && math.Abs(q[1]) < 0.35*e[1] && math.Abs(q[2]) < 0.35*e[2] && mean[b] > 0 {
			return b, true
		}
	}
	return 0, false
}

// pairOfFeet reports whether piece i, which lies on both legs, is what the two feet wear in one solid, as shoes that touch come out of a sculpt.
func (d *dressed) pairOfFeet(i int) bool {
	return d.pieces[i].Max[1] < d.bones[d.bone["LeftLowerLeg"]].Head[1] && d.pieces[i].Min[1] < d.bones[d.bone["LeftFoot"]].Head[1]
}

// eachSide gives each side of a pair in one solid its own bone, and what lies within seam of the middle more and more to the hips.
func (d *dressed) eachSide(i int, bone string, seam float64, infl []Influence) {
	left := d.bones[d.bone["Left"+bone]].Head[0] > d.mid
	for _, v := range d.pieces[i].Vertices {
		off := d.pos[d.weld[v]][0] - d.mid
		side := 0
		if (off > 0) != left {
			side = 1
		}
		t := 1.0
		if seam > 0 {
			t = math.Min(math.Abs(off)/seam, 1)
		}
		w := weights{uint16(d.bone["Hips"]): 1 - t}
		w[uint16(d.bone[sidePrefix(side)+bone])] = t
		infl[v] = w.influence()
	}
}

// roundNeck reports a ring round the neck that sits below the head, as a gorget, a collar or a scarf does.
func (d *dressed) roundNeck(i int) bool {
	p := &d.pieces[i]
	neck, head := d.bones[d.bone["Neck"]].Head, d.bones[d.bone["Head"]].Head
	if (p.Min[1]+p.Max[1])/2 > head[1] || p.Max[1] < neck[1] {
		return false
	}
	at := lerp(neck, head, 0.5)
	at[1] = math.Min(math.Max(at[1], p.Min[1]+0.2*(p.Max[1]-p.Min[1])), p.Max[1]-0.2*(p.Max[1]-p.Min[1]))
	round := 0
	const rays = 12
	for k := range rays {
		s, c := math.Sincos(2 * math.Pi * (float64(k) + 0.37) / rays)
		if !math.IsInf(d.hits(p, at, [3]float64{s, 0, c}), 1) {
			round++
		}
	}
	return round >= rays-2
}

// cinch gives the cloth of host just under a belt, piece i that goes round the trunk, the belt's weights, so that it stays under it when an arm lifts its flanks.
func (d *dressed) cinch(i, host int, infl []Influence) {
	hips := d.bones[d.bone["Hips"]]
	mid := lerp(d.pieces[i].Min, d.pieces[i].Max, 0.5)
	p := &d.pieces[i]
	if !d.trunkOf(d.allow[host]) || p.Max[1] > d.bones[d.bone["Neck"]].Head[1] || p.Max[1]-p.Min[1] > 0.15*d.height || math.Abs(mid[0]-d.mid) > 0.02*d.height || p.Min[2] > hips.Head[2] || p.Max[2] < hips.Head[2] || p.Max[0]-p.Min[0] < 0.1*d.height {
		return
	}
	reach := 3 * touchReach * d.height
	was := map[int32]Influence{}
	for _, v := range d.pieces[host].Vertices {
		w := d.weld[v]
		if in, ok := was[w]; ok {
			infl[v] = in
			continue
		}
		in := infl[v]
		trunk := 0.0
		for k, x := range in.Weights {
			if b := int(in.Joints[k]); b >= len(d.bones) || !LimbBone(d.bones[b].Name) {
				trunk += float64(x)
			}
		}
		if f, ok := d.surf.nearest(d.pos[w], reach, func(q int) bool { return q == i }); ok && trunk > 0.5 {
			sum := weights{}
			t := math.Min(1.5*(1-f.dist/reach), 1)
			t = t * t * (3 - 2*t)
			for k, s := range f.share {
				if s > 0 {
					sum.addInfluence(infl[d.tri(d.pieces[i].of[f.tri])[k]], s*t)
				}
			}
			sum.addInfluence(in, 1-t)
			in = sum.influence()
		}
		was[w] = in
		infl[v] = in
	}
}

func (d *dressed) tri(t int32) [3]int32 { return d.mesh.Triangles[t] }

// heaviest is the bone w weighs most and its share.
func heaviest(w weights, bones int) (uint16, float64) {
	best, sum := uint16(0), 0.0
	for b := range bones {
		x := w[uint16(b)]
		sum += x
		if x > w[best] {
			best = uint16(b)
		}
	}
	return best, w[best] / math.Max(sum, 1e-12)
}

// roundLimb reports whether piece i, which lies on bone for share x of what it lies on, goes round one part of a limb and so turns with that as one: a cuff, a bracer, a greave. What names call a sleeve or a trouser leg, and what runs on over a joint, bends.
func (d *dressed) roundLimb(i int, bone string, x float64) bool {
	if !LimbBone(bone) || strings.Contains(bone, "Shoulder") {
		return false
	}
	switch d.kind[i] {
	case partArm, partLegs, partTorso, partSkirt, partCape, partHood:
		return false
	}
	// What lies along the one bone turns with it, and what is no longer along the limb than it is wide, a cop at an elbow or a knee, with the one bone or the other.
	b := d.bones[d.bone[bone]]
	if l := length(sub(b.Tail, b.Head)); l > 0 {
		dir := scale(sub(b.Tail, b.Head), 1/l)
		lo, hi, wide := math.Inf(1), math.Inf(-1), 0.0
		for _, w := range d.pieces[i].verts {
			q := sub(d.pos[w], b.Head)
			t := dot(q, dir)
			lo, hi = math.Min(lo, t), math.Max(hi, t)
			wide = math.Max(wide, length(sub(q, scale(dir, t))))
		}
		if k := d.kind[i]; k == partUnknown || k == partFoot {
			// The rolled top of a boot that goes round the leg and a little past the knee bends there, or it would gape before the thigh. A cop sits about the middle of the joint, and a knee plate before it.
			past, knee := 0.0, b.Head
			if strings.HasSuffix(bone, "LowerLeg") {
				past = -lo
			} else if strings.HasSuffix(bone, "UpperLeg") {
				past, knee = hi-l, b.Tail
			}
			p := &d.pieces[i]
			if past > 0.15*(hi-lo) && past < 0.35*(hi-lo) && knee[0] > p.Min[0] && knee[0] < p.Max[0] && knee[2] > p.Min[2] && knee[2] < p.Max[2] {
				return false
			}
		}
		if over := 0.1*l + 0.6*wide; x >= 0.4 && (hi-lo < 2*wide || lo > -over && hi < l+over) {
			return true
		}
	}
	switch d.kind[i] {
	case partBand, partPlate, partHand, partFoot:
		return x >= 0.55
	case partUnknown, partBelt, partPack, partHeld:
		return x >= 0.75
	}
	return false
}

// bothSides reports whether w weighs on limbs of both sides, as a pair of plates in one solid does.
func (d *dressed) bothSides(w weights) bool {
	var side [2]float64
	sum := 0.0
	for b, bn := range d.bones {
		x := w[uint16(b)]
		sum += x
		for s := range 2 {
			if LimbBone(bn.Name) && strings.HasPrefix(bn.Name, sidePrefix(s)) {
				side[s] += x
			}
		}
	}
	return min(side[0], side[1]) > 0.15*sum
}

// solidOn reports whether piece i, which lies on host, moves as one: a plate or a pack by its name, or a thick or small piece, or one that hardly touches, that lies to one side of what it is on, not round it.
func (d *dressed) solidOn(i, host int) bool {
	p := &d.pieces[i]
	if d.kind[i] == partPlate || d.kind[i] == partPack || d.kind[i] == partHeld {
		return true
	}
	if d.surf.inside(host, lerp(p.Min, p.Max, 0.5)) {
		return false
	}
	e := sub(p.Max, p.Min)
	big, small := max(e[0], e[1], e[2]), min(e[0], e[1], e[2])
	if big < 0.16*d.height || big < 0.4*d.height && small > 0.3*big {
		return true
	}
	// A long thing that touches with an end of it only, as a scabbard does, is stiff.
	touch, n := 0, 0
	for k := 0; k < len(p.verts); k += max(1, len(p.verts)/160) {
		n++
		if f, ok := d.surf.nearest(d.pos[p.verts[k]], 1.5*touchReach*d.height, func(q int) bool { return q == host }); ok && f.dist < 1.5*touchReach*d.height {
			touch++
		}
	}
	return 5*touch < 2*n
}

// carried finds what the hands hold among the pieces: one in a hand, by its name or because it stands far out past it and hardly touches the rest of the body. It gives each piece the bone of the hand that holds it, or -1.
func (d *dressed) carried(bones []Bone) []int {
	out := make([]int, len(d.pieces))
	for i := range out {
		out[i] = -1
		if d.kind[i] != partHeld && (d.kind[i] != partUnknown || d.twin[i] >= 0) {
			continue
		}
		p := &d.pieces[i]
		best, near := -1, 0.045*d.height
		for s := range 2 {
			h := bones[d.bone[sidePrefix(s)+"Hand"]]
			for _, t := range p.tris {
				a, b, c := d.pos[t[0]], d.pos[t[1]], d.pos[t[2]]
				for _, x := range [3]float64{0.25, 0.5, 0.75} {
					if _, e := nearestOnTriangle(lerp(h.Head, h.Tail, x), a, b, c); e < near {
						best, near = s, e
					}
				}
			}
		}
		if best < 0 {
			continue
		}
		hb := d.bone[sidePrefix(best)+"Hand"]
		if d.kind[i] == partUnknown {
			h := bones[hb]
			far := 0.0
			for _, w := range p.verts {
				far = math.Max(far, length(sub(d.pos[w], h.Head)))
			}
			if far < 2*handReach*d.height {
				continue
			}
			trunk, n := 0, 0
			for k := 0; k < len(p.verts); k += max(1, len(p.verts)/100) {
				n++
				for _, b := range []string{"Hips", "Spine", "Chest"} {
					if o := d.own[d.bone[b]]; o >= 0 && o != i && d.surf.inside(o, d.pos[p.verts[k]]) {
						trunk++
						break
					}
				}
			}
			if 5*trunk > n {
				continue
			}
		}
		out[i] = hb
	}
	return out
}

// atWrist reports whether vertex v is on a piece worn about the wrist of hand, as the flare of a gauntlet is, which no finger moves.
func (d *dressed) atWrist(bones []Bone) func(v, hand int) bool {
	return func(v, hand int) bool {
		i := d.of[v]
		if i < 0 || d.allow[i] != nil {
			return false
		}
		b := bones[hand]
		along := sub(b.Tail, b.Head)
		return dot(sub(lerp(d.pieces[i].Min, d.pieces[i].Max, 0.5), b.Head), along) < 0.35*dot(along, along)
	}
}

// report writes in each piece the bone it follows whole, for those that follow one.
func (d *dressed) report(infl []Influence) {
	for i := range d.pieces {
		p := &d.pieces[i]
		p.Bones = nil
		b, one := infl[p.Vertices[0]].Joints[0], true
		for _, v := range p.Vertices {
			one = one && infl[v].Joints[0] == b && infl[v].Weights[0] > 0.999
		}
		if one {
			p.Bones = []int{int(b)}
		}
	}
}
