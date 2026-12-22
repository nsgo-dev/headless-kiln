package mediasprite

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// SplatBiome selects a built-in 4-layer terrain splatting rule set and procedural PBR palette.
type SplatBiome string

const (
	SplatBiomeAlpine   SplatBiome = "alpine"
	SplatBiomeDesert   SplatBiome = "desert"
	SplatBiomeVolcanic SplatBiome = "volcanic"
	SplatBiomeCoastal  SplatBiome = "coastal"
	SplatBiomeForest   SplatBiome = "forest"
	SplatBiomeTundra   SplatBiome = "tundra"

	DefaultSplatBiome          = SplatBiomeAlpine
	DefaultSplatContrast       = 0.2
	MinSplatContrast           = 0.01
	MaxSplatContrast           = 1.0
	DefaultSplatNoise          = 0.15
	MinSplatNoise              = 0.0
	MaxSplatNoise              = 1.0
	DefaultSplatHeightScale    = 16.0
	DefaultSplatTiling         = 4.0
	DefaultSplatLayerSize      = 128
	MinSplatLayerSize          = 16
	MaxSplatLayerSize          = 1024
	DefaultSplatSeed           = int64(42)
	DefaultSplatNormalStrength = 1.0

	// MaxSplatLayers is the most terrain layers a splatmap pair carries: layers 0..3 in splatmap 0 RGBA and 4..7 in splatmap 1 RGBA, matching NSGo Game terrains.
	MaxSplatLayers = 8
)

// SplatBiomes returns all supported built-in terrain splatting biomes in stable order.
func SplatBiomes() []string {
	return []string{
		string(SplatBiomeAlpine),
		string(SplatBiomeDesert),
		string(SplatBiomeVolcanic),
		string(SplatBiomeCoastal),
		string(SplatBiomeForest),
		string(SplatBiomeTundra),
	}
}

// ParseSplatBiome parses and validates a biome preset name.
func ParseSplatBiome(s string) (SplatBiome, error) {
	v := SplatBiome(strings.ToLower(strings.TrimSpace(s)))
	if v == "" {
		return DefaultSplatBiome, nil
	}
	switch v {
	case SplatBiomeAlpine, SplatBiomeDesert, SplatBiomeVolcanic, SplatBiomeCoastal, SplatBiomeForest, SplatBiomeTundra:
		return v, nil
	default:
		return "", fmt.Errorf("unknown biome %q (want %s)", s, strings.Join(SplatBiomes(), ", "))
	}
}

// SplatLayerRule controls how one RGBA splatmap channel responds to terrain altitude, slope and concavity.
type SplatLayerRule struct {
	Name          string  `json:"name"`
	MinAltitude   float64 `json:"minAltitude"`
	MaxAltitude   float64 `json:"maxAltitude"`
	MinSlope      float64 `json:"minSlope"`
	MaxSlope      float64 `json:"maxSlope"`
	ConcavityBias float64 `json:"concavityBias"` // >0 prefers concave valleys/crevices, <0 prefers convex ridges
	Weight        float64 `json:"weight"`        // multiplier (>0, default 1)
	Falloff       float64 `json:"falloff"`       // transition softness (>0, default 0.12)
	HeightBias    float64 `json:"heightBias"`    // optional height-lerp elevation bias
	// Conditions further restrict the layer to where terrain data maps pass them.
	Conditions []SplatMapCondition `json:"conditions,omitempty"`
}

// BiomeLayerRules returns the 4 channel rules (R, G, B, A) for a built-in biome preset.
func BiomeLayerRules(biome SplatBiome) [4]SplatLayerRule {
	switch biome {
	case SplatBiomeDesert:
		return [4]SplatLayerRule{
			{Name: "sand", MinAltitude: 0.0, MaxAltitude: 0.65, MinSlope: 0.0, MaxSlope: 0.34, ConcavityBias: 0.05, Weight: 1.0, Falloff: 0.14, HeightBias: 0.0},
			{Name: "sandstone", MinAltitude: 0.22, MaxAltitude: 1.0, MinSlope: 0.28, MaxSlope: 1.0, ConcavityBias: -0.25, Weight: 1.25, Falloff: 0.12, HeightBias: 0.08},
			{Name: "dry_clay", MinAltitude: 0.0, MaxAltitude: 0.32, MinSlope: 0.0, MaxSlope: 0.18, ConcavityBias: 0.45, Weight: 1.15, Falloff: 0.10, HeightBias: -0.04},
			{Name: "gravel", MinAltitude: 0.45, MaxAltitude: 1.0, MinSlope: 0.08, MaxSlope: 0.45, ConcavityBias: 0.0, Weight: 1.0, Falloff: 0.14, HeightBias: 0.04},
		}
	case SplatBiomeVolcanic:
		return [4]SplatLayerRule{
			{Name: "basalt", MinAltitude: 0.15, MaxAltitude: 1.0, MinSlope: 0.28, MaxSlope: 1.0, ConcavityBias: -0.30, Weight: 1.3, Falloff: 0.12, HeightBias: 0.10},
			{Name: "ash", MinAltitude: 0.30, MaxAltitude: 1.0, MinSlope: 0.0, MaxSlope: 0.40, ConcavityBias: 0.0, Weight: 1.05, Falloff: 0.14, HeightBias: 0.0},
			{Name: "obsidian_scree", MinAltitude: 0.05, MaxAltitude: 0.58, MinSlope: 0.10, MaxSlope: 0.52, ConcavityBias: 0.35, Weight: 1.1, Falloff: 0.12, HeightBias: 0.05},
			{Name: "lava_crust", MinAltitude: 0.0, MaxAltitude: 0.26, MinSlope: 0.0, MaxSlope: 0.24, ConcavityBias: 0.50, Weight: 1.2, Falloff: 0.10, HeightBias: -0.02},
		}
	case SplatBiomeCoastal:
		return [4]SplatLayerRule{
			{Name: "wet_sand", MinAltitude: 0.0, MaxAltitude: 0.26, MinSlope: 0.0, MaxSlope: 0.28, ConcavityBias: 0.10, Weight: 1.2, Falloff: 0.10, HeightBias: -0.02},
			{Name: "coastal_grass", MinAltitude: 0.26, MaxAltitude: 0.90, MinSlope: 0.0, MaxSlope: 0.36, ConcavityBias: 0.0, Weight: 1.05, Falloff: 0.14, HeightBias: 0.02},
			{Name: "sea_cliff", MinAltitude: 0.0, MaxAltitude: 1.0, MinSlope: 0.30, MaxSlope: 1.0, ConcavityBias: -0.30, Weight: 1.3, Falloff: 0.12, HeightBias: 0.10},
			{Name: "pebbles", MinAltitude: 0.12, MaxAltitude: 0.48, MinSlope: 0.05, MaxSlope: 0.35, ConcavityBias: 0.40, Weight: 1.1, Falloff: 0.12, HeightBias: 0.06},
		}
	case SplatBiomeForest:
		return [4]SplatLayerRule{
			{Name: "moss_grass", MinAltitude: 0.20, MaxAltitude: 0.78, MinSlope: 0.0, MaxSlope: 0.36, ConcavityBias: 0.05, Weight: 1.05, Falloff: 0.14, HeightBias: 0.02},
			{Name: "mud_loam", MinAltitude: 0.0, MaxAltitude: 0.38, MinSlope: 0.0, MaxSlope: 0.28, ConcavityBias: 0.45, Weight: 1.15, Falloff: 0.12, HeightBias: -0.04},
			{Name: "granite_rock", MinAltitude: 0.0, MaxAltitude: 1.0, MinSlope: 0.30, MaxSlope: 1.0, ConcavityBias: -0.30, Weight: 1.3, Falloff: 0.12, HeightBias: 0.10},
			{Name: "leaf_litter", MinAltitude: 0.45, MaxAltitude: 1.0, MinSlope: 0.0, MaxSlope: 0.42, ConcavityBias: 0.10, Weight: 1.05, Falloff: 0.14, HeightBias: 0.0},
		}
	case SplatBiomeTundra:
		// Snow reaches far lower than in alpine terrain, over lichen-covered lowlands and boggy hollows.
		return [4]SplatLayerRule{
			{Name: "lichen_grass", MinAltitude: 0.0, MaxAltitude: 0.44, MinSlope: 0.0, MaxSlope: 0.34, ConcavityBias: 0.05, Weight: 1.05, Falloff: 0.14, HeightBias: 0.0},
			{Name: "frost_rock", MinAltitude: 0.0, MaxAltitude: 1.0, MinSlope: 0.30, MaxSlope: 1.0, ConcavityBias: -0.30, Weight: 1.3, Falloff: 0.12, HeightBias: 0.10},
			{Name: "permafrost_mud", MinAltitude: 0.0, MaxAltitude: 0.24, MinSlope: 0.0, MaxSlope: 0.22, ConcavityBias: 0.45, Weight: 1.15, Falloff: 0.10, HeightBias: -0.04},
			{Name: "snow", MinAltitude: 0.40, MaxAltitude: 1.0, MinSlope: 0.0, MaxSlope: 0.50, ConcavityBias: 0.05, Weight: 1.2, Falloff: 0.12, HeightBias: 0.03},
		}
	default: // SplatBiomeAlpine
		return [4]SplatLayerRule{
			{Name: "meadow", MinAltitude: 0.0, MaxAltitude: 0.56, MinSlope: 0.0, MaxSlope: 0.36, ConcavityBias: 0.10, Weight: 1.05, Falloff: 0.14, HeightBias: 0.0},
			{Name: "cliff_rock", MinAltitude: 0.0, MaxAltitude: 1.0, MinSlope: 0.28, MaxSlope: 1.0, ConcavityBias: -0.30, Weight: 1.3, Falloff: 0.12, HeightBias: 0.10},
			{Name: "scree", MinAltitude: 0.18, MaxAltitude: 0.74, MinSlope: 0.14, MaxSlope: 0.52, ConcavityBias: 0.40, Weight: 1.1, Falloff: 0.12, HeightBias: 0.05},
			{Name: "snow", MinAltitude: 0.58, MaxAltitude: 1.0, MinSlope: 0.0, MaxSlope: 0.50, ConcavityBias: 0.05, Weight: 1.2, Falloff: 0.12, HeightBias: 0.03},
		}
	}
}

// ParseSplatLayerRules parses a comma-separated list of up to MaxSplatLayers custom layer rules, overriding the corresponding layers of base. Entries past the end of base add layers, so they cannot be empty.
// Each entry has the form "[name=]minAlt-maxAlt:minSlope-maxSlope[:concavity[:weight]][:map>t|:map<t...]", where the trailing conditions test data maps such as flow and deposition and replace the base rule's.
func ParseSplatLayerRules(spec string, base []SplatLayerRule) ([]SplatLayerRule, error) {
	out := append([]SplatLayerRule(nil), base...)
	s := strings.TrimSpace(spec)
	if s == "" {
		return out, nil
	}
	parts := strings.Split(s, ",")
	if len(parts) > MaxSplatLayers {
		return out, fmt.Errorf("at most %d layer rules allowed, got %d", MaxSplatLayers, len(parts))
	}
	for i, raw := range parts {
		entry := strings.TrimSpace(raw)
		if i >= len(out) {
			if entry == "" {
				return out, fmt.Errorf("layer %d has no base rule, so its entry cannot be empty", i)
			}
			out = append(out, SplatLayerRule{Name: fmt.Sprintf("layer_%d", i), Weight: 1})
		}
		if entry == "" {
			continue
		}
		rule := out[i]
		if name, rest, hasName := strings.Cut(entry, "="); hasName {
			name = strings.TrimSpace(name)
			if name != "" {
				rule.Name = name
			}
			entry = strings.TrimSpace(rest)
		}
		fields := strings.Split(entry, ":")
		nPos := len(fields)
		for k, f := range fields {
			if isSplatMapCondition(f) {
				nPos = k
				break
			}
		}
		if nPos < 2 || nPos > 4 {
			return out, fmt.Errorf("layer %d rule %q: want [name=]minAlt-maxAlt:minSlope-maxSlope[:concavity[:weight]][:map>t|:map<t...]", i, raw)
		}
		conds := fields[nPos:]
		fields = fields[:nPos]
		if len(conds) > 0 {
			rule.Conditions = nil
		}
		for _, f := range conds {
			if !isSplatMapCondition(f) {
				return out, fmt.Errorf("layer %d rule %q: field %q follows a data map condition; conditions come last", i, raw, f)
			}
			c, err := parseSplatMapCondition(f)
			if err != nil {
				return out, fmt.Errorf("layer %d: %w", i, err)
			}
			rule.Conditions = append(rule.Conditions, c)
		}
		minAlt, maxAlt, err := parseUnitRange(fields[0])
		if err != nil {
			return out, fmt.Errorf("layer %d altitude range: %w", i, err)
		}
		minSlope, maxSlope, err := parseUnitRange(fields[1])
		if err != nil {
			return out, fmt.Errorf("layer %d slope range: %w", i, err)
		}
		rule.MinAltitude = minAlt
		rule.MaxAltitude = maxAlt
		rule.MinSlope = minSlope
		rule.MaxSlope = maxSlope
		if len(fields) >= 3 && strings.TrimSpace(fields[2]) != "" {
			c, err := strconv.ParseFloat(strings.TrimSpace(fields[2]), 64)
			if err != nil || math.IsNaN(c) || math.IsInf(c, 0) || c < -1 || c > 1 {
				return out, fmt.Errorf("layer %d concavity must be in [-1, 1], got %q", i, fields[2])
			}
			rule.ConcavityBias = c
		}
		if len(fields) >= 4 && strings.TrimSpace(fields[3]) != "" {
			w, err := strconv.ParseFloat(strings.TrimSpace(fields[3]), 64)
			if err != nil || math.IsNaN(w) || math.IsInf(w, 0) || w <= 0 {
				return out, fmt.Errorf("layer %d weight must be > 0, got %q", i, fields[3])
			}
			rule.Weight = w
		}
		out[i] = rule
	}
	return out, nil
}

func parseUnitRange(s string) (float64, float64, error) {
	aStr, bStr, ok := strings.Cut(strings.TrimSpace(s), "-")
	if !ok {
		return 0, 0, fmt.Errorf("want min-max, got %q", s)
	}
	lo, err1 := strconv.ParseFloat(strings.TrimSpace(aStr), 64)
	hi, err2 := strconv.ParseFloat(strings.TrimSpace(bStr), 64)
	if err1 != nil || err2 != nil || math.IsNaN(lo) || math.IsNaN(hi) || lo < 0 || hi > 1 || lo > hi {
		return 0, 0, fmt.Errorf("want 0 <= min <= max <= 1, got %q", s)
	}
	return lo, hi, nil
}

// SplatGenerateOptions configures splatmap generation from a grayscale heightmap.
type SplatGenerateOptions struct {
	Heightmap image.Image
	Biome     SplatBiome
	// Rules replaces the biome's 4 layer rules when set; 5 to MaxSplatLayers rules add a second splatmap.
	Rules       []SplatLayerRule
	Noise       float64
	Contrast    float64
	HeightScale float64
	// HeightScaleZ replaces HeightScale between rows when they are spaced differently from columns, as in a geographic elevation grid; 0 uses HeightScale.
	HeightScaleZ float64
	Seed         int64
	// Maps holds the data maps that rule conditions test, each the size of Heightmap.
	Maps map[SplatMap]image.Image
	// Wrap samples slope and concavity across the heightmap's opposite borders, for a heightmap that tiles, instead of clamping at its edges.
	Wrap bool
}

// SplatGenerateResult holds the generated normalized splatmaps and terrain statistics.
type SplatGenerateResult struct {
	Splatmap *image.NRGBA
	// Splatmap1 carries layers 4..7 in RGBA when more than 4 layers are generated, and is nil otherwise.
	Splatmap1     *image.NRGBA
	Width         int
	Height        int
	Biome         SplatBiome
	Noise         float64
	Contrast      float64
	LayerNames    []string
	Coverage      []float64 // percentage [0..100] per layer
	MeanAltitude  float64
	MeanSlope     float64
	MeanConcavity float64
}

// GenerateSplatmap computes altitude, slope and concavity/curvature from opts.Heightmap
// and produces normalized splatmaps whose layer weights sum to 255 at every pixel across both maps.
func GenerateSplatmap(opts SplatGenerateOptions) (*SplatGenerateResult, error) {
	if opts.Heightmap == nil {
		return nil, fmt.Errorf("splat: heightmap image is required")
	}
	biome := opts.Biome
	if biome == "" {
		biome = DefaultSplatBiome
	}
	if _, err := ParseSplatBiome(string(biome)); err != nil {
		return nil, err
	}
	noiseAmt := opts.Noise
	if math.IsNaN(noiseAmt) || math.IsInf(noiseAmt, 0) || noiseAmt < MinSplatNoise || noiseAmt > MaxSplatNoise {
		return nil, fmt.Errorf("splat: noise must be between %.2f and %.2f, got %v", MinSplatNoise, MaxSplatNoise, noiseAmt)
	}
	contrast := opts.Contrast
	if contrast == 0 {
		contrast = DefaultSplatContrast
	}
	if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < MinSplatContrast || contrast > MaxSplatContrast {
		return nil, fmt.Errorf("splat: contrast must be between %.2f and %.2f, got %v", MinSplatContrast, MaxSplatContrast, contrast)
	}
	heightScale := opts.HeightScale
	if heightScale == 0 {
		heightScale = DefaultSplatHeightScale
	}
	if math.IsNaN(heightScale) || math.IsInf(heightScale, 0) || heightScale <= 0 {
		return nil, fmt.Errorf("splat: height scale must be > 0, got %v", heightScale)
	}
	heightScaleZ, err := splatHeightScaleZ(opts.HeightScaleZ, heightScale)
	if err != nil {
		return nil, err
	}

	biomeRules := BiomeLayerRules(biome)
	rules := biomeRules[:]
	if opts.Rules != nil {
		rules = opts.Rules
	}
	n := len(rules)
	if n < 1 || n > MaxSplatLayers {
		return nil, fmt.Errorf("splat: layer count must be between 1 and %d, got %d", MaxSplatLayers, n)
	}

	heights, w, h, err := extractHeightGrid(opts.Heightmap)
	if err != nil {
		return nil, err
	}
	condGrids, err := splatConditionGrids(rules, opts.Maps, w, h)
	if err != nil {
		return nil, err
	}

	maps := newSplatmaps(w, h, n)
	sumCov := make([]float64, n)
	var sumAlt, sumSlope, sumConc float64
	invN := 1.0 / float64(w*h)

	rawW := make([]float64, n)
	pseudoH := make([]float64, n)
	biases := make([]float64, n)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			alt := heights[y*w+x]
			slope, conc := sampleHeightFeatures(heights, w, h, x, y, heightScale, heightScaleZ, opts.Wrap)

			sumAlt += alt
			sumSlope += slope
			sumConc += conc

			u := float64(x) / float64(max(w, 1))
			v := float64(y) / float64(max(h, 1))

			for c := 0; c < n; c++ {
				r := rules[c]
				falloff := r.Falloff
				if falloff <= 0 {
					falloff = 0.12
				}
				wt := r.Weight
				if wt <= 0 {
					wt = 1.0
				}
				nVal := 0.0
				if noiseAmt > 0 {
					// Per-layer offset multi-octave fBM breakup in [-1, 1].
					nVal = (splatFBM(u*6.0+float64(c)*13.7, v*6.0+float64(c)*7.3, 4, opts.Seed+int64(c)*1013) - 0.5) * 2.0
				}
				altSample := mediatexpack.Clamp01(alt + nVal*noiseAmt*0.35)
				slopeSample := mediatexpack.Clamp01(slope + nVal*noiseAmt*0.25)

				altMatch := bandMatch(altSample, r.MinAltitude, r.MaxAltitude, falloff)
				slopeMatch := bandMatch(slopeSample, r.MinSlope, r.MaxSlope, falloff)
				concFactor := 1.0 + r.ConcavityBias*conc
				if concFactor < 0.05 {
					concFactor = 0.05
				}
				score := wt * altMatch * slopeMatch * concFactor
				for k, cd := range r.Conditions {
					score *= cd.match(condGrids[c][k][y*w+x], falloff)
				}
				if noiseAmt > 0 {
					score *= 1.0 + nVal*noiseAmt*0.4
				}
				if score < 0 {
					score = 0
				}
				rawW[c] = score
				// Organic micro-height for contrast-controlled splat edge sharpening.
				hNoise := splatFBM(u*14.0+float64(c)*5.1, v*14.0+float64(c)*9.7, 3, opts.Seed+7919+int64(c)*3571)
				pseudoH[c] = mediatexpack.Clamp01(0.5 + (hNoise-0.5)*(0.4+0.6*noiseAmt))
				biases[c] = r.HeightBias
			}

			normW := normalizeWeights(rawW)
			blended := heightLerpWeights(normW, pseudoH, biases, contrast)
			q := quantizeSplatWeights(blended)
			setSplatTexel(maps, x, y, q)
			for c := 0; c < n; c++ {
				sumCov[c] += float64(q[c]) / 255.0
			}
		}
	}

	names := make([]string, n)
	cov := make([]float64, n)
	for i := 0; i < n; i++ {
		names[i] = rules[i].Name
		if names[i] == "" {
			names[i] = fmt.Sprintf("layer_%d", i)
		}
		cov[i] = round2(sumCov[i] * invN * 100.0)
	}

	res := &SplatGenerateResult{
		Splatmap:      maps[0],
		Width:         w,
		Height:        h,
		Biome:         biome,
		Noise:         noiseAmt,
		Contrast:      contrast,
		LayerNames:    names,
		Coverage:      cov,
		MeanAltitude:  round4(sumAlt * invN),
		MeanSlope:     round4(sumSlope * invN),
		MeanConcavity: round4(sumConc * invN),
	}
	if len(maps) > 1 {
		res.Splatmap1 = maps[1]
	}
	return res, nil
}

// newSplatmaps allocates one RGBA splatmap per 4 layers.
func newSplatmaps(w, h, layers int) []*image.NRGBA {
	maps := make([]*image.NRGBA, (layers+3)/4)
	for i := range maps {
		maps[i] = image.NewNRGBA(image.Rect(0, 0, w, h))
	}
	return maps
}

// setSplatTexel writes layer weights q into the RGBA channels of maps at (x, y); channels past the last layer stay 0.
func setSplatTexel(maps []*image.NRGBA, x, y int, q []uint8) {
	for c, v := range q {
		m := maps[c/4]
		m.Pix[m.PixOffset(x, y)+c%4] = v
	}
}

// HeightLerpWeights evaluates the Unreal/Unity/Blender 4-layer height-lerp blending equation:
//
//	e_i       = w_i * (h_i + bias_i)   (with a small floor so w_i > 0 remains positive)
//	max_h     = max(e_0, e_1, e_2, e_3)
//	threshold = max(0, max_h - contrast)
//	b_i       = max(0, e_i - threshold)
//	blend_i   = b_i / sum(b)
//
// Smaller contrast (e.g. 0.05..0.2) produces crisp stone-through-mud height transitions;
// contrast -> 1.0 approaches smooth linear weight blending.
func HeightLerpWeights(weights, heights, biases [4]float64, contrast float64) [4]float64 {
	return [4]float64(heightLerpWeights(weights[:], heights[:], biases[:], contrast))
}

// heightLerpWeights is HeightLerpWeights for any number of layers.
func heightLerpWeights(weights, heights, biases []float64, contrast float64) []float64 {
	w := normalizeWeights(weights)
	if contrast < 1e-4 {
		contrast = 1e-4
	}
	eff := make([]float64, len(w))
	maxH := 0.0
	for i := range w {
		if w[i] <= 0 {
			continue
		}
		h := mediatexpack.Clamp01(heights[i]) + biases[i]
		if h < 0.01 {
			h = 0.01
		}
		e := w[i] * h
		eff[i] = e
		if e > maxH {
			maxH = e
		}
	}
	if maxH <= 0 {
		return w
	}
	threshold := maxH - contrast
	if threshold < 0 {
		threshold = 0
	}
	b := make([]float64, len(w))
	sum := 0.0
	for i := range w {
		if w[i] <= 0 {
			continue
		}
		v := eff[i] - threshold
		if v > 0 {
			b[i] = v
			sum += v
		}
	}
	if sum <= 1e-12 {
		return w
	}
	inv := 1.0 / sum
	for i := range b {
		b[i] *= inv
	}
	return b
}

// NormalizeSplatRGBA quantizes 4 non-negative weights into an RGBA pixel whose channels
// satisfy int(R) + int(G) + int(B) + int(A) == 255 using deterministic largest-remainder rounding.
func NormalizeSplatRGBA(weights [4]float64) color.NRGBA {
	q := quantizeSplatWeights(weights[:])
	return color.NRGBA{R: q[0], G: q[1], B: q[2], A: q[3]}
}

// QuantizeSplatWeights quantizes non-negative layer weights into bytes that sum to exactly 255 using deterministic largest-remainder rounding.
func QuantizeSplatWeights(weights []float64) []uint8 {
	return quantizeSplatWeights(weights)
}

func quantizeSplatWeights(weights []float64) []uint8 {
	w := normalizeWeights(weights)
	floors := make([]int, len(w))
	rems := make([]float64, len(w))
	sum := 0
	for i := range w {
		scaled := w[i] * 255.0
		fl := int(math.Floor(scaled))
		if fl < 0 {
			fl = 0
		}
		if fl > 255 {
			fl = 255
		}
		floors[i] = fl
		rems[i] = scaled - float64(fl)
		sum += fl
	}
	deficit := 255 - sum
	for deficit > 0 {
		best := 0
		for i := 1; i < len(w); i++ {
			if rems[i] > rems[best] {
				best = i
			}
		}
		floors[best]++
		rems[best] = -1.0
		deficit--
	}
	out := make([]uint8, len(w))
	for i, f := range floors {
		out[i] = uint8(f)
	}
	return out
}

// ReorientNormal blends detail onto base using Reoriented Normal Mapping (RNM,
// Barré-Brisebois & Hill 2012) in OpenGL (+Y) tangent space.
func ReorientNormal(base, detail [3]float64) [3]float64 {
	b := normalizeVec3(base)
	d := normalizeVec3(detail)
	t := [3]float64{b[0], b[1], b[2] + 1.0}
	u := [3]float64{-d[0], -d[1], d[2]}
	dot := t[0]*u[0] + t[1]*u[1] + t[2]*u[2]
	out := [3]float64{
		t[0]*dot - u[0]*t[2],
		t[1]*dot - u[1]*t[2],
		t[2]*dot - u[2]*t[2],
	}
	out = normalizeVec3(out)
	if out[2] < 0.01 {
		out[2] = 0.01
		out = normalizeVec3(out)
	}
	return out
}

// SplatMaterialLayer defines one PBR material layer (R, G, B or A) for height-lerp compositing.
type SplatMaterialLayer struct {
	Name       string
	Albedo     *image.NRGBA
	Normal     *image.NRGBA
	Height     *image.NRGBA
	ORM        *image.NRGBA
	HeightBias float64
}

// SplatBakeOptions configures the height-lerp PBR composite baker.
type SplatBakeOptions struct {
	Splatmap image.Image
	// Splatmap1 drives layers 4..7 in RGBA; it is required when Layers lists more than 4 layers.
	Splatmap1 image.Image
	Heightmap image.Image // optional macro heightmap for RNM normal reorientation
	Biome     SplatBiome
	// Layers lists up to MaxSplatLayers layers; layers 0..3 without an albedo fall back to the biome's procedural layers, and layers 4..7 need their own albedo.
	Layers      []SplatMaterialLayer
	Contrast    float64
	HeightScale float64
	// HeightScaleZ replaces HeightScale between heightmap rows, as in SplatGenerateOptions; 0 uses HeightScale.
	HeightScaleZ   float64
	Tiling         float64
	LayerSize      int
	NormalStrength float64
	Seed           int64
}

// SplatPixelStats summarizes baked PBR surface statistics across all output pixels.
type SplatPixelStats struct {
	MeanAlbedo     [3]float64 `json:"meanAlbedo"`
	MeanAO         float64    `json:"meanAO"`
	MeanRoughness  float64    `json:"meanRoughness"`
	MeanMetallic   float64    `json:"meanMetallic"`
	MeanNormalZ    float64    `json:"meanNormalZ"`
	SharpPixelsPct float64    `json:"sharpPixelsPct"`
}

// SplatBakeResult holds the baked composite PBR maps and coverage statistics.
type SplatBakeResult struct {
	Albedo      *image.NRGBA
	Normal      *image.NRGBA
	ORM         *image.NRGBA
	Width       int
	Height      int
	Biome       SplatBiome
	Contrast    float64
	Tiling      float64
	LayerNames  []string
	RawCoverage []float64
	Coverage    []float64
	Stats       SplatPixelStats
}

// BakeSplatPBR composites 4 to 8 PBR layers driven by opts.Splatmap using height-lerp blending
// and Reoriented Normal Mapping (RNM), outputting albedo, normal and ORM maps.
func BakeSplatPBR(opts SplatBakeOptions) (*SplatBakeResult, error) {
	if opts.Splatmap == nil {
		return nil, fmt.Errorf("splat: splatmap image is required")
	}
	biome := opts.Biome
	if biome == "" {
		biome = DefaultSplatBiome
	}
	if _, err := ParseSplatBiome(string(biome)); err != nil {
		return nil, err
	}
	contrast := opts.Contrast
	if contrast == 0 {
		contrast = DefaultSplatContrast
	}
	if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast < MinSplatContrast || contrast > MaxSplatContrast {
		return nil, fmt.Errorf("splat: contrast must be between %.2f and %.2f, got %v", MinSplatContrast, MaxSplatContrast, contrast)
	}
	tiling := opts.Tiling
	if tiling == 0 {
		tiling = DefaultSplatTiling
	}
	if math.IsNaN(tiling) || math.IsInf(tiling, 0) || tiling <= 0 {
		return nil, fmt.Errorf("splat: tiling must be > 0, got %v", tiling)
	}
	layerSize := opts.LayerSize
	if layerSize == 0 {
		layerSize = DefaultSplatLayerSize
	}
	if layerSize < MinSplatLayerSize || layerSize > MaxSplatLayerSize {
		return nil, fmt.Errorf("splat: layer size must be between %d and %d, got %d", MinSplatLayerSize, MaxSplatLayerSize, layerSize)
	}
	normalStrength := opts.NormalStrength
	if normalStrength == 0 {
		normalStrength = DefaultSplatNormalStrength
	}
	if math.IsNaN(normalStrength) || math.IsInf(normalStrength, 0) || normalStrength < 0 {
		return nil, fmt.Errorf("splat: normal strength must be >= 0, got %v", normalStrength)
	}
	heightScale := opts.HeightScale
	if heightScale == 0 {
		heightScale = DefaultSplatHeightScale
	}
	heightScaleZ, err := splatHeightScaleZ(opts.HeightScaleZ, heightScale)
	if err != nil {
		return nil, err
	}

	splat := mediatexpack.InternalToNRGBA(opts.Splatmap)
	w := splat.Bounds().Dx()
	h := splat.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("splat: splatmap image is empty")
	}
	n := max(4, len(opts.Layers))
	if n > MaxSplatLayers {
		return nil, fmt.Errorf("splat: at most %d layers, got %d", MaxSplatLayers, n)
	}
	maps := []*image.NRGBA{splat}
	switch {
	case n > 4 && opts.Splatmap1 == nil:
		return nil, fmt.Errorf("splat: %d layers need a second splatmap for layers 5-%d", n, n)
	case n <= 4 && opts.Splatmap1 != nil:
		return nil, fmt.Errorf("splat: a second splatmap needs more than 4 layers")
	case opts.Splatmap1 != nil:
		splat1 := mediatexpack.InternalToNRGBA(opts.Splatmap1)
		if splat1.Bounds().Dx() != w || splat1.Bounds().Dy() != h {
			return nil, fmt.Errorf("splat: second splatmap is %dx%d, want %dx%d like the first", splat1.Bounds().Dx(), splat1.Bounds().Dy(), w, h)
		}
		maps = append(maps, splat1)
	}
	in := make([]SplatMaterialLayer, n)
	copy(in, opts.Layers)
	for i := 4; i < n; i++ {
		if in[i].Albedo == nil {
			return nil, fmt.Errorf("splat: layer %d needs an albedo image; only layers 1-4 have biome defaults", i+1)
		}
	}

	// Fill any missing layers from deterministic procedural biome PBR materials.
	needProcedural := false
	for i := 0; i < 4; i++ {
		if in[i].Albedo == nil {
			needProcedural = true
			break
		}
	}
	var procLayers [4]SplatMaterialLayer
	if needProcedural {
		var err error
		procLayers, err = GenerateBiomeLayers(biome, layerSize, opts.Seed)
		if err != nil {
			return nil, err
		}
	}

	layers := make([]SplatMaterialLayer, n)
	names := make([]string, n)
	biases := make([]float64, n)
	for i := 0; i < n; i++ {
		L := in[i]
		if L.Albedo == nil {
			L = procLayers[i]
		} else {
			if L.Name == "" && i < 4 {
				L.Name = BiomeLayerRules(biome)[i].Name
			}
			if L.Height == nil {
				L.Height = deriveHeightFromAlbedo(L.Albedo)
			}
			if L.Normal == nil {
				L.Normal = deriveNormalFromHeight(L.Height, 2.5)
			}
			if L.ORM == nil {
				L.ORM = deriveDefaultORM(L.Height)
			}
		}
		layers[i] = L
		names[i] = L.Name
		if names[i] == "" {
			names[i] = fmt.Sprintf("layer_%d", i)
		}
		biases[i] = L.HeightBias
	}

	// Optional macro normal field derived from heightmap for RNM reorientation.
	var macroHeights []float64
	var mw, mh int
	if opts.Heightmap != nil {
		var err error
		macroHeights, mw, mh, err = extractHeightGrid(opts.Heightmap)
		if err != nil {
			return nil, err
		}
	}

	albedoOut := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalOut := image.NewNRGBA(image.Rect(0, 0, w, h))
	ormOut := image.NewNRGBA(image.Rect(0, 0, w, h))

	rawCovSum := make([]float64, n)
	effCovSum := make([]float64, n)
	texel := make([]float64, n)
	hSamples := make([]float64, n)
	aSamples := make([][3]float64, n)
	nSamples := make([][3]float64, n)
	oSamples := make([][3]float64, n)
	var sumAlb [3]float64
	var sumAO, sumRough, sumMetal, sumNZ float64
	sharpCount := 0
	invN := 1.0 / float64(w*h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)

			for c := range texel {
				m := maps[c/4]
				texel[c] = float64(m.Pix[m.PixOffset(x, y)+c%4]) / 255.0
			}
			rawW := normalizeWeights(texel)

			tu := u * tiling
			tv := v * tiling

			for i := 0; i < n; i++ {
				hSamples[i], aSamples[i], nSamples[i], oSamples[i] = 0, [3]float64{}, [3]float64{}, [3]float64{}
				if rawW[i] <= 0 {
					continue
				}
				hSamples[i] = sampleTiledLuma(layers[i].Height, tu, tv)
				aSamples[i] = sampleTiledRGB(layers[i].Albedo, tu, tv)
				nSamples[i] = sampleTiledNormal(layers[i].Normal, tu, tv, normalStrength)
				oSamples[i] = sampleTiledRGB(layers[i].ORM, tu, tv)
			}

			blend := heightLerpWeights(rawW, hSamples, biases, contrast)

			var alb [3]float64
			var orm [3]float64
			var pdX, pdY float64
			maxB := 0.0
			for i := 0; i < n; i++ {
				bw := blend[i]
				rawCovSum[i] += rawW[i]
				effCovSum[i] += bw
				if bw > maxB {
					maxB = bw
				}
				if bw <= 0 {
					continue
				}
				alb[0] += bw * aSamples[i][0]
				alb[1] += bw * aSamples[i][1]
				alb[2] += bw * aSamples[i][2]

				orm[0] += bw * oSamples[i][0]
				orm[1] += bw * oSamples[i][1]
				orm[2] += bw * oSamples[i][2]

				nz := nSamples[i][2]
				if nz < 0.05 {
					nz = 0.05
				}
				pdX += bw * (nSamples[i][0] / nz)
				pdY += bw * (nSamples[i][1] / nz)
			}
			if maxB >= 0.90 {
				sharpCount++
			}

			layerN := normalizeVec3([3]float64{pdX, pdY, 1.0})
			macroN := [3]float64{0, 0, 1}
			if len(macroHeights) > 0 {
				mx := clampInt(int(u*float64(mw)), 0, mw-1)
				my := clampInt(int(v*float64(mh)), 0, mh-1)
				macroN = sampleMacroNormal(macroHeights, mw, mh, mx, my, heightScale, heightScaleZ)
			}
			finalN := ReorientNormal(macroN, layerN)

			albedoOut.SetNRGBA(x, y, color.NRGBA{
				R: mediatexpack.QuantizeU8(alb[0]),
				G: mediatexpack.QuantizeU8(alb[1]),
				B: mediatexpack.QuantizeU8(alb[2]),
				A: 255,
			})
			normalOut.SetNRGBA(x, y, color.NRGBA{
				R: mediatexpack.QuantizeU8(finalN[0]*0.5 + 0.5),
				G: mediatexpack.QuantizeU8(finalN[1]*0.5 + 0.5),
				B: mediatexpack.QuantizeU8(finalN[2]*0.5 + 0.5),
				A: 255,
			})
			ormOut.SetNRGBA(x, y, color.NRGBA{
				R: mediatexpack.QuantizeU8(orm[0]),
				G: mediatexpack.QuantizeU8(orm[1]),
				B: mediatexpack.QuantizeU8(orm[2]),
				A: 255,
			})

			sumAlb[0] += alb[0]
			sumAlb[1] += alb[1]
			sumAlb[2] += alb[2]
			sumAO += orm[0]
			sumRough += orm[1]
			sumMetal += orm[2]
			sumNZ += finalN[2]
		}
	}

	rawCov := make([]float64, n)
	effCov := make([]float64, n)
	for i := 0; i < n; i++ {
		rawCov[i] = round2(rawCovSum[i] * invN * 100.0)
		effCov[i] = round2(effCovSum[i] * invN * 100.0)
	}

	return &SplatBakeResult{
		Albedo:      albedoOut,
		Normal:      normalOut,
		ORM:         ormOut,
		Width:       w,
		Height:      h,
		Biome:       biome,
		Contrast:    contrast,
		Tiling:      tiling,
		LayerNames:  names,
		RawCoverage: rawCov,
		Coverage:    effCov,
		Stats: SplatPixelStats{
			MeanAlbedo:     [3]float64{round4(sumAlb[0] * invN), round4(sumAlb[1] * invN), round4(sumAlb[2] * invN)},
			MeanAO:         round4(sumAO * invN),
			MeanRoughness:  round4(sumRough * invN),
			MeanMetallic:   round4(sumMetal * invN),
			MeanNormalZ:    round4(sumNZ * invN),
			SharpPixelsPct: round2(float64(sharpCount) * invN * 100.0),
		},
	}, nil
}

// proceduralLayerSpec defines the visual & PBR parameters for one built-in biome layer.
type proceduralLayerSpec struct {
	name       string
	colorA     [3]float64 // crevice / dark color
	colorB     [3]float64 // peak / light color
	roughness  float64
	roughVar   float64
	metallic   float64
	pattern    string // "grass", "rock", "sand", "snow", "mud", "strata", "cobble", "lava"
	freq       int
	normalGain float64
	heightBias float64
}

func biomeProceduralSpecs(biome SplatBiome) [4]proceduralLayerSpec {
	switch biome {
	case SplatBiomeDesert:
		return [4]proceduralLayerSpec{
			{name: "sand", colorA: [3]float64{0.72, 0.58, 0.37}, colorB: [3]float64{0.87, 0.75, 0.53}, roughness: 0.78, roughVar: 0.08, metallic: 0.0, pattern: "sand", freq: 6, normalGain: 2.2, heightBias: 0.0},
			{name: "sandstone", colorA: [3]float64{0.56, 0.34, 0.22}, colorB: [3]float64{0.78, 0.54, 0.36}, roughness: 0.84, roughVar: 0.10, metallic: 0.0, pattern: "strata", freq: 5, normalGain: 4.5, heightBias: 0.08},
			{name: "dry_clay", colorA: [3]float64{0.52, 0.44, 0.34}, colorB: [3]float64{0.73, 0.65, 0.54}, roughness: 0.88, roughVar: 0.08, metallic: 0.0, pattern: "mud", freq: 7, normalGain: 3.0, heightBias: -0.04},
			{name: "gravel", colorA: [3]float64{0.46, 0.41, 0.35}, colorB: [3]float64{0.68, 0.62, 0.54}, roughness: 0.86, roughVar: 0.12, metallic: 0.02, pattern: "cobble", freq: 9, normalGain: 4.0, heightBias: 0.04},
		}
	case SplatBiomeVolcanic:
		return [4]proceduralLayerSpec{
			{name: "basalt", colorA: [3]float64{0.14, 0.14, 0.16}, colorB: [3]float64{0.31, 0.31, 0.34}, roughness: 0.80, roughVar: 0.12, metallic: 0.04, pattern: "rock", freq: 6, normalGain: 5.0, heightBias: 0.10},
			{name: "ash", colorA: [3]float64{0.28, 0.27, 0.27}, colorB: [3]float64{0.48, 0.47, 0.46}, roughness: 0.92, roughVar: 0.06, metallic: 0.0, pattern: "sand", freq: 5, normalGain: 2.0, heightBias: 0.0},
			{name: "obsidian_scree", colorA: [3]float64{0.08, 0.08, 0.11}, colorB: [3]float64{0.22, 0.23, 0.28}, roughness: 0.34, roughVar: 0.16, metallic: 0.15, pattern: "cobble", freq: 8, normalGain: 4.2, heightBias: 0.05},
			{name: "lava_crust", colorA: [3]float64{0.85, 0.24, 0.04}, colorB: [3]float64{0.16, 0.13, 0.13}, roughness: 0.72, roughVar: 0.18, metallic: 0.02, pattern: "lava", freq: 6, normalGain: 3.8, heightBias: -0.02},
		}
	case SplatBiomeCoastal:
		return [4]proceduralLayerSpec{
			{name: "wet_sand", colorA: [3]float64{0.48, 0.40, 0.29}, colorB: [3]float64{0.68, 0.59, 0.45}, roughness: 0.38, roughVar: 0.12, metallic: 0.0, pattern: "sand", freq: 6, normalGain: 1.8, heightBias: -0.02},
			{name: "coastal_grass", colorA: [3]float64{0.20, 0.35, 0.16}, colorB: [3]float64{0.42, 0.56, 0.26}, roughness: 0.80, roughVar: 0.10, metallic: 0.0, pattern: "grass", freq: 8, normalGain: 2.6, heightBias: 0.02},
			{name: "sea_cliff", colorA: [3]float64{0.24, 0.25, 0.27}, colorB: [3]float64{0.47, 0.48, 0.49}, roughness: 0.82, roughVar: 0.12, metallic: 0.02, pattern: "strata", freq: 5, normalGain: 4.8, heightBias: 0.10},
			{name: "pebbles", colorA: [3]float64{0.36, 0.35, 0.33}, colorB: [3]float64{0.62, 0.60, 0.56}, roughness: 0.58, roughVar: 0.14, metallic: 0.0, pattern: "cobble", freq: 10, normalGain: 4.0, heightBias: 0.06},
		}
	case SplatBiomeForest:
		return [4]proceduralLayerSpec{
			{name: "moss_grass", colorA: [3]float64{0.16, 0.30, 0.13}, colorB: [3]float64{0.34, 0.50, 0.22}, roughness: 0.82, roughVar: 0.10, metallic: 0.0, pattern: "grass", freq: 8, normalGain: 2.6, heightBias: 0.02},
			{name: "mud_loam", colorA: [3]float64{0.19, 0.14, 0.10}, colorB: [3]float64{0.34, 0.26, 0.19}, roughness: 0.64, roughVar: 0.16, metallic: 0.0, pattern: "mud", freq: 6, normalGain: 2.8, heightBias: -0.04},
			{name: "granite_rock", colorA: [3]float64{0.30, 0.31, 0.33}, colorB: [3]float64{0.56, 0.57, 0.58}, roughness: 0.82, roughVar: 0.12, metallic: 0.03, pattern: "rock", freq: 6, normalGain: 4.6, heightBias: 0.10},
			{name: "leaf_litter", colorA: [3]float64{0.33, 0.21, 0.11}, colorB: [3]float64{0.58, 0.39, 0.20}, roughness: 0.86, roughVar: 0.10, metallic: 0.0, pattern: "grass", freq: 10, normalGain: 2.8, heightBias: 0.0},
		}
	case SplatBiomeTundra:
		return [4]proceduralLayerSpec{
			{name: "lichen_grass", colorA: [3]float64{0.30, 0.31, 0.20}, colorB: [3]float64{0.52, 0.50, 0.34}, roughness: 0.86, roughVar: 0.10, metallic: 0.0, pattern: "grass", freq: 8, normalGain: 2.4, heightBias: 0.0},
			{name: "frost_rock", colorA: [3]float64{0.30, 0.32, 0.36}, colorB: [3]float64{0.58, 0.61, 0.66}, roughness: 0.80, roughVar: 0.12, metallic: 0.02, pattern: "rock", freq: 6, normalGain: 4.8, heightBias: 0.10},
			{name: "permafrost_mud", colorA: [3]float64{0.20, 0.17, 0.14}, colorB: [3]float64{0.38, 0.34, 0.29}, roughness: 0.58, roughVar: 0.16, metallic: 0.0, pattern: "mud", freq: 6, normalGain: 2.6, heightBias: -0.04},
			{name: "snow", colorA: [3]float64{0.82, 0.87, 0.93}, colorB: [3]float64{0.97, 0.98, 1.00}, roughness: 0.66, roughVar: 0.10, metallic: 0.0, pattern: "snow", freq: 5, normalGain: 1.6, heightBias: 0.03},
		}
	default: // SplatBiomeAlpine
		return [4]proceduralLayerSpec{
			{name: "meadow", colorA: [3]float64{0.21, 0.36, 0.16}, colorB: [3]float64{0.44, 0.58, 0.26}, roughness: 0.82, roughVar: 0.10, metallic: 0.0, pattern: "grass", freq: 8, normalGain: 2.6, heightBias: 0.0},
			{name: "cliff_rock", colorA: [3]float64{0.28, 0.29, 0.32}, colorB: [3]float64{0.54, 0.55, 0.58}, roughness: 0.84, roughVar: 0.12, metallic: 0.02, pattern: "rock", freq: 6, normalGain: 5.0, heightBias: 0.10},
			{name: "scree", colorA: [3]float64{0.38, 0.36, 0.34}, colorB: [3]float64{0.62, 0.60, 0.57}, roughness: 0.86, roughVar: 0.10, metallic: 0.02, pattern: "cobble", freq: 10, normalGain: 4.2, heightBias: 0.05},
			{name: "snow", colorA: [3]float64{0.80, 0.85, 0.92}, colorB: [3]float64{0.96, 0.98, 1.00}, roughness: 0.68, roughVar: 0.10, metallic: 0.0, pattern: "snow", freq: 5, normalGain: 1.8, heightBias: 0.03},
		}
	}
}

// GenerateBiomeLayers synthesizes 4 deterministic, seamlessly tileable procedural PBR layers
// (albedo, normal, height, ORM) for a built-in biome.
func GenerateBiomeLayers(biome SplatBiome, tileSize int, seed int64) ([4]SplatMaterialLayer, error) {
	var layers [4]SplatMaterialLayer
	if _, err := ParseSplatBiome(string(biome)); err != nil {
		return layers, err
	}
	if tileSize < MinSplatLayerSize || tileSize > MaxSplatLayerSize {
		return layers, fmt.Errorf("splat: tile size must be between %d and %d, got %d", MinSplatLayerSize, MaxSplatLayerSize, tileSize)
	}
	specs := biomeProceduralSpecs(biome)
	for i := 0; i < 4; i++ {
		layers[i] = synthesizeProceduralLayer(specs[i], tileSize, seed+int64(i)*7919)
	}
	return layers, nil
}

func synthesizeProceduralLayer(spec proceduralLayerSpec, size int, seed int64) SplatMaterialLayer {
	hGrid := make([]float64, size*size)
	albedo := image.NewNRGBA(image.Rect(0, 0, size, size))
	heightImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	orm := image.NewNRGBA(image.Rect(0, 0, size, size))

	p := spec.freq
	if p < 2 {
		p = 4
	}
	for y := 0; y < size; y++ {
		v := float64(y) / float64(size)
		for x := 0; x < size; x++ {
			u := float64(x) / float64(size)
			hv := evalPatternHeight(spec.pattern, u, v, p, seed)
			hGrid[y*size+x] = hv

			detail := periodicFBM(u, v, p*2, 3, seed+313)
			t := mediatexpack.Clamp01(0.7*hv + 0.3*detail)
			r := spec.colorA[0] + (spec.colorB[0]-spec.colorA[0])*t
			g := spec.colorA[1] + (spec.colorB[1]-spec.colorA[1])*t
			b := spec.colorA[2] + (spec.colorB[2]-spec.colorA[2])*t

			ao := mediatexpack.Clamp01(0.55 + 0.45*hv)
			rough := mediatexpack.Clamp01(spec.roughness + (0.5-hv)*spec.roughVar*2.0)
			metal := mediatexpack.Clamp01(spec.metallic)

			albedo.SetNRGBA(x, y, color.NRGBA{R: mediatexpack.QuantizeU8(r), G: mediatexpack.QuantizeU8(g), B: mediatexpack.QuantizeU8(b), A: 255})
			hvU8 := mediatexpack.QuantizeU8(hv)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hvU8, G: hvU8, B: hvU8, A: 255})
			orm.SetNRGBA(x, y, color.NRGBA{R: mediatexpack.QuantizeU8(ao), G: mediatexpack.QuantizeU8(rough), B: mediatexpack.QuantizeU8(metal), A: 255})
		}
	}

	normal := derivePeriodicNormal(hGrid, size, spec.normalGain)
	return SplatMaterialLayer{
		Name:       spec.name,
		Albedo:     albedo,
		Normal:     normal,
		Height:     heightImg,
		ORM:        orm,
		HeightBias: spec.heightBias,
	}
}

func evalPatternHeight(pattern string, u, v float64, period int, seed int64) float64 {
	switch pattern {
	case "rock":
		cell := periodicVoronoiF2MinusF1(u, v, period, seed)
		fbm := periodicFBM(u, v, period*2, 4, seed+101)
		return mediatexpack.Clamp01(0.55*math.Pow(mediatexpack.Clamp01(cell*1.4), 0.7) + 0.45*fbm)
	case "cobble":
		cell := periodicVoronoiF2MinusF1(u, v, period, seed)
		fbm := periodicFBM(u, v, period, 3, seed+211)
		return mediatexpack.Clamp01(0.75*math.Pow(mediatexpack.Clamp01(cell*1.6), 0.6) + 0.25*fbm)
	case "strata":
		warp := (periodicFBM(u, v, period, 3, seed+17) - 0.5) * 0.22
		bands := 0.5 + 0.5*math.Sin((v+warp)*float64(period)*2.0*math.Pi)
		fbm := periodicFBM(u, v, period*2, 4, seed+53)
		return mediatexpack.Clamp01(0.55*bands + 0.45*fbm)
	case "sand":
		warp := (periodicFBM(u, v, period, 2, seed+29) - 0.5) * 0.15
		ripples := 0.5 + 0.5*math.Sin((u*2.0+v+warp)*float64(period)*math.Pi)
		fine := periodicFBM(u, v, period*3, 3, seed+71)
		return mediatexpack.Clamp01(0.60*ripples + 0.40*fine)
	case "lava":
		cracks := periodicVoronoiF2MinusF1(u, v, period, seed)
		fbm := periodicFBM(u, v, period*2, 3, seed+89)
		crust := splatSmoothstep(0.06, 0.26, cracks)
		return mediatexpack.Clamp01(0.70*crust + 0.30*fbm)
	case "mud":
		fbm := periodicFBM(u, v, period, 4, seed+41)
		cracks := periodicVoronoiF2MinusF1(u, v, period, seed+97)
		return mediatexpack.Clamp01(0.35*splatSmoothstep(0.03, 0.22, cracks) + 0.65*fbm)
	case "snow":
		drifts := periodicFBM(u, v, period, 3, seed+61)
		sparkle := periodicFBM(u, v, period*4, 2, seed+131)
		return mediatexpack.Clamp01(0.80*drifts + 0.20*sparkle)
	default: // "grass"
		clumps := periodicFBM(u, v, period, 4, seed+11)
		blades := periodicFBM(u, v, period*3, 2, seed+149)
		return mediatexpack.Clamp01(0.65*clumps + 0.35*blades)
	}
}

// --- Heightmap feature extraction ---

func extractHeightGrid(src image.Image) ([]float64, int, int, error) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, 0, 0, fmt.Errorf("splat: heightmap image is empty")
	}
	grid := make([]float64, w*h)
	switch im := src.(type) {
	case interface{ NormalizedAt(x, y int) float64 }:
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				grid[y*w+x] = im.NormalizedAt(b.Min.X+x, b.Min.Y+y)
			}
		}
	case *image.Gray16:
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				grid[y*w+x] = float64(im.Gray16At(b.Min.X+x, b.Min.Y+y).Y) / 65535.0
			}
		}
	case *image.Gray:
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				grid[y*w+x] = float64(im.GrayAt(b.Min.X+x, b.Min.Y+y).Y) / 255.0
			}
		}
	default:
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				r, g, bl, _ := src.At(b.Min.X+x, b.Min.Y+y).RGBA()
				luma := (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(bl)) / 65535.0
				grid[y*w+x] = mediatexpack.Clamp01(luma)
			}
		}
	}
	return grid, w, h, nil
}

// splatHeightScaleZ returns the height scale between rows: scaleZ, or heightScale when it is 0.
func splatHeightScaleZ(scaleZ, heightScale float64) (float64, error) {
	if scaleZ == 0 {
		return heightScale, nil
	}
	if math.IsNaN(scaleZ) || math.IsInf(scaleZ, 0) || scaleZ < 0 {
		return 0, fmt.Errorf("splat: height scale along Z must be > 0, got %v", scaleZ)
	}
	return scaleZ, nil
}

// sampleHeightFeatures returns the slope and concavity at x, y; heightScale scales differences between columns and heightScaleZ between rows, and concavity takes their mean; wrap samples across the opposite borders instead of clamping at them.
func sampleHeightFeatures(heights []float64, w, h, x, y int, heightScale, heightScaleZ float64, wrap bool) (slope, concavity float64) {
	xm := clampInt(x-1, 0, w-1)
	xp := clampInt(x+1, 0, w-1)
	ym := clampInt(y-1, 0, h-1)
	yp := clampInt(y+1, 0, h-1)
	if wrap {
		xm, xp = (x-1+w)%w, (x+1)%w
		ym, yp = (y-1+h)%h, (y+1)%h
	}

	hC := heights[y*w+x]
	hL := heights[y*w+xm]
	hR := heights[y*w+xp]
	hU := heights[ym*w+x]
	hD := heights[yp*w+x]

	dx := (hR - hL) * 0.5 * heightScale
	dy := (hD - hU) * 0.5 * heightScaleZ
	grad := math.Hypot(dx, dy)
	slope = math.Atan(grad) / (math.Pi * 0.5)

	// Discrete Laplacian: positive when neighbours are higher (concave valley/crevice),
	// negative when centre is higher (convex ridge/peak).
	lap := (hL + hR + hU + hD - 4.0*hC) * ((heightScale + heightScaleZ) * 0.5) * 2.0
	concavity = math.Tanh(lap)
	return mediatexpack.Clamp01(slope), concavity
}

func sampleMacroNormal(heights []float64, w, h, x, y int, heightScale, heightScaleZ float64) [3]float64 {
	xm := clampInt(x-1, 0, w-1)
	xp := clampInt(x+1, 0, w-1)
	ym := clampInt(y-1, 0, h-1)
	yp := clampInt(y+1, 0, h-1)

	dx := (heights[y*w+xp] - heights[y*w+xm]) * 0.5 * heightScale
	dy := (heights[yp*w+x] - heights[ym*w+x]) * 0.5 * heightScaleZ
	// OpenGL +Y tangent-space normal: +X right, +Y up (opposite image +y down).
	return normalizeVec3([3]float64{-dx, dy, 1.0})
}

// --- Tiled bilinear samplers ---

func sampleTiledRGB(im *image.NRGBA, u, v float64) [3]float64 {
	w := im.Bounds().Dx()
	h := im.Bounds().Dy()
	fx := wrapFrac(u)*float64(w) - 0.5
	fy := wrapFrac(v)*float64(h) - 0.5
	x0 := modInt(int(math.Floor(fx)), w)
	y0 := modInt(int(math.Floor(fy)), h)
	x1 := (x0 + 1) % w
	y1 := (y0 + 1) % h
	tx := fx - math.Floor(fx)
	ty := fy - math.Floor(fy)

	p00 := im.PixOffset(x0, y0)
	p10 := im.PixOffset(x1, y0)
	p01 := im.PixOffset(x0, y1)
	p11 := im.PixOffset(x1, y1)

	w00 := (1 - tx) * (1 - ty)
	w10 := tx * (1 - ty)
	w01 := (1 - tx) * ty
	w11 := tx * ty

	var out [3]float64
	for c := 0; c < 3; c++ {
		val := w00*float64(im.Pix[p00+c]) +
			w10*float64(im.Pix[p10+c]) +
			w01*float64(im.Pix[p01+c]) +
			w11*float64(im.Pix[p11+c])
		out[c] = val / 255.0
	}
	return out
}

func sampleTiledLuma(im *image.NRGBA, u, v float64) float64 {
	rgb := sampleTiledRGB(im, u, v)
	return mediatexpack.Clamp01(0.2126*rgb[0] + 0.7152*rgb[1] + 0.0722*rgb[2])
}

func sampleTiledNormal(im *image.NRGBA, u, v, strength float64) [3]float64 {
	rgb := sampleTiledRGB(im, u, v)
	nx := (rgb[0]*2.0 - 1.0) * strength
	ny := (rgb[1]*2.0 - 1.0) * strength
	nz := rgb[2]*2.0 - 1.0
	if nz < 0.01 {
		nz = 0.01
	}
	return normalizeVec3([3]float64{nx, ny, nz})
}

func deriveHeightFromAlbedo(albedo *image.NRGBA) *image.NRGBA {
	w, h := albedo.Bounds().Dx(), albedo.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			off := albedo.PixOffset(x, y)
			luma := (0.2126*float64(albedo.Pix[off+0]) + 0.7152*float64(albedo.Pix[off+1]) + 0.0722*float64(albedo.Pix[off+2])) / 255.0
			v := mediatexpack.QuantizeU8(luma)
			out.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return out
}

func deriveNormalFromHeight(heightImg *image.NRGBA, gain float64) *image.NRGBA {
	w, h := heightImg.Bounds().Dx(), heightImg.Bounds().Dy()
	grid := make([]float64, w*h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			off := heightImg.PixOffset(x, y)
			grid[y*w+x] = (0.2126*float64(heightImg.Pix[off+0]) + 0.7152*float64(heightImg.Pix[off+1]) + 0.0722*float64(heightImg.Pix[off+2])) / 255.0
		}
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			dx := (grid[y*w+xp] - grid[y*w+xm]) * 0.5 * gain
			dy := (grid[yp*w+x] - grid[ym*w+x]) * 0.5 * gain
			n := normalizeVec3([3]float64{-dx, dy, 1.0})
			out.SetNRGBA(x, y, color.NRGBA{
				R: mediatexpack.QuantizeU8(n[0]*0.5 + 0.5),
				G: mediatexpack.QuantizeU8(n[1]*0.5 + 0.5),
				B: mediatexpack.QuantizeU8(n[2]*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return out
}

func derivePeriodicNormal(grid []float64, size int, gain float64) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		ym := (y - 1 + size) % size
		yp := (y + 1) % size
		for x := 0; x < size; x++ {
			xm := (x - 1 + size) % size
			xp := (x + 1) % size
			// Periodic Sobel gradient for crisp seamless tileable normals.
			dx := ((grid[ym*size+xp] + 2*grid[y*size+xp] + grid[yp*size+xp]) -
				(grid[ym*size+xm] + 2*grid[y*size+xm] + grid[yp*size+xm])) * 0.125 * gain
			dy := ((grid[yp*size+xm] + 2*grid[yp*size+x] + grid[yp*size+xp]) -
				(grid[ym*size+xm] + 2*grid[ym*size+x] + grid[ym*size+xp])) * 0.125 * gain
			n := normalizeVec3([3]float64{-dx, dy, 1.0})
			out.SetNRGBA(x, y, color.NRGBA{
				R: mediatexpack.QuantizeU8(n[0]*0.5 + 0.5),
				G: mediatexpack.QuantizeU8(n[1]*0.5 + 0.5),
				B: mediatexpack.QuantizeU8(n[2]*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return out
}

func deriveDefaultORM(heightImg *image.NRGBA) *image.NRGBA {
	w, h := heightImg.Bounds().Dx(), heightImg.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			off := heightImg.PixOffset(x, y)
			hv := float64(heightImg.Pix[off+0]) / 255.0
			ao := mediatexpack.QuantizeU8(0.65 + 0.35*hv)
			out.SetNRGBA(x, y, color.NRGBA{R: ao, G: 190, B: 0, A: 255})
		}
	}
	return out
}

// --- Deterministic periodic noise and math helpers ---

func splatHash2D(ix, iy int, seed int64) float64 {
	h := uint64(ix)*0x9e3779b185ebca87 ^ uint64(iy)*0xc2b2ae3d27d4eb4f ^ uint64(seed)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func splatValueNoise(x, y float64, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)
	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)
	n00 := splatHash2D(ix, iy, seed)
	n10 := splatHash2D(ix+1, iy, seed)
	n01 := splatHash2D(ix, iy+1, seed)
	n11 := splatHash2D(ix+1, iy+1, seed)
	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

func splatFBM(x, y float64, octaves int, seed int64) float64 {
	amp := 0.5
	freq := 1.0
	sum := 0.0
	norm := 0.0
	for i := 0; i < octaves; i++ {
		sum += amp * splatValueNoise(x*freq, y*freq, seed+int64(i)*1999)
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func periodicValueNoise(u, v float64, period int, seed int64) float64 {
	x := wrapFrac(u) * float64(period)
	y := wrapFrac(v) * float64(period)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)
	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	x0 := modInt(ix, period)
	x1 := (x0 + 1) % period
	y0 := modInt(iy, period)
	y1 := (y0 + 1) % period

	n00 := splatHash2D(x0, y0, seed)
	n10 := splatHash2D(x1, y0, seed)
	n01 := splatHash2D(x0, y1, seed)
	n11 := splatHash2D(x1, y1, seed)
	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

func periodicFBM(u, v float64, basePeriod, octaves int, seed int64) float64 {
	amp := 0.5
	period := basePeriod
	sum := 0.0
	norm := 0.0
	for i := 0; i < octaves; i++ {
		sum += amp * periodicValueNoise(u, v, period, seed+int64(i)*2971)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func periodicVoronoiF2MinusF1(u, v float64, period int, seed int64) float64 {
	x := wrapFrac(u) * float64(period)
	y := wrapFrac(v) * float64(period)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	f1 := 1e9
	f2 := 1e9
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := modInt(ix+dx, period)
			cy := modInt(iy+dy, period)
			px := float64(dx) + 0.15 + 0.70*splatHash2D(cx, cy, seed+17)
			py := float64(dy) + 0.15 + 0.70*splatHash2D(cx, cy, seed+59)
			d := math.Hypot(px-fx, py-fy)
			if d < f1 {
				f2 = f1
				f1 = d
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return mediatexpack.Clamp01(f2 - f1)
}

func bandMatch(v, lo, hi, falloff float64) float64 {
	if falloff <= 1e-6 {
		if v >= lo && v <= hi {
			return 1.0
		}
		return 0.0
	}
	inLo := 1.0
	if lo > 0 {
		inLo = splatSmoothstep(lo-falloff, lo+falloff, v)
	}
	inHi := 1.0
	if hi < 1 {
		inHi = 1.0 - splatSmoothstep(hi-falloff, hi+falloff, v)
	}
	return mediatexpack.Clamp01(inLo * inHi)
}

func splatSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := mediatexpack.Clamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

// normalizeWeights returns a copy of w with non-finite and negative weights zeroed, scaled to sum to 1, or all weight on layer 0 when nothing remains.
func normalizeWeights(in []float64) []float64 {
	w := make([]float64, len(in))
	sum := 0.0
	for i, v := range in {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			v = 0
		}
		w[i] = v
		sum += v
	}
	if sum <= 1e-12 {
		clear(w)
		if len(w) > 0 {
			w[0] = 1
		}
		return w
	}
	inv := 1.0 / sum
	for i := range w {
		w[i] *= inv
	}
	return w
}

func normalizeVec3(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l <= 1e-12 {
		return [3]float64{0, 0, 1}
	}
	inv := 1.0 / l
	return [3]float64{v[0] * inv, v[1] * inv, v[2] * inv}
}

func wrapFrac(v float64) float64 {
	f := v - math.Floor(v)
	if f < 0 {
		f += 1.0
	}
	return f
}

func modInt(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func round2(v float64) float64 {
	return math.Round(v*100.0) / 100.0
}

func round4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
