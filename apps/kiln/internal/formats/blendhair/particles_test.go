package blendhair

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// TestStrandsMatchBlender grows the edited hair systems of testdata/hair_b52.blend and holds every strand to the path Blender draws, within 1e-4: Groom's on the cardinal spline and Fuzz's on the B-spline, on quads Blender reorders, triangles and the triangles of an n-gon, some with their root key moved off the face.
func TestStrandsMatchBlender(t *testing.T) {
	raw, err := os.ReadFile("testdata/hair_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string][][]float64
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	sc := readHair(t)
	scalp := object(t, sc, "Scalp")
	seen := 0
	for _, md := range scalp.Modifiers {
		s := ReadSystem(md)
		w, ok := want[s.Name]
		if !ok {
			continue
		}
		seen++
		if !s.Edited || !s.Hair || s.Render != RenderPath {
			t.Errorf("%s: edited %v, hair %v, render %d; want an edited hair system drawn as paths", s.Name, s.Edited, s.Hair, s.Render)
		}
		st := s.Strands(scalp.Mesh)
		if st.Skipped != 0 || len(st.Offsets)-1 != len(w) {
			t.Fatalf("%s: %d strands, %d skipped; want %d", s.Name, len(st.Offsets)-1, st.Skipped, len(w))
		}
		for c, path := range w {
			got := st.Positions[st.Offsets[c]:st.Offsets[c+1]]
			if len(got)*3 != len(path) {
				t.Errorf("%s strand %d: %d points, want %d", s.Name, c, len(got), len(path)/3)
				continue
			}
			for i, p := range got {
				for a := range 3 {
					if d := math.Abs(float64(p[a]) - path[i*3+a]); d > 1e-4 {
						t.Errorf("%s strand %d point %d: %v, want %v", s.Name, c, i, p, path[i*3:i*3+3])
						break
					}
				}
			}
		}
	}
	if seen != len(want) {
		t.Errorf("%d of %d systems found", seen, len(want))
	}
}

// TestReadSystemSettings reads what the systems of testdata/hair_b52.blend that kiln does not grow as Blender does are set to: hair never edited, an emitter, child hairs, hair dynamics and hair rendered as objects.
func TestReadSystemSettings(t *testing.T) {
	sc := readHair(t)
	got := map[string]*System{}
	for _, o := range sc.Objects {
		for _, md := range o.Modifiers {
			if s := ReadSystem(md); s != nil {
				got[s.Name] = s
			}
		}
	}
	for name, check := range map[string]func(s *System) bool{
		"Groom": func(s *System) bool {
			return s.Edited && s.Hair && !s.BSpline && s.Steps == 3 && len(s.Particles) == 60 && len(s.Particles[0].Keys) == 5
		},
		"Fuzz":   func(s *System) bool { return s.Edited && s.BSpline && s.Steps == 2 && s.Material == 1 },
		"Wild":   func(s *System) bool { return !s.Edited && s.Hair },
		"Sparks": func(s *System) bool { return !s.Hair },
		"Kids":   func(s *System) bool { return s.Edited && s.Children && !s.Dynamics },
		"Dyn":    func(s *System) bool { return s.Edited && s.Dynamics && !s.Children },
		"Tufts":  func(s *System) bool { return s.Edited && s.Render != RenderPath && s.Render != RenderNone },
		"Bent":   func(s *System) bool { return s.Edited && s.Render == RenderPath },
	} {
		if s := got[name]; s == nil || !check(s) {
			t.Errorf("%s: read %+v", name, s)
		}
	}
}

func readHair(t *testing.T) *blend.Scene {
	t.Helper()
	data, err := os.ReadFile("testdata/hair_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	return readBlend(t, data)
}

func readBlend(t *testing.T, data []byte) *blend.Scene {
	t.Helper()
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	return sc
}

func object(t *testing.T, sc *blend.Scene, name string) *blend.Object {
	t.Helper()
	for _, o := range sc.Objects {
		if o.Name == name {
			return o
		}
	}
	t.Fatalf("no object %s", name)
	return nil
}
