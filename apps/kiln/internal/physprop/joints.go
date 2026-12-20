package physprop

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/physprop/physjoints"
)

// The joints file format lives in physjoints, which kiln spec describes without importing the analysis; these names keep it part of this package's API.
type (
	Motor     = physjoints.Motor
	Spring    = physjoints.Spring
	Break     = physjoints.Break
	Vec       = physjoints.Vec
	JointSpec = physjoints.JointSpec
)

// Joint types.
const (
	Hinge  = physjoints.Hinge
	Slider = physjoints.Slider
	Fixed  = physjoints.Fixed
)

// JointTypes lists the joint types in the order they are documented.
var JointTypes = physjoints.JointTypes

// ParseJointFlag parses one -joint value; see physjoints.ParseJointFlag.
func ParseJointFlag(s string) (JointSpec, error) { return physjoints.ParseJointFlag(s) }

// ParseJointsFile parses a joints file; see physjoints.ParseJointsFile.
func ParseJointsFile(data []byte) ([]JointSpec, error) { return physjoints.ParseJointsFile(data) }

func finite(vs ...float64) bool {
	for _, v := range vs {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return false
		}
	}
	return true
}

// autoHinge is the hinge axis and pivot read from a body's bounding box in its node's axes: frame holds the node's world rotation columns, points the body's world corners and com its centre of mass. It classifies the slab by its thinnest extent: upright and at least as tall as wide is a door, hinged on the vertical edge away from its handle (the side its centre of mass leans to) and opening toward the face that looks most along +Z; upright and wider than tall is a sign hanging from its top edge and swinging toward +Z; lying flat is a lid, trapdoor or lowered drawbridge, hinged on its back (-Z) edge and opening upward. Positive angles open it.
func autoHinge(frame [3]cadcore.Vec3, points []cadcore.Vec3, com cadcore.Vec3) (axis, pivot cadcore.Vec3, kind, confidence string) {
	var lo, hi [3]float64
	for i := range 3 {
		lo[i], hi[i] = math.Inf(1), math.Inf(-1)
	}
	for _, p := range points {
		for i := range 3 {
			d := p.Dot(frame[i])
			lo[i], hi[i] = min(lo[i], d), max(hi[i], d)
		}
	}
	ext := [3]float64{hi[0] - lo[0], hi[1] - lo[1], hi[2] - lo[2]}
	mid := [3]float64{(lo[0] + hi[0]) / 2, (lo[1] + hi[1]) / 2, (lo[2] + hi[2]) / 2}
	at := func(c [3]float64) cadcore.Vec3 {
		return frame[0].Scale(c[0]).Add(frame[1].Scale(c[1])).Add(frame[2].Scale(c[2]))
	}
	thin := 0
	for i := 1; i < 3; i++ {
		if ext[i] < ext[thin] {
			thin = i
		}
	}
	a, b := (thin+1)%3, (thin+2)%3
	up := cadcore.Vec3{Y: 1}
	confidence = "high"
	if ext[thin] > 0.35*min(ext[a], ext[b]) {
		confidence = "low"
	}
	// orient returns the axis direction for which a positive turn moves the free edge, d from the hinge, along open.
	orient := func(axis, d, open cadcore.Vec3) cadcore.Vec3 {
		if axis.Cross(d).Dot(open) < 0 {
			return axis.Scale(-1)
		}
		return axis
	}
	c := mid
	if math.Abs(frame[thin].Dot(up)) >= math.Max(math.Abs(frame[a].Dot(up)), math.Abs(frame[b].Dot(up))) {
		// Lying flat: hinge along the long axis that runs most across Z, on its -Z edge.
		h, across := a, b
		if math.Abs(frame[a].Dot(cadcore.Vec3{Z: 1})) > math.Abs(frame[b].Dot(cadcore.Vec3{Z: 1})) {
			h, across = b, a
		}
		toBack := frame[across]
		if toBack.Z > 0 || toBack.Z == 0 && toBack.X > 0 {
			toBack = toBack.Scale(-1)
		}
		// toBack points to -Z: the back edge is at lo or hi of across, whichever toBack reaches.
		if toBack.Dot(frame[across]) > 0 {
			c[across] = hi[across]
		} else {
			c[across] = lo[across]
		}
		return orient(frame[h], toBack.Scale(-1), up).Norm(), at(c), "lid", confidence
	}
	v, h := a, b
	if math.Abs(frame[b].Dot(up)) > math.Abs(frame[a].Dot(up)) {
		v, h = b, a
	}
	face := frame[thin]
	if face.Z < 0 || face.Z == 0 && face.X < 0 {
		face = face.Scale(-1)
	}
	if ext[v] >= ext[h] {
		// A door: the handle pulls the centre of mass toward the latch side, so the hinge is on the other.
		lean := com.Dot(frame[h]) - mid[h]
		toFree := frame[h]
		c[h] = lo[h]
		// With no handle to go by, the hinge takes the low side, so the choice does not hang on rounding.
		switch {
		case math.Abs(lean) < 0.005*ext[h]:
			confidence = "low"
		case lean < 0:
			c[h], toFree = hi[h], frame[h].Scale(-1)
		}
		vert := frame[v]
		if vert.Dot(up) < 0 {
			vert = vert.Scale(-1)
		}
		return orient(vert, toFree, face).Norm(), at(c), "door", confidence
	}
	// A sign hangs from its top edge.
	down := frame[v]
	if down.Dot(up) > 0 {
		down = down.Scale(-1)
	}
	if down.Dot(frame[v]) > 0 {
		c[v] = lo[v]
	} else {
		c[v] = hi[v]
	}
	return orient(frame[h], down, face).Norm(), at(c), "sign", confidence
}
