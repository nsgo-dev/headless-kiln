package mediasprite

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
)

// ORMPreset names a game-engine PBR channel packing layout.
type ORMPreset string

const (
	// ORMPresetGLTF packs R=AO, G=Roughness, B=Metallic, A=1.0 (glTF 2.0 / Godot / Unreal).
	ORMPresetGLTF ORMPreset = "gltf"
	// ORMPresetUnityHDRP packs Unity HDRP MaskMap: R=Metallic, G=AO, B=Detail, A=Smoothness (1-Roughness).
	ORMPresetUnityHDRP ORMPreset = "unity-hdrp"
	// ORMPresetUnityURP packs Unity URP MetallicSmoothness: R=G=B=Metallic, A=Smoothness (1-Roughness).
	ORMPresetUnityURP ORMPreset = "unity-urp"
	// ORMPresetMRAO packs R=Metallic, G=Roughness, B=AO, A=1.0.
	ORMPresetMRAO ORMPreset = "mrao"
	// ORMPresetAlbedoAlpha packs RGB=Albedo, A=Alpha.
	ORMPresetAlbedoAlpha ORMPreset = "albedo-alpha"
	// ORMPresetCustom packs explicit per-channel expressions (R, G, B, A).
	ORMPresetCustom ORMPreset = "custom"
)

// ParseORMPreset parses a PBR channel packing preset name.
func ParseORMPreset(s string) (ORMPreset, error) {
	p := ORMPreset(strings.ToLower(strings.TrimSpace(s)))
	if p == "" {
		return ORMPresetGLTF, nil
	}
	switch p {
	case ORMPresetGLTF,
		ORMPresetUnityHDRP,
		ORMPresetUnityURP,
		ORMPresetMRAO,
		ORMPresetAlbedoAlpha,
		ORMPresetCustom:
		return p, nil
	default:
		return "", fmt.Errorf("unknown preset %q (want gltf, unity-hdrp, unity-urp, mrao, albedo-alpha or custom)", s)
	}
}

// ORMCustomChannel configures a single RGBA channel for ORMPresetCustom.
type ORMCustomChannel struct {
	Source   string
	Image    image.Image
	Constant float64
	Invert   bool
}

// ORMPackOptions configures PackORM.
type ORMPackOptions struct {
	Preset ORMPreset
	Width  int
	Height int

	AO         image.Image
	Roughness  image.Image
	Metallic   image.Image
	Smoothness image.Image
	HeightMap  image.Image
	Detail     image.Image
	Albedo     image.Image
	Alpha      image.Image

	// Optional labels used in ORMPackReport.Channels.
	AOSource         string
	RoughnessSource  string
	MetallicSource   string
	SmoothnessSource string
	HeightSource     string
	DetailSource     string
	AlbedoSource     string
	AlphaSource      string

	// Custom per-channel inputs used when Preset == ORMPresetCustom.
	CustomR *ORMCustomChannel
	CustomG *ORMCustomChannel
	CustomB *ORMCustomChannel
	CustomA *ORMCustomChannel
}

// ORMUnpackOptions configures UnpackORM.
type ORMUnpackOptions struct {
	Preset ORMPreset
	// EmitRoughness also emits roughness.png (inverted smoothness) for unity-hdrp and unity-urp.
	EmitRoughness bool
}

// ORMPackReport summarizes a pack or unpack operation.
type ORMPackReport struct {
	Mode     string            `json:"mode"`
	Preset   string            `json:"preset"`
	Width    int               `json:"width"`
	Height   int               `json:"height"`
	Channels map[string]string `json:"channels"`
	Outputs  []string          `json:"outputs"`
}

// ParseORMCustomExpr parses a custom channel expression:
//   - constant float in [0, 1], e.g. "0.5", "1.0"
//   - "inv:<path>" (or "inv:<float>") to invert the channel value (1 - v)
//   - "<path>" for a grayscale image file path
func ParseORMCustomExpr(expr string) (path string, constant float64, isConst bool, invert bool, err error) {
	s := strings.TrimSpace(expr)
	if s == "" {
		return "", 0, false, false, fmt.Errorf("empty channel expression")
	}
	if strings.HasPrefix(strings.ToLower(s), "inv:") {
		invert = true
		s = strings.TrimSpace(s[4:])
		if s == "" {
			return "", 0, false, false, fmt.Errorf("channel expression %q has nothing after 'inv:'", expr)
		}
	}
	if v, parseErr := strconv.ParseFloat(s, 64); parseErr == nil {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 || v > 1 {
			return "", 0, false, false, fmt.Errorf("channel constant %q must be between 0 and 1", expr)
		}
		if invert {
			v = 1.0 - v
		}
		return "", v, true, invert, nil
	}
	return s, 0, false, invert, nil
}

type ormpChannelInput struct {
	img      *image.NRGBA
	constant float64
	invert   bool
	label    string
}

// PackORM combines separate PBR texture maps into a single packed RGBA image
// according to opts.Preset, automatically bilinearly resizing mismatched input
// resolutions to the target dimensions (explicit Width/Height or largest input).
func PackORM(opts ORMPackOptions) (*image.NRGBA, ORMPackReport, error) {
	preset, err := ParseORMPreset(string(opts.Preset))
	if err != nil {
		return nil, ORMPackReport{}, fmt.Errorf("media: %w", err)
	}
	if opts.Roughness != nil && opts.Smoothness != nil {
		return nil, ORMPackReport{}, fmt.Errorf("media: roughness and smoothness cannot both be provided")
	}

	if preset == ORMPresetAlbedoAlpha {
		return ormpPackAlbedoAlpha(opts)
	}

	var ch [4]ormpChannelInput
	switch preset {
	case ORMPresetGLTF:
		ch[0] = ormpScalarInput(opts.AO, opts.AOSource, "ao", 1.0, false)
		if opts.Smoothness != nil {
			ch[1] = ormpScalarInput(opts.Smoothness, opts.SmoothnessSource, "smoothness", 0.5, true)
		} else {
			ch[1] = ormpScalarInput(opts.Roughness, opts.RoughnessSource, "roughness", 0.5, false)
		}
		ch[2] = ormpScalarInput(opts.Metallic, opts.MetallicSource, "metallic", 0.0, false)
		ch[3] = ormpConstInput(1.0)

	case ORMPresetUnityHDRP:
		ch[0] = ormpScalarInput(opts.Metallic, opts.MetallicSource, "metallic", 0.0, false)
		ch[1] = ormpScalarInput(opts.AO, opts.AOSource, "ao", 1.0, false)
		if opts.Detail != nil {
			ch[2] = ormpScalarInput(opts.Detail, opts.DetailSource, "detail", 1.0, false)
		} else if opts.HeightMap != nil {
			ch[2] = ormpScalarInput(opts.HeightMap, opts.HeightSource, "height", 1.0, false)
		} else {
			ch[2] = ormpConstInput(1.0)
		}
		if opts.Smoothness != nil {
			ch[3] = ormpScalarInput(opts.Smoothness, opts.SmoothnessSource, "smoothness", 0.5, false)
		} else if opts.Roughness != nil {
			ch[3] = ormpScalarInput(opts.Roughness, opts.RoughnessSource, "roughness", 0.5, true)
		} else {
			ch[3] = ormpConstInput(0.5)
		}

	case ORMPresetUnityURP:
		met := ormpScalarInput(opts.Metallic, opts.MetallicSource, "metallic", 0.0, false)
		ch[0] = met
		ch[1] = met
		ch[2] = met
		if opts.Smoothness != nil {
			ch[3] = ormpScalarInput(opts.Smoothness, opts.SmoothnessSource, "smoothness", 0.5, false)
		} else if opts.Roughness != nil {
			ch[3] = ormpScalarInput(opts.Roughness, opts.RoughnessSource, "roughness", 0.5, true)
		} else {
			ch[3] = ormpConstInput(0.5)
		}

	case ORMPresetMRAO:
		ch[0] = ormpScalarInput(opts.Metallic, opts.MetallicSource, "metallic", 0.0, false)
		if opts.Smoothness != nil {
			ch[1] = ormpScalarInput(opts.Smoothness, opts.SmoothnessSource, "smoothness", 0.5, true)
		} else {
			ch[1] = ormpScalarInput(opts.Roughness, opts.RoughnessSource, "roughness", 0.5, false)
		}
		ch[2] = ormpScalarInput(opts.AO, opts.AOSource, "ao", 1.0, false)
		ch[3] = ormpConstInput(1.0)

	case ORMPresetCustom:
		ch[0] = ormpCustomInput(opts.CustomR, 0.0)
		ch[1] = ormpCustomInput(opts.CustomG, 0.0)
		ch[2] = ormpCustomInput(opts.CustomB, 0.0)
		ch[3] = ormpCustomInput(opts.CustomA, 1.0)
	}

	w, h, err := ormpResolveSize(opts.Width, opts.Height, ch[0].img, ch[1].img, ch[2].img, ch[3].img)
	if err != nil {
		return nil, ORMPackReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		rowOff := y * out.Stride
		for x := range w {
			o := rowOff + x*4
			out.Pix[o+0] = ormpQuantizeU8(ormpSampleChannel(ch[0], x, y, w, h))
			out.Pix[o+1] = ormpQuantizeU8(ormpSampleChannel(ch[1], x, y, w, h))
			out.Pix[o+2] = ormpQuantizeU8(ormpSampleChannel(ch[2], x, y, w, h))
			out.Pix[o+3] = ormpQuantizeU8(ormpSampleChannel(ch[3], x, y, w, h))
		}
	}

	rep := ORMPackReport{
		Mode:   "pack",
		Preset: string(preset),
		Width:  w,
		Height: h,
		Channels: map[string]string{
			"r": ch[0].label,
			"g": ch[1].label,
			"b": ch[2].label,
			"a": ch[3].label,
		},
		Outputs: []string{},
	}
	return out, rep, nil
}

func ormpPackAlbedoAlpha(opts ORMPackOptions) (*image.NRGBA, ORMPackReport, error) {
	var albedoImg, alphaImg *image.NRGBA
	if opts.Albedo != nil {
		albedoImg = ormpToNRGBA(opts.Albedo)
	}
	if opts.Alpha != nil {
		alphaImg = ormpToNRGBA(opts.Alpha)
	}

	w, h, err := ormpResolveSize(opts.Width, opts.Height, albedoImg, alphaImg)
	if err != nil {
		return nil, ORMPackReport{}, err
	}

	alphaCh := ormpScalarInput(opts.Alpha, opts.AlphaSource, "alpha", 1.0, false)
	albedoLabel := ormpFormatConst(1.0)
	if albedoImg != nil {
		albedoLabel = ormpLabel(opts.AlbedoSource, "albedo", false)
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		rowOff := y * out.Stride
		for x := range w {
			var r, g, b float64
			if albedoImg != nil {
				r, g, b = ormpSampleRGB(albedoImg, x, y, w, h)
			} else {
				r, g, b = 1.0, 1.0, 1.0
			}
			a := ormpSampleChannel(alphaCh, x, y, w, h)
			o := rowOff + x*4
			out.Pix[o+0] = ormpQuantizeU8(r)
			out.Pix[o+1] = ormpQuantizeU8(g)
			out.Pix[o+2] = ormpQuantizeU8(b)
			out.Pix[o+3] = ormpQuantizeU8(a)
		}
	}

	rep := ORMPackReport{
		Mode:   "pack",
		Preset: string(ORMPresetAlbedoAlpha),
		Width:  w,
		Height: h,
		Channels: map[string]string{
			"rgb": albedoLabel,
			"a":   alphaCh.label,
		},
		Outputs: []string{},
	}
	return out, rep, nil
}

// UnpackORM splits a packed RGBA texture into individual maps named after opts.Preset.
// It returns the map of filename -> image, the deterministic ordered slice of filenames,
// and an ORMPackReport.
func UnpackORM(img image.Image, opts ORMUnpackOptions) (map[string]*image.NRGBA, []string, ORMPackReport, error) {
	if img == nil {
		return nil, nil, ORMPackReport{}, fmt.Errorf("media: input image is nil")
	}
	preset, err := ParseORMPreset(string(opts.Preset))
	if err != nil {
		return nil, nil, ORMPackReport{}, fmt.Errorf("media: %w", err)
	}
	src := ormpToNRGBA(img)
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, nil, ORMPackReport{}, fmt.Errorf("media: input image is empty")
	}

	images := make(map[string]*image.NRGBA)
	var order []string
	channels := make(map[string]string)

	addGray := func(key, filename string, chIdx int, invert bool) {
		images[filename] = ormpExtractGray(src, chIdx, invert)
		order = append(order, filename)
		channels[key] = filename
	}

	switch preset {
	case ORMPresetGLTF:
		addGray("r", "ao.png", 0, false)
		addGray("g", "roughness.png", 1, false)
		addGray("b", "metallic.png", 2, false)

	case ORMPresetUnityHDRP:
		addGray("r", "metallic.png", 0, false)
		addGray("g", "ao.png", 1, false)
		addGray("b", "detail.png", 2, false)
		addGray("a", "smoothness.png", 3, false)
		if opts.EmitRoughness {
			addGray("roughness", "roughness.png", 3, true)
		}

	case ORMPresetUnityURP:
		addGray("r", "metallic.png", 0, false)
		addGray("a", "smoothness.png", 3, false)
		if opts.EmitRoughness {
			addGray("roughness", "roughness.png", 3, true)
		}

	case ORMPresetMRAO:
		addGray("r", "metallic.png", 0, false)
		addGray("g", "roughness.png", 1, false)
		addGray("b", "ao.png", 2, false)

	case ORMPresetAlbedoAlpha:
		images["albedo.png"] = ormpExtractRGB(src)
		order = append(order, "albedo.png")
		channels["rgb"] = "albedo.png"
		addGray("a", "alpha.png", 3, false)

	case ORMPresetCustom:
		addGray("r", "r.png", 0, false)
		addGray("g", "g.png", 1, false)
		addGray("b", "b.png", 2, false)
		addGray("a", "a.png", 3, false)
	}

	rep := ORMPackReport{
		Mode:     "unpack",
		Preset:   string(preset),
		Width:    w,
		Height:   h,
		Channels: channels,
		Outputs:  append([]string(nil), order...),
	}
	return images, order, rep, nil
}

func ormpScalarInput(img image.Image, srcLabel, fallbackName string, def float64, invert bool) ormpChannelInput {
	if img == nil {
		return ormpConstInput(def)
	}
	return ormpChannelInput{
		img:    ormpToNRGBA(img),
		invert: invert,
		label:  ormpLabel(srcLabel, fallbackName, invert),
	}
}

func ormpConstInput(v float64) ormpChannelInput {
	return ormpChannelInput{
		constant: ormpClamp01(v),
		label:    ormpFormatConst(v),
	}
}

func ormpCustomInput(cc *ORMCustomChannel, def float64) ormpChannelInput {
	if cc == nil {
		return ormpConstInput(def)
	}
	if cc.Image == nil {
		lbl := strings.TrimSpace(cc.Source)
		if lbl == "" {
			lbl = ormpFormatConst(cc.Constant)
		}
		return ormpChannelInput{
			constant: ormpClamp01(cc.Constant),
			label:    lbl,
		}
	}
	lbl := strings.TrimSpace(cc.Source)
	if lbl == "" {
		lbl = ormpLabel("", "custom", cc.Invert)
	}
	return ormpChannelInput{
		img:    ormpToNRGBA(cc.Image),
		invert: cc.Invert,
		label:  lbl,
	}
}

func ormpLabel(src, fallback string, invert bool) string {
	s := strings.TrimSpace(src)
	if s == "" {
		s = fallback
	}
	if invert {
		return "inv:" + s
	}
	return s
}

func ormpFormatConst(v float64) string {
	return strconv.FormatFloat(ormpClamp01(v), 'f', -1, 64)
}

func ormpResolveSize(reqW, reqH int, imgs ...*image.NRGBA) (int, int, error) {
	if reqW < 0 || reqH < 0 {
		return 0, 0, fmt.Errorf("media: target size must be positive, got %dx%d", reqW, reqH)
	}
	if (reqW > 0 && reqH == 0) || (reqW == 0 && reqH > 0) {
		return 0, 0, fmt.Errorf("media: both width and height must be positive, got %dx%d", reqW, reqH)
	}
	if reqW > 0 && reqH > 0 {
		return reqW, reqH, nil
	}
	maxW, maxH := 0, 0
	for _, img := range imgs {
		if img == nil {
			continue
		}
		b := img.Bounds()
		if b.Dx() > maxW {
			maxW = b.Dx()
		}
		if b.Dy() > maxH {
			maxH = b.Dy()
		}
	}
	if maxW <= 0 || maxH <= 0 {
		return 0, 0, fmt.Errorf("media: no input images and no target size specified")
	}
	return maxW, maxH, nil
}

func ormpToNRGBA(img image.Image) *image.NRGBA {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if nrgba, ok := img.(*image.NRGBA); ok && b.Min.X == 0 && b.Min.Y == 0 {
		return nrgba
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			out.SetNRGBA(x, y, color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA))
		}
	}
	return out
}

func ormpPixelLuma(img *image.NRGBA, x, y int) float64 {
	o := y*img.Stride + x*4
	r := img.Pix[o+0]
	g := img.Pix[o+1]
	b := img.Pix[o+2]
	if r == g && g == b {
		return float64(r) / 255.0
	}
	return (0.2126*float64(r) + 0.7152*float64(g) + 0.0722*float64(b)) / 255.0
}

func ormpSampleChannel(ch ormpChannelInput, x, y, dstW, dstH int) float64 {
	if ch.img == nil {
		return ch.constant
	}
	sw, sh := ch.img.Bounds().Dx(), ch.img.Bounds().Dy()
	var v float64
	if sw == dstW && sh == dstH {
		v = ormpPixelLuma(ch.img, x, y)
	} else {
		fx := (float64(x)+0.5)*float64(sw)/float64(dstW) - 0.5
		fy := (float64(y)+0.5)*float64(sh)/float64(dstH) - 0.5
		x0, x1, tx := ormpBilinearCoord(fx, sw)
		y0, y1, ty := ormpBilinearCoord(fy, sh)
		v00 := ormpPixelLuma(ch.img, x0, y0)
		v10 := ormpPixelLuma(ch.img, x1, y0)
		v01 := ormpPixelLuma(ch.img, x0, y1)
		v11 := ormpPixelLuma(ch.img, x1, y1)
		top := v00*(1-tx) + v10*tx
		bot := v01*(1-tx) + v11*tx
		v = top*(1-ty) + bot*ty
	}
	if ch.invert {
		v = 1.0 - v
	}
	return ormpClamp01(v)
}

func ormpSampleRGB(img *image.NRGBA, x, y, dstW, dstH int) (float64, float64, float64) {
	sw, sh := img.Bounds().Dx(), img.Bounds().Dy()
	if sw == dstW && sh == dstH {
		o := y*img.Stride + x*4
		return float64(img.Pix[o+0]) / 255.0,
			float64(img.Pix[o+1]) / 255.0,
			float64(img.Pix[o+2]) / 255.0
	}
	fx := (float64(x)+0.5)*float64(sw)/float64(dstW) - 0.5
	fy := (float64(y)+0.5)*float64(sh)/float64(dstH) - 0.5
	x0, x1, tx := ormpBilinearCoord(fx, sw)
	y0, y1, ty := ormpBilinearCoord(fy, sh)

	o00 := y0*img.Stride + x0*4
	o10 := y0*img.Stride + x1*4
	o01 := y1*img.Stride + x0*4
	o11 := y1*img.Stride + x1*4

	interp := func(c int) float64 {
		c00 := float64(img.Pix[o00+c]) / 255.0
		c10 := float64(img.Pix[o10+c]) / 255.0
		c01 := float64(img.Pix[o01+c]) / 255.0
		c11 := float64(img.Pix[o11+c]) / 255.0
		top := c00*(1-tx) + c10*tx
		bot := c01*(1-tx) + c11*tx
		return ormpClamp01(top*(1-ty) + bot*ty)
	}
	return interp(0), interp(1), interp(2)
}

func ormpBilinearCoord(f float64, n int) (i0, i1 int, t float64) {
	if n <= 1 {
		return 0, 0, 0
	}
	if f <= 0 {
		return 0, 0, 0
	}
	maxF := float64(n - 1)
	if f >= maxF {
		return n - 1, n - 1, 0
	}
	i0 = int(math.Floor(f))
	i1 = i0 + 1
	if i1 >= n {
		i1 = n - 1
	}
	t = f - float64(i0)
	return i0, i1, t
}

func ormpExtractGray(src *image.NRGBA, chIdx int, invert bool) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		so := y * src.Stride
		do := y * out.Stride
		for x := range w {
			v := src.Pix[so+x*4+chIdx]
			if invert {
				v = 255 - v
			}
			out.Pix[do+x*4+0] = v
			out.Pix[do+x*4+1] = v
			out.Pix[do+x*4+2] = v
			out.Pix[do+x*4+3] = 255
		}
	}
	return out
}

func ormpExtractRGB(src *image.NRGBA) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		so := y * src.Stride
		do := y * out.Stride
		for x := range w {
			out.Pix[do+x*4+0] = src.Pix[so+x*4+0]
			out.Pix[do+x*4+1] = src.Pix[so+x*4+1]
			out.Pix[do+x*4+2] = src.Pix[so+x*4+2]
			out.Pix[do+x*4+3] = 255
		}
	}
	return out
}

func ormpClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func ormpQuantizeU8(v float64) uint8 {
	return uint8(math.Round(ormpClamp01(v) * 255.0))
}
