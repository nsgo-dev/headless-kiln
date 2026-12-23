package blend

import (
	"encoding/json"
	"math"
	"os"
	"sort"
	"strings"
	"testing"
)

// TestLayersSkipMutedTracks reads the pose fixtures, saved at frame 7, and checks what each object plays there: the rig the Lean strip, which starts at frame 3, under its active action Bend, without the muted Spin track above them; Spinner the Turn strip alone, without the muted Shift track.
func TestLayersSkipMutedTracks(t *testing.T) {
	for _, name := range []string{"pose_b42", "pose_b52"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile("testdata/" + name + ".blend")
			if err != nil {
				t.Fatal(err)
			}
			sc, err := Read(data)
			if err != nil {
				t.Fatal(err)
			}
			if sc.Frame != 7 {
				t.Errorf("frame %v, want 7", sc.Frame)
			}
			type want struct {
				action string
				frame  float64
			}
			for obj, layers := range map[string][]want{
				"Rig":     {{"Lean", 5}, {"Bend", 7}},
				"Spinner": {{"Turn", 7}},
				"Stalk":   nil,
			} {
				var o *Object
				for _, x := range sc.Objects {
					if x.Name == obj {
						o = x
					}
				}
				if o == nil {
					t.Fatalf("object %s missing", obj)
				}
				got := o.Anim.Layers(sc.Frame)
				if len(got) != len(layers) {
					t.Errorf("%s: %d layers, want %d", obj, len(got), len(layers))
					continue
				}
				for i, l := range got {
					if l.Action.Name != layers[i].action || math.Abs(l.Frame-layers[i].frame) > 1e-9 || l.Blend != 0 || l.Influence != 1 {
						t.Errorf("%s layer %d: %s at frame %v (blend %d, influence %v), want %s at frame %v", obj, i, l.Action.Name, l.Frame, l.Blend, l.Influence, layers[i].action, layers[i].frame)
					}
				}
			}
		})
	}
}

// goldenKinds returns the golden.json entries whose names start with prefix, decoded into new values of T, by name.
func goldenKinds[T any](t *testing.T, prefix string) map[string]*T {
	t.Helper()
	data, err := os.ReadFile("testdata/golden.json")
	if err != nil {
		t.Fatal(err)
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(data, &all); err != nil {
		t.Fatal(err)
	}
	out := map[string]*T{}
	for name, raw := range all {
		if strings.HasPrefix(name, prefix) {
			v := new(T)
			if err := json.Unmarshal(raw, v); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			out[name] = v
		}
	}
	if len(out) == 0 {
		t.Fatalf("golden.json has no %s entries", prefix)
	}
	return out
}

func findObject(t *testing.T, sc *Scene, name string) *Object {
	t.Helper()
	for _, o := range sc.Objects {
		if o.Name == name {
			return o
		}
	}
	t.Fatalf("object %s missing", name)
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// TestFCurveMatchesBlender evaluates every curve of the fcurve fixtures, which key each interpolation, easing and extrapolation, free handles that need shortening, baked samples and discrete and integer properties, at the frames Blender evaluated them at, within 1e-5.
func TestFCurveMatchesBlender(t *testing.T) {
	type fcurveGolden struct {
		Blender       string
		Interpolation map[string]int
		Easing        map[string]int
		Frames        []float64
		Curves        map[string][]float64
	}
	interps := map[string]int{"CONSTANT": interpConstant, "LINEAR": interpLinear, "BEZIER": interpBezier, "BACK": interpBack, "BOUNCE": interpBounce, "CIRC": interpCirc, "CUBIC": interpCubic, "ELASTIC": interpElastic, "EXPO": interpExpo, "QUAD": interpQuad, "QUART": interpQuart, "QUINT": interpQuint, "SINE": interpSine}
	easings := map[string]int{"AUTO": easeAuto, "EASE_IN": easeIn, "EASE_OUT": easeOut, "EASE_IN_OUT": easeInOut}
	goldens := goldenKinds[fcurveGolden](t, "fcurve_")
	for _, name := range sortedKeys(goldens) {
		g := goldens[name]
		t.Run(name, func(t *testing.T) {
			for id, n := range g.Interpolation {
				if want, ok := interps[id]; !ok || want != n {
					t.Errorf("interpolation %s is %d in Blender %s, %d here", id, n, g.Blender, want)
				}
			}
			for id, n := range g.Easing {
				if want, ok := easings[id]; !ok || want != n {
					t.Errorf("easing %s is %d in Blender %s, %d here", id, n, g.Blender, want)
				}
			}
			o := findObject(t, readFixture(t, name), "Curves")
			slot := o.Anim.Action.SlotFor(o.Anim.SlotHandle, "OB")
			curves := map[string]*FCurve{}
			for _, c := range slot.Curves {
				curves[c.Path] = c
			}
			if len(curves) != len(g.Curves) {
				t.Errorf("%d curves, want %d", len(curves), len(g.Curves))
			}
			worst, worstAt := 0.0, ""
			for _, path := range sortedKeys(g.Curves) {
				c := curves[path]
				if c == nil {
					t.Errorf("curve %s missing", path)
					continue
				}
				bad := 0
				for i, f := range g.Frames {
					want, got := g.Curves[path][i], c.Eval(f)
					d := math.Abs(got - want)
					if d > worst {
						worst, worstAt = d, path
					}
					if d > 1e-5 && bad < 3 {
						bad++
						t.Errorf("%s at frame %g: %.6f, want %.6f", path, f, got, want)
					}
				}
			}
			t.Logf("largest error %.2g (%s) over %d curves", worst, worstAt, len(g.Curves))
		})
	}
}

// TestNLAMatchesBlender plays the nla fixtures, whose objects hold a property only NLA strips of an action valued at its own frame animate, through Layers and Eval, and checks the value against what Blender evaluated at each frame: which strip plays in gaps, before and after strips in each extend mode, over and under other tracks, with muted and solo tracks and strips, and at what action frame a repeated, scaled or reversed strip plays.
func TestNLAMatchesBlender(t *testing.T) {
	type nlaGolden struct {
		Blender string
		Extend  map[string]int
		Frames  []float64
		Values  map[string][]float64
	}
	goldens := goldenKinds[nlaGolden](t, "nla_")
	for _, name := range sortedKeys(goldens) {
		g := goldens[name]
		t.Run(name, func(t *testing.T) {
			if g.Extend["HOLD"] != extendHold || g.Extend["HOLD_FORWARD"] != extendHoldForward {
				t.Errorf("extend modes %v in Blender %s, want HOLD %d and HOLD_FORWARD %d", g.Extend, g.Blender, extendHold, extendHoldForward)
			}
			sc := readFixture(t, name)
			for _, obName := range sortedKeys(g.Values) {
				o := findObject(t, sc, obName)
				bad := 0
				for i, f := range g.Frames {
					// A property the NLA animates falls back to its default, 0, where no strip plays; with the NLA off it keeps the -100 the generator wrote.
					v := 0.0
					if o.Anim.NLAOff {
						v = -100
					}
					for _, l := range o.Anim.Layers(f) {
						if l.Blend != 0 {
							t.Fatalf("%s: blend mode %d, want replace", obName, l.Blend)
						}
						var c *FCurve
						for _, x := range l.Action.SlotFor(l.SlotHandle, "OB").Curves {
							if x.Path == `["v"]` {
								c = x
							}
						}
						v += (c.Eval(l.Frame) - v) * l.Influence
					}
					if want := g.Values[obName][i]; math.Abs(v-want) > 1e-5 && bad < 3 {
						bad++
						t.Errorf("%s at frame %g: %g, want %g", obName, f, v, want)
					}
				}
			}
		})
	}
}

// TestFModifiersMatchBlender evaluates every curve of the fmod fixtures, each shaped by F-curve modifiers alone, in frame ranges, at partial influence, muted or stacked, at the frames Blender evaluated them at, within 1e-5 or, for the large values a polynomial or a tangent reaches, 2e-5 of the value, as Blender works in single precision.
func TestFModifiersMatchBlender(t *testing.T) {
	type fmodGolden struct {
		Blender string
		Enums   map[string]map[string]int
		Frames  []float64
		Curves  map[string][]float64
	}
	want := map[string]map[string]int{
		"type":      {"GENERATOR": fmodGenerator, "FNGENERATOR": fmodFunction, "ENVELOPE": fmodEnvelope, "CYCLES": fmodCycles, "NOISE": fmodNoise, "LIMITS": fmodLimits, "STEPPED": fmodStepped, "SMOOTH": fmodSmooth, "NULL": 0},
		"generator": {"POLYNOMIAL": 0, "POLYNOMIAL_FACTORISED": 1},
		"function":  {"SIN": fnSin, "COS": fnCos, "TAN": fnTan, "SQRT": fnSqrt, "LN": fnLn, "SINC": fnSinc},
		"cycles":    {"NONE": cycleNone, "REPEAT": cycleRepeat, "REPEAT_OFFSET": cycleOffset, "MIRROR": cycleMirror},
		"noise":     {"REPLACE": noiseReplace, "ADD": noiseAdd, "SUBTRACT": noiseSubtract, "MULTIPLY": noiseMultiply},
	}
	goldens := goldenKinds[fmodGolden](t, "fmod_")
	for _, name := range sortedKeys(goldens) {
		g := goldens[name]
		t.Run(name, func(t *testing.T) {
			for enum, ids := range g.Enums {
				for id, n := range ids {
					if w, ok := want[enum][id]; !ok || w != n {
						t.Errorf("%s %s is %d in Blender %s, %d here", enum, id, n, g.Blender, w)
					}
				}
			}
			o := findObject(t, readFixture(t, name), "Modded")
			curves := map[string]*FCurve{}
			for _, c := range o.Anim.Action.SlotFor(o.Anim.SlotHandle, "OB").Curves {
				curves[c.Path] = c
			}
			if len(curves) != len(g.Curves) {
				t.Errorf("%d curves, want %d", len(curves), len(g.Curves))
			}
			worst, worstAt := 0.0, ""
			for _, path := range sortedKeys(g.Curves) {
				c := curves[path]
				if c == nil {
					t.Errorf("curve %s missing", path)
					continue
				}
				bad := 0
				for i, f := range g.Frames {
					want, got := g.Curves[path][i], c.Eval(f)
					d := math.Abs(got - want)
					if d > worst {
						worst, worstAt = d, path
					}
					if d > max(1e-5, 2e-5*math.Abs(want)) && bad < 3 {
						bad++
						t.Errorf("%s at frame %g: %.6f, want %.6f", path, f, got, want)
					}
				}
			}
			t.Logf("largest error %.2g (%s) over %d curves", worst, worstAt, len(g.Curves))
		})
	}
}

// TestSmoothFModifierMatchesBlender evaluates every curve of the smooth fixture (testdata/gen/make_smooth_fixtures.py), each shaped by a Smooth (Gaussian) F-curve modifier with its settings, influence and frame range, over CONSTANT keys and baked samples, before other modifiers and after one, where it does nothing as a Cycles modifier after another does, at the frames Blender evaluated them at, within 1e-5, with nothing reported.
func TestSmoothFModifierMatchesBlender(t *testing.T) {
	data, err := os.ReadFile("testdata/deform/actions/smooth_b52.json")
	if err != nil {
		t.Fatal(err)
	}
	var g struct {
		Frames []float64
		Curves map[string][]float64
	}
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatal(err)
	}
	sc := readFixture(t, "deform/actions/smooth_b52")
	for _, w := range sc.Warnings {
		t.Errorf("warning %+v", w)
	}
	o := findObject(t, sc, "Smoothed")
	curves := map[string]*FCurve{}
	for _, c := range o.Anim.Action.SlotFor(o.Anim.SlotHandle, "OB").Curves {
		curves[c.Path] = c
	}
	if len(curves) != len(g.Curves) {
		t.Errorf("%d curves, want %d", len(curves), len(g.Curves))
	}
	for _, path := range sortedKeys(g.Curves) {
		c := curves[path]
		if c == nil {
			t.Errorf("curve %s missing", path)
			continue
		}
		for i, f := range g.Frames {
			if want, got := g.Curves[path][i], c.Eval(f); math.Abs(got-want) > 1e-5 {
				t.Errorf("%s at frame %g: %.6f, want %.6f", path, f, got, want)
				break
			}
		}
	}
}

// TestDriversMatchBlender evaluates the driver fixtures, which drive custom properties, an object's location and a shape key with each driver and variable type, every transform space, channel and rotation mode, and the simple expressions, at the frames Blender evaluated them at, within 1e-4; an expression outside the simple subset must be reported rather than evaluated.
func TestDriversMatchBlender(t *testing.T) {
	type driverGolden struct {
		Blender string
		Enums   map[string]map[string]int
		Frames  []float64
		Values  map[string][]float64
		Simple  map[string]bool
		// Window is what the context drivers read in the copy saved whole with its window on another view layer, at the copy's frame.
		Window struct {
			ViewLayer        string
			ContextViewLayer float64 `json:"context_view_layer"`
		}
	}
	want := map[string]map[string]int{
		"driver":   {"AVERAGE": driverAverage, "SCRIPTED": driverScripted, "SUM": driverSum, "MIN": driverMin, "MAX": driverMax},
		"variable": {"SINGLE_PROP": varSingleProp, "ROTATION_DIFF": varRotDiff, "LOC_DIFF": varLocDiff, "TRANSFORMS": varTransforms, "CONTEXT_PROP": varContext},
		"channel":  {"LOC_X": chanLocX, "LOC_Y": chanLocX + 1, "LOC_Z": chanLocX + 2, "ROT_X": chanRotX, "ROT_Y": chanRotX + 1, "ROT_Z": chanRotX + 2, "SCALE_X": chanScaleX, "SCALE_Y": chanScaleX + 1, "SCALE_Z": chanScaleX + 2, "SCALE_AVG": chanScaleAvg, "ROT_W": chanRotW},
		"rotation": {"AUTO": rotModeAuto, "XYZ": 1, "XZY": 2, "YXZ": 3, "YZX": 4, "ZXY": 5, "ZYX": 6, "QUATERNION": rotModeQuaternion, "SWING_TWIST_X": rotModeSwingX, "SWING_TWIST_Y": rotModeSwingX + 1, "SWING_TWIST_Z": rotModeSwingX + 2},
		"space":    {"WORLD_SPACE": spaceWorld, "TRANSFORM_SPACE": spaceTransform, "LOCAL_SPACE": spaceLocal},
		"context":  {"ACTIVE_SCENE": 0, "ACTIVE_VIEW_LAYER": 1},
	}
	goldens := goldenKinds[driverGolden](t, "driver_")
	for _, name := range sortedKeys(goldens) {
		g := goldens[name]
		t.Run(name, func(t *testing.T) {
			for enum, ids := range g.Enums {
				for id, n := range ids {
					if w, ok := want[enum][id]; !ok || w != n {
						t.Errorf("%s %s is %d in Blender %s, %d here", enum, id, n, g.Blender, w)
					}
				}
			}
			sc := readFixture(t, name)
			driven, follower, blob := findObject(t, sc, "Driven"), findObject(t, sc, "Follower"), findObject(t, sc, "Blob")
			for i, frame := range g.Frames {
				st := sc.Evaluate(frame)
				reported := map[string]bool{}
				for _, p := range st.Problems {
					reported[p.Target+" "+p.Detail] = true
				}
				for _, prop := range sortedKeys(g.Values) {
					var got float64
					switch prop {
					case "Follower.location[0]":
						got = st.Objects[follower].Transform.Loc[0]
					case "Frown.value":
						got = st.Objects[blob].Keys["Frown"]
					default:
						got = st.Objects[driven].Props[prop]
					}
					if simple, ok := g.Simple[prop]; ok && !simple {
						found := false
						for p := range reported {
							found = found || strings.Contains(p, `["`+prop+`"]`)
						}
						if !found {
							t.Errorf("frame %g: %s is not a simple expression but was not reported", frame, prop)
						}
						continue
					}
					if w := g.Values[prop][i]; math.Abs(got-w) > 1e-4 {
						t.Errorf("frame %g: %s = %.6f, Blender %.6f", frame, prop, got, w)
					}
				}
			}
			if g.Window.ViewLayer == "" {
				return
			}
			win := readFixture(t, "deform/"+name+"_window")
			st := win.Evaluate(win.Frame)
			if got, w := st.Objects[findObject(t, win, "Driven")].Props["context_view_layer"], g.Window.ContextViewLayer; math.Abs(got-w) > 1e-4 {
				t.Errorf("with the window on the %s view layer, context_view_layer = %.6f, Blender %.6f (problems %v)", g.Window.ViewLayer, got, w, st.Problems)
			}
		})
	}
}
