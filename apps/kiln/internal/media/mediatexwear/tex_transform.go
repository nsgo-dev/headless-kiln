package mediatexwear

import (
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

const txfmMaxTile = 16

// TexTransformOptions configures TransformTextureImage and TransformTextureFile.
// Transforms run in deterministic order: Crop -> Offset -> Transpose -> FlipH/FlipV -> Rotate -> FlipY -> Tile -> Pad.
// A zero-value TexTransformOptions{} is an identity copy with TileX=1, TileY=1 and PadMode="transparent".
type TexTransformOptions struct {
	Crop    [4]int
	HasCrop bool
	OffsetX int
	OffsetY int
	// Transpose swaps the X and Y axes.
	Transpose bool
	FlipH     bool
	FlipV     bool
	// RotateDeg turns the image clockwise by a multiple of 90 degrees.
	RotateDeg int
	// NormalMap turns the tangent-space normals in R and G with the image; DirectX reads G as -Y (green down) instead of OpenGL's +Y.
	NormalMap bool
	DirectX   bool
	// FlipY inverts G, converting a normal map between OpenGL and DirectX.
	FlipY   bool
	TileX   int
	TileY   int
	Pad     [4]int
	PadMode string
}

// DefaultTexTransformOptions returns texture transform options with defaults explicitly set.
func DefaultTexTransformOptions() TexTransformOptions {
	return TexTransformOptions{
		TileX:   1,
		TileY:   1,
		PadMode: "transparent",
	}
}

// TexTransformReport summarizes a texture geometry transform operation.
type TexTransformReport struct {
	Input        string `json:"input,omitempty"`
	Output       string `json:"output,omitempty"`
	WidthBefore  int    `json:"widthBefore"`
	HeightBefore int    `json:"heightBefore"`
	WidthAfter   int    `json:"widthAfter"`
	HeightAfter  int    `json:"heightAfter"`
	Transpose    bool   `json:"transpose"`
	RotateDeg    int    `json:"rotateDeg"`
	FlipH        bool   `json:"flipH"`
	FlipV        bool   `json:"flipV"`
	NormalMap    bool   `json:"normalMap"`
	DirectX      bool   `json:"directx"`
	FlipY        bool   `json:"flipY"`
	TileX        int    `json:"tileX"`
	TileY        int    `json:"tileY"`
}

type txfmPadKind int

const (
	txfmPadTransparent txfmPadKind = iota
	txfmPadClamp
	txfmPadSolid
)

type txfmResolved struct {
	crop      [4]int
	hasCrop   bool
	offsetX   int
	offsetY   int
	transpose bool
	flipH     bool
	flipV     bool
	rotateDeg int
	normalMap bool
	directX   bool
	flipY     bool
	tileX     int
	tileY     int
	pad       [4]int
	padKind   txfmPadKind
	padColor  color.NRGBA
}

// ParseTexTransformPadMode validates a pad mode ("transparent", "clamp", "#RRGGBB" or "#RRGGBBAA")
// and returns its canonical string form.
func ParseTexTransformPadMode(s string) (string, error) {
	kind, c, err := txfmParsePadMode(s)
	if err != nil {
		return "", err
	}
	switch kind {
	case txfmPadTransparent:
		return "transparent", nil
	case txfmPadClamp:
		return "clamp", nil
	default:
		if c.A == 255 && len(strings.TrimSpace(s)) == 7 {
			return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B), nil
		}
		return fmt.Sprintf("#%02X%02X%02X%02X", c.R, c.G, c.B, c.A), nil
	}
}

// TransformTextureImage applies deterministic CPU geometry transforms to src
// in pipeline order: Crop -> Offset -> Transpose -> FlipH/FlipV -> Rotate -> FlipY -> Tile -> Pad.
func TransformTextureImage(src image.Image, opts TexTransformOptions) (*image.NRGBA, TexTransformReport, error) {
	if src == nil {
		return nil, TexTransformReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := txfmResolveOptions(opts)
	if err != nil {
		return nil, TexTransformReport{}, err
	}

	cur := mediatexpack.InternalToNRGBA(src)
	wBefore, hBefore := cur.Bounds().Dx(), cur.Bounds().Dy()
	if wBefore <= 0 || hBefore <= 0 {
		return nil, TexTransformReport{}, fmt.Errorf("media: input image is empty")
	}

	aliased := cur == src

	// 1. Crop.
	if cfg.hasCrop {
		cx, cy, cw, ch := cfg.crop[0], cfg.crop[1], cfg.crop[2], cfg.crop[3]
		if cx < 0 || cy < 0 || cw <= 0 || ch <= 0 || cx+cw > wBefore || cy+ch > hBefore {
			return nil, TexTransformReport{}, fmt.Errorf("media: crop %d,%d,%d,%d out of bounds for %dx%d image", cx, cy, cw, ch, wBefore, hBefore)
		}
		cur = txfmCrop(cur, cx, cy, cw, ch)
		aliased = false
	}

	// 2. Toroidal offset roll.
	if cfg.offsetX != 0 || cfg.offsetY != 0 {
		cur = txfmOffset(cur, cfg.offsetX, cfg.offsetY)
		aliased = false
	}

	// 3. Transpose, then horizontal / vertical flip.
	if cfg.transpose {
		cur = txfmTranspose(cur)
		aliased = false
	}
	if cfg.flipH || cfg.flipV {
		cur = txfmFlip(cur, cfg.flipH, cfg.flipV)
		aliased = false
	}

	// 4. Lossless clockwise rotation.
	if cfg.rotateDeg != 0 {
		cur = txfmRotate(cur, cfg.rotateDeg)
		aliased = false
	}

	if cfg.normalMap || cfg.flipY {
		if aliased {
			cur = txfmCloneNRGBA(cur)
			aliased = false
		}
		txfmTurnNormals(cur, cfg)
	}

	// 5. Tile repeat.
	if cfg.tileX > 1 || cfg.tileY > 1 {
		cur = txfmTile(cur, cfg.tileX, cfg.tileY)
		aliased = false
	}

	// 6. Canvas pad.
	if cfg.pad[0] > 0 || cfg.pad[1] > 0 || cfg.pad[2] > 0 || cfg.pad[3] > 0 {
		cur = txfmPad(cur, cfg.pad, cfg.padKind, cfg.padColor)
		aliased = false
	}

	if aliased {
		cur = txfmCloneNRGBA(cur)
	}

	report := TexTransformReport{
		WidthBefore:  wBefore,
		HeightBefore: hBefore,
		WidthAfter:   cur.Bounds().Dx(),
		HeightAfter:  cur.Bounds().Dy(),
		Transpose:    cfg.transpose,
		RotateDeg:    cfg.rotateDeg,
		FlipH:        cfg.flipH,
		FlipV:        cfg.flipV,
		NormalMap:    cfg.normalMap,
		DirectX:      cfg.directX,
		FlipY:        cfg.flipY,
		TileX:        cfg.tileX,
		TileY:        cfg.tileY,
	}
	return cur, report, nil
}

// TransformTextureFile reads a PNG or JPEG image from inPath, applies TransformTextureImage,
// and atomically writes the transformed PNG or JPEG image to outPath.
func TransformTextureFile(inPath, outPath string, opts TexTransformOptions) (TexTransformReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexTransformReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexTransformReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := txfmResolveOptions(opts); err != nil {
		return TexTransformReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return TexTransformReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexTransformReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexTransformReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TransformTextureImage(src, opts)
	if err != nil {
		return TexTransformReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexTransformReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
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
		return TexTransformReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func txfmResolveOptions(opts TexTransformOptions) (txfmResolved, error) {
	if opts.HasCrop {
		if opts.Crop[0] < 0 || opts.Crop[1] < 0 || opts.Crop[2] <= 0 || opts.Crop[3] <= 0 {
			return txfmResolved{}, fmt.Errorf("media: invalid crop %d,%d,%d,%d (x,y must be >= 0 and w,h must be > 0)",
				opts.Crop[0], opts.Crop[1], opts.Crop[2], opts.Crop[3])
		}
	}

	if opts.RotateDeg%90 != 0 {
		return txfmResolved{}, fmt.Errorf("media: rotate must be a multiple of 90, got %d", opts.RotateDeg)
	}

	tileX := opts.TileX
	if tileX == 0 {
		tileX = 1
	}
	tileY := opts.TileY
	if tileY == 0 {
		tileY = 1
	}
	if tileX < 1 || tileX > txfmMaxTile {
		return txfmResolved{}, fmt.Errorf("media: tileX must be between 1 and %d, got %d", txfmMaxTile, tileX)
	}
	if tileY < 1 || tileY > txfmMaxTile {
		return txfmResolved{}, fmt.Errorf("media: tileY must be between 1 and %d, got %d", txfmMaxTile, tileY)
	}

	for i, p := range opts.Pad {
		if p < 0 {
			names := [4]string{"left", "top", "right", "bottom"}
			return txfmResolved{}, fmt.Errorf("media: pad %s must be >= 0, got %d", names[i], p)
		}
	}

	padKind, padColor, err := txfmParsePadMode(opts.PadMode)
	if err != nil {
		return txfmResolved{}, fmt.Errorf("media: %w", err)
	}

	return txfmResolved{
		crop:      opts.Crop,
		hasCrop:   opts.HasCrop,
		offsetX:   opts.OffsetX,
		offsetY:   opts.OffsetY,
		transpose: opts.Transpose,
		flipH:     opts.FlipH,
		flipV:     opts.FlipV,
		rotateDeg: (opts.RotateDeg%360 + 360) % 360,
		normalMap: opts.NormalMap,
		directX:   opts.DirectX,
		flipY:     opts.FlipY,
		tileX:     tileX,
		tileY:     tileY,
		pad:       opts.Pad,
		padKind:   padKind,
		padColor:  padColor,
	}, nil
}

func txfmParsePadMode(s string) (txfmPadKind, color.NRGBA, error) {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || strings.EqualFold(trimmed, "transparent") {
		return txfmPadTransparent, color.NRGBA{}, nil
	}
	if strings.EqualFold(trimmed, "clamp") {
		return txfmPadClamp, color.NRGBA{}, nil
	}
	if strings.HasPrefix(trimmed, "#") {
		hex := trimmed[1:]
		if len(hex) != 6 && len(hex) != 8 {
			return 0, color.NRGBA{}, fmt.Errorf("invalid pad mode %q (want transparent, clamp, #RRGGBB or #RRGGBBAA)", s)
		}
		v, err := strconv.ParseUint(hex, 16, 32)
		if err != nil {
			return 0, color.NRGBA{}, fmt.Errorf("invalid pad hex color %q: %w", s, err)
		}
		if len(hex) == 6 {
			return txfmPadSolid, color.NRGBA{
				R: uint8(v >> 16),
				G: uint8(v >> 8),
				B: uint8(v),
				A: 255,
			}, nil
		}
		return txfmPadSolid, color.NRGBA{
			R: uint8(v >> 24),
			G: uint8(v >> 16),
			B: uint8(v >> 8),
			A: uint8(v),
		}, nil
	}
	return 0, color.NRGBA{}, fmt.Errorf("unknown pad mode %q (want transparent, clamp, #RRGGBB or #RRGGBBAA)", s)
}

func txfmCloneNRGBA(in *image.NRGBA) *image.NRGBA {
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	cp := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		copy(cp.Pix[y*cp.Stride:y*cp.Stride+w*4], in.Pix[y*in.Stride:y*in.Stride+w*4])
	}
	return cp
}

func txfmCrop(src *image.NRGBA, cx, cy, cw, ch int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, cw, ch))
	rowBytes := cw * 4
	for y := range ch {
		so := (cy+y)*src.Stride + cx*4
		do := y * dst.Stride
		copy(dst.Pix[do:do+rowBytes], src.Pix[so:so+rowBytes])
	}
	return dst
}

func txfmMod(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func txfmOffset(src *image.NRGBA, dx, dy int) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		sy := txfmMod(y-dy, h)
		sRow := sy * src.Stride
		dRow := y * dst.Stride
		for x := range w {
			sx := txfmMod(x-dx, w)
			so := sRow + sx*4
			do := dRow + x*4
			dst.Pix[do+0] = src.Pix[so+0]
			dst.Pix[do+1] = src.Pix[so+1]
			dst.Pix[do+2] = src.Pix[so+2]
			dst.Pix[do+3] = src.Pix[so+3]
		}
	}
	return dst
}

func txfmTranspose(src *image.NRGBA) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, h, w))
	for y := range h {
		for x := range w {
			so := y*src.Stride + x*4
			do := x*dst.Stride + y*4
			copy(dst.Pix[do:do+4], src.Pix[so:so+4])
		}
	}
	return dst
}

// txfmTurnNormals turns the normals in R and G of img, whose pixels cfg already moved, the way they moved, and inverts G for flipY.
func txfmTurnNormals(img *image.NRGBA, cfg txfmResolved) {
	m := [2][2]int{{1, 0}, {0, 1}}
	if cfg.normalMap {
		m = txfmNormalMatrix(cfg)
	}
	if cfg.flipY {
		m[1] = [2]int{-m[1][0], -m[1][1]}
	}
	axis := func(row [2]int, r, g uint8) uint8 {
		v, sign := r, row[0]
		if sign == 0 {
			v, sign = g, row[1]
		}
		if sign < 0 {
			return 255 - v
		}
		return v
	}
	for i := 0; i < len(img.Pix); i += 4 {
		r, g := img.Pix[i], img.Pix[i+1]
		img.Pix[i], img.Pix[i+1] = axis(m[0], r, g), axis(m[1], r, g)
	}
}

// txfmNormalMatrix is the signed swap of axes that cfg's transpose, flips and rotation, in that order, do to a vector of a normal map.
func txfmNormalMatrix(cfg txfmResolved) [2][2]int {
	m := [2][2]int{{1, 0}, {0, 1}}
	then := func(t [2][2]int) {
		m = [2][2]int{
			{t[0][0]*m[0][0] + t[0][1]*m[1][0], t[0][0]*m[0][1] + t[0][1]*m[1][1]},
			{t[1][0]*m[0][0] + t[1][1]*m[1][0], t[1][0]*m[0][1] + t[1][1]*m[1][1]},
		}
	}
	if cfg.transpose {
		then([2][2]int{{0, 1}, {1, 0}})
	}
	if cfg.flipH {
		then([2][2]int{{-1, 0}, {0, 1}})
	}
	if cfg.flipV {
		then([2][2]int{{1, 0}, {0, -1}})
	}
	for range cfg.rotateDeg / 90 {
		then([2][2]int{{0, -1}, {1, 0}})
	}
	if !cfg.directX {
		// These are turns of the image's axes, X right and Y down, but OpenGL's green points up.
		m[0][1], m[1][0] = -m[0][1], -m[1][0]
	}
	return m
}

func txfmFlip(src *image.NRGBA, flipH, flipV bool) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		sy := y
		if flipV {
			sy = h - 1 - y
		}
		sRow := sy * src.Stride
		dRow := y * dst.Stride
		if !flipH {
			copy(dst.Pix[dRow:dRow+w*4], src.Pix[sRow:sRow+w*4])
			continue
		}
		for x := range w {
			sx := w - 1 - x
			so := sRow + sx*4
			do := dRow + x*4
			dst.Pix[do+0] = src.Pix[so+0]
			dst.Pix[do+1] = src.Pix[so+1]
			dst.Pix[do+2] = src.Pix[so+2]
			dst.Pix[do+3] = src.Pix[so+3]
		}
	}
	return dst
}

func txfmRotate(src *image.NRGBA, deg int) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	switch deg {
	case 90:
		dst := image.NewNRGBA(image.Rect(0, 0, h, w))
		for dy := range w {
			dRow := dy * dst.Stride
			for dx := range h {
				sx := dy
				sy := h - 1 - dx
				so := sy*src.Stride + sx*4
				do := dRow + dx*4
				dst.Pix[do+0] = src.Pix[so+0]
				dst.Pix[do+1] = src.Pix[so+1]
				dst.Pix[do+2] = src.Pix[so+2]
				dst.Pix[do+3] = src.Pix[so+3]
			}
		}
		return dst
	case 180:
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		for dy := range h {
			sRow := (h - 1 - dy) * src.Stride
			dRow := dy * dst.Stride
			for dx := range w {
				so := sRow + (w-1-dx)*4
				do := dRow + dx*4
				dst.Pix[do+0] = src.Pix[so+0]
				dst.Pix[do+1] = src.Pix[so+1]
				dst.Pix[do+2] = src.Pix[so+2]
				dst.Pix[do+3] = src.Pix[so+3]
			}
		}
		return dst
	case 270:
		dst := image.NewNRGBA(image.Rect(0, 0, h, w))
		for dy := range w {
			dRow := dy * dst.Stride
			for dx := range h {
				sx := w - 1 - dy
				sy := dx
				so := sy*src.Stride + sx*4
				do := dRow + dx*4
				dst.Pix[do+0] = src.Pix[so+0]
				dst.Pix[do+1] = src.Pix[so+1]
				dst.Pix[do+2] = src.Pix[so+2]
				dst.Pix[do+3] = src.Pix[so+3]
			}
		}
		return dst
	default:
		return txfmCloneNRGBA(src)
	}
}

func txfmTile(src *image.NRGBA, tileX, tileY int) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w*tileX, h*tileY))
	rowBytes := w * 4
	for ty := range tileY {
		for y := range h {
			sRow := y * src.Stride
			dRow := (ty*h + y) * dst.Stride
			for tx := range tileX {
				do := dRow + tx*rowBytes
				copy(dst.Pix[do:do+rowBytes], src.Pix[sRow:sRow+rowBytes])
			}
		}
	}
	return dst
}

func txfmClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func txfmPad(src *image.NRGBA, pad [4]int, kind txfmPadKind, fill color.NRGBA) *image.NRGBA {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	left, top, right, bottom := pad[0], pad[1], pad[2], pad[3]
	dstW := w + left + right
	dstH := h + top + bottom
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))

	switch kind {
	case txfmPadClamp:
		for dy := range dstH {
			sy := txfmClampInt(dy-top, 0, h-1)
			sRow := sy * src.Stride
			dRow := dy * dst.Stride
			for dx := range dstW {
				sx := txfmClampInt(dx-left, 0, w-1)
				so := sRow + sx*4
				do := dRow + dx*4
				dst.Pix[do+0] = src.Pix[so+0]
				dst.Pix[do+1] = src.Pix[so+1]
				dst.Pix[do+2] = src.Pix[so+2]
				dst.Pix[do+3] = src.Pix[so+3]
			}
		}
		return dst
	case txfmPadSolid:
		for dy := range dstH {
			dRow := dy * dst.Stride
			for dx := range dstW {
				do := dRow + dx*4
				dst.Pix[do+0] = fill.R
				dst.Pix[do+1] = fill.G
				dst.Pix[do+2] = fill.B
				dst.Pix[do+3] = fill.A
			}
		}
	}

	rowBytes := w * 4
	for y := range h {
		so := y * src.Stride
		do := (top+y)*dst.Stride + left*4
		copy(dst.Pix[do:do+rowBytes], src.Pix[so:so+rowBytes])
	}
	return dst
}
