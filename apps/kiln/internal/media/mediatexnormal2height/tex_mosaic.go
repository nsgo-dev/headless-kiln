package mediatexnormal2height

import (
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// Supported mosaic cell shapes for ApplyTexMosaic and ApplyTexMosaicFile.
const (
	TexMosaicShapeVoronoi  = "voronoi"
	TexMosaicShapeHex      = "hex"
	TexMosaicShapeTriangle = "triangle"
	TexMosaicShapeDiamond  = "diamond"
)

// Supported cell color sampling modes for ApplyTexMosaic and ApplyTexMosaicFile.
const (
	TexMosaicSampleAverage = "average"
	TexMosaicSampleCenter  = "center"
)

const (
	tmscDefaultCellSize    = 16.0
	tmscMinCellSize        = 3.0
	tmscMaxCellSize        = 256.0
	tmscDefaultJitter      = 0.75
	tmscDefaultBorderWidth = 1.5
	tmscMaxBorderWidth     = 16.0
	tmscDefaultBorderColor = "#141418"
	tmscDefaultBevel       = 0.2
	tmscDefaultMix         = 1.0
	tmscDefaultSeed        = int64(1)
)

// TexMosaicOptions configures ApplyTexMosaic and ApplyTexMosaicFile.
// Use DefaultTexMosaicOptions when explicitly overriding numeric defaults to
// zero (such as Jitter=0, BorderWidth=0, Bevel=0, Mix=0, or Seed=0); a bare
// zero-value TexMosaicOptions{} applies all defaults (Shape="voronoi",
// CellSize=16.0, Jitter=0.75, BorderWidth=1.5, BorderColor="#141418",
// Bevel=0.2, SampleMode="average", Wrap=false, Mix=1.0, Seed=1).
type TexMosaicOptions struct {
	Shape          string
	CellSize       float64
	CellSizeSet    bool
	Jitter         float64
	JitterSet      bool
	BorderWidth    float64
	BorderWidthSet bool
	BorderColor    string
	Bevel          float64
	BevelSet       bool
	SampleMode     string
	Wrap           bool
	Mix            float64
	MixSet         bool
	Seed           int64
	SeedSet        bool
}

// DefaultTexMosaicOptions returns mosaic options with all defaults explicitly set.
func DefaultTexMosaicOptions() TexMosaicOptions {
	return TexMosaicOptions{
		Shape:          TexMosaicShapeVoronoi,
		CellSize:       tmscDefaultCellSize,
		CellSizeSet:    true,
		Jitter:         tmscDefaultJitter,
		JitterSet:      true,
		BorderWidth:    tmscDefaultBorderWidth,
		BorderWidthSet: true,
		BorderColor:    tmscDefaultBorderColor,
		Bevel:          tmscDefaultBevel,
		BevelSet:       true,
		SampleMode:     TexMosaicSampleAverage,
		Wrap:           false,
		Mix:            tmscDefaultMix,
		MixSet:         true,
		Seed:           tmscDefaultSeed,
		SeedSet:        true,
	}
}

// TexMosaicReport summarizes a completed mosaic stylization pass.
type TexMosaicReport struct {
	Input               string  `json:"input,omitempty"`
	Output              string  `json:"output,omitempty"`
	Width               int     `json:"width"`
	Height              int     `json:"height"`
	Shape               string  `json:"shape"`
	CellSize            float64 `json:"cellSize"`
	CellCount           int     `json:"cellCount"`
	BorderPixelFraction float64 `json:"borderPixelFraction"`
}

type tmscRGB struct {
	r, g, b float64
}

type tmscResolved struct {
	shape       string
	cellSize    float64
	jitter      float64
	borderWidth float64
	borderColor tmscRGB
	bevel       float64
	sampleMode  string
	wrap        bool
	mix         float64
	seed        int64
}

type tmscCellKey struct {
	x   int32
	y   int32
	sub int8
}

type tmscCellSample struct {
	key    tmscCellKey
	cx, cy float64
	sumR   float64
	sumG   float64
	sumB   float64
	sumW   float64
	count  int
	color  tmscRGB
}

type tmscLattice struct {
	shape    string
	w, h     float64
	cellSize float64
	jitter   float64
	wrap     bool
	seed     int64
	dx, dy   float64
	nx, ny   int
}

// ApplyTexMosaic transforms src into stylized stained-glass, Voronoi crystal,
// hexagonal honeycomb, triangular low-poly, or diamond mosaic tiles, preserving
// source alpha.
func ApplyTexMosaic(src image.Image, opts TexMosaicOptions) (*image.NRGBA, TexMosaicReport, error) {
	if src == nil {
		return nil, TexMosaicReport{}, fmt.Errorf("media: input image is nil")
	}
	in := mediatexpack.InternalToNRGBA(src)
	w, h := in.Bounds().Dx(), in.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return nil, TexMosaicReport{}, fmt.Errorf("media: input image is empty")
	}

	cfg, err := tmscResolveOptions(opts)
	if err != nil {
		return nil, TexMosaicReport{}, err
	}

	lat := tmscBuildLattice(cfg, w, h)
	total := w * h
	pixCell := make([]int, total)
	pixEdge := make([]float64, total)
	pixBevel := make([]float64, total)

	cellMap := make(map[tmscCellKey]int, max(16, total/int(max(9, cfg.cellSize*cfg.cellSize))))
	cells := make([]tmscCellSample, 0, max(16, total/int(max(9, cfg.cellSize*cfg.cellSize))))

	invHalfCell := 2.0 / cfg.cellSize

	for y := range h {
		py := float64(y) + 0.5
		sRow := y * in.Stride
		rowIdx := y * w
		for x := range w {
			px := float64(x) + 0.5
			key, cx, cy, edgeDist := tmscEvalCell(&lat, px, py)

			idx, ok := cellMap[key]
			if !ok {
				idx = len(cells)
				cellMap[key] = idx
				cells = append(cells, tmscCellSample{
					key: key,
					cx:  cx,
					cy:  cy,
				})
			}

			pi := rowIdx + x
			pixCell[pi] = idx
			pixEdge[pi] = edgeDist

			if cfg.bevel > 0 {
				gx := (px - cx) * invHalfCell
				gy := (py - cy) * invHalfCell
				// Directional top-left light vector (-1/sqrt2, -1/sqrt2), clamped to [-1, 1].
				b := (-gx - gy) * 0.5
				if b < -1.0 {
					b = -1.0
				} else if b > 1.0 {
					b = 1.0
				}
				pixBevel[pi] = b
			}

			if cfg.sampleMode == TexMosaicSampleAverage {
				sOff := sRow + x*4
				a := float64(in.Pix[sOff+3]) / 255.0
				r := float64(in.Pix[sOff+0]) / 255.0
				g := float64(in.Pix[sOff+1]) / 255.0
				b := float64(in.Pix[sOff+2]) / 255.0
				c := &cells[idx]
				if a > 0 {
					c.sumR += r * a
					c.sumG += g * a
					c.sumB += b * a
					c.sumW += a
				}
				c.count++
			}
		}
	}

	// Resolve final RGB color for each cell.
	for i := range cells {
		c := &cells[i]
		if cfg.sampleMode == TexMosaicSampleAverage {
			if c.sumW > 0 {
				c.color = tmscRGB{
					r: c.sumR / c.sumW,
					g: c.sumG / c.sumW,
					b: c.sumB / c.sumW,
				}
			}
		} else {
			c.color = tmscSamplePixel(in, w, h, c.cx, c.cy, cfg.wrap)
		}
	}

	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	halfBorder := cfg.borderWidth * 0.5
	borderPixels := 0

	for y := range h {
		sRow := y * in.Stride
		dRow := y * out.Stride
		rowIdx := y * w
		for x := range w {
			pi := rowIdx + x
			sOff := sRow + x*4
			dOff := dRow + x*4
			origA := in.Pix[sOff+3]

			edgeDist := pixEdge[pi]
			var borderCov float64
			if cfg.borderWidth > 0 {
				if edgeDist <= halfBorder {
					borderPixels++
				}
				borderCov = tmscSmoothstep(halfBorder+0.5, halfBorder-0.5, edgeDist)
			}

			if cfg.mix == 0 {
				out.Pix[dOff+0] = in.Pix[sOff+0]
				out.Pix[dOff+1] = in.Pix[sOff+1]
				out.Pix[dOff+2] = in.Pix[sOff+2]
				out.Pix[dOff+3] = origA
				continue
			}

			col := cells[pixCell[pi]].color
			mr, mg, mb := col.r, col.g, col.b

			if cfg.bevel > 0 {
				bv := pixBevel[pi]
				scale := 1.0 + cfg.bevel*0.35*bv
				lift := cfg.bevel * 0.08 * bv
				mr = mediatexpack.Clamp01(mr*scale + lift)
				mg = mediatexpack.Clamp01(mg*scale + lift)
				mb = mediatexpack.Clamp01(mb*scale + lift)
			}

			if borderCov > 0 {
				keep := 1.0 - borderCov
				mr = mr*keep + cfg.borderColor.r*borderCov
				mg = mg*keep + cfg.borderColor.g*borderCov
				mb = mb*keep + cfg.borderColor.b*borderCov
			}

			if cfg.mix < 1.0 {
				origR := float64(in.Pix[sOff+0]) / 255.0
				origG := float64(in.Pix[sOff+1]) / 255.0
				origB := float64(in.Pix[sOff+2]) / 255.0
				keepOrig := 1.0 - cfg.mix
				mr = origR*keepOrig + mr*cfg.mix
				mg = origG*keepOrig + mg*cfg.mix
				mb = origB*keepOrig + mb*cfg.mix
			}

			out.Pix[dOff+0] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(mr))
			out.Pix[dOff+1] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(mg))
			out.Pix[dOff+2] = mediatexpack.QuantizeU8(mediatexpack.Clamp01(mb))
			out.Pix[dOff+3] = origA
		}
	}

	report := TexMosaicReport{
		Width:               w,
		Height:              h,
		Shape:               cfg.shape,
		CellSize:            cfg.cellSize,
		CellCount:           len(cells),
		BorderPixelFraction: tmscRound6(float64(borderPixels) / float64(total)),
	}
	return out, report, nil
}

// ApplyTexMosaicFile reads an input image from inPath, applies ApplyTexMosaic,
// and atomically writes the 8-bit RGBA PNG result to outPath.
func ApplyTexMosaicFile(inPath, outPath string, opts TexMosaicOptions) (TexMosaicReport, error) {
	if strings.TrimSpace(inPath) == "" {
		return TexMosaicReport{}, fmt.Errorf("media: input path is empty")
	}
	if strings.TrimSpace(outPath) == "" {
		return TexMosaicReport{}, fmt.Errorf("media: output path is empty")
	}
	if _, err := tmscResolveOptions(opts); err != nil {
		return TexMosaicReport{}, err
	}
	if ext := strings.ToLower(filepath.Ext(outPath)); ext != ".png" {
		return TexMosaicReport{}, diag.Usagef("media: unsupported output extension %q (want .png)", ext)
	}

	f, err := os.Open(inPath)
	if err != nil {
		return TexMosaicReport{}, fmt.Errorf("media: open %s: %w", inPath, err)
	}
	defer f.Close()

	src, _, err := image.Decode(f)
	if err != nil {
		return TexMosaicReport{}, fmt.Errorf("media: decode %s: %w", inPath, err)
	}

	outImg, report, err := ApplyTexMosaic(src, opts)
	if err != nil {
		return TexMosaicReport{}, err
	}

	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return TexMosaicReport{}, fmt.Errorf("media: mkdir %s: %w", filepath.Dir(outPath), err)
	}
	if err := mediaexr.WritePNG(outPath, outImg); err != nil {
		return TexMosaicReport{}, err
	}

	report.Input = inPath
	report.Output = outPath
	return report, nil
}

func tmscResolveOptions(opts TexMosaicOptions) (tmscResolved, error) {
	shape := strings.ToLower(strings.TrimSpace(opts.Shape))
	if shape == "" {
		shape = TexMosaicShapeVoronoi
	}
	switch shape {
	case TexMosaicShapeVoronoi, TexMosaicShapeHex, TexMosaicShapeTriangle, TexMosaicShapeDiamond:
	default:
		return tmscResolved{}, fmt.Errorf("media: shape must be %q, %q, %q, or %q, got %q",
			TexMosaicShapeVoronoi, TexMosaicShapeHex, TexMosaicShapeTriangle, TexMosaicShapeDiamond, opts.Shape)
	}

	cellSize := opts.CellSize
	if !opts.CellSizeSet && cellSize == 0 {
		cellSize = tmscDefaultCellSize
	}
	if math.IsNaN(cellSize) || math.IsInf(cellSize, 0) || cellSize < tmscMinCellSize || cellSize > tmscMaxCellSize {
		return tmscResolved{}, fmt.Errorf("media: cellSize must be between %g and %g, got %v",
			tmscMinCellSize, tmscMaxCellSize, cellSize)
	}

	jitter := opts.Jitter
	if !opts.JitterSet && jitter == 0 {
		jitter = tmscDefaultJitter
	}
	if math.IsNaN(jitter) || math.IsInf(jitter, 0) || jitter < 0.0 || jitter > 1.0 {
		return tmscResolved{}, fmt.Errorf("media: jitter must be between 0 and 1, got %v", jitter)
	}

	borderWidth := opts.BorderWidth
	if !opts.BorderWidthSet && borderWidth == 0 {
		borderWidth = tmscDefaultBorderWidth
	}
	if math.IsNaN(borderWidth) || math.IsInf(borderWidth, 0) || borderWidth < 0.0 || borderWidth > tmscMaxBorderWidth {
		return tmscResolved{}, fmt.Errorf("media: borderWidth must be between 0 and %g, got %v",
			tmscMaxBorderWidth, borderWidth)
	}

	borderHex := strings.TrimSpace(opts.BorderColor)
	if borderHex == "" {
		borderHex = tmscDefaultBorderColor
	}
	borderColor, err := tmscParseHexColor(borderHex)
	if err != nil {
		return tmscResolved{}, err
	}

	bevel := opts.Bevel
	if !opts.BevelSet && bevel == 0 {
		bevel = tmscDefaultBevel
	}
	if math.IsNaN(bevel) || math.IsInf(bevel, 0) || bevel < 0.0 || bevel > 1.0 {
		return tmscResolved{}, fmt.Errorf("media: bevel must be between 0 and 1, got %v", bevel)
	}

	sampleMode := strings.ToLower(strings.TrimSpace(opts.SampleMode))
	if sampleMode == "" {
		sampleMode = TexMosaicSampleAverage
	}
	switch sampleMode {
	case TexMosaicSampleAverage, TexMosaicSampleCenter:
	default:
		return tmscResolved{}, fmt.Errorf("media: sampleMode must be %q or %q, got %q",
			TexMosaicSampleAverage, TexMosaicSampleCenter, opts.SampleMode)
	}

	mix := opts.Mix
	if !opts.MixSet && mix == 0 {
		mix = tmscDefaultMix
	}
	if math.IsNaN(mix) || math.IsInf(mix, 0) || mix < 0.0 || mix > 1.0 {
		return tmscResolved{}, fmt.Errorf("media: mix must be between 0 and 1, got %v", mix)
	}

	seed := opts.Seed
	if !opts.SeedSet && seed == 0 {
		seed = tmscDefaultSeed
	}

	return tmscResolved{
		shape:       shape,
		cellSize:    cellSize,
		jitter:      jitter,
		borderWidth: borderWidth,
		borderColor: borderColor,
		bevel:       bevel,
		sampleMode:  sampleMode,
		wrap:        opts.Wrap,
		mix:         mix,
		seed:        seed,
	}, nil
}

func tmscParseHexColor(spec string) (tmscRGB, error) {
	hexStr := strings.TrimPrefix(strings.TrimSpace(spec), "#")
	if len(hexStr) != 6 {
		return tmscRGB{}, fmt.Errorf("media: invalid border color %q (want #RRGGBB)", spec)
	}
	v, err := strconv.ParseUint(hexStr, 16, 32)
	if err != nil {
		return tmscRGB{}, fmt.Errorf("media: invalid border color %q (want #RRGGBB)", spec)
	}
	return tmscRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tmscBuildLattice(cfg tmscResolved, w, h int) tmscLattice {
	lat := tmscLattice{
		shape:    cfg.shape,
		w:        float64(w),
		h:        float64(h),
		cellSize: cfg.cellSize,
		jitter:   cfg.jitter,
		wrap:     cfg.wrap,
		seed:     cfg.seed,
	}
	s := cfg.cellSize
	switch cfg.shape {
	case TexMosaicShapeVoronoi:
		if cfg.wrap {
			lat.nx = max(1, int(math.Round(lat.w/s)))
			lat.ny = max(1, int(math.Round(lat.h/s)))
			lat.dx = lat.w / float64(lat.nx)
			lat.dy = lat.h / float64(lat.ny)
		} else {
			lat.dx = s
			lat.dy = s
		}
	case TexMosaicShapeHex, TexMosaicShapeTriangle:
		dx := s
		dy := s * math.Sqrt(3.0) * 0.5
		if cfg.wrap {
			lat.nx = max(1, int(math.Round(lat.w/dx)))
			lat.ny = max(2, 2*int(math.Round(lat.h/(2.0*dy))))
			lat.dx = lat.w / float64(lat.nx)
			lat.dy = lat.h / float64(lat.ny)
		} else {
			lat.dx = dx
			lat.dy = dy
		}
	case TexMosaicShapeDiamond:
		diag := s * math.Sqrt2
		dx := diag
		dy := diag * 0.5
		if cfg.wrap {
			lat.nx = max(1, int(math.Round(lat.w/dx)))
			lat.ny = max(2, 2*int(math.Round(lat.h/(2.0*dy))))
			lat.dx = lat.w / float64(lat.nx)
			lat.dy = lat.h / float64(lat.ny)
		} else {
			lat.dx = dx
			lat.dy = dy
		}
	}
	return lat
}

func tmscEvalCell(lat *tmscLattice, px, py float64) (tmscCellKey, float64, float64, float64) {
	switch lat.shape {
	case TexMosaicShapeVoronoi:
		return tmscEvalVoronoi(lat, px, py)
	case TexMosaicShapeHex:
		return tmscEvalStaggeredVoronoi(lat, px, py)
	case TexMosaicShapeDiamond:
		return tmscEvalStaggeredVoronoi(lat, px, py)
	case TexMosaicShapeTriangle:
		return tmscEvalTriangle(lat, px, py)
	default:
		return tmscEvalVoronoi(lat, px, py)
	}
}

func tmscWrapIdx(i, n int) int {
	r := i % n
	if r < 0 {
		r += n
	}
	return r
}

func tmscHash2(gx, gy int, seed int64) (float64, float64) {
	h1 := tmscSplitMix64(uint64(int64(gx)*73856093) ^ uint64(int64(gy)*19349663) ^ uint64(seed)*0x9e3779b97f4a7c15)
	h2 := tmscSplitMix64(h1 ^ 0xbf58476d1ce4e5b9)
	const inv53 = 1.0 / (1 << 53)
	return float64(h1>>11) * inv53, float64(h2>>11) * inv53
}

func tmscSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tmscVoronoiSite(lat *tmscLattice, gx, gy int) (float64, float64, tmscCellKey) {
	kx, ky := gx, gy
	if lat.wrap {
		kx = tmscWrapIdx(gx, lat.nx)
		ky = tmscWrapIdx(gy, lat.ny)
	}
	rx, ry := tmscHash2(kx, ky, lat.seed)
	sx := (float64(gx) + 0.5 + lat.jitter*(rx-0.5)) * lat.dx
	sy := (float64(gy) + 0.5 + lat.jitter*(ry-0.5)) * lat.dy
	return sx, sy, tmscCellKey{x: int32(kx), y: int32(ky)}
}

func tmscEvalVoronoi(lat *tmscLattice, px, py float64) (tmscCellKey, float64, float64, float64) {
	bx := int(math.Floor(px / lat.dx))
	by := int(math.Floor(py / lat.dy))

	bestD2 := math.Inf(1)
	var bestGX, bestGY int
	var bestSX, bestSY float64
	var bestKey tmscCellKey

	// 5x5 search guarantees exact Voronoi nearest site and bisector even at jitter=1.0.
	for dy := -2; dy <= 2; dy++ {
		gy := by + dy
		for dx := -2; dx <= 2; dx++ {
			gx := bx + dx
			sx, sy, key := tmscVoronoiSite(lat, gx, gy)
			ddx := sx - px
			ddy := sy - py
			d2 := ddx*ddx + ddy*ddy
			if d2 < bestD2 {
				bestD2 = d2
				bestGX, bestGY = gx, gy
				bestSX, bestSY = sx, sy
				bestKey = key
			}
		}
	}

	edgeDist := math.Inf(1)
	for dy := -2; dy <= 2; dy++ {
		gy := by + dy
		for dx := -2; dx <= 2; dx++ {
			gx := bx + dx
			if gx == bestGX && gy == bestGY {
				continue
			}
			sx, sy, _ := tmscVoronoiSite(lat, gx, gy)
			vx := sx - bestSX
			vy := sy - bestSY
			vlen := math.Hypot(vx, vy)
			if vlen <= 1e-12 {
				continue
			}
			mx := 0.5 * (bestSX + sx)
			my := 0.5 * (bestSY + sy)
			d := ((mx-px)*vx + (my-py)*vy) / vlen
			if d < edgeDist {
				edgeDist = d
			}
		}
	}
	if edgeDist < 0 {
		edgeDist = 0
	}
	return bestKey, bestSX, bestSY, edgeDist
}

// tmscEvalStaggeredVoronoi evaluates a regular staggered lattice whose Voronoi
// cells are either regular hexagons (dy = dx*sqrt(3)/2) or 45-degree rotated
// diamonds (dy = dx/2).
func tmscEvalStaggeredVoronoi(lat *tmscLattice, px, py float64) (tmscCellKey, float64, float64, float64) {
	r0 := int(math.Round(py / lat.dy))

	bestD2 := math.Inf(1)
	var bestC, bestR int
	var bestSX, bestSY float64

	for dr := -1; dr <= 1; dr++ {
		r := r0 + dr
		xOff := 0.0
		if r&1 != 0 {
			xOff = 0.5 * lat.dx
		}
		c0 := int(math.Round((px - xOff) / lat.dx))
		for dc := -1; dc <= 1; dc++ {
			c := c0 + dc
			sx := float64(c)*lat.dx + xOff
			sy := float64(r) * lat.dy
			ddx := sx - px
			ddy := sy - py
			d2 := ddx*ddx + ddy*ddy
			if d2 < bestD2 {
				bestD2 = d2
				bestC, bestR = c, r
				bestSX, bestSY = sx, sy
			}
		}
	}

	edgeDist := math.Inf(1)
	for dr := -1; dr <= 1; dr++ {
		r := r0 + dr
		xOff := 0.0
		if r&1 != 0 {
			xOff = 0.5 * lat.dx
		}
		c0 := int(math.Round((px - xOff) / lat.dx))
		for dc := -1; dc <= 1; dc++ {
			c := c0 + dc
			if c == bestC && r == bestR {
				continue
			}
			sx := float64(c)*lat.dx + xOff
			sy := float64(r) * lat.dy
			vx := sx - bestSX
			vy := sy - bestSY
			vlen := math.Hypot(vx, vy)
			if vlen <= 1e-12 {
				continue
			}
			mx := 0.5 * (bestSX + sx)
			my := 0.5 * (bestSY + sy)
			d := ((mx-px)*vx + (my-py)*vy) / vlen
			if d < edgeDist {
				edgeDist = d
			}
		}
	}
	if edgeDist < 0 {
		edgeDist = 0
	}

	kc, kr := bestC, bestR
	if lat.wrap {
		kc = tmscWrapIdx(bestC, lat.nx)
		kr = tmscWrapIdx(bestR, lat.ny)
	}
	return tmscCellKey{x: int32(kc), y: int32(kr)}, bestSX, bestSY, edgeDist
}

func tmscEvalTriangle(lat *tmscLattice, px, py float64) (tmscCellKey, float64, float64, float64) {
	ry := int(math.Floor(py / lat.dy))
	y0 := float64(ry) * lat.dy
	y1 := y0 + lat.dy
	fy := (py - y0) / lat.dy

	xOff := 0.0
	if ry&1 != 0 {
		xOff = 0.5 * lat.dx
	}
	rx := int(math.Floor((px - xOff) / lat.dx))
	x0 := float64(rx)*lat.dx + xOff
	fx := (px - x0) / lat.dx

	var col int
	var sub int8
	var ax, ay, bx, by, cx, cy float64

	switch {
	case fy <= 2.0*fx && fy <= 2.0*(1.0-fx):
		// Upward-pointing triangle.
		col = rx
		sub = 0
		ax, ay = x0, y0
		bx, by = x0+lat.dx, y0
		cx, cy = x0+0.5*lat.dx, y1
	case fy > 2.0*fx:
		// Left downward-pointing triangle.
		col = rx - 1
		sub = 1
		ax, ay = x0-0.5*lat.dx, y1
		bx, by = x0+0.5*lat.dx, y1
		cx, cy = x0, y0
	default:
		// Right downward-pointing triangle.
		col = rx
		sub = 1
		ax, ay = x0+0.5*lat.dx, y1
		bx, by = x0+1.5*lat.dx, y1
		cx, cy = x0+lat.dx, y0
	}

	centX := (ax + bx + cx) / 3.0
	centY := (ay + by + cy) / 3.0

	d0 := tmscPointToLineDist(px, py, ax, ay, bx, by)
	d1 := tmscPointToLineDist(px, py, bx, by, cx, cy)
	d2 := tmscPointToLineDist(px, py, cx, cy, ax, ay)
	edgeDist := min(d0, min(d1, d2))

	kc, kr := col, ry
	if lat.wrap {
		kc = tmscWrapIdx(col, lat.nx)
		kr = tmscWrapIdx(ry, lat.ny)
	}
	return tmscCellKey{x: int32(kc), y: int32(kr), sub: sub}, centX, centY, edgeDist
}

func tmscPointToLineDist(px, py, ax, ay, bx, by float64) float64 {
	dx := bx - ax
	dy := by - ay
	l := math.Hypot(dx, dy)
	if l <= 1e-12 {
		return 0
	}
	return math.Abs((px-ax)*dy-(py-ay)*dx) / l
}

func tmscSamplePixel(in *image.NRGBA, w, h int, fx, fy float64, wrap bool) tmscRGB {
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	if wrap {
		ix = tmscWrapIdx(ix, w)
		iy = tmscWrapIdx(iy, h)
	} else {
		if ix < 0 {
			ix = 0
		} else if ix >= w {
			ix = w - 1
		}
		if iy < 0 {
			iy = 0
		} else if iy >= h {
			iy = h - 1
		}
	}
	off := iy*in.Stride + ix*4
	return tmscRGB{
		r: float64(in.Pix[off+0]) / 255.0,
		g: float64(in.Pix[off+1]) / 255.0,
		b: float64(in.Pix[off+2]) / 255.0,
	}
}

func tmscSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := (x - edge0) / (edge1 - edge0)
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}
	return t * t * (3.0 - 2.0*t)
}

func tmscRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
