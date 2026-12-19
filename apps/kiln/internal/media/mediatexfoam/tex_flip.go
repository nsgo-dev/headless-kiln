package mediatexfoam

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// TexFlipOptions configures TexFlip and TexFlipFile.
// Spatial operations execute in the fixed order: Transpose -> Rotate -> Horizontal -> Vertical,
// with the matching 2x2 tangent-space Jacobian applied to (nx, ny) when NormalMap is true,
// followed by optional SwapNormalY (G = 255 - G).
type TexFlipOptions struct {
	Horizontal  bool
	Vertical    bool
	Rotate      int
	Transpose   bool
	NormalMap   bool
	DirectX     bool
	SwapNormalY bool
}

// DefaultTexFlipOptions returns orientation options with all defaults explicitly set.
func DefaultTexFlipOptions() TexFlipOptions {
	return TexFlipOptions{
		Horizontal:  false,
		Vertical:    false,
		Rotate:      0,
		Transpose:   false,
		NormalMap:   false,
		DirectX:     false,
		SwapNormalY: false,
	}
}

// TexFlipReport summarizes a completed texture flip/transpose/rotation pass.
type TexFlipReport struct {
	Input       string `json:"input,omitempty"`
	Output      string `json:"output,omitempty"`
	SrcWidth    int    `json:"srcWidth"`
	SrcHeight   int    `json:"srcHeight"`
	OutWidth    int    `json:"outWidth"`
	OutHeight   int    `json:"outHeight"`
	Horizontal  bool   `json:"horizontal"`
	Vertical    bool   `json:"vertical"`
	Rotate      int    `json:"rotate"`
	Transpose   bool   `json:"transpose"`
	NormalMap   bool   `json:"normalMap"`
	DirectX     bool   `json:"directx"`
	SwapNormalY bool   `json:"swapNormalY"`
}

// tflpMat2 is an integer 2x2 matrix with entries in {-1, 0, 1} representing an
// element of the dihedral group D4 (signed permutation of tangent-space axes).
type tflpMat2 struct {
	a, b int
	c, d int
}

// TexFlip flips, transposes, and/or rotates img in 90-degree clockwise increments.
// When opts.NormalMap is true, tangent-space normal (nx, ny) vectors encoded in R/G
// are transformed by the exact 2x2 Jacobian of the composite spatial operation,
// respecting OpenGL (+Y green, DirectX=false) or DirectX (-Y green, DirectX=true).
func TexFlip(img image.Image, opts TexFlipOptions) (*image.NRGBA, TexFlipReport, error) {
	if img == nil {
		return nil, TexFlipReport{}, fmt.Errorf("media: input image is nil")
	}
	rot, err := tflpNormalizeRotate(opts.Rotate)
	if err != nil {
		return nil, TexFlipReport{}, err
	}

	in := mediatexpack.InternalToNRGBA(img)
	srcW, srcH := in.Bounds().Dx(), in.Bounds().Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, TexFlipReport{}, fmt.Errorf("media: input image is empty")
	}

	outW, outH := tflpOutputDims(srcW, srcH, opts.Transpose, rot)
	out := image.NewNRGBA(image.Rect(0, 0, outW, outH))

	// Compute the composite 2x2 Jacobian in image coordinates (x right, y down),
	// then conjugate by S = diag(1, -1) for OpenGL normal maps (+Y green).
	j := tflpNormalJacobian(opts.Transpose, rot, opts.Horizontal, opts.Vertical, opts.DirectX)

	for sy := range srcH {
		srcRow := sy * in.Stride
		for sx := range srcW {
			dx, dy := tflpMapCoord(sx, sy, srcW, srcH, opts.Transpose, rot, opts.Horizontal, opts.Vertical)
			sp := srcRow + sx*4
			dp := dy*out.Stride + dx*4

			r := in.Pix[sp+0]
			g := in.Pix[sp+1]
			b := in.Pix[sp+2]
			a := in.Pix[sp+3]

			if opts.NormalMap {
				r, g = tflpApplyNormalMat(j, r, g)
			}
			if opts.SwapNormalY {
				g = 255 - g
			}

			out.Pix[dp+0] = r
			out.Pix[dp+1] = g
			out.Pix[dp+2] = b
			out.Pix[dp+3] = a
		}
	}

	report := TexFlipReport{
		SrcWidth:    srcW,
		SrcHeight:   srcH,
		OutWidth:    outW,
		OutHeight:   outH,
		Horizontal:  opts.Horizontal,
		Vertical:    opts.Vertical,
		Rotate:      rot,
		Transpose:   opts.Transpose,
		NormalMap:   opts.NormalMap,
		DirectX:     opts.DirectX,
		SwapNormalY: opts.SwapNormalY,
	}
	return out, report, nil
}

// TexFlipFile reads an image from inPath, applies TexFlip, and writes the
// resulting 8-bit NRGBA PNG to outPath.
func TexFlipFile(inPath, outPath string, opts TexFlipOptions) (TexFlipReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexFlipReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexFlipReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tflpNormalizeRotate(opts.Rotate); err != nil {
		return TexFlipReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexFlipReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexFlipReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexFlipReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexFlip(src, opts)
	if err != nil {
		return TexFlipReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexFlipReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexFlipReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tflpNormalizeRotate(deg int) (int, error) {
	if deg%90 != 0 {
		return 0, fmt.Errorf("media: rotate must be a multiple of 90 degrees (0, 90, 180, 270), got %d", deg)
	}
	return ((deg % 360) + 360) % 360, nil
}

func tflpOutputDims(w, h int, transpose bool, rot int) (int, int) {
	if transpose {
		w, h = h, w
	}
	if rot == 90 || rot == 270 {
		w, h = h, w
	}
	return w, h
}

func tflpMapCoord(x, y, w, h int, transpose bool, rot int, horiz, vert bool) (int, int) {
	if transpose {
		x, y = y, x
		w, h = h, w
	}
	switch rot {
	case 90:
		x, y = h-1-y, x
		w, h = h, w
	case 180:
		x, y = w-1-x, h-1-y
	case 270:
		x, y = y, w-1-x
		w, h = h, w
	}
	if horiz {
		x = w - 1 - x
	}
	if vert {
		y = h - 1 - y
	}
	return x, y
}

func tflpMulMat2(m2, m1 tflpMat2) tflpMat2 {
	return tflpMat2{
		a: m2.a*m1.a + m2.b*m1.c,
		b: m2.a*m1.b + m2.b*m1.d,
		c: m2.c*m1.a + m2.d*m1.c,
		d: m2.c*m1.b + m2.d*m1.d,
	}
}

func tflpNormalJacobian(transpose bool, rot int, horiz, vert, directX bool) tflpMat2 {
	m := tflpMat2{a: 1, b: 0, c: 0, d: 1}
	if transpose {
		m = tflpMulMat2(tflpMat2{a: 0, b: 1, c: 1, d: 0}, m)
	}
	switch rot {
	case 90:
		m = tflpMulMat2(tflpMat2{a: 0, b: -1, c: 1, d: 0}, m)
	case 180:
		m = tflpMulMat2(tflpMat2{a: -1, b: 0, c: 0, d: -1}, m)
	case 270:
		m = tflpMulMat2(tflpMat2{a: 0, b: 1, c: -1, d: 0}, m)
	}
	if horiz {
		m = tflpMulMat2(tflpMat2{a: -1, b: 0, c: 0, d: 1}, m)
	}
	if vert {
		m = tflpMulMat2(tflpMat2{a: 1, b: 0, c: 0, d: -1}, m)
	}
	if !directX {
		// Conjugate by S = diag(1, -1) because OpenGL normal +Y points up (-y in image space).
		s := tflpMat2{a: 1, b: 0, c: 0, d: -1}
		m = tflpMulMat2(s, tflpMulMat2(m, s))
	}
	return m
}

func tflpApplyAxis(ca, cb int, r, g uint8) uint8 {
	switch ca {
	case 1:
		return r
	case -1:
		return 255 - r
	}
	switch cb {
	case 1:
		return g
	case -1:
		return 255 - g
	}
	return 128
}

func tflpApplyNormalMat(m tflpMat2, r, g uint8) (uint8, uint8) {
	return tflpApplyAxis(m.a, m.b, r, g), tflpApplyAxis(m.c, m.d, r, g)
}
