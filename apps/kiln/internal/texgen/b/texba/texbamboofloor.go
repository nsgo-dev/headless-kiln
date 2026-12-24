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
	tbmbpDefaultStyle  = "plank"
	tbmbpDefaultSize   = 512
	tbmbpMinSize       = 16
	tbmbpMaxSize       = 4096
	tbmbpDefaultRepeat = 4
	tbmbpMinRepeat     = 2
	tbmbpMaxRepeat     = 32
	tbmbpDefaultWear   = 0.25
	tbmbpDefaultSeed   = int64(42)
)

var tbmbpStyles = []string{"plank", "parquet", "woven"}

var tbmbpNamedTints = map[string]tbmbpRGB{
	"natural":    {0.78, 0.64, 0.41},
	"honey":      {0.76, 0.54, 0.26},
	"carbonized": {0.48, 0.31, 0.17},
	"espresso":   {0.26, 0.17, 0.12},
	"blonde":     {0.85, 0.76, 0.56},
	"sage":       {0.52, 0.58, 0.42},
	"amber":      {0.72, 0.45, 0.20},
	"walnut":     {0.39, 0.26, 0.18},
}

var TexbamboofloorCommand = &clikit.Command{
	Name:    "texbamboofloor",
	Summary: "Synthesize seamless procedural bamboo strip plank flooring, carbonized parquet bamboo tiles, and woven split-bamboo matting PBR textures",
	Define:  tbmbpDefine,
}

type tbmbpResult struct {
	clikit.Result
	OutPrefix        string  `json:"outPrefix"`
	Albedo           string  `json:"albedo"`
	Normal           string  `json:"normal"`
	Roughness        string  `json:"roughness"`
	AO               string  `json:"ao"`
	Height           string  `json:"height"`
	Style            string  `json:"style"`
	Size             int     `json:"size,omitempty"`
	Resolution       [2]int  `json:"resolution"`
	Repeat           int     `json:"repeat"`
	Tint             string  `json:"tint"`
	Wear             float64 `json:"wear"`
	Seed             int64   `json:"seed"`
	MeanLuminance    float64 `json:"meanLuminance"`
	MeanRoughness    float64 `json:"meanRoughness"`
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tbmbpOptions struct {
	Style   string
	Width   int
	Height  int
	Repeat  int
	Tint    string
	TintRGB tbmbpRGB
	HasTint bool
	Wear    float64
	Seed    int64
}

type tbmbpOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tbmbpMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.Gray
	AO               *image.Gray
	Height           *image.Gray
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	SeamlessEdgeDiff float64
}

type tbmbpRGB struct {
	r, g, b float64
}

type tbmbpSample struct {
	albedo    tbmbpRGB
	height    float64
	roughness float64
	cavity    float64
	microNX   float64
	microNY   float64
}

func tbmbpDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tint      string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix`, PNG path, or directory for PBR maps (required)")
	fs.StringVar(&style, "style", tbmbpDefaultStyle, "bamboo flooring `style` ("+strings.Join(tbmbpStyles, ", ")+")")
	size := clikit.SizeVar(fs, tbmbpDefaultSize, tbmbpMinSize, tbmbpMaxSize)
	fs.IntVar(&repeat, "repeat", tbmbpDefaultRepeat, fmt.Sprintf("bamboo plank, parquet block, or weave `repeats` per tile (%d..%d)", tbmbpMinRepeat, tbmbpMaxRepeat))
	fs.StringVar(&tint, "tint", "", "optional base color `tint` (#RRGGBB or named: natural, honey, carbonized, espresso, blonde, sage, amber, walnut)")
	fs.Float64Var(&wear, "wear", tbmbpDefaultWear, "surface scuffing, varnish dulling, and seam grime `intensity` (0..1)")
	fs.Int64Var(&seed, "seed", tbmbpDefaultSeed, "deterministic integer `seed` for culm fiber, node placement, and weathering variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex bamboofloor takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex bamboofloor requires -o <prefix>")
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tbmbpIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, got %q", strings.Join(tbmbpStyles, ", "), style)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tbmbpMinRepeat || repeat > tbmbpMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tbmbpMinRepeat, tbmbpMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		tintNorm, tintRGB, hasTint, err := tbmbpParseTint(tint)
		if err != nil {
			return clikit.Usagef("-tint: %v", err)
		}

		opts := tbmbpOptions{
			Style:   style,
			Width:   size.W,
			Height:  size.H,
			Repeat:  repeat,
			Tint:    tintNorm,
			TintRGB: tintRGB,
			HasTint: hasTint,
			Wear:    wear,
			Seed:    seed,
		}

		maps := tbmbpSynthesize(opts)
		paths := tbmbpResolvePaths(outPrefix)

		if err := tbmbpWritePNG(paths.albedo, maps.Albedo); err != nil {
			return err
		}
		if err := tbmbpWritePNG(paths.normal, maps.Normal); err != nil {
			return err
		}
		if err := tbmbpWritePNG(paths.roughness, maps.Roughness); err != nil {
			return err
		}
		if err := tbmbpWritePNG(paths.ao, maps.AO); err != nil {
			return err
		}
		if err := tbmbpWritePNG(paths.height, maps.Height); err != nil {
			return err
		}

		reportTint := opts.Tint
		if reportTint == "" {
			reportTint = "default"
		}
		doc := tbmbpResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texbamboofloor"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Style:            opts.Style,
			Resolution:       [2]int{opts.Width, opts.Height},
			Repeat:           opts.Repeat,
			Tint:             reportTint,
			Wear:             opts.Wear,
			Seed:             opts.Seed,
			MeanLuminance:    maps.MeanLuminance,
			MeanRoughness:    maps.MeanRoughness,
			MeanAO:           maps.MeanAO,
			SeamlessEdgeDiff: maps.SeamlessEdgeDiff,
		}
		if opts.Width == opts.Height {
			doc.Size = opts.Width
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s (%dx%d, style=%s, repeat=%d, tint=%s, wear=%.2f, seed=%d, luma=%.4f, rough=%.4f, ao=%.4f, seam=%.4f)\n",
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, reportTint, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tbmbpIsValidStyle(s string) bool {
	for _, v := range tbmbpStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tbmbpParseTint(raw string) (string, tbmbpRGB, bool, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "default" {
		return "", tbmbpRGB{}, false, nil
	}
	if rgb, ok := tbmbpNamedTints[s]; ok {
		return s, rgb, true, nil
	}
	if strings.HasPrefix(s, "#") && len(s) == 7 {
		v, err := strconv.ParseUint(s[1:], 16, 32)
		if err != nil {
			return "", tbmbpRGB{}, false, fmt.Errorf("invalid hex color %q", raw)
		}
		rgb := tbmbpRGB{
			r: float64((v>>16)&0xff) / 255.0,
			g: float64((v>>8)&0xff) / 255.0,
			b: float64(v&0xff) / 255.0,
		}
		return s, rgb, true, nil
	}
	return "", tbmbpRGB{}, false, fmt.Errorf("expected #RRGGBB or named tint, got %q", raw)
}

func tbmbpResolvePaths(outPrefix string) tbmbpOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tbmbpOutputPaths{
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
	return tbmbpOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tbmbpSynthesize(opts tbmbpOptions) tbmbpMaps {
	w, h := opts.Width, opts.Height
	total := w * h

	heights := make([]float64, total)
	albedoBuf := make([]tbmbpRGB, total)
	roughBuf := make([]float64, total)
	cavityBuf := make([]float64, total)
	microNXBuf := make([]float64, total)
	microNYBuf := make([]float64, total)

	seedU := uint64(opts.Seed)

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) / float64(h)
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) / float64(w)
			var smp tbmbpSample
			switch opts.Style {
			case "parquet":
				smp = tbmbpEvalParquet(u, v, opts, seedU)
			case "woven":
				smp = tbmbpEvalWoven(u, v, opts, seedU)
			default:
				smp = tbmbpEvalPlank(u, v, opts, seedU)
			}
			idx := y*w + x
			heights[idx] = tbmbpClamp01(smp.height)
			albedoBuf[idx] = smp.albedo
			roughBuf[idx] = tbmbpClamp01(smp.roughness)
			cavityBuf[idx] = tbmbpClamp01(smp.cavity)
			microNXBuf[idx] = smp.microNX
			microNYBuf[idx] = smp.microNY
		}
	}

	albedoImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	normalImg := image.NewNRGBA(image.Rect(0, 0, w, h))
	roughImg := image.NewGray(image.Rect(0, 0, w, h))
	aoImg := image.NewGray(image.Rect(0, 0, w, h))
	heightImg := image.NewGray(image.Rect(0, 0, w, h))

	normalStrength := 2.6
	switch opts.Style {
	case "parquet":
		normalStrength = 3.0
	case "woven":
		normalStrength = 3.2
	}
	// Each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/512.0), 0.85)
	gradScaleY := max(normalStrength*(float64(h)/512.0), 0.85)

	var sumLuma, sumRough, sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

			// Periodic 3x3 Sobel filter preserves seamless normal continuity across tile borders.
			hTL := heights[ym*w+xm]
			hT := heights[ym*w+x]
			hTR := heights[ym*w+xp]
			hL := heights[y*w+xm]
			hC := heights[idx]
			hR := heights[y*w+xp]
			hBL := heights[yp*w+xm]
			hB := heights[yp*w+x]
			hBR := heights[yp*w+xp]

			dx := ((hTR + 2*hR + hBR) - (hTL + 2*hL + hBL)) * 0.25 * gradScaleX
			dy := ((hBL + 2*hB + hBR) - (hTL + 2*hT + hTR)) * 0.25 * gradScaleY

			nx := -dx + microNXBuf[idx]
			ny := -dy + microNYBuf[idx]
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tbmbpToByte(nx*0.5 + 0.5),
				G: tbmbpToByte(ny*0.5 + 0.5),
				B: tbmbpToByte(nz*0.5 + 0.5),
				A: 255,
			})

			localMean := (hTL + hT + hTR + hL + hC + hR + hBL + hB + hBR) / 9.0
			crevice := tbmbpClamp01((localMean - hC) * 2.4)
			ao := tbmbpClamp01(1.0 - cavityBuf[idx]*0.76 - crevice*0.24)
			aoImg.SetGray(x, y, color.Gray{Y: tbmbpToByte(ao)})
			sumAO += ao

			heightImg.SetGray(x, y, color.Gray{Y: tbmbpToByte(hC)})

			rVal := roughBuf[idx]
			roughImg.SetGray(x, y, color.Gray{Y: tbmbpToByte(rVal)})
			sumRough += rVal

			c := albedoBuf[idx]
			rC := tbmbpClamp01(c.r)
			gC := tbmbpClamp01(c.g)
			bC := tbmbpClamp01(c.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tbmbpToByte(rC),
				G: tbmbpToByte(gC),
				B: tbmbpToByte(bC),
				A: 255,
			})
			sumLuma += 0.2126*rC + 0.7152*gC + 0.0722*bC
		}
	}

	invTotal := 1.0 / float64(total)
	seamDiff := tbmbpSeamlessEdgeDiff(albedoImg)

	return tbmbpMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		SeamlessEdgeDiff: seamDiff,
	}
}

// tbmbpBambooGrain holds per-point bamboo vascular fiber and nodal knuckle attributes.
type tbmbpBambooGrain struct {
	fiber     float64 // 0..1 fine longitudinal vascular streaks
	fleck     float64 // 0..1 elongated dark parenchyma flecks
	nodeBand  float64 // 0..1 broad caramelized nodal band
	nodeRidge float64 // -1..1 crisp double-ridge diaphragm bump
	roughMod  float64 // roughness modulation from fibers and node
}

// tbmbpEvalBambooGrain evaluates strictly periodic bamboo vascular bundles, parenchyma flecks,
// and transverse nodal rings along grain axis s in [0,1) and across-grain axis t in [0,1).
func tbmbpEvalBambooGrain(s, t float64, sPeriod, tPeriod int, nodeCount int, stripID, seed uint64) tbmbpBambooGrain {
	// Deterministic per-strip phase offsets that preserve integer periodicity.
	phaseS := tbmbpHash1(stripID, seed^0x1a2b)
	phaseT := tbmbpHash1(stripID, seed^0x3c4d)

	// Fine longitudinal vascular striations (high frequency across t, stretched along s).
	warp := (tbmbpPeriodicNoise(s+phaseS, t+phaseT, sPeriod*2, seed^0x5e6f) - 0.5) * 0.018
	fiberCoarse := tbmbpPeriodicNoise(s+phaseS, (t+warp)*3.0+phaseT, sPeriod*4, seed^0x7182)
	fiberFine := tbmbpPeriodicNoise(s*2.0+phaseS, (t+warp)*9.0+phaseT, tPeriod*4, seed^0x93a4)
	fiber := tbmbpClamp01(fiberCoarse*0.55 + fiberFine*0.45)

	// Characteristic dark resinous vascular flecks (tiny elongated dashes along the culm).
	fleckNoise := tbmbpPeriodicNoise(s*2.0+phaseS*1.3, t*10.0+phaseT*1.7, sPeriod*6, seed^0xb5c6)
	fleckMask := tbmbpSmoothstep(0.66, 0.90, fleckNoise) * (0.45 + 0.55*fiberFine)

	// Transverse bamboo nodal knuckles: evenly spaced with per-strip phase shift, strictly periodic.
	nodeBand := 0.0
	nodeRidge := 0.0
	if nodeCount > 0 {
		ns := tbmbpWrap01(s*float64(nodeCount) + phaseS)
		// Slight organic bow of the node ring across the strip width.
		bow := (tbmbpPeriodicNoise(s+phaseS, t+phaseT, tPeriod*2, seed^0xd7e8) - 0.5) * 0.035
		dist := math.Abs(ns - 0.5 + bow)
		if dist > 0.5 {
			dist = 1.0 - dist
		}
		// Broad toasted gradient around the knuckle.
		nodeBand = 1.0 - tbmbpSmoothstep(0.015, 0.11, dist)
		// Crisp twin-line nodal diaphragm groove and raised lip.
		lip := 1.0 - tbmbpSmoothstep(0.008, 0.032, dist)
		groove := 1.0 - tbmbpSmoothstep(0.002, 0.011, dist)
		nodeRidge = lip*0.65 - groove*1.15
	}

	roughMod := (0.5-fiber)*0.08 + fleckMask*0.10 + nodeBand*0.09
	return tbmbpBambooGrain{
		fiber:     fiber,
		fleck:     fleckMask,
		nodeBand:  nodeBand,
		nodeRidge: nodeRidge,
		roughMod:  roughMod,
	}
}

// tbmbpEvalPlank synthesizes Horizontal Natural Bamboo Strip Planks:
// staggered running-bond engineered planks, each built from 3 laminated horizontal bamboo strips
// with authentic transverse nodal knuckles, V-groove perimeter bevels, satin urethane sheen, and traffic wear.
func tbmbpEvalPlank(u, v float64, opts tbmbpOptions, seed uint64) tbmbpSample {
	cols := opts.Repeat
	rows := opts.Repeat * 2

	baseLight := tbmbpRGB{0.83, 0.70, 0.45}
	baseMid := tbmbpRGB{0.71, 0.55, 0.31}
	nodeCol := tbmbpRGB{0.44, 0.28, 0.13}
	grooveCol := tbmbpRGB{0.20, 0.13, 0.07}
	wearCol := tbmbpRGB{0.62, 0.54, 0.42}
	grimeCol := tbmbpRGB{0.24, 0.19, 0.13}

	if opts.HasTint {
		baseLight = tbmbpLerpRGB(baseLight, tbmbpScaleRGB(opts.TintRGB, 1.15), 0.72)
		baseMid = tbmbpLerpRGB(baseMid, tbmbpScaleRGB(opts.TintRGB, 0.88), 0.72)
		nodeCol = tbmbpLerpRGB(nodeCol, tbmbpScaleRGB(opts.TintRGB, 0.50), 0.60)
	}

	// Row index and local vertical coordinate within the plank.
	fv := v * float64(rows)
	rowIdx := int(math.Floor(fv)) % rows
	lv := fv - math.Floor(fv) // 0..1 across plank height

	// Periodic running-bond horizontal stagger per row (wraps modulo cols).
	stagger := math.Mod(float64(rowIdx)*0.5+tbmbpHash1(uint64(rowIdx), seed^0x2211)*0.25, 1.0)
	fu := tbmbpWrap01(u+stagger/float64(cols)) * float64(cols)
	colIdx := int(math.Floor(fu)) % cols
	lu := fu - math.Floor(fu) // 0..1 along plank length

	plankID := uint64(rowIdx*131 + colIdx*17)

	// 3 laminated horizontal bamboo strips inside each plank.
	const stripsPerPlank = 3
	sv := lv * float64(stripsPerPlank)
	stripIdx := int(math.Floor(sv))
	if stripIdx >= stripsPerPlank {
		stripIdx = stripsPerPlank - 1
	}
	slv := sv - math.Floor(sv)
	stripID := plankID*11 + uint64(stripIdx)

	// Subtle per-plank and per-strip natural bamboo tone shift.
	plankTone := (tbmbpHash2(uint64(colIdx), uint64(rowIdx), seed^0x4433) - 0.5) * 0.12
	stripTone := (tbmbpHash1(stripID, seed^0x6655) - 0.5) * 0.09

	// Evaluate strictly periodic bamboo culm grain along horizontal axis u.
	grain := tbmbpEvalBambooGrain(u, v, cols*2, rows*3, cols*2, stripID, seed^0x8877)

	// Perimeter V-groove bevel between planks.
	edgeU := math.Min(lu, 1.0-lu)
	edgeV := math.Min(lv, 1.0-lv)
	// Compensate aspect ratio so butt-joint bevels and long-edge bevels have matching pixel width.
	buttDist := edgeU * 2.0
	longDist := edgeV
	plankEdge := math.Min(buttDist, longDist)

	grooveMask := 1.0 - tbmbpSmoothstep(0.012, 0.036, plankEdge)
	bevelMask := 1.0 - tbmbpSmoothstep(0.036, 0.085, plankEdge)

	// Fine glue-line micro-seam between the 3 laminated horizontal strips inside each plank.
	stripEdge := math.Min(slv, 1.0-slv)
	glueLine := (1.0 - tbmbpSmoothstep(0.008, 0.032, stripEdge)) * (1.0 - grooveMask)

	// Height profile: flat planed bamboo plank with gentle bevel, deep V-groove, and subtle nodal relief.
	h := 0.74 + plankTone*0.08 + stripTone*0.04
	h += (grain.fiber - 0.5) * 0.028
	h += grain.nodeRidge * 0.032
	h -= glueLine * 0.035
	h -= bevelMask * 0.11
	h -= grooveMask * 0.42

	// Micro-normals: bevel slope + fine fiber/node relief.
	microNX := 0.0
	microNY := (grain.fiber - 0.5) * 0.06
	if buttDist < 0.085 {
		sign := 1.0
		if lu > 0.5 {
			sign = -1.0
		}
		microNX += sign * bevelMask * 0.22
	}
	if longDist < 0.085 {
		sign := 1.0
		if lv > 0.5 {
			sign = -1.0
		}
		microNY += sign * bevelMask * 0.22
	}

	// Surface wear: dull foot-traffic scuff patches, micro-scratches, and darkened bevel grime.
	wearField := tbmbpPeriodicFBM(u, v, cols*2, 4, seed^0xaa99)
	scuffField := tbmbpPeriodicFBM(u*2.0, v*4.0, cols*3, 3, seed^0xccbb)
	scuffMask := tbmbpSmoothstep(0.56-opts.Wear*0.26, 0.84-opts.Wear*0.18, wearField*0.65+scuffField*0.35) * opts.Wear
	grimeMask := tbmbpClamp01((grooveMask*0.95 + bevelMask*0.45 + glueLine*0.35) * opts.Wear * (0.55 + 0.65*wearField))

	// Base bamboo color composition.
	col := tbmbpLerpRGB(baseMid, baseLight, tbmbpClamp01(0.48+0.42*grain.fiber+plankTone+stripTone))
	col = tbmbpLerpRGB(col, nodeCol, tbmbpClamp01(grain.fleck*0.42+grain.nodeBand*0.58))
	col = tbmbpScaleRGB(col, 1.0-glueLine*0.14)
	col = tbmbpLerpRGB(col, wearCol, scuffMask*0.34*(1.0-grooveMask))
	col = tbmbpLerpRGB(col, grimeCol, grimeMask*0.68)
	col = tbmbpLerpRGB(col, grooveCol, grooveMask*0.85)

	// Satin polyurethane flooring finish dulled by scuffing and dirty seams.
	rough := 0.27 + grain.roughMod + (plankTone * 0.08) + glueLine*0.10
	rough += scuffMask * 0.34
	rough += grimeMask * 0.28
	rough = tbmbpLerp(rough, 0.86, grooveMask)

	cavity := tbmbpClamp01(0.05 + glueLine*0.22 + bevelMask*0.18 + grooveMask*0.82 + grimeMask*0.18)

	return tbmbpSample{
		albedo:    col,
		height:    h,
		roughness: rough,
		cavity:    cavity,
		microNX:   microNX,
		microNY:   microNY,
	}
}

// tbmbpEvalParquet synthesizes Carbonized Smoked Parquet Bamboo Tiles:
// alternating horizontal and vertical basket-weave square parquet blocks, each made of 5 narrow
// carbonized bamboo fingers with roasted nodal bands, fine finger seams, and chamfered tile borders.
func tbmbpEvalParquet(u, v float64, opts tbmbpOptions, seed uint64) tbmbpSample {
	// Use 2*repeat blocks per axis (always even) so checkerboard orientation wraps seamlessly.
	blocks := opts.Repeat * 2

	baseLight := tbmbpRGB{0.58, 0.38, 0.20}
	baseDark := tbmbpRGB{0.39, 0.23, 0.11}
	nodeCol := tbmbpRGB{0.21, 0.11, 0.05}
	seamCol := tbmbpRGB{0.12, 0.07, 0.04}
	burnishCol := tbmbpRGB{0.66, 0.47, 0.28}
	grimeCol := tbmbpRGB{0.15, 0.11, 0.08}

	if opts.HasTint {
		baseLight = tbmbpLerpRGB(baseLight, tbmbpScaleRGB(opts.TintRGB, 1.08), 0.72)
		baseDark = tbmbpLerpRGB(baseDark, tbmbpScaleRGB(opts.TintRGB, 0.76), 0.72)
		nodeCol = tbmbpLerpRGB(nodeCol, tbmbpScaleRGB(opts.TintRGB, 0.42), 0.58)
	}

	gu := u * float64(blocks)
	gv := v * float64(blocks)
	bx := int(math.Floor(gu)) % blocks
	by := int(math.Floor(gv)) % blocks
	lu := gu - math.Floor(gu) // 0..1 within parquet block
	lv := gv - math.Floor(gv)

	horizontal := (bx+by)%2 == 0
	blockID := uint64(by*197 + bx*29)

	// Orient local coordinates so 'along' runs along the fingers and 'across' spans the 5 fingers.
	along, across := lu, lv
	sCoord, tCoord := u, v
	if !horizontal {
		along, across = lv, lu
		sCoord, tCoord = v, u
	}

	const fingersPerBlock = 5
	af := across * float64(fingersPerBlock)
	fingerIdx := int(math.Floor(af))
	if fingerIdx >= fingersPerBlock {
		fingerIdx = fingersPerBlock - 1
	}
	lf := af - math.Floor(af) // 0..1 across single finger
	fingerID := blockID*13 + uint64(fingerIdx)

	blockTone := (tbmbpHash2(uint64(bx), uint64(by), seed^0x1357) - 0.5) * 0.10
	fingerTone := (tbmbpHash1(fingerID, seed^0x2468) - 0.5) * 0.14

	// Carbonized vertical-pressed bamboo grain along the finger orientation.
	grain := tbmbpEvalBambooGrain(sCoord, tCoord, blocks*2, blocks*3, blocks*2, fingerID, seed^0x3579)

	// Parquet block perimeter chamfer and inter-finger glue-line seam.
	edgeU := math.Min(lu, 1.0-lu)
	edgeV := math.Min(lv, 1.0-lv)
	blockEdge := math.Min(edgeU, edgeV)
	blockGroove := 1.0 - tbmbpSmoothstep(0.018, 0.048, blockEdge)
	blockChamfer := 1.0 - tbmbpSmoothstep(0.048, 0.115, blockEdge)

	fingerEdge := math.Min(lf, 1.0-lf)
	fingerSeam := (1.0 - tbmbpSmoothstep(0.020, 0.075, fingerEdge)) * (1.0 - blockGroove)

	// Height profile.
	h := 0.72 + blockTone*0.07 + fingerTone*0.05
	h += (grain.fiber - 0.5) * 0.032
	h += grain.nodeRidge * 0.032
	h -= fingerSeam * 0.10
	h -= blockChamfer * 0.13
	h -= blockGroove * 0.42

	// Anisotropic micro-normals aligned to block orientation plus analytical chamfer slopes.
	grainSlope := (grain.fiber - 0.5) * 0.10
	var microNX, microNY float64
	if horizontal {
		microNX = 0.06 + grain.nodeRidge*0.06
		microNY = grainSlope
	} else {
		microNX = grainSlope
		microNY = 0.06 + grain.nodeRidge*0.06
	}
	if edgeU < 0.115 {
		sign := 1.0
		if lu > 0.5 {
			sign = -1.0
		}
		microNX += sign * blockChamfer * 0.28
	}
	if edgeV < 0.115 {
		sign := 1.0
		if lv > 0.5 {
			sign = -1.0
		}
		microNY += sign * blockChamfer * 0.28
	}

	// Wear: dull traffic patches, slight chamfer wear, and dark dust trapped in parquet seams.
	wearField := tbmbpPeriodicFBM(u, v, blocks, 4, seed^0x468a)
	microWear := tbmbpPeriodicFBM(u*2.0, v*2.0, blocks*2, 3, seed^0x579b)
	scuffMask := tbmbpSmoothstep(0.54-opts.Wear*0.26, 0.84-opts.Wear*0.18, wearField*0.6+microWear*0.4) * opts.Wear
	chamferWear := blockChamfer * (1.0 - blockGroove) * opts.Wear * (0.45 + 0.55*microWear)
	grimeMask := tbmbpClamp01((blockGroove*0.95 + fingerSeam*0.60) * opts.Wear * (0.50 + 0.70*wearField))

	// Carbonized smoked bamboo color with subtle orientation sheen contrast.
	orientBias := 0.035
	if !horizontal {
		orientBias = -0.035
	}
	col := tbmbpLerpRGB(baseDark, baseLight, tbmbpClamp01(0.48+0.44*grain.fiber+blockTone+fingerTone+orientBias))
	col = tbmbpLerpRGB(col, nodeCol, tbmbpClamp01(grain.fleck*0.46+grain.nodeBand*0.62))
	col = tbmbpLerpRGB(col, burnishCol, chamferWear*0.28)
	col = tbmbpScaleRGB(col, 1.0-fingerSeam*0.28)
	col = tbmbpLerpRGB(col, grimeCol, tbmbpClamp01(scuffMask*0.32+grimeMask*0.72))
	col = tbmbpLerpRGB(col, seamCol, blockGroove*0.86)

	// Smooth waxed/oiled parquet surface that dulls with traffic.
	rough := 0.25 + grain.roughMod + fingerSeam*0.18
	rough += scuffMask * 0.36
	rough += grimeMask * 0.26
	rough = tbmbpLerp(rough, 0.88, blockGroove)

	cavity := tbmbpClamp01(0.06 + fingerSeam*0.36 + blockChamfer*0.18 + blockGroove*0.84 + grimeMask*0.16)

	// Avoid unused variable warning for 'along' while keeping edge highlight modulation.
	_ = along

	return tbmbpSample{
		albedo:    col,
		height:    h,
		roughness: rough,
		cavity:    cavity,
		microNX:   microNX,
		microNY:   microNY,
	}
}

// tbmbpEvalWoven synthesizes Traditional Woven Split-Bamboo Reed Matting:
// alternating over-under interlaced split-bamboo strips with convex arched silica-skin profiles,
// longitudinal vascular fibers, nodal rings, deep woven interstices, and rubbed-crown wear.
func tbmbpEvalWoven(u, v float64, opts tbmbpOptions, seed uint64) tbmbpSample {
	// Always even strip count per axis for strict over-under seamless tiling.
	strips := opts.Repeat * 2

	reedLight := tbmbpRGB{0.85, 0.72, 0.48}
	reedMid := tbmbpRGB{0.70, 0.54, 0.30}
	nodeCol := tbmbpRGB{0.46, 0.31, 0.15}
	gapCol := tbmbpRGB{0.14, 0.09, 0.05}
	frayCol := tbmbpRGB{0.64, 0.56, 0.42}
	dustCol := tbmbpRGB{0.25, 0.20, 0.14}

	if opts.HasTint {
		reedLight = tbmbpLerpRGB(reedLight, tbmbpScaleRGB(opts.TintRGB, 1.15), 0.72)
		reedMid = tbmbpLerpRGB(reedMid, tbmbpScaleRGB(opts.TintRGB, 0.85), 0.72)
		nodeCol = tbmbpLerpRGB(nodeCol, tbmbpScaleRGB(opts.TintRGB, 0.48), 0.58)
	}

	gu := u * float64(strips)
	gv := v * float64(strips)
	ix := int(math.Floor(gu)) % strips
	iy := int(math.Floor(gv)) % strips
	lu := gu - math.Floor(gu) // 0..1 inside weave cell
	lv := gv - math.Floor(gv)

	// Strip half-width inside each cell (0.43 leaves a realistic narrow woven gap of ~14%).
	halfW := 0.435

	// Horizontal weft strip (runs along u, centered at lv = 0.5).
	weftDist := math.Abs(lv - 0.5)
	weftIn := weftDist < halfW
	weftArch := 0.0
	weftSlopeY := 0.0
	if weftIn {
		t := weftDist / halfW // 0 at center, 1 at edge
		weftArch = math.Sqrt(math.Max(0.0, 1.0-t*t))
		signY := 1.0
		if lv < 0.5 {
			signY = -1.0
		}
		weftSlopeY = signY * t * 0.42
	}
	// Over-under wave along u: phase alternates with (ix+iy)%2.
	// When (ix+iy)%2 == 0, weft is OVER at cell center (lu=0.5); when == 1, weft is UNDER.
	weftPhase := (gu - 0.5) * math.Pi
	if iy%2 == 1 {
		weftPhase += math.Pi
	}
	weftWave := 0.5 + 0.5*math.Cos(weftPhase)
	weftWaveSlopeX := -0.5 * math.Sin(weftPhase) * 0.28
	weftH := 0.18 + weftArch*(0.30+0.44*weftWave)

	// Vertical warp strip (runs along v, centered at lu = 0.5).
	warpDist := math.Abs(lu - 0.5)
	warpIn := warpDist < halfW
	warpArch := 0.0
	warpSlopeX := 0.0
	if warpIn {
		t := warpDist / halfW
		warpArch = math.Sqrt(math.Max(0.0, 1.0-t*t))
		signX := 1.0
		if lu < 0.5 {
			signX = -1.0
		}
		warpSlopeX = signX * t * 0.42
	}
	warpPhase := (gv - 0.5) * math.Pi
	if ix%2 == 0 {
		warpPhase += math.Pi
	}
	warpWave := 0.5 + 0.5*math.Cos(warpPhase)
	warpWaveSlopeY := -0.5 * math.Sin(warpPhase) * 0.28
	warpH := 0.18 + warpArch*(0.30+0.44*warpWave)

	// Interstice gap when outside both strips.
	if !weftIn && !warpIn {
		dust := tbmbpPeriodicFBM(u, v, strips*2, 3, seed^0x7711)
		col := tbmbpLerpRGB(gapCol, dustCol, opts.Wear*dust*0.45)
		return tbmbpSample{
			albedo:    col,
			height:    0.04 + dust*0.02,
			roughness: 0.92,
			cavity:    0.96,
			microNX:   0,
			microNY:   0,
		}
	}

	// Pick whichever strip sits physically higher at this (u, v) point.
	useWeft := weftIn && (!warpIn || weftH >= warpH)

	var (
		h, arch, wave, edgeSoft float64
		microNX, microNY        float64
		stripID                 uint64
		sCoord, tCoord          float64
		isWeft                  bool
	)

	if useWeft {
		isWeft = true
		h = weftH
		arch = weftArch
		wave = weftWave
		edgeSoft = tbmbpSmoothstep(halfW, halfW-0.055, weftDist)
		microNX = weftWaveSlopeX * edgeSoft
		microNY = weftSlopeY * edgeSoft
		stripID = uint64(iy*73 + 11)
		sCoord, tCoord = u, v
	} else {
		isWeft = false
		h = warpH
		arch = warpArch
		wave = warpWave
		edgeSoft = tbmbpSmoothstep(halfW, halfW-0.055, warpDist)
		microNX = warpSlopeX * edgeSoft
		microNY = warpWaveSlopeY * edgeSoft
		stripID = uint64(ix*97 + 503)
		sCoord, tCoord = v, u
	}

	// Strip-to-strip natural reed color variation + subtle warp/weft contrast.
	stripTone := (tbmbpHash1(stripID, seed^0x3399) - 0.5) * 0.13
	if !isWeft {
		stripTone -= 0.03
	}

	grain := tbmbpEvalBambooGrain(sCoord, tCoord, strips*2, strips*3, opts.Repeat, stripID, seed^0x55aa)

	// Add fine fiber & node micro-relief to the arched reed height.
	h = h*edgeSoft + 0.08*(1.0-edgeSoft)
	h += (grain.fiber - 0.5) * 0.022 * edgeSoft
	h += grain.nodeRidge * 0.024 * edgeSoft

	// Contact darkening where the lower strip dives beneath the crossing strip.
	underShadow := tbmbpClamp01((1.0 - wave) * 0.75)
	edgeShadow := 1.0 - edgeSoft

	// Wear: rubbed matte crowns on high weave knuckles + trapped dust in lower weave pockets.
	wearField := tbmbpPeriodicFBM(u, v, strips, 4, seed^0x88cc)
	crownMask := tbmbpSmoothstep(0.55, 0.92, wave*arch) * opts.Wear * (0.45 + 0.65*wearField)
	pocketDust := tbmbpClamp01((underShadow*0.85 + edgeShadow*0.70) * opts.Wear * (0.45 + 0.65*wearField))

	// Split-bamboo outer skin has a natural warm waxy silica luster on the arched crown.
	crownHighlight := tbmbpSmoothstep(0.45, 0.95, arch) * 0.16
	col := tbmbpLerpRGB(reedMid, reedLight, tbmbpClamp01(0.44+0.40*grain.fiber+crownHighlight+stripTone))
	col = tbmbpLerpRGB(col, nodeCol, tbmbpClamp01(grain.fleck*0.36+grain.nodeBand*0.56))
	col = tbmbpLerpRGB(col, frayCol, crownMask*0.35)
	col = tbmbpScaleRGB(col, 1.0-underShadow*0.36-edgeShadow*0.32)
	col = tbmbpLerpRGB(col, dustCol, pocketDust*0.62)

	// Glossy silica outer skin (0.30-0.42), rougher on frayed crowns and dusty weave pockets.
	rough := 0.34 + grain.roughMod - crownHighlight*0.25 + underShadow*0.22 + edgeShadow*0.24
	rough += crownMask * 0.36
	rough += pocketDust * 0.25

	cavity := tbmbpClamp01(0.08 + underShadow*0.62 + edgeShadow*0.58 + pocketDust*0.18)

	return tbmbpSample{
		albedo:    col,
		height:    h,
		roughness: rough,
		cavity:    cavity,
		microNX:   microNX,
		microNY:   microNY,
	}
}

func tbmbpPeriodicFBM(u, v float64, basePeriod, octaves int, seed uint64) float64 {
	var sum, ampSum float64
	amp := 0.5
	period := basePeriod
	for i := 0; i < octaves; i++ {
		sum += amp * tbmbpPeriodicNoise(u, v, period, seed+uint64(i)*0x9e3779b9)
		ampSum += amp
		amp *= 0.5
		period *= 2
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tbmbpPeriodicNoise(u, v float64, period int, seed uint64) float64 {
	if period < 1 {
		period = 1
	}
	pf := float64(period)
	x := tbmbpWrap01(u)
	y := tbmbpWrap01(v)
	gx := x * pf
	gy := y * pf
	x0 := int(math.Floor(gx)) % period
	y0 := int(math.Floor(gy)) % period
	x1 := (x0 + 1) % period
	y1 := (y0 + 1) % period

	fx := gx - math.Floor(gx)
	fy := gy - math.Floor(gy)
	sx := fx * fx * (3 - 2*fx)
	sy := fy * fy * (3 - 2*fy)

	n00 := tbmbpHash2(uint64(x0), uint64(y0), seed)
	n10 := tbmbpHash2(uint64(x1), uint64(y0), seed)
	n01 := tbmbpHash2(uint64(x0), uint64(y1), seed)
	n11 := tbmbpHash2(uint64(x1), uint64(y1), seed)

	nx0 := tbmbpLerp(n00, n10, sx)
	nx1 := tbmbpLerp(n01, n11, sx)
	return tbmbpLerp(nx0, nx1, sy)
}

func tbmbpHash1(a, seed uint64) float64 {
	x := a*0x9e3779b97f4a7c15 ^ seed*0xbf58476d1ce4e5b9 ^ 0x94d049bb133111eb
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) * (1.0 / float64(uint64(1)<<53))
}

func tbmbpHash2(a, b, seed uint64) float64 {
	x := a*0x9e3779b97f4a7c15 ^ b*0x517cc1b727220a95 ^ seed*0xbf58476d1ce4e5b9
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	x ^= x >> 31
	return float64(x>>11) * (1.0 / float64(uint64(1)<<53))
}

func tbmbpSeamlessEdgeDiff(img *image.NRGBA) float64 {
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
		sum += tbmbpColorDiff(cL, cR)
		count++
	}
	for x := 0; x < w; x++ {
		cT := img.NRGBAAt(x, 0)
		cB := img.NRGBAAt(x, h-1)
		sum += tbmbpColorDiff(cT, cB)
		count++
	}
	return sum / float64(count)
}

func tbmbpColorDiff(a, b color.NRGBA) float64 {
	dr := math.Abs(float64(a.R)-float64(b.R)) / 255.0
	dg := math.Abs(float64(a.G)-float64(b.G)) / 255.0
	db := math.Abs(float64(a.B)-float64(b.B)) / 255.0
	return (dr + dg + db) / 3.0
}

func tbmbpWritePNG(path string, img image.Image) error {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("create output directory %s: %w", dir, err)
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

func tbmbpWrap01(v float64) float64 {
	r := math.Mod(v, 1.0)
	if r < 0 {
		r += 1.0
	}
	return r
}

func tbmbpClamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func tbmbpLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tbmbpLerpRGB(a, b tbmbpRGB, t float64) tbmbpRGB {
	return tbmbpRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tbmbpScaleRGB(c tbmbpRGB, s float64) tbmbpRGB {
	return tbmbpRGB{r: c.r * s, g: c.g * s, b: c.b * s}
}

func tbmbpSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tbmbpClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tbmbpToByte(v float64) uint8 {
	v = tbmbpClamp01(v)
	return uint8(math.Round(v * 255.0))
}
