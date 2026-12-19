package renderlookdev

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// DrawRigAndSceneGizmos overlays X-ray armature bones/joints (skeleton) and light/camera wireframe gizmos (gizmos) onto dst (*image.RGBA or *image.RGBA64).
func DrawRigAndSceneGizmos(dst image.Image, b *scenemodel.Built, cam *scene3d.Camera, fullW, fullH int, region image.Rectangle, skeleton, gizmos bool) {
	if dst == nil || b == nil || cam == nil || (!skeleton && !gizmos) {
		return
	}
	imB := dst.Bounds()
	w, h := imB.Dx(), imB.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	if fullW <= 0 || fullH <= 0 {
		fullW, fullH = w, h
	}
	vp := cam.ViewProj()
	fw, fh := float32(fullW), float32(fullH)
	offX, offY := float32(region.Min.X), float32(region.Min.Y)

	drawSeg := func(a, end math3d.Vec3, col color.RGBA) {
		ca := vp.MulVec4(a.Vec4(1))
		cb := vp.MulVec4(end.Vec4(1))
		const nearEps = float32(1e-4)
		if ca.W <= nearEps && cb.W <= nearEps {
			return
		}
		if ca.W < nearEps {
			t := (nearEps - ca.W) / (cb.W - ca.W)
			ca = math3d.Vec4{X: ca.X + (cb.X-ca.X)*t, Y: ca.Y + (cb.Y-ca.Y)*t, Z: ca.Z + (cb.Z-ca.Z)*t, W: nearEps}
		} else if cb.W < nearEps {
			t := (nearEps - cb.W) / (ca.W - cb.W)
			cb = math3d.Vec4{X: cb.X + (ca.X-cb.X)*t, Y: cb.Y + (ca.Y-cb.Y)*t, Z: cb.Z + (ca.Z-cb.Z)*t, W: nearEps}
		}
		sa := math3d.Vec3{X: (ca.X/ca.W+1)*0.5*fw - offX, Y: (1-ca.Y/ca.W)*0.5*fh - offY, Z: ca.Z / ca.W}
		sb := math3d.Vec3{X: (cb.X/cb.W+1)*0.5*fw - offX, Y: (1-cb.Y/cb.W)*0.5*fh - offY, Z: cb.Z / cb.W}
		drawDepthEdge(dst, nil, w, h, sa, sb, col, false)
	}

	drawPointDiamond := func(p math3d.Vec3, radiusPx int, col color.RGBA) {
		cp := vp.MulVec4(p.Vec4(1))
		if cp.W <= 1e-4 {
			return
		}
		sx := int(math.Round(float64((cp.X/cp.W+1)*0.5*fw - offX)))
		sy := int(math.Round(float64((1-cp.Y/cp.W)*0.5*fh - offY)))
		bounds := dst.Bounds()
		for dy := -radiusPx; dy <= radiusPx; dy++ {
			for dx := -radiusPx; dx <= radiusPx; dx++ {
				if gizmoAbs(dx)+gizmoAbs(dy) > radiusPx {
					continue
				}
				px, py := sx+dx, sy+dy
				if px < 0 || px >= w || py < 0 || py >= h {
					continue
				}
				PutOverlayPixel(dst, bounds.Min.X+px, bounds.Min.Y+py, col)
			}
		}
	}

	drawOctaBone := func(head, tail math3d.Vec3, col color.RGBA) {
		v := tail.Sub(head)
		length := v.Len()
		if length < 1e-5 {
			return
		}
		dir := v.Scale(1 / length)
		ref := math3d.Vec3{Y: 1}
		if math.Abs(float64(dir.Y)) > 0.9 {
			ref = math3d.Vec3{X: 1}
		}
		side1 := dir.Cross(ref).Norm()
		side2 := dir.Cross(side1).Norm()
		mid := head.Add(dir.Scale(length * 0.22))
		r := length * 0.09
		c0 := mid.Add(side1.Scale(r))
		c1 := mid.Add(side2.Scale(r))
		c2 := mid.Sub(side1.Scale(r))
		c3 := mid.Sub(side2.Scale(r))
		ring := [4]math3d.Vec3{c0, c1, c2, c3}
		for i := range 4 {
			drawSeg(head, ring[i], col)
			drawSeg(ring[i], tail, col)
			drawSeg(ring[i], ring[(i+1)%4], col)
		}
	}

	if skeleton {
		boneCol := color.RGBA{R: 50, G: 232, B: 255, A: 255}
		jointCol := color.RGBA{R: 255, G: 175, B: 40, A: 255}
		jointSet := make(map[*scene3d.Node]bool)
		addSkin := func(sk *scenemodel.Skin) {
			if sk == nil {
				return
			}
			for _, j := range sk.Joints {
				if j != nil {
					jointSet[j] = true
				}
			}
		}
		for _, sk := range b.Skins {
			addSkin(sk)
		}
		// Built.Skins lists only envelope skins; a glTF skin is reached through the drawables it deforms.
		for _, d := range b.Drawables {
			if d != nil && d.Node != nil && NodeVisible(d.Node) {
				addSkin(d.Skin)
			}
		}
		if len(jointSet) > 0 {
			for j := range jointSet {
				jp := j.WorldTransform().Pos
				drawPointDiamond(jp, 3, jointCol)
				if p := j.Parent(); p != nil && jointSet[p] {
					drawOctaBone(p.WorldTransform().Pos, jp, boneCol)
				}
			}
		} else {
			// Fallback for articulated non-skinned rigs: visualize parent-child links between scene objects.
			objNodes := make(map[*scene3d.Node]bool, len(b.Objects))
			for _, n := range b.Objects {
				if n != nil && NodeVisible(n) {
					objNodes[n] = true
				}
			}
			for n := range objNodes {
				p := n.Parent()
				if p != nil && objNodes[p] {
					pp := p.WorldTransform().Pos
					np := n.WorldTransform().Pos
					drawOctaBone(pp, np, boneCol)
					drawPointDiamond(pp, 2, jointCol)
					drawPointDiamond(np, 2, jointCol)
				}
			}
		}
	}

	if gizmos {
		// Derive gizmo visual scale from scene bounds so gizmos stay readable at any scene size.
		gScale := float32(0.35)
		if wb, ok := b.WorldBounds(); ok {
			diag := wb.Size().Len()
			if diag > 0 {
				gScale = max(float32(0.15), min(float32(1.5), diag*0.08))
			}
		}
		lightCol := color.RGBA{R: 255, G: 214, B: 70, A: 255}
		camCol := color.RGBA{R: 185, G: 165, B: 255, A: 255}

		for _, l := range b.Lights {
			if l == nil || l.Node == nil || !NodeVisible(l.Node) {
				continue
			}
			wm := l.Node.WorldMatrix()
			pos := wm.TransformPoint(math3d.Vec3{})
			fwd := wm.TransformDir(math3d.Vec3{Z: -1}).Norm()
			right := wm.TransformDir(math3d.Vec3{X: 1}).Norm()
			up := wm.TransformDir(math3d.Vec3{Y: 1}).Norm()
			drawPointDiamond(pos, 3, lightCol)

			switch l.Doc.Kind {
			case sceneformat.LightDirectional:
				// Sun disk ring + parallel light direction rays.
				r := gScale * 0.45
				const segs = 12
				for i := range segs {
					a0 := float64(i) * 2 * math.Pi / segs
					a1 := float64(i+1) * 2 * math.Pi / segs
					p0 := pos.Add(right.Scale(float32(math.Cos(a0)) * r)).Add(up.Scale(float32(math.Sin(a0)) * r))
					p1 := pos.Add(right.Scale(float32(math.Cos(a1)) * r)).Add(up.Scale(float32(math.Sin(a1)) * r))
					drawSeg(p0, p1, lightCol)
				}
				drawSeg(pos, pos.Add(fwd.Scale(gScale*2.2)), lightCol)
				drawSeg(pos.Add(right.Scale(r*0.6)), pos.Add(right.Scale(r*0.6)).Add(fwd.Scale(gScale*1.6)), lightCol)
				drawSeg(pos.Sub(right.Scale(r*0.6)), pos.Sub(right.Scale(r*0.6)).Add(fwd.Scale(gScale*1.6)), lightCol)
			case sceneformat.LightSpot:
				coneLen := gScale * 2.0
				halfAng := math3d.DegToRad(l.Doc.EffectiveOuterCone())
				coneR := coneLen * float32(math.Tan(float64(min(halfAng, math3d.DegToRad(80)))))
				baseCenter := pos.Add(fwd.Scale(coneLen))
				const segs = 12
				for i := range segs {
					a0 := float64(i) * 2 * math.Pi / segs
					a1 := float64(i+1) * 2 * math.Pi / segs
					p0 := baseCenter.Add(right.Scale(float32(math.Cos(a0)) * coneR)).Add(up.Scale(float32(math.Sin(a0)) * coneR))
					p1 := baseCenter.Add(right.Scale(float32(math.Cos(a1)) * coneR)).Add(up.Scale(float32(math.Sin(a1)) * coneR))
					drawSeg(p0, p1, lightCol)
					if i%3 == 0 {
						drawSeg(pos, p0, lightCol)
					}
				}
			case sceneformat.LightArea:
				sx := l.Doc.Size[0] * 0.5
				sy := l.Doc.Size[1] * 0.5
				if sx <= 0 {
					sx = gScale * 0.5
				}
				if sy <= 0 {
					sy = gScale * 0.5
				}
				c0 := pos.Sub(right.Scale(sx)).Sub(up.Scale(sy))
				c1 := pos.Add(right.Scale(sx)).Sub(up.Scale(sy))
				c2 := pos.Add(right.Scale(sx)).Add(up.Scale(sy))
				c3 := pos.Sub(right.Scale(sx)).Add(up.Scale(sy))
				drawSeg(c0, c1, lightCol)
				drawSeg(c1, c2, lightCol)
				drawSeg(c2, c3, lightCol)
				drawSeg(c3, c0, lightCol)
				drawSeg(pos, pos.Add(fwd.Scale(gScale*1.2)), lightCol)
			default: // point light starburst
				r := gScale * 0.55
				drawSeg(pos.Sub(math3d.Vec3{X: r}), pos.Add(math3d.Vec3{X: r}), lightCol)
				drawSeg(pos.Sub(math3d.Vec3{Y: r}), pos.Add(math3d.Vec3{Y: r}), lightCol)
				drawSeg(pos.Sub(math3d.Vec3{Z: r}), pos.Add(math3d.Vec3{Z: r}), lightCol)
			}
		}

		for _, cObj := range b.Cameras {
			if cObj == nil || cObj.Node == nil || !NodeVisible(cObj.Node) {
				continue
			}
			wm := cObj.Node.WorldMatrix()
			pos := wm.TransformPoint(math3d.Vec3{})
			if pos.Sub(cam.Pos).LenSq() < 1e-4 {
				// Skip the camera currently being rendered through.
				continue
			}
			fwd := wm.TransformDir(math3d.Vec3{Z: -1}).Norm()
			right := wm.TransformDir(math3d.Vec3{X: 1}).Norm()
			up := wm.TransformDir(math3d.Vec3{Y: 1}).Norm()
			fLen := gScale * 1.4
			halfH := fLen * 0.42
			halfW := halfH * 1.6
			center := pos.Add(fwd.Scale(fLen))
			bl := center.Sub(right.Scale(halfW)).Sub(up.Scale(halfH))
			br := center.Add(right.Scale(halfW)).Sub(up.Scale(halfH))
			tr := center.Add(right.Scale(halfW)).Add(up.Scale(halfH))
			tl := center.Sub(right.Scale(halfW)).Add(up.Scale(halfH))
			drawSeg(pos, bl, camCol)
			drawSeg(pos, br, camCol)
			drawSeg(pos, tr, camCol)
			drawSeg(pos, tl, camCol)
			drawSeg(bl, br, camCol)
			drawSeg(br, tr, camCol)
			drawSeg(tr, tl, camCol)
			drawSeg(tl, bl, camCol)
			// Top "up" triangle indicator (Blender camera convention).
			upPeak := center.Add(up.Scale(halfH * 1.55))
			drawSeg(tl, upPeak, camCol)
			drawSeg(tr, upPeak, camCol)
		}
	}
}

func gizmoAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func PutOverlayPixel(dst image.Image, x, y int, col color.RGBA) {
	switch im := dst.(type) {
	case *image.RGBA:
		off := im.PixOffset(x, y)
		im.Pix[off+0], im.Pix[off+1], im.Pix[off+2], im.Pix[off+3] = col.R, col.G, col.B, col.A
	case *image.RGBA64:
		off := im.PixOffset(x, y)
		r, g, b := uint16(col.R)*257, uint16(col.G)*257, uint16(col.B)*257
		im.Pix[off+0], im.Pix[off+1] = uint8(r>>8), uint8(r)
		im.Pix[off+2], im.Pix[off+3] = uint8(g>>8), uint8(g)
		im.Pix[off+4], im.Pix[off+5] = uint8(b>>8), uint8(b)
		im.Pix[off+6], im.Pix[off+7] = 0xff, 0xff
	}
}
