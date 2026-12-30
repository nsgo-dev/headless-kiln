// Package scenesurface gives the flat-coloured materials of a model tileable detail maps that suit what they stand for: grain along each board, a polished, brushed, cast or worn face on metal, pits and cracks in stone, a weave on cloth.
package scenesurface

import (
	"context"
	"embed"
	"fmt"
	"image"
	"math"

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
	// Repeat is the metres one repeat covers, 0 for one that suits the model's size.
	Repeat float64
	Seed   int64
	// Only textures no material but these, and Skip leaves these as they are: material names, or globs of them, whatever their case.
	Only, Skip []string
	// As gives materials another surface than the one their name and look call for.
	As []As
	// Strength is how strongly the detail shows, 1 as drawn and 0 not at all.
	Strength float64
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
}

// Result is what Dress did.
type Result struct {
	Slots []Slot
	// Repeat is the metres one repeat covers, and Size the widest maps' side in texels.
	Repeat float64
	Size   int
}

// tile is a surface's maps, with the mean of the colour and roughness they multiply a material by.
type tile struct {
	color, normal, orm *scenemodel.Texture
	mean               [3]float64
	roughness          float64
	strength           float32
}

// Dress gives every material of b that has no texture yet the maps of its surface (Classify), keeping its colour, metalness and mean roughness, and lays the parts out along their longest side. It returns the materials in the order they first appear; name tells a part's.
func Dress(ctx context.Context, b *scenemodel.Built, o Options, name func(*scenemodel.Part) string) (*Result, error) {
	res := &Result{}
	pick, err := newPicker(b, o, name)
	if err != nil {
		return nil, err
	}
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
	repeat := o.Repeat
	if repeat <= 0 {
		// A building shows one tile many times over, so past six metres the tile grows with it.
		e := extent(b)
		repeat = min(max(e, 0.25), max(1, min(e/6, 2.5)))
	}
	res.Repeat = repeat
	var part uint64
	if _, err := scenemeshops.ApplyMeshModifiersCtx(ctx, b, scenemesh.MeshProcessOptions{UnwrapUV: true, UVProject: func(p *scenemodel.Part, m render3d.Mesh, world math3d.Mat4) (lightbake.UnwrapResult, bool) {
		part++
		if surface[p] == Plain || surface[p] == Kept {
			return lightbake.UnwrapResult{}, false
		}
		pos, tri, n := corners(m, world)
		shells := layOut(pos, tri, n, uint64(o.Seed)+part<<20)
		if surface[p] == Wood {
			for _, s := range shells {
				if max(s.size[0], s.size[1]) > broadWood {
					surface[p] = planks
				}
			}
		}
		return project(pos, tri, shells, repeat), true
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
