package pathexport

import (
	"fmt"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/tilemap"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// A 2D path is a Path whose points, handles and targets lie in the z = 0 plane, x right and y down in pixels, the space Tiled, Godot's 2D nodes and NSGo Game's 2D objects share, so no engine converts it.

// Engines2D are the engines Files2D writes for, in order: Unity's Splines and Unreal's spline components are 3D, with no 2D path to write.
var Engines2D = []string{"godot", "nsgo"}

// FollowModes are how a Follower runs along its path: round and round, back and forth, or once to the end.
var FollowModes = []string{"loop", "pingpong", "once"}

// Follower is a mover Files2D puts on every path: a moving platform, a patrolling enemy or a bullet on a rail.
type Follower struct {
	// Speed is how fast it travels along the path, in pixels per second.
	Speed float64
	// Mode is one of FollowModes.
	Mode string
	// Rotates turns it to face along the path.
	Rotates bool
}

// FromPoints2D is a path through pos, x right and y down: the centripetal Catmull-Rom spline through them, or with linear the polyline between them. A last point equal to the first closes the path.
func FromPoints2D(name string, pos [][2]float64, closed, linear bool) Path {
	pts := make([][3]float64, len(pos))
	for i, p := range pos {
		pts[i] = [3]float64{p[0], p[1], 0}
	}
	pts, seam := dropSeam(pts)
	return Path{Name: name, Closed: closed || seam, Points: withHandles(pts, closed || seam, linear)}
}

// FromCurve2D is the path of a kiln curve spec drawn in the z = 0 plane, its x and y taken as they are: kiln curve's Catmull-Rom, Bezier and polyline handles, or a Catmull-Rom spline through the samples of a NURBS curve. Rolls and scales, which a 2D path has no use for, are dropped; the width stays.
func FromCurve2D(spec scenescatter.CurveMeshSpec) (Path, error) {
	p, err := FromCurve(spec)
	if err != nil {
		return Path{}, err
	}
	for i := range p.Points {
		pt := &p.Points[i]
		if math.Abs(pt.Pos[2]) > 1e-9 || math.Abs(pt.In[2]) > 1e-9 || math.Abs(pt.Out[2]) > 1e-9 {
			return Path{}, fmt.Errorf("pathexport: curve %q leaves the z = 0 plane at point %d; a 2D path needs every point at z 0", p.Name, i)
		}
		pt.Pos[2], pt.In[2], pt.Out[2] = 0, 0, 0
		pt.Up, pt.Scale = [3]float64{}, 0
	}
	return p, nil
}

// FromTiled is the polyline and polygon objects of a Tiled map whose names match one of patterns (path.Match; none matches them all), in layer and object order: a polyline an open path, a polygon a closed one, straight between its points with linear and else the Catmull-Rom spline through them. Points are in the map's pixels, y down, moved by the object's position, its clockwise rotation and its layer's offset, as Tiled draws them. An unnamed object is named <layer>_<id>, and a repeated name gets _<id>; each path's attributes are the object's custom properties, its layer, type and Tiled id.
func FromTiled(m *tilemap.Tilemap, patterns []string, linear bool) ([]Path, error) {
	if m.Orientation == tilemap.OrientationIsometric {
		// NSGo Game's Tiled loader keeps an isometric map's object coordinates in Tiled's unprojected tile space (tilemap.Object X and Y); Kiln does not project them to the screen.
		return nil, fmt.Errorf("pathexport: an isometric map's objects are not in screen pixels; draw the paths on an orthogonal, staggered or hexagonal map")
	}
	for _, pat := range patterns {
		if _, err := path.Match(pat, ""); err != nil {
			return nil, fmt.Errorf("pathexport: object pattern %q: %v", pat, err)
		}
	}
	var paths []Path
	used := map[string]bool{}
	for _, l := range m.Objects {
		for _, o := range l.Objects {
			if o.Shape != tilemap.ObjectPolyline && o.Shape != tilemap.ObjectPolygon {
				continue
			}
			name := o.Name
			if name == "" {
				name = l.Name + "_" + strconv.Itoa(o.ID)
			}
			if !matchAny(patterns, name) {
				continue
			}
			if used[name] {
				name += "_" + strconv.Itoa(o.ID)
			}
			used[name] = true
			rad := float64(o.Rotation) * math.Pi / 180
			c, s := math.Cos(rad), math.Sin(rad)
			pos := make([][3]float64, len(o.Points))
			for i, q := range o.Points {
				x, y := float64(q.X), float64(q.Y)
				pos[i] = [3]float64{float64(l.OffsetX) + float64(o.X) + x*c - y*s, float64(l.OffsetY) + float64(o.Y) + x*s + y*c, 0}
			}
			closed := o.Shape == tilemap.ObjectPolygon
			p := Path{Name: name, Closed: closed, Points: withHandles(pos, closed, linear), Attrs: map[string]string{}}
			for k, prop := range o.Properties {
				p.Attrs[k] = fmt.Sprint(prop.Value)
			}
			p.Attrs["layer"] = l.Name
			p.Attrs["tiledId"] = strconv.Itoa(o.ID)
			if o.Type != "" {
				p.Attrs["type"] = o.Type
			}
			paths = append(paths, p)
		}
	}
	if len(paths) == 0 {
		if len(patterns) > 0 {
			return nil, fmt.Errorf("pathexport: no polyline or polygon object is named %s", strings.Join(patterns, " or "))
		}
		return nil, fmt.Errorf("pathexport: the map has no polyline or polygon objects")
	}
	return paths, nil
}

func matchAny(patterns []string, name string) bool {
	if len(patterns) == 0 {
		return true
	}
	for _, pat := range patterns {
		if ok, _ := path.Match(pat, name); ok {
			return true
		}
	}
	return false
}

// ParsePoints2D reads semicolon-separated x,y points.
func ParsePoints2D(s string) ([][2]float64, error) {
	var pts [][2]float64
	for i, part := range strings.Split(s, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		xy := strings.Split(part, ",")
		if len(xy) != 2 {
			return nil, fmt.Errorf("point %d %q: want x,y", i+1, part)
		}
		var p [2]float64
		for c, v := range xy {
			f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, fmt.Errorf("point %d %q: want finite numbers", i+1, part)
			}
			p[c] = f
		}
		pts = append(pts, p)
	}
	if len(pts) < 2 {
		return nil, fmt.Errorf("want at least 2 points, got %d", len(pts))
	}
	return pts, nil
}

// Validate2D is Validate for 2D paths: every point, handle and target at z 0, and no path longer than an NSGo Game path2d takes.
func (s *Set) Validate2D() error {
	if err := s.Validate(); err != nil {
		return err
	}
	for _, p := range s.Paths {
		if len(p.Points) > sceneformat.MaxPath2DPoints {
			return fmt.Errorf("pathexport: path %q has %d points; an NSGo Game path2d takes at most %d", p.Name, len(p.Points), sceneformat.MaxPath2DPoints)
		}
		for i, pt := range p.Points {
			if pt.Pos[2] != 0 || pt.In[2] != 0 || pt.Out[2] != 0 || pt.Target != nil && pt.Target[2] != 0 {
				return fmt.Errorf("pathexport: path %q point %d is not at z 0", p.Name, i)
			}
		}
	}
	return nil
}

// Files2D returns set's 2D paths for engine, with follow (nil for none) on each: Godot <name>.paths2d.tscn of Path2D nodes, NSGo Game <name>.paths2d.scene.yaml of path2d objects.
func Files2D(set *Set, engine string, follow *Follower) ([]File, error) {
	if err := set.Validate2D(); err != nil {
		return nil, err
	}
	if follow != nil {
		if math.IsNaN(follow.Speed) || math.IsInf(follow.Speed, 0) || follow.Speed < 0 {
			return nil, fmt.Errorf("pathexport: follower speed must be finite and >= 0, got %v", follow.Speed)
		}
		if !slices.Contains(FollowModes, follow.Mode) {
			return nil, fmt.Errorf("pathexport: follower mode %q, want %s", follow.Mode, strings.Join(FollowModes, ", "))
		}
	}
	stem := set.Name + ".paths2d"
	switch engine {
	case "godot":
		return []File{{Name: stem + ".tscn", Data: godotScene2D(set, follow)}}, nil
	case "nsgo":
		data, err := nsgoScene2D(set, follow)
		if err != nil {
			return nil, err
		}
		return []File{{Name: stem + ".scene.yaml", Data: data}}, nil
	}
	return nil, fmt.Errorf("pathexport: no 2D paths for engine %q, want %s", engine, strings.Join(Engines2D, ", "))
}
