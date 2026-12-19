package mediatrimsheet

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// TrimTexTheme names a built-in AAA procedural PBR trim-sheet theme.
type TrimTexTheme string

const (
	TrimTexThemeSciFiPanel      TrimTexTheme = "scifi-panel"
	TrimTexThemeMedievalStone   TrimTexTheme = "medieval-stone"
	TrimTexThemeIndustrialMetal TrimTexTheme = "industrial-metal"
	TrimTexThemeOrnateWood      TrimTexTheme = "ornate-wood"
	TrimTexThemeCyberTrim       TrimTexTheme = "cyber-trim"
)

const (
	DefaultTrimTexTheme = TrimTexThemeSciFiPanel
	DefaultTrimTexSize  = 512
	MinTrimTexSize      = 64
	MaxTrimTexSize      = 2048
	DefaultTrimTexWear  = 0.3
	DefaultTrimTexSeed  = int64(1)
)

// TrimTexThemes returns all 5 supported procedural PBR trim-sheet theme names in stable order.
func TrimTexThemes() []string {
	return []string{
		string(TrimTexThemeSciFiPanel),
		string(TrimTexThemeMedievalStone),
		string(TrimTexThemeIndustrialMetal),
		string(TrimTexThemeOrnateWood),
		string(TrimTexThemeCyberTrim),
	}
}

// ParseTrimTexTheme validates and normalizes a procedural trim-sheet theme name.
func ParseTrimTexTheme(raw string) (TrimTexTheme, error) {
	t := TrimTexTheme(strings.ToLower(strings.TrimSpace(raw)))
	switch t {
	case TrimTexThemeSciFiPanel,
		TrimTexThemeMedievalStone,
		TrimTexThemeIndustrialMetal,
		TrimTexThemeOrnateWood,
		TrimTexThemeCyberTrim:
		return t, nil
	default:
		return "", fmt.Errorf("unknown trimtex theme %q (want %s)", raw, strings.Join(TrimTexThemes(), ", "))
	}
}

// TrimTexOptions configures GenerateTrimTex.
type TrimTexOptions struct {
	Theme   TrimTexTheme // theme preset (empty defaults to DefaultTrimTexTheme)
	Size    int          // square output resolution in pixels (0 defaults to DefaultTrimTexSize, clamped 64..2048)
	Wear    float64      // edge wear, grime, and roughness variation in [0, 1]
	WearSet bool         // when false and Wear == 0, DefaultTrimTexWear is used
	DirectX bool         // flip normal map green channel for DirectX/Unreal (-Y up)
	Seed    int64        // deterministic integer seed
}

// TrimTexBand documents one horizontal UV band in trimsheet.json.
type TrimTexBand struct {
	Name     string  `json:"name"`
	VMin     float64 `json:"vMin"`
	VMax     float64 `json:"vMax"`
	HeightPx int     `json:"heightPx"`
	Material string  `json:"material"`
}

// TrimTexManifest is written to trimsheet.json alongside the generated PBR maps.
type TrimTexManifest struct {
	Theme     TrimTexTheme  `json:"theme"`
	Size      int           `json:"size"`
	Wear      float64       `json:"wear"`
	DirectX   bool          `json:"directx"`
	Seed      int64         `json:"seed"`
	Albedo    string        `json:"albedo"`
	Normal    string        `json:"normal"`
	Roughness string        `json:"roughness"`
	Metallic  string        `json:"metallic"`
	AO        string        `json:"ao"`
	Height    string        `json:"height"`
	ORM       string        `json:"orm"`
	Emissive  string        `json:"emissive,omitempty"`
	Bands     []TrimTexBand `json:"bands"`
}

// TrimTexResult holds the synthesized horizontally-seamless PBR texture maps and band layout.
type TrimTexResult struct {
	Theme     TrimTexTheme
	Size      int
	Wear      float64
	DirectX   bool
	Seed      int64
	Albedo    *image.NRGBA
	Normal    *image.NRGBA
	Roughness *image.NRGBA
	Metallic  *image.NRGBA
	AO        *image.NRGBA
	Height    *image.NRGBA
	ORM       *image.NRGBA
	Emissive  *image.NRGBA // non-nil for themes with emissive strips (scifi-panel, cyber-trim)
	Bands     []TrimTexBand
}

type trmtxBandSpec struct {
	name     string
	weight   float64
	material string
	eval     func(u, v float64, seed uint64) trmtxSample
}

type trmtxSample struct {
	height   float64
	albedo   [3]float64
	rough    float64
	metal    float64
	ao       float64
	emissive [3]float64
	wearTint [3]float64 // exposed edge color under wear
	wearMet  float64    // exposed edge metallic under wear
}

// GenerateTrimTex synthesizes a complete, horizontally-seamless multi-band PBR trim-sheet
// texture set deterministically from opts using only the Go standard library.
func GenerateTrimTex(opts TrimTexOptions) (*TrimTexResult, error) {
	theme := opts.Theme
	if strings.TrimSpace(string(theme)) == "" {
		theme = DefaultTrimTexTheme
	}
	var err error
	theme, err = ParseTrimTexTheme(string(theme))
	if err != nil {
		return nil, fmt.Errorf("media: %w", err)
	}

	sz := opts.Size
	if sz == 0 {
		sz = DefaultTrimTexSize
	}
	if sz < MinTrimTexSize {
		sz = MinTrimTexSize
	}
	if sz > MaxTrimTexSize {
		sz = MaxTrimTexSize
	}

	wear := opts.Wear
	if !opts.WearSet && wear == 0 {
		wear = DefaultTrimTexWear
	}
	if math.IsNaN(wear) || math.IsInf(wear, 0) {
		return nil, fmt.Errorf("media: wear must be finite, got %v", opts.Wear)
	}
	wear = trmtxClamp01(wear)

	specs, hasEmissive := trmtxThemeSpecs(theme)
	bands, yRanges := trmtxLayoutBands(specs, sz)

	n := sz * sz
	hf := make([]float64, n)
	alb := make([][3]float64, n)
	rgh := make([]float64, n)
	met := make([]float64, n)
	anaAO := make([]float64, n)
	wearTint := make([][3]float64, n)
	wearMet := make([]float64, n)
	var emi [][3]float64
	if hasEmissive {
		emi = make([][3]float64, n)
	}

	seedU := trmtxSeedHash(opts.Seed, theme)

	// Pass 1: evaluate analytical PBR material fields per band.
	for bi, spec := range specs {
		y0, y1 := yRanges[bi][0], yRanges[bi][1]
		bandH := y1 - y0
		bandSeed := trmtxMix64(seedU ^ uint64(bi+1)*0x9e3779b97f4a7c15)
		for y := y0; y < y1; y++ {
			v := (float64(y-y0) + 0.5) / float64(bandH)
			rowOff := y * sz
			for x := range sz {
				// Horizontally periodic u in [0, 1).
				u := float64(x) / float64(sz)
				s := spec.eval(u, v, bandSeed)
				idx := rowOff + x
				hf[idx] = trmtxClamp01(s.height)
				alb[idx] = s.albedo
				rgh[idx] = trmtxClamp01(s.rough)
				met[idx] = trmtxClamp01(s.metal)
				anaAO[idx] = trmtxClamp01(s.ao)
				wearTint[idx] = s.wearTint
				wearMet[idx] = trmtxClamp01(s.wearMet)
				if hasEmissive {
					emi[idx] = s.emissive
				}
			}
		}
	}

	// Pass 2: derive heightfield cavity AO and curvature-driven edge wear / grime.
	finalAO := trmtxComputeAO(hf, anaAO, sz)
	if wear > 0 {
		trmtxApplyWear(hf, alb, rgh, met, finalAO, wearTint, wearMet, emi, sz, wear, seedU)
	}

	// Pass 3: derive horizontally-wrapping 3x3 Scharr tangent-space normal map.
	normalStrength := trmtxNormalStrength(theme, sz)
	normalImg := trmtxHeightToNormal(hf, sz, normalStrength, opts.DirectX)

	// Pass 4: quantize all output maps.
	rect := image.Rect(0, 0, sz, sz)
	albedoImg := image.NewNRGBA(rect)
	roughImg := image.NewNRGBA(rect)
	metalImg := image.NewNRGBA(rect)
	aoImg := image.NewNRGBA(rect)
	heightImg := image.NewNRGBA(rect)
	ormImg := image.NewNRGBA(rect)
	var emissiveImg *image.NRGBA
	if hasEmissive {
		emissiveImg = image.NewNRGBA(rect)
	}

	for y := range sz {
		rowPix := y * albedoImg.Stride
		rowIdx := y * sz
		for x := range sz {
			idx := rowIdx + x
			o := rowPix + x*4

			ar := trmtxQuantU8(alb[idx][0])
			ag := trmtxQuantU8(alb[idx][1])
			ab := trmtxQuantU8(alb[idx][2])
			albedoImg.Pix[o+0] = ar
			albedoImg.Pix[o+1] = ag
			albedoImg.Pix[o+2] = ab
			albedoImg.Pix[o+3] = 255

			rv := trmtxQuantU8(rgh[idx])
			roughImg.Pix[o+0] = rv
			roughImg.Pix[o+1] = rv
			roughImg.Pix[o+2] = rv
			roughImg.Pix[o+3] = 255

			mv := trmtxQuantU8(met[idx])
			metalImg.Pix[o+0] = mv
			metalImg.Pix[o+1] = mv
			metalImg.Pix[o+2] = mv
			metalImg.Pix[o+3] = 255

			av := trmtxQuantU8(finalAO[idx])
			aoImg.Pix[o+0] = av
			aoImg.Pix[o+1] = av
			aoImg.Pix[o+2] = av
			aoImg.Pix[o+3] = 255

			hv := trmtxQuantU8(hf[idx])
			heightImg.Pix[o+0] = hv
			heightImg.Pix[o+1] = hv
			heightImg.Pix[o+2] = hv
			heightImg.Pix[o+3] = 255

			// glTF ORM packing: R=AO, G=Roughness, B=Metallic.
			ormImg.Pix[o+0] = av
			ormImg.Pix[o+1] = rv
			ormImg.Pix[o+2] = mv
			ormImg.Pix[o+3] = 255

			if hasEmissive {
				emissiveImg.Pix[o+0] = trmtxQuantU8(emi[idx][0])
				emissiveImg.Pix[o+1] = trmtxQuantU8(emi[idx][1])
				emissiveImg.Pix[o+2] = trmtxQuantU8(emi[idx][2])
				emissiveImg.Pix[o+3] = 255
			}
		}
	}

	return &TrimTexResult{
		Theme:     theme,
		Size:      sz,
		Wear:      wear,
		DirectX:   opts.DirectX,
		Seed:      opts.Seed,
		Albedo:    albedoImg,
		Normal:    normalImg,
		Roughness: roughImg,
		Metallic:  metalImg,
		AO:        aoImg,
		Height:    heightImg,
		ORM:       ormImg,
		Emissive:  emissiveImg,
		Bands:     bands,
	}, nil
}

// WriteTrimTexDir writes all generated PBR maps and trimsheet.json atomically into outDir.
func WriteTrimTexDir(outDir string, res *TrimTexResult) (*TrimTexManifest, error) {
	if res == nil {
		return nil, fmt.Errorf("media: trimtex result is nil")
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return nil, fmt.Errorf("media: create output directory %s: %w", outDir, err)
	}

	maps := []struct {
		name string
		img  *image.NRGBA
	}{
		{"albedo.png", res.Albedo},
		{"normal.png", res.Normal},
		{"roughness.png", res.Roughness},
		{"metallic.png", res.Metallic},
		{"ao.png", res.AO},
		{"height.png", res.Height},
		{"orm.png", res.ORM},
	}
	for _, m := range maps {
		if err := mediaexr.WritePNG(filepath.Join(outDir, m.name), m.img); err != nil {
			return nil, err
		}
	}

	manifest := &TrimTexManifest{
		Theme:     res.Theme,
		Size:      res.Size,
		Wear:      res.Wear,
		DirectX:   res.DirectX,
		Seed:      res.Seed,
		Albedo:    "albedo.png",
		Normal:    "normal.png",
		Roughness: "roughness.png",
		Metallic:  "metallic.png",
		AO:        "ao.png",
		Height:    "height.png",
		ORM:       "orm.png",
		Bands:     res.Bands,
	}
	if res.Emissive != nil {
		if err := mediaexr.WritePNG(filepath.Join(outDir, "emissive.png"), res.Emissive); err != nil {
			return nil, err
		}
		manifest.Emissive = "emissive.png"
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(manifest); err != nil {
		return nil, fmt.Errorf("media: encode trimsheet.json: %w", err)
	}
	if err := mediaexr.WriteFile(filepath.Join(outDir, "trimsheet.json"), buf.Bytes()); err != nil {
		return nil, err
	}
	return manifest, nil
}

func trmtxLayoutBands(specs []trmtxBandSpec, sz int) ([]TrimTexBand, [][2]int) {
	bands := make([]TrimTexBand, len(specs))
	ranges := make([][2]int, len(specs))
	totalW := 0.0
	for _, s := range specs {
		totalW += s.weight
	}
	accW := 0.0
	yPrev := 0
	for i, s := range specs {
		accW += s.weight
		yNext := int(math.Round(accW / totalW * float64(sz)))
		if i == len(specs)-1 {
			yNext = sz
		}
		if yNext <= yPrev {
			yNext = yPrev + 1
		}
		if remaining := len(specs) - 1 - i; yNext > sz-remaining {
			yNext = sz - remaining
		}
		ranges[i] = [2]int{yPrev, yNext}
		bands[i] = TrimTexBand{
			Name:     s.name,
			VMin:     float64(yPrev) / float64(sz),
			VMax:     float64(yNext) / float64(sz),
			HeightPx: yNext - yPrev,
			Material: s.material,
		}
		yPrev = yNext
	}
	return bands, ranges
}

func trmtxNormalStrength(theme TrimTexTheme, sz int) float64 {
	// Scale gradient strength gently with resolution so bevels read crisply across 64..2048.
	scale := math.Sqrt(float64(sz) / 512.0)
	base := 4.5
	switch theme {
	case TrimTexThemeMedievalStone:
		base = 5.5
	case TrimTexThemeOrnateWood:
		base = 4.0
	case TrimTexThemeCyberTrim:
		base = 4.8
	}
	return base * scale
}

// trmtxHeightToNormal computes a horizontally-wrapping 3x3 Scharr tangent-space normal map.
func trmtxHeightToNormal(hf []float64, sz int, strength float64, directX bool) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, sz, sz))
	at := func(x, y int) float64 {
		wx := x % sz
		if wx < 0 {
			wx += sz
		}
		cy := y
		if cy < 0 {
			cy = 0
		} else if cy >= sz {
			cy = sz - 1
		}
		return hf[cy*sz+wx]
	}

	for y := range sz {
		rowOff := y * out.Stride
		for x := range sz {
			tl := at(x-1, y-1)
			tc := at(x, y-1)
			tr := at(x+1, y-1)
			ml := at(x-1, y)
			mr := at(x+1, y)
			bl := at(x-1, y+1)
			bc := at(x, y+1)
			br := at(x+1, y+1)

			dx := (3*tr + 10*mr + 3*br - (3*tl + 10*ml + 3*bl)) / 32.0
			dyImg := (3*bl + 10*bc + 3*br - (3*tl + 10*tc + 3*tr)) / 32.0

			nx := -dx * strength
			ny := dyImg * strength
			if directX {
				ny = -ny
			}
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			o := rowOff + x*4
			out.Pix[o+0] = trmtxQuantU8(nx*0.5 + 0.5)
			out.Pix[o+1] = trmtxQuantU8(ny*0.5 + 0.5)
			out.Pix[o+2] = trmtxQuantU8(nz*0.5 + 0.5)
			out.Pix[o+3] = 255
		}
	}
	return out
}

// trmtxComputeAO combines analytical cavity AO with horizontally-wrapping heightfield occlusion.
func trmtxComputeAO(hf, anaAO []float64, sz int) []float64 {
	out := make([]float64, sz*sz)
	radius := max(2, sz/64)
	if radius > 8 {
		radius = 8
	}
	at := func(x, y int) float64 {
		wx := x % sz
		if wx < 0 {
			wx += sz
		}
		cy := y
		if cy < 0 {
			cy = 0
		} else if cy >= sz {
			cy = sz - 1
		}
		return hf[cy*sz+wx]
	}

	dirs := [8][2]int{
		{1, 0}, {1, 1}, {0, 1}, {-1, 1},
		{-1, 0}, {-1, -1}, {0, -1}, {1, -1},
	}

	for y := range sz {
		row := y * sz
		for x := range sz {
			h0 := hf[row+x]
			occSum := 0.0
			for _, d := range dirs {
				maxOcc := 0.0
				for s := 1; s <= radius; s++ {
					hs := at(x+d[0]*s, y+d[1]*s)
					dh := hs - h0
					if dh <= 0 {
						continue
					}
					dist := float64(s)
					if d[0] != 0 && d[1] != 0 {
						dist *= math.Sqrt2
					}
					slope := (dh * float64(radius) * 1.4) / dist
					occ := slope / math.Sqrt(1.0+slope*slope)
					att := 1.0 - 0.5*(dist/float64(radius+1))
					occ *= att
					if occ > maxOcc {
						maxOcc = occ
					}
				}
				occSum += maxOcc
			}
			heightAO := trmtxClamp01(1.0 - (occSum/8.0)*0.75)
			out[row+x] = trmtxClamp01(anaAO[row+x] * heightAO)
		}
	}
	return out
}

// trmtxApplyWear modulates albedo, roughness, metallic, and AO using heightfield curvature
// and horizontally-periodic fBM noise so edges show wear and cavities collect grime.
func trmtxApplyWear(
	hf []float64,
	alb [][3]float64,
	rgh, met, ao []float64,
	wearTint [][3]float64,
	wearMet []float64,
	emi [][3]float64,
	sz int,
	wear float64,
	seed uint64,
) {
	at := func(x, y int) float64 {
		wx := x % sz
		if wx < 0 {
			wx += sz
		}
		cy := y
		if cy < 0 {
			cy = 0
		} else if cy >= sz {
			cy = sz - 1
		}
		return hf[cy*sz+wx]
	}

	step := max(1, sz/128)
	wearSeed := trmtxMix64(seed ^ 0x517cc1b727220a95)

	for y := range sz {
		v := float64(y) / float64(sz)
		row := y * sz
		for x := range sz {
			idx := row + x
			// Skip strongly emissive pixels so light strips stay clean.
			if emi != nil && (emi[idx][0]+emi[idx][1]+emi[idx][2]) > 0.25 {
				continue
			}
			u := float64(x) / float64(sz)
			h0 := hf[idx]
			avg := 0.25 * (at(x-step, y) + at(x+step, y) + at(x, y-step) + at(x, y+step))
			curv := h0 - avg // >0 convex edge, <0 concave groove

			n1 := trmtxFBM(u, v, 8, 8, 3, wearSeed)
			n2 := trmtxFBM(u, v, 24, 24, 2, wearSeed^0xa5a5a5a5a5a5a5a5)

			// Edge wear on convex ridges.
			edgeMask := trmtxSmoothstep(0.015, 0.11, curv) * (0.45 + 0.55*n1) * wear
			edgeMask = trmtxClamp01(edgeMask * 1.4)
			if edgeMask > 0 {
				alb[idx] = trmtxLerpRGB(alb[idx], wearTint[idx], edgeMask*0.75)
				met[idx] = trmtxLerp(met[idx], wearMet[idx], edgeMask*0.7)
				rgh[idx] = trmtxClamp01(rgh[idx]*(1.0-0.35*edgeMask) + 0.22*edgeMask)
			}

			// Grime & cavity darkening in recesses.
			cavityMask := trmtxClamp01((trmtxSmoothstep(0.01, 0.12, -curv) + (1.0-ao[idx])*0.65) * 0.55 * wear * (0.5 + 0.5*n2))
			if cavityMask > 0 {
				grime := [3]float64{0.07, 0.065, 0.055}
				alb[idx] = trmtxLerpRGB(alb[idx], grime, cavityMask*0.65)
				rgh[idx] = trmtxClamp01(rgh[idx] + cavityMask*0.35)
				met[idx] = trmtxClamp01(met[idx] * (1.0 - cavityMask*0.5))
				ao[idx] = trmtxClamp01(ao[idx] * (1.0 - cavityMask*0.25))
			}

			// Subtle macro roughness breakup across flat surfaces.
			rgh[idx] = trmtxClamp01(rgh[idx] + (n1-0.5)*0.16*wear)
		}
	}
}

func trmtxThemeSpecs(theme TrimTexTheme) ([]trmtxBandSpec, bool) {
	switch theme {
	case TrimTexThemeSciFiPanel:
		return []trmtxBandSpec{
			{name: "hull_plating", weight: 0.24, material: "painted-alloy", eval: trmtxSciFiHull},
			{name: "bolt_rivet_strip", weight: 0.12, material: "steel", eval: trmtxSciFiBolts},
			{name: "louvered_vent", weight: 0.18, material: "dark-metal", eval: trmtxSciFiVent},
			{name: "hazard_stripe", weight: 0.12, material: "painted-metal", eval: trmtxSciFiHazard},
			{name: "light_strip", weight: 0.12, material: "emissive-glass", eval: trmtxSciFiLight},
			{name: "titanium_molding", weight: 0.22, material: "brushed-titanium", eval: trmtxSciFiMolding},
		}, true
	case TrimTexThemeMedievalStone:
		return []trmtxBandSpec{
			{name: "ashlar_course", weight: 0.24, material: "dressed-stone", eval: trmtxStoneAshlar},
			{name: "dentil_molding", weight: 0.14, material: "carved-stone", eval: trmtxStoneDentil},
			{name: "cornice_ledge", weight: 0.18, material: "carved-stone", eval: trmtxStoneCornice},
			{name: "mortar_groove", weight: 0.10, material: "mortar", eval: trmtxStoneMortar},
			{name: "stone_relief", weight: 0.16, material: "carved-stone", eval: trmtxStoneRelief},
			{name: "plinth_base", weight: 0.18, material: "rough-stone", eval: trmtxStonePlinth},
		}, false
	case TrimTexThemeIndustrialMetal:
		return []trmtxBandSpec{
			{name: "girder_flange", weight: 0.20, material: "structural-steel", eval: trmtxIndGirder},
			{name: "diamond_plate", weight: 0.18, material: "tread-steel", eval: trmtxIndDiamond},
			{name: "corrugated_steel", weight: 0.16, material: "galvanized-steel", eval: trmtxIndCorrugated},
			{name: "hazard_chevron", weight: 0.12, material: "painted-steel", eval: trmtxIndHazard},
			{name: "pipe_clamp", weight: 0.14, material: "cast-iron", eval: trmtxIndPipeClamp},
			{name: "rusted_plate", weight: 0.20, material: "rusted-steel", eval: trmtxIndRusted},
		}, false
	case TrimTexThemeOrnateWood:
		return []trmtxBandSpec{
			{name: "wainscoting_panel", weight: 0.28, material: "hardwood", eval: trmtxWoodWainscot},
			{name: "bead_and_reel", weight: 0.16, material: "carved-wood", eval: trmtxWoodBeadReel},
			{name: "tongue_and_groove", weight: 0.22, material: "timber", eval: trmtxWoodPlanks},
			{name: "brass_inlay", weight: 0.12, material: "polished-brass", eval: trmtxWoodBrassInlay},
			{name: "timber_baseboard", weight: 0.22, material: "dark-timber", eval: trmtxWoodBaseboard},
		}, false
	case TrimTexThemeCyberTrim:
		return []trmtxBandSpec{
			{name: "carbon_plating", weight: 0.26, material: "carbon-fiber", eval: trmtxCyberCarbon},
			{name: "neon_light_bars", weight: 0.16, material: "emissive-neon", eval: trmtxCyberNeon},
			{name: "cable_conduit", weight: 0.18, material: "rubber-metal", eval: trmtxCyberConduit},
			{name: "hex_mesh_grill", weight: 0.20, material: "perforated-metal", eval: trmtxCyberHexGrill},
			{name: "anodized_bevels", weight: 0.20, material: "anodized-aluminum", eval: trmtxCyberAnodized},
		}, true
	default:
		return nil, false
	}
}

// --- Sci-Fi Panel Theme ---

func trmtxSciFiHull(u, v float64, seed uint64) trmtxSample {
	cellU, cellIdx := trmtxRepeatU(u, 4)
	bevel := trmtxBoxBevel(cellU, v, 0.035, 0.08, 0.04, 0.09)
	subGroove := trmtxGroove(v, 0.22, 0.025) * 0.22
	h := 0.25 + 0.58*bevel - subGroove

	brush := trmtxFBM(u, v, 6, 48, 2, seed)
	grain := (brush - 0.5) * 0.05
	panelVar := (trmtxHash1D(cellIdx, seed) - 0.5) * 0.04
	base := [3]float64{0.34 + panelVar + grain, 0.39 + panelVar + grain, 0.45 + panelVar + grain}
	seamCol := [3]float64{0.10, 0.12, 0.15}
	col := trmtxLerpRGB(seamCol, base, bevel)

	return trmtxSample{
		height:   h + grain*0.15,
		albedo:   col,
		rough:    0.34 + (1.0-bevel)*0.25 + (brush-0.5)*0.08,
		metal:    0.72 * bevel,
		ao:       0.45 + 0.55*bevel - subGroove*0.8,
		wearTint: [3]float64{0.72, 0.75, 0.78},
		wearMet:  0.95,
	}
}

func trmtxSciFiBolts(u, v float64, seed uint64) trmtxSample {
	cellU, _ := trmtxRepeatU(u, 16)
	rail := 1.0 - trmtxSmoothstep(0.14, 0.24, math.Abs(v-0.5)*2.0)
	// Recessed center track with raised outer lips.
	h := 0.68 - 0.34*rail
	ao := 1.0 - 0.28*rail

	dx := (cellU - 0.5) * 1.4
	dy := (v - 0.5) * 2.0
	r := math.Hypot(dx, dy)

	washer := 1.0 - trmtxSmoothstep(0.36, 0.46, r)
	head := 1.0 - trmtxSmoothstep(0.22, 0.30, r)
	socket := 1.0 - trmtxSmoothstep(0.08, 0.13, r)

	h += washer*0.12 + head*0.28 - socket*0.24
	ao = ao*(1.0-0.15*washer) - socket*0.4

	n := trmtxFBM(u, v, 16, 16, 2, seed)
	trackCol := [3]float64{0.20, 0.23, 0.27}
	lipCol := [3]float64{0.38, 0.41, 0.45}
	boltCol := [3]float64{0.62, 0.65, 0.69}
	col := trmtxLerpRGB(lipCol, trackCol, rail)
	col = trmtxLerpRGB(col, boltCol, trmtxClamp01(washer*0.5+head))
	col = trmtxLerpRGB(col, [3]float64{0.08, 0.09, 0.11}, socket)
	col = trmtxAddRGB(col, (n-0.5)*0.03)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.30 + 0.15*rail - 0.10*head + (n-0.5)*0.06,
		metal:    0.85,
		ao:       ao,
		wearTint: [3]float64{0.78, 0.80, 0.84},
		wearMet:  0.96,
	}
}

func trmtxSciFiVent(u, v float64, seed uint64) trmtxSample {
	cellU, _ := trmtxRepeatU(u, 8)
	frame := trmtxBoxBevel(cellU, v, 0.06, 0.10, 0.08, 0.14)
	inOpening := trmtxSmoothstep(0.09, 0.13, cellU) * (1.0 - trmtxSmoothstep(0.87, 0.91, cellU)) *
		trmtxSmoothstep(0.12, 0.18, v) * (1.0 - trmtxSmoothstep(0.82, 0.88, v))

	// 4 angled louver slats inside the recessed vent bay.
	slatV := math.Mod(v*4.0, 1.0)
	slatProfile := trmtxSmoothstep(0.08, 0.25, slatV) * (1.0 - trmtxSmoothstep(0.62, 0.82, slatV))
	slatRamp := slatProfile * (0.35 + 0.65*(1.0-slatV))

	hFrame := 0.28 + 0.55*frame
	hVent := 0.08 + 0.56*slatRamp
	h := trmtxLerp(hFrame, hVent, inOpening)

	n := trmtxFBM(u, v, 12, 12, 2, seed)
	frameCol := [3]float64{0.28, 0.31, 0.35}
	slatCol := [3]float64{0.22, 0.24, 0.27}
	cavityCol := [3]float64{0.05, 0.06, 0.07}
	ventCol := trmtxLerpRGB(cavityCol, slatCol, slatProfile)
	col := trmtxLerpRGB(frameCol, ventCol, inOpening)
	col = trmtxAddRGB(col, (n-0.5)*0.03)

	ao := trmtxLerp(0.6+0.4*frame, 0.22+0.70*slatProfile, inOpening)
	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.40 + 0.20*inOpening*(1.0-slatProfile),
		metal:    0.78 * (1.0 - 0.5*inOpening*(1.0-slatProfile)),
		ao:       ao,
		wearTint: [3]float64{0.66, 0.70, 0.74},
		wearMet:  0.94,
	}
}

func trmtxSciFiHazard(u, v float64, seed uint64) trmtxSample {
	border := trmtxSmoothstep(0.10, 0.18, v) * (1.0 - trmtxSmoothstep(0.82, 0.90, v))
	// 8 diagonal stripe cycles across u (horizontally periodic).
	stripe := trmtxSmoothstep(0.45, 0.55, math.Sin(2.0*math.Pi*(u*8.0+v*0.55))*0.5+0.5)

	n := trmtxFBM(u, v, 16, 16, 3, seed)
	yellow := [3]float64{0.86, 0.66, 0.10}
	black := [3]float64{0.11, 0.11, 0.12}
	rail := [3]float64{0.34, 0.37, 0.41}
	paint := trmtxLerpRGB(black, yellow, stripe)
	col := trmtxLerpRGB(rail, paint, border)
	col = trmtxAddRGB(col, (n-0.5)*0.04)

	h := 0.72 - 0.18*border + (n-0.5)*0.02
	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    trmtxLerp(0.32, 0.46, border) + (n-0.5)*0.06,
		metal:    trmtxLerp(0.82, 0.18, border),
		ao:       0.78 + 0.22*(1.0-math.Abs(border-0.5)*2.0),
		wearTint: [3]float64{0.62, 0.65, 0.68},
		wearMet:  0.90,
	}
}

func trmtxSciFiLight(u, v float64, seed uint64) trmtxSample {
	cellU, _ := trmtxRepeatU(u, 8)
	housing := trmtxSmoothstep(0.14, 0.24, v) * (1.0 - trmtxSmoothstep(0.76, 0.86, v))
	seg := trmtxSmoothstep(0.08, 0.15, cellU) * (1.0 - trmtxSmoothstep(0.85, 0.92, cellU))
	glow := housing * seg

	h := 0.72 - 0.38*housing + 0.14*glow
	frameCol := [3]float64{0.18, 0.20, 0.24}
	ledCol := [3]float64{0.55, 0.92, 1.00}
	col := trmtxLerpRGB(frameCol, ledCol, glow)
	emi := [3]float64{glow * 0.48, glow * 0.88, glow * 1.00}

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    trmtxLerp(0.34, 0.12, glow),
		metal:    trmtxLerp(0.84, 0.05, glow),
		ao:       trmtxLerp(0.85, 1.0, glow) - 0.25*housing*(1.0-seg),
		emissive: emi,
		wearTint: [3]float64{0.60, 0.64, 0.68},
		wearMet:  0.90,
	}
}

func trmtxSciFiMolding(u, v float64, seed uint64) trmtxSample {
	// Stepped chamfered titanium architectural molding.
	rib1 := trmtxRidge(v, 0.20, 0.12)
	rib2 := trmtxRidge(v, 0.52, 0.22)
	rib3 := trmtxRidge(v, 0.82, 0.10)
	h := 0.28 + 0.28*rib1 + 0.38*rib2 + 0.22*rib3

	// Fine horizontal brushed anisotropy.
	brush := trmtxFBM(u, v, 4, 64, 2, seed)
	col := [3]float64{
		0.48 + (brush-0.5)*0.07 + 0.08*rib2,
		0.51 + (brush-0.5)*0.07 + 0.08*rib2,
		0.55 + (brush-0.5)*0.07 + 0.08*rib2,
	}
	return trmtxSample{
		height:   h + (brush-0.5)*0.02,
		albedo:   col,
		rough:    0.26 + (brush-0.5)*0.08,
		metal:    0.88,
		ao:       0.62 + 0.38*trmtxClamp01(rib1+rib2+rib3),
		wearTint: [3]float64{0.78, 0.81, 0.85},
		wearMet:  0.96,
	}
}

// --- Medieval Stone Theme ---

func trmtxStoneAshlar(u, v float64, seed uint64) trmtxSample {
	cellU, cellIdx := trmtxRepeatU(u, 4)
	bevel := trmtxBoxBevel(cellU, v, 0.03, 0.07, 0.06, 0.12)
	nMacro := trmtxFBM(u, v, 8, 8, 3, seed)
	nMicro := trmtxFBM(u, v, 32, 32, 2, seed^0x12345)
	blkVar := (trmtxHash1D(cellIdx, seed) - 0.5) * 0.08

	h := 0.18 + 0.62*bevel + (nMacro-0.5)*0.14*bevel + (nMicro-0.5)*0.05
	stone := [3]float64{0.52 + blkVar + (nMacro-0.5)*0.09, 0.49 + blkVar + (nMacro-0.5)*0.08, 0.44 + blkVar + (nMacro-0.5)*0.07}
	mortar := [3]float64{0.27, 0.25, 0.22}
	col := trmtxLerpRGB(mortar, stone, bevel)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.76 + (1.0-bevel)*0.16 + (nMicro-0.5)*0.08,
		metal:    0.0,
		ao:       0.42 + 0.58*bevel,
		wearTint: [3]float64{0.68, 0.65, 0.60},
		wearMet:  0.0,
	}
}

func trmtxStoneDentil(u, v float64, seed uint64) trmtxSample {
	cellU, cellIdx := trmtxRepeatU(u, 16)
	tooth := trmtxBoxBevel(cellU, v, 0.14, 0.24, 0.14, 0.24)
	topLip := 1.0 - trmtxSmoothstep(0.12, 0.20, v)
	n := trmtxFBM(u, v, 16, 16, 3, seed)
	vVar := (trmtxHash1D(cellIdx, seed) - 0.5) * 0.05

	h := 0.20 + 0.64*math.Max(tooth, topLip*0.85) + (n-0.5)*0.06
	faceCol := [3]float64{0.56 + vVar, 0.53 + vVar, 0.47 + vVar}
	recessCol := [3]float64{0.26, 0.24, 0.21}
	col := trmtxLerpRGB(recessCol, faceCol, math.Max(tooth, topLip))
	col = trmtxAddRGB(col, (n-0.5)*0.05)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.78 + (n-0.5)*0.08,
		metal:    0.0,
		ao:       0.38 + 0.62*math.Max(tooth, topLip),
		wearTint: [3]float64{0.70, 0.67, 0.61},
		wearMet:  0.0,
	}
}

func trmtxStoneCornice(u, v float64, seed uint64) trmtxSample {
	// Classical stepped ogee cornice profile.
	ogee := 0.5 + 0.5*math.Cos(v*math.Pi*2.0-0.6)
	ledge := trmtxRidge(v, 0.28, 0.22)
	fillet := trmtxRidge(v, 0.78, 0.12)
	n := trmtxFBM(u, v, 12, 12, 3, seed)

	h := 0.22 + 0.48*ledge + 0.20*ogee + 0.18*fillet + (n-0.5)*0.06
	col := [3]float64{0.55 + (n-0.5)*0.07, 0.52 + (n-0.5)*0.06, 0.46 + (n-0.5)*0.06}
	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.74 + (n-0.5)*0.10,
		metal:    0.0,
		ao:       0.55 + 0.45*trmtxClamp01(ledge+fillet),
		wearTint: [3]float64{0.72, 0.69, 0.63},
		wearMet:  0.0,
	}
}

func trmtxStoneMortar(u, v float64, seed uint64) trmtxSample {
	lips := trmtxSmoothstep(0.28, 0.46, math.Abs(v-0.5)*2.0)
	sand := trmtxFBM(u, v, 24, 24, 3, seed)
	h := 0.16 + 0.46*lips + (sand-0.5)*0.10
	mortar := [3]float64{0.29 + (sand-0.5)*0.08, 0.27 + (sand-0.5)*0.07, 0.23 + (sand-0.5)*0.06}
	lip := [3]float64{0.48, 0.45, 0.40}
	col := trmtxLerpRGB(mortar, lip, lips)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.90 - 0.10*lips,
		metal:    0.0,
		ao:       0.40 + 0.55*lips,
		wearTint: [3]float64{0.62, 0.59, 0.54},
		wearMet:  0.0,
	}
}

func trmtxStoneRelief(u, v float64, seed uint64) trmtxSample {
	cellU, _ := trmtxRepeatU(u, 8)
	// Repeating carved diamond medallion + fillet border rails.
	du := math.Abs(cellU-0.5) * 2.0
	dv := math.Abs(v-0.5) * 2.0
	diamond := 1.0 - trmtxSmoothstep(0.42, 0.58, du+dv*0.85)
	centerBoss := 1.0 - trmtxSmoothstep(0.14, 0.26, math.Hypot(du, dv))
	rails := trmtxSmoothstep(0.76, 0.86, dv)

	n := trmtxFBM(u, v, 16, 16, 3, seed)
	relief := math.Max(rails*0.85, trmtxClamp01(diamond*0.75+centerBoss*0.35))
	h := 0.22 + 0.58*relief + (n-0.5)*0.06

	stone := [3]float64{0.54, 0.50, 0.44}
	recess := [3]float64{0.31, 0.29, 0.25}
	col := trmtxLerpRGB(recess, stone, relief)
	col = trmtxAddRGB(col, (n-0.5)*0.06)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.76 + (1.0-relief)*0.12,
		metal:    0.0,
		ao:       0.45 + 0.55*relief,
		wearTint: [3]float64{0.70, 0.67, 0.61},
		wearMet:  0.0,
	}
}

func trmtxStonePlinth(u, v float64, seed uint64) trmtxSample {
	topBevel := trmtxSmoothstep(0.0, 0.16, v)
	n1 := trmtxFBM(u, v, 10, 10, 4, seed)
	n2 := trmtxFBM(u, v, 28, 28, 2, seed^0x777)
	h := 0.30 + 0.45*topBevel + (n1-0.5)*0.22 + (n2-0.5)*0.08

	// Subtle damp moss/grime darkening toward the bottom of the plinth.
	damp := trmtxSmoothstep(0.55, 1.0, v) * (0.4 + 0.6*n1)
	stone := [3]float64{0.44 + (n1-0.5)*0.09, 0.42 + (n1-0.5)*0.08, 0.38 + (n1-0.5)*0.07}
	moss := [3]float64{0.24, 0.28, 0.20}
	col := trmtxLerpRGB(stone, moss, damp*0.5)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.84 + (n2-0.5)*0.08,
		metal:    0.0,
		ao:       0.65 + 0.35*topBevel - damp*0.18,
		wearTint: [3]float64{0.62, 0.60, 0.55},
		wearMet:  0.0,
	}
}

// --- Industrial Metal Theme ---

func trmtxIndGirder(u, v float64, seed uint64) trmtxSample {
	cellU, _ := trmtxRepeatU(u, 16)
	flange := trmtxSmoothstep(0.06, 0.14, v) * (1.0 - trmtxSmoothstep(0.86, 0.94, v))
	// Two rows of dome rivets at v=0.28 and v=0.72.
	rTop := math.Hypot((cellU-0.5)*1.2, (v-0.28)*3.2)
	rBot := math.Hypot((cellU-0.5)*1.2, (v-0.72)*3.2)
	rMin := math.Min(rTop, rBot)
	rivet := 1.0 - trmtxSmoothstep(0.14, 0.24, rMin)
	dome := rivet * math.Sqrt(trmtxClamp01(1.0-(rMin/0.24)*(rMin/0.24)))

	n := trmtxFBM(u, v, 12, 12, 3, seed)
	h := 0.28 + 0.42*flange + 0.28*dome + (n-0.5)*0.04
	steel := [3]float64{0.31 + (n-0.5)*0.06, 0.33 + (n-0.5)*0.06, 0.36 + (n-0.5)*0.06}
	rivCol := [3]float64{0.44, 0.46, 0.49}
	col := trmtxLerpRGB(steel, rivCol, rivet*0.65)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.42 + (n-0.5)*0.12 - 0.08*rivet,
		metal:    0.86,
		ao:       0.55 + 0.45*flange - 0.12*rivet*(1.0-dome),
		wearTint: [3]float64{0.74, 0.76, 0.79},
		wearMet:  0.96,
	}
}

func trmtxIndDiamond(u, v float64, seed uint64) trmtxSample {
	// Alternating horizontal/vertical diamond tread lozenges (16x2 periodic grid).
	gu := u * 16.0
	gv := v * 2.0
	iu := int(math.Floor(gu))
	iv := int(math.Floor(gv))
	fu := gu - float64(iu) - 0.5
	fv := gv - float64(iv) - 0.5
	if (iu+iv)%2 == 1 {
		fu, fv = fv, fu
	}
	// Elongated diamond lozenge SDF.
	d := math.Abs(fu)*1.3 + math.Abs(fv)*3.2
	lozenge := 1.0 - trmtxSmoothstep(0.30, 0.48, d)

	n := trmtxFBM(u, v, 16, 16, 2, seed)
	h := 0.36 + 0.44*lozenge + (n-0.5)*0.03
	base := [3]float64{0.34, 0.36, 0.39}
	top := [3]float64{0.54, 0.57, 0.60}
	col := trmtxLerpRGB(base, top, lozenge)
	col = trmtxAddRGB(col, (n-0.5)*0.04)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.40 - 0.14*lozenge + (n-0.5)*0.08,
		metal:    0.88,
		ao:       0.72 + 0.28*lozenge,
		wearTint: [3]float64{0.76, 0.78, 0.82},
		wearMet:  0.96,
	}
}

func trmtxIndCorrugated(u, v float64, seed uint64) trmtxSample {
	// 24 vertical corrugation ribs across U.
	wave := 0.5 + 0.5*math.Sin(u*24.0*2.0*math.Pi)
	// Flatten peaks slightly for trapezoidal sheet-metal look.
	wave = trmtxSmoothstep(0.12, 0.88, wave)
	n := trmtxFBM(u, v, 16, 8, 3, seed)
	h := 0.20 + 0.62*wave + (n-0.5)*0.04
	col := [3]float64{0.46 + (n-0.5)*0.08, 0.48 + (n-0.5)*0.08, 0.50 + (n-0.5)*0.08}

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.38 + (n-0.5)*0.14,
		metal:    0.85,
		ao:       0.55 + 0.45*wave,
		wearTint: [3]float64{0.75, 0.77, 0.80},
		wearMet:  0.95,
	}
}

func trmtxIndHazard(u, v float64, seed uint64) trmtxSample {
	border := trmtxSmoothstep(0.08, 0.16, v) * (1.0 - trmtxSmoothstep(0.84, 0.92, v))
	// Symmetric chevron V-pattern repeating 8 times across U.
	chevron := math.Sin(2.0 * math.Pi * (u*8.0 + math.Abs(v-0.5)*0.9))
	stripe := trmtxSmoothstep(0.45, 0.55, chevron*0.5+0.5)

	n := trmtxFBM(u, v, 16, 16, 3, seed)
	yellow := [3]float64{0.84, 0.60, 0.08}
	black := [3]float64{0.10, 0.10, 0.11}
	steel := [3]float64{0.32, 0.34, 0.37}
	col := trmtxLerpRGB(steel, trmtxLerpRGB(black, yellow, stripe), border)
	col = trmtxAddRGB(col, (n-0.5)*0.05)

	h := 0.66 - 0.14*border + (n-0.5)*0.03
	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    trmtxLerp(0.38, 0.52, border) + (n-0.5)*0.08,
		metal:    trmtxLerp(0.84, 0.15, border),
		ao:       0.80 + 0.20*border,
		wearTint: [3]float64{0.64, 0.66, 0.68},
		wearMet:  0.92,
	}
}

func trmtxIndPipeClamp(u, v float64, seed uint64) trmtxSample {
	cellU, _ := trmtxRepeatU(u, 8)
	// Cylindrical horizontal pipe centered at v=0.5.
	dv := (v - 0.5) * 2.0
	pipeMask := 1.0 - trmtxSmoothstep(0.68, 0.78, math.Abs(dv))
	pipeProf := math.Sqrt(trmtxClamp01(1.0 - (dv/0.78)*(dv/0.78)))

	// Periodic bolted steel clamp straps.
	strap := 1.0 - trmtxSmoothstep(0.16, 0.22, math.Abs(cellU-0.5))
	boltTop := 1.0 - trmtxSmoothstep(0.06, 0.10, math.Hypot(cellU-0.5, (v-0.14)*1.6))
	boltBot := 1.0 - trmtxSmoothstep(0.06, 0.10, math.Hypot(cellU-0.5, (v-0.86)*1.6))
	bolts := math.Max(boltTop, boltBot)

	n := trmtxFBM(u, v, 16, 16, 2, seed)
	h := 0.12 + 0.55*pipeMask*pipeProf + 0.18*strap*(0.4+0.6*pipeProf) + 0.20*bolts

	bgCol := [3]float64{0.10, 0.11, 0.13}
	pipeCol := [3]float64{0.34, 0.38, 0.42}
	clampCol := [3]float64{0.50, 0.48, 0.44}
	col := trmtxLerpRGB(bgCol, pipeCol, pipeMask)
	col = trmtxLerpRGB(col, clampCol, trmtxClamp01(strap*0.85+bolts))
	col = trmtxAddRGB(col, (n-0.5)*0.04)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.36 + 0.22*(1.0-pipeMask) + (n-0.5)*0.08,
		metal:    0.85 * trmtxClamp01(pipeMask+strap+bolts),
		ao:       0.35 + 0.65*trmtxClamp01(pipeMask*pipeProf+strap*0.6+bolts),
		wearTint: [3]float64{0.72, 0.74, 0.76},
		wearMet:  0.95,
	}
}

func trmtxIndRusted(u, v float64, seed uint64) trmtxSample {
	cellU, _ := trmtxRepeatU(u, 4)
	bevel := trmtxBoxBevel(cellU, v, 0.025, 0.05, 0.05, 0.10)
	n1 := trmtxFBM(u, v, 8, 8, 4, seed)
	n2 := trmtxFBM(u, v, 24, 24, 3, seed^0x999)
	rustMask := trmtxSmoothstep(0.42, 0.64, n1*0.75+n2*0.25)

	h := 0.24 + 0.52*bevel + (n2-0.5)*0.09*rustMask + (n1-0.5)*0.04
	steel := [3]float64{0.34, 0.36, 0.39}
	rustDark := [3]float64{0.34, 0.15, 0.07}
	rustBright := [3]float64{0.56, 0.26, 0.10}
	rustCol := trmtxLerpRGB(rustDark, rustBright, n2)
	col := trmtxLerpRGB(steel, rustCol, rustMask)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    trmtxLerp(0.36, 0.88, rustMask),
		metal:    trmtxLerp(0.88, 0.12, rustMask),
		ao:       0.55 + 0.45*bevel - rustMask*0.10,
		wearTint: [3]float64{0.68, 0.70, 0.73},
		wearMet:  0.94,
	}
}

// --- Ornate Wood Theme ---

func trmtxWoodWainscot(u, v float64, seed uint64) trmtxSample {
	cellU, cellIdx := trmtxRepeatU(u, 4)
	outer := trmtxBoxBevel(cellU, v, 0.04, 0.09, 0.07, 0.14)
	// Recessed molding frame + raised central fielded panel.
	recess := trmtxBoxBevel(cellU, v, 0.14, 0.20, 0.20, 0.28)
	field := trmtxBoxBevel(cellU, v, 0.22, 0.30, 0.28, 0.38)
	h := 0.22 + 0.48*outer - 0.24*recess + 0.34*field

	grain := trmtxWoodGrain(u, v, cellIdx, seed)
	woodBase := [3]float64{0.38, 0.23, 0.13}
	woodDark := [3]float64{0.24, 0.14, 0.08}
	col := trmtxLerpRGB(woodDark, woodBase, grain)
	col = trmtxScaleRGB(col, 0.85+0.20*outer)

	return trmtxSample{
		height:   h + (grain-0.5)*0.03,
		albedo:   col,
		rough:    0.42 + (1.0-grain)*0.16,
		metal:    0.0,
		ao:       0.50 + 0.50*outer - 0.18*recess*(1.0-field),
		wearTint: [3]float64{0.56, 0.40, 0.26},
		wearMet:  0.0,
	}
}

func trmtxWoodBeadReel(u, v float64, seed uint64) trmtxSample {
	cellU, _ := trmtxRepeatU(u, 8)
	// Top and bottom cove fillets.
	fillets := trmtxSmoothstep(0.70, 0.84, math.Abs(v-0.5)*2.0)
	dv := (v - 0.5) * 3.2
	// Elongated bead at cellU in [0.15, 0.65], paired vertical reel discs at [0.76, 0.92].
	beadD := math.Hypot((cellU-0.38)*2.4, dv)
	bead := math.Sqrt(trmtxClamp01(1.0 - beadD*beadD))
	reel1 := math.Sqrt(trmtxClamp01(1.0 - math.Pow((cellU-0.78)*12.0, 2) - math.Pow(dv*0.9, 2)))
	reel2 := math.Sqrt(trmtxClamp01(1.0 - math.Pow((cellU-0.90)*12.0, 2) - math.Pow(dv*0.9, 2)))
	carving := math.Max(bead, math.Max(reel1, reel2))

	grain := trmtxWoodGrain(u, v, 0, seed)
	h := 0.20 + 0.62*math.Max(carving, fillets*0.75) + (grain-0.5)*0.02
	wood := trmtxLerpRGB([3]float64{0.26, 0.15, 0.08}, [3]float64{0.44, 0.27, 0.15}, grain)
	col := trmtxScaleRGB(wood, 0.72+0.34*math.Max(carving, fillets))

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.38 + (1.0-carving)*0.18,
		metal:    0.0,
		ao:       0.40 + 0.60*math.Max(carving, fillets),
		wearTint: [3]float64{0.60, 0.43, 0.28},
		wearMet:  0.0,
	}
}

func trmtxWoodPlanks(u, v float64, seed uint64) trmtxSample {
	// 3 stacked horizontal tongue-and-groove planks with staggered vertical butt joints.
	plankV := v * 3.0
	rowIdx := int(math.Floor(plankV))
	localV := plankV - float64(rowIdx)
	stagger := float64(rowIdx%2) * 0.5
	shiftedU := math.Mod(u+stagger, 1.0)
	cellU, colIdx := trmtxRepeatU(shiftedU, 2)

	vGroove := trmtxSmoothstep(0.0, 0.10, localV) * (1.0 - trmtxSmoothstep(0.90, 1.0, localV))
	uButt := trmtxSmoothstep(0.0, 0.015, cellU) * (1.0 - trmtxSmoothstep(0.985, 1.0, cellU))
	plankMask := vGroove * uButt

	plankID := rowIdx*7 + colIdx
	grain := trmtxWoodGrain(u, localV, plankID, seed)
	tone := (trmtxHash1D(plankID, seed) - 0.5) * 0.08

	h := 0.22 + 0.58*plankMask + (grain-0.5)*0.05
	col := trmtxLerpRGB([3]float64{0.30 + tone, 0.18 + tone*0.7, 0.10 + tone*0.5}, [3]float64{0.48 + tone, 0.31 + tone*0.7, 0.18 + tone*0.5}, grain)
	col = trmtxScaleRGB(col, 0.55+0.45*plankMask)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.46 + (1.0-plankMask)*0.25 + (1.0-grain)*0.10,
		metal:    0.0,
		ao:       0.42 + 0.58*plankMask,
		wearTint: [3]float64{0.60, 0.44, 0.29},
		wearMet:  0.0,
	}
}

func trmtxWoodBrassInlay(u, v float64, seed uint64) trmtxSample {
	cellU, _ := trmtxRepeatU(u, 16)
	strip := trmtxSmoothstep(0.22, 0.30, v) * (1.0 - trmtxSmoothstep(0.70, 0.78, v))
	// Engraved geometric fret notches along the brass inlay.
	notch := trmtxSmoothstep(0.42, 0.48, cellU) * (1.0 - trmtxSmoothstep(0.52, 0.58, cellU)) *
		trmtxSmoothstep(0.32, 0.38, v) * (1.0 - trmtxSmoothstep(0.62, 0.68, v))

	grain := trmtxWoodGrain(u, v, 0, seed)
	walnut := trmtxLerpRGB([3]float64{0.18, 0.11, 0.06}, [3]float64{0.28, 0.17, 0.10}, grain)
	brass := [3]float64{0.82, 0.66, 0.28}
	col := trmtxLerpRGB(walnut, brass, strip*(1.0-0.35*notch))

	h := 0.62 - 0.12*strip + 0.18*strip*(1.0-notch)
	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    trmtxLerp(0.44, 0.22+0.25*notch, strip),
		metal:    0.92 * strip,
		ao:       0.88 - 0.28*notch,
		wearTint: [3]float64{0.92, 0.78, 0.40},
		wearMet:  0.96,
	}
}

func trmtxWoodBaseboard(u, v float64, seed uint64) trmtxSample {
	// Ogee top molding tapering into a flat dark timber kickboard.
	topOgee := trmtxRidge(v, 0.16, 0.14)
	bead := trmtxRidge(v, 0.34, 0.08)
	kick := trmtxSmoothstep(0.38, 0.46, v)
	grain := trmtxWoodGrain(u, v, 3, seed)

	h := 0.30 + 0.44*topOgee + 0.22*bead + 0.26*kick + (grain-0.5)*0.03
	dark := [3]float64{0.16, 0.10, 0.06}
	mid := [3]float64{0.26, 0.16, 0.10}
	col := trmtxLerpRGB(dark, mid, grain)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.40 + (1.0-grain)*0.12,
		metal:    0.0,
		ao:       0.62 + 0.38*trmtxClamp01(topOgee+bead+kick),
		wearTint: [3]float64{0.44, 0.30, 0.19},
		wearMet:  0.0,
	}
}

// --- Cyber Trim Theme ---

func trmtxCyberCarbon(u, v float64, seed uint64) trmtxSample {
	cellU, _ := trmtxRepeatU(u, 4)
	bevel := trmtxBoxBevel(cellU, v, 0.03, 0.07, 0.06, 0.12)

	// Periodic 2x2 diagonal twill carbon-fiber weave (64x16 cells).
	wu := u * 64.0
	wv := v * 16.0
	iu := int(math.Floor(wu))
	iv := int(math.Floor(wv))
	twill := ((iu + iv) / 2) % 2
	fu := wu - float64(iu)
	fv := wv - float64(iv)
	var weave float64
	if twill == 0 {
		weave = math.Sin(fu * math.Pi)
	} else {
		weave = math.Sin(fv * math.Pi)
	}

	h := 0.24 + 0.56*bevel + 0.06*weave*bevel
	dark := [3]float64{0.08, 0.09, 0.11}
	fiber := [3]float64{0.17, 0.19, 0.23}
	col := trmtxLerpRGB(dark, fiber, weave*bevel)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.26 + 0.18*(1.0-weave) + 0.20*(1.0-bevel),
		metal:    0.35 + 0.25*weave*bevel,
		ao:       0.48 + 0.52*bevel,
		wearTint: [3]float64{0.42, 0.46, 0.52},
		wearMet:  0.75,
	}
}

func trmtxCyberNeon(u, v float64, seed uint64) trmtxSample {
	cellU, _ := trmtxRepeatU(u, 8)
	seg := trmtxSmoothstep(0.06, 0.12, cellU) * (1.0 - trmtxSmoothstep(0.88, 0.94, cellU))
	bar1 := (1.0 - trmtxSmoothstep(0.07, 0.13, math.Abs(v-0.30))) * seg
	bar2 := (1.0 - trmtxSmoothstep(0.07, 0.13, math.Abs(v-0.70))) * seg
	channel1 := 1.0 - trmtxSmoothstep(0.11, 0.17, math.Abs(v-0.30))
	channel2 := 1.0 - trmtxSmoothstep(0.11, 0.17, math.Abs(v-0.70))
	inChan := math.Max(channel1, channel2)

	h := 0.70 - 0.34*inChan + 0.16*math.Max(bar1, bar2)
	body := [3]float64{0.10, 0.11, 0.14}
	cyan := [3]float64{0.15, 0.95, 1.00}
	magenta := [3]float64{1.00, 0.18, 0.72}
	col := trmtxLerpRGB(body, cyan, bar1)
	col = trmtxLerpRGB(col, magenta, bar2)
	emi := [3]float64{
		bar1*0.15 + bar2*1.00,
		bar1*0.95 + bar2*0.18,
		bar1*1.00 + bar2*0.72,
	}

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    trmtxLerp(0.32, 0.10, math.Max(bar1, bar2)),
		metal:    trmtxLerp(0.75, 0.05, math.Max(bar1, bar2)),
		ao:       0.85 - 0.35*inChan*(1.0-math.Max(bar1, bar2)),
		emissive: emi,
		wearTint: [3]float64{0.52, 0.56, 0.62},
		wearMet:  0.88,
	}
}

func trmtxCyberConduit(u, v float64, seed uint64) trmtxSample {
	cellU, _ := trmtxRepeatU(u, 8)
	// Outer rails + recessed groove housing 3 ribbed cables.
	inGroove := trmtxSmoothstep(0.12, 0.20, v) * (1.0 - trmtxSmoothstep(0.80, 0.88, v))
	c1 := 1.0 - trmtxSmoothstep(0.08, 0.12, math.Abs(v-0.32))
	c2 := 1.0 - trmtxSmoothstep(0.09, 0.13, math.Abs(v-0.50))
	c3 := 1.0 - trmtxSmoothstep(0.08, 0.12, math.Abs(v-0.68))
	cable := math.Max(c1, math.Max(c2, c3))
	rib := 0.5 + 0.5*math.Sin(u*48.0*2.0*math.Pi)
	clip := (1.0 - trmtxSmoothstep(0.12, 0.18, math.Abs(cellU-0.5))) * inGroove

	h := 0.74 - 0.54*inGroove + 0.26*cable*(0.8+0.2*rib) + 0.22*clip
	railCol := [3]float64{0.20, 0.22, 0.26}
	grooveCol := [3]float64{0.05, 0.06, 0.08}
	cableCol := [3]float64{0.14 + 0.05*c2, 0.15, 0.18 + 0.08*c1}
	clipCol := [3]float64{0.46, 0.50, 0.56}

	col := trmtxLerpRGB(railCol, grooveCol, inGroove)
	col = trmtxLerpRGB(col, cableCol, cable)
	col = trmtxLerpRGB(col, clipCol, clip)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    trmtxLerp(0.32, trmtxLerp(0.62, 0.28, clip), inGroove),
		metal:    trmtxLerp(0.82, trmtxLerp(0.12, 0.90, clip), inGroove),
		ao:       trmtxLerp(0.90, 0.28+0.58*math.Max(cable, clip), inGroove),
		wearTint: [3]float64{0.62, 0.66, 0.72},
		wearMet:  0.92,
	}
}

func trmtxCyberHexGrill(u, v float64, seed uint64) trmtxSample {
	border := trmtxSmoothstep(0.08, 0.14, v) * (1.0 - trmtxSmoothstep(0.86, 0.92, v))
	// Periodic hexagonal honeycomb distance field (16 hex columns across U).
	hx := u * 16.0
	hy := v * 4.0
	// Two offset rectangular grids form a periodic hex tiling.
	d1 := trmtxHexDist(hx, hy)
	d2 := trmtxHexDist(hx+0.5, hy+0.5)
	dHex := math.Min(d1, d2)
	hole := 1.0 - trmtxSmoothstep(0.30, 0.37, dHex)
	web := 1.0 - hole*border

	h := 0.14 + 0.64*web
	metalCol := [3]float64{0.22, 0.25, 0.30}
	holeCol := [3]float64{0.04, 0.05, 0.06}
	col := trmtxLerpRGB(holeCol, metalCol, web)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    trmtxLerp(0.75, 0.30, web),
		metal:    0.86 * web,
		ao:       0.22 + 0.78*web,
		wearTint: [3]float64{0.58, 0.62, 0.68},
		wearMet:  0.94,
	}
}

func trmtxCyberAnodized(u, v float64, seed uint64) trmtxSample {
	// Precision-machined anodized aluminum bevel rails with stepped grooves.
	g1 := trmtxGroove(v, 0.22, 0.04)
	g2 := trmtxGroove(v, 0.50, 0.06)
	g3 := trmtxGroove(v, 0.78, 0.04)
	chamfer := trmtxSmoothstep(0.0, 0.10, v) * (1.0 - trmtxSmoothstep(0.90, 1.0, v))
	grooves := trmtxClamp01(g1 + g2 + g3)

	brush := trmtxFBM(u, v, 4, 48, 2, seed)
	h := 0.30 + 0.54*chamfer - 0.34*grooves + (brush-0.5)*0.02

	base := [3]float64{0.18 + (brush-0.5)*0.04, 0.21 + (brush-0.5)*0.04, 0.27 + (brush-0.5)*0.05}
	grooveCol := [3]float64{0.09, 0.11, 0.15}
	col := trmtxLerpRGB(base, grooveCol, grooves)

	return trmtxSample{
		height:   h,
		albedo:   col,
		rough:    0.24 + 0.16*grooves + (brush-0.5)*0.06,
		metal:    0.90,
		ao:       0.55 + 0.45*chamfer - 0.35*grooves,
		wearTint: [3]float64{0.68, 0.74, 0.82},
		wearMet:  0.96,
	}
}

// --- Deterministic Periodic Math & Noise Helpers (trmtx prefix) ---

func trmtxSeedHash(seed int64, theme TrimTexTheme) uint64 {
	h := trmtxMix64(uint64(seed) ^ 0x243f6a8885a308d3)
	for i := range len(theme) {
		h = trmtxMix64(h ^ uint64(theme[i])<<((i%8)*8))
	}
	return h
}

func trmtxMix64(x uint64) uint64 {
	x += 0x9e3779b97f4a7c15
	x = (x ^ (x >> 30)) * 0xbf58476d1ce4e5b9
	x = (x ^ (x >> 27)) * 0x94d049bb133111eb
	return x ^ (x >> 31)
}

func trmtxHash1D(i int, seed uint64) float64 {
	h := trmtxMix64(seed ^ uint64(i)*0x9e3779b97f4a7c15)
	return float64(h>>11) * (1.0 / float64(1<<53))
}

func trmtxHash2D(ix, iy int, seed uint64) float64 {
	h := trmtxMix64(seed ^ uint64(ix)*0x517cc1b727220a95 ^ uint64(iy)*0x9e3779b97f4a7c15)
	return float64(h>>11) * (1.0 / float64(1<<53))
}

// trmtxValueNoisePeriodic computes 2D value noise that wraps seamlessly with period periodX in X.
func trmtxValueNoisePeriodic(u, v float64, periodX, freqY int, seed uint64) float64 {
	fx := u * float64(periodX)
	fy := v * float64(freqY)
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	tx = tx * tx * (3.0 - 2.0*tx)
	ty = ty * ty * (3.0 - 2.0*ty)

	wx0 := ((x0 % periodX) + periodX) % periodX
	wx1 := (wx0 + 1) % periodX

	n00 := trmtxHash2D(wx0, y0, seed)
	n10 := trmtxHash2D(wx1, y0, seed)
	n01 := trmtxHash2D(wx0, y0+1, seed)
	n11 := trmtxHash2D(wx1, y0+1, seed)

	top := n00 + (n10-n00)*tx
	bot := n01 + (n11-n01)*tx
	return top + (bot-top)*ty
}

// trmtxFBM evaluates horizontally-periodic fractional Brownian motion in [0, 1].
func trmtxFBM(u, v float64, periodX, freqY, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	px, fy := periodX, freqY
	for o := range octaves {
		sum += amp * trmtxValueNoisePeriodic(u, v, px, fy, seed^uint64(o+1)*0x632be59bd9b4e019)
		norm += amp
		amp *= 0.5
		px *= 2
		fy *= 2
	}
	if norm == 0 {
		return 0.5
	}
	return sum / norm
}

func trmtxWoodGrain(u, v float64, idx int, seed uint64) float64 {
	s := trmtxMix64(seed ^ uint64(idx+1)*0x41c64e6d)
	warp := trmtxFBM(u, v, 4, 8, 3, s)
	rings := math.Sin((v*14.0+warp*3.2)*2.0*math.Pi)*0.5 + 0.5
	fine := trmtxFBM(u, v, 8, 40, 2, s^0x333)
	return trmtxClamp01(0.65*rings + 0.35*fine)
}

func trmtxRepeatU(u float64, count int) (localU float64, cellIdx int) {
	scaled := u * float64(count)
	cellIdx = int(math.Floor(scaled)) % count
	if cellIdx < 0 {
		cellIdx += count
	}
	localU = scaled - math.Floor(scaled)
	return localU, cellIdx
}

func trmtxBoxBevel(u, v, u0, u1, v0, v1 float64) float64 {
	bu := trmtxSmoothstep(u0, u1, u) * (1.0 - trmtxSmoothstep(1.0-u1, 1.0-u0, u))
	bv := trmtxSmoothstep(v0, v1, v) * (1.0 - trmtxSmoothstep(1.0-v1, 1.0-v0, v))
	return bu * bv
}

func trmtxGroove(v, center, halfWidth float64) float64 {
	d := math.Abs(v - center)
	return 1.0 - trmtxSmoothstep(halfWidth*0.4, halfWidth, d)
}

func trmtxRidge(v, center, halfWidth float64) float64 {
	d := math.Abs(v - center)
	return 1.0 - trmtxSmoothstep(halfWidth*0.35, halfWidth, d)
}

func trmtxHexDist(x, y float64) float64 {
	fx := math.Abs(x - math.Floor(x) - 0.5)
	fy := math.Abs(y - math.Floor(y) - 0.5)
	return math.Max(fx*0.8660254+fy*0.5, fy)
}

func trmtxSmoothstep(edge0, edge1, x float64) float64 {
	if edge1 <= edge0 {
		if x >= edge1 {
			return 1
		}
		return 0
	}
	t := trmtxClamp01((x - edge0) / (edge1 - edge0))
	return t * t * (3.0 - 2.0*t)
}

func trmtxClamp01(v float64) float64 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func trmtxLerp(a, b, t float64) float64 {
	return a + (b-a)*t
}

func trmtxLerpRGB(a, b [3]float64, t float64) [3]float64 {
	return [3]float64{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func trmtxAddRGB(c [3]float64, delta float64) [3]float64 {
	return [3]float64{
		trmtxClamp01(c[0] + delta),
		trmtxClamp01(c[1] + delta),
		trmtxClamp01(c[2] + delta),
	}
}

func trmtxScaleRGB(c [3]float64, s float64) [3]float64 {
	return [3]float64{
		trmtxClamp01(c[0] * s),
		trmtxClamp01(c[1] * s),
		trmtxClamp01(c[2] * s),
	}
}

func trmtxQuantU8(v float64) uint8 {
	v = trmtxClamp01(v)
	return uint8(math.Round(v * 255.0))
}
