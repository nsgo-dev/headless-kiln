package vcams

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/camera"
	"github.com/nsgo-dev/nsgo-game/pkg/math2d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/tilemap"
)

// Defaults for SimOptions.
const (
	DefaultSpeed3D = 5.0
	DefaultSpeed2D = 160.0
	DefaultDwell   = 2.0
)

// maxSimSteps bounds a walk's steps, ten minutes at 60 steps a second.
const maxSimSteps = 36000

// SimOptions are the walk Simulate takes: Speed in world units a second (zero for 5 m/s in 3D, 160 px/s in 2D), Dwell the seconds it waits in each zone, and Step the fixed step (zero for 1/60 s).
type SimOptions struct {
	Speed float64
	Dwell float64
	Step  time.Duration
}

// Sample is one recorded step of the walk: the time, the target's position, the camera's (the view's middle in 2D) and the active vcam.
type Sample struct {
	T      float64    `json:"t"`
	Target [3]float64 `json:"target"`
	Camera [3]float64 `json:"camera"`
	Active string     `json:"active"`
}

// Switch is a change of the active vcam during the walk.
type Switch struct {
	T    float64 `json:"t"`
	From string  `json:"from"`
	To   string  `json:"to"`
}

// Sim is a walk's report: the zones visited in order, the active vcam's changes, a sample every tenth step, and how many settled steps left the camera outside the active vcam's confiner (its view outside its bounds in 2D), by at most Worst.
type Sim struct {
	Seconds  float64  `json:"seconds"`
	Steps    int      `json:"steps"`
	Visits   []string `json:"visits"`
	Switches []Switch `json:"switches"`
	Outside  int      `json:"outside"`
	Worst    float64  `json:"worst"`
	Path     []Sample `json:"path"`
}

// Tour is the zones Simulate's walk visits and the points it stands at in each: from the first zone's floor point nearest its middle to the nearest unvisited zone's, and so on.
func (r *Result) Tour() (names []string, pts [][3]float64) {
	var idx []int
	for i, z := range r.Zones {
		if len(z.floorPoints) > 0 {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return nil, nil
	}
	anchor := func(i int) [3]float64 {
		z := r.Zones[i]
		return z.floorPoints[nearest(z.floorPoints, z.Walk.center())]
	}
	done := map[int]bool{idx[0]: true}
	cur := idx[0]
	for {
		names = append(names, r.Zones[cur].Name)
		pts = append(pts, anchor(cur))
		next, bd := -1, math.Inf(1)
		p := anchor(cur)
		for _, i := range idx {
			if done[i] {
				continue
			}
			q := anchor(i)
			if d := math.Hypot(q[0]-p[0], q[2]-p[2]); d < bd-1e-12 {
				next, bd = i, d
			}
		}
		if next < 0 {
			return names, pts
		}
		done[next] = true
		cur = next
	}
}

// Simulate loads the objects Apply wrote into doc in NSGo Game's scene loader with a kinematic body standing in for the target, and steps NSGo Game's physics and vcam system while the body walks res's Tour along the floor's shortest routes, waiting Dwell in each zone.
func Simulate(doc *sceneformat.SceneDoc, res *Result, so SimOptions) (*Sim, error) {
	if doc == nil || res == nil {
		return nil, errors.New("vcams: nil scene or result")
	}
	is3D := res.Dimension == Dim3D
	if so.Speed <= 0 {
		so.Speed = DefaultSpeed2D
		if is3D {
			so.Speed = DefaultSpeed3D
		}
	}
	if so.Dwell <= 0 {
		so.Dwell = DefaultDwell
	}
	if so.Step <= 0 {
		so.Step = time.Second / 60
	}
	names, tour := res.Tour()
	if len(tour) == 0 {
		return nil, errors.New("vcams: no zone has floor to walk on")
	}
	sim := &sceneformat.SceneDoc{Version: 4, Name: "vcams-sim", VirtualWidth: doc.VirtualWidth, VirtualHeight: doc.VirtualHeight, Camera: doc.Camera}
	var objs []sceneformat.ObjectDoc
	for li := range doc.Layers {
		sceneformat.WalkObjects(doc.Layers[li].Objects, func(o, _ *sceneformat.ObjectDoc) bool {
			if tagged(o) && o.ID != res.Target {
				c := *o
				c.Children = nil
				objs = append(objs, c)
			}
			return true
		})
	}
	start := tour[0]
	player := sceneformat.ObjectDoc{ID: res.Target, X: float32(start[0]), Y: float32(start[2])}
	if res.Tag != "" && res.Tag != res.Target {
		player.Groups = []string{res.Tag}
	}
	if is3D {
		player.Y, player.PosZ = float32(start[1]+0.5), float32(start[2])
		player.Components = map[string]any{
			sceneformat.Body3DComponentName:     map[string]any{"kind": "kinematic"},
			sceneformat.Collider3DComponentName: map[string]any{"shape": "sphere", "radius": 0.4},
		}
	} else {
		player.Components = map[string]any{
			sceneformat.Body2DComponentName:     map[string]any{"kind": "kinematic"},
			sceneformat.Collider2DComponentName: map[string]any{"shape": "box", "width": 8.0, "height": 8.0},
		}
	}
	sim.Layers = []sceneformat.LayerDoc{{Name: "world", Objects: append([]sceneformat.ObjectDoc{player}, objs...)}}
	if err := sceneformat.ValidateComponents(sim, Registry()); err != nil {
		return nil, fmt.Errorf("vcams: the written cameras do not validate: %w", err)
	}
	built, err := sceneformat.Build(sim, nil)
	if err != nil {
		return nil, fmt.Errorf("vcams: build the cameras' scene: %w", err)
	}
	ps, err := sceneformat.BuildPhysics(built, nil, nil)
	if err != nil {
		return nil, fmt.Errorf("vcams: build the triggers' physics: %w", err)
	}
	node := scene3d.NewNode(res.Target)
	node.SetPosition(math3d.Vec3{X: float32(start[0]), Y: float32(start[1]), Z: float32(start[2])})
	opts := sceneformat.VCamBuildOptions{Physics: ps, Node3D: func(id string) *scene3d.Node {
		if id == res.Target {
			return node
		}
		return nil
	}}
	if !is3D {
		opts.Camera2D = &tilemap.Camera{Width: float32(res.opt.ViewWidth), Height: float32(res.opt.ViewHeight), Zoom: 1}
	}
	sys, err := built.BuildVCamDirector(float32(res.opt.ViewWidth), float32(res.opt.ViewHeight), opts)
	if err != nil {
		return nil, fmt.Errorf("vcams: NSGo Game's vcam system: %w", err)
	}
	idOf := map[*camera.VirtualCamera]string{}
	for id, vc := range sys.VCams {
		idOf[vc] = id
		if vc.Dimension == camera.Dim2D && (vc.Confiner2D == nil || vc.Confiner2D.Bounds == nil) {
			return nil, fmt.Errorf("vcams: NSGo Game built 2D vcam %s without the bounds of its confiner", id)
		}
	}
	dt := so.Step.Seconds()
	out := &Sim{Visits: names, Switches: []Switch{}, Path: []Sample{}}
	pos := start
	move := func(p [3]float64) {
		if is3D {
			ps.Bodies3D[res.Target].Pos = physics3d.Vec3{X: float32(p[0]), Y: float32(p[1] + 0.5), Z: float32(p[2])}
			node.SetPosition(math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		} else {
			cur := built.Objects[res.Target].World.TransformPoint(math2d.Vec2{})
			b := ps.Bodies2D[res.Target]
			b.VX, b.VY = float32((p[0]-float64(cur.X))/dt), float32((p[2]-float64(cur.Y))/dt)
		}
		pos = p
	}
	active := func() string { return idOf[sys.Director.Active()] }
	prev := ""
	step := func() {
		ps.Step(so.Step)
		sys.Step(so.Step)
		out.Steps++
		t := float64(out.Steps) * dt
		a := active()
		if a != prev {
			if prev != "" {
				out.Switches = append(out.Switches, Switch{T: round4(t), From: prev, To: a})
			}
			prev = a
		}
		var cam [3]float64
		if is3D {
			p := sys.Director.Pose3D().Pos
			cam = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		} else {
			p := sys.Director.Pose2D()
			cam = [3]float64{float64(p.X), float64(p.Y), 0}
		}
		if vc := sys.Director.Active(); vc != nil && !sys.Director.Blending() {
			if d := outside(vc, sys.Director, cam, res); d > 1e-3 {
				out.Outside++
				out.Worst = math.Max(out.Worst, round4(d))
			}
		}
		if out.Steps%10 == 0 {
			tp := pos
			if !is3D {
				tp = [3]float64{pos[0], pos[2], 0}
			}
			out.Path = append(out.Path, Sample{T: round4(t), Target: round3v(tp), Camera: round3v(cam), Active: a})
		}
	}
	move(start)
	step()
	sys.Director.Snap()
	for i, p := range tour {
		if i > 0 {
			// The walk follows the floor's shortest route, or a straight line where none joins the zones.
			legs := [][3]float64{tour[i-1], p}
			if res.route != nil {
				if r := res.route(tour[i-1], p); len(r) > 1 {
					legs = r
				}
			}
			for j := 1; j < len(legs) && out.Steps < maxSimSteps; j++ {
				from, to := legs[j-1], legs[j]
				n := max(1, int(math.Ceil(math.Hypot(to[0]-from[0], to[2]-from[2])/(so.Speed*dt))))
				for k := 1; k <= n && out.Steps < maxSimSteps; k++ {
					f := float64(k) / float64(n)
					move([3]float64{from[0] + (to[0]-from[0])*f, from[1] + (to[1]-from[1])*f, from[2] + (to[2]-from[2])*f})
					step()
				}
			}
		}
		for range int(math.Ceil(so.Dwell / dt)) {
			move(p)
			step()
		}
		if out.Steps >= maxSimSteps {
			break
		}
	}
	out.Seconds = round4(float64(out.Steps) * dt)
	return out, nil
}

// outside is how far the director's pose lies outside the active vcam's confiner: in 3D the camera's distance from the confiner box, in 2D how far the view's edge passes its bounds.
func outside(vc *camera.VirtualCamera, d *camera.Director, cam [3]float64, res *Result) float64 {
	if vc.Dimension == camera.Dim3D {
		if vc.Confiner == nil {
			return 0
		}
		p := math3d.Vec3{X: float32(cam[0]), Y: float32(cam[1]), Z: float32(cam[2])}
		q := vc.Confiner.Clamp(p)
		return float64(q.Sub(p).Len())
	}
	if vc.Confiner2D == nil {
		return 0
	}
	b := vc.Confiner2D.Bounds
	if b == nil {
		return 0
	}
	pose := d.Pose2D()
	z := float64(pose.Zoom)
	if z <= 0 {
		z = 1
	}
	hw, hh := res.opt.ViewWidth/z/2, res.opt.ViewHeight/z/2
	x0, y0 := float64(b.Origin.X), float64(b.Origin.Y)
	x1, y1 := x0+float64(b.Size.Width), y0+float64(b.Size.Height)
	return math.Max(0, max(x0-(cam[0]-hw), (cam[0]+hw)-x1, y0-(cam[1]-hh), (cam[1]+hh)-y1))
}

func round3v(v [3]float64) [3]float64 {
	for i := range v {
		v[i] = math.Round(v[i]*1e3) / 1e3
		if v[i] == 0 {
			v[i] = 0
		}
	}
	return v
}
