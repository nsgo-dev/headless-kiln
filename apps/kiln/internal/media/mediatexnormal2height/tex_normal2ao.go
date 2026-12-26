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
	tn2aoDefaultRadius     = 16
	tn2aoMinRadius         = 1
	tn2aoMaxRadius         = 64
	tn2aoDefaultDirections = 16
	tn2aoMinDirections     = 4
	tn2aoMaxDirections     = 64
	tn2aoDefaultStrength   = 1.2
	tn2aoDefaultPower      = 1.0
	tn2aoDefaultBias       = 0.05
	tn2aoMaxBias           = 0.5
	tn2aoMinZ              = 0.05
)

// TexNormal2AOOptions configures TexNormal2AO and TexNormal2AOFile.
type TexNormal2AOOptions struct {
	Radius     int
	Directions int
	Strength   float64
	Power      float64
	Bias       float64
	FlipY      bool
	Wrap       bool
}

// DefaultTexNormal2AOOptions returns the default horizon-based normal-to-AO
// baking options.
func DefaultTexNormal2AOOptions() TexNormal2AOOptions {
	return TexNormal2AOOptions{
		Radius:     tn2aoDefaultRadius,
		Directions: tn2aoDefaultDirections,
		Strength:   tn2aoDefaultStrength,
		Power:      tn2aoDefaultPower,
		Bias:       tn2aoDefaultBias,
		FlipY:      false,
		Wrap:       true,
	}
}

// TexNormal2AOReport summarizes a completed normal-map to ambient occlusion bake.
type TexNormal2AOReport struct {
	Input      string  `json:"input,omitempty"`
	Output     string  `json:"output,omitempty"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	Radius     int     `json:"radius"`
	Directions int     `json:"directions"`
	Strength   float64 `json:"strength"`
	Power      float64 `json:"power"`
	Bias       float64 `json:"bias"`
	FlipY      bool    `json:"flipY"`
	Wrap       bool    `json:"wrap"`
	MinAO      float64 `json:"minAO"`
	MaxAO      float64 `json:"maxAO"`
	MeanAO     float64 `json:"meanAO"`
}

type tn2aoRayStep struct {
	ox    float64
	oy    float64
	dist  float64
	atten float64
}

type tn2aoRay struct {
	dx    float64
	dy    float64
	steps []tn2aoRayStep
}

// TexNormal2AO bakes a multi-directional horizon ambient occlusion map directly
// from a tangent-space normal map by integrating local directional slopes along
// evenly spaced radial rays.
func TexNormal2AO(img image.Image, opts TexNormal2AOOptions) (*image.NRGBA, TexNormal2AOReport, error) {
	if img == nil {
		return nil, TexNormal2AOReport{}, fmt.Errorf("media: input image is nil")
	}
	if err := tn2aoValidateOptions(opts); err != nil {
		return nil, TexNormal2AOReport{}, err
	}

	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexNormal2AOReport{}, fmt.Errorf("media: input image is empty")
	}

	p, q := tn2aoDecodeSlopes(in, w, h, opts.FlipY)
	rays := tn2aoBuildRays(opts.Directions, opts.Radius)

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	invDirs := 1.0 / float64(opts.Directions)
	invBiasSpan := 1.0 / (1.0 - opts.Bias)

	sumAO := 0.0
	minAO := 1.0
	maxAO := 0.0

	for y := range h {
		dRow := y * out.Stride
		row := y * w
		fy := float64(y)
		for x := range w {
			fx := float64(x)
			p0 := p[row+x]
			q0 := q[row+x]

			occSum := 0.0
			for i := range rays {
				ray := &rays[i]
				prevSlope := p0*ray.dx + q0*ray.dy
				dh := 0.0
				maxOcc := 0.0

				for _, st := range ray.steps {
					ps, qs := tn2aoSampleSlope(p, q, w, h, fx+st.ox, fy+st.oy, opts.Wrap)
					curSlope := ps*ray.dx + qs*ray.dy
					dh += 0.5 * (prevSlope + curSlope)
					prevSlope = curSlope

					if dh > 0 {
						sinH := dh / math.Hypot(dh, st.dist)
						if sinH > opts.Bias {
							occ := ((sinH - opts.Bias) * invBiasSpan) * st.atten
							if occ > maxOcc {
								maxOcc = occ
							}
						}
					}
				}
				occSum += maxOcc
			}

			avgOcc := occSum * invDirs
			ao := mediatexpack.Clamp01(1.0 - opts.Strength*avgOcc)
			if opts.Power != 1.0 {
				ao = math.Pow(ao, opts.Power)
			}

			u := tn2aoToU8(ao)
			off := dRow + x*4
			out.Pix[off+0] = u
			out.Pix[off+1] = u
			out.Pix[off+2] = u
			out.Pix[off+3] = 255

			v := float64(u) / 255.0
			sumAO += v
			if v < minAO {
				minAO = v
			}
			if v > maxAO {
				maxAO = v
			}
		}
	}

	report := TexNormal2AOReport{
		Width:      w,
		Height:     h,
		Radius:     opts.Radius,
		Directions: opts.Directions,
		Strength:   opts.Strength,
		Power:      opts.Power,
		Bias:       opts.Bias,
		FlipY:      opts.FlipY,
		Wrap:       opts.Wrap,
		MinAO:      tn2aoRound6(minAO),
		MaxAO:      tn2aoRound6(maxAO),
		MeanAO:     tn2aoRound6(sumAO / float64(w*h)),
	}
	return out, report, nil
}

// TexNormal2AOFile reads a tangent-space normal map from inPath, bakes an
// ambient occlusion map with TexNormal2AO, and atomically writes the opaque
// grayscale RGBA result to outPath.
func TexNormal2AOFile(inPath, outPath string, opts TexNormal2AOOptions) (TexNormal2AOReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexNormal2AOReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexNormal2AOReport{}, fmt.Errorf("media: output path is empty")
	}
	if err := tn2aoValidateOptions(opts); err != nil {
		return TexNormal2AOReport{}, err
	}
	if err := tn2aoCheckOutputExt(outPath); err != nil {
		return TexNormal2AOReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexNormal2AOReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexNormal2AOReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	out, report, err := TexNormal2AO(src, opts)
	if err != nil {
		return TexNormal2AOReport{}, err
	}

	if err := tn2aoWriteImage(outPath, out); err != nil {
		return TexNormal2AOReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tn2aoValidateOptions(opts TexNormal2AOOptions) error {
	if opts.Radius < tn2aoMinRadius || opts.Radius > tn2aoMaxRadius {
		return fmt.Errorf("media: radius must be between %d and %d, got %d", tn2aoMinRadius, tn2aoMaxRadius, opts.Radius)
	}
	if opts.Directions < tn2aoMinDirections || opts.Directions > tn2aoMaxDirections {
		return fmt.Errorf("media: directions must be between %d and %d, got %d", tn2aoMinDirections, tn2aoMaxDirections, opts.Directions)
	}
	if math.IsNaN(opts.Strength) || math.IsInf(opts.Strength, 0) || opts.Strength <= 0 {
		return fmt.Errorf("media: strength must be finite and greater than 0, got %v", opts.Strength)
	}
	if math.IsNaN(opts.Power) || math.IsInf(opts.Power, 0) || opts.Power <= 0 {
		return fmt.Errorf("media: power must be finite and greater than 0, got %v", opts.Power)
	}
	if math.IsNaN(opts.Bias) || math.IsInf(opts.Bias, 0) || opts.Bias < 0 || opts.Bias > tn2aoMaxBias {
		return fmt.Errorf("media: bias must be between 0 and %g, got %v", tn2aoMaxBias, opts.Bias)
	}
	return nil
}

// tn2aoDecodeSlopes decodes tangent-space RGB normals into image-space height
// slopes (p = dH/dx, q = dH/dy) where x increases right and y increases down.
// Default input follows OpenGL (+X right, +Y up); flipY negates Y for DirectX
// (-Y) normal maps.
func tn2aoDecodeSlopes(in *image.NRGBA, w, h int, flipY bool) (p, q []float64) {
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
			nx := tn2aoDecodeChannel(in.Pix[po+0])
			ny := tn2aoDecodeChannel(in.Pix[po+1]) * ySign
			nz := tn2aoDecodeChannel(in.Pix[po+2])
			if nz < tn2aoMinZ {
				nz = tn2aoMinZ
			}
			// In OpenGL tangent space (+X right, +Y up), image Y points down:
			// dH/dx = -nx / nz, dH/dy_img = +ny / nz.
			p[row+x] = -nx / nz
			q[row+x] = ny / nz
		}
	}
	return p, q
}

func tn2aoDecodeChannel(c uint8) float64 {
	v := (float64(c) - 128.0) / 127.0
	if v < -1.0 {
		return -1.0
	}
	if v > 1.0 {
		return 1.0
	}
	return v
}

func tn2aoBuildRays(directions, radius int) []tn2aoRay {
	rays := make([]tn2aoRay, directions)
	invR := 1.0 / float64(radius+1)
	for d := range directions {
		theta := 2.0 * math.Pi * float64(d) / float64(directions)
		dx := math.Cos(theta)
		dy := math.Sin(theta)
		steps := make([]tn2aoRayStep, radius)
		for s := range radius {
			dist := float64(s + 1)
			t := dist * invR
			steps[s] = tn2aoRayStep{
				ox:    dx * dist,
				oy:    dy * dist,
				dist:  dist,
				atten: 1.0 - t*t,
			}
		}
		rays[d] = tn2aoRay{
			dx:    dx,
			dy:    dy,
			steps: steps,
		}
	}
	return rays
}

func tn2aoSampleSlope(p, q []float64, w, h int, fx, fy float64, wrap bool) (float64, float64) {
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tn2aoCoord(x0, w, wrap)
	ix1 := tn2aoCoord(x0+1, w, wrap)
	iy0 := tn2aoCoord(y0, h, wrap) * w
	iy1 := tn2aoCoord(y0+1, h, wrap) * w

	i00 := iy0 + ix0
	i10 := iy0 + ix1
	i01 := iy1 + ix0
	i11 := iy1 + ix1

	pa := p[i00] + (p[i10]-p[i00])*tx
	pb := p[i01] + (p[i11]-p[i01])*tx
	ps := pa + (pb-pa)*ty

	qa := q[i00] + (q[i10]-q[i00])*tx
	qb := q[i01] + (q[i11]-q[i01])*tx
	qs := qa + (qb-qa)*ty
	return ps, qs
}

func tn2aoCoord(i, n int, wrap bool) int {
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

func tn2aoCheckOutputExt(path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg":
		return nil
	default:
		return diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}
}

func tn2aoWriteImage(path string, img *image.NRGBA) error {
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

func tn2aoToU8(v float64) uint8 {
	return uint8(math.Round(mediatexpack.Clamp01(v) * 255.0))
}

func tn2aoRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
