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

// TexFoliageType names a procedural alpha-cutout foliage card archetype.
type TexFoliageType string

const (
	TexFoliageTypeBranch    TexFoliageType = "branch"
	TexFoliageTypeFern      TexFoliageType = "fern"
	TexFoliageTypeGrassTuft TexFoliageType = "grass-tuft"
	TexFoliageTypePalm      TexFoliageType = "palm"
	TexFoliageTypeIvy       TexFoliageType = "ivy"
)

// TexFoliageSeason names a seasonal or stylized foliage color palette.
type TexFoliageSeason string

const (
	TexFoliageSeasonSummer TexFoliageSeason = "summer"
	TexFoliageSeasonSpring TexFoliageSeason = "spring"
	TexFoliageSeasonAutumn TexFoliageSeason = "autumn"
	TexFoliageSeasonWinter TexFoliageSeason = "winter"
	TexFoliageSeasonAlien  TexFoliageSeason = "alien"
)

const (
	DefaultTexFoliageWidth     = 512
	DefaultTexFoliageHeight    = 512
	MinTexFoliageDim           = 64
	MaxTexFoliageDim           = 4096
	DefaultTexFoliageType      = TexFoliageTypeBranch
	DefaultTexFoliageSeason    = TexFoliageSeasonSummer
	DefaultTexFoliageDensity   = 18
	MinTexFoliageDensity       = 4
	MaxTexFoliageDensity       = 128
	DefaultTexFoliageAlphaMask = false
	DefaultTexFoliageSeed      = int64(1)
)

// ListTexFoliageTypes returns all supported foliage card types in canonical order.
func ListTexFoliageTypes() []string {
	return []string{
		string(TexFoliageTypeBranch),
		string(TexFoliageTypeFern),
		string(TexFoliageTypeGrassTuft),
		string(TexFoliageTypePalm),
		string(TexFoliageTypeIvy),
	}
}

// ParseTexFoliageType validates and normalizes a foliage card type name.
func ParseTexFoliageType(raw string) (TexFoliageType, error) {
	t := TexFoliageType(strings.ToLower(strings.TrimSpace(raw)))
	switch t {
	case TexFoliageTypeBranch,
		TexFoliageTypeFern,
		TexFoliageTypeGrassTuft,
		TexFoliageTypePalm,
		TexFoliageTypeIvy:
		return t, nil
	default:
		return "", fmt.Errorf("unknown seasonal foliage card kind %q (want %s)", raw, strings.Join(ListTexFoliageTypes(), ", "))
	}
}

// ListTexFoliageSeasons returns all supported seasonal palettes in canonical order.
func ListTexFoliageSeasons() []string {
	return []string{
		string(TexFoliageSeasonSummer),
		string(TexFoliageSeasonSpring),
		string(TexFoliageSeasonAutumn),
		string(TexFoliageSeasonWinter),
		string(TexFoliageSeasonAlien),
	}
}

// ParseTexFoliageSeason validates and normalizes a foliage season name.
func ParseTexFoliageSeason(raw string) (TexFoliageSeason, error) {
	s := TexFoliageSeason(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexFoliageSeasonSummer,
		TexFoliageSeasonSpring,
		TexFoliageSeasonAutumn,
		TexFoliageSeasonWinter,
		TexFoliageSeasonAlien:
		return s, nil
	default:
		return "", fmt.Errorf("unknown foliage card season %q (want %s)", raw, strings.Join(ListTexFoliageSeasons(), ", "))
	}
}

// TexFoliageOptions configures GenerateTexFoliage and GenerateTexFoliageFile.
type TexFoliageOptions struct {
	Width     int
	Height    int
	Type      TexFoliageType
	Season    TexFoliageSeason
	Density   int
	AlphaMask bool
	Seed      int64
}

// DefaultTexFoliageOptions returns TexFoliageOptions populated with defaults.
func DefaultTexFoliageOptions() TexFoliageOptions {
	return TexFoliageOptions{
		Width:     DefaultTexFoliageWidth,
		Height:    DefaultTexFoliageHeight,
		Type:      DefaultTexFoliageType,
		Season:    DefaultTexFoliageSeason,
		Density:   DefaultTexFoliageDensity,
		AlphaMask: DefaultTexFoliageAlphaMask,
		Seed:      DefaultTexFoliageSeed,
	}
}

// TexFoliageReport summarizes a generated alpha-cutout foliage card texture.
type TexFoliageReport struct {
	Output         string  `json:"output,omitempty"`
	Width          int     `json:"width"`
	Height         int     `json:"height"`
	Type           string  `json:"type"`
	Season         string  `json:"season"`
	LeavesDrawn    int     `json:"leavesDrawn"`
	OpaqueFraction float64 `json:"opaqueFraction"`
	AlphaMask      bool    `json:"alphaMask"`
}

// GenerateTexFoliage synthesizes a deterministic RGBA alpha-cutout foliage card texture.
func GenerateTexFoliage(opts TexFoliageOptions) (*image.NRGBA, TexFoliageReport, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexFoliageWidth
	}
	if w < MinTexFoliageDim || w > MaxTexFoliageDim {
		return nil, TexFoliageReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexFoliageDim, MaxTexFoliageDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexFoliageHeight
	}
	if h < MinTexFoliageDim || h > MaxTexFoliageDim {
		return nil, TexFoliageReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexFoliageDim, MaxTexFoliageDim, h)
	}

	ftype := opts.Type
	if strings.TrimSpace(string(ftype)) == "" {
		ftype = DefaultTexFoliageType
	}
	ftype, err := ParseTexFoliageType(string(ftype))
	if err != nil {
		return nil, TexFoliageReport{}, fmt.Errorf("media: %w", err)
	}

	season := opts.Season
	if strings.TrimSpace(string(season)) == "" {
		season = DefaultTexFoliageSeason
	}
	season, err = ParseTexFoliageSeason(string(season))
	if err != nil {
		return nil, TexFoliageReport{}, fmt.Errorf("media: %w", err)
	}

	density := opts.Density
	if density == 0 {
		density = DefaultTexFoliageDensity
	}
	if density < MinTexFoliageDensity || density > MaxTexFoliageDensity {
		return nil, TexFoliageReport{}, fmt.Errorf("media: density must be between %d and %d, got %d", MinTexFoliageDensity, MaxTexFoliageDensity, density)
	}

	canvas := tflgNewCanvas(w, h)
	pal := tflgSeasonPalette(season)
	rng := tflgNewRNG(opts.Seed, ftype, season)

	var leavesDrawn int
	switch ftype {
	case TexFoliageTypeBranch:
		leavesDrawn = tflgRenderBranch(canvas, pal, density, &rng)
	case TexFoliageTypeFern:
		leavesDrawn = tflgRenderFern(canvas, pal, density, &rng)
	case TexFoliageTypeGrassTuft:
		leavesDrawn = tflgRenderGrassTuft(canvas, pal, density, &rng)
	case TexFoliageTypePalm:
		leavesDrawn = tflgRenderPalm(canvas, pal, density, &rng)
	case TexFoliageTypeIvy:
		leavesDrawn = tflgRenderIvy(canvas, pal, density, &rng)
	}

	img, opaqueCount := canvas.toNRGBA(opts.AlphaMask)
	report := TexFoliageReport{
		Width:          w,
		Height:         h,
		Type:           string(ftype),
		Season:         string(season),
		LeavesDrawn:    leavesDrawn,
		OpaqueFraction: float64(opaqueCount) / float64(w*h),
		AlphaMask:      opts.AlphaMask,
	}
	return img, report, nil
}

// GenerateTexFoliageFile generates a procedural alpha-cutout foliage card and writes it atomically as PNG.
func GenerateTexFoliageFile(outPath string, opts TexFoliageOptions) (TexFoliageReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexFoliageReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexFoliage(opts)
	if err != nil {
		return TexFoliageReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexFoliageReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexFoliageReport{}, err
	}
	report.Output = outPath
	return report, nil
}

// tflgVec2 is a 2D point or vector in normalized [0, 1] texture coordinates.
type tflgVec2 struct {
	x, y float64
}

func (v tflgVec2) Add(o tflgVec2) tflgVec2 { return tflgVec2{v.x + o.x, v.y + o.y} }

func (v tflgVec2) sub(o tflgVec2) tflgVec2 { return tflgVec2{v.x - o.x, v.y - o.y} }

func (v tflgVec2) mul(s float64) tflgVec2 { return tflgVec2{v.x * s, v.y * s} }

func (v tflgVec2) len() float64 { return math.Hypot(v.x, v.y) }

func tflgLerp2(a, b tflgVec2, t float64) tflgVec2 {
	return tflgVec2{a.x + (b.x-a.x)*t, a.y + (b.y-a.y)*t}
}

func tflgQuadBezier(p0, p1, p2 tflgVec2, t float64) tflgVec2 {
	u := 1.0 - t
	return tflgVec2{
		x: u*u*p0.x + 2.0*u*t*p1.x + t*t*p2.x,
		y: u*u*p0.y + 2.0*u*t*p1.y + t*t*p2.y,
	}
}

func tflgQuadBezierTangent(p0, p1, p2 tflgVec2, t float64) tflgVec2 {
	u := 1.0 - t
	return tflgVec2{
		x: 2.0*u*(p1.x-p0.x) + 2.0*t*(p2.x-p1.x),
		y: 2.0*u*(p1.y-p0.y) + 2.0*t*(p2.y-p1.y),
	}
}

// tflgRGB is a linear-friendly [0, 1] RGB color triplet.
type tflgRGB [3]float64

func tflgLerpRGB(a, b tflgRGB, t float64) tflgRGB {
	t = tflgClamp01(t)
	return tflgRGB{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tflgScaleRGB(c tflgRGB, s float64) tflgRGB {
	return tflgRGB{
		tflgClamp01(c[0] * s),
		tflgClamp01(c[1] * s),
		tflgClamp01(c[2] * s),
	}
}

// tflgPalette holds seasonal foliage and stem colors.
type tflgPalette struct {
	leafDark   tflgRGB
	leafMid    tflgRGB
	leafLight  tflgRGB
	leafAccent tflgRGB
	vein       tflgRGB
	stemDark   tflgRGB
	stemLight  tflgRGB
}

func tflgHex(hex uint32) tflgRGB {
	return tflgRGB{
		float64((hex>>16)&0xff) / 255.0,
		float64((hex>>8)&0xff) / 255.0,
		float64(hex&0xff) / 255.0,
	}
}

func tflgSeasonPalette(season TexFoliageSeason) tflgPalette {
	switch season {
	case TexFoliageSeasonSpring:
		return tflgPalette{
			leafDark:   tflgHex(0x367522),
			leafMid:    tflgHex(0x69B42E),
			leafLight:  tflgHex(0xA6DF48),
			leafAccent: tflgHex(0x88CC35),
			vein:       tflgHex(0xCCF27A),
			stemDark:   tflgHex(0x55472A),
			stemLight:  tflgHex(0x7B6D3A),
		}
	case TexFoliageSeasonAutumn:
		return tflgPalette{
			leafDark:   tflgHex(0x7C2314),
			leafMid:    tflgHex(0xC95616),
			leafLight:  tflgHex(0xEB9E24),
			leafAccent: tflgHex(0xB32826),
			vein:       tflgHex(0xF5C96A),
			stemDark:   tflgHex(0x422B1C),
			stemLight:  tflgHex(0x694631),
		}
	case TexFoliageSeasonWinter:
		return tflgPalette{
			leafDark:   tflgHex(0x28403A),
			leafMid:    tflgHex(0x4C7066),
			leafLight:  tflgHex(0x83A499),
			leafAccent: tflgHex(0xAFC7BF),
			vein:       tflgHex(0xD2E4DE),
			stemDark:   tflgHex(0x3B3736),
			stemLight:  tflgHex(0x635D5A),
		}
	case TexFoliageSeasonAlien:
		return tflgPalette{
			leafDark:   tflgHex(0x2C135E),
			leafMid:    tflgHex(0x961F8F),
			leafLight:  tflgHex(0xEC38AD),
			leafAccent: tflgHex(0x18E0D6),
			vein:       tflgHex(0x75FFF6),
			stemDark:   tflgHex(0x231542),
			stemLight:  tflgHex(0x4F3080),
		}
	default: // TexFoliageSeasonSummer
		return tflgPalette{
			leafDark:   tflgHex(0x1C4B20),
			leafMid:    tflgHex(0x347C30),
			leafLight:  tflgHex(0x66AA3D),
			leafAccent: tflgHex(0x488E28),
			vein:       tflgHex(0x90C960),
			stemDark:   tflgHex(0x483221),
			stemLight:  tflgHex(0x6F4F35),
		}
	}
}

// tflgRNG is a deterministic SplitMix64 generator.
type tflgRNG struct {
	state uint64
}

func tflgNewRNG(seed int64, ftype TexFoliageType, season TexFoliageSeason) tflgRNG {
	s := uint64(seed)*0x9e3779b97f4a7c15 ^ 0x517cc1b727220a95
	for i := 0; i < len(ftype); i++ {
		s = (s ^ uint64(ftype[i])) * 0x100000001b3
	}
	for i := 0; i < len(season); i++ {
		s = (s ^ uint64(season[i])) * 0x100000001b3
	}
	return tflgRNG{state: s}
}

func (r *tflgRNG) NextU64() uint64 {
	r.state += 0x9e3779b97f4a7c15
	z := r.state
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func (r *tflgRNG) Float64() float64 {
	return float64(r.NextU64()>>11) * (1.0 / (1 << 53))
}

func (r *tflgRNG) RangeF(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

// tflgCanvas stores premultiplied RGBA floating-point buffers for crisp compositing.
type tflgCanvas struct {
	w, h int
	aa   float64
	pr   []float64
	pg   []float64
	pb   []float64
	a    []float64
}

func tflgNewCanvas(w, h int) *tflgCanvas {
	n := w * h
	minDim := w
	if h < minDim {
		minDim = h
	}
	return &tflgCanvas{
		w:  w,
		h:  h,
		aa: 1.35 / float64(minDim),
		pr: make([]float64, n),
		pg: make([]float64, n),
		pb: make([]float64, n),
		a:  make([]float64, n),
	}
}

// blend composites a straight-alpha sample over pixel idx using Porter-Duff source-over.
func (c *tflgCanvas) blend(idx int, rgb tflgRGB, alpha float64) {
	if alpha <= 0 {
		return
	}
	if alpha > 1 {
		alpha = 1
	}
	inv := 1.0 - alpha
	c.pr[idx] = rgb[0]*alpha + c.pr[idx]*inv
	c.pg[idx] = rgb[1]*alpha + c.pg[idx]*inv
	c.pb[idx] = rgb[2]*alpha + c.pb[idx]*inv
	c.a[idx] = alpha + c.a[idx]*inv
}

func (c *tflgCanvas) toNRGBA(alphaMask bool) (*image.NRGBA, int) {
	img := image.NewNRGBA(image.Rect(0, 0, c.w, c.h))
	opaqueCount := 0
	for y := range c.h {
		row := y * c.w
		pixRow := y * img.Stride
		for x := range c.w {
			idx := row + x
			a := tflgClamp01(c.a[idx])
			if a >= 0.5 {
				opaqueCount++
			}
			o := pixRow + x*4
			if alphaMask {
				v := tflgQuantizeU8(a)
				img.Pix[o+0] = v
				img.Pix[o+1] = v
				img.Pix[o+2] = v
				img.Pix[o+3] = 255
				continue
			}
			a8 := tflgQuantizeU8(a)
			if a8 == 0 {
				img.Pix[o+0] = 0
				img.Pix[o+1] = 0
				img.Pix[o+2] = 0
				img.Pix[o+3] = 0
				continue
			}
			invA := 1.0 / a
			img.Pix[o+0] = tflgQuantizeU8(c.pr[idx] * invA)
			img.Pix[o+1] = tflgQuantizeU8(c.pg[idx] * invA)
			img.Pix[o+2] = tflgQuantizeU8(c.pb[idx] * invA)
			img.Pix[o+3] = a8
		}
	}
	return img, opaqueCount
}

func (c *tflgCanvas) pixelBounds(minX, minY, maxX, maxY float64) (x0, y0, x1, y1 int) {
	x0 = int(math.Floor(minX * float64(c.w)))
	y0 = int(math.Floor(minY * float64(c.h)))
	x1 = int(math.Ceil(maxX * float64(c.w)))
	y1 = int(math.Ceil(maxY * float64(c.h)))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > c.w {
		x1 = c.w
	}
	if y1 > c.h {
		y1 = c.h
	}
	return x0, y0, x1, y1
}

// tflgDrawTaperedBezier renders a smooth tapered stem or twig along a quadratic Bezier curve.
func tflgDrawTaperedBezier(c *tflgCanvas, p0, p1, p2 tflgVec2, r0, r1 float64, colDark, colLight tflgRGB, steps int) {
	if steps < 4 {
		steps = 4
	}
	prev := p0
	prevR := r0
	for i := 1; i <= steps; i++ {
		t := float64(i) / float64(steps)
		curr := tflgQuadBezier(p0, p1, p2, t)
		currR := r0 + (r1-r0)*t
		tflgDrawCapsule(c, prev, curr, prevR, currR, colDark, colLight)
		prev = curr
		prevR = currR
	}
}

func tflgDrawCapsule(c *tflgCanvas, a, b tflgVec2, ra, rb float64, colDark, colLight tflgRGB) {
	maxR := math.Max(ra, rb) + c.aa*2.0
	minX := math.Min(a.x, b.x) - maxR
	maxX := math.Max(a.x, b.x) + maxR
	minY := math.Min(a.y, b.y) - maxR
	maxY := math.Max(a.y, b.y) + maxR
	x0, y0, x1, y1 := c.pixelBounds(minX, minY, maxX, maxY)

	ab := b.sub(a)
	abLenSq := ab.x*ab.x + ab.y*ab.y
	invW := 1.0 / float64(c.w)
	invH := 1.0 / float64(c.h)

	for py := y0; py < y1; py++ {
		ny := (float64(py) + 0.5) * invH
		row := py * c.w
		for px := x0; px < x1; px++ {
			nx := (float64(px) + 0.5) * invW
			var h float64
			if abLenSq > 1e-12 {
				h = tflgClamp01(((nx-a.x)*ab.x + (ny-a.y)*ab.y) / abLenSq)
			}
			cx := a.x + ab.x*h
			cy := a.y + ab.y*h
			dx := nx - cx
			dy := ny - cy
			dist := math.Hypot(dx, dy)
			r := ra + (rb-ra)*h
			alpha := tflgSmoothstep(r+c.aa, r-c.aa, dist)
			if alpha <= 0 {
				continue
			}
			// Cylindrical highlight across stem width.
			shade := 0.5
			if r > 1e-6 {
				// Light from upper-left.
				dot := (-dx*0.7 - dy*0.7) / r
				shade = tflgClamp01(0.5 + 0.45*dot)
			}
			col := tflgLerpRGB(colDark, colLight, shade)
			c.blend(row+px, col, alpha)
		}
	}
}

// tflgLeafKind selects the silhouette profile and venation pattern of a single leaf.
type tflgLeafKind int

const (
	tflgLeafBroad tflgLeafKind = iota
	tflgLeafFernPinna
	tflgLeafIvyHeart
	tflgLeafPalmPinna
)

type tflgLeafSpec struct {
	origin    tflgVec2
	angle     float64 // direction from base to tip in radians
	length    float64
	width     float64
	bend      float64 // lateral curvature along length
	kind      tflgLeafKind
	baseCol   tflgRGB
	tipCol    tflgRGB
	veinCol   tflgRGB
	shade     float64 // depth multiplier (0.75..1.12)
	serration float64
	seed      int64
}

// tflgDrawLeaf rasterizes an anti-aliased leaf with central midrib and lateral veins.
func tflgDrawLeaf(c *tflgCanvas, s tflgLeafSpec) {
	cosA := math.Cos(s.angle)
	sinA := math.Sin(s.angle)
	// Conservative bounding radius covers length, half-width, bend, and AA pad.
	pad := s.width*0.65 + math.Abs(s.bend)*s.length + c.aa*2.5
	tip := tflgVec2{s.origin.x + cosA*s.length, s.origin.y + sinA*s.length}
	minX := math.Min(s.origin.x, tip.x) - pad
	maxX := math.Max(s.origin.x, tip.x) + pad
	minY := math.Min(s.origin.y, tip.y) - pad
	maxY := math.Max(s.origin.y, tip.y) + pad
	x0, y0, x1, y1 := c.pixelBounds(minX, minY, maxX, maxY)

	invW := 1.0 / float64(c.w)
	invH := 1.0 / float64(c.h)
	invLen := 1.0 / math.Max(s.length, 1e-6)
	halfW := s.width * 0.5
	if halfW < 1e-5 {
		return
	}

	for py := y0; py < y1; py++ {
		ny := (float64(py) + 0.5) * invH
		row := py * c.w
		for px := x0; px < x1; px++ {
			nx := (float64(px) + 0.5) * invW
			dx := nx - s.origin.x
			dy := ny - s.origin.y

			// Transform into leaf-local frame: u along length [0..1], v perpendicular.
			lu := (dx*cosA + dy*sinA) * invLen
			if lu < -0.18 || lu > 1.08 {
				continue
			}
			lv := -dx*sinA + dy*cosA
			// Apply gentle longitudinal arch/bend.
			centerV := s.bend * s.length * lu * lu
			v := lv - centerV
			absV := math.Abs(v)

			var prof float64
			var veinMask float64
			switch s.kind {
			case tflgLeafBroad:
				if lu < 0 || lu > 1 {
					continue
				}
				// Classic ovate broadleaf silhouette: full belly around u=0.38, tapered tip.
				prof = math.Pow(math.Sin(math.Pi*math.Pow(lu, 0.82)), 0.78)
				if s.serration > 0 && lu > 0.12 && lu < 0.94 {
					tooth := 0.5 + 0.5*math.Sin(lu*math.Pi*14.0)
					prof *= 1.0 - s.serration*0.10*(1.0-tooth)
				}
				wAtU := halfW * prof
				dist := absV - wAtU
				alpha := tflgSmoothstep(c.aa, -c.aa, dist)
				// Smoothly clip base and tip.
				alpha *= tflgSmoothstep(-0.02, 0.03, lu) * tflgSmoothstep(1.02, 0.97, lu)
				if alpha <= 0 {
					continue
				}
				veinMask = tflgBroadVeins(lu, absV, wAtU, halfW)
				col := tflgShadeLeaf(s, lu, v, wAtU, veinMask)
				c.blend(row+px, col, alpha)
				continue

			case tflgLeafFernPinna:
				if lu < 0 || lu > 1 {
					continue
				}
				// Scalloped fern leaflet tapering smoothly to apex.
				env := math.Pow(math.Sin(math.Pi*math.Pow(lu, 0.72)), 0.65)
				scallop := 0.84 + 0.16*math.Abs(math.Sin(lu*math.Pi*5.5))
				prof = env * scallop
				wAtU := halfW * prof
				dist := absV - wAtU
				alpha := tflgSmoothstep(c.aa, -c.aa, dist)
				alpha *= tflgSmoothstep(-0.02, 0.04, lu) * tflgSmoothstep(1.02, 0.96, lu)
				if alpha <= 0 {
					continue
				}
				veinMask = tflgSimpleMidrib(lu, absV, halfW*0.14)
				col := tflgShadeLeaf(s, lu, v, wAtU, veinMask)
				c.blend(row+px, col, alpha)
				continue

			case tflgLeafPalmPinna:
				if lu < 0 || lu > 1 {
					continue
				}
				// Long slender tropical palm leaflet with sharp pointed tip.
				prof = math.Pow(math.Sin(math.Pi*math.Pow(lu, 0.68)), 0.55) * (1.0 - 0.15*lu)
				wAtU := halfW * prof
				dist := absV - wAtU
				alpha := tflgSmoothstep(c.aa, -c.aa, dist)
				alpha *= tflgSmoothstep(-0.01, 0.03, lu) * tflgSmoothstep(1.02, 0.97, lu)
				if alpha <= 0 {
					continue
				}
				veinMask = tflgSimpleMidrib(lu, absV, halfW*0.18)
				col := tflgShadeLeaf(s, lu, v, wAtU, veinMask)
				c.blend(row+px, col, alpha)
				continue

			case tflgLeafIvyHeart:
				// Heart-shaped / three-lobed ivy leaf with basal notch.
				nv := v / halfW
				// Shift coordinate so basal cleft is near u=0 and pointed tip is at u=1.
				uShift := lu - 0.14*math.Exp(-nv*nv*4.5)
				if uShift < 0 || uShift > 1 {
					continue
				}
				baseEnv := math.Pow(math.Sin(math.Pi*math.Pow(uShift, 0.75)), 0.70)
				// Subtle side lobes around u=0.36.
				lobe := 1.0 + 0.28*math.Exp(-math.Pow((uShift-0.36)/0.16, 2.0))
				prof = baseEnv * lobe
				wAtU := halfW * prof
				dist := absV - wAtU
				alpha := tflgSmoothstep(c.aa, -c.aa, dist)
				alpha *= tflgSmoothstep(-0.02, 0.05, uShift) * tflgSmoothstep(1.02, 0.96, uShift)
				if alpha <= 0 {
					continue
				}
				veinMask = tflgPalmateVeins(uShift, absV, halfW)
				col := tflgShadeLeaf(s, uShift, v, wAtU, veinMask)
				c.blend(row+px, col, alpha)
				continue
			}
		}
	}
}

func tflgBroadVeins(lu, absV, wAtU, halfW float64) float64 {
	// Central midrib tapering toward tip.
	midW := halfW * (0.085*(1.0-0.75*lu) + 0.018)
	mid := tflgSmoothstep(midW*1.6, midW*0.3, absV) * tflgSmoothstep(0.96, 0.75, lu)

	// Angled lateral veins branching from midrib.
	lat := 0.0
	if wAtU > 1e-5 && lu > 0.08 && lu < 0.90 {
		phase := (lu - absV/(halfW*1.55)) * 7.0
		frac := math.Abs(phase - math.Round(phase))
		latW := 0.085 + 0.04*lu
		lat = tflgSmoothstep(latW, latW*0.25, frac) * 0.55 * tflgSmoothstep(wAtU, wAtU*0.35, absV)
	}
	return tflgClamp01(math.Max(mid, lat))
}

func tflgSimpleMidrib(lu, absV, baseW float64) float64 {
	w := baseW*(1.0-0.7*lu) + 0.0012
	return tflgSmoothstep(w*1.7, w*0.3, absV) * tflgSmoothstep(0.95, 0.7, lu)
}

func tflgPalmateVeins(u, absV, halfW float64) float64 {
	mid := tflgSimpleMidrib(u, absV, halfW*0.09)
	// Two angled side veins radiating from the basal junction.
	d1 := math.Abs(absV - halfW*0.82*u)
	side1 := tflgSmoothstep(halfW*0.075, halfW*0.02, d1) * 0.75 * tflgSmoothstep(0.75, 0.25, u)
	d2 := math.Abs(absV - halfW*1.45*u)
	side2 := tflgSmoothstep(halfW*0.065, halfW*0.015, d2) * 0.55 * tflgSmoothstep(0.55, 0.15, u)
	return tflgClamp01(math.Max(mid, math.Max(side1, side2)))
}

func tflgShadeLeaf(s tflgLeafSpec, lu, v, wAtU, veinMask float64) tflgRGB {
	col := tflgLerpRGB(s.baseCol, s.tipCol, math.Pow(tflgClamp01(lu), 0.85))

	// Subtle fold shading across the midrib: one half slightly sunlit, one half slightly shaded.
	if wAtU > 1e-5 {
		fold := v / wAtU
		if fold > 0 {
			col = tflgScaleRGB(col, 1.0+0.08*tflgClamp01(fold))
		} else {
			col = tflgScaleRGB(col, 1.0-0.08*tflgClamp01(-fold))
		}
	}

	// Organic micro-mottling deterministic per leaf.
	mottle := tflgHash2F(int(math.Floor(lu*9.0)), int(math.Floor((v*12.0)+5.0)), s.seed)
	col = tflgScaleRGB(col, 0.94+0.12*mottle)

	// Blend central midrib and lateral veins.
	if veinMask > 0 {
		col = tflgLerpRGB(col, s.veinCol, veinMask*0.72)
	}

	// Apply depth shading.
	return tflgScaleRGB(col, s.shade)
}

// tflgPickLeafColors samples varied base and tip leaf colors from the seasonal palette.
func tflgPickLeafColors(pal tflgPalette, rng *tflgRNG) (baseCol, tipCol tflgRGB) {
	t := rng.Float64()
	if t < 0.22 {
		baseCol = tflgLerpRGB(pal.leafDark, pal.leafAccent, rng.RangeF(0.25, 0.75))
		tipCol = tflgLerpRGB(pal.leafAccent, pal.leafLight, rng.RangeF(0.25, 0.85))
	} else {
		baseCol = tflgLerpRGB(pal.leafDark, pal.leafMid, rng.RangeF(0.15, 0.85))
		tipCol = tflgLerpRGB(pal.leafMid, pal.leafLight, rng.RangeF(0.25, 0.95))
	}
	return baseCol, tipCol
}

// tflgDensityScale adjusts element size gently so low and high densities both frame cleanly.
func tflgDensityScale(density int) float64 {
	s := math.Sqrt(float64(DefaultTexFoliageDensity) / float64(density))
	if s < 0.55 {
		return 0.55
	}
	if s > 1.45 {
		return 1.45
	}
	return s
}

// tflgRenderBranch draws a woody twig branching into a cluster of veined broadleaf leaves.
func tflgRenderBranch(c *tflgCanvas, pal tflgPalette, density int, rng *tflgRNG) int {
	sway := rng.RangeF(-0.07, 0.07)
	p0 := tflgVec2{0.50 - sway*0.4, 0.94}
	p1 := tflgVec2{0.50 + sway*0.8, 0.52}
	p2 := tflgVec2{0.50 + sway*0.3, 0.14}

	type twigSeg struct {
		a, b, d tflgVec2
		r0, r1  float64
	}
	twigs := []twigSeg{{a: p0, b: p1, d: p2, r0: 0.017, r1: 0.0045}}

	sideCount := 4
	for i := range sideCount {
		t := 0.24 + 0.16*float64(i) + rng.RangeF(-0.03, 0.03)
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		orig := tflgQuadBezier(p0, p1, p2, t)
		tang := tflgQuadBezierTangent(p0, p1, p2, t)
		baseAng := math.Atan2(tang.y, tang.x)
		ang := baseAng + side*rng.RangeF(0.48, 0.78)
		length := rng.RangeF(0.20, 0.30) * (1.0 - 0.25*t)
		mid := tflgVec2{
			orig.x + math.Cos(ang-side*0.12)*length*0.55,
			orig.y + math.Sin(ang-side*0.12)*length*0.55,
		}
		end := tflgVec2{
			orig.x + math.Cos(ang)*length,
			orig.y + math.Sin(ang)*length,
		}
		twigs = append(twigs, twigSeg{a: orig, b: mid, d: end, r0: 0.010 * (1.0 - 0.3*t), r1: 0.0032})
	}

	// Build leaf list anchored along main and side twigs.
	scale := tflgDensityScale(density)
	leaves := make([]tflgLeafSpec, 0, density)
	for i := range density {
		tw := twigs[i%len(twigs)]
		u := rng.RangeF(0.22, 0.98)
		if i%len(twigs) == 0 {
			u = rng.RangeF(0.18, 0.98)
		}
		pt := tflgQuadBezier(tw.a, tw.b, tw.d, u)
		tang := tflgQuadBezierTangent(tw.a, tw.b, tw.d, u)
		baseAng := math.Atan2(tang.y, tang.x)

		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		spread := side * rng.RangeF(0.35, 1.05)
		if u > 0.88 {
			spread *= 0.35
		}
		leafLen := rng.RangeF(0.145, 0.215) * scale * (1.0 - 0.22*u)
		leafW := leafLen * rng.RangeF(0.54, 0.70)
		baseCol, tipCol := tflgPickLeafColors(pal, rng)

		leaves = append(leaves, tflgLeafSpec{
			origin:    pt,
			angle:     baseAng + spread,
			length:    leafLen,
			width:     leafW,
			bend:      rng.RangeF(-0.14, 0.14),
			kind:      tflgLeafBroad,
			baseCol:   baseCol,
			tipCol:    tipCol,
			veinCol:   pal.vein,
			shade:     0.80 + 0.32*(float64(i)/float64(density)),
			serration: 0.8,
			seed:      int64(rng.NextU64()),
		})
	}

	// Back layer of leaves (depth shadowed) -> woody twigs -> front sunlit leaves.
	split := len(leaves) / 2
	for i := 0; i < split; i++ {
		l := leaves[i]
		l.shade *= 0.88
		tflgDrawLeaf(c, l)
	}
	for _, tw := range twigs {
		tflgDrawTaperedBezier(c, tw.a, tw.b, tw.d, tw.r0, tw.r1, pal.stemDark, pal.stemLight, 18)
	}
	for i := split; i < len(leaves); i++ {
		tflgDrawLeaf(c, leaves[i])
	}
	return len(leaves)
}

// tflgRenderFern draws an arched forest fern frond with symmetric paired leaflets.
func tflgRenderFern(c *tflgCanvas, pal tflgPalette, density int, rng *tflgRNG) int {
	arch := rng.RangeF(-0.08, 0.08)
	if math.Abs(arch) < 0.025 {
		arch = 0.045
	}
	p0 := tflgVec2{0.50 - arch*0.5, 0.95}
	p1 := tflgVec2{0.50 - arch*0.2, 0.46}
	p2 := tflgVec2{0.50 + arch*1.1, 0.07}

	// Draw central rachis.
	tflgDrawTaperedBezier(c, p0, p1, p2, 0.011, 0.0025, pal.stemDark, pal.stemLight, 24)

	scale := tflgDensityScale(density)
	drawn := 0
	for i := range density {
		u := 0.10 + 0.84*(float64(i)/float64(density))
		pt := tflgQuadBezier(p0, p1, p2, u)
		tang := tflgQuadBezierTangent(p0, p1, p2, u)
		stemAng := math.Atan2(tang.y, tang.x)

		// Natural fern frond width envelope: broadest near u=0.35, tapering smoothly to apex.
		env := math.Sin(math.Pi*math.Pow(u, 0.72)) * (1.0 - 0.15*u)
		pinnaLen := (0.06 + 0.25*env) * math.Min(1.25, 0.75+0.35*scale)
		pinnaW := math.Max(0.016, (0.042+0.025*env)*scale*0.72)

		for _, side := range []float64{-1.0, 1.0} {
			baseCol, tipCol := tflgPickLeafColors(pal, rng)
			ang := stemAng + side*(1.18-0.38*u+rng.RangeF(-0.05, 0.05))
			tflgDrawLeaf(c, tflgLeafSpec{
				origin:  pt,
				angle:   ang,
				length:  pinnaLen * rng.RangeF(0.94, 1.06),
				width:   pinnaW,
				bend:    -side * (0.10 + 0.08*u),
				kind:    tflgLeafFernPinna,
				baseCol: baseCol,
				tipCol:  tipCol,
				veinCol: pal.vein,
				shade:   0.86 + 0.22*u,
				seed:    int64(rng.NextU64()),
			})
			drawn++
		}
	}

	// Terminal apex leaflet.
	tipTang := tflgQuadBezierTangent(p0, p1, p2, 0.98)
	baseCol, tipCol := tflgPickLeafColors(pal, rng)
	tflgDrawLeaf(c, tflgLeafSpec{
		origin:  tflgQuadBezier(p0, p1, p2, 0.94),
		angle:   math.Atan2(tipTang.y, tipTang.x),
		length:  0.075,
		width:   0.028,
		kind:    tflgLeafFernPinna,
		baseCol: baseCol,
		tipCol:  tipCol,
		veinCol: pal.vein,
		shade:   1.05,
		seed:    int64(rng.NextU64()),
	})
	drawn++
	return drawn
}

// tflgRenderGrassTuft draws a bottom-rooted fan of curved tapered grass blades.
func tflgRenderGrassTuft(c *tflgCanvas, pal tflgPalette, density int, rng *tflgRNG) int {
	scale := tflgDensityScale(density)
	for i := range density {
		frac := 0.5
		if density > 1 {
			frac = float64(i) / float64(density-1)
		}
		// Spread roots along bottom center and fan blades left-to-right.
		fan := (frac - 0.5) * 2.0 // [-1, 1]
		rootX := 0.50 + fan*0.20 + rng.RangeF(-0.025, 0.025)
		rootY := 0.98

		bladeH := rng.RangeF(0.46, 0.84) * (1.0 - 0.14*math.Abs(fan))
		droop := fan*rng.RangeF(0.14, 0.30) + rng.RangeF(-0.06, 0.06)
		p0 := tflgVec2{rootX, rootY}
		p1 := tflgVec2{rootX + droop*0.42, rootY - bladeH*0.58}
		p2 := tflgVec2{rootX + droop, rootY - bladeH}

		baseR := rng.RangeF(0.015, 0.024) * scale
		baseCol, tipCol := tflgPickLeafColors(pal, rng)
		shade := 0.80 + 0.30*rng.Float64()
		tflgDrawGrassBlade(c, p0, p1, p2, baseR, tflgScaleRGB(baseCol, shade), tflgScaleRGB(tipCol, shade), pal.vein)
	}
	return density
}

func tflgDrawGrassBlade(c *tflgCanvas, p0, p1, p2 tflgVec2, baseHalfW float64, baseCol, tipCol, veinCol tflgRGB) {
	pad := baseHalfW + c.aa*2.0
	minX := math.Min(p0.x, math.Min(p1.x, p2.x)) - pad
	maxX := math.Max(p0.x, math.Max(p1.x, p2.x)) + pad
	minY := math.Min(p0.y, math.Min(p1.y, p2.y)) - pad
	maxY := math.Max(p0.y, math.Max(p1.y, p2.y)) + pad
	x0, y0, x1, y1 := c.pixelBounds(minX, minY, maxX, maxY)

	// Pre-sample curve segments for fast, accurate point-to-blade distance.
	const segs = 16
	var pts [segs + 1]tflgVec2
	for i := 0; i <= segs; i++ {
		pts[i] = tflgQuadBezier(p0, p1, p2, float64(i)/float64(segs))
	}

	invW := 1.0 / float64(c.w)
	invH := 1.0 / float64(c.h)

	for py := y0; py < y1; py++ {
		ny := (float64(py) + 0.5) * invH
		row := py * c.w
		for px := x0; px < x1; px++ {
			nx := (float64(px) + 0.5) * invW
			bestDist := 1e9
			bestU := 0.0
			for i := 0; i < segs; i++ {
				a := pts[i]
				b := pts[i+1]
				abx := b.x - a.x
				aby := b.y - a.y
				abLenSq := abx*abx + aby*aby
				var h float64
				if abLenSq > 1e-12 {
					h = tflgClamp01(((nx-a.x)*abx + (ny-a.y)*aby) / abLenSq)
				}
				cx := a.x + abx*h
				cy := a.y + aby*h
				d := math.Hypot(nx-cx, ny-cy)
				if d < bestDist {
					bestDist = d
					bestU = (float64(i) + h) / float64(segs)
				}
			}
			// Taper smoothly to a sharp point at the blade tip.
			halfW := baseHalfW * math.Pow(1.0-bestU, 0.85)
			alpha := tflgSmoothstep(halfW+c.aa, halfW-c.aa, bestDist)
			if alpha <= 0 {
				continue
			}
			// Darken near the root for grounded contact AO.
			rootAO := 0.72 + 0.28*tflgSmoothstep(0.0, 0.28, bestU)
			col := tflgLerpRGB(baseCol, tipCol, math.Pow(bestU, 0.75))
			col = tflgScaleRGB(col, rootAO)

			// Subtle central ridge vein.
			ridgeW := halfW*0.22 + 0.001
			ridge := tflgSmoothstep(ridgeW*1.6, ridgeW*0.3, bestDist) * (1.0 - bestU*0.6)
			col = tflgLerpRGB(col, veinCol, ridge*0.35)
			c.blend(row+px, col, alpha)
		}
	}
}

// tflgRenderPalm draws a radiating tropical palm frond with long drooping pinnae leaflets.
func tflgRenderPalm(c *tflgCanvas, pal tflgPalette, density int, rng *tflgRNG) int {
	sway := rng.RangeF(-0.06, 0.06)
	p0 := tflgVec2{0.50 - sway*0.4, 0.95}
	p1 := tflgVec2{0.50 + sway*0.4, 0.50}
	p2 := tflgVec2{0.50 + sway*0.9, 0.14}

	tflgDrawTaperedBezier(c, p0, p1, p2, 0.015, 0.0035, pal.stemDark, pal.stemLight, 22)

	scale := tflgDensityScale(density)
	drawn := 0
	for i := range density {
		u := 0.16 + 0.80*(float64(i)/float64(density))
		pt := tflgQuadBezier(p0, p1, p2, u)
		tang := tflgQuadBezierTangent(p0, p1, p2, u)
		stemAng := math.Atan2(tang.y, tang.x)

		// Long sweeping leaflets widest in the mid-upper frond.
		env := math.Sin(math.Pi * math.Pow(u, 0.75))
		leafletLen := (0.14 + 0.28*env) * math.Min(1.2, 0.82+0.25*scale)
		leafletW := math.Max(0.014, (0.026+0.014*env)*scale*0.80)

		for _, side := range []float64{-1.0, 1.0} {
			baseCol, tipCol := tflgPickLeafColors(pal, rng)
			// Sweep outward and gently droop toward the edges.
			ang := stemAng + side*(1.28-0.55*u+rng.RangeF(-0.06, 0.06))
			tflgDrawLeaf(c, tflgLeafSpec{
				origin:  pt,
				angle:   ang,
				length:  leafletLen * rng.RangeF(0.92, 1.08),
				width:   leafletW,
				bend:    side * (0.18 + 0.10*(1.0-u)),
				kind:    tflgLeafPalmPinna,
				baseCol: baseCol,
				tipCol:  tipCol,
				veinCol: pal.vein,
				shade:   0.85 + 0.24*u,
				seed:    int64(rng.NextU64()),
			})
			drawn++
		}
	}
	return drawn
}

// tflgRenderIvy draws a trailing vertical vine stem with alternating heart-shaped ivy leaves.
func tflgRenderIvy(c *tflgCanvas, pal tflgPalette, density int, rng *tflgRNG) int {
	amp := rng.RangeF(0.045, 0.085)
	freq := rng.RangeF(1.6, 2.4)
	phase := rng.RangeF(0, math.Pi*2.0)

	vinePos := func(u float64) tflgVec2 {
		x := 0.50 + amp*math.Sin(u*math.Pi*freq+phase)
		y := 0.04 + 0.91*u
		return tflgVec2{x, y}
	}

	// Draw sinuous vertical vine stem in short capsule segments.
	const stemSegs = 28
	prev := vinePos(0)
	for i := 1; i <= stemSegs; i++ {
		u0 := float64(i-1) / float64(stemSegs)
		u1 := float64(i) / float64(stemSegs)
		curr := vinePos(u1)
		r0 := 0.010*(1.0-0.55*u0) + 0.0025
		r1 := 0.010*(1.0-0.55*u1) + 0.0025
		tflgDrawCapsule(c, prev, curr, r0, r1, pal.stemDark, pal.stemLight)
		prev = curr
	}

	scale := tflgDensityScale(density)
	for i := range density {
		u := 0.07 + 0.85*(float64(i)/float64(density)) + rng.RangeF(-0.015, 0.015)
		u = tflgClamp01(u)
		anchor := vinePos(u)

		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}

		// Short petiole reaching out from the vine stem.
		petioleAng := math.Pi*0.5 - side*rng.RangeF(0.75, 1.20)
		petioleLen := rng.RangeF(0.032, 0.055) * (1.0 - 0.25*u)
		leafOrig := tflgVec2{
			anchor.x + math.Cos(petioleAng)*petioleLen,
			anchor.y + math.Sin(petioleAng)*petioleLen,
		}
		tflgDrawCapsule(c, anchor, leafOrig, 0.0042, 0.0030, pal.stemDark, pal.stemLight)

		// Heart-shaped ivy leaf hanging slightly downward.
		leafLen := rng.RangeF(0.11, 0.16) * scale * (1.05 - 0.30*u)
		leafW := leafLen * rng.RangeF(0.88, 1.06)
		leafAng := petioleAng + side*rng.RangeF(-0.18, 0.28)
		baseCol, tipCol := tflgPickLeafColors(pal, rng)

		tflgDrawLeaf(c, tflgLeafSpec{
			origin:  leafOrig,
			angle:   leafAng,
			length:  leafLen,
			width:   leafW,
			bend:    rng.RangeF(-0.08, 0.08),
			kind:    tflgLeafIvyHeart,
			baseCol: baseCol,
			tipCol:  tipCol,
			veinCol: pal.vein,
			shade:   0.86 + 0.24*(1.0-u*0.4),
			seed:    int64(rng.NextU64()),
		})
	}
	return density
}

func tflgHash2F(x, y int, seed int64) float64 {
	h := uint64(0x517cc1b727220a95) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tflgSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tflgClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tflgClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tflgQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tflgClamp01(v) * 255.0))
}
