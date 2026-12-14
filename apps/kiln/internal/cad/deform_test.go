package cad

import (
	"math"
	"testing"
)

func TestDeformBend(t *testing.T) {
	box, err := Box(0.4, 4.0, 0.4)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Bend(box, BendOptions{Axis: "y", Dir: "x", Angle: math.Pi / 2, Segments: 24})
	if err != nil {
		t.Fatalf("Bend failed: %v", err)
	}
	rep := res.CheckTopology()
	if !rep.Watertight || rep.Volume <= 0 {
		t.Fatalf("expected watertight positive volume, got %+v", rep)
	}
	if n, at := res.SelfIntersections(); n > 0 {
		t.Fatalf("unexpected self-intersections (%d near %v)", n, at)
	}
	// Bending a 4m tall beam by 90 deg curves both ends toward +X.
	b := res.Bounds()
	if b.Max.X <= 0.6 {
		t.Errorf("expected bent beam to curve toward +X, got Max.X=%.4f", b.Max.X)
	}
	if b.Max.Y >= 2.0 {
		t.Errorf("expected bent beam height to shorten, got Max.Y=%.4f", b.Max.Y)
	}
	// Bend radius R = 4 / (pi/2) ~= 2.546; volume should remain close to original 0.64.
	origVol := box.CheckTopology().Volume
	if math.Abs(rep.Volume-origVol)/origVol > 0.03 {
		t.Errorf("bent volume %.4f drifted too far from original %.4f", rep.Volume, origVol)
	}

	// Bending tighter than half thickness must return an error.
	if _, err := Bend(box, BendOptions{Axis: "y", Dir: "x", Angle: 40.0, Segments: 16}); err == nil {
		t.Error("expected error when bending tighter than part thickness")
	}
	// Same axis and dir must return an error.
	if _, err := Bend(box, BendOptions{Axis: "y", Dir: "y", Angle: 0.5}); err == nil {
		t.Error("expected error when dir == axis")
	}
}

func TestDeformTwist(t *testing.T) {
	box, err := Box(0.6, 3.0, 0.3)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Twist(box, TwistOptions{Axis: "y", Angle: math.Pi, Segments: 24})
	if err != nil {
		t.Fatalf("Twist failed: %v", err)
	}
	rep := res.CheckTopology()
	if !rep.Watertight || rep.Volume <= 0 {
		t.Fatalf("expected watertight positive volume, got %+v", rep)
	}
	if n, at := res.SelfIntersections(); n > 0 {
		t.Fatalf("unexpected self-intersections (%d near %v)", n, at)
	}
	// A 180 deg twist around Y preserves volume and swaps X/Z extents at top & bottom (+-90 deg).
	origVol := box.CheckTopology().Volume
	if math.Abs(rep.Volume-origVol)/origVol > 0.03 {
		t.Errorf("twisted volume %.4f drifted from original %.4f", rep.Volume, origVol)
	}
	b := res.Bounds()
	if b.Max.Z < 0.25 {
		t.Errorf("expected twisted beam to expand along Z, got Max.Z=%.4f", b.Max.Z)
	}
}

func TestDeformTaper(t *testing.T) {
	box, err := Box(2.0, 3.0, 2.0)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Taper(box, TaperOptions{Axis: "y", Factor: 0.5})
	if err != nil {
		t.Fatalf("Taper(0.5) failed: %v", err)
	}
	rep := res.CheckTopology()
	if !rep.Watertight || rep.Volume <= 0 {
		t.Fatalf("expected watertight positive volume, got %+v", rep)
	}
	if n, at := res.SelfIntersections(); n > 0 {
		t.Fatalf("unexpected self-intersections (%d near %v)", n, at)
	}
	// Frustum volume: h/3 * (A0 + sqrt(A0*A1) + A1) = 3/3 * (4 + 2 + 1) = 7.0.
	if math.Abs(rep.Volume-7.0) > 1e-6 {
		t.Errorf("taper(0.5) volume = %.6f, want 7.0", rep.Volume)
	}

	flared, err := Taper(box, TaperOptions{Axis: "y", Factor: 1.5})
	if err != nil {
		t.Fatalf("Taper(1.5) failed: %v", err)
	}
	// Frustum volume: 3/3 * (4 + 6 + 9) = 19.0.
	if got := flared.CheckTopology().Volume; math.Abs(got-19.0) > 1e-6 {
		t.Errorf("taper(1.5) volume = %.6f, want 19.0", got)
	}

	if _, err := Taper(box, TaperOptions{Axis: "y", Factor: 0}); err == nil {
		t.Error("expected error for non-positive taper factor")
	}
}

func TestDeformShear(t *testing.T) {
	box, err := Box(1.0, 2.0, 1.0)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Shear(box, ShearOptions{Axis: "y", Dir: "x", Amount: 0.5})
	if err != nil {
		t.Fatalf("Shear failed: %v", err)
	}
	rep := res.CheckTopology()
	if !rep.Watertight || rep.Volume <= 0 {
		t.Fatalf("expected watertight positive volume, got %+v", rep)
	}
	if n, at := res.SelfIntersections(); n > 0 {
		t.Fatalf("unexpected self-intersections (%d near %v)", n, at)
	}
	// Shear is volume-preserving (det = 1).
	if math.Abs(rep.Volume-2.0) > 1e-6 {
		t.Errorf("shear volume = %.6f, want 2.0", rep.Volume)
	}
	// Top (y=+1) shifts by +0.5 -> Max.X = 0.5 + 0.5 = 1.0; bottom (y=-1) shifts by -0.5 -> Min.X = -1.0.
	b := res.Bounds()
	if math.Abs(b.Max.X-1.0) > 1e-6 || math.Abs(b.Min.X+1.0) > 1e-6 {
		t.Errorf("expected X in [-1, 1], got [%.4f, %.4f]", b.Min.X, b.Max.X)
	}

	if _, err := Shear(box, ShearOptions{Axis: "x", Dir: "x", Amount: 0.5}); err == nil {
		t.Error("expected error when dir == axis")
	}
}

func TestWireframeBox(t *testing.T) {
	box, err := Box(1.0, 1.0, 1.0)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Wireframe(box, WireframeOptions{Thickness: 0.12, Segments: 8})
	if err != nil {
		t.Fatalf("Wireframe failed: %v", err)
	}
	rep := res.CheckTopology()
	if !rep.Watertight || rep.Volume <= 0 {
		t.Fatalf("expected watertight positive volume, got %+v", rep)
	}
	if rep.Shells != 1 {
		t.Errorf("expected single connected wireframe shell, got %d shells", rep.Shells)
	}
	if n, at := res.SelfIntersections(); n > 0 {
		t.Fatalf("unexpected self-intersections (%d near %v)", n, at)
	}
	// 12 struts of length ~1 and radius 0.06 have volume ~ 12 * pi * 0.06^2 ~= 0.135 (less overlap at corners).
	if rep.Volume < 0.08 || rep.Volume > 0.25 {
		t.Errorf("unexpected wireframe volume %.4f", rep.Volume)
	}
}

func TestWireframeEdgesSelector(t *testing.T) {
	box, err := Box(1.0, 1.0, 1.0)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Wireframe(box, WireframeOptions{
		Thickness: 0.1,
		HasEdges:  true,
		Edges:     EdgeSelector{Kind: "vertical"},
		Segments:  6,
	})
	if err != nil {
		t.Fatalf("Wireframe(vertical) failed: %v", err)
	}
	rep := res.CheckTopology()
	if !rep.Watertight || rep.Volume <= 0 {
		t.Fatalf("expected watertight positive volume, got %+v", rep)
	}
	// 4 disconnected vertical corner posts -> 4 shells.
	if rep.Shells != 4 {
		t.Errorf("expected 4 vertical strut shells, got %d", rep.Shells)
	}
	if n, at := res.SelfIntersections(); n > 0 {
		t.Fatalf("unexpected self-intersections (%d near %v)", n, at)
	}
}

func TestDeformYAMLCompile(t *testing.T) {
	src := `version: 1
materials:
  steel: {color: '#8899aa', metallic: 0.8, roughness: 0.3}
parts:
  - name: bent_pillar
    primitive: box
    size: [0.3, 2.0, 0.3]
    ops:
      - {op: taper, axis: y, factor: 0.7}
      - {op: twist, axis: y, angleDeg: 90, segments: 12}
      - {op: bend, axis: y, dir: x, angleDeg: 45, segments: 12}
  - name: sheared_fin
    primitive: box
    size: [0.2, 1.0, 0.4]
    move: [2, 0, 0]
    ops:
      - {op: shear, axis: y, dir: z, amount: 0.4}
  - name: lantern_cage
    primitive: box
    size: [0.8, 1.0, 0.8]
    move: [-2, 0, 0]
    ops:
      - {op: wireframe, thickness: 0.08, segments: 8, material: steel}
`
	doc, ds := Parse("deform.cad.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatalf("Parse failed: %v", ds)
	}
	asm, ds := Compile(doc)
	if len(ds) > 0 || asm == nil {
		t.Fatalf("Compile failed: %v", ds)
	}
	if len(asm.Parts) != 3 {
		t.Fatalf("expected 3 compiled parts, got %d", len(asm.Parts))
	}
	for _, p := range asm.Parts {
		rep := p.Mesh.CheckTopology()
		if !rep.Watertight || rep.Volume <= 0 {
			t.Errorf("part %q not watertight/positive: %+v", p.Name, rep)
		}
	}
}
