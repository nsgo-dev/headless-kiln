package sceneuvlscm

import (
	"errors"
	"strings"
	"testing"
)

func TestParseUVSeams(t *testing.T) {
	files := map[string]string{
		"cube.json": `{"edges": [[2, 3], [[0, 0.5, 1], [1, 0.5, 1]]]}`,
		"cut.txt":   "# a seam\n0 1\n\n0.5, 0, 0  0.5 1 0 # trailing\n",
		"bad.txt":   "0 1 2\n",
		"mixed":     `[[0, [1, 2, 3]]]`,
		"neg":       `[[0, -1]]`,
		"empty":     "# nothing\n",
	}
	read := func(name string) ([]byte, error) {
		if s, ok := files[name]; ok {
			return []byte(s), nil
		}
		return nil, errors.New("no such file")
	}

	spec, err := ParseUVSeams("", read)
	if err != nil || spec.Mode != UVSeamAuto || spec.Explicit() {
		t.Fatalf("empty list = %+v, %v; want auto with no explicit sources", spec, err)
	}
	spec, err = ParseUVSeams("material, keep", read)
	if err != nil || spec.Mode != "" || !spec.Material || !spec.Keep {
		t.Fatalf("material,keep = %+v, %v; want no angle mode", spec, err)
	}
	spec, err = ParseUVSeams("SHARP,vgroup:Spine,vgroup:color:r,edges:cube.json,edges:cut.txt,vgroup:Spine", read)
	if err != nil {
		t.Fatal(err)
	}
	if spec.Mode != UVSeamSharp || len(spec.VGroups) != 2 || spec.VGroups[0] != "Spine" || spec.VGroups[1] != "color:r" {
		t.Fatalf("spec = %+v", spec)
	}
	if len(spec.Edges) != 2 || len(spec.Edges[0].Edges) != 2 || len(spec.Edges[1].Edges) != 2 {
		t.Fatalf("edges = %+v", spec.Edges)
	}
	if e := spec.Edges[0].Edges[0]; e.ByPos || e.Index != [2]int{2, 3} {
		t.Errorf("JSON index edge = %+v", e)
	}
	if e := spec.Edges[0].Edges[1]; !e.ByPos || e.Pos != [2][3]float64{{0, 0.5, 1}, {1, 0.5, 1}} {
		t.Errorf("JSON position edge = %+v", e)
	}
	if e := spec.Edges[1].Edges[1]; !e.ByPos || e.Pos != [2][3]float64{{0.5, 0, 0}, {0.5, 1, 0}} {
		t.Errorf("text position edge = %+v", e)
	}

	for _, bad := range []string{"auto,sharp", "bogus", "vgroup:", "edges:", "edges:missing", "edges:bad.txt", "edges:mixed", "edges:neg", "edges:empty", "material:x"} {
		if _, err := ParseUVSeams(bad, read); err == nil {
			t.Errorf("ParseUVSeams(%q) accepted it", bad)
		} else if !strings.Contains(err.Error(), "seam") && !strings.Contains(err.Error(), "edges") {
			t.Errorf("ParseUVSeams(%q) error %q does not name the seam list", bad, err)
		}
	}
}
