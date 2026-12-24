package texw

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
	twldsDefaultSize   = 512
	twldsMinSize       = 16
	twldsMaxSize       = 4096
	twldsDefaultRepeat = 2
	twldsMinRepeat     = 1
	twldsMaxRepeat     = 16
	twldsDefaultWear   = 0.30
	twldsDefaultSeed   = int64(42)
)

var twldsStyles = []string{"hull", "armor", "tig"}

var TexweldedseamCommand = &clikit.Command{
	Name:    "texweldedseam",
	Summary: "Synthesize seamless procedural welded steel hull plates, riveted battleship armor, and heat-blued TIG stainless weld seam PBR textures (albedo, normal, roughness, AO, height)",
	Define:  twldsDefine,
}

type twldsResult struct {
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

type twldsOptions struct {
	Width   int
	Height  int
	Style   string
	Repeat  int
	TintHex string
	HasTint bool
	TintRGB twldsRGB
	Wear    float64
	Seed    int64
}

type twldsMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type twldsRGB struct {
	r, g, b float64
}

type twldsOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

func twldsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required)")
	fs.StringVar(&style, "style", "hull", "welded steel plate `style` ("+strings.Join(twldsStyles, ", ")+")")
	size := clikit.SizeVar(fs, twldsDefaultSize, twldsMinSize, twldsMaxSize)
	fs.IntVar(&repeat, "repeat", twldsDefaultRepeat, fmt.Sprintf("plate pattern `repeats` per tile (%d..%d)", twldsMinRepeat, twldsMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional base paint or steel `#RRGGBB` hex color override")
	fs.Float64Var(&wear, "wear", twldsDefaultWear, "surface `wear`, rust, scratches, and oxidation intensity (0..1)")
	fs.Int64Var(&seed, "seed", twldsDefaultSeed, "deterministic integer `seed` for plate, weld, and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex weldedseam takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex weldedseam requires -o <dir>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !twldsContains(twldsStyles, style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(twldsStyles, ", "), style)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < twldsMinRepeat || repeat > twldsMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", twldsMinRepeat, twldsMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		tint = strings.TrimSpace(tint)
		var (
			hasTint bool
			tintRGB twldsRGB
			normHex string
		)
		if tint != "" {
			parsed, canonical, err := twldsParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsed
			normHex = canonical
		}

		opts := twldsOptions{
			Width:   size.W,
			Height:  size.H,
			Style:   style,
			Repeat:  repeat,
			TintHex: normHex,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := twldsSynthesize(opts)
		paths := twldsResolvePaths(outDir)

		toWrite := []struct {
			path string
			img  *image.NRGBA
		}{
			{paths.albedo, maps.Albedo},
			{paths.normal, maps.Normal},
			{paths.roughness, maps.Roughness},
			{paths.ao, maps.AO},
			{paths.height, maps.Height},
		}
		for _, item := range toWrite {
			if err := twldsWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := twldsResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texweldedseam"},
			OutDir:           outDir,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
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
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func twldsContains(list []string, val string) bool {
	for _, v := range list {
		if v == val {
			return true
		}
	}
	return false
}

func twldsParseHexColor(s string) (twldsRGB, string, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return twldsRGB{}, "", fmt.Errorf("expected 6-digit hex color (#RRGGBB), got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return twldsRGB{}, "", fmt.Errorf("invalid hex color %q", s)
	}
	r := float64((v>>16)&0xFF) / 255.0
	g := float64((v>>8)&0xFF) / 255.0
	b := float64(v&0xFF) / 255.0
	return twldsRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(raw), nil
}

func twldsResolvePaths(outDir string) twldsOutputPaths {
	return twldsOutputPaths{
		albedo:    filepath.Join(outDir, "albedo.png"),
		normal:    filepath.Join(outDir, "normal.png"),
		roughness: filepath.Join(outDir, "roughness.png"),
		ao:        filepath.Join(outDir, "ao.png"),
		height:    filepath.Join(outDir, "height.png"),
	}
}

func twldsWritePNG(path string, img *image.NRGBA) error {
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

func twldsSynthesize(opts twldsOptions) twldsMaps {
	nw, nh := opts.Width, opts.Height
	total := nw * nh

	heights := make([]float64, total)
	anisoX := make([]float64, total)
	anisoY := make([]float64, total)
	albedoBuf := make([]twldsRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	switch opts.Style {
	case "armor":
		twldsSynthesizeArmor(opts, heights, anisoX, anisoY, albedoBuf, roughBuf, cavityBuf)
	case "tig":
		twldsSynthesizeTIG(opts, heights, anisoX, anisoY, albedoBuf, roughBuf, cavityBuf)
	default: // hull
		twldsSynthesizeHull(opts, heights, anisoX, anisoY, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	normalImg := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	roughImg := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	aoImg := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	heightImg := image.NewNRGBA(image.Rect(0, 0, nw, nh))

	normalStrength := 3.4
	switch opts.Style {
	case "armor":
		normalStrength = 4.2
	case "tig":
		normalStrength = 3.0
	}
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	gradScaleX := max(normalStrength*(float64(nw)/512.0), 0.95)
	gradScaleY := max(normalStrength*(float64(nh)/512.0), 0.95)

	var sumLuma, sumRough float64

	for y := 0; y < nh; y++ {
		ym := (y - 1 + nh) % nh
		yp := (y + 1) % nh
		for x := 0; x < nw; x++ {
			xm := (x - 1 + nw) % nw
			xp := (x + 1) % nw
			idx := y*nw + x

			hTL := heights[ym*nw+xm]
			hT := heights[ym*nw+x]
			hTR := heights[ym*nw+xp]
			hL := heights[y*nw+xm]
			hC := heights[idx]
			hR := heights[y*nw+xp]
			hBL := heights[yp*nw+xm]
			hB := heights[yp*nw+x]
			hBR := heights[yp*nw+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			nx := -dx + anisoX[idx]*0.09
			ny := -dy + anisoY[idx]*0.09
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: twldsToByte(nx*0.5 + 0.5),
				G: twldsToByte(ny*0.5 + 0.5),
				B: twldsToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := twldsClamp01((localMean - hC) * 3.0)
			ao := twldsClamp01(1.0 - cavityBuf[idx]*0.72 - crevice*0.28)
			aoByte := twldsToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := twldsToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := twldsClamp01(roughBuf[idx])
			rByte := twldsToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := twldsClamp01(c.r)
			gC := twldsClamp01(c.g)
			bC := twldsClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: twldsToByte(rC),
				G: twldsToByte(gC),
				B: twldsToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := twldsSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return twldsMaps{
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

// twldsSynthesizeHull generates heavy painted naval grey steel ship-hull plates joined
// by raised scalloped overlapping weld beads, subtle plate oil-canning distortion,
// and rust streaks weeping below seams.
func twldsSynthesizeHull(
	opts twldsOptions,
	heights, anisoX, anisoY []float64,
	albedoBuf []twldsRGB,
	roughBuf, cavityBuf []float64,
) {
	nw, nh := opts.Width, opts.Height
	rep := opts.Repeat
	cols := rep
	rows := rep * 2 // even row count guarantees seamless running-bond stagger
	wear := opts.Wear
	seed := opts.Seed

	basePaint := twldsRGB{0.35, 0.39, 0.43}
	if opts.HasTint {
		basePaint = opts.TintRGB
	}
	primerCol := twldsRGB{0.36, 0.16, 0.12}
	rustDark := twldsRGB{0.38, 0.15, 0.07}
	rustBright := twldsRGB{0.64, 0.29, 0.11}
	bareSteel := twldsRGB{0.44, 0.47, 0.50}

	beadHalfW := 0.042  // in vertical plate-cell units (for horizontal seam)
	vBeadHalfW := 0.022 // in horizontal plate-cell units (2:1 plate aspect)
	ripplesH := float64(rep) * 28.0
	ripplesV := float64(rep) * 28.0

	for y := 0; y < nh; y++ {
		v := float64(y) / float64(nh)
		vy := v*float64(rows) + 0.5
		rowIdx := int(math.Floor(vy))
		rowWrap := twldsModInt(rowIdx, rows)
		localV := vy - float64(rowIdx) // [0, 1) downward from top seam

		rowShift := 0.0
		if rowWrap%2 == 1 {
			rowShift = 0.5
		}

		for x := 0; x < nw; x++ {
			u := float64(x) / float64(nw)
			idx := y*nw + x

			ux := u*float64(cols) + rowShift + 0.25
			colIdx := int(math.Floor(ux))
			colWrap := twldsModInt(colIdx, cols)
			localU := ux - float64(colIdx)

			// Per-plate deterministic paint variation and slight elevation offset.
			pTone := (twldsHashFloat(colWrap, rowWrap, seed+11) - 0.5) * 0.09
			pWarm := (twldsHashFloat(colWrap, rowWrap, seed+23) - 0.5) * 0.03
			pElev := (twldsHashFloat(colWrap, rowWrap, seed+37) - 0.5) * 0.032
			pRoughOff := (twldsHashFloat(colWrap, rowWrap, seed+53) - 0.5) * 0.06

			// Subtle plate oil-canning pillowing between internal hull frames.
			frameWaveU := math.Sin(localU * math.Pi * 2.0)
			frameWaveV := math.Sin(localV * math.Pi)
			oilNoise := twldsPeriodicFBM(u, v, rep*2, rep*4, 2, seed+71) - 0.5
			oilCan := frameWaveV * (0.045*math.Abs(frameWaveU) + 0.025*math.Sin(localU*math.Pi) + 0.04*oilNoise)

			// Surface paint orange-peel and weathered steel micro-grain.
			macroMottle := twldsPeriodicFBM(u, v, rep*3, rep*3, 3, seed+97)
			microPeel := twldsPeriodicFBM(u, v, rep*24, rep*24, 3, seed+131)

			// Seamless wobble along horizontal and vertical weld seams.
			hWobble := (twldsPeriodicNoise(u, v, rep*10, rows, seed+157) - 0.5) * 0.012
			vWobble := (twldsPeriodicNoise(u, v, cols, rep*10, seed+173) - 0.5) * 0.007

			// Distance to nearest horizontal seam (at localV = 0 or 1).
			distH := localV + hWobble
			if distH > 0.5 {
				distH = 1.0 - distH
			}
			absH := math.Abs(distH)

			// Distance to nearest vertical butt seam (at localU = 0 or 1).
			distV := localU + vWobble
			if distV > 0.5 {
				distV = 1.0 - distV
			}
			absV := math.Abs(distV)

			// Evaluate scalloped overlapping weld beads.
			hBeadProfile, hBeadScallop, hToe := twldsEvalHullBead(absH, beadHalfW, u*ripplesH, distH/beadHalfW)
			vBeadProfile, vBeadScallop, vToe := twldsEvalHullBead(absV, vBeadHalfW, v*ripplesV, distV/vBeadHalfW)

			beadMask := math.Max(hBeadProfile, vBeadProfile)
			beadScallop := hBeadScallop
			if vBeadProfile > hBeadProfile {
				beadScallop = vBeadScallop
			}
			toeGroove := math.Max(hToe, vToe)

			// Weld spatter droplets scattered near seams.
			nearSeam := twldsClamp01(1.0 - math.Min(absH/0.16, absV/0.09))
			spatterN := twldsPeriodicNoise(u, v, rep*48, rep*48, seed+211)
			spatter := twldsSmoothstep(0.88, 0.96, spatterN) * nearSeam

			// Base height: plate + oil-canning + raised scalloped weld bead - toe undercut + spatter.
			h := 0.44 + pElev + oilCan + (microPeel-0.5)*0.018
			h += beadMask*(0.17+0.075*beadScallop) - toeGroove*0.045 + spatter*0.045

			// Base marine paint color with per-plate variation and macro mottling.
			col := basePaint
			col.r *= 1.0 + pTone + pWarm + (macroMottle-0.5)*0.12
			col.g *= 1.0 + pTone + (macroMottle-0.5)*0.11
			col.b *= 1.0 + pTone - pWarm + (macroMottle-0.5)*0.10

			// Slightly lighter/dustier paint highlight on weld bead crests, darker in scallop troughs.
			if beadMask > 0.01 {
				beadShade := 0.90 + 0.16*beadScallop
				col = twldsLerpRGB(col, twldsScaleRGB(col, beadShade), beadMask*0.85)
			}

			rough := 0.46 + pRoughOff + (microPeel-0.5)*0.10 + (0.5-macroMottle)*0.08
			rough += beadMask*(0.10-0.06*beadScallop) + toeGroove*0.16

			// Weeping rust streaks running downward below horizontal seams.
			streakNoise := twldsPeriodicFBM(u, v, rep*18, rep*3, 3, seed+251)
			streakFine := twldsPeriodicNoise(u, v, rep*40, rep*5, seed+277)
			streakLen := (0.14 + 0.58*wear) * (0.35 + 1.15*streakNoise)
			belowDist := twldsClamp01(localV - beadHalfW*0.65)
			dripDecay := math.Exp(-belowDist / math.Max(0.03, streakLen))
			dripGate := twldsSmoothstep(0.46-0.24*wear, 0.78-0.16*wear, streakNoise*0.72+streakFine*0.28)
			rustDrip := twldsClamp01(dripDecay * dripGate * (0.28 + 0.72*wear))

			// Seam crevice rust & chipped paint along weld toes.
			chipNoise := twldsPeriodicFBM(u, v, rep*16, rep*16, 3, seed+311)
			seamRust := twldsClamp01((toeGroove*0.95 + beadMask*0.25) * twldsSmoothstep(0.38-0.25*wear, 0.72-0.15*wear, chipNoise) * (0.35 + 0.65*wear))
			plateRust := twldsClamp01(twldsSmoothstep(0.76-0.32*wear, 0.94-0.20*wear, macroMottle*0.65+chipNoise*0.35) * wear)
			totalRust := twldsClamp01(math.Max(rustDrip, math.Max(seamRust, plateRust)))

			// Primer ring exposed around heavy rust / chipped paint patches.
			primerMask := twldsSmoothstep(0.18, 0.42, totalRust) * (1.0 - twldsSmoothstep(0.45, 0.75, totalRust)) * wear
			col = twldsLerpRGB(col, primerCol, primerMask*0.55)

			rustTone := twldsLerpRGB(rustDark, rustBright, twldsClamp01(streakFine*0.6+chipNoise*0.4))
			col = twldsLerpRGB(col, rustTone, totalRust*0.86)
			rough = rough + totalRust*(0.42-rough*0.25)
			h += totalRust * (chipNoise - 0.5) * 0.024

			// Occasional scraped bare steel on high weld crowns under wear.
			crownWear := twldsSmoothstep(0.62, 0.95, beadMask*beadScallop) * twldsSmoothstep(0.55, 0.85, chipNoise) * wear
			col = twldsLerpRGB(col, bareSteel, crownWear*0.55)
			rough = rough*(1.0-crownWear*0.45) + 0.28*crownWear*0.45

			// Cavity/AO concentrated in weld toe undercuts and rust pits.
			cavity := twldsClamp01(toeGroove*0.78 + (1.0-beadScallop)*beadMask*0.25 + totalRust*0.18)

			heights[idx] = twldsClamp01(h)
			albedoBuf[idx] = col
			roughBuf[idx] = twldsClamp01(rough)
			cavityBuf[idx] = cavity
			anisoX[idx] = (microPeel - 0.5) * 0.35
			anisoY[idx] = (streakFine - 0.5) * 0.45 * rustDrip
		}
	}
}

func twldsEvalHullBead(absDist, halfW, alongPhase, signedNorm float64) (profile, scallop, toe float64) {
	if absDist < halfW {
		t := absDist / halfW // 0 at center, 1 at edge
		arch := math.Sqrt(math.Max(0.0, 1.0-t*t))
		profile = twldsSmoothstep(1.0, 0.15, t) * (0.45 + 0.55*arch)
		// Crescent-shaped overlapping weld ripples curving backward toward bead edges.
		curvedPhase := alongPhase - signedNorm*signedNorm*0.75
		frac := curvedPhase - math.Floor(curvedPhase)
		scallop = 0.5 + 0.5*math.Sin(frac*math.Pi*2.0-0.6)
		scallop = math.Pow(twldsClamp01(scallop), 0.75) * (0.35 + 0.65*arch)
	}
	// Narrow undercut toe groove just outside bead edges.
	toeDist := math.Abs(absDist - halfW*1.08)
	toeW := halfW * 0.48
	if toeDist < toeW {
		toe = 1.0 - twldsSmoothstep(0.0, toeW, toeDist)
	}
	return profile, scallop, toe
}

// twldsSynthesizeArmor generates dark rolled-homogeneous battleship/mech armor plates
// with stepped overlapping lap joints, rows of domed steel rivets, rough torch-cut
// bevels, and battle scratch marks.
func twldsSynthesizeArmor(
	opts twldsOptions,
	heights, anisoX, anisoY []float64,
	albedoBuf []twldsRGB,
	roughBuf, cavityBuf []float64,
) {
	nw, nh := opts.Width, opts.Height
	rep := opts.Repeat
	cols := rep
	rows := rep * 2
	wear := opts.Wear
	seed := opts.Seed

	baseRHA := twldsRGB{0.18, 0.20, 0.23}
	if opts.HasTint {
		baseRHA = opts.TintRGB
	}
	bareMetal := twldsRGB{0.56, 0.60, 0.65}
	grimeCol := twldsRGB{0.07, 0.075, 0.08}
	torchOxide := twldsRGB{0.26, 0.21, 0.18}
	rustAccent := twldsRGB{0.42, 0.18, 0.09}

	rivetsPerRow := 6
	rivetsPerCol := 2

	for y := 0; y < nh; y++ {
		v := float64(y) / float64(nh)
		vy := v*float64(rows) + 0.5
		rowIdx := int(math.Floor(vy))
		rowWrap := twldsModInt(rowIdx, rows)
		localV := vy - float64(rowIdx) // 0 at top edge (under upper lap), 1 at bottom lip (overlaps lower plate)

		rowShift := 0.0
		if rowWrap%2 == 1 {
			rowShift = 0.5
		}

		for x := 0; x < nw; x++ {
			u := float64(x) / float64(nw)
			idx := y*nw + x

			ux := u*float64(cols) + rowShift + 0.25
			colIdx := int(math.Floor(ux))
			colWrap := twldsModInt(colIdx, cols)
			localU := ux - float64(colIdx)

			// Per-plate tone & mill-scale character.
			pTone := (twldsHashFloat(colWrap, rowWrap, seed+19) - 0.5) * 0.12
			pElev := (twldsHashFloat(colWrap, rowWrap, seed+41) - 0.5) * 0.025

			millScale := twldsPeriodicFBM(u, v, rep*5, rep*5, 4, seed+83)
			rollGrain := twldsPeriodicFBM(u, v, rep*6, rep*36, 3, seed+107)
			pits := twldsPeriodicNoise(u, v, rep*32, rep*32, seed+127)
			pitMask := twldsSmoothstep(0.82, 0.97, pits)

			// Stepped overlapping horizontal lap joint:
			// Plate tilts/steps up slightly toward its bottom overlapping lip (localV -> 1),
			// dropping sharply into a shadowed step crevice at localV = 0.
			lapStep := 0.08 * twldsSmoothstep(0.05, 0.94, localV)
			// Sharp drop-off right at the bottom lip (localV in [0.95, 1.0]) and recessed shadow under lip (localV in [0.0, 0.055]).
			lipBevel := 1.0 - twldsSmoothstep(0.94, 0.995, localV)*0.32
			underLapAO := 1.0 - twldsSmoothstep(0.0, 0.095, localV)
			underLapDip := (1.0 - twldsSmoothstep(0.0, 0.04, localV)) * 0.11

			// Vertical butt joint with rough torch-cut bevels.
			distV := math.Min(localU, 1.0-localU)
			torchDrag := twldsPeriodicNoise(u, v, cols*4, rep*48, seed+149) // vertical oxy-fuel striations
			bevelW := 0.048 + (torchDrag-0.5)*0.010
			seamGapW := 0.008
			vBevel := 0.0
			vCrevice := 0.0
			if distV < bevelW {
				t := twldsClamp01((distV - seamGapW) / math.Max(0.005, bevelW-seamGapW))
				vBevel = (1.0 - t) * (0.14 + 0.035*torchDrag)
				vCrevice = 1.0 - twldsSmoothstep(0.0, bevelW*0.75, distV)
			}
			if distV < seamGapW {
				vBevel = 0.22
				vCrevice = 1.0
			}

			// Domed steel rivets arranged in rows along top/bottom lap margins and vertical edges.
			rivetH, rivetCollar, rivetCrown := twldsEvalArmorRivets(localU, localV, rivetsPerRow, rivetsPerCol, colWrap, rowWrap, seed)

			// Battle scratch marks: multi-directional sharp anisotropic gouges.
			sc1 := twldsEvalScratchLayer(u, v, rep, 0.38, seed+211)
			sc2 := twldsEvalScratchLayer(u, v, rep, -0.62, seed+239)
			sc3 := twldsEvalScratchLayer(u, v, rep, 0.12, seed+263)
			scratchRaw := math.Max(sc1, math.Max(sc2*0.85, sc3*0.7))
			scratchMask := twldsClamp01(scratchRaw * (0.28 + 0.72*wear))

			// Combine height.
			h := (0.42+pElev+lapStep)*lipBevel - underLapDip - vBevel
			h += (millScale-0.5)*0.026 + (rollGrain-0.5)*0.014 - pitMask*0.024
			h += rivetH*0.24 - rivetCollar*0.035 - scratchMask*0.045

			// Base dark RHA steel color.
			col := baseRHA
			col = twldsScaleRGB(col, 1.0+pTone+(millScale-0.5)*0.22+(rollGrain-0.5)*0.10)

			// Torch-cut bevel slag discoloration & striations.
			torchMask := twldsClamp01((vBevel / 0.16) * (1.0 - vCrevice*0.5))
			col = twldsLerpRGB(col, torchOxide, torchMask*0.55)

			// Rivet shading: slightly brighter burnished steel on dome crowns.
			if rivetH > 0.01 {
				rivetSteel := twldsLerpRGB(twldsScaleRGB(baseRHA, 1.15), bareMetal, 0.22+0.35*wear*rivetCrown)
				col = twldsLerpRGB(col, rivetSteel, twldsSmoothstep(0.02, 0.25, rivetH))
			}

			// Edge wear on exposed bottom lap lip and bevel ridge.
			lipEdge := twldsSmoothstep(0.89, 0.96, localV) * (1.0 - twldsSmoothstep(0.96, 0.995, localV))
			edgeWear := twldsClamp01((lipEdge + rivetCrown*0.85) * (0.25 + 0.75*wear) * (0.55 + 0.45*millScale))
			col = twldsLerpRGB(col, bareMetal, edgeWear*0.52)

			// Battle scratches expose bright raw steel.
			col = twldsLerpRGB(col, bareMetal, scratchMask*0.72)

			// Grime & oil buildup in lap crevices and rivet collars.
			grimeMask := twldsClamp01(underLapAO*0.85 + vCrevice*0.80 + rivetCollar*0.75)
			col = twldsLerpRGB(col, grimeCol, grimeMask*(0.55+0.25*wear))

			// Subtle crevice rust at higher wear.
			creviceRust := twldsClamp01(grimeMask * twldsSmoothstep(0.45, 0.85, millScale) * wear * 0.65)
			col = twldsLerpRGB(col, rustAccent, creviceRust)

			// Roughness: dark matte mill scale (~0.56), rougher in grime/torch cuts, glossier on bare scratches & burnished edges.
			rough := 0.56 + (0.5-millScale)*0.14 + pitMask*0.18 + torchMask*0.20 + grimeMask*0.24
			rough += wear * 0.14 * (1.0 - scratchMask)
			rough = rough*(1.0-scratchMask*0.62) + 0.22*scratchMask*0.62
			rough = rough*(1.0-edgeWear*0.40) + 0.30*edgeWear*0.40

			cavity := twldsClamp01(underLapAO*0.88 + vCrevice*0.85 + rivetCollar*0.70 + pitMask*0.25)

			heights[idx] = twldsClamp01(h)
			albedoBuf[idx] = col
			roughBuf[idx] = twldsClamp01(rough)
			cavityBuf[idx] = cavity
			anisoX[idx] = (torchDrag-0.5)*torchMask*0.8 + (sc1-sc2)*scratchMask*0.7
			anisoY[idx] = (rollGrain-0.5)*0.45 + (sc3-sc1)*scratchMask*0.5
		}
	}
}

func twldsEvalArmorRivets(localU, localV float64, perRow, perCol, colID, rowID int, seed int64) (dome, collar, crown float64) {
	// Plate aspect is 2:1 (width:height), so scale U by 2.0 to keep rivets circular.
	radius := 0.044

	checkRivet := func(cu, cv float64, rid int) {
		// Slight deterministic jitter so rivets feel hand-bucked.
		ju := (twldsHashFloat(colID*31+rid, rowID*17+1, seed+307) - 0.5) * 0.004
		jv := (twldsHashFloat(colID*31+rid, rowID*17+2, seed+313) - 0.5) * 0.008
		du := (localU - (cu + ju)) * 2.0
		dv := localV - (cv + jv)
		dist := math.Hypot(du, dv)
		if dist < radius {
			t := dist / radius
			d := math.Sqrt(math.Max(0.0, 1.0-t*t))
			// Slight flattened dome cap like hot-driven battleship rivets.
			d = 0.25*d + 0.75*math.Pow(d, 0.72)
			if d > dome {
				dome = d
				crown = twldsSmoothstep(0.65, 0.0, t)
			}
		} else if dist < radius*1.48 {
			c := 1.0 - twldsSmoothstep(radius, radius*1.48, dist)
			if c > collar {
				collar = c
			}
		}
	}

	// Horizontal rows near top and bottom margins.
	for i := 0; i < perRow; i++ {
		cu := (float64(i) + 0.5) / float64(perRow)
		checkRivet(cu, 0.15, i*2)
		checkRivet(cu, 0.85, i*2+1)
	}
	// Vertical rivets along left and right edges (between top and bottom rows).
	for j := 0; j < perCol; j++ {
		cv := 0.36 + float64(j)*0.28
		checkRivet(0.075, cv, 100+j*2)
		checkRivet(0.925, cv, 100+j*2+1)
	}
	return dome, collar, crown
}

func twldsEvalScratchLayer(u, v float64, rep int, slope float64, seed int64) float64 {
	// Integer-periodic sheared coordinates guarantee seamless tiling across [0, 1).
	su := u + v*math.Round(slope*2.0)*0.5
	sv := v
	nLong := twldsPeriodicNoise(su, sv, rep*4, rep*44, seed)
	nBreak := twldsPeriodicNoise(u, v, rep*7, rep*7, seed+17)
	ridge := 1.0 - math.Abs(nLong*2.0-1.0)
	line := math.Pow(twldsClamp01(ridge), 10.0)
	gate := twldsSmoothstep(0.58, 0.84, nBreak)
	return line * gate
}

// twldsSynthesizeTIG generates raw brushed stainless steel sheets joined by crisp
// stacked-dime TIG weld beads flanked by iridescent straw-gold, violet, and
// cobalt-blue heat-affected oxidation zones (HAZ).
func twldsSynthesizeTIG(
	opts twldsOptions,
	heights, anisoX, anisoY []float64,
	albedoBuf []twldsRGB,
	roughBuf, cavityBuf []float64,
) {
	nw, nh := opts.Width, opts.Height
	rep := opts.Repeat
	wear := opts.Wear
	seed := opts.Seed

	baseSteel := twldsRGB{0.72, 0.75, 0.78}
	if opts.HasTint {
		baseSteel = opts.TintRGB
	}
	hazDark := twldsRGB{0.28, 0.31, 0.36}
	hazCobalt := twldsRGB{0.15, 0.30, 0.66}
	hazViolet := twldsRGB{0.46, 0.21, 0.56}
	hazGold := twldsRGB{0.78, 0.60, 0.25}
	dimeBright := twldsRGB{0.86, 0.88, 0.91}

	beadHalfW := 0.044 // in sheet-cell units
	hazWidth := 0.145
	dimesPerTile := float64(rep) * 32.0

	for y := 0; y < nh; y++ {
		v := float64(y) / float64(nh)
		vy := v*float64(rep) + 0.5
		rowIdx := int(math.Floor(vy))
		rowWrap := twldsModInt(rowIdx, rep)
		localV := vy - float64(rowIdx)

		for x := 0; x < nw; x++ {
			u := float64(x) / float64(nw)
			idx := y*nw + x

			ux := u*float64(rep) + 0.5
			colIdx := int(math.Floor(ux))
			colWrap := twldsModInt(colIdx, rep)
			localU := ux - float64(colIdx)

			// Per-sheet subtle tonal & brushed orientation variation.
			sheetTone := (twldsHashFloat(colWrap, rowWrap, seed+13) - 0.5) * 0.06
			brushHoriz := (colWrap+rowWrap)%2 == 0

			var brushFine, brushMed, brushTiltX, brushTiltY float64
			if brushHoriz {
				brushFine = twldsPeriodicFBM(u, v, rep*4, rep*64, 3, seed+47)
				brushMed = twldsPeriodicNoise(u, v, rep*2, rep*28, seed+59)
				brushTiltY = (brushFine - 0.5) * 0.9
			} else {
				brushFine = twldsPeriodicFBM(u, v, rep*64, rep*4, 3, seed+47)
				brushMed = twldsPeriodicNoise(u, v, rep*28, rep*2, seed+59)
				brushTiltX = (brushFine - 0.5) * 0.9
			}

			// Subtle organic heat wobble for HAZ band boundaries.
			hazWobble := (twldsPeriodicFBM(u, v, rep*10, rep*10, 2, seed+89) - 0.5) * 0.032
			beadWobbleH := (twldsPeriodicNoise(u, v, rep*12, rep, seed+103) - 0.5) * 0.006
			beadWobbleV := (twldsPeriodicNoise(u, v, rep, rep*12, seed+109) - 0.5) * 0.006

			// Signed distance to nearest horizontal and vertical weld seams.
			distH := localV + beadWobbleH
			if distH > 0.5 {
				distH = distH - 1.0
			}
			absH := math.Abs(distH)

			distV := localU + beadWobbleV
			if distV > 0.5 {
				distV = distV - 1.0
			}
			absV := math.Abs(distV)

			// Evaluate crisp stacked-dime TIG weld beads.
			hProf, hDime, hEdge := twldsEvalTIGBead(absH, beadHalfW, u*dimesPerTile, distH/beadHalfW)
			vProf, vDime, vEdge := twldsEvalTIGBead(absV, beadHalfW, v*dimesPerTile, distV/beadHalfW)

			beadProf := math.Max(hProf, vProf)
			dimeVal := hDime
			if vProf > hProf {
				dimeVal = vDime
			}
			fusionEdge := math.Max(hEdge, vEdge)

			// Heat-Affected Zone (HAZ) distance outside the weld bead.
			minSeamDist := math.Min(absH, absV)
			hazDist := (minSeamDist - beadHalfW*0.92 + hazWobble) / hazWidth
			hazCol, hazStrength := twldsEvalHAZColor(hazDist, hazDark, hazCobalt, hazViolet, hazGold)

			// Fine handling scratches & tarnish driven by -wear.
			wearNoise := twldsPeriodicFBM(u, v, rep*12, rep*12, 3, seed+167)
			fineScratch := twldsEvalScratchLayer(u, v, rep, 0.5, seed+191) * wear

			// Base height: flat stainless sheet + brushed micro-grooves + crisp stacked-dime bead.
			h := 0.46 + (brushFine-0.5)*0.016 + (brushMed-0.5)*0.008
			h += beadProf*(0.16+0.12*dimeVal) - fusionEdge*0.025 - fineScratch*0.025

			// Base brushed stainless albedo.
			col := twldsScaleRGB(baseSteel, 1.0+sheetTone+(brushFine-0.5)*0.11+(brushMed-0.5)*0.05)

			// Apply iridescent HAZ temper bands outside the bead.
			if hazStrength > 0.001 && beadProf < 0.85 {
				hazBlend := hazStrength * (1.0 - beadProf*0.85) * (0.88 - 0.18*wear)
				col = twldsLerpRGB(col, hazCol, twldsClamp01(hazBlend))
			}

			// Stacked-dime TIG bead coloring: bright metallic dime crests with faint straw/blue tint in troughs.
			if beadProf > 0.01 {
				beadBase := twldsLerpRGB(hazViolet, dimeBright, 0.45+0.55*dimeVal)
				beadBase = twldsLerpRGB(beadBase, twldsScaleRGB(baseSteel, 1.12), 0.55)
				col = twldsLerpRGB(col, beadBase, twldsSmoothstep(0.05, 0.45, beadProf))
			}

			// Wear adds subtle oxidation tarnish and fine bright scuffs.
			tarnish := twldsSmoothstep(0.45, 0.85, wearNoise) * wear * 0.28
			col = twldsScaleRGB(col, 1.0-tarnish)
			col = twldsLerpRGB(col, dimeBright, fineScratch*0.45)

			// Roughness: crisp satin stainless (~0.25), shinier on TIG dime crests (~0.17),
			// slightly rougher in oxidized HAZ and worn tarnish.
			rough := 0.25 + (0.5-brushFine)*0.07 + hazStrength*0.09 + fusionEdge*0.14
			if beadProf > 0.05 {
				beadRough := 0.32 - 0.15*dimeVal
				rough = rough*(1.0-beadProf) + beadRough*beadProf
			}
			rough += wear * (0.18 + 0.14*wearNoise)
			rough = rough*(1.0-fineScratch*0.35) + 0.18*fineScratch*0.35

			cavity := twldsClamp01(fusionEdge*0.62 + (1.0-dimeVal)*beadProf*0.32 + fineScratch*0.18)

			heights[idx] = twldsClamp01(h)
			albedoBuf[idx] = col
			roughBuf[idx] = twldsClamp01(rough)
			cavityBuf[idx] = cavity
			anisoX[idx] = brushTiltX
			anisoY[idx] = brushTiltY
		}
	}
}

func twldsEvalTIGBead(absDist, halfW, dimePhase, signedNorm float64) (profile, dime, edge float64) {
	if absDist < halfW {
		t := absDist / halfW
		arch := math.Sqrt(math.Max(0.0, 1.0-t*t))
		profile = twldsSmoothstep(1.0, 0.12, t) * (0.40 + 0.60*arch)

		// Tight, crisp stacked-dime crescent ripples curving smoothly across the bead.
		curved := dimePhase - signedNorm*signedNorm*0.58
		frac := curved - math.Floor(curved)
		// Asymmetric sawtooth-arc profile like overlapping circular weld puddles.
		crest := math.Sin(frac * math.Pi)
		ridge := twldsSmoothstep(0.08, 0.35, frac) * (1.0 - twldsSmoothstep(0.55, 0.96, frac)*0.55)
		dime = (0.45*crest + 0.55*ridge) * (0.30 + 0.70*arch)
	}
	edgeDist := math.Abs(absDist - halfW*1.02)
	edgeW := halfW * 0.35
	if edgeDist < edgeW {
		edge = 1.0 - twldsSmoothstep(0.0, edgeW, edgeDist)
	}
	return profile, dime, edge
}

func twldsEvalHAZColor(t float64, dark, cobalt, violet, gold twldsRGB) (twldsRGB, float64) {
	if t <= -0.05 || t >= 1.0 {
		return twldsRGB{}, 0
	}
	// Thin-film oxidation spectrum moving outward from weld toe:
	// 0.00..0.14: dark heat toe -> cobalt blue
	// 0.14..0.38: cobalt blue -> violet
	// 0.38..0.68: violet -> straw-gold
	// 0.68..1.00: straw-gold fading smoothly into bare stainless
	var c twldsRGB
	switch {
	case t < 0.14:
		k := twldsClamp01((t + 0.05) / 0.19)
		c = twldsLerpRGB(dark, cobalt, k)
	case t < 0.38:
		k := twldsClamp01((t - 0.14) / 0.24)
		c = twldsLerpRGB(cobalt, violet, k)
	case t < 0.68:
		k := twldsClamp01((t - 0.38) / 0.30)
		c = twldsLerpRGB(violet, gold, k)
	default:
		c = gold
	}
	fadeIn := twldsSmoothstep(-0.04, 0.06, t)
	fadeOut := 1.0 - twldsSmoothstep(0.62, 1.0, t)
	return c, fadeIn * fadeOut * 0.85
}

func twldsSeamlessEdgeDiff(img *image.NRGBA) float64 {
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

func twldsPeriodicFBM(u, v float64, px, py, octaves int, seed int64) float64 {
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
		total += amp * twldsPeriodicNoise(u, v, curPX, curPY, seed+int64(i)*131)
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

func twldsPeriodicNoise(u, v float64, px, py int, seed int64) float64 {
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

	ix0 := twldsModInt(x0, px)
	iy0 := twldsModInt(y0, py)
	ix1 := twldsModInt(x0+1, px)
	iy1 := twldsModInt(y0+1, py)

	n00 := twldsHashFloat(ix0, iy0, seed)
	n10 := twldsHashFloat(ix1, iy0, seed)
	n01 := twldsHashFloat(ix0, iy1, seed)
	n11 := twldsHashFloat(ix1, iy1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func twldsHashFloat(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xbf58476d1ce4e5b9 ^ uint64(seed)*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func twldsModInt(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func twldsLerpRGB(a, b twldsRGB, t float64) twldsRGB {
	return twldsRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func twldsScaleRGB(c twldsRGB, s float64) twldsRGB {
	return twldsRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func twldsSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := twldsClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func twldsClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func twldsToByte(v float64) uint8 {
	c := twldsClamp01(v)
	return uint8(math.Round(c * 255.0))
}
