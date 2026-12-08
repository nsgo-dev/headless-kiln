package scene

import (
	"errors"
	"fmt"
	"image"
	"math"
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
}

// sculptNormalBisections is how many times a texel's bracket around the surface is halved: 24 halvings of half a voxel place the hit far below any texel's size.
const sculptNormalBisections = 24

// BakeSculptNormals bakes the detail the extracted mesh does not hold into one size x size tangent-space normal map over the UVs of sc's parts, a sculpt wrapped by WrapSculptAsScene whose mesh was unwrapped before PaintSculpt split it, with toWorld the transform the mesh modifiers applied from sculpt space (MeshProcessReport.Transform). The high-resolution source is the field itself with every detail layer, `layer: normal` included, rather than a dense mesh: each covered texel's point on the low mesh is mapped into sculpt space and searched along the interpolated mesh normal, out to the cage on either side, for the detailed surface, whose gradient there, expressed in the texel's tangent frame, is the texel's normal.
//
// The tangents are written on every part first, in glTF's convention (gltfTangents), so the exported TANGENT, the renderer and the bake use one frame. Each part's material then samples the map with a NormalScale of 1. A texel whose search finds no sign change takes the normal at the closest surface point three Newton steps from it, and counts as a miss.
func BakeSculptNormals(sc *Scene, f *SculptField, toWorld math3d.Mat4, size int) (SculptNormalMap, error) {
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
	full := *f
	full.normalLayers = true
	b := newNormalBaker(&full, toWorld, inv)
	img, rep := b.bake(size, meshes)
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

// normalBaker holds what every texel of a bake reads: the detailed field, the matrices between mesh and sculpt space (m maps mesh to sculpt, w sculpt to mesh, both column-major), the brick keeps shared across rows, the gradient step and the search's step.
type normalBaker struct {
	f     *SculptField
	m, w  [16]float64
	keeps sync.Map
	side  float64
	reach float64
	eps   float64
	step  float64
}

func newNormalBaker(f *SculptField, toWorld, inv math3d.Mat4) *normalBaker {
	b := &normalBaker{f: f, side: sculptBrick * f.voxel, reach: (sculptBrickReach*math.Sqrt(3) + 0.01) * f.voxel, step: f.voxel / 2}
	for i := range 16 {
		b.m[i], b.w[i] = float64(inv[i]), float64(toWorld[i])
	}
	b.eps = min(f.voxel, f.finestDetail()) / 8
	return b
}

// sampler evaluates the field with the keep of the 8-voxel brick holding each point, which gives the whole field's value exactly there, remembering the last brick it used.
type sampler struct {
	b    *normalBaker
	key  [3]int64
	keep *sculptKeep
}

func (s *sampler) sdf(p [3]float64) float64 {
	b := s.b
	key := [3]int64{int64(math.Floor((p[0] - b.f.minB[0]) / b.side)), int64(math.Floor((p[1] - b.f.minB[1]) / b.side)), int64(math.Floor((p[2] - b.f.minB[2]) / b.side))}
	if s.keep == nil || key != s.key {
		s.key, s.keep = key, b.keepAt(key)
	}
	return b.f.sdfOf(s.keep, p[0], p[1], p[2])
}

// keepAt is the keep of brick key, computed by the first caller that needs it and shared; it depends only on the brick, so which row computes it does not change the bake.
func (b *normalBaker) keepAt(key [3]int64) *sculptKeep {
	if k, ok := b.keeps.Load(key); ok {
		return k.(*sculptKeep)
	}
	var c [3]float64
	for a := range 3 {
		c[a] = b.f.minB[a] + (float64(key[a])+0.5)*b.side
	}
	k := &sculptKeep{}
	b.f.bound(c[0], c[1], c[2], b.reach, k)
	actual, _ := b.keeps.LoadOrStore(key, k)
	return actual.(*sculptKeep)
}

// grad is the field's central-difference gradient at p.
func (s *sampler) grad(p [3]float64) [3]float64 {
	e := s.b.eps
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

// cage is how far each texel searches along its normal: 1.5 times the farthest any low vertex lies from the detailed surface, so decimation and smoothing are measured rather than guessed, plus two voxels.
func (b *normalBaker) cage(meshes []render3d.Mesh) float64 {
	var verts [][3]float64
	for _, m := range meshes {
		for _, p := range m.Positions {
			verts = append(verts, b.point([3]float64{float64(p.X), float64(p.Y), float64(p.Z)}))
		}
	}
	chunks := (len(verts) + 1023) / 1024
	far := make([]float64, chunks)
	parallel(chunks, func(c int) {
		s := sampler{b: b}
		for _, v := range verts[c*1024 : min(c*1024+1024, len(verts))] {
			far[c] = max(far[c], math.Abs(s.sdf(v)))
		}
	})
	r := 0.0
	for _, v := range far {
		r = max(r, v)
	}
	return 1.5*r + 2*b.f.voxel
}

// bake bakes the size x size map over meshes' UVs. Rows run in parallel, each writing only its own texels and its own miss count.
func (b *normalBaker) bake(size int, meshes []render3d.Mesh) (*image.NRGBA, SculptNormalMap) {
	owner, tris := rasterizeAtlas(size, meshes)
	cage := b.cage(meshes)
	lin := make([]float32, size*size*3)
	misses := make([]int, size)
	parallel(size, func(y int) {
		s := sampler{b: b}
		for x := range size {
			o := y*size + x
			bw, t, ok := atlasTexelBary(size, meshes, tris, owner[o], x, y)
			if !ok {
				continue
			}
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
	})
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
	}
}

// search looks for the detailed surface from p0 along dir: it samples at 0, +h, -h, +2h, -2h ... out to the cage, half a voxel apart, takes the first step whose sign differs from the step before it on the same side, and halves that bracket sculptNormalBisections times. Without a sign change it takes three Newton steps towards the closest surface point and reports false.
func (b *normalBaker) search(s *sampler, p0, dir [3]float64, cage float64) ([3]float64, bool) {
	at := func(t float64) [3]float64 { return [3]float64{p0[0] + t*dir[0], p0[1] + t*dir[1], p0[2] + t*dir[2]} }
	f0 := s.sdf(p0)
	if f0 == 0 {
		return p0, true
	}
	prev := [2]float64{f0, f0}
	steps := int(math.Ceil(cage / b.step))
	for k := 1; k <= steps; k++ {
		for side, sign := range [2]float64{1, -1} {
			t := sign * min(float64(k)*b.step, cage)
			v := s.sdf(at(t))
			if (v < 0) != (prev[side] < 0) || v == 0 {
				lo, hi := sign*min(float64(k-1)*b.step, cage), t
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
