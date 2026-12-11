package scene

import (
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// OrbitLights replaces b's visible lights with copies on nodes of their own, at the lights' world placement, and returns turn, which swings every copy by angle radians about the vertical axis through center, and restore, which puts b's lights back. A turntable that turns the lights with its camera shows each side of the model lit as its first frame shows the front, instead of turning the back toward the dark.
func OrbitLights(b *scenemodel.Built, center math3d.Vec3) (turn func(angle float32), restore func()) {
	if b == nil {
		return func(float32) {}, func() {}
	}
	orig := b.Lights
	type placed struct {
		node  *scene3d.Node
		world math3d.Transform
	}
	var copies []placed
	lights := make([]*scenemodel.Light, 0, len(orig))
	for _, l := range orig {
		if l == nil || l.Node == nil || !l.Node.EffectiveVisible() || !l.Node.EffectiveEnabled() {
			continue
		}
		cp := *l
		cp.Node = scene3d.NewNode(l.Node.Name)
		wt := l.Node.WorldTransform()
		cp.Node.SetLocal(wt)
		copies = append(copies, placed{cp.Node, wt})
		lights = append(lights, &cp)
	}
	b.Lights = lights
	turn = func(angle float32) {
		q := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, angle)
		for _, c := range copies {
			t := c.world
			t.Pos = center.Add(q.RotateVec3(c.world.Pos.Sub(center)))
			t.Rot = q.Mul(c.world.Rot)
			c.node.SetLocal(t)
		}
	}
	return turn, func() { b.Lights = orig }
}

// HasCharacterParts reports whether the drawables under the object root (every drawable when root is "") include a skinned or toon-shaded part: the models kiln turntable lights from the camera by default, since a character is judged from every side by the same key light and toon bands put whatever faces away from a fixed light in the darkest band.
func HasCharacterParts(b *scenemodel.Built, root string) bool {
	if b == nil {
		return false
	}
	var rootNode *scene3d.Node
	if root != "" {
		if rootNode = b.Objects[root]; rootNode == nil {
			return false
		}
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		if rootNode != nil && !isDescendantOrSelf(d.Node, rootNode) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if partSkinned(d, p) || p.Material.Shading == scenemodel.MaterialToon {
				return true
			}
		}
	}
	return false
}
