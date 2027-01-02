package scenepagoda

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"sync"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenefeather"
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
	if err := SculptTangents(d); err != nil {
		return scenesculpt.SculptNormalMap{}, err
	}
	meshes := make([]render3d.Mesh, len(d.Parts))
	for i := range d.Parts {
		meshes[i] = d.Parts[i].Mesh
	}
	if f.HasShells() && sc.SculptShellTags == nil {
		return scenesculpt.SculptNormalMap{}, errors.New("sculpt normal map: a sculpt with separate shells must be painted by PaintSculpt first")
	}
	at, err := NewAtlasBake(ctx, f, meshes, sc.SculptShellTags, toWorld, inv, size)
	if err != nil {
		return scenesculpt.SculptNormalMap{}, err
	}
	nt := at.NewNormalTexels()
	samplers := Samplers()
	if err := scenesculpt.ParallelCtx(ctx, size, func(y int) {
		s := samplers.Get().(*Sampler)
		defer samplers.Put(s)
		for x := range size {
			if (x&63) == 0 && ctx.Err() != nil {
				return
			}
			if t, ok := at.Texel(s, x, y); ok {
				nt.Put(x, y, &t, at.ShadingAt(s, &t))
			}
		}
	}); err != nil {
		return scenesculpt.SculptNormalMap{}, err
	}
	return nt.Finish(d, f, inv), nil
}

// SculptTangents writes the tangents of every part of d, whose UVs and normals it checks first, in glTF's convention (GltfTangents).
func SculptTangents(d *scenemodel.Drawable) error {
	for i := range d.Parts {
		p := &d.Parts[i]
		n := len(p.Mesh.Positions)
		if len(p.Mesh.UVs) != n || len(p.Mesh.Normals) != n || n == 0 {
			return fmt.Errorf("sculpt normal map: part %d has %d UVs and %d normals for %d vertices", i, len(p.Mesh.UVs), len(p.Mesh.Normals), n)
		}
		if err := scenemesh.GltfTangents(&p.Mesh); err != nil {
			return fmt.Errorf("sculpt normal map: part %d tangents: %w", i, err)
		}
	}
	return nil
}

// normalBaker holds what every texel of a bake reads: the detailed field, one bakeSurface per surface it extracts (the main solid, then each separate shell, indexed by surface tag), and the matrices between mesh and sculpt space (m maps mesh to sculpt, w sculpt to mesh, both column-major).
type normalBaker struct {
	f    *sceneclothedit2.SculptField
	surf []*bakeSurface
	// smooth is f with its tubes divided finer, whose surfaces those of surf hold, or nil.
	smooth *sceneclothedit2.SculptField
	m, w   [16]float64
}

// bakeBrick is the side in voxels of the bricks a bake finds its keeps for. A bake reads the field many times around each texel, so it gains from smaller bricks, which keep fewer primitives, than the ones the mesh is extracted by; below 3 their number costs more memory than they save time.
const bakeBrick = 3.0

// bakeSurface is one surface's field and grid as a bake reads them: the brick keeps shared across rows, the brick side and reach, the gradient step and the search's step, all from the surface's own voxel, so a texel of a separate shell searches that shell's field alone, on its grid.
type bakeSurface struct {
	F *sceneclothedit2.SculptField `json:"-" yaml:"-" xml:"-"`
	// grid holds the keeps of the bricks of the surface's box in blocks, n of them along each axis, each made when its first brick is asked for, and keeps those of the bricks outside.
	grid  []atomic.Pointer[bakeBlock]
	n     [3]int64
	once  sync.Once
	keeps sync.Map
	side  float64
	reach float64
	Eps   float64 `json:"-" yaml:"-" xml:"-"`
	step  float64
	// own are the feathers the surface is made of, whose mesh is the surface itself, nil for any other.
	own *scenefeather.Vanes
	// smooth is the surface with its tubes divided finer (SculptField.SmoothTubes), nil when they need not be, and fine is set on it: it is read six times a texel, for which its tubes are faster to search than to list by brick.
	smooth *bakeSurface
	fine   bool
}

// bakeKeep is one brick's keep with the bound of how fast the field changes in the brick (SculptField.SlopeIn) once a search asks for it, as float64 bits, 0 before.
type bakeKeep struct {
	scenesculpt.SculptKeep
	slope atomic.Uint64
}

func NewNormalBaker(f *sceneclothedit2.SculptField, toWorld, inv math3d.Mat4) *normalBaker {
	b := &normalBaker{f: f}
	finest := f.FinestDetail()
	surface := func(sf *sceneclothedit2.SculptField) *bakeSurface {
		return &bakeSurface{F: sf, side: bakeBrick * sf.InternalVoxel, reach: (bakeBrick/2*math.Sqrt(3) + 0.01) * sf.InternalVoxel, step: sf.InternalVoxel / 2, Eps: min(sf.InternalVoxel, finest) / 8}
	}
	smooth := f.SmoothTubes()
	b.smooth = smooth
	for tag := range 1 + len(f.Shells) {
		bs := surface(f.SurfaceField(int32(tag)))
		if smooth != nil {
			bs.smooth = surface(smooth.SurfaceField(int32(tag)))
			bs.smooth.fine = true
		}
		bs.own = f.Vanes(int32(tag))
		b.surf = append(b.surf, bs)
	}
	for i := range 16 {
		b.m[i], b.w[i] = float64(inv[i]), float64(toWorld[i])
	}
	return b
}

// Sampler evaluates one surface's field with the keep of the brick of bakeBrick voxels holding each point, which gives the whole field's value exactly there. It remembers the last brick it used, and a block of recent ones around it, since the samples around a texel cross back and forth between a few bricks.
type Sampler struct {
	S      *bakeSurface `json:"-" yaml:"-" xml:"-"`
	key    [3]int64
	keep   *bakeKeep
	recent [samplerRecent]struct {
		s    *bakeSurface
		key  [3]int64
		keep *bakeKeep
	}
	// fine samples the surface's smooth field, once Shading needs it.
	fine *Sampler
}

// samplerRecent is how many bricks a Sampler remembers, a block 8 x 8 x 4 of them.
const samplerRecent = 256

// Samplers is a pool of Samplers for the rows of a bake, so a row starts with the bricks the one before it found.
func Samplers() *sync.Pool { return &sync.Pool{New: func() any { return &Sampler{} }} }

// On points the sampler at the surface tagged tag.
func (s *Sampler) On(b *normalBaker, tag int32) {
	if bs := b.surf[tag]; bs != s.S {
		s.S, s.keep = bs, nil
	}
}

func (s *Sampler) Sdf(p [3]float64) float64 {
	if key := s.S.brick(p); s.keep == nil || key != s.key {
		s.key, s.keep = key, s.keepAt(key)
	}
	return s.S.F.SdfOf(&s.keep.SculptKeep, p[0], p[1], p[2])
}

// keepAt is the keep of brick key of the sampler's surface.
func (s *Sampler) keepAt(key [3]int64) *bakeKeep {
	r := &s.recent[key[0]&7|key[1]&7<<3|key[2]&3<<6]
	if r.s != s.S || r.key != key {
		r.s, r.key, r.keep = s.S, key, s.S.keepAt(key)
	}
	return r.keep
}

// brick is the key of the brick holding p, and centre a brick's middle.
func (bs *bakeSurface) brick(p [3]float64) [3]int64 {
	return [3]int64{int64(math.Floor((p[0] - bs.F.MinB[0]) / bs.side)), int64(math.Floor((p[1] - bs.F.MinB[1]) / bs.side)), int64(math.Floor((p[2] - bs.F.MinB[2]) / bs.side))}
}

func (bs *bakeSurface) centre(key [3]int64) (c [3]float64) {
	for a := range 3 {
		c[a] = bs.F.MinB[a] + (float64(key[a])+0.5)*bs.side
	}
	return c
}

// keepAt is the keep of brick key, computed by the first caller that needs it and shared; it depends only on the brick, so which row computes it does not change the bake.
func (bs *bakeSurface) keepAt(key [3]int64) *bakeKeep {
	slot := bs.slot(key)
	if slot != nil {
		if k := slot.Load(); k != nil {
			return k
		}
	} else if k, ok := bs.keeps.Load(key); ok {
		return k.(*bakeKeep)
	}
	c := bs.centre(key)
	k := &bakeKeep{SculptKeep: scenesculpt.KeepOf(func(k *scenesculpt.SculptKeep) {
		k.Whole = bs.fine
		bs.F.Bound(c[0], c[1], c[2], bs.reach, k)
		bs.F.Nearer(c[0], c[1], c[2], bs.reach, k)
	})}
	if slot != nil {
		if !slot.CompareAndSwap(nil, k) {
			return slot.Load()
		}
		return k
	}
	actual, _ := bs.keeps.LoadOrStore(key, k)
	return actual.(*bakeKeep)
}

// bakeBlock holds the keeps of 8 x 8 x 8 bricks.
type bakeBlock [512]atomic.Pointer[bakeKeep]

// slot is where the keep of brick key lies in the grid, nil for one outside the surface's box.
func (bs *bakeSurface) slot(key [3]int64) *atomic.Pointer[bakeKeep] {
	bs.once.Do(func() {
		for a, cells := range [3]int{bs.F.Nx, bs.F.Ny, bs.F.Nz} {
			bs.n[a] = int64(float64(cells)/bakeBrick)/8 + 1
		}
		bs.grid = make([]atomic.Pointer[bakeBlock], bs.n[0]*bs.n[1]*bs.n[2])
	})
	x, y, z := key[0]>>3, key[1]>>3, key[2]>>3
	if x < 0 || y < 0 || z < 0 || x >= bs.n[0] || y >= bs.n[1] || z >= bs.n[2] {
		return nil
	}
	at := &bs.grid[(z*bs.n[1]+y)*bs.n[0]+x]
	block := at.Load()
	if block == nil {
		if block = new(bakeBlock); !at.CompareAndSwap(nil, block) {
			block = at.Load()
		}
	}
	return &block[key[2]&7<<6|key[1]&7<<3|key[0]&7]
}

// slope bounds how fast the field changes per metre along the segment from p to q, the steepest bound of the bricks it can cross, or is +Inf when one has none or the ends lie more than one brick apart along an axis.
func (s *Sampler) slope(p, q [3]float64) float64 {
	bs := s.S
	kp, kq := bs.brick(p), bs.brick(q)
	l := 0.0
	for c := range 8 {
		key := kp
		skip := false
		for a := range 3 {
			switch d := kq[a] - kp[a]; {
			case d < -1 || d > 1:
				return math.Inf(1)
			case c>>a&1 == 0:
			case d == 0:
				skip = true
			default:
				key[a] = kq[a]
			}
		}
		if skip {
			continue
		}
		k := s.keepAt(key)
		v := math.Float64frombits(k.slope.Load())
		if v == 0 {
			m := bs.centre(key)
			v = max(bs.F.SlopeIn(&k.SculptKeep, m[0], m[1], m[2], bs.reach), 1e-9)
			k.slope.Store(math.Float64bits(v))
		}
		l = max(l, v)
	}
	return l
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

// Shading is Grad on the surface with its tubes divided finer, for the normal a map stores at a point of the surface: the straight pieces of a tube would show in it as ribs.
func (s *Sampler) Shading(p [3]float64) [3]float64 {
	if s.S.smooth == nil {
		return s.Grad(p)
	}
	if s.fine == nil {
		s.fine = &Sampler{}
	}
	if s.fine.S != s.S.smooth {
		s.fine.S, s.fine.keep = s.S.smooth, nil
	}
	return s.fine.Grad(p)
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

// Field is the detailed field the bake reads.
func (b *normalBaker) Field() *sceneclothedit2.SculptField { return b.f }

func (b *normalBaker) cage(meshes []render3d.Mesh, tags [][]int32) float64 {
	c, _ := b.CageCtx(context.Background(), meshes, tags)
	return c
}

// AtlasBake is one size x size atlas over a sculpt's meshes with everything the maps baked onto it share: the detailed field's baker, the triangle each texel belongs to (RasterizeAtlas) and how far each texel searches for the detailed surface.
type AtlasBake struct {
	*normalBaker
	Size   int
	Meshes []render3d.Mesh
	Owner  []int32
	Cage   float64
	tris   []scenesculpt.AtlasTri
	tags   [][]int32
	// texel is TexelSize once texelOnce has measured it.
	texel     float64
	texelOnce sync.Once
}

// CoarseMaps is how many texels apart along each side a bake reads the surface; the texels between take the colour of their neighbours, as the gaps between charts do. It is 1 for everything that is made; tests that build many sculpts without looking at their maps, which take most of the time, raise it to at most ColorTextureDilation.
var CoarseMaps = 1

// NewAtlasBake prepares a bake of f, positioned on meshes by toWorld and its inverse inv, onto a size x size atlas over their UVs; tags is each mesh's vertex surface tags, nil without separate shells.
func NewAtlasBake(ctx context.Context, f *sceneclothedit2.SculptField, meshes []render3d.Mesh, tags [][]int32, toWorld, inv math3d.Mat4, size int) (*AtlasBake, error) {
	at := &AtlasBake{normalBaker: NewNormalBaker(f.ForMap(meshes, inv, size), toWorld, inv), Size: size, Meshes: meshes, tags: tags}
	at.Owner, at.tris = scenesculpt.RasterizeAtlas(size, meshes)
	if f.HasGradients() {
		scenesculpt.CoverTouched(size, meshes, at.Owner, at.tris)
	}
	if CoarseMaps > 1 {
		for o := range at.Owner {
			if o%size%CoarseMaps != 0 || o/size%CoarseMaps != 0 {
				at.Owner[o] = scenesculpt.AtlasUncovered
			}
		}
	}
	var err error
	at.Cage, err = at.CageCtx(ctx, meshes, tags)
	return at, err
}

// Resized is a bake of the same meshes onto an atlas of another size that finds the surface as at does.
func (at *AtlasBake) Resized(size int) *AtlasBake {
	to := &AtlasBake{normalBaker: at.normalBaker, Size: size, Meshes: at.Meshes, Cage: at.Cage, tags: at.tags}
	to.Owner, to.tris = scenesculpt.RasterizeAtlas(size, at.Meshes)
	if at.f.HasGradients() {
		scenesculpt.CoverTouched(size, at.Meshes, to.Owner, to.tris)
	}
	return to
}

// BakeTexel is one covered texel of an AtlasBake: its triangle and the barycentric coordinates there, the surface it lies on (0 for the main solid, else a shell's tag), its point on the low mesh in sculpt space, the mesh normal interpolated there, and Hit, the detailed surface's point Search finds for it, with Found false when it found no sign change.
type BakeTexel struct {
	Tri           scenesculpt.AtlasTri
	Bary          [3]float64
	Tag           int32
	Point, Normal [3]float64
	Hit           [3]float64
	Found         bool
}

// Texel places texel (x, y) on the detailed surface, searching the field of its triangle's surface alone, so a texel of one shell never finds another shell's surface or the main solid's, however close they lie. It leaves s on that surface, and reports false for a texel no triangle covers.
func (at *AtlasBake) Texel(s *Sampler, x, y int) (BakeTexel, bool) {
	t, ok := at.Place(x, y)
	if !ok {
		return t, false
	}
	at.Settle(s, &t)
	return t, true
}

// Settle finds the detailed surface from t, which Place placed, and leaves s on t's surface.
func (at *AtlasBake) Settle(s *Sampler, t *BakeTexel) {
	s.On(at.normalBaker, t.Tag)
	if s.S.own != nil {
		t.Hit, t.Found = t.Point, true
		return
	}
	t.Hit, t.Found = at.Search(s, t.Point, BakeUnit(at.NormalToSculpt(t.Normal)), at.Cage)
}

// ShadingAt is the unit normal the maps store at the texel t, which s is on: the detailed surface's, or for feathers, which stand closer than a field tells them apart, their own.
func (at *AtlasBake) ShadingAt(s *Sampler, t *BakeTexel) [3]float64 {
	if v := s.S.own; v != nil {
		return v.Normal(t.Point, BakeUnit(at.NormalToSculpt(t.Normal)), at.TexelSize())
	}
	return BakeUnit(s.Shading(t.Hit))
}

// Own are the feathers the surface s is on is made of, nil when it is no feathers.
func (s *Sampler) Own() *scenefeather.Vanes { return s.S.own }

// On points s at the surface of tag, for a caller that measures there itself.
func (at *AtlasBake) On(s *Sampler, tag int32) { s.On(at.normalBaker, tag) }

// Place is texel (x, y) on the mesh, without its Hit, or false for a texel no triangle covers.
func (at *AtlasBake) Place(x, y int) (BakeTexel, bool) {
	bw, tri, ok := scenesculpt.AtlasPointBary(at.Size, at.Meshes, at.tris, at.Owner[y*at.Size+x], x, y, 0, 0)
	if !ok {
		return BakeTexel{}, false
	}
	t := BakeTexel{Tri: tri, Bary: bw}
	if at.tags != nil {
		t.Tag = at.tags[tri.Mesh][tri.Idx[0]]
	}
	m := &at.Meshes[tri.Mesh]
	var pos, nrm [3]float64
	for k, vi := range tri.Idx {
		p, n := m.Positions[vi], m.Normals[vi]
		pos = [3]float64{pos[0] + bw[k]*float64(p.X), pos[1] + bw[k]*float64(p.Y), pos[2] + bw[k]*float64(p.Z)}
		nrm = [3]float64{nrm[0] + bw[k]*float64(n.X), nrm[1] + bw[k]*float64(n.Y), nrm[2] + bw[k]*float64(n.Z)}
	}
	t.Point, t.Normal = at.Point(pos), nrm
	return t, true
}

// BakeUnit is Unit3 with the rounding of the length spelled out. On arm64 the compiler fuses one of a sum's first two products into the addition, and picks which by the code around it, so Unit3 can differ in the last bit from one caller to another. Where the field steps by a hair at a joint, that bit can move the point a search settles on, and a texel with it, so everything a bake scales to length 1 goes through here.
func BakeUnit(v [3]float64) [3]float64 {
	l := math.Sqrt(v[0]*v[0] + float64(v[1]*v[1]) + v[2]*v[2])
	if l == 0 {
		return v
	}
	return scenesculpt.Scale3(v, 1/l)
}

// NormalTexels is a tangent-space normal map being baked onto an atlas: the bake's rows run in parallel and Put each covered texel once, writing only its own texels and its own row's miss count, and Finish then makes the map.
type NormalTexels struct {
	at     *AtlasBake
	lin    []float32
	misses []int
	// sampled is the size of the map whose texels sampled the surface, which decides what detail it holds.
	sampled int
}

// NewNormalTexels starts a normal map on the atlas, whose meshes' tangents SculptTangents wrote.
func (at *AtlasBake) NewNormalTexels() *NormalTexels {
	return &NormalTexels{at: at, lin: make([]float32, at.Size*at.Size*3), misses: make([]int, at.Size), sampled: at.Size}
}

// Finer starts a larger normal map on at, the same atlas with more texels, some of which are to be Put where they lie and the others Set from those of nt around them.
func (nt *NormalTexels) Finer(at *AtlasBake) *NormalTexels {
	out := at.NewNormalTexels()
	out.sampled = nt.sampled
	return out
}

// At is texel (x, y) in its tangent frame.
func (nt *NormalTexels) At(x, y int) [3]float64 {
	o := 3 * (y*nt.at.Size + x)
	return [3]float64{float64(nt.lin[o]), float64(nt.lin[o+1]), float64(nt.lin[o+2])}
}

// Set writes n, of any length and in the tangent frame, as texel (x, y).
func (nt *NormalTexels) Set(x, y int, n [3]float64) {
	n = BakeUnit(n)
	o := 3 * (y*nt.at.Size + x)
	nt.lin[o], nt.lin[o+1], nt.lin[o+2] = float32(n[0]), float32(n[1]), float32(n[2])
}

// Put writes texel (x, y), whose place on the detailed surface is t and the field's unit gradient there grad, as grad in the texel's tangent frame.
func (nt *NormalTexels) Put(x, y int, t *BakeTexel, grad [3]float64) {
	if !t.Found {
		nt.misses[y]++
	}
	m := &nt.at.Meshes[t.Tri.Mesh]
	var tan [3]float64
	var tw float64
	for k, w := range t.Bary {
		tg := m.Tangents[t.Tri.Idx[k]]
		tan = [3]float64{tan[0] + w*float64(tg.X), tan[1] + w*float64(tg.Y), tan[2] + w*float64(tg.Z)}
		tw += w * float64(tg.W)
	}
	nh := BakeUnit(nt.at.normalToMesh(grad))
	// The tangent frame NSGo Game's shader builds: t is the tangent made perpendicular to the interpolated normal, and b = cross(n, t) * sign(w).
	n := BakeUnit(t.Normal)
	tt := BakeUnit(scenecore3.Sub3(tan, scenesculpt.Scale3(n, scenecore3.Dot3(n, tan))))
	bt := scenecore3.Cross3(n, tt)
	if tw < 0 {
		bt = scenesculpt.Scale3(bt, -1)
	}
	o := 3 * (y*nt.at.Size + x)
	nt.lin[o], nt.lin[o+1], nt.lin[o+2] = float32(scenecore3.Dot3(nh, tt)), float32(scenecore3.Dot3(nh, bt)), float32(scenecore3.Dot3(nh, n))
}

// Finish encodes the map, gives it to every part of d and reports it; f is the sculpt's own field and inv the map from the meshes into its space, for the layers the map may be too coarse for.
func (nt *NormalTexels) Finish(d *scenemodel.Drawable, f *sceneclothedit2.SculptField, inv math3d.Mat4) scenesculpt.SculptNormalMap {
	size, lin, owner := nt.at.Size, nt.lin, nt.at.Owner
	cov := scenesculpt.DilateAtlas(size, lin, owner)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	enc := func(v float32) uint8 { return uint8(math.Round(max(0, min(1, float64(v)*0.5+0.5)) * 255)) }
	scenesculpt.ParallelChunks(len(cov), func(lo, hi int) {
		for o := lo; o < hi; o++ {
			p := img.Pix[4*o : 4*o+4 : 4*o+4]
			if cov[o] {
				p[0], p[1], p[2] = enc(lin[3*o]), enc(lin[3*o+1]), enc(lin[3*o+2])
			} else {
				// The flat normal, so a texel no chart reaches never tilts the surface.
				p[0], p[1], p[2] = 128, 128, 255
			}
			p[3] = 255
		}
	})
	covered, missed := 0, 0
	for _, own := range owner {
		if own != scenesculpt.AtlasUncovered {
			covered++
		}
	}
	for _, n := range nt.misses {
		missed += n
	}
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
	return scenesculpt.SculptNormalMap{
		Size:     size,
		Coverage: math.Round(float64(covered)/float64(size*size)*1e4) / 1e4,
		Cage:     math.Round(nt.at.Cage*1e6) / 1e6,
		Misses:   missed,
		Covered:  covered,
		Layers:   f.NormalLayerTexels(nt.at.Meshes, inv, nt.sampled),
	}
}

// Search looks for the detailed surface from p0 along dir: it samples at 0, +h, -h, +2h, -2h ... out to the cage, half a voxel apart, takes the first step whose sign differs from the step before it on the same side, and halves that bracket SculptNormalBisections times. Without a sign change it takes three Newton steps towards the closest surface point and reports false.
//
// Only the signs decide where that ends, and a sample of value v fixes the sign everywhere within |v| over the field's slope of it, so the steps and halvings that nearby samples already decide are not sampled; the point returned is the one sampling them all gives, bit for bit.
func (b *normalBaker) Search(s *Sampler, p0, dir [3]float64, cage float64) ([3]float64, bool) {
	at := func(t float64) [3]float64 { return [3]float64{p0[0] + t*dir[0], p0[1] + t*dir[1], p0[2] + t*dir[2]} }
	f0 := s.Sdf(p0)
	if f0 == 0 {
		return p0, true
	}
	slack := searchSlack * (1 + math.Abs(p0[0]) + math.Abs(p0[1]) + math.Abs(p0[2]) + cage)
	// last is the last sample on either side, and steep the steepest the field gets from there on.
	last := [2]searchSample{{v: f0}, {v: f0}}
	steep := [2]float64{}
	step := s.S.step
	steps := int(math.Ceil(cage / step))
	for k := 1; k <= steps; k++ {
		for side, sign := range [2]float64{1, -1} {
			t := sign * min(float64(k)*step, cage)
			l := &last[side]
			if l.covers(t, slack, 1) {
				// Few searches start this far from the surface, so only they look up the slope.
				steep[side] = max(steep[side], s.slope(at(sign*min(float64(k-1)*step, cage)), at(t)))
				if l.covers(t, slack, steep[side]) {
					continue
				}
			}
			v := s.Sdf(at(t))
			if (v < 0) != (l.v < 0) || v == 0 {
				lo := sign * min(float64(k-1)*step, cage)
				return at(b.bisect(s, at, *l, searchSample{t, v}, lo, t, slack)), true
			}
			*l, steep[side] = searchSample{t, v}, 0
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

// searchSlack is what a search leaves out of a sample's reach, per metre of the sculpt's extent, for the rounding of the field's evaluation, which is thousands of times smaller.
const searchSlack = 1e-11

// searchSample is the field's value v at t along a search.
type searchSample struct{ t, v float64 }

// covers reports whether the sample fixes the field's sign at t, the field changing by at most slope per metre between them.
func (e searchSample) covers(t, slack, slope float64) bool {
	return math.Abs(e.v)*(1-1e-6)-slack > slope*math.Abs(t-e.t)
}

// bisect halves the bracket from lo to hi SculptNormalBisections times, keeping lo where the field has the sign of the sample from, and returns its middle. from lies at or before lo, with the same sign up to lo, and to at hi.
//
// A halving point no sample covers yet is not sampled itself: a sample between it and the surface, as close to the surface as still covers it, also covers most of the halvings to come on that side. Where the surface lies is estimated from the nearest sample on either side.
func (b *normalBaker) bisect(s *Sampler, at func(t float64) [3]float64, from, to searchSample, lo, hi, slack float64) float64 {
	slope := s.slope(at(lo), at(hi))
	neg := from.v < 0
	sample := func(t float64) searchSample { return searchSample{t, s.Sdf(at(t))} }
	if math.IsInf(slope, 1) || (to.v < 0) == neg {
		for range scenesculpt.SculptNormalBisections {
			if mid := (lo + hi) / 2; (sample(mid).v < 0) == neg {
				lo = mid
			} else {
				hi = mid
			}
		}
		return (lo + hi) / 2
	}
	var buf [2 * scenesculpt.SculptNormalBisections]searchSample
	known := append(buf[:0], to)
	if from.t == lo {
		known = append(known, from)
	}
	// a and z are the samples nearest the surface on lo's side and on hi's.
	a, z := from, to
	add := func(e searchSample) {
		known = append(known, e)
		if side := &z; (e.v < 0) == neg {
			side = &a
			if math.Abs(e.t-hi) < math.Abs(side.t-hi) {
				*side = e
			}
		} else if math.Abs(e.t-lo) < math.Abs(side.t-lo) {
			*side = e
		}
	}
	for range scenesculpt.SculptNormalBisections {
		mid := (lo + hi) / 2
		sign := func() (isNeg, ok bool) {
			for i := len(known) - 1; i >= 0; i-- {
				if known[i].covers(mid, slack, slope) {
					return known[i].v < 0, true
				}
			}
			return false, false
		}
		isNeg, ok := sign()
		if !ok {
			// root is where the straight line between the nearest samples crosses 0, and c how much of the bound the field uses along it.
			rise := (z.v - a.v) / (z.t - a.t)
			root := a.t - a.v/rise
			c := min(math.Abs(rise)/slope, 1)
			if t := root + (mid-root)/(1+0.96*c); math.Abs(t-mid) > 4*slack && (t-lo)*(t-hi) < 0 {
				add(sample(t))
				isNeg, ok = sign()
			}
			if !ok {
				e := sample(mid)
				add(e)
				isNeg = e.v < 0
			}
		}
		if isNeg == neg {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}
