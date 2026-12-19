package mediatrimsheet

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// Supported Worley / Voronoi synthesis modes.
const (
	TexWorleyModeF1        = "f1"
	TexWorleyModeF2        = "f2"
	TexWorleyModeF2F1      = "f2-f1"
	TexWorleyModeEdge      = "edge"
	TexWorleyModeSmoothF1  = "smooth-f1"
	TexWorleyModeCellColor = "cell-color"
)

// Supported Worley / Voronoi distance metrics.
const (
	TexWorleyMetricEuclidean = "euclidean"
	TexWorleyMetricManhattan = "manhattan"
	TexWorleyMetricChebyshev = "chebyshev"
)

// Bounds and defaults for TexWorleyOptions.
const (
	TexWorleyMinDim         = 16
	TexWorleyMaxDim         = 4096
	TexWorleyDefaultWidth   = 256
	TexWorleyDefaultHeight  = 256
	TexWorleyMinCells       = 1
	TexWorleyMaxCells       = 128
	TexWorleyDefaultCells   = 8
	TexWorleyMinOctaves     = 1
	TexWorleyMaxOctaves     = 6
	TexWorleyDefaultOctaves = 1
	TexWorleyDefaultJitter  = 1.0
	TexWorleyDefaultSmooth  = 0.25
	TexWorleyDefaultSeed    = int64(1)
)

// TexWorleyOptions configures TexWorley and TexWorleyFile.
type TexWorleyOptions struct {
	Width      int
	Height     int
	Mode       string
	Metric     string
	Cells      int
	Jitter     float64
	Octaves    int
	Smoothness float64
	Invert     bool
	Seed       int64
}

// DefaultTexWorleyOptions returns TexWorleyOptions populated with defaults.
func DefaultTexWorleyOptions() TexWorleyOptions {
	return TexWorleyOptions{
		Width:      TexWorleyDefaultWidth,
		Height:     TexWorleyDefaultHeight,
		Mode:       TexWorleyModeF1,
		Metric:     TexWorleyMetricEuclidean,
		Cells:      TexWorleyDefaultCells,
		Jitter:     TexWorleyDefaultJitter,
		Octaves:    TexWorleyDefaultOctaves,
		Smoothness: TexWorleyDefaultSmooth,
		Invert:     false,
		Seed:       TexWorleyDefaultSeed,
	}
}

// TexWorleyReport summarizes a synthesized seamless Worley / Voronoi cellular texture.
type TexWorleyReport struct {
	Output    string  `json:"output,omitempty"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	Mode      string  `json:"mode"`
	Metric    string  `json:"metric"`
	Cells     int     `json:"cells"`
	Octaves   int     `json:"octaves"`
	Jitter    float64 `json:"jitter"`
	Seed      int64   `json:"seed"`
	MinLuma   float64 `json:"minLuma"`
	MaxLuma   float64 `json:"maxLuma"`
	MeanLuma  float64 `json:"meanLuma"`
	SeamError float64 `json:"seamError"`
}

type twrlParams struct {
	width      int
	height     int
	mode       string
	metric     string
	cells      int
	jitter     float64
	octaves    int
	smoothness float64
	invert     bool
	seed       int64
}

// TexWorley synthesizes a deterministic, seamlessly tileable 2D Worley / Voronoi
// cellular noise texture and returns an opaque NRGBA image and summary report.
func TexWorley(opts TexWorleyOptions) (*image.NRGBA, TexWorleyReport, error) {
	p, err := twrlResolve(opts)
	if err != nil {
		return nil, TexWorleyReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	if p.mode == TexWorleyModeCellColor {
		for y := range p.height {
			v := (float64(y) + 0.5) * invH
			rowOff := y * img.Stride
			for x := range p.width {
				u := (float64(x) + 0.5) * invW
				r, g, b := twrlEvalCellColor(u, v, p.cells, p.jitter, p.metric, p.seed)
				if p.invert {
					r = 1.0 - r
					g = 1.0 - g
					b = 1.0 - b
				}
				o := rowOff + x*4
				img.Pix[o+0] = twrlQuantizeU8(r)
				img.Pix[o+1] = twrlQuantizeU8(g)
				img.Pix[o+2] = twrlQuantizeU8(b)
				img.Pix[o+3] = 255
			}
		}
	} else {
		buf := make([]float64, p.width*p.height)
		minVal := math.Inf(1)
		maxVal := math.Inf(-1)

		for y := range p.height {
			v := (float64(y) + 0.5) * invH
			rowIdx := y * p.width
			for x := range p.width {
				u := (float64(x) + 0.5) * invW
				val := twrlEvalScalarFBM(u, v, p)
				buf[rowIdx+x] = val
				if val < minVal {
					minVal = val
				}
				if val > maxVal {
					maxVal = val
				}
			}
		}

		span := maxVal - minVal
		for y := range p.height {
			rowIdx := y * p.width
			rowOff := y * img.Stride
			for x := range p.width {
				val := 0.0
				if span > 1e-12 {
					val = (buf[rowIdx+x] - minVal) / span
				}
				if p.invert {
					val = 1.0 - val
				}
				u8 := twrlQuantizeU8(val)
				o := rowOff + x*4
				img.Pix[o+0] = u8
				img.Pix[o+1] = u8
				img.Pix[o+2] = u8
				img.Pix[o+3] = 255
			}
		}
	}

	minLuma, maxLuma, meanLuma := twrlLumaStats(img)
	seamErr := twrlSeamError(img)

	report := TexWorleyReport{
		Width:     p.width,
		Height:    p.height,
		Mode:      p.mode,
		Metric:    p.metric,
		Cells:     p.cells,
		Octaves:   p.octaves,
		Jitter:    twrlRound6(p.jitter),
		Seed:      p.seed,
		MinLuma:   twrlRound6(minLuma),
		MaxLuma:   twrlRound6(maxLuma),
		MeanLuma:  twrlRound6(meanLuma),
		SeamError: twrlRound6(seamErr),
	}
	return img, report, nil
}

// TexWorleyFile synthesizes a seamless Worley / Voronoi cellular texture and writes it as a PNG.
func TexWorleyFile(outPath string, opts TexWorleyOptions) (TexWorleyReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexWorleyReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := TexWorley(opts)
	if err != nil {
		return TexWorleyReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexWorleyReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexWorleyReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func twrlResolve(opts TexWorleyOptions) (twrlParams, error) {
	mode := strings.ToLower(strings.TrimSpace(opts.Mode))
	if mode == "" {
		mode = TexWorleyModeF1
	}
	switch mode {
	case TexWorleyModeF1, TexWorleyModeF2, TexWorleyModeF2F1, TexWorleyModeEdge, TexWorleyModeSmoothF1, TexWorleyModeCellColor:
	default:
		return twrlParams{}, fmt.Errorf("media: unknown texworley mode %q (want f1, f2, f2-f1, edge, smooth-f1, or cell-color)", opts.Mode)
	}

	metric := strings.ToLower(strings.TrimSpace(opts.Metric))
	if metric == "" {
		metric = TexWorleyMetricEuclidean
	}
	switch metric {
	case TexWorleyMetricEuclidean, TexWorleyMetricManhattan, TexWorleyMetricChebyshev:
	default:
		return twrlParams{}, fmt.Errorf("media: unknown texworley metric %q (want euclidean, manhattan, or chebyshev)", opts.Metric)
	}

	if opts.Width < TexWorleyMinDim || opts.Width > TexWorleyMaxDim {
		return twrlParams{}, fmt.Errorf("media: width must be in [%d, %d], got %d", TexWorleyMinDim, TexWorleyMaxDim, opts.Width)
	}
	if opts.Height < TexWorleyMinDim || opts.Height > TexWorleyMaxDim {
		return twrlParams{}, fmt.Errorf("media: height must be in [%d, %d], got %d", TexWorleyMinDim, TexWorleyMaxDim, opts.Height)
	}
	if opts.Cells < TexWorleyMinCells || opts.Cells > TexWorleyMaxCells {
		return twrlParams{}, fmt.Errorf("media: cells must be in [%d, %d], got %d", TexWorleyMinCells, TexWorleyMaxCells, opts.Cells)
	}
	if opts.Octaves < TexWorleyMinOctaves || opts.Octaves > TexWorleyMaxOctaves {
		return twrlParams{}, fmt.Errorf("media: octaves must be in [%d, %d], got %d", TexWorleyMinOctaves, TexWorleyMaxOctaves, opts.Octaves)
	}
	if math.IsNaN(opts.Jitter) || math.IsInf(opts.Jitter, 0) || opts.Jitter < 0 || opts.Jitter > 1 {
		return twrlParams{}, fmt.Errorf("media: jitter must be in [0, 1], got %v", opts.Jitter)
	}
	if math.IsNaN(opts.Smoothness) || math.IsInf(opts.Smoothness, 0) || opts.Smoothness < 0 || opts.Smoothness > 1 {
		return twrlParams{}, fmt.Errorf("media: smoothness must be in [0, 1], got %v", opts.Smoothness)
	}

	return twrlParams{
		width:      opts.Width,
		height:     opts.Height,
		mode:       mode,
		metric:     metric,
		cells:      opts.Cells,
		jitter:     opts.Jitter,
		octaves:    opts.Octaves,
		smoothness: opts.Smoothness,
		invert:     opts.Invert,
		seed:       opts.Seed,
	}, nil
}

func twrlEvalScalarFBM(u, v float64, p twrlParams) float64 {
	if p.octaves == 1 {
		return twrlEvalScalarOctave(u, v, p.cells, p.jitter, p.smoothness, p.mode, p.metric, p.seed, 0)
	}
	sum := 0.0
	norm := 0.0
	amp := 1.0
	freq := p.cells
	for oct := range p.octaves {
		sum += amp * twrlEvalScalarOctave(u, v, freq, p.jitter, p.smoothness, p.mode, p.metric, p.seed, oct)
		norm += amp
		amp *= 0.5
		freq *= 2
	}
	return sum / norm
}

func twrlEvalScalarOctave(u, v float64, cells int, jitter, smoothness float64, mode, metric string, seed int64, octave int) float64 {
	px := u * float64(cells)
	py := v * float64(cells)
	ix := int(math.Floor(px))
	iy := int(math.Floor(py))
	fx := px - float64(ix)
	fy := py - float64(iy)

	switch mode {
	case TexWorleyModeEdge:
		return twrlEvalEdge(ix, iy, fx, fy, cells, jitter, metric, seed, octave)
	case TexWorleyModeSmoothF1:
		return twrlEvalSmoothF1(ix, iy, fx, fy, cells, jitter, smoothness, metric, seed, octave)
	default:
		d1 := math.Inf(1)
		d2 := math.Inf(1)
		for dy := -1; dy <= 1; dy++ {
			cy := twrlWrapCell(iy+dy, cells)
			for dx := -1; dx <= 1; dx++ {
				cx := twrlWrapCell(ix+dx, cells)
				ox, oy := twrlFeatureOffset(cx, cy, jitter, seed, octave)
				vx := float64(dx) + ox - fx
				vy := float64(dy) + oy - fy
				d := twrlDistance(vx, vy, metric)
				if d < d1 {
					d2 = d1
					d1 = d
				} else if d < d2 {
					d2 = d
				}
			}
		}
		switch mode {
		case TexWorleyModeF2:
			return d2
		case TexWorleyModeF2F1:
			return d2 - d1
		default: // TexWorleyModeF1
			return d1
		}
	}
}

// twrlEvalEdge computes exact two-pass Voronoi distance-to-edge (matching Blender's Distance to Edge).
func twrlEvalEdge(ix, iy int, fx, fy float64, cells int, jitter float64, metric string, seed int64, octave int) float64 {
	minDist := math.Inf(1)
	bestDX, bestDY := 0, 0
	targetX, targetY := 0.0, 0.0

	for dy := -1; dy <= 1; dy++ {
		cy := twrlWrapCell(iy+dy, cells)
		for dx := -1; dx <= 1; dx++ {
			cx := twrlWrapCell(ix+dx, cells)
			ox, oy := twrlFeatureOffset(cx, cy, jitter, seed, octave)
			vx := float64(dx) + ox - fx
			vy := float64(dy) + oy - fy
			d := twrlDistance(vx, vy, metric)
			if d < minDist {
				minDist = d
				bestDX = dx
				bestDY = dy
				targetX = vx
				targetY = vy
			}
		}
	}

	minEdge := math.Inf(1)
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			offX := bestDX + dx
			offY := bestDY + dy
			cx := twrlWrapCell(ix+offX, cells)
			cy := twrlWrapCell(iy+offY, cells)
			ox, oy := twrlFeatureOffset(cx, cy, jitter, seed, octave)
			vx := float64(offX) + ox - fx
			vy := float64(offY) + oy - fy

			diffX := vx - targetX
			diffY := vy - targetY
			diffLen := math.Hypot(diffX, diffY)
			if diffLen <= 1e-12 {
				continue
			}
			midX := 0.5 * (targetX + vx)
			midY := 0.5 * (targetY + vy)
			edgeDist := (midX*diffX + midY*diffY) / diffLen
			if edgeDist < 0 {
				edgeDist = 0
			}
			if edgeDist < minEdge {
				minEdge = edgeDist
			}
		}
	}

	if math.IsInf(minEdge, 1) {
		return 0
	}
	return minEdge
}

// twrlEvalSmoothF1 computes polynomial smooth-minimum F1 over the 3x3 periodic neighborhood.
func twrlEvalSmoothF1(ix, iy int, fx, fy float64, cells int, jitter, smoothness float64, metric string, seed int64, octave int) float64 {
	var dists [9]float64
	idx := 0
	for dy := -1; dy <= 1; dy++ {
		cy := twrlWrapCell(iy+dy, cells)
		for dx := -1; dx <= 1; dx++ {
			cx := twrlWrapCell(ix+dx, cells)
			ox, oy := twrlFeatureOffset(cx, cy, jitter, seed, octave)
			vx := float64(dx) + ox - fx
			vy := float64(dy) + oy - fy
			dists[idx] = twrlDistance(vx, vy, metric)
			idx++
		}
	}

	// Insertion-sort 9 distances so polynomial smin is symmetric and seamless across tile borders.
	for i := 1; i < len(dists); i++ {
		key := dists[i]
		j := i - 1
		for j >= 0 && dists[j] > key {
			dists[j+1] = dists[j]
			j--
		}
		dists[j+1] = key
	}

	if smoothness <= 1e-9 {
		return dists[0]
	}

	smoothDist := dists[0]
	for i := 1; i < len(dists); i++ {
		d := dists[i]
		h := twrlSmoothstep(0.0, 1.0, 0.5+0.5*(smoothDist-d)/smoothness)
		correction := smoothness * h * (1.0 - h)
		smoothDist = smoothDist*(1.0-h) + d*h - correction
	}
	if smoothDist < 0 {
		smoothDist = 0
	}
	return smoothDist
}

func twrlEvalCellColor(u, v float64, cells int, jitter float64, metric string, seed int64) (float64, float64, float64) {
	px := u * float64(cells)
	py := v * float64(cells)
	ix := int(math.Floor(px))
	iy := int(math.Floor(py))
	fx := px - float64(ix)
	fy := py - float64(iy)

	minDist := math.Inf(1)
	bestCX, bestCY := 0, 0
	for dy := -1; dy <= 1; dy++ {
		cy := twrlWrapCell(iy+dy, cells)
		for dx := -1; dx <= 1; dx++ {
			cx := twrlWrapCell(ix+dx, cells)
			ox, oy := twrlFeatureOffset(cx, cy, jitter, seed, 0)
			vx := float64(dx) + ox - fx
			vy := float64(dy) + oy - fy
			d := twrlDistance(vx, vy, metric)
			if d < minDist {
				minDist = d
				bestCX = cx
				bestCY = cy
			}
		}
	}

	h0 := twrlHashCell(bestCX, bestCY, seed, 0x11)
	h1 := twrlHashCell(bestCX, bestCY, seed, 0x22)
	h2 := twrlHashCell(bestCX, bestCY, seed, 0x33)
	return twrlHashToFloat(h0), twrlHashToFloat(h1), twrlHashToFloat(h2)
}

func twrlDistance(vx, vy float64, metric string) float64 {
	switch metric {
	case TexWorleyMetricManhattan:
		return math.Abs(vx) + math.Abs(vy)
	case TexWorleyMetricChebyshev:
		ax := math.Abs(vx)
		ay := math.Abs(vy)
		if ax > ay {
			return ax
		}
		return ay
	default: // TexWorleyMetricEuclidean
		return math.Hypot(vx, vy)
	}
}

func twrlWrapCell(c, cells int) int {
	m := c % cells
	if m < 0 {
		m += cells
	}
	return m
}

func twrlFeatureOffset(cx, cy int, jitter float64, seed int64, octave int) (float64, float64) {
	if jitter <= 0 {
		return 0.5, 0.5
	}
	hx := twrlHashCell(cx, cy, seed, uint64(octave)*2+1)
	hy := twrlHashCell(cx, cy, seed, uint64(octave)*2+2)
	rx := twrlHashToFloat(hx)
	ry := twrlHashToFloat(hy)
	return 0.5 + (rx-0.5)*jitter, 0.5 + (ry-0.5)*jitter
}

func twrlHashCell(cx, cy int, seed int64, salt uint64) uint64 {
	z := uint64(cx)*0x9e3779b97f4a7c15 ^
		uint64(cy)*0xbf58476d1ce4e5b9 ^
		uint64(seed)*0x94d049bb133111eb ^
		salt*0x6a09e667f3bcc908
	z += 0x9e3779b97f4a7c15
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func twrlHashToFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func twrlSmoothstep(edge0, edge1, x float64) float64 {
	t := (x - edge0) / (edge1 - edge0)
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3.0 - 2.0*t)
}

func twrlQuantizeU8(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255.0))
}

func twrlLumaStats(img *image.NRGBA) (minL, maxL, meanL float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w == 0 || h == 0 {
		return 0, 0, 0
	}
	minL = 1.0
	maxL = 0.0
	sum := 0.0
	for y := range h {
		rowOff := y * img.Stride
		for x := range w {
			o := rowOff + x*4
			luma := (0.2126*float64(img.Pix[o+0]) + 0.7152*float64(img.Pix[o+1]) + 0.0722*float64(img.Pix[o+2])) / 255.0
			if luma < minL {
				minL = luma
			}
			if luma > maxL {
				maxL = luma
			}
			sum += luma
		}
	}
	return minL, maxL, sum / float64(w*h)
}

// twrlSeamError computes the mean absolute RGB difference in [0, 1] across the
// horizontal (left/right) and vertical (top/bottom) wrap seams.
func twrlSeamError(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}

	hSum := 0.0
	for y := range h {
		rowOff := y * img.Stride
		oL := rowOff
		oR := rowOff + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0])-float64(img.Pix[oR+0])) +
			math.Abs(float64(img.Pix[oL+1])-float64(img.Pix[oR+1])) +
			math.Abs(float64(img.Pix[oL+2])-float64(img.Pix[oR+2]))
	}
	hMAE := hSum / (float64(h) * 3.0 * 255.0)

	vSum := 0.0
	topOff := 0
	botOff := (h - 1) * img.Stride
	for x := range w {
		oT := topOff + x*4
		oB := botOff + x*4
		vSum += math.Abs(float64(img.Pix[oT+0])-float64(img.Pix[oB+0])) +
			math.Abs(float64(img.Pix[oT+1])-float64(img.Pix[oB+1])) +
			math.Abs(float64(img.Pix[oT+2])-float64(img.Pix[oB+2]))
	}
	vMAE := vSum / (float64(w) * 3.0 * 255.0)

	return 0.5 * (hMAE + vMAE)
}

func twrlRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
