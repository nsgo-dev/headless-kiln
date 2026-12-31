package sceneclothedit2

import (
	"context"
	"image"
	"math"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// ColorsVary reports whether the painting primitives' colours differ, so PaintSculpt gives the mesh blended per-vertex colours.
func (f *SculptField) ColorsVary() bool {
	_, uniform := f.UniformColor()
	return !uniform
}

// bakeFieldAtlas bakes the field's colour into a size x size image over meshes' UVs: each covered texel takes the colour of Blend at its point, the barycentric interpolation of its triangle's vertex positions mapped into sculpt space by inv, and the image is finished by finishAtlas. Each point is evaluated with the primitives that can change its colour in the 8-voxel brick of the sampling grid holding it (colorBound), which gives Blend's weights exactly at a fraction of the cost; a brick's list is computed by the first row that needs it and shared, and as it depends only on the brick, which row computes it does not change the image. Rows run in parallel, each writing only its own texels. With tags (each mesh's vertex surface tags, nil without separate shells), a texel is evaluated on the field and grid of its triangle's surface.
func (f *SculptField) BakeFieldAtlasCtx(ctx context.Context, size int, meshes []render3d.Mesh, inv math3d.Mat4, tags [][]int32) (*image.NRGBA, int, error) {
	owner, tris := scenesculpt.RasterizeAtlas(size, meshes)
	edges, widest := f.EdgeBands(meshes, inv, size)
	var m [16]float64
	for i, v := range inv {
		m[i] = float64(v)
	}
	// A key is a brick of one surface's grid: its surface tag and its brick coordinates.
	var keeps sync.Map
	keepAt := func(key [4]int64) *scenesculpt.SculptKeep {
		if k, ok := keeps.Load(key); ok {
			return k.(*scenesculpt.SculptKeep)
		}
		sf := f.SurfaceField(int32(key[3]))
		brickSide := scenesculpt.SculptBrick * sf.InternalVoxel
		reach := (scenesculpt.SculptBrickReach*math.Sqrt(3) + 0.01) * sf.InternalVoxel
		var c [3]float64
		for a := range 3 {
			c[a] = sf.MinB[a] + (float64(key[a])+0.5)*brickSide
		}
		k := &scenesculpt.SculptKeep{}
		sf.ColorBoundIn(c[0], c[1], c[2], reach, widest, k)
		actual, _ := keeps.LoadOrStore(key, k)
		return actual.(*scenesculpt.SculptKeep)
	}
	lin := make([]float32, size*size*3)
	if err := scenesculpt.ParallelCtx(ctx, size, func(y int) {
		w := make([]float64, len(f.Prims))
		var lastKey [4]int64
		var keep *scenesculpt.SculptKeep
		for x := range size {
			if (x&63) == 0 && ctx.Err() != nil {
				return
			}
			o := y*size + x
			bw, t, ok := scenesculpt.AtlasTexelBary(size, meshes, tris, owner[o], x, y)
			if !ok {
				continue
			}
			mesh := &meshes[t.Mesh]
			var wp [3]float64
			for k := range 3 {
				p := mesh.Positions[t.Idx[k]]
				wp[0] += bw[k] * float64(p.X)
				wp[1] += bw[k] * float64(p.Y)
				wp[2] += bw[k] * float64(p.Z)
			}
			sx := m[0]*wp[0] + m[4]*wp[1] + m[8]*wp[2] + float64(m[12])
			sy := m[1]*wp[0] + m[5]*wp[1] + m[9]*wp[2] + float64(m[13])
			sz := m[2]*wp[0] + m[6]*wp[1] + m[10]*wp[2] + float64(m[14])
			tag := int32(0)
			if tags != nil {
				tag = tags[t.Mesh][t.Idx[0]]
			}
			sf := f.SurfaceField(tag)
			brickSide := scenesculpt.SculptBrick * sf.InternalVoxel
			key := [4]int64{int64(math.Floor((sx - sf.MinB[0]) / brickSide)), int64(math.Floor((sy - sf.MinB[1]) / brickSide)), int64(math.Floor((sz - sf.MinB[2]) / brickSide)), int64(tag)}
			if keep == nil || key != lastKey {
				keep, lastKey = keepAt(key), key
			}
			sf.BlendOf(keep, sx, sy, sz, edges[t.Mesh][t.Tri], w, nil, scenesculpt.BlendTexel)
			c := f.BlendColorAt(w, sx, sy, sz)
			lin[3*o], lin[3*o+1], lin[3*o+2] = float32(c[0]), float32(c[1]), float32(c[2])
		}
	}); err != nil {
		return nil, 0, err
	}
	img, covered := scenesculpt.FinishAtlas(size, lin, owner)
	return img, covered, nil
}

// EdgeBands is, for each triangle of the meshes, the narrowest band a size x size map over their UVs blends a paint's edge over there, a texel and a half, and the widest of them: a texel that took the colour of its middle alone would show a hard edge as steps, however large the map. Every chart need not have texels of the same size.
func (f *SculptField) EdgeBands(meshes []render3d.Mesh, inv math3d.Mat4, size int) (bands [][]float64, widest float64) {
	mean := mapTexel(meshes, inv, size)
	bands = make([][]float64, len(meshes))
	for mi := range meshes {
		bands[mi] = make([]float64, len(meshes[mi].Indices)/3)
		for t := range bands[mi] {
			texel := mean
			if _, area, texArea := mapTriangle(&meshes[mi], inv, 3*t, size); texArea > 0 {
				texel = min(math.Sqrt(area/texArea), 2*mean)
			}
			bands[mi][t] = 1.5 * texel
			widest = max(widest, bands[mi][t])
		}
	}
	return bands, widest
}
