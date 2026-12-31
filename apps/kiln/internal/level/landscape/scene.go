package landscape

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

func f32(v float64) float32 {
	if v = math.Round(v*1e4) / 1e4; v == 0 {
		return 0
	}
	return float32(v)
}

func ptr(v float64) *float32 { f := f32(v); return &f }

func hex(c Vec) string {
	b := func(v float64) uint8 { return srgbTable[int(Clamp(v, 0, 1)*4096+0.5)] }
	return fmt.Sprintf("#%02x%02x%02x", b(c[0]), b(c[1]), b(c[2]))
}

// Euler is a rotation as the angles in radians of an object of a scene, whose rotation is Rz*Ry*Rx: turned by yaw about its own axis and then leant so that its axis points along up.
func Euler(up Vec, yaw float64) (x, y, z float64) {
	up = Unit(up)
	sin, cos := math.Sincos(yaw)
	// lean is the shortest rotation from +Y to up.
	axis := Cross(Vec{0, 1, 0}, up)
	lean := func(v Vec) Vec {
		return Add(Add(Scale(v, up[1]), Cross(axis, v)), Scale(axis, Dot(axis, v)/(1+up[1])))
	}
	cx, cy, cz := lean(Vec{cos, 0, -sin}), lean(Vec{0, 1, 0}), lean(Vec{sin, 0, cos})
	return math.Atan2(cy[2], cz[2]), math.Asin(Clamp(-cx[2], -1, 1)), math.Atan2(cx[1], cx[0])
}

// Rest is where a rock or a tree stands.
type Rest struct {
	Position, Rotation Vec
	Up                 Vec
	// Clear is how far the rim of a rock's foot still stands clear of ground that is too steep for it, in metres.
	Clear float64
}

// Foot is about how far the foot of a tree of a preset and height reaches from its middle.
func Foot(preset string, height float64) float64 {
	switch preset {
	case scenevfx.TreePresetPine, scenevfx.TreePresetBirch, "palm":
		return 0.036 * height
	}
	return 0.068 * height
}

// SetRock sets a rock of a kind, size metres long from its middle, into the ground around a point: leaning with the slope but never far, and deep enough that its whole foot is covered.
func SetRock(height func(x, z float64) float64, kind string, size, x, z, yaw float64) Rest {
	form := rockForms[kind]
	n := normalOver(height, x, z, size)
	lean, most := 0.8, 24.0
	if kind == "cliff" || kind == "hoodoo" || kind == "shard" {
		lean, most = 0.3, 9
	}
	up := Tip(n, lean, most)
	rx, ry, rz := Euler(up, yaw)
	// The foot is a disc in the plane across up; the ground under its rim may fall away from it.
	r := size * 0.88 * max(form.size[0], form.size[2])
	y := height(x, z)
	for i := range 12 {
		sin, cos := math.Sincos(float64(i) * math.Pi / 6)
		rise := -(up[0]*cos + up[2]*sin) * r / up[1]
		y = min(y, height(x+cos*r, z+sin*r)-rise)
	}
	// Larger rocks lie deeper, but at least half of a rock shows.
	tall := RockHeight(kind) * size
	low := y
	y = max(y-0.16*tall-0.02, height(x, z)-0.5*tall)
	return Rest{Vec{x, y, z}, Vec{rx, ry, rz}, up, max(y-low, 0)}
}

// SetTree stands a tree whose trunk has a radius upright, its foot just under the lowest ground around it.
func SetTree(height func(x, z float64) float64, trunk, x, z, yaw float64) Rest {
	y := height(x, z)
	for i := range 8 {
		sin, cos := math.Sincos(float64(i) * math.Pi / 4)
		y = min(y, height(x+cos*trunk, z+sin*trunk))
	}
	return Rest{Vec{x, y - 0.04, z}, Vec{0, yaw, 0}, Vec{0, 1, 0}, 0}
}

// normalOver is the mean normal of the ground over a span.
func normalOver(height func(x, z float64) float64, x, z, e float64) Vec {
	return Unit(Vec{height(x-e, z) - height(x+e, z), 2 * e, height(x, z-e) - height(x, z+e)})
}

// Tip leans +Y a share of the way to n, by most degrees at the furthest.
func Tip(n Vec, share, most float64) Vec {
	flat := math.Hypot(n[0], n[2])
	if flat < 1e-9 {
		return Vec{0, 1, 0}
	}
	sin, cos := math.Sincos(min(math.Acos(Clamp(n[1], -1, 1))*share, most*math.Pi/180))
	return Vec{n[0] / flat * sin, cos, n[2] / flat * sin}
}

// Light sets the sun, the sky, the fog and the look of the picture of a scene whose sky is in the file sky. The sun takes the place of the scene's directional lights.
func (st *Style) Light(doc *sceneformat.SceneDoc, sky string) {
	k := st.Land.scale
	env := doc.Environment
	if env == nil {
		env = &sceneformat.EnvironmentDoc{}
		doc.Environment = env
	}
	env.Sky = &sceneformat.SkyDoc{Kind: sceneformat.SkyHDR, HDR: sky, RadianceSize: 1024}
	env.IBLIntensity, env.AmbientIntensity, env.AmbientColor = ptr(st.Fill), ptr(0), ""
	env.Hemisphere = nil
	env.Fog = &sceneformat.FogDoc{Mode: sceneformat.FogLinear, Color: hex(Lerp(st.Sky.Horizon, st.Sky.Zenith, 0.12)), Start: f32(st.FogStart * k), End: f32(st.FogEnd * k), MaxOpacity: ptr(st.FogMost)}
	env.Tonemapping, env.Exposure = sceneformat.TonemapACES, ptr(st.Exposure)
	env.Adjustments = nil
	env.SSAO = &sceneformat.SSAODoc{Radius: 0.8, Intensity: 1}
	env.Antialiasing = "msaa4x"
	env.Glow = nil
	if st.Glow > 0 {
		env.Glow = &sceneformat.GlowDoc{Intensity: ptr(st.Glow), Threshold: ptr(1), Radius: 2}
	}

	d := Scale(Unit(st.Sun), -1)
	sun := sceneformat.ObjectDoc{
		ID: "mood_key", Name: "Sun",
		RotX: f32(math.Asin(d[1])), RotY: f32(math.Atan2(-d[0], -d[2])),
		Light: &sceneformat.LightDoc{Kind: sceneformat.LightDirectional, Color: st.SunColor, Intensity: ptr(st.SunPower), Shadows: true,
			Shadow: sceneformat.ShadowSettings{Cascades: 4, MaxDistance: f32(min(110*k, 220)), Softness: 1.5}},
	}
	for i := range doc.Layers {
		var kept []sceneformat.ObjectDoc
		for _, o := range doc.Layers[i].Objects {
			if o.Light == nil || o.Light.Kind != sceneformat.LightDirectional {
				kept = append(kept, o)
			}
		}
		doc.Layers[i].Objects = kept
	}
	doc.Layers[0].Objects = append(doc.Layers[0].Objects, sun)
}
