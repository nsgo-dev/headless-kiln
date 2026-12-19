package scenelighting

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestKelvinToLinearRGBAccuracy(t *testing.T) {
	// 2700K: warm tungsten / orange (R = 1.0, R > G > B, low blue).
	warm := KelvinToLinearRGB(2700)
	if math.Abs(warm[0]-1.0) > 1e-6 {
		t.Errorf("2700K R = %.4f, want 1.0", warm[0])
	}
	if !(warm[0] > warm[1] && warm[1] > warm[2]) {
		t.Errorf("2700K should satisfy R > G > B, got %v", warm)
	}
	if warm[1] < 0.25 || warm[1] > 0.55 || warm[2] > 0.20 {
		t.Errorf("2700K linear RGB out of warm orange range: %v (hex=%s)", warm, KelvinToHex(2700))
	}

	// 6500K: neutral D65 daylight white (all channels close to 1.0).
	neutral := KelvinToLinearRGB(6500)
	for i, ch := range neutral {
		if ch < 0.92 || ch > 1.0 {
			t.Errorf("6500K channel[%d] = %.4f, want near 1.0 (full=%v, hex=%s)", i, ch, neutral, KelvinToHex(6500))
		}
	}

	// 10000K: cool overcast / blue sky (B = 1.0, B > G > R).
	cool := KelvinToLinearRGB(10000)
	if math.Abs(cool[2]-1.0) > 1e-6 {
		t.Errorf("10000K B = %.4f, want 1.0", cool[2])
	}
	if !(cool[2] > cool[1] && cool[1] > cool[0]) {
		t.Errorf("10000K should satisfy B > G > R, got %v", cool)
	}
	if cool[0] < 0.45 || cool[0] > 0.80 {
		t.Errorf("10000K linear RGB out of cool blue range: %v (hex=%s)", cool, KelvinToHex(10000))
	}

	// Monotonic blue/red ratio from 2000K to 15000K.
	temps := []float64{2000, 3200, 5600, 6500, 10000, 15000}
	prevRatio := -1.0
	for _, k := range temps {
		rgb := KelvinToLinearRGB(k)
		ratio := rgb[2] / rgb[0]
		if ratio <= prevRatio {
			t.Errorf("B/R ratio not strictly increasing at %.0fK: %.4f <= %.4f", k, ratio, prevRatio)
		}
		prevRatio = ratio
	}

	// Edge cases: NaN/Inf fall back to neutral white; extreme clamps stay valid.
	if got := KelvinToLinearRGB(math.NaN()); got != [3]float64{1, 1, 1} {
		t.Errorf("NaN Kelvin = %v, want white", got)
	}
	if got := KelvinToLinearRGB(500); got != KelvinToLinearRGB(1667) {
		t.Errorf("low clamp mismatch: %v vs %v", got, KelvinToLinearRGB(1667))
	}
	if got := KelvinToLinearRGB(50000); got != KelvinToLinearRGB(25000) {
		t.Errorf("high clamp mismatch: %v vs %v", got, KelvinToLinearRGB(25000))
	}
}

func TestApplyLightingRigAllStylesDeterministicAndValid(t *testing.T) {
	wantStyles := []string{
		LightingStyleThreePoint,
		LightingStyleRembrandt,
		LightingStyleProduct,
		LightingStyleSilhouette,
		LightingStyleOutdoorSun,
		LightingStyleCyberDual,
	}
	gotNames := LightingRigStyleNames()
	if len(gotNames) != len(wantStyles) {
		t.Fatalf("got %d styles %v, want %d", len(gotNames), gotNames, len(wantStyles))
	}
	for i, w := range wantStyles {
		if gotNames[i] != w {
			t.Errorf("style[%d] = %q, want %q", i, gotNames[i], w)
		}
	}

	for _, style := range wantStyles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultLightingRigOptions()
			opts.Style = style

			docA := sampleMoodScene()
			repA, err := ApplyLightingRig(docA, opts)
			if err != nil {
				t.Fatalf("ApplyLightingRig(%q): %v", style, err)
			}
			if repA.Style != style {
				t.Errorf("report.Style = %q, want %q", repA.Style, style)
			}
			if !repA.Scene.Valid {
				t.Errorf("expected valid scene summary")
			}
			if repA.LightsReplaced != 1 {
				t.Errorf("LightsReplaced = %d, want 1 (old_sun)", repA.LightsReplaced)
			}
			if repA.RecommendedEV100 <= 0 {
				t.Errorf("RecommendedEV100 = %.4f, want > 0", repA.RecommendedEV100)
			}
			if len(repA.Lights) < 3 {
				t.Errorf("expected at least 3 rig lights, got %d", len(repA.Lights))
			}

			// Verify existing camera, models, materials, practical point light, and SSAO are preserved.
			if docA.Environment == nil || docA.Environment.Antialiasing != "msaa4x" || docA.Environment.SSAO == nil {
				t.Errorf("unrelated environment settings were not preserved: %+v", docA.Environment)
			}
			ids := map[string]bool{}
			for _, o := range docA.Layers[0].Objects {
				ids[o.ID] = true
			}
			for _, keep := range []string{"cam", "torch_1", "hero", "floor"} {
				if !ids[keep] {
					t.Errorf("existing object %q was lost", keep)
				}
			}
			if ids["old_sun"] {
				t.Errorf("old_sun directional light should have been replaced")
			}

			// Encode -> Parse -> Validate round-trip.
			encA, err := sceneformat.Encode(docA)
			if err != nil {
				t.Fatalf("Encode: %v", err)
			}
			parsed, err := sceneformat.Parse(encA)
			if err != nil {
				t.Fatalf("Parse round-trip: %v", err)
			}
			if err := sceneformat.Validate(parsed); err != nil {
				t.Fatalf("Validate round-trip: %v", err)
			}

			// Determinism: second independent run must be byte-identical.
			docB := sampleMoodScene()
			if _, err := ApplyLightingRig(docB, opts); err != nil {
				t.Fatalf("second ApplyLightingRig(%q): %v", style, err)
			}
			encB, err := sceneformat.Encode(docB)
			if err != nil {
				t.Fatalf("Encode B: %v", err)
			}
			if !bytes.Equal(encA, encB) {
				t.Errorf("non-deterministic output for style %q", style)
			}
		})
	}
}

func TestApplyLightingRigThreePointAnglesAndContrast(t *testing.T) {
	doc := sampleMoodScene()
	opts := DefaultLightingRigOptions()
	opts.Style = LightingStyleThreePoint
	opts.Contrast = 4.0

	rep, err := ApplyLightingRig(doc, opts)
	if err != nil {
		t.Fatalf("ApplyLightingRig: %v", err)
	}
	if len(rep.Lights) != 3 {
		t.Fatalf("expected 3 lights, got %d", len(rep.Lights))
	}
	key, fill, rim := rep.Lights[0], rep.Lights[1], rep.Lights[2]
	if key.AzimuthDeg != 45 || key.ElevationDeg != 35 {
		t.Errorf("key angles = (%.1f, %.1f), want (45, 35)", key.AzimuthDeg, key.ElevationDeg)
	}
	if fill.AzimuthDeg != -45 || fill.ElevationDeg != 15 {
		t.Errorf("fill angles = (%.1f, %.1f), want (-45, 15)", fill.AzimuthDeg, fill.ElevationDeg)
	}
	if rim.AzimuthDeg != 160 || rim.ElevationDeg != 45 {
		t.Errorf("rim angles = (%.1f, %.1f), want (160, 45)", rim.AzimuthDeg, rim.ElevationDeg)
	}
	ratio := float64(key.Intensity) / float64(fill.Intensity)
	if math.Abs(ratio-4.0) > 1e-3 {
		t.Errorf("key:fill ratio = %.4f, want 4.0", ratio)
	}
}

func TestApplyLightingRigAzimuthElevationAndExposureEV100(t *testing.T) {
	baseOpts := DefaultLightingRigOptions()
	baseOpts.Style = LightingStyleThreePoint
	docBase := sampleMoodScene()
	repBase, err := ApplyLightingRig(docBase, baseOpts)
	if err != nil {
		t.Fatal(err)
	}

	rotOpts := baseOpts
	rotOpts.AzimuthDeg = 90
	rotOpts.ElevationDeg = 10
	docRot := sampleMoodScene()
	repRot, err := ApplyLightingRig(docRot, rotOpts)
	if err != nil {
		t.Fatal(err)
	}

	// Key light should move from +45°/+35° to +135°/+45°.
	if math.Abs(repRot.Lights[0].AzimuthDeg-135) > 1e-3 {
		t.Errorf("rotated key azimuth = %.2f, want 135", repRot.Lights[0].AzimuthDeg)
	}
	if math.Abs(repRot.Lights[0].ElevationDeg-45) > 1e-3 {
		t.Errorf("rotated key elevation = %.2f, want 45", repRot.Lights[0].ElevationDeg)
	}
	// Direction vectors must differ after rotation.
	if repRot.Lights[0].Direction == repBase.Lights[0].Direction {
		t.Errorf("expected rotated direction to differ from base direction")
	}

	// Doubling intensity should increase RecommendedEV100 by exactly 1.0 stop.
	doubleOpts := baseOpts
	doubleOpts.Intensity = 2.0
	docDouble := sampleMoodScene()
	repDouble, err := ApplyLightingRig(docDouble, doubleOpts)
	if err != nil {
		t.Fatal(err)
	}
	evDiff := repDouble.RecommendedEV100 - repBase.RecommendedEV100
	if math.Abs(evDiff-1.0) > 0.01 {
		t.Errorf("doubling intensity changed EV100 by %.4f stops, want 1.0 (base=%.4f, double=%.4f)",
			evDiff, repBase.RecommendedEV100, repDouble.RecommendedEV100)
	}
}

func TestApplyLightingRigIdempotentReapplication(t *testing.T) {
	doc := sampleMoodScene()
	opts := DefaultLightingRigOptions()
	opts.Style = LightingStyleRembrandt
	opts.KeyKelvin = 3200
	opts.Contrast = 6.0

	if _, err := ApplyLightingRig(doc, opts); err != nil {
		t.Fatalf("first apply: %v", err)
	}
	firstYAML, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatalf("encode first: %v", err)
	}

	rep2, err := ApplyLightingRig(doc, opts)
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if rep2.LightsReplaced != 3 {
		t.Errorf("second apply LightsReplaced = %d, want 3", rep2.LightsReplaced)
	}
	secondYAML, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatalf("encode second: %v", err)
	}
	if !bytes.Equal(firstYAML, secondYAML) {
		t.Errorf("re-applying same lighting rig was not idempotent")
	}
}

func TestBuildLookdevStageFromGLB(t *testing.T) {
	glbDir := filepath.Join("../..", "..", "examples", "modelview", "assets")
	opts := DefaultLightingRigOptions()
	opts.Style = LightingStyleCyberDual
	opts.AzimuthDeg = 30

	doc, rep, _, err := BuildLookdevStage(os.DirFS(glbDir), "goggles.glb", "goggles.glb", opts)
	if err != nil {
		t.Fatalf("BuildLookdevStage: %v", err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatalf("Validate lookdev stage: %v", err)
	}
	if !rep.Scene.Valid || rep.Scene.Cameras != 1 || rep.Scene.Lights != 3 {
		t.Errorf("unexpected lookdev stage summary: %+v", rep.Scene)
	}
	if rep.Scene.SubjectRadius <= 0 {
		t.Errorf("expected positive subject radius, got %v", rep.Scene.SubjectRadius)
	}

	// Verify cyber-dual defaults use split complementary cyan/magenta when Kelvin is unset.
	if rep.Lights[0].ColorHex != "#28e8ff" || rep.Lights[2].ColorHex != "#ff2ec4" {
		t.Errorf("cyber-dual colors = key:%s rim:%s, want #28e8ff and #ff2ec4",
			rep.Lights[0].ColorHex, rep.Lights[2].ColorHex)
	}

	// Verify explicit Kelvin overrides work on cyber-dual too.
	opts.KeyKelvin = 2700
	_, repOverride, _, err := BuildLookdevStage(os.DirFS(glbDir), "goggles.glb", "goggles.glb", opts)
	if err != nil {
		t.Fatalf("BuildLookdevStage override: %v", err)
	}
	if repOverride.Lights[0].Kelvin != 2700 || repOverride.Lights[0].ColorHex == "#28e8ff" {
		t.Errorf("expected 2700K override on cyber-dual key, got %+v", repOverride.Lights[0])
	}
}
