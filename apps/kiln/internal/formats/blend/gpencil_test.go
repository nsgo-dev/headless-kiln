package blend

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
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

// TestGreasePencilLayerSettingsMatchBlender reads the layer settings fixture (testdata/gen/make_gplayers_fixtures.py): the tint and radius offset, the parents and parent inverses, which put each point where Blender puts it in the world in rest pose, the holdout material, and a report of the masks, the blend mode and each visual effect by name.
func TestGreasePencilLayerSettingsMatchBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/gpencil/gplayers_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		World map[string]map[string][][3]float64 `json:"world"`
	}
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	sc := readFixture(t, "gpencil/gplayers_b52")
	var o *Object
	for _, ob := range sc.Objects {
		if ob.Name == "Layers" {
			o = ob
		}
	}
	if o == nil || o.GreasePencil == nil {
		t.Fatal("no Grease Pencil object Layers")
	}
	layers := map[string]*GreasePencilLayer{}
	for i := range o.GreasePencil.Layers {
		layers[o.GreasePencil.Layers[i].Name] = &o.GreasePencil.Layers[i]
	}
	tinted, onEmpty, onBone := layers["Tinted"], layers["OnEmpty"], layers["OnBone"]
	if tinted == nil || onEmpty == nil || onBone == nil {
		t.Fatalf("layers %v", layers)
	}
	if !nearAll(f64s(tinted.Tint[:]), []float64{0.9, 0.2, 0.1, 0.4}, 1e-6) || !near(float64(tinted.RadiusOffset), 0.015, 1e-6) {
		t.Errorf("Tinted: tint %v radius offset %v, want [0.9 0.2 0.1 0.4] 0.015", tinted.Tint, tinted.RadiusOffset)
	}
	if onEmpty.Parent == nil || onEmpty.Parent.Name != "Handle" || onEmpty.ParentBone != "" {
		t.Errorf("OnEmpty: parent %v bone %q, want Handle", onEmpty.Parent, onEmpty.ParentBone)
	}
	if onBone.Parent == nil || onBone.Parent.Name != "Rig" || onBone.ParentBone != "Tip" {
		t.Errorf("OnBone: parent %v bone %q, want Rig Tip", onBone.Parent, onBone.ParentBone)
	}
	for name, want := range g.World["rest"] {
		l := layers[name]
		w := l.World(o)
		var got [][3]float64
		for _, s := range o.GreasePencil.Drawings[l.At(1)].Strokes {
			for _, p := range s.Positions {
				got = append(got, w.Point([3]float64{float64(p[0]), float64(p[1]), float64(p[2])}))
			}
		}
		if len(got) != len(want) {
			t.Fatalf("%s: %d points, Blender %d", name, len(got), len(want))
		}
		for i := range want {
			if !nearAll(got[i][:], want[i][:], 1e-5) {
				t.Errorf("%s point %d: at %v in the world, Blender %v", name, i, got[i], want[i])
			}
		}
	}
	var cutter *Material
	for _, m := range o.Materials {
		if m != nil && m.Name == "Cutter" {
			cutter = m
		}
	}
	if cutter == nil || cutter.GreasePencil == nil || !cutter.GreasePencil.StrokeHoldout || !cutter.GreasePencil.FillHoldout {
		t.Errorf("Cutter: %+v, want stroke and fill holdouts", cutter)
	}
	if st := o.Materials[0].GreasePencil; st.StrokeHoldout || st.FillHoldout {
		t.Errorf("Ink: %+v, want no holdouts", st)
	}
	var reports []string
	for _, w := range sc.Warnings {
		if w.Kind == "grease_pencil" && w.Target == "Layers" {
			reports = append(reports, w.Detail)
		}
	}
	want := []string{
		"layer Masked is masked by Tinted (inverted), which is left out; the layer is drawn whole",
		"layer Multiply blends in Multiply mode, which is drawn as Regular",
	}
	for _, fx := range []string{"Blur Fx Blur", "Colorize Fx Colorize", "Flip Fx Flip", "Glow Fx Glow", "Pixelate Fx Pixel", "Rim Fx Rim", "Shadow Fx Shadow", "Swirl Fx Swirl", "Wave Distortion Fx Wave"} {
		kind, name, _ := strings.Cut(fx, " Fx ")
		want = append(want, "the "+kind+" effect Fx "+name+", which Blender draws over the object's strokes, is left out")
	}
	slices.Sort(reports)
	slices.Sort(want)
	if !slices.Equal(reports, want) {
		t.Errorf("reports:\n%s\nwant:\n%s", strings.Join(reports, "\n"), strings.Join(want, "\n"))
	}
}

func f64s(v []float32) []float64 {
	out := make([]float64, len(v))
	for i, x := range v {
		out[i] = float64(x)
	}
	return out
}
