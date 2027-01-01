package scenecore8

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// turned is a scene of one mesh with these vertices on a node of its own.
func turned(points ...math3d.Vec3) *scenemodel.Built {
	node := scene3d.NewNode("thing")
	m := render3d.Mesh{Positions: points}
	for i := range len(points) - 2 {
		m.Indices = append(m.Indices, 0, uint32(i+1), uint32(i+2))
	}
	return &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": node}, Objects: map[string]*scene3d.Node{"thing": node}, Drawables: []*scenemodel.Drawable{{Node: node, Object: "thing", Parts: []scenemodel.Part{{Mesh: m}}}}}
}

// spread is the farthest p of b lies from the middle of cam's frame, as a share of its half, sideways and up.
func spread(b *scenemodel.Built, cam *scene3d.Camera, aspect float32) (x, up, down float64) {
	tanV := math.Tan(float64(cam.Projection.FOVY) / 2)
	tanH := tanV * float64(aspect)
	up, down = -1e9, -1e9
	_ = scenecore7.VisitPositions(b, "", func(p math3d.Vec3) {
		rel := p.Sub(cam.Pos)
		depth := float64(rel.Dot(cam.Forward()))
		x = max(x, math.Abs(float64(rel.Dot(cam.Right())))/(depth*tanH))
		y := float64(rel.Dot(cam.Up())) / (depth * tanV)
		up, down = max(up, y), max(down, -y)
	})
	return x, up, down
}

// TestFittedTurnCamera checks that the model stays in the frame through a whole turn, touches its edge at margin 1, lies in its middle, and fills it better than its bounding box.
func TestFittedTurnCamera(t *testing.T) {
	vase := []math3d.Vec3{{X: 0.06, Y: 0}, {X: -0.06, Y: 0}, {Z: 0.06, Y: 0}, {X: 0.15, Y: 0.2}, {X: -0.15, Y: 0.2}, {Z: 0.15, Y: 0.2}, {Z: -0.15, Y: 0.2}, {X: 0.04, Y: 0.6}, {X: -0.04, Y: 0.6}, {Z: 0.04, Y: 0.6}}
	plank := []math3d.Vec3{{X: -1, Y: 0, Z: -0.05}, {X: 1, Y: 0, Z: -0.05}, {X: 1, Y: 0.1, Z: 0.05}, {X: -1, Y: 0.1, Z: 0.05}}
	const fov, frames = 40, 90
	for name, points := range map[string][]math3d.Vec3{"vase": vase, "plank": plank} {
		for _, aspect := range []float32{1, 16.0 / 9, 0.6} {
			for _, elev := range []float32{0, 20, -30, 70} {
				b := turned(points...)
				bounds, _, err := TargetBounds(b, "")
				if err != nil {
					t.Fatal(err)
				}
				rad := math3d.DegToRad(elev)
				first := FittedTurnCamera(b, "", bounds, rad, fov, aspect, 1)
				var x, up, down float64
				for i := range frames {
					fx, fu, fd := spread(b, TurnCamera(first, bounds.Center(), float32(2*math.Pi*float64(i)/frames)), aspect)
					x, up, down = max(x, fx), max(up, fu), max(down, fd)
				}
				if far := max(x, up, down); far > 1+1e-3 || far < 0.97 {
					t.Errorf("%s at %v from %v degrees: the farthest point is at %.4f of the half frame, want just within 1", name, aspect, elev, far)
				}
				if math.Abs(up-down) > 0.03 {
					t.Errorf("%s at %v from %v degrees: the turn reaches %.3f up and %.3f down, want the middle", name, aspect, elev, up, down)
				}
				box := scenecore6.TurntableDistance(bounds, rad, fov, aspect, 1, true, frames)
				if d := first.Pos.Sub(bounds.Center()).Len(); d > box*1.02 {
					t.Errorf("%s at %v from %v degrees: the camera stands %.3f m off, the box alone needs %.3f", name, aspect, elev, d, box)
				}
			}
		}
	}
}

// TestTurnModel checks that turning the model shows it as circling it does, and that restore puts it back.
func TestTurnModel(t *testing.T) {
	b := turned(math3d.Vec3{X: 1}, math3d.Vec3{Y: 1}, math3d.Vec3{X: -0.5, Z: 2})
	b.Drawables[0].Node.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: 3, Y: 1}, Rot: math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, 0.4), Scale: math3d.Vec3One().Scale(2)})
	bounds, _, err := TargetBounds(b, "")
	if err != nil {
		t.Fatal(err)
	}
	cam := FittedTurnCamera(b, "", bounds, 0.3, 40, 1, 1)
	see := func(cam *scene3d.Camera) (seen []math3d.Vec3) {
		_ = scenecore7.VisitPositions(b, "", func(p math3d.Vec3) {
			rel := p.Sub(cam.Pos)
			seen = append(seen, math3d.Vec3{X: rel.Dot(cam.Right()), Y: rel.Dot(cam.Up()), Z: rel.Dot(cam.Forward())})
		})
		return seen
	}
	before := see(cam)
	circled := see(TurnCamera(cam, bounds.Center(), 0.7))
	turn, restore := scenecore2.TurnModel(b, bounds.Center())
	turn(-0.3)
	turn(-0.7)
	for i, p := range see(cam) {
		if p.Sub(circled[i]).Len() > 1e-4 {
			t.Errorf("vertex %d is at %v before the turned model, %v before the turned camera", i, p, circled[i])
		}
	}
	restore()
	for i, p := range see(cam) {
		if p.Sub(before[i]).Len() > 1e-6 {
			t.Errorf("vertex %d is at %v after restore, %v before", i, p, before[i])
		}
	}
}
