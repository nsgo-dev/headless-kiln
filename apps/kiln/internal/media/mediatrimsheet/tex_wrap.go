package mediatrimsheet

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

// Supported wrap modes for WrapTex and WrapTexFile.
const (
	TexWrapModeOffset = "offset"
	TexWrapModeBlend  = "blend"
	TexWrapModeMirror = "mirror"
)

const (
	twrpDefaultShift   = 0.5
	twrpDefaultFeather = 0.25
	twrpMaxFeather     = 0.5
)

// TexWrapOptions configures WrapTex and WrapTexFile.
// Use DefaultTexWrapOptions when overriding non-zero defaults to false or zero
// (such as Unroll: false or ShiftX: 0); a bare zero-value TexWrapOptions{}
// applies all defaults (Mode="blend", ShiftX=0.5, ShiftY=0.5, Feather=0.25,
// Unroll=true, Expand=false).
type TexWrapOptions struct {
	Mode       string
	ShiftX     float64
	ShiftXSet  bool
	ShiftY     float64
	ShiftYSet  bool
	PxX        int
	PxXSet     bool
	PxY        int
	PxYSet     bool
	Feather    float64
	FeatherSet bool
	Unroll     bool
	UnrollSet  bool
	Expand     bool
	ExpandSet  bool
}

// DefaultTexWrapOptions returns texture wrap options with all defaults explicitly set.
func DefaultTexWrapOptions() TexWrapOptions {
	return TexWrapOptions{
		Mode:       TexWrapModeBlend,
		ShiftX:     twrpDefaultShift,
		ShiftXSet:  true,
		ShiftY:     twrpDefaultShift,
		ShiftYSet:  true,
		Feather:    twrpDefaultFeather,
		FeatherSet: true,
		Unroll:     true,
		UnrollSet:  true,
		Expand:     false,
		ExpandSet:  true,
	}
}

// TexWrapReport summarizes a completed toroidal wrap or seamless tiling pass.
type TexWrapReport struct {
	Input         string  `json:"input,omitempty"`
	Output        string  `json:"output,omitempty"`
	Width         int     `json:"width"`
	Height        int     `json:"height"`
	Mode          string  `json:"mode"`
	ShiftX        float64 `json:"shiftX"`
	ShiftY        float64 `json:"shiftY"`
	PixelOffsetX  int     `json:"pixelOffsetX"`
	PixelOffsetY  int     `json:"pixelOffsetY"`
	Feather       float64 `json:"feather"`
	Unroll        bool    `json:"unroll"`
	Expand        bool    `json:"expand"`
	SeamMAEBefore float64 `json:"seamMAEBefore"`
	SeamMAEAfter  float64 `json:"seamMAEAfter"`
}

type twrpResolved struct {
	mode    string
	shiftX  float64
	shiftY  float64
	pxX     int
	pxXSet  bool
	pxY     int
	pxYSet  bool
	feather float64
	unroll  bool
	expand  bool
}

// ParseTexWrapMode validates and normalizes a -mode value.
func ParseTexWrapMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return TexWrapModeBlend, nil
	}
	switch m {
	case TexWrapModeOffset, TexWrapModeBlend, TexWrapModeMirror:
		return m, nil
	default:
		return "", fmt.Errorf("media: mode must be %q, %q, or %q, got %q",
			TexWrapModeOffset, TexWrapModeBlend, TexWrapModeMirror, raw)
	}
}

// WrapTex applies toroidal offset, seamless raised-cosine cross-seam blending,
// or 2x2 mirrored tiling to src, returning an 8-bit NRGBA image and border seam
// mismatch statistics before and after processing.
func WrapTex(src image.Image, opts TexWrapOptions) (*image.NRGBA, TexWrapReport, error) {
	if src == nil {
		return nil, TexWrapReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexWrapReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := twrpResolveOptions(opts)
	if err != nil {
		return nil, TexWrapReport{}, err
	}

	seamBefore := twrpSeamMAE(in)

	var out *image.NRGBA
	var dx, dy int

	switch cfg.mode {
	case TexWrapModeOffset:
		if cfg.pxXSet {
			dx = cfg.pxX
		} else {
			dx = int(math.Round(cfg.shiftX * float64(w)))
		}
		if cfg.pxYSet {
			dy = cfg.pxY
		} else {
			dy = int(math.Round(cfg.shiftY * float64(h)))
		}
		out = twrpOffset(in, dx, dy)
	case TexWrapModeBlend:
		dx = w / 2
		dy = h / 2
		out = twrpBlend(in, cfg.feather, cfg.unroll)
	case TexWrapModeMirror:
		out = twrpMirror(in, cfg.expand)
	}

	seamAfter := twrpSeamMAE(out)

	report := TexWrapReport{
		Width:         out.Bounds().Dx(),
		Height:        out.Bounds().Dy(),
		Mode:          cfg.mode,
		ShiftX:        cfg.shiftX,
		ShiftY:        cfg.shiftY,
		PixelOffsetX:  dx,
		PixelOffsetY:  dy,
		Feather:       cfg.feather,
		Unroll:        cfg.unroll,
		Expand:        cfg.expand,
		SeamMAEBefore: twrpRound6(seamBefore),
		SeamMAEAfter:  twrpRound6(seamAfter),
	}
	return out, report, nil
}

// WrapTexFile reads an input image from inPath, applies WrapTex, and atomically
// writes the 8-bit RGBA PNG result to outPath.
func WrapTexFile(inPath, outPath string, opts TexWrapOptions) (TexWrapReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexWrapReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexWrapReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := twrpResolveOptions(opts); err != nil {
		return TexWrapReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexWrapReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexWrapReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexWrapReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := WrapTex(src, opts)
	if err != nil {
		return TexWrapReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexWrapReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexWrapReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func twrpResolveOptions(opts TexWrapOptions) (twrpResolved, error) {
	mode, err := ParseTexWrapMode(opts.Mode)
	if err != nil {
		return twrpResolved{}, err
	}

	shiftX := opts.ShiftX
	if !opts.ShiftXSet && shiftX == 0 {
		shiftX = twrpDefaultShift
	}
	if math.IsNaN(shiftX) || math.IsInf(shiftX, 0) || shiftX < 0 || shiftX >= 1.0 {
		return twrpResolved{}, fmt.Errorf("media: shift-x must be in [0, 1), got %v", shiftX)
	}

	shiftY := opts.ShiftY
	if !opts.ShiftYSet && shiftY == 0 {
		shiftY = twrpDefaultShift
	}
	if math.IsNaN(shiftY) || math.IsInf(shiftY, 0) || shiftY < 0 || shiftY >= 1.0 {
		return twrpResolved{}, fmt.Errorf("media: shift-y must be in [0, 1), got %v", shiftY)
	}

	feather := opts.Feather
	if !opts.FeatherSet && feather == 0 {
		feather = twrpDefaultFeather
	}
	if math.IsNaN(feather) || math.IsInf(feather, 0) || feather <= 0 || feather > twrpMaxFeather {
		return twrpResolved{}, fmt.Errorf("media: feather must be in (0, 0.5], got %v", feather)
	}

	unroll := opts.Unroll
	if !opts.UnrollSet {
		unroll = true
	}

	expand := opts.Expand
	if !opts.ExpandSet {
		expand = false
	}

	return twrpResolved{
		mode:    mode,
		shiftX:  shiftX,
		shiftY:  shiftY,
		pxX:     opts.PxX,
		pxXSet:  opts.PxXSet,
		pxY:     opts.PxY,
		pxYSet:  opts.PxYSet,
		feather: feather,
		unroll:  unroll,
		expand:  expand,
	}, nil
}

// twrpOffset rolls src toroidally by (dx, dy) pixels so dst(x, y) = src((x-dx)%w, (y-dy)%h).
func twrpOffset(src *image.NRGBA, dx, dy int) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	sxTab := make([]int, w)
	for x := range w {
		sxTab[x] = twrpMod(x-dx, w)
	}

	for y := range h {
		sy := twrpMod(y-dy, h)
		sRow := sy * src.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + sxTab[x]*4
			dOff := dRow + x*4
			out.Pix[dOff+0] = src.Pix[sOff+0]
			out.Pix[dOff+1] = src.Pix[sOff+1]
			out.Pix[dOff+2] = src.Pix[sOff+2]
			out.Pix[dOff+3] = src.Pix[sOff+3]
		}
	}
	return out
}

// twrpBlend performs a separable 2D raised-cosine cross-seam blend between src
// and its half-period toroidal roll. Because the 1D raised-cosine weights vanish
// identically on opposite borders and reach 1 across the interior center, both
// the outer borders and the rolled center cross-seam are seamless. When unroll
// is true, the original center stays centered; when false, the output is rolled
// by (w/2, h/2) to bring the healed seam to the center for inspection.
func twrpBlend(src *image.NRGBA, feather float64, unroll bool) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	rx, ry := w/2, h/2

	mx := twrpFeatherMask(w, feather)
	my := twrpFeatherMask(h, feather)

	blended := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		wy := my[y]
		wyInv := 1.0 - wy
		ry0 := y * src.Stride
		ry1 := twrpMod(y-ry, h) * src.Stride
		dRow := y * blended.Stride
		for x := range w {
			wx := mx[x]
			wxInv := 1.0 - wx

			sx0 := x * 4
			sx1 := twrpMod(x-rx, w) * 4

			o00 := ry0 + sx0
			o10 := ry0 + sx1
			o01 := ry1 + sx0
			o11 := ry1 + sx1

			w00 := wx * wy
			w10 := wxInv * wy
			w01 := wx * wyInv
			w11 := wxInv * wyInv

			dOff := dRow + x*4
			for c := range 4 {
				v := w00*float64(src.Pix[o00+c]) +
					w10*float64(src.Pix[o10+c]) +
					w01*float64(src.Pix[o01+c]) +
					w11*float64(src.Pix[o11+c])
				blended.Pix[dOff+c] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(v / 255.0))
			}
		}
	}

	if !unroll {
		return twrpOffset(blended, rx, ry)
	}
	return blended
}

// twrpFeatherMask builds a symmetric 1D raised-cosine weight profile of length n
// that is 0 at i=0 and i=n-1 and rises smoothly to 1 over feather*n pixels.
func twrpFeatherMask(n int, feather float64) []float64 {
	mask := make([]float64, n)
	if n <= 1 {
		if n == 1 {
			mask[0] = 1.0
		}
		return mask
	}
	invN := 1.0 / float64(n)
	for i := range n {
		edgeDist := i
		if d := n - 1 - i; d < edgeDist {
			edgeDist = d
		}
		t := mediatexpack.Clamp01((float64(edgeDist) * invN) / feather)
		mask[i] = 0.5 - 0.5*math.Cos(math.Pi*t)
	}
	return mask
}

func twrpMirror(src *image.NRGBA, expand bool) *image.NRGBA {
	if expand {
		return twrpMirrorExpand(src)
	}
	return twrpMirrorSameSize(src)
}

func twrpMirrorExpand(src *image.NRGBA) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	outW, outH := w*2, h*2
	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))

	for y := range outH {
		sy := y
		if sy >= h {
			sy = outH - 1 - y
		}
		sRow := sy * src.Stride
		dRow := y * out.Stride
		for x := range outW {
			sx := x
			if sx >= w {
				sx = outW - 1 - x
			}
			sOff := sRow + sx*4
			dOff := dRow + x*4
			out.Pix[dOff+0] = src.Pix[sOff+0]
			out.Pix[dOff+1] = src.Pix[sOff+1]
			out.Pix[dOff+2] = src.Pix[sOff+2]
			out.Pix[dOff+3] = src.Pix[sOff+3]
		}
	}
	return out
}

func twrpMirrorSameSize(src *image.NRGBA) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	sxTab := make([]float64, w)
	if w > 1 {
		maxX := float64(w - 1)
		for x := range w {
			t := float64(x) / maxX
			f := 2.0 * t
			if t > 0.5 {
				f = 2.0 * (1.0 - t)
			}
			sxTab[x] = f * maxX
		}
	}

	syTab := make([]float64, h)
	if h > 1 {
		maxY := float64(h - 1)
		for y := range h {
			t := float64(y) / maxY
			f := 2.0 * t
			if t > 0.5 {
				f = 2.0 * (1.0 - t)
			}
			syTab[y] = f * maxY
		}
	}

	for y := range h {
		dRow := y * out.Stride
		sy := syTab[y]
		for x := range w {
			r, g, b, a := twrpBilinearSample(src, sxTab[x], sy)
			dOff := dRow + x*4
			out.Pix[dOff+0] = r
			out.Pix[dOff+1] = g
			out.Pix[dOff+2] = b
			out.Pix[dOff+3] = a
		}
	}
	return out
}

func twrpBilinearSample(src *image.NRGBA, fx, fy float64) (uint8, uint8, uint8, uint8) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	if x0 < 0 {
		x0, tx = 0, 0
	}
	if y0 < 0 {
		y0, ty = 0, 0
	}
	x1 := x0 + 1
	y1 := y0 + 1
	if x0 >= w-1 {
		x0, x1, tx = w-1, w-1, 0
	}
	if y0 >= h-1 {
		y0, y1, ty = h-1, h-1, 0
	}

	o00 := y0*src.Stride + x0*4
	o10 := y0*src.Stride + x1*4
	o01 := y1*src.Stride + x0*4
	o11 := y1*src.Stride + x1*4

	w00 := (1.0 - tx) * (1.0 - ty)
	w10 := tx * (1.0 - ty)
	w01 := (1.0 - tx) * ty
	w11 := tx * ty

	var out [4]uint8
	for c := range 4 {
		v := w00*float64(src.Pix[o00+c]) +
			w10*float64(src.Pix[o10+c]) +
			w01*float64(src.Pix[o01+c]) +
			w11*float64(src.Pix[o11+c])
		out[c] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(v / 255.0))
	}
	return out[0], out[1], out[2], out[3]
}

func twrpMod(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

// twrpSeamMAE computes the mean normalized RGB border mismatch across opposite
// horizontal (left vs right) and vertical (top vs bottom) edges in [0..1].
func twrpSeamMAE(img *image.NRGBA) float64 {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w <= 1 && h <= 1 {
		return 0
	}

	hMAE := 0.0
	if w > 1 {
		sumH := 0.0
		lastX := (w - 1) * 4
		for y := range h {
			row := y * img.Stride
			oL := row
			oR := row + lastX
			dr := math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
			dg := math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
			db := math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
			sumH += (dr + dg + db) / (3.0 * 255.0)
		}
		hMAE = sumH / float64(h)
	}

	vMAE := 0.0
	if h > 1 {
		sumV := 0.0
		topRow := 0
		botRow := (h - 1) * img.Stride
		for x := range w {
			xOff := x * 4
			oT := topRow + xOff
			oB := botRow + xOff
			dr := math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
			dg := math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
			db := math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
			sumV += (dr + dg + db) / (3.0 * 255.0)
		}
		vMAE = sumV / float64(w)
	}

	if w <= 1 {
		return vMAE
	}
	if h <= 1 {
		return hMAE
	}
	return 0.5 * (hMAE + vMAE)
}

func twrpRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
