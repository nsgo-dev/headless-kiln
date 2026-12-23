package blendgpmod

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// golden is what testdata/gen/make_gpmod_fixtures.py records: the strokes Blender evaluates for each object, layer by layer.
type golden struct {
	Objects map[string][]struct {
		Name    string
		Strokes []struct {
			Cyclic      bool
			Material    int
			FillColor   []float64 `json:"fill_color"`
			FillOpacity float64   `json:"fill_opacity"`
			// Points are position, radius, opacity and vertex colour.
			Points [][]float64
		}
	}
}

func readFixture(t *testing.T, name string) (*blend.Scene, golden) {
	t.Helper()
	data, err := os.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var g golden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	data, err = os.ReadFile("testdata/" + name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	return sc, g
}

// compare checks the strokes Apply makes for every object of fixture name against Blender's within 1e-4, objects with a modifier blendgpmod does not evaluate only for a note on it. The objects named in noted, or their layers named object/layer, must have notes and are not compared; the others must have none.
func compare(t *testing.T, name string, noted ...string) {
	const tol = 1e-4
	sc, g := readFixture(t, name)
	for _, o := range sc.Objects {
		layers, ok := g.Objects[o.Name]
		if !ok || o.GreasePencil == nil {
			continue
		}
		t.Run(o.Name, func(t *testing.T) {
			for _, md := range o.Modifiers {
				if Modifiers[md.Kind] == nil {
					if _, notes := Apply(o, 0, o.GreasePencil.Drawings[0]); len(notes) == 0 {
						t.Errorf("no note for the %s modifier, which is not evaluated", md.Kind)
					}
					return
				}
			}
			for li, l := range o.GreasePencil.Layers {
				gl := layers[li]
				wantNotes := false
				for _, p := range noted {
					wantNotes = wantNotes || p == o.Name || p == o.Name+"/"+l.Name
				}
				d, notes := Apply(o, li, o.GreasePencil.Drawings[l.At(1)])
				if (len(notes) > 0) != wantNotes {
					t.Errorf("layer %s notes %q", l.Name, notes)
				}
				if wantNotes {
					continue
				}
				if len(d.Strokes) != len(gl.Strokes) {
					t.Fatalf("layer %s: %d strokes, Blender %d", l.Name, len(d.Strokes), len(gl.Strokes))
				}
				for si, s := range d.Strokes {
					gs := gl.Strokes[si]
					if len(s.Positions) != len(gs.Points) {
						t.Fatalf("layer %s stroke %d: %d points, Blender %d", l.Name, si, len(s.Positions), len(gs.Points))
					}
					if s.Cyclic != gs.Cyclic || s.Material != gs.Material {
						t.Errorf("layer %s stroke %d: cyclic %v material %d, Blender %v %d", l.Name, si, s.Cyclic, s.Material, gs.Cyclic, gs.Material)
					}
					if math.Abs(float64(s.FillOpacity)-gs.FillOpacity) > tol || !near(s.FillColor[:], gs.FillColor, tol) {
						t.Errorf("layer %s stroke %d: fill %v %v, Blender %v %v", l.Name, si, s.FillColor, s.FillOpacity, gs.FillColor, gs.FillOpacity)
					}
					for p, gp := range gs.Points {
						var c [4]float32
						if s.Colors != nil {
							c = s.Colors[p]
						}
						got := []float32{s.Positions[p][0], s.Positions[p][1], s.Positions[p][2], s.Radius[p], s.Opacity[p], c[0], c[1], c[2], c[3]}
						if !near(got, gp, tol) {
							t.Errorf("layer %s stroke %d point %d: %v, Blender %v", l.Name, si, p, got, gp)
							break
						}
					}
				}
			}
		})
	}
}

func near(got []float32, want []float64, tol float64) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if math.Abs(float64(got[i])-want[i]) > tol {
			return false
		}
	}
	return true
}

func TestModifiersMatchBlender(t *testing.T) {
	compare(t, "gpmod_b52", "OffsetRandom", "SmoothKeepShape", "Length", "LengthAbsolute", "LengthStraight/B", "LengthTrim/B", "LengthAbsoluteStraight/B", "EnvelopeDeform")
}

func TestLayerAndMaterialPass(t *testing.T) {
	sc, _ := readFixture(t, "gpmod_b52")
	for _, o := range sc.Objects {
		if o.GreasePencil == nil {
			continue
		}
		if p := o.GreasePencil.Layers[1].Pass; p != 2 {
			t.Errorf("layer B pass %d, want 2", p)
		}
		if p := o.Materials[1].GreasePencil.Pass; p != 3 {
			t.Errorf("material Paper pass %d, want 3", p)
		}
		return
	}
	t.Fatal("no Grease Pencil object")
}
