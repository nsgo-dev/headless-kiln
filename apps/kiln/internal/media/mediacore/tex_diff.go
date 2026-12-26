package mediacore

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

// TexDiffVisual names a visual diff output style.
type TexDiffVisual string

const (
	TexDiffVisualHeatmap    TexDiffVisual = "heatmap"
	TexDiffVisualAbs        TexDiffVisual = "abs"
	TexDiffVisualOverlay    TexDiffVisual = "overlay"
	TexDiffVisualSideBySide TexDiffVisual = "side-by-side"
	// TexDiffVisualPanel is a labelled A | B | DIFF sheet whose DIFF panel shows mismatched pixels in a magenta-red heat over B's dimmed grayscale, boxed in cyan.
	TexDiffVisualPanel TexDiffVisual = "panel"
)

// ListTexDiffVisuals returns all supported visual diff modes in deterministic order.
func ListTexDiffVisuals() []TexDiffVisual {
	return []TexDiffVisual{
		TexDiffVisualHeatmap,
		TexDiffVisualAbs,
		TexDiffVisualOverlay,
		TexDiffVisualSideBySide,
		TexDiffVisualPanel,
	}
}

// ParseTexDiffVisual parses a visual diff mode name.
func ParseTexDiffVisual(s string) (TexDiffVisual, error) {
	v := TexDiffVisual(strings.ToLower(strings.TrimSpace(s)))
	switch v {
	case TexDiffVisualHeatmap,
		TexDiffVisualAbs,
		TexDiffVisualOverlay,
		TexDiffVisualSideBySide,
		TexDiffVisualPanel:
		return v, nil
	default:
		return "", fmt.Errorf("unknown visual mode %q (want heatmap, abs, overlay, side-by-side or panel)", s)
	}
}

// TexDiffOptions configures DiffTextureImages and DiffTextureFiles.
// Use DefaultTexDiffOptions when overriding defaults to zero (such as ChannelTol: 0
// or MaxMismatchPct: 0); a bare zero-value TexDiffOptions{} uses ChannelTol 3,
// MaxMismatchPct 0.5, Amplify 8.0 and Visual heatmap.
type TexDiffOptions struct {
	ChannelTol        int
	ChannelTolSet     bool
	MaxMismatchPct    float64
	MaxMismatchPctSet bool
	MinPSNR           float64
	Amplify           float64
	AmplifySet        bool
	Visual            TexDiffVisual
	CompareAlpha      bool
}

// DefaultTexDiffOptions returns texture diff options with all defaults explicitly set.
func DefaultTexDiffOptions() TexDiffOptions {
	return TexDiffOptions{
		ChannelTol:        3,
		ChannelTolSet:     true,
		MaxMismatchPct:    0.5,
		MaxMismatchPctSet: true,
		MinPSNR:           0,
		Amplify:           8.0,
		AmplifySet:        true,
		Visual:            TexDiffVisualHeatmap,
		CompareAlpha:      false,
	}
}

// TexDiffReport summarizes quantitative image regression metrics and pass/fail status.
type TexDiffReport struct {
	ImageA           string  `json:"imageA,omitempty"`
	ImageB           string  `json:"imageB,omitempty"`
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Visual           string  `json:"visual"`
	MAE              float64 `json:"mae"`
	RMSE             float64 `json:"rmse"`
	PSNR             float64 `json:"psnr"`
	MaxChannelDiff   int     `json:"maxChannelDiff"`
	MismatchedPixels int     `json:"mismatchedPixels"`
	TotalPixels      int     `json:"totalPixels"`
	MismatchPct      float64 `json:"mismatchPct"`
	// DiffBBox is the bounding box of the mismatched pixels as x, y, width, height; empty when none mismatch.
	DiffBBox []int `json:"diffBBox,omitempty"`
	Pass     bool  `json:"pass"`
}

type tdifResolved struct {
	channelTol     int
	maxMismatchPct float64
	minPSNR        float64
	amplify        float64
	visual         TexDiffVisual
	compareAlpha   bool
}

const tdifMaxPSNR = 99.99

// DiffTextureImages compares two equal-sized images on the CPU, computes MAE, RMSE,
// PSNR, MaxChannelDiff and mismatched pixel statistics, and renders a deterministic
// visual diff image in the requested style.
func DiffTextureImages(a, b image.Image, opts TexDiffOptions) (*image.NRGBA, TexDiffReport, error) {
	if a == nil {
		return nil, TexDiffReport{}, fmt.Errorf("media: image A is nil")
	}
	if b == nil {
		return nil, TexDiffReport{}, fmt.Errorf("media: image B is nil")
	}

	cfg, err := tdifResolveOptions(opts)
	if err != nil {
		return nil, TexDiffReport{}, err
	}

	imgA := mediatexpack.InternalToNRGBA(a)
	imgB := mediatexpack.InternalToNRGBA(b)
	wA, hA := imgA.Bounds().Dx(), imgA.Bounds().Dy()
	wB, hB := imgB.Bounds().Dx(), imgB.Bounds().Dy()
	if wA <= 0 || hA <= 0 {
		return nil, TexDiffReport{}, fmt.Errorf("media: image A is empty (%dx%d)", wA, hA)
	}
	if wB <= 0 || hB <= 0 {
		return nil, TexDiffReport{}, fmt.Errorf("media: image B is empty (%dx%d)", wB, hB)
	}
	if wA != wB || hA != hB {
		return nil, TexDiffReport{}, fmt.Errorf("media: image dimensions differ: %dx%d vs %dx%d", wA, hA, wB, hB)
	}

	w, h := wA, hA
	channels := 3
	if cfg.compareAlpha {
		channels = 4
	}

	var (
		sumAbs           float64
		sumSq            float64
		maxChannelDiff   int
		mismatchedPixels int
		minX, minY       = w, h
		maxX, maxY       = -1, -1
	)

	for y := range h {
		rowA := y * imgA.Stride
		rowB := y * imgB.Stride
		for x := range w {
			offA := rowA + x*4
			offB := rowB + x*4
			dr := tdifAbsDiff8(imgA.Pix[offA+0], imgB.Pix[offB+0])
			dg := tdifAbsDiff8(imgA.Pix[offA+1], imgB.Pix[offB+1])
			db := tdifAbsDiff8(imgA.Pix[offA+2], imgB.Pix[offB+2])

			pMax := dr
			if dg > pMax {
				pMax = dg
			}
			if db > pMax {
				pMax = db
			}

			sumAbs += float64(dr + dg + db)
			sumSq += float64(dr*dr + dg*dg + db*db)

			if cfg.compareAlpha {
				da := tdifAbsDiff8(imgA.Pix[offA+3], imgB.Pix[offB+3])
				if da > pMax {
					pMax = da
				}
				sumAbs += float64(da)
				sumSq += float64(da * da)
			}

			if pMax > maxChannelDiff {
				maxChannelDiff = pMax
			}
			if pMax > cfg.channelTol {
				mismatchedPixels++
				minX, minY = min(minX, x), min(minY, y)
				maxX, maxY = max(maxX, x), max(maxY, y)
			}
		}
	}

	totalPixels := w * h
	totalSamples := float64(totalPixels * channels)
	mae := sumAbs / totalSamples
	rmse := math.Sqrt(sumSq / totalSamples)
	psnr := tdifMaxPSNR
	if rmse > 0 {
		psnr = 20.0 * math.Log10(255.0/rmse)
		if psnr > tdifMaxPSNR {
			psnr = tdifMaxPSNR
		}
	}
	mismatchPct := float64(mismatchedPixels) / float64(totalPixels) * 100.0
	pass := mismatchPct <= cfg.maxMismatchPct && (cfg.minPSNR <= 0 || psnr >= cfg.minPSNR)

	var bbox []int
	if mismatchedPixels > 0 {
		bbox = []int{minX, minY, maxX - minX + 1, maxY - minY + 1}
	}
	var vis *image.NRGBA
	if cfg.visual == TexDiffVisualPanel {
		vis = tdifRenderPanel(imgA, imgB, cfg, bbox)
	} else {
		vis = tdifRenderVisual(imgA, imgB, cfg)
	}

	report := TexDiffReport{
		Width:            w,
		Height:           h,
		Visual:           string(cfg.visual),
		MAE:              mae,
		RMSE:             rmse,
		PSNR:             psnr,
		MaxChannelDiff:   maxChannelDiff,
		MismatchedPixels: mismatchedPixels,
		TotalPixels:      totalPixels,
		MismatchPct:      mismatchPct,
		DiffBBox:         bbox,
		Pass:             pass,
	}
	return vis, report, nil
}

// DiffTextureFiles decodes two PNG or JPEG images from pathA and pathB, computes
// regression metrics via DiffTextureImages, and when outPath is non-empty, atomically
// writes the visual diff image as PNG or JPEG.
func DiffTextureFiles(pathA, pathB, outPath string, opts TexDiffOptions) (TexDiffReport, error) {
	if strings.TrimSpace(pathA) == "" {
		return TexDiffReport{}, fmt.Errorf("media: image A path is empty")
	}
	if strings.TrimSpace(pathB) == "" {
		return TexDiffReport{}, fmt.Errorf("media: image B path is empty")
	}
	if _, err := tdifResolveOptions(opts); err != nil {
		return TexDiffReport{}, err
	}

	var ext string
	if strings.TrimSpace(outPath) != "" {
		ext = strings.ToLower(filepath.Ext(outPath))
		switch ext {
		case ".png", ".jpg", ".jpeg":
		default:
			return TexDiffReport{}, diag.Usagef("media: unsupported output extension %q (want .png, .jpg or .jpeg)", ext)
		}
	}

	imgA, err := tdifDecodeFile(pathA)
	if err != nil {
		return TexDiffReport{}, err
	}
	imgB, err := tdifDecodeFile(pathB)
	if err != nil {
		return TexDiffReport{}, err
	}

	vis, report, err := DiffTextureImages(imgA, imgB, opts)
	if err != nil {
		return TexDiffReport{}, err
	}

	report.ImageA = pathA
	report.ImageB = pathB

	if strings.TrimSpace(outPath) != "" {
		if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
			return TexDiffReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
		}
		switch ext {
		case ".jpg", ".jpeg":
			err = mediaexr.WriteFileAtomic(outPath, func(w io.Writer) error {
				return jpeg.Encode(w, vis, &jpeg.Options{Quality: 92})
			})
		default:
			err = mediaexr.WritePNG(outPath, vis)
		}
		if err != nil {
			return TexDiffReport{}, err
		}
		report.Output = outPath
	}

	return report, nil
}

func tdifDecodeFile(path string) (image.Image, error) {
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

func tdifResolveOptions(opts TexDiffOptions) (tdifResolved, error) {
	visual := opts.Visual
	if strings.TrimSpace(string(visual)) == "" {
		visual = TexDiffVisualHeatmap
	} else {
		var err error
		visual, err = ParseTexDiffVisual(string(visual))
		if err != nil {
			return tdifResolved{}, fmt.Errorf("media: %w", err)
		}
	}

	tol := opts.ChannelTol
	if !opts.ChannelTolSet && tol == 0 {
		tol = 3
	}
	if tol < 0 || tol > 255 {
		return tdifResolved{}, fmt.Errorf("media: channel tolerance must be between 0 and 255, got %d", tol)
	}

	maxMismatch := opts.MaxMismatchPct
	if !opts.MaxMismatchPctSet && maxMismatch == 0 {
		maxMismatch = 0.5
	}
	if err := tdifCheckRange("max-mismatch-pct", maxMismatch, 0, 100); err != nil {
		return tdifResolved{}, err
	}

	if math.IsNaN(opts.MinPSNR) || math.IsInf(opts.MinPSNR, 0) || opts.MinPSNR < 0 {
		return tdifResolved{}, fmt.Errorf("media: min-psnr must be >= 0 and finite, got %v", opts.MinPSNR)
	}

	amplify := opts.Amplify
	if !opts.AmplifySet && amplify == 0 {
		amplify = 8.0
	}
	if err := tdifCheckRange("amplify", amplify, 1.0, 64.0); err != nil {
		return tdifResolved{}, err
	}

	return tdifResolved{
		channelTol:     tol,
		maxMismatchPct: maxMismatch,
		minPSNR:        opts.MinPSNR,
		amplify:        amplify,
		visual:         visual,
		compareAlpha:   opts.CompareAlpha,
	}, nil
}

func tdifCheckRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return fmt.Errorf("media: %s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tdifAbsDiff8(a, b uint8) int {
	if a >= b {
		return int(a - b)
	}
	return int(b - a)
}

func tdifClampU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}

// tdifInfernoColor maps a normalized error value t in [0, 1] to an Inferno-style
// false-color RGB triple using deterministic piecewise-linear interpolation.
func tdifInfernoColor(t float64) (r, g, b uint8) {
	t = mediatexpack.Clamp01(t)
	stops := [6][3]float64{
		{0.0, 0.0, 4.0},
		{66.0, 10.0, 104.0},
		{147.0, 38.0, 103.0},
		{221.0, 81.0, 58.0},
		{252.0, 165.0, 10.0},
		{252.0, 255.0, 164.0},
	}
	scaled := t * float64(len(stops)-1)
	idx := int(scaled)
	if idx >= len(stops)-1 {
		last := stops[len(stops)-1]
		return tdifClampU8(last[0]), tdifClampU8(last[1]), tdifClampU8(last[2])
	}
	frac := scaled - float64(idx)
	c0 := stops[idx]
	c1 := stops[idx+1]
	r = tdifClampU8(c0[0] + (c1[0]-c0[0])*frac)
	g = tdifClampU8(c0[1] + (c1[1]-c0[1])*frac)
	b = tdifClampU8(c0[2] + (c1[2]-c0[2])*frac)
	return r, g, b
}

func tdifRenderVisual(imgA, imgB *image.NRGBA, cfg tdifResolved) *image.NRGBA {
	w, h := imgA.Bounds().Dx(), imgA.Bounds().Dy()
	outW := w
	if cfg.visual == TexDiffVisualSideBySide {
		outW = w * 3
	}
	out := image.NewNRGBA(image.Rect(0, 0, outW, h))

	for y := range h {
		rowA := y * imgA.Stride
		rowB := y * imgB.Stride
		rowO := y * out.Stride
		for x := range w {
			offA := rowA + x*4
			offB := rowB + x*4

			ar, ag, ab, aa := imgA.Pix[offA+0], imgA.Pix[offA+1], imgA.Pix[offA+2], imgA.Pix[offA+3]
			br, bg, bb, ba := imgB.Pix[offB+0], imgB.Pix[offB+1], imgB.Pix[offB+2], imgB.Pix[offB+3]

			dr := tdifAbsDiff8(ar, br)
			dg := tdifAbsDiff8(ag, bg)
			db := tdifAbsDiff8(ab, bb)
			pMax := dr
			if dg > pMax {
				pMax = dg
			}
			if db > pMax {
				pMax = db
			}
			if cfg.compareAlpha {
				if da := tdifAbsDiff8(aa, ba); da > pMax {
					pMax = da
				}
			}

			switch cfg.visual {
			case TexDiffVisualHeatmap:
				t := mediatexpack.Clamp01(float64(pMax) / 255.0 * cfg.amplify)
				hr, hg, hb := tdifInfernoColor(t)
				qo := rowO + x*4
				out.Pix[qo+0] = hr
				out.Pix[qo+1] = hg
				out.Pix[qo+2] = hb
				out.Pix[qo+3] = 255

			case TexDiffVisualAbs:
				qo := rowO + x*4
				out.Pix[qo+0] = tdifClampU8(float64(dr) * cfg.amplify)
				out.Pix[qo+1] = tdifClampU8(float64(dg) * cfg.amplify)
				out.Pix[qo+2] = tdifClampU8(float64(db) * cfg.amplify)
				out.Pix[qo+3] = 255

			case TexDiffVisualOverlay:
				qo := rowO + x*4
				if pMax > cfg.channelTol {
					intensity := mediatexpack.Clamp01(0.45 + 0.55*(float64(pMax)/255.0)*cfg.amplify)
					out.Pix[qo+0] = tdifClampU8(255.0 * intensity)
					out.Pix[qo+1] = tdifClampU8(32.0 * intensity)
					out.Pix[qo+2] = tdifClampU8(220.0 * intensity)
					out.Pix[qo+3] = 255
				} else {
					out.Pix[qo+0] = tdifClampU8(float64(ar) * 0.35)
					out.Pix[qo+1] = tdifClampU8(float64(ag) * 0.35)
					out.Pix[qo+2] = tdifClampU8(float64(ab) * 0.35)
					out.Pix[qo+3] = 255
				}

			case TexDiffVisualSideBySide:
				// Left panel: image A.
				qA := rowO + x*4
				out.Pix[qA+0] = ar
				out.Pix[qA+1] = ag
				out.Pix[qA+2] = ab
				out.Pix[qA+3] = aa

				// Middle panel: image B.
				qB := rowO + (w+x)*4
				out.Pix[qB+0] = br
				out.Pix[qB+1] = bg
				out.Pix[qB+2] = bb
				out.Pix[qB+3] = ba

				// Right panel: heatmap.
				t := mediatexpack.Clamp01(float64(pMax) / 255.0 * cfg.amplify)
				hr, hg, hb := tdifInfernoColor(t)
				qH := rowO + (2*w+x)*4
				out.Pix[qH+0] = hr
				out.Pix[qH+1] = hg
				out.Pix[qH+2] = hb
				out.Pix[qH+3] = 255
			}
		}
	}

	return out
}

// tdifRenderPanel builds the labelled A | B | DIFF sheet: the DIFF panel marks each pixel that mismatches beyond the channel tolerance and draws a cyan box around them, the bounding box bbox (x, y, width, height), when any do.
func tdifRenderPanel(imgA, imgB *image.NRGBA, cfg tdifResolved, bbox []int) *image.NRGBA {
	w, h := imgA.Bounds().Dx(), imgA.Bounds().Dy()
	panelA := image.NewRGBA(image.Rect(0, 0, w, h))
	panelB := image.NewRGBA(image.Rect(0, 0, w, h))
	panelDiff := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			offA := y*imgA.Stride + x*4
			offB := y*imgB.Stride + x*4
			pMax := 0
			for c := range 3 {
				pMax = max(pMax, tdifAbsDiff8(imgA.Pix[offA+c], imgB.Pix[offB+c]))
			}
			if cfg.compareAlpha {
				pMax = max(pMax, tdifAbsDiff8(imgA.Pix[offA+3], imgB.Pix[offB+3]))
			}
			cb := toRGBA8(imgB.At(x, y))
			panelA.SetRGBA(x, y, toRGBA8(imgA.At(x, y)))
			panelB.SetRGBA(x, y, cb)
			panelDiff.SetRGBA(x, y, diffPanelPixel(pMax > cfg.channelTol, pMax, cb))
		}
	}
	if len(bbox) == 4 {
		drawDiffBBox(panelDiff, bbox[0], bbox[1], bbox[0]+bbox[2]-1, bbox[1]+bbox[3]-1)
	}
	return mediatexpack.InternalToNRGBA(LabeledSheet([]*image.RGBA{panelA, panelB, panelDiff}, []string{"A", "B", "DIFF"}, 3))
}
