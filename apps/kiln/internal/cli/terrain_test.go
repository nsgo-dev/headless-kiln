package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTerrainCLIProceduralAndExports(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "mountain.glb")
	splatPath := filepath.Join(dir, "splat.png")
	heightPath := filepath.Join(dir, "height16.png")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"terrain",
		"-preset", "mountains",
		"-res", "32",
		"-size", "64x48",
		"-height", "16",
		"-seed", "42",
		"-erode", "1000",
		"-skirt", "2",
		"-splatmap", splatPath,
		"-height-out", heightPath,
		"-o", glbPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln terrain exited %d; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc terrainResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "terrain" {
		t.Fatalf("unexpected envelope: ok=%v cmd=%q", doc.OK, doc.Command)
	}
	if doc.Bytes <= 0 || doc.Meshes != 1 || doc.Materials != 1 {
		t.Fatalf("unexpected export report: bytes=%d meshes=%d materials=%d", doc.Bytes, doc.Meshes, doc.Materials)
	}
	if doc.Stats.Preset != "mountains" || doc.Stats.ResX != 32 || doc.Stats.ResZ != 32 || !doc.Stats.HasSkirt || doc.Stats.ErodeDroplets != 1000 {
		t.Fatalf("unexpected stats: %+v", doc.Stats)
	}

	// Verify GLB header magic.
	glbData, err := os.ReadFile(glbPath)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	if len(glbData) < 12 || string(glbData[:4]) != "glTF" {
		t.Fatalf("output is not a valid GLB file")
	}

	// Verify RGBA splatmap PNG sums to 255 at every pixel.
	sf, err := os.Open(splatPath)
	if err != nil {
		t.Fatalf("open splatmap: %v", err)
	}
	defer sf.Close()
	sImg, err := png.Decode(sf)
	if err != nil {
		t.Fatalf("decode splatmap: %v", err)
	}
	nrgba, ok := sImg.(*image.NRGBA)
	if !ok {
		t.Fatalf("splatmap decoded as %T, want *image.NRGBA", sImg)
	}
	if nrgba.Bounds().Dx() != 32 || nrgba.Bounds().Dy() != 32 {
		t.Fatalf("splatmap bounds = %v, want 32x32", nrgba.Bounds())
	}
	for y := range 32 {
		for x := range 32 {
			c := nrgba.NRGBAAt(x, y)
			if int(c.R)+int(c.G)+int(c.B)+int(c.A) != 255 {
				t.Fatalf("splatmap (%d,%d) sum != 255: %+v", x, y, c)
			}
		}
	}

	// Verify 16-bit grayscale heightmap PNG.
	hf, err := os.Open(heightPath)
	if err != nil {
		t.Fatalf("open height-out: %v", err)
	}
	defer hf.Close()
	hImg, err := png.Decode(hf)
	if err != nil {
		t.Fatalf("decode height-out: %v", err)
	}
	if _, ok := hImg.(*image.Gray16); !ok {
		t.Fatalf("height-out decoded as %T, want *image.Gray16", hImg)
	}

	// Round-trip: feed height16.png back via -heightmap.
	out2 := filepath.Join(dir, "from_heightmap.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"terrain",
		"-heightmap", heightPath,
		"-res", "32x32",
		"-size", "64",
		"-height", "16",
		"-o", out2,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln terrain -heightmap exited %d; stderr=%s", code, stderr.String())
	}
	var doc2 terrainResult
	if err := json.Unmarshal(stdout.Bytes(), &doc2); err != nil {
		t.Fatalf("invalid JSON for heightmap run: %v", err)
	}
	if !doc2.OK || doc2.Stats.Preset != "heightmap" || doc2.Stats.Heightmap != heightPath {
		t.Fatalf("unexpected heightmap stats: %+v", doc2.Stats)
	}
}

func TestTerrainCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "t.glb")

	cases := []struct {
		name string
		args []string
		want int
		sub  string
	}{
		{"missing -o", []string{"terrain"}, ExitUsage, "-o"},
		{"bad -o ext", []string{"terrain", "-o", filepath.Join(dir, "t.obj")}, ExitUsage, ".glb"},
		{"bad splatmap ext", []string{"terrain", "-o", glbPath, "-splatmap", "s.jpg"}, ExitUsage, ".png"},
		{"bad res", []string{"terrain", "-o", glbPath, "-res", "abc"}, ExitUsage, "-res"},
		{"bad size", []string{"terrain", "-o", glbPath, "-size", "64xabc"}, ExitUsage, "-size"},
		{"positional arg", []string{"terrain", "-o", glbPath, "extra"}, ExitUsage, "positional"},
		{"unknown preset", []string{"terrain", "-o", glbPath, "-preset", "mars"}, ExitFailed, "unknown terrain preset"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.want {
				t.Fatalf("exit = %d, want %d (stderr=%q)", code, tc.want, stderr.String())
			}
			if !strings.Contains(stderr.String(), tc.sub) {
				t.Fatalf("stderr %q does not contain %q", stderr.String(), tc.sub)
			}
		})
	}
}
