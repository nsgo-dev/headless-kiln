package scene

import (
	"context"
	"image"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// projectMapSource is one part's texture maps other than its base colour, with the mesh they were sampled through before an unwrap replaced its UVs: a projection repaints the base colour, but a sculpt's baked normal and ORM maps or a procedural material's are the surface detail the new atlas must keep.
type projectMapSource struct {
	tris                       int
	idx                        []uint32
	uvs                        []math3d.Vec2
	nrm                        []math3d.Vec3
	tan                        []math3d.Vec4
	uvT                        render3d.UVTransform
	normal, mr, rough, occ, em *bakeTex
}

// projectMaps is what captureProjectMaps kept of the parts' texture maps, by part.
type projectMaps struct {
	src                 map[*scenemodel.Part]*projectMapSource
	normal, mr, occ, em bool
}

// captureProjectMaps keeps, before an unwrap, every part's normal, metallic-roughness, roughness, occlusion and emissive maps with the UVs and tangent frames they are sampled through, so transferProjectMaps can resample them into the new atlas. A triplanar material samples no UVs and a transmission map is rare enough to drop; both are reported as dropped.
func captureProjectMaps(parts []projectPart) (*projectMaps, []diag.Diagnostic) {
	pm := &projectMaps{src: map[*scenemodel.Part]*projectMapSource{}}
	var ds []diag.Diagnostic
	warned := map[string]bool{}
	drop := func(obj, msg string) {
		if !warned[obj] {
			warned[obj] = true
			ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeBakeInputIgnored, Stage: diag.StageBake, Object: obj, Message: msg,
				Fix: "paint over the model's own UVs with -uv keep when they do not overlap"})
		}
	}
	for _, pp := range parts {
		m := pp.p.Material
		if m.Triplanar {
			if m.NormalTexture != nil || m.MetallicRoughnessTexture != nil || m.RoughnessTexture != nil || m.OcclusionTexture != nil || m.EmissiveTexture != nil {
				drop(pp.d.Object, "the material's triplanar texture maps follow no UVs the new atlas can carry, so they are dropped")
			}
			continue
		}
		if m.TransmissionTexture != nil {
			drop(pp.d.Object, "the material's transmission map is not carried into the new atlas, so it is dropped")
		}
		mesh := &pp.p.Mesh
		n := len(mesh.Positions)
		if len(mesh.UVs) != n || (m.NormalTexture == nil && m.MetallicRoughnessTexture == nil && m.RoughnessTexture == nil && m.OcclusionTexture == nil && m.EmissiveTexture == nil) {
			continue
		}
		s := &projectMapSource{tris: projectTriCount(mesh), idx: mesh.Indices, uvs: mesh.UVs, nrm: mesh.Normals, tan: mesh.Tangents, uvT: m.UVTransform.Normalized()}
		var err error
		load := func(t *scenemodel.Texture) *bakeTex {
			if err != nil || t == nil {
				return nil
			}
			var bt *bakeTex
			bt, err = newBakeTex(t)
			return bt
		}
		s.normal, s.mr, s.rough, s.occ, s.em = load(m.NormalTexture), load(m.MetallicRoughnessTexture), load(m.RoughnessTexture), load(m.OcclusionTexture), load(m.EmissiveTexture)
		if err != nil {
			drop(pp.d.Object, "a texture map of the material cannot be decoded, so its maps are dropped")
			continue
		}
		if s.normal != nil && len(s.tan) != n {
			c := render3d.Mesh{Positions: mesh.Positions, Normals: mesh.Normals, UVs: mesh.UVs, Indices: mesh.Indices}
			if gltfTangents(&c) != nil {
				s.normal = nil
			} else {
				s.tan = c.Tangents
			}
		}
		pm.src[pp.p] = s
		pm.normal = pm.normal || s.normal != nil
		pm.mr = pm.mr || s.mr != nil || s.rough != nil
		pm.occ = pm.occ || s.occ != nil
		pm.em = pm.em || s.em != nil
	}
	return pm, ds
}

// transferProjectMaps resamples the maps pm captured into size x size atlases over the parts' new UVs, which keep each triangle and its corners in order through the unwrap: each texel reads the old maps at its triangle's old UVs, a normal map re-expressed from the old tangent frame into the new one, and the texels of parts without a map take the value that leaves their material as it was (a flat normal, white occlusion, metalness, roughness and emission, which the material's factors scale). The occlusion, roughness and metalness share one ORM atlas, as glTF packs them. The parts' materials then sample the new atlases.
func transferProjectMaps(ctx context.Context, pm *projectMaps, parts []projectPart, uvMeshes []render3d.Mesh, owner []int32, tris []atlasTri, size int, name string) ([]diag.Diagnostic, error) {
	if pm == nil || !(pm.normal || pm.mr || pm.occ || pm.em) {
		return nil, nil
	}
	var ds []diag.Diagnostic
	// Each part's new triangle by its corners, and its old triangle's corners.
	type triKey [3]int
	keys := make([]map[triKey]int, len(parts))
	srcs := make([]*projectMapSource, len(parts))
	for i, pp := range parts {
		s := pm.src[pp.p]
		if s == nil {
			continue
		}
		m := &pp.p.Mesh
		if projectTriCount(m) != s.tris {
			ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeBakeInputIgnored, Stage: diag.StageBake, Object: pp.d.Object,
				Message: "the unwrap changed the part's triangles, so its texture maps cannot be carried into the new atlas and are dropped",
				Fix:     "paint over the model's own UVs with -uv keep when they do not overlap"})
			continue
		}
		k := make(map[triKey]int, s.tris)
		for t := range s.tris {
			k[triKey(cornerIdx(m.Indices, t))] = t
		}
		keys[i], srcs[i] = k, s
		if pm.normal && len(m.UVs) == len(m.Positions) {
			if err := gltfTangents(m); err != nil {
				return ds, err
			}
		}
	}
	if pm.normal {
		// Every part samples the shared normal atlas, so every part needs tangents over its new UVs.
		for _, pp := range parts {
			if m := &pp.p.Mesh; len(m.Tangents) != len(m.Positions) && len(m.UVs) == len(m.Positions) {
				if err := gltfTangents(m); err != nil {
					return ds, err
				}
			}
		}
	}

	n := size * size
	nrm := make([]float32, 3*n)
	orm := make([]float32, 3*n)
	em := make([]float32, 3*n)
	if err := parallelCtx(ctx, size, func(y int) {
		for x := range size {
			o := y*size + x
			nrm[3*o], nrm[3*o+1], nrm[3*o+2] = 0, 0, 1
			orm[3*o], orm[3*o+1], orm[3*o+2] = 1, 1, 1
			em[3*o], em[3*o+1], em[3*o+2] = 1, 1, 1
			bw, t, ok := atlasTexelBary(size, uvMeshes, tris, owner[o], x, y)
			if !ok || srcs[t.mesh] == nil {
				continue
			}
			s := srcs[t.mesh]
			ot, found := keys[t.mesh][triKey(t.idx)]
			if !found {
				continue
			}
			oi := cornerIdx(s.idx, ot)
			var u, v float64
			for k := range 3 {
				uv := s.uvs[oi[k]]
				u += bw[k] * float64(uv.X)
				v += bw[k] * float64(uv.Y)
			}
			u, v = u*float64(s.uvT.Scale[0])+float64(s.uvT.Offset[0]), v*float64(s.uvT.Scale[1])+float64(s.uvT.Offset[1])
			if s.normal != nil {
				c := s.normal.sampleBilinear(u, v, false)
				ts := [3]float64{2*c[0] - 1, 2*c[1] - 1, 2*c[2] - 1}
				oldT, oldB, oldN := tangentFrame(s.nrm, s.tan, oi, bw)
				dir := add3(add3(scale3(oldT, ts[0]), scale3(oldB, ts[1])), scale3(oldN, ts[2]))
				nm := &parts[t.mesh].p.Mesh
				newT, newB, newN := tangentFrame(nm.Normals, nm.Tangents, t.idx, bw)
				out := unit3([3]float64{dot3(dir, newT), dot3(dir, newB), dot3(dir, newN)})
				nrm[3*o], nrm[3*o+1], nrm[3*o+2] = float32(out[0]), float32(out[1]), float32(out[2])
			}
			if s.occ != nil {
				orm[3*o] = float32(s.occ.sampleBilinear(u, v, false)[0])
			}
			if s.mr != nil {
				c := s.mr.sampleBilinear(u, v, false)
				orm[3*o+1], orm[3*o+2] = float32(c[1]), float32(c[2])
			}
			if s.rough != nil {
				orm[3*o+1] *= float32(s.rough.sampleBilinear(u, v, false)[0])
			}
			if s.em != nil {
				c := s.em.sampleBilinear(u, v, true)
				em[3*o], em[3*o+1], em[3*o+2] = float32(c[0]), float32(c[1]), float32(c[2])
			}
		}
	}); err != nil {
		return ds, err
	}

	var normalTex, ormTex, emTex *scenemodel.Texture
	if pm.normal {
		normalTex = &scenemodel.Texture{Name: name + "_normal", Image: linearAtlas(size, nrm, owner, true), Sampler: render3d.SamplerLinearClamp(), Mipmaps: true}
	}
	if pm.mr || pm.occ {
		ormTex = &scenemodel.Texture{Name: name + "_orm", Image: linearAtlas(size, orm, owner, false), Sampler: render3d.SamplerLinearClamp(), Mipmaps: true}
	}
	if pm.em {
		img, _ := finishAtlasDilated(size, em, owner, projectDilation)
		emTex = &scenemodel.Texture{Name: name + "_emissive", Image: img, Sampler: render3d.SamplerLinearClamp(), Mipmaps: true}
	}
	for i, pp := range parts {
		m := &pp.p.Material
		had := srcs[i]
		if normalTex != nil {
			m.NormalTexture = normalTex
			if had == nil || had.normal == nil {
				m.NormalScale = 1
			}
		}
		if ormTex != nil && pm.mr {
			m.MetallicRoughnessTexture = ormTex
		}
		if ormTex != nil && pm.occ {
			m.OcclusionTexture = ormTex
			if had == nil || had.occ == nil {
				m.OcclusionStrength = 1
			}
		}
		if emTex != nil {
			m.EmissiveTexture = emTex
		}
		m.RoughnessTexture = nil
	}
	return ds, nil
}

// cornerIdx is triangle t's three vertex indices in a mesh with indices idx, or of a non-indexed mesh when idx is empty.
func cornerIdx(idx []uint32, t int) [3]int {
	if len(idx) == 0 {
		return [3]int{3 * t, 3*t + 1, 3*t + 2}
	}
	return [3]int{int(idx[3*t]), int(idx[3*t+1]), int(idx[3*t+2])}
}

// tangentFrame is the orthonormal tangent, bitangent and normal at barycentric bw of the triangle with vertices vi, from the vertices' normals and glTF tangents (the bitangent is the tangent's w times normal x tangent).
func tangentFrame(nrm []math3d.Vec3, tan []math3d.Vec4, vi [3]int, bw [3]float64) (t, b, n [3]float64) {
	var w float64
	for k := range 3 {
		n = add3(n, scale3(v64(nrm[vi[k]]), bw[k]))
		if vi[k] < len(tan) {
			tg := tan[vi[k]]
			t = add3(t, scale3([3]float64{float64(tg.X), float64(tg.Y), float64(tg.Z)}, bw[k]))
			w += bw[k] * float64(tg.W)
		}
	}
	n = unit3(n)
	t = unit3(sub3(t, scale3(n, dot3(n, t))))
	if dot3(t, t) < 0.5 {
		// No usable tangent: any direction in the surface's plane keeps the normal map's z.
		a := [3]float64{1, 0, 0}
		if math.Abs(n[0]) > 0.9 {
			a = [3]float64{0, 1, 0}
		}
		t = unit3(sub3(a, scale3(n, dot3(n, a))))
	}
	sign := 1.0
	if w < 0 {
		sign = -1
	}
	b = scale3(cross3(n, t), sign)
	return t, b, n
}

// linearAtlas encodes lin, three linear values per texel, as 8-bit data after growing the charts by projectDilation texels; a normal atlas maps [-1, 1] to [0, 255] and fills the gutter with the flat normal, any other the [0, 1] values with white.
func linearAtlas(size int, lin []float32, owner []int32, normal bool) *image.NRGBA {
	cov := dilateAtlasN(size, lin, owner, projectDilation)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	enc := func(v float32) uint8 {
		f := float64(v)
		if normal {
			f = f*0.5 + 0.5
		}
		return uint8(math.Round(min(max(f, 0), 1) * 255))
	}
	for o := range cov {
		p := img.Pix[4*o : 4*o+4 : 4*o+4]
		switch {
		case cov[o]:
			p[0], p[1], p[2] = enc(lin[3*o]), enc(lin[3*o+1]), enc(lin[3*o+2])
		case normal:
			p[0], p[1], p[2] = 128, 128, 255
		default:
			p[0], p[1], p[2] = 255, 255, 255
		}
		p[3] = 255
	}
	return img
}
