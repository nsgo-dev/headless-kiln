package clitests9

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// ownerSculpt is a body, a head and a beak, each named and in its own material, with the head and beak bound to a bone of their own.
const ownerSculpt = `version: 1
name: bird
resolution: 40
smoothness: 0.04
materials:
  - name: beak
    color: '#e0a020'
bones:
  - name: spine
    head: [0, 0, 0]
    tail: [0, 0.3, 0]
  - name: neck
    parent: spine
    head: [0, 0.3, 0]
    tail: [0, 0.5, 0]
primitives:
  - name: body
    shape: ellipsoid
    pos: [0, 0.15, 0]
    radii: [0.25, 0.18, 0.18]
    bone: spine
  - name: head
    shape: sphere
    pos: [0.2, 0.38, 0]
    radius: 0.11
    bone: neck
  - name: beak
    shape: capsule
    a: [0.28, 0.38, 0]
    b: [0.45, 0.34, 0]
    radius: 0.035
    radiusB: 0.015
    material: beak
    bone: neck
`

// TestSculptPreviewByPrimitive checks kiln sculpt -preview-by: the preview is coloured by owner (a 64x36 tolerant golden), the legend names every primitive with its line, its vertex shares sum to 1 and its screen centroids lie in the image, -json reports the same owners, and every view and a bad value or a missing -preview behave.
func TestSculptPreviewByPrimitive(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "bird.sculpt.yaml")
	clitest2.WriteFile(t, in, ownerSculpt)
	prev := filepath.Join(dir, "bird.png")
	code, st, stderr := clitest1.RunCapture(t, "sculpt", in, "-o", filepath.Join(dir, "bird.glb"), "-preview", prev, "-preview-by", "primitive", "-size", "64x36", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
	}
	var sr clicore.SculptResult
	clitest1.DecodeOne(t, st, &sr)
	if sr.Legend != filepath.Join(dir, "bird.legend.json") {
		t.Fatalf("legend = %q, want bird.legend.json next to the preview", sr.Legend)
	}
	raw, err := os.ReadFile(sr.Legend)
	if err != nil {
		t.Fatal(err)
	}
	var lg clibakemaps.SculptLegend
	if err := json.Unmarshal(raw, &lg); err != nil {
		t.Fatal(err)
	}
	wantLines := map[string]int{"primitives[0](body)": 17, "primitives[1](head)": 22, "primitives[2](beak)": 27}
	sum := 0.0
	for _, e := range lg.Owners {
		if wantLines[e.Name] != e.Line {
			t.Errorf("legend entry %+v, want line %d", e, wantLines[e.Name])
		}
		if e.ScreenCentroid[0] <= 0 || e.ScreenCentroid[0] >= 64 || e.ScreenCentroid[1] <= 0 || e.ScreenCentroid[1] >= 36 || e.Colour == "" {
			t.Errorf("legend entry %+v, want a colour and a centroid in the 64x36 image", e)
		}
		sum += e.VertexShare
	}
	if lg.By != "primitive" || len(lg.Owners) != 3 || math.Abs(sum-1) > 1e-5 {
		t.Errorf("legend = %+v, want three primitives whose shares sum to 1 (got %v)", lg, sum)
	}
	if len(sr.Owners) != 3 || sr.Owners[2].Name != "beak" || sr.Owners[2].Line != 27 || sr.Owners[2].VertexShare != lg.Owners[2].VertexShare {
		t.Errorf("owners = %+v, want the legend's shares by name and line", sr.Owners)
	}

	got := clitest1.ReadPNG(t, prev)
	path := filepath.Join("testdata", "golden", "sculpt-preview-by.png")
	if *clitest1.Update {
		if err := gametest.WritePNG(path, got); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("%v (go test ./internal/cli/... -run TestSculptPreviewByPrimitive -update writes it)", err)
	}
	gametest.AssertGoldenTolerant(t, path, got, clitest1.PixelTolerance)

	for by, want := range map[string]int{"group": 1, "material": 2, "bone": 2} {
		code, st, stderr := clitest1.RunCapture(t, "sculpt", in, "-o", filepath.Join(dir, by+".glb"), "-preview", filepath.Join(dir, by+".png"), "-preview-by", by, "-size", "64x36", "-json")
		if code != clicore.ExitOK {
			t.Fatalf("-preview-by %s: exit %d, stdout=%s stderr=%s", by, code, st, stderr)
		}
		raw, err := os.ReadFile(filepath.Join(dir, by+".legend.json"))
		if err != nil {
			t.Fatal(err)
		}
		var lg clibakemaps.SculptLegend
		if err := json.Unmarshal(raw, &lg); err != nil {
			t.Fatal(err)
		}
		if len(lg.Owners) != want {
			t.Errorf("-preview-by %s: legend %+v, want %d owners", by, lg.Owners, want)
		}
	}
	if code, _, _ := clitest1.RunCapture(t, "sculpt", in, "-o", filepath.Join(dir, "x.glb"), "-preview-by", "primitive"); code != clicore.ExitUsage {
		t.Errorf("-preview-by without -preview: exit %d, want a usage error", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "sculpt", in, "-o", filepath.Join(dir, "x.glb"), "-preview", prev, "-preview-by", "colour"); code != clicore.ExitUsage {
		t.Errorf("-preview-by colour: exit %d, want a usage error", code)
	}
}

// TestSculptLegendTagsUnnamed checks that a -preview-by legend labels unnamed primitives by their group or frame and shape, so the legend says what each colour is without a name in the file, while -json's owners keep the bare path.
func TestSculptLegendTagsUnnamed(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crest.sculpt.yaml")
	clitest2.WriteFile(t, in, `version: 1
resolution: 32
smoothness: 0.03
groups:
  - name: crest
frames:
  - {name: tail, pos: [0, 0, -0.3]}
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.3}
  - {shape: ellipsoid, pos: [0, 0.32, 0], radii: [0.04, 0.1, 0.08], group: crest}
  - {shape: capsule, frame: tail, a: [0, 0, 0], b: [0, 0.1, -0.15], radius: 0.05}
`)
	code, st, stderr := clitest1.RunCapture(t, "sculpt", in, "-o", filepath.Join(dir, "c.glb"), "-preview", filepath.Join(dir, "c.png"), "-preview-by", "primitive", "-size", "64x36", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
	}
	var sr clicore.SculptResult
	clitest1.DecodeOne(t, st, &sr)
	raw, err := os.ReadFile(sr.Legend)
	if err != nil {
		t.Fatal(err)
	}
	var lg clibakemaps.SculptLegend
	if err := json.Unmarshal(raw, &lg); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range lg.Owners {
		names = append(names, e.Name)
	}
	if want := []string{"primitives[0](sphere)", "primitives[1](crest.ellipsoid)", "primitives[2](tail.capsule)"}; !slices.Equal(names, want) {
		t.Errorf("legend names %q, want %q", names, want)
	}
	if len(sr.Owners) != 3 || sr.Owners[1].Field != "primitives[1]" || sr.Owners[1].Name != "" {
		t.Errorf("owners %+v, want bare paths and no names", sr.Owners)
	}
}

// TestSculptPreviewView checks kiln sculpt -view: front looks along -Z so the bird's beak lies right of its head and its head right of its body, right (and its alias side) sees the three in a column, az,el turns the studio camera so 32,22 is the default preview byte for byte, the legend records the view, and a bad view or a missing -preview is a usage error.
func TestSculptPreviewView(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "bird.sculpt.yaml")
	clitest2.WriteFile(t, in, ownerSculpt)
	run := func(name string, extra ...string) (clibakemaps.SculptLegend, []byte) {
		t.Helper()
		prev := filepath.Join(dir, name+".png")
		args := append([]string{"sculpt", in, "-o", filepath.Join(dir, name+".glb"), "-preview", prev, "-preview-by", "primitive", "-size", "64x36"}, extra...)
		if code, st, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("%v: exit %d, stdout=%s stderr=%s", extra, code, st, stderr)
		}
		raw, err := os.ReadFile(filepath.Join(dir, name+".legend.json"))
		if err != nil {
			t.Fatal(err)
		}
		var lg clibakemaps.SculptLegend
		if err := json.Unmarshal(raw, &lg); err != nil {
			t.Fatal(err)
		}
		png, err := os.ReadFile(prev)
		if err != nil {
			t.Fatal(err)
		}
		return lg, png
	}
	cx := func(lg clibakemaps.SculptLegend) (body, head, beak float64) {
		return lg.Owners[0].ScreenCentroid[0], lg.Owners[1].ScreenCentroid[0], lg.Owners[2].ScreenCentroid[0]
	}

	front, _ := run("front", "-view", "front")
	if body, head, beak := cx(front); front.View != "front" || !(body < head && head < beak) {
		t.Errorf("-view front: legend view %q, centroids x body %v head %v beak %v, want front and body < head < beak", front.View, body, head, beak)
	}
	right, rightPNG := run("right", "-view", "right")
	if body, head, beak := cx(right); math.Abs(body-beak) > 3 || math.Abs(head-beak) > 3 {
		t.Errorf("-view right: centroids x body %v head %v beak %v, want one column", body, head, beak)
	}
	if _, sidePNG := run("side", "-view", "side"); !slices.Equal(sidePNG, rightPNG) {
		t.Error("-view side differs from -view right")
	}
	_, defPNG := run("default")
	if _, orbitPNG := run("orbit", "-view", "32,22"); !slices.Equal(orbitPNG, defPNG) {
		t.Error("-view 32,22 differs from the default studio preview")
	}
	if _, turnedPNG := run("turned", "-view", "-60,10"); slices.Equal(turnedPNG, defPNG) {
		t.Error("-view -60,10 renders the default studio preview")
	}

	for _, args := range [][]string{
		{"-view", "front"},
		{"-preview", filepath.Join(dir, "x.png"), "-view", "diagonal"},
		{"-preview", filepath.Join(dir, "x.png"), "-view", "10,95"},
		{"-preview", filepath.Join(dir, "x.png"), "-view", "10,20,3"},
		{"-preview", filepath.Join(dir, "x.png"), "-view", "a,b"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"sculpt", in, "-o", filepath.Join(dir, "x.glb")}, args...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want a usage error", args, code)
		}
	}
}
