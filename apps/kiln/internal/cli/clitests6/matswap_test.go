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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMatSwapCLIList(t *testing.T) {
	dir := t.TempDir()
	inPath := clitest2.WriteMultiSlotTestGLB(t, dir)

	var out, errOut bytes.Buffer
	code := cliassetgraph.Run([]string{"matswap", inPath, "-list"}, nil, &out, &errOut)
	if code != clicore.ExitOK {
		t.Fatalf("matswap -list exit=%d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "Armor") || !strings.Contains(out.String(), "Visor") {
		t.Errorf("expected Armor and Visor in list output, got:\n%s", out.String())
	}

	// JSON mode
	out.Reset()
	errOut.Reset()
	code = cliassetgraph.Run([]string{"matswap", inPath, "-list", "-json"}, nil, &out, &errOut)
	if code != clicore.ExitOK {
		t.Fatalf("matswap -list -json exit=%d stderr=%s", code, errOut.String())
	}
	var doc clipose.MatswapResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\nraw: %s", err, out.String())
	}
	if !doc.OK || doc.Command != "matswap" || doc.Operation != "list" || doc.MaterialsTotal != 2 || len(doc.Slots) != 2 {
		t.Fatalf("unexpected list json doc: %+v", doc)
	}
}

func TestMatSwapCLIPresetAndColor(t *testing.T) {
	dir := t.TempDir()
	inPath := clitest2.WriteMultiSlotTestGLB(t, dir)
	outPreset := filepath.Join(dir, "holo.glb")

	var out, errOut bytes.Buffer
	code := cliassetgraph.Run([]string{"matswap", inPath, "-preset", "hologram", "-o", outPreset, "-json"}, nil, &out, &errOut)
	if code != clicore.ExitOK {
		t.Fatalf("matswap -preset hologram exit=%d stderr=%s", code, errOut.String())
	}
	var doc clipose.MatswapResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if !doc.OK || doc.Operation != "swap" || doc.Preset != "hologram" || doc.MaterialsModified != 2 {
		t.Fatalf("unexpected swap json doc: %+v", doc)
	}
	raw, err := os.ReadFile(outPreset)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	loaded, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(loaded.Materials) != 2 || loaded.Materials[0].AlphaMode != "BLEND" || !loaded.Materials[0].DoubleSided {
		t.Errorf("loaded hologram material mismatch: %+v", loaded.Materials[0])
	}

	// Direct color + metallic override on a single slot.
	outColor := filepath.Join(dir, "visor_red.glb")
	out.Reset()
	errOut.Reset()
	code = cliassetgraph.Run([]string{
		"matswap", inPath,
		"-slot", "Visor",
		"-color", "#ff2200",
		"-metallic", "0.85",
		"-roughness", "0.15",
		"-emissive", "#ff4400",
		"-emissive-strength", "1.5",
		"-alpha-mode", "opaque",
		"-double-sided", "true",
		"-o", outColor,
	}, nil, &out, &errOut)
	if code != clicore.ExitOK {
		t.Fatalf("matswap -color exit=%d stderr=%s", code, errOut.String())
	}
	if !strings.Contains(out.String(), "modified 1/2 materials") {
		t.Errorf("expected summary to report 1/2 modified, got:\n%s", out.String())
	}
	rawColor, err := os.ReadFile(outColor)
	if err != nil {
		t.Fatalf("read color output: %v", err)
	}
	loadedColor, err := gltf.Load(rawColor, nil)
	if err != nil {
		t.Fatalf("gltf.Load color output: %v", err)
	}
	if loadedColor.Materials[0].DoubleSided {
		t.Errorf("Armor slot should not have been modified")
	}
	if !loadedColor.Materials[1].DoubleSided || math.Abs(float64(loadedColor.Materials[1].MetallicFactor)-0.85) > 1e-4 {
		t.Errorf("Visor slot overrides not applied")
	}
}

func TestMatSwapCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := clitest2.WriteMultiSlotTestGLB(t, dir)
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no args", []string{"matswap"}, clicore.ExitUsage},
		{"missing -o", []string{"matswap", inPath, "-preset", "gold"}, clicore.ExitUsage},
		{"non-glb -o", []string{"matswap", inPath, "-preset", "gold", "-o", filepath.Join(dir, "out.obj")}, clicore.ExitUsage},
		{"no overrides", []string{"matswap", inPath, "-o", outPath}, clicore.ExitUsage},
		{"bad preset", []string{"matswap", inPath, "-preset", "plasma", "-o", outPath}, clicore.ExitUsage},
		{"bad metallic", []string{"matswap", inPath, "-metallic", "1.5", "-o", outPath}, clicore.ExitUsage},
		{"bad roughness", []string{"matswap", inPath, "-roughness", "-0.1", "-o", outPath}, clicore.ExitUsage},
		{"bad alpha", []string{"matswap", inPath, "-alpha", "2.0", "-o", outPath}, clicore.ExitUsage},
		{"bad alpha-mode", []string{"matswap", inPath, "-alpha-mode", "translucent", "-o", outPath}, clicore.ExitUsage},
		{"bad double-sided", []string{"matswap", inPath, "-double-sided", "yes", "-o", outPath}, clicore.ExitUsage},
		{"list with -o", []string{"matswap", inPath, "-list", "-o", outPath}, clicore.ExitUsage},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &out, &errOut)
			if code != tc.want {
				t.Errorf("%s: exit=%d, want %d (stderr=%s)", tc.name, code, tc.want, errOut.String())
			}
		})
	}
}

// TestMatSwapCLIRenameAndAlphaCutoff covers the flags that came from the former kiln meshmatassign: -rename, -alpha-cutoff and -create, which leaves a GLB with materials as it is.
func TestMatSwapCLIRenameAndAlphaCutoff(t *testing.T) {
	dir := t.TempDir()
	inPath := clitest2.WriteMultiSlotTestGLB(t, dir)
	outPath := filepath.Join(dir, "glass.glb")

	var out, errOut bytes.Buffer
	code := cliassetgraph.Run([]string{"matswap", inPath, "-slot", "Visor", "-rename", "Glass", "-alpha-mode", "mask", "-alpha-cutoff", "0.25", "-create", "-o", outPath, "-json"}, nil, &out, &errOut)
	if code != clicore.ExitOK {
		t.Fatalf("matswap -rename -alpha-cutoff exit=%d stderr=%s", code, errOut.String())
	}
	var doc clipose.MatswapResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v", err)
	}
	if doc.MaterialsModified != 1 || doc.MaterialsCreated != 0 {
		t.Fatalf("modified %d, created %d, want 1 and none", doc.MaterialsModified, doc.MaterialsCreated)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	gd, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range gd.Materials {
		names = append(names, m.Name)
		if m.Name == "Glass" && math.Abs(float64(m.AlphaCutoff)-0.25) > 1e-6 {
			t.Errorf("Glass alphaCutoff = %v, want 0.25", m.AlphaCutoff)
		}
	}
	if strings.Join(names, ",") != "Armor,Glass" {
		t.Fatalf("material names = %v, want Armor and Glass", names)
	}

	for _, args := range [][]string{
		{"matswap", inPath, "-list", "-create"},
		{"matswap", inPath, "-alpha-cutoff", "1.5", "-o", outPath},
	} {
		out.Reset()
		errOut.Reset()
		if code := cliassetgraph.Run(args, nil, &out, &errOut); code != clicore.ExitUsage {
			t.Errorf("%v exit=%d, want usage; stderr=%s", args, code, errOut.String())
		}
	}
}
