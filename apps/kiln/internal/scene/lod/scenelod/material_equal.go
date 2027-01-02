package scenelod

import (
	"bytes"
	"cmp"
	"image"
	"math"
	"reflect"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvsets"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MaterialRounding is how far apart the numbers of two equal materials may be: a tolerance for a caller that takes only equal materials for one.
const MaterialRounding = 1e-6

// materialFactors are the fields of scenemodel.Material a tolerance above MaterialRounding is for. The others may hold lengths, angles or times, for which it would be too coarse.
var materialFactors = map[string]bool{
	"BaseColor": true, "Metallic": true, "Roughness": true, "Clearcoat": true, "ClearcoatRoughness": true, "ClearcoatNormalScale": true,
	"Transmission": true, "IOR": true, "Emissive": true, "NormalScale": true, "OcclusionStrength": true, "AlphaCutoff": true,
	"OutlineColor": true, "OutlineWidth": true, "Specular": true, "Dispersion": true,
}

// MaterialsApproxEqual reports whether a and b draw the same. It compares every field but the name and the extras, which do not show: factors within tol, other numbers within tol or MaterialRounding, whichever is less, maps by where they are read and by their content, whose hashes texCache keeps, and the rest exactly.
func MaterialsApproxEqual(a, b scenemodel.Material, tol float64, texCache map[*scenemodel.Texture][32]byte) bool {
	a, b = effectiveMaterial(a), effectiveMaterial(b)
	bareA, bareB := a, b
	sceneuvsets.Clear(&bareA)
	sceneuvsets.Clear(&bareB)
	va, vb := reflect.ValueOf(&bareA).Elem(), reflect.ValueOf(&bareB).Elem()
	strict := min(tol, MaterialRounding)
	fields := func(cache map[*scenemodel.Texture][32]byte) bool {
		for i := range va.NumField() {
			c := materialComparer{strict, cache}
			if materialFactors[va.Type().Field(i).Name] {
				c.tol = tol
			}
			if !c.equal(va.Field(i), vb.Field(i)) {
				return false
			}
		}
		return true
	}
	// Reading images takes the longest, so it is left until nothing else tells the materials apart.
	return fields(nil) &&
		materialComparer{tol: strict}.equal(reflect.ValueOf(sceneuvsets.CoordinatesOf(&a)), reflect.ValueOf(sceneuvsets.CoordinatesOf(&b))) &&
		fields(texCache)
}

// effectiveMaterial returns m without what does not show, and with the settings that draw as if they were not there taken out.
func effectiveMaterial(m scenemodel.Material) scenemodel.Material {
	m.Name, m.Extras = "", ""
	m.IOR = m.EffectiveIOR()
	defaults := scenemodel.MaterialSpecular{Enabled: true, Factor: 1, Color: math3d.Vec3{X: 1, Y: 1, Z: 1}}
	if !m.Specular.Enabled || m.Specular == defaults && m.SpecularTexture == nil && m.SpecularColorTexture == nil {
		m.Specular = scenemodel.MaterialSpecular{}
	}
	if m.Iridescence.Factor == 0 {
		m.Iridescence = scenemodel.MaterialIridescence{}
	}
	if m.ClipPlanes != nil && !m.ClipPlanes.Active() {
		m.ClipPlanes = nil
	}
	if m.Toon.RimThreshold == nil {
		m.Toon.RimThreshold = &defaultRimThreshold
	}
	if m.Toon.RimSmoothness == nil {
		m.Toon.RimSmoothness = &defaultRimSmoothness
	}
	return m
}

var defaultRimThreshold, defaultRimSmoothness = resource.DefaultToonRimThreshold, resource.DefaultToonRimSmoothness

// materialComparer compares the values a material is made of: numbers within tol, and the content of images only with a cache for their hashes.
type materialComparer struct {
	tol   float64
	cache map[*scenemodel.Texture][32]byte
}

func (c materialComparer) equal(a, b reflect.Value) bool {
	switch a.Kind() {
	case reflect.Float32, reflect.Float64:
		x, y := a.Float(), b.Float()
		return x == y || math.Abs(x-y) <= c.tol // two infinities have no difference
	case reflect.Struct:
		for i := range a.NumField() {
			if !c.equal(a.Field(i), b.Field(i)) {
				return false
			}
		}
		return true
	case reflect.Array, reflect.Slice:
		if a.Len() != b.Len() {
			return false
		}
		for i := range a.Len() {
			if !c.equal(a.Index(i), b.Index(i)) {
				return false
			}
		}
		return true
	case reflect.Map:
		return reflect.DeepEqual(a.Interface(), b.Interface())
	case reflect.Pointer:
		if a.IsNil() || b.IsNil() || a.Pointer() == b.Pointer() {
			return a.Pointer() == b.Pointer()
		}
		switch x := a.Interface().(type) {
		case *scenemodel.Texture:
			return c.textures(x, b.Interface().(*scenemodel.Texture))
		case *render3d.GPUTexture, *render3d.GPUCubemap, *render3d.GPUSampler:
			return false
		}
		return c.equal(a.Elem(), b.Elem())
	case reflect.Interface: // a matcap's image
		if a.IsNil() || b.IsNil() {
			return a.IsNil() == b.IsNil()
		}
		return c.textures(&scenemodel.Texture{Image: a.Interface().(image.Image)}, &scenemodel.Texture{Image: b.Interface().(image.Image)})
	}
	return a.Equal(b)
}

func (c materialComparer) textures(a, b *scenemodel.Texture) bool {
	return effectiveSampler(a.Sampler) == effectiveSampler(b.Sampler) && a.Mipmaps == b.Mipmaps && a.Precision == b.Precision &&
		(c.cache == nil || samePacked(a, b) || TextureContentHash(a, c.cache) == TextureContentHash(b, c.cache))
}

// samePacked reports whether a and b are one picture that is still packed (LoadOptions.PackedImages), which saves unpacking it twice to compare.
func samePacked(a, b *scenemodel.Texture) bool {
	packed := func(t *scenemodel.Texture) bool {
		_, ok := t.Image.(*render3d.EncodedImage)
		return ok && t.Encoded != nil
	}
	return packed(a) && packed(b) && bytes.Equal(a.Encoded.Bytes, b.Encoded.Bytes)
}

// effectiveSampler returns s with its defaults written out and without what an image is not sampled by.
func effectiveSampler(s render3d.SamplerOptions) render3d.SamplerOptions {
	s.Label, s.AddressW, s.Retained = "", 0, false
	s.MaxLOD, s.MaxAnisotropy = cmp.Or(s.MaxLOD, 32), cmp.Or(s.MaxAnisotropy, 1)
	return s
}
