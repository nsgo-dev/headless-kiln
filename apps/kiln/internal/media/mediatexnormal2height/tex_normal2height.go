package mediatexnormal2height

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

const (
	tn2hDefaultIterations = 64
	tn2hMinIterations     = 1
	tn2hMaxIterations     = 1024
	tn2hDefaultScale      = 1.0
	tn2hMinZ              = 0.05
)

// TexNormal2HeightOptions configures TexNormal2Height and TexNormal2HeightFile.
type TexNormal2HeightOptions struct {
	Iterations int
	FlipY      bool
	Wrap       bool
	Normalize  bool
	Scale      float64
	Invert     bool
}

// DefaultTexNormal2HeightOptions returns the default multi-scale Poisson
// normal-to-height reconstruction options.
func DefaultTexNormal2HeightOptions() TexNormal2HeightOptions {
	return TexNormal2HeightOptions{
		Iterations: tn2hDefaultIterations,
		FlipY:      false,
		Wrap:       true,
		Normalize:  true,
		Scale:      tn2hDefaultScale,
		Invert:     false,
	}
}

// TexNormal2HeightReport summarizes a completed normal-to-height reconstruction.
type TexNormal2HeightReport struct {
	Input      string  `json:"input,omitempty"`
	Output     string  `json:"output,omitempty"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	Iterations int     `json:"iterations"`
	Levels     int     `json:"levels"`
	FlipY      bool    `json:"flipY"`
	Wrap       bool    `json:"wrap"`
	Normalize  bool    `json:"normalize"`
	Scale      float64 `json:"scale"`
	Invert     bool    `json:"invert"`
	MinHeight  float64 `json:"minHeight"`
	MaxHeight  float64 `json:"maxHeight"`
	MeanHeight float64 `json:"meanHeight"`
}

type tn2hLevel struct {
	w   int
	h   int
	rhs []float64
	u   []float64
}

// TexNormal2Height reconstructs a grayscale height/displacement map from a
// tangent-space normal map via multi-scale coarse-to-fine Poisson integration.
func TexNormal2Height(img image.Image, opts TexNormal2HeightOptions) (*image.NRGBA, TexNormal2HeightReport, error) {
	if img == nil {
		return nil, TexNormal2HeightReport{}, fmt.Errorf("media: input image is nil")
	}
	if err := tn2hValidateOptions(opts); err != nil {
		return nil, TexNormal2HeightReport{}, err
	}

	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexNormal2HeightReport{}, fmt.Errorf("media: input image is empty")
	}

	p, q := tn2hDecodeGradients(in, w, h, opts.FlipY)
	div := tn2hComputeDivergence(p, q, w, h, opts.Wrap)

	heightField, levels := tn2hSolvePoissonMultiscale(div, w, h, opts.Iterations, opts.Wrap)

	out, minH, maxH, meanH := tn2hEncodeHeight(heightField, w, h, opts)

	report := TexNormal2HeightReport{
		Width:      w,
		Height:     h,
		Iterations: opts.Iterations,
		Levels:     levels,
		FlipY:      opts.FlipY,
		Wrap:       opts.Wrap,
		Normalize:  opts.Normalize,
		Scale:      opts.Scale,
		Invert:     opts.Invert,
		MinHeight:  tn2hRound6(minH),
		MaxHeight:  tn2hRound6(maxH),
		MeanHeight: tn2hRound6(meanH),
	}
	return out, report, nil
}

// TexNormal2HeightFile reads a tangent-space normal map from inPath,
// reconstructs a grayscale heightmap with TexNormal2Height, and atomically
// writes the result to outPath.
func TexNormal2HeightFile(inPath, outPath string, opts TexNormal2HeightOptions) (TexNormal2HeightReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexNormal2HeightReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexNormal2HeightReport{}, fmt.Errorf("media: output path is empty")
	}
	if err := tn2hValidateOptions(opts); err != nil {
		return TexNormal2HeightReport{}, err
	}
	if err := tn2hCheckOutputExt(outPath); err != nil {
		return TexNormal2HeightReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexNormal2HeightReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexNormal2HeightReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	out, report, err := TexNormal2Height(src, opts)
	if err != nil {
		return TexNormal2HeightReport{}, err
	}

	if err := tn2hWriteImage(outPath, out); err != nil {
		return TexNormal2HeightReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tn2hValidateOptions(opts TexNormal2HeightOptions) error {
	if opts.Iterations < tn2hMinIterations || opts.Iterations > tn2hMaxIterations {
		return fmt.Errorf("media: iterations must be between %d and %d, got %d", tn2hMinIterations, tn2hMaxIterations, opts.Iterations)
	}
	if math.IsNaN(opts.Scale) || math.IsInf(opts.Scale, 0) || opts.Scale <= 0 {
		return fmt.Errorf("media: scale must be finite and greater than 0, got %v", opts.Scale)
	}
	return nil
}

// tn2hDecodeGradients decodes tangent-space RGB normals into target image-space
// height gradients (p = dH/dx, q = dH/dy) where x increases right and y increases
// down. Default input follows OpenGL (+X right, +Y up); flipY negates Y for
// DirectX (-Y) normal maps.
func tn2hDecodeGradients(in *image.NRGBA, w, h int, flipY bool) (p, q []float64) {
	n := w * h
	p = make([]float64, n)
	q = make([]float64, n)

	ySign := 1.0
	if flipY {
		ySign = -1.0
	}

	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			nx := tn2hDecodeChannel(in.Pix[po+0])
			ny := tn2hDecodeChannel(in.Pix[po+1]) * ySign
			nz := tn2hDecodeChannel(in.Pix[po+2])
			if nz < tn2hMinZ {
				nz = tn2hMinZ
			}
			// In OpenGL tangent space (+X right, +Y up), image Y points down:
			// dH/dx = -nx / nz, dH/dy_img = -(-ny) / nz = +ny / nz.
			p[row+x] = -nx / nz
			q[row+x] = ny / nz
		}
	}
	return p, q
}

func tn2hDecodeChannel(c uint8) float64 {
	v := (float64(c) - 128.0) / 127.0
	if v < -1.0 {
		return -1.0
	}
	if v > 1.0 {
		return 1.0
	}
	return v
}

// tn2hComputeDivergence computes div(p, q) = dp/dx + dq/dy using central
// differences. For non-wrapping grids, boundary pixels use flux-conserving
// one-sided differences so natural Neumann boundary conditions preserve global
// slopes and sum(div) == 0.
func tn2hComputeDivergence(p, q []float64, w, h int, wrap bool) []float64 {
	div := make([]float64, w*h)

	for y := range h {
		row := y * w
		for x := range w {
			var dpdx float64
			if w > 1 {
				if wrap {
					xm := (x - 1 + w) % w
					xp := (x + 1) % w
					dpdx = 0.5 * (p[row+xp] - p[row+xm])
				} else {
					switch x {
					case 0:
						dpdx = 0.5 * (p[row+0] + p[row+1])
					case w - 1:
						dpdx = -0.5 * (p[row+w-2] + p[row+w-1])
					default:
						dpdx = 0.5 * (p[row+x+1] - p[row+x-1])
					}
				}
			}

			var dqdy float64
			if h > 1 {
				if wrap {
					ym := ((y - 1 + h) % h) * w
					yp := ((y + 1) % h) * w
					dqdy = 0.5 * (q[yp+x] - q[ym+x])
				} else {
					switch y {
					case 0:
						dqdy = 0.5 * (q[0*w+x] + q[1*w+x])
					case h - 1:
						dqdy = -0.5 * (q[(h-2)*w+x] + q[(h-1)*w+x])
					default:
						dqdy = 0.5 * (q[(y+1)*w+x] - q[(y-1)*w+x])
					}
				}
			}

			div[row+x] = dpdx + dqdy
		}
	}

	tn2hZeroMean(div)
	return div
}

// tn2hSolvePoissonMultiscale solves laplacian(H) = div using a deterministic
// coarse-to-fine pyramid with Red-Black Gauss-Seidel relaxation at each level.
func tn2hSolvePoissonMultiscale(div []float64, w, h, iterations int, wrap bool) ([]float64, int) {
	pyramid := tn2hBuildPyramid(div, w, h)
	levels := len(pyramid)

	// Relax from coarsest level to finest level.
	for l := levels - 1; l >= 0; l-- {
		lvl := &pyramid[l]
		if l < levels-1 {
			coarse := &pyramid[l+1]
			tn2hProlongateBilinear(coarse.u, coarse.w, coarse.h, lvl.u, lvl.w, lvl.h, wrap)
		}
		tn2hRelaxRedBlackGS(lvl.u, lvl.rhs, lvl.w, lvl.h, iterations, wrap)
		tn2hZeroMean(lvl.u)
	}

	return pyramid[0].u, levels
}

func tn2hBuildPyramid(div []float64, w, h int) []tn2hLevel {
	rhs0 := make([]float64, len(div))
	copy(rhs0, div)

	levels := []tn2hLevel{
		{
			w:   w,
			h:   h,
			rhs: rhs0,
			u:   make([]float64, w*h),
		},
	}

	for {
		cur := &levels[len(levels)-1]
		if cur.w <= 2 && cur.h <= 2 {
			break
		}
		nw := max(1, (cur.w+1)/2)
		nh := max(1, (cur.h+1)/2)
		if nw == cur.w && nh == cur.h {
			break
		}
		nextRHS := tn2hRestrictRHS(cur.rhs, cur.w, cur.h, nw, nh)
		tn2hZeroMean(nextRHS)
		levels = append(levels, tn2hLevel{
			w:   nw,
			h:   nh,
			rhs: nextRHS,
			u:   make([]float64, nw*nh),
		})
	}

	return levels
}

// tn2hRestrictRHS downsamples rhs from (fw, fh) to (cw, ch) and scales by h^2
// (= 4 when halving) so the discrete unit-stencil Poisson equation holds on the
// coarser grid.
func tn2hRestrictRHS(src []float64, fw, fh, cw, ch int) []float64 {
	dst := make([]float64, cw*ch)
	sx := float64(fw) / float64(cw)
	sy := float64(fh) / float64(ch)
	// Scale factor for the discrete Laplacian RHS under grid coarsening.
	var scale float64
	switch {
	case fw > 1 && fh > 1:
		scale = 0.5 * (sx*sx + sy*sy)
	case fw > 1:
		scale = sx * sx
	default:
		scale = sy * sy
	}

	for cy := range ch {
		y0 := cy * 2
		y1 := min(y0+1, fh-1)
		cRow := cy * cw
		for cx := range cw {
			x0 := cx * 2
			x1 := min(x0+1, fw-1)
			sum := 0.0
			count := 0
			for fy := y0; fy <= y1; fy++ {
				fRow := fy * fw
				for fx := x0; fx <= x1; fx++ {
					sum += src[fRow+fx]
					count++
				}
			}
			dst[cRow+cx] = (sum / float64(count)) * scale
		}
	}
	return dst
}

// tn2hProlongateBilinear upsamples coarse solution src (cw, ch) into dst (fw, fh).
func tn2hProlongateBilinear(src []float64, cw, ch int, dst []float64, fw, fh int, wrap bool) {
	rx := float64(cw) / float64(fw)
	ry := float64(ch) / float64(fh)

	for fy := range fh {
		sy := (float64(fy)+0.5)*ry - 0.5
		iy0 := int(math.Floor(sy))
		ty := sy - float64(iy0)
		cy0 := tn2hCoord(iy0, ch, wrap) * cw
		cy1 := tn2hCoord(iy0+1, ch, wrap) * cw
		fRow := fy * fw

		for fx := range fw {
			sx := (float64(fx)+0.5)*rx - 0.5
			ix0 := int(math.Floor(sx))
			tx := sx - float64(ix0)
			cx0 := tn2hCoord(ix0, cw, wrap)
			cx1 := tn2hCoord(ix0+1, cw, wrap)

			v00 := src[cy0+cx0]
			v10 := src[cy0+cx1]
			v01 := src[cy1+cx0]
			v11 := src[cy1+cx1]

			a := v00 + (v10-v00)*tx
			b := v01 + (v11-v01)*tx
			dst[fRow+fx] = a + (b-a)*ty
		}
	}
}

// tn2hRelaxRedBlackGS performs deterministic Red-Black Gauss-Seidel sweeps for
// laplacian(u) = rhs.
func tn2hRelaxRedBlackGS(u, rhs []float64, w, h, iterations int, wrap bool) {
	if w*h <= 1 {
		return
	}
	for range iterations {
		for parity := range 2 {
			for y := range h {
				row := y * w
				startX := (y + parity) & 1
				if wrap {
					ym := ((y - 1 + h) % h) * w
					yp := ((y + 1) % h) * w
					for x := startX; x < w; x += 2 {
						xm := (x - 1 + w) % w
						xp := (x + 1) % w
						sum := u[row+xm] + u[row+xp] + u[ym+x] + u[yp+x]
						u[row+x] = 0.25 * (sum - rhs[row+x])
					}
				} else {
					for x := startX; x < w; x += 2 {
						sum := 0.0
						deg := 0.0
						if x > 0 {
							sum += u[row+x-1]
							deg++
						}
						if x+1 < w {
							sum += u[row+x+1]
							deg++
						}
						if y > 0 {
							sum += u[(y-1)*w+x]
							deg++
						}
						if y+1 < h {
							sum += u[(y+1)*w+x]
							deg++
						}
						if deg > 0 {
							u[row+x] = (sum - rhs[row+x]) / deg
						}
					}
				}
			}
		}
	}
}

func tn2hEncodeHeight(u []float64, w, h int, opts TexNormal2HeightOptions) (*image.NRGBA, float64, float64, float64) {
	n := w * h
	rawMin := u[0]
	rawMax := u[0]
	for i := 1; i < n; i++ {
		if u[i] < rawMin {
			rawMin = u[i]
		}
		if u[i] > rawMax {
			rawMax = u[i]
		}
	}
	span := rawMax - rawMin

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	minH := 1.0
	maxH := 0.0
	sumH := 0.0

	for y := range h {
		row := y * w
		dRow := y * out.Stride
		for x := range w {
			var v float64
			if opts.Normalize {
				if span <= 1e-12 {
					v = 0.5
				} else {
					v = (u[row+x] - rawMin) / span
					if opts.Scale != 1.0 {
						v = mediatexpack.Clamp01(0.5 + (v-0.5)*opts.Scale)
					}
				}
			} else {
				v = mediatexpack.Clamp01(0.5 + u[row+x]*opts.Scale)
			}
			if opts.Invert {
				v = 1.0 - v
			}

			g := tn2hToU8(v)
			dOff := dRow + x*4
			out.Pix[dOff+0] = g
			out.Pix[dOff+1] = g
			out.Pix[dOff+2] = g
			out.Pix[dOff+3] = 255

			q := float64(g) / 255.0
			sumH += q
			if q < minH {
				minH = q
			}
			if q > maxH {
				maxH = q
			}
		}
	}

	return out, minH, maxH, sumH / float64(n)
}

func tn2hZeroMean(a []float64) {
	if len(a) == 0 {
		return
	}
	sum := 0.0
	for _, v := range a {
		sum += v
	}
	mean := sum / float64(len(a))
	for i := range a {
		a[i] -= mean
	}
}

func tn2hCoord(i, n int, wrap bool) int {
	if wrap {
		r := i % n
		if r < 0 {
			r += n
		}
		return r
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func tn2hCheckOutputExt(path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg":
		return nil
	default:
		return diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}
}

func tn2hWriteImage(path string, img *image.NRGBA) error {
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

func tn2hToU8(v float64) uint8 {
	return uint8(math.Round(mediatexpack.Clamp01(v) * 255.0))
}

func tn2hRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
