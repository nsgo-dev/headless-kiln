package mediasprite

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexScratchesMode names a procedural surface scratch, gouge, brushed wear, or impact crack mode.
type TexScratchesMode string

const (
	TexScratchesMicro       TexScratchesMode = "micro"
	TexScratchesGouges      TexScratchesMode = "gouges"
	TexScratchesDirectional TexScratchesMode = "directional"
	TexScratchesCracks      TexScratchesMode = "cracks"
)

const (
	DefaultTexScratchesMode      = TexScratchesMicro
	DefaultTexScratchesWidth     = 512
	DefaultTexScratchesHeight    = 512
	MinTexScratchesDim           = 16
	MaxTexScratchesDim           = 4096
	DefaultTexScratchesCount     = 180
	MinTexScratchesCount         = 1
	MaxTexScratchesCount         = 5000
	DefaultTexScratchesMinLength = 0.04
	DefaultTexScratchesMaxLength = 0.22
	MinTexScratchesLength        = 0.001
	MaxTexScratchesLength        = 1.0
	DefaultTexScratchesLineWidth = 1.5
	MinTexScratchesLineWidth     = 0.5
	MaxTexScratchesLineWidth     = 24.0
	DefaultTexScratchesCurvature = 0.35
	MinTexScratchesCurvature     = 0.0
	MaxTexScratchesCurvature     = 2.0
	DefaultTexScratchesAngle     = 0.0
	DefaultTexScratchesSpread    = 15.0
	MinTexScratchesSpread        = 0.0
	MaxTexScratchesSpread        = 180.0
	DefaultTexScratchesSeed      = int64(1)
)

const tscrTwoPi = 2.0 * math.Pi

// ListTexScratchesModes returns all supported texscratches mode names in canonical order.
func ListTexScratchesModes() []string {
	return []string{
		string(TexScratchesMicro),
		string(TexScratchesGouges),
		string(TexScratchesDirectional),
		string(TexScratchesCracks),
	}
}

// ParseTexScratchesMode validates and normalizes a texscratches mode name.
func ParseTexScratchesMode(raw string) (TexScratchesMode, error) {
	m := TexScratchesMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexScratchesMicro, TexScratchesGouges, TexScratchesDirectional, TexScratchesCracks:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex scratches mode %q (want %s)", raw, strings.Join(ListTexScratchesModes(), ", "))
	}
}

// TexScratchesOptions configures GenerateTexScratches and GenerateTexScratchesFile.
// Zero-value fields use defaults; set CurvatureSet or SpreadSet to explicitly pass 0.
type TexScratchesOptions struct {
	Width        int
	Height       int
	Mode         TexScratchesMode
	Count        int
	MinLength    float64
	MaxLength    float64
	LineWidth    float64
	Curvature    float64
	CurvatureSet bool
	Angle        float64
	Spread       float64
	SpreadSet    bool
	Invert       bool
	AlphaMask    bool
	Seed         int64
}

// DefaultTexScratchesOptions returns TexScratchesOptions populated with defaults.
func DefaultTexScratchesOptions() TexScratchesOptions {
	return TexScratchesOptions{
		Width:        DefaultTexScratchesWidth,
		Height:       DefaultTexScratchesHeight,
		Mode:         DefaultTexScratchesMode,
		Count:        DefaultTexScratchesCount,
		MinLength:    DefaultTexScratchesMinLength,
		MaxLength:    DefaultTexScratchesMaxLength,
		LineWidth:    DefaultTexScratchesLineWidth,
		Curvature:    DefaultTexScratchesCurvature,
		CurvatureSet: true,
		Angle:        DefaultTexScratchesAngle,
		Spread:       DefaultTexScratchesSpread,
		SpreadSet:    true,
		Seed:         DefaultTexScratchesSeed,
	}
}

// TexScratchesReport summarizes a generated seamless scratch, gouge, brushed wear, or crack texture.
type TexScratchesReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Count            int     `json:"count"`
	CoverageFraction float64 `json:"coverageFraction"`
	MeanIntensity    float64 `json:"meanIntensity"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tscrParams struct {
	width     int
	height    int
	mode      TexScratchesMode
	count     int
	minLen    float64
	maxLen    float64
	lineWidth float64
	curvature float64
	angleRad  float64
	spreadRad float64
	invert    bool
	alphaMask bool
	seed      int64
}

type tscrRNG struct {
	state uint64
}

func tscrNewRNG(seed int64, salt uint64) *tscrRNG {
	s := uint64(seed)*0x9e3779b97f4a7c15 ^ salt ^ 0x6a09e667f3bcc908
	if s == 0 {
		s = 0x9e3779b97f4a7c15
	}
	return &tscrRNG{state: s}
}

func (r *tscrRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *tscrRNG) Float64() float64 {
	return float64(r.NextU64()>>11) * (1.0 / (1 << 53))
}

func (r *tscrRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

func (r *tscrRNG) signedF() float64 {
	return r.Float64()*2.0 - 1.0
}

type tscrPoint struct {
	x, y float64
}

type tscrCanvas struct {
	w, h int
	buf  []float64
}

func tscrNewCanvas(w, h int) *tscrCanvas {
	return &tscrCanvas{w: w, h: h, buf: make([]float64, w*h)}
}

// deposit writes intensity into toroidal pixel (ix, iy) using screen blending so overlapping strokes brighten naturally.
func (c *tscrCanvas) deposit(ix, iy int, val float64) {
	if val <= 0 {
		return
	}
	if val > 1 {
		val = 1
	}
	px := tscrMod(ix, c.w)
	py := tscrMod(iy, c.h)
	idx := py*c.w + px
	cur := c.buf[idx]
	// Screen blend preserves bright cores while letting overlapping fine wear accumulate smoothly.
	next := 1.0 - (1.0-cur)*(1.0-val)
	if next > cur {
		c.buf[idx] = next
	}
}

// drawSegment rasterizes a tapered capsule segment from p0 to p1 with toroidal wrapping across all tile boundaries.
// When rimStrength > 0, flanking displaced-metal rim highlights are drawn alongside the core scar.
func (c *tscrCanvas) DrawSegment(p0, p1 tscrPoint, r0, r1, i0, i1, rimStrength float64) {
	dx := p1.x - p0.x
	dy := p1.y - p0.y
	segLenSq := dx*dx + dy*dy

	maxR := math.Max(r0, r1)
	aa := 0.85
	reach := maxR + aa
	if rimStrength > 0 {
		reach = maxR*2.4 + aa
	}

	minX := int(math.Floor(math.Min(p0.x, p1.x) - reach))
	maxX := int(math.Ceil(math.Max(p0.x, p1.x) + reach))
	minY := int(math.Floor(math.Min(p0.y, p1.y) - reach))
	maxY := int(math.Ceil(math.Max(p0.y, p1.y) + reach))

	for iy := minY; iy <= maxY; iy++ {
		py := float64(iy) + 0.5
		for ix := minX; ix <= maxX; ix++ {
			px := float64(ix) + 0.5

			var t float64
			if segLenSq > 1e-12 {
				t = ((px-p0.x)*dx + (py-p0.y)*dy) / segLenSq
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
			}
			cx := p0.x + dx*t
			cy := p0.y + dy*t
			dist := math.Hypot(px-cx, py-cy)

			r := r0 + (r1-r0)*t
			intensity := i0 + (i1-i0)*t

			coreCov := tscrSmoothstep(r+aa, math.Max(0, r-aa), dist)
			val := coreCov * intensity

			if rimStrength > 0 && r > 0.15 {
				rimCenter := r * 1.65
				rimSigma := math.Max(0.55, r*0.42)
				rimDelta := (dist - rimCenter) / rimSigma
				rimVal := math.Exp(-0.5*rimDelta*rimDelta) * rimStrength * intensity
				if rimVal > val {
					val = rimVal
				}
			}

			if val > 1e-4 {
				c.deposit(ix, iy, val)
			}
		}
	}
}

// drawQuadraticStroke subdivides a quadratic Bezier stroke into tapered segments with smooth endpoint falloff.
func (c *tscrCanvas) drawQuadraticStroke(p0, p1, p2 tscrPoint, peakRadius, peakIntensity, taperPower, rimStrength float64, rng *tscrRNG, chatter float64) {
	chord := math.Hypot(p2.x-p0.x, p2.y-p0.y)
	ctrlSpan := math.Hypot(p1.x-p0.x, p1.y-p0.y) + math.Hypot(p2.x-p1.x, p2.y-p1.y)
	approxLen := 0.5 * (chord + ctrlSpan)
	steps := int(math.Ceil(approxLen / 8.0))
	if steps < 6 {
		steps = 6
	}
	if steps > 48 {
		steps = 48
	}

	prev := p0
	prevR := 0.0
	prevI := 0.0
	for s := 1; s <= steps; s++ {
		t := float64(s) / float64(steps)
		omt := 1.0 - t
		cur := tscrPoint{
			x: omt*omt*p0.x + 2.0*omt*t*p1.x + t*t*p2.x,
			y: omt*omt*p0.y + 2.0*omt*t*p1.y + t*t*p2.y,
		}
		taper := math.Pow(math.Sin(math.Pi*t), taperPower)
		jitter := 1.0
		if chatter > 0 && s < steps {
			jitter = 1.0 + chatter*rng.signedF()
			if jitter < 0.35 {
				jitter = 0.35
			}
		}
		curR := peakRadius * taper * jitter
		curI := peakIntensity * math.Pow(taper, 0.5)
		c.DrawSegment(prev, cur, prevR, curR, prevI, curI, rimStrength)
		prev = cur
		prevR = curR
		prevI = curI
	}
}

// GenerateTexScratches synthesizes a 100% seamless toroidal tileable scratch, gouge, brushed wear, or crack texture.
func GenerateTexScratches(opts TexScratchesOptions) (*image.NRGBA, TexScratchesReport, error) {
	p, err := tscrResolve(opts)
	if err != nil {
		return nil, TexScratchesReport{}, err
	}

	canvas := tscrNewCanvas(p.width, p.height)
	diag := math.Hypot(float64(p.width), float64(p.height))

	switch p.mode {
	case TexScratchesGouges:
		tscrRenderGouges(canvas, p, diag)
	case TexScratchesDirectional:
		tscrRenderDirectional(canvas, p, diag)
	case TexScratchesCracks:
		tscrRenderCracks(canvas, p, diag)
	default: // TexScratchesMicro
		tscrRenderMicro(canvas, p, diag)
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	covered := 0
	intensitySum := 0.0
	total := p.width * p.height

	for y := range p.height {
		rowOff := y * img.Stride
		bufOff := y * p.width
		for x := range p.width {
			v := tscrClamp01(canvas.buf[bufOff+x])
			if v > 0.05 {
				covered++
			}
			o := rowOff + x*4
			if p.alphaMask {
				var cVal uint8 = 255
				if p.invert {
					cVal = 0
				}
				img.Pix[o+0] = cVal
				img.Pix[o+1] = cVal
				img.Pix[o+2] = cVal
				img.Pix[o+3] = tscrQuantizeU8(v)
				intensitySum += v
			} else {
				outV := v
				if p.invert {
					outV = 1.0 - v
				}
				u8 := tscrQuantizeU8(outV)
				img.Pix[o+0] = u8
				img.Pix[o+1] = u8
				img.Pix[o+2] = u8
				img.Pix[o+3] = 255
				intensitySum += outV
			}
		}
	}

	hDiff, vDiff := tscrSeamMAE(img, p.alphaMask)
	report := TexScratchesReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Count:            p.count,
		CoverageFraction: tscrRound6(float64(covered) / float64(total)),
		MeanIntensity:    tscrRound6(intensitySum / float64(total)),
		SeamlessEdgeDiff: tscrRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexScratchesFile generates a seamless scratch/gouge/crack texture and writes it atomically as PNG.
func GenerateTexScratchesFile(outPath string, opts TexScratchesOptions) (TexScratchesReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexScratchesReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexScratches(opts)
	if err != nil {
		return TexScratchesReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexScratchesReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexScratchesReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tscrRenderMicro(c *tscrCanvas, p tscrParams, diag float64) {
	rng := tscrNewRNG(p.seed, 0x11)
	wF := float64(p.width)
	hF := float64(p.height)

	for range p.count {
		x0 := rng.RangeF(0, wF)
		y0 := rng.RangeF(0, hF)
		ang := rng.RangeF(0, tscrTwoPi)
		// Bias slightly toward shorter fine scuffs with occasional longer micro-scratches.
		uLen := math.Pow(rng.Float64(), 1.35)
		length := (p.minLen + (p.maxLen-p.minLen)*uLen) * diag

		p0 := tscrPoint{x: x0, y: y0}
		p2 := tscrPoint{x: x0 + math.Cos(ang)*length, y: y0 + math.Sin(ang)*length}

		// ~30% swirl scuffs get stronger arc curvature.
		curveScale := 0.45
		if rng.Float64() < 0.30 {
			curveScale = 0.85
		}
		bend := rng.signedF() * p.curvature * length * curveScale
		nx := -math.Sin(ang)
		ny := math.Cos(ang)
		p1 := tscrPoint{
			x: 0.5*(p0.x+p2.x) + nx*bend,
			y: 0.5*(p0.y+p2.y) + ny*bend,
		}

		peakRadius := 0.5 * p.lineWidth * rng.RangeF(0.45, 1.05)
		peakIntensity := rng.RangeF(0.35, 1.0)
		c.drawQuadraticStroke(p0, p1, p2, peakRadius, peakIntensity, 0.75, 0.0, rng, 0.12)
	}
}

func tscrRenderGouges(c *tscrCanvas, p tscrParams, diag float64) {
	rng := tscrNewRNG(p.seed, 0x22)
	wF := float64(p.width)
	hF := float64(p.height)

	for range p.count {
		x0 := rng.RangeF(0, wF)
		y0 := rng.RangeF(0, hF)
		ang := rng.RangeF(0, tscrTwoPi)
		length := rng.RangeF(p.minLen, p.maxLen) * diag

		p0 := tscrPoint{x: x0, y: y0}
		p2 := tscrPoint{x: x0 + math.Cos(ang)*length, y: y0 + math.Sin(ang)*length}

		bend := rng.signedF() * p.curvature * length * 0.55
		nx := -math.Sin(ang)
		ny := math.Cos(ang)
		p1 := tscrPoint{
			x: 0.5*(p0.x+p2.x) + nx*bend,
			y: 0.5*(p0.y+p2.y) + ny*bend,
		}

		peakRadius := 0.5 * p.lineWidth * rng.RangeF(1.0, 2.0)
		peakIntensity := rng.RangeF(0.75, 1.0)
		rimStrength := rng.RangeF(0.32, 0.52)
		c.drawQuadraticStroke(p0, p1, p2, peakRadius, peakIntensity, 0.60, rimStrength, rng, 0.22)
	}
}

func tscrRenderDirectional(c *tscrCanvas, p tscrParams, diag float64) {
	rng := tscrNewRNG(p.seed, 0x33)
	wF := float64(p.width)
	hF := float64(p.height)

	for range p.count {
		x0 := rng.RangeF(0, wF)
		y0 := rng.RangeF(0, hF)
		ang := p.angleRad + rng.signedF()*p.spreadRad
		length := rng.RangeF(p.minLen, p.maxLen) * diag

		p0 := tscrPoint{x: x0, y: y0}
		p2 := tscrPoint{x: x0 + math.Cos(ang)*length, y: y0 + math.Sin(ang)*length}

		// Brushed/dragged streaks stay mostly linear, gently bending with curvature.
		bend := rng.signedF() * p.curvature * length * 0.22
		nx := -math.Sin(ang)
		ny := math.Cos(ang)
		p1 := tscrPoint{
			x: 0.5*(p0.x+p2.x) + nx*bend,
			y: 0.5*(p0.y+p2.y) + ny*bend,
		}

		peakRadius := 0.5 * p.lineWidth * rng.RangeF(0.45, 1.1)
		peakIntensity := rng.RangeF(0.30, 1.0)
		c.drawQuadraticStroke(p0, p1, p2, peakRadius, peakIntensity, 0.70, 0.0, rng, 0.08)
	}
}

type tscrCrackAnchor struct {
	pos    tscrPoint
	ang    float64
	radius float64
	inten  float64
}

func tscrRenderCracks(c *tscrCanvas, p tscrParams, diag float64) {
	rng := tscrNewRNG(p.seed, 0x44)
	wF := float64(p.width)
	hF := float64(p.height)

	// Scale impact node count gently with branch count.
	numNodes := int(math.Round(math.Sqrt(float64(p.count)) / 3.0))
	if numNodes < 1 {
		numNodes = 1
	}
	if numNodes > 16 {
		numNodes = 16
	}
	if numNodes > p.count {
		numNodes = p.count
	}

	nodes := make([]tscrPoint, numNodes)
	for i := range numNodes {
		nodes[i] = tscrPoint{x: rng.RangeF(0, wF), y: rng.RangeF(0, hF)}
	}

	// Allocate ~45% of branches as primary radiating cracks and the rest as secondary/tertiary forks.
	primaryCount := int(math.Ceil(float64(p.count) * 0.45))
	if primaryCount < numNodes {
		primaryCount = numNodes
	}
	if primaryCount > p.count {
		primaryCount = p.count
	}
	forkCount := p.count - primaryCount

	anchors := make([]tscrCrackAnchor, 0, p.count*4)

	// Trace primary cracks radiating from impact nodes.
	for i := range primaryCount {
		nodeIdx := i % numNodes
		node := nodes[nodeIdx]
		rayIdx := i / numNodes
		raysForNode := (primaryCount - nodeIdx + numNodes - 1) / numNodes
		baseAng := (float64(rayIdx) / float64(max(1, raysForNode))) * tscrTwoPi
		ang := baseAng + rng.signedF()*(tscrTwoPi/float64(max(3, raysForNode*2)))

		length := rng.RangeF(p.minLen, p.maxLen) * diag
		startRadius := 0.5 * p.lineWidth * rng.RangeF(0.85, 1.45)
		startIntensity := rng.RangeF(0.80, 1.0)

		anchors = tscrTraceCrackBranch(c, node, ang, length, startRadius, startIntensity, p.curvature, rng, anchors)
	}

	// Draw small impact shatter cores at each node.
	for _, node := range nodes {
		coreR := math.Max(0.8, p.lineWidth*0.9)
		c.DrawSegment(node, node, coreR, coreR, 0.95, 0.95, 0.0)
	}

	// Trace secondary/tertiary fracture forks branching off existing crack vertices.
	for range forkCount {
		if len(anchors) == 0 {
			break
		}
		a := anchors[int(rng.NextU64()%uint64(len(anchors)))]
		sign := 1.0
		if rng.Float64() < 0.5 {
			sign = -1.0
		}
		forkAng := a.ang + sign*rng.RangeF(0.38, 1.15)
		length := rng.RangeF(p.minLen, p.maxLen) * diag * rng.RangeF(0.35, 0.72)
		startRadius := math.Max(0.25, a.radius*rng.RangeF(0.55, 0.85))
		startIntensity := math.Max(0.30, a.inten*rng.RangeF(0.65, 0.95))

		anchors = tscrTraceCrackBranch(c, a.pos, forkAng, length, startRadius, startIntensity, p.curvature, rng, anchors)
	}
}

func tscrTraceCrackBranch(
	c *tscrCanvas,
	start tscrPoint,
	angle, length, startRadius, startIntensity, curvature float64,
	rng *tscrRNG,
	anchors []tscrCrackAnchor,
) []tscrCrackAnchor {
	segs := int(math.Ceil(length / 14.0))
	if segs < 4 {
		segs = 4
	}
	if segs > 12 {
		segs = 12
	}

	stepLen := length / float64(segs)
	cur := start
	curAng := angle
	jagAmp := 0.18 + 0.32*curvature
	prevR := startRadius
	prevI := startIntensity

	for s := 1; s <= segs; s++ {
		if s > 1 {
			curAng += rng.signedF() * jagAmp
		}
		segL := stepLen * rng.RangeF(0.75, 1.25)
		next := tscrPoint{
			x: cur.x + math.Cos(curAng)*segL,
			y: cur.y + math.Sin(curAng)*segL,
		}
		frac := 1.0 - float64(s)/float64(segs)
		nextR := startRadius * math.Pow(math.Max(0, frac), 0.75)
		nextI := startIntensity * math.Pow(math.Max(0, frac), 0.45)

		c.DrawSegment(cur, next, prevR, nextR, prevI, nextI, 0.0)

		if s < segs && nextR > 0.25 {
			anchors = append(anchors, tscrCrackAnchor{
				pos:    next,
				ang:    curAng,
				radius: nextR,
				inten:  nextI,
			})
		}

		cur = next
		prevR = nextR
		prevI = nextI
	}
	return anchors
}

func tscrResolve(opts TexScratchesOptions) (tscrParams, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexScratchesMode
	}
	mode, err := ParseTexScratchesMode(string(mode))
	if err != nil {
		return tscrParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexScratchesWidth
	}
	if w < MinTexScratchesDim || w > MaxTexScratchesDim {
		return tscrParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexScratchesDim, MaxTexScratchesDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexScratchesHeight
	}
	if h < MinTexScratchesDim || h > MaxTexScratchesDim {
		return tscrParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexScratchesDim, MaxTexScratchesDim, h)
	}

	count := opts.Count
	if count == 0 {
		count = DefaultTexScratchesCount
	}
	if count < MinTexScratchesCount || count > MaxTexScratchesCount {
		return tscrParams{}, fmt.Errorf("media: count must be between %d and %d, got %d", MinTexScratchesCount, MaxTexScratchesCount, count)
	}

	minLen := opts.MinLength
	if minLen == 0 {
		minLen = DefaultTexScratchesMinLength
	}
	if math.IsNaN(minLen) || math.IsInf(minLen, 0) || minLen <= 0 || minLen > MaxTexScratchesLength {
		return tscrParams{}, fmt.Errorf("media: min-len must be in (0, %g], got %v", MaxTexScratchesLength, minLen)
	}

	maxLen := opts.MaxLength
	if maxLen == 0 {
		maxLen = DefaultTexScratchesMaxLength
	}
	if math.IsNaN(maxLen) || math.IsInf(maxLen, 0) || maxLen <= 0 || maxLen > MaxTexScratchesLength {
		return tscrParams{}, fmt.Errorf("media: max-len must be in (0, %g], got %v", MaxTexScratchesLength, maxLen)
	}
	if minLen > maxLen {
		return tscrParams{}, fmt.Errorf("media: min-len (%v) must be <= max-len (%v)", minLen, maxLen)
	}

	lineWidth := opts.LineWidth
	if lineWidth == 0 {
		lineWidth = DefaultTexScratchesLineWidth
	}
	if math.IsNaN(lineWidth) || math.IsInf(lineWidth, 0) || lineWidth < MinTexScratchesLineWidth || lineWidth > MaxTexScratchesLineWidth {
		return tscrParams{}, fmt.Errorf("media: line-width must be between %g and %g, got %v", MinTexScratchesLineWidth, MaxTexScratchesLineWidth, lineWidth)
	}

	curvature := opts.Curvature
	if !opts.CurvatureSet && curvature == 0 {
		curvature = DefaultTexScratchesCurvature
	}
	if math.IsNaN(curvature) || math.IsInf(curvature, 0) || curvature < MinTexScratchesCurvature || curvature > MaxTexScratchesCurvature {
		return tscrParams{}, fmt.Errorf("media: curvature must be between %g and %g, got %v", MinTexScratchesCurvature, MaxTexScratchesCurvature, curvature)
	}

	angle := opts.Angle
	if math.IsNaN(angle) || math.IsInf(angle, 0) {
		return tscrParams{}, fmt.Errorf("media: angle must be finite, got %v", angle)
	}

	spread := opts.Spread
	if !opts.SpreadSet && spread == 0 {
		spread = DefaultTexScratchesSpread
	}
	if math.IsNaN(spread) || math.IsInf(spread, 0) || spread < MinTexScratchesSpread || spread > MaxTexScratchesSpread {
		return tscrParams{}, fmt.Errorf("media: spread must be between %g and %g, got %v", MinTexScratchesSpread, MaxTexScratchesSpread, spread)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexScratchesSeed
	}

	return tscrParams{
		width:     w,
		height:    h,
		mode:      mode,
		count:     count,
		minLen:    minLen,
		maxLen:    maxLen,
		lineWidth: lineWidth,
		curvature: curvature,
		angleRad:  angle * math.Pi / 180.0,
		spreadRad: spread * math.Pi / 180.0,
		invert:    opts.Invert,
		alphaMask: opts.AlphaMask,
		seed:      seed,
	}, nil
}

// tscrSeamMAE measures normalized channel mean absolute error across the horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tscrSeamMAE(img *image.NRGBA, includeAlpha bool) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}

	channels := 3.0
	if includeAlpha {
		channels = 4.0
	}

	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
		if includeAlpha {
			hSum += math.Abs(float64(img.Pix[oL+3]) - float64(img.Pix[oR+3]))
		}
	}
	horizMAE = hSum / (channels * 255.0 * float64(h))

	vSum := 0.0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
		if includeAlpha {
			vSum += math.Abs(float64(img.Pix[oT+3]) - float64(img.Pix[oB+3]))
		}
	}
	vertMAE = vSum / (channels * 255.0 * float64(w))
	return horizMAE, vertMAE
}

func tscrSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tscrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tscrMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tscrClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tscrQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tscrClamp01(v) * 255.0))
}

func tscrRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
