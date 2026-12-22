package clitests6

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
)

func TestMatLibListTextAndJSON(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"matlib", "-list"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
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
	code = cliassetgraph.Run([]string{"matlib", "-list", "-category", "metals", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("matlib -list -category metals -json failed (%d): %s", code, stderr.String())
	}
	var doc climatops.MatlibListResult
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

// TestMatSwapLibrarySlotAndOverrides applies calibrated library materials, which matlib -apply used to, with matswap -library.
func TestMatSwapLibrarySlotAndOverrides(t *testing.T) {
	dir := t.TempDir()
	inPath := clitest2.WriteMultiSlotTestGLB(t, dir)
	outPath := filepath.Join(dir, "helmet-gold.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"matswap", "-library", "gold",
		"-slot", "Armor",
		"-tint", "#FFCC88",
		"-roughness-delta", "0.10",
		"-o", outPath,
		"-json",
		inPath,
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("matswap -library failed (%d): %s\n%s", code, stderr.String(), stdout.String())
	}
	var doc clipose.MatswapResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal swap JSON: %v", err)
	}
	if !doc.OK || doc.Library != "gold" || doc.MaterialsTotal != 2 || doc.MaterialsModified != 1 {
		t.Fatalf("unexpected swap result: %+v", doc)
	}

	sc, ds, err := climesh.LoadMeshInput(outPath)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("reload swapped GLB: err=%v ds=%v", err, ds)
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

	// clear-glass writes transmission, which the file must list as used; skin tags its character shading role.
	for _, tc := range []struct{ library, want string }{
		{"clear-glass", `"KHR_materials_transmission"`},
		{"lava-glow", `"KHR_materials_emissive_strength"`},
		{"skin", `"kiln_shading":"skin"`},
	} {
		out := filepath.Join(dir, tc.library+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := cliassetgraph.Run([]string{"matswap", "-library", tc.library, "-o", out, inPath}, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("matswap -library %s failed (%d): %s", tc.library, code, stderr.String())
		}
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(raw, []byte(tc.want)) {
			t.Errorf("matswap -library %s output lacks %s", tc.library, tc.want)
		}
	}
	if code := cliassetgraph.Run([]string{"matswap", "-roughness-delta", "0.1", "-o", outPath, inPath}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("-roughness-delta without -library: exit %d, want %d", code, clicore.ExitUsage)
	}
}

func TestMatLibSwatchValidAndDeterministic(t *testing.T) {
	dir := t.TempDir()
	out1 := filepath.Join(dir, "glass1.glb")
	out2 := filepath.Join(dir, "glass2.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"matlib", "-swatch", "clear-glass", "-o", out1, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("matlib -swatch (1) failed (%d): %s", code, stderr.String())
	}
	var doc climatops.MatlibSwatchResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal swatch JSON: %v", err)
	}
	if !doc.OK || doc.Operation != "swatch" || doc.Preset != "clear-glass" || doc.Triangles == 0 || doc.Bytes == 0 {
		t.Fatalf("unexpected swatch result: %+v", doc)
	}

	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"matlib", "-swatch", "clear-glass", "-o", out2}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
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

	sc, _, err := climesh.LoadMeshInput(out1)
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
		code := cliassetgraph.Run(args, nil, &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
