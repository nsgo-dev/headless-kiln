package renderpasses

import (
	"image"
	"image/color"
	"math"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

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

	// uv2 is the second UV set, kept only when a map reads it, and part the 1-based index in parts of what hit the pixel, both for shade.
	uv2   []math3d.Vec2
	part  []uint32
	parts []*gbPart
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

// gbPart is what the parts of a drawable are rasterized and shaded with.
type gbPart struct {
	gbPartMaterial
	objID, matID   uint32
	objCol, matCol color.RGBA
	hasUV, hasUV2  bool
}

// RenderGBuffer rasterizes all visible drawables in b into a deterministic float32 G-buffer.
func RenderGBuffer(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle) *GBuffer {
	return RenderGBufferWithVelocity(b, cam, fullW, fullH, region, nil)
}

// RenderGBufferWithVelocity rasterizes all visible drawables in b into a deterministic float32 G-buffer, optionally interpolating adjacent-frame world positions from vel for screen-space velocity computation.
func RenderGBufferWithVelocity(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, vel *VelocitySnapshot) *GBuffer {
	return renderGBuffer(b, cam, fullW, fullH, region, vel, false)
}

// renderShape is RenderGBuffer without the materials: only Depth, ViewZ, Pos, Normal and Hit are there.
func renderShape(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle) *GBuffer {
	return renderGBuffer(b, cam, fullW, fullH, region, nil, true)
}

func renderGBuffer(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, vel *VelocitySnapshot, shape bool) *GBuffer {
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
		Hit:        make([]bool, nPix),
	}
	if !shape {
		gb.UV = make([]math3d.Vec2, nPix)
		gb.HasUV = make([]bool, nPix)
		gb.ObjID = make([]uint32, nPix)
		gb.MatID = make([]uint32, nPix)
		gb.ObjCol = make([]color.RGBA, nPix)
		gb.MatCol = make([]color.RGBA, nPix)
		gb.Unlit = make([]color.RGBA, nPix)
		gb.Albedo = make([]math3d.Vec3, nPix)
		gb.Roughness = make([]float32, nPix)
		gb.Metallic = make([]float32, nPix)
		gb.Emission = make([]math3d.Vec3, nPix)
		gb.part = make([]uint32, nPix)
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
			pMat := &gbPart{
				gbPartMaterial: gbPartMaterial{
					baseCol:   part.Material.BaseColor,
					roughness: part.Material.Roughness,
					metallic:  part.Material.Metallic,
					emissive:  part.Material.Emissive,
				},
				objID: oid, matID: part.MaterialID + 1,
				objCol: objCol, matCol: MaterialIDColor(MaterialLabel(part)),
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
			pMat.hasUV = len(m.UVs) == len(m.Positions)
			hasUV2 := len(m.UV2s) == len(m.Positions)
			pMat.baseUV = gbMapUVOf(&part.Material, sceneuvsets.BaseColor, hasUV2)
			pMat.mrUV = gbMapUVOf(&part.Material, sceneuvsets.MetallicRoughness, hasUV2)
			pMat.emissiveUV = gbMapUVOf(&part.Material, sceneuvsets.Emissive, hasUV2)
			pMat.hasUV2 = pMat.hasUV && (pMat.baseUV.second || pMat.mrUV.second || pMat.emissiveUV.second)
			if pMat.hasUV2 && gb.uv2 == nil && !shape {
				gb.uv2 = make([]math3d.Vec2, nPix)
			}
			gb.parts = append(gb.parts, pMat)

			vert := make([]renderlookdev.ClipVertex, len(m.Positions))
			eachRange(len(vert), 4096, func(lo, hi int) {
				for i := lo; i < hi; i++ {
					p, v := m.Positions[i], &vert[i]
					v.Pos = wm.TransformPoint(p)
					v.Clip = mvp.MulVec4(p.Vec4(1))
					if hasNext {
						v.NextPos = vel.nextWorldPos(di, pi, i, p, v.Pos)
					}
					if pMat.hasUV {
						v.Uv = m.UVs[i]
						if pMat.hasUV2 {
							v.Uv2 = m.UV2s[i]
						}
					}
					// A vertex without a normal keeps none here, and takes its triangle's.
					if hasNorm {
						if wn := renderlookdev.MulNormMat(nMat, m.Normals[i]); lenSq(wn) > 1e-12 {
							v.Norm = unit(wn)
						}
					}
				}
			})
			gb.rasterizeMesh(view, fw, fh, offX, offY, vert, m.Indices, pMat, uint32(len(gb.parts)))
		}
	}
	if !shape {
		eachRange(h, 16, func(lo, hi int) { gb.shade(lo*w, hi*w) })
		gb.uv2, gb.part, gb.parts = nil, nil, nil
	}
	return gb
}

// eachRange calls fn for the ranges of step that make up n, on every processor.
func eachRange(n, step int, fn func(lo, hi int)) {
	workers := min(runtime.GOMAXPROCS(0), (n+step-1)/step)
	if workers <= 1 {
		for lo := 0; lo < n; lo += step {
			fn(lo, min(lo+step, n))
		}
		return
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for {
				lo := int(next.Add(1)-1) * step
				if lo >= n {
					return
				}
				fn(lo, min(lo+step, n))
			}
		})
	}
	wg.Wait()
}

// gbTri is a triangle that may show, by the indices of its vertices, or of a clipped one's own vertices when own is set, and the rows it may reach.
type gbTri struct {
	v          [3]int32
	own        bool
	minY, maxY int32
}

// rasterizeMesh draws the triangles of a part, whose vertices are vert, in their order: each band of rows goes through them all, so a pixel sees what it would see of them one by one.
func (gb *GBuffer) rasterizeMesh(view math3d.Mat4, fw, fh, offX, offY float32, vert []renderlookdev.ClipVertex, indices []uint32, part *gbPart, number uint32) {
	const nearEps = float32(1e-4)
	const step = 4096
	indexed := len(indices) >= 3
	triCount := len(vert) / 3
	if indexed {
		triCount = len(indices) / 3
	}
	type run struct {
		tris []gbTri
		own  []renderlookdev.ClipVertex
	}
	runs := make([]run, (triCount+step-1)/step)
	eachRange(triCount, step, func(lo, hi int) {
		r := &runs[lo/step]
		add := func(t gbTri, a, b, c *renderlookdev.ClipVertex) {
			var ok bool
			if t.minY, t.maxY, ok = gb.rows(fw, fh, offX, offY, a, b, c); ok {
				r.tris = append(r.tris, t)
			}
		}
		for ti := lo; ti < hi; ti++ {
			i := [3]int{ti * 3, ti*3 + 1, ti*3 + 2}
			if indexed {
				i = [3]int{int(indices[ti*3]), int(indices[ti*3+1]), int(indices[ti*3+2])}
			}
			if i[0] >= len(vert) || i[1] >= len(vert) || i[2] >= len(vert) {
				continue
			}
			a, b, c := &vert[i[0]], &vert[i[1]], &vert[i[2]]
			faceN, ok := renderlookdev.TriNormal(a.Pos, b.Pos, c.Pos)
			if !ok {
				continue
			}
			if a.Clip.W <= nearEps && b.Clip.W <= nearEps && c.Clip.W <= nearEps {
				continue
			}
			none := math3d.Vec3{}
			if a.Clip.W > nearEps && b.Clip.W > nearEps && c.Clip.W > nearEps && a.Norm != none && b.Norm != none && c.Norm != none {
				add(gbTri{v: [3]int32{int32(i[0]), int32(i[1]), int32(i[2])}}, a, b, c)
				continue
			}
			tri := [3]renderlookdev.ClipVertex{*a, *b, *c}
			faceN = unit(faceN)
			for k := range tri {
				if tri[k].Norm == none {
					tri[k].Norm = faceN
				}
			}
			poly := renderlookdev.ClipNearPlaneVerts(tri, nearEps)
			if len(poly) < 3 {
				continue
			}
			at := int32(len(r.own))
			r.own = append(r.own, poly...)
			for k := 1; k+1 < len(poly); k++ {
				add(gbTri{v: [3]int32{at, at + int32(k), at + int32(k) + 1}, own: true}, &poly[0], &poly[k], &poly[k+1])
			}
		}
	})
	eachRange(gb.H, max(16, gb.H/64), func(lo, hi int) {
		for i := range runs {
			r := &runs[i]
			for k := range r.tris {
				t := &r.tris[k]
				if int(t.maxY) < lo || int(t.minY) >= hi {
					continue
				}
				vs := vert
				if t.own {
					vs = r.own
				}
				gb.rasterizeTri(view, fw, fh, offX, offY, &vs[t.v[0]], &vs[t.v[1]], &vs[t.v[2]], part, number, lo, hi)
			}
		}
	})
}

// rows returns the rows of the picture a triangle may reach, with one to spare on either side, or false when it lies beside the picture.
func (gb *GBuffer) rows(fw, fh, offX, offY float32, v0, v1, v2 *renderlookdev.ClipVertex) (lo, hi int32, ok bool) {
	invW0, invW1, invW2 := 1/v0.Clip.W, 1/v1.Clip.W, 1/v2.Clip.W
	x0, y0 := (v0.Clip.X*invW0+1)*0.5*fw-offX, (1-v0.Clip.Y*invW0)*0.5*fh-offY
	x1, y1 := (v1.Clip.X*invW1+1)*0.5*fw-offX, (1-v1.Clip.Y*invW1)*0.5*fh-offY
	x2, y2 := (v2.Clip.X*invW2+1)*0.5*fw-offX, (1-v2.Clip.Y*invW2)*0.5*fh-offY
	if max(x0, x1, x2) < -2 || min(x0, x1, x2) > float32(gb.W)+2 || max(y0, y1, y2) < -2 || min(y0, y1, y2) > float32(gb.H)+2 {
		return 0, 0, false
	}
	return int32(max(min(y0, y1, y2)-2, -1)), int32(min(max(y0, y1, y2)+2, float32(gb.H))), true
}

func sampleTexRGBA16(tex image.Image, bnd image.Rectangle, w, h int, uv math3d.Vec2) (uint32, uint32, uint32, uint32) {
	uf := float64(uv.X) - math.Floor(float64(uv.X))
	vf := float64(uv.Y) - math.Floor(float64(uv.Y))
	tx := min(max(int(uf*float64(w)), 0), w-1)
	ty := min(max(int(vf*float64(h)), 0), h-1)
	return tex.At(bnd.Min.X+tx, bnd.Min.Y+ty).RGBA()
}

// lenSq is v.LenSq(), and unit v.Norm(), with the square of Y rounded before the others are added. On arm64 the compiler fuses two of three products into their sum and picks the one it rounds by the code around it, so a picture could change with every edit of this file; a conversion settles it, here and in the sums of rasterizeTri.
func lenSq(v math3d.Vec3) float32 { return v.X*v.X + float32(v.Y*v.Y) + v.Z*v.Z }

func unit(v math3d.Vec3) math3d.Vec3 {
	l := float32(math.Sqrt(float64(lenSq(v))))
	if l == 0 {
		return math3d.Vec3{}
	}
	return v.Scale(1 / l)
}

func (gb *GBuffer) rasterizeTri(
	view math3d.Mat4,
	fw, fh, offX, offY float32,
	v0, v1, v2 *renderlookdev.ClipVertex,
	pMat *gbPart,
	number uint32,
	fromY, toY int,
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
	minY := max(fromY, int(math.Floor(float64(min(y0, min(y1, y2))))))
	maxY := min(toY-1, int(math.Ceil(float64(max(y0, max(y1, y2))))))
	if minX > maxX || minY > maxY {
		return
	}

	var baseBnd image.Rectangle
	var baseW, baseH int
	if pMat.masked && pMat.baseTex != nil {
		baseBnd = pMat.baseTex.Bounds()
		baseW, baseH = baseBnd.Dx(), baseBnd.Dy()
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
			z := w0*z0 + float32(w1*z1) + w2*z2
			if z < 0 || z > 1 {
				continue
			}
			idx := y*gb.W + x
			if z >= gb.Depth[idx] {
				continue
			}
			p0, p1, p2 := w0*invW0, w1*invW1, w2*invW2
			denom := p0 + float32(p1) + p2
			if denom <= 1e-12 {
				continue
			}
			invD := 1 / denom
			a0, a1, a2 := p0*invD, p1*invD, p2*invD

			pos := math3d.Vec3{
				X: v0.Pos.X*a0 + float32(v1.Pos.X*a1) + v2.Pos.X*a2,
				Y: v0.Pos.Y*a0 + float32(v1.Pos.Y*a1) + v2.Pos.Y*a2,
				Z: v0.Pos.Z*a0 + float32(v1.Pos.Z*a1) + v2.Pos.Z*a2,
			}
			norm := math3d.Vec3{
				X: v0.Norm.X*a0 + float32(v1.Norm.X*a1) + v2.Norm.X*a2,
				Y: v0.Norm.Y*a0 + float32(v1.Norm.Y*a1) + v2.Norm.Y*a2,
				Z: float32(v0.Norm.Z*a0) + v1.Norm.Z*a1 + v2.Norm.Z*a2,
			}
			if lenSq(norm) > 1e-12 {
				norm = unit(norm)
			}
			uv := math3d.Vec2{
				X: float32(v0.Uv.X*a0) + v1.Uv.X*a1 + v2.Uv.X*a2,
				Y: float32(v0.Uv.Y*a0) + v1.Uv.Y*a1 + v2.Uv.Y*a2,
			}
			uv2 := math3d.Vec2{
				X: float32(v0.Uv2.X*a0) + v1.Uv2.X*a1 + v2.Uv2.X*a2,
				Y: float32(v0.Uv2.Y*a0) + v1.Uv2.Y*a1 + v2.Uv2.Y*a2,
			}
			if pMat.masked {
				// What shows through a hole, such as between the leaves of a card, is behind it.
				alpha := pMat.baseCol.W
				if pMat.hasUV && pMat.baseTex != nil {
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
				gb.NextPos[idx] = math3d.Vec3{
					X: float32(v0.NextPos.X*a0) + v1.NextPos.X*a1 + v2.NextPos.X*a2,
					Y: float32(v0.NextPos.Y*a0) + v1.NextPos.Y*a1 + v2.NextPos.Y*a2,
					Z: float32(v0.NextPos.Z*a0) + v1.NextPos.Z*a1 + v2.NextPos.Z*a2,
				}
			}
			gb.Normal[idx] = norm
			gb.Hit[idx] = true
			if gb.part == nil {
				continue
			}
			gb.part[idx] = number
			gb.UV[idx] = uv
			if gb.uv2 != nil {
				gb.uv2[idx] = uv2
			}
		}
	}
}

// shade looks up the materials of the pixels from lo to hi, once what shows in them is known.
func (gb *GBuffer) shade(lo, hi int) {
	var pMat *gbPart
	var baseBnd, mrBnd, roughBnd, emBnd image.Rectangle
	var baseW, baseH, mrW, mrH, roughW, roughH, emW, emH int
	seen := uint32(0)
	for idx := lo; idx < hi; idx++ {
		n := gb.part[idx]
		if n == 0 {
			continue
		}
		if n != seen {
			seen, pMat = n, gb.parts[n-1]
			baseW, baseH, mrW, mrH, roughW, roughH, emW, emH = 0, 0, 0, 0, 0, 0, 0, 0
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
		}
		uv, uv2 := gb.UV[idx], math3d.Vec2{}
		if pMat.hasUV2 {
			uv2 = gb.uv2[idx]
		}
		gb.HasUV[idx] = pMat.hasUV
		gb.ObjID[idx] = pMat.objID
		gb.MatID[idx] = pMat.matID
		gb.ObjCol[idx] = pMat.objCol
		gb.MatCol[idx] = pMat.matCol

		// Linear base color / albedo.
		lr, lg, lb := pMat.baseCol.X, pMat.baseCol.Y, pMat.baseCol.Z
		if pMat.hasUV && baseW > 0 && baseH > 0 {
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
		if pMat.hasUV {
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
		if pMat.hasUV && emW > 0 && emH > 0 {
			tr, tg, tb, _ := sampleTexRGBA16(pMat.emissiveTex, emBnd, emW, emH, pMat.emissiveUV.apply(uv, uv2))
			er *= srgbToLinearF32(float64(tr) / 65535.0)
			eg *= srgbToLinearF32(float64(tg) / 65535.0)
			eb *= srgbToLinearF32(float64(tb) / 65535.0)
		}
		gb.Emission[idx] = math3d.Vec3{X: er, Y: eg, Z: eb}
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
