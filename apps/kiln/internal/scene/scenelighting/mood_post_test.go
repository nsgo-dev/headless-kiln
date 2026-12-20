package scenelighting

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func encodeMood(t *testing.T, name string, opts MoodOptions) ([]byte, MoodApplyReport) {
	t.Helper()
	doc := sampleMoodScene()
	rep, err := ApplyMood(doc, name, opts)
	if err != nil {
		t.Fatalf("ApplyMood(%q, %+v): %v", name, opts, err)
	}
	out, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	return out, rep
}

func TestMoodPostNoneKeepsTodaysOutput(t *testing.T) {
	for _, name := range MoodPresetNames() {
		plain, plainRep := encodeMood(t, name, DefaultMoodOptions())
		none, noneRep := encodeMood(t, name, MoodOptions{Intensity: 1, Fog: 1, Post: "none", LUT: "ignored.cube"})
		if !bytes.Equal(plain, none) {
			t.Errorf("%s: -post none changed the scene:\n%s\nvs\n%s", name, plain, none)
		}
		if noneRep.Post != "" || noneRep.PostFields != nil || noneRep.LUT != "" || plainRep.Post != "" {
			t.Errorf("%s: -post none reported post fields: %+v", name, noneRep)
		}
	}
}

func TestMoodPostEveryPresetValidatesAndOwnsOnlyItsFields(t *testing.T) {
	for _, name := range MoodPresetNames() {
		t.Run(name, func(t *testing.T) {
			preset, err := LookupMoodPreset(name)
			if err != nil {
				t.Fatal(err)
			}
			if preset.Post.Summary == "" || preset.Post.Vignette.Strength <= 0 {
				t.Fatalf("preset %s has no calibrated post profile: %+v", name, preset.Post)
			}
			doc := sampleMoodScene()
			halfRes := true
			doc.Environment.Glow = &sceneformat.GlowDoc{HalfRes: halfRes}
			doc.Environment.AutoExposure = &sceneformat.AutoExposureDoc{MinEV: -2, MaxEV: 2}
			doc.Environment.Lens = &sceneformat.LensDoc{Vignette: &sceneformat.LensVignetteDoc{Strength: 0.9}}
			doc.Environment.ScreenEffects = []sceneformat.ScreenEffectDoc{{Effect: "vignette", Uniforms: map[string]any{"strength": 1.0}}}
			rep, err := ApplyMood(doc, name, MoodOptions{Intensity: 1, Fog: 1, Post: "preset", LUT: "grade.cube"})
			if err != nil {
				t.Fatalf("ApplyMood post preset: %v", err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("post profile scene does not validate: %v", err)
			}
			encoded, err := sceneformat.Encode(doc)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := sceneformat.Parse(encoded); err != nil {
				t.Fatalf("post profile scene does not round-trip: %v\n%s", err, encoded)
			}
			env := doc.Environment
			wantLUT := ""
			if preset.Post.Tint > 0 {
				wantLUT = "grade.cube"
			}
			if rep.Post != "preset" || rep.LUT != wantLUT || len(rep.PostFields) == 0 {
				t.Fatalf("report = %+v", rep)
			}
			for _, f := range rep.PostFields {
				if !strings.HasPrefix(f, "environment.") {
					t.Errorf("post field %q is not an environment path", f)
				}
			}
			if env.Adjustments.LUT != wantLUT || (wantLUT != "" && env.Adjustments.EffectiveLUTStrength() != 1) {
				t.Errorf("adjustments = %+v", env.Adjustments)
			}
			// Settings outside the profile stay as the scene had them.
			if env.Antialiasing != "msaa4x" || env.SSAO == nil || env.SSAO.Radius != 0.25 || env.AutoExposure == nil || env.AutoExposure.MaxEV != 2 || !env.Glow.HalfRes {
				t.Errorf("unowned settings changed: aa=%q ssao=%+v ae=%+v glow=%+v", env.Antialiasing, env.SSAO, env.AutoExposure, env.Glow)
			}
			if preset.Post.Bloom.Intensity == 0 && env.Glow.Intensity != nil {
				t.Errorf("%s writes no bloom but glow intensity became %v", name, *env.Glow.Intensity)
			}
			// The profile's vignette replaces the scene's, in screen effects only.
			vignettes := 0
			for _, e := range env.ScreenEffects {
				if e.Effect == "vignette" {
					vignettes++
					if e.Uniforms["strength"] != round4(float64(preset.Post.Vignette.Strength)) {
						t.Errorf("vignette strength = %v, want %v", e.Uniforms["strength"], preset.Post.Vignette.Strength)
					}
				}
			}
			if vignettes != 1 || (env.Lens != nil && env.Lens.Vignette != nil) {
				t.Errorf("want exactly the profile's vignette, got %d screen vignettes and lens %+v", vignettes, env.Lens)
			}
			if !slices.Contains(rep.PostFields, "environment.lens.vignette") {
				t.Errorf("removing the lens vignette was not reported: %v", rep.PostFields)
			}
		})
	}
}

func TestMoodPostLevelsScaleTheProfile(t *testing.T) {
	strength := func(post string) (vignette, saturation, grain float64) {
		doc := sampleMoodScene()
		if _, err := ApplyMood(doc, "horror", MoodOptions{Intensity: 1, Fog: 1, Post: post, LUT: "g.cube"}); err != nil {
			t.Fatalf("%s: %v", post, err)
		}
		env := doc.Environment
		return env.ScreenEffects[0].Uniforms["strength"].(float64), float64(env.Adjustments.Saturation), float64(env.Lens.Grain.Strength)
	}
	sv, ss, sg := strength("subtle")
	pv, ps, pg := strength("Preset")
	gv, gs, gg := strength("strong")
	if !(sv < pv && pv < gv) || !(sg < pg && pg < gg) {
		t.Errorf("vignette %v/%v/%v and grain %v/%v/%v do not grow subtle < preset < strong", sv, pv, gv, sg, pg, gg)
	}
	if !(ss > ps && ps > gs) || ps >= 0.58 {
		t.Errorf("horror saturation %v/%v/%v should fall below the look's 0.58 as the level grows", ss, ps, gs)
	}
}

func TestMoodPostLUTParsesAndIsDeterministic(t *testing.T) {
	for _, name := range MoodPresetNames() {
		a, err := MoodPostLUT(name, "preset")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := MoodPostLUT(name, "preset")
		if !bytes.Equal(a, b) {
			t.Fatalf("%s LUT is not deterministic", name)
		}
		preset, _ := LookupMoodPreset(name)
		if preset.Post.Tint == 0 {
			if a != nil {
				t.Errorf("%s has no tint but writes a LUT", name)
			}
			continue
		}
		lut, err := render3d.ParseCubeLUT(a)
		if err != nil {
			t.Fatalf("%s LUT does not parse: %v", name, err)
		}
		if lut.Size != moodLUTSize {
			t.Errorf("%s LUT size %d", name, lut.Size)
		}
		if _, err := lut.StripImage(); err != nil {
			t.Errorf("%s LUT strip: %v", name, err)
		}
		// Black and white keep their place within the tint, and the extremes move toward the profile's hues.
		hi, _ := moodTintChroma(preset.Post.HighlightTint)
		white := lut.Sample(math3d.Vec3{X: 0.9, Y: 0.9, Z: 0.9})
		got := [3]float64{float64(white.X), float64(white.Y), float64(white.Z)}
		for c := range 3 {
			if (hi[c] > 0.05 && got[c] <= 0.9) || (hi[c] < -0.05 && got[c] >= 0.9) {
				t.Errorf("%s: near-white %v does not move toward the highlight tint %v", name, got, hi)
			}
		}
	}
	if lut, err := MoodPostLUT("horror", "none"); err != nil || lut != nil {
		t.Errorf("MoodPostLUT none = %d bytes, %v; want nil", len(lut), err)
	}
}

func TestMoodPostErrors(t *testing.T) {
	if _, err := ApplyMood(sampleMoodScene(), "horror", MoodOptions{Intensity: 1, Fog: 1, Post: "loud"}); err == nil || !strings.Contains(err.Error(), "post level") {
		t.Errorf("unknown post level: %v", err)
	}
	if _, err := ApplyMood(sampleMoodScene(), "sunset", MoodOptions{Intensity: 1, Fog: 1, Post: "preset"}); err == nil || !strings.Contains(err.Error(), "LUT") {
		t.Errorf("post preset without a LUT path: %v", err)
	}
	if err := ValidateMoodPost("strong"); err != nil {
		t.Error(err)
	}
}
