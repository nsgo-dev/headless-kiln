package scenelod

import (
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// bleedWeight is the weight two joints must each carry on one vertex for skin-weight-bleed to count it, and bleedHops how many bones apart in the joint hierarchy they must be, so a vertex shared by the forearm and the spine (three apart) counts and one blending across a single joint does not. bleedShare is the share of the skin's vertices that must bleed before it is reported, so the few vertices deep in an armpit or a crotch that blend three bones do not.
const (
	BleedWeight = 0.1
	BleedHops   = 3
	BleedShare  = 0.005
)

// sideBySideSpan is the widest angle about their parent two neighbouring chains of a ring may be apart and still share the cloth between them (see sideBySide): halfway between the 90 degrees kiln rig's chains blend across, one sector left out between them, and the 135 degrees of two left out, which they do not, since a fitted chain hangs some degrees off its sector's angle.
const sideBySideSpan = 5 * math.Pi / 8

// jointOutsideShare is how far outside the mesh, as a share of its largest extent, a weighted joint may sit before skin-joint-outside reports it, so a joint placed on the surface of a thin part is not.
const JointOutsideShare = 0.02

// skinSurface is the bind-space geometry of a skin: every vertex of its visible skinned parts, their normalised weights and their triangles.
type InternalSkinSurface struct {
	Pos     [][3]float64 `json:"-" yaml:"-" xml:"-"`
	Joints  [][4]uint16
	Weights [][4]float32 `json:"-" yaml:"-" xml:"-"`
	Tris    [][3]int32
}

func GatherSkinSurface(r *scenecore3.SkinRec) InternalSkinSurface {
	var s InternalSkinSurface
	for _, d := range r.Draws {
		if d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			n := len(p.Mesh.Positions)
			if p.Skin == nil || len(p.Skin.Joints) != n || len(p.Skin.Weights) != n {
				continue
			}
			at := int32(len(s.Pos))
			for v, q := range p.Mesh.Positions {
				s.Pos = append(s.Pos, [3]float64{float64(q.X), float64(q.Y), float64(q.Z)})
				w := render3d.NormalizeSkinWeights(p.Skin.Weights[v])
				s.Joints = append(s.Joints, p.Skin.Joints[v])
				s.Weights = append(s.Weights, [4]float32{w.X, w.Y, w.Z, w.W})
			}
			idx := p.Mesh.Indices
			if len(idx) == 0 {
				for t := 0; t+2 < n; t += 3 {
					s.Tris = append(s.Tris, [3]int32{at + int32(t), at + int32(t+1), at + int32(t+2)})
				}
			}
			for t := 0; t+2 < len(idx); t += 3 {
				if int(idx[t]) < n && int(idx[t+1]) < n && int(idx[t+2]) < n {
					s.Tris = append(s.Tris, [3]int32{at + int32(idx[t]), at + int32(idx[t+1]), at + int32(idx[t+2])})
				}
			}
		}
	}
	return s
}

// jointHops returns the number of bones between joints a and b of joints, through their nearest common ancestor, or through a virtual root above every root joint when they have none. A joint at its parent's place, such as a helper joint over a skirt chain's root, is no bone, so it adds no hop.
func JointHops(joints []scenecore5.SkinJoint, a, b int) int {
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
func coincident(a, b scenecore5.SkinJoint) bool {
	p, q := a.RestPos, b.RestPos
	return math.Abs(p[0]-q[0])+math.Abs(p[1]-q[1])+math.Abs(p[2]-q[2]) < 1e-4
}

// sideBySide reports whether joints a and b are the same link of two neighbouring chains of a ring hanging from one joint, as kiln rig's skirt and hair chains are: the chains' roots, the children of their nearest common ancestor the two descend from, have names that differ only in their digits, as Skirt0_0 and Skirt1_0 do; a and b are as many bones below it give or take one; and, by angle about the vertical through the ancestor, the two chains are at most sideBySideSpan apart with no other like-named chain hanging under it between them, a lock standing up out of the hair not being one of the ring's. Cloth between two such chains is meant to blend them, even across a sector the ring leaves out, whereas two hands or two feet hang from differently named limbs, and chains across the ring from each other share nothing.
func SideBySide(joints []scenecore5.SkinJoint, a, b int) bool {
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
			// hangs marks the chains with a joint below their root; a lock standing up out of the hair, as kiln rig's Hair9 does, has none and is not one of the ring's chains.
			hangs := map[int]bool{}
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
				if k != top && p[1] < joints[top].RestPos[1] {
					hangs[top] = true
				}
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
				if c == sa.child || c == prev || !hangs[c] {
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

// windingNumber is the generalised winding number of s's triangles about p: the sum of their signed solid angles over 4π, near ±1 inside a closed mesh and near 0 outside, and robust to holes, overlapping shells and stray parts.
func WindingNumber(p [3]float64, s InternalSkinSurface) float64 {
	var sum float64
	for _, t := range s.Tris {
		a := scenecore3.Sub3(s.Pos[t[0]], p)
		b := scenecore3.Sub3(s.Pos[t[1]], p)
		c := scenecore3.Sub3(s.Pos[t[2]], p)
		la, lb, lc := scenesculpt.Norm3(a), scenesculpt.Norm3(b), scenesculpt.Norm3(c)
		num := scenecore3.Dot3(a, scenecore3.Cross3(b, c))
		den := la*lb*lc + scenecore3.Dot3(a, b)*lc + scenecore3.Dot3(b, c)*la + scenecore3.Dot3(c, a)*lb
		sum += 2 * math.Atan2(num, den)
	}
	return sum / (4 * math.Pi)
}

// pointTriangleDist is the distance from p to triangle abc (Ericson, Real-Time Collision Detection 5.1.5).
func PointTriangleDist(p, a, b, c [3]float64) float64 {
	ab, ac, ap := scenecore3.Sub3(b, a), scenecore3.Sub3(c, a), scenecore3.Sub3(p, a)
	d1, d2 := scenecore3.Dot3(ab, ap), scenecore3.Dot3(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return scenesculpt.Norm3(ap)
	}
	bp := scenecore3.Sub3(p, b)
	d3, d4 := scenecore3.Dot3(ab, bp), scenecore3.Dot3(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return scenesculpt.Norm3(bp)
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		t := d1 / (d1 - d3)
		return scenesculpt.Norm3(scenecore3.Sub3(p, scenecore1.Add3(a, scenesculpt.Scale3(ab, t))))
	}
	cp := scenecore3.Sub3(p, c)
	d5, d6 := scenecore3.Dot3(ab, cp), scenecore3.Dot3(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return scenesculpt.Norm3(cp)
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		t := d2 / (d2 - d6)
		return scenesculpt.Norm3(scenecore3.Sub3(p, scenecore1.Add3(a, scenesculpt.Scale3(ac, t))))
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		t := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return scenesculpt.Norm3(scenecore3.Sub3(p, scenecore1.Add3(b, scenesculpt.Scale3(scenecore3.Sub3(c, b), t))))
	}
	den := 1 / (va + vb + vc)
	v, w := vb*den, vc*den
	return scenesculpt.Norm3(scenecore3.Sub3(p, scenecore1.Add3(a, scenecore1.Add3(scenesculpt.Scale3(ab, v), scenesculpt.Scale3(ac, w)))))
}
