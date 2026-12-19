package scenelighting

import (
	"encoding/json"
	"math"
	"regexp"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

var hexColorRE = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func TestGenerateDaylightCycleNoonMidnightGoldenHour(t *testing.T) {
	cycle, err := GenerateDaylightCycle(DefaultDaylightOptions())
	if err != nil {
		t.Fatalf("GenerateDaylightCycle default: %v", err)
	}
	if cycle.Steps != 24 || len(cycle.Keyframes) != 24 {
		t.Fatalf("expected 24 keyframes, got steps=%d len=%d", cycle.Steps, len(cycle.Keyframes))
	}
	if cycle.Biome != DaylightBiomeTemperate {
		t.Errorf("biome = %q, want %q", cycle.Biome, DaylightBiomeTemperate)
	}

	midnight := cycle.Keyframes[0]
	noon := cycle.Keyframes[12]

	// Noon: sun high above horizon, warm-white ~5600K, moon inactive, stars invisible.
	if noon.Hour != 12 {
		t.Errorf("noon hour = %v, want 12", noon.Hour)
	}
	if noon.Phase != PhaseNoon {
		t.Errorf("noon phase = %q, want %q", noon.Phase, PhaseNoon)
	}
	if noon.SunElevationDeg <= 0 {
		t.Errorf("noon sunElevationDeg = %v, want > 0", noon.SunElevationDeg)
	}
	if noon.SunKelvin < 5300 || noon.SunKelvin > 5900 {
		t.Errorf("noon sunKelvin = %v, want warm-white ~5600K", noon.SunKelvin)
	}
	if noon.SunIntensity <= 0 {
		t.Errorf("noon sunIntensity = %v, want > 0", noon.SunIntensity)
	}
	if noon.MoonIntensity != 0 {
		t.Errorf("noon moonIntensity = %v, want 0", noon.MoonIntensity)
	}
	if noon.StarVisibility != 0 {
		t.Errorf("noon starVisibility = %v, want 0", noon.StarVisibility)
	}

	// Midnight: sun below horizon, stars clearly visible (> 0.8), moon active.
	if midnight.Hour != 0 {
		t.Errorf("midnight hour = %v, want 0", midnight.Hour)
	}
	if midnight.Phase != PhaseNight {
		t.Errorf("midnight phase = %q, want %q", midnight.Phase, PhaseNight)
	}
	if midnight.SunElevationDeg >= 0 {
		t.Errorf("midnight sunElevationDeg = %v, want < 0", midnight.SunElevationDeg)
	}
	if midnight.SunIntensity != 0 {
		t.Errorf("midnight sunIntensity = %v, want 0", midnight.SunIntensity)
	}
	if midnight.StarVisibility <= 0.8 {
		t.Errorf("midnight starVisibility = %v, want > 0.8", midnight.StarVisibility)
	}
	if midnight.MoonIntensity <= 0 {
		t.Errorf("midnight moonIntensity = %v, want > 0", midnight.MoonIntensity)
	}
	if midnight.MoonDir[1] <= 0 {
		t.Errorf("midnight moonDir[1] = %v, want > 0 (above horizon)", midnight.MoonDir[1])
	}
	if noon.ExposureEV <= midnight.ExposureEV {
		t.Errorf("expected noon exposureEV (%v) > midnight exposureEV (%v)", noon.ExposureEV, midnight.ExposureEV)
	}

	// Golden hour (17.5h and 18.0h): warmer Kelvin than noon.
	goldenHour := 17.5
	gOpts := DefaultDaylightOptions()
	gOpts.SingleHour = &goldenHour
	gCycle, err := GenerateDaylightCycle(gOpts)
	if err != nil {
		t.Fatalf("GenerateDaylightCycle golden hour: %v", err)
	}
	if len(gCycle.Keyframes) != 1 {
		t.Fatalf("expected 1 keyframe for SingleHour, got %d", len(gCycle.Keyframes))
	}
	golden := gCycle.Keyframes[0]
	if golden.Phase != PhaseGoldenHour {
		t.Errorf("17.5h phase = %q, want %q", golden.Phase, PhaseGoldenHour)
	}
	if golden.SunKelvin >= noon.SunKelvin {
		t.Errorf("expected golden-hour sunKelvin (%v) < noon sunKelvin (%v)", golden.SunKelvin, noon.SunKelvin)
	}
	if golden.SunElevationDeg <= 0 || golden.SunElevationDeg >= noon.SunElevationDeg {
		t.Errorf("expected 0 < golden sunElevationDeg (%v) < noon (%v)", golden.SunElevationDeg, noon.SunElevationDeg)
	}
}

func TestGenerateDaylightCycleAllBiomes(t *testing.T) {
	wantBiomes := []string{
		DaylightBiomeTemperate,
		DaylightBiomeDesert,
		DaylightBiomeArctic,
		DaylightBiomeTropical,
		DaylightBiomeAlien,
	}
	if got := DaylightBiomeNames(); len(got) != len(wantBiomes) {
		t.Fatalf("DaylightBiomeNames() = %v, want %d biomes", got, len(wantBiomes))
	}

	noonZeniths := map[string]string{}
	for _, biome := range wantBiomes {
		opts := DefaultDaylightOptions()
		opts.Biome = biome
		cycle, err := GenerateDaylightCycle(opts)
		if err != nil {
			t.Fatalf("biome %q failed: %v", biome, err)
		}
		if len(cycle.Keyframes) != 24 {
			t.Fatalf("biome %q keyframes = %d, want 24", biome, len(cycle.Keyframes))
		}
		noonZeniths[biome] = cycle.Keyframes[12].SkyZenithHex

		for _, kf := range cycle.Keyframes {
			for name, hex := range map[string]string{
				"sunColorHex":     kf.SunColorHex,
				"moonColorHex":    kf.MoonColorHex,
				"skyZenithHex":    kf.SkyZenithHex,
				"skyHorizonHex":   kf.SkyHorizonHex,
				"groundBounceHex": kf.GroundBounceHex,
				"fogColorHex":     kf.FogColorHex,
			} {
				if !hexColorRE.MatchString(hex) {
					t.Errorf("biome %q hour %.1f %s = %q, want #rrggbb", biome, kf.Hour, name, hex)
				}
			}
			sunLen := math.Sqrt(kf.SunDir[0]*kf.SunDir[0] + kf.SunDir[1]*kf.SunDir[1] + kf.SunDir[2]*kf.SunDir[2])
			if math.Abs(sunLen-1.0) > 1e-3 {
				t.Errorf("biome %q hour %.1f sunDir length = %v, want ~1", biome, kf.Hour, sunLen)
			}
			moonLen := math.Sqrt(kf.MoonDir[0]*kf.MoonDir[0] + kf.MoonDir[1]*kf.MoonDir[1] + kf.MoonDir[2]*kf.MoonDir[2])
			if math.Abs(moonLen-1.0) > 1e-3 {
				t.Errorf("biome %q hour %.1f moonDir length = %v, want ~1", biome, kf.Hour, moonLen)
			}
			if kf.StarVisibility < 0 || kf.StarVisibility > 1 {
				t.Errorf("biome %q hour %.1f starVisibility = %v, want [0, 1]", biome, kf.Hour, kf.StarVisibility)
			}
			if kf.SunIntensity < 0 || kf.MoonIntensity < 0 || kf.AmbientIntensity < 0 || kf.FogDensity < 0 {
				t.Errorf("biome %q hour %.1f has negative lighting/fog parameter: %+v", biome, kf.Hour, kf)
			}
		}

		// Every biome must have midnight stars > 0.8 and moon active at default mid-latitude.
		mid := cycle.Keyframes[0]
		if mid.StarVisibility <= 0.8 {
			t.Errorf("biome %q midnight starVisibility = %v, want > 0.8", biome, mid.StarVisibility)
		}
		if mid.MoonIntensity <= 0 {
			t.Errorf("biome %q midnight moonIntensity = %v, want > 0", biome, mid.MoonIntensity)
		}
	}

	// Ensure biomes produce distinct noon zenith colors.
	seen := map[string]string{}
	for biome, hex := range noonZeniths {
		if other, dup := seen[hex]; dup {
			t.Errorf("biomes %q and %q share identical noon skyZenithHex %q", biome, other, hex)
		}
		seen[hex] = biome
	}
}

func TestGenerateDaylightCycleDeterminism(t *testing.T) {
	opts := DaylightOptions{
		LatitudeDeg: 42.5,
		DayOfYear:   210,
		Biome:       DaylightBiomeAlien,
		Steps:       48,
	}
	a, err := GenerateDaylightCycle(opts)
	if err != nil {
		t.Fatal(err)
	}
	b, err := GenerateDaylightCycle(opts)
	if err != nil {
		t.Fatal(err)
	}
	ja, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	jb, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	if string(ja) != string(jb) {
		t.Fatalf("non-deterministic daylight cycle output")
	}
}

func TestStampDaylightSceneValidAndPreservesObjects(t *testing.T) {
	cycle, err := GenerateDaylightCycle(DefaultDaylightOptions())
	if err != nil {
		t.Fatal(err)
	}

	makeDoc := func() *sceneformat.SceneDoc {
		baseInt := float32(2.0)
		ptInt := float32(1.5)
		fov := float32(45)
		return &sceneformat.SceneDoc{
			Version: sceneformat.CurrentVersion,
			Name:    "TestLevel",
			Layers: []sceneformat.LayerDoc{
				{
					Name: "main",
					Objects: []sceneformat.ObjectDoc{
						{ID: "cam", Camera: &sceneformat.Camera3DDoc{FOV: &fov, Current: true}},
						{ID: "old_sun", Light: &sceneformat.LightDoc{Kind: sceneformat.LightDirectional, Color: "#ffffff", Intensity: &baseInt}},
						{ID: "torch", Light: &sceneformat.LightDoc{Kind: sceneformat.LightPoint, Color: "#ff8833", Intensity: &ptInt}},
						{ID: "ground", Mesh: "plane"},
					},
				},
			},
		}
	}

	// Stamp noon keyframe: sun added, old_sun replaced, torch/cam/ground preserved.
	noonDoc := makeDoc()
	noonRep, err := StampDaylightScene(noonDoc, cycle.Keyframes[12])
	if err != nil {
		t.Fatalf("StampDaylightScene noon: %v", err)
	}
	if err := sceneformat.Validate(noonDoc); err != nil {
		t.Fatalf("Validate noon scene: %v", err)
	}
	if noonRep.LightsReplaced != 1 {
		t.Errorf("noon LightsReplaced = %d, want 1", noonRep.LightsReplaced)
	}
	if len(noonRep.LightsAdded) != 1 || noonRep.LightsAdded[0] != "daylight_sun" {
		t.Errorf("noon LightsAdded = %v, want [daylight_sun]", noonRep.LightsAdded)
	}
	if noonDoc.Environment == nil || noonDoc.Environment.Sky == nil || noonDoc.Environment.Sky.Zenith != cycle.Keyframes[12].SkyZenithHex {
		t.Errorf("noon sky not stamped properly: %+v", noonDoc.Environment)
	}

	ids := map[string]bool{}
	for _, o := range noonDoc.Layers[0].Objects {
		ids[o.ID] = true
	}
	for _, want := range []string{"cam", "daylight_sun", "torch", "ground"} {
		if !ids[want] {
			t.Errorf("noon scene missing %q", want)
		}
	}
	if ids["old_sun"] {
		t.Errorf("old_sun should have been replaced")
	}

	// Re-stamping with midnight replaces daylight_sun with daylight_moon cleanly.
	nightRep, err := StampDaylightScene(noonDoc, cycle.Keyframes[0])
	if err != nil {
		t.Fatalf("StampDaylightScene midnight: %v", err)
	}
	if err := sceneformat.Validate(noonDoc); err != nil {
		t.Fatalf("Validate midnight scene: %v", err)
	}
	if nightRep.LightsReplaced != 1 {
		t.Errorf("midnight LightsReplaced = %d, want 1", nightRep.LightsReplaced)
	}
	if len(nightRep.LightsAdded) != 1 || nightRep.LightsAdded[0] != "daylight_moon" {
		t.Errorf("midnight LightsAdded = %v, want [daylight_moon]", nightRep.LightsAdded)
	}
}

func TestGenerateDaylightCycleValidationErrors(t *testing.T) {
	badHour := 25.0
	cases := []struct {
		name string
		opts DaylightOptions
	}{
		{"lat too high", DaylightOptions{LatitudeDeg: 95, DayOfYear: 172, Steps: 24}},
		{"lat NaN", DaylightOptions{LatitudeDeg: math.NaN(), DayOfYear: 172, Steps: 24}},
		{"day too high", DaylightOptions{LatitudeDeg: 35, DayOfYear: 366, Steps: 24}},
		{"steps too high", DaylightOptions{LatitudeDeg: 35, DayOfYear: 172, Steps: MaxDaylightSteps + 1}},
		{"bad biome", DaylightOptions{LatitudeDeg: 35, DayOfYear: 172, Steps: 24, Biome: "mars"}},
		{"bad hour", DaylightOptions{LatitudeDeg: 35, DayOfYear: 172, SingleHour: &badHour}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := GenerateDaylightCycle(tc.opts); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
