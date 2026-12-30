package scenepagoda

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// BakeSculptNormals bakes the detail the extracted mesh does not hold into one size x size tangent-space normal map over the UVs of sc's parts, a sculpt wrapped by WrapSculptAsScene whose mesh was unwrapped before PaintSculpt split it, with toWorld the transform the mesh modifiers applied from sculpt space (MeshProcessReport.Transform). The high-resolution source is the field itself with every detail layer, `layer: normal` included and stripes finer than the texels faded out (SculptField.ForMap), rather than a dense mesh: each covered texel's point on the low mesh is mapped into sculpt space and searched along the interpolated mesh normal, out to the cage on either side, for the detailed surface, whose gradient there, expressed in the texel's tangent frame, is the texel's normal.
//
// The tangents are written on every part first, in glTF's convention (gltfTangents), so the exported TANGENT, the renderer and the bake use one frame. Each part's material then samples the map with a NormalScale of 1. A texel whose search finds no sign change takes the normal at the closest surface point three Newton steps from it, and counts as a miss.
func BakeSculptNormals(sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4, size int) (scenesculpt.SculptNormalMap, error) {
	return BakeSculptNormalsCtx(context.Background(), sc, f, toWorld, size)
}

// BakeSculptNormalsCtx is BakeSculptNormals that stops promptly when ctx is cancelled.
func BakeSculptNormalsCtx(ctx context.Context, sc *sceneclothedit1.Scene, f *sceneclothedit2.SculptField, toWorld math3d.Mat4, size int) (scenesculpt.SculptNormalMap, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return scenesculpt.SculptNormalMap{}, err
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) == 0 {
		return scenesculpt.SculptNormalMap{}, errors.New("sculpt normal map: expected one drawable with parts")
	}
	if size < 1 {
		return scenesculpt.SculptNormalMap{}, fmt.Errorf("sculpt normal map: size %d is not positive", size)
	}
	inv, ok := toWorld.Inverse()
	if !ok {
		return scenesculpt.SculptNormalMap{}, errors.New("sculpt normal map: the mesh transform is not invertible")
	}
	d := sc.Built.Drawables[0]
	meshes := make([]render3d.Mesh, len(d.Parts))
	for i := range d.Parts {
		p := &d.Parts[i]
		n := len(p.Mesh.Positions)
		if len(p.Mesh.UVs) != n || len(p.Mesh.Normals) != n || n == 0 {
			return scenesculpt.SculptNormalMap{}, fmt.Errorf("sculpt normal map: part %d has %d UVs and %d normals for %d vertices", i, len(p.Mesh.UVs), len(p.Mesh.Normals), n)
		}
		if err := scenemesh.GltfTangents(&p.Mesh); err != nil {
			return scenesculpt.SculptNormalMap{}, fmt.Errorf("sculpt normal map: part %d tangents: %w", i, err)
		}
		meshes[i] = p.Mesh
	}
	if f.HasShells() && sc.SculptShellTags == nil {
		return scenesculpt.SculptNormalMap{}, errors.New("sculpt normal map: a sculpt with separate shells must be painted by PaintSculpt first")
	}
	b := NewNormalBaker(f.ForMap(meshes, inv, size), toWorld, inv)
	img, rep, err := b.bakeCtx(ctx, size, meshes, sc.SculptShellTags)
	if err != nil {
		return scenesculpt.SculptNormalMap{}, err
	}
	rep.Layers = f.NormalLayerTexels(meshes, inv, size)
	tex := &scenemodel.Texture{
		Name:    d.Object + "_normal",
		Image:   img,
		Sampler: render3d.SamplerLinearClamp(),
		Mipmaps: true,
	}
	for i := range d.Parts {
		d.Parts[i].Material.NormalTexture = tex
		d.Parts[i].Material.NormalScale = 1
	}
	return rep, nil
}

// normalBaker holds what every texel of a bake reads: the detailed field, one bakeSurface per surface it extracts (the main solid, then each separate shell, indexed by surface tag), and the matrices between mesh and sculpt space (m maps mesh to sculpt, w sculpt to mesh, both column-major).
type normalBaker struct {
	f    *sceneclothedit2.SculptField
	surf []*bakeSurface
	m, w [16]float64
}

// bakeBrick is the side in voxels of the bricks a bake finds its keeps for. A bake reads the field many times around each texel, so it gains from smaller bricks, which keep fewer primitives, than the ones the mesh is extracted by; below 3 their number costs more memory than they save time.
const bakeBrick = 3.0

// bakeSurface is one surface's field and grid as a bake reads them: the brick keeps shared across rows, the brick side and reach, the gradient step and the search's step, all from the surface's own voxel, so a texel of a separate shell searches that shell's field alone, on its grid.
type bakeSurface struct {
	F     *sceneclothedit2.SculptField `json:"-" yaml:"-" xml:"-"`
	keeps sync.Map
	side  float64
	reach float64
	Eps   float64 `json:"-" yaml:"-" xml:"-"`
	step  float64
}

func NewNormalBaker(f *sceneclothedit2.SculptField, toWorld, inv math3d.Mat4) *normalBaker {
	b := &normalBaker{f: f}
	finest := f.FinestDetail()
	for tag := range 1 + len(f.Shells) {
		sf := f.SurfaceField(int32(tag))
		b.surf = append(b.surf, &bakeSurface{F: sf, side: bakeBrick * sf.InternalVoxel, reach: (bakeBrick/2*math.Sqrt(3) + 0.01) * sf.InternalVoxel, step: sf.InternalVoxel / 2, Eps: min(sf.InternalVoxel, finest) / 8})
	}
	for i := range 16 {
		b.m[i], b.w[i] = float64(inv[i]), float64(toWorld[i])
	}
	return b
}

// sampler evaluates one surface's field with the keep of the brick of bakeBrick voxels holding each point, which gives the whole field's value exactly there, remembering the last brick it used.
type Sampler struct {
	S    *bakeSurface `json:"-" yaml:"-" xml:"-"`
	key  [3]int64
	keep *scenesculpt.SculptKeep
}

// on points the sampler at the surface tagged tag.
func (s *Sampler) On(b *normalBaker, tag int32) {
	if bs := b.surf[tag]; bs != s.S {
		s.S, s.keep = bs, nil
	}
}

func (s *Sampler) Sdf(p [3]float64) float64 {
	bs := s.S
	key := [3]int64{int64(math.Floor((p[0] - bs.F.MinB[0]) / bs.side)), int64(math.Floor((p[1] - bs.F.MinB[1]) / bs.side)), int64(math.Floor((p[2] - bs.F.MinB[2]) / bs.side))}
	if s.keep == nil || key != s.key {
		s.key, s.keep = key, bs.keepAt(key)
	}
	return bs.F.SdfOf(s.keep, p[0], p[1], p[2])
}

// keepAt is the keep of brick key, computed by the first caller that needs it and shared; it depends only on the brick, so which row computes it does not change the bake.
func (bs *bakeSurface) keepAt(key [3]int64) *scenesculpt.SculptKeep {
	if k, ok := bs.keeps.Load(key); ok {
		return k.(*scenesculpt.SculptKeep)
	}
	var c [3]float64
	for a := range 3 {
		c[a] = bs.F.MinB[a] + (float64(key[a])+0.5)*bs.side
	}
	k := &scenesculpt.SculptKeep{}
	bs.F.Bound(c[0], c[1], c[2], bs.reach, k)
	actual, _ := bs.keeps.LoadOrStore(key, k)
	return actual.(*scenesculpt.SculptKeep)
}

// grad is the field's central-difference gradient at p.
func (s *Sampler) Grad(p [3]float64) [3]float64 {
	e := s.S.Eps
	var g [3]float64
	for c := range 3 {
		a, z := p, p
		a[c] += e
		z[c] -= e
		g[c] = (s.Sdf(a) - s.Sdf(z)) / (2 * e)
	}
	return g
}

// point maps the mesh-space point p into sculpt space.
func (b *normalBaker) Point(p [3]float64) [3]float64 {
	m := &b.m
	return [3]float64{m[0]*p[0] + m[4]*p[1] + m[8]*p[2] + m[12], m[1]*p[0] + m[5]*p[1] + m[9]*p[2] + m[13], m[2]*p[0] + m[6]*p[1] + m[10]*p[2] + m[14]}
}

// normalToSculpt maps a mesh-space normal into sculpt space through the transpose of toWorld's linear part, the inverse-transpose of the map from mesh to sculpt.
func (b *normalBaker) NormalToSculpt(n [3]float64) [3]float64 {
	w := &b.w
	return [3]float64{w[0]*n[0] + w[1]*n[1] + w[2]*n[2], w[4]*n[0] + w[5]*n[1] + w[6]*n[2], w[8]*n[0] + w[9]*n[1] + w[10]*n[2]}
}

// normalToMesh maps a sculpt-space normal into mesh space through the inverse-transpose of toWorld's linear part.
func (b *normalBaker) normalToMesh(n [3]float64) [3]float64 {
	m := &b.m
	return [3]float64{m[0]*n[0] + m[1]*n[1] + m[2]*n[2], m[4]*n[0] + m[5]*n[1] + m[6]*n[2], m[8]*n[0] + m[9]*n[1] + m[10]*n[2]}
}

// cage is how far each texel searches along its normal: 1.5 times the farthest any low vertex lies from the detailed surface it came from (the main solid's, or its separate shell's, by tags, nil without shells), so decimation and smoothing are measured rather than guessed, plus two voxels of the coarsest surface.
func (b *normalBaker) CageCtx(ctx context.Context, meshes []render3d.Mesh, tags [][]int32) (float64, error) {
	type vert struct {
		p   [3]float64
		tag int32
	}
	var verts []vert
	for mi, m := range meshes {
		for v, p := range m.Positions {
			tag := int32(0)
			if tags != nil {
				tag = tags[mi][v]
			}
			verts = append(verts, vert{b.Point([3]float64{float64(p.X), float64(p.Y), float64(p.Z)}), tag})
		}
	}
	chunks := (len(verts) + 1023) / 1024
	far := make([]float64, chunks)
	if err := scenesculpt.ParallelCtx(ctx, chunks, func(c int) {
		var s Sampler
		for _, v := range verts[c*1024 : min(c*1024+1024, len(verts))] {
			s.On(b, v.tag)
			far[c] = max(far[c], math.Abs(s.Sdf(v.p)))
		}
	}); err != nil {
		return 0, err
	}
	r, voxel := 0.0, 0.0
	for _, v := range far {
		r = max(r, v)
	}
	for _, bs := range b.surf {
		voxel = max(voxel, bs.F.InternalVoxel)
	}
	return 1.5*r + 2*voxel, nil
}

func (b *normalBaker) cage(meshes []render3d.Mesh, tags [][]int32) float64 {
	c, _ := b.CageCtx(context.Background(), meshes, tags)
	return c
}

// bake bakes the size x size map over meshes' UVs, each texel on the field of its triangle's surface by tags (each mesh's vertex surface tags, nil without separate shells), so a texel of one shell never finds another shell's surface or the main solid's, however close they lie. Rows run in parallel, each writing only its own texels and its own miss count.
func (b *normalBaker) bakeCtx(ctx context.Context, size int, meshes []render3d.Mesh, tags [][]int32) (*image.NRGBA, scenesculpt.SculptNormalMap, error) {
	owner, tris := scenesculpt.RasterizeAtlas(size, meshes)
	cage, err := b.CageCtx(ctx, meshes, tags)
	if err != nil {
		return nil, scenesculpt.SculptNormalMap{}, err
	}
	lin := make([]float32, size*size*3)
	misses := make([]int, size)
	if err := scenesculpt.ParallelCtx(ctx, size, func(y int) {
		var s Sampler
		for x := range size {
			if (x&63) == 0 && ctx.Err() != nil {
				return
			}
			o := y*size + x
			bw, t, ok := scenesculpt.AtlasTexelBary(size, meshes, tris, owner[o], x, y)
			if !ok {
				continue
			}
			tag := int32(0)
			if tags != nil {
				tag = tags[t.Mesh][t.Idx[0]]
			}
			s.On(b, tag)
			m := &meshes[t.Mesh]
			var pos, nrm, tan [3]float64
			var tw float64
			for k := range 3 {
				vi := t.Idx[k]
				p, n, tg := m.Positions[vi], m.Normals[vi], m.Tangents[vi]
				pos = [3]float64{pos[0] + bw[k]*float64(p.X), pos[1] + bw[k]*float64(p.Y), pos[2] + bw[k]*float64(p.Z)}
				nrm = [3]float64{nrm[0] + bw[k]*float64(n.X), nrm[1] + bw[k]*float64(n.Y), nrm[2] + bw[k]*float64(n.Z)}
				tan = [3]float64{tan[0] + bw[k]*float64(tg.X), tan[1] + bw[k]*float64(tg.Y), tan[2] + bw[k]*float64(tg.Z)}
				tw += bw[k] * float64(tg.W)
			}
			hit, found := b.Search(&s, b.Point(pos), scenesculpt.Unit3(b.NormalToSculpt(nrm)), cage)
			if !found {
				misses[y]++
			}
			nh := scenesculpt.Unit3(b.normalToMesh(scenesculpt.Unit3(s.Grad(hit))))
			// The tangent frame NSGo Game's shader builds: t is the tangent made perpendicular to the interpolated normal, and b = cross(n, t) * sign(w).
			n := scenesculpt.Unit3(nrm)
			tt := scenesculpt.Unit3(scenecore3.Sub3(tan, scenesculpt.Scale3(n, scenecore3.Dot3(n, tan))))
			bt := scenecore3.Cross3(n, tt)
			if tw < 0 {
				bt = scenesculpt.Scale3(bt, -1)
			}
			lin[3*o], lin[3*o+1], lin[3*o+2] = float32(scenecore3.Dot3(nh, tt)), float32(scenecore3.Dot3(nh, bt)), float32(scenecore3.Dot3(nh, n))
		}
	}); err != nil {
		return nil, scenesculpt.SculptNormalMap{}, err
	}
	cov := scenesculpt.DilateAtlas(size, lin, owner)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	enc := func(v float32) uint8 { return uint8(math.Round(max(0, min(1, float64(v)*0.5+0.5)) * 255)) }
	for o := range cov {
		p := img.Pix[4*o : 4*o+4 : 4*o+4]
		if cov[o] {
			p[0], p[1], p[2] = enc(lin[3*o]), enc(lin[3*o+1]), enc(lin[3*o+2])
		} else {
			// The flat normal, so a texel no chart reaches never tilts the surface.
			p[0], p[1], p[2] = 128, 128, 255
		}
		p[3] = 255
	}
	covered, missed := 0, 0
	for _, own := range owner {
		if own != scenesculpt.AtlasUncovered {
			covered++
		}
	}
	for _, n := range misses {
		missed += n
	}
	return img, scenesculpt.SculptNormalMap{
		Size:     size,
		Coverage: math.Round(float64(covered)/float64(size*size)*1e4) / 1e4,
		Cage:     math.Round(cage*1e6) / 1e6,
		Misses:   missed,
		Covered:  covered,
	}, nil
}

// search looks for the detailed surface from p0 along dir: it samples at 0, +h, -h, +2h, -2h ... out to the cage, half a voxel apart, takes the first step whose sign differs from the step before it on the same side, and halves that bracket sculptNormalBisections times. Without a sign change it takes three Newton steps towards the closest surface point and reports false.
func (b *normalBaker) Search(s *Sampler, p0, dir [3]float64, cage float64) ([3]float64, bool) {
	at := func(t float64) [3]float64 { return [3]float64{p0[0] + t*dir[0], p0[1] + t*dir[1], p0[2] + t*dir[2]} }
	f0 := s.Sdf(p0)
	if f0 == 0 {
		return p0, true
	}
	prev := [2]float64{f0, f0}
	step := s.S.step
	steps := int(math.Ceil(cage / step))
	for k := 1; k <= steps; k++ {
		for side, sign := range [2]float64{1, -1} {
			t := sign * min(float64(k)*step, cage)
			v := s.Sdf(at(t))
			if (v < 0) != (prev[side] < 0) || v == 0 {
				lo, hi := sign*min(float64(k-1)*step, cage), t
				flo := prev[side]
				for range scenesculpt.SculptNormalBisections {
					mid := (lo + hi) / 2
					if fm := s.Sdf(at(mid)); (fm < 0) == (flo < 0) {
						lo, flo = mid, fm
					} else {
						hi = mid
					}
				}
				return at((lo + hi) / 2), true
			}
			prev[side] = v
		}
	}
	p := p0
	for range 3 {
		g := s.Grad(p)
		g2 := scenecore3.Dot3(g, g)
		if g2 < 1e-24 {
			break
		}
		p = scenecore3.Sub3(p, scenesculpt.Scale3(g, s.Sdf(p)/g2))
	}
	return p, false
}
