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
	"path/filepath"
	"strconv"
	"strings"
)

const (
	tptnaMinSize       = 16
	tptnaMaxSize       = 2048
	tptnaDefaultSize   = 512
	tptnaMinRepeat     = 1
	tptnaMaxRepeat     = 16
	tptnaDefaultRepeat = 2
	tptnaDefaultWear   = 0.55
	tptnaDefaultSeed   = int64(42)
	tptnaDefaultStyle  = "roof"
)

var tptnaStyleNames = []string{
	"roof",
	"bronze",
	"riveted",
}

var TexpatinaCommand = &clikit.Command{
	Name:    "texpatina",
	Summary: "Synthesize seamless procedural oxidized copper roof, cast-bronze statue patina, and riveted copper hull PBR maps",
	Define:  tptnaDefine,
}

type tptnaRGB struct {
	r, g, b float64
}

type tptnaStyleConfig struct {
	name           string
	defaultWear    float64
	normalStrength float64
	aoStrength     float64
	metalDark      tptnaRGB
	metalMid       tptnaRGB
	metalBright    tptnaRGB
	patinaDeep     tptnaRGB
	patinaMid      tptnaRGB
	patinaChalk    tptnaRGB
}

type tptnaOptions struct {
	style   string
	width   int
	height  int
	repeat  int
	tint    string
	hasTint bool
	tintRGB tptnaRGB
	wear    float64
	seed    int64
}

type tptnaPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tptnaReport struct {
	Output           string  `json:"output"`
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
	MeanPatina       float64 `json:"meanPatina"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tptnaResult struct {
	clikit.Result
	tptnaReport
}

type tptnaMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.Gray
	ao               *image.Gray
	height           *image.Gray
	meanLuminance    float64
	meanPatina       float64
	meanRoughness    float64
	meanAO           float64
	seamlessEdgeDiff float64
}

type tptnaSample struct {
	albedo    tptnaRGB
	height    float64
	patina    float64
	roughness float64
	creviceAO float64
}

func tptnaDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPath  string
		styleStr string
		repeat   int
		tintStr  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outPath, "o", "", "output albedo PNG `file` or base path prefix for 5-map PBR set (required)")
	fs.StringVar(&styleStr, "style", tptnaDefaultStyle, "patina surface `style` ("+strings.Join(tptnaStyleNames, ", ")+")")
	size := clikit.SizeVar(fs, tptnaDefaultSize, tptnaMinSize, tptnaMaxSize)
	fs.IntVar(&repeat, "repeat", tptnaDefaultRepeat, fmt.Sprintf("periodic pattern `repeats` per tile (%d..%d)", tptnaMinRepeat, tptnaMaxRepeat))
	fs.StringVar(&tintStr, "tint", "", "optional `#RRGGBB` hex color tint blended into the verdigris patina")
	fs.Float64Var(&wear, "wear", tptnaDefaultWear, "oxidation and weathering `intensity` in [0..1] (uses style default when omitted)")
	fs.Int64Var(&seed, "seed", tptnaDefaultSeed, "deterministic integer `seed` for patina variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex patina takes no positional arguments, got %d", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clikit.Usagef("gen tex patina requires -o <path>")
		}

		cfg, ok := tptnaLookupStyle(styleStr)
		if !ok {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tptnaStyleNames, ", "), styleStr)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tptnaCheckIntRange("repeat", repeat, tptnaMinRepeat, tptnaMaxRepeat); err != nil {
			return err
		}
		if err := tptnaCheckFloatRange("wear", wear, 0, 1); err != nil {
			return err
		}

		var (
			hasTint  bool
			tintRGB  tptnaRGB
			normTint string
		)
		tintTrim := strings.TrimSpace(tintStr)
		if tintTrim != "" {
			parsed, hexNorm, err := tptnaParseHexColor(tintTrim)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsed
			normTint = hexNorm
		}

		wearExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "wear" {
				wearExplicit = true
			}
		})
		if !wearExplicit {
			wear = cfg.defaultWear
		}

		opts := tptnaOptions{
			style:   cfg.name,
			width:   size.W,
			height:  size.H,
			repeat:  repeat,
			tint:    normTint,
			hasTint: hasTint,
			tintRGB: tintRGB,
			wear:    wear,
			seed:    seed,
		}

		report, err := tptnaGenerateFiles(outPath, opts)
		if err != nil {
			return err
		}

		doc := tptnaResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texpatina"},
			tptnaReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, patina=%.3f, rough=%.3f, ao=%.3f, seam=%.4f)\n",
				report.Output, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanPatina, report.MeanRoughness,
				report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tptnaLookupStyle(raw string) (tptnaStyleConfig, bool) {
	key := strings.ToLower(strings.TrimSpace(raw))
	switch key {
	case "roof":
		return tptnaStyleConfig{
			name:           "roof",
			defaultWear:    0.62,
			normalStrength: 4.8,
			aoStrength:     1.6,
			metalDark:      tptnaRGB{0.24, 0.16, 0.12},
			metalMid:       tptnaRGB{0.52, 0.31, 0.21},
			metalBright:    tptnaRGB{0.76, 0.46, 0.31},
			patinaDeep:     tptnaRGB{0.18, 0.44, 0.39},
			patinaMid:      tptnaRGB{0.31, 0.65, 0.57},
			patinaChalk:    tptnaRGB{0.54, 0.80, 0.72},
		}, true
	case "bronze":
		return tptnaStyleConfig{
			name:           "bronze",
			defaultWear:    0.50,
			normalStrength: 3.6,
			aoStrength:     1.5,
			metalDark:      tptnaRGB{0.16, 0.10, 0.07},
			metalMid:       tptnaRGB{0.34, 0.22, 0.14},
			metalBright:    tptnaRGB{0.62, 0.43, 0.24},
			patinaDeep:     tptnaRGB{0.22, 0.48, 0.42},
			patinaMid:      tptnaRGB{0.39, 0.70, 0.61},
			patinaChalk:    tptnaRGB{0.64, 0.85, 0.77},
		}, true
	case "riveted":
		return tptnaStyleConfig{
			name:           "riveted",
			defaultWear:    0.58,
			normalStrength: 5.6,
			aoStrength:     1.9,
			metalDark:      tptnaRGB{0.26, 0.15, 0.10},
			metalMid:       tptnaRGB{0.62, 0.35, 0.22},
			metalBright:    tptnaRGB{0.85, 0.52, 0.34},
			patinaDeep:     tptnaRGB{0.16, 0.45, 0.42},
			patinaMid:      tptnaRGB{0.28, 0.67, 0.62},
			patinaChalk:    tptnaRGB{0.50, 0.82, 0.76},
		}, true
	default:
		return tptnaStyleConfig{}, false
	}
}

func tptnaCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tptnaCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tptnaParseHexColor(raw string) (tptnaRGB, string, error) {
	s := strings.TrimPrefix(strings.TrimSpace(raw), "#")
	if len(s) != 6 {
		return tptnaRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", raw)
	}
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return tptnaRGB{}, "", fmt.Errorf("invalid hex color %q", raw)
	}
	r := float64((v>>16)&0xFF) / 255.0
	g := float64((v>>8)&0xFF) / 255.0
	b := float64(v&0xFF) / 255.0
	return tptnaRGB{r: r, g: g, b: b}, "#" + strings.ToUpper(s), nil
}

func tptnaResolvePaths(outPath string) tptnaPaths {
	cleaned := filepath.Clean(outPath)
	if strings.HasSuffix(strings.ToLower(cleaned), ".png") {
		stem := cleaned[:len(cleaned)-4]
		return tptnaPaths{
			albedo:    cleaned,
			normal:    stem + "_normal.png",
			roughness: stem + "_roughness.png",
			ao:        stem + "_ao.png",
			height:    stem + "_height.png",
		}
	}

	stem := cleaned
	if strings.HasSuffix(outPath, string(os.PathSeparator)) {
		stem = filepath.Join(cleaned, "patina")
	} else if info, err := os.Stat(cleaned); err == nil && info.IsDir() {
		stem = filepath.Join(cleaned, "patina")
	}

	return tptnaPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tptnaGenerateFiles(outPath string, opts tptnaOptions) (tptnaReport, error) {
	maps := tptnaSynthesize(opts)
	paths := tptnaResolvePaths(outPath)

	writes := []struct {
		path string
		img  image.Image
	}{
		{paths.albedo, maps.albedo},
		{paths.normal, maps.normal},
		{paths.roughness, maps.roughness},
		{paths.ao, maps.ao},
		{paths.height, maps.height},
	}
	for _, w := range writes {
		if err := tptnaWritePNG(w.path, w.img); err != nil {
			return tptnaReport{}, err
		}
	}

	rep := tptnaReport{
		Output:           paths.albedo,
		Albedo:           paths.albedo,
		Normal:           paths.normal,
		Roughness:        paths.roughness,
		AO:               paths.ao,
		Height:           paths.height,
		Resolution:       [2]int{opts.width, opts.height},
		Style:            opts.style,
		Repeat:           opts.repeat,
		Tint:             opts.tint,
		Wear:             opts.wear,
		Seed:             opts.seed,
		MeanLuminance:    tptnaRound4(maps.meanLuminance),
		MeanPatina:       tptnaRound4(maps.meanPatina),
		MeanRoughness:    tptnaRound4(maps.meanRoughness),
		MeanAO:           tptnaRound4(maps.meanAO),
		SeamlessEdgeDiff: tptnaRound4(maps.seamlessEdgeDiff),
	}
	if opts.width == opts.height {
		rep.Size = opts.width
	}
	return rep, nil
}

func tptnaWritePNG(path string, img image.Image) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create directory %s: %w", dir, err)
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

func tptnaSynthesize(opts tptnaOptions) tptnaMaps {
	cfg, ok := tptnaLookupStyle(opts.style)
	if !ok {
		cfg, _ = tptnaLookupStyle(tptnaDefaultStyle)
	}
	if opts.hasTint {
		cfg.patinaDeep = tptnaMixRGB(cfg.patinaDeep, tptnaScaleRGB(opts.tintRGB, 0.58), 0.55)
		cfg.patinaMid = tptnaMixRGB(cfg.patinaMid, opts.tintRGB, 0.62)
		cfg.patinaChalk = tptnaMixRGB(cfg.patinaChalk, tptnaMixRGB(opts.tintRGB, tptnaRGB{0.88, 0.94, 0.90}, 0.35), 0.55)
	}

	w, h := opts.width, opts.height
	total := w * h
	seed := uint64(opts.seed) ^ 0x9e3779b97f4a7c15

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	heights := make([]float64, total)
	crevices := make([]float64, total)

	var sumLuma, sumPatina, sumRough float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tptnaEvalSurface(u, v, opts, cfg, seed)

			idx := y*w + x
			hv := tptnaClamp01(s.height)
			r := tptnaClamp01(s.roughness)
			p := tptnaClamp01(s.patina)

			heights[idx] = hv
			crevices[idx] = tptnaClamp01(s.creviceAO)

			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tptnaFloatToU8(s.albedo.r),
				G: tptnaFloatToU8(s.albedo.g),
				B: tptnaFloatToU8(s.albedo.b),
				A: 255,
			})
			roughImg.SetGray(x, y, color.Gray{Y: tptnaFloatToU8(r)})
			heightImg.SetGray(x, y, color.Gray{Y: tptnaFloatToU8(hv)})

			sumLuma += 0.2126*tptnaClamp01(s.albedo.r) + 0.7152*tptnaClamp01(s.albedo.g) + 0.0722*tptnaClamp01(s.albedo.b)
			sumPatina += p
			sumRough += r
		}
	}

	// Build periodic tangent-space normal map and multi-ring periodic ambient occlusion.
	// Each axis spans one tile, so the slope along it scales with that side.
	normalScaleX := max(cfg.normalStrength*(float64(w)/256.0), 1.0)
	normalScaleY := max(cfg.normalStrength*(float64(h)/256.0), 1.0)
	aoDirs := [8][2]int{
		{1, 0}, {-1, 0}, {0, 1}, {0, -1},
		{1, 1}, {-1, 1}, {1, -1}, {-1, -1},
	}
	aoRadii := [3]int{1, 2, 4}

	var sumAO float64
	for y := 0; y < h; y++ {
		ym1 := (y - 1 + h) % h
		yp1 := (y + 1) % h
		for x := 0; x < w; x++ {
			xm1 := (x - 1 + w) % w
			xp1 := (x + 1) % w

			// Periodic 3x3 Sobel gradient on height.
			tl := heights[ym1*w+xm1]
			tc := heights[ym1*w+x]
			tr := heights[ym1*w+xp1]
			ml := heights[y*w+xm1]
			mr := heights[y*w+xp1]
			bl := heights[yp1*w+xm1]
			bc := heights[yp1*w+x]
			br := heights[yp1*w+xp1]

			dx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			dy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nx := -dx * normalScaleX * 0.25
			ny := dy * normalScaleY * 0.25
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tptnaFloatToU8(nx*0.5 + 0.5),
				G: tptnaFloatToU8(ny*0.5 + 0.5),
				B: tptnaFloatToU8(nz*0.5 + 0.5),
				A: 255,
			})

			// Multi-ring horizon cavity occlusion combined with structural crevice AO.
			centerH := heights[y*w+x]
			var occ float64
			for ri, rad := range aoRadii {
				wt := 1.0 / float64(ri+1)
				var ringOcc float64
				for _, d := range aoDirs {
					sx := (x + d[0]*rad + w*8) % w
					sy := (y + d[1]*rad + h*8) % h
					diff := heights[sy*w+sx] - centerH
					if diff > 0 {
						ringOcc += diff
					}
				}
				occ += (ringOcc / 8.0) * wt
			}
			heightAO := tptnaClamp01(1.0 - occ*cfg.aoStrength*2.2)
			aoVal := tptnaClamp01(heightAO * (0.35 + 0.65*crevices[y*w+x]))
			aoImg.SetGray(x, y, color.Gray{Y: tptnaFloatToU8(aoVal)})
			sumAO += aoVal
		}
	}

	seamDiff := tptnaMeasureSeamDiff(albedoImg)
	fTotal := float64(total)
	return tptnaMaps{
		albedo:           albedoImg,
		normal:           normalImg,
		roughness:        roughImg,
		ao:               aoImg,
		height:           heightImg,
		meanLuminance:    sumLuma / fTotal,
		meanPatina:       sumPatina / fTotal,
		meanRoughness:    sumRough / fTotal,
		meanAO:           sumAO / fTotal,
		seamlessEdgeDiff: seamDiff,
	}
}

func tptnaEvalSurface(u, v float64, opts tptnaOptions, cfg tptnaStyleConfig, seed uint64) tptnaSample {
	u = tptnaWrap01(u)
	v = tptnaWrap01(v)
	switch cfg.name {
	case "bronze":
		return tptnaEvalBronze(u, v, opts, cfg, seed)
	case "riveted":
		return tptnaEvalRiveted(u, v, opts, cfg, seed)
	default:
		return tptnaEvalRoof(u, v, opts, cfg, seed)
	}
}

// tptnaEvalRoof synthesizes cathedral/civic standing-seam oxidized copper roof sheets
// with vertical raised crimp seams, downward sea-green verdigris streaks, and mottled bronze patches.
func tptnaEvalRoof(u, v float64, opts tptnaOptions, cfg tptnaStyleConfig, seed uint64) tptnaSample {
	cols := 2 * opts.repeat
	rows := opts.repeat

	colF := u*float64(cols) + 0.5
	colIdx := int(math.Floor(colF)) % cols
	if colIdx < 0 {
		colIdx += cols
	}
	localU := colF - math.Floor(colF)

	// Stagger horizontal lock seams per column so sheets interlock cleanly.
	vShift := 0.25
	if colIdx%2 == 1 {
		vShift = 0.75
	}
	rowF := v*float64(rows) + vShift
	rowIdx := int(math.Floor(rowF)) % rows
	if rowIdx < 0 {
		rowIdx += rows
	}
	localV := rowF - math.Floor(rowF)

	sheetHash := tptnaHash2D(colIdx, rowIdx, seed^0x1a2b3c4d)
	sheetTone := tptnaHashToFloat(sheetHash)

	// Vertical standing-seam raised crimp at localU near 0 / 1.
	seamDistU := math.Min(localU, 1.0-localU)
	seamHalfW := 0.055
	var seamHeight float64
	var seamCrevice float64
	if seamDistU < seamHalfW {
		// Double-ribbed crimped standing seam profile.
		t := 1.0 - seamDistU/seamHalfW
		rib := math.Sin(t * math.Pi * 0.85)
		crimpNotch := 1.0 - 0.14*math.Exp(-math.Pow((seamDistU-0.012)/0.008, 2.0))
		seamHeight = 0.34 * tptnaSmoothstep(0.0, 1.0, rib) * crimpNotch
	}
	// Crevice shadow right beside the standing seam base.
	baseDist := math.Abs(seamDistU - seamHalfW)
	seamCrevice = math.Exp(-math.Pow(baseDist/0.022, 2.0))

	// Horizontal stepped lock-seam joint at localV near 0 / 1.
	lockDistV := math.Min(localV, 1.0-localV)
	lockGroove := 1.0 - tptnaSmoothstep(0.006, 0.026, lockDistV)
	stepLap := 0.035 * (1.0 - localV)

	// Gentle oil-canning sheet pillowing and subtle rolled-metal grain.
	oilCan := 0.028 * math.Sin(localU*math.Pi) * math.Sin(localV*math.Pi)
	warpU := (tptnaPeriodicFBM(u, v, 2*opts.repeat, 2*opts.repeat, 3, seed^0x517cc1b7) - 0.5) * 0.04
	warpV := (tptnaPeriodicFBM(u, v, 2*opts.repeat, 2*opts.repeat, 3, seed^0x85ebca6b) - 0.5) * 0.04

	// Downward-running rainwater verdigris streaks (anisotropic: high X freq, low Y freq).
	streakNoise := tptnaPeriodicFBMAniso(tptnaWrap01(u+warpU*0.6), tptnaWrap01(v+warpV*0.3), 6*opts.repeat, 2*opts.repeat, 4, seed^0xc2b2ae35)
	fineStreak := tptnaPeriodicFBMAniso(tptnaWrap01(u+warpU*0.25), v, 10*opts.repeat, 2*opts.repeat, 3, seed^0x27d4eb2f)
	mottle := tptnaPeriodicFBM(tptnaWrap01(u+warpU), tptnaWrap01(v+warpV), 3*opts.repeat, 3*opts.repeat, 5, seed^0x165667b1)
	_, wEdge, _ := tptnaPeriodicWorley(u, v, 4*opts.repeat, 4*opts.repeat, seed^0xd6e8feb8)

	// Verdigris pools below horizontal lock seams and along standing-seam bases.
	dripFromLock := tptnaSmoothstep(0.0, 0.06, localV) * math.Exp(-localV*3.2) * (0.45 + 0.55*streakNoise)
	seamRunoff := math.Exp(-seamDistU*9.5) * (0.40 + 0.60*fineStreak)
	broadPatina := 0.52*mottle + 0.28*streakNoise + 0.20*fineStreak

	patinaDrive := 0.48*broadPatina + 0.30*dripFromLock + 0.22*seamRunoff + 0.08*(sheetTone-0.5)
	// Standing-seam crest wears slightly cleaner from wind and rain abrasion.
	crestClean := tptnaSmoothstep(0.025, 0.0, seamDistU) * 0.22
	patina := tptnaComputePatinaMask(patinaDrive-crestClean, opts.wear, 0.14)

	// Substrate bronze/copper color with mottled dark-oxide patches.
	oxideMottle := tptnaClamp01(0.55*mottle + 0.25*(1.0-wEdge) + 0.20*sheetTone)
	metalCol := tptnaMixRGB(cfg.metalDark, cfg.metalMid, tptnaSmoothstep(0.15, 0.72, oxideMottle))
	metalCol = tptnaMixRGB(metalCol, cfg.metalBright, tptnaSmoothstep(0.68, 0.96, oxideMottle+0.15*tptnaSmoothstep(0.03, 0.0, seamDistU)))

	// Layered sea-green -> turquoise -> chalky verdigris palette.
	chalkFactor := tptnaClamp01(0.55*fineStreak + 0.45*dripFromLock)
	patinaCol := tptnaMixRGB(cfg.patinaDeep, cfg.patinaMid, tptnaSmoothstep(0.15, 0.70, patina))
	patinaCol = tptnaMixRGB(patinaCol, cfg.patinaChalk, tptnaSmoothstep(0.55, 0.92, patina*0.7+chalkFactor*0.45))

	// Darken lock-seam and standing-seam crevices.
	albedo := tptnaMixRGB(metalCol, patinaCol, patina)
	creviceDark := 1.0 - 0.28*seamCrevice - 0.35*lockGroove
	albedo = tptnaScaleRGB(albedo, tptnaClamp01(creviceDark))

	// Micro-grain height from patina crust and sheet surface.
	micro := (tptnaPeriodicFBM(u, v, 16*opts.repeat, 16*opts.repeat, 3, seed^0x9e3779b1) - 0.5) * 0.04
	crustBump := patina * (0.045 * (fineStreak - 0.3))
	height := 0.44 + seamHeight + oilCan + stepLap - 0.11*lockGroove - 0.045*seamCrevice + micro + crustBump

	metalRough := 0.26 + 0.18*(1.0-oxideMottle) + 0.06*mottle
	patinaRough := 0.74 + 0.18*chalkFactor
	roughness := tptnaLerp(metalRough, patinaRough, patina)
	creviceAO := tptnaClamp01(1.0 - 0.55*seamCrevice - 0.65*lockGroove)

	return tptnaSample{
		albedo:    albedo,
		height:    height,
		patina:    patina,
		roughness: roughness,
		creviceAO: creviceAO,
	}
}

// tptnaEvalBronze synthesizes antique monument and sculpture cast-bronze patina
// blending dark chocolate-brown polished ridges with chalky mint-teal verdigris in micro-crevices.
func tptnaEvalBronze(u, v float64, opts tptnaOptions, cfg tptnaStyleConfig, seed uint64) tptnaSample {
	freq := 2 * opts.repeat

	// Periodic domain warp for organic cast-bronze flow and sculptural folds.
	warpX := (tptnaPeriodicFBM(u, v, freq, freq, 4, seed^0x4cf5ad43) - 0.5) * 0.09
	warpY := (tptnaPeriodicFBM(u, v, freq, freq, 4, seed^0x27bb2ee6) - 0.5) * 0.09
	wu := tptnaWrap01(u + warpX)
	wv := tptnaWrap01(v + warpY)

	macro := tptnaPeriodicFBM(wu, wv, freq, freq, 4, seed^0x94d049bb)
	ridges := tptnaPeriodicRidgedFBM(wu, wv, 2*freq, 2*freq, 3, seed^0xbf58476d)
	f1, f2, _ := tptnaPeriodicWorley(wu, wv, 3*freq, 3*freq, seed^0x369dea0f)
	cellValley := tptnaClamp01(1.0 - (f2-f1)*2.4)
	microPit := tptnaPeriodicFBM(u, v, 5*freq, 5*freq, 3, seed^0x6a09e667)
	drip := tptnaPeriodicFBMAniso(tptnaWrap01(u+warpX*0.3), v, 4*freq, freq, 3, seed^0xbb67ae85)

	// Sculpted bronze height: broad ridges minus pitting and crevice valleys.
	baseRelief := 0.48*macro + 0.34*ridges - 0.14*cellValley - 0.08*(1.0-microPit)
	// Cavity mask is strong where relief is recessed or in cellular micro-crevices.
	cavity := tptnaClamp01(0.58*(1.0-tptnaSmoothstep(0.28, 0.72, baseRelief)) + 0.28*cellValley + 0.14*(1.0-microPit))
	// Polished high-point mask for rubbed antique bronze highlights.
	ridgePolish := tptnaSmoothstep(0.56, 0.86, 0.55*ridges+0.45*macro)

	patinaDrive := 0.62*cavity + 0.22*drip + 0.16*(1.0-macro) - 0.26*ridgePolish
	patina := tptnaComputePatinaMask(patinaDrive, opts.wear, 0.16)

	// Dark chocolate-brown bronze base warming to antique golden-bronze on rubbed ridges.
	bronzeCol := tptnaMixRGB(cfg.metalDark, cfg.metalMid, tptnaSmoothstep(0.20, 0.68, macro*0.6+ridges*0.4))
	bronzeCol = tptnaMixRGB(bronzeCol, cfg.metalBright, ridgePolish*0.78)

	// Chalky mint-teal verdigris crust thickest inside micro-crevices.
	crustGrain := tptnaPeriodicFBM(u, v, 6*freq, 6*freq, 3, seed^0x3c6ef372)
	patinaCol := tptnaMixRGB(cfg.patinaDeep, cfg.patinaMid, tptnaSmoothstep(0.18, 0.72, patina))
	patinaCol = tptnaMixRGB(patinaCol, cfg.patinaChalk, tptnaSmoothstep(0.50, 0.90, patina*0.65+cavity*0.35+crustGrain*0.2))

	albedo := tptnaMixRGB(bronzeCol, patinaCol, patina)
	albedo = tptnaScaleRGB(albedo, 1.0-0.18*cellValley*(1.0-patina*0.5))

	// Crust adds fine mineral elevation inside crevices while ridges remain smooth.
	height := 0.34 + 0.46*baseRelief + 0.055*patina*crustGrain
	metalRough := tptnaLerp(0.42, 0.19, ridgePolish) + 0.06*(1.0-microPit)
	patinaRough := 0.78 + 0.17*crustGrain
	roughness := tptnaLerp(metalRough, patinaRough, patina)
	creviceAO := tptnaClamp01(1.0 - 0.48*cavity)

	return tptnaSample{
		albedo:    albedo,
		height:    height,
		patina:    patina,
		roughness: roughness,
		creviceAO: creviceAO,
	}
}

// tptnaEvalRiveted synthesizes steampunk/nautical riveted oxidized copper plating
// with overlapping rectangular plates, domed copper rivets, and heavy turquoise corrosion halos.
func tptnaEvalRiveted(u, v float64, opts tptnaOptions, cfg tptnaStyleConfig, seed uint64) tptnaSample {
	cols := 2 * opts.repeat
	rows := 2 * opts.repeat

	rowF := v * float64(rows)
	rowIdx := int(math.Floor(rowF)) % rows
	if rowIdx < 0 {
		rowIdx += rows
	}
	localV := rowF - math.Floor(rowF)

	// Running-bond stagger of hull plates per row.
	uShift := 0.0
	if rowIdx%2 == 1 {
		uShift = 0.5
	}
	colF := u*float64(cols) + uShift
	colIdx := int(math.Floor(colF)) % cols
	if colIdx < 0 {
		colIdx += cols
	}
	localU := colF - math.Floor(colF)

	plateHash := tptnaHash2D(colIdx, rowIdx, seed^0xa54ff53a)
	plateTone := tptnaHashToFloat(plateHash)
	plateElev := (tptnaHashToFloat(plateHash^0x510e527f) - 0.5) * 0.04

	// Plate border seam groove and bevel.
	edgeU := math.Min(localU, 1.0-localU)
	edgeV := math.Min(localV, 1.0-localV)
	edgeDist := math.Min(edgeU, edgeV)

	seamW := 0.022
	bevelW := 0.055
	seamGroove := 1.0 - tptnaSmoothstep(seamW*0.45, seamW, edgeDist)
	bevelSlope := tptnaSmoothstep(seamW, bevelW, edgeDist)

	// Domed copper rivets arrayed along all four plate borders (4 per side, periodic per plate).
	const rivetsPerSide = 4
	const rivetInset = 0.095
	const rivetRadius = 0.036

	minRivetDist := 1.0
	for i := 0; i < rivetsPerSide; i++ {
		t := (float64(i) + 0.5) / float64(rivetsPerSide)
		// Top and bottom rows of rivets.
		dTop := math.Hypot(localU-t, localV-rivetInset)
		dBot := math.Hypot(localU-t, localV-(1.0-rivetInset))
		// Left and right columns of rivets.
		dLeft := math.Hypot(localU-rivetInset, localV-t)
		dRight := math.Hypot(localU-(1.0-rivetInset), localV-t)
		d := math.Min(math.Min(dTop, dBot), math.Min(dLeft, dRight))
		if d < minRivetDist {
			minRivetDist = d
		}
	}

	var rivetDome float64
	var rivetApex float64
	if minRivetDist < rivetRadius {
		rNorm := minRivetDist / rivetRadius
		rivetDome = math.Sqrt(math.Max(0.0, 1.0-rNorm*rNorm))
		rivetApex = tptnaSmoothstep(0.75, 0.0, rNorm)
	}
	// Recessed collar groove right around each rivet base.
	rivetCollar := math.Exp(-math.Pow((minRivetDist-rivetRadius*1.08)/(rivetRadius*0.32), 2.0))
	// Heavy turquoise corrosion halo blooming around each rivet and along plate seams.
	rivetHalo := math.Exp(-math.Pow(math.Max(0.0, minRivetDist-rivetRadius*0.85)/0.075, 2.0))
	seamHalo := math.Exp(-edgeDist / 0.095)

	// Periodic saltwater corrosion noise and vertical runoff streaks.
	warpU := (tptnaPeriodicFBM(u, v, 3*opts.repeat, 3*opts.repeat, 3, seed^0x9b05688c) - 0.5) * 0.045
	warpV := (tptnaPeriodicFBM(u, v, 3*opts.repeat, 3*opts.repeat, 3, seed^0x1f83d9ab) - 0.5) * 0.045
	mottle := tptnaPeriodicFBM(tptnaWrap01(u+warpU), tptnaWrap01(v+warpV), 4*opts.repeat, 4*opts.repeat, 4, seed^0x5be0cd19)
	streaks := tptnaPeriodicFBMAniso(tptnaWrap01(u+warpU*0.4), v, 12*opts.repeat, 3*opts.repeat, 3, seed^0x243f6a88)
	micro := tptnaPeriodicFBM(u, v, 14*opts.repeat, 14*opts.repeat, 3, seed^0x85a308d3)

	// Rivet caps stay slightly rubbed/clean copper while halos and seams crust over heavily.
	haloBoost := math.Max(rivetHalo*0.95, seamHalo*0.88)
	patinaDrive := 0.34*mottle + 0.20*streaks + 0.56*haloBoost + 0.06*(plateTone-0.5) - 0.42*rivetApex
	patina := tptnaComputePatinaMask(patinaDrive, opts.wear, 0.13)

	// Copper plate substrate + bright copper rivet apex.
	copperVar := tptnaClamp01(0.45*mottle + 0.35*plateTone + 0.20*micro)
	metalCol := tptnaMixRGB(cfg.metalDark, cfg.metalMid, tptnaSmoothstep(0.15, 0.72, copperVar))
	metalCol = tptnaMixRGB(metalCol, cfg.metalBright, tptnaClamp01(0.35*tptnaSmoothstep(0.65, 0.95, copperVar)+0.75*rivetApex))

	// Heavy turquoise verdigris around seams and rivets.
	patinaCol := tptnaMixRGB(cfg.patinaDeep, cfg.patinaMid, tptnaSmoothstep(0.15, 0.68, patina))
	patinaCol = tptnaMixRGB(patinaCol, cfg.patinaChalk, tptnaSmoothstep(0.48, 0.90, patina*0.65+haloBoost*0.40+micro*0.18))

	albedo := tptnaMixRGB(metalCol, patinaCol, patina)
	albedo = tptnaScaleRGB(albedo, tptnaClamp01(1.0-0.48*seamGroove-0.30*rivetCollar))

	// Height combines plate body, bevel, recessed seam, domed rivets, and crust bump.
	height := 0.42 + plateElev + 0.09*bevelSlope - 0.16*seamGroove + 0.26*rivetDome - 0.05*rivetCollar + (micro-0.5)*0.035 + 0.035*patina*micro

	metalRough := tptnaLerp(0.36, 0.20, rivetApex) + 0.10*(1.0-copperVar)
	patinaRough := 0.76 + 0.18*micro
	roughness := tptnaLerp(metalRough, patinaRough, patina)
	creviceAO := tptnaClamp01(1.0 - 0.72*seamGroove - 0.48*rivetCollar)

	return tptnaSample{
		albedo:    albedo,
		height:    height,
		patina:    patina,
		roughness: roughness,
		creviceAO: creviceAO,
	}
}

func tptnaComputePatinaMask(drive, wear, softness float64) float64 {
	if wear <= 0 {
		return 0
	}
	if wear >= 1 {
		return 1
	}
	threshold := 1.0 - wear
	return tptnaSmoothstep(threshold-softness, threshold+softness, drive)
}

func tptnaMeasureSeamDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		c0 := img.NRGBAAt(0, y)
		c1 := img.NRGBAAt(w-1, y)
		sum += tptnaColorDiff(c0, c1)
		count++
	}
	for x := 0; x < w; x++ {
		c0 := img.NRGBAAt(x, 0)
		c1 := img.NRGBAAt(x, h-1)
		sum += tptnaColorDiff(c0, c1)
		count++
	}
	return sum / float64(count)
}

func tptnaColorDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

// --- Periodic Procedural Noise Primitives (100% seamless in [0,1)^2) ---

func tptnaPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	return tptnaPeriodicFBMAniso(u, v, px, py, octaves, seed)
}

func tptnaPeriodicFBMAniso(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for o := 0; o < octaves; o++ {
		sum += amp * tptnaPeriodicValueNoise(u, v, fx, fy, seed+uint64(o)*0x9e3779b97f4a7c15)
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

func tptnaPeriodicRidgedFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	fx, fy := px, py
	for o := 0; o < octaves; o++ {
		n := tptnaPeriodicValueNoise(u, v, fx, fy, seed+uint64(o)*0x517cc1b727220a95)
		ridge := 1.0 - math.Abs(2.0*n-1.0)
		ridge *= ridge
		sum += amp * ridge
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

func tptnaPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	x := tptnaWrap01(u) * float64(px)
	y := tptnaWrap01(v) * float64(py)

	ix0 := int(math.Floor(x))
	iy0 := int(math.Floor(y))
	fx := x - float64(ix0)
	fy := y - float64(iy0)

	ix0 = ((ix0 % px) + px) % px
	iy0 = ((iy0 % py) + py) % py
	ix1 := (ix0 + 1) % px
	iy1 := (iy0 + 1) % py

	sx := tptnaQuintic(fx)
	sy := tptnaQuintic(fy)

	n00 := tptnaHashToFloat(tptnaHash2D(ix0, iy0, seed))
	n10 := tptnaHashToFloat(tptnaHash2D(ix1, iy0, seed))
	n01 := tptnaHashToFloat(tptnaHash2D(ix0, iy1, seed))
	n11 := tptnaHashToFloat(tptnaHash2D(ix1, iy1, seed))

	nx0 := tptnaLerp(n00, n10, sx)
	nx1 := tptnaLerp(n01, n11, sx)
	return tptnaLerp(nx0, nx1, sy)
}

func tptnaPeriodicWorley(u, v float64, px, py int, seed uint64) (f1, f2 float64, cellHash uint64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := tptnaWrap01(u) * float64(px)
	y := tptnaWrap01(v) * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))

	f1 = 1e9
	f2 = 1e9
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ix + dx
			cy := iy + dy
			wcx := ((cx % px) + px) % px
			wcy := ((cy % py) + py) % py

			h := tptnaHash2D(wcx, wcy, seed)
			jx := tptnaHashToFloat(h)
			jy := tptnaHashToFloat(h ^ 0x6c62272e07bb0142)

			pxPos := float64(cx) + 0.15 + 0.70*jx
			pyPos := float64(cy) + 0.15 + 0.70*jy
			d := math.Hypot(pxPos-x, pyPos-y)
			if d < f1 {
				f2 = f1
				f1 = d
				cellHash = h
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellHash
}

func tptnaHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^ (uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f)
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func tptnaHashToFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tptnaQuintic(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func tptnaSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tptnaClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tptnaWrap01(v float64) float64 {
	v -= math.Floor(v)
	if v < 0 {
		v += 1.0
	}
	if v >= 1.0 {
		v = 0.0
	}
	return v
}

func tptnaLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tptnaClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tptnaMixRGB(a, b tptnaRGB, t float64) tptnaRGB {
	t = tptnaClamp01(t)
	return tptnaRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tptnaScaleRGB(c tptnaRGB, s float64) tptnaRGB {
	return tptnaRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tptnaFloatToU8(v float64) uint8 {
	v = tptnaClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tptnaRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
