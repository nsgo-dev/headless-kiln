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

// TexTilePattern names a procedural architectural ceramic tile layout pattern.
type TexTilePattern string

const (
	TexTileSubway   TexTilePattern = "subway"
	TexTileSquare   TexTilePattern = "square"
	TexTileHex      TexTilePattern = "hex"
	TexTileChecker  TexTilePattern = "checker"
	TexTileMoroccan TexTilePattern = "moroccan"
)

// TexTilePreset names a built-in architectural ceramic tile color palette.
type TexTilePreset string

const (
	TexTileWhiteSubway    TexTilePreset = "white-subway"
	TexTilePoolAqua       TexTilePreset = "pool-aqua"
	TexTileTerracotta     TexTilePreset = "terracotta"
	TexTileDinerBW        TexTilePreset = "diner-bw"
	TexTileEmeraldZellige TexTilePreset = "emerald-zellige"
	TexTileSlateModern    TexTilePreset = "slate-modern"
)

const (
	DefaultTexTileWidth     = 512
	DefaultTexTileHeight    = 512
	MinTexTileDim           = 16
	MaxTexTileDim           = 4096
	DefaultTexTilePattern   = TexTileSubway
	DefaultTexTilePreset    = TexTileWhiteSubway
	DefaultTexTileCols      = 6
	DefaultTexTileRows      = 12
	MinTexTileGrid          = 2
	MaxTexTileGrid          = 64
	DefaultTexTileGrout     = 0.06
	MinTexTileGrout         = 0.01
	MaxTexTileGrout         = 0.25
	DefaultTexTileBevel     = 0.08
	MinTexTileBevel         = 0.0
	MaxTexTileBevel         = 0.3
	DefaultTexTileVariation = 0.12
	MinTexTileVariation     = 0.0
	MaxTexTileVariation     = 1.0
	DefaultTexTileSeed      = int64(1)
)

// ListTexTilePatterns returns all supported tile patterns in canonical order.
func ListTexTilePatterns() []string {
	return []string{
		string(TexTileSubway),
		string(TexTileSquare),
		string(TexTileHex),
		string(TexTileChecker),
		string(TexTileMoroccan),
	}
}

// ParseTexTilePattern validates and normalizes a tile pattern name.
func ParseTexTilePattern(raw string) (TexTilePattern, error) {
	p := TexTilePattern(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexTileSubway, TexTileSquare, TexTileHex, TexTileChecker, TexTileMoroccan:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex tile pattern %q (want %s)", raw, strings.Join(ListTexTilePatterns(), ", "))
	}
}

// ListTexTilePresets returns all supported ceramic tile presets in canonical order.
func ListTexTilePresets() []string {
	return []string{
		string(TexTileWhiteSubway),
		string(TexTilePoolAqua),
		string(TexTileTerracotta),
		string(TexTileDinerBW),
		string(TexTileEmeraldZellige),
		string(TexTileSlateModern),
	}
}

// ParseTexTilePreset validates and normalizes a tile preset name.
func ParseTexTilePreset(raw string) (TexTilePreset, error) {
	p := TexTilePreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexTileWhiteSubway, TexTilePoolAqua, TexTileTerracotta, TexTileDinerBW, TexTileEmeraldZellige, TexTileSlateModern:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex tile preset %q (want %s)", raw, strings.Join(ListTexTilePresets(), ", "))
	}
}

// TexTileOptions configures GenerateTexTile and GenerateTexTileFile.
type TexTileOptions struct {
	Width      int
	Height     int
	Pattern    TexTilePattern
	Preset     TexTilePreset
	Cols       int
	Rows       int
	Grout      float64
	Bevel      float64
	Variation  float64
	TileColor  string
	GroutColor string
	HeightMap  bool
	Seed       int64
}

// DefaultTexTileOptions returns TexTileOptions populated with defaults.
func DefaultTexTileOptions() TexTileOptions {
	return TexTileOptions{
		Width:     DefaultTexTileWidth,
		Height:    DefaultTexTileHeight,
		Pattern:   DefaultTexTilePattern,
		Preset:    DefaultTexTilePreset,
		Cols:      DefaultTexTileCols,
		Rows:      DefaultTexTileRows,
		Grout:     DefaultTexTileGrout,
		Bevel:     DefaultTexTileBevel,
		Variation: DefaultTexTileVariation,
		HeightMap: false,
		Seed:      DefaultTexTileSeed,
	}
}

// TexTileReport summarizes a generated procedural ceramic tile texture.
type TexTileReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Pattern          string  `json:"pattern"`
	Preset           string  `json:"preset"`
	Cols             int     `json:"cols"`
	Rows             int     `json:"rows"`
	GroutFraction    float64 `json:"groutFraction"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type ttilPalette struct {
	tile  [3]float64
	alt   [3]float64
	grout [3]float64
}

type ttilParams struct {
	width     int
	height    int
	pattern   TexTilePattern
	preset    TexTilePreset
	cols      int
	rows      int
	grout     float64
	bevel     float64
	variation float64
	heightMap bool
	seed      int64
	aaWidth   float64
	palette   ttilPalette
}

type ttilSample struct {
	rgb       [3]float64
	groutMask float64
}

type ttilCell struct {
	idX      int
	idY      int
	alt      bool
	edgeDist float64
}

// GenerateTexTile synthesizes a strictly 2D-periodic architectural ceramic,
// porcelain, terracotta, or zellige tile PBR texture (or grayscale height/bump
// map when HeightMap is true).
func GenerateTexTile(opts TexTileOptions) (*image.NRGBA, TexTileReport, error) {
	p, err := ttilResolveParams(opts)
	if err != nil {
		return nil, TexTileReport{}, err
	}

	img := image.NewNRGBA(image.Rect(0, 0, p.width, p.height))
	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumaSum := 0.0
	groutSum := 0.0

	for y := range p.height {
		v := (float64(y) + 0.5) * invH
		rowOff := y * img.Stride
		for x := range p.width {
			u := (float64(x) + 0.5) * invW
			s := ttilEval(p, u, v)

			var r8, g8, b8 uint8
			if p.heightMap {
				gray := ttilQuantizeU8(s.rgb[0])
				r8, g8, b8 = gray, gray, gray
			} else {
				r8 = ttilQuantizeU8(s.rgb[0])
				g8 = ttilQuantizeU8(s.rgb[1])
				b8 = ttilQuantizeU8(s.rgb[2])
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			groutSum += s.groutMask
			lumaSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	totalPx := float64(p.width * p.height)
	hSeam, vSeam := ttilSeamMAE(img)

	report := TexTileReport{
		Width:            p.width,
		Height:           p.height,
		Pattern:          string(p.pattern),
		Preset:           string(p.preset),
		Cols:             p.cols,
		Rows:             p.rows,
		GroutFraction:    ttilRound6(groutSum / totalPx),
		HeightMap:        p.heightMap,
		MeanLuminance:    ttilRound6(lumaSum / totalPx),
		SeamlessEdgeDiff: ttilRound6(0.5 * (hSeam + vSeam)),
	}
	return img, report, nil
}

// GenerateTexTileFile generates a seamless ceramic tile texture and writes it atomically as PNG.
func GenerateTexTileFile(outPath string, opts TexTileOptions) (TexTileReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexTileReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexTile(opts)
	if err != nil {
		return TexTileReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexTileReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexTileReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func ttilResolveParams(opts TexTileOptions) (ttilParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexTileWidth
	}
	if w < MinTexTileDim || w > MaxTexTileDim {
		return ttilParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexTileDim, MaxTexTileDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexTileHeight
	}
	if h < MinTexTileDim || h > MaxTexTileDim {
		return ttilParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexTileDim, MaxTexTileDim, h)
	}

	pattern := opts.Pattern
	if strings.TrimSpace(string(pattern)) == "" {
		pattern = DefaultTexTilePattern
	}
	pattern, err := ParseTexTilePattern(string(pattern))
	if err != nil {
		return ttilParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexTilePreset
	}
	preset, err = ParseTexTilePreset(string(preset))
	if err != nil {
		return ttilParams{}, fmt.Errorf("media: %w", err)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexTileCols
	}
	if cols < MinTexTileGrid || cols > MaxTexTileGrid {
		return ttilParams{}, fmt.Errorf("media: cols must be between %d and %d, got %d", MinTexTileGrid, MaxTexTileGrid, cols)
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexTileRows
	}
	if rows < MinTexTileGrid || rows > MaxTexTileGrid {
		return ttilParams{}, fmt.Errorf("media: rows must be between %d and %d, got %d", MinTexTileGrid, MaxTexTileGrid, rows)
	}

	// Normalize grid counts to even parity where required so staggered,
	// hexagonal, and checkerboard layouts wrap 100% seamlessly.
	switch pattern {
	case TexTileSubway, TexTileHex:
		if rows%2 != 0 {
			rows++
		}
	case TexTileChecker:
		if cols%2 != 0 {
			cols++
		}
		if rows%2 != 0 {
			rows++
		}
	}

	grout := opts.Grout
	if grout == 0 {
		grout = DefaultTexTileGrout
	}
	if math.IsNaN(grout) || math.IsInf(grout, 0) || grout < MinTexTileGrout || grout > MaxTexTileGrout {
		return ttilParams{}, fmt.Errorf("media: grout must be between %g and %g, got %v", MinTexTileGrout, MaxTexTileGrout, grout)
	}

	bevel := opts.Bevel
	if math.IsNaN(bevel) || math.IsInf(bevel, 0) || bevel < MinTexTileBevel || bevel > MaxTexTileBevel {
		return ttilParams{}, fmt.Errorf("media: bevel must be between %g and %g, got %v", MinTexTileBevel, MaxTexTileBevel, bevel)
	}

	variation := opts.Variation
	if math.IsNaN(variation) || math.IsInf(variation, 0) || variation < MinTexTileVariation || variation > MaxTexTileVariation {
		return ttilParams{}, fmt.Errorf("media: variation must be between %g and %g, got %v", MinTexTileVariation, MaxTexTileVariation, variation)
	}

	defTile, defAlt, defGrout := ttilPresetHex(preset)
	tileHex := strings.TrimSpace(opts.TileColor)
	customTile := tileHex != ""
	if !customTile {
		tileHex = defTile
	}
	tileRGB, err := ttilParseHexRGB(tileHex)
	if err != nil {
		return ttilParams{}, diag.Usagef("-color1: %v", err)
	}

	var altRGB [3]float64
	if customTile {
		altRGB = ttilDeriveAltColor(tileRGB, pattern)
	} else {
		altRGB, err = ttilParseHexRGB(defAlt)
		if err != nil {
			return ttilParams{}, fmt.Errorf("media: preset alt color: %w", err)
		}
	}

	groutHex := strings.TrimSpace(opts.GroutColor)
	if groutHex == "" {
		groutHex = defGrout
	}
	groutRGB, err := ttilParseHexRGB(groutHex)
	if err != nil {
		return ttilParams{}, diag.Usagef("-grout-color: %v", err)
	}

	minDim := float64(w)
	if float64(h) < minDim {
		minDim = float64(h)
	}
	maxGrid := float64(cols)
	if float64(rows) > maxGrid {
		maxGrid = float64(rows)
	}
	aaWidth := math.Max(0.75*maxGrid/minDim, 0.0015)
	if maxAA := grout * 0.18; aaWidth > maxAA {
		aaWidth = maxAA
	}

	return ttilParams{
		width:     w,
		height:    h,
		pattern:   pattern,
		preset:    preset,
		cols:      cols,
		rows:      rows,
		grout:     grout,
		bevel:     bevel,
		variation: variation,
		heightMap: opts.HeightMap,
		seed:      opts.Seed,
		aaWidth:   aaWidth,
		palette: ttilPalette{
			tile:  tileRGB,
			alt:   altRGB,
			grout: groutRGB,
		},
	}, nil
}

func ttilPresetHex(preset TexTilePreset) (tile, alt, grout string) {
	switch preset {
	case TexTilePoolAqua:
		return "#39a9b8", "#268294", "#e2ecee"
	case TexTileTerracotta:
		return "#b85d3b", "#96472c", "#c8bca8"
	case TexTileDinerBW:
		return "#ece9e1", "#222428", "#7a7a78"
	case TexTileEmeraldZellige:
		return "#1f6e58", "#144d43", "#d6cbb8"
	case TexTileSlateModern:
		return "#464c54", "#5c636c", "#272a2e"
	default: // TexTileWhiteSubway
		return "#f2f0eb", "#d6d2c9", "#a8a59e"
	}
}

func ttilDeriveAltColor(base [3]float64, pattern TexTilePattern) [3]float64 {
	luma := 0.2126*base[0] + 0.7152*base[1] + 0.0722*base[2]
	if pattern == TexTileChecker {
		if luma > 0.5 {
			return [3]float64{base[0] * 0.22, base[1] * 0.22, base[2] * 0.24}
		}
		return [3]float64{
			ttilLerp(base[0], 0.94, 0.78),
			ttilLerp(base[1], 0.94, 0.78),
			ttilLerp(base[2], 0.92, 0.78),
		}
	}
	if luma > 0.5 {
		return [3]float64{base[0] * 0.80, base[1] * 0.82, base[2] * 0.85}
	}
	return [3]float64{
		ttilClamp01(base[0]*1.25 + 0.06),
		ttilClamp01(base[1]*1.25 + 0.06),
		ttilClamp01(base[2]*1.25 + 0.06),
	}
}

func ttilEval(p ttilParams, u, v float64) ttilSample {
	u -= math.Floor(u)
	v -= math.Floor(v)

	var cell ttilCell
	switch p.pattern {
	case TexTileSquare:
		cell = ttilEvalSquare(p, u, v)
	case TexTileHex:
		cell = ttilEvalHex(p, u, v)
	case TexTileChecker:
		cell = ttilEvalChecker(p, u, v)
	case TexTileMoroccan:
		cell = ttilEvalMoroccan(p, u, v)
	default: // TexTileSubway
		cell = ttilEvalSubway(p, u, v)
	}

	groutHalf := p.grout * 0.5
	groutMask := 1.0 - ttilSmoothstep(groutHalf-p.aaWidth, groutHalf+p.aaWidth, cell.edgeDist)

	bevelProfile := 1.0
	if p.bevel > 1e-6 {
		innerDist := cell.edgeDist - groutHalf
		if innerDist <= 0 {
			bevelProfile = 0
		} else {
			bevelProfile = ttilSmoothstep(0.0, p.bevel, innerDist)
		}
	}

	// Strictly periodic glaze micro-wobble and fine sandy grout texture.
	glazeFreqX := ttilClampInt(p.cols*4, 4, 64)
	glazeFreqY := ttilClampInt(p.rows*4, 4, 64)
	glazeWobble := ttilPeriodicFBM(u, v, glazeFreqX, glazeFreqY, 3, p.seed+911)

	groutFreqX := ttilClampInt(p.cols*12, 16, 128)
	groutFreqY := ttilClampInt(p.rows*12, 16, 128)
	groutGrain := ttilPeriodicFBM(u, v, groutFreqX, groutFreqY, 2, p.seed+1823)

	// Per-tile deterministic glaze shade, warmth, and height jitter.
	tileSalt := p.seed
	if cell.alt {
		tileSalt += 7919
	}
	shadeRand := ttilHash2F(cell.idX, cell.idY, tileSalt+101) - 0.5
	warmRand := ttilHash2F(cell.idX, cell.idY, tileSalt+211) - 0.5
	heightRand := ttilHash2F(cell.idX, cell.idY, tileSalt+307) - 0.5

	if p.heightMap {
		groutH := ttilClamp01(0.10 + 0.04*groutGrain)
		tileH := 0.58 + 0.34*bevelProfile + heightRand*0.08*p.variation + glazeWobble*0.03*p.variation
		tileH = ttilClamp01(tileH)
		h := ttilClamp01(ttilLerp(tileH, groutH, groutMask))
		return ttilSample{
			rgb:       [3]float64{h, h, h},
			groutMask: groutMask,
		}
	}

	baseRGB := p.palette.tile
	if cell.alt {
		baseRGB = p.palette.alt
	}

	// Apply per-tile glaze variation and surface micro-glaze wobble.
	valShift := shadeRand*0.24*p.variation + glazeWobble*0.055*p.variation
	warmShift := warmRand * 0.10 * p.variation

	// Subtle symmetric bevel AO darkening near tile edges (PBR-friendly, seam-continuous).
	bevelSlope := 1.0 - bevelProfile
	bevelMod := -0.07 * bevelSlope

	tileRGB := [3]float64{
		ttilClamp01(baseRGB[0]*(1.0+valShift) + warmShift*0.5 + bevelMod),
		ttilClamp01(baseRGB[1]*(1.0+valShift) + bevelMod),
		ttilClamp01(baseRGB[2]*(1.0+valShift) - warmShift*0.4 + bevelMod),
	}

	groutRGB := [3]float64{
		ttilClamp01(p.palette.grout[0] + groutGrain*0.05),
		ttilClamp01(p.palette.grout[1] + groutGrain*0.05),
		ttilClamp01(p.palette.grout[2] + groutGrain*0.05),
	}

	rgb := [3]float64{
		ttilLerp(tileRGB[0], groutRGB[0], groutMask),
		ttilLerp(tileRGB[1], groutRGB[1], groutMask),
		ttilLerp(tileRGB[2], groutRGB[2], groutMask),
	}
	return ttilSample{
		rgb:       rgb,
		groutMask: groutMask,
	}
}

func ttilEvalSubway(p ttilParams, u, v float64) ttilCell {
	fy := v*float64(p.rows) + 0.5
	rowRaw := int(math.Floor(fy))
	row := ttilMod(rowRaw, p.rows)
	ly := fy - float64(rowRaw)

	rowOffset := 0.5 * float64(row%2)
	fx := u*float64(p.cols) + rowOffset + 0.25
	colRaw := int(math.Floor(fx))
	col := ttilMod(colRaw, p.cols)
	lx := fx - float64(colRaw)

	return ttilRectCell(p.cols, p.rows, col, row, lx, ly, false)
}

func ttilEvalSquare(p ttilParams, u, v float64) ttilCell {
	fx := u*float64(p.cols) + 0.5
	fy := v*float64(p.rows) + 0.5
	colRaw := int(math.Floor(fx))
	rowRaw := int(math.Floor(fy))
	col := ttilMod(colRaw, p.cols)
	row := ttilMod(rowRaw, p.rows)
	lx := fx - float64(colRaw)
	ly := fy - float64(rowRaw)

	return ttilRectCell(p.cols, p.rows, col, row, lx, ly, false)
}

func ttilEvalChecker(p ttilParams, u, v float64) ttilCell {
	fx := u*float64(p.cols) + 0.5
	fy := v*float64(p.rows) + 0.5
	colRaw := int(math.Floor(fx))
	rowRaw := int(math.Floor(fy))
	col := ttilMod(colRaw, p.cols)
	row := ttilMod(rowRaw, p.rows)
	lx := fx - float64(colRaw)
	ly := fy - float64(rowRaw)

	alt := (col+row)%2 != 0
	return ttilRectCell(p.cols, p.rows, col, row, lx, ly, alt)
}

func ttilRectCell(cols, rows, col, row int, lx, ly float64, alt bool) ttilCell {
	bw := 1.0 / float64(cols)
	bh := 1.0 / float64(rows)
	cellScale := math.Min(bw, bh)

	distX := math.Min(lx, 1.0-lx) * bw / cellScale
	distY := math.Min(ly, 1.0-ly) * bh / cellScale
	edgeDist := math.Min(distX, distY)

	return ttilCell{
		idX:      col,
		idY:      row,
		alt:      alt,
		edgeDist: edgeDist,
	}
}

// ttilEvalHex evaluates a strictly 2D-periodic regular hexagonal lattice on [0, 1)^2.
// p.rows is normalized to even so the alternating half-column stagger wraps seamlessly.
func ttilEvalHex(p ttilParams, u, v float64) ttilCell {
	const sqrt3Half = 0.8660254037844386

	x := u * float64(p.cols)
	y := v * float64(p.rows) * sqrt3Half

	r0 := int(math.Floor(y / sqrt3Half))
	bestDistSq := math.MaxFloat64
	bestC, bestR := 0, 0
	bestDX, bestDY := 0.0, 0.0

	for dr := -1; dr <= 2; dr++ {
		r := r0 + dr
		stagger := 0.5 * float64(ttilMod(r, 2))
		c0 := int(math.Round(x - stagger))
		cy := float64(r) * sqrt3Half
		dy := y - cy
		for dc := -1; dc <= 1; dc++ {
			c := c0 + dc
			cx := float64(c) + stagger
			dx := x - cx
			d2 := dx*dx + dy*dy
			if d2 < bestDistSq {
				bestDistSq = d2
				bestC = c
				bestR = r
				bestDX = dx
				bestDY = dy
			}
		}
	}

	ax := math.Abs(bestDX)
	ay := math.Abs(bestDY)
	hexR := math.Max(ax, ax*0.5+ay*sqrt3Half)
	edgeDist := 0.5 - hexR
	if edgeDist < 0 {
		edgeDist = 0
	}

	return ttilCell{
		idX:      ttilMod(bestC, p.cols),
		idY:      ttilMod(bestR, p.rows),
		alt:      false,
		edgeDist: edgeDist,
	}
}

// ttilEvalMoroccan evaluates a strictly 2D-periodic interlocking Moroccan zellige
// quatrefoil and 4-pointed star tiling using an exact Euclidean signed distance field.
func ttilEvalMoroccan(p ttilParams, u, v float64) ttilCell {
	fx := u * float64(p.cols)
	fy := v * float64(p.rows)
	colRaw := int(math.Floor(fx))
	rowRaw := int(math.Floor(fy))
	col := ttilMod(colRaw, p.cols)
	row := ttilMod(rowRaw, p.rows)

	px := (fx - float64(colRaw)) - 0.5
	py := (fy - float64(rowRaw)) - 0.5

	ax := math.Abs(px)
	ay := math.Abs(py)
	a := math.Max(ax, ay)
	b := math.Min(ax, ay)

	var sd float64
	if a >= 0.25 {
		sd = math.Hypot(a-0.25, b) - 0.25
	} else {
		sd = -math.Hypot(0.25-a, 0.25-b)
	}

	if sd <= 0 {
		// Quatrefoil tile centered at cell (col, row).
		return ttilCell{
			idX:      col,
			idY:      row,
			alt:      false,
			edgeDist: -sd,
		}
	}

	// Interlocking 4-pointed star tile centered at the nearest cell corner.
	sc := col
	if px > 0 {
		sc = ttilMod(col+1, p.cols)
	}
	sr := row
	if py > 0 {
		sr = ttilMod(row+1, p.rows)
	}
	return ttilCell{
		idX:      sc,
		idY:      sr,
		alt:      true,
		edgeDist: sd,
	}
}

func ttilPeriodicFBM(u, v float64, baseFreqX, baseFreqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx := baseFreqX
	fy := baseFreqY
	for i := range octaves {
		n := ttilPeriodicNoise(u, v, fx, fy, seed+int64(i)*997)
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

func ttilPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tx * tx * tx * (tx*(tx*6.0-15.0) + 10.0)
	sy := ty * ty * ty * (ty*(ty*6.0-15.0) + 10.0)

	x0 := ttilMod(ix0, freqX)
	x1 := ttilMod(ix0+1, freqX)
	y0 := ttilMod(iy0, freqY)
	y1 := ttilMod(iy0+1, freqY)

	v00 := ttilHash2F(x0, y0, seed)
	v10 := ttilHash2F(x1, y0, seed)
	v01 := ttilHash2F(x0, y1, seed)
	v11 := ttilHash2F(x1, y1, seed)

	nx0 := ttilLerp(v00, v10, sx)
	nx1 := ttilLerp(v01, v11, sx)
	return ttilLerp(nx0, nx1, sy)
}

func ttilSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

func ttilParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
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

func ttilHash2F(x, y int, seed int64) float64 {
	h := uint64(0x517cc1b727220a95) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func ttilSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := ttilClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func ttilMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func ttilClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func ttilClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func ttilLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func ttilQuantizeU8(v float64) uint8 {
	return uint8(math.Round(ttilClamp01(v) * 255.0))
}

func ttilRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
