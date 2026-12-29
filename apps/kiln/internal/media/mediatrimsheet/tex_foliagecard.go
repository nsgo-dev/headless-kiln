package mediatrimsheet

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

// TexFoliageCardKind names a procedural game foliage card archetype.
type TexFoliageCardKind string

const (
	TexFoliageCardBranch TexFoliageCardKind = "branch"
	TexFoliageCardFern   TexFoliageCardKind = "fern"
	TexFoliageCardGrass  TexFoliageCardKind = "grass"
	TexFoliageCardPine   TexFoliageCardKind = "pine"
	TexFoliageCardVine   TexFoliageCardKind = "vine"
)

// TexFoliageCardMode names the primary output channel map for a foliage card.
type TexFoliageCardMode string

const (
	TexFoliageCardModeAlbedo       TexFoliageCardMode = "albedo"
	TexFoliageCardModeMask         TexFoliageCardMode = "mask"
	TexFoliageCardModeNormal       TexFoliageCardMode = "normal"
	TexFoliageCardModeTranslucency TexFoliageCardMode = "translucency"
)

const (
	DefaultTexFoliageCardWidth     = 512
	DefaultTexFoliageCardHeight    = 512
	MinTexFoliageCardDim           = 16
	MaxTexFoliageCardDim           = 4096
	DefaultTexFoliageCardKind      = TexFoliageCardBranch
	DefaultTexFoliageCardMode      = TexFoliageCardModeAlbedo
	DefaultTexFoliageCardDensity   = 1.0
	MinTexFoliageCardDensity       = 0.2
	MaxTexFoliageCardDensity       = 2.0
	DefaultTexFoliageCardDilate    = 4
	MinTexFoliageCardDilate        = 0
	MaxTexFoliageCardDilate        = 16
	DefaultTexFoliageCardColor1    = "#2d5a27"
	DefaultTexFoliageCardColor2    = "#72a83c"
	DefaultTexFoliageCardStemColor = "#5a4228"
	DefaultTexFoliageCardSeed      = int64(1)
)

// ListTexFoliageCardKinds returns all supported foliage card kinds in canonical order.
func ListTexFoliageCardKinds() []string {
	return []string{
		string(TexFoliageCardBranch),
		string(TexFoliageCardFern),
		string(TexFoliageCardGrass),
		string(TexFoliageCardPine),
		string(TexFoliageCardVine),
	}
}

// ParseTexFoliageCardKind validates and normalizes a foliage card kind name.
func ParseTexFoliageCardKind(raw string) (TexFoliageCardKind, error) {
	k := TexFoliageCardKind(strings.ToLower(strings.TrimSpace(raw)))
	switch k {
	case TexFoliageCardBranch,
		TexFoliageCardFern,
		TexFoliageCardGrass,
		TexFoliageCardPine,
		TexFoliageCardVine:
		return k, nil
	default:
		return "", fmt.Errorf("unknown gen tex foliagecard kind %q (want %s)", raw, strings.Join(ListTexFoliageCardKinds(), ", "))
	}
}

// ListTexFoliageCardModes returns all supported foliage card output modes in canonical order.
func ListTexFoliageCardModes() []string {
	return []string{
		string(TexFoliageCardModeAlbedo),
		string(TexFoliageCardModeMask),
		string(TexFoliageCardModeNormal),
		string(TexFoliageCardModeTranslucency),
	}
}

// ParseTexFoliageCardMode validates and normalizes a foliage card output mode name.
func ParseTexFoliageCardMode(raw string) (TexFoliageCardMode, error) {
	m := TexFoliageCardMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexFoliageCardModeAlbedo,
		TexFoliageCardModeMask,
		TexFoliageCardModeNormal,
		TexFoliageCardModeTranslucency:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex foliagecard mode %q (want %s)", raw, strings.Join(ListTexFoliageCardModes(), ", "))
	}
}

// TexFoliageCardOptions configures GenerateTexFoliageCard and GenerateTexFoliageCardFile.
type TexFoliageCardOptions struct {
	Width           int
	Height          int
	Kind            TexFoliageCardKind
	Mode            TexFoliageCardMode
	Density         float64
	Dilate          int
	Color1          string
	Color2          string
	StemColor       string
	Seed            int64
	OutMask         string
	OutNormal       string
	OutTranslucency string
}

// TexFoliageCardMaps holds all synthesized PBR maps for a foliage card.
type TexFoliageCardMaps struct {
	Primary      *image.NRGBA
	Albedo       *image.NRGBA
	Mask         *image.NRGBA
	Normal       *image.NRGBA
	Translucency *image.NRGBA
}

// TexFoliageCardReport summarizes a generated foliage card texture set.
type TexFoliageCardReport struct {
	Output          string  `json:"output,omitempty"`
	OutMask         string  `json:"outMask,omitempty"`
	OutNormal       string  `json:"outNormal,omitempty"`
	OutTranslucency string  `json:"outTranslucency,omitempty"`
	Width           int     `json:"width"`
	Height          int     `json:"height"`
	Kind            string  `json:"kind"`
	Mode            string  `json:"mode"`
	Density         float64 `json:"density"`
	Dilate          int     `json:"dilate"`
	Color1          string  `json:"color1"`
	Color2          string  `json:"color2"`
	StemColor       string  `json:"stemColor"`
	Seed            int64   `json:"seed"`
	ElementsDrawn   int     `json:"elementsDrawn"`
	AlphaCoverage   float64 `json:"alphaCoverage"`
	MeanAlpha       float64 `json:"meanAlpha"`
}

// GenerateTexFoliageCard synthesizes a procedural game foliage card and its PBR maps.
func GenerateTexFoliageCard(opts TexFoliageCardOptions) (TexFoliageCardMaps, TexFoliageCardReport, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexFoliageCardWidth
	}
	h := opts.Height
	if h == 0 {
		h = DefaultTexFoliageCardHeight
	}
	if w < MinTexFoliageCardDim || w > MaxTexFoliageCardDim {
		return TexFoliageCardMaps{}, TexFoliageCardReport{}, fmt.Errorf("media: width %d out of range [%d..%d]", w, MinTexFoliageCardDim, MaxTexFoliageCardDim)
	}
	if h < MinTexFoliageCardDim || h > MaxTexFoliageCardDim {
		return TexFoliageCardMaps{}, TexFoliageCardReport{}, fmt.Errorf("media: height %d out of range [%d..%d]", h, MinTexFoliageCardDim, MaxTexFoliageCardDim)
	}

	kind := opts.Kind
	if kind == "" {
		kind = DefaultTexFoliageCardKind
	}
	kind, err := ParseTexFoliageCardKind(string(kind))
	if err != nil {
		return TexFoliageCardMaps{}, TexFoliageCardReport{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexFoliageCardMode
	}
	mode, err = ParseTexFoliageCardMode(string(mode))
	if err != nil {
		return TexFoliageCardMaps{}, TexFoliageCardReport{}, err
	}

	density := opts.Density
	if density == 0 {
		density = DefaultTexFoliageCardDensity
	}
	if math.IsNaN(density) || math.IsInf(density, 0) || density < MinTexFoliageCardDensity || density > MaxTexFoliageCardDensity {
		return TexFoliageCardMaps{}, TexFoliageCardReport{}, fmt.Errorf("media: density %g out of range [%g..%g]", density, MinTexFoliageCardDensity, MaxTexFoliageCardDensity)
	}

	dilate := opts.Dilate
	if dilate < MinTexFoliageCardDilate || dilate > MaxTexFoliageCardDilate {
		return TexFoliageCardMaps{}, TexFoliageCardReport{}, fmt.Errorf("media: dilate %d out of range [%d..%d]", dilate, MinTexFoliageCardDilate, MaxTexFoliageCardDilate)
	}

	c1Str := strings.TrimSpace(opts.Color1)
	if c1Str == "" {
		c1Str = DefaultTexFoliageCardColor1
	}
	c1, c1Norm, err := tfgcParseHexColor(c1Str)
	if err != nil {
		return TexFoliageCardMaps{}, TexFoliageCardReport{}, diag.Usagef("-color1: %v", err)
	}

	c2Str := strings.TrimSpace(opts.Color2)
	if c2Str == "" {
		c2Str = DefaultTexFoliageCardColor2
	}
	c2, c2Norm, err := tfgcParseHexColor(c2Str)
	if err != nil {
		return TexFoliageCardMaps{}, TexFoliageCardReport{}, diag.Usagef("-color2: %v", err)
	}

	stemStr := strings.TrimSpace(opts.StemColor)
	if stemStr == "" {
		stemStr = DefaultTexFoliageCardStemColor
	}
	stemCol, stemNorm, err := tfgcParseHexColor(stemStr)
	if err != nil {
		return TexFoliageCardMaps{}, TexFoliageCardReport{}, diag.Usagef("-stem-color: %v", err)
	}

	pal := tfgcPalette{
		base: c1,
		tip:  c2,
		stem: stemCol,
	}

	buf := tfgcNewBuffer(w, h)
	rng := tfgcNewRNG(opts.Seed, kind)

	var elements int
	switch kind {
	case TexFoliageCardBranch:
		elements = tfgcRenderBranch(buf, pal, density, &rng)
	case TexFoliageCardFern:
		elements = tfgcRenderFern(buf, pal, density, &rng)
	case TexFoliageCardGrass:
		elements = tfgcRenderGrass(buf, pal, density, &rng)
	case TexFoliageCardPine:
		elements = tfgcRenderPine(buf, pal, density, &rng)
	case TexFoliageCardVine:
		elements = tfgcRenderVine(buf, pal, density, &rng)
	}

	albedoImg, opaqueCount, alphaSum := buf.toAlbedoNRGBA(dilate)
	maskImg := buf.toMaskNRGBA()
	normalImg := buf.toNormalNRGBA()
	transImg := buf.toTranslucencyNRGBA()

	var primary *image.NRGBA
	switch mode {
	case TexFoliageCardModeAlbedo:
		primary = albedoImg
	case TexFoliageCardModeMask:
		primary = maskImg
	case TexFoliageCardModeNormal:
		primary = normalImg
	case TexFoliageCardModeTranslucency:
		primary = transImg
	}

	maps := TexFoliageCardMaps{
		Primary:      primary,
		Albedo:       albedoImg,
		Mask:         maskImg,
		Normal:       normalImg,
		Translucency: transImg,
	}
	totalPx := float64(w * h)
	report := TexFoliageCardReport{
		Width:         w,
		Height:        h,
		Kind:          string(kind),
		Mode:          string(mode),
		Density:       density,
		Dilate:        dilate,
		Color1:        c1Norm,
		Color2:        c2Norm,
		StemColor:     stemNorm,
		Seed:          opts.Seed,
		ElementsDrawn: elements,
		AlphaCoverage: float64(opaqueCount) / totalPx,
		MeanAlpha:     alphaSum / totalPx,
	}
	return maps, report, nil
}

// GenerateTexFoliageCardFile generates a procedural foliage card and writes the primary
// output PNG plus any requested companion PBR maps atomically.
func GenerateTexFoliageCardFile(outPath string, opts TexFoliageCardOptions) (TexFoliageCardReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexFoliageCardReport{}, fmt.Errorf("media: output path is required")
	}
	maps, report, err := GenerateTexFoliageCard(opts)
	if err != nil {
		return TexFoliageCardReport{}, err
	}
	if err := tfgcWritePNGFile(outPath, maps.Primary); err != nil {
		return TexFoliageCardReport{}, err
	}
	report.Output = outPath

	if p := strings.TrimSpace(opts.OutMask); p != "" {
		if err := tfgcWritePNGFile(p, maps.Mask); err != nil {
			return TexFoliageCardReport{}, err
		}
		report.OutMask = p
	}
	if p := strings.TrimSpace(opts.OutNormal); p != "" {
		if err := tfgcWritePNGFile(p, maps.Normal); err != nil {
			return TexFoliageCardReport{}, err
		}
		report.OutNormal = p
	}
	if p := strings.TrimSpace(opts.OutTranslucency); p != "" {
		if err := tfgcWritePNGFile(p, maps.Translucency); err != nil {
			return TexFoliageCardReport{}, err
		}
		report.OutTranslucency = p
	}
	return report, nil
}

func tfgcWritePNGFile(path string, img *image.NRGBA) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

// tfgcRGB holds normalized linear/sRGB [0,1] channels.
type tfgcRGB struct {
	r, g, b float64
}

func tfgcLerpRGB(a, b tfgcRGB, t float64) tfgcRGB {
	t = tfgcClamp01(t)
	return tfgcRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func (c tfgcRGB) scale(s float64) tfgcRGB {
	return tfgcRGB{
		r: tfgcClamp01(c.r * s),
		g: tfgcClamp01(c.g * s),
		b: tfgcClamp01(c.b * s),
	}
}

func (c tfgcRGB) jitter(rng *tfgcRNG, amt float64) tfgcRGB {
	d := rng.rangef(-amt, amt)
	return tfgcRGB{
		r: tfgcClamp01(c.r + d + rng.rangef(-amt*0.3, amt*0.3)),
		g: tfgcClamp01(c.g + d + rng.rangef(-amt*0.3, amt*0.3)),
		b: tfgcClamp01(c.b + d*0.7 + rng.rangef(-amt*0.25, amt*0.25)),
	}
}

type tfgcPalette struct {
	base tfgcRGB
	tip  tfgcRGB
	stem tfgcRGB
}

func tfgcParseHexColor(raw string) (tfgcRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return tfgcRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tfgcRGB{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := uint8((v >> 16) & 0xff)
	g := uint8((v >> 8) & 0xff)
	b := uint8(v & 0xff)
	col := tfgcRGB{
		r: float64(r) / 255.0,
		g: float64(g) / 255.0,
		b: float64(b) / 255.0,
	}
	return col, fmt.Sprintf("#%02x%02x%02x", r, g, b), nil
}

// tfgcVec2 is a 2D vector in normalized [0,1] card coordinates.
type tfgcVec2 struct {
	x, y float64
}

func (v tfgcVec2) Add(o tfgcVec2) tfgcVec2 { return tfgcVec2{v.x + o.x, v.y + o.y} }

func (v tfgcVec2) sub(o tfgcVec2) tfgcVec2 { return tfgcVec2{v.x - o.x, v.y - o.y} }

func (v tfgcVec2) mul(s float64) tfgcVec2 { return tfgcVec2{v.x * s, v.y * s} }

func (v tfgcVec2) len() float64 { return math.Hypot(v.x, v.y) }

func (v tfgcVec2) norm() tfgcVec2 {
	l := v.len()
	if l < 1e-12 {
		return tfgcVec2{0, -1}
	}
	return tfgcVec2{v.x / l, v.y / l}
}

func (v tfgcVec2) perp() tfgcVec2 { return tfgcVec2{-v.y, v.x} }

func tfgcQuadBezier(p0, p1, p2 tfgcVec2, t float64) tfgcVec2 {
	u := 1.0 - t
	return tfgcVec2{
		x: u*u*p0.x + 2*u*t*p1.x + t*t*p2.x,
		y: u*u*p0.y + 2*u*t*p1.y + t*t*p2.y,
	}
}

func tfgcQuadBezierDeriv(p0, p1, p2 tfgcVec2, t float64) tfgcVec2 {
	u := 1.0 - t
	return tfgcVec2{
		x: 2*u*(p1.x-p0.x) + 2*t*(p2.x-p1.x),
		y: 2*u*(p1.y-p0.y) + 2*t*(p2.y-p1.y),
	}
}

func tfgcCubicBezier(p0, p1, p2, p3 tfgcVec2, t float64) tfgcVec2 {
	u := 1.0 - t
	uu := u * u
	tt := t * t
	return tfgcVec2{
		x: uu*u*p0.x + 3*uu*t*p1.x + 3*u*tt*p2.x + tt*t*p3.x,
		y: uu*u*p0.y + 3*uu*t*p1.y + 3*u*tt*p2.y + tt*t*p3.y,
	}
}

func tfgcCubicBezierDeriv(p0, p1, p2, p3 tfgcVec2, t float64) tfgcVec2 {
	u := 1.0 - t
	return tfgcVec2{
		x: 3*u*u*(p1.x-p0.x) + 6*u*t*(p2.x-p1.x) + 3*t*t*(p3.x-p2.x),
		y: 3*u*u*(p1.y-p0.y) + 6*u*t*(p2.y-p1.y) + 3*t*t*(p3.y-p2.y),
	}
}

// tfgcVec3 is a 3D unit normal vector in tangent space.
type tfgcVec3 struct {
	x, y, z float64
}

func (v tfgcVec3) norm() tfgcVec3 {
	l := math.Sqrt(v.x*v.x + v.y*v.y + v.z*v.z)
	if l < 1e-12 {
		return tfgcVec3{0, 0, 1}
	}
	return tfgcVec3{v.x / l, v.y / l, v.z / l}
}

// tfgcRNG is a deterministic splitmix64/xorshift64* generator.
type tfgcRNG struct {
	state uint64
}

func tfgcNewRNG(seed int64, kind TexFoliageCardKind) tfgcRNG {
	s := uint64(seed) ^ 0x9e3779b97f4a7c15
	for i := 0; i < len(kind); i++ {
		s = (s ^ uint64(kind[i])) * 0x100000001b3
	}
	if s == 0 {
		s = 0xdeadbeefcafebabe
	}
	r := tfgcRNG{state: s}
	_ = r.NextUint64()
	_ = r.NextUint64()
	return r
}

func (r *tfgcRNG) NextUint64() uint64 {
	x := r.state
	x ^= x >> 12
	x ^= x << 25
	x ^= x >> 27
	r.state = x
	return x * 0x2545f4914f6cdd1d
}

func (r *tfgcRNG) Float64() float64 {
	return float64(r.NextUint64()>>11) * (1.0 / (1 << 53))
}

func (r *tfgcRNG) rangef(lo, hi float64) float64 {
	return lo + (hi-lo)*r.Float64()
}

func tfgcClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tfgcClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tfgcSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tfgcClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tfgcHash2(x, y float64, seed uint64) float64 {
	ix := uint64(int64(math.Floor(x)))
	iy := uint64(int64(math.Floor(y)))
	h := ix*0x9e3779b97f4a7c15 ^ iy*0xbf58476d1ce4e5b9 ^ seed
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tfgcValueNoise(x, y float64, seed uint64) float64 {
	fx := math.Floor(x)
	fy := math.Floor(y)
	tx := x - fx
	ty := y - fy
	ux := tx * tx * (3 - 2*tx)
	uy := ty * ty * (3 - 2*ty)

	n00 := tfgcHash2(fx, fy, seed)
	n10 := tfgcHash2(fx+1, fy, seed)
	n01 := tfgcHash2(fx, fy+1, seed)
	n11 := tfgcHash2(fx+1, fy+1, seed)

	nx0 := n00 + (n10-n00)*ux
	nx1 := n01 + (n11-n01)*ux
	return nx0 + (nx1-nx0)*uy
}

// tfgcBuffer accumulates multi-channel foliage card layers in painter's order.
type tfgcBuffer struct {
	w, h       int
	r, g, b    []float64 // straight RGB
	a          []float64 // coverage alpha [0,1]
	nx, ny, nz []float64 // tangent-space normal
	trans      []float64 // translucency [0,1]
	depth      []float64 // height/depth for subtle overlap shading and Sobel detail
}

func tfgcNewBuffer(w, h int) *tfgcBuffer {
	n := w * h
	nz := make([]float64, n)
	for i := range nz {
		nz[i] = 1.0
	}
	return &tfgcBuffer{
		w:     w,
		h:     h,
		r:     make([]float64, n),
		g:     make([]float64, n),
		b:     make([]float64, n),
		a:     make([]float64, n),
		nx:    make([]float64, n),
		ny:    make([]float64, n),
		nz:    nz,
		trans: make([]float64, n),
		depth: make([]float64, n),
	}
}

// blend composites a sample with anti-aliased coverage cov in (0,1] over pixel (px, py).
func (b *tfgcBuffer) blend(px, py int, cov float64, col tfgcRGB, nrm tfgcVec3, trans, depth float64) {
	if px < 0 || px >= b.w || py < 0 || py >= b.h || cov <= 0 {
		return
	}
	if cov > 1 {
		cov = 1
	}
	idx := py*b.w + px
	dstA := b.a[idx]
	outA := cov + dstA*(1.0-cov)
	if outA <= 1e-9 {
		return
	}
	// Straight RGB compositing: keeps anti-aliased edge colors pure without dark halo.
	invOutA := 1.0 / outA
	b.r[idx] = (col.r*cov + b.r[idx]*dstA*(1.0-cov)) * invOutA
	b.g[idx] = (col.g*cov + b.g[idx]*dstA*(1.0-cov)) * invOutA
	b.b[idx] = (col.b*cov + b.b[idx]*dstA*(1.0-cov)) * invOutA
	b.a[idx] = outA

	// Blend tangent-space normal cleanly over existing surface (or flat background).
	if dstA <= 1e-6 {
		b.nx[idx] = nrm.x * cov
		b.ny[idx] = nrm.y * cov
		b.nz[idx] = nrm.z*cov + (1.0 - cov)
	} else {
		b.nx[idx] = nrm.x*cov + b.nx[idx]*(1.0-cov)
		b.ny[idx] = nrm.y*cov + b.ny[idx]*(1.0-cov)
		b.nz[idx] = nrm.z*cov + b.nz[idx]*(1.0-cov)
	}
	b.trans[idx] = trans*cov + b.trans[idx]*(1.0-cov)
	b.depth[idx] = depth*cov + b.depth[idx]*(1.0-cov)
}

func (b *tfgcBuffer) pixelSize() float64 {
	return 1.0 / float64(min(b.w, b.h))
}

func (b *tfgcBuffer) toAlbedoNRGBA(dilate int) (*image.NRGBA, int, float64) {
	img := image.NewNRGBA(image.Rect(0, 0, b.w, b.h))
	opaqueCount := 0
	alphaSum := 0.0

	for y := 0; y < b.h; y++ {
		for x := 0; x < b.w; x++ {
			idx := y*b.w + x
			a := tfgcClamp01(b.a[idx])
			alphaSum += a
			a8 := uint8(math.Round(a * 255.0))
			if a8 >= 128 {
				opaqueCount++
			}
			off := img.PixOffset(x, y)
			if a8 > 0 {
				img.Pix[off+0] = uint8(math.Round(tfgcClamp01(b.r[idx]) * 255.0))
				img.Pix[off+1] = uint8(math.Round(tfgcClamp01(b.g[idx]) * 255.0))
				img.Pix[off+2] = uint8(math.Round(tfgcClamp01(b.b[idx]) * 255.0))
			}
			img.Pix[off+3] = a8
		}
	}

	if dilate > 0 {
		tfgcDilateRGB(img, dilate)
	}
	return img, opaqueCount, alphaSum
}

// tfgcDilateRGB bleeds RGB from opaque/edge pixels into transparent (A==0) pixels
// for `radius` iterations without altering any pixel's alpha channel.
func tfgcDilateRGB(img *image.NRGBA, radius int) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	n := w * h
	valid := make([]bool, n)
	rCur := make([]uint8, n)
	gCur := make([]uint8, n)
	bCur := make([]uint8, n)

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			off := img.PixOffset(x, y)
			if img.Pix[off+3] > 0 {
				valid[idx] = true
				rCur[idx] = img.Pix[off+0]
				gCur[idx] = img.Pix[off+1]
				bCur[idx] = img.Pix[off+2]
			}
		}
	}

	validNext := make([]bool, n)
	rNext := make([]uint8, n)
	gNext := make([]uint8, n)
	bNext := make([]uint8, n)

	for step := 0; step < radius; step++ {
		copy(validNext, valid)
		copy(rNext, rCur)
		copy(gNext, gCur)
		copy(bNext, bCur)

		changed := false
		for y := 0; y < h; y++ {
			y0 := max(0, y-1)
			y1 := min(h-1, y+1)
			for x := 0; x < w; x++ {
				idx := y*w + x
				if valid[idx] {
					continue
				}
				x0 := max(0, x-1)
				x1 := min(w-1, x+1)
				var sr, sg, sb, cnt int
				for ny := y0; ny <= y1; ny++ {
					row := ny * w
					for nx := x0; nx <= x1; nx++ {
						nIdx := row + nx
						if valid[nIdx] {
							sr += int(rCur[nIdx])
							sg += int(gCur[nIdx])
							sb += int(bCur[nIdx])
							cnt++
						}
					}
				}
				if cnt > 0 {
					validNext[idx] = true
					rNext[idx] = uint8((sr + cnt/2) / cnt)
					gNext[idx] = uint8((sg + cnt/2) / cnt)
					bNext[idx] = uint8((sb + cnt/2) / cnt)
					changed = true
				}
			}
		}
		copy(valid, validNext)
		copy(rCur, rNext)
		copy(gCur, gNext)
		copy(bCur, bNext)
		if !changed {
			break
		}
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			off := img.PixOffset(x, y)
			if img.Pix[off+3] == 0 && valid[idx] {
				img.Pix[off+0] = rCur[idx]
				img.Pix[off+1] = gCur[idx]
				img.Pix[off+2] = bCur[idx]
			}
		}
	}
}

func (b *tfgcBuffer) toMaskNRGBA() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, b.w, b.h))
	for y := 0; y < b.h; y++ {
		for x := 0; x < b.w; x++ {
			idx := y*b.w + x
			v := uint8(math.Round(tfgcClamp01(b.a[idx]) * 255.0))
			off := img.PixOffset(x, y)
			img.Pix[off+0] = v
			img.Pix[off+1] = v
			img.Pix[off+2] = v
			img.Pix[off+3] = 255
		}
	}
	return img
}

func (b *tfgcBuffer) toNormalNRGBA() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, b.w, b.h))
	for y := 0; y < b.h; y++ {
		ym := max(0, y-1)
		yp := min(b.h-1, y+1)
		for x := 0; x < b.w; x++ {
			idx := y*b.w + x
			off := img.PixOffset(x, y)
			a := tfgcClamp01(b.a[idx])
			if a <= 1e-4 {
				img.Pix[off+0] = 128
				img.Pix[off+1] = 128
				img.Pix[off+2] = 255
				img.Pix[off+3] = 255
				continue
			}
			xm := max(0, x-1)
			xp := min(b.w-1, x+1)
			// Subtle height-field slope for overlapping leaf/blade boundaries.
			dhdx := (b.depth[y*b.w+xp] - b.depth[y*b.w+xm]) * 0.65 * a
			dhdy := (b.depth[yp*b.w+x] - b.depth[ym*b.w+x]) * 0.65 * a

			n := tfgcVec3{
				x: b.nx[idx] - dhdx,
				y: b.ny[idx] - dhdy,
				z: math.Max(0.15, b.nz[idx]),
			}.norm()
			// Blend smoothly toward flat (0,0,1) at fractional silhouette edges.
			n = tfgcVec3{
				x: n.x * a,
				y: n.y * a,
				z: n.z*a + (1.0 - a),
			}.norm()

			img.Pix[off+0] = uint8(math.Round((n.x*0.5 + 0.5) * 255.0))
			img.Pix[off+1] = uint8(math.Round((n.y*0.5 + 0.5) * 255.0))
			img.Pix[off+2] = uint8(math.Round((n.z*0.5 + 0.5) * 255.0))
			img.Pix[off+3] = 255
		}
	}
	return img
}

func (b *tfgcBuffer) toTranslucencyNRGBA() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, b.w, b.h))
	for y := 0; y < b.h; y++ {
		for x := 0; x < b.w; x++ {
			idx := y*b.w + x
			v := uint8(math.Round(tfgcClamp01(b.trans[idx]) * 255.0))
			off := img.PixOffset(x, y)
			img.Pix[off+0] = v
			img.Pix[off+1] = v
			img.Pix[off+2] = v
			img.Pix[off+3] = 255
		}
	}
	return img
}

// tfgcDrawStemCurve rasterizes a tapered woody stem along a sampled polyline with cylindrical normals.
func tfgcDrawStemCurve(buf *tfgcBuffer, pts []tfgcVec2, rStart, rEnd float64, stemCol tfgcRGB, depthBase float64, seed uint64) {
	if len(pts) < 2 {
		return
	}
	aa := buf.pixelSize() * 1.35
	maxR := math.Max(rStart, rEnd) + aa*2

	// Compute bounding box in pixels.
	minX, minY := 1.0, 1.0
	maxX, maxY := 0.0, 0.0
	for _, p := range pts {
		if p.x < minX {
			minX = p.x
		}
		if p.x > maxX {
			maxX = p.x
		}
		if p.y < minY {
			minY = p.y
		}
		if p.y > maxY {
			maxY = p.y
		}
	}
	x0 := tfgcClampInt(int(math.Floor((minX-maxR)*float64(buf.w))), 0, buf.w-1)
	x1 := tfgcClampInt(int(math.Ceil((maxX+maxR)*float64(buf.w))), 0, buf.w-1)
	y0 := tfgcClampInt(int(math.Floor((minY-maxR)*float64(buf.h))), 0, buf.h-1)
	y1 := tfgcClampInt(int(math.Ceil((maxY+maxR)*float64(buf.h))), 0, buf.h-1)

	segCount := len(pts) - 1
	for py := y0; py <= y1; py++ {
		ny := (float64(py) + 0.5) / float64(buf.h)
		for px := x0; px <= x1; px++ {
			nx := (float64(px) + 0.5) / float64(buf.w)
			p := tfgcVec2{nx, ny}

			bestDist := 1e9
			bestT := 0.0
			bestSign := 0.0
			bestPerp := tfgcVec2{1, 0}

			for i := 0; i < segCount; i++ {
				a := pts[i]
				c := pts[i+1]
				ab := c.sub(a)
				lenSq := ab.x*ab.x + ab.y*ab.y
				if lenSq < 1e-12 {
					continue
				}
				ap := p.sub(a)
				t := tfgcClamp01((ap.x*ab.x + ap.y*ab.y) / lenSq)
				closest := a.Add(ab.mul(t))
				diff := p.sub(closest)
				d := diff.len()
				if d < bestDist {
					bestDist = d
					bestT = (float64(i) + t) / float64(segCount)
					tang := ab.norm()
					perp := tang.perp()
					bestPerp = perp
					bestSign = diff.x*perp.x + diff.y*perp.y
				}
			}

			r := rStart + (rEnd-rStart)*bestT
			if bestDist > r+aa {
				continue
			}
			cov := 1.0 - tfgcSmoothstep(r-aa*0.5, r+aa*0.5, bestDist)
			if cov <= 0 {
				continue
			}
			uCross := bestSign / math.Max(r, 1e-6)
			if uCross < -1 {
				uCross = -1
			} else if uCross > 1 {
				uCross = 1
			}
			cylZ := math.Sqrt(math.Max(0.05, 1.0-uCross*uCross))
			nrm := tfgcVec3{
				x: bestPerp.x * uCross * 0.78,
				y: bestPerp.y * uCross * 0.78,
				z: cylZ,
			}.norm()

			bark := tfgcValueNoise(nx*55.0, ny*55.0, seed)
			shade := 0.78 + 0.28*cylZ + (bark-0.5)*0.16
			col := stemCol.scale(shade)
			buf.blend(px, py, cov, col, nrm, 0.08+0.05*bestT, depthBase+0.06*cylZ)
		}
	}
}

// tfgcLeafSpec defines an ovate, serrated, or lobed leaf rendered in local tangent coordinates.
type tfgcLeafSpec struct {
	origin      tfgcVec2
	dir         tfgcVec2 // unit direction from base to tip
	length      float64
	halfWidth   float64
	curve       float64 // lateral arch of midrib
	serrateFreq float64 // serration teeth along margin (0 = smooth)
	serrateAmp  float64
	lobed       bool // heart/ivy lobed silhouette
	baseCol     tfgcRGB
	tipCol      tfgcRGB
	veinCol     tfgcRGB
	depth       float64
	seed        uint64
}

func tfgcDrawLeaf(buf *tfgcBuffer, spec tfgcLeafSpec) {
	dir := spec.dir.norm()
	perp := dir.perp()
	aa := buf.pixelSize() * 1.4

	// Conservative bounding box in normalized coordinates.
	pad := spec.halfWidth*1.45 + math.Abs(spec.curve) + aa*2
	pStart := spec.origin
	pEnd := spec.origin.Add(dir.mul(spec.length))
	minX := math.Min(pStart.x, pEnd.x) - pad
	maxX := math.Max(pStart.x, pEnd.x) + pad
	minY := math.Min(pStart.y, pEnd.y) - pad
	maxY := math.Max(pStart.y, pEnd.y) + pad

	x0 := tfgcClampInt(int(math.Floor(minX*float64(buf.w))), 0, buf.w-1)
	x1 := tfgcClampInt(int(math.Ceil(maxX*float64(buf.w))), 0, buf.w-1)
	y0 := tfgcClampInt(int(math.Floor(minY*float64(buf.h))), 0, buf.h-1)
	y1 := tfgcClampInt(int(math.Ceil(maxY*float64(buf.h))), 0, buf.h-1)

	for py := y0; py <= y1; py++ {
		ny := (float64(py) + 0.5) / float64(buf.h)
		for px := x0; px <= x1; px++ {
			nx := (float64(px) + 0.5) / float64(buf.w)
			rel := tfgcVec2{nx - spec.origin.x, ny - spec.origin.y}

			// Local coordinates: u along leaf [0..1], v perpendicular in normalized units.
			u := (rel.x*dir.x + rel.y*dir.y) / math.Max(spec.length, 1e-6)
			if u < -0.18 || u > 1.06 {
				continue
			}
			arch := spec.curve * math.Sin(tfgcClamp01(u)*math.Pi)
			v := (rel.x*perp.x + rel.y*perp.y) - arch

			var hw float64
			if spec.lobed {
				// Cordate / 3-lobed ivy silhouette: slightly indented heart base and prominent side lobes.
				if u < -0.12 || u > 1.02 {
					continue
				}
				uClamped := tfgcClamp01((u + 0.08) / 1.08)
				baseHeart := math.Pow(math.Sin(uClamped*math.Pi), 0.72)
				lobeBump := 1.0 + 0.28*math.Exp(-math.Pow((uClamped-0.36)/0.16, 2)) - 0.14*math.Exp(-math.Pow((uClamped-0.60)/0.12, 2))
				hw = spec.halfWidth * baseHeart * lobeBump
				// Cordate notch right at the stem attachment (u < 0.02, near v == 0).
				if u < 0.03 {
					notch := 1.0 - tfgcSmoothstep(-0.08, 0.03, u)
					if math.Abs(v) < spec.halfWidth*0.24*notch {
						continue
					}
				}
			} else {
				if u < -0.02 || u > 1.02 {
					continue
				}
				uC := tfgcClamp01(u)
				// Classic ovate profile: fuller around u=0.35, pointed tip at u=1.
				profile := math.Pow(math.Sin(uC*math.Pi), 0.78) * (1.12 - 0.28*uC)
				if spec.serrateFreq > 0 && uC > 0.08 && uC < 0.96 {
					tooth := math.Sin(uC * spec.serrateFreq * math.Pi * 2.0)
					profile *= 1.0 + spec.serrateAmp*tooth
				}
				hw = spec.halfWidth * math.Max(0, profile)
			}

			dist := math.Abs(v) - hw
			// Softly round off tip/base caps.
			if u < 0 {
				dist = math.Max(dist, -u*spec.length)
			} else if u > 1 {
				dist = math.Max(dist, (u-1.0)*spec.length)
			}
			if dist > aa {
				continue
			}
			cov := 1.0 - tfgcSmoothstep(-aa*0.5, aa*0.5, dist)
			if cov <= 0 {
				continue
			}

			uC := tfgcClamp01(u)
			vNorm := v / math.Max(hw, 1e-6) // [-1, 1] across leaf width
			absV := math.Abs(vNorm)

			// Midrib and lateral veins.
			midribW := 0.075 * (1.0 - 0.65*uC)
			midrib := 1.0 - tfgcSmoothstep(midribW*0.4, midribW*1.6, absV)

			var latVein float64
			if spec.lobed {
				// Palmate radiating veins from base for ivy/vine leaves.
				ang := math.Atan2(math.Abs(v), math.Max(0.01, u*spec.length))
				for _, targetAng := range []float64{0.48, 0.92} {
					dAng := math.Abs(ang - targetAng)
					vStr := (1.0 - tfgcSmoothstep(0.025, 0.075, dAng)) * (1.0 - tfgcSmoothstep(0.55, 0.95, absV)) * tfgcSmoothstep(0.02, 0.15, uC)
					if vStr > latVein {
						latVein = vStr
					}
				}
			} else {
				// Pinnate lateral veins angled forward from midrib.
				veinPhase := (uC*7.5 - absV*1.65)
				veinDist := math.Abs(veinPhase - math.Round(veinPhase))
				latVein = (1.0 - tfgcSmoothstep(0.03, 0.11, veinDist)) * (1.0 - tfgcSmoothstep(0.65, 0.96, absV)) * tfgcSmoothstep(0.08, 0.20, uC) * (1.0 - tfgcSmoothstep(0.86, 0.98, uC))
			}
			vein := math.Max(midrib, latVein*0.65)

			// Albedo color with base-to-tip gradient, subtle organic mottling, and vein tint.
			mottle := tfgcValueNoise(nx*32.0, ny*32.0, spec.seed)
			col := tfgcLerpRGB(spec.baseCol, spec.tipCol, math.Pow(uC, 0.85))
			col = col.scale(0.90 + 0.18*mottle + 0.06*(1.0-absV))
			col = tfgcLerpRGB(col, spec.veinCol, vein*0.42)
			// Subtle darker margin AO at very base.
			col = col.scale(0.86 + 0.14*tfgcSmoothstep(0.0, 0.22, uC))

			// Tangent-space normal: transverse cupping + lengthwise curl + vein ridge.
			cupSlope := vNorm * 0.42
			curlSlope := (uC - 0.45) * 0.24
			veinSlope := 0.0
			if absV > 1e-4 {
				veinSlope = (vNorm / absV) * midrib * (-0.28)
			}
			nxLocal := perp.x*(cupSlope+veinSlope) + dir.x*curlSlope
			nyLocal := perp.y*(cupSlope+veinSlope) + dir.y*curlSlope
			nrm := tfgcVec3{x: nxLocal, y: nyLocal, z: 0.92}.norm()

			// Translucency: brighter thin margins and tips, darker thick midrib and base.
			trans := 0.42 + 0.28*absV + 0.22*uC - 0.34*vein
			trans = tfgcClamp01(trans)

			leafDepth := spec.depth + 0.04*(1.0-absV*absV) + 0.02*vein
			buf.blend(px, py, cov, col, nrm, trans, leafDepth)
		}
	}
}

// tfgcRenderBranch renders a deciduous twig with alternating/opposite serrated ovate leaves.
func tfgcRenderBranch(buf *tfgcBuffer, pal tfgcPalette, density float64, rng *tfgcRNG) int {
	elements := 0

	// Main curved woody twig from bottom to top.
	p0 := tfgcVec2{0.50 + rng.rangef(-0.04, 0.04), 0.96}
	p1 := tfgcVec2{0.50 + rng.rangef(-0.10, 0.10), 0.52}
	p2 := tfgcVec2{0.50 + rng.rangef(-0.08, 0.08), 0.12}

	mainPts := tfgcSampleQuad(p0, p1, p2, 36)
	tfgcDrawStemCurve(buf, mainPts, 0.015, 0.005, pal.stem, 0.30, rng.NextUint64())

	// Secondary side twigs scaled by density.
	sideCount := int(math.Round(2.0 * density))
	sideCount = tfgcClampInt(sideCount, 1, 4)

	type twigInfo struct {
		p0, p1, p2 tfgcVec2
		leafScale  float64
	}
	twigs := make([]twigInfo, 0, sideCount)
	for i := 0; i < sideCount; i++ {
		t := 0.24 + 0.46*(float64(i)/math.Max(1.0, float64(sideCount)))
		t += rng.rangef(-0.04, 0.04)
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		orig := tfgcQuadBezier(p0, p1, p2, t)
		tang := tfgcQuadBezierDeriv(p0, p1, p2, t).norm()
		perp := tang.perp()
		branchLen := rng.rangef(0.22, 0.31) * (1.0 - 0.25*t)
		dir := tang.mul(0.68).Add(perp.mul(side * 0.74)).norm()
		mid := orig.Add(dir.mul(branchLen * 0.55)).Add(tfgcVec2{0, -0.02})
		end := orig.Add(dir.mul(branchLen))
		twigs = append(twigs, twigInfo{p0: orig, p1: mid, p2: end, leafScale: 0.80})
		tfgcDrawStemCurve(buf, tfgcSampleQuad(orig, mid, end, 18), 0.008, 0.0035, pal.stem, 0.32, rng.NextUint64())
	}

	veinTint := tfgcLerpRGB(pal.tip, tfgcRGB{0.85, 0.92, 0.55}, 0.35)

	// Leaves along main stem.
	mainLeaves := int(math.Round(10.0 * density))
	mainLeaves = tfgcClampInt(mainLeaves, 4, 24)
	for i := 0; i < mainLeaves; i++ {
		t := 0.16 + 0.78*(float64(i)/math.Max(1.0, float64(mainLeaves-1)))
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		orig := tfgcQuadBezier(p0, p1, p2, t)
		tang := tfgcQuadBezierDeriv(p0, p1, p2, t).norm()
		perp := tang.perp()

		angMix := rng.rangef(0.58, 0.86)
		leafDir := tang.mul(0.55 + 0.25*t).Add(perp.mul(side * angMix)).norm()
		sizeScale := (1.0 - 0.35*t) * rng.rangef(0.86, 1.14)
		petioleEnd := orig.Add(leafDir.mul(0.022))
		tfgcDrawStemCurve(buf, []tfgcVec2{orig, petioleEnd}, 0.0035, 0.0022, pal.stem, 0.34, rng.NextUint64())

		tfgcDrawLeaf(buf, tfgcLeafSpec{
			origin:      petioleEnd,
			dir:         leafDir,
			length:      0.19 * sizeScale,
			halfWidth:   0.072 * sizeScale,
			curve:       side * rng.rangef(-0.015, 0.022),
			serrateFreq: 7.0,
			serrateAmp:  0.07,
			baseCol:     pal.base.jitter(rng, 0.045),
			tipCol:      pal.tip.jitter(rng, 0.055),
			veinCol:     veinTint,
			depth:       0.40 + 0.35*t + float64(i%2)*0.04,
			seed:        rng.NextUint64(),
		})
		elements++
	}

	// Leaves along secondary twigs.
	subLeaves := tfgcClampInt(int(math.Round(3.5*density)), 2, 8)
	for _, tw := range twigs {
		for j := 0; j < subLeaves; j++ {
			t := 0.28 + 0.68*(float64(j)/math.Max(1.0, float64(subLeaves-1)))
			side := 1.0
			if j%2 == 1 {
				side = -1.0
			}
			orig := tfgcQuadBezier(tw.p0, tw.p1, tw.p2, t)
			tang := tfgcQuadBezierDeriv(tw.p0, tw.p1, tw.p2, t).norm()
			perp := tang.perp()
			leafDir := tang.mul(0.65).Add(perp.mul(side * 0.72)).norm()
			if j == subLeaves-1 {
				leafDir = tang
			}
			s := tw.leafScale * (1.0 - 0.25*t) * rng.rangef(0.88, 1.12)
			tfgcDrawLeaf(buf, tfgcLeafSpec{
				origin:      orig,
				dir:         leafDir,
				length:      0.16 * s,
				halfWidth:   0.062 * s,
				curve:       side * rng.rangef(-0.012, 0.015),
				serrateFreq: 6.0,
				serrateAmp:  0.06,
				baseCol:     pal.base.jitter(rng, 0.045),
				tipCol:      pal.tip.jitter(rng, 0.055),
				veinCol:     veinTint,
				depth:       0.55 + 0.25*t,
				seed:        rng.NextUint64(),
			})
			elements++
		}
	}

	// Terminal apex leaf.
	apexDir := tfgcQuadBezierDeriv(p0, p1, p2, 1.0).norm()
	tfgcDrawLeaf(buf, tfgcLeafSpec{
		origin:      p2,
		dir:         apexDir,
		length:      0.14,
		halfWidth:   0.055,
		curve:       rng.rangef(-0.008, 0.008),
		serrateFreq: 6.0,
		serrateAmp:  0.06,
		baseCol:     pal.base.jitter(rng, 0.03),
		tipCol:      pal.tip.jitter(rng, 0.04),
		veinCol:     veinTint,
		depth:       0.85,
		seed:        rng.NextUint64(),
	})
	elements++

	return elements
}

// tfgcRenderFern renders an arching woodland fern frond with paired opposite pinnae leaflets.
func tfgcRenderFern(buf *tfgcBuffer, pal tfgcPalette, density float64, rng *tfgcRNG) int {
	elements := 0

	arch := rng.rangef(-0.11, 0.11)
	if math.Abs(arch) < 0.04 {
		arch = 0.07
	}
	p0 := tfgcVec2{0.50 - arch*0.35, 0.96}
	p1 := tfgcVec2{0.50 - arch*0.15, 0.48}
	p2 := tfgcVec2{0.50 + arch, 0.06}

	rachisPts := tfgcSampleQuad(p0, p1, p2, 48)
	tfgcDrawStemCurve(buf, rachisPts, 0.011, 0.0022, pal.stem, 0.30, rng.NextUint64())

	pairs := tfgcClampInt(int(math.Round(16.0*density)), 6, 34)
	veinTint := tfgcLerpRGB(pal.tip, tfgcRGB{0.82, 0.92, 0.58}, 0.30)

	for i := 0; i < pairs; i++ {
		t := 0.12 + 0.84*(float64(i)/math.Max(1.0, float64(pairs-1)))
		orig := tfgcQuadBezier(p0, p1, p2, t)
		tang := tfgcQuadBezierDeriv(p0, p1, p2, t).norm()
		perp := tang.perp()

		// Classic fern envelope: widest around t=0.25..0.38, smoothly tapering to a fine tip.
		env := math.Pow(math.Sin(math.Pow(t, 0.72)*math.Pi), 0.78) * (1.0 - 0.18*t)
		pinnaLen := (0.06 + 0.30*env) * rng.rangef(0.94, 1.06)
		pinnaHW := (0.014 + 0.028*env) * (1.0 / math.Max(0.75, math.Sqrt(density)))

		for _, side := range []float64{-1.0, 1.0} {
			// Sweep slightly upward along frond, more swept near apex.
			upBias := 0.24 + 0.45*t
			dir := perp.mul(side).Add(tang.mul(upBias)).norm()
			tfgcDrawLeaf(buf, tfgcLeafSpec{
				origin:      orig,
				dir:         dir,
				length:      pinnaLen,
				halfWidth:   pinnaHW,
				curve:       -side * 0.012 * env,
				serrateFreq: 9.0,
				serrateAmp:  0.16,
				baseCol:     tfgcLerpRGB(pal.base, pal.tip, t*0.30).jitter(rng, 0.03),
				tipCol:      pal.tip.jitter(rng, 0.04),
				veinCol:     veinTint,
				depth:       0.40 + 0.45*t + (side+1)*0.02,
				seed:        rng.NextUint64(),
			})
			elements++
		}
	}

	// Small terminal tip leaflet.
	apexDir := tfgcQuadBezierDeriv(p0, p1, p2, 1.0).norm()
	tfgcDrawLeaf(buf, tfgcLeafSpec{
		origin:      p2,
		dir:         apexDir,
		length:      0.065,
		halfWidth:   0.016,
		serrateFreq: 5.0,
		serrateAmp:  0.10,
		baseCol:     tfgcLerpRGB(pal.base, pal.tip, 0.5),
		tipCol:      pal.tip,
		veinCol:     veinTint,
		depth:       0.88,
		seed:        rng.NextUint64(),
	})
	elements++

	return elements
}

// tfgcRenderGrass renders a dense game grass tuft springing from the bottom edge (y = H-1).
func tfgcRenderGrass(buf *tfgcBuffer, pal tfgcPalette, density float64, rng *tfgcRNG) int {
	blades := tfgcClampInt(int(math.Round(34.0*density)), 10, 72)
	aa := buf.pixelSize() * 1.3

	for i := 0; i < blades; i++ {
		layer := float64(i) / float64(blades) // 0=back, 1=front
		// Spread roots across bottom edge with slight center bias.
		uRoot := rng.rangef(0.14, 0.86)
		uRoot = 0.50 + (uRoot-0.50)*0.85
		root := tfgcVec2{uRoot, 1.0}

		// Natural outward fan + height variation.
		fan := (uRoot - 0.50) * rng.rangef(0.45, 0.95)
		height := rng.rangef(0.38, 0.90) * (0.85 + 0.20*(1.0-math.Abs(uRoot-0.5)*1.4))
		height = tfgcClamp01(height)
		if height < 0.30 {
			height = 0.30
		}
		lean := fan + rng.rangef(-0.14, 0.14)
		p1 := tfgcVec2{uRoot + lean*0.35, 1.0 - height*0.58}
		p2 := tfgcVec2{tfgcClamp01(uRoot + lean), math.Max(0.04, 1.0-height)}

		baseHalfW := rng.rangef(0.011, 0.022) * (1.0 - 0.18*layer)
		rootCol := tfgcLerpRGB(pal.stem, pal.base, 0.55).scale(0.75+0.30*layer).jitter(rng, 0.03)
		tipCol := pal.tip.scale(0.84+0.22*layer).jitter(rng, 0.05)

		tfgcDrawGrassBlade(buf, root, p1, p2, baseHalfW, aa, rootCol, tipCol, 0.25+0.65*layer)
	}
	return blades
}

func tfgcDrawGrassBlade(buf *tfgcBuffer, p0, p1, p2 tfgcVec2, baseHalfW, aa float64, rootCol, tipCol tfgcRGB, depth float64) {
	pts := tfgcSampleQuad(p0, p1, p2, 28)
	minX, minY := 1.0, 1.0
	maxX, maxY := 0.0, 0.0
	for _, p := range pts {
		if p.x < minX {
			minX = p.x
		}
		if p.x > maxX {
			maxX = p.x
		}
		if p.y < minY {
			minY = p.y
		}
		if p.y > maxY {
			maxY = p.y
		}
	}
	pad := baseHalfW + aa*2
	x0 := tfgcClampInt(int(math.Floor((minX-pad)*float64(buf.w))), 0, buf.w-1)
	x1 := tfgcClampInt(int(math.Ceil((maxX+pad)*float64(buf.w))), 0, buf.w-1)
	y0 := tfgcClampInt(int(math.Floor((minY-pad)*float64(buf.h))), 0, buf.h-1)
	y1 := tfgcClampInt(int(math.Ceil((maxY+pad)*float64(buf.h))), 0, buf.h-1)

	segCount := len(pts) - 1
	for py := y0; py <= y1; py++ {
		ny := (float64(py) + 0.5) / float64(buf.h)
		for px := x0; px <= x1; px++ {
			nx := (float64(px) + 0.5) / float64(buf.w)
			p := tfgcVec2{nx, ny}

			bestDist := 1e9
			bestT := 0.0
			bestSign := 0.0
			bestPerp := tfgcVec2{1, 0}
			bestTang := tfgcVec2{0, -1}

			for i := 0; i < segCount; i++ {
				a := pts[i]
				c := pts[i+1]
				ab := c.sub(a)
				lenSq := ab.x*ab.x + ab.y*ab.y
				if lenSq < 1e-12 {
					continue
				}
				ap := p.sub(a)
				t := tfgcClamp01((ap.x*ab.x + ap.y*ab.y) / lenSq)
				closest := a.Add(ab.mul(t))
				diff := p.sub(closest)
				d := diff.len()
				if d < bestDist {
					bestDist = d
					bestT = (float64(i) + t) / float64(segCount)
					tang := ab.norm()
					perp := tang.perp()
					bestTang = tang
					bestPerp = perp
					bestSign = diff.x*perp.x + diff.y*perp.y
				}
			}

			// Tapering blade profile: full at base, sharp needle point at tip.
			hw := baseHalfW * math.Pow(1.0-bestT, 0.85)
			if bestDist > hw+aa {
				continue
			}
			cov := 1.0 - tfgcSmoothstep(hw-aa*0.5, hw+aa*0.5, bestDist)
			if cov <= 0 {
				continue
			}

			uCross := bestSign / math.Max(hw, 1e-6)
			if uCross < -1 {
				uCross = -1
			} else if uCross > 1 {
				uCross = 1
			}
			// V-fold central crease on grass blade.
			fold := 0.40
			if uCross < 0 {
				fold = -0.40
			}
			curl := (bestT - 0.35) * 0.25
			nrm := tfgcVec3{
				x: bestPerp.x*fold + bestTang.x*curl,
				y: bestPerp.y*fold + bestTang.y*curl,
				z: 0.88,
			}.norm()

			creaseDark := 1.0 - 0.12*(1.0-math.Abs(uCross))
			col := tfgcLerpRGB(rootCol, tipCol, math.Pow(bestT, 0.78)).scale(creaseDark)
			trans := tfgcClamp01(0.28 + 0.58*bestT + 0.12*math.Abs(uCross))
			buf.blend(px, py, cov, col, nrm, trans, depth+0.03*(1.0-math.Abs(uCross)))
		}
	}
}

// tfgcRenderPine renders a conifer pine/spruce bough with woody shoots and radiating needle clusters.
func tfgcRenderPine(buf *tfgcBuffer, pal tfgcPalette, density float64, rng *tfgcRNG) int {
	elements := 0

	type shoot struct {
		p0, p1, p2 tfgcVec2
		r0, r1     float64
		needleLen  float64
		clusters   int
		depth      float64
	}

	p0 := tfgcVec2{0.50 + rng.rangef(-0.03, 0.03), 0.95}
	p1 := tfgcVec2{0.50 + rng.rangef(-0.06, 0.06), 0.50}
	p2 := tfgcVec2{0.50 + rng.rangef(-0.06, 0.06), 0.10}

	shoots := []shoot{
		{
			p0: p0, p1: p1, p2: p2,
			r0: 0.015, r1: 0.0055,
			needleLen: 0.16,
			clusters:  tfgcClampInt(int(math.Round(24.0*density)), 8, 48),
			depth:     0.45,
		},
	}

	sideShoots := tfgcClampInt(int(math.Round(3.0*density)), 2, 6)
	for i := 0; i < sideShoots; i++ {
		t := 0.20 + 0.55*(float64(i)/math.Max(1.0, float64(sideShoots-1)))
		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		orig := tfgcQuadBezier(p0, p1, p2, t)
		tang := tfgcQuadBezierDeriv(p0, p1, p2, t).norm()
		perp := tang.perp()
		dir := tang.mul(0.60).Add(perp.mul(side * 0.80)).norm()
		sLen := rng.rangef(0.20, 0.28) * (1.0 - 0.30*t)
		mid := orig.Add(dir.mul(sLen * 0.52))
		end := orig.Add(dir.mul(sLen))
		shoots = append(shoots, shoot{
			p0: orig, p1: mid, p2: end,
			r0: 0.0085, r1: 0.0038,
			needleLen: 0.125 * (1.0 - 0.20*t),
			clusters:  tfgcClampInt(int(math.Round(12.0*density)), 5, 24),
			depth:     0.38 + 0.15*t,
		})
	}

	aa := buf.pixelSize() * 1.2
	needleHalfW := math.Max(buf.pixelSize()*1.4, 0.0042)

	// Draw back needles, then woody shoots, then front needles for realistic 3D bough volume.
	for _, sh := range shoots {
		for pass := 0; pass < 2; pass++ {
			if pass == 1 {
				tfgcDrawStemCurve(buf, tfgcSampleQuad(sh.p0, sh.p1, sh.p2, 24), sh.r0, sh.r1, pal.stem, sh.depth+0.05, rng.NextUint64())
			}
			for c := 0; c < sh.clusters; c++ {
				t := 0.06 + 0.92*(float64(c)/math.Max(1.0, float64(sh.clusters-1)))
				orig := tfgcQuadBezier(sh.p0, sh.p1, sh.p2, t)
				tang := tfgcQuadBezierDeriv(sh.p0, sh.p1, sh.p2, t).norm()
				perp := tang.perp()

				taper := 1.0 - 0.42*t*t
				for _, side := range []float64{-1.0, 1.0} {
					// 2 needles per fascicle per pass.
					for k := 0; k < 2; k++ {
						spread := rng.rangef(0.55, 1.05)
						up := rng.rangef(0.35, 0.85) + 0.35*t
						dir := tang.mul(up).Add(perp.mul(side * spread)).norm()
						nLen := sh.needleLen * taper * rng.rangef(0.78, 1.16)
						end := orig.Add(dir.mul(nLen))
						mid := orig.Add(dir.mul(nLen * 0.5)).Add(perp.mul(side * rng.rangef(-0.012, 0.012)))

						baseCol := pal.base.scale(0.82+0.22*float64(pass)).jitter(rng, 0.04)
						tipCol := pal.tip.scale(0.86+0.18*float64(pass)).jitter(rng, 0.05)
						tfgcDrawPineNeedle(buf, orig, mid, end, needleHalfW, aa, baseCol, tipCol, sh.depth+0.10*float64(pass)+0.05*t)
						elements++
					}
				}
			}
		}
	}
	return elements
}

func tfgcDrawPineNeedle(buf *tfgcBuffer, p0, p1, p2 tfgcVec2, halfW, aa float64, baseCol, tipCol tfgcRGB, depth float64) {
	pts := tfgcSampleQuad(p0, p1, p2, 10)
	minX, minY := 1.0, 1.0
	maxX, maxY := 0.0, 0.0
	for _, p := range pts {
		if p.x < minX {
			minX = p.x
		}
		if p.x > maxX {
			maxX = p.x
		}
		if p.y < minY {
			minY = p.y
		}
		if p.y > maxY {
			maxY = p.y
		}
	}
	pad := halfW + aa*2
	x0 := tfgcClampInt(int(math.Floor((minX-pad)*float64(buf.w))), 0, buf.w-1)
	x1 := tfgcClampInt(int(math.Ceil((maxX+pad)*float64(buf.w))), 0, buf.w-1)
	y0 := tfgcClampInt(int(math.Floor((minY-pad)*float64(buf.h))), 0, buf.h-1)
	y1 := tfgcClampInt(int(math.Ceil((maxY+pad)*float64(buf.h))), 0, buf.h-1)

	segCount := len(pts) - 1
	for py := y0; py <= y1; py++ {
		ny := (float64(py) + 0.5) / float64(buf.h)
		for px := x0; px <= x1; px++ {
			nx := (float64(px) + 0.5) / float64(buf.w)
			p := tfgcVec2{nx, ny}

			bestDist := 1e9
			bestT := 0.0
			bestSign := 0.0
			bestPerp := tfgcVec2{1, 0}

			for i := 0; i < segCount; i++ {
				a := pts[i]
				c := pts[i+1]
				ab := c.sub(a)
				lenSq := ab.x*ab.x + ab.y*ab.y
				if lenSq < 1e-12 {
					continue
				}
				ap := p.sub(a)
				t := tfgcClamp01((ap.x*ab.x + ap.y*ab.y) / lenSq)
				closest := a.Add(ab.mul(t))
				diff := p.sub(closest)
				d := diff.len()
				if d < bestDist {
					bestDist = d
					bestT = (float64(i) + t) / float64(segCount)
					perp := ab.norm().perp()
					bestPerp = perp
					bestSign = diff.x*perp.x + diff.y*perp.y
				}
			}

			r := halfW * (1.0 - 0.55*bestT)
			if bestDist > r+aa {
				continue
			}
			cov := 1.0 - tfgcSmoothstep(r-aa*0.5, r+aa*0.5, bestDist)
			if cov <= 0 {
				continue
			}

			uCross := bestSign / math.Max(r, 1e-6)
			if uCross < -1 {
				uCross = -1
			} else if uCross > 1 {
				uCross = 1
			}
			cylZ := math.Sqrt(math.Max(0.1, 1.0-uCross*uCross))
			nrm := tfgcVec3{
				x: bestPerp.x * uCross * 0.72,
				y: bestPerp.y * uCross * 0.72,
				z: cylZ,
			}.norm()

			col := tfgcLerpRGB(baseCol, tipCol, bestT).scale(0.84 + 0.22*cylZ)
			trans := tfgcClamp01(0.22 + 0.36*bestT)
			buf.blend(px, py, cov, col, nrm, trans, depth+0.02*cylZ)
		}
	}
}

// tfgcRenderVine renders a trailing hanging ivy/vine stem with heart/lobed leaves along a sinuous path.
func tfgcRenderVine(buf *tfgcBuffer, pal tfgcPalette, density float64, rng *tfgcRNG) int {
	elements := 0

	sway := rng.rangef(0.14, 0.22)
	if rng.Float64() < 0.5 {
		sway = -sway
	}
	p0 := tfgcVec2{0.50 - sway*0.3, 0.03}
	p1 := tfgcVec2{0.50 + sway, 0.34}
	p2 := tfgcVec2{0.50 - sway, 0.68}
	p3 := tfgcVec2{0.50 + sway*0.35, 0.95}

	vinePts := tfgcSampleCubic(p0, p1, p2, p3, 56)
	tfgcDrawStemCurve(buf, vinePts, 0.011, 0.0045, pal.stem, 0.30, rng.NextUint64())

	veinTint := tfgcLerpRGB(pal.tip, tfgcRGB{0.88, 0.95, 0.65}, 0.42)
	leafCount := tfgcClampInt(int(math.Round(13.0*density)), 5, 28)

	for i := 0; i < leafCount; i++ {
		t := 0.08 + 0.86*(float64(i)/math.Max(1.0, float64(leafCount-1)))
		orig := tfgcCubicBezier(p0, p1, p2, p3, t)
		tang := tfgcCubicBezierDeriv(p0, p1, p2, p3, t).norm()
		perp := tang.perp()

		side := 1.0
		if i%2 == 1 {
			side = -1.0
		}
		// Ivy leaves hang downward and outward from the trailing stem.
		outDir := perp.mul(side * rng.rangef(0.65, 0.95)).Add(tfgcVec2{0, 0.55}).norm()
		petioleLen := rng.rangef(0.028, 0.048)
		petioleEnd := orig.Add(outDir.mul(petioleLen))
		tfgcDrawStemCurve(buf, []tfgcVec2{orig, petioleEnd}, 0.0036, 0.0024, pal.stem, 0.34, rng.NextUint64())

		leafDir := outDir.mul(0.72).Add(tfgcVec2{0, 0.52}).norm()
		sizeScale := (1.0 - 0.32*t) * rng.rangef(0.84, 1.15)
		tfgcDrawLeaf(buf, tfgcLeafSpec{
			origin:    petioleEnd,
			dir:       leafDir,
			length:    0.165 * sizeScale,
			halfWidth: 0.095 * sizeScale,
			curve:     side * rng.rangef(-0.012, 0.012),
			lobed:     true,
			baseCol:   pal.base.jitter(rng, 0.045),
			tipCol:    pal.tip.jitter(rng, 0.055),
			veinCol:   veinTint,
			depth:     0.42 + 0.45*t,
			seed:      rng.NextUint64(),
		})
		elements++
	}

	// Terminal trailing leaf at the bottom tip.
	tipDir := tfgcCubicBezierDeriv(p0, p1, p2, p3, 1.0).norm()
	tfgcDrawLeaf(buf, tfgcLeafSpec{
		origin:    p3,
		dir:       tipDir,
		length:    0.10,
		halfWidth: 0.058,
		lobed:     true,
		baseCol:   pal.base.jitter(rng, 0.03),
		tipCol:    pal.tip.jitter(rng, 0.04),
		veinCol:   veinTint,
		depth:     0.90,
		seed:      rng.NextUint64(),
	})
	elements++

	return elements
}

func tfgcSampleQuad(p0, p1, p2 tfgcVec2, steps int) []tfgcVec2 {
	pts := make([]tfgcVec2, steps+1)
	for i := 0; i <= steps; i++ {
		pts[i] = tfgcQuadBezier(p0, p1, p2, float64(i)/float64(steps))
	}
	return pts
}

func tfgcSampleCubic(p0, p1, p2, p3 tfgcVec2, steps int) []tfgcVec2 {
	pts := make([]tfgcVec2, steps+1)
	for i := 0; i <= steps; i++ {
		pts[i] = tfgcCubicBezier(p0, p1, p2, p3, float64(i)/float64(steps))
	}
	return pts
}
