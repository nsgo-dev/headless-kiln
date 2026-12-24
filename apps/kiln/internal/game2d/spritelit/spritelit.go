// Package spritelit previews a sprite and its normal and specular maps lit as NSGo Game's 2D lighting shades them at run time: every frame is lights2d's CPU ShadeNormalMapSpecular output for a point light orbiting the sprite, ambient alone, or a directional light, with lights2d's own occluders casting the shadows.
package spritelit

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/nsgo-game/pkg/lights2d"
	"github.com/nsgo-dev/nsgo/core"
)

// DefaultLightZ is the height lights2d gives a light whose Height is unset, NewNormalSprite's LightZ.
const DefaultLightZ = 32

// DirectionalAngle is the direction the preview's directional light travels, in lights2d's radians (0 = +X, pi/2 = +Y down): down and to the right, so it comes from the top left.
const DirectionalAngle = math.Pi / 4

// Options configures Preview. Start from DefaultOptions.
type Options struct {
	// Frames is how many positions the point light takes around the sprite, evenly spaced from the right going counter-clockwise on screen.
	Frames int
	// LightColor is the point and directional lights' colour, Ambient the scene's ambient light (RGB scaled by alpha, as lights2d reads it).
	LightColor core.Color
	Ambient    core.Color
	// LightZ is the point light's height above the sprite plane in pixels, lights2d's Light.Height.
	LightZ float64
	// LightRadius is the point light's reach in pixels; 0 is 2.5 times the sprite's longer side.
	LightRadius float64
	// Occluders are rectangles in the sprite's pixels (top left 0,0, y down), which may reach past it; every light casts shadows from them.
	Occluders []image.Rectangle
	// Specular, when set, is the specular map aligned with the sprite whose RGB scaled by alpha weights lights2d's Blinn-Phong highlight, at lights2d.DefaultShininess.
	Specular *image.NRGBA
}

// DefaultOptions returns the defaults of kiln texspritelight -preview.
func DefaultOptions() Options {
	return Options{Frames: 8, LightColor: core.RGB(0xffffff), Ambient: core.RGB(0x262633), LightZ: DefaultLightZ}
}

// Frame is one lit preview frame: the shaded sprite on its backdrop.
type Frame struct {
	// Label names the frame on the contact sheet: the light's angle in degrees, "ambient" or "dir".
	Label string `json:"label"`
	// Kind is point, ambient or directional.
	Kind string `json:"kind"`
	// LightX and LightY are a point light's position in the sprite's pixels (y down).
	LightX float64 `json:"lightX,omitempty"`
	LightY float64 `json:"lightY,omitempty"`
	// MeanLuma is the mean Rec. 709 luma of the shaded sprite's pixels (alpha 0.5 and up), 0 to 1.
	MeanLuma float64     `json:"meanLuma"`
	Image    *image.RGBA `json:"-"`
}

// Report describes a preview; Occluders are Options.Occluders as x, y, w, h in the sprite's pixels.
type Report struct {
	Width       int      `json:"width"`
	Height      int      `json:"height"`
	Margin      int      `json:"margin"`
	LightZ      float64  `json:"lightZ"`
	LightRadius float64  `json:"lightRadius"`
	OrbitRadius float64  `json:"orbitRadius"`
	Occluders   [][4]int `json:"occluders,omitempty"`
	Frames      []Frame  `json:"frames"`
}

var (
	backdrop     = color.RGBA{R: 16, G: 18, B: 24, A: 255}
	occluderFill = color.RGBA{R: 70, G: 74, B: 86, A: 255}
)

// Preview shades diffuse with normalMap, a tangent-space normal map in the green-down convention lights2d decodes (kiln texspritelight -engine nsgo's), the size of diffuse. It returns opts.Frames frames with the point light orbiting the sprite, then one with ambient light alone and one with a directional light, each the sprite on a dark backdrop with a margin for the light, which is marked by a dot in its colour.
func Preview(diffuse, normalMap *image.NRGBA, opts Options) (Report, error) {
	if opts.Frames < 1 || opts.Frames > 64 {
		return Report{}, fmt.Errorf("spritelit: frames must be between 1 and 64, got %d", opts.Frames)
	}
	return render(diffuse, normalMap, opts, true)
}

// Orbit returns frames images of the point light circling the sprite, as Preview's first frames, for an animated preview.
func Orbit(diffuse, normalMap *image.NRGBA, opts Options, frames int) ([]*image.RGBA, error) {
	if frames < 1 || frames > 256 {
		return nil, fmt.Errorf("spritelit: orbit frames must be between 1 and 256, got %d", frames)
	}
	opts.Frames = frames
	r, err := render(diffuse, normalMap, opts, false)
	if err != nil {
		return nil, err
	}
	imgs := make([]*image.RGBA, frames)
	for i := range frames {
		imgs[i] = r.Frames[i].Image
	}
	return imgs, nil
}

// render shades opts.Frames orbit frames, and the ambient and directional frames when extras is set.
func render(diffuse, normalMap *image.NRGBA, opts Options, extras bool) (Report, error) {
	if diffuse == nil || normalMap == nil {
		return Report{}, fmt.Errorf("spritelit: diffuse and normal map are required")
	}
	w, h := diffuse.Bounds().Dx(), diffuse.Bounds().Dy()
	if w <= 0 || h <= 0 {
		return Report{}, fmt.Errorf("spritelit: sprite is empty")
	}
	if nw, nh := normalMap.Bounds().Dx(), normalMap.Bounds().Dy(); nw != w || nh != h {
		return Report{}, fmt.Errorf("spritelit: normal map is %dx%d, the sprite %dx%d", nw, nh, w, h)
	}
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch {
	case !finite(opts.LightZ) || opts.LightZ <= 0:
		return Report{}, fmt.Errorf("spritelit: light z must be > 0, got %v", opts.LightZ)
	case !finite(opts.LightRadius) || opts.LightRadius < 0:
		return Report{}, fmt.Errorf("spritelit: light radius must be >= 0, got %v", opts.LightRadius)
	}
	for i, r := range opts.Occluders {
		if r.Empty() {
			return Report{}, fmt.Errorf("spritelit: occluder %d %v is empty", i, r)
		}
	}
	diffuse, normalMap = origin(diffuse), origin(normalMap)
	spec := opts.Specular
	if spec != nil {
		if sw, sh := spec.Bounds().Dx(), spec.Bounds().Dy(); sw != w || sh != h {
			return Report{}, fmt.Errorf("spritelit: specular map is %dx%d, the sprite %dx%d", sw, sh, w, h)
		}
		spec = origin(spec)
	}

	long := max(w, h)
	margin := max(4, (long+2)/4)
	cw, ch := w+2*margin, h+2*margin
	radius := opts.LightRadius
	if radius == 0 {
		radius = 2.5 * float64(long)
	}
	orbit := float64(long)/2 + float64(margin)/2
	m := float32(margin)
	occ := make([]lights2d.Occluder, len(opts.Occluders))
	for i, r := range opts.Occluders {
		occ[i] = lights2d.RectOccluder(core.Bounds{
			Origin: core.Point{X: core.Points(r.Min.X + margin), Y: core.Points(r.Min.Y + margin)},
			Size:   core.Size{Width: core.Points(r.Dx()), Height: core.Points(r.Dy())},
		})
	}
	report := Report{Width: w, Height: h, Margin: margin, LightZ: opts.LightZ, LightRadius: radius, OrbitRadius: orbit}
	for _, r := range opts.Occluders {
		report.Occluders = append(report.Occluders, [4]int{r.Min.X, r.Min.Y, r.Dx(), r.Dy()})
	}

	cx, cy := float64(w)/2, float64(h)/2
	for k := range opts.Frames {
		deg := 360 * float64(k) / float64(opts.Frames)
		a := deg * math.Pi / 180
		// Counter-clockwise on screen, whose y points down.
		lx, ly := cx+orbit*math.Cos(a), cy-orbit*math.Sin(a)
		l := lights2d.NewLight(float32(lx)+m, float32(ly)+m, float32(radius), opts.LightColor)
		l.Height = float32(opts.LightZ)
		l.CastShadows = len(occ) > 0
		shaded := lights2d.ShadeNormalMapSpecular(diffuse, normalMap, spec, 0, m, m, opts.Ambient, []*lights2d.Light{l}, float32(opts.LightZ), occ)
		f := Frame{Label: fmt.Sprintf("%g", math.Round(deg*10)/10), Kind: "point", LightX: round3(lx), LightY: round3(ly)}
		f.Image, f.MeanLuma = compose(shaded, cw, ch, margin, opts.Occluders, opts.LightColor, image.Pt(int(math.Floor(lx))+margin, int(math.Floor(ly))+margin), true)
		report.Frames = append(report.Frames, f)
	}
	if !extras {
		return report, nil
	}

	shaded := lights2d.ShadeNormalMapWithOccluders(diffuse, normalMap, m, m, opts.Ambient, nil, float32(opts.LightZ), nil)
	f := Frame{Label: "ambient", Kind: "ambient"}
	f.Image, f.MeanLuma = compose(shaded, cw, ch, margin, nil, 0, image.Point{}, false)
	report.Frames = append(report.Frames, f)

	scene := &lights2d.Scene{Ambient: opts.Ambient, Occluders: occ}
	dl := lights2d.NewDirectionalLight(DirectionalAngle, opts.LightColor, 1)
	dl.CastShadows = len(occ) > 0
	scene.DirectionalLights = []*lights2d.DirectionalLight{dl}
	shaded = scene.ShadeNormalMapSpecular(diffuse, normalMap, spec, 0, m, m, float32(opts.LightZ), ^uint32(0))
	f = Frame{Label: "dir", Kind: "directional"}
	f.Image, f.MeanLuma = compose(shaded, cw, ch, margin, opts.Occluders, 0, image.Point{}, false)
	report.Frames = append(report.Frames, f)
	return report, nil
}

// Sheet lays the report's frames out as a labelled contact sheet: in two rows up to 12 frames, in a square grid past that.
func Sheet(r Report) *image.RGBA {
	imgs := make([]*image.RGBA, len(r.Frames))
	labels := make([]string, len(r.Frames))
	for i, f := range r.Frames {
		imgs[i], labels[i] = f.Image, f.Label
	}
	cols, _ := mediacore.SheetGrid(len(imgs))
	if len(imgs) <= 12 {
		cols = (len(imgs) + 1) / 2
	}
	return mediacore.LabeledSheet(imgs, labels, cols)
}

// compose draws the backdrop, the occluders, the light's dot when dot is set, and the shaded sprite over them, and returns the frame with the sprite's mean luma.
func compose(shaded *image.NRGBA, cw, ch, margin int, occluders []image.Rectangle, light core.Color, at image.Point, dot bool) (*image.RGBA, float64) {
	img := image.NewRGBA(image.Rect(0, 0, cw, ch))
	draw.Draw(img, img.Rect, image.NewUniform(backdrop), image.Point{}, draw.Src)
	for _, r := range occluders {
		draw.Draw(img, r.Add(image.Pt(margin, margin)).Intersect(img.Rect), image.NewUniform(occluderFill), image.Point{}, draw.Src)
	}
	if dot {
		lr, lg, lb, _ := light.Components()
		c := color.RGBA{R: uint8(lr*255 + 0.5), G: uint8(lg*255 + 0.5), B: uint8(lb*255 + 0.5), A: 255}
		draw.Draw(img, image.Rect(at.X-1, at.Y-1, at.X+2, at.Y+2).Intersect(img.Rect), image.NewUniform(c), image.Point{}, draw.Src)
	}
	sb := shaded.Bounds()
	draw.Draw(img, image.Rect(margin, margin, margin+sb.Dx(), margin+sb.Dy()), shaded, sb.Min, draw.Over)
	sum, n := 0.0, 0
	for y := sb.Min.Y; y < sb.Max.Y; y++ {
		for x := sb.Min.X; x < sb.Max.X; x++ {
			p := shaded.NRGBAAt(x, y)
			if p.A >= 128 {
				sum += (0.2126*float64(p.R) + 0.7152*float64(p.G) + 0.0722*float64(p.B)) / 255
				n++
			}
		}
	}
	if n == 0 {
		return img, 0
	}
	return img, round3(sum / float64(n))
}

// origin returns img with its bounds at 0,0, as ShadeNormalMap indexes the diffuse and normal map by the same coordinates.
func origin(img *image.NRGBA) *image.NRGBA {
	if img.Rect.Min == (image.Point{}) {
		return img
	}
	out := image.NewNRGBA(image.Rect(0, 0, img.Rect.Dx(), img.Rect.Dy()))
	draw.Draw(out, out.Rect, img, img.Rect.Min, draw.Src)
	return out
}

func round3(v float64) float64 { return math.Round(v*1000) / 1000 }
