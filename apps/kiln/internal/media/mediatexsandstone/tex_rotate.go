package mediatexsandstone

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

// Supported sampling filters for TexRotate and TexRotateFile.
const (
	TexRotateFilterNearest  = "nearest"
	TexRotateFilterBilinear = "bilinear"
	TexRotateFilterBicubic  = "bicubic"
)

// Supported border sampling modes for TexRotate and TexRotateFile.
const (
	TexRotateBorderTransparent = "transparent"
	TexRotateBorderClamp       = "clamp"
	TexRotateBorderWrap        = "wrap"
)

const (
	trotDefaultPivot = 0.5
)

// TexRotateOptions configures TexRotate and TexRotateFile.
// Use DefaultTexRotateOptions when overriding PivotX or PivotY to 0; a bare
// zero-value TexRotateOptions{} defaults Filter to "bilinear", Border to
// "transparent", and PivotX/PivotY to 0.5.
type TexRotateOptions struct {
	Angle     float64
	Filter    string
	Border    string
	Expand    bool
	PivotX    float64
	PivotXSet bool
	PivotY    float64
	PivotYSet bool
	NormalMap bool
	DirectX   bool
}

// DefaultTexRotateOptions returns texture rotation options with all defaults explicitly set.
func DefaultTexRotateOptions() TexRotateOptions {
	return TexRotateOptions{
		Angle:     0,
		Filter:    TexRotateFilterBilinear,
		Border:    TexRotateBorderTransparent,
		Expand:    false,
		PivotX:    trotDefaultPivot,
		PivotXSet: true,
		PivotY:    trotDefaultPivot,
		PivotYSet: true,
		NormalMap: false,
		DirectX:   false,
	}
}

// TexRotateReport summarizes a completed arbitrary-angle texture rotation pass.
type TexRotateReport struct {
	Input     string  `json:"input,omitempty"`
	Output    string  `json:"output,omitempty"`
	SrcWidth  int     `json:"srcWidth"`
	SrcHeight int     `json:"srcHeight"`
	OutWidth  int     `json:"outWidth"`
	OutHeight int     `json:"outHeight"`
	Angle     float64 `json:"angle"`
	Filter    string  `json:"filter"`
	Border    string  `json:"border"`
	Expand    bool    `json:"expand"`
	NormalMap bool    `json:"normalMap"`
}

type trotResolved struct {
	angle     float64
	filter    string
	border    string
	expand    bool
	pivotX    float64
	pivotY    float64
	normalMap bool
	directX   bool
}

// ParseTexRotateFilter validates and normalizes a texture rotation filter name.
func ParseTexRotateFilter(raw string) (string, error) {
	f := strings.ToLower(strings.TrimSpace(raw))
	if f == "" {
		return TexRotateFilterBilinear, nil
	}
	switch f {
	case TexRotateFilterNearest, TexRotateFilterBilinear, TexRotateFilterBicubic:
		return f, nil
	default:
		return "", fmt.Errorf("media: filter must be %q, %q, or %q, got %q",
			TexRotateFilterNearest, TexRotateFilterBilinear, TexRotateFilterBicubic, raw)
	}
}

// ParseTexRotateBorder validates and normalizes a texture rotation border mode.
func ParseTexRotateBorder(raw string) (string, error) {
	b := strings.ToLower(strings.TrimSpace(raw))
	if b == "" {
		return TexRotateBorderTransparent, nil
	}
	switch b {
	case TexRotateBorderTransparent, TexRotateBorderClamp, TexRotateBorderWrap:
		return b, nil
	default:
		return "", fmt.Errorf("media: border must be %q, %q, or %q, got %q",
			TexRotateBorderTransparent, TexRotateBorderClamp, TexRotateBorderWrap, raw)
	}
}

// TexRotate rotates img clockwise by opts.Angle degrees using the configured
// filter, border mode, pivot, optional expanded canvas, and optional tangent-space
// normal vector rotation.
func TexRotate(img image.Image, opts TexRotateOptions) (*image.NRGBA, TexRotateReport, error) {
	if img == nil {
		return nil, TexRotateReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := trotResolveOptions(opts)
	if err != nil {
		return nil, TexRotateReport{}, err
	}

	src := mediatexpack.InternalToNRGBA(img)
	srcW, srcH := src.Bounds().Dx(), src.Bounds().Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, TexRotateReport{}, fmt.Errorf("media: input image is empty")
	}

	cosA, sinA := trotSinCosDeg(cfg.angle)

	srcPivotX := cfg.pivotX * float64(srcW)
	srcPivotY := cfg.pivotY * float64(srcH)

	outW, outH := srcW, srcH
	dstPivotX, dstPivotY := srcPivotX, srcPivotY

	if cfg.expand {
		corners := [4][2]float64{
			{0 - srcPivotX, 0 - srcPivotY},
			{float64(srcW) - srcPivotX, 0 - srcPivotY},
			{0 - srcPivotX, float64(srcH) - srcPivotY},
			{float64(srcW) - srcPivotX, float64(srcH) - srcPivotY},
		}
		minX, maxX := math.Inf(1), math.Inf(-1)
		minY, maxY := math.Inf(1), math.Inf(-1)
		for _, c := range corners {
			rx := c[0]*cosA - c[1]*sinA
			ry := c[0]*sinA + c[1]*cosA
			if rx < minX {
				minX = rx
			}
			if rx > maxX {
				maxX = rx
			}
			if ry < minY {
				minY = ry
			}
			if ry > maxY {
				maxY = ry
			}
		}
		outW = max(1, int(math.Ceil(maxX-minX-1e-9)))
		outH = max(1, int(math.Ceil(maxY-minY-1e-9)))
		dstPivotX = float64(outW)*0.5 - 0.5*(minX+maxX)
		dstPivotY = float64(outH)*0.5 - 0.5*(minY+maxY)
	}

	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))
	for oy := range outH {
		dy := (float64(oy) + 0.5) - dstPivotY
		rowOff := oy * out.Stride
		for ox := range outW {
			dx := (float64(ox) + 0.5) - dstPivotX
			// Inverse clockwise rotation in screen space (+x right, +y down).
			sx := srcPivotX + dx*cosA + dy*sinA - 0.5
			sy := srcPivotY - dx*sinA + dy*cosA - 0.5

			var r, g, b, a float64
			switch cfg.filter {
			case TexRotateFilterNearest:
				r, g, b, a = trotSampleNearest(src, srcW, srcH, sx, sy, cfg.border)
			case TexRotateFilterBilinear:
				r, g, b, a = trotSampleBilinear(src, srcW, srcH, sx, sy, cfg.border)
			case TexRotateFilterBicubic:
				r, g, b, a = trotSampleBicubic(src, srcW, srcH, sx, sy, cfg.border)
			}

			if cfg.normalMap && a > 0 {
				r, g, b = trotRotateNormal(r, g, b, cosA, sinA, cfg.directX)
			}

			off := rowOff + ox*4
			out.Pix[off+0] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(r))
			out.Pix[off+1] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(g))
			out.Pix[off+2] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(b))
			out.Pix[off+3] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(a))
		}
	}

	report := TexRotateReport{
		SrcWidth:  srcW,
		SrcHeight: srcH,
		OutWidth:  outW,
		OutHeight: outH,
		Angle:     cfg.angle,
		Filter:    cfg.filter,
		Border:    cfg.border,
		Expand:    cfg.expand,
		NormalMap: cfg.normalMap,
	}
	return out, report, nil
}

// TexRotateFile reads an image from inPath, applies TexRotate, and writes
// the 8-bit RGBA PNG output to outPath.
func TexRotateFile(inPath, outPath string, opts TexRotateOptions) (TexRotateReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexRotateReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexRotateReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := trotResolveOptions(opts); err != nil {
		return TexRotateReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexRotateReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexRotateReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexRotateReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexRotate(src, opts)
	if err != nil {
		return TexRotateReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexRotateReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexRotateReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func trotResolveOptions(opts TexRotateOptions) (trotResolved, error) {
	if math.IsNaN(opts.Angle) || math.IsInf(opts.Angle, 0) {
		return trotResolved{}, fmt.Errorf("media: angle must be finite, got %v", opts.Angle)
	}
	filter, err := ParseTexRotateFilter(opts.Filter)
	if err != nil {
		return trotResolved{}, err
	}
	border, err := ParseTexRotateBorder(opts.Border)
	if err != nil {
		return trotResolved{}, err
	}

	pivotX := opts.PivotX
	if !opts.PivotXSet && pivotX == 0 {
		pivotX = trotDefaultPivot
	}
	if math.IsNaN(pivotX) || math.IsInf(pivotX, 0) || pivotX < 0 || pivotX > 1 {
		return trotResolved{}, fmt.Errorf("media: pivot-x must be in [0, 1], got %v", pivotX)
	}

	pivotY := opts.PivotY
	if !opts.PivotYSet && pivotY == 0 {
		pivotY = trotDefaultPivot
	}
	if math.IsNaN(pivotY) || math.IsInf(pivotY, 0) || pivotY < 0 || pivotY > 1 {
		return trotResolved{}, fmt.Errorf("media: pivot-y must be in [0, 1], got %v", pivotY)
	}

	return trotResolved{
		angle:     opts.Angle,
		filter:    filter,
		border:    border,
		expand:    opts.Expand,
		pivotX:    pivotX,
		pivotY:    pivotY,
		normalMap: opts.NormalMap,
		directX:   opts.DirectX,
	}, nil
}

// trotSinCosDeg returns (cos, sin) for angleDeg with exact cardinal values for
// multiples of 90 degrees so 0/90/180/270/360 rotations have zero trig drift.
func trotSinCosDeg(angleDeg float64) (cosA, sinA float64) {
	rem := math.Mod(angleDeg, 360.0)
	if rem < 0 {
		rem += 360.0
	}
	switch {
	case rem == 0 || rem == 360:
		return 1, 0
	case rem == 90:
		return 0, 1
	case rem == 180:
		return -1, 0
	case rem == 270:
		return 0, -1
	default:
		rad := rem * math.Pi / 180.0
		return math.Cos(rad), math.Sin(rad)
	}
}

func trotMod(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func trotFetch(src *image.NRGBA, w, h, x, y int, border string) (r, g, b, a float64) {
	switch border {
	case TexRotateBorderWrap:
		x = trotMod(x, w)
		y = trotMod(y, h)
	case TexRotateBorderClamp:
		if x < 0 {
			x = 0
		} else if x >= w {
			x = w - 1
		}
		if y < 0 {
			y = 0
		} else if y >= h {
			y = h - 1
		}
	default: // transparent
		if x < 0 || x >= w || y < 0 || y >= h {
			return 0, 0, 0, 0
		}
	}
	off := y*src.Stride + x*4
	const inv255 = 1.0 / 255.0
	return float64(src.Pix[off+0]) * inv255,
		float64(src.Pix[off+1]) * inv255,
		float64(src.Pix[off+2]) * inv255,
		float64(src.Pix[off+3]) * inv255
}

func trotSampleNearest(src *image.NRGBA, w, h int, sx, sy float64, border string) (r, g, b, a float64) {
	ix := int(math.Floor(sx + 0.5))
	iy := int(math.Floor(sy + 0.5))
	return trotFetch(src, w, h, ix, iy, border)
}

func trotSampleBilinear(src *image.NRGBA, w, h int, sx, sy float64, border string) (r, g, b, a float64) {
	x0 := int(math.Floor(sx))
	y0 := int(math.Floor(sy))
	fx := sx - float64(x0)
	fy := sy - float64(y0)

	w00 := (1 - fx) * (1 - fy)
	w10 := fx * (1 - fy)
	w01 := (1 - fx) * fy
	w11 := fx * fy

	r00, g00, b00, a00 := trotFetch(src, w, h, x0, y0, border)
	r10, g10, b10, a10 := trotFetch(src, w, h, x0+1, y0, border)
	r01, g01, b01, a01 := trotFetch(src, w, h, x0, y0+1, border)
	r11, g11, b11, a11 := trotFetch(src, w, h, x0+1, y0+1, border)

	// Interpolate in premultiplied alpha space to avoid dark fringes at transparent borders.
	aSum := w00*a00 + w10*a10 + w01*a01 + w11*a11
	if aSum <= 1e-6 {
		return 0, 0, 0, 0
	}
	rSum := w00*r00*a00 + w10*r10*a10 + w01*r01*a01 + w11*r11*a11
	gSum := w00*g00*a00 + w10*g10*a10 + w01*g01*a01 + w11*g11*a11
	bSum := w00*b00*a00 + w10*b10*a10 + w01*b01*a01 + w11*b11*a11

	invA := 1.0 / aSum
	return mediatexpack.Clamp01(rSum * invA), mediatexpack.Clamp01(gSum * invA), mediatexpack.Clamp01(bSum * invA), mediatexpack.Clamp01(aSum)
}

func trotCatmullRom(t float64) float64 {
	t = math.Abs(t)
	if t <= 1.0 {
		return (1.5*t-2.5)*t*t + 1.0
	}
	if t < 2.0 {
		return ((-0.5*t+2.5)*t-4.0)*t + 2.0
	}
	return 0.0
}

func trotSampleBicubic(src *image.NRGBA, w, h int, sx, sy float64, border string) (r, g, b, a float64) {
	x0 := int(math.Floor(sx))
	y0 := int(math.Floor(sy))
	fx := sx - float64(x0)
	fy := sy - float64(y0)

	var wx [4]float64
	var wy [4]float64
	for i := range 4 {
		wx[i] = trotCatmullRom(float64(i-1) - fx)
		wy[i] = trotCatmullRom(float64(i-1) - fy)
	}

	var rSum, gSum, bSum, aSum float64
	for j := range 4 {
		wj := wy[j]
		if wj == 0 {
			continue
		}
		py := y0 + j - 1
		for i := range 4 {
			wt := wj * wx[i]
			if wt == 0 {
				continue
			}
			pr, pg, pb, pa := trotFetch(src, w, h, x0+i-1, py, border)
			aSum += wt * pa
			rSum += wt * pr * pa
			gSum += wt * pg * pa
			bSum += wt * pb * pa
		}
	}

	if aSum <= 1e-6 {
		return 0, 0, 0, 0
	}
	invA := 1.0 / aSum
	return mediatexpack.Clamp01(rSum * invA), mediatexpack.Clamp01(gSum * invA), mediatexpack.Clamp01(bSum * invA), mediatexpack.Clamp01(aSum)
}

// trotRotateNormal rotates a tangent-space normal encoded in [0, 1] RGB clockwise
// by the same angle as the image and renormalizes it to unit length.
func trotRotateNormal(r, g, b, cosA, sinA float64, directX bool) (nr, ng, nb float64) {
	nx := r*2.0 - 1.0
	ny := g*2.0 - 1.0
	nz := b*2.0 - 1.0

	// Convert to image-space tangent plane (+ix right, +iy down).
	// OpenGL normal maps store +Y up, so iy = -ny; DirectX stores +Y down, so iy = +ny.
	ix := nx
	iy := -ny
	if directX {
		iy = ny
	}

	// Forward clockwise rotation in image space.
	rx := ix*cosA - iy*sinA
	ry := ix*sinA + iy*cosA

	nxRot := rx
	nyRot := -ry
	if directX {
		nyRot = ry
	}

	length := math.Sqrt(nxRot*nxRot + nyRot*nyRot + nz*nz)
	if length < 1e-8 {
		return 0.5, 0.5, 1.0
	}
	invLen := 1.0 / length
	nxRot *= invLen
	nyRot *= invLen
	nz *= invLen

	return mediatexpack.Clamp01(nxRot*0.5 + 0.5), mediatexpack.Clamp01(nyRot*0.5 + 0.5), mediatexpack.Clamp01(nz*0.5 + 0.5)
}
