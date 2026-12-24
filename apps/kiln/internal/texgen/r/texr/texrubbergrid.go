package texr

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
	trbrgDefaultSize   = 512
	trbrgMinSize       = 16
	trbrgMaxSize       = 4096
	trbrgDefaultRepeat = 4
	trbrgMinRepeat     = 1
	trbrgMaxRepeat     = 32
	trbrgDefaultWear   = 0.25
	trbrgDefaultSeed   = int64(42)
)

var trbrgStyles = []string{"coin", "perforated", "ribbed"}

var TexrubbergridCommand = &clikit.Command{
	Name:    "texrubbergrid",
	Summary: "Synthesize seamless procedural studded, perforated, and ribbed rubber flooring PBR textures (albedo, normal, roughness, AO, height)",
	Define:  trbrgDefine,
}

type trbrgResult struct {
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
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type trbrgOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type trbrgMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	SeamlessEdgeDiff float64
}

type trbrgRGB struct {
	r, g, b float64
}

type trbrgPalette struct {
	peak   trbrgRGB
	body   trbrgRGB
	valley trbrgRGB
	void   trbrgRGB
	scuff  trbrgRGB
	dust   trbrgRGB
}

type trbrgOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

func trbrgDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo, normal, roughness, ao, height) (required)")
	fs.StringVar(&style, "style", "coin", "rubber flooring `style` ("+strings.Join(trbrgStyles, ", ")+")")
	size := clikit.SizeVar(fs, trbrgDefaultSize, trbrgMinSize, trbrgMaxSize)
	fs.IntVar(&repeat, "repeat", trbrgDefaultRepeat, fmt.Sprintf("pattern `repeats` per tile (%d..%d)", trbrgMinRepeat, trbrgMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` or #RGB hex base rubber color override")
	fs.Float64Var(&wear, "wear", trbrgDefaultWear, "surface `wear`, scuffing, and dust accumulation factor (0..1)")
	fs.Int64Var(&seed, "seed", trbrgDefaultSeed, "deterministic integer `seed` for grain, scuff, and dust variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex rubbergrid takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex rubbergrid requires -o <dir>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !trbrgContains(trbrgStyles, style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(trbrgStyles, ", "), style)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < trbrgMinRepeat || repeat > trbrgMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", trbrgMinRepeat, trbrgMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		tint = strings.TrimSpace(tint)
		if tint != "" {
			if _, err := trbrgParseHexColor(tint); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := trbrgOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := trbrgSynthesize(opts)
		paths := trbrgResolvePaths(outDir)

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
			if err := trbrgWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := trbrgResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texrubbergrid"},
			OutDir:           outDir,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Resolution:       [2]int{opts.Width, opts.Height},
			Style:            opts.Style,
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func trbrgContains(list []string, val string) bool {
	for _, v := range list {
		if v == val {
			return true
		}
	}
	return false
}

func trbrgParseHexColor(s string) (trbrgRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(raw) {
	case 3:
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	case 6:
	default:
		return trbrgRGB{}, fmt.Errorf("expected #RRGGBB or #RGB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return trbrgRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return trbrgRGB{
		r: float64((v>>16)&0xff) / 255.0,
		g: float64((v>>8)&0xff) / 255.0,
		b: float64(v&0xff) / 255.0,
	}, nil
}

func trbrgResolvePaths(outDir string) trbrgOutputPaths {
	return trbrgOutputPaths{
		albedo:    filepath.Join(outDir, "albedo.png"),
		normal:    filepath.Join(outDir, "normal.png"),
		roughness: filepath.Join(outDir, "roughness.png"),
		ao:        filepath.Join(outDir, "ao.png"),
		height:    filepath.Join(outDir, "height.png"),
	}
}

func trbrgWritePNG(path string, img *image.NRGBA) error {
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

func trbrgPaletteForOptions(style, tintHex string) trbrgPalette {
	var base trbrgRGB
	switch style {
	case "perforated":
		base = trbrgRGB{0.115, 0.120, 0.126}
	case "ribbed":
		base = trbrgRGB{0.125, 0.130, 0.136}
	default: // coin
		base = trbrgRGB{0.165, 0.172, 0.180}
	}
	if tintHex != "" {
		if parsed, err := trbrgParseHexColor(tintHex); err == nil {
			base = parsed
		}
	}

	return trbrgPalette{
		peak:   trbrgClampRGB(trbrgAddRGB(trbrgScaleRGB(base, 1.16), trbrgRGB{0.015, 0.015, 0.016})),
		body:   trbrgClampRGB(base),
		valley: trbrgClampRGB(trbrgScaleRGB(base, 0.72)),
		void:   trbrgClampRGB(trbrgScaleRGB(base, 0.18)),
		scuff:  trbrgClampRGB(trbrgLerpRGB(base, trbrgRGB{0.44, 0.45, 0.47}, 0.42)),
		dust:   trbrgClampRGB(trbrgLerpRGB(base, trbrgRGB{0.34, 0.33, 0.30}, 0.58)),
	}
}

func trbrgSynthesize(opts trbrgOptions) trbrgMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	albedoBuf := make([]trbrgRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	pal := trbrgPaletteForOptions(opts.Style, opts.Tint)

	switch opts.Style {
	case "perforated":
		trbrgSynthesizePerforated(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	case "ribbed":
		trbrgSynthesizeRibbed(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	default: // coin
		trbrgSynthesizeCoin(opts, pal, heights, albedoBuf, roughBuf, cavityBuf)
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	aoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	normalStrength := 3.2
	switch opts.Style {
	case "perforated":
		normalStrength = 3.8
	case "ribbed":
		normalStrength = 3.5
	}
	// Each axis spans one tile, so the slope scales with that axis's side.
	gradScaleX := max(normalStrength*(float64(w)/512.0), 0.95)
	gradScaleY := max(normalStrength*(float64(h)/512.0), 0.95)

	var sumLuma, sumRough, sumAO float64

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
				R: trbrgToByte(nx*0.5 + 0.5),
				G: trbrgToByte(ny*0.5 + 0.5),
				B: trbrgToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := trbrgClamp01((localMean - hC) * 2.8)
			ao := trbrgClamp01(1.0 - cavityBuf[idx]*0.82 - crevice*0.24)
			aoByte := trbrgToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})
			sumAO += ao

			hByte := trbrgToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := trbrgClamp01(roughBuf[idx])
			rByte := trbrgToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := trbrgClamp01(c.r)
			gC := trbrgClamp01(c.g)
			bC := trbrgClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: trbrgToByte(rC),
				G: trbrgToByte(gC),
				B: trbrgToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := trbrgSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return trbrgMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

// trbrgSynthesizeCoin builds uniform rows of raised beveled circular coin studs
// with scuffed shiny tops and dusty matte inter-stud valleys.
func trbrgSynthesizeCoin(
	opts trbrgOptions,
	pal trbrgPalette,
	heights []float64,
	albedoBuf []trbrgRGB,
	roughBuf []float64,
	cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	wear := opts.Wear
	seed := opts.Seed
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	const (
		studR  = 0.345
		bevelW = 0.065
		outerR = studR + bevelW
	)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		gy := v * float64(rep)
		cy := int(math.Floor(gy))
		fy := gy - float64(cy) - 0.5
		cellY := trbrgModInt(cy, rep)

		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			gx := u * float64(rep)
			cx := int(math.Floor(gx))
			fx := gx - float64(cx) - 0.5
			cellX := trbrgModInt(cx, rep)
			idx := y*w + x

			r := math.Hypot(fx, fy)

			// Per-stud slight deterministic vulcanization/batch shift.
			studVar := (trbrgHashFloat(cellX, cellY, seed+19) - 0.5) * 0.08
			// Molded rubber micro-grain and broad foot-traffic wear patches.
			grain := trbrgPeriodicFBM(u, v, rep*12, rep*12, 3, seed+101)
			finePebble := trbrgPeriodicNoise(u, v, rep*24, rep*24, seed+211)
			traffic := trbrgPeriodicFBM(u, v, rep*2, rep*2, 3, seed+307)
			scuffStreak := trbrgPeriodicFBM(u+v, v-u, rep*4, rep*2, 2, seed+409)

			// Stud elevation mask: 1.0 on flat coin top, smooth S-bevel down to 0.0 in valley.
			studMask := 1.0 - trbrgSmoothstep(studR, outerR, r)
			topMask := 1.0 - trbrgSmoothstep(studR-0.025, studR+0.015, r)
			bevelMask := studMask * (1.0 - topMask)
			valleyMask := 1.0 - studMask

			// Slight convex crown and faint concentric mold mark on coin top.
			crownDome := 0.0
			moldRing := 0.0
			if r < outerR {
				rn := trbrgClamp01(r / studR)
				crownDome = (1.0 - rn*rn) * 0.045 * topMask
				moldRing = math.Sin(rn*math.Pi*4.0) * 0.006 * topMask * (1.0 - 0.6*wear)
			}

			// Base height profile + molded rubber grain.
			hgt := 0.22 + 0.66*studMask + crownDome + moldRing
			hgt += (grain-0.5)*0.032 + (finePebble-0.5)*0.016*(0.45+0.55*valleyMask)

			// Ambient occlusion: deepest right around the beveled fillet base of each stud.
			filletRing := math.Exp(-math.Pow((r-(outerR+0.015))/0.055, 2.0))
			valleyAO := valleyMask * (0.28 + 0.36*filletRing)
			cavity := trbrgClamp01(valleyAO + bevelMask*0.14)

			// Albedo: dark charcoal coin tops, darker recessed valleys, dusty grime in valleys,
			// and light grey-rubber scuffing on worn coin tops and shoulders.
			col := trbrgLerpRGB(pal.valley, pal.body, studMask)
			col = trbrgLerpRGB(col, pal.peak, topMask*0.68+bevelMask*0.35)
			col = trbrgScaleRGB(col, 1.0+studVar*studMask+(grain-0.5)*0.12)

			dustAmt := trbrgClamp01(valleyMask * (0.12 + 0.68*wear) * (0.45 + 0.75*traffic) * (0.7 + 0.3*filletRing))
			col = trbrgLerpRGB(col, pal.dust, dustAmt*0.58)

			scuffAmt := trbrgClamp01((topMask + bevelMask*0.65) * (0.10 + 0.78*wear) * trbrgSmoothstep(0.38, 0.82, scuffStreak*0.6+traffic*0.4))
			col = trbrgLerpRGB(col, pal.scuff, scuffAmt*0.44)

			// Roughness: polished/scuffed shinier tops, matte dusty inter-stud valleys.
			topRough := 0.40 - 0.14*traffic - 0.08*wear*scuffStreak + (finePebble-0.5)*0.06
			valleyRough := 0.74 + 0.14*dustAmt + 0.08*wear + (grain-0.5)*0.08
			rough := trbrgLerp(valleyRough, topRough, studMask)
			rough += bevelMask * 0.05

			heights[idx] = trbrgClamp01(hgt)
			albedoBuf[idx] = col
			roughBuf[idx] = trbrgClamp01(rough)
			cavityBuf[idx] = cavity
		}
	}
}

// trbrgSynthesizePerforated builds a heavy black industrial anti-fatigue rubber
// drainage mat with beveled circular drain holes, raised corner grip nibs,
// drainage micro-channels, and strong AO cavity contrast.
func trbrgSynthesizePerforated(
	opts trbrgOptions,
	pal trbrgPalette,
	heights []float64,
	albedoBuf []trbrgRGB,
	roughBuf []float64,
	cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	wear := opts.Wear
	seed := opts.Seed
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	const (
		holeR      = 0.245
		holeBevelR = 0.325
		lipOuterR  = 0.385
		nibR       = 0.105
		nibBevelR  = 0.155
	)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		gy := v * float64(rep)
		cy := int(math.Floor(gy))
		fy := gy - float64(cy) - 0.5

		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			gx := u * float64(rep)
			cx := int(math.Floor(gx))
			fx := gx - float64(cx) - 0.5
			idx := y*w + x

			// Radial distance to cell-center drain hole.
			rHole := math.Hypot(fx, fy)
			// Radial distance to nearest corner grip nib (shared periodically across corners).
			cornerX := 0.5 - math.Abs(fx)
			cornerY := 0.5 - math.Abs(fy)
			rNib := math.Hypot(cornerX, cornerY)

			grain := trbrgPeriodicFBM(u, v, rep*14, rep*14, 3, seed+137)
			fineGrain := trbrgPeriodicNoise(u, v, rep*28, rep*28, seed+251)
			wearPatch := trbrgPeriodicFBM(u, v, rep*2, rep*2, 3, seed+353)
			scuffNoise := trbrgPeriodicFBM(u, v, rep*7, rep*7, 2, seed+467)

			// Drain hole cavity mask: 1.0 inside deep hole, transitioning across bevel rim.
			holeDeep := 1.0 - trbrgSmoothstep(holeR-0.02, holeR+0.02, rHole)
			holeSlope := trbrgSmoothstep(holeR, holeBevelR, rHole)

			// Subtle raised reinforcement lip around each drain hole.
			lipMask := math.Exp(-math.Pow((rHole-0.345)/0.038, 2.0)) * holeSlope

			// Shallow orthogonal drainage grooves along cell midlines between holes.
			grooveAxis := math.Min(math.Abs(fx), math.Abs(fy))
			grooveMask := (1.0 - trbrgSmoothstep(0.025, 0.085, grooveAxis)) * trbrgSmoothstep(lipOuterR-0.03, lipOuterR+0.04, rHole)

			// Raised circular grip nibs at cell corners.
			nibMask := 1.0 - trbrgSmoothstep(nibR, nibBevelR, rNib)
			nibTop := 1.0 - trbrgSmoothstep(nibR-0.02, nibR+0.015, rNib)
			nibFillet := math.Exp(-math.Pow((rNib-(nibBevelR+0.012))/0.04, 2.0))

			// Assemble mat height field.
			webH := 0.58 + 0.085*lipMask - 0.075*grooveMask + 0.30*nibMask
			hgt := trbrgLerp(0.04, webH, holeSlope)
			hgt += (grain-0.5)*0.030*holeSlope + (fineGrain-0.5)*0.015*holeSlope

			// Strong AO cavity contrast: deep drain holes near black, dark beveled hole walls,
			// subtle groove and nib-base contact shadows.
			holeWallAO := (1.0 - holeSlope) * 0.96
			holeRimAO := math.Exp(-math.Pow((rHole-holeBevelR)/0.05, 2.0)) * 0.22
			cavity := trbrgClamp01(holeWallAO + holeDeep*0.18 + holeRimAO + grooveMask*0.24 + nibFillet*0.20)

			// Albedo: heavy black industrial rubber on web & nibs, deep dark cavity in drain holes.
			col := trbrgLerpRGB(pal.void, pal.body, holeSlope)
			col = trbrgLerpRGB(col, pal.peak, trbrgClamp01(nibTop*0.75+lipMask*0.40))
			col = trbrgLerpRGB(col, pal.valley, grooveMask*0.45)
			col = trbrgScaleRGB(col, 1.0+(grain-0.5)*0.12*holeSlope)

			// Workshop dust in drainage grooves and around nib bases (never lightening deep void).
			dustZone := trbrgClamp01((grooveMask*0.85 + nibFillet*0.55 + (1.0-nibMask)*0.42) * holeSlope)
			dustAmt := trbrgClamp01(dustZone * (0.08 + 0.80*wear) * (0.45 + 0.75*wearPatch))
			col = trbrgLerpRGB(col, pal.dust, dustAmt*0.62)

			// Worn rubber scuffing on raised grip nibs and hole reinforcement lips.
			raisedZone := trbrgClamp01(nibTop + lipMask*0.70)
			scuffAmt := trbrgClamp01(raisedZone * (0.06 + 0.82*wear) * trbrgSmoothstep(0.32, 0.78, scuffNoise*0.55+wearPatch*0.45))
			col = trbrgLerpRGB(col, pal.scuff, scuffAmt*0.55)

			// Roughness: matte industrial rubber web, slightly buffed on nib tops, very rough in cavities/dust.
			webRough := 0.70 + (grain-0.5)*0.08 + dustAmt*0.18 + wear*0.06
			nibRough := 0.52 - 0.10*wear*scuffNoise + (fineGrain-0.5)*0.06
			rough := trbrgLerp(webRough, nibRough, nibMask)
			rough = trbrgLerp(0.92, rough, holeSlope)

			heights[idx] = trbrgClamp01(hgt)
			albedoBuf[idx] = col
			roughBuf[idx] = trbrgClamp01(rough)
			cavityBuf[idx] = cavity
		}
	}
}

// trbrgSynthesizeRibbed builds a fine-corrugated black rubber garage/corridor
// runner mat with crisp parallel V-groove traction ribs, subtle rubber grain,
// and worn dusty tread peaks.
func trbrgSynthesizeRibbed(
	opts trbrgOptions,
	pal trbrgPalette,
	heights []float64,
	albedoBuf []trbrgRGB,
	roughBuf []float64,
	cavityBuf []float64,
) {
	w, h := opts.Width, opts.Height
	rep := opts.Repeat
	wear := opts.Wear
	seed := opts.Seed
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	// Four fine traction ribs per pattern repeat (16 crisp ribs at default repeat=4).
	ribCount := rep * 4

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := y*w + x

			gu := u * float64(ribCount)
			ribIdx := trbrgModInt(int(math.Floor(gu)), ribCount)
			phase := gu - math.Floor(gu) // [0, 1)
			// Distance from rib center peak: 0 at peak center, 1 at V-groove bottom.
			dist := math.Abs(phase-0.5) * 2.0

			// Crisp trapezoidal / V-groove rib profile.
			const (
				peakHalf   = 0.22
				valleyHalf = 0.86
			)
			var ribProfile float64
			switch {
			case dist <= peakHalf:
				// Subtle flat-crowned tread peak.
				t := dist / peakHalf
				ribProfile = 1.0 - 0.04*t*t
			case dist >= valleyHalf:
				// Rounded narrow V-groove floor.
				t := (dist - valleyHalf) / (1.0 - valleyHalf)
				ribProfile = 0.04 * (1.0 - t*t)
			default:
				// Steep crisp V-groove flank.
				t := (dist - peakHalf) / (valleyHalf - peakHalf)
				// Blend linear slope with mild shoulder rounding for clean normals.
				lin := 1.0 - t
				sm := 1.0 - t*t*(3.0-2.0*t)
				ribProfile = 0.04 + 0.92*(0.72*lin+0.28*sm)
			}

			peakMask := 1.0 - trbrgSmoothstep(peakHalf-0.04, peakHalf+0.12, dist)
			grooveMask := trbrgSmoothstep(valleyHalf-0.18, valleyHalf+0.04, dist)

			// Per-rib tiny extrusion variation + fine rubber grain + longitudinal extrusion lines.
			ribVar := (trbrgHashFloat(ribIdx, 13, seed+71) - 0.5) * 0.05
			grain := trbrgPeriodicFBM(u, v, ribCount*2, rep*12, 3, seed+173)
			extrusion := trbrgPeriodicNoise(u, v, ribCount*4, rep*2, seed+277)
			traffic := trbrgPeriodicFBM(u, v, rep*2, rep*2, 3, seed+389)
			crossScuff := trbrgPeriodicFBM(u, v, rep*3, rep*10, 2, seed+503)

			// Height with fine rubber grain and faint wear flattening on trafficked peaks.
			wearFlatten := peakMask * wear * 0.035 * traffic
			hgt := 0.16 + 0.72*ribProfile - wearFlatten
			hgt += (grain-0.5)*0.028 + (extrusion-0.5)*0.014

			// AO: deep shadow along narrow V-groove bottoms, bright along tread peaks.
			cavity := trbrgClamp01(grooveMask*0.72 + (1.0-ribProfile)*0.22)

			// Albedo: deep black runner rubber with worn dusty tread peaks and dusty groove floors.
			col := trbrgLerpRGB(pal.valley, pal.body, trbrgSmoothstep(0.05, 0.55, ribProfile))
			col = trbrgLerpRGB(col, pal.peak, peakMask*0.62)
			col = trbrgScaleRGB(col, 1.0+ribVar+(grain-0.5)*0.11+(extrusion-0.5)*0.05)

			// Dusty chalky wear on exposed tread peaks from foot/tire traffic.
			peakWear := trbrgClamp01(peakMask * (0.08 + 0.86*wear) * trbrgSmoothstep(0.28, 0.78, crossScuff*0.55+traffic*0.45))
			col = trbrgLerpRGB(col, pal.scuff, peakWear*0.64)

			// Matte garage dust trapped in the V-grooves and lower flanks.
			grooveDust := trbrgClamp01((grooveMask*0.85 + (1.0-ribProfile)*0.30) * (0.10 + 0.80*wear) * (0.45 + 0.70*traffic))
			col = trbrgLerpRGB(col, pal.dust, grooveDust*0.58)

			// Roughness: tread peaks are slightly satin-buffed where clean, rougher with chalky wear,
			// V-grooves stay matte and dusty.
			peakRough := 0.46 + 0.16*peakWear - 0.08*(1.0-wear)*traffic + (grain-0.5)*0.07
			grooveRough := 0.78 + 0.12*grooveDust + 0.06*wear + (grain-0.5)*0.06
			rough := trbrgLerp(grooveRough, peakRough, trbrgSmoothstep(0.15, 0.85, ribProfile))

			heights[idx] = trbrgClamp01(hgt)
			albedoBuf[idx] = col
			roughBuf[idx] = trbrgClamp01(rough)
			cavityBuf[idx] = cavity
		}
	}
}

func trbrgSeamlessEdgeDiff(img *image.NRGBA) float64 {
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

func trbrgPeriodicFBM(u, v float64, px, py, octaves int, seed int64) float64 {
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
		total += amp * trbrgPeriodicNoise(u, v, curPX, curPY, seed+int64(i)*131)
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

func trbrgPeriodicNoise(u, v float64, px, py int, seed int64) float64 {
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

	ix0 := trbrgModInt(x0, px)
	iy0 := trbrgModInt(y0, py)
	ix1 := trbrgModInt(x0+1, px)
	iy1 := trbrgModInt(y0+1, py)

	n00 := trbrgHashFloat(ix0, iy0, seed)
	n10 := trbrgHashFloat(ix1, iy0, seed)
	n01 := trbrgHashFloat(ix0, iy1, seed)
	n11 := trbrgHashFloat(ix1, iy1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func trbrgHashFloat(x, y int, seed int64) float64 {
	h := uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xbf58476d1ce4e5b9 ^ uint64(seed)*0x94d049bb133111eb
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func trbrgModInt(a, m int) int {
	if m <= 0 {
		return 0
	}
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func trbrgLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func trbrgLerpRGB(a, b trbrgRGB, t float64) trbrgRGB {
	return trbrgRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func trbrgScaleRGB(c trbrgRGB, s float64) trbrgRGB {
	return trbrgRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func trbrgAddRGB(a, b trbrgRGB) trbrgRGB {
	return trbrgRGB{r: a.r + b.r, g: a.g + b.g, b: a.b + b.b}
}

func trbrgClampRGB(c trbrgRGB) trbrgRGB {
	return trbrgRGB{
		r: trbrgClamp01(c.r),
		g: trbrgClamp01(c.g),
		b: trbrgClamp01(c.b),
	}
}

func trbrgSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := trbrgClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func trbrgClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func trbrgToByte(v float64) uint8 {
	c := trbrgClamp01(v)
	return uint8(math.Round(c * 255.0))
}
