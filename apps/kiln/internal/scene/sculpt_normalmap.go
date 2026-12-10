package scene

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"slices"
	"sync"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// SculptNormalMap reports the tangent-space normal map BakeSculptNormals baked from a sculpt's field.
type SculptNormalMap struct {
	// Size is the texture's width and height in texels.
	Size int `json:"size"`
	// Coverage is the fraction of the texture's texels whose centres a triangle covers, before the charts are dilated.
	Coverage float64 `json:"coverage"`
	// Cage is how far, in metres of sculpt space, each texel's search for the detailed surface reached along the mesh normal on either side.
	Cage float64 `json:"cage"`
	// Misses is how many covered texels found no surface along their search, and took the detailed surface's normal at the nearest point Newton steps reach instead.
	Misses int `json:"misses"`
	// Covered is how many texels a triangle covers.
	Covered int `json:"-"`
	// Layers is how finely the map samples each `layer: normal` detail layer on the surface it moves, in file order of its owner.
	Layers []SculptNormalLayer `json:"layers,omitempty"`
}

// SculptNormalLayer is how finely a baked normal map samples one `layer: normal` detail layer on the triangles it moves.
type SculptNormalLayer struct {
	// Path is the layer's field path, "primitives[i].detail[k]" or "groups[g].detail[k]"; a repeat's copies are measured together under the repeated primitive's path.
	Path string `json:"path"`
	// Finest is the wavelength of the layer's finest octave in metres of sculpt space, the smallest over a repeat's copies.
	Finest float64 `json:"finest"`
	// Texels is how many texels span Finest on the triangles the layer moves: the square root of their texel area over their area, times Finest. Below SculptNormalMinTexels the map aliases the layer into noise.
	Texels float64 `json:"texels"`
}

// SculptNormalMinTexels is how many texels a normal map needs across a normal layer's finest octave to carry it.
const SculptNormalMinTexels = 2

// NormalLayerDensity is the most texels per metre of sculpt space any `layer: normal` detail layer needs, SculptNormalMinTexels across its finest octave, or 0 without one: the density -normal-map auto asks of the UV atlas.
func (f *SculptField) NormalLayerDensity() float64 {
	need := 0.0
	f.eachDetail(func(c *compiledDetail) {
		for i := range c.layers {
			if l := &c.layers[i]; l.normal {
				need = max(need, SculptNormalMinTexels/(l.scale*c.s/math.Pow(2, float64(l.octaves-1))))
			}
		}
	})
	return need
}

// sculptNormalBisections is how many times a texel's bracket around the surface is halved: 24 halvings of half a voxel place the hit far below any texel's size.
const sculptNormalBisections = 24

// BakeSculptNormals bakes the detail the extracted mesh does not hold into one size x size tangent-space normal map over the UVs of sc's parts, a sculpt wrapped by WrapSculptAsScene whose mesh was unwrapped before PaintSculpt split it, with toWorld the transform the mesh modifiers applied from sculpt space (MeshProcessReport.Transform). The high-resolution source is the field itself with every detail layer, `layer: normal` included, rather than a dense mesh: each covered texel's point on the low mesh is mapped into sculpt space and searched along the interpolated mesh normal, out to the cage on either side, for the detailed surface, whose gradient there, expressed in the texel's tangent frame, is the texel's normal.
//
// The tangents are written on every part first, in glTF's convention (gltfTangents), so the exported TANGENT, the renderer and the bake use one frame. Each part's material then samples the map with a NormalScale of 1. A texel whose search finds no sign change takes the normal at the closest surface point three Newton steps from it, and counts as a miss.
func BakeSculptNormals(sc *Scene, f *SculptField, toWorld math3d.Mat4, size int) (SculptNormalMap, error) {
	return BakeSculptNormalsCtx(context.Background(), sc, f, toWorld, size)
}

// BakeSculptNormalsCtx is BakeSculptNormals that stops promptly when ctx is cancelled.
func BakeSculptNormalsCtx(ctx context.Context, sc *Scene, f *SculptField, toWorld math3d.Mat4, size int) (SculptNormalMap, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return SculptNormalMap{}, err
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) == 0 {
		return SculptNormalMap{}, errors.New("sculpt normal map: expected one drawable with parts")
	}
	if size < 1 {
		return SculptNormalMap{}, fmt.Errorf("sculpt normal map: size %d is not positive", size)
	}
	inv, ok := toWorld.Inverse()
	if !ok {
		return SculptNormalMap{}, errors.New("sculpt normal map: the mesh transform is not invertible")
	}
	d := sc.Built.Drawables[0]
	meshes := make([]render3d.Mesh, len(d.Parts))
	for i := range d.Parts {
		p := &d.Parts[i]
		n := len(p.Mesh.Positions)
		if len(p.Mesh.UVs) != n || len(p.Mesh.Normals) != n || n == 0 {
			return SculptNormalMap{}, fmt.Errorf("sculpt normal map: part %d has %d UVs and %d normals for %d vertices", i, len(p.Mesh.UVs), len(p.Mesh.Normals), n)
		}
		if err := gltfTangents(&p.Mesh); err != nil {
			return SculptNormalMap{}, fmt.Errorf("sculpt normal map: part %d tangents: %w", i, err)
		}
		meshes[i] = p.Mesh
	}
	if f.HasShells() && sc.sculptShellTags == nil {
		return SculptNormalMap{}, errors.New("sculpt normal map: a sculpt with separate shells must be painted by PaintSculpt first")
	}
	b := newNormalBaker(f.withNormalLayers(), toWorld, inv)
	img, rep, err := b.bakeCtx(ctx, size, meshes, sc.sculptShellTags)
	if err != nil {
		return SculptNormalMap{}, err
	}
	rep.Layers = f.normalLayerTexels(meshes, inv, size)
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

// withNormalLayers is a copy of the field, and of every shell's, that also evaluates the `layer: normal` detail layers: the detailed surface BakeSculptNormals searches for.
func (f *SculptField) withNormalLayers() *SculptField {
	full := *f
	full.normalLayers = true
	if len(f.shells) > 0 {
		full.shells = slices.Clone(f.shells)
		for k := range full.shells {
			sf := *f.shells[k].field
			sf.normalLayers = true
			full.shells[k].field = &sf
		}
	}
	return &full
}

// normalBaker holds what every texel of a bake reads: the detailed field, one bakeSurface per surface it extracts (the main solid, then each separate shell, indexed by surface tag), and the matrices between mesh and sculpt space (m maps mesh to sculpt, w sculpt to mesh, both column-major).
type normalBaker struct {
	f    *SculptField
	surf []*bakeSurface
	m, w [16]float64
}

// bakeSurface is one surface's field and grid as a bake reads them: the brick keeps shared across rows, the brick side and reach, the gradient step and the search's step, all from the surface's own voxel, so a texel of a separate shell searches that shell's field alone, on its grid.
type bakeSurface struct {
	f     *SculptField
	keeps sync.Map
	side  float64
	reach float64
	eps   float64
	step  float64
}

func newNormalBaker(f *SculptField, toWorld, inv math3d.Mat4) *normalBaker {
	b := &normalBaker{f: f}
	finest := f.finestDetail()
	for tag := range 1 + len(f.shells) {
		sf := f.surfaceField(int32(tag))
		b.surf = append(b.surf, &bakeSurface{f: sf, side: sculptBrick * sf.voxel, reach: (sculptBrickReach*math.Sqrt(3) + 0.01) * sf.voxel, step: sf.voxel / 2, eps: min(sf.voxel, finest) / 8})
	}
	for i := range 16 {
		b.m[i], b.w[i] = float64(inv[i]), float64(toWorld[i])
	}
	return b
}

// sampler evaluates one surface's field with the keep of the 8-voxel brick holding each point, which gives the whole field's value exactly there, remembering the last brick it used.
type sampler struct {
	s    *bakeSurface
	key  [3]int64
	keep *sculptKeep
}

// on points the sampler at the surface tagged tag.
func (s *sampler) on(b *normalBaker, tag int32) {
	if bs := b.surf[tag]; bs != s.s {
		s.s, s.keep = bs, nil
	}
}

func (s *sampler) sdf(p [3]float64) float64 {
	bs := s.s
	key := [3]int64{int64(math.Floor((p[0] - bs.f.minB[0]) / bs.side)), int64(math.Floor((p[1] - bs.f.minB[1]) / bs.side)), int64(math.Floor((p[2] - bs.f.minB[2]) / bs.side))}
	if s.keep == nil || key != s.key {
		s.key, s.keep = key, bs.keepAt(key)
	}
	return bs.f.sdfOf(s.keep, p[0], p[1], p[2])
}

// keepAt is the keep of brick key, computed by the first caller that needs it and shared; it depends only on the brick, so which row computes it does not change the bake.
func (bs *bakeSurface) keepAt(key [3]int64) *sculptKeep {
	if k, ok := bs.keeps.Load(key); ok {
		return k.(*sculptKeep)
	}
	var c [3]float64
	for a := range 3 {
		c[a] = bs.f.minB[a] + (float64(key[a])+0.5)*bs.side
	}
	k := &sculptKeep{}
	bs.f.bound(c[0], c[1], c[2], bs.reach, k)
	actual, _ := bs.keeps.LoadOrStore(key, k)
	return actual.(*sculptKeep)
}

// grad is the field's central-difference gradient at p.
func (s *sampler) grad(p [3]float64) [3]float64 {
	e := s.s.eps
	var g [3]float64
	for c := range 3 {
		a, z := p, p
		a[c] += e
		z[c] -= e
		g[c] = (s.sdf(a) - s.sdf(z)) / (2 * e)
	}
	return g
}

// point maps the mesh-space point p into sculpt space.
func (b *normalBaker) point(p [3]float64) [3]float64 {
	m := &b.m
	return [3]float64{m[0]*p[0] + m[4]*p[1] + m[8]*p[2] + m[12], m[1]*p[0] + m[5]*p[1] + m[9]*p[2] + m[13], m[2]*p[0] + m[6]*p[1] + m[10]*p[2] + m[14]}
}

// normalToSculpt maps a mesh-space normal into sculpt space through the transpose of toWorld's linear part, the inverse-transpose of the map from mesh to sculpt.
func (b *normalBaker) normalToSculpt(n [3]float64) [3]float64 {
	w := &b.w
	return [3]float64{w[0]*n[0] + w[1]*n[1] + w[2]*n[2], w[4]*n[0] + w[5]*n[1] + w[6]*n[2], w[8]*n[0] + w[9]*n[1] + w[10]*n[2]}
}

// normalToMesh maps a sculpt-space normal into mesh space through the inverse-transpose of toWorld's linear part.
func (b *normalBaker) normalToMesh(n [3]float64) [3]float64 {
	m := &b.m
	return [3]float64{m[0]*n[0] + m[1]*n[1] + m[2]*n[2], m[4]*n[0] + m[5]*n[1] + m[6]*n[2], m[8]*n[0] + m[9]*n[1] + m[10]*n[2]}
}

// cage is how far each texel searches along its normal: 1.5 times the farthest any low vertex lies from the detailed surface it came from (the main solid's, or its separate shell's, by tags, nil without shells), so decimation and smoothing are measured rather than guessed, plus two voxels of the coarsest surface.
func (b *normalBaker) cageCtx(ctx context.Context, meshes []render3d.Mesh, tags [][]int32) (float64, error) {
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
			verts = append(verts, vert{b.point([3]float64{float64(p.X), float64(p.Y), float64(p.Z)}), tag})
		}
	}
	chunks := (len(verts) + 1023) / 1024
	far := make([]float64, chunks)
	if err := parallelCtx(ctx, chunks, func(c int) {
		var s sampler
		for _, v := range verts[c*1024 : min(c*1024+1024, len(verts))] {
			s.on(b, v.tag)
			far[c] = max(far[c], math.Abs(s.sdf(v.p)))
		}
	}); err != nil {
		return 0, err
	}
	r, voxel := 0.0, 0.0
	for _, v := range far {
		r = max(r, v)
	}
	for _, bs := range b.surf {
		voxel = max(voxel, bs.f.voxel)
	}
	return 1.5*r + 2*voxel, nil
}

func (b *normalBaker) cage(meshes []render3d.Mesh, tags [][]int32) float64 {
	c, _ := b.cageCtx(context.Background(), meshes, tags)
	return c
}

// bake bakes the size x size map over meshes' UVs, each texel on the field of its triangle's surface by tags (each mesh's vertex surface tags, nil without separate shells), so a texel of one shell never finds another shell's surface or the main solid's, however close they lie. Rows run in parallel, each writing only its own texels and its own miss count.
func (b *normalBaker) bakeCtx(ctx context.Context, size int, meshes []render3d.Mesh, tags [][]int32) (*image.NRGBA, SculptNormalMap, error) {
	owner, tris := rasterizeAtlas(size, meshes)
	cage, err := b.cageCtx(ctx, meshes, tags)
	if err != nil {
		return nil, SculptNormalMap{}, err
	}
	lin := make([]float32, size*size*3)
	misses := make([]int, size)
	if err := parallelCtx(ctx, size, func(y int) {
		var s sampler
		for x := range size {
			if (x&63) == 0 && ctx.Err() != nil {
				return
			}
			o := y*size + x
			bw, t, ok := atlasTexelBary(size, meshes, tris, owner[o], x, y)
			if !ok {
				continue
			}
			tag := int32(0)
			if tags != nil {
				tag = tags[t.mesh][t.idx[0]]
			}
			s.on(b, tag)
			m := &meshes[t.mesh]
			var pos, nrm, tan [3]float64
			var tw float64
			for k := range 3 {
				vi := t.idx[k]
				p, n, tg := m.Positions[vi], m.Normals[vi], m.Tangents[vi]
				pos = [3]float64{pos[0] + bw[k]*float64(p.X), pos[1] + bw[k]*float64(p.Y), pos[2] + bw[k]*float64(p.Z)}
				nrm = [3]float64{nrm[0] + bw[k]*float64(n.X), nrm[1] + bw[k]*float64(n.Y), nrm[2] + bw[k]*float64(n.Z)}
				tan = [3]float64{tan[0] + bw[k]*float64(tg.X), tan[1] + bw[k]*float64(tg.Y), tan[2] + bw[k]*float64(tg.Z)}
				tw += bw[k] * float64(tg.W)
			}
			hit, found := b.search(&s, b.point(pos), unit3(b.normalToSculpt(nrm)), cage)
			if !found {
				misses[y]++
			}
			nh := unit3(b.normalToMesh(unit3(s.grad(hit))))
			// The tangent frame NSGo Game's shader builds: t is the tangent made perpendicular to the interpolated normal, and b = cross(n, t) * sign(w).
			n := unit3(nrm)
			tt := unit3(sub3(tan, scale3(n, dot3(n, tan))))
			bt := cross3(n, tt)
			if tw < 0 {
				bt = scale3(bt, -1)
			}
			lin[3*o], lin[3*o+1], lin[3*o+2] = float32(dot3(nh, tt)), float32(dot3(nh, bt)), float32(dot3(nh, n))
		}
	}); err != nil {
		return nil, SculptNormalMap{}, err
	}
	cov := dilateAtlas(size, lin, owner)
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
		if own != atlasUncovered {
			covered++
		}
	}
	for _, n := range misses {
		missed += n
	}
	return img, SculptNormalMap{
		Size:     size,
		Coverage: math.Round(float64(covered)/float64(size*size)*1e4) / 1e4,
		Cage:     math.Round(cage*1e6) / 1e6,
		Misses:   missed,
		Covered:  covered,
	}, nil
}

// search looks for the detailed surface from p0 along dir: it samples at 0, +h, -h, +2h, -2h ... out to the cage, half a voxel apart, takes the first step whose sign differs from the step before it on the same side, and halves that bracket sculptNormalBisections times. Without a sign change it takes three Newton steps towards the closest surface point and reports false.
func (b *normalBaker) search(s *sampler, p0, dir [3]float64, cage float64) ([3]float64, bool) {
	at := func(t float64) [3]float64 { return [3]float64{p0[0] + t*dir[0], p0[1] + t*dir[1], p0[2] + t*dir[2]} }
	f0 := s.sdf(p0)
	if f0 == 0 {
		return p0, true
	}
	prev := [2]float64{f0, f0}
	step := s.s.step
	steps := int(math.Ceil(cage / step))
	for k := 1; k <= steps; k++ {
		for side, sign := range [2]float64{1, -1} {
			t := sign * min(float64(k)*step, cage)
			v := s.sdf(at(t))
			if (v < 0) != (prev[side] < 0) || v == 0 {
				lo, hi := sign*min(float64(k-1)*step, cage), t
				flo := prev[side]
				for range sculptNormalBisections {
					mid := (lo + hi) / 2
					if fm := s.sdf(at(mid)); (fm < 0) == (flo < 0) {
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
		g := s.grad(p)
		g2 := dot3(g, g)
		if g2 < 1e-24 {
			break
		}
		p = sub3(p, scale3(g, s.sdf(p)/g2))
	}
	return p, false
}

// normalLayerTexels measures, for every `layer: normal` detail layer, how many texels of a size x size map over the meshes' UVs (positioned in sculpt space by inv) span its finest octave on the triangles it moves: those whose centroid lies within the band of its owner's own surface, max(k, 2 voxels) of the primitive or of any member of the group, and inside its region and falloff. A repeat's copies add up under the repeated primitive's path, with the finest wavelength among them. A layer that moves no triangle is left out.
func (f *SculptField) normalLayerTexels(meshes []render3d.Mesh, inv math3d.Mat4, size int) []SculptNormalLayer {
	type acc struct {
		path          string
		finest        float64
		area, texArea float64
		owners        []int
		c             *compiledDetail
		layer         int
		band          float64
	}
	var accs []*acc
	byPath := map[string]*acc{}
	add := func(path string, c *compiledDetail, k int, owners []int, band float64) {
		l := &c.layers[k]
		fin := l.scale * c.s / math.Pow(2, float64(l.octaves-1))
		if a := byPath[path]; a != nil {
			// A repeat's later copy: its own owner and frame are measured as one more source of the same entry.
			a.finest = min(a.finest, fin)
			accs = append(accs, &acc{path: path, owners: owners, c: c, layer: k, band: band})
			return
		}
		a := &acc{path: path, finest: fin, owners: owners, c: c, layer: k, band: band}
		byPath[path] = a
		accs = append(accs, a)
	}
	for i := range f.prims {
		c := f.prims[i].detail
		if c == nil {
			continue
		}
		for k := range c.layers {
			if c.layers[k].normal {
				add(fmt.Sprintf("primitives[%d].detail[%d]", f.srcs[i], k), c, k, []int{i}, max(f.prims[i].k, 2*f.voxel))
			}
		}
	}
	for g := range f.groups {
		c := f.groups[g].detail
		if c == nil {
			continue
		}
		var owners []int
		for _, m := range f.groups[g].members {
			owners = append(owners, int(m))
		}
		for k := range c.layers {
			if c.layers[k].normal {
				add(fmt.Sprintf("groups[%d].detail[%d]", g, k), c, k, owners, max(f.groups[g].k, 2*f.voxel))
			}
		}
	}
	if len(accs) == 0 {
		return nil
	}
	fs := float64(size)
	for mi := range meshes {
		m := &meshes[mi]
		for t := 0; t+2 < len(m.Indices); t += 3 {
			var p [3][3]float64
			var uv [3]math3d.Vec2
			for c := range 3 {
				v := m.Indices[t+c]
				p[c] = v64(inv.TransformPoint(m.Positions[v]))
				uv[c] = m.UVs[v]
			}
			area := 0.5 * norm3(cross3(sub3(p[1], p[0]), sub3(p[2], p[0])))
			texArea := 0.5 * math.Abs(float64((uv[1].X-uv[0].X)*(uv[2].Y-uv[0].Y)-(uv[1].Y-uv[0].Y)*(uv[2].X-uv[0].X))) * fs * fs
			cen := scale3(vec3Add(vec3Add(p[0], p[1]), p[2]), 1.0/3)
			for _, a := range accs {
				near := false
				for _, i := range a.owners {
					if f.prims[i].op == "paint" {
						continue
					}
					if d, _ := f.primDistance(i, cen[0], cen[1], cen[2]); math.Abs(d) <= a.band {
						near = true
						break
					}
				}
				if !near {
					continue
				}
				l := &a.c.layers[a.layer]
				if l.region != nil {
					lp := a.c.local(cen[0], cen[1], cen[2])
					if evalPrim(l.region, lp[0], lp[1], lp[2]) >= l.falloff {
						continue
					}
				}
				dst := byPath[a.path]
				dst.area += area
				dst.texArea += texArea
			}
		}
	}
	var out []SculptNormalLayer
	for _, a := range accs {
		if byPath[a.path] != a || a.area <= 0 {
			continue
		}
		out = append(out, SculptNormalLayer{Path: a.path, Finest: math.Round(a.finest*1e6) / 1e6, Texels: math.Round(a.finest*math.Sqrt(a.texArea/a.area)*1e3) / 1e3})
	}
	return out
}
