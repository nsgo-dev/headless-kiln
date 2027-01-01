package scenecore2

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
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

// TurnModel returns turn, which swings everything b draws by angle radians about the vertical axis through center, away from how it stands now, and restore, which turns it back. Lights, sky and camera stay, as in a studio with a turntable. A camera that circles the model by angle sees it as one that stands still while the model turns by -angle.
func TurnModel(b *scenemodel.Built, center math3d.Vec3) (turn func(angle float32), restore func()) {
	if b == nil {
		return func(float32) {}, func() {}
	}
	type placed struct {
		node  *scene3d.Node
		world math3d.Transform
	}
	var roots []placed
	seen := map[*scene3d.Node]bool{}
	add := func(n *scene3d.Node) {
		if n == nil {
			return
		}
		for n.Parent() != nil {
			n = n.Parent()
		}
		if !seen[n] {
			seen[n] = true
			roots = append(roots, placed{n, n.WorldTransform()})
		}
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		add(d.Node)
		if d.Skin != nil {
			for _, j := range d.Skin.Joints {
				add(j)
			}
		}
	}
	place := func(at func(placed) math3d.Transform) {
		for _, r := range roots {
			r.node.SetLocal(at(r))
		}
	}
	turn = func(angle float32) {
		q := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, angle)
		place(func(r placed) math3d.Transform {
			t := r.world
			t.Pos, t.Rot = center.Add(q.RotateVec3(t.Pos.Sub(center))), q.Mul(t.Rot)
			return t
		})
	}
	return turn, func() { place(func(r placed) math3d.Transform { return r.world }) }
}
