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
	"path/filepath"
	"strconv"
	"strings"
)

const (
	thxmsDefaultSize   = 512
	thxmsMinSize       = 16
	thxmsMaxSize       = 4096
	thxmsDefaultStyle  = "grating"
	thxmsDefaultRepeat = 4
	thxmsMinRepeat     = 1
	thxmsMaxRepeat     = 32
	thxmsDefaultWear   = 0.35
	thxmsMinWear       = 0.0
	thxmsMaxWear       = 1.0
	thxmsDefaultSeed   = int64(42)
)

var thxmsStyles = []string{"grating", "grille", "mesh-armor"}

// thxmsVariant is the generator kiln gen tex hexmesh ran before it was merged into honeycomb: these values draw what it drew, with the defaults and ranges it had.
var thxmsVariant = clikit.Variant{Command: &clikit.Command{Define: thxmsDefine, Out: clikit.OutMaps}, Values: thxmsStyles}

type thxmsOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type thxmsReport struct {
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

type thxmsResult struct {
	clikit.Result
	thxmsReport
}

type thxmsRGB struct {
	r, g, b float64
}

type thxmsMaps struct {
	albedo           *image.NRGBA
	normal           *image.NRGBA
	roughness        *image.NRGBA
	ao               *image.NRGBA
	height           *image.NRGBA
	meanLuminance    float64
	meanRoughness    float64
	meanAO           float64
	meanHeight       float64
	seamlessEdgeDiff float64
}

type thxmsCellSample struct {
	edgeDist   float64 // exact Euclidean distance to nearest hex border (in cell units)
	centerDist float64 // Euclidean distance to cell center (in cell units)
	cellID     uint64  // deterministic per-cell hash
	localX     float64 // vector from cell center X (in cell units)
	localY     float64 // vector from cell center Y (in cell units)
	nodeFactor float64 // proximity to a 3-way hex vertex junction (0..1)
}

func thxmsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&outDir, "o", "", clikit.PBRMapsUsage)
	fs.StringVar(&style, "style", thxmsDefaultStyle, "hexagonal mesh `style` ("+strings.Join(thxmsStyles, ", ")+")")
	size := clikit.SizeVar(fs, thxmsDefaultSize, thxmsMinSize, thxmsMaxSize)
	fs.IntVar(&repeat, "repeat", thxmsDefaultRepeat, fmt.Sprintf("hexagonal cell `repeats` across tile (%d..%d)", thxmsMinRepeat, thxmsMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex color tint override")
	fs.Float64Var(&wear, "wear", thxmsDefaultWear, fmt.Sprintf("surface wear, scratches, and edge abrasion `intensity` (%g..%g)", thxmsMinWear, thxmsMaxWear))
	fs.Int64Var(&seed, "seed", thxmsDefaultSeed, "deterministic integer `seed` for grain, wear, and cell variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex honeycomb takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex honeycomb requires -o <folder or albedo.png>")
		}

		parsedStyle, err := thxmsParseStyle(style)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if repeat < thxmsMinRepeat || repeat > thxmsMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", thxmsMinRepeat, thxmsMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < thxmsMinWear || wear > thxmsMaxWear {
			return clikit.Usagef("-wear must be between %g and %g, got %v", thxmsMinWear, thxmsMaxWear, wear)
		}
		tint = strings.TrimSpace(tint)
		if tint != "" {
			if _, err := thxmsParseHexColor(tint); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := thxmsOptions{
			OutDir: outDir,
			Style:  parsedStyle,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := thxmsGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := thxmsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texhoneycomb"},
			thxmsReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func thxmsParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "grating", "grille", "mesh-armor":
		return v, nil
	default:
		return "", fmt.Errorf("expected grating, grille, or mesh-armor, got %q", s)
	}
}

func thxmsParseHexColor(s string) (thxmsRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return thxmsRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return thxmsRGB{}, fmt.Errorf("invalid hex color %q: %w", s, err)
	}
	return thxmsRGB{
		r: float64((v>>16)&0xFF) / 255.0,
		g: float64((v>>8)&0xFF) / 255.0,
		b: float64(v&0xFF) / 255.0,
	}, nil
}

func thxmsGenerateFiles(opts thxmsOptions) (thxmsReport, error) {
	maps, err := thxmsSynthesize(opts)
	if err != nil {
		return thxmsReport{}, err
	}

	if err := os.MkdirAll(clikit.MapDir(opts.OutDir), 0o755); err != nil {
		return thxmsReport{}, fmt.Errorf("create output directory %s: %w", clikit.MapDir(opts.OutDir), err)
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
	for _, f := range files {
		if err := thxmsWritePNG(f.path, f.img); err != nil {
			return thxmsReport{}, err
		}
	}

	report := thxmsReport{
		OutDir:           clikit.MapDir(opts.OutDir),
		Albedo:           albedoPath,
		Normal:           normalPath,
		Roughness:        roughnessPath,
		AO:               aoPath,
		Height:           heightPath,
		Resolution:       [2]int{opts.Width, opts.Height},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             opts.Wear,
		Seed:             opts.Seed,
		MeanLuminance:    thxmsRound4(maps.meanLuminance),
		MeanRoughness:    thxmsRound4(maps.meanRoughness),
		MeanAO:           thxmsRound4(maps.meanAO),
		MeanHeight:       thxmsRound4(maps.meanHeight),
		SeamlessEdgeDiff: thxmsRound4(maps.seamlessEdgeDiff),
	}
	if opts.Width == opts.Height {
		report.Size = opts.Width
	}
	return report, nil
}

func thxmsSynthesize(opts thxmsOptions) (*thxmsMaps, error) {
	w, h := opts.Width, opts.Height
	if w < thxmsMinSize || w > thxmsMaxSize || h < thxmsMinSize || h > thxmsMaxSize {
		return nil, fmt.Errorf("invalid size %dx%d", w, h)
	}

	var hasTint bool
	var tintRGB thxmsRGB
	if opts.Tint != "" {
		c, err := thxmsParseHexColor(opts.Tint)
		if err != nil {
			return nil, err
		}
		hasTint = true
		tintRGB = c
	}

	// Choose integer periodic hex lattice dimensions so the pattern tiles seamlessly on [0,1)^2.
	// rows must be even because odd rows are staggered by +0.5 horizontally.
	cols := opts.Repeat * 2
	rows := 2 * int(math.Round(float64(cols)/math.Sqrt(3)))
	if rows < 2 {
		rows = 2
	}

	albedo := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughness := image.NewNRGBA(image.Rect(0, 0, w, h))
	ao := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	heightBuf := make([]float64, w*h)

	seedU := uint64(opts.Seed)*0x9E3779B97F4A7C15 + 0xBF58476D1CE4E5B9
	wear := thxmsClamp(opts.Wear, 0, 1)

	var sumLuma, sumRough, sumAO, sumHeight float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW

			cell := thxmsSampleHexLattice(u, v, cols, rows, seedU)

			var col thxmsRGB
			var hVal, rVal, aoVal float64

			switch opts.Style {
			case "grating":
				col, hVal, rVal, aoVal = thxmsEvalGrating(u, v, cell, cols, wear, seedU, hasTint, tintRGB)
			case "grille":
				col, hVal, rVal, aoVal = thxmsEvalHoneycomb(u, v, cell, cols, wear, seedU, hasTint, tintRGB)
			case "mesh-armor":
				col, hVal, rVal, aoVal = thxmsEvalSciFi(u, v, cell, cols, wear, seedU, hasTint, tintRGB)
			default:
				return nil, fmt.Errorf("unsupported style %q", opts.Style)
			}

			hVal = thxmsClamp(hVal, 0, 1)
			rVal = thxmsClamp(rVal, 0, 1)
			aoVal = thxmsClamp(aoVal, 0, 1)
			col = thxmsRGB{
				r: thxmsClamp(col.r, 0, 1),
				g: thxmsClamp(col.g, 0, 1),
				b: thxmsClamp(col.b, 0, 1),
			}

			heightBuf[y*w+x] = hVal

			albedo.SetNRGBA(x, y, color.NRGBA{
				R: thxmsToByte(col.r),
				G: thxmsToByte(col.g),
				B: thxmsToByte(col.b),
				A: 255,
			})
			rb := thxmsToByte(rVal)
			roughness.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})
			ab := thxmsToByte(aoVal)
			ao.SetNRGBA(x, y, color.NRGBA{R: ab, G: ab, B: ab, A: 255})
			hb := thxmsToByte(hVal)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})

			sumLuma += 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumRough += rVal
			sumAO += aoVal
			sumHeight += hVal
		}
	}

	normalStrength := 3.4
	switch opts.Style {
	case "grille":
		normalStrength = 4.2
	case "mesh-armor":
		normalStrength = 2.8
	}
	normal := thxmsHeightToNormal(heightBuf, w, h, normalStrength)

	total := float64(w * h)
	return &thxmsMaps{
		albedo:           albedo,
		normal:           normal,
		roughness:        roughness,
		ao:               ao,
		height:           heightImg,
		meanLuminance:    sumLuma / total,
		meanRoughness:    sumRough / total,
		meanAO:           sumAO / total,
		meanHeight:       sumHeight / total,
		seamlessEdgeDiff: thxmsSeamlessEdgeDiff(albedo),
	}, nil
}

// thxmsSampleHexLattice computes exact periodic hexagonal Voronoi cell metrics for (u, v) in [0,1)^2.
func thxmsSampleHexLattice(u, v float64, cols, rows int, seed uint64) thxmsCellSample {
	fx := u * float64(cols)
	fy := v * float64(rows)
	aspect := float64(cols) / float64(rows)

	baseX := int(math.Floor(fx))
	baseY := int(math.Floor(fy))

	type thxmsSite struct {
		dx, dy float64
		dist2  float64
		rx, ry int
	}

	var sites [25]thxmsSite
	count := 0
	bestIdx := 0
	bestD2 := math.MaxFloat64

	for dj := -2; dj <= 2; dj++ {
		j := baseY + dj
		ry := thxmsMod(j, rows)
		rowShift := 0.0
		if ry&1 == 1 {
			rowShift = 0.5
		}
		for di := -2; di <= 2; di++ {
			i := baseX + di
			rx := thxmsMod(i, cols)
			cx := float64(i) + rowShift
			cy := float64(j)

			dx := (cx - fx)
			dy := (cy - fy) * aspect
			d2 := dx*dx + dy*dy

			sites[count] = thxmsSite{dx: dx, dy: dy, dist2: d2, rx: rx, ry: ry}
			if d2 < bestD2 {
				bestD2 = d2
				bestIdx = count
			}
			count++
		}
	}

	best := sites[bestIdx]
	minEdge := math.MaxFloat64
	secondEdge := math.MaxFloat64

	for k := 0; k < count; k++ {
		if k == bestIdx {
			continue
		}
		s := sites[k]
		// Vector from nearest center to neighbor center.
		vx := s.dx - best.dx
		vy := s.dy - best.dy
		vLen := math.Hypot(vx, vy)
		if vLen < 1e-9 {
			continue
		}
		// Midpoint relative to sample point is 0.5*(best + s).
		mx := 0.5 * (best.dx + s.dx)
		my := 0.5 * (best.dy + s.dy)
		d := (mx*vx + my*vy) / vLen
		if d < minEdge {
			secondEdge = minEdge
			minEdge = d
		} else if d < secondEdge {
			secondEdge = d
		}
	}

	if minEdge < 0 {
		minEdge = 0
	}
	if secondEdge < 0 {
		secondEdge = 0
	}

	// Proximity to a 3-way hex vertex junction where both closest and second-closest edges meet.
	nodeDist := math.Hypot(minEdge, secondEdge)
	nodeFactor := 1.0 - thxmsSmoothstep(0.06, 0.24, nodeDist)

	cellID := thxmsHash2D(uint64(best.rx), uint64(best.ry), seed^0x517CC1B727220A95)

	return thxmsCellSample{
		edgeDist:   minEdge,
		centerDist: math.Sqrt(bestD2),
		cellID:     cellID,
		localX:     -best.dx,
		localY:     -best.dy,
		nodeFactor: nodeFactor,
	}
}

// thxmsEvalGrating synthesizes heavy industrial gunmetal expanded-metal hexagonal walkway grating.
func thxmsEvalGrating(u, v float64, cell thxmsCellSample, cols int, wear float64, seed uint64, hasTint bool, tint thxmsRGB) (thxmsRGB, float64, float64, float64) {
	// Bridge geometry: sturdy expanded-metal ribs around open hexagonal cavities.
	ribFlat := 0.105
	ribOuter := 0.165
	// Slight expanded-metal strand modulation at 3-way junctions.
	ribOuter += 0.025 * cell.nodeFactor

	ribMask := 1.0 - thxmsSmoothstep(ribFlat, ribOuter, cell.edgeDist)
	bevelBand := thxmsSmoothstep(ribFlat*0.70, ribFlat*1.12, cell.edgeDist) * (1.0 - thxmsSmoothstep(ribOuter*0.88, ribOuter*1.08, cell.edgeDist))

	// Crowned bridge profile: slightly proud along centerline and raised at welded/expanded nodes.
	ridgeCrown := 1.0 - thxmsSmoothstep(0.0, ribFlat, cell.edgeDist)
	strandTwist := 0.5 + 0.5*math.Sin(2*math.Pi*(u*float64(cols)*2.0+v*float64(cols)))

	macroNoise := thxmsPeriodicFBM(u, v, cols, cols, 3, seed^0x1111)
	microPit := thxmsPeriodicFBM(u, v, cols*4, cols*4, 3, seed^0x2222)
	scratchNoise := thxmsPeriodicScratch(u, v, cols*2, seed^0x3333)
	wearMask := thxmsClamp(wear*(0.55*bevelBand+0.45*cell.nodeFactor+0.35*ridgeCrown)*(0.45+0.95*macroNoise), 0, 1)
	rustPatch := thxmsSmoothstep(0.58-0.25*wear, 0.86-0.18*wear, thxmsPeriodicFBM(u, v, cols*2, cols*2, 3, seed^0x4444)) * wear * (0.4 + 0.6*bevelBand)

	// Height: deep open cavity floor + steep beveled gunmetal bridges + proud expanded nodes.
	cavityFloor := 0.03 + 0.02*microPit
	bridgeH := 0.72 + 0.12*ridgeCrown + 0.09*cell.nodeFactor + 0.03*strandTwist - 0.04*microPit*wear
	hVal := thxmsLerp(cavityFloor, bridgeH, ribMask)

	// Base gunmetal steel palette.
	gunmetal := thxmsRGB{r: 0.22, g: 0.25, b: 0.28}
	if hasTint {
		gunmetal = thxmsApplyTint(gunmetal, tint, 0.65)
	}
	wornSteel := thxmsRGB{r: 0.56, g: 0.60, b: 0.64}
	if hasTint {
		wornSteel = thxmsLerpRGB(wornSteel, thxmsApplyTint(wornSteel, tint, 0.35), 0.5)
	}
	grime := thxmsRGB{r: 0.09, g: 0.10, b: 0.11}
	rustCol := thxmsRGB{r: 0.36, g: 0.17, b: 0.09}
	cavityCol := thxmsRGB{r: 0.035, g: 0.04, b: 0.048}

	// Modulate metal color with grime, edge wear, scratches, and subtle rust.
	metalCol := thxmsLerpRGB(grime, gunmetal, 0.55+0.45*macroNoise)
	metalCol = thxmsLerpRGB(metalCol, wornSteel, thxmsClamp(wearMask*0.78+scratchNoise*wear*0.35, 0, 1))
	metalCol = thxmsLerpRGB(metalCol, rustCol, thxmsClamp(rustPatch*0.65, 0, 1))
	// Darken inner bevel walls slightly.
	metalCol = thxmsScaleRGB(metalCol, 1.0-0.22*bevelBand)

	col := thxmsLerpRGB(cavityCol, metalCol, ribMask)

	// Roughness: worn steel ridges smoother, oxidized metal mid-rough, cavities rough.
	metalRough := 0.52 + 0.14*(microPit-0.5) - 0.22*wearMask - 0.10*scratchNoise*wear + 0.24*rustPatch
	rVal := thxmsLerp(0.90, metalRough, ribMask)

	// AO: very dark deep inside cavities, crisp occlusion along bevel base, bright on top faces.
	cavityAO := 0.07 + 0.05*(1.0-thxmsSmoothstep(ribOuter, 0.42, cell.edgeDist))
	topAO := 0.94 - 0.14*bevelBand - 0.06*(1.0-macroNoise)*wear
	aoVal := thxmsLerp(cavityAO, topAO, ribMask)

	return col, hVal, rVal, aoVal
}

// thxmsEvalHoneycomb synthesizes precision brushed-aluminum honeycomb ventilation grille.
func thxmsEvalHoneycomb(u, v float64, cell thxmsCellSample, cols int, wear float64, seed uint64, hasTint bool, tint thxmsRGB) (thxmsRGB, float64, float64, float64) {
	// Precision thin ribs with crisp 45-degree milled chamfers.
	ribTop := 0.062
	ribOuter := 0.108

	// Crisp linear chamfer ramp from ribOuter down to ribTop.
	chamferT := thxmsClamp((ribOuter-cell.edgeDist)/(ribOuter-ribTop), 0, 1)
	ribMask := thxmsSmoothstep(0.0, 0.14, chamferT)
	topFlatMask := thxmsSmoothstep(0.82, 1.0, chamferT)
	chamferSlope := ribMask * (1.0 - topFlatMask)

	// Fine directional horizontal brushed aluminum grain.
	brushFine := thxmsPeriodicNoise(u, v, cols*2, cols*32, seed^0x5555)
	brushMid := thxmsPeriodicNoise(u, v, cols, cols*16, seed^0x6666)
	brush := 0.65*brushFine + 0.35*brushMid
	microScratch := thxmsPeriodicScratch(u, v, cols*3, seed^0x7777)
	patina := thxmsPeriodicFBM(u, v, cols*2, cols*2, 3, seed^0x8888)

	// Height: precision milled flat top, clean linear chamfer, deep dark vent cavity.
	cavityH := 0.015
	ribH := 0.18 + 0.74*chamferT + 0.02*(brush-0.5)*topFlatMask - 0.025*microScratch*wear*topFlatMask
	hVal := thxmsLerp(cavityH, ribH, ribMask)

	// Brushed aluminum albedo.
	aluBase := thxmsRGB{r: 0.72, g: 0.75, b: 0.79}
	if hasTint {
		aluBase = thxmsApplyTint(aluBase, tint, 0.60)
	}
	aluHighlight := thxmsRGB{r: 0.88, g: 0.90, b: 0.93}
	if hasTint {
		aluHighlight = thxmsApplyTint(aluHighlight, tint, 0.35)
	}
	aluDull := thxmsScaleRGB(aluBase, 0.70)
	cavityCol := thxmsRGB{r: 0.025, g: 0.028, b: 0.036}

	metalCol := thxmsLerpRGB(aluDull, aluBase, 0.45+0.55*brush)
	// Slight wear dulling on faces + bright edge glint on chamfer lip.
	metalCol = thxmsLerpRGB(metalCol, aluDull, wear*0.32*(1.0-patina))
	metalCol = thxmsLerpRGB(metalCol, aluHighlight, thxmsClamp(0.28*chamferSlope+0.35*microScratch*wear, 0, 1))
	// Darken inner chamfer wall as it drops into the vent.
	metalCol = thxmsScaleRGB(metalCol, 0.68+0.32*chamferT)

	col := thxmsLerpRGB(cavityCol, metalCol, ribMask)

	// Roughness: sleek brushed aluminum, slightly rougher with wear, matte black vent cavities.
	aluRough := 0.25 + 0.08*(1.0-brush) + 0.18*wear*(1.0-patina) + 0.12*chamferSlope - 0.08*microScratch*wear
	rVal := thxmsLerp(0.92, aluRough, ribMask)

	// AO: very deep vent cavities, bright machined top face.
	cavityAO := 0.04 + 0.04*(1.0-thxmsSmoothstep(ribOuter, 0.38, cell.edgeDist))
	topAO := 0.96 - 0.22*chamferSlope - 0.05*wear*(1.0-patina)
	aoVal := thxmsLerp(cavityAO, topAO, ribMask)

	return col, hVal, rVal, aoVal
}

// thxmsEvalSciFi synthesizes matte-titanium hexagonal armor mesh with recessed panel seams and edge scratches.
func thxmsEvalSciFi(u, v float64, cell thxmsCellSample, cols int, wear float64, seed uint64, hasTint bool, tint thxmsRGB) (thxmsRGB, float64, float64, float64) {
	// Inverted relief: raised beveled titanium hex plates separated by tight recessed panel seams.
	seamHalf := 0.045
	bevelEnd := 0.095
	innerGrooveCenter := 0.165
	innerGrooveWidth := 0.016

	plateMask := thxmsSmoothstep(seamHalf, bevelEnd, cell.edgeDist)
	edgeBevel := thxmsSmoothstep(seamHalf*0.85, bevelEnd*0.82, cell.edgeDist) * (1.0 - thxmsSmoothstep(bevelEnd*0.85, bevelEnd*1.28, cell.edgeDist))
	innerGroove := 1.0 - thxmsSmoothstep(0.0, innerGrooveWidth, math.Abs(cell.edgeDist-innerGrooveCenter))

	// Per-cell subtle anodized tonal & orientation variation.
	cellTone := thxmsHashFloat(cell.cellID)
	cellOrient := cell.cellID & 1

	// Micro-brushed directional grain (alternates slight angle per panel for sci-fi machining look).
	var brush float64
	if cellOrient == 0 {
		brush = thxmsPeriodicNoise(u, v, cols*3, cols*28, seed^0x9999)
	} else {
		brush = thxmsPeriodicNoise(u, v, cols*28, cols*3, seed^0xAAAA)
	}
	panelNoise := thxmsPeriodicFBM(u, v, cols*2, cols*2, 3, seed^0xBBBB)
	edgeScratch := thxmsPeriodicScratch(u, v, cols*3, seed^0xCCCC)
	edgeWear := thxmsClamp(wear*(edgeBevel*(0.45+0.85*panelNoise)+0.35*edgeScratch*plateMask), 0, 1)

	// Height: tight recessed dark seams, crisp beveled armor plates, subtle inner hex detail groove.
	seamH := 0.14 + 0.03*panelNoise
	plateH := 0.80 + 0.06*(cellTone-0.5) + 0.03*(1.0-thxmsSmoothstep(0.0, 0.45, cell.centerDist)) - 0.07*innerGroove + 0.015*(brush-0.5) - 0.03*edgeScratch*wear
	hVal := thxmsLerp(seamH, plateH, plateMask)

	// Matte-titanium armor palette.
	titanium := thxmsRGB{r: 0.30, g: 0.33, b: 0.37}
	if hasTint {
		titanium = thxmsApplyTint(titanium, tint, 0.65)
	}
	titaniumLight := thxmsScaleRGB(titanium, 1.18)
	titaniumDark := thxmsScaleRGB(titanium, 0.82)
	scratchMetal := thxmsRGB{r: 0.72, g: 0.76, b: 0.80}
	if hasTint {
		scratchMetal = thxmsLerpRGB(scratchMetal, thxmsApplyTint(scratchMetal, tint, 0.30), 0.5)
	}
	seamCol := thxmsRGB{r: 0.075, g: 0.088, b: 0.105}

	plateCol := thxmsLerpRGB(titaniumDark, titaniumLight, 0.35+0.45*cellTone+0.20*brush)
	plateCol = thxmsScaleRGB(plateCol, 1.0-0.18*innerGroove)
	plateCol = thxmsLerpRGB(plateCol, scratchMetal, thxmsClamp(edgeWear*0.82, 0, 1))

	col := thxmsLerpRGB(seamCol, plateCol, plateMask)

	// Roughness: matte anodized titanium faces, polished bright edge scratches, rough dark seams.
	plateRough := 0.54 + 0.08*(cellTone-0.5) + 0.06*(1.0-brush) + 0.10*innerGroove - 0.28*edgeWear
	rVal := thxmsLerp(0.84, plateRough, plateMask)

	// AO: tight dark panel seams and inner hex accent groove, clean open titanium faces.
	seamAO := 0.20 + 0.06*panelNoise
	plateAO := 0.94 - 0.14*innerGroove - 0.08*edgeBevel
	aoVal := thxmsLerp(seamAO, plateAO, plateMask)

	return col, hVal, rVal, aoVal
}

func thxmsHeightToNormal(heights []float64, w, h int, strength float64) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			tl := heights[ym*w+xm]
			t := heights[ym*w+x]
			tr := heights[ym*w+xp]
			l := heights[y*w+xm]
			r := heights[y*w+xp]
			bl := heights[yp*w+xm]
			b := heights[yp*w+x]
			br := heights[yp*w+xp]

			dx := (tr + 2*r + br) - (tl + 2*l + bl)
			dy := (bl + 2*b + br) - (tl + 2*t + tr)

			nx := -dx * strength
			ny := -dy * strength
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			out.SetNRGBA(x, y, color.NRGBA{
				R: thxmsToByte(nx*0.5 + 0.5),
				G: thxmsToByte(ny*0.5 + 0.5),
				B: thxmsToByte(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return out
}

func thxmsSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	for y := 0; y < h; y++ {
		l := img.NRGBAAt(0, y)
		r := img.NRGBAAt(w-1, y)
		sum += (math.Abs(float64(l.R)-float64(r.R)) +
			math.Abs(float64(l.G)-float64(r.G)) +
			math.Abs(float64(l.B)-float64(r.B))) / (3.0 * 255.0)
	}
	for x := 0; x < w; x++ {
		t := img.NRGBAAt(x, 0)
		bt := img.NRGBAAt(x, h-1)
		sum += (math.Abs(float64(t.R)-float64(bt.R)) +
			math.Abs(float64(t.G)-float64(bt.G)) +
			math.Abs(float64(t.B)-float64(bt.B))) / (3.0 * 255.0)
	}
	return sum / float64(w+h)
}

func thxmsPeriodicFBM(u, v float64, freqX, freqY, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	fx, fy := freqX, freqY
	for o := 0; o < octaves; o++ {
		sum += amp * thxmsPeriodicNoise(u, v, fx, fy, seed+uint64(o)*0x9E3779B97F4A7C15)
		ampSum += amp
		amp *= 0.5
		fx *= 2
		fy *= 2
	}
	if ampSum == 0 {
		return 0
	}
	return sum / ampSum
}

func thxmsPeriodicNoise(u, v float64, freqX, freqY int, seed uint64) float64 {
	if freqX < 1 {
		freqX = 1
	}
	if freqY < 1 {
		freqY = 1
	}
	x := u * float64(freqX)
	y := v * float64(freqY)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	x0 := thxmsMod(ix, freqX)
	x1 := (x0 + 1) % freqX
	y0 := thxmsMod(iy, freqY)
	y1 := (y0 + 1) % freqY

	n00 := thxmsHashFloat(thxmsHash2D(uint64(x0), uint64(y0), seed))
	n10 := thxmsHashFloat(thxmsHash2D(uint64(x1), uint64(y0), seed))
	n01 := thxmsHashFloat(thxmsHash2D(uint64(x0), uint64(y1), seed))
	n11 := thxmsHashFloat(thxmsHash2D(uint64(x1), uint64(y1), seed))

	nx0 := thxmsLerp(n00, n10, sx)
	nx1 := thxmsLerp(n01, n11, sx)
	return thxmsLerp(nx0, nx1, sy)
}

// thxmsPeriodicScratch synthesizes tileable fine directional metallic micro-scratches.
func thxmsPeriodicScratch(u, v float64, freq int, seed uint64) float64 {
	if freq < 1 {
		freq = 1
	}
	// Two crossed periodic directional bands for crisp scratch streaks.
	s1 := thxmsPeriodicNoise(u+v, v, freq*2, freq*16, seed^0x243F6A8885A308D3)
	s2 := thxmsPeriodicNoise(u, v-u, freq*16, freq*2, seed^0x13198A2E03707344)
	r1 := thxmsSmoothstep(0.76, 0.94, s1)
	r2 := thxmsSmoothstep(0.78, 0.95, s2)
	return thxmsClamp(math.Max(r1, r2), 0, 1)
}

func thxmsApplyTint(base, tint thxmsRGB, strength float64) thxmsRGB {
	baseLuma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	scale := 1.0
	if tintLuma > 1e-4 {
		scale = thxmsClamp(baseLuma/tintLuma, 0.45, 1.85)
	}
	tinted := thxmsRGB{
		r: thxmsClamp(tint.r*scale, 0, 1),
		g: thxmsClamp(tint.g*scale, 0, 1),
		b: thxmsClamp(tint.b*scale, 0, 1),
	}
	return thxmsLerpRGB(base, tinted, thxmsClamp(strength, 0, 1))
}

func thxmsHash2D(x, y, seed uint64) uint64 {
	h := seed ^ (x * 0x9E3779B97F4A7C15) ^ (y * 0xBF58476D1CE4E5B9)
	h ^= h >> 30
	h *= 0xBF58476D1CE4E5B9
	h ^= h >> 27
	h *= 0x94D049BB133111EB
	h ^= h >> 31
	return h
}

func thxmsHashFloat(h uint64) float64 {
	return float64(h>>11) / float64(1<<53)
}

func thxmsMod(a, m int) int {
	r := a % m
	if r < 0 {
		r += m
	}
	return r
}

func thxmsClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func thxmsLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func thxmsLerpRGB(a, b thxmsRGB, t float64) thxmsRGB {
	return thxmsRGB{
		r: thxmsLerp(a.r, b.r, t),
		g: thxmsLerp(a.g, b.g, t),
		b: thxmsLerp(a.b, b.b, t),
	}
}

func thxmsScaleRGB(c thxmsRGB, s float64) thxmsRGB {
	return thxmsRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func thxmsSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x >= e1 {
			return 1
		}
		return 0
	}
	t := thxmsClamp((x-e0)/(e1-e0), 0, 1)
	return t * t * (3 - 2*t)
}

func thxmsToByte(v float64) uint8 {
	v = thxmsClamp(v, 0, 1)
	return uint8(math.Round(v * 255.0))
}

func thxmsRound4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

func thxmsWritePNG(path string, img *image.NRGBA) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create directory %s: %w", dir, err)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	encErr := png.Encode(f, img)
	closeErr := f.Close()
	if encErr != nil {
		return fmt.Errorf("encode %s: %w", path, encErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close %s: %w", path, closeErr)
	}
	return nil
}
