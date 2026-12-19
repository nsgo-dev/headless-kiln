package mediatexpixelscale

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported modes and channel layouts for PackTexORM and UnpackTexORM.
const (
	TexORMModePack   = "pack"
	TexORMModeUnpack = "unpack"

	TexORMLayoutORM       = "orm"
	TexORMLayoutMRA       = "mra"
	TexORMLayoutUnityMask = "unity-mask"
)

const (
	tormDefaultDim = 256
	tormMaxDim     = 16384
)

// TexORMPackOptions configures PackTexORM.
// Use DefaultTexORMPackOptions when overriding constant fallback values to zero
// (such as AOVal: 0, RoughnessVal: 0, or HeightVal: 0); a bare zero-value
// TexORMPackOptions{} uses AO=1.0, Roughness=0.5, Metallic=0.0, Height=1.0,
// and the "orm" layout.
type TexORMPackOptions struct {
	Layout          string
	AO              image.Image
	Roughness       image.Image
	Metallic        image.Image
	Height          image.Image
	AOVal           float64
	AOValSet        bool
	RoughnessVal    float64
	RoughnessValSet bool
	MetallicVal     float64
	MetallicValSet  bool
	HeightVal       float64
	HeightValSet    bool
	InvertRoughness bool
	Width           int
	HeightPx        int
}

// DefaultTexORMPackOptions returns TexORMPackOptions with all defaults explicitly set.
func DefaultTexORMPackOptions() TexORMPackOptions {
	return TexORMPackOptions{
		Layout:          TexORMLayoutORM,
		AOVal:           1.0,
		AOValSet:        true,
		RoughnessVal:    0.5,
		RoughnessValSet: true,
		MetallicVal:     0.0,
		MetallicValSet:  true,
		HeightVal:       1.0,
		HeightValSet:    true,
	}
}

// TexORMPackFileOptions configures PackTexORMFile.
type TexORMPackFileOptions struct {
	Layout          string
	AOPath          string
	RoughnessPath   string
	MetallicPath    string
	HeightPath      string
	AOVal           float64
	AOValSet        bool
	RoughnessVal    float64
	RoughnessValSet bool
	MetallicVal     float64
	MetallicValSet  bool
	HeightVal       float64
	HeightValSet    bool
	InvertRoughness bool
	Width           int
	HeightPx        int
	OutPath         string
}

// TexORMPackReport summarizes a completed PBR channel packing pass.
type TexORMPackReport struct {
	Mode            string   `json:"mode"`
	Layout          string   `json:"layout"`
	Width           int      `json:"width"`
	Height          int      `json:"height"`
	InvertRoughness bool     `json:"invertRoughness,omitempty"`
	MeanAO          float64  `json:"meanAO"`
	MeanRoughness   float64  `json:"meanRoughness"`
	MeanMetallic    float64  `json:"meanMetallic"`
	MeanHeight      float64  `json:"meanHeight"`
	Output          string   `json:"output,omitempty"`
	Files           []string `json:"files,omitempty"`
}

// TexORMUnpackReport summarizes a completed PBR channel unpacking pass.
type TexORMUnpackReport struct {
	Mode            string   `json:"mode"`
	Layout          string   `json:"layout"`
	Width           int      `json:"width"`
	Height          int      `json:"height"`
	InvertRoughness bool     `json:"invertRoughness,omitempty"`
	MeanAO          float64  `json:"meanAO"`
	MeanRoughness   float64  `json:"meanRoughness"`
	MeanMetallic    float64  `json:"meanMetallic"`
	MeanHeight      float64  `json:"meanHeight"`
	Input           string   `json:"input,omitempty"`
	OutDir          string   `json:"outDir,omitempty"`
	Files           []string `json:"files,omitempty"`
}

type tormResolvedPack struct {
	layout          string
	ao              *image.NRGBA
	roughness       *image.NRGBA
	metallic        *image.NRGBA
	height          *image.NRGBA
	aoVal           float64
	roughnessVal    float64
	metallicVal     float64
	heightVal       float64
	invertRoughness bool
	width           int
	heightPx        int
}

// ParseTexORMMode validates and normalizes a texormpack operation mode.
func ParseTexORMMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return TexORMModePack, nil
	}
	switch m {
	case TexORMModePack, TexORMModeUnpack:
		return m, nil
	default:
		return "", fmt.Errorf("unknown mode %q (want pack or unpack)", raw)
	}
}

// ParseTexORMLayout validates and normalizes a PBR packed texture layout.
func ParseTexORMLayout(raw string) (string, error) {
	l := strings.ToLower(strings.TrimSpace(raw))
	if l == "" {
		return TexORMLayoutORM, nil
	}
	switch l {
	case TexORMLayoutORM, TexORMLayoutMRA, TexORMLayoutUnityMask:
		return l, nil
	default:
		return "", fmt.Errorf("unknown layout %q (want orm, mra or unity-mask)", raw)
	}
}

// PackTexORM packs Ambient Occlusion, Roughness/Smoothness, Metallic, and optional
// Height/Detail/Alpha maps (or constant scalar defaults) into a single game-engine
// packed NRGBA texture according to the selected layout.
func PackTexORM(opts TexORMPackOptions) (*image.NRGBA, TexORMPackReport, error) {
	cfg, err := tormResolvePackOptions(opts)
	if err != nil {
		return nil, TexORMPackReport{}, err
	}

	w, h := cfg.width, cfg.heightPx
	aoBuf := tormSampleChannel(cfg.ao, cfg.aoVal, w, h)
	roughBuf := tormSampleChannel(cfg.roughness, cfg.roughnessVal, w, h)
	metalBuf := tormSampleChannel(cfg.metallic, cfg.metallicVal, w, h)
	heightBuf := tormSampleChannel(cfg.height, cfg.heightVal, w, h)

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var sumAO, sumRough, sumMetal, sumHeight uint64

	total := w * h
	for i := range total {
		aoU8 := aoBuf[i]
		roughU8 := roughBuf[i]
		if cfg.invertRoughness {
			roughU8 = 255 - roughU8
		}
		metalU8 := metalBuf[i]
		heightU8 := heightBuf[i]

		sumAO += uint64(aoU8)
		sumRough += uint64(roughU8)
		sumMetal += uint64(metalU8)
		sumHeight += uint64(heightU8)

		off := i * 4
		switch cfg.layout {
		case TexORMLayoutORM:
			out.Pix[off+0] = aoU8
			out.Pix[off+1] = roughU8
			out.Pix[off+2] = metalU8
			out.Pix[off+3] = heightU8
		case TexORMLayoutMRA:
			out.Pix[off+0] = metalU8
			out.Pix[off+1] = roughU8
			out.Pix[off+2] = aoU8
			out.Pix[off+3] = heightU8
		case TexORMLayoutUnityMask:
			out.Pix[off+0] = metalU8
			out.Pix[off+1] = aoU8
			out.Pix[off+2] = heightU8
			out.Pix[off+3] = 255 - roughU8
		}
	}

	denom := float64(total) * 255.0
	report := TexORMPackReport{
		Mode:            TexORMModePack,
		Layout:          cfg.layout,
		Width:           w,
		Height:          h,
		InvertRoughness: cfg.invertRoughness,
		MeanAO:          tormRound6(float64(sumAO) / denom),
		MeanRoughness:   tormRound6(float64(sumRough) / denom),
		MeanMetallic:    tormRound6(float64(sumMetal) / denom),
		MeanHeight:      tormRound6(float64(sumHeight) / denom),
	}
	return out, report, nil
}

// PackTexORMFile decodes any provided input texture paths, packs them via PackTexORM,
// and atomically writes the packed PNG to opts.OutPath.
func PackTexORMFile(opts TexORMPackFileOptions) (TexORMPackReport, error) {
	if strings.TrimSpace(opts.OutPath) == "" {
		return TexORMPackReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := ParseTexORMLayout(opts.Layout); err != nil {
		return TexORMPackReport{}, fmt.Errorf("media: %w", err)
	}

	packOpts := TexORMPackOptions{
		Layout:          opts.Layout,
		AOVal:           opts.AOVal,
		AOValSet:        opts.AOValSet,
		RoughnessVal:    opts.RoughnessVal,
		RoughnessValSet: opts.RoughnessValSet,
		MetallicVal:     opts.MetallicVal,
		MetallicValSet:  opts.MetallicValSet,
		HeightVal:       opts.HeightVal,
		HeightValSet:    opts.HeightValSet,
		InvertRoughness: opts.InvertRoughness,
		Width:           opts.Width,
		HeightPx:        opts.HeightPx,
	}

	var err error
	if strings.TrimSpace(opts.AOPath) != "" {
		if packOpts.AO, err = tormDecodeFile(opts.AOPath); err != nil {
			return TexORMPackReport{}, err
		}
	}
	if strings.TrimSpace(opts.RoughnessPath) != "" {
		if packOpts.Roughness, err = tormDecodeFile(opts.RoughnessPath); err != nil {
			return TexORMPackReport{}, err
		}
	}
	if strings.TrimSpace(opts.MetallicPath) != "" {
		if packOpts.Metallic, err = tormDecodeFile(opts.MetallicPath); err != nil {
			return TexORMPackReport{}, err
		}
	}
	if strings.TrimSpace(opts.HeightPath) != "" {
		if packOpts.Height, err = tormDecodeFile(opts.HeightPath); err != nil {
			return TexORMPackReport{}, err
		}
	}

	packed, report, err := PackTexORM(packOpts)
	if err != nil {
		return TexORMPackReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(opts.OutPath), 0o755); err != nil {
		return TexORMPackReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(opts.OutPath), err)
	}
	if err := mediaexr.WritePNG(opts.OutPath, packed); err != nil {
		return TexORMPackReport{}, err
	}

	report.Output = opts.OutPath
	report.Files = []string{opts.OutPath}
	return report, nil
}

// UnpackTexORM splits a single packed PBR texture into separate grayscale NRGBA images
// keyed by channel name ("ao", "roughness", "metallic", "height", and "smoothness" for unity-mask).
func UnpackTexORM(src image.Image, layout string, invertRoughness bool) (map[string]*image.NRGBA, TexORMUnpackReport, error) {
	if src == nil {
		return nil, TexORMUnpackReport{}, fmt.Errorf("media: input image is nil")
	}
	resolvedLayout, err := ParseTexORMLayout(layout)
	if err != nil {
		return nil, TexORMUnpackReport{}, fmt.Errorf("media: %w", err)
	}

	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexORMUnpackReport{}, fmt.Errorf("media: input image is empty")
	}

	rect := image.Rect(0, 0, w, h)
	aoImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	metalImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)
	var smoothImg *image.NRGBA
	if resolvedLayout == TexORMLayoutUnityMask {
		smoothImg = image.NewNRGBA(rect)
	}

	var sumAO, sumRough, sumMetal, sumHeight uint64

	for y := range h {
		sRow := y * in.Stride
		dRow := y * aoImg.Stride
		for x := range w {
			sOff := sRow + x*4
			r := in.Pix[sOff+0]
			g := in.Pix[sOff+1]
			b := in.Pix[sOff+2]
			a := in.Pix[sOff+3]

			var aoU8, roughU8, metalU8, heightU8, smoothU8 uint8
			switch resolvedLayout {
			case TexORMLayoutORM:
				aoU8 = r
				roughU8 = g
				metalU8 = b
				heightU8 = a
				if invertRoughness {
					roughU8 = 255 - roughU8
				}
			case TexORMLayoutMRA:
				metalU8 = r
				roughU8 = g
				aoU8 = b
				heightU8 = a
				if invertRoughness {
					roughU8 = 255 - roughU8
				}
			case TexORMLayoutUnityMask:
				metalU8 = r
				aoU8 = g
				heightU8 = b
				smoothU8 = a
				roughU8 = 255 - a
				if invertRoughness {
					roughU8 = a
					smoothU8 = 255 - a
				}
			}

			sumAO += uint64(aoU8)
			sumRough += uint64(roughU8)
			sumMetal += uint64(metalU8)
			sumHeight += uint64(heightU8)

			dOff := dRow + x*4
			tormWriteGray(aoImg, dOff, aoU8)
			tormWriteGray(roughImg, dOff, roughU8)
			tormWriteGray(metalImg, dOff, metalU8)
			tormWriteGray(heightImg, dOff, heightU8)
			if smoothImg != nil {
				tormWriteGray(smoothImg, dOff, smoothU8)
			}
		}
	}

	channels := map[string]*image.NRGBA{
		"ao":        aoImg,
		"roughness": roughImg,
		"metallic":  metalImg,
		"height":    heightImg,
	}
	if smoothImg != nil {
		channels["smoothness"] = smoothImg
	}

	denom := float64(w*h) * 255.0
	report := TexORMUnpackReport{
		Mode:            TexORMModeUnpack,
		Layout:          resolvedLayout,
		Width:           w,
		Height:          h,
		InvertRoughness: invertRoughness,
		MeanAO:          tormRound6(float64(sumAO) / denom),
		MeanRoughness:   tormRound6(float64(sumRough) / denom),
		MeanMetallic:    tormRound6(float64(sumMetal) / denom),
		MeanHeight:      tormRound6(float64(sumHeight) / denom),
	}
	return channels, report, nil
}

// UnpackTexORMFile decodes a packed PBR texture from inPath, unpacks its channels
// via UnpackTexORM, and writes each grayscale channel PNG atomically into outDir.
func UnpackTexORMFile(inPath, outDir, layout string, invertRoughness bool) (TexORMUnpackReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexORMUnpackReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outDir) == "" {
		return TexORMUnpackReport{}, fmt.Errorf("media: output directory is empty")
	}
	if _, err := ParseTexORMLayout(layout); err != nil {
		return TexORMUnpackReport{}, fmt.Errorf("media: %w", err)
	}

	src, err := tormDecodeFile(inPath)
	if err != nil {
		return TexORMUnpackReport{}, err
	}

	channels, report, err := UnpackTexORM(src, layout, invertRoughness)
	if err != nil {
		return TexORMUnpackReport{}, err
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return TexORMUnpackReport{}, fmt.Errorf("media: mkdir %s: %w", outDir, err)
	}

	keys := make([]string, 0, len(channels))
	for k := range channels {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	files := make([]string, 0, len(keys))
	for _, k := range keys {
		outPath := filepath.Join(outDir, k+".png")
		if err := mediaexr.WritePNG(outPath, channels[k]); err != nil {
			return TexORMUnpackReport{}, err
		}
		files = append(files, outPath)
	}

	report.Input = inPath
	report.OutDir = outDir
	report.Files = files
	return report, nil
}

func tormResolvePackOptions(opts TexORMPackOptions) (tormResolvedPack, error) {
	layout, err := ParseTexORMLayout(opts.Layout)
	if err != nil {
		return tormResolvedPack{}, fmt.Errorf("media: %w", err)
	}

	aoVal := opts.AOVal
	if !opts.AOValSet && aoVal == 0 {
		aoVal = 1.0
	}
	if err := tormCheckRange("ao-val", aoVal, 0.0, 1.0); err != nil {
		return tormResolvedPack{}, err
	}

	roughVal := opts.RoughnessVal
	if !opts.RoughnessValSet && roughVal == 0 {
		roughVal = 0.5
	}
	if err := tormCheckRange("roughness-val", roughVal, 0.0, 1.0); err != nil {
		return tormResolvedPack{}, err
	}

	metalVal := opts.MetallicVal
	if err := tormCheckRange("metallic-val", metalVal, 0.0, 1.0); err != nil {
		return tormResolvedPack{}, err
	}

	heightVal := opts.HeightVal
	if !opts.HeightValSet && heightVal == 0 {
		heightVal = 1.0
	}
	if err := tormCheckRange("height-val", heightVal, 0.0, 1.0); err != nil {
		return tormResolvedPack{}, err
	}

	if opts.Width < 0 || opts.Width > tormMaxDim {
		return tormResolvedPack{}, fmt.Errorf("media: width must be between 0 and %d, got %d", tormMaxDim, opts.Width)
	}
	if opts.HeightPx < 0 || opts.HeightPx > tormMaxDim {
		return tormResolvedPack{}, fmt.Errorf("media: height-px must be between 0 and %d, got %d", tormMaxDim, opts.HeightPx)
	}

	var maxW, maxH int
	var aoImg, roughImg, metalImg, heightImg *image.NRGBA
	if opts.AO != nil {
		aoImg, err = tormNormalizeInput("ao", opts.AO)
		if err != nil {
			return tormResolvedPack{}, err
		}
		maxW = max(maxW, aoImg.Bounds().Dx())
		maxH = max(maxH, aoImg.Bounds().Dy())
	}
	if opts.Roughness != nil {
		roughImg, err = tormNormalizeInput("roughness", opts.Roughness)
		if err != nil {
			return tormResolvedPack{}, err
		}
		maxW = max(maxW, roughImg.Bounds().Dx())
		maxH = max(maxH, roughImg.Bounds().Dy())
	}
	if opts.Metallic != nil {
		metalImg, err = tormNormalizeInput("metallic", opts.Metallic)
		if err != nil {
			return tormResolvedPack{}, err
		}
		maxW = max(maxW, metalImg.Bounds().Dx())
		maxH = max(maxH, metalImg.Bounds().Dy())
	}
	if opts.Height != nil {
		heightImg, err = tormNormalizeInput("height", opts.Height)
		if err != nil {
			return tormResolvedPack{}, err
		}
		maxW = max(maxW, heightImg.Bounds().Dx())
		maxH = max(maxH, heightImg.Bounds().Dy())
	}

	outW := opts.Width
	outH := opts.HeightPx
	if outW == 0 {
		if maxW > 0 {
			outW = maxW
		} else if outH > 0 {
			outW = outH
		} else {
			outW = tormDefaultDim
		}
	}
	if outH == 0 {
		if maxH > 0 {
			outH = maxH
		} else if opts.Width > 0 {
			outH = opts.Width
		} else {
			outH = tormDefaultDim
		}
	}

	return tormResolvedPack{
		layout:          layout,
		ao:              aoImg,
		roughness:       roughImg,
		metallic:        metalImg,
		height:          heightImg,
		aoVal:           aoVal,
		roughnessVal:    roughVal,
		metallicVal:     metalVal,
		heightVal:       heightVal,
		invertRoughness: opts.InvertRoughness,
		width:           outW,
		heightPx:        outH,
	}, nil
}

func tormNormalizeInput(name string, src image.Image) (*image.NRGBA, error) {
	in := mediatexpack.InternalToNRGBA(src)
	if in.Bounds().Dx() <= 0 || in.Bounds().Dy() <= 0 {
		return nil, fmt.Errorf("media: %s input image is empty", name)
	}
	return in, nil
}

func tormSampleChannel(src *image.NRGBA, fallback float64, dstW, dstH int) []uint8 {
	out := make([]uint8, dstW*dstH)
	if src == nil {
		v := mediatexpack.QuantizeU8(mediatexpack.Clamp01(fallback))
		for i := range out {
			out[i] = v
		}
		return out
	}

	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	if sw == dstW && sh == dstH {
		for y := range dstH {
			sRow := y * src.Stride
			dRow := y * dstW
			for x := range dstW {
				off := sRow + x*4
				out[dRow+x] = tormPixelLumaU8(src.Pix[off+0], src.Pix[off+1], src.Pix[off+2])
			}
		}
		return out
	}

	// Bilinear resampling from (sw, sh) to (dstW, dstH) using pixel-center mapping.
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

			v00 := tormPixelLumaF64(src.Pix, row0+x0*4)
			v10 := tormPixelLumaF64(src.Pix, row0+x1*4)
			v01 := tormPixelLumaF64(src.Pix, row1+x0*4)
			v11 := tormPixelLumaF64(src.Pix, row1+x1*4)

			top := v00 + (v10-v00)*tx
			bot := v01 + (v11-v01)*tx
			val := top + (bot-top)*ty
			out[dRow+x] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(val))
		}
	}
	return out
}

func tormPixelLumaU8(r, g, b uint8) uint8 {
	if r == g && g == b {
		return r
	}
	luma := (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
	return mediatexpack.QuantizeU8(mediatexpack.Clamp01(luma))
}

func tormPixelLumaF64(pix []uint8, off int) float64 {
	r, g, b := pix[off+0], pix[off+1], pix[off+2]
	if r == g && g == b {
		return float64(r) / 255.0
	}
	return (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
}

func tormWriteGray(dst *image.NRGBA, off int, v uint8) {
	dst.Pix[off+0] = v
	dst.Pix[off+1] = v
	dst.Pix[off+2] = v
	dst.Pix[off+3] = 255
}

func tormDecodeFile(path string) (image.Image, error) {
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

func tormCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tormRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
