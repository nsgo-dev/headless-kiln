package mediatexmagic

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

// TexLightningMode names a procedural electric lightning VFX sprite layout.
type TexLightningMode string

const (
	TexLightningModeBolt TexLightningMode = "bolt"
	TexLightningModeArc  TexLightningMode = "arc"
	TexLightningModeOrb  TexLightningMode = "orb"
	TexLightningModeWeb  TexLightningMode = "web"
)

const (
	DefaultTexLightningMode       = TexLightningModeBolt
	DefaultTexLightningWidth      = 512
	DefaultTexLightningHeight     = 512
	MinTexLightningDim            = 64
	MaxTexLightningDim            = 4096
	DefaultTexLightningBolts      = 2
	MinTexLightningBolts          = 1
	MaxTexLightningBolts          = 16
	DefaultTexLightningBranches   = 6
	MinTexLightningBranches       = 0
	MaxTexLightningBranches       = 48
	DefaultTexLightningJaggedness = 0.35
	MinTexLightningJaggedness     = 0.05
	MaxTexLightningJaggedness     = 1.0
	DefaultTexLightningThickness  = 2.5
	MinTexLightningThickness      = 0.8
	MaxTexLightningThickness      = 16.0
	DefaultTexLightningGlow       = 14.0
	MinTexLightningGlow           = 1.0
	MaxTexLightningGlow           = 64.0
	DefaultTexLightningColor      = "#38BDF8"
	DefaultTexLightningAlpha      = true
	DefaultTexLightningSeed       = int64(1)
)

// ListTexLightningModes returns all supported lightning VFX sprite modes in canonical order.
func ListTexLightningModes() []string {
	return []string{
		string(TexLightningModeBolt),
		string(TexLightningModeArc),
		string(TexLightningModeOrb),
		string(TexLightningModeWeb),
	}
}

// ParseTexLightningMode validates and normalizes a lightning VFX mode name.
func ParseTexLightningMode(raw string) (TexLightningMode, error) {
	m := TexLightningMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexLightningModeBolt,
		TexLightningModeArc,
		TexLightningModeOrb,
		TexLightningModeWeb:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex lightning mode %q (want %s)", raw, strings.Join(ListTexLightningModes(), ", "))
	}
}

// TexLightningOptions configures GenerateTexLightning and GenerateTexLightningFile.
type TexLightningOptions struct {
	Width      int
	Height     int
	Mode       TexLightningMode
	Bolts      int
	Branches   int
	Jaggedness float64
	Thickness  float64
	Glow       float64
	Color      string
	Alpha      bool
	Seed       int64
}

// DefaultTexLightningOptions returns TexLightningOptions populated with defaults.
func DefaultTexLightningOptions() TexLightningOptions {
	return TexLightningOptions{
		Width:      DefaultTexLightningWidth,
		Height:     DefaultTexLightningHeight,
		Mode:       DefaultTexLightningMode,
		Bolts:      DefaultTexLightningBolts,
		Branches:   DefaultTexLightningBranches,
		Jaggedness: DefaultTexLightningJaggedness,
		Thickness:  DefaultTexLightningThickness,
		Glow:       DefaultTexLightningGlow,
		Color:      DefaultTexLightningColor,
		Alpha:      DefaultTexLightningAlpha,
		Seed:       DefaultTexLightningSeed,
	}
}

// TexLightningReport summarizes a generated procedural lightning VFX sprite.
type TexLightningReport struct {
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Mode           string  `json:"mode"`
	Bolts          int     `json:"bolts"`
	SegmentsDrawn  int     `json:"segmentsDrawn"`
	MeanIntensity  float64 `json:"meanIntensity"`
	PeakIntensity  float64 `json:"peakIntensity"`
	BorderMaxAlpha float64 `json:"borderMaxAlpha"`
	Alpha          bool    `json:"alpha"`
}

type tltnPoint struct {
	x, y float64
}

type tltnSegment struct {
	x0, y0, x1, y1 float64
	radius         float64
	glow           float64
	intensity      float64
}

type tltnSpot struct {
	x, y      float64
	radius    float64
	glow      float64
	intensity float64
}

type tltnRNG struct {
	state uint64
}

func tltnNewRNG(seed int64) *tltnRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &tltnRNG{state: s}
}

func (r *tltnRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *tltnRNG) NextFloat() float64 {
	return float64(r.NextU64()>>11) * (1.0 / (1 << 53))
}

func (r *tltnRNG) nextSigned() float64 {
	return r.NextFloat()*2.0 - 1.0
}

func (r *tltnRNG) nextRange(lo, hi float64) float64 {
	return lo + (hi-lo)*r.NextFloat()
}

// GenerateTexLightning synthesizes a deterministic lightning bolt, electric arc,
// Tesla orb, or storm web VFX sprite with an incandescent white core and exponential outer glow.
func GenerateTexLightning(opts TexLightningOptions) (*image.NRGBA, TexLightningReport, error) {
	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexLightningMode
	}
	mode, err := ParseTexLightningMode(string(mode))
	if err != nil {
		return nil, TexLightningReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexLightningWidth
	}
	if w < MinTexLightningDim || w > MaxTexLightningDim {
		return nil, TexLightningReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexLightningDim, MaxTexLightningDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexLightningHeight
	}
	if h < MinTexLightningDim || h > MaxTexLightningDim {
		return nil, TexLightningReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexLightningDim, MaxTexLightningDim, h)
	}

	bolts := opts.Bolts
	if bolts == 0 {
		bolts = DefaultTexLightningBolts
	}
	if bolts < MinTexLightningBolts || bolts > MaxTexLightningBolts {
		return nil, TexLightningReport{}, fmt.Errorf("media: bolts must be between %d and %d, got %d", MinTexLightningBolts, MaxTexLightningBolts, bolts)
	}

	branches := opts.Branches
	if branches < MinTexLightningBranches || branches > MaxTexLightningBranches {
		return nil, TexLightningReport{}, fmt.Errorf("media: branches must be between %d and %d, got %d", MinTexLightningBranches, MaxTexLightningBranches, branches)
	}

	jaggedness := opts.Jaggedness
	if jaggedness == 0 {
		jaggedness = DefaultTexLightningJaggedness
	}
	if math.IsNaN(jaggedness) || math.IsInf(jaggedness, 0) || jaggedness < MinTexLightningJaggedness || jaggedness > MaxTexLightningJaggedness {
		return nil, TexLightningReport{}, fmt.Errorf("media: jaggedness must be between %g and %g, got %v", MinTexLightningJaggedness, MaxTexLightningJaggedness, jaggedness)
	}

	thickness := opts.Thickness
	if thickness == 0 {
		thickness = DefaultTexLightningThickness
	}
	if math.IsNaN(thickness) || math.IsInf(thickness, 0) || thickness < MinTexLightningThickness || thickness > MaxTexLightningThickness {
		return nil, TexLightningReport{}, fmt.Errorf("media: thickness must be between %g and %g, got %v", MinTexLightningThickness, MaxTexLightningThickness, thickness)
	}

	glow := opts.Glow
	if glow == 0 {
		glow = DefaultTexLightningGlow
	}
	if math.IsNaN(glow) || math.IsInf(glow, 0) || glow < MinTexLightningGlow || glow > MaxTexLightningGlow {
		return nil, TexLightningReport{}, fmt.Errorf("media: glow must be between %g and %g, got %v", MinTexLightningGlow, MaxTexLightningGlow, glow)
	}

	colorStr := strings.TrimSpace(opts.Color)
	if colorStr == "" {
		colorStr = DefaultTexLightningColor
	}
	colorRGB, err := tltnParseHexRGB(colorStr)
	if err != nil {
		return nil, TexLightningReport{}, diag.Usagef("-color: %v", err)
	}

	resolved := TexLightningOptions{
		Width:      w,
		Height:     h,
		Mode:       mode,
		Bolts:      bolts,
		Branches:   branches,
		Jaggedness: jaggedness,
		Thickness:  thickness,
		Glow:       glow,
		Color:      colorStr,
		Alpha:      opts.Alpha,
		Seed:       opts.Seed,
	}

	colorLin := [3]float64{
		tltnSRGBToLinear(colorRGB[0]),
		tltnSRGBToLinear(colorRGB[1]),
		tltnSRGBToLinear(colorRGB[2]),
	}

	rng := tltnNewRNG(resolved.Seed)
	segments, spots := tltnBuildGeometry(resolved, rng)

	coreBuf := make([]float64, w*h)
	glowBuf := make([]float64, w*h)

	for _, seg := range segments {
		tltnRasterizeSegment(coreBuf, glowBuf, w, h, seg)
	}
	for _, spot := range spots {
		tltnRasterizeSpot(coreBuf, glowBuf, w, h, spot)
	}

	minDim := w
	if h < minDim {
		minDim = h
	}
	rMax := 1.0 - 1.0/float64(minDim) - 1e-6
	rFadeStart := rMax * 0.78
	xEdgeMax := 1.0 - 1.0/float64(w) - 1e-6
	yEdgeMax := 1.0 - 1.0/float64(h) - 1e-6

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	sumIntensity := 0.0
	peakIntensity := 0.0
	borderMaxAlpha := 0.0

	for y := range h {
		py := 2.0*((float64(y)+0.5)*invH) - 1.0
		ay := math.Abs(py)
		yMask := tltnSmoothstep(yEdgeMax, yEdgeMax*0.80, ay)
		rowOff := y * img.Stride
		rowIdx := y * w
		isYBorder := y == 0 || y == h-1

		for x := range w {
			px := 2.0*((float64(x)+0.5)*invW) - 1.0
			ax := math.Abs(px)
			xMask := tltnSmoothstep(xEdgeMax, xEdgeMax*0.80, ax)

			var edgeMask float64
			switch mode {
			case TexLightningModeBolt:
				edgeMask = xMask
			case TexLightningModeArc:
				edgeMask = yMask
			case TexLightningModeOrb:
				r := math.Hypot(px, py)
				edgeMask = tltnSmoothstep(rMax, rFadeStart, r)
			case TexLightningModeWeb:
				edgeMask = xMask * yMask
			}

			idx := rowIdx + x
			coreVal := tltnClamp01(coreBuf[idx] * edgeMask)
			glowVal := tltnClamp01(glowBuf[idx] * edgeMask)
			intensity := tltnClamp01(math.Max(coreVal, glowVal))
			heat := tltnClamp01(math.Pow(coreVal, 0.85))

			sumIntensity += intensity
			if intensity > peakIntensity {
				peakIntensity = intensity
			}

			linR := colorLin[0] + (1.0-colorLin[0])*heat
			linG := colorLin[1] + (1.0-colorLin[1])*heat
			linB := colorLin[2] + (1.0-colorLin[2])*heat

			var r8, g8, b8, a8 uint8
			if resolved.Alpha {
				a8 = tltnQuantizeU8(intensity)
				if a8 == 0 {
					r8, g8, b8 = 0, 0, 0
				} else {
					r8 = tltnQuantizeU8(tltnLinearToSRGB(linR))
					g8 = tltnQuantizeU8(tltnLinearToSRGB(linG))
					b8 = tltnQuantizeU8(tltnLinearToSRGB(linB))
				}
			} else {
				r8 = tltnQuantizeU8(tltnLinearToSRGB(linR * intensity))
				g8 = tltnQuantizeU8(tltnLinearToSRGB(linG * intensity))
				b8 = tltnQuantizeU8(tltnLinearToSRGB(linB * intensity))
				a8 = 255
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = a8

			if isYBorder || x == 0 || x == w-1 {
				ba := float64(a8) / 255.0
				if ba > borderMaxAlpha {
					borderMaxAlpha = ba
				}
			}
		}
	}

	report := TexLightningReport{
		Width:          w,
		Height:         h,
		Mode:           string(mode),
		Bolts:          bolts,
		SegmentsDrawn:  len(segments),
		MeanIntensity:  sumIntensity / float64(w*h),
		PeakIntensity:  peakIntensity,
		BorderMaxAlpha: borderMaxAlpha,
		Alpha:          resolved.Alpha,
	}
	return img, report, nil
}

// GenerateTexLightningFile generates a procedural lightning VFX sprite and writes it atomically as PNG.
func GenerateTexLightningFile(outPath string, opts TexLightningOptions) (TexLightningReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexLightningReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexLightning(opts)
	if err != nil {
		return TexLightningReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexLightningReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexLightningReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tltnBuildGeometry(opts TexLightningOptions, rng *tltnRNG) ([]tltnSegment, []tltnSpot) {
	wf := float64(opts.Width)
	hf := float64(opts.Height)
	minDim := math.Min(wf, hf)

	var segments []tltnSegment
	var spots []tltnSpot
	var polylines [][]tltnPoint

	switch opts.Mode {
	case TexLightningModeArc:
		left := tltnPoint{x: wf * 0.05, y: hf * 0.5}
		right := tltnPoint{x: wf * 0.95, y: hf * 0.5}
		spots = append(spots,
			tltnSpot{x: left.x, y: left.y, radius: opts.Thickness * 1.4, glow: opts.Glow * 1.1, intensity: 0.95},
			tltnSpot{x: right.x, y: right.y, radius: opts.Thickness * 1.4, glow: opts.Glow * 1.1, intensity: 0.95},
		)

		for i := range opts.Bolts {
			yJitter0 := 0.0
			yJitter1 := 0.0
			radScale := 1.0
			intScale := 1.0
			if i > 0 {
				yJitter0 = rng.nextSigned() * hf * 0.06
				yJitter1 = rng.nextSigned() * hf * 0.06
				radScale = rng.nextRange(0.65, 0.88)
				intScale = rng.nextRange(0.82, 0.96)
			}
			p0 := tltnPoint{x: left.x, y: tltnClamp(left.y+yJitter0, hf*0.18, hf*0.82)}
			p1 := tltnPoint{x: right.x, y: tltnClamp(right.y+yJitter1, hf*0.18, hf*0.82)}
			pts := tltnSubdivide(p0, p1, 6, opts.Jaggedness*0.36, rng)
			polylines = append(polylines, pts)
			segments = tltnAppendPolyline(segments, pts, opts.Thickness*radScale, opts.Glow, intScale, false)
		}

		for b := range opts.Branches {
			poly := polylines[b%len(polylines)]
			if len(poly) < 4 {
				continue
			}
			idx := int(rng.nextRange(0.15, 0.85) * float64(len(poly)-1))
			origin := poly[idx]
			sign := 1.0
			if rng.NextFloat() < 0.5 {
				sign = -1.0
			}
			angle := sign * rng.nextRange(0.35, 1.15)
			if rng.NextFloat() < 0.35 {
				angle = math.Pi - angle
			}
			length := minDim * rng.nextRange(0.10, 0.28)
			end := tltnPoint{
				x: tltnClamp(origin.x+math.Cos(angle)*length, wf*0.04, wf*0.96),
				y: tltnClamp(origin.y+math.Sin(angle)*length, hf*0.12, hf*0.88),
			}
			bpts := tltnSubdivide(origin, end, 4, opts.Jaggedness*0.42, rng)
			rad := math.Max(0.7, opts.Thickness*rng.nextRange(0.32, 0.58))
			segments = tltnAppendPolyline(segments, bpts, rad, opts.Glow*0.72, rng.nextRange(0.55, 0.85), true)
		}

	case TexLightningModeOrb:
		cx := wf * 0.5
		cy := hf * 0.5
		coreRad := math.Max(opts.Thickness*2.2, minDim*0.045)
		spots = append(spots, tltnSpot{
			x:         cx,
			y:         cy,
			radius:    coreRad,
			glow:      math.Max(opts.Glow*1.6, minDim*0.14),
			intensity: 1.0,
		})

		baseAngle := rng.nextRange(0, 2*math.Pi)
		maxR := minDim * 0.39
		for i := range opts.Bolts {
			theta := baseAngle + 2.0*math.Pi*float64(i)/float64(opts.Bolts) + rng.nextSigned()*(math.Pi/float64(opts.Bolts)*0.45)
			reach := maxR * rng.nextRange(0.68, 0.98)
			end := tltnPoint{
				x: cx + math.Cos(theta)*reach,
				y: cy + math.Sin(theta)*reach,
			}
			pts := tltnSubdivide(tltnPoint{x: cx, y: cy}, end, 5, opts.Jaggedness*0.38, rng)
			polylines = append(polylines, pts)
			radScale := rng.nextRange(0.78, 1.0)
			segments = tltnAppendPolyline(segments, pts, opts.Thickness*radScale, opts.Glow, rng.nextRange(0.88, 1.0), true)
		}

		for b := range opts.Branches {
			poly := polylines[b%len(polylines)]
			if len(poly) < 4 {
				continue
			}
			idx := int(rng.nextRange(0.20, 0.78) * float64(len(poly)-1))
			origin := poly[idx]
			outAngle := math.Atan2(origin.y-cy, origin.x-cx)
			sign := 1.0
			if rng.NextFloat() < 0.5 {
				sign = -1.0
			}
			angle := outAngle + sign*rng.nextRange(0.30, 0.95)
			length := minDim * rng.nextRange(0.08, 0.22)
			end := tltnPoint{
				x: origin.x + math.Cos(angle)*length,
				y: origin.y + math.Sin(angle)*length,
			}
			// Keep branch tip inside the safe circular falloff radius.
			dx := end.x - cx
			dy := end.y - cy
			if d := math.Hypot(dx, dy); d > maxR {
				scale := maxR / d
				end.x = cx + dx*scale
				end.y = cy + dy*scale
			}
			bpts := tltnSubdivide(origin, end, 4, opts.Jaggedness*0.42, rng)
			rad := math.Max(0.7, opts.Thickness*rng.nextRange(0.30, 0.55))
			segments = tltnAppendPolyline(segments, bpts, rad, opts.Glow*0.70, rng.nextRange(0.55, 0.82), true)
		}

	case TexLightningModeWeb:
		cx := wf * 0.5
		cy := hf * 0.5
		nodeCount := opts.Bolts*2 + 3
		if nodeCount < 5 {
			nodeCount = 5
		}
		nodes := make([]tltnPoint, 0, nodeCount)
		nodes = append(nodes, tltnPoint{
			x: cx + rng.nextSigned()*wf*0.08,
			y: cy + rng.nextSigned()*hf*0.08,
		})
		ringCount := nodeCount - 1
		baseAngle := rng.nextRange(0, 2*math.Pi)
		for i := range ringCount {
			theta := baseAngle + 2.0*math.Pi*float64(i)/float64(ringCount) + rng.nextSigned()*0.22
			rx := wf * rng.nextRange(0.22, 0.38)
			ry := hf * rng.nextRange(0.22, 0.38)
			nodes = append(nodes, tltnPoint{
				x: cx + math.Cos(theta)*rx,
				y: cy + math.Sin(theta)*ry,
			})
		}

		// Connect hub to spokes and perimeter ring links to form an electric web.
		for i := 1; i < len(nodes); i++ {
			pts := tltnSubdivide(nodes[0], nodes[i], 5, opts.Jaggedness*0.36, rng)
			polylines = append(polylines, pts)
			radScale := rng.nextRange(0.72, 1.0)
			segments = tltnAppendPolyline(segments, pts, opts.Thickness*radScale, opts.Glow, rng.nextRange(0.85, 1.0), false)

			nextIdx := i + 1
			if nextIdx >= len(nodes) {
				nextIdx = 1
			}
			ringPts := tltnSubdivide(nodes[i], nodes[nextIdx], 5, opts.Jaggedness*0.38, rng)
			polylines = append(polylines, ringPts)
			segments = tltnAppendPolyline(segments, ringPts, opts.Thickness*rng.nextRange(0.60, 0.85), opts.Glow*0.9, rng.nextRange(0.75, 0.95), false)
		}
		spots = append(spots, tltnSpot{
			x:         nodes[0].x,
			y:         nodes[0].y,
			radius:    opts.Thickness * 1.4,
			glow:      opts.Glow * 1.2,
			intensity: 1.0,
		})

		for b := range opts.Branches {
			poly := polylines[b%len(polylines)]
			if len(poly) < 4 {
				continue
			}
			idx := int(rng.nextRange(0.18, 0.82) * float64(len(poly)-1))
			origin := poly[idx]
			angle := rng.nextRange(0, 2*math.Pi)
			length := minDim * rng.nextRange(0.08, 0.24)
			end := tltnPoint{
				x: tltnClamp(origin.x+math.Cos(angle)*length, wf*0.10, wf*0.90),
				y: tltnClamp(origin.y+math.Sin(angle)*length, hf*0.10, hf*0.90),
			}
			bpts := tltnSubdivide(origin, end, 4, opts.Jaggedness*0.42, rng)
			rad := math.Max(0.7, opts.Thickness*rng.nextRange(0.30, 0.55))
			segments = tltnAppendPolyline(segments, bpts, rad, opts.Glow*0.72, rng.nextRange(0.55, 0.82), true)
		}

	default: // TexLightningModeBolt
		for i := range opts.Bolts {
			var x0, x1 float64
			radScale := 1.0
			intScale := 1.0
			if i == 0 {
				x0 = wf * (0.5 + rng.nextSigned()*0.08)
				x1 = wf * (0.5 + rng.nextSigned()*0.12)
			} else {
				x0 = wf * rng.nextRange(0.28, 0.72)
				x1 = wf * rng.nextRange(0.24, 0.76)
				radScale = rng.nextRange(0.68, 0.90)
				intScale = rng.nextRange(0.84, 0.96)
			}
			p0 := tltnPoint{x: x0, y: hf * 0.03}
			p1 := tltnPoint{x: x1, y: hf * 0.97}
			pts := tltnSubdivide(p0, p1, 6, opts.Jaggedness*0.36, rng)
			polylines = append(polylines, pts)
			segments = tltnAppendPolyline(segments, pts, opts.Thickness*radScale, opts.Glow, intScale, false)
		}

		for b := range opts.Branches {
			poly := polylines[b%len(polylines)]
			if len(poly) < 4 {
				continue
			}
			idx := int(rng.nextRange(0.12, 0.80) * float64(len(poly)-1))
			origin := poly[idx]
			sign := 1.0
			if rng.NextFloat() < 0.5 {
				sign = -1.0
			}
			// Fork downward and outward from the vertical bolt.
			angle := math.Pi*0.5 + sign*rng.nextRange(0.32, 1.05)
			length := minDim * rng.nextRange(0.14, 0.36)
			end := tltnPoint{
				x: tltnClamp(origin.x+math.Cos(angle)*length, wf*0.12, wf*0.88),
				y: tltnClamp(origin.y+math.Sin(angle)*length, hf*0.05, hf*0.97),
			}
			bpts := tltnSubdivide(origin, end, 4, opts.Jaggedness*0.42, rng)
			rad := math.Max(0.7, opts.Thickness*rng.nextRange(0.32, 0.60))
			segments = tltnAppendPolyline(segments, bpts, rad, opts.Glow*0.72, rng.nextRange(0.58, 0.86), true)
		}
	}

	return segments, spots
}

// tltnSubdivide recursively applies midpoint displacement perpendicular to a line segment.
func tltnSubdivide(a, b tltnPoint, depth int, ampRatio float64, rng *tltnRNG) []tltnPoint {
	n := 1 << depth
	pts := make([]tltnPoint, n+1)
	pts[0] = a
	pts[n] = b

	tltnSubdivideRange(pts, 0, n, ampRatio, rng)
	return pts
}

func tltnSubdivideRange(pts []tltnPoint, lo, hi int, ampRatio float64, rng *tltnRNG) {
	if hi-lo <= 1 {
		return
	}
	mid := (lo + hi) / 2
	p0 := pts[lo]
	p1 := pts[hi]
	dx := p1.x - p0.x
	dy := p1.y - p0.y
	segLen := math.Hypot(dx, dy)
	mx := 0.5 * (p0.x + p1.x)
	my := 0.5 * (p0.y + p1.y)
	if segLen > 1e-6 {
		nx := -dy / segLen
		ny := dx / segLen
		offset := rng.nextSigned() * segLen * ampRatio
		mx += nx * offset
		my += ny * offset
	}
	pts[mid] = tltnPoint{x: mx, y: my}

	nextAmp := ampRatio * 0.88
	tltnSubdivideRange(pts, lo, mid, nextAmp, rng)
	tltnSubdivideRange(pts, mid, hi, nextAmp, rng)
}

func tltnAppendPolyline(dst []tltnSegment, pts []tltnPoint, radius, glow, intensity float64, taper bool) []tltnSegment {
	n := len(pts) - 1
	if n <= 0 {
		return dst
	}
	invN := 1.0 / float64(n)
	for i := range n {
		r := radius
		g := glow
		inten := intensity
		if taper {
			t := (float64(i) + 0.5) * invN
			fall := 1.0 - 0.65*t
			r = math.Max(0.55, radius*fall)
			g = math.Max(1.0, glow*(1.0-0.35*t))
			inten = intensity * (1.0 - 0.55*t)
		}
		dst = append(dst, tltnSegment{
			x0:        pts[i].x,
			y0:        pts[i].y,
			x1:        pts[i+1].x,
			y1:        pts[i+1].y,
			radius:    r,
			glow:      g,
			intensity: inten,
		})
	}
	return dst
}

func tltnRasterizeSegment(coreBuf, glowBuf []float64, w, h int, seg tltnSegment) {
	cutR := seg.radius + seg.glow*6.2
	minX := int(math.Floor(math.Min(seg.x0, seg.x1) - cutR))
	maxX := int(math.Ceil(math.Max(seg.x0, seg.x1) + cutR))
	minY := int(math.Floor(math.Min(seg.y0, seg.y1) - cutR))
	maxY := int(math.Ceil(math.Max(seg.y0, seg.y1) + cutR))

	if maxX < 0 || minX >= w || maxY < 0 || minY >= h {
		return
	}
	if minX < 0 {
		minX = 0
	}
	if maxX >= w {
		maxX = w - 1
	}
	if minY < 0 {
		minY = 0
	}
	if maxY >= h {
		maxY = h - 1
	}

	dx := seg.x1 - seg.x0
	dy := seg.y1 - seg.y0
	lenSq := dx*dx + dy*dy
	invLenSq := 0.0
	if lenSq > 1e-12 {
		invLenSq = 1.0 / lenSq
	}

	coreScale := math.Max(0.55, seg.radius*0.75)
	invCoreSq := 1.0 / (coreScale * coreScale)
	invGlow := 1.0 / math.Max(1.0, seg.glow)
	invInnerGlow := 1.0 / math.Max(0.75, seg.glow*0.32)
	cutR2 := cutR * cutR
	fadeStart := cutR * 0.84

	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		rowOff := y * w
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			var t float64
			if invLenSq > 0 {
				t = ((px-seg.x0)*dx + (py-seg.y0)*dy) * invLenSq
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
			}
			qx := seg.x0 + dx*t
			qy := seg.y0 + dy*t
			ex := px - qx
			ey := py - qy
			d2 := ex*ex + ey*ey
			if d2 >= cutR2 {
				continue
			}
			d := math.Sqrt(d2)

			c := seg.intensity * math.Exp(-d2*invCoreSq)
			g := seg.intensity * (0.68*math.Exp(-d*invGlow) + 0.32*math.Exp(-d*invInnerGlow))
			if d > fadeStart {
				g *= tltnSmoothstep(cutR, fadeStart, d)
			}

			idx := rowOff + x
			if c > coreBuf[idx] {
				coreBuf[idx] = c
			}
			if g > glowBuf[idx] {
				glowBuf[idx] = g
			}
		}
	}
}

func tltnRasterizeSpot(coreBuf, glowBuf []float64, w, h int, spot tltnSpot) {
	cutR := spot.radius + spot.glow*6.2
	minX := int(math.Floor(spot.x - cutR))
	maxX := int(math.Ceil(spot.x + cutR))
	minY := int(math.Floor(spot.y - cutR))
	maxY := int(math.Ceil(spot.y + cutR))

	if maxX < 0 || minX >= w || maxY < 0 || minY >= h {
		return
	}
	if minX < 0 {
		minX = 0
	}
	if maxX >= w {
		maxX = w - 1
	}
	if minY < 0 {
		minY = 0
	}
	if maxY >= h {
		maxY = h - 1
	}

	coreScale := math.Max(0.8, spot.radius*0.85)
	invCoreSq := 1.0 / (coreScale * coreScale)
	invGlow := 1.0 / math.Max(1.0, spot.glow)
	cutR2 := cutR * cutR
	fadeStart := cutR * 0.84

	for y := minY; y <= maxY; y++ {
		py := float64(y) + 0.5
		dy := py - spot.y
		dy2 := dy * dy
		rowOff := y * w
		for x := minX; x <= maxX; x++ {
			px := float64(x) + 0.5
			dx := px - spot.x
			d2 := dx*dx + dy2
			if d2 >= cutR2 {
				continue
			}
			d := math.Sqrt(d2)
			c := spot.intensity * math.Exp(-d2*invCoreSq)
			g := spot.intensity * math.Exp(-d*invGlow)
			if d > fadeStart {
				g *= tltnSmoothstep(cutR, fadeStart, d)
			}

			idx := rowOff + x
			if c > coreBuf[idx] {
				coreBuf[idx] = c
			}
			if g > glowBuf[idx] {
				glowBuf[idx] = g
			}
		}
	}
}

func tltnParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(raw) {
	case 3:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	case 6:
		// already RRGGBB
	case 8:
		raw = raw[:6]
	default:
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

func tltnSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tltnClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tltnSRGBToLinear(c float64) float64 {
	c = tltnClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tltnLinearToSRGB(c float64) float64 {
	c = tltnClamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tltnClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tltnClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tltnQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tltnClamp01(v) * 255.0))
}
