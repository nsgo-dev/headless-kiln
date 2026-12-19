package smokesim

import "image"

// Six-way lightmaps follow Unity VFX Graph's Six-way Smoke Lit packing, which Unreal materials share: the positive axes map holds the light from the right, top and back in RGB and the opacity in A, the negative axes map the light from the left, bottom and front in RGB and the emission in A. The axes are the camera's: right and top run across and up the frame, back points away from the camera (a light behind the smoke) and front toward it, so the positive axes are +X, +Y and +Z of Unity's and Unreal's view space.
const (
	SixWayRight = iota
	SixWayTop
	SixWayBack
	SixWayLeft
	SixWayBottom
	SixWayFront
)

// SixWayNames are the six lights in SixWay order: the positive axes map's RGB, then the negative axes map's.
var SixWayNames = [6]string{"right", "top", "back", "left", "bottom", "front"}

// SixWayLights are the directions toward the six lights of view name, in the domain's frame and SixWay order.
func SixWayLights(name string) ([6][3]float64, error) {
	v, err := (&Sim{}).view(name)
	if err != nil {
		return [6][3]float64{}, err
	}
	return v.sixWay(), nil
}

func (v view) sixWay() [6][3]float64 {
	// 0 - x rather than -x, so a zero component stays +0 in the sidecar's JSON.
	neg := func(a [3]float64) [3]float64 { return [3]float64{0 - a[0], 0 - a[1], 0 - a[2]} }
	return [6][3]float64{v.right, v.up, neg(v.toward), neg(v.right), neg(v.up), v.toward}
}

// sixWayMaps returns each cell's transmittance toward each of the six lights of v, in SixWay order.
func (s *Sim) sixWayMaps(o RenderOptions, v view) [6][]float32 {
	var maps [6][]float32
	for i, l := range v.sixWay() {
		o.Light = l
		maps[i] = s.shadowMap(o)
	}
	return maps
}

// putSixWay writes one pixel of both six-way maps. lit is the light each of the six scatters toward the camera, premultiplied and linear; the maps hold it divided by alpha, the pixel's opacity, and sRGB-encoded, the straight colour of the smoke under that light, as the colour sheet's PNG holds its own. The positive map's A is opacity, the colour frame's alpha byte, and the negative map's A is emission, linear.
func putSixWay(pos, neg *image.NRGBA, off int, lit [6]float64, alpha float64, opacity uint8, emission float64) {
	if alpha > 0 {
		for c := range 3 {
			pos.Pix[off+c] = toByte(linearToSRGB(min(lit[c]/alpha, 1)))
			neg.Pix[off+c] = toByte(linearToSRGB(min(lit[3+c]/alpha, 1)))
		}
	}
	pos.Pix[off+3] = opacity
	neg.Pix[off+3] = toByte(emission)
}
