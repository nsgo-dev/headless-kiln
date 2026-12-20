package decalset

import (
	"bytes"
	"encoding/json"
	"image/png"
	"math"
	"math/rand/v2"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// box is the outward-facing triangles of the box lo..hi.
func box(lo, hi [3]float64) [][3][3]float64 {
	v := func(i int) [3]float64 {
		return [3]float64{[2]float64{lo[0], hi[0]}[i&1], [2]float64{lo[1], hi[1]}[i>>1&1], [2]float64{lo[2], hi[2]}[i>>2&1]}
	}
	quads := [][4]int{{0, 4, 6, 2}, {1, 3, 7, 5}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 2, 3, 1}, {4, 5, 7, 6}}
	var out [][3][3]float64
	for _, q := range quads {
		out = append(out, [3][3]float64{v(q[0]), v(q[1]), v(q[2])}, [3][3]float64{v(q[0]), v(q[2]), v(q[3])})
	}
	return out
}

// room is a 6 x 6 m room open to +Z with 3 m walls, a pipe along the back wall at 1.9 m, a ledge over the back right corner at 2.2 m, and a 20 degree ramp on the floor at the front left.
func room() Level {
	var l Level
	add := func(name string, tris [][3][3]float64) {
		l.Tris = append(l.Tris, tris...)
		for range tris {
			l.Objects = append(l.Objects, name)
		}
	}
	add("floor", box([3]float64{-3, -0.1, -3}, [3]float64{3, 0, 3}))
	add("back", box([3]float64{-3.1, 0, -3.1}, [3]float64{3.1, 3, -3}))
	add("left", box([3]float64{-3.1, 0, -3}, [3]float64{-3, 3, 3}))
	add("right", box([3]float64{3, 0, -3}, [3]float64{3.1, 3, 3}))
	add("pipe", box([3]float64{-2, 1.8, -2.95}, [3]float64{1, 2, -2.75}))
	add("ledge", box([3]float64{1, 2.2, -3}, [3]float64{3, 2.3, -1.5}))
	rise := math.Tan(20*math.Pi/180) * 1.5
	a, b, c, d := [3]float64{-2.8, 0.01, 2.8}, [3]float64{-1.3, 0.01, 2.8}, [3]float64{-1.3, 0.01 + rise, 1.3}, [3]float64{-2.8, 0.01 + rise, 1.3}
	add("ramp", [][3][3]float64{{a, b, c}, {a, c, d}})
	return l
}

func impacts() [][3]float64 { return [][3]float64{{0.5, 1.2, -2.6}, {-1, 0.3, 0.5}} }

func planRoom(t *testing.T, o Options) *Result {
	t.Helper()
	res, ds, err := Plan(room(), o)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.Severity != diag.Info {
			t.Errorf("diagnostic %+v", d)
		}
	}
	return res
}

func TestPlanRoomRules(t *testing.T) {
	o := DefaultOptions()
	o.Impacts = impacts()
	res := planRoom(t, o)
	lvl := room()
	t.Logf("counts %+v", res.Counts)
	counts := map[string]RuleCount{}
	for _, c := range res.Counts {
		counts[c.Rule] = c
	}
	for _, r := range []string{RuleGrime, RuleCracks, RulePuddles, RuleLeaks} {
		if c := counts[r]; c.Placed == 0 || c.Placed > c.Wanted || c.Area <= 0 {
			t.Errorf("%s: %+v", r, c)
		}
	}
	if c := counts[RuleImpacts]; c.Placed != 2 || c.Wanted != 2 {
		t.Errorf("impacts: %+v", c)
	}
	if counts[RuleGrime].Corners == 0 {
		t.Errorf("no grime in a corner: %+v", counts[RuleGrime])
	}
	cosSlope := math.Cos(6 * math.Pi / 180)
	var wallLeaks, floorLeaks int
	for _, d := range res.Decals {
		tri := lvl.Tris[d.Target]
		tn := normalize(cross(sub(tri[1], tri[0]), sub(tri[2], tri[0])))
		// The box meets its target: the target's plane passes through the box within its depth, and its centre projects into the triangle.
		if off := dot(sub(d.Position, tri[0]), tn); math.Abs(off) > d.Size[2]/2 {
			t.Errorf("%s: centre %.3g m off its target's plane, depth %g", d.ID, off, d.Size[2])
		}
		if !inTriangle(sub(d.Position, scale(tn, dot(sub(d.Position, tri[0]), tn))), tri) {
			t.Errorf("%s: centre %v outside its target triangle %v", d.ID, d.Position, tri)
		}
		// Oriented along the surface normal, with an orthonormal right-handed frame.
		if dot(d.Normal, tn) < 0.999 {
			t.Errorf("%s: normal %v, target normal %v", d.ID, d.Normal, tn)
		}
		if math.Abs(dot(d.Up, d.Normal)) > 1e-5 || dist(cross(d.Right, d.Up), d.Normal) > 1e-5 || math.Abs(length(d.Up)-1) > 1e-5 {
			t.Errorf("%s: frame right %v up %v normal %v", d.ID, d.Right, d.Up, d.Normal)
		}
		if lvl.Objects[d.Target] != d.TargetObject {
			t.Errorf("%s: target object %q, want %q", d.ID, d.TargetObject, lvl.Objects[d.Target])
		}
		switch d.Rule {
		case RulePuddles:
			if tn[1] < cosSlope || d.Surface != SurfaceFloor || d.TargetObject == "ramp" {
				t.Errorf("%s on a slope: normal %v on %s", d.ID, tn, d.TargetObject)
			}
		case RuleGrime:
			bottom, top := d.Position[1]-d.Size[1]/2, d.Position[1]+d.Size[1]/2
			floor := floorUnder(d.Position)
			if d.Surface != SurfaceWall || math.Abs(bottom-floor) > 1e-6 || top > floor+o.BaseHeight*1.5+1e-6 {
				t.Errorf("%s not at a wall's base: %s from %.3g to %.3g m", d.ID, d.Surface, bottom, top)
			}
		case RuleCracks:
			if h := d.Position[1] - floorUnder(d.Position); d.Surface != SurfaceWall || h < 0.4 || h > 2.6 {
				t.Errorf("%s: crack on %s at %.3g m", d.ID, d.Surface, d.Position[1])
			}
		case RuleLeaks:
			p := d.Position
			underPipe := p[0] > -2 && p[0] < 1 && p[2] < -2.75
			underLedge := p[0] > 1 && p[2] < -1.5
			if !underPipe && !underLedge {
				t.Errorf("%s at %v is under no overhang", d.ID, p)
			}
			if d.Surface == SurfaceWall {
				wallLeaks++
				top := p[1] + d.Size[1]/2
				if math.Abs(top-1.8) > 1e-6 && math.Abs(top-2.2) > 1e-6 {
					t.Errorf("%s streak tops out at %.4g, not under the pipe or ledge", d.ID, top)
				}
			} else {
				floorLeaks++
			}
		case RuleImpacts:
			best := math.Inf(1)
			for _, q := range impacts() {
				best = min(best, dist(q, d.Position))
			}
			if best > 0.41 {
				t.Errorf("%s is %.3g m from every impact point", d.ID, best)
			}
		}
	}
	if wallLeaks == 0 || floorLeaks == 0 {
		t.Errorf("leaks: %d on walls, %d on floors", wallLeaks, floorLeaks)
	}
}

// floorUnder is the height of the floor a wall point of room stands on: the ledge's top over the back right corner, else the room's floor; the pipe is too narrow to count.
func floorUnder(p [3]float64) float64 {
	if p[0] > 1 && p[2] < -1.5 && p[1] > 2.3 {
		return 2.3
	}
	return 0
}

func inTriangle(p [3]float64, t [3][3]float64) bool {
	n := cross(sub(t[1], t[0]), sub(t[2], t[0]))
	for i := range 3 {
		if dot(cross(sub(t[(i+1)%3], t[i]), sub(p, t[i])), n) < -1e-9 {
			return false
		}
	}
	return true
}

func TestPlanDeterministicAndSeeded(t *testing.T) {
	o := DefaultOptions()
	o.Impacts = impacts()
	a, b := planRoom(t, o), planRoom(t, o)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("two plans of the same level and options differ")
	}
	o.Seed = 2
	if c := planRoom(t, o); reflect.DeepEqual(a.Decals, c.Decals) {
		t.Fatal("another seed gave the same decals")
	}
}

func TestPlanKeepOutDensityAndSize(t *testing.T) {
	o := DefaultOptions()
	o.KeepOut = []Box{{Min: [3]float64{-4, -1, -4}, Max: [3]float64{0, 4, 4}}}
	o.Impacts = [][3]float64{{-1, 0.3, 0.5}}
	res := planRoom(t, o)
	kept := 0
	for _, d := range res.Decals {
		if d.Rule == RuleImpacts {
			continue
		}
		if d.Position[0] <= math.Hypot(d.Size[0], d.Size[1])/2 {
			t.Errorf("%s at %v reaches into the keep-out", d.ID, d.Position)
		}
	}
	for _, c := range res.Counts {
		kept += c.KeptOut
	}
	if kept == 0 {
		t.Error("the keep-out rejected nothing")
	}
	if res.Counts[len(res.Counts)-1].Placed != 1 {
		t.Errorf("an impact inside a keep-out still lands: %+v", res.Counts)
	}

	o = DefaultOptions()
	o.Rules = []string{RuleCracks}
	o.Densities = map[string]float64{RuleCracks: 0.3}
	o.Sizes = map[string]Range{RuleCracks: {0.2, 0.25}}
	res = planRoom(t, o)
	if len(res.Counts) != 1 || res.Counts[0].Placed < 10 {
		t.Errorf("cracks at 0.3 per m2: %+v", res.Counts)
	}
	for _, d := range res.Decals {
		if d.Size[0] < 0.2 || d.Size[0] > 0.25 {
			t.Errorf("%s width %g outside 0.2:0.25", d.ID, d.Size[0])
		}
	}

	o = DefaultOptions()
	o.Density = 0
	if _, ds, _ := Plan(room(), o); len(ds) != len(Rules) || ds[0].Code != diag.CodeDecalRuleEmpty {
		t.Errorf("zero density diagnostics: %+v", ds)
	}
	o = DefaultOptions()
	o.Impacts = [][3]float64{{0, 50, 0}}
	if _, ds, _ := Plan(room(), o); len(ds) != 1 || ds[0].Code != diag.CodeDecalImpactNoSurface {
		t.Errorf("a far impact: %+v", ds)
	}
}

func TestOptionsValidate(t *testing.T) {
	for _, f := range []func(*Options){
		func(o *Options) { o.Rules = []string{"moss"} },
		func(o *Options) { o.Density = -1 },
		func(o *Options) { o.Sizes = map[string]Range{RuleGrime: {1, 0.5}} },
		func(o *Options) { o.ImpactType = "paint" },
		func(o *Options) { o.MaxSlope = 80 },
		func(o *Options) { o.KeepOut = []Box{{Min: [3]float64{1, 1, 1}}} },
		func(o *Options) { o.Rules = nil },
	} {
		o := DefaultOptions()
		f(&o)
		if o.Validate() == nil {
			t.Errorf("%+v validates", o)
		}
	}
}

// TestEulerMatchesSceneTransform holds Euler to NSGo Game's own object transform: rotX, rotY and rotZ turn the axes onto the frame.
func TestEulerMatchesSceneTransform(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	frames := [][3][3]float64{{{1, 0, 0}, {0, 0, -1}, {0, 1, 0}}, {{0, 0, 1}, {0, 1, 0}, {-1, 0, 0}}, {{0, 1, 0}, {-1, 0, 0}, {0, 0, 1}}, {{0, -1, 0}, {0, 0, 1}, {-1, 0, 0}}}
	for range 40 {
		n := normalize([3]float64{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()})
		u := normalize(cross(n, tangent(n)))
		frames = append(frames, [3][3]float64{cross(u, n), u, n})
	}
	for _, f := range frames {
		rx, ry, rz := Euler(f[0], f[1], f[2])
		tr := sceneformat.ObjectLocalTransform3D(&sceneformat.ObjectDoc{RotX: float32(rx), RotY: float32(ry), RotZ: float32(rz)})
		for i, axis := range []math3d.Vec3{{X: 1}, {Y: 1}, {Z: 1}} {
			got := tr.Rot.RotateVec3(axis)
			if dist([3]float64{float64(got.X), float64(got.Y), float64(got.Z)}, f[i]) > 1e-5 {
				t.Errorf("frame %v: axis %d turns to %v", f, i, got)
			}
		}
	}
}

// TestNSGoSceneBuilds writes the plan into a scene, which NSGo Game parses and builds with a projected decal per plan decal, each box on its point facing its normal.
func TestNSGoSceneBuilds(t *testing.T) {
	o := DefaultOptions()
	o.Impacts = impacts()
	o.Layers = 3
	res := planRoom(t, o)
	texs, err := MakeTextures(res.Textures(), 32, o.Seed)
	if err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{}
	for _, tx := range texs {
		var buf bytes.Buffer
		if err := png.Encode(&buf, tx.Albedo); err != nil {
			t.Fatal(err)
		}
		fsys["room_decals/"+tx.Name+".png"] = &fstest.MapFile{Data: buf.Bytes()}
		if tx.Normal != nil {
			var nb bytes.Buffer
			if err := png.Encode(&nb, tx.Normal); err != nil {
				t.Fatal(err)
			}
			fsys["room_decals/"+tx.Name+"_normal.png"] = &fstest.MapFile{Data: nb.Bytes()}
		}
	}
	doc := &sceneformat.SceneDoc{Version: 4, Name: "room", Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{{ID: "floor", Mesh: "box"}}}}}
	if err := ApplyNSGo(doc, res, "room_decals"); err != nil {
		t.Fatal(err)
	}
	enc, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := sceneformat.ParseWith(enc, sceneformat.ParseOptions{File: "room.decals.scene.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(parsed, scene3d.NewScene().Root(), scenemodel.NewAssets(fsys))
	if err != nil {
		t.Fatal(err)
	}
	if len(built.Decals) != len(res.Decals) {
		t.Fatalf("built %d decals of %d", len(built.Decals), len(res.Decals))
	}
	for i, bd := range built.Decals {
		d := res.Decals[i]
		w := bd.WorldTransform()
		z := w.Rot.RotateVec3(math3d.Vec3{Z: 1})
		if bd.Object != d.ID || dist([3]float64{float64(z.X), float64(z.Y), float64(z.Z)}, d.Normal) > 1e-4 || dist([3]float64{float64(w.Pos.X), float64(w.Pos.Y), float64(w.Pos.Z)}, d.Position) > 1e-4 {
			t.Errorf("%s builds at %v facing %v, want %v facing %v", bd.Object, w.Pos, z, d.Position, d.Normal)
		}
		if bd.Value.LayerMask != 3 || math.Abs(float64(bd.Value.HalfExtents.Z)*2-d.Size[2]) > 1e-6 || (bd.Normal != nil) != HasNormal(d.Texture) {
			t.Errorf("%s: mask %d, half extents %v, normal map %v", bd.Object, bd.Value.LayerMask, bd.Value.HalfExtents, bd.Normal != nil)
		}
	}
	// A rerun replaces the decals.
	Prune(parsed)
	if err := ApplyNSGo(parsed, res, "room_decals"); err != nil {
		t.Fatalf("rerun: %v", err)
	}
}

func TestTextures(t *testing.T) {
	var names []string
	for _, k := range []string{"grime", "crack", "puddle", "drip", "streak", "scorch", "blood", "bullet-hole"} {
		names = append(names, k+"_1", k+"_3")
	}
	a, err := MakeTextures(names, 64, 7)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := MakeTextures(names, 64, 7)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("textures differ between runs")
	}
	for i, tx := range a {
		if tx.Name != names[i] || tx.Albedo.Bounds().Dx() != 64 || (tx.Normal != nil) != HasNormal(tx.Name) {
			t.Errorf("%s: %v normal %v", tx.Name, tx.Albedo.Bounds(), tx.Normal != nil)
		}
		var cover float64
		for p := 3; p < len(tx.Albedo.Pix); p += 4 {
			cover += float64(tx.Albedo.Pix[p]) / 255
		}
		if cover /= 64 * 64; cover < 0.01 || cover > 0.8 {
			t.Errorf("%s covers %.3g of its square", tx.Name, cover)
		}
	}
	if reflect.DeepEqual(a[0].Albedo, a[1].Albedo) {
		t.Error("grime variants are the same")
	}
	// Grime darkens a wall's base: the bottom rows carry more of it than the top.
	g := a[0].Albedo
	row := func(y int) (s int) {
		for x := range 64 {
			s += int(g.Pix[y*g.Stride+x*4+3])
		}
		return s
	}
	if row(60) <= 3*row(4) {
		t.Errorf("grime bottom row %d, top row %d", row(60), row(4))
	}
	if _, err := MakeTextures([]string{"moss_1"}, 64, 1); err == nil {
		t.Error("an unknown kind draws")
	}
}

func TestEngineFiles(t *testing.T) {
	o := DefaultOptions()
	o.Impacts = impacts()
	res := planRoom(t, o)
	g, err := EngineFiles(res, "godot", "room.decals", "room.glb", "room_decals")
	if err != nil {
		t.Fatal(err)
	}
	tscn := string(g[0].Data)
	if g[0].Name != "room.decals.tscn" || strings.Count(tscn, `type="Decal"`) != len(res.Decals) || !strings.Contains(tscn, `instance=ExtResource("level")`) || !strings.Contains(tscn, `path="room_decals/crack_`) {
		t.Errorf("godot scene:\n%s", tscn)
	}
	// Godot projects along -Y: the basis's second column is the surface normal.
	d := res.Decals[0]
	if want := "transform = Transform3D(" + nums([]float64{d.Right[0], d.Normal[0], -d.Up[0]}); !strings.Contains(tscn, want) {
		t.Errorf("godot transform of %s does not start %s", d.ID, want)
	}
	for _, e := range []string{"unity", "unreal"} {
		files, err := EngineFiles(res, e, "room.decals", "", "room_decals")
		if err != nil {
			t.Fatal(err)
		}
		var sc Sidecar
		if err := json.Unmarshal(files[0].Data, &sc); err != nil || len(sc.Decals) != len(res.Decals) || sc.Engine != e || len(sc.Manual) == 0 {
			t.Fatalf("%s sidecar %s: %v", e, files[0].Name, err)
		}
		f, src := sc.Decals[0].Forward, res.Decals[0].Normal
		want := [3]float64{src[0], -src[1], -src[2]}
		if e == "unreal" {
			want = [3]float64{-src[0], -src[2], -src[1]}
			if sc.Scale != 100 || !strings.Contains(string(files[1].Data), `"room.decals.unreal.json"`) {
				t.Errorf("unreal: scale %g, script %s", sc.Scale, files[1].Name)
			}
		}
		if dist(f, want) > 1e-5 {
			t.Errorf("%s forward %v, want %v", e, f, want)
		}
	}
}
