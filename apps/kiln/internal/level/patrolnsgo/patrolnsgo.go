// Package patrolnsgo writes the cover points and patrol loops of `kiln patrol -engine nsgo` as an NSGo Game 3D scene: a cover_point object per cover point, a path3d object per patrol route with a path_agent guard at its start that patrols it, and the navigation mesh the guards walk.
package patrolnsgo

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/ground"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/navarea"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Object groups the scene puts each kind of object in, for BuiltScene.InGroup.
const (
	GroupCover  = "cover"
	GroupPatrol = "patrol"
	GroupGuard  = "guard"
)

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

// NavMeshFile is the name of the navigation mesh file the guards of the patrol scene named name walk, beside the scene: <name>.patrol.navmesh.yaml, which the scene's navMesh names.
func NavMeshFile(name string) string { return name + ".patrol.navmesh.yaml" }

// Scene is the NSGo Game scene of d named name, in NSGo Game's Y-up world, which keeps glTF's axes.
//
// NSGo Game reads a 3D scene's cover_point objects at their 3D positions, facing (facingX, 0, facingY) (sceneformat.ExtractCoverPoints3D), and its path_agent walks BuiltScene.NavMesh3D, which the game loads from the scene's navMesh, and patrols the path3d it follows (sceneformat.PathAgentComponent).
func Scene(name string, d *scenelighting.TacticalAIData) *sceneformat.SceneDoc {
	var objs []sceneformat.ObjectDoc
	for _, c := range d.CoverPoints {
		p, f := round3(c.Position), round3(c.CoverNormal)
		height := "full"
		if c.Type == scenelighting.CoverTypeLow {
			height = "half"
		}
		objs = append(objs, sceneformat.ObjectDoc{ID: fmt.Sprintf("cover_%d", c.ID), Groups: []string{GroupCover}, X: float32(p[0]), Y: float32(p[1]), PosZ: float32(p[2]), Components: map[string]any{
			sceneformat.CoverPointComponentName: map[string]any{"height": height, "facingX": f[0], "facingY": f[2], "tags": coverTags(c, d)},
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
			p := round3(byID[id].Position)
			path.Points = append(path.Points, sceneformat.Path3DPoint{P: [3]float32{float32(p[0]), float32(p[1]), float32(p[2])}})
		}
		start := path.Points[0].P
		id := fmt.Sprintf("patrol_%d", r.ID)
		// The guard is an object of its own: a path_agent moves its object, which would carry a path3d on it along.
		objs = append(objs,
			sceneformat.ObjectDoc{ID: id, Groups: []string{GroupPatrol}, Path3D: path},
			sceneformat.ObjectDoc{ID: id + "_guard", Groups: []string{GroupGuard}, X: start[0], Y: start[1], PosZ: start[2], Components: map[string]any{
				sceneformat.PathAgentComponentName: map[string]any{"version": sceneformat.ControllerComponentVersion, "maxSpeed": GuardSpeed, "rotateObject": true, "follow": id, "loop": r.Closed},
			}},
		)
	}
	return &sceneformat.SceneDoc{Version: 4, Name: name, NavMesh: NavMeshFile(name), Layers: []sceneformat.LayerDoc{{Name: "tactical", Objects: objs}}}
}

// NavMesh returns the navigation mesh file NavMeshFile(name) of the level's world-space triangles tris, each of the kind kinds gives it (nil for all solid), as `kiln navmesh -engine nsgo` writes it for an agent of o's slope, height and step, and what it carries differently from kiln's mesh.
func NavMesh(name string, tris [][3][3]float64, kinds []ground.Kind, o scenelighting.TacticalAIOptions) ([]byte, []diag.Diagnostic, error) {
	opts := scenescatter.DefaultNavMeshOptions()
	opts.MaxSlopeDeg, opts.AgentHeight, opts.MaxStep = o.MaxSlopeDeg, o.AgentHeight, o.MaxStep
	nm, err := sceneobject.BuildNavMeshGround(tris, kinds, opts)
	if err != nil {
		return nil, nil, err
	}
	files, ds, err := navarea.NSGoFiles(nm, navarea.Agent{Height: o.AgentHeight, MaxClimb: o.MaxStep, MaxSlope: o.MaxSlopeDeg}, name+".patrol")
	if err != nil {
		return nil, nil, err
	}
	for _, f := range files {
		if f.Name == NavMeshFile(name) {
			return f.Data, ds, nil
		}
	}
	return nil, nil, fmt.Errorf("patrol: no %s among the navigation files", NavMeshFile(name))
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

// Registry is a component registry of the cover_point and path_agent components Scene writes.
func Registry() *sceneformat.ComponentRegistry {
	reg := sceneformat.NewComponentRegistry()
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

func round3(v [3]float64) [3]float64 { return [3]float64{round4(v[0]), round4(v[1]), round4(v[2])} }
