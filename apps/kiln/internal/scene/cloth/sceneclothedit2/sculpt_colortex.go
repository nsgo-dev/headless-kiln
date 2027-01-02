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
	lin, owner, err := f.bakeAtlas(ctx, size, meshes, inv, tags, func(_ *SculptField, _ *scenesculpt.SculptKeep, p [3]float64, _ float64, w, _ []float64) [3]float64 {
		return f.BlendColorAt(w, p[0], p[1], p[2])
	})
	if err != nil {
		return nil, 0, err
	}
	img, covered := scenesculpt.FinishAtlas(size, lin, owner)
	return img, covered, nil
}

// BakeLightAtlasCtx is BakeFieldAtlasCtx of the light the surface gives off: an sRGB image of it over its brightest channel anywhere, peak, 0 where nothing glows.
func (f *SculptField) BakeLightAtlasCtx(ctx context.Context, size int, meshes []render3d.Mesh, inv math3d.Mat4, tags [][]int32) (img *image.NRGBA, covered int, peak float32, err error) {
	lin, owner, err := f.bakeAtlas(ctx, size, meshes, inv, tags, f.blendLightAt)
	if err != nil {
		return nil, 0, 0, err
	}
	for _, v := range lin {
		peak = max(peak, v)
	}
	if peak > 0 {
		for i := range lin {
			lin[i] /= peak
		}
	}
	img, covered = scenesculpt.FinishAtlas(size, lin, owner)
	return img, covered, peak, nil
}

// texelValue is what a bake puts at the point p of the surface sf, whose colour weights are w, folded over keep with the paints' edges at least minK wide; aux is room for other weights.
type texelValue func(sf *SculptField, keep *scenesculpt.SculptKeep, p [3]float64, minK float64, w, aux []float64) [3]float64

// edgeStep is how far the square roots of two texels' values differ, of the brightest, for an edge to run between them.
const edgeStep = 0.05

// bakeAtlas evaluates value at every covered texel, as BakeFieldAtlasCtx says, into three values per texel, with the triangle that owns each.
func (f *SculptField) bakeAtlas(ctx context.Context, size int, meshes []render3d.Mesh, inv math3d.Mat4, tags [][]int32, value texelValue) ([]float32, []int32, error) {
	owner, tris := scenesculpt.RasterizeAtlas(size, meshes)
	sharp := f.HasGradients()
	if sharp {
		scenesculpt.CoverTouched(size, meshes, owner, tris)
	}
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
		k := scenesculpt.KeepOf(func(k *scenesculpt.SculptKeep) { sf.ColorBoundIn(c[0], c[1], c[2], reach, widest, k) })
		actual, _ := keeps.LoadOrStore(key, &k)
		return actual.(*scenesculpt.SculptKeep)
	}
	lin := make([]float32, size*size*3)
	// sample is the value (dx, dy) texels from the centre of texel (x, y), where o is its index.
	type room struct {
		w, aux  []float64
		lastKey [4]int64
		keep    *scenesculpt.SculptKeep
	}
	sample := func(r *room, x, y, o int, dx, dy float64) ([3]float64, bool) {
		bw, t, ok := scenesculpt.AtlasPointBary(size, meshes, tris, owner[o], x, y, dx, dy)
		if !ok {
			return [3]float64{}, false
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
		if r.keep == nil || key != r.lastKey {
			r.keep, r.lastKey = keepAt(key), key
		}
		sf.BlendOf(r.keep, sx, sy, sz, edges[t.Mesh][t.Tri], r.w, nil, scenesculpt.BlendTexel)
		return value(sf, r.keep, [3]float64{sx, sy, sz}, edges[t.Mesh][t.Tri], r.w, r.aux), true
	}
	rows := func(texel func(r *room, x, y, o int)) error {
		return scenesculpt.ParallelCtx(ctx, size, func(y int) {
			r := room{w: make([]float64, len(f.Prims)), aux: make([]float64, len(f.Prims))}
			for x := range size {
				if (x&63) == 0 && ctx.Err() != nil {
					return
				}
				texel(&r, x, y, y*size+x)
			}
		})
	}
	if err := rows(func(r *room, x, y, o int) {
		if c, ok := sample(r, x, y, o, 0, 0); ok {
			lin[3*o], lin[3*o+1], lin[3*o+2] = float32(c[0]), float32(c[1]), float32(c[2])
		}
	}); err != nil {
		return nil, nil, err
	}
	if !sharp {
		return lin, owner, nil
	}
	// Where a texel differs from one beside it an edge runs through, which the middle alone would draw as steps, so it takes the mean of four points instead. A paint's edge is as wide as a texel already; the seam between two primitives is not.
	var peak float32
	for _, v := range lin {
		peak = max(peak, v)
	}
	root := make([]float32, len(lin))
	for i, v := range lin {
		root[i] = float32(math.Sqrt(float64(v)))
	}
	step := float32(edgeStep * math.Sqrt(float64(peak)))
	edge := func(x, y, o int) bool {
		for _, n := range [4][2]int{{x - 1, y}, {x + 1, y}, {x, y - 1}, {x, y + 1}} {
			q := n[1]*size + n[0]
			if n[0] < 0 || n[1] < 0 || n[0] >= size || n[1] >= size || owner[q] == scenesculpt.AtlasUncovered {
				continue
			}
			for c := range 3 {
				if d := root[3*o+c] - root[3*q+c]; d > step || d < -step {
					return true
				}
			}
		}
		return false
	}
	if err := rows(func(r *room, x, y, o int) {
		if owner[o] == scenesculpt.AtlasUncovered || !edge(x, y, o) {
			return
		}
		var sum [3]float64
		for _, d := range [4][2]float64{{-.125, -.375}, {.375, -.125}, {.125, .375}, {-.375, .125}} {
			c, _ := sample(r, x, y, o, d[0], d[1])
			for a := range 3 {
				sum[a] += c[a]
			}
		}
		lin[3*o], lin[3*o+1], lin[3*o+2] = float32(sum[0]/4), float32(sum[1]/4), float32(sum[2]/4)
	}); err != nil {
		return nil, nil, err
	}
	return lin, owner, nil
}

// EdgeBands is, for each triangle of the meshes, the narrowest band a size x size map over their UVs blends a paint's edge over there, a texel and a half, and the widest of them: a texel that took the colour of its middle alone would show a hard edge as steps, however large the map. Every chart need not have texels of the same size.
func (f *SculptField) EdgeBands(meshes []render3d.Mesh, inv math3d.Mat4, size int) (bands [][]float64, widest float64) {
	mean := MapTexel(meshes, inv, size)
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
