package mediatexheight2normal

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported gradient filters for TexHeight2Normal and TexHeight2NormalFile.
const (
	TexHeight2NormalFilterSobel   = "sobel"
	TexHeight2NormalFilterScharr  = "scharr"
	TexHeight2NormalFilterPrewitt = "prewitt"
	TexHeight2NormalFilterCentral = "central"
)

// Supported height source channels for TexHeight2Normal and TexHeight2NormalFile.
const (
	TexHeight2NormalChannelLuma = "luma"
	TexHeight2NormalChannelR    = "r"
	TexHeight2NormalChannelG    = "g"
	TexHeight2NormalChannelB    = "b"
	TexHeight2NormalChannelA    = "a"
)

const (
	th2nDefaultStrength = 2.0
)

// TexHeight2NormalOptions configures TexHeight2Normal and TexHeight2NormalFile.
// Use DefaultTexHeight2NormalOptions when overriding non-zero defaults to zero or false
// (such as Wrap=false); a bare zero-value TexHeight2NormalOptions{} applies all defaults
// (Filter="sobel", Channel="luma", Strength=2.0, FlipY=false, Invert=false, Wrap=true, Blur=0).
type TexHeight2NormalOptions struct {
	Filter      string
	Channel     string
	Strength    float64
	StrengthSet bool
	FlipY       bool
	Invert      bool
	Wrap        bool
	WrapSet     bool
	Blur        float64
}

// DefaultTexHeight2NormalOptions returns height-to-normal options with all defaults explicitly set.
func DefaultTexHeight2NormalOptions() TexHeight2NormalOptions {
	return TexHeight2NormalOptions{
		Filter:      TexHeight2NormalFilterSobel,
		Channel:     TexHeight2NormalChannelLuma,
		Strength:    th2nDefaultStrength,
		StrengthSet: true,
		FlipY:       false,
		Invert:      false,
		Wrap:        true,
		WrapSet:     true,
		Blur:        0,
	}
}

// TexHeight2NormalReport summarizes a completed heightmap-to-normal-map conversion.
type TexHeight2NormalReport struct {
	Input    string  `json:"input,omitempty"`
	Output   string  `json:"output,omitempty"`
	Width    int     `json:"width"`
	Height   int     `json:"height"`
	Filter   string  `json:"filter"`
	Channel  string  `json:"channel"`
	Strength float64 `json:"strength"`
	FlipY    bool    `json:"flipY"`
	Wrap     bool    `json:"wrap"`
	AvgZ     float64 `json:"avgZ"`
	MaxSlope float64 `json:"maxSlope"`
}

type th2nResolved struct {
	filter   string
	channel  string
	strength float64
	flipY    bool
	invert   bool
	wrap     bool
	blur     float64
}

// TexHeight2Normal converts a grayscale heightmap image into a unit-length
// tangent-space normal map encoded as 8-bit RGBA (alpha=255) using deterministic CPU math.
// Image coordinates have +X right and +Y down. In OpenGL tangent space (+X right, +Y up),
// a rising height slope along +X faces -X (R < 128) and along image +Y faces +Y (G > 128).
// Setting FlipY flips the green channel for DirectX (-Y down) normal conventions.
func TexHeight2Normal(img image.Image, opts TexHeight2NormalOptions) (*image.NRGBA, TexHeight2NormalReport, error) {
	if img == nil {
		return nil, TexHeight2NormalReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := th2nResolveOptions(opts)
	if err != nil {
		return nil, TexHeight2NormalReport{}, err
	}

	heights, w, h := th2nExtractHeight(img, cfg.channel)
	if w <= 0 || h <= 0 {
		return nil, TexHeight2NormalReport{}, fmt.Errorf("media: input image is empty")
	}

	if cfg.invert {
		for i := range heights {
			heights[i] = 1.0 - heights[i]
		}
	}

	if cfg.blur > 0 {
		kernel := Th2nGaussianKernel(cfg.blur)
		tmp := make([]float64, w*h)
		smoothed := make([]float64, w*h)
		Th2nBlurSeparable(heights, tmp, smoothed, w, h, kernel, cfg.wrap)
		heights = smoothed
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	ySign := 1.0
	if cfg.flipY {
		ySign = -1.0
	}

	sumZ := 0.0
	maxSlope := 0.0
	for y := range h {
		dRow := y * out.Stride
		for x := range w {
			dhx, dhy := Th2nGradient(heights, w, h, x, y, cfg.filter, cfg.wrap)

			if math.Abs(dhx) < 1e-12 {
				dhx = 0
			}
			if math.Abs(dhy) < 1e-12 {
				dhy = 0
			}

			nx := -dhx * cfg.strength
			ny := dhy * cfg.strength * ySign
			nz := 1.0

			slope := math.Hypot(nx, ny)
			if slope > maxSlope {
				maxSlope = slope
			}

			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			sumZ += nz

			off := dRow + x*4
			out.Pix[off+0] = mediatexpack.QuantizeU8(nx*0.5 + 0.5)
			out.Pix[off+1] = mediatexpack.QuantizeU8(ny*0.5 + 0.5)
			out.Pix[off+2] = mediatexpack.QuantizeU8(nz*0.5 + 0.5)
			out.Pix[off+3] = 255
		}
	}

	n := float64(w * h)
	report := TexHeight2NormalReport{
		Width:    w,
		Height:   h,
		Filter:   cfg.filter,
		Channel:  cfg.channel,
		Strength: cfg.strength,
		FlipY:    cfg.flipY,
		Wrap:     cfg.wrap,
		AvgZ:     th2nRound6(sumZ / n),
		MaxSlope: th2nRound6(maxSlope),
	}
	return out, report, nil
}

// TexHeight2NormalFile reads an input image from inPath, converts it with TexHeight2Normal,
// and atomically writes the 8-bit RGBA PNG normal map to outPath.
func TexHeight2NormalFile(inPath, outPath string, opts TexHeight2NormalOptions) (TexHeight2NormalReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexHeight2NormalReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexHeight2NormalReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := th2nResolveOptions(opts); err != nil {
		return TexHeight2NormalReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexHeight2NormalReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexHeight2NormalReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexHeight2NormalReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexHeight2Normal(src, opts)
	if err != nil {
		return TexHeight2NormalReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexHeight2NormalReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexHeight2NormalReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func th2nResolveOptions(opts TexHeight2NormalOptions) (th2nResolved, error) {
	filter := strings.ToLower(strings.TrimSpace(opts.Filter))
	if filter == "" {
		filter = TexHeight2NormalFilterSobel
	}
	switch filter {
	case TexHeight2NormalFilterSobel, TexHeight2NormalFilterScharr, TexHeight2NormalFilterPrewitt, TexHeight2NormalFilterCentral:
	default:
		return th2nResolved{}, fmt.Errorf("media: filter must be %q, %q, %q, or %q, got %q",
			TexHeight2NormalFilterSobel, TexHeight2NormalFilterScharr, TexHeight2NormalFilterPrewitt, TexHeight2NormalFilterCentral, opts.Filter)
	}

	channel := strings.ToLower(strings.TrimSpace(opts.Channel))
	if channel == "" {
		channel = TexHeight2NormalChannelLuma
	}
	switch channel {
	case TexHeight2NormalChannelLuma, TexHeight2NormalChannelR, TexHeight2NormalChannelG, TexHeight2NormalChannelB, TexHeight2NormalChannelA:
	default:
		return th2nResolved{}, fmt.Errorf("media: channel must be %q, %q, %q, %q, or %q, got %q",
			TexHeight2NormalChannelLuma, TexHeight2NormalChannelR, TexHeight2NormalChannelG, TexHeight2NormalChannelB, TexHeight2NormalChannelA, opts.Channel)
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = th2nDefaultStrength
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
		return th2nResolved{}, fmt.Errorf("media: strength must be > 0, got %v", strength)
	}

	blur := opts.Blur
	if math.IsNaN(blur) || math.IsInf(blur, 0) || blur < 0 {
		return th2nResolved{}, fmt.Errorf("media: blur must be >= 0, got %v", blur)
	}

	wrap := opts.Wrap
	if !opts.WrapSet && !wrap {
		wrap = true
	}

	return th2nResolved{
		filter:   filter,
		channel:  channel,
		strength: strength,
		flipY:    opts.FlipY,
		invert:   opts.Invert,
		wrap:     wrap,
		blur:     blur,
	}, nil
}

func th2nExtractHeight(src image.Image, channel string) ([]float64, int, int) {
	if g16, ok := src.(*image.Gray16); ok {
		b := g16.Bounds()
		w, h := b.Dx(), b.Dy()
		if w <= 0 || h <= 0 {
			return nil, w, h
		}
		heights := make([]float64, w*h)
		if channel == TexHeight2NormalChannelA {
			for i := range heights {
				heights[i] = 1.0
			}
			return heights, w, h
		}
		for y := range h {
			row := y * w
			for x := range w {
				heights[row+x] = float64(g16.Gray16At(b.Min.X+x, b.Min.Y+y).Y) / 65535.0
			}
		}
		return heights, w, h
	}

	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, w, h
	}
	const inv255 = 1.0 / 255.0
	heights := make([]float64, w*h)
	for y := range h {
		sRow := y * in.Stride
		dRow := y * w
		for x := range w {
			off := sRow + x*4
			switch channel {
			case TexHeight2NormalChannelR:
				heights[dRow+x] = float64(in.Pix[off+0]) * inv255
			case TexHeight2NormalChannelG:
				heights[dRow+x] = float64(in.Pix[off+1]) * inv255
			case TexHeight2NormalChannelB:
				heights[dRow+x] = float64(in.Pix[off+2]) * inv255
			case TexHeight2NormalChannelA:
				heights[dRow+x] = float64(in.Pix[off+3]) * inv255
			default:
				r := float64(in.Pix[off+0]) * inv255
				g := float64(in.Pix[off+1]) * inv255
				b := float64(in.Pix[off+2]) * inv255
				heights[dRow+x] = 0.2126*r + 0.7152*g + 0.0722*b
			}
		}
	}
	return heights, w, h
}

// th2nGradient returns the height gradient at (x, y) along image +X and +Y with filter, in height units per pixel; wrap repeats the image at its edges, otherwise they clamp.
func Th2nGradient(heights []float64, w, h, x, y int, filter string, wrap bool) (dhx, dhy float64) {
	ym := th2nIndex(y-1, h, wrap) * w
	y0 := y * w
	yp := th2nIndex(y+1, h, wrap) * w
	xm := th2nIndex(x-1, w, wrap)
	xp := th2nIndex(x+1, w, wrap)
	switch filter {
	case TexHeight2NormalFilterCentral:
		dhx = (heights[y0+xp] - heights[y0+xm]) * 0.5
		dhy = (heights[yp+x] - heights[ym+x]) * 0.5

	case TexHeight2NormalFilterPrewitt:
		h00 := heights[ym+xm]
		h10 := heights[ym+x]
		h20 := heights[ym+xp]
		h01 := heights[y0+xm]
		h21 := heights[y0+xp]
		h02 := heights[yp+xm]
		h12 := heights[yp+x]
		h22 := heights[yp+xp]
		dhx = ((h20 - h00) + (h21 - h01) + (h22 - h02)) / 6.0
		dhy = ((h02 - h00) + (h12 - h10) + (h22 - h20)) / 6.0

	case TexHeight2NormalFilterSobel:
		h00 := heights[ym+xm]
		h10 := heights[ym+x]
		h20 := heights[ym+xp]
		h01 := heights[y0+xm]
		h21 := heights[y0+xp]
		h02 := heights[yp+xm]
		h12 := heights[yp+x]
		h22 := heights[yp+xp]
		dhx = ((h20 - h00) + 2.0*(h21-h01) + (h22 - h02)) / 8.0
		dhy = ((h02 - h00) + 2.0*(h12-h10) + (h22 - h20)) / 8.0

	case TexHeight2NormalFilterScharr:
		h00 := heights[ym+xm]
		h10 := heights[ym+x]
		h20 := heights[ym+xp]
		h01 := heights[y0+xm]
		h21 := heights[y0+xp]
		h02 := heights[yp+xm]
		h12 := heights[yp+x]
		h22 := heights[yp+xp]
		dhx = (3.0*(h20-h00) + 10.0*(h21-h01) + 3.0*(h22-h02)) / 32.0
		dhy = (3.0*(h02-h00) + 10.0*(h12-h10) + 3.0*(h22-h20)) / 32.0
	}
	return dhx, dhy
}

func th2nIndex(i, n int, wrap bool) int {
	if wrap {
		m := i % n
		if m < 0 {
			m += n
		}
		return m
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func Th2nGaussianKernel(sigma float64) []float64 {
	rad := max(1, int(math.Ceil(3.0*sigma)))
	k := make([]float64, 2*rad+1)
	inv2s2 := 1.0 / (2.0 * sigma * sigma)
	sum := 0.0
	for i := -rad; i <= rad; i++ {
		w := math.Exp(-float64(i*i) * inv2s2)
		k[i+rad] = w
		sum += w
	}
	invSum := 1.0 / sum
	for i := range k {
		k[i] *= invSum
	}
	return k
}

func Th2nBlurSeparable(src, tmp, dst []float64, w, h int, kernel []float64, wrap bool) {
	rad := len(kernel) / 2
	for y := range h {
		row := y * w
		for x := range w {
			acc := 0.0
			for i := -rad; i <= rad; i++ {
				sx := th2nIndex(x+i, w, wrap)
				acc += src[row+sx] * kernel[i+rad]
			}
			tmp[row+x] = acc
		}
	}
	for y := range h {
		row := y * w
		for x := range w {
			acc := 0.0
			for i := -rad; i <= rad; i++ {
				sy := th2nIndex(y+i, h, wrap)
				acc += tmp[sy*w+x] * kernel[i+rad]
			}
			dst[row+x] = acc
		}
	}
}

func th2nRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
