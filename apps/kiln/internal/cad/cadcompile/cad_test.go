package cadcompile

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

func assertWatertight(t *testing.T, name string, m *cadcore.PolyMesh, wantGenus int) cadcore.TopologyReport {
	t.Helper()
	rep := m.CheckTopology()
	if !rep.Watertight {
		t.Fatalf("%s: not watertight: boundary=%d nonManifold=%d orientErr=%d faces=%d",
			name, rep.BoundaryEdges, rep.NonManifoldEdges, rep.OrientationErrors, rep.Faces)
	}
	if rep.NonManifoldEdges != 0 || rep.BoundaryEdges != 0 || rep.OrientationErrors != 0 {
		t.Fatalf("%s: topology errors: %+v", name, rep)
	}
	if rep.InvertedWinding || rep.Volume <= 0 {
		t.Fatalf("%s: invalid volume=%g inverted=%v", name, rep.Volume, rep.InvertedWinding)
	}
	if wantGenus >= 0 && rep.Genus != wantGenus {
		t.Fatalf("%s: genus=%d, want %d (V=%d E=%d F=%d chi=%d shells=%d)",
			name, rep.Genus, wantGenus, rep.Vertices, rep.Edges, rep.Faces, rep.EulerChar, rep.Shells)
	}
	// Also ensure Triangulate succeeds with valid indices and unit normals.
	parts := m.Triangulate("default")
	if len(parts) == 0 {
		t.Fatalf("%s: Triangulate returned no parts", name)
	}
	for _, p := range parts {
		if err := p.Mesh.Validate(); err != nil {
			t.Fatalf("%s: render3d.Mesh.Validate failed: %v", name, err)
		}
	}
	return rep
}

func TestPrimitivesWatertight(t *testing.T) {
	box, err := cadcore.Box(2, 3, 4)
	if err != nil {
		t.Fatal(err)
	}
	rep := assertWatertight(t, "box", box, 0)
	if math.Abs(rep.Volume-24) > 1e-9 {
		t.Fatalf("box volume=%g, want 24", rep.Volume)
	}
	if math.Abs(rep.SurfaceArea-52) > 1e-9 {
		t.Fatalf("box area=%g, want 52", rep.SurfaceArea)
	}

	cyl, err := cadcore.Cylinder(1, 2, 32)
	if err != nil {
		t.Fatal(err)
	}
	rep = assertWatertight(t, "cylinder", cyl, 0)
	if math.Abs(rep.Volume-2*math.Pi) > 0.05 {
		t.Fatalf("cylinder volume=%g, want ~%g", rep.Volume, 2*math.Pi)
	}

	coneTip, err := cadcore.Cone(1, 0, 3, 24)
	if err != nil {
		t.Fatal(err)
	}
	assertWatertight(t, "cone_tip", coneTip, 0)

	coneInv, err := cadcore.Cone(0, 1, 3, 24)
	if err != nil {
		t.Fatal(err)
	}
	assertWatertight(t, "cone_inv", coneInv, 0)

	frustum, err := cadcore.Cone(1, 0.5, 2, 24)
	if err != nil {
		t.Fatal(err)
	}
	assertWatertight(t, "frustum", frustum, 0)

	sph, err := cadcore.Sphere(1, 24, 12)
	if err != nil {
		t.Fatal(err)
	}
	rep = assertWatertight(t, "sphere", sph, 0)
	if math.Abs(rep.Volume-4.0/3.0*math.Pi) > 0.15 {
		t.Fatalf("sphere volume=%g, want ~%g", rep.Volume, 4.0/3.0*math.Pi)
	}

	tor, err := cadcore.Torus(2, 0.5, 24, 16)
	if err != nil {
		t.Fatal(err)
	}
	rep = assertWatertight(t, "torus", tor, 1)
	wantTorVol := 2 * math.Pi * math.Pi * 2 * 0.25
	if math.Abs(rep.Volume-wantTorVol) > 0.45 {
		t.Fatalf("torus volume=%g, want ~%g", rep.Volume, wantTorVol)
	}

	pipe, err := cadcore.Pipe(1, 0.6, 2, 32)
	if err != nil {
		t.Fatal(err)
	}
	rep = assertWatertight(t, "pipe", pipe, 1)
	wantPipeVol := math.Pi * (1 - 0.36) * 2
	if math.Abs(rep.Volume-wantPipeVol) > 0.1 {
		t.Fatalf("pipe volume=%g, want ~%g", rep.Volume, wantPipeVol)
	}
}

func TestBuildersWatertight(t *testing.T) {
	// Extrude2D without holes
	outer := []cadcore.Vec2{{X: 0, Y: 0}, {X: 4, Y: 0}, {X: 4, Y: 3}, {X: 2, Y: 3}, {X: 2, Y: 1}, {X: 0, Y: 1}}
	extSimple, err := cadcore.Extrude2D(outer, nil, 2)
	if err != nil {
		t.Fatal(err)
	}
	rep := assertWatertight(t, "extrude2d_simple", extSimple, 0)
	// L-shape area = 4*1 + 2*2 = 8, height = 2 => volume = 16
	if math.Abs(rep.Volume-16) > 1e-6 {
		t.Fatalf("extrude2d_simple volume=%g, want 16", rep.Volume)
	}

	// Extrude2D with two holes -> genus 2
	plateOuter := []cadcore.Vec2{{X: -5, Y: -3}, {X: 5, Y: -3}, {X: 5, Y: 3}, {X: -5, Y: 3}}
	hole1 := []cadcore.Vec2{{X: -3, Y: -1}, {X: -1, Y: -1}, {X: -1, Y: 1}, {X: -3, Y: 1}}
	hole2 := []cadcore.Vec2{{X: 1, Y: -1}, {X: 3, Y: -1}, {X: 3, Y: 1}, {X: 1, Y: 1}}
	extHoles, err := cadcore.Extrude2D(plateOuter, [][]cadcore.Vec2{hole1, hole2}, 1)
	if err != nil {
		t.Fatal(err)
	}
	rep = assertWatertight(t, "extrude2d_holes", extHoles, 2)
	// Area = 10*6 - 4 - 4 = 52, height = 1 => vol = 52
	if math.Abs(rep.Volume-52) > 1e-6 {
		t.Fatalf("extrude2d_holes volume=%g, want 52", rep.Volume)
	}

	// Revolve full with poles at r=0
	revFull, err := cadcore.Revolve([]cadcore.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0.8, Y: 1}, {X: 0.3, Y: 1.5}, {X: 0, Y: 2}}, 24, 0)
	if err != nil {
		t.Fatal(err)
	}
	assertWatertight(t, "revolve_full_poles", revFull, 0)

	// Revolve full open ends (auto-capped)
	revCapped, err := cadcore.Revolve([]cadcore.Vec2{{X: 0.5, Y: 0}, {X: 1.0, Y: 0.5}, {X: 0.6, Y: 1.5}}, 24, 0)
	if err != nil {
		t.Fatal(err)
	}
	assertWatertight(t, "revolve_full_capped", revCapped, 0)

	// Revolve closed ring -> torus-like genus 1
	revRing, err := cadcore.Revolve([]cadcore.Vec2{{X: 1.5, Y: -0.3}, {X: 2.0, Y: -0.3}, {X: 2.0, Y: 0.3}, {X: 1.5, Y: 0.3}, {X: 1.5, Y: -0.3}}, 24, 0)
	if err != nil {
		t.Fatal(err)
	}
	assertWatertight(t, "revolve_closed_ring", revRing, 1)

	// Revolve partial (90 deg)
	revPartial, err := cadcore.Revolve([]cadcore.Vec2{{X: 0.5, Y: 0}, {X: 1.5, Y: 0}, {X: 1.5, Y: 1}, {X: 0.5, Y: 1}}, 12, math.Pi/2)
	if err != nil {
		t.Fatal(err)
	}
	assertWatertight(t, "revolve_partial", revPartial, 0)

	// Loft with mixed section counts (4 -> 8)
	s0 := []cadcore.Vec3{{X: -1, Y: 0, Z: -1}, {X: 1, Y: 0, Z: -1}, {X: 1, Y: 0, Z: 1}, {X: -1, Y: 0, Z: 1}}
	s1 := make([]cadcore.Vec3, 8)
	for i := range 8 {
		th := 2 * math.Pi * float64(i) / 8
		s1[i] = cadcore.Vec3{X: 0.6 * math.Cos(th), Y: 2, Z: -0.6 * math.Sin(th)}
	}
	loftMesh, err := cadcore.Loft([][]cadcore.Vec3{s0, s1}, false)
	if err != nil {
		t.Fatal(err)
	}
	assertWatertight(t, "loft", loftMesh, 0)

	// Sweep open with scale and twist
	sqProf := []cadcore.Vec2{{X: -0.2, Y: -0.2}, {X: 0.2, Y: -0.2}, {X: 0.2, Y: 0.2}, {X: -0.2, Y: 0.2}}
	path := []cadcore.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 0.8, Y: 2, Z: 0.4}, {X: 1.5, Y: 2.5, Z: 1.0}}
	swOpen, err := cadcore.Sweep(sqProf, path, cadcore.SweepOptions{EndScale: 0.6, Twist: math.Pi / 2})
	if err != nil {
		t.Fatal(err)
	}
	assertWatertight(t, "sweep_open", swOpen, 0)

	// Sweep closed loop -> genus 1
	loopPath := make([]cadcore.Vec3, 16)
	for i := range 16 {
		th := 2 * math.Pi * float64(i) / 16
		loopPath[i] = cadcore.Vec3{X: 2 * math.Cos(th), Y: 0, Z: -2 * math.Sin(th)}
	}
	swClosed, err := cadcore.Sweep(sqProf, loopPath, cadcore.SweepOptions{Closed: true})
	if err != nil {
		t.Fatal(err)
	}
	assertWatertight(t, "sweep_closed", swClosed, 1)

	// Gear without bore -> genus 0
	gearSolid, err := cadcore.Gear(cadcore.GearOptions{Teeth: 12, Module: 0.02, Thickness: 0.05})
	if err != nil {
		t.Fatal(err)
	}
	assertWatertight(t, "gear_solid", gearSolid, 0)

	// Gear with bore -> genus 1
	gearBore, err := cadcore.Gear(cadcore.GearOptions{Teeth: 16, Module: 0.02, Thickness: 0.05, BoreRadius: 0.05, BoreSegs: 16})
	if err != nil {
		t.Fatal(err)
	}
	assertWatertight(t, "gear_bore", gearBore, 1)

	// Helical screw thread -> genus 0
	thread, err := cadcore.Thread(cadcore.ThreadOptions{Radius: 0.05, Pitch: 0.015, Turns: 4, Segs: 24})
	if err != nil {
		t.Fatal(err)
	}
	assertWatertight(t, "thread", thread, 0)
}

func TestEvalExpr(t *testing.T) {
	vars := map[string]float64{"w": 80, "h": 20, "r": 5}
	cases := []struct {
		src  string
		want float64
	}{
		{"42", 42},
		{"-3.5 + 1.5", -2},
		{"w / 2 + h * 3", 100},
		{"(w - h) / 3", 20},
		{"2 ^ 3 ^ 2", 512}, // right-associative
		{"sqrt(r*r + 144)", 13},
		{"abs(-7) + min(4, 2, 9) + max(1, 3)", 12},
		{"sin(deg(90)) + cos(0)", 2},
		{"round(3.6) + floor(2.9) + ceil(1.1)", 8},
		{"clamp(15, 0, 10)", 10},
		{"pi * 2 - tau", 0},
	}
	for _, tc := range cases {
		got, err := EvalExpr(tc.src, vars)
		if err != nil {
			t.Fatalf("EvalExpr(%q): unexpected error: %v", tc.src, err)
		}
		if math.Abs(got-tc.want) > 1e-9 {
			t.Fatalf("EvalExpr(%q) = %g, want %g", tc.src, got, tc.want)
		}
	}

	bad := []string{
		"",
		"1 / 0",
		"1 % 0",
		"unknown_var + 1",
		"sqrt(-1)",
		"nosuchfn(1)",
		"sin(1, 2)",
		"(1 + 2",
	}
	for _, src := range bad {
		if _, err := EvalExpr(src, vars); err == nil {
			t.Errorf("EvalExpr(%q): expected error, got nil", src)
		}
	}
}

func TestParseAndCompileDiagnostics(t *testing.T) {
	// Unknown key on line 3.
	srcUnknown := "version: 1\nname: bad\nbogusKey: 123\nparts:\n  - primitive: box\n"
	_, ds := cadcore.Parse("bad.cad.yaml", []byte(srcUnknown))
	if len(ds) == 0 || ds[0].Code != "schema" || ds[0].Line != 3 {
		t.Fatalf("expected schema error on line 3, got %+v", ds)
	}

	// Bad expression on line 5.
	srcExpr := `version: 1
params:
  w: 10
parts:
  - name: p
    primitive: box
    size: [w / 0, 1, 1]
`
	doc, ds := cadcore.Parse("expr.cad.yaml", []byte(srcExpr))
	if len(ds) != 0 {
		t.Fatalf("unexpected parse diags: %+v", ds)
	}
	_, cds := Compile(doc)
	if len(cds) == 0 || cds[0].Code != "cad-expr" || cds[0].Line != 7 {
		t.Fatalf("expected cad-expr on line 7, got %+v", cds)
	}

	// Unknown on target on line 7.
	srcRef := `version: 1
parts:
  - name: a
    primitive: box
    size: [1, 1, 1]
    on: nonexistent
`
	doc, ds = cadcore.Parse("ref.cad.yaml", []byte(srcRef))
	if len(ds) != 0 {
		t.Fatalf("unexpected parse diags: %+v", ds)
	}
	_, cds = Compile(doc)
	if len(cds) == 0 || cds[0].Code != "cad-ref" || cds[0].Line != 6 {
		t.Fatalf("expected cad-ref on line 6, got %+v", cds)
	}
}

func TestCompileUnitsPlacementPatternsTemplates(t *testing.T) {
	src := `version: 1
name: test_asm
units: mm
params:
  base_w: 100
  base_h: 20
  base_d: 60
  pin_r: 5
  pin_h: base_h * 1.5
materials:
  steel:
    color: '#8899aa'
    roughness: 0.3
    metallic: 0.9
  glass:
    color: '#cceeff'
    roughness: 0.1
    transmission: 0.8
templates:
  pin:
    params:
      r: 4
      h: 10
    parts:
      - name: body
        primitive: cylinder
        radius: r
        height: h
        segments: 16
parts:
  - name: base
    material: steel
    primitive: box
    size: [base_w, base_h, base_d]
    align:
      y: {anchor: min, to: 0}
  - name: top_block
    material: glass
    primitive: box
    size: [40, 10, 40]
    on: base
    align:
      target: base
      x: max
      z: center
  - name: mirrored_wedge
    material: steel
    primitive: extrude2d
    profile: [[0, 0], [10, 0], [0, 10]]
    height: 10
    mirror: x
    on: {target: base, face: top, offset: 0}
  - name: pins_linear
    material: steel
    use: pin
    with:
      r: pin_r
      h: pin_h
    on: base
    pattern:
      kind: linear
      count: 3
      step: [25, 0, 0]
      center: true
  - name: pins_radial
    material: steel
    primitive: cone
    radiusBottom: 4
    radiusTop: 0
    height: 12
    segments: 12
    on: top_block
    pattern:
      kind: radial
      count: 4
      radius: 12
      axis: y
      startAngleDeg: 0
`
	doc, ds := cadcore.Parse("asm.cad.yaml", []byte(src))
	if len(ds) != 0 {
		t.Fatalf("parse diags: %+v", ds)
	}
	asm, cds := Compile(doc)
	if len(cds) != 0 {
		t.Fatalf("compile diags: %+v", cds)
	}
	if !asm.Watertight {
		t.Fatalf("assembly not watertight")
	}
	// 1 base + 1 top_block + 1 mirrored_wedge + 3 linear pins + 4 radial pins = 10 parts
	if len(asm.Parts) != 10 {
		t.Fatalf("parts=%d, want 10", len(asm.Parts))
	}
	// Base is 100x20x60 mm -> 0.1x0.02x0.06 m, grounded at minY = 0
	base := asm.Parts[0]
	if math.Abs(base.Bounds.Min.Y) > 1e-9 || math.Abs(base.Bounds.Max.Y-0.02) > 1e-9 {
		t.Fatalf("base Y bounds = [%g, %g], want [0, 0.02]", base.Bounds.Min.Y, base.Bounds.Max.Y)
	}
	// top_block sits flush on base (minY == 0.02), maxX == base.Max.X (0.05)
	tb := asm.Parts[1]
	if math.Abs(tb.Bounds.Min.Y-0.02) > 1e-9 {
		t.Fatalf("top_block minY=%g, want 0.02 (flush on base)", tb.Bounds.Min.Y)
	}
	if math.Abs(tb.Bounds.Max.X-0.05) > 1e-9 {
		t.Fatalf("top_block maxX=%g, want 0.05 (aligned to base max)", tb.Bounds.Max.X)
	}
	// mirrored_wedge must still have positive volume & outward winding
	mw := asm.Parts[2]
	if !mw.Topology.Watertight || mw.Topology.InvertedWinding || mw.Topology.Volume <= 0 {
		t.Fatalf("mirrored_wedge topology invalid: %+v", mw.Topology)
	}
}

func TestSweepProfileControls(t *testing.T) {
	const src = `version: 1
units: m
params: {bulge: 2}
parts:
  - name: petal
    primitive: sweep
    profile: [[1,0],[0,1],[-1,0],[0,-1]]
    path: [[0,0,0],[0,1,0],[0,2,0]]
    profileAxis: [0, 1, 1]
    pathScales: [[0.1,0.15],[bulge,0.5],[0.03,0.01]]
`
	doc, ds := cadcore.Parse("petal.cad.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	asm, ds := Compile(doc)
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	p := asm.Parts[0]
	assertWatertight(t, "petal", p.Mesh, 0)
	if p.Bounds.Max.Z != 2 || p.Bounds.Max.X != .5 || p.Bounds.Min.Z != -2 || p.Bounds.Min.X != -.5 {
		t.Fatalf("wrong profile frame or scale: %+v", p.Bounds)
	}
	for _, invalid := range []string{"    pathScales: []", "    pathScales: [[1, 1]]", "    pathScales: [[1,1],[-1,1]]", "    pathScales: [[1,1],[1,0]]", "    profileAxis: [0,1,0]", "    profileAxis: [0,0,0]", "    endScale: 2\n    pathScales: [[1,1],[1,1]]"} {
		doc, ds := cadcore.Parse("bad.cad.yaml", []byte("version: 1\nparts:\n  - name: stem\n    primitive: sweep\n    radius: 1\n    path: [[0,0,0],[0,1,0]]\n"+invalid+"\n"))
		if len(ds) == 0 {
			_, ds = Compile(doc)
		}
		if len(ds) == 0 {
			t.Errorf("accepted %q", invalid)
		}
	}
}

func TestSweepSag(t *testing.T) {
	const src = "version: 1\nunits: m\nup: z\nparams: {drop: 0.4}\nparts:\n  - name: cable\n    primitive: sweep\n    radius: 0.03\n    segments: 8\n    "
	const path = "path: [[-3,0,4],[3,0,5]]\n    "
	doc, ds := cadcore.Parse("cable.cad.yaml", []byte(src+path+"sag: drop"))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	asm, ds := Compile(doc)
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	mesh := asm.Parts[0].Mesh
	assertWatertight(t, "cable", mesh, 0)
	for i, want := range map[int]cadcore.Vec3{0: {X: -3, Y: 4}, 12: {Y: 4.1}, 24: {X: 3, Y: 5}} {
		var center cadcore.Vec3
		for _, pt := range mesh.Verts[8*i : 8*(i+1)] {
			center = center.Add(pt.Scale(1.0 / 8))
		}
		if center.Sub(want).Len() > 1e-8 {
			t.Errorf("ring %d centered on %v, want %v", i, center, want)
		}
	}
	for _, invalid := range []string{path + "sag: -1", path + "closed: true\n    sag: 1", path + "pathScales: [[1,1],[2,2]]\n    sag: 1", "path: [[0,0,0],[0,0,2]]\n    sag: 1", "path: [[0,0,0],[1,0,0],[2,0,0]]\n    sag: 1"} {
		doc, ds := cadcore.Parse("bad.cad.yaml", []byte(src+invalid))
		if len(ds) == 0 {
			_, ds = Compile(doc)
		}
		if len(ds) == 0 {
			t.Errorf("accepted %q", invalid)
		}
	}
}

func TestSweepProfileFrameAndClosure(t *testing.T) {
	doc, ds := cadcore.Parse("z.cad.yaml", []byte(`version: 1
units: m
up: z
parts:
  - name: ribbon
    primitive: sweep
    path: [[0,0,0],[0,0,1]]
    profileAxis: [0,1,0]
    profile: [[1,0],[0,0.1],[-1,0],[0,-0.1]]
`))
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	asm, ds := Compile(doc)
	if len(ds) != 0 {
		t.Fatal(ds)
	}
	if b := asm.Parts[0].Bounds; b.Max.Z != 1 || b.Max.Y != 1 || b.Max.X != .1 {
		t.Fatalf("Z-up ribbon: %+v", b)
	}
	ring, err := cadcore.Sweep([]cadcore.Vec2{{X: .1, Y: 0}, {X: 0, Y: .1}, {X: -.1, Y: 0}, {X: 0, Y: -.1}}, []cadcore.Vec3{{X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: -1, Y: 0, Z: 0}, {X: 0, Y: -1, Z: 0}, {X: 1, Y: 0, Z: 0}}, cadcore.SweepOptions{Closed: true, PathScales: []cadcore.Vec2{{X: 1, Y: 1}, {X: 2, Y: 1}, {X: 1, Y: 1}, {X: 2, Y: 1}}})
	if err != nil {
		t.Fatal(err)
	}
	assertWatertight(t, "closed", ring, 1)
}
