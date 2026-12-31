package landscape

import (
	"bytes"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// SkyStyle is a sky and its clouds.
type SkyStyle struct {
	Zenith, Horizon, Low Vec
	// Cover is how much of the sky the clouds hide, from 0 to 1, Lit and Shade their colours in the sun and out of it.
	Cover      float64
	Lit, Shade Vec
	// Streaks draws the clouds out into high thin ones.
	Streaks float64
	// Smoke is where a plume rises from, in metres of a level of 64 m; none when it is zero.
	Smoke Vec
}

// SkySize is the width of the panorama of a sky, twice its height.
const SkySize = 2048

// SkyHDR paints the sky as a Radiance panorama.
func (st *Style) SkyHDR() ([]byte, error) {
	const w, h = SkySize, SkySize / 2
	img, err := render3d.NewHDRImage(w, h)
	if err != nil {
		return nil, err
	}
	seed := st.Land.Seed + 900
	sky, sun := st.Sky, Unit(st.Sun)
	tint := RGB(st.SunColor)
	// cloud is how thick the cloud is over a point of a plane above the ground.
	cloud := func(x, z float64) float64 {
		if sky.Streaks > 0 {
			x *= 0.35
			z *= 1.4
		}
		wx, wz := x+0.5*fbm(x*0.7, z*0.7, 3, seed+1), z+0.5*fbm(x*0.7, z*0.7, 3, seed+2)
		n := 0.62*fbm(wx*0.55, wz*0.55, 3, seed+3) + 0.42*fbm(wx*1.7, wz*1.7, 6, seed+4)
		return Smooth(0.42-0.85*sky.Cover, 0.72-0.6*sky.Cover, n+0.28)
	}
	rows(h, func(y int) {
		theta := (float64(y) + 0.5) / h * math.Pi
		sin, up := math.Sin(theta), math.Cos(theta)
		for x := range w {
			phi := ((float64(x)+0.5)/w - 0.5) * 2 * math.Pi
			d := Vec{math.Cos(phi) * sin, up, math.Sin(phi) * sin}
			toSun := Clamp(Dot(d, sun), 0, 1)
			var c Vec
			if up <= 0 {
				c = Lerp(sky.Horizon, sky.Low, Smooth(0, 0.12, -up))
			} else {
				c = Lerp(sky.Horizon, sky.Zenith, 1-math.Pow(1-up, 4.2))
			}
			glow := 0.28*math.Pow(toSun, 6) + 0.6*math.Pow(toSun, 60)
			c = Add(c, Scale(tint, glow))
			if up > 0.005 {
				t := 1 / (up + 0.07)
				px, pz := d[0]*t, d[2]*t
				if k := cloud(px, pz); k > 0 {
					// The side towards the sun is bright, the thick middle grey.
					thick := cloud(px+0.16*sun[0], pz+0.16*sun[2])
					light := Clamp(1-0.75*thick*k+0.5*math.Pow(toSun, 4), 0, 1.4)
					cc := Lerp(sky.Shade, sky.Lit, light)
					cc = Lerp(cc, sky.Horizon, Smooth(0.2, 0.02, up)*0.7)
					c = Lerp(c, cc, k*Mix(0.95, 0.6, sky.Streaks)*Smooth(0.005, 0.07, up))
				}
			}
			if sky.Smoke != (Vec{}) {
				c = st.smoke(c, d, seed)
			}
			// The sun itself is left soft, as the light of the scene already stands for it.
			c = Add(c, Scale(tint, 4*Smooth(0.9988, 0.9999, toSun)))
			img.RGB[y*w+x] = [3]float32{float32(c[0]), float32(c[1]), float32(c[2])}
		}
	})
	var b bytes.Buffer
	if err := render3d.EncodeHDR(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// smoke lays the plume of a volcano over the sky.
func (st *Style) smoke(c, d Vec, seed uint64) Vec {
	from := st.Sky.Smoke
	base := Unit(Sub(from, st.Eye))
	side := Unit(Cross(base, Vec{0, 1, 0}))
	if Dot(d, base) <= 0 {
		return c
	}
	u, v := Dot(d, side), Dot(d, Cross(side, base))
	v -= -0.01
	if v < 0 {
		return c
	}
	// It widens as it rises and leans with the wind.
	mid := 0.55*v*v + 0.12*v + 0.05*fbm(v*7, 3, 3, seed+20)
	wide := 0.035 + 0.42*v
	q := (u - mid) / wide
	n := fbm(u*11, v*11-3, 5, seed+21)
	k := Smooth(1, 0.35, math.Abs(q)+0.75*n) * Smooth(0.75, 0.15, v)
	light := Clamp(0.5-0.6*q*st.sideOfSun(side)+0.9*fbm(u*15+4, v*15, 4, seed+22), 0, 1)
	s := Lerp(Vec{0.055, 0.045, 0.048}, Scale(st.Sky.Lit, 0.62), light*light)
	s = Add(s, Scale(Vec{0.9, 0.16, 0.02}, 0.9*math.Exp(-v/0.035)))
	return Lerp(c, s, 0.94*k)
}

func (st *Style) sideOfSun(side Vec) float64 {
	if Dot(side, st.Sun) > 0 {
		return -1
	}
	return 1
}
