package render

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// ShadingWeights colours every skinned vertex by its joint weights, each joint in its WeightColor, so a vertex owned by one joint shows that joint's colour and one shared between joints a blend of theirs.
const ShadingWeights = "weights"

// weightPalette is the fixed table of joint colours, sRGB, which joint index k takes entry k mod its length of: long enough for a quadruped rig's 26 bones, with neighbouring indices, usually a parent and its child, differing in hue.
var weightPalette = [...][3]uint8{
	{230, 25, 75}, {60, 180, 75}, {67, 99, 216}, {245, 130, 49}, {145, 30, 180},
	{66, 212, 244}, {240, 50, 230}, {191, 239, 69}, {250, 190, 212}, {70, 153, 144},
	{220, 190, 255}, {154, 99, 36}, {255, 250, 200}, {128, 0, 0}, {170, 255, 195},
	{128, 128, 0}, {255, 216, 177}, {0, 0, 117}, {255, 225, 25}, {255, 255, 255},
	{0, 128, 128}, {255, 105, 180}, {100, 149, 237}, {210, 105, 30}, {0, 100, 0},
	{255, 140, 0}, {75, 0, 130}, {173, 216, 230}, {139, 69, 19}, {46, 139, 87},
	{255, 20, 147}, {112, 128, 144},
}

// unskinnedColour is the colour of a part without a skin.
var unskinnedColour = [3]uint8{128, 128, 128}

// WeightColor is the sRGB colour ShadingWeights gives joint index joint of a skin.
func WeightColor(joint int) [3]uint8 { return weightPalette[joint%len(weightPalette)] }

// WeightColorHex is WeightColor as "#rrggbb".
func WeightColorHex(joint int) string {
	c := WeightColor(joint)
	return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2])
}

// RenderSkinWeights renders every visible mesh in the colour of its joint weights (ShadingWeights) interpolated across each triangle, shaded by the clay MatCap's key light as RenderTinted is. A skinned vertex is placed where its joints put it, by linear blend skinning with the joints' current world matrices, so a posed frame shows the weights where the mesh bends; a part without a skin is grey at its node.
func RenderSkinWeights(b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle) (*image.RGBA, bool) {
	if region.Empty() {
		region = image.Rect(0, 0, fullW, fullH)
	}
	w, h := region.Dx(), region.Dy()
	out := image.NewRGBA(image.Rect(0, 0, w, h))
	bg := rgba8(ClearColor)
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
	var joints []math3d.Mat4

	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeVisible(d.Node) {
			continue
		}
		wm := d.Node.WorldMatrix()
		nMat := lookdevNormalMatrix(wm)
		joints = d.Skin.JointMatrices(joints, nil)
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			n := len(m.Positions)
			if n < 3 {
				continue
			}
			ps := d.Parts[pi].Skin
			skinned := d.Skin != nil && ps != nil && len(ps.Joints) == n && len(ps.Weights) == n
			hasNorm := len(m.Normals) == n
			pos := make([]math3d.Vec3, n)
			norm := make([]math3d.Vec3, n)
			tint := make([]math3d.Vec3, n)
			for v, p := range m.Positions {
				var nv math3d.Vec3
				if hasNorm {
					nv = m.Normals[v]
				}
				if !skinned {
					pos[v] = wm.TransformPoint(p)
					norm[v] = mulNormMat(nMat, nv)
					tint[v] = math3d.Vec3{X: float32(unskinnedColour[0]), Y: float32(unskinnedColour[1]), Z: float32(unskinnedColour[2])}
					continue
				}
				ws := [4]float32{ps.Weights[v].X, ps.Weights[v].Y, ps.Weights[v].Z, ps.Weights[v].W}
				var sum float32
				for k, wt := range ws {
					j := int(ps.Joints[v][k])
					if wt <= 0 || j >= len(joints) {
						continue
					}
					sum += wt
					jm := joints[j]
					pos[v] = pos[v].Add(jm.TransformPoint(p).Scale(wt))
					norm[v] = norm[v].Add(jm.TransformPoint(nv).Sub(jm.TransformPoint(math3d.Vec3{})).Scale(wt))
					c := WeightColor(j)
					tint[v] = tint[v].Add(math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])}.Scale(wt))
				}
				if sum <= 0 {
					pos[v] = wm.TransformPoint(p)
					norm[v] = mulNormMat(nMat, nv)
					tint[v] = math3d.Vec3{X: float32(unskinnedColour[0]), Y: float32(unskinnedColour[1]), Z: float32(unskinnedColour[2])}
					continue
				}
				pos[v], tint[v] = pos[v].Scale(1/sum), tint[v].Scale(1/sum)
			}
			indexed := len(m.Indices) >= 3
			triCount := n / 3
			if indexed {
				triCount = len(m.Indices) / 3
			}
			for ti := range triCount {
				idx := [3]int{ti * 3, ti*3 + 1, ti*3 + 2}
				if indexed {
					idx = [3]int{int(m.Indices[ti*3]), int(m.Indices[ti*3+1]), int(m.Indices[ti*3+2])}
				}
				if idx[0] >= n || idx[1] >= n || idx[2] >= n {
					continue
				}
				faceN, ok := triNormal(pos[idx[0]], pos[idx[1]], pos[idx[2]])
				if !ok {
					continue
				}
				faceN = faceN.Norm()
				var tri [3]clipVertex
				for k, vi := range idx {
					tri[k].clip = vp.MulVec4(pos[vi].Vec4(1))
					tri[k].pos = pos[vi]
					tri[k].col = tint[vi]
					tri[k].norm = faceN
					if norm[vi].LenSq() > 1e-12 {
						tri[k].norm = norm[vi].Norm()
					}
				}
				if tri[0].clip.W <= nearEps && tri[1].clip.W <= nearEps && tri[2].clip.W <= nearEps {
					continue
				}
				poly := clipNearPlaneVerts(tri, nearEps)
				for k := 1; k+1 < len(poly); k++ {
					if rasterizeLookdev(out, zbuf, w, h, fw, fh, offX, offY, poly[0], poly[k], poly[k+1], nil, func(_, _ int, _, n math3d.Vec3, _ math3d.Vec2, c math3d.Vec3) color.RGBA {
						vn := math3d.Vec3{X: n.Dot(camRight), Y: n.Dot(camUp), Z: n.Dot(camBack)}
						if vn.LenSq() > 1e-12 {
							vn = vn.Norm()
						}
						return sampleTint(vn, [3]uint8{clampByte(float64(c.X)), clampByte(float64(c.Y)), clampByte(float64(c.Z))})
					}) {
						drewAny = true
					}
				}
			}
		}
	}
	return out, !drewAny
}
