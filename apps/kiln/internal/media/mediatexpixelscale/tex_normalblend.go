package mediatexpixelscale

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported tangent-space normal blending methods for BlendTexNormals.
const (
	TexNormalBlendMethodRNM      = "rnm"
	TexNormalBlendMethodWhiteout = "whiteout"
	TexNormalBlendMethodUDN      = "udn"
	TexNormalBlendMethodLinear   = "linear"
	// TexNormalBlendMethodAdditive adds the detail's offset from the flat normal to the base, where linear averages the two and so flattens both.
	TexNormalBlendMethodAdditive = "additive"
)

// TexNormalBlendOptions configures BlendTexNormals and BlendTexNormalsFile.
// Use DefaultTexNormalBlendOptions when overriding BaseStrength or DetailStrength to 0;
// a bare zero-value TexNormalBlendOptions{} defaults Method to "rnm", BaseStrength and
// DetailStrength to 1.0, and DetailTile to 1.0.
type TexNormalBlendOptions struct {
	Method            string
	BaseStrength      float64
	BaseStrengthSet   bool
	DetailStrength    float64
	DetailStrengthSet bool
	DetailTile        float64
	// DetailTileX and DetailTileY replace DetailTile along one axis when they are not 0.
	DetailTileX, DetailTileY float64
	// DetailOffsetX and DetailOffsetY move the detail map, as fractions of one repeat.
	DetailOffsetX, DetailOffsetY float64
	// PreserveAlpha keeps the base map's alpha instead of writing an opaque image.
	PreserveAlpha bool
	FlipBaseY     bool
	FlipDetailY   bool
	FlipOutY      bool
	MaskPath      string
}

// DefaultTexNormalBlendOptions returns normal blending options with all defaults explicitly set.
func DefaultTexNormalBlendOptions() TexNormalBlendOptions {
	return TexNormalBlendOptions{
		Method:            TexNormalBlendMethodRNM,
		BaseStrength:      1.0,
		BaseStrengthSet:   true,
		DetailStrength:    1.0,
		DetailStrengthSet: true,
		DetailTile:        1.0,
	}
}

// TexNormalBlendReport summarizes a completed tangent-space normal map blend pass.
type TexNormalBlendReport struct {
	Base           string  `json:"base,omitempty"`
	Detail         string  `json:"detail,omitempty"`
	Mask           string  `json:"mask,omitempty"`
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Method         string  `json:"method"`
	BaseStrength   float64 `json:"baseStrength"`
	DetailStrength float64 `json:"detailStrength"`
	DetailTile     float64 `json:"detailTile"`
	DetailTileX    float64 `json:"detailTileX,omitempty"`
	DetailTileY    float64 `json:"detailTileY,omitempty"`
	DetailOffsetX  float64 `json:"detailOffsetX,omitempty"`
	DetailOffsetY  float64 `json:"detailOffsetY,omitempty"`
	MeanZ          float64 `json:"meanZ"`
	MeanTiltDeg    float64 `json:"meanTiltDeg"`
}

type tnblVec3 struct {
	x, y, z float64
}

type tnblResolved struct {
	method         string
	baseStrength   float64
	detailStrength float64
	detailTile     [2]float64
	detailOffset   [2]float64
	preserveAlpha  bool
	flipBaseY      bool
	flipDetailY    bool
	flipOutY       bool
}

// ParseTexNormalBlendMethod validates and normalizes a tangent-space normal blend method name.
func ParseTexNormalBlendMethod(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return TexNormalBlendMethodRNM, nil
	}
	switch m {
	case TexNormalBlendMethodRNM,
		TexNormalBlendMethodWhiteout,
		TexNormalBlendMethodUDN,
		TexNormalBlendMethodLinear,
		TexNormalBlendMethodAdditive:
		return m, nil
	default:
		return "", fmt.Errorf("unknown normal blend method %q (want rnm, whiteout, udn, additive or linear)", raw)
	}
}

// BlendTexNormals combines a macro base tangent-space normal map and a micro detail
// tangent-space normal map using the configured blend operator, optional UV tiling,
// optional grayscale blend mask, and OpenGL/DirectX green-channel flips.
func BlendTexNormals(base, detail, mask image.Image, opts TexNormalBlendOptions) (*image.NRGBA, TexNormalBlendReport, error) {
	if base == nil {
		return nil, TexNormalBlendReport{}, fmt.Errorf("media: base normal image is nil")
	}
	if detail == nil {
		return nil, TexNormalBlendReport{}, fmt.Errorf("media: detail normal image is nil")
	}

	baseImg := mediatexpack.InternalToNRGBA(base)
	bw, bh := baseImg.Bounds().Dx(), baseImg.Bounds().Dy()
	if bw <= 0 || bh <= 0 {
		return nil, TexNormalBlendReport{}, fmt.Errorf("media: base normal image is empty")
	}

	detailImg := mediatexpack.InternalToNRGBA(detail)
	dw, dh := detailImg.Bounds().Dx(), detailImg.Bounds().Dy()
	if dw <= 0 || dh <= 0 {
		return nil, TexNormalBlendReport{}, fmt.Errorf("media: detail normal image is empty")
	}

	cfg, err := tnblResolveOptions(opts)
	if err != nil {
		return nil, TexNormalBlendReport{}, err
	}

	var maskImg *image.NRGBA
	if mask != nil {
		maskImg = mediatexpack.InternalToNRGBA(mask)
		if maskImg.Bounds().Dx() <= 0 || maskImg.Bounds().Dy() <= 0 {
			return nil, TexNormalBlendReport{}, fmt.Errorf("media: mask image is empty")
		}
	}

	out := image.NewNRGBA(image.Rect(0, 0, bw, bh))
	invBW := 1.0 / float64(bw)
	invBH := 1.0 / float64(bh)
	radToDeg := 180.0 / math.Pi

	var sumZ float64
	var sumTiltDeg float64

	for y := range bh {
		v := (float64(y) + 0.5) * invBH
		dv := v*cfg.detailTile[1] + cfg.detailOffset[1]
		bRow := y * baseImg.Stride
		oRow := y * out.Stride

		for x := range bw {
			u := (float64(x) + 0.5) * invBW
			du := u*cfg.detailTile[0] + cfg.detailOffset[0]

			bOff := bRow + x*4
			bn := tnblDecodeNormal(baseImg.Pix[bOff+0], baseImg.Pix[bOff+1], baseImg.Pix[bOff+2], cfg.flipBaseY)
			bn = tnblScaleNormal(bn, cfg.baseStrength)

			maskWeight := 1.0
			if maskImg != nil {
				maskWeight = tnblSampleMask(maskImg, x, y, bw, bh, u, v)
			}

			var combined tnblVec3
			if cfg.detailStrength <= 0 || maskWeight <= 0 {
				combined = bn
			} else {
				dnRaw := tnblSampleDetail(detailImg, du, dv, cfg.flipDetailY)
				if cfg.method == TexNormalBlendMethodLinear {
					dn := tnblScaleNormal(dnRaw, cfg.detailStrength)
					combined = tnblBlendLinear(bn, dn, 0.5*maskWeight)
				} else {
					dn := tnblScaleNormal(dnRaw, cfg.detailStrength*maskWeight)
					combined = tnblBlend(cfg.method, bn, dn)
				}
			}

			zClamped := combined.z
			if zClamped < -1.0 {
				zClamped = -1.0
			} else if zClamped > 1.0 {
				zClamped = 1.0
			}
			sumZ += combined.z
			sumTiltDeg += math.Acos(zClamped) * radToDeg

			outY := combined.y
			if cfg.flipOutY {
				outY = -outY
			}
			oOff := oRow + x*4
			out.Pix[oOff+0] = tnblToU8(combined.x*0.5 + 0.5)
			out.Pix[oOff+1] = tnblToU8(outY*0.5 + 0.5)
			out.Pix[oOff+2] = tnblToU8(combined.z*0.5 + 0.5)
			out.Pix[oOff+3] = 255
			if cfg.preserveAlpha {
				out.Pix[oOff+3] = baseImg.Pix[bOff+3]
			}
		}
	}

	count := float64(bw * bh)
	report := TexNormalBlendReport{
		Width:          bw,
		Height:         bh,
		Method:         cfg.method,
		BaseStrength:   cfg.baseStrength,
		DetailStrength: cfg.detailStrength,
		DetailTile:     cfg.detailTile[0],
		DetailOffsetX:  cfg.detailOffset[0],
		DetailOffsetY:  cfg.detailOffset[1],
		MeanZ:          tnblRound6(sumZ / count),
		MeanTiltDeg:    tnblRound6(sumTiltDeg / count),
	}
	if cfg.detailTile[0] != cfg.detailTile[1] {
		report.DetailTileX, report.DetailTileY = cfg.detailTile[0], cfg.detailTile[1]
	}
	return out, report, nil
}

// BlendTexNormalsFile loads basePath, detailPath (and optional opts.MaskPath), runs
// BlendTexNormals, and atomically writes the blended normal map PNG to outPath.
func BlendTexNormalsFile(basePath, detailPath, outPath string, opts TexNormalBlendOptions) (TexNormalBlendReport, error) {
	if strings.TrimSpace(basePath) == "" {
		return TexNormalBlendReport{}, fmt.Errorf("media: base normal path is empty")
	}
	if strings.TrimSpace(detailPath) == "" {
		return TexNormalBlendReport{}, fmt.Errorf("media: detail normal path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexNormalBlendReport{}, fmt.Errorf("media: output path is empty")
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexNormalBlendReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}
	if _, err := tnblResolveOptions(opts); err != nil {
		return TexNormalBlendReport{}, err
	}

	baseImg, err := tnblDecodeFile(basePath)
	if err != nil {
		return TexNormalBlendReport{}, err
	}
	detailImg, err := tnblDecodeFile(detailPath)
	if err != nil {
		return TexNormalBlendReport{}, err
	}

	var maskImg image.Image
	maskPath := strings.TrimSpace(opts.MaskPath)
	if maskPath != "" {
		maskImg, err = tnblDecodeFile(maskPath)
		if err != nil {
			return TexNormalBlendReport{}, err
		}
	}

	out, report, err := BlendTexNormals(baseImg, detailImg, maskImg, opts)
	if err != nil {
		return TexNormalBlendReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexNormalBlendReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, out); err != nil {
		return TexNormalBlendReport{}, err
	}

	report.Base = basePath
	report.Detail = detailPath
	report.Mask = maskPath
	report.Output = outPath
	return report, nil
}

func tnblResolveOptions(opts TexNormalBlendOptions) (tnblResolved, error) {
	method, err := ParseTexNormalBlendMethod(opts.Method)
	if err != nil {
		return tnblResolved{}, fmt.Errorf("media: %w", err)
	}

	baseStrength := opts.BaseStrength
	if !opts.BaseStrengthSet && baseStrength == 0 {
		baseStrength = 1.0
	}
	if err := tnblCheckRange("base-strength", baseStrength, 0.0, 4.0); err != nil {
		return tnblResolved{}, err
	}

	detailStrength := opts.DetailStrength
	if !opts.DetailStrengthSet && detailStrength == 0 {
		detailStrength = 1.0
	}
	if math.IsNaN(detailStrength) || math.IsInf(detailStrength, 0) || detailStrength < 0 {
		return tnblResolved{}, fmt.Errorf("media: detail-strength must be >= 0, got %v", detailStrength)
	}

	detailTile := opts.DetailTile
	if detailTile == 0 {
		detailTile = 1.0
	}
	if math.IsNaN(detailTile) || math.IsInf(detailTile, 0) || detailTile <= 0 {
		return tnblResolved{}, fmt.Errorf("media: detail-tile must be > 0, got %v", detailTile)
	}
	tile := [2]float64{detailTile, detailTile}
	for i, v := range []float64{opts.DetailTileX, opts.DetailTileY} {
		if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
			return tnblResolved{}, fmt.Errorf("media: detail-tile along one axis must be > 0, got %v", v)
		}
		if v > 0 {
			tile[i] = v
		}
	}
	offset := [2]float64{opts.DetailOffsetX, opts.DetailOffsetY}
	for _, v := range offset {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return tnblResolved{}, fmt.Errorf("media: detail offset must be finite, got %v", v)
		}
	}

	return tnblResolved{
		method:         method,
		baseStrength:   baseStrength,
		detailStrength: detailStrength,
		detailTile:     tile,
		detailOffset:   offset,
		preserveAlpha:  opts.PreserveAlpha,
		flipBaseY:      opts.FlipBaseY,
		flipDetailY:    opts.FlipDetailY,
		flipOutY:       opts.FlipOutY,
	}, nil
}

func tnblCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tnblDecodeFile(path string) (image.Image, error) {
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

func tnblDecodeNormal(r, g, b uint8, flipY bool) tnblVec3 {
	x := (float64(r)/255.0)*2.0 - 1.0
	y := (float64(g)/255.0)*2.0 - 1.0
	z := (float64(b)/255.0)*2.0 - 1.0
	if flipY {
		y = -y
	}
	if z < 1e-4 {
		z = 1e-4
	}
	return tnblNormalize(tnblVec3{x: x, y: y, z: z})
}

func tnblSampleDetail(img *image.NRGBA, u, v float64, flipY bool) tnblVec3 {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()

	wu := u - math.Floor(u)
	wv := v - math.Floor(v)

	fx := wu*float64(w) - 0.5
	fy := wv*float64(h) - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tnblWrapIndex(x0, w)
	ix1 := tnblWrapIndex(x0+1, w)
	iy0 := tnblWrapIndex(y0, h)
	iy1 := tnblWrapIndex(y0+1, h)

	o00 := iy0*img.Stride + ix0*4
	o10 := iy0*img.Stride + ix1*4
	o01 := iy1*img.Stride + ix0*4
	o11 := iy1*img.Stride + ix1*4

	w00 := (1.0 - tx) * (1.0 - ty)
	w10 := tx * (1.0 - ty)
	w01 := (1.0 - tx) * ty
	w11 := tx * ty

	r := (w00*float64(img.Pix[o00+0]) + w10*float64(img.Pix[o10+0]) + w01*float64(img.Pix[o01+0]) + w11*float64(img.Pix[o11+0])) / 255.0
	g := (w00*float64(img.Pix[o00+1]) + w10*float64(img.Pix[o10+1]) + w01*float64(img.Pix[o01+1]) + w11*float64(img.Pix[o11+1])) / 255.0
	b := (w00*float64(img.Pix[o00+2]) + w10*float64(img.Pix[o10+2]) + w01*float64(img.Pix[o01+2]) + w11*float64(img.Pix[o11+2])) / 255.0

	x := r*2.0 - 1.0
	y := g*2.0 - 1.0
	z := b*2.0 - 1.0
	if flipY {
		y = -y
	}
	if z < 1e-4 {
		z = 1e-4
	}
	return tnblNormalize(tnblVec3{x: x, y: y, z: z})
}

func tnblSampleMask(mask *image.NRGBA, x, y, bw, bh int, u, v float64) float64 {
	mw := mask.Bounds().Dx()
	mh := mask.Bounds().Dy()
	if mw == bw && mh == bh {
		return tnblLumaAt(mask, x, y)
	}

	fx := u*float64(mw) - 0.5
	fy := v*float64(mh) - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tnblClampInt(x0, 0, mw-1)
	ix1 := tnblClampInt(x0+1, 0, mw-1)
	iy0 := tnblClampInt(y0, 0, mh-1)
	iy1 := tnblClampInt(y0+1, 0, mh-1)

	v00 := tnblLumaAt(mask, ix0, iy0)
	v10 := tnblLumaAt(mask, ix1, iy0)
	v01 := tnblLumaAt(mask, ix0, iy1)
	v11 := tnblLumaAt(mask, ix1, iy1)

	top := v00 + (v10-v00)*tx
	bot := v01 + (v11-v01)*tx
	return mediatexpack.Clamp01(top + (bot-top)*ty)
}

func tnblLumaAt(img *image.NRGBA, x, y int) float64 {
	off := y*img.Stride + x*4
	r := float64(img.Pix[off+0]) / 255.0
	g := float64(img.Pix[off+1]) / 255.0
	b := float64(img.Pix[off+2]) / 255.0
	return mediatexpack.Clamp01(0.2126*r + 0.7152*g + 0.0722*b)
}

func tnblScaleNormal(n tnblVec3, strength float64) tnblVec3 {
	if strength <= 0 {
		return tnblVec3{x: 0, y: 0, z: 1}
	}
	z := n.z
	if z < 1e-4 {
		z = 1e-4
	}
	return tnblNormalize(tnblVec3{x: n.x * strength, y: n.y * strength, z: z})
}

func tnblBlend(method string, b, d tnblVec3) tnblVec3 {
	var r tnblVec3
	switch method {
	case TexNormalBlendMethodWhiteout:
		r = tnblVec3{x: b.x + d.x, y: b.y + d.y, z: b.z * d.z}
	case TexNormalBlendMethodUDN:
		r = tnblVec3{x: b.x + d.x, y: b.y + d.y, z: b.z}
	case TexNormalBlendMethodAdditive:
		r = tnblVec3{x: b.x + d.x, y: b.y + d.y, z: b.z + d.z - 1.0}
	default: // TexNormalBlendMethodRNM
		t := tnblVec3{x: b.x, y: b.y, z: b.z + 1.0}
		u := tnblVec3{x: -d.x, y: -d.y, z: d.z}
		dot := t.x*u.x + t.y*u.y + t.z*u.z
		r = tnblVec3{
			x: t.x*dot - u.x*t.z,
			y: t.y*dot - u.y*t.z,
			z: t.z*dot - u.z*t.z,
		}
	}
	if r.z < 1e-4 {
		r.z = 1e-4
	}
	return tnblNormalize(r)
}

func tnblBlendLinear(b, d tnblVec3, weight float64) tnblVec3 {
	w := mediatexpack.Clamp01(weight)
	r := tnblVec3{
		x: b.x*(1.0-w) + d.x*w,
		y: b.y*(1.0-w) + d.y*w,
		z: b.z*(1.0-w) + d.z*w,
	}
	if r.z < 1e-4 {
		r.z = 1e-4
	}
	return tnblNormalize(r)
}

func tnblNormalize(v tnblVec3) tnblVec3 {
	l2 := v.x*v.x + v.y*v.y + v.z*v.z
	if l2 < 1e-12 {
		return tnblVec3{x: 0, y: 0, z: 1}
	}
	inv := 1.0 / math.Sqrt(l2)
	return tnblVec3{x: v.x * inv, y: v.y * inv, z: v.z * inv}
}

func tnblWrapIndex(i, size int) int {
	m := i % size
	if m < 0 {
		m += size
	}
	return m
}

func tnblClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tnblToU8(v float64) uint8 {
	return uint8(math.Round(mediatexpack.Clamp01(v) * 255.0))
}

func tnblRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
