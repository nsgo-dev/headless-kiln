// Package scenesurface gives the flat-coloured materials of a model tileable detail maps that suit what they stand for: grain along each board, a polished, brushed, cast or worn face on metal, pits and cracks in stone, a weave on cloth.
package scenesurface

import (
	"context"
	"embed"
	"fmt"
	"image"
	"maps"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d/lightbake"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelook"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// The maps are painted in near-white tones that multiply a material's own colour, so materials of one surface share them.
//
//go:embed surfaces/*.texture.yaml
var surfaceFS embed.FS

// planks is the wood of a piece too broad to be one board.
const planks Surface = "planks"

// broadWood is the width in metres past which a piece of wood is drawn as planks.
const broadWood = 0.42

// Options sets how Dress textures a model.
type Options struct {
	// Size is the maps' side in texels, 0 for each surface's own.
	Size int
	// Repeat is the metres one repeat covers, 0 for one that suits each surface and the model's size.
	Repeat float64
	// Wear is how much use shows, from 0 for none to 1: bare metal or wood along the edges of what is painted, rubbed edges on the rest, dirt in the crevices. It bakes the colours, the detail and the wear to one atlas of UVs, whose side Size then is.
	Wear float64
	Seed int64
	// Only textures no material but these, and Skip leaves these as they are: material names, or globs of them, whatever their case.
	Only, Skip []string
	// As gives materials another surface than the one their name and look call for.
	As []As
	// Turns give materials another grain than their surface's own: brick and masonry lie level, bark goes up a trunk, and the rest follows the longest side of each piece.
	Turns []Turn
	// Strength is how strongly the detail shows, 1 as drawn and 0 not at all.
	Strength float64
	// Glazes are the settings of glazed materials that differ from what suits them, by name.
	Glazes map[string]Glazing
	// Kept holds the tiles of surfaces from one run to the next, whatever model they are for; nil keeps none.
	Kept scenesculpt.SculptKept
	// coats are those of Coat by material, and part names a part for them.
	coats map[string][]scenelook.Coat
	part  func(*scenemodel.Part) string
}

// Glazing is how a pot is glazed.
type Glazing struct {
	// Clay is the linear colour of the body below the glaze, zero for buff stoneware or, under white, porcelain.
	Clay [3]float64
	// Runs multiplies how wide the glaze ran.
	Runs float64
	// Strength and Seed stand in for those of Options.
	Strength float64
	Seed     int64
}

// As gives the materials that Material names, a name or glob, the surface Surface.
type As struct {
	Material string
	Surface  Surface
}

// Slot is what Dress did with one material.
type Slot struct {
	Material string  `json:"material"`
	Surface  Surface `json:"surface"`
	// Repeat is the metres one repeat of the surface's detail covers, 0 where it has none.
	Repeat float64 `json:"tileSize,omitempty"`
}

// Result is what Dress did.
type Result struct {
	Slots []Slot
	// Size is the widest maps' side in texels.
	Size int
	// Texel is the side in metres of what one texel of a worn model's atlas covers, and 0 without Options.Wear.
	Texel float64
	// Materials are the model's material names and Unused the pairs of Options.As that none of them takes, as Unskipped are the names of Options.Skip that none of them has.
	Materials []string
	Unused    []As
	Unskipped []string
}

// note records that pieces of the material name are drawn with the surface s at the given repeat.
func (r *Result) note(name string, s Surface, repeat float64) {
	i := slices.IndexFunc(r.Slots, func(o Slot) bool { return o.Material == name && (o.Surface == s || o.Repeat == 0) })
	if i < 0 {
		// A material some of whose pieces are planks has a slot for those too, behind its own.
		if i = slices.IndexFunc(r.Slots, func(o Slot) bool { return o.Material == name }) + 1; i == 0 {
			i = len(r.Slots)
		}
		r.Slots = slices.Insert(r.Slots, i, Slot{Material: name})
	}
	r.Slots[i].Surface, r.Slots[i].Repeat = s, repeat
}

// natural is the metres one repeat of a surface covers on a thing of everyday size, which makes its grain, threads and boards as large as real ones.
var natural = map[Surface]float64{
	Wood: 0.5, PolishedWood: 0.4, planks: 0.9, PaintedWood: 0.5, Stone: 0.8, Soil: 0.8, Moss: 0.4, Foliage: 0.6, Grass: 1, Straw: 0.8, Brick: 0.9, Masonry: 1.2, Bark: 0.5, Cloth: 0.12, Twill: 0.1, Knit: 0.13, Wicker: 0.16,
	Marble: 1.4, Concrete: 0.9, Plaster: 0.9, Terracotta: 0.4, Sand: 0.9, Tiles: 0.8, Roof: 2, Slate: 2, Shingle: 1.2, Thatch: 2,
	Velvet: 0.3, Leather: 0.2, Rope: 0.15, Paint: 0.3,
	Polished: 0.4, Brushed: 0.25, Cast: 0.3, Worn: 0.4,
}

// repeat is the metres one repeat of s covers on a model whose longest side is e metres. A small thing is looked at from close by, so its detail stays within half of it; on a building the detail grows until it can be seen.
func (o *Options) repeat(s Surface, e float64) float64 {
	if o.Repeat > 0 {
		return o.Repeat
	}
	r := natural[s]
	if s != planks && !level(s) {
		most := max(e, 0.05) / 2
		if s == Marble {
			// The veins of marble run far apart, so a few cross a thing and no net of them covers it.
			most *= 2
		}
		r = min(r, most)
	}
	return max(r, min(e/12, 2.5))
}

// tile is a surface's maps, with the mean of the colour and roughness they multiply a material by.
type tile struct {
	color, normal, orm *scenemodel.Texture
	mean               [3]float64
	roughness          float64
	strength           float32
	// own is set where the maps hold the material's own colour and do not multiply it, and dim is how much darker than the material they leave it.
	own bool
	dim float64
}

// Dress gives every material of b that has no texture yet the maps of its surface (Classify), keeping its colour, metalness and mean roughness, and lays the parts out along their longest side. Glazed parts get maps of their own on one atlas, since their glaze follows the form of the pot. It returns the materials in the order they first appear; name tells a part's.
func Dress(ctx context.Context, b *scenemodel.Built, o Options, name func(*scenemodel.Part) string) (*Result, error) {
	pick, err := newPicker(b, o, name)
	if err != nil {
		return nil, err
	}
	res := &Result{Materials: pick.names, Unused: pick.unused, Unskipped: pick.unskipped}
	seen := map[string]bool{}
	surface := map[*scenemodel.Part]Surface{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			m := p.Material
			m.Name = name(p)
			s := pick.surface(&m)
			surface[p] = s
			if s == Velvet && o.Strength > 0 {
				nap(&p.Material)
			}
			if !seen[m.Name] {
				seen[m.Name] = true
				res.Slots = append(res.Slots, Slot{Material: m.Name, Surface: s})
			}
		}
	}
	if err := openSky(ctx, b, surface, name, res); err != nil {
		return nil, err
	}
	bank(b, surface, name)
	if err := bakeCrystals(ctx, b, o, surface, name, res); err != nil {
		return nil, err
	}
	for _, s := range []Surface{Ember, Bread} {
		if err := bakePieces(ctx, b, o, s, surface, name, res); err != nil {
			return nil, err
		}
	}
	if o.Wear > 0 {
		return res, bakeWear(ctx, b, o, pick, surface, name, res)
	}
	if slices.Contains(slices.Collect(maps.Values(surface)), Glaze) {
		if err := bakeWear(ctx, b, o, pick, surface, name, res); err != nil {
			return nil, err
		}
		for p, s := range surface {
			if s == Glaze {
				surface[p] = Kept
			}
		}
	}
	e, straight := extent(b), newStraightener(b)
	surface = split(b, surface, &o, e, pick, straight, name)
	ends, courses := map[*scenemodel.Part]*sawn{}, coursesOf(b, surface, &o, e, pick, straight, name)
	on := map[*scenemodel.Part]*scene3d.Node{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			on[p] = d.Node
			if s := surface[p]; (s == Wood || s == planks || s == Bark) && sawable(d, i) {
				ends[p] = &sawn{cuts: map[[3]vec]Surface{}}
			}
		}
	}
	var part uint64
	if _, err := scenemeshops.ApplyMeshModifiersCtx(ctx, b, scenemesh.MeshProcessOptions{UnwrapUV: true, UVProject: func(p *scenemodel.Part, m render3d.Mesh, world math3d.Mat4) (lightbake.UnwrapResult, bool) {
		part++
		s := surface[p]
		if s == Plain || s == Kept {
			return lightbake.UnwrapResult{}, false
		}
		pos, tri, n := straight.corners(on[p], m, world)
		repeat := o.repeat(s, e)
		res.note(name(p), s, repeat)
		shells := layOut(pos, tri, n, uint64(o.Seed)+part<<20)
		g := pick.turn(name(p), s)
		l := lay(pos, tri, shells, s, g, repeat, courses[p])
		if ends[p] != nil {
			l.ends(pos, tri, shells, s, g, repeat)
		}
		return lightbake.UnwrapResult{UV2: uvOf(pos, &l, ends[p]), PerCorner: true}, true
	}}); err != nil {
		return nil, err
	}
	tiles := map[tileKey]*tile{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			s := surface[p]
			if s == Plain || s == Kept || len(p.Mesh.UVs) != len(p.Mesh.Positions) || len(p.Mesh.UVs) == 0 {
				continue
			}
			base := p.Material.BaseColor
			key := keyOf(s, &base)
			t := tiles[key]
			if t == nil {
				var err error
				if t, err = tileOf(ctx, key, o); err != nil {
					return nil, err
				}
				tiles[key] = t
				res.Size = max(res.Size, t.orm.Image.Bounds().Dx())
			}
			t.cover(&p.Material)
			if e := ends[p]; e != nil {
				e.side, e.base = t, base
			}
			if t.normal != nil {
				_ = scenemesh.GltfTangents(&p.Mesh)
			}
		}
	}
	if err := shade(ctx, b, surface, o.Strength); err != nil {
		return nil, err
	}
	return res, partEnds(b, ends, straight, name, func(s Surface, base *math3d.Vec4) (*tile, error) {
		key := keyOf(s, base)
		if tiles[key] == nil {
			t, err := tileOf(ctx, key, o)
			if err != nil {
				return nil, err
			}
			tiles[key] = t
		}
		return tiles[key], nil
	})
}

// nap gives a velvet that has no sheen the pale bloom of its pile, in its own hue.
func nap(m *scenemodel.Material) {
	if m.Sheen.Color != [3]float32{} {
		return
	}
	c := [3]float32{m.BaseColor.X, m.BaseColor.Y, m.BaseColor.Z}
	for k := range c {
		m.Sheen.Color[k] = float32(napSheen * math.Sqrt(max(0, float64(c[k]))))
	}
	m.Sheen.Roughness = napRough
}

// The strength and the roughness of the sheen on velvet.
const (
	napSheen = 0.35
	napRough = 0.45
)

func textured(m *scenemodel.Material) bool {
	return m.BaseColorTexture != nil || m.NormalTexture != nil || m.MetallicRoughnessTexture != nil || m.RoughnessTexture != nil
}

// extent is the longest side of b's bounds in metres.
func extent(b *scenemodel.Built) float64 {
	lo, hi := math3d.Vec3{X: math.MaxFloat32, Y: math.MaxFloat32, Z: math.MaxFloat32}, math3d.Vec3{X: -math.MaxFloat32, Y: -math.MaxFloat32, Z: -math.MaxFloat32}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		w := d.Node.WorldMatrix()
		for i := range d.Parts {
			for _, p := range d.Parts[i].Mesh.Positions {
				q := w.TransformPoint(p)
				lo = math3d.Vec3{X: min(lo.X, q.X), Y: min(lo.Y, q.Y), Z: min(lo.Z, q.Z)}
				hi = math3d.Vec3{X: max(hi.X, q.X), Y: max(hi.Y, q.Y), Z: max(hi.Z, q.Z)}
			}
		}
	}
	return max(0, float64(hi.X-lo.X), float64(hi.Y-lo.Y), float64(hi.Z-lo.Z))
}

// drawTile draws the tile of key with o's Size, Seed and Strength; what else it read would have to be in the name tileOf keeps it under.
func drawTile(ctx context.Context, key tileKey, o Options) (*tile, error) {
	s := key.surface
	if slices.Contains(cutEnds, s) {
		return drawEnd(ctx, key, o)
	}
	tex := func(kind string, img image.Image) *scenemodel.Texture {
		return tileMap(string(s)+"_"+kind, img)
	}
	if b, ok := lent[s]; ok {
		colour, normal, orm, err := b.draw(o.Size, o.Seed)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", s, err)
		}
		fade(colour.Pix, o.Strength)
		return &tile{color: tex("baseColor", colour), normal: tex("normal", normal), orm: tex("orm", orm), roughness: b.rough, strength: float32(o.Strength), mean: meanColour(colour.Pix)}, nil
	}
	file := "surfaces/" + string(s) + ".texture.yaml"
	raw, err := surfaceFS.ReadFile(file)
	if err != nil {
		return nil, err
	}
	stack, ds := sceneassembly.ParseTexture(file, key.coloured(raw))
	if len(ds) > 0 {
		return nil, fmt.Errorf("%s: %s", file, ds[0].Message)
	}
	r, err := sceneterraingen.SynthesizeProcTexCtx(ctx, sceneassembly.ProcTexOptions{Stack: stack, Size: o.Size, Height: o.Size, Seed: o.Seed, Scale: 1})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	fade(r.ORM.Pix, o.Strength)
	t := &tile{own: s == Brick, orm: tex("orm", r.ORM), roughness: r.MeanRoughness, strength: float32(o.Strength), mean: [3]float64{1, 1, 1}}
	if s == Polished {
		// A mirror shows every bump and stain, so it only gets a trace of handling in how sharply it reflects.
		return t, nil
	}
	fade(r.BaseColor.Pix, o.Strength)
	t.color, t.normal = tex("baseColor", r.BaseColor), tex("normal", r.Normal)
	t.mean = meanColour(r.BaseColor.Pix)
	return t, nil
}

// meanColour is the mean linear colour of the RGBA pixels pix.
func meanColour(pix []uint8) (mean [3]float64) {
	for i := 0; i+3 < len(pix); i += 4 {
		for k := range 3 {
			mean[k] += toLinear(float64(pix[i+k]) / 255)
		}
	}
	for k := range mean {
		mean[k] /= float64(len(pix) / 4)
	}
	return mean
}

// fade brings the RGBA pixels pix strength times as near to their mean as they are.
func fade(pix []uint8, strength float64) {
	if strength == 1 {
		return
	}
	var mean [4]float64
	for i, v := range pix {
		mean[i%4] += float64(v)
	}
	for k := range mean {
		mean[k] /= float64(max(1, len(pix)/4))
	}
	for i, v := range pix {
		if k := i % 4; k < 3 {
			pix[i] = uint8(min(255, max(0, math.Round(mean[k]+(float64(v)-mean[k])*strength))))
		}
	}
}

// Linear is the linear colour of the sRGB colour c.
func Linear(c [3]float64) [3]float64 {
	return [3]float64{toLinear(c[0]), toLinear(c[1]), toLinear(c[2])}
}

func toLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

// cover puts t on m. The factors make up for the maps' means, so that m keeps its colour and roughness on average.
func (t *tile) cover(m *scenemodel.Material) {
	c := &m.BaseColor
	// One gain for the three channels keeps the hue where a bright colour has no room left to make up in full.
	gain := 1 / max(1e-3, (t.mean[0]+t.mean[1]+t.mean[2])/3)
	if top := float64(max(c.X, c.Y, c.Z)); top > 0 {
		gain = min(gain, max(1, 1/top))
	}
	c.X, c.Y, c.Z = float32(float64(c.X)*gain), float32(float64(c.Y)*gain), float32(float64(c.Z)*gain)
	if t.own {
		c.X, c.Y, c.Z = 1, 1, 1
	}
	m.Roughness = min(1, m.Roughness/float32(max(1e-3, t.roughness)))
	if t.color != nil {
		m.BaseColorTexture, m.NormalTexture, m.NormalScale = t.color, t.normal, t.strength
	}
	m.MetallicRoughnessTexture, m.OcclusionTexture, m.OcclusionStrength = t.orm, t.orm, 1
}
