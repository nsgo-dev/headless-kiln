package autorig

import (
	"math"
	"slices"
)

// headGear finds the helmet that is the figure's head, as on a diver or a robot: one by its name, about the middle, in which nothing else stands where a head would. What hides a head is left out to see the body, and a figure without its only head has its neck looked for in its chest.
func (d *dressed) headGear() {
	d.helm = -1
	for i := range d.pieces {
		if !d.cover[i] || !d.named(i, "helmet", "helm") || d.twin[i] != i || d.across(i) < 0.12*d.height {
			continue
		}
		if d.helm < 0 || boxVolume(&d.pieces[i]) > boxVolume(&d.pieces[d.helm]) {
			d.helm = i
		}
	}
	if d.helm < 0 {
		return
	}
	p := &d.pieces[d.helm]
	// What stands up the middle of it half way is a head: the neck of a suit goes a third of the way up into it.
	const steps = 8
	in := 0
	for k := range steps {
		q := [3]float64{d.mid, p.Min[1] + (0.3+0.4*(float64(k)+0.5)/steps)*(p.Max[1]-p.Min[1]), (p.Min[2] + p.Max[2]) / 2}
		for j := range d.pieces {
			if j != d.helm && !d.worn(j) && d.surf.inside(j, q) {
				in++
				break
			}
		}
	}
	// A piece called a head is one, but for the group the helmet itself is in.
	head := false
	for i, ns := range d.names {
		for k, n := range ns {
			head = head || (n == "head" || n == "skull") && i != d.helm && (k > 0 || n != d.names[d.helm][0])
		}
	}
	if in >= 3 || head {
		d.helm = -1
		return
	}
	d.cover[d.helm] = false
	// The face of a panel on the breast or the lid of a pack is none of a head's. The rim of the helmet touches it.
	for i := range d.pieces {
		if d.kind[i] == partHead && d.pieces[i].Max[1] < p.Min[1]+0.1*(p.Max[1]-p.Min[1]) && !d.touching(i, d.helm) {
			if d.kind[i], d.cover[i] = kindOfName(d.names[i][0]), false; d.kind[i] == partHead {
				d.kind[i] = partUnknown
			}
		}
	}
}

// touching reports whether pieces a and b come within a hundredth of the height of each other or lie in each other.
func (d *dressed) touching(a, b int) bool {
	tol := touchReach * d.height
	p, q := &d.pieces[a], &d.pieces[b]
	for x := range 3 {
		if p.Min[x] > q.Max[x]+tol || q.Min[x] > p.Max[x]+tol {
			return false
		}
	}
	for _, pair := range [2][2]int{{a, b}, {b, a}} {
		verts, other := d.pieces[pair[0]].verts, pair[1]
		for k := 0; k < len(verts); k += max(1, len(verts)/96) {
			v := d.pos[verts[k]]
			if d.surf.touches(v, tol, other) || d.surf.inside(other, v) {
				return true
			}
		}
	}
	return false
}

// crews joins the pieces of one sculpt's group that kin gives the same number above 0 and that hang together, and gives each the bulkiest of those it is joined with.
func (d *dressed) crews(kin func(i int) int) []int {
	u := newUnionFind(len(d.pieces))
	type key struct {
		group string
		kin   int
	}
	group := map[key][]int{}
	for i := range d.pieces {
		if g := (key{d.pieces[i].Name, kin(i)}); g.group != "" && len(d.names[i]) > 1 && g.kin > 0 {
			for _, j := range group[g] {
				if u.find(int32(i)) != u.find(int32(j)) && d.touching(i, j) {
					u.join(int32(i), int32(j))
				}
			}
			group[g] = append(group[g], i)
		}
	}
	lead := map[int32]int{}
	for i := range d.pieces {
		r := u.find(int32(i))
		if l, ok := lead[r]; !ok || boxVolume(&d.pieces[i]) > boxVolume(&d.pieces[l]) {
			lead[r] = i
		}
	}
	out := make([]int, len(d.pieces))
	for i := range out {
		out[i] = lead[u.find(int32(i))]
	}
	return out
}

// shoes makes one boot of the shaft, the toe, the sole and the treads that a sculpt keeps as solids of their own, for its ankle to be measured on; shod is nil for a piece that is all of its shoe.
func (d *dressed) shoes() {
	d.shod = make([]*Piece, len(d.pieces))
	off := 0.01 * d.height
	crew := d.crews(func(i int) int {
		switch p := &d.pieces[i]; {
		case d.kind[i] != partFoot:
			return 0
		case p.Min[0] > d.mid-off:
			return 1
		case p.Max[0] < d.mid+off:
			return 2
		}
		return 0
	})
	for l := range d.pieces {
		if crew[l] != l || d.kind[l] != partFoot {
			continue
		}
		var all Piece
		n := 0
		for i, c := range crew {
			if c != l {
				continue
			}
			p := &d.pieces[i]
			if n++; n == 1 {
				all.Min, all.Max = p.Min, p.Max
			}
			for a := range 3 {
				all.Min[a], all.Max[a] = math.Min(all.Min[a], p.Min[a]), math.Max(all.Max[a], p.Max[a])
			}
			all.Center = add(all.Center, scale(p.Center, float64(len(p.verts))))
			all.tris, all.verts = append(all.tris, p.tris...), append(all.verts, p.verts...)
		}
		if n < 2 {
			continue
		}
		all.Center = scale(all.Center, 1/float64(len(all.verts)))
		for i, c := range crew {
			if c == l {
				d.shod[i] = &all
			}
		}
	}
}

// shoe is the boot piece i is, or is a part of.
func (d *dressed) shoe(i int) *Piece {
	if w := d.shod[i]; w != nil {
		return w
	}
	return &d.pieces[i]
}

// gear sorts what hangs together of each group of hard gear, such as the box, the screen and the buttons of a panel or a pack with its tanks and hoses, under the bulkiest of it, a plate or a pack: it is one thing and moves as one. What goes round the neck, the hips or a limb lies on that and keeps to it.
func (d *dressed) gear() []int {
	crew := d.crews(func(i int) int {
		switch d.kind[i] {
		case partUnknown, partPlate, partPack:
		default:
			return 0
		}
		if _, ring := d.ringsLimb(i); ring || d.strap(i) {
			return 0
		}
		if p := &d.pieces[i]; d.allow[i] != nil || d.roundNeck(i) || d.legRound[i] || d.roundHips(i, (p.Min[1]+p.Max[1])/2) {
			return 0
		}
		return 1
	})
	for i, l := range crew {
		if d.kind[l] != partPlate && d.kind[l] != partPack {
			crew[i] = i
		}
	}
	return crew
}

// follow gives piece i the one bone of the trunk its crew's leader follows, where that follows one. The plates of a limb that overlap from shoulder to wrist are no one thing.
func (d *dressed) follow(i, lead int, infl []Influence) bool {
	first := infl[d.pieces[lead].Vertices[0]]
	if b := int(first.Joints[0]); first.Weights[0] < 0.999 || b >= len(d.bones) || LimbBone(d.bones[b].Name) || girdleBone(d.bones[b].Name) || slices.ContainsFunc(d.pieces[lead].Vertices, func(v int32) bool { return infl[v] != first }) {
		return false
	}
	for _, v := range d.pieces[i].Vertices {
		infl[v] = first
	}
	d.on[i] = lead
	return true
}

// chestward is the chest for hard gear on the trunk that reaches up to it, or that lies across the middle on a shoulder's weights: a panel on the breast moves with the pack on the back it is joined to by its hoses, not with the waist under it or one arm. A button is too small to matter and stays with its cloth.
func (d *dressed) chestward(i int, b uint16) uint16 {
	chest := d.bone["Chest"]
	p := &d.pieces[i]
	hard := d.kind[i] == partPlate || d.kind[i] == partPack || d.kind[i] == partUnknown && d.across(i) > 0.1*d.height
	across := math.Min(d.mid-p.Min[0], p.Max[0]-d.mid) > 0.25*(p.Max[0]-p.Min[0])
	if hard && (int(b) == d.bone["Spine"] && p.Max[1] > d.bones[chest].Head[1] || across && int(b) < len(d.bones) && girdleBone(d.bones[b].Name)) {
		return uint16(chest)
	}
	return b
}

// reach is the way hand i points from the wrist: through the middle of its outer end, which a thumb held out does not get to, where e, the way to the middle of all of it, lies to the thumb's side of a short or a cuffed hand. fore is the way the forearm goes.
func (d *dressed) reach(i int, wrist, e, fore [3]float64) [3]float64 {
	unit := func(v [3]float64) [3]float64 { return scale(v, 1/math.Max(length(v), 1e-9)) }
	dir := unit(e)
	if f := unit(fore); dot(f, dir) > 0.5 {
		dir = unit(add(dir, f))
	}
	for range 3 {
		far := 0.0
		for _, w := range d.pieces[i].verts {
			far = math.Max(far, dot(sub(d.pos[w], wrist), dir))
		}
		lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, w := range d.pieces[i].verts {
			if q := sub(d.pos[w], wrist); dot(q, dir) > 0.7*far {
				for a := range 3 {
					lo[a], hi[a] = math.Min(lo[a], q[a]), math.Max(hi[a], q[a])
				}
			}
		}
		if far == 0 {
			break
		}
		dir = unit(lerp(lo, hi, 0.5))
	}
	return dir
}
