package sceneinspect

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

const (
	// tearTurn is how far skinTears turns each joint, in radians: as far as every joint of a limb turns in a clip, a clavicle and a neck too. A joint of the trunk, which carries more than a third of the others, turns only tearBend, as a spine does.
	tearTurn = math.Pi / 6
	tearBend = math.Pi / 12
	// tearStretch is how many times its longest edge a triangle may stretch before it shows.
	tearStretch = 2
	// tearShare is the share of a skin's vertices that must lie on stretched triangles for skin-weight-bleed.
	tearShare = 0.005
)

// skinTears turns every joint between the pairs of joints that share vertices, one at a time about each axis and either way, and returns how many of the triangles with a corner marked in far stretch past tearStretch, and which marked vertices those triangles hold. A wing's root or the armpit of a robe blends joints far apart in the hierarchy over so wide a stretch of skin that it bends as well as any joint; a hand that shares a hip's vertices does not.
func skinTears(s scenelod.InternalSkinSurface, joints []scenecore5.SkinJoint, pairs map[[2]uint16]int, far []bool) (triangles int, torn []bool) {
	var tris [][3]int32
	for _, t := range s.Tris {
		if far[t[0]] || far[t[1]] || far[t[2]] {
			tris = append(tris, t)
		}
	}
	turning := make([]bool, len(joints))
	for pair := range pairs {
		onPath(joints, int(pair[0]), int(pair[1]), turning)
	}
	torn = make([]bool, len(far))
	stretched := make([]bool, len(tris))
	under := make([]bool, len(joints))
	share := make([]float64, len(s.Pos))
	for j, on := range turning {
		if !on {
			continue
		}
		carried := 0
		for k := range joints {
			if under[k] = descends(joints, k, j); under[k] {
				carried++
			}
		}
		most := tearTurn
		if 3*carried > len(joints) {
			most = tearBend
		}
		for v := range s.Pos {
			share[v] = 0
			for k := range 4 {
				if i := int(s.Joints[v][k]); i < len(under) && under[i] {
					share[v] += float64(s.Weights[v][k])
				}
			}
		}
		c := joints[j].RestPos
		for axis := range 3 {
			for _, angle := range [2]float64{most, -most} {
				sin, cos := math.Sincos(angle)
				a, b := (axis+1)%3, (axis+2)%3
				posed := func(v int32) [3]float64 {
					p, w := s.Pos[v], share[v]
					x, y := p[a]-c[a], p[b]-c[b]
					p[a] += w * (float64(cos*x) - float64(sin*y) - x)
					p[b] += w * (float64(sin*x) + float64(cos*y) - y)
					return p
				}
				for i, t := range tris {
					if stretched[i] || share[t[0]] == share[t[1]] && share[t[1]] == share[t[2]] {
						continue
					}
					stretched[i] = longestSide(posed(t[0]), posed(t[1]), posed(t[2])) > tearStretch*longestSide(s.Pos[t[0]], s.Pos[t[1]], s.Pos[t[2]])
				}
			}
		}
	}
	for i, on := range stretched {
		if !on {
			continue
		}
		triangles++
		for _, v := range tris[i] {
			torn[v] = torn[v] || far[v]
		}
	}
	return triangles, torn
}

// onPath marks the joints whose turning moves one of a and b and not the other: both and their ancestors below the nearest they share.
func onPath(joints []scenecore5.SkinJoint, a, b int, on []bool) {
	for _, ends := range [2][2]int{{a, b}, {b, a}} {
		for j, n := ends[0], 0; j >= 0 && j < len(joints) && n <= len(joints); j, n = joints[j].Parent, n+1 {
			if descends(joints, ends[1], j) {
				break
			}
			on[j] = true
		}
	}
}

// descends reports whether joint j is a or hangs below it.
func descends(joints []scenecore5.SkinJoint, j, a int) bool {
	for n := 0; j >= 0 && j < len(joints) && n <= len(joints); j, n = joints[j].Parent, n+1 {
		if j == a {
			return true
		}
	}
	return false
}

func longestSide(a, b, c [3]float64) float64 {
	ab, bc, ca := scenecore3.Sub3(a, b), scenecore3.Sub3(b, c), scenecore3.Sub3(c, a)
	return math.Sqrt(max(scenecore3.Dot3(ab, ab), scenecore3.Dot3(bc, bc), scenecore3.Dot3(ca, ca)))
}
