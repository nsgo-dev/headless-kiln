package mediatexpixelscale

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

// TexPatternType names a strictly 2D-periodic geometric pattern.
type TexPatternType string

const (
	TexPatternHex         TexPatternType = "hex"
	TexPatternBrick       TexPatternType = "brick"
	TexPatternHerringbone TexPatternType = "herringbone"
	TexPatternChevron     TexPatternType = "chevron"
	TexPatternScales      TexPatternType = "scales"
	TexPatternDiamond     TexPatternType = "diamond"
	TexPatternWeave       TexPatternType = "weave"
	TexPatternPolka       TexPatternType = "polka"
)

const (
	DefaultTexPatternType       = TexPatternHex
	DefaultTexPatternWidth      = 256
	DefaultTexPatternHeight     = 256
	MinTexPatternDim            = 16
	MaxTexPatternDim            = 2048
	DefaultTexPatternScale      = 4
	MinTexPatternScale          = 1
	MaxTexPatternScale          = 32
	DefaultTexPatternGrout      = 0.08
	MinTexPatternGrout          = 0.0
	MaxTexPatternGrout          = 0.4
	DefaultTexPatternColorA     = "#d8dce2"
	DefaultTexPatternColorB     = "#9aa5b4"
	DefaultTexPatternGroutColor = "#2b3038"
	DefaultTexPatternSeed       = int64(1)
	DefaultTexPatternVariation  = 0.0
	MinTexPatternVariation      = 0.0
	MaxTexPatternVariation      = 0.5
)

// ListTexPatternTypes returns all 8 supported 2D-periodic geometric pattern names in canonical order.
func ListTexPatternTypes() []string {
	return []string{
		string(TexPatternHex),
		string(TexPatternBrick),
		string(TexPatternHerringbone),
		string(TexPatternChevron),
		string(TexPatternScales),
		string(TexPatternDiamond),
		string(TexPatternWeave),
		string(TexPatternPolka),
	}
}

// ParseTexPatternType validates and normalizes a procedural geometric pattern name.
func ParseTexPatternType(raw string) (TexPatternType, error) {
	t := TexPatternType(strings.ToLower(strings.TrimSpace(raw)))
	switch t {
	case TexPatternHex,
		TexPatternBrick,
		TexPatternHerringbone,
		TexPatternChevron,
		TexPatternScales,
		TexPatternDiamond,
		TexPatternWeave,
		TexPatternPolka:
		return t, nil
	default:
		return "", fmt.Errorf("unknown gen tex pattern type %q (want %s)", raw, strings.Join(ListTexPatternTypes(), ", "))
	}
}

// TexPatternOptions configures GenerateTexPattern and GenerateTexPatternFile.
type TexPatternOptions struct {
	Type       TexPatternType
	Width      int
	Height     int
	Scale      int
	Grout      float64
	ColorA     string
	ColorB     string
	GroutColor string
	Seed       int64
	Variation  float64
}

// DefaultTexPatternOptions returns TexPatternOptions populated with defaults.
func DefaultTexPatternOptions() TexPatternOptions {
	return TexPatternOptions{
		Type:       DefaultTexPatternType,
		Width:      DefaultTexPatternWidth,
		Height:     DefaultTexPatternHeight,
		Scale:      DefaultTexPatternScale,
		Grout:      DefaultTexPatternGrout,
		ColorA:     DefaultTexPatternColorA,
		ColorB:     DefaultTexPatternColorB,
		GroutColor: DefaultTexPatternGroutColor,
		Seed:       DefaultTexPatternSeed,
		Variation:  DefaultTexPatternVariation,
	}
}

// TexPatternReport summarizes a generated 2D-periodic geometric pattern texture.
type TexPatternReport struct {
	Output       string  `json:"output,omitempty"`
	HeightOut    string  `json:"heightOut,omitempty"`
	Type         string  `json:"type"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	Scale        int     `json:"scale"`
	Grout        float64 `json:"grout"`
	HorizSeamMAE float64 `json:"horizSeamMAE"`
	VertSeamMAE  float64 `json:"vertSeamMAE"`
}

type tpatSample struct {
	mask     float64
	height   float64
	colorMix float64
	cellX    int
	cellY    int
}

// GenerateTexPattern synthesizes an anti-aliased, strictly 2D-periodic geometric pattern
// albedo image and matching grayscale heightmap for bump or normal baking.
func GenerateTexPattern(opts TexPatternOptions) (albedo, height *image.NRGBA, report TexPatternReport, err error) {
	patType := opts.Type
	if strings.TrimSpace(string(patType)) == "" {
		patType = DefaultTexPatternType
	}
	patType, err = ParseTexPatternType(string(patType))
	if err != nil {
		return nil, nil, TexPatternReport{}, fmt.Errorf("media: %w", err)
	}

	w := opts.Width
	if w == 0 {
		w = DefaultTexPatternWidth
	}
	if w < MinTexPatternDim || w > MaxTexPatternDim {
		return nil, nil, TexPatternReport{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexPatternDim, MaxTexPatternDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexPatternHeight
	}
	if h < MinTexPatternDim || h > MaxTexPatternDim {
		return nil, nil, TexPatternReport{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexPatternDim, MaxTexPatternDim, h)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexPatternScale
	}
	if scale < MinTexPatternScale || scale > MaxTexPatternScale {
		return nil, nil, TexPatternReport{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexPatternScale, MaxTexPatternScale, scale)
	}

	grout := opts.Grout
	if math.IsNaN(grout) || math.IsInf(grout, 0) || grout < MinTexPatternGrout || grout > MaxTexPatternGrout {
		return nil, nil, TexPatternReport{}, fmt.Errorf("media: grout must be between %g and %g, got %v", MinTexPatternGrout, MaxTexPatternGrout, grout)
	}

	variation := opts.Variation
	if math.IsNaN(variation) || math.IsInf(variation, 0) || variation < MinTexPatternVariation || variation > MaxTexPatternVariation {
		return nil, nil, TexPatternReport{}, fmt.Errorf("media: variation must be between %g and %g, got %v", MinTexPatternVariation, MaxTexPatternVariation, variation)
	}

	seed := opts.Seed
	if seed == 0 {
		seed = DefaultTexPatternSeed
	}

	colAStr := strings.TrimSpace(opts.ColorA)
	if colAStr == "" {
		colAStr = DefaultTexPatternColorA
	}
	colA, err := tpatParseHexRGB(colAStr)
	if err != nil {
		return nil, nil, TexPatternReport{}, diag.Usagef("-color1: %v", err)
	}

	colBStr := strings.TrimSpace(opts.ColorB)
	if colBStr == "" {
		colBStr = DefaultTexPatternColorB
	}
	colB, err := tpatParseHexRGB(colBStr)
	if err != nil {
		return nil, nil, TexPatternReport{}, diag.Usagef("-color2: %v", err)
	}

	groutColStr := strings.TrimSpace(opts.GroutColor)
	if groutColStr == "" {
		groutColStr = DefaultTexPatternGroutColor
	}
	groutCol, err := tpatParseHexRGB(groutColStr)
	if err != nil {
		return nil, nil, TexPatternReport{}, diag.Usagef("-grout-color: %v", err)
	}

	albedo = image.NewNRGBA(image.Rect(0, 0, w, h))
	height = image.NewNRGBA(image.Rect(0, 0, w, h))

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	aaBase := math.Max(float64(scale)*invW, float64(scale)*invH)

	for y := range h {
		v := (float64(y) + 0.5) * invH
		rowOff := y * albedo.Stride
		for x := range w {
			u := (float64(x) + 0.5) * invW
			s := tpatEval(patType, u, v, scale, grout, aaBase)

			var tileRGB [3]float64
			for i := range 3 {
				tileRGB[i] = tpatLerp(colA[i], colB[i], s.colorMix)
			}
			if variation > 0 {
				delta := (tpatHash2F(s.cellX, s.cellY, seed)*2.0 - 1.0) * variation
				for i := range 3 {
					tileRGB[i] = tpatClamp01(tileRGB[i] + delta)
				}
			}

			o := rowOff + x*4
			albedo.Pix[o+0] = tpatQuantizeU8(tpatLerp(groutCol[0], tileRGB[0], s.mask))
			albedo.Pix[o+1] = tpatQuantizeU8(tpatLerp(groutCol[1], tileRGB[1], s.mask))
			albedo.Pix[o+2] = tpatQuantizeU8(tpatLerp(groutCol[2], tileRGB[2], s.mask))
			albedo.Pix[o+3] = 255

			hv := tpatQuantizeU8(s.height)
			height.Pix[o+0] = hv
			height.Pix[o+1] = hv
			height.Pix[o+2] = hv
			height.Pix[o+3] = 255
		}
	}

	hSeam, vSeam := tpatSeamMAE(albedo)
	report = TexPatternReport{
		Type:         string(patType),
		Width:        w,
		Height:       h,
		Scale:        scale,
		Grout:        grout,
		HorizSeamMAE: hSeam,
		VertSeamMAE:  vSeam,
	}
	return albedo, height, report, nil
}

// GenerateTexPatternFile generates a 2D-periodic geometric pattern PNG and an optional grayscale heightmap PNG.
func GenerateTexPatternFile(outPath, heightOut string, opts TexPatternOptions) (TexPatternReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexPatternReport{}, fmt.Errorf("media: output path is required")
	}
	albedo, height, report, err := GenerateTexPattern(opts)
	if err != nil {
		return TexPatternReport{}, err
	}
	if err := tpatWritePNG(outPath, albedo); err != nil {
		return TexPatternReport{}, err
	}
	report.Output = outPath

	if strings.TrimSpace(heightOut) != "" {
		if err := tpatWritePNG(heightOut, height); err != nil {
			return TexPatternReport{}, err
		}
		report.HeightOut = heightOut
	}
	return report, nil
}

func tpatWritePNG(path string, img *image.NRGBA) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tpatEval(t TexPatternType, u, v float64, scale int, grout, aaBase float64) tpatSample {
	switch t {
	case TexPatternHex:
		return tpatEvalHex(u, v, scale, grout, aaBase)
	case TexPatternBrick:
		return tpatEvalBrick(u, v, scale, grout, aaBase)
	case TexPatternHerringbone:
		return tpatEvalHerringbone(u, v, scale, grout, aaBase)
	case TexPatternChevron:
		return tpatEvalChevron(u, v, scale, grout, aaBase)
	case TexPatternScales:
		return tpatEvalScales(u, v, scale, grout, aaBase)
	case TexPatternDiamond:
		return tpatEvalDiamond(u, v, scale, grout, aaBase)
	case TexPatternWeave:
		return tpatEvalWeave(u, v, scale, grout, aaBase)
	case TexPatternPolka:
		return tpatEvalPolka(u, v, scale, grout, aaBase)
	default:
		return tpatEvalHex(u, v, scale, grout, aaBase)
	}
}

// tpatEvalHex evaluates a strictly 2D-periodic regular honeycomb tiling.
func tpatEvalHex(u, v float64, scale int, grout, aaBase float64) tpatSample {
	const sqrt3 = 1.7320508075688772
	cols := 2 * scale
	rows := scale

	mx := u * float64(cols)
	my := v * float64(rows) * sqrt3

	// Sub-lattice A centers at (i, j*sqrt3).
	ia := int(math.Round(mx))
	ja := int(math.Round(my / sqrt3))
	dxa := mx - float64(ia)
	dya := my - float64(ja)*sqrt3
	da2 := dxa*dxa + dya*dya

	// Sub-lattice B centers at (i+0.5, (j+0.5)*sqrt3).
	ib := int(math.Round(mx - 0.5))
	jb := int(math.Round(my/sqrt3 - 0.5))
	dxb := mx - (float64(ib) + 0.5)
	dyb := my - (float64(jb)+0.5)*sqrt3
	db2 := dxb*dxb + dyb*dyb

	var dx, dy float64
	var cx, cy int
	if da2 <= db2 {
		dx, dy = dxa, dya
		cx = tpatMod(ia, cols)
		cy = tpatMod(ja, rows) * 2
	} else {
		dx, dy = dxb, dyb
		cx = tpatMod(ib, cols)
		cy = tpatMod(jb, rows)*2 + 1
	}

	adx := math.Abs(dx)
	ady := math.Abs(dy)
	hexDist := math.Max(adx, adx*0.5+ady*(sqrt3*0.5))
	edgeDist := 0.5 - hexDist

	aa := aaBase
	groutHalf := grout * 0.5
	mask := tpatTileMask(edgeDist, groutHalf, aa)
	height := tpatBevelHeight(edgeDist, groutHalf, mask, 0.12)
	return tpatSample{
		mask:     mask,
		height:   height,
		colorMix: float64((cx + cy) & 1),
		cellX:    cx,
		cellY:    cy,
	}
}

// tpatEvalBrick evaluates a strictly 2D-periodic 2:1 running-bond brick wall.
func tpatEvalBrick(u, v float64, scale int, grout, aaBase float64) tpatSample {
	cols := scale
	rows := 2 * scale

	fy := v * float64(rows)
	row := int(math.Floor(fy))
	ly := fy - float64(row)

	fx := u*float64(cols) + 0.5*float64(tpatMod(row, 2))
	col := int(math.Floor(fx))
	lx := fx - float64(col)

	// Measure edge distance in uniform brick-height units (brick width = 2, height = 1).
	distX := math.Min(lx, 1.0-lx) * 2.0
	distY := math.Min(ly, 1.0-ly)
	edgeDist := math.Min(distX, distY)

	cx := tpatMod(col, cols)
	cy := tpatMod(row, rows)

	aa := aaBase
	groutHalf := grout * 0.5
	mask := tpatTileMask(edgeDist, groutHalf, aa)
	height := tpatBevelHeight(edgeDist, groutHalf, mask, 0.14)
	return tpatSample{
		mask:     mask,
		height:   height,
		colorMix: float64((cx + cy) & 1),
		cellX:    cx,
		cellY:    cy,
	}
}

// tpatEvalHerringbone evaluates a strictly 2D-periodic 2:1 interlocking herringbone parquet.
func tpatEvalHerringbone(u, v float64, scale int, grout, aaBase float64) tpatSample {
	n := 4 * scale
	gx := u * float64(n)
	gy := v * float64(n)

	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	lx := gx - float64(ix)
	ly := gy - float64(iy)

	var anchorX, anchorY int
	var edgeDist float64
	var colorMix float64

	switch tpatMod(ix+iy, 4) {
	case 0:
		// Left half of horizontal 2x1 tile anchored at (ix, iy).
		anchorX, anchorY = ix, iy
		edgeDist = math.Min(lx, math.Min(ly, 1.0-ly))
		colorMix = 0.0
	case 1:
		// Right half of horizontal 2x1 tile anchored at (ix-1, iy).
		anchorX, anchorY = ix-1, iy
		edgeDist = math.Min(1.0-lx, math.Min(ly, 1.0-ly))
		colorMix = 0.0
	case 2:
		// Bottom half of vertical 1x2 tile anchored at (ix, iy).
		anchorX, anchorY = ix, iy
		edgeDist = math.Min(math.Min(lx, 1.0-lx), ly)
		colorMix = 1.0
	default:
		// Top half of vertical 1x2 tile anchored at (ix, iy-1).
		anchorX, anchorY = ix, iy-1
		edgeDist = math.Min(math.Min(lx, 1.0-lx), 1.0-ly)
		colorMix = 1.0
	}

	cx := tpatMod(anchorX, n)
	cy := tpatMod(anchorY, n)

	aa := aaBase * 2.0
	groutHalf := grout * 0.5
	mask := tpatTileMask(edgeDist, groutHalf, aa)
	height := tpatBevelHeight(edgeDist, groutHalf, mask, 0.14)
	return tpatSample{
		mask:     mask,
		height:   height,
		colorMix: colorMix,
		cellX:    cx,
		cellY:    cy,
	}
}

// tpatEvalChevron evaluates a strictly 2D-periodic 45-degree zigzag chevron tile pattern.
func tpatEvalChevron(u, v float64, scale int, grout, aaBase float64) tpatSample {
	const invSqrt2 = 0.7071067811865476
	fx := u * float64(scale)
	fy := v * float64(2*scale)

	tx := fx - math.Floor(fx)
	zig := math.Abs(2.0*tx - 1.0)
	sy := fy + zig

	band := int(math.Floor(sy))
	ly := sy - float64(band)

	halfTx := tx * 2.0
	if halfTx >= 1.0 {
		halfTx -= 1.0
	}
	distBand := math.Min(ly, 1.0-ly) * invSqrt2
	distFold := math.Min(halfTx, 1.0-halfTx)
	edgeDist := math.Min(distBand, distFold)

	cx := tpatMod(int(math.Floor(fx*2.0)), 2*scale)
	cy := tpatMod(band, 2*scale)

	aa := aaBase * 0.75
	groutHalf := grout * 0.5
	mask := tpatTileMask(edgeDist, groutHalf, aa)
	height := tpatBevelHeight(edgeDist, groutHalf, mask, 0.14)
	return tpatSample{
		mask:     mask,
		height:   height,
		colorMix: float64(tpatMod(band, 2)),
		cellX:    cx,
		cellY:    cy,
	}
}

// tpatEvalScales evaluates strictly 2D-periodic overlapping roof or fish scales.
func tpatEvalScales(u, v float64, scale int, grout, aaBase float64) tpatSample {
	const radius = 0.5
	cols := scale
	rows := 2 * scale

	px := u * float64(cols)
	fy := v * float64(rows)
	py := fy * 0.5
	r0 := int(math.Floor(fy))

	bestEdge := 0.0
	bestCx, bestCy := 0, 0
	found := false

	// Check rows in overlap order so upper rows cleanly overlap lower rows.
	for dr := -1; dr <= 2; dr++ {
		r := r0 + dr
		shift := 0.5 * float64(tpatMod(r, 2))
		c := int(math.Round(px - shift))
		centerX := float64(c) + shift
		centerY := float64(r) * 0.5
		d := math.Hypot(px-centerX, py-centerY)
		if d <= radius {
			bestEdge = radius - d
			bestCx = tpatMod(c, cols)
			bestCy = tpatMod(r, rows)
			found = true
			break
		}
	}
	if !found {
		bestEdge = 0
		bestCx = tpatMod(int(math.Floor(px)), cols)
		bestCy = tpatMod(r0, rows)
	}

	aa := aaBase * 0.5
	groutHalf := grout * 0.5
	mask := tpatTileMask(bestEdge, groutHalf, aa)
	dome := tpatSmoothstep(groutHalf, radius, bestEdge)
	height := mask * (0.35 + 0.65*dome)
	return tpatSample{
		mask:     mask,
		height:   height,
		colorMix: float64((bestCx + bestCy) & 1),
		cellX:    bestCx,
		cellY:    bestCy,
	}
}

// tpatEvalDiamond evaluates a strictly 2D-periodic 45-degree harlequin diamond tiling.
func tpatEvalDiamond(u, v float64, scale int, grout, aaBase float64) tpatSample {
	fx := u * float64(scale)
	fy := v * float64(scale)

	rx := fx + fy
	ry := fx - fy
	ix := int(math.Floor(rx))
	iy := int(math.Floor(ry))
	lx := rx - float64(ix)
	ly := ry - float64(iy)

	edgeDist := math.Min(math.Min(lx, 1.0-lx), math.Min(ly, 1.0-ly))

	cx := tpatMod(ix+iy, 2*scale)
	cy := tpatMod(ix-iy, 2*scale)

	aa := aaBase * 0.7071067811865476
	groutHalf := grout * 0.5
	mask := tpatTileMask(edgeDist, groutHalf, aa)
	height := tpatBevelHeight(edgeDist, groutHalf, mask, 0.14)
	return tpatSample{
		mask:     mask,
		height:   height,
		colorMix: float64(tpatMod(ix+iy, 2)),
		cellX:    cx,
		cellY:    cy,
	}
}

// tpatEvalWeave evaluates a strictly 2D-periodic over-under basketweave fabric pattern.
func tpatEvalWeave(u, v float64, scale int, grout, aaBase float64) tpatSample {
	n := 2 * scale
	fx := u * float64(n)
	fy := v * float64(n)

	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	lx := fx - float64(ix)
	ly := fy - float64(iy)

	dH := math.Min(ly, 1.0-ly)
	dV := math.Min(lx, 1.0-lx)
	horizOnTop := tpatMod(ix+iy, 2) == 0

	aa := aaBase
	groutHalf := grout * 0.5

	mH := tpatTileMask(dH, groutHalf, aa)
	mV := tpatTileMask(dV, groutHalf, aa)

	signH := 1.0
	if !horizOnTop {
		signH = -1.0
	}
	profH := 0.85 + 0.15*tpatSmoothstep(groutHalf, 0.5, dH)
	profV := 0.85 + 0.15*tpatSmoothstep(groutHalf, 0.5, dV)
	hH := (0.675 + 0.325*signH*math.Sin(math.Pi*lx)) * profH
	hV := (0.675 - 0.325*signH*math.Sin(math.Pi*ly)) * profV

	var mask, height, colorMix float64
	if horizOnTop {
		// Horizontal strand passes over vertical strand.
		mask = math.Max(mH, mV)
		underW := mV * (1.0 - mH)
		totalW := mH + underW
		if totalW > 1e-9 {
			colorMix = underW / totalW
			height = (mH*hH + underW*hV) / totalW * mask
		}
	} else {
		// Vertical strand passes over horizontal strand.
		mask = math.Max(mV, mH)
		underW := mH * (1.0 - mV)
		totalW := mV + underW
		if totalW > 1e-9 {
			colorMix = mV / totalW
			height = (mV*hV + underW*hH) / totalW * mask
		}
	}

	return tpatSample{
		mask:     mask,
		height:   tpatClamp01(height),
		colorMix: tpatClamp01(colorMix),
		cellX:    tpatMod(ix, n),
		cellY:    tpatMod(iy, n),
	}
}

// tpatEvalPolka evaluates a strictly 2D-periodic staggered polka dot pattern.
func tpatEvalPolka(u, v float64, scale int, grout, aaBase float64) tpatSample {
	fx := u * float64(scale)
	fy := v * float64(scale)

	// Centered square lattice symmetric around the tile borders:
	// sub-lattice A at (i, j), sub-lattice B at (i+0.5, j+0.5).
	ia := int(math.Round(fx))
	ja := int(math.Round(fy))
	dxa := fx - float64(ia)
	dya := fy - float64(ja)
	da := math.Hypot(dxa, dya)

	ib := int(math.Round(fx - 0.5))
	jb := int(math.Round(fy - 0.5))
	dxb := fx - (float64(ib) + 0.5)
	dyb := fy - (float64(jb) + 0.5)
	db := math.Hypot(dxb, dyb)

	var d float64
	var cx, cy int
	var colorMix float64
	if da <= db {
		d = da
		cx = tpatMod(ia, scale)
		cy = tpatMod(ja, scale) * 2
		colorMix = 0.0
	} else {
		d = db
		cx = tpatMod(ib, scale)
		cy = tpatMod(jb, scale)*2 + 1
		colorMix = 1.0
	}

	radius := math.Max(0.08, 0.33-0.45*grout)
	edgeDist := radius - d
	aa := aaBase * 0.5
	mask := tpatSmoothstep(-aa, aa, edgeDist)

	normR := tpatClamp01(d / radius)
	dome := math.Sqrt(tpatClamp01(1.0 - normR*normR))
	return tpatSample{
		mask:     mask,
		height:   mask * dome,
		colorMix: colorMix,
		cellX:    cx,
		cellY:    cy,
	}
}

func tpatTileMask(edgeDist, groutHalf, aa float64) float64 {
	if groutHalf <= 0 {
		return 1.0
	}
	return tpatSmoothstep(groutHalf-aa, groutHalf+aa, edgeDist)
}

func tpatBevelHeight(edgeDist, groutHalf, mask, bevelWidth float64) float64 {
	if mask <= 0 {
		return 0
	}
	return mask * tpatSmoothstep(groutHalf, groutHalf+bevelWidth, edgeDist)
}

// tpatSeamMAE measures normalized RGB mean absolute error across the horizontal (x=0 vs x=W-1)
// and vertical (y=0 vs y=H-1) tile wrap borders.
func tpatSeamMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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

// tpatParseHexRGB parses #RRGGBB (or RRGGBB / #RGB) into normalized [0, 1] RGB channels.
func tpatParseHexRGB(s string) ([3]float64, error) {
	raw := strings.TrimSpace(s)
	raw = strings.TrimPrefix(raw, "#")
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

// tpatHash2F returns a deterministic pseudo-random float64 in [0, 1) from (x, y, seed).
func tpatHash2F(x, y int, seed int64) float64 {
	h := uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tpatSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tpatClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tpatMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tpatClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tpatLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tpatQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tpatClamp01(v) * 255.0))
}
