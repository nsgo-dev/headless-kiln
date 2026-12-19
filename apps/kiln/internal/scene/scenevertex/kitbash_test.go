package scenevertex

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func makeKitbashBoxScene(name, matName string, minPt, maxPt math3d.Vec3, socketName string, socketPos math3d.Vec3, socketRot math3d.Quat) *sceneclothedit1.Scene {
	root := scene3d.NewNode("main")
	obj := scene3d.NewNode(name)
	_ = root.AddChild(obj)

	if socketName != "" {
		sock := scene3d.NewNode(socketName)
		sock.SetPosition(socketPos)
		if socketRot != (math3d.Quat{}) {
			sock.SetRotation(socketRot)
		}
		_ = obj.AddChild(sock)
	}

	x0, y0, z0 := minPt.X, minPt.Y, minPt.Z
	x1, y1, z1 := maxPt.X, maxPt.Y, maxPt.Z
	positions := []math3d.Vec3{
		// +Z
		{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1},
		// -Z
		{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0},
		// +X
		{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1},
		// -X
		{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0},
		// +Y
		{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0},
		// -Y
		{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1},
	}
	normals := []math3d.Vec3{
		{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		{Z: -1}, {Z: -1}, {Z: -1}, {Z: -1},
		{X: 1}, {X: 1}, {X: 1}, {X: 1},
		{X: -1}, {X: -1}, {X: -1}, {X: -1},
		{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		{Y: -1}, {Y: -1}, {Y: -1}, {Y: -1},
	}
	var indices []uint32
	for f := range uint32(6) {
		base := f * 4
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	mat := scenemodel.Material{
		Name:      matName,
		BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1},
		Roughness: 0.6,
		Metallic:  0.1,
	}
	part := scenemodel.Part{
		MeshID:     1,
		MaterialID: 1,
		Mesh: render3d.Mesh{
			Positions: positions,
			Normals:   normals,
			Indices:   indices,
		},
		Material: mat,
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: obj},
		Drawables: []*scenemodel.Drawable{{
			Node:   obj,
			Object: name,
			Parts:  []scenemodel.Part{part},
		}},
		Meshes:    1,
		Materials: 1,
	}
	return &sceneclothedit1.Scene{
		Path:          name + ".glb",
		Built:         built,
		MaterialNames: map[uint32]string{1: matName},
	}
}

func TestKitbashParseAndValidate(t *testing.T) {
	validYAML := `
name: sword
slots:
  - name: handle
    options:
      - {file: hilt_a.glb, weight: 2}
      - {file: hilt_b.glb, weight: 1}
  - name: blade
    attachTo: handle
    attachFace: top
    offset: [0, 0.05, 0]
    scaleRange: [0.9, 1.1]
    rotationJitter: [0, 5, 0]
    options:
      - {file: blade_long.glb, weight: 1}
      - {file: blade_curved.glb, weight: 1}
  - name: gem
    attachTo: handle
    attachFace: socket:gem_socket
    optional: true
    chance: 0.5
    options:
      - {file: gem.glb}
palettes:
  - name: steel
    overrides: {"*": {color: "#b8c0cc", metallic: 0.9, roughness: 0.25}}
  - name: gold
    overrides: {"*": {color: "#d4af37", metallic: 0.95, roughness: 0.2}}
`
	spec, err := ParseKitbashSpec([]byte(validYAML))
	if err != nil {
		t.Fatalf("ParseKitbashSpec failed: %v", err)
	}
	if len(spec.Slots) != 3 || len(spec.Palettes) != 2 {
		t.Fatalf("unexpected counts: slots=%d palettes=%d", len(spec.Slots), len(spec.Palettes))
	}

	cases := []struct {
		name string
		yaml string
		want string
	}{
		{
			name: "unknown field",
			yaml: "slots:\n  - name: a\n    bogus: 1\n    options: [{file: a.glb}]\n",
			want: "field bogus not found",
		},
		{
			name: "cycle",
			yaml: "slots:\n  - name: a\n    attachTo: b\n    options: [{file: a.glb}]\n  - name: b\n    attachTo: a\n    options: [{file: b.glb}]\n",
			want: "cycle",
		},
		{
			name: "unknown attachTo",
			yaml: "slots:\n  - name: a\n    attachTo: missing\n    options: [{file: a.glb}]\n",
			want: "unknown attachTo",
		},
		{
			name: "invalid attachFace",
			yaml: "slots:\n  - name: a\n    options: [{file: a.glb}]\n  - name: b\n    attachTo: a\n    attachFace: diagonal\n    options: [{file: b.glb}]\n",
			want: "invalid attachFace",
		},
		{
			name: "bad palette color",
			yaml: "slots:\n  - name: a\n    options: [{file: a.glb}]\npalettes:\n  - name: bad\n    overrides: {\"*\": {color: \"nope\"}}\n",
			want: "invalid hex color",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseKitbashSpec([]byte(tc.yaml))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got err=%v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestKitbashPlanDeduplicationAndDeterminism(t *testing.T) {
	specYAML := `
slots:
  - name: handle
    options:
      - {file: hilt_a.glb, weight: 2}
      - {file: hilt_b.glb, weight: 1}
  - name: blade
    attachTo: handle
    attachFace: top
    options:
      - {file: blade_long.glb, weight: 1}
      - {file: blade_curved.glb, weight: 1}
palettes:
  - name: steel
    overrides: {"*": {color: "#b8c0cc", metallic: 0.9, roughness: 0.25}}
  - name: gold
    overrides: {"*": {color: "#d4af37", metallic: 0.95, roughness: 0.2}}
`
	spec, err := ParseKitbashSpec([]byte(specYAML))
	if err != nil {
		t.Fatal(err)
	}

	// 2 handles * 2 blades * 2 palettes = 8 unique combinations.
	plansA, err := PlanKitbashVariants(spec, KitbashPlanOptions{Count: 8, Seed: 42})
	if err != nil {
		t.Fatal(err)
	}
	plansB, err := PlanKitbashVariants(spec, KitbashPlanOptions{Count: 8, Seed: 42})
	if err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	for i := range plansA {
		if plansA[i].Signature != plansB[i].Signature {
			t.Fatalf("non-deterministic plan at %d: %s vs %s", i, plansA[i].Signature, plansB[i].Signature)
		}
		seen[plansA[i].Signature] = true
	}
	if len(seen) != 8 {
		t.Fatalf("expected all 8 unique combinations, got %d", len(seen))
	}

	// Requesting more than total combinations still succeeds with all 8 unique covered.
	plansOver, err := PlanKitbashVariants(spec, KitbashPlanOptions{Count: 10, Seed: 42})
	if err != nil {
		t.Fatal(err)
	}
	if len(plansOver) != 10 {
		t.Fatalf("expected 10 plans, got %d", len(plansOver))
	}
}

func TestKitbashOptionalSlotSkipsDependentChild(t *testing.T) {
	specYAML := `
slots:
  - name: handle
    options: [{file: hilt.glb}]
  - name: guard
    attachTo: handle
    attachFace: top
    optional: true
    chance: 0
    options: [{file: guard.glb}]
  - name: gem
    attachTo: guard
    attachFace: front
    options: [{file: gem.glb}]
`
	spec, err := ParseKitbashSpec([]byte(specYAML))
	if err != nil {
		t.Fatal(err)
	}
	plans, err := PlanKitbashVariants(spec, KitbashPlanOptions{Count: 1, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(plans[0].Choices) != 3 {
		t.Fatalf("expected 3 choices, got %d", len(plans[0].Choices))
	}
	if plans[0].Choices[0].Skipped {
		t.Fatalf("handle should not be skipped")
	}
	if !plans[0].Choices[1].Skipped || !plans[0].Choices[2].Skipped {
		t.Fatalf("guard and dependent gem should both be skipped: %+v", plans[0].Choices)
	}
}

func TestKitbashFaceSnappingAndPaletteAndMerge(t *testing.T) {
	specYAML := `
name: sword
slots:
  - name: blade
    attachTo: handle
    attachFace: top
    offset: [0, 0.1, 0]
    options: [{file: blade.glb}]
  - name: handle
    options: [{file: hilt.glb}]
  - name: wing
    attachTo: handle
    attachFace: right
    options: [{file: wing.glb}]
palettes:
  - name: gold
    overrides:
      "*": {color: "#d4af37", metallic: 0.95, roughness: 0.2}
`
	spec, err := ParseKitbashSpec([]byte(specYAML))
	if err != nil {
		t.Fatal(err)
	}

	hilt := makeKitbashBoxScene("hilt", "HiltMat", math3d.Vec3{X: -0.1, Y: 0, Z: -0.1}, math3d.Vec3{X: 0.1, Y: 0.5, Z: 0.1}, "", math3d.Vec3{}, math3d.Quat{})
	blade := makeKitbashBoxScene("blade", "BladeMat", math3d.Vec3{X: -0.05, Y: -0.5, Z: -0.02}, math3d.Vec3{X: 0.05, Y: 0.5, Z: 0.02}, "", math3d.Vec3{}, math3d.Quat{})
	wing := makeKitbashBoxScene("wing", "WingMat", math3d.Vec3{X: 0, Y: 0, Z: -0.05}, math3d.Vec3{X: 0.3, Y: 0.2, Z: 0.05}, "", math3d.Vec3{}, math3d.Quat{})
	assets := map[string]*sceneclothedit1.Scene{
		"hilt.glb":  hilt,
		"blade.glb": blade,
		"wing.glb":  wing,
	}

	plans, err := PlanKitbashVariants(spec, KitbashPlanOptions{Count: 1, Seed: 7})
	if err != nil {
		t.Fatal(err)
	}

	// Without merge: 3 draw calls, 3 materials.
	scNoMerge, repNoMerge, err := AssembleKitbashVariant(spec, plans[0], assets, KitbashBuildOptions{MergeMaterials: false})
	if err != nil {
		t.Fatal(err)
	}
	if repNoMerge.DrawCalls != 3 || repNoMerge.Triangles != 36 {
		t.Fatalf("unexpected counts without merge: drawCalls=%d tris=%d", repNoMerge.DrawCalls, repNoMerge.Triangles)
	}
	// Verify blade snapped flush on top of handle (0.5) + offset (0.1) = 0.6 .. 1.6.
	var bladePart, wingPart *KitbashChosenPart
	for i := range repNoMerge.Parts {
		switch repNoMerge.Parts[i].Slot {
		case "blade":
			bladePart = &repNoMerge.Parts[i]
		case "wing":
			wingPart = &repNoMerge.Parts[i]
		}
	}
	if bladePart == nil || bladePart.Bounds == nil {
		t.Fatal("missing blade part bounds")
	}
	if math.Abs(bladePart.Bounds.Min[1]-0.6) > 1e-4 || math.Abs(bladePart.Bounds.Max[1]-1.6) > 1e-4 {
		t.Fatalf("blade Y bounds = [%v, %v], want [0.6, 1.6]", bladePart.Bounds.Min[1], bladePart.Bounds.Max[1])
	}
	// Verify wing snapped flush on right (+X) of handle (0.1) -> [0.1, 0.4] and centered on handle Y (0.25 -> [0.15, 0.35]).
	if wingPart == nil || wingPart.Bounds == nil {
		t.Fatal("missing wing part bounds")
	}
	if math.Abs(wingPart.Bounds.Min[0]-0.1) > 1e-4 || math.Abs(wingPart.Bounds.Max[0]-0.4) > 1e-4 {
		t.Fatalf("wing X bounds = [%v, %v], want [0.1, 0.4]", wingPart.Bounds.Min[0], wingPart.Bounds.Max[0])
	}
	if math.Abs(wingPart.Bounds.Min[1]-0.15) > 1e-4 || math.Abs(wingPart.Bounds.Max[1]-0.35) > 1e-4 {
		t.Fatalf("wing Y bounds = [%v, %v], want [0.15, 0.35]", wingPart.Bounds.Min[1], wingPart.Bounds.Max[1])
	}

	// Verify palette applied to assembled scene without mutating templates.
	for _, d := range scNoMerge.Built.Drawables {
		for _, p := range d.Parts {
			if math.Abs(float64(p.Material.Metallic)-0.95) > 1e-4 || math.Abs(float64(p.Material.Roughness)-0.2) > 1e-4 {
				t.Fatalf("palette override not applied: metallic=%v roughness=%v", p.Material.Metallic, p.Material.Roughness)
			}
		}
	}
	if math.Abs(float64(hilt.Built.Drawables[0].Parts[0].Material.Metallic)-0.1) > 1e-4 {
		t.Fatalf("template hilt material was mutated")
	}

	// With MergeMaterials: all 3 slots got identical gold material, so they merge into 1 material & 1 draw call!
	_, repMerged, err := AssembleKitbashVariant(spec, plans[0], assets, KitbashBuildOptions{MergeMaterials: true})
	if err != nil {
		t.Fatal(err)
	}
	if repMerged.Materials != 1 || repMerged.DrawCalls != 1 || repMerged.Triangles != 36 {
		t.Fatalf("expected merged 1 material & 1 draw call & 36 tris, got mats=%d draws=%d tris=%d",
			repMerged.Materials, repMerged.DrawCalls, repMerged.Triangles)
	}
}

func TestKitbashSocketAttachment(t *testing.T) {
	specYAML := `
slots:
  - name: handle
    options: [{file: hilt.glb}]
  - name: blade
    attachTo: handle
    attachFace: socket:blade_mount
    offset: [0, 0.2, 0]
    options: [{file: blade.glb}]
`
	spec, err := ParseKitbashSpec([]byte(specYAML))
	if err != nil {
		t.Fatal(err)
	}

	// Socket sits at (0, 1.0, 0) rotated 90 deg around Z (so local +Y points along -X).
	rot90Z := math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, float32(math.Pi/2))
	hilt := makeKitbashBoxScene("hilt", "HiltMat", math3d.Vec3{X: -0.1, Y: 0, Z: -0.1}, math3d.Vec3{X: 0.1, Y: 1.0, Z: 0.1}, "blade_mount", math3d.Vec3{Y: 1.0}, rot90Z)
	blade := makeKitbashBoxScene("blade", "BladeMat", math3d.Vec3{X: -0.05, Y: 0, Z: -0.05}, math3d.Vec3{X: 0.05, Y: 0.5, Z: 0.05}, "", math3d.Vec3{}, math3d.Quat{})
	assets := map[string]*sceneclothedit1.Scene{"hilt.glb": hilt, "blade.glb": blade}

	plans, err := PlanKitbashVariants(spec, KitbashPlanOptions{Count: 1, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}

	_, rep, err := AssembleKitbashVariant(spec, plans[0], assets, KitbashBuildOptions{})
	if err != nil {
		t.Fatal(err)
	}

	var bladePart *KitbashChosenPart
	for i := range rep.Parts {
		if rep.Parts[i].Slot == "blade" {
			bladePart = &rep.Parts[i]
		}
	}
	if bladePart == nil || bladePart.Bounds == nil {
		t.Fatal("missing blade part")
	}
	// Offset (0, 0.2, 0) in socket space rotated 90 deg around Z becomes (-0.2, 1.0, 0) in world space!
	// And blade [0, 0.5] along local +Y extends to [-0.7, -0.2] along world X!
	if math.Abs(bladePart.Position[0]-(-0.2)) > 1e-4 || math.Abs(bladePart.Position[1]-1.0) > 1e-4 {
		t.Fatalf("blade world pos = %v, want [-0.2, 1.0, 0]", bladePart.Position)
	}
	if math.Abs(bladePart.Bounds.Min[0]-(-0.7)) > 1e-4 || math.Abs(bladePart.Bounds.Max[0]-(-0.2)) > 1e-4 {
		t.Fatalf("blade world X bounds = [%v, %v], want [-0.7, -0.2]", bladePart.Bounds.Min[0], bladePart.Bounds.Max[0])
	}
}
