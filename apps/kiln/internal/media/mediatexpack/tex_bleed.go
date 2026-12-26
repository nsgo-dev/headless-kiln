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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexBleedOptions configures BleedTextureAlpha and BleedTextureAlphaFile.
// Use DefaultTexBleedOptions when overriding PreserveAlpha to false; a bare
// zero-value TexBleedOptions{} runs a full-image alpha bleed with AlphaCutoff=0,
// Radius=0, PreserveAlpha=true and Tile=false.
type TexBleedOptions struct {
	AlphaCutoff      uint8
	Radius           int
	PreserveAlpha    bool
	PreserveAlphaSet bool
	Tile             bool
}

// DefaultTexBleedOptions returns alpha-bleed options with all defaults explicitly set.
func DefaultTexBleedOptions() TexBleedOptions {
	return TexBleedOptions{
		AlphaCutoff:      0,
		Radius:           0,
		PreserveAlpha:    true,
		PreserveAlphaSet: true,
		Tile:             false,
	}
}

// TexBleedReport summarizes a completed alpha-bleed pass.
type TexBleedReport struct {
	Input             string `json:"input,omitempty"`
	Output            string `json:"output,omitempty"`
	Width             int    `json:"width"`
	Height            int    `json:"height"`
	AlphaCutoff       uint8  `json:"alphaCutoff"`
	Radius            int    `json:"radius"`
	PassesRun         int    `json:"passesRun"`
	OpaquePixels      int    `json:"opaquePixels"`
	TransparentPixels int    `json:"transparentPixels"`
	PixelsFilled      int    `json:"pixelsFilled"`
}

type tbldResolved struct {
	alphaCutoff   uint8
	radius        int
	preserveAlpha bool
	tile          bool
}

type tbldNeighbor struct {
	dx, dy int
	w      float64
}

var tbldNeighbors = [8]tbldNeighbor{
	{dx: 0, dy: -1, w: 1.0},
	{dx: 1, dy: 0, w: 1.0},
	{dx: 0, dy: 1, w: 1.0},
	{dx: -1, dy: 0, w: 1.0},
	{dx: -1, dy: -1, w: 0.7071},
	{dx: 1, dy: -1, w: 0.7071},
	{dx: 1, dy: 1, w: 0.7071},
	{dx: -1, dy: 1, w: 0.7071},
}

type tbldUpdate struct {
	idx     int
	r, g, b float64
}

// BleedTextureAlpha fills transparent pixels (alpha <= AlphaCutoff) with the
// isotropic 8-neighbor breadth-first extruded RGB color of their nearest opaque
// neighbors while leaving the original alpha channel intact (unless PreserveAlpha
// is explicitly false, in which case bled pixels receive A=255 for inspection).
func BleedTextureAlpha(src image.Image, opts TexBleedOptions) (*image.NRGBA, TexBleedReport, error) {
	if src == nil {
		return nil, TexBleedReport{}, fmt.Errorf("media: input image is nil")
	}
	in := InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexBleedReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tbldResolveOptions(opts)
	if err != nil {
		return nil, TexBleedReport{}, err
	}

	out := tbldCloneNRGBA(in)
	n := w * h
	filled := make([]bool, n)
	transparent := make([]bool, n)
	colR := make([]float64, n)
	colG := make([]float64, n)
	colB := make([]float64, n)

	var opaquePixels, transparentPixels int
	for y := range h {
		so := y * in.Stride
		rowOff := y * w
		for x := range w {
			po := so + x*4
			idx := rowOff + x
			if in.Pix[po+3] > cfg.alphaCutoff {
				filled[idx] = true
				colR[idx] = float64(in.Pix[po+0])
				colG[idx] = float64(in.Pix[po+1])
				colB[idx] = float64(in.Pix[po+2])
				opaquePixels++
			} else {
				transparent[idx] = true
				transparentPixels++
			}
		}
	}

	report := TexBleedReport{
		Width:             w,
		Height:            h,
		AlphaCutoff:       cfg.alphaCutoff,
		Radius:            cfg.radius,
		OpaquePixels:      opaquePixels,
		TransparentPixels: transparentPixels,
	}

	if opaquePixels == 0 || transparentPixels == 0 {
		return out, report, nil
	}

	queued := make([]bool, n)
	frontier := make([]int, 0, min(n, 4*(w+h)))
	for y := range h {
		rowOff := y * w
		for x := range w {
			idx := rowOff + x
			if filled[idx] {
				continue
			}
			for _, nb := range tbldNeighbors {
				nx, ny, ok := tbldStep(x+nb.dx, y+nb.dy, w, h, cfg.tile)
				if ok && filled[ny*w+nx] {
					queued[idx] = true
					frontier = append(frontier, idx)
					break
				}
			}
		}
	}

	var (
		passesRun    int
		pixelsFilled int
		nextFrontier []int
		updates      []tbldUpdate
	)

	for len(frontier) > 0 && (cfg.radius == 0 || passesRun < cfg.radius) {
		passesRun++
		updates = updates[:0]
		for _, idx := range frontier {
			x := idx % w
			y := idx / w
			var sr, sg, sb, sw float64
			for _, nb := range tbldNeighbors {
				nx, ny, ok := tbldStep(x+nb.dx, y+nb.dy, w, h, cfg.tile)
				if !ok {
					continue
				}
				nIdx := ny*w + nx
				if !filled[nIdx] {
					continue
				}
				sr += colR[nIdx] * nb.w
				sg += colG[nIdx] * nb.w
				sb += colB[nIdx] * nb.w
				sw += nb.w
			}
			if sw > 0 {
				updates = append(updates, tbldUpdate{
					idx: idx,
					r:   sr / sw,
					g:   sg / sw,
					b:   sb / sw,
				})
			}
		}
		if len(updates) == 0 {
			break
		}

		for _, u := range updates {
			filled[u.idx] = true
			colR[u.idx] = u.r
			colG[u.idx] = u.g
			colB[u.idx] = u.b
			pixelsFilled++
		}

		nextFrontier = nextFrontier[:0]
		for _, u := range updates {
			x := u.idx % w
			y := u.idx / w
			for _, nb := range tbldNeighbors {
				nx, ny, ok := tbldStep(x+nb.dx, y+nb.dy, w, h, cfg.tile)
				if !ok {
					continue
				}
				nIdx := ny*w + nx
				if !filled[nIdx] && !queued[nIdx] {
					queued[nIdx] = true
					nextFrontier = append(nextFrontier, nIdx)
				}
			}
		}
		frontier, nextFrontier = nextFrontier, frontier
	}

	for y := range h {
		do := y * out.Stride
		rowOff := y * w
		for x := range w {
			idx := rowOff + x
			if !transparent[idx] || !filled[idx] {
				continue
			}
			po := do + x*4
			out.Pix[po+0] = tbldQuantizeU8(colR[idx])
			out.Pix[po+1] = tbldQuantizeU8(colG[idx])
			out.Pix[po+2] = tbldQuantizeU8(colB[idx])
			if !cfg.preserveAlpha {
				out.Pix[po+3] = 255
			}
		}
	}

	report.PassesRun = passesRun
	report.PixelsFilled = pixelsFilled
	return out, report, nil
}

// BleedTextureAlphaFile reads an image from inPath, applies BleedTextureAlpha,
// and atomically writes the resulting PNG (preserving alpha) to outPath.
func BleedTextureAlphaFile(inPath, outPath string, opts TexBleedOptions) (TexBleedReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexBleedReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexBleedReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tbldResolveOptions(opts); err != nil {
		return TexBleedReport{}, err
	}

	ext := strings.ToLower(filepath.Ext(outPath))
	if ext != ".png" {
		return TexBleedReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexBleedReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexBleedReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := BleedTextureAlpha(src, opts)
	if err != nil {
		return TexBleedReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexBleedReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexBleedReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tbldResolveOptions(opts TexBleedOptions) (tbldResolved, error) {
	if opts.AlphaCutoff > 254 {
		return tbldResolved{}, fmt.Errorf("media: alpha-cutoff must be between 0 and 254, got %d", opts.AlphaCutoff)
	}
	if opts.Radius < 0 {
		return tbldResolved{}, fmt.Errorf("media: radius must be >= 0, got %d", opts.Radius)
	}
	preserveAlpha := opts.PreserveAlpha
	if !opts.PreserveAlphaSet && !preserveAlpha {
		preserveAlpha = true
	}
	return tbldResolved{
		alphaCutoff:   opts.AlphaCutoff,
		radius:        opts.Radius,
		preserveAlpha: preserveAlpha,
		tile:          opts.Tile,
	}, nil
}

func tbldCloneNRGBA(in *image.NRGBA) *image.NRGBA {
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	cp := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		copy(cp.Pix[y*cp.Stride:y*cp.Stride+w*4], in.Pix[y*in.Stride:y*in.Stride+w*4])
	}
	return cp
}

func tbldStep(x, y, w, h int, tile bool) (int, int, bool) {
	if tile {
		if x < 0 {
			x += w
		} else if x >= w {
			x -= w
		}
		if y < 0 {
			y += h
		} else if y >= h {
			y -= h
		}
		return x, y, true
	}
	if x < 0 || x >= w || y < 0 || y >= h {
		return 0, 0, false
	}
	return x, y, true
}

func tbldQuantizeU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(math.Round(v))
}
