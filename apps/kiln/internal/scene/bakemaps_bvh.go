package scene

import (
	"fmt"
	"image"
	"math"
	"sort"

	"github.com/nsgo-dev/game/pkg/ktx2"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// bakeTex holds a pre-extracted 8-bit image for fast, allocation-free sampling during baking, with what of its sampler the renderer reads it through: how coordinates outside [0, 1] wrap on each axis, and whether magnification reads the nearest texel.
type bakeTex struct {
	w, h         int
	pix          []uint8 // 4 bytes per pixel (NRGBA)
	addrU, addrV gpu.AddressMode
	nearest      bool
}

// newBakeTex extracts tex's pixels, decoding a KTX2 texture's base level with NSGo Game's ktx2 package. It returns nil without an error when tex carries no image, and nil with the decode error when its KTX2 data cannot be decoded.
func newBakeTex(tex *scenemodel.Texture) (*bakeTex, error) {
	if tex == nil {
		return nil, nil
	}
	img := tex.Image
	if img == nil && tex.KTX2 != nil {
		dec, err := ktx2.DecodeRGBA(tex.KTX2.Bytes, 0)
		if err != nil {
			return nil, err
		}
		img = dec
	}
	if img == nil {
		return nil, nil
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, nil
	}
	bt := &bakeTex{w: w, h: h, addrU: tex.Sampler.AddressU, addrV: tex.Sampler.AddressV, nearest: tex.Sampler.MagFilter == gpu.FilterNearest}
	if nrgba, ok := img.(*image.NRGBA); ok && b.Min.X == 0 && b.Min.Y == 0 && nrgba.Stride == w*4 {
		bt.pix = nrgba.Pix
		return bt, nil
	}
	pix := make([]uint8, w*h*4)
	for y := range h {
		for x := range w {
			r, g, bl, a := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
			o := (y*w + x) * 4
			if a == 0 {
				pix[o], pix[o+1], pix[o+2], pix[o+3] = 0, 0, 0, 0
			} else if a == 0xffff {
				pix[o], pix[o+1], pix[o+2], pix[o+3] = uint8(r>>8), uint8(g>>8), uint8(bl>>8), 255
			} else {
				// Un-premultiply to straight alpha for NRGBA consistency.
				pix[o] = uint8(min((r*0xffff/a)>>8, 255))
				pix[o+1] = uint8(min((g*0xffff/a)>>8, 255))
				pix[o+2] = uint8(min((bl*0xffff/a)>>8, 255))
				pix[o+3] = uint8(a >> 8)
			}
		}
	}
	bt.pix = pix
	return bt, nil
}

// texelIndex wraps texel index i on an axis n texels long by mode: repeating, mirroring every other repeat, or clamping to the edge texel.
func texelIndex(i, n int, mode gpu.AddressMode) int {
	switch mode {
	case gpu.AddressRepeat:
		i %= n
		if i < 0 {
			i += n
		}
	case gpu.AddressMirrorRepeat:
		i %= 2 * n
		if i < 0 {
			i += 2 * n
		}
		if i >= n {
			i = 2*n - 1 - i
		}
	default:
		i = min(max(i, 0), n-1)
	}
	return i
}

// sampleBilinear samples the texture at glTF UV (u, v) as its sampler does: wrapped by its address modes, reading the nearest texel when it magnifies by nearest and else blending the four nearest.
// If srgb is true, RGB channels are decoded from sRGB to linear.
func (t *bakeTex) sampleBilinear(u, v float64, srgb bool) [4]float64 {
	if t.addrU == gpu.AddressRepeat {
		u = u - math.Floor(u)
	}
	if t.addrV == gpu.AddressRepeat {
		v = v - math.Floor(v)
	}
	if t.nearest {
		return t.read(texelIndex(int(math.Floor(u*float64(t.w))), t.w, t.addrU), texelIndex(int(math.Floor(v*float64(t.h))), t.h, t.addrV), srgb)
	}
	fx := u*float64(t.w) - 0.5
	fy := v*float64(t.h) - 0.5
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	ix0, ix1 := texelIndex(x0, t.w, t.addrU), texelIndex(x0+1, t.w, t.addrU)
	iy0, iy1 := texelIndex(y0, t.h, t.addrV), texelIndex(y0+1, t.h, t.addrV)

	c00 := t.read(ix0, iy0, srgb)
	c10 := t.read(ix1, iy0, srgb)
	c01 := t.read(ix0, iy1, srgb)
	c11 := t.read(ix1, iy1, srgb)
	var out [4]float64
	w00 := (1 - tx) * (1 - ty)
	w10 := tx * (1 - ty)
	w01 := (1 - tx) * ty
	w11 := tx * ty
	for k := range 4 {
		out[k] = w00*c00[k] + w10*c10[k] + w01*c01[k] + w11*c11[k]
	}
	return out
}

// read returns texel (x, y), its RGB decoded from sRGB to linear when srgb is true.
func (t *bakeTex) read(x, y int, srgb bool) [4]float64 {
	o := (y*t.w + x) * 4
	r, g, b, a := t.pix[o], t.pix[o+1], t.pix[o+2], t.pix[o+3]
	if srgb {
		return [4]float64{
			float64(srgbByteToLinear(r)),
			float64(srgbByteToLinear(g)),
			float64(srgbByteToLinear(b)),
			float64(a) / 255.0,
		}
	}
	return [4]float64{
		float64(r) / 255.0,
		float64(g) / 255.0,
		float64(b) / 255.0,
		float64(a) / 255.0,
	}
}

// bakeCoord is where a hit reads its material's textures: one UV, or for a triplanar material the three box-projection UVs and their blend weights.
type bakeCoord struct {
	uv        [2]float64
	triplanar bool
	uvs       [3][2]float64
	w         [3]float64
	localN    [3]float64 // unit object-space normal of a triplanar hit
}

// sample reads t at c, blending the three projections of a triplanar coordinate by their weights.
func (t *bakeTex) sample(c *bakeCoord, srgb bool) [4]float64 {
	if !c.triplanar {
		return t.sampleBilinear(c.uv[0], c.uv[1], srgb)
	}
	var out [4]float64
	for k := range 3 {
		if c.w[k] == 0 {
			continue
		}
		s := t.sampleBilinear(c.uvs[k][0], c.uvs[k][1], srgb)
		for ch := range 4 {
			out[ch] += c.w[k] * s[ch]
		}
	}
	return out
}

// bakeMaterial stores high-poly material properties needed for per-hit PBR transfer.
type bakeMaterial struct {
	baseColor            [3]float64
	alpha                float64
	roughness            float64
	metallic             float64
	emissive             [3]float64
	normalScale          float64
	occlusionStrength    float64
	baseColorTex         *bakeTex
	metallicRoughnessTex *bakeTex
	roughnessTex         *bakeTex
	normalTex            *bakeTex
	emissiveTex          *bakeTex
	occlusionTex         *bakeTex
	uvScale              [2]float64
	uvOffset             [2]float64
	flipsU, flipsV       bool
	triplanar            bool
	alphaMode            render3d.AlphaMode
	alphaCutoff          float64
	alphaHash            bool
	doubleSided          bool
}

func (m *bakeMaterial) transformUV(u, v float64) (float64, float64) {
	return u*m.uvScale[0] + m.uvOffset[0], v*m.uvScale[1] + m.uvOffset[1]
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
func (m *bakeMaterial) triplanarCoord(p, n [3]float64) bakeCoord {
	ln := [3]float64{0, 1, 0}
	if l2 := dot3(n, n); l2 > 1e-12 && l2 < 1e30 {
		ln = scale3(n, 1/math.Sqrt(l2))
	}
	tw := render3d.EvaluateTerrainTriplanarWeights(math3d.Vec3{X: float32(ln[0]), Y: float32(ln[1]), Z: float32(ln[2])}, render3d.DefaultTerrainTriplanarSharp)
	c := bakeCoord{triplanar: true, w: [3]float64{float64(tw.X), float64(tw.Y), float64(tw.Z)}, localN: ln}
	c.uvs[0][0], c.uvs[0][1] = m.transformUV(p[2], -p[1])
	c.uvs[1][0], c.uvs[1][1] = m.transformUV(p[0], p[2])
	c.uvs[2][0], c.uvs[2][1] = m.transformUV(p[0], -p[1])
	return c
}

// triplanarNormal returns the object-space normal a triplanar normal map gives at c, as render3d's normal-mapped shader builds it: each projection's tangent-space normal Whiteout-blended with the object-space normal and weighted like the color projections.
func (m *bakeMaterial) triplanarNormal(c *bakeCoord) [3]float64 {
	ln := c.localN
	uSign, vSign := 1.0, 1.0
	if m.flipsU {
		uSign = -1
	}
	if m.flipsV {
		vSign = -1
	}
	tangentNormal := func(uv [2]float64) [3]float64 {
		s := m.normalTex.sampleBilinear(uv[0], uv[1], false)
		return [3]float64{(s[0]*2 - 1) * m.normalScale, (s[1]*2 - 1) * m.normalScale, s[2]*2 - 1}
	}
	tx, ty, tz := tangentNormal(c.uvs[0]), tangentNormal(c.uvs[1]), tangentNormal(c.uvs[2])
	nx := [3]float64{tx[2] * ln[0], ln[1] + tx[1]*vSign, ln[2] + tx[0]*uSign}
	ny := [3]float64{ln[0] + ty[0]*uSign, ty[2] * ln[1], ln[2] - ty[1]*vSign}
	nz := [3]float64{ln[0] + tz[0]*uSign, ln[1] + tz[1]*vSign, tz[2] * ln[2]}
	w := c.w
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

// bakeTri is one high-poly triangle in world space.
type bakeTri struct {
	v0, v1, v2    [3]float64
	e1, e2        [3]float64
	fn            [3]float64 // unit geometric face normal
	n0, n1, n2    [3]float64 // unit interpolated shading normals
	c0, c1, c2    [3]float64 // linear vertex colors (when hasColor)
	ca            [3]float64 // vertex color alpha per corner (when hasColor)
	uv0, uv1, uv2 [2]float64
	curv          [3]float64 // precomputed signed curvature per corner in [-1, 1]
	matIdx        int
	extra         int // index into bakeBVH.extras, or -1
	hasColor      bool
	hasUV         bool
	minB, maxB    [3]float64
	centroid      [3]float64
}

// bakeBVHNode is a node in the binary triangle BVH.
// When count > 0, the node is a leaf indexing triIndices[start : start+count].
// Otherwise, left = start and right = start + 1 (or rightIdx).
type bakeBVHNode struct {
	minB, maxB [3]float64
	left       int // left child index (internal) or start in triIndices (leaf)
	right      int // right child index (internal)
	count      int // >0 for leaf, 0 for internal
}

// bakeBVH accelerates ray intersection, occlusion queries, and closest-point fallback over high-poly triangles.
type bakeBVH struct {
	tris       []bakeTri
	mats       []bakeMaterial
	extras     []bakeTriExtra
	nodes      []bakeBVHNode
	triIndices []int
	minB, maxB [3]float64
	diag       float64
	// diags lists the high-poly inputs the bake cannot carry, one diagnostic per object and finding.
	diags []diag.Diagnostic
}

// bakeHit is a ray or closest-point hit on a high-poly triangle.
type bakeHit struct {
	triIdx int
	t      float64    // ray distance (or Euclidean distance for closestPoint)
	u, v   float64    // barycentric coords: p = (1-u-v)*v0 + u*v1 + v*v2
	pos    [3]float64 // hit point in world space
}

// bakePlacement maps the vertices of one part to world space at rest, as the renderer draws them: a glTF-skinned part through its joints' blended rest matrices (glTF ignores a skinned mesh node's own transform), an envelope (WorldSpace) skin's vertices as they are, and a rigid part through its node's world matrix.
type bakePlacement struct {
	world  math3d.Mat4
	perVtx []math3d.Mat4 // one rest matrix per vertex of a glTF-skinned part, else nil
}

func newBakePlacement(d *scenemodel.Drawable, p *scenemodel.Part, jms map[*scenemodel.Skin][]math3d.Mat4) bakePlacement {
	if !partSkinned(d, p) || !skinLengthsMatch(p) || len(d.Skin.Joints) == 0 {
		return bakePlacement{world: d.Node.WorldMatrix()}
	}
	if d.Skin.WorldSpace {
		return bakePlacement{world: math3d.Mat4Identity()}
	}
	jm, ok := jms[d.Skin]
	if !ok {
		jm = skinRestJointMatrices(d.Skin)
		jms[d.Skin] = jm
	}
	return bakePlacement{perVtx: partRestMatrices(d, p, jm)}
}

// at returns the matrix that places vertex i.
func (pl *bakePlacement) at(i int) math3d.Mat4 {
	if pl.perVtx != nil {
		return pl.perVtx[i]
	}
	return pl.world
}

// bakeMaterialOf converts the material of part p of object to the bake's form, decoding its textures through getTex, and appends to diags one warning per input the bake cannot carry.
func bakeMaterialOf(object string, p *scenemodel.Part, getTex func(object, slot string, t *scenemodel.Texture) *bakeTex, diags *[]diag.Diagnostic) bakeMaterial {
	mat := &p.Material
	uvt := mat.UVTransform.Normalized()
	bm := bakeMaterial{
		baseColor:            [3]float64{float64(mat.BaseColor.X), float64(mat.BaseColor.Y), float64(mat.BaseColor.Z)},
		alpha:                clampF64(float64(mat.BaseColor.W), 0, 1),
		roughness:            clampF64(float64(mat.Roughness), 0, 1),
		metallic:             clampF64(float64(mat.Metallic), 0, 1),
		emissive:             [3]float64{max(float64(mat.Emissive.X), 0), max(float64(mat.Emissive.Y), 0), max(float64(mat.Emissive.Z), 0)},
		normalScale:          float64(mat.NormalScale),
		occlusionStrength:    clampF64(float64(mat.OcclusionStrength), 0, 1),
		baseColorTex:         getTex(object, "base color", mat.BaseColorTexture),
		metallicRoughnessTex: getTex(object, "metallic-roughness", mat.MetallicRoughnessTexture),
		roughnessTex:         getTex(object, "roughness", mat.RoughnessTexture),
		normalTex:            getTex(object, "normal", mat.NormalTexture),
		emissiveTex:          getTex(object, "emissive", mat.EmissiveTexture),
		occlusionTex:         getTex(object, "occlusion", mat.OcclusionTexture),
		uvScale:              [2]float64{float64(uvt.Scale[0]), float64(uvt.Scale[1])},
		uvOffset:             [2]float64{float64(uvt.Offset[0]), float64(uvt.Offset[1])},
		flipsU:               uvt.Scale[0] < 0,
		flipsV:               uvt.Scale[1] < 0,
		triplanar:            mat.Triplanar,
		alphaMode:            mat.AlphaMode,
		alphaCutoff:          float64(mat.AlphaCutoff),
		alphaHash:            mat.AlphaHash,
		doubleSided:          mat.DoubleSided,
	}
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
	if mat.Transmission > 0 || mat.TransmissionTexture != nil {
		ignored("transmission", lowMaterialFix)
	}
	if mat.IOR != 0 && mat.IOR != render3d.DefaultMaterialIOR {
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

// buildHighPolyBVH extracts all visible triangles from high in world space at rest, precomputes
// vertex dihedral curvature, and constructs a deterministic binary BVH.
func buildHighPolyBVH(high *scenemodel.Built) *bakeBVH {
	bvh := &bakeBVH{
		minB: [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)},
		maxB: [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)},
	}
	if high == nil {
		return bvh
	}
	texCache := map[*scenemodel.Texture]*bakeTex{}
	reported := map[string]bool{}
	getTex := func(object, slot string, t *scenemodel.Texture) *bakeTex {
		if t == nil {
			return nil
		}
		if bt, ok := texCache[t]; ok {
			return bt
		}
		bt, err := newBakeTex(t)
		texCache[t] = bt
		if err != nil {
			key := object + "\x00" + t.Name
			if !reported[key] {
				reported[key] = true
				bvh.diags = append(bvh.diags, diag.Diagnostic{
					Severity: diag.Warning,
					Code:     diag.CodeBakeInputIgnored,
					Stage:    diag.StageBake,
					Object:   object,
					Message:  fmt.Sprintf("the %s texture %q is KTX2 data whose base level cannot be decoded (%v), so the bake uses the material's factor without it", slot, t.Name, err),
					Fix:      "convert the texture to PNG, or to KTX2 in a format NSGo Game's ktx2 package decodes (RGBA8, BC1/3/7, ETC2, ASTC 4x4, UASTC or ETC1S)",
				})
			}
		}
		return bt
	}
	matDiags := map[string]bool{}
	jms := map[*scenemodel.Skin][]math3d.Mat4{}

	for _, d := range high.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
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
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Mesh
			nVerts := len(m.Positions)
			if nVerts == 0 {
				continue
			}
			var pDiags []diag.Diagnostic
			bm := bakeMaterialOf(d.Object, p, getTex, &pDiags)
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

			// A normal map read through UVs needs the renderer's tangents: Build gives normal-mapped parts with UVs one per vertex, and a part without them gets them generated as Build would.
			tangents := m.Tangents
			if normalMapped && len(tangents) != nVerts {
				gen := render3d.Mesh{Positions: m.Positions, Normals: m.Normals, UVs: m.UVs, Indices: m.Indices}
				if err := gen.GenerateTangents(); err == nil && len(gen.Tangents) == nVerts {
					tangents = gen.Tangents
				} else {
					normalMapped = false
				}
			}

			// Place positions, normals and tangents in world space at rest.
			pl := newBakePlacement(d, p, jms)
			var nMatShared [9]float64
			var hasNMatShared bool
			if pl.perVtx == nil {
				nMatShared, hasNMatShared = worldNormalMatrix(pl.world)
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
				mi := pl.at(i)
				wp := mi.TransformPoint(vp)
				wPos[i] = [3]float64{float64(wp.X), float64(wp.Y), float64(wp.Z)}
				nMat, hasNMat := nMatShared, hasNMatShared
				if pl.perVtx != nil {
					nMat, hasNMat = worldNormalMatrix(mi)
				}
				if hasNorm {
					n := [3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)}
					if hasNMat {
						n = mulMat3Vec(nMat, n)
					}
					wNrm[i] = unit3(n)
				}
				if normalMapped {
					// As render3d's tracer takes tangents to world space: the direction through the linear part (with U flipped by a negative UV scale), the handedness flipped by a mirroring matrix and by each flipped UV axis.
					t := tangents[i]
					sign := 1.0
					if mat4LinearDet(mi) < 0 {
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
					td := mulLinearMat4Vec(mi, [3]float64{uSign * float64(t.X), uSign * float64(t.Y), uSign * float64(t.Z)})
					wTan[i] = [4]float64{td[0], td[1], td[2], sign * float64(t.W)}
				}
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
				e1 := sub3(v1, v0)
				e2 := sub3(v2, v0)
				cr := cross3(e1, e2)
				area2 := math.Sqrt(dot3(cr, cr))
				if area2 < 1e-18 {
					continue
				}
				fn := scale3(cr, 1.0/area2)

				var n0, n1, n2 [3]float64
				if hasNorm {
					n0, n1, n2 = wNrm[idx[0]], wNrm[idx[1]], wNrm[idx[2]]
					if dot3(n0, n0) < 1e-12 {
						n0 = fn
					}
					if dot3(n1, n1) < 1e-12 {
						n1 = fn
					}
					if dot3(n2, n2) < 1e-12 {
						n2 = fn
					}
				} else {
					n0, n1, n2 = fn, fn, fn
				}

				tri := bakeTri{
					v0: v0, v1: v1, v2: v2,
					e1: e1, e2: e2,
					fn: fn,
					n0: n0, n1: n1, n2: n2,
					matIdx: matIdx,
					extra:  -1,
					hasUV:  hasUV,
					minB: [3]float64{
						min(v0[0], v1[0], v2[0]),
						min(v0[1], v1[1], v2[1]),
						min(v0[2], v1[2], v2[2]),
					},
					maxB: [3]float64{
						max(v0[0], v1[0], v2[0]),
						max(v0[1], v1[1], v2[1]),
						max(v0[2], v1[2], v2[2]),
					},
					centroid: [3]float64{
						(v0[0] + v1[0] + v2[0]) / 3.0,
						(v0[1] + v1[1] + v2[1]) / 3.0,
						(v0[2] + v1[2] + v2[2]) / 3.0,
					},
				}
				if hasUV {
					tri.uv0 = [2]float64{float64(m.UVs[idx[0]].X), float64(m.UVs[idx[0]].Y)}
					tri.uv1 = [2]float64{float64(m.UVs[idx[1]].X), float64(m.UVs[idx[1]].Y)}
					tri.uv2 = [2]float64{float64(m.UVs[idx[2]].X), float64(m.UVs[idx[2]].Y)}
				}
				if hasVCol {
					tri.hasColor = true
					c0, c1, c2 := p.VertexColors[idx[0]], p.VertexColors[idx[1]], p.VertexColors[idx[2]]
					tri.c0 = [3]float64{float64(c0.X), float64(c0.Y), float64(c0.Z)}
					tri.c1 = [3]float64{float64(c1.X), float64(c1.Y), float64(c1.Z)}
					tri.c2 = [3]float64{float64(c2.X), float64(c2.Y), float64(c2.Z)}
					tri.ca = [3]float64{float64(c0.W), float64(c1.W), float64(c2.W)}
				} else if hasMCol {
					tri.hasColor = true
					dec := func(c uint32) [3]float64 {
						return [3]float64{
							float64(srgbByteToLinear(uint8((c >> 24) & 0xFF))),
							float64(srgbByteToLinear(uint8((c >> 16) & 0xFF))),
							float64(srgbByteToLinear(uint8((c >> 8) & 0xFF))),
						}
					}
					tri.c0 = dec(uint32(m.Colors[idx[0]]))
					tri.c1 = dec(uint32(m.Colors[idx[1]]))
					tri.c2 = dec(uint32(m.Colors[idx[2]]))
					tri.ca = [3]float64{float64(uint32(m.Colors[idx[0]])&0xFF) / 255, float64(uint32(m.Colors[idx[1]])&0xFF) / 255, float64(uint32(m.Colors[idx[2]])&0xFF) / 255}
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
								return cross3(sub3(lpos(idx[1]), lpos(idx[0])), sub3(lpos(idx[2]), lpos(idx[0])))
							}
							q := m.Normals[i]
							return [3]float64{float64(q.X), float64(q.Y), float64(q.Z)}
						}
						ex.lp0, ex.lp1, ex.lp2 = lpos(idx[0]), lpos(idx[1]), lpos(idx[2])
						ex.ln0, ex.ln1, ex.ln2 = lnrm(idx[0]), lnrm(idx[1]), lnrm(idx[2])
						nm, ok := nMatShared, hasNMatShared
						if pl.perVtx != nil {
							nm, ok = worldNormalMatrix(pl.at(idx[0]))
						}
						if !ok {
							nm = [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}
						}
						ex.nMat = nm
					}
					tri.extra = len(bvh.extras)
					bvh.extras = append(bvh.extras, ex)
				}

				for k := range 3 {
					if tri.minB[k] < bvh.minB[k] {
						bvh.minB[k] = tri.minB[k]
					}
					if tri.maxB[k] > bvh.maxB[k] {
						bvh.maxB[k] = tri.maxB[k]
					}
				}
				bvh.tris = append(bvh.tris, tri)
			}
		}
	}

	if len(bvh.tris) == 0 {
		bvh.minB = [3]float64{}
		bvh.maxB = [3]float64{}
		return bvh
	}
	ext := sub3(bvh.maxB, bvh.minB)
	bvh.diag = math.Sqrt(dot3(ext, ext))

	computeHighPolyCurvature(bvh.tris, bvh.diag)

	bvh.triIndices = make([]int, len(bvh.tris))
	for i := range bvh.triIndices {
		bvh.triIndices[i] = i
	}
	bvh.nodes = make([]bakeBVHNode, 0, len(bvh.tris)*2)
	bvh.buildNode(0, len(bvh.triIndices))
	return bvh
}

// bakeHitSample is what a hit on a high-poly triangle reads from its material.
type bakeHitSample struct {
	base     [3]float64 // linear base color
	alpha    float64
	rough    float64
	metal    float64
	emissive [3]float64 // linear emitted light, strength included
	occl     float64    // the material's occlusion map, 1 where it has none
	normal   [3]float64 // world shading normal, perturbed by the normal map
}

// shade reads tri's material at barycentrics (w0, u, v), where nh is the interpolated world shading normal.
func (b *bakeBVH) shade(tri *bakeTri, w0, u, v float64, nh [3]float64) bakeHitSample {
	mat := &b.mats[tri.matIdx]
	var ex *bakeTriExtra
	if tri.extra >= 0 {
		ex = &b.extras[tri.extra]
	}
	var c bakeCoord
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
		hu := w0*tri.uv0[0] + u*tri.uv1[0] + v*tri.uv2[0]
		hv := w0*tri.uv0[1] + u*tri.uv1[1] + v*tri.uv2[1]
		c.uv[0], c.uv[1] = mat.transformUV(hu, hv)
		hasCoord = true
	}

	s := bakeHitSample{
		base:     mat.baseColor,
		alpha:    mat.alpha,
		rough:    mat.roughness,
		metal:    mat.metallic,
		emissive: mat.emissive,
		occl:     1,
		normal:   nh,
	}
	if hasCoord {
		if mat.baseColorTex != nil {
			t := mat.baseColorTex.sample(&c, true)
			s.base[0] *= t[0]
			s.base[1] *= t[1]
			s.base[2] *= t[2]
			s.alpha *= t[3]
		}
		if mat.metallicRoughnessTex != nil {
			t := mat.metallicRoughnessTex.sample(&c, false)
			s.rough *= t[1] // G = roughness
			s.metal *= t[2] // B = metallic
		} else if mat.roughnessTex != nil {
			t := mat.roughnessTex.sample(&c, false)
			s.rough *= t[1]
		}
		if mat.emissiveTex != nil && mat.hasEmissive() {
			t := mat.emissiveTex.sample(&c, true)
			s.emissive[0] *= t[0]
			s.emissive[1] *= t[1]
			s.emissive[2] *= t[2]
		}
		if mat.occlusionTex != nil && mat.occlusionStrength > 0 {
			t := mat.occlusionTex.sample(&c, false)
			s.occl = 1 + mat.occlusionStrength*(t[0]-1)
		}
		if mat.normalTex != nil && ex != nil {
			if mat.triplanar {
				if o := mat.triplanarNormal(&c); dot3(o, o) > 1e-12 {
					s.normal = unit3(mulMat3Vec(ex.nMat, o))
				}
			} else {
				s.normal = perturbBakeNormal(mat, ex, &c, nh, w0, u, v)
			}
		}
	}
	if tri.hasColor {
		s.base[0] *= w0*tri.c0[0] + u*tri.c1[0] + v*tri.c2[0]
		s.base[1] *= w0*tri.c0[1] + u*tri.c1[1] + v*tri.c2[1]
		s.base[2] *= w0*tri.c0[2] + u*tri.c1[2] + v*tri.c2[2]
		s.alpha *= w0*tri.ca[0] + u*tri.ca[1] + v*tri.ca[2]
	}
	for k := range 3 {
		s.base[k] = clampF64(s.base[k], 0, 1)
	}
	s.alpha = clampF64(s.alpha, 0, 1)
	s.rough = clampF64(s.rough, 0, 1)
	s.metal = clampF64(s.metal, 0, 1)
	s.occl = clampF64(s.occl, 0, 1)
	return s
}

// perturbBakeNormal bends the world shading normal nh by mat's tangent-space normal map at c, as render3d's normal-mapped shader does: the interpolated tangent made orthogonal to nh, the bitangent cross(nh, t) signed by the tangent's W, and the map's X and Y scaled by the normal scale.
func perturbBakeNormal(mat *bakeMaterial, ex *bakeTriExtra, c *bakeCoord, nh [3]float64, w0, u, v float64) [3]float64 {
	t := [3]float64{
		w0*ex.t0[0] + u*ex.t1[0] + v*ex.t2[0],
		w0*ex.t0[1] + u*ex.t1[1] + v*ex.t2[1],
		w0*ex.t0[2] + u*ex.t1[2] + v*ex.t2[2],
	}
	tw := w0*ex.t0[3] + u*ex.t1[3] + v*ex.t2[3]
	t = sub3(t, scale3(nh, dot3(nh, t)))
	if dot3(t, t) <= 1e-12 {
		return nh
	}
	t = unit3(t)
	bt := cross3(nh, t)
	if tw < 0 {
		bt = scale3(bt, -1)
	}
	sm := mat.normalTex.sampleBilinear(c.uv[0], c.uv[1], false)
	x := (sm[0]*2 - 1) * mat.normalScale
	y := (sm[1]*2 - 1) * mat.normalScale
	z := sm[2]*2 - 1
	p := [3]float64{
		t[0]*x + bt[0]*y + nh[0]*z,
		t[1]*x + bt[1]*y + nh[1]*z,
		t[2]*x + bt[2]*y + nh[2]*z,
	}
	if dot3(p, p) <= 1e-12 {
		return nh
	}
	return unit3(p)
}

// computeHighPolyCurvature computes per-welded-vertex signed curvature in [-1, 1] from edge dihedral angles.
// Positive values correspond to convex ridges/bevels, 0 to flat surfaces, and negative values to concave crevices.
func computeHighPolyCurvature(tris []bakeTri, diag float64) {
	if len(tris) == 0 {
		return
	}
	scale := 1e5 / max(diag, 1e-6)
	type vKey [3]int64
	keyOf := func(p [3]float64) vKey {
		return vKey{
			int64(math.Round(p[0] * scale)),
			int64(math.Round(p[1] * scale)),
			int64(math.Round(p[2] * scale)),
		}
	}

	weldMap := make(map[vKey]int, len(tris))
	triVerts := make([][3]int, len(tris))
	for ti := range tris {
		vs := [3][3]float64{tris[ti].v0, tris[ti].v1, tris[ti].v2}
		for k := range 3 {
			key := keyOf(vs[k])
			id, ok := weldMap[key]
			if !ok {
				id = len(weldMap)
				weldMap[key] = id
			}
			triVerts[ti][k] = id
		}
	}

	nWelded := len(weldMap)
	type edgeKey struct{ a, b int }
	type halfEdge struct {
		tri int
		u   int // start welded vertex in tri's winding
		v   int // end welded vertex in tri's winding
		pU  [3]float64
		pV  [3]float64
	}
	edges := make(map[edgeKey][]halfEdge, len(tris)*2)
	for ti := range tris {
		vs := [3][3]float64{tris[ti].v0, tris[ti].v1, tris[ti].v2}
		ids := triVerts[ti]
		for k := range 3 {
			u, v := ids[k], ids[(k+1)%3]
			if u == v {
				continue
			}
			ek := edgeKey{min(u, v), max(u, v)}
			edges[ek] = append(edges[ek], halfEdge{tri: ti, u: u, v: v, pU: vs[k], pV: vs[(k+1)%3]})
		}
	}

	curvSum := make([]float64, nWelded)
	weightSum := make([]float64, nWelded)

	for _, hes := range edges {
		if len(hes) != 2 {
			continue
		}
		h0, h1 := hes[0], hes[1]
		eVec := sub3(h0.pV, h0.pU)
		eLen := math.Sqrt(dot3(eVec, eVec))
		if eLen < 1e-12 {
			continue
		}
		eDir := scale3(eVec, 1.0/eLen)
		n0 := tris[h0.tri].fn
		n1 := tris[h1.tri].fn
		sinA := dot3(cross3(n0, n1), eDir)
		cosA := dot3(n0, n1)
		theta := math.Atan2(sinA, cosA)

		curvSum[h0.u] += theta * eLen
		weightSum[h0.u] += eLen
		curvSum[h0.v] += theta * eLen
		weightSum[h0.v] += eLen
	}

	vCurv := make([]float64, nWelded)
	for i := range nWelded {
		if weightSum[i] > 1e-12 {
			avgAngle := curvSum[i] / weightSum[i]
			vCurv[i] = math.Tanh(avgAngle * 2.0)
		}
	}
	for ti := range tris {
		ids := triVerts[ti]
		tris[ti].curv = [3]float64{vCurv[ids[0]], vCurv[ids[1]], vCurv[ids[2]]}
	}
}

const bvhLeafSize = 4

func (b *bakeBVH) buildNode(start, end int) int {
	nodeIdx := len(b.nodes)
	b.nodes = append(b.nodes, bakeBVHNode{})

	minB := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	maxB := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	cMin := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	cMax := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}

	for i := start; i < end; i++ {
		tr := &b.tris[b.triIndices[i]]
		for k := range 3 {
			if tr.minB[k] < minB[k] {
				minB[k] = tr.minB[k]
			}
			if tr.maxB[k] > maxB[k] {
				maxB[k] = tr.maxB[k]
			}
			if tr.centroid[k] < cMin[k] {
				cMin[k] = tr.centroid[k]
			}
			if tr.centroid[k] > cMax[k] {
				cMax[k] = tr.centroid[k]
			}
		}
	}

	count := end - start
	if count <= bvhLeafSize {
		b.nodes[nodeIdx] = bakeBVHNode{minB: minB, maxB: maxB, left: start, count: count}
		return nodeIdx
	}

	// Pick longest centroid extent axis.
	axis := 0
	ext := cMax[0] - cMin[0]
	if e := cMax[1] - cMin[1]; e > ext {
		axis, ext = 1, e
	}
	if e := cMax[2] - cMin[2]; e > ext {
		axis, ext = 2, e
	}

	mid := start + count/2
	if ext > 1e-12 {
		pivot := 0.5 * (cMin[axis] + cMax[axis])
		i, j := start, end-1
		for i <= j {
			for i <= j && b.tris[b.triIndices[i]].centroid[axis] < pivot {
				i++
			}
			for i <= j && b.tris[b.triIndices[j]].centroid[axis] >= pivot {
				j--
			}
			if i < j {
				b.triIndices[i], b.triIndices[j] = b.triIndices[j], b.triIndices[i]
				i++
				j--
			}
		}
		if i > start && i < end {
			mid = i
		} else {
			sub := b.triIndices[start:end]
			sort.Slice(sub, func(a, c int) bool {
				ca, cc := b.tris[sub[a]].centroid[axis], b.tris[sub[c]].centroid[axis]
				if ca != cc {
					return ca < cc
				}
				return sub[a] < sub[c]
			})
		}
	}

	leftIdx := b.buildNode(start, mid)
	rightIdx := b.buildNode(mid, end)
	b.nodes[nodeIdx] = bakeBVHNode{minB: minB, maxB: maxB, left: leftIdx, right: rightIdx}
	return nodeIdx
}

func rayAABB(orig, invDir [3]float64, minB, maxB [3]float64, tMin, tMax float64) (float64, bool) {
	for k := range 3 {
		t0 := (minB[k] - orig[k]) * invDir[k]
		t1 := (maxB[k] - orig[k]) * invDir[k]
		if t0 > t1 {
			t0, t1 = t1, t0
		}
		if t0 > tMin {
			tMin = t0
		}
		if t1 < tMax {
			tMax = t1
		}
		if tMax < tMin {
			return 0, false
		}
	}
	return tMin, true
}

func rayTriIntersect(orig, dir [3]float64, tri *bakeTri, tMin, tMax float64) (t, u, v float64, ok bool) {
	const eps = 1e-12
	pvec := cross3(dir, tri.e2)
	det := dot3(tri.e1, pvec)
	if math.Abs(det) < eps {
		return 0, 0, 0, false
	}
	invDet := 1.0 / det
	tvec := sub3(orig, tri.v0)
	u = dot3(tvec, pvec) * invDet
	if u < -1e-7 || u > 1.0+1e-7 {
		return 0, 0, 0, false
	}
	qvec := cross3(tvec, tri.e1)
	v = dot3(dir, qvec) * invDet
	if v < -1e-7 || u+v > 1.0+1e-7 {
		return 0, 0, 0, false
	}
	t = dot3(tri.e2, qvec) * invDet
	if t < tMin || t > tMax {
		return 0, 0, 0, false
	}
	// Clamp tiny barycentric slop into [0, 1].
	u = clampF64(u, 0, 1)
	v = clampF64(v, 0, 1-u)
	return t, u, v, true
}

func safeInvDir(dir [3]float64) [3]float64 {
	var inv [3]float64
	for k := range 3 {
		if math.Abs(dir[k]) < 1e-30 {
			inv[k] = math.Copysign(1e30, dir[k])
		} else {
			inv[k] = 1.0 / dir[k]
		}
	}
	return inv
}

// intersectRay finds the closest hit along ray orig + t*dir in [tMin, tMax].
// When frontOnly is true, only triangles with dot(tri.fn, refDir) >= -0.05 are accepted.
func (b *bakeBVH) intersectRay(orig, dir [3]float64, tMin, tMax float64, frontOnly bool, refDir [3]float64) (bakeHit, bool) {
	if len(b.nodes) == 0 {
		return bakeHit{}, false
	}
	invDir := safeInvDir(dir)
	var best bakeHit
	best.t = tMax
	found := false

	var stack [64]int
	sp := 0
	if _, ok := rayAABB(orig, invDir, b.nodes[0].minB, b.nodes[0].maxB, tMin, best.t); ok {
		stack[sp] = 0
		sp++
	}
	for sp > 0 {
		sp--
		node := &b.nodes[stack[sp]]
		if node.count > 0 {
			for i := node.left; i < node.left+node.count; i++ {
				ti := b.triIndices[i]
				tri := &b.tris[ti]
				if frontOnly && dot3(tri.fn, refDir) < -0.05 {
					continue
				}
				t, u, v, ok := rayTriIntersect(orig, dir, tri, tMin, best.t)
				if !ok {
					continue
				}
				if !found || t < best.t || (t == best.t && ti < best.triIdx) {
					found = true
					best = bakeHit{
						triIdx: ti,
						t:      t,
						u:      u,
						v:      v,
						pos:    [3]float64{orig[0] + t*dir[0], orig[1] + t*dir[1], orig[2] + t*dir[2]},
					}
				}
			}
			continue
		}
		tl, okL := rayAABB(orig, invDir, b.nodes[node.left].minB, b.nodes[node.left].maxB, tMin, best.t)
		tr, okR := rayAABB(orig, invDir, b.nodes[node.right].minB, b.nodes[node.right].maxB, tMin, best.t)
		if okL && okR {
			if tl < tr {
				stack[sp] = node.right
				sp++
				stack[sp] = node.left
				sp++
			} else {
				stack[sp] = node.left
				sp++
				stack[sp] = node.right
				sp++
			}
		} else if okL {
			stack[sp] = node.left
			sp++
		} else if okR {
			stack[sp] = node.right
			sp++
		}
	}
	return best, found
}

// anyHit reports whether any triangle intersects ray orig + t*dir in [tMin, tMax].
func (b *bakeBVH) anyHit(orig, dir [3]float64, tMin, tMax float64) bool {
	if len(b.nodes) == 0 {
		return false
	}
	invDir := safeInvDir(dir)
	var stack [64]int
	sp := 0
	if _, ok := rayAABB(orig, invDir, b.nodes[0].minB, b.nodes[0].maxB, tMin, tMax); ok {
		stack[sp] = 0
		sp++
	}
	for sp > 0 {
		sp--
		node := &b.nodes[stack[sp]]
		if node.count > 0 {
			for i := node.left; i < node.left+node.count; i++ {
				tri := &b.tris[b.triIndices[i]]
				if _, _, _, ok := rayTriIntersect(orig, dir, tri, tMin, tMax); ok {
					return true
				}
			}
			continue
		}
		if _, ok := rayAABB(orig, invDir, b.nodes[node.left].minB, b.nodes[node.left].maxB, tMin, tMax); ok {
			stack[sp] = node.left
			sp++
		}
		if _, ok := rayAABB(orig, invDir, b.nodes[node.right].minB, b.nodes[node.right].maxB, tMin, tMax); ok {
			stack[sp] = node.right
			sp++
		}
	}
	return false
}

func pointAABBDistSq(p, minB, maxB [3]float64) float64 {
	var d2 float64
	for k := range 3 {
		if p[k] < minB[k] {
			d := minB[k] - p[k]
			d2 += d * d
		} else if p[k] > maxB[k] {
			d := p[k] - maxB[k]
			d2 += d * d
		}
	}
	return d2
}

// closestPointOnTri returns the closest point on triangle (a, b, c) to p and its barycentric (u, v) where q = (1-u-v)*a + u*b + v*c.
func closestPointOnTri(p, a, b, c [3]float64) (q [3]float64, u, v float64) {
	ab := sub3(b, a)
	ac := sub3(c, a)
	ap := sub3(p, a)
	d1 := dot3(ab, ap)
	d2 := dot3(ac, ap)
	if d1 <= 0 && d2 <= 0 {
		return a, 0, 0
	}
	bp := sub3(p, b)
	d3 := dot3(ab, bp)
	d4 := dot3(ac, bp)
	if d3 >= 0 && d4 <= d3 {
		return b, 1, 0
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		w := d1 / (d1 - d3)
		return [3]float64{a[0] + w*ab[0], a[1] + w*ab[1], a[2] + w*ab[2]}, w, 0
	}
	cp := sub3(p, c)
	d5 := dot3(ab, cp)
	d6 := dot3(ac, cp)
	if d6 >= 0 && d5 <= d6 {
		return c, 0, 1
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		w := d2 / (d2 - d6)
		return [3]float64{a[0] + w*ac[0], a[1] + w*ac[1], a[2] + w*ac[2]}, 0, w
	}
	va := d3*d6 - d5*d4
	if va <= 0 && (d4-d3) >= 0 && (d5-d6) >= 0 {
		w := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		bc := sub3(c, b)
		return [3]float64{b[0] + w*bc[0], b[1] + w*bc[1], b[2] + w*bc[2]}, 1 - w, w
	}
	denom := 1.0 / (va + vb + vc)
	u = vb * denom
	v = vc * denom
	q = [3]float64{
		a[0] + u*ab[0] + v*ac[0],
		a[1] + u*ab[1] + v*ac[1],
		a[2] + u*ab[2] + v*ac[2],
	}
	return q, u, v
}

// closestPoint returns the closest point on any high-poly triangle to p.
func (b *bakeBVH) closestPoint(p [3]float64) (bakeHit, bool) {
	if len(b.nodes) == 0 {
		return bakeHit{}, false
	}
	bestD2 := math.Inf(1)
	var best bakeHit
	found := false

	type stackItem struct {
		idx int
		d2  float64
	}
	var stack [64]stackItem
	sp := 0
	stack[sp] = stackItem{idx: 0, d2: pointAABBDistSq(p, b.nodes[0].minB, b.nodes[0].maxB)}
	sp++

	for sp > 0 {
		sp--
		item := stack[sp]
		if item.d2 > bestD2 {
			continue
		}
		node := &b.nodes[item.idx]
		if node.count > 0 {
			for i := node.left; i < node.left+node.count; i++ {
				ti := b.triIndices[i]
				tri := &b.tris[ti]
				q, u, v := closestPointOnTri(p, tri.v0, tri.v1, tri.v2)
				d := sub3(q, p)
				d2 := dot3(d, d)
				if !found || d2 < bestD2 || (d2 == bestD2 && ti < best.triIdx) {
					found = true
					bestD2 = d2
					best = bakeHit{triIdx: ti, t: math.Sqrt(d2), u: u, v: v, pos: q}
				}
			}
			continue
		}
		dl := pointAABBDistSq(p, b.nodes[node.left].minB, b.nodes[node.left].maxB)
		dr := pointAABBDistSq(p, b.nodes[node.right].minB, b.nodes[node.right].maxB)
		if dl < dr {
			if dr <= bestD2 {
				stack[sp] = stackItem{idx: node.right, d2: dr}
				sp++
			}
			if dl <= bestD2 {
				stack[sp] = stackItem{idx: node.left, d2: dl}
				sp++
			}
		} else {
			if dl <= bestD2 {
				stack[sp] = stackItem{idx: node.left, d2: dl}
				sp++
			}
			if dr <= bestD2 {
				stack[sp] = stackItem{idx: node.right, d2: dr}
				sp++
			}
		}
	}
	return best, found
}

// worldNormalMatrix returns the 3x3 inverse-transpose of m's upper-left linear block.
func worldNormalMatrix(m math3d.Mat4) ([9]float64, bool) {
	// Column-major Mat4: col0 = (m[0],m[1],m[2]), col1 = (m[4],m[5],m[6]), col2 = (m[8],m[9],m[10])
	a00, a10, a20 := float64(m[0]), float64(m[1]), float64(m[2])
	a01, a11, a21 := float64(m[4]), float64(m[5]), float64(m[6])
	a02, a12, a22 := float64(m[8]), float64(m[9]), float64(m[10])

	c00 := a11*a22 - a12*a21
	c01 := -(a10*a22 - a12*a20)
	c02 := a10*a21 - a11*a20
	det := a00*c00 + a01*c01 + a02*c02
	if math.Abs(det) < 1e-18 {
		return [9]float64{}, false
	}
	invDet := 1.0 / det
	// Cofactor matrix divided by det is directly the inverse-transpose!
	c10 := -(a01*a22 - a02*a21)
	c11 := a00*a22 - a02*a20
	c12 := -(a00*a21 - a01*a20)
	c20 := a01*a12 - a02*a11
	c21 := -(a00*a12 - a02*a10)
	c22 := a00*a11 - a01*a10
	// Store row-major for mulMat3Vec.
	return [9]float64{
		c00 * invDet, c01 * invDet, c02 * invDet,
		c10 * invDet, c11 * invDet, c12 * invDet,
		c20 * invDet, c21 * invDet, c22 * invDet,
	}, true
}

func mulMat3Vec(m [9]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0]*v[0] + m[1]*v[1] + m[2]*v[2],
		m[3]*v[0] + m[4]*v[1] + m[5]*v[2],
		m[6]*v[0] + m[7]*v[1] + m[8]*v[2],
	}
}

func mulLinearMat4Vec(m math3d.Mat4, v [3]float64) [3]float64 {
	return [3]float64{
		float64(m[0])*v[0] + float64(m[4])*v[1] + float64(m[8])*v[2],
		float64(m[1])*v[0] + float64(m[5])*v[1] + float64(m[9])*v[2],
		float64(m[2])*v[0] + float64(m[6])*v[1] + float64(m[10])*v[2],
	}
}

func mat4LinearDet(m math3d.Mat4) float64 {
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
			fn := cross3(sub3(p1, p0), sub3(p2, p0))
			if dot3(fn, fn) < 1e-24 {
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
		nMat, hasNMat := worldNormalMatrix(worlds[mi])
		for i := range nVerts {
			v := accum[keyOf(wp[i])]
			if dot3(v, v) > 1e-24 {
				cn[i] = unit3(v)
			} else if i < len(m.Normals) {
				n := [3]float64{float64(m.Normals[i].X), float64(m.Normals[i].Y), float64(m.Normals[i].Z)}
				if hasNMat {
					n = mulMat3Vec(nMat, n)
				}
				cn[i] = unit3(n)
			} else {
				cn[i] = [3]float64{0, 1, 0}
			}
		}
		out[mi] = cn
	}
	return out
}
