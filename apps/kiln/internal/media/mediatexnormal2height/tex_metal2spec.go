package mediatexnormal2height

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
	tm2sDefaultDielectricF0 = 0.04
	tm2sDefaultMetallic     = 0.0
	tm2sDefaultRoughness    = 0.5
)

// TexMetal2SpecOptions configures TexMetal2Spec and TexMetal2SpecFiles.
// Start from DefaultTexMetal2SpecOptions when overriding individual fields.
type TexMetal2SpecOptions struct {
	DielectricF0     float64
	DefaultMetallic  float64
	DefaultRoughness float64
	PackGlossInAlpha bool
	Prefix           string
}

// DefaultTexMetal2SpecOptions returns conversion options with PBR defaults set.
func DefaultTexMetal2SpecOptions() TexMetal2SpecOptions {
	return TexMetal2SpecOptions{
		DielectricF0:     tm2sDefaultDielectricF0,
		DefaultMetallic:  tm2sDefaultMetallic,
		DefaultRoughness: tm2sDefaultRoughness,
		PackGlossInAlpha: false,
		Prefix:           "",
	}
}

// TexMetal2SpecOutputs holds the generated Specular/Glossiness PBR maps.
type TexMetal2SpecOutputs struct {
	Diffuse    *image.NRGBA
	Specular   *image.NRGBA
	Glossiness *image.NRGBA
}

// TexMetal2SpecReport summarizes a completed Metallic/Roughness to Specular/Glossiness conversion.
type TexMetal2SpecReport struct {
	Width            int      `json:"width"`
	Height           int      `json:"height"`
	Prefix           string   `json:"prefix,omitempty"`
	DielectricF0     float64  `json:"dielectricF0"`
	UsedORM          bool     `json:"usedORM"`
	PackGlossInAlpha bool     `json:"packGlossInAlpha"`
	MeanGlossiness   float64  `json:"meanGlossiness"`
	MeanSpecLuma     float64  `json:"meanSpecLuma"`
	Files            []string `json:"files,omitempty"`
}

type tm2sResolved struct {
	f0               float64
	defaultMetallic  float64
	defaultRoughness float64
	packGlossInAlpha bool
	prefix           string
}

// TexMetal2Spec converts PBR Metallic/Roughness inputs (or a packed ORM texture)
// into Specular/Glossiness diffuse, specular, and glossiness maps in linear light
// using IEC 61966-2-1 sRGB <-> linear transfer functions.
func TexMetal2Spec(baseColor, metallic, roughness, orm image.Image, opts TexMetal2SpecOptions) (TexMetal2SpecOutputs, TexMetal2SpecReport, error) {
	if baseColor == nil {
		return TexMetal2SpecOutputs{}, TexMetal2SpecReport{}, fmt.Errorf("media: basecolor image is nil")
	}
	cfg, err := tm2sResolveOptions(opts)
	if err != nil {
		return TexMetal2SpecOutputs{}, TexMetal2SpecReport{}, err
	}

	baseNRGBA := mediatexpack.InternalToNRGBA(baseColor)
	w, h := baseNRGBA.Bounds().Dx(), baseNRGBA.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return TexMetal2SpecOutputs{}, TexMetal2SpecReport{}, fmt.Errorf("media: basecolor image is empty")
	}

	var metalNRGBA, roughNRGBA, ormNRGBA *image.NRGBA
	if metallic != nil {
		metalNRGBA = mediatexpack.InternalToNRGBA(metallic)
		if metalNRGBA.Bounds().Dx() <= 0 || metalNRGBA.Bounds().Dy() <= 0 {
			return TexMetal2SpecOutputs{}, TexMetal2SpecReport{}, fmt.Errorf("media: metallic image is empty")
		}
	}
	if roughness != nil {
		roughNRGBA = mediatexpack.InternalToNRGBA(roughness)
		if roughNRGBA.Bounds().Dx() <= 0 || roughNRGBA.Bounds().Dy() <= 0 {
			return TexMetal2SpecOutputs{}, TexMetal2SpecReport{}, fmt.Errorf("media: roughness image is empty")
		}
	}
	usedORM := orm != nil
	if orm != nil {
		ormNRGBA = mediatexpack.InternalToNRGBA(orm)
		if ormNRGBA.Bounds().Dx() <= 0 || ormNRGBA.Bounds().Dy() <= 0 {
			return TexMetal2SpecOutputs{}, TexMetal2SpecReport{}, fmt.Errorf("media: orm image is empty")
		}
	}

	var metalBuf []float64
	if metalNRGBA != nil {
		metalBuf = tm2sSampleLuma(metalNRGBA, w, h)
	} else if ormNRGBA != nil {
		metalBuf = tm2sSampleChannel(ormNRGBA, 2, w, h) // ORM Blue = Metallic
	}

	var roughBuf []float64
	if roughNRGBA != nil {
		roughBuf = tm2sSampleLuma(roughNRGBA, w, h)
	} else if ormNRGBA != nil {
		roughBuf = tm2sSampleChannel(ormNRGBA, 1, w, h) // ORM Green = Roughness
	}

	rect := image.Rect(0, 0, w, h)
	diffuseImg := image.NewNRGBA(rect)
	specularImg := image.NewNRGBA(rect)
	glossImg := image.NewNRGBA(rect)

	f0 := cfg.f0
	oneMinusF0 := 1.0 - f0

	var sumGloss float64
	var sumSpecLuma float64

	for y := range h {
		bRow := y * baseNRGBA.Stride
		dRow := y * diffuseImg.Stride
		sRow := y * specularImg.Stride
		gRow := y * glossImg.Stride
		pRow := y * w

		for x := range w {
			bo := bRow + x*4
			baseLinR := tm2sSRGBToLinear(float64(baseNRGBA.Pix[bo+0]) / 255.0)
			baseLinG := tm2sSRGBToLinear(float64(baseNRGBA.Pix[bo+1]) / 255.0)
			baseLinB := tm2sSRGBToLinear(float64(baseNRGBA.Pix[bo+2]) / 255.0)
			baseA := baseNRGBA.Pix[bo+3]

			m := cfg.defaultMetallic
			if metalBuf != nil {
				m = metalBuf[pRow+x]
			}
			r := cfg.defaultRoughness
			if roughBuf != nil {
				r = roughBuf[pRow+x]
			}

			oneMinusM := 1.0 - m
			diffScale := oneMinusF0 * oneMinusM
			linDiffR := baseLinR * diffScale
			linDiffG := baseLinG * diffScale
			linDiffB := baseLinB * diffScale

			linSpecR := f0*oneMinusM + baseLinR*m
			linSpecG := f0*oneMinusM + baseLinG*m
			linSpecB := f0*oneMinusM + baseLinB*m

			gloss := tm2sClamp01(1.0 - r)
			sumGloss += gloss

			specSR := tm2sLinearToSRGB(linSpecR)
			specSG := tm2sLinearToSRGB(linSpecG)
			specSB := tm2sLinearToSRGB(linSpecB)
			sumSpecLuma += 0.2126*specSR + 0.7152*specSG + 0.0722*specSB

			do := dRow + x*4
			diffuseImg.Pix[do+0] = tm2sQuantizeU8(tm2sLinearToSRGB(linDiffR))
			diffuseImg.Pix[do+1] = tm2sQuantizeU8(tm2sLinearToSRGB(linDiffG))
			diffuseImg.Pix[do+2] = tm2sQuantizeU8(tm2sLinearToSRGB(linDiffB))
			diffuseImg.Pix[do+3] = baseA

			glossU8 := tm2sQuantizeU8(gloss)
			specA := uint8(255)
			if cfg.packGlossInAlpha {
				specA = glossU8
			}

			so := sRow + x*4
			specularImg.Pix[so+0] = tm2sQuantizeU8(specSR)
			specularImg.Pix[so+1] = tm2sQuantizeU8(specSG)
			specularImg.Pix[so+2] = tm2sQuantizeU8(specSB)
			specularImg.Pix[so+3] = specA

			goff := gRow + x*4
			glossImg.Pix[goff+0] = glossU8
			glossImg.Pix[goff+1] = glossU8
			glossImg.Pix[goff+2] = glossU8
			glossImg.Pix[goff+3] = 255
		}
	}

	n := float64(w * h)
	outputs := TexMetal2SpecOutputs{
		Diffuse:    diffuseImg,
		Specular:   specularImg,
		Glossiness: glossImg,
	}
	report := TexMetal2SpecReport{
		Width:            w,
		Height:           h,
		Prefix:           cfg.prefix,
		DielectricF0:     tm2sRound6(f0),
		UsedORM:          usedORM,
		PackGlossInAlpha: cfg.packGlossInAlpha,
		MeanGlossiness:   tm2sRound6(sumGloss / n),
		MeanSpecLuma:     tm2sRound6(sumSpecLuma / n),
	}
	return outputs, report, nil
}

// TexMetal2SpecFiles loads input PBR Metallic/Roughness (or ORM) images from disk,
// converts them to Specular/Glossiness maps, and writes diffuse, specular, and
// glossiness PNGs into outDir.
func TexMetal2SpecFiles(basePath, metalPath, roughPath, ormPath, outDir string, opts TexMetal2SpecOptions) (TexMetal2SpecReport, error) {
	if strings.TrimSpace(basePath) == "" {
		return TexMetal2SpecReport{}, fmt.Errorf("media: basecolor path is empty")
	}
	if strings.TrimSpace(outDir) == "" {
		return TexMetal2SpecReport{}, fmt.Errorf("media: output directory is empty")
	}
	cfg, err := tm2sResolveOptions(opts)
	if err != nil {
		return TexMetal2SpecReport{}, err
	}

	baseImg, err := tm2sDecodeImage(basePath)
	if err != nil {
		return TexMetal2SpecReport{}, err
	}

	var metalImg, roughImg, ormImg image.Image
	if strings.TrimSpace(metalPath) != "" {
		metalImg, err = tm2sDecodeImage(metalPath)
		if err != nil {
			return TexMetal2SpecReport{}, err
		}
	}
	if strings.TrimSpace(roughPath) != "" {
		roughImg, err = tm2sDecodeImage(roughPath)
		if err != nil {
			return TexMetal2SpecReport{}, err
		}
	}
	if strings.TrimSpace(ormPath) != "" {
		ormImg, err = tm2sDecodeImage(ormPath)
		if err != nil {
			return TexMetal2SpecReport{}, err
		}
	}

	outputs, report, err := TexMetal2Spec(baseImg, metalImg, roughImg, ormImg, opts)
	if err != nil {
		return TexMetal2SpecReport{}, err
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return TexMetal2SpecReport{}, fmt.Errorf("media: mkdir %s: %w", outDir, err)
	}

	namePrefix := tm2sFilePrefix(cfg.prefix)
	diffusePath := filepath.Join(outDir, namePrefix+"diffuse.png")
	specularPath := filepath.Join(outDir, namePrefix+"specular.png")
	glossPath := filepath.Join(outDir, namePrefix+"glossiness.png")

	if err := mediaexr.WritePNG(diffusePath, outputs.Diffuse); err != nil {
		return TexMetal2SpecReport{}, err
	}
	if err := mediaexr.WritePNG(specularPath, outputs.Specular); err != nil {
		return TexMetal2SpecReport{}, err
	}
	if err := mediaexr.WritePNG(glossPath, outputs.Glossiness); err != nil {
		return TexMetal2SpecReport{}, err
	}

	report.Files = []string{diffusePath, specularPath, glossPath}
	return report, nil
}

func tm2sResolveOptions(opts TexMetal2SpecOptions) (tm2sResolved, error) {
	if !tm2sFiniteInRange(opts.DielectricF0, 0, 1) {
		return tm2sResolved{}, fmt.Errorf("media: dielectric f0 must be in [0, 1], got %v", opts.DielectricF0)
	}
	if !tm2sFiniteInRange(opts.DefaultMetallic, 0, 1) {
		return tm2sResolved{}, fmt.Errorf("media: default metallic must be in [0, 1], got %v", opts.DefaultMetallic)
	}
	if !tm2sFiniteInRange(opts.DefaultRoughness, 0, 1) {
		return tm2sResolved{}, fmt.Errorf("media: default roughness must be in [0, 1], got %v", opts.DefaultRoughness)
	}
	prefix := strings.TrimSpace(opts.Prefix)
	if prefix != "" {
		if strings.ContainsAny(prefix, "/\\") || prefix == "." || prefix == ".." {
			return tm2sResolved{}, fmt.Errorf("media: invalid prefix %q", opts.Prefix)
		}
	}
	return tm2sResolved{
		f0:               opts.DielectricF0,
		defaultMetallic:  opts.DefaultMetallic,
		defaultRoughness: opts.DefaultRoughness,
		packGlossInAlpha: opts.PackGlossInAlpha,
		prefix:           prefix,
	}, nil
}

func tm2sFilePrefix(prefix string) string {
	if prefix == "" {
		return ""
	}
	if strings.HasSuffix(prefix, "_") || strings.HasSuffix(prefix, "-") {
		return prefix
	}
	return prefix + "_"
}

func tm2sDecodeImage(path string) (image.Image, error) {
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

func tm2sSampleLuma(src *image.NRGBA, dstW, dstH int) []float64 {
	return tm2sSampleScalar(src, dstW, dstH, func(pix []uint8, off int) float64 {
		r := float64(pix[off+0]) / 255.0
		g := float64(pix[off+1]) / 255.0
		b := float64(pix[off+2]) / 255.0
		return 0.2126*r + 0.7152*g + 0.0722*b
	})
}

func tm2sSampleChannel(src *image.NRGBA, ch, dstW, dstH int) []float64 {
	return tm2sSampleScalar(src, dstW, dstH, func(pix []uint8, off int) float64 {
		return float64(pix[off+ch]) / 255.0
	})
}

func tm2sSampleScalar(src *image.NRGBA, dstW, dstH int, read func(pix []uint8, off int) float64) []float64 {
	out := make([]float64, dstW*dstH)
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	if sw == dstW && sh == dstH {
		for y := range dstH {
			sRow := y * src.Stride
			dRow := y * dstW
			for x := range dstW {
				out[dRow+x] = tm2sClamp01(read(src.Pix, sRow+x*4))
			}
		}
		return out
	}

	scaleX := float64(sw) / float64(dstW)
	scaleY := float64(sh) / float64(dstH)
	maxX := float64(sw - 1)
	maxY := float64(sh - 1)

	for y := range dstH {
		fy := (float64(y)+0.5)*scaleY - 0.5
		if fy < 0 {
			fy = 0
		} else if fy > maxY {
			fy = maxY
		}
		y0 := int(math.Floor(fy))
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		ty := fy - float64(y0)
		row0 := y0 * src.Stride
		row1 := y1 * src.Stride
		dRow := y * dstW

		for x := range dstW {
			fx := (float64(x)+0.5)*scaleX - 0.5
			if fx < 0 {
				fx = 0
			} else if fx > maxX {
				fx = maxX
			}
			x0 := int(math.Floor(fx))
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			tx := fx - float64(x0)

			v00 := read(src.Pix, row0+x0*4)
			v10 := read(src.Pix, row0+x1*4)
			v01 := read(src.Pix, row1+x0*4)
			v11 := read(src.Pix, row1+x1*4)

			top := v00*(1.0-tx) + v10*tx
			bot := v01*(1.0-tx) + v11*tx
			out[dRow+x] = tm2sClamp01(top*(1.0-ty) + bot*ty)
		}
	}
	return out
}

func tm2sSRGBToLinear(c float64) float64 {
	c = tm2sClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tm2sLinearToSRGB(c float64) float64 {
	c = tm2sClamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tm2sClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tm2sQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tm2sClamp01(v) * 255.0))
}

func tm2sFiniteInRange(v, lo, hi float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && v >= lo && v <= hi
}

func tm2sRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
