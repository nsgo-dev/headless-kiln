package blend

import (
	"encoding/json"
	"os"
	"testing"
)

// gpGolden is what testdata/gen/make_gpencil_fixtures.py records of the Grease Pencil object through bpy.
type gpGolden struct {
	Materials map[string]struct {
		Stroke    bool       `json:"stroke"`
		Fill      bool       `json:"fill"`
		Color     [4]float64 `json:"color"`
		FillColor [4]float64 `json:"fill_color"`
	} `json:"materials"`
	Layers []struct {
		Name        string        `json:"name"`
		Hide        bool          `json:"hide"`
		Opacity     float64       `json:"opacity"`
		Translation [3]float64    `json:"translation"`
		Rotation    [3]float64    `json:"rotation"`
		Scale       [3]float64    `json:"scale"`
		Matrix      [4][4]float64 `json:"matrix"`
		Shown       []int         `json:"shown"`
		Frames      []struct {
			Frame   int `json:"frame"`
			Strokes []struct {
				Cyclic      bool       `json:"cyclic"`
				Material    int        `json:"material"`
				FillColor   [4]float64 `json:"fill_color"`
				FillOpacity float64    `json:"fill_opacity"`
				Points      []struct {
					Position [3]float64 `json:"position"`
					Radius   float64    `json:"radius"`
					Opacity  float64    `json:"opacity"`
					Color    [4]float64 `json:"color"`
				} `json:"points"`
			} `json:"strokes"`
		} `json:"frames"`
	} `json:"layers"`
}

// TestGreasePencilMatchesBlender holds the Grease Pencil object's layers, keys, strokes, points and materials to what bpy reports of them.
func TestGreasePencilMatchesBlender(t *testing.T) {
	const tol = 1e-6
	data, err := os.ReadFile("testdata/gpencil/gpencil_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g gpGolden
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	sc := readFixture(t, "gpencil/gpencil_b52")
	for _, w := range sc.Warnings {
		t.Errorf("warning: %+v", w)
	}
	var o *Object
	for _, ob := range sc.Objects {
		if ob.Name == "Drawing" {
			o = ob
		}
	}
	if o == nil || o.GreasePencil == nil {
		t.Fatal("no Grease Pencil object Drawing")
	}
	gp := o.GreasePencil
	if len(o.Materials) != 2 || o.Materials[0].Name != "Ink" || o.Materials[1].Name != "Paper" {
		t.Fatalf("material slots %v, want [Ink Paper]", o.Materials)
	}
	for _, m := range o.Materials {
		want, st := g.Materials[m.Name], m.GreasePencil
		if st == nil {
			t.Fatalf("%s: no Grease Pencil settings", m.Name)
		}
		if st.Stroke != want.Stroke || st.Fill != want.Fill || !nearAll(f64s(st.Color[:]), want.Color[:], tol) || !nearAll(f64s(st.FillColor[:]), want.FillColor[:], tol) {
			t.Errorf("%s: %+v, want %+v", m.Name, *st, want)
		}
	}
	if len(gp.Layers) != len(g.Layers) {
		t.Fatalf("%d layers, want %d", len(gp.Layers), len(g.Layers))
	}
	for li, wl := range g.Layers {
		l := gp.Layers[li]
		if l.Name != wl.Name || l.Hidden != wl.Hide || !near(float64(l.Opacity), wl.Opacity, tol) {
			t.Errorf("layer %d: %s hidden %v opacity %v, want %s %v %v", li, l.Name, l.Hidden, l.Opacity, wl.Name, wl.Hide, wl.Opacity)
		}
		if !nearAll(f64s(l.Translation[:]), wl.Translation[:], tol) || !nearAll(f64s(l.Rotation[:]), wl.Rotation[:], tol) || !nearAll(f64s(l.Scale[:]), wl.Scale[:], tol) {
			t.Errorf("%s: transform %v %v %v, want %v %v %v", l.Name, l.Translation, l.Rotation, l.Scale, wl.Translation, wl.Rotation, wl.Scale)
		}
		for row := range 4 {
			for col := range 4 {
				if !near(l.Matrix[col*4+row], wl.Matrix[row][col], 1e-6) {
					t.Errorf("%s: matrix %v, want %v", l.Name, l.Matrix, wl.Matrix)
					row, col = 4, 4
				}
			}
		}
		for frame, key := range wl.Shown {
			d := l.At(float64(frame))
			want := -1
			for ki, k := range l.Frames {
				if k.Frame == key {
					want = l.Frames[ki].Drawing
				}
			}
			if d != want {
				t.Errorf("%s at frame %d shows drawing %d, want %d (key %d)", l.Name, frame, d, want, key)
			}
		}
		if len(l.Frames) != len(wl.Frames) {
			t.Fatalf("%s: %d keys, want %d", l.Name, len(l.Frames), len(wl.Frames))
		}
		for fi, wf := range wl.Frames {
			k := l.Frames[fi]
			if k.Frame != wf.Frame || k.Drawing < 0 || gp.Drawings[k.Drawing] == nil {
				t.Fatalf("%s: key %d at %d drawing %d, want frame %d", l.Name, fi, k.Frame, k.Drawing, wf.Frame)
			}
			strokes := gp.Drawings[k.Drawing].Strokes
			if len(strokes) != len(wf.Strokes) {
				t.Fatalf("%s@%d: %d strokes, want %d", l.Name, wf.Frame, len(strokes), len(wf.Strokes))
			}
			for si, ws := range wf.Strokes {
				s := strokes[si]
				if s.Cyclic != ws.Cyclic || s.Material != ws.Material || s.Type != CurvePoly || !nearAll(f64s(s.FillColor[:]), ws.FillColor[:], tol) || !near(float64(s.FillOpacity), ws.FillOpacity, tol) {
					t.Errorf("%s@%d stroke %d: cyclic %v material %d type %d fill %v %v, want %v %d %d %v %v", l.Name, wf.Frame, si, s.Cyclic, s.Material, s.Type, s.FillColor, s.FillOpacity, ws.Cyclic, ws.Material, CurvePoly, ws.FillColor, ws.FillOpacity)
				}
				if len(s.Positions) != len(ws.Points) {
					t.Fatalf("%s@%d stroke %d: %d points, want %d", l.Name, wf.Frame, si, len(s.Positions), len(ws.Points))
				}
				for pi, wp := range ws.Points {
					var c [4]float32
					if s.Colors != nil {
						c = s.Colors[pi]
					}
					if !nearAll(f64s(s.Positions[pi][:]), wp.Position[:], tol) || !near(float64(s.Radius[pi]), wp.Radius, tol) || !near(float64(s.Opacity[pi]), wp.Opacity, tol) || !nearAll(f64s(c[:]), wp.Color[:], tol) {
						t.Errorf("%s@%d stroke %d point %d: %v r %v a %v c %v, want %+v", l.Name, wf.Frame, si, pi, s.Positions[pi], s.Radius[pi], s.Opacity[pi], c, wp)
					}
				}
			}
		}
	}
}

func f64s(v []float32) []float64 {
	out := make([]float64, len(v))
	for i, x := range v {
		out[i] = float64(x)
	}
	return out
}
