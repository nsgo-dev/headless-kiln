package blendgpmod

import (
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// golden is what testdata/gen/make_gpmod_fixtures.py records: the strokes Blender evaluates for each object, layer by layer.
type golden struct {
	Objects map[string][]goldenLayer
	// Frames are the frames objects are evaluated at other than 1.
	Frames map[string]float64
	// Keys are, for the objects with a Time Offset modifier, the frame of the key each layer shows at frames -2 to 25.
	Keys map[string][][]int
}

// goldenLayer is the strokes Blender evaluates for one layer.
type goldenLayer struct {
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

func readFixture(t *testing.T, name string) (*blend.Scene, golden) {
	t.Helper()
	return readFixtureFiles(t, name, name)
}

// readFixtureFiles is readFixture of a fixture whose golden, testdata/<goldenName>.json, is named apart from its file.
func readFixtureFiles(t *testing.T, name, goldenName string) (*blend.Scene, golden) {
	t.Helper()
	data, err := os.ReadFile("testdata/" + goldenName + ".json")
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
	t.Helper()
	compareFiles(t, name, name, noted...)
}

// compareFiles is compare of a fixture whose golden is named goldenName.
func compareFiles(t *testing.T, name, goldenName string, noted ...string) {
	const tol = 1e-4
	sc, g := readFixtureFiles(t, name, goldenName)
	for _, o := range sc.Objects {
		layers, ok := g.Objects[o.Name]
		if !ok || o.GreasePencil == nil {
			continue
		}
		t.Run(o.Name, func(t *testing.T) {
			for _, md := range o.Modifiers {
				if Modifiers[md.Kind] == nil {
					if _, notes := Apply(o, 0, o.GreasePencil.Drawings[0], Key{}); len(notes) == 0 {
						t.Errorf("no note for the %s modifier, which is not evaluated", md.Kind)
					}
					return
				}
			}
			frame := 1.0
			if f, ok := g.Frames[o.Name]; ok {
				frame = f
			}
			for li, l := range o.GreasePencil.Layers {
				// Blender evaluates no strokes for a hidden layer.
				gi := slices.IndexFunc(layers, func(g goldenLayer) bool { return g.Name == l.Name })
				if gi < 0 {
					if !l.Hidden {
						t.Errorf("layer %s: Blender evaluates no strokes", l.Name)
					}
					continue
				}
				gl := layers[gi]
				skip := false
				for _, p := range noted {
					skip = skip || p == o.Name || p == o.Name+"/"+l.Name
				}
				// Build may note that it is not animated, and Noise that its noise changes with the frame, and they are compared all the same.
				build := slices.ContainsFunc(o.Modifiers, func(md blend.Modifier) bool { return md.Kind == "greasepencilbuild" || md.Kind == "greasepencilnoise" })
				// The key shown at the frame, and the next one, which ends it.
				key := Key{Shown: true, Frame: frame, Start: l.Frames[0].Frame}
				for ki, k := range l.Frames {
					if float64(k.Frame) <= frame {
						key.Start, key.End = k.Frame, 0
						if ki+1 < len(l.Frames) {
							key.End = l.Frames[ki+1].Frame
						}
					}
				}
				d, notes := Apply(o, li, o.GreasePencil.Drawings[l.At(frame)], key)
				if (len(notes) > 0) != skip && !(build && !skip) {
					t.Errorf("layer %s notes %q", l.Name, notes)
				}
				if skip {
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
	compare(t, "gpmod_b52", "OffsetRandom", "SmoothKeepShape", "Length", "LengthAbsolute", "LengthStraight/B", "LengthTrim/B", "LengthAbsoluteStraight/B", "EnvelopeDeform", "ShrinkSmooth", "AngleZ", "BuildSpeedShrink")
}

// TestLayerAdjustmentsMatchBlender holds the strokes of blend's layer settings fixture (blend/testdata/gen/make_gplayers_fixtures.py) to Blender's: the Tinted layer's tint is mixed into its points' vertex colours and its fill colour, and its radius offset added to its radii.
func TestLayerAdjustmentsMatchBlender(t *testing.T) {
	compare(t, "../../blend/testdata/gpencil/gplayers_b52")
}

// TestLegacyConversionMatchesBlender holds the strokes of blend's legacy Grease Pencil fixture, saved by Blender 4.2 (blend/testdata/gen/make_gpencil2_fixtures.py), to those Blender 5.2 evaluates after converting it: the modifiers the conversion adds tint the Lines layer's strokes and fills and scale every radius by the thickness scale.
func TestLegacyConversionMatchesBlender(t *testing.T) {
	compareFiles(t, "../../blend/testdata/gpencil/gpencil2_b42", "../../blend/testdata/gpencil/gpencil2_b42_v3")
}

// TestTimeOffsetMatchesBlender checks the key each layer of the objects with a Time Offset modifier shows at every frame from -2 to 25 against Blender's.
func TestTimeOffsetMatchesBlender(t *testing.T) {
	sc, g := readFixture(t, "gpmod_b52")
	if len(g.Keys) == 0 {
		t.Fatal("no Time Offset objects in the fixture")
	}
	for _, o := range sc.Objects {
		want, ok := g.Keys[o.Name]
		if !ok {
			continue
		}
		for li, l := range o.GreasePencil.Layers {
			for i, key := range want[li] {
				f, notes := Frame(o, li, float64(i-2), sc.FrameStart, sc.FrameEnd)
				// TimeStack's second modifier is noted and left out.
				if (len(notes) > 0) != (o.Name == "TimeStack") {
					t.Errorf("%s: notes %q", o.Name, notes)
				}
				if o.Name == "TimeStack" {
					continue
				}
				got := -1
				for _, k := range l.Frames {
					if float64(k.Frame) <= f {
						got = k.Frame
					}
				}
				if got != key {
					t.Errorf("%s layer %s frame %d: key %d, Blender %d", o.Name, l.Name, i-2, got, key)
				}
			}
		}
	}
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
