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

// TexLeatherMode names a procedural leather or hide surface synthesis mode for GenerateTexLeather.
type TexLeatherMode string

const (
	TexLeatherPebbled   TexLeatherMode = "pebbled"
	TexLeatherCrocodile TexLeatherMode = "crocodile"
	TexLeatherStitched  TexLeatherMode = "stitched"
	TexLeatherSuede     TexLeatherMode = "suede"
)

// TexLeatherPreset names a built-in leather or hide color palette preset.
type TexLeatherPreset string

const (
	TexLeatherPresetSaddleBrown    TexLeatherPreset = "saddle-brown"
	TexLeatherPresetObsidianBlack  TexLeatherPreset = "obsidian-black"
	TexLeatherPresetOxbloodRed     TexLeatherPreset = "oxblood-red"
	TexLeatherPresetTanVintage     TexLeatherPreset = "tan-vintage"
	TexLeatherPresetEmeraldHide    TexLeatherPreset = "emerald-hide"
	TexLeatherPresetIvoryParchment TexLeatherPreset = "ivory-parchment"
)

const (
	DefaultTexLeatherWidth  = 512
	DefaultTexLeatherHeight = 512
	MinTexLeatherDim        = 16
	MaxTexLeatherDim        = 4096
	DefaultTexLeatherMode   = TexLeatherPebbled
	DefaultTexLeatherPreset = TexLeatherPresetSaddleBrown
	DefaultTexLeatherScale  = 12
	MinTexLeatherScale      = 2
	MaxTexLeatherScale      = 64
	DefaultTexLeatherWear   = 0.25
	MinTexLeatherWear       = 0.0
	MaxTexLeatherWear       = 1.0
	DefaultTexLeatherSeed   = int64(1)
)

// ListTexLeatherModes returns all supported leather synthesis modes in canonical order.
func ListTexLeatherModes() []string {
	return []string{
		string(TexLeatherPebbled),
		string(TexLeatherCrocodile),
		string(TexLeatherStitched),
		string(TexLeatherSuede),
	}
}

// ParseTexLeatherMode validates and normalizes a leather synthesis mode name.
func ParseTexLeatherMode(raw string) (TexLeatherMode, error) {
	m := TexLeatherMode(strings.ToLower(strings.TrimSpace(raw)))
	switch m {
	case TexLeatherPebbled, TexLeatherCrocodile, TexLeatherStitched, TexLeatherSuede:
		return m, nil
	default:
		return "", fmt.Errorf("unknown gen tex leather mode %q (want %s)", raw, strings.Join(ListTexLeatherModes(), ", "))
	}
}

// ListTexLeatherPresets returns all supported leather color presets in canonical order.
func ListTexLeatherPresets() []string {
	return []string{
		string(TexLeatherPresetSaddleBrown),
		string(TexLeatherPresetObsidianBlack),
		string(TexLeatherPresetOxbloodRed),
		string(TexLeatherPresetTanVintage),
		string(TexLeatherPresetEmeraldHide),
		string(TexLeatherPresetIvoryParchment),
	}
}

// ParseTexLeatherPreset validates and normalizes a leather preset name.
func ParseTexLeatherPreset(raw string) (TexLeatherPreset, error) {
	p := TexLeatherPreset(strings.ToLower(strings.TrimSpace(raw)))
	switch p {
	case TexLeatherPresetSaddleBrown, TexLeatherPresetObsidianBlack, TexLeatherPresetOxbloodRed,
		TexLeatherPresetTanVintage, TexLeatherPresetEmeraldHide, TexLeatherPresetIvoryParchment:
		return p, nil
	default:
		return "", fmt.Errorf("unknown gen tex leather preset %q (want %s)", raw, strings.Join(ListTexLeatherPresets(), ", "))
	}
}

// TexLeatherOptions configures GenerateTexLeather and GenerateTexLeatherFile.
type TexLeatherOptions struct {
	Width     int
	Height    int
	Mode      TexLeatherMode
	Preset    TexLeatherPreset
	Scale     int
	Wear      float64
	HeightMap bool
	Seed      int64
}

// DefaultTexLeatherOptions returns TexLeatherOptions populated with defaults.
func DefaultTexLeatherOptions() TexLeatherOptions {
	return TexLeatherOptions{
		Width:  DefaultTexLeatherWidth,
		Height: DefaultTexLeatherHeight,
		Mode:   DefaultTexLeatherMode,
		Preset: DefaultTexLeatherPreset,
		Scale:  DefaultTexLeatherScale,
		Wear:   DefaultTexLeatherWear,
		Seed:   DefaultTexLeatherSeed,
	}
}

// TexLeatherReport summarizes a generated seamless procedural leather texture.
type TexLeatherReport struct {
	Output           string  `json:"output,omitempty"`
	Width            int     `json:"width"`
	Height           int     `json:"height"`
	Mode             string  `json:"mode"`
	Preset           string  `json:"preset"`
	Scale            int     `json:"scale"`
	HeightMap        bool    `json:"heightMap"`
	MeanLuminance    float64 `json:"meanLuminance"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tltrPalette struct {
	base      [3]float64
	crease    [3]float64
	highlight [3]float64
	scuff     [3]float64
	stitch    [3]float64
}

type tltrParams struct {
	width     int
	height    int
	mode      TexLeatherMode
	preset    TexLeatherPreset
	scale     int
	wear      float64
	palette   tltrPalette
	heightMap bool
	seed      int64
}

type tltrSample struct {
	rgb    [3]float64
	height float64
}

type tltrVoronoi struct {
	f1     float64
	f2     float64
	edge   float64
	cellID float64
}

// GenerateTexLeather synthesizes a strictly 2D-periodic seamless leather or hide PBR albedo
// or grayscale height/bump map.
func GenerateTexLeather(opts TexLeatherOptions) (*image.NRGBA, TexLeatherReport, error) {
	p, err := tltrResolve(opts)
	if err != nil {
		return nil, TexLeatherReport{}, err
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
			s := tltrEval(p, u, v)

			var r8, g8, b8 uint8
			if p.heightMap {
				v8 := tltrQuantizeU8(s.height)
				r8, g8, b8 = v8, v8, v8
			} else {
				r8 = tltrQuantizeU8(s.rgb[0])
				g8 = tltrQuantizeU8(s.rgb[1])
				b8 = tltrQuantizeU8(s.rgb[2])
			}

			o := rowOff + x*4
			img.Pix[o+0] = r8
			img.Pix[o+1] = g8
			img.Pix[o+2] = b8
			img.Pix[o+3] = 255

			lumaSum += (0.2126*float64(r8) + 0.7152*float64(g8) + 0.0722*float64(b8)) / 255.0
		}
	}

	hDiff, vDiff := tltrSeamMAE(img)
	report := TexLeatherReport{
		Width:            p.width,
		Height:           p.height,
		Mode:             string(p.mode),
		Preset:           string(p.preset),
		Scale:            p.scale,
		HeightMap:        p.heightMap,
		MeanLuminance:    tltrRound6(lumaSum / float64(p.width*p.height)),
		SeamlessEdgeDiff: tltrRound6(0.5 * (hDiff + vDiff)),
	}
	return img, report, nil
}

// GenerateTexLeatherFile synthesizes a seamless leather texture and writes it atomically as PNG.
func GenerateTexLeatherFile(outPath string, opts TexLeatherOptions) (TexLeatherReport, error) {
	if strings.TrimSpace(outPath) == "" {
		return TexLeatherReport{}, fmt.Errorf("media: output path is required")
	}
	img, report, err := GenerateTexLeather(opts)
	if err != nil {
		return TexLeatherReport{}, err
	}
	dir := filepath.Dir(outPath)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return TexLeatherReport{}, fmt.Errorf("media: create output directory %s: %w", dir, err)
		}
	}
	if err := mediaexr.WritePNG(outPath, img); err != nil {
		return TexLeatherReport{}, err
	}
	report.Output = outPath
	return report, nil
}

func tltrResolve(opts TexLeatherOptions) (tltrParams, error) {
	w := opts.Width
	if w == 0 {
		w = DefaultTexLeatherWidth
	}
	if w < MinTexLeatherDim || w > MaxTexLeatherDim {
		return tltrParams{}, fmt.Errorf("media: width must be between %d and %d, got %d", MinTexLeatherDim, MaxTexLeatherDim, w)
	}

	h := opts.Height
	if h == 0 {
		h = DefaultTexLeatherHeight
	}
	if h < MinTexLeatherDim || h > MaxTexLeatherDim {
		return tltrParams{}, fmt.Errorf("media: height must be between %d and %d, got %d", MinTexLeatherDim, MaxTexLeatherDim, h)
	}

	mode := opts.Mode
	if strings.TrimSpace(string(mode)) == "" {
		mode = DefaultTexLeatherMode
	}
	mode, err := ParseTexLeatherMode(string(mode))
	if err != nil {
		return tltrParams{}, fmt.Errorf("media: %w", err)
	}

	preset := opts.Preset
	if strings.TrimSpace(string(preset)) == "" {
		preset = DefaultTexLeatherPreset
	}
	preset, err = ParseTexLeatherPreset(string(preset))
	if err != nil {
		return tltrParams{}, fmt.Errorf("media: %w", err)
	}

	scale := opts.Scale
	if scale == 0 {
		scale = DefaultTexLeatherScale
	}
	if scale < MinTexLeatherScale || scale > MaxTexLeatherScale {
		return tltrParams{}, fmt.Errorf("media: scale must be between %d and %d, got %d", MinTexLeatherScale, MaxTexLeatherScale, scale)
	}

	wear := opts.Wear
	if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < MinTexLeatherWear || wear > MaxTexLeatherWear {
		return tltrParams{}, fmt.Errorf("media: wear must be between %g and %g, got %v", MinTexLeatherWear, MaxTexLeatherWear, wear)
	}

	return tltrParams{
		width:     w,
		height:    h,
		mode:      mode,
		preset:    preset,
		scale:     scale,
		wear:      wear,
		palette:   tltrPresetPalette(preset),
		heightMap: opts.HeightMap,
		seed:      opts.Seed,
	}, nil
}

func tltrPresetPalette(preset TexLeatherPreset) tltrPalette {
	switch preset {
	case TexLeatherPresetObsidianBlack:
		return tltrPalette{
			base:      tltrMustHex("#27292e"),
			crease:    tltrMustHex("#0e1013"),
			highlight: tltrMustHex("#4d535e"),
			scuff:     tltrMustHex("#5e6168"),
			stitch:    tltrMustHex("#9da4ad"),
		}
	case TexLeatherPresetOxbloodRed:
		return tltrPalette{
			base:      tltrMustHex("#6c1e26"),
			crease:    tltrMustHex("#2b090e"),
			highlight: tltrMustHex("#9e3c43"),
			scuff:     tltrMustHex("#b4655c"),
			stitch:    tltrMustHex("#d9c29e"),
		}
	case TexLeatherPresetTanVintage:
		return tltrPalette{
			base:      tltrMustHex("#b58149"),
			crease:    tltrMustHex("#59391b"),
			highlight: tltrMustHex("#d8ab74"),
			scuff:     tltrMustHex("#e4c599"),
			stitch:    tltrMustHex("#f0e4cc"),
		}
	case TexLeatherPresetEmeraldHide:
		return tltrPalette{
			base:      tltrMustHex("#245c40"),
			crease:    tltrMustHex("#0d261a"),
			highlight: tltrMustHex("#478f69"),
			scuff:     tltrMustHex("#74a883"),
			stitch:    tltrMustHex("#cfc9a3"),
		}
	case TexLeatherPresetIvoryParchment:
		return tltrPalette{
			base:      tltrMustHex("#cfc2a5"),
			crease:    tltrMustHex("#756850"),
			highlight: tltrMustHex("#eae1cc"),
			scuff:     tltrMustHex("#f4eedf"),
			stitch:    tltrMustHex("#8a7759"),
		}
	default: // TexLeatherPresetSaddleBrown
		return tltrPalette{
			base:      tltrMustHex("#7d4825"),
			crease:    tltrMustHex("#331a0b"),
			highlight: tltrMustHex("#b37446"),
			scuff:     tltrMustHex("#c99668"),
			stitch:    tltrMustHex("#ded0b1"),
		}
	}
}

func tltrEval(p tltrParams, u, v float64) tltrSample {
	u = u - math.Floor(u)
	v = v - math.Floor(v)

	switch p.mode {
	case TexLeatherCrocodile:
		return tltrEvalCrocodile(p, u, v)
	case TexLeatherStitched:
		return tltrEvalStitched(p, u, v)
	case TexLeatherSuede:
		return tltrEvalSuede(p, u, v)
	default:
		return tltrEvalPebbled(p, u, v)
	}
}

// tltrEvalPebbled synthesizes full-grain tumbled leather with organic cellular Voronoi
// grain islands, micro-creases, warm sheen variation, and optional wear patina.
func tltrEvalPebbled(p tltrParams, u, v float64) tltrSample {
	cellFreq := p.scale
	warpFreq := tltrClampInt(p.scale/2, 2, 32)
	warpAmp := 0.20 / float64(cellFreq)

	wx := (tltrPeriodicFBM(u, v, warpFreq, warpFreq, 2, p.seed+101) - 0.5) * 2.0 * warpAmp
	wy := (tltrPeriodicFBM(u, v, warpFreq, warpFreq, 2, p.seed+211) - 0.5) * 2.0 * warpAmp
	wu := u + wx
	wv := v + wy

	// Primary tumbled grain islands and secondary micro-pebble sub-grain.
	vor := tltrPeriodicVoronoi(wu, wv, cellFreq, cellFreq, p.seed+307)
	microFreq := tltrClampInt(cellFreq*2, 4, 128)
	microVor := tltrPeriodicVoronoi(wu, wv, microFreq, microFreq, p.seed+409)

	// Domed pebble profile: bright raised island interior, sharp recessed crease at cell edges.
	pebbleDome := tltrSmoothstep(0.03, 0.24, vor.edge)
	crown := math.Pow(pebbleDome, 0.72) * (1.0 - 0.28*tltrClamp01(vor.f1))
	microCrease := tltrSmoothstep(0.02, 0.16, microVor.edge)

	// Macro hide tension creases and natural tonal mottling.
	macroFreq := tltrClampInt(p.scale/2, 2, 16)
	mottle := tltrPeriodicFBM(u, v, macroFreq, macroFreq, 3, p.seed+521)
	poreFreq := tltrClampInt(cellFreq*4, 8, 192)
	pore := tltrPeriodicNoise(u, v, poreFreq, poreFreq, p.seed+631)

	// Distress creases and raised scuff patina driven by Wear.
	wearCrease, wearScuff := tltrWearFields(u, v, p.scale, p.wear, p.seed+743)

	cellTone := (vor.cellID - 0.5) * 0.10
	height := 0.16 + 0.68*crown*(0.86+0.14*microCrease) + 0.08*(mottle-0.5) + 0.04*(pore-0.5)
	height -= wearCrease * (0.28 * p.wear)
	height = tltrClamp01(height)

	// Shade from deep creases through base leather to warm crown sheen.
	col := tltrLerpRGB(p.palette.crease, p.palette.base, tltrSmoothstep(0.12, 0.58, height))
	sheenMask := tltrSmoothstep(0.55, 0.90, crown) * (0.55 + 0.45*mottle)
	col = tltrLerpRGB(col, p.palette.highlight, sheenMask*0.42)
	col = tltrAddRGB(col, cellTone+(mottle-0.5)*0.08+(pore-0.5)*0.03)

	if p.wear > 0 {
		col = tltrLerpRGB(col, p.palette.crease, wearCrease*p.wear*0.58)
		scuffMask := wearScuff * tltrSmoothstep(0.35, 0.80, crown) * p.wear
		col = tltrLerpRGB(col, p.palette.scuff, scuffMask*0.62)
	}

	return tltrSample{rgb: col, height: height}
}

// tltrEvalCrocodile synthesizes armored rectangular/oval alligator hide scutes separated
// by deep flexible skin grooves.
func tltrEvalCrocodile(p tltrParams, u, v float64) tltrSample {
	cols := p.scale
	rows := p.scale
	if rows < 2 {
		rows = 2
	}

	// Gentle periodic warp gives organic hide curvature without breaking tileability.
	warpFreq := tltrClampInt(p.scale/2, 2, 16)
	warpAmp := 0.08 / float64(p.scale)
	wu := u + (tltrPeriodicFBM(u, v, warpFreq, warpFreq, 2, p.seed+1009)-0.5)*2.0*warpAmp
	wv := v + (tltrPeriodicFBM(u, v, warpFreq, warpFreq, 2, p.seed+1103)-0.5)*2.0*warpAmp

	gx := wu * float64(cols)
	gy := wv * float64(rows)
	baseIx := int(math.Floor(gx))
	baseIy := int(math.Floor(gy))

	bestPlate := 0.0
	bestRidge := 0.0
	bestCellHash := 0.5

	for dy := -1; dy <= 1; dy++ {
		ry := baseIy + dy
		wy := tltrMod(ry, rows)
		// Subtle alternating horizontal shift mimics natural belly/flank scute rows.
		rowShift := 0.0
		if wy&1 == 1 {
			rowShift = 0.28
		}
		for dx := -1; dx <= 1; dx++ {
			rx := baseIx + dx
			wx := tltrMod(rx, cols)

			jx := (tltrHash2F(wx, wy, p.seed+1201) - 0.5) * 0.22
			jy := (tltrHash2F(wx, wy, p.seed+1301) - 0.5) * 0.18
			cx := float64(rx) + 0.5 + rowShift + jx
			cy := float64(ry) + 0.5 + jy

			px := gx - cx
			py := gy - cy

			// Slight per-plate rotation and aspect variation.
			ang := (tltrHash2F(wx, wy, p.seed+1409) - 0.5) * 0.24
			ca, sa := math.Cos(ang), math.Sin(ang)
			lx := px*ca - py*sa
			ly := px*sa + py*ca

			halfX := 0.42 + (tltrHash2F(wx, wy, p.seed+1511)-0.5)*0.08
			halfY := 0.40 + (tltrHash2F(wx, wy, p.seed+1601)-0.5)*0.08

			// Superellipse distance yields rounded rectangular/oval alligator plates.
			ax := math.Abs(lx) / halfX
			ay := math.Abs(ly) / halfY
			superDist := math.Pow(math.Pow(ax, 3.2)+math.Pow(ay, 3.2), 1.0/3.2)

			if superDist < 1.0 {
				bevel := tltrSmoothstep(1.0, 0.62, superDist)
				dome := math.Pow(tltrClamp01(1.0-0.55*superDist*superDist), 0.7) * bevel
				// Subtle longitudinal dorsal keel on each scute.
				keel := math.Exp(-math.Pow(lx/(halfX*0.24), 2.0)) * tltrSmoothstep(1.0, 0.35, ay) * bevel
				if dome > bestPlate {
					bestPlate = dome
					bestRidge = keel
					bestCellHash = tltrHash2F(wx, wy, p.seed+1709)
				}
			}
		}
	}

	// Fine scale micro-grain inside plates and pebbled flexible skin inside grooves.
	fineFreq := tltrClampInt(p.scale*4, 16, 192)
	plateGrain := tltrPeriodicFBM(u, v, fineFreq, fineFreq, 2, p.seed+1801)
	grooveVor := tltrPeriodicVoronoi(u, v, tltrClampInt(p.scale*3, 8, 128), tltrClampInt(p.scale*3, 8, 128), p.seed+1907)
	grooveSkin := tltrSmoothstep(0.04, 0.22, grooveVor.edge)

	wearCrease, wearScuff := tltrWearFields(u, v, p.scale, p.wear, p.seed+2003)

	plateMask := tltrSmoothstep(0.05, 0.35, bestPlate)
	grooveH := 0.08 + 0.14*grooveSkin
	plateH := 0.24 + 0.62*bestPlate + 0.10*bestRidge + 0.04*(plateGrain-0.5)
	height := tltrLerp(grooveH, plateH, plateMask)
	height -= wearCrease * (0.18 * p.wear)
	height = tltrClamp01(height)

	grooveCol := tltrLerpRGB(p.palette.crease, tltrScaleRGB(p.palette.base, 0.58), grooveSkin*0.55)
	plateCol := tltrLerpRGB(p.palette.base, p.palette.highlight, tltrClamp01(0.30*bestPlate+0.38*bestRidge))
	plateCol = tltrAddRGB(plateCol, (bestCellHash-0.5)*0.11+(plateGrain-0.5)*0.05)

	col := tltrLerpRGB(grooveCol, plateCol, plateMask)
	if p.wear > 0 {
		col = tltrLerpRGB(col, p.palette.crease, wearCrease*p.wear*0.45)
		scuffMask := wearScuff * tltrSmoothstep(0.45, 0.90, bestPlate+0.3*bestRidge) * p.wear
		col = tltrLerpRGB(col, p.palette.scuff, scuffMask*0.65)
	}

	return tltrSample{rgb: col, height: height}
}

// tltrEvalStitched synthesizes paneled saddle/upholstery leather patches separated by
// recessed seam folds and crisp dashed thread stitching.
func tltrEvalStitched(p tltrParams, u, v float64) tltrSample {
	// Integer panel count guarantees exact 2D periodicity.
	panels := (p.scale + 1) / 3
	if panels < 2 {
		panels = 2
	}
	if panels > 16 {
		panels = 16
	}

	fx := u * float64(panels)
	fy := v * float64(panels)
	ix := tltrMod(int(math.Floor(fx)), panels)
	iy := tltrMod(int(math.Floor(fy)), panels)
	lx := fx - math.Floor(fx)
	ly := fy - math.Floor(fy)

	dEdgeX := math.Min(lx, 1.0-lx)
	dEdgeY := math.Min(ly, 1.0-ly)
	dEdge := math.Min(dEdgeX, dEdgeY)

	// Recessed seam fold and cushioned panel crown.
	seamMask := 1.0 - tltrSmoothstep(0.0, 0.036, dEdge)
	foldBevel := tltrSmoothstep(0.015, 0.14, dEdge)
	pillowX := math.Sin(math.Pi * lx)
	pillowY := math.Sin(math.Pi * ly)
	cushion := math.Pow(tltrClamp01(pillowX*pillowY), 0.30)

	// Crisp double-row saddle stitching running parallel to each panel seam.
	const stitchOffset = 0.068
	const stitchHalfW = 0.013
	dashesPerPanel := 8.0

	stitchH := 0.0
	stitchMask := 0.0
	holeMask := 0.0

	// Evaluate horizontal and vertical stitch tracks independently so corners remain tidy.
	evalTrack := func(distToSeam, along float64) (float64, float64, float64) {
		// Keep stitches slightly away from the exact seam intersection.
		cornerFade := tltrSmoothstep(0.035, 0.065, math.Min(along, 1.0-along))
		perp := math.Abs(distToSeam - stitchOffset)
		if perp > stitchHalfW*2.2 || cornerFade <= 0 {
			return 0, 0, 0
		}
		seg := along * dashesPerPanel
		segF := seg - math.Floor(seg) // [0, 1)
		// Dash occupies [0.16, 0.84], needle holes at ends.
		dashPos := math.Abs(segF - 0.5)
		dashLen := 0.34
		alongMask := 1.0 - tltrSmoothstep(dashLen-0.06, dashLen+0.04, dashPos)
		widthProf := 0.0
		if perp < stitchHalfW {
			t := perp / stitchHalfW
			widthProf = math.Sqrt(1.0 - t*t)
		}
		thread := alongMask * widthProf * cornerFade
		// Small recessed needle-hole dimples at both ends of each dash.
		holeDist := math.Hypot((dashPos-dashLen)*0.08, perp)
		hole := (1.0 - tltrSmoothstep(0.004, 0.015, holeDist)) * cornerFade * (1.0 - thread)
		return thread, thread * (0.65 + 0.35*math.Sin(math.Pi*tltrClamp01((segF-0.16)/0.68))), hole
	}

	if dEdgeX < 0.12 {
		m, h, hole := evalTrack(dEdgeX, ly)
		if m > stitchMask {
			stitchMask = m
			stitchH = h
		}
		if hole > holeMask {
			holeMask = hole
		}
	}
	if dEdgeY < 0.12 {
		m, h, hole := evalTrack(dEdgeY, lx)
		if m > stitchMask {
			stitchMask = m
			stitchH = h
		}
		if hole > holeMask {
			holeMask = hole
		}
	}

	// Underlying full-grain leather surface inside each panel.
	grainFreq := tltrClampInt(p.scale*2, 8, 128)
	vor := tltrPeriodicVoronoi(u, v, grainFreq, grainFreq, p.seed+2207)
	pebble := tltrSmoothstep(0.03, 0.22, vor.edge)
	mottle := tltrPeriodicFBM(u, v, tltrClampInt(p.scale, 2, 32), tltrClampInt(p.scale, 2, 32), 3, p.seed+2311)
	wearCrease, wearScuff := tltrWearFields(u, v, p.scale, p.wear, p.seed+2417)

	panelHash := tltrHash2F(ix, iy, p.seed+2503)
	panelTone := (panelHash - 0.5) * 0.09

	height := 0.26 + 0.44*cushion*foldBevel + 0.14*pebble + 0.05*(mottle-0.5)
	height = tltrLerp(height, 0.06, seamMask)
	height = tltrLerp(height, 0.12, holeMask*0.85)
	height = tltrLerp(height, 0.94, stitchMask*0.85+stitchH*0.15)
	height -= wearCrease * (0.20 * p.wear) * (1.0 - stitchMask)
	height = tltrClamp01(height)

	leatherCol := tltrLerpRGB(p.palette.crease, p.palette.base, 0.45+0.55*pebble)
	leatherCol = tltrLerpRGB(leatherCol, p.palette.highlight, tltrSmoothstep(0.45, 0.92, cushion)*0.32)
	leatherCol = tltrAddRGB(leatherCol, panelTone+(mottle-0.5)*0.07)
	leatherCol = tltrLerpRGB(leatherCol, p.palette.crease, seamMask*0.82)
	leatherCol = tltrLerpRGB(leatherCol, p.palette.crease, holeMask*0.70)

	if p.wear > 0 {
		leatherCol = tltrLerpRGB(leatherCol, p.palette.crease, wearCrease*p.wear*0.48)
		scuffMask := wearScuff * tltrSmoothstep(0.35, 0.85, cushion) * (1.0 - seamMask) * p.wear
		leatherCol = tltrLerpRGB(leatherCol, p.palette.scuff, scuffMask*0.58)
	}

	threadShade := 0.78 + 0.26*stitchH
	threadCol := tltrScaleRGB(p.palette.stitch, threadShade)
	col := tltrLerpRGB(leatherCol, threadCol, stitchMask)

	return tltrSample{rgb: col, height: height}
}

// tltrEvalSuede synthesizes velvety brushed nubuck/suede with soft mottled nap shading
// and subtle wear creases.
func tltrEvalSuede(p tltrParams, u, v float64) tltrSample {
	macroFreq := tltrClampInt(p.scale/2, 2, 16)
	midFreq := tltrClampInt(p.scale, 4, 32)
	fineFreq := tltrClampInt(p.scale*4, 16, 192)
	fuzzFreq := tltrClampInt(p.scale*6, 24, 256)

	// Brushed nap patches: soft low-frequency mottling shifts suede velvet reflectance.
	napPatch := tltrPeriodicFBM(u, v, macroFreq, macroFreq, 3, p.seed+3001)
	napSwirl := tltrPeriodicFBM(u, v, midFreq, midFreq, 2, p.seed+3109)

	// Anisotropic directional micro-fibers (higher frequency across than along brush direction).
	fiberA := tltrPeriodicNoise(u, v, fineFreq, tltrClampInt(fineFreq/3, 6, 64), p.seed+3203)
	fiberB := tltrPeriodicNoise(u, v, tltrClampInt(fineFreq/3, 6, 64), fineFreq, p.seed+3307)
	brushed := tltrLerp(fiberA, fiberB, tltrSmoothstep(0.25, 0.75, napSwirl))
	powdery := tltrPeriodicNoise(u, v, fuzzFreq, fuzzFreq, p.seed+3407)

	// Soft wear creases and lighter rubbed suede nap.
	wearCrease, wearScuff := tltrWearFields(u, v, p.scale, p.wear, p.seed+3511)

	height := 0.34 + 0.26*napPatch + 0.16*brushed + 0.14*powdery
	height -= wearCrease * (0.28 * p.wear)
	height = tltrClamp01(height)

	// Suede has softer contrast and velvety powdery lift compared to glossy full-grain leather.
	baseVelvet := tltrLerpRGB(p.palette.crease, p.palette.base, 0.58+0.42*napPatch)
	napLift := tltrSmoothstep(0.32, 0.78, 0.55*napPatch+0.45*brushed)
	col := tltrLerpRGB(baseVelvet, p.palette.highlight, napLift*0.44)
	col = tltrAddRGB(col, (powdery-0.5)*0.07+(brushed-0.5)*0.05)

	if p.wear > 0 {
		col = tltrLerpRGB(col, p.palette.crease, wearCrease*p.wear*0.52)
		col = tltrLerpRGB(col, p.palette.scuff, wearScuff*p.wear*0.55)
	}

	return tltrSample{rgb: col, height: height}
}

// tltrWearFields returns periodic distress creases [0,1] and raised scuff patina [0,1].
func tltrWearFields(u, v float64, scale int, wear float64, seed int64) (crease, scuff float64) {
	if wear <= 0 {
		return 0, 0
	}
	f1 := tltrClampInt(scale/2, 2, 16)
	f2 := tltrClampInt(scale, 4, 32)
	// Ridged periodic fBm forms organic flex creases across the hide.
	n1 := tltrPeriodicFBM(u, v, f1, f1, 3, seed+17)
	n2 := tltrPeriodicFBM(u, v, f2, f2, 2, seed+53)
	ridge1 := 1.0 - math.Abs(n1*2.0-1.0)
	ridge2 := 1.0 - math.Abs(n2*2.0-1.0)
	crease = math.Pow(tltrClamp01(0.65*ridge1+0.35*ridge2), 4.0)

	// Broad mottled scuff/rubbed patina zones.
	sNoise := tltrPeriodicFBM(u, v, f1, f1, 3, seed+97)
	scuff = tltrSmoothstep(0.42, 0.78, sNoise)
	return crease, scuff
}

// tltrPeriodicVoronoi computes strictly periodic 2D Voronoi distances (F1, F2, F2-F1) and cell hash.
func tltrPeriodicVoronoi(u, v float64, freqX, freqY int, seed int64) tltrVoronoi {
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))

	f1Sq := 1e9
	f2Sq := 1e9
	bestID := 0.5

	for dy := -1; dy <= 1; dy++ {
		cy := iy + dy
		wy := tltrMod(cy, freqY)
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			wx := tltrMod(cx, freqX)

			px := float64(cx) + 0.12 + 0.76*tltrHash2F(wx, wy, seed+11)
			py := float64(cy) + 0.12 + 0.76*tltrHash2F(wx, wy, seed+29)
			ddx := px - x
			ddy := py - y
			dSq := ddx*ddx + ddy*ddy

			if dSq < f1Sq {
				f2Sq = f1Sq
				f1Sq = dSq
				bestID = tltrHash2F(wx, wy, seed+71)
			} else if dSq < f2Sq {
				f2Sq = dSq
			}
		}
	}

	f1 := math.Sqrt(f1Sq)
	f2 := math.Sqrt(f2Sq)
	return tltrVoronoi{
		f1:     f1,
		f2:     f2,
		edge:   f2 - f1,
		cellID: bestID,
	}
}

func tltrPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed int64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	fx, fy := freqX, freqY
	for i := range octaves {
		sum += amp * tltrPeriodicNoise(u, v, fx, fy, seed+int64(i)*131)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm <= 0 {
		return 0.5
	}
	return sum / norm
}

func tltrPeriodicNoise(u, v float64, freqX, freqY int, seed int64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	tx := x - float64(ix0)
	ty := y - float64(iy0)

	sx := tltrFade(tx)
	sy := tltrFade(ty)

	x0 := tltrMod(ix0, freqX)
	x1 := tltrMod(ix0+1, freqX)
	y0 := tltrMod(iy0, freqY)
	y1 := tltrMod(iy0+1, freqY)

	v00 := tltrHash2F(x0, y0, seed)
	v10 := tltrHash2F(x1, y0, seed)
	v01 := tltrHash2F(x0, y1, seed)
	v11 := tltrHash2F(x1, y1, seed)

	nx0 := tltrLerp(v00, v10, sx)
	nx1 := tltrLerp(v01, v11, sx)
	return tltrLerp(nx0, nx1, sy)
}

func tltrSeamMAE(img *image.NRGBA) (hDiff, vDiff float64) {
	w := img.Bounds().Dx()
	h := img.Bounds().Dy()
	if w <= 1 || h <= 1 {
		return 0, 0
	}
	sumH := 0.0
	for y := range h {
		o0 := y * img.Stride
		oLast := o0 + (w-1)*4
		for c := range 3 {
			sumH += math.Abs(float64(img.Pix[o0+c]) - float64(img.Pix[oLast+c]))
		}
	}
	sumV := 0.0
	for x := range w {
		o0 := x * 4
		oLast := (h-1)*img.Stride + x*4
		for c := range 3 {
			sumV += math.Abs(float64(img.Pix[o0+c]) - float64(img.Pix[oLast+c]))
		}
	}
	return sumH / (3.0 * 255.0 * float64(h)), sumV / (3.0 * 255.0 * float64(w))
}

func tltrHash2F(x, y int, seed int64) float64 {
	h := uint64(0x243f6a8885a308d3) ^ uint64(seed)*0x9e3779b97f4a7c15 ^ uint64(int64(x))*0xbf58476d1ce4e5b9 ^ uint64(int64(y))*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tltrMustHex(s string) [3]float64 {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		panic(err)
	}
	return [3]float64{
		float64((v>>16)&0xff) / 255.0,
		float64((v>>8)&0xff) / 255.0,
		float64(v&0xff) / 255.0,
	}
}

func tltrFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tltrSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tltrClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tltrMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tltrClampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tltrClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tltrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tltrLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		tltrClamp01(a[0] + (b[0]-a[0])*t),
		tltrClamp01(a[1] + (b[1]-a[1])*t),
		tltrClamp01(a[2] + (b[2]-a[2])*t),
	}
}

func tltrScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{
		tltrClamp01(c[0] * s),
		tltrClamp01(c[1] * s),
		tltrClamp01(c[2] * s),
	}
}

func tltrAddRGB(c [3]float64, delta float64) [3]float64 {
	return [3]float64{
		tltrClamp01(c[0] + delta),
		tltrClamp01(c[1] + delta),
		tltrClamp01(c[2] + delta),
	}
}

func tltrQuantizeU8(v float64) uint8 {
	return uint8(math.Round(tltrClamp01(v) * 255.0))
}

func tltrRound6(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
