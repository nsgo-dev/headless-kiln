package mediatexpixelscale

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

const (
	tnfxDefaultStrength   = 1.0
	tnfxDefaultClampZ     = 0.01
	tnfxUnitLengthEpsilon = 0.05
)

// TexNormalFixOptions configures TexNormalFix and TexNormalFixFile.
type TexNormalFixOptions struct {
	Strength     float64
	FlipX        bool
	FlipY        bool
	ReconstructZ bool
	UnpackDXT5nm bool
	ClampZ       float64
	Renormalize  bool
	// KeepAlpha writes the input's alpha channel instead of an opaque one.
	KeepAlpha bool
}

// DefaultTexNormalFixOptions returns the default tangent-space normal map
// repair options.
func DefaultTexNormalFixOptions() TexNormalFixOptions {
	return TexNormalFixOptions{
		Strength:     tnfxDefaultStrength,
		FlipX:        false,
		FlipY:        false,
		ReconstructZ: false,
		UnpackDXT5nm: false,
		ClampZ:       tnfxDefaultClampZ,
		Renormalize:  true,
	}
}

// TexNormalFixReport summarizes a completed tangent-space normal map repair.
type TexNormalFixReport struct {
	Input           string  `json:"input,omitempty"`
	Output          string  `json:"output,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Strength        float64 `json:"strength"`
	FlipX           bool    `json:"flipX"`
	FlipY           bool    `json:"flipY"`
	ReconstructZ    bool    `json:"reconstructZ"`
	UnpackDXT5nm    bool    `json:"unpackDxt5nm"`
	ClampZ          float64 `json:"clampZ"`
	Renormalize     bool    `json:"renormalize"`
	NonUnitBefore   int     `json:"nonUnitBefore"`
	NegativeZBefore int     `json:"negativeZBefore"`
	AvgLenBefore    float64 `json:"avgLenBefore"`
	AvgLenAfter     float64 `json:"avgLenAfter"`
	AvgZAfter       float64 `json:"avgZAfter"`
}

// TexNormalFix repairs, renormalizes, scales bump strength, flips axes,
// reconstructs BC5 Z channels, and unpacks DXT5nm swizzled tangent-space normal
// maps, returning an RGB normal map, opaque unless KeepAlpha is set, and diagnostics.
func TexNormalFix(img image.Image, opts TexNormalFixOptions) (*image.NRGBA, TexNormalFixReport, error) {
	if img == nil {
		return nil, TexNormalFixReport{}, fmt.Errorf("media: input image is nil")
	}
	if err := tnfxValidateOptions(opts); err != nil {
		return nil, TexNormalFixReport{}, err
	}

	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexNormalFixReport{}, fmt.Errorf("media: input image is empty")
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))

	var (
		nonUnitBefore   int
		negativeZBefore int
		sumLenBefore    float64
		sumLenAfter     float64
		sumZAfter       float64
	)

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		for x := range w {
			sOff := sRow + x*4
			dOff := dRow + x*4

			rx := tnfxDecodeChannel(in.Pix[sOff+0])
			ry := tnfxDecodeChannel(in.Pix[sOff+1])
			rz := tnfxDecodeChannel(in.Pix[sOff+2])

			lenBefore := math.Sqrt(rx*rx + ry*ry + rz*rz)
			sumLenBefore += lenBefore
			if math.Abs(lenBefore-1.0) > tnfxUnitLengthEpsilon {
				nonUnitBefore++
			}
			if rz < 0.0 {
				negativeZBefore++
			}

			var nx, ny, nz float64
			if opts.UnpackDXT5nm {
				nx = tnfxDecodeChannel(in.Pix[sOff+3])
				ny = ry
				nz = tnfxReconstructZ(nx, ny)
			} else {
				nx = rx
				ny = ry
				if opts.ReconstructZ {
					nz = tnfxReconstructZ(nx, ny)
				} else {
					nz = rz
				}
			}

			if opts.FlipX {
				nx = -nx
			}
			if opts.FlipY {
				ny = -ny
			}

			if nz < opts.ClampZ {
				nz = opts.ClampZ
			}

			if opts.Strength == 0.0 {
				nx = 0.0
				ny = 0.0
				nz = 1.0
			} else {
				nx *= opts.Strength
				ny *= opts.Strength
				if opts.Renormalize {
					length := math.Sqrt(nx*nx + ny*ny + nz*nz)
					if length <= 1e-12 {
						nx, ny, nz = 0.0, 0.0, 1.0
					} else {
						inv := 1.0 / length
						nx *= inv
						ny *= inv
						nz *= inv
					}
				}
			}

			outR := tnfxEncodeChannel(nx)
			outG := tnfxEncodeChannel(ny)
			outB := tnfxEncodeChannel(nz)

			out.Pix[dOff+0] = outR
			out.Pix[dOff+1] = outG
			out.Pix[dOff+2] = outB
			out.Pix[dOff+3] = 255
			if opts.KeepAlpha {
				out.Pix[dOff+3] = in.Pix[sOff+3]
			}

			dnx := tnfxDecodeChannel(outR)
			dny := tnfxDecodeChannel(outG)
			dnz := tnfxDecodeChannel(outB)
			sumLenAfter += math.Sqrt(dnx*dnx + dny*dny + dnz*dnz)
			sumZAfter += dnz
		}
	}

	n := float64(w * h)
	report := TexNormalFixReport{
		Width:           w,
		Height:          h,
		Strength:        opts.Strength,
		FlipX:           opts.FlipX,
		FlipY:           opts.FlipY,
		ReconstructZ:    opts.ReconstructZ,
		UnpackDXT5nm:    opts.UnpackDXT5nm,
		ClampZ:          opts.ClampZ,
		Renormalize:     opts.Renormalize,
		NonUnitBefore:   nonUnitBefore,
		NegativeZBefore: negativeZBefore,
		AvgLenBefore:    tnfxRound6(sumLenBefore / n),
		AvgLenAfter:     tnfxRound6(sumLenAfter / n),
		AvgZAfter:       tnfxRound6(sumZAfter / n),
	}
	return out, report, nil
}

// TexNormalFixFile reads a normal map from inPath, repairs it with
// TexNormalFix, and atomically writes the result to outPath.
func TexNormalFixFile(inPath, outPath string, opts TexNormalFixOptions) (TexNormalFixReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexNormalFixReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexNormalFixReport{}, fmt.Errorf("media: output path is empty")
	}
	if err := tnfxValidateOptions(opts); err != nil {
		return TexNormalFixReport{}, err
	}
	if err := tnfxCheckOutputExt(outPath); err != nil {
		return TexNormalFixReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexNormalFixReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexNormalFixReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	out, report, err := TexNormalFix(src, opts)
	if err != nil {
		return TexNormalFixReport{}, err
	}

	if err := tnfxWriteImage(outPath, out); err != nil {
		return TexNormalFixReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tnfxValidateOptions(opts TexNormalFixOptions) error {
	if math.IsNaN(opts.Strength) || math.IsInf(opts.Strength, 0) || opts.Strength < 0.0 {
		return fmt.Errorf("media: strength must be finite and >= 0, got %v", opts.Strength)
	}
	if math.IsNaN(opts.ClampZ) || math.IsInf(opts.ClampZ, 0) || opts.ClampZ < 0.0 || opts.ClampZ > 1.0 {
		return fmt.Errorf("media: clamp-z must be finite and between 0 and 1, got %v", opts.ClampZ)
	}
	return nil
}

func tnfxDecodeChannel(c uint8) float64 {
	v := (float64(c) - 128.0) / 127.0
	if v < -1.0 {
		return -1.0
	}
	if v > 1.0 {
		return 1.0
	}
	return v
}

func tnfxEncodeChannel(v float64) uint8 {
	return uint8(math.Round(mediatexpack.Clamp01(v*0.5+0.5) * 255.0))
}

func tnfxReconstructZ(nx, ny float64) float64 {
	z2 := 1.0 - nx*nx - ny*ny
	if z2 <= 0.0 {
		return 0.0
	}
	return math.Sqrt(z2)
}

func tnfxCheckOutputExt(path string) error {
	ext := strings.ToLower(filepath.Ext(path))
	switch ext {
	case ".png", ".jpg", ".jpeg":
		return nil
	default:
		return diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}
}

func tnfxWriteImage(path string, img *image.NRGBA) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("media: mkdir %s: %w", filepath.Dir(path), err)
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".jpg", ".jpeg":
		return mediaexr.WriteFileAtomic(path, func(w io.Writer) error {
			return jpeg.Encode(w, img, &jpeg.Options{Quality: 92})
		})
	default:
		return mediaexr.WritePNG(path, img)
	}
}

func tnfxRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
