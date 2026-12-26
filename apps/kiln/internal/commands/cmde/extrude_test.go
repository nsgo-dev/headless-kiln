package cmde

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

func TestExtrudeCLI(t *testing.T) {
	dir := t.TempDir()

	t.Run("preset json output", func(t *testing.T) {
		out := filepath.Join(dir, "star.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"extrude", "-preset", "star", "-depth", "0.2", "-bevel", "0.02", "-o", out, "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		var doc extrudeResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
		}
		if !doc.OK || doc.Command != "extrude" {
			t.Errorf("unexpected result header: ok=%v cmd=%q", doc.OK, doc.Command)
		}
		if doc.Preset != "star" || doc.ContourPoints != 10 || doc.Vertices == 0 || doc.Triangles == 0 {
			t.Errorf("unexpected report: %+v", doc.Extrude2DReport)
		}
		if doc.Bytes <= 0 {
			t.Errorf("expected non-zero GLB bytes, got %d", doc.Bytes)
		}
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatalf("read output glb: %v", err)
		}
		if _, err := gltf.Load(raw, nil); err != nil {
			t.Fatalf("gltf.Load output: %v", err)
		}
	})

	t.Run("custom points and options", func(t *testing.T) {
		out := filepath.Join(dir, "square.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{
			"extrude",
			"-points", "0,0;1,0;1,1;0,1",
			"-depth", "0.5",
			"-bevel", "0",
			"-color", "#d9a441",
			"-metallic", "0.7",
			"-roughness", "0.3",
			"-emissive", "#221100",
			"-o", out,
			"-json",
		}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		var doc extrudeResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v", err)
		}
		if doc.Preset != "custom" || doc.ContourPoints != 4 {
			t.Errorf("unexpected custom report: preset=%q pts=%d", doc.Preset, doc.ContourPoints)
		}
		if math.Abs(doc.Bounds.Size[2]-0.5) > 1e-4 {
			t.Errorf("unexpected Z size: %g, want 0.5", doc.Bounds.Size[2])
		}
	})

	t.Run("axis y hex-tile text output", func(t *testing.T) {
		out := filepath.Join(dir, "hex.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"extrude", "-preset", "hex-tile", "-axis", "y", "-depth", "0.12", "-o", out}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "extruded hex-tile") {
			t.Errorf("unexpected stdout: %s", stdout.String())
		}
	})

	t.Run("usage and validation errors", func(t *testing.T) {
		cases := [][]string{
			{"extrude"}, // missing -o
			{"extrude", "extra.glb", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-o", filepath.Join(dir, "bad.obj")},
			{"extrude", "-preset", "nonexistent", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-points", "0,0;1,0", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-depth", "0", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-bevel", "-0.1", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-scale", "0", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-axis", "x", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-color", "xyz", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-emissive", "xyz", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-metallic", "2.0", "-o", filepath.Join(dir, "a.glb")},
			{"extrude", "-roughness", "-0.5", "-o", filepath.Join(dir, "a.glb")},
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

// writeSprite writes a 6x6 PNG: a ring of opaque pixels around a transparent centre, one colour per row.
func writeSprite(t *testing.T, path string) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 6, 6))
	for y := 1; y < 5; y++ {
		for x := 1; x < 5; x++ {
			if (x == 2 || x == 3) && (y == 2 || y == 3) {
				continue
			}
			img.SetNRGBA(x, y, color.NRGBA{uint8(60 * y), 120, 200, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestExtrudeImageCLI(t *testing.T) {
	dir := t.TempDir()
	sprite := filepath.Join(dir, "ring.png")
	writeSprite(t, sprite)

	for _, tc := range []struct {
		style  string
		args   []string
		filter gltf.FilterMode
	}{
		{"pixel", []string{"-pixel-size", "0.1", "-pivot", "bottom"}, gltf.FilterNearest},
		{"smooth", []string{"-size", "0.6", "-depth", "0.2", "-bevel", "0.02", "-tolerance", "0.5"}, gltf.FilterLinear},
	} {
		t.Run(tc.style, func(t *testing.T) {
			out := filepath.Join(dir, tc.style+".glb")
			var stdout, stderr bytes.Buffer
			args := append([]string{"extrude", "-image", sprite, "-style", tc.style, "-o", out, "-json"}, tc.args...)
			if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
				t.Fatalf("exit %d, stdout=%s stderr=%s", code, stdout.String(), stderr.String())
			}
			var doc extrudeResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
			}
			if !doc.OK || doc.Extrude2DReport != nil || doc.Sprite == nil {
				t.Fatalf("unexpected result: %s", stdout.String())
			}
			r := doc.Sprite
			if r.Style != tc.style || r.Image != "ring.png" || r.Width != 6 || r.OpaquePixels != 12 || r.Triangles == 0 {
				t.Errorf("unexpected report: %+v", r)
			}
			// Both make the 4-pixel-wide ring 0.4 m across; the pixel style is one 0.1 m pixel thick and stands on y = 0.
			if math.Abs(r.Bounds.Size[0]-0.4) > 1e-6 {
				t.Errorf("width %v, want 0.4", r.Bounds.Size[0])
			}
			if tc.style == "pixel" && (math.Abs(r.Bounds.Size[2]-0.1) > 1e-6 || math.Abs(r.Bounds.Min[1]) > 1e-6) {
				t.Errorf("pixel bounds %+v", r.Bounds)
			}
			if tc.style == "smooth" && (r.Holes != 1 || r.Bevel <= 0 || math.Abs(r.Bounds.Size[2]-0.2) > 1e-6) {
				t.Errorf("smooth report %+v", r)
			}
			raw, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			g, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(g.Materials) != 1 || g.Materials[0].AlphaMode != gltf.AlphaMask || g.Materials[0].DoubleSided || len(g.Samplers) != 1 || g.Samplers[0].MagFilter != tc.filter {
				t.Errorf("material %+v, samplers %+v", g.Materials, g.Samplers)
			}
		})
	}

	t.Run("text output", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"extrude", "-image", sprite, "-o", filepath.Join(dir, "t.glb")}, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "extruded ring.png (pixel, 6x6 px, 12 opaque") {
			t.Errorf("unexpected stdout: %s", stdout.String())
		}
	})

	t.Run("usage errors", func(t *testing.T) {
		o := filepath.Join(dir, "a.glb")
		for _, args := range [][]string{
			{"-points", "0,0;1,0;1,1"},
			{"-preset", "star"},
			{"-scale", "2"},
			{"-ground=false"},
			{"-style", "voxel"},
			{"-bevel", "0.01"},
			{"-alpha-cutoff", "0"},
			{"-pixel-size", "-1"},
			{"-pivot", "top"},
			{"-axis", "x"},
		} {
			var stdout, stderr bytes.Buffer
			full := append([]string{"extrude", "-image", sprite, "-o", o}, args...)
			if code := Run(full, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
				t.Errorf("args %v: exit=%d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
			}
		}
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"extrude", "-image", filepath.Join(dir, "missing.png"), "-o", o}, strings.NewReader(""), &stdout, &stderr); code != ExitFailed || !strings.Contains(stderr.String(), "-image: ") {
			t.Errorf("missing image: exit=%d, want %d (stderr=%s)", code, ExitFailed, stderr.String())
		}
	})
}
