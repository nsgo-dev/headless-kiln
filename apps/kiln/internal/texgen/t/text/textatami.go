package text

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
	"strings"
)

const (
	tttmiDefaultSize   = 512
	tttmiMinSize       = 16
	tttmiMaxSize       = 4096
	tttmiDefaultRepeat = 2
	tttmiMinRepeat     = 1
	tttmiMaxRepeat     = 16
	tttmiDefaultWear   = 0.25
	tttmiDefaultSeed   = int64(42)
)

var tttmiStyles = []string{"classic", "ryukyu", "dojo"}
var tttmiTints = []string{"fresh", "aged", "amber", "charcoal"}

var TextatamiCommand = &clikit.Command{
	Name:    "textatami",
	Summary: "Synthesize seamless procedural Japanese woven igusa rush tatami floor mat PBR textures (classic, ryukyu, dojo, and close woven rush weave-fresh, weave-aged, weave-ryukyu)",
	Define:  tttmiDefine,
}

type tttmiResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Style            string  `json:"style"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tttmiOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   string
	Wear   float64
	Seed   int64
}

type tttmiMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	SeamlessEdgeDiff float64
}

type tttmiRGB struct {
	r, g, b float64
}

type tttmiPalette struct {
	rushLight   tttmiRGB
	rushMid     tttmiRGB
	rushDark    tttmiRGB
	rushWorn    tttmiRGB
	seamDark    tttmiRGB
	heriBase    tttmiRGB
	heriPattern tttmiRGB
	heriGold    tttmiRGB
	dojoTrim    tttmiRGB
}

type tttmiOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tttmiMatSample struct {
	matID       int
	orient      int // 0 = horizontal long axis, 1 = vertical long axis
	lu          float64
	lv          float64
	edgeDistU   float64
	edgeDistV   float64
	edgeDistMin float64
}

func tttmiDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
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
	fs.StringVar(&style, "style", "classic", "tatami mat `style` ("+strings.Join(tttmiStyles, ", ")+"), or the close woven rush "+strings.Join(tttmwStyleNames, ", ")+", which writes -o as a directory")
	size := clikit.SizeVar(fs, tttmiDefaultSize, tttmiMinSize, tttmiMaxSize)
	fs.IntVar(&repeat, "repeat", tttmiDefaultRepeat, fmt.Sprintf("tatami layout `repeats` per tile (%d..%d)", tttmiMinRepeat, tttmiMaxRepeat))
	fs.StringVar(&tint, "tint", "fresh", "igusa rush and border color `tint` ("+strings.Join(tttmiTints, ", ")+"; with the woven rush, an optional #RRGGBB color blended into the rush)")
	fs.Float64Var(&wear, "wear", tttmiDefaultWear, fmt.Sprintf("barefoot traffic wear and reed smoothing `intensity` (0..1; default %g with the woven rush)", tttmwDefaultWear))
	fs.Int64Var(&seed, "seed", tttmiDefaultSeed, "deterministic integer `seed` for rush and wear variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex tatami takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex tatami requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if r, ok := tttmwStyleValues[style]; ok {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return tttmwRun(a, set, r, tttmiArgs{style: style, outPrefix: outPrefix, size: size, repeat: repeat, tint: tint, wear: wear, seed: seed, asJSON: asJSON})
		}
		if !tttmiIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(append(append([]string{}, tttmiStyles...), tttmwStyleNames...), ", "), style)
		}

		tint = strings.ToLower(strings.TrimSpace(tint))
		if !tttmiIsValidTint(tint) {
			return clikit.Usagef("-tint must be one of %s, got %q", strings.Join(tttmiTints, ", "), tint)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tttmiMinRepeat || repeat > tttmiMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tttmiMinRepeat, tttmiMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tttmiOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tint,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tttmiSynthesize(opts)
		paths := tttmiResolvePaths(outPrefix)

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
			if err := tttmiWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tttmiResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "textatami"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Resolution:       [2]int{opts.Width, opts.Height},
			Style:            opts.Style,
			Repeat:           opts.Repeat,
			Tint:             opts.Tint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tttmiResolvePaths(outPrefix string) tttmiOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tttmiOutputPaths{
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
	return tttmiOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

// tttmiArgs are the tatami flags the merged tatamiweave styles read.
type tttmiArgs struct {
	style, outPrefix, tint string
	size                   *clikit.Size
	repeat                 int
	wear                   float64
	seed                   int64
	asJSON                 bool
}

func tttmiPickInt(set map[string]bool, name string, flagValue, rDefault int) int {
	if set[name] {
		return flagValue
	}
	return rDefault
}

func tttmiIsValidStyle(s string) bool {
	for _, v := range tttmiStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tttmiIsValidTint(t string) bool {
	for _, v := range tttmiTints {
		if t == v {
			return true
		}
	}
	return false
}

func tttmiGetPalette(tint string) tttmiPalette {
	switch tint {
	case "aged":
		return tttmiPalette{
			rushLight:   tttmiRGB{0.77, 0.70, 0.44},
			rushMid:     tttmiRGB{0.65, 0.57, 0.33},
			rushDark:    tttmiRGB{0.46, 0.39, 0.21},
			rushWorn:    tttmiRGB{0.82, 0.74, 0.50},
			seamDark:    tttmiRGB{0.11, 0.09, 0.06},
			heriBase:    tttmiRGB{0.09, 0.14, 0.12},
			heriPattern: tttmiRGB{0.17, 0.24, 0.19},
			heriGold:    tttmiRGB{0.58, 0.49, 0.28},
			dojoTrim:    tttmiRGB{0.11, 0.11, 0.12},
		}
	case "amber":
		return tttmiPalette{
			rushLight:   tttmiRGB{0.79, 0.62, 0.34},
			rushMid:     tttmiRGB{0.66, 0.48, 0.24},
			rushDark:    tttmiRGB{0.44, 0.31, 0.15},
			rushWorn:    tttmiRGB{0.84, 0.69, 0.43},
			seamDark:    tttmiRGB{0.10, 0.07, 0.04},
			heriBase:    tttmiRGB{0.15, 0.10, 0.09},
			heriPattern: tttmiRGB{0.27, 0.17, 0.13},
			heriGold:    tttmiRGB{0.68, 0.53, 0.26},
			dojoTrim:    tttmiRGB{0.12, 0.11, 0.10},
		}
	case "charcoal":
		return tttmiPalette{
			rushLight:   tttmiRGB{0.34, 0.35, 0.32},
			rushMid:     tttmiRGB{0.25, 0.26, 0.24},
			rushDark:    tttmiRGB{0.15, 0.16, 0.15},
			rushWorn:    tttmiRGB{0.42, 0.42, 0.39},
			seamDark:    tttmiRGB{0.05, 0.05, 0.06},
			heriBase:    tttmiRGB{0.07, 0.08, 0.10},
			heriPattern: tttmiRGB{0.15, 0.17, 0.21},
			heriGold:    tttmiRGB{0.39, 0.38, 0.34},
			dojoTrim:    tttmiRGB{0.08, 0.08, 0.09},
		}
	default: // "fresh" igusa rush green-straw with dark indigo-green silk brocade heri
		return tttmiPalette{
			rushLight:   tttmiRGB{0.69, 0.72, 0.46},
			rushMid:     tttmiRGB{0.56, 0.60, 0.35},
			rushDark:    tttmiRGB{0.38, 0.42, 0.23},
			rushWorn:    tttmiRGB{0.74, 0.72, 0.49},
			seamDark:    tttmiRGB{0.09, 0.10, 0.07},
			heriBase:    tttmiRGB{0.07, 0.12, 0.18},
			heriPattern: tttmiRGB{0.13, 0.22, 0.26},
			heriGold:    tttmiRGB{0.52, 0.50, 0.31},
			dojoTrim:    tttmiRGB{0.10, 0.11, 0.12},
		}
	}
}

func tttmiSynthesize(opts tttmiOptions) tttmiMaps {
	w, h := opts.Width, opts.Height
	total := w * h
	pal := tttmiGetPalette(opts.Tint)
	seedU := uint64(opts.Seed)*0x9e3779b97f4a7c15 ^ 0x7a7a4d1e5f2b91c3

	albedoBuf := make([]tttmiRGB, total)
	heightBuf := make([]float64, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)

	normalStrength := 2.4
	switch opts.Style {
	case "ryukyu":
		normalStrength = 2.1
	case "dojo":
		normalStrength = 3.1
	}

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			idx := y*w + x

			var col tttmiRGB
			var hVal, roughVal, cavVal float64

			switch opts.Style {
			case "ryukyu":
				col, hVal, roughVal, cavVal = tttmiEvalRyukyu(u, v, opts, pal, seedU)
			case "dojo":
				col, hVal, roughVal, cavVal = tttmiEvalDojo(u, v, opts, pal, seedU)
			default:
				col, hVal, roughVal, cavVal = tttmiEvalClassic(u, v, opts, pal, seedU)
			}

			albedoBuf[idx] = col
			heightBuf[idx] = tttmiClamp01(hVal)
			roughBuf[idx] = tttmiClamp01(roughVal)
			cavityBuf[idx] = tttmiClamp01(cavVal)

			sumLuma += 0.2126*col.r + 0.7152*col.g + 0.0722*col.b
			sumRough += roughBuf[idx]
		}
	}

	rect := image.Rect(0, 0, w, h)
	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	// Scale normal gradient relative to resolution so features keep consistent slope; each axis spans one tile, so its slope scales with its own side.
	slopeScaleX := min(max(normalStrength*(float64(w)/256.0), 1.2), 6.5)
	slopeScaleY := min(max(normalStrength*(float64(h)/256.0), 1.2), 6.5)

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			col := albedoBuf[idx]
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tttmiToByte(col.r),
				G: tttmiToByte(col.g),
				B: tttmiToByte(col.b),
				A: 255,
			})

			hb := tttmiToByte(heightBuf[idx])
			heightImg.SetNRGBA(x, y, color.NRGBA{R: hb, G: hb, B: hb, A: 255})

			rb := tttmiToByte(roughBuf[idx])
			roughImg.SetNRGBA(x, y, color.NRGBA{R: rb, G: rb, B: rb, A: 255})

			// Periodic Sobel finite differences for seamless tangent-space normals.
			tl := heightBuf[ym*w+xm]
			tc := heightBuf[ym*w+x]
			tr := heightBuf[ym*w+xp]
			ml := heightBuf[y*w+xm]
			mr := heightBuf[y*w+xp]
			bl := heightBuf[yp*w+xm]
			bc := heightBuf[yp*w+x]
			br := heightBuf[yp*w+xp]

			dx := ((tr + 2.0*mr + br) - (tl + 2.0*ml + bl)) * 0.25 * slopeScaleX
			dy := ((bl + 2.0*bc + br) - (tl + 2.0*tc + tr)) * 0.25 * slopeScaleY

			nx := -dx
			ny := -dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tttmiToByte(nx*0.5 + 0.5),
				G: tttmiToByte(ny*0.5 + 0.5),
				B: tttmiToByte(nz*0.5 + 0.5),
				A: 255,
			})

			// Multi-radius periodic ambient occlusion from local height deficit + explicit seam cavity.
			hCenter := heightBuf[idx]
			avgNear := (tl + tc + tr + ml + mr + bl + bc + br) * 0.125
			r2 := 2
			if min(w, h) >= 256 {
				r2 = 3
			}
			xm2 := (x - r2 + w) % w
			xp2 := (x + r2) % w
			ym2 := (y - r2 + h) % h
			yp2 := (y + r2) % h
			avgFar := (heightBuf[ym2*w+x] + heightBuf[yp2*w+x] + heightBuf[y*w+xm2] + heightBuf[y*w+xp2]) * 0.25

			occNear := math.Max(0, avgNear-hCenter)
			occFar := math.Max(0, avgFar-hCenter)
			ao := 1.0 - tttmiClamp01(occNear*2.4+occFar*1.6+cavityBuf[idx]*0.68)
			ao = tttmiClamp01(0.18 + 0.82*ao)
			ab := tttmiToByte(ao)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ab, G: ab, B: ab, A: 255})
		}
	}

	return tttmiMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma / float64(total),
		MeanRoughness:    sumRough / float64(total),
		SeamlessEdgeDiff: tttmiSeamlessEdgeDiff(albedoImg),
	}
}

// tttmiInterlocking2x1 maps periodic (u, v) onto a seamless interlocking 2:1 tatami mat layout.
// Each repeat unit is partitioned into a 4x4 subgrid containing eight 2:1 mats:
// top-left and bottom-right 2x2 quadrants hold two horizontal 2x1 mats each;
// top-right and bottom-left 2x2 quadrants hold two vertical 1x2 mats each.
func tttmiInterlocking2x1(u, v float64, repeat int) tttmiMatSample {
	rf := float64(repeat)
	// Offset by 0.125 unit (half a subcell) so tile boundaries cut continuously through
	// mat interiors rather than landing directly on a mat-to-mat seam.
	gu := u*rf + 0.125
	gv := v*rf + 0.125

	ru := int(math.Floor(gu)) % repeat
	rv := int(math.Floor(gv)) % repeat
	if ru < 0 {
		ru += repeat
	}
	if rv < 0 {
		rv += repeat
	}

	su := gu - math.Floor(gu)
	sv := gv - math.Floor(gv)

	sx := su * 4.0
	sy := sv * 4.0
	ix := int(math.Floor(sx))
	iy := int(math.Floor(sy))
	if ix > 3 {
		ix = 3
	}
	if iy > 3 {
		iy = 3
	}

	qx := ix / 2
	qy := iy / 2

	var orient int
	var lu, lv float64
	var localMat int

	if qx == qy {
		// Horizontal 2x1 mats: span 2 subcells in X (length 0.5), 1 subcell in Y (width 0.25).
		orient = 0
		lu = (sx - float64(qx*2)) * 0.5
		lv = sy - float64(iy)
		localMat = qy*4 + (iy % 2)
	} else {
		// Vertical 1x2 mats: span 1 subcell in X (width 0.25), 2 subcells in Y (length 0.5).
		orient = 1
		lu = (sy - float64(qy*2)) * 0.5
		lv = sx - float64(ix)
		localMat = qy*4 + 2 + (ix % 2)
	}

	// Express edge distances in isotropic subcell-width units (short edge = 1.0, long edge = 2.0)
	// so seams and bevels have uniform physical thickness on all four sides.
	du := math.Min(lu, 1.0-lu) * 2.0
	dv := math.Min(lv, 1.0-lv)
	dMin := math.Min(du, dv)

	matID := (rv*repeat+ru)*8 + localMat
	return tttmiMatSample{
		matID:       matID,
		orient:      orient,
		lu:          lu,
		lv:          lv,
		edgeDistU:   du,
		edgeDistV:   dv,
		edgeDistMin: dMin,
	}
}

func tttmiEvalClassic(u, v float64, opts tttmiOptions, pal tttmiPalette, seed uint64) (tttmiRGB, float64, float64, float64) {
	ms := tttmiInterlocking2x1(u, v, opts.Repeat)

	// Macro traffic wear field (periodic across tile).
	wearField := tttmiPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*2, 3, seed^0x31a5f9)
	wearMask := tttmiSmoothstep(0.32, 0.78, wearField) * opts.Wear

	// Per-mat natural straw variation + orientation sheen contrast.
	matRand := tttmiHash1(uint64(ms.matID+17), seed^0x517cc1)
	orientShift := 0.045
	if ms.orient == 1 {
		orientShift = -0.045
	}

	// Recessed seam groove between mats.
	const seamWidth = 0.028
	seamMask := 1.0 - tttmiSmoothstep(0.008, seamWidth, ms.edgeDistMin)

	// Silk brocade heri cloth borders along the two long edges of each mat (lv near 0 or 1).
	const heriWidth = 0.115
	heriEdgeDist := ms.edgeDistV
	inHeri := heriEdgeDist < heriWidth
	heriSeam := 1.0 - tttmiSmoothstep(0.0, 0.016, math.Abs(heriEdgeDist-heriWidth))

	var col tttmiRGB
	var hVal, roughVal, cavVal float64

	if inHeri {
		// Coordinates along the heri strip: long axis lu (length 2.0), width axis hw in [0, 1).
		hw := heriEdgeDist / heriWidth
		// Silk warp/weft micro-weave (high frequency along and across strip).
		silkWarp := 0.5 + 0.5*math.Sin(ms.lu*2.0*math.Pi*96.0)
		silkWeft := 0.5 + 0.5*math.Sin(hw*2.0*math.Pi*14.0)
		silkWeave := 0.55*silkWarp + 0.45*silkWeft

		// Traditional woven geometric diamond brocade motif (hishimon).
		bx := math.Mod(ms.lu*32.0, 1.0)
		by := math.Mod(hw*2.0, 1.0)
		dx := math.Abs(bx - 0.5)
		dy := math.Abs(by - 0.5)
		diamond := dx + dy
		brocadeOuter := 1.0 - tttmiSmoothstep(0.34, 0.44, diamond)
		brocadeInner := tttmiSmoothstep(0.14, 0.24, diamond)
		brocadeMotif := brocadeOuter * brocadeInner
		brocadeDot := 1.0 - tttmiSmoothstep(0.08, 0.15, diamond)

		// Fine woven piping trim near the inner edge of the heri.
		piping := 1.0 - tttmiSmoothstep(0.0, 0.09, math.Abs(hw-0.86))

		col = tttmiLerpRGB(pal.heriBase, pal.heriPattern, 0.55*brocadeMotif+0.25*silkWeave)
		col = tttmiLerpRGB(col, pal.heriGold, 0.55*brocadeDot+0.28*piping)

		// Slight wear fades silk sheen slightly on raised brocade edges.
		heriWear := wearMask * 0.35
		col = tttmiScaleRGB(col, 1.0+0.12*heriWear)

		// Cloth height: slightly raised flat ribbon with beveled edge into the mat seam.
		edgeBevel := tttmiSmoothstep(0.008, 0.042, ms.edgeDistMin)
		hVal = 0.66*edgeBevel + 0.05*brocadeMotif + 0.025*silkWeave + 0.03*piping
		roughVal = 0.42 + 0.10*(1.0-brocadeMotif) - 0.06*silkWarp + 0.14*heriWear
		cavVal = (1.0-edgeBevel)*0.85 + 0.12*(1.0-silkWeave)
	} else {
		// Woven igusa rush field: reeds run parallel along short axis (ridges repeat along long axis lu).
		const reedsPerMat = 44.0
		reedPos := ms.lu * reedsPerMat
		reedIdx := int(math.Floor(reedPos))
		reedFrac := reedPos - math.Floor(reedPos)

		// Rounded cylindrical reed profile.
		reedProfile := math.Sin(reedFrac * math.Pi)
		reedRidge := math.Pow(tttmiClamp01(reedProfile), 0.72)

		// Cotton warp thread stitches (tateito) running along the long axis, creating periodic dimples.
		const stitchRows = 14.0
		stitchPhase := ms.lv * stitchRows
		stitchFrac := stitchPhase - math.Floor(stitchPhase)
		// Stagger warp stitches slightly on alternating reeds for authentic woven lock.
		if reedIdx%2 == 1 {
			stitchFrac = math.Mod(stitchFrac+0.5, 1.0)
		}
		stitchDip := 1.0 - tttmiSmoothstep(0.0, 0.22, math.Abs(stitchFrac-0.5))

		// Individual reed color variation (some stalks slightly brighter/greener/darker).
		reedHash := tttmiHash2(uint64(ms.matID*131+reedIdx+1), uint64(ms.orient+3), seed^0x8b4c2d)
		alongFiber := tttmiPeriodicNoise(u, v, opts.Repeat*16, opts.Repeat*16, seed^0x19e7a3)
		microGrain := tttmiPeriodicNoise(u, v, opts.Repeat*48, opts.Repeat*48, seed^0x6d3b11)

		// Wear flattens reed ridges slightly and shifts straw warmer/paler.
		reedRelief := reedRidge * (1.0 - 0.32*wearMask)
		reedTone := tttmiClamp01(0.32 + 0.46*reedRelief + 0.18*(reedHash-0.5) + 0.10*(alongFiber-0.5) + orientShift + 0.08*(matRand-0.5))

		col = tttmiLerpRGB(pal.rushDark, pal.rushMid, tttmiSmoothstep(0.0, 0.55, reedTone))
		col = tttmiLerpRGB(col, pal.rushLight, tttmiSmoothstep(0.45, 1.0, reedTone))
		col = tttmiLerpRGB(col, pal.rushWorn, wearMask*0.52*(0.65+0.35*reedRelief))
		// Darken slightly in stitch dimples and adjacent to the heri seam.
		col = tttmiScaleRGB(col, 1.0-0.14*stitchDip-0.18*heriSeam)

		edgeBevel := tttmiSmoothstep(0.008, 0.048, ms.edgeDistU)
		hVal = (0.34 + 0.46*reedRelief - 0.10*stitchDip + 0.03*(microGrain-0.5)) * edgeBevel
		hVal -= 0.08 * heriSeam

		// Natural igusa rush is semi-matte (0.60..0.78), with valleys rougher and worn crests slightly burnished.
		roughVal = 0.66 + 0.14*(1.0-reedRelief) + 0.06*stitchDip - 0.14*wearMask*reedRelief + 0.04*(microGrain-0.5)
		cavVal = (1.0-reedRelief)*0.42 + stitchDip*0.28 + heriSeam*0.45 + (1.0-edgeBevel)*0.75
	}

	// Blend into deep dark mat-to-mat seam groove.
	if seamMask > 0 {
		col = tttmiLerpRGB(col, pal.seamDark, seamMask*0.92)
		hVal = tttmiLerp(hVal, 0.05, seamMask)
		roughVal = tttmiLerp(roughVal, 0.90, seamMask)
		cavVal = tttmiLerp(cavVal, 0.96, seamMask)
	}

	return col, hVal, roughVal, cavVal
}

func tttmiEvalRyukyu(u, v float64, opts tttmiOptions, pal tttmiPalette, seed uint64) (tttmiRGB, float64, float64, float64) {
	// Borderless square checkerboard: 2*repeat squares per axis so adjacent squares strictly alternate
	// 90-degree orientation across the entire tile and seamlessly across tile borders.
	gridN := opts.Repeat * 2
	gf := float64(gridN)
	// Offset by half a square so tile boundaries cut continuously through square centers.
	gu := u*gf + 0.5
	gv := v*gf + 0.5

	cx := int(math.Floor(gu)) % gridN
	cy := int(math.Floor(gv)) % gridN
	if cx < 0 {
		cx += gridN
	}
	if cy < 0 {
		cy += gridN
	}

	fx := gu - math.Floor(gu)
	fy := gv - math.Floor(gv)

	orient := (cx + cy) & 1
	var lu, lv float64
	if orient == 0 {
		lu, lv = fx, fy
	} else {
		lu, lv = fy, fx
	}

	du := math.Min(fx, 1.0-fx)
	dv := math.Min(fy, 1.0-fy)
	dMin := math.Min(du, dv)

	matID := cy*gridN + cx
	matRand := tttmiHash1(uint64(matID+29), seed^0x4a2f9b)

	// Iconic Ryukyu 90-degree directional sheen contrast between checkerboard squares.
	sheenBias := 0.085
	if orient == 1 {
		sheenBias = -0.075
	}

	wearField := tttmiPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*2, 3, seed^0x92c4e1)
	wearMask := tttmiSmoothstep(0.30, 0.78, wearField) * opts.Wear

	// Close-woven me-seki rush ridges (finer weave pitch than classic bordered tatami).
	const reedsPerSquare = 32.0
	reedPos := lu * reedsPerSquare
	reedIdx := int(math.Floor(reedPos))
	reedFrac := reedPos - math.Floor(reedPos)

	reedProfile := math.Sin(reedFrac * math.Pi)
	reedRidge := math.Pow(tttmiClamp01(reedProfile), 0.68)

	// Fine transverse cotton warp dimples.
	const warpRows = 16.0
	warpPhase := lv * warpRows
	warpFrac := warpPhase - math.Floor(warpPhase)
	if reedIdx%2 == 1 {
		warpFrac = math.Mod(warpFrac+0.5, 1.0)
	}
	warpDip := 1.0 - tttmiSmoothstep(0.0, 0.24, math.Abs(warpFrac-0.5))

	reedHash := tttmiHash2(uint64(matID*97+reedIdx+5), uint64(orient+11), seed^0x71e2c5)
	macroVar := tttmiPeriodicNoise(u, v, opts.Repeat*8, opts.Repeat*8, seed^0x23a917)
	microVar := tttmiPeriodicNoise(u, v, opts.Repeat*32, opts.Repeat*32, seed^0x5c81d4)

	reedRelief := reedRidge * (1.0 - 0.30*wearMask)
	tone := tttmiClamp01(0.34 + 0.44*reedRelief + sheenBias + 0.16*(reedHash-0.5) + 0.08*(macroVar-0.5) + 0.06*(matRand-0.5))

	col := tttmiLerpRGB(pal.rushDark, pal.rushMid, tttmiSmoothstep(0.0, 0.52, tone))
	col = tttmiLerpRGB(col, pal.rushLight, tttmiSmoothstep(0.45, 1.0, tone))
	col = tttmiLerpRGB(col, pal.rushWorn, wearMask*0.48*(0.60+0.40*reedRelief))
	col = tttmiScaleRGB(col, 1.0-0.11*warpDip)

	// Rounded borderless edge tuck into the tight recessed seam between squares.
	const seamWidth = 0.032
	const bevelWidth = 0.085
	bevel := tttmiSmoothstep(seamWidth*0.4, bevelWidth, dMin)
	seamMask := 1.0 - tttmiSmoothstep(0.008, seamWidth, dMin)

	hVal := (0.36 + 0.44*reedRelief - 0.08*warpDip + 0.025*(microVar-0.5)) * (0.30 + 0.70*bevel)
	roughVal := 0.62 + 0.13*(1.0-reedRelief) + 0.05*warpDip - 0.12*wearMask*reedRelief + 0.035*(microVar-0.5)
	if orient == 1 {
		roughVal += 0.035
	} else {
		roughVal -= 0.025
	}
	cavVal := (1.0-reedRelief)*0.36 + warpDip*0.22 + (1.0-bevel)*0.55

	if seamMask > 0 {
		col = tttmiLerpRGB(col, pal.seamDark, seamMask*0.88)
		hVal = tttmiLerp(hVal, 0.06, seamMask)
		roughVal = tttmiLerp(roughVal, 0.88, seamMask)
		cavVal = tttmiLerp(cavVal, 0.94, seamMask)
	}

	return col, hVal, roughVal, cavVal
}

func tttmiEvalDojo(u, v float64, opts tttmiOptions, pal tttmiPalette, seed uint64) (tttmiRGB, float64, float64, float64) {
	ms := tttmiInterlocking2x1(u, v, opts.Repeat)

	// Barefoot sparring/footwork wear paths (broad organic traffic patches + micro scuff streaks).
	wearBroad := tttmiPeriodicFBM(u, v, opts.Repeat*2, opts.Repeat*2, 3, seed^0xa41c73)
	wearScuff := tttmiPeriodicNoise(u, v, opts.Repeat*12, opts.Repeat*12, seed^0xd72b49)
	wearMask := tttmiClamp01((tttmiSmoothstep(0.28, 0.76, wearBroad)*0.78 + wearScuff*0.22) * opts.Wear)

	matRand := tttmiHash1(uint64(ms.matID+41), seed^0x3b8e19)
	orientShift := 0.03
	if ms.orient == 1 {
		orientShift = -0.03
	}

	// Crisp dark charcoal reinforced trim seam around full perimeter of each dojo mat.
	const seamWidth = 0.026
	const trimWidth = 0.072
	seamMask := 1.0 - tttmiSmoothstep(0.008, seamWidth, ms.edgeDistMin)
	inTrim := ms.edgeDistMin < trimWidth
	trimEdgeGroove := 1.0 - tttmiSmoothstep(0.0, 0.015, math.Abs(ms.edgeDistMin-trimWidth))

	var col tttmiRGB
	var hVal, roughVal, cavVal float64

	if inTrim {
		// Heavy-duty matte charcoal vinyl/canvas edge trim with subtle pebbled grip grain.
		pebble := tttmiPeriodicNoise(u, v, opts.Repeat*64, opts.Repeat*64, seed^0x59f12a)
		bevel := tttmiSmoothstep(0.008, 0.042, ms.edgeDistMin)

		col = tttmiScaleRGB(pal.dojoTrim, 0.88+0.22*pebble+0.12*wearMask)
		hVal = 0.62*bevel + 0.04*(pebble-0.5)
		roughVal = 0.56 + 0.10*(1.0-pebble) - 0.10*wearMask
		cavVal = (1.0-bevel)*0.82 + 0.14*(1.0-pebble)
	} else {
		// Crisp cross-ribbed straw grip weave (high-traction tatami-omote embossed ribs).
		const ribFreqU = 16.0 // along long axis
		const ribFreqV = 8.0  // along short axis

		waveU := math.Pow(0.5+0.5*math.Cos(ms.lu*2.0*math.Pi*ribFreqU), 0.75)
		waveV := math.Pow(0.5+0.5*math.Cos(ms.lv*2.0*math.Pi*ribFreqV), 0.75)
		basket := 0.5 + 0.5*math.Cos(ms.lu*math.Pi*ribFreqU)*math.Cos(ms.lv*math.Pi*ribFreqV)
		ribHeight := tttmiLerp(waveU, waveV, basket)
		crossValley := 1.0 - ribHeight

		macroGrip := tttmiPeriodicNoise(u, v, opts.Repeat*16, opts.Repeat*16, seed^0x6e4d23)
		microGrip := tttmiPeriodicNoise(u, v, opts.Repeat*48, opts.Repeat*48, seed^0x883b1c)

		// Barefoot traffic polishes and slightly flattens the high-traction grip rib crests.
		wornRib := ribHeight * (1.0 - 0.36*wearMask)
		tone := tttmiClamp01(0.28 + 0.52*wornRib + 0.14*(macroGrip-0.5) + orientShift + 0.06*(matRand-0.5))

		// Dojo mats have a slightly firmer, more muted utility olive-straw tone.
		dojoDark := tttmiLerpRGB(pal.rushDark, pal.dojoTrim, 0.18)
		dojoMid := tttmiLerpRGB(pal.rushMid, pal.rushDark, 0.14)
		dojoLight := tttmiLerpRGB(pal.rushLight, pal.rushMid, 0.10)

		col = tttmiLerpRGB(dojoDark, dojoMid, tttmiSmoothstep(0.0, 0.50, tone))
		col = tttmiLerpRGB(col, dojoLight, tttmiSmoothstep(0.45, 1.0, tone))
		col = tttmiLerpRGB(col, pal.rushWorn, wearMask*0.58*(0.55+0.45*wornRib))
		col = tttmiScaleRGB(col, 1.0-0.22*trimEdgeGroove)

		hVal = 0.22 + 0.62*wornRib + 0.035*(microGrip-0.5) - 0.12*trimEdgeGroove
		// Barefoot polishing lowers roughness on rib crests while valleys remain grippy & matte.
		roughVal = 0.54 + 0.26*crossValley - 0.20*wearMask*wornRib + 0.04*(microGrip-0.5)
		cavVal = crossValley*0.58 + trimEdgeGroove*0.55
	}

	if seamMask > 0 {
		col = tttmiLerpRGB(col, pal.seamDark, seamMask*0.95)
		hVal = tttmiLerp(hVal, 0.04, seamMask)
		roughVal = tttmiLerp(roughVal, 0.92, seamMask)
		cavVal = tttmiLerp(cavVal, 0.98, seamMask)
	}

	return col, hVal, roughVal, cavVal
}

func tttmiPeriodicFBM(u, v float64, periodU, periodV, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	pu := periodU
	pv := periodV
	for i := 0; i < octaves; i++ {
		sum += amp * tttmiPeriodicNoise(u, v, pu, pv, seed+uint64(i)*0x9e3779b97f4a7c15)
		ampSum += amp
		amp *= 0.5
		pu *= 2
		pv *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tttmiPeriodicNoise(u, v float64, periodU, periodV int, seed uint64) float64 {
	if periodU < 1 {
		periodU = 1
	}
	if periodV < 1 {
		periodV = 1
	}
	x := u * float64(periodU)
	y := v * float64(periodV)

	x0 := int(math.Floor(x)) % periodU
	y0 := int(math.Floor(y)) % periodV
	if x0 < 0 {
		x0 += periodU
	}
	if y0 < 0 {
		y0 += periodV
	}
	x1 := (x0 + 1) % periodU
	y1 := (y0 + 1) % periodV

	fx := x - math.Floor(x)
	fy := y - math.Floor(y)
	sx := fx * fx * (3.0 - 2.0*fx)
	sy := fy * fy * (3.0 - 2.0*fy)

	n00 := tttmiHash2(uint64(x0), uint64(y0), seed)
	n10 := tttmiHash2(uint64(x1), uint64(y0), seed)
	n01 := tttmiHash2(uint64(x0), uint64(y1), seed)
	n11 := tttmiHash2(uint64(x1), uint64(y1), seed)

	nx0 := tttmiLerp(n00, n10, sx)
	nx1 := tttmiLerp(n01, n11, sx)
	return tttmiLerp(nx0, nx1, sy)
}

func tttmiHash1(x, seed uint64) float64 {
	h := x*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9
	h = (h ^ (h >> 30)) * 0xbf58476d1ce4e5b9
	h = (h ^ (h >> 27)) * 0x94d049bb133111eb
	h = h ^ (h >> 31)
	return float64(h>>11) / float64(uint64(1)<<53)
}

func tttmiHash2(x, y, seed uint64) float64 {
	return tttmiHash1(x*0x9e3779b97f4a7c15^y*0x517cc1b727220a95, seed)
}

func tttmiSeamlessEdgeDiff(img *image.NRGBA) float64 {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 2 || h < 2 {
		return 0
	}
	var sum float64
	count := 0
	for y := 0; y < h; y++ {
		sum += tttmiRGBDiff(img.NRGBAAt(0, y), img.NRGBAAt(w-1, y))
		count++
	}
	for x := 0; x < w; x++ {
		sum += tttmiRGBDiff(img.NRGBAAt(x, 0), img.NRGBAAt(x, h-1))
		count++
	}
	return sum / float64(count)
}

func tttmiRGBDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tttmiWritePNG(path string, img image.Image) error {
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

func tttmiLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tttmiLerpRGB(a, b tttmiRGB, t float64) tttmiRGB {
	return tttmiRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tttmiScaleRGB(c tttmiRGB, s float64) tttmiRGB {
	return tttmiRGB{
		r: tttmiClamp01(c.r * s),
		g: tttmiClamp01(c.g * s),
		b: tttmiClamp01(c.b * s),
	}
}

func tttmiSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 == edge0 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tttmiClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func tttmiClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tttmiToByte(v float64) uint8 {
	v = tttmiClamp01(v)
	return uint8(math.Round(v * 255.0))
}
