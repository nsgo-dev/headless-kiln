package mediatexdelight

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

// TexDecalType names a procedural alpha-transparent game decal type.
type TexDecalType string

const (
	TexDecalScorch     TexDecalType = "scorch"
	TexDecalBulletHole TexDecalType = "bullet-hole"
	TexDecalSplatter   TexDecalType = "splatter"
	TexDecalPuddle     TexDecalType = "puddle"
	TexDecalGlassCrack TexDecalType = "glass-crack"
)

const (
	DefaultTexDecalType      = TexDecalScorch
	DefaultTexDecalWidth     = 512
	DefaultTexDecalHeight    = 512
	MinTexDecalDim           = 32
	MaxTexDecalDim           = 4096
	DefaultTexDecalRadius    = 0.72
	MinTexDecalRadius        = 0.15
	MaxTexDecalRadius        = 0.92
	DefaultTexDecalIntensity = 0.9
	MinTexDecalIntensity     = 0.1
	MaxTexDecalIntensity     = 1.0
	DefaultTexDecalDetail    = 14
	MinTexDecalDetail        = 3
	MaxTexDecalDetail        = 64
	DefaultTexDecalSeed      = int64(1)
)

// ListTexDecalTypes returns all supported procedural game decal type names in canonical order.
func ListTexDecalTypes() []string {
	return []string{
		string(TexDecalScorch),
		string(TexDecalBulletHole),
		string(TexDecalSplatter),
		string(TexDecalPuddle),
		string(TexDecalGlassCrack),
	}
}

// ParseTexDecalType validates and normalizes a game decal type name.
func ParseTexDecalType(raw string) (TexDecalType, error) {
	t := TexDecalType(strings.ToLower(strings.TrimSpace(raw)))
	switch t {
	case TexDecalScorch,
		TexDecalBulletHole,
		TexDecalSplatter,
		TexDecalPuddle,
		TexDecalGlassCrack:
		return t, nil
	default:
		return "", fmt.Errorf("unknown gen tex decal type %q (want %s)", raw, strings.Join(ListTexDecalTypes(), ", "))
	}
}

// DefaultTexDecalColor returns the default #RRGGBB hex color for a decal type.
func DefaultTexDecalColor(t TexDecalType) string {
	switch t {
	case TexDecalBulletHole:
		return "#3F3F46"
	case TexDecalSplatter:
		return "#E11D48"
	case TexDecalPuddle:
		return "#1E293B"
	case TexDecalGlassCrack:
		return "#E0F2FE"
	default:
		return "#18181B"
	}
}

// TexDecalOptions configures GenerateTexDecal and GenerateTexDecalFile.
type TexDecalOptions struct {
	Width     int
	Height    int
	Type      TexDecalType
	Radius    float64
	Intensity float64
	Detail    int
	Color     string
	Seed      int64
}

// DefaultTexDecalOptions returns TexDecalOptions populated with defaults.
func DefaultTexDecalOptions() TexDecalOptions {
	return TexDecalOptions{
		Width:     DefaultTexDecalWidth,
		Height:    DefaultTexDecalHeight,
		Type:      DefaultTexDecalType,
		Radius:    DefaultTexDecalRadius,
		Intensity: DefaultTexDecalIntensity,
		Detail:    DefaultTexDecalDetail,
		Seed:      DefaultTexDecalSeed,
	}
}

// TexDecalReport summarizes a generated alpha-transparent game decal texture.
type TexDecalReport struct {
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Type           string  `json:"type"`
	Radius         float64 `json:"radius"`
	OpaqueFraction float64 `json:"opaqueFraction"`
	MeanAlpha      float64 `json:"meanAlpha"`
	BorderMaxAlpha float64 `json:"borderMaxAlpha"`
}

// GenerateTexDecal synthesizes a deterministic RGBA alpha-transparent game decal
// guaranteed to fade strictly to alpha == 0 on the 1-pixel outer border.
func GenerateTexDecal(opts TexDecalOptions) (*image.NRGBA, TexDecalReport, error) {
	decalType := opts.Type
	if strings.TrimSpace(string(decalType)) == "" {
		decalType = DefaultTexDecalType
	}
	decalType, err := ParseTexDecalType(string(decalType))
	if err != nil {
		return nil, TexDecalReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexDecalWidth
	}
	if w < MinTexDecalDim || w > MaxTexDecalDim {
		return nil, TexDecalReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexDecalDim, MaxTexDecalDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexDecalHeight
	}
	if h < MinTexDecalDim || h > MaxTexDecalDim {
		return nil, TexDecalReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexDecalDim, MaxTexDecalDim, h)
	}

	radius := opts.Radius
	if radius == 0 {
		radius = DefaultTexDecalRadius
	}
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < MinTexDecalRadius || radius > MaxTexDecalRadius {
		return nil, TexDecalReport{}, fmt.Errorf("media: radius must be between %g and %g, got %v", MinTexDecalRadius, MaxTexDecalRadius, radius)
	}

	intensity := opts.Intensity
	if intensity == 0 {
		intensity = DefaultTexDecalIntensity
	}
	if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity < MinTexDecalIntensity || intensity > MaxTexDecalIntensity {
		return nil, TexDecalReport{}, fmt.Errorf("media: intensity must be between %g and %g, got %v", MinTexDecalIntensity, MaxTexDecalIntensity, intensity)
	}

	detail := opts.Detail
	if detail == 0 {
		detail = DefaultTexDecalDetail
	}
	if detail < MinTexDecalDetail || detail > MaxTexDecalDetail {
		return nil, TexDecalReport{}, fmt.Errorf("media: detail must be between %d and %d, got %d", MinTexDecalDetail, MaxTexDecalDetail, detail)
	}

	colorStr := strings.TrimSpace(opts.Color)
	if colorStr == "" {
		colorStr = DefaultTexDecalColor(decalType)
	}
	baseRGB, err := tdclParseHexRGB(colorStr)
	if err != nil {
		return nil, TexDecalReport{}, diag.Usagef("-color: %v", err)
	}
	baseLin := [3]float64{
		tdclSRGBToLinear(baseRGB[0]),
		tdclSRGBToLinear(baseRGB[1]),
		tdclSRGBToLinear(baseRGB[2]),
	}

	// rMax is strictly smaller than the radial distance of any 1-pixel border sample
	// on both square and non-square images, guaranteeing BorderMaxAlpha == 0.
	minDim := w
	if h < minDim {
		minDim = h
	}
	rMax := 1.0 - 1.0/float64(minDim) - 1e-6
	rFadeStart := rMax * 0.86
	effRadius := math.Min(radius, rMax*0.95)
	pixelSize := 2.0 / float64(minDim)

	state := tdclBuildState(decalType, effRadius, detail, pixelSize, opts.Seed)

	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	opaqueCount := 0
	sumAlpha := 0.0
	borderMaxAlpha := 0.0

	for y := range h {
		py := 2.0*((float64(y)+0.5)*invH) - 1.0
		rowOff := y * img.Stride
		isYBorder := y == 0 || y == h-1
		for x := range w {
			px := 2.0*((float64(x)+0.5)*invW) - 1.0
			r := math.Hypot(px, py)

			borderMask := tdclSmoothstep(rMax, rFadeStart, r)
			var lin [3]float64
			var alpha float64
			if borderMask > 0 {
				lin, alpha = tdclEvalPixel(decalType, state, baseLin, px, py, r, effRadius, intensity, opts.Seed)
				alpha = tdclClamp01(alpha * borderMask)
			}

			a8 := tdclQuantizeU8(alpha)
			var r8, g8, b8 uint8
			if a8 > 0 {
				opaqueCount++
				r8 = tdclQuantizeU8(tdclLinearToSRGB(lin[0]))
				g8 = tdclQuantizeU8(tdclLinearToSRGB(lin[1]))
				b8 = tdclQuantizeU8(tdclLinearToSRGB(lin[2]))
			}
			af := float64(a8) / 255.0
			sumAlpha += af

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = a8

			if isYBorder || x == 0 || x == w-1 {
				if af > borderMaxAlpha {
					borderMaxAlpha = af
				}
			}
		}
	}

	total := float64(w * h)
	report := TexDecalReport{
		Width:          w,
		Height:         h,
		Type:           string(decalType),
		Radius:         radius,
		OpaqueFraction: float64(opaqueCount) / total,
		MeanAlpha:      sumAlpha / total,
		BorderMaxAlpha: borderMaxAlpha,
	}
	return img, report, nil
}

// GenerateTexDecalFile generates a procedural alpha-transparent game decal and writes it atomically as PNG.
func GenerateTexDecalFile(outPath string, opts TexDecalOptions) (TexDecalReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexDecalReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexDecal(opts)
	if err != nil {
		return TexDecalReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexDecalReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexDecalReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// tdclSeg represents a single line segment with precomputed bounding box and width.
type tdclSeg struct {
	ax, ay float64
	bx, by float64
	w0, w1 float64
	bright float64
	minX   float64
	maxX   float64
	minY   float64
	maxY   float64
}

// tdclDrop represents an elongated radial paint droplet or satellite spot.
type tdclDrop struct {
	ax, ay float64
	bx, by float64
	r0, r1 float64
	minX   float64
	maxX   float64
	minY   float64
	maxY   float64
}

// tdclRay holds precomputed angular ray parameters for scorch marks.
type tdclRay struct {
	angle  float64
	length float64
	width  float64
	weight float64
}

// tdclHarmonic holds a low-frequency angular contour harmonic.
type tdclHarmonic struct {
	freq  float64
	phase float64
	amp   float64
}

// tdclState holds deterministic per-decal precomputed geometry.
type tdclState struct {
	pixelSize float64
	rays      []tdclRay
	segs      []tdclSeg
	drops     []tdclDrop
	harmonics []tdclHarmonic
	pools     []tdclDrop
}

// tdclRNG is a deterministic SplitMix64 generator.
type tdclRNG struct {
	state uint64
}

func tdclNewRNG(seed int64) *tdclRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	if s == 0 {
		s = 0x517cc1b727220a95
	}
	return &tdclRNG{state: s}
}

func (r *tdclRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *tdclRNG) Float64() float64 {
	return float64(r.NextU64()>>11) * (1.0 / (1 << 53))
}

func (r *tdclRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

func tdclMakeSeg(ax, ay, bx, by, w0, w1, bright, pad float64) tdclSeg {
	maxW := math.Max(w0, w1) + pad
	return tdclSeg{
		ax: ax, ay: ay, bx: bx, by: by,
		w0: w0, w1: w1, bright: bright,
		minX: math.Min(ax, bx) - maxW,
		maxX: math.Max(ax, bx) + maxW,
		minY: math.Min(ay, by) - maxW,
		maxY: math.Max(ay, by) + maxW,
	}
}

func tdclMakeDrop(ax, ay, bx, by, r0, r1, pad float64) tdclDrop {
	maxR := math.Max(r0, r1) + pad
	return tdclDrop{
		ax: ax, ay: ay, bx: bx, by: by,
		r0: r0, r1: r1,
		minX: math.Min(ax, bx) - maxR,
		maxX: math.Max(ax, bx) + maxR,
		minY: math.Min(ay, by) - maxR,
		maxY: math.Max(ay, by) + maxR,
	}
}

func tdclBuildState(t TexDecalType, radius float64, detail int, pixelSize float64, seed int64) tdclState {
	rng := tdclNewRNG(seed ^ int64(len(t))*0x2545f491)
	st := tdclState{pixelSize: pixelSize}

	switch t {
	case TexDecalScorch:
		st.rays = make([]tdclRay, detail)
		step := 2.0 * math.Pi / float64(detail)
		for i := range detail {
			baseAng := float64(i)*step + rng.RangeF(-0.36, 0.36)*step
			st.rays[i] = tdclRay{
				angle:  baseAng,
				length: radius * rng.RangeF(0.62, 1.04),
				width:  rng.RangeF(0.08, 0.24) * (14.0 / math.Max(6.0, float64(detail))),
				weight: rng.RangeF(0.55, 1.0),
			}
		}

	case TexDecalBulletHole:
		baseW := math.Max(pixelSize*1.2, radius*0.018)
		pad := pixelSize * 3.0
		step := 2.0 * math.Pi / float64(detail)
		for i := range detail {
			ang := float64(i)*step + rng.RangeF(-0.32, 0.32)*step
			rStart := radius * rng.RangeF(0.22, 0.30)
			rEnd := radius * rng.RangeF(0.58, 0.96)
			steps := 4
			px := rStart * math.Cos(ang)
			py := rStart * math.Sin(ang)
			curAng := ang
			for s := 1; s <= steps; s++ {
				frac := float64(s) / float64(steps)
				rNext := rStart + (rEnd-rStart)*frac
				curAng += rng.RangeF(-0.18, 0.18)
				nx := rNext * math.Cos(curAng)
				ny := rNext * math.Sin(curAng)
				w0 := baseW * (1.15 - 0.75*float64(s-1)/float64(steps))
				w1 := baseW * (1.15 - 0.75*frac)
				st.segs = append(st.segs, tdclMakeSeg(px, py, nx, ny, w0, w1, 0.85, pad))
				// Secondary fork crack on mid-segments.
				if s == 2 && rng.Float64() < 0.45 {
					forkAng := curAng + rng.RangeF(0.28, 0.65)*(2.0*math.Floor(rng.Float64()*2.0)-1.0)
					forkLen := (rEnd - rStart) * rng.RangeF(0.22, 0.42)
					fx := nx + forkLen*math.Cos(forkAng)
					fy := ny + forkLen*math.Sin(forkAng)
					st.segs = append(st.segs, tdclMakeSeg(nx, ny, fx, fy, w1*0.85, baseW*0.25, 0.65, pad))
				}
				px, py = nx, ny
			}
		}

	case TexDecalSplatter:
		st.harmonics = []tdclHarmonic{
			{freq: 3, phase: rng.RangeF(0, 2*math.Pi), amp: 0.14},
			{freq: 5, phase: rng.RangeF(0, 2*math.Pi), amp: 0.11},
			{freq: 7, phase: rng.RangeF(0, 2*math.Pi), amp: 0.08},
			{freq: 11, phase: rng.RangeF(0, 2*math.Pi), amp: 0.05},
		}
		pad := pixelSize * 3.0
		step := 2.0 * math.Pi / float64(detail)
		for i := range detail {
			ang := float64(i)*step + rng.RangeF(-0.35, 0.35)*step
			ca, sa := math.Cos(ang), math.Sin(ang)

			// Radial splash arm / streak extending from core.
			armStart := radius * rng.RangeF(0.26, 0.38)
			armEnd := radius * rng.RangeF(0.50, 0.78)
			rStart := radius * rng.RangeF(0.055, 0.105)
			rEnd := radius * rng.RangeF(0.018, 0.052)
			st.drops = append(st.drops, tdclMakeDrop(
				armStart*ca, armStart*sa,
				armEnd*ca, armEnd*sa,
				rStart, rEnd, pad,
			))

			// Ejected satellite droplet further out along the same ray.
			dropDist := armEnd + radius*rng.RangeF(0.06, 0.18)
			if dropDist > radius*0.92 {
				dropDist = radius * 0.92
			}
			dropLen := radius * rng.RangeF(0.02, 0.07)
			dropR := radius * rng.RangeF(0.022, 0.065)
			st.drops = append(st.drops, tdclMakeDrop(
				(dropDist-dropLen*0.5)*ca, (dropDist-dropLen*0.5)*sa,
				(dropDist+dropLen*0.5)*ca, (dropDist+dropLen*0.5)*sa,
				dropR*0.65, dropR, pad,
			))

			// Fine secondary mist droplet nearby.
			ang2 := ang + rng.RangeF(-0.22, 0.22)
			dist2 := radius * rng.RangeF(0.48, 0.92)
			r2 := radius * rng.RangeF(0.012, 0.032)
			cx2, cy2 := dist2*math.Cos(ang2), dist2*math.Sin(ang2)
			st.drops = append(st.drops, tdclMakeDrop(cx2, cy2, cx2, cy2, r2, r2, pad))
		}

	case TexDecalPuddle:
		harmCount := 5
		if detail > 20 {
			harmCount = 7
		}
		st.harmonics = make([]tdclHarmonic, harmCount)
		for i := range harmCount {
			freq := float64(i + 2)
			amp := 0.16 / math.Pow(float64(i+1), 0.72)
			st.harmonics[i] = tdclHarmonic{
				freq:  freq,
				phase: rng.RangeF(0, 2*math.Pi),
				amp:   amp,
			}
		}
		// Small satellite micro-pools near the puddle shoreline.
		poolCount := detail / 3
		if poolCount < 2 {
			poolCount = 2
		}
		if poolCount > 12 {
			poolCount = 12
		}
		pad := pixelSize * 4.0
		for range poolCount {
			ang := rng.RangeF(0, 2*math.Pi)
			dist := radius * rng.RangeF(0.68, 0.88)
			pr := radius * rng.RangeF(0.03, 0.085)
			cx, cy := dist*math.Cos(ang), dist*math.Sin(ang)
			st.pools = append(st.pools, tdclMakeDrop(cx, cy, cx, cy, pr, pr, pad))
		}

	case TexDecalGlassCrack:
		baseW := math.Max(pixelSize*1.15, radius*0.012)
		pad := pixelSize * 3.0
		step := 2.0 * math.Pi / float64(detail)

		// Precompute radial arm angles and polyline nodes for concentric ring bridges.
		ringFracs := []float64{0.20, 0.38, 0.58, 0.78}
		armNodes := make([][][2]float64, detail)
		armLens := make([]float64, detail)

		for i := range detail {
			ang := float64(i)*step + rng.RangeF(-0.30, 0.30)*step
			armLen := radius * rng.RangeF(0.56, 0.96)
			armLens[i] = armLen
			nodes := make([][2]float64, len(ringFracs)+2)
			nodes[0] = [2]float64{rng.RangeF(-0.012, 0.012) * radius, rng.RangeF(-0.012, 0.012) * radius}
			curAng := ang
			for k, rf := range ringFracs {
				curAng += rng.RangeF(-0.10, 0.10)
				rk := armLen * (rf + rng.RangeF(-0.04, 0.04))
				nodes[k+1] = [2]float64{rk * math.Cos(curAng), rk * math.Sin(curAng)}
			}
			curAng += rng.RangeF(-0.12, 0.12)
			nodes[len(ringFracs)+1] = [2]float64{armLen * math.Cos(curAng), armLen * math.Sin(curAng)}
			armNodes[i] = nodes

			for s := 0; s < len(nodes)-1; s++ {
				t0 := float64(s) / float64(len(nodes)-1)
				t1 := float64(s+1) / float64(len(nodes)-1)
				w0 := baseW * (1.25 - 0.75*t0)
				w1 := baseW * (1.25 - 0.75*t1)
				bright := 1.0 - 0.25*t0
				st.segs = append(st.segs, tdclMakeSeg(
					nodes[s][0], nodes[s][1],
					nodes[s+1][0], nodes[s+1][1],
					w0, w1, bright, pad,
				))
			}
		}

		// Concentric shatter arcs connecting adjacent radial arms.
		for k := range ringFracs {
			ringProb := 0.88 - 0.16*float64(k)
			ringW := baseW * (0.85 - 0.12*float64(k))
			for i := range detail {
				if rng.Float64() > ringProb {
					continue
				}
				j := (i + 1) % detail
				p0 := armNodes[i][k+1]
				p1 := armNodes[j][k+1]
				// Slight inward/outward midpoint bow for authentic glass shard facets.
				mx := 0.5 * (p0[0] + p1[0]) * rng.RangeF(0.92, 1.06)
				my := 0.5 * (p0[1] + p1[1]) * rng.RangeF(0.92, 1.06)
				st.segs = append(st.segs, tdclMakeSeg(p0[0], p0[1], mx, my, ringW, ringW*0.9, 0.85, pad))
				st.segs = append(st.segs, tdclMakeSeg(mx, my, p1[0], p1[1], ringW*0.9, ringW, 0.85, pad))
			}
		}
	}

	return st
}

func tdclEvalPixel(
	t TexDecalType,
	st tdclState,
	baseLin [3]float64,
	px, py, r, radius, intensity float64,
	seed int64,
) ([3]float64, float64) {
	switch t {
	case TexDecalBulletHole:
		return tdclEvalBulletHole(st, baseLin, px, py, r, radius, intensity, seed)
	case TexDecalSplatter:
		return tdclEvalSplatter(st, baseLin, px, py, r, radius, intensity, seed)
	case TexDecalPuddle:
		return tdclEvalPuddle(st, baseLin, px, py, r, radius, intensity, seed)
	case TexDecalGlassCrack:
		return tdclEvalGlassCrack(st, baseLin, px, py, r, radius, intensity, seed)
	default:
		return tdclEvalScorch(st, baseLin, px, py, r, radius, intensity, seed)
	}
}

func tdclEvalScorch(
	st tdclState,
	baseLin [3]float64,
	px, py, r, radius, intensity float64,
	seed int64,
) ([3]float64, float64) {
	theta := math.Atan2(py, px)
	nLow := tdclFBM(px*3.2, py*3.2, 4, seed+17)
	nHigh := tdclFBM(px*11.0, py*11.0, 3, seed+91)

	// Radiating char rays.
	raySum := 0.0
	for i := range st.rays {
		ray := st.rays[i]
		dAng := tdclAngleDiff(theta, ray.angle)
		angProfile := math.Exp(-(dAng * dAng) / (2.0 * ray.width * ray.width))
		if angProfile < 1e-3 {
			continue
		}
		lenWarp := ray.length * (0.82 + 0.32*nLow)
		radProfile := tdclSmoothstep(lenWarp, lenWarp*0.18, r)
		streak := angProfile * radProfile * ray.weight * (0.65 + 0.35*nHigh)
		if streak > raySum {
			raySum = streak
		}
	}

	// Dark central blast crater + smoky soot halo.
	craterR := radius * (0.34 + 0.10*(nLow-0.5))
	crater := tdclSmoothstep(craterR*1.35, craterR*0.25, r)

	haloR := radius * (0.94 + 0.22*(nLow-0.5))
	halo := math.Pow(tdclClamp01(1.0-r/math.Max(haloR, 1e-4)), 1.75) * (0.55 + 0.45*nLow)

	alpha := tdclClamp01(math.Max(crater, math.Max(raySum*0.92, halo*0.78))) * intensity

	// Shade: deepest soot black in crater, base color on rays, slightly warmer dusty ash at outer smoke.
	craterDark := 1.0 - 0.72*crater
	ashLift := (1.0 - crater) * 0.035 * nHigh
	lin := [3]float64{
		tdclClamp01(baseLin[0]*craterDark + ashLift*1.1),
		tdclClamp01(baseLin[1]*craterDark + ashLift*0.95),
		tdclClamp01(baseLin[2]*craterDark + ashLift*0.85),
	}
	return lin, alpha
}

func tdclEvalBulletHole(
	st tdclState,
	baseLin [3]float64,
	px, py, r, radius, intensity float64,
	seed int64,
) ([3]float64, float64) {
	nWarp := tdclFBM(px*6.0, py*6.0, 4, seed+31)
	nGrain := tdclFBM(px*18.0, py*18.0, 3, seed+109)

	// Chipped radial coordinate.
	rChip := r + (nWarp-0.5)*radius*0.14 + (nGrain-0.5)*radius*0.03
	boreR := radius * 0.23
	rimOuterR := radius * 0.48
	dustOuterR := radius * 0.74

	// Central dark bore.
	boreMask := tdclSmoothstep(boreR+st.pixelSize*2.0, boreR-st.pixelSize*2.0, rChip)

	// Pulverized chipped rim around the bore.
	rimMask := tdclSmoothstep(rimOuterR+radius*0.06, boreR*0.95, rChip) * (0.70 + 0.30*nGrain)

	// Subtle outer impact dust.
	dustMask := tdclSmoothstep(dustOuterR, boreR, rChip) * 0.35 * (0.45 + 0.55*nWarp)

	// Radial fracture cracks.
	crackMask := 0.0
	for i := range st.segs {
		s := &st.segs[i]
		if px < s.minX || px > s.maxX || py < s.minY || py > s.maxY {
			continue
		}
		d, t := tdclDistToSeg(px, py, s.ax, s.ay, s.bx, s.by)
		w := s.w0 + (s.w1-s.w0)*t
		c := tdclSmoothstep(w+st.pixelSize*1.2, w*0.3, d) * s.bright
		if c > crackMask {
			crackMask = c
		}
	}

	alpha := tdclClamp01(math.Max(boreMask, math.Max(rimMask, math.Max(crackMask*0.95, dustMask)))) * intensity

	// Directional bevel highlight on rim (light from top-left).
	dirLight := 0.0
	if r > 1e-5 {
		dirLight = (-px*0.707 - py*0.707) / r
	}
	rimFactor := tdclClamp01(rimMask * (1.0 - boreMask))
	brightMul := 1.0 + rimFactor*(0.75+0.35*dirLight+0.25*nGrain)
	// Darken inside bore and along cracks.
	darkMul := (1.0 - 0.90*boreMask) * (1.0 - 0.78*crackMask*(1.0-boreMask))
	pulvLift := rimFactor * (0.14 + 0.08*math.Max(0, dirLight))

	lin := [3]float64{
		tdclClamp01(baseLin[0]*brightMul*darkMul + pulvLift*darkMul),
		tdclClamp01(baseLin[1]*brightMul*darkMul + pulvLift*darkMul),
		tdclClamp01(baseLin[2]*brightMul*darkMul + pulvLift*darkMul),
	}
	return lin, alpha
}

func tdclEvalSplatter(
	st tdclState,
	baseLin [3]float64,
	px, py, r, radius, intensity float64,
	seed int64,
) ([3]float64, float64) {
	theta := math.Atan2(py, px)
	nEdge := tdclFBM(px*4.5, py*4.5, 4, seed+53)

	// Organic lobed central splash body.
	coreR := radius * 0.40
	for _, h := range st.harmonics {
		coreR += radius * h.amp * math.Sin(h.freq*theta+h.phase)
	}
	coreR += radius * 0.14 * (nEdge - 0.5)

	minSDF := r - coreR

	// Union with radially ejected splash arms and satellite droplets.
	for i := range st.drops {
		dr := &st.drops[i]
		if px < dr.minX || px > dr.maxX || py < dr.minY || py > dr.maxY {
			continue
		}
		d, t := tdclDistToSeg(px, py, dr.ax, dr.ay, dr.bx, dr.by)
		rad := dr.r0 + (dr.r1-dr.r0)*t
		sdf := d - rad
		if sdf < minSDF {
			minSDF = sdf
		}
	}

	aa := math.Max(st.pixelSize*1.25, 0.004)
	bodyMask := tdclSmoothstep(aa, -aa, minSDF)
	alpha := tdclClamp01(bodyMask) * intensity

	// Slightly darker wet rim near the boundary + subtle glossy interior highlight.
	edgeDark := tdclSmoothstep(-radius*0.08, 0.0, minSDF)
	gloss := tdclSmoothstep(-radius*0.04, -radius*0.16, minSDF) * tdclSmoothstep(0.42, 0.78, nEdge) * 0.14
	shade := 1.0 - 0.28*edgeDark

	lin := [3]float64{
		tdclClamp01(baseLin[0]*shade + gloss),
		tdclClamp01(baseLin[1]*shade + gloss),
		tdclClamp01(baseLin[2]*shade + gloss),
	}
	return lin, alpha
}

func tdclEvalPuddle(
	st tdclState,
	baseLin [3]float64,
	px, py, r, radius, intensity float64,
	seed int64,
) ([3]float64, float64) {
	// Domain-warped organic contour.
	wx := (tdclFBM(px*2.6, py*2.6, 3, seed+71) - 0.5) * radius * 0.24
	wy := (tdclFBM(px*2.6+4.3, py*2.6-2.9, 3, seed+137) - 0.5) * radius * 0.24
	qx, qy := px+wx, py+wy
	qr := math.Hypot(qx, qy)
	theta := math.Atan2(qy, qx)

	puddleR := radius * 0.72
	for _, h := range st.harmonics {
		puddleR += radius * h.amp * math.Sin(h.freq*theta+h.phase)
	}
	minSDF := qr - puddleR

	// Satellite micro-pools.
	for i := range st.pools {
		pl := &st.pools[i]
		if px < pl.minX || px > pl.maxX || py < pl.minY || py > pl.maxY {
			continue
		}
		d := math.Hypot(px-pl.ax, py-pl.ay) - pl.r0
		if d < minSDF {
			minSDF = d
		}
	}

	// Smooth shoreline transition.
	shoreW := math.Max(st.pixelSize*2.5, radius*0.045)
	mask := tdclSmoothstep(shoreW, -shoreW, minSDF)

	// Darkened capillary wet rim along the inner edge.
	rimBand := math.Exp(-math.Pow((minSDF+shoreW*1.2)/(shoreW*1.8), 2.0))

	// Subtle iridescent / specular sheen inside the puddle.
	sheenNoise := tdclFBM(px*4.2+1.7, py*4.2-0.8, 3, seed+211)
	innerMask := tdclSmoothstep(-shoreW*0.5, -shoreW*3.5, minSDF)
	iridPhase := sheenNoise*6.2831853 + (px*0.6-py*0.8)*3.2
	iridR := (0.5 + 0.5*math.Sin(iridPhase)) * 0.055 * innerMask
	iridG := (0.5 + 0.5*math.Sin(iridPhase+2.094)) * 0.055 * innerMask
	iridB := (0.5 + 0.5*math.Sin(iridPhase+4.188)) * 0.070 * innerMask

	// Soft top-left specular puddle glint.
	glint := math.Pow(tdclClamp01(0.5+0.5*sheenNoise-(px*0.35+py*0.35)), 4.0) * 0.12 * innerMask

	// Slightly higher opacity on the darkened wet rim, translucent interior.
	alpha := tdclClamp01(mask*(0.84+0.16*rimBand)) * intensity
	rimDark := 1.0 - 0.42*rimBand

	lin := [3]float64{
		tdclClamp01(baseLin[0]*rimDark + iridR + glint),
		tdclClamp01(baseLin[1]*rimDark + iridG + glint),
		tdclClamp01(baseLin[2]*rimDark + iridB + glint),
	}
	return lin, alpha
}

func tdclEvalGlassCrack(
	st tdclState,
	baseLin [3]float64,
	px, py, r, radius, intensity float64,
	seed int64,
) ([3]float64, float64) {
	// Crushed frosted-glass impact star at the center.
	nFrost := tdclFBM(px*14.0, py*14.0, 3, seed+163)
	impactR := radius * (0.11 + 0.05*(nFrost-0.5))
	impactCore := tdclSmoothstep(impactR, impactR*0.20, r) * (0.75 + 0.25*nFrost)

	// Crisp spiderweb radial & concentric fracture lines.
	crackCore := 0.0
	crackGlow := 0.0
	for i := range st.segs {
		s := &st.segs[i]
		if px < s.minX || px > s.maxX || py < s.minY || py > s.maxY {
			continue
		}
		d, t := tdclDistToSeg(px, py, s.ax, s.ay, s.bx, s.by)
		w := s.w0 + (s.w1-s.w0)*t
		c := tdclSmoothstep(w+st.pixelSize*0.9, w*0.25, d) * s.bright
		if c > crackCore {
			crackCore = c
		}
		g := tdclSmoothstep(w*2.6+st.pixelSize*1.6, w*0.5, d) * s.bright * 0.35
		if g > crackGlow {
			crackGlow = g
		}
	}

	alpha := tdclClamp01(math.Max(impactCore, math.Max(crackCore, crackGlow))) * intensity

	// Bright icy specular core on crack edges, tinted by baseLin on the refractive glow.
	hot := tdclClamp01(math.Max(crackCore, impactCore*0.85))
	lin := [3]float64{
		tdclClamp01(baseLin[0] + (1.0-baseLin[0])*hot*0.55),
		tdclClamp01(baseLin[1] + (1.0-baseLin[1])*hot*0.55),
		tdclClamp01(baseLin[2] + (1.0-baseLin[2])*hot*0.55),
	}
	return lin, alpha
}

// tdclDistToSeg returns the Euclidean distance from (px, py) to segment AB and the clamped parameter t in [0, 1].
func tdclDistToSeg(px, py, ax, ay, bx, by float64) (float64, float64) {
	vx := bx - ax
	vy := by - ay
	lenSq := vx*vx + vy*vy
	if lenSq < 1e-12 {
		return math.Hypot(px-ax, py-ay), 0
	}
	t := ((px-ax)*vx + (py-ay)*vy) / lenSq
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	cx := ax + t*vx
	cy := ay + t*vy
	return math.Hypot(px-cx, py-cy), t
}

func tdclAngleDiff(a, b float64) float64 {
	d := math.Mod(a-b+math.Pi, 2.0*math.Pi)
	if d < 0 {
		d += 2.0 * math.Pi
	}
	return d - math.Pi
}

func tdclFBM(x, y float64, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 1.0
	norm := 0.0
	freq := 1.0
	for o := range octaves {
		sum += amp * tdclValueNoise2D(x*freq, y*freq, seed+int64(o)*1013)
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tdclValueNoise2D(x, y float64, seed int64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	sy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	v00 := tdclHash2F(ix, iy, seed)
	v10 := tdclHash2F(ix+1, iy, seed)
	v01 := tdclHash2F(ix, iy+1, seed)
	v11 := tdclHash2F(ix+1, iy+1, seed)

	top := v00 + (v10-v00)*sx
	bot := v01 + (v11-v01)*sx
	return top + (bot-top)*sy
}

func tdclHash2F(x, y int, seed int64) float64 {
	h := uint64(0x517cc1b727220a95) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tdclParseHexRGB(s string) ([3]float64, error) {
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

func tdclSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tdclClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tdclSRGBToLinear(c float64) float64 {
	c = tdclClamp01(c)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func tdclLinearToSRGB(c float64) float64 {
	c = tdclClamp01(c)
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1.0/2.4) - 0.055
}

func tdclClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tdclQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tdclClamp01(v) * 255.0))
}
