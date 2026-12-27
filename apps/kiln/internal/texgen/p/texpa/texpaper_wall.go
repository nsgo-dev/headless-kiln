package texpa

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
)

const (
	tpprwDefaultSize   = 512
	tpprwMinSize       = 16
	tpprwMaxSize       = 4096
	tpprwDefaultRepeat = 3
	tpprwMinRepeat     = 1
	tpprwMaxRepeat     = 32
	tpprwDefaultWear   = 0.35
	tpprwMinWear       = 0.0
	tpprwMaxWear       = 1.0
	tpprwDefaultSeed   = int64(42)
)

// The generator kiln gen tex paperwall ran before its wallpapers became patterns of gen tex wallpaper and its washi a mode of gen tex paper, where they draw what they drew, with the defaults and ranges it had.
var (
	// WallpaperPrints are its wallpapers, for gen tex wallpaper.
	WallpaperPrints = tpprwVariant("wallpaper", "pattern", "victorian", "peeling")
	tpprwWashi      = tpprwVariant("paper", "mode", "shoji-washi")
)

// tpprwVariant is styles as kiln gen tex kind has them, values of its flag pick.
func tpprwVariant(kind, pick string, styles ...string) clikit.Variant {
	return clikit.Variant{Values: styles, Command: &clikit.Command{Out: clikit.OutMaps, Define: func(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
		return tpprwDefine(a, fs, kind, pick, styles...)
	}}}
}

type tpprwOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tpprwReport struct {
	OutDir    string `json:"outDir"`
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
	// Style is Pattern or Mode in the generators that call it so.
	Style            string  `json:"style,omitempty"`
	Pattern          string  `json:"pattern,omitempty"`
	Mode             string  `json:"mode,omitempty"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	ContrastStdDev   float64 `json:"contrastStdDev"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	MeanHeight       float64 `json:"meanHeight"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tpprwResult struct {
	clikit.Result
	tpprwReport
}

type tpprwRGB struct {
	r, g, b float64
}

type tpprwMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tpprwReport
}

type tpprwWashiBuffers struct {
	fiberHeight []float64
	fiberMask   []float64
	fiberTone   []float64
	barkMask    []float64
}

func tpprwDefine(a *clikit.IO, fs *flag.FlagSet, kind, pick string, styles ...string) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", clikit.PBRMapsUsage)
	fs.StringVar(&styleStr, pick, styles[0], "wallpaper or paper `style` ("+strings.Join(styles, ", ")+")")
	size := clikit.SizeVar(fs, tpprwDefaultSize, tpprwMinSize, tpprwMaxSize)
	fs.IntVar(&repeat, "repeat", tpprwDefaultRepeat, fmt.Sprintf("pattern `repeat` count across tile (%d..%d)", tpprwMinRepeat, tpprwMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex base color override")
	fs.Float64Var(&wear, "wear", tpprwDefaultWear, fmt.Sprintf("aging, damp staining, peeling, or fiber-wear `intensity` (%g..%g)", tpprwMinWear, tpprwMaxWear))
	fs.Int64Var(&seed, "seed", tpprwDefaultSeed, "deterministic integer `seed` for grain, stains, tears, and fibers")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex %s takes no positional arguments, got %d", kind, len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex %s requires -o <folder or albedo.png>", kind)
		}

		style := strings.ToLower(strings.TrimSpace(styleStr))
		if !slices.Contains(styles, style) {
			return clikit.Usagef("-%s must be one of %s, got %q", pick, strings.Join(styles, ", "), styleStr)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tpprwCheckIntRange("repeat", repeat, tpprwMinRepeat, tpprwMaxRepeat); err != nil {
			return err
		}
		if err := tpprwCheckFloatRange("wear", wear, tpprwMinWear, tpprwMaxWear); err != nil {
			return err
		}
		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tpprwParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tpprwOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tpprwGenerateFiles(opts)
		if err != nil {
			return err
		}

		switch pick {
		case "pattern":
			report.Style, report.Pattern = "", style
		case "mode":
			report.Style, report.Mode = "", style
		}
		doc := tpprwResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "tex" + kind},
			tpprwReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, %s=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], pick, style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tpprwCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tpprwCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tpprwParseHexColor(s string) (tpprwRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tpprwRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tpprwRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tpprwRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tpprwGenerateFiles(opts tpprwOptions) (tpprwReport, error) {
	maps, err := tpprwSynthesize(opts)
	if err != nil {
		return tpprwReport{}, err
	}

	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return tpprwReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(opts.OutDir), err)
	}

	albedoPath := clikit.MapPath(opts.OutDir, "albedo")
	normalPath := clikit.MapPath(opts.OutDir, "normal")
	roughPath := clikit.MapPath(opts.OutDir, "roughness")
	aoPath := clikit.MapPath(opts.OutDir, "ao")
	heightPath := clikit.MapPath(opts.OutDir, "height")

	files := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.height},
	}
	for _, f := range files {
		if err := tpprwWritePNG(f.path, f.img); err != nil {
			return tpprwReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = clikit.MapDir(opts.OutDir)
	rep.Albedo = albedoPath
	rep.Normal = normalPath
	rep.Roughness = roughPath
	rep.AO = aoPath
	rep.Height = heightPath
	return rep, nil
}

func tpprwWritePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode png %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func tpprwSynthesize(opts tpprwOptions) (*tpprwMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintColor tpprwRGB
	if opts.Tint != "" {
		c, err := tpprwParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0x6A09E667F3BCC909

	var washiBuf *tpprwWashiBuffers
	if opts.Style == "shoji-washi" {
		washiBuf = tpprwBuildWashiFibers(w, h, opts.Repeat, opts.Wear, seedBase)
	}

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	var (
		sumLuma   float64
		sumLumaSq float64
		sumHeight float64
		sumRough  float64
	)

	repeat := opts.Repeat
	wear := opts.Wear

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			idx := y*w + x

			var col tpprwRGB
			var hVal, roughVal, aoBias float64

			switch opts.Style {
			case "victorian":
				col, hVal, roughVal, aoBias = tpprwEvalVictorian(u, v, repeat, wear, hasTint, tintColor, seedBase)
			case "peeling":
				col, hVal, roughVal, aoBias = tpprwEvalPeeling(u, v, repeat, wear, hasTint, tintColor, seedBase)
			case "shoji-washi":
				col, hVal, roughVal, aoBias = tpprwEvalWashi(u, v, idx, repeat, wear, hasTint, tintColor, washiBuf, seedBase)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			col.r = tpprwClamp(col.r, 0, 1)
			col.g = tpprwClamp(col.g, 0, 1)
			col.b = tpprwClamp(col.b, 0, 1)
			hVal = tpprwClamp(hVal, 0, 1)
			roughVal = tpprwClamp(roughVal, 0.04, 0.99)
			aoBias = tpprwClamp(aoBias, 0.15, 1.0)

			heightBuf[idx] = hVal
			roughBuf[idx] = roughVal
			aoBiasBuf[idx] = aoBias

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tpprwByte(col.r),
				G: tpprwByte(col.g),
				B: tpprwByte(col.b),
				A: 255,
			})

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hVal
			sumRough += roughVal
		}
	}

	normalStrength := 3.2
	if opts.Style == "peeling" {
		normalStrength = 5.5
	} else if opts.Style == "shoji-washi" {
		normalStrength = 2.4
	}

	normalImg := tpprwHeightToNormal(heightBuf, w, h, normalStrength)
	aoImg, meanAO := tpprwBuildAO(heightBuf, aoBiasBuf, w, h, opts.Style)
	roughImg := tpprwGrayImage(roughBuf, w, h)
	heightImg := tpprwGrayImage(heightBuf, w, h)

	n := float64(total)
	meanLuma := sumLuma / n
	variance := math.Max(0, sumLumaSq/n-meanLuma*meanLuma)
	seamDiff := tpprwSeamlessEdgeDiff(albedoImg)

	rep := tpprwReport{
		Style:            opts.Style,
		Resolution:       [2]int{w, h},
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    meanLuma,
		ContrastStdDev:   math.Sqrt(variance),
		MeanRoughness:    sumRough / n,
		MeanAO:           meanAO,
		MeanHeight:       sumHeight / n,
		SeamlessEdgeDiff: seamDiff,
	}
	if w == h {
		rep.Size = w
	}

	return &tpprwMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    rep,
	}, nil
}

// tpprwEvalVictorian synthesizes classic sage-and-gold embossed vertical Regency stripe wallpaper
// with repeating fleur-de-lis medallions and satin metallic-gold sheen against a matte paper ground.
func tpprwEvalVictorian(u, v float64, repeat int, wear float64, hasTint bool, tint tpprwRGB, seed uint64) (tpprwRGB, float64, float64, float64) {
	repF := float64(repeat)
	uRep := u * repF
	vRep := v * repF
	colIdx := int(math.Floor(uRep)) % repeat
	cu := uRep - math.Floor(uRep) // [0, 1) within one vertical stripe repeat

	// Subtle paper pulp grain and macro mottling.
	paperGrain := tpprwTileFBM(u, v, repeat*16, repeat*16, 3, seed^0x1101)
	fineGrain := tpprwTileFBM(u, v, repeat*40, repeat*40, 2, seed^0x1102)
	ageMottle := tpprwTileFBM(u, v, 3, 3, 4, seed^0x1103)

	// Regency vertical stripe structure within cu in [0, 1):
	// Broad matte sage band centered at cu=0.5 (width ~0.58)
	// Flanking satin-embossed pale sage bands near cu=0.0/1.0 (width ~0.34)
	// Thin embossed gold pinstripe borders separating the bands.
	distCenter := math.Abs(cu - 0.5)
	satinBand := tpprwSmoothstep(0.28, 0.305, distCenter)
	goldLineOuter := tpprwBandPulse(distCenter, 0.285, 0.014)
	goldLineInner := tpprwBandPulse(distCenter, 0.345, 0.008)
	goldTrim := math.Max(goldLineOuter, goldLineInner*0.85)

	// Fine vertical silk-reed fluting on the satin band.
	fluting := 0.5 + 0.5*math.Sin(2*math.Pi*uRep*18.0)
	satinEmbossed := satinBand * (0.65 + 0.35*fluting)

	// Vertical wallpaper seam crease at cu near 0/1.
	seamDist := math.Min(cu, 1.0-cu)
	seamCrease := 1.0 - tpprwSmoothstep(0.0, 0.012, seamDist)

	// Diamond-staggered fleur-de-lis medallion centered in the broad sage band (cu=0.5).
	vStagger := vRep
	if colIdx%2 == 1 {
		vStagger += 0.5
	}
	cv := vStagger - math.Floor(vStagger) // [0, 1)
	// Map medallion local coords to [-1, 1] x [-1, 1] inside the broad band.
	mx := (cu - 0.5) / 0.23
	my := (cv - 0.5) / 0.36
	fleurMask, fleurBevel := tpprwFleurDeLis(mx, my)

	// Delicate diamond scroll accent around the medallion.
	diamondR := math.Abs(mx)*0.82 + math.Abs(my)*0.95
	diamondLine := tpprwBandPulse(diamondR, 0.96, 0.045) * (1.0 - satinBand)
	smallDot := 1.0 - tpprwSmoothstep(0.08, 0.14, math.Hypot(mx, math.Abs(my)-1.02))

	goldMotif := tpprwClamp(math.Max(fleurMask, math.Max(goldTrim, math.Max(diamondLine*0.75, smallDot*0.85))), 0, 1)

	// Palette: sage matte ground, pale satin sage stripe, burnished Victorian gold motif.
	sageMatte := tpprwRGB{0.34, 0.43, 0.36}
	sageSatin := tpprwRGB{0.46, 0.54, 0.47}
	goldCol := tpprwRGB{0.79, 0.65, 0.34}
	goldHi := tpprwRGB{0.89, 0.77, 0.46}

	if hasTint {
		sageMatte = tpprwLerpRGB(sageMatte, tint, 0.78)
		sageSatin = tpprwRGB{
			r: tpprwClamp(sageMatte.r*1.18+0.06, 0, 1),
			g: tpprwClamp(sageMatte.g*1.18+0.06, 0, 1),
			b: tpprwClamp(sageMatte.b*1.18+0.06, 0, 1),
		}
	}

	// Base paper color blending matte sage and satin stripe.
	col := tpprwLerpRGB(sageMatte, sageSatin, satinBand)
	// Subtle paper tooth and silk fluting luminance variation.
	tooth := (paperGrain-0.5)*0.055 + (fineGrain-0.5)*0.03 + satinBand*(fluting-0.5)*0.035
	col.r += tooth
	col.g += tooth
	col.b += tooth

	// Burnished gold embossing with subtle bevel highlight.
	goldShaded := tpprwLerpRGB(goldCol, goldHi, tpprwClamp(fleurBevel*0.75+(paperGrain-0.5)*0.25, 0, 1))
	col = tpprwLerpRGB(col, goldShaded, goldMotif)

	// Subtle age patina, yellowing, foxing, and crest rubbing controlled by wear.
	if wear > 0 {
		patina := wear * (0.28 + 0.52*ageMottle)
		agedTint := tpprwRGB{col.r*0.92 + 0.08, col.g*0.87 + 0.05, col.b * 0.74}
		col = tpprwLerpRGB(col, agedTint, tpprwClamp(patina*0.55, 0, 0.65))

		// Slight rub on high embossed gold ridges revealing pale paper sizing.
		rubNoise := tpprwTileFBM(u, v, repeat*8, repeat*8, 3, seed^0x1104)
		rubMask := goldMotif * wear * tpprwSmoothstep(0.56, 0.82, rubNoise)
		col = tpprwLerpRGB(col, tpprwRGB{0.76, 0.72, 0.60}, rubMask*0.55)

		// Tiny antique foxing spots.
		foxNoise := tpprwTileFBM(u, v, repeat*12, repeat*12, 3, seed^0x1105)
		foxSpot := tpprwSmoothstep(0.76-0.14*wear, 0.88-0.10*wear, foxNoise) * wear
		col = tpprwLerpRGB(col, tpprwRGB{0.44, 0.34, 0.22}, foxSpot*0.42)
	}

	// Subtle darkening along vertical strip seam.
	col = tpprwLerpRGB(col, tpprwRGB{col.r * 0.68, col.g * 0.68, col.b * 0.65}, seamCrease*0.65)

	// Heightfield: matte ground + satin stripe relief + raised embossed fleur-de-lis & gold trim.
	hVal := 0.44 + (paperGrain-0.5)*0.045 + (fineGrain-0.5)*0.025
	hVal += satinEmbossed * 0.075
	hVal += fleurMask * (0.22 + 0.08*fleurBevel)
	hVal += goldTrim * 0.12
	hVal += diamondLine * 0.07
	hVal += smallDot * 0.11
	hVal -= seamCrease * 0.09

	// Roughness: matte paper ground (0.82), satin stripe (0.56), metallic-gold embossed motif (0.31).
	roughVal := 0.82 + (paperGrain-0.5)*0.08
	roughVal = tpprwLerp(roughVal, 0.56+(fluting-0.5)*0.06, satinBand)
	roughVal = tpprwLerp(roughVal, 0.31+(fineGrain-0.5)*0.06, goldMotif)
	roughVal += wear * (0.08 + 0.08*ageMottle)

	// AO bias: soft cavity darkening along embossing perimeter and vertical strip seam.
	edgeCrevice := tpprwSmoothstep(0.05, 0.45, goldMotif) * (1.0 - tpprwSmoothstep(0.55, 0.95, goldMotif))
	aoBias := 0.97 - edgeCrevice*0.16 - seamCrease*0.24 - wear*ageMottle*0.05

	return col, hVal, roughVal, aoBias
}

// tpprwFleurDeLis evaluates a stylized symmetrical Victorian fleur-de-lis medallion in local coords mx, my in [-1, 1].
// Returns (mask, bevelHeight) both in [0, 1].
func tpprwFleurDeLis(mx, my float64) (float64, float64) {
	ax := math.Abs(mx)

	// 1. Central upright spear petal (y from -0.25 to +0.84).
	cMask := 0.0
	if my > -0.32 && my < 0.88 {
		t := (my + 0.28) / 1.12 // 0 at base, 1 at tip
		// Bulges at lower-mid, tapers gracefully to sharp finial tip.
		halfW := 0.24 * math.Sin(math.Pi*math.Pow(tpprwClamp(t, 0, 1), 0.72)) * (1.0 - 0.35*t)
		if halfW > 0.001 {
			d := ax / halfW
			cMask = 1.0 - tpprwSmoothstep(0.75, 1.08, d)
		}
	}

	// 2. Symmetrical outward-curling side petals.
	// Arc sweeping outward from (0.10, -0.18) up to (0.58, 0.36) and curling down to (0.68, -0.02).
	sideMask := 0.0
	if ax > 0.04 && ax < 0.85 && my > -0.30 && my < 0.62 {
		// Parametric curve approximation using polar coords around curl center (0.44, 0.06).
		dx := ax - 0.44
		dy := my - 0.06
		r := math.Hypot(dx, dy)
		ang := math.Atan2(dy, dx) // [-pi, pi]
		// Main sweeping upper arch of side petal.
		targetR := 0.28 + 0.06*math.Sin(ang*1.5)
		width := 0.115 * tpprwSmoothstep(-0.6, 0.5, ang) * (1.0 - tpprwSmoothstep(2.35, 3.05, ang))
		if width > 0.005 {
			d := math.Abs(r-targetR) / width
			sideMask = 1.0 - tpprwSmoothstep(0.65, 1.1, d)
		}
		// Curled finial droplet at outer tip of side petal.
		tipD := math.Hypot(ax-0.67, my+0.02)
		tipMask := 1.0 - tpprwSmoothstep(0.05, 0.12, tipD)
		if tipMask > sideMask {
			sideMask = tipMask
		}
	}

	// 3. Horizontal cinch / tie-band across the waist (my around -0.22).
	bandMask := (1.0 - tpprwSmoothstep(0.045, 0.085, math.Abs(my+0.22))) *
		(1.0 - tpprwSmoothstep(0.32, 0.42, ax))

	// 4. Lower flared root base below tie-band (my from -0.72 to -0.22).
	baseMask := 0.0
	if my < -0.18 && my > -0.76 {
		tb := (-0.22 - my) / 0.52 // 0 at tie-band, 1 at bottom tip
		centerRootW := 0.17 * math.Sin(math.Pi*tpprwClamp(tb, 0, 1))
		if centerRootW > 0.002 {
			baseMask = 1.0 - tpprwSmoothstep(0.7, 1.1, ax/centerRootW)
		}
		// Two small outward lower spurs.
		spurX := 0.18 + 0.22*tb
		spurD := math.Abs(ax-spurX) / (0.075 * (1.0 - 0.45*tb))
		spurMask := (1.0 - tpprwSmoothstep(0.65, 1.1, spurD)) * tpprwSmoothstep(0.0, 0.2, tb) * (1.0 - tpprwSmoothstep(0.65, 0.98, tb))
		if spurMask > baseMask {
			baseMask = spurMask
		}
	}

	mask := math.Max(math.Max(cMask, sideMask), math.Max(bandMask, baseMask))
	// Soft pillow bevel from mask intensity.
	bevel := tpprwSmoothstep(0.15, 0.92, mask)
	return tpprwClamp(mask, 0, 1), bevel
}

// tpprwEvalPeeling synthesizes yellowed Victorian manor floral wallpaper with damp brownish water stains,
// vertical strip seams, and ragged torn/curling peeling sections revealing raw grey plaster underneath.
func tpprwEvalPeeling(u, v float64, repeat int, wear float64, hasTint bool, tint tpprwRGB, seed uint64) (tpprwRGB, float64, float64, float64) {
	repF := float64(repeat)
	uRep := u * repF
	vRep := v * repF
	colIdx := int(math.Floor(uRep)) % repeat
	cu := uRep - math.Floor(uRep)

	// Periodic multi-scale noise fields.
	macroWarpX := tpprwTileFBM(u, v, 3, 3, 3, seed^0x2101) - 0.5
	macroWarpY := tpprwTileFBM(u, v, 3, 3, 3, seed^0x2102) - 0.5
	uW := tpprwWrap01(u + macroWarpX*0.08)
	vW := tpprwWrap01(v + macroWarpY*0.08)

	paperGrain := tpprwTileFBM(u, v, repeat*14, repeat*14, 3, seed^0x2103)
	gritNoise := tpprwTileFBM(u, v, repeat*28, repeat*28, 4, seed^0x2104)
	stainField := tpprwTileFBM(uW, vW, 2, 2, 4, seed^0x2105)
	tearMacro := tpprwTileFBM(uW, vW, 2, 2, 4, seed^0x2106)
	tearRagged := tpprwTileFBM(u, v, 10, 10, 4, seed^0x2107)

	// Vertical strip seam at cu near 0 / 1.
	seamDist := math.Min(cu, 1.0-cu)
	seamGap := 1.0 - tpprwSmoothstep(0.0, 0.011, seamDist)
	seamLift := 1.0 - tpprwSmoothstep(0.0, 0.055, seamDist)

	// Peeling field: strongly biased near vertical seams and organic damp patches.
	// Higher wear expands torn plaster areas; even moderate wear shows dramatic peeling.
	tearScore := tearMacro*0.66 + tearRagged*0.26 + seamLift*0.24 - 0.08
	// Threshold moves down as wear rises: wear=0 -> almost intact (only tiny seam fray), wear=0.35 -> ~25% peeled, wear=1.0 -> ~65% peeled.
	tearThresh := 0.84 - wear*0.50
	peelDelta := tearScore - tearThresh

	// Three distinct physical zones across the tear edge:
	// 1. plasterMask: completely exposed raw grey lime plaster (peelDelta > 0.025)
	// 2. backingRim: ragged pale torn paper pulp edge (peelDelta in [-0.012, 0.025])
	// 3. curlLip: curling wallpaper lifting upward away from wall (peelDelta in [-0.11, -0.005])
	plasterMask := tpprwSmoothstep(0.012, 0.032, peelDelta)
	backingRim := tpprwSmoothstep(-0.018, 0.002, peelDelta) * (1.0 - plasterMask)
	curlLip := tpprwSmoothstep(-0.115, -0.028, peelDelta) * (1.0 - tpprwSmoothstep(-0.020, 0.008, peelDelta))
	// Cast shadow on the plaster just inside the curling overhang.
	overhangShadow := tpprwSmoothstep(0.005, 0.025, peelDelta) * (1.0 - tpprwSmoothstep(0.035, 0.105, peelDelta))

	// --- Layer A: Yellowed Victorian manor floral wallpaper ---
	vStagger := vRep
	if colIdx%2 == 1 {
		vStagger += 0.5
	}
	cv := vStagger - math.Floor(vStagger)

	// Vintage yellowed ochre-parchment paper ground.
	paperBase := tpprwRGB{0.77, 0.71, 0.54}
	if hasTint {
		paperBase = tpprwLerpRGB(paperBase, tint, 0.72)
	}
	// Subtle faded vertical stripe underlay.
	stripeUnder := 0.5 + 0.5*math.Cos(2*math.Pi*cu*2.0)
	paperCol := tpprwLerpRGB(paperBase, tpprwRGB{paperBase.r * 0.90, paperBase.g * 0.89, paperBase.b * 0.83}, stripeUnder*0.35)

	// Trailing vertical vine and 5-petal Victorian rose medallion.
	vineWave := 0.5 + 0.09*math.Sin(2*math.Pi*vRep)
	vineMask := 1.0 - tpprwSmoothstep(0.014, 0.028, math.Abs(cu-vineWave))

	// Rose flower cluster centered at (0.5, 0.5).
	fx := (cu - 0.5) / 0.30
	fy := (cv - 0.5) / 0.30
	fr := math.Hypot(fx, fy)
	fa := math.Atan2(fy, fx)
	petalRadius := 0.58 + 0.24*math.Cos(5.0*fa)
	flowerMask := (1.0 - tpprwSmoothstep(petalRadius-0.12, petalRadius+0.06, fr)) * tpprwSmoothstep(0.14, 0.24, fr)
	flowerCore := 1.0 - tpprwSmoothstep(0.14, 0.22, fr)

	// Symmetrical botanical leaves flanking the vine.
	leaf1D := math.Hypot((cu-0.31)*4.8, (cv-0.25)*3.4+(cu-0.31)*1.4)
	leaf2D := math.Hypot((cu-0.69)*4.8, (cv-0.75)*3.4-(cu-0.69)*1.4)
	leafMask := math.Max(1.0-tpprwSmoothstep(0.45, 0.72, leaf1D), 1.0-tpprwSmoothstep(0.45, 0.72, leaf2D))

	roseInk := tpprwRGB{0.50, 0.27, 0.24}
	goldCore := tpprwRGB{0.64, 0.50, 0.26}
	leafInk := tpprwRGB{0.34, 0.39, 0.28}

	// Age-faded floral ink transfer.
	inkFade := 0.78 - 0.22*wear
	paperCol = tpprwLerpRGB(paperCol, leafInk, tpprwClamp(math.Max(vineMask*0.75, leafMask)*inkFade, 0, 1))
	paperCol = tpprwLerpRGB(paperCol, roseInk, flowerMask*inkFade)
	paperCol = tpprwLerpRGB(paperCol, goldCore, flowerCore*inkFade)

	// Damp brownish water stains with darker mineral tide-mark rings.
	stainLevel := stainField + seamLift*0.18 + (1.0-plasterMask)*curlLip*0.15
	stainThreshold := 0.64 - 0.24*wear
	dampMask := tpprwSmoothstep(stainThreshold, stainThreshold+0.20, stainLevel)
	tideRing := tpprwBandPulse(stainLevel, stainThreshold+0.04, 0.032) * (0.4 + 0.6*wear)
	stainCol := tpprwRGB{0.39, 0.28, 0.17}
	tideCol := tpprwRGB{0.27, 0.19, 0.11}

	paperCol = tpprwLerpRGB(paperCol, stainCol, dampMask*(0.38+0.32*wear))
	paperCol = tpprwLerpRGB(paperCol, tideCol, tideRing*0.55)
	// Paper tooth and subtle seam grime.
	tooth := (paperGrain - 0.5) * 0.06
	paperCol.r += tooth
	paperCol.g += tooth
	paperCol.b += tooth
	paperCol = tpprwLerpRGB(paperCol, tpprwRGB{0.24, 0.19, 0.13}, seamGap*0.75)

	// Pale torn fibrous paper backing rim.
	backingCol := tpprwRGB{0.78 + (gritNoise-0.5)*0.08, 0.75 + (gritNoise-0.5)*0.08, 0.67 + (gritNoise-0.5)*0.07}

	// --- Layer B: Raw grey lime plaster underneath ---
	plasterTrowel := tpprwTileFBM(u, v, 6, 6, 4, seed^0x2108)
	_, plasterCrackEdge := tpprwTileVoronoi(u, v, 5, 5, seed^0x2109)
	crackMask := tpprwSmoothstep(0.74, 0.94, plasterCrackEdge)
	plasterBase := 0.44 + (plasterTrowel-0.5)*0.14 + (gritNoise-0.5)*0.11 - crackMask*0.18
	plasterCol := tpprwRGB{
		r: plasterBase * 1.01,
		g: plasterBase * 1.00,
		b: plasterBase * 0.97,
	}
	// Damp darkening on plaster too.
	plasterCol = tpprwLerpRGB(plasterCol, tpprwRGB{0.31, 0.28, 0.24}, dampMask*0.35)
	// Contact shadow cast onto plaster under the curling wallpaper lip.
	plasterCol = tpprwLerpRGB(plasterCol, tpprwRGB{plasterCol.r * 0.55, plasterCol.g * 0.55, plasterCol.b * 0.55}, overhangShadow*0.80)

	// Composite final albedo.
	col := tpprwLerpRGB(paperCol, backingCol, backingRim*0.90)
	col = tpprwLerpRGB(col, plasterCol, plasterMask)

	// Heightfield: recessed gritty plaster, mid-level bubbled wallpaper, high curling lip.
	plasterH := 0.22 + (plasterTrowel-0.5)*0.08 + (gritNoise-0.5)*0.07 - crackMask*0.10
	bubbleH := tpprwTileFBM(u, v, 5, 5, 3, seed^0x210A) * 0.06 * (0.3 + 0.7*wear)
	paperH := 0.54 + bubbleH + (paperGrain-0.5)*0.03 + flowerMask*0.025 - seamGap*0.12 + curlLip*0.28
	backingH := 0.41 + (gritNoise-0.5)*0.05

	hVal := tpprwLerp(paperH, backingH, backingRim)
	hVal = tpprwLerp(hVal, plasterH, plasterMask)

	// Roughness: rough raw plaster (~0.92), matte aged paper (~0.80), damper stains slightly lower (~0.64), fibrous tear edge (~0.91).
	paperRough := 0.80 + (paperGrain-0.5)*0.07 - dampMask*0.15 + curlLip*0.05
	plasterRough := 0.91 + (gritNoise-0.5)*0.06 - dampMask*0.08
	roughVal := tpprwLerp(paperRough, 0.91, backingRim)
	roughVal = tpprwLerp(roughVal, plasterRough, plasterMask)

	// AO bias: deep occlusion under curling paper lips, inside seams, and in plaster cracks.
	aoBias := 0.94 - seamGap*0.32 - overhangShadow*0.46 - plasterMask*crackMask*0.28 - backingRim*0.12

	return col, hVal, roughVal, aoBias
}

// tpprwBuildWashiFibers pre-splats deterministically curved organic mulberry (kozo) plant fibers
// and tiny natural bark flecks onto seamless periodic buffers.
func tpprwBuildWashiFibers(w, h, repeat int, wear float64, seed uint64) *tpprwWashiBuffers {
	total := w * h
	buf := &tpprwWashiBuffers{
		fiberHeight: make([]float64, total),
		fiberMask:   make([]float64, total),
		fiberTone:   make([]float64, total),
		barkMask:    make([]float64, total),
	}

	rng := seed ^ 0x3A9C5D7B1F2E4D6C
	nextRand := func() float64 {
		rng = tpprwSplitMix64(rng)
		return float64(rng>>11) * (1.0 / (1 << 53))
	}

	// Scale fiber count with repeat so higher repeat yields denser fibrous paper.
	numFibers := 50 + repeat*28
	if numFibers > 420 {
		numFibers = 420
	}

	// Fibers live in UV space, so positions scale per axis; thickness and flecks stay round in pixels, sized from the shorter side, and the stroke is sampled densely enough for the longer side.
	wF, hF := float64(w), float64(h)
	minF, maxF := float64(min(w, h)), float64(max(w, h))
	for i := 0; i < numFibers; i++ {
		// Quadratic Bezier control points in normalized [0, 1) UV space (wrapped toroidally when splatted).
		x0 := nextRand()
		y0 := nextRand()
		ang := nextRand() * 2.0 * math.Pi
		length := (0.06 + nextRand()*0.18) / math.Sqrt(float64(repeat)/3.0+0.35)
		bend := (nextRand() - 0.5) * length * 1.15

		dx := math.Cos(ang) * length
		dy := math.Sin(ang) * length
		nx := -math.Sin(ang) * bend
		ny := math.Cos(ang) * bend

		x2 := x0 + dx
		y2 := y0 + dy
		x1 := x0 + dx*0.5 + nx
		y1 := y0 + dy*0.5 + ny

		// Fiber thickness in pixels, depth (proud vs buried in pulp), and tone (pale silk vs warm straw/bark).
		radiusPx := math.Max(0.75, (0.0016+nextRand()*0.0026)*minF)
		proud := 0.35 + nextRand()*0.65
		tone := nextRand() // 0 = darker straw/bark, 1 = bright silky mulberry

		steps := int(math.Ceil(length * maxF * 2.2))
		if steps < 12 {
			steps = 12
		}
		if steps > 240 {
			steps = 240
		}

		rCeil := int(math.Ceil(radiusPx * 1.6))
		invR2 := 1.0 / (radiusPx * radiusPx)

		for s := 0; s <= steps; s++ {
			t := float64(s) / float64(steps)
			omt := 1.0 - t
			px := omt*omt*x0 + 2*omt*t*x1 + t*t*x2
			py := omt*omt*y0 + 2*omt*t*y1 + t*t*y2

			// Taper softly at fiber tips.
			taper := tpprwSmoothstep(0.0, 0.14, t) * (1.0 - tpprwSmoothstep(0.86, 1.0, t))
			cx := px * wF
			cy := py * hF
			ix0 := int(math.Floor(cx))
			iy0 := int(math.Floor(cy))

			for oy := -rCeil; oy <= rCeil; oy++ {
				wy := ((iy0+oy)%h + h) % h
				fy := float64(iy0+oy) + 0.5 - cy
				for ox := -rCeil; ox <= rCeil; ox++ {
					wx := ((ix0+ox)%w + w) % w
					fx := float64(ix0+ox) + 0.5 - cx
					d2 := (fx*fx + fy*fy) * invR2
					if d2 >= 2.25 {
						continue
					}
					wt := math.Exp(-d2*1.85) * taper
					idx := wy*w + wx
					hContrib := wt * proud
					if hContrib > buf.fiberHeight[idx] {
						buf.fiberHeight[idx] = hContrib
						buf.fiberTone[idx] = tone
					}
					if wt > buf.fiberMask[idx] {
						buf.fiberMask[idx] = wt
					}
				}
			}
		}
	}

	// Tiny organic kozo inner-bark flecks (authentic to handmade washi).
	numFlecks := 18 + repeat*10 + int(wear*25)
	for i := 0; i < numFlecks; i++ {
		fx := nextRand() * wF
		fy := nextRand() * hF
		rx := math.Max(0.8, (0.002+nextRand()*0.004)*minF)
		ry := math.Max(0.6, rx*(0.35+nextRand()*0.65))
		ang := nextRand() * math.Pi
		ca, sa := math.Cos(ang), math.Sin(ang)
		rMax := int(math.Ceil(math.Max(rx, ry) * 1.4))
		ix0 := int(math.Floor(fx))
		iy0 := int(math.Floor(fy))
		for oy := -rMax; oy <= rMax; oy++ {
			wy := ((iy0+oy)%h + h) % h
			dy := float64(iy0+oy) + 0.5 - fy
			for ox := -rMax; ox <= rMax; ox++ {
				wx := ((ix0+ox)%w + w) % w
				dx := float64(ix0+ox) + 0.5 - fx
				lx := (dx*ca + dy*sa) / rx
				ly := (-dx*sa + dy*ca) / ry
				d2 := lx*lx + ly*ly
				if d2 >= 1.5 {
					continue
				}
				wt := math.Exp(-d2 * 2.2)
				idx := wy*w + wx
				if wt > buf.barkMask[idx] {
					buf.barkMask[idx] = wt
				}
			}
		}
	}

	return buf
}

// tpprwEvalWashi synthesizes handmade cream Japanese mulberry paper (washi) embedded with
// organic curved plant fibers, soft mottled pulp thickness variation, and warm matte fibrous roughness.
func tpprwEvalWashi(u, v float64, idx, repeat int, wear float64, hasTint bool, tint tpprwRGB, buf *tpprwWashiBuffers, seed uint64) (tpprwRGB, float64, float64, float64) {
	// Soft cloudy pulp thickness variation (sugeta hand-screened mottling).
	pulpCloud := tpprwTileFBM(u, v, repeat+1, repeat+1, 4, seed^0x3101)
	pulpMid := tpprwTileFBM(u, v, repeat*5, repeat*5, 3, seed^0x3102)
	pulpFine := tpprwTileFBM(u, v, repeat*20, repeat*20, 2, seed^0x3103)

	// Very subtle horizontal bamboo screen (su) laid lines.
	laidLine := 0.5 + 0.5*math.Sin(2*math.Pi*v*float64(repeat)*22.0+(pulpMid-0.5)*0.9)

	// Base warm cream handmade washi palette.
	thinPaper := tpprwRGB{0.96, 0.93, 0.85}  // slightly brighter/warmer translucent thin spots
	thickPaper := tpprwRGB{0.89, 0.84, 0.74} // denser creamy mulberry pulp clouds
	if hasTint {
		thickPaper = tpprwLerpRGB(thickPaper, tint, 0.65)
		thinPaper = tpprwRGB{
			r: tpprwClamp(thickPaper.r*1.08+0.05, 0, 1),
			g: tpprwClamp(thickPaper.g*1.08+0.05, 0, 1),
			b: tpprwClamp(thickPaper.b*1.08+0.05, 0, 1),
		}
	}

	mottle := tpprwClamp(pulpCloud*0.72+pulpMid*0.28, 0, 1)
	col := tpprwLerpRGB(thinPaper, thickPaper, mottle)
	micro := (pulpFine-0.5)*0.032 + (laidLine-0.5)*0.014
	col.r += micro
	col.g += micro
	col.b += micro * 0.9

	// Embedded organic curved plant fibers.
	fMask := buf.fiberMask[idx]
	fHeight := buf.fiberHeight[idx]
	fTone := buf.fiberTone[idx]
	bMask := buf.barkMask[idx]

	strawCol := tpprwRGB{0.76, 0.67, 0.51}
	silkCol := tpprwRGB{0.97, 0.95, 0.89}
	fiberCol := tpprwLerpRGB(strawCol, silkCol, fTone)
	if hasTint {
		fiberCol = tpprwLerpRGB(fiberCol, tint, 0.25)
	}
	col = tpprwLerpRGB(col, fiberCol, tpprwClamp(fMask*0.78, 0, 0.88))

	// Tiny dark natural kozo bark flecks.
	barkCol := tpprwRGB{0.46, 0.37, 0.25}
	col = tpprwLerpRGB(col, barkCol, tpprwClamp(bMask*0.72, 0, 0.80))

	// Gentle age yellowing / tea-stain mottling and crease lines when wear > 0.
	crease := 0.0
	if wear > 0 {
		ageField := tpprwTileFBM(u, v, 2, 2, 3, seed^0x3104)
		teaTint := tpprwRGB{col.r * 0.90, col.g * 0.83, col.b * 0.69}
		col = tpprwLerpRGB(col, teaTint, wear*(0.22+0.48*ageField))

		_, vEdge := tpprwTileVoronoi(u, v, repeat+2, repeat+2, seed^0x3105)
		crease = tpprwSmoothstep(0.84, 0.97, vEdge) * wear
		col = tpprwLerpRGB(col, tpprwRGB{col.r * 0.86, col.g * 0.84, col.b * 0.80}, crease*0.45)
	}

	// Heightfield: mottled pulp thickness + subtle laid lines + proud plant fibers + bark flecks.
	hVal := 0.42 + mottle*0.16 + (pulpFine-0.5)*0.04 + (laidLine-0.5)*0.025 + fHeight*0.24 + bMask*0.10 - crease*0.08

	// Roughness: warm matte fibrous washi (0.80..0.94).
	roughVal := 0.81 + (pulpMid-0.5)*0.06 + fMask*0.09 + bMask*0.07 + wear*0.05

	// AO bias: airy handmade paper with delicate fiber edge micro-occlusion.
	fiberEdge := tpprwSmoothstep(0.08, 0.45, fMask) * (1.0 - tpprwSmoothstep(0.55, 0.95, fMask))
	aoBias := 0.97 - fiberEdge*0.10 - bMask*0.12 - crease*0.14

	return col, hVal, roughVal, aoBias
}

// tpprwHeightToNormal derives a seamlessly tileable OpenGL tangent-space normal map from a height buffer.
func tpprwHeightToNormal(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			// Sobel-weighted periodic gradient for smooth, artifact-free normals.
			tl := heightBuf[ym*w+xm]
			tc := heightBuf[ym*w+x]
			tr := heightBuf[ym*w+xp]
			ml := heightBuf[y*w+xm]
			mr := heightBuf[y*w+xp]
			bl := heightBuf[yp*w+xm]
			bc := heightBuf[yp*w+x]
			br := heightBuf[yp*w+xp]

			dx := ((tr + 2*mr + br) - (tl + 2*ml + bl)) * 0.25 * strength
			dy := ((bl + 2*bc + br) - (tl + 2*tc + tr)) * 0.25 * strength

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			img.SetNRGBA(x, y, color.NRGBA{
				R: tpprwByte(nx*0.5 + 0.5),
				G: tpprwByte(ny*0.5 + 0.5),
				B: tpprwByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

// tpprwBuildAO computes a seamless grayscale ambient occlusion map combining multi-radius height cavity
// with style-specific crevice bias.
func tpprwBuildAO(heightBuf, aoBiasBuf []float64, w, h int, style string) (*image.NRGBA, float64) {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	cavityGain := 1.45
	if style == "peeling" {
		cavityGain = 2.15
	} else if style == "shoji-washi" {
		cavityGain = 0.95
	}

	r1 := 1
	r2 := min(w, h) / 64
	if r2 < 2 {
		r2 = 2
	}
	if r2 > 6 {
		r2 = 6
	}

	var sumAO float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			h0 := heightBuf[idx]

			var occ float64
			for _, rad := range [2]int{r1, r2} {
				xm := (x - rad + w) % w
				xp := (x + rad) % w
				ym := (y - rad + h) % h
				yp := (y + rad) % h

				avg := (heightBuf[y*w+xm] + heightBuf[y*w+xp] +
					heightBuf[ym*w+x] + heightBuf[yp*w+x] +
					heightBuf[ym*w+xm] + heightBuf[ym*w+xp] +
					heightBuf[yp*w+xm] + heightBuf[yp*w+xp]) * 0.125
				if diff := avg - h0; diff > 0 {
					occ += diff
				}
			}

			ao := aoBiasBuf[idx] * (1.0 - tpprwClamp(occ*cavityGain, 0, 0.65))
			ao = tpprwClamp(ao, 0.15, 1.0)
			sumAO += ao

			b := tpprwByte(ao)
			img.SetNRGBA(x, y, color.NRGBA{R: b, G: b, B: b, A: 255})
		}
	}
	return img, sumAO / float64(w*h)
}

func tpprwGrayImage(buf []float64, w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			b := tpprwByte(buf[y*w+x])
			img.SetNRGBA(x, y, color.NRGBA{R: b, G: b, B: b, A: 255})
		}
	}
	return img
}

// tpprwSeamlessEdgeDiff measures mean normalized RGB difference across left/right and top/bottom borders.
func tpprwSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += (math.Abs(float64(c0.R)-float64(c1.R)) +
			math.Abs(float64(c0.G)-float64(c1.G)) +
			math.Abs(float64(c0.B)-float64(c1.B))) / (3.0 * 255.0)
	}
	return sum / float64(w+h)
}

// --- Periodic seamless noise & math helpers ---

func tpprwTileFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	curX, curY := px, py
	for o := 0; o < octaves; o++ {
		sum += amp * tpprwTileValueNoise(u, v, curX, curY, seed+uint64(o)*0x9E3779B97F4A7C15)
		ampSum += amp
		amp *= 0.5
		curX *= 2
		curY *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tpprwTileValueNoise(u, v float64, px, py int, seed uint64) float64 {
	fx := u * float64(px)
	fy := v * float64(py)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	ix0 := ((x0 % px) + px) % px
	ix1 := (ix0 + 1) % px
	iy0 := ((y0 % py) + py) % py
	iy1 := (iy0 + 1) % py

	n00 := tpprwHashFloat(ix0, iy0, seed)
	n10 := tpprwHashFloat(ix1, iy0, seed)
	n01 := tpprwHashFloat(ix0, iy1, seed)
	n11 := tpprwHashFloat(ix1, iy1, seed)

	nx0 := n00 + sx*(n10-n00)
	nx1 := n01 + sx*(n11-n01)
	return nx0 + sy*(nx1-nx0)
}

// tpprwTileVoronoi returns (cellID in [0,1], edgeProximity in [0,1]) on a seamless toroidal grid.
func tpprwTileVoronoi(u, v float64, px, py int, seed uint64) (float64, float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	fx := u * float64(px)
	fy := v * float64(py)
	cx := int(math.Floor(fx))
	cy := int(math.Floor(fy))

	d1 := 1e9
	d2 := 1e9
	bestID := 0.5

	for oy := -1; oy <= 1; oy++ {
		ny := ((cy+oy)%py + py) % py
		for ox := -1; ox <= 1; ox++ {
			nx := ((cx+ox)%px + px) % px
			jx := tpprwHashFloat(nx, ny, seed^0xA5A5A5A5)
			jy := tpprwHashFloat(nx, ny, seed^0x5A5A5A5A)
			pxCell := float64(cx+ox) + jx
			pyCell := float64(cy+oy) + jy
			dx := pxCell - fx
			dy := pyCell - fy
			dist := math.Hypot(dx, dy)
			if dist < d1 {
				d2 = d1
				d1 = dist
				bestID = tpprwHashFloat(nx, ny, seed^0x3C3C3C3C)
			} else if dist < d2 {
				d2 = dist
			}
		}
	}
	edge := 1.0 - tpprwClamp((d2-d1)*3.2, 0, 1)
	return bestID, edge
}

func tpprwHashFloat(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9E3779B97F4A7C15 ^ uint64(y)*0xBF58476D1CE4E5B9 ^ seed
	h = tpprwSplitMix64(h)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tpprwSplitMix64(z uint64) uint64 {
	z += 0x9E3779B97F4A7C15
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

func tpprwClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tpprwWrap01(v float64) float64 {
	return v - math.Floor(v)
}

func tpprwLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tpprwLerpRGB(a, b tpprwRGB, t float64) tpprwRGB {
	t = tpprwClamp(t, 0, 1)
	return tpprwRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tpprwSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tpprwClamp((x-edge0)/(edge1-edge0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tpprwBandPulse(x, center, halfWidth float64) float64 {
	d := math.Abs(x - center)
	return 1.0 - tpprwSmoothstep(halfWidth*0.45, halfWidth, d)
}

func tpprwByte(v float64) uint8 {
	v = tpprwClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}
