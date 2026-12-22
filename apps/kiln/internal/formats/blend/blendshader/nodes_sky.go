package blendshader

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendsky"
)

func init() {
	register(skyTexture, "ShaderNodeTexSky")
}

// skyTexture is the Sky Texture node, which blendsky evaluates as Cycles does, along its vector, by default the Generated coordinate, which in a world is the ray's direction.
func skyTexture(x *nc) {
	st := x.n.v.Get("storage")
	co, tm := x.texVector(st)
	p := blendsky.Params{
		Type:           int(st.Int("sky_model")),
		Turbidity:      float32(st.Float("turbidity")),
		GroundAlbedo:   float32(st.Float("ground_albedo")),
		SunDisc:        st.Int("sun_disc") != 0,
		SunSize:        float32(st.Float("sun_size")),
		SunIntensity:   float32(st.Float("sun_intensity")),
		SunElevation:   float32(st.Float("sun_elevation")),
		SunRotation:    float32(st.Float("sun_rotation")),
		Altitude:       float32(st.Float("altitude")),
		AirDensity:     float32(st.Float("air_density")),
		AerosolDensity: float32(st.Float("aerosol_density", "dust_density")),
		OzoneDensity:   float32(st.Float("ozone_density")),
	}
	if d := st.Floats("sun_direction"); len(d) == 3 {
		p.SunDirection = [3]float32{float32(d[0]), float32(d[1]), float32(d[2])}
	}
	sky := blendsky.New(p)
	col := x.out("Color")
	x.run(func(e *ectx) {
		c := sky.Eval(arr(mapped(e, co, tm)))
		e.vals[col] = vec{X: c[0], Y: c[1], Z: c[2]}
	})
}
