package scenecore7

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// whiteLevel is the radiance a white surface may have without burning out.
	whiteLevel = 0.95
	// brightestShare is the part of the white surface whose light a model is exposed for, small enough to be where it is lit most and large enough not to be a splinter.
	brightestShare = 0.05
	// partSamples is about how many triangles of a part StudioLookOf looks at.
	partSamples = 4096
	// roughMetal is the roughness from which metal shows no shapes of the room, and polishedMetal the one up to which it shows all of them.
	roughMetal, polishedMetal = 0.28, 0.14
	// looseSurface is how many times the surface of a ball of its size a model may have before its parts shade each other, as furniture and figures do not, and furSurface how many times fur made of strands or shells has at least.
	looseSurface, furSurface = 4, 8
	// shadesItself is how many times the surface of a ball of its size a model has before its parts take light from each other, and mostShade the share they take from looseSurface times on, as fur does between its hairs.
	shadesItself, mostShade = 1.5, 0.2
	// liftLevel is how bright the liftShare of its surface on which a model is brightest shows in the default studio, a little under white, and mostLift how many times brighter than it is lit a dark model shows at most, so that it stays dark. whiteLift adds to that for a white one and metalLift for one of metal, which shows the room and not the key.
	liftLevel, liftShare, mostLift, whiteLift, metalLift = 0.96, 0.3, 1.5, 0.3, 0.25
	// blackFill is how much more light than others a model that is black all over gets from everything but the key, which makes it a third to half a stop brighter as a whole.
	blackFill = 0.9
)

// StudioLook is what the studio does for the model it shows. It follows from the model's surfaces and the rig, not from the camera, so it is the same for every view, and a run measures it once for all its frames.
type StudioLook struct {
	Exposure StudioExposure
	// Drawn, 0 to 1, is how much of a drawn room TracedStudio hangs around the model, for the polished metal in it.
	Drawn float32
	// Card, 0 to 1, is how much of the card that flat metal mirrors TracedStudio hangs there.
	Card float32
	// Glass, 0 to 1, is how much of the dark flags that draw the edges of glass TracedStudio puts up.
	Glass float32
}

// StudioExposure keeps the shading of white surfaces, which the lamps and the room of a studio light beyond what a picture can hold: it takes the light back, and rolls off what is left above a knee. The zero value leaves a picture as it is, and so does the exposure of a model without white.
type StudioExposure struct {
	scale, knee, clip float32
}

// Active reports whether e changes anything.
func (e StudioExposure) Active() bool { return e.scale > 0 }

// Expose is the linear colour c, multiplied by exposure, under an active e.
func (e StudioExposure) Expose(c math3d.Vec3, exposure float32) math3d.Vec3 {
	return math3d.Vec3{X: e.roll(c.X * exposure), Y: e.roll(c.Y * exposure), Z: e.roll(c.Z * exposure)}
}

// ToneMap is render3d.ApplyToneMap of the linear colour c under e.
func (e StudioExposure) ToneMap(c math3d.Vec3, opts render3d.ToneMapOptions) math3d.Vec3 {
	if e.Active() {
		c, opts.Exposure = e.Expose(c, opts.Exposure), 1
	}
	return render3d.ApplyToneMap(c, opts)
}

// Behind is the linear colour that shows as c under e, for a backdrop below the knee, which no lamp lights.
func (e StudioExposure) Behind(c math3d.Vec3) math3d.Vec3 {
	if !e.Active() {
		return c
	}
	return c.Scale(1 / e.scale)
}

// roll exposes v and bends what is above the knee toward 1, which it reaches at clip.
func (e StudioExposure) roll(v float32) float32 {
	v *= e.scale
	if !(v > e.knee) {
		return v
	}
	if v >= e.clip {
		return 1
	}
	room := 1 - e.knee
	t, top := (v-e.knee)/room, (e.clip-e.knee)/room
	return e.knee + room*t*(1+t/(top*top))/(1+t)
}

// exposureFor is the exposure for a model that shows white of radiance level over a share of 0 to 1 of its surface. A little white among other colours is rolled off where it is, and a white model is exposed for. Both grow from nothing with the level and the share. White fur, which fur of 1 stands for, keeps more of its light, or it would turn grey, since its hairs shade each other; and it has no highlights to leave room for. lift is how many times brighter than it is lit the whole model shows.
func exposureFor(level, share, fur, lift float32) StudioExposure {
	level *= lift
	if lift > 1.01 && !(level > whiteLevel && share > 0) {
		return StudioExposure{scale: lift, knee: 0.9, clip: 2.5}
	}
	if !(level > whiteLevel) || !(share > 0) {
		return StudioExposure{}
	}
	scale := float32(math.Pow(float64(whiteLevel/level), float64((0.7-0.35*fur)*softStep(share/0.25))))
	level *= scale
	knee := 1 - (0.55-0.25*fur)*softStep(share/0.05)*softStep((level-whiteLevel)/0.4)
	if scale*lift > 0.99 && scale*lift < 1.01 && knee > 0.97 {
		// Nothing the eye would see.
		return StudioExposure{}
	}
	return StudioExposure{scale: scale * lift, knee: min(knee, 0.99), clip: (2.5 - 0.9*fur) * level}
}

// StudioLookOf measures the look for b as it is lit now, or returns the zero look when b is not lit by a softbox room. A picture that is not bare, which shows the background of b, must have a plain backdrop, since a sky would darken with the model.
func StudioLookOf(b *scenemodel.Built, bare bool) StudioLook {
	_, room, ok := roomOf(b)
	if env := &b.Environment; !ok || !bare && env.SkyKind != "" && env.SkyKind != sceneformat.SkyColor {
		return StudioLook{}
	}
	lightOn, most := lightOnSurfaces(b, room.SkyCubemap)
	var patches, shown []patch
	var area, white, lit, albedo, metal, polished, glass, spread float64
	var middle math3d.Vec3
	eachSurface(b, func(s surface) {
		area += s.area
		// The running variance of where the surface is.
		off := s.at.Sub(middle)
		middle = middle.Add(off.Scale(float32(s.area / area)))
		spread += s.area * float64(off.Dot(s.at.Sub(middle)))
		light := lightOn(s.normal)
		if s.twoSided {
			light = max(light, lightOn(s.normal.Scale(-1)))
		}
		shown = append(shown, patch{light: light * s.albedo / math.Pi, area: s.area})
		if w := s.area * float64(softStep((s.albedo*most/math.Pi-0.85*whiteLevel)/(0.3*whiteLevel))); w > 0 {
			white += w
			patches = append(patches, patch{light: light, area: w})
			lit += w * float64(light)
			albedo += w * float64(light*s.albedo)
		}
		shows := s.area * float64(softStep((s.metal-0.5)/0.4))
		metal += shows
		polished += shows * float64(softStep((roughMetal-s.roughness)/(roughMetal-polishedMetal)))
		glass += s.area * float64(s.glass)
	})
	if !(area > 0) {
		return StudioLook{}
	}
	part := func(part float64) float32 { return softStep((float32(part/area) - 0.02) / 0.1) }
	// The card changes nothing but metal and gloss, so a handle of brass is enough for it. Through glass it would show behind the model as a white cloud.
	look := StudioLook{Drawn: part(polished), Card: softStep(float32(metal/area)/0.005) * (1 - part(glass)), Glass: part(glass)}
	ball := 4 * math.Pi * spread / area
	fur := softStep(float32((area/ball - looseSurface) / (furSurface - looseSurface)))
	lift, shade := float32(1), float32(0)
	if inDefaultStudio(b) {
		shade = mostShade * min(max(float32(area/ball-shadesItself)/(looseSurface-shadesItself), 0), 1)
		highest := mostLift + max(whiteLift*softStep(float32(white/area)/0.25), metalLift*softStep(float32(metal/area)/0.5))
		lift = min(max(liftLevel/max(brightest(shown, liftShare*area)*(1-shade), 1e-3), 1), highest)
	}
	if !scenecore5.AllToonShaded(b) && b.Environment.ToneMap.Operator == render3d.ToneMapNone {
		var level float32
		if lit > 0 {
			level = float32(albedo/lit) * brightest(patches, brightestShare*white) / math.Pi * (1 - shade*(1-fur))
		}
		look.Exposure = exposureFor(level, float32(white/area), fur, lift)
	}
	return look
}

// nearBlack is 0 for a model with less than a third of its surface near black and 1 from two thirds on.
func nearBlack(b *scenemodel.Built) float32 {
	var area, black float64
	eachSurface(b, func(s surface) {
		area += s.area
		black += s.area * float64(1-s.glass) * float64(softStep((0.06-luminance(s.color))/0.04))
	})
	if !(area > 0) {
		return 0
	}
	return softStep((float32(black/area) - 0.33) / 0.34)
}

// patch is a piece of a surface and how bright it is.
type patch struct {
	light float32
	area  float64
}

// brightest is the mean light of the brightest of patches that make up area.
func brightest(patches []patch, area float64) float32 {
	slices.SortStableFunc(patches, func(a, b patch) int { return cmp.Compare(b.light, a.light) })
	left := area
	var light float64
	for _, p := range patches {
		a := min(p.area, left)
		light += a * float64(p.light)
		if left -= a; left <= 0 {
			break
		}
	}
	return float32(light / area)
}

// lightOnSurfaces is the light that room and the lamps of b lay on a surface of normal n, and the most they lay on any surface.
func lightOnSurfaces(b *scenemodel.Built, room *render3d.HDRCubemap) (on func(n math3d.Vec3) float32, most float32) {
	var lamps []roomLamp
	for _, l := range b.Lights {
		if lamp, ok := lampOf(l); ok {
			lamps = append(lamps, lamp)
		}
	}
	type source struct{ toward, light math3d.Vec3 }
	var sources []source
	eachTexel(coarseRoom(room), func(c *[3]float32, toward math3d.Vec3, solid float32) {
		sources = append(sources, source{toward, math3d.Vec3{X: c[0], Y: c[1], Z: c[2]}.Scale(solid * b.Environment.IBLIntensity)})
	})
	// An odd size has a texel at each axis, which walls and floors face.
	laid := newRoom(9)
	eachTexel(laid, func(c *[3]float32, n math3d.Vec3, _ float32) {
		for _, s := range sources {
			c[0] += luminance(s.light) * max(0, s.toward.Dot(n))
		}
	})
	on = func(n math3d.Vec3) float32 {
		sum := laid.Sample(n)[0]
		for _, l := range lamps {
			sum += luminance(l.light) * max(0, l.toward.Dot(n))
		}
		return sum
	}
	eachTexel(laid, func(_ *[3]float32, n math3d.Vec3, _ float32) { most = max(most, on(n)) })
	return on, most
}

func luminance(c math3d.Vec3) float32 { return 0.2126*c.X + 0.7152*c.Y + 0.0722*c.Z }

// surface is a piece of a model: its area without what alpha cuts out, its middle, normal and colour, the luminance of the light it scatters back, how much it is metal, how rough and how much it lets through, and whether its back shows too.
type surface struct {
	area                            float64
	at, normal, color               math3d.Vec3
	albedo, metal, roughness, glass float32
	twoSided                        bool
}

// eachSurface calls f with samples of the lit surfaces of b that stand for all of them.
func eachSurface(b *scenemodel.Built, f func(surface)) {
	samplers := map[*scenemodel.Texture]*texsample.Sampler{}
	sampler := func(t *scenemodel.Texture) *texsample.Sampler {
		s, ok := samplers[t]
		if !ok {
			// A texture that cannot be decoded is reported where it is drawn.
			s, _ = texsample.New(t)
			samplers[t] = s
		}
		return s
	}
	var jm []math3d.Mat4
	for _, d := range b.Drawables {
		if d == nil || d.LODLevel() > 0 || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		front := float32(1)
		if d.Node.WorldMatrix().Det() < 0 {
			front = -1 // A mirrored part winds the other way.
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			m := &p.Material
			if m.Unlit || m.Shading == scenemodel.MaterialToon {
				continue
			}
			corners := len(p.Mesh.Indices)
			if corners == 0 {
				corners = len(p.Mesh.Positions)
			}
			at := scenecore6.PartWorldPositions(d, pi, &jm)
			base, rough, mixed := sampler(m.BaseColorTexture), sampler(m.RoughnessTexture), sampler(m.MetallicRoughnessTexture)
			// The coordinates each map is read at, which may be a second set or a transformed one.
			baseUV, mixedUV := sceneuvsets.Of(&p.Mesh, m, sceneuvsets.BaseColor), sceneuvsets.Of(&p.Mesh, m, sceneuvsets.MetallicRoughness)
			step := max(1, corners/3/partSamples)
			for t := 0; t+2 < corners; t += 3 * step {
				var v [3]int
				for k := range v {
					v[k] = t + k
					if len(p.Mesh.Indices) > 0 {
						v[k] = int(p.Mesh.Indices[t+k])
					}
				}
				s := surface{twoSided: m.DoubleSided, normal: at[v[1]].Sub(at[v[0]]).Cross(at[v[2]].Sub(at[v[0]]))}
				twice := s.normal.Len()
				if s.area = float64(twice) / 2 * float64(step); !(s.area > 0) {
					continue
				}
				s.normal = s.normal.Scale(front / twice)
				s.at = at[v[0]].Add(at[v[1]]).Add(at[v[2]]).Scale(1. / 3)
				alpha := m.BaseColor.W
				color := math3d.Vec3{X: m.BaseColor.X, Y: m.BaseColor.Y, Z: m.BaseColor.Z}
				if len(p.VertexColors) == len(at) {
					var c math3d.Vec4
					for _, i := range v {
						c = c.Add(p.VertexColors[i])
					}
					color = color.Mul(math3d.Vec3{X: c.X, Y: c.Y, Z: c.Z}.Scale(1. / 3))
					alpha *= c.W / 3
				}
				s.metal, s.roughness, s.glass = m.Metallic, m.Roughness, m.Transmission
				middle := func(uvs []math3d.Vec2) (float64, float64) {
					uv := uvs[v[0]].Add(uvs[v[1]]).Add(uvs[v[2]]).Scale(1. / 3)
					return float64(uv.X), float64(uv.Y)
				}
				if len(p.Mesh.UVs) == len(at) {
					if base != nil {
						x, y := middle(baseUV)
						c := base.Sample(x, y, true)
						color = color.Mul(math3d.Vec3{X: float32(c[0]), Y: float32(c[1]), Z: float32(c[2])})
						alpha *= float32(c[3])
					}
					if mixed != nil {
						x, y := middle(mixedUV)
						c := mixed.Sample(x, y, false)
						s.roughness, s.metal = s.roughness*float32(c[1]), s.metal*float32(c[2])
					}
					if rough != nil {
						x, y := middle(mixedUV)
						s.roughness *= float32(rough.Sample(x, y, false)[1])
					}
				}
				switch {
				case m.AlphaMode == render3d.AlphaMask:
					if alpha < m.AlphaCutoff {
						continue
					}
				case m.AlphaMode == render3d.AlphaBlend || m.AlphaHash:
					if !(alpha > 0) {
						continue
					}
					s.area *= float64(min(1, alpha))
				}
				s.color = color
				s.albedo = luminance(color) * (1 - s.metal) * (1 - m.Transmission)
				f(s)
			}
		}
	}
}
