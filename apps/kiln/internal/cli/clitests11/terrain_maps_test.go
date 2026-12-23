package clitests11

import (
	"bytes"
	"encoding/json"
	"image"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
)

var erosionMapNames = []string{"flow", "wear", "deposition", "talus"}

func runKiln(t *testing.T, want int, args ...string) []byte {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != want {
		t.Fatalf("kiln %v exited %d, want %d; stderr=%s stdout=%s", args, code, want, stderr.String(), stdout.String())
	}
	return stdout.Bytes()
}

func TestTerrainMapsCLIWritesDeterministicAlignedMaps(t *testing.T) {
	run := func(dir string) (clitexpack.TerrainResult, map[string][]byte) {
		out := runKiln(t, clicore.ExitOK, "terrain", "-resolution", "48x40", "-seed", "5", "-erode", "8000", "-thermal", "20", "-talus", "30",
			"-maps", "all", "-height-out", filepath.Join(dir, "h.png"), "-o", filepath.Join(dir, "valley.glb"), "-json")
		var doc clitexpack.TerrainResult
		if err := json.Unmarshal(out, &doc); err != nil {
			t.Fatalf("invalid JSON: %v\n%s", err, out)
		}
		files := map[string][]byte{}
		for _, name := range append([]string{"h"}, erosionMapNames...) {
			path := filepath.Join(dir, "valley."+name+".png")
			if name == "h" {
				path = filepath.Join(dir, "h.png")
			}
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			files[name] = b
		}
		return doc, files
	}
	dirA, dirB := t.TempDir(), t.TempDir()
	doc, a := run(dirA)
	_, b := run(dirB)
	if len(doc.Maps) != 4 {
		t.Fatalf("maps report %+v", doc.Maps)
	}
	for i, name := range erosionMapNames {
		m := doc.Maps[i]
		if m.Name != name || m.File != filepath.Join(dirA, "valley."+name+".png") || m.Max <= 0 || m.Coverage <= 0 {
			t.Fatalf("map %d report %+v", i, m)
		}
		if !bytes.Equal(a[name], b[name]) {
			t.Fatalf("%s differs between identical runs", name)
		}
		g, ok := clitest4.DecodeExportPNG(t, m.File).(*image.Gray16)
		if !ok || g.Bounds() != image.Rect(0, 0, 48, 40) {
			t.Fatalf("%s is not a 48x40 16-bit gray PNG", name)
		}
	}
	if doc.Maps[0].Normalization != "log" || doc.Maps[0].Unit != "water" || doc.Maps[1].Normalization != "linear" || doc.Maps[1].Unit != "metres" {
		t.Fatalf("normalization not recorded: %+v", doc.Maps[:2])
	}
}

func TestTerrainMapsCLIUsage(t *testing.T) {
	dir := t.TempDir()
	glb := filepath.Join(dir, "t.glb")
	for _, args := range [][]string{
		{"-maps", "flow"},                     // no -erode
		{"-erode", "100", "-maps", "talus"},   // no -thermal
		{"-erode", "100", "-maps", "silt"},    // unknown map
		{"-erode", "100", "-maps-out", "x/t"}, // no -maps
		{"-engine", "nsgo", "-out-dir", dir, "-layer-rules", "0-1:0-1:deposit>0.2"}, // rule needs -erode
	} {
		runKiln(t, clicore.ExitUsage, append([]string{"terrain", "-resolution", "16", "-o", glb}, args...)...)
	}
	runKiln(t, clicore.ExitUsage, "splat", "-heightmap", filepath.Join(dir, "missing.png"), "-rules", "0-1:0-1:flow>0.3", "-out-dir", dir)
}

// TestTerrainMapsRulesMatchSplat: terrain -layer-rules conditions on flow select the high-flow cells, and kiln splat reads the same maps back from the PNGs to the same splatmap.
func TestTerrainMapsRulesMatchSplat(t *testing.T) {
	dir := t.TempDir()
	const rules = "dry=0-1:0-1:flow<0.5,wet=0-1:0-1:flow>0.5,0-1:0-1:talus>0.9,0-1:0-1:talus>0.9"
	runKiln(t, clicore.ExitOK, "terrain", "-resolution", "48", "-seed", "5", "-erode", "8000", "-thermal", "10",
		"-maps", "flow,talus", "-maps-out", filepath.Join(dir, "maps", "t"), "-height-out", filepath.Join(dir, "h.png"),
		"-engine", "nsgo", "-out-dir", filepath.Join(dir, "ex"), "-layer-rules", rules)
	exported := clitest4.DecodeExportPNG(t, filepath.Join(dir, "ex", "terrain.splat0.png")).(*image.NRGBA)
	flow := clitest4.DecodeExportPNG(t, filepath.Join(dir, "maps", "t.flow.png")).(*image.Gray16)

	wetHigh, high, wetLow, low := 0, 0, 0, 0
	for y := range 48 {
		for x := range 48 {
			f, wet := flow.Gray16At(x, y).Y, exported.NRGBAAt(x, y).G > 200
			switch {
			case f > 45000:
				high++
				if wet {
					wetHigh++
				}
			case f < 20000:
				low++
				if wet {
					wetLow++
				}
			}
		}
	}
	if high == 0 || low == 0 || wetHigh < high*9/10 || wetLow > low/10 {
		t.Fatalf("wet layer on %d/%d high-flow and %d/%d low-flow cells", wetHigh, high, wetLow, low)
	}

	runKiln(t, clicore.ExitOK, "splat", "-heightmap", filepath.Join(dir, "h.png"), "-rules", rules,
		"-maps", "flow="+filepath.Join(dir, "maps", "t.flow.png")+",talus="+filepath.Join(dir, "maps", "t.talus.png"), "-out-dir", filepath.Join(dir, "sp"))
	splat := clitest4.DecodeExportPNG(t, filepath.Join(dir, "sp", "splatmap.png")).(*image.NRGBA)
	if !bytes.Equal(splat.Pix, exported.Pix) {
		t.Fatal("kiln splat -maps differs from kiln terrain -layer-rules on the same maps")
	}
}
