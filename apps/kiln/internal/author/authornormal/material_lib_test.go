package authornormal

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func TestMaterialPresetsPhysicalCalibration(t *testing.T) {
	all := MaterialPresets("")
	if len(all) < 24 {
		t.Fatalf("expected at least 24 calibrated presets, got %d", len(all))
	}

	required := []string{
		// Metals
		"gold", "silver", "copper", "bronze", "iron", "brushed-steel", "chrome", "titanium", "rusted-iron",
		// Dielectrics / Natural
		"oak-wood", "dark-walnut", "stone", "granite", "marble", "clay", "leather", "cloth", "rubber", "plastic-gloss", "plastic-matte",
		// Glass / Emissive / Sci-Fi
		"clear-glass", "frosted-glass", "neon-cyan", "neon-magenta", "hologram", "lava-glow",
	}

	seen := map[string]bool{}
	for _, p := range all {
		if seen[p.Name] {
			t.Fatalf("duplicate preset name %q", p.Name)
		}
		seen[p.Name] = true

		if p.Description == "" {
			t.Errorf("preset %q missing description", p.Name)
		}
		for i := range 3 {
			if p.BaseColor[i] < 0 || p.BaseColor[i] > 1 {
				t.Errorf("preset %q baseColor[%d] = %v out of [0, 1]", p.Name, i, p.BaseColor[i])
			}
			if p.Emissive[i] < 0 || p.Emissive[i] > 1 {
				t.Errorf("preset %q emissive[%d] = %v out of [0, 1]", p.Name, i, p.Emissive[i])
			}
		}
		if p.BaseColor[3] <= 0 || p.BaseColor[3] > 1 {
			t.Errorf("preset %q alpha = %v out of (0, 1]", p.Name, p.BaseColor[3])
		}
		if p.Metallic < 0 || p.Metallic > 1 {
			t.Errorf("preset %q metallic = %v out of [0, 1]", p.Name, p.Metallic)
		}
		if p.Roughness < 0 || p.Roughness > 1 {
			t.Errorf("preset %q roughness = %v out of [0, 1]", p.Name, p.Roughness)
		}
		if p.IOR < 1.0 || p.IOR > 3.0 {
			t.Errorf("preset %q IOR = %v out of physical range [1.0, 3.0]", p.Name, p.IOR)
		}
		if p.Transmission < 0 || p.Transmission > 1 {
			t.Errorf("preset %q transmission = %v out of [0, 1]", p.Name, p.Transmission)
		}
		if p.Clearcoat < 0 || p.Clearcoat > 1 {
			t.Errorf("preset %q clearcoat = %v out of [0, 1]", p.Name, p.Clearcoat)
		}
		if p.EmissiveStrength < 0 {
			t.Errorf("preset %q emissiveStrength = %v < 0", p.Name, p.EmissiveStrength)
		}
		if _, err := scenelod.ParseAlphaMode(p.AlphaMode); err != nil {
			t.Errorf("preset %q invalid alphaMode %q: %v", p.Name, p.AlphaMode, err)
		}

		switch p.Category {
		case MaterialCategoryMetals:
			if p.Metallic < 0.85 {
				t.Errorf("metal preset %q metallic = %v, want >= 0.85", p.Name, p.Metallic)
			}
		case MaterialCategoryNatural:
			if p.Metallic > 0.1 {
				t.Errorf("dielectric preset %q metallic = %v, want <= 0.1", p.Name, p.Metallic)
			}
		case MaterialCategorySciFi:
		case MaterialCategoryCharacter:
			if p.Metallic > 0.1 || p.Shading == nil || !slices.Contains(ShadingRoles, p.Shading.Role) {
				t.Errorf("character preset %q: metallic %v, shading %+v", p.Name, p.Metallic, p.Shading)
			}
		default:
			t.Errorf("preset %q has unknown category %q", p.Name, p.Category)
		}

		if _, err := ResolveMaterialPreset(p, MaterialAdjustOptions{}); err != nil {
			t.Errorf("ResolveMaterialPreset(%q): %v", p.Name, err)
		}
	}

	for _, name := range required {
		if !seen[name] {
			t.Errorf("missing required preset %q", name)
		}
	}

	glass, ok := LookupMaterialPreset("clear-glass")
	if !ok {
		t.Fatal("clear-glass not found")
	}
	if glass.AlphaMode != "blend" || glass.Roughness > 0.1 || math.Abs(glass.IOR-1.5) > 1e-6 {
		t.Errorf("clear-glass calibration mismatch: alphaMode=%s roughness=%v ior=%v", glass.AlphaMode, glass.Roughness, glass.IOR)
	}
}

func TestResolveMaterialPresetAdjustments(t *testing.T) {
	gold, ok := LookupMaterialPreset("gold")
	if !ok {
		t.Fatal("gold not found")
	}

	// Pure red tint (#FF0000) zeroes G and B while keeping R.
	tinted, err := ResolveMaterialPreset(gold, MaterialAdjustOptions{
		Tint:           "#FF0000",
		RoughnessDelta: 0.25,
	})
	if err != nil {
		t.Fatalf("ResolveMaterialPreset: %v", err)
	}
	if math.Abs(float64(tinted.BaseColor.X)-gold.BaseColor[0]) > 1e-4 {
		t.Errorf("tinted R = %v, want %v", tinted.BaseColor.X, gold.BaseColor[0])
	}
	if tinted.BaseColor.Y != 0 || tinted.BaseColor.Z != 0 {
		t.Errorf("tinted G,B = (%v, %v), want (0, 0)", tinted.BaseColor.Y, tinted.BaseColor.Z)
	}
	wantRough := gold.Roughness + 0.25
	if math.Abs(float64(tinted.Roughness)-wantRough) > 1e-5 {
		t.Errorf("roughness = %v, want %v", tinted.Roughness, wantRough)
	}

	// Clamping roughness delta at 0 and 1.
	clampedHigh, err := ResolveMaterialPreset(gold, MaterialAdjustOptions{RoughnessDelta: 5.0})
	if err != nil || clampedHigh.Roughness != 1.0 {
		t.Errorf("clampedHigh roughness = %v (err=%v), want 1.0", clampedHigh.Roughness, err)
	}
	clampedLow, err := ResolveMaterialPreset(gold, MaterialAdjustOptions{RoughnessDelta: -5.0})
	if err != nil || clampedLow.Roughness != 0.0 {
		t.Errorf("clampedLow roughness = %v (err=%v), want 0.0", clampedLow.Roughness, err)
	}

	// Emissive scaling on neon-cyan (both scaling up and zeroing out).
	neon, ok := LookupMaterialPreset("neon-cyan")
	if !ok {
		t.Fatal("neon-cyan not found")
	}
	baseMat, err := ResolveMaterialPreset(neon, MaterialAdjustOptions{})
	if err != nil {
		t.Fatal(err)
	}
	boosted, err := ResolveMaterialPreset(neon, MaterialAdjustOptions{EmissiveScale: 2.0, HasEmissiveScale: true})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(float64(boosted.Emissive.Z)-float64(baseMat.Emissive.Z)*2.0) > 1e-4 {
		t.Errorf("boosted emissive Z = %v, want %v", boosted.Emissive.Z, baseMat.Emissive.Z*2)
	}
	zeroed, err := ResolveMaterialPreset(neon, MaterialAdjustOptions{EmissiveScale: 0, HasEmissiveScale: true})
	if err != nil {
		t.Fatal(err)
	}
	if zeroed.Emissive.X != 0 || zeroed.Emissive.Y != 0 || zeroed.Emissive.Z != 0 {
		t.Errorf("zeroed emissive = %v, want zero", zeroed.Emissive)
	}
}

func makeTwoSlotTestBuilt() *scenemodel.Built {
	boxA := makeArrayTestBox("Body", 1)
	boxB := makeArrayTestBox("Trim", 2)
	boxA.Drawables[0].Parts[0].Material.BaseColor = math3d.Vec4{X: 0.2, Y: 0.3, Z: 0.4, W: 1}
	boxA.Drawables[0].Parts[0].Material.Roughness = 0.7
	boxA.Drawables[0].Parts[0].Material.Metallic = 0.0

	boxB.Drawables[0].Object = "trim"
	boxB.Drawables[0].Node = scene3d.NewNode("trim")
	boxB.Drawables[0].Parts[0].Material.BaseColor = math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1}
	boxB.Drawables[0].Parts[0].Material.Roughness = 0.5
	boxB.Drawables[0].Parts[0].Material.Metallic = 0.1

	return &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{
			Objects: map[string]*scene3d.Node{
				"box":  boxA.Drawables[0].Node,
				"trim": boxB.Drawables[0].Node,
			},
		},
		Drawables: []*scenemodel.Drawable{boxA.Drawables[0], boxB.Drawables[0]},
		Meshes:    2,
		Materials: 2,
	}
}

func TestApplyMaterialPresetSlotPreservesOtherSlots(t *testing.T) {
	b := makeTwoSlotTestBuilt()
	origBody := b.Drawables[0].Parts[0].Material
	origPosCount := len(b.Drawables[1].Parts[0].Mesh.Positions)
	origUVCount := len(b.Drawables[1].Parts[0].Mesh.UVs)

	rep, err := ApplyMaterialPreset(b, MaterialApplyOptions{
		Preset: "gold",
		Slot:   "Trim",
	})
	if err != nil {
		t.Fatalf("ApplyMaterialPreset by name: %v", err)
	}
	if rep.TotalSlots != 2 || len(rep.MatchedSlots) != 1 || rep.MatchedSlots[0] != "Trim" || rep.ModifiedParts != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	// Body slot untouched.
	if b.Drawables[0].Parts[0].Material != origBody {
		t.Errorf("unrelated slot Body was modified: got %+v, want %+v", b.Drawables[0].Parts[0].Material, origBody)
	}
	// Trim slot updated to gold while keeping slot name and geometry/UVs.
	trimMat := b.Drawables[1].Parts[0].Material
	if trimMat.Name != "Trim" {
		t.Errorf("slot name = %q, want Trim", trimMat.Name)
	}
	if trimMat.Metallic != 1.0 || math.Abs(float64(trimMat.Roughness)-0.18) > 1e-5 {
		t.Errorf("trim material not updated to gold: metallic=%v roughness=%v", trimMat.Metallic, trimMat.Roughness)
	}
	if len(b.Drawables[1].Parts[0].Mesh.Positions) != origPosCount || len(b.Drawables[1].Parts[0].Mesh.UVs) != origUVCount {
		t.Errorf("geometry/UVs altered during material apply")
	}

	// Apply by 0-based index 0 (Body) to clear-glass.
	rep2, err := ApplyMaterialPreset(b, MaterialApplyOptions{
		Preset: "clear-glass",
		Slot:   "0",
	})
	if err != nil {
		t.Fatalf("ApplyMaterialPreset by index: %v", err)
	}
	if len(rep2.MatchedSlots) != 1 || rep2.MatchedSlots[0] != "Body" {
		t.Fatalf("unexpected report2: %+v", rep2)
	}
	bodyMat := b.Drawables[0].Parts[0].Material
	if bodyMat.AlphaMode != render3d.AlphaBlend || math.Abs(float64(bodyMat.IOR)-1.5) > 1e-5 {
		t.Errorf("body material not updated to clear-glass: alphaMode=%v ior=%v", bodyMat.AlphaMode, bodyMat.IOR)
	}
	// Trim still gold.
	if b.Drawables[1].Parts[0].Material.Metallic != 1.0 {
		t.Errorf("Trim slot lost gold metallic after updating slot 0")
	}
}

func TestBuildMaterialSwatchDeterministicAndValidGLB(t *testing.T) {
	b1, rep1, err := BuildMaterialSwatch("chrome", MaterialAdjustOptions{})
	if err != nil {
		t.Fatalf("BuildMaterialSwatch: %v", err)
	}
	if rep1.Preset != "chrome" || rep1.Category != "metals" || rep1.Vertices == 0 || rep1.Triangles == 0 {
		t.Fatalf("unexpected swatch report: %+v", rep1)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB(1): %v", err)
	}

	b2, _, err := BuildMaterialSwatch("chrome", MaterialAdjustOptions{})
	if err != nil {
		t.Fatalf("BuildMaterialSwatch(2): %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB(2): %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("swatch GLB output is not deterministic (%d vs %d bytes)", len(glb1), len(glb2))
	}
	if len(glb1) < 12 || string(glb1[0:4]) != "glTF" {
		t.Fatalf("swatch output missing glTF magic header")
	}

	// Verify mesh bounds rest on y = 0 and normals are unit length.
	mesh := b1.Drawables[0].Parts[0].Mesh
	minY := math.Inf(1)
	maxY := math.Inf(-1)
	for _, p := range mesh.Positions {
		if float64(p.Y) < minY {
			minY = float64(p.Y)
		}
		if float64(p.Y) > maxY {
			maxY = float64(p.Y)
		}
	}
	if math.Abs(minY) > 1e-4 || math.Abs(maxY-1.0) > 1e-4 {
		t.Errorf("swatch Y bounds = [%v, %v], want [0, 1]", minY, maxY)
	}
	for i, n := range mesh.Normals {
		l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
		if math.Abs(l-1.0) > 1e-4 {
			t.Fatalf("normal[%d] length = %v, want 1", i, l)
		}
	}
}
