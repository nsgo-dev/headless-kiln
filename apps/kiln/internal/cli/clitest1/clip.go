package clitest1

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
)

// clipJoints are the joints of kiln init -template skinned's rig.
var ClipJoints = []string{"pelvis", "spine", "head", "upperarm_l", "upperarm_r", "thigh_l", "shin_l", "foot_l", "thigh_r", "shin_r", "foot_r"}

// groundContact poses every frame of c and returns how far a vertex of the hero's skin within 5 mm of the ground drifts horizontally while it stays there, and the lowest any vertex goes.
func GroundContact(t *testing.T, sc *sceneclothedit1.Scene, c *animimport.Clip) (slip, low float64) {
	t.Helper()
	type plant struct{ x, z float64 }
	planted := map[int]plant{}
	nverts := -1
	low = math.Inf(1)
	for n := 1; n <= c.Frames; n++ {
		c.Pose(c.Time(n))
		var verts [][3]float64
		for _, m := range sceneclothedit3.WorldMeshes(sc) {
			if m.Object == "hero" {
				verts = m.Verts
			}
		}
		if len(verts) != nverts {
			planted, nverts = map[int]plant{}, len(verts)
		}
		next := map[int]plant{}
		for i, v := range verts {
			low = min(low, v[1])
			if math.Abs(v[1]) > 5e-3 {
				continue
			}
			p, ok := planted[i]
			if !ok {
				p = plant{v[0], v[2]}
			}
			slip = max(slip, math.Hypot(v[0]-p.x, v[2]-p.z))
			next[i] = p
		}
		planted = next
	}
	c.Reset()
	return slip, low
}
