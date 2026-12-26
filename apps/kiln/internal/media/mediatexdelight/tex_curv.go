package mediatexdelight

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasprite"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported input and output modes for BakeTexCurv.
const (
	TexCurvInputHeight = "height"
	TexCurvInputNormal = "normal"

	TexCurvModeSigned  = "signed"
	TexCurvModeConvex  = "convex"
	TexCurvModeConcave = "concave"
)

// TexCurvOptions configures BakeTexCurv and BakeTexCurvFile.
// Use DefaultTexCurvOptions when overriding non-zero defaults to false (such as
// Tileable: false); a bare zero-value TexCurvOptions{} applies all defaults
// (InputMode="height", OutputMode="signed", Radius=2, Strength=4.0,
// Contrast=1.0, DirectX=false, Tileable=true).
type TexCurvOptions struct {
	InputMode   string
	OutputMode  string
	Radius      int
	RadiusSet   bool
	Strength    float64
	StrengthSet bool
	Contrast    float64
	ContrastSet bool
	DirectX     bool
	Tileable    bool
	TileableSet bool
	// MultiScale averages the curvature of every dyadic sampling scale 1, 2, 4, ... up to Radius instead of blending Radius with Radius/2.
	MultiScale bool
	// Blur smooths the output mask with a Gaussian of this standard deviation in pixels before it is inverted and quantized; 0 disables it.
	Blur float64
	// Invert writes 1 minus the mask.
	Invert bool
}

// DefaultTexCurvOptions returns curvature baking options with all defaults explicitly set.
func DefaultTexCurvOptions() TexCurvOptions {
	return TexCurvOptions{
		InputMode:   TexCurvInputHeight,
		OutputMode:  TexCurvModeSigned,
		Radius:      2,
		RadiusSet:   true,
		Strength:    4.0,
		StrengthSet: true,
		Contrast:    1.0,
		ContrastSet: true,
		DirectX:     false,
		Tileable:    true,
		TileableSet: true,
	}
}

// TexCurvReport summarizes a completed curvature, convexity, or cavity bake.
type TexCurvReport struct {
	Input           string  `json:"input,omitempty"`
	Output          string  `json:"output,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	InputMode       string  `json:"inputMode"`
	OutputMode      string  `json:"outputMode"`
	Radius          int     `json:"radius"`
	Strength        float64 `json:"strength"`
	Contrast        float64 `json:"contrast"`
	DirectX         bool    `json:"directx"`
	Tileable        bool    `json:"tileable"`
	MeanCurvature   float64 `json:"meanCurvature"`
	MinCurvature    float64 `json:"minCurvature"`
	MaxCurvature    float64 `json:"maxCurvature"`
	ConvexFraction  float64 `json:"convexFraction"`
	ConcaveFraction float64 `json:"concaveFraction"`
	MultiScale      bool    `json:"multiScale,omitempty"`
	Blur            float64 `json:"blur,omitempty"`
	Invert          bool    `json:"invert,omitempty"`
}

type tcrvResolved struct {
	inputMode  string
	outputMode string
	radius     int
	strength   float64
	contrast   float64
	directX    bool
	tileable   bool
	multiScale bool
	blur       float64
	invert     bool
}

// BakeTexCurv computes a deterministic curvature, convexity (edge-wear), or
// concavity (crevice/cavity) map from a heightmap or tangent-space normal map
// while preserving the input alpha channel.
func BakeTexCurv(src image.Image, opts TexCurvOptions) (*image.NRGBA, TexCurvReport, error) {
	if src == nil {
		return nil, TexCurvReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexCurvReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tcrvResolveOptions(opts)
	if err != nil {
		return nil, TexCurvReport{}, err
	}

	var raw []float64
	switch cfg.inputMode {
	case TexCurvInputHeight:
		raw = tcrvCurvatureFromHeight(in, w, h, cfg.radius, cfg.multiScale, cfg.tileable)
	case TexCurvInputNormal:
		raw = tcrvCurvatureFromNormal(in, w, h, cfg.radius, cfg.multiScale, cfg.directX, cfg.tileable)
	}

	n := w * h
	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	sumVal := 0.0
	minVal := 1.0
	maxVal := 0.0
	convexCount := 0
	concaveCount := 0

	const tcrvDeadband = 1e-5

	values := make([]float64, n)
	for i, c := range raw {
		if c > tcrvDeadband {
			convexCount++
		} else if c < -tcrvDeadband {
			concaveCount++
		}
		signed := mediatexpack.Clamp01(0.5 + 0.5*c*cfg.strength)
		if cfg.contrast != 1.0 {
			signed = mediatexpack.Clamp01((signed-0.5)*cfg.contrast + 0.5)
		}
		switch cfg.outputMode {
		case TexCurvModeSigned:
			values[i] = signed
		case TexCurvModeConvex:
			values[i] = mediatexpack.Clamp01((signed - 0.5) * 2.0)
		case TexCurvModeConcave:
			values[i] = mediatexpack.Clamp01((0.5 - signed) * 2.0)
		}
	}
	if cfg.blur > 0 {
		values = mediasprite.GaussianBlurField(values, w, h, cfg.blur, cfg.tileable)
	}
	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		row := y * w
		for x := range w {
			val := values[row+x]
			if cfg.invert {
				val = 1.0 - val
			}
			q := mediatexpack.QuantizeU8(val)
			qf := float64(q) / 255.0
			sumVal += qf
			if qf < minVal {
				minVal = qf
			}
			if qf > maxVal {
				maxVal = qf
			}
			dOff := dRow + x*4
			out.Pix[dOff+0] = q
			out.Pix[dOff+1] = q
			out.Pix[dOff+2] = q
			out.Pix[dOff+3] = in.Pix[sRow+x*4+3]
		}
	}
	report := TexCurvReport{
		Width:           w,
		Height:          h,
		InputMode:       cfg.inputMode,
		OutputMode:      cfg.outputMode,
		Radius:          cfg.radius,
		Strength:        cfg.strength,
		Contrast:        cfg.contrast,
		DirectX:         cfg.directX,
		Tileable:        cfg.tileable,
		MeanCurvature:   tcrvRound6(sumVal / float64(n)),
		MinCurvature:    tcrvRound6(minVal),
		MaxCurvature:    tcrvRound6(maxVal),
		ConvexFraction:  tcrvRound6(float64(convexCount) / float64(n)),
		ConcaveFraction: tcrvRound6(float64(concaveCount) / float64(n)),
		MultiScale:      cfg.multiScale,
		Blur:            cfg.blur,
		Invert:          cfg.invert,
	}
	return out, report, nil
}

// BakeTexCurvFile reads an input heightmap or tangent-space normal map from
// inPath, bakes curvature with BakeTexCurv, and atomically writes the 8-bit
// grayscale RGBA PNG to outPath.
func BakeTexCurvFile(inPath, outPath string, opts TexCurvOptions) (TexCurvReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexCurvReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexCurvReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tcrvResolveOptions(opts); err != nil {
		return TexCurvReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexCurvReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexCurvReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexCurvReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := BakeTexCurv(src, opts)
	if err != nil {
		return TexCurvReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexCurvReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexCurvReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tcrvResolveOptions(opts TexCurvOptions) (tcrvResolved, error) {
	inputMode := strings.ToLower(strings.TrimSpace(opts.InputMode))
	if inputMode == "" {
		inputMode = TexCurvInputHeight
	}
	switch inputMode {
	case TexCurvInputHeight, TexCurvInputNormal:
	default:
		return tcrvResolved{}, fmt.Errorf("media: input mode must be %q or %q, got %q", TexCurvInputHeight, TexCurvInputNormal, opts.InputMode)
	}

	outputMode := strings.ToLower(strings.TrimSpace(opts.OutputMode))
	if outputMode == "" {
		outputMode = TexCurvModeSigned
	}
	switch outputMode {
	case TexCurvModeSigned, TexCurvModeConvex, TexCurvModeConcave:
	default:
		return tcrvResolved{}, fmt.Errorf("media: output mode must be %q, %q, or %q, got %q", TexCurvModeSigned, TexCurvModeConvex, TexCurvModeConcave, opts.OutputMode)
	}

	radius := opts.Radius
	if !opts.RadiusSet && radius == 0 {
		radius = 2
	}
	if radius < 1 || radius > 16 {
		return tcrvResolved{}, fmt.Errorf("media: radius must be between 1 and 16, got %d", radius)
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = 4.0
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength <= 0 {
		return tcrvResolved{}, fmt.Errorf("media: strength must be greater than 0, got %v", strength)
	}

	contrast := opts.Contrast
	if !opts.ContrastSet && contrast == 0 {
		contrast = 1.0
	}
	if math.IsNaN(contrast) || math.IsInf(contrast, 0) || contrast <= 0 {
		return tcrvResolved{}, fmt.Errorf("media: contrast must be greater than 0, got %v", contrast)
	}

	tileable := opts.Tileable
	if !opts.TileableSet {
		tileable = true
	}
	if math.IsNaN(opts.Blur) || math.IsInf(opts.Blur, 0) || opts.Blur < 0 {
		return tcrvResolved{}, fmt.Errorf("media: blur must be >= 0, got %v", opts.Blur)
	}

	return tcrvResolved{
		inputMode:  inputMode,
		outputMode: outputMode,
		radius:     radius,
		strength:   strength,
		contrast:   contrast,
		directX:    opts.DirectX,
		tileable:   tileable,
		multiScale: opts.MultiScale,
		blur:       opts.Blur,
		invert:     opts.Invert,
	}, nil
}

// tcrvCurvatureFromHeight computes multi-scale Difference-of-Gaussians /
// Laplacian mean curvature (h(x,y) - boxBlur(h, r)) from Rec.709 luminance.
// Convex ridges and peaks yield positive values; concave crevices yield negative values.
func tcrvCurvatureFromHeight(in *image.NRGBA, w, h, radius int, multiScale, tileable bool) []float64 {
	n := w * h
	heights := make([]float64, n)
	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			r := float64(in.Pix[po+0]) / 255.0
			g := float64(in.Pix[po+1]) / 255.0
			b := float64(in.Pix[po+2]) / 255.0
			heights[row+x] = 0.2126*r + 0.7152*g + 0.0722*b
		}
	}

	out := make([]float64, n)
	if multiScale {
		scales := tcrvScales(radius)
		for _, r := range scales {
			blur := tcrvBoxBlur(heights, w, h, r, tileable)
			for i := range n {
				out[i] += heights[i] - blur[i]
			}
		}
		inv := 1.0 / float64(len(scales))
		for i := range n {
			out[i] *= inv
		}
		return out
	}
	blurCoarse := tcrvBoxBlur(heights, w, h, radius, tileable)
	if radius <= 1 {
		for i := range n {
			out[i] = heights[i] - blurCoarse[i]
		}
		return out
	}

	fineRadius := max(1, radius/2)
	blurFine := tcrvBoxBlur(heights, w, h, fineRadius, tileable)
	for i := range n {
		out[i] = 0.5*(heights[i]-blurCoarse[i]) + 0.5*(heights[i]-blurFine[i])
	}
	return out
}

// tcrvBoxBlur computes a separable 2D box blur with window (2*radius+1)x(2*radius+1).
func tcrvBoxBlur(src []float64, w, h, radius int, tileable bool) []float64 {
	n := w * h
	horiz := make([]float64, n)
	invWin := 1.0 / float64(2*radius+1)

	for y := range h {
		row := y * w
		for x := range w {
			s := 0.0
			for dx := -radius; dx <= radius; dx++ {
				nx := tcrvCoord(x+dx, w, tileable)
				s += src[row+nx]
			}
			horiz[row+x] = s * invWin
		}
	}

	out := make([]float64, n)
	for y := range h {
		row := y * w
		for x := range w {
			s := 0.0
			for dy := -radius; dy <= radius; dy++ {
				ny := tcrvCoord(y+dy, h, tileable)
				s += horiz[ny*w+x]
			}
			out[row+x] = s * invWin
		}
	}
	return out
}

// tcrvCurvatureFromNormal computes tangent-space normal divergence
// (dNx/dx + dNy/dy in OpenGL +Y-up tangent space, i.e. -(dNx/dx_neg + dNy/dy_img))
// where convex domes/ridges are positive and concave pits/grooves are negative.
// Setting directX flips the green channel for DirectX (-Y-up) normal maps.
func tcrvCurvatureFromNormal(in *image.NRGBA, w, h, radius int, multiScale, directX, tileable bool) []float64 {
	n := w * h
	nxBuf := make([]float64, n)
	nyBuf := make([]float64, n)
	for y := range h {
		sRow := y * in.Stride
		row := y * w
		for x := range w {
			po := sRow + x*4
			nxBuf[row+x] = (float64(in.Pix[po+0])/255.0)*2.0 - 1.0
			ny := (float64(in.Pix[po+1])/255.0)*2.0 - 1.0
			if directX {
				ny = -ny
			}
			nyBuf[row+x] = ny
		}
	}

	if multiScale {
		scales := tcrvScales(radius)
		out := make([]float64, n)
		for _, r := range scales {
			div := tcrvNormalDivergence(nxBuf, nyBuf, w, h, r, tileable)
			for i := range n {
				out[i] += div[i]
			}
		}
		inv := 1.0 / float64(len(scales))
		for i := range n {
			out[i] *= inv
		}
		return out
	}
	coarse := tcrvNormalDivergence(nxBuf, nyBuf, w, h, radius, tileable)
	if radius <= 1 {
		return coarse
	}
	fine := tcrvNormalDivergence(nxBuf, nyBuf, w, h, max(1, radius/2), tileable)
	out := make([]float64, n)
	for i := range n {
		out[i] = 0.5*coarse[i] + 0.5*fine[i]
	}
	return out
}

func tcrvNormalDivergence(nxBuf, nyBuf []float64, w, h, step int, tileable bool) []float64 {
	out := make([]float64, w*h)
	for y := range h {
		row := y * w
		yUp := tcrvCoord(y-step, h, tileable) * w
		yDn := tcrvCoord(y+step, h, tileable) * w
		for x := range w {
			xL := tcrvCoord(x-step, w, tileable)
			xR := tcrvCoord(x+step, w, tileable)
			// In OpenGL (+Y up) coordinates:
			// dNx/dx_img = (nxR - nxL) / 2, dNy/dy_gl = (nyUp - nyDn) / 2 = -(nyDn - nyUp) / 2.
			// Positive divergence corresponds to outward-splaying normals (convex ridge).
			dNx := nxBuf[row+xR] - nxBuf[row+xL]
			dNy := nyBuf[yDn+x] - nyBuf[yUp+x]
			out[row+x] = 0.25 * (dNx - dNy)
		}
	}
	return out
}

// tcrvScales are the dyadic sampling scales 1, 2, 4, ... up to radius.
func tcrvScales(radius int) []int {
	var scales []int
	for r := 1; r <= radius; r *= 2 {
		scales = append(scales, r)
	}
	return scales
}

func tcrvCoord(i, n int, tileable bool) int {
	if tileable {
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

func tcrvRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
