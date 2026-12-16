package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestBakemapsCyclesFlagsAnd16BitPNG(t *testing.T) {
	dir := t.TempDir()
	cadPath := filepath.Join(dir, "panel.cad.yaml")
	if err := os.WriteFile(cadPath, []byte(testBakeCADYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(dir, "baked16.glb")
	mapsDir := filepath.Join(dir, "maps16")
	var stdout, stderr bytes.Buffer
	code := Run([]string{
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
	if code != ExitOK {
		t.Fatalf("kiln bakemaps 16-bit failed (exit %d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc bakemapsResult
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
		if c := Run(bad, nil, &stdout, &stderr); c != ExitUsage {
			t.Errorf("args %v: got exit %d, want ExitUsage (%d)", bad, c, ExitUsage)
		}
	}
}
