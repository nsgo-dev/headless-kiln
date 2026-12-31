package renderpasses

import (
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Extended AOV pass names accepted by -passes.
const (
	PassPosition   = "position"
	PassUV         = "uv"
	PassMaterialID = "material-id"
	PassMist       = "mist"
)

// IsExtraPass reports whether pass is one of the extended software G-buffer AOV passes.
func IsExtraPass(pass string) bool {
	switch NormalizePassName(pass) {
	case PassPosition, PassUV, PassMaterialID, PassMist,
		PassRoughness, PassMetallic, PassEmission, PassAlbedo,
		PassDiffuse, PassSpecular, PassVelocity,
		PassCryptomatte, PassVariance:
		return true
	default:
		return false
	}
}

// PassOptions configures software AOV pass rendering.
type PassOptions struct {
	W, H         int
	Region       image.Rectangle
	DepthNear    float32
	DepthFar     float32
	MistStart    float32
	MistDepth    float32
	MistFalloff  string
	Velocity     *VelocitySnapshot
	BeautyLinear *LinearImage
	BeautyImage  image.Image
}

// PassChannel is one named float32 scalar channel (such as "position.X", "uv.U", or "CryptoObject00.R") for multi-layer OpenEXR output.
type PassChannel struct {
	Name    string
	Data    []float32
	Float32 bool
}

// MaterialLabel returns a stable human-readable label for a drawable part's material.
func MaterialLabel(p *scenemodel.Part) string {
	if p == nil {
		return ""
	}
	if p.Material.Name != "" {
		return p.Material.Name
	}
	return fmt.Sprintf("material_%d", p.MaterialID)
}

// MaterialIDColor returns a deterministic, non-black opaque RGB color for a material label.
func MaterialIDColor(label string) color.RGBA {
	if label == "" {
		return color.RGBA{A: 255}
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte("kiln.material-id:" + label))
	v := h.Sum32()
	// Spread hue across [0, 360) with vivid saturation and value so distinct materials are clearly separated and never black.
	hue := float64(v&0xffff) / 65536.0 * 360.0
	sat := 0.62 + float64((v>>16)&0xff)/255.0*0.30
	val := 0.55 + float64((v>>24)&0xff)/255.0*0.40
	r, g, b := hsvToRGB(hue, sat, val)
	return color.RGBA{R: renderlookdev.ClampByte(r * 255), G: renderlookdev.ClampByte(g * 255), B: renderlookdev.ClampByte(b * 255), A: 255}
}

func hsvToRGB(h, s, v float64) (float64, float64, float64) {
	c := v * s
	hp := math.Mod(h/60.0, 6.0)
	x := c * (1 - math.Abs(math.Mod(hp, 2.0)-1))
	var r1, g1, b1 float64
	switch {
	case hp < 1:
		r1, g1, b1 = c, x, 0
	case hp < 2:
		r1, g1, b1 = x, c, 0
	case hp < 3:
		r1, g1, b1 = 0, c, x
	case hp < 4:
		r1, g1, b1 = 0, x, c
	case hp < 5:
		r1, g1, b1 = x, 0, c
	default:
		r1, g1, b1 = c, 0, x
	}
	m := v - c
	return r1 + m, g1 + m, b1 + m
}

// MaterialIDMap returns a map from lowercase "#rrggbb" hex colours (as written by the material-id pass) to material labels for every rendered part in b.
func MaterialIDMap(b *scenemodel.Built) map[string]string {
	if b == nil {
		return nil
	}
	out := make(map[string]string)
	add := func(label string) {
		if label == "" {
			return
		}
		c := MaterialIDColor(label)
		hex := fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
		out[hex] = label
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			add(MaterialLabel(&d.Parts[pi]))
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// GBuffer holds exact float32 per-pixel geometric and material buffers rasterized deterministically on the CPU.
type GBuffer struct {
	W, H       int
	Depth      []float32     // NDC depth [0..1], +Inf on background
	ViewZ      []float32     // positive camera-space depth in metres, +Inf on background
	Pos        []math3d.Vec3 // world-space surface position
	NextPos    []math3d.Vec3 // world-space surface position at adjacent frame time (when HasNextPos is true)
	HasNextPos bool          // whether NextPos was populated from a VelocitySnapshot
	Normal     []math3d.Vec3 // unit world-space surface normal
	UV         []math3d.Vec2 // interpolated mesh UV0
	HasUV      []bool        // whether the surface mesh provided UV0
	ObjID      []uint32      // 1-based drawable index (0 = background)
	MatID      []uint32      // 1-based material index (0 = background)
	ObjCol     []color.RGBA  // object ID color
	MatCol     []color.RGBA  // material ID color
	Unlit      []color.RGBA  // unlit sRGB albedo color
	Albedo     []math3d.Vec3 // linear base color (BaseColor * BaseColorTexture)
	Roughness  []float32     // linear perceptual roughness in [0, 1]
	Metallic   []float32     // linear metalness in [0, 1]
	Emission   []math3d.Vec3 // linear emissive RGB (Emissive * EmissiveTexture)
	Hit        []bool        // whether geometry hit this pixel
}

type gbPartMaterial struct {
	baseCol     math3d.Vec4
	baseTex     image.Image
	masked      bool    // whether texels whose alpha is below cutoff are holes
	cutoff      float32 // of a masked material
	roughness   float32
	metallic    float32
	mrTex       image.Image
	roughTex    image.Image
	emissive    math3d.Vec3
	emissiveTex image.Image
	// The coordinates of each map, from ClipVertex.Uv or .Uv2.
	baseUV, mrUV, emissiveUV gbMapUV
}

// gbMapUV is where a map is read: which of the two interpolated UV sets, and the transform of it unless it is read as it is.
type gbMapUV struct {
	second, moved bool
	at            sceneuvsets.Transform
}

func gbMapUVOf(m *scenemodel.Material, s sceneuvsets.Map, hasSecond bool) gbMapUV {
	uv := sceneuvsets.Resolve(m, s)
	return gbMapUV{second: uv.UVSet == 1 && hasSecond, moved: !uv.Transform.IsIdentity(), at: sceneuvsets.TransformOf(uv.Transform)}
}

func (g *gbMapUV) apply(uv, uv2 math3d.Vec2) math3d.Vec2 {
	if g.second {
		uv = uv2
	}
	if !g.moved {
		return uv
	}
	u, v := g.at.Apply(float64(uv.X), float64(uv.Y))
	return math3d.Vec2{X: float32(u), Y: float32(v)}
}

// RenderGBuffer rasterizes all visible drawables in b into a deterministic float32 G-buffer.
func RenderGBuffer(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle) *GBuffer {
	return RenderGBufferWithVelocity(b, cam, fullW, fullH, region, nil)
}

// RenderGBufferWithVelocity rasterizes all visible drawables in b into a deterministic float32 G-buffer, optionally interpolating adjacent-frame world positions from vel for screen-space velocity computation.
func RenderGBufferWithVelocity(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, vel *VelocitySnapshot) *GBuffer {
	if region.Empty() {
		region = image.Rect(0, 0, fullW, fullH)
	}
	w, h := region.Dx(), region.Dy()
	nPix := max(0, w*h)
	hasNext := vel != nil && len(vel.parts) > 0
	gb := &GBuffer{
		W:          w,
		H:          h,
		Depth:      make([]float32, nPix),
		ViewZ:      make([]float32, nPix),
		Pos:        make([]math3d.Vec3, nPix),
		HasNextPos: hasNext,
		Normal:     make([]math3d.Vec3, nPix),
		UV:         make([]math3d.Vec2, nPix),
		HasUV:      make([]bool, nPix),
		ObjID:      make([]uint32, nPix),
		MatID:      make([]uint32, nPix),
		ObjCol:     make([]color.RGBA, nPix),
		MatCol:     make([]color.RGBA, nPix),
		Unlit:      make([]color.RGBA, nPix),
		Albedo:     make([]math3d.Vec3, nPix),
		Roughness:  make([]float32, nPix),
		Metallic:   make([]float32, nPix),
		Emission:   make([]math3d.Vec3, nPix),
		Hit:        make([]bool, nPix),
	}
	if hasNext {
		gb.NextPos = make([]math3d.Vec3, nPix)
	}
	inf := float32(math.Inf(1))
	for i := range nPix {
		gb.Depth[i] = inf
		gb.ViewZ[i] = inf
	}
	if b == nil || cam == nil || w <= 0 || h <= 0 {
		return gb
	}

	vp := cam.ViewProj()
	view := cam.ViewMatrix()
	fw, fh := float32(fullW), float32(fullH)
	offX, offY := float32(region.Min.X), float32(region.Min.Y)
	const nearEps = float32(1e-4)

	for di, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !renderlookdev.NodeVisible(d.Node) {
			continue
		}
		oid := uint32(di + 1)
		var objCol color.RGBA
		if d.Object != "" {
			objCol = rendercore.Rgba8(scenemodel.ObjectIDColor(d.Object))
		}
		for pi := range d.Parts {
			part := &d.Parts[pi]
			m, wm := d.PosedMesh(pi)
			if len(m.Positions) < 3 {
				continue
			}
			nMat := renderlookdev.LookdevNormalMatrix(wm)
			mvp := vp.Mul(wm)
			matLabel := MaterialLabel(part)
			matCol := MaterialIDColor(matLabel)
			matID := part.MaterialID + 1
			pMat := gbPartMaterial{
				baseCol:   part.Material.BaseColor,
				roughness: part.Material.Roughness,
				metallic:  part.Material.Metallic,
				emissive:  part.Material.Emissive,
			}
			if part.Material.BaseColorTexture != nil {
				pMat.baseTex = part.Material.BaseColorTexture.Image
			}
			pMat.masked, pMat.cutoff = part.Material.AlphaMode == render3d.AlphaMask, part.Material.AlphaCutoff
			if part.Material.MetallicRoughnessTexture != nil {
				pMat.mrTex = part.Material.MetallicRoughnessTexture.Image
			}
			if part.Material.RoughnessTexture != nil {
				pMat.roughTex = part.Material.RoughnessTexture.Image
			}
			if part.Material.EmissiveTexture != nil {
				pMat.emissiveTex = part.Material.EmissiveTexture.Image
			}

			hasNorm := len(m.Normals) == len(m.Positions)
			hasUV := len(m.UVs) == len(m.Positions)
			hasUV2 := len(m.UV2s) == len(m.Positions)
			pMat.baseUV = gbMapUVOf(&part.Material, sceneuvsets.BaseColor, hasUV2)
			pMat.mrUV = gbMapUVOf(&part.Material, sceneuvsets.MetallicRoughness, hasUV2)
			pMat.emissiveUV = gbMapUVOf(&part.Material, sceneuvsets.Emissive, hasUV2)
			hasUV2 = pMat.baseUV.second || pMat.mrUV.second || pMat.emissiveUV.second
			indexed := len(m.Indices) >= 3
			triCount := len(m.Positions) / 3
			if indexed {
				triCount = len(m.Indices) / 3
			}
			for ti := range triCount {
				var idx [3]int
				if indexed {
					idx = [3]int{int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])}
				} else {
					idx = [3]int{ti * 3, ti*3 + 1, ti*3 + 2}
				}
				if idx[0] >= len(m.Positions) || idx[1] >= len(m.Positions) || idx[2] >= len(m.Positions) {
					continue
				}
				var tri [3]renderlookdev.ClipVertex
				var wp [3]math3d.Vec3
				for k := range 3 {
					p := m.Positions[idx[k]]
					wp[k] = wm.TransformPoint(p)
					tri[k].Clip = mvp.MulVec4(p.Vec4(1))
					tri[k].Pos = wp[k]
					if hasNext {
						tri[k].NextPos = vel.nextWorldPos(di, pi, idx[k], p, wp[k])
					}
					if hasUV {
						tri[k].Uv = m.UVs[idx[k]]
						if hasUV2 {
							tri[k].Uv2 = m.UV2s[idx[k]]
						}
					}
				}
				faceN, ok := renderlookdev.TriNormal(wp[0], wp[1], wp[2])
				if !ok {
					continue
				}
				faceN = faceN.Norm()
				for k := range 3 {
					if hasNorm {
						wn := renderlookdev.MulNormMat(nMat, m.Normals[idx[k]])
						if wn.LenSq() > 1e-12 {
							tri[k].Norm = wn.Norm()
						} else {
							tri[k].Norm = faceN
						}
					} else {
						tri[k].Norm = faceN
					}
				}
				if tri[0].Clip.W <= nearEps && tri[1].Clip.W <= nearEps && tri[2].Clip.W <= nearEps {
					continue
				}
				poly := renderlookdev.ClipNearPlaneVerts(tri, nearEps)
				if len(poly) < 3 {
					continue
				}
				for k := 1; k+1 < len(poly); k++ {
					gb.rasterizeTri(view, fw, fh, offX, offY, poly[0], poly[k], poly[k+1], oid, matID, objCol, matCol, pMat, hasUV)
				}
			}
		}
	}
	return gb
}

func sampleTexRGBA16(tex image.Image, bnd image.Rectangle, w, h int, uv math3d.Vec2) (uint32, uint32, uint32, uint32) {
	uf := float64(uv.X) - math.Floor(float64(uv.X))
	vf := float64(uv.Y) - math.Floor(float64(uv.Y))
	tx := min(max(int(uf*float64(w)), 0), w-1)
	ty := min(max(int(vf*float64(h)), 0), h-1)
	return tex.At(bnd.Min.X+tx, bnd.Min.Y+ty).RGBA()
}

func (gb *GBuffer) rasterizeTri(
	view math3d.Mat4,
	fw, fh, offX, offY float32,
	v0, v1, v2 renderlookdev.ClipVertex,
	oid, matID uint32,
	objCol, matCol color.RGBA,
	pMat gbPartMaterial,
	hasUV bool,
) {
	invW0, invW1, invW2 := 1/v0.Clip.W, 1/v1.Clip.W, 1/v2.Clip.W
	x0, y0, z0 := (v0.Clip.X*invW0+1)*0.5*fw-offX, (1-v0.Clip.Y*invW0)*0.5*fh-offY, v0.Clip.Z*invW0
	x1, y1, z1 := (v1.Clip.X*invW1+1)*0.5*fw-offX, (1-v1.Clip.Y*invW1)*0.5*fh-offY, v1.Clip.Z*invW1
	x2, y2, z2 := (v2.Clip.X*invW2+1)*0.5*fw-offX, (1-v2.Clip.Y*invW2)*0.5*fh-offY, v2.Clip.Z*invW2

	area := (x1-x0)*(y2-y0) - (y1-y0)*(x2-x0)
	if math.Abs(float64(area)) < 1e-4 {
		return
	}
	invArea := 1 / area
	minX := max(0, int(math.Floor(float64(min(x0, min(x1, x2))))))
	maxX := min(gb.W-1, int(math.Ceil(float64(max(x0, max(x1, x2))))))
	minY := max(0, int(math.Floor(float64(min(y0, min(y1, y2))))))
	maxY := min(gb.H-1, int(math.Ceil(float64(max(y0, max(y1, y2))))))
	if minX > maxX || minY > maxY {
		return
	}

	var baseBnd, mrBnd, roughBnd, emBnd image.Rectangle
	var baseW, baseH, mrW, mrH, roughW, roughH, emW, emH int
	if pMat.baseTex != nil {
		baseBnd = pMat.baseTex.Bounds()
		baseW, baseH = baseBnd.Dx(), baseBnd.Dy()
	}
	if pMat.mrTex != nil {
		mrBnd = pMat.mrTex.Bounds()
		mrW, mrH = mrBnd.Dx(), mrBnd.Dy()
	}
	if pMat.roughTex != nil {
		roughBnd = pMat.roughTex.Bounds()
		roughW, roughH = roughBnd.Dx(), roughBnd.Dy()
	}
	if pMat.emissiveTex != nil {
		emBnd = pMat.emissiveTex.Bounds()
		emW, emH = emBnd.Dx(), emBnd.Dy()
	}

	for y := minY; y <= maxY; y++ {
		py := float32(y) + 0.5
		for x := minX; x <= maxX; x++ {
			px := float32(x) + 0.5
			w0 := ((x1-px)*(y2-py) - (y1-py)*(x2-px)) * invArea
			w1 := ((x2-px)*(y0-py) - (y2-py)*(x0-px)) * invArea
			w2 := 1 - w0 - w1
			if w0 < -1e-5 || w1 < -1e-5 || w2 < -1e-5 {
				continue
			}
			z := w0*z0 + w1*z1 + w2*z2
			if z < 0 || z > 1 {
				continue
			}
			idx := y*gb.W + x
			if z >= gb.Depth[idx] {
				continue
			}
			p0, p1, p2 := w0*invW0, w1*invW1, w2*invW2
			denom := p0 + p1 + p2
			if denom <= 1e-12 {
				continue
			}
			invD := 1 / denom
			a0, a1, a2 := p0*invD, p1*invD, p2*invD

			pos := v0.Pos.Scale(a0).Add(v1.Pos.Scale(a1)).Add(v2.Pos.Scale(a2))
			norm := v0.Norm.Scale(a0).Add(v1.Norm.Scale(a1)).Add(v2.Norm.Scale(a2))
			if norm.LenSq() > 1e-12 {
				norm = norm.Norm()
			}
			uv := math3d.Vec2{
				X: v0.Uv.X*a0 + v1.Uv.X*a1 + v2.Uv.X*a2,
				Y: v0.Uv.Y*a0 + v1.Uv.Y*a1 + v2.Uv.Y*a2,
			}
			uv2 := math3d.Vec2{
				X: v0.Uv2.X*a0 + v1.Uv2.X*a1 + v2.Uv2.X*a2,
				Y: v0.Uv2.Y*a0 + v1.Uv2.Y*a1 + v2.Uv2.Y*a2,
			}
			if pMat.masked {
				// What shows through a hole, such as between the leaves of a card, is behind it.
				alpha := pMat.baseCol.W
				if hasUV && pMat.baseTex != nil {
					_, _, _, a := sampleTexRGBA16(pMat.baseTex, baseBnd, baseW, baseH, pMat.baseUV.apply(uv, uv2))
					alpha *= float32(a) / 0xffff
				}
				if alpha < pMat.cutoff {
					continue
				}
			}

			vz := -view.TransformPoint(pos).Z
			if vz < 0 {
				vz = 0
			}

			gb.Depth[idx] = z
			gb.ViewZ[idx] = vz
			gb.Pos[idx] = pos
			if gb.HasNextPos {
				gb.NextPos[idx] = v0.NextPos.Scale(a0).Add(v1.NextPos.Scale(a1)).Add(v2.NextPos.Scale(a2))
			}
			gb.Normal[idx] = norm
			gb.UV[idx] = uv
			gb.HasUV[idx] = hasUV
			gb.ObjID[idx] = oid
			gb.MatID[idx] = matID
			gb.ObjCol[idx] = objCol
			gb.MatCol[idx] = matCol
			gb.Hit[idx] = true

			// Linear base color / albedo.
			lr, lg, lb := pMat.baseCol.X, pMat.baseCol.Y, pMat.baseCol.Z
			if hasUV && baseW > 0 && baseH > 0 {
				tr, tg, tb, _ := sampleTexRGBA16(pMat.baseTex, baseBnd, baseW, baseH, pMat.baseUV.apply(uv, uv2))
				lr *= srgbToLinearF32(float64(tr) / 65535.0)
				lg *= srgbToLinearF32(float64(tg) / 65535.0)
				lb *= srgbToLinearF32(float64(tb) / 65535.0)
			}
			gb.Albedo[idx] = math3d.Vec3{X: lr, Y: lg, Z: lb}
			gb.Unlit[idx] = color.RGBA{
				R: linearToSRGBByte(lr),
				G: linearToSRGBByte(lg),
				B: linearToSRGBByte(lb),
				A: 255,
			}

			// Linear roughness and metallic (glTF / ORM: G=roughness, B=metallic; separate RoughnessTexture: R=roughness).
			rough := pMat.roughness
			metal := pMat.metallic
			if hasUV {
				if mrW > 0 && mrH > 0 {
					_, tg, tb, _ := sampleTexRGBA16(pMat.mrTex, mrBnd, mrW, mrH, pMat.mrUV.apply(uv, uv2))
					rough *= float32(tg) / 65535.0
					metal *= float32(tb) / 65535.0
				} else if roughW > 0 && roughH > 0 {
					tr, _, _, _ := sampleTexRGBA16(pMat.roughTex, roughBnd, roughW, roughH, pMat.mrUV.apply(uv, uv2))
					rough *= float32(tr) / 65535.0
				}
			}
			gb.Roughness[idx] = clamp01(rough)
			gb.Metallic[idx] = clamp01(metal)

			// Linear emissive color (Emissive * sRGB-to-linear EmissiveTexture).
			er, eg, eb := pMat.emissive.X, pMat.emissive.Y, pMat.emissive.Z
			if hasUV && emW > 0 && emH > 0 {
				tr, tg, tb, _ := sampleTexRGBA16(pMat.emissiveTex, emBnd, emW, emH, pMat.emissiveUV.apply(uv, uv2))
				er *= srgbToLinearF32(float64(tr) / 65535.0)
				eg *= srgbToLinearF32(float64(tg) / 65535.0)
				eb *= srgbToLinearF32(float64(tb) / 65535.0)
			}
			gb.Emission[idx] = math3d.Vec3{X: er, Y: eg, Z: eb}
		}
	}
}

func srgbToLinearF32(v float64) float32 {
	if v <= 0.04045 {
		return float32(v / 12.92)
	}
	return float32(math.Pow((v+0.055)/1.055, 2.4))
}

func linearToSRGBByte(v float32) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 255
	}
	x := float64(v)
	var s float64
	if x <= 0.0031308 {
		s = x * 12.92
	} else {
		s = 1.055*math.Pow(x, 1.0/2.4) - 0.055
	}
	return renderlookdev.ClampByte(s * 255.0)
}

// RenderPass renders a single auxiliary AOV pass using the deterministic CPU G-buffer.
func RenderPass(b *scenemodel.Built, cam *scene3d.Camera, pass string, opts PassOptions) (*image.RGBA, error) {
	imgs, _, err := RenderSoftwarePasses(b, cam, []string{pass}, opts)
	if err != nil {
		return nil, err
	}
	return imgs[pass], nil
}

// RenderSoftwarePasses renders all requested auxiliary AOV passes in one G-buffer pass, returning both 8-bit PNG images and optional exact float32 channels for multi-layer EXR output.
func RenderSoftwarePasses(b *scenemodel.Built, cam *scene3d.Camera, passes []string, opts PassOptions) (map[string]*image.RGBA, map[string][]PassChannel, error) {
	if cam == nil {
		return nil, nil, fmt.Errorf("render: nil camera")
	}
	region := opts.Region
	if region.Empty() {
		region = image.Rect(0, 0, opts.W, opts.H)
	}
	needGB := false
	needVel := false
	for _, p := range passes {
		np := NormalizePassName(p)
		if np != PassAO && np != PassCryptomatte && np != PassVariance {
			needGB = true
		}
		if np == PassVelocity {
			needVel = true
		}
	}
	var gb *GBuffer
	if needGB {
		var vel *VelocitySnapshot
		if needVel {
			vel = opts.Velocity
		}
		gb = RenderGBufferWithVelocity(b, cam, opts.W, opts.H, region, vel)
	}
	imgs := make(map[string]*image.RGBA, len(passes))
	chans := make(map[string][]PassChannel)
	for _, p := range passes {
		switch NormalizePassName(p) {
		case PassAO:
			img, _ := renderlookdev.RenderAO(b, cam, opts.W, opts.H, region)
			imgs[p] = img
		case PassPosition:
			img, ch := renderPositionFromGBuffer(gb, b)
			imgs[p] = img
			chans[p] = ch
		case PassUV:
			img, ch := renderUVFromGBuffer(gb)
			imgs[p] = img
			chans[p] = ch
		case PassMaterialID:
			imgs[p] = renderMaterialIDFromGBuffer(gb)
		case PassMist:
			img, ch := renderMistFromGBuffer(gb, b, cam, opts.MistStart, opts.MistDepth, opts.MistFalloff)
			imgs[p] = img
			chans[p] = ch
		case PassRoughness:
			img, ch := renderRoughnessFromGBuffer(gb)
			imgs[p] = img
			chans[p] = ch
		case PassMetallic:
			img, ch := renderMetallicFromGBuffer(gb)
			imgs[p] = img
			chans[p] = ch
		case PassEmission:
			img, ch := renderEmissionFromGBuffer(gb)
			imgs[p] = img
			chans[p] = ch
		case PassAlbedo:
			img, ch := renderAlbedoFromGBuffer(gb)
			imgs[p] = img
			chans[p] = ch
		case PassDiffuse:
			img, ch := renderDiffuseFromGBuffer(gb, b)
			imgs[p] = img
			chans[p] = ch
		case PassSpecular:
			img, ch := renderSpecularFromGBuffer(gb, b, cam)
			imgs[p] = img
			chans[p] = ch
		case PassVelocity:
			img, ch := renderVelocityFromGBuffer(gb, cam, opts.Velocity, opts.W, opts.H, region)
			imgs[p] = img
			chans[p] = ch
		case PassCryptomatte:
			img, ch := RenderCryptomatte(b, cam, opts.W, opts.H, region)
			imgs[p] = img
			chans[p] = ch
		case PassVariance:
			var img *image.RGBA
			var ch []PassChannel
			switch {
			case opts.BeautyLinear != nil:
				img, ch = RenderVarianceFromLinear(opts.BeautyLinear)
			case opts.BeautyImage != nil:
				img, ch = RenderVarianceFromImage(opts.BeautyImage)
			default:
				img, ch = emptyVariancePass(region.Dx(), region.Dy())
			}
			imgs[p] = img
			chans[p] = ch
		case PassUnlit:
			imgs[p] = renderUnlitFromGBuffer(gb)
		case PassDepth:
			img, ch := renderDepthFromGBuffer(gb, cam, opts.DepthNear, opts.DepthFar)
			imgs[p] = img
			chans[p] = ch
		case PassNormal:
			img, ch := renderNormalFromGBuffer(gb)
			imgs[p] = img
			chans[p] = ch
		case PassID:
			imgs[p] = renderIDFromGBuffer(gb)
		default:
			return nil, nil, fmt.Errorf("render: unknown auxiliary pass %q", p)
		}
	}
	return imgs, chans, nil
}

func renderPositionFromGBuffer(gb *GBuffer, b *scenemodel.Built) (*image.RGBA, []PassChannel) {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	xCh := make([]float32, n)
	yCh := make([]float32, n)
	zCh := make([]float32, n)

	// Determine normalization bounds for 8-bit PNG visualization from scene bounds (fallback to hit pixel bounds).
	var bMin, bMax math3d.Vec3
	hasBounds := false
	if b != nil {
		if wb, ok := b.WorldBounds(); ok {
			bMin, bMax = wb.Min, wb.Max
			hasBounds = true
		}
	}
	if !hasBounds {
		first := true
		for i := range n {
			if !gb.Hit[i] {
				continue
			}
			p := gb.Pos[i]
			if first {
				bMin, bMax = p, p
				first = false
			} else {
				bMin.X, bMax.X = min(bMin.X, p.X), max(bMax.X, p.X)
				bMin.Y, bMax.Y = min(bMin.Y, p.Y), max(bMax.Y, p.Y)
				bMin.Z, bMax.Z = min(bMin.Z, p.Z), max(bMax.Z, p.Z)
			}
		}
		hasBounds = !first
	}
	span := bMax.Sub(bMin)
	if span.X < 1e-4 {
		span.X = 1
	}
	if span.Y < 1e-4 {
		span.Y = 1
	}
	if span.Z < 1e-4 {
		span.Z = 1
	}

	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+3] = 255
			continue
		}
		p := gb.Pos[i]
		xCh[i], yCh[i], zCh[i] = p.X, p.Y, p.Z
		img.Pix[off+0] = renderlookdev.ClampByte(float64((p.X-bMin.X)/span.X) * 255)
		img.Pix[off+1] = renderlookdev.ClampByte(float64((p.Y-bMin.Y)/span.Y) * 255)
		img.Pix[off+2] = renderlookdev.ClampByte(float64((p.Z-bMin.Z)/span.Z) * 255)
		img.Pix[off+3] = 255
	}
	return img, []PassChannel{
		{Name: "position.X", Data: xCh},
		{Name: "position.Y", Data: yCh},
		{Name: "position.Z", Data: zCh},
	}
}

func renderUVFromGBuffer(gb *GBuffer) (*image.RGBA, []PassChannel) {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	uCh := make([]float32, n)
	vCh := make([]float32, n)
	for i := range n {
		off := i * 4
		img.Pix[off+3] = 255
		if !gb.Hit[i] || !gb.HasUV[i] {
			continue
		}
		uv := gb.UV[i]
		uCh[i], vCh[i] = uv.X, uv.Y
		img.Pix[off+0] = renderlookdev.ClampByte(float64(uv.X) * 255)
		img.Pix[off+1] = renderlookdev.ClampByte(float64(uv.Y) * 255)
		img.Pix[off+2] = 0
	}
	return img, []PassChannel{
		{Name: "uv.U", Data: uCh},
		{Name: "uv.V", Data: vCh},
	}
}

func renderMaterialIDFromGBuffer(gb *GBuffer) *image.RGBA {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+3] = 255
			continue
		}
		c := gb.MatCol[i]
		img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = c.R, c.G, c.B, 255
	}
	return img
}

func renderMistFromGBuffer(gb *GBuffer, b *scenemodel.Built, cam *scene3d.Camera, start, depth float32, falloff string) (*image.RGBA, []PassChannel) {
	if falloff == "" {
		falloff = rendercore.MistFalloffQuadratic
	}
	// Auto-fit mist range from scene bounds (projected into camera view space) or hit pixel depth when unset.
	if depth <= 0 {
		minZ, maxZ := float32(math.Inf(1)), float32(0)
		if b != nil && cam != nil {
			if wb, ok := b.WorldBounds(); ok {
				view := cam.ViewMatrix()
				corners := [8]math3d.Vec3{
					{X: wb.Min.X, Y: wb.Min.Y, Z: wb.Min.Z},
					{X: wb.Max.X, Y: wb.Min.Y, Z: wb.Min.Z},
					{X: wb.Min.X, Y: wb.Max.Y, Z: wb.Min.Z},
					{X: wb.Max.X, Y: wb.Max.Y, Z: wb.Min.Z},
					{X: wb.Min.X, Y: wb.Min.Y, Z: wb.Max.Z},
					{X: wb.Max.X, Y: wb.Min.Y, Z: wb.Max.Z},
					{X: wb.Min.X, Y: wb.Max.Y, Z: wb.Max.Z},
					{X: wb.Max.X, Y: wb.Max.Y, Z: wb.Max.Z},
				}
				for _, c := range corners {
					vz := -view.TransformPoint(c).Z
					if vz < minZ {
						minZ = vz
					}
					if vz > maxZ {
						maxZ = vz
					}
				}
			}
		}
		if math.IsInf(float64(minZ), 1) || maxZ <= 0 {
			for i := range gb.Hit {
				if !gb.Hit[i] {
					continue
				}
				vz := gb.ViewZ[i]
				if vz < minZ {
					minZ = vz
				}
				if vz > maxZ {
					maxZ = vz
				}
			}
		}
		if math.IsInf(float64(minZ), 1) {
			minZ, maxZ = 0, 10
		}
		if start <= 0 {
			start = max(float32(0), minZ)
		}
		depth = max(float32(0.01), maxZ-start)
	}

	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	yCh := make([]float32, n)
	invDepth := 1 / depth
	for i := range n {
		off := i * 4
		var m float32 = 1.0
		if gb.Hit[i] {
			t := (gb.ViewZ[i] - start) * invDepth
			if t < 0 {
				t = 0
			} else if t > 1 {
				t = 1
			}
			if falloff == rendercore.MistFalloffLinear {
				m = t
			} else {
				m = t * t
			}
		}
		yCh[i] = m
		g := renderlookdev.ClampByte(float64(m) * 255)
		img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = g, g, g, 255
	}
	return img, []PassChannel{{Name: "mist.Y", Data: yCh}}
}

func renderUnlitFromGBuffer(gb *GBuffer) *image.RGBA {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	bg := rendercore.Rgba8(rendercore.ClearColor)
	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = bg.R, bg.G, bg.B, 255
			continue
		}
		c := gb.Unlit[i]
		img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = c.R, c.G, c.B, 255
	}
	return img
}

func renderDepthFromGBuffer(gb *GBuffer, cam *scene3d.Camera, near, far float32) (*image.RGBA, []PassChannel) {
	if far <= near {
		near = cam.Projection.Near
		far = cam.Projection.Far
		if far <= near {
			near, far = 0.1, 100
		}
	}
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	zCh := make([]float32, n)
	invSpan := 1 / (far - near)
	for i := range n {
		off := i * 4
		var d float32 = 1.0
		if gb.Hit[i] {
			d = (gb.ViewZ[i] - near) * invSpan
			if d < 0 {
				d = 0
			} else if d > 1 {
				d = 1
			}
		}
		zCh[i] = d
		g := renderlookdev.ClampByte(float64(d) * 255)
		img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = g, g, g, 255
	}
	return img, []PassChannel{{Name: "depth.Z", Data: zCh}}
}

func renderNormalFromGBuffer(gb *GBuffer) (*image.RGBA, []PassChannel) {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	xCh := make([]float32, n)
	yCh := make([]float32, n)
	zCh := make([]float32, n)
	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+3] = 255
			continue
		}
		nr := gb.Normal[i]
		xCh[i], yCh[i], zCh[i] = nr.X, nr.Y, nr.Z
		img.Pix[off+0] = renderlookdev.ClampByte(float64(nr.X*0.5+0.5) * 255)
		img.Pix[off+1] = renderlookdev.ClampByte(float64(nr.Y*0.5+0.5) * 255)
		img.Pix[off+2] = renderlookdev.ClampByte(float64(nr.Z*0.5+0.5) * 255)
		img.Pix[off+3] = 255
	}
	return img, []PassChannel{
		{Name: "normal.X", Data: xCh},
		{Name: "normal.Y", Data: yCh},
		{Name: "normal.Z", Data: zCh},
	}
}

func renderIDFromGBuffer(gb *GBuffer) *image.RGBA {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+3] = 255
			continue
		}
		c := gb.ObjCol[i]
		img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = c.R, c.G, c.B, 255
	}
	return img
}
