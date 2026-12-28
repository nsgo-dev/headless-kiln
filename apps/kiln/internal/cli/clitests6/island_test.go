package clitests6

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestIslandCLIJSONAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	outA := filepath.Join(dir, "island_a.glb")
	outB := filepath.Join(dir, "island_b.glb")

	runIsland := func(outPath string) climatops.IslandResult {
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run([]string{
			"gen", "kit", "island",
			"-type", "tropical",
			"-radius", "35",
			"-height", "12",
			"-resolution", "32",
			"-islets", "2",
			"-seed", "42",
			"-o", outPath,
			"-json",
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitOK {
			t.Fatalf("island exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
		}
		var doc climatops.IslandResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
		return doc
	}

	resA := runIsland(outA)
	resB := runIsland(outB)

	if !resA.OK || resA.Command != "gen" || resA.Generator != "kit/island" || resA.Type != "tropical" {
		t.Fatalf("unexpected result envelope: %+v", resA)
	}
	if resA.Vertices <= 0 || resA.Triangles <= 0 || resA.Materials < 2 {
		t.Fatalf("unexpected mesh stats: %+v", resA)
	}
	if resA.PeakHeight <= 0 || resA.Radius != 35 || resA.Islets != 2 || resA.Seed != 42 || resA.Output != outA {
		t.Fatalf("unexpected island stats: %+v", resA)
	}
	if resA.PropCount != 0 {
		t.Fatalf("prop_count = %d without -scene, though the .glb holds no props", resA.PropCount)
	}
	if resB.Vertices != resA.Vertices || resB.Triangles != resA.Triangles || resB.PeakHeight != resA.PeakHeight || resB.PropCount != resA.PropCount {
		t.Fatalf("stats mismatch across deterministic runs: %+v vs %+v", resA, resB)
	}

	glbA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read %s: %v", outA, err)
	}
	glbB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read %s: %v", outB, err)
	}
	if len(glbA) == 0 {
		t.Fatalf("empty GLB output")
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("island GLB is not byte-identical across runs")
	}
}

func TestIslandCLISceneBundleAndRender(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "volcanic.glb")
	scenePath := filepath.Join(dir, "volcanic.scene.yaml")

	var out, errBuf bytes.Buffer
	code := cliassetgraph.Run([]string{
		"gen", "kit", "island",
		"-type", "volcanic",
		"-radius", "36",
		"-height", "14",
		"-resolution", "32",
		"-islets", "1",
		"-foliage", "0.4",
		"-seed", "9",
		"-o", glbPath,
		"-scene", scenePath,
		"-json",
	}, bytes.NewReader(nil), &out, &errBuf)
	if code != clicore.ExitOK {
		t.Fatalf("island -scene exited %d: stderr=%s stdout=%s", code, errBuf.String(), out.String())
	}

	var doc climatops.IslandResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	if doc.PropCount <= 0 {
		t.Fatalf("expected prop_count > 0, got %d", doc.PropCount)
	}
	if doc.Scene != scenePath || len(doc.PropAssets) == 0 {
		t.Fatalf("expected scene and prop assets, got scene=%q props=%v", doc.Scene, doc.PropAssets)
	}

	yamlBytes, err := os.ReadFile(scenePath)
	if err != nil {
		t.Fatalf("read scene: %v", err)
	}
	parsed, err := sceneformat.ParseWith(yamlBytes, sceneformat.ParseOptions{File: scenePath})
	if err != nil {
		t.Fatalf("ParseWith scene: %v", err)
	}
	if err := sceneformat.Validate(parsed); err != nil {
		t.Fatalf("Validate scene: %v", err)
	}

	// Render the generated island scene via kiln render -device cpu.
	pngOut := filepath.Join(dir, "island.png")
	var rOut, rErr bytes.Buffer
	rCode := cliassetgraph.Run([]string{
		"render",
		scenePath,
		"-o", pngOut,
		"-size", "64x36",
		"-device", "cpu",
		"-json",
	}, bytes.NewReader(nil), &rOut, &rErr)
	if rCode != clicore.ExitOK {
		t.Fatalf("kiln render on island scene failed (%d): stderr=%s stdout=%s", rCode, rErr.String(), rOut.String())
	}
	if st, err := os.Stat(pngOut); err != nil || st.Size() == 0 {
		t.Fatalf("expected rendered PNG at %s: err=%v", pngOut, err)
	}
}

func TestIslandCLIAllPresets(t *testing.T) {
	dir := t.TempDir()
	for _, preset := range scenebiome.IslandPresets() {
		t.Run(preset, func(t *testing.T) {
			outPath := filepath.Join(dir, preset+".glb")
			var out, errBuf bytes.Buffer
			code := cliassetgraph.Run([]string{
				"gen", "kit", "island",
				"-type", preset,
				"-resolution", "24",
				"-o", outPath,
			}, bytes.NewReader(nil), &out, &errBuf)
			if code != clicore.ExitOK {
				t.Fatalf("island %s exited %d: stderr=%s stdout=%s", preset, code, errBuf.String(), out.String())
			}
			if !strings.Contains(out.String(), "generated "+preset+" island") {
				t.Fatalf("unexpected text output: %s", out.String())
			}
			if st, err := os.Stat(outPath); err != nil || st.Size() == 0 {
				t.Fatalf("missing GLB for %s: err=%v", preset, err)
			}
		})
	}
}

func TestIslandCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	validOut := filepath.Join(dir, "out.glb")
	cases := [][]string{
		{"gen", "kit", "island"},
		{"gen", "kit", "island", "-o", filepath.Join(dir, "bad.obj")},
		{"gen", "kit", "island", "-o", validOut, "-type", "atlantis"},
		{"gen", "kit", "island", "-o", validOut, "-radius", "2"},
		{"gen", "kit", "island", "-o", validOut, "-height", "0"},
		{"gen", "kit", "island", "-o", validOut, "-islets", "-1"},
		{"gen", "kit", "island", "-o", validOut, "-foliage", "1.5"},
		{"gen", "kit", "island", "-o", validOut, "-foliage", "0.5"},
		{"gen", "kit", "island", "-o", validOut, "-scene", filepath.Join(dir, "bad.txt")},
		{"gen", "kit", "island", "-o", validOut, "extra-arg"},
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
		if env.OK || env.Command != "gen" || env.Generator != "kit/island" || env.Error == "" {
			t.Fatalf("args %v: unexpected JSON envelope %+v", args, env)
		}
	}
}

func TestIslandCLIScenesInOneFolderKeepTheirProps(t *testing.T) {
	dir := t.TempDir()
	generate := func(name, preset string) []string {
		var out, errBuf bytes.Buffer
		code := cliassetgraph.Run([]string{
			"gen", "kit", "island", "-type", preset, "-resolution", "24", "-json",
			"-o", filepath.Join(dir, name+".glb"), "-scene", filepath.Join(dir, name+".scene.yaml"),
		}, bytes.NewReader(nil), &out, &errBuf)
		if code != clicore.ExitOK {
			t.Fatalf("island %s exited %d: %s", preset, code, errBuf.String())
		}
		var doc climatops.IslandResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		return doc.PropAssets
	}

	props := generate("a", "tropical")
	before := map[string][]byte{}
	for _, p := range props {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		before[p] = b
		if !strings.HasPrefix(filepath.Base(p), "a_") {
			t.Errorf("prop file %s of a.scene.yaml does not start with a_", filepath.Base(p))
		}
	}
	scene, err := os.ReadFile(filepath.Join(dir, "a.scene.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(scene, []byte("a_tree_0.glb")) {
		t.Error("a.scene.yaml does not use a_tree_0.glb")
	}

	generate("b", "nordic")
	for p, want := range before {
		if got, err := os.ReadFile(p); err != nil || !bytes.Equal(got, want) {
			t.Errorf("a second island changed %s of the first (%v)", filepath.Base(p), err)
		}
	}
}
