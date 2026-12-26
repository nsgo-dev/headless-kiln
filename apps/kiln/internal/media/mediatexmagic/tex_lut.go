package mediatexmagic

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
)

// TexLUTGenOptions configures GenerateLUTFile.
type TexLUTGenOptions struct {
	// Grade is the look the LUT holds; Format and Size take the place of its Size.
	Grade mediatrimsheet.ColorGradeOptions
	// Format is strip, the default, hald or cube.
	Format string
	// Size is the number of colours along each axis of the cube: 2 to 65 for a strip, 16 when 0, and for a .cube file, 32 when 0, and a square number from 4 to 256 for a Hald CLUT, 64 when 0.
	Size int
}

// TexLUTApplyOptions configures ApplyLUTFile.
type TexLUTApplyOptions struct {
	// LUTPath is a strip or Hald CLUT image, which takes the place of Grade.
	LUTPath string
	// Grade is the look to apply without LUTPath, through a cube of Grade.Size colours along each axis.
	Grade         mediatrimsheet.ColorGradeOptions
	Strength      float64
	PreserveAlpha bool
}

// TexLUTReport summarizes a LUT generation or application pass.
type TexLUTReport struct {
	Mode     string  `json:"mode"`
	Format   string  `json:"format,omitempty"`
	Input    string  `json:"input,omitempty"`
	LUT      string  `json:"lut,omitempty"`
	Output   string  `json:"output,omitempty"`
	Preset   string  `json:"preset,omitempty"`
	LUTSize  int     `json:"lutSize"`
	Width    int     `json:"width,omitempty"`
	Height   int     `json:"height,omitempty"`
	Strength float64 `json:"strength"`
}

// ResolveTexLUTSize returns the number of colours along each axis of a LUT in format when size is asked for, 0 being the format's default.
func ResolveTexLUTSize(format string, size int) (int, error) {
	switch format {
	case mediatrimsheet.LUTFormatStrip, mediatrimsheet.LUTFormatCube:
		if size == 0 {
			size = 16
			if format == mediatrimsheet.LUTFormatCube {
				size = mediatrimsheet.DefaultColorLUTSize
			}
		}
		if size < mediatrimsheet.MinColorLUTSize || size > mediatrimsheet.MaxColorLUTSize {
			return 0, fmt.Errorf("size must be %d..%d for a %s, got %d", mediatrimsheet.MinColorLUTSize, mediatrimsheet.MaxColorLUTSize, format, size)
		}
	case mediatrimsheet.LUTFormatHald:
		if size == 0 {
			size = 64
		}
		if level := tlutHaldLevel(size); level*level != size || level < mediatrimsheet.MinHaldLevel || level > mediatrimsheet.MaxHaldLevel {
			return 0, fmt.Errorf("size must be a square number from 4 to 256 for a hald, such as 16, 25, 36 or 64, got %d", size)
		}
	default:
		return 0, fmt.Errorf("format must be strip, hald or cube, got %q", format)
	}
	return size, nil
}

// tlutHaldLevel returns the level of a Hald CLUT whose cube has size colours along each axis, its square root.
func tlutHaldLevel(size int) int {
	return int(math.Round(math.Sqrt(float64(max(size, 0)))))
}

// GenerateLUTFile writes a 3D LUT to outPath: a .png strip or Hald CLUT, or a .cube text file.
func GenerateLUTFile(outPath string, opts TexLUTGenOptions) (TexLUTReport, error) {
	format := opts.Format
	if format == "" {
		format = mediatrimsheet.LUTFormatStrip
	}
	size, err := ResolveTexLUTSize(format, opts.Size)
	if err != nil {
		return TexLUTReport{}, fmt.Errorf("media: LUT %w", err)
	}
	want := ".png"
	if format == mediatrimsheet.LUTFormatCube {
		want = ".cube"
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != want {
		return TexLUTReport{}, diag.Usagef("media: a %s LUT is written as %s, got the output %q", format, want, outPath)
	}

	grade := opts.Grade
	grade.Size = size
	if format == mediatrimsheet.LUTFormatHald {
		grade.Size = 0 // a Hald CLUT evaluates the look at each of its own colours
	}
	if grade, err = grade.Normalized(); err != nil {
		return TexLUTReport{}, fmt.Errorf("media: %w", err)
	}
	var img *image.NRGBA
	var cube []byte
	if format == mediatrimsheet.LUTFormatHald {
		if img, err = mediatrimsheet.GenerateHaldImage(grade, tlutHaldLevel(size)); err != nil {
			return TexLUTReport{}, fmt.Errorf("media: %w", err)
		}
	} else {
		lut, err := mediatrimsheet.GenerateColorLUT(grade)
		if err != nil {
			return TexLUTReport{}, fmt.Errorf("media: %w", err)
		}
		if format == mediatrimsheet.LUTFormatCube {
			cube = lut.EncodeCube()
		} else {
			img = lut.StripImage()
		}
	}

	report := TexLUTReport{Mode: "gen", Format: format, Output: outPath, Preset: string(grade.Preset), LUTSize: size, Strength: 1}
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexLUTReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if img == nil {
		return report, mediaexr.WriteFile(outPath, cube)
	}
	report.Width, report.Height = img.Bounds().Dx(), img.Bounds().Dy()
	return report, mediaexr.WritePNG(outPath, img)
}

// ApplyLUTFile grades the PNG or JPEG image at inPath with a LUT image or a look and writes the result to outPath.
func ApplyLUTFile(inPath, outPath string, opts TexLUTApplyOptions) (TexLUTReport, error) {
	ext := strings.ToLower(filepath.Ext(outPath))
	switch ext {
	case ".png", ".jpg", ".jpeg":
	default:
		return TexLUTReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
	}
	if math.IsNaN(opts.Strength) || opts.Strength < 0 || opts.Strength > 1 {
		return TexLUTReport{}, fmt.Errorf("media: strength must be between 0 and 1, got %v", opts.Strength)
	}

	src, err := tlutDecode(inPath)
	if err != nil {
		return TexLUTReport{}, err
	}
	report := TexLUTReport{Mode: "apply", Input: inPath, LUT: opts.LUTPath, Output: outPath, Strength: opts.Strength}
	var lut *mediatrimsheet.ColorLUT3D
	if opts.LUTPath != "" {
		img, err := tlutDecode(opts.LUTPath)
		if err != nil {
			return TexLUTReport{}, err
		}
		if lut, report.Format, err = mediatrimsheet.ColorLUTFromImage(img); err != nil {
			return TexLUTReport{}, err
		}
	} else {
		grade, err := opts.Grade.Normalized()
		if err != nil {
			return TexLUTReport{}, fmt.Errorf("media: %w", err)
		}
		if lut, err = mediatrimsheet.GenerateColorLUT(grade); err != nil {
			return TexLUTReport{}, fmt.Errorf("media: %w", err)
		}
		report.Preset = string(grade.Preset)
	}
	out := lut.ApplyImage(src, opts.Strength, opts.PreserveAlpha)
	report.LUTSize, report.Width, report.Height = lut.Size, out.Bounds().Dx(), out.Bounds().Dy()

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexLUTReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if ext == ".png" {
		return report, mediaexr.WritePNG(outPath, out)
	}
	return report, mediaexr.WriteFileAtomic(outPath, func(w io.Writer) error {
		return jpeg.Encode(w, out, &jpeg.Options{Quality: 92})
	})
}

func tlutDecode(path string) (image.Image, error) {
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
