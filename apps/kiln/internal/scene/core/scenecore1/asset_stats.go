package scenecore1

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TextureInfo is one texture the visible parts sample, with the material slots that sample it.
type TextureInfo struct {
	Name            string   `json:"name"`
	Width           int      `json:"width"`
	Height          int      `json:"height"`
	Slots           []string `json:"slots"`
	Bytes           int64    `json:"bytes"`
	CompressedBytes int64    `json:"compressedBytes"`
}

// PartTexelDensity is the texels per metre of one part's largest texture over its surface at the current pose.
type PartTexelDensity struct {
	Object         string  `json:"object"`
	Node           string  `json:"node,omitempty"`
	Part           int     `json:"part"`
	TexelsPerMetre float64 `json:"texelsPerMetre"`
}

// materialSlots are a material's texture slots in the order stats list them.
func MaterialSlots(m *scenemodel.Material) []struct {
	Name string              `json:"-" yaml:"-" xml:"-"`
	Tex  *scenemodel.Texture `json:"-" yaml:"-" xml:"-"`
} {
	return []struct {
		Name string              `json:"-" yaml:"-" xml:"-"`
		Tex  *scenemodel.Texture `json:"-" yaml:"-" xml:"-"`
	}{
		{"baseColor", m.BaseColorTexture},
		{"metallicRoughness", m.MetallicRoughnessTexture},
		{"roughness", m.RoughnessTexture},
		{"normal", m.NormalTexture},
		{"occlusion", m.OcclusionTexture},
		{"emissive", m.EmissiveTexture},
		{"transmission", m.TransmissionTexture},
	}
}

func NodeName(d *scenemodel.Drawable) string {
	if d.Node.Name == d.Object {
		return ""
	}
	return d.Node.Name
}

func Round2(v float64) float64 { return math.Round(v*100) / 100 }

// texelsPerMetre is sqrt(texture texels covered / world area) over a part's triangles: how many texels of a w x h texture, repeated uvScale times, span a metre of its surface.
func TexelsPerMetre(pos []math3d.Vec3, uvs []math3d.Vec2, idx []uint32, uvScale [2]float32, w, h int) (float64, bool) {
	at := func(i int) int { return i }
	n := len(pos)
	if len(idx) >= 3 {
		n = len(idx)
		at = func(i int) int { return int(idx[i]) }
	}
	var worldArea, uvArea float64
	for i := 0; i+2 < n; i += 3 {
		a, b, c := at(i), at(i+1), at(i+2)
		if max(a, b, c) >= len(pos) {
			continue
		}
		e1, e2 := pos[b].Sub(pos[a]), pos[c].Sub(pos[a])
		worldArea += float64(e1.Cross(e2).Len()) / 2
		u1, v1 := float64(uvs[b].X-uvs[a].X), float64(uvs[b].Y-uvs[a].Y)
		u2, v2 := float64(uvs[c].X-uvs[a].X), float64(uvs[c].Y-uvs[a].Y)
		uvArea += math.Abs(u1*v2-u2*v1) / 2
	}
	sx, sy := float64(uvScale[0]), float64(uvScale[1])
	if sx == 0 && sy == 0 {
		sx, sy = 1, 1
	}
	uvArea *= math.Abs(sx * sy)
	if worldArea <= 1e-12 || uvArea <= 0 {
		return 0, false
	}
	return math.Sqrt(uvArea * float64(w) * float64(h) / worldArea), true
}

// samplePixels calls fn with at most about 256x256 evenly spaced texels of img, non-premultiplied.
func SamplePixels(img image.Image, fn func(c color.NRGBA)) {
	b := img.Bounds()
	step := max(1, (max(b.Dx(), b.Dy())+255)/256)
	for y := b.Min.Y; y < b.Max.Y; y += step {
		for x := b.Min.X; x < b.Max.X; x += step {
			fn(color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA))
		}
	}
}

func SrgbToLinear(c float64) float64 {
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func InternalLinearToSRGB(c float64) float64 {
	if c <= 0.0031308 {
		return c * 12.92
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

func (d PartTexelDensity) Label() string {
	id := d.Object
	if d.Node != "" {
		id += "/" + d.Node
	}
	return fmt.Sprintf("%s part %d", id, d.Part)
}

// PBR plausibility: albedo between about 30 and 240 in sRGB (charcoal to fresh snow), and metalness at 0 or 1 except at the transitions between them.
const (
	AlbedoMinSRGB         = 30
	AlbedoMaxSRGB         = 240
	MetallicMixedFraction = 0.25
	MetallicMixedLow      = 0.1
	MetallicMixedHigh     = 0.9
	AlbedoMinAlpha        = 0.5
)

func TexImage(t *scenemodel.Texture) image.Image {
	if t == nil {
		return nil
	}
	return t.Image
}

// TextureName returns the name of the image t was loaded from, for reports and for the names Kiln derives from it: Texture.SourceName ("" for an unnamed glTF image) while t.Name is still the "image <n> (<name>)" or "image <n>" label NSGo Game gives a glTF texture, and t.Name otherwise.
func TextureName(t *scenemodel.Texture) string {
	label := ""
	if t.SourceName() != "" {
		label = " (" + t.SourceName() + ")"
	}
	if n, ok := strings.CutPrefix(t.Name, "image "); ok {
		if n, ok = strings.CutSuffix(n, label); ok {
			if _, err := strconv.ParseUint(n, 10, 32); err == nil {
				return t.SourceName()
			}
		}
	}
	return t.Name
}
