package animbvh

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

// unscaleRootTravel undoes the rest-height scale anim3d puts on the root joint's travel: each translation key is turned back into model space, its offset from the root's rest position divided by scale, and turned back into the root's parent's space.
func unscaleRootTravel(an *scenecore4.GLBNodeAnimation, rig *anim3d.Rig, root int, scale float32) error {
	if root < 0 || scale == 1 || scale == 0 {
		return nil
	}
	rp := animclipedit.NewRigPose(rig)
	frames, err := ClipFrames(rp, *an)
	if err != nil {
		return err
	}
	rest := rp.RestG[root].Pos
	for ci := range an.Channels {
		ch := &an.Channels[ci]
		if ch.Node != root || ch.Path != "translation" {
			continue
		}
		for k, f := range frames {
			parent := rp.ParentG(rp.Globals(f), root)
			world := parent.TransformPoint(f[root].Pos)
			p := parent.Inverse().TransformPoint(rest.Add(world.Sub(rest).Scale(1 / scale)))
			ch.Values[3*k], ch.Values[3*k+1], ch.Values[3*k+2] = p.X, p.Y, p.Z
		}
	}
	return nil
}
