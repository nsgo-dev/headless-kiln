package sceneclothproxy

import (
	"encoding/json"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevetclinic"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"go.yaml.in/yaml/v3"
)

func TestVertexGroupMasks(t *testing.T) {
	// 5 vertices along Y in [0, 1] and radial distances in XZ.
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},      // 0: bottom, center
			{X: 0.5, Y: 0.25, Z: 0}, // 1
			{X: 0, Y: 0.5, Z: 0},    // 2: mid, center
			{X: 1, Y: 0.75, Z: 0},   // 3: outer
			{X: 0, Y: 1, Z: 0},      // 4: top, center
		},
		Normals: []math3d.Vec3{
			{Y: -1}, // 0: down
			{X: 1},  // 1: side
			{Y: 0.5, X: 0.8660254},
			{Y: 0.85, X: 0.5267827},
			{Y: 1}, // 4: up
		},
	}
	bounds := math3d.AABB{Min: math3d.Vec3{X: 0, Y: 0, Z: 0}, Max: math3d.Vec3{X: 1, Y: 1, Z: 0}}

	t.Run("sphere", func(t *testing.T) {
		w, err := EvaluateVertexMask(mesh, bounds, scenecore5.MaskSpec{
			Type:    MaskSphere,
			Center:  [3]float64{0, 0, 0},
			Radius:  0.2,
			Falloff: 0.6,
		})
		if err != nil {
			t.Fatalf("sphere mask: %v", err)
		}
		if w[0] != 1 {
			t.Fatalf("center vertex weight = %v, want 1", w[0])
		}
		if w[2] <= 0 || w[2] >= 1 {
			t.Fatalf("mid falloff vertex weight = %v, want in (0, 1)", w[2])
		}
		if w[4] != 0 {
			t.Fatalf("outside vertex weight = %v, want 0", w[4])
		}
		inv, err := EvaluateVertexMask(mesh, bounds, scenecore5.MaskSpec{
			Type:    MaskSphere,
			Center:  [3]float64{0, 0, 0},
			Radius:  0.2,
			Falloff: 0.6,
			Invert:  true,
		})
		if err != nil {
			t.Fatalf("inverted sphere mask: %v", err)
		}
		for i := range w {
			if math.Abs((w[i]+inv[i])-1) > 1e-9 {
				t.Fatalf("invert[%d]: w=%v inv=%v", i, w[i], inv[i])
			}
		}
	})

	t.Run("box", func(t *testing.T) {
		w, err := EvaluateVertexMask(mesh, bounds, scenecore5.MaskSpec{
			Type:    MaskBox,
			Min:     [3]float64{-0.1, -0.1, -0.1},
			Max:     [3]float64{0.1, 0.5, 0.1},
			Falloff: 0.5,
		})
		if err != nil {
			t.Fatalf("box mask: %v", err)
		}
		if w[0] != 1 || w[2] != 1 {
			t.Fatalf("inside box weights = %v, %v, want 1, 1", w[0], w[2])
		}
		if w[4] != 0 {
			t.Fatalf("outside box weight = %v, want 0", w[4])
		}
	})

	t.Run("height", func(t *testing.T) {
		w, err := EvaluateVertexMask(mesh, bounds, scenecore5.MaskSpec{
			Type: MaskHeight,
			MinY: 0.5,
			MaxY: 1.0,
		})
		if err != nil {
			t.Fatalf("height mask: %v", err)
		}
		if w[0] != 0 || w[1] != 0 || w[2] != 0 {
			t.Fatalf("lower half weights = %v, want 0", w[:3])
		}
		if math.Abs(w[3]-0.5) > 1e-6 {
			t.Fatalf("mid-upper weight = %v, want 0.5", w[3])
		}
		if w[4] != 1 {
			t.Fatalf("top weight = %v, want 1", w[4])
		}
	})

	t.Run("slope", func(t *testing.T) {
		w, err := EvaluateVertexMask(mesh, bounds, scenecore5.MaskSpec{
			Type:   MaskSlope,
			MinDot: 0.7,
			MaxDot: 1.0,
		})
		if err != nil {
			t.Fatalf("slope mask: %v", err)
		}
		if w[0] != 0 || w[1] != 0 || w[2] != 0 {
			t.Fatalf("down/side/low-slope weights = %v, want 0", w[:3])
		}
		if w[3] <= 0 || w[3] >= 1 {
			t.Fatalf("sloped weight = %v, want in (0, 1)", w[3])
		}
		if w[4] != 1 {
			t.Fatalf("top face weight = %v, want 1", w[4])
		}
	})

	t.Run("radial", func(t *testing.T) {
		w, err := EvaluateVertexMask(mesh, bounds, scenecore5.MaskSpec{
			Type:        MaskRadial,
			Axis:        "y",
			InnerRadius: 0.2,
			OuterRadius: 0.8,
		})
		if err != nil {
			t.Fatalf("radial mask: %v", err)
		}
		if w[0] != 0 || w[2] != 0 || w[4] != 0 {
			t.Fatalf("center axis weights = %v, %v, %v, want 0", w[0], w[2], w[4])
		}
		if math.Abs(w[1]-0.5) > 1e-6 {
			t.Fatalf("r=0.5 weight = %v, want 0.5", w[1])
		}
		if w[3] != 1 {
			t.Fatalf("r=1.0 weight = %v, want 1", w[3])
		}
	})
}

func TestModifierStackYAMLValidation(t *testing.T) {
	validYAML := `
vertexGroups:
  upper:
    type: height
    minY: 0.5
    maxY: 1.0
  top:
    type: slope
    minDot: 0.7
    maxDot: 1.0
modifiers:
  - type: weld
    distance: 0.001
  - type: displace
    kind: fbm
    strength: 0.05
    scale: 2.0
    mask: top
  - type: smooth
    iterations: 2
    enabled: false
    mask:
      type: sphere
      center: [0, 0.5, 0]
      radius: 0.5
      falloff: 0.2
  - type: array
    count: 2
    offset: [1.5, 0, 0]
`
	spec, err := ParseModifierStackYAML([]byte(validYAML))
	if err != nil {
		t.Fatalf("ParseModifierStackYAML valid: %v", err)
	}
	if len(spec.Modifiers) != 4 {
		t.Fatalf("got %d modifiers, want 4", len(spec.Modifiers))
	}
	if spec.Modifiers[2].IsEnabled() {
		t.Fatalf("modifiers[2] should be disabled")
	}
	if !spec.Modifiers[3].Offset.IsVec || spec.Modifiers[3].Offset.Vec != [3]float64{1.5, 0, 0} {
		t.Fatalf("array offset = %+v, want [1.5, 0, 0]", spec.Modifiers[3].Offset)
	}

	// Unknown vertex group fails.
	if _, err := ParseModifierStackYAML([]byte("modifiers:\n  - type: smooth\n    mask: missing\n")); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("expected unknown vertex group error, got %v", err)
	}
	// Unknown field fails (KnownFields).
	if _, err := ParseModifierStackYAML([]byte("modifiers:\n  - type: weld\n    distance: 0.01\n    bogus: 1\n")); err == nil {
		t.Fatalf("expected unknown field error")
	}
	// Mask on topology modifier fails.
	if _, err := ParseModifierStackYAML([]byte("modifiers:\n  - type: solidify\n    thickness: 0.1\n    mask:\n      type: height\n      minY: 0\n      maxY: 1\n")); err == nil {
		t.Fatalf("expected mask-unsupported error for solidify")
	}
}

func TestModifierStackMaskedDeform(t *testing.T) {
	// Subdivided cube so there are vertices at bottom, middle, and top.
	b := wrapSinglePartBuilt(makeSplitCubeMesh(0.5), nil, nil)
	if _, err := scenemeshops.ApplyMeshModifiers(b, scenemesh.MeshProcessOptions{SubdivideLevels: 1}); err != nil {
		t.Fatalf("subdivide: %v", err)
	}
	orig := scenecore2.CloneMesh(b.Drawables[0].Parts[0].Mesh)

	// Displace ONLY top faces using slope mask.
	spec := &ModifierStackSpec{
		VertexGroups: map[string]scenecore5.MaskSpec{
			"topFaces": {Type: MaskSlope, MinDot: 0.7, MaxDot: 1.0},
		},
		Modifiers: []ModifierStep{
			{
				Type:     ModDisplace,
				Kind:     scenemesh.DisplaceWave,
				Strength: 0.25,
				Scale:    1.3,
				Mask:     MaskRef{Group: "topFaces"},
			},
		},
	}
	if _, err := ApplyModifierStack(b, spec); err != nil {
		t.Fatalf("ApplyModifierStack slope displace: %v", err)
	}
	got := b.Drawables[0].Parts[0].Mesh
	movedTop, pinnedBottom := 0, 0
	for i, p := range orig.Positions {
		diff := got.Positions[i].Sub(p).Len()
		if orig.Normals[i].Y < 0.5 {
			if diff > 1e-5 {
				t.Fatalf("non-top vertex %d (n.Y=%v) moved by %v, want 0", i, orig.Normals[i].Y, diff)
			}
			pinnedBottom++
		} else if orig.Normals[i].Y > 0.9 && diff > 1e-4 {
			movedTop++
		}
	}
	if movedTop == 0 || pinnedBottom == 0 {
		t.Fatalf("expected movedTop > 0 and pinnedBottom > 0, got %d and %d", movedTop, pinnedBottom)
	}

	// Twist ONLY upper half using height mask.
	b2 := wrapSinglePartBuilt(makeSharedCubeMesh(0.5), nil, nil)
	if _, err := scenemeshops.ApplyMeshModifiers(b2, scenemesh.MeshProcessOptions{SubdivideLevels: 1}); err != nil {
		t.Fatalf("subdivide2: %v", err)
	}
	orig2 := scenecore2.CloneMesh(b2.Drawables[0].Parts[0].Mesh)
	spec2 := &ModifierStackSpec{
		Modifiers: []ModifierStep{
			{
				Type:    ModTwist,
				Axis:    "y",
				Degrees: 90,
				Mask: MaskRef{Inline: &scenecore5.MaskSpec{
					Type: MaskHeight,
					MinY: 0.5,
					MaxY: 1.0,
				}},
			},
		},
	}
	if _, err := ApplyModifierStack(b2, spec2); err != nil {
		t.Fatalf("ApplyModifierStack height twist: %v", err)
	}
	got2 := b2.Drawables[0].Parts[0].Mesh
	movedUpper, pinnedLower := 0, 0
	for i, p := range orig2.Positions {
		diff := got2.Positions[i].Sub(p).Len()
		if p.Y <= 0 {
			if diff > 1e-5 {
				t.Fatalf("lower vertex %d (y=%v) moved by %v, want 0", i, p.Y, diff)
			}
			pinnedLower++
		} else if diff > 1e-3 {
			movedUpper++
		}
	}
	if movedUpper == 0 || pinnedLower == 0 {
		t.Fatalf("expected movedUpper > 0 and pinnedLower > 0, got %d and %d", movedUpper, pinnedLower)
	}
}

func TestModifierStackComposablePipelineAndDeterminism(t *testing.T) {
	// Start with an offset quad so weld -> mirror -> solidify -> displace (masked) -> smooth (masked) -> disabled step -> array -> weighted_normal -> decimate -> uv_project -> vcolor all exercise cleanly.
	makeInput := func() *scenemodel.Built {
		m := makeQuadMesh(1, 1)
		// Shift slightly into +X so mirror across X produces two symmetric halves.
		for i := range m.Positions {
			m.Positions[i].X += 0.2
		}
		return wrapSinglePartBuilt(m, nil, nil)
	}

	stackYAML := `
vertexGroups:
  upper:
    type: height
    minY: 0.2
    maxY: 1.0
  center:
    type: sphere
    center: [0, 0, 0.5]
    radius: 0.8
    falloff: 0.4
modifiers:
  - type: weld
    distance: 0.001
  - type: mirror
    axis: x
  - type: solidify
    thickness: 0.2
    offset: 0
  - type: subdivide
    levels: 1
  - type: displace
    kind: fbm
    strength: 0.04
    scale: 2.0
    mask: upper
  - type: smooth
    iterations: 2
    mask: center
  - type: smooth
    iterations: 5
    enabled: false
  - type: array
    count: 2
    offset: [3.0, 0, 0]
  - type: weighted_normal
    mode: area-angle
  - type: decimate
    ratio: 0.7
  - type: uv_project
    mode: box
  - type: vcolor
    bake: height
`
	spec, err := ParseModifierStackYAML([]byte(stackYAML))
	if err != nil {
		t.Fatalf("ParseModifierStackYAML: %v", err)
	}

	b1 := makeInput()
	rep1, err := ApplyModifierStack(b1, spec)
	if err != nil {
		t.Fatalf("ApplyModifierStack run 1: %v", err)
	}
	b2 := makeInput()
	rep2, err := ApplyModifierStack(b2, spec)
	if err != nil {
		t.Fatalf("ApplyModifierStack run 2: %v", err)
	}

	if len(rep1.Steps) != len(spec.Modifiers) {
		t.Fatalf("steps len = %d, want %d", len(rep1.Steps), len(spec.Modifiers))
	}
	// Disabled step 6 must not change counts from step 5.
	if rep1.Steps[6].Enabled {
		t.Fatalf("step 6 should report enabled=false")
	}
	if rep1.Steps[6].Vertices != rep1.Steps[5].Vertices || rep1.Steps[6].Triangles != rep1.Steps[5].Triangles {
		t.Fatalf("disabled step 6 changed geometry counts: %+v vs %+v", rep1.Steps[5], rep1.Steps[6])
	}
	// Array doubled triangles from step 6 -> step 7.
	if rep1.Steps[7].Triangles != rep1.Steps[6].Triangles*2 {
		t.Fatalf("array step 7 triangles = %d, want %d", rep1.Steps[7].Triangles, rep1.Steps[6].Triangles*2)
	}
	// Decimate reduced triangles from step 8 -> step 9.
	if rep1.Steps[9].Triangles >= rep1.Steps[8].Triangles {
		t.Fatalf("decimate step 9 triangles = %d, want < %d", rep1.Steps[9].Triangles, rep1.Steps[8].Triangles)
	}
	// Final mesh must have UVs and vertex colors.
	m1 := b1.Drawables[0].Parts[0].Mesh
	m2 := b2.Drawables[0].Parts[0].Mesh
	if len(m1.UVs) != len(m1.Positions) {
		t.Fatalf("uv_project did not produce per-vertex UVs: %d vs %d", len(m1.UVs), len(m1.Positions))
	}
	if len(b1.Drawables[0].Parts[0].VertexColors) != len(m1.Positions) {
		t.Fatalf("vcolor did not produce vertex colors: %d vs %d", len(b1.Drawables[0].Parts[0].VertexColors), len(m1.Positions))
	}
	// Bit-exact determinism across runs.
	if rep1.AfterVertices != rep2.AfterVertices || rep1.AfterTriangles != rep2.AfterTriangles {
		t.Fatalf("non-deterministic counts: %+v vs %+v", rep1, rep2)
	}
	if len(m1.Positions) != len(m2.Positions) || len(m1.Indices) != len(m2.Indices) {
		t.Fatalf("non-deterministic mesh lengths")
	}
	for i := range m1.Positions {
		if m1.Positions[i] != m2.Positions[i] {
			t.Fatalf("non-deterministic position[%d]: %v vs %v", i, m1.Positions[i], m2.Positions[i])
		}
	}
}

func TestModifierStackAllTypes(t *testing.T) {
	b := wrapSinglePartBuilt(makeSharedCubeMesh(0.5), nil, nil)
	// Build a simple target triangle plane at Y=1 for shrinkwrap.
	targetTris := [][3][3]float64{
		{{-2, 1, -2}, {2, 1, -2}, {2, 1, 2}},
		{{-2, 1, -2}, {2, 1, 2}, {-2, 1, 2}},
	}
	ang := 45.0
	spec := &ModifierStackSpec{
		Modifiers: []ModifierStep{
			{Type: ModSubdivide, Levels: 1},
			{Type: ModTaper, Axis: "y", Factor: -0.2},
			{Type: ModTwist, Axis: "y", Degrees: 30},
			{Type: ModBend, Axis: "y", Degrees: 20},
			{Type: ModShear, Axis: "y", Dir: "x", Amount: 0.15},
			{Type: ModStretch, Axis: "y", Factor: 0.2},
			{Type: ModCast, Shape: scenemesh.CastSphere, Factor: 0.25},
			{Type: ModWave, Axis: "radial", Height: 0.05, Width: 0.5},
			{Type: ModDisplace, Kind: scenemesh.DisplaceVoronoi, Strength: 0.02, Scale: 2},
			{Type: ModShrinkwrap, ShrinkwrapTris: targetTris, Mask: MaskRef{Inline: &scenecore5.MaskSpec{Type: MaskHeight, MinY: 0.8, MaxY: 1.0}}},
			{Type: ModEdgeSplit, Angle: &ang},
			{Type: ModWeightedNormal, Mode: "angle"},
		},
	}
	rep, err := ApplyModifierStack(b, spec)
	if err != nil {
		t.Fatalf("ApplyModifierStack all types: %v", err)
	}
	if len(rep.Steps) != len(spec.Modifiers) || rep.AfterTriangles == 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func parseStack(t *testing.T, doc string) *ModifierStackSpec {
	t.Helper()
	spec, err := ParseModifierStackYAML([]byte(doc))
	if err != nil {
		t.Fatalf("parse stack: %v\n%s", err, doc)
	}
	return spec
}

func TestModifierStackAttributeMaskRestrictsLaterSteps(t *testing.T) {
	spec := parseStack(t, `vertexGroups:
  right: {type: box, min: [0.1, -1, -2], max: [2, 1, 2]}
modifiers:
  - type: attribute
    attribute: {name: right, op: read, source: "group:right"}
  - type: attribute
    attribute: {name: left, op: math, math: invert, a: right}
  - type: warp
    mask: attr:left
    warp: {from: [0, 0, 0], to: [0, 1, 0]}
`)
	b := hookScene(t, math3d.Vec3{}, math3d.Vec3{X: 5})
	rep, err := ApplyModifierStack(b, spec)
	if err != nil {
		t.Fatal(err)
	}
	if a := rep.Steps[1].Attribute; a == nil || a.Name != "left" || a.Min != 0 || a.Max != 1 || a.Vertices != 81 {
		t.Fatalf("left attribute report = %+v", a)
	}
	if rep.Steps[2].Mask != "attr:left" {
		t.Fatalf("warp mask label = %q, want attr:left", rep.Steps[2].Mask)
	}
	for v, p := range hookGrid(8).Positions {
		got := b.Drawables[0].Parts[0].Mesh.Positions[v]
		want := float32(1)
		if p.X >= 0.1 {
			want = 0
		}
		if math.Abs(float64(got.Y-want)) > 1e-6 {
			t.Fatalf("vertex %d at %v: y %v, want %v", v, p, got.Y, want)
		}
	}
}

func TestModifierStackAttributeStepMaskBlends(t *testing.T) {
	spec := parseStack(t, `modifiers:
  - type: attribute
    attribute: {name: w, op: set, value: 0.25}
  - type: attribute
    mask: {type: box, min: [0.1, -1, -2], max: [2, 1, 2]}
    attribute: {name: w, op: set, value: 1}
`)
	b := hookScene(t, math3d.Vec3{}, math3d.Vec3{})
	attrs := attributeStore{}
	for _, step := range spec.Modifiers {
		mask, err := resolveMask(spec, step.Mask, attrs)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := applyAttributeStep(b, spec, *step.Attribute, mask, attrs); err != nil {
			t.Fatal(err)
		}
	}
	vals := attrs["w"][attrKey{b.Drawables[0], 0}]
	for v, p := range hookGrid(8).Positions {
		want := 0.25
		if p.X >= 0.1 {
			want = 1
		}
		if vals[v] != want {
			t.Fatalf("vertex %d at %v: w %v, want %v", v, p, vals[v], want)
		}
	}
}

func TestModifierStackAttributeSlopeMaskUsesWorldNormals(t *testing.T) {
	spec := parseStack(t, `vertexGroups:
  top: {type: slope, minDot: 0.9, maxDot: 1}
modifiers:
  - type: attribute
    mask: top
    attribute: {name: masked, op: set, value: 1}
  - type: attribute
    attribute: {name: read, op: read, source: "group:top"}
`)
	// A quarter turn about Z brings the hard-edged cube's +X face to the top, so only its vertices face up in world space.
	mesh := makeSplitCubeMesh(0.5)
	b := wrapSinglePartBuilt(mesh, nil, nil)
	b.Drawables[0].Node.SetRotation(math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, math.Pi/2))
	attrs := attributeStore{}
	for _, step := range spec.Modifiers {
		mask, err := resolveMask(spec, step.Mask, attrs)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := applyAttributeStep(b, spec, *step.Attribute, mask, attrs); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"masked", "read"} {
		vals := attrs[name][attrKey{b.Drawables[0], 0}]
		for v, n := range mesh.Normals {
			want := 0.0
			if n.X > 0.5 {
				want = 1
			}
			if math.Abs(vals[v]-want) > 1e-3 {
				t.Fatalf("%s vertex %d with normal %v = %v, want %v", name, v, n, vals[v], want)
			}
		}
	}
}

func TestModifierStackAttributeMathRejectsNonFinite(t *testing.T) {
	spec := parseStack(t, `modifiers:
  - type: attribute
    attribute: {name: x, op: set, value: 1e308}
  - type: attribute
    attribute: {name: y, op: math, math: add, a: x, b: x}
`)
	b := hookScene(t, math3d.Vec3{}, math3d.Vec3{})
	_, err := ApplyModifierStack(b, spec)
	if err == nil || !strings.Contains(err.Error(), `math add gives +Inf for attribute "y"`) {
		t.Fatalf("overflowing math step error = %v", err)
	}
	sm := &stepMask{attr: "n", attrs: attributeStore{"n": {attrKey{b.Drawables[0], 0}: {math.NaN(), 0.5}}}}
	w, err := sm.weights(b.Drawables[0], 0, render3d.Mesh{Positions: make([]math3d.Vec3, 2)}, math3d.AABB{})
	if err != nil || w[0] != 0 || w[1] != 0.5 {
		t.Fatalf("NaN attribute weights = %v, %v; want [0 0.5]", w, err)
	}
}

// TestModifierStackAttributeHugeValuesStayFinite checks that large finite values keep the report's mean and a masked blend finite, so -json can encode the report.
func TestModifierStackAttributeHugeValuesStayFinite(t *testing.T) {
	spec := parseStack(t, `modifiers:
  - type: attribute
    attribute: {name: big, op: set, value: 1e308}
  - type: attribute
    attribute: {name: mix, op: set, value: -1e308}
  - type: attribute
    mask: {type: box, min: [0.1, -1, -2], max: [2, 1, 2]}
    attribute: {name: mix, op: set, value: 1e308}
`)
	b := hookScene(t, math3d.Vec3{}, math3d.Vec3{})
	rep, err := ApplyModifierStack(b, spec)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := json.Marshal(rep); err != nil {
		t.Fatalf("report does not encode: %v", err)
	}
	if a := rep.Steps[0].Attribute; a == nil || math.Abs(a.Mean/1e308-1) > 1e-12 || a.Max != 1e308 {
		t.Fatalf("big report = %+v, want mean and max 1e308", a)
	}
	if a := rep.Steps[2].Attribute; a == nil || a.Min != -1e308 || a.Max != 1e308 {
		t.Fatalf("masked mix report = %+v, want min -1e308 and max 1e308", a)
	}
}

// TestModifierStackAttributeNamedLikeNonFiniteNumber checks that attributes named inf or nan, which strconv.ParseFloat also reads, work as math operands.
func TestModifierStackAttributeNamedLikeNonFiniteNumber(t *testing.T) {
	spec := parseStack(t, `modifiers:
  - type: attribute
    attribute: {name: inf, op: set, value: 0.5}
  - type: attribute
    attribute: {name: NaN, op: set, value: 0.25}
  - type: attribute
    attribute: {name: y, op: math, math: add, a: inf, b: NaN}
`)
	b := hookScene(t, math3d.Vec3{}, math3d.Vec3{})
	rep, err := ApplyModifierStack(b, spec)
	if err != nil {
		t.Fatal(err)
	}
	if a := rep.Steps[2].Attribute; a == nil || a.Min != 0.75 || a.Max != 0.75 {
		t.Fatalf("y report = %+v, want 0.75 everywhere", a)
	}
	if _, _, err := attrOperand("1e999"); err == nil {
		t.Fatal("operand 1e999 parsed, want an error")
	}
}

func TestModifierStackAttributeMath(t *testing.T) {
	for _, tc := range []struct {
		fn   string
		a, b float64
		want float64
	}{
		{"add", 0.5, 2, 2.5}, {"subtract", 0.5, 2, -1.5}, {"multiply", 0.5, 2, 1}, {"divide", 1, 4, 0.25}, {"divide", 1, 0, 0},
		{"min", 0.5, 2, 0.5}, {"max", 0.5, 2, 2}, {"power", 2, 3, 8}, {"power", -2, 0.5, 0},
		{"invert", 0.25, 0, 0.75}, {"abs", -3, 0, 3}, {"clamp", 1.5, 0, 1},
	} {
		if got := attrMath(tc.fn, tc.a, []float64{tc.b}, 0); got != tc.want {
			t.Errorf("%s(%v, %v) = %v, want %v", tc.fn, tc.a, tc.b, got, tc.want)
		}
	}
}

func TestModifierStackAttributeCaptureMatchesVColor(t *testing.T) {
	for _, tc := range []struct {
		op    AttributeOp
		field scenevetclinic.VColorField
	}{{AttrCurvature, scenevetclinic.VColorCurvature}, {AttrAO, scenevetclinic.VColorAO}} {
		mesh := makeSplitCubeMesh(0.5)
		b := wrapSinglePartBuilt(mesh, nil, nil)
		attrs := attributeStore{}
		a := AttributeSpec{Name: "f", Op: tc.op, Samples: 16}
		if _, err := applyAttributeStep(b, &ModifierStackSpec{}, a, nil, attrs); err != nil {
			t.Fatalf("%s: %v", tc.op, err)
		}
		ref := wrapSinglePartBuilt(makeSplitCubeMesh(0.5), nil, nil)
		if _, err := sceneproject.BakeVertexColors(ref, scenevetclinic.VColorOptions{Channels: scenevetclinic.VColorChannels{R: tc.field}, Samples: 16}); err != nil {
			t.Fatalf("%s vcolor: %v", tc.op, err)
		}
		got := attrs["f"][attrKey{b.Drawables[0], 0}]
		cols := ref.Drawables[0].Parts[0].VertexColors
		if len(got) != len(cols) {
			t.Fatalf("%s: %d values, want %d", tc.op, len(got), len(cols))
		}
		for v := range got {
			if float32(got[v]) != cols[v].X {
				t.Fatalf("%s vertex %d = %v, vcolor writes %v", tc.op, v, got[v], cols[v].X)
			}
		}
	}
}

func TestModifierStackAttributeNoiseAndDistance(t *testing.T) {
	capture := func(a AttributeSpec) []float64 {
		t.Helper()
		b := hookScene(t, math3d.Vec3{}, math3d.Vec3{X: 5})
		attrs := attributeStore{}
		if _, err := applyAttributeStep(b, &ModifierStackSpec{}, a, nil, attrs); err != nil {
			t.Fatalf("%s: %v", a.Op, err)
		}
		return attrs[a.Name][attrKey{b.Drawables[0], 0}]
	}
	for _, kind := range []scenemesh.DisplaceKind{"", scenemesh.DisplaceVoronoi, scenemesh.DisplaceWave} {
		a := AttributeSpec{Name: "n", Op: AttrNoise, Kind: kind, Scale: 3, Seed: 7}
		first, second := capture(a), capture(a)
		lo, hi := math.Inf(1), math.Inf(-1)
		for v := range first {
			if first[v] != second[v] {
				t.Fatalf("noise %q vertex %d differs between runs: %v, %v", kind, v, first[v], second[v])
			}
			lo, hi = min(lo, first[v]), max(hi, first[v])
		}
		if lo < 0 || hi > 1 || hi-lo < 0.05 {
			t.Fatalf("noise %q spans [%v, %v], want a spread inside [0, 1]", kind, lo, hi)
		}
	}
	maxDist := 6.0
	d := capture(AttributeSpec{Name: "d", Op: AttrDistance, Target: "Empty", MinDist: 4, MaxDist: &maxDist})
	for v, p := range hookGrid(8).Positions {
		dist := math.Hypot(float64(p.X)-5, float64(p.Z))
		want := scenecore1.Clamp01((dist - 4) / 2)
		if math.Abs(d[v]-want) > 1e-5 {
			t.Fatalf("distance vertex %d at %v = %v, want %v", v, p, d[v], want)
		}
	}
}

func TestModifierStackAttributeAfterTopologyChange(t *testing.T) {
	spec := parseStack(t, `modifiers:
  - type: attribute
    attribute: {name: w, op: set, value: 1}
  - type: subdivide
  - type: smooth
    mask: attr:w
`)
	b := wrapSinglePartBuilt(makeSharedCubeMesh(0.5), nil, nil)
	if _, err := ApplyModifierStack(b, spec); err == nil || !strings.Contains(err.Error(), "capture it after that step") {
		t.Fatalf("stale attribute: err %v", err)
	}
}

func TestModifierStackAttributeAndEngineValidation(t *testing.T) {
	for _, tc := range []struct {
		doc, want string
	}{
		{"modifiers:\n  - type: smooth\n    mask: attr:nope\n", "no earlier enabled attribute step captures"},
		{"modifiers:\n  - type: attribute\n    enabled: false\n    attribute: {name: w, op: set}\n  - type: smooth\n    mask: attr:w\n", "no earlier enabled attribute step captures"},
		{"modifiers:\n  - type: smooth\n    mask: \"attr:\"\n", "must name an attribute"},
		{"modifiers:\n  - type: smooth\n    attribute: {name: w, op: set}\n", "goes with type: attribute"},
		{"modifiers:\n  - type: bevel\n    remesh: {}\n", "goes with type: remesh"},
		{"modifiers:\n  - type: attribute\n", "attribute block"},
		{"modifiers:\n  - type: attribute\n    attribute: {name: 1w, op: set}\n", "attribute name"},
		{"modifiers:\n  - type: attribute\n    attribute: {name: w, op: blur}\n", "op must be"},
		{"modifiers:\n  - type: attribute\n    attribute: {name: w, op: math, math: add, a: 1}\n", "b:"},
		{"modifiers:\n  - type: attribute\n    attribute: {name: w, op: math, math: invert, a: other}\n", "captures \"other\""},
		{"modifiers:\n  - type: attribute\n    attribute: {name: w, op: read, source: \"group:none\"}\n", "unknown vertex group"},
		{"modifiers:\n  - type: attribute\n    attribute: {name: w, op: ao, samples: 4}\n", "samples"},
		{"modifiers:\n  - type: attribute\n    attribute: {name: w, op: distance}\n", "target"},
		{"modifiers:\n  - type: attribute\n    attribute: {name: w, op: set}\n  - type: laplacian\n    anchor: attr:w\n    handle: {type: sphere, radius: 1}\n", "can only be a step's mask"},
		{"modifiers:\n  - type: bevel\n    mask: {type: sphere, radius: 1}\n", "mask is only supported"},
		{"modifiers:\n  - type: boolean\n", "boolean block with cutter"},
		{"modifiers:\n  - type: scatter\n    scatter: {count: 3}\n", "scatter block with instances"},
	} {
		if _, err := ParseModifierStackYAML([]byte(tc.doc)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: err %v, want %q", tc.doc, err, tc.want)
		}
	}
	spec := parseStack(t, "modifiers:\n  - type: bevel\n")
	if _, err := ApplyModifierStack(wrapSinglePartBuilt(makeSharedCubeMesh(0.5), nil, nil), spec); err == nil || !strings.Contains(err.Error(), "needs the engines") {
		t.Fatalf("engine step without engine: err %v", err)
	}
}

func TestModifierStackYAMLRoundTrip(t *testing.T) {
	doc := `vertexGroups:
  top: {type: height, minY: 0.5, maxY: 1}
modifiers:
  - type: attribute
    attribute: {name: wear, op: curvature}
  - type: attribute
    mask: top
    attribute: {name: wear2, op: math, math: multiply, a: wear, b: "2"}
  - type: displace
    mask: attr:wear2
    strength: 0.1
  - type: wave
    height: 0.2
    offset: 0.5
  - type: array
    count: 2
    offset: [1, 0, 0]
  - type: smooth
    mask: {type: sphere, radius: 1}
  - type: boolean
    boolean: {cutter: cutter.glb, op: union, offset: [0, 1, 0], autoUV: false}
  - type: bevel
    bevel: {width: 0.05, segments: 3, fillRim: false}
  - type: remesh
    enabled: false
    remesh: {resolution: 32, smooth: 0}
  - type: wireframe
    wireframe: {thickness: 0.01, sides: 4}
  - type: catmull_clark
    catmullClark: {levels: 2, creaseAngle: 40}
  - type: scatter
    scatter: {instances: [rock.glb, tree.glb], weights: [1, 2], count: 20, seed: 4, scaleRange: [0.5, 1.5], yawRandom: false}
`
	spec := parseStack(t, doc)
	out, err := yaml.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	again := parseStack(t, string(out))
	if !reflect.DeepEqual(spec, again) {
		t.Fatalf("stack changed on a round trip:\n%s", out)
	}
	out2, err := yaml.Marshal(again)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != string(out2) {
		t.Fatalf("second round trip wrote\n%s\nwant\n%s", out2, out)
	}
}
