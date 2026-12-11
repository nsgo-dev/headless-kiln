package scene

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/game/pkg/render3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// bleedWeight is the weight two joints must each carry on one vertex for skin-weight-bleed to count it, and bleedHops how many bones apart in the joint hierarchy they must be, so a vertex shared by the forearm and the spine (three apart) counts and one blending across a single joint does not. bleedShare is the share of the skin's vertices that must bleed before it is reported, so the few vertices deep in an armpit or a crotch that blend three bones do not.
const (
	bleedWeight = 0.1
	bleedHops   = 3
	bleedShare  = 0.005
)

// sideBySideSpan is the widest angle about their parent two neighbouring chains of a ring may be apart and still share the cloth between them (see sideBySide): halfway between the 90 degrees kiln rig's chains blend across, one sector left out between them, and the 135 degrees of two left out, which they do not, since a fitted chain hangs some degrees off its sector's angle.
const sideBySideSpan = 5 * math.Pi / 8

// jointOutsideShare is how far outside the mesh, as a share of its largest extent, a weighted joint may sit before skin-joint-outside reports it, so a joint placed on the surface of a thin part is not.
const jointOutsideShare = 0.02

// skinSurface is the bind-space geometry of a skin: every vertex of its visible skinned parts, their normalised weights and their triangles.
type skinSurface struct {
	pos     [][3]float64
	joints  [][4]uint16
	weights [][4]float32
	tris    [][3]int32
}

func gatherSkinSurface(r *skinRec) skinSurface {
	var s skinSurface
	for _, d := range r.draws {
		if d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if p.Skin == nil || len(p.Skin.Joints) != n || len(p.Skin.Weights) != n {
				continue
			}
			at := int32(len(s.pos))
			for v, q := range p.Mesh.Positions {
				s.pos = append(s.pos, [3]float64{float64(q.X), float64(q.Y), float64(q.Z)})
				w := render3d.NormalizeSkinWeights(p.Skin.Weights[v])
				s.joints = append(s.joints, p.Skin.Joints[v])
				s.weights = append(s.weights, [4]float32{w.X, w.Y, w.Z, w.W})
			}
			idx := p.Mesh.Indices
			if len(idx) == 0 {
				for t := 0; t+2 < n; t += 3 {
					s.tris = append(s.tris, [3]int32{at + int32(t), at + int32(t+1), at + int32(t+2)})
				}
			}
			for t := 0; t+2 < len(idx); t += 3 {
				if int(idx[t]) < n && int(idx[t+1]) < n && int(idx[t+2]) < n {
					s.tris = append(s.tris, [3]int32{at + int32(idx[t]), at + int32(idx[t+1]), at + int32(idx[t+2])})
				}
			}
		}
	}
	return s
}

// skinQuality reports skin-weight-bleed for a skin with vertices weighted to joints far apart in its hierarchy, and skin-joint-outside for weighted joints that sit outside the mesh they deform at bind pose.
func (in *inspector) skinQuality(r *skinRec, info SkinInfo, field string) {
	s := gatherSkinSurface(r)
	if len(s.pos) == 0 {
		return
	}
	in.weightBleed(r, info, field, s)
	in.jointsOutside(r, info, field, s)
}

// jointHops returns the number of bones between joints a and b of joints, through their nearest common ancestor, or through a virtual root above every root joint when they have none. A joint at its parent's place, such as a helper joint over a skirt chain's root, is no bone, so it adds no hop.
func jointHops(joints []SkinJoint, a, b int) int {
	step := func(j int) int {
		if p := joints[j].Parent; p >= 0 && p < len(joints) && coincident(joints[j], joints[p]) {
			return 0
		}
		return 1
	}
	up := map[int]int{}
	hops := 0
	for j := a; j >= 0 && j < len(joints); j = joints[j].Parent {
		if _, seen := up[j]; seen {
			break
		}
		up[j] = hops
		hops += step(j)
	}
	depthA := hops
	hops = 0
	for n := 0; b >= 0 && b < len(joints); b, n = joints[b].Parent, n+1 {
		if h, ok := up[b]; ok {
			return h + hops
		}
		hops += step(b)
		if n > len(joints) {
			break
		}
	}
	return depthA + hops
}

// coincident reports whether joints a and b sit within a tenth of a millimetre of each other at rest, as a helper joint and the joint under it do.
func coincident(a, b SkinJoint) bool {
	p, q := a.RestPos, b.RestPos
	return math.Abs(p[0]-q[0])+math.Abs(p[1]-q[1])+math.Abs(p[2]-q[2]) < 1e-4
}

// sideBySide reports whether joints a and b are the same link of two neighbouring chains of a ring hanging from one joint, as kiln rig's skirt and hair chains are: the chains' roots, the children of their nearest common ancestor the two descend from, have names that differ only in their digits, as Skirt0_0 and Skirt1_0 do; a and b are as many bones below it give or take one; and, by angle about the vertical through the ancestor, the two chains are at most sideBySideSpan apart with no other like-named chain under it between them. Cloth between two such chains is meant to blend them, even across a sector the ring leaves out, whereas two hands or two feet hang from differently named limbs, and chains across the ring from each other share nothing.
func sideBySide(joints []SkinJoint, a, b int) bool {
	// below maps each ancestor of a to its depth above a and the child of it a descends from.
	type step struct{ depth, child int }
	below := map[int]step{}
	n, prev := 0, -1
	for j := a; j >= 0 && j < len(joints) && n <= len(joints); j = joints[j].Parent {
		below[j] = step{n, prev}
		n, prev = n+1, j
	}
	n, prev = 0, -1
	for j := b; j >= 0 && j < len(joints) && n <= len(joints); j = joints[j].Parent {
		if sa, ok := below[j]; ok {
			if sa.depth == 0 || n == 0 || sa.depth-n > 1 || n-sa.depth > 1 {
				return false
			}
			ring := chainName(joints[sa.child].Name)
			if chainName(joints[prev].Name) != ring {
				return false
			}
			// The angle of each like-named chain under j is that of the sum of its joints' offsets from j across the ground, which weighs most the links hanging farthest out, whose angle is the surest.
			o := joints[j].RestPos
			sum := map[int][2]float64{}
			for k := range joints {
				top, hops := k, 0
				for top >= 0 && top < len(joints) && joints[top].Parent != j && hops <= len(joints) {
					top, hops = joints[top].Parent, hops+1
				}
				if top < 0 || top >= len(joints) || joints[top].Parent != j || chainName(joints[top].Name) != ring {
					continue
				}
				p := joints[k].RestPos
				d := sum[top]
				sum[top] = [2]float64{d[0] + p[0] - o[0], d[1] + p[2] - o[2]}
			}
			angle := func(c int) (float64, bool) {
				d := sum[c]
				return math.Atan2(d[0], d[1]), math.Hypot(d[0], d[1]) > 1e-6
			}
			ra, okA := angle(sa.child)
			rb, okB := angle(prev)
			if !okA || !okB {
				return false
			}
			span := angleBetween(ra, rb)
			if span > sideBySideSpan {
				return false
			}
			for c := range sum {
				if c == sa.child || c == prev {
					continue
				}
				if rc, ok := angle(c); ok {
					if da, db := angleBetween(rc, ra), angleBetween(rc, rb); da > 1e-9 && db > 1e-9 && da+db <= span+1e-9 {
						return false
					}
				}
			}
			return true
		}
		n, prev = n+1, j
	}
	return false
}

// angleBetween is the unsigned difference of two angles, in [0, π].
func angleBetween(a, b float64) float64 {
	d := math.Mod(math.Abs(a-b), 2*math.Pi)
	return math.Min(d, 2*math.Pi-d)
}

// chainName is a joint's name without its digits, which numbered chains of a ring share.
func chainName(name string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return -1
		}
		return r
	}, name)
}

func (in *inspector) weightBleed(r *skinRec, info SkinInfo, field string, s skinSurface) {
	hops := map[[2]uint16]int{}
	side := map[[2]uint16]bool{}
	pairs := map[[2]uint16]int{}
	bled := 0
	for v := range s.pos {
		js, ws := s.joints[v], s.weights[v]
		far := false
		for a := range 4 {
			for b := a + 1; b < 4; b++ {
				ja, jb := js[a], js[b]
				if ws[a] < bleedWeight || ws[b] < bleedWeight || ja == jb || int(ja) >= len(info.Joints) || int(jb) >= len(info.Joints) {
					continue
				}
				key := [2]uint16{min(ja, jb), max(ja, jb)}
				h, ok := hops[key]
				if !ok {
					h = jointHops(info.Joints, int(key[0]), int(key[1]))
					hops[key] = h
					side[key] = h >= bleedHops && sideBySide(info.Joints, int(key[0]), int(key[1]))
				}
				if h >= bleedHops && !side[key] {
					pairs[key]++
					far = true
				}
			}
		}
		if far {
			bled++
		}
	}
	if bled == 0 || float64(bled) < bleedShare*float64(len(s.pos)) {
		return
	}
	var worst [2]uint16
	most := 0
	for k, n := range pairs {
		if n > most || (n == most && (k[0] < worst[0] || (k[0] == worst[0] && k[1] < worst[1]))) {
			worst, most = k, n
		}
	}
	in.add(r.object, field, diag.Warning, diag.CodeSkinWeightBleed,
		fmt.Sprintf("%d of the %d vertices of skin %q of %q are weighted at least %g to two joints %d or more bones apart, most often %s and %s (%d vertices, %d bones apart), so moving one drags the other's part of the mesh",
			bled, len(s.pos), info.Name, r.object, bleedWeight, bleedHops, info.Joints[worst[0]].ID, info.Joints[worst[1]].ID, most, hops[worst]),
		"weight those vertices to the bones beside them; kiln rig weights an unskinned mesh by distance through the mesh, which keeps limbs that touch apart")
}

func (in *inspector) jointsOutside(r *skinRec, info SkinInfo, field string, s skinSurface) {
	if len(s.tris) == 0 {
		return
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for _, p := range s.pos {
		for a := range 3 {
			lo[a], hi[a] = math.Min(lo[a], p[a]), math.Max(hi[a], p[a])
		}
	}
	tol := jointOutsideShare * math.Max(hi[0]-lo[0], math.Max(hi[1]-lo[1], hi[2]-lo[2]))
	sk := r.skin
	type outside struct {
		joint int
		dist  float64
	}
	found := make([]outside, len(sk.Joints))
	var wg sync.WaitGroup
	for i := range sk.Joints {
		found[i].joint = -1
		if i >= len(info.Joints) || info.Joints[i].Vertices == 0 || i >= len(sk.InverseBind) {
			continue
		}
		m, ok := sk.InverseBind[i].Inverse()
		if !ok {
			continue
		}
		jp := m.TransformPoint(vec3f([3]float64{}))
		p := [3]float64{float64(jp.X), float64(jp.Y), float64(jp.Z)}
		wg.Go(func() {
			if math.Abs(windingNumber(p, s)) >= 0.5 {
				return
			}
			d := math.Inf(1)
			for _, t := range s.tris {
				d = math.Min(d, pointTriangleDist(p, s.pos[t[0]], s.pos[t[1]], s.pos[t[2]]))
			}
			if d > tol {
				found[i] = outside{i, d}
			}
		})
	}
	wg.Wait()
	var names []string
	worst := 0.0
	for _, o := range found {
		if o.joint >= 0 {
			names = append(names, info.Joints[o.joint].ID)
			worst = math.Max(worst, o.dist)
		}
	}
	if len(names) == 0 {
		return
	}
	slices.Sort(names)
	list := strings.Join(names, ", ")
	if len(names) > 12 {
		list = strings.Join(names[:12], ", ") + fmt.Sprintf(" and %d more", len(names)-12)
	}
	in.add(r.object, field, diag.Warning, diag.CodeSkinJointOutside,
		fmt.Sprintf("%d weighted joints of skin %q of %q sit outside the mesh they deform at bind pose, up to %.3g m from its surface: %s; a limb turns about its joint, so the mesh around it shears instead of bending", len(names), info.Name, r.object, worst, list),
		"move each joint inside the part it bends, at the centre of the crease; with kiln rig, set it with -landmark")
}

// windingNumber is the generalised winding number of s's triangles about p: the sum of their signed solid angles over 4π, near ±1 inside a closed mesh and near 0 outside, and robust to holes, overlapping shells and stray parts.
func windingNumber(p [3]float64, s skinSurface) float64 {
	var sum float64
	for _, t := range s.tris {
		a := sub3(s.pos[t[0]], p)
		b := sub3(s.pos[t[1]], p)
		c := sub3(s.pos[t[2]], p)
		la, lb, lc := norm3(a), norm3(b), norm3(c)
		num := dot3(a, cross3(b, c))
		den := la*lb*lc + dot3(a, b)*lc + dot3(b, c)*la + dot3(c, a)*lb
		sum += 2 * math.Atan2(num, den)
	}
	return sum / (4 * math.Pi)
}

// pointTriangleDist is the distance from p to triangle abc (Ericson, Real-Time Collision Detection 5.1.5).
func pointTriangleDist(p, a, b, c [3]float64) float64 {
	ab, ac, ap := sub3(b, a), sub3(c, a), sub3(p, a)
	d1, d2 := dot3(ab, ap), dot3(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return norm3(ap)
	}
	bp := sub3(p, b)
	d3, d4 := dot3(ab, bp), dot3(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return norm3(bp)
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		t := d1 / (d1 - d3)
		return norm3(sub3(p, add3(a, scale3(ab, t))))
	}
	cp := sub3(p, c)
	d5, d6 := dot3(ab, cp), dot3(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return norm3(cp)
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		t := d2 / (d2 - d6)
		return norm3(sub3(p, add3(a, scale3(ac, t))))
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		t := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return norm3(sub3(p, add3(b, scale3(sub3(c, b), t))))
	}
	den := 1 / (va + vb + vc)
	v, w := vb*den, vc*den
	return norm3(sub3(p, add3(a, add3(scale3(ab, v), scale3(ac, w)))))
}
