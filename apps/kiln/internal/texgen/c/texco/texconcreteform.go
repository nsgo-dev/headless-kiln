package texco

import (
	"flag"
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	tcnfmDefaultSize   = 512
	tcnfmMinSize       = 16
	tcnfmMaxSize       = 4096
	tcnfmDefaultStyle  = "board"
	tcnfmDefaultRepeat = 3
	tcnfmMinRepeat     = 1
	tcnfmMaxRepeat     = 32
	tcnfmDefaultWear   = 0.3
	tcnfmMinWear       = 0.0
	tcnfmMaxWear       = 1.0
	tcnfmDefaultSeed   = int64(42)
)

var tcnfmStyles = []string{"board", "brutalist", "ribbed"}

var TexconcreteformCommand = &clikit.Command{
	Name:    "texconcreteform",
	Summary: "Synthesize seamless procedural architectural formwork concrete PBR texture sets (board, brutalist, ribbed)",
	Define:  tcnfmDefine,
}

type tcnfmOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tcnfmReport struct {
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
	MeanHeight       float64 `json:"meanHeight"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcnfmResult struct {
	clikit.Result
	tcnfmReport
}

type tcnfmRGB struct {
	r, g, b float64
}

type tcnfmMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tcnfmReport
}

func tcnfmDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for albedo.png, normal.png, roughness.png, ao.png, and height.png (required)")
	fs.StringVar(&styleStr, "style", tcnfmDefaultStyle, "formwork concrete `style` ("+strings.Join(tcnfmStyles, ", ")+")")
	size := clikit.SizeVar(fs, tcnfmDefaultSize, tcnfmMinSize, tcnfmMaxSize)
	fs.IntVar(&repeat, "repeat", tcnfmDefaultRepeat, fmt.Sprintf("formwork pattern `repeat` count per tile (%d..%d)", tcnfmMinRepeat, tcnfmMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex color override for concrete tint")
	fs.Float64Var(&wear, "wear", tcnfmDefaultWear, fmt.Sprintf("weathering, chipping, and streaking `intensity` (%g..%g)", tcnfmMinWear, tcnfmMaxWear))
	fs.Int64Var(&seed, "seed", tcnfmDefaultSeed, "deterministic integer `seed` for concrete grain and weathering")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex concreteform takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex concreteform requires -o <directory>")
		}

		style, err := tcnfmParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tcnfmCheckIntRange("repeat", repeat, tcnfmMinRepeat, tcnfmMaxRepeat); err != nil {
			return err
		}
		if err := tcnfmCheckFloatRange("wear", wear, tcnfmMinWear, tcnfmMaxWear); err != nil {
			return err
		}
		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tcnfmParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tcnfmOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tcnfmGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tcnfmResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texconcreteform"},
			tcnfmReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcnfmParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	for _, candidate := range tcnfmStyles {
		if v == candidate {
			return v, nil
		}
	}
	return "", fmt.Errorf("expected %s, got %q", strings.Join(tcnfmStyles, ", "), s)
}

func tcnfmCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tcnfmCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tcnfmParseHexColor(s string) (tcnfmRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tcnfmRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tcnfmRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return tcnfmRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func tcnfmGenerateFiles(opts tcnfmOptions) (tcnfmReport, error) {
	maps, err := tcnfmSynthesize(opts)
	if err != nil {
		return tcnfmReport{}, err
	}

	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return tcnfmReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	albedoPath := filepath.Join(opts.OutDir, "albedo.png")
	normalPath := filepath.Join(opts.OutDir, "normal.png")
	roughnessPath := filepath.Join(opts.OutDir, "roughness.png")
	aoPath := filepath.Join(opts.OutDir, "ao.png")
	heightPath := filepath.Join(opts.OutDir, "height.png")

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
	for _, f := range files {
		if err := tcnfmWritePNG(f.path, f.img); err != nil {
			return tcnfmReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = opts.OutDir
	rep.Albedo = albedoPath
	rep.Normal = normalPath
	rep.Roughness = roughnessPath
	rep.AO = aoPath
	rep.Height = heightPath
	return rep, nil
}

func tcnfmWritePNG(path string, img image.Image) error {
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

func tcnfmSynthesize(opts tcnfmOptions) (*tcnfmMaps, error) {
	w, h := opts.Width, opts.Height
	total := w * h

	hasTint := false
	var tintColor tcnfmRGB
	if opts.Tint != "" {
		c, err := tcnfmParseHexColor(opts.Tint)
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
	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))

	var (
		sumLuma   float64
		sumHeight float64
		sumRough  float64
	)

	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		rowOff := y * w
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			idx := rowOff + x

			var col tcnfmRGB
			var hVal, rVal, aoBias float64

			switch opts.Style {
			case "board":
				col, hVal, rVal, aoBias = tcnfmEvalBoard(u, v, opts.Repeat, opts.Wear, seedBase)
			case "brutalist":
				col, hVal, rVal, aoBias = tcnfmEvalBrutalist(u, v, opts.Repeat, opts.Wear, seedBase)
			case "ribbed":
				col, hVal, rVal, aoBias = tcnfmEvalRibbed(u, v, opts.Repeat, opts.Wear, seedBase)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			if hasTint {
				col = tcnfmApplyTint(col, tintColor)
			}

			col.r = tcnfmClamp01(col.r)
			col.g = tcnfmClamp01(col.g)
			col.b = tcnfmClamp01(col.b)
			hVal = tcnfmClamp01(hVal)
			rVal = tcnfmClamp01(rVal)
			aoBias = tcnfmClamp01(aoBias)

			heightBuf[idx] = hVal
			roughBuf[idx] = rVal
			aoBiasBuf[idx] = aoBias

			pixOff := albedoImg.PixOffset(x, y)
			albedoImg.Pix[pixOff+0] = tcnfmFloatToByte(col.r)
			albedoImg.Pix[pixOff+1] = tcnfmFloatToByte(col.g)
			albedoImg.Pix[pixOff+2] = tcnfmFloatToByte(col.b)
			albedoImg.Pix[pixOff+3] = 255

			luma := 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumLuma += luma
			sumHeight += hVal
			sumRough += rVal
		}
	}

	normalStrength := 2.8
	switch opts.Style {
	case "brutalist":
		normalStrength = 2.4
	case "ribbed":
		normalStrength = 4.2
	}
	normalImg := tcnfmBuildNormalMap(heightBuf, w, h, normalStrength)
	aoImg, meanAO := tcnfmBuildAOMap(heightBuf, aoBiasBuf, w, h)
	roughImg := tcnfmBuildGrayMap(roughBuf, w, h)
	heightImg := tcnfmBuildGrayMap(heightBuf, w, h)

	invTotal := 1.0 / float64(total)
	seamDiff := tcnfmSeamlessEdgeDiff(albedoImg)

	rep := tcnfmReport{
		Resolution:       [2]int{w, h},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           meanAO,
		MeanHeight:       sumHeight * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
	if w == h {
		rep.Size = w
	}

	return &tcnfmMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    rep,
	}, nil
}

// tcnfmEvalBoard evaluates raw poured concrete cast against rough-sawn horizontal timber planks:
// wood-grain impressions, raised mortar-bleed ridges between boards, air-pocket bug holes, and matte mineral roughness.
func tcnfmEvalBoard(u, v float64, repeat int, wear float64, seed uint64) (tcnfmRGB, float64, float64, float64) {
	numBoards := repeat * 3
	if numBoards < 3 {
		numBoards = 3
	}
	boardF := v * float64(numBoards)
	boardIdx := int(math.Floor(boardF)) % numBoards
	if boardIdx < 0 {
		boardIdx += numBoards
	}
	localV := boardF - math.Floor(boardF)

	// Per-plank deterministic parameters.
	plankHashA := tcnfmHash1D(boardIdx, seed^0x11A5)
	plankHashB := tcnfmHash1D(boardIdx, seed^0x22B7)
	plankHashC := tcnfmHash1D(boardIdx, seed^0x33C9)

	// Staggered vertical plank butt joints (integer repeat ensures horizontal seamlessness).
	stagger := plankHashA
	jointU := math.Mod(u*float64(repeat)+stagger, 1.0)
	if jointU < 0 {
		jointU += 1.0
	}
	plankCol := int(math.Floor(u*float64(repeat)+stagger)) % repeat
	if plankCol < 0 {
		plankCol += repeat
	}
	cellTone := tcnfmHash2D(plankCol, boardIdx, seed^0x44DB)
	cellElev := tcnfmHash2D(plankCol, boardIdx, seed^0x55ED)

	// Slight plank face tilt and step depth between adjacent boards.
	plankStep := (cellElev - 0.5) * 0.08
	plankTilt := (plankHashB - 0.5) * 0.03 * (localV - 0.5)

	// Wood-grain impression embossed into poured concrete: elongated horizontal periodic FBM + cathedral waves.
	warp := (tcnfmPeriodicFBM(u, v, repeat*2, numBoards, 3, seed^0x6611) - 0.5) * 0.35
	grainFreqY := numBoards * 6
	grainBase := tcnfmPeriodicFBM(u, v+warp*0.04, repeat*2, grainFreqY, 4, seed^0x7722)
	ringWave := 0.5 + 0.5*math.Sin((localV*(3.5+plankHashC*3.0)+warp*2.2)*2.0*math.Pi)
	woodGrain := 0.65*grainBase + 0.35*ringWave
	fineFibers := tcnfmPeriodicValueNoise(u*float64(repeat*6), v*float64(numBoards*18), repeat*6, numBoards*18, seed^0x8833)
	grainRelief := (woodGrain-0.5)*0.11 + (fineFibers-0.5)*0.035

	// Raised mortar-bleed ridges between horizontal boards (concrete seeping into board gaps).
	distHSeam := math.Min(localV, 1.0-localV)
	seamNoise := tcnfmPeriodicFBM(u, v, repeat*8, numBoards*2, 3, seed^0x9944)
	bleedWidth := 0.042 + 0.018*seamNoise
	bleedMask := 1.0 - tcnfmSmoothstep(0.0, bleedWidth, distHSeam)
	// Chipping breaks along the mortar fin increase with wear.
	chipNoise := tcnfmPeriodicFBM(u, v, repeat*12, numBoards*4, 3, seed^0xAA55)
	finChip := tcnfmSmoothstep(0.58-wear*0.28, 0.78-wear*0.18, chipNoise)
	bleedRidge := bleedMask * (1.0 - 0.75*finChip) * (0.14 + 0.06*seamNoise)

	// Subtle vertical butt-joint seam / minor mortar fin.
	distVSeam := math.Min(jointU, 1.0-jointU)
	vSeamMask := 1.0 - tcnfmSmoothstep(0.0, 0.016, distVSeam)
	vRidge := vSeamMask * 0.065 * (1.0 - 0.5*finChip)

	// Air-pocket bug holes (entrapped air bubbles against timber formwork).
	bugDensity := 0.24 + 0.22*wear
	bugSmall := tcnfmPeriodicBugHoles(u, v, repeat*14, numBoards*5, bugDensity, seed^0xBB66)
	bugMed := tcnfmPeriodicBugHoles(u, v, repeat*7, numBoards*3, 0.14+0.14*wear, seed^0xCC77)
	bugHole := math.Max(bugSmall*0.75, bugMed)

	// Macro mineral mottling & fine sand aggregate micro-texture.
	macroMottle := tcnfmPeriodicFBM(u, v, repeat, repeat, 4, seed^0xDD88)
	microSand := tcnfmPeriodicFBM(u, v, repeat*16, repeat*16, 3, seed^0xEE99)

	// Subtle vertical moisture staining beneath board ledges when worn.
	dampStreak := tcnfmPeriodicFBM(u, v, repeat*6, repeat*2, 3, seed^0xFF01)
	ledgeDamp := (1.0 - tcnfmSmoothstep(0.0, 0.45, localV)) * dampStreak * wear * 0.35

	// Combine height.
	h := 0.54 + plankStep + plankTilt + grainRelief + bleedRidge + vRidge - bugHole*0.28 + (microSand-0.5)*0.035 - finChip*bleedMask*0.06
	h = tcnfmClamp01(h)

	// Albedo: raw warm-neutral poured concrete.
	baseCol := tcnfmRGB{0.61, 0.60, 0.575}
	// Per-board cement batch tinting.
	toneShift := (cellTone - 0.5) * 0.08
	mottleShift := (macroMottle - 0.5) * 0.10
	grainShade := (woodGrain - 0.5) * 0.075
	col := tcnfmRGB{
		r: baseCol.r + toneShift + mottleShift + grainShade,
		g: baseCol.g + toneShift*0.98 + mottleShift*0.97 + grainShade*0.95,
		b: baseCol.b + toneShift*0.92 + mottleShift*0.92 + grainShade*0.88,
	}

	// Pale cement laitance on raised mortar-bleed ridges.
	laitance := tcnfmClamp01((bleedRidge+vRidge)*4.2) * 0.12
	col = tcnfmLerpRGB(col, tcnfmRGB{0.76, 0.75, 0.72}, laitance)

	// Darken air-pocket bug holes and board-seam undercuts.
	col = tcnfmLerpRGB(col, tcnfmRGB{0.26, 0.255, 0.245}, tcnfmClamp01(bugHole*0.82))

	// Weathering: damp mineral streaks + subtle pale efflorescence patches.
	efflNoise := tcnfmPeriodicFBM(u, v, repeat*3, repeat*3, 3, seed^0x1234)
	efflMask := tcnfmSmoothstep(0.68, 0.88, efflNoise) * wear * 0.28
	col = tcnfmLerpRGB(col, tcnfmRGB{0.34, 0.345, 0.33}, tcnfmClamp01(ledgeDamp))
	col = tcnfmLerpRGB(col, tcnfmRGB{0.78, 0.775, 0.75}, efflMask)

	// Matte mineral roughness.
	rough := 0.80 + (microSand-0.5)*0.09 + (1.0-woodGrain)*0.05 + bugHole*0.12 + wear*0.05 - laitance*0.15
	rough = tcnfmClamp(rough, 0.64, 0.97)

	// Analytic AO bias: bug holes, seam undercuts, deep wood grain.
	aoBias := 1.0 - bugHole*0.58 - bleedMask*0.14*(1.0-tcnfmClamp01(bleedRidge*6.0)) - (1.0-woodGrain)*0.08 - vSeamMask*0.12
	aoBias = tcnfmClamp(aoBias, 0.25, 1.0)

	return col, h, rough, aoBias
}

// tcnfmEvalBrutalist evaluates smooth cast-in-place architectural concrete panels divided by
// crisp recessed formwork seams and symmetric rows of recessed circular snap-tie cone holes
// with subtle vertical rain-streaking.
func tcnfmEvalBrutalist(u, v float64, repeat int, wear float64, seed uint64) (tcnfmRGB, float64, float64, float64) {
	cols := repeat
	rows := repeat
	panelUF := u * float64(cols)
	panelVF := v * float64(rows)
	colIdx := int(math.Floor(panelUF)) % cols
	if colIdx < 0 {
		colIdx += cols
	}
	rowIdx := int(math.Floor(panelVF)) % rows
	if rowIdx < 0 {
		rowIdx += rows
	}
	lu := panelUF - math.Floor(panelUF)
	lv := panelVF - math.Floor(panelVF)

	panelHashA := tcnfmHash2D(colIdx, rowIdx, seed^0x2135)
	panelHashB := tcnfmHash2D(colIdx, rowIdx, seed^0x3246)

	// Crisp recessed V-groove / chamfered formwork panel seams.
	seamW := 0.018
	distEdgeU := math.Min(lu, 1.0-lu)
	distEdgeV := math.Min(lv, 1.0-lv)
	distEdge := math.Min(distEdgeU, distEdgeV)
	seamProfile := 1.0 - tcnfmSmoothstep(0.0, seamW, distEdge)
	// Slight edge spalling/chipping along seams when wear > 0.
	spallNoise := tcnfmPeriodicFBM(u, v, repeat*10, repeat*10, 3, seed^0x4357)
	spallMask := (1.0 - tcnfmSmoothstep(seamW, seamW*2.6, distEdge)) * tcnfmSmoothstep(0.64-wear*0.22, 0.82-wear*0.12, spallNoise) * wear

	// Symmetric 2x3 grid of circular snap-tie cone holes per panel.
	tieX := []float64{0.20, 0.50, 0.80}
	tieY := []float64{0.28, 0.72}
	coneRadius := 0.044
	innerPlugRadius := 0.020

	var tieDepth float64
	var tieRim float64
	var tieRain float64

	streakNoise := tcnfmPeriodicFBM(u, v, repeat*16, repeat*2, 3, seed^0x5468)
	for _, cy := range tieY {
		for _, cx := range tieX {
			du := lu - cx
			dv := lv - cy
			dist := math.Hypot(du, dv)
			if dist < coneRadius*1.35 {
				// Conical recess with chamfered lip and recessed inner plug.
				cone := 1.0 - tcnfmSmoothstep(innerPlugRadius*0.7, coneRadius, dist)
				plug := 1.0 - tcnfmSmoothstep(0.0, innerPlugRadius, dist)
				d := math.Max(cone*0.75, plug)
				if d > tieDepth {
					tieDepth = d
				}
				// Subtle annular mortar halo around cone lip.
				rim := tcnfmSmoothstep(coneRadius*0.75, coneRadius*1.02, dist) * (1.0 - tcnfmSmoothstep(coneRadius*1.02, coneRadius*1.35, dist))
				if rim > tieRim {
					tieRim = rim
				}
			}
			// Vertical rain-streaking draping downward below each tie cone hole.
			// Note: v increases downward in image coordinates.
			dy := lv - cy
			if dy > 0 && dy < 0.42 {
				spread := coneRadius * (0.75 + dy*1.1)
				if math.Abs(du) < spread {
					horiz := 1.0 - tcnfmSmoothstep(0.0, spread, math.Abs(du))
					vert := (1.0 - dy/0.42) * tcnfmSmoothstep(0.0, coneRadius*0.8, dy)
					s := horiz * vert * (0.45 + 0.55*streakNoise)
					if s > tieRain {
						tieRain = s
					}
				}
			}
		}
	}

	// Subtle vertical rain-streaking dripping down from horizontal panel seams.
	seamDrip := (1.0 - tcnfmSmoothstep(0.0, 0.34, lv)) * tcnfmSmoothstep(0.0, seamW*1.2, lv) *
		tcnfmSmoothstep(0.38, 0.78, streakNoise) * (0.28 + 0.72*wear)

	// Smooth architectural concrete surface: subtle clouding, faint pour-lift banding, tiny pinholes.
	macroCloud := tcnfmPeriodicFBM(u, v, repeat*2, repeat*2, 4, seed^0x6579)
	microGrain := tcnfmPeriodicFBM(u, v, repeat*14, repeat*14, 3, seed^0x768A)
	pourBand := 0.5 + 0.5*math.Sin((lv*2.0+panelHashA)*2.0*math.Pi)
	pinHoles := tcnfmPeriodicBugHoles(u, v, repeat*18, repeat*18, 0.08+0.12*wear, seed^0x879B)

	// Height composition: smooth flat panels with crisp recessed seams and deep tie-cone pockets.
	panelLevel := 0.74 + (panelHashB-0.5)*0.025
	h := panelLevel + (macroCloud-0.5)*0.022 + (microGrain-0.5)*0.014 -
		seamProfile*0.36 - spallMask*0.14 - tieDepth*0.44 + tieRim*0.02 - pinHoles*0.12
	h = tcnfmClamp01(h)

	// Albedo: cool-neutral smooth architectural concrete (Tadao Ando / modernist).
	baseCol := tcnfmRGB{0.67, 0.675, 0.665}
	batchShift := (panelHashA - 0.5) * 0.055
	cloudShift := (macroCloud - 0.5) * 0.075
	bandShift := (pourBand - 0.5) * 0.018
	col := tcnfmRGB{
		r: baseCol.r + batchShift + cloudShift + bandShift,
		g: baseCol.g + batchShift*0.99 + cloudShift*0.99 + bandShift,
		b: baseCol.b + batchShift*0.97 + cloudShift*0.98 + bandShift,
	}

	// Slightly lighter rim halo around snap-tie cones.
	col = tcnfmLerpRGB(col, tcnfmRGB{0.75, 0.755, 0.745}, tieRim*0.25)
	// Darken recessed seams, tie cone holes, and pinholes.
	col = tcnfmLerpRGB(col, tcnfmRGB{0.24, 0.245, 0.24}, tcnfmClamp01(seamProfile*0.75))
	col = tcnfmLerpRGB(col, tcnfmRGB{0.18, 0.185, 0.18}, tcnfmClamp01(tieDepth*0.86))
	col = tcnfmLerpRGB(col, tcnfmRGB{0.34, 0.345, 0.34}, tcnfmClamp01(pinHoles*0.65))
	// Chipped seam spalling exposes pale inner aggregate.
	col = tcnfmLerpRGB(col, tcnfmRGB{0.73, 0.725, 0.70}, tcnfmClamp01(spallMask*0.55))

	// Rain streaking beneath tie holes and horizontal panel joints.
	rainAmount := tcnfmClamp01((tieRain*(0.35+0.65*wear) + seamDrip*0.65) * 0.55)
	col = tcnfmLerpRGB(col, tcnfmRGB{0.36, 0.37, 0.355}, rainAmount)

	// Smooth-cast concrete roughness (smoother than board-formed, rougher in seams/holes/spalls).
	rough := 0.64 + (macroCloud-0.5)*0.08 + (microGrain-0.5)*0.05 +
		seamProfile*0.22 + tieDepth*0.24 + spallMask*0.18 + pinHoles*0.12 + wear*0.06 - rainAmount*0.06
	rough = tcnfmClamp(rough, 0.50, 0.95)

	// Analytic AO bias.
	aoBias := 1.0 - seamProfile*0.52 - tieDepth*0.68 - pinHoles*0.32 - spallMask*0.16
	aoBias = tcnfmClamp(aoBias, 0.18, 1.0)

	return col, h, rough, aoBias
}

// tcnfmEvalRibbed evaluates heavy fluted vertical corduroy/ribbed brutalist concrete facade
// with fractured chipped rib crests, deep vertical shadow channels, and dusty aggregate micro-texture.
func tcnfmEvalRibbed(u, v float64, repeat int, wear float64, seed uint64) (tcnfmRGB, float64, float64, float64) {
	numRibs := repeat * 8
	if numRibs < 8 {
		numRibs = 8
	}
	ribF := u * float64(numRibs)
	ribIdx := int(math.Floor(ribF)) % numRibs
	if ribIdx < 0 {
		ribIdx += numRibs
	}
	lu := ribF - math.Floor(ribF)

	ribHashA := tcnfmHash1D(ribIdx, seed^0x3141)
	ribHashB := tcnfmHash1D(ribIdx, seed^0x5926)

	// Symmetric trapezoidal/fluted vertical rib cross-section:
	// lu in [0, 1): valley near 0 and 1, steep flanks, flat-crowned crest centered at 0.5.
	distCenter := math.Abs(lu - 0.5)
	crestHalfW := 0.16 + (ribHashA-0.5)*0.025
	valleyStart := 0.36

	// Smoothly beveled trapezoidal rib height in [0, 1].
	ribProfile := 1.0 - tcnfmSmoothstep(crestHalfW, valleyStart, distCenter)
	// Slight crown rounding at crest center.
	crownRound := (1.0 - tcnfmSmoothstep(0.0, crestHalfW, distCenter)) * 0.05
	valleyFloor := tcnfmSmoothstep(valleyStart, 0.5, distCenter)

	// Fractured bush-hammered / chipped rib crests (characteristic brutalist corduroy facade).
	crestZone := 1.0 - tcnfmSmoothstep(crestHalfW*0.7, valleyStart*0.82, distCenter)
	fractureA := tcnfmPeriodicFBM(u, v, numRibs, repeat*12, 4, seed^0x7182)
	fractureB := tcnfmPeriodicFBM(u, v, numRibs*2, repeat*24, 3, seed^0x8284)
	chipRaw := 0.62*fractureA + 0.38*fractureB
	chipThresh := 0.56 - wear*0.26
	chipMask := crestZone * tcnfmSmoothstep(chipThresh, chipThresh+0.20, chipRaw)
	chipDepth := chipMask * (0.18 + 0.20*wear) * (0.55 + 0.45*fractureB)

	// Subtle horizontal concrete pour lift seam every `repeat` bands.
	liftV := math.Mod(v*float64(repeat), 1.0)
	if liftV < 0 {
		liftV += 1.0
	}
	distLift := math.Min(liftV, 1.0-liftV)
	liftSeam := (1.0 - tcnfmSmoothstep(0.0, 0.012, distLift)) * 0.10

	// Dusty aggregate micro-texture and coarse exposed aggregate flecks.
	macroWeather := tcnfmPeriodicFBM(u, v, repeat*2, repeat*2, 4, seed^0x9385)
	aggCoarse := tcnfmPeriodicValueNoise(u*float64(numRibs*3), v*float64(repeat*32), numRibs*3, repeat*32, seed^0xA496)
	aggFine := tcnfmPeriodicFBM(u, v, repeat*20, repeat*20, 3, seed^0xB5A7)
	verticalGrime := tcnfmPeriodicFBM(u, v, numRibs, repeat*2, 3, seed^0xC6B8)

	// Combine height with deep vertical shadow channels.
	h := 0.12 + ribProfile*0.74 + crownRound + (ribHashB-0.5)*0.03 -
		chipDepth - liftSeam + (aggFine-0.5)*0.035 + chipMask*(aggCoarse-0.5)*0.06
	h = tcnfmClamp01(h)

	// Albedo: raw gritty brutalist gray with deep channel shadows and pale chipped aggregate crests.
	baseCol := tcnfmRGB{0.56, 0.56, 0.545}
	ribShift := (ribHashA - 0.5) * 0.045
	weatherShift := (macroWeather - 0.5) * 0.08
	col := tcnfmRGB{
		r: baseCol.r + ribShift + weatherShift,
		g: baseCol.g + ribShift*0.98 + weatherShift*0.98,
		b: baseCol.b + ribShift*0.95 + weatherShift*0.95,
	}

	// Dusty mineral lightening on intact crests and exposed coarse aggregate on chipped crests.
	crestDust := crestZone * (0.08 + 0.06*aggFine)
	col = tcnfmLerpRGB(col, tcnfmRGB{0.70, 0.695, 0.67}, crestDust)
	aggColor := tcnfmLerpRGB(tcnfmRGB{0.48, 0.475, 0.46}, tcnfmRGB{0.78, 0.77, 0.74}, aggCoarse)
	col = tcnfmLerpRGB(col, aggColor, tcnfmClamp01(chipMask*0.78))

	// Deep vertical shadow channels accumulate dark soot/grime.
	channelGrime := (1.0 - ribProfile) * (0.38 + 0.32*wear*verticalGrime + 0.15*valleyFloor)
	col = tcnfmLerpRGB(col, tcnfmRGB{0.24, 0.245, 0.235}, tcnfmClamp01(channelGrime))
	col = tcnfmLerpRGB(col, tcnfmRGB{0.28, 0.28, 0.27}, tcnfmClamp01(liftSeam*5.0))

	// Gritty matte roughness, highest on fractured crests and dusty aggregate.
	rough := 0.83 + (aggFine-0.5)*0.08 + chipMask*0.10 + (1.0-ribProfile)*0.05 + wear*0.04
	rough = tcnfmClamp(rough, 0.72, 0.98)

	// Strong analytic AO in deep vertical channels and fractured crest pockets.
	aoBias := 0.36 + 0.64*ribProfile - chipMask*0.18 - liftSeam*1.6
	aoBias = tcnfmClamp(aoBias, 0.16, 1.0)

	return col, h, rough, aoBias
}

// tcnfmApplyTint blends a user hex tint into the concrete albedo while preserving tonal detail.
func tcnfmApplyTint(base, tint tcnfmRGB) tcnfmRGB {
	baseLuma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	scale := 1.0
	if tintLuma > 0.05 {
		scale = baseLuma / tintLuma
	}
	scale = tcnfmClamp(scale, 0.45, 1.65)
	tinted := tcnfmRGB{
		r: tcnfmClamp01(tint.r * scale),
		g: tcnfmClamp01(tint.g * scale),
		b: tcnfmClamp01(tint.b * scale),
	}
	return tcnfmLerpRGB(base, tinted, 0.72)
}

// tcnfmBuildNormalMap derives a seamless OpenGL tangent-space normal map from heightBuf using toroidal Sobel gradients.
func tcnfmBuildNormalMap(heightBuf []float64, w, h int, strength float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			hTL := heightBuf[ym*w+xm]
			hT := heightBuf[ym*w+x]
			hTR := heightBuf[ym*w+xp]
			hL := heightBuf[y*w+xm]
			hR := heightBuf[y*w+xp]
			hBL := heightBuf[yp*w+xm]
			hB := heightBuf[yp*w+x]
			hBR := heightBuf[yp*w+xp]

			dx := (hTR + 2.0*hR + hBR) - (hTL + 2.0*hL + hBL)
			dy := (hBL + 2.0*hB + hBR) - (hTL + 2.0*hT + hTR)

			nx := -dx * strength
			ny := -dy * strength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := img.PixOffset(x, y)
			img.Pix[off+0] = tcnfmFloatToByte(0.5*nx + 0.5)
			img.Pix[off+1] = tcnfmFloatToByte(0.5*ny + 0.5)
			img.Pix[off+2] = tcnfmFloatToByte(0.5*nz + 0.5)
			img.Pix[off+3] = 255
		}
	}
	return img
}

// tcnfmBuildAOMap combines analytic cavity bias with toroidal neighborhood height-cavity occlusion.
func tcnfmBuildAOMap(heightBuf, aoBiasBuf []float64, w, h int) (*image.NRGBA, float64) {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	// The wide probe radius is a fraction of the tile, so each axis takes its own side.
	r1 := [2]int{1, 1}
	r2 := [2]int{min(max(w/64, 2), 6), min(max(h/64, 2), 6)}

	var sumAO float64
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			idx := y*w + x
			hc := heightBuf[idx]

			var higherSum float64
			for i, r := range [2][2]int{r1, r2} {
				wt := 0.6
				if i == 1 {
					wt = 0.4
				}
				xm := (x - r[0] + w) % w
				xp := (x + r[0]) % w
				ym := (y - r[1] + h) % h
				yp := (y + r[1]) % h
				avg := 0.25 * (heightBuf[y*w+xm] + heightBuf[y*w+xp] + heightBuf[ym*w+x] + heightBuf[yp*w+x])
				if avg > hc {
					higherSum += (avg - hc) * wt
				}
			}

			cavity := 1.0 - tcnfmClamp01(higherSum*2.6)
			ao := tcnfmClamp(aoBiasBuf[idx]*0.70+cavity*0.30, 0.12, 1.0)
			sumAO += ao

			b := tcnfmFloatToByte(ao)
			off := img.PixOffset(x, y)
			img.Pix[off+0] = b
			img.Pix[off+1] = b
			img.Pix[off+2] = b
			img.Pix[off+3] = 255
		}
	}
	return img, sumAO / float64(w*h)
}

func tcnfmBuildGrayMap(buf []float64, w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		rowOff := y * w
		for x := 0; x < w; x++ {
			b := tcnfmFloatToByte(buf[rowOff+x])
			off := img.PixOffset(x, y)
			img.Pix[off+0] = b
			img.Pix[off+1] = b
			img.Pix[off+2] = b
			img.Pix[off+3] = 255
		}
	}
	return img
}

func tcnfmSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		oL := img.PixOffset(0, y)
		oR := img.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[oL+c])-float64(img.Pix[oR+c])) / 255.0
			count++
		}
	}
	for x := 0; x < w; x++ {
		oT := img.PixOffset(x, 0)
		oB := img.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[oT+c])-float64(img.Pix[oB+c])) / 255.0
			count++
		}
	}
	return sum / float64(count)
}

// tcnfmPeriodicBugHoles evaluates toroidal cellular air-pocket cavities on an integer grid.
func tcnfmPeriodicBugHoles(u, v float64, cellsX, cellsY int, density float64, seed uint64) float64 {
	if cellsX < 1 {
		cellsX = 1
	}
	if cellsY < 1 {
		cellsY = 1
	}
	fx := u * float64(cellsX)
	fy := v * float64(cellsY)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))

	var best float64
	for dy := -1; dy <= 1; dy++ {
		ny := ((iy+dy)%cellsY + cellsY) % cellsY
		for dx := -1; dx <= 1; dx++ {
			nx := ((ix+dx)%cellsX + cellsX) % cellsX
			if tcnfmHash2D(nx, ny, seed^0x1A2B) > density {
				continue
			}
			cx := float64(ix+dx) + 0.18 + 0.64*tcnfmHash2D(nx, ny, seed^0x3C4D)
			cy := float64(iy+dy) + 0.18 + 0.64*tcnfmHash2D(nx, ny, seed^0x5E6F)
			rad := 0.10 + 0.18*tcnfmHash2D(nx, ny, seed^0x7081)
			d := math.Hypot(fx-cx, fy-cy)
			if d < rad {
				pit := 1.0 - tcnfmSmoothstep(rad*0.25, rad, d)
				if pit > best {
					best = pit
				}
			}
		}
	}
	return best
}

func tcnfmPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed uint64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for i := 0; i < octaves; i++ {
		n := tcnfmPeriodicValueNoise(u*float64(fx), v*float64(fy), fx, fy, seed+uint64(i)*0x9E3779B9)
		sum += n * amp
		ampSum += amp
		fx *= 2
		fy *= 2
		amp *= 0.5
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tcnfmPeriodicValueNoise(x, y float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := fx * fx * fx * (fx*(fx*6.0-15.0) + 10.0)
	sy := fy * fy * fy * (fy*(fy*6.0-15.0) + 10.0)

	x0 := ((ix % px) + px) % px
	x1 := (x0 + 1) % px
	y0 := ((iy % py) + py) % py
	y1 := (y0 + 1) % py

	n00 := tcnfmHash2D(x0, y0, seed)
	n10 := tcnfmHash2D(x1, y0, seed)
	n01 := tcnfmHash2D(x0, y1, seed)
	n11 := tcnfmHash2D(x1, y1, seed)

	nx0 := n00 + (n10-n00)*sx
	nx1 := n01 + (n11-n01)*sx
	return nx0 + (nx1-nx0)*sy
}

func tcnfmHash1D(x int, seed uint64) float64 {
	return tcnfmHash2D(x, 0, seed)
}

func tcnfmHash2D(x, y int, seed uint64) float64 {
	h := seed ^ uint64(x)*0x9E3779B97F4A7C15 ^ uint64(y)*0xBF58476D1CE4E5B9
	h = (h ^ (h >> 30)) * 0xBF58476D1CE4E5B9
	h = (h ^ (h >> 27)) * 0x94D049BB133111EB
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tcnfmSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcnfmClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tcnfmLerpRGB(a, b tcnfmRGB, t float64) tcnfmRGB {
	t = tcnfmClamp01(t)
	return tcnfmRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcnfmClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcnfmClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tcnfmFloatToByte(v float64) uint8 {
	v = tcnfmClamp01(v)
	return uint8(math.Round(v * 255.0))
}
