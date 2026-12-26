package mediatexthatch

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// TexStampBlend names a blend mode for compositing a decal onto a base texture.
type TexStampBlend string

const (
	TexStampBlendNormal   TexStampBlend = "normal"
	TexStampBlendMultiply TexStampBlend = "multiply"
	TexStampBlendScreen   TexStampBlend = "screen"
	TexStampBlendOverlay  TexStampBlend = "overlay"
	TexStampBlendAdd      TexStampBlend = "add"
)

// ListTexStampBlends returns all supported texture stamp blend modes in deterministic order.
func ListTexStampBlends() []TexStampBlend {
	return []TexStampBlend{
		TexStampBlendNormal,
		TexStampBlendMultiply,
		TexStampBlendScreen,
		TexStampBlendOverlay,
		TexStampBlendAdd,
	}
}

// ParseTexStampBlend parses a texture stamp blend mode name.
func ParseTexStampBlend(s string) (TexStampBlend, error) {
	b := TexStampBlend(strings.ToLower(strings.TrimSpace(s)))
	switch b {
	case TexStampBlendNormal,
		TexStampBlendMultiply,
		TexStampBlendScreen,
		TexStampBlendOverlay,
		TexStampBlendAdd:
		return b, nil
	default:
		return "", fmt.Errorf("unknown blend mode %q (want normal, multiply, screen, overlay or add)", s)
	}
}

// TexStampOptions configures StampTextureImage and StampTextureFile.
// Use DefaultTexStampOptions when starting from defaults (centered at U=0.5, V=0.5,
// UseUV=true, Scale=1.0, Opacity=1.0, Blend=normal) or when overriding Opacity to 0.
type TexStampOptions struct {
	X          float64
	Y          float64
	U          float64
	V          float64
	UseUV      bool
	Scale      float64
	RotateDeg  float64
	Opacity    float64
	OpacitySet bool
	Blend      TexStampBlend
	Tile       bool
}

// DefaultTexStampOptions returns texture stamp options with all defaults explicitly set.
func DefaultTexStampOptions() TexStampOptions {
	return TexStampOptions{
		U:          0.5,
		V:          0.5,
		UseUV:      true,
		Scale:      1.0,
		RotateDeg:  0.0,
		Opacity:    1.0,
		OpacitySet: true,
		Blend:      TexStampBlendNormal,
		Tile:       false,
	}
}

// TexStampReport summarizes a completed decal stamp operation.
type TexStampReport struct {
	Base          string  `json:"base,omitempty"`
	Decal         string  `json:"decal,omitempty"`
	Output        string  `json:"output,omitempty"`
	BaseWidth     int     `json:"baseWidth"`
	BaseHeight    int     `json:"baseHeight"`
	DecalWidth    int     `json:"decalWidth"`
	DecalHeight   int     `json:"decalHeight"`
	CenterX       float64 `json:"centerX"`
	CenterY       float64 `json:"centerY"`
	Scale         float64 `json:"scale"`
	RotateDeg     float64 `json:"rotateDeg"`
	Opacity       float64 `json:"opacity"`
	Blend         string  `json:"blend"`
	Tile          bool    `json:"tile"`
	PixelsTouched int     `json:"pixelsTouched"`
}

type tstpResolved struct {
	x         float64
	y         float64
	u         float64
	v         float64
	useUV     bool
	scale     float64
	rotateDeg float64
	opacity   float64
	blend     TexStampBlend
	tile      bool
}

// StampTextureImage composites decal onto base using deterministic inverse-mapped
// bilinear sampling, supporting uniform scaling, clockwise rotation around the stamp
// center, opacity, blend modes and optional toroidal edge wrapping.
func StampTextureImage(base, decal image.Image, opts TexStampOptions) (*image.NRGBA, TexStampReport, error) {
	if base == nil {
		return nil, TexStampReport{}, fmt.Errorf("media: base image is nil")
	}
	if decal == nil {
		return nil, TexStampReport{}, fmt.Errorf("media: decal image is nil")
	}

	cfg, err := tstpResolveOptions(opts)
	if err != nil {
		return nil, TexStampReport{}, err
	}

	baseImg := mediatexpack.InternalToNRGBA(base)
	bw, bh := baseImg.Bounds().Dx(), baseImg.Bounds().Dy()
	if bw <= 0 || bh <= 0 {
		return nil, TexStampReport{}, fmt.Errorf("media: base image is empty (%dx%d)", bw, bh)
	}

	decalImg := mediatexpack.InternalToNRGBA(decal)
	dw, dh := decalImg.Bounds().Dx(), decalImg.Bounds().Dy()
	if dw <= 0 || dh <= 0 {
		return nil, TexStampReport{}, fmt.Errorf("media: decal image is empty (%dx%d)", dw, dh)
	}

	cx, cy := cfg.x, cfg.y
	if cfg.useUV {
		cx = cfg.u * float64(bw)
		cy = cfg.v * float64(bh)
	}

	out := image.NewNRGBA(image.Rect(0, 0, bw, bh))
	copy(out.Pix, baseImg.Pix)

	if cfg.opacity <= 0 {
		return out, TexStampReport{
			BaseWidth:     bw,
			BaseHeight:    bh,
			DecalWidth:    dw,
			DecalHeight:   dh,
			CenterX:       cx,
			CenterY:       cy,
			Scale:         cfg.scale,
			RotateDeg:     cfg.rotateDeg,
			Opacity:       cfg.opacity,
			Blend:         string(cfg.blend),
			Tile:          cfg.tile,
			PixelsTouched: 0,
		}, nil
	}

	rad := cfg.rotateDeg * math.Pi / 180.0
	cosT := math.Cos(rad)
	sinT := math.Sin(rad)
	invScale := 1.0 / cfg.scale
	halfDW := float64(dw) * 0.5
	halfDH := float64(dh) * 0.5

	// Conservative bounding box half-extents of the transformed decal on the base image.
	hw := 0.5 * cfg.scale * (float64(dw)*math.Abs(cosT) + float64(dh)*math.Abs(sinT))
	hh := 0.5 * cfg.scale * (float64(dw)*math.Abs(sinT) + float64(dh)*math.Abs(cosT))

	minX, maxX := 0, bw-1
	minY, maxY := 0, bh-1
	effCX, effCY := cx, cy
	if cfg.tile {
		effCX = tstpModPos(cx, float64(bw))
		effCY = tstpModPos(cy, float64(bh))
	} else {
		minX = tstpClampInt(int(math.Floor(cx-hw))-1, 0, bw-1)
		maxX = tstpClampInt(int(math.Ceil(cx+hw))+1, 0, bw-1)
		minY = tstpClampInt(int(math.Floor(cy-hh))-1, 0, bh-1)
		maxY = tstpClampInt(int(math.Ceil(cy+hh))+1, 0, bh-1)
	}

	bwf := float64(bw)
	bhf := float64(bh)
	dwf := float64(dw)
	dhf := float64(dh)
	touched := 0

	if minX <= maxX && minY <= maxY {
		for py := minY; py <= maxY; py++ {
			dy := (float64(py) + 0.5) - effCY
			if cfg.tile {
				dy = tstpWrapDelta(dy, bhf)
			}
			rowOff := py * out.Stride
			for px := minX; px <= maxX; px++ {
				dx := (float64(px) + 0.5) - effCX
				if cfg.tile {
					dx = tstpWrapDelta(dx, bwf)
				}

				// Inverse rotate (-theta) and inverse scale into decal pixel coordinates.
				sx := (dx*cosT+dy*sinT)*invScale + halfDW
				sy := (-dx*sinT+dy*cosT)*invScale + halfDH
				if sx < 0 || sx >= dwf || sy < 0 || sy >= dhf {
					continue
				}

				sr, sg, sb, sa := tstpSampleDecalBilinear(decalImg, dw, dh, sx, sy)
				ea := mediatexpack.Clamp01(sa * cfg.opacity)
				if ea <= 0 {
					continue
				}

				off := rowOff + px*4
				br := float64(out.Pix[off+0]) / 255.0
				bg := float64(out.Pix[off+1]) / 255.0
				bb := float64(out.Pix[off+2]) / 255.0
				ba := float64(out.Pix[off+3]) / 255.0

				cr := tstpBlendChannel(cfg.blend, br, sr)
				cg := tstpBlendChannel(cfg.blend, bg, sg)
				cb := tstpBlendChannel(cfg.blend, bb, sb)

				// Porter-Duff source-over with W3C blend composition.
				outA := ea + ba*(1.0-ea)
				if outA <= 0 {
					continue
				}
				invBa := 1.0 - ba
				invEa := 1.0 - ea
				csR := invBa*sr + ba*cr
				csG := invBa*sg + ba*cg
				csB := invBa*sb + ba*cb

				outR := (ea*csR + ba*invEa*br) / outA
				outG := (ea*csG + ba*invEa*bg) / outA
				outB := (ea*csB + ba*invEa*bb) / outA

				out.Pix[off+0] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(outR))
				out.Pix[off+1] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(outG))
				out.Pix[off+2] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(outB))
				out.Pix[off+3] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(outA))
				touched++
			}
		}
	}

	report := TexStampReport{
		BaseWidth:     bw,
		BaseHeight:    bh,
		DecalWidth:    dw,
		DecalHeight:   dh,
		CenterX:       cx,
		CenterY:       cy,
		Scale:         cfg.scale,
		RotateDeg:     cfg.rotateDeg,
		Opacity:       cfg.opacity,
		Blend:         string(cfg.blend),
		Tile:          cfg.tile,
		PixelsTouched: touched,
	}
	return out, report, nil
}

// StampTextureFile reads PNG or JPEG base and decal images, stamps the decal onto the
// base via StampTextureImage, and atomically writes the composited result to outPath.
func StampTextureFile(basePath, decalPath, outPath string, opts TexStampOptions) (TexStampReport, error) {
	if strings.TrimSpace(basePath) == "" {
		return TexStampReport{}, fmt.Errorf("media: base image path is empty")
	}
	if strings.TrimSpace(decalPath) == "" {
		return TexStampReport{}, fmt.Errorf("media: decal image path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexStampReport{}, fmt.Errorf("media: output path is empty")
	}
	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return TexStampReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}
	if _, err := tstpResolveOptions(opts); err != nil {
		return TexStampReport{}, err
	}

	baseImg, err := tstpDecodeFile(basePath)
	if err != nil {
		return TexStampReport{}, err
	}
	decalImg, err := tstpDecodeFile(decalPath)
	if err != nil {
		return TexStampReport{}, err
	}

	outImg, report, err := StampTextureImage(baseImg, decalImg, opts)
	if err != nil {
		return TexStampReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexStampReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	switch ext {
	case ".jpg", ".jpeg":
		err = mediaexr.WriteFileAtomic(outPath, func(w io.Writer) error {
			return jpeg.Encode(w, outImg, &jpeg.Options{Quality: 92})
		})
	default:
		err = mediaexr.WritePNG(outPath, outImg)
	}
	if err != nil {
		return TexStampReport{}, err
	}

	report.Base = basePath
	report.Decal = decalPath
	report.Output = outPath
	return report, nil
}

func tstpDecodeFile(path string) (image.Image, error) {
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

func tstpResolveOptions(opts TexStampOptions) (tstpResolved, error) {
	if err := tstpCheckFinite("x", opts.X); err != nil {
		return tstpResolved{}, err
	}
	if err := tstpCheckFinite("y", opts.Y); err != nil {
		return tstpResolved{}, err
	}
	if err := tstpCheckFinite("u", opts.U); err != nil {
		return tstpResolved{}, err
	}
	if err := tstpCheckFinite("v", opts.V); err != nil {
		return tstpResolved{}, err
	}
	if err := tstpCheckFinite("rotate", opts.RotateDeg); err != nil {
		return tstpResolved{}, err
	}

	scale := opts.Scale
	if scale == 0 {
		scale = 1.0
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		return tstpResolved{}, fmt.Errorf("media: scale must be > 0 and finite, got %v", scale)
	}

	opacity := opts.Opacity
	if !opts.OpacitySet && opacity == 0 {
		opacity = 1.0
	}
	if math.IsNaN(opacity) || math.IsInf(opacity, 0) || opacity < 0 || opacity > 1 {
		return tstpResolved{}, fmt.Errorf("media: opacity must be between 0 and 1, got %v", opacity)
	}

	blend := opts.Blend
	if strings.TrimSpace(string(blend)) == "" {
		blend = TexStampBlendNormal
	} else {
		var err error
		blend, err = ParseTexStampBlend(string(blend))
		if err != nil {
			return tstpResolved{}, fmt.Errorf("media: %w", err)
		}
	}

	return tstpResolved{
		x:         opts.X,
		y:         opts.Y,
		u:         opts.U,
		v:         opts.V,
		useUV:     opts.UseUV,
		scale:     scale,
		rotateDeg: opts.RotateDeg,
		opacity:   opacity,
		blend:     blend,
		tile:      opts.Tile,
	}, nil
}

func tstpCheckFinite(name string, v float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return fmt.Errorf("media: %s must be finite, got %v", name, v)
	}
	return nil
}

func tstpClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tstpModPos(v, m float64) float64 {
	r := math.Mod(v, m)
	if r < 0 {
		r += m
	}
	return r
}

func tstpWrapDelta(d, size float64) float64 {
	return d - math.Round(d/size)*size
}

// tstpSampleDecalBilinear performs premultiplied-alpha bilinear interpolation at
// decal pixel coordinates (sx, sy) with pixel centers at (i+0.5, j+0.5).
func tstpSampleDecalBilinear(img *image.NRGBA, w, h int, sx, sy float64) (r, g, b, a float64) {
	fx := sx - 0.5
	fy := sy - 0.5

	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	sx0 := tstpClampInt(x0, 0, w-1)
	sx1 := tstpClampInt(x0+1, 0, w-1)
	sy0 := tstpClampInt(y0, 0, h-1)
	sy1 := tstpClampInt(y0+1, 0, h-1)

	o00 := sy0*img.Stride + sx0*4
	o10 := sy0*img.Stride + sx1*4
	o01 := sy1*img.Stride + sx0*4
	o11 := sy1*img.Stride + sx1*4

	w00 := (1.0 - tx) * (1.0 - ty)
	w10 := tx * (1.0 - ty)
	w01 := (1.0 - tx) * ty
	w11 := tx * ty

	a00 := float64(img.Pix[o00+3]) / 255.0
	a10 := float64(img.Pix[o10+3]) / 255.0
	a01 := float64(img.Pix[o01+3]) / 255.0
	a11 := float64(img.Pix[o11+3]) / 255.0

	a = a00*w00 + a10*w10 + a01*w01 + a11*w11
	if a <= 1e-8 {
		return 0, 0, 0, 0
	}

	pr := (float64(img.Pix[o00+0])*a00*w00 +
		float64(img.Pix[o10+0])*a10*w10 +
		float64(img.Pix[o01+0])*a01*w01 +
		float64(img.Pix[o11+0])*a11*w11) / 255.0
	pg := (float64(img.Pix[o00+1])*a00*w00 +
		float64(img.Pix[o10+1])*a10*w10 +
		float64(img.Pix[o01+1])*a01*w01 +
		float64(img.Pix[o11+1])*a11*w11) / 255.0
	pb := (float64(img.Pix[o00+2])*a00*w00 +
		float64(img.Pix[o10+2])*a10*w10 +
		float64(img.Pix[o01+2])*a01*w01 +
		float64(img.Pix[o11+2])*a11*w11) / 255.0

	invA := 1.0 / a
	return mediatexpack.Clamp01(pr * invA), mediatexpack.Clamp01(pg * invA), mediatexpack.Clamp01(pb * invA), mediatexpack.Clamp01(a)
}

func tstpBlendChannel(mode TexStampBlend, base, decal float64) float64 {
	switch mode {
	case TexStampBlendNormal:
		return decal
	case TexStampBlendMultiply:
		return base * decal
	case TexStampBlendScreen:
		return 1.0 - (1.0-base)*(1.0-decal)
	case TexStampBlendOverlay:
		if base < 0.5 {
			return 2.0 * base * decal
		}
		return 1.0 - 2.0*(1.0-base)*(1.0-decal)
	case TexStampBlendAdd:
		return mediatexpack.Clamp01(base + decal)
	default:
		return decal
	}
}
