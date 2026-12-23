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
	trstpDefaultStyle  = "hull"
	trstpDefaultSize   = 512
	trstpMinSize       = 32
	trstpMaxSize       = 2048
	trstpDefaultRepeat = 2
	trstpMinRepeat     = 1
	trstpMaxRepeat     = 16
	trstpDefaultWear   = 0.55
	trstpMinWear       = 0.0
	trstpMaxWear       = 1.0
	trstpDefaultSeed   = int64(42)
)

var trstpStyleNames = []string{
	"hull",
	"peeling",
	"flaked",
}

var TexrustplateCommand = &clikit.Command{
	Name:    "texrustplate",
	Summary: "Synthesize seamless procedural weathered ship-hull steel plate, peeling painted bulkhead, and flaked oxide corrosion PBR maps",
	Define:  trstpDefine,
}

type trstpConfig struct {
	Style   string
	Size    int
	Repeat  int
	Tint    string
	TintRGB trstpRGB
	HasTint bool
	Wear    float64
	WearSet bool
	Seed    int64
}

type trstpOutputs struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
}

type trstpReport struct {
	Out              string       `json:"out"`
	Style            string       `json:"style"`
	Size             int          `json:"size"`
	Repeat           int          `json:"repeat"`
	Tint             string       `json:"tint,omitempty"`
	Wear             float64      `json:"wear"`
	Seed             int64        `json:"seed"`
	Maps             trstpOutputs `json:"maps"`
	MeanLuminance    float64      `json:"meanLuminance"`
	MeanRoughness    float64      `json:"meanRoughness"`
	MeanAO           float64      `json:"meanAO"`
	RustCoverage     float64      `json:"rustCoverage"`
	SeamlessEdgeDiff float64      `json:"seamlessEdgeDiff"`
}

type trstpResult struct {
	clikit.Result
	trstpReport
}

type trstpRGB struct {
	r, g, b float64
}

type trstpSample struct {
	albedo    trstpRGB
	height    float64
	roughness float64
	rustMask  float64
	creviceAO float64
}

type trstpMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    trstpReport
}

func trstpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		style  string
		size   int
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&out, "o", "", "output `directory` or file prefix for 5-map PBR PNGs (albedo, normal, roughness, ao, height; required)")
	fs.StringVar(&style, "style", trstpDefaultStyle, "corroded steel plate `style` ("+strings.Join(trstpStyleNames, ", ")+")")
	fs.IntVar(&size, "size", trstpDefaultSize, fmt.Sprintf("square texture resolution in `pixels` (%d..%d)", trstpMinSize, trstpMaxSize))
	fs.IntVar(&repeat, "repeat", trstpDefaultRepeat, fmt.Sprintf("plate grid tile `repeat` count across U and V (%d..%d)", trstpMinRepeat, trstpMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex color tint override for base steel or paint")
	fs.Float64Var(&wear, "wear", trstpDefaultWear, fmt.Sprintf("corrosion, rust-bleed, paint peeling, and pitting `intensity` (%g..%g; uses style default when omitted)", trstpMinWear, trstpMaxWear))
	fs.Int64Var(&seed, "seed", trstpDefaultSeed, "deterministic integer `seed` for plate variation, rust streaks, and oxide scales")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex rustplate takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex rustplate requires -o <dir-or-prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !trstpIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(trstpStyleNames, ", "), style)
		}
		if err := trstpCheckIntRange("size", size, trstpMinSize, trstpMaxSize); err != nil {
			return err
		}
		if err := trstpCheckIntRange("repeat", repeat, trstpMinRepeat, trstpMaxRepeat); err != nil {
			return err
		}
		if err := trstpCheckFloatRange("wear", wear, trstpMinWear, trstpMaxWear); err != nil {
			return err
		}

		tint = strings.TrimSpace(tint)
		var tintRGB trstpRGB
		hasTint := false
		if tint != "" {
			parsed, normHex, err := trstpParseHexColor(tint)
			if err != nil {
				return clikit.Usagef("-tint: %v", err)
			}
			tintRGB = parsed
			tint = normHex
			hasTint = true
		}

		wearSet := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "wear" {
				wearSet = true
			}
		})
		if !wearSet {
			wear = trstpStyleDefaultWear(style)
		}

		cfg := trstpConfig{
			Style:   style,
			Size:    size,
			Repeat:  repeat,
			Tint:    tint,
			TintRGB: tintRGB,
			HasTint: hasTint,
			Wear:    wear,
			WearSet: wearSet,
			Seed:    seed,
		}

		report, err := trstpGenerateFiles(out, cfg)
		if err != nil {
			return err
		}

		doc := trstpResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texrustplate"},
			trstpReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, rust=%.3f, seam=%.4f)\n",
				report.Maps.Albedo, report.Size, report.Size, report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.RustCoverage, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func trstpIsValidStyle(s string) bool {
	for _, name := range trstpStyleNames {
		if name == s {
			return true
		}
	}
	return false
}

func trstpStyleDefaultWear(style string) float64 {
	switch style {
	case "hull":
		return 0.50
	case "peeling":
		return 0.60
	case "flaked":
		return 0.75
	default:
		return trstpDefaultWear
	}
}

func trstpCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func trstpCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func trstpParseHexColor(s string) (trstpRGB, string, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return trstpRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	rv, err := strconv.ParseUint(raw[0:2], 16, 8)
	if err != nil {
		return trstpRGB{}, "", fmt.Errorf("invalid red channel in %q", s)
	}
	gv, err := strconv.ParseUint(raw[2:4], 16, 8)
	if err != nil {
		return trstpRGB{}, "", fmt.Errorf("invalid green channel in %q", s)
	}
	bv, err := strconv.ParseUint(raw[4:6], 16, 8)
	if err != nil {
		return trstpRGB{}, "", fmt.Errorf("invalid blue channel in %q", s)
	}
	return trstpRGB{
		r: float64(rv) / 255.0,
		g: float64(gv) / 255.0,
		b: float64(bv) / 255.0,
	}, "#" + strings.ToLower(raw), nil
}

func trstpResolveOutputs(out string) trstpOutputs {
	isDir := strings.HasSuffix(out, string(os.PathSeparator)) || strings.HasSuffix(out, "/")
	if !isDir {
		if info, err := os.Stat(out); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return trstpOutputs{
			Albedo:    filepath.Join(out, "albedo.png"),
			Normal:    filepath.Join(out, "normal.png"),
			Roughness: filepath.Join(out, "roughness.png"),
			AO:        filepath.Join(out, "ao.png"),
			Height:    filepath.Join(out, "height.png"),
		}
	}
	stem := out
	if strings.EqualFold(filepath.Ext(stem), ".png") {
		stem = stem[:len(stem)-4]
	}
	return trstpOutputs{
		Albedo:    stem + "_albedo.png",
		Normal:    stem + "_normal.png",
		Roughness: stem + "_roughness.png",
		AO:        stem + "_ao.png",
		Height:    stem + "_height.png",
	}
}

func trstpWritePNG(path string, img image.Image) error {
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

func trstpGenerateFiles(out string, cfg trstpConfig) (trstpReport, error) {
	maps := trstpSynthesize(cfg)
	paths := trstpResolveOutputs(out)

	items := []struct {
		path string
		img  image.Image
	}{
		{paths.Albedo, maps.albedo},
		{paths.Normal, maps.normal},
		{paths.Roughness, maps.roughness},
		{paths.AO, maps.ao},
		{paths.Height, maps.height},
	}
	for _, item := range items {
		if err := trstpWritePNG(item.path, item.img); err != nil {
			return trstpReport{}, err
		}
	}

	report := maps.report
	report.Out = out
	report.Maps = paths
	return report, nil
}

func trstpSynthesize(cfg trstpConfig) trstpMaps {
	n := cfg.Size
	rect := image.Rect(0, 0, n, n)

	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, n*n)
	creviceAO := make([]float64, n*n)

	var sumLuma, sumRough, sumRust float64
	invN := 1.0 / float64(n)
	seedU := uint64(cfg.Seed)*0x9e3779b97f4a7c15 ^ 0xbf58476d1ce4e5b9

	for y := 0; y < n; y++ {
		v := (float64(y) + 0.5) * invN
		for x := 0; x < n; x++ {
			u := (float64(x) + 0.5) * invN
			var smp trstpSample
			switch cfg.Style {
			case "hull":
				smp = trstpEvalHull(u, v, cfg, seedU)
			case "peeling":
				smp = trstpEvalPeeling(u, v, cfg, seedU)
			case "flaked":
				smp = trstpEvalFlaked(u, v, cfg, seedU)
			default:
				smp = trstpEvalHull(u, v, cfg, seedU)
			}

			idx := y*n + x
			h := trstpClamp01(smp.height)
			r := trstpClamp01(smp.roughness)
			heights[idx] = h
			creviceAO[idx] = trstpClamp01(smp.creviceAO)

			c := trstpClampRGB(smp.albedo)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: trstpToU8(c.r),
				G: trstpToU8(c.g),
				B: trstpToU8(c.b),
				A: 255,
			})
			ru8 := trstpToU8(r)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ru8, G: ru8, B: ru8, A: 255})
			hu8 := trstpToU8(h)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hu8, G: hu8, B: hu8, A: 255})

			sumLuma += 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
			sumRough += r
			sumRust += trstpClamp01(smp.rustMask)
		}
	}

	// Derive tangent-space normal map and cavity ambient occlusion with toroidal wrapping.
	normalStrength := trstpStyleNormalStrength(cfg.Style) * (float64(n) / 256.0)
	if normalStrength < 1.5 {
		normalStrength = 1.5
	}
	if normalStrength > 14.0 {
		normalStrength = 14.0
	}

	var sumAO float64
	aoRadius := n / 64
	if aoRadius < 1 {
		aoRadius = 1
	}
	if aoRadius > 6 {
		aoRadius = 6
	}

	for y := 0; y < n; y++ {
		ym := (y - 1 + n) % n
		yp := (y + 1) % n
		for x := 0; x < n; x++ {
			xm := (x - 1 + n) % n
			xp := (x + 1) % n

			// 3x3 Sobel gradient on periodic height field.
			tl := heights[ym*n+xm]
			tc := heights[ym*n+x]
			tr := heights[ym*n+xp]
			ml := heights[y*n+xm]
			mr := heights[y*n+xp]
			bl := heights[yp*n+xm]
			bc := heights[yp*n+x]
			br := heights[yp*n+xp]

			dx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			dy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nx := -dx * normalStrength * 0.25
			ny := -dy * normalStrength * 0.25
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: trstpToU8(nx*0.5 + 0.5),
				G: trstpToU8(ny*0.5 + 0.5),
				B: trstpToU8(nz*0.5 + 0.5),
				A: 255,
			})

			// Horizon-style local cavity AO on periodic height field combined with geometric crevice AO.
			hCenter := heights[y*n+x]
			var occ float64
			samples := 0
			for _, off := range [][2]int{
				{-aoRadius, 0}, {aoRadius, 0}, {0, -aoRadius}, {0, aoRadius},
				{-aoRadius, -aoRadius}, {aoRadius, -aoRadius}, {-aoRadius, aoRadius}, {aoRadius, aoRadius},
			} {
				sx := (x + off[0] + n) % n
				sy := (y + off[1] + n) % n
				diff := heights[sy*n+sx] - hCenter
				if diff > 0 {
					occ += diff
				}
				samples++
			}
			cavity := trstpClamp01(1.0 - (occ/float64(samples))*3.2)
			aoVal := trstpClamp01(cavity * creviceAO[y*n+x])
			aou8 := trstpToU8(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aou8, G: aou8, B: aou8, A: 255})
			sumAO += aoVal
		}
	}

	totalPix := float64(n * n)
	seamDiff := trstpSeamlessEdgeDiff(albedoImg)

	return trstpMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report: trstpReport{
			Style:            cfg.Style,
			Size:             cfg.Size,
			Repeat:           cfg.Repeat,
			Tint:             cfg.Tint,
			Wear:             cfg.Wear,
			Seed:             cfg.Seed,
			MeanLuminance:    sumLuma / totalPix,
			MeanRoughness:    sumRough / totalPix,
			MeanAO:           sumAO / totalPix,
			RustCoverage:     sumRust / totalPix,
			SeamlessEdgeDiff: seamDiff,
		},
	}
}

func trstpStyleNormalStrength(style string) float64 {
	switch style {
	case "hull":
		return 5.5
	case "peeling":
		return 6.5
	case "flaked":
		return 7.5
	default:
		return 5.5
	}
}

// trstpEvalHull evaluates weathered maritime ship-hull overlapping riveted steel plates
// with raised dome rivets, vertical rust-bleed streaks dripping below rivets and seams,
// dark pitted oxide pockets, and satin-vs-chalky roughness contrast.
func trstpEvalHull(u, v float64, cfg trstpConfig, seed uint64) trstpSample {
	cols := cfg.Repeat
	rows := cfg.Repeat * 2
	if rows < 2 {
		rows = 2
	}

	// Row index & staggered column coordinate (periodic because rows is even).
	vf := v*float64(rows) + 0.5
	rowIdx := int(math.Floor(vf))
	rowMod := ((rowIdx % rows) + rows) % rows
	ly := vf - math.Floor(vf)

	stagger := 0.0
	if rowMod%2 == 1 {
		stagger = 0.5
	}
	uf := u*float64(cols) + 0.5 + stagger
	colIdx := int(math.Floor(uf))
	colMod := ((colIdx % cols) + cols) % cols
	lx := uf - math.Floor(uf)

	plateHash := trstpHash2D(colMod, rowMod, seed^0x11a5)
	plateTone := (trstpHashFloat(plateHash) - 0.5) * 0.14
	plateElev := (trstpHashFloat(plateHash^0x91e1) - 0.5) * 0.05

	// Seam distance in local plate UV (aspect-corrected roughly for 2:1 ship plates).
	edgeX := math.Min(lx, 1.0-lx) * 2.0
	edgeY := math.Min(ly, 1.0-ly)
	edgeDist := math.Min(edgeX, edgeY)

	// Grooved lap seam + slight weld bead shoulder.
	seamGroove := 1.0 - trstpSmoothstep(0.0, 0.032, edgeDist)
	weldBead := trstpBell(edgeDist, 0.042, 0.022) * (0.65 + 0.35*trstpPeriodicFBM(u, v, cols*8, rows*8, 2, seed^0x2201))

	// Rivet rows inset along top and bottom borders of each hull plate.
	rivetsPerPlate := 6
	rxScaled := lx * float64(rivetsPerPlate)
	rivetCell := int(math.Floor(rxScaled))
	rxLocal := rxScaled - math.Floor(rxScaled) - 0.5

	// Small deterministic jitter per rivet.
	rivHash := trstpHash3D(colMod*rivetsPerPlate+rivetCell, rowMod, 1, seed^0x44f3)
	rxJitter := (trstpHashFloat(rivHash) - 0.5) * 0.08
	ryJitter := (trstpHashFloat(rivHash^0x331) - 0.5) * 0.015

	rivetH := 0.0
	rivetCollar := 0.0
	rivetMask := 0.0
	for _, targetY := range []float64{0.125, 0.875} {
		// Convert dx to match vertical scale (plate is ~2:1 wide:tall).
		dx := (rxLocal - rxJitter) * (2.0 / float64(rivetsPerPlate))
		dy := ly - (targetY + ryJitter)
		d := math.Hypot(dx, dy)
		rRad := 0.036
		if d < rRad {
			t := d / rRad
			dome := math.Sqrt(math.Max(0.0, 1.0-t*t))
			if dome > rivetH {
				rivetH = dome
				rivetMask = 1.0
			}
		} else if d < rRad*1.45 {
			c := 1.0 - (d-rRad)/(rRad*0.45)
			if c > rivetCollar {
				rivetCollar = c
			}
		}
	}

	// Vertical rust-bleed streaks dripping below rivets and horizontal seams.
	dripNoise := trstpPeriodicFBM(u, v, cols*10, rows*2, 4, seed^0x77b1)
	streakMask := 0.0
	for _, srcY := range []float64{0.125, 0.875} {
		dyDown := ly - srcY
		if dyDown < 0 {
			dyDown += 1.0
		}
		// Horizontal distance to nearest rivet column.
		dxCol := math.Abs(rxLocal-rxJitter) * (2.0 / float64(rivetsPerPlate))
		widthFalloff := math.Exp(-dxCol * dxCol / (0.0014 + 0.0018*dyDown))
		lenScale := 0.25 + 0.55*cfg.Wear + 0.35*trstpHashFloat(rivHash^0x8821)
		vertFalloff := math.Exp(-dyDown/lenScale) * trstpSmoothstep(0.01, 0.055, dyDown)
		s := widthFalloff * vertFalloff * (0.45 + 0.85*dripNoise)
		if s > streakMask {
			streakMask = s
		}
	}
	// Additional seam-bleed dripping below top horizontal plate seam.
	seamDrip := math.Exp(-ly/(0.12+0.32*cfg.Wear)) * trstpSmoothstep(0.0, 0.025, ly) *
		trstpPeriodicFBM(u, v, cols*12, rows*2, 3, seed^0x51c7)
	streakMask = trstpClamp01(math.Max(streakMask, seamDrip*0.75) * (0.35 + 0.95*cfg.Wear))

	// Domain-warped macro corrosion & dark pitted oxide pockets.
	warpU := u + 0.035*trstpPeriodicFBM(u, v, cols*2, rows*2, 3, seed^0x1337)
	warpV := v + 0.035*trstpPeriodicFBM(u+0.31, v+0.17, cols*2, rows*2, 3, seed^0x7331)
	macroRust := trstpPeriodicFBM(warpU, warpV, cols*3, rows*3, 4, seed^0x9021)
	fineGrain := trstpPeriodicFBM(u, v, cols*16, rows*16, 3, seed^0xab41)
	pitF1, _ := trstpPeriodicWorley(u, v, cols*8, rows*8, seed^0xcd19)
	pitMask := trstpSmoothstep(0.32, 0.06, pitF1) * trstpSmoothstep(0.35, 0.72, macroRust+0.28*cfg.Wear)

	// Seam grime & rust accumulation.
	seamRust := trstpClamp01(seamGroove*0.95 + rivetCollar*0.75 + (1.0-trstpSmoothstep(0.0, 0.14, edgeDist))*0.45*macroRust)
	rustThreshold := 0.68 - 0.48*cfg.Wear
	patchRust := trstpSmoothstep(rustThreshold, rustThreshold+0.24, macroRust+0.22*seamRust)
	rustMask := trstpClamp01(math.Max(math.Max(patchRust, streakMask*0.92), math.Max(seamRust*cfg.Wear*1.1, pitMask)))

	// Base maritime steel palette (optionally tinted).
	steelBase := trstpRGB{0.24, 0.29, 0.33}
	if cfg.HasTint {
		steelBase = trstpLerpRGB(trstpRGB{0.18, 0.20, 0.22}, cfg.TintRGB, 0.80)
	}
	steelVar := trstpScaleRGB(steelBase, 1.0+plateTone+(fineGrain-0.5)*0.16)
	// Slight brushed rolling-mill texture horizontally.
	millBrush := (trstpPeriodicFBM(u, v, cols*4, rows*24, 2, seed^0xe123) - 0.5) * 0.06
	steelVar = trstpAddRGB(steelVar, trstpRGB{millBrush, millBrush, millBrush})

	rustFresh := trstpRGB{0.64, 0.27, 0.10}
	rustDeep := trstpRGB{0.31, 0.13, 0.07}
	rustOchre := trstpRGB{0.73, 0.39, 0.14}
	rustCol := trstpLerpRGB(rustDeep, rustFresh, trstpClamp01(0.35+0.65*fineGrain))
	rustCol = trstpLerpRGB(rustCol, rustOchre, trstpClamp01(streakMask*0.65))

	albedo := trstpLerpRGB(steelVar, rustCol, rustMask)
	// Darken deep pits and seam crevices.
	pitDark := trstpRGB{0.13, 0.07, 0.05}
	albedo = trstpLerpRGB(albedo, pitDark, pitMask*0.75)
	albedo = trstpLerpRGB(albedo, trstpRGB{0.09, 0.07, 0.06}, seamGroove*0.70)
	// Slightly burnished rivet tops.
	if rivetMask > 0.5 {
		rivetCol := trstpLerpRGB(trstpScaleRGB(steelBase, 1.15), rustFresh, rustMask*0.55)
		albedo = trstpLerpRGB(albedo, rivetCol, 0.75)
	}

	// Height synthesis.
	height := 0.54 + plateElev + weldBead*0.08 - seamGroove*0.24 + rivetH*0.28 - rivetCollar*0.06
	height -= pitMask * 0.18
	height += (fineGrain - 0.5) * 0.035 * (1.0 + 1.8*rustMask)

	// Satin painted/weathered hull steel vs chalky matte rust & oxide pockets.
	steelRough := 0.34 + 0.12*fineGrain + 0.08*cfg.Wear
	rustRough := 0.80 + 0.16*fineGrain
	rough := trstpLerp(steelRough, rustRough, trstpClamp01(rustMask*0.95+pitMask*0.5))
	if rivetMask > 0.5 {
		rough = trstpLerp(rough, 0.36, 0.4*(1.0-rustMask))
	}

	crevice := 1.0 - seamGroove*0.55 - rivetCollar*0.35 - pitMask*0.42
	return trstpSample{
		albedo:    albedo,
		height:    height,
		roughness: rough,
		rustMask:  rustMask,
		creviceAO: trstpClamp(crevice, 0.2, 1.0),
	}
}

// trstpEvalPeeling evaluates an abandoned factory peeling painted steel bulkhead
// where blistered paint flakes curl away along sharp edges to expose rough burnt-orange rust underneath.
func trstpEvalPeeling(u, v float64, cfg trstpConfig, seed uint64) trstpSample {
	cols := cfg.Repeat
	rows := cfg.Repeat

	uf := u*float64(cols) + 0.25
	vf := v*float64(rows) + 0.25
	colMod := ((int(math.Floor(uf)) % cols) + cols) % cols
	rowMod := ((int(math.Floor(vf)) % rows) + rows) % rows
	lx := uf - math.Floor(uf)
	ly := vf - math.Floor(vf)

	edgeX := math.Min(lx, 1.0-lx)
	edgeY := math.Min(ly, 1.0-ly)
	edgeDist := math.Min(edgeX, edgeY)
	seamGroove := 1.0 - trstpSmoothstep(0.0, 0.025, edgeDist)

	// Bulkhead vertical stiffener rib down the middle of each panel.
	ribDist := math.Abs(lx - 0.5)
	ribElev := (1.0 - trstpSmoothstep(0.035, 0.065, ribDist)) * 0.10

	// Corner hex/round bolts.
	boltH := 0.0
	boltCollar := 0.0
	for _, bx := range []float64{0.08, 0.92} {
		for _, by := range []float64{0.08, 0.92} {
			d := math.Hypot(lx-bx, ly-by)
			if d < 0.028 {
				t := d / 0.028
				b := math.Sqrt(math.Max(0.0, 1.0-t*t))
				if b > boltH {
					boltH = b
				}
			} else if d < 0.044 {
				c := 1.0 - (d-0.028)/0.016
				if c > boltCollar {
					boltCollar = c
				}
			}
		}
	}

	// Domain-warped peeling field combining macro moisture spread + Voronoi flake cells.
	warpU := u + 0.045*trstpPeriodicFBM(u, v, cols*3, rows*3, 3, seed^0x3141)
	warpV := v + 0.045*trstpPeriodicFBM(u+0.41, v+0.23, cols*3, rows*3, 3, seed^0x5926)
	macroField := trstpPeriodicFBM(warpU, warpV, cols*3, rows*3, 4, seed^0x2718)
	cellF1, cellF2 := trstpPeriodicWorley(warpU, warpV, cols*6, rows*6, seed^0x1618)
	flakeEdge := cellF2 - cellF1
	fineNoise := trstpPeriodicFBM(u, v, cols*18, rows*18, 3, seed^0x9991)

	// Peeling concentrates near seams and moisture pockets.
	seamBias := (1.0 - trstpSmoothstep(0.0, 0.16, edgeDist)) * 0.24
	peelSignal := macroField*0.72 + (1.0-cellF1)*0.22 + seamBias - flakeEdge*0.18
	// Threshold controlled by -wear (higher wear = more paint peeled off).
	peelThresh := 0.78 - 0.52*cfg.Wear

	// Sharp transition between exposed rust (peelSignal > peelThresh) and intact paint.
	exposedRust := trstpSmoothstep(peelThresh-0.025, peelThresh+0.025, peelSignal)

	// Curled blister lip right on the paint side of the peeling boundary.
	curlBand := trstpBell(peelSignal, peelThresh-0.045, 0.038) * (1.0 - exposedRust)
	// Under-flake shadow right on the rust side of the peeling boundary.
	underShadow := trstpBell(peelSignal, peelThresh+0.028, 0.030) * exposedRust
	// Paint cracking & blistering on intact paint approaching the threshold.
	blisterBump := trstpSmoothstep(0.14, 0.02, flakeEdge) * trstpSmoothstep(peelThresh-0.25, peelThresh-0.02, peelSignal) * (1.0 - exposedRust)

	// Paint color: weathered factory teal-slate (or user tint), with per-panel subtle shift.
	panelHash := trstpHash2D(colMod, rowMod, seed^0x6161)
	panelShift := (trstpHashFloat(panelHash) - 0.5) * 0.08
	paintBase := trstpRGB{0.22, 0.44, 0.46}
	if cfg.HasTint {
		paintBase = cfg.TintRGB
	}
	paintFaded := trstpLerpRGB(paintBase, trstpRGB{0.68, 0.69, 0.65}, 0.30*fineNoise+0.15*cfg.Wear)
	paintCol := trstpScaleRGB(paintFaded, 1.0+panelShift)

	// Exposed pale primer/undercoat along the chipped curl edge.
	primerCol := trstpRGB{0.76, 0.72, 0.63}
	paintCol = trstpLerpRGB(paintCol, primerCol, curlBand*0.55)

	// Rough burnt-orange & dark-oxide rust underneath.
	rustBright := trstpRGB{0.74, 0.32, 0.11}
	rustMid := trstpRGB{0.52, 0.21, 0.08}
	rustDark := trstpRGB{0.24, 0.11, 0.06}
	rustNoise := trstpPeriodicFBM(u, v, cols*10, rows*10, 4, seed^0x8833)
	rustCol := trstpLerpRGB(rustDark, rustMid, trstpClamp01(rustNoise*1.2))
	rustCol = trstpLerpRGB(rustCol, rustBright, trstpSmoothstep(0.45, 0.85, rustNoise*0.7+fineNoise*0.4))

	albedo := trstpLerpRGB(paintCol, rustCol, exposedRust)
	albedo = trstpLerpRGB(albedo, trstpRGB{0.10, 0.06, 0.04}, underShadow*0.65)
	albedo = trstpLerpRGB(albedo, trstpRGB{0.11, 0.09, 0.08}, seamGroove*0.75)

	// Height: intact paint sits clearly above recessed rusted substrate, with lifted curled flake rims.
	rustHeight := 0.32 + 0.10*rustNoise + 0.06*fineNoise
	paintHeight := 0.66 + 0.03*fineNoise + curlBand*0.17 + blisterBump*0.07
	height := trstpLerp(paintHeight, rustHeight, exposedRust) + ribElev + boltH*0.20 - seamGroove*0.22 - boltCollar*0.05

	// Roughness: semi-matte weathered enamel paint vs very rough chalky rust.
	paintRough := 0.42 + 0.14*fineNoise + 0.10*cfg.Wear
	rustRough := 0.84 + 0.14*fineNoise
	rough := trstpLerp(paintRough, rustRough, exposedRust)

	crevice := 1.0 - underShadow*0.60 - seamGroove*0.55 - boltCollar*0.30 - blisterBump*0.25
	return trstpSample{
		albedo:    albedo,
		height:    height,
		roughness: rough,
		rustMask:  exposedRust,
		creviceAO: trstpClamp(crevice, 0.18, 1.0),
	}
}

// trstpEvalFlaked evaluates a heavily corroded derelict iron boiler sheet covered in
// multi-layered crusted oxide scales, deep pitting craters, and earthy red-brown matte roughness.
func trstpEvalFlaked(u, v float64, cfg trstpConfig, seed uint64) trstpSample {
	cols := cfg.Repeat
	rows := cfg.Repeat

	// Subtle underlying boiler sheet seams (partially swallowed by corrosion).
	uf := u*float64(cols) + 0.5
	vf := v*float64(rows) + 0.5
	lx := uf - math.Floor(uf)
	ly := vf - math.Floor(vf)
	edgeDist := math.Min(math.Min(lx, 1.0-lx), math.Min(ly, 1.0-ly))
	seamGroove := (1.0 - trstpSmoothstep(0.0, 0.022, edgeDist)) * (0.65 - 0.25*cfg.Wear)

	// Domain-warped multi-scale Worley cells for layered delaminating oxide scales.
	warpU := u + 0.05*trstpPeriodicFBM(u, v, cols*3, rows*3, 3, seed^0xa1b2)
	warpV := v + 0.05*trstpPeriodicFBM(u+0.19, v+0.53, cols*3, rows*3, 3, seed^0xc3d4)

	macroFBM := trstpPeriodicFBM(warpU, warpV, cols*4, rows*4, 4, seed^0x55aa)
	scaleF1, scaleF2 := trstpPeriodicWorley(warpU, warpV, cols*7, rows*7, seed^0x77cc)
	scaleCrack := 1.0 - trstpSmoothstep(0.0, 0.09, scaleF2-scaleF1)

	// Quantize/terrace the corrosion height into 4 stepped crust strata.
	rawLayer := trstpClamp01(macroFBM*0.75 + (1.0-scaleF1)*0.25)
	strata := math.Floor(rawLayer*4.0) / 4.0
	strataSmooth := trstpLerp(rawLayer, strata, 0.55+0.25*cfg.Wear)

	// Deep pitting craters (secondary high-frequency Worley).
	pitF1, _ := trstpPeriodicWorley(u, v, cols*11, rows*11, seed^0x9e37)
	pitThresh := 0.22 + 0.22*cfg.Wear
	pitFactor := trstpSmoothstep(pitThresh, 0.03, pitF1) * trstpSmoothstep(0.25, 0.70, macroFBM+0.25*cfg.Wear)

	fineCrust := trstpPeriodicFBM(u, v, cols*20, rows*20, 4, seed^0xdead)

	// Earthy red-brown, burnt sienna, ochre, and dark hematite iron oxide palette.
	ironDark := trstpRGB{0.19, 0.12, 0.10}
	oxideBrown := trstpRGB{0.42, 0.18, 0.10}
	oxideRed := trstpRGB{0.62, 0.25, 0.11}
	oxideOchre := trstpRGB{0.72, 0.40, 0.16}
	if cfg.HasTint {
		// Blend user tint gently into the mid oxide layer while preserving corrosion identity.
		oxideBrown = trstpLerpRGB(oxideBrown, cfg.TintRGB, 0.55)
		oxideRed = trstpLerpRGB(oxideRed, cfg.TintRGB, 0.35)
	}

	albedo := trstpLerpRGB(ironDark, oxideBrown, trstpSmoothstep(0.10, 0.55, strataSmooth))
	albedo = trstpLerpRGB(albedo, oxideRed, trstpSmoothstep(0.35, 0.80, rawLayer*0.7+fineCrust*0.35))
	albedo = trstpLerpRGB(albedo, oxideOchre, trstpSmoothstep(0.62, 0.92, fineCrust*0.65+strataSmooth*0.45)*(0.4+0.6*cfg.Wear))

	// Darken scale cracks, deep pits, and faint boiler seams.
	albedo = trstpLerpRGB(albedo, trstpRGB{0.11, 0.06, 0.05}, scaleCrack*0.65)
	albedo = trstpLerpRGB(albedo, trstpRGB{0.14, 0.09, 0.08}, pitFactor*0.70)
	albedo = trstpLerpRGB(albedo, trstpRGB{0.08, 0.05, 0.04}, seamGroove*0.60)

	// Height: terraced oxide plates with sharp cracks and recessed pitting craters.
	height := 0.26 + strataSmooth*0.56 + (fineCrust-0.5)*0.11
	height -= scaleCrack * 0.18
	height -= pitFactor * 0.24
	height -= seamGroove * 0.14

	// Predominantly earthy matte roughness, slightly lower inside freshly pitted iron cores.
	rough := 0.80 + 0.17*fineCrust + 0.04*cfg.Wear - pitFactor*0.18
	rustCoverage := trstpClamp01(0.55 + 0.40*cfg.Wear + 0.15*(strataSmooth-0.5) - pitFactor*0.20)
	crevice := 1.0 - scaleCrack*0.50 - pitFactor*0.55 - seamGroove*0.35

	return trstpSample{
		albedo:    albedo,
		height:    height,
		roughness: trstpClamp(rough, 0.52, 0.99),
		rustMask:  rustCoverage,
		creviceAO: trstpClamp(crevice, 0.15, 1.0),
	}
}

// --- Periodic procedural noise & math helpers ---

func trstpSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func trstpHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^ (uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f)
	return trstpSplitMix64(h)
}

func trstpHash3D(x, y, z int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^
		(uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f) ^
		(uint64(uint32(z)) * 0x165667b19e3779f9)
	return trstpSplitMix64(h)
}

func trstpHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / (1 << 53))
}

func trstpWrapInt(v, period int) int {
	if period <= 0 {
		return 0
	}
	m := v % period
	if m < 0 {
		m += period
	}
	return m
}

func trstpPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	x := u * float64(px)
	y := v * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	x0 := trstpWrapInt(ix, px)
	x1 := trstpWrapInt(ix+1, px)
	y0 := trstpWrapInt(iy, py)
	y1 := trstpWrapInt(iy+1, py)

	v00 := trstpHashFloat(trstpHash2D(x0, y0, seed))
	v10 := trstpHashFloat(trstpHash2D(x1, y0, seed))
	v01 := trstpHashFloat(trstpHash2D(x0, y1, seed))
	v11 := trstpHashFloat(trstpHash2D(x1, y1, seed))

	nx0 := trstpLerp(v00, v10, sx)
	nx1 := trstpLerp(v01, v11, sx)
	return trstpLerp(nx0, nx1, sy)
}

func trstpPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	curPX := px
	curPY := py
	for i := 0; i < octaves; i++ {
		sum += amp * trstpPeriodicValueNoise(u, v, curPX, curPY, seed+uint64(i)*0x9e3779b9)
		ampSum += amp
		amp *= 0.5
		curPX *= 2
		curPY *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func trstpPeriodicWorley(u, v float64, gx, gy int, seed uint64) (float64, float64) {
	if gx < 1 {
		gx = 1
	}
	if gy < 1 {
		gy = 1
	}
	x := u * float64(gx)
	y := v * float64(gy)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	f1 := 1e9
	f2 := 1e9
	for dy := -1; dy <= 1; dy++ {
		cy := trstpWrapInt(iy+dy, gy)
		for dx := -1; dx <= 1; dx++ {
			cx := trstpWrapInt(ix+dx, gx)
			h := trstpHash2D(cx, cy, seed)
			px := float64(dx) + trstpHashFloat(h) - fx
			py := float64(dy) + trstpHashFloat(trstpSplitMix64(h)) - fy
			d := math.Hypot(px, py)
			if d < f1 {
				f2 = f1
				f1 = d
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2
}

func trstpSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w := b.Dx()
	h := b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		cL := img.NRGBAAt(0, y)
		cR := img.NRGBAAt(w-1, y)
		sum += (math.Abs(float64(cL.R)-float64(cR.R)) +
			math.Abs(float64(cL.G)-float64(cR.G)) +
			math.Abs(float64(cL.B)-float64(cR.B))) / (3.0 * 255.0)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += (math.Abs(float64(cT.R)-float64(cB.R)) +
			math.Abs(float64(cT.G)-float64(cB.G)) +
			math.Abs(float64(cT.B)-float64(cB.B))) / (3.0 * 255.0)
		count++
	}
	return sum / float64(count)
}

func trstpClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func trstpClamp01(v float64) float64 {
	return trstpClamp(v, 0.0, 1.0)
}

func trstpLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func trstpSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := trstpClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func trstpBell(x, center, width float64) float64 {
	if width <= 0 {
		return 0
	}
	d := math.Abs(x-center) / width
	if d >= 1.0 {
		return 0
	}
	t := 1.0 - d
	return t * t * (3.0 - 2.0*t)
}

func trstpLerpRGB(a, b trstpRGB, t float64) trstpRGB {
	t = trstpClamp01(t)
	return trstpRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func trstpScaleRGB(c trstpRGB, s float64) trstpRGB {
	return trstpRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func trstpAddRGB(a, b trstpRGB) trstpRGB {
	return trstpRGB{r: a.r + b.r, g: a.g + b.g, b: a.b + b.b}
}

func trstpClampRGB(c trstpRGB) trstpRGB {
	return trstpRGB{
		r: trstpClamp01(c.r),
		g: trstpClamp01(c.g),
		b: trstpClamp01(c.b),
	}
}

func trstpToU8(v float64) uint8 {
	v = trstpClamp01(v)
	return uint8(math.Round(v * 255.0))
}
