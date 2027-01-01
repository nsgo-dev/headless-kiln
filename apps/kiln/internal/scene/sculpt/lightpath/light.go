package lightpath

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type lightKind uint8

const (
	sun lightKind = iota
	bulb
	panel
)

// Light is a light of the scene, in the units kiln bake's lightmaps and the renderer share: a sun of intensity 1 gives a white matte surface facing it a radiance of 1/pi. One with a size is a shape rays can hit.
type Light struct {
	// Indirect lights only what the surfaces it reaches pass on, as a light whose direct light the renderer adds.
	Indirect bool

	kind   lightKind
	pos    vec
	dir    vec // the way the light shines
	color  vec // times the intensity
	reach  float64
	spot   bool
	cone   [2]float32
	radius float64
	cos    float64 // cosine of a sun's angular radius
	u, v   vec     // a panel's half sides
	disk   bool
	area   float64
	spread float64 // cosine of the half angle a panel shines into
}

// Sun returns a directional light shining along dir with color times its intensity.
func Sun(dir, color [3]float64) Light { return Light{kind: sun, dir: unit(dir), color: color, cos: 1} }

// NewLight converts l at its node's world transform, and reports false for a light that lights nothing by itself: a portal, a hemisphere fill or one without intensity. Its projected image, if it has one, is left out.
func NewLight(l *scenemodel.Light) (Light, bool) {
	intensity := float64(l.Doc.EffectiveIntensity())
	if intensity <= 0 || l.Doc.Kind == sceneformat.LightHemisphere || l.Doc.Portal {
		return Light{}, false
	}
	// NSGo Game resolves a light's CSS color and temperature only inside SceneLights, which scales nothing of a directional light.
	plain := l.Doc
	plain.Kind, plain.Fade = sceneformat.LightDirectional, sceneformat.FadeSettings{}
	node := scene3d.NewNode("")
	rig, _ := (&scenemodel.Built{Lights: []*scenemodel.Light{{Node: node, Doc: plain}}}).SceneLights()
	if len(rig.Directional) == 0 {
		return Light{}, false
	}
	wt := l.Node.WorldTransform()
	rot := wt.Rot.Norm()
	out := Light{
		pos:   vec64(wt.Pos),
		dir:   unit(vec64(rot.RotateVec3(math3d.Vec3Forward()))),
		color: scale(vec64(rig.Directional[0].Color), intensity),
		reach: float64(l.Doc.Range),
		cos:   1,
	}
	switch l.Doc.Kind {
	case sceneformat.LightPoint, sceneformat.LightSpot:
		out.kind = bulb
		out.radius = float64(l.Doc.Radius)
		if l.Doc.Kind == sceneformat.LightSpot {
			out.spot = true
			out.cone[0], out.cone[1] = render3d.SpotLight{
				InnerConeAngle: math3d.DegToRad(l.Doc.InnerCone),
				OuterConeAngle: math3d.DegToRad(l.Doc.EffectiveOuterCone()),
			}.ConeScaleOffset()
		}
	case sceneformat.LightArea:
		out.kind = panel
		w := 0.5 * float64(l.Doc.Size[0]) * math.Abs(float64(wt.Scale.X))
		h := 0.5 * float64(l.Doc.Size[1]) * math.Abs(float64(wt.Scale.Y))
		out.u = scale(unit(vec64(rot.RotateVec3(math3d.Vec3Right()))), w)
		out.v = scale(unit(vec64(rot.RotateVec3(math3d.Vec3Up()))), h)
		out.area = 4 * w * h
		if l.Doc.Shape == sceneformat.AreaDisk {
			out.disk = true
			out.area = math.Pi * w * h
		}
		if out.area <= 0 {
			return Light{}, false
		}
		if s := float64(l.Doc.EffectiveSpread()); s < 180 {
			out.spread = math.Cos(0.5 * s * math.Pi / 180)
		}
	default:
		out.kind = sun
		if a := 0.5 * float64(l.Doc.Angle) * math.Pi / 180; a > 0 {
			out.cos = math.Cos(a)
		}
	}
	return out, true
}

func vec64(v math3d.Vec3) vec { return vec{float64(v.X), float64(v.Y), float64(v.Z)} }

func vec32(v vec) math3d.Vec3 {
	return math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
}

// Sized reports whether rays can hit the light.
func (l *Light) Sized() bool { return l.kind == panel || l.radius > 0 || l.cos < 1 }

// falloff is the share of a bulb's light that reaches a point d2 squared metres away in the direction from the point to the light.
func (l *Light) falloff(d2 float64, toLight vec) float64 {
	if l.reach > 0 && d2 >= l.reach*l.reach {
		return 0
	}
	a := float64(render3d.PointLightAttenuation(float32(d2), float32(l.reach)))
	if l.spot {
		a *= float64(render3d.SpotConeAttenuation(vec32(l.dir), vec32(toLight), l.cone[0], l.cone[1]))
	}
	return a
}

// discCone returns, for a disc of light whose angular radius has the squared sine sin2, the cosine of that angle and its radiance over the irradiance it gives.
func discCone(sin2 float64) (cos, perIrradiance float64) {
	sin2 = min(sin2, 1)
	return math.Sqrt(1 - sin2), 1 / (math.Pi * sin2)
}

func coneSample(axis vec, cos float64, u [2]float64) vec {
	c := 1 - u[0]*(1-cos)
	s := math.Sqrt(max(1-c*c, 0))
	sin, co := math.Sincos(2 * math.Pi * u[1])
	t, b := basis(axis)
	return unit(add(add(scale(t, s*co), scale(b, s*sin)), scale(axis, c)))
}

// Sample aims from p at a point of the light picked by u in [0, 1): the unit direction, the distance, the light's radiance over the density of the pick, which a surface's share times its cosine turns into light, and that density per solid angle, 0 for a light without a size. It reports false when no light from there reaches p.
func (l *Light) Sample(p vec, u [2]float64) (dir vec, dist float64, light vec, pdf float64, ok bool) {
	switch l.kind {
	case sun:
		to := scale(l.dir, -1)
		if l.cos >= 1 {
			return to, math.Inf(1), l.color, 0, true
		}
		cos, per := discCone(1 - l.cos*l.cos)
		pdf = 1 / (2 * math.Pi * (1 - cos))
		return coneSample(to, cos, u), math.Inf(1), scale(l.color, per/pdf), pdf, true
	case bulb:
		to := sub(l.pos, p)
		d2 := dot(to, to)
		if d2 < 1e-12 {
			return dir, 0, light, 0, false
		}
		d := math.Sqrt(d2)
		to = scale(to, 1/d)
		e := scale(l.color, l.falloff(d2, to))
		if e == (vec{}) {
			return dir, 0, light, 0, false
		}
		// Inside the bulb there is no shape to aim at.
		if d <= l.radius || l.radius <= 0 {
			return to, d, e, 0, true
		}
		cos, per := discCone(l.radius * l.radius / d2)
		pdf = 1 / (2 * math.Pi * (1 - cos))
		dir = coneSample(to, cos, u)
		c := dot(dir, to)
		dist = d*c - math.Sqrt(max(l.radius*l.radius-d2*(1-c*c), 0))
		return dir, max(dist, 0), scale(e, per/pdf), pdf, true
	}
	a, b := 2*u[0]-1, 2*u[1]-1
	if l.disk {
		a, b = squareToDisk(a, b)
	}
	to := sub(add(l.pos, add(scale(l.u, a), scale(l.v, b))), p)
	d2 := dot(to, to)
	d := math.Sqrt(max(d2, 1e-12))
	dir = scale(to, 1/d)
	radiance, pdf := l.panelRadiance(dir, d2)
	if pdf <= 0 {
		return dir, 0, light, 0, false
	}
	return dir, d, scale(radiance, 1/pdf), pdf, true
}

// panelRadiance is what a ray along dir that meets the panel after d2 squared metres sees, and the density Sample picks it with.
func (l *Light) panelRadiance(dir vec, d2 float64) (vec, float64) {
	c := -dot(dir, l.dir)
	if c <= 1e-6 || c < l.spread || l.reach > 0 && d2 >= l.reach*l.reach {
		return vec{}, 0
	}
	window := 1.0
	if l.reach > 0 {
		r := d2 / (l.reach * l.reach)
		window = 1 - r*r
		window *= window
	}
	return scale(l.color, window/l.area), max(d2, 1e-4) / (c * l.area)
}

// Hit returns the radiance a ray from p along the unit vector dir sees of the light before it has gone tMax metres, infinite for a ray that leaves the scene, with the density Sample picks that direction with, 0 when it misses, and how far away the light is.
func (l *Light) Hit(p, dir vec, tMax float64) (light vec, pdf, t float64) {
	switch {
	case l.kind == sun:
		if l.cos >= 1 || !math.IsInf(tMax, 1) || -dot(dir, l.dir) < l.cos {
			return vec{}, 0, 0
		}
		cos, per := discCone(1 - l.cos*l.cos)
		return scale(l.color, per), 1 / (2 * math.Pi * (1 - cos)), math.Inf(1)
	case l.kind == bulb:
		if l.radius <= 0 {
			return vec{}, 0, 0
		}
		to := sub(l.pos, p)
		d2 := dot(to, to)
		r2 := l.radius * l.radius
		along := dot(to, dir)
		off := d2 - along*along
		if d2 <= r2 || along <= 0 || off > r2 || along-math.Sqrt(r2-off) >= tMax {
			return vec{}, 0, 0
		}
		cos, per := discCone(r2 / d2)
		return scale(l.color, per*l.falloff(d2, scale(to, 1/math.Sqrt(d2)))), 1 / (2 * math.Pi * (1 - cos)), along - math.Sqrt(r2-off)
	}
	c := dot(dir, l.dir)
	if c >= -1e-6 {
		return vec{}, 0, 0
	}
	t = dot(sub(l.pos, p), l.dir) / c
	if t <= 0 || t >= tMax {
		return vec{}, 0, 0
	}
	at := sub(add(p, scale(dir, t)), l.pos)
	a, b := dot(at, l.u)/dot(l.u, l.u), dot(at, l.v)/dot(l.v, l.v)
	if l.disk && a*a+b*b > 1 || math.Abs(a) > 1 || math.Abs(b) > 1 {
		return vec{}, 0, 0
	}
	light, pdf = l.panelRadiance(dir, t*t)
	return light, pdf, t
}

// squareToDisk maps the square [-1, 1]² onto the unit disk, keeping areas in proportion (Shirley and Chiu, "A Low Distortion Map Between Disk and Square", JGT 1997).
func squareToDisk(a, b float64) (float64, float64) {
	if a == 0 && b == 0 {
		return 0, 0
	}
	var r, phi float64
	if math.Abs(a) > math.Abs(b) {
		r, phi = a, math.Pi/4*(b/a)
	} else {
		r, phi = b, math.Pi/2-math.Pi/4*(a/b)
	}
	sin, cos := math.Sincos(phi)
	return r * cos, r * sin
}

// Sky is what a ray that leaves the scene sees: an even ambient light plus, when the scene has one, its sky.
type Sky struct {
	Ambient [3]float64
	solid   [3]float64
	cube    *render3d.HDRCubemap
	scale   float64
}

// NewSky returns env's sky as kiln bake's lightmaps are lit by it, and the black one for a scene without an environment.
func NewSky(env *scenemodel.Environment) Sky {
	if env == nil || !env.Present {
		return Sky{}
	}
	s := Sky{Ambient: scale(vec64(env.Ambient.Color), float64(env.Ambient.Intensity))}
	switch env.SkyKind {
	case "":
	case sceneformat.SkyColor:
		s.solid = vec64(env.SkyColor)
	default:
		s.cube, s.scale = env.SkyCubemap, 1
		if env.SkyKind != sceneformat.SkyGradient && env.IBLIntensity > 0 {
			s.scale = float64(env.IBLIntensity)
		}
	}
	return s
}

// Radiance returns what a ray along dir sees.
func (s *Sky) Radiance(dir [3]float64) [3]float64 {
	c := add(s.Ambient, s.solid)
	if s.cube != nil && s.cube.Size > 0 {
		c = add(c, scale(cubemapAt(s.cube, dir), s.scale))
	}
	return c
}

// cubemapAt reads cm along dir, blended between its four nearest texels of the face dir points through.
func cubemapAt(cm *render3d.HDRCubemap, dir vec) vec {
	x, y, z := dir[0], dir[1], dir[2]
	ax, ay, az := math.Abs(x), math.Abs(y), math.Abs(z)
	var face int
	var s, t, m float64
	switch {
	case ax >= ay && ax >= az:
		if m = ax; x >= 0 {
			face, s, t = 0, -z, -y
		} else {
			face, s, t = 1, z, -y
		}
	case ay >= az:
		if m = ay; y >= 0 {
			face, s, t = 2, x, z
		} else {
			face, s, t = 3, x, -z
		}
	default:
		if m = az; z >= 0 {
			face, s, t = 4, x, -y
		} else {
			face, s, t = 5, -x, -y
		}
	}
	if m < 1e-8 {
		return vec{}
	}
	n := cm.Size
	px, py := (0.5*s/m+0.5)*float64(n)-0.5, (0.5*t/m+0.5)*float64(n)-0.5
	x0, y0 := math.Floor(px), math.Floor(py)
	at := func(i, j float64) vec {
		c := cm.Faces[face][min(max(int(j), 0), n-1)*n+min(max(int(i), 0), n-1)]
		return vec{float64(c[0]), float64(c[1]), float64(c[2])}
	}
	fx := px - x0
	return lerp(lerp(at(x0, y0), at(x0+1, y0), fx), lerp(at(x0, y0+1), at(x0+1, y0+1), fx), py-y0)
}

// Rand is a repeatable sequence of random numbers (Steele, Lea and Flood's SplitMix64, OOPSLA 2014), its state the seed.
type Rand uint64

// Seed returns the sequence the numbers of key name.
func Seed(key ...uint64) Rand {
	r := Rand(0x9e3779b97f4a7c15)
	for _, k := range key {
		r ^= Rand(k)
		r.next()
		r = Rand(mix(uint64(r)))
	}
	return r
}

func mix(z uint64) uint64 {
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

func (r *Rand) next() uint64 {
	*r += 0x9e3779b97f4a7c15
	return mix(uint64(*r))
}

// Float returns the next number in [0, 1).
func (r *Rand) Float() float64 { return float64(r.next()>>11) / (1 << 53) }
