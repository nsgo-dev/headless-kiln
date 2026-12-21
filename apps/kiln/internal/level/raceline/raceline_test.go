package raceline

import (
	"bytes"
	"encoding/json"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/nsgo-game/pkg/physics3d"
	"github.com/nsgo-dev/nsgo-game/pkg/vehicle3d"
)

var presets = []string{
	scenespline.TrackLayoutOval,
	scenespline.TrackLayoutGP,
	scenespline.TrackLayoutFigure8,
	scenespline.TrackLayoutRally,
	scenespline.TrackLayoutKart,
}

// presetTrack is kiln track's centreline for a layout, as its -waypoints file holds it.
func presetTrack(t *testing.T, spec scenespline.TrackSpec) (Track, scenespline.TrackWaypointsFile) {
	t.Helper()
	res, err := scenespline.BuildTrack(spec)
	if err != nil {
		t.Fatal(err)
	}
	tr, err := FromWaypoints(res.Waypoints)
	if err != nil {
		t.Fatal(err)
	}
	return tr, res.Waypoints
}

func solvePreset(t *testing.T, layout string) (*Line, scenespline.TrackWaypointsFile) {
	t.Helper()
	tr, wp := presetTrack(t, scenespline.TrackSpec{Layout: layout})
	l, err := Solve(tr, DefaultOptions())
	if err != nil {
		t.Fatalf("%s: %v", layout, err)
	}
	return l, wp
}

// lateralCurvature measures a closed path's lateral curvature at each point from its points and road normals alone, independently of Solve, with each point's share of the length.
func lateralCurvature(pos, up [][3]float64) ([]float64, []float64) {
	n := len(pos)
	k, w := make([]float64, n), make([]float64, n)
	for i := range n {
		a := vec(pos[i]).sub(pos[(i+n-1)%n])
		b := vec(pos[(i+1)%n]).sub(pos[i])
		t := a.add(b).norm()
		side := t.cross(up[i]).norm()
		turn := b.norm().sub(a.norm()).scale(2 / (a.length() + b.length()))
		k[i] = turn.dot(side)
		w[i] = (a.length() + b.length()) / 2
	}
	return k, w
}

func bendingEnergy(k, w []float64) (energy, peak float64) {
	for i := range k {
		energy += k[i] * k[i] * w[i]
		peak = max(peak, math.Abs(k[i]))
	}
	return energy, peak
}

// TestLineStaysInsideTrackWithLessCurvature is the issue's first acceptance check: on every kiln track layout the line keeps the margin from both edges and bends less than the centreline, measured here from the points alone.
func TestLineStaysInsideTrackWithLessCurvature(t *testing.T) {
	for _, layout := range presets {
		l, wp := solvePreset(t, layout)
		margin := DefaultOptions().Margin
		// The waypoints' straight segments cut inside the curve they sample by up to their sagitta, which a point on the outer edge may lie beyond.
		sagitta := 1e-3
		for i, w := range wp.Waypoints {
			seg := vec(wp.Waypoints[(i+1)%len(wp.Waypoints)].Position).sub(w.Position).length()
			sagitta = max(sagitta, seg*seg*math.Abs(w.Curvature)/8+1e-3)
		}
		for i, st := range l.Stations {
			if math.Abs(st.Offset) > st.HalfWidth-margin+1e-3 {
				t.Errorf("%s: station %d offset %v leaves the track's %v m less the %v m margin", layout, i, st.Offset, st.HalfWidth, margin)
			}
			// Independently of the station's own offset: no point of the line is further from the centreline than its half width.
			if d := distanceToPolyline(st.Position, wp.Waypoints); d > wp.TrackWidth/2-margin+sagitta {
				t.Errorf("%s: station %d is %v m from the centreline, more than %v", layout, i, d, wp.TrackWidth/2-margin)
			}
		}
		pos, up := make([][3]float64, len(l.Stations)), make([][3]float64, len(l.Stations))
		for i, st := range l.Stations {
			pos[i], up[i] = st.Position, st.Up
		}
		lineE, linePeak := bendingEnergy(lateralCurvature(pos, up))
		cpos, cup := make([][3]float64, len(wp.Waypoints)), make([][3]float64, len(wp.Waypoints))
		for i, w := range wp.Waypoints {
			cpos[i], cup[i] = w.Position, w.Up
		}
		centreE, centrePeak := bendingEnergy(lateralCurvature(cpos, cup))
		if !(lineE < 0.9*centreE) || !(linePeak < centrePeak) {
			t.Errorf("%s: line bends %v (peak %v 1/m), centreline %v (peak %v)", layout, lineE, linePeak, centreE, centrePeak)
		}
		if !(l.Curvature.Energy < l.CentrelineCurvature.Energy) || !(l.Curvature.Max < l.CentrelineCurvature.Max) {
			t.Errorf("%s: reported curvature %+v is not below the centreline's %+v", layout, l.Curvature, l.CentrelineCurvature)
		}
		if !(l.LapLength < l.CentrelineLength) {
			t.Errorf("%s: line %v m is not shorter than the centreline %v m", layout, l.LapLength, l.CentrelineLength)
		}
	}
}

func distanceToPolyline(p [3]float64, wps []scenespline.TrackWaypoint) float64 {
	best := math.Inf(1)
	for i := range wps {
		a, b := vec(wps[i].Position), vec(wps[(i+1)%len(wps)].Position)
		ab := b.sub(a)
		u := min(max(vec(p).sub(a).dot(ab)/ab.dot(ab), 0), 1)
		best = min(best, vec(p).sub(a.add(ab.scale(u))).length())
	}
	return best
}

// TestWaypointsResolveOnTrack reads the line's -waypoints back as a track and solves it again: each waypoint's width is the road around the line's point, not the track's width moved onto the line, so the new line still keeps within the real track.
func TestWaypointsResolveOnTrack(t *testing.T) {
	for _, layout := range []string{scenespline.TrackLayoutGP, scenespline.TrackLayoutKart} {
		l, wp := solvePreset(t, layout)
		sagitta := 1e-3
		for i, w := range wp.Waypoints {
			seg := vec(wp.Waypoints[(i+1)%len(wp.Waypoints)].Position).sub(w.Position).length()
			sagitta = max(sagitta, seg*seg*math.Abs(w.Curvature)/8+1e-3)
		}
		lw := l.Waypoints()
		for i, w := range lw.Waypoints {
			st := l.Stations[i]
			if want := 2 * (st.HalfWidth - math.Abs(st.Offset)); math.Abs(w.Width-want) > 1e-5 {
				t.Errorf("%s: waypoint %d is %v m wide, want the %v m of road around the line", layout, i, w.Width, want)
			}
		}
		tr, err := FromWaypoints(lw)
		if err != nil {
			t.Fatal(err)
		}
		again, err := Solve(tr, DefaultOptions())
		if err != nil {
			t.Fatalf("%s: %v", layout, err)
		}
		for i, st := range again.Stations {
			if d := distanceToPolyline(st.Position, wp.Waypoints); d > wp.TrackWidth/2+sagitta {
				t.Errorf("%s: re-solved station %d is %v m from the centreline, off the %v m half width", layout, i, d, wp.TrackWidth/2)
			}
		}
	}
}

// circleTrack is a flat circle of the given radius and width, driven clockwise seen from above so the turn is to the right.
func circleTrack(radius, width float64, points int) Track {
	tr := Track{Layout: "circle"}
	for i := range points {
		a := 2 * math.Pi * float64(i) / float64(points)
		pos := [3]float64{radius * math.Cos(a), 0, radius * math.Sin(a)}
		// Moving with increasing angle; the centre is to the right when the right vector points inward.
		right := [3]float64{-math.Cos(a), 0, -math.Sin(a)}
		tan := vec{-math.Sin(a), 0, math.Cos(a)}
		up := vec(right).cross(tan)
		tr.Points = append(tr.Points, TrackPoint{Pos: pos, Right: right, Up: up, Width: width})
	}
	return tr
}

// TestCircleTakesOutsideAtGripLimit holds the solver to the exact answer on a circle: the least bending energy, 2π over the radius, lies on the outer edge, and a flat circle is driven at the steady speed whose cornering takes all the grip.
func TestCircleTakesOutsideAtGripLimit(t *testing.T) {
	const radius, width = 50.0, 12.0
	opt := DefaultOptions()
	opt.Margin = 1
	l, err := Solve(circleTrack(radius, width, 360), opt)
	if err != nil {
		t.Fatal(err)
	}
	if up := l.Stations[0].Up; up[1] < 0.999 {
		t.Fatalf("up %v; the test circle should be flat with +Y up", up)
	}
	outer := radius + width/2 - opt.Margin
	for i, st := range l.Stations {
		if r := math.Hypot(st.Position[0], st.Position[2]); math.Abs(r-outer) > 0.01 {
			t.Fatalf("station %d lies %v m from the centre, want the outer bound %v", i, r, outer)
		}
	}
	v := math.Sqrt(opt.Friction * Gravity * outer)
	if math.Abs(l.MinSpeed-v) > 0.01*v || math.Abs(l.TopSpeed-v) > 0.01*v {
		t.Fatalf("speeds %v..%v, want %v throughout", l.MinSpeed, l.TopSpeed, v)
	}
	if want := 2 * math.Pi * outer / v; math.Abs(l.LapTime-want) > 0.01*want {
		t.Fatalf("lap time %v, want %v", l.LapTime, want)
	}
}

// TestSpeedsRespectLimits is the issue's second acceptance check: every speed is within its station's cornering limit and the top speed, the grip a flat track's corners use is within friction, and no segment accelerates or brakes harder than the limits.
func TestSpeedsRespectLimits(t *testing.T) {
	for _, spec := range []scenespline.TrackSpec{{Layout: scenespline.TrackLayoutOval, BankDeg: 0, BankSet: true}, {Layout: scenespline.TrackLayoutKart}, {Layout: scenespline.TrackLayoutGP}} {
		tr, _ := presetTrack(t, spec)
		opt := DefaultOptions()
		l, err := Solve(tr, opt)
		if err != nil {
			t.Fatal(err)
		}
		flat := spec.BankSet && spec.BankDeg == 0
		n := len(l.Stations)
		pos, up := make([][3]float64, n), make([][3]float64, n)
		for i, st := range l.Stations {
			pos[i], up[i] = st.Position, st.Up
		}
		kap, _ := lateralCurvature(pos, up)
		lap := 0.0
		for i, st := range l.Stations {
			next := l.Stations[(i+1)%n]
			if st.Speed > st.SpeedLimit+1e-6 || st.SpeedLimit > opt.MaxSpeed+1e-6 || st.Speed < MinSpeed {
				t.Errorf("%s: station %d speed %v, limit %v, top %v", spec.Layout, i, st.Speed, st.SpeedLimit, opt.MaxSpeed)
			}
			if flat && st.Speed*st.Speed*math.Abs(kap[i]) > opt.Friction*Gravity*1.01 {
				t.Errorf("%s: station %d corners at %v m/s² with %v of grip", spec.Layout, i, st.Speed*st.Speed*math.Abs(kap[i]), opt.Friction*Gravity)
			}
			ds := vec(next.Position).sub(st.Position).length()
			a := (next.Speed*next.Speed - st.Speed*st.Speed) / (2 * ds)
			if a > opt.Accel*(1+1e-4)+1e-4 || a < -opt.Brake*(1+1e-4)-1e-4 {
				t.Errorf("%s: station %d accelerates %v m/s², limits %v and -%v", spec.Layout, i, a, opt.Accel, opt.Brake)
			}
			// The friction ellipse holds at the segment's slower end, the station each pass of the profile evaluates: the first accelerating, the last braking. Only a station whose limit is its cornering limit, below the top speed and above the floor, tells how much grip cornering uses.
			at, limit := st, opt.Accel
			if a < 0 {
				at, limit = next, opt.Brake
			}
			if at.SpeedLimit < opt.MaxSpeed-1e-6 && at.SpeedLimit > MinSpeed+1e-6 {
				r := at.Speed / at.SpeedLimit
				if use := (a/limit)*(a/limit) + r*r*r*r; use > 1+1e-3 {
					t.Errorf("%s: station %d uses %v of the friction ellipse (%v m/s² at %v of %v m/s)", spec.Layout, i, use, a, at.Speed, at.SpeedLimit)
				}
			}
			lap += 2 * ds / (st.Speed + next.Speed)
		}
		if math.Abs(lap-l.LapTime) > 1e-3 {
			t.Errorf("%s: lap time %v, the stations add up to %v", spec.Layout, l.LapTime, lap)
		}
		if !(l.MinSpeed < l.TopSpeed) {
			t.Errorf("%s: speeds %v..%v do not vary", spec.Layout, l.MinSpeed, l.TopSpeed)
		}
	}
}

// TestCornerLimit checks the grip limit against the textbook banked-curve speed v² = gR(sinθ + μcosθ)/(cosθ - μsinθ).
func TestCornerLimit(t *testing.T) {
	const r, mu = 40.0, 0.9
	if got, want := cornerLimit(vec{1 / r, 0, 0}, vec{0, 1, 0}, mu), math.Sqrt(mu*Gravity*r); math.Abs(got-want) > 1e-9 {
		t.Fatalf("flat: %v, want %v", got, want)
	}
	th := 20 * math.Pi / 180
	up := vec{math.Sin(th), math.Cos(th), 0} // leaning toward the turn's centre at +X
	want := math.Sqrt(Gravity * r * (math.Sin(th) + mu*math.Cos(th)) / (math.Cos(th) - mu*math.Sin(th)))
	if got := cornerLimit(vec{1 / r, 0, 0}, up, mu); math.Abs(got-want) > 1e-9 {
		t.Fatalf("banked: %v, want %v", got, want)
	}
	if got := cornerLimit(vec{1 / r, 0, 0}, vec{math.Sin(th), math.Cos(th), 0}, 1/math.Tan(th)+0.01); !math.IsInf(got, 1) {
		t.Fatalf("a bank steeper than the friction cone's complement should never slide, got %v", got)
	}
	if got, want := cornerLimit(vec{0, -1 / r, 0}, vec{0, 1, 0}, mu), math.Sqrt(Gravity*r); math.Abs(got-want) > 1e-9 {
		t.Fatalf("crest: %v, want %v where the road lets go", got, want)
	}
}

// TestCheckpointsOrderedAndPerpendicular is the issue's third acceptance check: gates follow the lap in order, each one square across the track, and the line runs through every one inside its width.
func TestCheckpointsOrderedAndPerpendicular(t *testing.T) {
	for _, layout := range presets {
		l, _ := solvePreset(t, layout)
		if len(l.Checkpoints) != DefaultOptions().Checkpoints {
			t.Fatalf("%s: %d checkpoints", layout, len(l.Checkpoints))
		}
		spacing := l.CentrelineLength / float64(len(l.Checkpoints))
		for i, cp := range l.Checkpoints {
			n, r, u := vec(cp.Normal), vec(cp.Right), vec(cp.Up)
			if math.Abs(n.dot(r)) > 1e-5 || math.Abs(n.dot(u)) > 1e-5 || math.Abs(r.dot(u)) > 1e-5 || math.Abs(r.cross(n).dot(u)-1) > 1e-5 {
				t.Errorf("%s: gate %d axes are not an orthonormal right, up and normal: %v %v %v", layout, i, r, u, n)
			}
			q := physics3d.Quat{X: float32(cp.Rotation[0]), Y: float32(cp.Rotation[1]), Z: float32(cp.Rotation[2]), W: float32(cp.Rotation[3])}
			x, z := q.RotateVec(physics3d.Vec3{X: 1}), q.RotateVec(physics3d.Vec3{Z: -1})
			if (vec{float64(x.X), float64(x.Y), float64(x.Z)}).sub(r).length() > 1e-5 || (vec{float64(z.X), float64(z.Y), float64(z.Z)}).sub(n).length() > 1e-5 {
				t.Errorf("%s: gate %d rotation maps +X to %v and -Z to %v, want %v and %v", layout, i, x, z, r, n)
			}
			if math.Abs(cp.LineOffset) > cp.HalfExtents[0]+1e-6 {
				t.Errorf("%s: the line passes gate %d %v m off centre, outside its half width %v", layout, i, cp.LineOffset, cp.HalfExtents[0])
			}
			if cp.Index != i {
				t.Errorf("%s: gate %d has index %d", layout, i, cp.Index)
			}
			if i == 0 {
				if cp.LineS != 0 || cp.LineTime != 0 || cp.CentreS != 0 {
					t.Errorf("%s: the start/finish gate is at %v m, %v s along the line", layout, cp.LineS, cp.LineTime)
				}
				continue
			}
			prev := l.Checkpoints[i-1]
			if !(cp.LineS > prev.LineS && cp.LineTime > prev.LineTime && cp.CentreS > prev.CentreS) {
				t.Errorf("%s: gate %d (%v m, %v s) does not follow gate %d (%v m, %v s)", layout, i, cp.LineS, cp.LineTime, i-1, prev.LineS, prev.LineTime)
			}
			if math.Abs(cp.CentreS-float64(i)*spacing) > 2*DefaultOptions().Spacing {
				t.Errorf("%s: gate %d is %v m along the centreline, want about %v", layout, i, cp.CentreS, float64(i)*spacing)
			}
			// The gate is square to the track: its normal runs along the line where the line crosses it.
			if st := l.Stations[cp.Station]; vec(st.Tangent).dot(n) < 0.8 {
				t.Errorf("%s: gate %d faces %v, the line runs %v", layout, i, n, st.Tangent)
			}
		}
	}
}

// TestDenseCheckpointsStayOrderedOrFail packs gates closer than the line's stations on tight layouts, where the line cutting a corner on the inside meets neighbouring gate planes on one segment or in reverse: Solve either returns gates the line crosses in order, a gate's depth apart, in a document that parses back, or refuses with what to lower.
func TestDenseCheckpointsStayOrderedOrFail(t *testing.T) {
	refused := 0
	for _, c := range []struct {
		layout       string
		width, scale float64
		checkpoints  int
	}{
		{scenespline.TrackLayoutKart, 12, 0.5, 54},
		{scenespline.TrackLayoutGP, 12, 1, 163},
		{scenespline.TrackLayoutRally, 12, 0.5, 53},
		{scenespline.TrackLayoutOval, 30, 0.5, 61},
		{scenespline.TrackLayoutKart, 12, 0.5, 20},
	} {
		tr, _ := presetTrack(t, scenespline.TrackSpec{Layout: c.layout, Width: c.width, Scale: c.scale})
		opt := DefaultOptions()
		opt.Checkpoints = c.checkpoints
		l, err := Solve(tr, opt)
		if err != nil {
			if !strings.Contains(err.Error(), "lower -checkpoints") {
				t.Errorf("%s with %d gates: %v", c.layout, c.checkpoints, err)
			}
			refused++
			continue
		}
		data, err := l.Encode()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Parse(data); err != nil {
			t.Errorf("%s with %d gates: %v", c.layout, c.checkpoints, err)
		}
		for i := 1; i < len(l.Checkpoints); i++ {
			if gap := l.Checkpoints[i].LineS - l.Checkpoints[i-1].LineS; gap < opt.GateDepth-1e-6 {
				t.Errorf("%s with %d gates: gate %d lies %v m after gate %d along the line, under the %v m gate depth", c.layout, c.checkpoints, i, gap, i-1, opt.GateDepth)
			}
		}
		wp, flagged := l.Waypoints(), 0
		for _, w := range wp.Waypoints {
			if w.IsCheckpoint {
				flagged++
			}
		}
		if flagged != wp.CheckpointCount || flagged == 0 {
			t.Errorf("%s with %d gates: the waypoints flag %d checkpoints and count %d", c.layout, c.checkpoints, flagged, wp.CheckpointCount)
		}
		if last := l.Checkpoints[len(l.Checkpoints)-1].LineS; l.LapLength-last < opt.GateDepth-1e-6 {
			t.Errorf("%s with %d gates: the last gate lies %v m before the finish line", c.layout, c.checkpoints, l.LapLength-last)
		}
	}
	if refused == 0 {
		t.Error("no dense layout was refused; the cases no longer reach gates the line crosses out of order")
	}
}

// TestGhostLapsVehicle3dRace drives the ghost lap through the gates in NSGo Game's own physics, as a game would: a kinematic chassis posed from vehicle3d.Ghost.Pose each step through box triggers placed from the checkpoints, counted by vehicle3d.Race, completes the lap in the ghost's time after entering every gate in order.
func TestGhostLapsVehicle3dRace(t *testing.T) {
	l, _ := solvePreset(t, scenespline.TrackLayoutGP)
	const rate = 60
	car := vehicle3d.ReferenceConfig()
	g, err := l.Ghost(GhostOptions{Name: "gp", Rate: rate, Interval: 2, RideHeight: CarRideHeight(car)})
	if err != nil {
		t.Fatal(err)
	}
	w := physics3d.NewWorld()
	gates := make([]*physics3d.Body, len(l.Checkpoints))
	for i, cp := range l.Checkpoints {
		// vehicle3d.AddCheckpoint takes no rotation, so the trigger is built the same way with the gate's (https://github.com/nsgo-dev/nsgo-game/issues/4455).
		b := physics3d.NewStaticBody(physics3d.BoxShape(physics3d.Box{HalfExtents: physics3d.Vec3{X: float32(cp.HalfExtents[0]), Y: float32(cp.HalfExtents[1]), Z: float32(cp.HalfExtents[2])}}), physics3d.Vec3{X: float32(cp.Position[0]), Y: float32(cp.Position[1]), Z: float32(cp.Position[2])})
		b.Rot = physics3d.Quat{X: float32(cp.Rotation[0]), Y: float32(cp.Rotation[1]), Z: float32(cp.Rotation[2]), W: float32(cp.Rotation[3])}
		b.IsTrigger = true
		b.Tag = "checkpoint"
		gates[i] = w.AddBody(b)
	}
	race, err := vehicle3d.NewRace(1, gates...)
	if err != nil {
		t.Fatal(err)
	}
	h := car.ChassisHalfExtents
	pos, rot := g.Pose(0)
	body := physics3d.NewDynamicBody(physics3d.BoxShape(physics3d.Box{HalfExtents: physics3d.Vec3{X: h[0], Y: h[1], Z: h[2]}}), pos, car.Mass)
	body.Rot, body.Kinematic = rot, true
	chassis := w.AddBody(body)
	racer := race.AddRacer(chassis, "ghost")
	var entered []int
	w.OnTrigger = func(ev physics3d.ContactEvent) {
		if ev.Kind == physics3d.ContactEnter {
			for i, b := range gates {
				if b == ev.BodyA || b == ev.BodyB {
					entered = append(entered, i)
				}
			}
		}
		race.Observe(ev)
	}
	for step := 1; !racer.Finished && step <= g.LapSteps+rate; step++ {
		race.Tick()
		chassis.Pos, chassis.Rot = g.Pose(float64(step))
		w.Step(time.Second / rate)
	}
	if !racer.Finished {
		t.Fatalf("the ghost did not finish the lap; it entered gates %v", entered)
	}
	want := make([]int, 0, len(gates)+1)
	for i := range gates {
		want = append(want, i)
	}
	want = append(want, 0)
	if entered = slices.Compact(entered); !slices.Equal(entered, want) {
		t.Fatalf("gates entered %v, want %v", entered, want)
	}
	// The chassis' nose reaches the finish gate's box a few steps before its centre crosses the line.
	if racer.LastLap > g.LapSteps || racer.LastLap < g.LapSteps-rate/4 {
		t.Fatalf("lap took %d steps, the ghost %d", racer.LastLap, g.LapSteps)
	}
}

// TestOutputsReparse is the issue's last acceptance check: the raceline document, the ghost and the waypoints each read back unchanged.
func TestOutputsReparse(t *testing.T) {
	l, _ := solvePreset(t, scenespline.TrackLayoutRally)
	data, err := l.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	again, err := back.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, again) {
		t.Fatal("the raceline document does not re-encode to the same bytes")
	}

	g, err := l.Ghost(GhostOptions{Name: "rally", Rate: 60, Interval: 3, RideHeight: 0.6})
	if err != nil {
		t.Fatal(err)
	}
	ghost, err := vehicle3d.EncodeGhost(g)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := vehicle3d.ParseGhost(ghost)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := vehicle3d.EncodeGhost(parsed); err != nil || !bytes.Equal(ghost, again) {
		t.Fatalf("the ghost does not round-trip: %v", err)
	}
	if want := int(math.Round(l.LapTime * 60)); parsed.LapSteps != want || parsed.Steps() != want {
		t.Fatalf("ghost lap %d steps, want %d", parsed.LapSteps, want)
	}
	// The ghost starts and ends on the start/finish line, at ride height above the road.
	start, _ := parsed.Pose(0)
	end, _ := parsed.Pose(float64(parsed.LapSteps))
	p0 := vec(l.Stations[0].Position).add(vec(l.Stations[0].Up).scale(0.6))
	for _, p := range []physics3d.Vec3{start, end} {
		if (vec{float64(p.X), float64(p.Y), float64(p.Z)}).sub(p0).length() > 1e-3 {
			t.Fatalf("ghost passes %v, want the start line at %v", p, p0)
		}
	}

	wp, err := json.Marshal(l.Waypoints())
	if err != nil {
		t.Fatal(err)
	}
	var file scenespline.TrackWaypointsFile
	dec := json.NewDecoder(bytes.NewReader(wp))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&file); err != nil {
		t.Fatal(err)
	}
	if len(file.Waypoints) != len(l.Stations) || file.CheckpointCount != len(l.Checkpoints) || file.LapLength != l.LapLength {
		t.Fatalf("waypoints: %d points, %d checkpoints, lap %v", len(file.Waypoints), file.CheckpointCount, file.LapLength)
	}
	if _, err := FromWaypoints(file); err != nil {
		t.Fatal(err)
	}
}

func TestParseRejects(t *testing.T) {
	l, _ := solvePreset(t, scenespline.TrackLayoutOval)
	data, _ := l.Encode()
	if _, err := Parse(bytes.Replace(data, []byte(`"version": 1`), []byte(`"version": 2`), 1)); err == nil {
		t.Fatal("version 2 parsed")
	}
	if _, err := Parse(bytes.Replace(data, []byte(`"margin"`), []byte(`"margins"`), 1)); err == nil {
		t.Fatal("an unknown field parsed")
	}
	bad := *l
	bad.Stations = slices.Clone(l.Stations)
	bad.Stations[3].Speed = bad.Stations[3].SpeedLimit + 1
	if err := bad.Validate(); err == nil {
		t.Fatal("a speed over its limit validated")
	}
}

func TestDeterministic(t *testing.T) {
	a, _ := solvePreset(t, scenespline.TrackLayoutFigure8)
	b, _ := solvePreset(t, scenespline.TrackLayoutFigure8)
	da, _ := a.Encode()
	db, _ := b.Encode()
	if !bytes.Equal(da, db) {
		t.Fatal("two solves of one track differ")
	}
}

// TestNarrowTrackKeepsCentre: where the track is no wider than the car, the line holds the centreline and says how much of the lap that is.
func TestNarrowTrackKeepsCentre(t *testing.T) {
	tr := circleTrack(30, 8, 120)
	for i := range 30 {
		tr.Points[i].Width = 1.5
	}
	l, err := Solve(tr, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if l.NarrowStations == 0 {
		t.Fatal("no narrow stations reported")
	}
	for i, st := range l.Stations {
		if st.HalfWidth <= DefaultOptions().Margin && math.Abs(st.Offset) > 1e-6 {
			t.Fatalf("station %d is %v m off a centreline too narrow to leave", i, st.Offset)
		}
	}
}

func TestOptionsAndInputErrors(t *testing.T) {
	tr := circleTrack(30, 10, 60)
	for name, mod := range map[string]func(*Options){
		"friction":    func(o *Options) { o.Friction = 0 },
		"accel":       func(o *Options) { o.Accel = -1 },
		"brake":       func(o *Options) { o.Brake = math.NaN() },
		"max speed":   func(o *Options) { o.MaxSpeed = 0 },
		"margin":      func(o *Options) { o.Margin = -1 },
		"spacing":     func(o *Options) { o.Spacing = 0 },
		"checkpoints": func(o *Options) { o.Checkpoints = 1 },
		"too many":    func(o *Options) { o.Checkpoints = 1000 },
		"gate":        func(o *Options) { o.GateHeight = 0 },
		"stations":    func(o *Options) { o.Spacing = 0.001 },
	} {
		opt := DefaultOptions()
		mod(&opt)
		if _, err := Solve(tr, opt); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := Solve(Track{Points: tr.Points[:3]}, DefaultOptions()); err == nil {
		t.Error("three points solved")
	}
	flipped := circleTrack(30, 10, 60)
	for i := range flipped.Points {
		r := flipped.Points[i].Right
		flipped.Points[i].Right = [3]float64{-r[0], -r[1], -r[2]}
	}
	if _, err := Solve(flipped, DefaultOptions()); err == nil {
		t.Error("a right vector pointing left solved")
	}
	if _, err := FromWaypoints(scenespline.TrackWaypointsFile{Closed: false}); err == nil {
		t.Error("an open track read")
	}
}

func TestCarDerivedOptions(t *testing.T) {
	car := vehicle3d.ReferenceConfig()
	if got := CarLimits(car); got != (Limits{Friction: 1.2, Accel: 5, Brake: 10, MaxSpeed: 40}) {
		t.Fatalf("limits %+v", got)
	}
	if got := CarHalfWidth(car); got != 0.9 {
		t.Fatalf("half width %v", got)
	}
	// Anchors 0.1 m below the centre of mass, 0.3 m of travel and 0.35 m wheels, less 1200·9.81/4/30000 m of sag.
	if got, want := CarRideHeight(car), 0.1+0.3+0.35-1200*Gravity/4/30000; math.Abs(got-want) > 2e-6 {
		t.Fatalf("ride height %v, want %v", got, want)
	}
}

func TestPreview(t *testing.T) {
	l, _ := solvePreset(t, scenespline.TrackLayoutKart)
	img := l.Preview(160)
	if img.Rect.Dx() != 160 || img.Rect.Dy() != 160 {
		t.Fatalf("preview %v", img.Rect)
	}
	seen := map[color.NRGBA]bool{}
	slow, fast := false, false
	for y := range 160 {
		for x := range 160 {
			c := img.NRGBAAt(x, y)
			seen[c] = true
			slow = slow || (c.B > 0xc0 && c.R < 0x80)
			fast = fast || (c.R > 0xc0 && c.G < 0x90 && c.B < 0x80)
		}
	}
	for name, c := range map[string]color.NRGBA{"start line": previewStart, "edge": previewEdge, "road": previewRoad} {
		if !seen[c] {
			t.Errorf("no %s pixels", name)
		}
	}
	if !slow || !fast {
		t.Errorf("the line is not coloured blue where slow (%v) and red where fast (%v)", slow, fast)
	}
	if !bytes.Equal(l.Preview(160).Pix, img.Pix) {
		t.Fatal("two previews differ")
	}
}
