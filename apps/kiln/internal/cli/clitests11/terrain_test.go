package clitests11

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cli/clitexpack"
)

func TestTerrainCLIProceduralAndExports(t *testing.T) {
	dir := t.TempDir()
	glbPath := filepath.Join(dir, "mountain.glb")
	splatPath := filepath.Join(dir, "splat.png")
	heightPath := filepath.Join(dir, "height16.png")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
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
	if code != clicore.ExitOK {
		t.Fatalf("kiln terrain exited %d; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clitexpack.TerrainResult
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
	code = cliassetgraph.Run([]string{
		"terrain",
		"-heightmap", heightPath,
		"-res", "32x32",
		"-size", "64",
		"-height", "16",
		"-o", out2,
		"-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln terrain -heightmap exited %d; stderr=%s", code, stderr.String())
	}
	var doc2 clitexpack.TerrainResult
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
		{"missing -o", []string{"terrain"}, clicore.ExitUsage, "-o"},
		{"bad -o ext", []string{"terrain", "-o", filepath.Join(dir, "t.obj")}, clicore.ExitUsage, ".glb"},
		{"bad splatmap ext", []string{"terrain", "-o", glbPath, "-splatmap", "s.jpg"}, clicore.ExitUsage, ".png"},
		{"bad res", []string{"terrain", "-o", glbPath, "-res", "abc"}, clicore.ExitUsage, "-res"},
		{"bad size", []string{"terrain", "-o", glbPath, "-size", "64xabc"}, clicore.ExitUsage, "-size"},
		{"positional arg", []string{"terrain", "-o", glbPath, "extra"}, clicore.ExitUsage, "positional"},
		{"unknown preset", []string{"terrain", "-o", glbPath, "-preset", "mars"}, clicore.ExitFailed, "unknown terrain preset"},
		{"bad flatten", []string{"terrain", "-o", glbPath, "-flatten", "1,2"}, clicore.ExitUsage, "-flatten"},
		{"bad talus", []string{"terrain", "-o", glbPath, "-thermal", "5", "-talus", "90"}, clicore.ExitFailed, "talus angle"},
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

func TestTerrainCLIThermalAndFlattenFeedTiles(t *testing.T) {
	dir := t.TempDir()
	heightPath := filepath.Join(dir, "height16.png")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"terrain", "-preset", "mountains", "-res", "33", "-size", "64", "-height", "20", "-seed", "9",
		"-thermal", "40", "-talus", "32", "-flatten", "0,0,6,8", "-flatten-blend", "3",
		"-height-out", heightPath, "-o", filepath.Join(dir, "t.glb"), "-json",
	}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln terrain exited %d; stderr=%s", code, stderr.String())
	}
	var doc clitexpack.TerrainResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Stats.ThermalIterations != 40 || doc.Stats.TalusAngle != 32 || len(doc.Stats.FlattenPads) != 1 || doc.Stats.FlattenPads[0].Height != 8 {
		t.Fatalf("unexpected stats: %+v", doc.Stats)
	}

	// The 16-bit heightmap carries the pad at 8/20 of full scale, so terraintile keeps it level.
	f, err := os.Open(heightPath)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	g := img.(*image.Gray16)
	want := uint16(8.0 / 20.0 * 65535)
	for _, p := range [][2]int{{16, 16}, {14, 16}, {18, 17}} {
		if got := g.Gray16At(p[0], p[1]).Y; got < want-1 || got > want+1 {
			t.Fatalf("height-out pixel %v = %d, want %d", p, got, want)
		}
	}

	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"terraintile", "-heightmap", heightPath, "-size", "64", "-height", "20", "-tiles", "2", "-tile-res", "8", "-lods", "1", "-out-dir", filepath.Join(dir, "tiles"), "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln terraintile exited %d; stderr=%s", code, stderr.String())
	}
}
