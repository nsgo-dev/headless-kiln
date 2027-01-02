package scenesurface

import (
	"encoding/json"
	"maps"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadwarp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/partnodes"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// unbent is the warp of a node's meshes, in its space, with the places already found.
type unbent struct {
	path cadwarp.Path
	was  map[math3d.Vec3]math3d.Vec3
	// grid is how finely those are told apart.
	grid float64
}

func newUnbent(path cadwarp.Path) *unbent {
	wide := 0.0
	for i := range path {
		wide = max(wide, path[i].Field.Reach()*path[i].Frame.X.Len())
	}
	return &unbent{path: path, was: map[math3d.Vec3]math3d.Vec3{}, grid: math.Pow(10, math.Ceil(math.Log10(1e-6*wide)))}
}

// straightener finds where the corners of warped parts were before the warp, which grain, boards and courses are laid by, so that they run along a bent beam and round a leaning wall.
type straightener map[*scene3d.Node]*unbent

// newStraightener is the warps of the nodes of b that have some: as MarkWarp says, or as the extras of a file do, on the node or in the plan for all of them.
func newStraightener(b *scenemodel.Built) straightener {
	s := straightener{}
	named := map[string]cadwarp.Path{}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		path, _ := scene3d.AttachmentAs[cadwarp.Path](d.Node, partnodes.WarpKey)
		if extras, ok := scene3d.AttachmentAs[json.RawMessage](d.Node, scenemodel.ExtrasAttachmentKey); ok && path == nil {
			path = partnodes.WarpOf(extras)
			maps.Copy(named, partnodes.Warps(extras))
		}
		if len(path) > 0 {
			s[d.Node] = newUnbent(path)
		}
	}
	if len(named) == 0 {
		return s
	}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || s[d.Node] != nil {
			continue
		}
		if path := named[d.Node.Name]; path != nil {
			s[d.Node] = newUnbent(path)
		}
	}
	return s
}

// MarkWarp tells Dress that path bent the meshes of n, a node built here and not read from a file, which carries it in its extras.
func MarkWarp(n *scene3d.Node, path cadwarp.Path) {
	if len(path) > 0 {
		n.SetAttachment(partnodes.WarpKey, path)
	}
}

// ShiftWarps tells Dress that the model b moved by d since MarkWarp.
func ShiftWarps(b *scenemodel.Built, d math3d.Vec3) {
	for _, dr := range b.Drawables {
		if path, ok := scene3d.AttachmentAs[cadwarp.Path](dr.Node, partnodes.WarpKey); ok {
			dr.Node.SetAttachment(partnodes.WarpKey, path.Moved(1, cadcore.Vec3{X: float64(d.X), Y: float64(d.Y), Z: float64(d.Z)}))
		}
	}
}

// corners is corners of m, which hangs on n, as it was when it was straight.
func (s straightener) corners(n *scene3d.Node, m render3d.Mesh, world math3d.Mat4) (pos []vec, tri []int, shells int) {
	return corners(s.mesh(n, m), world)
}

// mesh is m, which hangs on n, as it was when it was straight.
func (s straightener) mesh(n *scene3d.Node, m render3d.Mesh) render3d.Mesh {
	u := s[n]
	if u == nil {
		return m
	}
	was := make([]math3d.Vec3, len(m.Positions))
	for i, p := range m.Positions {
		q, ok := u.was[p]
		if !ok {
			back, found := u.path.Back(cadcore.Vec3{X: float64(p.X), Y: float64(p.Y), Z: float64(p.Z)})
			if !found {
				// What lies where the warp leads nothing was put there since, so the node is no longer what the warp speaks of.
				s[n] = nil
				return m
			}
			// To the grid of even numbers, which makes the flat faces flat again that single precision left a little uneven.
			even := func(v float64) float32 { return float32(math.Round(v/u.grid) * u.grid) }
			q = math3d.Vec3{X: even(back.X), Y: even(back.Y), Z: even(back.Z)}
			u.was[p] = q
		}
		was[i] = q
	}
	m.Positions = was
	return m
}
