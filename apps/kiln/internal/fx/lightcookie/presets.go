package lightcookie

import "math"

// field is what every preset reads: the seed, the softness and the repeat counts.
type field struct {
	seed  uint64
	soft  float64
	count int
	rows  int
}

// edge is the half width of a soft edge for a feature whose crisp edge is base wide, in the same units.
func (c *field) edge(base float64) float64 { return base + c.soft*base*12 }

// band is 1 within half of 0 and fades to 0 over w either side.
func band(d, half, w float64) float64 { return 1 - smoothstep(half-w, half+w, math.Abs(d)) }

// box is 1 between lo and hi with edges w wide.
func box(x, lo, hi, w float64) float64 {
	return smoothstep(lo-w, lo+w, x) * (1 - smoothstep(hi-w, hi+w, x))
}

// periodic returns the distance from t to the nearest point of phase centre in a period of 1.
func periodic(t, centre float64) float64 {
	f := t - math.Floor(t) - centre
	f -= math.Round(f)
	return math.Abs(f)
}

// lonLat returns the longitude around +Y (0 along +Z) and latitude of a unit direction.
func lonLat(dx, dy, dz float64) (lon, lat float64) {
	return math.Atan2(dx, dz), math.Asin(math.Max(-1, math.Min(1, dy)))
}

const (
	windowHalfW = 0.8
	windowHalfH = 0.85
	lanternLat  = 55 * math.Pi / 180
)

func windowSpot(c *field, x, y float64) rgb {
	w := c.edge(0.005)
	v := box(x, -windowHalfW, windowHalfW, w) * box(y, -windowHalfH, windowHalfH, w)
	for k := 1; k < c.count; k++ {
		v *= 1 - band(x-(-windowHalfW+2*windowHalfW*float64(k)/float64(c.count)), 0.025, w)
	}
	for k := 1; k < c.rows; k++ {
		v *= 1 - band(y-(-windowHalfH+2*windowHalfH*float64(k)/float64(c.rows)), 0.025, w)
	}
	return gray(v)
}

// windowSphere is a lantern: count panes on each of four sides, rows panes high, around the light.
func windowSphere(c *field, dx, dy, dz float64) rgb {
	lon, lat := lonLat(dx, dy, dz)
	w := c.edge(0.004)
	v := box(lat, -lanternLat, lanternLat, w)
	period := 2 * math.Pi / float64(4*c.count)
	v *= 1 - band(periodic(lon/period, 0)*period*math.Cos(lat), 0.02, w)
	for k := 1; k < c.rows; k++ {
		v *= 1 - band(lat-(-lanternLat+2*lanternLat*float64(k)/float64(c.rows)), 0.02, w)
	}
	return gray(v)
}

// slats is the open gap between blind slats at t, measured in slat periods.
func slats(t, w float64) float64 {
	const gap = 0.45
	return 1 - smoothstep(gap/2-w, gap/2+w, periodic(t, 0.5))
}

func blindsSpot(c *field, x, y float64) rgb {
	w := c.edge(0.005)
	n := float64(c.count)
	v := box(x, -0.85, 0.85, w) * box(y, -0.85, 0.85, w)
	return gray(v * slats((y+0.85)/1.7*n, w*n/1.7))
}

func blindsSphere(c *field, dx, dy, dz float64) rgb {
	lon, lat := lonLat(dx, dy, dz)
	w := c.edge(0.004)
	n := float64(c.count)
	span := 2 * lanternLat
	v := box(lat, -lanternLat, lanternLat, w) * slats((lat+lanternLat)/span*n, w*n/span)
	return gray(v * (1 - band(periodic(lon/(math.Pi/2), 0)*(math.Pi/2)*math.Cos(lat), 0.03, w)))
}

func barsSpot(c *field, x, y float64) rgb {
	w := c.edge(0.005)
	n := float64(c.count)
	v := box(x, -0.8, 0.8, w) * box(y, -0.9, 0.9, w)
	spacing := 1.6 / n
	v *= 1 - band(periodic((x+0.8)/spacing, 0.5)*spacing, 0.2*spacing, w)
	v *= 1 - band(math.Abs(y)-0.5, 0.035, w)
	return gray(v)
}

func barsSphere(c *field, dx, dy, dz float64) rgb {
	lon, lat := lonLat(dx, dy, dz)
	w := c.edge(0.004)
	period := 2 * math.Pi / float64(4*c.count)
	v := box(lat, -lanternLat, lanternLat, w)
	v *= 1 - band(periodic(lon/period, 0.5)*period*math.Cos(lat), 0.2*period, w)
	v *= 1 - band(math.Abs(lat)-25*math.Pi/180, 0.03, w)
	return gray(v)
}

func fanSpot(c *field, x, y float64) rgb {
	w := c.edge(0.005)
	r := math.Hypot(x, y)
	v := (1 - smoothstep(0.9-w, 0.9+w, r)) * smoothstep(0.16-w, 0.16+w, r)
	n := float64(c.count)
	swept := math.Atan2(y, x) - 1.2*r
	bw := w * n / (2 * math.Pi * math.Max(r, 0.05))
	v *= smoothstep(0.32-bw, 0.32+bw, periodic(swept*n/(2*math.Pi), 0.25))
	v *= (1 - band(r-0.42, 0.012, w)) * (1 - band(r-0.66, 0.012, w))
	return gray(v)
}

func flashlightSpot(c *field, x, y float64) rgb {
	r := math.Hypot(x, y)
	falloff := 1 - 0.85*smoothstep(0.35, 0.92, r)
	falloff *= 1 - smoothstep(0.92, 1, r)
	hot := 1 - smoothstep(0, 0.3, r)
	amp := 0.22 * (1 - c.soft)
	ring := 1 - amp*(0.5-0.5*math.Cos(2*math.Pi*float64(c.count)*r))
	hole := 1 - 0.35*(1-smoothstep(0.03, 0.09+c.soft*0.1, r))
	return gray((0.8*falloff + 0.2*hot) * ring * hole)
}

// radialHalfAngle is the angle from the point light's -Y axis a radial spot pattern spans.
const radialHalfAngle = 60 * math.Pi / 180

// radialSphere wraps a radially built spot pattern around a point light's downward axis (-Y), equidistant in angle, so a pendant light carries it onto the floor.
func radialSphere(spot func(c *field, x, y float64) rgb) func(c *field, dx, dy, dz float64) rgb {
	return func(c *field, dx, dy, dz float64) rgb {
		theta := math.Acos(math.Max(-1, math.Min(1, -dy)))
		r := theta / radialHalfAngle
		az := math.Atan2(-dz, dx)
		return spot(c, r*math.Cos(az), r*math.Sin(az))
	}
}

func foliageAt(c *field, x, y, z float64) rgb {
	n := fbm(c.seed, x, y, z)
	w := c.edge(0.02)
	return gray(smoothstep(0.54-w, 0.54+w, n))
}

func foliageSpot(c *field, x, y float64) rgb {
	f := 0.75 * float64(c.count)
	return foliageAt(c, x*f, y*f, 0.5)
}

func foliageSphere(c *field, dx, dy, dz float64) rgb {
	f := 0.9 * float64(c.count)
	return foliageAt(c, dx*f, dy*f, dz*f)
}

func causticsAt(c *field, x, y, z float64) rgb {
	w := c.edge(0.15)
	f1, f2, _ := voronoi(c.seed, x, y, z)
	g1, g2, _ := voronoi(c.seed^0x9e3779b97f4a7c15, x*1.9+3.1, y*1.9-1.7, z*1.9+0.3)
	l1 := 1 - smoothstep(0, w, f2-f1)
	l2 := 1 - smoothstep(0, w, g2-g1)
	return gray(clamp01(0.02 + 0.95*l1*l1*l1 + 0.4*l2*l2*l2))
}

func causticsSpot(c *field, x, y float64) rgb {
	f := float64(c.count)
	return causticsAt(c, x*f, y*f, 0.31)
}

func causticsSphere(c *field, dx, dy, dz float64) rgb {
	f := 1.2 * float64(c.count)
	return causticsAt(c, dx*f, dy*f, dz*f)
}

// glass is the palette of stained-glass cells, linear RGB transmittance.
var glass = []rgb{
	{0.75, 0.04, 0.05}, // ruby
	{0.04, 0.16, 0.75}, // cobalt
	{0.05, 0.55, 0.12}, // emerald
	{0.95, 0.55, 0.05}, // amber
	{0.40, 0.08, 0.62}, // violet
	{0.95, 0.85, 0.30}, // gold
	{0.10, 0.55, 0.60}, // teal
	{0.85, 0.85, 0.80}, // clear
}

func stainedAt(c *field, x, y, z float64) rgb {
	f1, f2, id := voronoi(c.seed, x, y, z)
	w := c.edge(0.03)
	lead := smoothstep(0.05, 0.05+w, f2-f1)
	col := glass[id%uint64(len(glass))]
	tint := 0.75 + 0.25*float64((id>>8)%1024)/1023
	return col.scale(lead * tint)
}

func stainedSpot(c *field, x, y float64) rgb {
	w := c.edge(0.005)
	const half, spring, sill = 0.62, 0.3, -0.85
	inArch := box(x, -half, half, w) * smoothstep(sill-w, sill+w, y)
	if y > spring {
		inArch *= 1 - smoothstep(half-w, half+w, math.Hypot(x, y-spring))
	}
	f := float64(c.count)
	return stainedAt(c, x*f, y*f, 0.73).scale(inArch)
}

func stainedSphere(c *field, dx, dy, dz float64) rgb {
	f := 1.2 * float64(c.count)
	return stainedAt(c, dx*f, dy*f, dz*f)
}

// hash3 mixes a seed and a lattice point into 64 well-spread bits (splitmix64 finalizer).
func hash3(seed uint64, x, y, z int64) uint64 {
	h := seed ^ uint64(x)*0x9e3779b97f4a7c15 ^ uint64(y)*0xc2b2ae3d27d4eb4f ^ uint64(z)*0x165667b19e3779f9
	h ^= h >> 30
	h *= 0xbf58476d1ce4e5b9
	h ^= h >> 27
	h *= 0x94d049bb133111eb
	h ^= h >> 31
	return h
}

func unit(h uint64) float64 { return float64(h>>11) / (1 << 53) }

func valueNoise(seed uint64, x, y, z float64) float64 {
	fx, fy, fz := math.Floor(x), math.Floor(y), math.Floor(z)
	ix, iy, iz := int64(fx), int64(fy), int64(fz)
	tx, ty, tz := quintic(x-fx), quintic(y-fy), quintic(z-fz)
	lerp := func(a, b, t float64) float64 { return a + (b-a)*t }
	corner := func(dx, dy, dz int64) float64 { return unit(hash3(seed, ix+dx, iy+dy, iz+dz)) }
	x00 := lerp(corner(0, 0, 0), corner(1, 0, 0), tx)
	x10 := lerp(corner(0, 1, 0), corner(1, 1, 0), tx)
	x01 := lerp(corner(0, 0, 1), corner(1, 0, 1), tx)
	x11 := lerp(corner(0, 1, 1), corner(1, 1, 1), tx)
	return lerp(lerp(x00, x10, ty), lerp(x01, x11, ty), tz)
}

func quintic(t float64) float64 { return t * t * t * (t*(t*6-15) + 10) }

// fbm sums four octaves of value noise into [0, 1].
func fbm(seed uint64, x, y, z float64) float64 {
	sum, amp, norm := 0.0, 0.5, 0.0
	for o := range 4 {
		s := seed + uint64(o)*0x632be59bd9b4e019
		sum += amp * valueNoise(s, x, y, z)
		norm += amp
		amp *= 0.5
		x, y, z = x*2.03+1.7, y*2.03-0.9, z*2.03+2.3
	}
	return sum / norm
}

// voronoi returns the distances to the nearest and second-nearest jittered lattice feature points and the nearest one's hash.
func voronoi(seed uint64, x, y, z float64) (f1, f2 float64, id uint64) {
	ix, iy, iz := int64(math.Floor(x)), int64(math.Floor(y)), int64(math.Floor(z))
	f1, f2 = math.Inf(1), math.Inf(1)
	for dz := int64(-1); dz <= 1; dz++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dx := int64(-1); dx <= 1; dx++ {
				cx, cy, cz := ix+dx, iy+dy, iz+dz
				h := hash3(seed, cx, cy, cz)
				px := float64(cx) + 0.1 + 0.8*unit(h)
				py := float64(cy) + 0.1 + 0.8*unit(hash3(h, 1, 0, 0))
				pz := float64(cz) + 0.1 + 0.8*unit(hash3(h, 0, 1, 0))
				d := math.Sqrt((px-x)*(px-x) + (py-y)*(py-y) + (pz-z)*(pz-z))
				if d < f1 {
					f2 = f1
					f1, id = d, h
				} else if d < f2 {
					f2 = d
				}
			}
		}
	}
	return f1, f2, id
}
