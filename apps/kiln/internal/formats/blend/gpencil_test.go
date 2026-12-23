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

// gp2Golden is what testdata/gen/make_gpencil2_fixtures.py records of what Blender 5.2 converts the legacy Grease Pencil file to.
type gp2Golden struct {
	Materials map[string]struct {
		Stroke    bool       `json:"stroke"`
		Fill      bool       `json:"fill"`
		Color     [4]float64 `json:"color"`
		FillColor [4]float64 `json:"fill_color"`
	} `json:"materials"`
	Depth3D      bool     `json:"depth3d"`
	VertexGroups []string `json:"vertex_groups"`
	Layers       []struct {
		Name          string        `json:"name"`
		Hide          bool          `json:"hide"`
		Opacity       float64       `json:"opacity"`
		Translation   [3]float64    `json:"translation"`
		Rotation      [3]float64    `json:"rotation"`
		Scale         [3]float64    `json:"scale"`
		Matrix        [4][4]float64 `json:"matrix"`
		ParentInverse [4][4]float64 `json:"parent_inverse"`
		Parent        string        `json:"parent"`
		ParentBone    string        `json:"parent_bone"`
		PassIndex     int           `json:"pass_index"`
		Frames        []struct {
			Frame   int `json:"frame"`
			Strokes []struct {
				Cyclic      bool       `json:"cyclic"`
				Material    int        `json:"material"`
				FillColor   [4]float64 `json:"fill_color"`
				FillOpacity float64    `json:"fill_opacity"`
				InitTime    float64    `json:"init_time"`
				Points      []struct {
					Position  [3]float64 `json:"position"`
					Radius    float64    `json:"radius"`
					Opacity   float64    `json:"opacity"`
					Color     [4]float64 `json:"color"`
					DeltaTime float64    `json:"delta_time"`
				} `json:"points"`
			} `json:"strokes"`
		} `json:"frames"`
	} `json:"layers"`
	World map[string]map[string][][3]float64 `json:"world"`
}

// TestGreasePencil2MatchesConversion reads the legacy Grease Pencil fixture, saved by Blender 4.2 (testdata/gen/make_gpencil2_fixtures.py), to match what Blender 5.2 converts it to: its materials, layers, keys, strokes and points, the parents, which put each point where 5.2 puts it in the world in rest pose, the tints and thickness scale the conversion turns into modifiers, and reports of the masks, the blend mode, the thickness change, the legacy modifier and the visual effect.
func TestGreasePencil2MatchesConversion(t *testing.T) {
	const tol = 1e-6
	var g gp2Golden
	data, err := os.ReadFile("testdata/gpencil/gpencil2_b42_v3.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	var old struct {
		PixelFactor float64 `json:"pixel_factor"`
		Layers      []struct {
			TintColor  [3]float64 `json:"tint_color"`
			TintFactor float64    `json:"tint_factor"`
		} `json:"layers"`
	}
	if data, err = os.ReadFile("testdata/gpencil/gpencil2_b42.json"); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &old); err != nil {
		t.Fatal(err)
	}
	sc := readFixture(t, "gpencil/gpencil2_b42")
	var o *Object
	for _, ob := range sc.Objects {
		if ob.Name == "Drawing2" {
			o = ob
		}
	}
	if o == nil || o.GreasePencil == nil {
		t.Fatal("no Grease Pencil object Drawing2")
	}
	gp := o.GreasePencil
	if gp.Depth3D != g.Depth3D || len(o.Materials) != 2 || o.Materials[0].Name != "Ink" || o.Materials[1].Name != "Paper" || !slices.Equal(gp.Drawings[0].VertexGroups, g.VertexGroups) {
		t.Errorf("depth 3D %v, materials %v, vertex groups %v; want %v, [Ink Paper], %v", gp.Depth3D, o.Materials, gp.Drawings[0].VertexGroups, g.Depth3D, g.VertexGroups)
	}
	for _, m := range o.Materials {
		want, st := g.Materials[m.Name], m.GreasePencil
		if st == nil || st.Stroke != want.Stroke || st.Fill != want.Fill || !nearAll(f64s(st.Color[:]), want.Color[:], tol) || !nearAll(f64s(st.FillColor[:]), want.FillColor[:], tol) {
			t.Errorf("%s: %+v, want %+v", m.Name, st, want)
		}
	}
	if gp.Legacy == nil || !near(float64(gp.Legacy.ThicknessScale), old.PixelFactor, tol) || len(gp.Legacy.Tints) != len(old.Layers) {
		t.Fatalf("legacy %+v, want thickness scale %v and %d tints", gp.Legacy, old.PixelFactor, len(old.Layers))
	}
	if len(gp.Layers) != len(g.Layers) {
		t.Fatalf("%d layers, want %d", len(gp.Layers), len(g.Layers))
	}
	for li, wl := range g.Layers {
		l := gp.Layers[li]
		ot := old.Layers[li]
		if !nearAll(f64s(gp.Legacy.Tints[li][:]), append(ot.TintColor[:], ot.TintFactor), tol) {
			t.Errorf("%s: tint %v, Blender 4.2 %v %v", wl.Name, gp.Legacy.Tints[li], ot.TintColor, ot.TintFactor)
		}
		if l.Name != wl.Name || l.Hidden != wl.Hide || !near(float64(l.Opacity), wl.Opacity, tol) || l.Pass != wl.PassIndex {
			t.Errorf("layer %d: %s hidden %v opacity %v pass %d, want %s %v %v %d", li, l.Name, l.Hidden, l.Opacity, l.Pass, wl.Name, wl.Hide, wl.Opacity, wl.PassIndex)
		}
		if !nearAll(f64s(l.Translation[:]), wl.Translation[:], tol) || !nearAll(f64s(l.Rotation[:]), wl.Rotation[:], tol) || !nearAll(f64s(l.Scale[:]), wl.Scale[:], tol) {
			t.Errorf("%s: transform %v %v %v, want %v %v %v", l.Name, l.Translation, l.Rotation, l.Scale, wl.Translation, wl.Rotation, wl.Scale)
		}
		parent := ""
		if l.Parent != nil {
			parent = l.Parent.Name
		}
		if parent != wl.Parent || l.ParentBone != wl.ParentBone {
			t.Errorf("%s: parent %q bone %q, want %q %q", l.Name, parent, l.ParentBone, wl.Parent, wl.ParentBone)
		}
		for row := range 4 {
			for col := range 4 {
				if !near(l.Matrix[col*4+row], wl.Matrix[row][col], 1e-6) || !near(l.ParentInverse[col*4+row], wl.ParentInverse[row][col], 1e-6) {
					t.Errorf("%s: matrix %v parent inverse %v, want %v %v", l.Name, l.Matrix, l.ParentInverse, wl.Matrix, wl.ParentInverse)
					row, col = 4, 4
				}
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
			d := gp.Drawings[k.Drawing]
			if len(d.Strokes) != len(wf.Strokes) {
				t.Fatalf("%s@%d: %d strokes, want %d", l.Name, wf.Frame, len(d.Strokes), len(wf.Strokes))
			}
			for si, ws := range wf.Strokes {
				s := d.Strokes[si]
				if s.Cyclic != ws.Cyclic || s.Material != ws.Material || s.Type != CurvePoly || !nearAll(f64s(s.FillColor[:]), ws.FillColor[:], tol) || !near(float64(s.FillOpacity), ws.FillOpacity, tol) || !near(float64(s.InitTime), ws.InitTime, tol) {
					t.Errorf("%s@%d stroke %d: %+v, want %+v", l.Name, wf.Frame, si, s, ws)
				}
				if len(s.Positions) != len(ws.Points) || int(d.CurveOffsets[si+1]-d.CurveOffsets[si]) != len(ws.Points) {
					t.Fatalf("%s@%d stroke %d: %d points, want %d", l.Name, wf.Frame, si, len(s.Positions), len(ws.Points))
				}
				for pi, wp := range ws.Points {
					if !nearAll(f64s(s.Positions[pi][:]), wp.Position[:], tol) || !near(float64(s.Radius[pi]), wp.Radius, tol) || !near(float64(s.Opacity[pi]), wp.Opacity, tol) || !nearAll(f64s(s.Colors[pi][:]), wp.Color[:], tol) || !near(float64(s.DeltaTime[pi]), wp.DeltaTime, tol) {
						t.Errorf("%s@%d stroke %d point %d: %v r %v a %v c %v t %v, want %+v", l.Name, wf.Frame, si, pi, s.Positions[pi], s.Radius[pi], s.Opacity[pi], s.Colors[pi], s.DeltaTime[pi], wp)
					}
				}
			}
		}
	}
	for name, want := range g.World["rest"] {
		i := slices.IndexFunc(gp.Layers, func(l GreasePencilLayer) bool { return l.Name == name })
		l := &gp.Layers[i]
		w := l.World(o)
		var got [][3]float64
		for _, s := range gp.Drawings[l.At(1)].Strokes {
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
	reports := map[string][]string{}
	for _, w := range sc.Warnings {
		reports[w.Target] = append(reports[w.Target], w.Kind+": "+w.Detail)
	}
	for target, want := range map[string][]string{
		"Drawing2": {
			"grease_pencil: layer Lines's thickness change of 7 pixels is left out, as Blender 4.3 and later leave it out when they convert the file",
			"grease_pencil: layer Masked blends in Multiply mode, which is drawn as Regular",
			"grease_pencil: layer Masked is masked by Lines (inverted), which is left out; the layer is drawn whole",
		},
		"Modded2": {
			"grease_pencil: layer Lines's thickness change of 7 pixels is left out, as Blender 4.3 and later leave it out when they convert the file",
			"grease_pencil: layer Masked blends in Multiply mode, which is drawn as Regular",
			"grease_pencil: layer Masked is masked by Lines (inverted), which is left out; the layer is drawn whole",
			"grease_pencil: the Blur effect Soft, which Blender draws over the object's strokes, is left out",
			"modifier: the legacy Thickness modifier Thicker is left out; open and save the file in Blender 4.3 or later to convert it",
		},
	} {
		got := reports[target]
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("%s reports:\n%s\nwant:\n%s", target, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
}
