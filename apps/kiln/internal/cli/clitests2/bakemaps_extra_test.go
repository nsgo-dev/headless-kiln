package clitests2

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func TestBakemapsCyclesFlagsAnd16BitPNG(t *testing.T) {
	dir := t.TempDir()
	cadPath := filepath.Join(dir, "panel.cad.yaml")
	if err := os.WriteFile(cadPath, []byte(clitest1.InternalTestBakeCADYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "baked16.glb")
	mapsDir := filepath.Join(dir, "maps16")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"bakemaps", cadPath,
		"-o", out,
		"-target-tris", "300",
		"-size", "64",
		"-maps", "thickness,bent-normal,position,id,cavity,curvature,height",
		"-id-mode", "island",
		"-maps-dir", mapsDir,
		"-ao-samples", "8",
		"-thickness-distance", "0.5",
		"-match-by-name",
		"-margin", "6",
		"-bit-depth", "16",
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln bakemaps 16-bit failed (exit %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clibakemaps.BakemapsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK {
		t.Fatalf("expected ok=true, got %+v", doc)
	}
	if doc.BitDepth != 16 || doc.Margin != 6 || doc.IDMode != "island" {
		t.Fatalf("expected bitDepth=16 margin=6 idMode=island, got bitDepth=%d margin=%d idMode=%q", doc.BitDepth, doc.Margin, doc.IDMode)
	}
	if len(doc.MapFiles) != 7 {
		t.Fatalf("expected 7 map files, got %v", doc.MapFiles)
	}
	for name, p := range doc.MapFiles {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", name, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", name, err)
		}
		switch img.(type) {
		case *image.NRGBA64, *image.RGBA64:
		default:
			t.Fatalf("map %s decoded as %T, want 16-bit *image.NRGBA64 or *image.RGBA64 for -bit-depth 16", name, img)
		}
	}

	// Usage validation for invalid -margin, -bit-depth, and -thickness-distance.
	for _, bad := range [][]string{
		{"bakemaps", "-margin", "-1", cadPath, "-json"},
		{"bakemaps", "-margin", "65", cadPath, "-json"},
		{"bakemaps", "-bit-depth", "12", cadPath, "-json"},
		{"bakemaps", "-thickness-distance", "-0.1", cadPath, "-json"},
		{"bakemaps", "-maps", "normal,bogus", cadPath, "-json"},
		{"bakemaps", "-maps", "id", "-id-mode", "uv", cadPath, "-json"},
		{"bakemaps", "-maps", "normal", "-id-mode", "part", cadPath, "-json"},
	} {
		stdout.Reset()
		stderr.Reset()
		if c := cliassetgraph.Run(bad, nil, &stdout, &stderr); c != clicore.ExitUsage {
			t.Errorf("args %v: got exit %d, want ExitUsage (%d)", bad, c, clicore.ExitUsage)
		}
	}
}

func TestBakemapsNormalFormatDirectX(t *testing.T) {
	dir := t.TempDir()
	cadPath := filepath.Join(dir, "panel.cad.yaml")
	if err := os.WriteFile(cadPath, []byte(clitest1.InternalTestBakeCADYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	bake := func(format, bitDepth string) (clibakemaps.BakemapsResult, []byte) {
		t.Helper()
		out := filepath.Join(dir, format+bitDepth+".glb")
		args := []string{"bakemaps", cadPath, "-o", out, "-target-tris", "300", "-size", "64", "-maps", "normal,bent-normal,ao", "-ao-samples", "4", "-bit-depth", bitDepth, "-maps-dir", filepath.Join(dir, format+bitDepth), "-json"}
		if format != "" {
			args = append(args, "-normal-format", format)
		}
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("bakemaps -normal-format %q failed (exit %d): %s %s", format, code, stderr.String(), stdout.String())
		}
		var doc clibakemaps.BakemapsResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		glb, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return doc, glb
	}
	decode := func(p string) image.Image {
		t.Helper()
		f, err := os.Open(p)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		img, err := png.Decode(f)
		if err != nil {
			t.Fatal(err)
		}
		return img
	}

	for _, depth := range []string{"8", "16"} {
		gl, glGLB := bake("", depth)
		dx, dxGLB := bake("directx", depth)
		if len(gl.DirectXMaps) != 0 {
			t.Fatalf("default bake reported DirectX maps %v", gl.DirectXMaps)
		}
		if len(dx.DirectXMaps) != 2 || dx.DirectXMaps[0] != "normal" || dx.DirectXMaps[1] != "bent-normal" {
			t.Fatalf("directxMaps = %v, want [normal bent-normal]", dx.DirectXMaps)
		}
		if !bytes.Equal(glGLB, dxGLB) {
			t.Fatalf("bit depth %s: -normal-format directx changed the .glb, which must keep the OpenGL map", depth)
		}
		for _, name := range []string{"normal", "bent-normal", "ao"} {
			a, b := decode(gl.MapFiles[name]), decode(dx.MapFiles[name])
			flipped := 0
			bounds := a.Bounds()
			for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
				for x := bounds.Min.X; x < bounds.Max.X; x++ {
					ar, ag, ab, aa := a.At(x, y).RGBA()
					br, bg, bb, ba := b.At(x, y).RGBA()
					if ar != br || ab != bb || aa != ba {
						t.Fatalf("%s %s-bit (%d,%d): red, blue or alpha changed", name, depth, x, y)
					}
					want := ag
					if name != "ao" {
						want = 0xffff - ag
					}
					if bg != want {
						t.Fatalf("%s %s-bit (%d,%d): green %d, want %d", name, depth, x, y, bg, want)
					}
					if ag != bg {
						flipped++
					}
				}
			}
			if name != "ao" && flipped == 0 {
				t.Fatalf("%s %s-bit: no texel's green channel changed", name, depth)
			}
		}
	}

	var stdout, stderr bytes.Buffer
	for _, bad := range [][]string{
		{"bakemaps", "-normal-format", "directx", cadPath, "-json"},
		{"bakemaps", "-normal-format", "dx", "-maps-dir", dir, cadPath, "-json"},
	} {
		stdout.Reset()
		stderr.Reset()
		if c := cliassetgraph.Run(bad, nil, &stdout, &stderr); c != clicore.ExitUsage {
			t.Errorf("args %v: got exit %d, want ExitUsage (%d)", bad, c, clicore.ExitUsage)
		}
	}
}

// TestBakemapsWarnsOfMissedTarget bakes a crate onto a low-poly mesh whose planks each keep their triangles, so it stops above a small target and says so.
func TestBakemapsWarnsOfMissedTarget(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crate.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"gen", "mesh", "crate", "-o", in}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("gen: exit %d %s", code, stderr.String())
	}
	for _, tc := range []struct {
		flag, value string
		warn        bool
	}{{"-target-tris", "60", true}, {"-decimate", "0.3", true}, {"-target-tris", "150", false}} {
		stdout.Reset()
		stderr.Reset()
		if code := cliassetgraph.Run([]string{"bakemaps", in, "-o", filepath.Join(dir, "baked.glb"), tc.flag, tc.value, "-size", "64", "-maps", "normal", "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("%s %s: exit %d\n%s%s", tc.flag, tc.value, code, stdout.String(), stderr.String())
		}
		var doc clibakemaps.BakemapsResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		warned := false
		for _, d := range doc.Diagnostics {
			warned = warned || d.Code == diag.CodeLODTargetMissed && d.File == in
		}
		if warned != tc.warn {
			t.Errorf("%s %s: %d triangles, diagnostics %+v; want a warning: %v", tc.flag, tc.value, doc.LowTriangles, doc.Diagnostics, tc.warn)
		}
	}
}
