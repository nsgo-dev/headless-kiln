package sceneassembly

import (
	"context"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemeshops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// bakeUnwrapMax is the largest atlas UnwrapForBake charts a part at before it packs the charts of all of them into the one the bake fills.
	bakeUnwrapMax = 8192
	// bakePackMax is how far UnwrapForBake doubles that atlas when the gaps between the charts alone do not fit it.
	bakePackMax = 2048
	// bakeGapMin is the fewest texels UnwrapForBake leaves between two charts of an atlas too small for the gaps it would have.
	bakeGapMin = 2
	// bakeDensityEven is how many times denser than its emptiest part a source's textures may be on its fullest before UnwrapForBake sizes the charts by them, and bakeDensityMax how many times larger or smaller than its area alone gives that makes a chart.
	bakeDensityEven = 1.25
	bakeDensityMax  = 2.0
)

// UnwrapForBake gives the visible parts of b new UV charts packed into one atlas of size texels, as far apart as a bake grows them where they fit so, and returns the size of the atlas they fit, which is larger when there are too many for size. The charts are sized by the surface they cover and, where the textures of src, the model the bake reads, are finer on some parts than on others, as a painted face's are, by that too. A vertex stays one vertex within a chart. Of charts cut by plane and charts unfolded it keeps those that leave the surface more texels. The materials keep their texture maps, whose UVs these replace, so call it for parts whose maps a bake is about to replace.
func UnwrapForBake(b, src *scenemodel.Built, size, margin int) (int, error) {
	restore := scenemesh.SnapshotDrawableMeshes(b)
	margin = 2 * max(margin, scenesculpt.ColorTextureDilation)
	detail := newSourceDetail(src)
	unwrap := func(unfold bool) (int, float64, error) {
		_, err := scenemeshops.ApplyMeshModifiersCtx(context.Background(), b, scenemesh.MeshProcessOptions{
			UnwrapUV:              true,
			UnwrapAtlasSize:       size,
			UnwrapAtlasMax:        max(size, bakeUnwrapMax),
			UnwrapUnfold:          unfold,
			UnwrapReplaceTextures: true,
		})
		if err != nil {
			return 0, 0, err
		}
		if detail != nil {
			detail.scaleCharts(b)
		}
		for at := size; ; at *= 2 {
			var err error
			for gap := margin; gap >= bakeGapMin; gap /= 2 {
				var rep sceneuvpack.UVPackReport
				if rep, err = sceneuvpack.PackBuiltUVs(b, "", sceneuvpack.UVPackOptions{Size: at, Margin: gap, KeepScale: detail != nil}); err == nil {
					return at, rep.TexelDensity / float64(at), nil
				}
			}
			if at*2 > bakePackMax {
				return 0, 0, err
			}
		}
	}
	at, density, err := unwrap(false)
	if err != nil {
		return 0, err
	}
	planar := scenelod.CaptureLODParts(b)
	restore()
	if uat, unfolded, err := unwrap(true); err == nil && unfolded > density {
		return uat, nil
	}
	scenelod.RestoreLODParts(planar)
	return at, nil
}

// sourceDetail is how fine the textures of a bake's source are over its surface.
type sourceDetail struct {
	bvh *scenecore7.SurfaceBVH
	// texels is, for each triangle of bvh, the texels its part's textures have on a square metre of it, and mean that of the whole surface.
	texels []float64
	mean   float64
}

// newSourceDetail measures src, or returns nil when its textures are about as fine on every part.
func newSourceDetail(src *scenemodel.Built) *sourceDetail {
	d := &sourceDetail{}
	var tris [][3][3]float64
	lo, hi, all, texels := math.Inf(1), 0.0, 0.0, 0.0
	for _, pt := range scenemesh.RestPartTriangles(src) {
		area := 0.0
		for _, t := range pt.Tris {
			area += triArea(t)
		}
		if area <= 0 {
			continue
		}
		on := partTexels(pt.Part)
		all, texels = all+area, texels+on
		lo, hi = min(lo, on/area), max(hi, on/area)
		tris = append(tris, pt.Tris...)
		for range pt.Tris {
			d.texels = append(d.texels, on/area)
		}
	}
	if texels <= 0 || hi <= lo*bakeDensityEven*bakeDensityEven {
		return nil
	}
	d.mean = texels / all
	d.bvh = scenecore8.NewSurfaceBVH(tris)
	return d
}

func triArea(t [3][3]float64) float64 {
	u := [3]float64{t[1][0] - t[0][0], t[1][1] - t[0][1], t[1][2] - t[0][2]}
	v := [3]float64{t[2][0] - t[0][0], t[2][1] - t[0][1], t[2][2] - t[0][2]}
	return 0.5 * math.Sqrt(math.Pow(u[1]*v[2]-u[2]*v[1], 2)+math.Pow(u[2]*v[0]-u[0]*v[2], 2)+math.Pow(u[0]*v[1]-u[1]*v[0], 2))
}

// partTexels counts the texels of its base colour, or without one of its largest map, that the triangles of p show, and without any its vertex colours.
func partTexels(p *scenemodel.Part) float64 {
	size := 0
	if t := p.Material.BaseColorTexture; scenelod.HasTextureImage(t) {
		size = t.Image.Bounds().Dx() * t.Image.Bounds().Dy()
	} else {
		for _, m := range sceneuvsets.Textures(&p.Material) {
			if t := *m.Field; scenelod.HasTextureImage(t) {
				size = max(size, t.Image.Bounds().Dx()*t.Image.Bounds().Dy())
			}
		}
	}
	uvs, at := sceneuvsets.Raw(&p.Mesh, &p.Material, sceneuvsets.BaseColor)
	if size == 0 || len(uvs) != len(p.Mesh.Positions) {
		return float64(max(len(p.VertexColors), len(p.Mesh.Colors), len(p.Mesh.LinearColors)))
	}
	tr := sceneuvsets.TransformOf(at)
	area := 0.0
	scenecore2.ForEachTriangle(p.Mesh, func(i0, i1, i2 int) {
		ax, ay := tr.Apply(float64(uvs[i0].X), float64(uvs[i0].Y))
		bx, by := tr.Apply(float64(uvs[i1].X), float64(uvs[i1].Y))
		cx, cy := tr.Apply(float64(uvs[i2].X), float64(uvs[i2].Y))
		area += 0.5 * math.Abs((bx-ax)*(cy-ay)-(by-ay)*(cx-ax))
	})
	return area * float64(size)
}

// scaleCharts brings the UV charts of b's visible parts to their size in metres, times how much finer than the rest the source's textures are under each, halfway there so that a small part with a large texture does not take the atlas from the others.
func (s *sourceDetail) scaleCharts(b *scenemodel.Built) {
	for _, pt := range scenemesh.RestPartTriangles(b) {
		m := &pt.Part.Mesh
		if len(m.UVs) != len(m.Positions) {
			continue
		}
		island, n := sceneuvpack.UVIslands(m.UVs, m.Indices)
		type chart struct{ area, uv, texels float64 }
		charts := make([]chart, n)
		i := 0
		scenecore2.ForEachTriangle(*m, func(a, b, c int) {
			t := pt.Tris[i]
			i++
			ch := &charts[island[a]]
			area := triArea(t)
			ch.area += area
			u, v, w := m.UVs[a], m.UVs[b], m.UVs[c]
			ch.uv += 0.5 * math.Abs(float64((v.X-u.X)*(w.Y-u.Y)-(v.Y-u.Y)*(w.X-u.X)))
			if ti, _ := s.bvh.Closest([3]float64{(t[0][0] + t[1][0] + t[2][0]) / 3, (t[0][1] + t[1][1] + t[2][1]) / 3, (t[0][2] + t[1][2] + t[2][2]) / 3}, nil); ti >= 0 {
				ch.texels += area * s.texels[ti]
			}
		})
		for v := range m.UVs {
			if island[v] < 0 {
				continue
			}
			ch := charts[island[v]]
			if ch.area <= 0 || ch.uv <= 0 {
				continue
			}
			// texels per area is the square of the density, and halfway to it another square root.
			finer := math.Sqrt(math.Sqrt(ch.texels / ch.area / s.mean))
			k := float32(math.Sqrt(ch.area/ch.uv) * min(max(finer, 1/bakeDensityMax), bakeDensityMax))
			m.UVs[v] = m.UVs[v].Scale(k)
			if len(m.UV2s) == len(m.UVs) {
				m.UV2s[v] = m.UVs[v]
			}
		}
	}
}

// bakeCageReach is a cage offset that clears the high-poly surface everywhere and no more: how far apart the two surfaces lie, measured both ways, and a little over. A longer ray starts outside a neighbouring part, such as the scarf over a neck, and samples that instead.
func bakeCageReach(high, low *scenemodel.Built, diag float64) float64 {
	return max(1.25*scenemesh.CaptureSurface(high).Deviation(low, math3d.Mat4Identity()).Max, 1e-3*diag)
}
