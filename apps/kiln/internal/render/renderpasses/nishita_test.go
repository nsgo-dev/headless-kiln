package renderpasses

import (
	"math"
	"testing"
	"time"
)

func TestNishitaSkyDeterminismAndSpeed(t *testing.T) {
	opts := DefaultNishitaOptions()
	start := time.Now()
	r1, err := GenerateNishitaSky(opts, 512, 256)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("GenerateNishitaSky: %v", err)
	}
	t.Logf("Nishita 512x256 generated in %v (zenith=%.3f, horizon=%.3f, sunInt=%.2f)", elapsed, r1.ZenithLuminance, r1.HorizonLuminance, r1.SunIntensity)

	r2, err := GenerateNishitaSky(opts, 512, 256)
	if err != nil {
		t.Fatalf("GenerateNishitaSky second run: %v", err)
	}
	if h1, h2 := PixelHashLinear(r1.Image), PixelHashLinear(r2.Image); h1 != h2 {
		t.Fatalf("non-deterministic output: %s != %s", h1, h2)
	}
}

func TestNishitaSkyPhysicalPresets(t *testing.T) {
	noonOpts, err := NishitaPresetOptions(NishitaPresetNoon)
	if err != nil {
		t.Fatalf("noon preset: %v", err)
	}
	noon, err := GenerateNishitaSky(noonOpts, 128, 64)
	if err != nil {
		t.Fatalf("noon sky: %v", err)
	}
	// Noon zenith must be distinctly blue (Rayleigh scattering: B > G > R).
	if !(noon.ZenithColor[2] > noon.ZenithColor[1] && noon.ZenithColor[1] > noon.ZenithColor[0]) {
		t.Fatalf("noon zenith should be blue (B > G > R), got %v", noon.ZenithColor)
	}
	if noon.SunIntensity < 1.5 {
		t.Fatalf("noon SunIntensity = %v, want >= 1.5", noon.SunIntensity)
	}
	// LightDirection must be exact opposite of SunDirection.
	for i := range 3 {
		if math.Abs(float64(noon.SunDirection[i]+noon.LightDirection[i])) > 1e-6 {
			t.Fatalf("SunDirection %v and LightDirection %v not opposite", noon.SunDirection, noon.LightDirection)
		}
	}

	goldenOpts, err := NishitaPresetOptions(NishitaPresetGoldenHour)
	if err != nil {
		t.Fatalf("golden-hour preset: %v", err)
	}
	golden, err := GenerateNishitaSky(goldenOpts, 128, 64)
	if err != nil {
		t.Fatalf("golden-hour sky: %v", err)
	}
	// Golden hour sun must be warm (R > B).
	if !(golden.SunColor[0] > golden.SunColor[2]) {
		t.Fatalf("golden-hour sun should be warm (R > B), got %v", golden.SunColor)
	}
	if golden.SunIntensity >= noon.SunIntensity {
		t.Fatalf("golden-hour SunIntensity (%v) should be less than noon (%v)", golden.SunIntensity, noon.SunIntensity)
	}

	sunsetOpts, err := NishitaPresetOptions(NishitaPresetSunset)
	if err != nil {
		t.Fatalf("sunset preset: %v", err)
	}
	sunset, err := GenerateNishitaSky(sunsetOpts, 128, 64)
	if err != nil {
		t.Fatalf("sunset sky: %v", err)
	}
	if !(sunset.SunColor[0] > sunset.SunColor[1] && sunset.SunColor[1] > sunset.SunColor[2]) {
		t.Fatalf("sunset sun should be orange-red (R > G > B), got %v", sunset.SunColor)
	}

	twilightOpts, err := NishitaPresetOptions(NishitaPresetTwilight)
	if err != nil {
		t.Fatalf("twilight preset: %v", err)
	}
	twilight, err := GenerateNishitaSky(twilightOpts, 128, 64)
	if err != nil {
		t.Fatalf("twilight sky: %v", err)
	}
	if twilight.SunIntensity != 0 {
		t.Fatalf("twilight SunIntensity = %v, want 0", twilight.SunIntensity)
	}
	if twilight.ZenithLuminance >= noon.ZenithLuminance {
		t.Fatalf("twilight zenith (%v) should be dimmer than noon (%v)", twilight.ZenithLuminance, noon.ZenithLuminance)
	}

	overcastOpts, err := NishitaPresetOptions(NishitaPresetOvercast)
	if err != nil {
		t.Fatalf("overcast preset: %v", err)
	}
	overcast, err := GenerateNishitaSky(overcastOpts, 128, 64)
	if err != nil {
		t.Fatalf("overcast sky: %v", err)
	}
	if overcast.ZenithLuminance <= 0 {
		t.Fatalf("overcast zenith luminance should be positive, got %v", overcast.ZenithLuminance)
	}
}

func TestNishitaSkySunDiscAndAltitudeAndGround(t *testing.T) {
	withDisc := DefaultNishitaOptions()
	withDisc.SunElevationDeg = 30
	withDisc.SunAzimuthDeg = 180
	withDisc.SunDisc = true
	resWith, err := GenerateNishitaSky(withDisc, 256, 128)
	if err != nil {
		t.Fatalf("with sun disc: %v", err)
	}

	noDisc := withDisc
	noDisc.SunDisc = false
	resNo, err := GenerateNishitaSky(noDisc, 256, 128)
	if err != nil {
		t.Fatalf("without sun disc: %v", err)
	}

	maxLuma := func(img *LinearImage) float32 {
		var m float32
		for i := 0; i < len(img.Pix); i += 4 {
			l := linearLuma32([3]float32{img.Pix[i], img.Pix[i+1], img.Pix[i+2]})
			if l > m {
				m = l
			}
		}
		return m
	}
	peakWith := maxLuma(resWith.Image)
	peakNo := maxLuma(resNo.Image)
	if peakWith <= peakNo*2 || peakWith <= 1.0 {
		t.Fatalf("sun disc should produce HDR peak > 1.0 and >> sky without disc: with=%v without=%v", peakWith, peakNo)
	}

	// Higher altitude has thinner atmosphere -> darker zenith.
	highAlt := DefaultNishitaOptions()
	highAlt.AltitudeM = 25000
	resHigh, err := GenerateNishitaSky(highAlt, 64, 32)
	if err != nil {
		t.Fatalf("high altitude: %v", err)
	}
	if resHigh.ZenithLuminance >= resWith.ZenithLuminance {
		t.Fatalf("high altitude zenith (%v) should be darker than sea level (%v)", resHigh.ZenithLuminance, resWith.ZenithLuminance)
	}

	// Ground albedo affects nadir pixels.
	brightGround := DefaultNishitaOptions()
	brightGround.GroundAlbedo = [3]float64{0.8, 0.8, 0.8}
	darkGround := DefaultNishitaOptions()
	darkGround.GroundAlbedo = [3]float64{0.05, 0.05, 0.05}
	resBright, err := GenerateNishitaSky(brightGround, 64, 32)
	if err != nil {
		t.Fatalf("bright ground: %v", err)
	}
	resDark, err := GenerateNishitaSky(darkGround, 64, 32)
	if err != nil {
		t.Fatalf("dark ground: %v", err)
	}
	nadirOff := ((32-1)*64 + 32) * 4
	if resBright.Image.Pix[nadirOff] <= resDark.Image.Pix[nadirOff]*3 {
		t.Fatalf("bright ground nadir (%v) should be much brighter than dark ground (%v)", resBright.Image.Pix[nadirOff], resDark.Image.Pix[nadirOff])
	}

	// Seamless horizontal wrap at equirectangular seam (x=0 vs x=w-1).
	w := resWith.Image.Width
	for _, y := range []int{8, 32, 60, 100} {
		leftOff := (y * w) * 4
		rightOff := (y*w + w - 1) * 4
		for c := range 3 {
			diff := math.Abs(float64(resWith.Image.Pix[leftOff+c] - resWith.Image.Pix[rightOff+c]))
			if diff > 0.05 {
				t.Fatalf("seam discontinuity at row %d channel %d: left=%v right=%v", y, c, resWith.Image.Pix[leftOff+c], resWith.Image.Pix[rightOff+c])
			}
		}
	}
}

func TestNishitaSkyValidationAndToneMap(t *testing.T) {
	bad := []NishitaOptions{
		func() NishitaOptions { o := DefaultNishitaOptions(); o.SunElevationDeg = -10; return o }(),
		func() NishitaOptions { o := DefaultNishitaOptions(); o.SunElevationDeg = 95; return o }(),
		func() NishitaOptions { o := DefaultNishitaOptions(); o.SunAzimuthDeg = -1; return o }(),
		func() NishitaOptions { o := DefaultNishitaOptions(); o.AirDensity = 11; return o }(),
		func() NishitaOptions { o := DefaultNishitaOptions(); o.DustDensity = -0.1; return o }(),
		func() NishitaOptions { o := DefaultNishitaOptions(); o.OzoneDensity = 12; return o }(),
		func() NishitaOptions { o := DefaultNishitaOptions(); o.AltitudeM = 70000; return o }(),
		func() NishitaOptions { o := DefaultNishitaOptions(); o.GroundAlbedo = [3]float64{1.2, 0, 0}; return o }(),
	}
	for i, o := range bad {
		if _, err := GenerateNishitaSky(o, 32, 16); err == nil {
			t.Errorf("case %d: expected validation error", i)
		}
	}
	if _, err := GenerateNishitaSky(DefaultNishitaOptions(), 0, 16); err == nil {
		t.Error("expected error for zero width")
	}
	if _, err := NishitaPresetOptions("martian"); err == nil {
		t.Error("expected error for invalid preset")
	}

	res, err := GenerateNishitaSky(DefaultNishitaOptions(), 64, 32)
	if err != nil {
		t.Fatalf("GenerateNishitaSky: %v", err)
	}
	for _, tm := range []string{"aces", "agx", "reinhard", "falsecolor"} {
		rgba, err := ToneMapLinearToRGBA(res.Image, 0, tm)
		if err != nil {
			t.Fatalf("ToneMapLinearToRGBA(%s): %v", tm, err)
		}
		if rgba.Bounds().Dx() != 64 || rgba.Bounds().Dy() != 32 {
			t.Fatalf("unexpected bounds %v", rgba.Bounds())
		}
	}
}
