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

// TexAOOptions configures BakeTexAO and BakeTexAOFile.
// Use DefaultTexAOOptions when overriding fields to zero/false (such as
// Strength: 0, Bias: 0, or Tileable: false); a bare zero-value TexAOOptions{}
// applies all defaults (radius 12, dirs 16, heightScale 8.0, strength 1.0,
// bias 0.05, gamma 1.0, tileable true, invert false).
type TexAOOptions struct {
	Radius         int
	RadiusSet      bool
	Dirs           int
	DirsSet        bool
	HeightScale    float64
	HeightScaleSet bool
	Strength       float64
	StrengthSet    bool
	Bias           float64
	BiasSet        bool
	Gamma          float64
	GammaSet       bool
	Tileable       bool
	TileableSet    bool
	Invert         bool
}

// DefaultTexAOOptions returns HBAO baking options with all defaults explicitly set.
func DefaultTexAOOptions() TexAOOptions {
	return TexAOOptions{
		Radius:         12,
		RadiusSet:      true,
		Dirs:           16,
		DirsSet:        true,
		HeightScale:    8.0,
		HeightScaleSet: true,
		Strength:       1.0,
		StrengthSet:    true,
		Bias:           0.05,
		BiasSet:        true,
		Gamma:          1.0,
		GammaSet:       true,
		Tileable:       true,
		TileableSet:    true,
		Invert:         false,
	}
}

// TexAOReport summarizes a completed Horizon-Based Ambient Occlusion & cavity bake.
type TexAOReport struct {
	Input       string  `json:"input,omitempty"`
	Output      string  `json:"output,omitempty"`
	Width       int     `json:"width"`
	Height      int     `json:"height"`
	Radius      int     `json:"radius"`
	Dirs        int     `json:"dirs"`
	HeightScale float64 `json:"heightScale"`
	Strength    float64 `json:"strength"`
	Bias        float64 `json:"bias"`
	Gamma       float64 `json:"gamma"`
	Tileable    bool    `json:"tileable"`
	Invert      bool    `json:"invert"`
	MeanAO      float64 `json:"meanAO"`
	MinAO       float64 `json:"minAO"`
	MaxAO       float64 `json:"maxAO"`
	SeamMAE     float64 `json:"seamMAE"`
}

type txaoResolved struct {
	radius      int
	dirs        int
	heightScale float64
	strength    float64
	bias        float64
	gamma       float64
	tileable    bool
	invert      bool
}

type txaoRayStep struct {
	ox      float64
	oy      float64
	invDist float64
}

// BakeTexAO computes a physically-grounded Horizon-Based Ambient Occlusion (HBAO)
// or inverted cavity map from src's luminance heightmap while preserving input alpha.
func BakeTexAO(src image.Image, opts TexAOOptions) (*image.NRGBA, TexAOReport, error) {
	if src == nil {
		return nil, TexAOReport{}, fmt.Errorf("media: input image is nil")
	}
	in := InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexAOReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := txaoResolveOptions(opts)
	if err != nil {
		return nil, TexAOReport{}, err
	}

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

	// Precompute ray step offsets for all equally-spaced directions.
	rays := make([][]txaoRayStep, cfg.dirs)
	for d := range cfg.dirs {
		theta := 2.0 * math.Pi * float64(d) / float64(cfg.dirs)
		dx := math.Cos(theta)
		dy := math.Sin(theta)
		steps := make([]txaoRayStep, cfg.radius)
		for s := range cfg.radius {
			dist := float64(s + 1)
			steps[s] = txaoRayStep{
				ox:      dx * dist,
				oy:      dy * dist,
				invDist: 1.0 / dist,
			}
		}
		rays[d] = steps
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	invDirs := 1.0 / float64(cfg.dirs)
	invBiasSpan := 1.0 / (1.0 - cfg.bias)

	sumAO := 0.0
	minAO := 1.0
	maxAO := 0.0

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		row := y * w
		fy := float64(y)

		for x := range w {
			fx := float64(x)
			hCenter := heights[row+x]

			occSum := 0.0
			for d := range cfg.dirs {
				maxSlope := 0.0
				for _, st := range rays[d] {
					hs := TxaoSampleHeight(heights, w, h, fx+st.ox, fy+st.oy, cfg.tileable)
					dh := hs - hCenter
					if dh > 0 {
						slope := dh * st.invDist
						if slope > maxSlope {
							maxSlope = slope
						}
					}
				}
				if maxSlope > 0 {
					// sin(atan2(dh * heightScale, dist)) == tanAngle / sqrt(1 + tanAngle^2)
					tanAngle := maxSlope * cfg.heightScale
					sinH := tanAngle / math.Sqrt(1.0+tanAngle*tanAngle)
					if sinH > cfg.bias {
						occSum += (sinH - cfg.bias) * invBiasSpan
					}
				}
			}

			avgOcc := occSum * invDirs
			ao := Clamp01(1.0 - avgOcc*cfg.strength)
			if cfg.gamma != 1.0 {
				ao = math.Pow(ao, cfg.gamma)
			}
			if cfg.invert {
				ao = 1.0 - ao
			}

			u := txaoToU8(ao)
			sOff := sRow + x*4
			dOff := dRow + x*4
			out.Pix[dOff+0] = u
			out.Pix[dOff+1] = u
			out.Pix[dOff+2] = u
			out.Pix[dOff+3] = in.Pix[sOff+3]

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

	seamMAE := 0.0
	if cfg.tileable {
		hSeam, vSeam := txaoSeamMAE(out)
		seamMAE = txaoRound6(0.5 * (hSeam + vSeam))
	}

	report := TexAOReport{
		Width:       w,
		Height:      h,
		Radius:      cfg.radius,
		Dirs:        cfg.dirs,
		HeightScale: cfg.heightScale,
		Strength:    cfg.strength,
		Bias:        cfg.bias,
		Gamma:       cfg.gamma,
		Tileable:    cfg.tileable,
		Invert:      cfg.invert,
		MeanAO:      txaoRound6(sumAO / float64(n)),
		MinAO:       txaoRound6(minAO),
		MaxAO:       txaoRound6(maxAO),
		SeamMAE:     seamMAE,
	}
	return out, report, nil
}

// BakeTexAOFile reads a PNG or JPEG heightmap from inPath, bakes HBAO/cavity
// with BakeTexAO, and atomically writes the grayscale RGBA result to outPath.
func BakeTexAOFile(inPath, outPath string, opts TexAOOptions) (TexAOReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexAOReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexAOReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := txaoResolveOptions(opts); err != nil {
		return TexAOReport{}, err
	}
	if err := txaoCheckOutputExt(outPath); err != nil {
		return TexAOReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexAOReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexAOReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	out, report, err := BakeTexAO(src, opts)
	if err != nil {
		return TexAOReport{}, err
	}

	if err := txaoWriteImage(outPath, out); err != nil {
		return TexAOReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func txaoResolveOptions(opts TexAOOptions) (txaoResolved, error) {
	radius := opts.Radius
	if !opts.RadiusSet && radius == 0 {
		radius = 12
	}
	if radius < 1 || radius > 64 {
		return txaoResolved{}, fmt.Errorf("media: radius must be between 1 and 64, got %d", radius)
	}

	dirs := opts.Dirs
	if !opts.DirsSet && dirs == 0 {
		dirs = 16
	}
	if dirs < 4 || dirs > 32 {
		return txaoResolved{}, fmt.Errorf("media: dirs must be between 4 and 32, got %d", dirs)
	}

	heightScale := opts.HeightScale
	if !opts.HeightScaleSet && heightScale == 0 {
		heightScale = 8.0
	}
	if math.IsNaN(heightScale) || math.IsInf(heightScale, 0) || heightScale <= 0 {
		return txaoResolved{}, fmt.Errorf("media: height-scale must be greater than 0, got %v", heightScale)
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = 1.0
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 {
		return txaoResolved{}, fmt.Errorf("media: strength must be >= 0, got %v", strength)
	}

	bias := opts.Bias
	if !opts.BiasSet && bias == 0 {
		bias = 0.05
	}
	if math.IsNaN(bias) || math.IsInf(bias, 0) || bias < 0 || bias > 0.9 {
		return txaoResolved{}, fmt.Errorf("media: bias must be between 0 and 0.9, got %v", bias)
	}

	gamma := opts.Gamma
	if !opts.GammaSet && gamma == 0 {
		gamma = 1.0
	}
	if math.IsNaN(gamma) || math.IsInf(gamma, 0) || gamma <= 0 {
		return txaoResolved{}, fmt.Errorf("media: gamma must be greater than 0, got %v", gamma)
	}

	tileable := opts.Tileable
	if !opts.TileableSet {
		tileable = true
	}

	return txaoResolved{
		radius:      radius,
		dirs:        dirs,
		heightScale: heightScale,
		strength:    strength,
		bias:        bias,
		gamma:       gamma,
		tileable:    tileable,
		invert:      opts.Invert,
	}, nil
}

func TxaoSampleHeight(heights []float64, w, h int, fx, fy float64, tileable bool) float64 {
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := txaoCoord(x0, w, tileable)
	ix1 := txaoCoord(x0+1, w, tileable)
	iy0 := txaoCoord(y0, h, tileable) * w
	iy1 := txaoCoord(y0+1, h, tileable) * w

	h00 := heights[iy0+ix0]
	h10 := heights[iy0+ix1]
	h01 := heights[iy1+ix0]
	h11 := heights[iy1+ix1]

	a := h00 + (h10-h00)*tx
	b := h01 + (h11-h01)*tx
	return a + (b-a)*ty
}

func txaoCoord(i, n int, tileable bool) int {
	if tileable {
		return txaoMod(i, n)
	}
	if i < 0 {
		return 0
	}
	if i >= n {
		return n - 1
	}
	return i
}

func txaoMod(i, n int) int {
	r := i % n
	if r < 0 {
		r += n
	}
	return r
}

func txaoSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

func txaoCheckOutputExt(path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg":
		return nil
	default:
		return diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}
}

func txaoWriteImage(path string, img *image.NRGBA) error {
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

func txaoToU8(v float64) uint8 {
	return uint8(math.Round(Clamp01(v) * 255.0))
}

func txaoRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
