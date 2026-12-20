package pathexport

import (
	"bytes"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/tilemap"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// arcSampler samples a path densely by arc length, Kiln's own reading of the curve an engine should follow.
type arcSampler struct {
	pts [][3]float64
	cum []float64
}

func newArcSampler(p *Path) arcSampler {
	const steps = 4096
	a := arcSampler{pts: [][3]float64{p.Points[0].Pos}, cum: []float64{0}}
	for s := range p.Segments() {
		p0, p1, p2, p3 := p.Segment(s)
		for k := 1; k <= steps; k++ {
			q := bezier(p0, p1, p2, p3, float64(k)/steps)
			a.cum = append(a.cum, a.cum[len(a.cum)-1]+length(sub(q, a.pts[len(a.pts)-1])))
			a.pts = append(a.pts, q)
		}
	}
	return a
}

func (a arcSampler) length() float64 { return a.cum[len(a.cum)-1] }

func (a arcSampler) at(d float64) [3]float64 {
	i := 1
	for i < len(a.cum)-1 && a.cum[i] < d {
		i++
	}
	t := (d - a.cum[i-1]) / max(a.cum[i]-a.cum[i-1], 1e-12)
	return add(a.pts[i-1], scale(sub(a.pts[i], a.pts[i-1]), t))
}

// paths2D are an uneven open Catmull-Rom rail, a closed Catmull-Rom loop and an open polyline, in pixels.
func paths2D() *Set {
	rail := FromPoints2D("rail", [][2]float64{{0, 0}, {120, -40}, {180, 60}, {400, 20}, {460, 200}}, false, false)
	rail.Points[2].Data = map[string]float64{"wait": 1.5}
	loop := FromPoints2D("loop", [][2]float64{{0, 0}, {200, 0}, {260, 150}, {60, 220}}, true, false)
	loop.Attrs = map[string]string{"kind": "patrol"}
	line := FromPoints2D("bullet.rail", [][2]float64{{0, 0}, {300, 0}, {300, 300}}, false, true)
	return &Set{Name: "level", Source: "test", Paths: []Path{rail, loop, line}}
}

func TestNSGoPath2DSamplesLikeKiln(t *testing.T) {
	set := paths2D()
	files, err := Files2D(set, "nsgo", &Follower{Speed: 75, Mode: "loop", Rotates: true})
	if err != nil {
		t.Fatal(err)
	}
	reg := sceneformat.Path2DComponentRegistry()
	doc, err := sceneformat.ParseWith(files[0].Data, sceneformat.ParseOptions{File: files[0].Name, Components: reg})
	if err != nil {
		t.Fatalf("%v\n%s", err, files[0].Data)
	}
	objs := doc.Layers[0].Objects
	if len(objs) != len(set.Paths) {
		t.Fatalf("%d objects, want %d", len(objs), len(set.Paths))
	}
	built, err := sceneformat.Build(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	built.Update(time.Second)
	for i := range set.Paths {
		p := &set.Paths[i]
		bp, ok, err := sceneformat.ExtractPath2D(&objs[i])
		if err != nil || !ok {
			t.Fatalf("%s: path2d %v %v", p.Name, ok, err)
		}
		if bp.Closed() != p.Closed || bp.PointCount() != len(p.Points) {
			t.Fatalf("%s: closed %v with %d points, want %v with %d", p.Name, bp.Closed(), bp.PointCount(), p.Closed, len(p.Points))
		}
		a := newArcSampler(p)
		if got, want := float64(bp.Length()), a.length(); math.Abs(got-want) > 1e-3*want {
			t.Fatalf("%s: NSGo length %g, Kiln %g", p.Name, got, want)
		}
		if got, want := Length(p), a.length(); math.Abs(got-want) > 1e-3*want {
			t.Fatalf("%s: Length %g, sampled %g", p.Name, got, want)
		}
		for k := 0; k <= 64; k++ {
			d := a.length() * float64(k) / 64
			q := bp.PointAtDistance(float32(d))
			near3(t, p.Name+" point", [3]float64{float64(q.X), float64(q.Y), 0}, a.at(d), 0.05)
		}
		pf := built.PathFollower(objs[i].Children[0].ID)
		if pf == nil {
			t.Fatalf("%s: no follower", p.Name)
		}
		got := [3]float64{float64(pf.Object.Doc.X), float64(pf.Object.Doc.Y), 0}
		near3(t, p.Name+" follower after 1s", got, a.at(75), 0.05)
	}
}

func TestNSGoFollowerModes(t *testing.T) {
	set := &Set{Name: "x", Paths: []Path{FromPoints2D("a", [][2]float64{{0, 0}, {10, 0}}, false, true)}}
	reg := sceneformat.Path2DComponentRegistry()
	for _, tc := range []struct {
		mode           string
		loop, pingPong bool
	}{{"loop", true, false}, {"pingpong", true, true}, {"once", false, false}} {
		files, err := Files2D(set, "nsgo", &Follower{Speed: 12.5, Mode: tc.mode})
		if err != nil {
			t.Fatal(err)
		}
		doc, err := sceneformat.ParseWith(files[0].Data, sceneformat.ParseOptions{Components: reg})
		if err != nil {
			t.Fatal(err)
		}
		f := doc.Layers[0].Objects[0].Children[0]
		r, err := reg.Resolve(sceneformat.PathFollow2DComponentName, f.Components[sceneformat.PathFollow2DComponentName].(map[string]any))
		if err != nil {
			t.Fatal(err)
		}
		if r["speed"].(float64) != 12.5 || r["loop"].(bool) != tc.loop || r["pingPong"].(bool) != tc.pingPong || r["rotates"].(bool) {
			t.Fatalf("%s: follower %v", tc.mode, r)
		}
	}
	files, err := Files2D(set, "nsgo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(files[0].Data, []byte("path_follow2d")) || bytes.Contains(files[0].Data, []byte("children")) {
		t.Fatalf("no follower asked for:\n%s", files[0].Data)
	}
}

func TestFromTiledPolylinesAndPolygons(t *testing.T) {
	data, err := os.ReadFile("testdata/rails.tmx")
	if err != nil {
		t.Fatal(err)
	}
	m, err := tilemap.LoadTiled(data, tilemap.TilesetLoader{})
	if err != nil {
		t.Fatal(err)
	}
	paths, err := FromTiled(m, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		name   string
		closed bool
		pts    [][3]float64
	}{
		// The layer is offset by (8, -4) and the platform placed at (32, 48).
		{"platform", false, [][3]float64{{40, 44, 0}, {104, 44, 0}, {104, 12, 0}, {168, 12, 0}}},
		// Turned 90 degrees clockwise about (100, 100): +x runs down the screen.
		{"patrol", true, [][3]float64{{108, 96, 0}, {108, 116, 0}, {98, 116, 0}}},
		{"rails_4", false, [][3]float64{{8, -4, 0}, {18, 6, 0}}},
	}
	if len(paths) != len(want) {
		t.Fatalf("%d paths, want %d", len(paths), len(want))
	}
	for i, w := range want {
		p := paths[i]
		if p.Name != w.name || p.Closed != w.closed || len(p.Points) != len(w.pts) {
			t.Fatalf("path %d: %s closed %v with %d points, want %s closed %v with %d", i, p.Name, p.Closed, len(p.Points), w.name, w.closed, len(w.pts))
		}
		for k, pt := range p.Points {
			near3(t, p.Name+" point", pt.Pos, w.pts[k], 1e-4)
			if p.Mode(k) != ModeLinear {
				t.Fatalf("%s point %d is %s, want linear", p.Name, k, p.Mode(k))
			}
		}
	}
	if a := paths[0].Attrs; a["speed"] != "40" || a["type"] != "rail" || a["layer"] != "rails" || a["tiledId"] != "1" {
		t.Fatalf("platform attributes %v", a)
	}
	smooth, err := FromTiled(m, []string{"plat*"}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(smooth) != 1 || smooth[0].Name != "platform" || smooth[0].Mode(1) != ModeSmooth {
		t.Fatalf("plat* picked %+v", smooth)
	}
	if _, err := FromTiled(m, []string{"nothing"}, true); err == nil {
		t.Fatal("no error for a pattern that matches nothing")
	}
	set := &Set{Name: "rails", Paths: paths}
	if err := set.Validate2D(); err != nil {
		t.Fatal(err)
	}
}

func TestFromCurve2D(t *testing.T) {
	spec := scenescatter.CurveMeshSpec{Name: "arc", Spline: scenescatter.CurveSplineBezier, Points: []scenescatter.CurveControlPoint{{Pos: [3]float64{0, 0, 0}}, {Pos: [3]float64{50, -30, 0}}, {Pos: [3]float64{100, 0, 0}}}}
	p, err := FromCurve2D(spec)
	if err != nil {
		t.Fatal(err)
	}
	set := &Set{Name: "x", Paths: []Path{p}}
	if err := set.Validate2D(); err != nil {
		t.Fatal(err)
	}
	spec.Points[1].Pos[2] = 1
	if _, err := FromCurve2D(spec); err == nil || !strings.Contains(err.Error(), "z = 0") {
		t.Fatalf("off-plane curve: %v", err)
	}
}

func TestFromPoints2DSeamCloses(t *testing.T) {
	p := FromPoints2D("a", [][2]float64{{0, 0}, {10, 0}, {10, 10}, {0, 0}}, false, true)
	if !p.Closed || len(p.Points) != 3 {
		t.Fatalf("closed %v with %d points", p.Closed, len(p.Points))
	}
}

func TestParsePoints2D(t *testing.T) {
	pts, err := ParsePoints2D("0,0; 10.5,-3 ;")
	if err != nil || len(pts) != 2 || pts[1] != [2]float64{10.5, -3} {
		t.Fatalf("%v %v", pts, err)
	}
	for _, s := range []string{"0,0", "0,0;1,2,3", "0,0;a,1", "0,0;NaN,1"} {
		if _, err := ParsePoints2D(s); err == nil {
			t.Errorf("%q: no error", s)
		}
	}
}

func TestValidate2DRejects(t *testing.T) {
	big := make([][2]float64, sceneformat.MaxPath2DPoints+1)
	for i := range big {
		big[i] = [2]float64{float64(i), 0}
	}
	for name, set := range map[string]*Set{
		"off plane": {Name: "x", Paths: []Path{{Name: "a", Points: []Point{{}, {Pos: [3]float64{1, 0, 1}}}}}},
		"too many":  {Name: "x", Paths: []Path{FromPoints2D("a", big, false, true)}},
	} {
		if err := set.Validate2D(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	set := paths2D()
	if _, err := Files2D(set, "unity", nil); err == nil {
		t.Error("unity: no error")
	}
	if _, err := Files2D(set, "godot", &Follower{Mode: "bounce"}); err == nil {
		t.Error("bad mode: no error")
	}
	if _, err := Files2D(set, "godot", &Follower{Speed: -1, Mode: "loop"}); err == nil {
		t.Error("negative speed: no error")
	}
}

func TestEngine2DGoldens(t *testing.T) {
	for _, e := range Engines2D {
		files, err := Files2D(paths2D(), e, &Follower{Speed: 60, Mode: "pingpong"})
		if err != nil {
			t.Fatal(err)
		}
		again, err := Files2D(paths2D(), e, &Follower{Speed: 60, Mode: "pingpong"})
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
