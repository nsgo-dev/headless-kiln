package texsh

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
	twdshDefaultSize   = 512
	twdshMinSize       = 16
	twdshMaxSize       = 4096
	twdshDefaultStyle  = "weathered"
	twdshDefaultRepeat = 4
	twdshMinRepeat     = 1
	twdshMaxRepeat     = 16
	twdshDefaultWear   = 0.35
	twdshMinWear       = 0.0
	twdshMaxWear       = 1.0
	twdshDefaultSeed   = int64(42)
)

var twdshStyles = []string{"weathered", "tapered-cedar", "scalloped"}

// twdshVariant is the generator kiln gen tex woodshingles ran before it was merged into shingle: these values draw what it drew, with the defaults and ranges it had.
var twdshVariant = clikit.Variant{Command: &clikit.Command{Define: twdshDefine, Out: clikit.OutMaps}, Values: twdshStyles}

type twdshOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type twdshReport struct {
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

type twdshResult struct {
	clikit.Result
	twdshReport
}

type twdshRGB struct {
	r, g, b float64
}

type twdshSample struct {
	albedo    twdshRGB
	height    float64
	roughness float64
	aoBias    float64
}

type twdshMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    twdshReport
}

func twdshDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&styleStr, "style", twdshDefaultStyle, "wood shingle roofing `style` ("+strings.Join(twdshStyles, ", ")+")")
	size := clikit.SizeVar(fs, twdshDefaultSize, twdshMinSize, twdshMaxSize)
	fs.IntVar(&repeat, "repeat", twdshDefaultRepeat, fmt.Sprintf("periodic course `repeat` count per tile (%d..%d)", twdshMinRepeat, twdshMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional base wood `#RRGGBB` hex color tint override")
	fs.Float64Var(&wear, "wear", twdshDefaultWear, fmt.Sprintf("weathering, splits, lichen, and moss `wear` (%g..%g)", twdshMinWear, twdshMaxWear))
	fs.Int64Var(&seed, "seed", twdshDefaultSeed, "deterministic integer `seed` for wood grain, shake width, and moss variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex shingle takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex shingle requires -o <folder or albedo.png>")
		}

		style, err := twdshParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := twdshCheckIntRange("repeat", repeat, twdshMinRepeat, twdshMaxRepeat); err != nil {
			return err
		}
		if err := twdshCheckFloatRange("wear", wear, twdshMinWear, twdshMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := twdshParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := twdshOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := twdshGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := twdshResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texshingle"},
			twdshReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, opts.Width, opts.Height, report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func twdshParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "weathered", "tapered-cedar", "scalloped":
		return v, nil
	default:
		return "", fmt.Errorf("expected weathered, tapered-cedar, or scalloped, got %q", s)
	}
}

func twdshCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func twdshCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func twdshParseHexColor(s string) (twdshRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return twdshRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return twdshRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return twdshRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func twdshGenerateFiles(opts twdshOptions) (twdshReport, error) {
	maps, err := twdshSynthesize(opts)
	if err != nil {
		return twdshReport{}, err
	}

	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return twdshReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(opts.OutDir), err)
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
		if err := twdshWritePNG(item.path, item.img); err != nil {
			return twdshReport{}, err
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

func twdshWritePNG(path string, img *image.NRGBA) error {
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

func twdshSynthesize(opts twdshOptions) (*twdshMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintColor twdshRGB
	if opts.Tint != "" {
		c, err := twdshParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		tintColor = c
		hasTint = true
	}

	seedBase := uint64(opts.Seed)*0x9E3779B97F4A7C15 ^ 0x94D049BB133111EB

	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	aoBiasBuf := make([]float64, total)
	albedoBuf := make([]twdshRGB, total)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	var sumLuma, sumLumaSq, sumHeight, sumRough float64

	for y := 0; y < h; y++ {
		v := float64(y) * invH
		row := y * w
		for x := 0; x < w; x++ {
			u := float64(x) * invW
			var s twdshSample
			switch opts.Style {
			case "weathered":
				s = twdshEvalWeathered(u, v, opts.Repeat, opts.Wear, seedBase, hasTint, tintColor)
			case "tapered-cedar":
				s = twdshEvalCedar(u, v, opts.Repeat, opts.Wear, seedBase, hasTint, tintColor)
			case "scalloped":
				s = twdshEvalScalloped(u, v, opts.Repeat, opts.Wear, seedBase, hasTint, tintColor)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			idx := row + x
			c := twdshRGB{
				r: twdshClamp01(s.albedo.r),
				g: twdshClamp01(s.albedo.g),
				b: twdshClamp01(s.albedo.b),
			}
			hv := twdshClamp01(s.height)
			rv := twdshClamp01(s.roughness)

			albedoBuf[idx] = c
			heightBuf[idx] = hv
			roughBuf[idx] = rv
			aoBiasBuf[idx] = twdshClamp01(s.aoBias)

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
	styleNorm := 4.0
	switch opts.Style {
	case "tapered-cedar":
		styleNorm = 3.4
	case "scalloped":
		styleNorm = 4.5
	}
	// Each axis spans one tile, so a pixel step along it covers 1/w or 1/h of the tile and the slope scales with that side.
	normStrengthX := twdshClamp(styleNorm*(float64(w)/256.0), 1.6, 15.0)
	normStrengthY := twdshClamp(styleNorm*(float64(h)/256.0), 1.6, 15.0)

	aoStep1 := max(1, min(w, h)/64)
	aoStep2 := max(2, min(w, h)/24)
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
				R: twdshToByte(c.r),
				G: twdshToByte(c.g),
				B: twdshToByte(c.b),
				A: 255,
			})

			hv := heightBuf[idx]
			rv := roughBuf[idx]
			twdshSetGray(heightImg, x, y, hv)
			twdshSetGray(roughImg, x, y, rv)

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
				R: twdshToByte(nx*invLen*0.5 + 0.5),
				G: twdshToByte(ny*invLen*0.5 + 0.5),
				B: twdshToByte(nz*invLen*0.5 + 0.5),
				A: 255,
			})

			// Two-ring toroidal horizon occlusion combined with analytical lap/gap AO.
			occ := 0.0
			for _, step := range [2]int{aoStep1, aoStep2} {
				axm := (x - step + w) % w
				axp := (x + step) % w
				aym := (y - step + h) % h
				ayp := (y + step) % h

				ring := (heightBuf[row+axm] + heightBuf[row+axp] +
					heightBuf[aym*w+x] + heightBuf[ayp*w+x] +
					heightBuf[aym*w+axm] + heightBuf[aym*w+axp] +
					heightBuf[ayp*w+axm] + heightBuf[ayp*w+axp]) * 0.125
				if diff := ring - hv; diff > 0 {
					occ += diff
				}
			}

			aoVal := twdshClamp(1.0-occ*1.7-aoBiasBuf[idx]*0.58, 0.12, 1.0)
			sumAO += aoVal
			twdshSetGray(aoImg, x, y, aoVal)
		}
	}

	invN := 1.0 / float64(total)
	meanLuma := sumLuma * invN
	variance := math.Max(0, sumLumaSq*invN-meanLuma*meanLuma)
	seamDiff := twdshComputeSeamDiff(albedoBuf, w, h)

	rep := twdshReport{
		Resolution:     [2]int{w, h},
		Style:          opts.Style,
		Repeat:         opts.Repeat,
		Tint:           opts.Tint,
		Wear:           opts.Wear,
		Seed:           opts.Seed,
		MeanLuminance:  twdshRound4(meanLuma),
		ContrastStdDev: twdshRound4(math.Sqrt(variance)),
		MeanHeight:     twdshRound4(sumHeight * invN),
		MeanRoughness:  twdshRound4(sumRough * invN),
		MeanAO:         twdshRound4(sumAO * invN),
		SeamDiff:       twdshRound4(seamDiff),
	}
	if w == h {
		rep.Size = w
	}

	return &twdshMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    rep,
	}, nil
}

// twdshFindShingleInRow locates a shingle within a staggered periodic course with
// deterministic variable shingle widths.
func twdshFindShingleInRow(u float64, row, cols int, jitter float64, seed uint64) (col int, localU, widthRatio float64) {
	// Stagger odd rows by half a column plus a small deterministic course offset.
	rowOffset := 0.0
	if row&1 == 1 {
		rowOffset = 0.5
	}
	rowOffset += (twdshHash01(row, 19, seed^0x31A5) - 0.5) * 0.28 * jitter

	x := twdshWrap01(u)*float64(cols) + rowOffset
	x = math.Mod(x, float64(cols))
	if x < 0 {
		x += float64(cols)
	}

	baseIdx := int(math.Floor(x)) % cols
	// Evaluate three neighboring column boundaries with periodic jitter so variable
	// shingle widths tile seamlessly around [0, cols).
	boundary := func(i int) float64 {
		im := ((i % cols) + cols) % cols
		j := (twdshHash01(im, row, seed^0x7F4A) - 0.5) * 0.42 * jitter
		return float64(i) + j
	}

	for d := -1; d <= 1; d++ {
		i := baseIdx + d
		left := boundary(i)
		right := boundary(i + 1)
		// Handle wrap-around near 0 / cols.
		tx := x
		if tx < left && i == cols-1 {
			tx += float64(cols)
		} else if tx >= right && i == 0 {
			tx -= float64(cols)
		}
		if tx >= left && tx < right {
			w := math.Max(0.25, right-left)
			return ((i % cols) + cols) % cols, (tx - left) / w, w
		}
	}

	// Fallback if extreme jitter; never reachable with jitter <= 1.
	left := boundary(baseIdx)
	right := boundary(baseIdx + 1)
	w := math.Max(0.25, right-left)
	return baseIdx, twdshClamp01((x - left) / w), w
}

func twdshEvalWoodGrain(u, v float64, cellSeed uint64, rows, cols int, fiberScale, warpAmp float64) (grain, ridge, split float64) {
	// Stretched vertical wood fibers anchored in cell-local coordinates plus subtle
	// periodic domain warp so grain flows longitudinally down each shake.
	su := u*fiberScale + twdshHash01(int(cellSeed&0xFFFF), 3, cellSeed)*13.7
	sv := v*2.6 + twdshHash01(int((cellSeed>>16)&0xFFFF), 7, cellSeed)*11.3

	warp := twdshFBM2D(su*0.35, sv*0.9, 3, cellSeed^0x51C3)
	g1 := twdshFBM2D(su+warp*warpAmp, sv*0.55, 4, cellSeed^0xA217)
	g2 := twdshValueNoise2D(su*2.4+warp*warpAmp*0.6, sv*1.4, cellSeed^0x1E9B)

	// Periodic ring modulation.
	rings := 0.5 + 0.5*math.Sin((su*1.7+warp*3.4)*math.Pi)
	grain = twdshClamp01(0.45*g1 + 0.30*rings + 0.25*g2)

	// Hand-split longitudinal cleavage ridges.
	rRaw := twdshFBM2D(su*0.42, sv*0.28, 3, cellSeed^0xC44D)
	ridge = 1.0 - math.Abs(rRaw*2.0-1.0)

	// Fine vertical dry-check splits (sharp narrow troughs).
	sRaw := twdshValueNoise2D(su*1.35+warp*0.35, sv*0.32, cellSeed^0x9B61)
	split = twdshSmoothstep(0.08, 0.0, math.Abs(sRaw-0.5))
	_ = rows
	_ = cols
	return grain, ridge, split
}

// twdshEvalWeathered synthesizes Hand-Split Weathered Silver-Grey Cedar Shakes.
func twdshEvalWeathered(u, v float64, repeat int, wear float64, seed uint64, hasTint bool, tint twdshRGB) twdshSample {
	rows := repeat * 2
	cols := repeat * 2

	vScaled := twdshWrap01(v) * float64(rows)
	row := int(math.Floor(vScaled)) % rows
	fracV := vScaled - math.Floor(vScaled)

	// Check whether the irregular hand-split butt edge of the row directly above
	// overhangs into the top strip of the current row.
	prevRow := (row - 1 + rows) % rows
	prevCol, prevLU, _ := twdshFindShingleInRow(u, prevRow, cols, 0.92, seed)
	prevHash := twdshCellHash(prevCol, prevRow, seed)
	// Irregular hand-split overhang length (0.04..0.14 of a course height).
	prevButtJitter := 0.04 + 0.07*twdshHash01(prevCol, prevRow, seed^0x6123) +
		0.03*math.Sin(prevLU*math.Pi*3.0+twdshHash01(prevCol, prevRow, seed^0x8821)*6.28)
	prevEdgeNoise := (twdshValueNoise2D(prevLU*5.0, float64(prevRow)*3.7, prevHash^0x441) - 0.5) * 0.035 * (0.4 + 0.6*wear)
	overhang := twdshClamp(prevButtJitter+prevEdgeNoise, 0.015, 0.16)

	var activeRow, activeCol int
	var lu, lv float64
	var cellHash uint64
	var castShadow float64

	if fracV < overhang {
		// Upper shake's split butt overhangs here.
		activeRow = prevRow
		activeCol = prevCol
		lu = prevLU
		lv = 1.0 - (overhang-fracV)/(1.0+overhang)
		cellHash = prevHash
		castShadow = 0.0
	} else {
		activeRow = row
		activeCol, lu, _ = twdshFindShingleInRow(u, row, cols, 0.92, seed)
		// Normalize localV along exposed face below the overhang.
		lv = (fracV - overhang) / math.Max(0.2, 1.0-overhang)
		cellHash = twdshCellHash(activeCol, activeRow, seed)
		// Deep cast shadow directly under the thick hand-split butt lip above.
		castShadow = twdshSmoothstep(0.24, 0.0, fracV-overhang)
	}

	// Vertical side gap between neighboring shakes.
	gapWidth := 0.032 + 0.028*wear
	edgeDist := math.Min(lu, 1.0-lu)
	gapMask := twdshSmoothstep(gapWidth, gapWidth*0.22, edgeDist)
	bevelSide := twdshSmoothstep(0.0, gapWidth*2.4, edgeDist)

	// Bottom butt edge bevel when close to overhang boundary.
	buttProximity := 0.0
	if fracV < overhang {
		buttProximity = twdshSmoothstep(overhang-0.04, overhang, fracV)
	}

	// Per-shake tone, tilt, and thickness variation.
	shakeTone := twdshHash01(activeCol, activeRow, seed^0x1105)
	shakeTilt := (twdshHash01(activeCol, activeRow, seed^0x2209) - 0.5) * 0.11
	shakeThick := 0.86 + 0.24*twdshHash01(activeCol, activeRow, seed^0x330D)

	// Wood grain, hand-split cleavage ridges, and weather checks.
	grain, ridge, split := twdshEvalWoodGrain(lu, lv, cellHash, rows, cols, 7.5, 0.85)
	cupping := 1.0 - 4.0*(lu-0.5)*(lu-0.5) // subtle cross-grain cupping
	cupping *= (0.04 + 0.06*wear)

	// Macro world-space seamless weathering / rain-streaking / sun bleaching.
	macroWeather := twdshPeriodicFBM(u, v, repeat, repeat, 3, seed^0x4A91)
	rainStreak := twdshPeriodicFBM(u, v, repeat*5, repeat, 3, seed^0x5B27)
	lichenNoise := twdshPeriodicFBM(u, v, repeat*6, repeat*6, 3, seed^0x6C83)

	// Height profile: tapered overlap ramp + thick hand-split butt + cleavage ridges - checks - side gaps.
	taperH := (0.24 + 0.56*lv) * shakeThick
	taperH += shakeTilt * (lu - 0.5)
	taperH += (ridge - 0.5) * 0.11
	taperH += (grain - 0.5) * 0.045
	taperH += cupping
	taperH -= split * (0.06 + 0.11*wear) * (0.35 + 0.65*lv)
	taperH *= (0.72 + 0.28*bevelSide)
	taperH -= buttProximity * 0.14
	height := twdshLerp(taperH, 0.05, gapMask)

	// Weathered silver-grey cedar palette.
	silverLight := twdshRGB{0.62, 0.61, 0.58}
	silverMid := twdshRGB{0.46, 0.44, 0.41}
	warmTaupe := twdshRGB{0.44, 0.37, 0.30}
	darkDrift := twdshRGB{0.26, 0.23, 0.20}
	creviceCol := twdshRGB{0.08, 0.07, 0.065}

	// Base wood: slightly warmer cedar heartwood near upper sheltered area, silver-grey on sun-bleached lower face.
	bleachFactor := twdshClamp01(0.28 + 0.48*lv + 0.24*wear + (macroWeather-0.5)*0.28)
	baseWood := twdshLerpRGB(warmTaupe, silverMid, bleachFactor)
	baseWood = twdshLerpRGB(baseWood, silverLight, twdshClamp01((grain*0.55+ridge*0.45)*0.58+shakeTone*0.24-0.18))
	baseWood = twdshLerpRGB(baseWood, darkDrift, twdshClamp01((1.0-grain)*0.35+(1.0-shakeTone)*0.22))

	if hasTint {
		baseWood = twdshApplyTint(baseWood, tint, 0.62)
	}

	// Dark rainwater streaks and weathering grime.
	stain := twdshSmoothstep(0.56, 0.85, rainStreak) * (0.18 + 0.42*wear) * (0.3 + 0.7*lv)
	baseWood = twdshLerpRGB(baseWood, twdshRGB{0.19, 0.17, 0.15}, stain)

	// Dry split check darkening.
	checkDark := split * (0.35 + 0.45*wear) * (0.3 + 0.7*lv)
	baseWood = twdshLerpRGB(baseWood, creviceCol, checkDark*0.75)

	// Subtle pale sage-grey crustose lichen flecks on high wear.
	lichenMask := twdshSmoothstep(0.76-0.14*wear, 0.88-0.10*wear, lichenNoise) * wear * (1.0 - gapMask) * (0.25 + 0.75*lv)
	lichenCol := twdshRGB{0.56, 0.59, 0.47}
	baseWood = twdshLerpRGB(baseWood, lichenCol, lichenMask*0.65)

	// Cast shadow directly beneath overhanging butt edge and inside vertical gaps.
	albedo := twdshLerpRGB(baseWood, creviceCol, castShadow*0.58)
	albedo = twdshLerpRGB(albedo, creviceCol, gapMask*0.90)

	// Roughness: fibrous dry weathered wood (0.76..0.95), slightly higher in lichen and checks.
	rough := 0.78 + 0.08*(1.0-grain) + 0.06*wear + 0.05*lichenMask + 0.04*checkDark
	rough = twdshLerp(rough, 0.94, gapMask)
	rough = twdshClamp(rough, 0.62, 0.97)

	aoBias := twdshClamp01(gapMask*0.88 + castShadow*0.68 + checkDark*0.42 + buttProximity*0.22)

	return twdshSample{
		albedo:    albedo,
		height:    twdshClamp01(height),
		roughness: rough,
		aoBias:    aoBias,
	}
}

// twdshEvalCedar synthesizes Warm Honey Red-Cedar Tapered Roof Shingles.
func twdshEvalCedar(u, v float64, repeat int, wear float64, seed uint64, hasTint bool, tint twdshRGB) twdshSample {
	rows := repeat * 2
	cols := repeat * 2

	vScaled := twdshWrap01(v) * float64(rows)
	row := int(math.Floor(vScaled)) % rows
	fracV := vScaled - math.Floor(vScaled)

	// Crisp milled tapered shingles have only a tiny natural butt variation.
	prevRow := (row - 1 + rows) % rows
	prevCol, prevLU, _ := twdshFindShingleInRow(u, prevRow, cols, 0.45, seed)
	prevHash := twdshCellHash(prevCol, prevRow, seed)
	overhang := 0.02 + 0.025*twdshHash01(prevCol, prevRow, seed^0x5511)

	var activeRow, activeCol int
	var lu, lv float64
	var cellHash uint64
	var castShadow float64

	if fracV < overhang {
		activeRow = prevRow
		activeCol = prevCol
		lu = prevLU
		lv = 1.0 - (overhang-fracV)/(1.0+overhang)
		cellHash = prevHash
		castShadow = 0.0
	} else {
		activeRow = row
		activeCol, lu, _ = twdshFindShingleInRow(u, row, cols, 0.45, seed)
		lv = (fracV - overhang) / math.Max(0.2, 1.0-overhang)
		cellHash = twdshCellHash(activeCol, activeRow, seed)
		castShadow = twdshSmoothstep(0.20, 0.0, fracV-overhang)
	}

	// Crisp milled side seam.
	gapWidth := 0.022 + 0.015*wear
	edgeDist := math.Min(lu, 1.0-lu)
	gapMask := twdshSmoothstep(gapWidth, gapWidth*0.20, edgeDist)
	bevelSide := twdshSmoothstep(0.0, gapWidth*2.0, edgeDist)

	buttEdge := 0.0
	if fracV < overhang {
		buttEdge = twdshSmoothstep(overhang-0.025, overhang, fracV)
	}

	// Per-shingle western red cedar heartwood/sapwood variation.
	tone := twdshHash01(activeCol, activeRow, seed^0x2341)
	warmth := twdshHash01(activeCol, activeRow, seed^0x4567)
	thick := 0.90 + 0.16*twdshHash01(activeCol, activeRow, seed^0x6789)

	// Tight straight cedar grain with delicate growth rings.
	grain, _, split := twdshEvalWoodGrain(lu, lv, cellHash, rows, cols, 10.5, 0.35)
	// Subtle milled saw-kerf cross-grain texture.
	sawMicro := 0.5 + 0.5*math.Sin((lv*38.0+twdshValueNoise2D(lu*4.0, lv*18.0, cellHash^0x881)*1.4)*math.Pi)

	// Macro seamless patina and subtle sun-warmth variation.
	macroTone := twdshPeriodicFBM(u, v, repeat, repeat, 3, seed^0x7719)
	rainDark := twdshPeriodicFBM(u, v, repeat*4, repeat, 3, seed^0x9931)

	// Clean linear tapered slope from thin upper under-lap to thick lower butt.
	taperH := (0.20 + 0.64*lv) * thick
	taperH += (grain - 0.5) * 0.032
	taperH += (sawMicro - 0.5) * 0.010
	taperH -= split * (0.025 + 0.085*wear) * (0.3 + 0.7*lv)
	taperH *= (0.78 + 0.22*bevelSide)
	taperH -= buttEdge * 0.12
	height := twdshLerp(taperH, 0.06, gapMask)

	// Warm honey / western red cedar palette.
	honeyGold := twdshRGB{0.73, 0.48, 0.24}
	redCedar := twdshRGB{0.58, 0.31, 0.16}
	cinnamon := twdshRGB{0.46, 0.24, 0.13}
	sapwood := twdshRGB{0.79, 0.59, 0.34}
	agedTip := twdshRGB{0.48, 0.39, 0.31}
	creviceCol := twdshRGB{0.10, 0.06, 0.04}

	baseWood := twdshLerpRGB(cinnamon, redCedar, tone)
	baseWood = twdshLerpRGB(baseWood, honeyGold, twdshClamp01(warmth*0.65+grain*0.35-0.12))
	baseWood = twdshLerpRGB(baseWood, sapwood, twdshSmoothstep(0.68, 0.92, grain)*0.32)
	baseWood = twdshLerpRGB(baseWood, cinnamon, twdshClamp01((1.0-macroTone)*0.22))

	if hasTint {
		baseWood = twdshApplyTint(baseWood, tint, 0.65)
	}

	// Wear gently silvers and darkens exposed lower butt tips and adds hairline checks.
	tipWeather := twdshSmoothstep(0.55, 1.0, lv) * wear * 0.45
	baseWood = twdshLerpRGB(baseWood, agedTip, tipWeather)
	dripStain := twdshSmoothstep(0.62, 0.88, rainDark) * wear * 0.32 * lv
	baseWood = twdshLerpRGB(baseWood, twdshRGB{0.24, 0.15, 0.10}, dripStain)
	checkMask := split * wear * 0.75 * (0.35 + 0.65*lv)
	baseWood = twdshLerpRGB(baseWood, creviceCol, checkMask*0.7)

	albedo := twdshLerpRGB(baseWood, creviceCol, castShadow*0.55)
	albedo = twdshLerpRGB(albedo, creviceCol, gapMask*0.88)

	// Satin-matte cedar timber roughness (0.56..0.82), rougher on weathered butt tips and seams.
	rough := 0.60 + 0.11*(1.0-grain) + 0.08*tipWeather + 0.06*wear + 0.04*sawMicro
	rough = twdshLerp(rough, 0.90, gapMask)
	rough = twdshClamp(rough, 0.48, 0.94)

	aoBias := twdshClamp01(gapMask*0.84 + castShadow*0.64 + checkMask*0.35 + buttEdge*0.18)

	return twdshSample{
		albedo:    albedo,
		height:    twdshClamp01(height),
		roughness: rough,
		aoBias:    aoBias,
	}
}

// twdshEvalScalloped synthesizes Moss-Crested Fantasy Cottage Scalloped Fish-Scale Wood Shingles.
func twdshEvalScalloped(u, v float64, repeat int, wear float64, seed uint64, hasTint bool, tint twdshRGB) twdshSample {
	rows := repeat * 2
	cols := repeat * 2

	vScaled := twdshWrap01(v) * float64(rows)
	row := int(math.Floor(vScaled)) % rows
	fracV := vScaled - math.Floor(vScaled)

	// Evaluate the overlapping scalloped course directly above (half-column staggered).
	// Each fish-scale's rounded lower lobe projects downward into the upper half of
	// the course below: yProfile(lu) = 0.48 * sqrt(max(0, 1 - (2*lu - 1)^2)).
	prevRow := (row - 1 + rows) % rows
	prevCol, prevLU, _ := twdshFindShingleInRow(u, prevRow, cols, 0.18, seed)
	prevHash := twdshCellHash(prevCol, prevRow, seed)

	dxPrev := 2.0*prevLU - 1.0
	// Gentle Gothic-cottage fish-scale curve (semicircle with subtle hand-carved wobble).
	wobblePrev := (twdshValueNoise2D(prevLU*4.0, float64(prevRow)*2.3, prevHash^0x309) - 0.5) * 0.035
	prevArc := 0.46*math.Sqrt(math.Max(0.0, 1.0-dxPrev*dxPrev)) + wobblePrev
	prevArc = math.Max(0.02, prevArc)

	var activeRow, activeCol int
	var lu, lv, edgeArcDist float64
	var cellHash uint64
	var castShadow float64

	if fracV < prevArc {
		// Point lies on the rounded scalloped lower lobe of the upper course.
		activeRow = prevRow
		activeCol = prevCol
		lu = prevLU
		lv = 0.55 + 0.45*(fracV/math.Max(0.05, prevArc))
		edgeArcDist = prevArc - fracV
		cellHash = prevHash
		castShadow = 0.0
	} else {
		// Point lies on the exposed body of the current course below the scallop shadow.
		activeRow = row
		activeCol, lu, _ = twdshFindShingleInRow(u, row, cols, 0.18, seed)
		cellHash = twdshCellHash(activeCol, activeRow, seed)
		dxCur := 2.0*lu - 1.0
		wobbleCur := (twdshValueNoise2D(lu*4.0, float64(row)*2.3, cellHash^0x309) - 0.5) * 0.035
		curArc := 0.46*math.Sqrt(math.Max(0.0, 1.0-dxCur*dxCur)) + wobbleCur
		curArc = math.Max(0.02, curArc)

		lv = twdshClamp01((fracV - prevArc) / math.Max(0.25, 1.0-prevArc+curArc))
		edgeArcDist = (1.0 - fracV) + curArc
		// Deep shadow pocket tucked under the curved scallop rim above.
		castShadow = twdshSmoothstep(0.26, 0.0, fracV-prevArc)
	}

	// Vertical seam between adjacent fish-scales in the same course.
	gapWidth := 0.026 + 0.016*wear
	sideDist := math.Min(lu, 1.0-lu)
	gapMask := twdshSmoothstep(gapWidth, gapWidth*0.22, sideDist)
	bevelSide := twdshSmoothstep(0.0, gapWidth*2.2, sideDist)

	// Carved chamfer along the curved lower scallop rim.
	rimChamfer := twdshSmoothstep(0.0, 0.075, edgeArcDist)

	// Per-shingle aged cottage oak / chestnut tone and slight thickness relief.
	tone := twdshHash01(activeCol, activeRow, seed^0x1A2B)
	thick := 0.88 + 0.22*twdshHash01(activeCol, activeRow, seed^0x3C4D)
	grain, ridge, split := twdshEvalWoodGrain(lu, lv, cellHash, rows, cols, 8.5, 0.65)

	// Seamless macro moss colony distribution favoring shaded overlap valleys and crests.
	mossMacro := twdshPeriodicFBM(u, v, repeat*2, repeat*2, 4, seed^0x7E15)
	mossMicro := twdshPeriodicFBM(u, v, repeat*8, repeat*8, 3, seed^0x8F29)
	mossDetail := 0.62*mossMacro + 0.38*mossMicro

	// Moss thrives in damp overlap shadow valleys (castShadow) and along weathered lower rims.
	mossAffinity := 0.52*castShadow + 0.34*twdshSmoothstep(0.14, 0.0, edgeArcDist) + 0.14
	mossThresh := 0.68 - 0.34*wear - 0.26*mossAffinity
	mossMask := twdshSmoothstep(mossThresh, mossThresh+0.18, mossDetail) * (0.28 + 0.72*wear) * (1.0 - gapMask*0.45)

	// Height: domed fish-scale crown + tapered slope + carved rim chamfer + plush moss cushion.
	crown := (1.0 - (2.0*lu-1.0)*(2.0*lu-1.0)) * 0.08
	taperH := (0.24 + 0.56*lv + crown) * thick
	taperH += (ridge - 0.5) * 0.055
	taperH += (grain - 0.5) * 0.036
	taperH -= split * (0.04 + 0.07*wear)
	taperH *= (0.72 + 0.28*bevelSide)
	taperH *= (0.76 + 0.24*rimChamfer)
	// Moss adds soft tufted pillow height on top of the shingle/crevice.
	taperH += mossMask * (0.05 + 0.07*mossMicro)
	height := twdshLerp(taperH, 0.06, gapMask*(1.0-mossMask*0.5))

	// Fantasy cottage aged chestnut / weathered oak wood palette.
	chestnutLight := twdshRGB{0.47, 0.34, 0.23}
	agedOak := twdshRGB{0.35, 0.26, 0.19}
	darkWalnut := twdshRGB{0.23, 0.17, 0.13}
	silverHint := twdshRGB{0.44, 0.41, 0.36}
	creviceCol := twdshRGB{0.07, 0.06, 0.05}

	baseWood := twdshLerpRGB(darkWalnut, agedOak, tone)
	baseWood = twdshLerpRGB(baseWood, chestnutLight, twdshClamp01(grain*0.60+ridge*0.25-0.12))
	baseWood = twdshLerpRGB(baseWood, silverHint, twdshSmoothstep(0.65, 1.0, lv)*wear*0.28)

	if hasTint {
		baseWood = twdshApplyTint(baseWood, tint, 0.60)
	}

	// Velvety emerald & olive moss cushions.
	mossDark := twdshRGB{0.14, 0.25, 0.09}
	mossBright := twdshRGB{0.29, 0.44, 0.15}
	mossTip := twdshRGB{0.42, 0.51, 0.20}
	mossCol := twdshLerpRGB(mossDark, mossBright, twdshClamp01(mossMicro*1.15))
	mossCol = twdshLerpRGB(mossCol, mossTip, twdshSmoothstep(0.62, 0.90, mossMicro)*0.55)

	// Blend wood -> shadow -> moss so moss catches light on damp overlap crests.
	albedo := twdshLerpRGB(baseWood, creviceCol, castShadow*0.56)
	albedo = twdshLerpRGB(albedo, creviceCol, gapMask*0.86)
	albedo = twdshLerpRGB(albedo, mossCol, twdshClamp01(mossMask*0.92))

	// Roughness: aged timber (0.68..0.84) contrasting with ultra-matte velvety moss (0.88..0.96).
	roughWood := 0.70 + 0.10*(1.0-grain) + 0.06*wear
	rough := twdshLerp(roughWood, 0.92+0.04*(1.0-mossMicro), mossMask)
	rough = twdshLerp(rough, 0.94, gapMask*(1.0-mossMask))
	rough = twdshClamp(rough, 0.58, 0.97)

	aoBias := twdshClamp01(gapMask*0.85 + castShadow*0.72 + (1.0-rimChamfer)*0.24 - mossMask*0.18)

	return twdshSample{
		albedo:    albedo,
		height:    twdshClamp01(height),
		roughness: rough,
		aoBias:    aoBias,
	}
}

func twdshApplyTint(base, tint twdshRGB, strength float64) twdshRGB {
	baseLuma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := math.Max(0.08, 0.2126*tint.r+0.7152*tint.g+0.0722*tint.b)
	scale := baseLuma / tintLuma
	recolored := twdshRGB{
		r: twdshClamp01(tint.r * scale),
		g: twdshClamp01(tint.g * scale),
		b: twdshClamp01(tint.b * scale),
	}
	return twdshLerpRGB(base, recolored, strength)
}

// --- Deterministic periodic noise and math helpers ---

func twdshSplitMix64(x uint64) uint64 {
	x += 0x9E3779B97F4A7C15
	x = (x ^ (x >> 30)) * 0xBF58476D1CE4E5B9
	x = (x ^ (x >> 27)) * 0x94D049BB133111EB
	return x ^ (x >> 31)
}

func twdshCellHash(ix, iy int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(ix)) * 0xD6E8FEB86659FD93) ^ (uint64(uint32(iy)) * 0xA5A3564E27F8862D)
	return twdshSplitMix64(h)
}

func twdshHash01(ix, iy int, seed uint64) float64 {
	h := twdshCellHash(ix, iy, seed)
	return float64(h>>11) * (1.0 / (1 << 53))
}

func twdshFade(t float64) float64 {
	return t * t * t * (t*(t*6.0-15.0) + 10.0)
}

func twdshValueNoise2D(x, y float64, seed uint64) float64 {
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	fx := twdshFade(x - float64(x0))
	fy := twdshFade(y - float64(y0))

	v00 := twdshHash01(x0, y0, seed)
	v10 := twdshHash01(x0+1, y0, seed)
	v01 := twdshHash01(x0, y0+1, seed)
	v11 := twdshHash01(x0+1, y0+1, seed)

	return twdshLerp(twdshLerp(v00, v10, fx), twdshLerp(v01, v11, fx), fy)
}

func twdshFBM2D(x, y float64, octaves int, seed uint64) float64 {
	var sum, amp, norm float64
	amp = 0.5
	freq := 1.0
	for i := 0; i < octaves; i++ {
		sum += amp * twdshValueNoise2D(x*freq, y*freq, seed+uint64(i)*0x9E3779B9)
		norm += amp
		amp *= 0.5
		freq *= 2.0
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func twdshPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := twdshWrap01(u) * float64(px)
	y := twdshWrap01(v) * float64(py)
	x0 := int(math.Floor(x)) % px
	y0 := int(math.Floor(y)) % py
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py
	fx := twdshFade(x - math.Floor(x))
	fy := twdshFade(y - math.Floor(y))

	v00 := twdshHash01(x0, y0, seed)
	v10 := twdshHash01(x1, y0, seed)
	v01 := twdshHash01(x0, y1, seed)
	v11 := twdshHash01(x1, y1, seed)

	return twdshLerp(twdshLerp(v00, v10, fx), twdshLerp(v01, v11, fx), fy)
}

func twdshPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, amp, norm float64
	amp = 0.5
	cx, cy := px, py
	for i := 0; i < octaves; i++ {
		sum += amp * twdshPeriodicNoise(u, v, cx, cy, seed+uint64(i)*0x6C8E9CF5)
		norm += amp
		amp *= 0.5
		cx *= 2
		cy *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func twdshComputeSeamDiff(buf []twdshRGB, w, h int) float64 {
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		a := buf[y*w]
		b := buf[y*w+(w-1)]
		sum += (math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)) / 3.0
	}
	for x := 0; x < w; x++ {
		a := buf[x]
		b := buf[(h-1)*w+x]
		sum += (math.Abs(a.r-b.r) + math.Abs(a.g-b.g) + math.Abs(a.b-b.b)) / 3.0
	}
	return sum / float64(w+h)
}

func twdshWrap01(v float64) float64 {
	v = math.Mod(v, 1.0)
	if v < 0 {
		v += 1.0
	}
	return v
}

func twdshLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func twdshLerpRGB(a, b twdshRGB, t float64) twdshRGB {
	t = twdshClamp01(t)
	return twdshRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func twdshSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := twdshClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func twdshClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func twdshClamp01(v float64) float64 {
	return twdshClamp(v, 0.0, 1.0)
}

func twdshToByte(v float64) uint8 {
	return uint8(math.Round(twdshClamp01(v) * 255.0))
}

func twdshSetGray(img *image.NRGBA, x, y int, v float64) {
	b := twdshToByte(v)
	img.SetNRGBA(x, y, color.NRGBA{R: b, G: b, B: b, A: 255})
}

func twdshRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}
