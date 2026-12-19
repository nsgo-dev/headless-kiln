// Package lightcookie makes the textures game engines shape lights with: procedural light cookies (gobos) for spot lights and, as cubemaps, point lights, and the profiles, cookies and previews of IES LM-63 photometric files.
//
// A cookie is a transmittance pattern: every preset is a function of where a pixel sits on the spot light's projection square, or of the direction a cubemap texel looks along, so cubemap faces agree where they meet and the same seed always draws the same pattern. Spot cookies keep a black border because engines clamp their sampling to the edge texels, which would otherwise smear the pattern across the whole cone.
package lightcookie

import (
	"fmt"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"image"
	"math"
	"strings"
)

// Light kinds a cookie is drawn for.
const (
	KindSpot  = "spot"  // one square texture projected across the cone
	KindPoint = "point" // a cubemap around the light
)

// Size limits and defaults.
const (
	DefaultSize     = 256
	DefaultFaceSize = 128
	MinSize         = 16
	MaxSize         = 4096
	DefaultBorder   = 2
	MaxSoftness     = 1.0
)

// Options configures one cookie.
type Options struct {
	Preset string
	Kind   string
	// Size is the side of a spot cookie or of one cubemap face, in pixels.
	Size int
	Seed int64
	// Softness widens every edge of the pattern, 0 (crisp) to 1 (very soft).
	Softness float64
	// Border is how many pixels along each edge of a spot cookie are black.
	Border int
	// Count is the preset's repeat count (panes across, slats, bars, blades, rings or cell density); 0 uses the preset's own.
	Count int
	// Rows is the number of window panes down; 0 uses the preset's own.
	Rows int
	// Linear writes transmittance as is rather than sRGB-encoded.
	Linear bool
}

type rgb [3]float64

type preset struct {
	name    string
	summary string
	count   int
	rows    int
	color   bool
	spot    func(c *field, x, y float64) rgb
	sphere  func(c *field, dx, dy, dz float64) rgb
}

var presets []preset

func init() {
	presets = []preset{
		{name: "window", summary: "window frame of count x rows panes with mullions", count: 2, rows: 3, spot: windowSpot, sphere: windowSphere},
		{name: "blinds", summary: "venetian blinds of count slats", count: 12, spot: blindsSpot, sphere: blindsSphere},
		{name: "bars", summary: "prison bars, count bars and two crossbars", count: 6, spot: barsSpot, sphere: barsSphere},
		{name: "fan", summary: "ceiling or vent fan of count swept blades behind a grille", count: 4, spot: fanSpot, sphere: radialSphere(fanSpot)},
		{name: "flashlight", summary: "flashlight hot spot, falloff and count reflector rings", count: 5, spot: flashlightSpot, sphere: radialSphere(flashlightSpot)},
		{name: "foliage", summary: "seeded dappled light through leaves, count sets leaf density", count: 6, spot: foliageSpot, sphere: foliageSphere},
		{name: "caustics", summary: "seeded water caustic network, count sets cell density", count: 3, spot: causticsSpot, sphere: causticsSphere},
		{name: "stained-glass", summary: "seeded coloured glass cells with lead came, count sets cell density", count: 4, color: true, spot: stainedSpot, sphere: stainedSphere},
	}
}

// Presets returns the preset names in a fixed order.
func Presets() []string {
	out := make([]string, len(presets))
	for i, p := range presets {
		out[i] = p.name
	}
	return out
}

// PresetSummaries returns "name: what it draws" for every preset, for help text.
func PresetSummaries() []string {
	out := make([]string, len(presets))
	for i, p := range presets {
		out[i] = p.name + " (" + p.summary + ")"
	}
	return out
}

func findPreset(name string) (preset, bool) {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, p := range presets {
		if p.name == n {
			return p, true
		}
	}
	return preset{}, false
}

// Cookie is a generated cookie: one image for a spot light, six faces keyed by media.CubeFaceNames for a point light.
type Cookie struct {
	Kind  string
	Spot  *image.NRGBA
	Faces map[string]*image.NRGBA
	// Mean is the mean linear transmittance, and Open the fraction of texels letting through more than half the light.
	Mean, Open float64
	Color      bool
	Count      int
	Rows       int
}

// Generate draws the cookie opts describes.
func Generate(opts Options) (*Cookie, error) {
	p, ok := findPreset(opts.Preset)
	if !ok {
		return nil, fmt.Errorf("lightcookie: unknown preset %q (want one of %s)", opts.Preset, strings.Join(Presets(), ", "))
	}
	if opts.Size < MinSize || opts.Size > MaxSize {
		return nil, fmt.Errorf("lightcookie: size must be in %d..%d, got %d", MinSize, MaxSize, opts.Size)
	}
	if math.IsNaN(opts.Softness) || opts.Softness < 0 || opts.Softness > MaxSoftness {
		return nil, fmt.Errorf("lightcookie: softness must be in 0..%g, got %v", MaxSoftness, opts.Softness)
	}
	if opts.Count < 0 || opts.Count > 64 {
		return nil, fmt.Errorf("lightcookie: count must be in 0..64, got %d", opts.Count)
	}
	if opts.Rows < 0 || opts.Rows > 64 {
		return nil, fmt.Errorf("lightcookie: rows must be in 0..64, got %d", opts.Rows)
	}
	c := &field{seed: uint64(opts.Seed), soft: opts.Softness, count: opts.Count, rows: opts.Rows}
	if c.count == 0 {
		c.count = p.count
	}
	if c.rows == 0 {
		c.rows = p.rows
	}
	out := &Cookie{Kind: opts.Kind, Color: p.color, Count: c.count, Rows: c.rows}
	var st stats
	switch opts.Kind {
	case KindSpot:
		if opts.Border < 1 || opts.Border*2 >= opts.Size {
			return nil, fmt.Errorf("lightcookie: border must be at least 1 and under half the size, got %d", opts.Border)
		}
		out.Spot = spotImage(opts.Size, opts.Border, opts.Linear, &st, func(x, y float64) rgb { return p.spot(c, x, y) })
	case KindPoint:
		out.Faces = cubeFaces(opts.Size, opts.Linear, &st, func(dx, dy, dz float64) rgb { return p.sphere(c, dx, dy, dz) })
	default:
		return nil, fmt.Errorf("lightcookie: kind must be spot or point, got %q", opts.Kind)
	}
	out.Mean, out.Open = st.result()
	return out, nil
}

type stats struct {
	sum  float64
	open int
	n    int
}

func (s *stats) add(v rgb) {
	l := luma(v)
	s.sum += l
	if l > 0.5 {
		s.open++
	}
	s.n++
}

func (s *stats) result() (mean, open float64) {
	if s.n == 0 {
		return 0, 0
	}
	return s.sum / float64(s.n), float64(s.open) / float64(s.n)
}

// spotImage evaluates f over the spot projection square with 2x2 supersampling: x right and y up, both in [-1, 1].
func spotImage(size, border int, linear bool, st *stats, f func(x, y float64) rgb) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	inv := 1 / float64(size)
	for j := range size {
		for i := range size {
			var v rgb
			if i >= border && j >= border && i < size-border && j < size-border {
				for s := range 4 {
					x := (float64(i)+0.25+0.5*float64(s&1))*inv*2 - 1
					y := 1 - (float64(j)+0.25+0.5*float64(s>>1))*inv*2
					v = v.add(f(x, y))
				}
				v = v.scale(0.25)
			}
			st.add(v)
			putPixel(img, i, j, v, linear)
		}
	}
	return img
}

// cubeFaces evaluates f, a function of a unit direction, over the six faces of a cubemap with 2x2 supersampling, in the face convention of media.CubeFaceDir.
func cubeFaces(size int, linear bool, st *stats, f func(dx, dy, dz float64) rgb) map[string]*image.NRGBA {
	faces := make(map[string]*image.NRGBA, 6)
	inv := 1 / float64(size)
	if st == nil {
		st = &stats{}
	}
	for _, name := range mediatexdelight.CubeFaceNames() {
		img := image.NewNRGBA(image.Rect(0, 0, size, size))
		for j := range size {
			for i := range size {
				var v rgb
				for s := range 4 {
					u := (float64(i)+0.25+0.5*float64(s&1))*inv*2 - 1
					w := (float64(j)+0.25+0.5*float64(s>>1))*inv*2 - 1
					dx, dy, dz := mediatexdelight.CubeFaceDir(name, u, w)
					l := 1 / math.Sqrt(dx*dx+dy*dy+dz*dz)
					v = v.add(f(dx*l, dy*l, dz*l))
				}
				v = v.scale(0.25)
				st.add(v)
				putPixel(img, i, j, v, linear)
			}
		}
		faces[name] = img
	}
	return faces
}

// putPixel stores v, clamped to [0, 1], sRGB-encoded unless linear, and opaque: engines that read a cookie's alpha (Unity's built-in pipeline) derive it from the grayscale on import.
func putPixel(img *image.NRGBA, x, y int, v rgb, linear bool) {
	o := img.PixOffset(x, y)
	for k := range 3 {
		c := clamp01(v[k])
		if !linear {
			c = srgbEncode(c)
		}
		img.Pix[o+k] = uint8(math.Round(c * 255))
	}
	img.Pix[o+3] = 255
}

func (a rgb) add(b rgb) rgb       { return rgb{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func (a rgb) scale(s float64) rgb { return rgb{a[0] * s, a[1] * s, a[2] * s} }
func gray(v float64) rgb          { return rgb{v, v, v} }

func luma(v rgb) float64 { return 0.2126*v[0] + 0.7152*v[1] + 0.0722*v[2] }

func clamp01(v float64) float64 {
	if !(v > 0) {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func srgbEncode(c float64) float64 {
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

func smoothstep(e0, e1, x float64) float64 {
	t := clamp01((x - e0) / (e1 - e0))
	return t * t * (3 - 2*t)
}
