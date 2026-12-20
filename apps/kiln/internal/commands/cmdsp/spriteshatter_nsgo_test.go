package cmdsp

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/math2d"
	"github.com/nsgo-dev/nsgo-game/pkg/physics"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/assetcheck"
)

// shatterNSGo shatters the crate with -engine nsgo around an impact at the crate's upper left and returns the result and its output folder.
func shatterNSGo(t *testing.T) (spriteshatterResult, *image.NRGBA, string) {
	t.Helper()
	dir := t.TempDir()
	in, img := writeCrate(t, dir)
	out := filepath.Join(dir, "out")
	doc := runShatter(t, in, "-o", out, "-pieces", "10", "-seed", "2", "-impact", "12,10", "-engine", "nsgo", "-speed", "150")
	if len(doc.Engine) != 2 {
		t.Fatalf("engine files %v", doc.Engine)
	}
	return doc, img, out
}

// buildShatterScene parses the scene strictly, its physics components checked against NSGo Game's own schema, and builds it and its physics with NSGo Game's project resolver, as the game would.
func buildShatterScene(t *testing.T, out string) (*sceneformat.BuiltScene, *sceneformat.PhysicsScene) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(out, "shatter.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	reg := sceneformat.NewComponentRegistry()
	if err := sceneformat.RegisterPhysicsComponents(reg); err != nil {
		t.Fatal(err)
	}
	doc, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: "shatter.scene.yaml", Components: reg})
	if err != nil {
		t.Fatal(err)
	}
	res := project.NewResolver(os.DirFS(out)).ForScene("shatter.scene.yaml")
	built, err := sceneformat.Build(doc, res)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := sceneformat.BuildPhysics(built, nil, res)
	if err != nil {
		t.Fatal(err)
	}
	return built, ps
}

// drawShards draws every shard object of the scene as NSGo Game places its sprite, nearest-neighbour from the atlas, into a w x h canvas whose top left is the world point x0, y0, scale canvas pixels to a world pixel; covered counts, per canvas pixel, the shards with an opaque pixel there.
func drawShards(t *testing.T, built *sceneformat.BuiltScene, sheet SpriteshatterSheet, atlas *image.NRGBA, x0, y0 float64, w, h, scale int) (*image.NRGBA, []int) {
	t.Helper()
	canvas := image.NewNRGBA(image.Rect(0, 0, w, h))
	covered := make([]int, w*h)
	for _, s := range sheet.Shards {
		bo := built.Objects[s.Name]
		if bo == nil || bo.Sprite == nil {
			t.Fatalf("no sprite object for %s", s.Name)
		}
		inv, ok := bo.Sprite.Transform().Invert()
		if !ok {
			t.Fatalf("%s has a singular transform", s.Name)
		}
		f := bo.Sprite.Frame
		for py := range h {
			for px := range w {
				q := inv.TransformPoint(math2d.Vec2{X: float32(x0 + (float64(px)+0.5)/float64(scale)), Y: float32(y0 + (float64(py)+0.5)/float64(scale))})
				u, v := math.Floor(float64(q.X-f.OffsetX)), math.Floor(float64(q.Y-f.OffsetY))
				if u < 0 || v < 0 || u >= float64(f.W) || v >= float64(f.H) {
					continue
				}
				c := atlas.NRGBAAt(int(f.X)+int(u), int(f.Y)+int(v))
				if c.A == 0 {
					continue
				}
				covered[py*w+px]++
				canvas.SetNRGBA(px, py, c)
			}
		}
	}
	return canvas, covered
}

// TestSpriteshatterNSGoTilesTheSprite checks that NSGo Game reads the atlas and scene and that, before the scene steps, the shards it places rebuild the sprite's pixels exactly, none on top of another.
func TestSpriteshatterNSGoTilesTheSprite(t *testing.T) {
	doc, img, out := shatterNSGo(t)
	rep, err := assetcheck.Check(os.DirFS(out))
	if err != nil {
		t.Fatal(err)
	}
	if !rep.OK() || rep.Scenes != 1 || rep.Atlases != 1 {
		t.Fatalf("game check: %d scenes, %d atlases, problems %+v", rep.Scenes, rep.Atlases, rep.Problems)
	}
	built, _ := buildShatterScene(t, out)
	w, h := img.Rect.Dx(), img.Rect.Dy()
	canvas, covered := drawShards(t, built, doc.Sheet, decodePNG(t, filepath.Join(out, "atlas.png")), 0, 0, w, h, 1)
	for y := range h {
		for x := range w {
			if covered[y*w+x] > 1 {
				t.Fatalf("%d shards cover pixel %d,%d", covered[y*w+x], x, y)
			}
			if got, want := canvas.NRGBAAt(x, y), img.NRGBAAt(x, y); got.A != want.A || want.A != 0 && got != want {
				t.Fatalf("pixel %d,%d is %v in the scene, %v on the sprite", x, y, got, want)
			}
		}
	}
}

// rigidOf returns the shard's NSGo Game rigid body.
func rigidOf(t *testing.T, ps *sceneformat.PhysicsScene, name string) *physics.RigidBody {
	t.Helper()
	rb := ps.RigidBodies2D[name]
	if rb == nil {
		t.Fatalf("no rigid body for %s", name)
	}
	return rb
}

// TestSpriteshatterNSGoFliesApart steps the scene in NSGo Game's 2D physics without gravity and checks that each body starts with kiln's mass and momentum, that the shards' momenta still add up to kiln's after they jostle, and that every shard has moved away from the impact point.
func TestSpriteshatterNSGoFliesApart(t *testing.T) {
	doc, _, out := shatterNSGo(t)
	_, ps := buildShatterScene(t, out)
	sheet := doc.Sheet
	if sheet.Momentum <= 0 || sheet.Speed != 150 {
		t.Fatalf("speed %v momentum %v", sheet.Speed, sheet.Momentum)
	}
	start := map[string][2]float64{}
	var want [2]float64
	for _, s := range sheet.Shards {
		rb := rigidOf(t, ps, s.Name)
		if math.Abs(float64(rb.Mass)-s.Mass) > 1e-6 {
			t.Fatalf("%s has mass %v, kiln says %v", s.Name, rb.Mass, s.Mass)
		}
		px, py := float64(rb.Mass)*float64(rb.VX), float64(rb.Mass)*float64(rb.VY)
		if math.Hypot(px-sheet.Momentum*s.Impulse[0], py-sheet.Momentum*s.Impulse[1]) > 1e-3*sheet.Momentum {
			t.Fatalf("%s starts with momentum %v,%v, want %v along %v", s.Name, px, py, sheet.Momentum, s.Impulse)
		}
		want[0] += sheet.Momentum * s.Impulse[0]
		want[1] += sheet.Momentum * s.Impulse[1]
		start[s.Name] = [2]float64{float64(rb.X), float64(rb.Y)}
	}
	for range 15 {
		ps.Step(time.Second / 60)
	}
	var got [2]float64
	for _, s := range sheet.Shards {
		rb := rigidOf(t, ps, s.Name)
		got[0] += float64(rb.Mass) * float64(rb.VX)
		got[1] += float64(rb.Mass) * float64(rb.VY)
		p0 := start[s.Name]
		d := [2]float64{float64(rb.X) - p0[0], float64(rb.Y) - p0[1]}
		away := [2]float64{p0[0] - (*sheet.Impact)[0], p0[1] - (*sheet.Impact)[1]}
		if d[0]*away[0]+d[1]*away[1] <= 0 {
			t.Fatalf("%s moved %v from %v, not away from the impact %v", s.Name, d, p0, *sheet.Impact)
		}
	}
	if math.Hypot(got[0]-want[0], got[1]-want[1]) > 0.01*sheet.Momentum*float64(len(sheet.Shards)) {
		t.Fatalf("total momentum %v after 0.25 s, kiln's impulses add up to %v", got, want)
	}
}

// TestSpriteshatterNSGoLandsOnFloor drops the flying shards onto a static floor under gravity in NSGo Game's 2D physics and checks that every one falls and comes to rest on the floor, never sinking into it beyond the solver's soft push-out on landing. With KILN_SHATTER_NSGO_PNG set it writes the scene at t=0 and t=0.5 s side by side there.
func TestSpriteshatterNSGoLandsOnFloor(t *testing.T) {
	doc, _, out := shatterNSGo(t)
	built, ps := buildShatterScene(t, out)
	const floorTop = 60.0
	ps.Rigid2D.GravityY = 600
	ps.Rigid2D.AddBody(physics.NewRigidBox(0, floorTop+10, 10000, 20, 0))
	atlas := decodePNG(t, filepath.Join(out, "atlas.png"))
	const scale, x0, y0, fw, fh = 3, -110.0, -20.0, 260, 86
	var frames []*image.NRGBA
	if os.Getenv("KILN_SHATTER_NSGO_PNG") != "" {
		f, _ := drawShards(t, built, doc.Sheet, atlas, x0, y0, fw*scale, fh*scale, scale)
		frames = append(frames, f)
	}
	start := map[string]float64{}
	for _, s := range doc.Sheet.Shards {
		start[s.Name] = float64(rigidOf(t, ps, s.Name).Y)
	}
	held := map[string][3]float32{}
	for i := range 360 {
		ps.Step(time.Second / 60)
		if i == 299 {
			for _, s := range doc.Sheet.Shards {
				rb := rigidOf(t, ps, s.Name)
				held[s.Name] = [3]float32{rb.X, rb.Y, rb.Angle}
			}
		}
		if i == 29 && frames != nil {
			f, _ := drawShards(t, built, doc.Sheet, atlas, x0, y0, fw*scale, fh*scale, scale)
			frames = append(frames, f)
		}
		// NSGo Game's substepped solver pushes a contact out softly, so a shard landing at a few pixels a step dips into the floor by up to about one step's fall before it rests on it.
		limit := 2.0
		if i >= 240 {
			limit = 0.05
		}
		for _, s := range doc.Sheet.Shards {
			ws := rigidOf(t, ps, s.Name).WorldShape()
			for _, v := range ws.Polygon.Vertices[:ws.Polygon.Count] {
				if float64(v.Y) > floorTop+limit {
					t.Fatalf("step %d: %s reaches y %v, more than %v into the floor at %v", i, s.Name, v.Y, limit, floorTop)
				}
			}
		}
	}
	for _, s := range doc.Sheet.Shards {
		rb := rigidOf(t, ps, s.Name)
		if float64(rb.Y) <= start[s.Name] {
			t.Fatalf("%s ends at y %v, not below where it started at %v", s.Name, rb.Y, start[s.Name])
		}
		// NSGo Game v0.7.0's continuous collision pins a thin body that lands on a vertex at a few pixels a step: from then on every step's sweep finds it touching the floor and driven into it more than half its thickness, so it puts the body back where the step began (pkg/physics/rigid_ccd.go:454-461) while the impact response (resolveImpact) turns its fall into ever faster spin, and its pose never changes again as its velocity grows. Such a shard has landed, hovering at the sweep's target separation, so it is checked for that instead of for rest (https://github.com/nsgo-dev/nsgo-game/issues/4238).
		if p := held[s.Name]; p == [3]float32{rb.X, rb.Y, rb.Angle} && math.Hypot(float64(rb.VX), float64(rb.VY)) > 2 {
			ws := rb.WorldShape()
			low := math.Inf(-1)
			for _, v := range ws.Polygon.Vertices[:ws.Polygon.Count] {
				low = max(low, float64(v.Y))
			}
			if math.Abs(low-floorTop) > 0.2 {
				t.Fatalf("%s is frozen at y %v with its lowest point at %v, off the floor at %v", s.Name, rb.Y, low, floorTop)
			}
			t.Logf("%s is pinned on the floor by NSGo Game's continuous collision, moving %v,%v without moving", s.Name, rb.VX, rb.VY)
			continue
		}
		if math.Hypot(float64(rb.VX), float64(rb.VY)) > 2 {
			t.Fatalf("%s ends at y %v (from %v) moving %v,%v, not resting below where it started", s.Name, rb.Y, start[s.Name], rb.VX, rb.VY)
		}
	}
	if frames != nil {
		writeShatterFrames(t, os.Getenv("KILN_SHATTER_NSGO_PNG"), frames, scale, y0, floorTop)
	}
}

// writeShatterFrames writes the frames side by side on a light ground with the floor drawn, for the documentation's picture.
func writeShatterFrames(t *testing.T, path string, frames []*image.NRGBA, scale int, y0, floorTop float64) {
	t.Helper()
	fw, fh := frames[0].Rect.Dx(), frames[0].Rect.Dy()
	const gap = 8
	sheet := image.NewNRGBA(image.Rect(0, 0, len(frames)*fw+(len(frames)-1)*gap, fh))
	floorY := int((floorTop - y0) * float64(scale))
	for i, f := range frames {
		ox := i * (fw + gap)
		for y := range fh {
			for x := range fw {
				c := color.NRGBA{236, 238, 242, 255}
				if y >= floorY {
					c = color.NRGBA{120, 128, 140, 255}
				}
				if s := f.NRGBAAt(x, y); s.A > 0 {
					a := float64(s.A) / 255
					c = color.NRGBA{uint8(float64(s.R)*a + float64(c.R)*(1-a)), uint8(float64(s.G)*a + float64(c.G)*(1-a)), uint8(float64(s.B)*a + float64(c.B)*(1-a)), 255}
				}
				sheet.SetNRGBA(ox+x, y, c)
			}
		}
	}
	fp, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer fp.Close()
	if err := png.Encode(fp, sheet); err != nil {
		t.Fatal(err)
	}
}
