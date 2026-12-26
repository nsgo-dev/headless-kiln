package mediatexspecaa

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// TexSeamMode names a seamless tile synthesis mode.
type TexSeamMode string

const (
	TexSeamBlend  TexSeamMode = "blend"
	TexSeamMirror TexSeamMode = "mirror"
	TexSeamEdge   TexSeamMode = "edge"
	// TexSeamOffset rolls the image toroidally, moving its border seam inside the tile for painting over, without blending.
	TexSeamOffset TexSeamMode = "offset"
)

// ListTexSeamModes returns all supported seamless texture modes in deterministic order.
func ListTexSeamModes() []TexSeamMode {
	return []TexSeamMode{
		TexSeamBlend,
		TexSeamMirror,
		TexSeamEdge,
		TexSeamOffset,
	}
}

// ParseTexSeamMode parses a seamless texture mode name.
func ParseTexSeamMode(s string) (TexSeamMode, error) {
	mode := TexSeamMode(strings.ToLower(strings.TrimSpace(s)))
	switch mode {
	case TexSeamBlend, TexSeamMirror, TexSeamEdge, TexSeamOffset:
		return mode, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want blend, mirror, edge or offset)", s)
	}
}

// TexSeamOptions configures MakeSeamlessImage and MakeSeamlessFile.
// A bare zero-value TexSeamOptions{} uses blend mode, overlap 0.25 and axis "xy".
type TexSeamOptions struct {
	Mode       TexSeamMode
	Overlap    float64
	OverlapSet bool
	Axis       string
	AuditOnly  bool
	// Sharpness shapes the blend and edge transition curves: 1 (or 0) keeps the raised cosine, larger values steepen it about its midpoint and smaller ones soften it.
	Sharpness float64
	// HighPass evens out low-frequency lighting before tiling: 0 disables it, a value up to 1 is the strength with a blur radius of a quarter of the shorter side, and a larger value is the blur radius in pixels at full strength.
	HighPass float64
	// DoubleSize makes mirror mode write a tile twice the size on each tiling axis, the image beside its mirror copies, instead of folding it into the input size.
	DoubleSize bool
	// CenterSeam rolls the result by half a tile on each tiling axis, so the healed seam sits in the middle for inspection.
	CenterSeam bool
	// ShiftX and ShiftY are the offset mode's roll as fractions of the width and height in [0, 1); both default to 0.5 unless ShiftSet.
	ShiftX, ShiftY float64
	ShiftSet       bool
	// PxX and PxY, when PxXSet or PxYSet, give the offset mode's roll in pixels instead of ShiftX or ShiftY.
	PxX, PxY       int
	PxXSet, PxYSet bool
}

// DefaultTexSeamOptions returns seamless options with all defaults explicitly set.
func DefaultTexSeamOptions() TexSeamOptions {
	return TexSeamOptions{
		Mode:       TexSeamBlend,
		Overlap:    0.25,
		OverlapSet: true,
		Axis:       "xy",
		AuditOnly:  false,
	}
}

// TexSeamMetrics records normalized [0, 1] mean absolute RGB border differences.
type TexSeamMetrics struct {
	HorizSeamMAE   float64 `json:"horizSeamMAE"`
	VertSeamMAE    float64 `json:"vertSeamMAE"`
	OverallSeamMAE float64 `json:"overallSeamMAE"`
}

// TexSeamReport summarizes a seamless tile synthesis or seam audit pass.
type TexSeamReport struct {
	Input        string         `json:"input,omitempty"`
	Output       string         `json:"output,omitempty"`
	Mode         string         `json:"mode"`
	Axis         string         `json:"axis"`
	Width        int            `json:"width"`
	Height       int            `json:"height"`
	Overlap      float64        `json:"overlap"`
	Before       TexSeamMetrics `json:"before"`
	After        TexSeamMetrics `json:"after"`
	ReductionPct float64        `json:"reductionPct"`
	Sharpness    float64        `json:"sharpness,omitempty"`
	HighPass     float64        `json:"highPass,omitempty"`
	DoubleSize   bool           `json:"doubleSize,omitempty"`
	CenterSeam   bool           `json:"centerSeam,omitempty"`
	OffsetX      int            `json:"offsetX,omitempty"`
	OffsetY      int            `json:"offsetY,omitempty"`
}

type tsmlResolved struct {
	mode       TexSeamMode
	overlap    float64
	axis       string
	auditOnly  bool
	sharpness  float64
	highPass   float64
	doubleSize bool
	centerSeam bool
	shiftX     float64
	shiftY     float64
	pxX, pxY   int
	pxXSet     bool
	pxYSet     bool
}

// MakeSeamlessImage converts src into a tileable non-premultiplied RGBA image
// using deterministic CPU math and returns quantitative before/after border seam metrics.
func MakeSeamlessImage(src image.Image, opts TexSeamOptions) (*image.NRGBA, TexSeamReport, error) {
	if src == nil {
		return nil, TexSeamReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexSeamReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tsmlResolveOptions(opts)
	if err != nil {
		return nil, TexSeamReport{}, err
	}

	before := tsmlMeasureSeam(in)
	if cfg.auditOnly {
		cp := tsmlCloneNRGBA(in)
		report := TexSeamReport{
			Mode:         string(cfg.mode),
			Axis:         cfg.axis,
			Width:        w,
			Height:       h,
			Overlap:      cfg.overlap,
			Before:       before,
			After:        before,
			ReductionPct: 0,
		}
		return cp, report, nil
	}

	buf := tsmlToFloatBuf(in)
	if cfg.highPass > 0 {
		buf = tsmlHighPass(buf, w, h, cfg.highPass)
	}
	tileX := cfg.axis == "xy" || cfg.axis == "x"
	tileY := cfg.axis == "xy" || cfg.axis == "y"
	outW, outH := w, h
	var outBuf []float64
	var offX, offY int
	switch cfg.mode {
	case TexSeamBlend:
		outBuf = tsmlBlend(buf, w, h, cfg.overlap, cfg.axis, cfg.sharpness)
	case TexSeamMirror:
		if cfg.doubleSize {
			outBuf, outW, outH = tsmlMirrorDouble(buf, w, h, tileX, tileY)
		} else {
			outBuf = tsmlMirror(buf, w, h, cfg.axis)
		}
	case TexSeamEdge:
		outBuf = tsmlEdge(buf, w, h, cfg.overlap, cfg.axis, cfg.sharpness)
	case TexSeamOffset:
		if tileX {
			offX = int(math.Round(cfg.shiftX * float64(w)))
			if cfg.pxXSet {
				offX = cfg.pxX
			}
		}
		if tileY {
			offY = int(math.Round(cfg.shiftY * float64(h)))
			if cfg.pxYSet {
				offY = cfg.pxY
			}
		}
		outBuf = tsmlRoll(buf, w, h, offX, offY)
	default:
		return nil, TexSeamReport{}, fmt.Errorf("media: unsupported seamless mode %q", cfg.mode)
	}
	if cfg.centerSeam {
		var rx, ry int
		if tileX {
			rx = outW / 2
		}
		if tileY {
			ry = outH / 2
		}
		outBuf = tsmlRoll(outBuf, outW, outH, rx, ry)
	}

	out := tsmlFromFloatBuf(outBuf, outW, outH)
	after := tsmlMeasureSeam(out)
	reduction := tsmlReductionPct(before, after, cfg.axis)

	report := TexSeamReport{
		Mode:         string(cfg.mode),
		Axis:         cfg.axis,
		Width:        outW,
		Height:       outH,
		Overlap:      cfg.overlap,
		Before:       before,
		After:        after,
		ReductionPct: reduction,
		HighPass:     cfg.highPass,
		DoubleSize:   cfg.doubleSize && cfg.mode == TexSeamMirror,
		CenterSeam:   cfg.centerSeam,
		OffsetX:      offX,
		OffsetY:      offY,
	}
	if cfg.sharpness != 1 {
		report.Sharpness = cfg.sharpness
	}
	return out, report, nil
}

// MakeSeamlessFile reads a PNG or JPEG texture from inPath, applies MakeSeamlessImage,
// and unless opts.AuditOnly is set, atomically writes the result as PNG or JPEG to outPath.
func MakeSeamlessFile(inPath, outPath string, opts TexSeamOptions) (TexSeamReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexSeamReport{}, fmt.Errorf("media: input path is empty")
	}
	cfg, err := tsmlResolveOptions(opts)
	if err != nil {
		return TexSeamReport{}, err
	}

	var ext string
	if !cfg.auditOnly {
		if strings.TrimSpace(outPath) == "" {
			return TexSeamReport{}, fmt.Errorf("media: output path is empty")
		}
		ext = strings.ToLower(filepath.Ext(outPath))
		switch ext {
		case ".png", ".jpg", ".jpeg":
		default:
			return TexSeamReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
		}
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexSeamReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexSeamReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := MakeSeamlessImage(src, opts)
	if err != nil {
		return TexSeamReport{}, err
	}

	report.Input = inPath
	if cfg.auditOnly {
		return report, nil
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexSeamReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}

	switch ext {
	case ".jpg", ".jpeg":
		err = mediaexr.WriteFileAtomic(outPath, func(w io.Writer) error {
			return jpeg.Encode(w, outImg, &jpeg.Options{Quality: 92})
		})
	default:
		err = mediaexr.WritePNG(outPath, outImg)
	}
	if err != nil {
		return TexSeamReport{}, err
	}

	report.Output = outPath
	return report, nil
}

func tsmlResolveOptions(opts TexSeamOptions) (tsmlResolved, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = TexSeamBlend
	} else {
		var err error
		mode, err = ParseTexSeamMode(string(mode))
		if err != nil {
			return tsmlResolved{}, fmt.Errorf("media: %w", err)
		}
	}

	overlap := opts.Overlap
	if !opts.OverlapSet && overlap == 0 {
		overlap = 0.25
	}
	if math.IsNaN(overlap) || math.IsInf(overlap, 0) || overlap < 0.05 || overlap > 0.5 {
		return tsmlResolved{}, fmt.Errorf("media: overlap must be between 0.05 and 0.5, got %v", overlap)
	}

	axis := strings.ToLower(strings.TrimSpace(opts.Axis))
	if axis == "" {
		axis = "xy"
	}
	switch axis {
	case "xy", "x", "y":
	default:
		return tsmlResolved{}, fmt.Errorf("media: unknown axis %q (want xy, x or y)", opts.Axis)
	}

	sharpness := opts.Sharpness
	if sharpness == 0 {
		sharpness = 1
	}
	if math.IsNaN(sharpness) || math.IsInf(sharpness, 0) || sharpness <= 0 {
		return tsmlResolved{}, fmt.Errorf("media: sharpness must be greater than 0, got %v", opts.Sharpness)
	}
	if math.IsNaN(opts.HighPass) || math.IsInf(opts.HighPass, 0) || opts.HighPass < 0 {
		return tsmlResolved{}, fmt.Errorf("media: high-pass must be >= 0, got %v", opts.HighPass)
	}
	shiftX, shiftY := 0.5, 0.5
	if opts.ShiftSet {
		shiftX, shiftY = opts.ShiftX, opts.ShiftY
	}
	for _, v := range []float64{shiftX, shiftY} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v >= 1 {
			return tsmlResolved{}, fmt.Errorf("media: shift must be in [0, 1), got %v", v)
		}
	}

	return tsmlResolved{
		mode:       mode,
		overlap:    overlap,
		axis:       axis,
		auditOnly:  opts.AuditOnly,
		sharpness:  sharpness,
		highPass:   opts.HighPass,
		doubleSize: opts.DoubleSize,
		centerSeam: opts.CenterSeam,
		shiftX:     shiftX,
		shiftY:     shiftY,
		pxX:        opts.PxX,
		pxY:        opts.PxY,
		pxXSet:     opts.PxXSet,
		pxYSet:     opts.PxYSet,
	}, nil
}

func tsmlMeasureSeam(img *image.NRGBA) TexSeamMetrics {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	var horizSum float64
	if w > 1 && h > 0 {
		for y := range h {
			row := y * img.Stride
			lo := row
			ro := row + (w-1)*4
			dr := math.Abs(float64(img.Pix[lo+0]) - float64(img.Pix[ro+0]))
			dg := math.Abs(float64(img.Pix[lo+1]) - float64(img.Pix[ro+1]))
			db := math.Abs(float64(img.Pix[lo+2]) - float64(img.Pix[ro+2]))
			horizSum += (dr + dg + db) / (3.0 * 255.0)
		}
		horizSum /= float64(h)
	}

	var vertSum float64
	if h > 1 && w > 0 {
		topRow := 0
		botRow := (h - 1) * img.Stride
		for x := range w {
			to := topRow + x*4
			bo := botRow + x*4
			dr := math.Abs(float64(img.Pix[to+0]) - float64(img.Pix[bo+0]))
			dg := math.Abs(float64(img.Pix[to+1]) - float64(img.Pix[bo+1]))
			db := math.Abs(float64(img.Pix[to+2]) - float64(img.Pix[bo+2]))
			vertSum += (dr + dg + db) / (3.0 * 255.0)
		}
		vertSum /= float64(w)
	}

	return TexSeamMetrics{
		HorizSeamMAE:   horizSum,
		VertSeamMAE:    vertSum,
		OverallSeamMAE: 0.5 * (horizSum + vertSum),
	}
}

func tsmlReductionPct(before, after TexSeamMetrics, axis string) float64 {
	var b, a float64
	switch axis {
	case "x":
		b, a = before.HorizSeamMAE, after.HorizSeamMAE
	case "y":
		b, a = before.VertSeamMAE, after.VertSeamMAE
	default:
		b, a = before.OverallSeamMAE, after.OverallSeamMAE
	}
	if b <= 0 {
		return 0
	}
	return (b - a) / b * 100.0
}

func tsmlCloneNRGBA(in *image.NRGBA) *image.NRGBA {
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	cp := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		copy(cp.Pix[y*cp.Stride:y*cp.Stride+w*4], in.Pix[y*in.Stride:y*in.Stride+w*4])
	}
	return cp
}

func tsmlToFloatBuf(in *image.NRGBA) []float64 {
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	buf := make([]float64, w*h*4)
	for y := range h {
		so := y * in.Stride
		rowOff := y * w * 4
		for x := range w {
			po := so + x*4
			idx := rowOff + x*4
			buf[idx+0] = float64(in.Pix[po+0]) / 255.0
			buf[idx+1] = float64(in.Pix[po+1]) / 255.0
			buf[idx+2] = float64(in.Pix[po+2]) / 255.0
			buf[idx+3] = float64(in.Pix[po+3]) / 255.0
		}
	}
	return buf
}

func tsmlFromFloatBuf(buf []float64, w, h int) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		do := y * out.Stride
		rowOff := y * w * 4
		for x := range w {
			idx := rowOff + x*4
			qo := do + x*4
			out.Pix[qo+0] = mediatexpack.QuantizeU8(buf[idx+0])
			out.Pix[qo+1] = mediatexpack.QuantizeU8(buf[idx+1])
			out.Pix[qo+2] = mediatexpack.QuantizeU8(buf[idx+2])
			out.Pix[qo+3] = mediatexpack.QuantizeU8(buf[idx+3])
		}
	}
	return out
}

func tsmlCosineWeights(n int, overlap float64) []float64 {
	weights := make([]float64, n)
	if n <= 2 {
		for i := range weights {
			weights[i] = 1.0
		}
		return weights
	}
	maxDist := float64((n - 1) / 2)
	band := overlap * float64(n)
	if band > maxDist {
		band = maxDist
	}
	if band < 1.0 {
		band = 1.0
	}
	for i := range n {
		d := i
		if n-1-i < d {
			d = n - 1 - i
		}
		u := mediatexpack.Clamp01(float64(d) / band)
		weights[i] = 0.5 * (1.0 - math.Cos(math.Pi*u))
	}
	return weights
}

// tsmlBlend applies separable half-period offset + smooth cosine crossfade.
// Running X then Y forms a 4-way cosine diamond partition of unity that keeps
// the interior intact while eliminating both outer and internal seams.
func tsmlBlend(src []float64, w, h int, overlap float64, axis string, sharpness float64) []float64 {
	cur := src
	if (axis == "xy" || axis == "x") && w > 2 {
		wx := tsmlShapeWeights(tsmlCosineWeights(w, overlap), sharpness)
		halfW := w / 2
		next := make([]float64, w*h*4)
		for y := range h {
			rowOff := y * w * 4
			for x := range w {
				sx := (x + halfW) % w
				o0 := rowOff + x*4
				o1 := rowOff + sx*4
				wt := wx[x]
				inv := 1.0 - wt
				next[o0+0] = cur[o0+0]*wt + cur[o1+0]*inv
				next[o0+1] = cur[o0+1]*wt + cur[o1+1]*inv
				next[o0+2] = cur[o0+2]*wt + cur[o1+2]*inv
				next[o0+3] = cur[o0+3]*wt + cur[o1+3]*inv
			}
		}
		cur = next
	}
	if (axis == "xy" || axis == "y") && h > 2 {
		wy := tsmlShapeWeights(tsmlCosineWeights(h, overlap), sharpness)
		halfH := h / 2
		next := make([]float64, w*h*4)
		for y := range h {
			sy := (y + halfH) % h
			row0 := y * w * 4
			row1 := sy * w * 4
			wt := wy[y]
			inv := 1.0 - wt
			for x := range w {
				o0 := row0 + x*4
				o1 := row1 + x*4
				next[o0+0] = cur[o0+0]*wt + cur[o1+0]*inv
				next[o0+1] = cur[o0+1]*wt + cur[o1+1]*inv
				next[o0+2] = cur[o0+2]*wt + cur[o1+2]*inv
				next[o0+3] = cur[o0+3]*wt + cur[o1+3]*inv
			}
		}
		cur = next
	}
	return cur
}

func tsmlSampleBilinear(src []float64, w, h int, fx, fy float64) (r, g, b, a float64) {
	if fx < 0 {
		fx = 0
	} else if fx > float64(w-1) {
		fx = float64(w - 1)
	}
	if fy < 0 {
		fy = 0
	} else if fy > float64(h-1) {
		fy = float64(h - 1)
	}
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	x1 := x0 + 1
	if x1 >= w {
		x1 = w - 1
	}
	y1 := y0 + 1
	if y1 >= h {
		y1 = h - 1
	}
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	o00 := (y0*w + x0) * 4
	o10 := (y0*w + x1) * 4
	o01 := (y1*w + x0) * 4
	o11 := (y1*w + x1) * 4

	w00 := (1.0 - tx) * (1.0 - ty)
	w10 := tx * (1.0 - ty)
	w01 := (1.0 - tx) * ty
	w11 := tx * ty

	r = src[o00+0]*w00 + src[o10+0]*w10 + src[o01+0]*w01 + src[o11+0]*w11
	g = src[o00+1]*w00 + src[o10+1]*w10 + src[o01+1]*w01 + src[o11+1]*w11
	b = src[o00+2]*w00 + src[o10+2]*w10 + src[o01+2]*w01 + src[o11+2]*w11
	a = src[o00+3]*w00 + src[o10+3]*w10 + src[o01+3]*w01 + src[o11+3]*w11
	return r, g, b, a
}

// tsmlMirror folds the texture into a symmetric ping-pong tile at the same
// dimensions, guaranteeing exact 0 border seam error on every active axis.
func tsmlMirror(src []float64, w, h int, axis string) []float64 {
	mirrorX := axis == "xy" || axis == "x"
	mirrorY := axis == "xy" || axis == "y"

	xs := make([]float64, w)
	for x := range w {
		if mirrorX && w > 1 {
			u := float64(x) / float64(w-1)
			t := 1.0 - math.Abs(2.0*u-1.0)
			xs[x] = t * float64(w-1)
		} else {
			xs[x] = float64(x)
		}
	}

	ys := make([]float64, h)
	for y := range h {
		if mirrorY && h > 1 {
			v := float64(y) / float64(h-1)
			t := 1.0 - math.Abs(2.0*v-1.0)
			ys[y] = t * float64(h-1)
		} else {
			ys[y] = float64(y)
		}
	}

	dst := make([]float64, w*h*4)
	for y := range h {
		fy := ys[y]
		rowOff := y * w * 4
		for x := range w {
			r, g, b, a := tsmlSampleBilinear(src, w, h, xs[x], fy)
			off := rowOff + x*4
			dst[off+0] = r
			dst[off+1] = g
			dst[off+2] = b
			dst[off+3] = a
		}
	}
	return dst
}

// tsmlEdge feathers opposite border strips of width overlap toward their
// symmetric average while leaving the interior unmodified.
func tsmlEdge(src []float64, w, h int, overlap float64, axis string, sharpness float64) []float64 {
	cur := src
	if (axis == "xy" || axis == "x") && w > 1 {
		wx := tsmlShapeWeights(tsmlCosineWeights(w, overlap), sharpness)
		next := make([]float64, w*h*4)
		for y := range h {
			rowOff := y * w * 4
			for x := range w {
				ox := w - 1 - x
				o0 := rowOff + x*4
				o1 := rowOff + ox*4
				wSelf := 0.5 * (1.0 + wx[x])
				wOpp := 0.5 * (1.0 - wx[x])
				next[o0+0] = cur[o0+0]*wSelf + cur[o1+0]*wOpp
				next[o0+1] = cur[o0+1]*wSelf + cur[o1+1]*wOpp
				next[o0+2] = cur[o0+2]*wSelf + cur[o1+2]*wOpp
				next[o0+3] = cur[o0+3]*wSelf + cur[o1+3]*wOpp
			}
		}
		cur = next
	}
	if (axis == "xy" || axis == "y") && h > 1 {
		wy := tsmlShapeWeights(tsmlCosineWeights(h, overlap), sharpness)
		next := make([]float64, w*h*4)
		for y := range h {
			oy := h - 1 - y
			row0 := y * w * 4
			row1 := oy * w * 4
			wSelf := 0.5 * (1.0 + wy[y])
			wOpp := 0.5 * (1.0 - wy[y])
			for x := range w {
				o0 := row0 + x*4
				o1 := row1 + x*4
				next[o0+0] = cur[o0+0]*wSelf + cur[o1+0]*wOpp
				next[o0+1] = cur[o0+1]*wSelf + cur[o1+1]*wOpp
				next[o0+2] = cur[o0+2]*wSelf + cur[o1+2]*wOpp
				next[o0+3] = cur[o0+3]*wSelf + cur[o1+3]*wOpp
			}
		}
		cur = next
	}
	return cur
}

// tsmlShapeWeights steepens (sharpness > 1) or softens (sharpness < 1) transition weights in [0, 1] about their midpoint, keeping 0, 0.5 and 1 in place; sharpness 1 leaves them as they are.
func tsmlShapeWeights(weights []float64, sharpness float64) []float64 {
	if sharpness == 1 {
		return weights
	}
	for i, m := range weights {
		m = mediatexpack.Clamp01(m)
		if m <= 0.5 {
			weights[i] = 0.5 * math.Pow(2*m, sharpness)
		} else {
			weights[i] = 1 - 0.5*math.Pow(2*(1-m), sharpness)
		}
	}
	return weights
}

// tsmlRoll rolls an RGBA float buffer toroidally so dst(x, y) = src(x-dx, y-dy), wrapping at the borders.
func tsmlRoll(src []float64, w, h, dx, dy int) []float64 {
	dst := make([]float64, len(src))
	for y := range h {
		sy := ((y-dy)%h + h) % h
		for x := range w {
			sx := ((x-dx)%w + w) % w
			copy(dst[(y*w+x)*4:(y*w+x)*4+4], src[(sy*w+sx)*4:(sy*w+sx)*4+4])
		}
	}
	return dst
}

// tsmlMirrorDouble places the image beside its mirror copies on each tiling axis, giving a tile twice the size there whose opposite borders match exactly.
func tsmlMirrorDouble(src []float64, w, h int, tileX, tileY bool) ([]float64, int, int) {
	outW, outH := w, h
	if tileX {
		outW = 2 * w
	}
	if tileY {
		outH = 2 * h
	}
	dst := make([]float64, outW*outH*4)
	for y := range outH {
		sy := y
		if sy >= h {
			sy = outH - 1 - y
		}
		for x := range outW {
			sx := x
			if sx >= w {
				sx = outW - 1 - x
			}
			copy(dst[(y*outW+x)*4:(y*outW+x)*4+4], src[(sy*w+sx)*4:(sy*w+sx)*4+4])
		}
	}
	return dst, outW, outH
}

// tsmlHighPass evens out low-frequency lighting by subtracting a wide three-pass box blur of each RGB channel and restoring the channel's mean. A value up to 1 is the strength, with a radius of a quarter of the shorter side; a larger value is the radius in pixels at full strength.
func tsmlHighPass(src []float64, w, h int, highPass float64) []float64 {
	strength := 1.0
	var radius int
	if highPass <= 1 {
		strength = highPass
		radius = max(min(w, h)/4, 2)
	} else {
		radius = min(max(int(math.Round(highPass)), 1), max(w, h))
	}
	out := make([]float64, len(src))
	copy(out, src)
	ch := make([]float64, w*h)
	for c := range 3 {
		var mean float64
		for i := range ch {
			ch[i] = src[i*4+c]
			mean += ch[i]
		}
		mean /= float64(len(ch))
		blur := tsmlBoxBlur3(ch, w, h, radius)
		for i := range ch {
			out[i*4+c] = mediatexpack.Clamp01(ch[i] + strength*(mean-blur[i]))
		}
	}
	return out
}

// tsmlBoxBlur3 approximates a Gaussian with three separable box blurs of the given radius, clamping samples at the borders.
func tsmlBoxBlur3(src []float64, w, h, radius int) []float64 {
	cur := make([]float64, len(src))
	copy(cur, src)
	tmp := make([]float64, len(src))
	win := float64(2*radius + 1)
	for range 3 {
		for y := range h {
			row := y * w
			for x := range w {
				var sum float64
				for k := -radius; k <= radius; k++ {
					sum += cur[row+min(max(x+k, 0), w-1)]
				}
				tmp[row+x] = sum / win
			}
		}
		for x := range w {
			for y := range h {
				var sum float64
				for k := -radius; k <= radius; k++ {
					sum += tmp[min(max(y+k, 0), h-1)*w+x]
				}
				cur[y*w+x] = sum / win
			}
		}
	}
	return cur
}
