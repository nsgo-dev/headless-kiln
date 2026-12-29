package mediatexfoam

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

// TexDotsPattern names a procedural seamless dot, ring, stud, or scatter pattern.
type TexDotsPattern string

const (
	TexDotsHexDots  TexDotsPattern = "hex-dots"
	TexDotsGridDots TexDotsPattern = "grid-dots"
	TexDotsRings    TexDotsPattern = "rings"
	TexDotsStuds    TexDotsPattern = "studs"
	TexDotsScatter  TexDotsPattern = "scatter"
)

const (
	DefaultTexDotsWidth    = 512
	DefaultTexDotsHeight   = 512
	MinTexDotsDim          = 16
	MaxTexDotsDim          = 4096
	DefaultTexDotsPattern  = TexDotsHexDots
	DefaultTexDotsCols     = 12
	DefaultTexDotsRows     = 12
	MinTexDotsGrid         = 2
	MaxTexDotsGrid         = 128
	DefaultTexDotsRadius   = 0.32
	MinTexDotsRadius       = 0.05
	MaxTexDotsRadius       = 0.48
	DefaultTexDotsSoftness = 0.04
	MinTexDotsSoftness     = 0.0
	MaxTexDotsSoftness     = 0.5
	DefaultTexDotsDotColor = "#F8FAFC"
	DefaultTexDotsBgColor  = "#1E293B"
	DefaultTexDotsSeed     = int64(1)
)

// ListTexDotsPatterns returns all supported texdots patterns in canonical order.
func ListTexDotsPatterns() []string {
	return []string{
		string(TexDotsHexDots),
		string(TexDotsGridDots),
		string(TexDotsRings),
		string(TexDotsStuds),
		string(TexDotsScatter),
	}
}

// ParseTexDotsPattern validates and normalizes a texdots pattern name.
func ParseTexDotsPattern(raw string) (TexDotsPattern, error) {
	p := TexDotsPattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexDotsHexDots, TexDotsGridDots, TexDotsRings, TexDotsStuds, TexDotsScatter:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex dots pattern %q (want %s)", raw, strings.Join(ListTexDotsPatterns(), ", "))
	}
}

// TexDotsOptions configures GenerateTexDots and GenerateTexDotsFile.
// Zero-value fields use defaults; set SoftnessSet to explicitly pass Softness=0.
type TexDotsOptions struct {
	Width       int
	Height      int
	Pattern     TexDotsPattern
	Cols        int
	Rows        int
	Radius      float64
	Softness    float64
	SoftnessSet bool
	DotColor    string
	BgColor     string
	Transparent bool
	HeightMap   bool
	Seed        int64
}

// DefaultTexDotsOptions returns TexDotsOptions populated with defaults.
func DefaultTexDotsOptions() TexDotsOptions {
	return TexDotsOptions{
		Width:       DefaultTexDotsWidth,
		Height:      DefaultTexDotsHeight,
		Pattern:     DefaultTexDotsPattern,
		Cols:        DefaultTexDotsCols,
		Rows:        DefaultTexDotsRows,
		Radius:      DefaultTexDotsRadius,
		Softness:    DefaultTexDotsSoftness,
		SoftnessSet: true,
		DotColor:    DefaultTexDotsDotColor,
		BgColor:     DefaultTexDotsBgColor,
		Transparent: false,
		HeightMap:   false,
		Seed:        DefaultTexDotsSeed,
	}
}

// TexDotsReport summarizes a generated procedural dots, rings, or studs texture.
type TexDotsReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Pattern          string  `json:"pattern"`
	Cols             int     `json:"cols"`
	Rows             int     `json:"rows"`
	DotCoverage      float64 `json:"dotCoverage"`
	HeightMap        bool    `json:"heightMap"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tdotRGBA struct {
	r, g, b, a float64
}

type tdotParams struct {
	width       int
	height      int
	pattern     TexDotsPattern
	cols        int
	rows        int
	radius      float64
	softness    float64
	dotColor    tdotRGBA
	bgColor     tdotRGBA
	transparent bool
	heightMap   bool
	seed        int64
}

type tdotSample struct {
	cov    float64 // dot/ring coverage in [0, 1]
	height float64 // dome/ridge height in [0, 1]
	shadow float64 // drop shadow factor in [0, 1] (used by studs)
	nx     float64 // surface normal X for domed studs
	ny     float64 // surface normal Y for domed studs
	nz     float64 // surface normal Z for domed studs
}

// GenerateTexDots synthesizes a seamless tileable procedural dot, perforation,
// raised grip stud, concentric ring, or scattered speckle texture.
func GenerateTexDots(opts TexDotsOptions) (*image.NRGBA, TexDotsReport, error) {
	p, err := tdotResolveParams(opts)
	if err != nil {
		return nil, TexDotsReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	wf := float64(p.width)
	hf := float64(p.height)
	cellW := wf / float64(p.cols)
	cellH := hf / float64(p.rows)
	pitch := math.Min(cellW, cellH)
	pxAA := 0.75 / pitch

	// Top-left key light and half-vector for 3D stud shading.
	const (
		lx = -0.45
		ly = -0.55
		lz = 0.7035623639735145 // normalized with (-0.45, -0.55, 0.70356)
	)
	hx := lx
	hy := ly
	hz := lz + 1.0
	hLen := math.Sqrt(hx*hx + hy*hy + hz*hz)
	hx /= hLen
	hy /= hLen
	hz /= hLen

	covSum := 0.0

	for y := range p.height {
		py := float64(y) + 0.5
		rowOff := y * img.Stride
		for x := range p.width {
			px := float64(x) + 0.5
			s := tdotEvalPixel(p, px, py, wf, hf, cellW, cellH, pitch, pxAA)
			covSum += s.cov

			o := rowOff + x*4
			if p.heightMap {
				v := tdotQuantizeU8(s.height)
				img.Pix[o+0] = v
				img.Pix[o+1] = v
				img.Pix[o+2] = v
				img.Pix[o+3] = 255
				continue
			}

			col := p.bgColor
			if p.pattern == TexDotsStuds && s.shadow > 0 && !p.transparent {
				// Subtle dark contact shadow under the bottom-right rim of each stud.
				sh := 1.0 - 0.38*s.shadow
				col.r *= sh
				col.g *= sh
				col.b *= sh
			}

			if s.cov > 0 {
				fg := p.dotColor
				if p.pattern == TexDotsStuds {
					ndotl := s.nx*lx + s.ny*ly + s.nz*lz
					if ndotl < 0 {
						ndotl = 0
					}
					ndoth := s.nx*hx + s.ny*hy + s.nz*hz
					if ndoth < 0 {
						ndoth = 0
					}
					spec := math.Pow(ndoth, 24.0) * 0.35
					shade := 0.42 + 0.68*ndotl
					fg.r = tdotClamp01(fg.r*shade + spec)
					fg.g = tdotClamp01(fg.g*shade + spec)
					fg.b = tdotClamp01(fg.b*shade + spec)
				}
				fg.a *= s.cov
				col = tdotBlendOver(col, fg)
			}

			img.Pix[o+0] = tdotQuantizeU8(col.r)
			img.Pix[o+1] = tdotQuantizeU8(col.g)
			img.Pix[o+2] = tdotQuantizeU8(col.b)
			img.Pix[o+3] = tdotQuantizeU8(col.a)
		}
	}

	hDiff, vDiff := tdotSeamMAE(img, p.transparent && !p.heightMap)
	report := TexDotsReport{
		Width:            p.width,
		Height:           p.height,
		Pattern:          string(p.pattern),
		Cols:             p.cols,
		Rows:             p.rows,
		DotCoverage:      tdotRound6(covSum / float64(p.width*p.height)),
		HeightMap:        p.heightMap,
		SeamlessEdgeDiff: tdotRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexDotsFile generates a seamless dot/stud/ring texture and writes it atomically as PNG.
func GenerateTexDotsFile(outPath string, opts TexDotsOptions) (TexDotsReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexDotsReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexDots(opts)
	if err != nil {
		return TexDotsReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexDotsReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexDotsReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tdotResolveParams(opts TexDotsOptions) (tdotParams, error) {
	pattern := opts.Pattern
	if strings.TrimSpace(string(pattern)) == "" {
		pattern = DefaultTexDotsPattern
	}
	pattern, err := ParseTexDotsPattern(string(pattern))
	if err != nil {
		return tdotParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexDotsWidth
	}
	if w < MinTexDotsDim || w > MaxTexDotsDim {
		return tdotParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexDotsDim, MaxTexDotsDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexDotsHeight
	}
	if h < MinTexDotsDim || h > MaxTexDotsDim {
		return tdotParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexDotsDim, MaxTexDotsDim, h)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexDotsCols
	}
	if cols < MinTexDotsGrid || cols > MaxTexDotsGrid {
		return tdotParams{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexDotsGrid, MaxTexDotsGrid, cols)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexDotsRows
	}
	if rows < MinTexDotsGrid || rows > MaxTexDotsGrid {
		return tdotParams{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexDotsGrid, MaxTexDotsGrid, rows)
	}
	// Staggered hexagonal layouts require an even row count so row 0 and row N share stagger parity across the vertical seam.
	if (pattern == TexDotsHexDots || pattern == TexDotsStuds) && rows%2 != 0 {
		rows++
	}

	radius := opts.Radius
	if radius == 0 {
		radius = DefaultTexDotsRadius
	}
	if math.IsNaN(radius) || math.IsInf(radius, 0) || radius < MinTexDotsRadius || radius > MaxTexDotsRadius {
		return tdotParams{}, fmt.Errorf("media: radius must be between %g and %g, got %v", MinTexDotsRadius, MaxTexDotsRadius, radius)
	}

	softness := opts.Softness
	if !opts.SoftnessSet && softness == 0 {
		softness = DefaultTexDotsSoftness
	}
	if math.IsNaN(softness) || math.IsInf(softness, 0) || softness < MinTexDotsSoftness || softness > MaxTexDotsSoftness {
		return tdotParams{}, fmt.Errorf("media: softness must be between %g and %g, got %v", MinTexDotsSoftness, MaxTexDotsSoftness, softness)
	}

	dotStr := strings.TrimSpace(opts.DotColor)
	if dotStr == "" {
		dotStr = DefaultTexDotsDotColor
	}
	dotColor, err := tdotParseHex(dotStr)
	if err != nil {
		return tdotParams{}, diag.Usagef("-dot-color: %v", err)
	}

	var bgColor tdotRGBA
	if opts.Transparent {
		bgColor = tdotRGBA{0, 0, 0, 0}
	} else {
		bgStr := strings.TrimSpace(opts.BgColor)
		if bgStr == "" {
			bgStr = DefaultTexDotsBgColor
		}
		bgColor, err = tdotParseHex(bgStr)
		if err != nil {
			return tdotParams{}, diag.Usagef("-bg-color: %v", err)
		}
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexDotsSeed
	}

	return tdotParams{
		width:       w,
		height:      h,
		pattern:     pattern,
		cols:        cols,
		rows:        rows,
		radius:      radius,
		softness:    softness,
		dotColor:    dotColor,
		bgColor:     bgColor,
		transparent: opts.Transparent,
		heightMap:   opts.HeightMap,
		seed:        seed,
	}, nil
}

func tdotEvalPixel(p tdotParams, px, py, wf, hf, cellW, cellH, pitch, pxAA float64) tdotSample {
	baseCol := int(math.Floor(px / cellW))
	baseRow := int(math.Floor(py / cellH))

	var best tdotSample
	best.nz = 1.0

	for dr := -1; dr <= 1; dr++ {
		r := tdotMod(baseRow+dr, p.rows)
		for dc := -1; dc <= 1; dc++ {
			c := tdotMod(baseCol+dc, p.cols)

			cx, cy, rEff := tdotCellDot(p, c, r, cellW, cellH)
			dx := tdotWrapDelta(px-cx, wf)
			dy := tdotWrapDelta(py-cy, hf)
			dist := math.Hypot(dx, dy) / pitch

			switch p.pattern {
			case TexDotsRings:
				s := tdotEvalRing(dist, rEff, p.softness, pxAA)
				if s.cov > best.cov {
					best.cov = s.cov
				}
				if s.height > best.height {
					best.height = s.height
				}

			case TexDotsStuds:
				s := tdotEvalStud(dx, dy, dist, rEff, pitch, p.softness, pxAA)
				if s.shadow > best.shadow {
					best.shadow = s.shadow
				}
				if s.cov > best.cov || (s.cov > 0 && s.height > best.height) {
					best.cov = math.Max(best.cov, s.cov)
					if s.height >= best.height {
						best.height = s.height
						best.nx = s.nx
						best.ny = s.ny
						best.nz = s.nz
					}
				}

			default: // TexDotsHexDots, TexDotsGridDots, TexDotsScatter
				s := tdotEvalDisc(dist, rEff, p.softness, pxAA)
				if s.cov > best.cov {
					best.cov = s.cov
				}
				if s.height > best.height {
					best.height = s.height
				}
			}
		}
	}

	return best
}

func tdotCellDot(p tdotParams, c, r int, cellW, cellH float64) (cx, cy, rEff float64) {
	switch p.pattern {
	case TexDotsHexDots, TexDotsStuds:
		stagger := 0.5 * float64(r&1)
		cx = (float64(c) + 0.5 + stagger) * cellW
		if cx >= float64(p.width) {
			cx -= float64(p.width)
		}
		cy = (float64(r) + 0.5) * cellH
		// Subtle deterministic size variation keyed by wrapped cell coordinates and seed.
		sizeVar := 1.0 + (tdotHash01(c, r, p.seed^0x51a7)-0.5)*0.05
		rEff = p.radius * sizeVar

	case TexDotsScatter:
		// Stratified Poisson-like jitter inside [0.16, 0.84] of each cell for even organic spacing.
		jx := 0.16 + 0.68*tdotHash01(c, r, p.seed^0x1337)
		jy := 0.16 + 0.68*tdotHash01(c, r, p.seed^0x7331)
		cx = (float64(c) + jx) * cellW
		cy = (float64(r) + jy) * cellH
		sizeVar := 0.62 + 0.56*tdotHash01(c, r, p.seed^0x9e37)
		rEff = p.radius * sizeVar

	default: // TexDotsGridDots, TexDotsRings
		cx = (float64(c) + 0.5) * cellW
		cy = (float64(r) + 0.5) * cellH
		sizeVar := 1.0 + (tdotHash01(c, r, p.seed^0x2b99)-0.5)*0.05
		rEff = p.radius * sizeVar
	}
	return cx, cy, rEff
}

func tdotEvalDisc(dist, rEff, softness, pxAA float64) tdotSample {
	edge := math.Max(softness*rEff, pxAA)
	cov := 1.0 - tdotSmoothstep(rEff-edge, rEff+edge, dist)
	if cov <= 0 {
		return tdotSample{nz: 1.0}
	}
	// Slightly domed raised profile for heightmaps.
	t := tdotClamp01(dist / math.Max(rEff, 1e-6))
	crown := 0.72 + 0.28*math.Sqrt(math.Max(0.0, 1.0-t*t))
	return tdotSample{
		cov:    cov,
		height: tdotClamp01(cov * crown),
		nz:     1.0,
	}
}

func tdotEvalRing(dist, rEff, softness, pxAA float64) tdotSample {
	edge := math.Max(softness*rEff, pxAA)

	// Outer concentric ring centered at 0.82*rEff with half-width 0.18*rEff.
	ringCenter := rEff * 0.82
	ringHalf := math.Max(rEff*0.18, pxAA*1.2)
	dRing := math.Abs(dist - ringCenter)
	ringCov := 1.0 - tdotSmoothstep(ringHalf-edge, ringHalf+edge, dRing)

	// Inner bullseye dot at 0.30*rEff.
	bullR := math.Max(rEff*0.30, pxAA*1.1)
	bullCov := 1.0 - tdotSmoothstep(bullR-edge, bullR+edge, dist)

	cov := math.Max(ringCov, bullCov)
	if cov <= 0 {
		return tdotSample{nz: 1.0}
	}

	ringH := 0.0
	if ringCov > 0 {
		rt := tdotClamp01(dRing / math.Max(ringHalf, 1e-6))
		ringH = ringCov * (0.65 + 0.35*math.Sqrt(math.Max(0.0, 1.0-rt*rt)))
	}
	bullH := 0.0
	if bullCov > 0 {
		bt := tdotClamp01(dist / math.Max(bullR, 1e-6))
		bullH = bullCov * (0.65 + 0.35*math.Sqrt(math.Max(0.0, 1.0-bt*bt)))
	}

	return tdotSample{
		cov:    cov,
		height: tdotClamp01(math.Max(ringH, bullH)),
		nz:     1.0,
	}
}

func tdotEvalStud(dx, dy, dist, rEff, pitch, softness, pxAA float64) tdotSample {
	edge := math.Max(softness*rEff, pxAA)
	cov := 1.0 - tdotSmoothstep(rEff-edge, rEff+edge, dist)

	// Contact drop shadow slightly offset toward bottom-right (+x, +y).
	shOff := rEff * 0.16 * pitch
	shDist := math.Hypot(dx-shOff, dy-shOff) / pitch
	shRad := rEff * 1.06
	shEdge := math.Max(rEff*0.18, pxAA*1.5)
	shadow := (1.0 - tdotSmoothstep(shRad-shEdge, shRad+shEdge, shDist)) * (1.0 - cov)

	if cov <= 0 {
		return tdotSample{
			shadow: shadow,
			nz:     1.0,
		}
	}

	// Smooth spherical dome normal and height.
	denom := math.Max(rEff*pitch, 1e-6)
	nx := dx / denom
	ny := dy / denom
	r2 := nx*nx + ny*ny
	if r2 > 0.9999 {
		scale := math.Sqrt(0.9999 / r2)
		nx *= scale
		ny *= scale
		r2 = 0.9999
	}
	nz := math.Sqrt(1.0 - r2)
	domeH := math.Pow(nz, 0.75)

	return tdotSample{
		cov:    cov,
		height: tdotClamp01(cov * domeH),
		shadow: shadow,
		nx:     nx,
		ny:     ny,
		nz:     nz,
	}
}

func tdotWrapDelta(d, period float64) float64 {
	half := 0.5 * period
	if d > half {
		d -= period
	} else if d < -half {
		d += period
	}
	return d
}

// tdotHash01 returns a deterministic value in [0, 1) from cell coordinates and seed.
func tdotHash01(x, y int, seed int64) float64 {
	u := uint64(int64(x))*0x9e3779b97f4a7c15 ^
		uint64(int64(y))*0xbf58476d1ce4e5b9 ^
		uint64(seed)*0x94d049bb133111eb
	u ^= u >> 30
	u *= 0xbf58476d1ce4e5b9
	u ^= u >> 27
	u *= 0x94d049bb133111eb
	u ^= u >> 31
	return float64(u>>11) * (1.0 / (1 << 53))
}

func tdotSeamMAE(img *image.NRGBA, includeAlpha bool) (horizMAE, vertMAE float64) {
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

// tdotBlendOver composites straight-alpha src over straight-alpha dst (Porter-Duff source-over).
func tdotBlendOver(dst, src tdotRGBA) tdotRGBA {
	sa := tdotClamp01(src.a)
	if sa <= 0 {
		return dst
	}
	da := tdotClamp01(dst.a)
	outA := sa + da*(1.0-sa)
	if outA <= 1e-9 {
		return tdotRGBA{0, 0, 0, 0}
	}
	invA := 1.0 / outA
	return tdotRGBA{
		r: tdotClamp01((src.r*sa + dst.r*da*(1.0-sa)) * invA),
		g: tdotClamp01((src.g*sa + dst.g*da*(1.0-sa)) * invA),
		b: tdotClamp01((src.b*sa + dst.b*da*(1.0-sa)) * invA),
		a: tdotClamp01(outA),
	}
}

// tdotParseHex parses #RGB, #RGBA, #RRGGBB, or #RRGGBBAA (with or without leading #).
func tdotParseHex(s string) (tdotRGBA, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(raw) {
	case 3:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2], 'F', 'F'})
	case 4:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2], raw[3], raw[3]})
	case 6:
		raw += "FF"
	case 8:
	default:
		return tdotRGBA{}, fmt.Errorf("invalid hex color %q (want #RRGGBB or #RRGGBBAA)", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tdotRGBA{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tdotRGBA{
		r: float64((v>>24)&0xff) / 255.0,
		g: float64((v>>16)&0xff) / 255.0,
		b: float64((v>>8)&0xff) / 255.0,
		a: float64(v&0xff) / 255.0,
	}, nil
}

func tdotMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tdotSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tdotClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tdotClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tdotQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tdotClamp01(v) * 255.0))
}

func tdotRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
