package pointcache

import (
	"image"
	"image/color"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// SidecarVersion is the version of the point texture sidecar's layout.
const SidecarVersion = 1

// Layout returns the size of the square-ish point texture for n points: the narrowest width whose square holds them, and as few rows as they fill.
func Layout(n int) (width, height int) {
	if n <= 0 {
		return 1, 1
	}
	width = int(math.Ceil(math.Sqrt(float64(n))))
	for width*width < n {
		width++
	}
	for width > 1 && (width-1)*(width-1) >= n {
		width--
	}
	height = (n + width - 1) / width
	return width, height
}

// Sidecar describes a set of point textures for engines that read textures rather than .pcache files.
type Sidecar struct {
	Version   int    `json:"version"`
	Generator string `json:"generator"`
	Mode      Mode   `json:"mode"`
	Seed      int64  `json:"seed"`
	Uniform   bool   `json:"uniform,omitempty"`
	// Count is the number of points; pixels from Count on are padding with every channel 0.
	Count  int `json:"count"`
	Width  int `json:"width"`
	Height int `json:"height"`
	// Order says which pixel holds point i.
	Order  string       `json:"order"`
	Bounds SidecarBound `json:"bounds"`
	// Textures has one entry per attribute, position first.
	Textures []SidecarTexture `json:"textures"`
}

// SidecarBound is the box around the points.
type SidecarBound struct {
	Min [3]float32 `json:"min"`
	Max [3]float32 `json:"max"`
}

// SidecarTexture is one attribute's texture. A shader recovers channel k of point i as texel[k]·Scale[k] + Offset[k].
type SidecarTexture struct {
	Attribute Attr   `json:"attribute"`
	File      string `json:"file"`
	// Encoding is float32 for EXR and unorm16 for PNG.
	Encoding string `json:"encoding"`
	// Channels names what R, G, B and A hold.
	Channels [4]string  `json:"channels"`
	Scale    [4]float32 `json:"scale"`
	Offset   [4]float32 `json:"offset"`
}

// PointOrder is the Sidecar.Order every point texture uses.
const PointOrder = "row-major from the top-left pixel: point i is at x = i mod width, y = i div width"

// channels returns what each texel channel of attribute a holds; position, normal and uv textures set A to 1 on every point so padding stands out.
func channels(a Attr) [4]string {
	switch a {
	case Position:
		return [4]string{"position.x", "position.y", "position.z", "1"}
	case Normal:
		return [4]string{"normal.x", "normal.y", "normal.z", "1"}
	case UV:
		return [4]string{"uv.x", "uv.y", "0", "1"}
	case Color:
		return [4]string{"color.r", "color.g", "color.b", "color.a"}
	case Albedo:
		return [4]string{"albedo.r", "albedo.g", "albedo.b", "albedo.a"}
	}
	return [4]string{}
}

// texel returns point i's four channel values of attribute a before encoding.
func (c *Cloud) texel(a Attr, i int) [4]float32 {
	v := c.Values(a, i)
	switch len(v) {
	case 2:
		return [4]float32{v[0], v[1], 0, 1}
	case 3:
		return [4]float32{v[0], v[1], v[2], 1}
	}
	return [4]float32{v[0], v[1], v[2], v[3]}
}

// FloatTexture returns attribute a's point texture as exact float32 texels for an EXR, with its decode of scale 1 and offset 0.
func FloatTexture(c *Cloud, a Attr) (*mediaexr.LinearImage, SidecarTexture) {
	w, h := Layout(c.Len())
	img := mediaexr.NewLinearImage(w, h)
	for i := range c.Len() {
		img.Set(i%w, i/w, c.texel(a, i))
	}
	return img, SidecarTexture{Attribute: a, Encoding: "float32", Channels: channels(a), Scale: [4]float32{1, 1, 1, 1}}
}

// UnormTexture returns attribute a's point texture quantized to 16 bits per channel for a PNG, with the decode back to values: positions and UVs span their bounds, normals map -1..1, and colours keep 0..1, clamped.
func UnormTexture(c *Cloud, a Attr) (*image.NRGBA64, SidecarTexture) {
	w, h := Layout(c.Len())
	t := SidecarTexture{Attribute: a, Encoding: "unorm16", Channels: channels(a), Scale: [4]float32{1, 1, 1, 1}}
	switch a {
	case Position:
		for k := range 3 {
			t.Offset[k], t.Scale[k] = c.Min[k], c.Max[k]-c.Min[k]
		}
	case Normal:
		t.Scale, t.Offset = [4]float32{2, 2, 2, 1}, [4]float32{-1, -1, -1, 0}
	case UV:
		lo, hi := [2]float32{}, [2]float32{}
		for i, uv := range c.UVs {
			for k := range 2 {
				if i == 0 {
					lo[k], hi[k] = uv[k], uv[k]
				}
				lo[k], hi[k] = min(lo[k], uv[k]), max(hi[k], uv[k])
			}
		}
		for k := range 2 {
			t.Offset[k], t.Scale[k] = lo[k], hi[k]-lo[k]
		}
	}
	img := image.NewNRGBA64(image.Rect(0, 0, w, h))
	q := func(v, scale, offset float32) uint16 {
		if scale == 0 {
			return 0
		}
		f := (float64(v) - float64(offset)) / float64(scale)
		return uint16(math.Round(min(1, max(0, f)) * 0xffff))
	}
	for i := range c.Len() {
		v := c.texel(a, i)
		img.SetNRGBA64(i%w, i/w, color.NRGBA64{
			R: q(v[0], t.Scale[0], t.Offset[0]),
			G: q(v[1], t.Scale[1], t.Offset[1]),
			B: q(v[2], t.Scale[2], t.Offset[2]),
			A: q(v[3], t.Scale[3], t.Offset[3]),
		})
	}
	return img, t
}
