package mediatexthatch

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
	ts2mDefaultF0      = 0.04
	ts2mDefaultGloss   = 0.5
	ts2mEpsilon        = 1e-6
	ts2mMetalThreshold = 0.5
)

// TexSpec2MetalOptions configures TexSpec2Metal and TexSpec2MetalFiles.
type TexSpec2MetalOptions struct {
	// Prefix is prepended to each output filename as "<prefix>_<map>.png".
	// In TexSpec2MetalFiles, an empty Prefix defaults to the diffuse filename stem.
	Prefix string
	// DielectricF0 is the linear F0 reflectance for dielectric surfaces in (0, 1).
	// Standard glTF 2.0 default is 0.04.
	DielectricF0 float64
	// GlossFromSpecAlpha reads glossiness from the specular alpha channel when no
	// separate gloss image is provided (default true).
	GlossFromSpecAlpha bool
	// DefaultGloss is the constant glossiness in [0, 1] used when neither a gloss
	// image nor specular alpha is used (default 0.5).
	DefaultGloss float64
	// PackORM additionally generates a glTF 2.0 packed ORM texture
	// (R=255 AO, G=roughness, B=metallic, A=255).
	PackORM bool
}

// DefaultTexSpec2MetalOptions returns conversion options with standard glTF 2.0 defaults.
func DefaultTexSpec2MetalOptions() TexSpec2MetalOptions {
	return TexSpec2MetalOptions{
		DielectricF0:       ts2mDefaultF0,
		GlossFromSpecAlpha: true,
		DefaultGloss:       ts2mDefaultGloss,
		PackORM:            false,
	}
}

// TexSpec2MetalOutputs holds the converted PBR Metallic/Roughness textures.
type TexSpec2MetalOutputs struct {
	BaseColor *image.NRGBA
	Metallic  *image.NRGBA
	Roughness *image.NRGBA
	ORM       *image.NRGBA
}

// TexSpec2MetalReport summarizes a Specular/Glossiness to Metallic/Roughness conversion.
type TexSpec2MetalReport struct {
	Diffuse          string   `json:"diffuse,omitempty"`
	Specular         string   `json:"specular,omitempty"`
	Gloss            string   `json:"gloss,omitempty"`
	OutDir           string   `json:"outDir,omitempty"`
	Width            int      `json:"width"`
	Height           int      `json:"height"`
	Prefix           string   `json:"prefix"`
	DielectricF0     float64  `json:"dielectricF0"`
	UsedGlossImage   bool     `json:"usedGlossImage"`
	UsedSpecAlpha    bool     `json:"usedSpecAlpha"`
	PackORM          bool     `json:"packORM"`
	MeanMetallic     float64  `json:"meanMetallic"`
	MeanRoughness    float64  `json:"meanRoughness"`
	MetallicFraction float64  `json:"metallicFraction"`
	Files            []string `json:"files,omitempty"`
}

type ts2mResolved struct {
	prefix             string
	f0                 float64
	glossFromSpecAlpha bool
	defaultGloss       float64
	packORM            bool
}

// TexSpec2Metal converts PBR Specular/Glossiness textures to glTF 2.0
// Metallic/Roughness textures using the Khronos KHR_materials_pbrSpecularGlossiness
// linear-light conversion.
func TexSpec2Metal(diffuse, specular, gloss image.Image, opts TexSpec2MetalOptions) (TexSpec2MetalOutputs, TexSpec2MetalReport, error) {
	if diffuse == nil {
		return TexSpec2MetalOutputs{}, TexSpec2MetalReport{}, fmt.Errorf("media: diffuse image is nil")
	}
	if specular == nil {
		return TexSpec2MetalOutputs{}, TexSpec2MetalReport{}, fmt.Errorf("media: specular image is nil")
	}

	cfg, err := ts2mResolveOptions(opts)
	if err != nil {
		return TexSpec2MetalOutputs{}, TexSpec2MetalReport{}, err
	}

	diff := mediatexpack.InternalToNRGBA(diffuse)
	spec := mediatexpack.InternalToNRGBA(specular)
	w, h := diff.Bounds().Dx(), diff.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return TexSpec2MetalOutputs{}, TexSpec2MetalReport{}, fmt.Errorf("media: diffuse image is empty")
	}
	sw, sh := spec.Bounds().Dx(), spec.Bounds().Dy()
	if sw != w || sh != h {
		return TexSpec2MetalOutputs{}, TexSpec2MetalReport{}, fmt.Errorf("media: specular dimensions %dx%d do not match diffuse %dx%d", sw, sh, w, h)
	}

	var glossImg *image.NRGBA
	usedGlossImage := false
	usedSpecAlpha := false
	if gloss != nil {
		glossImg = mediatexpack.InternalToNRGBA(gloss)
		gw, gh := glossImg.Bounds().Dx(), glossImg.Bounds().Dy()
		if gw != w || gh != h {
			return TexSpec2MetalOutputs{}, TexSpec2MetalReport{}, fmt.Errorf("media: gloss dimensions %dx%d do not match diffuse %dx%d", gw, gh, w, h)
		}
		usedGlossImage = true
	} else if cfg.glossFromSpecAlpha {
		usedSpecAlpha = true
	}

	rect := image.Rect(0, 0, w, h)
	outBase := image.NewNRGBA(rect)
	outMetal := image.NewNRGBA(rect)
	outRough := image.NewNRGBA(rect)
	var outORM *image.NRGBA
	if cfg.packORM {
		outORM = image.NewNRGBA(rect)
	}

	f0 := cfg.f0
	oneMinusF0 := 1.0 - f0

	var sumMetallic float64
	var sumRoughness float64
	var metallicPixels uint64

	for y := range h {
		dRow := y * diff.Stride
		sRow := y * spec.Stride
		bRow := y * outBase.Stride
		mRow := y * outMetal.Stride
		rRow := y * outRough.Stride
		var gRow, oRow int
		if glossImg != nil {
			gRow = y * glossImg.Stride
		}
		if outORM != nil {
			oRow = y * outORM.Stride
		}

		for x := range w {
			dOff := dRow + x*4
			sOff := sRow + x*4

			cDiff := [3]float64{
				ts2mSRGBToLinear(float64(diff.Pix[dOff+0]) / 255.0),
				ts2mSRGBToLinear(float64(diff.Pix[dOff+1]) / 255.0),
				ts2mSRGBToLinear(float64(diff.Pix[dOff+2]) / 255.0),
			}
			diffAlpha := diff.Pix[dOff+3]

			cSpec := [3]float64{
				ts2mSRGBToLinear(float64(spec.Pix[sOff+0]) / 255.0),
				ts2mSRGBToLinear(float64(spec.Pix[sOff+1]) / 255.0),
				ts2mSRGBToLinear(float64(spec.Pix[sOff+2]) / 255.0),
			}

			maxSpec := math.Max(cSpec[0], math.Max(cSpec[1], cSpec[2]))
			oneMinusSpec := 1.0 - maxSpec
			m := ts2mSolveMetallic(ts2mPerceivedBrightness(cDiff), ts2mPerceivedBrightness(cSpec), oneMinusSpec, f0)

			diffScale := oneMinusSpec / (oneMinusF0 * math.Max(1.0-m, ts2mEpsilon))
			specInvM := 1.0 / math.Max(m, ts2mEpsilon)
			dielectricTerm := f0 * (1.0 - m)
			t := m * m
			invT := 1.0 - t

			bOff := bRow + x*4
			for c := range 3 {
				fromDiff := cDiff[c] * diffScale
				fromSpec := (cSpec[c] - dielectricTerm) * specInvM
				baseLin := ts2mClamp01(fromDiff*invT + fromSpec*t)
				outBase.Pix[bOff+c] = ts2mFloatToU8(ts2mLinearToSRGB(baseLin))
			}
			outBase.Pix[bOff+3] = diffAlpha

			var g float64
			switch {
			case usedGlossImage:
				gOff := gRow + x*4
				g = (0.2126*float64(glossImg.Pix[gOff+0]) +
					0.7152*float64(glossImg.Pix[gOff+1]) +
					0.0722*float64(glossImg.Pix[gOff+2])) / 255.0
			case usedSpecAlpha:
				g = float64(spec.Pix[sOff+3]) / 255.0
			default:
				g = cfg.defaultGloss
			}
			rough := ts2mClamp01(1.0 - g)

			mU8 := ts2mFloatToU8(m)
			rU8 := ts2mFloatToU8(rough)

			mOff := mRow + x*4
			outMetal.Pix[mOff+0] = mU8
			outMetal.Pix[mOff+1] = mU8
			outMetal.Pix[mOff+2] = mU8
			outMetal.Pix[mOff+3] = 255

			rOff := rRow + x*4
			outRough.Pix[rOff+0] = rU8
			outRough.Pix[rOff+1] = rU8
			outRough.Pix[rOff+2] = rU8
			outRough.Pix[rOff+3] = 255

			if outORM != nil {
				oOff := oRow + x*4
				outORM.Pix[oOff+0] = 255
				outORM.Pix[oOff+1] = rU8
				outORM.Pix[oOff+2] = mU8
				outORM.Pix[oOff+3] = 255
			}

			sumMetallic += m
			sumRoughness += rough
			if m >= ts2mMetalThreshold {
				metallicPixels++
			}
		}
	}

	n := float64(w * h)
	outputs := TexSpec2MetalOutputs{
		BaseColor: outBase,
		Metallic:  outMetal,
		Roughness: outRough,
		ORM:       outORM,
	}
	report := TexSpec2MetalReport{
		Width:            w,
		Height:           h,
		Prefix:           cfg.prefix,
		DielectricF0:     ts2mRound6(f0),
		UsedGlossImage:   usedGlossImage,
		UsedSpecAlpha:    usedSpecAlpha,
		PackORM:          cfg.packORM,
		MeanMetallic:     ts2mRound6(sumMetallic / n),
		MeanRoughness:    ts2mRound6(sumRoughness / n),
		MetallicFraction: ts2mRound6(float64(metallicPixels) / n),
	}
	return outputs, report, nil
}

// TexSpec2MetalFiles reads diffuse, specular, and optional gloss images from disk,
// converts them with TexSpec2Metal, and atomically writes the output PNGs into outDir.
func TexSpec2MetalFiles(diffPath, specPath, glossPath, outDir string, opts TexSpec2MetalOptions) (TexSpec2MetalReport, error) {
	if strings.TrimSpace(diffPath) == "" {
		return TexSpec2MetalReport{}, fmt.Errorf("media: diffuse path is empty")
	}
	if strings.TrimSpace(specPath) == "" {
		return TexSpec2MetalReport{}, fmt.Errorf("media: specular path is empty")
	}
	if strings.TrimSpace(outDir) == "" {
		return TexSpec2MetalReport{}, fmt.Errorf("media: output directory is empty")
	}

	effectiveOpts := opts
	if strings.TrimSpace(effectiveOpts.Prefix) == "" {
		base := filepath.Base(diffPath)
		effectiveOpts.Prefix = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if _, err := ts2mResolveOptions(effectiveOpts); err != nil {
		return TexSpec2MetalReport{}, err
	}

	diffImg, err := ts2mDecodeImage(diffPath)
	if err != nil {
		return TexSpec2MetalReport{}, err
	}
	specImg, err := ts2mDecodeImage(specPath)
	if err != nil {
		return TexSpec2MetalReport{}, err
	}
	var glossImg image.Image
	if strings.TrimSpace(glossPath) != "" {
		glossImg, err = ts2mDecodeImage(glossPath)
		if err != nil {
			return TexSpec2MetalReport{}, err
		}
	}

	outputs, report, err := TexSpec2Metal(diffImg, specImg, glossImg, effectiveOpts)
	if err != nil {
		return TexSpec2MetalReport{}, err
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return TexSpec2MetalReport{}, fmt.Errorf("media: mkdir %s: %w", outDir, err)
	}

	type ts2mWriteItem struct {
		suffix string
		img    *image.NRGBA
	}
	items := []ts2mWriteItem{
		{suffix: "basecolor", img: outputs.BaseColor},
		{suffix: "metallic", img: outputs.Metallic},
		{suffix: "roughness", img: outputs.Roughness},
	}
	if outputs.ORM != nil {
		items = append(items, ts2mWriteItem{suffix: "orm", img: outputs.ORM})
	}

	files := make([]string, 0, len(items))
	for _, item := range items {
		outPath := filepath.Join(outDir, ts2mFilename(report.Prefix, item.suffix))
		if err := mediaexr.WritePNG(outPath, item.img); err != nil {
			return TexSpec2MetalReport{}, err
		}
		files = append(files, outPath)
	}

	report.Diffuse = diffPath
	report.Specular = specPath
	report.Gloss = glossPath
	report.OutDir = outDir
	report.Files = files
	return report, nil
}

func ts2mResolveOptions(opts TexSpec2MetalOptions) (ts2mResolved, error) {
	if math.IsNaN(opts.DielectricF0) || math.IsInf(opts.DielectricF0, 0) || opts.DielectricF0 <= 0 || opts.DielectricF0 >= 1 {
		return ts2mResolved{}, fmt.Errorf("media: dielectric F0 must be in (0, 1), got %v", opts.DielectricF0)
	}
	if math.IsNaN(opts.DefaultGloss) || math.IsInf(opts.DefaultGloss, 0) || opts.DefaultGloss < 0 || opts.DefaultGloss > 1 {
		return ts2mResolved{}, fmt.Errorf("media: default gloss must be in [0, 1], got %v", opts.DefaultGloss)
	}

	prefix := strings.TrimSpace(opts.Prefix)
	if strings.ContainsAny(prefix, `/\`) || strings.Contains(prefix, "..") {
		return ts2mResolved{}, fmt.Errorf("media: prefix %q must not contain path separators or '..'", opts.Prefix)
	}

	return ts2mResolved{
		prefix:             prefix,
		f0:                 opts.DielectricF0,
		glossFromSpecAlpha: opts.GlossFromSpecAlpha,
		defaultGloss:       opts.DefaultGloss,
		packORM:            opts.PackORM,
	}, nil
}

func ts2mDecodeImage(path string) (image.Image, error) {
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

func ts2mFilename(prefix, suffix string) string {
	if prefix == "" {
		return suffix + ".png"
	}
	return prefix + "_" + suffix + ".png"
}

func ts2mPerceivedBrightness(c [3]float64) float64 {
	return math.Sqrt(0.299*c[0]*c[0] + 0.587*c[1]*c[1] + 0.114*c[2]*c[2])
}

func ts2mSolveMetallic(diffuseBrightness, specularBrightness, oneMinusSpecularStrength, dielectricF0 float64) float64 {
	if specularBrightness < dielectricF0 {
		return 0.0
	}
	a := dielectricF0
	b := diffuseBrightness*oneMinusSpecularStrength/(1.0-dielectricF0) + specularBrightness - 2.0*dielectricF0
	c := dielectricF0 - specularBrightness
	disc := math.Max(b*b-4.0*a*c, 0.0)
	return ts2mClamp01((-b + math.Sqrt(disc)) / (2.0 * a))
}

func ts2mSRGBToLinear(c float64) float64 {
	c = ts2mClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func ts2mLinearToSRGB(c float64) float64 {
	c = ts2mClamp01(c)
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func ts2mClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func ts2mFloatToU8(v float64) uint8 {
	return uint8(math.Round(ts2mClamp01(v) * 255.0))
}

func ts2mRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
