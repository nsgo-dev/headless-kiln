package mediatexpack

import (
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexBevelProfile names a bevel cross-section shaping curve.
type TexBevelProfile string

const (
	TexBevelLinear TexBevelProfile = "linear"
	TexBevelSmooth TexBevelProfile = "smooth"
	TexBevelRound  TexBevelProfile = "round"
	TexBevelChisel TexBevelProfile = "chisel"
)

const tbvlInf = 1e20

// ListTexBevelProfiles returns all supported bevel profiles in deterministic order.
func ListTexBevelProfiles() []TexBevelProfile {
	return []TexBevelProfile{
		TexBevelLinear,
		TexBevelSmooth,
		TexBevelRound,
		TexBevelChisel,
	}
}

// ParseTexBevelProfile parses a bevel profile name.
func ParseTexBevelProfile(s string) (TexBevelProfile, error) {
	p := TexBevelProfile(strings.ToLower(strings.TrimSpace(s)))
	switch p {
	case TexBevelLinear,
		TexBevelSmooth,
		TexBevelRound,
		TexBevelChisel:
		return p, nil
	default:
		return "", fmt.Errorf("unknown profile %q (want linear, smooth, round or chisel)", s)
	}
}

// ParseTexBevelSource parses an input channel source name for bevel mask extraction.
func ParseTexBevelSource(s string) (string, error) {
	src := strings.ToLower(strings.TrimSpace(s))
	if src == "" {
		return "alpha", nil
	}
	switch src {
	case "alpha", "luma":
		return src, nil
	default:
		return "", fmt.Errorf("unknown source %q (want alpha or luma)", s)
	}
}

// TexBevelOptions configures GenerateTextureBevel and GenerateTextureBevelFile.
// Use DefaultTexBevelOptions when overriding fields to zero (such as Cutoff: 0
// or LightAzimuthDeg: 0); a bare zero-value TexBevelOptions{} applies all defaults.
type TexBevelOptions struct {
	Profile              TexBevelProfile
	Width                float64
	WidthSet             bool
	Source               string
	Cutoff               float64
	CutoffSet            bool
	Strength             float64
	StrengthSet          bool
	DirectX              bool
	LightAzimuthDeg      float64
	LightAzimuthDegSet   bool
	LightElevationDeg    float64
	LightElevationDegSet bool
	HighlightStrength    float64
	HighlightStrengthSet bool
	ShadowStrength       float64
	ShadowStrengthSet    bool
}

// DefaultTexBevelOptions returns bevel generation options with all defaults explicitly set.
func DefaultTexBevelOptions() TexBevelOptions {
	return TexBevelOptions{
		Profile:              TexBevelSmooth,
		Width:                8.0,
		WidthSet:             true,
		Source:               "alpha",
		Cutoff:               0.5,
		CutoffSet:            true,
		Strength:             6.0,
		StrengthSet:          true,
		DirectX:              false,
		LightAzimuthDeg:      315.0,
		LightAzimuthDegSet:   true,
		LightElevationDeg:    45.0,
		LightElevationDegSet: true,
		HighlightStrength:    0.55,
		HighlightStrengthSet: true,
		ShadowStrength:       0.55,
		ShadowStrengthSet:    true,
	}
}

// TexBevelReport summarizes a completed texture bevel & emboss generation pass.
type TexBevelReport struct {
	Input            string  `json:"input,omitempty"`
	Output           string  `json:"output,omitempty"`
	NormalOut        string  `json:"normalOut,omitempty"`
	HeightOut        string  `json:"heightOut,omitempty"`
	Profile          string  `json:"profile"`
	Width            float64 `json:"width"`
	ImgWidth         int     `json:"imgWidth"`
	ImgHeight        int     `json:"imgHeight"`
	ForegroundPixels int     `json:"foregroundPixels"`
	MeanHeight       float64 `json:"meanHeight"`
}

type tbvlResolved struct {
	profile           TexBevelProfile
	width             float64
	source            string
	cutoff            float64
	strength          float64
	directX           bool
	lightAzimuthDeg   float64
	lightElevationDeg float64
	highlightStrength float64
	shadowStrength    float64
}

// GenerateTextureBevel computes an exact Euclidean inward distance bevel profile
// from src's alpha or luminance mask and synthesizes a directional-lit embossed RGBA
// image, a tangent-space normal map, and a grayscale beveled heightmap.
func GenerateTextureBevel(src image.Image, opts TexBevelOptions) (embossed, normal, height *image.NRGBA, report TexBevelReport, err error) {
	if src == nil {
		return nil, nil, nil, TexBevelReport{}, fmt.Errorf("media: input image is nil")
	}
	in := InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, nil, nil, TexBevelReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tbvlResolveOptions(opts)
	if err != nil {
		return nil, nil, nil, TexBevelReport{}, err
	}

	n := w * h
	inside := make([]bool, n)
	grid := make([]float64, n)
	fgPixels := 0
	for y := range h {
		so := y * in.Stride
		row := y * w
		for x := range w {
			po := so + x*4
			var v float64
			if cfg.source == "alpha" {
				v = float64(in.Pix[po+3]) / 255.0
			} else {
				r := float64(in.Pix[po+0]) / 255.0
				g := float64(in.Pix[po+1]) / 255.0
				b := float64(in.Pix[po+2]) / 255.0
				v = 0.2126*r + 0.7152*g + 0.0722*b
			}
			idx := row + x
			if v >= cfg.cutoff {
				inside[idx] = true
				grid[idx] = tbvlInf
				fgPixels++
			} else {
				grid[idx] = 0
			}
		}
	}

	dist2 := tbvlEDT2D(grid, w, h)

	heights := make([]float64, n)
	height = image.NewNRGBA(image.Rect(0, 0, w, h))
	invWidth := 1.0 / cfg.width
	var sumHeight float64
	for y := range h {
		dRow := y * height.Stride
		row := y * w
		for x := range w {
			idx := row + x
			var hv float64
			if inside[idx] {
				if dist2[idx] >= tbvlInf {
					hv = 1.0
				} else {
					t := Clamp01(math.Sqrt(dist2[idx]) * invWidth)
					hv = tbvlEvalProfile(cfg.profile, t)
				}
			}
			heights[idx] = hv
			u := tbvlToU8(hv)
			off := dRow + x*4
			height.Pix[off+0] = u
			height.Pix[off+1] = u
			height.Pix[off+2] = u
			height.Pix[off+3] = 255
			sumHeight += float64(u) / 255.0
		}
	}

	normal, embossed = tbvlBakeNormalAndEmboss(in, heights, w, h, cfg)

	report = TexBevelReport{
		Profile:          string(cfg.profile),
		Width:            cfg.width,
		ImgWidth:         w,
		ImgHeight:        h,
		ForegroundPixels: fgPixels,
		MeanHeight:       tbvlRound6(sumHeight / float64(n)),
	}
	return embossed, normal, height, report, nil
}

// GenerateTextureBevelFile reads a PNG or JPEG image from inPath, applies
// GenerateTextureBevel, and atomically writes whichever of outPath (embossed RGBA),
// normalOut (tangent-space normal map), and heightOut (grayscale heightmap) are non-empty.
func GenerateTextureBevelFile(inPath, outPath, normalOut, heightOut string, opts TexBevelOptions) (TexBevelReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexBevelReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" && strings.TrimSpace(normalOut) == "" && strings.TrimSpace(heightOut) == "" {
		return TexBevelReport{}, fmt.Errorf("media: at least one output path must be specified")
	}
	if _, err := tbvlResolveOptions(opts); err != nil {
		return TexBevelReport{}, err
	}
	for _, p := range []string{outPath, normalOut, heightOut} {
		if strings.TrimSpace(p) == "" {
			continue
		}
		if err := tbvlCheckOutputExt(p); err != nil {
			return TexBevelReport{}, err
		}
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexBevelReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexBevelReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	embossed, normal, height, report, err := GenerateTextureBevel(src, opts)
	if err != nil {
		return TexBevelReport{}, err
	}

	if strings.TrimSpace(outPath) != "" {
		if err := tbvlWriteImage(outPath, embossed); err != nil {
			return TexBevelReport{}, err
		}
	}
	if strings.TrimSpace(normalOut) != "" {
		if err := tbvlWriteImage(normalOut, normal); err != nil {
			return TexBevelReport{}, err
		}
	}
	if strings.TrimSpace(heightOut) != "" {
		if err := tbvlWriteImage(heightOut, height); err != nil {
			return TexBevelReport{}, err
		}
	}

	report.Input = inPath
	report.Output = outPath
	report.NormalOut = normalOut
	report.HeightOut = heightOut
	return report, nil
}

func tbvlResolveOptions(opts TexBevelOptions) (tbvlResolved, error) {
	profile := opts.Profile
	if strings.TrimSpace(string(profile)) == "" {
		profile = TexBevelSmooth
	} else {
		var err error
		profile, err = ParseTexBevelProfile(string(profile))
		if err != nil {
			return tbvlResolved{}, fmt.Errorf("media: %w", err)
		}
	}

	width := opts.Width
	if !opts.WidthSet && width == 0 {
		width = 8.0
	}
	if err := tbvlCheckRange("width", width, 1.0, 128.0); err != nil {
		return tbvlResolved{}, err
	}

	source, err := ParseTexBevelSource(opts.Source)
	if err != nil {
		return tbvlResolved{}, fmt.Errorf("media: %w", err)
	}

	cutoff := opts.Cutoff
	if !opts.CutoffSet && cutoff == 0 {
		cutoff = 0.5
	}
	if err := tbvlCheckRange("cutoff", cutoff, 0.0, 1.0); err != nil {
		return tbvlResolved{}, err
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = 6.0
	}
	if err := tbvlCheckRange("strength", strength, 0.1, 32.0); err != nil {
		return tbvlResolved{}, err
	}

	az := opts.LightAzimuthDeg
	if !opts.LightAzimuthDegSet && az == 0 {
		az = 315.0
	}
	if math.IsNaN(az) || math.IsInf(az, 0) {
		return tbvlResolved{}, fmt.Errorf("media: light-angle must be finite, got %v", az)
	}

	el := opts.LightElevationDeg
	if !opts.LightElevationDegSet && el == 0 {
		el = 45.0
	}
	if err := tbvlCheckRange("light-elevation", el, 5.0, 85.0); err != nil {
		return tbvlResolved{}, err
	}

	hl := opts.HighlightStrength
	if !opts.HighlightStrengthSet && hl == 0 {
		hl = 0.55
	}
	if err := tbvlCheckRange("highlight-strength", hl, 0.0, 1.0); err != nil {
		return tbvlResolved{}, err
	}

	sh := opts.ShadowStrength
	if !opts.ShadowStrengthSet && sh == 0 {
		sh = 0.55
	}
	if err := tbvlCheckRange("shadow-strength", sh, 0.0, 1.0); err != nil {
		return tbvlResolved{}, err
	}

	return tbvlResolved{
		profile:           profile,
		width:             width,
		source:            source,
		cutoff:            cutoff,
		strength:          strength,
		directX:           opts.DirectX,
		lightAzimuthDeg:   az,
		lightElevationDeg: el,
		highlightStrength: hl,
		shadowStrength:    sh,
	}, nil
}

func tbvlCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tbvlCheckOutputExt(path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg":
		return nil
	default:
		return diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}
}

func tbvlWriteImage(path string, img *image.NRGBA) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("media: mkdir %s: %w", filepath.Dir(path), err)
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		return mediaexr.WriteFileAtomic(path, func(w io.Writer) error {
			return jpeg.Encode(w, img, &jpeg.Options{Quality: 92})
		})
	default:
		return mediaexr.WritePNG(path, img)
	}
}

func tbvlEvalProfile(profile TexBevelProfile, t float64) float64 {
	t = Clamp01(t)
	switch profile {
	case TexBevelLinear:
		return t
	case TexBevelRound:
		u := 1.0 - t
		v := 1.0 - u*u
		if v <= 0 {
			return 0
		}
		return math.Sqrt(v)
	case TexBevelChisel:
		return Clamp01(2.0 * t)
	default: // TexBevelSmooth
		return t * t * (3.0 - 2.0*t)
	}
}

func tbvlClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// tbvlBakeNormalAndEmboss derives a 3x3 Scharr tangent-space normal map and
// directional-lit embossed RGBA output from heights. OpenGL (+X right, +Y up)
// is used for lighting and default normal output; cfg.directX flips the normal
// map's green channel for DirectX (-Y).
func tbvlBakeNormalAndEmboss(in *image.NRGBA, heights []float64, w, h int, cfg tbvlResolved) (normal, embossed *image.NRGBA) {
	normal = image.NewNRGBA(image.Rect(0, 0, w, h))
	embossed = image.NewNRGBA(image.Rect(0, 0, w, h))

	ySign := 1.0
	if cfg.directX {
		ySign = -1.0
	}

	// Compass azimuth: 0 deg = top (+Y OpenGL), 90 deg = right (+X), 315 deg = top-left (-X, +Y).
	azRad := cfg.lightAzimuthDeg * math.Pi / 180.0
	elRad := cfg.lightElevationDeg * math.Pi / 180.0
	cosEl := math.Cos(elRad)
	lx := math.Sin(azRad) * cosEl
	ly := math.Cos(azRad) * cosEl
	lz := math.Sin(elRad)

	posSpan := math.Max(1.0-lz, 1e-6)
	negSpan := math.Max(lz, 1e-6)

	for y := range h {
		ym := tbvlClampInt(y-1, 0, h-1) * w
		y0 := y * w
		yp := tbvlClampInt(y+1, 0, h-1) * w
		sRow := y * in.Stride
		nRow := y * normal.Stride
		eRow := y * embossed.Stride

		for x := range w {
			xm := tbvlClampInt(x-1, 0, w-1)
			xp := tbvlClampInt(x+1, 0, w-1)

			h00 := heights[ym+xm]
			h10 := heights[ym+x]
			h20 := heights[ym+xp]
			h01 := heights[y0+xm]
			h21 := heights[y0+xp]
			h02 := heights[yp+xm]
			h12 := heights[yp+x]
			h22 := heights[yp+xp]

			dhx := (3.0*(h20-h00) + 10.0*(h21-h01) + 3.0*(h22-h02)) / 32.0
			dhy := (3.0*(h02-h00) + 10.0*(h12-h10) + 3.0*(h22-h20)) / 32.0

			nx := -dhx * cfg.strength
			nyGL := dhy * cfg.strength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+nyGL*nyGL+nz*nz)
			nx *= invLen
			nyGL *= invLen
			nz *= invLen

			nOff := nRow + x*4
			normal.Pix[nOff+0] = tbvlToU8(nx*0.5 + 0.5)
			normal.Pix[nOff+1] = tbvlToU8((nyGL*ySign)*0.5 + 0.5)
			normal.Pix[nOff+2] = tbvlToU8(nz*0.5 + 0.5)
			normal.Pix[nOff+3] = 255

			sOff := sRow + x*4
			r := float64(in.Pix[sOff+0]) / 255.0
			g := float64(in.Pix[sOff+1]) / 255.0
			b := float64(in.Pix[sOff+2]) / 255.0
			a := in.Pix[sOff+3]

			ndotl := nx*lx + nyGL*ly + nz*lz
			delta := ndotl - lz
			if delta > 0 {
				hl := Clamp01(delta/posSpan) * cfg.highlightStrength
				r += (1.0 - r) * hl
				g += (1.0 - g) * hl
				b += (1.0 - b) * hl
			} else if delta < 0 {
				sh := Clamp01((-delta)/negSpan) * cfg.shadowStrength
				scale := 1.0 - sh
				r *= scale
				g *= scale
				b *= scale
			}

			eOff := eRow + x*4
			embossed.Pix[eOff+0] = tbvlToU8(r)
			embossed.Pix[eOff+1] = tbvlToU8(g)
			embossed.Pix[eOff+2] = tbvlToU8(b)
			embossed.Pix[eOff+3] = a
		}
	}
	return normal, embossed
}

// tbvlEDT1D computes the exact 1D squared Euclidean distance transform in O(n)
// using the Felzenszwalb-Huttenlocher parabolic lower envelope algorithm.
func tbvlEDT1D(f, d []float64, v []int, z []float64) {
	n := len(f)
	k := -1
	for q := range n {
		fq := f[q]
		if fq >= tbvlInf {
			continue
		}
		if k < 0 {
			k = 0
			v[0] = q
			z[0] = math.Inf(-1)
			z[1] = math.Inf(1)
			continue
		}
		qf := float64(q)
		var s float64
		for {
			vk := v[k]
			vkf := float64(vk)
			s = ((fq + qf*qf) - (f[vk] + vkf*vkf)) / (2.0 * (qf - vkf))
			if s <= z[k] {
				k--
				if k < 0 {
					break
				}
			} else {
				break
			}
		}
		k++
		v[k] = q
		if k == 0 {
			z[0] = math.Inf(-1)
		} else {
			z[k] = s
		}
		z[k+1] = math.Inf(1)
	}
	if k < 0 {
		for q := range n {
			d[q] = tbvlInf
		}
		return
	}
	k = 0
	for q := range n {
		qf := float64(q)
		for z[k+1] < qf {
			k++
		}
		dq := qf - float64(v[k])
		d[q] = dq*dq + f[v[k]]
	}
}

// tbvlEDT2D computes the exact 2D squared Euclidean distance transform via two
// separable 1D Felzenszwalb-Huttenlocher passes (rows then columns).
func tbvlEDT2D(grid []float64, w, h int) []float64 {
	maxDim := w
	if h > maxDim {
		maxDim = h
	}
	v := make([]int, maxDim)
	z := make([]float64, maxDim+1)
	fBuf := make([]float64, maxDim)
	dBuf := make([]float64, maxDim)

	tmp := make([]float64, w*h)
	for y := range h {
		off := y * w
		tbvlEDT1D(grid[off:off+w], tmp[off:off+w], v, z)
	}

	out := make([]float64, w*h)
	for x := range w {
		for y := range h {
			fBuf[y] = tmp[y*w+x]
		}
		tbvlEDT1D(fBuf[:h], dBuf[:h], v, z)
		for y := range h {
			out[y*w+x] = dBuf[y]
		}
	}
	return out
}

func tbvlToU8(v float64) uint8 {
	return uint8(math.Round(Clamp01(v) * 255.0))
}

func tbvlRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
