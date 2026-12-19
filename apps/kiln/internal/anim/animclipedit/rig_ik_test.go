package animclipedit

import (
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func evalBakedJointWorld(t *testing.T, doc *gltf.Document, anFrames [][]math3d.Transform, joint int, frame int) math3d.Transform {
	t.Helper()
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		t.Fatal(err)
	}
	rp := NewRigPose(rig)
	return rp.Globals(anFrames[frame])[joint]
}
