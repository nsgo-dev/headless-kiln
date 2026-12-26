package sceneproject

import (
	"context"
	"image"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// projectMapSource is one part's texture maps other than its base colour, with the mesh they were sampled through before an unwrap replaced its UVs: a projection repaints the base colour, but a sculpt's baked normal and ORM maps or a procedural material's are the surface detail the new atlas must keep.
type projectMapSource struct {
	tris                        int
	idx                         []uint32
	nrm                         []math3d.Vec3
	tan                         []math3d.Vec4
	normal, mr, rough, occ, em  *scenecore4.BakeTex
	normalUV, mrUV, occUV, emUV projectMapUVs
	names                       []string // what the maps are called
}

// projectMapUVs is where a map was sampled: over uvs, moved by a scale and offset.
type projectMapUVs struct {
	uvs           []math3d.Vec2
	scale, offset [2]float64
}

func newProjectMapUVs(mesh *render3d.Mesh, m *scenemodel.Material, s sceneuvsets.Map) projectMapUVs {
	if uv := sceneuvsets.Resolve(m, s); uv.UVSet == 0 && uv.Transform.Rotation == 0 && uv.Transform.Center == (math3d.Vec2{}) {
		t := uv.Transform
		return projectMapUVs{mesh.UVs, [2]float64{float64(t.Scale[0]), float64(t.Scale[1])}, [2]float64{float64(t.Offset[0]), float64(t.Offset[1])}}
	}
	return projectMapUVs{uvs: sceneuvsets.Of(mesh, m, s), scale: [2]float64{1, 1}}
}

// at returns the coordinates at barycentric bw of the triangle with vertices vi.
func (p *projectMapUVs) at(vi [3]int, bw [3]float64) (u, v float64) {
	for k := range 3 {
		uv := p.uvs[vi[k]]
		u += bw[k] * float64(uv.X)
		v += bw[k] * float64(uv.Y)
	}
	return u*p.scale[0] + p.offset[0], v*p.scale[1] + p.offset[1]
}

// projectMaps is what captureProjectMaps kept of the parts' texture maps, by part.
type ProjectMaps struct {
	src                 map[*scenemodel.Part]*projectMapSource
	normal, mr, occ, em bool
}

// captureProjectMaps keeps, before an unwrap, every part's normal, metallic-roughness, roughness, occlusion and emissive maps with the UVs and tangent frames they are sampled through, so transferProjectMaps can resample them into the new atlas. It reports by name the maps StripTextureMaps then drops for good: those of a triplanar material, which samples no UVs, and every other map read through the UVs, such as a clear coat or transmission map. An unwrap replaces both UV sets (scenemesh.ApplyUnwrappedUV), so none can stay.
func CaptureProjectMaps(parts []ProjectPart) (*ProjectMaps, []diag.Diagnostic) {
	pm := &ProjectMaps{src: map[*scenemodel.Part]*projectMapSource{}}
	var ds []diag.Diagnostic
	warned := map[string]bool{}
	drop := func(obj, why string, lost []string) {
		msg := droppedMaps(why, lost)
		if len(lost) > 0 && !warned[obj+msg] {
			warned[obj+msg] = true
			ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeBakeInputIgnored, Stage: diag.StageBake, Object: obj, Message: msg,
				Fix: "paint over the model's own UVs with -uv keep when they do not overlap"})
		}
	}
	for _, pp := range parts {
		m := pp.P.Material
		if m.Triplanar {
			_, lost := splitProjectMaps(&m, &projectMapSource{})
			drop(pp.D.Object, "the material's triplanar maps follow no UVs the new atlas can carry", lost)
			continue
		}
		mesh := &pp.P.Mesh
		n := len(mesh.Positions)
		if len(mesh.UVs) != n || (m.NormalTexture == nil && m.MetallicRoughnessTexture == nil && m.RoughnessTexture == nil && m.OcclusionTexture == nil && m.EmissiveTexture == nil) {
			_, lost := splitProjectMaps(&m, &projectMapSource{})
			drop(pp.D.Object, notCarried, lost)
			continue
		}
		s := &projectMapSource{tris: ProjectTriCount(mesh), idx: mesh.Indices, nrm: mesh.Normals, tan: mesh.Tangents,
			normalUV: newProjectMapUVs(mesh, &m, sceneuvsets.Normal), mrUV: newProjectMapUVs(mesh, &m, sceneuvsets.MetallicRoughness), occUV: newProjectMapUVs(mesh, &m, sceneuvsets.Occlusion), emUV: newProjectMapUVs(mesh, &m, sceneuvsets.Emissive)}
		var err error
		load := func(t *scenemodel.Texture) *scenecore4.BakeTex {
			if err != nil || t == nil {
				return nil
			}
			var bt *scenecore4.BakeTex
			bt, err = scenecore5.NewBakeTex(t)
			return bt
		}
		s.normal, s.mr, s.rough, s.occ, s.em = load(m.NormalTexture), load(m.MetallicRoughnessTexture), load(m.RoughnessTexture), load(m.OcclusionTexture), load(m.EmissiveTexture)
		if err != nil {
			_, lost := splitProjectMaps(&m, &projectMapSource{})
			drop(pp.D.Object, "a texture map of the material cannot be decoded", lost)
			continue
		}
		if s.normal != nil && len(s.tan) != n {
			c := render3d.Mesh{Positions: mesh.Positions, Normals: mesh.Normals, UVs: mesh.UVs, Indices: mesh.Indices}
			if sceneuvsets.Resolve(&m, sceneuvsets.Normal).UVSet == 1 && len(mesh.UV2s) == n {
				c.UVs = mesh.UV2s
			}
			if scenemesh.GltfTangents(&c) != nil {
				s.normal = nil
			} else {
				s.tan = c.Tangents
			}
		}
		if sc := sceneuvsets.Resolve(&m, sceneuvsets.Normal).Transform.Scale; s.normal != nil && (sc[0] < 0 || sc[1] < 0) { // which mirror the map's directions
			s.tan = slices.Clone(s.tan)
			for i, t := range s.tan {
				if sc[0] < 0 {
					t = t.Scale(-1)
				}
				if sc[1] < 0 {
					t.W = -t.W
				}
				s.tan[i] = t
			}
		}
		var lost []string
		s.names, lost = splitProjectMaps(&m, s)
		drop(pp.D.Object, notCarried, lost)
		pm.src[pp.P] = s
		pm.normal = pm.normal || s.normal != nil
		pm.mr = pm.mr || s.mr != nil || s.rough != nil
		pm.occ = pm.occ || s.occ != nil
		pm.em = pm.em || s.em != nil
	}
	return pm, ds
}

const notCarried = "the new atlas does not carry every map of the material"

// droppedMaps says that the maps lost are dropped, and why.
func droppedMaps(why string, lost []string) string {
	return why + ", so these are dropped: " + strings.Join(lost, ", ")
}

// splitProjectMaps names the maps m reads through its UVs, those s holds apart from the others. The base colour's, which a projection paints anew, is in neither.
func splitProjectMaps(m *scenemodel.Material, s *projectMapSource) (carried, lost []string) {
	held := map[**scenemodel.Texture]bool{&m.NormalTexture: s.normal != nil, &m.MetallicRoughnessTexture: s.mr != nil, &m.RoughnessTexture: s.rough != nil, &m.OcclusionTexture: s.occ != nil, &m.EmissiveTexture: s.em != nil}
	for _, t := range sceneuvsets.Textures(m) {
		list := &lost
		if held[t.Field] {
			list = &carried
		}
		if t.Field != &m.BaseColorTexture && !slices.Contains(*list, t.Name) {
			*list = append(*list, t.Name)
		}
	}
	return carried, lost
}

// transferProjectMaps resamples the maps pm captured into size x size atlases over the parts' new UVs, which keep each triangle and its corners in order through the unwrap: each texel reads the old maps at its triangle's old UVs, a normal map re-expressed from the old tangent frame into the new one, and the texels of parts without a map take the value that leaves their material as it was (a flat normal, white occlusion, metalness, roughness and emission, which the material's factors scale). The occlusion, roughness and metalness share one ORM atlas, as glTF packs them. The parts' materials then sample the new atlases.
func TransferProjectMaps(ctx context.Context, pm *ProjectMaps, parts []ProjectPart, uvMeshes []render3d.Mesh, owner []int32, tris []scenesculpt.AtlasTri, size int, name string) ([]diag.Diagnostic, error) {
	if pm == nil || !(pm.normal || pm.mr || pm.occ || pm.em) {
		return nil, nil
	}
	var ds []diag.Diagnostic
	// Each part's new triangle by its corners, and its old triangle's corners.
	type triKey [3]int
	keys := make([]map[triKey]int, len(parts))
	srcs := make([]*projectMapSource, len(parts))
	for i, pp := range parts {
		s := pm.src[pp.P]
		if s == nil {
			continue
		}
		m := &pp.P.Mesh
		if ProjectTriCount(m) != s.tris {
			ds = append(ds, diag.Diagnostic{Severity: diag.Warning, Code: diag.CodeBakeInputIgnored, Stage: diag.StageBake, Object: pp.D.Object,
				Message: droppedMaps("the unwrap changed the part's triangles, which its maps are carried into the new atlas by", s.names),
				Fix:     "paint over the model's own UVs with -uv keep when they do not overlap"})
			continue
		}
		k := make(map[triKey]int, s.tris)
		for t := range s.tris {
			k[triKey(CornerIdx(m.Indices, t))] = t
		}
		keys[i], srcs[i] = k, s
		if pm.normal && len(m.UVs) == len(m.Positions) {
			if err := scenemesh.GltfTangents(m); err != nil {
				return ds, err
			}
		}
	}
	if pm.normal {
		// Every part samples the shared normal atlas, so every part needs tangents over its new UVs.
		for _, pp := range parts {
			if m := &pp.P.Mesh; len(m.Tangents) != len(m.Positions) && len(m.UVs) == len(m.Positions) {
				if err := scenemesh.GltfTangents(m); err != nil {
					return ds, err
				}
			}
		}
	}

	n := size * size
	nrm := make([]float32, 3*n)
	orm := make([]float32, 3*n)
	em := make([]float32, 3*n)
	if err := scenesculpt.ParallelCtx(ctx, size, func(y int) {
		for x := range size {
			o := y*size + x
			nrm[3*o], nrm[3*o+1], nrm[3*o+2] = 0, 0, 1
			orm[3*o], orm[3*o+1], orm[3*o+2] = 1, 1, 1
			em[3*o], em[3*o+1], em[3*o+2] = 1, 1, 1
			bw, t, ok := scenesculpt.AtlasTexelBary(size, uvMeshes, tris, owner[o], x, y)
			if !ok || srcs[t.Mesh] == nil {
				continue
			}
			s := srcs[t.Mesh]
			ot, found := keys[t.Mesh][triKey(t.Idx)]
			if !found {
				continue
			}
			oi := CornerIdx(s.idx, ot)
			if s.normal != nil {
				u, v := s.normalUV.at(oi, bw)
				c := s.normal.SampleBilinear(u, v, false)
				ts := [3]float64{2*c[0] - 1, 2*c[1] - 1, 2*c[2] - 1}
				oldT, oldB, oldN := TangentFrame(s.nrm, s.tan, oi, bw)
				dir := scenecore1.Add3(scenecore1.Add3(scenesculpt.Scale3(oldT, ts[0]), scenesculpt.Scale3(oldB, ts[1])), scenesculpt.Scale3(oldN, ts[2]))
				nm := &parts[t.Mesh].P.Mesh
				newT, newB, newN := TangentFrame(nm.Normals, nm.Tangents, t.Idx, bw)
				out := scenesculpt.Unit3([3]float64{scenecore3.Dot3(dir, newT), scenecore3.Dot3(dir, newB), scenecore3.Dot3(dir, newN)})
				nrm[3*o], nrm[3*o+1], nrm[3*o+2] = float32(out[0]), float32(out[1]), float32(out[2])
			}
			if s.occ != nil {
				u, v := s.occUV.at(oi, bw)
				orm[3*o] = float32(s.occ.SampleBilinear(u, v, false)[0])
			}
			u, v := s.mrUV.at(oi, bw)
			if s.mr != nil {
				c := s.mr.SampleBilinear(u, v, false)
				orm[3*o+1], orm[3*o+2] = float32(c[1]), float32(c[2])
			}
			if s.rough != nil {
				orm[3*o+1] *= float32(s.rough.SampleBilinear(u, v, false)[0])
			}
			if s.em != nil {
				u, v := s.emUV.at(oi, bw)
				c := s.em.SampleBilinear(u, v, true)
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
		img, _ := scenesculpt.FinishAtlasDilated(size, em, owner, scenecore3.ProjectDilation)
		emTex = &scenemodel.Texture{Name: name + "_emissive", Image: img, Sampler: render3d.SamplerLinearClamp(), Mipmaps: true}
	}
	for i, pp := range parts {
		m := &pp.P.Material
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
func CornerIdx(idx []uint32, t int) [3]int {
	if len(idx) == 0 {
		return [3]int{3 * t, 3*t + 1, 3*t + 2}
	}
	return [3]int{int(idx[3*t]), int(idx[3*t+1]), int(idx[3*t+2])}
}

// tangentFrame is the orthonormal tangent, bitangent and normal at barycentric bw of the triangle with vertices vi, from the vertices' normals and glTF tangents (the bitangent is the tangent's w times normal x tangent).
func TangentFrame(nrm []math3d.Vec3, tan []math3d.Vec4, vi [3]int, bw [3]float64) (t, b, n [3]float64) {
	var w float64
	for k := range 3 {
		n = scenecore1.Add3(n, scenesculpt.Scale3(scenecore3.V64(nrm[vi[k]]), bw[k]))
		if vi[k] < len(tan) {
			tg := tan[vi[k]]
			t = scenecore1.Add3(t, scenesculpt.Scale3([3]float64{float64(tg.X), float64(tg.Y), float64(tg.Z)}, bw[k]))
			w += bw[k] * float64(tg.W)
		}
	}
	n = scenesculpt.Unit3(n)
	t = scenesculpt.Unit3(scenecore3.Sub3(t, scenesculpt.Scale3(n, scenecore3.Dot3(n, t))))
	if scenecore3.Dot3(t, t) < 0.5 {
		// No usable tangent: any direction in the surface's plane keeps the normal map's z.
		a := [3]float64{1, 0, 0}
		if math.Abs(n[0]) > 0.9 {
			a = [3]float64{0, 1, 0}
		}
		t = scenesculpt.Unit3(scenecore3.Sub3(a, scenesculpt.Scale3(n, scenecore3.Dot3(n, a))))
	}
	sign := 1.0
	if w < 0 {
		sign = -1
	}
	b = scenesculpt.Scale3(scenecore3.Cross3(n, t), sign)
	return t, b, n
}

// linearAtlas encodes lin, three linear values per texel, as 8-bit data after growing the charts by projectDilation texels; a normal atlas maps [-1, 1] to [0, 255] and fills the gutter with the flat normal, any other the [0, 1] values with white.
func linearAtlas(size int, lin []float32, owner []int32, normal bool) *image.NRGBA {
	cov := scenesculpt.DilateAtlasN(size, lin, owner, scenecore3.ProjectDilation)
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
