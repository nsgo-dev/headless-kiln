package cad

import (
	"math"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

func assertOpWatertight(t *testing.T, name string, m *PolyMesh) TopologyReport {
	t.Helper()
	rep := m.CheckTopology()
	if !rep.Watertight || rep.BoundaryEdges != 0 || rep.NonManifoldEdges != 0 || rep.OrientationErrors != 0 {
		t.Fatalf("%s: not watertight/manifold: %+v", name, rep)
	}
	if rep.Volume <= 0 {
		t.Fatalf("%s: expected positive volume, got %g", name, rep.Volume)
	}
	return rep
}

func TestSemanticSelectors(t *testing.T) {
	box, err := Box(2, 1, 3)
	if err != nil {
		t.Fatal(err)
	}
	box.SetDefaultMaterial("steel")

	// Edge selectors on box (12 total edges: 4 top_rim, 4 bottom_rim, 4 vertical).
	if got := len(box.SelectEdges(EdgeSelector{Kind: "all"})); got != 12 {
		t.Fatalf("box all edges = %d, want 12", got)
	}
	if got := len(box.SelectEdges(EdgeSelector{Kind: "sharp"})); got != 12 {
		t.Fatalf("box sharp edges = %d, want 12", got)
	}
	if got := len(box.SelectEdges(EdgeSelector{Kind: "vertical"})); got != 4 {
		t.Fatalf("box vertical edges = %d, want 4", got)
	}
	if got := len(box.SelectEdges(EdgeSelector{Kind: "horizontal"})); got != 8 {
		t.Fatalf("box horizontal edges = %d, want 8", got)
	}
	if got := len(box.SelectEdges(EdgeSelector{Kind: "top_rim"})); got != 4 {
		t.Fatalf("box top_rim edges = %d, want 4", got)
	}
	if got := len(box.SelectEdges(EdgeSelector{Kind: "bottom_rim"})); got != 4 {
		t.Fatalf("box bottom_rim edges = %d, want 4", got)
	}
	if got := len(box.SelectEdges(EdgeSelector{Kind: "outer_rim"})); got != 8 {
		t.Fatalf("box outer_rim edges = %d, want 8", got)
	}
	// Axis + region filter.
	if got := len(box.SelectEdges(EdgeSelector{Kind: "horizontal", Axis: "x"})); got != 4 {
		t.Fatalf("box horizontal axis=x edges = %d, want 4", got)
	}
	if got := len(box.SelectEdges(EdgeSelector{
		Kind: "all",
		Region: RegionFilter{
			HasMin: [3]bool{false, true, false},
			Min:    Vec3{0, 0.25, 0},
		},
	})); got != 4 {
		t.Fatalf("box region y>=0.25 edges = %d, want 4", got)
	}
	// Union selector.
	if got := len(box.SelectEdges(EdgeSelector{
		Union: []EdgeSelector{{Kind: "top_rim"}, {Kind: "vertical"}},
	})); got != 8 {
		t.Fatalf("box union(top_rim, vertical) = %d, want 8", got)
	}

	// Pipe outer_rim must exclude inner cavity edges.
	pipe, err := Pipe(1.0, 0.7, 2.0, 16)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(pipe.SelectEdges(EdgeSelector{Kind: "outer_rim"})); got != 32 {
		t.Fatalf("pipe outer_rim = %d, want 32 (16 top + 16 bottom outer only)", got)
	}

	// Face selectors on box.
	if got := len(box.SelectFaces(FaceSelector{Kind: "all"})); got != 6 {
		t.Fatalf("box all faces = %d, want 6", got)
	}
	if got := len(box.SelectFaces(FaceSelector{Kind: "top"})); got != 1 {
		t.Fatalf("box top faces = %d, want 1", got)
	}
	if got := len(box.SelectFaces(FaceSelector{Kind: "bottom"})); got != 1 {
		t.Fatalf("box bottom faces = %d, want 1", got)
	}
	if got := len(box.SelectFaces(FaceSelector{Kind: "sides"})); got != 4 {
		t.Fatalf("box sides faces = %d, want 4", got)
	}
	if got := len(box.SelectFaces(FaceSelector{Kind: "cap"})); got != 2 {
		t.Fatalf("box cap faces = %d, want 2", got)
	}
	if got := len(box.SelectFaces(FaceSelector{Kind: "planar"})); got != 6 {
		t.Fatalf("box planar faces = %d, want 6", got)
	}
	if got := len(box.SelectFaces(FaceSelector{Kind: "all", Material: "steel"})); got != 6 {
		t.Fatalf("box material=steel faces = %d, want 6", got)
	}
	if got := len(box.SelectFaces(FaceSelector{Kind: "all", Material: "brass"})); got != 0 {
		t.Fatalf("box material=brass faces = %d, want 0", got)
	}
}

func TestBevelOperators(t *testing.T) {
	box, _ := Box(2, 1, 2)
	cyl, _ := Cylinder(1, 2, 24)

	cases := []struct {
		name string
		mesh *PolyMesh
		opts BevelOptions
	}{
		{
			name: "box_all_chamfer_1seg",
			mesh: box,
			opts: BevelOptions{Edges: EdgeSelector{Kind: "all"}, Width: 0.15, Segments: 1, Clamp: true},
		},
		{
			name: "box_all_fillet_4seg",
			mesh: box,
			opts: BevelOptions{Edges: EdgeSelector{Kind: "sharp"}, Width: 0.15, Segments: 4, Clamp: true},
		},
		{
			name: "box_vertical_only_3seg",
			mesh: box,
			opts: BevelOptions{Edges: EdgeSelector{Kind: "vertical"}, Width: 0.2, Segments: 3, Clamp: true},
		},
		{
			name: "box_top_rim_3seg",
			mesh: box,
			opts: BevelOptions{Edges: EdgeSelector{Kind: "top_rim"}, Width: 0.15, Segments: 3, Clamp: true},
		},
		{
			name: "box_clamped_oversized_width",
			mesh: box,
			opts: BevelOptions{Edges: EdgeSelector{Kind: "all"}, Width: 5.0, Segments: 2, Clamp: true},
		},
		{
			name: "cyl_top_rim_3seg",
			mesh: cyl,
			opts: BevelOptions{Edges: EdgeSelector{Kind: "top_rim"}, Width: 0.1, Segments: 3, Clamp: true},
		},
		{
			name: "cyl_both_rims_2seg",
			mesh: cyl,
			opts: BevelOptions{
				Edges:    EdgeSelector{Union: []EdgeSelector{{Kind: "top_rim"}, {Kind: "bottom_rim"}}},
				Width:    0.1,
				Segments: 2,
				Clamp:    true,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, _, err := Bevel(tc.mesh, tc.opts)
			if err != nil {
				t.Fatalf("Bevel failed: %v", err)
			}
			rep := assertOpWatertight(t, tc.name, out)
			if rep.Genus != 0 {
				t.Fatalf("%s: expected genus 0, got %d", tc.name, rep.Genus)
			}
			if rep.Volume >= tc.mesh.CheckTopology().Volume {
				t.Fatalf("%s: bevel should reduce volume, got %g >= %g", tc.name, rep.Volume, tc.mesh.CheckTopology().Volume)
			}
		})
	}
}

func TestShellOperator(t *testing.T) {
	// Open-top box: W=2, H=1, D=2, thickness=0.1 -> volume = 4.0 - 1.8*0.9*1.8 = 1.084
	box, _ := Box(2, 1, 2)
	openBox, err := Shell(box, ShellOptions{Thickness: 0.1, OpenTop: true})
	if err != nil {
		t.Fatalf("Shell openTop failed: %v", err)
	}
	rep := assertOpWatertight(t, "shell_open_box", openBox)
	wantVol := 2*1*2 - 1.8*0.9*1.8
	if math.Abs(rep.Volume-wantVol) > 1e-6 {
		t.Fatalf("shell open box volume = %g, want %g", rep.Volume, wantVol)
	}
	// Wall thickness check should report ~0.1.
	wt := SampleWallThickness(openBox)
	if math.Abs(wt.Min-0.1) > 1e-3 || math.Abs(wt.Median-0.1) > 1e-3 {
		t.Fatalf("shell wall thickness = %+v, want ~0.1", wt)
	}

	// Open-top cylinder.
	cyl, _ := Cylinder(1, 2, 24)
	openCyl, err := Shell(cyl, ShellOptions{Thickness: 0.1, OpenTop: true})
	if err != nil {
		t.Fatalf("Shell open cylinder failed: %v", err)
	}
	assertOpWatertight(t, "shell_open_cyl", openCyl)

	// Closed hollow box (2 concentric shells).
	closedBox, err := Shell(box, ShellOptions{Thickness: 0.1, OpenTop: false})
	if err != nil {
		t.Fatalf("Shell closed box failed: %v", err)
	}
	repClosed := assertOpWatertight(t, "shell_closed_box", closedBox)
	if repClosed.Shells != 2 {
		t.Fatalf("closed shell expected 2 shells, got %d", repClosed.Shells)
	}
	wantClosedVol := 2*1*2 - 1.8*0.8*1.8
	if math.Abs(repClosed.Volume-wantClosedVol) > 1e-6 {
		t.Fatalf("closed shell volume = %g, want %g", repClosed.Volume, wantClosedVol)
	}
}

func TestInsetAndExtrudeOperators(t *testing.T) {
	box, _ := Box(2, 1, 2)

	// Recessed top panel: inset by 0.2, depth -0.1 -> frustum from 2x2 (area 4) to 1.6x1.6 (area 2.56)
	recessed, err := Inset(box, InsetOptions{
		Faces:  FaceSelector{Kind: "top"},
		Amount: 0.2,
		Depth:  -0.1,
	})
	if err != nil {
		t.Fatalf("Inset failed: %v", err)
	}
	rep := assertOpWatertight(t, "inset_recess", recessed)
	wantVol := 4.0 - (0.1/3.0)*(4.0+2.56+math.Sqrt(4.0*2.56))
	if math.Abs(rep.Volume-wantVol) > 1e-6 {
		t.Fatalf("recessed box volume = %g, want %g", rep.Volume, wantVol)
	}

	// Extrude top face by 0.5 with taper scale 0.5.
	ext, err := Extrude(box, ExtrudeOptions{
		Faces:    FaceSelector{Kind: "top"},
		Distance: 0.5,
		Scale:    0.5,
	})
	if err != nil {
		t.Fatalf("Extrude failed: %v", err)
	}
	repExt := assertOpWatertight(t, "extrude_tapered", ext)
	// Frustum on top of 2x2 base to 1x1 top of height 0.5: V_frustum = (0.5/3)*(4 + 1 + 2) = 7/6
	wantExtVol := 4.0 + 7.0/6.0
	if math.Abs(repExt.Volume-wantExtVol) > 1e-6 {
		t.Fatalf("extruded box volume = %g, want %g", repExt.Volume, wantExtVol)
	}
}

func TestCreaseAwareSubsurf(t *testing.T) {
	box, _ := Box(2, 2, 2)

	// Crease=false: smooth subdivision turns cube into smooth sphere-like quad mesh.
	smooth, err := Subsurf(box, SubsurfOptions{Levels: 2, Crease: false, Smooth: true})
	if err != nil {
		t.Fatalf("Subsurf smooth failed: %v", err)
	}
	repSmooth := assertOpWatertight(t, "subsurf_smooth", smooth)
	if repSmooth.Volume >= 7.0 {
		t.Fatalf("smooth subsurf cube should shrink significantly from 8.0, got %g", repSmooth.Volume)
	}
	for fi, f := range smooth.Faces {
		if len(f.Verts) != 4 {
			t.Fatalf("subsurf face %d has %d verts, want 4 (quad)", fi, len(f.Verts))
		}
	}

	// Crease=true on all-sharp cube: retains exact cube silhouette and volume 8.0!
	creased, err := Subsurf(box, SubsurfOptions{Levels: 2, Crease: true, Smooth: true})
	if err != nil {
		t.Fatalf("Subsurf creased failed: %v", err)
	}
	repCreased := assertOpWatertight(t, "subsurf_creased", creased)
	if math.Abs(repCreased.Volume-8.0) > 1e-6 {
		t.Fatalf("creased cube subsurf volume = %g, want 8.0", repCreased.Volume)
	}

	// Cylinder: sharp top/bottom rims, smooth side walls -> rims stay flat at y=±1!
	cyl, _ := Cylinder(1, 2, 16)
	subCyl, err := Subsurf(cyl, SubsurfOptions{Levels: 2, Crease: true, Smooth: true})
	if err != nil {
		t.Fatalf("Subsurf cylinder failed: %v", err)
	}
	assertOpWatertight(t, "subsurf_cyl", subCyl)
	bb := subCyl.Bounds()
	if math.Abs(bb.Min.Y-(-1.0)) > 1e-6 || math.Abs(bb.Max.Y-1.0) > 1e-6 {
		t.Fatalf("creased cylinder bounds Y = [%g, %g], want [-1, 1]", bb.Min.Y, bb.Max.Y)
	}
}

func TestManifoldBooleans(t *testing.T) {
	// 1. Union of two overlapping boxes: [0..2]x[0..1]x[0..1] U [1..3]x[0..1]x[0..1] -> volume 3.0.
	b1, _ := Box(2, 1, 1)
	b2, _ := Box(2, 1, 1)
	b2.Translate(Vec3{1, 0, 0})
	u, err := Boolean(b1, b2, BoolUnion)
	if err != nil {
		t.Fatalf("Boolean union failed: %v", err)
	}
	repU := assertOpWatertight(t, "bool_union", u)
	if math.Abs(repU.Volume-3.0) > 1e-4 {
		t.Fatalf("union volume = %g, want 3.0", repU.Volume)
	}

	// 2. Intersect of the same two overlapping boxes -> volume 1.0.
	isect, err := Boolean(b1, b2, BoolIntersect)
	if err != nil {
		t.Fatalf("Boolean intersect failed: %v", err)
	}
	repI := assertOpWatertight(t, "bool_intersect", isect)
	if math.Abs(repI.Volume-1.0) > 1e-4 {
		t.Fatalf("intersect volume = %g, want 1.0", repI.Volume)
	}

	// 3. Subtract penetrating cylinder through-hole from box -> genus 1!
	plate, _ := Box(4, 0.5, 4)
	hole, _ := Cylinder(0.5, 1.0, 24)
	holed, err := Boolean(plate, hole, BoolSubtract)
	if err != nil {
		t.Fatalf("Boolean subtract through-hole failed: %v", err)
	}
	repH := assertOpWatertight(t, "bool_subtract_hole", holed)
	if repH.Genus != 1 {
		t.Fatalf("through-hole plate expected genus 1, got %d", repH.Genus)
	}
	cylArea := hole.CheckTopology().Volume / 1.0
	wantVol := 4*0.5*4 - cylArea*0.5
	if math.Abs(repH.Volume-wantVol) > 1e-3 {
		t.Fatalf("through-hole volume = %g, want %g", repH.Volume, wantVol)
	}

	// 4. Subtract flush/coplanar through-hole cylinder (same height 0.5 as plate).
	flushHole, _ := Cylinder(0.5, 0.5, 20)
	flushHoled, err := Boolean(plate, flushHole, BoolSubtract)
	if err != nil {
		t.Fatalf("Boolean subtract flush coplanar hole failed: %v", err)
	}
	repF := assertOpWatertight(t, "bool_subtract_flush_hole", flushHoled)
	if repF.Genus != 1 {
		t.Fatalf("flush through-hole plate expected genus 1, got %d", repF.Genus)
	}

	// 5. Batched 8-bolt-hole radial ring subtraction!
	ringPlate, _ := Box(10, 1, 10)
	var bolts []*PolyMesh
	const boltCount = 8
	const boltR = 0.4
	const ringR = 3.5
	for i := range boltCount {
		ang := 2 * math.Pi * float64(i) / float64(boltCount)
		c, _ := Cylinder(boltR, 1.5, 16)
		c.Translate(Vec3{ringR * math.Cos(ang), 0, -ringR * math.Sin(ang)})
		bolts = append(bolts, c)
	}
	bolted, err := BooleanBatch(ringPlate, bolts, BoolSubtract)
	if err != nil {
		t.Fatalf("BooleanBatch 8-bolt-hole ring failed: %v", err)
	}
	repB := assertOpWatertight(t, "bool_batch_8_bolts", bolted)
	if repB.Genus != boltCount {
		t.Fatalf("8-bolt plate expected genus %d, got %d", boltCount, repB.Genus)
	}

	// 6. Degenerate cases return clean errors.
	big, _ := Box(10, 10, 10)
	small, _ := Box(1, 1, 1)
	if _, err := Boolean(small, big, BoolSubtract); err == nil {
		t.Fatal("expected error when subtract removes entire target")
	}
	far, _ := Box(1, 1, 1)
	far.Translate(Vec3{20, 0, 0})
	if _, err := Boolean(small, far, BoolIntersect); err == nil {
		t.Fatal("expected error when intersect is disjoint")
	}
}

func TestSpatialAndCraftsmanshipDiagnostics(t *testing.T) {
	base, _ := Box(1, 1, 1)

	// Flush contact (top of base at y=0.5, bottom of topBox at y=0.5).
	flushTop, _ := Box(1, 1, 1)
	flushTop.Translate(Vec3{0, 1.0, 0})
	st, dist := ClassifyPair(base, flushTop, 1e-4, 2e-3)
	if st != ContactTouching || dist > 1e-6 {
		t.Fatalf("flush pair = (%s, %g), want (CONTACT, ~0)", st, dist)
	}

	// Volumetric intersection (overlap by 0.2).
	overlap, _ := Box(1, 1, 1)
	overlap.Translate(Vec3{0, 0.8, 0})
	st, dist = ClassifyPair(base, overlap, 1e-4, 2e-3)
	if st != ContactIntersecting || dist != 0 {
		t.Fatalf("overlapping pair = (%s, %g), want (INTERSECTING, 0)", st, dist)
	}

	// Near gap (1 mm = 0.001 m).
	nearGap, _ := Box(1, 1, 1)
	nearGap.Translate(Vec3{0, 1.001, 0})
	st, dist = ClassifyPair(base, nearGap, 1e-4, 2e-3)
	if st != ContactNearGap || math.Abs(dist-0.001) > 1e-5 {
		t.Fatalf("near-gap pair = (%s, %g), want (NEAR_GAP, 0.001)", st, dist)
	}

	// Disjoint (0.05 m).
	disjoint, _ := Box(1, 1, 1)
	disjoint.Translate(Vec3{0, 1.05, 0})
	st, dist = ClassifyPair(base, disjoint, 1e-4, 2e-3)
	if st != ContactDisjoint || math.Abs(dist-0.05) > 1e-5 {
		t.Fatalf("disjoint pair = (%s, %g), want (DISJOINT, 0.05)", st, dist)
	}

	// 2D Cross-section of a Pipe: 2 loops, exact polygonal annular area.
	pipe, _ := Pipe(1.0, 0.5, 2.0, 32)
	cs, err := CrossSection(pipe, "y", 0.0)
	if err != nil {
		t.Fatalf("CrossSection pipe failed: %v", err)
	}
	if cs.LoopCount != 2 {
		t.Fatalf("pipe cross-section loops = %d, want 2", cs.LoopCount)
	}
	wantPipeArea := pipe.CheckTopology().Volume / 2.0
	if math.Abs(cs.Area-wantPipeArea) > 1e-4 {
		t.Fatalf("pipe cross-section area = %g, want %g", cs.Area, wantPipeArea)
	}
}

func TestComplexHardSurfaceYAMLAssemblies(t *testing.T) {
	// Complex reference assembly:
	// 1. Beveled, shelled mechanical enclosure with 6-bolt-hole mounting flange ring
	// 2. Panel-lined recessed lid sitting flush on top (CONTACT)
	// 3. Crease-subdivided curved handle on top of lid (CONTACT)
	yamlSrc := `
version: 1
name: mechanical_enclosure
units: mm
params:
  w: 80
  h: 40
  d: 60
  wall: 4
  bolt_r: 2.5
materials:
  body:
    color: "#4a5568"
    roughness: 0.4
    metallic: 0.7
  accent:
    color: "#d97706"
    roughness: 0.35
    metallic: 0.5
parts:
  - name: flange
    primitive: box
    size: [w + 20, 6, d + 20]
    material: body
    ops:
      - op: bevel
        edges: vertical
        width: 5
        segments: 3
      - op: subtract
        parts:
          - primitive: cylinder
            radius: bolt_r
            height: 12
            segments: 16
            pattern:
              kind: radial
              count: 6
              radius: 36
  - name: housing
    primitive: box
    size: [w, h, d]
    material: body
    ops:
      - op: bevel
        edges: vertical
        width: 4
        segments: 2
      - op: shell
        thickness: wall
        openTop: true
    on:
      target: flange
      face: top
  - name: armor_lid
    primitive: box
    size: [w - 2, 8, d - 2]
    material: accent
    ops:
      - op: bevel
        edges: vertical
        width: 3
        segments: 2
      - op: inset
        faces: top
        amount: 6
        depth: 2
        material: body
    on:
      target: housing
      face: top
  - name: subd_knob
    primitive: cylinder
    radius: 10
    height: 12
    segments: 12
    material: accent
    ops:
      - op: subsurf
        levels: 2
        crease: true
    on:
      target: armor_lid
      face: top
`
	doc, diags := Parse("enclosure.cad.yaml", []byte(yamlSrc))
	if len(diags) > 0 {
		t.Fatalf("Parse failed: %v", diags)
	}
	asm, compDiags := Compile(doc)
	if diag.HasErrors(compDiags) {
		t.Fatalf("Compile failed: %v", compDiags)
	}
	if !asm.Watertight || len(asm.Parts) != 4 {
		t.Fatalf("unexpected assembly: watertight=%v parts=%d", asm.Watertight, len(asm.Parts))
	}
	// Flange has 6 through-holes => genus 6!
	if asm.Parts[0].Topology.Genus != 6 {
		t.Fatalf("flange genus = %d, want 6", asm.Parts[0].Topology.Genus)
	}

	// Verify craftsmanship contact graph: flange-housing, housing-lid, lid-knob are CONTACT; 0 INTERSECTING!
	craft := AnalyzeCraftsmanship(asm, CraftsmanshipOptions{})
	if craft.IntersectingPairs != 0 {
		t.Fatalf("expected 0 intersecting pairs, got %d (%+v)", craft.IntersectingPairs, craft.Contacts)
	}
	if craft.ContactPairs < 3 {
		t.Fatalf("expected >= 3 flush contact pairs, got %d (%+v)", craft.ContactPairs, craft.Contacts)
	}

	// Determinism: compile a second time and verify identical vertex/triangle counts and volumes.
	asm2, compDiags2 := Compile(doc)
	if diag.HasErrors(compDiags2) {
		t.Fatalf("second Compile failed: %v", compDiags2)
	}
	if asm.Triangles != asm2.Triangles || asm.Vertices != asm2.Vertices || asm.Volume != asm2.Volume {
		t.Fatalf("non-deterministic compile: (%d,%d,%g) vs (%d,%d,%g)",
			asm.Triangles, asm.Vertices, asm.Volume, asm2.Triangles, asm2.Vertices, asm2.Volume)
	}
}

func TestBeveledFlange8Bolts(t *testing.T) {
	box, err := Box(100, 6, 80)
	if err != nil {
		t.Fatal(err)
	}
	flange, _, err := Bevel(box, BevelOptions{
		Edges:    EdgeSelector{Kind: "vertical"},
		Width:    5,
		Segments: 3,
		Clamp:    true,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertOpWatertight(t, "beveled_flange", flange)

	var bolts []*PolyMesh
	for i := range 8 {
		ang := 2 * math.Pi * float64(i) / 8.0
		c, err := Cylinder(2.5, 12, 16)
		if err != nil {
			t.Fatal(err)
		}
		c.Translate(Vec3{36 * math.Cos(ang), 0, -36 * math.Sin(ang)})
		bolts = append(bolts, c)
	}
	res, err := BooleanBatch(flange, bolts, BoolSubtract)
	if err != nil {
		// Check each individual bolt to pinpoint which bolt triggers the issue.
		for i, b := range bolts {
			if _, berr := Boolean(flange, b, BoolSubtract); berr != nil {
				t.Logf("single bolt[%d] failed: %v", i, berr)
			}
		}
		t.Fatalf("BooleanBatch 8-bolt beveled flange failed: %v", err)
	}
	rep := assertOpWatertight(t, "beveled_flange_8_bolts", res)
	if rep.Genus != 8 {
		t.Fatalf("expected genus 8, got %d", rep.Genus)
	}
}
