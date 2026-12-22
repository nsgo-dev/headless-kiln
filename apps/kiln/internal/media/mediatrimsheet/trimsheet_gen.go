package mediatrimsheet

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

// TrimStyle names a procedural PBR trim-sheet preset.
type TrimStyle string

const (
	TrimStyleSciFi      TrimStyle = "scifi"
	TrimStyleMedieval   TrimStyle = "medieval"
	TrimStyleIndustrial TrimStyle = "industrial"
	TrimStyleWood       TrimStyle = "wood"
)

const (
	DefaultTrimPackStyle          = TrimStyleSciFi
	DefaultTrimPackSize           = 1024
	DefaultTrimPackSeed           = int64(1)
	DefaultTrimPackWorldWidth     = 1.0
	DefaultTrimPackNormalStrength = 3.0
	DefaultTrimPackBitDepth       = 16
	MinTrimPackSize               = 64
	MaxTrimPackSize               = 4096
)

// TrimStyles returns the 4 plain procedural PBR trim-sheet style names in stable order; WeatheredTrimStyles returns the others.
func TrimStyles() []string {
	return []string{
		string(TrimStyleSciFi),
		string(TrimStyleMedieval),
		string(TrimStyleIndustrial),
		string(TrimStyleWood),
	}
}

// ParseTrimStyle validates and normalizes a procedural trim-sheet style name.
func ParseTrimStyle(raw string) (TrimStyle, error) {
	s := TrimStyle(strings.ToLower(strings.TrimSpace(raw)))
	switch s {
	case TrimStyleSciFi, TrimStyleMedieval, TrimStyleIndustrial, TrimStyleWood:
		return s, nil
	}
	if s.Weathered() {
		return s, nil
	}
	return "", fmt.Errorf("unknown trimpack style %q (want %s)", raw, strings.Join(append(TrimStyles(), WeatheredTrimStyles()...), ", "))
}

// TrimSheetOptions configures procedural PBR trim-sheet synthesis.
type TrimSheetOptions struct {
	Style          TrimStyle // preset style (empty defaults to DefaultTrimPackStyle)
	Size           int       // square output resolution in pixels (0 defaults to DefaultTrimPackSize)
	Seed           int64     // deterministic integer seed
	WorldWidth     float64   // world-space U=1 width in meters for kiln trim metadata (<= 0 defaults to 1.0)
	NormalStrength float64   // tangent-space normal slope multiplier (0 defaults to DefaultTrimPackNormalStrength, or a weathered style's own)
	BitDepth       int       // height map PNG bit depth: 8 or 16 (0 defaults to DefaultTrimPackBitDepth)
	Wear           float64   // a weathered style's edge wear, grime and roughness variation in [0, 1]
	WearSet        bool      // Wear is set; otherwise a weathered style takes DefaultTrimWear, and a plain style refuses a set one
	DirectX        bool      // flip the normal map's green channel for DirectX/Unreal (-Y up) instead of OpenGL (+Y up)
}

// TrimStripInfo records one horizontal trim band's exact UV bounds, pixel bounds,
// and kiln trim-compatible matcher metadata.
type TrimStripInfo struct {
	Name        string  `json:"name"`
	Description string  `json:"description"`
	U0          float64 `json:"u0"`
	V0          float64 `json:"v0"`
	U1          float64 `json:"u1"`
	V1          float64 `json:"v1"`
	TileU       bool    `json:"tileU"`
	Match       string  `json:"match"`
	PixelRect   [4]int  `json:"pixelRect"` // [x, y, width, height]
	PixelY      [2]int  `json:"pixelY"`    // [y0, y1)
}

// TrimSheetManifest is written to trimsheet.json alongside the PBR maps and carries
// kiln trim-compatible strip layout metadata.
type TrimSheetManifest struct {
	Style     TrimStyle       `json:"style"`
	Size      int             `json:"size"`
	Width     float64         `json:"width"`
	Seed      int64           `json:"seed"`
	BitDepth  int             `json:"bitDepth"`
	Wear      *float64        `json:"wear,omitempty"` // set for a weathered style only
	DirectX   bool            `json:"directx"`
	Albedo    string          `json:"albedo"`
	Normal    string          `json:"normal"`
	ORM       string          `json:"orm"`
	Roughness string          `json:"roughness"`
	Metallic  string          `json:"metallic"`
	AO        string          `json:"ao"`
	Emissive  string          `json:"emissive,omitempty"`
	Height    string          `json:"height"`
	Trim      string          `json:"trim"` // the *.trim.yaml kiln trim map -sheet reads
	Strips    []TrimStripInfo `json:"strips"`
}

// TrimSheetResult holds the synthesized horizontally-tileable PBR maps and strip layout.
type TrimSheetResult struct {
	Style      TrimStyle
	Size       int
	WorldWidth float64
	Seed       int64
	BitDepth   int
	Wear       float64 // a weathered style's wear; 0 for a plain style
	DirectX    bool
	Albedo     *image.NRGBA
	Normal     *image.NRGBA
	ORM        *image.NRGBA
	Roughness  *image.NRGBA // grayscale, ORM's green channel
	Metallic   *image.NRGBA // grayscale, ORM's blue channel
	AO         *image.NRGBA // grayscale, ORM's red channel
	Emissive   *image.NRGBA // non-nil for the styles with glowing bands, scifi-panel and cyber-trim
	Height     image.Image  // *image.Gray or *image.Gray16
	Strips     []TrimStripInfo
}

type trimStripKind int

const (
	// scifi
	stripSciFiHullPlating trimStripKind = iota
	stripSciFiPanelSeams
	stripSciFiRivetedTrim
	stripSciFiLouverVents
	stripSciFiHazardStripe
	stripSciFiEmissiveConduit
	stripSciFiBrushedEdge

	// medieval
	stripMedievalStoneCornice
	stripMedievalAshlarBrick
	stripMedievalTimberBeam
	stripMedievalIronBand
	stripMedievalCobblestone
	stripMedievalDecorativeFrieze

	// industrial
	stripIndustrialCorrugatedMetal
	stripIndustrialDiamondTreadplate
	stripIndustrialConcreteCurb
	stripIndustrialIBeamFlange
	stripIndustrialRustedTrim
	stripIndustrialCautionChevron

	// wood
	stripWoodPlankSiding
	stripWoodTongueGroove
	stripWoodCarvedBaseboard
	stripWoodWeatheredBeam
	stripWoodEndGrainTrim
	stripWoodNailRail
)

type trimStripDef struct {
	name        string
	description string
	weight      float64
	match       string
	kind        trimStripKind
}

func trimStyleDefs(style TrimStyle) []trimStripDef {
	switch style {
	case TrimStyleSciFi:
		return []trimStripDef{
			{name: "hull_plating", description: "Beveled hull plating with panel seams and corner bolts", weight: 0.22, match: "sides", kind: stripSciFiHullPlating},
			{name: "panel_seams", description: "Recessed modular panel seams with stepped bevels", weight: 0.16, match: "default", kind: stripSciFiPanelSeams},
			{name: "riveted_trim", description: "Riveted structural metal trim strip", weight: 0.12, match: "narrow", kind: stripSciFiRivetedTrim},
			{name: "louver_vents", description: "Recessed industrial louver vent bays", weight: 0.16, match: "sides", kind: stripSciFiLouverVents},
			{name: "hazard_stripe", description: "Diagonal yellow and black hazard caution band", weight: 0.10, match: "narrow", kind: stripSciFiHazardStripe},
			{name: "emissive_conduit", description: "Glowing cyan emissive conduit strip in metal housing", weight: 0.12, match: "narrow", kind: stripSciFiEmissiveConduit},
			{name: "brushed_edge", description: "Chamfered brushed metal edge molding", weight: 0.12, match: "top", kind: stripSciFiBrushedEdge},
		}
	case TrimStyleMedieval:
		return []trimStripDef{
			{name: "stone_cornice", description: "Carved limestone cornice with dentil blocks", weight: 0.16, match: "top", kind: stripMedievalStoneCornice},
			{name: "ashlar_brick", description: "Staggered ashlar stone brick course with mortar joints", weight: 0.24, match: "sides", kind: stripMedievalAshlarBrick},
			{name: "timber_beam", description: "Adze-hewn oak timber beam with longitudinal grain", weight: 0.18, match: "sides", kind: stripMedievalTimberBeam},
			{name: "iron_band", description: "Hammered wrought-iron strap with forged studs", weight: 0.12, match: "narrow", kind: stripMedievalIronBand},
			{name: "cobblestone", description: "Worn staggered cobblestone course", weight: 0.16, match: "bottom", kind: stripMedievalCobblestone},
			{name: "decorative_frieze", description: "Sculpted Gothic-style decorative stone frieze", weight: 0.14, match: "default", kind: stripMedievalDecorativeFrieze},
		}
	case TrimStyleIndustrial:
		return []trimStripDef{
			{name: "corrugated_metal", description: "Galvanized corrugated sheet metal siding", weight: 0.22, match: "sides", kind: stripIndustrialCorrugatedMetal},
			{name: "diamond_treadplate", description: "Steel diamond-pattern anti-slip treadplate", weight: 0.20, match: "top", kind: stripIndustrialDiamondTreadplate},
			{name: "concrete_curb", description: "Weathered poured concrete curb with expansion joints", weight: 0.18, match: "bottom", kind: stripIndustrialConcreteCurb},
			{name: "ibeam_flange", description: "Bolted structural I-beam girder flange", weight: 0.16, match: "sides", kind: stripIndustrialIBeamFlange},
			{name: "rusted_trim", description: "Rusted angle-iron steel trim strip", weight: 0.12, match: "narrow", kind: stripIndustrialRustedTrim},
			{name: "caution_chevron", description: "Industrial safety chevron bumper strip", weight: 0.12, match: "default", kind: stripIndustrialCautionChevron},
		}
	case TrimStyleWood:
		return []trimStripDef{
			{name: "plank_siding", description: "Overlapping horizontal cedar plank siding", weight: 0.24, match: "sides", kind: stripWoodPlankSiding},
			{name: "tongue_groove", description: "Milled tongue-and-groove wainscoting molding", weight: 0.18, match: "sides", kind: stripWoodTongueGroove},
			{name: "carved_baseboard", description: "Stepped ogee carved wooden baseboard molding", weight: 0.16, match: "bottom", kind: stripWoodCarvedBaseboard},
			{name: "weathered_beam", description: "Sun-bleached weathered barnwood beam", weight: 0.18, match: "default", kind: stripWoodWeatheredBeam},
			{name: "end_grain_trim", description: "Butt-joined end-grain wood block trim", weight: 0.12, match: "top", kind: stripWoodEndGrainTrim},
			{name: "nail_rail", description: "Beveled wooden rail with forged iron nail heads", weight: 0.12, match: "narrow", kind: stripWoodNailRail},
		}
	default:
		return nil
	}
}

// GenerateTrimSheet synthesizes a deterministic, horizontally seamless (U-tileable)
// multi-band PBR trim sheet: albedo, OpenGL (+Y-up, or DirectX -Y-up) tangent-space normal, ORM (R=AO, G=Roughness, B=Metallic) and its three channels apart,
// emissive for the styles that glow, grayscale height/displacement, and strip UV metadata compatible with kiln trim.
func GenerateTrimSheet(opts TrimSheetOptions) (*TrimSheetResult, error) {
	style := opts.Style
	if strings.TrimSpace(string(style)) == "" {
		style = DefaultTrimPackStyle
	} else {
		var err error
		style, err = ParseTrimStyle(string(style))
		if err != nil {
			return nil, err
		}
	}

	if opts.WearSet && !style.Weathered() {
		return nil, fmt.Errorf("wear applies to the weathered styles %s only, not %s", strings.Join(WeatheredTrimStyles(), ", "), style)
	}
	if math.IsNaN(opts.Wear) || opts.Wear < 0 || opts.Wear > 1 {
		return nil, fmt.Errorf("wear must be between 0 and 1, got %v", opts.Wear)
	}

	size := opts.Size
	if size == 0 {
		size = DefaultTrimPackSize
	}
	if size < MinTrimPackSize || size > MaxTrimPackSize {
		return nil, fmt.Errorf("size must be between %d and %d, got %d", MinTrimPackSize, MaxTrimPackSize, size)
	}

	worldWidth := opts.WorldWidth
	if worldWidth == 0 {
		worldWidth = DefaultTrimPackWorldWidth
	}
	if math.IsNaN(worldWidth) || math.IsInf(worldWidth, 0) || worldWidth <= 0 {
		return nil, fmt.Errorf("width must be > 0, got %v", opts.WorldWidth)
	}

	if n := opts.NormalStrength; math.IsNaN(n) || math.IsInf(n, 0) || n < 0 {
		return nil, fmt.Errorf("normal-strength must be > 0, got %v", n)
	}

	bitDepth := opts.BitDepth
	if bitDepth == 0 {
		bitDepth = DefaultTrimPackBitDepth
	}
	if bitDepth != 8 && bitDepth != 16 {
		return nil, fmt.Errorf("bit-depth must be 8 or 16, got %d", bitDepth)
	}

	if style.Weathered() {
		return generateWeatheredTrim(style, opts, worldWidth, opts.NormalStrength, bitDepth)
	}
	normalStrength := opts.NormalStrength
	if normalStrength == 0 {
		normalStrength = DefaultTrimPackNormalStrength
	}

	defs := trimStyleDefs(style)
	if len(defs) == 0 {
		return nil, fmt.Errorf("no strips defined for style %q", style)
	}

	// Partition [0, size) vertically into exact non-overlapping pixel bands covering [0, 1].
	totalWeight := 0.0
	for _, d := range defs {
		totalWeight += d.weight
	}
	strips := make([]TrimStripInfo, len(defs))
	curY := 0
	accumWeight := 0.0
	for i, d := range defs {
		accumWeight += d.weight
		nextY := int(math.Round(accumWeight / totalWeight * float64(size)))
		if i == len(defs)-1 {
			nextY = size
		}
		// Guarantee at least 1 pixel per strip.
		remaining := len(defs) - 1 - i
		if nextY <= curY {
			nextY = curY + 1
		}
		if nextY > size-remaining {
			nextY = size - remaining
		}
		strips[i] = TrimStripInfo{
			Name:        d.name,
			Description: d.description,
			U0:          0.0,
			V0:          float64(curY) / float64(size),
			U1:          1.0,
			V1:          float64(nextY) / float64(size),
			TileU:       true,
			Match:       d.match,
			PixelRect:   [4]int{0, curY, size, nextY - curY},
			PixelY:      [2]int{curY, nextY},
		}
		curY = nextY
	}

	albedo := image.NewNRGBA(image.Rect(0, 0, size, size))
	normal := image.NewNRGBA(image.Rect(0, 0, size, size))
	orm := image.NewNRGBA(image.Rect(0, 0, size, size))
	roughImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	metalImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	aoImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	fullHeight := make([]float64, size*size)

	baseSeed := uint64(opts.Seed) ^ 0x9e3779b97f4a7c15
	invSize := 1.0 / float64(size)

	for i, d := range defs {
		st := strips[i]
		y0, y1 := st.PixelY[0], st.PixelY[1]
		bandH := y1 - y0
		stripSeed := HashUint64(baseSeed, uint64(d.kind+1)*1315423911+uint64(i)*2654435761, 0x517cc1b727220a95)
		invBandH := 1.0 / float64(bandH)

		for py := range bandH {
			y := y0 + py
			lv := (float64(py) + 0.5) * invBandH // [0, 1] top to bottom within strip
			aRow := y * albedo.Stride
			oRow := y * orm.Stride
			hRow := y * size
			for x := range size {
				u := (float64(x) + 0.5) * invSize // [0, 1) horizontally tileable
				r, g, b, h, ao, rough, metal := evalTrimStripPixel(d.kind, u, lv, stripSeed)

				off := x * 4
				albedo.Pix[aRow+off+0] = mediatexpack.QuantizeU8(r)
				albedo.Pix[aRow+off+1] = mediatexpack.QuantizeU8(g)
				albedo.Pix[aRow+off+2] = mediatexpack.QuantizeU8(b)
				albedo.Pix[aRow+off+3] = 255

				av, rv, mv := mediatexpack.QuantizeU8(ao), mediatexpack.QuantizeU8(rough), mediatexpack.QuantizeU8(metal)
				orm.Pix[oRow+off+0] = av
				orm.Pix[oRow+off+1] = rv
				orm.Pix[oRow+off+2] = mv
				orm.Pix[oRow+off+3] = 255
				setTrimGray(aoImg, oRow+off, av)
				setTrimGray(roughImg, oRow+off, rv)
				setTrimGray(metalImg, oRow+off, mv)

				fullHeight[hRow+x] = mediatexpack.Clamp01(h)
			}
		}

		// Compute OpenGL (+Y-up) tangent-space normals for this strip:
		// wrap X modulo size for seamless U tiling, clamp Y within [y0, y1-1] to prevent cross-strip bleed.
		writeTrimStripNormals(normal, size, y0, y1, fullHeight, normalStrength, opts.DirectX)
	}

	heightImg := encodeTrimHeightImage(size, bitDepth, fullHeight)

	return &TrimSheetResult{
		Style:      style,
		Size:       size,
		WorldWidth: worldWidth,
		Seed:       opts.Seed,
		BitDepth:   bitDepth,
		DirectX:    opts.DirectX,
		Albedo:     albedo,
		Normal:     normal,
		ORM:        orm,
		Roughness:  roughImg,
		Metallic:   metalImg,
		AO:         aoImg,
		Height:     heightImg,
		Strips:     strips,
	}, nil
}

// writeTrimStripNormals computes OpenGL (+Y-up), or with directX DirectX (-Y-up), tangent-space normals for a horizontal
// band [y0, y1) using a 3x3 Sobel operator that wraps horizontally in U and clamps vertically within the band.
func writeTrimStripNormals(dst *image.NRGBA, size, y0, y1 int, fullHeight []float64, strength float64, directX bool) {
	sample := func(x, y int) float64 {
		x = ((x % size) + size) % size
		if y < y0 {
			y = y0
		} else if y >= y1 {
			y = y1 - 1
		}
		return fullHeight[y*size+x]
	}

	// Scale slope proportionally to texture resolution so normal bevel steepness is resolution-independent.
	scale := strength * float64(size) / 256.0

	for y := y0; y < y1; y++ {
		dstRow := y * dst.Stride
		for x := range size {
			tl := sample(x-1, y-1)
			tc := sample(x, y-1)
			tr := sample(x+1, y-1)
			ml := sample(x-1, y)
			mr := sample(x+1, y)
			bl := sample(x-1, y+1)
			bc := sample(x, y+1)
			br := sample(x+1, y+1)

			gx := ((tr + 2*mr + br) - (tl + 2*ml + bl)) * 0.25
			gy := ((bl + 2*bc + br) - (tl + 2*tc + tr)) * 0.25

			nx := -gx * scale
			ny := gy * scale // OpenGL +Y up (image y increases downward)
			if directX {
				ny = -ny
			}
			nz := 1.0
			invLen := 1.0 / math.Sqrt(nx*nx+ny*ny+nz*nz)
			nx *= invLen
			ny *= invLen
			nz *= invLen

			off := dstRow + x*4
			dst.Pix[off+0] = mediatexpack.QuantizeU8(nx*0.5 + 0.5)
			dst.Pix[off+1] = mediatexpack.QuantizeU8(ny*0.5 + 0.5)
			dst.Pix[off+2] = mediatexpack.QuantizeU8(nz*0.5 + 0.5)
			dst.Pix[off+3] = 255
		}
	}
}

// setTrimGray writes v to the RGB of the opaque NRGBA pixel at offset o.
func setTrimGray(img *image.NRGBA, o int, v uint8) {
	img.Pix[o+0], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = v, v, v, 255
}

func encodeTrimHeightImage(size, bitDepth int, field []float64) image.Image {
	if bitDepth == 16 {
		img := image.NewGray16(image.Rect(0, 0, size, size))
		for y := range size {
			row := y * size
			for x := range size {
				img.SetGray16(x, y, color.Gray16{Y: quantizeU16(field[row+x])})
			}
		}
		return img
	}
	img := image.NewGray(image.Rect(0, 0, size, size))
	for y := range size {
		row := y * size
		dstRow := y * img.Stride
		for x := range size {
			img.Pix[dstRow+x] = mediatexpack.QuantizeU8(field[row+x])
		}
	}
	return img
}

// periodicPerlin2DAniso evaluates 2D periodic gradient Perlin noise in [-1, 1] with independent
// integer periods (periodU, periodV) so anisotropic brushed metal and wood grain tile seamlessly in U.
func periodicPerlin2DAniso(u, v float64, periodU, periodV int, seed uint64) float64 {
	x := u * float64(periodU)
	y := v * float64(periodV)
	ix := int(math.Floor(x))
	iy := int(math.Floor(y))
	fx := x - float64(ix)
	fy := y - float64(iy)

	x0 := ModPos(ix, periodU)
	x1 := ModPos(ix+1, periodU)
	y0 := ModPos(iy, periodV)
	y1 := ModPos(iy+1, periodV)

	g00 := perlinGrad2D[HashUint64(uint64(x0), uint64(y0), seed)&15]
	g10 := perlinGrad2D[HashUint64(uint64(x1), uint64(y0), seed)&15]
	g01 := perlinGrad2D[HashUint64(uint64(x0), uint64(y1), seed)&15]
	g11 := perlinGrad2D[HashUint64(uint64(x1), uint64(y1), seed)&15]

	d00 := g00[0]*fx + g00[1]*fy
	d10 := g10[0]*(fx-1.0) + g10[1]*fy
	d01 := g01[0]*fx + g01[1]*(fy-1.0)
	d11 := g11[0]*(fx-1.0) + g11[1]*(fy-1.0)

	tx := fade5(fx)
	ty := fade5(fy)
	nx0 := Lerp(d00, d10, tx)
	nx1 := Lerp(d01, d11, tx)
	val := Lerp(nx0, nx1, ty) * math.Sqrt2
	if val < -1.0 {
		return -1.0
	}
	if val > 1.0 {
		return 1.0
	}
	return val
}

// evalFBMAniso evaluates multi-octave FBM in [0, 1] with exact integer U and V periods.
func EvalFBMAniso(u, v float64, periodU, periodV, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	pu, pv := periodU, periodV
	for i := range octaves {
		n := periodicPerlin2DAniso(u, v, pu, pv, seed+uint64(i)*0x9e3779b97f4a7c15)
		sum += amp * (n*0.5 + 0.5)
		norm += amp
		amp *= 0.5
		pu *= 2
		pv *= 2
	}
	if norm == 0 {
		return 0
	}
	return mediatexpack.Clamp01(sum / norm)
}

// evalRidgedAniso evaluates ridged multifractal noise in [0, 1] with exact integer U and V periods.
func EvalRidgedAniso(u, v float64, periodU, periodV, octaves int, seed uint64) float64 {
	sum := 0.0
	amp := 0.5
	norm := 0.0
	weight := 1.0
	pu, pv := periodU, periodV
	for i := range octaves {
		n := 1.0 - math.Abs(periodicPerlin2DAniso(u, v, pu, pv, seed+uint64(i)*0xbf58476d1ce4e5b9))
		n = n * n * weight
		weight = mediatexpack.Clamp01(n * 2.0)
		sum += n * amp
		norm += amp
		amp *= 0.5
		pu *= 2
		pv *= 2
	}
	if norm == 0 {
		return 0
	}
	return mediatexpack.Clamp01(sum / norm)
}

// stripEdgeBevel returns a smooth [0, 1] profile that bevels down at the top (lv=0) and bottom (lv=1) of a strip.
func stripEdgeBevel(lv, bevelW float64) float64 {
	return Smoothstep(0.0, bevelW, lv) * Smoothstep(1.0, 1.0-bevelW, lv)
}

// evalTrimStripPixel evaluates one pixel of a named trim strip at horizontal u in [0,1) and strip-local lv in [0,1].
func evalTrimStripPixel(kind trimStripKind, u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	switch kind {
	// --- Sci-Fi ---
	case stripSciFiHullPlating:
		return evalSciFiHullPlating(u, lv, seed)
	case stripSciFiPanelSeams:
		return evalSciFiPanelSeams(u, lv, seed)
	case stripSciFiRivetedTrim:
		return evalSciFiRivetedTrim(u, lv, seed)
	case stripSciFiLouverVents:
		return evalSciFiLouverVents(u, lv, seed)
	case stripSciFiHazardStripe:
		return evalSciFiHazardStripe(u, lv, seed)
	case stripSciFiEmissiveConduit:
		return evalSciFiEmissiveConduit(u, lv, seed)
	case stripSciFiBrushedEdge:
		return evalSciFiBrushedEdge(u, lv, seed)

	// --- Medieval ---
	case stripMedievalStoneCornice:
		return evalMedievalStoneCornice(u, lv, seed)
	case stripMedievalAshlarBrick:
		return evalMedievalAshlarBrick(u, lv, seed)
	case stripMedievalTimberBeam:
		return evalMedievalTimberBeam(u, lv, seed)
	case stripMedievalIronBand:
		return evalMedievalIronBand(u, lv, seed)
	case stripMedievalCobblestone:
		return evalMedievalCobblestone(u, lv, seed)
	case stripMedievalDecorativeFrieze:
		return evalMedievalDecorativeFrieze(u, lv, seed)

	// --- Industrial ---
	case stripIndustrialCorrugatedMetal:
		return evalIndustrialCorrugatedMetal(u, lv, seed)
	case stripIndustrialDiamondTreadplate:
		return evalIndustrialDiamondTreadplate(u, lv, seed)
	case stripIndustrialConcreteCurb:
		return evalIndustrialConcreteCurb(u, lv, seed)
	case stripIndustrialIBeamFlange:
		return evalIndustrialIBeamFlange(u, lv, seed)
	case stripIndustrialRustedTrim:
		return evalIndustrialRustedTrim(u, lv, seed)
	case stripIndustrialCautionChevron:
		return evalIndustrialCautionChevron(u, lv, seed)

	// --- Wood ---
	case stripWoodPlankSiding:
		return evalWoodPlankSiding(u, lv, seed)
	case stripWoodTongueGroove:
		return evalWoodTongueGroove(u, lv, seed)
	case stripWoodCarvedBaseboard:
		return evalWoodCarvedBaseboard(u, lv, seed)
	case stripWoodWeatheredBeam:
		return evalWoodWeatheredBeam(u, lv, seed)
	case stripWoodEndGrainTrim:
		return evalWoodEndGrainTrim(u, lv, seed)
	case stripWoodNailRail:
		return evalWoodNailRail(u, lv, seed)
	default:
		return 0.5, 0.5, 0.5, 0.5, 1.0, 0.5, 0.0
	}
}

// ============================================================================
// STYLE 1: SCI-FI
// ============================================================================

func evalSciFiHullPlating(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	const platesU = 2
	pu := u * float64(platesU)
	plateIdx := ModPos(int(math.Floor(pu)), platesU)
	fu := pu - math.Floor(pu) // [0, 1) within one hull plate

	brush := EvalFBMAniso(u, lv, 4, 24, 3, seed^0x101)
	grime := EvalFBMAniso(u, lv, 8, 8, 3, seed^0x102)
	plateTone := 0.94 + 0.12*HashFloat(uint64(plateIdx), 1, seed)

	// Chamfered plate bevel on all 4 sides of each hull panel.
	bevelU := Smoothstep(0.0, 0.055, fu) * Smoothstep(1.0, 0.945, fu)
	bevelV := stripEdgeBevel(lv, 0.09)
	plateProfile := bevelU * bevelV

	// Subtle recessed inner access hatch in the middle of each plate.
	du := math.Abs(fu - 0.5)
	dv := math.Abs(lv - 0.5)
	hatchDist := math.Max(du-0.28, dv-0.24)
	hatchGroove := math.Exp(-math.Pow(hatchDist/0.016, 2.0)) * Smoothstep(-0.06, 0.0, hatchDist)

	h = 0.22 + 0.52*plateProfile - 0.18*hatchGroove + (brush-0.5)*0.015
	ao = (0.35 + 0.65*plateProfile) * (1.0 - 0.48*hatchGroove)

	// 4 recessed fastener bolts near the corners of each hull plate.
	for _, bx := range []float64{0.10, 0.90} {
		for _, by := range []float64{0.20, 0.80} {
			// Aspect-corrected distance (plate aspect ~ 0.5 / 0.22 ~ 2.27).
			dx := (fu - bx) * 2.2
			dy := lv - by
			d := math.Hypot(dx, dy)
			if d < 0.075 {
				seat := Smoothstep(0.075, 0.048, d)
				dome := math.Sqrt(math.Max(0, 1.0-math.Pow(d/0.045, 2.0)))
				if d < 0.045 {
					h = 0.62 + 0.16*dome
					ao *= 0.78 + 0.22*dome
				} else {
					h = Lerp(h, 0.42, seat*0.7)
					ao *= Lerp(1.0, 0.52, seat)
				}
			}
		}
	}

	// Highlighted edge wear along bevel transition.
	edgeWear := (1.0 - plateProfile) * Smoothstep(0.08, 0.45, plateProfile) * 0.22
	baseR, baseG, baseB := 0.36, 0.40, 0.46
	shade := plateTone*(0.88+0.18*brush)*(0.86+0.18*grime) + edgeWear
	shade *= Lerp(0.32, 1.0, plateProfile) * (1.0 - 0.55*hatchGroove)

	r = mediatexpack.Clamp01(baseR * shade)
	g = mediatexpack.Clamp01(baseG * shade)
	b = mediatexpack.Clamp01(baseB * shade)
	rough = mediatexpack.Clamp01(0.34 + 0.16*(1.0-brush) + 0.18*hatchGroove - edgeWear*0.6)
	metal = mediatexpack.Clamp01(Lerp(0.55, 0.88, plateProfile))
	return r, g, b, mediatexpack.Clamp01(h), mediatexpack.Clamp01(ao), rough, metal
}

func evalSciFiPanelSeams(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	const segsU = 4
	pu := u * float64(segsU)
	segIdx := ModPos(int(math.Floor(pu)), segsU)
	fu := pu - math.Floor(pu)

	micro := EvalFBMAniso(u, lv, 8, 16, 3, seed^0x201)
	segTone := 0.92 + 0.16*HashFloat(uint64(segIdx), 2, seed)

	// Deep vertical seam between modular segments + top/bottom border seams.
	bevelU := Smoothstep(0.015, 0.08, fu) * Smoothstep(0.985, 0.92, fu)
	bevelV := stripEdgeBevel(lv, 0.10)
	panel := bevelU * bevelV

	// Central horizontal recessed conduit channel with fine cross-ribs.
	centerDist := math.Abs(lv - 0.5)
	inChannel := 1.0 - Smoothstep(0.14, 0.22, centerDist)
	ribWave := 0.5 + 0.5*math.Sin(u*2.0*math.Pi*32.0)

	h = 0.18 + 0.58*panel - inChannel*(0.28-0.06*ribWave) + (micro-0.5)*0.012
	ao = (0.30 + 0.70*panel) * Lerp(1.0, 0.45+0.25*ribWave, inChannel)

	baseR, baseG, baseB := 0.28, 0.31, 0.36
	shade := segTone * (0.86 + 0.22*micro) * Lerp(0.35, 1.0, panel) * Lerp(1.0, 0.62+0.18*ribWave, inChannel)
	r = mediatexpack.Clamp01(baseR * shade)
	g = mediatexpack.Clamp01(baseG * shade)
	b = mediatexpack.Clamp01(baseB * shade)
	rough = mediatexpack.Clamp01(0.38 + 0.16*(1.0-micro) + 0.18*inChannel)
	metal = mediatexpack.Clamp01(Lerp(0.45, 0.84, panel))
	return r, g, b, mediatexpack.Clamp01(h), mediatexpack.Clamp01(ao), rough, metal
}

func evalSciFiRivetedTrim(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	brush := EvalFBMAniso(u, lv, 4, 24, 3, seed^0x301)
	flange := stripEdgeBevel(lv, 0.16)

	// Raised upper/lower machined lip ridges flanking the rivet track.
	lipTop := math.Exp(-math.Pow((lv-0.16)/0.045, 2.0))
	lipBot := math.Exp(-math.Pow((lv-0.84)/0.045, 2.0))
	h = 0.26 + 0.34*flange + 0.14*(lipTop+lipBot) + (brush-0.5)*0.01
	ao = 0.45 + 0.55*flange
	rough = 0.32 + 0.12*(1.0-brush)
	metal = 0.88
	shade := (0.88+0.18*brush)*(0.65+0.35*flange) + 0.10*(lipTop+lipBot)

	// 16 evenly spaced raised hemispherical rivets along the centerline.
	const rivetCount = 16
	pu := u * float64(rivetCount)
	fu := pu - math.Floor(pu) - 0.5 // [-0.5, 0.5)
	// Aspect ratio of one rivet cell: (1/16) / 0.12 ~ 0.52 -> scale dx by 0.52.
	dx := fu * 0.52
	dy := lv - 0.5
	d := math.Hypot(dx, dy)
	const rivetR = 0.165
	const seatR = 0.215
	if d < seatR {
		if d < rivetR {
			rn := d / rivetR
			dome := math.Sqrt(math.Max(0, 1.0-rn*rn))
			h = 0.58 + 0.34*dome
			ao = Lerp(0.55, 1.0, dome)
			shade = 0.98 + 0.20*dome
			rough = 0.22 + 0.14*(1.0-dome)
			metal = 0.93
		} else {
			seat := Smoothstep(seatR, rivetR, d)
			h = Lerp(h, 0.42, seat*0.7)
			ao = Lerp(ao, 0.42, seat*0.8)
			shade = Lerp(shade, 0.52, seat*0.6)
		}
	}

	baseR, baseG, baseB := 0.48, 0.52, 0.57
	r = mediatexpack.Clamp01(baseR * shade)
	g = mediatexpack.Clamp01(baseG * shade)
	b = mediatexpack.Clamp01(baseB * shade)
	return r, g, b, mediatexpack.Clamp01(h), mediatexpack.Clamp01(ao), mediatexpack.Clamp01(rough), mediatexpack.Clamp01(metal)
}

func evalSciFiLouverVents(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	const baysU = 4
	pu := u * float64(baysU)
	fu := pu - math.Floor(pu)

	brush := EvalFBMAniso(u, lv, 6, 20, 3, seed^0x401)
	// Outer frame around each vent bay.
	inBayU := Smoothstep(0.07, 0.10, fu) * Smoothstep(0.93, 0.90, fu)
	inBayV := Smoothstep(0.12, 0.16, lv) * Smoothstep(0.88, 0.84, lv)
	inBay := inBayU * inBayV

	baseR, baseG, baseB := 0.40, 0.44, 0.49
	if inBay < 0.5 {
		// Solid beveled vent housing frame.
		frameBevel := stripEdgeBevel(lv, 0.08) * (1.0 - 0.5*inBay)
		h = 0.48 + 0.26*frameBevel + (brush-0.5)*0.012
		shade := (0.85 + 0.20*brush) * (0.72 + 0.28*frameBevel)
		r = mediatexpack.Clamp01(baseR * shade)
		g = mediatexpack.Clamp01(baseG * shade)
		b = mediatexpack.Clamp01(baseB * shade)
		ao = mediatexpack.Clamp01(0.55 + 0.45*frameBevel)
		rough = mediatexpack.Clamp01(0.36 + 0.12*(1.0-brush))
		metal = 0.86
		return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
	}

	// Inside vent bay: 5 angled metallic louver slats over dark occluded air gaps.
	const slatCount = 5.0
	bayV := mediatexpack.Clamp01((lv - 0.14) / 0.72)
	slatPos := bayV * slatCount
	slatFrac := slatPos - math.Floor(slatPos)
	if slatFrac < 0.28 {
		// Recessed dark air gap.
		h = 0.08
		r = baseR * 0.12
		g = baseG * 0.12
		b = baseB * 0.14
		ao = 0.12
		rough = 0.88
		metal = 0.20
		return r, g, b, h, ao, rough, metal
	}

	bladeT := (slatFrac - 0.28) / 0.72
	bladeBevel := Smoothstep(0.0, 0.12, bladeT) * Smoothstep(1.0, 0.88, bladeT)
	h = Lerp(0.24, 0.62, bladeT) * (0.88 + 0.12*bladeBevel)
	shade := (0.50 + 0.56*bladeT) * (0.88 + 0.18*brush)
	r = mediatexpack.Clamp01(baseR * shade)
	g = mediatexpack.Clamp01(baseG * shade)
	b = mediatexpack.Clamp01(baseB * shade)
	ao = mediatexpack.Clamp01(Lerp(0.26, 0.90, bladeT) * (0.70 + 0.30*inBay))
	rough = mediatexpack.Clamp01(0.36 + 0.14*(1.0-brush))
	metal = 0.84
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

func evalSciFiHazardStripe(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	wear := EvalFBMAniso(u, lv, 8, 8, 4, seed^0x501)
	scratches := EvalRidgedAniso(u, lv, 12, 12, 3, seed^0x502)

	// Top & bottom dark steel frame rails.
	railMask := Smoothstep(0.11, 0.15, lv) * Smoothstep(0.89, 0.85, lv)
	if railMask < 0.5 {
		bevel := stripEdgeBevel(lv, 0.06)
		h = 0.42 + 0.22*bevel + (wear-0.5)*0.015
		shade := (0.20 + 0.10*wear) * (0.75 + 0.25*bevel)
		return shade, shade * 1.02, shade * 1.08, mediatexpack.Clamp01(h), 0.65 + 0.35*bevel, 0.44, 0.82
	}

	// Seamless 45-degree diagonal stripes: integer multiplier 10 in U guarantees exact period 1.
	phase := u*10.0 + lv*1.15
	frac := phase - math.Floor(phase)
	blackW := Smoothstep(0.47, 0.53, frac) - Smoothstep(0.97, 1.0, frac)
	if frac < 0.03 {
		blackW = Smoothstep(0.03, 0.0, frac)
	}
	blackW = mediatexpack.Clamp01(blackW)

	// Chipped paint reveals bare metal underneath.
	chipMask := Smoothstep(0.74, 0.84, scratches*0.75+wear*0.35)
	grime := 0.86 + 0.20*wear
	yelR, yelG, yelB := 0.92*grime, 0.68*grime, 0.07*grime
	blkR, blkG, blkB := 0.10*grime, 0.105*grime, 0.115*grime

	pr := Lerp(yelR, blkR, blackW)
	pg := Lerp(yelG, blkG, blackW)
	pb := Lerp(yelB, blkB, blackW)

	metalR, metalG, metalB := 0.46*grime, 0.49*grime, 0.54*grime
	r = mediatexpack.Clamp01(Lerp(pr, metalR, chipMask))
	g = mediatexpack.Clamp01(Lerp(pg, metalG, chipMask))
	b = mediatexpack.Clamp01(Lerp(pb, metalB, chipMask))

	h = 0.54 - 0.06*chipMask + (wear-0.5)*0.012
	ao = mediatexpack.Clamp01(0.78 + 0.22*railMask)
	rough = mediatexpack.Clamp01(Lerp(Lerp(0.38, 0.48, blackW), 0.30, chipMask) + 0.10*(1.0-wear))
	metal = mediatexpack.Clamp01(Lerp(0.06, 0.82, chipMask))
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

func evalSciFiEmissiveConduit(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	const segsU = 8
	pu := u * float64(segsU)
	fu := pu - math.Floor(pu)

	brush := EvalFBMAniso(u, lv, 6, 18, 3, seed^0x601)
	centerDist := math.Abs(lv - 0.5)

	// Protective metal cross-bridges between glowing conduit segments.
	bridgeMask := 1.0 - Smoothstep(0.06, 0.12, fu)*Smoothstep(0.94, 0.88, fu)
	// Outer beveled metal housing above and below the light channel.
	channelMask := (1.0 - Smoothstep(0.18, 0.26, centerDist)) * (1.0 - bridgeMask)

	// Soft cyan spill glow onto adjacent housing bevels.
	spill := math.Exp(-math.Pow(centerDist/0.24, 2.0)) * (1.0 - 0.75*bridgeMask)

	if channelMask > 0.35 {
		// Luminous segmented cyan plasma/LED emitter core.
		core := math.Exp(-math.Pow(centerDist/0.14, 2.0))
		segFade := Smoothstep(0.08, 0.18, fu) * Smoothstep(0.92, 0.82, fu)
		glow := mediatexpack.Clamp01(core * (0.78 + 0.22*segFade))
		r = mediatexpack.Clamp01(Lerp(0.14, 0.78, glow))
		g = mediatexpack.Clamp01(Lerp(0.76, 0.98, glow))
		b = mediatexpack.Clamp01(Lerp(0.92, 1.00, glow))
		h = 0.38 + 0.16*core
		ao = 1.0
		rough = 0.18
		metal = 0.05
		return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
	}

	// Dark anodized metallic conduit housing & cross-bridges.
	bevel := stripEdgeBevel(lv, 0.12)
	h = 0.32 + 0.42*bevel + 0.10*bridgeMask + (brush-0.5)*0.012
	shade := (0.20 + 0.10*brush) * (0.72 + 0.28*bevel)
	r = mediatexpack.Clamp01(shade + 0.04*spill)
	g = mediatexpack.Clamp01(shade*1.04 + 0.22*spill)
	b = mediatexpack.Clamp01(shade*1.12 + 0.30*spill)
	ao = mediatexpack.Clamp01(0.45 + 0.55*bevel)
	rough = mediatexpack.Clamp01(0.36 + 0.14*(1.0-brush))
	metal = 0.86
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

func evalSciFiBrushedEdge(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	// Strong horizontal brushed metal grain with exact integer periodU=2.
	brush := EvalFBMAniso(u, lv, 2, 32, 3, seed^0x701)
	fineBrush := EvalFBMAniso(u, lv, 4, 48, 2, seed^0x702)

	// Chamfered 3-facet architectural metal edge profile.
	crown := stripEdgeBevel(lv, 0.22)
	groove1 := math.Exp(-math.Pow((lv-0.28)/0.025, 2.0))
	groove2 := math.Exp(-math.Pow((lv-0.72)/0.025, 2.0))
	grooves := mediatexpack.Clamp01(groove1 + groove2)

	h = 0.25 + 0.56*crown - 0.18*grooves + (brush-0.5)*0.016 + (fineBrush-0.5)*0.008
	ao = (0.50 + 0.50*crown) * (1.0 - 0.50*grooves)

	// Crisp specular highlight along chamfer ridges.
	chamferEdge := math.Exp(-math.Pow((lv-0.20)/0.04, 2.0)) + math.Exp(-math.Pow((lv-0.80)/0.04, 2.0))
	baseR, baseG, baseB := 0.56, 0.60, 0.66
	shade := (0.86+0.22*brush)*(1.0-0.45*grooves) + 0.12*chamferEdge
	r = mediatexpack.Clamp01(baseR * shade)
	g = mediatexpack.Clamp01(baseG * shade)
	b = mediatexpack.Clamp01(baseB * shade)
	rough = mediatexpack.Clamp01(0.24 + 0.14*(1.0-brush) + 0.22*grooves - 0.06*chamferEdge)
	metal = mediatexpack.Clamp01(0.92 - 0.25*grooves)
	return r, g, b, mediatexpack.Clamp01(h), mediatexpack.Clamp01(ao), rough, metal
}

// ============================================================================
// STYLE 2: MEDIEVAL
// ============================================================================

func evalMedievalStoneCornice(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	stone := EvalFBMAniso(u, lv, 8, 8, 4, seed^0x801)
	pits := EvalRidgedAniso(u, lv, 16, 16, 3, seed^0x802)

	// Stepped classical cornice molding profile along V.
	var profile float64
	switch {
	case lv < 0.24:
		// Top overhanging corona fillet.
		t := lv / 0.24
		profile = 0.78 + 0.14*math.Sin(t*math.Pi)
	case lv < 0.46:
		// Concave cyma cove recess.
		t := (lv - 0.24) / 0.22
		profile = Lerp(0.76, 0.44, Smoothstep(0.0, 1.0, t))
	case lv < 0.76:
		// Repeating carved dentil blocks (12 blocks per tile).
		const dentils = 12
		du := u * float64(dentils)
		fu := du - math.Floor(du)
		block := Smoothstep(0.10, 0.18, fu) * Smoothstep(0.90, 0.82, fu)
		dentilV := Smoothstep(0.46, 0.51, lv) * Smoothstep(0.76, 0.71, lv)
		profile = 0.34 + 0.44*block*dentilV
	default:
		// Lower stepped architrave bed molding.
		t := (lv - 0.76) / 0.24
		profile = 0.56 - 0.26*Smoothstep(0.4, 1.0, t)
	}

	h = mediatexpack.Clamp01(profile + (stone-0.5)*0.07 - Smoothstep(0.75, 0.95, pits)*0.05)
	ao = mediatexpack.Clamp01(0.35 + 0.65*profile)

	baseR, baseG, baseB := 0.62, 0.59, 0.53
	shade := (0.78 + 0.32*stone) * (0.65 + 0.35*profile)
	r = mediatexpack.Clamp01(baseR * shade)
	g = mediatexpack.Clamp01(baseG * shade)
	b = mediatexpack.Clamp01(baseB * shade)
	rough = mediatexpack.Clamp01(0.76 + 0.18*(1.0-stone))
	metal = 0.0
	return r, g, b, h, ao, rough, metal
}

func evalMedievalAshlarBrick(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	const (
		rows    = 2
		blocksU = 4
	)
	rv := lv * float64(rows)
	rowIdx := int(math.Floor(rv))
	if rowIdx >= rows {
		rowIdx = rows - 1
	}
	fv := rv - float64(rowIdx) // [0, 1) within brick course

	// Running-bond stagger: odd row shifted by 0.5 block (exact period 1 in U).
	uShift := u + 0.5*float64(rowIdx&1)/float64(blocksU)
	uShift = uShift - math.Floor(uShift)
	bu := uShift * float64(blocksU)
	colIdx := ModPos(int(math.Floor(bu)), blocksU)
	fu := bu - math.Floor(bu)

	stone := EvalFBMAniso(u, lv, 10, 10, 4, seed^0x901)
	chisel := EvalFBMAniso(u, lv, 16, 6, 3, seed^0x902)

	// Mortar joint mask with slight organic edge wobble.
	wobble := (stone - 0.5) * 0.025
	mortarU := Smoothstep(0.028, 0.068, fu+wobble) * Smoothstep(0.972, 0.932, fu-wobble)
	mortarV := Smoothstep(0.045, 0.105, fv+wobble) * Smoothstep(0.955, 0.895, fv-wobble)
	brickMask := mortarU * mortarV

	// Per-block deterministic shade & slight height offset.
	blkHash := HashFloat(uint64(colIdx), uint64(rowIdx)*17+3, seed)
	blkWarm := HashFloat(uint64(colIdx), uint64(rowIdx)*31+7, seed)
	blkHeight := 0.62 + 0.16*blkHash

	h = Lerp(0.16, blkHeight+(stone-0.5)*0.09+(chisel-0.5)*0.04, brickMask)
	ao = mediatexpack.Clamp01(Lerp(0.24, 0.85+0.15*stone, brickMask))

	brickR := (0.50 + 0.10*blkWarm) * (0.80 + 0.28*stone)
	brickG := (0.48 + 0.08*blkHash) * (0.80 + 0.28*stone)
	brickB := (0.44 + 0.06*(1.0-blkWarm)) * (0.80 + 0.28*stone)
	mortarR, mortarG, mortarB := 0.24*(0.85+0.3*stone), 0.23*(0.85+0.3*stone), 0.21*(0.85+0.3*stone)

	r = mediatexpack.Clamp01(Lerp(mortarR, brickR, brickMask))
	g = mediatexpack.Clamp01(Lerp(mortarG, brickG, brickMask))
	b = mediatexpack.Clamp01(Lerp(mortarB, brickB, brickMask))
	rough = mediatexpack.Clamp01(Lerp(0.94, 0.74+0.18*(1.0-stone), brickMask))
	metal = 0.0
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

func evalMedievalTimberBeam(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	// Longitudinal wood grain stretched strongly along U (periodU=2, periodV=20).
	warp := EvalFBMAniso(u, lv, 2, 6, 3, seed^0xa01)
	rings := 0.5 + 0.5*math.Sin(2.0*math.Pi*(lv*7.0+(warp-0.5)*1.8))
	fibers := EvalFBMAniso(u, lv, 4, 28, 3, seed^0xa02)
	checks := EvalRidgedAniso(u, lv, 3, 18, 3, seed^0xa03)

	crack := Smoothstep(0.84, 0.95, checks)
	bevel := stripEdgeBevel(lv, 0.10)

	grain := rings*0.55 + fibers*0.45
	h = 0.24 + 0.52*bevel + (grain-0.5)*0.08 - crack*0.24
	ao = mediatexpack.Clamp01((0.40 + 0.60*bevel) * (1.0 - 0.65*crack))

	darkR, darkG, darkB := 0.22, 0.14, 0.08
	lightR, lightG, lightB := 0.42, 0.28, 0.16
	r = mediatexpack.Clamp01(Lerp(darkR, lightR, grain) * (1.0 - 0.55*crack) * (0.72 + 0.28*bevel))
	g = mediatexpack.Clamp01(Lerp(darkG, lightG, grain) * (1.0 - 0.55*crack) * (0.72 + 0.28*bevel))
	b = mediatexpack.Clamp01(Lerp(darkB, lightB, grain) * (1.0 - 0.55*crack) * (0.72 + 0.28*bevel))
	rough = mediatexpack.Clamp01(0.68 + 0.20*(1.0-grain) + 0.12*crack)
	metal = 0.0
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

func evalMedievalIronBand(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	hammer := EvalFBMAniso(u, lv, 10, 10, 4, seed^0xb01)
	patina := EvalFBMAniso(u, lv, 6, 6, 3, seed^0xb02)
	bevel := stripEdgeBevel(lv, 0.14)

	h = 0.26 + 0.42*bevel + (hammer-0.5)*0.06
	ao = 0.42 + 0.58*bevel
	rough = 0.44 + 0.24*(1.0-hammer) + 0.12*patina
	metal = 0.86
	shade := (0.78 + 0.30*hammer) * (0.68 + 0.32*bevel)

	// 12 forged pyramid-domed iron studs along the strap centerline.
	const studCount = 12
	pu := u * float64(studCount)
	fu := pu - math.Floor(pu) - 0.5
	dx := fu * 0.68
	dy := lv - 0.5
	dCheb := math.Max(math.Abs(dx), math.Abs(dy))
	dEuc := math.Hypot(dx, dy)
	d := Lerp(dEuc, dCheb, 0.45) // hammered square-rounded stud head
	const studR = 0.18
	if d < studR*1.25 {
		if d < studR {
			t := 1.0 - d/studR
			h = 0.58 + 0.34*math.Pow(t, 0.72) + (hammer-0.5)*0.02
			ao = Lerp(0.50, 1.0, t)
			shade = 0.92 + 0.26*t
			rough = 0.32 + 0.18*(1.0-t)
			metal = 0.90
		} else {
			seat := Smoothstep(studR*1.25, studR, d)
			h = Lerp(h, 0.36, seat*0.7)
			ao = Lerp(ao, 0.38, seat*0.8)
		}
	}

	// Dark wrought iron with subtle warm oxide tint in patina pockets.
	r = mediatexpack.Clamp01(0.24*shade + 0.08*patina*Smoothstep(0.55, 0.85, patina))
	g = mediatexpack.Clamp01(0.24*shade + 0.04*patina*Smoothstep(0.55, 0.85, patina))
	b = mediatexpack.Clamp01(0.26 * shade)
	return r, g, b, mediatexpack.Clamp01(h), mediatexpack.Clamp01(ao), mediatexpack.Clamp01(rough), mediatexpack.Clamp01(metal)
}

func evalMedievalCobblestone(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	const (
		rows    = 2
		stonesU = 8
	)
	rv := lv * float64(rows)
	rowIdx := int(math.Floor(rv))
	if rowIdx >= rows {
		rowIdx = rows - 1
	}
	fv := rv - float64(rowIdx)

	uShift := u + 0.5*float64(rowIdx&1)/float64(stonesU)
	uShift = uShift - math.Floor(uShift)
	su := uShift * float64(stonesU)
	colIdx := ModPos(int(math.Floor(su)), stonesU)
	fu := su - math.Floor(su)

	grit := EvalFBMAniso(u, lv, 12, 12, 4, seed^0xc01)
	// Rounded pillow-domed cobble shape inside each cell.
	cx := (fu - 0.5) * 2.0
	cy := (fv - 0.5) * 2.0
	// Slightly rounded rectangle distance for worn stone setts.
	d := sdRoundedBox(cx, cy, 0.82, 0.78, 0.36) + (grit-0.5)*0.12
	cobbleMask := 1.0 - Smoothstep(-0.08, 0.08, d)
	dome := mediatexpack.Clamp01(-d / 0.82)
	dome = math.Sqrt(dome)

	hVal := HashFloat(uint64(colIdx), uint64(rowIdx)*23+5, seed)
	warmVal := HashFloat(uint64(colIdx), uint64(rowIdx)*41+9, seed)

	h = Lerp(0.12, 0.34+0.50*dome+(grit-0.5)*0.06, cobbleMask)
	ao = mediatexpack.Clamp01(Lerp(0.18, 0.55+0.45*dome, cobbleMask))

	cobR := (0.42 + 0.14*warmVal) * (0.78 + 0.30*grit) * (0.80 + 0.25*dome)
	cobG := (0.40 + 0.12*hVal) * (0.78 + 0.30*grit) * (0.80 + 0.25*dome)
	cobB := (0.37 + 0.10*(1.0-warmVal)) * (0.78 + 0.30*grit) * (0.80 + 0.25*dome)
	dirtR, dirtG, dirtB := 0.20*(0.8+0.4*grit), 0.18*(0.8+0.4*grit), 0.15*(0.8+0.4*grit)

	r = mediatexpack.Clamp01(Lerp(dirtR, cobR, cobbleMask))
	g = mediatexpack.Clamp01(Lerp(dirtG, cobG, cobbleMask))
	b = mediatexpack.Clamp01(Lerp(dirtB, cobB, cobbleMask))
	rough = mediatexpack.Clamp01(Lerp(0.95, 0.58+0.26*(1.0-dome), cobbleMask))
	metal = 0.0
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

func evalMedievalDecorativeFrieze(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	stone := EvalFBMAniso(u, lv, 10, 10, 4, seed^0xd01)
	const motifsU = 8
	pu := u * float64(motifsU)
	fu := pu - math.Floor(pu)

	// Top & bottom carved beaded fillet rails.
	topRail := Smoothstep(0.16, 0.10, lv) * Smoothstep(0.0, 0.06, lv)
	botRail := Smoothstep(0.84, 0.90, lv) * Smoothstep(1.0, 0.94, lv)
	rails := math.Max(topRail, botRail)

	// Repeating carved Gothic pointed arch + central rosette medallion inside [0.18, 0.82].
	ax := (fu - 0.5) * 2.0
	ay := (lv - 0.5) / 0.32 // [-1, 1] inside frieze channel
	archR := math.Hypot(ax*0.85, ay+0.35)
	archRing := math.Exp(-math.Pow((archR-0.82)/0.14, 2.0)) * Smoothstep(1.05, 0.75, math.Abs(ay))
	rosetteR := math.Hypot(ax, ay)
	rosette := math.Exp(-math.Pow((rosetteR-0.28)/0.13, 2.0)) + math.Exp(-math.Pow(rosetteR/0.14, 2.0))*0.9
	rosette = mediatexpack.Clamp01(rosette) * Smoothstep(0.95, 0.75, math.Abs(ay))

	relief := mediatexpack.Clamp01(math.Max(rails, math.Max(archRing, rosette)))
	h = 0.24 + 0.56*relief + (stone-0.5)*0.06
	ao = mediatexpack.Clamp01(0.32 + 0.68*relief)

	baseR, baseG, baseB := 0.58, 0.54, 0.47
	shade := (0.76 + 0.30*stone) * (0.62 + 0.42*relief)
	r = mediatexpack.Clamp01(baseR * shade)
	g = mediatexpack.Clamp01(baseG * shade)
	b = mediatexpack.Clamp01(baseB * shade)
	rough = mediatexpack.Clamp01(0.78 + 0.16*(1.0-stone) - 0.08*relief)
	metal = 0.0
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

// ============================================================================
// STYLE 3: INDUSTRIAL
// ============================================================================

func evalIndustrialCorrugatedMetal(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	// 24 vertical corrugation ribs per U tile (exact integer period).
	wave := 0.5 + 0.5*math.Sin(u*2.0*math.Pi*24.0)
	// Slightly flattened trapezoidal corrugation profile.
	rib := Smoothstep(0.12, 0.88, wave)

	spangle := EvalFBMAniso(u, lv, 12, 12, 4, seed^0xe01)
	rustNoise := EvalFBMAniso(u, lv, 6, 10, 4, seed^0xe02)

	// Rust accumulates near top/bottom lap seams.
	edgeProx := 1.0 - stripEdgeBevel(lv, 0.24)
	rustMask := Smoothstep(0.56, 0.74, rustNoise*0.75+edgeProx*0.45)

	h = 0.22 + 0.58*rib + (spangle-0.5)*0.025 - rustMask*0.03
	ao = mediatexpack.Clamp01(0.45 + 0.55*rib)

	galvR, galvG, galvB := 0.52*(0.84+0.26*spangle), 0.55*(0.84+0.26*spangle), 0.59*(0.84+0.26*spangle)
	rustR, rustG, rustB := 0.42*(0.80+0.30*rustNoise), 0.20*(0.80+0.30*rustNoise), 0.10*(0.80+0.30*rustNoise)

	r = mediatexpack.Clamp01(Lerp(galvR, rustR, rustMask) * (0.78 + 0.22*rib))
	g = mediatexpack.Clamp01(Lerp(galvG, rustG, rustMask) * (0.78 + 0.22*rib))
	b = mediatexpack.Clamp01(Lerp(galvB, rustB, rustMask) * (0.78 + 0.22*rib))
	rough = mediatexpack.Clamp01(Lerp(0.34+0.18*(1.0-spangle), 0.88, rustMask))
	metal = mediatexpack.Clamp01(Lerp(0.84, 0.10, rustMask))
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

func evalIndustrialDiamondTreadplate(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	const (
		colsU = 16
		rowsV = 4
	)
	gu := u * float64(colsU)
	gv := lv * float64(rowsV)
	cu := ModPos(int(math.Floor(gu)), colsU)
	cv := int(math.Floor(gv))
	fu := (gu - math.Floor(gu)) - 0.5 // [-0.5, 0.5)
	fv := (gv - math.Floor(gv)) - 0.5 // [-0.5, 0.5)

	// Alternate lug orientation by +45 / -45 degrees on a checkerboard parity.
	// colsU=16 is even, so (cu+cv)&1 wraps seamlessly across u=0 / u=1!
	var rx, ry float64
	const invSqrt2 = 0.7071067811865476
	if (cu+cv)&1 == 0 {
		rx = (fu + fv) * invSqrt2
		ry = (-fu + fv) * invSqrt2
	} else {
		rx = (fu - fv) * invSqrt2
		ry = (fu + fv) * invSqrt2
	}

	// Elongated diamond/lozenge tread lug.
	dLug := math.Hypot(rx/0.34, ry/0.11)
	lug := 1.0 - Smoothstep(0.65, 1.05, dLug)

	grime := EvalFBMAniso(u, lv, 8, 8, 4, seed^0xf01)
	bevel := stripEdgeBevel(lv, 0.06)

	h = (0.30 + 0.08*bevel) + 0.48*lug + (grime-0.5)*0.02
	ao = mediatexpack.Clamp01(0.62 + 0.38*lug)

	baseR, baseG, baseB := 0.42, 0.45, 0.49
	shade := (0.76 + 0.24*grime) * (0.85 + 0.28*lug)
	r = mediatexpack.Clamp01(baseR * shade)
	g = mediatexpack.Clamp01(baseG * shade)
	b = mediatexpack.Clamp01(baseB * shade)
	rough = mediatexpack.Clamp01(Lerp(0.46+0.18*(1.0-grime), 0.24, lug))
	metal = mediatexpack.Clamp01(Lerp(0.82, 0.92, lug))
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

func evalIndustrialConcreteCurb(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	const slabsU = 4
	pu := u * float64(slabsU)
	fu := pu - math.Floor(pu)

	agg := EvalFBMAniso(u, lv, 12, 12, 4, seed^0x1101)
	fine := EvalFBMAniso(u, lv, 28, 28, 3, seed^0x1102)
	pits := EvalRidgedAniso(u, lv, 16, 16, 3, seed^0x1103)

	// Expansion joint every 1/4 tile + chamfered top/bottom nosing.
	joint := Smoothstep(0.012, 0.032, fu) * Smoothstep(0.988, 0.968, fu)
	nosing := stripEdgeBevel(lv, 0.14)
	curb := joint * nosing

	// Subtle bottom splash grime darkening near lv -> 1.
	baseGrime := Smoothstep(0.65, 1.0, lv) * 0.22
	pitting := Smoothstep(0.78, 0.94, pits) * 0.08

	h = 0.18 + 0.56*curb + (agg-0.5)*0.07 + (fine-0.5)*0.03 - pitting
	ao = mediatexpack.Clamp01((0.35 + 0.65*curb) * (1.0 - 0.35*pitting))

	baseR, baseG, baseB := 0.55, 0.54, 0.51
	shade := (0.82 + 0.24*agg + 0.08*fine) * (0.72 + 0.28*curb) * (1.0 - baseGrime)
	r = mediatexpack.Clamp01(baseR * shade)
	g = mediatexpack.Clamp01(baseG * shade)
	b = mediatexpack.Clamp01(baseB * shade)
	rough = mediatexpack.Clamp01(0.82 + 0.14*(1.0-agg) + 0.08*pitting)
	metal = 0.0
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

func evalIndustrialIBeamFlange(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	grime := EvalFBMAniso(u, lv, 8, 12, 3, seed^0x1201)

	// Thick top and bottom structural flanges enclosing a recessed central web.
	inTopFlange := Smoothstep(0.24, 0.18, lv) * Smoothstep(0.0, 0.05, lv)
	inBotFlange := Smoothstep(0.76, 0.82, lv) * Smoothstep(1.0, 0.95, lv)
	flange := math.Max(inTopFlange, inBotFlange)

	h = 0.28 + 0.44*flange + (grime-0.5)*0.02
	ao = 0.52 + 0.48*flange
	rough = 0.42 + 0.16*(1.0-grime)
	metal = 0.84
	shade := (0.82 + 0.24*grime) * (0.74 + 0.26*flange)

	// Vertical splice plate seam every 1/4 tile.
	const baysU = 4
	pu := u * float64(baysU)
	fu := pu - math.Floor(pu)
	seamDist := math.Min(fu, 1.0-fu)
	if seamDist < 0.025 {
		seam := 1.0 - Smoothstep(0.008, 0.025, seamDist)
		h -= seam * 0.16
		ao *= 1.0 - 0.55*seam
		shade *= 1.0 - 0.45*seam
	}

	// 8 pairs of hex-head structural bolts along the recessed web.
	const boltCols = 8
	bu := u * float64(boltCols)
	bfu := bu - math.Floor(bu) - 0.5
	for _, by := range []float64{0.37, 0.63} {
		dx := bfu * 0.78
		dy := lv - by
		// Hexagonal SDF approximation.
		ax, ay := math.Abs(dx), math.Abs(dy)
		dHex := math.Max(ax*0.8660254+ay*0.5, ay)
		const boltR = 0.072
		if dHex < boltR*1.35 {
			if dHex < boltR {
				bevel := Smoothstep(boltR, boltR*0.65, dHex)
				h = 0.52 + 0.26*bevel
				ao = Lerp(0.55, 1.0, bevel)
				shade = 0.96 + 0.16*bevel
				rough = 0.30
				metal = 0.92
			} else {
				washer := Smoothstep(boltR*1.35, boltR, dHex)
				h = Lerp(h, 0.42, washer*0.7)
				ao *= Lerp(1.0, 0.50, washer)
			}
		}
	}

	baseR, baseG, baseB := 0.33, 0.38, 0.44
	r = mediatexpack.Clamp01(baseR * shade)
	g = mediatexpack.Clamp01(baseG * shade)
	b = mediatexpack.Clamp01(baseB * shade)
	return r, g, b, mediatexpack.Clamp01(h), mediatexpack.Clamp01(ao), mediatexpack.Clamp01(rough), mediatexpack.Clamp01(metal)
}

func evalIndustrialRustedTrim(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	rust := EvalFBMAniso(u, lv, 8, 8, 4, seed^0x1301)
	flake := EvalRidgedAniso(u, lv, 14, 14, 3, seed^0x1302)
	bevel := stripEdgeBevel(lv, 0.16)

	rustMask := Smoothstep(0.42, 0.66, rust*0.72+flake*0.38)
	h = 0.24 + 0.48*bevel - rustMask*0.08*(0.5+0.5*flake) + (rust-0.5)*0.03
	ao = mediatexpack.Clamp01((0.46 + 0.54*bevel) * (1.0 - 0.22*rustMask*flake))

	steelR, steelG, steelB := 0.30*(0.85+0.25*rust), 0.33*(0.85+0.25*rust), 0.36*(0.85+0.25*rust)
	oxideR, oxideG, oxideB := 0.46*(0.76+0.34*flake), 0.21*(0.76+0.34*flake), 0.09*(0.76+0.34*flake)

	r = mediatexpack.Clamp01(Lerp(steelR, oxideR, rustMask) * (0.72 + 0.28*bevel))
	g = mediatexpack.Clamp01(Lerp(steelG, oxideG, rustMask) * (0.72 + 0.28*bevel))
	b = mediatexpack.Clamp01(Lerp(steelB, oxideB, rustMask) * (0.72 + 0.28*bevel))
	rough = mediatexpack.Clamp01(Lerp(0.36, 0.90, rustMask))
	metal = mediatexpack.Clamp01(Lerp(0.86, 0.08, rustMask))
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

func evalIndustrialCautionChevron(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	wear := EvalFBMAniso(u, lv, 8, 8, 4, seed^0x1401)

	// Dark rubberized steel bumper rails top and bottom.
	railMask := Smoothstep(0.12, 0.16, lv) * Smoothstep(0.88, 0.84, lv)
	if railMask < 0.5 {
		bevel := stripEdgeBevel(lv, 0.06)
		h = 0.44 + 0.26*bevel + (wear-0.5)*0.015
		s := (0.16 + 0.08*wear) * (0.75 + 0.25*bevel)
		return s, s, s * 1.04, mediatexpack.Clamp01(h), 0.62 + 0.38*bevel, 0.62, 0.30
	}

	// Seamless horizontal V-chevron pattern: integer U period 8, mirrored symmetrically around lv=0.5.
	phase := u*8.0 + math.Abs(lv-0.5)*2.0
	frac := phase - math.Floor(phase)
	blackW := Smoothstep(0.46, 0.54, frac) - Smoothstep(0.96, 1.0, frac)
	if frac < 0.04 {
		blackW = Smoothstep(0.04, 0.0, frac)
	}
	blackW = mediatexpack.Clamp01(blackW)

	grime := 0.84 + 0.22*wear
	ambR, ambG, ambB := 0.90*grime, 0.62*grime, 0.06*grime
	blkR, blkG, blkB := 0.11*grime, 0.11*grime, 0.12*grime

	r = mediatexpack.Clamp01(Lerp(ambR, blkR, blackW))
	g = mediatexpack.Clamp01(Lerp(ambG, blkG, blackW))
	b = mediatexpack.Clamp01(Lerp(ambB, blkB, blackW))
	h = 0.50 + 0.04*railMask + (wear-0.5)*0.02
	ao = mediatexpack.Clamp01(0.75 + 0.25*railMask)
	rough = mediatexpack.Clamp01(0.42 + 0.18*(1.0-wear))
	metal = 0.05
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

// ============================================================================
// STYLE 4: WOOD
// ============================================================================

func evalWoodPlankSiding(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	const (
		planksV = 3
		jointsU = 2
	)
	pv := lv * float64(planksV)
	plankIdx := int(math.Floor(pv))
	if plankIdx >= planksV {
		plankIdx = planksV - 1
	}
	fv := pv - float64(plankIdx) // [0, 1) within one horizontal plank

	// Stagger vertical butt joints per plank row (exact period 1 in U).
	uShift := u + float64(plankIdx)*0.375
	uShift = uShift - math.Floor(uShift)
	ju := uShift * float64(jointsU)
	segIdx := ModPos(int(math.Floor(ju)), jointsU)
	fu := ju - math.Floor(ju)

	// Overlapping clapboard/lap bevel + vertical butt joint seam.
	jointMask := Smoothstep(0.008, 0.022, fu) * Smoothstep(0.992, 0.978, fu)
	grooveV := Smoothstep(0.03, 0.10, fv) * Smoothstep(0.98, 0.92, fv)
	plankMask := jointMask * grooveV

	warp := EvalFBMAniso(u, lv, 2, 8, 3, seed^0x1501+uint64(plankIdx)*19)
	rings := 0.5 + 0.5*math.Sin(2.0*math.Pi*(fv*3.0+(warp-0.5)*1.4))
	fibers := EvalFBMAniso(u, lv, 4, 32, 3, seed^0x1502)
	grain := rings*0.52 + fibers*0.48

	toneHash := HashFloat(uint64(segIdx), uint64(plankIdx)*13+1, seed)
	// Lap profile slopes outward toward the bottom of each plank.
	lapSlope := Lerp(0.46, 0.74, fv)
	h = Lerp(0.16, lapSlope+(grain-0.5)*0.05, plankMask)
	ao = mediatexpack.Clamp01(Lerp(0.22, 0.72+0.28*fv, plankMask))

	baseR := (0.48 + 0.10*toneHash) * (0.78 + 0.30*grain)
	baseG := (0.31 + 0.07*toneHash) * (0.78 + 0.30*grain)
	baseB := (0.17 + 0.04*toneHash) * (0.78 + 0.30*grain)
	r = mediatexpack.Clamp01(baseR * Lerp(0.32, 1.0, plankMask))
	g = mediatexpack.Clamp01(baseG * Lerp(0.32, 1.0, plankMask))
	b = mediatexpack.Clamp01(baseB * Lerp(0.32, 1.0, plankMask))
	rough = mediatexpack.Clamp01(0.58 + 0.22*(1.0-grain) + 0.15*(1.0-plankMask))
	metal = 0.0
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

func evalWoodTongueGroove(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	const stripsV = 4
	pv := lv * float64(stripsV)
	idx := int(math.Floor(pv))
	if idx >= stripsV {
		idx = stripsV - 1
	}
	fv := pv - float64(idx)

	// Crisp V-groove chamfer between tongue-and-groove boards + subtle decorative center bead.
	vChamfer := Smoothstep(0.02, 0.14, fv) * Smoothstep(0.98, 0.86, fv)
	centerBead := math.Exp(-math.Pow((fv-0.5)/0.14, 2.0)) * 0.08

	fibers := EvalFBMAniso(u, lv, 3, 28, 3, seed^0x1601)
	warp := EvalFBMAniso(u, lv, 2, 6, 3, seed^0x1602)
	rings := 0.5 + 0.5*math.Sin(2.0*math.Pi*(lv*10.0+(warp-0.5)*1.2))
	grain := rings*0.45 + fibers*0.55

	tone := 0.90 + 0.18*HashFloat(uint64(idx), 4, seed)
	h = 0.20 + 0.54*vChamfer + centerBead + (grain-0.5)*0.035
	ao = mediatexpack.Clamp01(0.30 + 0.70*vChamfer)

	r = mediatexpack.Clamp01(0.58 * tone * (0.80 + 0.26*grain) * (0.58 + 0.42*vChamfer))
	g = mediatexpack.Clamp01(0.41 * tone * (0.80 + 0.26*grain) * (0.58 + 0.42*vChamfer))
	b = mediatexpack.Clamp01(0.23 * tone * (0.80 + 0.26*grain) * (0.58 + 0.42*vChamfer))
	rough = mediatexpack.Clamp01(0.42 + 0.18*(1.0-grain) + 0.20*(1.0-vChamfer))
	metal = 0.0
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

func evalWoodCarvedBaseboard(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	fibers := EvalFBMAniso(u, lv, 3, 24, 3, seed^0x1701)
	// Classical ogee baseboard profile along V: top cap -> cove -> torus bead -> tall lower plinth.
	var profile float64
	switch {
	case lv < 0.16:
		t := lv / 0.16
		profile = 0.40 + 0.34*math.Sin(t*math.Pi*0.75)
	case lv < 0.34:
		t := (lv - 0.16) / 0.18
		profile = Lerp(0.64, 0.34, Smoothstep(0.0, 1.0, t))
	case lv < 0.52:
		t := (lv - 0.34) / 0.18
		profile = 0.38 + 0.42*math.Sin(t*math.Pi)
	default:
		// Flat lower plinth with subtle bottom shadow bevel.
		t := (lv - 0.52) / 0.48
		profile = 0.72 * Smoothstep(1.0, 0.88, t)
	}

	h = mediatexpack.Clamp01(profile + (fibers-0.5)*0.03)
	ao = mediatexpack.Clamp01(0.38 + 0.62*profile)

	// Rich stained walnut baseboard.
	shade := (0.76 + 0.28*fibers) * (0.68 + 0.36*profile)
	r = mediatexpack.Clamp01(0.36 * shade)
	g = mediatexpack.Clamp01(0.22 * shade)
	b = mediatexpack.Clamp01(0.13 * shade)
	rough = mediatexpack.Clamp01(0.44 + 0.16*(1.0-fibers))
	metal = 0.0
	return r, g, b, h, ao, rough, metal
}

func evalWoodWeatheredBeam(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	fibers := EvalFBMAniso(u, lv, 3, 28, 4, seed^0x1801)
	fissures := EvalRidgedAniso(u, lv, 4, 24, 3, seed^0x1802)
	bleach := EvalFBMAniso(u, lv, 6, 8, 3, seed^0x1803)

	crack := Smoothstep(0.76, 0.93, fissures)
	bevel := stripEdgeBevel(lv, 0.11)

	h = 0.22 + 0.54*bevel + (fibers-0.5)*0.09 - crack*0.28
	ao = mediatexpack.Clamp01((0.36 + 0.64*bevel) * (1.0 - 0.62*crack))

	// Sun-bleached silvered barnwood blending warm brown inner grain with gray weathered surface.
	warmR, warmG, warmB := 0.38, 0.30, 0.22
	silverR, silverG, silverB := 0.52, 0.50, 0.47
	w := mediatexpack.Clamp01(0.35 + 0.50*bleach)
	r = mediatexpack.Clamp01(Lerp(warmR, silverR, w) * (0.74 + 0.30*fibers) * (1.0 - 0.52*crack))
	g = mediatexpack.Clamp01(Lerp(warmG, silverG, w) * (0.74 + 0.30*fibers) * (1.0 - 0.52*crack))
	b = mediatexpack.Clamp01(Lerp(warmB, silverB, w) * (0.74 + 0.30*fibers) * (1.0 - 0.52*crack))
	rough = mediatexpack.Clamp01(0.76 + 0.18*(1.0-fibers) + 0.06*crack)
	metal = 0.0
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

func evalWoodEndGrainTrim(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	const blocksU = 8
	pu := u * float64(blocksU)
	blkIdx := ModPos(int(math.Floor(pu)), blocksU)
	fu := pu - math.Floor(pu)

	// Tight mitered joints between end-grain wood blocks.
	jointU := Smoothstep(0.02, 0.07, fu) * Smoothstep(0.98, 0.93, fu)
	jointV := stripEdgeBevel(lv, 0.09)
	blockMask := jointU * jointV

	// Off-center pith per block for authentic annual growth rings.
	pithX := 0.25 + 0.50*HashFloat(uint64(blkIdx), 11, seed)
	pithY := 0.25 + 0.50*HashFloat(uint64(blkIdx), 12, seed)
	dx := fu - pithX
	dy := lv - pithY
	rad := math.Hypot(dx, dy)
	ang := math.Atan2(dy, dx)

	warp := EvalFBMAniso(u, lv, 8, 8, 3, seed^0x1901)
	rings := 0.5 + 0.5*math.Sin(2.0*math.Pi*(rad*7.5+(warp-0.5)*0.65))
	rays := 0.5 + 0.5*math.Sin(ang*18.0)

	grain := rings*0.78 + rays*0.22
	tone := 0.88 + 0.22*HashFloat(uint64(blkIdx), 13, seed)

	h = Lerp(0.18, 0.56+(grain-0.5)*0.08, blockMask)
	ao = mediatexpack.Clamp01(Lerp(0.28, 0.84+0.16*grain, blockMask))

	r = mediatexpack.Clamp01(0.56 * tone * (0.72 + 0.34*grain) * Lerp(0.40, 1.0, blockMask))
	g = mediatexpack.Clamp01(0.39 * tone * (0.72 + 0.34*grain) * Lerp(0.40, 1.0, blockMask))
	b = mediatexpack.Clamp01(0.22 * tone * (0.72 + 0.34*grain) * Lerp(0.40, 1.0, blockMask))
	rough = mediatexpack.Clamp01(0.66 + 0.20*(1.0-grain))
	metal = 0.0
	return r, g, b, mediatexpack.Clamp01(h), ao, rough, metal
}

func evalWoodNailRail(u, lv float64, seed uint64) (r, g, b, h, ao, rough, metal float64) {
	fibers := EvalFBMAniso(u, lv, 3, 24, 3, seed^0x1a01)
	bevel := stripEdgeBevel(lv, 0.14)

	// Decorative milled shadow groove along upper and lower thirds.
	groove := math.Exp(-math.Pow((lv-0.24)/0.032, 2.0)) + math.Exp(-math.Pow((lv-0.76)/0.032, 2.0))
	groove = mediatexpack.Clamp01(groove)

	h = 0.26 + 0.44*bevel - 0.14*groove + (fibers-0.5)*0.04
	ao = (0.45 + 0.55*bevel) * (1.0 - 0.48*groove)
	rough = 0.56 + 0.18*(1.0-fibers)
	metal = 0.0

	woodShade := (0.78 + 0.28*fibers) * (0.72 + 0.28*bevel) * (1.0 - 0.42*groove)
	r = mediatexpack.Clamp01(0.44 * woodShade)
	g = mediatexpack.Clamp01(0.28 * woodShade)
	b = mediatexpack.Clamp01(0.15 * woodShade)

	// 12 forged iron nail heads driven along the rail centerline.
	const nailCount = 12
	pu := u * float64(nailCount)
	fu := pu - math.Floor(pu) - 0.5
	dx := fu * 0.68
	dy := lv - 0.5
	d := math.Hypot(dx, dy)
	const nailR = 0.135
	const dimpleR = 0.19
	if d < dimpleR {
		if d < nailR {
			rn := d / nailR
			dome := math.Sqrt(math.Max(0, 1.0-rn*rn))
			h = 0.56 + 0.28*dome
			ao = Lerp(0.48, 1.0, dome)
			shade := 0.22 + 0.14*dome
			r, g, b = shade, shade, shade*1.06
			rough = 0.36 + 0.14*(1.0-dome)
			metal = 0.86
		} else {
			dimple := Smoothstep(dimpleR, nailR, d)
			h = Lerp(h, 0.38, dimple*0.7)
			ao *= Lerp(1.0, 0.42, dimple)
		}
	}

	return r, g, b, mediatexpack.Clamp01(h), mediatexpack.Clamp01(ao), mediatexpack.Clamp01(rough), mediatexpack.Clamp01(metal)
}
