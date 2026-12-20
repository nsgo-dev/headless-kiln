package portrait

import (
	"image"
	"image/color"
	"maps"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/vn"
)

// TestPresetFamilies binds each preset to a model's VRM expressions before its ARKit shapes, and to ARKit before the kiln morph facial pack, never two families at once.
func TestPresetFamilies(t *testing.T) {
	vrm := []string{"happy", "angry", "sad", "surprised", "blink", "blinkLeft", "relaxed"}
	both := append(append([]string{}, vrm...), scenecore1.ARKitShapeNames...)
	facial := []string{"blink_l", "blink_r", "jaw_open", "smile", "frown", "brow_up", "brow_down", "mouth_o"}
	for _, tc := range []struct {
		preset  string
		targets []string
		family  string
		want    map[string]float64
	}{
		{"smile", both, "vrm", map[string]float64{"happy": 1}},
		{"smile", scenecore1.ARKitShapeNames, "arkit", map[string]float64{"mouthSmileLeft": 1, "mouthSmileRight": 1, "cheekSquintLeft": 0.6, "cheekSquintRight": 0.6, "eyeSquintLeft": 0.5, "eyeSquintRight": 0.5}},
		{"blink", scenecore1.ARKitShapeNames, "arkit", map[string]float64{"eyeBlinkLeft": 1, "eyeBlinkRight": 1}},
		{"angry", facial, "facial", map[string]float64{"brow_down": 1, "frown": 0.6}},
		{"surprised", []string{"brow_up", "jaw_open"}, "facial", map[string]float64{"brow_up": 1, "jaw_open": 0.4}},
		{"wink", facial, "facial", map[string]float64{"blink_l": 1}},
		{"neutral", both, "", map[string]float64{}},
		{"sad", []string{"unrelated"}, "", map[string]float64{}},
	} {
		got, fam := PresetWeights(tc.preset, tc.targets)
		if fam != tc.family || !maps.Equal(got, tc.want) {
			t.Errorf("%s: %s %v, want %s %v", tc.preset, fam, got, tc.family, tc.want)
		}
	}
	for _, p := range Presets() {
		if !IsPreset(p) {
			t.Errorf("%s is listed but not a preset", p)
		}
	}
}

// TestBind layers an expression's weights over its preset and refuses names the model lacks.
func TestBind(t *testing.T) {
	targets := []string{"smile", "brow_up", "jaw_open"}
	b, err := Bind(Expression{Name: "grin", Preset: "smile", Weights: map[string]float64{"brow_up": 0.5, "smile": 0.8}}, targets)
	if err != nil || b.Family != "facial" || !maps.Equal(b.Weights, map[string]float64{"smile": 0.8, "brow_up": 0.5}) {
		t.Fatalf("grin: %v %+v", err, b)
	}
	if b, err := Bind(Expression{Name: "smile"}, targets); err != nil || b.Weights["smile"] != 1 {
		t.Fatalf("smile by name: %v %+v", err, b)
	}
	if b, err := Bind(Expression{Name: "custom", Weights: map[string]float64{"jaw_open": 1}}, targets); err != nil || b.Family != "" {
		t.Fatalf("weights alone: %v %+v", err, b)
	}
	if _, err := Bind(Expression{Name: "angry"}, targets); err == nil || !strings.Contains(err.Error(), "finds none") {
		t.Fatalf("angry without brows: %v", err)
	}
	if _, err := Bind(Expression{Name: "x", Weights: map[string]float64{"eyeBlinkLeft": 1}}, targets); err == nil || !strings.Contains(err.Error(), `no morph target "eyeBlinkLeft"`) {
		t.Fatalf("missing target: %v", err)
	}
}

// TestEyeLookWeights turns the eyes through VRM's look expressions when the model has them, else ARKit's eyeLook shapes.
func TestEyeLookWeights(t *testing.T) {
	got := EyeLookWeights(Turn{Yaw: 15, Pitch: -45}, scenecore1.ARKitShapeNames)
	want := map[string]float64{"eyeLookOutLeft": 0.5, "eyeLookInRight": 0.5, "eyeLookDownLeft": 1, "eyeLookDownRight": 1}
	if !maps.Equal(got, want) {
		t.Errorf("arkit look %v, want %v", got, want)
	}
	got = EyeLookWeights(Turn{Yaw: -30}, append([]string{"lookRight"}, scenecore1.ARKitShapeNames...))
	if !maps.Equal(got, map[string]float64{"lookRight": 1}) {
		t.Errorf("vrm look %v", got)
	}
}

// TestParse reads the example of kiln spec portrait and refuses the mistakes the schema forbids.
func TestParse(t *testing.T) {
	f, err := Format()
	if err != nil {
		t.Fatal(err)
	}
	pf, err := Parse("example.portrait.yaml", []byte(f.Example))
	if err != nil {
		t.Fatal(err)
	}
	if len(pf.Characters) != 2 || len(pf.CharacterExpressions(1)) != 3 || pf.Expressions[2].Head.Roll != 6 {
		t.Fatalf("example %+v", pf)
	}
	defaults := (&File{Version: 1, Characters: []Character{{ID: "a", Model: "a.glb"}}}).CharacterExpressions(0)
	if len(defaults) != len(DefaultPresets) || defaults[0].Name != "neutral" {
		t.Fatalf("defaults %v", defaults)
	}
	for _, tc := range []struct{ doc, want string }{
		{"", "empty"},
		{"version: 2\n", "version"},
		{"version: 1\nexpresions: []\n", "expresions"},
		{"version: 1\nexpressions:\n  - {name: grimace}\n", `"grimace" is no preset`},
		{"version: 1\nexpressions:\n  - {name: a, preset: grimace}\n", `unknown preset "grimace"`},
		{"version: 1\nexpressions:\n  - {name: smile}\n  - {name: smile}\n", "given twice"},
		{"version: 1\nexpressions:\n  - {name: bad name}\n", "letters, digits"},
		{"version: 1\nexpressions:\n  - {name: a, weights: {x: 5}}\n", "within ±2"},
		{"version: 1\nexpressions:\n  - {name: a, head: {yaw: 90}}\n", "within ±60"},
		{"version: 1\nexpressions:\n  - {name: a, eyes: {roll: 3}}\n", "eyes take only yaw and pitch"},
		{"version: 1\ncharacters:\n  - {id: a}\n", "model"},
		{"version: 1\ncharacters:\n  - {id: a, model: a.glb}\n  - {id: a, model: b.glb}\n", "given twice"},
		{"version: 1\ncharacters:\n  - {id: a, model: a.glb, default: wink, expressions: [{name: smile}]}\n", `"wink" is none`},
		{"version: 1\n---\nversion: 1\n", "one YAML document"},
	} {
		if _, err := Parse("t.portrait.yaml", []byte(tc.doc)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: %v, want an error containing %q", tc.doc, err, tc.want)
		}
	}
}

// TestBuildCast writes a cast vn reads back the same, refusing what vn refuses.
func TestBuildCast(t *testing.T) {
	members := []Member{
		{ID: "aiko", Name: "Aiko", Color: "#e06c75", Slot: "left", Expressions: []string{"neutral", "smile"}},
		{ID: "ren", Default: "sad", Expressions: []string{"neutral", "sad"}},
	}
	c, data, err := BuildCast(nil, members)
	if err != nil {
		t.Fatal(err)
	}
	back, err := vn.ParseCast(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Characters) != 2 || back.Characters[0].Expressions[1].Frame != "aiko/smile" || back.Characters[1].EffectiveExpression() != "sad" || c.Characters[0].DisplayName() != "Aiko" {
		t.Fatalf("cast %s", data)
	}
	if _, _, err := BuildCast(nil, []Member{{ID: "a", Expressions: []string{"left"}}}); err == nil {
		t.Error("an expression named like a slot passed")
	}
	if _, _, err := BuildCast([]vn.Slot{{Name: "stage", X: 0.5}}, []Member{{ID: "a", Slot: "left", Expressions: []string{"n"}}}); err == nil {
		t.Error("an undeclared slot passed")
	}
}

// TestPackAtlasAndSheet packs trimmed frames that keep their place in the untrimmed portrait, and lays the sheet out a row per character.
func TestPackAtlasAndSheet(t *testing.T) {
	dot := func(x int) *image.RGBA {
		img := image.NewRGBA(image.Rect(0, 0, 40, 40))
		for y := 10; y < 20; y++ {
			for i := x; i < x+6; i++ {
				img.SetRGBA(i, y, color.RGBA{200, 80, 40, 255})
			}
		}
		return img
	}
	ps := []Portrait{{"a", "neutral", dot(4)}, {"a", "smile", dot(20)}, {"b", "neutral", dot(10)}}
	res, data, err := PackAtlas(ps, "portraits.png")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"a/smile"`) || !strings.Contains(string(data), `"sourceSize"`) {
		t.Fatalf("sidecar %s", data)
	}
	for _, e := range res.Entries {
		want := map[string]int{"a/neutral": 4, "a/smile": 20, "b/neutral": 10}[e.Name]
		if e.Rotated || e.SpriteSourceSize.X != want || e.SpriteSourceSize.Y != 10 || e.SourceSize.W != 40 {
			t.Errorf("%s: %+v", e.Name, e)
		}
	}
	sheet := Sheet(ps)
	if sheet.Rect.Dx() != 82 || sheet.Rect.Dy() != 82 {
		t.Errorf("sheet %v, want two columns by two rows of 40px tiles", sheet.Rect)
	}
}

// TestFrameBox frames the head alone, the bust down past the neck and as wide as the shoulders, and the whole model, in head heights from the Head joint so long hair does not loosen them.
func TestFrameBox(t *testing.T) {
	r := &Rig{HeadPoint: math3d.Vec3{Y: 1.52}, HeadBox: math3d.AABB{Min: math3d.Vec3{X: -0.14, Y: 1.2, Z: -0.12}, Max: math3d.Vec3{X: 0.14, Y: 1.74, Z: 0.12}}}
	model := math3d.AABB{Min: math3d.Vec3{X: -0.8, Y: 0, Z: -0.2}, Max: math3d.Vec3{X: 0.8, Y: 1.74, Z: 0.2}}
	head, _ := r.FrameBox(FramingHead, model)
	bust, _ := r.FrameBox(FramingBust, model)
	full, _ := r.FrameBox(FramingFull, model)
	near := func(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-4 }
	if !near(head.Min.Y, 1.52-0.3*0.22) || !near(head.Max.Y, 1.74+0.06*0.22) || !near(head.Max.X, 0.62*0.22) {
		t.Errorf("head %v", head)
	}
	if !near(bust.Min.Y, 1.52-0.95*0.22) || !near(bust.Max.X-bust.Min.X, 2.2*0.22) {
		t.Errorf("bust %v", bust)
	}
	if full != model {
		t.Errorf("full %v", full)
	}
	if _, err := r.FrameBox("waist", model); err == nil {
		t.Error("unknown framing passed")
	}
	if _, err := (&Rig{HeadPoint: math3d.Vec3{Y: 2}, HeadBox: r.HeadBox}).FrameBox(FramingBust, model); err == nil {
		t.Error("a head below its joint was framed")
	}
}

// TestCamera fits the framing box's corners inside the view, one of them close to its edge, from any yaw.
func TestCamera(t *testing.T) {
	box := math3d.AABB{Min: math3d.Vec3{X: -0.2, Y: 1.3, Z: -0.1}, Max: math3d.Vec3{X: 0.2, Y: 1.8, Z: 0.15}}
	for _, yaw := range []float64{0, 30, -75} {
		cam := Camera(box, yaw, 5, 30)
		edge := 0.0
		for i := range 8 {
			p := box.Min
			if i&1 != 0 {
				p.X = box.Max.X
			}
			if i&2 != 0 {
				p.Y = box.Max.Y
			}
			if i&4 != 0 {
				p.Z = box.Max.Z
			}
			s, _, ok := cam.WorldToScreen(p, 100, 100)
			if !ok {
				t.Fatalf("yaw %v: corner %v is out of view", yaw, p)
			}
			edge = math.Max(edge, math.Max(math.Abs(float64(s.X)-50), math.Abs(float64(s.Y)-50)))
		}
		if edge < 44 || edge > 50 {
			t.Errorf("yaw %v: the farthest corner is %.1f px from the centre, want 44 to 50", yaw, edge)
		}
	}
}
