// Package lightpath holds the pieces a light bake traces paths with: the glTF metallic-roughness surface with transmission, the scene's lights as shapes a ray can hit, its sky, and a repeatable random sequence per texel.
package lightpath

import "math"

type vec = [3]float64

func dot(a, b vec) float64         { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func add(a, b vec) vec             { return vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b vec) vec             { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a vec, s float64) vec   { return vec{a[0] * s, a[1] * s, a[2] * s} }
func mul(a, b vec) vec             { return vec{a[0] * b[0], a[1] * b[1], a[2] * b[2]} }
func clamp01(v float64) float64    { return min(max(v, 0), 1) }
func mean(a vec) float64           { return (a[0] + a[1] + a[2]) / 3 }
func lerp(a, b vec, t float64) vec { return add(a, scale(sub(b, a), t)) }

func unit(a vec) vec {
	l := math.Sqrt(dot(a, a))
	if l < 1e-20 {
		return vec{0, 0, 1}
	}
	return scale(a, 1/l)
}

// basis returns two unit vectors that make a right-handed frame with the unit vector n (Duff et al., "Building an Orthonormal Basis, Revisited", JCGT 2017).
func basis(n vec) (t, b vec) {
	s := math.Copysign(1, n[2])
	a := -1 / (s + n[2])
	c := n[0] * n[1] * a
	return vec{1 + s*n[0]*n[0]*a, s * c, -s * n[0]}, vec{c, s + n[1]*n[1]*a, -n[1]}
}

// Lobes is the set of ways a surface scatters light.
type Lobes uint8

const (
	Specular Lobes = 1 << iota
	Diffuse
	Transmission
	AllLobes = Specular | Diffuse | Transmission
)

const (
	// minAlpha is the GGX width of a mirror: render3d clamps the roughness it shades with to 0.045, whose square this is.
	minAlpha = 0.045 * 0.045
	// clearAlpha is the widest GGX lobe a thin wall is looked straight through with instead of scattering the ray.
	clearAlpha = 0.01
)

// Surface is a point of a glTF metallic-roughness surface seen along V: the layered model of glTF 2.0 appendix B with KHR_materials_transmission, KHR_materials_ior and KHR_materials_volume. Build it with NewSurface.
type Surface struct {
	// Normal and V are unit vectors on the same side of the surface.
	Normal, V vec
	Base      vec
	Metal     float64
	Transmit  float64
	// Thin is a wall without a volume, which bends no light.
	Thin bool
	// Inside is a view from within the solid the surface bounds.
	Inside bool

	alpha float64
	eta   float64 // index of refraction of the far side over the near side's
	nv    float64
	t, b  vec
	pick  [3]float64 // chance of the specular, diffuse and transmission lobe
}

// NewSurface prepares the surface with normal n and the material's base colour, roughness, metalness, transmission and index of refraction to be seen along the unit vector v, scattering only into lobes.
func NewSurface(n, v, base vec, rough, metal, transmit, ior float64, thin, inside bool, lobes Lobes) Surface {
	s := Surface{Normal: n, V: v, Base: base, Metal: metal, Transmit: transmit, Thin: thin, Inside: inside && !thin}
	s.alpha = max(rough*rough, minAlpha)
	s.eta = max(ior, 1)
	if s.Inside {
		s.eta = 1 / s.eta
	}
	s.nv = max(dot(n, v), 1e-4)
	s.t, s.b = basis(n)
	f := fresnelDielectric(s.nv, s.eta)
	spec := (1-metal)*f + metal*mean(s.metalFresnel(s.nv))
	rest := (1 - metal) * (1 - f)
	w := [3]float64{spec, rest * (1 - transmit) * max(mean(base), 0.05), rest * transmit}
	if lobes&Specular == 0 {
		w[0] = 0
	}
	if lobes&Diffuse == 0 {
		w[1] = 0
	}
	if lobes&Transmission == 0 {
		w[2] = 0
	}
	if sum := w[0] + w[1] + w[2]; sum > 0 {
		for i := range w {
			s.pick[i] = w[i] / sum
		}
	}
	return s
}

// Dark reports whether the surface scatters nothing into its lobes.
func (s *Surface) Dark() bool { return s.pick[0]+s.pick[1]+s.pick[2] == 0 }

// See returns the share of light that passes straight through a thin clear wall towards the viewer, and false for any other surface.
func (s *Surface) See() (vec, bool) {
	if !s.Thin || s.Transmit <= 0 || s.Metal >= 1 || s.alpha > clearAlpha {
		return vec{}, false
	}
	return scale(s.Base, (1-s.Metal)*s.Transmit*(1-fresnelDielectric(s.nv, s.eta))), true
}

func (s *Surface) metalFresnel(c float64) vec {
	m := clamp01(1 - c)
	m2 := m * m
	return lerp(s.Base, vec{1, 1, 1}, m2*m2*m)
}

// fresnelDielectric is the unpolarised Fresnel reflectance at the cosine c for a relative index of refraction eta, 1 past the angle of total internal reflection.
func fresnelDielectric(c, eta float64) float64 {
	c = clamp01(c)
	g2 := 1 - (1-c*c)/(eta*eta)
	if g2 <= 0 {
		return 1
	}
	g := math.Sqrt(g2)
	rs := (c - eta*g) / (c + eta*g)
	rp := (eta*c - g) / (eta*c + g)
	return 0.5 * (rs*rs + rp*rp)
}

// ndf is the GGX distribution of half vectors at cosine c to the normal.
func (s *Surface) ndf(c float64) float64 {
	a2 := s.alpha * s.alpha
	d := c*c*(a2-1) + 1
	return a2 / (math.Pi * d * d)
}

// lambda is Smith's auxiliary function at cosine c.
func (s *Surface) lambda(c float64) float64 {
	c2 := max(c*c, 1e-12)
	return 0.5 * (math.Sqrt(1+s.alpha*s.alpha*(1-c2)/c2) - 1)
}

// Eval returns the share of the light arriving along the unit vector l that leaves along V, times the cosine of l, and the solid-angle density Sample picks l with.
func (s *Surface) Eval(l vec) (f vec, pdf float64) {
	nl := dot(s.Normal, l)
	switch {
	case nl > 1e-6:
		h := unit(add(s.V, l))
		vh, nh := max(dot(s.V, h), 0), dot(s.Normal, h)
		fd := fresnelDielectric(vh, s.eta)
		if s.pick[0] > 0 {
			d, lv := s.ndf(nh), s.lambda(s.nv)
			fr := add(scale(vec{1, 1, 1}, (1-s.Metal)*fd), scale(s.metalFresnel(vh), s.Metal))
			f = scale(fr, d/(1+lv+s.lambda(nl))/(4*s.nv))
			pdf = s.pick[0] * d / (1 + lv) / (4 * s.nv)
		}
		if s.pick[1] > 0 {
			f = add(f, scale(s.Base, (1-s.Metal)*(1-s.Transmit)*(1-fd)*nl/math.Pi))
			pdf += s.pick[1] * nl / math.Pi
		}
	case nl < -1e-6 && s.pick[2] > 0:
		if s.Thin {
			// A thin wall's microfacets spread the light as they reflect it, on the other side.
			h := unit(add(s.V, sub(l, scale(s.Normal, 2*nl))))
			vh := max(dot(s.V, h), 0)
			d, lv := s.ndf(dot(s.Normal, h)), s.lambda(s.nv)
			f = scale(s.Base, (1-s.Metal)*s.Transmit*(1-fresnelDielectric(vh, s.eta))*d/(1+lv+s.lambda(nl))/(4*s.nv))
			return f, s.pick[2] * d / (1 + lv) / (4 * s.nv)
		}
		// Refraction through microfacets: Walter et al., "Microfacet Models for Refraction through Rough Surfaces", EGSR 2007, equations 16 and 17.
		h := unit(add(s.V, scale(l, s.eta)))
		if dot(h, s.Normal) < 0 {
			h = scale(h, -1)
		}
		vh, lh := dot(s.V, h), dot(l, h)
		if vh <= 0 || lh >= 0 {
			return f, pdf
		}
		den := vh + s.eta*lh
		if den*den < 1e-12 {
			return f, pdf
		}
		d, lv := s.ndf(dot(s.Normal, h)), s.lambda(s.nv)
		density := d * vh / s.nv * s.eta * s.eta * -lh / (den * den)
		f = scale(s.crossing(), (1-s.Metal)*s.Transmit*(1-fresnelDielectric(vh, s.eta))*density/(1+lv+s.lambda(nl)))
		pdf = s.pick[2] * density / (1 + lv)
	}
	return f, pdf
}

// crossing is the tint of one pass through the surface of a solid: the square root of the base colour, so light that goes in and comes out again is tinted by it once, as renderers that draw the solid as one layer tint it.
func (s *Surface) crossing() vec {
	return vec{math.Sqrt(s.Base[0]), math.Sqrt(s.Base[1]), math.Sqrt(s.Base[2])}
}

// Sample picks the direction l light scatters from with u in [0, 1), and returns Eval of l over its density, that density and the lobe picked. It reports false when the surface swallows the sample.
func (s *Surface) Sample(u [3]float64) (l, weight vec, pdf float64, lobe Lobes, ok bool) {
	switch {
	case s.Dark():
		return l, weight, 0, 0, false
	case u[0] < s.pick[0]:
		lobe = Specular
	case u[0] < s.pick[0]+s.pick[1] || s.pick[2] == 0:
		lobe = Diffuse
	default:
		lobe = Transmission
	}
	if lobe == Diffuse {
		r, phi := math.Sqrt(u[1]), 2*math.Pi*u[2]
		sin, cos := math.Sincos(phi)
		l = s.world(vec{r * cos, r * sin, math.Sqrt(max(1-u[1], 0))})
	} else {
		h := s.world(s.visibleHalf(u[1], u[2]))
		vh := dot(s.V, h)
		if vh <= 0 {
			return l, weight, 0, lobe, false
		}
		l = sub(scale(h, 2*vh), s.V)
		if lobe == Transmission {
			if s.Thin {
				l = sub(l, scale(s.Normal, 2*dot(s.Normal, l)))
			} else {
				g2 := 1 - (1-vh*vh)/(s.eta*s.eta)
				if g2 <= 0 {
					return l, weight, 0, lobe, false
				}
				l = unit(sub(scale(h, vh/s.eta-math.Sqrt(g2)), scale(s.V, 1/s.eta)))
			}
		}
		if (dot(s.Normal, l) > 0) != (lobe == Specular) {
			return l, weight, 0, lobe, false
		}
	}
	f, pdf := s.Eval(l)
	if pdf <= 0 || math.IsInf(pdf, 0) || math.IsNaN(pdf) {
		return l, weight, 0, lobe, false
	}
	return l, scale(f, 1/pdf), pdf, lobe, true
}

func (s *Surface) world(a vec) vec {
	return add(add(scale(s.t, a[0]), scale(s.b, a[1])), scale(s.Normal, a[2]))
}

// visibleHalf picks a microfacet normal the viewer sees, in the surface's own frame (Heitz, "Sampling the GGX Distribution of Visible Normals", JCGT 2018).
func (s *Surface) visibleHalf(u1, u2 float64) vec {
	v := unit(vec{s.alpha * dot(s.V, s.t), s.alpha * dot(s.V, s.b), s.nv})
	// The half of the disk the viewer sees lies along t2, so t1 must be level.
	t1 := vec{1, 0, 0}
	if l := math.Hypot(v[0], v[1]); l > 1e-9 {
		t1 = vec{-v[1] / l, v[0] / l, 0}
	}
	t2 := vec{v[1]*t1[2] - v[2]*t1[1], v[2]*t1[0] - v[0]*t1[2], v[0]*t1[1] - v[1]*t1[0]}
	r := math.Sqrt(u1)
	sin, cos := math.Sincos(2 * math.Pi * u2)
	p1, p2 := r*cos, r*sin
	k := 0.5 * (1 + v[2])
	p2 = (1-k)*math.Sqrt(max(1-p1*p1, 0)) + k*p2
	h := add(add(scale(t1, p1), scale(t2, p2)), scale(v, math.Sqrt(max(1-p1*p1-p2*p2, 0))))
	return unit(vec{s.alpha * h[0], s.alpha * h[1], max(h[2], 1e-9)})
}
