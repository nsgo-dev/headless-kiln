package authormorph

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
)

// DefaultClothBakeBodyThickness is the clearance in metres the cloth keeps from a -body's collision capsules.
const DefaultClothBakeBodyThickness = 0.01

// ClothBakeBodyStats reports how a bake followed an animated body.
type ClothBakeBodyStats struct {
	Clip      string   `json:"clip"`
	Duration  float64  `json:"duration"`
	Joints    int      `json:"joints"`
	Capsules  int      `json:"capsules"`
	PinJoints []string `json:"pinJoints"`
	Thickness float64  `json:"thickness"`
	// MaxPenetration is the deepest any free particle sits inside a capsule at a captured frame, in metres, not counting the thickness.
	MaxPenetration float64 `json:"maxPenetration"`
	// SkinOutside is the body's ClothBody.SkinOutside: how far the posed skin leaves the capsules, which the thickness should exceed for the cloth to clear the skin.
	SkinOutside float64 `json:"skinOutside"`
}

// clothBodyDriver poses a ClothBody between two of its frames: the capsules the free particles collide with, and the targets of the pinned particles, each fixed to one joint.
type clothBodyDriver struct {
	body      *sceneclothproxy.ClothBody
	thickness float64
	pinJoint  []int        // per particle: the joint a pinned particle follows, -1 for free particles
	pinRest   [][3]float64 // the particles' rest positions
	pins      [][3]float64 // the pinned particles' current targets
	capA      [][3]float64 // the capsules' current ends
	capB      [][3]float64
}

// newClothBodyDriver binds every pinned particle (invMass 0) to pinJoint, or when it is empty to the heaviest joint of the body's nearest skin vertex.
func newClothBodyDriver(body *sceneclothproxy.ClothBody, rest [][3]float64, invMass []float64, pinJoint string, thickness float64) (*clothBodyDriver, error) {
	if len(body.Delta) != len(body.Times) || len(body.Times) == 0 {
		return nil, errors.New("clothbake: the body has no sampled frames")
	}
	d := &clothBodyDriver{
		body:      body,
		thickness: thickness,
		pinJoint:  make([]int, len(rest)),
		pinRest:   rest,
		pins:      slices.Clone(rest),
		capA:      make([][3]float64, len(body.Capsules)),
		capB:      make([][3]float64, len(body.Capsules)),
	}
	fixed := -1
	if pinJoint != "" {
		fixed = slices.Index(body.Joints, pinJoint)
		if fixed < 0 {
			return nil, fmt.Errorf("clothbake: -pin-joint %q is not a joint of the body (joints: %v)", pinJoint, body.Joints)
		}
	}
	for i := range rest {
		d.pinJoint[i] = -1
		if invMass[i] != 0 {
			continue
		}
		if fixed >= 0 {
			d.pinJoint[i] = fixed
			continue
		}
		best, bestD := -1, math.Inf(1)
		for v, p := range body.Verts {
			if body.VertJoint[v] < 0 {
				continue
			}
			dx, dy, dz := p[0]-rest[i][0], p[1]-rest[i][1], p[2]-rest[i][2]
			if dd := dx*dx + dy*dy + dz*dz; dd < bestD {
				best, bestD = v, dd
			}
		}
		if best < 0 {
			return nil, errors.New("clothbake: the body has no skinned vertices to pin the cloth to")
		}
		d.pinJoint[i] = body.VertJoint[best]
	}
	return d, nil
}

// pinJointNames lists the joints the pinned particles follow, sorted.
func (d *clothBodyDriver) pinJointNames() []string {
	var names []string
	for _, j := range d.pinJoint {
		if j >= 0 && !slices.Contains(names, d.body.Joints[j]) {
			names = append(names, d.body.Joints[j])
		}
	}
	slices.Sort(names)
	return names
}

func (d *clothBodyDriver) delta(frame, joint int) sceneclothproxy.ClothBodyXf {
	if frame < 0 {
		return sceneclothproxy.ClothBodyIdentity
	}
	return d.body.Delta[frame][joint]
}

// at poses the body u of the way from frame from to frame to, where frame -1 is the rest pose; at u == 1 it is exactly frame to.
func (d *clothBodyDriver) at(from, to int, u float64) {
	lerp := func(a, b [3]float64) [3]float64 {
		if u >= 1 {
			return b
		}
		return [3]float64{(1-u)*a[0] + u*b[0], (1-u)*a[1] + u*b[1], (1-u)*a[2] + u*b[2]}
	}
	for ci, c := range d.body.Capsules {
		x0, x1 := d.delta(from, c.Joint), d.delta(to, c.Joint)
		d.capA[ci] = lerp(x0.Apply(c.A), x1.Apply(c.A))
		d.capB[ci] = lerp(x0.Apply(c.B), x1.Apply(c.B))
	}
	for i, j := range d.pinJoint {
		if j >= 0 {
			d.pins[i] = lerp(d.delta(from, j).Apply(d.pinRest[i]), d.delta(to, j).Apply(d.pinRest[i]))
		}
	}
}

// collide pushes every free particle out of the posed capsules to their radius plus the thickness.
func (d *clothBodyDriver) collide(pos [][3]float64, invMass []float64) {
	for i := range pos {
		if invMass[i] == 0 {
			continue
		}
		for ci, c := range d.body.Capsules {
			reach := c.Radius + d.thickness
			q := sceneclothproxy.ClothBodyClosestOnSegment(pos[i], d.capA[ci], d.capB[ci])
			off := [3]float64{pos[i][0] - q[0], pos[i][1] - q[1], pos[i][2] - q[2]}
			l2 := off[0]*off[0] + off[1]*off[1] + off[2]*off[2]
			if l2 >= reach*reach {
				continue
			}
			l := math.Sqrt(l2)
			if l < 1e-9 {
				// The particle sits on the bone: push it out along +Z, a fixed direction that keeps the bake deterministic.
				off, l = [3]float64{0, 0, 1}, 1
			}
			s := reach / l
			pos[i] = [3]float64{q[0] + off[0]*s, q[1] + off[1]*s, q[2] + off[2]*s}
		}
	}
}

// penetration returns how deep the deepest free particle sits inside a posed capsule, without the thickness.
func (d *clothBodyDriver) penetration(pos [][3]float64, invMass []float64) float64 {
	worst := 0.0
	for i := range pos {
		if invMass[i] == 0 {
			continue
		}
		for ci, c := range d.body.Capsules {
			if p := c.Radius - sceneclothproxy.ClothBodySegmentDist(pos[i], d.capA[ci], d.capB[ci]); p > worst {
				worst = p
			}
		}
	}
	return worst
}
