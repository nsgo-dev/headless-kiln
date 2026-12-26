package texh

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"strconv"
	"strings"
)

const (
	tbrkhDefaultSize   = 512
	tbrkhMinSize       = 16
	tbrkhMaxSize       = 4096
	tbrkhDefaultStyle  = "redclay-brick"
	tbrkhDefaultRepeat = 4
	tbrkhMinRepeat     = 1
	tbrkhMaxRepeat     = 16
	tbrkhDefaultWear   = 0.35
	tbrkhMinWear       = 0.0
	tbrkhMaxWear       = 1.0
	tbrkhDefaultSeed   = int64(42)
)

var tbrkhStyles = []string{"redclay-brick", "charcoal-brick", "terracotta-brick"}

// tbrkhVariant is the generator kiln gen tex brickherringbone ran before it was merged into herringbone: these values draw what it drew, with the defaults and ranges it had.
var tbrkhVariant = clikit.Variant{Command: &clikit.Command{Define: tbrkhDefine, Out: clikit.OutMaps}, Values: tbrkhStyles}

type tbrkhOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tbrkhReport struct {
	OutDir         string  `json:"outDir"`
	Albedo         string  `json:"albedo"`
	Normal         string  `json:"normal"`
	Roughness      string  `json:"roughness"`
	AO             string  `json:"ao"`
	Height         string  `json:"height"`
	Size           int     `json:"size,omitempty"`
	Resolution     [2]int  `json:"resolution"`
	Style          string  `json:"style"`
	Repeat         int     `json:"repeat"`
	Tint           string  `json:"tint,omitempty"`
	Wear           float64 `json:"wear"`
	Seed           int64   `json:"seed"`
	MeanLuminance  float64 `json:"meanLuminance"`
	ContrastStdDev float64 `json:"contrastStdDev"`
	MeanHeight     float64 `json:"meanHeight"`
	MeanRoughness  float64 `json:"meanRoughness"`
	MeanAO         float64 `json:"meanAO"`
	SeamDiff       float64 `json:"seamDiff"`
}

type tbrkhResult struct {
	clikit.Result
	tbrkhReport
}

type tbrkhRGB struct {
	r, g, b float64
}

type tbrkhSample struct {
	albedo    tbrkhRGB
	height    float64
	roughness float64
	aoBias    float64
}

type tbrkhMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tbrkhReport
}

type tbrkhBrickCell struct {
	lx        float64 // local position along brick length [0, 2)
	ly        float64 // local position along brick width [0, 1)
	sdf       float64 // signed distance to rounded brick boundary (<0 inside brick, >0 in mortar)
	orient    int     // 0 = +45 deg, 1 = -45 deg
	tone      float64 // per-brick firing tone [0, 1)
	warmth    float64 // per-brick kiln flash / warmth [0, 1)
	heightOff float64 // per-brick seating height variation [-1, 1]
	tiltX     float64 // per-brick slight tilt along length [-1, 1]
	tiltY     float64 // per-brick slight tilt along width [-1, 1]
	wearVar   float64 // per-brick wear susceptibility [0, 1)
}

func tbrkhDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "style", tbrkhDefaultStyle, "herringbone brick paver `style` ("+strings.Join(tbrkhStyles, ", ")+")")
	size := clikit.SizeVar(fs, tbrkhDefaultSize, tbrkhMinSize, tbrkhMaxSize)
	fs.IntVar(&repeat, "repeat", tbrkhDefaultRepeat, fmt.Sprintf("periodic herringbone `repeat` count per tile (%d..%d)", tbrkhMinRepeat, tbrkhMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional base brick `#RRGGBB` hex color tint override")
	fs.Float64Var(&wear, "wear", tbrkhDefaultWear, fmt.Sprintf("weathering, edge chipping, and joint sand/grime `wear` (%g..%g)", tbrkhMinWear, tbrkhMaxWear))
	fs.Int64Var(&seed, "seed", tbrkhDefaultSeed, "deterministic integer `seed` for brick firing, chipping, and mortar variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex herringbone takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex herringbone requires -o <folder or albedo.png>")
		}

		style, err := tbrkhParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tbrkhCheckIntRange("repeat", repeat, tbrkhMinRepeat, tbrkhMaxRepeat); err != nil {
			return err
		}
		if err := tbrkhCheckFloatRange("wear", wear, tbrkhMinWear, tbrkhMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tbrkhParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tbrkhOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tbrkhGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tbrkhResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texherringbone"},
			tbrkhReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbrkhParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "redclay-brick", "charcoal-brick", "terracotta-brick":
		return v, nil
	default:
		return "", fmt.Errorf("expected redclay, charcoal, or terracotta, got %q", s)
	}
}

func tbrkhCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tbrkhCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tbrkhParseHexColor(s string) (tbrkhRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tbrkhRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tbrkhRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tbrkhRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tbrkhGenerateFiles(opts tbrkhOptions) (tbrkhReport, error) {
	maps, err := tbrkhSynthesize(opts)
	if err != nil {
		return tbrkhReport{}, err
	}

	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return tbrkhReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(opts.OutDir), err)
	}

	albedoPath := clikit.MapPath(opts.OutDir, "albedo")
	normalPath := clikit.MapPath(opts.OutDir, "normal")
	roughnessPath := clikit.MapPath(opts.OutDir, "roughness")
	aoPath := clikit.MapPath(opts.OutDir, "ao")
	heightPath := clikit.MapPath(opts.OutDir, "height")

	files := []struct {
		path string
		img  *image.NRGBA
	}{
		{albedoPath, maps.albedo},
		{normalPath, maps.normal},
		{roughnessPath, maps.roughness},
		{aoPath, maps.ao},
		{heightPath, maps.height},
	}
	for _, item := range files {
		if err := tbrkhWritePNG(item.path, item.img); err != nil {
			return tbrkhReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = clikit.MapDir(opts.OutDir)
	rep.Albedo = albedoPath
	rep.Normal = normalPath
	rep.Roughness = roughnessPath
	rep.AO = aoPath
	rep.Height = heightPath
	return rep, nil
}

func tbrkhWritePNG(path string, img *image.NRGBA) error {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	encErr := png.Encode(f, img)
	closeErr := f.Close()
	if encErr != nil {
		return fmt.Errorf("encode png %s: %w", path, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", path, closeErr)
	}
	return nil
}

func tbrkhSynthesize(opts tbrkhOptions) (*tbrkhMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintColor tbrkhRGB
	if opts.Tint != "" {
		c, err := tbrkhParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0xBF58476D1CE4E5B9

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoBuf := make([]tbrkhRGB, total)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	var sumLuma, sumLumaSq, sumHeight, sumRough float64

	for y := 0; y < h; y++ {
		v := float64(y) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			var s tbrkhSample
			switch opts.Style {
			case "redclay-brick":
				s = tbrkhEvalRedClay(u, v, opts.Repeat, opts.Wear, seedBase, hasTint, tintColor)
			case "charcoal-brick":
				s = tbrkhEvalCharcoal(u, v, opts.Repeat, opts.Wear, seedBase, hasTint, tintColor)
			case "terracotta-brick":
				s = tbrkhEvalTerracotta(u, v, opts.Repeat, opts.Wear, seedBase, hasTint, tintColor)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			idx := row + x
			c := tbrkhRGB{
				r: tbrkhClamp01(s.albedo.r),
				g: tbrkhClamp01(s.albedo.g),
				b: tbrkhClamp01(s.albedo.b),
			}
			hv := tbrkhClamp01(s.height)
			rv := tbrkhClamp01(s.roughness)

			albedoBuf[idx] = c
			heightBuf[idx] = hv
			roughBuf[idx] = rv
			aoBiasBuf[idx] = tbrkhClamp01(s.aoBias)

			luma := 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
			sumLuma += luma
			sumLumaSq += luma * luma
			sumHeight += hv
			sumRough += rv
		}
	}

	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	// Style-specific normal relief strength scaled gently with resolution.
	styleNorm := 4.2
	switch opts.Style {
	case "charcoal-brick":
		styleNorm = 4.6
	case "terracotta-brick":
		styleNorm = 3.6
	}
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	normStrengthX := tbrkhClamp(styleNorm*(float64(w)/256.0), 1.6, 15.0)
	normStrengthY := tbrkhClamp(styleNorm*(float64(h)/256.0), 1.6, 15.0)

	// The AO ring offsets are fractions of the tile, so each axis takes its own from its side.
	aoStepsX := [2]int{max(1, w/64), max(2, w/24)}
	aoStepsY := [2]int{max(1, h/64), max(2, h/24)}
	var sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		row := y * w
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := row + x

			c := albedoBuf[idx]
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tbrkhToByte(c.r),
				G: tbrkhToByte(c.g),
				B: tbrkhToByte(c.b),
				A: 255,
			})

			hv := heightBuf[idx]
			rv := roughBuf[idx]
			tbrkhSetGray(heightImg, x, y, hv)
			tbrkhSetGray(roughImg, x, y, rv)

			// Toroidal 3x3 Sobel normal map (OpenGL +Y up).
			hTL := heightBuf[ym*w+xm]
			hT := heightBuf[ym*w+x]
			hTR := heightBuf[ym*w+xp]
			hL := heightBuf[row+xm]
			hR := heightBuf[row+xp]
			hBL := heightBuf[yp*w+xm]
			hB := heightBuf[yp*w+x]
			hBR := heightBuf[yp*w+xp]

			dx := ((hTR + 2.0*hR + hBR) - (hTL + 2.0*hL + hBL)) * 0.125
			dy := ((hBL + 2.0*hB + hBR) - (hTL + 2.0*hT + hTR)) * 0.125

			nx := -dx * normStrengthX
			ny := dy * normStrengthY
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tbrkhToByte(nx*invLen*0.5 + 0.5),
				G: tbrkhToByte(ny*invLen*0.5 + 0.5),
				B: tbrkhToByte(nz*invLen*0.5 + 0.5),
				A: 255,
			})

			// Two-ring toroidal horizon occlusion combined with analytical joint/chip AO.
			occ := 0.0
			for i := range 2 {
				axm := (x - aoStepsX[i] + w) % w
				axp := (x + aoStepsX[i]) % w
				aym := (y - aoStepsY[i] + h) % h
				ayp := (y + aoStepsY[i]) % h

				ring := (heightBuf[row+axm] + heightBuf[row+axp] +
					heightBuf[aym*w+x] + heightBuf[ayp*w+x] +
					heightBuf[aym*w+axm] + heightBuf[aym*w+axp] +
					heightBuf[ayp*w+axm] + heightBuf[ayp*w+axp]) * 0.125
				if diff := ring - hv; diff > 0 {
					occ += diff
				}
			}

			aoVal := tbrkhClamp(1.0-occ*1.65-aoBiasBuf[idx]*0.58, 0.12, 1.0)
			sumAO += aoVal
			tbrkhSetGray(aoImg, x, y, aoVal)
		}
	}

	invN := 1.0 / float64(total)
	meanLuma := sumLuma * invN
	variance := math.Max(0, sumLumaSq*invN-meanLuma*meanLuma)
	seamDiff := tbrkhComputeSeamDiff(albedoBuf, w, h)

	rep := tbrkhReport{
		Resolution:     [2]int{w, h},
		Style:          opts.Style,
		Repeat:         opts.Repeat,
		Tint:           opts.Tint,
		Wear:           opts.Wear,
		Seed:           opts.Seed,
		MeanLuminance:  tbrkhRound4(meanLuma),
		ContrastStdDev: tbrkhRound4(math.Sqrt(variance)),
		MeanHeight:     tbrkhRound4(sumHeight * invN),
		MeanRoughness:  tbrkhRound4(sumRough * invN),
		MeanAO:         tbrkhRound4(sumAO * invN),
		SeamDiff:       tbrkhRound4(seamDiff),
	}
	if w == h {
		rep.Size = w
	}

	return &tbrkhMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    rep,
	}, nil
}

// tbrkhEvalHerringbone45 evaluates a strictly periodic 45-degree 2:1 herringbone
// brick lattice on [0, 1)^2 with canonical torus brick IDs and rounded-rect SDF.
func tbrkhEvalHerringbone45(u, v float64, repeat int, mortarHalf, cornerR, warpAmp float64, seed uint64) tbrkhBrickCell {
	wu, wv := u, v
	if warpAmp > 0 {
		wu, wv = tbrkhWarpUV(u, v, 2*repeat, warpAmp, seed^0x101)
	}

	// K = 2*repeat is always even, guaranteeing exact periodicity of (ip - iq) mod 4
	// under both u -> u+1 (p+K, q+K) and v -> v+1 (p+K, q-K).
	k := 2 * repeat
	fk := float64(k)
	p := (wu + wv) * fk
	q := (wu - wv) * fk

	ip := int(math.Floor(p))
	iq := int(math.Floor(q))
	fp := p - float64(ip)
	fq := q - float64(iq)

	d := tbrkhWrapInt(ip-iq, 4)

	var ap, aq int
	var lx, ly float64
	var orient int

	switch d {
	case 0:
		ap, aq = ip, iq
		lx, ly = fp, fq
		orient = 0
	case 1:
		ap, aq = ip-1, iq
		lx, ly = 1.0+fp, fq
		orient = 0
	case 3:
		ap, aq = ip, iq
		lx, ly = fq, fp
		orient = 1
	default: // d == 2
		ap, aq = ip, iq-1
		lx, ly = 1.0+fq, fp
		orient = 1
	}

	// Canonical bijective torus key for the brick anchor modulo Z*(K,K) + Z*(K,-K).
	period := 2 * k
	keyU := tbrkhWrapInt(ap+aq, period)
	keyV := tbrkhWrapInt(ap-aq, period)

	halfLen := 1.0 - mortarHalf
	halfWid := 0.5 - mortarHalf
	cr := math.Min(cornerR, math.Min(halfLen, halfWid)*0.85)

	dx := math.Abs(lx-1.0) - (halfLen - cr)
	dy := math.Abs(ly-0.5) - (halfWid - cr)
	sdf := math.Hypot(math.Max(dx, 0), math.Max(dy, 0)) + math.Min(math.Max(dx, dy), 0) - cr

	return tbrkhBrickCell{
		lx:        lx,
		ly:        ly,
		sdf:       sdf,
		orient:    orient,
		tone:      tbrkhHash2D(keyU, keyV, seed^0xA1B2C3D4),
		warmth:    tbrkhHash2D(keyU, keyV, seed^0xD4E5F607),
		heightOff: (tbrkhHash2D(keyU, keyV, seed^0x13579BDF) - 0.5) * 2.0,
		tiltX:     (tbrkhHash2D(keyU, keyV, seed^0x2468ACE0) - 0.5) * 2.0,
		tiltY:     (tbrkhHash2D(keyU, keyV, seed^0x369CF258) - 0.5) * 2.0,
		wearVar:   tbrkhHash2D(keyU, keyV, seed^0x48AE147B),
	}
}

// tbrkhEvalRedClay synthesizes a classic red clay 45-degree herringbone brick
// walkway with kiln firing variation, wire-cut drag texture, chipped shoulders,
// and recessed sandy-cement mortar joints with wear grime.
func tbrkhEvalRedClay(u, v float64, repeat int, wear float64, seed uint64, hasTint bool, tint tbrkhRGB) tbrkhSample {
	r := repeat
	mortarHalf := 0.052 + 0.014*wear
	cornerR := 0.055 + 0.035*wear
	warpAmp := 0.0018 + 0.0028*wear

	cell := tbrkhEvalHerringbone45(u, v, r, mortarHalf, cornerR, warpAmp, seed^0x111)

	// Periodic chipping and spalling along brick edges.
	chipField := tbrkhPeriodicFBM(u, v, 14*r, 14*r, 3, seed^0x122)
	microChip := tbrkhPeriodicValueNoise(u, v, 32*r, 32*r, seed^0x133)
	edgeChip := (chipField - 0.42) * (0.018 + 0.055*wear*(0.55+0.45*cell.wearVar))
	sdfEff := cell.sdf + edgeChip + (microChip-0.5)*0.008

	brickMask := 1.0 - tbrkhSmoothstep(-0.014, 0.014, sdfEff)
	bevelWidth := 0.068 + 0.032*wear
	bevel := tbrkhSmoothstep(0.014, -bevelWidth, sdfEff)
	shoulderMask := tbrkhSmoothstep(-bevelWidth*1.45, -0.004, sdfEff) * brickMask
	jointMask := 1.0 - brickMask

	// Anisotropic wire-cut clay drag streaks aligned with each brick's length.
	drag := 0.5 + 0.5*math.Sin(2.0*math.Pi*(cell.ly*5.0+cell.tone*3.7)+tbrkhPeriodicFBM(u, v, 10*r, 10*r, 2, seed^0x144)*3.2)
	clayGrain := tbrkhPeriodicFBM(u, v, 16*r, 16*r, 4, seed^0x155)
	fineGrit := tbrkhPeriodicValueNoise(u, v, 36*r, 36*r, seed^0x166)
	macroWeather := tbrkhPeriodicFBM(u, v, 2*r, 2*r, 4, seed^0x177)

	// Firing pits and spall pockets on worn bricks.
	pitF1, _, _, pitID := tbrkhPeriodicVoronoi(u, v, 12*r, 12*r, 0.85, seed^0x188)
	pitDepth := 0.0
	if pitID > 0.62-0.22*wear {
		rad := 0.14 + 0.09*wear
		if pitF1 < rad {
			t := 1.0 - pitF1/rad
			pitDepth = t * t * brickMask
		}
	}

	// Classic red clay paver palette.
	kilnDark := tbrkhRGB{0.34, 0.13, 0.09}
	brickRed := tbrkhRGB{0.58, 0.21, 0.14}
	brightClay := tbrkhRGB{0.71, 0.32, 0.20}
	ochreFlash := tbrkhRGB{0.74, 0.43, 0.25}
	chippedCore := tbrkhRGB{0.66, 0.35, 0.24}

	var brickCol tbrkhRGB
	if cell.tone < 0.5 {
		brickCol = tbrkhLerpRGB(kilnDark, brickRed, cell.tone*2.0)
	} else {
		brickCol = tbrkhLerpRGB(brickRed, brightClay, (cell.tone-0.5)*2.0)
	}
	// Occasional warm kiln flash or dark clinker accent brick.
	if cell.warmth > 0.72 {
		brickCol = tbrkhLerpRGB(brickCol, ochreFlash, (cell.warmth-0.72)/0.28*0.55)
	} else if cell.warmth < 0.16 {
		brickCol = tbrkhLerpRGB(brickCol, kilnDark, (0.16-cell.warmth)/0.16*0.48)
	}

	// Surface grain, drag streaks, and gentle macro weathering.
	surfVar := (clayGrain-0.5)*0.11 + (drag-0.5)*0.045 + (macroWeather-0.5)*0.09
	brickCol.r = tbrkhClamp01(brickCol.r + surfVar)
	brickCol.g = tbrkhClamp01(brickCol.g + surfVar*0.72)
	brickCol.b = tbrkhClamp01(brickCol.b + surfVar*0.56)

	if hasTint {
		brickCol = tbrkhApplyTint(brickCol, tint, 0.65)
	}

	// Exposed lighter clay on chipped brick shoulders and subtle efflorescence.
	chipExpose := shoulderMask * tbrkhSmoothstep(0.45, 0.80, chipField) * (0.25 + 0.75*wear)
	brickCol = tbrkhLerpRGB(brickCol, chippedCore, chipExpose*0.48)
	brickCol = tbrkhLerpRGB(brickCol, kilnDark, pitDepth*0.42)

	// Foot-traffic wear dust & pale lime bloom in broad walkway patches.
	dustBloom := tbrkhSmoothstep(0.56, 0.88, macroWeather*0.65+clayGrain*0.35) * wear * 0.28
	brickCol = tbrkhLerpRGB(brickCol, tbrkhRGB{0.73, 0.65, 0.57}, dustBloom)

	// Granular sandy-cement mortar joint with grime/moss accumulation at higher wear.
	mortarBase := tbrkhRGB{0.52, 0.49, 0.44}
	mortarDark := tbrkhRGB{0.31, 0.29, 0.25}
	mossCol := tbrkhRGB{0.24, 0.30, 0.17}
	mortarCol := tbrkhLerpRGB(mortarDark, mortarBase, tbrkhClamp01(clayGrain*0.6+fineGrit*0.4))
	mossMask := tbrkhSmoothstep(0.48, 0.82, macroWeather*0.7+chipField*0.3) * wear * jointMask
	mortarCol = tbrkhLerpRGB(mortarCol, mossCol, mossMask*0.58)

	col := tbrkhLerpRGB(mortarCol, brickCol, brickMask)

	// Height: seated brick plateau with subtle tilt, wire-cut micro-relief, beveled edges, recessed mortar.
	tilt := (cell.lx-1.0)*0.025*cell.tiltX + (cell.ly-0.5)*0.025*cell.tiltY
	brickHeight := 0.58 + cell.heightOff*0.055 + tilt + bevel*0.24 + (clayGrain-0.5)*0.05 + (drag-0.5)*0.022 + (fineGrit-0.5)*0.02
	brickHeight -= pitDepth*0.18 + chipExpose*0.09
	mortarHeight := 0.20 + (clayGrain-0.5)*0.08 + (fineGrit-0.5)*0.045 - mossMask*0.02
	height := mortarHeight + (brickHeight-mortarHeight)*brickMask

	// Roughness: matte-satin kiln clay slightly burnished at brick centers, rougher in mortar and chips.
	centerPolish := tbrkhSmoothstep(0.08, 0.32, -sdfEff) * (0.10 + 0.08*wear)
	brickRough := 0.79 - centerPolish + (clayGrain-0.5)*0.08 + chipExpose*0.12 + pitDepth*0.10 + dustBloom*0.12
	mortarRough := 0.92 + (fineGrit-0.5)*0.06
	roughness := mortarRough + (brickRough-mortarRough)*brickMask

	aoBias := jointMask*0.72 + shoulderMask*0.18 + pitDepth*0.45

	return tbrkhSample{
		albedo:    col,
		height:    height,
		roughness: tbrkhClamp(roughness, 0.52, 0.98),
		aoBias:    tbrkhClamp01(aoBias),
	}
}

// tbrkhEvalCharcoal synthesizes weathered Belgian charcoal clinker brick
// herringbone pavers with vitrified dark slate tones, iron-blue sheen,
// micro-pitting, and dark anthracite mortar joints.
func tbrkhEvalCharcoal(u, v float64, repeat int, wear float64, seed uint64, hasTint bool, tint tbrkhRGB) tbrkhSample {
	r := repeat
	mortarHalf := 0.046 + 0.012*wear
	cornerR := 0.045 + 0.030*wear
	warpAmp := 0.0014 + 0.0024*wear

	cell := tbrkhEvalHerringbone45(u, v, r, mortarHalf, cornerR, warpAmp, seed^0x211)

	// Sharp clinker edge spalling from freeze-thaw and wheel traffic.
	spallNoise := tbrkhPeriodicFBM(u, v, 16*r, 16*r, 3, seed^0x222)
	fineNoise := tbrkhPeriodicValueNoise(u, v, 38*r, 38*r, seed^0x233)
	edgeSpall := (spallNoise - 0.44) * (0.014 + 0.050*wear*(0.50+0.50*cell.wearVar))
	sdfEff := cell.sdf + edgeSpall + (fineNoise-0.5)*0.006

	brickMask := 1.0 - tbrkhSmoothstep(-0.013, 0.013, sdfEff)
	bevelWidth := 0.056 + 0.026*wear
	bevel := tbrkhSmoothstep(0.013, -bevelWidth, sdfEff)
	shoulderMask := tbrkhSmoothstep(-bevelWidth*1.4, -0.004, sdfEff) * brickMask
	jointMask := 1.0 - brickMask

	// Vitrified clinker micro-texture and subtle directional rainwater mineral streaks.
	clinkerGrain := tbrkhPeriodicFBM(u, v, 18*r, 18*r, 4, seed^0x244)
	macroPatch := tbrkhPeriodicFBM(u, v, 2*r, 2*r, 4, seed^0x255)
	mineralStreak := tbrkhPeriodicFBM(u, v, 4*r, 10*r, 3, seed^0x266)

	// High-temperature kiln vesicles / micro-pits.
	pitF1, _, _, pitID := tbrkhPeriodicVoronoi(u, v, 16*r, 16*r, 0.88, seed^0x277)
	pitDepth := 0.0
	if pitID > 0.58-0.20*wear {
		rad := 0.13 + 0.08*wear
		if pitF1 < rad {
			t := 1.0 - pitF1/rad
			pitDepth = t * t * brickMask
		}
	}

	// Belgian charcoal clinker palette (dark slate, blue-black basalt, plum-iron flash).
	deepBasalt := tbrkhRGB{0.11, 0.12, 0.14}
	charcoalMid := tbrkhRGB{0.20, 0.21, 0.23}
	weatheredSlate := tbrkhRGB{0.29, 0.30, 0.32}
	ironPlum := tbrkhRGB{0.26, 0.20, 0.20}
	spallGray := tbrkhRGB{0.36, 0.37, 0.38}

	var brickCol tbrkhRGB
	if cell.tone < 0.5 {
		brickCol = tbrkhLerpRGB(deepBasalt, charcoalMid, cell.tone*2.0)
	} else {
		brickCol = tbrkhLerpRGB(charcoalMid, weatheredSlate, (cell.tone-0.5)*2.0)
	}
	// Subtle iron-oxide plum flash on select kiln-fired clinkers.
	if cell.warmth > 0.70 {
		brickCol = tbrkhLerpRGB(brickCol, ironPlum, (cell.warmth-0.70)/0.30*0.50)
	}

	surfVar := (clinkerGrain-0.5)*0.075 + (macroPatch-0.5)*0.065
	brickCol.r = tbrkhClamp01(brickCol.r + surfVar)
	brickCol.g = tbrkhClamp01(brickCol.g + surfVar*1.02)
	brickCol.b = tbrkhClamp01(brickCol.b + surfVar*1.08)

	if hasTint {
		brickCol = tbrkhApplyTint(brickCol, tint, 0.65)
	}

	// Spalled lighter stone shoulders and pale rainwater lime/efflorescence streaks.
	spallExpose := shoulderMask * tbrkhSmoothstep(0.46, 0.82, spallNoise) * (0.22 + 0.78*wear)
	brickCol = tbrkhLerpRGB(brickCol, spallGray, spallExpose*0.45)

	limeStreak := tbrkhSmoothstep(0.60, 0.90, mineralStreak*0.65+macroPatch*0.35) * wear * 0.32
	brickCol = tbrkhLerpRGB(brickCol, tbrkhRGB{0.52, 0.53, 0.52}, limeStreak)
	brickCol = tbrkhLerpRGB(brickCol, deepBasalt, pitDepth*0.55)

	// Dark anthracite mortar with weathered ash/lime grit.
	mortarDark := tbrkhRGB{0.13, 0.13, 0.14}
	mortarAsh := tbrkhRGB{0.31, 0.32, 0.31}
	mortarCol := tbrkhLerpRGB(mortarDark, mortarAsh, tbrkhClamp01(clinkerGrain*0.55+fineNoise*0.45+wear*0.18))

	col := tbrkhLerpRGB(mortarCol, brickCol, brickMask)

	// Height: crisp dense clinker profile with deep narrow joints and kiln pits.
	tilt := (cell.lx-1.0)*0.020*cell.tiltX + (cell.ly-0.5)*0.020*cell.tiltY
	brickHeight := 0.62 + cell.heightOff*0.045 + tilt + bevel*0.23 + (clinkerGrain-0.5)*0.038 + (fineNoise-0.5)*0.018
	brickHeight -= pitDepth*0.19 + spallExpose*0.08
	mortarHeight := 0.17 + (clinkerGrain-0.5)*0.06 + (fineNoise-0.5)*0.04
	height := mortarHeight + (brickHeight-mortarHeight)*brickMask

	// Roughness: dense vitrified clinker has lower roughness on worn crowns, rougher in joints/spalls.
	crownSheen := tbrkhSmoothstep(0.06, 0.28, -sdfEff) * (0.14 + 0.08*wear)
	brickRough := 0.66 - crownSheen + (clinkerGrain-0.5)*0.08 + spallExpose*0.18 + pitDepth*0.14 + limeStreak*0.16
	mortarRough := 0.89 + (fineNoise-0.5)*0.06
	roughness := mortarRough + (brickRough-mortarRough)*brickMask

	aoBias := jointMask*0.78 + shoulderMask*0.20 + pitDepth*0.50

	return tbrkhSample{
		albedo:    col,
		height:    height,
		roughness: tbrkhClamp(roughness, 0.40, 0.97),
		aoBias:    tbrkhClamp01(aoBias),
	}
}

// tbrkhEvalTerracotta synthesizes a sand-swept antique terracotta plaza
// herringbone pavement with tumbled rounded corners, sun-baked apricot and
// ochre pavers, and pale silica sand drifting across joints and bevels.
func tbrkhEvalTerracotta(u, v float64, repeat int, wear float64, seed uint64, hasTint bool, tint tbrkhRGB) tbrkhSample {
	r := repeat
	mortarHalf := 0.064 + 0.018*wear
	cornerR := 0.085 + 0.045*wear
	warpAmp := 0.0024 + 0.0036*wear

	cell := tbrkhEvalHerringbone45(u, v, r, mortarHalf, cornerR, warpAmp, seed^0x311)

	// Hand-molded irregular edges and tumbled antique wear.
	tumbleNoise := tbrkhPeriodicFBM(u, v, 12*r, 12*r, 3, seed^0x322)
	sandGrain := tbrkhPeriodicValueNoise(u, v, 40*r, 40*r, seed^0x333)
	edgeWobble := (tumbleNoise - 0.45) * (0.022 + 0.055*wear*(0.55+0.45*cell.wearVar))
	sdfEff := cell.sdf + edgeWobble + (sandGrain-0.5)*0.008

	brickMask := 1.0 - tbrkhSmoothstep(-0.018, 0.018, sdfEff)
	bevelWidth := 0.095 + 0.040*wear
	bevel := tbrkhSmoothstep(0.018, -bevelWidth, sdfEff)
	shoulderMask := tbrkhSmoothstep(-bevelWidth*1.45, -0.002, sdfEff) * brickMask
	jointMask := 1.0 - brickMask

	// Hand-molded pillowing, clay pores, and sun-baked surface weathering.
	clayFBM := tbrkhPeriodicFBM(u, v, 14*r, 14*r, 4, seed^0x344)
	sunPatch := tbrkhPeriodicFBM(u, v, 2*r, 2*r, 4, seed^0x355)
	sandDriftField := tbrkhPeriodicFBM(u, v, 5*r, 5*r, 3, seed^0x366)

	// Shallow sun-baked erosion pits where silica sand collects.
	pitF1, _, _, pitID := tbrkhPeriodicVoronoi(u, v, 11*r, 11*r, 0.85, seed^0x377)
	pitDepth := 0.0
	if pitID > 0.56-0.20*wear {
		rad := 0.16 + 0.09*wear
		if pitF1 < rad {
			t := 1.0 - pitF1/rad
			pitDepth = t * t * brickMask
		}
	}

	// Antique terracotta plaza palette.
	bakedSienna := tbrkhRGB{0.64, 0.34, 0.22}
	terracottaMid := tbrkhRGB{0.78, 0.48, 0.32}
	apricotBuff := tbrkhRGB{0.86, 0.61, 0.43}
	ochreTile := tbrkhRGB{0.84, 0.58, 0.34}
	silicaSand := tbrkhRGB{0.87, 0.80, 0.67}
	sandShadow := tbrkhRGB{0.71, 0.62, 0.49}

	var brickCol tbrkhRGB
	if cell.tone < 0.5 {
		brickCol = tbrkhLerpRGB(bakedSienna, terracottaMid, cell.tone*2.0)
	} else {
		brickCol = tbrkhLerpRGB(terracottaMid, apricotBuff, (cell.tone-0.5)*2.0)
	}
	if cell.warmth > 0.65 {
		brickCol = tbrkhLerpRGB(brickCol, ochreTile, (cell.warmth-0.65)/0.35*0.52)
	}

	surfVar := (clayFBM-0.5)*0.10 + (sunPatch-0.5)*0.09
	brickCol.r = tbrkhClamp01(brickCol.r + surfVar)
	brickCol.g = tbrkhClamp01(brickCol.g + surfVar*0.85)
	brickCol.b = tbrkhClamp01(brickCol.b + surfVar*0.70)

	if hasTint {
		brickCol = tbrkhApplyTint(brickCol, tint, 0.65)
	}

	// Sand-swept joints and fine silica sand drifting onto brick bevels and pits.
	sandCol := tbrkhLerpRGB(sandShadow, silicaSand, tbrkhClamp01(clayFBM*0.55+sandGrain*0.45))
	sandSpill := tbrkhClamp01(shoulderMask*(0.30+0.70*sandDriftField)*(0.35+0.65*wear) + pitDepth*0.65*(0.30+0.70*wear))
	dustVeil := tbrkhSmoothstep(0.50, 0.86, sunPatch*0.6+sandDriftField*0.4) * wear * 0.30
	brickCol = tbrkhLerpRGB(brickCol, sandCol, tbrkhClamp01(sandSpill*0.72+dustVeil))

	col := tbrkhLerpRGB(sandCol, brickCol, brickMask)

	// Gentle pillowed hand-molded crown on each terracotta paver.
	pillow := math.Sin(math.Pi*tbrkhClamp01(cell.lx*0.5)) * math.Sin(math.Pi*tbrkhClamp01(cell.ly))
	tilt := (cell.lx-1.0)*0.028*cell.tiltX + (cell.ly-0.5)*0.028*cell.tiltY
	brickHeight := 0.52 + cell.heightOff*0.055 + tilt + bevel*0.22 + pillow*0.055 + (clayFBM-0.5)*0.045 + (sandGrain-0.5)*0.018
	brickHeight -= pitDepth * 0.14
	// Sand-filled joints sit higher than deeply raked mortar.
	sandHeight := 0.30 + (sandDriftField-0.5)*0.07 + (sandGrain-0.5)*0.045
	height := sandHeight + (brickHeight-sandHeight)*brickMask

	// Dusty sun-baked matte roughness.
	brickRough := 0.81 + (clayFBM-0.5)*0.07 + sandSpill*0.12 + dustVeil*0.08 - pillow*0.04
	sandRough := 0.94 + (sandGrain-0.5)*0.05
	roughness := sandRough + (brickRough-sandRough)*brickMask

	aoBias := jointMask*0.52 + shoulderMask*0.14 + pitDepth*0.35

	return tbrkhSample{
		albedo:    col,
		height:    height,
		roughness: tbrkhClamp(roughness, 0.65, 0.99),
		aoBias:    tbrkhClamp01(aoBias),
	}
}

func tbrkhApplyTint(base, tint tbrkhRGB, strength float64) tbrkhRGB {
	luma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	scale := tbrkhClamp(0.45+luma*1.15, 0.25, 1.45)
	tinted := tbrkhRGB{
		r: tbrkhClamp01(tint.r * scale),
		g: tbrkhClamp01(tint.g * scale),
		b: tbrkhClamp01(tint.b * scale),
	}
	return tbrkhLerpRGB(base, tinted, strength)
}

// tbrkhWarpUV applies strictly periodic domain warping on [0, 1)^2.
func tbrkhWarpUV(u, v float64, freq int, amp float64, seed uint64) (float64, float64) {
	du := (tbrkhPeriodicFBM(u, v, freq, freq, 3, seed^0x51A) - 0.5) * amp
	dv := (tbrkhPeriodicFBM(u, v, freq, freq, 3, seed^0x92B) - 0.5) * amp
	return u + du, v + dv
}

func tbrkhPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	amp := 0.5
	norm := 0.0
	sum := 0.0
	fx, fy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * tbrkhPeriodicValueNoise(u, v, fx, fy, seed+uint64(i)*0x9E3779B9)
		norm += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func tbrkhPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := (u - math.Floor(u)) * float64(px)
	y := (v - math.Floor(v)) * float64(py)

	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	sy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	x0 := tbrkhWrapInt(ix, px)
	x1 := tbrkhWrapInt(ix+1, px)
	y0 := tbrkhWrapInt(iy, py)
	y1 := tbrkhWrapInt(iy+1, py)

	v00 := tbrkhHash2D(x0, y0, seed)
	v10 := tbrkhHash2D(x1, y0, seed)
	v01 := tbrkhHash2D(x0, y1, seed)
	v11 := tbrkhHash2D(x1, y1, seed)

	nx0 := v00 + (v10-v00)*sx
	nx1 := v01 + (v11-v01)*sx
	return nx0 + (nx1-nx0)*sy
}

// tbrkhPeriodicVoronoi evaluates a seamless toroidal Worley/Voronoi field on [0, 1)^2.
func tbrkhPeriodicVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, edgeDist, cellID float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := (u - math.Floor(u)) * float64(px)
	y := (v - math.Floor(v)) * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))

	best1 := 1e9
	best2 := 1e9
	bestID := 0.0

	for dy := -1; dy <= 1; dy++ {
		ny := iy + dy
		wy := tbrkhWrapInt(ny, py)
		for dx := -1; dx <= 1; dx++ {
			nx := ix + dx
			wx := tbrkhWrapInt(nx, px)

			ox := 0.5 + (tbrkhHash2D(wx, wy, seed^0x3C6EF372)-0.5)*jitter
			oy := 0.5 + (tbrkhHash2D(wx, wy, seed^0xA54FF53A)-0.5)*jitter

			pxPos := float64(nx) + ox
			pyPos := float64(ny) + oy
			ddx := pxPos - x
			ddy := pyPos - y
			dist := math.Sqrt(ddx*ddx + ddy*ddy)

			if dist < best1 {
				best2 = best1
				best1 = dist
				bestID = tbrkhHash2D(wx, wy, seed^0x510E527F)
			} else if dist < best2 {
				best2 = dist
			}
		}
	}

	return best1, best2, best2 - best1, bestID
}

func tbrkhComputeSeamDiff(albedo []tbrkhRGB, w, h int) float64 {
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		a := albedo[y*w]
		b := albedo[y*w+(w-1)]
		sum += (math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)) / 3.0
	}
	for x := 0; x < w; x++ {
		a := albedo[x]
		b := albedo[(h-1)*w+x]
		sum += (math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)) / 3.0
	}
	return sum / float64(w+h)
}

func tbrkhWrapInt(v, period int) int {
	m := v % period
	if m < 0 {
		m += period
	}
	return m
}

func tbrkhHash2D(x, y int, seed uint64) float64 {
	h := uint64(x)*0x9E3779B97F4A7C15 ^ uint64(y)*0xBF58476D1CE4E5B9 ^ seed
	h = (h ^ (h >> 30)) * 0xBF58476D1CE4E5B9
	h = (h ^ (h >> 27)) * 0x94D049BB133111EB
	h = h ^ (h >> 31)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tbrkhClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tbrkhClamp01(v float64) float64 {
	return tbrkhClamp(v, 0, 1)
}

func tbrkhSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tbrkhClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tbrkhLerpRGB(a, b tbrkhRGB, t float64) tbrkhRGB {
	t = tbrkhClamp01(t)
	return tbrkhRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tbrkhToByte(v float64) uint8 {
	return uint8(math.Round(tbrkhClamp01(v) * 255.0))
}

func tbrkhSetGray(img *image.NRGBA, x, y int, v float64) {
	b := tbrkhToByte(v)
	img.SetNRGBA(x, y, color.NRGBA{R: b, G: b, B: b, A: 255})
}

func tbrkhRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
