package sceneassembly

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/raytree"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// bakeMaterial stores high-poly material properties needed for per-hit PBR transfer.
type bakeMaterial struct {
	baseColor            [3]float64
	alpha                float64
	roughness            float64
	metallic             float64
	emissive             [3]float64
	normalScale          float64
	occlusionStrength    float64
	baseColorTex         *scenecore4.BakeTex
	metallicRoughnessTex *scenecore4.BakeTex
	roughnessTex         *scenecore4.BakeTex
	normalTex            *scenecore4.BakeTex
	emissiveTex          *scenecore4.BakeTex
	occlusionTex         *scenecore4.BakeTex
	uvs                  [numBakeMaps]bakeUV
	flipsU, flipsV       bool // the axes the transform of the normal map mirrors
	triplanar            bool
	alphaMode            render3d.AlphaMode
	alphaCutoff          float64
	alphaHash            bool
	doubleSided          bool
	transmission         float64
	transmissionTex      *scenecore4.BakeTex
	ior                  float64
	thin                 bool       // a wall without a volume
	decay                [3]float64 // light the solid takes per metre
}

// bakeUV is where one map of a material is read: its UV set and the transform of it.
type bakeUV struct {
	second bool
	at     sceneuvsets.Transform
}

// The maps the bake reads at coordinates of their own. A triplanar material reads them all through the material's transform, which its base colour's holds.
const (
	bakeBase = iota
	bakeMR
	bakeNormal
	bakeEmissive
	bakeOcclusion
	bakeTransmission
	numBakeMaps
)

var bakeMapSlots = [numBakeMaps]sceneuvsets.Map{sceneuvsets.BaseColor, sceneuvsets.MetallicRoughness, sceneuvsets.Normal, sceneuvsets.Emissive, sceneuvsets.Occlusion, sceneuvsets.Transmission}

func (m *bakeMaterial) transformUV(u, v float64) (float64, float64) {
	return m.uvs[bakeBase].at.Apply(u, v)
}

// readsSecond reports whether a map of m is read at the second UV set.
func (m *bakeMaterial) readsSecond() bool {
	return slices.ContainsFunc(m.uvs[:], func(uv bakeUV) bool { return uv.second })
}

// hasAlpha reports whether m draws its base color alpha, as a cutout, a blend or alpha hashing.
func (m *bakeMaterial) hasAlpha() bool {
	return m.alphaMode != render3d.AlphaOpaque || m.alphaHash
}

// hasEmissive reports whether m gives off light.
func (m *bakeMaterial) hasEmissive() bool {
	return m.emissive[0] > 0 || m.emissive[1] > 0 || m.emissive[2] > 0
}

// triplanarCoord returns the rasterizer's triplanar projection at object-space position p with normal n (render3d's triplanar_sample): planes YZ, XZ and XY through m's UV transform, weighted as render3d.EvaluateTerrainTriplanarWeights weights them at its default sharpness of 4.
func (m *bakeMaterial) triplanarCoord(p, n [3]float64) scenecore1.BakeCoord {
	ln := [3]float64{0, 1, 0}
	if l2 := scenecore3.Dot3(n, n); l2 > 1e-12 && l2 < 1e30 {
		ln = scenesculpt.Scale3(n, 1/math.Sqrt(l2))
	}
	tw := render3d.EvaluateTerrainTriplanarWeights(math3d.Vec3{X: float32(ln[0]), Y: float32(ln[1]), Z: float32(ln[2])}, render3d.DefaultTerrainTriplanarSharp)
	c := scenecore1.BakeCoord{Triplanar: true, W: [3]float64{float64(tw.X), float64(tw.Y), float64(tw.Z)}, LocalN: ln}
	c.Uvs[0][0], c.Uvs[0][1] = m.transformUV(p[2], -p[1])
	c.Uvs[1][0], c.Uvs[1][1] = m.transformUV(p[0], p[2])
	c.Uvs[2][0], c.Uvs[2][1] = m.transformUV(p[0], -p[1])
	return c
}

// triplanarNormal returns the object-space normal a triplanar normal map gives at c, as render3d's normal-mapped shader builds it: each projection's tangent-space normal Whiteout-blended with the object-space normal and weighted like the color projections.
func (m *bakeMaterial) triplanarNormal(c *scenecore1.BakeCoord) [3]float64 {
	ln := c.LocalN
	uSign, vSign := 1.0, 1.0
	if m.flipsU {
		uSign = -1
	}
	if m.flipsV {
		vSign = -1
	}
	tangentNormal := func(uv [2]float64) [3]float64 {
		s := m.normalTex.SampleBilinear(uv[0], uv[1], false)
		return [3]float64{(s[0]*2 - 1) * m.normalScale, (s[1]*2 - 1) * m.normalScale, s[2]*2 - 1}
	}
	tx, ty, tz := tangentNormal(c.Uvs[0]), tangentNormal(c.Uvs[1]), tangentNormal(c.Uvs[2])
	nx := [3]float64{tx[2] * ln[0], ln[1] + tx[1]*vSign, ln[2] + tx[0]*uSign}
	ny := [3]float64{ln[0] + ty[0]*uSign, ty[2] * ln[1], ln[2] - ty[1]*vSign}
	nz := [3]float64{ln[0] + tz[0]*uSign, ln[1] + tz[1]*vSign, tz[2] * ln[2]}
	w := c.W
	return [3]float64{
		w[0]*nx[0] + w[1]*ny[0] + w[2]*nz[0],
		w[0]*nx[1] + w[1]*ny[1] + w[2]*nz[1],
		w[0]*nx[2] + w[1]*ny[2] + w[2]*nz[2],
	}
}

// bakeTriExtra holds the per-corner data only normal-mapped and triplanar triangles need.
type bakeTriExtra struct {
	t0, t1, t2    [4]float64 // world tangents, W the bitangent sign with the mirroring and UV flips folded in
	lp0, lp1, lp2 [3]float64 // object-space positions
	ln0, ln1, ln2 [3]float64 // object-space normals
	nMat          [9]float64 // object-to-world normal matrix (row-major)
}

// BakeTri is one high-poly triangle in world space.
type BakeTri struct {
	V0, V1, V2    [3]float64 `json:"-" yaml:"-" xml:"-"`
	Fn            [3]float64 // unit geometric face normal
	n0, n1, n2    [3]float64 // unit interpolated shading normals
	uv0, uv1, uv2 [2]float64
	second        int32 // index into BakeBVH.second of the corners' coordinates in the second UV set, or -1 when no map reads it
	matIdx        int32
	id            int32 // material-id map index under the bake's BakeIDMode
	Extra         int32 `json:"-" yaml:"-" xml:"-"` // index into BakeBVH.extras, or -1
	color         int32 // index into BakeBVH.colors plus one, or 0 without vertex colors
	hasUV         bool
}

// bakeTriColor holds a triangle's linear vertex colors and their alpha, one per corner.
type bakeTriColor struct {
	c [3][3]float64
	a [3]float64
}

// bakeTriRun is a run of triangles of one part, named for MatchByName.
type bakeTriRun struct {
	name     string
	from, to int
}

// BakeBVH holds high-poly triangles and answers ray, occlusion and closest-point queries over the ones TriIndices lists. Its ray tree is built on the first query the CPU answers.
type BakeBVH struct {
	Tris       []BakeTri `json:"-" yaml:"-" xml:"-"`
	runs       []bakeTriRun
	mats       []bakeMaterial
	extras     []bakeTriExtra
	colors     []bakeTriColor
	second     [][3][2]float64
	curv       [][3]float64 // signed curvature in [-1, 1] per corner of each triangle, which a tiled BVH's copies share; nil when no map reads it
	TriIndices []int        `json:"-" yaml:"-" xml:"-"`
	MinB, MaxB [3]float64   `json:"-" yaml:"-" xml:"-"`
	Diag       float64      `json:"-" yaml:"-" xml:"-"`
	// diags lists the high-poly inputs the bake cannot carry, one diagnostic per object and finding.
	diags []diag.Diagnostic

	once sync.Once
	tree *raytree.Tree
}

// rayTree returns the tree over the triangles TriIndices lists, building it on the first call.
func (b *BakeBVH) rayTree() *raytree.Tree {
	b.once.Do(func() {
		b.tree = raytree.Build(b.TriIndices, func(id int) (v0, v1, v2 [3]float64) {
			t := &b.Tris[id]
			return t.V0, t.V1, t.V2
		})
	})
	return b.tree
}

// curvatureAt returns the signed curvature at barycentrics (w0, u, v) of triangle ti.
func (b *BakeBVH) curvatureAt(ti int, w0, u, v float64) float64 {
	c := &b.curv[ti%len(b.curv)]
	return w0*c[0] + u*c[1] + v*c[2]
}

// upTo lists the integers in [0, n).
func upTo(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

// bakePlacement maps the vertices of one part to world space at rest, as the renderer draws them: a glTF-skinned part through its joints' blended rest matrices (glTF ignores a skinned mesh node's own transform), an envelope (WorldSpace) skin's vertices as they are, and a rigid part through its node's world matrix.
type bakePlacement struct {
	World  math3d.Mat4   `json:"-" yaml:"-" xml:"-"`
	PerVtx []math3d.Mat4 `json:"-" yaml:"-" xml:"-"` // one rest matrix per vertex of a glTF-skinned part, else nil
}

func NewBakePlacement(d *scenemodel.Drawable, p *scenemodel.Part, jms map[*scenemodel.Skin][]math3d.Mat4) bakePlacement {
	if !scenecore2.PartSkinned(d, p) || !scenecore2.SkinLengthsMatch(p) || len(d.Skin.Joints) == 0 {
		return bakePlacement{World: d.Node.WorldMatrix()}
	}
	if d.Skin.WorldSpace {
		return bakePlacement{World: math3d.Mat4Identity()}
	}
	jm, ok := jms[d.Skin]
	if !ok {
		jm = scenecore2.SkinRestJointMatrices(d.Skin)
		jms[d.Skin] = jm
	}
	return bakePlacement{PerVtx: scenemesh.PartRestMatrices(d, p, jm)}
}

// at returns the matrix that places vertex i.
func (pl *bakePlacement) At(i int) math3d.Mat4 {
	if pl.PerVtx != nil {
		return pl.PerVtx[i]
	}
	return pl.World
}

// bakeMaterialOf converts the material of part p of object to the bake's form, decoding its textures through getTex, and appends to diags one warning per input the bake cannot carry.
func bakeMaterialOf(object string, p *scenemodel.Part, maps BakeMapSet, getTex func(object, slot string, t *scenemodel.Texture) *scenecore4.BakeTex, diags *[]diag.Diagnostic) bakeMaterial {
	mat := &p.Material
	bm := bakeMaterial{
		baseColor:            [3]float64{float64(mat.BaseColor.X), float64(mat.BaseColor.Y), float64(mat.BaseColor.Z)},
		alpha:                scenesculpt.ClampF64(float64(mat.BaseColor.W), 0, 1),
		roughness:            scenesculpt.ClampF64(float64(mat.Roughness), 0, 1),
		metallic:             scenesculpt.ClampF64(float64(mat.Metallic), 0, 1),
		emissive:             [3]float64{max(float64(mat.Emissive.X), 0), max(float64(mat.Emissive.Y), 0), max(float64(mat.Emissive.Z), 0)},
		normalScale:          float64(mat.NormalScale),
		occlusionStrength:    scenesculpt.ClampF64(float64(mat.OcclusionStrength), 0, 1),
		baseColorTex:         getTex(object, "base color", mat.BaseColorTexture),
		metallicRoughnessTex: getTex(object, "metallic-roughness", mat.MetallicRoughnessTexture),
		roughnessTex:         getTex(object, "roughness", mat.RoughnessTexture),
		normalTex:            getTex(object, "normal", mat.NormalTexture),
		emissiveTex:          getTex(object, "emissive", mat.EmissiveTexture),
		occlusionTex:         getTex(object, "occlusion", mat.OcclusionTexture),
		transmissionTex:      getTex(object, "transmission", mat.TransmissionTexture),
		triplanar:            mat.Triplanar,
		alphaMode:            mat.AlphaMode,
		alphaCutoff:          float64(mat.AlphaCutoff),
		alphaHash:            mat.AlphaHash,
		doubleSided:          mat.DoubleSided,
	}
	bm.setTransmission(mat)
	hasSecond := len(p.Mesh.UV2s) == len(p.Mesh.Positions)
	for i, s := range bakeMapSlots {
		uv := sceneuvsets.Resolve(mat, s)
		if mat.Triplanar {
			uv = render3d.TextureUV{Transform: render3d.UVTransform{Scale: mat.UVTransform.Scale, Offset: mat.UVTransform.Offset}}
		}
		bm.uvs[i] = bakeUV{second: uv.UVSet == 1 && hasSecond, at: sceneuvsets.TransformOf(uv.Transform)}
	}
	bm.flipsU, bm.flipsV = bm.uvs[bakeNormal].at.Mirrors()
	ignored := func(what, fix string) {
		*diags = append(*diags, diag.Diagnostic{
			Severity: diag.Warning,
			Code:     diag.CodeBakeInputIgnored,
			Stage:    diag.StageBake,
			Object:   object,
			Message:  fmt.Sprintf("the baked maps leave out the high-poly material's %s", what),
			Fix:      fix,
		})
	}
	const lowMaterialFix = "set it on the baked low-poly material by hand, or with a material file on the object that draws the baked .glb"
	if mat.Clearcoat > 0 {
		ignored("clearcoat", lowMaterialFix)
	}
	if !maps.Transmission && (mat.Transmission > 0 || mat.TransmissionTexture != nil) {
		ignored("transmission", lowMaterialFix)
	}
	if !maps.Transmission && !maps.Glossy && mat.IOR != 0 && mat.IOR != render3d.DefaultMaterialIOR {
		ignored(fmt.Sprintf("index of refraction %g", mat.IOR), lowMaterialFix)
	}
	if mat.Shader != nil {
		ignored("custom shader, baking its PBR inputs only", lowMaterialFix)
	}
	if mat.Unlit {
		ignored("unlit shading, so the baked mesh is lit", lowMaterialFix)
	}
	if mat.Shading != scenemodel.MaterialPBR {
		ignored("toon shading", lowMaterialFix)
	}
	if mat.HasOutline() {
		ignored("outline", lowMaterialFix)
	}
	if mat.HasFeatures() {
		ignored("rim, backlight, anisotropy, sheen or subsurface", lowMaterialFix)
	}
	if mat.AlphaMode == render3d.AlphaBlend && mat.Blend != scenemodel.MaterialBlendNormal {
		ignored(fmt.Sprintf("%s blending, so the baked mesh blends normally", mat.Blend), lowMaterialFix)
	}
	if mat.CullFront {
		ignored("front-face culling, so the bake reads the faces the renderer hides", "leave inverted-hull outline meshes out of the high-poly input, and draw the outline with the material's outline instead")
	}
	if p.Lightmap != nil {
		ignored("baked lightmap", "re-bake the lightmap for the low-poly mesh with kiln bake")
	}
	return bm
}

// buildHighPolyBVH extracts all visible triangles from high in world space at rest and, for a map that reads it, computes their vertices' dihedral curvature.
func buildHighPolyBVH(high *scenemodel.Built, idMode BakeIDMode, maps BakeMapSet) *BakeBVH {
	bvh := &BakeBVH{
		Tris: make([]BakeTri, 0, CountVisibleTriangles(high)),
		MinB: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		MaxB: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}
	if high == nil {
		return bvh
	}
	texCache := map[*scenemodel.Texture]*scenecore4.BakeTex{}
	reported := map[string]bool{}
	getTex := func(object, slot string, t *scenemodel.Texture) *scenecore4.BakeTex {
		if t == nil {
			return nil
		}
		if bt, ok := texCache[t]; ok {
			return bt
		}
		bt, err := scenecore5.NewBakeTex(t)
		texCache[t] = bt
		if err != nil {
			name := scenecore1.TextureName(t)
			key := object + "\x00" + name
			if !reported[key] {
				reported[key] = true
				bvh.diags = append(bvh.diags, diag.Diagnostic{
					Severity: diag.Warning,
					Code:     diag.CodeBakeInputIgnored,
					Stage:    diag.StageBake,
					Object:   object,
					Message:  fmt.Sprintf("the %s texture %q is KTX2 data whose base level cannot be decoded (%v), so the bake uses the material's factor without it", slot, name, err),
					Fix:      "convert the texture to PNG, or to KTX2 in a format NSGo Game's ktx2 package decodes (RGBA8, BC1/3/7, ETC2, ASTC 4x4, UASTC or ETC1S)",
				})
			}
		}
		return bt
	}
	matDiags := map[string]bool{}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}
	// partID numbers the visible objects and islandID the islands in the order the bake meets them, so both are stable for one input.
	partID, islandID := -1, 0

	for _, d := range high.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		partID++
		if names := d.MorphTargetNames(); len(names) > 0 {
			key := d.Object + "\x00morph"
			if !matDiags[key] {
				matDiags[key] = true
				bvh.diags = append(bvh.diags, diag.Diagnostic{
					Severity: diag.Warning,
					Code:     diag.CodeBakeInputIgnored,
					Stage:    diag.StageBake,
					Object:   d.Object,
					Message:  fmt.Sprintf("the baked low-poly mesh has none of the high-poly mesh's %d morph targets; the bake reads its base shape", len(names)),
					Fix:      "pass a -low mesh that carries the morph targets",
				})
			}
		}
		run := bakeTriRun{name: bakePartBaseName(bakeDrawableName(d)), from: len(bvh.Tris)}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			nVerts := len(m.Positions)
			if nVerts == 0 {
				continue
			}
			var pDiags []diag.Diagnostic
			bm := bakeMaterialOf(d.Object, p, maps, getTex, &pDiags)
			for _, dg := range pDiags {
				key := dg.Object + "\x00" + dg.Message
				if !matDiags[key] {
					matDiags[key] = true
					bvh.diags = append(bvh.diags, dg)
				}
			}
			matIdx := len(bvh.mats)
			bvh.mats = append(bvh.mats, bm)

			hasNorm := len(m.Normals) == nVerts
			hasUV := len(m.UVs) == nVerts
			hasVCol := len(p.VertexColors) == nVerts
			hasMCol := !hasVCol && len(m.Colors) == nVerts
			normalMapped := bm.normalTex != nil && !bm.triplanar && hasUV
			triplanar := bm.triplanar
			readsSecond := bm.readsSecond()

			// A normal map read through UVs needs the renderer's tangents: Build gives normal-mapped parts with UVs one per vertex, and a part without them gets MikkTSpace's, the tangents such a map is baked against.
			tangents := m.Tangents
			if normalMapped && len(tangents) != nVerts {
				raw := m.UVs
				if bm.uvs[bakeNormal].second {
					raw = m.UV2s
				}
				gen := render3d.Mesh{Positions: m.Positions, Normals: m.Normals, UVs: raw, Indices: m.Indices}
				if err := scenemesh.GltfTangents(&gen); err == nil && len(gen.Tangents) == nVerts {
					tangents = gen.Tangents
				} else {
					normalMapped = false
				}
			}

			// Place positions, normals and tangents in world space at rest.
			pl := NewBakePlacement(d, p, jms)
			var nMatShared [9]float64
			var hasNMatShared bool
			if pl.PerVtx == nil {
				nMatShared, hasNMatShared = scenecore1.WorldNormalMatrix(pl.World)
			}
			wPos := make([][3]float64, nVerts)
			var wNrm [][3]float64
			if hasNorm {
				wNrm = make([][3]float64, nVerts)
			}
			var wTan [][4]float64
			if normalMapped {
				wTan = make([][4]float64, nVerts)
			}
			for i, vp := range m.Positions {
				mi := pl.At(i)
				wp := mi.TransformPoint(vp)
				wPos[i] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				nMat, hasNMat := nMatShared, hasNMatShared
				if pl.PerVtx != nil {
					nMat, hasNMat = scenecore1.WorldNormalMatrix(mi)
				}
				if hasNorm {
					n := [3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)}
					if hasNMat {
						n = scenecore1.MulMat3Vec(nMat, n)
					}
					wNrm[i] = scenesculpt.Unit3(n)
				}
				if normalMapped {
					// As render3d's tracer takes tangents to world space: the direction through the linear part (with U flipped by a negative UV scale), the handedness flipped by a mirroring matrix and by each flipped UV axis.
					t := tangents[i]
					sign := 1.0
					if Mat4LinearDet(mi) < 0 {
						sign = -sign
					}
					uSign := 1.0
					if bm.flipsU {
						uSign = -1
						sign = -sign
					}
					if bm.flipsV {
						sign = -sign
					}
					td := MulLinearMat4Vec(mi, [3]float64{uSign * float64(t.X), uSign * float64(t.Y), uSign * float64(t.Z)})
					wTan[i] = [4]float64{td[0], td[1], td[2], sign * float64(t.W)}
				}
			}

			var islandRoot []int
			islandOf := map[int]int{}
			if idMode == BakeIDIsland {
				islandRoot = MeshIslands(m, hasUV)
			}

			nTris := nVerts / 3
			indexed := len(m.Indices) >= 3
			if indexed {
				nTris = len(m.Indices) / 3
			}
			for t := range nTris {
				var idx [3]int
				if indexed {
					idx = [3]int{int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])}
				} else {
					idx = [3]int{3 * t, 3*t + 1, 3*t + 2}
				}
				if idx[0] >= nVerts || idx[1] >= nVerts || idx[2] >= nVerts {
					continue
				}
				v0, v1, v2 := wPos[idx[0]], wPos[idx[1]], wPos[idx[2]]
				e1 := scenecore3.Sub3(v1, v0)
				e2 := scenecore3.Sub3(v2, v0)
				cr := scenecore3.Cross3(e1, e2)
				area2 := math.Sqrt(scenecore3.Dot3(cr, cr))
				if area2 < 1e-18 {
					continue
				}
				fn := scenesculpt.Scale3(cr, 1.0/area2)

				var n0, n1, n2 [3]float64
				if hasNorm {
					n0, n1, n2 = wNrm[idx[0]], wNrm[idx[1]], wNrm[idx[2]]
					if scenecore3.Dot3(n0, n0) < 1e-12 {
						n0 = fn
					}
					if scenecore3.Dot3(n1, n1) < 1e-12 {
						n1 = fn
					}
					if scenecore3.Dot3(n2, n2) < 1e-12 {
						n2 = fn
					}
				} else {
					n0, n1, n2 = fn, fn, fn
				}

				tri := BakeTri{
					V0: v0, V1: v1, V2: v2,
					Fn: fn,
					n0: n0, n1: n1, n2: n2,
					matIdx: int32(matIdx),
					id:     int32(p.MaterialID),
					Extra:  -1,
					second: -1,
					hasUV:  hasUV,
				}
				switch idMode {
				case BakeIDPart:
					tri.id = int32(partID)
				case BakeIDIsland:
					root := islandRoot[t]
					isl, ok := islandOf[root]
					if !ok {
						isl = islandID
						islandOf[root] = isl
						islandID++
					}
					tri.id = int32(isl)
				}
				if hasUV {
					tri.uv0 = [2]float64{float64(m.UVs[idx[0]].X), float64(m.UVs[idx[0]].Y)}
					tri.uv1 = [2]float64{float64(m.UVs[idx[1]].X), float64(m.UVs[idx[1]].Y)}
					tri.uv2 = [2]float64{float64(m.UVs[idx[2]].X), float64(m.UVs[idx[2]].Y)}
				}
				if hasUV && !triplanar && readsSecond {
					var at [3][2]float64
					for k, i := range idx {
						at[k] = [2]float64{float64(m.UV2s[i].X), float64(m.UV2s[i].Y)}
					}
					tri.second = int32(len(bvh.second))
					bvh.second = append(bvh.second, at)
				}
				if hasVCol {
					var col bakeTriColor
					for k, i := range idx {
						c := p.VertexColors[i]
						col.c[k] = [3]float64{float64(c.X), float64(c.Y), float64(c.Z)}
						col.a[k] = float64(c.W)
					}
					bvh.colors = append(bvh.colors, col)
					tri.color = int32(len(bvh.colors))
				} else if hasMCol {
					var col bakeTriColor
					for k, i := range idx {
						c := uint32(m.Colors[i])
						for ch := range 3 {
							col.c[k][ch] = float64(scenesculpt.SrgbByteToLinear(uint8(c >> (24 - 8*ch))))
						}
						col.a[k] = float64(c&0xFF) / 255
					}
					bvh.colors = append(bvh.colors, col)
					tri.color = int32(len(bvh.colors))
				}
				if normalMapped || triplanar {
					var ex bakeTriExtra
					if normalMapped {
						ex.t0, ex.t1, ex.t2 = wTan[idx[0]], wTan[idx[1]], wTan[idx[2]]
					}
					if triplanar {
						lpos := func(i int) [3]float64 {
							q := m.Positions[i]
							return [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
						}
						lnrm := func(i int) [3]float64 {
							if !hasNorm {
								// The face normal back in object space; only its direction matters for the projection weights.
								return scenecore3.Cross3(scenecore3.Sub3(lpos(idx[1]), lpos(idx[0])), scenecore3.Sub3(lpos(idx[2]), lpos(idx[0])))
							}
							q := m.Normals[i]
							return [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
						}
						ex.lp0, ex.lp1, ex.lp2 = lpos(idx[0]), lpos(idx[1]), lpos(idx[2])
						ex.ln0, ex.ln1, ex.ln2 = lnrm(idx[0]), lnrm(idx[1]), lnrm(idx[2])
						nm, ok := nMatShared, hasNMatShared
						if pl.PerVtx != nil {
							nm, ok = scenecore1.WorldNormalMatrix(pl.At(idx[0]))
						}
						if !ok {
							nm = [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}
						}
						ex.nMat = nm
					}
					tri.Extra = int32(len(bvh.extras))
					bvh.extras = append(bvh.extras, ex)
				}

				for k := range 3 {
					bvh.MinB[k] = min(bvh.MinB[k], v0[k], v1[k], v2[k])
					bvh.MaxB[k] = max(bvh.MaxB[k], v0[k], v1[k], v2[k])
				}
				bvh.Tris = append(bvh.Tris, tri)
			}
		}
		if run.to = len(bvh.Tris); run.to > run.from && run.name != "" {
			bvh.runs = append(bvh.runs, run)
		}
	}

	if len(bvh.Tris) == 0 {
		bvh.MinB = [3]float64{}
		bvh.MaxB = [3]float64{}
		return bvh
	}
	ext := scenecore3.Sub3(bvh.MaxB, bvh.MinB)
	bvh.Diag = math.Sqrt(scenecore3.Dot3(ext, ext))

	if maps.Curvature || maps.Cavity {
		bvh.curv = computeHighPolyCurvature(bvh.Tris, bvh.Diag)
	}
	bvh.TriIndices = upTo(len(bvh.Tris))
	return bvh
}

// bakeHitSample is what a hit on a high-poly triangle reads from its material.
type bakeHitSample struct {
	base     [3]float64 // linear base color
	alpha    float64
	rough    float64
	metal    float64
	emissive [3]float64 // linear emitted light, strength included
	transmit float64
	occl     float64    // the material's occlusion map, 1 where it has none
	normal   [3]float64 // world shading normal, perturbed by the normal map
}

// mapUV returns where the map read at uv is read at barycentrics (w0, u, v) of tri.
func (b *BakeBVH) mapUV(tri *BakeTri, uv *bakeUV, w0, u, v float64) [2]float64 {
	c0, c1, c2 := tri.uv0, tri.uv1, tri.uv2
	if uv.second && tri.second >= 0 {
		at := &b.second[tri.second]
		c0, c1, c2 = at[0], at[1], at[2]
	}
	hu := w0*c0[0] + u*c1[0] + v*c2[0]
	hv := w0*c0[1] + u*c1[1] + v*c2[1]
	x, y := uv.at.Apply(hu, hv)
	return [2]float64{x, y}
}

// shade reads tri's material at barycentrics (w0, u, v), where nh is the interpolated world shading normal.
func (b *BakeBVH) shade(tri *BakeTri, w0, u, v float64, nh [3]float64) bakeHitSample {
	mat := &b.mats[tri.matIdx]
	var ex *bakeTriExtra
	if tri.Extra >= 0 {
		ex = &b.extras[tri.Extra]
	}
	var c scenecore1.BakeCoord
	hasCoord := false
	if mat.triplanar && ex != nil {
		p := [3]float64{
			w0*ex.lp0[0] + u*ex.lp1[0] + v*ex.lp2[0],
			w0*ex.lp0[1] + u*ex.lp1[1] + v*ex.lp2[1],
			w0*ex.lp0[2] + u*ex.lp1[2] + v*ex.lp2[2],
		}
		n := [3]float64{
			w0*ex.ln0[0] + u*ex.ln1[0] + v*ex.ln2[0],
			w0*ex.ln0[1] + u*ex.ln1[1] + v*ex.ln2[1],
			w0*ex.ln0[2] + u*ex.ln1[2] + v*ex.ln2[2],
		}
		c = mat.triplanarCoord(p, n)
		hasCoord = true
	} else if tri.hasUV {
		c.Uv = b.mapUV(tri, &mat.uvs[bakeBase], w0, u, v)
		hasCoord = true
	}
	// at returns where the hit reads a map, which for all but the base colour may be elsewhere.
	at := func(i int) *scenecore1.BakeCoord {
		if c.Triplanar || mat.uvs[i] == mat.uvs[bakeBase] {
			return &c
		}
		return &scenecore1.BakeCoord{Uv: b.mapUV(tri, &mat.uvs[i], w0, u, v)}
	}

	s := bakeHitSample{
		base:     mat.baseColor,
		alpha:    mat.alpha,
		rough:    mat.roughness,
		metal:    mat.metallic,
		emissive: mat.emissive,
		occl:     1,
		transmit: mat.transmission,
		normal:   nh,
	}
	if hasCoord {
		if mat.baseColorTex != nil {
			t := mat.baseColorTex.Sample(&c, true)
			s.base[0] *= t[0]
			s.base[1] *= t[1]
			s.base[2] *= t[2]
			s.alpha *= t[3]
		}
		if mat.metallicRoughnessTex != nil {
			t := mat.metallicRoughnessTex.Sample(at(bakeMR), false)
			s.rough *= t[1] // G = roughness
			s.metal *= t[2] // B = metallic
		} else if mat.roughnessTex != nil {
			t := mat.roughnessTex.Sample(at(bakeMR), false)
			s.rough *= t[1]
		}
		if mat.emissiveTex != nil && mat.hasEmissive() {
			t := mat.emissiveTex.Sample(at(bakeEmissive), true)
			s.emissive[0] *= t[0]
			s.emissive[1] *= t[1]
			s.emissive[2] *= t[2]
		}
		if mat.occlusionTex != nil && mat.occlusionStrength > 0 {
			t := mat.occlusionTex.Sample(at(bakeOcclusion), false)
			s.occl = 1 + mat.occlusionStrength*(t[0]-1)
		}
		if mat.transmissionTex != nil && s.transmit > 0 {
			s.transmit *= mat.transmissionTex.Sample(at(bakeTransmission), false)[0]
		}
		if mat.normalTex != nil && ex != nil {
			if mat.triplanar {
				if o := mat.triplanarNormal(&c); scenecore3.Dot3(o, o) > 1e-12 {
					s.normal = scenesculpt.Unit3(scenecore1.MulMat3Vec(ex.nMat, o))
				}
			} else {
				s.normal = perturbBakeNormal(mat, ex, at(bakeNormal), nh, w0, u, v)
			}
		}
	}
	if tri.color > 0 {
		col := &b.colors[tri.color-1]
		for k := range 3 {
			s.base[k] *= w0*col.c[0][k] + u*col.c[1][k] + v*col.c[2][k]
		}
		s.alpha *= w0*col.a[0] + u*col.a[1] + v*col.a[2]
	}
	for k := range 3 {
		s.base[k] = scenesculpt.ClampF64(s.base[k], 0, 1)
	}
	s.alpha = scenesculpt.ClampF64(s.alpha, 0, 1)
	s.rough = scenesculpt.ClampF64(s.rough, 0, 1)
	s.metal = scenesculpt.ClampF64(s.metal, 0, 1)
	s.occl = scenesculpt.ClampF64(s.occl, 0, 1)
	return s
}

// perturbBakeNormal bends the world shading normal nh by mat's tangent-space normal map at c, as render3d's normal-mapped shader does: the interpolated tangent made orthogonal to nh, the bitangent cross(nh, t) signed by the tangent's W, and the map's X and Y scaled by the normal scale.
func perturbBakeNormal(mat *bakeMaterial, ex *bakeTriExtra, c *scenecore1.BakeCoord, nh [3]float64, w0, u, v float64) [3]float64 {
	t := [3]float64{
		w0*ex.t0[0] + u*ex.t1[0] + v*ex.t2[0],
		w0*ex.t0[1] + u*ex.t1[1] + v*ex.t2[1],
		w0*ex.t0[2] + u*ex.t1[2] + v*ex.t2[2],
	}
	tw := w0*ex.t0[3] + u*ex.t1[3] + v*ex.t2[3]
	t = scenecore3.Sub3(t, scenesculpt.Scale3(nh, scenecore3.Dot3(nh, t)))
	if scenecore3.Dot3(t, t) <= 1e-12 {
		return nh
	}
	t = scenesculpt.Unit3(t)
	bt := scenecore3.Cross3(nh, t)
	if tw < 0 {
		bt = scenesculpt.Scale3(bt, -1)
	}
	sm := mat.normalTex.SampleBilinear(c.Uv[0], c.Uv[1], false)
	x := (sm[0]*2 - 1) * mat.normalScale
	y := (sm[1]*2 - 1) * mat.normalScale
	z := sm[2]*2 - 1
	p := [3]float64{
		t[0]*x + bt[0]*y + nh[0]*z,
		t[1]*x + bt[1]*y + nh[1]*z,
		t[2]*x + bt[2]*y + nh[2]*z,
	}
	if scenecore3.Dot3(p, p) <= 1e-12 {
		return nh
	}
	return scenesculpt.Unit3(p)
}

// computeHighPolyCurvature returns the signed curvature in [-1, 1] at the corners of each triangle, averaged per welded vertex from edge dihedral angles. Positive values are convex ridges and bevels, 0 flat surfaces, and negative values concave crevices.
func computeHighPolyCurvature(tris []BakeTri, diag float64) [][3]float64 {
	scale := 1e5 / max(diag, 1e-6)
	weldMap := make(map[[3]int64]int32, len(tris)/2)
	triVerts := make([][3]int32, len(tris))
	for ti := range tris {
		t := &tris[ti]
		for k, p := range [3]*[3]float64{&t.V0, &t.V1, &t.V2} {
			key := [3]int64{int64(math.Round(p[0] * scale)), int64(math.Round(p[1] * scale)), int64(math.Round(p[2] * scale))}
			id, ok := weldMap[key]
			if !ok {
				id = int32(len(weldMap))
				weldMap[key] = id
			}
			triVerts[ti][k] = id
		}
	}
	nWelded := len(weldMap)
	weldMap = nil

	// An edge is listed where its first triangle meets it, so the sums below always run in the same order.
	type edge struct {
		t0, t1 int32
		k      uint8 // the corner of t0 the edge starts at
		faces  uint8
	}
	edges := make([]edge, 0, len(tris)*3/2)
	edgeOf := make(map[uint64]int32, len(tris)*3/2)
	for ti := range tris {
		ids := triVerts[ti]
		for k := range 3 {
			u, v := ids[k], ids[(k+1)%3]
			if u == v {
				continue
			}
			key := uint64(min(u, v))<<32 | uint64(max(u, v))
			ei, ok := edgeOf[key]
			if !ok {
				edgeOf[key] = int32(len(edges))
				edges = append(edges, edge{t0: int32(ti), k: uint8(k), faces: 1})
				continue
			}
			if e := &edges[ei]; e.faces < 3 {
				e.t1 = int32(ti)
				e.faces++
			}
		}
	}

	curvSum := make([]float64, nWelded)
	weightSum := make([]float64, nWelded)
	for i := range edges {
		e := &edges[i]
		if e.faces != 2 {
			continue
		}
		t0, t1 := &tris[e.t0], &tris[e.t1]
		ends := [3][3]float64{t0.V0, t0.V1, t0.V2}
		eVec := scenecore3.Sub3(ends[(e.k+1)%3], ends[e.k])
		eLen := math.Sqrt(scenecore3.Dot3(eVec, eVec))
		if eLen < 1e-12 {
			continue
		}
		eDir := scenesculpt.Scale3(eVec, 1.0/eLen)
		theta := math.Atan2(scenecore3.Dot3(scenecore3.Cross3(t0.Fn, t1.Fn), eDir), scenecore3.Dot3(t0.Fn, t1.Fn))
		for _, v := range [2]int32{triVerts[e.t0][e.k], triVerts[e.t0][(e.k+1)%3]} {
			curvSum[v] += theta * eLen
			weightSum[v] += eLen
		}
	}
	for i, w := range weightSum {
		if w > 1e-12 {
			curvSum[i] = math.Tanh(curvSum[i] / w * 2.0)
		} else {
			curvSum[i] = 0
		}
	}
	out := make([][3]float64, len(tris))
	for ti, ids := range triVerts {
		out[ti] = [3]float64{curvSum[ids[0]], curvSum[ids[1]], curvSum[ids[2]]}
	}
	return out
}

// bakeHitAt turns a hit of the ray tree into the bake's, at its point along orig + t*dir.
func bakeHitAt(h raytree.Hit, orig, dir [3]float64) scenecore1.BakeHit {
	return scenecore1.BakeHit{
		TriIdx: h.ID,
		T:      h.T,
		U:      h.U,
		V:      h.V,
		Pos:    [3]float64{orig[0] + h.T*dir[0], orig[1] + h.T*dir[1], orig[2] + h.T*dir[2]},
	}
}

// intersectRay finds the closest hit along ray orig + t*dir in [tMin, tMax].
// When frontOnly is true, only triangles with dot(tri.fn, refDir) >= -0.05 are accepted.
func (b *BakeBVH) intersectRay(orig, dir [3]float64, tMin, tMax float64, frontOnly bool, refDir [3]float64) (scenecore1.BakeHit, bool) {
	var facing *[3]float64
	if frontOnly {
		facing = &refDir
	}
	h, ok := b.rayTree().Closest(orig, dir, tMin, tMax, facing)
	if !ok {
		return scenecore1.BakeHit{}, false
	}
	return bakeHitAt(h, orig, dir), true
}

// eachHit calls fn for every triangle ray orig + t*dir crosses in [tMin, tMax], in a fixed traversal order so sums over the hits stay deterministic.
func (b *BakeBVH) eachHit(orig, dir [3]float64, tMin, tMax float64, fn func(ti int, t float64)) {
	b.rayTree().Each(orig, dir, tMin, tMax, fn)
}

// AnyHit reports whether any triangle intersects ray orig + t*dir in [tMin, tMax].
func (b *BakeBVH) AnyHit(orig, dir [3]float64, tMin, tMax float64) bool {
	return b.rayTree().Any(orig, dir, tMin, tMax)
}

// closestPoint returns the closest point on any high-poly triangle to p.
func (b *BakeBVH) closestPoint(p [3]float64) (scenecore1.BakeHit, bool) {
	bestD2 := math.Inf(1)
	var best scenecore1.BakeHit
	found := false
	b.rayTree().Nearest(p, func(ti int) float64 {
		tri := &b.Tris[ti]
		q, u, v := scenecore4.ClosestPointOnTri(p, tri.V0, tri.V1, tri.V2)
		d := scenecore3.Sub3(q, p)
		d2 := scenecore3.Dot3(d, d)
		if !found || d2 < bestD2 || (d2 == bestD2 && ti < best.TriIdx) {
			found = true
			bestD2 = d2
			best = scenecore1.BakeHit{TriIdx: ti, T: math.Sqrt(d2), U: u, V: v, Pos: q}
		}
		return bestD2
	})
	return best, found
}

func MulLinearMat4Vec(m math3d.Mat4, v [3]float64) [3]float64 {
	return [3]float64{
		float64(m[0])*v[0] + float64(m[4])*v[1] + float64(m[8])*v[2],
		float64(m[1])*v[0] + float64(m[5])*v[1] + float64(m[9])*v[2],
		float64(m[2])*v[0] + float64(m[6])*v[1] + float64(m[10])*v[2],
	}
}

func Mat4LinearDet(m math3d.Mat4) float64 {
	a00, a10, a20 := float64(m[0]), float64(m[1]), float64(m[2])
	a01, a11, a21 := float64(m[4]), float64(m[5]), float64(m[6])
	a02, a12, a22 := float64(m[8]), float64(m[9]), float64(m[10])
	return a00*(a11*a22-a12*a21) - a01*(a10*a22-a12*a20) + a02*(a10*a21-a11*a20)
}

// computeSmoothedCageNormals computes area-weighted averaged outward normals per welded world-space position
// across all low-poly meshes so cage rays never split open along hard edges or UV seams.
func computeSmoothedCageNormals(meshes []render3d.Mesh, worlds []math3d.Mat4, diag float64) [][][3]float64 {
	scale := 1e5 / max(diag, 1e-6)
	type vKey [3]int64
	keyOf := func(p [3]float64) vKey {
		return vKey{
			int64(math.Round(p[0] * scale)),
			int64(math.Round(p[1] * scale)),
			int64(math.Round(p[2] * scale)),
		}
	}

	accum := make(map[vKey][3]float64)
	wPositions := make([][][3]float64, len(meshes))

	for mi, m := range meshes {
		nVerts := len(m.Positions)
		wp := make([][3]float64, nVerts)
		world := worlds[mi]
		for i, vp := range m.Positions {
			p := world.TransformPoint(vp)
			wp[i] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
		}
		wPositions[mi] = wp

		nTris := nVerts / 3
		indexed := len(m.Indices) >= 3
		if indexed {
			nTris = len(m.Indices) / 3
		}
		for t := range nTris {
			var idx [3]int
			if indexed {
				idx = [3]int{int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])}
			} else {
				idx = [3]int{3 * t, 3*t + 1, 3*t + 2}
			}
			if idx[0] >= nVerts || idx[1] >= nVerts || idx[2] >= nVerts {
				continue
			}
			p0, p1, p2 := wp[idx[0]], wp[idx[1]], wp[idx[2]]
			// Cross product magnitude is 2*area, providing natural area weighting.
			fn := scenecore3.Cross3(scenecore3.Sub3(p1, p0), scenecore3.Sub3(p2, p0))
			if scenecore3.Dot3(fn, fn) < 1e-24 {
				continue
			}
			for _, vi := range idx {
				k := keyOf(wp[vi])
				cur := accum[k]
				accum[k] = [3]float64{cur[0] + fn[0], cur[1] + fn[1], cur[2] + fn[2]}
			}
		}
	}

	out := make([][][3]float64, len(meshes))
	for mi, m := range meshes {
		nVerts := len(m.Positions)
		cn := make([][3]float64, nVerts)
		wp := wPositions[mi]
		nMat, hasNMat := scenecore1.WorldNormalMatrix(worlds[mi])
		for i := range nVerts {
			v := accum[keyOf(wp[i])]
			if scenecore3.Dot3(v, v) > 1e-24 {
				cn[i] = scenesculpt.Unit3(v)
			} else if i < len(m.Normals) {
				n := [3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)}
				if hasNMat {
					n = scenecore1.MulMat3Vec(nMat, n)
				}
				cn[i] = scenesculpt.Unit3(n)
			} else {
				cn[i] = [3]float64{0, 1, 0}
			}
		}
		out[mi] = cn
	}
	return out
}

// NewHighPolyBVH builds the BVH kiln bakemaps casts its cage rays against, over the visible triangles of high in world space at rest, so other commands project onto a high-poly surface exactly as the bake does. It fails when high draws no triangle.
func NewHighPolyBVH(high *scenemodel.Built) (*BakeBVH, error) {
	bvh := buildHighPolyBVH(high, BakeIDMaterial, BakeMapSet{})
	if len(bvh.Tris) == 0 {
		return nil, errors.New("high-poly scene has no visible triangles")
	}
	return bvh, nil
}

// ProjectCage finds the high-poly point kiln bakemaps samples for the low-poly point posW whose smoothed outward direction is the unit vector dir: the cage ray starts cageOffset out along dir and travels inward up to maxRayDist past posW, taking the first front-facing hit, else any hit, else the closest high-poly point to posW. It reports whether the ray hit, and false for ok only when the BVH is empty.
func (b *BakeBVH) ProjectCage(posW, dir [3]float64, cageOffset, maxRayDist float64) (pos [3]float64, rayHit, ok bool) {
	rayOrig, rayDir, outwardDir, _, tMax := cageRayForSample(nil, 0, [3]int{}, [3]float64{}, posW, dir, cageOffset, maxRayDist, true)
	hit, rayHit, ok := b.projectCageRay(rayOrig, rayDir, outwardDir, tMax, posW)
	return hit.Pos, rayHit, ok
}

// ClosestPoint returns the high-poly point nearest p and its distance, and false when the BVH is empty.
func (b *BakeBVH) ClosestPoint(p [3]float64) ([3]float64, float64, bool) {
	hit, ok := b.closestPoint(p)
	return hit.Pos, hit.T, ok
}

// projectCageRay casts one cage ray for the low-poly point posW: the first hit on a triangle facing outwardDir along rayOrig + t*rayDir within tMax, any hit when none faces it, and the closest high-poly point to posW when the ray misses, which rayHit reports. ok is false only when nothing was found at all.
func (b *BakeBVH) projectCageRay(rayOrig, rayDir, outwardDir [3]float64, tMax float64, posW [3]float64) (hit scenecore1.BakeHit, rayHit, ok bool) {
	hit, ok = b.intersectRay(rayOrig, rayDir, 0, tMax, true, outwardDir)
	if !ok {
		hit, ok = b.intersectRay(rayOrig, rayDir, 0, tMax, false, outwardDir)
	}
	if ok {
		return hit, true, true
	}
	hit, ok = b.closestPoint(posW)
	return hit, false, ok
}
