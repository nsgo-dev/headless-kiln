package scene

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

const (
	// DefaultMaterialAtlasSize is the default square resolution in pixels for BuildMaterialAtlas.
	DefaultMaterialAtlasSize = 1024
	// DefaultMaterialAtlasMargin is the default per-tile edge-padding gutter in pixels.
	DefaultMaterialAtlasMargin = 4
	// MaxMaterialAtlasSize is the maximum supported atlas resolution per side.
	MaxMaterialAtlasSize = 8192

	solidSwatchNaturalSize = 32
	minAtlasTilePixels     = 4
)

// MaterialAtlasOptions controls BuildMaterialAtlas.
type MaterialAtlasOptions struct {
	// Size is the square atlas width and height in pixels (defaults to DefaultMaterialAtlasSize when <= 0).
	Size int
	// Margin is the edge-padding gutter in pixels around each packed tile (>= 0).
	Margin int
	// JoinParts merges compatible static un-animated rigid parts into a single draw call
	// after assigning the combined atlas material.
	JoinParts bool
	// KeepSkins, with JoinParts, also merges the skinned parts that deform with one skeleton, keeping their joints, weights and skin.
	KeepSkins bool
	// Mode chooses how the atlas is built (empty selects MaterialAtlasRemap).
	Mode MaterialAtlasMode
	// Emissive and Opacity add an emissive atlas and a grayscale opacity atlas to the basecolor, normal and ORM ones.
	Emissive, Opacity bool
	// RebakeSource, in rebake mode, is the scene the atlas is baked from instead of b's own parts, such as the parts b was decimated from, with RebakeReach the distance in metres each texel's ray reaches out from and in past b's surface to find it.
	RebakeSource *scenemodel.Built
	RebakeReach  float64
}

// MaterialAtlasMode chooses how BuildMaterialAtlas fills the atlas.
type MaterialAtlasMode string

const (
	// MaterialAtlasRemap copies one unit square of each material into its own tile and squeezes every part's UVs into that tile, so UVs outside [0, 1] wrap per vertex.
	MaterialAtlasRemap MaterialAtlasMode = "remap"
	// MaterialAtlasRebake unwraps a fresh UV0 over every part and bakes each texel from the source material read through the part's original UVs and sampler, so tiling materials repeat as they did.
	MaterialAtlasRebake MaterialAtlasMode = "rebake"
)

// ParseMaterialAtlasMode parses a -mode value; an empty one selects MaterialAtlasRemap.
func ParseMaterialAtlasMode(s string) (MaterialAtlasMode, error) {
	switch MaterialAtlasMode(strings.ToLower(strings.TrimSpace(s))) {
	case "", MaterialAtlasRemap:
		return MaterialAtlasRemap, nil
	case MaterialAtlasRebake:
		return MaterialAtlasRebake, nil
	}
	return "", fmt.Errorf("unknown atlas mode %q (valid: remap, rebake)", s)
}

// AtlasTileRect records the packed pixel rectangle and normalized UV bounds of one material in the atlas.
type AtlasTileRect struct {
	Material string     `json:"material"`
	Textured bool       `json:"textured"`
	X        int        `json:"x"`
	Y        int        `json:"y"`
	Width    int        `json:"width"`
	Height   int        `json:"height"`
	UVMin    [2]float64 `json:"uvMin"`
	UVMax    [2]float64 `json:"uvMax"`
}

// MaterialAtlasReport summarizes before/after counts and per-material tile layout from BuildMaterialAtlas.
type MaterialAtlasReport struct {
	MaterialsBefore int             `json:"materialsBefore"`
	MaterialsAfter  int             `json:"materialsAfter"`
	DrawCallsBefore int             `json:"drawCallsBefore"`
	DrawCallsAfter  int             `json:"drawCallsAfter"`
	AtlasSize       int             `json:"atlasSize"`
	Margin          int             `json:"margin"`
	HasNormalAtlas  bool            `json:"hasNormalAtlas"`
	HasORMAtlas     bool            `json:"hasORMAtlas"`
	HasEmissive     bool            `json:"hasEmissiveAtlas,omitempty"`
	HasOpacity      bool            `json:"hasOpacityAtlas,omitempty"`
	Mode            string          `json:"mode,omitempty"`
	Tiles           []AtlasTileRect `json:"tiles"`
}

// MaterialAtlasResult holds the baked atlas images and summary report from BuildMaterialAtlas.
type MaterialAtlasResult struct {
	Report    MaterialAtlasReport
	BaseColor *image.NRGBA
	Normal    *image.NRGBA
	ORM       *image.NRGBA
	Emissive  *image.NRGBA
	Opacity   *image.NRGBA
	// Diagnostics lists what the atlas could not carry over from the source materials and parts.
	Diagnostics []diag.Diagnostic
}

type atlasMaterialSlot struct {
	index    int
	name     string
	mat      scenemodel.Material
	textured bool
	natW     int
	natH     int
}

type atlasPackedTile struct {
	x, y, w, h int
}

// BuildMaterialAtlas packs all unique materials across b's drawables (both textured PBR
// materials and solid-color materials) into a single texture atlas, composites combined
// BaseColor, optional Normal, and optional ORM maps with edge-padding dilation, remaps
// every part's UV0 into its packed tile, regenerates glTF tangents, assigns the single
// combined PBR material to all parts, and optionally merges static un-animated parts into
// a single draw call.
func BuildMaterialAtlas(b *scenemodel.Built, opts MaterialAtlasOptions) (MaterialAtlasResult, error) {
	var res MaterialAtlasResult
	if b == nil {
		return res, errors.New("atlas: nil built scene")
	}

	size := opts.Size
	if size <= 0 {
		size = DefaultMaterialAtlasSize
	}
	if size < 16 || size > MaxMaterialAtlasSize {
		return res, fmt.Errorf("atlas: size must be between 16 and %d, got %d", MaxMaterialAtlasSize, size)
	}
	if opts.Margin < 0 {
		return res, fmt.Errorf("atlas: margin must be >= 0, got %d", opts.Margin)
	}
	if opts.Margin*2 >= size {
		return res, fmt.Errorf("atlas: margin %d is too large for %dpx atlas", opts.Margin, size)
	}
	mode, err := ParseMaterialAtlasMode(string(opts.Mode))
	if err != nil {
		return res, fmt.Errorf("atlas: %w", err)
	}
	if mode == MaterialAtlasRebake {
		opts.Size = size
		return rebakeMaterialAtlas(b, opts)
	}

	hydrateMaterialNames(b)

	type partEntry struct {
		d    *scenemodel.Drawable
		pi   int
		slot int
	}

	var (
		slots          []atlasMaterialSlot
		entries        []partEntry
		seenMatIDs     = map[uint32]bool{}
		matIDToSlot    = map[uint32]int{}
		texHashCache   = map[*scenemodel.Texture][32]byte{}
		drawCallsStart int
	)

	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			drawCallsStart++
			seenMatIDs[p.MaterialID] = true

			slotIdx, ok := matIDToSlot[p.MaterialID]
			if !ok {
				// Deduplicate identical materials with different MaterialIDs so they share one tile.
				found := -1
				for i := range slots {
					if materialsApproxEqual(slots[i].mat, p.Material, 1e-6, texHashCache) {
						found = i
						break
					}
				}
				if found >= 0 {
					slotIdx = found
				} else {
					slotIdx = len(slots)
					textured, natW, natH := materialNaturalTileSize(p.Material)
					name := p.Material.Name
					if name == "" {
						name = fmt.Sprintf("material_%d", p.MaterialID)
					}
					slots = append(slots, atlasMaterialSlot{
						index:    slotIdx,
						name:     name,
						mat:      p.Material,
						textured: textured,
						natW:     natW,
						natH:     natH,
					})
				}
				matIDToSlot[p.MaterialID] = slotIdx
			}
			entries = append(entries, partEntry{d: d, pi: pi, slot: slotIdx})
		}
	}

	if len(slots) == 0 {
		return res, errors.New("atlas: model has no mesh parts to combine")
	}

	packed, err := packMaterialSlotsSkyline(slots, size, opts.Margin)
	if err != nil {
		return res, err
	}

	// Determine whether Normal and ORM atlases are required.
	hasNormal := false
	hasORM := false
	refRough := slots[0].mat.Roughness
	refMetal := slots[0].mat.Metallic
	for _, s := range slots {
		if hasTextureImage(s.mat.NormalTexture) {
			hasNormal = true
		}
		if hasTextureImage(s.mat.MetallicRoughnessTexture) ||
			hasTextureImage(s.mat.RoughnessTexture) ||
			hasTextureImage(s.mat.OcclusionTexture) {
			hasORM = true
		}
		if math.Abs(float64(s.mat.Roughness-refRough)) > 1e-4 ||
			math.Abs(float64(s.mat.Metallic-refMetal)) > 1e-4 {
			hasORM = true
		}
	}

	// Allocate and initialize atlas images.
	baseImg := image.NewNRGBA(image.Rect(0, 0, size, size))
	fillNRGBA(baseImg, color.NRGBA{R: 0, G: 0, B: 0, A: 255})

	var normImg *image.NRGBA
	if hasNormal {
		normImg = image.NewNRGBA(image.Rect(0, 0, size, size))
		fillNRGBA(normImg, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
	}

	var ormImg *image.NRGBA
	if hasORM {
		ormImg = image.NewNRGBA(image.Rect(0, 0, size, size))
		fillNRGBA(ormImg, color.NRGBA{R: 255, G: 255, B: 0, A: 255})
	}

	// The emissive atlas holds each material's emission over the strongest factor, which the combined material carries.
	var emiImg, opImg *image.NRGBA
	emiFactor := 0.0
	if opts.Emissive {
		emiImg = image.NewNRGBA(image.Rect(0, 0, size, size))
		fillNRGBA(emiImg, color.NRGBA{A: 255})
		for _, s := range slots {
			emiFactor = max(emiFactor, float64(s.mat.Emissive.X), float64(s.mat.Emissive.Y), float64(s.mat.Emissive.Z))
		}
	}
	if opts.Opacity {
		opImg = image.NewNRGBA(image.Rect(0, 0, size, size))
		fillNRGBA(opImg, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}

	// Composite every material slot into its packed tile and apply edge-padding dilation.
	tiles := make([]AtlasTileRect, len(slots))
	fs := float64(size)
	for i, s := range slots {
		pt := packed[i]
		compositeBaseColorTile(baseImg, pt, s.mat)
		if opts.Margin > 0 {
			dilateAtlasTile(baseImg, pt, opts.Margin)
		}
		if normImg != nil {
			compositeNormalTile(normImg, pt, s.mat)
			if opts.Margin > 0 {
				dilateAtlasTile(normImg, pt, opts.Margin)
			}
		}
		if ormImg != nil {
			compositeORMTile(ormImg, pt, s.mat)
			if opts.Margin > 0 {
				dilateAtlasTile(ormImg, pt, opts.Margin)
			}
		}
		if emiImg != nil {
			compositeEmissiveTile(emiImg, pt, s.mat, emiFactor)
			if opts.Margin > 0 {
				dilateAtlasTile(emiImg, pt, opts.Margin)
			}
		}
		if opImg != nil {
			compositeOpacityTile(opImg, pt, s.mat)
			if opts.Margin > 0 {
				dilateAtlasTile(opImg, pt, opts.Margin)
			}
		}
		tiles[i] = AtlasTileRect{
			Material: s.name,
			Textured: s.textured,
			X:        pt.x,
			Y:        pt.y,
			Width:    pt.w,
			Height:   pt.h,
			UVMin:    [2]float64{round6Atlas(float64(pt.x) / fs), round6Atlas(float64(pt.y) / fs)},
			UVMax:    [2]float64{round6Atlas(float64(pt.x+pt.w) / fs), round6Atlas(float64(pt.y+pt.h) / fs)},
		}
	}

	// Build the single combined PBR atlas material.
	combinedMat := buildCombinedAtlasMaterial(slots, baseImg, normImg, ormImg)
	if emiImg != nil && emiFactor > 0 {
		f := float32(emiFactor)
		combinedMat.EmissiveTexture = &scenemodel.Texture{Name: "atlas_emissive.png", Image: emiImg, Mipmaps: true, Sampler: atlasClampSampler()}
		combinedMat.Emissive = math3d.Vec3{X: f, Y: f, Z: f}
	}

	// Remap UV0 on every part, regenerate tangents, and assign the combined material.
	for _, e := range entries {
		p := &e.d.Parts[e.pi]
		pt := packed[e.slot]
		u0 := float64(pt.x) / fs
		v0 := float64(pt.y) / fs
		u1 := float64(pt.x+pt.w) / fs
		v1 := float64(pt.y+pt.h) / fs

		remapPartUVsToTile(&p.Mesh, u0, v0, u1, v1)
		if err := regeneratePartTangents(&p.Mesh); err != nil {
			return res, fmt.Errorf("atlas: %s part %d tangents: %w", e.d.Object, e.pi, err)
		}
		// Every detail level reads the same tile through the same wrap, so a coarser level samples the texels its finest one does. The levels are copied first, as instances of one mesh may share them.
		p.LODs = slices.Clone(p.LODs)
		for li := range p.LODs {
			lm := &p.LODs[li].Mesh
			remapPartUVsToTile(lm, u0, v0, u1, v1)
			if err := regeneratePartTangents(lm); err != nil {
				return res, fmt.Errorf("atlas: %s part %d LOD %d tangents: %w", e.d.Object, e.pi, li, err)
			}
		}
		p.Material = combinedMat
		p.MaterialID = 1
	}

	if opts.JoinParts {
		joinPartsByMaterial(b)
		if opts.KeepSkins {
			joinSkinnedParts(b)
		}
	}

	materialsAfter, drawCallsAfter := renumberAtlasParts(b)
	res = MaterialAtlasResult{
		Report: MaterialAtlasReport{
			MaterialsBefore: len(seenMatIDs),
			MaterialsAfter:  materialsAfter,
			DrawCallsBefore: drawCallsStart,
			DrawCallsAfter:  drawCallsAfter,
			AtlasSize:       size,
			Margin:          opts.Margin,
			HasNormalAtlas:  hasNormal,
			HasORMAtlas:     hasORM,
			HasEmissive:     emiImg != nil,
			HasOpacity:      opImg != nil,
			Tiles:           tiles,
		},
		BaseColor: baseImg,
		Normal:    normImg,
		ORM:       ormImg,
		Emissive:  emiImg,
		Opacity:   opImg,
	}
	return res, nil
}

// renumberAtlasParts gives every part a fresh MeshID from 1, which its finest detail level shares, then each coarser level one after them, and returns the number of distinct materials and draw calls left.
func renumberAtlasParts(b *scenemodel.Built) (materials, drawCalls int) {
	finalMats := map[uint32]bool{}
	var nextMesh uint32 = 1
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			d.Parts[pi].MeshID = nextMesh
			nextMesh++
			finalMats[d.Parts[pi].MaterialID] = true
			drawCalls++
		}
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			if len(d.Parts[pi].LODs) == 0 {
				continue
			}
			lods := slices.Clone(d.Parts[pi].LODs)
			d.Parts[pi].LODs = lods
			for li := range lods {
				if li == 0 {
					lods[li].MeshID = d.Parts[pi].MeshID
					continue
				}
				lods[li].MeshID = nextMesh
				nextMesh++
			}
		}
	}
	b.Meshes = int(nextMesh - 1)
	b.Materials = len(finalMats)
	return len(finalMats), drawCalls
}

func hasTextureImage(t *scenemodel.Texture) bool {
	if t == nil || t.Image == nil {
		return false
	}
	b := t.Image.Bounds()
	return b.Dx() > 0 && b.Dy() > 0
}

func materialNaturalTileSize(m scenemodel.Material) (textured bool, w, h int) {
	texs := []*scenemodel.Texture{
		m.BaseColorTexture,
		m.NormalTexture,
		m.MetallicRoughnessTexture,
		m.RoughnessTexture,
		m.OcclusionTexture,
	}
	for _, t := range texs {
		if !hasTextureImage(t) {
			continue
		}
		b := t.Image.Bounds()
		textured = true
		if b.Dx() > w {
			w = b.Dx()
		}
		if b.Dy() > h {
			h = b.Dy()
		}
	}
	if !textured {
		return false, solidSwatchNaturalSize, solidSwatchNaturalSize
	}
	return true, max(w, 1), max(h, 1)
}

// packMaterialSlotsSkyline packs all material slots into a square size x size atlas with
// margin pixels of exclusive padding on every side of each tile. It binary-searches for
// the largest uniform scale factor that fits every slot without rotation so normal maps
// stay tangent-space aligned.
func packMaterialSlotsSkyline(slots []atlasMaterialSlot, size, margin int) ([]atlasPackedTile, error) {
	minTile := minAtlasTilePixels
	if size-2*margin < minTile {
		minTile = max(size-2*margin, 1)
	}

	tryScale := func(scale float64, floorMin int) ([]atlasPackedTile, bool) {
		ws := make([]int, len(slots))
		hs := make([]int, len(slots))
		for i, s := range slots {
			tw := int(math.Floor(float64(s.natW) * scale))
			th := int(math.Floor(float64(s.natH) * scale))
			if tw < floorMin {
				tw = floorMin
			}
			if th < floorMin {
				th = floorMin
			}
			ws[i] = tw
			hs[i] = th
		}
		return skylinePackTiles(ws, hs, size, margin)
	}

	totalArea := 0.0
	for _, s := range slots {
		totalArea += float64(s.natW) * float64(s.natH)
	}
	hi := float64(size) / math.Sqrt(max(totalArea, 1))
	// Ensure hi is strictly above what can fit.
	for range 16 {
		if _, ok := tryScale(hi, minTile); !ok {
			break
		}
		hi *= 2
	}

	lo := hi / 64
	var best []atlasPackedTile
	found := false
	for range 32 {
		if pl, ok := tryScale(lo, minTile); ok {
			best = pl
			found = true
			break
		}
		lo /= 2
	}
	if !found {
		// Fall back to 1px minimum tile size for very dense material counts.
		minTile = 1
		if pl, ok := tryScale(0, 1); ok {
			best = pl
			found = true
			lo = 0
		} else {
			return nil, fmt.Errorf("atlas: %d materials do not fit in %dx%d atlas with %dpx margin", len(slots), size, size, margin)
		}
	}

	for range 32 {
		mid := (lo + hi) * 0.5
		if pl, ok := tryScale(mid, minTile); ok {
			lo = mid
			best = pl
		} else {
			hi = mid
		}
	}
	return best, nil
}

// skylinePackTiles places axis-aligned rectangles (ws[i] x hs[i]) with margin pixels of
// exclusive padding on every side inside a size x size bin using deterministic bottom-left
// skyline packing.
func skylinePackTiles(ws, hs []int, size, margin int) ([]atlasPackedTile, bool) {
	n := len(ws)
	type cell struct {
		i, w, h, ow, oh int
	}
	cells := make([]cell, n)
	for i := range n {
		ow := ws[i] + 2*margin
		oh := hs[i] + 2*margin
		if ow > size || oh > size {
			return nil, false
		}
		cells[i] = cell{i: i, w: ws[i], h: hs[i], ow: ow, oh: oh}
	}

	// Deterministic sort: largest height/longer side first, then area, then original index.
	slices.SortStableFunc(cells, func(a, b cell) int {
		if c := cmp.Compare(max(b.ow, b.oh), max(a.ow, a.oh)); c != 0 {
			return c
		}
		if c := cmp.Compare(b.ow*b.oh, a.ow*a.oh); c != 0 {
			return c
		}
		return cmp.Compare(a.i, b.i)
	})

	type seg struct{ x, y, w int }
	sky := []seg{{x: 0, y: 0, w: size}}

	fit := func(idx, w int) int {
		if sky[idx].x+w > size {
			return -1
		}
		y, left := 0, w
		for j := idx; left > 0; j++ {
			if j >= len(sky) {
				return -1
			}
			if sky[j].y > y {
				y = sky[j].y
			}
			left -= sky[j].w
		}
		return y
	}

	out := make([]atlasPackedTile, n)
	for _, c := range cells {
		bestIdx, bestY, bestTop := -1, 0, math.MaxInt
		for i := range sky {
			y := fit(i, c.ow)
			if y < 0 {
				break
			}
			if top := y + c.oh; top <= size && top < bestTop {
				bestIdx, bestY, bestTop = i, y, top
			}
		}
		if bestIdx < 0 {
			return nil, false
		}
		x := sky[bestIdx].x
		out[c.i] = atlasPackedTile{
			x: x + margin,
			y: bestY + margin,
			w: c.w,
			h: c.h,
		}

		// Replace skyline over [x, x+c.ow).
		var next []seg
		next = append(next, sky[:bestIdx]...)
		next = append(next, seg{x: x, y: bestY + c.oh, w: c.ow})
		for j := bestIdx; j < len(sky); j++ {
			s := sky[j]
			end := s.x + s.w
			if end <= x+c.ow {
				continue
			}
			if s.x < x+c.ow {
				s.w = end - (x + c.ow)
				s.x = x + c.ow
			}
			next = append(next, s)
		}
		sky = sky[:0]
		for _, s := range next {
			if k := len(sky); k > 0 && sky[k-1].y == s.y {
				sky[k-1].w += s.w
				continue
			}
			sky = append(sky, s)
		}
	}
	return out, true
}

func fillNRGBA(img *image.NRGBA, c color.NRGBA) {
	pix := img.Pix
	for i := 0; i < len(pix); i += 4 {
		pix[i] = c.R
		pix[i+1] = c.G
		pix[i+2] = c.B
		pix[i+3] = c.A
	}
}

func applyMaterialUVTransform(u, v float64, t render3d.UVTransform) (float64, float64) {
	sx, sy := float64(t.Scale[0]), float64(t.Scale[1])
	if sx == 0 && sy == 0 {
		sx, sy = 1, 1
	}
	return u*sx + float64(t.Offset[0]), v*sy + float64(t.Offset[1])
}

func sampleTextureBilinear(tex *scenemodel.Texture, u, v float64) (r, g, b, a float64) {
	img := tex.Image
	bounds := img.Bounds()
	w := bounds.Dx()
	h := bounds.Dy()
	if w <= 0 || h <= 0 {
		return 1, 1, 1, 1
	}

	clampU := tex.Sampler.AddressU == gpu.AddressClampToEdge
	clampV := tex.Sampler.AddressV == gpu.AddressClampToEdge

	fx := u*float64(w) - 0.5
	fy := v*float64(h) - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)

	idx := func(i, n int, clamp bool) int {
		if clamp {
			if i < 0 {
				return 0
			}
			if i >= n {
				return n - 1
			}
			return i
		}
		i %= n
		if i < 0 {
			i += n
		}
		return i
	}

	ix0 := bounds.Min.X + idx(x0, w, clampU)
	ix1 := bounds.Min.X + idx(x0+1, w, clampU)
	iy0 := bounds.Min.Y + idx(y0, h, clampV)
	iy1 := bounds.Min.Y + idx(y0+1, h, clampV)

	c00 := nrgbaAt(img, ix0, iy0)
	c10 := nrgbaAt(img, ix1, iy0)
	c01 := nrgbaAt(img, ix0, iy1)
	c11 := nrgbaAt(img, ix1, iy1)

	w00 := (1 - tx) * (1 - ty)
	w10 := tx * (1 - ty)
	w01 := (1 - tx) * ty
	w11 := tx * ty

	r = (w00*c00[0] + w10*c10[0] + w01*c01[0] + w11*c11[0]) / 255.0
	g = (w00*c00[1] + w10*c10[1] + w01*c01[1] + w11*c11[1]) / 255.0
	b = (w00*c00[2] + w10*c10[2] + w01*c01[2] + w11*c11[2]) / 255.0
	a = (w00*c00[3] + w10*c10[3] + w01*c01[3] + w11*c11[3]) / 255.0
	return r, g, b, a
}

func nrgbaAt(img image.Image, x, y int) [4]float64 {
	if n, ok := img.(*image.NRGBA); ok {
		off := n.PixOffset(x, y)
		return [4]float64{
			float64(n.Pix[off]),
			float64(n.Pix[off+1]),
			float64(n.Pix[off+2]),
			float64(n.Pix[off+3]),
		}
	}
	c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
	return [4]float64{float64(c.R), float64(c.G), float64(c.B), float64(c.A)}
}

func compositeBaseColorTile(dst *image.NRGBA, pt atlasPackedTile, m scenemodel.Material) {
	factor := m.BaseColor
	if factor == (math3d.Vec4{}) && hasTextureImage(m.BaseColorTexture) {
		factor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	}
	hasTex := hasTextureImage(m.BaseColorTexture)
	if !hasTex {
		c := color.NRGBA{
			R: linearToSRGBByte(float64(factor.X)),
			G: linearToSRGBByte(float64(factor.Y)),
			B: linearToSRGBByte(float64(factor.Z)),
			A: clampUnit8(float64(factor.W)),
		}
		for py := range pt.h {
			for px := range pt.w {
				dst.SetNRGBA(pt.x+px, pt.y+py, c)
			}
		}
		return
	}

	for py := range pt.h {
		v := (float64(py) + 0.5) / float64(pt.h)
		for px := range pt.w {
			u := (float64(px) + 0.5) / float64(pt.w)
			tu, tv := applyMaterialUVTransform(u, v, m.UVTransform)
			tr, tg, tb, ta := sampleTextureBilinear(m.BaseColorTexture, tu, tv)
			lr := srgbToLinear(tr) * float64(factor.X)
			lg := srgbToLinear(tg) * float64(factor.Y)
			lb := srgbToLinear(tb) * float64(factor.Z)
			la := ta * float64(factor.W)
			dst.SetNRGBA(pt.x+px, pt.y+py, color.NRGBA{
				R: linearToSRGBByte(lr),
				G: linearToSRGBByte(lg),
				B: linearToSRGBByte(lb),
				A: clampUnit8(la),
			})
		}
	}
}

func compositeNormalTile(dst *image.NRGBA, pt atlasPackedTile, m scenemodel.Material) {
	if !hasTextureImage(m.NormalTexture) {
		flat := color.NRGBA{R: 128, G: 128, B: 255, A: 255}
		for py := range pt.h {
			for px := range pt.w {
				dst.SetNRGBA(pt.x+px, pt.y+py, flat)
			}
		}
		return
	}
	scale := float64(m.NormalScale)
	if scale <= 0 {
		scale = 1
	}
	for py := range pt.h {
		v := (float64(py) + 0.5) / float64(pt.h)
		for px := range pt.w {
			u := (float64(px) + 0.5) / float64(pt.w)
			tu, tv := applyMaterialUVTransform(u, v, m.UVTransform)
			tr, tg, tb, _ := sampleTextureBilinear(m.NormalTexture, tu, tv)
			nx := (tr*2 - 1) * scale
			ny := (tg*2 - 1) * scale
			nz := tb*2 - 1
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if l < 1e-6 {
				nx, ny, nz = 0, 0, 1
			} else {
				nx /= l
				ny /= l
				nz /= l
			}
			dst.SetNRGBA(pt.x+px, pt.y+py, color.NRGBA{
				R: clampUnit8(nx*0.5 + 0.5),
				G: clampUnit8(ny*0.5 + 0.5),
				B: clampUnit8(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
}

func compositeORMTile(dst *image.NRGBA, pt atlasPackedTile, m scenemodel.Material) {
	hasMR := hasTextureImage(m.MetallicRoughnessTexture)
	hasRough := hasTextureImage(m.RoughnessTexture)
	hasOcc := hasTextureImage(m.OcclusionTexture)
	occStrength := float64(m.OcclusionStrength)
	if hasOcc && occStrength == 0 {
		occStrength = 1
	}

	if !hasMR && !hasRough && !hasOcc {
		c := color.NRGBA{
			R: 255,
			G: clampUnit8(float64(m.Roughness)),
			B: clampUnit8(float64(m.Metallic)),
			A: 255,
		}
		for py := range pt.h {
			for px := range pt.w {
				dst.SetNRGBA(pt.x+px, pt.y+py, c)
			}
		}
		return
	}

	for py := range pt.h {
		v := (float64(py) + 0.5) / float64(pt.h)
		for px := range pt.w {
			u := (float64(px) + 0.5) / float64(pt.w)
			tu, tv := applyMaterialUVTransform(u, v, m.UVTransform)
			ao := 1.0
			if hasOcc {
				occR, _, _, _ := sampleTextureBilinear(m.OcclusionTexture, tu, tv)
				ao = 1.0 + occStrength*(occR-1.0)
			}
			rough := float64(m.Roughness)
			metal := float64(m.Metallic)
			if hasMR {
				_, mrG, mrB, _ := sampleTextureBilinear(m.MetallicRoughnessTexture, tu, tv)
				rough *= mrG
				metal *= mrB
			} else if hasRough {
				rVal, _, _, _ := sampleTextureBilinear(m.RoughnessTexture, tu, tv)
				rough *= rVal
			}
			dst.SetNRGBA(pt.x+px, pt.y+py, color.NRGBA{
				R: clampUnit8(ao),
				G: clampUnit8(rough),
				B: clampUnit8(metal),
				A: 255,
			})
		}
	}
}

// compositeEmissiveTile writes m's emission divided by scale, the strongest emissive factor of the atlas, as sRGB.
func compositeEmissiveTile(dst *image.NRGBA, pt atlasPackedTile, m scenemodel.Material, scale float64) {
	f := [3]float64{float64(m.Emissive.X), float64(m.Emissive.Y), float64(m.Emissive.Z)}
	if scale > 0 {
		for i := range f {
			f[i] = max(f[i], 0) / scale
		}
	} else {
		f = [3]float64{}
	}
	hasTex := hasTextureImage(m.EmissiveTexture)
	for py := range pt.h {
		v := (float64(py) + 0.5) / float64(pt.h)
		for px := range pt.w {
			r, g, b := 1.0, 1.0, 1.0
			if hasTex {
				u := (float64(px) + 0.5) / float64(pt.w)
				tu, tv := applyMaterialUVTransform(u, v, m.UVTransform)
				tr, tg, tb, _ := sampleTextureBilinear(m.EmissiveTexture, tu, tv)
				r, g, b = srgbToLinear(tr), srgbToLinear(tg), srgbToLinear(tb)
			}
			dst.SetNRGBA(pt.x+px, pt.y+py, color.NRGBA{
				R: linearToSRGBByte(r * f[0]),
				G: linearToSRGBByte(g * f[1]),
				B: linearToSRGBByte(b * f[2]),
				A: 255,
			})
		}
	}
}

// compositeOpacityTile writes m's alpha, its base color factor's times its base color texture's, as gray.
func compositeOpacityTile(dst *image.NRGBA, pt atlasPackedTile, m scenemodel.Material) {
	alpha := float64(m.BaseColor.W)
	hasTex := hasTextureImage(m.BaseColorTexture)
	if m.BaseColor == (math3d.Vec4{}) && hasTex {
		alpha = 1
	}
	for py := range pt.h {
		v := (float64(py) + 0.5) / float64(pt.h)
		for px := range pt.w {
			a := alpha
			if hasTex {
				u := (float64(px) + 0.5) / float64(pt.w)
				tu, tv := applyMaterialUVTransform(u, v, m.UVTransform)
				_, _, _, ta := sampleTextureBilinear(m.BaseColorTexture, tu, tv)
				a *= ta
			}
			g := clampUnit8(a)
			dst.SetNRGBA(pt.x+px, pt.y+py, color.NRGBA{R: g, G: g, B: g, A: 255})
		}
	}
}

// dilateAtlasTile extends the border texels of pt outward by margin pixels in all
// directions within pt's reserved gutter so mipmap filtering never bleeds across tiles.
func dilateAtlasTile(img *image.NRGBA, pt atlasPackedTile, margin int) {
	if margin <= 0 || pt.w <= 0 || pt.h <= 0 {
		return
	}
	b := img.Bounds()
	x0 := max(pt.x-margin, b.Min.X)
	y0 := max(pt.y-margin, b.Min.Y)
	x1 := min(pt.x+pt.w+margin, b.Max.X)
	y1 := min(pt.y+pt.h+margin, b.Max.Y)

	maxCX := pt.x + pt.w - 1
	maxCY := pt.y + pt.h - 1

	for y := y0; y < y1; y++ {
		cy := min(max(y, pt.y), maxCY)
		for x := x0; x < x1; x++ {
			if x >= pt.x && x <= maxCX && y >= pt.y && y <= maxCY {
				continue
			}
			cx := min(max(x, pt.x), maxCX)
			img.SetNRGBA(x, y, img.NRGBAAt(cx, cy))
		}
	}
}

func atlasClampSampler() render3d.SamplerOptions {
	return render3d.SamplerOptions{
		MinFilter:    gpu.FilterLinear,
		MagFilter:    gpu.FilterLinear,
		MipmapFilter: gpu.FilterLinear,
		AddressU:     gpu.AddressClampToEdge,
		AddressV:     gpu.AddressClampToEdge,
	}
}

func buildCombinedAtlasMaterial(slots []atlasMaterialSlot, baseImg, normImg, ormImg *image.NRGBA) scenemodel.Material {
	sampler := atlasClampSampler()
	mat := scenemodel.Material{
		Name:      "atlas_material",
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness: slots[0].mat.Roughness,
		Metallic:  slots[0].mat.Metallic,
		BaseColorTexture: &scenemodel.Texture{
			Name:    "atlas_basecolor.png",
			Image:   baseImg,
			Mipmaps: true,
			Sampler: sampler,
		},
	}

	if normImg != nil {
		mat.NormalTexture = &scenemodel.Texture{
			Name:    "atlas_normal.png",
			Image:   normImg,
			Mipmaps: true,
			Sampler: sampler,
		}
		mat.NormalScale = 1
	}

	if ormImg != nil {
		ormTex := &scenemodel.Texture{
			Name:    "atlas_orm.png",
			Image:   ormImg,
			Mipmaps: true,
			Sampler: sampler,
		}
		mat.Roughness = 1
		mat.Metallic = 1
		mat.MetallicRoughnessTexture = ormTex
		mat.OcclusionTexture = ormTex
		mat.OcclusionStrength = 1
	}

	for _, s := range slots {
		if s.mat.DoubleSided {
			mat.DoubleSided = true
		}
		if s.mat.AlphaMode == render3d.AlphaBlend {
			mat.AlphaMode = render3d.AlphaBlend
		} else if s.mat.AlphaMode == render3d.AlphaMask && mat.AlphaMode != render3d.AlphaBlend {
			mat.AlphaMode = render3d.AlphaMask
			if s.mat.AlphaCutoff > mat.AlphaCutoff {
				mat.AlphaCutoff = s.mat.AlphaCutoff
			}
		}
	}
	if mat.AlphaMode == render3d.AlphaMask && mat.AlphaCutoff == 0 {
		mat.AlphaCutoff = 0.5
	}
	return mat
}

// wrapUnitUV wraps a texture coordinate into [0, 1] while preserving exact 1.0 endpoints
// so [0, 1] UV quads do not collapse to 0.
func wrapUnitUV(u float64) float64 {
	if math.IsNaN(u) || math.IsInf(u, 0) {
		return 0
	}
	if u >= 0 && u <= 1 {
		return u
	}
	w := u - math.Floor(u)
	if u > 0 && w == 0 {
		return 1
	}
	return w
}

func remapPartUVsToTile(m *render3d.Mesh, u0, v0, u1, v1 float64) {
	n := len(m.Positions)
	if n == 0 {
		return
	}
	du := u1 - u0
	dv := v1 - v0
	if len(m.UVs) != n {
		// Synthesize centered UVs for untextured parts so all parts share matching vertex attributes.
		center := math3d.Vec2{X: float32(u0 + 0.5*du), Y: float32(v0 + 0.5*dv)}
		m.UVs = make([]math3d.Vec2, n)
		for i := range m.UVs {
			m.UVs[i] = center
		}
		return
	}
	uvs := make([]math3d.Vec2, n)
	for i, uv := range m.UVs {
		wu := wrapUnitUV(float64(uv.X))
		wv := wrapUnitUV(float64(uv.Y))
		uvs[i] = math3d.Vec2{
			X: float32(u0 + wu*du),
			Y: float32(v0 + wv*dv),
		}
	}
	m.UVs = uvs
}

func round6Atlas(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
