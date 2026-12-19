package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/lod/scenelod"
)

func writeMultiSlotTestGLB(t *testing.T, dir string) string {
	t.Helper()

	makeTri := func(z float32) render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: -0.5, Y: 0, Z: z},
				{X: 0.5, Y: 0, Z: z},
				{X: 0, Y: 1, Z: z},
			},
			Normals: []math3d.Vec3{
				{Z: 1},
				{Z: 1},
				{Z: 1},
			},
			UVs: []math3d.Vec2{
				{X: 0, Y: 0},
				{X: 1, Y: 0},
				{X: 0.5, Y: 1},
			},
			Indices: []uint32{0, 1, 2},
		}
	}

	n0 := scene3d.NewNode("body")
	n1 := scene3d.NewNode("visor")
	built := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{Objects: map[string]*scene3d.Node{"body": n0, "visor": n1}},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "body",
				Node:   n0,
				Parts: []scenemodel.Part{
					{
						Mesh:       makeTri(0),
						MeshID:     1,
						MaterialID: 1,
						Material: scenemodel.Material{
							Name:      "Armor",
							BaseColor: math3d.Vec4{X: 0.2, Y: 0.25, Z: 0.3, W: 1},
							Metallic:  0.1,
							Roughness: 0.7,
							IOR:       1.5,
							AlphaMode: render3d.AlphaOpaque,
						},
					},
				},
			},
			{
				Object: "visor",
				Node:   n1,
				Parts: []scenemodel.Part{
					{
						Mesh:       makeTri(0.25),
						MeshID:     2,
						MaterialID: 2,
						Material: scenemodel.Material{
							Name:      "Visor",
							BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
							Metallic:  0.0,
							Roughness: 0.5,
							IOR:       1.5,
							AlphaMode: render3d.AlphaOpaque,
						},
					},
				},
			},
		},
		Meshes:    2,
		Materials: 2,
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB fixture: %v", err)
	}
	p := filepath.Join(dir, "helmet.glb")
	if err := os.WriteFile(p, glbBytes, 0o644); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return p
}

func TestMatLibListTextAndJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Run([]string{"matlib", "-list"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("matlib -list failed (%d): %s", code, stderr.String())
	}
	text := stdout.String()
	for _, want := range []string{"[metals]", "[natural]", "[scifi]", "gold", "oak-wood", "clear-glass", "lava-glow"} {
		if !strings.Contains(text, want) {
			t.Errorf("matlib -list text missing %q", want)
		}
	}

	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"matlib", "-list", "-category", "metals", "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("matlib -list -category metals -json failed (%d): %s", code, stderr.String())
	}
	var doc matlibListResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal list JSON: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "matlib" || doc.Operation != "list" || doc.Category != "metals" {
		t.Fatalf("unexpected list envelope: %+v", doc)
	}
	if doc.Count != len(doc.Presets) || doc.Count == 0 {
		t.Fatalf("unexpected metals count: %d", doc.Count)
	}
	for _, p := range doc.Presets {
		if p.Category != "metals" || p.Metallic < 0.85 {
			t.Errorf("non-metal preset in metals list: %+v", p)
		}
	}
}

func TestMatLibApplySlotAndOverrides(t *testing.T) {
	dir := t.TempDir()
	inPath := writeMultiSlotTestGLB(t, dir)
	outPath := filepath.Join(dir, "helmet-gold.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"matlib", "-apply", "gold",
		"-slot", "Armor",
		"-tint", "#FFCC88",
		"-roughness-delta", "0.10",
		"-o", outPath,
		"-json",
		inPath,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("matlib -apply failed (%d): %s\n%s", code, stderr.String(), stdout.String())
	}
	var doc matlibApplyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal apply JSON: %v", err)
	}
	if !doc.OK || doc.Preset != "gold" || doc.TotalSlots != 2 || len(doc.MatchedSlots) != 1 || doc.MatchedSlots[0] != "Armor" {
		t.Fatalf("unexpected apply result: %+v", doc)
	}

	sc, ds, err := loadMeshInput(outPath)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("reload applied GLB: err=%v ds=%v", err, ds)
	}
	list := scenelod.ListMaterials(sc.Built)
	if len(list.Slots) != 2 {
		t.Fatalf("expected 2 slots in output GLB, got %d", len(list.Slots))
	}

	byName := map[string]scenelod.MaterialSlotInfo{}
	for _, s := range list.Slots {
		byName[s.Name] = s
	}
	armor := byName["Armor"]
	visor := byName["Visor"]
	if armor.Metallic != 1.0 || math.Abs(float64(armor.Roughness)-0.28) > 0.01 {
		t.Errorf("Armor slot not updated properly: metallic=%v roughness=%v", armor.Metallic, armor.Roughness)
	}
	if visor.Metallic != 0.0 || math.Abs(float64(visor.Roughness)-0.5) > 0.01 {
		t.Errorf("Visor slot should be untouched: metallic=%v roughness=%v", visor.Metallic, visor.Roughness)
	}
}

func TestMatLibSwatchValidAndDeterministic(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "glass1.glb")
	out2 := filepath.Join(dir, "glass2.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{"matlib", "-swatch", "clear-glass", "-o", out1, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("matlib -swatch (1) failed (%d): %s", code, stderr.String())
	}
	var doc matlibSwatchResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal swatch JSON: %v", err)
	}
	if !doc.OK || doc.Operation != "swatch" || doc.Preset != "clear-glass" || doc.Triangles == 0 || doc.Bytes == 0 {
		t.Fatalf("unexpected swatch result: %+v", doc)
	}

	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"matlib", "-swatch", "clear-glass", "-o", out2}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("matlib -swatch (2) failed (%d): %s", code, stderr.String())
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("swatch GLB not deterministic across CLI runs")
	}

	sc, _, err := loadMeshInput(out1)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("reload swatch GLB: %v", err)
	}
	list := scenelod.ListMaterials(sc.Built)
	if len(list.Slots) != 1 || list.Slots[0].AlphaMode != "blend" {
		t.Fatalf("unexpected swatch material slots: %+v", list.Slots)
	}
}

func TestMatLibUsageErrors(t *testing.T) {
	cases := [][]string{
		{"matlib"},
		{"matlib", "-list", "-swatch", "gold"},
		{"matlib", "-list", "-category", "bogus"},
		{"matlib", "-swatch", "nonexistent", "-json"},
		{"matlib", "-apply", "gold"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
