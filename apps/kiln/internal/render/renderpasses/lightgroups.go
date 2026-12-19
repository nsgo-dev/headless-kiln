package renderpasses

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// LightGroupPass holds one light's direct-lighting contribution (diffuse * albedo + GGX specular)
// split out as an independent relighting pass.
type LightGroupPass struct {
	Name     string        // unique filename-safe light name (e.g. "key", "fill", "directional_1")
	Type     string        // "directional", "point", "spot" or "area"
	Image    *image.RGBA   // 8-bit sRGB image
	Linear   *LinearImage  // linear HDR float32 RGBA image
	Channels []PassChannel // named float32 channels ("light_<name>.R/G/B")
}

type namedAOVLight struct {
	name     string
	typeName string
	light    aovLight
}

func lightKindName(kind int) string {
	switch kind {
	case aovLightDirectional:
		return "directional"
	case aovLightPoint:
		return "point"
	case aovLightSpot:
		return "spot"
	case aovLightArea:
		return "area"
	default:
		return "light"
	}
}

// sanitizeLightGroupName converts a light object/node name into a clean filename-safe identifier.
func sanitizeLightGroupName(raw string) string {
	var b strings.Builder
	b.Grow(len(raw))
	lastUnderscore := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
			lastUnderscore = false
		} else if !lastUnderscore && b.Len() > 0 {
			b.WriteByte('_')
			lastUnderscore = true
		}
	}
	return strings.Trim(b.String(), "_-")
}

func sceneLightLabel(l *scenemodel.Light) string {
	if l == nil {
		return ""
	}
	if l.Object != "" && l.ModelNode != "" {
		return l.Object + "_" + l.ModelNode
	}
	if l.Object != "" {
		return l.Object
	}
	return l.ModelNode
}

// collectNamedAOVLights pairs every active light returned by b.SceneLights() with its scene name
// from b.Lights (preserving Built.SceneLights()'s shadowed-first ordering per light kind).
func collectNamedAOVLights(b *scenemodel.Built) []namedAOVLight {
	if b == nil {
		return nil
	}
	// Collect visible, positive-intensity light labels from b.Lights in the exact order
	// Built.SceneLights() populates rig and local: shadowed casters first, then unshadowed.
	var (
		dirShadow, dirPlain     []string
		pointShadow, pointPlain []string
		spotShadow, spotPlain   []string
		areaNames               []string
	)
	for _, l := range b.Lights {
		if l == nil || l.Node == nil || !renderlookdev.NodeVisible(l.Node) || l.Doc.EffectiveIntensity() <= 0 {
			continue
		}
		label := sceneLightLabel(l)
		switch l.Doc.Kind {
		case sceneformat.LightDirectional:
			if l.Doc.Shadows {
				dirShadow = append(dirShadow, label)
			} else {
				dirPlain = append(dirPlain, label)
			}
		case sceneformat.LightPoint:
			if l.Doc.Shadows {
				pointShadow = append(pointShadow, label)
			} else {
				pointPlain = append(pointPlain, label)
			}
		case sceneformat.LightSpot:
			if l.Doc.Shadows {
				spotShadow = append(spotShadow, label)
			} else {
				spotPlain = append(spotPlain, label)
			}
		case sceneformat.LightArea:
			areaNames = append(areaNames, label)
		}
	}

	dirQueue := append(dirShadow, dirPlain...)
	pointQueue := append(pointShadow, pointPlain...)
	spotQueue := append(spotShadow, spotPlain...)
	areaQueue := areaNames

	popName := func(q *[]string) string {
		if len(*q) == 0 {
			return ""
		}
		s := (*q)[0]
		*q = (*q)[1:]
		return s
	}

	rig, local := b.SceneLights()
	used := make(map[string]int)
	kindCount := make(map[int]int)
	uniqueName := func(raw string, kind int) string {
		kindCount[kind]++
		base := sanitizeLightGroupName(raw)
		if base == "" {
			base = fmt.Sprintf("%s_%d", lightKindName(kind), kindCount[kind])
		}
		used[base]++
		if used[base] == 1 {
			return base
		}
		candidate := fmt.Sprintf("%s_%d", base, used[base])
		for used[candidate] > 0 {
			used[base]++
			candidate = fmt.Sprintf("%s_%d", base, used[base])
		}
		used[candidate] = 1
		return candidate
	}

	out := make([]namedAOVLight, 0, len(rig.Directional)+len(rig.Point)+len(rig.Spot)+len(local))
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
		raw := popName(&dirQueue)
		out = append(out, namedAOVLight{
			name:     uniqueName(raw, aovLightDirectional),
			typeName: "directional",
			light: aovLight{
				kind:  aovLightDirectional,
				dir:   d,
				color: dl.Color.Scale(dl.Intensity),
			},
		})
	}
	for _, pl := range rig.Point {
		if pl.Intensity <= 0 {
			continue
		}
		raw := popName(&pointQueue)
		out = append(out, namedAOVLight{
			name:     uniqueName(raw, aovLightPoint),
			typeName: "point",
			light: aovLight{
				kind:       aovLightPoint,
				pos:        pl.Position,
				color:      pl.Color.Scale(pl.Intensity),
				lightRange: pl.Range,
			},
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
		raw := popName(&spotQueue)
		out = append(out, namedAOVLight{
			name:     uniqueName(raw, aovLightSpot),
			typeName: "spot",
			light: aovLight{
				kind:       aovLightSpot,
				pos:        sl.Position,
				dir:        d,
				color:      sl.Color.Scale(sl.Intensity),
				lightRange: sl.Range,
				angleScale: scale,
				angleOff:   off,
			},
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
			raw := popName(&pointQueue)
			out = append(out, namedAOVLight{
				name:     uniqueName(raw, aovLightPoint),
				typeName: "point",
				light: aovLight{
					kind:       aovLightPoint,
					pos:        cl.Position,
					color:      cl.Color.Scale(cl.Intensity),
					lightRange: cl.Range,
				},
			})
		case render3d.ClusterLightSpot:
			denom := cl.InnerConeCos - cl.OuterConeCos
			if denom < 1e-4 {
				denom = 1e-4
			}
			scale := 1.0 / denom
			off := -cl.OuterConeCos * scale
			raw := popName(&spotQueue)
			out = append(out, namedAOVLight{
				name:     uniqueName(raw, aovLightSpot),
				typeName: "spot",
				light: aovLight{
					kind:       aovLightSpot,
					pos:        cl.Position,
					dir:        d,
					color:      cl.Color.Scale(cl.Intensity),
					lightRange: cl.Range,
					angleScale: scale,
					angleOff:   off,
				},
			})
		case render3d.ClusterLightArea:
			raw := popName(&areaQueue)
			out = append(out, namedAOVLight{
				name:     uniqueName(raw, aovLightArea),
				typeName: "area",
				light: aovLight{
					kind:       aovLightArea,
					pos:        cl.Position,
					dir:        d,
					color:      cl.Color.Scale(cl.Intensity),
					lightRange: cl.Range,
				},
			})
		}
	}
	return out
}

// RenderLightGroups splits direct lighting (energy-conserving diffuse * albedo + GGX specular)
// into one deterministic pass per active scene light using the software G-buffer.
func RenderLightGroups(b *scenemodel.Built, cam *scene3d.Camera, opts PassOptions) ([]LightGroupPass, error) {
	if cam == nil {
		return nil, fmt.Errorf("render: nil camera")
	}
	lights := collectNamedAOVLights(b)
	if len(lights) == 0 {
		return nil, nil
	}
	region := opts.Region
	if region.Empty() {
		region = image.Rect(0, 0, opts.W, opts.H)
	}
	gb := RenderGBuffer(b, cam, opts.W, opts.H, region)
	camPos := cam.Pos

	groups := make([]LightGroupPass, len(lights))
	for li, nl := range lights {
		groups[li] = renderSingleLightGroup(gb, nl, camPos)
	}
	return groups, nil
}

func renderSingleLightGroup(gb *GBuffer, nl namedAOVLight, camPos math3d.Vec3) LightGroupPass {
	n := gb.W * gb.H
	img := image.NewRGBA(image.Rect(0, 0, gb.W, gb.H))
	lin := &LinearImage{
		Width:  gb.W,
		Height: gb.H,
		Pix:    make([]float32, n*4),
	}
	rCh := make([]float32, n)
	gCh := make([]float32, n)
	bCh := make([]float32, n)

	const pi = float32(math.Pi)
	const invPi = float32(1.0 / math.Pi)

	for i := range n {
		off := i * 4
		lin.Pix[off+3] = 1.0
		img.Pix[off+3] = 255
		if !gb.Hit[i] {
			continue
		}
		pos := gb.Pos[i]
		L, rad, ok := evalAOVLight(nl.light, pos)
		if !ok {
			continue
		}
		norm := gb.Normal[i]
		ndotl := norm.Dot(L)
		if ndotl <= 0 {
			continue
		}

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

		H := V.Add(L)
		var fR, fG, fB float32 = f0.X, f0.Y, f0.Z
		var specScale float32
		if H.LenSq() >= 1e-12 {
			H = H.Norm()
			ndoth := max(float32(0), norm.Dot(H))
			vdoth := max(float32(0), V.Dot(H))

			alpha := rough * rough
			a2 := alpha * alpha
			dDenom := ndoth*ndoth*(a2-1) + 1
			D := a2 / (pi * dDenom * dDenom)

			k := (rough + 1) * (rough + 1) / 8.0
			gV := ndotv / (ndotv*(1-k) + k)
			gL := ndotl / (ndotl*(1-k) + k)
			G := gV * gL

			om := 1 - vdoth
			om2 := om * om
			om5 := om2 * om2 * om
			fR = f0.X + (1-f0.X)*om5
			fG = f0.Y + (1-f0.Y)*om5
			fB = f0.Z + (1-f0.Z)*om5

			denom := max(float32(1e-5), 4*ndotv*ndotl)
			specScale = (D * G / denom) * ndotl
		}

		kdR := (1 - fR) * (1 - metal)
		kdG := (1 - fG) * (1 - metal)
		kdB := (1 - fB) * (1 - metal)

		outR := (kdR*albedo.X*invPi*ndotl + fR*specScale) * rad.X
		outG := (kdG*albedo.Y*invPi*ndotl + fG*specScale) * rad.Y
		outB := (kdB*albedo.Z*invPi*ndotl + fB*specScale) * rad.Z

		rCh[i], gCh[i], bCh[i] = outR, outG, outB
		lin.Pix[off+0], lin.Pix[off+1], lin.Pix[off+2] = outR, outG, outB
		img.Pix[off+0] = linearToSRGBByte(outR)
		img.Pix[off+1] = linearToSRGBByte(outG)
		img.Pix[off+2] = linearToSRGBByte(outB)
	}

	prefix := "light_" + nl.name
	return LightGroupPass{
		Name:   nl.name,
		Type:   nl.typeName,
		Image:  img,
		Linear: lin,
		Channels: []PassChannel{
			{Name: prefix + ".R", Data: rCh},
			{Name: prefix + ".G", Data: gCh},
			{Name: prefix + ".B", Data: bCh},
		},
	}
}
