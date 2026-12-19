package mediatexpixelscale

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported padding modes for TexPad and TexPadFile.
const (
	TexPadModeDilate  = "dilate"
	TexPadModeVoronoi = "voronoi"
)

const (
	tpadDefaultPixels         = 16
	tpadDefaultAlphaThreshold = 0
	tpadMaxAlphaThreshold     = 254
)

// TexPadOptions configures UV island edge padding and gutter bleed dilation.
type TexPadOptions struct {
	Mode           string
	Pixels         int
	AlphaThreshold int
	PreserveAlpha  bool
	Wrap           bool
}

// DefaultTexPadOptions returns UV island padding options with standard defaults.
func DefaultTexPadOptions() TexPadOptions {
	return TexPadOptions{
		Mode:           TexPadModeDilate,
		Pixels:         tpadDefaultPixels,
		AlphaThreshold: tpadDefaultAlphaThreshold,
		PreserveAlpha:  false,
		Wrap:           false,
	}
}

// TexPadReport summarizes a completed UV island edge padding pass.
type TexPadReport struct {
	Input                string `json:"input,omitempty"`
	Output               string `json:"output,omitempty"`
	Width                int    `json:"width"`
	Height               int    `json:"height"`
	Mode                 string `json:"mode"`
	Pixels               int    `json:"pixels"`
	AlphaThreshold       int    `json:"alphaThreshold"`
	InitialValidPixels   int    `json:"initialValidPixels"`
	PaddedPixels         int    `json:"paddedPixels"`
	RemainingEmptyPixels int    `json:"remainingEmptyPixels"`
	PreserveAlpha        bool   `json:"preserveAlpha"`
	Wrap                 bool   `json:"wrap"`
}

type tpadResolved struct {
	mode           string
	pixels         int
	alphaThreshold uint8
	preserveAlpha  bool
	wrap           bool
}

type tpadPixelUpdate struct {
	idx int
	r   uint8
	g   uint8
	b   uint8
}

// ParseTexPadMode validates and normalizes a padding mode name.
func ParseTexPadMode(raw string) (string, error) {
	m := strings.ToLower(strings.TrimSpace(raw))
	if m == "" {
		return TexPadModeDilate, nil
	}
	switch m {
	case TexPadModeDilate, TexPadModeVoronoi:
		return m, nil
	default:
		return "", fmt.Errorf("media: mode must be %q or %q, got %q", TexPadModeDilate, TexPadModeVoronoi, raw)
	}
}

// TexPad dilates valid UV island border RGB colors into empty gutter pixels
// (pixels with alpha <= AlphaThreshold) to prevent mipmap and texture filtering
// seam halos.
func TexPad(img image.Image, opts TexPadOptions) (*image.NRGBA, TexPadReport, error) {
	if img == nil {
		return nil, TexPadReport{}, fmt.Errorf("media: input image is nil")
	}
	cfg, err := tpadResolveOptions(opts)
	if err != nil {
		return nil, TexPadReport{}, err
	}

	in := mediatexpack.InternalToNRGBA(img)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexPadReport{}, fmt.Errorf("media: input image is empty")
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	total := w * h
	valid := make([]bool, total)
	initialValid := 0

	for y := range h {
		so := y * in.Stride
		do := y * out.Stride
		row := y * w
		for x := range w {
			si := so + x*4
			di := do + x*4
			r := in.Pix[si+0]
			g := in.Pix[si+1]
			b := in.Pix[si+2]
			a := in.Pix[si+3]
			out.Pix[di+0] = r
			out.Pix[di+1] = g
			out.Pix[di+2] = b
			out.Pix[di+3] = a
			if a > cfg.alphaThreshold {
				valid[row+x] = true
				initialValid++
			}
		}
	}

	padded := 0
	if initialValid > 0 && initialValid < total {
		switch cfg.mode {
		case TexPadModeDilate:
			padded = tpadDilate(out, valid, w, h, cfg)
		case TexPadModeVoronoi:
			padded = tpadVoronoi(out, valid, w, h, cfg)
		}
	}

	remaining := total - initialValid - padded
	report := TexPadReport{
		Width:                w,
		Height:               h,
		Mode:                 cfg.mode,
		Pixels:               cfg.pixels,
		AlphaThreshold:       int(cfg.alphaThreshold),
		InitialValidPixels:   initialValid,
		PaddedPixels:         padded,
		RemainingEmptyPixels: remaining,
		PreserveAlpha:        cfg.preserveAlpha,
		Wrap:                 cfg.wrap,
	}
	return out, report, nil
}

// TexPadFile reads an input image from inPath, pads UV island gutters according
// to opts, and writes the deterministic 8-bit NRGBA PNG result to outPath.
func TexPadFile(inPath, outPath string, opts TexPadOptions) (TexPadReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexPadReport{}, fmt.Errorf("media: input path is required")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexPadReport{}, fmt.Errorf("media: output path is required")
	}
	if _, err := tpadResolveOptions(opts); err != nil {
		return TexPadReport{}, err
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexPadReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexPadReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := TexPad(src, opts)
	if err != nil {
		return TexPadReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexPadReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexPadReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tpadResolveOptions(opts TexPadOptions) (tpadResolved, error) {
	mode, err := ParseTexPadMode(opts.Mode)
	if err != nil {
		return tpadResolved{}, err
	}
	if opts.Pixels < 0 {
		return tpadResolved{}, fmt.Errorf("media: pixels must be >= 0, got %d", opts.Pixels)
	}
	if opts.AlphaThreshold < 0 || opts.AlphaThreshold > tpadMaxAlphaThreshold {
		return tpadResolved{}, fmt.Errorf("media: alpha-threshold must be in [0, %d], got %d", tpadMaxAlphaThreshold, opts.AlphaThreshold)
	}
	return tpadResolved{
		mode:           mode,
		pixels:         opts.Pixels,
		alphaThreshold: uint8(opts.AlphaThreshold),
		preserveAlpha:  opts.PreserveAlpha,
		wrap:           opts.Wrap,
	}, nil
}

var tpadDirs8 = [8][2]int{
	{-1, -1}, {0, -1}, {1, -1},
	{-1, 0}, {1, 0},
	{-1, 1}, {0, 1}, {1, 1},
}

func tpadDilate(out *image.NRGBA, valid []bool, w, h int, cfg tpadResolved) int {
	total := w * h
	inFrontier := make([]bool, total)
	frontier := make([]int, 0, w+h)

	// Collect empty pixels adjacent to any initially valid pixel.
	for y := range h {
		row := y * w
		for x := range w {
			idx := row + x
			if valid[idx] {
				continue
			}
			for _, d := range tpadDirs8 {
				nx, ny, ok := tpadNeighbor(x+d[0], y+d[1], w, h, cfg.wrap)
				if ok && valid[ny*w+nx] {
					inFrontier[idx] = true
					frontier = append(frontier, idx)
					break
				}
			}
		}
	}

	padded := 0
	updates := make([]tpadPixelUpdate, 0, len(frontier))
	nextFrontier := make([]int, 0, len(frontier))

	for pass := 0; len(frontier) > 0 && (cfg.pixels == 0 || pass < cfg.pixels); pass++ {
		updates = updates[:0]
		for _, idx := range frontier {
			x := idx % w
			y := idx / w
			var sumR, sumG, sumB, count int
			for _, d := range tpadDirs8 {
				nx, ny, ok := tpadNeighbor(x+d[0], y+d[1], w, h, cfg.wrap)
				if !ok || !valid[ny*w+nx] {
					continue
				}
				po := ny*out.Stride + nx*4
				sumR += int(out.Pix[po+0])
				sumG += int(out.Pix[po+1])
				sumB += int(out.Pix[po+2])
				count++
			}
			if count == 0 {
				continue
			}
			updates = append(updates, tpadPixelUpdate{
				idx: idx,
				r:   uint8((sumR + count/2) / count),
				g:   uint8((sumG + count/2) / count),
				b:   uint8((sumB + count/2) / count),
			})
		}

		if len(updates) == 0 {
			break
		}

		for _, u := range updates {
			x := u.idx % w
			y := u.idx / w
			po := y*out.Stride + x*4
			out.Pix[po+0] = u.r
			out.Pix[po+1] = u.g
			out.Pix[po+2] = u.b
			if !cfg.preserveAlpha {
				out.Pix[po+3] = 255
			}
			valid[u.idx] = true
		}
		padded += len(updates)

		nextFrontier = nextFrontier[:0]
		for _, u := range updates {
			x := u.idx % w
			y := u.idx / w
			for _, d := range tpadDirs8 {
				nx, ny, ok := tpadNeighbor(x+d[0], y+d[1], w, h, cfg.wrap)
				if !ok {
					continue
				}
				nIdx := ny*w + nx
				if !valid[nIdx] && !inFrontier[nIdx] {
					inFrontier[nIdx] = true
					nextFrontier = append(nextFrontier, nIdx)
				}
			}
		}
		frontier, nextFrontier = nextFrontier, frontier
	}

	return padded
}

func tpadNeighbor(x, y, w, h int, wrap bool) (int, int, bool) {
	if wrap {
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

const tpadInfDist2 int64 = math.MaxInt64 / 4

// tpadVoronoi computes the exact 2D squared Euclidean distance transform and
// nearest-valid-pixel coordinates using separable 1D parabola lower envelopes
// (Felzenszwalb & Huttenlocher), with exact toroidal wrapping when cfg.wrap is set.
func tpadVoronoi(out *image.NRGBA, valid []bool, w, h int, cfg tpadResolved) int {
	total := w * h
	distX2 := make([]int64, total)
	bestX := make([]int, total)

	// Pass 1: exact 1D nearest valid pixel along each row.
	for y := range h {
		row := y * w
		firstValid := -1
		for x := range w {
			if valid[row+x] {
				firstValid = x
				break
			}
		}
		if firstValid < 0 {
			for x := range w {
				distX2[row+x] = tpadInfDist2
				bestX[row+x] = -1
			}
			continue
		}

		if !cfg.wrap {
			last := -1
			for x := range w {
				if valid[row+x] {
					last = x
					distX2[row+x] = 0
					bestX[row+x] = x
				} else if last >= 0 {
					d := int64(x - last)
					distX2[row+x] = d * d
					bestX[row+x] = last
				} else {
					distX2[row+x] = tpadInfDist2
					bestX[row+x] = -1
				}
			}
			last = -1
			for x := w - 1; x >= 0; x-- {
				if valid[row+x] {
					last = x
				} else if last >= 0 {
					d := int64(last - x)
					d2 := d * d
					if d2 < distX2[row+x] {
						distX2[row+x] = d2
						bestX[row+x] = last
					}
				}
			}
		} else {
			var dist int64
			srcX := firstValid
			for step := range w {
				x := (firstValid + step) % w
				if valid[row+x] {
					dist = 0
					srcX = x
				} else {
					dist++
				}
				distX2[row+x] = dist * dist
				bestX[row+x] = srcX
			}
			dist = 0
			srcX = firstValid
			for step := range w {
				x := (firstValid - step + w) % w
				if valid[row+x] {
					dist = 0
					srcX = x
				} else {
					dist++
				}
				d2 := dist * dist
				if d2 < distX2[row+x] {
					distX2[row+x] = d2
					bestX[row+x] = srcX
				}
			}
		}
	}

	// Pass 2: exact 1D lower envelope of parabolas along each column.
	colN := h
	queryStart := 0
	if cfg.wrap {
		colN = 3 * h
		queryStart = h
	}
	f := make([]int64, colN)
	v := make([]int, colN)
	z := make([]float64, colN+1)

	maxDist2 := int64(cfg.pixels) * int64(cfg.pixels)
	padded := 0

	// Snapshot source RGB before writing padded pixels into out.
	srcPix := make([]uint8, len(out.Pix))
	copy(srcPix, out.Pix)

	for x := range w {
		if !cfg.wrap {
			for y := range h {
				f[y] = distX2[y*w+x]
			}
		} else {
			for y := range h {
				d := distX2[y*w+x]
				f[y] = d
				f[y+h] = d
				f[y+2*h] = d
			}
		}

		k := -1
		for q := range colN {
			if f[q] >= tpadInfDist2 {
				continue
			}
			if k < 0 {
				k = 0
				v[0] = q
				z[0] = math.Inf(-1)
				z[1] = math.Inf(1)
				continue
			}
			var s float64
			for {
				r := v[k]
				num := (f[q] + int64(q)*int64(q)) - (f[r] + int64(r)*int64(r))
				s = float64(num) / float64(2*(q-r))
				if s > z[k] {
					break
				}
				k--
				if k < 0 {
					break
				}
			}
			k++
			v[k] = q
			if k == 0 {
				z[0] = math.Inf(-1)
			} else {
				z[k] = s
			}
			z[k+1] = math.Inf(1)
		}

		if k < 0 {
			continue
		}

		envIdx := 0
		for y := range h {
			if valid[y*w+x] {
				continue
			}
			qy := queryStart + y
			for z[envIdx+1] < float64(qy) {
				envIdx++
			}
			bestQ := v[envIdx]
			dy := int64(qy - bestQ)
			d2 := f[bestQ] + dy*dy
			if cfg.pixels > 0 && d2 > maxDist2 {
				continue
			}

			srcY := bestQ % h
			srcX := bestX[srcY*w+x]
			si := srcY*out.Stride + srcX*4
			di := y*out.Stride + x*4
			out.Pix[di+0] = srcPix[si+0]
			out.Pix[di+1] = srcPix[si+1]
			out.Pix[di+2] = srcPix[si+2]
			if !cfg.preserveAlpha {
				out.Pix[di+3] = 255
			}
			padded++
		}
	}

	return padded
}
