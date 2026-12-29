package scenelod

import (
	"cmp"
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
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
	// Normal, in rebake mode, bakes a normal atlas even when no source material has a normal texture, so it carries the source's geometric detail onto a coarser surface baked from it.
	Normal bool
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

type AtlasMaterialSlot struct {
	Index    int    `json:"-" yaml:"-" xml:"-"`
	Name     string `json:"-" yaml:"-" xml:"-"`
	Mat      scenemodel.Material
	Textured bool `json:"-" yaml:"-" xml:"-"`
	NatW     int  `json:"-" yaml:"-" xml:"-"`
	NatH     int  `json:"-" yaml:"-" xml:"-"`
}

type atlasPackedTile struct {
	X, Y, W, H int `json:"-" yaml:"-" xml:"-"`
}

// renumberAtlasParts gives every part a fresh MeshID from 1, which its finest detail level shares, then each coarser level one after them, and returns the number of distinct materials and draw calls left.
func RenumberAtlasParts(b *scenemodel.Built) (materials, drawCalls int) {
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
				lods[li].Extra = slices.Clone(lods[li].Extra)
				for xi := range lods[li].Extra {
					lods[li].Extra[xi].MeshID = nextMesh
					nextMesh++
				}
			}
		}
	}
	b.Meshes = int(nextMesh - 1)
	b.Materials = len(finalMats)
	return len(finalMats), drawCalls
}

func HasTextureImage(t *scenemodel.Texture) bool {
	if t == nil || t.Image == nil {
		return false
	}
	b := t.Image.Bounds()
	return b.Dx() > 0 && b.Dy() > 0
}

func MaterialNaturalTileSize(m scenemodel.Material) (textured bool, w, h int) {
	texs := []*scenemodel.Texture{
		m.BaseColorTexture,
		m.NormalTexture,
		m.MetallicRoughnessTexture,
		m.RoughnessTexture,
		m.OcclusionTexture,
	}
	for _, t := range texs {
		if !HasTextureImage(t) {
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
func PackMaterialSlotsSkyline(slots []AtlasMaterialSlot, size, margin int) ([]atlasPackedTile, error) {
	minTile := minAtlasTilePixels
	if size-2*margin < minTile {
		minTile = max(size-2*margin, 1)
	}

	tryScale := func(scale float64, floorMin int) ([]atlasPackedTile, bool) {
		ws := make([]int, len(slots))
		hs := make([]int, len(slots))
		for i, s := range slots {
			tw := int(math.Floor(float64(s.NatW) * scale))
			th := int(math.Floor(float64(s.NatH) * scale))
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
		totalArea += float64(s.NatW) * float64(s.NatH)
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
			X: x + margin,
			Y: bestY + margin,
			W: c.w,
			H: c.h,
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

func FillNRGBA(img *image.NRGBA, c color.NRGBA) {
	pix := img.Pix
	for i := 0; i < len(pix); i += 4 {
		pix[i] = c.R
		pix[i+1] = c.G
		pix[i+2] = c.B
		pix[i+3] = c.A
	}
}

// tileUVs returns the transform that takes a point of the unit square to where m's map is read.
func tileUVs(m *scenemodel.Material, s sceneuvsets.Map) sceneuvsets.Transform {
	return sceneuvsets.TransformOf(sceneuvsets.Resolve(m, s).Transform)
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

func CompositeBaseColorTile(dst *image.NRGBA, pt atlasPackedTile, m scenemodel.Material) {
	factor := m.BaseColor
	if factor == (math3d.Vec4{}) && HasTextureImage(m.BaseColorTexture) {
		factor = math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}
	}
	hasTex := HasTextureImage(m.BaseColorTexture)
	if !hasTex {
		c := color.NRGBA{
			R: scenesculpt.LinearToSRGBByte(float64(factor.X)),
			G: scenesculpt.LinearToSRGBByte(float64(factor.Y)),
			B: scenesculpt.LinearToSRGBByte(float64(factor.Z)),
			A: ClampUnit8(float64(factor.W)),
		}
		for py := range pt.H {
			for px := range pt.W {
				dst.SetNRGBA(pt.X+px, pt.Y+py, c)
			}
		}
		return
	}

	at := tileUVs(&m, sceneuvsets.BaseColor)
	for py := range pt.H {
		v := (float64(py) + 0.5) / float64(pt.H)
		for px := range pt.W {
			u := (float64(px) + 0.5) / float64(pt.W)
			tu, tv := at.Apply(u, v)
			tr, tg, tb, ta := sampleTextureBilinear(m.BaseColorTexture, tu, tv)
			lr := scenecore1.SrgbToLinear(tr) * float64(factor.X)
			lg := scenecore1.SrgbToLinear(tg) * float64(factor.Y)
			lb := scenecore1.SrgbToLinear(tb) * float64(factor.Z)
			la := ta * float64(factor.W)
			dst.SetNRGBA(pt.X+px, pt.Y+py, color.NRGBA{
				R: scenesculpt.LinearToSRGBByte(lr),
				G: scenesculpt.LinearToSRGBByte(lg),
				B: scenesculpt.LinearToSRGBByte(lb),
				A: ClampUnit8(la),
			})
		}
	}
}

func CompositeNormalTile(dst *image.NRGBA, pt atlasPackedTile, m scenemodel.Material) {
	if !HasTextureImage(m.NormalTexture) {
		flat := color.NRGBA{R: 128, G: 128, B: 255, A: 255}
		for py := range pt.H {
			for px := range pt.W {
				dst.SetNRGBA(pt.X+px, pt.Y+py, flat)
			}
		}
		return
	}
	scale := float64(m.NormalScale)
	if scale <= 0 {
		scale = 1
	}
	at := tileUVs(&m, sceneuvsets.Normal)
	// A negative scale mirrors the tangents the map is read in.
	xScale, yScale := scale, scale
	mu, mv := at.Mirrors()
	if mu {
		xScale = -scale
	}
	if mv {
		yScale = -scale
	}
	for py := range pt.H {
		v := (float64(py) + 0.5) / float64(pt.H)
		for px := range pt.W {
			u := (float64(px) + 0.5) / float64(pt.W)
			tu, tv := at.Apply(u, v)
			tr, tg, tb, _ := sampleTextureBilinear(m.NormalTexture, tu, tv)
			nx := (tr*2 - 1) * xScale
			ny := (tg*2 - 1) * yScale
			nz := tb*2 - 1
			l := math.Sqrt(nx*nx + ny*ny + nz*nz)
			if l < 1e-6 {
				nx, ny, nz = 0, 0, 1
			} else {
				nx /= l
				ny /= l
				nz /= l
			}
			dst.SetNRGBA(pt.X+px, pt.Y+py, color.NRGBA{
				R: ClampUnit8(nx*0.5 + 0.5),
				G: ClampUnit8(ny*0.5 + 0.5),
				B: ClampUnit8(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
}

func CompositeORMTile(dst *image.NRGBA, pt atlasPackedTile, m scenemodel.Material) {
	hasMR := HasTextureImage(m.MetallicRoughnessTexture)
	hasRough := HasTextureImage(m.RoughnessTexture)
	hasOcc := HasTextureImage(m.OcclusionTexture)
	occStrength := float64(m.OcclusionStrength)
	if hasOcc && occStrength == 0 {
		occStrength = 1
	}

	if !hasMR && !hasRough && !hasOcc {
		c := color.NRGBA{
			R: 255,
			G: ClampUnit8(float64(m.Roughness)),
			B: ClampUnit8(float64(m.Metallic)),
			A: 255,
		}
		for py := range pt.H {
			for px := range pt.W {
				dst.SetNRGBA(pt.X+px, pt.Y+py, c)
			}
		}
		return
	}

	occ, mr := tileUVs(&m, sceneuvsets.Occlusion), tileUVs(&m, sceneuvsets.MetallicRoughness)
	for py := range pt.H {
		v := (float64(py) + 0.5) / float64(pt.H)
		for px := range pt.W {
			u := (float64(px) + 0.5) / float64(pt.W)
			ao := 1.0
			if hasOcc {
				tu, tv := occ.Apply(u, v)
				occR, _, _, _ := sampleTextureBilinear(m.OcclusionTexture, tu, tv)
				ao = 1.0 + occStrength*(occR-1.0)
			}
			rough := float64(m.Roughness)
			metal := float64(m.Metallic)
			if hasMR {
				tu, tv := mr.Apply(u, v)
				_, mrG, mrB, _ := sampleTextureBilinear(m.MetallicRoughnessTexture, tu, tv)
				rough *= mrG
				metal *= mrB
			} else if hasRough {
				tu, tv := mr.Apply(u, v)
				rVal, _, _, _ := sampleTextureBilinear(m.RoughnessTexture, tu, tv)
				rough *= rVal
			}
			dst.SetNRGBA(pt.X+px, pt.Y+py, color.NRGBA{
				R: ClampUnit8(ao),
				G: ClampUnit8(rough),
				B: ClampUnit8(metal),
				A: 255,
			})
		}
	}
}

// compositeEmissiveTile writes m's emission divided by scale, the strongest emissive factor of the atlas, as sRGB.
func CompositeEmissiveTile(dst *image.NRGBA, pt atlasPackedTile, m scenemodel.Material, scale float64) {
	f := [3]float64{float64(m.Emissive.X), float64(m.Emissive.Y), float64(m.Emissive.Z)}
	if scale > 0 {
		for i := range f {
			f[i] = max(f[i], 0) / scale
		}
	} else {
		f = [3]float64{}
	}
	hasTex := HasTextureImage(m.EmissiveTexture)
	at := tileUVs(&m, sceneuvsets.Emissive)
	for py := range pt.H {
		v := (float64(py) + 0.5) / float64(pt.H)
		for px := range pt.W {
			r, g, b := 1.0, 1.0, 1.0
			if hasTex {
				u := (float64(px) + 0.5) / float64(pt.W)
				tu, tv := at.Apply(u, v)
				tr, tg, tb, _ := sampleTextureBilinear(m.EmissiveTexture, tu, tv)
				r, g, b = scenecore1.SrgbToLinear(tr), scenecore1.SrgbToLinear(tg), scenecore1.SrgbToLinear(tb)
			}
			dst.SetNRGBA(pt.X+px, pt.Y+py, color.NRGBA{
				R: scenesculpt.LinearToSRGBByte(r * f[0]),
				G: scenesculpt.LinearToSRGBByte(g * f[1]),
				B: scenesculpt.LinearToSRGBByte(b * f[2]),
				A: 255,
			})
		}
	}
}

// compositeOpacityTile writes m's alpha, its base color factor's times its base color texture's, as gray.
func CompositeOpacityTile(dst *image.NRGBA, pt atlasPackedTile, m scenemodel.Material) {
	alpha := float64(m.BaseColor.W)
	hasTex := HasTextureImage(m.BaseColorTexture)
	if m.BaseColor == (math3d.Vec4{}) && hasTex {
		alpha = 1
	}
	at := tileUVs(&m, sceneuvsets.BaseColor)
	for py := range pt.H {
		v := (float64(py) + 0.5) / float64(pt.H)
		for px := range pt.W {
			a := alpha
			if hasTex {
				u := (float64(px) + 0.5) / float64(pt.W)
				tu, tv := at.Apply(u, v)
				_, _, _, ta := sampleTextureBilinear(m.BaseColorTexture, tu, tv)
				a *= ta
			}
			g := ClampUnit8(a)
			dst.SetNRGBA(pt.X+px, pt.Y+py, color.NRGBA{R: g, G: g, B: g, A: 255})
		}
	}
}

// dilateAtlasTile extends the border texels of pt outward by margin pixels in all
// directions within pt's reserved gutter so mipmap filtering never bleeds across tiles.
func DilateAtlasTile(img *image.NRGBA, pt atlasPackedTile, margin int) {
	if margin <= 0 || pt.W <= 0 || pt.H <= 0 {
		return
	}
	b := img.Bounds()
	x0 := max(pt.X-margin, b.Min.X)
	y0 := max(pt.Y-margin, b.Min.Y)
	x1 := min(pt.X+pt.W+margin, b.Max.X)
	y1 := min(pt.Y+pt.H+margin, b.Max.Y)

	maxCX := pt.X + pt.W - 1
	maxCY := pt.Y + pt.H - 1

	for y := y0; y < y1; y++ {
		cy := min(max(y, pt.Y), maxCY)
		for x := x0; x < x1; x++ {
			if x >= pt.X && x <= maxCX && y >= pt.Y && y <= maxCY {
				continue
			}
			cx := min(max(x, pt.X), maxCX)
			img.SetNRGBA(x, y, img.NRGBAAt(cx, cy))
		}
	}
}

func AtlasClampSampler() render3d.SamplerOptions {
	return render3d.SamplerOptions{
		MinFilter:    gpu.FilterLinear,
		MagFilter:    gpu.FilterLinear,
		MipmapFilter: gpu.FilterLinear,
		AddressU:     gpu.AddressClampToEdge,
		AddressV:     gpu.AddressClampToEdge,
	}
}

func BuildCombinedAtlasMaterial(slots []AtlasMaterialSlot, baseImg, normImg, ormImg *image.NRGBA) scenemodel.Material {
	sampler := AtlasClampSampler()
	mat := scenemodel.Material{
		Name:      "atlas_material",
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness: slots[0].Mat.Roughness,
		Metallic:  slots[0].Mat.Metallic,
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
		if s.Mat.DoubleSided {
			mat.DoubleSided = true
		}
		if s.Mat.AlphaMode == render3d.AlphaBlend {
			mat.AlphaMode = render3d.AlphaBlend
		} else if s.Mat.AlphaMode == render3d.AlphaMask && mat.AlphaMode != render3d.AlphaBlend {
			mat.AlphaMode = render3d.AlphaMask
			if s.Mat.AlphaCutoff > mat.AlphaCutoff {
				mat.AlphaCutoff = s.Mat.AlphaCutoff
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
func WrapUnitUV(u float64) float64 {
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

// TileSplitTriangles counts the triangles of m that RemapPartUVsToTile tears apart: their vertices lie in different unit squares of the texture, so wrapping each into the tile by itself stretches the tile across the triangle instead of repeating it.
func TileSplitTriangles(m *render3d.Mesh) int {
	if len(m.UVs) != len(m.Positions) {
		return 0
	}
	moved := func(uv math3d.Vec2) (float64, float64) {
		return WrapUnitUV(float64(uv.X)) - float64(uv.X), WrapUnitUV(float64(uv.Y)) - float64(uv.Y)
	}
	n := 0
	for t := 0; t+2 < len(m.Indices); t += 3 {
		u, v := moved(m.UVs[m.Indices[t]])
		for _, i := range m.Indices[t+1 : t+3] {
			if u2, v2 := moved(m.UVs[i]); math.Abs(u2-u) > 0.5 || math.Abs(v2-v) > 0.5 {
				n++
				break
			}
		}
	}
	return n
}

func RemapPartUVsToTile(m *render3d.Mesh, u0, v0, u1, v1 float64) {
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
		wu := WrapUnitUV(float64(uv.X))
		wv := WrapUnitUV(float64(uv.Y))
		uvs[i] = math3d.Vec2{
			X: float32(u0 + wu*du),
			Y: float32(v0 + wv*dv),
		}
	}
	m.UVs = uvs
}

func Round6Atlas(v float64) float64 {
	return math.Round(v*1e6) / 1e6
}
