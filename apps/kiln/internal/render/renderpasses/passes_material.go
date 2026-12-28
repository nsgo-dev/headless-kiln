package renderpasses

import (
	"image"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Cycles-style material, direct lighting decomposition, and motion vector AOV pass names.
const (
	PassRoughness   = "roughness"
	PassMetallic    = "metallic"
	PassEmission    = "emission"
	PassAlbedo      = "albedo"
	PassDiffuse     = "diffuse"
	PassSpecular    = "specular"
	PassVelocity    = "velocity"
	PassMotionAlias = "motion"
)

// NormalizePassName maps accepted pass aliases (such as "motion" -> "velocity") to their canonical pass name.
func NormalizePassName(pass string) string {
	if pass == PassMotionAlias {
		return PassVelocity
	}
	return pass
}

// VelocitySnapshot holds camera projection and per-part transforms/positions sampled at an adjacent time (t+dt, or t-dt when Backward is true) for computing screen-space motion vectors.
type VelocitySnapshot struct {
	ViewProj math3d.Mat4
	HasCam   bool
	Backward bool
	parts    map[velocityPartKey]velocityPartState
}

type velocityPartKey struct {
	drawable int
	part     int
}

type velocityPartState struct {
	worldMat math3d.Mat4
	skinned  []math3d.Vec3
}

// CaptureVelocitySnapshot records the camera projection and drawable part poses of b at its current posed time.
// Set backward to true when capturing the previous frame (t-dt) at the end of a non-looping clip.
func CaptureVelocitySnapshot(b *scenemodel.Built, cam *scene3d.Camera, backward bool) *VelocitySnapshot {
	snap := &VelocitySnapshot{
		Backward: backward,
		parts:    make(map[velocityPartKey]velocityPartState),
	}
	if cam != nil {
		snap.ViewProj = cam.ViewProj()
		snap.HasCam = true
	}
	if b == nil {
		return snap
	}
	for di, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !renderlookdev.NodeVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			part := &d.Parts[pi]
			m, wm := d.PosedMesh(pi)
			st := velocityPartState{worldMat: wm}
			if d.Skin != nil && part.Skin != nil && len(m.Positions) > 0 {
				wp := make([]math3d.Vec3, len(m.Positions))
				for i, p := range m.Positions {
					wp[i] = wm.TransformPoint(p)
				}
				st.skinned = wp
			}
			snap.parts[velocityPartKey{drawable: di, part: pi}] = st
		}
	}
	return snap
}

func (s *VelocitySnapshot) nextWorldPos(di, pi, vIdx int, localPos, fallbackWorld math3d.Vec3) math3d.Vec3 {
	if s == nil {
		return fallbackWorld
	}
	st, ok := s.parts[velocityPartKey{drawable: di, part: pi}]
	if !ok {
		return fallbackWorld
	}
	if len(st.skinned) > 0 && vIdx >= 0 && vIdx < len(st.skinned) {
		return st.skinned[vIdx]
	}
	return st.worldMat.TransformPoint(localPos)
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func renderRoughnessFromGBuffer(gb *GBuffer) (*image.RGBA, []PassChannel) {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	yCh := make([]float32, n)
	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+3] = 255
			continue
		}
		r := clamp01(gb.Roughness[i])
		yCh[i] = r
		g := UnitByte(r)
		img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = g, g, g, 255
	}
	return img, []PassChannel{{Name: "roughness.Y", Data: yCh}}
}

func renderMetallicFromGBuffer(gb *GBuffer) (*image.RGBA, []PassChannel) {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	yCh := make([]float32, n)
	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+3] = 255
			continue
		}
		m := clamp01(gb.Metallic[i])
		yCh[i] = m
		g := UnitByte(m)
		img.Pix[off+0], img.Pix[off+1], img.Pix[off+2], img.Pix[off+3] = g, g, g, 255
	}
	return img, []PassChannel{{Name: "metallic.Y", Data: yCh}}
}

// EmissionSRGB encodes a linear emissive colour as the emission pass's 8-bit sRGB pixel, each channel clipped to [0, 1].
func EmissionSRGB(e math3d.Vec3) (r, g, b uint8) {
	return linearToSRGBByte(e.X), linearToSRGBByte(e.Y), linearToSRGBByte(e.Z)
}

// UnitByte encodes a value in [0, 1] (clamped) as the roughness and metallic passes' 8-bit grey level.
func UnitByte(v float32) uint8 {
	return renderlookdev.ClampByte(float64(clamp01(v)) * 255)
}

func renderEmissionFromGBuffer(gb *GBuffer) (*image.RGBA, []PassChannel) {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	rCh := make([]float32, n)
	gCh := make([]float32, n)
	bCh := make([]float32, n)
	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+3] = 255
			continue
		}
		e := gb.Emission[i]
		rCh[i], gCh[i], bCh[i] = e.X, e.Y, e.Z
		img.Pix[off+0], img.Pix[off+1], img.Pix[off+2] = EmissionSRGB(e)
		img.Pix[off+3] = 255
	}
	return img, []PassChannel{
		{Name: "emission.R", Data: rCh},
		{Name: "emission.G", Data: gCh},
		{Name: "emission.B", Data: bCh},
	}
}

func renderAlbedoFromGBuffer(gb *GBuffer) (*image.RGBA, []PassChannel) {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	rCh := make([]float32, n)
	gCh := make([]float32, n)
	bCh := make([]float32, n)
	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+3] = 255
			continue
		}
		a := gb.Albedo[i]
		rCh[i], gCh[i], bCh[i] = a.X, a.Y, a.Z
		img.Pix[off+0] = linearToSRGBByte(a.X)
		img.Pix[off+1] = linearToSRGBByte(a.Y)
		img.Pix[off+2] = linearToSRGBByte(a.Z)
		img.Pix[off+3] = 255
	}
	return img, []PassChannel{
		{Name: "albedo.R", Data: rCh},
		{Name: "albedo.G", Data: gCh},
		{Name: "albedo.B", Data: bCh},
	}
}

// aovLight is a unified direct light representation extracted from Built.SceneLights().
type aovLight struct {
	kind       int // 0=directional, 1=point, 2=spot, 3=area
	pos        math3d.Vec3
	dir        math3d.Vec3 // unit direction light travels along (directional/spot/area)
	color      math3d.Vec3 // Color * Intensity
	lightRange float32
	angleScale float32
	angleOff   float32
}

const (
	aovLightDirectional = 0
	aovLightPoint       = 1
	aovLightSpot        = 2
	aovLightArea        = 3
)

func collectAOVLights(b *scenemodel.Built) []aovLight {
	if b == nil {
		return nil
	}
	rig, local := b.SceneLights()
	lights := make([]aovLight, 0, len(rig.Directional)+len(rig.Point)+len(rig.Spot)+len(local))
	for _, dl := range rig.Directional {
		if dl.Intensity <= 0 {
			continue
		}
		d := dl.Direction
		if d.LenSq() < 1e-12 {
			d = math3d.Vec3{Y: -1}
		} else {
			d = d.Norm()
		}
		lights = append(lights, aovLight{
			kind:  aovLightDirectional,
			dir:   d,
			color: dl.Color.Scale(dl.Intensity),
		})
	}
	for _, pl := range rig.Point {
		if pl.Intensity <= 0 {
			continue
		}
		lights = append(lights, aovLight{
			kind:       aovLightPoint,
			pos:        pl.Position,
			color:      pl.Color.Scale(pl.Intensity),
			lightRange: pl.Range,
		})
	}
	for _, sl := range rig.Spot {
		if sl.Intensity <= 0 {
			continue
		}
		d := sl.Direction
		if d.LenSq() < 1e-12 {
			d = math3d.Vec3{Y: -1}
		} else {
			d = d.Norm()
		}
		scale, off := sl.ConeScaleOffset()
		lights = append(lights, aovLight{
			kind:       aovLightSpot,
			pos:        sl.Position,
			dir:        d,
			color:      sl.Color.Scale(sl.Intensity),
			lightRange: sl.Range,
			angleScale: scale,
			angleOff:   off,
		})
	}
	for _, cl := range local {
		if cl.Intensity <= 0 {
			continue
		}
		d := cl.Direction
		if d.LenSq() < 1e-12 {
			d = math3d.Vec3{Y: -1}
		} else {
			d = d.Norm()
		}
		switch cl.Kind {
		case render3d.ClusterLightPoint:
			lights = append(lights, aovLight{
				kind:       aovLightPoint,
				pos:        cl.Position,
				color:      cl.Color.Scale(cl.Intensity),
				lightRange: cl.Range,
			})
		case render3d.ClusterLightSpot:
			denom := cl.InnerConeCos - cl.OuterConeCos
			if denom < 1e-4 {
				denom = 1e-4
			}
			scale := 1.0 / denom
			off := -cl.OuterConeCos * scale
			lights = append(lights, aovLight{
				kind:       aovLightSpot,
				pos:        cl.Position,
				dir:        d,
				color:      cl.Color.Scale(cl.Intensity),
				lightRange: cl.Range,
				angleScale: scale,
				angleOff:   off,
			})
		case render3d.ClusterLightArea:
			lights = append(lights, aovLight{
				kind:       aovLightArea,
				pos:        cl.Position,
				dir:        d,
				color:      cl.Color.Scale(cl.Intensity),
				lightRange: cl.Range,
			})
		}
	}
	return lights
}

// evalAOVLight computes the unit light vector L (surface -> light) and attenuated incident radiance at worldPos.
func evalAOVLight(l aovLight, worldPos math3d.Vec3) (L math3d.Vec3, radiance math3d.Vec3, ok bool) {
	switch l.kind {
	case aovLightDirectional:
		return l.dir.Scale(-1), l.color, true
	case aovLightPoint:
		toL := l.pos.Sub(worldPos)
		distSq := toL.LenSq()
		if distSq < 1e-12 {
			return math3d.Vec3{}, math3d.Vec3{}, false
		}
		att := render3d.PointLightAttenuation(distSq, l.lightRange)
		if att <= 0 {
			return math3d.Vec3{}, math3d.Vec3{}, false
		}
		return toL.Scale(1 / float32(math.Sqrt(float64(distSq)))), l.color.Scale(att), true
	case aovLightSpot:
		toL := l.pos.Sub(worldPos)
		distSq := toL.LenSq()
		if distSq < 1e-12 {
			return math3d.Vec3{}, math3d.Vec3{}, false
		}
		L = toL.Scale(1 / float32(math.Sqrt(float64(distSq))))
		att := render3d.PointLightAttenuation(distSq, l.lightRange) * render3d.SpotConeAttenuation(l.dir, L, l.angleScale, l.angleOff)
		if att <= 0 {
			return math3d.Vec3{}, math3d.Vec3{}, false
		}
		return L, l.color.Scale(att), true
	case aovLightArea:
		toL := l.pos.Sub(worldPos)
		distSq := toL.LenSq()
		if distSq < 1e-12 {
			return math3d.Vec3{}, math3d.Vec3{}, false
		}
		L = toL.Scale(1 / float32(math.Sqrt(float64(distSq))))
		// One-sided emitter cosine along l.dir.
		emitCos := l.dir.Dot(L.Scale(-1))
		if emitCos <= 0 {
			return math3d.Vec3{}, math3d.Vec3{}, false
		}
		att := render3d.PointLightAttenuation(distSq, l.lightRange) * emitCos
		if att <= 0 {
			return math3d.Vec3{}, math3d.Vec3{}, false
		}
		return L, l.color.Scale(att), true
	default:
		return math3d.Vec3{}, math3d.Vec3{}, false
	}
}

func renderDiffuseFromGBuffer(gb *GBuffer, b *scenemodel.Built) (*image.RGBA, []PassChannel) {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	rCh := make([]float32, n)
	gCh := make([]float32, n)
	bCh := make([]float32, n)
	lights := collectAOVLights(b)
	const invPi = float32(1.0 / math.Pi)

	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+3] = 255
			continue
		}
		pos := gb.Pos[i]
		norm := gb.Normal[i]
		var acc math3d.Vec3
		for _, l := range lights {
			L, rad, ok := evalAOVLight(l, pos)
			if !ok {
				continue
			}
			ndotl := norm.Dot(L)
			if ndotl <= 0 {
				continue
			}
			acc = acc.Add(rad.Scale(ndotl * invPi))
		}
		rCh[i], gCh[i], bCh[i] = acc.X, acc.Y, acc.Z
		img.Pix[off+0] = linearToSRGBByte(acc.X)
		img.Pix[off+1] = linearToSRGBByte(acc.Y)
		img.Pix[off+2] = linearToSRGBByte(acc.Z)
		img.Pix[off+3] = 255
	}
	return img, []PassChannel{
		{Name: "diffuse.R", Data: rCh},
		{Name: "diffuse.G", Data: gCh},
		{Name: "diffuse.B", Data: bCh},
	}
}

func renderSpecularFromGBuffer(gb *GBuffer, b *scenemodel.Built, cam *scene3d.Camera) (*image.RGBA, []PassChannel) {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	rCh := make([]float32, n)
	gCh := make([]float32, n)
	bCh := make([]float32, n)
	lights := collectAOVLights(b)
	var camPos math3d.Vec3
	if cam != nil {
		camPos = cam.Pos
	}
	const pi = float32(math.Pi)

	for i := range n {
		off := i * 4
		if !gb.Hit[i] {
			img.Pix[off+3] = 255
			continue
		}
		pos := gb.Pos[i]
		norm := gb.Normal[i]
		V := camPos.Sub(pos)
		if V.LenSq() > 1e-12 {
			V = V.Norm()
		} else {
			V = math3d.Vec3{Z: 1}
		}
		ndotv := norm.Dot(V)
		if ndotv < 1e-4 {
			ndotv = 1e-4
		}

		rough := clamp01(gb.Roughness[i])
		if rough < 0.04 {
			rough = 0.04
		}
		metal := clamp01(gb.Metallic[i])
		albedo := gb.Albedo[i]
		f0 := math3d.Vec3{
			X: 0.04*(1-metal) + albedo.X*metal,
			Y: 0.04*(1-metal) + albedo.Y*metal,
			Z: 0.04*(1-metal) + albedo.Z*metal,
		}

		alpha := rough * rough
		a2 := alpha * alpha
		k := (rough + 1) * (rough + 1) / 8.0
		gV := ndotv / (ndotv*(1-k) + k)

		var acc math3d.Vec3
		for _, l := range lights {
			L, rad, ok := evalAOVLight(l, pos)
			if !ok {
				continue
			}
			ndotl := norm.Dot(L)
			if ndotl <= 0 {
				continue
			}
			H := V.Add(L)
			if H.LenSq() < 1e-12 {
				continue
			}
			H = H.Norm()
			ndoth := norm.Dot(H)
			if ndoth < 0 {
				ndoth = 0
			}
			vdoth := V.Dot(H)
			if vdoth < 0 {
				vdoth = 0
			}

			// GGX / Trowbridge-Reitz NDF.
			dDenom := ndoth*ndoth*(a2-1) + 1
			D := a2 / (pi * dDenom * dDenom)

			// Smith-Schlick GGX geometry term.
			gL := ndotl / (ndotl*(1-k) + k)
			G := gV * gL

			// Schlick Fresnel.
			om := 1 - vdoth
			om2 := om * om
			om5 := om2 * om2 * om
			fR := f0.X + (1-f0.X)*om5
			fG := f0.Y + (1-f0.Y)*om5
			fB := f0.Z + (1-f0.Z)*om5

			denom := 4 * ndotv * ndotl
			if denom < 1e-5 {
				denom = 1e-5
			}
			scale := (D * G / denom) * ndotl
			acc.X += fR * rad.X * scale
			acc.Y += fG * rad.Y * scale
			acc.Z += fB * rad.Z * scale
		}

		rCh[i], gCh[i], bCh[i] = acc.X, acc.Y, acc.Z
		img.Pix[off+0] = linearToSRGBByte(acc.X)
		img.Pix[off+1] = linearToSRGBByte(acc.Y)
		img.Pix[off+2] = linearToSRGBByte(acc.Z)
		img.Pix[off+3] = 255
	}
	return img, []PassChannel{
		{Name: "specular.R", Data: rCh},
		{Name: "specular.G", Data: gCh},
		{Name: "specular.B", Data: bCh},
	}
}

func renderVelocityFromGBuffer(gb *GBuffer, cam *scene3d.Camera, snap *VelocitySnapshot, fullW, fullH int, region image.Rectangle) (*image.RGBA, []PassChannel) {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	xCh := make([]float32, n)
	yCh := make([]float32, n)

	var nextVP math3d.Mat4
	hasMotion := snap != nil && (snap.HasCam || len(snap.parts) > 0)
	if snap != nil && snap.HasCam {
		nextVP = snap.ViewProj
	} else if cam != nil {
		nextVP = cam.ViewProj()
	}

	fw, fh := float32(fullW), float32(fullH)
	if fw <= 0 {
		fw = float32(gb.W)
	}
	if fh <= 0 {
		fh = float32(gb.H)
	}
	offX, offY := float32(region.Min.X), float32(region.Min.Y)

	// Scale for 0.5-centered 8-bit PNG visualization: ±scale pixels maps to [0, 1].
	visScale := float32(max(gb.W, gb.H)) * 0.05
	if visScale < 4.0 {
		visScale = 4.0
	}
	invTwoScale := 1.0 / (2.0 * visScale)

	for y := range gb.H {
		curY := float32(y) + 0.5 + offY
		for x := range gb.W {
			i := y*gb.W + x
			off := i * 4
			var dx, dy float32
			if gb.Hit[i] && hasMotion {
				curX := float32(x) + 0.5 + offX
				targetPos := gb.Pos[i]
				if gb.HasNextPos {
					targetPos = gb.NextPos[i]
				}
				nc := nextVP.MulVec4(targetPos.Vec4(1))
				if nc.W > 1e-4 {
					invW := 1.0 / nc.W
					nx := (nc.X*invW + 1) * 0.5 * fw
					ny := (1 - nc.Y*invW) * 0.5 * fh
					if snap.Backward {
						dx = curX - nx
						dy = curY - ny
					} else {
						dx = nx - curX
						dy = ny - curY
					}
				}
			}
			xCh[i], yCh[i] = dx, dy
			u := clamp01(0.5 + dx*invTwoScale)
			v := clamp01(0.5 + dy*invTwoScale)
			img.Pix[off+0] = renderlookdev.ClampByte(float64(u) * 255)
			img.Pix[off+1] = renderlookdev.ClampByte(float64(v) * 255)
			img.Pix[off+2] = 0
			img.Pix[off+3] = 255
		}
	}
	return img, []PassChannel{
		{Name: "velocity.X", Data: xCh},
		{Name: "velocity.Y", Data: yCh},
	}
}
