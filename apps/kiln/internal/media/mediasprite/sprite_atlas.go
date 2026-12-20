package mediasprite

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"image"
	"image/draw"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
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
	SpriteAtlasFormatJSON     = "json"
	SpriteAtlasFormatPhaser   = "phaser"
	SpriteAtlasFormatGodot    = "godot"
	SpriteAtlasFormatUnity    = "unity"
	SpriteAtlasFormatLibGDX   = "libgdx"
	SpriteAtlasFormatSpine    = "spine"
	SpriteAtlasFormatStarling = "starling"
	SpriteAtlasFormatCocos2d  = "cocos2d"
	SpriteAtlasFormatNSGo     = "nsgo"
)

// SpriteAtlasFormats lists the metadata formats ParseSpriteAtlasFormat accepts.
var SpriteAtlasFormats = []string{
	SpriteAtlasFormatJSON, SpriteAtlasFormatPhaser, SpriteAtlasFormatGodot, SpriteAtlasFormatUnity,
	SpriteAtlasFormatLibGDX, SpriteAtlasFormatSpine, SpriteAtlasFormatStarling, SpriteAtlasFormatCocos2d, SpriteAtlasFormatNSGo,
}

// ParseSpriteAtlasFormat validates and normalizes a sprite atlas metadata format name.
func ParseSpriteAtlasFormat(raw string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(raw))
	if name == "" {
		return SpriteAtlasFormatJSON, nil
	}
	if slices.Contains(SpriteAtlasFormats, name) {
		return name, nil
	}
	return "", fmt.Errorf("unknown atlas format %q (want json, phaser, godot, unity, libgdx, spine, starling, cocos2d or nsgo)", raw)
}

// SpriteRotation is the way a packer may turn a sprite by 90 degrees on the sheet; each engine's reader expects one direction.
type SpriteRotation int

const (
	// SpriteRotateNone never rotates.
	SpriteRotateNone SpriteRotation = iota
	// SpriteRotateCW stores a rotated sprite turned 90 degrees clockwise, as TexturePacker's JSON, Phaser, Pixi, Starling and cocos2d read it.
	SpriteRotateCW
	// SpriteRotateCCW stores a rotated sprite turned 90 degrees counter-clockwise, as libGDX and Spine read it.
	SpriteRotateCCW
)

// SpriteAtlasFormatRotation returns the direction format's readers turn rotated sprites back from, or an error when the format cannot describe a rotated sprite (godot's AtlasTexture, unity's sprite rects, and nsgo, whose sprite.LoadAtlas refuses rotated frames).
func SpriteAtlasFormatRotation(format string) (SpriteRotation, error) {
	switch format {
	case SpriteAtlasFormatJSON, SpriteAtlasFormatPhaser, SpriteAtlasFormatStarling, SpriteAtlasFormatCocos2d:
		return SpriteRotateCW, nil
	case SpriteAtlasFormatLibGDX, SpriteAtlasFormatSpine:
		return SpriteRotateCCW, nil
	default:
		return SpriteRotateNone, fmt.Errorf("atlas format %q cannot describe rotated sprites", format)
	}
}

// SpriteAtlasFormatMultiPage reports whether format describes every page of a multipack atlas in one file (EncodeSpriteAtlasPages); the others write one file per page.
func SpriteAtlasFormatMultiPage(format string) bool {
	return format == SpriteAtlasFormatLibGDX || format == SpriteAtlasFormatSpine || format == SpriteAtlasFormatGodot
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
	// Rotate lets MaxRects turn a sprite 90 degrees in this direction where that fits tighter.
	Rotate SpriteRotation
	// Alias stores sprites whose packed pixels are identical once; every name keeps its own trim and points at the shared rectangle.
	Alias bool
	// Polygon packs sprites by their outline polygons instead of their rectangles, keeping the rectangle packing when that is no larger, and gives every entry its mesh. With Rotate it tries all four quarter turns.
	Polygon bool
	// PolygonVerts is the most vertices an outline has (MinSpritePolygonVerts to MaxSpritePolygonVerts, 0 for DefaultSpritePolygonVerts). PolygonThreshold is the alpha fraction a pixel must exceed to count, as kiln cardfit's -threshold, and PolygonDilate the whole pixels the counted area grows by first.
	PolygonVerts     int
	PolygonThreshold float64
	PolygonDilate    int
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

// SpriteAtlasEntry records one packed sprite's placement, trim offsets and normalized UVs. A Rotated sprite follows TexturePacker: Frame's W and H are the sprite's own, it covers H x W pixels of the sheet, and UV spans those pixels.
type SpriteAtlasEntry struct {
	Name             string     `json:"name"`
	Frame            SpriteRect `json:"frame"`
	Rotated          bool       `json:"rotated,omitempty"`
	Trimmed          bool       `json:"trimmed"`
	SpriteSourceSize SpriteRect `json:"spriteSourceSize"`
	SourceSize       SpriteSize `json:"sourceSize"`
	UV               [4]float64 `json:"uv"` // [u0, v0, u1, v1]
	// AliasOf names the sprite whose identical pixels this one shares (Alias).
	AliasOf string `json:"aliasOf,omitempty"`
	// Rotation is a polygon-packed sprite's clockwise turn in degrees (90, 180 or 270); Rotated is also set when the turn is the 90 degrees the format reads. Frame is then the turned crop's top left with the sprite's own size.
	Rotation int `json:"rotation,omitempty"`
	// Vertices, VerticesUV and Triangles are the sprite's mesh with Polygon: its outline in pixels of the untrimmed source, the same points in pixels of the sheet, and triangles indexing them, all wound clockwise on the image (y down). In a polygon-packed sheet only the mesh says which pixels are the sprite's.
	Vertices   [][2]int `json:"vertices,omitempty"`
	VerticesUV [][2]int `json:"verticesUV,omitempty"`
	Triangles  [][3]int `json:"triangles,omitempty"`
}

// Footprint is the rectangle the entry's pixels cover on the sheet: Frame, with W and H swapped when Rotated.
func (e SpriteAtlasEntry) Footprint() SpriteRect {
	if e.Rotated || e.Rotation == 90 || e.Rotation == 270 {
		return SpriteRect{X: e.Frame.X, Y: e.Frame.Y, W: e.Frame.H, H: e.Frame.W}
	}
	return e.Frame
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
	// Rotation is the direction rotated entries were turned; Aliases counts the entries that share another's pixels.
	Rotation SpriteRotation
	Aliases  int
	// Scale is the variant's scale the metadata records, 0 for an atlas that is not one of several scales.
	Scale float64
	// Packing is SpritePackingPolygon or SpritePackingRect for a Polygon atlas and "" otherwise. PolygonArea and RectArea are the sheet areas in pixels the two packers reached (over every page of a multipack), PolygonArea 0 when the outlines did not fit.
	Packing     string
	PolygonArea int
	RectArea    int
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
	// aliases are the sprites whose cropped pixels equal this one's, stored once with it.
	aliases []*preparedSprite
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
	sprite  *preparedSprite
	x, y    int // top-left of extruded region in atlas
	rotated bool
}

// footprint is the placed sprite's cropped size on the sheet.
func (p placedSprite) footprint() (int, int) {
	if p.rotated {
		return p.sprite.crop.H, p.sprite.crop.W
	}
	return p.sprite.crop.W, p.sprite.crop.H
}

// PackSpriteAtlas packs sprites into a minimal 2D texture atlas using MaxRects
// Best-Short-Side-Fit (BSSF), optional alpha auto-trim, padding gutters and edge extrusion.
func PackSpriteAtlas(inputs []SpriteAtlasInput, opts SpriteAtlasOptions) (*SpriteAtlasResult, error) {
	items, maxSize, err := prepareSpriteAtlas(inputs, opts)
	if err != nil {
		return nil, err
	}
	res, ok := packSpriteAtlasPage(items, maxSize, opts)
	if opts.Polygon {
		return packPolygonAtlas(items, maxSize, opts, res, ok)
	}
	if !ok {
		return nil, fmt.Errorf("sprites (%d items) do not fit within max-size %dx%d", len(items), maxSize, maxSize)
	}
	return res, nil
}

// PackSpriteAtlasPages packs sprites as PackSpriteAtlas does, starting a new page whenever the rest no longer fit within MaxSize: each page holds the sprites, taken largest first, that MaxRects fits on the largest page allowed (a power of two with Pow2), and is then shrunk as a single atlas is. Aliases share their sprite's page. With Polygon the outline packer fills pages the same way, and its pages are kept when they total less area than the rectangle packer's.
func PackSpriteAtlasPages(inputs []SpriteAtlasInput, opts SpriteAtlasOptions) ([]*SpriteAtlasResult, error) {
	items, maxSize, err := prepareSpriteAtlas(inputs, opts)
	if err != nil {
		return nil, err
	}
	// A power-of-two page is at most the largest power of two within MaxSize.
	pageSize := maxSize
	if opts.Pow2 {
		pageSize = 1
		for pageSize*2 <= maxSize {
			pageSize *= 2
		}
	}
	var pages []*SpriteAtlasResult
	all := items
	for len(items) > 0 {
		placed, rest := maxRectsFill(items, pageSize+opts.Pad, pageSize+opts.Pad, opts.Rotate != SpriteRotateNone)
		if len(placed) == 0 {
			return nil, fmt.Errorf("sprite %q does not fit within max-size %dx%d", items[0].name, maxSize, maxSize)
		}
		page := make([]*preparedSprite, len(placed))
		for i, p := range placed {
			page[i] = p.sprite
		}
		res, ok := packSpriteAtlasPage(page, maxSize, opts)
		if !ok {
			return nil, fmt.Errorf("sprites (%d items) do not fit within max-size %dx%d", len(page), maxSize, maxSize)
		}
		pages = append(pages, res)
		items = rest
	}
	if opts.Polygon {
		polyPages, shapes := packPolygonPages(all, pageSize, maxSize, opts)
		rectArea, polyArea := pagesArea(pages), pagesArea(polyPages)
		if polyPages != nil && polyArea < rectArea {
			pages = polyPages
		} else {
			for _, p := range pages {
				p.Packing = SpritePackingRect
				attachRectMeshes(p, shapes)
			}
		}
		for _, p := range pages {
			p.PolygonArea, p.RectArea = polyArea, rectArea
		}
	}
	return pages, nil
}

// prepareSpriteAtlas validates opts, trims the inputs and sorts the sprites to pack, aliases folded into the sprite they repeat, in packing order.
func prepareSpriteAtlas(inputs []SpriteAtlasInput, opts SpriteAtlasOptions) ([]*preparedSprite, int, error) {
	if len(inputs) == 0 {
		return nil, 0, fmt.Errorf("sprite atlas requires at least one input sprite")
	}
	maxSize := opts.MaxSize
	if maxSize == 0 {
		maxSize = DefaultSpriteAtlasMaxSize
	}
	if maxSize < MinSpriteAtlasMaxSize || maxSize > MaxSpriteAtlasMaxSize {
		return nil, 0, fmt.Errorf("max-size must be between %d and %d, got %d", MinSpriteAtlasMaxSize, MaxSpriteAtlasMaxSize, maxSize)
	}
	if opts.Pad < 0 {
		return nil, 0, fmt.Errorf("pad must be >= 0, got %d", opts.Pad)
	}
	if opts.Extrude < 0 {
		return nil, 0, fmt.Errorf("extrude must be >= 0, got %d", opts.Extrude)
	}
	if opts.Rotate < SpriteRotateNone || opts.Rotate > SpriteRotateCCW {
		return nil, 0, fmt.Errorf("unknown sprite rotation %d", opts.Rotate)
	}
	if opts.Polygon {
		if v := opts.PolygonVerts; v != 0 && (v < MinSpritePolygonVerts || v > MaxSpritePolygonVerts) {
			return nil, 0, fmt.Errorf("polygon vertices must be from %d to %d, got %d", MinSpritePolygonVerts, MaxSpritePolygonVerts, v)
		}
		if t := opts.PolygonThreshold; math.IsNaN(t) || t < 0 || t >= 1 {
			return nil, 0, fmt.Errorf("polygon alpha threshold must be at least 0 and below 1, got %g", t)
		}
		if opts.PolygonDilate < 0 || opts.PolygonDilate > MaxCardfitDilate {
			return nil, 0, fmt.Errorf("polygon dilate must be from 0 to %d pixels, got %d", MaxCardfitDilate, opts.PolygonDilate)
		}
	}

	seen := make(map[string]struct{}, len(inputs))
	all := make([]*preparedSprite, 0, len(inputs))

	for _, in := range inputs {
		name := strings.TrimSpace(in.Name)
		if name == "" {
			return nil, 0, fmt.Errorf("sprite atlas input has empty name")
		}
		if _, dup := seen[name]; dup {
			return nil, 0, fmt.Errorf("duplicate sprite name %q", name)
		}
		seen[name] = struct{}{}

		if in.Image == nil || in.Image.Bounds().Empty() {
			return nil, 0, fmt.Errorf("sprite %q has empty image", name)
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
			return nil, 0, fmt.Errorf("sprite %q (%dx%d with extrude=%d -> %dx%d) exceeds max-size %d",
				name, crop.W, crop.H, opts.Extrude, extW, extH, maxSize)
		}

		all = append(all, &preparedSprite{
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

	items := all
	if opts.Alias {
		items = foldSpriteAliases(all)
	}

	// Deterministic packing order: largest max-side first, then area, height, and name.
	slices.SortFunc(items, func(a, b *preparedSprite) int {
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
	return items, maxSize, nil
}

// foldSpriteAliases keeps one sprite of each group whose cropped pixels are identical, the first by name, and lists the others as its aliases.
func foldSpriteAliases(all []*preparedSprite) []*preparedSprite {
	byName := slices.Clone(all)
	slices.SortFunc(byName, func(a, b *preparedSprite) int { return strings.Compare(a.name, b.name) })
	groups := make(map[string][]*preparedSprite)
	kept := make([]*preparedSprite, 0, len(byName))
	for _, sp := range byName {
		pix := cropPixels(sp.src, sp.crop)
		h := fnv.New64a()
		h.Write(pix)
		key := fmt.Sprintf("%dx%d:%x", sp.crop.W, sp.crop.H, h.Sum64())
		var primary *preparedSprite
		for _, cand := range groups[key] {
			if bytes.Equal(cropPixels(cand.src, cand.crop), pix) {
				primary = cand
				break
			}
		}
		if primary != nil {
			primary.aliases = append(primary.aliases, sp)
			continue
		}
		groups[key] = append(groups[key], sp)
		kept = append(kept, sp)
	}
	return kept
}

func cropPixels(src *image.NRGBA, crop SpriteRect) []byte {
	out := make([]byte, 0, crop.W*crop.H*4)
	for y := range crop.H {
		off := src.PixOffset(crop.X, crop.Y+y)
		out = append(out, src.Pix[off:off+crop.W*4]...)
	}
	return out
}

// packSpriteAtlasPage packs items, already in packing order, onto one minimal page and draws it.
func packSpriteAtlasPage(items []*preparedSprite, maxSize int, opts SpriteAtlasOptions) (*SpriteAtlasResult, bool) {
	rotate := opts.Rotate != SpriteRotateNone
	minW, minH := 1, 1
	totalExtrudedArea := 0
	sourceArea := 0
	packedArea := 0
	aliases := 0
	for _, sp := range items {
		extW := sp.crop.W + 2*opts.Extrude
		extH := sp.crop.H + 2*opts.Extrude
		if rotate {
			// A rotated sprite needs only its shorter side across the page.
			extW = min(extW, extH)
			extH = extW
		}
		minW = max(minW, extW)
		minH = max(minH, extH)
		totalExtrudedArea += (sp.crop.W + 2*opts.Extrude) * (sp.crop.H + 2*opts.Extrude)
		sourceArea += sp.srcW * sp.srcH
		packedArea += sp.crop.W * sp.crop.H
		for _, a := range sp.aliases {
			sourceArea += a.srcW * a.srcH
			aliases++
		}
	}

	var (
		atlasW, atlasH int
		placements     []placedSprite
		ok             bool
	)

	if opts.Pow2 {
		atlasW, atlasH, placements, ok = packMinimalPow2(items, minW, minH, totalExtrudedArea, maxSize, opts.Pad, rotate)
	} else {
		atlasW, atlasH, placements, ok = packMinimalTight(items, minW, minH, totalExtrudedArea, maxSize, opts.Pad, opts.Extrude, rotate)
	}
	if !ok {
		return nil, false
	}

	atlas := image.NewNRGBA(image.Rect(0, 0, atlasW, atlasH))
	entries := make([]SpriteAtlasEntry, 0, len(placements)+aliases)
	invW := 1.0 / float64(atlasW)
	invH := 1.0 / float64(atlasH)

	for _, p := range placements {
		sp := p.sprite
		fx := p.x + opts.Extrude
		fy := p.y + opts.Extrude
		if p.rotated {
			turned := rotateSpriteCrop(sp.src, sp.crop, opts.Rotate)
			blitSpriteWithExtrude(atlas, turned, SpriteRect{W: sp.crop.H, H: sp.crop.W}, fx, fy, opts.Extrude)
		} else {
			blitSpriteWithExtrude(atlas, sp.src, sp.crop, fx, fy, opts.Extrude)
		}
		fw, fh := p.footprint()

		e := SpriteAtlasEntry{
			Name: sp.name,
			Frame: SpriteRect{
				X: fx,
				Y: fy,
				W: sp.crop.W,
				H: sp.crop.H,
			},
			Rotated:          p.rotated,
			Trimmed:          sp.trimmed,
			SpriteSourceSize: sp.crop,
			SourceSize: SpriteSize{
				W: sp.srcW,
				H: sp.srcH,
			},
			UV: [4]float64{
				roundUV(float64(fx) * invW),
				roundUV(float64(fy) * invH),
				roundUV(float64(fx+fw) * invW),
				roundUV(float64(fy+fh) * invH),
			},
		}
		entries = append(entries, e)
		for _, a := range sp.aliases {
			ae := e
			ae.Name = a.name
			ae.Trimmed = a.trimmed
			ae.SpriteSourceSize = a.crop
			ae.SourceSize = SpriteSize{W: a.srcW, H: a.srcH}
			ae.AliasOf = sp.name
			entries = append(entries, ae)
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

	res := &SpriteAtlasResult{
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
		Aliases:      aliases,
	}
	if slices.ContainsFunc(entries, func(e SpriteAtlasEntry) bool { return e.Rotated }) {
		res.Rotation = opts.Rotate
	}
	return res, true
}

// rotateSpriteCrop returns crop of src turned 90 degrees in dir: crop.H wide and crop.W tall.
func rotateSpriteCrop(src *image.NRGBA, crop SpriteRect, dir SpriteRotation) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, crop.H, crop.W))
	for sy := range crop.H {
		for sx := range crop.W {
			dx, dy := crop.H-1-sy, sx
			if dir == SpriteRotateCCW {
				dx, dy = sy, crop.W-1-sx
			}
			s := src.PixOffset(crop.X+sx, crop.Y+sy)
			d := out.PixOffset(dx, dy)
			copy(out.Pix[d:d+4], src.Pix[s:s+4])
		}
	}
	return out
}

// UnrotateSpriteFrame returns the w x h sprite that a rotated entry stores turned in dir at (x, y) of sheet, turned back upright.
func UnrotateSpriteFrame(sheet *image.NRGBA, x, y, w, h int, dir SpriteRotation) *image.NRGBA {
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for sy := range h {
		for sx := range w {
			dx, dy := h-1-sy, sx
			if dir == SpriteRotateCCW {
				dx, dy = sy, w-1-sx
			}
			s := sheet.PixOffset(x+dx, y+dy)
			d := out.PixOffset(sx, sy)
			copy(out.Pix[d:d+4], sheet.Pix[s:s+4])
		}
	}
	return out
}

// packMinimalPow2 tries candidate power-of-two atlas dimensions sorted by area and aspect ratio.
func packMinimalPow2(items []*preparedSprite, minW, minH, totalArea, maxSize, pad int, rotate bool) (int, int, []placedSprite, bool) {
	type dim struct{ w, h int }
	var candidates []dim

	startW := mediatexpack.NextPowerOfTwo(minW)
	startH := mediatexpack.NextPowerOfTwo(minH)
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
		if placed, ok := maxRectsPackBSSF(items, c.w+pad, c.h+pad, rotate); ok {
			return c.w, c.h, placed, true
		}
	}
	return 0, 0, nil, false
}

// packMinimalTight packs into a tight non-power-of-two rectangle within maxSize x maxSize.
func packMinimalTight(items []*preparedSprite, minW, minH, totalArea, maxSize, pad, extrude int, rotate bool) (int, int, []placedSprite, bool) {
	// Verify feasibility at maxSize x maxSize first.
	bestPlaced, ok := maxRectsPackBSSF(items, maxSize+pad, maxSize+pad, rotate)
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
		mediatexpack.NextPowerOfTwo(sqrtArea),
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

		placed, fits := maxRectsPackBSSF(items, w+pad, maxSize+pad, rotate)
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
		fw, fh := p.footprint()
		rx := p.x + fw + 2*extrude
		ry := p.y + fh + 2*extrude
		if rx > w {
			w = rx
		}
		if ry > h {
			h = ry
		}
	}
	return w, h
}

// maxRectsPackBSSF runs MaxRects Best-Short-Side-Fit bin packing into binW x binH, turning a sprite 90 degrees when rotate allows and that scores strictly better.
func maxRectsPackBSSF(items []*preparedSprite, binW, binH int, rotate bool) ([]placedSprite, bool) {
	placed, rest := maxRectsPlace(items, binW, binH, rotate, false)
	return placed, len(rest) == 0
}

// maxRectsFill places what it can of items into binW x binH in order, skipping sprites that no longer fit, and returns them and the rest in their order.
func maxRectsFill(items []*preparedSprite, binW, binH int, rotate bool) ([]placedSprite, []*preparedSprite) {
	return maxRectsPlace(items, binW, binH, rotate, true)
}

func maxRectsPlace(items []*preparedSprite, binW, binH int, rotate, skip bool) ([]placedSprite, []*preparedSprite) {
	freeRects := []maxRect{{x: 0, y: 0, w: binW, h: binH}}
	placed := make([]placedSprite, 0, len(items))
	var rest []*preparedSprite

	for i, sp := range items {
		bestIdx := -1
		bestShort := math.MaxInt
		bestLong := math.MaxInt
		bestX, bestY := 0, 0
		bestRot := false

		consider := func(fr maxRect, idx, bw, bh int, rot bool) {
			if bw > fr.w || bh > fr.h {
				return
			}
			remX := fr.w - bw
			remY := fr.h - bh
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
				bestRot = rot
			}
		}
		for idx, fr := range freeRects {
			consider(fr, idx, sp.boxW, sp.boxH, false)
			if rotate && sp.boxW != sp.boxH {
				consider(fr, idx, sp.boxH, sp.boxW, true)
			}
		}

		if bestIdx < 0 {
			if !skip {
				return nil, items[i:]
			}
			rest = append(rest, sp)
			continue
		}

		used := maxRect{x: bestX, y: bestY, w: sp.boxW, h: sp.boxH}
		if bestRot {
			used.w, used.h = sp.boxH, sp.boxW
		}
		placed = append(placed, placedSprite{sprite: sp, x: bestX, y: bestY, rotated: bestRot})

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

	return placed, rest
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

// jsonSpriteAtlasManifest is kiln's own atlas JSON: Scale is the variant's scale, and Rotation is "cw" when some sprites are stored turned 90 degrees clockwise.
type jsonSpriteAtlasManifest struct {
	Image        string  `json:"image"`
	Width        int     `json:"width"`
	Height       int     `json:"height"`
	Efficiency   float64 `json:"efficiency"`
	TrimSavedPct float64 `json:"trimSavedPct"`
	Trimmed      bool    `json:"trimmed"`
	Pow2         bool    `json:"pow2"`
	Pad          int     `json:"pad"`
	Extrude      int     `json:"extrude"`
	Scale        float64 `json:"scale,omitempty"`
	Rotation     string  `json:"rotation,omitempty"`
	// Packing, PolygonArea and RectArea record which packer a -polygon atlas kept and the sheet area each reached.
	Packing     string             `json:"packing,omitempty"`
	PolygonArea int                `json:"polygonArea,omitempty"`
	RectArea    int                `json:"rectArea,omitempty"`
	Sprites     []SpriteAtlasEntry `json:"sprites"`
}

type phaserFrame struct {
	Frame            SpriteRect `json:"frame"`
	Rotated          bool       `json:"rotated"`
	Trimmed          bool       `json:"trimmed"`
	SpriteSourceSize SpriteRect `json:"spriteSourceSize"`
	SourceSize       SpriteSize `json:"sourceSize"`
	// Vertices, VerticesUV and Triangles are TexturePacker's polygon mesh: points in pixels of the untrimmed source and of the sheet, and triangles indexing them.
	Vertices   [][2]int `json:"vertices,omitempty"`
	VerticesUV [][2]int `json:"verticesUV,omitempty"`
	Triangles  [][3]int `json:"triangles,omitempty"`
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
	// Vertices and Triangles are the sprite's mesh for Sprite.OverrideGeometry, flat as kiln cardfit's unity sidecar writes them: x, y pairs in Sprite.rect space (y up) and counter-clockwise triangle indices.
	Vertices  []int `json:"vertices,omitempty"`
	Triangles []int `json:"triangles,omitempty"`
}

type unityAtlasManifest struct {
	Texture string             `json:"texture"`
	Width   int                `json:"width"`
	Height  int                `json:"height"`
	Origin  string             `json:"origin"`
	Sprites []unitySpriteEntry `json:"sprites"`
}

// EncodeSpriteAtlasMetadata encodes one atlas page's metadata in format (SpriteAtlasFormats) and returns the formatted bytes and file extension. It refuses rotated sprites a format cannot describe or that were turned the other way than its readers turn them back (SpriteAtlasFormatRotation).
func EncodeSpriteAtlasMetadata(res *SpriteAtlasResult, format, imageFile string) ([]byte, string, error) {
	if res == nil {
		return nil, "", fmt.Errorf("nil sprite atlas result")
	}
	fmtName, err := ParseSpriteAtlasFormat(format)
	if err != nil {
		return nil, "", err
	}
	if err := checkSpriteAtlasRotation(res, fmtName); err != nil {
		return nil, "", err
	}
	if err := checkSpriteAtlasMeshes(res, fmtName); err != nil {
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
			Scale:        res.Scale,
			Packing:      res.Packing,
			PolygonArea:  res.PolygonArea,
			RectArea:     res.RectArea,
			Sprites:      res.Entries,
		}
		if res.Rotation == SpriteRotateCW {
			doc.Rotation = "cw"
		}
		b, err := marshalIndentedJSON(doc)
		return b, ".json", err

	case SpriteAtlasFormatPhaser:
		frames := make(map[string]phaserFrame, len(res.Entries))
		for _, e := range res.Entries {
			frames[e.Name] = phaserFrame{
				Frame:            e.Frame,
				Rotated:          e.Rotated,
				Trimmed:          e.Trimmed,
				SpriteSourceSize: e.SpriteSourceSize,
				SourceSize:       e.SourceSize,
				Vertices:         e.Vertices,
				VerticesUV:       e.VerticesUV,
				Triangles:        e.Triangles,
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
				Scale:   formatSpriteScale(res.Scale),
			},
		}
		b, err := marshalIndentedJSON(doc)
		return b, ".json", err

	case SpriteAtlasFormatGodot, SpriteAtlasFormatLibGDX, SpriteAtlasFormatSpine:
		return EncodeSpriteAtlasPages([]*SpriteAtlasResult{res}, fmtName, []string{imageFile})

	case SpriteAtlasFormatStarling:
		return encodeStarlingXML(res, imageFile), ".xml", nil

	case SpriteAtlasFormatCocos2d:
		return encodeCocos2dPlist(res, imageFile), ".plist", nil

	case SpriteAtlasFormatNSGo:
		b, err := encodeNSGoAtlas(res, imageFile)
		return b, ".json", err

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
			var verts, tris []int
			for _, v := range e.Vertices {
				verts = append(verts, v[0]-e.SpriteSourceSize.X, e.SpriteSourceSize.Y+e.SpriteSourceSize.H-v[1])
			}
			for _, t := range e.Triangles {
				// Flipping y reverses the winding.
				tris = append(tris, t[0], t[2], t[1])
			}
			sprites[i] = unitySpriteEntry{
				Vertices:  verts,
				Triangles: tris,
				Name:      e.Name,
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

// EncodeSpriteAtlasPages encodes every page of a multipack atlas in one file for a format that describes several pages (SpriteAtlasFormatMultiPage); imageFiles name the pages' images in order.
func EncodeSpriteAtlasPages(pages []*SpriteAtlasResult, format string, imageFiles []string) ([]byte, string, error) {
	fmtName, err := ParseSpriteAtlasFormat(format)
	if err != nil {
		return nil, "", err
	}
	if !SpriteAtlasFormatMultiPage(fmtName) {
		return nil, "", fmt.Errorf("atlas format %q writes one file per page", fmtName)
	}
	if len(pages) == 0 || len(pages) != len(imageFiles) {
		return nil, "", fmt.Errorf("atlas has %d pages and %d page images", len(pages), len(imageFiles))
	}
	for _, p := range pages {
		if p == nil {
			return nil, "", fmt.Errorf("nil sprite atlas page")
		}
		if err := checkSpriteAtlasRotation(p, fmtName); err != nil {
			return nil, "", err
		}
		if err := checkSpriteAtlasMeshes(p, fmtName); err != nil {
			return nil, "", err
		}
	}
	switch fmtName {
	case SpriteAtlasFormatGodot:
		return encodeGodotTres(pages, imageFiles), ".tres", nil
	default:
		b, err := encodeSpriteLibGDXAtlas(pages, imageFiles, fmtName == SpriteAtlasFormatLibGDX)
		return b, ".atlas", err
	}
}

// checkSpriteAtlasRotation refuses a page with rotated sprites in a format that cannot describe them or whose readers turn them back the other way.
// checkSpriteAtlasMeshes refuses a polygon-packed page, whose rectangles overlap, in a format without meshes.
func checkSpriteAtlasMeshes(res *SpriteAtlasResult, format string) error {
	if res.Packing == SpritePackingPolygon && !SpriteAtlasFormatMeshes(format) {
		return fmt.Errorf("atlas format %q has no sprite meshes, which a polygon-packed atlas needs; use json, phaser, unity or cocos2d", format)
	}
	return nil
}

func checkSpriteAtlasRotation(res *SpriteAtlasResult, format string) error {
	if !slices.ContainsFunc(res.Entries, func(e SpriteAtlasEntry) bool { return e.Rotated || e.Rotation != 0 }) {
		return nil
	}
	want, err := SpriteAtlasFormatRotation(format)
	if err != nil {
		return err
	}
	if res.Rotation != want {
		return fmt.Errorf("atlas format %q reads rotated sprites turned the other way; pack for it", format)
	}
	return nil
}

func encodeGodotTres(pages []*SpriteAtlasResult, imageFiles []string) []byte {
	type pageEntry struct {
		e    SpriteAtlasEntry
		page int
	}
	var entries []pageEntry
	for i, p := range pages {
		for _, e := range p.Entries {
			entries = append(entries, pageEntry{e, i})
		}
	}
	slices.SortStableFunc(entries, func(a, b pageEntry) int { return strings.Compare(a.e.Name, b.e.Name) })

	var buf bytes.Buffer
	loadSteps := len(entries) + len(pages) + 1
	fmt.Fprintf(&buf, "[gd_resource type=\"SpriteFrames\" load_steps=%d format=3]\n\n", loadSteps)
	for i, img := range imageFiles {
		fmt.Fprintf(&buf, "[ext_resource type=\"Texture2D\" path=\"res://%s\" id=\"%d_atlas\"]\n\n", img, i+1)
	}

	ids := make([]string, len(entries))
	for i, pe := range entries {
		e := pe.e
		id := fmt.Sprintf("AtlasTexture_%d_%s", i+1, sanitizeGodotID(e.Name))
		ids[i] = id
		fmt.Fprintf(&buf, "[sub_resource type=\"AtlasTexture\" id=\"%s\"]\n", id)
		fmt.Fprintf(&buf, "atlas = ExtResource(\"%d_atlas\")\n", pe.page+1)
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
