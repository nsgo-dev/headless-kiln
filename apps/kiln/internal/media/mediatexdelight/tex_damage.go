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

// Supported styles and parameter bounds for TexDamage and TexDamageFile.
const (
	TexDamageStyleBullet   = "bullet"
	TexDamageStyleScorch   = "scorch"
	TexDamageStyleCrack    = "crack"
	TexDamageStyleSlash    = "slash"
	TexDamageStyleSplatter = "splatter"

	DefaultTexDamageSize      = 256
	MinTexDamageSize          = 32
	MaxTexDamageSize          = 2048
	DefaultTexDamageStyle     = TexDamageStyleBullet
	DefaultTexDamageIntensity = 1.0
	MaxTexDamageIntensity     = 2.0
	DefaultTexDamageRadius    = 0.75
	MinTexDamageRadius        = 0.1
	MaxTexDamageRadius        = 0.95
	DefaultTexDamageSeed      = int64(1)
)

// ListTexDamageStyles returns all supported impact decal styles in canonical order.
func ListTexDamageStyles() []string {
	return []string{
		TexDamageStyleBullet,
		TexDamageStyleScorch,
		TexDamageStyleCrack,
		TexDamageStyleSlash,
		TexDamageStyleSplatter,
	}
}

// ParseTexDamageStyle validates and normalizes a damage decal style name.
func ParseTexDamageStyle(raw string) (string, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case TexDamageStyleBullet,
		TexDamageStyleScorch,
		TexDamageStyleCrack,
		TexDamageStyleSlash,
		TexDamageStyleSplatter:
		return s, nil
	default:
		return "", fmt.Errorf("media: unknown damage decal style %q (want %s)", raw, strings.Join(ListTexDamageStyles(), ", "))
	}
}

// TexDamageOptions configures TexDamage and TexDamageFile.
// Zero-value Size, Style, Intensity, or Radius fall back to standard defaults.
type TexDamageOptions struct {
	Size      int
	Style     string
	Intensity float64
	Radius    float64
	Color     string
	Seed      int64
}

// DefaultTexDamageOptions returns TexDamageOptions populated with defaults.
func DefaultTexDamageOptions() TexDamageOptions {
	return TexDamageOptions{
		Size:      DefaultTexDamageSize,
		Style:     DefaultTexDamageStyle,
		Intensity: DefaultTexDamageIntensity,
		Radius:    DefaultTexDamageRadius,
		Seed:      DefaultTexDamageSeed,
	}
}

// TexDamageReport summarizes a generated transparent-background impact decal.
type TexDamageReport struct {
	Output    string  `json:"output,omitempty"`
	Size      int     `json:"size"`
	Style     string  `json:"style"`
	Intensity float64 `json:"intensity"`
	Radius    float64 `json:"radius"`
	Seed      int64   `json:"seed"`
	Coverage  float64 `json:"coverage"`
	PeakAlpha int     `json:"peakAlpha"`
}

// TexDamage synthesizes a deterministic square RGBA transparent-background impact decal
// guaranteed to have alpha == 0 along all four outer image borders.
func TexDamage(opts TexDamageOptions) (*image.NRGBA, TexDamageReport, error) {
	size := opts.Size
	if size == 0 {
		size = DefaultTexDamageSize
	}
	if size < MinTexDamageSize || size > MaxTexDamageSize {
		return nil, TexDamageReport{}, fmt.Errorf("media: size must be in [%d, %d], got %d", MinTexDamageSize, MaxTexDamageSize, size)
	}

	styleRaw := strings.TrimSpace(opts.Style)
	if styleRaw == "" {
		styleRaw = DefaultTexDamageStyle
	}
	style, err := ParseTexDamageStyle(styleRaw)
	if err != nil {
		return nil, TexDamageReport{}, err
	}

	intensity := opts.Intensity
	if intensity == 0 {
		intensity = DefaultTexDamageIntensity
	}
	if math.IsNaN(intensity) || math.IsInf(intensity, 0) || intensity <= 0 || intensity > MaxTexDamageIntensity {
		return nil, TexDamageReport{}, fmt.Errorf("media: intensity must be in (0, %g], got %v", MaxTexDamageIntensity, intensity)
	}

	radius := opts.Radius
	if radius == 0 {
		radius = DefaultTexDamageRadius
	}
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= MinTexDamageRadius || radius > MaxTexDamageRadius {
		return nil, TexDamageReport{}, fmt.Errorf("media: radius must be in (%g, %g], got %v", MinTexDamageRadius, MaxTexDamageRadius, radius)
	}

	var tint [3]float64
	hasTint := false
	if c := strings.TrimSpace(opts.Color); c != "" {
		rgb, err := tdmgParseHexColor(c)
		if err != nil {
			return nil, TexDamageReport{}, diag.Usagef("-color: %v", err)
		}
		tint = rgb
		hasTint = true
	}

	// Keep active geometry comfortably inside the 1-pixel border so edge falloff reaches 0 cleanly.
	pixelSize := 2.0 / float64(size)
	maxAllowedR := 1.0 - pixelSize*1.5
	effR := math.Min(radius, maxAllowedR)
	borderStart := 1.0/float64(size) + 1e-6
	borderEnd := math.Max(0.06, 3.0/float64(size))

	state := tdmgBuildState(style, effR, pixelSize, opts.Seed, tint, hasTint)

	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	invSize := 1.0 / float64(size)

	covered := 0
	peakAlpha := 0

	for y := range size {
		ny := 2.0*((float64(y)+0.5)*invSize) - 1.0
		rowOff := y * img.Stride
		isBorderY := y == 0 || y == size-1
		for x := range size {
			if isBorderY || x == 0 || x == size-1 {
				// Strictly zero alpha on all four outer borders to prevent decal box clipping.
				continue
			}
			nx := 2.0*((float64(x)+0.5)*invSize) - 1.0

			rCol, gCol, bCol, alpha := tdmgEvalPixel(state, nx, ny)
			if alpha <= 0 {
				continue
			}

			// Smooth border fade approaching the outer 1px rim.
			edgeDist := 1.0 - math.Max(math.Abs(nx), math.Abs(ny))
			edgeFade := tdmgSmoothstep(borderStart, borderEnd, edgeDist)
			alpha = tdmgClamp01(alpha * intensity * edgeFade)

			a8 := int(math.Round(alpha * 255.0))
			if a8 <= 0 {
				continue
			}
			if a8 > 255 {
				a8 = 255
			}
			if a8 > 16 {
				covered++
			}
			if a8 > peakAlpha {
				peakAlpha = a8
			}

			off := rowOff + x*4
			img.Pix[off+0] = tdmgFloatToByte(rCol)
			img.Pix[off+1] = tdmgFloatToByte(gCol)
			img.Pix[off+2] = tdmgFloatToByte(bCol)
			img.Pix[off+3] = uint8(a8)
		}
	}

	report := TexDamageReport{
		Size:      size,
		Style:     style,
		Intensity: intensity,
		Radius:    radius,
		Seed:      opts.Seed,
		Coverage:  float64(covered) / float64(size*size),
		PeakAlpha: peakAlpha,
	}
	return img, report, nil
}

// TexDamageFile generates a procedural transparent-background impact decal and writes it as PNG.
func TexDamageFile(outPath string, opts TexDamageOptions) (TexDamageReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexDamageReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := TexDamage(opts)
	if err != nil {
		return TexDamageReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexDamageReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexDamageReport{}, err
	}
	report.Output = outPath
	return report, nil
}

type tdmgSegment struct {
	ax, ay     float64
	bx, by     float64
	w0, w1     float64
	a0, a1     float64
	minX, maxX float64
	minY, maxY float64
}

type tdmgDroplet struct {
	cx, cy     float64
	dirX, dirY float64
	lenR       float64
	rad        float64
	minX, maxX float64
	minY, maxY float64
}

type tdmgSlashGash struct {
	p0x, p0y float64
	p1x, p1y float64
	p2x, p2y float64
	maxHalfW float64
	seedOff  uint64
}

type tdmgState struct {
	style     string
	effR      float64
	pixelSize float64
	seed      uint64
	tint      [3]float64
	hasTint   bool

	// Precomputed procedural primitives.
	cracks   []tdmgSegment
	droplets []tdmgDroplet
	slashes  []tdmgSlashGash
	centerX  float64
	centerY  float64
	rotCos   float64
	rotSin   float64
}

func tdmgBuildState(style string, effR, pixelSize float64, seed int64, tint [3]float64, hasTint bool) *tdmgState {
	rng := tdmgNewRNG(uint64(seed) ^ 0x9e3779b97f4a7c15)
	rot := rng.Float64() * 2.0 * math.Pi
	st := &tdmgState{
		style:     style,
		effR:      effR,
		pixelSize: pixelSize,
		seed:      rng.Next(),
		tint:      tint,
		hasTint:   hasTint,
		rotCos:    math.Cos(rot),
		rotSin:    math.Sin(rot),
	}

	switch style {
	case TexDamageStyleBullet:
		st.centerX = (rng.Float64() - 0.5) * 0.04 * effR
		st.centerY = (rng.Float64() - 0.5) * 0.04 * effR
		st.cracks = tdmgBuildRadialCracks(rng, st.centerX, st.centerY, effR, pixelSize, 8+rng.Intn(5), 0.22*effR, 0.96*effR, false)
	case TexDamageStyleCrack:
		st.centerX = (rng.Float64() - 0.5) * 0.08 * effR
		st.centerY = (rng.Float64() - 0.5) * 0.08 * effR
		st.cracks = tdmgBuildRadialCracks(rng, st.centerX, st.centerY, effR, pixelSize, 7+rng.Intn(4), 0.0, 0.96*effR, true)
	case TexDamageStyleSlash:
		st.slashes = tdmgBuildSlashes(rng, effR, pixelSize)
	case TexDamageStyleSplatter:
		st.centerX = (rng.Float64() - 0.5) * 0.06 * effR
		st.centerY = (rng.Float64() - 0.5) * 0.06 * effR
		st.droplets = tdmgBuildDroplets(rng, st.centerX, st.centerY, effR, pixelSize)
	}

	return st
}

func tdmgBuildRadialCracks(rng *tdmgRNG, cx, cy, effR, pixelSize float64, armCount int, startR, endR float64, withWeb bool) []tdmgSegment {
	segs := make([]tdmgSegment, 0, armCount*8)
	baseAngle := rng.Float64() * 2.0 * math.Pi
	baseW := math.Max(pixelSize*1.25, effR*0.028)
	if !withWeb {
		baseW = math.Max(pixelSize*0.95, effR*0.018)
	}

	ringPts := make([][2]float64, 0, armCount)

	for i := range armCount {
		ang := baseAngle + (float64(i)/float64(armCount))*2.0*math.Pi + (rng.Float64()-0.5)*(1.1/float64(armCount))*math.Pi
		armLen := endR * (0.68 + 0.30*rng.Float64())
		steps := 5 + rng.Intn(3)
		curX := cx + math.Cos(ang)*startR
		curY := cy + math.Sin(ang)*startR
		curAng := ang

		for s := range steps {
			t0 := float64(s) / float64(steps)
			t1 := float64(s+1) / float64(steps)
			segLen := (armLen - startR) / float64(steps)
			curAng += (rng.Float64() - 0.5) * 0.42
			nxtX := curX + math.Cos(curAng)*segLen
			nxtY := curY + math.Sin(curAng)*segLen

			w0 := baseW * (1.0 - 0.78*t0)
			w1 := baseW * (1.0 - 0.78*t1)
			a0 := 1.0 - 0.85*t0*t0
			a1 := 1.0 - 0.85*t1*t1
			segs = append(segs, tdmgMakeSegment(curX, curY, nxtX, nxtY, w0, w1, a0, a1, pixelSize))

			if withWeb && s == 1 {
				ringPts = append(ringPts, [2]float64{nxtX, nxtY})
			}

			// Spawn secondary branch cracks along mid-arm vertices.
			if s >= 1 && s < steps-1 && rng.Float64() < 0.65 {
				side := 1.0
				if rng.Intn(2) == 0 {
					side = -1.0
				}
				bAng := curAng + side*(0.45+0.45*rng.Float64())
				bSteps := 2 + rng.Intn(2)
				bx, by := nxtX, nxtY
				bLen := (armLen - startR) * (0.28 + 0.22*rng.Float64()) / float64(bSteps)
				for bs := range bSteps {
					bt0 := float64(bs) / float64(bSteps)
					bt1 := float64(bs+1) / float64(bSteps)
					bAng += (rng.Float64() - 0.5) * 0.35
					nbx := bx + math.Cos(bAng)*bLen
					nby := by + math.Sin(bAng)*bLen
					bw0 := w1 * 0.75 * (1.0 - 0.75*bt0)
					bw1 := w1 * 0.75 * (1.0 - 0.75*bt1)
					ba0 := a1 * 0.9 * (1.0 - bt0*bt0)
					ba1 := a1 * 0.9 * (1.0 - bt1*bt1)
					segs = append(segs, tdmgMakeSegment(bx, by, nbx, nby, bw0, bw1, ba0, ba1, pixelSize))
					bx, by = nbx, nby
				}
			}

			curX, curY = nxtX, nxtY
		}
	}

	// Add partial concentric spiderweb cross-links for the crack style.
	if withWeb && len(ringPts) >= 3 {
		for i := range len(ringPts) {
			if rng.Float64() > 0.65 {
				continue
			}
			p0 := ringPts[i]
			p1 := ringPts[(i+1)%len(ringPts)]
			segs = append(segs, tdmgMakeSegment(p0[0], p0[1], p1[0], p1[1], baseW*0.55, baseW*0.45, 0.85, 0.80, pixelSize))
		}
	}
	return segs
}

func tdmgMakeSegment(ax, ay, bx, by, w0, w1, a0, a1, pixelSize float64) tdmgSegment {
	pad := math.Max(w0, w1) + pixelSize*2.5
	return tdmgSegment{
		ax: ax, ay: ay, bx: bx, by: by,
		w0: w0, w1: w1, a0: a0, a1: a1,
		minX: math.Min(ax, bx) - pad,
		maxX: math.Max(ax, bx) + pad,
		minY: math.Min(ay, by) - pad,
		maxY: math.Max(ay, by) + pad,
	}
}

func tdmgBuildSlashes(rng *tdmgRNG, effR, pixelSize float64) []tdmgSlashGash {
	// 3 parallel claw/blade gashes oriented along a seeded diagonal axis.
	baseAngle := math.Pi*0.22 + (rng.Float64()-0.5)*0.55
	dirX, dirY := math.Cos(baseAngle), math.Sin(baseAngle)
	perpX, perpY := -dirY, dirX

	spacing := effR * (0.24 + 0.05*rng.Float64())
	gashes := make([]tdmgSlashGash, 3)
	for i := range 3 {
		lane := float64(i - 1) // -1, 0, +1
		lenScale := 0.90
		if i != 1 {
			lenScale = 0.72 + 0.10*rng.Float64()
		}
		halfLen := effR * lenScale
		stagger := (rng.Float64() - 0.5) * 0.14 * effR
		latOff := lane*spacing + (rng.Float64()-0.5)*0.03*effR
		bend := (0.09 + 0.06*rng.Float64()) * effR

		cx := perpX*latOff + dirX*stagger
		cy := perpY*latOff + dirY*stagger

		p0x := cx - dirX*halfLen
		p0y := cy - dirY*halfLen
		p2x := cx + dirX*halfLen
		p2y := cy + dirY*halfLen
		p1x := cx + perpX*bend
		p1y := cy + perpY*bend

		maxHalfW := math.Max(pixelSize*1.8, effR*(0.068+0.015*rng.Float64()))
		if i != 1 {
			maxHalfW *= 0.84
		}

		gashes[i] = tdmgSlashGash{
			p0x: p0x, p0y: p0y,
			p1x: p1x, p1y: p1y,
			p2x: p2x, p2y: p2y,
			maxHalfW: maxHalfW,
			seedOff:  rng.Next(),
		}
	}
	return gashes
}

func tdmgBuildDroplets(rng *tdmgRNG, cx, cy, effR, pixelSize float64) []tdmgDroplet {
	count := 16 + rng.Intn(10)
	drops := make([]tdmgDroplet, 0, count)
	for range count {
		ang := rng.Float64() * 2.0 * math.Pi
		dist := effR * (0.42 + 0.48*math.Pow(rng.Float64(), 0.85))
		rad := math.Max(pixelSize*1.1, effR*(0.025+0.055*(1.0-(dist/effR)*0.65)*rng.Float64()))
		elong := rad * (1.2 + 1.8*rng.Float64())

		dx, dy := math.Cos(ang), math.Sin(ang)
		px := cx + dx*dist
		py := cy + dy*dist
		reach := rad + elong + pixelSize*2.0
		drops = append(drops, tdmgDroplet{
			cx: px, cy: py,
			dirX: dx, dirY: dy,
			lenR: elong,
			rad:  rad,
			minX: px - reach, maxX: px + reach,
			minY: py - reach, maxY: py + reach,
		})
	}
	return drops
}

func tdmgEvalPixel(st *tdmgState, nx, ny float64) (r, g, b, a float64) {
	switch st.style {
	case TexDamageStyleBullet:
		return tdmgEvalBullet(st, nx, ny)
	case TexDamageStyleScorch:
		return tdmgEvalScorch(st, nx, ny)
	case TexDamageStyleCrack:
		return tdmgEvalCrack(st, nx, ny)
	case TexDamageStyleSlash:
		return tdmgEvalSlash(st, nx, ny)
	case TexDamageStyleSplatter:
		return tdmgEvalSplatter(st, nx, ny)
	default:
		return 0, 0, 0, 0
	}
}

func tdmgEvalBullet(st *tdmgState, nx, ny float64) (r, g, b, a float64) {
	dx := nx - st.centerX
	dy := ny - st.centerY
	dist := math.Hypot(dx, dy)
	ang := math.Atan2(dy, dx)

	angWarp := tdmgAngularNoise(ang, 3.0, st.seed^0x11)
	angFine := tdmgAngularNoise(ang, 9.0, st.seed^0x22)
	fbm := tdmgFBM(nx*6.0, ny*6.0, 4, st.seed^0x33)

	craterR := st.effR * (0.24 + 0.05*(angWarp-0.5) + 0.03*(angFine-0.5))
	spallR := st.effR * (0.58 + 0.18*(angWarp-0.5) + 0.10*(fbm-0.5))

	spallTint := [3]float64{0.62, 0.59, 0.55}
	darkTint := [3]float64{0.14, 0.13, 0.12}
	if st.hasTint {
		spallTint = st.tint
		darkTint = [3]float64{st.tint[0] * 0.25, st.tint[1] * 0.25, st.tint[2] * 0.25}
	}

	// 1. Radiating micro-cracks around the crater.
	crackAlpha := 0.0
	for i := range st.cracks {
		seg := &st.cracks[i]
		if nx < seg.minX || nx > seg.maxX || ny < seg.minY || ny > seg.maxY {
			continue
		}
		d, t := tdmgDistToSegment(nx, ny, seg.ax, seg.ay, seg.bx, seg.by)
		w := seg.w0 + (seg.w1-seg.w0)*t
		segA := seg.a0 + (seg.a1-seg.a0)*t
		cov := (1.0 - tdmgSmoothstep(w*0.4, w+st.pixelSize, d)) * segA * 0.85
		if cov > crackAlpha {
			crackAlpha = cov
		}
	}

	// 2. Chipped spall ring around the impact.
	spallMask := 1.0 - tdmgSmoothstep(spallR*0.62, spallR, dist)
	spallTex := tdmgClamp01(0.55 + 0.45*(fbm-0.5)*2.0)
	spallAlpha := spallMask * (0.45 + 0.50*spallTex)

	// Subtle directional bevel highlight on top-left rim of the crater.
	bevel := tdmgClamp01((-dx-dy)/(craterR+1e-6)*0.5 + 0.5)
	rimBand := math.Exp(-math.Pow((dist-craterR*1.08)/(craterR*0.24), 2.0))

	rCol := spallTint[0]*(0.65+0.35*spallTex) + rimBand*bevel*0.18
	gCol := spallTint[1]*(0.65+0.35*spallTex) + rimBand*bevel*0.18
	bCol := spallTint[2]*(0.65+0.35*spallTex) + rimBand*bevel*0.18
	alpha := spallAlpha

	// Blend micro-cracks over the spall ring.
	if crackAlpha > 0 {
		blend := tdmgClamp01(crackAlpha)
		rCol = tdmgLerp(rCol, darkTint[0]*0.6, blend)
		gCol = tdmgLerp(gCol, darkTint[1]*0.6, blend)
		bCol = tdmgLerp(bCol, darkTint[2]*0.6, blend)
		alpha = math.Max(alpha, crackAlpha)
	}

	// 3. Deep dark central bullet crater.
	craterMask := 1.0 - tdmgSmoothstep(craterR-st.pixelSize*1.2, craterR+st.pixelSize*1.2, dist)
	if craterMask > 0 {
		depthShade := tdmgClamp01(dist / (craterR + 1e-6))
		coreR := 0.04 + 0.08*depthShade*bevel
		coreG := 0.04 + 0.08*depthShade*bevel
		coreB := 0.05 + 0.08*depthShade*bevel
		rCol = tdmgLerp(rCol, coreR, craterMask)
		gCol = tdmgLerp(gCol, coreG, craterMask)
		bCol = tdmgLerp(bCol, coreB, craterMask)
		alpha = math.Max(alpha, craterMask*0.98)
	}

	return tdmgClamp01(rCol), tdmgClamp01(gCol), tdmgClamp01(bCol), tdmgClamp01(alpha)
}

func tdmgEvalScorch(st *tdmgState, nx, ny float64) (r, g, b, a float64) {
	// Rotate into seeded frame for varied streak orientation.
	rx := nx*st.rotCos - ny*st.rotSin
	ry := nx*st.rotSin + ny*st.rotCos

	dist := math.Hypot(rx, ry)
	ang := math.Atan2(ry, rx)

	// Radial blast streaks + turbulent soot clouds.
	rayLow := tdmgAngularNoise(ang, 4.0, st.seed^0x101)
	rayHigh := tdmgAngularNoise(ang, 14.0, st.seed^0x202)
	rays := 0.55*rayLow + 0.45*rayHigh
	smoke := tdmgFBM(rx*4.5, ry*4.5, 4, st.seed^0x303)

	normR := dist / (st.effR * (0.72 + 0.42*rays))
	if normR >= 1.25 {
		return 0, 0, 0, 0
	}

	core := math.Exp(-math.Pow(dist/(st.effR*0.34), 2.0))
	outer := math.Pow(tdmgClamp01(1.0-normR), 1.65)
	streakMod := 0.55 + 0.45*rays*smoke
	alpha := tdmgClamp01(core*0.96 + outer*streakMod*0.88)

	// Charred carbon core with warm ashy outer halo (or tinted when -color is set).
	coreCol := [3]float64{0.05, 0.045, 0.04}
	outerCol := [3]float64{0.22, 0.17, 0.13}
	if st.hasTint {
		coreCol = [3]float64{st.tint[0] * 0.25, st.tint[1] * 0.25, st.tint[2] * 0.25}
		outerCol = st.tint
	}

	tCore := tdmgClamp01(core*1.15 - smoke*0.25)
	rCol := tdmgLerp(outerCol[0], coreCol[0], tCore)
	gCol := tdmgLerp(outerCol[1], coreCol[1], tCore)
	bCol := tdmgLerp(outerCol[2], coreCol[2], tCore)

	return tdmgClamp01(rCol), tdmgClamp01(gCol), tdmgClamp01(bCol), alpha
}

func tdmgEvalCrack(st *tdmgState, nx, ny float64) (r, g, b, a float64) {
	bestCore := 0.0
	bestLip := 0.0

	for i := range st.cracks {
		seg := &st.cracks[i]
		if nx < seg.minX || nx > seg.maxX || ny < seg.minY || ny > seg.maxY {
			continue
		}
		d, t := tdmgDistToSegment(nx, ny, seg.ax, seg.ay, seg.bx, seg.by)
		w := seg.w0 + (seg.w1-seg.w0)*t
		segA := seg.a0 + (seg.a1-seg.a0)*t

		core := (1.0 - tdmgSmoothstep(w*0.35, w+st.pixelSize*0.85, d)) * segA
		if core > bestCore {
			bestCore = core
		}
		lip := (1.0 - tdmgSmoothstep(w*0.9, w*2.2+st.pixelSize*1.2, d)) * segA * 0.42
		if lip > bestLip {
			bestLip = lip
		}
	}

	// Small shattered impact epicenter.
	cDist := math.Hypot(nx-st.centerX, ny-st.centerY)
	centerR := math.Max(st.pixelSize*2.0, st.effR*0.075)
	centerCore := 1.0 - tdmgSmoothstep(centerR*0.5, centerR*1.1, cDist)
	if centerCore > bestCore {
		bestCore = centerCore
	}

	alpha := math.Max(bestCore, bestLip)
	if alpha <= 0 {
		return 0, 0, 0, 0
	}

	crackCol := [3]float64{0.07, 0.07, 0.08}
	lipCol := [3]float64{0.72, 0.71, 0.69}
	if st.hasTint {
		crackCol = [3]float64{st.tint[0] * 0.45, st.tint[1] * 0.45, st.tint[2] * 0.45}
		lipCol = [3]float64{
			tdmgClamp01(st.tint[0]*0.85 + 0.15),
			tdmgClamp01(st.tint[1]*0.85 + 0.15),
			tdmgClamp01(st.tint[2]*0.85 + 0.15),
		}
	}

	mix := tdmgClamp01(bestCore / (alpha + 1e-6))
	rCol := tdmgLerp(lipCol[0], crackCol[0], mix)
	gCol := tdmgLerp(lipCol[1], crackCol[1], mix)
	bCol := tdmgLerp(lipCol[2], crackCol[2], mix)
	return tdmgClamp01(rCol), tdmgClamp01(gCol), tdmgClamp01(bCol), tdmgClamp01(alpha)
}

func tdmgEvalSlash(st *tdmgState, nx, ny float64) (r, g, b, a float64) {
	bestCore := 0.0
	bestEdge := 0.0

	for i := range st.slashes {
		gash := &st.slashes[i]
		// Sample quadratic Bezier curve with 10 linear sub-segments for fast exact distance.
		const steps = 10
		minD := 1e9
		bestT := 0.0
		prevX, prevY := gash.p0x, gash.p0y
		for s := 1; s <= steps; s++ {
			t1 := float64(s) / float64(steps)
			omt := 1.0 - t1
			curX := omt*omt*gash.p0x + 2*omt*t1*gash.p1x + t1*t1*gash.p2x
			curY := omt*omt*gash.p0y + 2*omt*t1*gash.p1y + t1*t1*gash.p2y
			d, segT := tdmgDistToSegment(nx, ny, prevX, prevY, curX, curY)
			if d < minD {
				minD = d
				bestT = (float64(s-1) + segT) / float64(steps)
			}
			prevX, prevY = curX, curY
		}

		// Sharp tapered width profile: zero at ends, widest near the middle.
		taper := math.Sin(bestT * math.Pi)
		taper = math.Pow(math.Max(0, taper), 0.72)
		jag := tdmgFBM(nx*14.0+float64(i)*3.1, ny*14.0, 3, gash.seedOff)
		halfW := gash.maxHalfW * taper * (0.72 + 0.45*jag)

		core := 1.0 - tdmgSmoothstep(halfW*0.45, halfW+st.pixelSize*0.9, minD)
		edge := (1.0 - tdmgSmoothstep(halfW*0.85, halfW*1.65+st.pixelSize*1.2, minD)) * 0.55 * taper
		if core > bestCore {
			bestCore = core
		}
		if edge > bestEdge {
			bestEdge = edge
		}
	}

	alpha := math.Max(bestCore, bestEdge)
	if alpha <= 0 {
		return 0, 0, 0, 0
	}

	innerCol := [3]float64{0.08, 0.06, 0.07}
	lipCol := [3]float64{0.48, 0.42, 0.40}
	if st.hasTint {
		innerCol = [3]float64{st.tint[0] * 0.35, st.tint[1] * 0.35, st.tint[2] * 0.35}
		lipCol = st.tint
	}

	mix := tdmgClamp01(bestCore / (alpha + 1e-6))
	rCol := tdmgLerp(lipCol[0], innerCol[0], mix)
	gCol := tdmgLerp(lipCol[1], innerCol[1], mix)
	bCol := tdmgLerp(lipCol[2], innerCol[2], mix)
	return tdmgClamp01(rCol), tdmgClamp01(gCol), tdmgClamp01(bCol), tdmgClamp01(alpha)
}

func tdmgEvalSplatter(st *tdmgState, nx, ny float64) (r, g, b, a float64) {
	dx := nx - st.centerX
	dy := ny - st.centerY
	dist := math.Hypot(dx, dy)
	ang := math.Atan2(dy, dx)

	// Organic central splash blob with radial fingers.
	lobeLow := tdmgAngularNoise(ang, 3.0, st.seed^0x501)
	lobeMid := tdmgAngularNoise(ang, 7.0, st.seed^0x502)
	fbm := tdmgFBM(nx*5.5, ny*5.5, 3, st.seed^0x503)

	blobR := st.effR * (0.38 + 0.22*(lobeLow-0.5) + 0.16*(lobeMid-0.5) + 0.12*(fbm-0.5))
	sdf := dist - blobR

	// Satellite teardrop droplets flung radially outward.
	for i := range st.droplets {
		dr := &st.droplets[i]
		if nx < dr.minX || nx > dr.maxX || ny < dr.minY || ny > dr.maxY {
			continue
		}
		vx := nx - dr.cx
		vy := ny - dr.cy
		along := vx*dr.dirX + vy*dr.dirY
		perp := -vx*dr.dirY + vy*dr.dirX

		// Teardrop profile: tapered tail pointing back toward the impact center.
		dDrop := 0.0
		if along >= 0 {
			dDrop = math.Hypot(along*0.85, perp) - dr.rad
		} else {
			tailT := tdmgClamp01(-along / (dr.lenR + 1e-6))
			localR := dr.rad * (1.0 - 0.78*tailT)
			if -along <= dr.lenR {
				dDrop = math.Abs(perp) - localR
			} else {
				dDrop = math.Hypot(-along-dr.lenR, perp) - dr.rad*0.22
			}
		}
		if dDrop < sdf {
			sdf = dDrop
		}
	}

	alpha := 1.0 - tdmgSmoothstep(-st.pixelSize*0.6, st.pixelSize*1.1, sdf)
	if alpha <= 0 {
		return 0, 0, 0, 0
	}

	baseCol := [3]float64{0.58, 0.10, 0.12}
	if st.hasTint {
		baseCol = st.tint
	}

	// Subtle glossy/wet thickness shading: darker near edges, slight highlight toward center-top.
	thickness := tdmgClamp01(-sdf / (st.effR*0.18 + 1e-6))
	gloss := tdmgClamp01((-dx-dy)/(st.effR+1e-6)*0.5+0.5) * thickness * 0.22
	shade := 0.72 + 0.28*thickness

	rCol := baseCol[0]*shade + gloss
	gCol := baseCol[1]*shade + gloss
	bCol := baseCol[2]*shade + gloss

	return tdmgClamp01(rCol), tdmgClamp01(gCol), tdmgClamp01(bCol), tdmgClamp01(alpha * 0.95)
}

func tdmgParseHexColor(raw string) ([3]float64, error) {
	s := strings.TrimSpace(raw)
	if len(s) != 7 || s[0] != '#' {
		return [3]float64{}, fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return [3]float64{}, fmt.Errorf("invalid #RRGGBB hex color %q", raw)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return [3]float64{r, g, b}, nil
}

// tdmgRNG is a deterministic splitmix64 pseudo-random generator.
type tdmgRNG struct {
	state uint64
}

func tdmgNewRNG(seed uint64) *tdmgRNG {
	return &tdmgRNG{state: seed}
}

func (r *tdmgRNG) Next() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *tdmgRNG) Float64() float64 {
	return float64(r.Next()>>11) * (1.0 / (1 << 53))
}

func (r *tdmgRNG) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	return int(r.Next() % uint64(n))
}

func tdmgHash2D(ix, iy int, seed uint64) float64 {
	h := uint64(ix)*0x9e3779b97f4a7c15 ^ uint64(iy)*0xbf58476d1ce4e5b9 ^ seed
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tdmgValueNoise(x, y float64, seed uint64) float64 {
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)
	ux := fx * fx * (3.0 - 2.0*fx)
	uy := fy * fy * (3.0 - 2.0*fy)

	n00 := tdmgHash2D(ix, iy, seed)
	n10 := tdmgHash2D(ix+1, iy, seed)
	n01 := tdmgHash2D(ix, iy+1, seed)
	n11 := tdmgHash2D(ix+1, iy+1, seed)

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

func tdmgFBM(x, y float64, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	freq := 1.0
	for i := range octaves {
		sum += amp * tdmgValueNoise(x*freq, y*freq, seed+uint64(i)*0x517cc1b727220a95)
		norm += amp
		amp *= 0.5
		freq *= 2.03
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tdmgAngularNoise(angle, freq float64, seed uint64) float64 {
	return tdmgValueNoise(math.Cos(angle)*freq+17.3, math.Sin(angle)*freq+31.7, seed)
}

func tdmgDistToSegment(px, py, ax, ay, bx, by float64) (float64, float64) {
	abx := bx - ax
	aby := by - ay
	abLenSq := abx*abx + aby*aby
	if abLenSq <= 1e-12 {
		return math.Hypot(px-ax, py-ay), 0
	}
	t := ((px-ax)*abx + (py-ay)*aby) / abLenSq
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	cx := ax + abx*t
	cy := ay + aby*t
	return math.Hypot(px-cx, py-cy), t
}

func tdmgSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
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

func tdmgLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tdmgClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tdmgFloatToByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	return uint8(math.Round(v * 255.0))
}
