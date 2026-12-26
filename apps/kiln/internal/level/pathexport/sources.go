package pathexport

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// Sources are the kinds of input FromX reads, in the order -from lists them.
var Sources = []string{"curve", "road", "roadnet", "track", "patrol", "camtrack", "scene", "tiled"}

// withHandles makes points at pos with the Catmull-Rom handles through them, or none when linear.
func withHandles(pos [][3]float64, closed, linear bool) []Point {
	pts := make([]Point, len(pos))
	var in, out [][3]float64
	if !linear {
		in, out = CatmullRom(pos, closed)
	}
	for i, p := range pos {
		pts[i].Pos = p
		if !linear {
			pts[i].In, pts[i].Out = in[i], out[i]
		}
	}
	return pts
}

// dropSeam removes a last point equal to the first, the seam of a loop written with its start repeated, and reports whether it did.
func dropSeam(pos [][3]float64) ([][3]float64, bool) {
	if n := len(pos); n > 3 && length(sub(pos[n-1], pos[0])) < 1e-6 {
		return pos[:n-1], true
	}
	return pos, false
}

// FromCurve is the path of a kiln curve spec, rolled and scaled as kiln curve sweeps its profile: a Catmull-Rom, Bezier or polyline curve keeps its control points with their exact handles; a NURBS curve, or one with sag, which a cubic Bezier through the control points cannot follow, becomes a Catmull-Rom spline through the curve's samples.
func FromCurve(spec scenescatter.CurveMeshSpec) (Path, error) {
	fr, err := scenescatter.SampleCurveFrames(spec)
	if err != nil {
		return Path{}, err
	}
	norm := fr.Spec
	width := curveProfileWidth(norm)
	p := Path{Name: norm.Name, Closed: norm.Closed, Attrs: map[string]string{"spline": norm.Spline}}
	frame := func(pt *Point, s scenescatter.CurveFrameSample) {
		pt.Up = s.Up
		pt.Scale = s.Scale
		pt.Width = width * s.Scale
	}
	if fr.Controls == nil || norm.Sag != 0 {
		samples := fr.Samples
		if norm.Closed {
			samples = samples[:len(samples)-1]
		}
		pos := make([][3]float64, len(samples))
		for i, s := range samples {
			pos[i] = s.Pos
		}
		p.Points = withHandles(pos, norm.Closed, norm.Spline == scenescatter.CurveSplinePolyline)
		for i, s := range samples {
			frame(&p.Points[i], s)
		}
		p.Attrs["spline"] = "sampled " + norm.Spline
		return p, nil
	}
	pos := make([][3]float64, len(norm.Points))
	for i, cp := range norm.Points {
		pos[i] = cp.Pos
	}
	switch norm.Spline {
	case scenescatter.CurveSplineBezier:
		in, out := scenescatter.CurveBezierHandles(norm.Points, norm.Closed)
		p.Points = make([]Point, len(pos))
		for i := range pos {
			p.Points[i] = Point{Pos: pos[i], In: sub(in[i], pos[i]), Out: sub(out[i], pos[i])}
		}
	default:
		p.Points = withHandles(pos, norm.Closed, norm.Spline == scenescatter.CurveSplinePolyline)
	}
	for i, si := range fr.Controls {
		frame(&p.Points[i], fr.Samples[si])
	}
	return p, nil
}

// curveProfileWidth is the width of a curve's cross-section at scale 1: a circle's diameter, a rect's or ribbon's width, a custom profile's extent across.
func curveProfileWidth(spec scenescatter.CurveMeshSpec) float64 {
	switch spec.Profile {
	case scenescatter.CurveProfileCircle:
		return 2 * spec.Radius
	case scenescatter.CurveProfileCustom:
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, p := range spec.ProfilePoints {
			lo, hi = min(lo, p[0]), max(hi, p[0])
		}
		return hi - lo
	}
	return spec.Width
}

// FromRoad is the centre line of a kiln road through its control points, the centripetal Catmull-Rom spline kiln road samples. Points given as x,z stay at height 0: kiln road drapes them over its terrain, which this does not read.
func FromRoad(name string, pos [][3]float64, closed bool, width float64) Path {
	p := Path{Name: name, Closed: closed, Points: withHandles(pos, closed, false)}
	for i := range p.Points {
		p.Points[i].Width = width
	}
	return p
}

// FromTrack is a kiln gen mesh racetrack's racing line through its -waypoints, banked with each waypoint's up, with its width, suggested speed (a fraction of the top speed), bank and checkpoints.
func FromTrack(name string, f scenespline.TrackWaypointsFile) Path {
	pos := make([][3]float64, len(f.Waypoints))
	for i, w := range f.Waypoints {
		pos[i] = w.Position
	}
	p := Path{Name: name, Closed: f.Closed, Points: withHandles(pos, f.Closed, false), Attrs: map[string]string{"layout": f.Layout, "theme": f.Theme}}
	for i, w := range f.Waypoints {
		pt := &p.Points[i]
		pt.Up = w.Up
		pt.Width = w.Width
		pt.Data = map[string]float64{"speedFraction": w.SuggestedSpeedFraction, "bank": w.BankDeg, "checkpoint": boolData(w.IsCheckpoint)}
	}
	return p
}

// FromPatrol is each kiln patrol route, straight from waypoint to waypoint as the patrol graph's edges run, with each point's waypoint id.
func FromPatrol(d scenelighting.TacticalAIData) ([]Path, error) {
	byID := make(map[int]scenelighting.PatrolWaypoint, len(d.Waypoints))
	for _, w := range d.Waypoints {
		byID[w.ID] = w
	}
	var paths []Path
	for _, r := range d.PatrolRoutes {
		ids := r.Waypoints
		pos := make([][3]float64, len(ids))
		for i, id := range ids {
			w, ok := byID[id]
			if !ok {
				return nil, fmt.Errorf("pathexport: patrol route %d names waypoint %d, which the file does not have", r.ID, id)
			}
			pos[i] = w.Position
		}
		closed := r.Closed
		if seamless, dropped := dropSeam(pos); dropped {
			pos, ids, closed = seamless, ids[:len(seamless)], true
		}
		p := Path{Name: "patrol_" + strconv.Itoa(r.ID), Closed: closed, Points: withHandles(pos, closed, true), Attrs: map[string]string{"route": strconv.Itoa(r.ID), "region": strconv.Itoa(r.RegionID)}}
		for i, id := range ids {
			p.Points[i].Data = map[string]float64{"waypoint": float64(id)}
		}
		paths = append(paths, p)
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("pathexport: the patrol file has no routes")
	}
	return paths, nil
}

// FromLaneGraph is every lane of a kiln roadnet -lane-graph in its driving direction, then every connection through a junction, each a Catmull-Rom spline through its centre-line waypoints, with the lane's width and the graph's ids.
func FromLaneGraph(g scenevertex.RoadLaneGraph) []Path {
	widths := make(map[string]float64, len(g.Lanes))
	var paths []Path
	line := func(name string, wps []scenevertex.RoadLaneWaypoint, width float64, attrs map[string]string) {
		pos := make([][3]float64, 0, len(wps))
		for _, w := range wps {
			if len(pos) == 0 || length(sub(w.Position, pos[len(pos)-1])) > 1e-9 {
				pos = append(pos, w.Position)
			}
		}
		if len(pos) < 2 {
			return
		}
		p := Path{Name: name, Points: withHandles(pos, false, false), Attrs: attrs}
		for i := range p.Points {
			p.Points[i].Width = width
		}
		paths = append(paths, p)
	}
	for _, l := range g.Lanes {
		widths[l.ID] = l.Width
		line(l.ID, l.Waypoints, l.Width, map[string]string{"kind": "lane", "edge": l.Edge, "direction": l.Direction, "lane": strconv.Itoa(l.Index), "from": l.From, "to": l.To})
	}
	for _, c := range g.Connections {
		line("connection_"+strconv.Itoa(c.Index), c.Waypoints, widths[c.From], map[string]string{"kind": "connection", "node": c.Node, "from": c.From, "to": c.To, "turn": c.Turn})
	}
	return paths
}

// FromCutscene is the rail of each 3D camera track of a cutscene kiln camtrack writes: the positions its move clips pass through, each with the time it is reached, the point the camera looks at and its field of view or focal length. A rail whose last position is its first is a loop.
func FromCutscene(cs cutscene.Cutscene, closed, linear bool) ([]Path, error) {
	var paths []Path
	for _, tr := range cs.Tracks {
		if tr.Kind != cutscene.TrackCamera {
			continue
		}
		clips := slices.Clone(tr.Clips)
		slices.SortStableFunc(clips, func(a, b cutscene.Clip) int { return int(a.Start - b.Start) })
		var (
			pos  [][3]float64
			pts  []Point
			last *[3]float32
		)
		add := func(at cutscene.Duration, p, look *[3]float32, fov, focal *float32) {
			v := vec32(p)
			if len(pos) > 0 && length(sub(v, pos[len(pos)-1])) < 1e-6 {
				return
			}
			pt := Point{Data: map[string]float64{"time": round6(time.Duration(at).Seconds())}}
			if look != nil {
				t := vec32(look)
				pt.Target = &t
			}
			if fov != nil {
				pt.Data["fov"] = float64(*fov)
			}
			if focal != nil {
				pt.Data["focalLength"] = float64(*focal)
			}
			pos = append(pos, v)
			pts = append(pts, pt)
		}
		for _, c := range clips {
			if c.Action != cutscene.ActionMove || c.ToPos == nil {
				continue
			}
			from := c.FromPos
			if from == nil {
				from = last
			}
			if from != nil {
				add(c.Start, from, c.FromLookAt, c.FromFOV, c.FromFocalLength)
			}
			add(c.Start+c.Duration, c.ToPos, c.ToLookAt, c.FOV, c.FocalLength)
			last = c.ToPos
		}
		loop := closed
		if seamless, dropped := dropSeam(pos); dropped {
			pos, pts, loop = seamless, pts[:len(seamless)], true
		}
		if len(pos) < 2 {
			continue
		}
		hp := withHandles(pos, loop, linear)
		for i := range pts {
			pts[i].Pos, pts[i].In, pts[i].Out = hp[i].Pos, hp[i].In, hp[i].Out
		}
		paths = append(paths, Path{Name: tr.ID, Closed: loop, Points: pts})
	}
	if len(paths) == 0 {
		return nil, fmt.Errorf("pathexport: the cutscene has no camera track moving through two or more positions")
	}
	return paths, nil
}

// Marker is a node of a scene that marks a point of a path, with its up and any numeric properties as data; properties named width and scale set the point's width and scale.
type Marker struct {
	Name string
	Pos  [3]float64
	Up   [3]float64
	Data map[string]float64
}

// FromMarkers is the path through markers in the order given, a Catmull-Rom spline or straight from marker to marker.
func FromMarkers(name string, ms []Marker, closed, linear bool) Path {
	pos := make([][3]float64, len(ms))
	for i, m := range ms {
		pos[i] = m.Pos
	}
	p := Path{Name: name, Closed: closed, Points: withHandles(pos, closed, linear)}
	for i, m := range ms {
		pt := &p.Points[i]
		pt.Up = m.Up
		data := map[string]float64{}
		for k, v := range m.Data {
			switch k {
			case "width":
				pt.Width = v
			case "scale":
				pt.Scale = v
			default:
				data[k] = v
			}
		}
		if len(data) > 0 {
			pt.Data = data
		}
	}
	return p
}

func vec32(v *[3]float32) [3]float64 {
	return [3]float64{float64(v[0]), float64(v[1]), float64(v[2])}
}

func boolData(b bool) float64 {
	if b {
		return 1
	}
	return 0
}
