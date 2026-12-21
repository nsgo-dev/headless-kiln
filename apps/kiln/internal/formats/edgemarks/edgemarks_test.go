package edgemarks

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestEncodeParseRoundTrip(t *testing.T) {
	in := []Edge{
		{A: [3]float64{1, 0, 0}, B: [3]float64{0, 0, 0}, Mark: Mark{Crease: 0.5}},
		{A: [3]float64{0, 0, 0}, B: [3]float64{1, 0, 0}, Mark: Mark{Sharp: true}},
		{A: [3]float64{0, 1, 0}, B: [3]float64{0, 0, 0}, Mark: Mark{BevelWeight: 0.25}},
		{A: [3]float64{0, 2, 0}, B: [3]float64{0, 3, 0}},
	}
	data, err := Encode(in)
	if err != nil {
		t.Fatal(err)
	}
	f, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	want := []Edge{
		{A: [3]float64{0, 0, 0}, B: [3]float64{0, 1, 0}, Mark: Mark{BevelWeight: 0.25}},
		{A: [3]float64{0, 0, 0}, B: [3]float64{1, 0, 0}, Mark: Mark{Crease: 0.5, Sharp: true}},
	}
	if f.Version != Version || !reflect.DeepEqual(f.Edges, want) {
		t.Fatalf("round trip = %+v, want %+v", f.Edges, want)
	}
	again, err := Encode(f.Edges)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(data) {
		t.Fatalf("encoding is not canonical:\n%s\n%s", data, again)
	}
	if !strings.Contains(string(data), `"bevelWeight": 0.25`) {
		t.Fatalf("encoded sidecar lacks the documented key names:\n%s", data)
	}
}

func TestEncodeEmpty(t *testing.T) {
	data, err := Encode(nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"version\": 1,\n  \"edges\": []\n}\n"; string(data) != want {
		t.Fatalf("empty sidecar = %q, want %q", data, want)
	}
}

func TestParseRejects(t *testing.T) {
	for name, doc := range map[string]string{
		"version":   `{"version": 2, "edges": []}`,
		"unknown":   `{"version": 1, "edges": [], "extra": 1}`,
		"crease":    `{"version": 1, "edges": [{"a": [0,0,0], "b": [1,0,0], "crease": 1.5}]}`,
		"weight":    `{"version": 1, "edges": [{"a": [0,0,0], "b": [1,0,0], "bevelWeight": -0.1}]}`,
		"same ends": `{"version": 1, "edges": [{"a": [0,0,0], "b": [0,0,0], "sharp": true}]}`,
		"edge key":  `{"version": 1, "edges": [{"a": [0,0,0], "b": [1,0,0], "seam": true}]}`,
		"trailing":  `{"version": 1, "edges": []} {}`,
	} {
		if _, err := Parse([]byte(doc)); err == nil {
			t.Errorf("%s: Parse accepted %s", name, doc)
		}
	}
}

func TestReadIfExists(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join(dir, "cube.glb")
	if Path(model) != model+".edgemarks.json" {
		t.Fatalf("Path = %s", Path(model))
	}
	if f, err := ReadIfExists(Path(model)); f != nil || err != nil {
		t.Fatalf("missing sidecar = %v, %v; want nil, nil", f, err)
	}
	if err := os.WriteFile(Path(model), []byte(`{"version": 1}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if f, err := ReadIfExists(Path(model)); err != nil || f == nil || len(f.Edges) != 0 {
		t.Fatalf("empty sidecar = %v, %v", f, err)
	}
}

func TestMatch(t *testing.T) {
	coords := [][3]float64{{0, 0, 0}, {1, 0, 0}, {1, 1, 0}, {0, 1, 0}}
	edges := [][2]uint32{{0, 1}, {1, 2}, {2, 3}, {3, 0}, {0, 2}}
	marks := []Edge{
		// Off by far less than the tolerance, ends reversed.
		{A: [3]float64{1, 0, 0}, B: [3]float64{0, 0, 1e-6}, Mark: Mark{Crease: 1}},
		{A: [3]float64{0, 0, 0}, B: [3]float64{1, 0, 0}, Mark: Mark{Sharp: true}},
		// The diagonal 1-3 is not an edge.
		{A: [3]float64{1, 0, 0}, B: [3]float64{0, 1, 0}, Mark: Mark{Crease: 1}},
		// Too far from any vertex.
		{A: [3]float64{0, 0, 0}, B: [3]float64{0, 1.01, 0}, Mark: Mark{Crease: 1}},
	}
	got := Match(marks, coords, edges)
	want := map[[2]uint32]Mark{{0, 1}: {Crease: 1, Sharp: true}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Match = %v, want %v", got, want)
	}
	if e := Edges(coords, got); len(e) != 1 || e[0].A != coords[0] || e[0].B != coords[1] {
		t.Fatalf("Edges = %+v", e)
	}
}
