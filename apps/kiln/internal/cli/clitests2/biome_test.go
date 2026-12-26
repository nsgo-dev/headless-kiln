package clitests2

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBiomeCLIAlpineJSONDeterminismAndRender(t *testing.T) {
	dirA := filepath.Join(t.TempDir(), "alpine_a")
	dirB := filepath.Join(t.TempDir(), "alpine_b")

	runBiome := func(outDir string) cliassemble2.BiomeResult {
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run([]string{
			"gen", "kit", "biome",
			"-biome", "alpine",
			"-size", "40",
			"-density", "0.8",
			"-seed", "77",
			"-out-dir", outDir,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitOK {
			t.Fatalf("biome exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc cliassemble2.BiomeResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := runBiome(dirA)
	resB := runBiome(dirB)

	if !resA.OK || resA.Command != "gen" || resA.Generator != "kit/biome" || resA.Summary.Biome != "alpine" {
		t.Fatalf("unexpected result envelope: %+v", resA)
	}
	if !resA.Summary.HasWater || resA.Summary.WaterLevel == nil {
		t.Fatalf("expected water for alpine biome: %+v", resA.Summary)
	}
	if resA.Summary.Counts.Total == 0 || len(resA.Files) < 5 {
		t.Fatalf("expected populated biome assets and instances: counts=%+v files=%d", resA.Summary.Counts, len(resA.Files))
	}

	// Verify biome.scene.yaml parses and validates.
	yamlA, err := os.ReadFile(resA.SceneFile)
	if err != nil {
		t.Fatalf("read scene A: %v", err)
	}
	yamlB, err := os.ReadFile(resB.SceneFile)
	if err != nil {
		t.Fatalf("read scene B: %v", err)
	}
	if !bytes.Equal(yamlA, yamlB) {
		t.Fatalf("biome.scene.yaml is not byte-identical across runs")
	}
	parsed, err := sceneformat.ParseWith(yamlA, sceneformat.ParseOptions{File: resA.SceneFile})
	if err != nil {
		t.Fatalf("parse biome.scene.yaml: %v", err)
	}
	if err := sceneformat.Validate(parsed); err != nil {
		t.Fatalf("validate biome.scene.yaml: %v", err)
	}

	// Verify biome.json matches and is deterministic.
	sumA, err := os.ReadFile(resA.SummaryFile)
	if err != nil {
		t.Fatalf("read biome.json A: %v", err)
	}
	sumB, err := os.ReadFile(resB.SummaryFile)
	if err != nil {
		t.Fatalf("read biome.json B: %v", err)
	}
	if !bytes.Equal(sumA, sumB) {
		t.Fatalf("biome.json is not byte-identical across runs")
	}
	var diskSummary scenebiome.BiomeSummary
	if err := json.Unmarshal(sumA, &diskSummary); err != nil {
		t.Fatalf("unmarshal biome.json: %v", err)
	}
	if diskSummary.Biome != "alpine" || diskSummary.Seed != 77 || diskSummary.Counts.Total != resA.Summary.Counts.Total {
		t.Fatalf("unexpected biome.json summary: %+v", diskSummary)
	}

	// Verify generated terrain.glb is byte-identical.
	terrA, err := os.ReadFile(filepath.Join(dirA, "terrain.glb"))
	if err != nil {
		t.Fatalf("read terrain A: %v", err)
	}
	terrB, err := os.ReadFile(filepath.Join(dirB, "terrain.glb"))
	if err != nil {
		t.Fatalf("read terrain B: %v", err)
	}
	if !bytes.Equal(terrA, terrB) {
		t.Fatalf("terrain.glb is not byte-identical across runs")
	}

	// Verify the generated biome.scene.yaml loads and renders cleanly via kiln render -device cpu.
	pngOut := filepath.Join(dirA, "vista.png")
	var rOut, rErr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"render",
		resA.SceneFile,
		"-o", pngOut,
		"-size", "64x36",
		"-device", "cpu",
		"-json",
	}, bytes.NewReader(nil), &rOut, &rErr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln render on biome.scene.yaml failed (%d): stderr=%s stdout=%s", code, rErr.String(), rOut.String())
	}
	if st, err := os.Stat(pngOut); err != nil || st.Size() == 0 {
		t.Fatalf("expected rendered PNG at %s: err=%v", pngOut, err)
	}
}

func TestBiomeCLIAllSixPresets(t *testing.T) {
	root := t.TempDir()
	for _, preset := range scenebiome.BiomePresets() {
		t.Run(preset, func(t *testing.T) {
			outDir := filepath.Join(root, preset)
			var out, errBuf bytes.Buffer
			code := cliassetgraph.Run([]string{
				"gen", "kit", "biome",
				"-biome", preset,
				"-size", "32",
				"-density", "0.6",
				"-seed", "11",
				"-out-dir", outDir,
			}, bytes.NewReader(nil), &out, &errBuf)
			if code != clicore.ExitOK {
				t.Fatalf("biome %s exited %d: stderr=%s stdout=%s", preset, code, errBuf.String(), out.String())
			}
			if !strings.Contains(out.String(), "composed "+preset+" biome") {
				t.Fatalf("unexpected text output: %s", out.String())
			}
			for _, req := range []string{"biome.scene.yaml", "biome.json", "terrain.glb"} {
				if st, err := os.Stat(filepath.Join(outDir, req)); err != nil || st.Size() == 0 {
					t.Fatalf("missing %s for %s: err=%v", req, preset, err)
				}
			}
		})
	}
}

func TestBiomeCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"gen", "kit", "biome", "-biome", "invalid", "-out-dir", t.TempDir()},
		{"gen", "kit", "biome", "-size", "5", "-out-dir", t.TempDir()},
		{"gen", "kit", "biome", "-density", "0", "-out-dir", t.TempDir()},
		{"gen", "kit", "biome", "extra-arg", "-out-dir", t.TempDir()},
	}
	for _, args := range cases {
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run(append(args, "-json"), bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, errBuf.String())
		}
		var env clicore.JSONResult
		if err := json.Unmarshal(out.Bytes(), &env); err != nil {
			t.Fatalf("args %v: expected JSON failure envelope, got %q: %v", args, out.String(), err)
		}
		if env.OK || env.Command != "gen" || env.Generator != "kit/biome" || env.Error == "" {
			t.Fatalf("args %v: unexpected JSON envelope %+v", args, env)
		}
	}
}
