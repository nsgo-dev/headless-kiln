package cmdh

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func hmapCLIWriteHeightmapPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewGray16(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint16(math.Round(float64(x) / float64(max(1, w-1)) * 65535.0))
			img.SetGray16(x, y, color.Gray16{Y: v})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create heightmap png: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode heightmap png: %v", err)
	}
}

func hmapCLIWriteAlbedoPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{R: 120, G: 180, B: 90, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create albedo png: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatalf("encode albedo png: %v", err)
	}
}

func TestHeightmapCLI(t *testing.T) {
	dir := t.TempDir()
	hPath := filepath.Join(dir, "ramp.png")
	aPath := filepath.Join(dir, "albedo.png")
	hmapCLIWriteHeightmapPNG(t, hPath, 16, 16)
	hmapCLIWriteAlbedoPNG(t, aPath, 16, 16)

	t.Run("basic json and albedo", func(t *testing.T) {
		out := filepath.Join(dir, "terrain.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"heightmap", hPath,
			"-width", "10",
			"-depth", "10",
			"-height", "4",
			"-resolution", "16",
			"-albedo", aPath,
			"-o", out,
			"-json",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		var doc heightmapResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
		}
		if !doc.OK || doc.Command != "heightmap" {
			t.Errorf("unexpected header: ok=%v cmd=%q", doc.OK, doc.Command)
		}
		if doc.InputWidth != 16 || doc.InputHeight != 16 || doc.Resolution != 16 || !doc.HasAlbedo {
			t.Errorf("unexpected report: %+v", doc.HeightmapMeshReport)
		}
		if math.Abs(doc.MinElevation-0) > 1e-4 || math.Abs(doc.MaxElevation-4) > 1e-4 {
			t.Errorf("unexpected elevation range: [%v, %v]", doc.MinElevation, doc.MaxElevation)
		}
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read output glb: %v", err)
		}
		gdoc, err := gltf.Load(raw, nil)
		if err != nil {
			t.Fatalf("gltf.Load: %v", err)
		}
		if len(gdoc.Images) != 1 {
			t.Errorf("expected 1 embedded albedo image, got %d", len(gdoc.Images))
		}
	})

	t.Run("skirt mode json", func(t *testing.T) {
		out := filepath.Join(dir, "skirt.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"heightmap", hPath,
			"-width", "10",
			"-depth", "10",
			"-height", "4",
			"-resolution", "8",
			"-skirt", "1.0",
			"-o", out,
			"-json",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		var doc heightmapResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		if math.Abs(doc.Bounds.Min[1]-(-1.0)) > 1e-4 {
			t.Errorf("skirt minY = %v, want -1.0", doc.Bounds.Min[1])
		}
		if doc.Triangles != 8*8*2+8*8 {
			t.Errorf("skirt triangles = %d, want %d", doc.Triangles, 8*8*2+8*8)
		}
	})

	t.Run("solid-base mode and text output", func(t *testing.T) {
		out := filepath.Join(dir, "slab.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"heightmap", hPath,
			"-width", "10",
			"-depth", "10",
			"-height", "4",
			"-resolution", "8",
			"-smooth", "1",
			"-solid-base", "0.5",
			"-invert",
			"-color", "#7a8b6c",
			"-roughness", "0.9",
			"-o", out,
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "heightmap 16x16 -> 8x8 grid") {
			t.Errorf("unexpected stdout: %s", stdout.String())
		}
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read slab.glb: %v", err)
		}
		if _, err := gltf.Load(raw, nil); err != nil {
			t.Fatalf("gltf.Load slab: %v", err)
		}
	})

	t.Run("invalid flag and usage errors", func(t *testing.T) {
		out := filepath.Join(dir, "err.glb")
		cases := [][]string{
			{"heightmap", "-o", out},                                             // missing input
			{"heightmap", hPath, "extra.png", "-o", out},                         // extra positional arg
			{"heightmap", hPath},                                                 // missing -o
			{"heightmap", hPath, "-o", filepath.Join(dir, "bad.obj")},            // non-.glb output
			{"heightmap", hPath, "-width", "0", "-o", out},                       // width <= 0
			{"heightmap", hPath, "-depth", "-1", "-o", out},                      // depth <= 0
			{"heightmap", hPath, "-height", "0", "-o", out},                      // height <= 0
			{"heightmap", hPath, "-skirt", "-0.5", "-o", out},                    // skirt < 0
			{"heightmap", hPath, "-solid-base", "-0.5", "-o", out},               // solid-base < 0
			{"heightmap", hPath, "-skirt", "1", "-solid-base", "0.5", "-o", out}, // mutually exclusive
			{"heightmap", hPath, "-roughness", "1.5", "-o", out},                 // roughness > 1
			{"heightmap", hPath, "-color", "nothex", "-o", out},                  // invalid color
		}
		for _, args := range cases {
			var stdout, stderr bytes.Buffer
			code := Run(args, strings.NewReader(""), &stdout, &stderr)
			if code != ExitUsage {
				t.Errorf("args %v: exit=%d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
			}
		}
	})
}
