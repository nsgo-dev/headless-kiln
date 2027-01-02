package scenecore7

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// paper is a sheet a studio has to stand a model on, in OKLab: its lightness, its chroma and its hue in degrees.
type paper struct{ light, chroma, hue float64 }

// The papers are few and nearly grey, so that a picture is of the model and two pictures of it compare. A paper stands against its model and not with it. oat, which is warm, sets off steel, black, green and blue, and a figure in clothes. slate, cool and a little darker, is for what is white or cream on the whole and for orange, red and yellow. mist, cool and light, is for what is pale in a good part only, such as a plant in a cream pot, and for glass, which is drawn by what is bright behind it.
var (
	oat   = paper{0.83, 0.015, 80}
	slate = paper{0.765, 0.011, 240}
	mist  = paper{0.90, 0.008, 235}
)

const (
	// meltReach is how near in OKLab a surface is to oat when it can hardly be told from it, and meltShare the share of a model that must be as near for it to stand on mist: more than the face and hands of a figure, and less than the pot of a plant. From paleShare on the model is pale on the whole and stands on slate.
	meltReach, meltShare, paleShare = 0.1, 0.2, 0.35
	// warmChroma is the chroma in OKLab from which the average colour of a model, between red and yellow, is warm enough for it to stand on slate: more than that of a figure with red hair, and less than that of a burger.
	warmChroma = 0.08
	// glassShare is the share of a model that must be glass for it to stand on mist.
	glassShare = 0.3
)

// PaperFor is the colour of the paper that sets off the model of b in the default studio, and StudioPaper in another. It follows from the colours of the model and not from the camera, so every view of a model has the same paper, and it takes more than a part or two painted anew to change it.
func PaperFor(b *scenemodel.Built) core.Color {
	if !inDefaultStudio(b) {
		return StudioPaper(b)
	}
	var area, glass, near, reds, yellows float64
	between := (oat.light + slate.light) / 2
	ol, oa, ob := oat.lab()
	eachSurface(b, func(s surface) {
		area += s.area
		glass += s.area * float64(s.glass)
		l, u, v := oklab(s.color)
		// What is lighter than the paper melts into it too, since light shows both near white. Metal mirrors the whole room, of which the paper is a part.
		darker := max(ol-l, 0)
		if off := math.Sqrt(darker*darker + (u-oa)*(u-oa) + (v-ob)*(v-ob)); off < meltReach && l > between {
			near += s.area * float64(1-s.metal) * float64(1-s.glass)
		}
		reds, yellows = reds+s.area*float64(1-s.glass)*u, yellows+s.area*float64(1-s.glass)*v
	})
	hue := math.Atan2(yellows, reds) * 180 / math.Pi
	warm := hue > 10 && hue < 115 && math.Hypot(reds, yellows) > warmChroma*area
	switch {
	case glass > glassShare*area:
		return mist.color()
	case near > paleShare*area || warm:
		return slate.color()
	case near > meltShare*area:
		return mist.color()
	}
	return oat.color()
}

func (p paper) lab() (l, a, b float64) {
	rad := p.hue * math.Pi / 180
	return p.light, p.chroma * math.Cos(rad), p.chroma * math.Sin(rad)
}

func (p paper) color() core.Color { return fromOklab(p.lab()) }

// oklab is the linear colour c in OKLab.
func oklab(c math3d.Vec3) (l, a, b float64) {
	x, y, z := float64(c.X), float64(c.Y), float64(c.Z)
	p := math.Cbrt(0.4122214708*x + 0.5363325363*y + 0.0514459929*z)
	q := math.Cbrt(0.2119034982*x + 0.6806995451*y + 0.1073969566*z)
	r := math.Cbrt(0.0883024619*x + 0.2817188376*y + 0.6299787005*z)
	return 0.2104542553*p + 0.7936177850*q - 0.0040720468*r, 1.9779984951*p - 2.4285922050*q + 0.4505937099*r, 0.0259040371*p + 0.7827717662*q - 0.8086757660*r
}

// fromOklab is the sRGB colour of an OKLab one.
func fromOklab(l, a, b float64) core.Color {
	cube := func(x float64) float64 { return x * x * x }
	p, q, r := cube(l+0.3963377774*a+0.2158037573*b), cube(l-0.1055613458*a-0.0638541728*b), cube(l-0.0894841775*a-1.2914855480*b)
	var rgb uint32
	for _, c := range [3]float64{4.0767416621*p - 3.3077115913*q + 0.2309699292*r, -1.2684380046*p + 2.6097574011*q - 0.3413193965*r, -0.0041960863*p - 0.7034186147*q + 1.7076147010*r} {
		c = min(max(c, 0), 1)
		if c <= 0.0031308 {
			c *= 12.92
		} else {
			c = 1.055*math.Pow(c, 1/2.4) - 0.055
		}
		rgb = rgb<<8 | uint32(math.Round(0xff*c))
	}
	return core.RGB(rgb)
}
