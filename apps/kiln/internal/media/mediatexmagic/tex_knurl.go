package mediatexmagic

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TexKnurlPattern names a procedural hard-surface grip, carbon-fiber, or grille pattern.
type TexKnurlPattern string

const (
	TexKnurlDiamond TexKnurlPattern = "diamond"
	TexKnurlCarbon  TexKnurlPattern = "carbon"
	TexKnurlStipple TexKnurlPattern = "stipple"
	TexKnurlGrille  TexKnurlPattern = "grille"
	TexKnurlTread   TexKnurlPattern = "tread"
)

// TexKnurlPreset names a built-in tactical and hard-surface material color palette.
type TexKnurlPreset string

const (
	TexKnurlGunmetal      TexKnurlPreset = "gunmetal"
	TexKnurlCarbonBlack   TexKnurlPreset = "carbon-black"
	TexKnurlPolymerFDE    TexKnurlPreset = "polymer-fde"
	TexKnurlAnodizedRed   TexKnurlPreset = "anodized-red"
	TexKnurlBrassMachined TexKnurlPreset = "brass-machined"
	TexKnurlRubberMatte   TexKnurlPreset = "rubber-matte"
)

const (
	DefaultTexKnurlWidth   = 512
	DefaultTexKnurlHeight  = 512
	MinTexKnurlDim         = 16
	MaxTexKnurlDim         = 4096
	DefaultTexKnurlPattern = TexKnurlDiamond
	DefaultTexKnurlPreset  = TexKnurlGunmetal
	DefaultTexKnurlScale   = 16
	MinTexKnurlScale       = 2
	MaxTexKnurlScale       = 128
	DefaultTexKnurlDepth   = 0.75
	MinTexKnurlDepth       = 0.05
	MaxTexKnurlDepth       = 1.0
	DefaultTexKnurlSeed    = int64(1)
)

// ListTexKnurlPatterns returns all supported knurling and grip patterns in canonical order.
func ListTexKnurlPatterns() []string {
	return []string{
		string(TexKnurlDiamond),
		string(TexKnurlCarbon),
		string(TexKnurlStipple),
		string(TexKnurlGrille),
		string(TexKnurlTread),
	}
}

// ParseTexKnurlPattern validates and normalizes a knurl pattern name.
func ParseTexKnurlPattern(raw string) (TexKnurlPattern, error) {
	p := TexKnurlPattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexKnurlDiamond, TexKnurlCarbon, TexKnurlStipple, TexKnurlGrille, TexKnurlTread:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex knurl pattern %q (want %s)", raw, strings.Join(ListTexKnurlPatterns(), ", "))
	}
}

// ListTexKnurlPresets returns all supported material color presets in canonical order.
func ListTexKnurlPresets() []string {
	return []string{
		string(TexKnurlGunmetal),
		string(TexKnurlCarbonBlack),
		string(TexKnurlPolymerFDE),
		string(TexKnurlAnodizedRed),
		string(TexKnurlBrassMachined),
		string(TexKnurlRubberMatte),
	}
}

// ParseTexKnurlPreset validates and normalizes a knurl material preset name.
func ParseTexKnurlPreset(raw string) (TexKnurlPreset, error) {
	p := TexKnurlPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexKnurlGunmetal, TexKnurlCarbonBlack, TexKnurlPolymerFDE, TexKnurlAnodizedRed, TexKnurlBrassMachined, TexKnurlRubberMatte:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex knurl preset %q (want %s)", raw, strings.Join(ListTexKnurlPresets(), ", "))
	}
}

// TexKnurlOptions configures GenerateTexKnurl and GenerateTexKnurlFile.
type TexKnurlOptions struct {
	Width     int
	Height    int
	Pattern   TexKnurlPattern
	Preset    TexKnurlPreset
	Scale     int
	Depth     float64
	HeightMap bool
	Seed      int64
}

// DefaultTexKnurlOptions returns TexKnurlOptions populated with defaults.
func DefaultTexKnurlOptions() TexKnurlOptions {
	return TexKnurlOptions{
		Width:     DefaultTexKnurlWidth,
		Height:    DefaultTexKnurlHeight,
		Pattern:   DefaultTexKnurlPattern,
		Preset:    DefaultTexKnurlPreset,
		Scale:     DefaultTexKnurlScale,
		Depth:     DefaultTexKnurlDepth,
		HeightMap: false,
		Seed:      DefaultTexKnurlSeed,
	}
}

// TexKnurlReport summarizes a generated procedural knurling/grip texture.
type TexKnurlReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Pattern          string  `json:"pattern"`
	Preset           string  `json:"preset"`
	Scale            int     `json:"scale"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tknrPalette struct {
	base      [3]float64
	highlight [3]float64
	cavity    [3]float64
	sheen     [3]float64
}

type tknrParams struct {
	width     int
	height    int
	pattern   TexKnurlPattern
	preset    TexKnurlPreset
	scale     int
	depth     float64
	heightMap bool
	seed      int64
	palette   tknrPalette
}

// GenerateTexKnurl synthesizes a strictly seamless procedural tactical grip knurling,
// carbon-fiber weave, stippling, speaker grille, or rubber tread texture (or a
// grayscale height/bump map when HeightMap is true).
func GenerateTexKnurl(opts TexKnurlOptions) (*image.NRGBA, TexKnurlReport, error) {
	p, err := tknrResolveParams(opts)
	if err != nil {
		return nil, TexKnurlReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)
	lumaSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			rgb := tknrEval(p, u, v)

			var r8, g8, b8 uint8
			if p.heightMap {
				gray := tknrQuantizeU8(rgb[0])
				r8, g8, b8 = gray, gray, gray
			} else {
				r8 = tknrQuantizeU8(rgb[0])
				g8 = tknrQuantizeU8(rgb[1])
				b8 = tknrQuantizeU8(rgb[2])
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			lumaSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	totalPx := float64(p.width * p.height)
	hDiff, vDiff := tknrSeamMAE(img)

	report := TexKnurlReport{
		Width:            p.width,
		Height:           p.height,
		Pattern:          string(p.pattern),
		Preset:           string(p.preset),
		Scale:            p.scale,
		HeightMap:        p.heightMap,
		MeanLuminance:    tknrRound6(lumaSum / totalPx),
		SeamlessEdgeDiff: tknrRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexKnurlFile generates a procedural knurl/grip texture and writes it atomically as PNG.
func GenerateTexKnurlFile(outPath string, opts TexKnurlOptions) (TexKnurlReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexKnurlReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexKnurl(opts)
	if err != nil {
		return TexKnurlReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexKnurlReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexKnurlReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tknrResolveParams(opts TexKnurlOptions) (tknrParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexKnurlWidth
	}
	if w < MinTexKnurlDim || w > MaxTexKnurlDim {
		return tknrParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexKnurlDim, MaxTexKnurlDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexKnurlHeight
	}
	if h < MinTexKnurlDim || h > MaxTexKnurlDim {
		return tknrParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexKnurlDim, MaxTexKnurlDim, h)
	}

	pattern := opts.Pattern
	if strings.TrimSpace(string(pattern)) == "" {
		pattern = DefaultTexKnurlPattern
	}
	pattern, err := ParseTexKnurlPattern(string(pattern))
	if err != nil {
		return tknrParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexKnurlPreset
	}
	preset, err = ParseTexKnurlPreset(string(preset))
	if err != nil {
		return tknrParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexKnurlScale
	}
	if scale < MinTexKnurlScale || scale > MaxTexKnurlScale {
		return tknrParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexKnurlScale, MaxTexKnurlScale, scale)
	}

	depth := opts.Depth
	if depth == 0 {
		depth = DefaultTexKnurlDepth
	}
	if math.IsNaN(depth) || math.IsInf(depth, 0) || depth < MinTexKnurlDepth || depth > MaxTexKnurlDepth {
		return tknrParams{}, fmt.Errorf("media: depth must be between %g and %g, got %v", MinTexKnurlDepth, MaxTexKnurlDepth, depth)
	}

	return tknrParams{
		width:     w,
		height:    h,
		pattern:   pattern,
		preset:    preset,
		scale:     scale,
		depth:     depth,
		heightMap: opts.HeightMap,
		seed:      opts.Seed,
		palette:   tknrPresetPalette(preset),
	}, nil
}

func tknrPresetPalette(preset TexKnurlPreset) tknrPalette {
	var baseHex, hiHex, cavHex, sheenHex string
	switch preset {
	case TexKnurlCarbonBlack:
		baseHex, hiHex, cavHex, sheenHex = "#23262c", "#58606d", "#0c0e11", "#7e8899"
	case TexKnurlPolymerFDE:
		baseHex, hiHex, cavHex, sheenHex = "#8d7b60", "#b5a386", "#3d3325", "#c4b397"
	case TexKnurlAnodizedRed:
		baseHex, hiHex, cavHex, sheenHex = "#9e2428", "#d94c52", "#3b0c0e", "#f07d82"
	case TexKnurlBrassMachined:
		baseHex, hiHex, cavHex, sheenHex = "#bfa048", "#ebd282", "#4a3b14", "#f7e4a6"
	case TexKnurlRubberMatte:
		baseHex, hiHex, cavHex, sheenHex = "#2b2d30", "#474a4f", "#111214", "#5a5e64"
	default: // TexKnurlGunmetal
		baseHex, hiHex, cavHex, sheenHex = "#444b54", "#798492", "#16191e", "#94a1b0"
	}
	return tknrPalette{
		base:      tknrMustHexRGB(baseHex),
		highlight: tknrMustHexRGB(hiHex),
		cavity:    tknrMustHexRGB(cavHex),
		sheen:     tknrMustHexRGB(sheenHex),
	}
}

func tknrEval(p tknrParams, u, v float64) [3]float64 {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	switch p.pattern {
	case TexKnurlCarbon:
		return tknrEvalCarbon(p, u, v)
	case TexKnurlStipple:
		return tknrEvalStipple(p, u, v)
	case TexKnurlGrille:
		return tknrEvalGrille(p, u, v)
	case TexKnurlTread:
		return tknrEvalTread(p, u, v)
	default: // TexKnurlDiamond
		return tknrEvalDiamond(p, u, v)
	}
}

// tknrEvalDiamond synthesizes classic 45-degree machined pyramidal diamond knurling.
func tknrEvalDiamond(p tknrParams, u, v float64) [3]float64 {
	n := float64(p.scale)
	a := (u + v) * n
	b := (u - v) * n
	fa := a - math.Floor(a)
	fb := b - math.Floor(b)

	// Triangle waves along the two 45-degree cutting axes (0 at V-groove, 1 at crest).
	da := 1.0 - 2.0*math.Abs(fa-0.5)
	db := 1.0 - 2.0*math.Abs(fb-0.5)
	pyr := math.Min(da, db)

	// Machined flat-top plateau on each diamond crown and crisp V-groove valley.
	crown := tknrSmoothstep(0.06, 0.86, pyr)
	groove := 1.0 - tknrSmoothstep(0.0, 0.22, pyr)

	// Directional facet catch-light distinguishing the 4 beveled faces of each pyramid.
	facetA := tknrSmoothstep(0.45, 0.55, fa)
	facetB := tknrSmoothstep(0.45, 0.55, fb)
	var facetLit float64
	if da < db {
		facetLit = tknrLerp(0.85, 0.25, facetA)
	} else {
		facetLit = tknrLerp(0.75, 0.18, facetB)
	}
	plateau := tknrSmoothstep(0.78, 0.90, pyr)
	facetLit = tknrLerp(facetLit, 0.95, plateau)

	grain := tknrPeriodicFBM(u, v, p.scale*2, p.scale*2, 3, p.seed+101)

	if p.heightMap {
		h := 0.50 + (crown-0.50)*0.90*p.depth + 0.025*grain
		h = tknrClamp01(h)
		return [3]float64{h, h, h}
	}

	hiMask := tknrClamp01(facetLit * (0.25 + 0.75*crown) * (0.35 + 0.65*p.depth))
	cavMask := tknrClamp01((groove*0.85 + (1.0-crown)*0.45) * p.depth)
	sheenMask := tknrClamp01(plateau * 0.55 * p.depth)
	return tknrShadeSurface(p.palette, hiMask, cavMask, sheenMask, grain*0.08)
}

// tknrEvalCarbon synthesizes a strictly periodic 2x2 diagonal twill carbon-fiber weave
// with directional anisotropic filament sheen bands.
func tknrEvalCarbon(p tknrParams, u, v float64) [3]float64 {
	// Round cell count up to a multiple of 4 so the 2x2 twill phase wraps seamlessly.
	cells := tknrMaxInt(4, ((p.scale+3)/4)*4)
	fx := u * float64(cells)
	fy := v * float64(cells)
	colRaw := int(math.Floor(fx))
	rowRaw := int(math.Floor(fy))
	col := tknrMod(colRaw, cells)
	row := tknrMod(rowRaw, cells)
	lx := fx - float64(colRaw)
	ly := fy - float64(rowRaw)

	phase := (col + row) & 3
	grain := tknrPeriodicFBM(u, v, cells, cells, 2, p.seed+211)

	var cross, arch, filaments, sheenDir float64
	if phase < 2 {
		// Horizontal warp tow passing over two weft tows.
		cross = math.Sin(math.Pi * ly)
		tAlong := (float64(phase) + lx) * 0.5
		arch = math.Sin(math.Pi * tAlong)
		filaments = 0.5 + 0.5*math.Cos(2.0*math.Pi*ly*6.0+0.35*grain)
		sheenDir = 0.92
	} else {
		// Vertical weft tow passing over two warp tows.
		cross = math.Sin(math.Pi * lx)
		tAlong := (float64(phase-2) + ly) * 0.5
		arch = math.Sin(math.Pi * tAlong)
		filaments = 0.5 + 0.5*math.Cos(2.0*math.Pi*lx*6.0+0.35*grain)
		sheenDir = 0.42
	}

	towProfile := math.Pow(tknrClamp01(cross), 0.55) * math.Pow(tknrClamp01(arch), 0.45)
	gap := 1.0 - tknrSmoothstep(0.08, 0.34, towProfile)
	anisoSheen := math.Pow(tknrClamp01(arch), 1.6) * math.Pow(tknrClamp01(cross), 0.7) * sheenDir * (0.70 + 0.30*filaments)

	if p.heightMap {
		h := 0.50 + (towProfile-0.45)*0.88*p.depth + 0.04*filaments*towProfile + 0.02*grain
		h = tknrClamp01(h)
		return [3]float64{h, h, h}
	}

	hiMask := tknrClamp01(towProfile*0.45 + anisoSheen*0.75)
	cavMask := tknrClamp01((gap*0.92 + (1.0-towProfile)*0.40) * p.depth)
	sheenMask := tknrClamp01(anisoSheen * (0.45 + 0.55*p.depth))
	return tknrShadeSurface(p.palette, hiMask, cavMask, sheenMask, (filaments-0.5)*0.07+grain*0.04)
}

// tknrEvalStipple synthesizes periodic jittered micro-dimpled polymer gun-grip stippling.
func tknrEvalStipple(p tknrParams, u, v float64) [3]float64 {
	n := p.scale
	gx := u * float64(n)
	gy := v * float64(n)
	baseIx := int(math.Floor(gx))
	baseIy := int(math.Floor(gy))

	minNormD := 1e9
	var bestDx, bestDy float64

	for dy := -1; dy <= 1; dy++ {
		iy := baseIy + dy
		wy := tknrMod(iy, n)
		for dx := -1; dx <= 1; dx++ {
			ix := baseIx + dx
			wx := tknrMod(ix, n)

			jx := 0.16 + 0.68*tknrHash2F(wx, wy, p.seed+307)
			jy := 0.16 + 0.68*tknrHash2F(wx, wy, p.seed+409)
			rad := 0.30 + 0.14*tknrHash2F(wx, wy, p.seed+521)

			ddx := gx - (float64(ix) + jx)
			ddy := gy - (float64(iy) + jy)
			normD := math.Hypot(ddx, ddy) / rad
			if normD < minNormD {
				minNormD = normD
				bestDx = ddx / rad
				bestDy = ddy / rad
			}
		}
	}

	// Recessed circular crater dimple surrounded by a slightly raised melted-polymer rim.
	crater := 1.0 - tknrSmoothstep(0.15, 0.85, minNormD)
	rim := tknrSmoothstep(0.62, 0.88, minNormD) * (1.0 - tknrSmoothstep(0.88, 1.18, minNormD))
	slopeLit := tknrClamp01(0.5 + 0.5*(bestDx*0.7071+bestDy*0.7071))

	grain := tknrPeriodicFBM(u, v, n*2, n*2, 3, p.seed+613)

	if p.heightMap {
		h := 0.62 - 0.54*crater*p.depth + 0.24*rim*p.depth + 0.04*grain
		h = tknrClamp01(h)
		return [3]float64{h, h, h}
	}

	hiMask := tknrClamp01(0.22 + 0.58*rim + 0.25*slopeLit*rim)
	cavMask := tknrClamp01((0.92*crater + 0.15*(1.0-slopeLit)*crater) * p.depth)
	sheenMask := tknrClamp01(rim * 0.35 * slopeLit)
	return tknrShadeSurface(p.palette, hiMask, cavMask, sheenMask, grain*0.09)
}

// tknrEvalGrille synthesizes a hexagonal-packed circular perforated speaker/ventilation grille
// with chamfered beveled rims.
func tknrEvalGrille(p tknrParams, u, v float64) [3]float64 {
	nx := p.scale
	// Even row count guarantees the 0.5-column hex stagger wraps seamlessly across v=0/1.
	nyPairs := tknrMaxInt(1, int(math.Round(float64(nx)/math.Sqrt(3.0))))
	ny := 2 * nyPairs
	aspect := float64(nx) / float64(ny)

	gx := u * float64(nx)
	gy := v * float64(ny)
	baseIx := int(math.Floor(gx))
	baseIy := int(math.Floor(gy))

	minD := 1e9
	var bestDx, bestDy float64

	for dy := -1; dy <= 1; dy++ {
		iy := baseIy + dy
		rowMod := tknrMod(iy, ny)
		rowOffset := 0.5 * float64(rowMod&1)
		for dx := -1; dx <= 1; dx++ {
			ix := baseIx + dx
			ddx := gx - (float64(ix) + rowOffset)
			ddy := (gy - float64(iy)) * aspect
			d := math.Hypot(ddx, ddy)
			if d < minD {
				minD = d
				bestDx = ddx
				bestDy = ddy
			}
		}
	}

	const holeR = 0.30
	const bevelR = 0.39
	holeMask := 1.0 - tknrSmoothstep(holeR-0.02, holeR+0.015, minD)
	bevelMask := tknrSmoothstep(holeR-0.01, holeR+0.02, minD) * (1.0 - tknrSmoothstep(bevelR-0.02, bevelR+0.02, minD))
	webMask := tknrSmoothstep(holeR, bevelR, minD)

	// Directional inner-bevel specular catch-light.
	bevelLit := 0.5
	if minD > 1e-6 {
		bevelLit = tknrClamp01(0.5 + 0.5*((bestDx*0.7071+bestDy*0.7071)/minD))
	}

	grain := tknrPeriodicFBM(u, v, nx, ny*2, 3, p.seed+719)

	if p.heightMap {
		webH := 0.52 + 0.38*p.depth + 0.03*grain
		bevelH := 0.52 + 0.10*p.depth
		holeH := 0.52 - 0.48*p.depth
		h := tknrLerp(bevelH, webH, webMask)
		h = tknrLerp(h, holeH, holeMask)
		h = tknrClamp01(h)
		return [3]float64{h, h, h}
	}

	hiMask := tknrClamp01(0.35*webMask + 0.65*bevelMask*bevelLit)
	cavMask := tknrClamp01((0.96*holeMask + 0.38*bevelMask*(1.0-bevelLit)) * p.depth)
	sheenMask := tknrClamp01(bevelMask * bevelLit * 0.65)
	col := tknrShadeSurface(p.palette, hiMask, cavMask, sheenMask, grain*0.06)

	// Deepen perforated speaker hole interiors according to relief depth.
	dark := 1.0 - 0.80*holeMask*p.depth
	col[0] = tknrClamp01(col[0] * dark)
	col[1] = tknrClamp01(col[1] * dark)
	col[2] = tknrClamp01(col[2] * dark)
	return col
}

// tknrEvalTread synthesizes heavy-duty interlocking chevron rubber tire / boot-sole lug blocks.
func tknrEvalTread(p tknrParams, u, v float64) [3]float64 {
	nx := p.scale
	ny := p.scale

	fx := u * float64(nx)
	lx := fx - math.Floor(fx)

	// Periodic triangle-wave chevron offset along v keeps left/right edges strictly seamless.
	chevron := 0.40 * (1.0 - 2.0*math.Abs(lx-0.5))
	fy := v*float64(ny) + chevron
	ly := fy - math.Floor(fy)

	// Distance to primary longitudinal, center-rib, and transverse drainage channels.
	distEdgeX := math.Min(lx, 1.0-lx)
	distMidX := math.Abs(lx - 0.5)
	distX := math.Min(distEdgeX, distMidX)
	distY := math.Min(ly, 1.0-ly)

	// Narrow traction sipe cut across the center of each raised lug block.
	sipeDist := math.Abs(ly - 0.5)
	sipe := 1.0 - tknrSmoothstep(0.025, 0.06, sipeDist)

	lugX := tknrSmoothstep(0.055, 0.135, distX)
	lugY := tknrSmoothstep(0.08, 0.18, distY)
	lug := lugX * lugY
	bevel := lug * (1.0 - tknrSmoothstep(0.135, 0.22, math.Min(distX, distY)))

	// Effective lug height with central traction sipe notch.
	raised := tknrClamp01(lug * (1.0 - 0.45*sipe))
	groove := 1.0 - raised

	grain := tknrPeriodicFBM(u, v, nx*2, ny*2, 3, p.seed+823)

	if p.heightMap {
		h := 0.50 + (raised-0.45)*0.90*p.depth + 0.03*grain
		h = tknrClamp01(h)
		return [3]float64{h, h, h}
	}

	hiMask := tknrClamp01(0.32*raised + 0.45*bevel)
	cavMask := tknrClamp01((groove*0.90 + sipe*0.55*lug) * p.depth)
	sheenMask := tknrClamp01(bevel * 0.30)
	return tknrShadeSurface(p.palette, hiMask, cavMask, sheenMask, grain*0.08)
}

func tknrShadeSurface(pal tknrPalette, hiMask, cavMask, sheenMask, grainMod float64) [3]float64 {
	r := tknrLerp(pal.base[0], pal.highlight[0], hiMask*0.75)
	g := tknrLerp(pal.base[1], pal.highlight[1], hiMask*0.75)
	b := tknrLerp(pal.base[2], pal.highlight[2], hiMask*0.75)

	mod := 1.0 + grainMod
	r *= mod
	g *= mod
	b *= mod

	r = tknrLerp(r, pal.sheen[0], sheenMask*0.55)
	g = tknrLerp(g, pal.sheen[1], sheenMask*0.55)
	b = tknrLerp(b, pal.sheen[2], sheenMask*0.55)

	r = tknrLerp(r, pal.cavity[0], cavMask*0.88)
	g = tknrLerp(g, pal.cavity[1], cavMask*0.88)
	b = tknrLerp(b, pal.cavity[2], cavMask*0.88)

	return [3]float64{
		tknrClamp01(r),
		tknrClamp01(g),
		tknrClamp01(b),
	}
}

func tknrSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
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

func tknrPeriodicFBM(u, v float64, baseFreqX, baseFreqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := baseFreqX
	fy := baseFreqY
	for i := range octaves {
		n := tknrPeriodicNoise(u, v, fx, fy, seed+int64(i)*997)
		sum += (n*2.0 - 1.0) * amp
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tknrPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := tknrMod(ix0, freqX)
	x1 := tknrMod(ix0+1, freqX)
	y0 := tknrMod(iy0, freqY)
	y1 := tknrMod(iy0+1, freqY)

	v00 := tknrHash2F(x0, y0, seed)
	v10 := tknrHash2F(x1, y0, seed)
	v01 := tknrHash2F(x0, y1, seed)
	v11 := tknrHash2F(x1, y1, seed)

	nx0 := tknrLerp(v00, v10, sx)
	nx1 := tknrLerp(v01, v11, sx)
	return tknrLerp(nx0, nx1, sy)
}

func tknrHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc909) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tknrMustHexRGB(s string) [3]float64 {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, _ := strconv.ParseUint(raw, 16, 32)
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}
}

func tknrSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tknrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tknrMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tknrMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tknrClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tknrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tknrQuantizeU8(v float64) uint8 {
	q := math.Round(tknrClamp01(v) * 255.0)
	if q < 0 {
		return 0
	}
	if q > 255 {
		return 255
	}
	return uint8(q)
}

func tknrRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
