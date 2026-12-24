package texba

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
	tbsclDefaultSize   = 512
	tbsclMinSize       = 16
	tbsclMaxSize       = 4096
	tbsclDefaultStyle  = "causeway"
	tbsclDefaultRepeat = 4
	tbsclMinRepeat     = 1
	tbsclMaxRepeat     = 32
	tbsclDefaultWear   = 0.35
	tbsclMinWear       = 0.0
	tbsclMaxWear       = 1.0
	tbsclDefaultSeed   = int64(42)
)

var tbsclStyles = []string{"causeway", "coastal", "rift"}

var TexbasaltcolumnCommand = &clikit.Command{
	Name:    "texbasaltcolumn",
	Summary: "Synthesize seamless procedural Giant's Causeway hexagonal basalt columns, weathered coastal sea-stack basalt, and glowing-seam volcanic rift basalt PBR maps",
	Define:  tbsclDefine,
}

type tbsclOptions struct {
	OutDir string
	Style  string
	Width  int
	Height int
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tbsclReport struct {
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
	ContrastStdDev   float64 `json:"contrastStdDev"`
	MeanHeight       float64 `json:"meanHeight"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tbsclResult struct {
	clikit.Result
	tbsclReport
}

type tbsclRGB struct {
	r, g, b float64
}

type tbsclMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tbsclReport
}

type tbsclCell struct {
	x          float64
	y          float64
	elevation  float64
	tiltX      float64
	tiltY      float64
	cupDepth   float64
	shade      float64
	warmth     float64
	crackPhase float64
	saltBias   float64
	algaeBias  float64
	ashBias    float64
}

type tbsclVoronoiHit struct {
	cellIdx      int
	cell         tbsclCell
	dx           float64
	dy           float64
	centerDist   float64
	edgeDist     float64
	neighborElev float64
	neighborStep float64
}

func tbsclDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outDir   string
		styleStr string
		repeat   int
		tintHex  string
		wear     float64
		seed     int64
		asJSON   bool
	)

	fs.StringVar(&outDir, "o", "", "output `directory` for PBR PNG maps (albedo.png, normal.png, roughness.png, ao.png, height.png) (required)")
	fs.StringVar(&styleStr, "style", tbsclDefaultStyle, "basalt column `style` ("+strings.Join(tbsclStyles, ", ")+")")
	size := clikit.SizeVar(fs, tbsclDefaultSize, tbsclMinSize, tbsclMaxSize)
	fs.IntVar(&repeat, "repeat", tbsclDefaultRepeat, fmt.Sprintf("hexagonal column `repeat` count per tile axis (%d..%d)", tbsclMinRepeat, tbsclMaxRepeat))
	fs.StringVar(&tintHex, "tint", "", "optional `#RRGGBB` hex base basalt color override")
	fs.Float64Var(&wear, "wear", tbsclDefaultWear, fmt.Sprintf("weathering, edge chipping, and surface wear `intensity` (%g..%g)", tbsclMinWear, tbsclMaxWear))
	fs.Int64Var(&seed, "seed", tbsclDefaultSeed, "deterministic integer `seed` for column layout, stepping, and surface detail")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex basaltcolumn takes no positional arguments, got %d", len(args))
		}
		outDir = strings.TrimSpace(outDir)
		if outDir == "" {
			return clikit.Usagef("gen tex basaltcolumn requires -o <directory>")
		}

		style, err := tbsclParseStyle(styleStr)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tbsclCheckIntRange("repeat", repeat, tbsclMinRepeat, tbsclMaxRepeat); err != nil {
			return err
		}
		if err := tbsclCheckFloatRange("wear", wear, tbsclMinWear, tbsclMaxWear); err != nil {
			return err
		}

		tintHex = strings.TrimSpace(tintHex)
		if tintHex != "" {
			if _, err := tbsclParseHexColor(tintHex); err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
		}

		opts := tbsclOptions{
			OutDir: outDir,
			Style:  style,
			Width:  size.W,
			Height: size.H,
			Repeat: repeat,
			Tint:   tintHex,
			Wear:   wear,
			Seed:   seed,
		}

		report, err := tbsclGenerateFiles(opts)
		if err != nil {
			return err
		}

		doc := tbsclResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texbasaltcolumn"},
			tbsclReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				report.OutDir, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat, report.Wear, report.Seed,
				report.MeanLuminance, report.MeanRoughness, report.MeanAO, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbsclParseStyle(s string) (string, error) {
	v := strings.ToLower(strings.TrimSpace(s))
	switch v {
	case "causeway", "coastal", "rift":
		return v, nil
	default:
		return "", fmt.Errorf("expected causeway, coastal, or rift, got %q", s)
	}
}

func tbsclCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tbsclCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tbsclParseHexColor(s string) (tbsclRGB, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tbsclRGB{}, fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tbsclRGB{}, fmt.Errorf("invalid hex color %q", s)
	}
	return tbsclRGB{
		r: float64((v>>16)&0xff) / 255.0,
		g: float64((v>>8)&0xff) / 255.0,
		b: float64(v&0xff) / 255.0,
	}, nil
}

func tbsclGenerateFiles(opts tbsclOptions) (tbsclReport, error) {
	maps, err := tbsclSynthesize(opts)
	if err != nil {
		return tbsclReport{}, err
	}
	if err := os.MkdirAll(opts.OutDir, 0o755); err != nil {
		return tbsclReport{}, fmt.Errorf("create output directory %s: %w", opts.OutDir, err)
	}

	albedoPath := filepath.Join(opts.OutDir, "albedo.png")
	normalPath := filepath.Join(opts.OutDir, "normal.png")
	roughPath := filepath.Join(opts.OutDir, "roughness.png")
	aoPath := filepath.Join(opts.OutDir, "ao.png")
	heightPath := filepath.Join(opts.OutDir, "height.png")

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
		if err := tbsclWritePNG(f.path, f.img); err != nil {
			return tbsclReport{}, err
		}
	}

	rep := maps.report
	rep.OutDir = opts.OutDir
	rep.Albedo = albedoPath
	rep.Normal = normalPath
	rep.Roughness = roughPath
	rep.AO = aoPath
	rep.Height = heightPath
	return rep, nil
}

func tbsclWritePNG(path string, img image.Image) error {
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

func tbsclGridDims(repeat int) (int, int) {
	nx := repeat
	if nx < 1 {
		nx = 1
	}
	// Staggered hexagonal rows require an even ny so the half-column offset wraps seamlessly.
	pairs := int(math.Round(float64(nx) / math.Sqrt(3)))
	if pairs < 1 {
		pairs = 1
	}
	ny := pairs * 2
	return nx, ny
}

func tbsclBuildCells(nx, ny int, seed uint64) []tbsclCell {
	cells := make([]tbsclCell, nx*ny)
	dx := 1.0 / float64(nx)
	dy := 1.0 / float64(ny)

	for iy := 0; iy < ny; iy++ {
		rowShift := 0.0
		if iy%2 == 1 {
			rowShift = 0.5 * dx
		}
		for ix := 0; ix < nx; ix++ {
			id := uint64(iy*nx + ix)
			jx := (tbsclHash01(ix, iy, seed^0x11a3) - 0.5) * 0.44 * dx
			jy := (tbsclHash01(ix, iy, seed^0x29f7) - 0.5) * 0.44 * dy

			cx := (float64(ix)+0.25)*dx + rowShift + jx
			cy := (float64(iy)+0.25)*dy + jy

			// Combine macro terrace undulation with per-column discrete basalt step heights.
			macro := tbsclPeriodicFBM(cx, cy, 2, 3, seed^0x51c9)
			stepRand := tbsclHash01(ix, iy, seed^0x7b2d)
			// Quantize slightly so columns form crisp Giant's Causeway terraces.
			stepQuant := math.Floor(stepRand*6.0) / 5.0
			elev := tbsclClamp01(0.42 + 0.24*macro + 0.30*stepQuant + (stepRand-0.5)*0.06)

			tiltX := (tbsclHash01(ix, iy, seed^0x9e37) - 0.5) * 2.0
			tiltY := (tbsclHash01(ix, iy, seed^0xc2b2) - 0.5) * 2.0
			cupDepth := (tbsclHash01(ix, iy, seed^0x1656) - 0.35) * 0.08
			shade := tbsclHash01(ix, iy, seed^0x85eb)
			warmth := tbsclHash01(ix, iy, seed^0x27d4)
			crackPhase := tbsclHash01(ix, iy, seed^0x94d0)
			saltBias := tbsclHash01(ix, iy, seed^0x3c6e)
			algaeBias := tbsclHash01(ix, iy, seed^0x6a09)
			ashBias := tbsclHash01(ix, iy, seed^0xbb67)

			cells[id] = tbsclCell{
				x:          cx,
				y:          cy,
				elevation:  elev,
				tiltX:      tiltX,
				tiltY:      tiltY,
				cupDepth:   cupDepth,
				shade:      shade,
				warmth:     warmth,
				crackPhase: crackPhase,
				saltBias:   saltBias,
				algaeBias:  algaeBias,
				ashBias:    ashBias,
			}
		}
	}
	return cells
}

func tbsclEvalVoronoi(u, v float64, nx, ny int, cells []tbsclCell) tbsclVoronoiHit {
	baseX := int(math.Floor(u * float64(nx)))
	baseY := int(math.Floor(v * float64(ny)))

	bestDist2 := math.MaxFloat64
	bestIdx := 0
	bestSX := 0.0
	bestSY := 0.0
	bestShiftX := 0
	bestShiftY := 0

	// Pass 1: find nearest periodic Voronoi site.
	for oy := -2; oy <= 2; oy++ {
		gy := baseY + oy
		shiftY := tbsclFloorDiv(gy, ny)
		wy := gy - shiftY*ny
		rowOff := wy * nx
		for ox := -2; ox <= 2; ox++ {
			gx := baseX + ox
			shiftX := tbsclFloorDiv(gx, nx)
			wx := gx - shiftX*nx
			idx := rowOff + wx
			c := cells[idx]
			sx := c.x + float64(shiftX)
			sy := c.y + float64(shiftY)
			dx := sx - u
			dy := sy - v
			d2 := dx*dx + dy*dy
			if d2 < bestDist2 {
				bestDist2 = d2
				bestIdx = idx
				bestSX = sx
				bestSY = sy
				bestShiftX = shiftX
				bestShiftY = shiftY
			}
		}
	}

	bestCell := cells[bestIdx]
	minEdge := math.MaxFloat64
	neighborElev := bestCell.elevation

	// Pass 2: compute exact Euclidean distance to the nearest polygon edge.
	for oy := -2; oy <= 2; oy++ {
		gy := baseY + oy
		shiftY := tbsclFloorDiv(gy, ny)
		wy := gy - shiftY*ny
		rowOff := wy * nx
		for ox := -2; ox <= 2; ox++ {
			gx := baseX + ox
			shiftX := tbsclFloorDiv(gx, nx)
			wx := gx - shiftX*nx
			idx := rowOff + wx
			if idx == bestIdx && shiftX == bestShiftX && shiftY == bestShiftY {
				continue
			}
			c := cells[idx]
			sx := c.x + float64(shiftX)
			sy := c.y + float64(shiftY)

			abx := sx - bestSX
			aby := sy - bestSY
			abLen := math.Hypot(abx, aby)
			if abLen < 1e-9 {
				continue
			}
			mx := 0.5*(bestSX+sx) - u
			my := 0.5*(bestSY+sy) - v
			dEdge := (mx*abx + my*aby) / abLen
			if dEdge < minEdge {
				minEdge = dEdge
				neighborElev = c.elevation
			}
		}
	}

	if minEdge < 0 {
		minEdge = 0
	}

	return tbsclVoronoiHit{
		cellIdx:      bestIdx,
		cell:         bestCell,
		dx:           u - bestSX,
		dy:           v - bestSY,
		centerDist:   math.Sqrt(bestDist2),
		edgeDist:     minEdge,
		neighborElev: neighborElev,
		neighborStep: neighborElev - bestCell.elevation,
	}
}

func tbsclSynthesize(opts tbsclOptions) (tbsclMaps, error) {
	// sizeW and sizeH, not w and h: the pixel loops below use h for the height sample.
	sizeW, sizeH := opts.Width, opts.Height
	if sizeW < tbsclMinSize || sizeW > tbsclMaxSize || sizeH < tbsclMinSize || sizeH > tbsclMaxSize {
		return tbsclMaps{}, fmt.Errorf("size %dx%d out of range [%d..%d]", sizeW, sizeH, tbsclMinSize, tbsclMaxSize)
	}

	hasTint := false
	var tintColor tbsclRGB
	if opts.Tint != "" {
		c, err := tbsclParseHexColor(opts.Tint)
		if err != nil {
			return tbsclMaps{}, err
		}
		tintColor = c
		hasTint = true
	}

	seed := tbsclMixSeed(uint64(opts.Seed))
	nx, ny := tbsclGridDims(opts.Repeat)
	cells := tbsclBuildCells(nx, ny, seed)
	scaleF := float64(opts.Repeat)
	wear := tbsclClamp01(opts.Wear)

	total := sizeW * sizeH
	heights := make([]float64, total)
	roughVals := make([]float64, total)
	jointMasks := make([]float64, total)
	stepOccs := make([]float64, total)
	albedoBuf := make([]tbsclRGB, total)

	invW := 1.0 / float64(sizeW)
	invH := 1.0 / float64(sizeH)
	warpAmp := (0.0065 + 0.0055*wear) / scaleF
	if opts.Style == "coastal" {
		warpAmp *= 1.15
	} else if opts.Style == "rift" {
		warpAmp *= 1.25
	}

	// Style-specific geometric profile parameters (in normalized column-width units).
	jointHalfWidth := 0.022 + 0.014*wear
	bevelWidth := 0.095 + 0.040*wear
	normalStrength := 6.5
	switch opts.Style {
	case "coastal":
		jointHalfWidth = 0.026 + 0.016*wear
		bevelWidth = 0.145 + 0.055*wear // Wave-rounded column rims.
		normalStrength = 5.2
	case "rift":
		jointHalfWidth = 0.032 + 0.018*wear
		bevelWidth = 0.085 + 0.030*wear // Crisp fractured obsidian edges.
		normalStrength = 7.4
	}

	for y := 0; y < sizeH; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < sizeW; x++ {
			u := (float64(x) + 0.5) * invW

			// Organic periodic domain warp for stony fracture boundaries.
			warpFreq := tbsclMaxInt(4, opts.Repeat*2)
			wx := (tbsclPeriodicFBM(u, v, warpFreq, 3, seed^0x3141) - 0.5) * 2.0 * warpAmp
			wy := (tbsclPeriodicFBM(u, v, warpFreq, 3, seed^0x5926) - 0.5) * 2.0 * warpAmp
			wu := tbsclWrap01(u + wx)
			wv := tbsclWrap01(v + wy)

			hit := tbsclEvalVoronoi(wu, wv, nx, ny, cells)
			edgeNorm := hit.edgeDist * scaleF
			radNorm := hit.centerDist * scaleF

			// Multi-scale periodic volcanic surface noise.
			grainFreq := tbsclMaxInt(8, opts.Repeat*4)
			fineFreq := tbsclMaxInt(16, opts.Repeat*8)
			macroNoise := tbsclPeriodicFBM(u, v, tbsclMaxInt(4, opts.Repeat), 3, seed^0x2718)
			grainNoise := tbsclPeriodicFBM(u, v, grainFreq, 4, seed^0x1618)
			fineNoise := tbsclPeriodicFBM(u, v, fineFreq, 3, seed^0x1414)
			poreNoise := tbsclPeriodicValue(u, v, tbsclMaxInt(24, opts.Repeat*12), seed^0x1732)

			// Edge chipping modulation along column rims.
			chipNoise := tbsclPeriodicFBM(u, v, tbsclMaxInt(8, opts.Repeat*3), 3, seed^0x2236)
			localJoint := jointHalfWidth * (0.80 + 0.45*chipNoise)
			localBevel := bevelWidth * (0.85 + 0.35*chipNoise)

			// Smoothly transition from deep joint crevice -> beveled shoulder -> flat/cupped column top.
			jointMask := 1.0 - tbsclSmoothstep(localJoint*0.45, localJoint*1.35, edgeNorm)
			bevelT := tbsclSmoothstep(localJoint*0.85, localJoint+localBevel, edgeNorm)
			if opts.Style == "coastal" {
				// Rounder parabolic shoulder for wave-worn basalt.
				bevelT = math.Pow(bevelT, 0.72)
			} else if opts.Style == "causeway" {
				bevelT = math.Pow(bevelT, 0.88)
			} else {
				// Sharper fractured shoulder for volcanic rift basalt.
				bevelT = math.Pow(bevelT, 1.08)
			}

			// Column cap height: stepped elevation + subtle fracture tilt + ball-and-socket cupping.
			tilt := (hit.dx*hit.cell.tiltX + hit.dy*hit.cell.tiltY) * scaleF * 0.055
			cup := hit.cell.cupDepth * (1.0 - tbsclClamp01(radNorm*radNorm*3.2))
			capElev := hit.cell.elevation + tilt + cup

			// Fine vesicular basalt micro-relief and pitting.
			vesiclePit := 0.0
			if poreNoise < 0.18+0.12*wear {
				vesiclePit = (0.18 + 0.12*wear - poreNoise) * 0.22
			}
			microRelief := (grainNoise-0.5)*0.045 + (fineNoise-0.5)*0.022 - vesiclePit
			if opts.Style == "coastal" {
				microRelief *= 0.65 // Water-smoothed stone surface.
			}

			// Secondary internal cooling fracture cracks across column caps.
			crackRidged := 1.0 - math.Abs(2.0*tbsclPeriodicFBM(u+hit.cell.crackPhase*0.13, v+hit.cell.crackPhase*0.07, tbsclMaxInt(6, opts.Repeat*2), 3, seed^0x3311)-1.0)
			crackThresh := 0.90 - 0.08*wear
			if opts.Style == "rift" {
				crackThresh = 0.85 - 0.09*wear
			} else if opts.Style == "coastal" {
				crackThresh = 0.93 - 0.05*wear
			}
			crackMask := tbsclSmoothstep(crackThresh, 0.985, crackRidged) * bevelT

			// Crevice floor depth and final height composition.
			creviceFloor := 0.04 + 0.08*grainNoise
			if opts.Style == "coastal" {
				creviceFloor = 0.10 + 0.09*grainNoise
			} else if opts.Style == "rift" {
				creviceFloor = 0.02 + 0.06*grainNoise
			}

			h := tbsclLerp(creviceFloor, capElev+microRelief, bevelT)
			h -= crackMask * (0.09 + 0.08*wear)
			h = tbsclClamp01(h)

			// Step shadow factor when a taller neighbor column looms over this rim.
			stepOcc := 0.0
			if hit.neighborStep > 0.02 {
				rimProximity := 1.0 - tbsclSmoothstep(0.0, localBevel*1.8, edgeNorm)
				stepOcc = tbsclClamp01(hit.neighborStep * 2.4 * rimProximity)
			}

			// Compute style-specific albedo and roughness.
			var col tbsclRGB
			var rough float64

			bevelRim := tbsclSmoothstep(localJoint*0.9, localJoint+localBevel*0.55, edgeNorm) *
				(1.0 - tbsclSmoothstep(localJoint+localBevel*0.45, localJoint+localBevel*1.35, edgeNorm))

			switch opts.Style {
			case "causeway":
				baseDark := tbsclRGB{0.145, 0.155, 0.172}
				baseMid := tbsclRGB{0.215, 0.228, 0.248}
				baseWarm := tbsclRGB{0.245, 0.232, 0.218}
				rock := tbsclLerpRGB(baseDark, baseMid, 0.25+0.60*hit.cell.shade)
				rock = tbsclLerpRGB(rock, baseWarm, 0.28*hit.cell.warmth)
				if hasTint {
					rock = tbsclApplyTint(rock, tintColor)
				}

				// Fine mineral grain variation and pale abraded bevel edges.
				grainTone := 0.86 + 0.28*grainNoise + 0.10*(fineNoise-0.5)
				rock = tbsclScaleRGB(rock, grainTone)
				bevelLight := tbsclLerpRGB(rock, tbsclRGB{0.39, 0.41, 0.43}, 0.24+0.26*wear)
				rock = tbsclLerpRGB(rock, bevelLight, bevelRim)

				// Subtle weathered mineral dust & dry lichen flecks.
				dustMask := tbsclClamp01((macroNoise-0.46)*2.1*wear) * bevelT
				dustCol := tbsclRGB{0.36, 0.34, 0.30}
				rock = tbsclLerpRGB(rock, dustCol, dustMask*0.42)

				// Darken pores, internal cracks, and deep cooling joints.
				rock = tbsclScaleRGB(rock, 1.0-vesiclePit*2.2)
				creviceCol := tbsclRGB{0.045, 0.050, 0.058}
				col = tbsclLerpRGB(rock, creviceCol, tbsclClamp01(jointMask*0.92+crackMask*0.65))

				rough = 0.74 + 0.12*(1.0-grainNoise) + 0.06*wear - 0.10*bevelRim + 0.12*jointMask + 0.08*dustMask

			case "coastal":
				wetDark := tbsclRGB{0.085, 0.105, 0.128}
				wetMid := tbsclRGB{0.145, 0.175, 0.205}
				rock := tbsclLerpRGB(wetDark, wetMid, 0.20+0.65*hit.cell.shade)
				if hasTint {
					rock = tbsclApplyTint(rock, tintColor)
				}
				rock = tbsclScaleRGB(rock, 0.88+0.24*grainNoise)

				// Salt-spray pale mineral rings along upper bevels and evaporated cap halos.
				ringBand := math.Exp(-math.Pow((edgeNorm-(localJoint+localBevel*0.85))/(0.065+0.03*wear), 2.0))
				saltNoise := tbsclPeriodicFBM(u, v, tbsclMaxInt(10, opts.Repeat*4), 3, seed^0x8842)
				saltMask := tbsclClamp01((ringBand*(0.55+0.45*hit.cell.saltBias) + (saltNoise-0.58)*0.9) * (0.35 + 0.75*wear) * bevelT)
				saltCol := tbsclRGB{0.62, 0.65, 0.66}
				rock = tbsclLerpRGB(rock, saltCol, saltMask*0.68)

				// Olive-green sea algae nestled in deep inter-column joints and low tide shelves.
				algaeNoise := tbsclPeriodicFBM(u, v, tbsclMaxInt(8, opts.Repeat*3), 3, seed^0x4491)
				lowColFactor := tbsclClamp01((0.68 - hit.cell.elevation) * 2.2)
				algaeJoint := tbsclClamp01((jointMask*1.25 + (1.0-bevelT)*0.75 + lowColFactor*0.35*bevelRim) * (0.45 + 0.55*algaeNoise) * (0.55 + 0.45*hit.cell.algaeBias))
				algaeCol := tbsclLerpRGB(tbsclRGB{0.16, 0.24, 0.10}, tbsclRGB{0.31, 0.38, 0.16}, algaeNoise)
				creviceCol := tbsclRGB{0.035, 0.048, 0.052}

				col = tbsclLerpRGB(rock, creviceCol, tbsclClamp01(jointMask*0.85+crackMask*0.50))
				col = tbsclLerpRGB(col, algaeCol, tbsclClamp01(algaeJoint*0.85))

				// Slick wet low-roughness Atlantic sea-stack basalt caps, rougher salt & algae.
				wetRough := 0.24 + 0.14*grainNoise + 0.05*wear - 0.05*bevelRim
				rough = wetRough
				rough = tbsclLerp(rough, 0.68+0.10*fineNoise, saltMask*0.75)
				rough = tbsclLerp(rough, 0.76+0.10*algaeNoise, tbsclClamp01(algaeJoint*0.85))

			case "rift":
				obsDark := tbsclRGB{0.055, 0.058, 0.068}
				obsMid := tbsclRGB{0.105, 0.110, 0.125}
				rock := tbsclLerpRGB(obsDark, obsMid, 0.25+0.60*hit.cell.shade)
				if hasTint {
					rock = tbsclApplyTint(rock, tintColor)
				}
				rock = tbsclScaleRGB(rock, 0.85+0.30*grainNoise)

				// Scorched volcanic ash dusted on column caps and shallow depressions.
				ashNoise := tbsclPeriodicFBM(u, v, tbsclMaxInt(6, opts.Repeat*3), 4, seed^0x7719)
				ashMask := tbsclClamp01((ashNoise-0.40+0.25*hit.cell.ashBias)*(0.35+0.85*wear)) * bevelT
				ashCol := tbsclRGB{0.28, 0.26, 0.25}
				rock = tbsclLerpRGB(rock, ashCol, ashMask*0.62)

				// Incandescent amber-orange cooling magma glow in the deepest joint crevices and cracks.
				magmaPulse := tbsclPeriodicFBM(u, v, tbsclMaxInt(6, opts.Repeat*2), 3, seed^0x9931)
				deepJoint := 1.0 - tbsclSmoothstep(localJoint*0.18, localJoint*0.95, edgeNorm)
				heatGlow := tbsclClamp01((deepJoint*0.95 + crackMask*0.72) * (0.58 + 0.52*magmaPulse))
				heatRim := tbsclClamp01((1.0 - tbsclSmoothstep(localJoint*0.5, localJoint+localBevel*0.55, edgeNorm)) * (0.45 + 0.55*magmaPulse))

				magmaDeep := tbsclRGB{0.78, 0.16, 0.02}
				magmaHot := tbsclRGB{1.00, 0.48, 0.07}
				magmaCore := tbsclRGB{1.00, 0.76, 0.24}
				magmaCol := tbsclLerpRGB(magmaDeep, magmaHot, tbsclSmoothstep(0.20, 0.72, heatGlow))
				magmaCol = tbsclLerpRGB(magmaCol, magmaCore, tbsclSmoothstep(0.68, 0.98, heatGlow))

				// Warm heat bloom on dark fractured rim walls adjacent to the glowing seam.
				warmWall := tbsclLerpRGB(rock, tbsclRGB{0.34, 0.11, 0.04}, heatRim*0.45)
				col = tbsclLerpRGB(warmWall, magmaCol, tbsclSmoothstep(0.15, 0.75, heatGlow))

				// Semi-vitreous obsidian stone, matte scorched ash, glossy molten magma seams.
				rough = 0.44 + 0.14*grainNoise - 0.06*bevelRim
				rough = tbsclLerp(rough, 0.86+0.08*fineNoise, ashMask*0.80)
				rough = tbsclLerp(rough, 0.20+0.08*(1.0-magmaPulse), tbsclSmoothstep(0.25, 0.80, heatGlow))
			}

			idx := y*sizeW + x
			heights[idx] = h
			roughVals[idx] = tbsclClamp01(rough)
			jointMasks[idx] = jointMask
			stepOccs[idx] = stepOcc
			albedoBuf[idx] = tbsclClampRGB(col)
		}
	}

	// Build output images.
	rect := image.Rect(0, 0, sizeW, sizeH)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	// AO sampling offsets (periodic multi-ring cavity occlusion).
	r1 := tbsclMaxInt(1, min(sizeW, sizeH)/128)
	r2 := tbsclMaxInt(2, min(sizeW, sizeH)/48)
	aoOffsets := [][2]int{
		{r1, 0}, {-r1, 0}, {0, r1}, {0, -r1},
		{r1, r1}, {-r1, r1}, {r1, -r1}, {-r1, -r1},
		{r2, 0}, {-r2, 0}, {0, r2}, {0, -r2},
	}

	var sumLuma, sumLuma2, sumHeight, sumRough, sumAO float64

	for y := 0; y < sizeH; y++ {
		ym := (y - 1 + sizeH) % sizeH
		yp := (y + 1) % sizeH
		for x := 0; x < sizeW; x++ {
			xm := (x - 1 + sizeW) % sizeW
			xp := (x + 1) % sizeW
			idx := y*sizeW + x

			// Albedo.
			c := albedoBuf[idx]
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tbsclToByte(c.r),
				G: tbsclToByte(c.g),
				B: tbsclToByte(c.b),
				A: 255,
			})
			luma := 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
			sumLuma += luma
			sumLuma2 += luma * luma

			// Height.
			h := heights[idx]
			hb := tbsclToByte(h)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})
			sumHeight += h

			// Roughness.
			rv := roughVals[idx]
			rb := tbsclToByte(rv)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})
			sumRough += rv

			// Tangent-space normal via periodic 3x3 Sobel filter on heightfield.
			tl := heights[ym*sizeW+xm]
			tc := heights[ym*sizeW+x]
			tr := heights[ym*sizeW+xp]
			ml := heights[y*sizeW+xm]
			mr := heights[y*sizeW+xp]
			bl := heights[yp*sizeW+xm]
			bc := heights[yp*sizeW+x]
			br := heights[yp*sizeW+xp]

			dhdx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			dhdy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nxv := -dhdx * normalStrength
			nyv := -dhdy * normalStrength
			nzv := 1.0
			invLen := 1.0 / math.Sqrt(nxv*nxv+nyv*nyv+nzv*nzv)
			nxv *= invLen
			nyv *= invLen
			nzv *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tbsclToByte(nxv*0.5 + 0.5),
				G: tbsclToByte(nyv*0.5 + 0.5),
				B: tbsclToByte(nzv*0.5 + 0.5),
				A: 255,
			})

			// Ambient occlusion from horizon height cavity + analytical joint crevice + step walls.
			occ := 0.0
			for _, off := range aoOffsets {
				ox := (x + off[0] + sizeW) % sizeW
				oy := (y + off[1] + sizeH) % sizeH
				diff := heights[oy*sizeW+ox] - h
				if diff > 0 {
					occ += diff
				}
			}
			occ /= float64(len(aoOffsets))
			ao := 1.0 - occ*2.4 - jointMasks[idx]*0.58 - stepOccs[idx]*0.24
			ao = tbsclClamp(ao, 0.08, 1.0)
			ab := tbsclToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ab, G: ab, B: ab, A: 255})
			sumAO += ao
		}
	}

	n := float64(total)
	meanLuma := sumLuma / n
	variance := sumLuma2/n - meanLuma*meanLuma
	if variance < 0 {
		variance = 0
	}

	report := tbsclReport{
		Resolution:       [2]int{sizeW, sizeH},
		Style:            opts.Style,
		Repeat:           opts.Repeat,
		Tint:             opts.Tint,
		Wear:             wear,
		Seed:             opts.Seed,
		MeanLuminance:    tbsclRound4(meanLuma),
		ContrastStdDev:   tbsclRound4(math.Sqrt(variance)),
		MeanHeight:       tbsclRound4(sumHeight / n),
		MeanRoughness:    tbsclRound4(sumRough / n),
		MeanAO:           tbsclRound4(sumAO / n),
		SeamlessEdgeDiff: tbsclRound4(tbsclComputeSeamlessDiff(albedoImg)),
	}
	if sizeW == sizeH {
		report.Size = sizeW
	}

	return tbsclMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report:    report,
	}, nil
}

func tbsclComputeSeamlessDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		i0 := img.PixOffset(0, y)
		i1 := img.PixOffset(w-1, y)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[i0+c])-float64(img.Pix[i1+c])) / 255.0
		}
		count += 3
	}
	for x := 0; x < w; x++ {
		i0 := img.PixOffset(x, 0)
		i1 := img.PixOffset(x, h-1)
		for c := 0; c < 3; c++ {
			sum += math.Abs(float64(img.Pix[i0+c])-float64(img.Pix[i1+c])) / 255.0
		}
		count += 3
	}
	return sum / float64(count)
}

func tbsclApplyTint(base, tint tbsclRGB) tbsclRGB {
	baseLuma := 0.2126*base.r + 0.7152*base.g + 0.0722*base.b
	tintLuma := 0.2126*tint.r + 0.7152*tint.g + 0.0722*tint.b
	scale := 1.0
	if tintLuma > 1e-4 {
		scale = tbsclClamp(baseLuma/tintLuma, 0.35, 2.2)
	}
	scaled := tbsclRGB{
		r: tbsclClamp01(tint.r * scale),
		g: tbsclClamp01(tint.g * scale),
		b: tbsclClamp01(tint.b * scale),
	}
	return tbsclLerpRGB(base, scaled, 0.72)
}

func tbsclPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	period := basePeriod
	for o := 0; o < octaves; o++ {
		sum += amp * tbsclPeriodicValue(u, v, period, seed+uint64(o)*0x9e3779b97f4a7c15)
		norm += amp
		amp *= 0.5
		period *= 2
	}
	if norm == 0 {
		return 0
	}
	return sum / norm
}

func tbsclPeriodicValue(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	fx := u * float64(period)
	fy := v * float64(period)
	ix := int(math.Floor(fx))
	iy := int(math.Floor(fy))
	tx := fx - float64(ix)
	ty := fy - float64(iy)
	sx := tx * tx * (3.0 - 2.0*tx)
	sy := ty * ty * (3.0 - 2.0*ty)

	x0 := tbsclMod(ix, period)
	y0 := tbsclMod(iy, period)
	x1 := (x0 + 1) % period
	y1 := (y0 + 1) % period

	v00 := tbsclHash01(x0, y0, seed)
	v10 := tbsclHash01(x1, y0, seed)
	v01 := tbsclHash01(x0, y1, seed)
	v11 := tbsclHash01(x1, y1, seed)

	nx0 := tbsclLerp(v00, v10, sx)
	nx1 := tbsclLerp(v01, v11, sx)
	return tbsclLerp(nx0, nx1, sy)
}

func tbsclMixSeed(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tbsclHash01(x, y int, seed uint64) float64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^ (uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f)
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / float64(uint64(1)<<53))
}

func tbsclMod(a, n int) int {
	r := a % n
	if r < 0 {
		r += n
	}
	return r
}

func tbsclFloorDiv(a, n int) int {
	if a >= 0 {
		return a / n
	}
	return -((-a + n - 1) / n)
}

func tbsclWrap01(v float64) float64 {
	v -= math.Floor(v)
	if v >= 1.0 {
		return 0
	}
	return v
}

func tbsclClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tbsclClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tbsclLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tbsclSmoothstep(e0, e1, x float64) float64 {
	if e1 <= e0 {
		if x >= e1 {
			return 1
		}
		return 0
	}
	t := tbsclClamp01((x - e0) / (e1 - e0))
	return t * t * (3.0 - 2.0*t)
}

func tbsclLerpRGB(a, b tbsclRGB, t float64) tbsclRGB {
	return tbsclRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tbsclScaleRGB(c tbsclRGB, s float64) tbsclRGB {
	return tbsclRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tbsclClampRGB(c tbsclRGB) tbsclRGB {
	return tbsclRGB{
		r: tbsclClamp01(c.r),
		g: tbsclClamp01(c.g),
		b: tbsclClamp01(c.b),
	}
}

func tbsclToByte(v float64) uint8 {
	return uint8(math.Round(tbsclClamp01(v) * 255.0))
}

func tbsclRound4(v float64) float64 {
	return math.Round(v*10000.0) / 10000.0
}

func tbsclMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
