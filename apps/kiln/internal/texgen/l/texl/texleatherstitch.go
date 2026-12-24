package texl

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
	tlthsDefaultStyle  = "saddle"
	tlthsDefaultSize   = 512
	tlthsMinSize       = 32
	tlthsMaxSize       = 2048
	tlthsDefaultRepeat = 4
	tlthsMinRepeat     = 1
	tlthsMaxRepeat     = 16
	tlthsDefaultWear   = 0.35
	tlthsMinWear       = 0.0
	tlthsMaxWear       = 1.0
	tlthsDefaultSeed   = int64(42)
)

var tlthsStyleNames = []string{
	"saddle",
	"pebbled",
	"vintage",
}

var TexleatherstitchCommand = &clikit.Command{
	Name:    "texleatherstitch",
	Summary: "Synthesize seamless procedural stitched leather panel, saddle seam, pebbled contrast-thread jacket, and distressed flight-jacket PBR maps",
	Define:  tlthsDefine,
}

type tlthsConfig struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	TintRGB tlthsRGB
	HasTint bool
	Wear    float64
	WearSet bool
	Seed    int64
}

type tlthsOutputs struct {
	Albedo    string `json:"albedo"`
	Normal    string `json:"normal"`
	Roughness string `json:"roughness"`
	AO        string `json:"ao"`
	Height    string `json:"height"`
}

type tlthsReport struct {
	Out              string       `json:"out"`
	Style            string       `json:"style"`
	Size             int          `json:"size,omitempty"`
	Resolution       [2]int       `json:"resolution"`
	Repeat           int          `json:"repeat"`
	Tint             string       `json:"tint,omitempty"`
	Wear             float64      `json:"wear"`
	Seed             int64        `json:"seed"`
	Maps             tlthsOutputs `json:"maps"`
	MeanLuminance    float64      `json:"meanLuminance"`
	MeanRoughness    float64      `json:"meanRoughness"`
	MeanAO           float64      `json:"meanAO"`
	StitchCoverage   float64      `json:"stitchCoverage"`
	WearCoverage     float64      `json:"wearCoverage"`
	SeamlessEdgeDiff float64      `json:"seamlessEdgeDiff"`
}

type tlthsResult struct {
	clikit.Result
	tlthsReport
}

type tlthsRGB struct {
	r, g, b float64
}

type tlthsSample struct {
	albedo     tlthsRGB
	height     float64
	roughness  float64
	stitchMask float64
	wearMask   float64
	creviceAO  float64
}

type tlthsMaps struct {
	albedo    *image.NRGBA
	normal    *image.NRGBA
	roughness *image.NRGBA
	ao        *image.NRGBA
	height    *image.NRGBA
	report    tlthsReport
}

type tlthsStitchHit struct {
	threadMask float64
	threadH    float64
	threadPly  float64
	holeMask   float64
	grooveMask float64
	pucker     float64
}

func tlthsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		out    string
		style  string
		repeat int
		tint   string
		wear   float64
		seed   int64
		asJSON bool
	)

	fs.StringVar(&out, "o", "", "output `directory` or file prefix for 5-map PBR PNGs (albedo, normal, roughness, ao, height; required)")
	fs.StringVar(&style, "style", tlthsDefaultStyle, "stitched leather `style` ("+strings.Join(tlthsStyleNames, ", ")+")")
	size := clikit.SizeVar(fs, tlthsDefaultSize, tlthsMinSize, tlthsMaxSize)
	fs.IntVar(&repeat, "repeat", tlthsDefaultRepeat, fmt.Sprintf("leather panel grid tile `repeat` count across U and V (%d..%d)", tlthsMinRepeat, tlthsMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional `#RRGGBB` hex color tint override for base leather hide")
	fs.Float64Var(&wear, "wear", tlthsDefaultWear, fmt.Sprintf("edge scuffing, pull-up patina, and crease wear `intensity` (%g..%g; uses style default when omitted)", tlthsMinWear, tlthsMaxWear))
	fs.Int64Var(&seed, "seed", tlthsDefaultSeed, "deterministic integer `seed` for leather grain, creases, and stitch variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex leatherstitch takes no positional arguments, got %d", len(args))
		}
		out = strings.TrimSpace(out)
		if out == "" {
			return clikit.Usagef("gen tex leatherstitch requires -o <dir-or-prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tlthsIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tlthsStyleNames, ", "), style)
		}
		if err := size.Check(); err != nil {
			return err
		}
		if err := tlthsCheckIntRange("repeat", repeat, tlthsMinRepeat, tlthsMaxRepeat); err != nil {
			return err
		}
		if err := tlthsCheckFloatRange("wear", wear, tlthsMinWear, tlthsMaxWear); err != nil {
			return err
		}

		tint = strings.TrimSpace(tint)
		var tintRGB tlthsRGB
		hasTint := false
		if tint != "" {
			parsed, normHex, err := tlthsParseHexColor(tint)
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
			wear = tlthsStyleDefaultWear(style)
		}

		cfg := tlthsConfig{
			Style:   style,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    tint,
			TintRGB: tintRGB,
			HasTint: hasTint,
			Wear:    wear,
			WearSet: wearSet,
			Seed:    seed,
		}

		report, err := tlthsGenerateFiles(out, cfg)
		if err != nil {
			return err
		}

		doc := tlthsResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "texleatherstitch"},
			tlthsReport: report,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, stitch=%.3f, wearCov=%.3f, seam=%.4f)\n",
				report.Maps.Albedo, report.Resolution[0], report.Resolution[1], report.Style, report.Repeat,
				report.Wear, report.Seed, report.MeanLuminance, report.MeanRoughness,
				report.StitchCoverage, report.WearCoverage, report.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tlthsIsValidStyle(s string) bool {
	for _, name := range tlthsStyleNames {
		if name == s {
			return true
		}
	}
	return false
}

func tlthsStyleDefaultWear(style string) float64 {
	switch style {
	case "saddle":
		return 0.30
	case "pebbled":
		return 0.25
	case "vintage":
		return 0.72
	default:
		return tlthsDefaultWear
	}
}

func tlthsCheckIntRange(name string, v, lo, hi int) error {
	if v < lo || v > hi {
		return clikit.Usagef("-%s must be between %d and %d, got %d", name, lo, hi, v)
	}
	return nil
}

func tlthsCheckFloatRange(name string, v, lo, hi float64) error {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < lo || v > hi {
		return clikit.Usagef("-%s must be between %g and %g, got %v", name, lo, hi, v)
	}
	return nil
}

func tlthsParseHexColor(s string) (tlthsRGB, string, error) {
	raw := strings.TrimPrefix(strings.TrimSpace(s), "#")
	if len(raw) != 6 {
		return tlthsRGB{}, "", fmt.Errorf("expected #RRGGBB hex color, got %q", s)
	}
	rv, err := strconv.ParseUint(raw[0:2], 16, 8)
	if err != nil {
		return tlthsRGB{}, "", fmt.Errorf("invalid red channel in %q", s)
	}
	gv, err := strconv.ParseUint(raw[2:4], 16, 8)
	if err != nil {
		return tlthsRGB{}, "", fmt.Errorf("invalid green channel in %q", s)
	}
	bv, err := strconv.ParseUint(raw[4:6], 16, 8)
	if err != nil {
		return tlthsRGB{}, "", fmt.Errorf("invalid blue channel in %q", s)
	}
	return tlthsRGB{
		r: float64(rv) / 255.0,
		g: float64(gv) / 255.0,
		b: float64(bv) / 255.0,
	}, "#" + strings.ToLower(raw), nil
}

func tlthsResolveOutputs(out string) tlthsOutputs {
	isDir := strings.HasSuffix(out, string(os.PathSeparator)) || strings.HasSuffix(out, "/")
	if !isDir {
		if info, err := os.Stat(out); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tlthsOutputs{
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
	return tlthsOutputs{
		Albedo:    stem + "_albedo.png",
		Normal:    stem + "_normal.png",
		Roughness: stem + "_roughness.png",
		AO:        stem + "_ao.png",
		Height:    stem + "_height.png",
	}
}

func tlthsWritePNG(path string, img image.Image) error {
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

func tlthsGenerateFiles(out string, cfg tlthsConfig) (tlthsReport, error) {
	maps := tlthsSynthesize(cfg)
	paths := tlthsResolveOutputs(out)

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
		if err := tlthsWritePNG(item.path, item.img); err != nil {
			return tlthsReport{}, err
		}
	}

	report := maps.report
	report.Out = out
	report.Maps = paths
	return report, nil
}

func tlthsSynthesize(cfg tlthsConfig) tlthsMaps {
	w, h := cfg.Width, cfg.Height
	rect := image.Rect(0, 0, w, h)

	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, w*h)
	creviceAO := make([]float64, w*h)

	var sumLuma, sumRough, sumStitch, sumWear float64
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)
	seedU := uint64(cfg.Seed)*0x9e3779b97f4a7c15 ^ 0xbf58476d1ce4e5b9

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			var smp tlthsSample
			switch cfg.Style {
			case "saddle":
				smp = tlthsEvalSaddle(u, v, cfg, seedU)
			case "pebbled":
				smp = tlthsEvalPebbled(u, v, cfg, seedU)
			case "vintage":
				smp = tlthsEvalVintage(u, v, cfg, seedU)
			default:
				smp = tlthsEvalSaddle(u, v, cfg, seedU)
			}

			idx := y*w + x
			hv := tlthsClamp01(smp.height)
			r := tlthsClamp01(smp.roughness)
			heights[idx] = hv
			creviceAO[idx] = tlthsClamp01(smp.creviceAO)

			c := tlthsClampRGB(smp.albedo)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tlthsToU8(c.r),
				G: tlthsToU8(c.g),
				B: tlthsToU8(c.b),
				A: 255,
			})
			ru8 := tlthsToU8(r)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ru8, G: ru8, B: ru8, A: 255})
			hu8 := tlthsToU8(hv)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hu8, G: hu8, B: hu8, A: 255})

			sumLuma += 0.2126*c.r + 0.7152*c.g + 0.0722*c.b
			sumRough += r
			sumStitch += tlthsClamp01(smp.stitchMask)
			sumWear += tlthsClamp01(smp.wearMask)
		}
	}

	// Derive tangent-space normal map and cavity ambient occlusion with toroidal wrapping.
	// Each axis spans one tile, so the slope along it scales with that side.
	normalStrengthX := min(max(tlthsStyleNormalStrength(cfg.Style)*(float64(w)/256.0), 1.5), 14.0)
	normalStrengthY := min(max(tlthsStyleNormalStrength(cfg.Style)*(float64(h)/256.0), 1.5), 14.0)

	var sumAO float64
	// The cavity probe reaches the same fraction of the tile along each axis.
	aoRadiusX := min(max(w/64, 1), 6)
	aoRadiusY := min(max(h/64, 1), 6)

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w

			// 3x3 Sobel gradient on periodic height field.
			tl := heights[ym*w+xm]
			tc := heights[ym*w+x]
			tr := heights[ym*w+xp]
			ml := heights[y*w+xm]
			mr := heights[y*w+xp]
			bl := heights[yp*w+xm]
			bc := heights[yp*w+x]
			br := heights[yp*w+xp]

			dx := (tr + 2.0*mr + br) - (tl + 2.0*ml + bl)
			dy := (bl + 2.0*bc + br) - (tl + 2.0*tc + tr)

			nx := -dx * normalStrengthX * 0.25
			ny := -dy * normalStrengthY * 0.25
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tlthsToU8(nx*0.5 + 0.5),
				G: tlthsToU8(ny*0.5 + 0.5),
				B: tlthsToU8(nz*0.5 + 0.5),
				A: 255,
			})

			// Horizon-style local cavity AO on periodic height field combined with geometric crevice AO.
			hCenter := heights[y*w+x]
			var occ float64
			samples := 0
			for _, off := range [][2]int{
				{-aoRadiusX, 0}, {aoRadiusX, 0}, {0, -aoRadiusY}, {0, aoRadiusY},
				{-aoRadiusX, -aoRadiusY}, {aoRadiusX, -aoRadiusY}, {-aoRadiusX, aoRadiusY}, {aoRadiusX, aoRadiusY},
			} {
				sx := (x + off[0] + w) % w
				sy := (y + off[1] + h) % h
				diff := heights[sy*w+sx] - hCenter
				if diff > 0 {
					occ += diff
				}
				samples++
			}
			cavity := tlthsClamp01(1.0 - (occ/float64(samples))*3.0)
			aoVal := tlthsClamp01(cavity * creviceAO[y*w+x])
			aou8 := tlthsToU8(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: aou8, G: aou8, B: aou8, A: 255})
			sumAO += aoVal
		}
	}

	totalPix := float64(w * h)
	seamDiff := tlthsSeamlessEdgeDiff(albedoImg)

	maps := tlthsMaps{
		albedo:    albedoImg,
		normal:    normalImg,
		roughness: roughImg,
		ao:        aoImg,
		height:    heightImg,
		report: tlthsReport{
			Style:            cfg.Style,
			Resolution:       [2]int{w, h},
			Repeat:           cfg.Repeat,
			Tint:             cfg.Tint,
			Wear:             cfg.Wear,
			Seed:             cfg.Seed,
			MeanLuminance:    sumLuma / totalPix,
			MeanRoughness:    sumRough / totalPix,
			MeanAO:           sumAO / totalPix,
			StitchCoverage:   sumStitch / totalPix,
			WearCoverage:     sumWear / totalPix,
			SeamlessEdgeDiff: seamDiff,
		},
	}
	if w == h {
		maps.report.Size = w
	}
	return maps
}

func tlthsStyleNormalStrength(style string) float64 {
	switch style {
	case "saddle":
		return 5.5
	case "pebbled":
		return 6.8
	case "vintage":
		return 6.2
	default:
		return 5.5
	}
}

// tlthsEvalStitchSegment evaluates a single periodic stitch line along span [minS, maxS]
// at perpendicular offset dPerp, with optional saddle-stitch slant, twisted ply relief,
// recessed stitch groover channel, needle punch holes, and leather tension puckering.
func tlthsEvalStitchSegment(s, dPerp, minS, maxS float64, numStitches int, threadHalfW, slant float64, col, row, side int, seed uint64) tlthsStitchHit {
	if s < minS-0.02 || s > maxS+0.02 {
		return tlthsStitchHit{}
	}
	span := maxS - minS
	if span <= 1e-6 || numStitches < 1 {
		return tlthsStitchHit{}
	}

	absPerp := math.Abs(dPerp)
	// Groover channel cut into the leather along the stitch track.
	inSpan := tlthsSmoothstep(minS-0.015, minS+0.005, s) * (1.0 - tlthsSmoothstep(maxS-0.005, maxS+0.015, s))
	groove := (1.0 - tlthsSmoothstep(threadHalfW*0.7, threadHalfW*1.9, absPerp)) * inSpan

	// Tension pucker dimple around the stitch line.
	pucker := tlthsBell(absPerp, threadHalfW*2.1, threadHalfW*1.8) * inSpan

	t := (s - minS) / span * float64(numStitches)
	if t < 0 || t >= float64(numStitches) {
		return tlthsStitchHit{grooveMask: groove, pucker: pucker}
	}
	cellIdx := int(math.Floor(t))
	ft := t - float64(cellIdx)

	// Small deterministic jitter per stitch for handcrafted realism.
	sh := tlthsHash3D(col*31+cellIdx, row*17+side, side+1, seed^0x5a71)
	jitterPerp := (tlthsHashFloat(sh) - 0.5) * threadHalfW * 0.28
	jitterLen := (tlthsHashFloat(sh^0x319) - 0.5) * 0.04

	startF := 0.14 + jitterLen
	endF := 0.86 + jitterLen
	cellLen := span / float64(numStitches)

	// Needle punch holes at both ends of each stitch segment.
	holeRad := threadHalfW * 0.95
	holeMask := 0.0
	for _, endPos := range []float64{startF, endF} {
		ds := (ft - endPos) * cellLen
		dp := dPerp - jitterPerp - (endPos-0.5)*slant
		d := math.Hypot(ds, dp)
		if d < holeRad {
			hm := 1.0 - tlthsSmoothstep(holeRad*0.35, holeRad, d)
			if hm > holeMask {
				holeMask = hm
			}
		}
	}

	// Raised arched thread segment between startF and endF.
	threadMask := 0.0
	threadH := 0.0
	threadPly := 0.5
	if ft >= startF && ft <= endF {
		uAlong := (ft - startF) / (endF - startF)
		dCenter := (uAlong-0.5)*slant + jitterPerp
		dCross := math.Abs(dPerp - dCenter)
		if dCross < threadHalfW {
			crossNorm := dCross / threadHalfW
			crossProfile := math.Sqrt(math.Max(0.0, 1.0-crossNorm*crossNorm))
			archProfile := math.Sin(math.Pi * uAlong)
			archProfile = math.Pow(math.Max(0.0, archProfile), 0.55)
			threadMask = 1.0 - tlthsSmoothstep(0.62, 1.0, crossNorm)
			threadMask *= tlthsSmoothstep(0.0, 0.10, uAlong) * (1.0 - tlthsSmoothstep(0.90, 1.0, uAlong))
			plyWave := 0.5 + 0.5*math.Sin((uAlong*3.5+(dPerp-dCenter)/threadHalfW*0.75)*2.0*math.Pi)
			threadPly = plyWave
			threadH = crossProfile * archProfile * (0.88 + 0.12*plyWave)
		}
	}

	return tlthsStitchHit{
		threadMask: threadMask,
		threadH:    threadH,
		threadPly:  threadPly,
		holeMask:   holeMask * (1.0 - threadMask*0.75),
		grooveMask: groove,
		pucker:     pucker,
	}
}

func tlthsMergeStitch(a, b tlthsStitchHit) tlthsStitchHit {
	out := a
	if b.threadMask > out.threadMask {
		out.threadMask = b.threadMask
		out.threadH = b.threadH
		out.threadPly = b.threadPly
	}
	if b.holeMask > out.holeMask {
		out.holeMask = b.holeMask
	}
	if b.grooveMask > out.grooveMask {
		out.grooveMask = b.grooveMask
	}
	if b.pucker > out.pucker {
		out.pucker = b.pucker
	}
	return out
}

// tlthsEvalPanelPerimeterStitches evaluates stitches around all 4 inset edges of a leather panel.
func tlthsEvalPanelPerimeterStitches(lx, ly, inset float64, numStitches int, threadHalfW, slant float64, col, row int, seed uint64) tlthsStitchHit {
	var hit tlthsStitchHit
	// Bottom & top horizontal stitch rows.
	hit = tlthsMergeStitch(hit, tlthsEvalStitchSegment(lx, ly-inset, inset, 1.0-inset, numStitches, threadHalfW, slant, col, row, 0, seed))
	hit = tlthsMergeStitch(hit, tlthsEvalStitchSegment(lx, ly-(1.0-inset), inset, 1.0-inset, numStitches, threadHalfW, -slant, col, row, 1, seed))
	// Left & right vertical stitch rows.
	hit = tlthsMergeStitch(hit, tlthsEvalStitchSegment(ly, lx-inset, inset, 1.0-inset, numStitches, threadHalfW, slant, col, row, 2, seed))
	hit = tlthsMergeStitch(hit, tlthsEvalStitchSegment(ly, lx-(1.0-inset), inset, 1.0-inset, numStitches, threadHalfW, -slant, col, row, 3, seed))
	return hit
}

// tlthsEvalSaddle evaluates saddle-stitched full-grain tan leather panels with warm natural pores,
// burnished beveled seam grooves, slanted waxed ecru linen saddle stitching, and subtle edge patina.
func tlthsEvalSaddle(u, v float64, cfg tlthsConfig, seed uint64) tlthsSample {
	reps := cfg.Repeat
	uf := u*float64(reps) + 0.5
	vf := v*float64(reps) + 0.5
	colMod := tlthsWrapInt(int(math.Floor(uf)), reps)
	rowMod := tlthsWrapInt(int(math.Floor(vf)), reps)
	lx := uf - math.Floor(uf)
	ly := vf - math.Floor(vf)

	panelHash := tlthsHash2D(colMod, rowMod, seed^0x1a2b)
	panelTone := (tlthsHashFloat(panelHash) - 0.5) * 0.12
	panelElev := (tlthsHashFloat(panelHash^0x8813) - 0.5) * 0.03

	edgeX := math.Min(lx, 1.0-lx)
	edgeY := math.Min(ly, 1.0-ly)
	edgeDist := math.Min(edgeX, edgeY)

	// Recessed panel butt/lap seam with gently domed cushion shoulder.
	seamGroove := 1.0 - tlthsSmoothstep(0.0, 0.032, edgeDist)
	seamBevel := tlthsSmoothstep(0.018, 0.12, edgeDist)
	edgeBurnish := 1.0 - tlthsSmoothstep(0.0, 0.13, edgeDist)

	// Full-grain natural leather texture: fine organic Worley grain + subtle hide pores + soft wrinkles.
	grainF1, grainF2 := tlthsPeriodicWorley(u, v, reps*14, reps*14, seed^0x219f)
	pebbleDome := tlthsClamp01(1.0 - grainF1*1.15)
	grainCrease := 1.0 - tlthsSmoothstep(0.0, 0.18, grainF2-grainF1)

	poreF1, _ := tlthsPeriodicWorley(u, v, reps*32, reps*32, seed^0x44c3)
	porePit := 1.0 - tlthsSmoothstep(0.05, 0.22, poreF1)

	warpU := u + 0.025*tlthsPeriodicFBM(u, v, reps*3, reps*3, 3, seed^0x7109)
	warpV := v + 0.025*tlthsPeriodicFBM(u+0.27, v+0.19, reps*3, reps*3, 3, seed^0x9107)
	hideMottle := tlthsPeriodicFBM(warpU, warpV, reps*4, reps*4, 4, seed^0x33e1)
	fineLeather := tlthsPeriodicFBM(u, v, reps*20, reps*20, 3, seed^0x55a9)

	// Light scuffing and crease patina controlled by -wear.
	scuffNoise := tlthsPeriodicFBM(warpU, warpV, reps*8, reps*8, 4, seed^0xbb41)
	scuffThresh := 0.78 - 0.42*cfg.Wear
	scuffMask := tlthsSmoothstep(scuffThresh, scuffThresh+0.20, scuffNoise+edgeBurnish*0.18) * (0.25 + 0.75*cfg.Wear)

	// Slanted waxed saddle-stitch perimeter rows.
	stitch := tlthsEvalPanelPerimeterStitches(lx, ly, 0.105, 7, 0.024, 0.020, colMod, rowMod, seed^0x6111)

	// Full-grain saddle tan palette (optionally tinted).
	tanBase := tlthsRGB{0.56, 0.31, 0.15}
	if cfg.HasTint {
		tanBase = cfg.TintRGB
	}
	tanDark := tlthsScaleRGB(tanBase, 0.58)
	tanLight := tlthsLerpRGB(tanBase, tlthsRGB{0.82, 0.60, 0.36}, 0.42)

	leatherCol := tlthsScaleRGB(tanBase, 1.0+panelTone+(hideMottle-0.5)*0.18+(fineLeather-0.5)*0.08)
	leatherCol = tlthsLerpRGB(leatherCol, tanDark, grainCrease*0.20+porePit*0.18+edgeBurnish*(0.24+0.22*cfg.Wear))
	// Scuffs lighten the topcoat slightly toward warm rawhide.
	leatherCol = tlthsLerpRGB(leatherCol, tanLight, scuffMask*0.48)
	// Darken recessed stitch groover channel, needle holes, and panel seam.
	leatherCol = tlthsLerpRGB(leatherCol, tlthsScaleRGB(tanDark, 0.55), stitch.grooveMask*0.35)
	leatherCol = tlthsLerpRGB(leatherCol, tlthsRGB{0.08, 0.05, 0.03}, stitch.holeMask*0.88)
	leatherCol = tlthsLerpRGB(leatherCol, tlthsRGB{0.10, 0.06, 0.03}, seamGroove*0.80)

	// Waxed ecru / cream linen saddle thread.
	threadBase := tlthsRGB{0.86, 0.79, 0.65}
	threadDirty := tlthsRGB{0.64, 0.55, 0.42}
	threadCol := tlthsLerpRGB(threadBase, threadDirty, cfg.Wear*0.45+(1.0-stitch.threadPly)*0.22)
	albedo := tlthsLerpRGB(leatherCol, threadCol, stitch.threadMask)

	// Height synthesis.
	height := 0.48 + panelElev + seamBevel*0.12 - seamGroove*0.28
	height += pebbleDome*0.045 - grainCrease*0.030 - porePit*0.025 + (fineLeather-0.5)*0.02
	height -= stitch.grooveMask * 0.065
	height += stitch.pucker * 0.035
	height -= stitch.holeMask * 0.16
	height -= scuffMask * 0.025
	height = tlthsLerp(height, 0.72+stitch.threadH*0.24, stitch.threadMask)

	// Roughness: warm satin full-grain leather, slightly polished on burnished edges, rougher on scuffs & waxed cord.
	leatherRough := 0.40 + 0.14*grainCrease + 0.10*fineLeather - edgeBurnish*0.08*(1.0-0.5*cfg.Wear) + scuffMask*0.28
	threadRough := 0.74 + 0.12*(1.0-stitch.threadPly)
	rough := tlthsLerp(leatherRough, threadRough, stitch.threadMask)

	crevice := 1.0 - seamGroove*0.58 - stitch.holeMask*0.62 - stitch.grooveMask*0.22 - grainCrease*0.12
	return tlthsSample{
		albedo:     albedo,
		height:     height,
		roughness:  tlthsClamp(rough, 0.22, 0.96),
		stitchMask: stitch.threadMask,
		wearMask:   scuffMask,
		creviceAO:  tlthsClamp(crevice, 0.16, 1.0),
	}
}

// tlthsEvalPebbled evaluates baseball/motorcycle-jacket contrast-thread pebbled black leather
// with pronounced rounded pebble grain, glossy pebble crowns, seam welt piping, and double-row contrast stitching.
func tlthsEvalPebbled(u, v float64, cfg tlthsConfig, seed uint64) tlthsSample {
	reps := cfg.Repeat
	uf := u*float64(reps) + 0.5
	vf := v*float64(reps) + 0.5
	colMod := tlthsWrapInt(int(math.Floor(uf)), reps)
	rowMod := tlthsWrapInt(int(math.Floor(vf)), reps)
	lx := uf - math.Floor(uf)
	ly := vf - math.Floor(vf)

	panelHash := tlthsHash2D(colMod, rowMod, seed^0x2c4d)
	panelTone := (tlthsHashFloat(panelHash) - 0.5) * 0.06

	edgeX := math.Min(lx, 1.0-lx)
	edgeY := math.Min(ly, 1.0-ly)
	edgeDist := math.Min(edgeX, edgeY)

	// Tight jacket panel seam with subtle raised piping welt flanking the groove.
	seamGroove := 1.0 - tlthsSmoothstep(0.0, 0.026, edgeDist)
	seamWelt := tlthsBell(edgeDist, 0.044, 0.028)
	panelCushion := tlthsSmoothstep(0.02, 0.14, edgeDist)

	// Prominent rounded pebble grain using periodic Worley cells.
	pebF1, pebF2 := tlthsPeriodicWorley(u, v, reps*11, reps*11, seed^0x51a7)
	pebEdge := pebF2 - pebF1
	pebbleValley := 1.0 - tlthsSmoothstep(0.0, 0.24, pebEdge)
	pebbleCrown := tlthsSmoothstep(0.06, 0.34, pebEdge) * tlthsClamp01(1.0-pebF1*0.95)
	microGrain := tlthsPeriodicFBM(u, v, reps*18, reps*18, 3, seed^0x82b3)

	// Edge rub and pebble-crown abrasion controlled by -wear.
	wearNoise := tlthsPeriodicFBM(u, v, reps*6, reps*6, 4, seed^0xc4e1)
	edgeWear := (seamWelt*0.65 + (1.0-tlthsSmoothstep(0.0, 0.14, edgeDist))*0.35) * (0.35 + 0.65*wearNoise)
	scuffMask := tlthsSmoothstep(0.74-0.46*cfg.Wear, 0.94-0.46*cfg.Wear, wearNoise*0.75+edgeWear*0.55) * cfg.Wear

	// Crisp double-row contrast stitching around each panel.
	stitchOuter := tlthsEvalPanelPerimeterStitches(lx, ly, 0.095, 8, 0.021, 0.008, colMod, rowMod, seed^0x7222)
	stitchInner := tlthsEvalPanelPerimeterStitches(lx, ly, 0.165, 7, 0.019, 0.008, colMod, rowMod, seed^0x8333)
	stitch := tlthsMergeStitch(stitchOuter, stitchInner)

	// Deep charcoal-black pebbled leather (or user tint).
	blackBase := tlthsRGB{0.10, 0.105, 0.115}
	if cfg.HasTint {
		blackBase = tlthsLerpRGB(tlthsRGB{0.05, 0.05, 0.06}, cfg.TintRGB, 0.85)
	}
	crownTint := tlthsLerpRGB(blackBase, tlthsRGB{0.24, 0.25, 0.27}, 0.28)
	valleyTint := tlthsScaleRGB(blackBase, 0.48)
	scuffTint := tlthsLerpRGB(blackBase, tlthsRGB{0.34, 0.32, 0.31}, 0.62)

	leatherCol := tlthsLerpRGB(valleyTint, crownTint, pebbleCrown)
	leatherCol = tlthsScaleRGB(leatherCol, 1.0+panelTone+(microGrain-0.5)*0.10)
	leatherCol = tlthsLerpRGB(leatherCol, scuffTint, scuffMask*0.72)
	leatherCol = tlthsLerpRGB(leatherCol, tlthsRGB{0.03, 0.03, 0.035}, seamGroove*0.85+stitch.holeMask*0.85)

	// High-contrast baseball/jacket crimson-red heavy nylon thread.
	threadBright := tlthsRGB{0.78, 0.15, 0.13}
	threadShade := tlthsRGB{0.46, 0.08, 0.07}
	threadCol := tlthsLerpRGB(threadShade, threadBright, 0.45+0.55*stitch.threadPly)
	threadCol = tlthsLerpRGB(threadCol, tlthsRGB{0.45, 0.24, 0.22}, cfg.Wear*0.30)

	albedo := tlthsLerpRGB(leatherCol, threadCol, stitch.threadMask)

	// Height: strong rounded pebble domes, piping welt, recessed seam, raised double-row contrast stitches.
	height := 0.44 + panelCushion*0.09 + seamWelt*0.10 - seamGroove*0.26
	height += pebbleCrown*0.13 - pebbleValley*0.08 + (microGrain-0.5)*0.018
	height -= stitch.grooveMask * 0.055
	height += stitch.pucker * 0.030
	height -= stitch.holeMask * 0.15
	height = tlthsLerp(height, 0.74+stitch.threadH*0.24, stitch.threadMask)

	// Glossy-satin pebble crowns vs matte valleys; contrast nylon thread has medium sheen.
	leatherRough := tlthsLerp(0.68, 0.26, pebbleCrown) + 0.08*microGrain + scuffMask*0.30 + cfg.Wear*0.06
	threadRough := 0.56 + 0.14*(1.0-stitch.threadPly)
	rough := tlthsLerp(leatherRough, threadRough, stitch.threadMask)

	crevice := 1.0 - seamGroove*0.60 - stitch.holeMask*0.60 - pebbleValley*0.26 - stitch.grooveMask*0.20
	return tlthsSample{
		albedo:     albedo,
		height:     height,
		roughness:  tlthsClamp(rough, 0.18, 0.96),
		stitchMask: stitch.threadMask,
		wearMask:   scuffMask,
		creviceAO:  tlthsClamp(crevice, 0.14, 1.0),
	}
}

// tlthsEvalVintage evaluates distressed vintage flight-jacket scuffed leather seams
// with dark aviator espresso hide, pull-up crease lightening, abraded suede scuffs,
// asymmetric flat-felled lap seams, and weathered heavy-duty khaki stitching.
func tlthsEvalVintage(u, v float64, cfg tlthsConfig, seed uint64) tlthsSample {
	reps := cfg.Repeat
	uf := u*float64(reps) + 0.5
	vf := v*float64(reps) + 0.5
	colMod := tlthsWrapInt(int(math.Floor(uf)), reps)
	rowMod := tlthsWrapInt(int(math.Floor(vf)), reps)
	lx := uf - math.Floor(uf)
	ly := vf - math.Floor(vf)

	panelHash := tlthsHash2D(colMod, rowMod, seed^0x3f7a)
	panelTone := (tlthsHashFloat(panelHash) - 0.5) * 0.16
	panelElev := (tlthsHashFloat(panelHash^0x7711) - 0.5) * 0.04

	edgeX := math.Min(lx, 1.0-lx)
	edgeY := math.Min(ly, 1.0-ly)
	edgeDist := math.Min(edgeX, edgeY)

	// Asymmetric flat-felled lap seam: left/bottom overlap lip sits higher than right/top under-panel.
	seamGroove := 1.0 - tlthsSmoothstep(0.0, 0.034, edgeDist)
	lapStepX := tlthsSmoothstep(0.02, 0.09, lx) * (1.0 - tlthsSmoothstep(0.14, 0.24, lx))
	lapStepY := tlthsSmoothstep(0.02, 0.09, ly) * (1.0 - tlthsSmoothstep(0.14, 0.24, ly))
	lapRidge := math.Max(lapStepX, lapStepY)

	// Domain-warped organic aviator leather wrinkles & pull-up creases.
	warpU := u + 0.04*tlthsPeriodicFBM(u, v, reps*3, reps*3, 3, seed^0x91e5)
	warpV := v + 0.04*tlthsPeriodicFBM(u+0.33, v+0.17, reps*3, reps*3, 3, seed^0x51e9)

	creaseRaw1 := tlthsPeriodicFBM(warpU, warpV, reps*5, reps*9, 4, seed^0x44a1)
	creaseRaw2 := tlthsPeriodicFBM(warpU+0.41, warpV+0.29, reps*9, reps*5, 4, seed^0x66b2)
	creaseLine1 := 1.0 - tlthsSmoothstep(0.0, 0.085, math.Abs(creaseRaw1-0.5))
	creaseLine2 := 1.0 - tlthsSmoothstep(0.0, 0.085, math.Abs(creaseRaw2-0.5))
	creaseMask := tlthsClamp01(math.Max(creaseLine1, creaseLine2*0.85))

	// Worn pebble grain & fine suede fiber noise.
	grainF1, grainF2 := tlthsPeriodicWorley(u, v, reps*16, reps*16, seed^0x88c3)
	grainCrease := 1.0 - tlthsSmoothstep(0.0, 0.16, grainF2-grainF1)
	grainDome := tlthsClamp01(1.0 - grainF1*1.1)
	suedeNoise := tlthsPeriodicFBM(u, v, reps*24, reps*24, 4, seed^0xaa77)

	// Heavy distressing: edge abrasion on seam lap ridges + pull-up crease scuffs + macro wear patches.
	macroWear := tlthsPeriodicFBM(warpU, warpV, reps*4, reps*4, 4, seed^0xdd13)
	edgeAbrasion := (lapRidge*0.55 + (1.0-tlthsSmoothstep(0.0, 0.16, edgeDist))*0.45) * (0.4 + 0.6*suedeNoise)
	wearSignal := macroWear*0.52 + creaseMask*0.28 + edgeAbrasion*0.42
	wearThresh := 0.72 - 0.48*cfg.Wear
	scuffMask := tlthsSmoothstep(wearThresh, wearThresh+0.22, wearSignal) * (0.20 + 0.80*cfg.Wear)

	// Reinforced flight-jacket stitching: primary perimeter row + secondary lap-seam stitch on overlap sides.
	stitch := tlthsEvalPanelPerimeterStitches(lx, ly, 0.095, 7, 0.023, 0.012, colMod, rowMod, seed^0x9444)
	stitchLapX := tlthsEvalStitchSegment(ly, lx-0.165, 0.165, 0.905, 6, 0.020, 0.010, colMod, rowMod, 4, seed^0x9555)
	stitchLapY := tlthsEvalStitchSegment(lx, ly-0.165, 0.165, 0.905, 6, 0.020, 0.010, colMod, rowMod, 5, seed^0x9666)
	stitch = tlthsMergeStitch(stitch, tlthsMergeStitch(stitchLapX, stitchLapY))

	// Dark aviator espresso brown leather with warm amber/ochre pull-up undertone.
	aviatorBase := tlthsRGB{0.25, 0.15, 0.09}
	if cfg.HasTint {
		aviatorBase = tlthsLerpRGB(tlthsRGB{0.12, 0.07, 0.04}, cfg.TintRGB, 0.82)
	}
	pullUpAmber := tlthsLerpRGB(aviatorBase, tlthsRGB{0.66, 0.43, 0.22}, 0.68)
	scuffedSuede := tlthsLerpRGB(pullUpAmber, tlthsRGB{0.58, 0.41, 0.24}, 0.55)
	oilDark := tlthsScaleRGB(aviatorBase, 0.45)

	leatherCol := tlthsScaleRGB(aviatorBase, 1.0+panelTone+(macroWear-0.5)*0.22)
	// Pull-up lightening along folds and lap ridges.
	leatherCol = tlthsLerpRGB(leatherCol, pullUpAmber, creaseMask*0.45*cfg.Wear+lapRidge*0.28*cfg.Wear)
	// Abraded suede scuffs.
	leatherCol = tlthsLerpRGB(leatherCol, scuffedSuede, scuffMask*0.78)
	// Oil darkening in deep creases, grain valleys, seams, and needle holes.
	leatherCol = tlthsLerpRGB(leatherCol, oilDark, grainCrease*0.22*(1.0-scuffMask*0.5))
	leatherCol = tlthsLerpRGB(leatherCol, tlthsRGB{0.06, 0.035, 0.02}, seamGroove*0.85+stitch.holeMask*0.88)

	// Weathered khaki-tan heavy-duty flight-jacket thread.
	threadClean := tlthsRGB{0.72, 0.61, 0.43}
	threadGrime := tlthsRGB{0.44, 0.35, 0.23}
	threadCol := tlthsLerpRGB(threadClean, threadGrime, 0.25+0.55*cfg.Wear+(1.0-stitch.threadPly)*0.20)

	albedo := tlthsLerpRGB(leatherCol, threadCol, stitch.threadMask)

	// Height: flat-felled lap ridge, deep stress creases, worn-down grain on scuffs, raised stitched seams.
	height := 0.46 + panelElev + lapRidge*0.11 - seamGroove*0.28
	height += (grainDome*0.055 - grainCrease*0.040) * (1.0 - scuffMask*0.55)
	height -= creaseMask * 0.075
	height += (suedeNoise - 0.5) * (0.025 + 0.055*scuffMask)
	height -= stitch.grooveMask * 0.060
	height += stitch.pucker * 0.032
	height -= stitch.holeMask * 0.16
	height = tlthsLerp(height, 0.72+stitch.threadH*0.23, stitch.threadMask)

	// Roughness: oily burnished dark leather (0.38-0.50) contrasting strongly with dry matte abraded scuffs (0.82-0.94).
	intactRough := 0.42 + 0.12*grainCrease + 0.08*suedeNoise - lapRidge*0.06*(1.0-scuffMask)
	scuffRough := 0.80 + 0.16*suedeNoise
	leatherRough := tlthsLerp(intactRough, scuffRough, scuffMask)
	threadRough := 0.78 + 0.14*(1.0-stitch.threadPly)
	rough := tlthsLerp(leatherRough, threadRough, stitch.threadMask)

	crevice := 1.0 - seamGroove*0.62 - stitch.holeMask*0.64 - creaseMask*0.28 - stitch.grooveMask*0.22 - grainCrease*0.12
	return tlthsSample{
		albedo:     albedo,
		height:     height,
		roughness:  tlthsClamp(rough, 0.24, 0.98),
		stitchMask: stitch.threadMask,
		wearMask:   scuffMask,
		creviceAO:  tlthsClamp(crevice, 0.14, 1.0),
	}
}

// --- Periodic procedural noise & math helpers ---

func tlthsSplitMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func tlthsHash2D(x, y int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^ (uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f)
	return tlthsSplitMix64(h)
}

func tlthsHash3D(x, y, z int, seed uint64) uint64 {
	h := seed ^ (uint64(uint32(x)) * 0x9e3779b185ebca87) ^
		(uint64(uint32(y)) * 0xc2b2ae3d27d4eb4f) ^
		(uint64(uint32(z)) * 0x165667b19e3779f9)
	return tlthsSplitMix64(h)
}

func tlthsHashFloat(h uint64) float64 {
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tlthsWrapInt(v, period int) int {
	if period <= 0 {
		return 0
	}
	m := v % period
	if m < 0 {
		m += period
	}
	return m
}

func tlthsPeriodicValueNoise(u, v float64, px, py int, seed uint64) float64 {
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

	x0 := tlthsWrapInt(ix, px)
	x1 := tlthsWrapInt(ix+1, px)
	y0 := tlthsWrapInt(iy, py)
	y1 := tlthsWrapInt(iy+1, py)

	v00 := tlthsHashFloat(tlthsHash2D(x0, y0, seed))
	v10 := tlthsHashFloat(tlthsHash2D(x1, y0, seed))
	v01 := tlthsHashFloat(tlthsHash2D(x0, y1, seed))
	v11 := tlthsHashFloat(tlthsHash2D(x1, y1, seed))

	nx0 := tlthsLerp(v00, v10, sx)
	nx1 := tlthsLerp(v01, v11, sx)
	return tlthsLerp(nx0, nx1, sy)
}

func tlthsPeriodicFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	curPX := px
	curPY := py
	for i := 0; i < octaves; i++ {
		sum += amp * tlthsPeriodicValueNoise(u, v, curPX, curPY, seed+uint64(i)*0x9e3779b9)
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

func tlthsPeriodicWorley(u, v float64, gx, gy int, seed uint64) (float64, float64) {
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
		cy := tlthsWrapInt(iy+dy, gy)
		for dx := -1; dx <= 1; dx++ {
			cx := tlthsWrapInt(ix+dx, gx)
			h := tlthsHash2D(cx, cy, seed)
			px := float64(dx) + tlthsHashFloat(h) - fx
			py := float64(dy) + tlthsHashFloat(tlthsSplitMix64(h)) - fy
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

func tlthsSeamlessEdgeDiff(img *image.NRGBA) float64 {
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

func tlthsClamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func tlthsClamp01(v float64) float64 {
	return tlthsClamp(v, 0.0, 1.0)
}

func tlthsLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tlthsSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tlthsClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tlthsBell(x, center, width float64) float64 {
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

func tlthsLerpRGB(a, b tlthsRGB, t float64) tlthsRGB {
	t = tlthsClamp01(t)
	return tlthsRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tlthsScaleRGB(c tlthsRGB, s float64) tlthsRGB {
	return tlthsRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tlthsClampRGB(c tlthsRGB) tlthsRGB {
	return tlthsRGB{
		r: tlthsClamp01(c.r),
		g: tlthsClamp01(c.g),
		b: tlthsClamp01(c.b),
	}
}

func tlthsToU8(v float64) uint8 {
	v = tlthsClamp01(v)
	return uint8(math.Round(v * 255.0))
}
