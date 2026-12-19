package rendercore

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/texsample"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type PreviewGlass struct {
	Shell          *GlassShell               `json:"-" yaml:"-" xml:"-"`
	Volume         scenemodel.MaterialVolume `json:"-" yaml:"-" xml:"-"`
	WorldTranspose math3d.Mat4
	Thickness      *texsample.Sampler `json:"-" yaml:"-" xml:"-"`
	Factor, Ior    float32            `json:"-" yaml:"-" xml:"-"`
	Mask           *texsample.Sampler
	AlphaBlend     bool `json:"-" yaml:"-" xml:"-"`
}

func Transmits(m *scenemodel.Material) bool {
	return m.Transmission > 0 && !m.Unlit && m.Shader == nil && (m.Metallic < 1 || m.MetallicRoughnessTexture != nil)
}

func HasPreviewGlass(b *scenemodel.Built) bool {
	if b != nil {
		for _, d := range b.Drawables {
			if d == nil {
				continue
			}
			for i := range d.Parts {
				if Transmits(&d.Parts[i].Material) {
					return true
				}
			}
		}
		for _, terrain := range b.TerrainList {
			if terrain == nil {
				continue
			}
			for _, layer := range terrain.Foliage {
				if layer == nil {
					continue
				}
				for i := range layer.Parts {
					if Transmits(&layer.Parts[i].Material) {
						return true
					}
				}
			}
		}
	}
	return false
}

type GlassRay struct {
	Entry, Exit         math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	U, V, Cos, Path     float32
	Reflected, Outgoing math3d.Vec3 `json:"-" yaml:"-" xml:"-"`
	Sky                 bool
}

// Both screen and scene rays use the same entry angle, exit direction and optical distance. The intermediate direction also lets the screen pass clip a slab against known depth.
func GlassInterface(pos, ray, n math3d.Vec3, ior, thickness float32, shell *GlassShell) (GlassRay, math3d.Vec3, bool) {
	cos := -n.Dot(ray)
	if cos < 0 {
		n = n.Scale(-1)
		cos = -cos
	}
	cos = Clamp01f32(cos)
	result := GlassRay{Entry: pos, Exit: pos, Cos: cos, Outgoing: ray, Reflected: ray.Add(n.Scale(2 * cos))}

	if (shell == nil && thickness == 0) || (thickness < 0 && ior == 1) {
		return result, math3d.Vec3{}, false
	}
	eta := 1 / ior
	k := 1 - eta*eta*(1-cos*cos)
	if k <= 0 {
		result.Cos = 0
		return result, math3d.Vec3{}, false
	}
	cosT := float32(math.Sqrt(float64(k)))
	dir := ray.Scale(eta).Add(n.Scale(eta*cos - cosT))
	path := max(0, thickness) / cosT
	traced := false
	if shell != nil {
		exit, out, length, ok := shell.Trace(pos, dir, ior)
		if ok {
			if out.LenSq() == 0 {
				result.Cos, result.Path = 0, length
				return result, math3d.Vec3{}, false
			}
			pos, dir, path = exit, out, length
			traced = true
		}
	}
	result.Path = path
	if traced || thickness < 0 {
		result.Exit = pos
		result.Outgoing = dir
	} else {
		result.Exit = pos.Add(dir.Scale(path))
	}
	return result, dir, traced
}
