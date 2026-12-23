package mediaexr

import (
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
)

// TexCamoPattern names a procedural seamless camouflage pattern style.
type TexCamoPattern string

const (
	TexCamoWoodland TexCamoPattern = "woodland"
	TexCamoDigital  TexCamoPattern = "digital"
	TexCamoSplinter TexCamoPattern = "splinter"
	TexCamoTiger    TexCamoPattern = "tiger"
	TexCamoHex      TexCamoPattern = "hex"
)

// TexCamoPalette names a 4-color tactical or sci-fi camouflage color palette.
type TexCamoPalette string

const (
	TexCamoPaletteWoodland TexCamoPalette = "woodland"
	TexCamoPaletteDesert   TexCamoPalette = "desert"
	TexCamoPaletteArctic   TexCamoPalette = "arctic"
	TexCamoPaletteUrban    TexCamoPalette = "urban"
	TexCamoPaletteNaval    TexCamoPalette = "naval"
	TexCamoPaletteCyber    TexCamoPalette = "cyber"
)

const (
	DefaultTexCamoPattern   = TexCamoWoodland
	DefaultTexCamoPalette   = TexCamoPaletteWoodland
	DefaultTexCamoWidth     = 512
	DefaultTexCamoHeight    = 512
	MinTexCamoDim           = 16
	MaxTexCamoDim           = 4096
	DefaultTexCamoScale     = 4
	MinTexCamoScale         = 1
	MaxTexCamoScale         = 32
	DefaultTexCamoSharpness = 1.0
	MinTexCamoSharpness     = 0.0
	MaxTexCamoSharpness     = 1.0
	DefaultTexCamoGrain     = 0.0
	MinTexCamoGrain         = 0.0
	MaxTexCamoGrain         = 0.5
	DefaultTexCamoSeed      = int64(1)
)

const tcamTwoPi = 2.0 * math.Pi

// ListTexCamoPatterns returns all supported texcamo pattern names in canonical order.
func ListTexCamoPatterns() []string {
	return []string{
		string(TexCamoWoodland),
		string(TexCamoDigital),
		string(TexCamoSplinter),
		string(TexCamoTiger),
		string(TexCamoHex),
	}
}

// ParseTexCamoPattern validates and normalizes a texcamo pattern name.
func ParseTexCamoPattern(raw string) (TexCamoPattern, error) {
	p := TexCamoPattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexCamoWoodland, TexCamoDigital, TexCamoSplinter, TexCamoTiger, TexCamoHex:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex camo pattern %q (want %s)", raw, strings.Join(ListTexCamoPatterns(), ", "))
	}
}

// ListTexCamoPalettes returns all supported texcamo palette names in canonical order.
func ListTexCamoPalettes() []string {
	return []string{
		string(TexCamoPaletteWoodland),
		string(TexCamoPaletteDesert),
		string(TexCamoPaletteArctic),
		string(TexCamoPaletteUrban),
		string(TexCamoPaletteNaval),
		string(TexCamoPaletteCyber),
	}
}

// ParseTexCamoPalette validates and normalizes a texcamo palette name.
func ParseTexCamoPalette(raw string) (TexCamoPalette, error) {
	p := TexCamoPalette(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexCamoPaletteWoodland, TexCamoPaletteDesert, TexCamoPaletteArctic,
		TexCamoPaletteUrban, TexCamoPaletteNaval, TexCamoPaletteCyber:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex camo palette %q (want %s)", raw, strings.Join(ListTexCamoPalettes(), ", "))
	}
}

// TexCamoOptions configures GenerateTexCamo and GenerateTexCamoFile.
// Zero-value fields use defaults; set SharpnessSet to explicitly pass Sharpness=0.
type TexCamoOptions struct {
	Width        int
	Height       int
	Pattern      TexCamoPattern
	Palette      TexCamoPalette
	Scale        int
	Sharpness    float64
	SharpnessSet bool
	Grain        float64
	Seed         int64
}

// DefaultTexCamoOptions returns TexCamoOptions populated with defaults.
func DefaultTexCamoOptions() TexCamoOptions {
	return TexCamoOptions{
		Width:        DefaultTexCamoWidth,
		Height:       DefaultTexCamoHeight,
		Pattern:      DefaultTexCamoPattern,
		Palette:      DefaultTexCamoPalette,
		Scale:        DefaultTexCamoScale,
		Sharpness:    DefaultTexCamoSharpness,
		SharpnessSet: true,
		Grain:        DefaultTexCamoGrain,
		Seed:         DefaultTexCamoSeed,
	}
}

// TexCamoReport summarizes a generated seamless camouflage texture.
type TexCamoReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Pattern          string  `json:"pattern"`
	Palette          string  `json:"palette"`
	Scale            int     `json:"scale"`
	UniqueColors     int     `json:"uniqueColors"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcamParams struct {
	width     int
	height    int
	pattern   TexCamoPattern
	palette   TexCamoPalette
	colors    [4][3]float64
	darkIdx   int
	scale     int
	sharpness float64
	grain     float64
	seed      int64
}

// GenerateTexCamo synthesizes a strictly 2D-periodic seamless tileable camouflage texture.
func GenerateTexCamo(opts TexCamoOptions) (*image.NRGBA, TexCamoReport, error) {
	p, err := tcamResolve(opts)
	if err != nil {
		return nil, TexCamoReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)
	seen := make(map[uint32]struct{}, 16)

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW

			var rgb [3]float64
			switch p.pattern {
			case TexCamoDigital:
				rgb = tcamEvalDigital(u, v, p)
			case TexCamoSplinter:
				rgb = tcamEvalSplinter(u, v, p)
			case TexCamoTiger:
				rgb = tcamEvalTiger(u, v, p)
			case TexCamoHex:
				rgb = tcamEvalHex(u, v, p)
			default: // TexCamoWoodland
				rgb = tcamEvalWoodland(u, v, p)
			}

			if p.grain > 0 {
				delta := (tcamHash2F(x, y, p.seed+99991) - 0.5) * p.grain
				rgb[0] = tcamClamp01(rgb[0] + delta)
				rgb[1] = tcamClamp01(rgb[1] + delta)
				rgb[2] = tcamClamp01(rgb[2] + delta)
			}

			r := tcamQuantizeU8(rgb[0])
			g := tcamQuantizeU8(rgb[1])
			b := tcamQuantizeU8(rgb[2])

			o := rowOff + x*4
			img.Pix[o+0] = r
			img.Pix[o+1] = g
			img.Pix[o+2] = b
			img.Pix[o+3] = 255

			key := uint32(r)<<16 | uint32(g)<<8 | uint32(b)
			seen[key] = struct{}{}
		}
	}

	hDiff, vDiff := tcamSeamMAE(img)
	report := TexCamoReport{
		Width:            p.width,
		Height:           p.height,
		Pattern:          string(p.pattern),
		Palette:          string(p.palette),
		Scale:            p.scale,
		UniqueColors:     len(seen),
		SeamlessEdgeDiff: tcamRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexCamoFile generates a seamless camouflage texture and writes it atomically as PNG.
func GenerateTexCamoFile(outPath string, opts TexCamoOptions) (TexCamoReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexCamoReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexCamo(opts)
	if err != nil {
		return TexCamoReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexCamoReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := WritePNG(outPath, img); err != nil {
		return TexCamoReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tcamPaletteColors(pal TexCamoPalette) [4][3]float64 {
	switch pal {
	case TexCamoPaletteDesert:
		return [4][3]float64{
			tcamRGB(0xD2, 0xBC, 0x96), // sand
			tcamRGB(0xB5, 0x98, 0x6E), // tan
			tcamRGB(0x94, 0x72, 0x4B), // ochre
			tcamRGB(0x5E, 0x46, 0x32), // coyote brown
		}
	case TexCamoPaletteArctic:
		return [4][3]float64{
			tcamRGB(0xEC, 0xEF, 0xF2), // snow white
			tcamRGB(0xC3, 0xCD, 0xD6), // ice gray
			tcamRGB(0x7F, 0x8E, 0x9C), // slate
			tcamRGB(0x2D, 0x33, 0x3B), // charcoal
		}
	case TexCamoPaletteUrban:
		return [4][3]float64{
			tcamRGB(0x9C, 0xA1, 0xA6), // concrete
			tcamRGB(0x6E, 0x74, 0x7A), // ash
			tcamRGB(0x43, 0x49, 0x50), // steel
			tcamRGB(0x1B, 0x1E, 0x22), // black
		}
	case TexCamoPaletteNaval:
		return [4][3]float64{
			tcamRGB(0x1D, 0x31, 0x4A), // deep navy
			tcamRGB(0x46, 0x62, 0x7F), // slate blue
			tcamRGB(0x8D, 0x9E, 0xAB), // sea gray
			tcamRGB(0xE6, 0xEC, 0xF0), // white
		}
	case TexCamoPaletteCyber:
		return [4][3]float64{
			tcamRGB(0x10, 0x13, 0x1C), // obsidian
			tcamRGB(0x13, 0x4E, 0x5E), // dark teal
			tcamRGB(0x00, 0xE5, 0xFF), // neon cyan
			tcamRGB(0xFF, 0x2A, 0x85), // magenta
		}
	default: // TexCamoPaletteWoodland
		return [4][3]float64{
			tcamRGB(0x6B, 0x74, 0x45), // olive
			tcamRGB(0x3B, 0x4D, 0x2B), // dark green
			tcamRGB(0x63, 0x4B, 0x35), // earth brown
			tcamRGB(0x22, 0x24, 0x1F), // charcoal
		}
	}
}

func tcamDarkestIndex(colors [4][3]float64) int {
	bestIdx := 0
	bestLum := math.Inf(1)
	for i, c := range colors {
		lum := 0.2126*c[0] + 0.7152*c[1] + 0.0722*c[2]
		if lum < bestLum {
			bestLum = lum
			bestIdx = i
		}
	}
	return bestIdx
}

func tcamResolve(opts TexCamoOptions) (tcamParams, error) {
	pat := opts.Pattern
	if strings.TrimSpace(string(pat)) == "" {
		pat = DefaultTexCamoPattern
	}
	pat, err := ParseTexCamoPattern(string(pat))
	if err != nil {
		return tcamParams{}, fmt.Errorf("media: %w", err)
	}

	pal := opts.Palette
	if strings.TrimSpace(string(pal)) == "" {
		pal = DefaultTexCamoPalette
	}
	pal, err = ParseTexCamoPalette(string(pal))
	if err != nil {
		return tcamParams{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexCamoWidth
	}
	if w < MinTexCamoDim || w > MaxTexCamoDim {
		return tcamParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexCamoDim, MaxTexCamoDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexCamoHeight
	}
	if h < MinTexCamoDim || h > MaxTexCamoDim {
		return tcamParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexCamoDim, MaxTexCamoDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexCamoScale
	}
	if scale < MinTexCamoScale || scale > MaxTexCamoScale {
		return tcamParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexCamoScale, MaxTexCamoScale, scale)
	}

	sharpness := opts.Sharpness
	if !opts.SharpnessSet && sharpness == 0 {
		sharpness = DefaultTexCamoSharpness
	}
	if math.IsNaN(sharpness) || math.IsInf(sharpness, 0) || sharpness < MinTexCamoSharpness || sharpness > MaxTexCamoSharpness {
		return tcamParams{}, fmt.Errorf("media: sharpness must be between %g and %g, got %v", MinTexCamoSharpness, MaxTexCamoSharpness, sharpness)
	}

	grain := opts.Grain
	if math.IsNaN(grain) || math.IsInf(grain, 0) || grain < MinTexCamoGrain || grain > MaxTexCamoGrain {
		return tcamParams{}, fmt.Errorf("media: grain must be between %g and %g, got %v", MinTexCamoGrain, MaxTexCamoGrain, grain)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexCamoSeed
	}

	colors := tcamPaletteColors(pal)
	return tcamParams{
		width:     w,
		height:    h,
		pattern:   pat,
		palette:   pal,
		colors:    colors,
		darkIdx:   tcamDarkestIndex(colors),
		scale:     scale,
		sharpness: sharpness,
		grain:     grain,
		seed:      seed,
	}, nil
}

// tcamEvalWoodland synthesizes classic 4-tone layered organic contour blotches via domain-warped periodic fBm.
func tcamEvalWoodland(u, v float64, p tcamParams) [3]float64 {
	u1, v1 := tcamDomainWarp(u, v, p.scale, p.scale, 0.38, p.seed+101)
	u2, v2 := tcamDomainWarp(u+0.31, v+0.17, p.scale, p.scale, 0.34, p.seed+211)
	u3, v3 := tcamDomainWarp(u+0.67, v+0.53, p.scale, p.scale, 0.30, p.seed+307)

	f1 := tcamFBM(u1, v1, p.scale, p.scale, 4, p.seed+401)
	f2 := tcamFBM(u2, v2, p.scale, p.scale, 4, p.seed+503)
	f3 := tcamFBM(u3, v3, p.scale*2, p.scale*2, 3, p.seed+607)

	rgb := p.colors[0]
	rgb = tcamLayerBlend(rgb, p.colors[1], f1, 0.48, p.sharpness)
	rgb = tcamLayerBlend(rgb, p.colors[2], f2, 0.56, p.sharpness)
	rgb = tcamLayerBlend(rgb, p.colors[3], f3, 0.62, p.sharpness)
	return rgb
}

// tcamEvalDigital synthesizes pixelated MARPAT/CADPAT micro-block camouflage on a periodic integer cell grid.
func tcamEvalDigital(u, v float64, p tcamParams) [3]float64 {
	cells := p.scale * 8
	fx := u * float64(cells)
	fy := v * float64(cells)
	cx := tcamMod(int(math.Floor(fx)), cells)
	cy := tcamMod(int(math.Floor(fy)), cells)

	cu := (float64(cx) + 0.5) / float64(cells)
	cv := (float64(cy) + 0.5) / float64(cells)

	// At Sharpness=1, sample strictly at quantized cell centers; lower sharpness blends toward continuous coordinates.
	su := tcamLerp(u, cu, p.sharpness)
	sv := tcamLerp(v, cv, p.sharpness)

	// Per-cell micro-dither breaks up macro-blotch boundaries into signature digital pixel clusters.
	dither1 := (tcamHash2F(cx, cy, p.seed+701) - 0.5) * 0.16
	dither2 := (tcamHash2F(cx, cy, p.seed+809) - 0.5) * 0.16
	dither3 := (tcamHash2F(cx, cy, p.seed+907) - 0.5) * 0.18

	// Slight horizontal stretching matches MARPAT rectangular micro-block proportions.
	f1 := tcamFBM(su, sv, p.scale, p.scale*2, 3, p.seed+1009) + dither1
	f2 := tcamFBM(su+0.29, sv+0.43, p.scale, p.scale*2, 3, p.seed+1103) + dither2
	f3 := tcamFBM(su+0.61, sv+0.19, p.scale*2, p.scale*2, 3, p.seed+1201) + dither3

	rgb := p.colors[0]
	rgb = tcamLayerBlend(rgb, p.colors[1], f1, 0.49, p.sharpness)
	rgb = tcamLayerBlend(rgb, p.colors[2], f2, 0.57, p.sharpness)
	rgb = tcamLayerBlend(rgb, p.colors[3], f3, 0.63, p.sharpness)
	return rgb
}

// tcamEvalSplinter synthesizes crisp angular Swedish M90 / naval dazzle polygonal splinter shards
// via periodic Voronoi partitioning over an integer-sheared anisotropic lattice.
func tcamEvalSplinter(u, v float64, p tcamParams) [3]float64 {
	// Integer shear (u + v, v) preserves exact 1-periodicity in both u and v while angling shards diagonally.
	su := u + v
	sv := v

	px := p.scale * 2
	py := p.scale
	if py < 2 {
		py = 2
	}

	fx := su * float64(px)
	fy := sv * float64(py)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	d1 := math.Inf(1)
	d2 := math.Inf(1)
	var c1x, c1y, c2x, c2y int

	for dy := -1; dy <= 1; dy++ {
		cy := tcamMod(iy+dy, py)
		for dx := -1; dx <= 1; dx++ {
			cx := tcamMod(ix+dx, px)
			ox := 0.12 + 0.76*tcamHash2F(cx, cy, p.seed+1301)
			oy := 0.12 + 0.76*tcamHash2F(cx, cy, p.seed+1409)
			rx := float64(dx) + ox - lx
			ry := float64(dy) + oy - ly
			dist := math.Hypot(rx, ry)
			if dist < d1 {
				d2 = d1
				c2x, c2y = c1x, c1y
				d1 = dist
				c1x, c1y = cx, cy
			} else if dist < d2 {
				d2 = dist
				c2x, c2y = cx, cy
			}
		}
	}

	idx1 := tcamSplinterColorIndex(c1x, c1y, p.seed+1511)
	if p.sharpness >= 1.0 {
		return p.colors[idx1]
	}
	idx2 := tcamSplinterColorIndex(c2x, c2y, p.seed+1511)
	if idx1 == idx2 {
		return p.colors[idx1]
	}
	edgeDist := d2 - d1
	band := (1.0 - p.sharpness) * 0.22
	blend := 0.5 * (1.0 - tcamSmoothstep(0, band, edgeDist))
	return tcamLerpRGB(p.colors[idx1], p.colors[idx2], blend)
}

func tcamSplinterColorIndex(cx, cy int, seed int64) int {
	r := tcamHash2F(cx, cy, seed)
	switch {
	case r < 0.34:
		return 0
	case r < 0.60:
		return 1
	case r < 0.82:
		return 2
	default:
		return 3
	}
}

// tcamEvalTiger synthesizes anisotropic wavy horizontal jungle tiger-stripe camouflage.
func tcamEvalTiger(u, v float64, p tcamParams) [3]float64 {
	// Periodic vertical wave and gentle anisotropic warp create flowing horizontal stripes.
	wave := 0.035 * math.Sin(tcamTwoPi*u*float64(p.scale)+float64(p.seed%31))
	wy := (tcamFBM(u, v, p.scale, p.scale*2, 3, p.seed+1601) - 0.5) * 0.16 / float64(p.scale)
	wx := (tcamFBM(u+0.41, v+0.23, p.scale, p.scale*2, 3, p.seed+1709) - 0.5) * 0.22 / float64(p.scale)

	wu := u + wx
	wv := v + wave + wy

	f1 := tcamFBM(wu, wv, p.scale, p.scale*3, 4, p.seed+1801)
	f2 := tcamFBM(wu+0.33, wv+0.17, p.scale, p.scale*4, 4, p.seed+1907)
	f3 := tcamFBM(wu+0.67, wv+0.53, p.scale, p.scale*5, 4, p.seed+2003)

	rgb := p.colors[0]
	rgb = tcamLayerBlend(rgb, p.colors[1], f1, 0.47, p.sharpness)
	rgb = tcamLayerBlend(rgb, p.colors[2], f2, 0.56, p.sharpness)
	rgb = tcamLayerBlend(rgb, p.colors[3], f3, 0.62, p.sharpness)
	return rgb
}

// tcamEvalHex synthesizes sci-fi / tactical honeycomb hex-tile camouflage with fine hex borders.
func tcamEvalHex(u, v float64, p tcamParams) [3]float64 {
	// Even column count guarantees exact horizontal periodicity across staggered odd/even hex columns.
	nx := p.scale * 2
	ny := max(2, int(math.Round(float64(nx)*0.8660254)))

	invNX := 1.0 / float64(nx)
	invNY := 1.0 / float64(ny)

	ix := int(math.Floor(u * float64(nx)))
	iy := int(math.Floor(v * float64(ny)))

	d1 := math.Inf(1)
	d2 := math.Inf(1)
	var c1x, c1y, c2x, c2y int
	var c1u, c1v, c2u, c2v float64

	for dx := -1; dx <= 1; dx++ {
		cx := tcamMod(ix+dx, nx)
		rowShift := 0.5 * float64(cx&1)
		cu := (float64(cx) + 0.5) * invNX
		du := tcamWrapDelta(cu - u)

		for dy := -1; dy <= 1; dy++ {
			cy := tcamMod(iy+dy, ny)
			cv := math.Mod(float64(cy)+0.5+rowShift, float64(ny)) * invNY
			dv := tcamWrapDelta(cv - v)
			dist := math.Hypot(du, dv)
			if dist < d1 {
				d2 = d1
				c2x, c2y, c2u, c2v = c1x, c1y, c1u, c1v
				d1 = dist
				c1x, c1y, c1u, c1v = cx, cy, cu, cv
			} else if dist < d2 {
				d2 = dist
				c2x, c2y, c2u, c2v = cx, cy, cu, cv
			}
		}
	}

	idx1 := tcamHexColorIndex(c1x, c1y, c1u, c1v, p.scale, p.seed+2111)
	cellRGB := p.colors[idx1]

	edgeDist := (d2 - d1) * float64(nx)
	const borderWidth = 0.055

	if p.sharpness >= 1.0 {
		if edgeDist < borderWidth {
			return p.colors[p.darkIdx]
		}
		return cellRGB
	}

	// Soft mode: blend across neighboring hex tiles and softly feather the border groove.
	idx2 := tcamHexColorIndex(c2x, c2y, c2u, c2v, p.scale, p.seed+2111)
	if idx1 != idx2 {
		band := (1.0 - p.sharpness) * 0.24
		blend := 0.5 * (1.0 - tcamSmoothstep(0, band, edgeDist))
		cellRGB = tcamLerpRGB(cellRGB, p.colors[idx2], blend)
	}
	borderBand := borderWidth + (1.0-p.sharpness)*0.08
	borderMask := 1.0 - tcamSmoothstep(borderWidth*0.5, borderBand, edgeDist)
	return tcamLerpRGB(cellRGB, p.colors[p.darkIdx], borderMask*0.85)
}

func tcamHexColorIndex(cx, cy int, cu, cv float64, scale int, seed int64) int {
	macro := tcamFBM(cu, cv, scale, scale, 3, seed+37)
	jitter := (tcamHash2F(cx, cy, seed+83) - 0.5) * 0.26
	val := macro + jitter
	switch {
	case val < 0.42:
		return 0
	case val < 0.56:
		return 1
	case val < 0.69:
		return 2
	default:
		return 3
	}
}

// tcamLayerBlend composites layer over base according to field >= threshold and edge sharpness.
func tcamLayerBlend(base, layer [3]float64, field, threshold, sharpness float64) [3]float64 {
	if sharpness >= 1.0 {
		if field >= threshold {
			return layer
		}
		return base
	}
	band := (1.0 - sharpness) * 0.18
	t := tcamSmoothstep(threshold-band, threshold+band, field)
	return tcamLerpRGB(base, layer, t)
}

// tcamDomainWarp shifts (u, v) by a strictly periodic fBm displacement vector.
func tcamDomainWarp(u, v float64, px, py int, strength float64, seed int64) (float64, float64) {
	ampX := strength / float64(px)
	ampY := strength / float64(py)
	wx := (tcamFBM(u, v, px, py, 3, seed+31) - 0.5) * 2.0 * ampX
	wy := (tcamFBM(u+0.37, v+0.19, px, py, 3, seed+97) - 0.5) * 2.0 * ampY
	return u + wx, v + wy
}

// tcamFBM evaluates multi-octave strictly periodic 2D gradient noise normalized to [0, 1].
func tcamFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	ampSum := 0.0
	fx := px
	fy := py
	for i := range octaves {
		n := tcamPerlin(u, v, fx, fy, seed+int64(i)*104729)
		sum += n * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return tcamClamp01(sum / ampSum)
}

// tcamPerlin evaluates strictly periodic 2D gradient noise with integer periods (px, py), mapped to [0, 1].
func tcamPerlin(u, v float64, px, py int, seed int64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	ix0 := tcamMod(x0, px)
	iy0 := tcamMod(y0, py)
	ix1 := tcamMod(x0+1, px)
	iy1 := tcamMod(y0+1, py)

	n00 := tcamGradDot(ix0, iy0, tx, ty, seed)
	n10 := tcamGradDot(ix1, iy0, tx-1.0, ty, seed)
	n01 := tcamGradDot(ix0, iy1, tx, ty-1.0, seed)
	n11 := tcamGradDot(ix1, iy1, tx-1.0, ty-1.0, seed)

	sx := tcamFade(tx)
	sy := tcamFade(ty)

	nx0 := tcamLerp(n00, n10, sx)
	nx1 := tcamLerp(n01, n11, sx)
	n := tcamLerp(nx0, nx1, sy)

	return tcamClamp01(0.5 + 0.5*n*1.35)
}

func tcamGradDot(ix, iy int, dx, dy float64, seed int64) float64 {
	angle := tcamHash2F(ix, iy, seed) * tcamTwoPi
	return math.Cos(angle)*dx + math.Sin(angle)*dy
}

// tcamSeamMAE measures normalized RGB mean absolute error across the horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tcamSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

// tcamHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tcamHash2F(x, y int, seed int64) float64 {
	h := uint64(0x6a09e667f3bcc908) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcamRGB(r, g, b uint8) [3]float64 {
	return [3]float64{float64(r) / 255.0, float64(g) / 255.0, float64(b) / 255.0}
}

func tcamWrapDelta(d float64) float64 {
	if d > 0.5 {
		return d - 1.0
	}
	if d < -0.5 {
		return d + 1.0
	}
	return d
}

func tcamFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tcamSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcamClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcamMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tcamClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcamLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcamLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func tcamQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tcamClamp01(v) * 255.0))
}

func tcamRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
