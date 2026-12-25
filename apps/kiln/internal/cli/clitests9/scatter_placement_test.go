package clitests9

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/world3d"
)

// hillsOBJ is a 40x40 m grid of rolling hills centred on the origin, with UVs running 0 to 1 across it.
func hillsOBJ() string {
	const n = 41
	var b strings.Builder
	for r := range n {
		for c := range n {
			x, z := float64(c)-20, float64(r)-20
			fmt.Fprintf(&b, "v %g %.4f %g\nvt %g %g\n", x, 2*math.Sin(x/4)*math.Cos(z/5), z, float64(c)/(n-1), float64(r)/(n-1))
		}
	}
	for r := range n - 1 {
		for c := range n - 1 {
			i := r*n + c + 1
			fmt.Fprintf(&b, "f %[1]d/%[1]d %[2]d/%[2]d %[3]d/%[3]d\nf %[1]d/%[1]d %[3]d/%[3]d %[4]d/%[4]d\n", i, i+n, i+n+1, i+1)
		}
	}
	return b.String()
}

const testPlacementRules = `
keepOut:
  - polygon: [[-4, -4], [4, -4], [4, 4], [-4, 4]]
layers:
  - name: trees
    assets: [tree.obj]
    count: 25
    minDist: 3
    maxSlope: 30
    footprint: 0.4
    tiltMax: 5
  - name: rocks
    assets: [tree.obj, grass.obj]
    weights: [1, 2]
    density: 0.1
    scale: [0.5, 0.9]
    keepOut:
      - layer: trees
        distance: 1
`

func runPlacementCLI(t *testing.T, wantCode int, args ...string) (clispatial.ScatterResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := cliassetgraph.Run(append([]string{"scatter"}, args...), bytes.NewReader(nil), &out, &errBuf)
	if code != wantCode {
		t.Fatalf("scatter %v exited %d, want %d: stderr=%s stdout=%s", args, code, wantCode, errBuf.String(), out.String())
	}
	var doc clispatial.ScatterResult
	if wantCode == clicore.ExitOK && strings.Contains(strings.Join(args, " "), "-json") {
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
			t.Fatalf("decode json: %v\n%s", err, out.String())
		}
	}
	return doc, out.String() + errBuf.String()
}

// TestScatterCLIPlacement writes -rules as an NSGo Game placement, then loads every file back the way a game does: the terrain from its files, the placement through procgen, the density-free run's points matching the report, and the -apply scene built by scenemodel with its prototypes.
func TestScatterCLIPlacement(t *testing.T) {
	dir := t.TempDir()
	surf := clitest3.WriteTestOBJ(t, dir, "hills.obj", hillsOBJ())
	clitest3.WriteTestOBJ(t, dir, "tree.obj", clitest3.InternalTestPropOBJ)
	clitest3.WriteTestOBJ(t, dir, "grass.obj", clitest3.InternalTestPropOBJ)
	rulesPath := clitest3.WriteTestOBJ(t, dir, "forest.rules.yaml", testPlacementRules)
	outDir := filepath.Join(dir, "out")
	out := filepath.Join(outDir, "forest.placement.yaml")

	doc, _ := runPlacementCLI(t, clicore.ExitOK, surf, "-rules", rulesPath, "-seed", "5", "-engine", "nsgo", "-heightmap-res", "81", "-apply", "-o", out, "-json")
	rep := doc.Placement
	if rep == nil || rep.File != out || rep.Terrain != "forest.terrain.yaml" || rep.Heightmap != [2]int{81, 81} || len(rep.Layers) != 2 {
		t.Fatalf("placement report %+v", rep)
	}
	if strings.Join(rep.Prototypes, ",") != "forest.tree.glb,forest.grass.glb" {
		t.Fatalf("prototypes %v", rep.Prototypes)
	}
	notes := map[string]string{}
	for _, n := range rep.Notes {
		notes[n.Layer+"/"+n.Option] = n.Handling
	}
	if notes["trees/tiltMax"] != "" || notes["/surface"] != "approximated" || notes["rocks/density"] != "approximated" {
		t.Fatalf("notes %+v", rep.Notes)
	}

	fsys := os.DirFS(outDir)
	hm, _, err := world3d.LoadTerrainFS(fsys, rep.Terrain)
	if err != nil {
		t.Fatal(err)
	}
	pl, err := procgen.ParsePlacement(readPlacementFile(t, out))
	if err != nil {
		t.Fatal(err)
	}
	pts, err := pl.Points(procgen.PlacementInput{Heightmap: hm})
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, p := range pts {
		counts[p.Step]++
	}
	for i, l := range rep.Layers {
		if counts[l.Name] != l.NSGo || l.Kiln != doc.Layers[i].Stats.PlacedCount || math.Abs(float64(l.NSGo-l.Kiln)) > math.Max(3, 0.1*float64(l.Kiln)) {
			t.Fatalf("layer %s: loaded placement places %d, report %+v, kiln %d", l.Name, counts[l.Name], l, doc.Layers[i].Stats.PlacedCount)
		}
	}

	sd, err := sceneformat.Parse(readPlacementFile(t, rep.Scene))
	if err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(sd, scene3d.NewScene().Root(), scenemodel.NewAssets(fsys))
	if err != nil {
		t.Fatalf("scenemodel.Build of the applied scene: %v", err)
	}
	if len(built.TerrainList) != 1 || rep.Objects != len(pts) {
		t.Fatalf("%d terrains, %d applied objects for %d points", len(built.TerrainList), rep.Objects, len(pts))
	}

	// The same flags and seed write the same bytes.
	first := readPlacementFile(t, out)
	runPlacementCLI(t, clicore.ExitOK, surf, "-rules", rulesPath, "-seed", "5", "-engine", "nsgo", "-heightmap-res", "81", "-o", out)
	if !bytes.Equal(first, readPlacementFile(t, out)) {
		t.Fatal("a rerun wrote a different placement")
	}
}

// TestScatterCLIPlacementFlags writes the per-layer flags as a one-layer placement, -tilt-max and -sink as its tilt and heightOffset, and -density-attr as a density map file that NSGo Game loads beside the placement.
func TestScatterCLIPlacementFlags(t *testing.T) {
	dir := t.TempDir()
	surf := clitest3.WriteTestOBJ(t, dir, "hills.obj", hillsOBJ())
	tree := clitest3.WriteTestOBJ(t, dir, "tree.obj", clitest3.InternalTestPropOBJ)
	mask := filepath.Join(dir, "mask.png")
	grad := image.NewGray(image.Rect(0, 0, 16, 16))
	for i := range grad.Pix {
		grad.Pix[i] = uint8(i % 16 * 17)
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, grad); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mask, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "p.placement.yaml")
	_, text := runPlacementCLI(t, clicore.ExitOK, surf, "-instance", tree, "-count", "40", "-sink", "0.1", "-tilt-max", "8", "-engine", "nsgo", "-o", out)
	for _, want := range []string{"approximated surface", "wrote " + out} {
		if !strings.Contains(text, want) {
			t.Fatalf("summary lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "dropped") {
		t.Fatalf("summary drops an option:\n%s", text)
	}
	data := readPlacementFile(t, out)
	if _, err := procgen.ParsePlacement(data); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("tilt: [0, 8]")) || !bytes.Contains(data, []byte("heightOffset: [-0.1, -0.1]")) {
		t.Fatalf("placement:\n%s", data)
	}

	doc, _ := runPlacementCLI(t, clicore.ExitOK, surf, "-instance", tree, "-count", "40", "-density-attr", "texture:r", "-density-texture", mask, "-engine", "nsgo", "-o", out, "-json")
	file := doc.Placement.DensityMaps["scatter"]
	f, err := os.Open(filepath.Join(dir, file))
	if err != nil {
		t.Fatalf("density map %q: %v", file, err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil || img.Bounds().Dx() != doc.Placement.Heightmap[0] {
		t.Fatalf("density map %v: %v", img.Bounds(), err)
	}
	// NSGo Game finds the map from the placement's own densityMap, with nothing passed in.
	fsys := os.DirFS(dir)
	hm, _, err := world3d.LoadTerrainFS(fsys, doc.Placement.Terrain)
	if err != nil {
		t.Fatal(err)
	}
	pl, err := procgen.ParsePlacement(readPlacementFile(t, out))
	if err != nil {
		t.Fatal(err)
	}
	in, err := sceneformat.ResolvePlacementDensityMaps(pl, procgen.PlacementInput{Heightmap: hm}, sceneformat.PlacementSceneOptions{FS: fsys, Source: filepath.Base(out)})
	if err != nil || in.DensityMaps[file] == nil {
		t.Fatalf("density map %q not loaded: %v", file, err)
	}
	if _, err := pl.Points(in); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"-engine", "unity", "-o", out}, "-engine must be nsgo"},
		{[]string{"-apply", "-o", filepath.Join(dir, "x.glb")}, "-apply and -heightmap-res go with -engine nsgo"},
		{[]string{"-engine", "nsgo", "-o", filepath.Join(dir, "x.glb")}, "-engine nsgo needs -o <name>.placement.yaml"},
		{[]string{"-engine", "nsgo", "-points-only", "-o", out}, "-points-only and -include-surface"},
	} {
		_, text := runPlacementCLI(t, clicore.ExitUsage, append([]string{surf, "-instance", tree}, c.args...)...)
		if !strings.Contains(text, c.want) {
			t.Fatalf("%v: %s", c.args, text)
		}
	}
}

func readPlacementFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
