// Package patrolnsgo writes the cover points and patrol loops of `kiln patrol -engine nsgo` as an NSGo Game scene: a cover_point object per cover point, a path3d object per patrol route with a path_agent guard at its start, and a navregion2d over the level for the guards to walk.
package patrolnsgo

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Object groups the scene puts each kind of object in, for BuiltScene.InGroup.
const (
	GroupCover  = "cover"
	GroupPatrol = "patrol"
	GroupGuard  = "guard"
)

// NavRegionID is the ID of the navregion2d object the guards walk on.
const NavRegionID = "patrol_nav"

// GuardSpeed is the guards' path_agent maxSpeed, a walk in metres per second.
const GuardSpeed = 1.5

// Cover tags beside cover.low or cover.high: a corner the agent can peek around to either side, or cover within reach of a vantage or choke point.
const (
	TagPeekLeft  = "peek.left"
	TagPeekRight = "peek.right"
	TagVantage   = "vantage"
	TagChoke     = "choke"
)

const (
	// vantageReach is how far across the ground a vantage point lies from cover it tags, in metres.
	vantageReach = 2.0
	// minChokeReach is the least ground distance from a choke point for cover it tags; a wider choke reaches its width.
	minChokeReach = 1.5
	// sameFloor is the most a tagging vantage or choke point stands above or below the cover, in metres.
	sameFloor = 0.5
)

// Ground maps a glTF point (right-handed, Y up) into NSGo Game's AI ground frame: x and y on the ground and z the height.
//
// NSGo Game v0.7.0 reads cover_point objects in the 2D plane of their x and y with posZ as the elevation, path_agent walks BuiltScene.NavMesh2D in that plane, and cover3d stores a 3D level's X and Z as the ground and its Y as elevation; so glTF X stays x, glTF Z becomes y and glTF Y the height (sceneformat/cover.go:83-85 and 186-188, sceneformat/controller_behaviors.go:2170-2190, ai/cover3d/cover3d.go:18). A path3d is a 3D curve in NSGo Game's Y-up world, as `kiln pathexport` writes it, so its points keep glTF's axes and a guard's ground targets are their x and z (https://github.com/nsgo-dev/nsgo-game/issues/4216).
func Ground(v [3]float64) [3]float64 { return [3]float64{round4(v[0]), round4(v[2]), round4(v[1])} }

// Scene is the NSGo Game scene of d named name: its cover points, guards and nav region in the ground frame, its path3d loops in glTF axes.
func Scene(name string, d *scenelighting.TacticalAIData) *sceneformat.SceneDoc {
	var objs []sceneformat.ObjectDoc
	lo, hi := Ground([3]float64(d.Bounds.Min)), Ground([3]float64(d.Bounds.Max))
	objs = append(objs, sceneformat.ObjectDoc{ID: NavRegionID, Components: map[string]any{
		sceneformat.NavRegion2DComponentName: map[string]any{
			"version": sceneformat.NavRegion2DComponentVersion, "mode": "walkable",
			"points": [][2]float64{{lo[0], lo[1]}, {hi[0], lo[1]}, {hi[0], hi[1]}, {lo[0], hi[1]}},
		},
	}})
	for _, c := range d.CoverPoints {
		p, f := Ground(c.Position), Ground(c.CoverNormal)
		height := "full"
		if c.Type == scenelighting.CoverTypeLow {
			height = "half"
		}
		objs = append(objs, sceneformat.ObjectDoc{ID: fmt.Sprintf("cover_%d", c.ID), Groups: []string{GroupCover}, X: float32(p[0]), Y: float32(p[1]), PosZ: float32(p[2]), Components: map[string]any{
			sceneformat.CoverPointComponentName: map[string]any{"height": height, "facingX": f[0], "facingY": f[1], "tags": coverTags(c, d)},
		}})
	}
	byID := make(map[int]scenelighting.PatrolWaypoint, len(d.Waypoints))
	for _, w := range d.Waypoints {
		byID[w.ID] = w
	}
	for _, r := range d.PatrolRoutes {
		if len(r.Waypoints) < 2 {
			continue
		}
		path := &sceneformat.Path3DDoc{Closed: r.Closed}
		for _, id := range r.Waypoints {
			p := byID[id].Position
			path.Points = append(path.Points, sceneformat.Path3DPoint{P: [3]float32{float32(round4(p[0])), float32(round4(p[1])), float32(round4(p[2]))}})
		}
		start := Ground(byID[r.Waypoints[0]].Position)
		// The guard is an object of its own: a path_agent moves its object, which would carry a path3d on it along.
		objs = append(objs,
			sceneformat.ObjectDoc{ID: fmt.Sprintf("patrol_%d", r.ID), Groups: []string{GroupPatrol}, Path3D: path},
			sceneformat.ObjectDoc{ID: fmt.Sprintf("patrol_%d_guard", r.ID), Groups: []string{GroupGuard}, X: float32(start[0]), Y: float32(start[1]), PosZ: float32(start[2]), Components: map[string]any{
				sceneformat.PathAgentComponentName: map[string]any{"version": sceneformat.ControllerComponentVersion, "maxSpeed": GuardSpeed, "rotateObject": true},
			}},
		)
	}
	return &sceneformat.SceneDoc{Version: 4, Name: name, Layers: []sceneformat.LayerDoc{{Name: "tactical", Objects: objs}}}
}

// coverTags are c's tags as a cover_point lists them, separated by commas.
func coverTags(c scenelighting.CoverPoint, d *scenelighting.TacticalAIData) string {
	tags := "cover.high"
	if c.Type == scenelighting.CoverTypeLow {
		tags = "cover.low"
	}
	if c.PeekLeft {
		tags += "," + TagPeekLeft
	}
	if c.PeekRight {
		tags += "," + TagPeekRight
	}
	near := func(p [3]float64, reach float64) bool {
		return math.Hypot(p[0]-c.Position[0], p[2]-c.Position[2]) <= reach && math.Abs(p[1]-c.Position[1]) <= sameFloor
	}
	for _, v := range d.VantagePoints {
		if near(v.Position, vantageReach) {
			tags += "," + TagVantage
			break
		}
	}
	for _, k := range d.ChokePoints {
		if near(k.Position, max(minChokeReach, k.Width)) {
			tags += "," + TagChoke
			break
		}
	}
	return tags
}

// Registry is a component registry of the cover_point, navregion2d and path_agent components Scene writes.
func Registry() *sceneformat.ComponentRegistry {
	reg := sceneformat.NavRegion2DComponentRegistry()
	reg.MustRegister(sceneformat.CoverPointComponent())
	reg.MustRegister(sceneformat.PathAgentComponent())
	return reg
}

// Encode encodes doc after checking it as NSGo Game does, components included.
func Encode(doc *sceneformat.SceneDoc) ([]byte, error) {
	if err := sceneformat.Validate(doc); err != nil {
		return nil, err
	}
	if err := sceneformat.ValidateComponents(doc, Registry()); err != nil {
		return nil, err
	}
	return sceneformat.Encode(doc)
}

func round4(v float64) float64 {
	r := math.Round(v*1e4) / 1e4
	if r == 0 {
		return 0
	}
	return r
}
