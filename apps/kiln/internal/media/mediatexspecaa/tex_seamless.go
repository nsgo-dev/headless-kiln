package mediatexspecaa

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

const (
	tsmlsDefaultMode      = "blend"
	tsmlsDefaultFeather   = 0.25
	tsmlsDefaultSharpness = 1.0
	tsmlsDefaultHighPass  = 0.0
	tsmlsMaxFeather       = 0.5
)

// TexSeamlessOptions configures TexSeamless and TexSeamlessFile.
// Zero values for Mode, Feather, and Sharpness use the defaults ("blend", 0.25, 1.0).
type TexSeamlessOptions struct {
	Mode       string
	Feather    float64
	Sharpness  float64
	HighPass   float64
	DoubleSize bool
}

// DefaultTexSeamlessOptions returns seamless texture synthesis options with defaults populated.
func DefaultTexSeamlessOptions() TexSeamlessOptions {
	return TexSeamlessOptions{
		Mode:       tsmlsDefaultMode,
		Feather:    tsmlsDefaultFeather,
		Sharpness:  tsmlsDefaultSharpness,
		HighPass:   tsmlsDefaultHighPass,
		DoubleSize: false,
	}
}

// TexSeamlessReport summarizes a completed seamless texture synthesis pass.
type TexSeamlessReport struct {
	Input           string  `json:"input,omitempty"`
	Output          string  `json:"output,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Mode            string  `json:"mode"`
	Feather         float64 `json:"feather"`
	Sharpness       float64 `json:"sharpness"`
	HighPass        float64 `json:"highPass"`
	DoubleSize      bool    `json:"doubleSize"`
	SeamErrorBefore float64 `json:"seamErrorBefore"`
	SeamErrorAfter  float64 `json:"seamErrorAfter"`
}

type tsmlsResolved struct {
	mode       string
	feather    float64
	sharpness  float64
	highPass   float64
	doubleSize bool
}

type tsmlsBuf struct {
	w, h int
	r    []float64
	g    []float64
	b    []float64
	a    []float64
}

// TexSeamless converts src into a seamlessly tileable texture using half-offset
// cross-blend, mirror symmetry, or border feather synthesis, with optional
// low-frequency lighting equalization.
func TexSeamless(src image.Image, opts TexSeamlessOptions) (*image.NRGBA, TexSeamlessReport, error) {
	if src == nil {
		return nil, TexSeamlessReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexSeamlessReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tsmlsResolveOptions(opts)
	if err != nil {
		return nil, TexSeamlessReport{}, err
	}

	seamBefore := tsmlsSeamError(in)

	work := tsmlsFromNRGBA(in)
	if cfg.highPass > 0 {
		work = tsmlsApplyHighPass(work, cfg.highPass)
	}

	var outBuf tsmlsBuf
	switch cfg.mode {
	case "blend":
		outBuf = tsmlsModeBlend(work, cfg.feather, cfg.sharpness)
	case "mirror":
		outBuf = tsmlsModeMirror(work, cfg.doubleSize)
	case "edge":
		outBuf = tsmlsModeEdge(work, cfg.feather, cfg.sharpness)
	default:
		return nil, TexSeamlessReport{}, fmt.Errorf("media: unsupported mode %q", cfg.mode)
	}

	out := tsmlsToNRGBA(outBuf)
	seamAfter := tsmlsSeamError(out)

	report := TexSeamlessReport{
		Width:           outBuf.w,
		Height:          outBuf.h,
		Mode:            cfg.mode,
		Feather:         cfg.feather,
		Sharpness:       cfg.sharpness,
		HighPass:        cfg.highPass,
		DoubleSize:      cfg.doubleSize,
		SeamErrorBefore: tsmlsRound6(seamBefore),
		SeamErrorAfter:  tsmlsRound6(seamAfter),
	}
	return out, report, nil
}

// TexSeamlessFile reads an image from inPath, synthesizes a seamlessly tileable
// texture, and writes the deterministic 8-bit RGBA PNG to outPath.
func TexSeamlessFile(inPath, outPath string, opts TexSeamlessOptions) (TexSeamlessReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexSeamlessReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexSeamlessReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tsmlsResolveOptions(opts); err != nil {
		return TexSeamlessReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexSeamlessReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexSeamlessReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexSeamlessReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexSeamless(src, opts)
	if err != nil {
		return TexSeamlessReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexSeamlessReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexSeamlessReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tsmlsResolveOptions(opts TexSeamlessOptions) (tsmlsResolved, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = tsmlsDefaultMode
	}
	switch mode {
	case "blend", "mirror", "edge":
	default:
		return tsmlsResolved{}, fmt.Errorf("media: mode must be blend, mirror or edge, got %q", opts.Mode)
	}

	feather := opts.Feather
	if feather == 0 {
		feather = tsmlsDefaultFeather
	}
	if math.IsNaN(feather) || math.IsInf(feather, 0) || feather <= 0 || feather > tsmlsMaxFeather {
		return tsmlsResolved{}, fmt.Errorf("media: feather must be in (0, 0.5], got %v", opts.Feather)
	}

	sharpness := opts.Sharpness
	if sharpness == 0 {
		sharpness = tsmlsDefaultSharpness
	}
	if math.IsNaN(sharpness) || math.IsInf(sharpness, 0) || sharpness <= 0 {
		return tsmlsResolved{}, fmt.Errorf("media: sharpness must be > 0, got %v", opts.Sharpness)
	}

	highPass := opts.HighPass
	if math.IsNaN(highPass) || math.IsInf(highPass, 0) || highPass < 0 {
		return tsmlsResolved{}, fmt.Errorf("media: high-pass must be >= 0, got %v", opts.HighPass)
	}

	return tsmlsResolved{
		mode:       mode,
		feather:    feather,
		sharpness:  sharpness,
		highPass:   highPass,
		doubleSize: opts.DoubleSize,
	}, nil
}

func tsmlsNewBuf(w, h int) tsmlsBuf {
	n := w * h
	return tsmlsBuf{
		w: w,
		h: h,
		r: make([]float64, n),
		g: make([]float64, n),
		b: make([]float64, n),
		a: make([]float64, n),
	}
}

func tsmlsFromNRGBA(in *image.NRGBA) tsmlsBuf {
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	buf := tsmlsNewBuf(w, h)
	for y := range h {
		sRow := y * in.Stride
		dRow := y * w
		for x := range w {
			sOff := sRow + x*4
			idx := dRow + x
			buf.r[idx] = float64(in.Pix[sOff+0]) / 255.0
			buf.g[idx] = float64(in.Pix[sOff+1]) / 255.0
			buf.b[idx] = float64(in.Pix[sOff+2]) / 255.0
			buf.a[idx] = float64(in.Pix[sOff+3]) / 255.0
		}
	}
	return buf
}

func tsmlsToNRGBA(buf tsmlsBuf) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, buf.w, buf.h))
	for y := range buf.h {
		dRow := y * out.Stride
		sRow := y * buf.w
		for x := range buf.w {
			idx := sRow + x
			dOff := dRow + x*4
			out.Pix[dOff+0] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(buf.r[idx]))
			out.Pix[dOff+1] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(buf.g[idx]))
			out.Pix[dOff+2] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(buf.b[idx]))
			out.Pix[dOff+3] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(buf.a[idx]))
		}
	}
	return out
}

// tsmlsSeamError computes the mean absolute RGB difference in [0, 1] across
// opposite horizontal (x=0 vs x=W-1) and vertical (y=0 vs y=H-1) edges.
func tsmlsSeamError(img *image.NRGBA) float64 {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return 0
	}
	var sum float64
	for y := range h {
		row := y * img.Stride
		lOff := row
		rOff := row + (w-1)*4
		dr := math.Abs(float64(img.Pix[lOff+0])-float64(img.Pix[rOff+0])) / 255.0
		dg := math.Abs(float64(img.Pix[lOff+1])-float64(img.Pix[rOff+1])) / 255.0
		db := math.Abs(float64(img.Pix[lOff+2])-float64(img.Pix[rOff+2])) / 255.0
		sum += (dr + dg + db) / 3.0
	}
	topRow := 0
	botRow := (h - 1) * img.Stride
	for x := range w {
		tOff := topRow + x*4
		bOff := botRow + x*4
		dr := math.Abs(float64(img.Pix[tOff+0])-float64(img.Pix[bOff+0])) / 255.0
		dg := math.Abs(float64(img.Pix[tOff+1])-float64(img.Pix[bOff+1])) / 255.0
		db := math.Abs(float64(img.Pix[tOff+2])-float64(img.Pix[bOff+2])) / 255.0
		sum += (dr + dg + db) / 3.0
	}
	return sum / float64(w+h)
}

// tsmlsApplyHighPass equalizes low-frequency illumination gradients by subtracting
// a large-radius 3-pass separable box blur and restoring each RGB channel's
// global mean. Values in (0, 1] act as blend strength with an automatic radius;
// values > 1 specify the blur radius in pixels at full strength.
func tsmlsApplyHighPass(src tsmlsBuf, highPass float64) tsmlsBuf {
	w, h := src.w, src.h
	minDim := w
	if h < minDim {
		minDim = h
	}
	var strength float64
	var radius int
	if highPass <= 1.0 {
		strength = highPass
		radius = minDim / 4
		if radius < 2 {
			radius = 2
		}
	} else {
		strength = 1.0
		radius = int(math.Round(highPass))
		if radius < 1 {
			radius = 1
		}
		maxDim := w
		if h > maxDim {
			maxDim = h
		}
		if radius > maxDim {
			radius = maxDim
		}
	}

	blurR := tsmlsBoxBlur3(src.r, w, h, radius)
	blurG := tsmlsBoxBlur3(src.g, w, h, radius)
	blurB := tsmlsBoxBlur3(src.b, w, h, radius)

	meanR := tsmlsMean(src.r)
	meanG := tsmlsMean(src.g)
	meanB := tsmlsMean(src.b)

	out := tsmlsNewBuf(w, h)
	copy(out.a, src.a)
	for i := range src.r {
		out.r[i] = mediatexpack.Clamp01(src.r[i] + strength*(meanR-blurR[i]))
		out.g[i] = mediatexpack.Clamp01(src.g[i] + strength*(meanG-blurG[i]))
		out.b[i] = mediatexpack.Clamp01(src.b[i] + strength*(meanB-blurB[i]))
	}
	return out
}

func tsmlsMean(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	var sum float64
	for _, v := range vals {
		sum += v
	}
	return sum / float64(len(vals))
}

func tsmlsBoxBlur3(src []float64, w, h, radius int) []float64 {
	cur := make([]float64, len(src))
	copy(cur, src)
	tmp := make([]float64, len(src))
	prefH := make([]float64, w+1)
	prefV := make([]float64, h+1)
	win := float64(2*radius + 1)

	for range 3 {
		// Horizontal pass.
		for y := range h {
			row := y * w
			prefH[0] = 0
			for x := range w {
				prefH[x+1] = prefH[x] + cur[row+x]
			}
			first := cur[row]
			last := cur[row+w-1]
			for x := range w {
				lo := x - radius
				hi := x + radius
				clampedLo := lo
				if clampedLo < 0 {
					clampedLo = 0
				}
				clampedHi := hi
				if clampedHi >= w {
					clampedHi = w - 1
				}
				sum := prefH[clampedHi+1] - prefH[clampedLo]
				if lo < 0 {
					sum += float64(-lo) * first
				}
				if hi >= w {
					sum += float64(hi-(w-1)) * last
				}
				tmp[row+x] = sum / win
			}
		}
		// Vertical pass.
		for x := range w {
			prefV[0] = 0
			for y := range h {
				prefV[y+1] = prefV[y] + tmp[y*w+x]
			}
			first := tmp[x]
			last := tmp[(h-1)*w+x]
			for y := range h {
				lo := y - radius
				hi := y + radius
				clampedLo := lo
				if clampedLo < 0 {
					clampedLo = 0
				}
				clampedHi := hi
				if clampedHi >= h {
					clampedHi = h - 1
				}
				sum := prefV[clampedHi+1] - prefV[clampedLo]
				if lo < 0 {
					sum += float64(-lo) * first
				}
				if hi >= h {
					sum += float64(hi-(h-1)) * last
				}
				cur[y*w+x] = sum / win
			}
		}
	}
	return cur
}

// tsmlsModeBlend blends src with its (W/2, H/2) wrapped copy using a smooth
// cosine mask controlled by feather and sharpness so outer edges come from the
// continuous interior of the half-shifted copy.
func tsmlsModeBlend(src tsmlsBuf, feather, sharpness float64) tsmlsBuf {
	w, h := src.w, src.h
	out := tsmlsNewBuf(w, h)
	halfW := w / 2
	halfH := h / 2

	wx := make([]float64, w)
	for x := range w {
		var u float64
		if w > 1 {
			u = float64(x) / float64(w-1)
		} else {
			u = 0.5
		}
		dx := math.Min(u, 1.0-u)
		wx[x] = tsmlsShape(tsmlsCosRamp(dx, feather), sharpness)
	}

	wy := make([]float64, h)
	for y := range h {
		var v float64
		if h > 1 {
			v = float64(y) / float64(h-1)
		} else {
			v = 0.5
		}
		dy := math.Min(v, 1.0-v)
		wy[y] = tsmlsShape(tsmlsCosRamp(dy, feather), sharpness)
	}

	for y := range h {
		sy := (y + halfH) % h
		row := y * w
		sRow := sy * w
		mY := wy[y]
		for x := range w {
			sx := (x + halfW) % w
			m := wx[x] * mY
			invM := 1.0 - m
			idx := row + x
			sIdx := sRow + sx
			out.r[idx] = m*src.r[idx] + invM*src.r[sIdx]
			out.g[idx] = m*src.g[idx] + invM*src.g[sIdx]
			out.b[idx] = m*src.b[idx] + invM*src.b[sIdx]
			out.a[idx] = m*src.a[idx] + invM*src.a[sIdx]
		}
	}
	return out
}

// tsmlsModeMirror produces a mirror-symmetric tileable texture: a 2W x 2H
// 4-quadrant mirror when doubleSize is true, or a W x H smooth mirrored UV fold
// when doubleSize is false.
func tsmlsModeMirror(src tsmlsBuf, doubleSize bool) tsmlsBuf {
	w, h := src.w, src.h
	if doubleSize {
		outW, outH := w*2, h*2
		out := tsmlsNewBuf(outW, outH)
		for y := range outH {
			sy := y
			if sy >= h {
				sy = outH - 1 - y
			}
			dRow := y * outW
			sRow := sy * w
			for x := range outW {
				sx := x
				if sx >= w {
					sx = outW - 1 - x
				}
				dIdx := dRow + x
				sIdx := sRow + sx
				out.r[dIdx] = src.r[sIdx]
				out.g[dIdx] = src.g[sIdx]
				out.b[dIdx] = src.b[sIdx]
				out.a[dIdx] = src.a[sIdx]
			}
		}
		return out
	}

	out := tsmlsNewBuf(w, h)
	for y := range h {
		var v float64
		if h > 1 {
			v = float64(y) / float64(h-1)
		}
		vFold := 1.0 - math.Abs(2.0*v-1.0)
		fy := vFold * float64(h-1)
		dRow := y * w
		for x := range w {
			var u float64
			if w > 1 {
				u = float64(x) / float64(w-1)
			}
			uFold := 1.0 - math.Abs(2.0*u-1.0)
			fx := uFold * float64(w-1)
			r, g, b, a := tsmlsSampleBilinear(src, fx, fy)
			dIdx := dRow + x
			out.r[dIdx] = r
			out.g[dIdx] = g
			out.b[dIdx] = b
			out.a[dIdx] = a
		}
	}
	return out
}

// tsmlsModeEdge feathers a border strip of width Feather*min(W,H) along opposite
// horizontal and vertical edges with cosine weights while leaving the central
// region untouched.
func tsmlsModeEdge(src tsmlsBuf, feather, sharpness float64) tsmlsBuf {
	w, h := src.w, src.h
	minDim := w
	if h < minDim {
		minDim = h
	}
	band := int(math.Round(feather * float64(minDim)))
	if band < 1 {
		band = 1
	}

	bx := band
	if bx > w/2 {
		bx = w / 2
	}
	by := band
	if by > h/2 {
		by = h / 2
	}

	// Horizontal edge-feather pass.
	horiz := tsmlsNewBuf(w, h)
	copy(horiz.r, src.r)
	copy(horiz.g, src.g)
	copy(horiz.b, src.b)
	copy(horiz.a, src.a)
	if bx > 0 {
		weights := make([]float64, bx)
		for d := range bx {
			t := float64(d) / float64(bx)
			c := 0.5 - 0.5*math.Cos(math.Pi*t)
			s := tsmlsShape(c, sharpness)
			weights[d] = 0.5 * (1.0 - s)
		}
		for y := range h {
			row := y * w
			for d := range bx {
				alpha := weights[d]
				inv := 1.0 - alpha
				li := row + d
				ri := row + (w - 1 - d)
				horiz.r[li] = inv*src.r[li] + alpha*src.r[ri]
				horiz.g[li] = inv*src.g[li] + alpha*src.g[ri]
				horiz.b[li] = inv*src.b[li] + alpha*src.b[ri]
				horiz.a[li] = inv*src.a[li] + alpha*src.a[ri]

				horiz.r[ri] = inv*src.r[ri] + alpha*src.r[li]
				horiz.g[ri] = inv*src.g[ri] + alpha*src.g[li]
				horiz.b[ri] = inv*src.b[ri] + alpha*src.b[li]
				horiz.a[ri] = inv*src.a[ri] + alpha*src.a[li]
			}
		}
	}

	// Vertical edge-feather pass.
	out := tsmlsNewBuf(w, h)
	copy(out.r, horiz.r)
	copy(out.g, horiz.g)
	copy(out.b, horiz.b)
	copy(out.a, horiz.a)
	if by > 0 {
		weights := make([]float64, by)
		for d := range by {
			t := float64(d) / float64(by)
			c := 0.5 - 0.5*math.Cos(math.Pi*t)
			s := tsmlsShape(c, sharpness)
			weights[d] = 0.5 * (1.0 - s)
		}
		for d := range by {
			alpha := weights[d]
			inv := 1.0 - alpha
			tRow := d * w
			bRow := (h - 1 - d) * w
			for x := range w {
				ti := tRow + x
				bi := bRow + x
				out.r[ti] = inv*horiz.r[ti] + alpha*horiz.r[bi]
				out.g[ti] = inv*horiz.g[ti] + alpha*horiz.g[bi]
				out.b[ti] = inv*horiz.b[ti] + alpha*horiz.b[bi]
				out.a[ti] = inv*horiz.a[ti] + alpha*horiz.a[bi]

				out.r[bi] = inv*horiz.r[bi] + alpha*horiz.r[ti]
				out.g[bi] = inv*horiz.g[bi] + alpha*horiz.g[ti]
				out.b[bi] = inv*horiz.b[bi] + alpha*horiz.b[ti]
				out.a[bi] = inv*horiz.a[bi] + alpha*horiz.a[ti]
			}
		}
	}
	return out
}

func tsmlsSampleBilinear(buf tsmlsBuf, fx, fy float64) (r, g, b, a float64) {
	w, h := buf.w, buf.h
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

	i00 := y0*w + x0
	i10 := y0*w + x1
	i01 := y1*w + x0
	i11 := y1*w + x1

	w00 := (1.0 - tx) * (1.0 - ty)
	w10 := tx * (1.0 - ty)
	w01 := (1.0 - tx) * ty
	w11 := tx * ty

	r = w00*buf.r[i00] + w10*buf.r[i10] + w01*buf.r[i01] + w11*buf.r[i11]
	g = w00*buf.g[i00] + w10*buf.g[i10] + w01*buf.g[i01] + w11*buf.g[i11]
	b = w00*buf.b[i00] + w10*buf.b[i10] + w01*buf.b[i01] + w11*buf.b[i11]
	a = w00*buf.a[i00] + w10*buf.a[i10] + w01*buf.a[i01] + w11*buf.a[i11]
	return r, g, b, a
}

func tsmlsCosRamp(dist, feather float64) float64 {
	if dist <= 0 {
		return 0
	}
	if dist >= feather {
		return 1
	}
	t := dist / feather
	return 0.5 - 0.5*math.Cos(math.Pi*t)
}

func tsmlsShape(m, sharpness float64) float64 {
	m = mediatexpack.Clamp01(m)
	if sharpness == 1.0 {
		return m
	}
	if m <= 0.5 {
		return 0.5 * math.Pow(2.0*m, sharpness)
	}
	return 1.0 - 0.5*math.Pow(2.0*(1.0-m), sharpness)
}

func tsmlsRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
