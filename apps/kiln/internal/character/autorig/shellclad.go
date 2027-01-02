package autorig

import (
	"math"
)

const (
	// cladReach is how far off a limb, as a share of the height, a sleeve or a trouser leg round it lies at most.
	cladReach = 0.14
	// cladSoft is over what distance, as a share of the height, its weights even out.
	cladSoft = 0.014
)

// clad gives the sleeves of a shirt, a coat or a robe worn over the arms, and the legs of trousers worn over the legs, the weights of the limb in them: as clothes of the trunk they would stay behind when the limb moves. What is not round a limb keeps its weights.
func (d *dressed) clad(infl []Influence) {
	done := make([]bool, len(d.pieces))
	for i := range d.pieces {
		var limbs [][]string
		switch d.kind[i] {
		case partTorso:
			limbs = [][]string{{"LeftUpperArm", "LeftLowerArm", "LeftHand"}, {"RightUpperArm", "RightLowerArm", "RightHand"}}
		case partLegs:
			limbs = [][]string{{"LeftUpperLeg", "LeftLowerLeg", "LeftFoot"}, {"RightUpperLeg", "RightLowerLeg", "RightFoot"}}
		default:
			continue
		}
		// to is where a limb's weight goes, by bone: what ends at a wrist or an ankle does not turn with the hand or the foot.
		to := map[uint16]uint16{}
		of := map[int]bool{}
		for _, l := range limbs {
			upper := d.bone[l[0]]
			if o := d.own[upper]; o < 0 || o == i || !d.sheathes(i, upper) {
				continue
			}
			for k, name := range l {
				b := d.bone[name]
				to[uint16(b)] = uint16(d.bone[l[min(k, 1)]])
				if o := d.own[b]; o >= 0 && o != i {
					of[o] = true
				}
			}
		}
		if len(to) == 0 {
			continue
		}
		for _, name := range []string{"Hips", "Spine", "Chest"} {
			if o := d.own[d.bone[name]]; o >= 0 && o != i {
				of[o] = true
			}
		}
		whole := d.kind[i] == partLegs
		p := &d.pieces[i]
		under := make(map[int32]Influence, len(p.verts))
		for _, v := range p.verts {
			if f, ok := d.surf.nearest(d.pos[v], 2*cladReach*d.height, func(q int) bool { return of[q] }); ok {
				under[v] = d.onSurface(f, infl)
			}
		}
		on := make([]bool, len(infl))
		for _, v := range p.Vertices {
			in, ok := under[d.weld[v]]
			if !ok {
				continue
			}
			w, limb := weights{}, 0.0
			for k, x := range in.Weights {
				if x <= 0 {
					continue
				}
				if t, ok := to[in.Joints[k]]; ok {
					w[t] += float64(x)
					limb += float64(x)
				} else if whole {
					w[in.Joints[k]] += float64(x)
				}
			}
			if !whole {
				// The rest of it hangs from the trunk as it did.
				own, sum := infl[v], 0.0
				for k, x := range own.Weights {
					if _, ok := to[own.Joints[k]]; ok {
						own.Weights[k] = 0
					} else {
						sum += float64(x)
					}
				}
				if sum == 0 {
					w = weights{}
					w.addInfluence(in, 1)
				} else {
					w.addInfluence(own, math.Max(1-limb, 0)/sum)
				}
			}
			infl[v], on[v] = w.influence(), true
		}
		spatialSmooth(Mesh{Positions: d.at}, infl, on, cladSoft*d.height, 2)
		done[i] = true
	}
	// A waistcoat over a shirt goes with the shirt, and a shirt tucked into trousers with them.
	for i := range d.pieces {
		if d.kind[i] != partTorso {
			continue
		}
		p := &d.pieces[i]
		over := make(map[int32]Influence, len(p.verts))
		for _, v := range p.verts {
			if f, ok := d.surf.nearest(d.pos[v], 2.5*touchReach*d.height, func(q int) bool { return q != i && done[q] && (d.kind[q] == partLegs || !done[i]) }); ok {
				over[v] = d.onSurface(f, infl)
			}
		}
		if len(over) == 0 {
			continue
		}
		on := make([]bool, len(infl))
		for _, v := range p.Vertices {
			if in, ok := over[d.weld[v]]; ok {
				infl[v] = in
			}
			on[v] = true
		}
		spatialSmooth(Mesh{Positions: d.at}, infl, on, cladSoft*d.height, 1)
	}
}

// onSurface is the weights of the surface at f.
func (d *dressed) onSurface(f onFace, infl []Influence) Influence {
	w := weights{}
	for k, s := range f.share {
		if s > 0 {
			w.addInfluence(infl[d.tri(d.pieces[f.piece].of[f.tri])[k]], s)
		}
	}
	return w.influence()
}

// sheathes reports whether piece i goes round the middle of bone b.
func (d *dressed) sheathes(i, b int) bool {
	bone := d.bones[b]
	l := length(sub(bone.Tail, bone.Head))
	if l == 0 {
		return false
	}
	dir := scale(sub(bone.Tail, bone.Head), 1/l)
	for _, at := range [2]float64{0.5, 0.65} {
		if d.roundBone(i, lerp(bone.Head, bone.Tail, at), dir) {
			return true
		}
	}
	return false
}

// roundBone reports whether piece i goes round the place q of a limb that runs along dir, close to it.
func (d *dressed) roundBone(i int, q, dir [3]float64) bool {
	side := cross(dir, [3]float64{0, 0, 1})
	if length(side) < 0.1 {
		side = cross(dir, [3]float64{1, 0, 0})
	}
	side = scale(side, 1/length(side))
	up := cross(dir, side)
	const rays = 8
	n := 0
	for k := range rays {
		s, c := math.Sincos(2 * math.Pi * (float64(k) + 0.3) / rays)
		if h := d.hits(&d.pieces[i], q, add(scale(side, c), scale(up, s))); h > 0 && h < cladReach*d.height {
			n++
		}
	}
	return n >= rays-2
}
