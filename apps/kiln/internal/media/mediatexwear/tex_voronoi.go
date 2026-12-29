package mediatexwear

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexVoronoiFeature names a Voronoi / cellular evaluation mode modeled after Blender's ShaderNodeTexVoronoi.
type TexVoronoiFeature string

const (
	TexVoronoiF1             TexVoronoiFeature = "f1"
	TexVoronoiF2             TexVoronoiFeature = "f2"
	TexVoronoiSmoothF1       TexVoronoiFeature = "smooth-f1"
	TexVoronoiDistanceToEdge TexVoronoiFeature = "distance-to-edge"
	TexVoronoiCellColor      TexVoronoiFeature = "cell-color"
	TexVoronoiCrackle        TexVoronoiFeature = "crackle"
)

// TexVoronoiMetric names a 2D distance metric for Voronoi cell evaluation.
type TexVoronoiMetric string

const (
	TexVoronoiEuclidean TexVoronoiMetric = "euclidean"
	TexVoronoiManhattan TexVoronoiMetric = "manhattan"
	TexVoronoiChebyshev TexVoronoiMetric = "chebyshev"
	TexVoronoiMinkowski TexVoronoiMetric = "minkowski"
)

const (
	DefaultTexVoronoiFeature    = TexVoronoiF1
	DefaultTexVoronoiMetric     = TexVoronoiEuclidean
	DefaultTexVoronoiSize       = 512
	DefaultTexVoronoiWidth      = 512
	DefaultTexVoronoiHeight     = 512
	MinTexVoronoiDim            = 16
	MaxTexVoronoiDim            = 4096
	DefaultTexVoronoiScale      = 8
	MinTexVoronoiScale          = 1
	MaxTexVoronoiScale          = 128
	DefaultTexVoronoiRandomness = 1.0
	MinTexVoronoiRandomness     = 0.0
	MaxTexVoronoiRandomness     = 1.0
	DefaultTexVoronoiSmoothness = 0.25
	MinTexVoronoiSmoothness     = 0.0
	MaxTexVoronoiSmoothness     = 1.0
	DefaultTexVoronoiExponent   = 2.0
	MinTexVoronoiExponent       = 0.25
	MaxTexVoronoiExponent       = 16.0
	DefaultTexVoronoiSeed       = int64(1)
	DefaultTexVoronoiOctaves    = 1
	MinTexVoronoiOctaves        = 1
	MaxTexVoronoiOctaves        = 6
	DefaultTexVoronoiColorA     = "#000000"
	DefaultTexVoronoiColorB     = "#ffffff"
)

// ListTexVoronoiFeatures returns all supported Voronoi feature names in canonical order.
func ListTexVoronoiFeatures() []string {
	return []string{
		string(TexVoronoiF1),
		string(TexVoronoiF2),
		string(TexVoronoiSmoothF1),
		string(TexVoronoiDistanceToEdge),
		string(TexVoronoiCellColor),
		string(TexVoronoiCrackle),
	}
}

// ParseTexVoronoiFeature validates and normalizes a Voronoi feature name.
func ParseTexVoronoiFeature(raw string) (TexVoronoiFeature, error) {
	f := TexVoronoiFeature(strings.ToLower(strings.TrimSpace(raw)))
	switch f {
	case TexVoronoiF1,
		TexVoronoiF2,
		TexVoronoiSmoothF1,
		TexVoronoiDistanceToEdge,
		TexVoronoiCellColor,
		TexVoronoiCrackle:
		return f, nil
	default:
		return "", fmt.Errorf("unknown gen tex voronoi feature %q (want %s)", raw, strings.Join(ListTexVoronoiFeatures(), ", "))
	}
}

// ListTexVoronoiMetrics returns all supported Voronoi distance metric names in canonical order.
func ListTexVoronoiMetrics() []string {
	return []string{
		string(TexVoronoiEuclidean),
		string(TexVoronoiManhattan),
		string(TexVoronoiChebyshev),
		string(TexVoronoiMinkowski),
	}
}

// ParseTexVoronoiMetric validates and normalizes a Voronoi distance metric name.
func ParseTexVoronoiMetric(raw string) (TexVoronoiMetric, error) {
	m := TexVoronoiMetric(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexVoronoiEuclidean,
		TexVoronoiManhattan,
		TexVoronoiChebyshev,
		TexVoronoiMinkowski:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex voronoi metric %q (want %s)", raw, strings.Join(ListTexVoronoiMetrics(), ", "))
	}
}

// TexVoronoiOptions configures GenerateTexVoronoi and GenerateTexVoronoiFile.
type TexVoronoiOptions struct {
	Feature    TexVoronoiFeature
	Metric     TexVoronoiMetric
	Width      int
	Height     int
	Scale      int
	Randomness float64
	Smoothness float64
	Exponent   float64
	Seed       int64
	Invert     bool
	ColorA     string
	ColorB     string
	// Octaves sums this many layers of a scalar feature, each at twice the cell frequency and half the weight of the one before (fBm); 0 or 1 is a single layer. Cell colour has one layer.
	Octaves int
	// Normalize stretches a scalar feature's values to the full 0..1 range before tinting.
	Normalize bool
}

// DefaultTexVoronoiOptions returns TexVoronoiOptions populated with defaults.
func DefaultTexVoronoiOptions() TexVoronoiOptions {
	return TexVoronoiOptions{
		Feature:    DefaultTexVoronoiFeature,
		Metric:     DefaultTexVoronoiMetric,
		Width:      DefaultTexVoronoiWidth,
		Height:     DefaultTexVoronoiHeight,
		Scale:      DefaultTexVoronoiScale,
		Randomness: DefaultTexVoronoiRandomness,
		Smoothness: DefaultTexVoronoiSmoothness,
		Exponent:   DefaultTexVoronoiExponent,
		Seed:       DefaultTexVoronoiSeed,
		Invert:     false,
		ColorA:     DefaultTexVoronoiColorA,
		ColorB:     DefaultTexVoronoiColorB,
	}
}

// TexVoronoiReport summarizes a generated 2D-periodic Voronoi texture.
type TexVoronoiReport struct {
	Output       string  `json:"output,omitempty"`
	Feature      string  `json:"feature"`
	Metric       string  `json:"metric"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	Scale        int     `json:"scale"`
	Randomness   float64 `json:"randomness"`
	Smoothness   float64 `json:"smoothness"`
	Exponent     float64 `json:"exponent"`
	Seed         int64   `json:"seed"`
	Invert       bool    `json:"invert"`
	MeanLuma     float64 `json:"meanLuma"`
	HorizSeamMAE float64 `json:"horizSeamMAE"`
	VertSeamMAE  float64 `json:"vertSeamMAE"`
	SeamMAE      float64 `json:"seamMAE"`
	Octaves      int     `json:"octaves,omitempty"`
	Normalize    bool    `json:"normalize,omitempty"`
}

type tvorSample struct {
	scalar float64
	rgb    [3]float64
	isRGB  bool
	cellX  int
	cellY  int
}

// GenerateTexVoronoi synthesizes a strictly 2D-periodic tileable Voronoi / cellular texture.
func GenerateTexVoronoi(opts TexVoronoiOptions) (*image.NRGBA, TexVoronoiReport, error) {
	feature := opts.Feature
	if strings.TrimSpace(string(feature)) == "" {
		feature = DefaultTexVoronoiFeature
	}
	feature, err := ParseTexVoronoiFeature(string(feature))
	if err != nil {
		return nil, TexVoronoiReport{}, fmt.Errorf("media: %w", err)
	}

	metric := opts.Metric
	if strings.TrimSpace(string(metric)) == "" {
		metric = DefaultTexVoronoiMetric
	}
	metric, err = ParseTexVoronoiMetric(string(metric))
	if err != nil {
		return nil, TexVoronoiReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexVoronoiWidth
	}
	if w < MinTexVoronoiDim || w > MaxTexVoronoiDim {
		return nil, TexVoronoiReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexVoronoiDim, MaxTexVoronoiDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexVoronoiHeight
	}
	if h < MinTexVoronoiDim || h > MaxTexVoronoiDim {
		return nil, TexVoronoiReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexVoronoiDim, MaxTexVoronoiDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexVoronoiScale
	}
	if scale < MinTexVoronoiScale || scale > MaxTexVoronoiScale {
		return nil, TexVoronoiReport{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexVoronoiScale, MaxTexVoronoiScale, scale)
	}

	randomness := opts.Randomness
	if math.IsNaN(randomness) || math.IsInf(randomness, 0) || randomness < MinTexVoronoiRandomness || randomness > MaxTexVoronoiRandomness {
		return nil, TexVoronoiReport{}, fmt.Errorf("media: randomness must be between %g and %g, got %v", MinTexVoronoiRandomness, MaxTexVoronoiRandomness, randomness)
	}

	smoothness := opts.Smoothness
	if math.IsNaN(smoothness) || math.IsInf(smoothness, 0) || smoothness < MinTexVoronoiSmoothness || smoothness > MaxTexVoronoiSmoothness {
		return nil, TexVoronoiReport{}, fmt.Errorf("media: smoothness must be between %g and %g, got %v", MinTexVoronoiSmoothness, MaxTexVoronoiSmoothness, smoothness)
	}

	exponent := opts.Exponent
	if exponent == 0 {
		exponent = DefaultTexVoronoiExponent
	}
	if math.IsNaN(exponent) || math.IsInf(exponent, 0) || exponent < MinTexVoronoiExponent || exponent > MaxTexVoronoiExponent {
		return nil, TexVoronoiReport{}, fmt.Errorf("media: exponent must be between %g and %g, got %v", MinTexVoronoiExponent, MaxTexVoronoiExponent, exponent)
	}

	colAStr := strings.TrimSpace(opts.ColorA)
	if colAStr == "" {
		colAStr = DefaultTexVoronoiColorA
	}
	colA, err := tvorParseHexRGB(colAStr)
	if err != nil {
		return nil, TexVoronoiReport{}, diag.Usagef("-color1: %v", err)
	}

	colBStr := strings.TrimSpace(opts.ColorB)
	if colBStr == "" {
		colBStr = DefaultTexVoronoiColorB
	}
	colB, err := tvorParseHexRGB(colBStr)
	if err != nil {
		return nil, TexVoronoiReport{}, diag.Usagef("-color2: %v", err)
	}

	octaves := opts.Octaves
	if octaves == 0 {
		octaves = DefaultTexVoronoiOctaves
	}
	if octaves < MinTexVoronoiOctaves || octaves > MaxTexVoronoiOctaves {
		return nil, TexVoronoiReport{}, fmt.Errorf("media: octaves must be between %d and %d, got %d", MinTexVoronoiOctaves, MaxTexVoronoiOctaves, octaves)
	}

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	samples := make([]tvorSample, w*h)
	lo, hi := math.Inf(1), math.Inf(-1)
	for y := range h {
		v := (float64(y) + 0.5) * invH
		for x := range w {
			u := (float64(x) + 0.5) * invW
			s := tvorEval(feature, metric, u, v, scale, randomness, smoothness, exponent, opts.Seed)
			if octaves > 1 && !s.isRGB {
				s.scalar = tvorFBM(s.scalar, octaves, feature, metric, u, v, scale, randomness, smoothness, exponent, opts.Seed)
			}
			samples[y*w+x] = s
			lo, hi = min(lo, s.scalar), max(hi, s.scalar)
		}
	}
	if opts.Normalize && feature != TexVoronoiCellColor {
		span := hi - lo
		for i := range samples {
			if span > 1e-12 {
				samples[i].scalar = (samples[i].scalar - lo) / span
			} else {
				samples[i].scalar = 0
			}
		}
	}

	lumaSum := 0.0
	for y := range h {
		rowOff := y * img.Stride
		for x := range w {
			s := samples[y*w+x]

			var rgb [3]float64
			if s.isRGB {
				rgb = s.rgb
				if opts.Invert {
					rgb[0] = 1.0 - rgb[0]
					rgb[1] = 1.0 - rgb[1]
					rgb[2] = 1.0 - rgb[2]
				}
			} else {
				val := tvorClamp01(s.scalar)
				if opts.Invert {
					val = 1.0 - val
				}
				rgb[0] = tvorLerp(colA[0], colB[0], val)
				rgb[1] = tvorLerp(colA[1], colB[1], val)
				rgb[2] = tvorLerp(colA[2], colB[2], val)
			}

			r8 := tvorQuantizeU8(rgb[0])
			g8 := tvorQuantizeU8(rgb[1])
			b8 := tvorQuantizeU8(rgb[2])

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			lumaSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	hSeam, vSeam := tvorSeamMAE(img)
	report := TexVoronoiReport{
		Feature:      string(feature),
		Metric:       string(metric),
		Width:        w,
		Height:       h,
		Scale:        scale,
		Randomness:   randomness,
		Smoothness:   smoothness,
		Exponent:     exponent,
		Seed:         opts.Seed,
		Invert:       opts.Invert,
		MeanLuma:     lumaSum / float64(w*h),
		HorizSeamMAE: hSeam,
		VertSeamMAE:  vSeam,
		SeamMAE:      0.5 * (hSeam + vSeam),
		Normalize:    opts.Normalize && feature != TexVoronoiCellColor,
	}
	if octaves > 1 && feature != TexVoronoiCellColor {
		report.Octaves = octaves
	}
	return img, report, nil
}

// GenerateTexVoronoiFile generates a 2D-periodic Voronoi texture and writes it atomically as PNG.
func GenerateTexVoronoiFile(outPath string, opts TexVoronoiOptions) (TexVoronoiReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexVoronoiReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexVoronoi(opts)
	if err != nil {
		return TexVoronoiReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexVoronoiReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexVoronoiReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// tvorEval evaluates a strictly 2D-periodic Voronoi feature at normalized UV coordinates (u, v).
func tvorEval(feature TexVoronoiFeature, metric TexVoronoiMetric, u, v float64, scale int, randomness, smoothness, exponent float64, seed int64) tvorSample {
	fx := u * float64(scale)
	fy := v * float64(scale)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	switch feature {
	case TexVoronoiSmoothF1:
		return tvorEvalSmoothF1(metric, ix, iy, lx, ly, scale, randomness, smoothness, exponent, seed)
	case TexVoronoiDistanceToEdge:
		return tvorEvalDistanceToEdge(ix, iy, lx, ly, scale, randomness, seed)
	default:
		return tvorEvalF1F2(feature, metric, ix, iy, lx, ly, scale, randomness, exponent, seed)
	}
}

// tvorFBM sums octaves layers of a scalar feature whose first layer is first, each further layer at twice the cell frequency, half the weight and its own seed, and divides by the total weight; doubling an integer frequency keeps every layer periodic.
func tvorFBM(first float64, octaves int, feature TexVoronoiFeature, metric TexVoronoiMetric, u, v float64, scale int, randomness, smoothness, exponent float64, seed int64) float64 {
	sum, norm, amp := first, 1.0, 1.0
	for o := 1; o < octaves; o++ {
		amp *= 0.5
		scale *= 2
		sum += amp * tvorEval(feature, metric, u, v, scale, randomness, smoothness, exponent, seed+int64(o)*7919).scalar
		norm += amp
	}
	return sum / norm
}

// tvorFeaturePoint returns the deterministic jittered offset inside [0, 1]^2 for a wrapped cell (cx, cy).
func tvorFeaturePoint(cx, cy int, randomness float64, seed int64) (float64, float64) {
	if randomness <= 0 {
		return 0.5, 0.5
	}
	ox := 0.5 + (tvorHash2F(cx, cy, seed+37)-0.5)*randomness
	oy := 0.5 + (tvorHash2F(cx, cy, seed+7919)-0.5)*randomness
	return ox, oy
}

// tvorDistance computes the 2D distance under the selected Voronoi metric.
func tvorDistance(dx, dy float64, metric TexVoronoiMetric, exponent float64) float64 {
	adx := math.Abs(dx)
	ady := math.Abs(dy)
	switch metric {
	case TexVoronoiManhattan:
		return adx + ady
	case TexVoronoiChebyshev:
		return math.Max(adx, ady)
	case TexVoronoiMinkowski:
		if adx == 0 && ady == 0 {
			return 0
		}
		return math.Pow(math.Pow(adx, exponent)+math.Pow(ady, exponent), 1.0/exponent)
	default:
		return math.Hypot(adx, ady)
	}
}

// tvorEvalF1F2 computes F1, F2, Crackle (F2 - F1), or Cell Color over the 3x3 periodic neighborhood.
func tvorEvalF1F2(feature TexVoronoiFeature, metric TexVoronoiMetric, ix, iy int, lx, ly float64, scale int, randomness, exponent float64, seed int64) tvorSample {
	d1 := math.Inf(1)
	d2 := math.Inf(1)
	bestCx, bestCy := 0, 0

	for dy := -1; dy <= 1; dy++ {
		cy := tvorMod(iy+dy, scale)
		for dx := -1; dx <= 1; dx++ {
			cx := tvorMod(ix+dx, scale)
			ox, oy := tvorFeaturePoint(cx, cy, randomness, seed)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			dist := tvorDistance(rx, ry, metric, exponent)
			if dist < d1 {
				d2 = d1
				d1 = dist
				bestCx = cx
				bestCy = cy
			} else if dist < d2 {
				d2 = dist
			}
		}
	}

	switch feature {
	case TexVoronoiF2:
		return tvorSample{
			scalar: tvorClamp01(d2 / math.Sqrt2),
			cellX:  bestCx,
			cellY:  bestCy,
		}
	case TexVoronoiCrackle:
		return tvorSample{
			scalar: tvorClamp01((d2 - d1) * 1.5),
			cellX:  bestCx,
			cellY:  bestCy,
		}
	case TexVoronoiCellColor:
		return tvorSample{
			rgb:   tvorCellColor(bestCx, bestCy, seed),
			isRGB: true,
			cellX: bestCx,
			cellY: bestCy,
		}
	default:
		return tvorSample{
			scalar: tvorClamp01(d1),
			cellX:  bestCx,
			cellY:  bestCy,
		}
	}
}

// tvorEvalSmoothF1 computes Blender's polynomial smooth minimum F1 over the 5x5 periodic neighborhood.
func tvorEvalSmoothF1(metric TexVoronoiMetric, ix, iy int, lx, ly float64, scale int, randomness, smoothness, exponent float64, seed int64) tvorSample {
	if smoothness <= 1e-6 {
		return tvorEvalF1F2(TexVoronoiF1, metric, ix, iy, lx, ly, scale, randomness, exponent, seed)
	}

	smoothDist := 8.0
	bestDist := math.Inf(1)
	bestCx, bestCy := 0, 0

	for dy := -2; dy <= 2; dy++ {
		cy := tvorMod(iy+dy, scale)
		for dx := -2; dx <= 2; dx++ {
			cx := tvorMod(ix+dx, scale)
			ox, oy := tvorFeaturePoint(cx, cy, randomness, seed)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			dist := tvorDistance(rx, ry, metric, exponent)
			if dist < bestDist {
				bestDist = dist
				bestCx = cx
				bestCy = cy
			}
			h := tvorSmoothstep(0.0, 1.0, 0.5+0.5*(smoothDist-dist)/smoothness)
			correction := smoothness * h * (1.0 - h)
			smoothDist = tvorLerp(smoothDist, dist, h) - correction
		}
	}

	return tvorSample{
		scalar: tvorClamp01(smoothDist),
		cellX:  bestCx,
		cellY:  bestCy,
	}
}

// tvorEvalDistanceToEdge computes the exact perpendicular distance to the nearest Voronoi cell border.
func tvorEvalDistanceToEdge(ix, iy int, lx, ly float64, scale int, randomness float64, seed int64) tvorSample {
	// Pass 1: locate the closest feature point in the 3x3 neighborhood.
	bestD2 := math.Inf(1)
	bestRx, bestRy := 0.0, 0.0
	bestDx, bestDy := 0, 0
	bestCx, bestCy := 0, 0

	for dy := -1; dy <= 1; dy++ {
		cy := tvorMod(iy+dy, scale)
		for dx := -1; dx <= 1; dx++ {
			cx := tvorMod(ix+dx, scale)
			ox, oy := tvorFeaturePoint(cx, cy, randomness, seed)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			d2 := rx*rx + ry*ry
			if d2 < bestD2 {
				bestD2 = d2
				bestRx, bestRy = rx, ry
				bestDx, bestDy = dx, dy
				bestCx, bestCy = cx, cy
			}
		}
	}

	// Pass 2: measure perpendicular bisector distance to all 8 neighbors of the winning cell.
	edgeDist := math.Inf(1)
	for dy := -1; dy <= 1; dy++ {
		ndy := bestDy + dy
		cy := tvorMod(iy+ndy, scale)
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dy == 0 {
				continue
			}
			ndx := bestDx + dx
			cx := tvorMod(ix+ndx, scale)
			ox, oy := tvorFeaturePoint(cx, cy, randomness, seed)
			rx := float64(ndx) + ox - lx
			ry := float64(ndy) + oy - ly

			vx := rx - bestRx
			vy := ry - bestRy
			l2 := vx*vx + vy*vy
			if l2 < 1e-12 {
				continue
			}
			mx := 0.5 * (bestRx + rx)
			my := 0.5 * (bestRy + ry)
			d := (mx*vx + my*vy) / math.Sqrt(l2)
			if d < edgeDist {
				edgeDist = d
			}
		}
	}
	if math.IsInf(edgeDist, 0) || edgeDist < 0 {
		edgeDist = 0
	}

	return tvorSample{
		scalar: tvorClamp01(edgeDist * 1.5),
		cellX:  bestCx,
		cellY:  bestCy,
	}
}

func tvorCellColor(cx, cy int, seed int64) [3]float64 {
	return [3]float64{
		tvorHash2F(cx, cy, seed+101),
		tvorHash2F(cx, cy, seed+211),
		tvorHash2F(cx, cy, seed+307),
	}
}

// tvorSeamMAE measures normalized RGB mean absolute error across the horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tvorSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	horizMAE = hSum / (3.0 * 255.0 * float64(h))

	vSum := 0.0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vertMAE = vSum / (3.0 * 255.0 * float64(w))
	return horizMAE, vertMAE
}

// tvorParseHexRGB parses #RRGGBB (or RRGGBB / #RGB) into normalized [0, 1] RGB channels.
func tvorParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return [3]float64{}, fmt.Errorf("invalid hex color %q (want #RRGGBB)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}, nil
}

// tvorHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tvorHash2F(x, y int, seed int64) float64 {
	h := uint64(0x243f6a8885a308d3) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tvorSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tvorClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tvorMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tvorClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tvorLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tvorQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tvorClamp01(v) * 255.0))
}
