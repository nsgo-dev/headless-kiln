package scenelighting

import (
	"bytes"
	"fmt"
	"hash/fnv"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// MoodPostSpec is a mood preset's post-processing profile, the look a Unity Volume profile or an Unreal post-process volume pairs with an atmosphere. A zero field is a setting the profile leaves to the scene.
type MoodPostSpec struct {
	Summary             string           `json:"summary"`
	Saturation          float32          `json:"saturation,omitempty"`
	Contrast            float32          `json:"contrast,omitempty"`
	ShadowTint          string           `json:"shadowTint,omitempty"`
	HighlightTint       string           `json:"highlightTint,omitempty"`
	Tint                float32          `json:"tint,omitempty"`
	Bloom               MoodBloomSpec    `json:"bloom,omitzero"`
	Vignette            MoodVignetteSpec `json:"vignette,omitzero"`
	Grain               float32          `json:"grain,omitempty"`
	GrainSize           float32          `json:"grainSize,omitempty"`
	ChromaticAberration float32          `json:"chromaticAberration,omitempty"`
	Distortion          float32          `json:"distortion,omitempty"`
}

// MoodBloomSpec is the environment.glow block of a post-processing profile; zero Intensity leaves glow alone.
type MoodBloomSpec struct {
	Intensity float32 `json:"intensity"`
	Threshold float32 `json:"threshold"`
	SoftKnee  float32 `json:"softKnee"`
	Radius    int     `json:"radius"`
}

// MoodVignetteSpec is the vignette screen effect of a post-processing profile; zero Strength leaves the scene's vignette alone.
type MoodVignetteSpec struct {
	Strength float32 `json:"strength"`
	Radius   float32 `json:"radius"`
	Softness float32 `json:"softness"`
	Color    string  `json:"color,omitempty"`
}

// moodPostProfiles holds each preset's calibrated post-processing profile. Saturation and Contrast multiply the preset's look; Tint is how far the colour grade LUT pushes shadows toward ShadowTint's hue and highlights toward HighlightTint's.
var moodPostProfiles = map[string]MoodPostSpec{
	"dungeon": {
		Summary:       "Torch-warm highlights over blue shadows, a heavy vignette, faint grain and soft torch bloom",
		Saturation:    0.95,
		Contrast:      1.04,
		ShadowTint:    "#2f4f8f",
		HighlightTint: "#ffa040",
		Tint:          0.30,
		Bloom:         MoodBloomSpec{Intensity: 0.35, Threshold: 1.0, SoftKnee: 0.6, Radius: 2},
		Vignette:      MoodVignetteSpec{Strength: 0.45, Radius: 0.42, Softness: 0.55},
		Grain:         0.035,
		GrainSize:     1.2,
	},
	"forest": {
		Summary:       "Green-teal shadows, sunlit warm highlights, gentle bloom on sun shafts and a light vignette",
		Saturation:    1.04,
		ShadowTint:    "#2f7a5a",
		HighlightTint: "#ffe9a8",
		Tint:          0.25,
		Bloom:         MoodBloomSpec{Intensity: 0.28, Threshold: 1.1, SoftKnee: 0.5, Radius: 2},
		Vignette:      MoodVignetteSpec{Strength: 0.20, Radius: 0.55, Softness: 0.6},
	},
	"desert": {
		Summary:       "Bleached amber highlights, warm brown shadows, sun-glare bloom and a faint vignette",
		Contrast:      1.03,
		ShadowTint:    "#8a5a30",
		HighlightTint: "#ffd08a",
		Tint:          0.28,
		Bloom:         MoodBloomSpec{Intensity: 0.32, Threshold: 1.2, SoftKnee: 0.5, Radius: 2},
		Vignette:      MoodVignetteSpec{Strength: 0.16, Radius: 0.6, Softness: 0.6},
	},
	"cyberpunk": {
		Summary:             "Cyan highlights over magenta shadows, strong neon bloom, chromatic fringing, grain and a vignette",
		Saturation:          1.06,
		Contrast:            1.03,
		ShadowTint:          "#a03cc8",
		HighlightTint:       "#40e8ff",
		Tint:                0.38,
		Bloom:               MoodBloomSpec{Intensity: 0.75, Threshold: 0.7, SoftKnee: 0.6, Radius: 3},
		Vignette:            MoodVignetteSpec{Strength: 0.32, Radius: 0.45, Softness: 0.55},
		Grain:               0.03,
		GrainSize:           1,
		ChromaticAberration: 0.006,
	},
	"snow": {
		Summary:       "Cold blue shadows, clean white highlights, snow-glare bloom and a light vignette",
		Saturation:    0.94,
		ShadowTint:    "#4f80c8",
		HighlightTint: "#e8f2ff",
		Tint:          0.22,
		Bloom:         MoodBloomSpec{Intensity: 0.30, Threshold: 1.0, SoftKnee: 0.5, Radius: 2},
		Vignette:      MoodVignetteSpec{Strength: 0.12, Radius: 0.6, Softness: 0.6},
	},
	"sunset": {
		Summary:       "Golden-hour highlights, violet shadows, soft wide bloom and a warm vignette",
		Saturation:    1.05,
		ShadowTint:    "#6a4aa8",
		HighlightTint: "#ffb060",
		Tint:          0.36,
		Bloom:         MoodBloomSpec{Intensity: 0.45, Threshold: 0.9, SoftKnee: 0.7, Radius: 3},
		Vignette:      MoodVignetteSpec{Strength: 0.26, Radius: 0.5, Softness: 0.6, Color: "#1a0c08"},
	},
	"horror": {
		Summary:             "Drained colour with no tint to bring any back, hard contrast, a tight vignette, heavy grain, chromatic fringing and slight barrel distortion",
		Saturation:          0.65,
		Contrast:            1.08,
		Vignette:            MoodVignetteSpec{Strength: 0.62, Radius: 0.32, Softness: 0.55},
		Grain:               0.08,
		GrainSize:           1.5,
		ChromaticAberration: 0.004,
		Distortion:          0.04,
	},
}

// moodPostLevels are the -post values in display order and how far each scales a profile: none writes nothing, subtle half the profile, preset the profile as calibrated and strong half again as much.
var moodPostLevels = []struct {
	name  string
	scale float64
}{
	{"none", 0},
	{"subtle", 0.5},
	{"preset", 1},
	{"strong", 1.5},
}

// moodLUTSize is the edge length of the colour grade .cube LUT; the grade is smooth, so 17 samples per channel interpolate it closely.
const moodLUTSize = 17

// MoodPostNames returns the post-processing levels ApplyMood accepts, in display order.
func MoodPostNames() []string {
	names := make([]string, len(moodPostLevels))
	for i, l := range moodPostLevels {
		names[i] = l.name
	}
	return names
}

// lookupMoodPost returns the canonical name and scale of a post-processing level; empty is none.
func lookupMoodPost(name string) (string, float64, error) {
	norm := strings.ToLower(strings.TrimSpace(name))
	if norm == "" {
		norm = "none"
	}
	for _, l := range moodPostLevels {
		if l.name == norm {
			return l.name, l.scale, nil
		}
	}
	return "", 0, fmt.Errorf("unknown mood post level %q (want one of: %s)", name, strings.Join(MoodPostNames(), ", "))
}

// ValidateMoodPost reports whether name is a post-processing level ApplyMood accepts.
func ValidateMoodPost(name string) error {
	_, _, err := lookupMoodPost(name)
	return err
}

// MoodPostLUT returns the .cube colour grade LUT the preset's profile names at post level post, or nil when that level writes no LUT. The caller writes it where MoodOptions.LUT points.
func MoodPostLUT(presetName, post string) ([]byte, error) {
	preset, err := LookupMoodPreset(presetName)
	if err != nil {
		return nil, err
	}
	_, k, err := lookupMoodPost(post)
	if err != nil {
		return nil, err
	}
	if k == 0 || preset.Post.Tint <= 0 {
		return nil, nil
	}
	return moodGradeLUT(preset.Name, preset.Post, k)
}

// moodGradeLUT bakes a split-tone grade: each colour moves by the chroma of ShadowTint weighted by 4*luma*(1-luma)^2 and of HighlightTint weighted by luma^2, Tint*k of the way, so neutral midtones keep their brightness and the extremes take the profile's hues.
func moodGradeLUT(name string, p MoodPostSpec, k float64) ([]byte, error) {
	shadow, err := moodTintChroma(p.ShadowTint)
	if err != nil {
		return nil, fmt.Errorf("mood %s shadow tint: %w", name, err)
	}
	highlight, err := moodTintChroma(p.HighlightTint)
	if err != nil {
		return nil, fmt.Errorf("mood %s highlight tint: %w", name, err)
	}
	amount := clamp01(float64(p.Tint) * k)
	var buf bytes.Buffer
	fmt.Fprintf(&buf, "# kiln mood %s colour grade, tint %s\n", name, strconv.FormatFloat(amount, 'f', 4, 64))
	fmt.Fprintf(&buf, "TITLE \"kiln mood %s\"\nLUT_3D_SIZE %d\nDOMAIN_MIN 0.0 0.0 0.0\nDOMAIN_MAX 1.0 1.0 1.0\n", name, moodLUTSize)
	step := 1.0 / float64(moodLUTSize-1)
	for b := range moodLUTSize {
		for g := range moodLUTSize {
			for r := range moodLUTSize {
				in := [3]float64{float64(r) * step, float64(g) * step, float64(b) * step}
				luma := moodLuma(in)
				// The shadow weight peaks in the dark tones and is 0 at black, so the grade never lifts black into a colour.
				ws := float64(4*luma) * (1 - luma) * (1 - luma)
				wh := luma * luma
				var out [3]float64
				for c := range 3 {
					// Each product is rounded on its own so no GOARCH fuses them into a multiply-add, keeping the file the same everywhere.
					shift := float64(ws*shadow[c]) + float64(wh*highlight[c])
					out[c] = clamp01(in[c] + float64(amount*shift))
				}
				fmt.Fprintf(&buf, "%.6f %.6f %.6f\n", out[0], out[1], out[2])
			}
		}
	}
	return buf.Bytes(), nil
}

// moodTintChroma returns a #rrggbb colour's offset from its own Rec. 709 luma, the hue a tint adds without changing brightness.
func moodTintChroma(hex string) ([3]float64, error) {
	s := strings.TrimPrefix(hex, "#")
	if len(s) != 6 {
		return [3]float64{}, fmt.Errorf("want #rrggbb, got %q", hex)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("want #rrggbb, got %q", hex)
	}
	c := [3]float64{float64(v>>16&0xff) / 255, float64(v>>8&0xff) / 255, float64(v&0xff) / 255}
	l := moodLuma(c)
	return [3]float64{c[0] - l, c[1] - l, c[2] - l}, nil
}

func moodLuma(c [3]float64) float64 {
	return float64(0.2126*c[0]) + float64(0.7152*c[1]) + float64(0.0722*c[2])
}

// round4 rounds v to 4 decimal places, keeping its sign, for clean YAML numbers.
func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func clamp01(v float64) float64 {
	return math.Max(0, math.Min(1, v))
}

// moodPostScale moves a multiplier m that far from 1 by k: subtle halves its effect and strong adds half again.
func moodPostScale(m float32, k float64) float64 {
	return 1 + (float64(m)-1)*k
}

// moodGrainSeed is a fixed film grain seed per preset, so the same preset always draws the same grain pattern.
func moodGrainSeed(name string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return int(h.Sum32() & sceneformat.MaxFilmGrainSeed)
}

// applyMoodPost writes the profile p, scaled by k, into env and returns the fields it wrote, in a fixed order. env.Adjustments holds the preset's look already; every setting p leaves at zero stays as the scene had it.
func applyMoodPost(env *sceneformat.EnvironmentDoc, name string, p MoodPostSpec, k float64, lut string) ([]string, error) {
	var fields []string
	adj := env.Adjustments
	if p.Saturation > 0 {
		adj.Saturation = roundFloat32(float64(adj.EffectiveSaturation()) * moodPostScale(p.Saturation, k))
		fields = append(fields, "environment.adjustments.saturation")
	}
	if p.Contrast > 0 {
		adj.Contrast = roundFloat32(float64(adj.EffectiveContrast()) * moodPostScale(p.Contrast, k))
		fields = append(fields, "environment.adjustments.contrast")
	}
	if p.Tint > 0 {
		if lut == "" {
			return nil, fmt.Errorf("mood %s post profile grades through a LUT, so MoodOptions.LUT must name where MoodPostLUT's file goes", name)
		}
		one := float32(1)
		adj.LUT = lut
		adj.LUTStrength = &one
		fields = append(fields, "environment.adjustments.lut", "environment.adjustments.lutStrength")
	}
	if b := p.Bloom; b.Intensity > 0 {
		glow := env.Glow
		if glow == nil {
			glow = &sceneformat.GlowDoc{}
			env.Glow = glow
		}
		intensity := roundFloat32(float64(b.Intensity) * k)
		threshold, knee := b.Threshold, b.SoftKnee
		glow.Intensity, glow.Threshold, glow.SoftKnee, glow.Radius = &intensity, &threshold, &knee, b.Radius
		fields = append(fields, "environment.glow.intensity", "environment.glow.threshold", "environment.glow.softKnee", "environment.glow.radius")
	}
	if v := p.Vignette; v.Strength > 0 {
		color := v.Color
		if color == "" {
			color = "#000000"
		}
		// The vignette goes in screenEffects rather than lens.vignette: Kiln's renderer draws both, but NSGo Game's scenemodel.RenderImage applies screen effects and leaves Environment.LensChain to the caller (nsgo-game v0.7.0 pkg/scenemodel/lens.go:128), so only this one shows in every renderer.
		effect := sceneformat.ScreenEffectDoc{Effect: "vignette", Uniforms: map[string]any{
			"strength": round4(clamp01(float64(v.Strength) * k)),
			"radius":   round4(float64(v.Radius)),
			"softness": round4(float64(v.Softness)),
			"color":    color,
		}}
		kept := make([]sceneformat.ScreenEffectDoc, 0, len(env.ScreenEffects)+1)
		placed := false
		for _, e := range env.ScreenEffects {
			if e.Effect != "vignette" {
				kept = append(kept, e)
			} else if !placed {
				kept = append(kept, effect)
				placed = true
			}
		}
		if !placed {
			kept = append(kept, effect)
		}
		env.ScreenEffects = kept
		fields = append(fields, "environment.screenEffects.vignette")
		if l := env.Lens; l != nil && l.Vignette != nil {
			// The profile owns the vignette, so a lens vignette a game would draw on top of it goes, and so does the lens block once nothing else is left in it.
			l.Vignette = nil
			if l.Distortion == nil && l.ChromaticAberration == 0 && l.Grain == nil {
				env.Lens = nil
			}
			fields = append(fields, "environment.lens.vignette")
		}
	}
	lens := func() *sceneformat.LensDoc {
		if env.Lens == nil {
			env.Lens = &sceneformat.LensDoc{}
		}
		return env.Lens
	}
	if p.Distortion != 0 {
		// Positive K1 is barrel distortion, which pulls the edges in; Scale zooms in about as far so the frame stays filled.
		k1 := float32(round4(float64(p.Distortion) * k))
		scale := roundFloat32(1 + math.Abs(float64(k1)))
		lens().Distortion = &sceneformat.LensDistortionDoc{K1: k1, Scale: &scale}
		fields = append(fields, "environment.lens.distortion")
	}
	if p.ChromaticAberration > 0 {
		lens().ChromaticAberration = roundFloat32(float64(p.ChromaticAberration) * k)
		fields = append(fields, "environment.lens.chromaticAberration")
	}
	if p.Grain > 0 {
		size := p.GrainSize
		if size <= 0 {
			size = 1
		}
		lens().Grain = &sceneformat.FilmGrainDoc{Strength: roundFloat32(clamp01(float64(p.Grain) * k)), Size: &size, Seed: moodGrainSeed(name)}
		fields = append(fields, "environment.lens.grain")
	}
	return fields, nil
}
