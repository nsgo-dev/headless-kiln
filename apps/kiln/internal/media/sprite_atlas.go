package media

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/draw"
	"math"
	"slices"
	"strings"
)

const (
	DefaultSpriteAtlasMaxSize = 2048
	MinSpriteAtlasMaxSize     = 16
	MaxSpriteAtlasMaxSize     = 8192
	DefaultSpriteAtlasPad     = 2
	DefaultSpriteAtlasExtrude = 1
)

// Supported sprite-sheet atlas metadata export formats.
const (
	SpriteAtlasFormatJSON   = "json"
	SpriteAtlasFormatPhaser = "phaser"
	SpriteAtlasFormatGodot  = "godot"
	SpriteAtlasFormatUnity  = "unity"
)

// ParseSpriteAtlasFormat validates and normalizes a sprite atlas metadata format name.
func ParseSpriteAtlasFormat(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", SpriteAtlasFormatJSON:
		return SpriteAtlasFormatJSON, nil
	case SpriteAtlasFormatPhaser:
		return SpriteAtlasFormatPhaser, nil
	case SpriteAtlasFormatGodot:
		return SpriteAtlasFormatGodot, nil
	case SpriteAtlasFormatUnity:
		return SpriteAtlasFormatUnity, nil
	default:
		return "", fmt.Errorf("unknown atlas format %q (want json, phaser, godot or unity)", raw)
	}
}

// SpriteAtlasInput is one named source sprite image to pack into a 2D texture atlas.
type SpriteAtlasInput struct {
	Name  string
	Image image.Image
}

// SpriteAtlasOptions configures 2D MaxRects sprite-sheet atlas packing.
type SpriteAtlasOptions struct {
	MaxSize int  // maximum atlas width and height in pixels (0 defaults to DefaultSpriteAtlasMaxSize)
	Pad     int  // transparent padding gutter in pixels between packed sprites (>= 0)
	Extrude int  // edge-bleed pixel duplication around each sprite (>= 0)
	Trim    bool // tightly crop transparent alpha borders while preserving original pivot offsets
	Pow2    bool // round atlas width and height to minimal power of two
}

// DefaultSpriteAtlasOptions returns the standard sprite-sheet packing defaults.
func DefaultSpriteAtlasOptions() SpriteAtlasOptions {
	return SpriteAtlasOptions{
		MaxSize: DefaultSpriteAtlasMaxSize,
		Pad:     DefaultSpriteAtlasPad,
		Extrude: DefaultSpriteAtlasExtrude,
		Trim:    true,
		Pow2:    true,
	}
}

// SpriteRect is a pixel rectangle with top-left origin.
type SpriteRect struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

// SpriteSize is a 2D pixel extent.
type SpriteSize struct {
	W int `json:"w"`
	H int `json:"h"`
}

// SpriteAtlasEntry records one packed sprite's placement, trim offsets and normalized UVs.
type SpriteAtlasEntry struct {
	Name             string     `json:"name"`
	Frame            SpriteRect `json:"frame"`
	Trimmed          bool       `json:"trimmed"`
	SpriteSourceSize SpriteRect `json:"spriteSourceSize"`
	SourceSize       SpriteSize `json:"sourceSize"`
	UV               [4]float64 `json:"uv"` // [u0, v0, u1, v1]
}

// SpriteAtlasResult holds the packed RGBA atlas image and per-sprite placement metadata.
type SpriteAtlasResult struct {
	Image        *image.NRGBA
	Width        int
	Height       int
	Entries      []SpriteAtlasEntry
	Efficiency   float64 // packed sprite area / atlas area * 100
	SourceArea   int
	PackedArea   int
	TrimSavedPct float64
	Trimmed      bool
	Pow2         bool
	Pad          int
	Extrude      int
}

type preparedSprite struct {
	name    string
	src     *image.NRGBA
	srcW    int
	srcH    int
	crop    SpriteRect // relative to (0,0) of src
	trimmed bool
	boxW    int // crop.W + 2*extrude + pad
	boxH    int // crop.H + 2*extrude + pad
}

type maxRect struct {
	x, y, w, h int
}

func (r maxRect) intersects(o maxRect) bool {
	return r.x < o.x+o.w && r.x+r.w > o.x && r.y < o.y+o.h && r.y+r.h > o.y
}

func (r maxRect) containedIn(o maxRect) bool {
	return r.x >= o.x && r.y >= o.y && r.x+r.w <= o.x+o.w && r.y+r.h <= o.y+o.h
}

type placedSprite struct {
	sprite *preparedSprite
	x, y   int // top-left of extruded region in atlas
}

// PackSpriteAtlas packs sprites into a minimal 2D texture atlas using MaxRects
// Best-Short-Side-Fit (BSSF), optional alpha auto-trim, padding gutters and edge extrusion.
func PackSpriteAtlas(inputs []SpriteAtlasInput, opts SpriteAtlasOptions) (*SpriteAtlasResult, error) {
	if len(inputs) == 0 {
		return nil, fmt.Errorf("sprite atlas requires at least one input sprite")
	}
	maxSize := opts.MaxSize
	if maxSize == 0 {
		maxSize = DefaultSpriteAtlasMaxSize
	}
	if maxSize < MinSpriteAtlasMaxSize || maxSize > MaxSpriteAtlasMaxSize {
		return nil, fmt.Errorf("max-size must be between %d and %d, got %d", MinSpriteAtlasMaxSize, MaxSpriteAtlasMaxSize, maxSize)
	}
	if opts.Pad < 0 {
		return nil, fmt.Errorf("pad must be >= 0, got %d", opts.Pad)
	}
	if opts.Extrude < 0 {
		return nil, fmt.Errorf("extrude must be >= 0, got %d", opts.Extrude)
	}

	seen := make(map[string]struct{}, len(inputs))
	items := make([]preparedSprite, 0, len(inputs))
	minW, minH := 1, 1
	totalExtrudedArea := 0
	sourceArea := 0
	packedArea := 0

	for _, in := range inputs {
		name := strings.TrimSpace(in.Name)
		if name == "" {
			return nil, fmt.Errorf("sprite atlas input has empty name")
		}
		if _, dup := seen[name]; dup {
			return nil, fmt.Errorf("duplicate sprite name %q", name)
		}
		seen[name] = struct{}{}

		if in.Image == nil || in.Image.Bounds().Empty() {
			return nil, fmt.Errorf("sprite %q has empty image", name)
		}

		nrgba := toNRGBANormalized(in.Image)
		srcW, srcH := nrgba.Bounds().Dx(), nrgba.Bounds().Dy()
		crop := SpriteRect{X: 0, Y: 0, W: srcW, H: srcH}
		trimmed := false

		if opts.Trim {
			tb := alphaBoundsNRGBA(nrgba)
			if tb.Empty() {
				// Keep a 1x1 transparent cell so completely empty frames remain packable and valid.
				crop = SpriteRect{X: 0, Y: 0, W: 1, H: 1}
				trimmed = srcW > 1 || srcH > 1
			} else {
				crop = SpriteRect{X: tb.Min.X, Y: tb.Min.Y, W: tb.Dx(), H: tb.Dy()}
				trimmed = crop.W < srcW || crop.H < srcH
			}
		}

		extW := crop.W + 2*opts.Extrude
		extH := crop.H + 2*opts.Extrude
		if extW > maxSize || extH > maxSize {
			return nil, fmt.Errorf("sprite %q (%dx%d with extrude=%d -> %dx%d) exceeds max-size %d",
				name, crop.W, crop.H, opts.Extrude, extW, extH, maxSize)
		}
		if extW > minW {
			minW = extW
		}
		if extH > minH {
			minH = extH
		}
		totalExtrudedArea += extW * extH
		sourceArea += srcW * srcH
		packedArea += crop.W * crop.H

		items = append(items, preparedSprite{
			name:    name,
			src:     nrgba,
			srcW:    srcW,
			srcH:    srcH,
			crop:    crop,
			trimmed: trimmed,
			boxW:    extW + opts.Pad,
			boxH:    extH + opts.Pad,
		})
	}

	// Deterministic packing order: largest max-side first, then area, height, and name.
	slices.SortFunc(items, func(a, b preparedSprite) int {
		aMax := max(a.boxW, a.boxH)
		bMax := max(b.boxW, b.boxH)
		if aMax != bMax {
			return bMax - aMax
		}
		aArea := a.boxW * a.boxH
		bArea := b.boxW * b.boxH
		if aArea != bArea {
			return bArea - aArea
		}
		if a.boxH != b.boxH {
			return b.boxH - a.boxH
		}
		return strings.Compare(a.name, b.name)
	})

	var (
		atlasW, atlasH int
		placements     []placedSprite
		ok             bool
	)

	if opts.Pow2 {
		atlasW, atlasH, placements, ok = packMinimalPow2(items, minW, minH, totalExtrudedArea, maxSize, opts.Pad)
	} else {
		atlasW, atlasH, placements, ok = packMinimalTight(items, minW, minH, totalExtrudedArea, maxSize, opts.Pad, opts.Extrude)
	}
	if !ok {
		return nil, fmt.Errorf("sprites (%d items) do not fit within max-size %dx%d", len(items), maxSize, maxSize)
	}

	atlas := image.NewNRGBA(image.Rect(0, 0, atlasW, atlasH))
	entries := make([]SpriteAtlasEntry, len(placements))
	invW := 1.0 / float64(atlasW)
	invH := 1.0 / float64(atlasH)

	for i, p := range placements {
		sp := p.sprite
		fx := p.x + opts.Extrude
		fy := p.y + opts.Extrude
		blitSpriteWithExtrude(atlas, sp.src, sp.crop, fx, fy, opts.Extrude)

		entries[i] = SpriteAtlasEntry{
			Name: sp.name,
			Frame: SpriteRect{
				X: fx,
				Y: fy,
				W: sp.crop.W,
				H: sp.crop.H,
			},
			Trimmed:          sp.trimmed,
			SpriteSourceSize: sp.crop,
			SourceSize: SpriteSize{
				W: sp.srcW,
				H: sp.srcH,
			},
			UV: [4]float64{
				roundUV(float64(fx) * invW),
				roundUV(float64(fy) * invH),
				roundUV(float64(fx+sp.crop.W) * invW),
				roundUV(float64(fy+sp.crop.H) * invH),
			},
		}
	}

	// Deterministic output ordering by sprite name.
	slices.SortFunc(entries, func(a, b SpriteAtlasEntry) int {
		return strings.Compare(a.Name, b.Name)
	})

	atlasArea := atlasW * atlasH
	efficiency := 0.0
	if atlasArea > 0 {
		efficiency = math.Round((float64(packedArea)/float64(atlasArea))*10000.0) / 100.0
	}
	trimSavedPct := 0.0
	if sourceArea > 0 {
		trimSavedPct = math.Round((1.0-float64(packedArea)/float64(sourceArea))*10000.0) / 100.0
	}

	return &SpriteAtlasResult{
		Image:        atlas,
		Width:        atlasW,
		Height:       atlasH,
		Entries:      entries,
		Efficiency:   efficiency,
		SourceArea:   sourceArea,
		PackedArea:   packedArea,
		TrimSavedPct: trimSavedPct,
		Trimmed:      opts.Trim,
		Pow2:         opts.Pow2,
		Pad:          opts.Pad,
		Extrude:      opts.Extrude,
	}, nil
}

// packMinimalPow2 tries candidate power-of-two atlas dimensions sorted by area and aspect ratio.
func packMinimalPow2(items []preparedSprite, minW, minH, totalArea, maxSize, pad int) (int, int, []placedSprite, bool) {
	type dim struct{ w, h int }
	var candidates []dim

	startW := NextPowerOfTwo(minW)
	startH := NextPowerOfTwo(minH)
	for w := startW; w <= maxSize; w *= 2 {
		for h := startH; h <= maxSize; h *= 2 {
			if w*h >= totalArea {
				candidates = append(candidates, dim{w: w, h: h})
			}
		}
	}

	slices.SortFunc(candidates, func(a, b dim) int {
		aArea := a.w * a.h
		bArea := b.w * b.h
		if aArea != bArea {
			return aArea - bArea
		}
		aMax := max(a.w, a.h)
		bMax := max(b.w, b.h)
		if aMax != bMax {
			return aMax - bMax
		}
		return a.w - b.w
	})

	for _, c := range candidates {
		if placed, ok := maxRectsPackBSSF(items, c.w+pad, c.h+pad); ok {
			return c.w, c.h, placed, true
		}
	}
	return 0, 0, nil, false
}

// packMinimalTight packs into a tight non-power-of-two rectangle within maxSize x maxSize.
func packMinimalTight(items []preparedSprite, minW, minH, totalArea, maxSize, pad, extrude int) (int, int, []placedSprite, bool) {
	// Verify feasibility at maxSize x maxSize first.
	bestPlaced, ok := maxRectsPackBSSF(items, maxSize+pad, maxSize+pad)
	if !ok {
		return 0, 0, nil, false
	}
	bestW, bestH := usedBounds(bestPlaced, extrude)

	sqrtArea := int(math.Ceil(math.Sqrt(float64(totalArea))))
	widths := []int{
		minW,
		sqrtArea,
		int(math.Ceil(float64(sqrtArea) * 0.75)),
		int(math.Ceil(float64(sqrtArea) * 1.15)),
		int(math.Ceil(float64(sqrtArea) * 1.35)),
		int(math.Ceil(float64(sqrtArea) * 1.6)),
		NextPowerOfTwo(sqrtArea),
		bestW,
	}

	tried := make(map[int]struct{}, len(widths))
	for _, w := range widths {
		if w < minW {
			w = minW
		}
		if w > maxSize {
			w = maxSize
		}
		if _, done := tried[w]; done {
			continue
		}
		tried[w] = struct{}{}

		placed, fits := maxRectsPackBSSF(items, w+pad, maxSize+pad)
		if !fits {
			continue
		}
		uw, uh := usedBounds(placed, extrude)
		if uw < minW {
			uw = minW
		}
		if uh < minH {
			uh = minH
		}
		if uw > maxSize || uh > maxSize {
			continue
		}
		if isBetterDim(uw, uh, bestW, bestH) {
			bestW, bestH, bestPlaced = uw, uh, placed
		}
	}

	return bestW, bestH, bestPlaced, true
}

func isBetterDim(w, h, bestW, bestH int) bool {
	a, ba := w*h, bestW*bestH
	if a != ba {
		return a < ba
	}
	m, bm := max(w, h), max(bestW, bestH)
	if m != bm {
		return m < bm
	}
	return w < bestW
}

func usedBounds(placed []placedSprite, extrude int) (int, int) {
	w, h := 1, 1
	for _, p := range placed {
		rx := p.x + p.sprite.crop.W + 2*extrude
		ry := p.y + p.sprite.crop.H + 2*extrude
		if rx > w {
			w = rx
		}
		if ry > h {
			h = ry
		}
	}
	return w, h
}

// maxRectsPackBSSF runs MaxRects Best-Short-Side-Fit bin packing into binW x binH.
func maxRectsPackBSSF(items []preparedSprite, binW, binH int) ([]placedSprite, bool) {
	freeRects := []maxRect{{x: 0, y: 0, w: binW, h: binH}}
	placed := make([]placedSprite, 0, len(items))

	for i := range items {
		sp := &items[i]
		bestIdx := -1
		bestShort := math.MaxInt
		bestLong := math.MaxInt
		bestX, bestY := 0, 0

		for idx, fr := range freeRects {
			if sp.boxW > fr.w || sp.boxH > fr.h {
				continue
			}
			remX := fr.w - sp.boxW
			remY := fr.h - sp.boxH
			shortSide := min(remX, remY)
			longSide := max(remX, remY)
			if shortSide < bestShort ||
				(shortSide == bestShort && longSide < bestLong) ||
				(shortSide == bestShort && longSide == bestLong && (fr.y < bestY || (fr.y == bestY && fr.x < bestX))) {
				bestIdx = idx
				bestShort = shortSide
				bestLong = longSide
				bestX = fr.x
				bestY = fr.y
			}
		}

		if bestIdx < 0 {
			return nil, false
		}

		used := maxRect{x: bestX, y: bestY, w: sp.boxW, h: sp.boxH}
		placed = append(placed, placedSprite{sprite: sp, x: bestX, y: bestY})

		// Split all free rectangles intersecting the newly placed box.
		nextFree := make([]maxRect, 0, len(freeRects)+4)
		for _, fr := range freeRects {
			if !fr.intersects(used) {
				nextFree = append(nextFree, fr)
				continue
			}
			// Top split
			if used.y > fr.y {
				nextFree = append(nextFree, maxRect{x: fr.x, y: fr.y, w: fr.w, h: used.y - fr.y})
			}
			// Bottom split
			if used.y+used.h < fr.y+fr.h {
				nextFree = append(nextFree, maxRect{x: fr.x, y: used.y + used.h, w: fr.w, h: (fr.y + fr.h) - (used.y + used.h)})
			}
			// Left split
			if used.x > fr.x {
				nextFree = append(nextFree, maxRect{x: fr.x, y: fr.y, w: used.x - fr.x, h: fr.h})
			}
			// Right split
			if used.x+used.w < fr.x+fr.w {
				nextFree = append(nextFree, maxRect{x: used.x + used.w, y: fr.y, w: (fr.x + fr.w) - (used.x + used.w), h: fr.h})
			}
		}

		// Prune redundant free rectangles contained inside another free rectangle.
		freeRects = pruneFreeRects(nextFree)
	}

	return placed, true
}

func pruneFreeRects(rects []maxRect) []maxRect {
	out := rects[:0]
	for i := range rects {
		contained := false
		for j := range rects {
			if i == j {
				continue
			}
			if rects[i].containedIn(rects[j]) {
				// If two rectangles are identical, keep only the earlier one.
				if rects[i] == rects[j] && i < j {
					continue
				}
				contained = true
				break
			}
		}
		if !contained {
			out = append(out, rects[i])
		}
	}
	return out
}

func toNRGBANormalized(img image.Image) *image.NRGBA {
	b := img.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Src)
	return dst
}

func alphaBoundsNRGBA(img *image.NRGBA) image.Rectangle {
	b := img.Bounds()
	minX, minY := b.Max.X, b.Max.Y
	maxX, maxY := b.Min.X-1, b.Min.Y-1
	for y := b.Min.Y; y < b.Max.Y; y++ {
		row := img.Pix[img.PixOffset(b.Min.X, y):]
		for x := range b.Dx() {
			if row[x*4+3] > 0 {
				px := b.Min.X + x
				if px < minX {
					minX = px
				}
				if px > maxX {
					maxX = px
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if maxX < minX || maxY < minY {
		return image.Rectangle{}
	}
	return image.Rect(minX, minY, maxX+1, maxY+1)
}

func blitSpriteWithExtrude(dst, src *image.NRGBA, crop SpriteRect, dstX, dstY, extrude int) {
	// Copy interior pixels.
	for y := range crop.H {
		sOff := src.PixOffset(crop.X, crop.Y+y)
		dOff := dst.PixOffset(dstX, dstY+y)
		copy(dst.Pix[dOff:dOff+crop.W*4], src.Pix[sOff:sOff+crop.W*4])
	}
	if extrude <= 0 {
		return
	}

	// Extrude top and bottom edges.
	for e := 1; e <= extrude; e++ {
		// Top row
		sTop := src.PixOffset(crop.X, crop.Y)
		dTop := dst.PixOffset(dstX, dstY-e)
		copy(dst.Pix[dTop:dTop+crop.W*4], src.Pix[sTop:sTop+crop.W*4])

		// Bottom row
		sBot := src.PixOffset(crop.X, crop.Y+crop.H-1)
		dBot := dst.PixOffset(dstX, dstY+crop.H-1+e)
		copy(dst.Pix[dBot:dBot+crop.W*4], src.Pix[sBot:sBot+crop.W*4])
	}

	// Extrude left and right edges (including extruded top/bottom corners).
	for y := dstY - extrude; y < dstY+crop.H+extrude; y++ {
		leftSrc := dst.PixOffset(dstX, y)
		rightSrc := dst.PixOffset(dstX+crop.W-1, y)
		for e := 1; e <= extrude; e++ {
			dLeft := dst.PixOffset(dstX-e, y)
			copy(dst.Pix[dLeft:dLeft+4], dst.Pix[leftSrc:leftSrc+4])

			dRight := dst.PixOffset(dstX+crop.W-1+e, y)
			copy(dst.Pix[dRight:dRight+4], dst.Pix[rightSrc:rightSrc+4])
		}
	}
}

func roundUV(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}

// --- Multi-Engine Metadata Exporters ---

type jsonSpriteAtlasManifest struct {
	Image        string             `json:"image"`
	Width        int                `json:"width"`
	Height       int                `json:"height"`
	Efficiency   float64            `json:"efficiency"`
	TrimSavedPct float64            `json:"trimSavedPct"`
	Trimmed      bool               `json:"trimmed"`
	Pow2         bool               `json:"pow2"`
	Pad          int                `json:"pad"`
	Extrude      int                `json:"extrude"`
	Sprites      []SpriteAtlasEntry `json:"sprites"`
}

type phaserFrame struct {
	Frame            SpriteRect `json:"frame"`
	Rotated          bool       `json:"rotated"`
	Trimmed          bool       `json:"trimmed"`
	SpriteSourceSize SpriteRect `json:"spriteSourceSize"`
	SourceSize       SpriteSize `json:"sourceSize"`
}

type phaserMeta struct {
	App     string     `json:"app"`
	Version string     `json:"version"`
	Image   string     `json:"image"`
	Format  string     `json:"format"`
	Size    SpriteSize `json:"size"`
	Scale   string     `json:"scale"`
}

type phaserAtlasManifest struct {
	Frames map[string]phaserFrame `json:"frames"`
	Meta   phaserMeta             `json:"meta"`
}

type unityRect struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

type unityPivot struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type unitySize struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type unitySpriteEntry struct {
	Name             string     `json:"name"`
	Rect             unityRect  `json:"rect"`
	Pivot            unityPivot `json:"pivot"`
	Trimmed          bool       `json:"trimmed"`
	SourceSize       unitySize  `json:"sourceSize"`
	SpriteSourceSize unityRect  `json:"spriteSourceSize"`
}

type unityAtlasManifest struct {
	Texture string             `json:"texture"`
	Width   int                `json:"width"`
	Height  int                `json:"height"`
	Origin  string             `json:"origin"`
	Sprites []unitySpriteEntry `json:"sprites"`
}

// EncodeSpriteAtlasMetadata encodes atlas metadata in the requested engine format
// ("json", "phaser", "godot" or "unity") and returns the formatted bytes and file extension.
func EncodeSpriteAtlasMetadata(res *SpriteAtlasResult, format, imageFile string) ([]byte, string, error) {
	if res == nil {
		return nil, "", fmt.Errorf("nil sprite atlas result")
	}
	fmtName, err := ParseSpriteAtlasFormat(format)
	if err != nil {
		return nil, "", err
	}

	switch fmtName {
	case SpriteAtlasFormatJSON:
		doc := jsonSpriteAtlasManifest{
			Image:        imageFile,
			Width:        res.Width,
			Height:       res.Height,
			Efficiency:   res.Efficiency,
			TrimSavedPct: res.TrimSavedPct,
			Trimmed:      res.Trimmed,
			Pow2:         res.Pow2,
			Pad:          res.Pad,
			Extrude:      res.Extrude,
			Sprites:      res.Entries,
		}
		b, err := marshalIndentedJSON(doc)
		return b, ".json", err

	case SpriteAtlasFormatPhaser:
		frames := make(map[string]phaserFrame, len(res.Entries))
		for _, e := range res.Entries {
			frames[e.Name] = phaserFrame{
				Frame:            e.Frame,
				Rotated:          false,
				Trimmed:          e.Trimmed,
				SpriteSourceSize: e.SpriteSourceSize,
				SourceSize:       e.SourceSize,
			}
		}
		doc := phaserAtlasManifest{
			Frames: frames,
			Meta: phaserMeta{
				App:     "kiln",
				Version: "1.0",
				Image:   imageFile,
				Format:  "RGBA8888",
				Size:    SpriteSize{W: res.Width, H: res.Height},
				Scale:   "1",
			},
		}
		b, err := marshalIndentedJSON(doc)
		return b, ".json", err

	case SpriteAtlasFormatGodot:
		return encodeGodotTres(res, imageFile), ".tres", nil

	case SpriteAtlasFormatUnity:
		sprites := make([]unitySpriteEntry, len(res.Entries))
		for i, e := range res.Entries {
			// Unity SpriteSheet uses bottom-left Y-up origin.
			unityY := res.Height - (e.Frame.Y + e.Frame.H)
			srcTrimBottom := e.SourceSize.H - (e.SpriteSourceSize.Y + e.SpriteSourceSize.H)
			pivotX := 0.5
			pivotY := 0.5
			if e.SpriteSourceSize.W > 0 {
				pivotX = roundUV((float64(e.SourceSize.W)*0.5 - float64(e.SpriteSourceSize.X)) / float64(e.SpriteSourceSize.W))
			}
			if e.SpriteSourceSize.H > 0 {
				pivotY = roundUV((float64(e.SourceSize.H)*0.5 - float64(srcTrimBottom)) / float64(e.SpriteSourceSize.H))
			}
			sprites[i] = unitySpriteEntry{
				Name: e.Name,
				Rect: unityRect{
					X:      e.Frame.X,
					Y:      unityY,
					Width:  e.Frame.W,
					Height: e.Frame.H,
				},
				Pivot:   unityPivot{X: pivotX, Y: pivotY},
				Trimmed: e.Trimmed,
				SourceSize: unitySize{
					Width:  e.SourceSize.W,
					Height: e.SourceSize.H,
				},
				SpriteSourceSize: unityRect{
					X:      e.SpriteSourceSize.X,
					Y:      srcTrimBottom,
					Width:  e.SpriteSourceSize.W,
					Height: e.SpriteSourceSize.H,
				},
			}
		}
		doc := unityAtlasManifest{
			Texture: imageFile,
			Width:   res.Width,
			Height:  res.Height,
			Origin:  "bottom-left",
			Sprites: sprites,
		}
		b, err := marshalIndentedJSON(doc)
		return b, ".json", err

	default:
		return nil, "", fmt.Errorf("unsupported atlas format %q", format)
	}
}

func encodeGodotTres(res *SpriteAtlasResult, imageFile string) []byte {
	var buf bytes.Buffer
	loadSteps := len(res.Entries) + 2
	fmt.Fprintf(&buf, "[gd_resource type=\"SpriteFrames\" load_steps=%d format=3]\n\n", loadSteps)
	fmt.Fprintf(&buf, "[ext_resource type=\"Texture2D\" path=\"res://%s\" id=\"1_atlas\"]\n\n", imageFile)

	ids := make([]string, len(res.Entries))
	for i, e := range res.Entries {
		id := fmt.Sprintf("AtlasTexture_%d_%s", i+1, sanitizeGodotID(e.Name))
		ids[i] = id
		fmt.Fprintf(&buf, "[sub_resource type=\"AtlasTexture\" id=\"%s\"]\n", id)
		buf.WriteString("atlas = ExtResource(\"1_atlas\")\n")
		fmt.Fprintf(&buf, "region = Rect2(%d, %d, %d, %d)\n", e.Frame.X, e.Frame.Y, e.Frame.W, e.Frame.H)
		if e.Trimmed {
			marginW := e.SourceSize.W - e.SpriteSourceSize.W
			marginH := e.SourceSize.H - e.SpriteSourceSize.H
			fmt.Fprintf(&buf, "margin = Rect2(%d, %d, %d, %d)\n",
				e.SpriteSourceSize.X, e.SpriteSourceSize.Y, marginW, marginH)
		}
		buf.WriteByte('\n')
	}

	buf.WriteString("[resource]\n")
	buf.WriteString("animations = [{\n")
	buf.WriteString("\"frames\": [")
	for i, id := range ids {
		if i > 0 {
			buf.WriteString(", ")
		}
		fmt.Fprintf(&buf, "{\n\"duration\": 1.0,\n\"texture\": SubResource(\"%s\")\n}", id)
	}
	buf.WriteString("],\n")
	buf.WriteString("\"loop\": true,\n")
	buf.WriteString("\"name\": &\"default\",\n")
	buf.WriteString("\"speed\": 5.0\n")
	buf.WriteString("}]\n")
	return buf.Bytes()
}

func sanitizeGodotID(name string) string {
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "sprite"
	}
	return b.String()
}

func marshalIndentedJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
