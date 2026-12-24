package texca

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	tcstiDefaultSize   = 512
	tcstiMinSize       = 16
	tcstiMaxSize       = 4096
	tcstiDefaultRepeat = 3
	tcstiMinRepeat     = 1
	tcstiMaxRepeat     = 32
	tcstiDefaultWear   = 0.20
	tcstiDefaultSeed   = int64(42)
)

var tcstiStyles = []string{"seasoned", "victorian", "forged"}

var TexcastironCommand = &clikit.Command{
	Name:    "texcastiron",
	Summary: "Synthesize seamless procedural seasoned sand-cast iron, Victorian decorative relief, and hammered forged wrought iron PBR textures",
	Define:  tcstiDefine,
}

type tcstiResult struct {
	clikit.Result
	OutDir           string  `json:"outDir"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcstiRGB struct {
	r, g, b float64
}

type tcstiOptions struct {
	Width   int
	Height  int
	Style   string
	Repeat  int
	TintHex string
	HasTint bool
	TintRGB tcstiRGB
	Wear    float64
	Seed    int64
}

type tcstiMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type tcstiVoronoiSample struct {
	f1     float64
	f2     float64
	dx     float64
	dy     float64
	cellID int
}

func tcstiDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir  string
		style   string
		repeat  int
		tintHex string
		wear    float64
		seed    int64
		asJSON  bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required)")
	fs.StringVar(&style, "style", "seasoned", "cast iron surface `style` ("+strings.Join(tcstiStyles, ", ")+")")
	size := clikit.SizeVar(fs, tcstiDefaultSize, tcstiMinSize, tcstiMaxSize)
	fs.IntVar(&repeat, "repeat", tcstiDefaultRepeat, fmt.Sprintf("pattern `repeats` per tile (%d..%d)", tcstiMinRepeat, tcstiMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex color override for iron base tone")
	fs.Float64Var(&wear, "wear", tcstiDefaultWear, "surface `wear`, ridge polish, and patina aging factor (0..1)")
	fs.Int64Var(&seed, "seed", tcstiDefaultSeed, "deterministic integer `seed` for casting grain and hammer variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex castiron takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex castiron requires -o <dir>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tcstiContains(tcstiStyles, style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tcstiStyles, ", "), style)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tcstiMinRepeat || repeat > tcstiMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tcstiMinRepeat, tcstiMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		tintHex = strings.TrimSpace(tintHex)
		var hasTint bool
		var tintRGB tcstiRGB
		var normalizedTint string
		if tintHex != "" {
			parsed, norm, err := tcstiParseHexColor(tintHex)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsed
			normalizedTint = norm
		}

		opts := tcstiOptions{
			Width:   size.W,
			Height:  size.H,
			Style:   style,
			Repeat:  repeat,
			TintHex: normalizedTint,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tcstiSynthesize(opts)

		albedoPath := filepath.Join(outDir, "albedo.png")
		normalPath := filepath.Join(outDir, "normal.png")
		roughPath := filepath.Join(outDir, "roughness.png")
		aoPath := filepath.Join(outDir, "ao.png")
		heightPath := filepath.Join(outDir, "height.png")

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{albedoPath, maps.Albedo},
			{normalPath, maps.Normal},
			{roughPath, maps.Roughness},
			{aoPath, maps.AO},
			{heightPath, maps.Height},
		}
		for _, item := range toWrite {
			if err := tcstiWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tcstiResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texcastiron"},
			OutDir:           outDir,
			Albedo:           albedoPath,
			Normal:           normalPath,
			Roughness:        roughPath,
			AO:               aoPath,
			Height:           heightPath,
			Resolution:       [2]int{opts.Width, opts.Height},
			Style:            opts.Style,
			Repeat:           opts.Repeat,
			Tint:             opts.TintHex,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				albedoPath, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcstiContains(list []string, val string) bool {
	for _, v := range list {
		if v == val {
			return true
		}
	}
	return false
}

func tcstiParseHexColor(raw string) (tcstiRGB, string, error) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "#")
	if len(s) != 6 {
		return tcstiRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	rv, err := strconv.ParseUint(s[0:2], 16, 8)
	if err != nil {
		return tcstiRGB{}, "", fmt.Errorf("invalid hex color %q", raw)
	}
	gv, err := strconv.ParseUint(s[2:4], 16, 8)
	if err != nil {
		return tcstiRGB{}, "", fmt.Errorf("invalid hex color %q", raw)
	}
	bv, err := strconv.ParseUint(s[4:6], 16, 8)
	if err != nil {
		return tcstiRGB{}, "", fmt.Errorf("invalid hex color %q", raw)
	}
	rgb := tcstiRGB{
		r: float64(rv) / 255.0,
		g: float64(gv) / 255.0,
		b: float64(bv) / 255.0,
	}
	return rgb, "#" + strings.ToLower(s), nil
}

func tcstiWritePNG(path string, img *image.NRGBA) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", dir, err)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func tcstiSynthesize(opts tcstiOptions) tcstiMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	albedoBuf := make([]tcstiRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	switch opts.Style {
	case "victorian":
		tcstiSynthesizeVictorian(opts, heights, albedoBuf, roughBuf, cavityBuf)
	case "forged":
		tcstiSynthesizeForged(opts, heights, albedoBuf, roughBuf, cavityBuf)
	default: // seasoned
		tcstiSynthesizeSeasoned(opts, heights, albedoBuf, roughBuf, cavityBuf)
	}

	if opts.HasTint {
		tcstiApplyTint(albedoBuf, opts.TintRGB)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 2.6
	switch opts.Style {
	case "victorian":
		normalStrength = 3.4
	case "forged":
		normalStrength = 3.1
	}
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/512.0), 0.90)
	gradScaleY := max(normalStrength*(float64(h)/512.0), 0.90)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			hTL := heights[ym*w+xm]
			hT := heights[ym*w+x]
			hTR := heights[ym*w+xp]
			hL := heights[y*w+xm]
			hC := heights[idx]
			hR := heights[y*w+xp]
			hBL := heights[yp*w+xm]
			hB := heights[yp*w+x]
			hBR := heights[yp*w+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tcstiToByte(nx*0.5 + 0.5),
				G: tcstiToByte(ny*0.5 + 0.5),
				B: tcstiToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tcstiClamp01((localMean - hC) * 2.2)
			ao := tcstiClamp01(1.0 - cavityBuf[idx]*0.70 - crevice*0.24)
			aoByte := tcstiToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := tcstiToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := tcstiClamp01(roughBuf[idx])
			rByte := tcstiToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tcstiClamp01(c.r)
			gC := tcstiClamp01(c.g)
			bC := tcstiClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tcstiToByte(rC),
				G: tcstiToByte(gC),
				B: tcstiToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := tcstiSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return tcstiMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

// tcstiApplyTint shifts the synthesized iron albedo toward a user-supplied hex color
// while retaining surface micro-contrast, soot crevices, and metallic peak highlights.
func tcstiApplyTint(buf []tcstiRGB, tint tcstiRGB) {
	for i, c := range buf {
		luma := 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
		// Modulate relative to typical dark cast-iron mid-tone so bright ridges stay crisp
		// and deep pits remain dark.
		scale := tcstiClamp01(luma / 0.16)
		tinted := tcstiRGB{
			r: tint.r * (0.28 + 0.92*scale),
			g: tint.g * (0.28 + 0.92*scale),
			b: tint.b * (0.28 + 0.92*scale),
		}
		buf[i] = tcstiLerpRGB(c, tinted, 0.72)
	}
}

// tcstiSynthesizeSeasoned builds a charcoal-black sand-cast iron cookware/stove surface
// with uniform fine orange-peel pebble pitting, subtle satin oil-seasoned sheen on high peaks,
// and dry matte carbon pits.
func tcstiSynthesizeSeasoned(
	opts tcstiOptions,
	heights []float64,
	albedoBuf []tcstiRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	pebbleCells := rep * 4
	pitCells := rep * 6
	if pebbleCells < 4 {
		pebbleCells = 4
	}
	if pitCells < 6 {
		pitCells = 6
	}

	colCarbonPit := tcstiRGB{0.038, 0.038, 0.042}
	colCharcoal := tcstiRGB{0.105, 0.108, 0.116}
	colOilSheen := tcstiRGB{0.155, 0.145, 0.132}
	colExposed := tcstiRGB{0.275, 0.282, 0.296}
	colOxide := tcstiRGB{0.215, 0.135, 0.088}

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			// Broad sand-mold casting wave.
			macroWave := tcstiPeriodicFBM(u, v, rep*2, rep*2, 3, opts.Seed+13)

			// Uniform orange-peel pebble mounds from periodic Voronoi.
			peb := tcstiPeriodicVoronoi(u, v, pebbleCells, pebbleCells, opts.Seed+41)
			pebbleDome := tcstiSmoothstep(0.72, 0.05, peb.f1)
			pebbleValley := tcstiSmoothstep(0.26, 0.0, peb.f2-peb.f1)

			// Fine sand-grain micro-pitting.
			micro := tcstiPeriodicVoronoi(u, v, pitCells, pitCells, opts.Seed+97)
			sandPit := tcstiSmoothstep(0.38, 0.05, micro.f1)
			grainFBM := tcstiPeriodicFBM(u, v, rep*4, rep*4, 3, opts.Seed+151)

			// Additional sporadic deep casting pores.
			poreNoise := tcstiPeriodicNoise(u, v, rep*6, rep*6, opts.Seed+211)
			deepPore := tcstiSmoothstep(0.84, 0.96, poreNoise) * (0.55 + 0.45*opts.Wear)

			h := 0.44 + 0.12*(macroWave-0.5) + 0.22*pebbleDome + 0.09*(grainFBM-0.5) -
				0.10*pebbleValley - 0.14*sandPit - 0.18*deepPore
			h = tcstiClamp01(h)
			heights[idx] = h

			// High peaks retain polymerized oil seasoning and subtle burnished metal.
			peakMask := tcstiSmoothstep(0.56, 0.80, h)
			pitMask := tcstiClamp01(sandPit*0.52 + pebbleValley*0.36 + deepPore*0.88)

			// Patchy seasoning wear & faint warm iron oxide in worn depressions.
			wearPatch := tcstiPeriodicFBM(u, v, rep*3, rep*3, 3, opts.Seed+307)
			scuffMask := tcstiClamp01(opts.Wear * peakMask * (0.40 + 0.85*wearPatch))
			oxideMask := tcstiClamp01(opts.Wear * pitMask * tcstiSmoothstep(0.55, 0.85, wearPatch) * 0.45)

			// Build charcoal-black seasoned iron albedo.
			c := tcstiLerpRGB(colCharcoal, colOilSheen, peakMask*0.78)
			c = tcstiLerpRGB(c, colCarbonPit, pitMask*0.86)
			c = tcstiLerpRGB(c, colExposed, scuffMask*0.62)
			c = tcstiLerpRGB(c, colOxide, oxideMask)

			// Subtle per-pebble tone micro-variation.
			pebVar := (tcstiHashFloat(peb.cellID, 19, opts.Seed) - 0.5) * 0.08
			c = tcstiScaleRGB(c, 1.0+pebVar)

			albedoBuf[idx] = c

			// Satin oil-seasoned sheen on high peaks, dry matte carbon in pits.
			rough := 0.54 - 0.25*peakMask*(1.0-0.25*opts.Wear) + 0.36*pitMask +
				(0.5-grainFBM)*0.08 - scuffMask*0.14 + oxideMask*0.22
			roughBuf[idx] = tcstiClamp01(rough)

			cavityBuf[idx] = tcstiClamp01(pitMask*0.62 + (1.0-pebbleDome)*0.22)
		}
	}
}

// tcstiSynthesizeVictorian builds a heavy black cast-iron radiator/balcony relief panel
// featuring repeating raised diamond-rosette medallions, beaded border ribs, sand-cast
// micro-grain, and subtle warm graphite highlights.
func tcstiSynthesizeVictorian(
	opts tcstiOptions,
	heights []float64,
	albedoBuf []tcstiRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	repF := float64(rep)
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	colSoot := tcstiRGB{0.032, 0.033, 0.038}
	colPlate := tcstiRGB{0.088, 0.090, 0.097}
	colRelief := tcstiRGB{0.135, 0.134, 0.138}
	colGraphite := tcstiRGB{0.285, 0.268, 0.246}
	colBurnish := tcstiRGB{0.395, 0.378, 0.352}

	const beadsPerEdge = 8.0

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			// Tile-local coordinates in [-0.5, 0.5]^2.
			lu := math.Mod(u*repF, 1.0)
			lv := math.Mod(v*repF, 1.0)
			if lu < 0 {
				lu += 1.0
			}
			if lv < 0 {
				lv += 1.0
			}
			dx := lu - 0.5
			dy := lv - 0.5
			ax := math.Abs(dx)
			ay := math.Abs(dy)
			maxA := math.Max(ax, ay)
			manh := ax + ay
			rad := math.Hypot(dx, dy)
			theta := math.Atan2(dy, dx)

			// 1. Beaded outer border frame rib.
			outerRibDist := math.Abs(maxA - 0.455)
			outerRib := tcstiSmoothstep(0.048, 0.012, outerRibDist)
			outerRibCrown := math.Pow(outerRib, 0.72) * 0.44

			// Inner framing fillet molding.
			filletDist := math.Abs(maxA - 0.392)
			fillet := tcstiSmoothstep(0.022, 0.004, filletDist) * 0.24

			// Raised pearls/beads arrayed evenly along the border channel.
			var beadHeight float64
			if maxA > 0.415 {
				var along, across float64
				if ax >= ay {
					along = lu*0 + lv*beadsPerEdge
					across = (ax - 0.455) * beadsPerEdge
				} else {
					along = lu * beadsPerEdge
					across = (ay - 0.455) * beadsPerEdge
				}
				fracAlong := along - math.Floor(along) - 0.5
				beadR := math.Hypot(fracAlong, across)
				if beadR < 0.36 {
					t := beadR / 0.36
					beadHeight = math.Sqrt(math.Max(0, 1.0-t*t)) * 0.22
				}
			}

			// Corner boss studs at the four tile corners.
			cornerDist := math.Hypot(0.5-ax, 0.5-ay)
			cornerBoss := 0.0
			if cornerDist < 0.068 {
				t := cornerDist / 0.068
				cornerBoss = math.Sqrt(math.Max(0, 1.0-t*t)) * 0.56
			}

			// 2. Raised diamond medallion frame rib.
			diamondRibDist := math.Abs(manh - 0.305)
			diamondRib := tcstiSmoothstep(0.036, 0.006, diamondRibDist)
			diamondHeight := math.Pow(diamondRib, 0.70) * 0.48

			// Outer diamond beading accents along the diamond perimeter.
			diamondOuterFillet := tcstiSmoothstep(0.018, 0.003, math.Abs(manh-0.348)) * 0.20

			// 3. Eight-petal Victorian rosette inside the diamond.
			petalWave := 0.5 + 0.5*math.Cos(8.0*theta)
			petalReach := 0.165 + 0.055*math.Cos(8.0*theta)
			rosetteHeight := 0.0
			if rad < petalReach && rad > 0.048 {
				rNorm := (rad - 0.048) / (petalReach - 0.048)
				archR := math.Sin(math.Pi * tcstiClamp01(rNorm))
				flute := 0.35 + 0.65*math.Pow(petalWave, 0.75)
				rosetteHeight = math.Pow(archR, 0.65) * flute * 0.50
			}

			// Raised central medallion boss + recessed collar groove.
			bossHeight := 0.0
			if rad < 0.062 {
				t := rad / 0.062
				bossHeight = math.Sqrt(math.Max(0, 1.0-t*t)) * 0.60
			}
			collarGroove := tcstiSmoothstep(0.016, 0.002, math.Abs(rad-0.066)) * 0.10

			// 4. Corner spandrel fleuron studs between diamond and border.
			spandrelDist := math.Hypot(ax-0.295, ay-0.295)
			spandrelStud := 0.0
			if spandrelDist < 0.058 {
				t := spandrelDist / 0.058
				spandrelStud = math.Pow(math.Max(0, 1.0-t*t), 0.75) * 0.38
			}

			// Combine relief elements cleanly via max for crisp cast iron edges.
			relief := outerRibCrown + beadHeight
			if cornerBoss > relief {
				relief = cornerBoss
			}
			if fillet > relief {
				relief = fillet
			}
			if diamondHeight > relief {
				relief = diamondHeight
			}
			if diamondOuterFillet > relief {
				relief = diamondOuterFillet
			}
			if rosetteHeight > relief {
				relief = rosetteHeight
			}
			if bossHeight > relief {
				relief = bossHeight
			}
			if spandrelStud > relief {
				relief = spandrelStud
			}

			// Fine sand-cast micro-grain across the entire casting.
			grainFine := tcstiPeriodicFBM(u, v, rep*14, rep*14, 3, opts.Seed+59)
			microPit := tcstiPeriodicVoronoi(u, v, rep*14, rep*14, opts.Seed+113)
			sandPit := tcstiSmoothstep(0.18, 0.01, microPit.f1)
			grainAtten := 1.0 - 0.35*tcstiSmoothstep(0.20, 0.55, relief)

			basePlate := 0.24
			h := basePlate + relief - collarGroove +
				grainAtten*(0.065*(grainFine-0.5)-0.055*sandPit)
			h = tcstiClamp01(h)
			heights[idx] = h

			// Undercut crevice ambient occlusion where relief meets the recessed plate.
			reliefMask := tcstiSmoothstep(0.04, 0.28, relief)
			crestMask := tcstiSmoothstep(0.32, 0.60, relief)
			undercut := tcstiSmoothstep(0.0, 0.08, relief) * (1.0 - tcstiSmoothstep(0.08, 0.26, relief))
			creviceMask := tcstiClamp01(undercut*0.85 + collarGroove*5.5 + sandPit*0.40*(1.0-crestMask))

			// Warm graphite highlights on raised relief crests, intensified by wear.
			patinaNoise := tcstiPeriodicFBM(u, v, rep*4, rep*4, 3, opts.Seed+229)
			graphiteMask := tcstiClamp01(crestMask*(0.55+0.45*patinaNoise) + opts.Wear*crestMask*0.48)
			burnishMask := tcstiClamp01(opts.Wear * tcstiSmoothstep(0.45, 0.62, relief) * (0.45 + 0.55*patinaNoise))

			c := tcstiLerpRGB(colPlate, colRelief, reliefMask)
			c = tcstiLerpRGB(c, colGraphite, graphiteMask*0.72)
			c = tcstiLerpRGB(c, colBurnish, burnishMask*0.55)
			c = tcstiLerpRGB(c, colSoot, creviceMask*0.78)
			c = tcstiScaleRGB(c, 0.94+0.12*grainFine)

			albedoBuf[idx] = c

			// Matte sand-cast plate & soot crevices; rubbed warm graphite satin on raised crests.
			rough := 0.72 - 0.34*crestMask - 0.16*burnishMask + 0.20*creviceMask + (0.5-grainFine)*0.08
			roughBuf[idx] = tcstiClamp01(rough)

			cavityBuf[idx] = tcstiClamp01(creviceMask*0.85 + (1.0-reliefMask)*0.30)
		}
	}
}

// tcstiSynthesizeForged builds medieval blacksmith hammered wrought iron with overlapping
// irregular flat-faced hammer-blow facets, dark forge-scale soot in crevices, and worn
// silvery-grey metallic ridges.
func tcstiSynthesizeForged(
	opts tcstiOptions,
	heights []float64,
	albedoBuf []tcstiRGB,
	roughBuf, cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	primaryCells := rep * 3
	secondaryCells := rep * 5
	if primaryCells < 3 {
		primaryCells = 3
	}
	if secondaryCells < 5 {
		secondaryCells = 5
	}

	colSoot := tcstiRGB{0.036, 0.035, 0.040}
	colScale := tcstiRGB{0.125, 0.130, 0.142}
	colIronMid := tcstiRGB{0.215, 0.222, 0.238}
	colSilverRidge := tcstiRGB{0.460, 0.475, 0.502}
	colBrightSteel := tcstiRGB{0.620, 0.635, 0.660}

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			// Mild periodic domain warp so hammer facet boundaries feel hand-struck.
			warpX := (tcstiPeriodicFBM(u, v, rep*3, rep*3, 2, opts.Seed+17) - 0.5) * 0.022
			warpY := (tcstiPeriodicFBM(u, v, rep*3, rep*3, 2, opts.Seed+31) - 0.5) * 0.022
			wu := u + warpX
			wv := v + warpY

			// Primary large blacksmith hammer-blow facets.
			v1 := tcstiPeriodicVoronoi(wu, wv, primaryCells, primaryCells, opts.Seed+73)
			// Flat-faced tilted facet interior with displaced raised ridge at cell boundary.
			tilt1X := (tcstiHashFloat(v1.cellID, 11, opts.Seed) - 0.5) * 0.18
			tilt1Y := (tcstiHashFloat(v1.cellID, 23, opts.Seed) - 0.5) * 0.18
			depth1 := (tcstiHashFloat(v1.cellID, 37, opts.Seed) - 0.5) * 0.14
			edge1 := v1.f2 - v1.f1
			ridge1 := tcstiSmoothstep(0.24, 0.0, edge1)
			dish1 := math.Pow(tcstiClamp01(v1.f1/0.75), 2.1) * 0.22
			facet1 := 0.44 + depth1 + (v1.dx*tilt1X + v1.dy*tilt1Y) + dish1 + ridge1*0.26

			// Secondary overlapping smaller planishing hammer blows.
			v2 := tcstiPeriodicVoronoi(wu+0.37/float64(secondaryCells), wv+0.61/float64(secondaryCells), secondaryCells, secondaryCells, opts.Seed+149)
			tilt2X := (tcstiHashFloat(v2.cellID, 41, opts.Seed) - 0.5) * 0.14
			tilt2Y := (tcstiHashFloat(v2.cellID, 53, opts.Seed) - 0.5) * 0.14
			depth2 := (tcstiHashFloat(v2.cellID, 67, opts.Seed) - 0.5) * 0.10
			edge2 := v2.f2 - v2.f1
			ridge2 := tcstiSmoothstep(0.22, 0.0, edge2)
			dish2 := math.Pow(tcstiClamp01(v2.f1/0.75), 2.0) * 0.16
			facet2 := 0.46 + depth2 + (v2.dx*tilt2X + v2.dy*tilt2Y) + dish2 + ridge2*0.20

			// Blend overlapping blows via soft minimum to emulate fresh strikes denting older ones.
			hFacet := tcstiSmoothMin(facet1, facet2, 0.10)

			// Fine forge-scale pitting and fire-scale micro-roughness.
			scaleNoise := tcstiPeriodicFBM(u, v, rep*10, rep*10, 3, opts.Seed+233)
			scalePit := tcstiSmoothstep(0.32, 0.14, scaleNoise) * (1.0 - 0.65*ridge1)

			h := hFacet + 0.055*(scaleNoise-0.5) - 0.11*scalePit
			h = tcstiClamp01(h)
			heights[idx] = h

			// Ridge wear mask: raised facet rims get rubbed bright silvery-grey.
			ridgeMask := tcstiClamp01(ridge1*0.85 + ridge2*0.42)
			highMask := tcstiSmoothstep(0.54, 0.80, h)
			wearNoise := tcstiPeriodicFBM(u, v, rep*4, rep*4, 3, opts.Seed+317)
			silverMask := tcstiClamp01((ridgeMask*0.70+highMask*0.45)*(0.45+0.55*wearNoise) + opts.Wear*ridgeMask*0.55)
			brightMask := tcstiClamp01(opts.Wear * ridgeMask * tcstiSmoothstep(0.58, 0.86, h) * (0.50 + 0.50*wearNoise))

			// Forge-scale soot settles in deep dimples and scale pits.
			depression := tcstiSmoothstep(0.52, 0.24, h)
			sootMask := tcstiClamp01(depression*0.72+scalePit*0.80) * (1.0 - 0.55*ridgeMask)

			c := tcstiLerpRGB(colScale, colIronMid, tcstiSmoothstep(0.32, 0.66, h))
			c = tcstiLerpRGB(c, colSilverRidge, silverMask*0.78)
			c = tcstiLerpRGB(c, colBrightSteel, brightMask*0.65)
			c = tcstiLerpRGB(c, colSoot, sootMask*0.85)

			// Subtle per-blow annealing tint shift.
			blowVar := (tcstiHashFloat(v1.cellID, 89, opts.Seed) - 0.5) * 0.09
			c = tcstiScaleRGB(c, 1.0+blowVar)

			albedoBuf[idx] = c

			// Matte black forge scale in recesses; polished metallic sheen on silvery ridges.
			rough := 0.58 - 0.30*silverMask - 0.16*brightMask + 0.30*sootMask + (0.5-scaleNoise)*0.09
			roughBuf[idx] = tcstiClamp01(rough)

			cavityBuf[idx] = tcstiClamp01(sootMask*0.84 + depression*0.26)
		}
	}
}

func tcstiPeriodicVoronoi(u, v float64, px, py int, seed int64) tcstiVoronoiSample {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	gx := u * float64(px)
	gy := v * float64(py)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	f1 := 1e9
	f2 := 1e9
	bestDX := 0.0
	bestDY := 0.0
	bestID := 0

	for oy := -1; oy <= 1; oy++ {
		for ox := -1; ox <= 1; ox++ {
			cx := tcstiModInt(ix+ox, px)
			cy := tcstiModInt(iy+oy, py)
			rx := tcstiHashFloat(cx, cy, seed+1009)
			ry := tcstiHashFloat(cx, cy, seed+2017)
			// Keep feature point away from extreme cell borders for stable tiling.
			pxOff := float64(ox) + 0.12 + 0.76*rx - fx
			pyOff := float64(oy) + 0.12 + 0.76*ry - fy
			d := math.Hypot(pxOff, pyOff)
			if d < f1 {
				f2 = f1
				f1 = d
				bestDX = -pxOff
				bestDY = -pyOff
				bestID = cy*px + cx
			} else if d < f2 {
				f2 = d
			}
		}
	}

	return tcstiVoronoiSample{
		f1:     f1,
		f2:     f2,
		dx:     bestDX,
		dy:     bestDY,
		cellID: bestID,
	}
}

func tcstiSmoothMin(a, b, k float64) float64 {
	if k <= 0 {
		return math.Min(a, b)
	}
	h := tcstiClamp01(0.5 + 0.5*(b-a)/k)
	return b*(1.0-h) + a*h - k*h*(1.0-h)
}

func tcstiSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		iL := img.PixOffset(0, y)
		iR := img.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[iL+c])-float64(img.Pix[iR+c])) / 255.0
			count++
		}
	}
	for x := 0; x < w; x++ {
		iT := img.PixOffset(x, 0)
		iB := img.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[iT+c])-float64(img.Pix[iB+c])) / 255.0
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func tcstiPeriodicFBM(u, v float64, px, py, octaves int, seed int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	amp := 0.5
	total := 0.0
	norm := 0.0
	curPX := px
	curPY := py
	for i := 0; i < octaves; i++ {
		total += amp * tcstiPeriodicNoise(u, v, curPX, curPY, seed+int64(i)*131)
		norm += amp
		amp *= 0.5
		curPX *= 2
		curPY *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return total / norm
}

func tcstiPeriodicNoise(u, v float64, px, py int, seed int64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := x - float64(x0)
	fy := y - float64(y0)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	ix0 := tcstiModInt(x0, px)
	iy0 := tcstiModInt(y0, py)
	ix1 := tcstiModInt(x0+1, px)
	iy1 := tcstiModInt(y0+1, py)

	n00 := tcstiHashFloat(ix0, iy0, seed)
	n10 := tcstiHashFloat(ix1, iy0, seed)
	n01 := tcstiHashFloat(ix0, iy1, seed)
	n11 := tcstiHashFloat(ix1, iy1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tcstiHashFloat(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xbf58476d1ce4e5b9 ^ uint64(seed)*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tcstiModInt(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tcstiLerpRGB(a, b tcstiRGB, t float64) tcstiRGB {
	return tcstiRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcstiScaleRGB(c tcstiRGB, s float64) tcstiRGB {
	return tcstiRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tcstiSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcstiClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcstiClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcstiToByte(v float64) uint8 {
	c := tcstiClamp01(v)
	return uint8(math.Round(c * 255.0))
}
