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

// TexMagicMode names an output rendering mode modeled after Blender's ShaderNodeTexMagic.
type TexMagicMode string

const (
	TexMagicColor      TexMagicMode = "color"
	TexMagicFac        TexMagicMode = "fac"
	TexMagicIridescent TexMagicMode = "iridescent"
	TexMagicDuotone    TexMagicMode = "duotone"
)

const (
	DefaultTexMagicMode       = TexMagicColor
	DefaultTexMagicSize       = 512
	DefaultTexMagicWidth      = 512
	DefaultTexMagicHeight     = 512
	MinTexMagicDim            = 16
	MaxTexMagicDim            = 2048
	DefaultTexMagicScale      = 4
	MinTexMagicScale          = 1
	MaxTexMagicScale          = 128
	DefaultTexMagicDepth      = 2
	MinTexMagicDepth          = 0
	MaxTexMagicDepth          = 10
	DefaultTexMagicDistortion = 1.0
	MinTexMagicDistortion     = 0.0
	MaxTexMagicDistortion     = 100.0
	DefaultTexMagicZSlice     = 0.0
	DefaultTexMagicColorA     = "#000000"
	DefaultTexMagicColorB     = "#ffffff"
)

// ListTexMagicModes returns all supported Magic texture output modes in canonical order.
func ListTexMagicModes() []string {
	return []string{
		string(TexMagicColor),
		string(TexMagicFac),
		string(TexMagicIridescent),
		string(TexMagicDuotone),
	}
}

// ParseTexMagicMode validates and normalizes a Magic texture output mode name.
func ParseTexMagicMode(raw string) (TexMagicMode, error) {
	m := TexMagicMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexMagicColor,
		TexMagicFac,
		TexMagicIridescent,
		TexMagicDuotone:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex magic mode %q (want %s)", raw, strings.Join(ListTexMagicModes(), ", "))
	}
}

// TexMagicOptions configures GenerateTexMagic and GenerateTexMagicFile.
type TexMagicOptions struct {
	Mode       TexMagicMode
	Width      int
	Height     int
	Scale      int
	Depth      int
	Distortion float64
	ZSlice     float64
	Invert     bool
	ColorA     string
	ColorB     string
}

// DefaultTexMagicOptions returns TexMagicOptions populated with defaults.
func DefaultTexMagicOptions() TexMagicOptions {
	return TexMagicOptions{
		Mode:       DefaultTexMagicMode,
		Width:      DefaultTexMagicWidth,
		Height:     DefaultTexMagicHeight,
		Scale:      DefaultTexMagicScale,
		Depth:      DefaultTexMagicDepth,
		Distortion: DefaultTexMagicDistortion,
		ZSlice:     DefaultTexMagicZSlice,
		Invert:     false,
		ColorA:     DefaultTexMagicColorA,
		ColorB:     DefaultTexMagicColorB,
	}
}

// TexMagicReport summarizes a generated 2D-periodic Magic interference texture.
type TexMagicReport struct {
	Output       string  `json:"output,omitempty"`
	Mode         string  `json:"mode"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	Scale        int     `json:"scale"`
	Depth        int     `json:"depth"`
	Distortion   float64 `json:"distortion"`
	ZSlice       float64 `json:"zSlice"`
	Invert       bool    `json:"invert"`
	MeanLuma     float64 `json:"meanLuma"`
	HorizSeamMAE float64 `json:"horizSeamMAE"`
	VertSeamMAE  float64 `json:"vertSeamMAE"`
	SeamMAE      float64 `json:"seamMAE"`
}

// GenerateTexMagic synthesizes a strictly 2D-periodic tileable iridescent interference
// texture modeled after Blender's ShaderNodeTexMagic.
func GenerateTexMagic(opts TexMagicOptions) (*image.NRGBA, TexMagicReport, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexMagicMode
	}
	mode, err := ParseTexMagicMode(string(mode))
	if err != nil {
		return nil, TexMagicReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexMagicWidth
	}
	if w < MinTexMagicDim || w > MaxTexMagicDim {
		return nil, TexMagicReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexMagicDim, MaxTexMagicDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexMagicHeight
	}
	if h < MinTexMagicDim || h > MaxTexMagicDim {
		return nil, TexMagicReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexMagicDim, MaxTexMagicDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexMagicScale
	}
	if scale < MinTexMagicScale || scale > MaxTexMagicScale {
		return nil, TexMagicReport{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexMagicScale, MaxTexMagicScale, scale)
	}

	depth := opts.Depth
	if depth < MinTexMagicDepth || depth > MaxTexMagicDepth {
		return nil, TexMagicReport{}, fmt.Errorf("media: depth must be between %d and %d, got %d", MinTexMagicDepth, MaxTexMagicDepth, depth)
	}

	distortion := opts.Distortion
	if math.IsNaN(distortion) || math.IsInf(distortion, 0) || distortion < MinTexMagicDistortion || distortion > MaxTexMagicDistortion {
		return nil, TexMagicReport{}, fmt.Errorf("media: distortion must be between %g and %g, got %v", MinTexMagicDistortion, MaxTexMagicDistortion, distortion)
	}

	zSlice := opts.ZSlice
	if math.IsNaN(zSlice) || math.IsInf(zSlice, 0) {
		return nil, TexMagicReport{}, fmt.Errorf("media: z-slice must be finite, got %v", zSlice)
	}

	colAStr := strings.TrimSpace(opts.ColorA)
	if colAStr == "" {
		colAStr = DefaultTexMagicColorA
	}
	colA, err := tmagParseHexRGB(colAStr)
	if err != nil {
		return nil, TexMagicReport{}, diag.Usagef("-color1: %v", err)
	}

	colBStr := strings.TrimSpace(opts.ColorB)
	if colBStr == "" {
		colBStr = DefaultTexMagicColorB
	}
	colB, err := tmagParseHexRGB(colBStr)
	if err != nil {
		return nil, TexMagicReport{}, diag.Usagef("-color2: %v", err)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	lumaSum := 0.0
	for y := range h {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range w {
			u := (float64(x) + 0.5) * invW
			rawRGB, fac := tmagEval(u, v, scale, depth, distortion, zSlice)

			var rgb [3]float64
			switch mode {
			case TexMagicFac:
				val := tmagClamp01(fac)
				if opts.Invert {
					val = 1.0 - val
				}
				rgb = [3]float64{val, val, val}
			case TexMagicDuotone:
				val := tmagClamp01(fac)
				if opts.Invert {
					val = 1.0 - val
				}
				rgb[0] = tmagLerp(colA[0], colB[0], val)
				rgb[1] = tmagLerp(colA[1], colB[1], val)
				rgb[2] = tmagLerp(colA[2], colB[2], val)
			case TexMagicIridescent:
				rgb = tmagIridescentShift(rawRGB, fac)
				if opts.Invert {
					rgb[0] = 1.0 - rgb[0]
					rgb[1] = 1.0 - rgb[1]
					rgb[2] = 1.0 - rgb[2]
				}
			default:
				rgb = rawRGB
				if opts.Invert {
					rgb[0] = 1.0 - rgb[0]
					rgb[1] = 1.0 - rgb[1]
					rgb[2] = 1.0 - rgb[2]
				}
			}

			r8 := tmagQuantizeU8(rgb[0])
			g8 := tmagQuantizeU8(rgb[1])
			b8 := tmagQuantizeU8(rgb[2])

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			lumaSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	hSeam, vSeam := tmagSeamMAE(img)
	report := TexMagicReport{
		Mode:         string(mode),
		Width:        w,
		Height:       h,
		Scale:        scale,
		Depth:        depth,
		Distortion:   distortion,
		ZSlice:       zSlice,
		Invert:       opts.Invert,
		MeanLuma:     lumaSum / float64(w*h),
		HorizSeamMAE: hSeam,
		VertSeamMAE:  vSeam,
		SeamMAE:      0.5 * (hSeam + vSeam),
	}
	return img, report, nil
}

// GenerateTexMagicFile generates a 2D-periodic Magic interference texture and writes it atomically as PNG.
func GenerateTexMagicFile(outPath string, opts TexMagicOptions) (TexMagicReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexMagicReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexMagic(opts)
	if err != nil {
		return TexMagicReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexMagicReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexMagicReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// tmagEval evaluates Blender's ShaderNodeTexMagic trigonometric cascade on a 2D periodic torus.
// Mapping (u, v) -> (2*pi*scale*u, 2*pi*scale*v) with integer scale guarantees exact periodicity
// at u+1 and v+1 for any depth, distortion, and zSlice phase offset.
func tmagEval(u, v float64, scale, depth int, distortion, zSlice float64) ([3]float64, float64) {
	freq := 2.0 * math.Pi * float64(scale)
	px := freq * u
	py := freq * v
	pz := zSlice

	x := math.Sin(px + py + pz)
	y := math.Cos(-px + py - pz)
	z := -math.Cos(-px - py + pz)

	if depth > 0 {
		dist := distortion
		x *= dist
		y *= dist
		z *= dist
		y = -math.Cos(x-y+z) * dist

		if depth > 1 {
			x = math.Cos(x-y-z) * dist

			if depth > 2 {
				z = math.Sin(-x-y-z) * dist

				if depth > 3 {
					x = -math.Cos(-x+y-z) * dist

					if depth > 4 {
						y = -math.Sin(-x+y+z) * dist

						if depth > 5 {
							y = -math.Cos(-x+y+z) * dist

							if depth > 6 {
								x = math.Cos(x+y+z) * dist

								if depth > 7 {
									z = math.Sin(x+y-z) * dist

									if depth > 8 {
										x = -math.Cos(-x-y+z) * dist

										if depth > 9 {
											y = -math.Sin(x-y+z) * dist
										}
									}
								}
							}
						}
					}
				}
			}
		}

		if dist != 0 {
			inv := 1.0 / (2.0 * dist)
			x *= inv
			y *= inv
			z *= inv
		}
	} else {
		x *= 0.5
		y *= 0.5
		z *= 0.5
	}

	r := tmagClamp01(0.5 - x)
	g := tmagClamp01(0.5 - y)
	b := tmagClamp01(0.5 - z)
	fac := (r + g + b) / 3.0
	return [3]float64{r, g, b}, fac
}

// tmagIridescentShift maps Magic RGB interference channels into a high-saturation
// metallic thin-film interference spectrum suitable for oil slicks, soap bubbles, and anodized titanium.
func tmagIridescentShift(rawRGB [3]float64, fac float64) [3]float64 {
	phase := (rawRGB[0]*0.55 + rawRGB[1]*0.35 + rawRGB[2]*0.25) * 2.0 * math.Pi
	ir := 0.5 + 0.5*math.Cos(phase)
	ig := 0.5 + 0.5*math.Cos(phase+2.0*math.Pi/3.0)
	ib := 0.5 + 0.5*math.Cos(phase+4.0*math.Pi/3.0)
	sheen := 0.35 + 0.65*tmagClamp01(0.5+1.2*(fac-0.5))
	return [3]float64{
		tmagClamp01(ir * sheen),
		tmagClamp01(ig * sheen),
		tmagClamp01(ib * sheen),
	}
}

// tmagSeamMAE measures normalized RGB mean absolute error across the horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tmagSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	horizMAE = hSum / (3.0 * 255.0 * float64(h))

	vSum := 0.0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vertMAE = vSum / (3.0 * 255.0 * float64(w))
	return horizMAE, vertMAE
}

// tmagParseHexRGB parses #RRGGBB (or RRGGBB / #RGB) into normalized [0, 1] RGB channels.
func tmagParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

func tmagClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tmagLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmagQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tmagClamp01(v) * 255.0))
}
