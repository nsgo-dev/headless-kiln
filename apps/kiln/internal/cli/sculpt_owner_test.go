package cli

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/gametest"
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
	writeFile(t, in, ownerSculpt)
	prev := filepath.Join(dir, "bird.png")
	code, st, stderr := runCapture(t, "sculpt", in, "-o", filepath.Join(dir, "bird.glb"), "-preview", prev, "-preview-by", "primitive", "-size", "64x36", "-json")
	if code != ExitOK {
		t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
	}
	var sr sculptResult
	decodeOne(t, st, &sr)
	if sr.Legend != filepath.Join(dir, "bird.legend.json") {
		t.Fatalf("legend = %q, want bird.legend.json next to the preview", sr.Legend)
	}
	raw, err := os.ReadFile(sr.Legend)
	if err != nil {
		t.Fatal(err)
	}
	var lg sculptLegend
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

	got := readPNG(t, prev)
	path := filepath.Join("testdata", "golden", "sculpt-preview-by.png")
	if *update {
		if err := gametest.WritePNG(path, got); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("%v (go test ./internal/cli -run TestSculptPreviewByPrimitive -update writes it)", err)
	}
	gametest.AssertGoldenTolerant(t, path, got, pixelTolerance)

	for by, want := range map[string]int{"group": 1, "material": 2, "bone": 2} {
		code, st, stderr := runCapture(t, "sculpt", in, "-o", filepath.Join(dir, by+".glb"), "-preview", filepath.Join(dir, by+".png"), "-preview-by", by, "-size", "64x36", "-json")
		if code != ExitOK {
			t.Fatalf("-preview-by %s: exit %d, stdout=%s stderr=%s", by, code, st, stderr)
		}
		raw, err := os.ReadFile(filepath.Join(dir, by+".legend.json"))
		if err != nil {
			t.Fatal(err)
		}
		var lg sculptLegend
		if err := json.Unmarshal(raw, &lg); err != nil {
			t.Fatal(err)
		}
		if len(lg.Owners) != want {
			t.Errorf("-preview-by %s: legend %+v, want %d owners", by, lg.Owners, want)
		}
	}
	if code, _, _ := runCapture(t, "sculpt", in, "-o", filepath.Join(dir, "x.glb"), "-preview-by", "primitive"); code != ExitUsage {
		t.Errorf("-preview-by without -preview: exit %d, want a usage error", code)
	}
	if code, _, _ := runCapture(t, "sculpt", in, "-o", filepath.Join(dir, "x.glb"), "-preview", prev, "-preview-by", "colour"); code != ExitUsage {
		t.Errorf("-preview-by colour: exit %d, want a usage error", code)
	}
}

// TestSculptLegendTagsUnnamed checks that a -preview-by legend labels unnamed primitives by their group or frame and shape, so the legend says what each colour is without a name in the file, while -json's owners keep the bare path.
func TestSculptLegendTagsUnnamed(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crest.sculpt.yaml")
	writeFile(t, in, `version: 1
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
	code, st, stderr := runCapture(t, "sculpt", in, "-o", filepath.Join(dir, "c.glb"), "-preview", filepath.Join(dir, "c.png"), "-preview-by", "primitive", "-size", "64x36", "-json")
	if code != ExitOK {
		t.Fatalf("kiln sculpt: exit %d, stdout=%s stderr=%s", code, st, stderr)
	}
	var sr sculptResult
	decodeOne(t, st, &sr)
	raw, err := os.ReadFile(sr.Legend)
	if err != nil {
		t.Fatal(err)
	}
	var lg sculptLegend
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
