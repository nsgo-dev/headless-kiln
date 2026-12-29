package mediatexmagic

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

const (
	// DefaultTexLensFlareSize is the default square resolution of a synthesized lens-flare sprite.
	DefaultTexLensFlareSize = 256
	// MinTexLensFlareSize is the smallest allowed lens-flare resolution.
	MinTexLensFlareSize = 32
	// MaxTexLensFlareSize is the largest allowed lens-flare resolution.
	MaxTexLensFlareSize = 2048

	// DefaultTexLensFlarePreset is the default optical flare preset.
	DefaultTexLensFlarePreset = "sun"

	// DefaultTexLensFlareRays is the default diffraction ray count for starburst presets.
	DefaultTexLensFlareRays = 8
	// MinTexLensFlareRays is the minimum allowed diffraction ray count.
	MinTexLensFlareRays = 2
	// MaxTexLensFlareRays is the maximum allowed diffraction ray count.
	MaxTexLensFlareRays = 32

	// DefaultTexLensFlareBlades is the default aperture blade count for bokeh polygons.
	DefaultTexLensFlareBlades = 6
	// MinTexLensFlareBlades is the minimum allowed aperture blade count.
	MinTexLensFlareBlades = 3
	// MaxTexLensFlareBlades is the maximum allowed aperture blade count.
	MaxTexLensFlareBlades = 12

	// DefaultTexLensFlareIntensity is the default optical brightness multiplier.
	DefaultTexLensFlareIntensity = 1.0

	// DefaultTexLensFlareChromatic is the default rainbow dispersion strength on halos and rings.
	DefaultTexLensFlareChromatic = 0.35
	// MinTexLensFlareChromatic is the minimum allowed chromatic dispersion strength.
	MinTexLensFlareChromatic = 0.0
	// MaxTexLensFlareChromatic is the maximum allowed chromatic dispersion strength.
	MaxTexLensFlareChromatic = 1.0
)

// TexLensFlareOptions configures procedural optical lens-flare sprite synthesis.
type TexLensFlareOptions struct {
	Size          int
	Preset        string
	Color         string
	Rays          int
	Blades        int
	Intensity     float64
	Chromatic     float64
	TransparentBg bool
}

// DefaultTexLensFlareOptions returns TexLensFlareOptions populated with defaults.
func DefaultTexLensFlareOptions() TexLensFlareOptions {
	return TexLensFlareOptions{
		Size:          DefaultTexLensFlareSize,
		Preset:        DefaultTexLensFlarePreset,
		Rays:          DefaultTexLensFlareRays,
		Blades:        DefaultTexLensFlareBlades,
		Intensity:     DefaultTexLensFlareIntensity,
		Chromatic:     DefaultTexLensFlareChromatic,
		TransparentBg: false,
	}
}

// TexLensFlareReport summarizes a synthesized lens-flare sprite texture.
type TexLensFlareReport struct {
	Output        string  `json:"output,omitempty"`
	Size          int     `json:"size"`
	Preset        string  `json:"preset"`
	Rays          int     `json:"rays"`
	Blades        int     `json:"blades"`
	Intensity     float64 `json:"intensity"`
	TransparentBg bool    `json:"transparentBg"`
	PeakLuma      float64 `json:"peakLuma"`
	MeanLuma      float64 `json:"meanLuma"`
}

type tlflRGB struct {
	r, g, b float64
}

type tlflPresetSpec struct {
	name       string
	defaultHex string
}

var tlflPresets = []tlflPresetSpec{
	{name: "sun", defaultHex: "#FFB84D"},
	{name: "anamorphic", defaultHex: "#38B6FF"},
	{name: "bokeh", defaultHex: "#FFD28A"},
	{name: "sparkle", defaultHex: "#FFF2CC"},
	{name: "ring", defaultHex: "#66CCFF"},
}

// ListTexLensFlarePresets returns all supported lens-flare presets in canonical order.
func ListTexLensFlarePresets() []string {
	out := make([]string, len(tlflPresets))
	for i, p := range tlflPresets {
		out[i] = p.name
	}
	return out
}

// ParseTexLensFlarePreset validates and normalizes a lens-flare preset name.
func ParseTexLensFlarePreset(raw string) (string, error) {
	p := strings.ToLower(strings.TrimSpace(raw))
	for _, spec := range tlflPresets {
		if spec.name == p {
			return spec.name, nil
		}
	}
	return "", fmt.Errorf("unknown gen tex lensflare preset %q (want %s)", raw, strings.Join(ListTexLensFlarePresets(), ", "))
}

func tlflLookupPreset(name string) (tlflPresetSpec, error) {
	if strings.TrimSpace(name) == "" {
		name = DefaultTexLensFlarePreset
	}
	p := strings.ToLower(strings.TrimSpace(name))
	for _, spec := range tlflPresets {
		if spec.name == p {
			return spec, nil
		}
	}
	return tlflPresetSpec{}, fmt.Errorf("unknown gen tex lensflare preset %q (want %s)", name, strings.Join(ListTexLensFlarePresets(), ", "))
}

// TexLensFlare synthesizes a deterministic optical lens-flare VFX sprite texture.
func TexLensFlare(opts TexLensFlareOptions) (*image.NRGBA, TexLensFlareReport, error) {
	if opts.Size < MinTexLensFlareSize || opts.Size > MaxTexLensFlareSize {
		return nil, TexLensFlareReport{}, fmt.Errorf("gen tex lensflare: size must be between %d and %d, got %d", MinTexLensFlareSize, MaxTexLensFlareSize, opts.Size)
	}
	spec, err := tlflLookupPreset(opts.Preset)
	if err != nil {
		return nil, TexLensFlareReport{}, fmt.Errorf("gen tex lensflare: %w", err)
	}
	if opts.Rays < MinTexLensFlareRays || opts.Rays > MaxTexLensFlareRays {
		return nil, TexLensFlareReport{}, fmt.Errorf("gen tex lensflare: rays must be between %d and %d, got %d", MinTexLensFlareRays, MaxTexLensFlareRays, opts.Rays)
	}
	if opts.Blades < MinTexLensFlareBlades || opts.Blades > MaxTexLensFlareBlades {
		return nil, TexLensFlareReport{}, fmt.Errorf("gen tex lensflare: blades must be between %d and %d, got %d", MinTexLensFlareBlades, MaxTexLensFlareBlades, opts.Blades)
	}
	if math.IsNaN(opts.Intensity) || math.IsInf(opts.Intensity, 0) || opts.Intensity <= 0 {
		return nil, TexLensFlareReport{}, fmt.Errorf("gen tex lensflare: intensity must be finite and > 0, got %v", opts.Intensity)
	}
	if math.IsNaN(opts.Chromatic) || math.IsInf(opts.Chromatic, 0) || opts.Chromatic < MinTexLensFlareChromatic || opts.Chromatic > MaxTexLensFlareChromatic {
		return nil, TexLensFlareReport{}, fmt.Errorf("gen tex lensflare: chromatic must be between %g and %g, got %v", MinTexLensFlareChromatic, MaxTexLensFlareChromatic, opts.Chromatic)
	}

	tintHex := spec.defaultHex
	if strings.TrimSpace(opts.Color) != "" {
		tintHex = opts.Color
	}
	tint, err := tlflParseHexLinear(tintHex)
	if err != nil {
		return nil, TexLensFlareReport{}, diag.Usagef("-color: %v", err)
	}

	size := opts.Size
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	invSize := 2.0 / float64(size)

	var lumaSum, peakLuma float64
	for y := 0; y < size; y++ {
		ny := (float64(y)+0.5)*invSize - 1.0
		rowOff := y * img.Stride
		for x := 0; x < size; x++ {
			nx := (float64(x)+0.5)*invSize - 1.0
			r := math.Hypot(nx, ny)
			// Smooth zero attenuation before the texture border so additive quads never show square edges.
			edgeMask := tlflSmoothstep(0.98, 0.72, r)

			var lin tlflRGB
			if edgeMask > 0 {
				theta := math.Atan2(ny, nx)
				switch spec.name {
				case "sun":
					lin = tlflEvalSun(r, theta, tint, opts.Rays, opts.Chromatic)
				case "anamorphic":
					lin = tlflEvalAnamorphic(nx, ny, r, tint, opts.Chromatic)
				case "bokeh":
					lin = tlflEvalBokeh(r, theta, tint, opts.Blades, opts.Chromatic)
				case "sparkle":
					lin = tlflEvalSparkle(nx, ny, r, theta, tint, opts.Rays, opts.Chromatic)
				case "ring":
					lin = tlflEvalRing(r, tint, opts.Chromatic)
				}
				lin = tlflScaleRGB(lin, opts.Intensity*edgeMask)
			}

			sr := tlflLinearToSRGB(tlflToneMap(lin.r))
			sg := tlflLinearToSRGB(tlflToneMap(lin.g))
			sb := tlflLinearToSRGB(tlflToneMap(lin.b))

			var r8, g8, b8, a8 uint8
			if opts.TransparentBg {
				alpha := math.Max(sr, math.Max(sg, sb))
				if alpha > 0 {
					invA := 1.0 / alpha
					r8 = tlflFloatToByte(sr * invA)
					g8 = tlflFloatToByte(sg * invA)
					b8 = tlflFloatToByte(sb * invA)
					a8 = tlflFloatToByte(alpha)
				}
			} else {
				r8 = tlflFloatToByte(sr)
				g8 = tlflFloatToByte(sg)
				b8 = tlflFloatToByte(sb)
				a8 = 255
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = a8

			luma := (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
			if opts.TransparentBg {
				luma *= float64(a8) / 255.0
			}
			lumaSum += luma
			if luma > peakLuma {
				peakLuma = luma
			}
		}
	}

	report := TexLensFlareReport{
		Size:          size,
		Preset:        spec.name,
		Rays:          opts.Rays,
		Blades:        opts.Blades,
		Intensity:     opts.Intensity,
		TransparentBg: opts.TransparentBg,
		PeakLuma:      peakLuma,
		MeanLuma:      lumaSum / float64(size*size),
	}
	return img, report, nil
}

// TexLensFlareFile synthesizes a lens-flare sprite texture and writes it atomically as PNG.
func TexLensFlareFile(outPath string, opts TexLensFlareOptions) (TexLensFlareReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexLensFlareReport{}, fmt.Errorf("gen tex lensflare: output path is required")
	}
	img, report, err := TexLensFlare(opts)
	if err != nil {
		return TexLensFlareReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexLensFlareReport{}, fmt.Errorf("gen tex lensflare: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexLensFlareReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// tlflEvalSun synthesizes a hot core, N diffraction spikes, warm glow, and a chromatic rainbow halo.
func tlflEvalSun(r, theta float64, tint tlflRGB, rays int, chromatic float64) tlflRGB {
	white := tlflRGB{r: 1, g: 1, b: 1}
	warmCore := tlflLerpRGB(tint, white, 0.72)

	// Hot white core + inner bloom.
	core := math.Exp(-r*r/(0.055*0.055))*2.1 + math.Exp(-r*r/(0.14*0.14))*0.65
	col := tlflScaleRGB(warmCore, core)

	// Soft golden atmospheric glow.
	glow := math.Exp(-r*r/(0.36*0.36))*0.75 + math.Exp(-r/0.26)*0.22
	col = tlflAddRGB(col, tlflScaleRGB(tint, glow))

	// Primary and secondary interleaved diffraction spikes.
	n := float64(rays)
	primaryAng := math.Pow(0.5+0.5*math.Cos(theta*n), 18.0)
	primarySpike := primaryAng * math.Exp(-r/0.34) * 1.15
	secondaryAng := math.Pow(0.5+0.5*math.Cos(theta*n+math.Pi), 26.0)
	secondarySpike := secondaryAng * math.Exp(-r/0.20) * 0.42
	spikeTint := tlflLerpRGB(tint, white, 0.45)
	col = tlflAddRGB(col, tlflScaleRGB(spikeTint, primarySpike+secondarySpike))

	// Subtle chromatic rainbow halo ring.
	const rRing = 0.56
	const sigma = 0.052
	shift := chromatic * 0.058
	ringR := math.Exp(-tlflSq((r - (rRing + shift)) / sigma))
	ringG := math.Exp(-tlflSq((r - rRing) / sigma))
	ringB := math.Exp(-tlflSq((r - (rRing - shift)) / sigma))
	ringRGB := tlflRGB{r: ringR, g: ringG, b: ringB}
	ringColor := tlflLerpRGB(tlflMulRGB(ringRGB, tint), ringRGB, chromatic)
	col = tlflAddRGB(col, tlflScaleRGB(ringColor, 0.24+0.18*chromatic))

	return col
}

// tlflEvalAnamorphic synthesizes a cinematic horizontal streak with a crisp core and cool falloff.
func tlflEvalAnamorphic(nx, ny, r float64, tint tlflRGB, chromatic float64) tlflRGB {
	white := tlflRGB{r: 1, g: 1, b: 1}
	coreTint := tlflLerpRGB(tint, white, 0.78)

	// Crisp central lens core.
	core := math.Exp(-r*r/(0.048*0.048))*2.2 + math.Exp(-r*r/(0.12*0.12))*0.55
	col := tlflScaleRGB(coreTint, core)

	// Tight horizontal core streak + wider anamorphic glow.
	streakCore := math.Exp(-ny*ny/(0.018*0.018)) * math.Exp(-nx*nx/(0.50*0.50)) * 1.35
	streakGlow := math.Exp(-ny*ny/(0.058*0.058)) * math.Exp(-nx*nx/(0.68*0.68)) * 0.78
	col = tlflAddRGB(col, tlflScaleRGB(tlflLerpRGB(tint, white, 0.42), streakCore))
	col = tlflAddRGB(col, tlflScaleRGB(tint, streakGlow))

	// Subtle horizontal chromatic dispersion along the streak wings.
	if chromatic > 0 {
		ax := math.Abs(nx)
		shift := chromatic * 0.06
		wingY := math.Exp(-ny * ny / (0.032 * 0.032))
		wingR := math.Exp(-tlflSq((ax - (0.36 + shift)) / 0.22))
		wingG := math.Exp(-tlflSq((ax - 0.36) / 0.22))
		wingB := math.Exp(-tlflSq((ax - (0.36 - shift)) / 0.22))
		disp := tlflRGB{r: wingR * wingY, g: wingG * wingY, b: wingB * wingY}
		col = tlflAddRGB(col, tlflScaleRGB(disp, 0.28*chromatic))
	}

	// Soft elliptical vertical bloom near center.
	ellip := math.Exp(-(nx*nx/(0.22*0.22) + ny*ny/(0.14*0.14))) * 0.24
	col = tlflAddRGB(col, tlflScaleRGB(tint, ellip))

	return col
}

// tlflEvalBokeh synthesizes a polygonal aperture ghost disc with a bright edge ring and soft interior.
func tlflEvalBokeh(r, theta float64, tint tlflRGB, blades int, chromatic float64) tlflRGB {
	white := tlflRGB{r: 1, g: 1, b: 1}
	sector := 2.0 * math.Pi / float64(blades)
	// Wrap angle into [-sector/2, sector/2] for regular polygon distance.
	a := math.Mod(theta+math.Pi+sector*0.5, sector)
	if a < 0 {
		a += sector
	}
	a -= sector * 0.5

	// Keep circumradius inside 0.64 so all polygon vertices sit cleanly inside the border fade.
	const circumR = 0.64
	inradius := circumR * math.Cos(math.Pi/float64(blades))
	p := (r * math.Cos(a)) / inradius

	// Soft luminous aperture interior.
	interiorMask := tlflSmoothstep(1.03, 0.94, p)
	interior := interiorMask * (0.28 + 0.22*tlflSq(tlflClamp01(p)))
	col := tlflScaleRGB(tint, interior)

	// Bright spherical-aberration rim with radial chromatic fringe.
	const rimPos = 0.95
	const rimSigma = 0.055
	shift := chromatic * 0.045
	rimR := math.Exp(-tlflSq((p - (rimPos + shift)) / rimSigma))
	rimG := math.Exp(-tlflSq((p - rimPos) / rimSigma))
	rimB := math.Exp(-tlflSq((p - (rimPos - shift)) / rimSigma))
	rimRGB := tlflRGB{r: rimR, g: rimG, b: rimB}
	rimTint := tlflLerpRGB(tint, white, 0.55)
	rimColor := tlflLerpRGB(tlflMulRGB(rimRGB, rimTint), rimRGB, chromatic*0.65)
	col = tlflAddRGB(col, tlflScaleRGB(rimColor, 1.35))

	// Soft outer halo around the aperture edge.
	outer := math.Exp(-tlflSq((p-0.96)/0.14)) * 0.18
	col = tlflAddRGB(col, tlflScaleRGB(tint, outer))

	return col
}

// tlflEvalSparkle synthesizes a sharp 4-point RPG item-glint / critical-hit starburst.
func tlflEvalSparkle(nx, ny, r, theta float64, tint tlflRGB, rays int, chromatic float64) tlflRGB {
	white := tlflRGB{r: 1, g: 1, b: 1}
	coreTint := tlflLerpRGB(tint, white, 0.78)

	// Hot pinpoint diamond core.
	core := math.Exp(-r*r/(0.045*0.045))*2.3 + math.Exp(-r*r/(0.12*0.12))*0.52
	col := tlflScaleRGB(coreTint, core)

	// Sharp 4-point cardinal needles.
	ax := math.Abs(nx)
	ay := math.Abs(ny)
	hNeedle := math.Exp(-ay/(0.016+0.035*ax)) * math.Exp(-ax/0.36)
	vNeedle := math.Exp(-ax/(0.016+0.035*ay)) * math.Exp(-ay/0.36)
	cross4 := (hNeedle + vNeedle) * 1.15
	col = tlflAddRGB(col, tlflScaleRGB(tlflLerpRGB(tint, white, 0.5), cross4))

	// Secondary N-ray diffraction glints.
	n := float64(rays)
	secRays := math.Pow(0.5+0.5*math.Cos(theta*n), 24.0) * math.Exp(-r/0.24) * 0.48
	col = tlflAddRGB(col, tlflScaleRGB(tint, secRays))

	// Subtle chromatic shimmer along the glint halo.
	if chromatic > 0 {
		shift := chromatic * 0.045
		shR := math.Exp(-tlflSq((r - (0.28 + shift)) / 0.06))
		shG := math.Exp(-tlflSq((r - 0.28) / 0.06))
		shB := math.Exp(-tlflSq((r - (0.28 - shift)) / 0.06))
		col = tlflAddRGB(col, tlflScaleRGB(tlflRGB{r: shR, g: shG, b: shB}, 0.22*chromatic))
	}

	return col
}

// tlflEvalRing synthesizes a luminous circular energy halo with radial chromatic dispersion.
func tlflEvalRing(r float64, tint tlflRGB, chromatic float64) tlflRGB {
	white := tlflRGB{r: 1, g: 1, b: 1}
	const r0 = 0.52
	const sigma = 0.042
	shift := chromatic * 0.065

	ringR := math.Exp(-tlflSq((r - (r0 + shift)) / sigma))
	ringG := math.Exp(-tlflSq((r - r0) / sigma))
	ringB := math.Exp(-tlflSq((r - (r0 - shift)) / sigma))
	ringRGB := tlflRGB{r: ringR, g: ringG, b: ringB}

	ridgeTint := tlflLerpRGB(tint, white, 0.62)
	ringColor := tlflLerpRGB(tlflMulRGB(ringRGB, ridgeTint), ringRGB, chromatic*0.75)
	col := tlflScaleRGB(ringColor, 1.85)

	// Soft glowing aura around the primary ring.
	aura := math.Exp(-tlflSq((r-r0)/0.13)) * 0.45
	col = tlflAddRGB(col, tlflScaleRGB(tint, aura))

	// Subtle inner harmonic ring for optical depth.
	inner := math.Exp(-tlflSq((r-0.34)/0.026)) * 0.26
	col = tlflAddRGB(col, tlflScaleRGB(tint, inner))

	return col
}

func tlflParseHexLinear(raw string) (tlflRGB, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return tlflRGB{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tlflRGB{}, fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xFF) / 255.0
	g := float64((v>>8)&0xFF) / 255.0
	b := float64(v&0xFF) / 255.0
	return tlflRGB{
		r: tlflSRGBToLinear(r),
		g: tlflSRGBToLinear(g),
		b: tlflSRGBToLinear(b),
	}, nil
}

func tlflToneMap(x float64) float64 {
	if x <= 0 {
		return 0
	}
	return 1.0 - math.Exp(-1.4*x)
}

func tlflSRGBToLinear(c float64) float64 {
	c = tlflClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tlflLinearToSRGB(c float64) float64 {
	c = tlflClamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tlflFloatToByte(v float64) uint8 {
	v = tlflClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tlflClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tlflSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tlflClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tlflSq(x float64) float64 {
	return x * x
}

func tlflAddRGB(a, b tlflRGB) tlflRGB {
	return tlflRGB{r: a.r + b.r, g: a.g + b.g, b: a.b + b.b}
}

func tlflMulRGB(a, b tlflRGB) tlflRGB {
	return tlflRGB{r: a.r * b.r, g: a.g * b.g, b: a.b * b.b}
}

func tlflScaleRGB(a tlflRGB, s float64) tlflRGB {
	return tlflRGB{r: a.r * s, g: a.g * s, b: a.b * s}
}

func tlflLerpRGB(a, b tlflRGB, t float64) tlflRGB {
	t = tlflClamp01(t)
	return tlflRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}
