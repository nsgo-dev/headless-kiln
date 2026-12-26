package scenewaterbody

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// The ranges of MechSpec's part scales and of its round parts' sides.
const (
	MinMechScale       = 0.4
	MinMechWeaponScale = 0.3
	MaxMechScale       = 2.5
	MinMechSegments    = 8
	MaxMechSegments    = 48
)

// mechProportions is how a mech differs from its type's own build.
type mechProportions struct {
	torsoWidth, legLength, armLength, weaponScale float64
	torsoYaw                                      float64
	segments                                      int
}

func resolveMechProportions(spec MechSpec, weapons string) (mechProportions, error) {
	p := mechProportions{torsoYaw: spec.TorsoYaw, segments: spec.Segments}
	for _, s := range []struct {
		name       string
		value, min float64
		to         *float64
	}{
		{"torso width", spec.TorsoWidth, MinMechScale, &p.torsoWidth},
		{"leg length", spec.LegLength, MinMechScale, &p.legLength},
		{"arm length", spec.ArmLength, MinMechScale, &p.armLength},
		{"weapon scale", spec.WeaponScale, MinMechWeaponScale, &p.weaponScale},
	} {
		*s.to = s.value
		if s.value == 0 {
			*s.to = 1
		} else if !(s.value >= s.min && s.value <= MaxMechScale) {
			return mechProportions{}, fmt.Errorf("scene: mech %s must be a factor of %g to %g, got %v", s.name, s.min, MaxMechScale, s.value)
		}
	}
	if p.weaponScale != 1 && weapons == MechWeaponsUnarmed {
		return mechProportions{}, fmt.Errorf("scene: an unarmed mech has no weapons to scale")
	}
	if math.IsNaN(p.torsoYaw) || math.IsInf(p.torsoYaw, 0) {
		return mechProportions{}, fmt.Errorf("scene: mech torso yaw must be finite, got %v", spec.TorsoYaw)
	}
	if p.segments != 0 && (p.segments < MinMechSegments || p.segments > MaxMechSegments) {
		return mechProportions{}, fmt.Errorf("scene: mech segments must be between %d and %d, got %d", MinMechSegments, MaxMechSegments, p.segments)
	}
	return p, nil
}

// applyProportions scales the parts of the mech in its own units, before mechNormalizeAndGround gives it its height. A spider's legs, which reach outwards, grow in every direction; the others only in length.
func (a *mechAssembly) applyProportions(p mechProportions, spider bool) {
	for _, n := range a.nodes {
		if p.weaponScale != 1 {
			for _, w := range n.builders.weapons {
				for i, slot := range n.builders.mechSlots() {
					slot.scale(w.start[i], w.end[i], w.pivot, [3]float64{p.weaponScale, p.weaponScale, p.weaponScale})
				}
			}
		}
		if n.parent == "mech_torso" {
			n.localPos[0] *= p.torsoWidth
		}
		by := [3]float64{1, 1, 1}
		switch {
		case n.name == "mech_torso":
			by[0] = p.torsoWidth
		case strings.HasPrefix(n.name, "mech_arm"):
			by[1], by[2] = p.armLength, p.armLength
		case strings.HasPrefix(n.name, "mech_leg") && spider:
			by = [3]float64{p.legLength, p.legLength, p.legLength}
		case strings.HasPrefix(n.name, "mech_leg"):
			by[1] = p.legLength
		}
		if by != [3]float64{1, 1, 1} {
			for _, slot := range n.builders.mechSlots() {
				slot.scale(0, len(slot.Pos), [3]float64{}, by)
			}
		}
	}
}

// mechWeaponPart is one weapon of a node: its vertices in each material's builder, and the point it is mounted at.
type mechWeaponPart struct {
	start, end [5]int
	pivot      [3]float64
}

// weapon starts a weapon mounted at pivot; the function it returns ends it.
func (p *mechPartBuilders) weapon(pivot [3]float64) (end func()) {
	count := func() (n [5]int) {
		for i, slot := range p.mechSlots() {
			n[i] = len(slot.Pos)
		}
		return n
	}
	start := count()
	return func() {
		p.weapons = append(p.weapons, mechWeaponPart{start: start, end: count(), pivot: pivot})
	}
}

// mechMeshBuilder builds one material's mesh of a mech node, with segments sides, when set, on each round part. Parts of fewer than 8 sides are faceted by design and keep them.
type mechMeshBuilder struct {
	sceneprop.VehicleMeshBuilder
	segments int
}

func (b *mechMeshBuilder) sides(segs int) int {
	if b.segments == 0 || segs < 8 {
		return segs
	}
	return b.segments
}

func (b *mechMeshBuilder) AddCylinder(cx, cz, y0, y1, r float64, segs int) {
	b.VehicleMeshBuilder.AddCylinder(cx, cz, y0, y1, r, b.sides(segs))
}

func (b *mechMeshBuilder) AddCylinderAxis(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	b.VehicleMeshBuilder.AddCylinderAxis(p0, p1, r0, r1, b.sides(segs), cap0, cap1)
}

func (b *mechMeshBuilder) AddMirroredCylinderAxis(p0, p1 [3]float64, r0, r1 float64, segs int, cap0, cap1 bool) {
	b.VehicleMeshBuilder.AddMirroredCylinderAxis(p0, p1, r0, r1, b.sides(segs), cap0, cap1)
}

func (b *mechMeshBuilder) AddUVSphere(center [3]float64, rx, ry, rz float64, latSegs, lonSegs int) {
	if b.segments != 0 {
		latSegs, lonSegs = max(4, b.segments/2), b.segments
	}
	b.VehicleMeshBuilder.AddUVSphere(center, rx, ry, rz, latSegs, lonSegs)
}

// scale scales the vertices from start up to end around pivot by a factor per axis.
func (b *mechMeshBuilder) scale(start, end int, pivot, by [3]float64) {
	for i := start; i < end; i++ {
		p, n := b.Pos[i], b.Nrm[i]
		b.Pos[i] = math3d.Vec3{
			X: float32(pivot[0] + (float64(p.X)-pivot[0])*by[0]),
			Y: float32(pivot[1] + (float64(p.Y)-pivot[1])*by[1]),
			Z: float32(pivot[2] + (float64(p.Z)-pivot[2])*by[2]),
		}
		// A normal scales by the inverse.
		x, y, z := float64(n.X)/by[0], float64(n.Y)/by[1], float64(n.Z)/by[2]
		if l := math.Sqrt(x*x + y*y + z*z); l > 0 {
			b.Nrm[i] = math3d.Vec3{X: float32(x / l), Y: float32(y / l), Z: float32(z / l)}
		}
	}
}
