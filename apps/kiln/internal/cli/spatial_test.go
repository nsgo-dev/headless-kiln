package cli

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// spatialScene has two unit boxes 0.25 m apart along x, a third pushed 0.2 m into the second, and a ground plane.
const spatialScene = `version: 4
name: Spatial
layers:
  - name: main
    objects:
      - id: cam
        posZ: 6
        camera:
          fov: 50
          current: true
      - id: sun
        "y": 4
        rotX: -0.6
        light:
          kind: directional
      - id: left
        x: -1.25
        mesh: box
      - id: right
        mesh: box
      - id: bar
        x: 0.8
        scaleY: 0.6
        scaleZ: 0.6
        mesh: box
`

func TestInspectMeasureAndContactsOnBoxes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spatial.scene.yaml")
	writeFile(t, path, spatialScene)

	code, stdout, stderr := runCapture(t, "inspect", path, "-measure", "left,right", "-contacts", "-near-gap", "0.3", "-json")
	if code != ExitOK {
		t.Fatalf("inspect: exit %d, stderr=%s", code, stderr)
	}
	var doc inspectResult
	decodeOne(t, stdout, &doc)
	m := doc.Measure
	if m == nil || m.Distance != 0.25 || m.Intersecting || m.PointA[0] != -0.75 || m.PointB[0] != -0.5 || m.Delta[0] != 0.25 {
		t.Fatalf("measure = %+v, want 0.25 m from x=-0.75 to x=-0.5", m)
	}
	c := doc.Contacts
	if c == nil || len(c.Pairs) != 3 || c.NearGapPairs != 1 || c.IntersectingPairs != 1 || c.DisjointPairs != 1 {
		t.Fatalf("contacts = %+v, want one near gap, one intersecting and one disjoint pair", c)
	}
	want := map[string]cadcore.ContactState{"left-right": cadcore.ContactNearGap, "right-bar": cadcore.ContactIntersecting, "left-bar": cadcore.ContactDisjoint}
	for _, p := range c.Pairs {
		if want[p.PartA+"-"+p.PartB] != p.State {
			t.Errorf("pair %s-%s = %s, want %s", p.PartA, p.PartB, p.State, want[p.PartA+"-"+p.PartB])
		}
		if p.State == cadcore.ContactIntersecting && (p.Clearance != 0 || p.Penetration != 0.2) {
			t.Errorf("intersecting pair %+v, want clearance 0 and penetration 0.2", p)
		}
		if p.State == cadcore.ContactNearGap && p.Clearance != 0.25 {
			t.Errorf("near pair %+v, want clearance 0.25", p)
		}
	}

	code, again, _ := runCapture(t, "inspect", path, "-measure", "left,right", "-contacts", "-near-gap", "0.3", "-json")
	if code != ExitOK || again != stdout {
		t.Fatalf("inspect is not deterministic:\n%s\n%s", stdout, again)
	}

	code, text, _ := runCapture(t, "inspect", path, "-measure", "right,bar")
	if code != ExitOK || !strings.Contains(text, "measure right -> bar: 0 m (intersecting, 0.2 m deep") {
		t.Fatalf("measure text (exit %d):\n%s", code, text)
	}
}

func TestCheckMinClearanceFindsGapsAndIntersections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "spatial.scene.yaml")
	writeFile(t, path, spatialScene)

	if code, _, _ := runCapture(t, "check", path); code != ExitOK {
		t.Fatalf("check without spatial flags: exit %d, want 0", code)
	}
	code, stdout, stderr := runCapture(t, "check", path, "-min-clearance", "0.3", "-json")
	if code != ExitFailed {
		t.Fatalf("check -min-clearance: exit %d, stderr=%s", code, stderr)
	}
	var doc checkResult
	decodeOne(t, stdout, &doc)
	byCode := map[string]diag.Diagnostic{}
	for _, d := range doc.Diagnostics {
		byCode[d.Code] = d
	}
	gap, hit := byCode[diag.CodeClearanceTooSmall], byCode[diag.CodePartsIntersect]
	// right is written on line 19 and bar on line 21 of spatialScene.
	if gap.Object != "right" || gap.Line != 19 || gap.Severity != diag.Error || !strings.Contains(gap.Fix, `move "right" by [0.05, 0, 0] m`) {
		t.Errorf("clearance finding = %+v", gap)
	}
	if hit.Object != "bar" || hit.Line != 21 || !strings.Contains(hit.Message, "0.2 m deep") || !strings.Contains(hit.Fix, "by at least 0.5 m") {
		t.Errorf("intersection finding = %+v", hit)
	}
}

// tubeCAD is a pipe with a 2 mm wall and a 40 x 4 x 40 mm plate it stands on.
const tubeCAD = `version: 1
name: tube
units: mm
parts:
  - name: plate
    primitive: box
    size: [40, 4, 40]
    align:
      y: {anchor: min, to: 0}
  - name: tube
    primitive: pipe
    outerRadius: 10
    innerRadius: 8
    height: 30
    segments: 64
    on: plate
`

func TestInspectCADThicknessSectionAndContacts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tube.cad.yaml")
	writeFile(t, path, tubeCAD)
	svg := filepath.Join(dir, "out", "tube.svg")

	code, stdout, stderr := runCapture(t, "inspect", path, "-thickness", "-min-wall", "0.003", "-section", "y=0.02", "-section-svg", svg, "-contacts", "-json")
	if code != ExitOK {
		t.Fatalf("inspect: exit %d, stderr=%s", code, stderr)
	}
	var doc inspectResult
	decodeOne(t, stdout, &doc)

	flat := 0.002 * math.Cos(math.Pi/64)
	tube := doc.Thickness["tube"]
	if math.Abs(tube.Min-flat) > 1e-5 || math.Abs(tube.P05-flat) > 1e-5 || tube.Thin == 0 {
		t.Errorf("tube thickness = %+v, want min and p05 ~%g with thin samples", tube, flat)
	}
	if plate := doc.Thickness["plate"]; math.Abs(plate.Min-0.004) > 1e-6 {
		t.Errorf("plate thickness = %+v, want min 0.004", plate)
	}

	// The cut through the tube is an annulus: an outer loop and a hole, area pi*(R^2-r^2) for the 64-gon.
	s := doc.Section
	ring := 0.5 * 64 * math.Sin(2*math.Pi/64) * (0.01*0.01 - 0.008*0.008)
	if s == nil || s.LoopCount != 2 || math.Abs(s.Area-ring) > 1e-6 || s.SVG != svg {
		t.Fatalf("section = %+v, want 2 loops of area %g", s, ring)
	}
	if s.Loops[0].Object != "tube" || s.Loops[0].Area <= 0 || s.Loops[1].Area >= 0 {
		t.Errorf("loops = %+v, want the outer loop then the hole", s.Loops)
	}
	if b := s.Bounds; b == nil || b.Min[0] != -0.01 || b.Max[0] != 0.01 || b.Min[1] != 0.02 || b.Max[2] != 0.01 {
		t.Errorf("section bounds = %+v", s.Bounds)
	}
	data, err := os.ReadFile(svg)
	if err != nil || !strings.Contains(string(data), `data-object="tube"`) || !strings.Contains(string(data), `fill-rule="evenodd"`) {
		t.Errorf("svg %s: %v\n%s", svg, err, data)
	}

	if c := doc.Contacts; c == nil || c.ContactPairs != 1 || c.Pairs[0].State != cadcore.ContactTouching {
		t.Errorf("contacts = %+v, want the tube touching the plate", c)
	}
}

func TestCheckCADMinWallOnPartLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tube.cad.yaml")
	writeFile(t, path, tubeCAD)

	if code, _, _ := runCapture(t, "check", path, "-min-wall", "0.0015"); code != ExitOK {
		t.Fatalf("check -min-wall 0.0015: exit %d, want 0", code)
	}
	code, stdout, _ := runCapture(t, "check", path, "-min-wall", "0.003")
	if code != ExitFailed {
		t.Fatalf("check -min-wall 0.003: exit %d, want 1\n%s", code, stdout)
	}
	// The tube is declared on line 10; the plate's 4 mm walls pass.
	if !strings.Contains(stdout, path+":10:5: error wall-too-thin: \"tube\" has a wall 1.998 mm thick") || strings.Contains(stdout, `"plate"`) {
		t.Fatalf("check output:\n%s", stdout)
	}
}

func TestCheckSculptMinWallOnPrimitiveLine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "slab.sculpt.yaml")
	writeFile(t, path, `version: 1
name: slab
resolution: 48
primitives:
  - shape: sphere
    pos: [0, 0.3, 0]
    radius: 0.2
  - shape: box
    pos: [0, 0, 0]
    size: [0.6, 0.02, 0.6]
`)
	code, stdout, _ := runCapture(t, "check", path, "-min-wall", "0.05")
	if code != ExitFailed || !strings.Contains(stdout, path+":8:5: error wall-too-thin") {
		t.Fatalf("check (exit %d):\n%s", code, stdout)
	}
}

func TestInspectAssemblyContactsOnPartLines(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "block.cad.yaml"), `version: 1
name: block
parts:
  - name: body
    primitive: box
    size: [1, 1, 1]
`)
	path := filepath.Join(dir, "pair.assembly.yaml")
	writeFile(t, path, `version: 1
name: pair
parts:
  - id: a
    cad: block.cad.yaml
  - id: b
    cad: block.cad.yaml
    pos: [0.9, 0.2, 0.2]
`)
	code, stdout, _ := runCapture(t, "inspect", path, "-contacts", "-json")
	var doc inspectResult
	decodeOne(t, stdout, &doc)
	if code != ExitOK || doc.Contacts == nil || doc.Contacts.IntersectingPairs != 1 || doc.Contacts.Pairs[0].PartA != "a" {
		t.Fatalf("inspect (exit %d): %+v", code, doc.Contacts)
	}
	code, stdout, _ = runCapture(t, "check", path, "-min-clearance", "0.01")
	if code != ExitFailed || !strings.Contains(stdout, path+":6:5: error parts-intersect: \"a\" and \"b\" intersect: a vertex lies 0.1 m deep") {
		t.Fatalf("check (exit %d):\n%s", code, stdout)
	}
}

func TestSpatialFlagValidation(t *testing.T) {
	dir := t.TempDir()
	cadPath := filepath.Join(dir, "tube.cad.yaml")
	writeFile(t, cadPath, tubeCAD)
	scenePath := filepath.Join(dir, "spatial.scene.yaml")
	writeFile(t, scenePath, spatialScene)
	for _, args := range [][]string{
		{"inspect", cadPath, "-render"},
		{"inspect", cadPath, "-nodes"},
		{"check", cadPath, "-anim-contacts"},
		{"inspect", scenePath, "-section", "w=1"},
		{"inspect", scenePath, "-section", "y"},
		{"inspect", scenePath, "-section-svg", "a.svg"},
		{"inspect", scenePath, "-near-gap", "-1"},
		{"check", scenePath, "-min-wall", "NaN"},
	} {
		if code, _, _ := runCapture(t, args...); code != ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", args, code)
		}
	}
}
