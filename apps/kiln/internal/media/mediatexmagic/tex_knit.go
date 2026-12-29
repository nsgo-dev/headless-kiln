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

// TexKnitStyle names a procedural seamless knit, yarn, or woven basketry style.
type TexKnitStyle string

const (
	TexKnitStockinette TexKnitStyle = "stockinette"
	TexKnitRib         TexKnitStyle = "rib"
	TexKnitCable       TexKnitStyle = "cable"
	TexKnitNordic      TexKnitStyle = "nordic"
	TexKnitWicker      TexKnitStyle = "wicker"
)

// TexKnitMode names the primary output channel map for a knitted texture set.
type TexKnitMode string

const (
	TexKnitModeAlbedo    TexKnitMode = "albedo"
	TexKnitModeHeight    TexKnitMode = "height"
	TexKnitModeRoughness TexKnitMode = "roughness"
	TexKnitModeMask      TexKnitMode = "mask"
)

const (
	DefaultTexKnitWidth  = 512
	DefaultTexKnitHeight = 512
	MinTexKnitDim        = 16
	MaxTexKnitDim        = 4096

	DefaultTexKnitStyle = TexKnitStockinette
	DefaultTexKnitMode  = TexKnitModeAlbedo

	DefaultTexKnitRows = 16
	DefaultTexKnitCols = 16
	MinTexKnitGrid     = 2
	MaxTexKnitGrid     = 128

	DefaultTexKnitFuzz = 0.35
	MinTexKnitFuzz     = 0.0
	MaxTexKnitFuzz     = 1.0

	DefaultTexKnitColor1 = "#9e382e"
	DefaultTexKnitColor2 = "#efe6d5"
	DefaultTexKnitSeed   = int64(1)
)

// ListTexKnitStyles returns all supported knit/weave styles in canonical order.
func ListTexKnitStyles() []string {
	return []string{
		string(TexKnitStockinette),
		string(TexKnitRib),
		string(TexKnitCable),
		string(TexKnitNordic),
		string(TexKnitWicker),
	}
}

// ParseTexKnitStyle validates and normalizes a knit style name.
func ParseTexKnitStyle(raw string) (TexKnitStyle, error) {
	s := TexKnitStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TexKnitStockinette, TexKnitRib, TexKnitCable, TexKnitNordic, TexKnitWicker:
		return s, nil
	default:
		return "", fmt.Errorf("unknown gen tex knit style %q (want %s)", raw, strings.Join(ListTexKnitStyles(), ", "))
	}
}

// ListTexKnitModes returns all supported output channel modes in canonical order.
func ListTexKnitModes() []string {
	return []string{
		string(TexKnitModeAlbedo),
		string(TexKnitModeHeight),
		string(TexKnitModeRoughness),
		string(TexKnitModeMask),
	}
}

// ParseTexKnitMode validates and normalizes a texknit output mode name.
func ParseTexKnitMode(raw string) (TexKnitMode, error) {
	m := TexKnitMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexKnitModeAlbedo, TexKnitModeHeight, TexKnitModeRoughness, TexKnitModeMask:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex knit mode %q (want %s)", raw, strings.Join(ListTexKnitModes(), ", "))
	}
}

// TexKnitOptions configures GenerateTexKnit and GenerateTexKnitFile.
type TexKnitOptions struct {
	Width        int
	Height       int
	Style        TexKnitStyle
	Mode         TexKnitMode
	Rows         int
	Cols         int
	Fuzz         float64
	Color1       string
	Color2       string
	Seed         int64
	OutHeight    string
	OutRoughness string
	OutMask      string
}

// DefaultTexKnitOptions returns TexKnitOptions populated with defaults.
func DefaultTexKnitOptions() TexKnitOptions {
	return TexKnitOptions{
		Width:  DefaultTexKnitWidth,
		Height: DefaultTexKnitHeight,
		Style:  DefaultTexKnitStyle,
		Mode:   DefaultTexKnitMode,
		Rows:   DefaultTexKnitRows,
		Cols:   DefaultTexKnitCols,
		Fuzz:   DefaultTexKnitFuzz,
		Color1: DefaultTexKnitColor1,
		Color2: DefaultTexKnitColor2,
		Seed:   DefaultTexKnitSeed,
	}
}

// TexKnitMaps holds all synthesized seamless PBR maps for a knit/weave texture.
type TexKnitMaps struct {
	Primary   *image.NRGBA
	Albedo    *image.NRGBA
	Height    *image.NRGBA
	Roughness *image.NRGBA
	Mask      *image.NRGBA
}

// TexKnitReport summarizes a generated knitted-cloth or wicker PBR texture set.
type TexKnitReport struct {
	Output           string  `json:"output,omitempty"`
	OutHeight        string  `json:"outHeight,omitempty"`
	OutRoughness     string  `json:"outRoughness,omitempty"`
	OutMask          string  `json:"outMask,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Style            string  `json:"style"`
	Mode             string  `json:"mode"`
	Rows             int     `json:"rows"`
	Cols             int     `json:"cols"`
	Fuzz             float64 `json:"fuzz"`
	Color1           string  `json:"color1"`
	Color2           string  `json:"color2"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanHeight       float64 `json:"meanHeight"`
	MeanRoughness    float64 `json:"meanRoughness"`
	YarnCoverage     float64 `json:"yarnCoverage"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tkntRGB struct {
	r, g, b float64
}

type tkntParams struct {
	width   int
	height  int
	style   TexKnitStyle
	mode    TexKnitMode
	rows    int
	cols    int
	fuzz    float64
	color1  tkntRGB
	color2  tkntRGB
	c1Hex   string
	c2Hex   string
	seed    int64
	seedU64 uint64
}

type tkntSample struct {
	albedo    tkntRGB
	height    float64
	roughness float64
	mask      float64
}

// GenerateTexKnit synthesizes a strictly 2D-periodic seamless knitted-cloth or
// wicker PBR texture set (albedo, height, roughness, and yarn-vs-gap mask).
func GenerateTexKnit(opts TexKnitOptions) (TexKnitMaps, TexKnitReport, error) {
	p, err := tkntResolveParams(opts)
	if err != nil {
		return TexKnitMaps{}, TexKnitReport{}, err
	}

	rect := image.Rect(0, 0, p.width, p.height)
	albedoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	maskImg := image.NewNRGBA(rect)

	invW := 1.0 / float64(p.width)
	invH := 1.0 / float64(p.height)

	lumaSum := 0.0
	heightSum := 0.0
	roughSum := 0.0
	maskSum := 0.0

	for y := 0; y < p.height; y++ {
		v := (float64(y) + 0.5) * invH
		rowOff := y * albedoImg.Stride
		for x := 0; x < p.width; x++ {
			u := (float64(x) + 0.5) * invW
			s := tkntEval(p, u, v)

			ar := tkntQuantizeU8(s.albedo.r)
			ag := tkntQuantizeU8(s.albedo.g)
			ab := tkntQuantizeU8(s.albedo.b)
			hv := tkntQuantizeU8(s.height)
			rv := tkntQuantizeU8(s.roughness)
			mv := tkntQuantizeU8(s.mask)

			o := rowOff + x*4
			albedoImg.Pix[o+0] = ar
			albedoImg.Pix[o+1] = ag
			albedoImg.Pix[o+2] = ab
			albedoImg.Pix[o+3] = 255

			heightImg.Pix[o+0] = hv
			heightImg.Pix[o+1] = hv
			heightImg.Pix[o+2] = hv
			heightImg.Pix[o+3] = 255

			roughImg.Pix[o+0] = rv
			roughImg.Pix[o+1] = rv
			roughImg.Pix[o+2] = rv
			roughImg.Pix[o+3] = 255

			maskImg.Pix[o+0] = mv
			maskImg.Pix[o+1] = mv
			maskImg.Pix[o+2] = mv
			maskImg.Pix[o+3] = 255

			lumaSum += (0.2126*float64(ar) + 0.7152*float64(ag) + 0.0722*float64(ab)) / 255.0
			heightSum += float64(hv) / 255.0
			roughSum += float64(rv) / 255.0
			maskSum += float64(mv) / 255.0
		}
	}

	var primary *image.NRGBA
	switch p.mode {
	case TexKnitModeAlbedo:
		primary = albedoImg
	case TexKnitModeHeight:
		primary = heightImg
	case TexKnitModeRoughness:
		primary = roughImg
	case TexKnitModeMask:
		primary = maskImg
	}

	totalPx := float64(p.width * p.height)
	hDiff, vDiff := tkntSeamMAE(primary)

	maps := TexKnitMaps{
		Primary:   primary,
		Albedo:    albedoImg,
		Height:    heightImg,
		Roughness: roughImg,
		Mask:      maskImg,
	}
	report := TexKnitReport{
		Width:            p.width,
		Height:           p.height,
		Style:            string(p.style),
		Mode:             string(p.mode),
		Rows:             p.rows,
		Cols:             p.cols,
		Fuzz:             tkntRound6(p.fuzz),
		Color1:           p.c1Hex,
		Color2:           p.c2Hex,
		Seed:             p.seed,
		MeanLuminance:    tkntRound6(lumaSum / totalPx),
		MeanHeight:       tkntRound6(heightSum / totalPx),
		MeanRoughness:    tkntRound6(roughSum / totalPx),
		YarnCoverage:     tkntRound6(maskSum / totalPx),
		SeamlessEdgeDiff: tkntRound6(0.5 * (hDiff + vDiff)),
	}
	return maps, report, nil
}

// GenerateTexKnitFile generates a seamless knit/weave PBR texture set and writes
// the primary PNG plus any requested companion maps atomically.
func GenerateTexKnitFile(outPath string, opts TexKnitOptions) (TexKnitReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexKnitReport{}, fmt.Errorf("media: output path is required")
	}
	maps, report, err := GenerateTexKnit(opts)
	if err != nil {
		return TexKnitReport{}, err
	}
	if err := tkntWritePNGFile(outPath, maps.Primary); err != nil {
		return TexKnitReport{}, err
	}
	report.Output = outPath

	if p := strings.TrimSpace(opts.OutHeight); p != "" {
		if err := tkntWritePNGFile(p, maps.Height); err != nil {
			return TexKnitReport{}, err
		}
		report.OutHeight = p
	}
	if p := strings.TrimSpace(opts.OutRoughness); p != "" {
		if err := tkntWritePNGFile(p, maps.Roughness); err != nil {
			return TexKnitReport{}, err
		}
		report.OutRoughness = p
	}
	if p := strings.TrimSpace(opts.OutMask); p != "" {
		if err := tkntWritePNGFile(p, maps.Mask); err != nil {
			return TexKnitReport{}, err
		}
		report.OutMask = p
	}
	return report, nil
}

func tkntWritePNGFile(path string, img *image.NRGBA) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	return mediaexr.WritePNG(path, img)
}

func tkntResolveParams(opts TexKnitOptions) (tkntParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexKnitWidth
	}
	if w < MinTexKnitDim || w > MaxTexKnitDim {
		return tkntParams{}, fmt.Errorf("media: width %d out of range [%d..%d]", w, MinTexKnitDim, MaxTexKnitDim)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexKnitHeight
	}
	if h < MinTexKnitDim || h > MaxTexKnitDim {
		return tkntParams{}, fmt.Errorf("media: height %d out of range [%d..%d]", h, MinTexKnitDim, MaxTexKnitDim)
	}

	style := opts.Style
	if style == "" {
		style = DefaultTexKnitStyle
	}
	style, err := ParseTexKnitStyle(string(style))
	if err != nil {
		return tkntParams{}, err
	}

	mode := opts.Mode
	if mode == "" {
		mode = DefaultTexKnitMode
	}
	mode, err = ParseTexKnitMode(string(mode))
	if err != nil {
		return tkntParams{}, err
	}

	rows := opts.Rows
	if rows == 0 {
		rows = DefaultTexKnitRows
	}
	if rows < MinTexKnitGrid || rows > MaxTexKnitGrid {
		return tkntParams{}, fmt.Errorf("media: rows %d out of range [%d..%d]", rows, MinTexKnitGrid, MaxTexKnitGrid)
	}

	cols := opts.Cols
	if cols == 0 {
		cols = DefaultTexKnitCols
	}
	if cols < MinTexKnitGrid || cols > MaxTexKnitGrid {
		return tkntParams{}, fmt.Errorf("media: cols %d out of range [%d..%d]", cols, MinTexKnitGrid, MaxTexKnitGrid)
	}

	fuzz := opts.Fuzz
	if math.IsNaN(fuzz) || math.IsInf(fuzz, 0) || fuzz < MinTexKnitFuzz || fuzz > MaxTexKnitFuzz {
		return tkntParams{}, fmt.Errorf("media: fuzz %g out of range [%g..%g]", fuzz, MinTexKnitFuzz, MaxTexKnitFuzz)
	}

	c1Str := strings.TrimSpace(opts.Color1)
	if c1Str == "" {
		c1Str = DefaultTexKnitColor1
	}
	c1, c1Hex, err := tkntParseHexColor(c1Str)
	if err != nil {
		return tkntParams{}, diag.Usagef("-color1: %v", err)
	}

	c2Str := strings.TrimSpace(opts.Color2)
	if c2Str == "" {
		c2Str = DefaultTexKnitColor2
	}
	c2, c2Hex, err := tkntParseHexColor(c2Str)
	if err != nil {
		return tkntParams{}, diag.Usagef("-color2: %v", err)
	}

	return tkntParams{
		width:   w,
		height:  h,
		style:   style,
		mode:    mode,
		rows:    rows,
		cols:    cols,
		fuzz:    fuzz,
		color1:  c1,
		color2:  c2,
		c1Hex:   c1Hex,
		c2Hex:   c2Hex,
		seed:    opts.Seed,
		seedU64: tkntSplitMix64(uint64(opts.Seed) ^ 0x517cc1b727220a95),
	}, nil
}

func tkntEval(p tkntParams, u, v float64) tkntSample {
	switch p.style {
	case TexKnitStockinette:
		return tkntEvalStockinette(p, u, v)
	case TexKnitRib:
		return tkntEvalRib(p, u, v)
	case TexKnitCable:
		return tkntEvalCable(p, u, v)
	case TexKnitNordic:
		return tkntEvalNordic(p, u, v)
	case TexKnitWicker:
		return tkntEvalWicker(p, u, v)
	default:
		return tkntEvalStockinette(p, u, v)
	}
}

// tkntLoopHit stores the best-covering yarn strand evaluation at a pixel.
type tkntLoopHit struct {
	height float64 // [0, 1] yarn elevation
	mask   float64 // [0, 1] yarn coverage
	ply    float64 // [0, 1] twisted ply ridge value
	trans  float64 // [-1, 1] signed across-strand coordinate
	arc    float64 // longitudinal arc coordinate along yarn
	col    int     // stitch column index (wrapped)
	row    int     // stitch row index (wrapped)
	isLeft bool
}

// tkntEvalVLoopCell evaluates an interlocked V-shaped stockinette knit stitch
// over a periodic (cols x rows) grid. It checks neighboring rows so that each
// loop cleanly tucks under the loop above and over the loop below with zero seam.
func tkntEvalVLoopCell(u, v float64, cols, rows int, yarnRadius float64, seed uint64) tkntLoopHit {
	fu := u * float64(cols)
	fv := v * float64(rows)
	baseCol := tkntModInt(int(math.Floor(fu)), cols)
	baseRow := tkntModInt(int(math.Floor(fv)), rows)
	lx := fu - math.Floor(fu)
	ly := fv - math.Floor(fv)

	best := tkntLoopHit{}
	// Check vertical neighbors so interlocking V-loop tails overlap smoothly across row edges.
	for dy := -1; dy <= 1; dy++ {
		ry := ly - float64(dy)
		if ry < -0.22 || ry > 1.22 {
			continue
		}
		rowIdx := tkntModInt(baseRow+dy, rows)
		// Subtle per-stitch organic jitter, strictly periodic via wrapped cell index.
		jHash := tkntCellHash(baseCol, rowIdx, seed^0x1f123bb5)
		jitterX := (jHash - 0.5) * 0.035

		// Normalized vertical progress along the loop leg [0..1] (extended slightly for tuck).
		tY := tkntClamp((ry+0.12)/1.24, 0, 1)
		// Arch elevation: rises to a proud crown in the upper-middle and tucks under at top/bottom.
		arch := math.Pow(math.Sin(math.Pi*tY), 0.72)
		// Slight asymmetry so the bottom tuck sits deeper than the upper crown.
		arch *= 0.86 + 0.14*math.Cos(math.Pi*(tY-0.38))

		// Left leg sweeps from (0.20, top) to (0.43, bottom) with a natural rounded curve.
		curve := 0.21 + 0.22*tkntSmoothstep(0.0, 1.0, tY) - 0.04*math.Sin(math.Pi*tY)
		xLeft := curve + jitterX
		xRight := (1.0 - curve) + jitterX

		// Evaluate left and right legs of this V-loop.
		for leg := 0; leg < 2; leg++ {
			cx := xLeft
			twistSign := 1.0
			isLeft := true
			if leg == 1 {
				cx = xRight
				twistSign = -1.0
				isLeft = false
			}
			dx := lx - cx
			// Account for leg slope (~0.22) in perpendicular distance.
			perpDist := dx * 0.96
			normT := perpDist / yarnRadius
			absT := math.Abs(normT)
			if absT >= 1.18 {
				continue
			}

			// Cylindrical yarn cross-section with soft anti-aliased edge.
			var profile float64
			if absT < 1.0 {
				profile = math.Sqrt(math.Max(0, 1.0-absT*absT))
			}
			edgeMask := 1.0 - tkntSmoothstep(0.84, 1.14, absT)
			// Vertical taper at the extreme tucked tips.
			tipMask := tkntSmoothstep(0.0, 0.09, tY) * (1.0 - tkntSmoothstep(0.91, 1.0, tY))
			m := edgeMask * tipMask
			h := arch * (0.25 + 0.75*profile) * tipMask

			if h > best.height {
				// 3-ply twisted yarn helix along the leg.
				phaseOff := tkntCellHash(baseCol, rowIdx, seed^0x9e3779b9)
				plyPhase := 2.0 * math.Pi * (3.5*tY + 0.75*twistSign*normT + phaseOff)
				ply := 0.5 + 0.5*math.Sin(plyPhase)
				best = tkntLoopHit{
					height: h,
					mask:   math.Max(best.mask, m),
					ply:    ply,
					trans:  tkntClamp(normT, -1, 1),
					arc:    tY,
					col:    baseCol,
					row:    rowIdx,
					isLeft: isLeft,
				}
			} else if m > best.mask {
				best.mask = m
			}
		}
	}
	return best
}

// tkntEvalPurlCell evaluates a horizontal purl-bump stitch (recessed horizontal
// arch used in ribbed cuffs and seed-stitch channels).
func tkntEvalPurlCell(u, v float64, cols, rows int, yarnRadius float64, seed uint64) tkntLoopHit {
	fu := u * float64(cols)
	fv := v * float64(rows)
	baseCol := tkntModInt(int(math.Floor(fu)), cols)
	baseRow := tkntModInt(int(math.Floor(fv)), rows)
	lx := fu - math.Floor(fu)
	ly := fv - math.Floor(fv)

	best := tkntLoopHit{}
	for dx := -1; dx <= 1; dx++ {
		rx := lx - float64(dx)
		if rx < -0.18 || rx > 1.18 {
			continue
		}
		colIdx := tkntModInt(baseCol+dx, cols)
		tX := tkntClamp((rx+0.10)/1.20, 0, 1)
		// Horizontal semicircular arch peaking at center of the purl bump.
		arch := math.Pow(math.Sin(math.Pi*tX), 0.75)
		cy := 0.50 + 0.14*math.Cos(math.Pi*tX)
		dy := (ly - cy) * 0.95
		normT := dy / yarnRadius
		absT := math.Abs(normT)
		if absT >= 1.18 {
			continue
		}
		var profile float64
		if absT < 1.0 {
			profile = math.Sqrt(math.Max(0, 1.0-absT*absT))
		}
		edgeMask := 1.0 - tkntSmoothstep(0.84, 1.14, absT)
		tipMask := tkntSmoothstep(0.0, 0.08, tX) * (1.0 - tkntSmoothstep(0.92, 1.0, tX))
		m := edgeMask * tipMask
		h := arch * (0.22 + 0.78*profile) * tipMask
		if h > best.height {
			phaseOff := tkntCellHash(colIdx, baseRow, seed^0x3c6ef372)
			ply := 0.5 + 0.5*math.Sin(2.0*math.Pi*(3.0*tX+0.7*normT+phaseOff))
			best = tkntLoopHit{
				height: h,
				mask:   math.Max(best.mask, m),
				ply:    ply,
				trans:  tkntClamp(normT, -1, 1),
				arc:    tX,
				col:    colIdx,
				row:    baseRow,
			}
		} else if m > best.mask {
			best.mask = m
		}
	}
	return best
}

// tkntShadeWool applies twisted ply micro-detail, fuzzy wool fiber noise, dye
// variation, and deep loop-valley AO to produce albedo, height, roughness, and mask.
func tkntShadeWool(p tkntParams, u, v float64, hit tkntLoopHit, baseCol tkntRGB, baseHeightScale, elevOffset float64) tkntSample {
	// Strictly periodic multi-octave fiber noise on the torus.
	pX := p.cols * 4
	pY := p.rows * 4
	fiberFine := tkntTileFBM(u, v, pX, pY, 3, p.seedU64^0x243f6a8885a308d3)
	fiberMicro := tkntTileNoise(u, v, pX*2, pY*2, p.seedU64^0x13198a2e03707344)
	dyeVar := tkntTileNoise(u, v, tkntMaxInt(2, p.cols/2), tkntMaxInt(2, p.rows/2), p.seedU64^0xa4093822299f31d0)
	stitchVar := tkntCellHash(hit.col, hit.row, p.seedU64^0x082efa98ec4e6c89)

	// Twisted ply relief + fuzz micro-displacement.
	plyBump := (hit.ply - 0.5) * (0.09 + 0.08*p.fuzz)
	fuzzBump := (fiberFine - 0.5) * 0.14 * p.fuzz
	// Soft fuzzy halo extending slightly into stitch valleys when fuzz > 0.
	haloNoise := tkntSmoothstep(0.38, 0.88, fiberMicro) * p.fuzz * 0.28
	mask := tkntClamp(hit.mask+(1.0-hit.mask)*haloNoise*tkntSmoothstep(0.05, 0.45, hit.height+0.25), 0, 1)

	h := tkntClamp(elevOffset+baseHeightScale*hit.height+plyBump*hit.mask+fuzzBump*mask, 0, 1)

	// Valley ambient occlusion: deep shadow between loops and inside V-notches.
	ao := 0.24 + 0.76*math.Pow(tkntClamp(h, 0, 1), 0.65)
	// Directional soft grazing highlight across yarn crown + ply sheen.
	crownLight := 0.86 + 0.18*hit.height + 0.10*(hit.ply-0.5)*(0.5+0.5*p.fuzz)
	// Wool fuzz scatters soft diffuse light on strand edges (velvet/rim lift).
	fuzzRim := p.fuzz * 0.12 * (1.0 - math.Abs(hit.trans)*0.5) * (0.5 + 0.5*fiberFine)

	// Subtle per-stitch and macro dye variation.
	tint := 0.93 + 0.09*dyeVar + 0.05*(stitchVar-0.5)
	shade := ao * crownLight * tint

	// Background dark backing inside stitch gaps.
	gapCol := tkntRGB{
		r: baseCol.r * 0.16,
		g: baseCol.g * 0.16,
		b: baseCol.b * 0.16,
	}
	yarnCol := tkntRGB{
		r: tkntClamp(baseCol.r*shade+fuzzRim*(0.35+0.65*baseCol.r), 0, 1),
		g: tkntClamp(baseCol.g*shade+fuzzRim*(0.35+0.65*baseCol.g), 0, 1),
		b: tkntClamp(baseCol.b*shade+fuzzRim*(0.35+0.65*baseCol.b), 0, 1),
	}
	albedo := tkntLerpRGB(gapCol, yarnCol, mask)

	// Wool roughness: ultra-matte ~0.88..0.96, slightly rougher with more fuzz and in gaps.
	rough := 0.89 + 0.06*p.fuzz + 0.03*(fiberFine-0.5) - 0.025*hit.ply*hit.mask
	rough = tkntLerp(0.97, tkntClamp(rough, 0.80, 0.99), mask)

	return tkntSample{
		albedo:    albedo,
		height:    h,
		roughness: rough,
		mask:      mask,
	}
}

func tkntEvalStockinette(p tkntParams, u, v float64) tkntSample {
	hit := tkntEvalVLoopCell(u, v, p.cols, p.rows, 0.25, p.seedU64)
	// Subtle heathered wool blend of color1 with micro-flecks of color2.
	heather := tkntTileNoise(u, v, p.cols*3, p.rows*3, p.seedU64^0x77712345)
	fleck := tkntSmoothstep(0.68, 0.95, heather) * (0.14 + 0.10*p.fuzz)
	yarnCol := tkntLerpRGB(p.color1, p.color2, fleck)
	return tkntShadeWool(p, u, v, hit, yarnCol, 0.92, 0.04)
}

func tkntEvalRib(p tkntParams, u, v float64) tkntSample {
	// Ensure an even number of rib columns so knit/purl alternation wraps seamlessly.
	effCols := p.cols
	if effCols%2 != 0 {
		effCols++
	}
	colIdx := tkntModInt(int(math.Floor(u*float64(effCols))), effCols)
	isKnitCol := colIdx%2 == 0

	// Smooth rib macro-wave across columns (elevates knit ridges, recesses purl valleys).
	ribPhase := math.Cos(2.0 * math.Pi * u * float64(effCols) * 0.5)
	macroElev := 0.14 * (0.5 + 0.5*ribPhase)

	if isKnitCol {
		hit := tkntEvalVLoopCell(u, v, effCols, p.rows, 0.27, p.seedU64)
		heather := tkntTileNoise(u, v, effCols*3, p.rows*3, p.seedU64^0x51a9c3)
		yarnCol := tkntLerpRGB(p.color1, p.color2, tkntSmoothstep(0.74, 0.96, heather)*0.12)
		return tkntShadeWool(p, u, v, hit, yarnCol, 0.82, 0.12+macroElev*0.4)
	}

	// Recessed purl rib column.
	hit := tkntEvalPurlCell(u, v, effCols, p.rows, 0.30, p.seedU64^0x6a09e667)
	purlCol := tkntLerpRGB(p.color1, p.color2, 0.22)
	return tkntShadeWool(p, u, v, hit, purlCol, 0.62, 0.02)
}

func tkntEvalCable(p tkntParams, u, v float64) tkntSample {
	// Integer number of Aran cable bays across [0,1) for exact horizontal wrap.
	bays := tkntMaxInt(1, p.cols/4)
	// Integer number of braid twists along [0,1) for exact vertical wrap.
	twists := tkntMaxInt(1, p.rows/4)

	fu := u * float64(bays)
	bayIdx := tkntModInt(int(math.Floor(fu)), bays)
	bx := fu - math.Floor(fu) // [0, 1) within one cable bay

	// Flanking seed-stitch / moss-stitch purl channels on edges of each bay.
	seedCols := bays * 4
	seedRows := p.rows
	seedHit := tkntEvalPurlCell(u, v, seedCols, seedRows, 0.28, p.seedU64^0xbb67ae85)
	// Alternate seed-stitch elevation slightly for authentic moss texture.
	sCol := tkntModInt(int(math.Floor(u*float64(seedCols))), seedCols)
	sRow := tkntModInt(int(math.Floor(v*float64(seedRows))), seedRows)
	seedBoost := 0.0
	if (sCol+sRow)%2 == 0 {
		seedBoost = 0.06
	}
	channelSample := tkntShadeWool(p, u, v, seedHit, tkntLerpRGB(p.color1, p.color2, 0.14), 0.50, 0.04+seedBoost)

	// Braided 2-strand Aran cable in the central 68% of the bay.
	angle := 2.0 * math.Pi * float64(twists) * v
	amp := 0.155
	strandRadius := 0.165

	bestH := -1.0
	bestHit := tkntLoopHit{}
	bestRibbon := 0.0

	for s := 0; s < 2; s++ {
		phase := angle
		if s == 1 {
			phase += math.Pi
		}
		cx := 0.5 + amp*math.Sin(phase)
		// Over/under z-depth modulation as the two strands cross.
		zOrder := 0.5 + 0.5*math.Cos(phase)
		// Local tangent slope dx/dv to orient perpendicular distance and fine knit ribs.
		slope := amp * math.Cos(phase) * float64(twists) / float64(bays)
		invCos := 1.0 / math.Sqrt(1.0+0.35*slope*slope)
		dx := (bx - cx) * invCos
		normT := dx / strandRadius
		absT := math.Abs(normT)
		if absT >= 1.15 {
			continue
		}

		var profile float64
		if absT < 1.0 {
			profile = math.Sqrt(math.Max(0, 1.0-absT*absT))
		}
		edgeMask := 1.0 - tkntSmoothstep(0.86, 1.12, absT)

		// Each thick cable rope consists of 3 fine parallel knit wales following the twist.
		subRib := 0.5 + 0.5*math.Cos(2.0*math.Pi*1.5*normT)
		// Longitudinal knit stitch ridges along the cable strand.
		arcCoord := v * float64(p.rows)
		stitchBump := 0.5 + 0.5*math.Sin(2.0*math.Pi*(arcCoord+0.35*math.Sin(phase)))
		ply := 0.5 + 0.5*math.Sin(2.0*math.Pi*(arcCoord*3.0+normT*2.2+float64(s)*0.5))

		// Cable elevation rises prominently above the recessed seed-stitch channels.
		elev := (0.44 + 0.36*zOrder) * (0.28 + 0.72*profile)
		elev += (0.07*subRib + 0.05*stitchBump) * profile

		if elev > bestH {
			bestH = elev
			bestRibbon = edgeMask
			bestHit = tkntLoopHit{
				height: tkntClamp(elev, 0, 1),
				mask:   edgeMask,
				ply:    ply,
				trans:  tkntClamp(normT, -1, 1),
				arc:    arcCoord,
				col:    bayIdx*2 + s,
				row:    sRow,
			}
		}
	}

	if bestRibbon <= 0.001 {
		return channelSample
	}

	cableCol := tkntLerpRGB(p.color1, p.color2, 0.06*(1.0-math.Abs(bestHit.trans)))
	cableSample := tkntShadeWool(p, u, v, bestHit, cableCol, 0.88, 0.10)

	// Blend cable over recessed seed-stitch channel with subtle cast-shadow AO along the cable skirt.
	blend := tkntSmoothstep(0.0, 1.0, bestRibbon)
	return tkntSample{
		albedo:    tkntLerpRGB(channelSample.albedo, cableSample.albedo, blend),
		height:    tkntLerp(channelSample.height, cableSample.height, blend),
		roughness: tkntLerp(channelSample.roughness, cableSample.roughness, blend),
		mask:      math.Max(channelSample.mask, cableSample.mask),
	}
}

// tkntNordicPattern16 is a classic 16x16 Fair-Isle winter snowflake & stepped
// diamond sweater stitch motif (1 = color2 accent yarn, 0 = color1 base yarn).
var tkntNordicPattern16 = [16]uint16{
	0b0000000000000000, // 0: base border
	0b1010101010101010, // 1: dotted Fair-Isle band
	0b0000000100000000, // 2: diamond apex
	0b0000001010000000, // 3: stepped diamond
	0b1000010101000001, // 4: corner chevron + diamond + star tip
	0b0100100100100010, // 5: snowflake diagonal
	0b0011001110011000, // 6: snowflake arms
	0b0000111011100000, // 7: snowflake center horizontal
	0b0011001110011000, // 8: snowflake arms (symmetric)
	0b0100100100100010, // 9: snowflake diagonal
	0b1000010101000001, // 10: corner chevron + diamond + star tip
	0b0000001010000000, // 11: stepped diamond
	0b0000000100000000, // 12: diamond apex
	0b0000000000000000, // 13: base spacer
	0b0101010101010101, // 14: alternating dotted band
	0b0000000000000000, // 15: base border
}

func tkntNordicIsAccent(col, row, cols, rows int) bool {
	// Map wrapped stitch coordinates into the 16x16 Fair-Isle motif using integer
	// repeat counts so the pattern wraps seamlessly for any (cols, rows).
	repX := tkntMaxInt(1, (cols+8)/16)
	repY := tkntMaxInt(1, (rows+8)/16)
	mx := tkntModInt(int(math.Floor(float64(col)*float64(repX)*16.0/float64(cols))), 16)
	my := tkntModInt(int(math.Floor(float64(row)*float64(repY)*16.0/float64(rows))), 16)
	return (tkntNordicPattern16[my]>>(15-uint(mx)))&1 == 1
}

func tkntEvalNordic(p tkntParams, u, v float64) tkntSample {
	hit := tkntEvalVLoopCell(u, v, p.cols, p.rows, 0.255, p.seedU64)
	// Assign crisp per-stitch Fair-Isle yarn color from the winning stitch cell.
	yarnCol := p.color1
	if tkntNordicIsAccent(hit.col, hit.row, p.cols, p.rows) {
		yarnCol = p.color2
	}
	return tkntShadeWool(p, u, v, hit, yarnCol, 0.92, 0.04)
}

func tkntEvalWicker(p tkntParams, u, v float64) tkntSample {
	// Enforce even warp/weft reed counts so over-under basketweave alternates seamlessly.
	effCols := p.cols
	if effCols%2 != 0 {
		effCols++
	}
	effRows := p.rows
	if effRows%2 != 0 {
		effRows++
	}

	fu := u * float64(effCols)
	fv := v * float64(effRows)
	col := tkntModInt(int(math.Floor(fu)), effCols)
	row := tkntModInt(int(math.Floor(fv)), effRows)
	lx := fu - math.Floor(fu)
	ly := fv - math.Floor(fv)

	// Reed geometry: flattened wide rattan strips with crisp bevels and narrow dark weave gaps.
	reedHalfW := 0.42
	dxWarp := math.Abs(lx-0.5) / reedHalfW
	dyWeft := math.Abs(ly-0.5) / reedHalfW

	warpOver := (col+row)%2 == 0

	// Smooth sinusoidal arch over/under across the crossing reed.
	var warpArch, weftArch float64
	if warpOver {
		warpArch = 0.62 + 0.34*math.Sin(math.Pi*ly)
		weftArch = 0.34 - 0.14*math.Sin(math.Pi*lx)
	} else {
		warpArch = 0.34 - 0.14*math.Sin(math.Pi*ly)
		weftArch = 0.62 + 0.34*math.Sin(math.Pi*lx)
	}

	// Flattened superellipse cross-section for split rattan cane strips.
	warpMask := 1.0 - tkntSmoothstep(0.90, 1.06, dxWarp)
	weftMask := 1.0 - tkntSmoothstep(0.90, 1.06, dyWeft)

	warpProfile := 0.0
	if dxWarp < 1.0 {
		warpProfile = math.Pow(math.Max(0, 1.0-math.Pow(dxWarp, 2.6)), 0.42)
	}
	weftProfile := 0.0
	if dyWeft < 1.0 {
		weftProfile = math.Pow(math.Max(0, 1.0-math.Pow(dyWeft, 2.6)), 0.42)
	}

	warpH := warpArch * warpProfile * warpMask
	weftH := weftArch * weftProfile * weftMask

	// Pick whichever reed is on top at this pixel.
	isWarp := warpH >= weftH
	h := weftH
	mask := math.Max(warpMask, weftMask)
	alongCoord := u
	acrossCoord := dyWeft
	reedID := row
	if isWarp {
		h = warpH
		alongCoord = v
		acrossCoord = dxWarp
		reedID = col
	}

	// Longitudinal cane/bamboo wood-grain striations along the reed length (strictly periodic).
	var grain float64
	if isWarp {
		grain = tkntTileFBM(u, v, effCols*10, effRows*2, 3, p.seedU64^0x4a39b70d)
	} else {
		grain = tkntTileFBM(u, v, effCols*2, effRows*10, 3, p.seedU64^0x8b4e2f19)
	}
	caneRidges := 0.5 + 0.5*math.Sin(2.0*math.Pi*(acrossCoord*5.0+0.25*grain))
	reedTone := tkntCellHash(reedID, tkntBoolInt(isWarp), p.seedU64^0x1234abcd)

	// Fine splinter/fiber detail scaled by fuzz.
	splinter := (grain - 0.5) * (0.05 + 0.09*p.fuzz)
	h = tkntClamp(h+(caneRidges-0.5)*0.035*mask+splinter*mask, 0, 1)

	// Natural rattan coloration blending color1 (warp/primary) and color2 (weft/highlight).
	baseReed := p.color1
	if !isWarp {
		baseReed = tkntLerpRGB(p.color1, p.color2, 0.35)
	}
	// Highlight along the smooth cane crown and slight per-reed organic tint.
	highlight := tkntLerpRGB(baseReed, p.color2, 0.16*caneRidges*(1.0-acrossCoord*0.5))
	ao := 0.22 + 0.78*math.Pow(h, 0.58)
	shade := ao * (0.88 + 0.16*reedTone + 0.10*(grain-0.5))

	gapCol := tkntRGB{
		r: p.color1.r * 0.12,
		g: p.color1.g * 0.12,
		b: p.color1.b * 0.12,
	}
	reedCol := tkntRGB{
		r: tkntClamp(highlight.r*shade, 0, 1),
		g: tkntClamp(highlight.g*shade, 0, 1),
		b: tkntClamp(highlight.b*shade, 0, 1),
	}
	albedo := tkntLerpRGB(gapCol, reedCol, mask)

	// Varnished/natural rattan is noticeably smoother (~0.50..0.60) than fuzzy wool (~0.92).
	_ = alongCoord
	reedRough := 0.50 + 0.09*p.fuzz + 0.06*(grain-0.5) - 0.04*caneRidges
	rough := tkntLerp(0.84, tkntClamp(reedRough, 0.38, 0.78), mask)

	return tkntSample{
		albedo:    albedo,
		height:    h,
		roughness: rough,
		mask:      mask,
	}
}

func tkntBoolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// tkntTileFBM evaluates strictly periodic 2D fractional Brownian motion on [0,1)^2.
func tkntTileFBM(u, v float64, periodX, periodY, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px := periodX
	py := periodY
	for o := 0; o < octaves; o++ {
		sum += amp * tkntTileNoise(u, v, px, py, seed+uint64(o)*0x9e3779b97f4a7c15)
		norm += amp
		amp *= 0.5
		px *= 2
		py *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

// tkntTileNoise evaluates strictly periodic 2D value noise with integer tile periods.
func tkntTileNoise(u, v float64, periodX, periodY int, seed uint64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	fx := u * float64(periodX)
	fy := v * float64(periodY)
	ix0 := tkntModInt(int(math.Floor(fx)), periodX)
	iy0 := tkntModInt(int(math.Floor(fy)), periodY)
	ix1 := (ix0 + 1) % periodX
	iy1 := (iy0 + 1) % periodY

	tx := tkntFade(fx - math.Floor(fx))
	ty := tkntFade(fy - math.Floor(fy))

	n00 := tkntCellHash(ix0, iy0, seed)
	n10 := tkntCellHash(ix1, iy0, seed)
	n01 := tkntCellHash(ix0, iy1, seed)
	n11 := tkntCellHash(ix1, iy1, seed)

	nx0 := tkntLerp(n00, n10, tx)
	nx1 := tkntLerp(n01, n11, tx)
	return tkntLerp(nx0, nx1, ty)
}

func tkntCellHash(x, y int, seed uint64) float64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^ (uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f)
	h = tkntSplitMix64(h)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tkntSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tkntFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tkntSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tkntClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tkntLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tkntLerpRGB(a, b tkntRGB, t float64) tkntRGB {
	return tkntRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tkntClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tkntModInt(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tkntMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tkntQuantizeU8(v float64) uint8 {
	c := tkntClamp(v, 0, 1)
	return uint8(math.Round(c * 255.0))
}

func tkntRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

func tkntParseHexColor(raw string) (tkntRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) == 3 {
		s = string([]byte{s[0], s[0], s[1], s[1], s[2], s[2]})
	}
	if len(s) != 6 {
		return tkntRGB{}, "", fmt.Errorf("invalid hex color %q (want #RRGGBB or #RGB)", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tkntRGB{}, "", fmt.Errorf("invalid hex color %q: %w", raw, err)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tkntRGB{r: r, g: g, b: b}, "#" + strings.ToLower(s), nil
}

// tkntSeamMAE computes normalized mean absolute RGB difference across left-right
// and top-bottom wrap edges.
func tkntSeamMAE(img *image.NRGBA) (float64, float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0, 0
	}
	hSum := 0.0
	for y := 0; y < h; y++ {
		oL := y * img.Stride
		oR := oL + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0])-float64(img.Pix[oR+0])) +
			math.Abs(float64(img.Pix[oL+1])-float64(img.Pix[oR+1])) +
			math.Abs(float64(img.Pix[oL+2])-float64(img.Pix[oR+2]))
	}
	vSum := 0.0
	rowBot := (h - 1) * img.Stride
	for x := 0; x < w; x++ {
		oT := x * 4
		oB := rowBot + oT
		vSum += math.Abs(float64(img.Pix[oT+0])-float64(img.Pix[oB+0])) +
			math.Abs(float64(img.Pix[oT+1])-float64(img.Pix[oB+1])) +
			math.Abs(float64(img.Pix[oT+2])-float64(img.Pix[oB+2]))
	}
	return hSum / float64(h*3*255), vSum / float64(w*3*255)
}
