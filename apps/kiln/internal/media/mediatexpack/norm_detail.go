package mediatexpack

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
)

// NormDetailBlendMode names a mathematical tangent-space normal blending operator.
type NormDetailBlendMode string

const (
	NormDetailRNM      NormDetailBlendMode = "rnm"
	NormDetailWhiteout NormDetailBlendMode = "whiteout"
	NormDetailUDN      NormDetailBlendMode = "udn"
	NormDetailLinear   NormDetailBlendMode = "linear"
)

// NormDetailBlendModes returns all supported normal blend modes in deterministic order.
func NormDetailBlendModes() []NormDetailBlendMode {
	return []NormDetailBlendMode{
		NormDetailRNM,
		NormDetailWhiteout,
		NormDetailUDN,
		NormDetailLinear,
	}
}

// ParseNormDetailBlendMode parses a tangent-space normal blend mode name.
func ParseNormDetailBlendMode(s string) (NormDetailBlendMode, error) {
	m := NormDetailBlendMode(strings.ToLower(strings.TrimSpace(s)))
	switch m {
	case NormDetailRNM,
		NormDetailWhiteout,
		NormDetailUDN,
		NormDetailLinear:
		return m, nil
	default:
		return "", fmt.Errorf("unknown blend mode %q (want rnm, whiteout, udn or linear)", s)
	}
}

// NormDetailOptions configures CombineDetailNormal and CombineDetailNormalFile.
// Use DefaultNormDetailOptions when overriding Strength to 0; a bare zero-value
// NormDetailOptions{} applies defaults (Mode=rnm, Strength=1.0, ScaleX=4.0, ScaleY=4.0).
type NormDetailOptions struct {
	Mode          NormDetailBlendMode
	Strength      float64
	StrengthSet   bool
	ScaleX        float64
	ScaleY        float64
	OffsetX       float64
	OffsetY       float64
	Mask          image.Image
	MaskPath      string
	DirectXBase   bool
	DirectXDetail bool
	DirectXOut    bool
}

// DefaultNormDetailOptions returns detail normal combining options with defaults set.
func DefaultNormDetailOptions() NormDetailOptions {
	return NormDetailOptions{
		Mode:        NormDetailRNM,
		Strength:    1.0,
		StrengthSet: true,
		ScaleX:      4.0,
		ScaleY:      4.0,
	}
}

// NormDetailReport summarizes a completed detail normal-map combine pass.
type NormDetailReport struct {
	Base                    string  `json:"base,omitempty"`
	Detail                  string  `json:"detail,omitempty"`
	Mask                    string  `json:"mask,omitempty"`
	Output                  string  `json:"output,omitempty"`
	BaseWidth               int     `json:"baseWidth"`
	BaseHeight              int     `json:"baseHeight"`
	DetailWidth             int     `json:"detailWidth"`
	DetailHeight            int     `json:"detailHeight"`
	Mode                    string  `json:"mode"`
	Strength                float64 `json:"strength"`
	ScaleX                  float64 `json:"scaleX"`
	ScaleY                  float64 `json:"scaleY"`
	OffsetX                 float64 `json:"offsetX"`
	OffsetY                 float64 `json:"offsetY"`
	MeanAngularDeviationDeg float64 `json:"meanAngularDeviationDeg"`
	MaxAngularDeviationDeg  float64 `json:"maxAngularDeviationDeg"`
}

type nrmdVec3 struct {
	x, y, z float64
}

type nrmdResolved struct {
	mode          NormDetailBlendMode
	strength      float64
	scaleX        float64
	scaleY        float64
	offsetX       float64
	offsetY       float64
	directXBase   bool
	directXDetail bool
	directXOut    bool
}

// CombineDetailNormal tiles and blends a tangent-space micro-detail normal map
// onto a base tangent-space normal map, preserving base alpha.
func CombineDetailNormal(baseImg, detailImg image.Image, opts NormDetailOptions) (*image.NRGBA, NormDetailReport, error) {
	if baseImg == nil {
		return nil, NormDetailReport{}, fmt.Errorf("media: base normal image is nil")
	}
	if detailImg == nil {
		return nil, NormDetailReport{}, fmt.Errorf("media: detail normal image is nil")
	}

	base := InternalToNRGBA(baseImg)
	bw, bh := base.Bounds().Dx(), base.Bounds().Dy()
	if bw <= 0 || bh <= 0 {
		return nil, NormDetailReport{}, fmt.Errorf("media: base normal image is empty")
	}

	detail := InternalToNRGBA(detailImg)
	dw, dh := detail.Bounds().Dx(), detail.Bounds().Dy()
	if dw <= 0 || dh <= 0 {
		return nil, NormDetailReport{}, fmt.Errorf("media: detail normal image is empty")
	}

	cfg, err := nrmdResolveOptions(opts)
	if err != nil {
		return nil, NormDetailReport{}, err
	}

	var mask *image.NRGBA
	if opts.Mask != nil {
		mask = InternalToNRGBA(opts.Mask)
		if mask.Bounds().Dx() <= 0 || mask.Bounds().Dy() <= 0 {
			return nil, NormDetailReport{}, fmt.Errorf("media: mask image is empty")
		}
	}

	out := image.NewNRGBA(image.Rect(0, 0, bw, bh))
	invBW := 1.0 / float64(bw)
	invBH := 1.0 / float64(bh)
	radToDeg := 180.0 / math.Pi

	var sumDeg float64
	var maxDeg float64
	for y := range bh {
		v := (float64(y) + 0.5) * invBH
		dv := v*cfg.scaleY + cfg.offsetY
		bRow := y * base.Stride
		oRow := y * out.Stride

		for x := range bw {
			u := (float64(x) + 0.5) * invBW
			du := u*cfg.scaleX + cfg.offsetX

			bOff := bRow + x*4
			n1 := nrmdDecodeNormal(base.Pix[bOff+0], base.Pix[bOff+1], base.Pix[bOff+2], cfg.directXBase)
			n2Raw := nrmdSampleDetail(detail, du, dv, cfg.directXDetail)

			w := cfg.strength
			if mask != nil {
				w *= nrmdSampleMask(mask, x, y, bw, bh, u, v)
			}

			n2 := nrmdScaleDetail(n2Raw, w)
			combined := nrmdBlend(cfg.mode, n1, n2)

			dot := n1.x*combined.x + n1.y*combined.y + n1.z*combined.z
			if dot < -1.0 {
				dot = -1.0
			} else if dot > 1.0 {
				dot = 1.0
			}
			deg := math.Acos(dot) * radToDeg
			sumDeg += deg
			if deg > maxDeg {
				maxDeg = deg
			}

			outY := combined.y
			if cfg.directXOut {
				outY = -outY
			}
			oOff := oRow + x*4
			out.Pix[oOff+0] = nrmdToU8(combined.x*0.5 + 0.5)
			out.Pix[oOff+1] = nrmdToU8(outY*0.5 + 0.5)
			out.Pix[oOff+2] = nrmdToU8(combined.z*0.5 + 0.5)
			out.Pix[oOff+3] = base.Pix[bOff+3]
		}
	}

	report := NormDetailReport{
		BaseWidth:               bw,
		BaseHeight:              bh,
		DetailWidth:             dw,
		DetailHeight:            dh,
		Mode:                    string(cfg.mode),
		Strength:                cfg.strength,
		ScaleX:                  cfg.scaleX,
		ScaleY:                  cfg.scaleY,
		OffsetX:                 cfg.offsetX,
		OffsetY:                 cfg.offsetY,
		MeanAngularDeviationDeg: nrmdRound6(sumDeg / float64(bw*bh)),
		MaxAngularDeviationDeg:  nrmdRound6(maxDeg),
	}
	return out, report, nil
}

// CombineDetailNormalFile loads basePath, detailPath (and optional opts.MaskPath),
// runs CombineDetailNormal, and atomically writes the combined normal map PNG to outPath.
func CombineDetailNormalFile(basePath, detailPath, outPath string, opts NormDetailOptions) (NormDetailReport, error) {
	if strings.TrimSpace(basePath) == "" {
		return NormDetailReport{}, fmt.Errorf("media: base normal path is empty")
	}
	if strings.TrimSpace(detailPath) == "" {
		return NormDetailReport{}, fmt.Errorf("media: detail normal path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return NormDetailReport{}, fmt.Errorf("media: output path is empty")
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return NormDetailReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}
	if _, err := nrmdResolveOptions(opts); err != nil {
		return NormDetailReport{}, err
	}

	baseImg, err := nrmdDecodeFile(basePath)
	if err != nil {
		return NormDetailReport{}, err
	}
	detailImg, err := nrmdDecodeFile(detailPath)
	if err != nil {
		return NormDetailReport{}, err
	}

	runOpts := opts
	if runOpts.Mask == nil && strings.TrimSpace(runOpts.MaskPath) != "" {
		maskImg, err := nrmdDecodeFile(runOpts.MaskPath)
		if err != nil {
			return NormDetailReport{}, err
		}
		runOpts.Mask = maskImg
	}

	out, report, err := CombineDetailNormal(baseImg, detailImg, runOpts)
	if err != nil {
		return NormDetailReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return NormDetailReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, out); err != nil {
		return NormDetailReport{}, err
	}

	report.Base = basePath
	report.Detail = detailPath
	report.Mask = strings.TrimSpace(opts.MaskPath)
	report.Output = outPath
	return report, nil
}

func nrmdResolveOptions(opts NormDetailOptions) (nrmdResolved, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = NormDetailRNM
	} else {
		var err error
		mode, err = ParseNormDetailBlendMode(string(mode))
		if err != nil {
			return nrmdResolved{}, fmt.Errorf("media: %w", err)
		}
	}

	strength := opts.Strength
	if !opts.StrengthSet && strength == 0 {
		strength = 1.0
	}
	if math.IsNaN(strength) || math.IsInf(strength, 0) || strength < 0 {
		return nrmdResolved{}, fmt.Errorf("media: strength must be >= 0, got %v", strength)
	}

	scaleX := opts.ScaleX
	if scaleX == 0 {
		scaleX = 4.0
	}
	if math.IsNaN(scaleX) || math.IsInf(scaleX, 0) || scaleX <= 0 {
		return nrmdResolved{}, fmt.Errorf("media: scale-x must be > 0, got %v", scaleX)
	}

	scaleY := opts.ScaleY
	if scaleY == 0 {
		scaleY = 4.0
	}
	if math.IsNaN(scaleY) || math.IsInf(scaleY, 0) || scaleY <= 0 {
		return nrmdResolved{}, fmt.Errorf("media: scale-y must be > 0, got %v", scaleY)
	}

	if math.IsNaN(opts.OffsetX) || math.IsInf(opts.OffsetX, 0) {
		return nrmdResolved{}, fmt.Errorf("media: offset-x must be finite, got %v", opts.OffsetX)
	}
	if math.IsNaN(opts.OffsetY) || math.IsInf(opts.OffsetY, 0) {
		return nrmdResolved{}, fmt.Errorf("media: offset-y must be finite, got %v", opts.OffsetY)
	}

	return nrmdResolved{
		mode:          mode,
		strength:      strength,
		scaleX:        scaleX,
		scaleY:        scaleY,
		offsetX:       opts.OffsetX,
		offsetY:       opts.OffsetY,
		directXBase:   opts.DirectXBase,
		directXDetail: opts.DirectXDetail,
		directXOut:    opts.DirectXOut,
	}, nil
}

func nrmdDecodeFile(path string) (image.Image, error) {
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

func nrmdDecodeNormal(r, g, b uint8, directX bool) nrmdVec3 {
	x := (float64(r)/255.0)*2.0 - 1.0
	y := (float64(g)/255.0)*2.0 - 1.0
	z := (float64(b)/255.0)*2.0 - 1.0
	if directX {
		y = -y
	}
	return nrmdNormalize(nrmdVec3{x: x, y: y, z: z})
}

func nrmdSampleDetail(img *image.NRGBA, u, v float64, directX bool) nrmdVec3 {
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

	ix0 := nrmdWrapIndex(x0, w)
	ix1 := nrmdWrapIndex(x0+1, w)
	iy0 := nrmdWrapIndex(y0, h)
	iy1 := nrmdWrapIndex(y0+1, h)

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
	if directX {
		y = -y
	}
	return nrmdNormalize(nrmdVec3{x: x, y: y, z: z})
}

func nrmdSampleMask(mask *image.NRGBA, x, y, bw, bh int, u, v float64) float64 {
	mw := mask.Bounds().Dx()
	mh := mask.Bounds().Dy()
	if mw == bw && mh == bh {
		return nrmdLumaAt(mask, x, y)
	}

	fx := u*float64(mw) - 0.5
	fy := v*float64(mh) - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := nrmdClampInt(x0, 0, mw-1)
	ix1 := nrmdClampInt(x0+1, 0, mw-1)
	iy0 := nrmdClampInt(y0, 0, mh-1)
	iy1 := nrmdClampInt(y0+1, 0, mh-1)

	v00 := nrmdLumaAt(mask, ix0, iy0)
	v10 := nrmdLumaAt(mask, ix1, iy0)
	v01 := nrmdLumaAt(mask, ix0, iy1)
	v11 := nrmdLumaAt(mask, ix1, iy1)

	top := v00 + (v10-v00)*tx
	bot := v01 + (v11-v01)*tx
	return Clamp01(top + (bot-top)*ty)
}

func nrmdLumaAt(img *image.NRGBA, x, y int) float64 {
	off := y*img.Stride + x*4
	r := float64(img.Pix[off+0]) / 255.0
	g := float64(img.Pix[off+1]) / 255.0
	b := float64(img.Pix[off+2]) / 255.0
	return Clamp01(0.2126*r + 0.7152*g + 0.0722*b)
}

func nrmdNormalize(v nrmdVec3) nrmdVec3 {
	l2 := v.x*v.x + v.y*v.y + v.z*v.z
	if l2 < 1e-12 {
		return nrmdVec3{x: 0, y: 0, z: 1}
	}
	inv := 1.0 / math.Sqrt(l2)
	return nrmdVec3{x: v.x * inv, y: v.y * inv, z: v.z * inv}
}

func nrmdScaleDetail(n nrmdVec3, strength float64) nrmdVec3 {
	if strength <= 0 {
		return nrmdVec3{x: 0, y: 0, z: 1}
	}
	z := n.z
	if z < 1e-4 {
		z = 1e-4
	}
	return nrmdNormalize(nrmdVec3{x: n.x * strength, y: n.y * strength, z: z})
}

func nrmdBlend(mode NormDetailBlendMode, n1, n2 nrmdVec3) nrmdVec3 {
	var r nrmdVec3
	switch mode {
	case NormDetailWhiteout:
		r = nrmdVec3{x: n1.x + n2.x, y: n1.y + n2.y, z: n1.z * n2.z}
	case NormDetailUDN:
		r = nrmdVec3{x: n1.x + n2.x, y: n1.y + n2.y, z: n1.z}
	case NormDetailLinear:
		r = nrmdVec3{x: n1.x + n2.x, y: n1.y + n2.y, z: n1.z + n2.z - 1.0}
	default: // NormDetailRNM
		t := nrmdVec3{x: n1.x, y: n1.y, z: n1.z + 1.0}
		u := nrmdVec3{x: -n2.x, y: -n2.y, z: n2.z}
		d := t.x*u.x + t.y*u.y + t.z*u.z
		r = nrmdVec3{
			x: t.x*d - u.x*t.z,
			y: t.y*d - u.y*t.z,
			z: t.z*d - u.z*t.z,
		}
	}
	if r.z < 1e-4 {
		r.z = 1e-4
	}
	return nrmdNormalize(r)
}

func nrmdWrapIndex(i, size int) int {
	m := i % size
	if m < 0 {
		m += size
	}
	return m
}

func nrmdClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func nrmdToU8(v float64) uint8 {
	return uint8(math.Round(Clamp01(v) * 255.0))
}

func nrmdRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
