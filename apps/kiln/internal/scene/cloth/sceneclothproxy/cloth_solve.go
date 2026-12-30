package sceneclothproxy

import (
	"math"
	"math/bits"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

const (
	// clothReferenceSubsteps is the number of substeps per frame at DefaultClothFPS whose length the stiffness of bending and internal springs is measured at.
	clothReferenceSubsteps = 4
	// clothSubstepsPerEdge is how many substeps per frame at DefaultClothFPS clothAutoSubsteps takes for each edge along the cloth's longest side. A sweep carries a pull about one edge further, so hanging cloth stretches by about 0.18% times the square of edges per substep: 1.2% at any resolution.
	clothSubstepsPerEdge = 0.4
	minClothAutoSubsteps = 10
)

// clothAutoSubsteps returns the substeps per frame for a cloth of these particles at rest and frame rate fps, each sweeping the constraints once: many short substeps hold cloth together far better than as many sweeps over a few long ones (Macklin et al., "Small Steps in Physics Simulation", SCA 2019).
func clothAutoSubsteps(particles [][3]float64, constraints []clothConstraint, fps int) int {
	total, n := 0.0, 0
	for _, c := range constraints {
		if c.kind == clothConstraintStructural {
			total += c.restLength
			n++
		}
	}
	if n == 0 {
		return minClothAutoSubsteps
	}
	lo, hi := particles[0], particles[0]
	side := 0.0
	for _, p := range particles {
		for a := range 3 {
			lo[a], hi[a] = min(lo[a], p[a]), max(hi[a], p[a])
			side = max(side, hi[a]-lo[a])
		}
	}
	edges := side * float64(n) / total
	s := math.Ceil(clothSubstepsPerEdge * edges * DefaultClothFPS / float64(fps))
	return int(min(max(s, minClothAutoSubsteps), MaxClothSubsteps))
}

// clothStiffness holds, by clothConstraintKind, the share of its error a constraint loses in a sweep and in a substep, and the scale of the pressure step that balances them (see InternalClothPressure.Project).
type clothStiffness struct {
	sweep, substep [clothConstraintInternal + 1]float64
	pressure       float64
}

// clothStiffnesses turns norm's stiffness into those shares. With a given number of substeps, the sweeps of one together remove the stiffness's share of each error. With the automatic one, a single sweep does so for the edges and diagonals, which are to stay as long as they are, while bending and internal springs, which are to give way, keep the compliance they have at clothReferenceSubsteps: their force would otherwise grow with the square of the substeps and stiffen fine cloth into card.
func clothStiffnesses(norm normalizedClothSimOptions) clothStiffness {
	k := norm.stiffness
	st := clothStiffness{substep: [clothConstraintInternal + 1]float64{k, k * 0.75, k * 0.35, k}, pressure: 1}
	perSweep := func(k float64) float64 { return 1 - math.Pow(1-k, 1/float64(clothSolverIterations)) }
	if norm.iterations == 1 {
		steps := float64(norm.substeps*norm.fps) / (clothReferenceSubsteps * DefaultClothFPS)
		soft := func(k float64) float64 { return k / (k + (1-k)*steps*steps) }
		for _, kind := range []clothConstraintKind{clothConstraintBending, clothConstraintInternal} {
			if st.substep[kind] > 0 {
				st.substep[kind] = soft(st.substep[kind])
			}
		}
		st.sweep = st.substep
		if k > 0 {
			st.pressure = k / perSweep(k)
		}
		return st
	}
	for i, k := range st.substep {
		st.sweep[i] = perSweep(k)
	}
	return st
}

// orderClothConstraints orders constraints, already sorted by kind, so that within a kind each run of them shares no particle, by greedy graph colouring. Swept from one side of the sheet to the other instead, every constraint hands its error to the next one, which pumps energy into cloth of many short substeps until it flies apart, and keeps the processor waiting for the particle it has just moved.
func orderClothConstraints(constraints []clothConstraint, particles int) {
	const colours = 64 // a particle of more edges, as at the pole of a sphere, repeats the last one
	used := make([]uint64, particles)
	key := make([]int, len(constraints))
	kind := clothConstraintStructural
	for i, c := range constraints {
		if c.kind != kind {
			kind = c.kind
			clear(used)
		}
		colour := min(bits.TrailingZeros64(^(used[c.a] | used[c.b])), colours-1)
		used[c.a] |= 1 << colour
		used[c.b] |= 1 << colour
		key[i] = int(kind)*colours + colour
	}
	order := make([]int, len(constraints))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return key[a] - key[b] })
	sorted := make([]clothConstraint, len(constraints))
	for i, o := range order {
		sorted[i] = constraints[o]
	}
	copy(constraints, sorted)
}

// projectClothConstraints sweeps the distance constraints once, moving the ends of each the share k of its kind back to their rest distance.
func projectClothConstraints(pos [][3]float64, invMass []float64, constraints []clothConstraint, k *[clothConstraintInternal + 1]float64) {
	for i := range constraints {
		c := &constraints[i]
		wa, wb := invMass[c.a], invMass[c.b]
		if wa+wb == 0 {
			continue
		}
		a, b := &pos[c.a], &pos[c.b]
		dx, dy, dz := b[0]-a[0], b[1]-a[1], b[2]-a[2]
		dist := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if dist <= 1e-12 {
			continue
		}
		corr := k[c.kind] * (dist - c.restLength) / (dist * (wa + wb))
		ca, cb := corr*wa, corr*wb
		a[0] += dx * ca
		a[1] += dy * ca
		a[2] += dz * ca
		b[0] -= dx * cb
		b[1] -= dy * cb
		b[2] -= dz * cb
	}
}

// clothStretch returns how much longer than at rest the cloth's edges are at pos, on average and at most, as shares of their rest length.
func clothStretch(pos [][3]float64, constraints []clothConstraint) (mean, most float64) {
	n := 0
	for _, c := range constraints {
		if c.kind != clothConstraintStructural || c.restLength <= 0 {
			continue
		}
		d := scenecore3.Sub3(pos[c.b], pos[c.a])
		s := math.Sqrt(scenecore3.Dot3(d, d))/c.restLength - 1
		mean += s
		most = max(most, s)
		n++
	}
	return mean / float64(max(n, 1)), most
}

// clothContact is what a particle's last search of the obstacle found, seen from the position at.
type clothContact struct {
	at [3]float64
	// free is how far from at the particle may be without touching the obstacle.
	free float64
	// foot and normal are the surface point and push direction of a particle that touches it, good for uses more substeps.
	foot, normal [3]float64
	uses         int
}

// clothContacts collides particles with an obstacle and a floor. It searches the obstacle only for particles that may have reached it since their last search, and for those touching it only every keep substeps or once they have slid clothContactSlide of the thickness, as in between the plane through their last contact stands for the surface.
type clothContacts struct {
	keep int
	last []clothContact
}

const clothContactSlide = 0.5

// resolve pushes the free particles out of the obstacle and floor to thickness from their surface, with friction, and returns how many it moved.
func (cc *clothContacts) resolve(pos, prev [][3]float64, invMass []float64, collider *clothCollider, hasFloorY bool, floorY, thickness float64) int {
	hits := 0
	// Irrational-ish ray direction avoids hitting obstacle edges/vertices during parity checks.
	rayDir := [3]float64{0.3713906763541037, 0.7427813527082074, 0.5570860145311556}
	margin := thickness + 0.05
	slide := clothContactSlide * thickness
	if n := len(pos); collider != nil && len(cc.last) != n {
		// A tear adds particles.
		cc.last = append(cc.last, make([]clothContact, n-len(cc.last))...)
	}
	// touch puts particle i thickness above foot along normal, pulling where it came from after it along the surface for Coulomb-like friction.
	touch := func(i int, projected, normal [3]float64) {
		disp := scenecore3.Sub3(projected, prev[i])
		dn := scenecore3.Dot3(disp, normal)
		keep := 1.0 - clothSurfaceFriction
		pos[i] = projected
		for a := range 3 {
			prev[i][a] = projected[a] - (disp[a]-normal[a]*dn)*keep
		}
		hits++
	}

	for i := range pos {
		if invMass[i] == 0 {
			continue
		}
		if collider != nil {
			p, c := pos[i], &cc.last[i]
			moved := scenecore3.Sub3(p, c.at)
			moved2 := scenecore3.Dot3(moved, moved)
			switch {
			case moved2 < c.free*c.free:
			case c.uses > 0 && moved2 < slide*slide:
				c.uses--
				if h := scenecore3.Dot3(scenecore3.Sub3(p, c.foot), c.normal); h < thickness {
					h = thickness - h
					touch(i, [3]float64{p[0] + c.normal[0]*h, p[1] + c.normal[1]*h, p[2] + c.normal[2]*h}, c.normal)
				}
			case p[0] >= collider.lo[0]-margin && p[0] <= collider.hi[0]+margin &&
				p[1] >= collider.lo[1]-margin && p[1] <= collider.hi[1]+margin &&
				p[2] >= collider.lo[2]-margin && p[2] <= collider.hi[2]+margin:
				*c = clothContact{at: p}
				ti, dist := collider.bvh.Closest(p, nil)
				if ti < 0 {
					break
				}
				tri := &collider.bvh.Tris[ti]
				q, _, _ := scenecore4.ClosestPointOnTri(p, tri[0], tri[1], tri[2])
				n := collider.triNorms[ti]
				diff := scenecore3.Sub3(p, q)
				side := scenecore3.Dot3(diff, n)
				penetrating := dist < thickness
				if !penetrating && side < 0 {
					penetrating = collider.bvh.Crossings(p, rayDir)%2 == 1
				}
				if !penetrating {
					c.free = dist - thickness
					break
				}
				pushN := n
				if side > 0 && dist > 1e-9 {
					pushN = [3]float64{diff[0] / dist, diff[1] / dist, diff[2] / dist}
				}
				touch(i, [3]float64{q[0] + pushN[0]*thickness, q[1] + pushN[1]*thickness, q[2] + pushN[2]*thickness}, pushN)
				c.at, c.foot, c.normal, c.uses = pos[i], q, pushN, cc.keep-1
			}
		}

		if hasFloorY {
			minY := floorY + thickness
			if pos[i][1] < minY {
				pos[i][1] = minY
				keep := 1.0 - clothSurfaceFriction
				dx := pos[i][0] - prev[i][0]
				dz := pos[i][2] - prev[i][2]
				prev[i][0] = pos[i][0] - dx*keep
				prev[i][1] = minY
				prev[i][2] = pos[i][2] - dz*keep
				hits++
			}
		}
	}
	return hits
}
