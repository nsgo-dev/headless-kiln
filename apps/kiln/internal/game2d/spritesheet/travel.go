package spritesheet

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
)

// clipTravel returns how far clip carries its figure in one round, as a walk with root motion does: the way from its first pose to its last, when that is all that differs between them. A clip that ends where it starts, or in another pose, has none.
func clipTravel(b *scenemodel.Built, clip *animimport.Clip) math3d.Vec3 {
	var first, last []math3d.Vec3
	clip.Pose(0)
	if err := scenecore7.VisitPositions(b, "", func(p math3d.Vec3) { first = append(first, p) }); err != nil {
		return math3d.Vec3{}
	}
	clip.Pose(clip.Length())
	err := scenecore7.VisitPositions(b, "", func(p math3d.Vec3) { last = append(last, p) })
	clip.Reset()
	if err != nil || len(first) == 0 || len(first) != len(last) {
		return math3d.Vec3{}
	}
	lo, hi := first[0], first[0]
	var far math3d.Vec3
	for i, p := range first {
		lo = math3d.Vec3{X: min(lo.X, p.X), Y: min(lo.Y, p.Y), Z: min(lo.Z, p.Z)}
		hi = math3d.Vec3{X: max(hi.X, p.X), Y: max(hi.Y, p.Y), Z: max(hi.Z, p.Z)}
		if d := last[i].Sub(p); d.Len() > far.Len() {
			far = d
		}
	}
	size := hi.Sub(lo).Len()
	if far.Len() < 0.01*size {
		return math3d.Vec3{}
	}
	// What does not travel, such as a floor, stands still, and all else goes the same way.
	along := 0
	for i, p := range first {
		switch d := last[i].Sub(p); {
		case d.Sub(far).Len() < 0.02*size:
			along++
		case d.Len() > 0.01*size:
			return math3d.Vec3{}
		}
	}
	if 2*along < len(first) && along < 100 {
		return math3d.Vec3{}
	}
	return far
}

// moved returns cams moved by d, themselves when it is nothing.
func moved(cams []*scene3d.Camera, d math3d.Vec3) []*scene3d.Camera {
	if d == (math3d.Vec3{}) {
		return cams
	}
	out := make([]*scene3d.Camera, len(cams))
	for i, c := range cams {
		m := *c
		m.Pos = m.Pos.Add(d)
		out[i] = &m
	}
	return out
}
