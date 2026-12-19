package mediatexpack

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexChannelRemapOptions configures TexChannel and TexChannelFile.
// Empty R, G, B, A fields default to the corresponding Swizzle character when
// Swizzle is set, or to identity ("r", "g", "b", "a") otherwise.
type TexChannelRemapOptions struct {
	R       string
	G       string
	B       string
	A       string
	Swizzle string
	Invert  string
}

// DefaultTexChannelRemapOptions returns identity channel remapping options.
func DefaultTexChannelRemapOptions() TexChannelRemapOptions {
	return TexChannelRemapOptions{}
}

// TexChannelRemapReport summarizes a completed RGBA channel remapping pass.
type TexChannelRemapReport struct {
	Input    string     `json:"input,omitempty"`
	Output   string     `json:"output,omitempty"`
	Width    int        `json:"width"`
	Height   int        `json:"height"`
	R        string     `json:"r"`
	G        string     `json:"g"`
	B        string     `json:"b"`
	A        string     `json:"a"`
	MeanRGBA [4]float64 `json:"meanRgba"`
}

type tchxExprKind uint8

const (
	tchxSrcR tchxExprKind = iota
	tchxSrcG
	tchxSrcB
	tchxSrcA
	tchxSrcLuma
	tchxSrcAvg
	tchxSrcMin
	tchxSrcMax
	tchxConst
)

type tchxExpr struct {
	kind      tchxExprKind
	invert    bool
	val       float64
	constU8   uint8
	canonical string
}

type tchxResolved struct {
	exprs [4]tchxExpr
}

// ValidateTexChannelRemapOptions validates all expressions, swizzle, and invert flags in opts.
func ValidateTexChannelRemapOptions(opts TexChannelRemapOptions) error {
	_, err := tchxResolveOptions(opts)
	return err
}

// TexChannel remaps RGBA channels of img according to opts and returns a
// deterministic *image.NRGBA along with summary statistics.
func TexChannel(img image.Image, opts TexChannelRemapOptions) (*image.NRGBA, TexChannelRemapReport, error) {
	if img == nil {
		return nil, TexChannelRemapReport{}, fmt.Errorf("media: input image is nil")
	}
	in := InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexChannelRemapReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tchxResolveOptions(opts)
	if err != nil {
		return nil, TexChannelRemapReport{}, err
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	var sums [4]uint64

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4
			sr := in.Pix[sOff+0]
			sg := in.Pix[sOff+1]
			sb := in.Pix[sOff+2]
			sa := in.Pix[sOff+3]

			dr := tchxEvalExpr(cfg.exprs[0], sr, sg, sb, sa)
			dg := tchxEvalExpr(cfg.exprs[1], sr, sg, sb, sa)
			db := tchxEvalExpr(cfg.exprs[2], sr, sg, sb, sa)
			da := tchxEvalExpr(cfg.exprs[3], sr, sg, sb, sa)

			out.Pix[dOff+0] = dr
			out.Pix[dOff+1] = dg
			out.Pix[dOff+2] = db
			out.Pix[dOff+3] = da

			sums[0] += uint64(dr)
			sums[1] += uint64(dg)
			sums[2] += uint64(db)
			sums[3] += uint64(da)
		}
	}

	denom := float64(w*h) * 255.0
	report := TexChannelRemapReport{
		Width:  w,
		Height: h,
		R:      cfg.exprs[0].canonical,
		G:      cfg.exprs[1].canonical,
		B:      cfg.exprs[2].canonical,
		A:      cfg.exprs[3].canonical,
		MeanRGBA: [4]float64{
			tchxRound6(float64(sums[0]) / denom),
			tchxRound6(float64(sums[1]) / denom),
			tchxRound6(float64(sums[2]) / denom),
			tchxRound6(float64(sums[3]) / denom),
		},
	}
	return out, report, nil
}

// TexChannelFile reads an image from inPath, applies TexChannel, and writes
// the resulting PNG to outPath.
func TexChannelFile(inPath, outPath string, opts TexChannelRemapOptions) (TexChannelRemapReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexChannelRemapReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexChannelRemapReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tchxResolveOptions(opts); err != nil {
		return TexChannelRemapReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	if ext != ".png" {
		return TexChannelRemapReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexChannelRemapReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexChannelRemapReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexChannel(src, opts)
	if err != nil {
		return TexChannelRemapReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexChannelRemapReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexChannelRemapReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tchxResolveOptions(opts TexChannelRemapOptions) (tchxResolved, error) {
	raw := [4]string{"r", "g", "b", "a"}

	if strings.TrimSpace(opts.Swizzle) != "" {
		sw, err := tchxParseSwizzle(opts.Swizzle)
		if err != nil {
			return tchxResolved{}, err
		}
		raw = sw
	}

	overrides := [4]string{opts.R, opts.G, opts.B, opts.A}
	names := [4]string{"r", "g", "b", "a"}
	for i := range 4 {
		if strings.TrimSpace(overrides[i]) != "" {
			raw[i] = overrides[i]
		}
	}

	invertMask, err := tchxParseInvert(opts.Invert)
	if err != nil {
		return tchxResolved{}, err
	}

	var res tchxResolved
	for i := range 4 {
		expr, err := tchxParseExpr(raw[i])
		if err != nil {
			return tchxResolved{}, fmt.Errorf("media: invalid %s channel expression %q: %w", names[i], raw[i], err)
		}
		if invertMask[i] {
			expr = tchxFlipExpr(expr)
		}
		res.exprs[i] = expr
	}
	return res, nil
}

func tchxParseSwizzle(s string) ([4]string, error) {
	norm := strings.ToLower(strings.TrimSpace(s))
	if len(norm) != 4 {
		return [4]string{}, fmt.Errorf("media: swizzle %q must be exactly 4 characters from r,g,b,a,0,1", s)
	}
	var out [4]string
	for i := range 4 {
		c := norm[i]
		switch c {
		case 'r', 'g', 'b', 'a', '0', '1':
			out[i] = string(c)
		default:
			return [4]string{}, fmt.Errorf("media: swizzle %q contains invalid character %q (allowed: r,g,b,a,0,1)", s, c)
		}
	}
	return out, nil
}

func tchxParseInvert(s string) ([4]bool, error) {
	var mask [4]bool
	norm := strings.ToLower(strings.TrimSpace(s))
	for i := range len(norm) {
		switch norm[i] {
		case 'r':
			mask[0] = true
		case 'g':
			mask[1] = true
		case 'b':
			mask[2] = true
		case 'a':
			mask[3] = true
		default:
			return [4]bool{}, fmt.Errorf("media: invert %q contains invalid channel %q (allowed: r,g,b,a)", s, norm[i])
		}
	}
	return mask, nil
}

func tchxParseExpr(raw string) (tchxExpr, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return tchxExpr{}, fmt.Errorf("empty expression")
	}

	invert := false
	if strings.HasPrefix(s, "1-") {
		invert = true
		s = strings.TrimSpace(s[2:])
	} else if strings.HasPrefix(s, "!") {
		invert = true
		s = strings.TrimSpace(s[1:])
	}
	if s == "" {
		return tchxExpr{}, fmt.Errorf("missing operand after inversion prefix")
	}

	var expr tchxExpr
	switch s {
	case "r":
		expr = tchxExpr{kind: tchxSrcR, invert: invert}
	case "g":
		expr = tchxExpr{kind: tchxSrcG, invert: invert}
	case "b":
		expr = tchxExpr{kind: tchxSrcB, invert: invert}
	case "a":
		expr = tchxExpr{kind: tchxSrcA, invert: invert}
	case "luma":
		expr = tchxExpr{kind: tchxSrcLuma, invert: invert}
	case "avg":
		expr = tchxExpr{kind: tchxSrcAvg, invert: invert}
	case "min":
		expr = tchxExpr{kind: tchxSrcMin, invert: invert}
	case "max":
		expr = tchxExpr{kind: tchxSrcMax, invert: invert}
	default:
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
			return tchxExpr{}, fmt.Errorf("unknown channel or constant %q", s)
		}
		if v < 0 || v > 1 {
			return tchxExpr{}, fmt.Errorf("constant %g out of range [0, 1]", v)
		}
		if invert {
			v = 1.0 - v
		}
		expr = tchxExpr{
			kind:    tchxConst,
			val:     v,
			constU8: tchxQuantizeU8(v * 255.0),
		}
	}
	expr.canonical = tchxFormatExpr(expr)
	return expr, nil
}

func tchxFlipExpr(e tchxExpr) tchxExpr {
	if e.kind == tchxConst {
		e.val = 1.0 - e.val
		e.constU8 = tchxQuantizeU8(e.val * 255.0)
	} else {
		e.invert = !e.invert
	}
	e.canonical = tchxFormatExpr(e)
	return e
}

func tchxFormatExpr(e tchxExpr) string {
	if e.kind == tchxConst {
		return strconv.FormatFloat(tchxRound6(e.val), 'f', -1, 64)
	}
	var name string
	switch e.kind {
	case tchxSrcR:
		name = "r"
	case tchxSrcG:
		name = "g"
	case tchxSrcB:
		name = "b"
	case tchxSrcA:
		name = "a"
	case tchxSrcLuma:
		name = "luma"
	case tchxSrcAvg:
		name = "avg"
	case tchxSrcMin:
		name = "min"
	case tchxSrcMax:
		name = "max"
	}
	if e.invert {
		return "1-" + name
	}
	return name
}

func tchxEvalExpr(e tchxExpr, sr, sg, sb, sa uint8) uint8 {
	switch e.kind {
	case tchxConst:
		return e.constU8
	case tchxSrcR:
		if e.invert {
			return 255 - sr
		}
		return sr
	case tchxSrcG:
		if e.invert {
			return 255 - sg
		}
		return sg
	case tchxSrcB:
		if e.invert {
			return 255 - sb
		}
		return sb
	case tchxSrcA:
		if e.invert {
			return 255 - sa
		}
		return sa
	case tchxSrcMin:
		m := sr
		if sg < m {
			m = sg
		}
		if sb < m {
			m = sb
		}
		if e.invert {
			return 255 - m
		}
		return m
	case tchxSrcMax:
		m := sr
		if sg > m {
			m = sg
		}
		if sb > m {
			m = sb
		}
		if e.invert {
			return 255 - m
		}
		return m
	case tchxSrcLuma:
		v := 0.2126*(float64(sr)/255.0) + 0.7152*(float64(sg)/255.0) + 0.0722*(float64(sb)/255.0)
		if e.invert {
			v = 1.0 - v
		}
		return tchxQuantizeU8(v * 255.0)
	case tchxSrcAvg:
		v := (float64(sr) + float64(sg) + float64(sb)) / (3.0 * 255.0)
		if e.invert {
			v = 1.0 - v
		}
		return tchxQuantizeU8(v * 255.0)
	default:
		return 0
	}
}

func tchxQuantizeU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

func tchxRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
