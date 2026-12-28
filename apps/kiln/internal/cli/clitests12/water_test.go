package clitests12

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
)

func TestWaterCLIMeshAndMapsExport(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "ocean.glb")
	normalPath := filepath.Join(dir, "normal.png")
	causticsPath := filepath.Join(dir, "caustics.png")
	flowPath := filepath.Join(dir, "flow.png")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"gen", "mesh", "water",
		"-preset", "choppy",
		"-seed", "42",
		"-time", "1.25",
		"-amplitude", "1.4",
		"-choppiness", "1.3",
		"-size", "64x48",
		"-resolution", "32",
		"-tex-size", "64",
		"-flow-mode", "vortex",
		"-o", glbPath,
		"-normal-out", normalPath,
		"-caustics-out", causticsPath,
		"-flowmap-out", flowPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln gen mesh water exited %d; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clitexpack.WaterResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Generator != "mesh/water" {
		t.Fatalf("unexpected envelope: ok=%v cmd=%q", doc.OK, doc.Command)
	}
	if doc.Bytes <= 0 || doc.Meshes != 1 || doc.Materials != 1 {
		t.Fatalf("unexpected export report: bytes=%d meshes=%d materials=%d", doc.Bytes, doc.Meshes, doc.Materials)
	}
	if doc.Stats == nil || doc.Stats.Preset != "choppy" || doc.Stats.ResX != 32 || doc.Stats.ResZ != 32 || !doc.Stats.HasTangents || doc.Stats.HasVertexColors || doc.Stats.MaskAttribute != sceneterraingen.WaveMaskAttribute {
		t.Fatalf("unexpected mesh stats: %+v", doc.Stats)
	}
	if doc.TexSize != 64 || doc.FlowMode != "vortex" {
		t.Fatalf("unexpected map metadata: texSize=%d flowMode=%q", doc.TexSize, doc.FlowMode)
	}

	glbData, err := os.ReadFile(glbPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	if len(glbData) < 12 || string(glbData[:4]) != "glTF" {
		t.Fatalf("output is not a valid GLB file")
	}
	if !bytes.Contains(glbData, []byte(`"`+sceneterraingen.WaveMaskAttribute+`"`)) || bytes.Contains(glbData, []byte(`"COLOR_0"`)) {
		t.Fatalf("water GLB must carry %s and no COLOR_0", sceneterraingen.WaveMaskAttribute)
	}

	for _, p := range []string{normalPath, causticsPath, flowPath} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s bounds = %v, want 64x64", p, img.Bounds())
		}
	}
}

func TestWaterCLIMapsOnly(t *testing.T) {
	dir := t.TempDir()
	normalPath := filepath.Join(dir, "n.png")
	flowPath := filepath.Join(dir, "f.png")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"gen", "mesh", "water",
		"-preset", "stylized",
		"-tex-size", "32",
		"-flow-mode", "river",
		"-normal-out", normalPath,
		"-flowmap-out", flowPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln gen mesh water maps-only exited %d; stderr=%s", code, stderr.String())
	}
	var doc clitexpack.WaterResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if !doc.OK || doc.File != "" || doc.Stats != nil || doc.TexSize != 32 || doc.FlowMode != "river" {
		t.Fatalf("unexpected maps-only result: %+v", doc)
	}
}

func TestWaterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "w.glb")

	cases := []struct {
		name string
		args []string
		want int
		sub  string
	}{
		{"no outputs", []string{"gen", "mesh", "water"}, clicore.ExitUsage, "at least one output"},
		{"bad -o ext", []string{"gen", "mesh", "water", "-o", filepath.Join(dir, "w.obj")}, clicore.ExitUsage, ".glb"},
		{"bad normal ext", []string{"gen", "mesh", "water", "-normal-out", "n.jpg"}, clicore.ExitUsage, ".png"},
		{"bad caustics ext", []string{"gen", "mesh", "water", "-caustics-out", "c.bmp"}, clicore.ExitUsage, ".png"},
		{"bad flowmap ext", []string{"gen", "mesh", "water", "-flowmap-out", "f.tga"}, clicore.ExitUsage, ".png"},
		{"bad res", []string{"gen", "mesh", "water", "-o", glbPath, "-resolution", "abc"}, clicore.ExitUsage, "-resolution"},
		{"bad size", []string{"gen", "mesh", "water", "-o", glbPath, "-size", "64xabc"}, clicore.ExitUsage, "-size"},
		{"positional arg", []string{"gen", "mesh", "water", "-o", glbPath, "extra"}, clicore.ExitUsage, "positional"},
		{"unknown preset", []string{"gen", "mesh", "water", "-o", glbPath, "-preset", "lava"}, clicore.ExitUsage, "-preset must be calm"},
		{"unknown flow mode", []string{"gen", "mesh", "water", "-flowmap-out", filepath.Join(dir, "f.png"), "-flow-mode", "spin"}, clicore.ExitUsage, "-flow-mode must be river"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr)
			if code != tc.want {
				t.Fatalf("exit = %d, want %d (stderr=%q)", code, tc.want, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.sub) {
				t.Fatalf("stderr %q does not contain %q", stderr.String(), tc.sub)
			}
		})
	}
}
