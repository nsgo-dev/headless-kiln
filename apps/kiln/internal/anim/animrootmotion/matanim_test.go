package animrootmotion

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"math"
	"reflect"
	"strings"
	"testing"
)

func matanimTrackOf(t *testing.T, c MatAnimCurve, fps, end float64, seed int64) (scenecore4.PointerTrack, bool) {
	t.Helper()
	target, err := c.Check()
	if err != nil {
		t.Fatal(err)
	}
	tr, baked, err := matanimTrack(c, target, fps, end, seed)
	if err != nil {
		t.Fatal(err)
	}
	return tr, baked
}

func TestParseMatAnimKey(t *testing.T) {
	c, err := ParseMatAnimKey("material:Rune.emissiveFactor = 0:0,0,0; 0.5:1,0.4,0@sine-in-out; 1:0,0,0 | cycles | noise:strength=0.1")
	if err != nil {
		t.Fatal(err)
	}
	want := MatAnimCurve{
		Target: "material:Rune.emissiveFactor",
		Keys: []MatAnimKey{
			{T: 0, Value: MatAnimValue{0, 0, 0}},
			{T: 0.5, Value: MatAnimValue{1, 0.4, 0}, Ease: "sine-in-out"},
			{T: 1, Value: MatAnimValue{0, 0, 0}},
		},
		Modifiers: []string{"cycles", "noise:strength=0.1"},
	}
	if !reflect.DeepEqual(c, want) {
		t.Fatalf("got %+v", c)
	}
	for rule, msg := range map[string]string{
		"material:Rune.emissiveFactor = 0:1":          "takes 3",
		"material:Rune.emissiveStrength = 0:1,2":      "takes 1",
		"material:Rune.baseColorTexture.offset = 0:1": "takes 2",
		"material:Rune.glow = 0:1":                    "unknown material property",
		"light:Torch.intensity = 1:1; 0:2":            "must increase",
		"camera:Cam.yfov = 0:x":                       "not a number",
		"camera:Cam.yfov 0:1":                         "want <target>",
		"light:Torch.intensity = 0:1@wobbly":          "unknown easing",
		"light:Torch.intensity = 0:1 | wiggle":        "unknown modifier",
		"light:Torch.intensity =":                     "no keys",
	} {
		if _, err := ParseMatAnimKey(rule); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%q: err %v, want %q", rule, err, msg)
		}
	}
}

func TestParseMatAnimYAML(t *testing.T) {
	spec, err := ParseMatAnimYAML([]byte(`
clip: torch
fps: 24
curves:
  - target: light:Torch.intensity
    keys: [{t: 0, value: 5}, {t: 1, value: 8, ease: bezier}]
    modifiers: ["noise:strength=2,scale=3"]
  - target: material:Lava.baseColorTexture.offset
    keys:
      - {t: 0, value: [0, 0]}
      - {t: 4, value: [0, 1]}
`))
	if err != nil {
		t.Fatal(err)
	}
	if spec.Clip != "torch" || spec.FPS != 24 || len(spec.Curves) != 2 || !reflect.DeepEqual(spec.Curves[1].Keys[1].Value, MatAnimValue{0, 1}) {
		t.Fatalf("spec %+v", spec)
	}
	for src, msg := range map[string]string{
		"curves: [{target: light:Torch.intensity, keys: [{t: 0, value: 1}], colour: red}]": "colour",
		"curves: [{target: light:Torch.color, keys: [{t: 0, value: 1}]}]":                  "takes 3",
		"curves: []": "no curves",
		"fps: 0.5\ncurves: [{target: light:Torch.intensity, keys: [{t: 0, value: 1}]}]": "fps",
	} {
		if _, err := ParseMatAnimYAML([]byte(src)); err == nil || !strings.Contains(err.Error(), msg) {
			t.Errorf("%q: err %v, want %q", src, err, msg)
		}
	}
}

func TestMatAnimTrackDirectKeys(t *testing.T) {
	lin := MatAnimCurve{Target: "light:Torch.intensity", Keys: []MatAnimKey{{T: 0, Value: MatAnimValue{1}}, {T: 0.5, Value: MatAnimValue{4}, Ease: "linear"}, {T: 1, Value: MatAnimValue{1}, Ease: "bezier"}}}
	tr, baked := matanimTrackOf(t, lin, 30, 0, 0)
	if baked || tr.Interpolation != "LINEAR" || !reflect.DeepEqual(tr.Times, []float32{0, 0.5, 1}) || !reflect.DeepEqual(tr.Values, []float32{1, 4, 1}) {
		t.Fatalf("linear keys: baked %v %+v", baked, tr)
	}
	step := MatAnimCurve{Target: "light:Torch.intensity", Keys: []MatAnimKey{{T: 0, Value: MatAnimValue{1}, Ease: "constant"}, {T: 1, Value: MatAnimValue{4}, Ease: "step"}, {T: 2, Value: MatAnimValue{2}}}}
	tr, baked = matanimTrackOf(t, step, 30, 0, 0)
	if baked || tr.Interpolation != "STEP" || len(tr.Times) != 3 {
		t.Fatalf("constant keys: baked %v %+v", baked, tr)
	}
}

func TestMatAnimTrackBakedEases(t *testing.T) {
	// A bezier peak is flat at the key and never overshoots it, as Blender's auto-clamped handles.
	bez := MatAnimCurve{Target: "light:Torch.intensity", Keys: []MatAnimKey{{T: 0, Value: MatAnimValue{0}, Ease: "bezier"}, {T: 1, Value: MatAnimValue{10}, Ease: "bezier"}, {T: 2, Value: MatAnimValue{0}}}}
	tr, baked := matanimTrackOf(t, bez, 10, 0, 0)
	if !baked || tr.Interpolation != "LINEAR" || len(tr.Times) != 21 {
		t.Fatalf("bezier: baked %v times %d", baked, len(tr.Times))
	}
	for i, v := range tr.Values {
		if v < 0 || v > 10 {
			t.Fatalf("bezier overshoots at %gs: %g", tr.Times[i], v)
		}
	}
	if tr.Values[10] != 10 || tr.Values[5] != 5 || !(tr.Values[9] > 9.5) {
		t.Fatalf("bezier values %v", tr.Values)
	}
	// An easing from Blender's set shapes the segment leaving its key.
	ease := MatAnimCurve{Target: "camera:Cam.yfov", Keys: []MatAnimKey{{T: 0, Value: MatAnimValue{1}, Ease: "quad-in"}, {T: 1, Value: MatAnimValue{0}}}}
	tr, _ = matanimTrackOf(t, ease, 4, 0, 0)
	want := []float32{1, 1 - 0.0625, 1 - 0.25, 1 - 0.5625, 0}
	if !reflect.DeepEqual(tr.Values, want) {
		t.Fatalf("quad-in %v, want %v", tr.Values, want)
	}
}

func TestMatAnimTrackModifiers(t *testing.T) {
	flicker := MatAnimCurve{Target: "light:Torch.intensity", Keys: []MatAnimKey{{T: 0, Value: MatAnimValue{5}}, {T: 2, Value: MatAnimValue{5}}}, Modifiers: []string{"noise:strength=2,scale=3"}}
	a, baked := matanimTrackOf(t, flicker, 30, 0, 7)
	b, _ := matanimTrackOf(t, flicker, 30, 0, 7)
	c, _ := matanimTrackOf(t, flicker, 30, 0, 8)
	if !baked || len(a.Times) != 61 || !reflect.DeepEqual(a, b) || reflect.DeepEqual(a.Values, c.Values) {
		t.Fatalf("noise: baked %v keys %d, same seed equal %v, seeds differ %v", baked, len(a.Times), reflect.DeepEqual(a, b), !reflect.DeepEqual(a.Values, c.Values))
	}
	lo, hi := float32(math.Inf(1)), float32(math.Inf(-1))
	for _, v := range a.Values {
		lo, hi = min(lo, v), max(hi, v)
	}
	if lo < 4 || hi > 6 || hi-lo < 0.2 {
		t.Fatalf("noise range %g..%g, want within 5 +- 1", lo, hi)
	}

	// Cycles with -end repeats a pulse past its last key; stepped holds and switches to STEP.
	pulse := MatAnimCurve{Target: "material:Rune.emissiveStrength", Keys: []MatAnimKey{{T: 0, Value: MatAnimValue{1}}, {T: 0.5, Value: MatAnimValue{3}}, {T: 1, Value: MatAnimValue{1}}}, Modifiers: []string{"cycles", "stepped:step=2"}}
	tr, _ := matanimTrackOf(t, pulse, 4, 3, 0)
	if tr.Interpolation != "STEP" || tr.Times[len(tr.Times)-1] != 3 {
		t.Fatalf("cycles+stepped %+v", tr)
	}
	want := []float32{1, 1, 3, 3, 1, 1, 3, 3, 1, 1, 3, 3, 1}
	if !reflect.DeepEqual(tr.Values, want) {
		t.Fatalf("cycles+stepped values %v, want %v", tr.Values, want)
	}
}

func TestMatAnimTrackGeneratorAndInfluence(t *testing.T) {
	// A generator replaces or adds to every component, or only the one its index picks, as kiln fcurve applies it.
	glow := MatAnimCurve{Target: "material:Rune.emissiveFactor", Keys: []MatAnimKey{{T: 0, Value: MatAnimValue{1, 1, 1}}, {T: 1, Value: MatAnimValue{1, 1, 1}}}, Modifiers: []string{"generator:c0=0.5,c1=0.25,index=1"}}
	tr, baked := matanimTrackOf(t, glow, 4, 0, 0)
	want := []float32{1, 0.5, 1, 1, 0.75, 1, 1, 1, 1, 1, 1.25, 1, 1, 1.5, 1}
	if !baked || !reflect.DeepEqual(tr.Values, want) {
		t.Fatalf("generator index=1: baked %v values %v, want %v", baked, tr.Values, want)
	}
	glow.Modifiers = []string{"generator:c1=1,additive=true"}
	tr, _ = matanimTrackOf(t, glow, 4, 0, 0)
	if tr.Values[3] != 2 || tr.Values[4] != 2 || tr.Values[5] != 2 || tr.Values[12] != 5 {
		t.Fatalf("additive generator values %v", tr.Values)
	}

	// Influence and a restricted frame range weight a modifier; a weighted stepped stays LINEAR.
	ramp := MatAnimCurve{Target: "light:Torch.intensity", Keys: []MatAnimKey{{T: 0, Value: MatAnimValue{0}}, {T: 1, Value: MatAnimValue{4}}}, Modifiers: []string{"generator:c0=8,influence=0.5"}}
	tr, _ = matanimTrackOf(t, ramp, 4, 0, 0)
	if want := []float32{4, 4.5, 5, 5.5, 6}; !reflect.DeepEqual(tr.Values, want) {
		t.Fatalf("generator influence=0.5 values %v, want %v", tr.Values, want)
	}
	ramp.Modifiers = []string{"noise:strength=5,start=10,end=20"}
	tr, _ = matanimTrackOf(t, ramp, 4, 0, 3)
	if want := []float32{0, 1, 2, 3, 4}; !reflect.DeepEqual(tr.Values, want) {
		t.Fatalf("noise outside its frame range values %v, want %v", tr.Values, want)
	}
	ramp.Modifiers = []string{"stepped:step=2,influence=0.5"}
	tr, _ = matanimTrackOf(t, ramp, 4, 0, 0)
	if want := []float32{0, 0.5, 2, 2.5, 4}; tr.Interpolation != "LINEAR" || !reflect.DeepEqual(tr.Values, want) {
		t.Fatalf("weighted stepped %s values %v, want LINEAR %v", tr.Interpolation, tr.Values, want)
	}

	// A generator index past the property's components is an error, not a no-op.
	ramp.Modifiers = []string{"generator:index=1"}
	if _, err := ramp.Check(); err == nil || !strings.Contains(err.Error(), "index 1") {
		t.Fatalf("generator index past a scalar: err %v", err)
	}
}
