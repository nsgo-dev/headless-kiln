package texma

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
	tmrbsDefaultSize   = 512
	tmrbsMinSize       = 16
	tmrbsMaxSize       = 4096
	tmrbsDefaultRepeat = 4
	tmrbsMinRepeat     = 1
	tmrbsMaxRepeat     = 16
	tmrbsDefaultStyle  = "carrara"
	tmrbsDefaultTint   = "natural"
	tmrbsDefaultWear   = 0.25
	tmrbsDefaultSeed   = int64(42)
)

var (
	tmrbsStyles = []string{"carrara", "nero", "verde"}
	tmrbsTints  = []string{"natural", "ivory", "champagne", "slate", "emerald", "obsidian"}
)

var TexmarbleslabCommand = &clikit.Command{
	Name:    "texmarbleslab",
	Summary: "Synthesize seamless procedural veined architectural marble slab PBR textures across Carrara, Nero Marquina, and Verde Alpi styles",
	Define:  tmrbsDefine,
}

type tmrbsRGB struct {
	r, g, b float64
}

type tmrbsTintSpec struct {
	name   string
	custom bool
	color  tmrbsRGB
}

type tmrbsOptions struct {
	Width  int
	Height int
	Style  string
	Repeat int
	Tint   tmrbsTintSpec
	Wear   float64
	Seed   int64
}

type tmrbsOutputPaths struct {
	albedo    string
	normal    string
	roughness string
	ao        string
	height    string
}

type tmrbsResult struct {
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
	MeanAO           float64 `json:"meanAO"`
	SeamlessEdgeDiff float64 `json:"seamlessEdgeDiff"`
}

type tmrbsMaps struct {
	Albedo           *image.NRGBA
	Normal           *image.NRGBA
	Roughness        *image.NRGBA
	AO               *image.NRGBA
	Height           *image.NRGBA
	MeanLuminance    float64
	MeanRoughness    float64
	MeanAO           float64
	SeamlessEdgeDiff float64
}

type tmrbsSample struct {
	albedo    tmrbsRGB
	height    float64
	roughness float64
	cavity    float64
}

type tmrbsSlabCell struct {
	slabMask  float64
	bevel     float64
	edgeMask  float64
	jointMask float64
	slabTone  float64
	offsetU   float64
	offsetV   float64
}

func tmrbsDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		outPrefix string
		style     string
		repeat    int
		tintStr   string
		wear      float64
		seed      int64
		asJSON    bool
	)

	fs.StringVar(&outPrefix, "o", "", "output file `prefix` or directory for PBR PNG maps, the directory with the jointless styles (required)")
	fs.StringVar(&style, "style", tmrbsDefaultStyle, "marble slab `style` ("+strings.Join(tmrbsStyles, ", ")+"), or one polished surface without slab joints: jointless-carrara (white Carrara with blue-grey veins), jointless-nero (black Nero Marquina with gold veins) or jointless-verde (emerald Verde Guatemala breccia)")
	size := clikit.SizeVar(fs, tmrbsDefaultSize, tmrbsMinSize, tmrbsMaxSize)
	fs.IntVar(&repeat, "repeat", tmrbsDefaultRepeat, fmt.Sprintf("slab tile `repeats` per edge (%d..%d; vein pattern repeats, %d by default, with the jointless styles)", tmrbsMinRepeat, tmrbsMaxRepeat, tmrbvDefaultRepeat))
	fs.StringVar(&tintStr, "tint", tmrbsDefaultTint, "mineral color `tint` ("+strings.Join(tmrbsTints, ", ")+", or #RRGGBB; with the jointless styles only #RRGGBB, unset by default)")
	fs.Float64Var(&wear, "wear", tmrbsDefaultWear, fmt.Sprintf("surface acid-etching and scuff `wear` roughness intensity (0..1; %g by default with the jointless styles)", tmrbvDefaultWear))
	fs.Int64Var(&seed, "seed", tmrbsDefaultSeed, "deterministic integer `seed` for vein and slab variation")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clikit.Usagef("gen tex marbleslab takes no positional arguments, got %d", len(args))
		}
		outPrefix = strings.TrimSpace(outPrefix)
		if outPrefix == "" {
			return clikit.Usagef("gen tex marbleslab requires -o <prefix>")
		}
		if key := strings.ToLower(strings.TrimSpace(style)); tmrbsVeinStyles[key] != "" {
			set := map[string]bool{}
			fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
			return tmrbvRun(a, set, outPrefix, key, size, repeat, tintStr, wear, seed, asJSON)
		}

		style = strings.ToLower(strings.TrimSpace(style))
		if !tmrbsIsValidStyle(style) {
			return clikit.Usagef("-style must be one of %s, %s, got %q", strings.Join(tmrbsStyles, ", "), strings.Join(tmrbsVeinNames, ", "), style)
		}

		tintSpec, err := tmrbsParseTint(tintStr)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		if err := size.Check(); err != nil {
			return err
		}
		if repeat < tmrbsMinRepeat || repeat > tmrbsMaxRepeat {
			return clikit.Usagef("-repeat must be between %d and %d, got %d", tmrbsMinRepeat, tmrbsMaxRepeat, repeat)
		}
		if math.IsNaN(wear) || math.IsInf(wear, 0) || wear < 0 || wear > 1 {
			return clikit.Usagef("-wear must be between 0 and 1, got %v", wear)
		}

		opts := tmrbsOptions{
			Width:  size.W,
			Height: size.H,
			Style:  style,
			Repeat: repeat,
			Tint:   tintSpec,
			Wear:   wear,
			Seed:   seed,
		}

		maps := tmrbsSynthesize(opts)
		paths := tmrbsResolvePaths(outPrefix)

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
			if err := tmrbsWritePNG(item.path, item.img); err != nil {
				return err
			}
		}

		doc := tmrbsResult{
			Result:           clikit.Result{Version: clikit.JSONVersion, Command: "texmarbleslab"},
			OutPrefix:        outPrefix,
			Albedo:           paths.albedo,
			Normal:           paths.normal,
			Roughness:        paths.roughness,
			AO:               paths.ao,
			Height:           paths.height,
			Resolution:       [2]int{opts.Width, opts.Height},
			Style:            opts.Style,
			Repeat:           opts.Repeat,
			Tint:             opts.Tint.name,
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
				paths.albedo, opts.Width, opts.Height, opts.Style, opts.Repeat, opts.Tint.name, opts.Wear, opts.Seed,
				maps.MeanLuminance, maps.MeanRoughness, maps.MeanAO, maps.SeamlessEdgeDiff)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}

func tmrbsIsValidStyle(s string) bool {
	for _, v := range tmrbsStyles {
		if s == v {
			return true
		}
	}
	return false
}

func tmrbsParseTint(raw string) (tmrbsTintSpec, error) {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch s {
	case "", "natural":
		return tmrbsTintSpec{name: "natural"}, nil
	case "ivory":
		return tmrbsTintSpec{name: "ivory", custom: true, color: tmrbsRGB{0.94, 0.91, 0.84}}, nil
	case "champagne":
		return tmrbsTintSpec{name: "champagne", custom: true, color: tmrbsRGB{0.89, 0.82, 0.69}}, nil
	case "slate":
		return tmrbsTintSpec{name: "slate", custom: true, color: tmrbsRGB{0.56, 0.62, 0.70}}, nil
	case "emerald":
		return tmrbsTintSpec{name: "emerald", custom: true, color: tmrbsRGB{0.18, 0.42, 0.30}}, nil
	case "obsidian":
		return tmrbsTintSpec{name: "obsidian", custom: true, color: tmrbsRGB{0.14, 0.15, 0.18}}, nil
	}
	if strings.HasPrefix(s, "#") && len(s) == 7 {
		v, err := strconv.ParseUint(s[1:], 16, 32)
		if err == nil {
			return tmrbsTintSpec{
				name:   s,
				custom: true,
				color: tmrbsRGB{
					r: float64((v>>16)&0xff) / 255.0,
					g: float64((v>>8)&0xff) / 255.0,
					b: float64(v&0xff) / 255.0,
				},
			}, nil
		}
	}
	return tmrbsTintSpec{}, fmt.Errorf("-tint must be one of %s, or #RRGGBB, got %q", strings.Join(tmrbsTints, ", "), raw)
}

func tmrbsResolvePaths(outPrefix string) tmrbsOutputPaths {
	isDir := strings.HasSuffix(outPrefix, string(os.PathSeparator)) || strings.HasSuffix(outPrefix, "/")
	if !isDir {
		if info, err := os.Stat(outPrefix); err == nil && info.IsDir() {
			isDir = true
		}
	}
	if isDir {
		return tmrbsOutputPaths{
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
	return tmrbsOutputPaths{
		albedo:    stem + "_albedo.png",
		normal:    stem + "_normal.png",
		roughness: stem + "_roughness.png",
		ao:        stem + "_ao.png",
		height:    stem + "_height.png",
	}
}

func tmrbsWritePNG(path string, img *image.NRGBA) error {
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
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return fmt.Errorf("encode %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	return nil
}

func tmrbsSynthesize(opts tmrbsOptions) tmrbsMaps {
	w, h := opts.Width, opts.Height
	total := w * h
	rect := image.Rect(0, 0, w, h)

	albedoImg := image.NewNRGBA(rect)
	normalImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)

	heights := make([]float64, total)
	cavities := make([]float64, total)
	albedoLuma := make([]float64, total)

	seed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invW := 1.0 / float64(w)
	invH := 1.0 / float64(h)

	var sumLuma, sumRough float64

	for y := 0; y < h; y++ {
		v := (float64(y) + 0.5) * invH
		for x := 0; x < w; x++ {
			u := (float64(x) + 0.5) * invW
			s := tmrbsEvalSurface(u, v, opts, seed)

			idx := y*w + x
			heights[idx] = s.height
			cavities[idx] = s.cavity

			rC := tmrbsClamp01(s.albedo.r)
			gC := tmrbsClamp01(s.albedo.g)
			bC := tmrbsClamp01(s.albedo.b)
			albedoImg.SetNRGBA(x, y, color.NRGBA{
				R: tmrbsToByte(rC),
				G: tmrbsToByte(gC),
				B: tmrbsToByte(bC),
				A: 255,
			})

			h8 := tmrbsToByte(s.height)
			heightImg.SetNRGBA(x, y, color.NRGBA{R: h8, G: h8, B: h8, A: 255})

			ro := tmrbsClamp01(s.roughness)
			ro8 := tmrbsToByte(ro)
			roughImg.SetNRGBA(x, y, color.NRGBA{R: ro8, G: ro8, B: ro8, A: 255})

			luma := 0.2126*rC + 0.7152*gC + 0.0722*bC
			albedoLuma[idx] = luma
			sumLuma += luma
			sumRough += ro
		}
	}

	normalStrength := 2.4
	aoStrength := 1.15
	switch opts.Style {
	case "nero":
		normalStrength = 2.6
		aoStrength = 1.20
	case "verde":
		normalStrength = 3.4
		aoStrength = 1.45
	}

	// Each axis spans one tile, so the slope along it scales with that side.
	gradScaleX := max(normalStrength*(float64(w)/256.0), 0.9)
	gradScaleY := max(normalStrength*(float64(h)/256.0), 0.9)

	// The occlusion radii are isotropic in pixels, so they follow the shorter side.
	aoR1 := tmrbsMaxInt(1, min(w, h)/64)
	aoR2 := tmrbsMaxInt(2, min(w, h)/24)
	var sumAO float64

	for y := 0; y < h; y++ {
		ym := (y - 1 + h) % h
		yp := (y + 1) % h
		for x := 0; x < w; x++ {
			xm := (x - 1 + w) % w
			xp := (x + 1) % w
			idx := y*w + x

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

			// OpenGL tangent-space convention: +X right, +Y up, +Z out.
			nx := -dx
			ny := dy
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			normalImg.SetNRGBA(x, y, color.NRGBA{
				R: tmrbsToByte(nx*0.5 + 0.5),
				G: tmrbsToByte(ny*0.5 + 0.5),
				B: tmrbsToByte(nz*0.5 + 0.5),
				A: 255,
			})

			occ := tmrbsSampleAO(heights, w, h, x, y, hC, aoR1)*0.6 +
				tmrbsSampleAO(heights, w, h, x, y, hC, aoR2)*0.4
			aoVal := tmrbsClamp01(1.0 - occ*aoStrength - cavities[idx]*0.52)
			ao8 := tmrbsToByte(aoVal)
			aoImg.SetNRGBA(x, y, color.NRGBA{R: ao8, G: ao8, B: ao8, A: 255})
			sumAO += aoVal
		}
	}

	var edgeDiff float64
	for y := 0; y < h; y++ {
		edgeDiff += math.Abs(albedoLuma[y*w] - albedoLuma[y*w+(w-1)])
	}
	for x := 0; x < w; x++ {
		edgeDiff += math.Abs(albedoLuma[x] - albedoLuma[(h-1)*w+x])
	}
	edgeDiff /= float64(w + h)

	invTotal := 1.0 / float64(total)
	return tmrbsMaps{
		Albedo:           albedoImg,
		Normal:           normalImg,
		Roughness:        roughImg,
		AO:               aoImg,
		Height:           heightImg,
		MeanLuminance:    sumLuma * invTotal,
		MeanRoughness:    sumRough * invTotal,
		MeanAO:           sumAO * invTotal,
		SeamlessEdgeDiff: edgeDiff,
	}
}

func tmrbsSampleAO(heights []float64, w, h, x, y int, centerH float64, r int) float64 {
	var acc float64
	offsets := [8][2]int{
		{-r, 0}, {r, 0}, {0, -r}, {0, r},
		{-r, -r}, {r, -r}, {-r, r}, {r, r},
	}
	for _, off := range offsets {
		sx := ((x+off[0])%w + w) % w
		sy := ((y+off[1])%h + h) % h
		diff := heights[sy*w+sx] - centerH
		if diff > 0 {
			acc += diff
		}
	}
	return acc / 8.0
}

func tmrbsEvalSurface(u, v float64, opts tmrbsOptions, seed uint64) tmrbsSample {
	switch opts.Style {
	case "nero":
		return tmrbsEvalNero(u, v, opts, seed)
	case "verde":
		return tmrbsEvalVerde(u, v, opts, seed)
	default:
		return tmrbsEvalCarrara(u, v, opts, seed)
	}
}

// tmrbsEvalSlabGrid evaluates a strictly periodic architectural slab/tile grid
// with beveled edges, recessed grout joints, and per-slab deterministic variation.
func tmrbsEvalSlabGrid(u, v float64, cols, rows int, jointHalfW, bevelW float64, runningBond bool, seed uint64) tmrbsSlabCell {
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	gy := v * float64(rows)
	iyRaw := int(math.Floor(gy))
	iy := ((iyRaw % rows) + rows) % rows
	fy := gy - float64(iyRaw)

	gx := u * float64(cols)
	if runningBond && (iy%2 == 1) {
		gx += 0.5
	}
	ixRaw := int(math.Floor(gx))
	ix := ((ixRaw % cols) + cols) % cols
	fx := gx - float64(ixRaw)

	dX := math.Min(fx, 1.0-fx)
	dY := math.Min(fy, 1.0-fy)
	dEdge := math.Min(dX, dY)

	slabMask := tmrbsSmoothstep(jointHalfW*0.75, jointHalfW*1.35, dEdge)
	bevel := tmrbsSmoothstep(jointHalfW, jointHalfW+bevelW, dEdge)
	edgeMask := tmrbsClamp01(slabMask * (1.0 - bevel))
	jointMask := 1.0 - slabMask

	slabTone := tmrbsHash2(uint64(ix+11), uint64(iy+29), seed^0x4a1f)
	offU := (tmrbsHash2(uint64(ix+43), uint64(iy+71), seed^0x7b23) - 0.5) * 0.45
	offV := (tmrbsHash2(uint64(ix+97), uint64(iy+13), seed^0x9c41) - 0.5) * 0.45

	return tmrbsSlabCell{
		slabMask:  slabMask,
		bevel:     bevel,
		edgeMask:  edgeMask,
		jointMask: jointMask,
		slabTone:  slabTone,
		offsetU:   offU,
		offsetV:   offV,
	}
}

// tmrbsEvalWear computes periodic acid-etching dull blotches and directional
// foot-traffic scuff micro-scratches controlled by opts.Wear (0..1).
func tmrbsEvalWear(u, v float64, repeat int, wear float64, seed uint64) (etch, scuff float64) {
	if wear <= 1e-4 {
		return 0, 0
	}
	pEtch := tmrbsMaxInt(2, repeat*2)
	etchNoise := tmrbsFBM(u, v, pEtch, pEtch, 4, seed+911)
	etchFine := tmrbsFBM(u, v, pEtch*3, pEtch*3, 3, seed+947)
	etchField := etchNoise*0.68 + etchFine*0.32
	etchThresh := tmrbsLerp(0.88, 0.30, wear)
	etch = tmrbsSmoothstep(etchThresh-0.14, etchThresh+0.14, etchField) * tmrbsClamp01(0.35+0.65*wear)

	// Anisotropic periodic micro-scratches along two diagonal-like grid axes.
	pScuffA := tmrbsMaxInt(4, repeat*4)
	pScuffB := tmrbsMaxInt(12, repeat*12)
	s1 := tmrbsRidgedFBM(u, v, pScuffA, pScuffB, 3, seed+977)
	s2 := tmrbsRidgedFBM(u, v, pScuffB, pScuffA, 3, seed+991)
	scratchRaw := math.Max(math.Pow(s1, 6.0), math.Pow(s2, 6.0))
	scuff = tmrbsClamp01(scratchRaw * wear * 1.45)
	return etch, scuff
}

// tmrbsEvalCarrara models Polished White Carrara Marble with sweeping
// domain-warped blue-grey mineral veins, soft secondary clouding, and fine
// architectural slab joints.
func tmrbsEvalCarrara(u, v float64, opts tmrbsOptions, seed uint64) tmrbsSample {
	cell := tmrbsEvalSlabGrid(u, v, opts.Repeat, opts.Repeat, 0.014, 0.030, false, seed+101)

	// Per-slab periodic vein coordinates so cut slabs show natural quarry bookmatch shifts.
	su := u + cell.offsetU
	sv := v + cell.offsetV

	fBase := tmrbsMaxInt(2, opts.Repeat)
	wu, wv := tmrbsWarpUV(su, sv, fBase, 0.14, 4, seed+131)
	wu2, wv2 := tmrbsWarpUV(wu, wv, fBase*2, 0.055, 3, seed+173)

	// Periodic diagonal marble vein wave (integer frequencies ensure strict periodicity).
	phase := 2.0 * math.Pi * (float64(fBase)*wu2 + float64(fBase)*wv2)
	warpDistort := (tmrbsFBM(wu, wv, fBase*2, fBase*2, 4, seed+211) - 0.5) * 4.2
	wave := math.Abs(math.Sin(phase + warpDistort))

	// Primary blue-grey mineral veins with soft misty halo + crisp inner core.
	veinHalo := math.Pow(1.0-tmrbsSmoothstep(0.0, 0.42, wave), 1.8)
	veinCore := math.Pow(1.0-tmrbsSmoothstep(0.0, 0.14, wave), 2.4)

	// Secondary fine branching capillary veins via periodic ridged multifractal.
	ridge := tmrbsRidgedFBM(wu2, wv2, fBase*2, fBase*2, 4, seed+257)
	veinFine := math.Pow(tmrbsSmoothstep(0.58, 0.96, ridge), 2.2)

	cloud := tmrbsFBM(su, sv, fBase*2, fBase*2, 4, seed+307)
	calcite := tmrbsFBM(u, v, opts.Repeat*8, opts.Repeat*8, 3, seed+353)

	baseWhite := tmrbsRGB{0.925, 0.930, 0.935}
	warmCloud := tmrbsRGB{0.835, 0.848, 0.865}
	veinBlueGrey := tmrbsRGB{0.44, 0.50, 0.57}
	veinDeepBlue := tmrbsRGB{0.27, 0.32, 0.39}
	groutCol := tmrbsRGB{0.62, 0.64, 0.66}

	stone := tmrbsMixRGB(warmCloud, baseWhite, tmrbsClamp01(0.35+cloud*0.50+(cell.slabTone-0.5)*0.14))
	stone = tmrbsMixRGB(stone, veinBlueGrey, tmrbsClamp01(veinHalo*0.46+veinFine*0.34))
	stone = tmrbsMixRGB(stone, veinDeepBlue, tmrbsClamp01(veinCore*0.68))

	if opts.Tint.custom {
		stone = tmrbsApplyTint(stone, opts.Tint.color, 0.34)
	}

	etch, scuff := tmrbsEvalWear(u, v, opts.Repeat, opts.Wear, seed+401)
	chalk := tmrbsRGB{0.87, 0.88, 0.89}
	stone = tmrbsMixRGB(stone, chalk, tmrbsClamp01(etch*0.24+scuff*0.16+cell.edgeMask*opts.Wear*0.22))

	col := tmrbsMixRGB(groutCol, stone, cell.slabMask)

	// Polished slab height: flat crown with micro-bevel, subtle vein micro-relief, recessed grout.
	slabH := 0.80 + cell.bevel*0.14 - veinCore*0.025 - veinFine*0.015 - scuff*0.03 + (calcite-0.5)*0.018
	groutH := 0.22 + (calcite-0.5)*0.03
	height := tmrbsClamp01(tmrbsLerp(groutH, slabH, cell.slabMask))

	// High-gloss polished Carrara roughness (~0.11 base), dulled by veins, acid etching, and scuffs.
	stoneRough := 0.11 + veinHalo*0.05 + veinCore*0.08 + veinFine*0.06 +
		etch*0.34 + scuff*0.26 + cell.edgeMask*(0.06+0.14*opts.Wear) + (calcite-0.5)*0.03
	rough := tmrbsClamp01(tmrbsLerp(0.78, stoneRough, cell.slabMask))

	cavity := tmrbsClamp01(cell.jointMask*0.88 + veinCore*0.08 + scuff*0.12)
	return tmrbsSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tmrbsEvalNero models Luxury Black Nero Marquina Marble with dramatic golden
// kintsugi veins, fine ivory-gold calcite hairlines, and mirror-polished slabs.
func tmrbsEvalNero(u, v float64, opts tmrbsOptions, seed uint64) tmrbsSample {
	cell := tmrbsEvalSlabGrid(u, v, opts.Repeat, opts.Repeat, 0.013, 0.028, false, seed+503)

	su := u + cell.offsetU
	sv := v + cell.offsetV

	fBase := tmrbsMaxInt(2, opts.Repeat)
	wu, wv := tmrbsWarpUV(su, sv, fBase, 0.16, 4, seed+541)
	wu2, wv2 := tmrbsWarpUV(wu, wv, fBase*2, 0.06, 3, seed+577)

	// Sharp lightning-like kintsugi gold veins via periodic ridged multifractal + diagonal wave.
	ridgeMain := tmrbsRidgedFBM(wu, wv, fBase, fBase, 5, seed+613)
	goldCore := math.Pow(tmrbsSmoothstep(0.72, 0.98, ridgeMain), 2.6)
	goldShoulder := math.Pow(tmrbsSmoothstep(0.58, 0.88, ridgeMain), 2.0)

	// Secondary diagonal gold-calcite fracture lines.
	diagPhase := 2.0 * math.Pi * (float64(fBase)*wu2 - float64(fBase)*wv2)
	diagWarp := (tmrbsFBM(wu, wv, fBase*2, fBase*2, 4, seed+653) - 0.5) * 3.8
	diagWave := math.Abs(math.Sin(diagPhase + diagWarp))
	goldBranch := math.Pow(1.0-tmrbsSmoothstep(0.0, 0.09, diagWave), 2.8)

	// Fine white-gold calcite hairlines typical of authentic Nero Marquina.
	ridgeHair := tmrbsRidgedFBM(wu2, wv2, fBase*3, fBase*3, 4, seed+691)
	hairline := math.Pow(tmrbsSmoothstep(0.80, 0.99, ridgeHair), 3.0)

	darkCloud := tmrbsFBM(su, sv, fBase*2, fBase*2, 4, seed+733)
	microGrain := tmrbsFBM(u, v, opts.Repeat*8, opts.Repeat*8, 3, seed+769)

	obsidian := tmrbsRGB{0.045, 0.048, 0.055}
	charcoal := tmrbsRGB{0.105, 0.112, 0.125}
	amberGold := tmrbsRGB{0.62, 0.43, 0.14}
	brightGold := tmrbsRGB{0.93, 0.77, 0.34}
	calciteWhite := tmrbsRGB{0.82, 0.79, 0.72}
	groutCol := tmrbsRGB{0.03, 0.032, 0.036}

	goldMask := tmrbsClamp01(math.Max(goldCore, goldBranch*0.90))
	stone := tmrbsMixRGB(obsidian, charcoal, tmrbsClamp01(0.22+darkCloud*0.52+(cell.slabTone-0.5)*0.18))
	stone = tmrbsMixRGB(stone, calciteWhite, tmrbsClamp01(hairline*0.48))
	stone = tmrbsMixRGB(stone, amberGold, tmrbsClamp01(goldShoulder*0.62))
	stone = tmrbsMixRGB(stone, brightGold, tmrbsClamp01(goldMask*0.95))

	if opts.Tint.custom {
		stone = tmrbsApplyTint(stone, opts.Tint.color, 0.28)
	}

	etch, scuff := tmrbsEvalWear(u, v, opts.Repeat, opts.Wear, seed+809)
	dustCol := tmrbsRGB{0.26, 0.27, 0.29}
	stone = tmrbsMixRGB(stone, dustCol, tmrbsClamp01(etch*0.22+scuff*0.25+cell.edgeMask*opts.Wear*0.24))

	col := tmrbsMixRGB(groutCol, stone, cell.slabMask)

	// Kintsugi gold inlay sits slightly proud/textured inside tiny micro-fissures.
	slabH := 0.80 + cell.bevel*0.14 + goldMask*0.035 - hairline*0.02 - scuff*0.032 + (microGrain-0.5)*0.015
	groutH := 0.20 + (microGrain-0.5)*0.025
	height := tmrbsClamp01(tmrbsLerp(groutH, slabH, cell.slabMask))

	// Glossy black stone (~0.13 base) with mirror-smooth gold kintsugi veins (~0.09).
	stoneRough := 0.13 + (1.0-darkCloud)*0.04 - goldMask*0.05 + hairline*0.08 +
		etch*0.36 + scuff*0.28 + cell.edgeMask*(0.07+0.15*opts.Wear) + (microGrain-0.5)*0.03
	rough := tmrbsClamp01(tmrbsLerp(0.82, stoneRough, cell.slabMask))

	cavity := tmrbsClamp01(cell.jointMask*0.90 + hairline*0.12 + scuff*0.12)
	return tmrbsSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

// tmrbsEvalVerde models Deep Forest Verde Alpi Antique Marble Tiles with
// brecciated serpentine fragments, white-jade calcite veins, running-bond tile
// geometry, and weathered mortar joints.
func tmrbsEvalVerde(u, v float64, opts tmrbsOptions, seed uint64) tmrbsSample {
	cell := tmrbsEvalSlabGrid(u, v, opts.Repeat, opts.Repeat, 0.032, 0.042, true, seed+1009)

	su := u + cell.offsetU
	sv := v + cell.offsetV

	fBase := tmrbsMaxInt(2, opts.Repeat)
	wu, wv := tmrbsWarpUV(su, sv, fBase*2, 0.085, 3, seed+1051)

	// Brecciated serpentine mineral fragments via periodic Voronoi cells.
	f1A, f2A, clastRand := tmrbsVoronoi(wu, wv, fBase*2, fBase*2, 0.85, seed+1091)
	brecciaCrack := 1.0 - tmrbsSmoothstep(0.0, 0.18, f2A-f1A)

	// Secondary finer breccia webbing + domain-warped calcite veins.
	f1B, f2B, _ := tmrbsVoronoi(wu, wv, fBase*3, fBase*3, 0.80, seed+1129)
	fineWeb := 1.0 - tmrbsSmoothstep(0.0, 0.16, f2B-f1B)

	ridge := tmrbsRidgedFBM(wu, wv, fBase*2, fBase*2, 4, seed+1171)
	serpentineVein := math.Pow(tmrbsSmoothstep(0.68, 0.96, ridge), 2.2)

	cloud := tmrbsFBM(su, sv, fBase*2, fBase*2, 4, seed+1213)
	grain := tmrbsFBM(u, v, opts.Repeat*8, opts.Repeat*8, 3, seed+1259)

	deepPine := tmrbsRGB{0.038, 0.115, 0.075}
	forestGreen := tmrbsRGB{0.085, 0.235, 0.155}
	mossJade := tmrbsRGB{0.19, 0.40, 0.28}
	calciteJade := tmrbsRGB{0.76, 0.85, 0.78}
	groutCol := tmrbsRGB{0.11, 0.13, 0.115}

	stone := tmrbsMixRGB(deepPine, forestGreen, tmrbsClamp01(0.28+clastRand*0.48+cloud*0.24+(cell.slabTone-0.5)*0.16))
	stone = tmrbsMixRGB(stone, mossJade, tmrbsClamp01(brecciaCrack*0.55+fineWeb*0.32))
	calciteMask := tmrbsClamp01(math.Max(brecciaCrack*brecciaCrack*0.82, serpentineVein*0.88))
	stone = tmrbsMixRGB(stone, calciteJade, calciteMask*0.76)

	if opts.Tint.custom {
		stone = tmrbsApplyTint(stone, opts.Tint.color, 0.34)
	}

	etch, scuff := tmrbsEvalWear(u, v, opts.Repeat, opts.Wear, seed+1301)
	antiqueDust := tmrbsRGB{0.34, 0.39, 0.35}
	stone = tmrbsMixRGB(stone, antiqueDust, tmrbsClamp01(etch*0.26+scuff*0.18+cell.edgeMask*(0.10+0.26*opts.Wear)))

	col := tmrbsMixRGB(groutCol, stone, cell.slabMask)

	// Antique honed tiles have deeper beveled edges, subtle breccia micro-fissures, and recessed mortar.
	slabH := 0.74 + cell.bevel*0.18 - brecciaCrack*0.045 - fineWeb*0.02 - scuff*0.035 + (clastRand-0.5)*0.03 + (grain-0.5)*0.025
	groutH := 0.16 + (grain-0.5)*0.04
	height := tmrbsClamp01(tmrbsLerp(groutH, slabH, cell.slabMask))

	// Antique honed Verde Alpi has satin sheen (~0.21 base), rougher in breccia seams and wear patches.
	stoneRough := 0.21 + brecciaCrack*0.14 + fineWeb*0.08 +
		etch*0.32 + scuff*0.24 + cell.edgeMask*(0.08+0.16*opts.Wear) + (grain-0.5)*0.04
	rough := tmrbsClamp01(tmrbsLerp(0.86, stoneRough, cell.slabMask))

	cavity := tmrbsClamp01(cell.jointMask*0.92 + brecciaCrack*0.22 + cell.edgeMask*0.12 + scuff*0.10)
	return tmrbsSample{
		albedo:    col,
		height:    height,
		roughness: rough,
		cavity:    cavity,
	}
}

func tmrbsApplyTint(base, tint tmrbsRGB, strength float64) tmrbsRGB {
	mul := tmrbsRGB{
		r: base.r * (0.45 + 0.85*tint.r),
		g: base.g * (0.45 + 0.85*tint.g),
		b: base.b * (0.45 + 0.85*tint.b),
	}
	blended := tmrbsMixRGB(mul, tint, 0.35)
	return tmrbsMixRGB(base, blended, strength)
}

func tmrbsWarpUV(u, v float64, freq int, amp float64, octaves int, seed uint64) (float64, float64) {
	dx := (tmrbsFBM(u, v, freq, freq, octaves, seed^0x1357) - 0.5) * 2.0 * amp
	dy := (tmrbsFBM(u, v, freq, freq, octaves, seed^0x2468) - 0.5) * 2.0 * amp
	return u + dx, v + dy
}

func tmrbsVoronoi(u, v float64, px, py int, jitter float64, seed uint64) (f1, f2, cellRand float64) {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	gx := u * float64(px)
	gy := v * float64(py)
	ix := int(math.Floor(gx))
	iy := int(math.Floor(gy))
	fx := gx - float64(ix)
	fy := gy - float64(iy)

	f1 = 1e9
	f2 = 1e9

	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			cx := ((ix+dx)%px + px) % px
			cy := ((iy+dy)%py + py) % py
			jx := 0.5 + (tmrbsHash2(uint64(cx), uint64(cy), seed^0x1111)-0.5)*jitter
			jy := 0.5 + (tmrbsHash2(uint64(cx), uint64(cy), seed^0x2222)-0.5)*jitter
			rx := float64(dx) + jx - fx
			ry := float64(dy) + jy - fy
			d := math.Hypot(rx, ry)
			if d < f1 {
				f2 = f1
				f1 = d
				cellRand = tmrbsHash2(uint64(cx), uint64(cy), seed^0x3333)
			} else if d < f2 {
				f2 = d
			}
		}
	}
	return f1, f2, cellRand
}

func tmrbsRidgedFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		n := tmrbsPeriodicNoise(u, v, px, py, seed+uint64(i)*0x7f4a7c15)
		r := 1.0 - math.Abs(2.0*n-1.0)
		sum += amp * r * r
		ampSum += amp
		px *= 2
		py *= 2
		amp *= 0.5
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tmrbsFBM(u, v float64, px, py, octaves int, seed uint64) float64 {
	if px < 1 {
		px = 1
	}
	if py < 1 {
		py = 1
	}
	var sum, ampSum float64
	amp := 0.5
	for i := 0; i < octaves; i++ {
		sum += amp * tmrbsPeriodicNoise(u, v, px, py, seed+uint64(i)*0x9e3779b9)
		ampSum += amp
		px *= 2
		py *= 2
		amp *= 0.5
	}
	if ampSum == 0 {
		return 0.5
	}
	return sum / ampSum
}

func tmrbsPeriodicNoise(u, v float64, px, py int, seed uint64) float64 {
	x := u * float64(px)
	y := v * float64(py)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	x0 := ((ix % px) + px) % px
	y0 := ((iy % py) + py) % py
	x1 := (x0 + 1) % px
	y1 := (y0 + 1) % py

	fx := x - float64(ix)
	fy := y - float64(iy)
	sx := fx * fx * fx * (fx*(fx*6-15) + 10)
	sy := fy * fy * fy * (fy*(fy*6-15) + 10)

	n00 := tmrbsHash2(uint64(x0), uint64(y0), seed)
	n10 := tmrbsHash2(uint64(x1), uint64(y0), seed)
	n01 := tmrbsHash2(uint64(x0), uint64(y1), seed)
	n11 := tmrbsHash2(uint64(x1), uint64(y1), seed)

	nx0 := tmrbsLerp(n00, n10, sx)
	nx1 := tmrbsLerp(n01, n11, sx)
	return tmrbsLerp(nx0, nx1, sy)
}

func tmrbsHash2(x, y, seed uint64) float64 {
	h := x*0x9e3779b185ebca87 ^ y*0xc2b2ae3d27d4eb4f ^ seed*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return float64(h>>11) * (1.0 / (1 << 53))
}

func tmrbsMixRGB(a, b tmrbsRGB, t float64) tmrbsRGB {
	t = tmrbsClamp01(t)
	return tmrbsRGB{
		r: a.r + (b.r-a.r)*t,
		g: a.g + (b.g-a.g)*t,
		b: a.b + (b.b-a.b)*t,
	}
}

func tmrbsLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func tmrbsClamp01(x float64) float64 {
	if x < 0 {
		return 0
	}
	if x > 1 {
		return 1
	}
	return x
}

func tmrbsSmoothstep(edge0, edge1, x float64) float64 {
	if edge0 == edge1 {
		if x < edge0 {
			return 0
		}
		return 1
	}
	t := tmrbsClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3 - 2*t)
}

func tmrbsToByte(v float64) uint8 {
	v = tmrbsClamp01(v)
	return uint8(math.Round(v * 255.0))
}

func tmrbsMaxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
