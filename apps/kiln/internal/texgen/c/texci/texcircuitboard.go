package texci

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
	tcrcbDefaultStyle  = "motherboard"
	tcrcbDefaultSize   = 512
	tcrcbMinSize       = 16
	tcrcbMaxSize       = 4096
	tcrcbDefaultRepeat = 2
	tcrcbMinRepeat     = 1
	tcrcbMaxRepeat     = 16
	tcrcbDefaultWear   = 0.20
	tcrcbDefaultSeed   = int64(42)
)

var tcrcbStyles = []string{"motherboard", "cyber", "vintage"}

var TexcircuitboardCommand = &clikit.Command{
	Name:    "texcircuitboard",
	Summary: "Synthesize seamless procedural PCB circuit board PBR textures (motherboard, cyber, vintage)",
	Define:  tcrcbDefine,
}

type tcrcbResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint,omitempty"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tcrcbOptions struct {
	Size    int
	Style   string
	Repeat  int
	Tint    string
	HasTint bool
	TintRGB tcrcbRGB
	Wear    float64
	Seed    int64
}

type tcrcbMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type tcrcbOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tcrcbRGB struct {
	r, g, b float64
}

type tcrcbStyleSpec struct {
	name            string
	maskBase        tcrcbRGB
	maskDark        tcrcbRGB
	traceColor      tcrcbRGB
	traceAccent     tcrcbRGB
	padColor        tcrcbRGB
	pinColor        tcrcbRGB
	icBody          tcrcbRGB
	icMark          tcrcbRGB
	spreaderColor   tcrcbRGB
	silkColor       tcrcbRGB
	smdBody         tcrcbRGB
	wearColor       tcrcbRGB
	holeColor       tcrcbRGB
	maskRough       float64
	traceRough      float64
	padRough        float64
	icRough         float64
	defaultWear     float64
	traceWidth      float64
	viaOuterRadius  float64
	viaInnerRadius  float64
	normalStrength  float64
	hasGlowingBus   bool
	hasHeatSpreader bool
	isVintage       bool
	microViaGrid    bool
}

type tcrcbChip struct {
	cx, cy     float64 // center in grid coordinates [0, gridN)
	hw, hh     float64 // half-width and half-height in grid units
	pinsX      int     // pins along top/bottom edges
	pinsY      int     // pins along left/right edges
	isSpreader bool    // brushed metal heat-spreader die pad
	isDIP      bool    // dual-in-line package (pins on two sides only)
	pin1Corner int     // 0..3
	tone       float64
}

type tcrcbSMD struct {
	cx, cy float64
	hw, hh float64
	horiz  bool
	isCap  bool
	tone   float64
}

type tcrcbTraceSeg struct {
	x0, y0 float64 // start in grid coordinates
	x1, y1 float64 // end in grid coordinates (short local delta, wrapped via min-image)
	width  float64
	accent bool
}

type tcrcbVia struct {
	x, y   float64
	rOuter float64
	rInner float64
	accent bool
}

type tcrcbBoard struct {
	gridN     int
	chips     []tcrcbChip
	smds      []tcrcbSMD
	traces    []tcrcbTraceSeg
	vias      []tcrcbVia
	traceGrid [][]int // spatial bucket per cell (gridN * gridN)
	viaGrid   [][]int
	chipGrid  [][]int
	smdGrid   [][]int
}

func tcrcbDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		size      int
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for PBR PNG maps (required)")
	fs.StringVar(&style, "style", tcrcbDefaultStyle, "circuit board `style` ("+strings.Join(tcrcbStyles, ", ")+")")
	fs.IntVar(&size, "size", tcrcbDefaultSize, fmt.Sprintf("square texture `resolution` in pixels (%d..%d)", tcrcbMinSize, tcrcbMaxSize))
	fs.IntVar(&repeat, "repeat", tcrcbDefaultRepeat, fmt.Sprintf("periodic circuit tile `repeats` per axis (%d..%d)", tcrcbMinRepeat, tcrcbMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex tint applied to the solder mask")
	fs.Float64Var(&wear, "wear", tcrcbDefaultWear, "surface oxidation, flux residue, and micro-scratch `wear` (0..1; uses style default when omitted)")
	fs.Int64Var(&seed, "seed", tcrcbDefaultSeed, "deterministic integer `seed` for circuit layout and patina")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex circuitboard takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex circuitboard requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		spec, ok := tcrcbLookupStyle(style)
		if !ok {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tcrcbStyles, ", "), style)
		}

		if size < tcrcbMinSize || size > tcrcbMaxSize {
			return clikit.Usagef("-size must be between %d and %d, got %d", tcrcbMinSize, tcrcbMaxSize, size)
		}
		if repeat < tcrcbMinRepeat || repeat > tcrcbMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tcrcbMinRepeat, tcrcbMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		wearExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "wear" {
				wearExplicit = true
			}
		})
		if !wearExplicit {
			wear = spec.defaultWear
		}

		tint = strings.TrimSpace(tint)
		var hasTint bool
		var tintRGB tcrcbRGB
		if tint != "" {
			parsed, normHex, err := tcrcbParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			hasTint = true
			tintRGB = parsed
			tint = normHex
		}

		opts := tcrcbOptions{
			Size:    size,
			Style:   style,
			Repeat:  repeat,
			Tint:    tint,
			HasTint: hasTint,
			TintRGB: tintRGB,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tcrcbSynthesize(opts)
		paths := tcrcbResolvePaths(outPrefix)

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
			if err := tcrcbWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tcrcbResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texcircuitboard"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Size:             opts.Size,
			Style:            opts.Style,
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Size, opts.Size, opts.Style, opts.Repeat, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tcrcbLookupStyle(style string) (tcrcbStyleSpec, bool) {
	switch style {
	case "motherboard":
		return tcrcbStyleSpec{
			name:            "motherboard",
			maskBase:        tcrcbRGB{0.055, 0.285, 0.145},
			maskDark:        tcrcbRGB{0.032, 0.180, 0.088},
			traceColor:      tcrcbRGB{0.115, 0.445, 0.215},
			traceAccent:     tcrcbRGB{0.780, 0.620, 0.240},
			padColor:        tcrcbRGB{0.880, 0.720, 0.280},
			pinColor:        tcrcbRGB{0.780, 0.805, 0.835},
			icBody:          tcrcbRGB{0.085, 0.090, 0.098},
			icMark:          tcrcbRGB{0.420, 0.440, 0.460},
			spreaderColor:   tcrcbRGB{0.680, 0.700, 0.730},
			silkColor:       tcrcbRGB{0.900, 0.920, 0.900},
			smdBody:         tcrcbRGB{0.340, 0.230, 0.140},
			wearColor:       tcrcbRGB{0.240, 0.220, 0.160},
			holeColor:       tcrcbRGB{0.020, 0.025, 0.022},
			maskRough:       0.28,
			traceRough:      0.22,
			padRough:        0.18,
			icRough:         0.68,
			defaultWear:     0.15,
			traceWidth:      0.13,
			viaOuterRadius:  0.29,
			viaInnerRadius:  0.12,
			normalStrength:  2.8,
			hasGlowingBus:   false,
			hasHeatSpreader: false,
			isVintage:       false,
			microViaGrid:    false,
		}, true
	case "cyber":
		return tcrcbStyleSpec{
			name:            "cyber",
			maskBase:        tcrcbRGB{0.055, 0.062, 0.078},
			maskDark:        tcrcbRGB{0.028, 0.032, 0.044},
			traceColor:      tcrcbRGB{0.780, 0.600, 0.210},
			traceAccent:     tcrcbRGB{0.120, 0.840, 0.920},
			padColor:        tcrcbRGB{0.920, 0.740, 0.260},
			pinColor:        tcrcbRGB{0.760, 0.780, 0.820},
			icBody:          tcrcbRGB{0.075, 0.082, 0.096},
			icMark:          tcrcbRGB{0.220, 0.780, 0.860},
			spreaderColor:   tcrcbRGB{0.580, 0.620, 0.670},
			silkColor:       tcrcbRGB{0.520, 0.680, 0.740},
			smdBody:         tcrcbRGB{0.140, 0.160, 0.200},
			wearColor:       tcrcbRGB{0.180, 0.190, 0.210},
			holeColor:       tcrcbRGB{0.015, 0.018, 0.024},
			maskRough:       0.40,
			traceRough:      0.20,
			padRough:        0.16,
			icRough:         0.56,
			defaultWear:     0.12,
			traceWidth:      0.11,
			viaOuterRadius:  0.24,
			viaInnerRadius:  0.095,
			normalStrength:  2.6,
			hasGlowingBus:   true,
			hasHeatSpreader: true,
			isVintage:       false,
			microViaGrid:    true,
		}, true
	case "vintage":
		return tcrcbStyleSpec{
			name:            "vintage",
			maskBase:        tcrcbRGB{0.340, 0.300, 0.145},
			maskDark:        tcrcbRGB{0.230, 0.195, 0.090},
			traceColor:      tcrcbRGB{0.580, 0.560, 0.450},
			traceAccent:     tcrcbRGB{0.700, 0.690, 0.620},
			padColor:        tcrcbRGB{0.760, 0.750, 0.680},
			pinColor:        tcrcbRGB{0.680, 0.660, 0.600},
			icBody:          tcrcbRGB{0.110, 0.105, 0.098},
			icMark:          tcrcbRGB{0.660, 0.620, 0.500},
			spreaderColor:   tcrcbRGB{0.580, 0.550, 0.460},
			silkColor:       tcrcbRGB{0.840, 0.790, 0.640},
			smdBody:         tcrcbRGB{0.520, 0.340, 0.190},
			wearColor:       tcrcbRGB{0.310, 0.210, 0.100},
			holeColor:       tcrcbRGB{0.045, 0.038, 0.025},
			maskRough:       0.54,
			traceRough:      0.34,
			padRough:        0.28,
			icRough:         0.72,
			defaultWear:     0.38,
			traceWidth:      0.20,
			viaOuterRadius:  0.38,
			viaInnerRadius:  0.15,
			normalStrength:  3.1,
			hasGlowingBus:   false,
			hasHeatSpreader: false,
			isVintage:       true,
			microViaGrid:    false,
		}, true
	default:
		return tcrcbStyleSpec{}, false
	}
}

func tcrcbParseHexColor(s string) (tcrcbRGB, string, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) == 3 {
		raw = string([]byte{raw[0], raw[0], raw[1], raw[1], raw[2], raw[2]})
	}
	if len(raw) != 6 {
		return tcrcbRGB{}, "", fmt.Errorf("expected #RRGGBB or #RGB hex color, got %q", s)
	}
	v, err := strconv.ParseUint(raw, 16, 32)
	if err != nil {
		return tcrcbRGB{}, "", fmt.Errorf("invalid hex color %q", s)
	}
	r := float64((v>>16)&0xff) / 255.0
	g := float64((v>>8)&0xff) / 255.0
	b := float64(v&0xff) / 255.0
	return tcrcbRGB{r, g, b}, "#" + strings.ToUpper(raw), nil
}

func tcrcbResolvePaths(outPrefix string) tcrcbOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tcrcbOutputPaths{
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
	return tcrcbOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tcrcbBuildBoard(opts tcrcbOptions, spec tcrcbStyleSpec) *tcrcbBoard {
	const tileCells = 16
	gridN := opts.Repeat * tileCells
	b := &tcrcbBoard{
		gridN:     gridN,
		traceGrid: make([][]int, gridN*gridN),
		viaGrid:   make([][]int, gridN*gridN),
		chipGrid:  make([][]int, gridN*gridN),
		smdGrid:   make([][]int, gridN*gridN),
	}

	occupied := make([]bool, gridN*gridN)
	markRect := func(x0, y0, w, h int) {
		for dy := 0; dy < h; dy++ {
			yy := (y0 + dy + gridN*4) % gridN
			for dx := 0; dx < w; dx++ {
				xx := (x0 + dx + gridN*4) % gridN
				occupied[yy*gridN+xx] = true
			}
		}
	}
	isRectFree := func(x0, y0, w, h int) bool {
		for dy := 0; dy < h; dy++ {
			yy := (y0 + dy + gridN*4) % gridN
			for dx := 0; dx < w; dx++ {
				xx := (x0 + dx + gridN*4) % gridN
				if occupied[yy*gridN+xx] {
					return false
				}
			}
		}
		return true
	}

	seedU := uint64(opts.Seed) ^ 0x50434231

	// Place IC packages per repeat tile (periodic across repeat blocks).
	for ty := 0; ty < opts.Repeat; ty++ {
		for tx := 0; tx < opts.Repeat; tx++ {
			tileID := uint64(ty*opts.Repeat + tx)
			ox := tx * tileCells
			oy := ty * tileCells

			// Primary large QFP / DIP / heat-spreader IC in each macro tile.
			jx := int(math.Floor(tcrcbHash1(tileID*7+1, seedU) * 4.0))
			jy := int(math.Floor(tcrcbHash1(tileID*7+2, seedU) * 4.0))
			cw, ch := 5, 5
			isDIP := false
			isSpreader := false
			if spec.isVintage {
				if tcrcbHash1(tileID*7+3, seedU) > 0.5 {
					cw, ch = 6, 3
				} else {
					cw, ch = 3, 6
				}
				isDIP = true
			} else if spec.hasHeatSpreader && tcrcbHash1(tileID*7+4, seedU) > 0.35 {
				cw, ch = 5, 5
				isSpreader = true
			}

			x0 := (ox + 2 + jx) % gridN
			y0 := (oy + 2 + jy) % gridN
			if isRectFree(x0-1, y0-1, cw+2, ch+2) {
				markRect(x0-1, y0-1, cw+2, ch+2)
				pinsX := cw * 2
				pinsY := ch * 2
				if isDIP {
					if cw > ch {
						pinsY = 0
						pinsX = cw
					} else {
						pinsX = 0
						pinsY = ch
					}
				}
				chip := tcrcbChip{
					cx:         math.Mod(float64(x0)+float64(cw)*0.5, float64(gridN)),
					cy:         math.Mod(float64(y0)+float64(ch)*0.5, float64(gridN)),
					hw:         float64(cw)*0.5 - 0.35,
					hh:         float64(ch)*0.5 - 0.35,
					pinsX:      pinsX,
					pinsY:      pinsY,
					isSpreader: isSpreader,
					isDIP:      isDIP,
					pin1Corner: int(tcrcbHash1(tileID*7+5, seedU) * 4.0),
					tone:       tcrcbHash1(tileID*7+6, seedU),
				}
				idx := len(b.chips)
				b.chips = append(b.chips, chip)
				b.indexChip(idx, x0-1, y0-1, cw+2, ch+2)
			}

			// Secondary smaller IC package in opposite quadrant.
			sx := (ox + 10 + int(tcrcbHash1(tileID*11+1, seedU)*3.0)) % gridN
			sy := (oy + 10 + int(tcrcbHash1(tileID*11+2, seedU)*3.0)) % gridN
			scw, sch := 3, 3
			if spec.isVintage {
				scw, sch = 4, 2
			}
			if isRectFree(sx-1, sy-1, scw+2, sch+2) {
				markRect(sx-1, sy-1, scw+2, sch+2)
				chip := tcrcbChip{
					cx:         math.Mod(float64(sx)+float64(scw)*0.5, float64(gridN)),
					cy:         math.Mod(float64(sy)+float64(sch)*0.5, float64(gridN)),
					hw:         float64(scw)*0.5 - 0.30,
					hh:         float64(sch)*0.5 - 0.30,
					pinsX:      scw * 2,
					pinsY:      sch * 2,
					isSpreader: false,
					isDIP:      spec.isVintage,
					pin1Corner: int(tcrcbHash1(tileID*11+3, seedU) * 4.0),
					tone:       tcrcbHash1(tileID*11+4, seedU),
				}
				if spec.isVintage {
					chip.pinsX = scw
					chip.pinsY = 0
				}
				idx := len(b.chips)
				b.chips = append(b.chips, chip)
				b.indexChip(idx, sx-1, sy-1, scw+2, sch+2)
			}

			// Discrete SMD resistors & capacitors in open pockets.
			for k := 0; k < 5; k++ {
				hBase := tileID*31 + uint64(k*5)
				rx := (ox + int(tcrcbHash1(hBase+1, seedU^0x19a3)*float64(tileCells))) % gridN
				ry := (oy + int(tcrcbHash1(hBase+2, seedU^0x19a3)*float64(tileCells))) % gridN
				horiz := tcrcbHash1(hBase+3, seedU^0x19a3) > 0.5
				rw, rh := 1, 2
				if horiz {
					rw, rh = 2, 1
				}
				if !isRectFree(rx, ry, rw, rh) {
					continue
				}
				markRect(rx, ry, rw, rh)
				smd := tcrcbSMD{
					cx:    math.Mod(float64(rx)+float64(rw)*0.5, float64(gridN)),
					cy:    math.Mod(float64(ry)+float64(rh)*0.5, float64(gridN)),
					hw:    float64(rw) * 0.36,
					hh:    float64(rh) * 0.36,
					horiz: horiz,
					isCap: tcrcbHash1(hBase+4, seedU^0x19a3) > 0.45,
					tone:  tcrcbHash1(hBase+5, seedU^0x19a3),
				}
				idx := len(b.smds)
				b.smds = append(b.smds, smd)
				b.indexSMD(idx, rx-1, ry-1, rw+2, rh+2)
			}
		}
	}

	// Route multi-lane 45-degree mitered copper trace buses and signal runs across the torus.
	dirs := [8][2]int{
		{1, 0}, {1, 1}, {0, 1}, {-1, 1},
		{-1, 0}, {-1, -1}, {0, -1}, {1, -1},
	}

	traceUsed := make([]bool, gridN*gridN)
	numRuns := gridN * 3
	if spec.isVintage {
		numRuns = gridN * 2
	}

	for r := 0; r < numRuns; r++ {
		rid := uint64(r)
		sx := int(tcrcbHash1(rid*13+1, seedU^0x7711) * float64(gridN))
		sy := int(tcrcbHash1(rid*13+2, seedU^0x7711) * float64(gridN))
		if occupied[sy*gridN+sx] || traceUsed[sy*gridN+sx] {
			continue
		}

		// Start with an orthogonal direction (0, 2, 4, or 6).
		dirIdx := int(tcrcbHash1(rid*13+3, seedU^0x7711)*4.0) * 2
		isBus := !spec.isVintage && tcrcbHash1(rid*13+4, seedU^0x7711) < 0.35
		isAccent := spec.hasGlowingBus && tcrcbHash1(rid*13+5, seedU^0x7711) < 0.32
		if !spec.hasGlowingBus && tcrcbHash1(rid*13+5, seedU^0x7711) < 0.14 {
			isAccent = true
		}

		lanes := 1
		if isBus {
			lanes = 2 + int(tcrcbHash1(rid*13+6, seedU^0x7711)*2.0)
		}
		maxSteps := 8 + int(tcrcbHash1(rid*13+7, seedU^0x7711)*14.0)

		cx, cy := sx, sy
		stepsTaken := 0

		// Place starting via pad.
		b.addVia(float64(cx)+0.5, float64(cy)+0.5, spec.viaOuterRadius, spec.viaInnerRadius, isAccent)

		for step := 0; step < maxSteps; step++ {
			// Occasionally turn by +/- 45 degrees for authentic PCB mitered routing.
			turnRoll := tcrcbHash1(rid*97+uint64(step*3+1), seedU^0x33aa)
			if step > 0 && turnRoll < 0.28 {
				if turnRoll < 0.14 {
					dirIdx = (dirIdx + 1) & 7
				} else {
					dirIdx = (dirIdx + 7) & 7
				}
			}

			dx, dy := dirs[dirIdx][0], dirs[dirIdx][1]
			nx := (cx + dx + gridN) % gridN
			ny := (cy + dy + gridN) % gridN

			if occupied[ny*gridN+nx] {
				// Try a 45-degree deflection to avoid IC footprint.
				altDir := (dirIdx + 1) & 7
				adx, ady := dirs[altDir][0], dirs[altDir][1]
				anx := (cx + adx + gridN) % gridN
				any := (cy + ady + gridN) % gridN
				if occupied[any*gridN+anx] {
					break
				}
				dirIdx = altDir
				dx, dy = adx, ady
				nx, ny = anx, any
			}

			traceUsed[cy*gridN+cx] = true
			traceUsed[ny*gridN+nx] = true

			// Perpendicular unit vector for parallel bus lanes.
			segLen := math.Hypot(float64(dx), float64(dy))
			px := -float64(dy) / segLen
			py := float64(dx) / segLen

			laneWidth := spec.traceWidth
			laneSpacing := 0.28
			if lanes > 1 {
				laneWidth = spec.traceWidth * 0.72
				laneSpacing = 0.23
			}

			for l := 0; l < lanes; l++ {
				off := (float64(l) - float64(lanes-1)*0.5) * laneSpacing
				x0 := tcrcbWrapFloat(float64(cx)+0.5+px*off, float64(gridN))
				y0 := tcrcbWrapFloat(float64(cy)+0.5+py*off, float64(gridN))
				x1 := tcrcbWrapFloat(float64(cx+dx)+0.5+px*off, float64(gridN))
				y1 := tcrcbWrapFloat(float64(cy+dy)+0.5+py*off, float64(gridN))
				b.addTrace(tcrcbTraceSeg{
					x0:     x0,
					y0:     y0,
					x1:     x1,
					y1:     y1,
					width:  laneWidth,
					accent: isAccent && (l == 0 || lanes == 1),
				})
			}

			cx, cy = nx, ny
			stepsTaken++
		}

		if stepsTaken > 0 {
			b.addVia(float64(cx)+0.5, float64(cy)+0.5, spec.viaOuterRadius, spec.viaInnerRadius, isAccent)
		}
	}

	// Add dense micro-via stitch grids in unoccupied zones (especially for cyber, subtle for motherboard).
	viaStep := 4
	viaStart := 1
	if spec.microViaGrid {
		viaStep = 2
	}
	for gy := viaStart; gy < gridN; gy += viaStep {
		for gx := viaStart; gx < gridN; gx += viaStep {
			if occupied[gy*gridN+gx] {
				continue
			}
			roll := tcrcbHash2(uint64(gx), uint64(gy), seedU^0x55f0)
			threshold := 0.22
			if spec.microViaGrid {
				threshold = 0.42
			} else if spec.isVintage {
				threshold = 0.18
			}
			if roll < threshold {
				rOut := spec.viaOuterRadius * 0.85
				rIn := spec.viaInnerRadius * 0.85
				if spec.microViaGrid {
					rOut = spec.viaOuterRadius * 0.78
					rIn = spec.viaInnerRadius * 0.78
				}
				b.addVia(float64(gx)+0.5, float64(gy)+0.5, rOut, rIn, spec.hasGlowingBus && roll < 0.08)
			}
		}
	}

	return b
}

func (b *tcrcbBoard) indexChip(idx, x0, y0, w, h int) {
	n := b.gridN
	for dy := -1; dy <= h; dy++ {
		yy := (y0 + dy + n*4) % n
		for dx := -1; dx <= w; dx++ {
			xx := (x0 + dx + n*4) % n
			cell := yy*n + xx
			b.chipGrid[cell] = append(b.chipGrid[cell], idx)
		}
	}
}

func (b *tcrcbBoard) indexSMD(idx, x0, y0, w, h int) {
	n := b.gridN
	for dy := 0; dy < h; dy++ {
		yy := (y0 + dy + n*4) % n
		for dx := 0; dx < w; dx++ {
			xx := (x0 + dx + n*4) % n
			cell := yy*n + xx
			b.smdGrid[cell] = append(b.smdGrid[cell], idx)
		}
	}
}

func (b *tcrcbBoard) addTrace(seg tcrcbTraceSeg) {
	idx := len(b.traces)
	b.traces = append(b.traces, seg)
	n := b.gridN
	// Register in 3x3 cells around start and end points so wrapped lookups always find it.
	pts := [2][2]int{
		{int(math.Floor(seg.x0)) % n, int(math.Floor(seg.y0)) % n},
		{int(math.Floor(seg.x1)) % n, int(math.Floor(seg.y1)) % n},
	}
	seen := make(map[int]struct{}, 12)
	for _, pt := range pts {
		for dy := -1; dy <= 1; dy++ {
			yy := (pt[1] + dy + n) % n
			for dx := -1; dx <= 1; dx++ {
				xx := (pt[0] + dx + n) % n
				cell := yy*n + xx
				if _, ok := seen[cell]; !ok {
					seen[cell] = struct{}{}
					b.traceGrid[cell] = append(b.traceGrid[cell], idx)
				}
			}
		}
	}
}

func (b *tcrcbBoard) addVia(x, y, rOuter, rInner float64, accent bool) {
	idx := len(b.vias)
	b.vias = append(b.vias, tcrcbVia{
		x:      x,
		y:      y,
		rOuter: rOuter,
		rInner: rInner,
		accent: accent,
	})
	n := b.gridN
	cx := int(math.Floor(x)) % n
	cy := int(math.Floor(y)) % n
	for dy := -1; dy <= 1; dy++ {
		yy := (cy + dy + n) % n
		for dx := -1; dx <= 1; dx++ {
			xx := (cx + dx + n) % n
			cell := yy*n + xx
			b.viaGrid[cell] = append(b.viaGrid[cell], idx)
		}
	}
}

func tcrcbSynthesize(opts tcrcbOptions) tcrcbMaps {
	spec, _ := tcrcbLookupStyle(opts.Style)
	if opts.HasTint {
		// Blend user hex tint into solder mask while preserving dark/light value hierarchy.
		spec.maskBase = tcrcbLerpRGB(spec.maskBase, opts.TintRGB, 0.72)
		spec.maskDark = tcrcbRGB{spec.maskBase.r * 0.58, spec.maskBase.g * 0.58, spec.maskBase.b * 0.58}
		if opts.Style == "motherboard" {
			spec.traceColor = tcrcbRGB{
				tcrcbClamp01(spec.maskBase.r*1.45 + 0.05),
				tcrcbClamp01(spec.maskBase.g*1.45 + 0.06),
				tcrcbClamp01(spec.maskBase.b*1.45 + 0.04),
			}
		}
	}

	board := tcrcbBuildBoard(opts, spec)
	n := opts.Size
	total := n * n
	gridF := float64(board.gridN)
	seedU := uint64(opts.Seed)

	heights := make([]float64, total)
	albedoBuf := make([]tcrcbRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	// Pixel footprint in grid units for clean anti-aliasing.
	aa := math.Max(gridF/float64(n)*1.15, 0.015)

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) / float64(n)
		gy := v * gridF
		cyCell := int(math.Floor(gy)) % board.gridN

		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) / float64(n)
			gx := u * gridF
			cxCell := int(math.Floor(gx)) % board.gridN
			cellIdx := cyCell*board.gridN + cxCell

			// 1. Substrate: fiberglass FR-4 orthogonal weave + solder mask macro variation.
			weaveU := 0.5 + 0.5*math.Sin(u*float64(board.gridN)*8.0*math.Pi)
			weaveV := 0.5 + 0.5*math.Sin(v*float64(board.gridN)*8.0*math.Pi)
			weave := 0.5*(weaveU+weaveV) - 0.5
			macroN := tcrcbPeriodicFBM(u, v, board.gridN/4, seedU^0x1101)
			microN := tcrcbPeriodicNoise(u, v, board.gridN*2, seedU^0x2202)

			col := tcrcbLerpRGB(spec.maskDark, spec.maskBase, 0.35+0.65*macroN)
			col = tcrcbAddScalarRGB(col, weave*0.016+(microN-0.5)*0.015)
			hVal := 0.24 + weave*0.012 + (macroN-0.5)*0.018
			rough := spec.maskRough + (1.0-macroN)*0.06 + weave*0.02
			cavity := 0.08 * (1.0 - macroN)

			// 2. Routed copper traces.
			var bestTraceMask float64
			var bestTraceAccent bool
			for _, tIdx := range board.traceGrid[cellIdx] {
				seg := board.traces[tIdx]
				d := tcrcbPeriodicSegDist(gx, gy, seg.x0, seg.y0, seg.x1, seg.y1, gridF)
				m := 1.0 - tcrcbSmoothstep(seg.width*0.5-aa*0.6, seg.width*0.5+aa*0.9, d)
				if m > bestTraceMask {
					bestTraceMask = m
					bestTraceAccent = seg.accent
				}
			}
			if bestTraceMask > 0.001 {
				tCol := spec.traceColor
				if bestTraceAccent {
					tCol = spec.traceAccent
				}
				// Slight specular bevel highlight along trace crest.
				tCol = tcrcbAddScalarRGB(tCol, (microN-0.5)*0.03)
				col = tcrcbLerpRGB(col, tCol, bestTraceMask)
				hVal = tcrcbLerp(hVal, 0.37+weave*0.006, bestTraceMask)
				rough = tcrcbLerp(rough, spec.traceRough, bestTraceMask)
				cavity = math.Max(cavity, (1.0-bestTraceMask)*0.12*tcrcbSmoothstep(0.0, 0.4, bestTraceMask))
			}

			// 3. Gold/tinned circular via pads & recessed drill holes.
			for _, vIdx := range board.viaGrid[cellIdx] {
				via := board.vias[vIdx]
				ddx := tcrcbWrapDelta(gx-via.x, gridF)
				ddy := tcrcbWrapDelta(gy-via.y, gridF)
				dist := math.Hypot(ddx, ddy)
				if dist > via.rOuter+aa*2.0 {
					continue
				}
				padMask := 1.0 - tcrcbSmoothstep(via.rOuter-aa*0.6, via.rOuter+aa*0.8, dist)
				holeMask := 1.0 - tcrcbSmoothstep(via.rInner-aa*0.5, via.rInner+aa*0.7, dist)
				ringMask := padMask * (1.0 - holeMask)
				if ringMask > 0.001 {
					pCol := spec.padColor
					if via.accent && spec.hasGlowingBus {
						pCol = tcrcbLerpRGB(spec.padColor, spec.traceAccent, 0.45)
					}
					pCol = tcrcbAddScalarRGB(pCol, (microN-0.5)*0.03)
					col = tcrcbLerpRGB(col, pCol, ringMask)
					hVal = tcrcbLerp(hVal, 0.46, ringMask)
					rough = tcrcbLerp(rough, spec.padRough, ringMask)
					cavity = tcrcbLerp(cavity, 0.04, ringMask)
				}
				if holeMask > 0.001 {
					col = tcrcbLerpRGB(col, spec.holeColor, holeMask)
					hVal = tcrcbLerp(hVal, 0.04, holeMask)
					rough = tcrcbLerp(rough, 0.88, holeMask)
					cavity = tcrcbLerp(cavity, 0.92, holeMask)
				}
			}

			// 4. Discrete SMD resistors & capacitors (with silkscreen outline and metallic end caps).
			for _, sIdx := range board.smdGrid[cellIdx] {
				smd := board.smds[sIdx]
				ddx := tcrcbWrapDelta(gx-smd.cx, gridF)
				ddy := tcrcbWrapDelta(gy-smd.cy, gridF)
				ax := math.Abs(ddx)
				ay := math.Abs(ddy)
				if ax > smd.hw+0.45 || ay > smd.hh+0.45 {
					continue
				}

				// Silkscreen bracket around SMD.
				silkBox := tcrcbBoxSDF(ax, ay, smd.hw+0.18, smd.hh+0.18)
				silkMask := (1.0 - tcrcbSmoothstep(0.0, aa*1.1+0.045, math.Abs(silkBox)))
				if silkMask > 0.001 {
					col = tcrcbLerpRGB(col, spec.silkColor, silkMask*0.75)
					hVal = math.Max(hVal, tcrcbLerp(hVal, 0.28, silkMask))
					rough = tcrcbLerp(rough, 0.72, silkMask)
				}

				// Contact AO shadow around SMD body.
				bodySDF := tcrcbBoxSDF(ax, ay, smd.hw, smd.hh)
				if bodySDF > 0 && bodySDF < 0.16 {
					sh := 1.0 - bodySDF/0.16
					cavity = math.Max(cavity, sh*0.42)
				}

				bodyMask := 1.0 - tcrcbSmoothstep(-aa*0.5, aa*0.7, bodySDF)
				if bodyMask > 0.001 {
					isTerm := false
					if smd.horiz {
						isTerm = ax > smd.hw*0.55
					} else {
						isTerm = ay > smd.hh*0.55
					}
					if isTerm {
						col = tcrcbLerpRGB(col, spec.pinColor, bodyMask)
						hVal = tcrcbLerp(hVal, 0.62, bodyMask)
						rough = tcrcbLerp(rough, 0.22, bodyMask)
					} else {
						bCol := spec.smdBody
						if !smd.isCap {
							bCol = spec.icBody
						}
						bCol = tcrcbAddScalarRGB(bCol, (smd.tone-0.5)*0.06)
						col = tcrcbLerpRGB(col, bCol, bodyMask)
						hVal = tcrcbLerp(hVal, 0.66, bodyMask)
						rough = tcrcbLerp(rough, 0.52, bodyMask)
					}
					cavity = tcrcbLerp(cavity, 0.06, bodyMask)
				}
			}

			// 5. IC packages (QFP gull-wing pins, silkscreen courtyard, epoxy body / brushed heat-spreader).
			for _, cIdx := range board.chipGrid[cellIdx] {
				chip := board.chips[cIdx]
				ddx := tcrcbWrapDelta(gx-chip.cx, gridF)
				ddy := tcrcbWrapDelta(gy-chip.cy, gridF)
				ax := math.Abs(ddx)
				ay := math.Abs(ddy)
				if ax > chip.hw+0.95 || ay > chip.hh+0.95 {
					continue
				}

				// Silkscreen courtyard outline & pin-1 corner dot.
				courtSDF := tcrcbBoxSDF(ax, ay, chip.hw+0.55, chip.hh+0.55)
				silkMask := 1.0 - tcrcbSmoothstep(0.0, aa*1.1+0.055, math.Abs(courtSDF))
				if silkMask > 0.001 {
					col = tcrcbLerpRGB(col, spec.silkColor, silkMask*0.82)
					hVal = math.Max(hVal, tcrcbLerp(hVal, 0.29, silkMask))
					rough = tcrcbLerp(rough, 0.74, silkMask)
				}

				// Metallic gull-wing / DIP pins along chip perimeter.
				pinMask := tcrcbEvalChipPins(ddx, ddy, chip, aa)
				if pinMask > 0.001 {
					pCol := tcrcbAddScalarRGB(spec.pinColor, (microN-0.5)*0.04)
					col = tcrcbLerpRGB(col, pCol, pinMask)
					hVal = tcrcbLerp(hVal, 0.55, pinMask)
					rough = tcrcbLerp(rough, 0.20, pinMask)
					cavity = tcrcbLerp(cavity, 0.14, pinMask)
				}

				// Contact AO around IC body skirt.
				bodySDF := tcrcbBoxSDF(ax, ay, chip.hw, chip.hh)
				if bodySDF > 0 && bodySDF < 0.28 {
					sh := 1.0 - bodySDF/0.28
					cavity = math.Max(cavity, sh*0.62)
				}

				// Molded IC body or brushed heat-spreader die pad.
				bodyMask := 1.0 - tcrcbSmoothstep(-aa*0.5, aa*0.7, bodySDF)
				if bodyMask > 0.001 {
					bevel := tcrcbClamp01(-bodySDF / 0.22)
					if chip.isSpreader {
						// Brushed metallic heat-spreader with fine horizontal striations and chamfered rim.
						brush := tcrcbPeriodicNoiseXY(u, v, board.gridN, board.gridN*8, seedU^0x9911)
						sCol := tcrcbAddScalarRGB(spec.spreaderColor, (brush-0.5)*0.11+(chip.tone-0.5)*0.05)
						// Inner glowing trim ring on cyber heat-spreader.
						trimDist := math.Abs(bodySDF + 0.30)
						trimMask := 1.0 - tcrcbSmoothstep(0.0, aa*1.2+0.05, trimDist)
						if trimMask > 0.001 && spec.hasGlowingBus {
							sCol = tcrcbLerpRGB(sCol, spec.traceAccent, trimMask*0.85)
						}
						col = tcrcbLerpRGB(col, sCol, bodyMask)
						hVal = tcrcbLerp(hVal, 0.78+0.14*bevel+(brush-0.5)*0.015, bodyMask)
						rough = tcrcbLerp(rough, 0.26+(1.0-brush)*0.10, bodyMask)
					} else {
						// Matte dark epoxy IC package with chamfered bevel, pin-1 dimple, and laser mark band.
						icCol := tcrcbAddScalarRGB(spec.icBody, (microN-0.5)*0.025+(chip.tone-0.5)*0.02)
						icH := 0.76 + 0.16*bevel + (microN-0.5)*0.01
						icRough := spec.icRough + (microN-0.5)*0.06

						// Pin-1 circular dimple in one corner.
						sxSign, sySign := -1.0, -1.0
						if chip.pin1Corner&1 != 0 {
							sxSign = 1.0
						}
						if chip.pin1Corner&2 != 0 {
							sySign = 1.0
						}
						dimpleX := sxSign * (chip.hw - 0.38)
						dimpleY := sySign * (chip.hh - 0.38)
						dimpleD := math.Hypot(ddx-dimpleX, ddy-dimpleY)
						dimpleMask := 1.0 - tcrcbSmoothstep(0.14-aa*0.5, 0.14+aa*0.7, dimpleD)
						if dimpleMask > 0.001 {
							icCol = tcrcbLerpRGB(icCol, spec.icMark, dimpleMask*0.35)
							icH -= 0.09 * dimpleMask
							cavity = math.Max(cavity, dimpleMask*0.45)
						}

						// Subtle laser-etched markings across center of IC.
						if ay < chip.hh*0.24 && ax < chip.hw*0.62 {
							stripe := 0.5 + 0.5*math.Sin((ddx+chip.hw)*9.0)
							markBand := tcrcbSmoothstep(0.55, 0.85, stripe) * 0.45
							icCol = tcrcbLerpRGB(icCol, spec.icMark, markBand)
						}

						col = tcrcbLerpRGB(col, icCol, bodyMask)
						hVal = tcrcbLerp(hVal, icH, bodyMask)
						rough = tcrcbLerp(rough, icRough, bodyMask)
					}
					cavity = tcrcbLerp(cavity, 0.05*(1.0-bevel), bodyMask)
				}
			}

			// 6. Wear, flux patina, oxidation, and micro-scratches.
			if opts.Wear > 0.001 {
				patinaN := tcrcbPeriodicFBM(u, v, board.gridN/2, seedU^0xaa77)
				grime := tcrcbSmoothstep(0.42, 0.82, patinaN) * opts.Wear
				scratchN := tcrcbPeriodicNoiseXY(u+v, v, board.gridN*4, board.gridN, seedU^0xcc44)
				scratch := tcrcbSmoothstep(0.88, 0.96, scratchN) * opts.Wear * 0.45

				col = tcrcbLerpRGB(col, spec.wearColor, grime*0.55)
				col = tcrcbAddScalarRGB(col, scratch*0.09)
				rough = tcrcbClamp01(rough + grime*0.32 + scratch*0.18)
				hVal = tcrcbClamp01(hVal - scratch*0.03 + grime*0.01)
				cavity = tcrcbClamp01(cavity + grime*0.18)
			}

			idx := y*n + x
			heights[idx] = tcrcbClamp01(hVal)
			albedoBuf[idx] = col
			roughBuf[idx] = tcrcbClamp01(rough)
			cavityBuf[idx] = tcrcbClamp01(cavity)
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	normalImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	roughImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	aoImg := image.NewNRGBA(image.Rect(0, 0, n, n))
	heightImg := image.NewNRGBA(image.Rect(0, 0, n, n))

	gradScale := spec.normalStrength * (float64(n) / 512.0)
	if gradScale < 0.85 {
		gradScale = 0.85
	}

	var sumLuma, sumRough float64

	for y := 0; y < n; y++ {
		ym := (y - 1 + n) % n
		yp := (y + 1) % n
		for x := 0; x < n; x++ {
			xm := (x - 1 + n) % n
			xp := (x + 1) % n
			idx := y*n + x

			// Periodic 3x3 Sobel finite differences for strictly seamless tangent-space normals.
			hTL := heights[ym*n+xm]
			hT := heights[ym*n+x]
			hTR := heights[ym*n+xp]
			hL := heights[y*n+xm]
			hC := heights[idx]
			hR := heights[y*n+xp]
			hBL := heights[yp*n+xm]
			hB := heights[yp*n+x]
			hBR := heights[yp*n+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScale
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScale

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tcrcbToByte(nx*0.5 + 0.5),
				G: tcrcbToByte(ny*0.5 + 0.5),
				B: tcrcbToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tcrcbClamp01((localMean - hC) * 2.6)
			ao := tcrcbClamp01(1.0 - cavityBuf[idx]*0.68 - crevice*0.26)
			aoByte := tcrcbToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aoByte, G: aoByte, B: aoByte, A: 255})

			hByte := tcrcbToByte(hC)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hByte, G: hByte, B: hByte, A: 255})

			rVal := tcrcbClamp01(roughBuf[idx])
			rByte := tcrcbToByte(rVal)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rByte, G: rByte, B: rByte, A: 255})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tcrcbClamp01(c.r)
			gC := tcrcbClamp01(c.g)
			bC := tcrcbClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tcrcbToByte(rC),
				G: tcrcbToByte(gC),
				B: tcrcbToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	seamDiff := tcrcbSeamlessEdgeDiff(albedoImg)
	invTotal := 1.0 / float64(total)

	return tcrcbMaps{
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

func tcrcbEvalChipPins(ddx, ddy float64, chip tcrcbChip, aa float64) float64 {
	var best float64
	pinLen := 0.38
	pinHalfW := 0.09
	if chip.isDIP {
		pinLen = 0.42
		pinHalfW = 0.13
	}

	// Top & bottom edges.
	if chip.pinsX > 0 && math.Abs(ddy) >= chip.hh-0.02 && math.Abs(ddy) <= chip.hh+pinLen+aa {
		span := chip.hw * 1.65
		if math.Abs(ddx) <= span*0.5+pinHalfW+aa {
			step := span / float64(chip.pinsX)
			rel := (ddx + span*0.5) / step
			nearest := math.Floor(rel+0.5) - 0.5
			if nearest >= 0 && nearest < float64(chip.pinsX) {
				px := (nearest+0.5)*step - span*0.5
				distX := math.Abs(ddx - px)
				distY := math.Abs(math.Abs(ddy) - (chip.hh + pinLen*0.5))
				sdf := tcrcbBoxSDF(distX, distY, pinHalfW, pinLen*0.5)
				m := 1.0 - tcrcbSmoothstep(-aa*0.5, aa*0.7, sdf)
				if m > best {
					best = m
				}
			}
		}
	}

	// Left & right edges.
	if chip.pinsY > 0 && math.Abs(ddx) >= chip.hw-0.02 && math.Abs(ddx) <= chip.hw+pinLen+aa {
		span := chip.hh * 1.65
		if math.Abs(ddy) <= span*0.5+pinHalfW+aa {
			step := span / float64(chip.pinsY)
			rel := (ddy + span*0.5) / step
			nearest := math.Floor(rel+0.5) - 0.5
			if nearest >= 0 && nearest < float64(chip.pinsY) {
				py := (nearest+0.5)*step - span*0.5
				distY := math.Abs(ddy - py)
				distX := math.Abs(math.Abs(ddx) - (chip.hw + pinLen*0.5))
				sdf := tcrcbBoxSDF(distX, distY, pinLen*0.5, pinHalfW)
				m := 1.0 - tcrcbSmoothstep(-aa*0.5, aa*0.7, sdf)
				if m > best {
					best = m
				}
			}
		}
	}

	return best
}

func tcrcbPeriodicSegDist(px, py, x0, y0, x1, y1, period float64) float64 {
	// Minimum-image displacement from segment start to end and from start to query point.
	vx := tcrcbWrapDelta(x1-x0, period)
	vy := tcrcbWrapDelta(y1-y0, period)
	wx := tcrcbWrapDelta(px-x0, period)
	wy := tcrcbWrapDelta(py-y0, period)

	lenSq := vx*vx + vy*vy
	if lenSq < 1e-12 {
		return math.Hypot(wx, wy)
	}
	t := tcrcbClamp01((wx*vx + wy*vy) / lenSq)
	return math.Hypot(wx-vx*t, wy-vy*t)
}

func tcrcbBoxSDF(ax, ay, hw, hh float64) float64 {
	qx := ax - hw
	qy := ay - hh
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0)
}

func tcrcbWrapFloat(v, period float64) float64 {
	r := math.Mod(v, period)
	if r < 0 {
		r += period
	}
	return r
}

func tcrcbWrapDelta(d, period float64) float64 {
	half := period * 0.5
	if d > half {
		d -= period
	} else if d < -half {
		d += period
	}
	return d
}

func tcrcbPeriodicFBM(u, v float64, basePeriod int, seed uint64) float64 {
	if basePeriod < 1 {
		basePeriod = 1
	}
	sum := 0.0
	amp := 0.55
	norm := 0.0
	p := basePeriod
	for i := 0; i < 3; i++ {
		sum += amp * tcrcbPeriodicNoise(u, v, p, seed+uint64(i)*0x9e3779b9)
		norm += amp
		amp *= 0.5
		p *= 2
	}
	return sum / norm
}

func tcrcbPeriodicNoise(u, v float64, period int, seed uint64) float64 {
	return tcrcbPeriodicNoiseXY(u, v, period, period, seed)
}

func tcrcbPeriodicNoiseXY(u, v float64, periodX, periodY int, seed uint64) float64 {
	if periodX < 1 {
		periodX = 1
	}
	if periodY < 1 {
		periodY = 1
	}
	x := tcrcbWrapFloat(u, 1.0) * float64(periodX)
	y := tcrcbWrapFloat(v, 1.0) * float64(periodY)
	x0 := int(math.Floor(x)) % periodX
	y0 := int(math.Floor(y)) % periodY
	x1 := (x0 + 1) % periodX
	y1 := (y0 + 1) % periodY

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tcrcbHash2(uint64(x0), uint64(y0), seed)
	n10 := tcrcbHash2(uint64(x1), uint64(y0), seed)
	n01 := tcrcbHash2(uint64(x0), uint64(y1), seed)
	n11 := tcrcbHash2(uint64(x1), uint64(y1), seed)

	nx0 := tcrcbLerp(n00, n10, sx)
	nx1 := tcrcbLerp(n01, n11, sx)
	return tcrcbLerp(nx0, nx1, sy)
}

func tcrcbHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tcrcbHash2(x, y, seed uint64) float64 {
	return tcrcbHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func tcrcbSeamlessEdgeDiff(img *image.NRGBA) float64 {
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
		sum += tcrcbRGBDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += tcrcbRGBDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func tcrcbRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tcrcbWritePNG(path string, img image.Image) error {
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

func tcrcbLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tcrcbLerpRGB(a, b tcrcbRGB, t float64) tcrcbRGB {
	return tcrcbRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tcrcbAddScalarRGB(c tcrcbRGB, d float64) tcrcbRGB {
	return tcrcbRGB{r: c.r + d, g: c.g + d, b: c.b + d}
}

func tcrcbSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tcrcbClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tcrcbClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tcrcbToByte(v float64) uint8 {
	v = tcrcbClamp01(v)
	return uint8(math.Round(v * 255.0))
}
