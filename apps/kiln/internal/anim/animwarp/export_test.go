package animwarp

import (
	"encoding/json"
	"flag"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animwarp/animwarptest"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

var update = flag.Bool("update", false, "rewrite the golden files")

func vaultSidecar(t *testing.T) Sidecar {
	t.Helper()
	c := loadClip(t, animwarptest.Vault())
	ws, _, err := c.DetectContact(DetectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	land, err := c.WindowFromSpec(Spec{Target: "landing", Start: 0.95, End: 1.4, Mode: Mode{XY: true, Z: true}}, []string{"LeftFoot", "RightFoot"})
	if err != nil {
		t.Fatal(err)
	}
	ws = append(ws, land)
	if err := Validate(ws, c.Duration, c.Track); err != nil {
		t.Fatal(err)
	}
	return Sidecar{Model: "vault.glb", Clips: []SidecarClip{{Name: c.Name, Duration: c.Duration, Root: c.Root, Windows: ws}}}
}

func TestExtrasRoundTrip(t *testing.T) {
	s := vaultSidecar(t)
	glb := animwarptest.GLB(animwarptest.Vault())
	// Clip events already in the extras stay beside the windows.
	glb, err := animrootmotion.CevxSetAnimationExtras(glb, 0, json.RawMessage(`{"events":[{"time":0.6,"name":"hand_plant"}],"author":"kiln"}`))
	if err != nil {
		t.Fatal(err)
	}
	cw := &ClipWarp{Version: Version, Root: s.Clips[0].Root, Windows: s.Clips[0].Windows}
	out, err := SetExtrasGLB(glb, 0, cw)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ParseExtras(doc.Animations[0].Extras)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, cw) {
		t.Errorf("round trip:\n got %+v\nwant %+v", got, cw)
	}
	var extras map[string]json.RawMessage
	if err := json.Unmarshal(doc.Animations[0].Extras, &extras); err != nil {
		t.Fatal(err)
	}
	if string(extras["author"]) != `"kiln"` {
		t.Errorf("other extras lost: %s", doc.Animations[0].Extras)
	}
	clip, err := anim3d.ClipFromGLTF(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(clip.Events) != 1 || clip.Events[0].Name != "hand_plant" {
		t.Errorf("NSGo Game reads events %+v", clip.Events)
	}
	// Writing the same windows again changes nothing, and nil removes them.
	again, err := SetExtrasGLB(out, 0, cw)
	if err != nil || string(again) != string(out) {
		t.Errorf("rewrite changed the file (%v)", err)
	}
	cleared, err := SetExtrasGLB(out, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	doc, _ = gltf.Load(cleared, nil)
	if got, err := ParseExtras(doc.Animations[0].Extras); got != nil || err != nil {
		t.Errorf("cleared extras still hold %+v (%v)", got, err)
	}
	if _, err := ParseExtras(json.RawMessage(`{"motion_warp":{"version":2,"root":"Hips","windows":[]}}`)); err == nil || !strings.Contains(err.Error(), "version 2") {
		t.Errorf("future version: %v", err)
	}
	if _, err := ParseExtras(json.RawMessage(`{"motion_warp":{"version":1,"root":"Hips","windows":[],"extra":1}}`)); err == nil {
		t.Error("unknown field accepted")
	}
}

func TestSidecarRoundTripAndGolden(t *testing.T) {
	s := vaultSidecar(t)
	raw, err := EncodeSidecar(s)
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeSidecar(raw)
	if err != nil {
		t.Fatal(err)
	}
	s.Format, s.Version = SidecarFormat, Version
	if !reflect.DeepEqual(back, s) {
		t.Errorf("round trip:\n got %+v\nwant %+v", back, s)
	}
	if _, err := DecodeSidecar([]byte(`{"format":"kiln-motion-warp","version":1,"clips":[],"more":true}`)); err == nil {
		t.Error("unknown field accepted")
	}
	if _, err := DecodeSidecar([]byte(`{"format":"other","version":1,"clips":[]}`)); err == nil {
		t.Error("other format accepted")
	}
	golden := filepath.Join("testdata", "vault.warp.json")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := mediaexr.WriteFile(golden, raw); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	// Numbers hold to 1e-4 across architectures; everything else matches exactly.
	var g, w any
	if err := json.Unmarshal(raw, &g); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(want, &w); err != nil {
		t.Fatal(err)
	}
	if msg := jsonNear("", g, w, 1e-4); msg != "" {
		t.Errorf("sidecar differs from %s (run with -update after checking): %s", golden, msg)
	}
}

// jsonNear compares decoded JSON, numbers within tol.
func jsonNear(path string, got, want any, tol float64) string {
	switch w := want.(type) {
	case float64:
		g, ok := got.(float64)
		if !ok || math.Abs(g-w) > tol {
			return path + ": got " + toJSON(got) + ", want " + toJSON(want)
		}
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok || len(g) != len(w) {
			return path + ": got " + toJSON(got) + ", want " + toJSON(want)
		}
		for k := range w {
			if msg := jsonNear(path+"."+k, g[k], w[k], tol); msg != "" {
				return msg
			}
		}
	case []any:
		g, ok := got.([]any)
		if !ok || len(g) != len(w) {
			return path + ": got " + toJSON(got) + ", want " + toJSON(want)
		}
		for i := range w {
			if msg := jsonNear(path+"["+string(rune('0'+i%10))+"]", g[i], w[i], tol); msg != "" {
				return msg
			}
		}
	default:
		if !reflect.DeepEqual(got, want) {
			return path + ": got " + toJSON(got) + ", want " + toJSON(want)
		}
	}
	return ""
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestEncodeEngine(t *testing.T) {
	s := vaultSidecar(t)
	raw, err := EncodeEngine(EngineUnity, s)
	if err != nil {
		t.Fatal(err)
	}
	var u unityDoc
	if err := json.Unmarshal(raw, &u); err != nil {
		t.Fatal(err)
	}
	c := u.Clips[0]
	if len(c.Events) != 4 || c.Events[0].FunctionName != "MotionWarpBegin" || c.Events[1].FunctionName != "MotionWarpEnd" || c.Events[1].StringParameter != "contact" {
		t.Errorf("unity events %+v", c.Events)
	}
	land := c.MatchTargets[1]
	if land.Target != "landing" || land.WeightMask.PositionXYZWeight != [3]int{1, 1, 1} || land.WeightMask.RotationWeight != 0 || land.AvatarTarget != "Root" {
		t.Errorf("unity match target %+v", land)
	}
	if end, _ := land.TargetNormalizedTime.Float64(); math.Abs(end-1.4/1.6) > 1e-6 {
		t.Errorf("targetNormalizedTime %v", land.TargetNormalizedTime)
	}
	raw, err = EncodeEngine(EngineUnreal, s)
	if err != nil {
		t.Fatal(err)
	}
	var ur unrealDoc
	if err := json.Unmarshal(raw, &ur); err != nil {
		t.Fatal(err)
	}
	ns := ur.Sequences[0].NotifyStates
	if len(ns) != 2 || ns[0].Class != "AnimNotifyState_MotionWarping" || ns[0].Modifier.WarpTargetName != "contact" || !ns[0].Modifier.WarpRotation || ns[0].Modifier.IgnoreZAxis {
		t.Errorf("unreal notify states %+v", ns)
	}
	if d, _ := ns[1].Duration.Float64(); math.Abs(d-0.45) > 1e-6 || ns[1].Modifier.WarpRotation {
		t.Errorf("landing %+v", ns[1])
	}
	// Unreal's offset is in centimeters with +x forward: the box edge 1 m up sits ahead or behind the root by the glTF z offset.
	off := s.Clips[0].Windows[0].TargetOffset
	if x, _ := ns[0].Modifier.TargetOffset[0].Float64(); math.Abs(x-100*off[2]) > 1e-3 {
		t.Errorf("unreal offset x %v, glTF offset %v", ns[0].Modifier.TargetOffset, off)
	}
	// NSGo Game loads each window as a ranged event whose span is the window, the MotionWarp anim3d.WarpRootMotion bends root motion over.
	raw, err = EncodeEngine(EngineNSGo, s)
	if err != nil {
		t.Fatal(err)
	}
	clips, err := anim3d.LoadEventsSidecar(raw)
	if err != nil {
		t.Fatalf("%v\n%s", err, raw)
	}
	evs := clips[s.Clips[0].Name]
	if len(evs) != len(s.Clips[0].Windows) {
		t.Fatalf("nsgo events %+v", evs)
	}
	for i, w := range s.Clips[0].Windows {
		ev := evs[i]
		start, end := ev.Span()
		if ev.Name != NSGoEventName || ev.Payload != w.Target || math.Abs(start.Seconds()-w.Start) > 1e-6 || math.Abs(end.Seconds()-w.End) > 1e-6 || !reflect.DeepEqual(ev.Data["warp"], toAny(w.Warp)) {
			t.Errorf("nsgo event %d %+v, window %+v", i, ev, w)
		}
	}
	if _, err := EncodeEngine("godot", s); err == nil {
		t.Error("godot accepted")
	}
}

// TestPlotScenarios draws the vault and the lunge warped toward two targets each to $KILN_WARP_PLOTS for reviewing the warp by eye.
func TestPlotScenarios(t *testing.T) {
	dir := os.Getenv("KILN_WARP_PLOTS")
	if dir == "" {
		t.Skip("set KILN_WARP_PLOTS to a directory to render the plots")
	}
	vault := loadClip(t, animwarptest.Vault())
	vws, _, err := vault.DetectContact(DetectOptions{})
	if err != nil || len(vws) != 1 {
		t.Fatal(vws, err)
	}
	lunge := loadClip(t, animwarptest.Lunge())
	lws, _, err := lunge.DetectLunge(DetectOptions{Effector: "RightHand"})
	if err != nil || len(lws) != 1 {
		t.Fatal(lws, err)
	}
	for _, p := range []struct {
		name string
		c    *Clip
		ws   []Window
		sc   []Scenario
	}{
		{"vault", vault, vws, []Scenario{{"contact", Transform{Pos: [3]float64{-0.6, 1, 2.8}}}, {"contact", Transform{Pos: [3]float64{0.5, 1, 1.4}, Yaw: 0.35}}}},
		{"lunge", lunge, lws, []Scenario{{"lunge", Transform{Pos: [3]float64{-0.9, 1.3, 2.2}, Yaw: -0.4}}, {"lunge", Transform{Pos: [3]float64{0.7, 1.3, 0.9}, Yaw: 0.8}}}},
	} {
		img := Plot(p.c, p.ws, p.sc, 60, 1280, 720)
		if err := mediaexr.WritePNG(filepath.Join(dir, p.name+".png"), img); err != nil {
			t.Fatal(err)
		}
	}
}

// toAny is ss as JSON decodes it into an any.
func toAny(ss []string) []any {
	out := make([]any, len(ss))
	for i, v := range ss {
		out[i] = v
	}
	return out
}
