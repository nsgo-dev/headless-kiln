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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported modes and LUT layouts for TexHaldIdentity, TexHaldApply, and TexHaldFile.
const (
	TexHaldModeIdentity = "identity"
	TexHaldModeApply    = "apply"

	TexHaldLayoutStrip = "strip"
	TexHaldLayoutHald  = "hald"
)

const (
	thldDefaultSize     = 16
	thldMinSize         = 4
	thldMaxSize         = 64
	thldDefaultLevel    = 8
	thldMinLevel        = 2
	thldMaxLevel        = 16
	thldDefaultStrength = 1.0
)

// TexHaldOptions configures 3D LUT identity generation and trilinear color grading.
// Use DefaultTexHaldOptions when explicitly overriding non-zero defaults to zero
// (such as Strength: 0); a zero-value TexHaldOptions{} applies standard defaults.
type TexHaldOptions struct {
	Mode        string
	Layout      string
	Size        int
	SizeSet     bool
	Level       int
	LevelSet    bool
	Strength    float64
	StrengthSet bool
}

// DefaultTexHaldOptions returns 3D LUT options with standard defaults explicitly set.
func DefaultTexHaldOptions() TexHaldOptions {
	return TexHaldOptions{
		Layout:      TexHaldLayoutStrip,
		Size:        thldDefaultSize,
		SizeSet:     true,
		Level:       thldDefaultLevel,
		LevelSet:    true,
		Strength:    thldDefaultStrength,
		StrengthSet: true,
	}
}

// TexHaldReport summarizes a completed 3D LUT identity generation or color-grading pass.
type TexHaldReport struct {
	Input        string  `json:"input,omitempty"`
	LUT          string  `json:"lut,omitempty"`
	Output       string  `json:"output,omitempty"`
	Mode         string  `json:"mode"`
	Layout       string  `json:"layout"`
	CubeSize     int     `json:"cubeSize"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	Strength     float64 `json:"strength"`
	MeanDeltaRGB float64 `json:"meanDeltaRGB"`
}

// ParseTexHaldMode validates and normalizes a texhald mode name.
// An empty string returns "" so callers can auto-detect the workflow.
func ParseTexHaldMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return "", nil
	}
	switch m {
	case TexHaldModeIdentity, TexHaldModeApply:
		return m, nil
	default:
		return "", fmt.Errorf("media: mode must be %q or %q, got %q", TexHaldModeIdentity, TexHaldModeApply, raw)
	}
}

// ParseTexHaldLayout validates and normalizes a 3D LUT layout name.
func ParseTexHaldLayout(raw string) (string, error) {
	l := strings.ToLower(strings.TrimSpace(raw))
	if l == "" {
		return TexHaldLayoutStrip, nil
	}
	switch l {
	case TexHaldLayoutStrip, TexHaldLayoutHald:
		return l, nil
	default:
		return "", fmt.Errorf("media: layout must be %q or %q, got %q", TexHaldLayoutStrip, TexHaldLayoutHald, raw)
	}
}

// TexHaldIdentity generates an exact identity 3D LUT texture as either a horizontal
// game-engine strip (Size*Size x Size, e.g. 256x16 or 1024x32) or a square Hald CLUT
// (Level^3 x Level^3, e.g. 64x64 for level 4 or 512x512 for level 8).
func TexHaldIdentity(opts TexHaldOptions) (*image.NRGBA, TexHaldReport, error) {
	layout, err := ParseTexHaldLayout(opts.Layout)
	if err != nil {
		return nil, TexHaldReport{}, err
	}

	switch layout {
	case TexHaldLayoutStrip:
		size, err := thldResolveSize(opts)
		if err != nil {
			return nil, TexHaldReport{}, err
		}
		w := size * size
		h := size
		out := image.NewNRGBA(image.Rect(0, 0, w, h))
		denom := float64(size - 1)
		for gi := range size {
			g8 := thldQuantize01(float64(gi) / denom)
			rowOff := gi * out.Stride
			for bi := range size {
				b8 := thldQuantize01(float64(bi) / denom)
				baseX := bi * size
				for ri := range size {
					r8 := thldQuantize01(float64(ri) / denom)
					off := rowOff + (baseX+ri)*4
					out.Pix[off+0] = r8
					out.Pix[off+1] = g8
					out.Pix[off+2] = b8
					out.Pix[off+3] = 255
				}
			}
		}
		return out, TexHaldReport{
			Mode:     TexHaldModeIdentity,
			Layout:   TexHaldLayoutStrip,
			CubeSize: size,
			Width:    w,
			Height:   h,
			Strength: thldDefaultStrength,
		}, nil

	case TexHaldLayoutHald:
		level, err := thldResolveLevel(opts)
		if err != nil {
			return nil, TexHaldReport{}, err
		}
		cubeSize := level * level
		dim := level * level * level
		out := image.NewNRGBA(image.Rect(0, 0, dim, dim))
		denom := float64(cubeSize - 1)
		for bi := range cubeSize {
			b8 := thldQuantize01(float64(bi) / denom)
			for gi := range cubeSize {
				g8 := thldQuantize01(float64(gi) / denom)
				y := bi*level + gi/level
				baseX := (gi % level) * cubeSize
				rowOff := y * out.Stride
				for ri := range cubeSize {
					r8 := thldQuantize01(float64(ri) / denom)
					off := rowOff + (baseX+ri)*4
					out.Pix[off+0] = r8
					out.Pix[off+1] = g8
					out.Pix[off+2] = b8
					out.Pix[off+3] = 255
				}
			}
		}
		return out, TexHaldReport{
			Mode:     TexHaldModeIdentity,
			Layout:   TexHaldLayoutHald,
			CubeSize: cubeSize,
			Width:    dim,
			Height:   dim,
			Strength: thldDefaultStrength,
		}, nil

	default:
		return nil, TexHaldReport{}, fmt.Errorf("media: unsupported layout %q", layout)
	}
}

// TexHaldApply applies a graded horizontal strip or square Hald CLUT 3D LUT to img
// using trilinear interpolation over (R, G, B) in [0, 1]^3, blending with original RGB
// by opts.Strength and preserving input alpha.
func TexHaldApply(img, lut image.Image, opts TexHaldOptions) (*image.NRGBA, TexHaldReport, error) {
	if img == nil {
		return nil, TexHaldReport{}, fmt.Errorf("media: input image is nil")
	}
	if lut == nil {
		return nil, TexHaldReport{}, fmt.Errorf("media: LUT image is nil")
	}

	strength, err := thldResolveStrength(opts)
	if err != nil {
		return nil, TexHaldReport{}, err
	}

	src := mediatexpack.InternalToNRGBA(img)
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexHaldReport{}, fmt.Errorf("media: input image is empty")
	}

	lutImg := mediatexpack.InternalToNRGBA(lut)
	lw, lh := lutImg.Bounds().Dx(), lutImg.Bounds().Dy()
	layout, cubeSize, level, err := thldDetectLUT(lw, lh)
	if err != nil {
		return nil, TexHaldReport{}, err
	}

	// Flatten LUT into [b][g][r] normalized RGB floats for cache-friendly trilinear lookups.
	cube := thldBuildCube(lutImg, layout, cubeSize, level)
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	maxIdx := cubeSize - 1
	scale := float64(maxIdx) / 255.0
	var sumDelta float64

	for y := range h {
		sRow := y * src.Stride
		dRow := y * out.Stride
		for x := range w {
			si := sRow + x*4
			di := dRow + x*4

			r8 := src.Pix[si+0]
			g8 := src.Pix[si+1]
			b8 := src.Pix[si+2]
			a8 := src.Pix[si+3]

			rf := float64(r8) * scale
			gf := float64(g8) * scale
			bf := float64(b8) * scale

			r0 := int(math.Floor(rf))
			g0 := int(math.Floor(gf))
			b0 := int(math.Floor(bf))
			if r0 > maxIdx {
				r0 = maxIdx
			}
			if g0 > maxIdx {
				g0 = maxIdx
			}
			if b0 > maxIdx {
				b0 = maxIdx
			}
			r1 := r0 + 1
			if r1 > maxIdx {
				r1 = maxIdx
			}
			g1 := g0 + 1
			if g1 > maxIdx {
				g1 = maxIdx
			}
			b1 := b0 + 1
			if b1 > maxIdx {
				b1 = maxIdx
			}

			dr := rf - float64(r0)
			dg := gf - float64(g0)
			db := bf - float64(b0)

			lutR, lutG, lutB := thldTrilinear(cube, cubeSize, r0, r1, g0, g1, b0, b1, dr, dg, db)

			origR := float64(r8) / 255.0
			origG := float64(g8) / 255.0
			origB := float64(b8) / 255.0

			outR := thldQuantize01(origR + (lutR-origR)*strength)
			outG := thldQuantize01(origG + (lutG-origG)*strength)
			outB := thldQuantize01(origB + (lutB-origB)*strength)

			out.Pix[di+0] = outR
			out.Pix[di+1] = outG
			out.Pix[di+2] = outB
			out.Pix[di+3] = a8

			sumDelta += math.Abs(float64(outR)-float64(r8)) +
				math.Abs(float64(outG)-float64(g8)) +
				math.Abs(float64(outB)-float64(b8))
		}
	}

	meanDelta := sumDelta / (float64(w*h) * 3.0 * 255.0)
	return out, TexHaldReport{
		Mode:         TexHaldModeApply,
		Layout:       layout,
		CubeSize:     cubeSize,
		Width:        w,
		Height:       h,
		Strength:     strength,
		MeanDeltaRGB: meanDelta,
	}, nil
}

// TexHaldFile generates an identity 3D LUT PNG (when mode is "identity" or inPath is empty)
// or applies lutPath to inPath (when mode is "apply" or both inPath and lutPath are set),
// writing an 8-bit RGBA PNG to outPath.
func TexHaldFile(inPath, lutPath, outPath string, opts TexHaldOptions) (TexHaldReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexHaldReport{}, fmt.Errorf("media: output path is required")
	}

	mode, err := ParseTexHaldMode(opts.Mode)
	if err != nil {
		return TexHaldReport{}, err
	}
	hasIn := strings.TrimSpace(inPath) != ""
	hasLUT := strings.TrimSpace(lutPath) != ""
	if mode == "" {
		switch {
		case !hasIn && !hasLUT:
			mode = TexHaldModeIdentity
		case hasIn && hasLUT:
			mode = TexHaldModeApply
		default:
			return TexHaldReport{}, fmt.Errorf("media: apply mode requires both input image and LUT image (omit both for identity mode)")
		}
	}

	var (
		outImg *image.NRGBA
		report TexHaldReport
	)

	switch mode {
	case TexHaldModeIdentity:
		outImg, report, err = TexHaldIdentity(opts)
		if err != nil {
			return TexHaldReport{}, err
		}

	case TexHaldModeApply:
		if !hasIn {
			return TexHaldReport{}, fmt.Errorf("media: input path is required for apply mode")
		}
		if !hasLUT {
			return TexHaldReport{}, fmt.Errorf("media: LUT path is required for apply mode")
		}
		srcImg, err := thldDecodeFile(inPath)
		if err != nil {
			return TexHaldReport{}, err
		}
		lutImg, err := thldDecodeFile(lutPath)
		if err != nil {
			return TexHaldReport{}, err
		}
		outImg, report, err = TexHaldApply(srcImg, lutImg, opts)
		if err != nil {
			return TexHaldReport{}, err
		}
		report.Input = inPath
		report.LUT = lutPath

	default:
		return TexHaldReport{}, fmt.Errorf("media: unsupported mode %q", mode)
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexHaldReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexHaldReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func thldDecodeFile(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("media: open %s: %w", path, err)
	}
	defer f.Close()

	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("media: decode %s: %w", path, err)
	}
	return img, nil
}

func thldResolveSize(opts TexHaldOptions) (int, error) {
	size := opts.Size
	if !opts.SizeSet && size == 0 {
		size = thldDefaultSize
	}
	if size < thldMinSize || size > thldMaxSize {
		return 0, fmt.Errorf("media: strip size must be in [%d, %d], got %d", thldMinSize, thldMaxSize, size)
	}
	return size, nil
}

func thldResolveLevel(opts TexHaldOptions) (int, error) {
	level := opts.Level
	if !opts.LevelSet && level == 0 {
		level = thldDefaultLevel
	}
	if level < thldMinLevel || level > thldMaxLevel {
		return 0, fmt.Errorf("media: hald level must be in [%d, %d], got %d", thldMinLevel, thldMaxLevel, level)
	}
	return level, nil
}

func thldResolveStrength(opts TexHaldOptions) (float64, error) {
	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = thldDefaultStrength
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 || strength > 1 {
		return 0, fmt.Errorf("media: strength must be in [0, 1], got %v", strength)
	}
	return strength, nil
}

func thldDetectLUT(w, h int) (layout string, cubeSize int, level int, err error) {
	if w <= 0 || h <= 0 {
		return "", 0, 0, fmt.Errorf("media: LUT image is empty")
	}
	if h >= 2 && w == h*h {
		return TexHaldLayoutStrip, h, 0, nil
	}
	if w == h && w >= 8 {
		l := int(math.Round(math.Cbrt(float64(w))))
		if l >= 2 && l*l*l == w {
			return TexHaldLayoutHald, l * l, l, nil
		}
	}
	return "", 0, 0, fmt.Errorf("media: invalid 3D LUT dimensions %dx%d (expected N*N x N strip with N>=2 or L^3 x L^3 Hald CLUT with L>=2)", w, h)
}

func thldBuildCube(lut *image.NRGBA, layout string, cubeSize, level int) []float64 {
	n := cubeSize
	cube := make([]float64, n*n*n*3)
	const inv255 = 1.0 / 255.0

	if layout == TexHaldLayoutStrip {
		for bi := range n {
			bOff := bi * n * n
			baseX := bi * n
			for gi := range n {
				gOff := (bOff + gi*n) * 3
				rowOff := gi * lut.Stride
				for ri := range n {
					si := rowOff + (baseX+ri)*4
					di := gOff + ri*3
					cube[di+0] = float64(lut.Pix[si+0]) * inv255
					cube[di+1] = float64(lut.Pix[si+1]) * inv255
					cube[di+2] = float64(lut.Pix[si+2]) * inv255
				}
			}
		}
		return cube
	}

	// Hald CLUT layout: idx = ri + gi*N + bi*N*N, x = (gi%L)*N + ri, y = bi*L + gi/L.
	for bi := range n {
		bOff := bi * n * n
		for gi := range n {
			gOff := (bOff + gi*n) * 3
			y := bi*level + gi/level
			baseX := (gi % level) * n
			rowOff := y * lut.Stride
			for ri := range n {
				si := rowOff + (baseX+ri)*4
				di := gOff + ri*3
				cube[di+0] = float64(lut.Pix[si+0]) * inv255
				cube[di+1] = float64(lut.Pix[si+1]) * inv255
				cube[di+2] = float64(lut.Pix[si+2]) * inv255
			}
		}
	}
	return cube
}

func thldTrilinear(cube []float64, n, r0, r1, g0, g1, b0, b1 int, dr, dg, db float64) (float64, float64, float64) {
	nn := n * n
	i000 := (b0*nn + g0*n + r0) * 3
	i100 := (b0*nn + g0*n + r1) * 3
	i010 := (b0*nn + g1*n + r0) * 3
	i110 := (b0*nn + g1*n + r1) * 3
	i001 := (b1*nn + g0*n + r0) * 3
	i101 := (b1*nn + g0*n + r1) * 3
	i011 := (b1*nn + g1*n + r0) * 3
	i111 := (b1*nn + g1*n + r1) * 3

	odr := 1.0 - dr
	odg := 1.0 - dg
	odb := 1.0 - db

	var out [3]float64
	for c := range 3 {
		c00 := cube[i000+c]*odr + cube[i100+c]*dr
		c10 := cube[i010+c]*odr + cube[i110+c]*dr
		c01 := cube[i001+c]*odr + cube[i101+c]*dr
		c11 := cube[i011+c]*odr + cube[i111+c]*dr

		c0 := c00*odg + c10*dg
		c1 := c01*odg + c11*dg

		out[c] = c0*odb + c1*db
	}
	return out[0], out[1], out[2]
}

func thldQuantize01(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255.0))
}
