package pathexport

import (
	"bytes"
	"encoding/json"
	"flag"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/camera"
	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

var update = flag.Bool("update", false, "rewrite the engine goldens in testdata")

func near3(t *testing.T, what string, got, want [3]float64, tol float64) {
	t.Helper()
	if length(sub(got, want)) > tol {
		t.Fatalf("%s = %v, want %v (tolerance %g)", what, got, want, tol)
	}
}

func f64(v float64) *float64 { return &v }

// curvePoints is an uneven open 3D curve, so the centripetal knot spacing matters.
var curvePoints = []scenescatter.CurveControlPoint{
	{Pos: [3]float64{0, 0, 0}},
	{Pos: [3]float64{2, 0.5, 0.3}, TiltDeg: 20},
	{Pos: [3]float64{2.5, 1, 3}},
	{Pos: [3]float64{6, 0.2, 3.5}, TiltDeg: -35},
	{Pos: [3]float64{7, 0, 0}},
}

// samePath checks that the path's Bezier segments pass through kiln curve's samples at the same parameter: each span of segs samples is one segment.
func samePath(t *testing.T, p Path, spec scenescatter.CurveMeshSpec, tol float64) {
	t.Helper()
	samples, err := scenescatter.SampleCurve(spec)
	if err != nil {
		t.Fatal(err)
	}
	segs := spec.Segments
	if want := p.Segments()*segs + 1; len(samples) != want {
		t.Fatalf("%d samples, want %d", len(samples), want)
	}
	for s := range p.Segments() {
		p0, p1, p2, p3 := p.Segment(s)
		for k := 0; k <= segs; k++ {
			near3(t, "segment point", bezier(p0, p1, p2, p3, float64(k)/float64(segs)), samples[s*segs+k].Pos, tol)
		}
	}
}

func TestCatmullRomHandlesReproduceKilnCurve(t *testing.T) {
	for _, closed := range []bool{false, true} {
		spec := scenescatter.CurveMeshSpec{Name: "rail", Spline: scenescatter.CurveSplineCatmullRom, Segments: 12, Closed: closed, Points: curvePoints}
		p, err := FromCurve(spec)
		if err != nil {
			t.Fatal(err)
		}
		if p.Closed != closed || len(p.Points) != len(curvePoints) {
			t.Fatalf("closed %v: got closed %v with %d points", closed, p.Closed, len(p.Points))
		}
		samePath(t, p, spec, 1e-9)
		for i := range p.Points {
			if closed || i > 0 && i < len(p.Points)-1 {
				if m := p.Mode(i); m != ModeSmooth {
					t.Fatalf("point %d mode %s, want smooth", i, m)
				}
			}
		}
	}
}

func TestBezierHandlesReproduceKilnCurve(t *testing.T) {
	pts := append([]scenescatter.CurveControlPoint(nil), curvePoints...)
	pts[2].HandleOut = &[3]float64{3.5, 2, 3.2}
	spec := scenescatter.CurveMeshSpec{Spline: scenescatter.CurveSplineBezier, Segments: 10, Points: pts}
	p, err := FromCurve(spec)
	if err != nil {
		t.Fatal(err)
	}
	samePath(t, p, spec, 1e-9)
	if m := p.Mode(2); m != ModeBroken {
		t.Fatalf("a point with one explicit handle is %s, want broken", m)
	}
}

func TestPolylineIsLinear(t *testing.T) {
	spec := scenescatter.CurveMeshSpec{Spline: scenescatter.CurveSplinePolyline, Points: curvePoints}
	p, err := FromCurve(spec)
	if err != nil {
		t.Fatal(err)
	}
	for i := range p.Points {
		if p.Mode(i) != ModeLinear {
			t.Fatalf("point %d is %s", i, p.Mode(i))
		}
	}
	p0, p1, p2, p3 := p.Segment(1)
	near3(t, "linear midpoint", bezier(p0, p1, p2, p3, 0.5), scale(add(curvePoints[1].Pos, curvePoints[2].Pos), 0.5), 1e-12)
}

// TestSampledCurveWithinTolerance: a NURBS curve, which no Bezier through its control points follows, becomes a Catmull-Rom spline through its samples that stays within two millimetres of the curve sampled sixteen times as finely.
func TestSampledCurveWithinTolerance(t *testing.T) {
	spec := scenescatter.CurveMeshSpec{Spline: scenescatter.CurveSplineNURBS, Segments: 16, Points: curvePoints}
	p, err := FromCurve(spec)
	if err != nil {
		t.Fatal(err)
	}
	if p.Attrs["spline"] != "sampled nurbs" {
		t.Fatalf("attrs %v", p.Attrs)
	}
	fine := spec
	fine.Segments = 256
	samples, err := scenescatter.SampleCurve(fine)
	if err != nil {
		t.Fatal(err)
	}
	// The distance from each segment's midpoint to the finely sampled curve.
	worst := 0.0
	for s := range p.Segments() {
		p0, p1, p2, p3 := p.Segment(s)
		m := bezier(p0, p1, p2, p3, 0.5)
		best := math.Inf(1)
		for i := 1; i < len(samples); i++ {
			a, b := samples[i-1].Pos, samples[i].Pos
			ab := sub(b, a)
			u := max(0, min(1, dot(sub(m, a), ab)/max(dot(ab, ab), 1e-18)))
			best = min(best, length(sub(m, add(a, scale(ab, u)))))
		}
		worst = max(worst, best)
	}
	if worst > 2e-3 {
		t.Fatalf("sampled spline strays %.2g m from the curve", worst)
	}
}

func TestCurveCarriesFramesAndScale(t *testing.T) {
	spec := scenescatter.CurveMeshSpec{Spline: scenescatter.CurveSplineCatmullRom, Profile: scenescatter.CurveProfileRect, Width: 0.5, Points: []scenescatter.CurveControlPoint{
		{Pos: [3]float64{0, 0, 0}, TiltDeg: 90, Radius: f64(2)},
		{Pos: [3]float64{1, 0, 0}, TiltDeg: 90, Radius: f64(2)},
		{Pos: [3]float64{2, 0, 0}, TiltDeg: 90, Radius: f64(2)},
	}}
	p, err := FromCurve(spec)
	if err != nil {
		t.Fatal(err)
	}
	for i, pt := range p.Points {
		// Along +X the Bishop frame starts with up +Y; a right-handed 90 degree tilt about +X turns it to +Z.
		near3(t, "up", pt.Up, [3]float64{0, 0, 1}, 1e-9)
		if pt.Scale != 2 || pt.Width != 1 {
			t.Fatalf("point %d scale %v width %v, want 2 and 1", i, pt.Scale, pt.Width)
		}
	}
	if got := godotTilts(&p); math.Abs(got[0]-math.Pi/2) > 1e-9 || math.Abs(got[2]-math.Pi/2) > 1e-9 {
		t.Fatalf("godot tilts %v, want pi/2", got)
	}
	if got := nsgoTilts(&p); math.Abs(got[1]-90) > 1e-9 {
		t.Fatalf("nsgo tilts %v, want 90", got)
	}
}

// bankedLoop is a closed racing line on a horizontal circle, banked by bank degrees toward the centre at every point.
func bankedLoop(n int, bank float64) Path {
	pos := make([][3]float64, n)
	for i := range n {
		a := 2 * math.Pi * float64(i) / float64(n)
		pos[i] = [3]float64{10 * math.Cos(a), 1, 10 * math.Sin(a)}
	}
	p := Path{Name: "loop", Closed: true, Points: withHandles(pos, true, false)}
	for i := range p.Points {
		tan := p.Tangent(i)
		p.Points[i].Up = rotate([3]float64{0, 1, 0}, tan, bank*math.Pi/180)
	}
	return p
}

func TestClosedLoopTilts(t *testing.T) {
	p := bankedLoop(12, 15)
	g := godotTilts(&p)
	if len(g) != 13 {
		t.Fatalf("godot lists %d tilts for 12 points of a loop, want 13", len(g))
	}
	for i, v := range g {
		if math.Abs(v-15*math.Pi/180) > 1e-3 {
			t.Fatalf("godot tilt %d = %v, want the bank", i, v)
		}
	}
	for i, v := range nsgoTilts(&p) {
		if math.Abs(v-15) > 1e-6 {
			t.Fatalf("nsgo tilt %d = %v, want 15", i, v)
		}
	}
}

// TestNSGoTiltsRollTheRuntimeFrame builds NSGo Game's own camera.Path3D from the exported points and checks its frame's up at each point is the path's up.
func TestNSGoTiltsRollTheRuntimeFrame(t *testing.T) {
	for _, closed := range []bool{false, true} {
		spec := scenescatter.CurveMeshSpec{Spline: scenescatter.CurveSplineCatmullRom, Closed: closed, TwistDeg: 40, Points: curvePoints}
		p, err := FromCurve(spec)
		if err != nil {
			t.Fatal(err)
		}
		tilts := nsgoTilts(&p)
		pts := make([]camera.PathPoint3D, len(p.Points))
		for i, pt := range p.Points {
			pts[i] = camera.PathPoint3D{Pos: v32(pt.Pos), In: v32(pt.In), Out: v32(pt.Out), Tilt: float32(tilts[i] * math.Pi / 180)}
		}
		rt := camera.NewPath3D(pts, closed)
		for i := range p.Points {
			d := float32(0)
			if i > 0 {
				d = camera.NewPath3D(pts[:i+1], false).Length()
			}
			// Just past an inner point, so the frame is the next segment's; the closed curve turns sharply at its first point, so that one is read exactly at the start.
			if i > 0 && (i < len(p.Points)-1 || closed) {
				d += 1e-4
			}
			f := rt.FrameAtDistance(d)
			want := p.UpAt(i, [3]float64{float64(f.Tangent.X), float64(f.Tangent.Y), float64(f.Tangent.Z)})
			near3(t, "nsgo runtime up", [3]float64{float64(f.Up.X), float64(f.Up.Y), float64(f.Up.Z)}, want, 2e-3)
		}
	}
}

func v32(v [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

// TestGodotTiltsAgreeWithItsFrame: the frame godotTilts carries, rolled by the tilt, gives each point's up; on a twisted closed curve the loop correction keeps the first and repeated last tilt the same roll.
func TestGodotTiltsAgreeWithItsFrame(t *testing.T) {
	spec := scenescatter.CurveMeshSpec{Spline: scenescatter.CurveSplineCatmullRom, Closed: true, TwistDeg: 0, Points: curvePoints}
	p, err := FromCurve(spec)
	if err != nil {
		t.Fatal(err)
	}
	g := godotTilts(&p)
	if d := math.Remainder(g[len(g)-1]-g[0], 2*math.Pi); math.Abs(d) > 1e-6 {
		t.Fatalf("loop end tilt %v and start %v differ", g[len(g)-1], g[0])
	}
}

func TestEngineAxesAndUnits(t *testing.T) {
	p := Path{Name: "probe", Points: []Point{
		{Pos: [3]float64{1, 2, 3}, Out: [3]float64{1, 0, 0}, In: [3]float64{-1, 0, 0}, Width: 2, Target: &[3]float64{4, 5, 6}},
		{Pos: [3]float64{4, 2, 3}, In: [3]float64{-1, 0, 0}, Out: [3]float64{1, 0, 0}},
	}}
	set := &Set{Name: "probe", Paths: []Path{p}}

	files, err := Files(set, "unity")
	if err != nil {
		t.Fatal(err)
	}
	var u unityDoc
	if err := json.Unmarshal(files[0].Data, &u); err != nil {
		t.Fatal(err)
	}
	k := u.Splines[0].Knots[0]
	near3(t, "unity position", k.Position, [3]float64{-1, 2, 3}, 1e-12)
	// The path runs along glTF +X, Unity -X: the knot's +Z turns to -X and its handles lie along its own Z.
	q := k.Rotation
	near3(t, "unity knot forward", quatRotate(q, [3]float64{0, 0, 1}), [3]float64{-1, 0, 0}, 1e-6)
	near3(t, "unity knot up", quatRotate(q, [3]float64{0, 1, 0}), [3]float64{0, 1, 0}, 1e-6)
	near3(t, "unity tangent out", k.TangentOut, [3]float64{0, 0, 1}, 1e-6)
	near3(t, "unity tangent in", k.TangentIn, [3]float64{0, 0, -1}, 1e-6)
	if k.Mode != "Continuous" {
		t.Fatalf("unity mode %s", k.Mode)
	}
	if got := u.Splines[0].Targets[:3]; got[0] != -4 || got[1] != 5 || got[2] != 6 {
		t.Fatalf("unity target %v", got)
	}

	files, err = Files(set, "unreal")
	if err != nil {
		t.Fatal(err)
	}
	var r unrealDoc
	if err := json.Unmarshal(files[0].Data, &r); err != nil {
		t.Fatal(err)
	}
	up := r.Splines[0].Points[0]
	near3(t, "unreal position", up.Position, [3]float64{100, 300, 200}, 1e-9)
	near3(t, "unreal leave tangent", up.LeaveTangent, [3]float64{300, 0, 0}, 1e-9)
	near3(t, "unreal up", up.Up, [3]float64{0, 0, 1}, 1e-9)
	near3(t, "unreal target", *up.Target, [3]float64{400, 600, 500}, 1e-9)
	if up.Width != 200 {
		t.Fatalf("unreal width %v cm, want 200", up.Width)
	}

	files, err = Files(set, "godot")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(files[0].Data), `"points": PackedVector3Array(-1, 0, 0, 1, 0, 0, 1, 2, 3, `) {
		t.Fatalf("godot curve:\n%s", files[0].Data)
	}

	files, err = Files(set, "nsgo")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(files[0].Data, sceneformat.ParseOptions{File: files[0].Name})
	if err != nil {
		t.Fatal(err)
	}
	if got := doc.Layers[0].Objects[0].Path3D.Points[0].P; got != [3]float32{1, 2, 3} {
		t.Fatalf("nsgo point %v", got)
	}
}

// TestUnrealTangentsReproduceTheCurve evaluates Unreal's Hermite segment (FMath::CubicInterp) from the exported tangents and checks it lands on the Bezier mapped into Unreal's frame.
func TestUnrealTangentsReproduceTheCurve(t *testing.T) {
	spec := scenescatter.CurveMeshSpec{Spline: scenescatter.CurveSplineCatmullRom, Points: curvePoints}
	p, err := FromCurve(spec)
	if err != nil {
		t.Fatal(err)
	}
	files, err := Files(&Set{Name: "c", Paths: []Path{p}}, "unreal")
	if err != nil {
		t.Fatal(err)
	}
	var r unrealDoc
	if err := json.Unmarshal(files[0].Data, &r); err != nil {
		t.Fatal(err)
	}
	pts := r.Splines[0].Points
	for s := range p.Segments() {
		a, b := pts[s], pts[s+1]
		p0, p1, p2, p3 := p.Segment(s)
		for _, u := range []float64{0.25, 0.5, 0.8} {
			u2, u3 := u*u, u*u*u
			var h [3]float64
			for c := range 3 {
				h[c] = (2*u3-3*u2+1)*a.Position[c] + (u3-2*u2+u)*a.LeaveTangent[c] + (u3-u2)*b.ArriveTangent[c] + (-2*u3+3*u2)*b.Position[c]
			}
			near3(t, "unreal hermite", h, unrealVec(bezier(p0, p1, p2, p3, u)), 1e-3)
		}
	}
}

func TestUnityKnotsRoundTrip(t *testing.T) {
	p := bankedLoop(8, 25)
	p.Points[3].Out = [3]float64{0.5, 2, 0.1}
	for k := range p.Points {
		kn := unityKnotOf(&p, k)
		q := kn.Rotation
		pt := p.Points[k]
		near3(t, "unity tangent in", quatRotate(q, kn.TangentIn), unityVec(pt.In), 1e-5)
		near3(t, "unity tangent out", quatRotate(q, kn.TangentOut), unityVec(pt.Out), 1e-5)
		tan := p.Tangent(k)
		near3(t, "unity up", quatRotate(q, [3]float64{0, 1, 0}), unityVec(p.UpAt(k, tan)), 1e-5)
	}
	if kn := unityKnotOf(&p, 3); kn.Mode != "Broken" {
		t.Fatalf("mode %s, want Broken", kn.Mode)
	}
}

func TestSourcesRoundTrip(t *testing.T) {
	track := scenespline.TrackWaypointsFile{Closed: true, Layout: "oval", Waypoints: []scenespline.TrackWaypoint{
		{Position: [3]float64{0, 0, 0}, Up: [3]float64{0, 1, 0}, Width: 12, SuggestedSpeedFraction: 1, IsCheckpoint: true},
		{Position: [3]float64{10, 0, 0}, Up: [3]float64{0, 0.9, 0.1}, Width: 12, SuggestedSpeedFraction: 0.5, BankDeg: 6},
		{Position: [3]float64{10, 0, 10}, Up: [3]float64{0, 1, 0}, Width: 12, SuggestedSpeedFraction: 0.7},
	}}
	tp := FromTrack("lap", track)
	if !tp.Closed || len(tp.Points) != 3 || tp.Points[1].Data["speedFraction"] != 0.5 || tp.Points[0].Data["checkpoint"] != 1 || tp.Points[1].Data["bank"] != 6 || tp.Points[2].Width != 12 || tp.Points[1].Up != track.Waypoints[1].Up {
		t.Fatalf("track path %+v", tp)
	}

	patrol := scenelighting.TacticalAIData{
		Waypoints: []scenelighting.PatrolWaypoint{{ID: 0, Position: [3]float64{0, 0, 0}}, {ID: 1, Position: [3]float64{4, 0, 0}}, {ID: 2, Position: [3]float64{4, 0, 4}}, {ID: 3, Position: [3]float64{0, 0, 4}}},
		PatrolRoutes: []scenelighting.PatrolRoute{
			{ID: 0, RegionID: 2, Waypoints: []int{0, 1, 2, 3, 0}, Closed: true},
			{ID: 1, RegionID: 2, Waypoints: []int{1, 2}},
		},
	}
	pp, err := FromPatrol(patrol)
	if err != nil {
		t.Fatal(err)
	}
	if len(pp) != 2 || !pp[0].Closed || len(pp[0].Points) != 4 || pp[0].Points[3].Data["waypoint"] != 3 || pp[0].Mode(1) != ModeLinear || pp[1].Closed || pp[0].Attrs["region"] != "2" {
		t.Fatalf("patrol paths %+v", pp)
	}

	graph := scenevertex.RoadLaneGraph{
		Lanes: []scenevertex.RoadLane{
			{ID: "e0_f0", Edge: "e0", Direction: "forward", From: "n0", To: "n1", Width: 3.5, Waypoints: []scenevertex.RoadLaneWaypoint{{Position: [3]float64{0, 0, 0}}, {Position: [3]float64{5, 0, 0}}, {Position: [3]float64{10, 0, 1}}}},
		},
		Connections: []scenevertex.RoadLaneConnection{
			{Index: 0, Node: "n1", From: "e0_f0", To: "e1_f0", Turn: "left", Waypoints: []scenevertex.RoadLaneWaypoint{{Position: [3]float64{10, 0, 1}}, {Position: [3]float64{11, 0, 3}}}},
		},
	}
	gp := FromLaneGraph(graph)
	if len(gp) != 2 || gp[0].Name != "e0_f0" || gp[0].Attrs["edge"] != "e0" || gp[0].Points[1].Width != 3.5 || gp[1].Attrs["turn"] != "left" || gp[1].Points[0].Width != 3.5 {
		t.Fatalf("lane graph paths %+v", gp)
	}

	to := func(x, y, z float32) *[3]float32 { return &[3]float32{x, y, z} }
	fov := float32(50)
	cs := cutscene.Cutscene{Tracks: []cutscene.Track{{ID: "cam", Kind: cutscene.TrackCamera, Clips: []cutscene.Clip{
		{Start: 0, Duration: cutscene.Duration(1e9), Action: cutscene.ActionMove, FromPos: to(0, 1, 5), ToPos: to(5, 1, 0), FromLookAt: to(0, 0, 0), ToLookAt: to(0, 0, 0), FOV: &fov},
		{Start: cutscene.Duration(1e9), Duration: cutscene.Duration(1e9), Action: cutscene.ActionMove, FromPos: to(5, 1, 0), ToPos: to(0, 1, -5), ToLookAt: to(0, 0, 0)},
		{Start: cutscene.Duration(2e9), Duration: cutscene.Duration(1e9), Action: cutscene.ActionMove, FromPos: to(0, 1, -5), ToPos: to(0, 1, 5), ToLookAt: to(0, 0, 0)},
	}}}}
	cp, err := FromCutscene(cs, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(cp) != 1 || !cp[0].Closed || len(cp[0].Points) != 3 || cp[0].Points[1].Data["time"] != 1 || cp[0].Points[1].Data["fov"] != 50 || *cp[0].Points[2].Target != [3]float64{} {
		t.Fatalf("camera rail %+v", cp)
	}

	mp := FromMarkers("route", []Marker{
		{Name: "wp1", Pos: [3]float64{0, 0, 0}, Data: map[string]float64{"wait": 2, "width": 3}},
		{Name: "wp2", Pos: [3]float64{3, 0, 0}, Up: [3]float64{0, 0, 1}},
	}, false, true)
	if mp.Points[0].Data["wait"] != 2 || mp.Points[0].Width != 3 || mp.Points[1].Up != [3]float64{0, 0, 1} || mp.Mode(0) != ModeLinear {
		t.Fatalf("marker path %+v", mp)
	}
}

// goldenSet is a fixed set of a banked closed rail with data, width and targets and an open linear route with attributes, so the goldens test the writers alone.
func goldenSet() *Set {
	loop := bankedLoop(4, 10)
	loop.Name = "rail"
	for i := range loop.Points {
		pt := &loop.Points[i]
		pt.Width = 3
		pt.Scale = 1 + 0.25*float64(i)
		pt.Data = map[string]float64{"speed": 0.5 + 0.1*float64(i), "checkpoint": float64(i % 2)}
		pt.Target = &[3]float64{0, 0, 0}
	}
	route := Path{Name: "route.1", Points: withHandles([][3]float64{{0, 0, 0}, {2, 0, 0}, {2, 1, 2}}, false, true), Attrs: map[string]string{"kind": "patrol", "region": "3"}}
	route.Points[1].Data = map[string]float64{"wait": 1.5}
	return &Set{Name: "level", Source: "test", Paths: []Path{loop, route}}
}

func TestEngineGoldens(t *testing.T) {
	for _, e := range Engines {
		files, err := Files(goldenSet(), e)
		if err != nil {
			t.Fatal(err)
		}
		again, err := Files(goldenSet(), e)
		if err != nil {
			t.Fatal(err)
		}
		for i, f := range files {
			if !bytes.Equal(f.Data, again[i].Data) {
				t.Fatalf("%s is not deterministic", f.Name)
			}
			golden(t, f.Name, f.Data)
		}
	}
}

func TestValidateRejects(t *testing.T) {
	for name, set := range map[string]*Set{
		"empty":      {Name: "x"},
		"one point":  {Name: "x", Paths: []Path{{Name: "a", Points: []Point{{}}}}},
		"duplicate":  {Name: "x", Paths: []Path{{Name: "a", Points: []Point{{}, {Pos: [3]float64{1, 0, 0}}}}, {Name: "a", Points: []Point{{}, {Pos: [3]float64{1, 0, 0}}}}}},
		"coincident": {Name: "x", Paths: []Path{{Name: "a", Points: []Point{{}, {}}}}},
		"nan":        {Name: "x", Paths: []Path{{Name: "a", Points: []Point{{Width: math.NaN()}, {Pos: [3]float64{1, 0, 0}}}}}},
	} {
		if err := set.Validate(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func golden(t *testing.T, name string, got []byte) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run with -update to write it)", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s differs from the golden:\n%s", name, got)
	}
}
