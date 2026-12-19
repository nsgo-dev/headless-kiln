package mediatexpack

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

const (
	tbndMaxAlphaThreshold = 254
	tbndMaxMargin         = 256
)

// TexBoundsOptions configures AnalyzeTextureBounds and AnalyzeTextureBoundsFile.
type TexBoundsOptions struct {
	// AlphaThreshold is the exclusive alpha cutoff (0..254); pixels with A > AlphaThreshold are visible.
	AlphaThreshold uint8
	// Margin adds transparent pixel padding around the trimmed bounding box (0..256).
	Margin int
	// Pow2 expands the trimmed canvas centered up to the next power-of-two width and height.
	Pow2 bool
	// Square pads the trimmed canvas centered to max(w, h) x max(w, h).
	Square bool
}

// TexBoundsRect is a pixel-aligned bounding rectangle.
type TexBoundsRect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// TexBoundsReport summarizes a texture's alpha channel audit and tight bounding box.
type TexBoundsReport struct {
	Input                string        `json:"input,omitempty"`
	Output               string        `json:"output,omitempty"`
	Width                int           `json:"width"`
	Height               int           `json:"height"`
	TrimmedWidth         int           `json:"trimmedWidth"`
	TrimmedHeight        int           `json:"trimmedHeight"`
	BBox                 TexBoundsRect `json:"bbox"`
	HasContent           bool          `json:"hasContent"`
	OpaquePixels         int           `json:"opaquePixels"`
	SemiTransPixels      int           `json:"semiTransPixels"`
	TransparentPixels    int           `json:"transparentPixels"`
	OccupiedPct          float64       `json:"occupiedPct"`
	WastedAreaPct        float64       `json:"wastedAreaPct"`
	RecommendedAlphaMode string        `json:"recommendedAlphaMode"`
	PixelSavingsPct      float64       `json:"pixelSavingsPct"`
}

// AnalyzeTextureBounds inspects src's alpha channel, computes its tight non-transparent
// bounding box, recommends a glTF alpha mode ("OPAQUE", "MASK", or "BLEND"), and
// returns a deterministically trimmed NRGBA image (nil when the image has no visible pixels).
func AnalyzeTextureBounds(src image.Image, opts TexBoundsOptions) (*image.NRGBA, TexBoundsReport, error) {
	if src == nil {
		return nil, TexBoundsReport{}, fmt.Errorf("media: input image is nil")
	}
	if err := tbndValidateOptions(opts); err != nil {
		return nil, TexBoundsReport{}, err
	}

	in := InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexBoundsReport{}, fmt.Errorf("media: input image is empty (%dx%d)", w, h)
	}

	minX, minY := w, h
	maxX, maxY := -1, -1
	var opaquePixels, semiTransPixels, transparentPixels, occupiedPixels int

	for y := range h {
		row := y * in.Stride
		for x := range w {
			a := in.Pix[row+x*4+3]
			switch a {
			case 255:
				opaquePixels++
			case 0:
				transparentPixels++
			default:
				semiTransPixels++
			}
			if a > opts.AlphaThreshold {
				occupiedPixels++
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}

	total := w * h
	hasContent := occupiedPixels > 0
	alphaMode := tbndRecommendAlphaMode(opaquePixels, semiTransPixels, transparentPixels)

	report := TexBoundsReport{
		Width:                w,
		Height:               h,
		HasContent:           hasContent,
		OpaquePixels:         opaquePixels,
		SemiTransPixels:      semiTransPixels,
		TransparentPixels:    transparentPixels,
		OccupiedPct:          float64(occupiedPixels) / float64(total) * 100.0,
		RecommendedAlphaMode: alphaMode,
	}

	if !hasContent {
		report.WastedAreaPct = 100.0
		report.PixelSavingsPct = 100.0
		return nil, report, nil
	}

	bbox := TexBoundsRect{
		X: minX,
		Y: minY,
		W: maxX - minX + 1,
		H: maxY - minY + 1,
	}
	report.BBox = bbox
	report.WastedAreaPct = (1.0 - float64(bbox.W*bbox.H)/float64(total)) * 100.0

	trimW := bbox.W + 2*opts.Margin
	trimH := bbox.H + 2*opts.Margin
	if opts.Square {
		side := max(trimW, trimH)
		trimW, trimH = side, side
	}
	if opts.Pow2 {
		trimW = tbndNextPow2(trimW)
		trimH = tbndNextPow2(trimH)
	}

	report.TrimmedWidth = trimW
	report.TrimmedHeight = trimH
	report.PixelSavingsPct = (1.0 - float64(trimW*trimH)/float64(total)) * 100.0

	out := tbndTrimImage(in, bbox, trimW, trimH)
	return out, report, nil
}

// AnalyzeTextureBoundsFile decodes an image from inPath, analyzes its alpha bounds via
// AnalyzeTextureBounds, and when outPath is non-empty, atomically writes the trimmed PNG
// to outPath.
func AnalyzeTextureBoundsFile(inPath, outPath string, opts TexBoundsOptions) (TexBoundsReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexBoundsReport{}, fmt.Errorf("media: input path is empty")
	}
	if err := tbndValidateOptions(opts); err != nil {
		return TexBoundsReport{}, err
	}

	trimmedOut := strings.TrimSpace(outPath)
	if trimmedOut != "" {
		ext := strings.ToLower(filepath.Ext(trimmedOut))
		if ext != ".png" {
			return TexBoundsReport{}, fmt.Errorf("media: unsupported output extension %q (want .png)", ext)
		}
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexBoundsReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexBoundsReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := AnalyzeTextureBounds(src, opts)
	if err != nil {
		return TexBoundsReport{}, err
	}
	report.Input = inPath

	if trimmedOut != "" {
		if !report.HasContent || outImg == nil {
			return TexBoundsReport{}, fmt.Errorf("media: cannot write trimmed image %s: input has no pixels above alpha threshold %d", trimmedOut, opts.AlphaThreshold)
		}
		if err := os.MkdirAll(filepath.Dir(trimmedOut), 0o755); err != nil {
			return TexBoundsReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(trimmedOut), err)
		}
		if err := mediaexr.WritePNG(trimmedOut, outImg); err != nil {
			return TexBoundsReport{}, err
		}
		report.Output = trimmedOut
	}

	return report, nil
}

func tbndValidateOptions(opts TexBoundsOptions) error {
	if opts.AlphaThreshold > tbndMaxAlphaThreshold {
		return fmt.Errorf("media: alpha-threshold must be between 0 and %d, got %d", tbndMaxAlphaThreshold, opts.AlphaThreshold)
	}
	if opts.Margin < 0 || opts.Margin > tbndMaxMargin {
		return fmt.Errorf("media: margin must be between 0 and %d, got %d", tbndMaxMargin, opts.Margin)
	}
	return nil
}

func tbndRecommendAlphaMode(opaquePixels, semiTransPixels, transparentPixels int) string {
	if semiTransPixels > 0 {
		return "BLEND"
	}
	if transparentPixels > 0 {
		return "MASK"
	}
	_ = opaquePixels
	return "OPAQUE"
}

func tbndNextPow2(n int) int {
	if n <= 1 {
		return 1
	}
	p := 1
	for p < n {
		p <<= 1
	}
	return p
}

func tbndTrimImage(src *image.NRGBA, bbox TexBoundsRect, dstW, dstH int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	dstX := (dstW - bbox.W) / 2
	dstY := (dstH - bbox.H) / 2
	rowBytes := bbox.W * 4
	for y := range bbox.H {
		so := (bbox.Y+y)*src.Stride + bbox.X*4
		do := (dstY+y)*dst.Stride + dstX*4
		copy(dst.Pix[do:do+rowBytes], src.Pix[so:so+rowBytes])
	}
	return dst
}
