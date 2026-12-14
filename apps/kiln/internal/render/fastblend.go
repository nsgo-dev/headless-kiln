package render

import (
	"cmp"
	"image/color"
	"math"
	"slices"

	"github.com/nsgo-dev/game/pkg/scenemodel"
)

type fpLayer struct {
	tri       int32
	z, w0, w1 float32
}

// Reuse the per-pixel lists only within one worker. Opaque tiles need no layer storage.
type fpLayers [fastTilePixels][]fpLayer

func (l *fpLayers) visible(i int, depth float32) []fpLayer {
	layers := l[i]
	l[i] = layers[:0]
	n := 0
	for _, f := range layers {
		if f.z < depth {
			layers[n] = f
			n++
		}
	}
	layers = layers[:n]
	if n > 1 {
		slices.SortFunc(layers, func(a, b fpLayer) int {
			if a.z == b.z {
				return cmp.Compare(a.tri, b.tri)
			}
			return cmp.Compare(b.z, a.z)
		})
	}
	return layers
}

// Only one of two adjacent triangles may blend a shared edge. Evaluate edge signs relative to the sample to avoid drift from the incremental barycentrics.
func (t *fpTri) ownsSample(x, y float32) bool {
	edge := func(ax, ay, bx, by float32) bool {
		if t.area < 0 {
			ax, bx = bx, ax
			ay, by = by, ay
		}
		e := (float64(ax)-float64(x))*(float64(by)-float64(y)) - (float64(ay)-float64(y))*(float64(bx)-float64(x))
		return e > 0 || e == 0 && (ay > by || ay == by && ax < bx)
	}
	return edge(t.x0, t.y0, t.x1, t.y1) && edge(t.x1, t.y1, t.x2, t.y2) && edge(t.x2, t.y2, t.x0, t.y0)
}

// Composite in linear light, converting to Go's premultiplied display RGBA only after the last layer.
var previewLinear = func() [256]float64 {
	var table [256]float64
	for i := range table {
		table[i] = math.Pow(float64(i)/255, 2.2)
	}
	return table
}()

type fpComposite struct {
	rgb   [3]float64
	alpha float64
}

func (dst *fpComposite) over(c color.RGBA, a float64, mode scenemodel.MaterialBlend) {
	src := [3]float64{previewLinear[c.R], previewLinear[c.G], previewLinear[c.B]}
	for i, s := range src {
		d := dst.rgb[i]
		switch mode {
		case scenemodel.MaterialBlendAdd:
			dst.rgb[i] = min(1, d+s*a)
		case scenemodel.MaterialBlendMultiply:
			dst.rgb[i] = s * d
		case scenemodel.MaterialBlendScreen:
			dst.rgb[i] = s*(1-d) + d
		default:
			dst.rgb[i] = s*a + d*(1-a)
		}
	}
	switch mode {
	case scenemodel.MaterialBlendAdd:
		dst.alpha = min(1, dst.alpha+a)
	case scenemodel.MaterialBlendMultiply:
		dst.alpha *= a
	default:
		dst.alpha = a + dst.alpha*(1-a)
	}
}

func (dst fpComposite) rgba() color.RGBA {
	if dst.alpha <= 0 {
		return color.RGBA{}
	}
	channel := func(v float64) uint8 {
		return clampByte(math.Pow(min(1, v/dst.alpha), 1/2.2) * 255 * dst.alpha)
	}
	return color.RGBA{R: channel(dst.rgb[0]), G: channel(dst.rgb[1]), B: channel(dst.rgb[2]), A: clampByte(dst.alpha * 255)}
}

func (dst *fpComposite) blendVisible(src color.RGBA, alpha float32, mode scenemodel.MaterialBlend) bool {
	if !(alpha > 0) && mode != scenemodel.MaterialBlendMultiply && mode != scenemodel.MaterialBlendScreen {
		return false
	}
	dst.over(src, float64(max(0, min(1, alpha))), mode)
	return true
}
