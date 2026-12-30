package clitests5

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/features"
)

// holedPlateCAD is an 80 x 8 x 50 mm plate with four through bores of diameter 10, 60 apart in X and 35 in Z.
const holedPlateCAD = `version: 1
name: plate
units: mm
parts:
  - name: plate
    primitive: box
    size: [80, 8, 50]
    ops:
      - op: subtract
        parts:
          - primitive: cylinder
            radius: 5
            height: 20
            move: [-30, 0, -17.5]
          - primitive: cylinder
            radius: 5
            height: 20
            move: [30, 0, -17.5]
          - primitive: cylinder
            radius: 5
            height: 20
            move: [-30, 0, 17.5]
          - primitive: cylinder
            radius: 5
            height: 20
            move: [30, 0, 17.5]
`

// steppedShaftCAD is a revolved shaft: diameter 30 for 20 mm, then diameter 16 for 40 mm.
const steppedShaftCAD = `version: 1
name: shaft
units: mm
parts:
  - name: shaft
    primitive: revolve
    profile: [[0, 0], [15, 0], [15, 20], [8, 20], [8, 60], [0, 60]]
    segments: 48
`

func writeFixture(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestInspectFeaturesCAD(t *testing.T) {
	dir := t.TempDir()
	path := writeFixture(t, dir, "plate.cad.yaml", holedPlateCAD)
	code, stdout, stderr := clitest1.RunApp(t, nil, "inspect", path, "-features", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inspect -features failed (%d): %s\n%s", code, stdout, stderr)
	}
	var doc cliassemble3.InspectResult
	clitest1.DecodeOne(t, stdout, &doc)
	rep := doc.Features
	if rep == nil || rep.Units != "mm" || len(rep.Parts) != 1 {
		t.Fatalf("features = %+v, want one part in mm", rep)
	}
	p := rep.Parts[0]
	if p.Topology.Genus != 4 || p.Bounds.Size != (features.Vec{80, 8, 50}) {
		t.Errorf("plate genus %d, size %v; want genus 4, size 80 x 8 x 50", p.Topology.Genus, p.Bounds.Size)
	}
	if len(p.Cylinders) != 4 {
		t.Fatalf("cylinders = %+v, want four bores", p.Cylinders)
	}
	for _, c := range p.Cylinders {
		if c.Kind != features.Bore || c.Diameter != 10 || c.Through == nil || !*c.Through {
			t.Errorf("cylinder %+v, want a through bore of diameter 10", c)
		}
	}
	var axes []string
	for _, s := range p.Symmetry {
		axes = append(axes, s.Axis)
	}
	if !slices.Contains(axes, "x") || !slices.Contains(axes, "z") {
		t.Errorf("symmetry %v, want planes across x and z", axes)
	}

	// The text form lists the part and its bores.
	code, stdout, _ = clitest1.RunApp(t, nil, "inspect", path, "-features")
	if code != clicore.ExitOK || !strings.Contains(stdout, "features plate: size 80 x 8 x 50 mm, genus 4") || strings.Count(stdout, "bore diameter 10, depth 8, through") != 4 {
		t.Errorf("text summary:\n%s", stdout)
	}
}

func TestInspectFeaturesSceneAndShaft(t *testing.T) {
	dir := t.TempDir()
	shaft := writeFixture(t, dir, "shaft.cad.yaml", steppedShaftCAD)
	code, stdout, stderr := clitest1.RunApp(t, nil, "inspect", shaft, "-features", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inspect -features failed (%d): %s\n%s", code, stdout, stderr)
	}
	var doc cliassemble3.InspectResult
	clitest1.DecodeOne(t, stdout, &doc)
	cyls := doc.Features.Parts[0].Cylinders
	if len(cyls) != 2 || cyls[0].Kind != features.Boss || cyls[0].Diameter != 30 || cyls[0].Depth != 20 || cyls[1].Diameter != 16 || cyls[1].Depth != 40 {
		t.Errorf("shaft cylinders = %+v, want bosses of diameter 30 (20 long) and 16 (40 long)", cyls)
	}

	// A scene's objects are measured in metres.
	glb := filepath.Join(dir, "plate.glb")
	plate := writeFixture(t, dir, "plate.cad.yaml", holedPlateCAD)
	if code, _, stderr := clitest1.RunApp(t, nil, "cad", plate, "-o", glb); code != clicore.ExitOK {
		t.Fatalf("kiln cad failed: %s", stderr)
	}
	sc := writeFixture(t, dir, "plate.scene.yaml", "version: 4\nname: plate\nlayers:\n  - name: main\n    objects:\n      - id: plate\n        model: plate.glb\n      - id: cam\n        posZ: 0.2\n        camera:\n          fov: 45\n          current: true\n")
	code, stdout, stderr = clitest1.RunApp(t, nil, "inspect", sc, "-features", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inspect scene -features failed (%d): %s\n%s", code, stdout, stderr)
	}
	var sdoc cliassemble3.InspectResult
	clitest1.DecodeOne(t, stdout, &sdoc)
	if sdoc.Features == nil || sdoc.Features.Units != "m" || len(sdoc.Features.Parts) != 1 {
		t.Fatalf("scene features = %+v", sdoc.Features)
	}
	sp := sdoc.Features.Parts[0]
	if sp.Topology.Genus != 4 || len(sp.Cylinders) != 4 || sp.Cylinders[0].Diameter != 0.01 {
		t.Errorf("scene plate: genus %d, cylinders %+v; want genus 4 and four bores of 0.01 m", sp.Topology.Genus, sp.Cylinders)
	}
}

func TestDrawCommand(t *testing.T) {
	dir := t.TempDir()
	path := writeFixture(t, dir, "plate.cad.yaml", holedPlateCAD)
	out := filepath.Join(dir, "plate.svg")
	code, stdout, stderr := clitest1.RunApp(t, nil, "draw", path, "-o", out, "-iso", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln draw failed (%d): %s\n%s", code, stdout, stderr)
	}
	var doc clidraw.DrawResult
	clitest1.DecodeOne(t, stdout, &doc)
	if !doc.OK || doc.File != out || doc.Units != "mm" || doc.Scale != "2:1" || len(doc.Views) != 4 {
		t.Fatalf("draw result %+v", doc)
	}
	for _, want := range []string{"80", "8", "50", "4X Ø10 THRU", "10", "70", "7.5", "42.5"} {
		if !slices.Contains(doc.Dimensions, want) {
			t.Errorf("dimensions %q lack %q", doc.Dimensions, want)
		}
	}
	svg, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(svg), "<svg ") || strings.Count(string(svg), `class="hidden"`) != 2 || !strings.Contains(string(svg), ">plate<") {
		t.Errorf("unexpected SVG:\n%s", svg)
	}
	if code, _, stderr := clitest1.RunApp(t, nil, "draw", path, "-units", "furlong"); code != clicore.ExitUsage || !strings.Contains(stderr, "-units") {
		t.Errorf("draw -units furlong: exit %d, %s", code, stderr)
	}
}

// TestDrawFinishedEdges draws a part whose file finishes its edges: the sizes and bores are those of the bare part.
func TestDrawFinishedEdges(t *testing.T) {
	dir := t.TempDir()
	draw := func(name, body string) clidraw.DrawResult {
		code, stdout, stderr := clitest1.RunApp(t, nil, "draw", writeFixture(t, dir, name, body), "-json", "-o", filepath.Join(dir, name+".svg"))
		if code != clicore.ExitOK {
			t.Fatalf("draw %s failed (%d): %s\n%s", name, code, stdout, stderr)
		}
		var doc clidraw.DrawResult
		clitest1.DecodeOne(t, stdout, &doc)
		return doc
	}
	bare, finished := draw("bare.cad.yaml", holedPlateCAD), draw("finished.cad.yaml", strings.Replace(holedPlateCAD, "name: plate\n", "name: plate\nedges: true\n", 1))
	if !slices.Equal(bare.Dimensions, finished.Dimensions) || !slices.Equal(bare.Views, finished.Views) {
		t.Errorf("finished edges draw as %v %v, want %v %v", finished.Dimensions, finished.Views, bare.Dimensions, bare.Views)
	}
}
