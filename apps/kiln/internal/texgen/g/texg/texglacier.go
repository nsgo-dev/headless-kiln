package texg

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
	tglcrDefaultStyle  = "blueice"
	tglcrDefaultSize   = 512
	tglcrMinSize       = 16
	tglcrMaxSize       = 4096
	tglcrDefaultRepeat = 4
	tglcrMinRepeat     = 1
	tglcrMaxRepeat     = 32
	tglcrDefaultTint   = "glacial"
	tglcrDefaultWear   = 0.35
	tglcrDefaultSeed   = int64(42)
)

var tglcrValidStyles = []string{"blueice", "crevasse", "frozenlake"}
var tglcrValidTints = []string{"glacial", "arctic", "cobalt", "turquoise", "midnight"}

var TexglacierCommand = &clikit.Command{
	Name:    "texglacier",
	Summary: "Synthesize seamless procedural glacial blue ice, crevasse, and frozen lake PBR textures",
	Define:  tglcrDefine,
}

type tglcrRGB struct {
	r, g, b float64
}

type tglcrOptions struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	TintRGB tglcrRGB
	Wear    float64
	Seed    int64
}

type tglcrOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tglcrReport struct {
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tglcrResult struct {
	clikit.Result
	tglcrReport
}

type tglcrMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.Gray
	ao        *image.Gray
	height    *image.Gray
	meanLuma  float64
	meanRough float64
	meanAO    float64
	seamDiff  float64
}

type tglcrSample struct {
	albedo tglcrRGB
	height float64
	rough  float64
	cavity float64
}

func tglcrDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for PBR PNG maps (required)")
	fs.StringVar(&style, "style", tglcrDefaultStyle, "glacial ice `style` ("+strings.Join(tglcrValidStyles, ", ")+")")
	size := clikit.SizeVar(fs, tglcrDefaultSize, tglcrMinSize, tglcrMaxSize)
	fs.IntVar(&repeat, "repeat", tglcrDefaultRepeat, fmt.Sprintf("structural fracture and ridge `repeats` per tile (%d..%d)", tglcrMinRepeat, tglcrMaxRepeat))
	fs.StringVar(&tint, "tint", tglcrDefaultTint, "ice color `tint` ("+strings.Join(tglcrValidTints, ", ")+", or #RRGGBB)")
	fs.Float64Var(&wear, "wear", tglcrDefaultWear, "frost dust, snowpack drift, and scuff `wear` intensity (0..1)")
	fs.Int64Var(&seed, "seed", tglcrDefaultSeed, "deterministic integer `seed` for fracture and frost variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex glacier takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex glacier requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tglcrIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tglcrValidStyles, ", "), style)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tglcrMinRepeat || repeat > tglcrMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tglcrMinRepeat, tglcrMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		tintNorm, tintRGB, err := tglcrParseTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		opts := tglcrOptions{
			Style:   style,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    tintNorm,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tglcrSynthesize(opts)
		paths := tglcrResolvePaths(outPrefix)

		toWrite := []struct {
			path string
			img  image.Image
		}{
			{paths.albedo, maps.albedo},
			{paths.normal, maps.normal},
			{paths.roughness, maps.roughness},
			{paths.ao, maps.ao},
			{paths.height, maps.height},
		}
		for _, item := range toWrite {
			if err := tglcrWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		report := tglcrReport{
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    tglcrRound4(maps.meanLuma),
			MeanRoughness:    tglcrRound4(maps.meanRough),
			MeanAO:           tglcrRound4(maps.meanAO),
			SeamlessEdgeDiff: tglcrRound4(maps.seamDiff),
		}
		doc := tglcrResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texglacier"},
			tglcrReport: report,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.Albedo, opts.Width, opts.Height, report.Style, report.Repeat, report.Tint,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tglcrIsValidStyle(s string) bool {
	for _, v := range tglcrValidStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tglcrParseTint(raw string) (string, tglcrRGB, error) {
	t := strings.ToLower(strings.TrimSpace(raw))
	switch t {
	case "glacial":
		return "glacial", tglcrRGB{1.00, 1.00, 1.00}, nil
	case "arctic":
		return "arctic", tglcrRGB{1.06, 1.08, 1.12}, nil
	case "cobalt":
		return "cobalt", tglcrRGB{0.78, 0.90, 1.16}, nil
	case "turquoise":
		return "turquoise", tglcrRGB{0.76, 1.12, 1.08}, nil
	case "midnight":
		return "midnight", tglcrRGB{0.68, 0.78, 0.96}, nil
	}
	if strings.HasPrefix(t, "#") && len(t) == 7 {
		v, err := strconv.ParseUint(t[1:], 16, 32)
		if err != nil {
			return "", tglcrRGB{}, fmt.Errorf("invalid hex color %q", raw)
		}
		r := float64((v>>16)&0xff) / 255.0
		g := float64((v>>8)&0xff) / 255.0
		b := float64(v&0xff) / 255.0
		// Normalize hex tint around neutral luminance so custom tints modulate hue cleanly.
		luma := 0.2126*r + 0.7152*g + 0.0722*b
		scale := 1.0
		if luma > 0.01 {
			scale = tglcrClamp(0.75/luma, 0.45, 1.45)
		}
		return t, tglcrRGB{
			r: tglcrClamp(r*scale, 0.15, 1.35),
			g: tglcrClamp(g*scale, 0.15, 1.35),
			b: tglcrClamp(b*scale, 0.15, 1.35),
		}, nil
	}
	return "", tglcrRGB{}, fmt.Errorf("must be one of %s or #RRGGBB, got %q", strings.Join(tglcrValidTints, ", "), raw)
}

func tglcrResolvePaths(outPrefix string) tglcrOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tglcrOutputPaths{
			albedo:    filepath.Join(outPrefix, "albedo.png"),
			normal:    filepath.Join(outPrefix, "normal.png"),
			roughness: filepath.Join(outPrefix, "roughness.png"),
			ao:        filepath.Join(outPrefix, "ao.png"),
			height:    filepath.Join(outPrefix, "height.png"),
		}
	}
	stem := outPrefix
	if strings.EqualFold(filepath.Ext(stem), ".png") {
		stem = stem[:len(stem)-4]
	}
	return tglcrOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tglcrSynthesize(opts tglcrOptions) tglcrMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	heightBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	var sumLuma, sumRough float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tglcrEvaluatePixel(u, v, opts)

			idx := y*w + x
			heightBuf[idx] = s.height
			cavityBuf[idx] = s.cavity

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tglcrToByte(s.albedo.r),
				G: tglcrToByte(s.albedo.g),
				B: tglcrToByte(s.albedo.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tglcrToByte(s.rough)})
			heightImg.SetGray(x, y, color.Gray{Y: tglcrToByte(s.height)})

			sumLuma += tglcrLuma(s.albedo)
			sumRough += s.rough
		}
	}

	normalStrength := 3.2
	aoStrength := 0.72
	switch opts.Style {
	case "crevasse":
		normalStrength = 4.6
		aoStrength = 0.92
	case "frozenlake":
		normalStrength = 2.2
		aoStrength = 0.48
	}

	normalImg := tglcrComputeNormals(heightBuf, w, h, normalStrength)
	aoImg, meanAO := tglcrComputeAO(heightBuf, cavityBuf, w, h, aoStrength)
	seamDiff := tglcrSeamlessEdgeDiff(albedoImg)

	invTotal := 1.0 / float64(total)
	return tglcrMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		meanLuma:  sumLuma * invTotal,
		meanRough: sumRough * invTotal,
		meanAO:    meanAO,
		seamDiff:  seamDiff,
	}
}

func tglcrEvaluatePixel(u, v float64, opts tglcrOptions) tglcrSample {
	var s tglcrSample
	switch opts.Style {
	case "crevasse":
		s = tglcrEvalCrevasse(u, v, opts)
	case "frozenlake":
		s = tglcrEvalFrozenLake(u, v, opts)
	default:
		s = tglcrEvalBlueIce(u, v, opts)
	}
	// Apply user tint modulation to ice albedo.
	s.albedo = tglcrClampRGB(tglcrRGB{
		r: s.albedo.r * opts.TintRGB.r,
		g: s.albedo.g * opts.TintRGB.g,
		b: s.albedo.b * opts.TintRGB.b,
	})
	s.height = tglcrClamp(s.height, 0, 1)
	s.rough = tglcrClamp(s.rough, 0.04, 1.0)
	s.cavity = tglcrClamp(s.cavity, 0, 1)
	return s
}

// tglcrEvalBlueIce synthesizes deep alpine glacial blue ice with Voronoi fracture plates,
// crystalline crack veins, smooth glassy facets, and frosted snow dust caught in crevices.
func tglcrEvalBlueIce(u, v float64, opts tglcrOptions) tglcrSample {
	seed := uint64(opts.Seed)
	rep := opts.Repeat
	fineRep := tglcrMaxInt(4, rep*3)

	// Periodic domain warp for organic glacial flow distortion.
	wx := tglcrPeriodicFBM(u, v, rep, rep, 3, seed^0x9e3779b97f4a7c15) - 0.5
	wy := tglcrPeriodicFBM(u, v, rep, rep, 3, seed^0xc2b2ae3d27d4eb4f) - 0.5
	wu := tglcrWrap01(u + wx*0.032)
	wv := tglcrWrap01(v + wy*0.032)

	// Primary Voronoi glacial fracture plates.
	f1, f2, cellHash, dx, dy := tglcrPeriodicVoronoi(wu, wv, rep, rep, 0.88, seed^0x1122334455667788)
	edgeDist := math.Max(0, f2-f1)

	// Secondary finer crystal sub-fractures.
	sf1, sf2, _, _, _ := tglcrPeriodicVoronoi(wu, wv, rep*2, rep*2, 0.85, seed^0x8877665544332211)
	subEdge := math.Max(0, sf2-sf1)

	// Deterministic per-plate crystalline attributes.
	h1 := tglcrHashUnit(cellHash ^ 0x1a2b3c4d)
	h2 := tglcrHashUnit(cellHash ^ 0x5e6f7a8b)
	h3 := tglcrHashUnit(cellHash ^ 0x9c0d1e2f)

	// Multi-scale periodic glacial subsurface and micro-grain noise.
	macro := tglcrPeriodicFBM(u, v, tglcrMaxInt(2, rep), tglcrMaxInt(2, rep), 4, seed^0x31415926)
	micro := tglcrPeriodicFBM(u, v, fineRep, fineRep, 3, seed^0x27182818)
	striation := tglcrPeriodicFBM(u, v, rep*2, tglcrMaxInt(1, rep/2), 3, seed^0x16180339)

	// Sharp primary fracture crack groove + crystalline refractive vein halo.
	primaryCrack := 1.0 - tglcrSmoothstep(0.012, 0.068, edgeDist)
	veinHalo := 1.0 - tglcrSmoothstep(0.020, 0.145, edgeDist)
	subCrack := (1.0 - tglcrSmoothstep(0.008, 0.042, subEdge)) * 0.55

	// Plate bevel & planar facet tilt give crisp glassy specular reflections.
	plateBevel := tglcrSmoothstep(0.018, 0.16, edgeDist)
	facetTilt := (h1-0.5)*dx*0.18 + (h2-0.5)*dy*0.18
	plateElev := 0.56 + (h3-0.5)*0.12 + facetTilt + (macro-0.5)*0.10 + (striation-0.5)*0.05

	height := plateElev*tglcrLerp(0.42, 1.0, plateBevel) - primaryCrack*0.26 - subCrack*0.09 + (micro-0.5)*0.03

	// Deep alpine glacial blue palette: rich cerulean interior, cyan-aqua transition, pale crystalline veins.
	deepGlacial := tglcrRGB{0.11, 0.34, 0.56}
	midGlacial := tglcrRGB{0.24, 0.58, 0.78}
	paleIce := tglcrRGB{0.62, 0.84, 0.94}
	veinWhite := tglcrRGB{0.86, 0.95, 0.99}
	frostSnow := tglcrRGB{0.90, 0.95, 0.98}

	// Subsurface blue variation per plate and depth.
	depthFactor := tglcrClamp(0.25+0.55*h1+0.30*(macro-0.5)-0.18*f1, 0, 1)
	col := tglcrMixRGB(deepGlacial, midGlacial, depthFactor)
	col = tglcrMixRGB(col, paleIce, tglcrClamp(0.20+0.35*striation+0.25*(1.0-plateBevel), 0, 0.72))

	// Bright crystalline fracture veins catching internal light.
	veinMask := tglcrClamp(veinHalo*0.72+subCrack*0.58, 0, 1)
	col = tglcrMixRGB(col, veinWhite, veinMask*0.76)

	// Darken the very deepest hairline of major fractures slightly before frost fills it.
	col = tglcrScaleRGB(col, 1.0-primaryCrack*0.22)

	// Glassy low roughness on cleaved ice facets, rougher inside crystalline veins.
	rough := 0.12 + 0.08*h2 + 0.06*(micro-0.5) + veinMask*0.18 + primaryCrack*0.24

	// Wind-packed frosted snow dust caught inside crevices and shallow facets (controlled by -wear).
	frostField := tglcrPeriodicFBM(u, v, fineRep, fineRep, 3, seed^0xdeadbeef)
	creviceTrap := tglcrClamp(primaryCrack*0.95+veinHalo*0.55+subCrack*0.45, 0, 1)
	frostSignal := creviceTrap*0.72 + frostField*0.48 - 0.52 + opts.Wear*0.58
	frostMask := tglcrSmoothstep(0.18, 0.58, frostSignal) * tglcrClamp(opts.Wear*1.35, 0, 1)
	if frostMask > 0.001 {
		col = tglcrMixRGB(col, frostSnow, frostMask*0.88)
		rough = tglcrLerp(rough, 0.86+0.08*(micro-0.5), frostMask*0.92)
		height += frostMask * (0.045 + 0.025*frostField)
	}

	cavity := tglcrClamp(primaryCrack*0.82+subCrack*0.35+(1.0-plateBevel)*0.22-frostMask*0.30, 0, 1)

	return tglcrSample{
		albedo: col,
		height: height,
		rough:  rough,
		cavity: cavity,
	}
}

// tglcrEvalCrevasse synthesizes dramatic layered glacial ice ridges with deep shadowed
// turquoise-indigo pressure cracks, striated shear bands, and high-contrast AO.
func tglcrEvalCrevasse(u, v float64, opts tglcrOptions) tglcrSample {
	seed := uint64(opts.Seed)
	rep := opts.Repeat
	fineRep := tglcrMaxInt(4, rep*4)

	// Strong anisotropic glacial flow warp across diagonal/horizontal shear bands.
	wx := tglcrPeriodicFBM(u, v, rep, rep, 3, seed^0x517cc1b727220a95) - 0.5
	wy := tglcrPeriodicFBM(u, v, rep, rep, 3, seed^0x6c62272e07bb0142) - 0.5
	wu := tglcrWrap01(u + wx*0.055)
	wv := tglcrWrap01(v + wy*0.065)

	// Ridged multifractal pressure crevasse network stretched along shear axis.
	px := tglcrMaxInt(2, rep)
	py := tglcrMaxInt(2, rep*2)
	ridgedMain := tglcrPeriodicRidgedFBM(wu, wv, px, py, 4, seed^0xa54ff53a5f1d36f1)
	ridgedFine := tglcrPeriodicRidgedFBM(wu, wv, px*2, py*2, 3, seed^0x510e527fade682d1)

	// Deep pressure crevasse chasms occur where the inverted ridge drops sharply.
	valleyDepth := tglcrClamp(1.0-ridgedMain, 0, 1)
	crevasseMask := tglcrSmoothstep(0.46, 0.86, valleyDepth)
	deepChasm := tglcrSmoothstep(0.64, 0.94, valleyDepth)

	// Layered glacial shear strata (periodic along V with warped phase).
	strataFreq := float64(rep * 5)
	strataWave := 0.5 + 0.5*math.Sin(2.0*math.Pi*(v*strataFreq+wx*1.6+wy*0.9))
	strataFine := 0.5 + 0.5*math.Sin(2.0*math.Pi*(v*strataFreq*2.0-wx*1.1))
	shearBand := 0.65*strataWave + 0.35*strataFine

	// Secondary transverse fracture splits across ice ridges.
	f1, f2, _, _, _ := tglcrPeriodicVoronoi(wu, wv, rep*2, rep, 0.82, seed^0x9b05688c2b3e6c1f)
	splitCrack := 1.0 - tglcrSmoothstep(0.01, 0.065, math.Max(0, f2-f1))

	micro := tglcrPeriodicFBM(u, v, fineRep, fineRep, 3, seed^0x1f83d9abfb41bd6b)

	// High-contrast elevation: towering sheared ridges dropping into deep crevasse chasms.
	ridgeH := 0.62 + 0.24*ridgedMain + 0.08*(ridgedFine-0.5) + 0.055*(shearBand-0.5)
	height := ridgeH*(1.0-crevasseMask*0.72) - deepChasm*0.18 - splitCrack*0.12*(1.0-deepChasm) + (micro-0.5)*0.03

	// Color palette: abyssal indigo chasm -> glowing turquoise walls -> frosted glacier crest.
	abyssIndigo := tglcrRGB{0.03, 0.11, 0.24}
	deepTurquoise := tglcrRGB{0.07, 0.36, 0.52}
	brightTurquoise := tglcrRGB{0.26, 0.68, 0.78}
	iceLip := tglcrRGB{0.64, 0.87, 0.94}
	snowpack := tglcrRGB{0.89, 0.94, 0.98}

	// Wall translucency along shear bands and ridge shoulders.
	wallCol := tglcrMixRGB(deepTurquoise, brightTurquoise, tglcrClamp(0.25+0.55*shearBand+0.20*ridgedFine, 0, 1))
	ridgeCol := tglcrMixRGB(wallCol, iceLip, tglcrSmoothstep(0.45, 0.88, ridgedMain))

	// Transition into deep shadowed turquoise-indigo crevasse abyss.
	col := tglcrMixRGB(ridgeCol, deepTurquoise, crevasseMask*0.75)
	col = tglcrMixRGB(col, abyssIndigo, deepChasm*0.88)

	// Bright crystalline lip highlight along transverse split cracks.
	col = tglcrMixRGB(col, iceLip, splitCrack*(1.0-deepChasm)*0.45)

	// Roughness: sheared ice walls are glossy, abyssal shadowed walls slightly rougher, ridge snowpack matte.
	rough := 0.16 + 0.10*(1.0-shearBand) + 0.06*(micro-0.5) + crevasseMask*0.14 + splitCrack*0.15

	// Wind-packed polar snowpack caps on upper ridges (modulated by -wear).
	snowNoise := tglcrPeriodicFBM(u, v, fineRep, fineRep, 3, seed^0x5be0cd19137e2179)
	ridgeTop := tglcrSmoothstep(0.48, 0.82, ridgedMain) * (1.0 - crevasseMask)
	snowSignal := ridgeTop*0.85 + snowNoise*0.35 - 0.45 + opts.Wear*0.52
	snowMask := tglcrSmoothstep(0.18, 0.56, snowSignal) * tglcrClamp(0.25+opts.Wear*1.1, 0, 1)
	if snowMask > 0.001 {
		col = tglcrMixRGB(col, snowpack, snowMask*0.90)
		rough = tglcrLerp(rough, 0.88+0.06*(micro-0.5), snowMask*0.92)
		height += snowMask * (0.06 + 0.03*snowNoise)
	}

	// Strong cavity weight inside pressure crevasses for dramatic high-contrast AO.
	cavity := tglcrClamp(crevasseMask*0.78+deepChasm*0.35+splitCrack*0.32, 0, 1)

	return tglcrSample{
		albedo: col,
		height: height,
		rough:  rough,
		cavity: cavity,
	}
}

// tglcrEvalFrozenLake synthesizes a black-ice frozen winter lake surface with branching
// radial stress fractures, trapped white air-bubble clusters, specular skate scuffs, and powdery snow patches.
func tglcrEvalFrozenLake(u, v float64, opts tglcrOptions) tglcrSample {
	seed := uint64(opts.Seed)
	rep := opts.Repeat
	fineRep := tglcrMaxInt(4, rep*4)

	// Subtle periodic warp so stress fractures curve naturally.
	wx := tglcrPeriodicFBM(u, v, rep, rep, 3, seed^0x243f6a8885a308d3) - 0.5
	wy := tglcrPeriodicFBM(u, v, rep, rep, 3, seed^0x13198a2e03707344) - 0.5
	wu := tglcrWrap01(u + wx*0.028)
	wv := tglcrWrap01(v + wy*0.028)

	// Primary branching stress fractures via Voronoi cell boundaries + secondary splinter web.
	f1, f2, cellHash, _, _ := tglcrPeriodicVoronoi(wu, wv, rep, rep, 0.90, seed^0xa4093822299f31d0)
	edgeDist := math.Max(0, f2-f1)
	majorCrack := 1.0 - tglcrSmoothstep(0.008, 0.045, edgeDist)
	crackHalo := 1.0 - tglcrSmoothstep(0.015, 0.105, edgeDist)

	// Secondary finer radial splinters radiating near primary fracture junctions.
	sf1, sf2, _, _, _ := tglcrPeriodicVoronoi(wu, wv, rep*2, rep*2, 0.88, seed^0x082efa98ec4e6c89)
	subEdge := math.Max(0, sf2-sf1)
	splinterCrack := (1.0 - tglcrSmoothstep(0.008, 0.040, subEdge)) * (0.30 + 0.70*crackHalo)

	// Trapped frozen air-bubble clusters at two depths (shallow sharp white, deep muted cyan-grey).
	shallowBubbles := tglcrPeriodicBubbles(u, v, rep*2, rep*2, seed^0x452821e638d01377)
	deepBubbles := tglcrPeriodicBubbles(tglcrWrap01(u+0.013), tglcrWrap01(v+0.017), tglcrMaxInt(2, rep*2), tglcrMaxInt(2, rep*2), seed^0xbe5466cf34e90c6c)
	clusterMask := tglcrSmoothstep(0.42, 0.74, tglcrPeriodicFBM(u, v, tglcrMaxInt(2, rep), tglcrMaxInt(2, rep), 3, seed^0xc0ac29b7c97c50dd))
	shallowBubbles *= clusterMask
	deepBubbles *= tglcrClamp(clusterMask*1.15, 0, 1)

	// Specular skate scuffs & wind scratches (periodic oriented line segments).
	scuffRaw := tglcrPeriodicScuffs(u, v, rep*2, rep*2, seed^0x3f84d5b5b5470917)
	scuffMask := scuffRaw * tglcrClamp(0.25+opts.Wear*0.95, 0, 1)

	// Deep black-ice water depth mottling.
	depthNoise := tglcrPeriodicFBM(u, v, tglcrMaxInt(2, rep), tglcrMaxInt(2, rep), 3, seed^0x9216d5d98979fb1b)
	micro := tglcrPeriodicFBM(u, v, fineRep, fineRep, 2, seed^0xd1310ba698dfb5ac)
	cellTone := tglcrHashUnit(cellHash ^ 0x2f72dbd0)

	// Black-ice lake palette: dark glossy abyssal navy-slate, bright cyan-white internal stress fractures.
	blackIceDeep := tglcrRGB{0.06, 0.12, 0.19}
	blackIceMid := tglcrRGB{0.11, 0.22, 0.32}
	deepBubbleCol := tglcrRGB{0.34, 0.54, 0.66}
	brightBubbleCol := tglcrRGB{0.72, 0.84, 0.91}
	crackCol := tglcrRGB{0.68, 0.84, 0.92}
	scuffCol := tglcrRGB{0.58, 0.72, 0.82}
	powderSnow := tglcrRGB{0.89, 0.94, 0.97}

	col := tglcrMixRGB(blackIceDeep, blackIceMid, tglcrClamp(0.25+0.45*depthNoise+0.20*cellTone, 0, 1))

	// Layer trapped air bubbles beneath the glossy surface.
	col = tglcrMixRGB(col, deepBubbleCol, deepBubbles*0.48)
	col = tglcrMixRGB(col, brightBubbleCol, shallowBubbles*0.72)

	// Branching internal stress fractures catch light sharply.
	fractureMask := tglcrClamp(majorCrack*0.88+splinterCrack*0.62+crackHalo*0.20, 0, 1)
	col = tglcrMixRGB(col, crackCol, fractureMask*0.74)

	// Fine frosted skate scuffs on top of the black ice.
	col = tglcrMixRGB(col, scuffCol, scuffMask*0.44)

	// Flat mirror-like lake sheet with crisp shallow stress-crack grooves and micro-scuffs.
	height := 0.56 + (depthNoise-0.5)*0.025 + (micro-0.5)*0.012 - majorCrack*0.14 - splinterCrack*0.06 - scuffMask*0.035

	// Ultra-low roughness on clear black ice; scuffs and fractures scatter light.
	rough := 0.08 + 0.04*depthNoise + 0.03*(micro-0.5) + fractureMask*0.24 + scuffMask*0.36 + shallowBubbles*0.06

	// Wind-blown powdery snow patches resting on the frozen lake (controlled by -wear).
	snowDrift := tglcrPeriodicFBM(u, v, tglcrMaxInt(2, rep), tglcrMaxInt(2, rep), 4, seed^0x7e6d5c4b3a291807)
	snowGrain := tglcrPeriodicFBM(u, v, fineRep, fineRep, 2, seed^0x1928374655647382)
	snowThresh := 0.86 - opts.Wear*0.54
	snowMask := tglcrSmoothstep(snowThresh, snowThresh+0.18, snowDrift+(snowGrain-0.5)*0.12) * tglcrClamp(opts.Wear*1.4, 0, 1)
	if snowMask > 0.001 {
		col = tglcrMixRGB(col, powderSnow, snowMask*0.94)
		rough = tglcrLerp(rough, 0.89+0.06*(snowGrain-0.5), snowMask*0.95)
		height += snowMask * (0.11 + 0.03*snowGrain)
	}

	cavity := tglcrClamp(majorCrack*0.65+splinterCrack*0.30+scuffMask*0.18-snowMask*0.35, 0, 1)

	return tglcrSample{
		albedo: col,
		height: height,
		rough:  rough,
		cavity: cavity,
	}
}

// tglcrPeriodicBubbles evaluates trapped circular air-bubble clusters on a periodic grid.
func tglcrPeriodicBubbles(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	gx := u * float64(px)
	gy := v * float64(py)
	ix := tglcrMod(int(math.Floor(gx)), px)
	iy := tglcrMod(int(math.Floor(gy)), py)
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	best := 0.0
	for oy := -1; oy <= 1; oy++ {
		cy := tglcrMod(iy+oy, py)
		for ox := -1; ox <= 1; ox++ {
			cx := tglcrMod(ix+ox, px)
			baseH := tglcrHash2D(cx, cy, seed)
			// 2 bubbles per cell for natural clustered pockets.
			for k := 0; k < 2; k++ {
				h := tglcrMix64(baseH ^ uint64(k+1)*0x9e3779b97f4a7c15)
				bx := float64(ox) + 0.15 + 0.70*tglcrHashUnit(h^0x1111)
				by := float64(oy) + 0.15 + 0.70*tglcrHashUnit(h^0x2222)
				rad := 0.05 + 0.13*tglcrHashUnit(h^0x3333)
				d := math.Hypot(fx-bx, fy-by)
				if d < rad {
					bubble := 1.0 - tglcrSmoothstep(rad*0.35, rad, d)
					if bubble > best {
						best = bubble
					}
				}
			}
		}
	}
	return best
}

// tglcrPeriodicScuffs evaluates periodic fine directional skate scratches across the ice.
func tglcrPeriodicScuffs(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	gx := u * float64(px)
	gy := v * float64(py)
	ix := tglcrMod(int(math.Floor(gx)), px)
	iy := tglcrMod(int(math.Floor(gy)), py)
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	best := 0.0
	for oy := -1; oy <= 1; oy++ {
		cy := tglcrMod(iy+oy, py)
		for ox := -1; ox <= 1; ox++ {
			cx := tglcrMod(ix+ox, px)
			h := tglcrHash2D(cx, cy, seed)
			sx := float64(ox) + tglcrHashUnit(h^0xaaaa)
			sy := float64(oy) + tglcrHashUnit(h^0xbbbb)
			angle := tglcrHashUnit(h^0xcccc) * math.Pi
			halfLen := 0.35 + 0.50*tglcrHashUnit(h^0xdddd)

			dx := fx - sx
			dy := fy - sy
			ca := math.Cos(angle)
			sa := math.Sin(angle)
			// Project onto oriented scratch segment.
			along := dx*ca + dy*sa
			perp := -dx*sa + dy*ca
			clampedAlong := tglcrClamp(along, -halfLen, halfLen)
			segDist := math.Hypot(along-clampedAlong, perp)
			// Taper intensity toward segment endpoints.
			endFade := 1.0 - tglcrSmoothstep(halfLen*0.6, halfLen, math.Abs(along))
			line := (1.0 - tglcrSmoothstep(0.008, 0.032, segDist)) * endFade
			if line > best {
				best = line
			}
		}
	}
	return best
}

func tglcrComputeNormals(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tglcrMod(y, h)*w+tglcrMod(x, w)]
	}

	// Each axis spans one tile, so the slope along it scales with that side.
	scaleX := strength * (float64(w) / 512.0)
	if scaleX < strength*0.5 {
		scaleX = strength * 0.5
	}
	scaleY := strength * (float64(h) / 512.0)
	if scaleY < strength*0.5 {
		scaleY = strength * 0.5
	}

	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			tl := sample(x-1, y-1)
			tc := sample(x, y-1)
			tr := sample(x+1, y-1)
			ml := sample(x-1, y)
			mr := sample(x+1, y)
			bl := sample(x-1, y+1)
			bc := sample(x, y+1)
			br := sample(x+1, y+1)

			gx := (tr + 2*mr + br) - (tl + 2*ml + bl)
			gy := (bl + 2*bc + br) - (tl + 2*tc + tr)

			nx := -gx * scaleX
			ny := gy * scaleY // OpenGL +Y up convention
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			img.SetNRGBA(x, y, color.NRGBA{
				R: tglcrToByte(nx*0.5 + 0.5),
				G: tglcrToByte(ny*0.5 + 0.5),
				B: tglcrToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func tglcrComputeAO(heightBuf, cavityBuf []float64, w, h int, strength float64) (*image.Gray, float64) {
	img := image.NewGray(image.Rect(0, 0, w, h))
	sample := func(x, y int) float64 {
		return heightBuf[tglcrMod(y, h)*w+tglcrMod(x, w)]
	}

	n := min(w, h)
	r1 := tglcrMaxInt(1, n/128)
	r2 := tglcrMaxInt(2, n/48)
	offsets := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}

	var sumAO float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := heightBuf[idx]

			var occ float64
			for _, off := range offsets {
				dh1 := sample(x+off[0]*r1, y+off[1]*r1) - hc
				if dh1 > 0 {
					occ += math.Min(dh1*2.4, 0.55)
				}
				dh2 := sample(x+off[0]*r2, y+off[1]*r2) - hc
				if dh2 > 0 {
					occ += math.Min(dh2*1.5, 0.45)
				}
			}
			horizonOcc := occ / 16.0
			ao := tglcrClamp(1.0-horizonOcc*strength*1.35-cavityBuf[idx]*strength*0.55, 0.06, 1.0)
			img.SetGray(x, y, color.Gray{Y: tglcrToByte(ao)})
			sumAO += ao
		}
	}
	return img, sumAO / float64(w*h)
}

func tglcrSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += math.Abs(float64(cL.R)-float64(cR.R)) +
			math.Abs(float64(cL.G)-float64(cR.G)) +
			math.Abs(float64(cL.B)-float64(cR.B))
		count += 3
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += math.Abs(float64(cT.R)-float64(cB.R)) +
			math.Abs(float64(cT.G)-float64(cB.G)) +
			math.Abs(float64(cT.B)-float64(cB.B))
		count += 3
	}
	return sum / (float64(count) * 255.0)
}

func tglcrPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2 float64, cellHash uint64, bestDX, bestDY float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	gx := u * float64(px)
	gy := v * float64(py)
	ix := tglcrMod(int(math.Floor(gx)), px)
	iy := tglcrMod(int(math.Floor(gy)), py)
	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)

	f1 = 1e9
	f2 = 1e9
	for oy := -1; oy <= 1; oy++ {
		cy := tglcrMod(iy+oy, py)
		for ox := -1; ox <= 1; ox++ {
			cx := tglcrMod(ix+ox, px)
			h := tglcrHash2D(cx, cy, seed)
			rx := 0.5 + (tglcrHashUnit(h^0x1234)-0.5)*jitter
			ry := 0.5 + (tglcrHashUnit(h^0x5678)-0.5)*jitter
			dx := fx - (float64(ox) + rx)
			dy := fy - (float64(oy) + ry)
			d := math.Hypot(dx, dy)
			if d < f1 {
				f2 = f1
				f1 = d
				cellHash = h
				bestDX = dx
				bestDY = dy
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellHash, bestDX, bestDY
}

func tglcrPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		n := tglcrPeriodicNoise(u, v, fx, fy, seed^uint64(i+1)*0x9e3779b97f4a7c15)
		sum += n * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tglcrPeriodicRidgedFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		n := tglcrPeriodicNoise(u, v, fx, fy, seed^uint64(i+1)*0xbf58476d1ce4e5b9)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		ridge *= ridge
		sum += ridge * amp
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tglcrPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	gx := u * float64(px)
	gy := v * float64(py)
	x0 := tglcrMod(int(math.Floor(gx)), px)
	y0 := tglcrMod(int(math.Floor(gy)), py)
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	n00 := tglcrHashUnit(tglcrHash2D(x0, y0, seed))
	n10 := tglcrHashUnit(tglcrHash2D(x1, y0, seed))
	n01 := tglcrHashUnit(tglcrHash2D(x0, y1, seed))
	n11 := tglcrHashUnit(tglcrHash2D(x1, y1, seed))

	nx0 := tglcrLerp(n00, n10, sx)
	nx1 := tglcrLerp(n01, n11, sx)
	return tglcrLerp(nx0, nx1, sy)
}

func tglcrWritePNG(path string, img image.Image) error {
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

func tglcrHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^ (uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f)
	return tglcrMix64(h)
}

func tglcrMix64(z uint64) uint64 {
	z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
	z = (z ^ (z >> 27)) * 0x94d049bb133111eb
	return z ^ (z >> 31)
}

func tglcrHashUnit(h uint64) float64 {
	return float64(tglcrMix64(h)>>11) * (1.0 / (1 << 53))
}

func tglcrMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func tglcrWrap01(v float64) float64 {
	v = v - math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	return v
}

func tglcrMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func tglcrClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tglcrLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tglcrSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x < e0 {
			return 0
		}
		return 1
	}
	t := tglcrClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3.0 - 2.0*t)
}

func tglcrMixRGB(a, b tglcrRGB, t float64) tglcrRGB {
	return tglcrRGB{
		r: tglcrLerp(a.r, b.r, t),
		g: tglcrLerp(a.g, b.g, t),
		b: tglcrLerp(a.b, b.b, t),
	}
}

func tglcrScaleRGB(c tglcrRGB, s float64) tglcrRGB {
	return tglcrRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tglcrClampRGB(c tglcrRGB) tglcrRGB {
	return tglcrRGB{
		r: tglcrClamp(c.r, 0, 1),
		g: tglcrClamp(c.g, 0, 1),
		b: tglcrClamp(c.b, 0, 1),
	}
}

func tglcrLuma(c tglcrRGB) float64 {
	return 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
}

func tglcrToByte(v float64) uint8 {
	v = tglcrClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func tglcrRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
