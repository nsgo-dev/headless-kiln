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
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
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
	// Strength is how strongly the detail shows, 1 as drawn and 0 not at all.
	Strength float64
	// Glazes are the settings of glazed materials that differ from what suits them, by name.
	Glazes map[string]Glazing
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
	// Materials are the model's material names and Unused the pairs of Options.As that none of them takes.
	Materials []string
	Unused    []As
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
	Wood: 0.5, planks: 0.9, PaintedWood: 0.5, Stone: 0.8, Soil: 0.8, Moss: 0.4, Foliage: 0.6, Cloth: 0.12, Leather: 0.2, Rope: 0.15, Paint: 0.3,
	Polished: 0.4, Brushed: 0.25, Cast: 0.3, Worn: 0.4,
}

// repeat is the metres one repeat of s covers on a model whose longest side is e metres. A small thing is looked at from close by, so its detail stays within half of it; on a building the detail grows until it can be seen.
func (o *Options) repeat(s Surface, e float64) float64 {
	if o.Repeat > 0 {
		return o.Repeat
	}
	r := natural[s]
	if s != planks {
		r = min(r, max(e, 0.05)/2)
	}
	return max(r, min(e/12, 2.5))
}

// tile is a surface's maps, with the mean of the colour and roughness they multiply a material by.
type tile struct {
	color, normal, orm *scenemodel.Texture
	mean               [3]float64
	roughness          float64
	strength           float32
}

// Dress gives every material of b that has no texture yet the maps of its surface (Classify), keeping its colour, metalness and mean roughness, and lays the parts out along their longest side. Glazed parts get maps of their own on one atlas, since their glaze follows the form of the pot. It returns the materials in the order they first appear; name tells a part's.
func Dress(ctx context.Context, b *scenemodel.Built, o Options, name func(*scenemodel.Part) string) (*Result, error) {
	pick, err := newPicker(b, o, name)
	if err != nil {
		return nil, err
	}
	res := &Result{Materials: pick.names, Unused: pick.unused}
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
			if !seen[m.Name] {
				seen[m.Name] = true
				res.Slots = append(res.Slots, Slot{Material: m.Name, Surface: s})
			}
		}
	}
	if o.Wear > 0 {
		return res, bakeWear(ctx, b, o, surface, name, res)
	}
	if slices.Contains(slices.Collect(maps.Values(surface)), Glaze) {
		if err := bakeWear(ctx, b, o, surface, name, res); err != nil {
			return nil, err
		}
		for p, s := range surface {
			if s == Glaze {
				surface[p] = Kept
			}
		}
	}
	surface = splitPlanks(b, surface, name)
	e := extent(b)
	var part uint64
	if _, err := scenemeshops.ApplyMeshModifiersCtx(ctx, b, scenemesh.MeshProcessOptions{UnwrapUV: true, UVProject: func(p *scenemodel.Part, m render3d.Mesh, world math3d.Mat4) (lightbake.UnwrapResult, bool) {
		part++
		s := surface[p]
		if s == Plain || s == Kept {
			return lightbake.UnwrapResult{}, false
		}
		pos, tri, n := corners(m, world)
		repeat := o.repeat(s, e)
		res.note(name(p), s, repeat)
		return project(pos, tri, layOut(pos, tri, n, uint64(o.Seed)+part<<20), repeat), true
	}}); err != nil {
		return nil, err
	}
	tiles := map[Surface]*tile{}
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
			t := tiles[s]
			if t == nil {
				var err error
				if t, err = draw(ctx, s, o); err != nil {
					return nil, err
				}
				tiles[s] = t
				res.Size = max(res.Size, t.orm.Image.Bounds().Dx())
			}
			t.cover(&p.Material)
			if t.normal != nil {
				_ = scenemesh.GltfTangents(&p.Mesh)
			}
		}
	}
	return res, shade(ctx, b, surface, o.Strength)
}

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

func draw(ctx context.Context, s Surface, o Options) (*tile, error) {
	file := "surfaces/" + string(s) + ".texture.yaml"
	raw, err := surfaceFS.ReadFile(file)
	if err != nil {
		return nil, err
	}
	stack, ds := sceneassembly.ParseTexture(file, raw)
	if len(ds) > 0 {
		return nil, fmt.Errorf("%s: %s", file, ds[0].Message)
	}
	r, err := sceneterraingen.SynthesizeProcTexCtx(ctx, sceneassembly.ProcTexOptions{Stack: stack, Size: o.Size, Height: o.Size, Seed: o.Seed, Scale: 1})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	tex := func(kind string, img image.Image) *scenemodel.Texture {
		return &scenemodel.Texture{Name: string(s) + "_" + kind, Image: img, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
	}
	fade(r.ORM.Pix, o.Strength)
	t := &tile{orm: tex("orm", r.ORM), roughness: r.MeanRoughness, strength: float32(o.Strength), mean: [3]float64{1, 1, 1}}
	if s == Polished {
		// A mirror shows every bump and stain, so it only gets a trace of handling in how sharply it reflects.
		return t, nil
	}
	fade(r.BaseColor.Pix, o.Strength)
	t.color, t.normal, t.mean = tex("baseColor", r.BaseColor), tex("normal", r.Normal), [3]float64{}
	pix := r.BaseColor.Pix
	for i := 0; i+3 < len(pix); i += 4 {
		for k := range 3 {
			t.mean[k] += toLinear(float64(pix[i+k]) / 255)
		}
	}
	for k := range t.mean {
		t.mean[k] /= float64(len(pix) / 4)
	}
	return t, nil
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
	m.Roughness = min(1, m.Roughness/float32(max(1e-3, t.roughness)))
	if t.color != nil {
		m.BaseColorTexture, m.NormalTexture, m.NormalScale = t.color, t.normal, t.strength
	}
	m.MetallicRoughnessTexture, m.OcclusionTexture, m.OcclusionStrength = t.orm, t.orm, 1
}
