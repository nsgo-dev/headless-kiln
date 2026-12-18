package cli

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

func runWFC(t *testing.T, args ...string) wfcResult {
	t.Helper()
	code, stdout, stderr := runCapture(t, append([]string{"wfc", "-json"}, args...)...)
	var r wfcResult
	decodeOne(t, stdout, &r)
	if code != ExitOK || !r.OK || !r.Solved {
		t.Fatalf("wfc %v: exit %d %s\n%s", args, code, r.Error, stderr)
	}
	return r
}

// TestWFCCLIExportLevel lays out a level from kiln modular's kit, checks in the loaded scene's own transforms that every pair of neighbouring pieces meets connector to connector, and exports it with export -level.
func TestWFCCLIExportLevel(t *testing.T) {
	dir := t.TempDir()
	kitDir := filepath.Join(dir, "kit")
	if code, _, stderr := runCapture(t, "modular", "-out-dir", kitDir); code != ExitOK {
		t.Fatalf("modular: exit %d\n%s", code, stderr)
	}
	level := filepath.Join(dir, "yard.scene.yaml")
	args := []string{"-kit", kitDir, "-size", "6x1x6", "-seed", "4", "-fixed", "0,0,2=wall_door@90", "-fixed", "5,0,5=corner_outer", "-weights", "wall=4,corner_outer=3,empty=2", "-o", level}
	r := runWFC(t, args...)
	if r.Rules != "connectors" || r.Placed == 0 || r.File != level || len(r.Variants) != 1+8*4 {
		t.Fatalf("result %+v", r)
	}
	first, err := os.ReadFile(level)
	if err != nil {
		t.Fatal(err)
	}
	runWFC(t, args...)
	if again, _ := os.ReadFile(level); string(again) != string(first) {
		t.Fatal("the same seed wrote a different level")
	}

	sc, ds, err := scene.Load(level, scene.LoadOptions{})
	if err != nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	raw, err := os.ReadFile(filepath.Join(kitDir, "kit.json"))
	if err != nil {
		t.Fatal(err)
	}
	var kit scene.ModularKitManifest
	if err := json.Unmarshal(raw, &kit); err != nil {
		t.Fatal(err)
	}
	pieces := map[string]scene.ModularKitPieceManifest{}
	for _, p := range kit.Pieces {
		pieces[p.File] = p
	}
	// faces maps each cell face, as the cell and the axis-aligned outward normal, to the connectors on it in world space.
	type face struct {
		cell [3]int
		d    [3]int
	}
	faces := map[face][]string{}
	cells := map[[3]int]string{}
	pinned := 0
	for _, o := range sc.Doc.Layers[0].Objects {
		p, ok := pieces[path.Base(o.Model)]
		if !ok {
			t.Fatalf("%s places %s", o.ID, o.Model)
		}
		w := sceneWorld(sc.Built.Objects[o.ID])
		cell := [3]int{int(math.Round(w[12] / kit.Grid)), int(math.Round(w[13] / kit.WallHeight)), int(math.Round(w[14] / kit.Grid))}
		cells[cell] = p.Piece
		if (cell == [3]int{0, 0, 2} && p.Piece == "wall_door") || (cell == [3]int{5, 0, 5} && p.Piece == "corner_outer") {
			pinned++
		}
		for _, c := range p.Connectors {
			x, y, z := c.Position[0], c.Position[1], c.Position[2]
			wp := [3]float64{w[0]*x + w[4]*y + w[8]*z + w[12], w[1]*x + w[5]*y + w[9]*z + w[13], w[2]*x + w[6]*y + w[10]*z + w[14]}
			n := c.Normal
			wn := [3]int{int(math.Round(w[0]*n[0] + w[4]*n[1] + w[8]*n[2])), int(math.Round(w[1]*n[0] + w[5]*n[1] + w[9]*n[2])), int(math.Round(w[2]*n[0] + w[6]*n[1] + w[10]*n[2]))}
			// On the face it points out of?
			var axis int
			for i := range 3 {
				if wn[i] != 0 {
					axis = i
				}
			}
			centre := [3]float64{float64(cell[0]) * kit.Grid, float64(cell[1])*kit.WallHeight + kit.WallHeight/2, float64(cell[2]) * kit.Grid}
			half := []float64{kit.Grid / 2, kit.WallHeight / 2, kit.Grid / 2}[axis]
			if math.Abs(wp[axis]-centre[axis]-float64(wn[axis])*half) > 0.011 {
				continue
			}
			key := face{cell, wn}
			faces[key] = append(faces[key], fmt.Sprintf("%s %.2f %.2f %.2f", c.ConnectorType, wp[0], wp[1], wp[2]))
		}
	}
	if pinned != 2 || len(cells) != r.Placed {
		t.Fatalf("%d of 2 pins in place, %d cells for %d placements", pinned, len(cells), r.Placed)
	}
	joined := 0
	for cell := range cells {
		for _, d := range [][3]int{{1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}} {
			nb := [3]int{cell[0] + d[0], cell[1], cell[2] + d[2]}
			if nb[0] < 0 || nb[0] >= 6 || nb[2] < 0 || nb[2] >= 6 {
				continue
			}
			mine := slices.Sorted(slices.Values(faces[face{cell, d}]))
			theirs := slices.Sorted(slices.Values(faces[face{nb, [3]int{-d[0], -d[1], -d[2]}}]))
			if !slices.Equal(mine, theirs) {
				t.Fatalf("%s at %v meets %s at %v with %v against %v", cells[cell], cell, cells[nb], nb, mine, theirs)
			}
			if len(mine) > 0 {
				joined++
			}
		}
	}
	if joined == 0 {
		t.Fatalf("no two pieces meet at a connector: %+v", r.Pieces)
	}

	outDir := filepath.Join(dir, "export")
	code, stdout, stderr := runCapture(t, "export", level, "-level", "godot,nsgo", "-out-dir", outDir, "-json")
	var er exportLevelResult
	decodeOne(t, stdout, &er)
	if code != ExitOK || !er.OK {
		t.Fatalf("export -level: exit %d %s\n%s", code, er.Error, stderr)
	}
	if er.Instances != r.Placed || len(er.Prototypes) != len(r.Pieces) {
		t.Fatalf("export: %d instances of %d prototypes for %d pieces of %d kinds", er.Instances, len(er.Prototypes), r.Placed, len(r.Pieces))
	}
	for _, f := range []string{"yard.tscn", "yard.scene.yaml"} {
		if _, err := os.Stat(filepath.Join(outDir, f)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWFCCLIExample(t *testing.T) {
	dir := t.TempDir()
	kitDir := filepath.Join(dir, "kit")
	if code, _, stderr := runCapture(t, "modular", "-out-dir", kitDir); code != ExitOK {
		t.Fatalf("modular: exit %d\n%s", code, stderr)
	}
	// A seed level from the kit's connectors becomes the example for a larger one.
	seedLevel := filepath.Join(dir, "seed.scene.yaml")
	runWFC(t, "-kit", filepath.Join(kitDir, "kit.json"), "-size", "5x1x5", "-seed", "2", "-weights", "wall=4,corner_outer=3,empty=2", "-o", seedLevel)
	r := runWFC(t, "-kit", kitDir, "-example", seedLevel, "-size", "8x1x8", "-seed", "9", "-budget", "5000", "-o", filepath.Join(dir, "big.scene.yaml"))
	if r.Rules != "example" || r.Example == nil || r.Example.Placed == 0 {
		t.Fatalf("result %+v", r)
	}
}

func TestWFCCLIContradiction(t *testing.T) {
	dir := t.TempDir()
	kitDir := filepath.Join(dir, "kit")
	if code, _, stderr := runCapture(t, "modular", "-out-dir", kitDir); code != ExitOK {
		t.Fatalf("modular: exit %d\n%s", code, stderr)
	}
	out := filepath.Join(dir, "never.scene.yaml")
	code, stdout, _ := runCapture(t, "wfc", "-json", "-kit", kitDir, "-size", "4x1x4", "-fixed", "1,0,1=wall@0", "-fixed", "2,0,1=wall@90", "-o", out)
	var r wfcResult
	decodeOne(t, stdout, &r)
	if code != ExitFailed || r.OK || r.Solved || r.Reason != "impossible" || len(r.Contradictions) == 0 || !strings.Contains(r.Error, "no layout") {
		t.Fatalf("exit %d: %+v", code, r)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("a failed layout wrote %s", out)
	}
	for _, bad := range [][]string{
		{"-size", "4x4"},
		{"-kit", kitDir, "-size", "0x1x1"},
		{"-kit", kitDir, "-fixed", "1,1=wall"},
		{"-kit", kitDir, "-fixed", "1,0,1=wall@45"},
		{"-kit", kitDir, "-weights", "wall"},
		{"-kit", kitDir, "-example", "x.scene.yaml", "-rotations", "wall=0"},
		{"-kit", kitDir, "-border", "wrap"},
		{"-kit", kitDir, "-o", "level.glb"},
	} {
		if code, _, _ := runCapture(t, append([]string{"wfc"}, bad...)...); code != ExitUsage {
			t.Errorf("wfc %v: exit %d, want usage", bad, code)
		}
	}
}
