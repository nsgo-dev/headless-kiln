package scenepagoda

import (
	"context"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// GPUTexels are the texels of an atlas a sculpt's GPU baked: slot is each texel's place in the results and 1 more, 0 for a texel no triangle covers.
type GPUTexels struct {
	slot    []int32
	surface []sceneclothedit2.SculptGPUSurface
	blend   []sceneclothedit2.SculptGPUBlend
	// coarse marks the results whose normals are those of tubes in straight pieces, left to Sampler.Shading.
	coarse []bool
}

// BakeGPU bakes the atlas's texels on the field's GPU: the detailed surface each one finds and what how measures there and, with blend set, the materials and colours of blend, the sculpt's own field, at its point on the mesh. It returns nil for a field without a GPU.
func (at *AtlasBake) BakeGPU(ctx context.Context, how sceneclothedit2.SculptGPUSearch, blend *sceneclothedit2.SculptField) (*GPUTexels, error) {
	if !at.Field().OnGPU() {
		return nil, nil
	}
	order := scenesculpt.AtlasTiles(at.Size, at.Owner)
	g := &GPUTexels{slot: make([]int32, len(at.Owner)), surface: make([]sceneclothedit2.SculptGPUSurface, len(order))}
	texels := make([]sceneclothedit2.SculptGPUTexel, len(order))
	if err := scenesculpt.ParallelChunksCtx(ctx, len(order), func(lo, hi int) {
		for n := lo; n < hi; n++ {
			o := int(order[n])
			g.slot[o] = int32(n + 1)
			t, _ := at.Place(o%at.Size, o/at.Size)
			d := BakeUnit(at.NormalToSculpt(t.Normal))
			texels[n].Tag = t.Tag
			for c := range 3 {
				texels[n].P[c], texels[n].Dir[c] = float32(t.Point[c]), float32(d[c])
			}
		}
	}); err != nil {
		return nil, err
	}
	how.Cage = at.Cage
	if err := at.Field().SurfaceTexelsGPU(ctx, how, texels, g.surface); err != nil {
		return nil, err
	}
	if err := at.shadeGPU(ctx, g, texels); err != nil {
		return nil, err
	}
	if blend == nil {
		return g, nil
	}
	g.blend = make([]sceneclothedit2.SculptGPUBlend, len(order))
	return g, blend.BlendTexelsGPU(ctx, texels, g.blend)
}

// shadeGPU is Sampler.Shading on the GPU: it replaces the normals of g at texels by those of the surface with its tubes divided finer.
func (at *AtlasBake) shadeGPU(ctx context.Context, g *GPUTexels, texels []sceneclothedit2.SculptGPUTexel) error {
	if at.smooth == nil {
		return nil
	}
	g.coarse = make([]bool, len(texels))
	place, on := make([]int32, 0, len(texels)), make([]sceneclothedit2.SculptGPUTexel, 0, len(texels))
	for n := range texels {
		if s := &g.surface[n]; s.OK {
			g.coarse[n] = true
			place, on = append(place, int32(n)), append(on, sceneclothedit2.SculptGPUTexel{P: s.Hit, Tag: texels[n].Tag})
		}
	}
	fine := make([]sceneclothedit2.SculptGPUSurface, len(on))
	if err := at.smooth.SurfaceTexelsGPU(ctx, sceneclothedit2.SculptGPUSearch{Normal: true}, on, fine); err != nil {
		return err
	}
	for k, n := range place {
		if fine[k].OK {
			g.surface[n].Normal, g.coarse[n] = fine[k].Normal, false
		}
	}
	return nil
}

// Coarse reports whether the normal the GPU baked at texel o is to be measured again by Sampler.Shading.
func (g *GPUTexels) Coarse(o int) bool { return g.coarse != nil && g.coarse[g.slot[o]-1] }

// At is what the GPU baked at texel o of the atlas, nil for what is left to the CPU.
func (g *GPUTexels) At(o int) (surface *sceneclothedit2.SculptGPUSurface, blend *sceneclothedit2.SculptGPUBlend) {
	if g == nil || g.slot[o] == 0 {
		return nil, nil
	}
	n := g.slot[o] - 1
	if s := &g.surface[n]; s.OK {
		surface = s
	}
	if g.blend != nil && g.blend[n].OK {
		blend = &g.blend[n]
	}
	return surface, blend
}
