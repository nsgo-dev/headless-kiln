package scenemesh

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// vrmLookAt aims the eyes by the eye joints when the model has both, else by the look expressions from a point between the eyes: forward of the head joint and up from it by the share of the head's height anime eyes sit at. It is nil when the model has neither.
func VrmLookAt(b *scenemodel.Built, sk *scenemodel.Skin, preset map[string]any) map[string]any {
	var head, neck [3]float64
	for _, j := range sk.Joints {
		if j != nil && j.Name == "Head" {
			head = scenelod.SceneJointWorld(j.WorldMatrix())
		}
		if j != nil && j.Name == "Neck" {
			neck = scenelod.SceneJointWorld(j.WorldMatrix())
		}
	}
	// Eyes with joints of their own turn by those joints.
	var eyes [2][3]float64
	found := 0
	for _, j := range sk.Joints {
		if j != nil && (j.Name == scenecore1.RightEyeJoint || j.Name == scenecore1.LeftEyeJoint) {
			k := 0
			if j.Name == scenecore1.LeftEyeJoint {
				k = 1
			}
			eyes[k] = scenelod.SceneJointWorld(j.WorldMatrix())
			found |= 1 << k
		}
	}
	if found == 3 {
		turn := func(deg float64) map[string]any { return map[string]any{"inputMaxValue": 90.0, "outputScale": deg} }
		mid := [3]float64{(eyes[0][0]+eyes[1][0])/2 - head[0], (eyes[0][1]+eyes[1][1])/2 - head[1], (eyes[0][2]+eyes[1][2])/2 - head[2]}
		// A face parts template's flat eyes need only a few degrees to turn the iris across the opening; a round eyeball turns as far as a person's comfortably do before the head follows, less toward the nose than away from it.
		inner, outer, down, up := 20.0, 25.0, 20.0, 15.0
		if slices.ContainsFunc(b.Drawables, func(d *scenemodel.Drawable) bool {
			return d != nil && d.Node != nil && scenecore4.IsFacePartsName(d.Node.Name)
		}) {
			inner, outer, down, up = 8, 8, 6, 6
		}
		return map[string]any{
			"type":                    "bone",
			"offsetFromHeadBone":      []float64{scenelod.R6s(mid[0]), scenelod.R6s(mid[1]), scenelod.R6s(mid[2])},
			"rangeMapHorizontalInner": turn(inner),
			"rangeMapHorizontalOuter": turn(outer),
			"rangeMapVerticalDown":    turn(down),
			"rangeMapVerticalUp":      turn(up),
		}
	}
	if preset["lookLeft"] == nil && preset["lookUp"] == nil {
		return nil
	}
	box, ok := RestWorldBounds(b)
	if !ok {
		return nil
	}
	top := float64(box.Max.Y)
	up := 0.25 * (top - neck[1])
	if head[1] > neck[1] {
		up = math.Max(0, neck[1]+0.5*(top-neck[1])-head[1])
	}
	rng := func(deg float64) map[string]any { return map[string]any{"inputMaxValue": deg, "outputScale": 1.0} }
	return map[string]any{
		"type":                    "expression",
		"offsetFromHeadBone":      []float64{0, scenelod.R6s(up), scenelod.R6s(0.25 * (top - neck[1]))},
		"rangeMapHorizontalInner": rng(90),
		"rangeMapHorizontalOuter": rng(90),
		"rangeMapVerticalDown":    rng(90),
		"rangeMapVerticalUp":      rng(90),
	}
}
