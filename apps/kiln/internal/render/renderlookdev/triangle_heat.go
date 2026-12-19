package renderlookdev

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TriangleHeat returns a triangle's heat from 0 to 1, or NaN for a triangle that is not flagged. drawable and part index b.Drawables and its Parts; tri counts the part's triangles in index order.
type TriangleHeat func(drawable, part, tri int) float64

// RenderTriangleHeat rasterizes every visible mesh triangle coloured by heat on the texel-density ramp, blue at 0 to red at 1, with unflagged triangles in neutral grey, lightly lit by view-space N·L like the other heatmaps. The bool reports an empty frame.
func RenderTriangleHeat(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, heat TriangleHeat) (*image.RGBA, bool) {
	if region.Empty() {
		region = image.Rect(0, 0, fullW, fullH)
	}
	w, h := region.Dx(), region.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := rendercore.Rgba8(rendercore.ClearColor)
	for i := 0; i < len(out.Pix); i += 4 {
		out.Pix[i+0], out.Pix[i+1], out.Pix[i+2], out.Pix[i+3] = bg.R, bg.G, bg.B, bg.A
	}
	if b == nil || cam == nil || w <= 0 || h <= 0 {
		return out, true
	}
	zbuf := make([]float32, w*h)
	for i := range zbuf {
		zbuf[i] = float32(math.Inf(1))
	}
	vp := cam.ViewProj()
	camRight := cam.Right().Norm()
	camUp := cam.Up().Norm()
	camBack := cam.Forward().Scale(-1).Norm()
	fw, fh := float32(fullW), float32(fullH)
	offX, offY := float32(region.Min.X), float32(region.Min.Y)
	const nearEps = float32(1e-4)
	drewAny := false
	for di, d := range b.Drawables {
		if d == nil || d.Node == nil || !NodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		mvp := vp.Mul(wm)
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			if len(m.Positions) < 3 {
				continue
			}
			indexed := len(m.Indices) >= 3
			triCount := len(m.Positions) / 3
			if indexed {
				triCount = len(m.Indices) / 3
			}
			for ti := range triCount {
				idx := [3]int{ti * 3, ti*3 + 1, ti*3 + 2}
				if indexed {
					idx = [3]int{int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])}
				}
				if idx[0] >= len(m.Positions) || idx[1] >= len(m.Positions) || idx[2] >= len(m.Positions) {
					continue
				}
				var tri [3]ClipVertex
				var wp [3]math3d.Vec3
				for k := range 3 {
					pos := m.Positions[idx[k]]
					wp[k] = wm.TransformPoint(pos)
					tri[k].Clip = mvp.MulVec4(pos.Vec4(1))
					tri[k].Pos = wp[k]
				}
				faceN, ok := TriNormal(wp[0], wp[1], wp[2])
				if !ok {
					continue
				}
				faceN = faceN.Norm()
				for k := range 3 {
					tri[k].Norm = faceN
				}
				if tri[0].Clip.W <= nearEps && tri[1].Clip.W <= nearEps && tri[2].Clip.W <= nearEps {
					continue
				}
				poly := ClipNearPlaneVerts(tri, nearEps)
				if len(poly) < 3 {
					continue
				}
				base := [3]uint8{150, 150, 150}
				if v := heat(di, pi, ti); !math.IsNaN(v) {
					// The texel-density ramp spans log2 ratios -2..2.
					base = texelDensityColor(math.Exp2(4*math.Max(0, math.Min(1, v))-2), 1, false)
				}
				for k := 1; k+1 < len(poly); k++ {
					if rasterizeLookdev(out, zbuf, w, h, fw, fh, offX, offY, poly[0], poly[k], poly[k+1], nil, func(_, _ int, _, n math3d.Vec3, _ math3d.Vec2, _ math3d.Vec3) color.RGBA {
						vn := math3d.Vec3{X: n.Dot(camRight), Y: n.Dot(camUp), Z: n.Dot(camBack)}
						if vn.LenSq() > 1e-12 {
							vn = vn.Norm()
						}
						return shadeTexelHeatmap(vn, base)
					}) {
						drewAny = true
					}
				}
			}
		}
	}
	return out, !drewAny
}
