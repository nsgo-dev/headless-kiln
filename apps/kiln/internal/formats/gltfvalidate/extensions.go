package gltfvalidate

import (
	"math"
	"strconv"
)

// extensionFunc checks an extension object o found on an object of a given kind, recording what the later passes need on owner, the typed model object it extends.
type extensionFunc func(c *checker, o *obj, owner any)

// extensionHandlers are the extensions whose schema the validator checks, by the kinds of object each may extend: the ratified Khronos and multi-vendor extensions Kiln and NSGo Game write. Any other declared extension is reported as UNSUPPORTED_EXTENSION.
var extensionHandlers map[string]map[string]extensionFunc

// flagExtensions have no JSON objects of their own; declaring them changes what other objects may hold.
var flagExtensions = map[string]bool{"KHR_mesh_quantization": true}

// incompleteExtensions are checked for their JSON only: the validator does not decode their compressed data or resolve their pointers, so their data checks are skipped.
var incompleteExtensions = map[string]bool{
	"KHR_draco_mesh_compression": true,
	"EXT_meshopt_compression":    true,
	"KHR_meshopt_compression":    true,
	"KHR_animation_pointer":      true,
	"KHR_texture_basisu":         true,
}

// mustBeRequired are the extensions an asset cannot be read without, so they must be listed in extensionsRequired whenever they are used.
var mustBeRequired = map[string]bool{"KHR_mesh_quantization": true}

// extensionMimeTypes are the image media types an extension enables, by type.
var extensionMimeTypes = map[string]bool{"image/ktx2": true, "image/webp": true, "image/avif": true}

var mimeExtension = map[string]string{"image/ktx2": "KHR_texture_basisu", "image/webp": "EXT_texture_webp", "image/avif": "EXT_texture_avif"}

var textureInfoKinds = []string{"textureInfo", "material.normalTextureInfo", "material.occlusionTextureInfo"}

func init() {
	onMaterial := func(fn func(c *checker, o *obj, m *material)) map[string]extensionFunc {
		return map[string]extensionFunc{"material": func(c *checker, o *obj, owner any) { fn(c, o, owner.(*material)) }}
	}
	onTexture := func(mime string) map[string]extensionFunc {
		return map[string]extensionFunc{"texture": func(c *checker, o *obj, owner any) {
			t := owner.(*texture)
			if src := o.index("source", true); src >= 0 {
				t.sources = append(t.sources, textureSource{ptr: o.p("source"), image: src, ext: o.ptr, allowed: []string{mime}})
			}
		}}
	}
	transform := map[string]extensionFunc{}
	for _, k := range textureInfoKinds {
		transform[k] = func(c *checker, o *obj, owner any) {
			o.numbers("offset", false, anyNumber, 2)
			o.number("rotation", false)
			o.numbers("scale", false, anyNumber, 2)
			if tc, ok := o.intMin("texCoord", false, 0); ok {
				owner.(*texInfo).transformTexCoord = int(tc)
			}
		}
	}
	meshopt := func(filters ...string) map[string]extensionFunc {
		return map[string]extensionFunc{
			"bufferView": func(c *checker, o *obj, owner any) {
				bv := owner.(*bufferView)
				bv.meshopt = true
				c.meshoptRefs = append(c.meshoptRefs, ref{ptr: o.p("buffer"), index: o.index("buffer", true)})
				o.intMin("byteOffset", false, 0)
				o.intMin("byteLength", true, 1)
				o.intMin("byteStride", true, 1)
				o.intMin("count", true, 1)
				o.enum("mode", true, "ATTRIBUTES", "TRIANGLES", "INDICES")
				o.enum("filter", false, filters...)
			},
			"buffer": func(c *checker, o *obj, owner any) {
				if fb, _ := o.boolean("fallback"); fb {
					owner.(*buffer).fallback = true
				}
			},
		}
	}

	extensionHandlers = map[string]map[string]extensionFunc{
		"KHR_lights_punctual": {
			"root": func(c *checker, o *obj, owner any) {
				for _, lo := range o.objects("lights", true, 1) {
					owner.(*document).lights = append(owner.(*document).lights, c.parseLight(lo))
				}
			},
			"node": func(c *checker, o *obj, owner any) { owner.(*node).light = o.index("light", true) },
		},
		"KHR_materials_variants": {
			"root": func(c *checker, o *obj, owner any) {
				d := owner.(*document)
				for _, vo := range o.objects("variants", true, 1) {
					name := ""
					if vo != nil {
						name, _ = vo.str("name", true)
						vo.finish("KHR_materials_variants.variant", nil)
					}
					d.variants = append(d.variants, name)
				}
			},
			"primitive": func(c *checker, o *obj, owner any) {
				p := owner.(*primitive)
				seen := map[int]bool{}
				for _, mo := range o.objects("mappings", true, 1) {
					if mo == nil {
						continue
					}
					vm := variantMapping{ptr: mo.ptr}
					vm.variants, _ = mo.indices("variants", true, true)
					vm.material = mo.index("material", true)
					mo.finish("KHR_materials_variants.mapping", nil)
					for i, v := range vm.variants {
						if v < 0 {
							continue
						}
						if seen[v] {
							c.add("KHR_MATERIALS_VARIANTS_NON_UNIQUE_VARIANT", mo.p("variants")+"/"+strconv.Itoa(i))
						}
						seen[v] = true
					}
					p.mappings = append(p.mappings, vm)
				}
			},
		},
		"KHR_materials_emissive_strength": onMaterial(func(c *checker, o *obj, m *material) {
			o.numIn("emissiveStrength", false, nonNeg)
			m.emissiveStrength = true
			m.emissivePtr = o.ptr
		}),
		"KHR_materials_unlit": onMaterial(func(c *checker, o *obj, m *material) { m.unlitPtr = o.ptr }),
		"KHR_materials_ior": onMaterial(func(c *checker, o *obj, m *material) {
			if ior, ok := o.number("ior", false); ok && ior != 0 && ior < 1 {
				c.add("VALUE_NOT_IN_RANGE", o.p("ior"), fmtNum(ior))
			}
		}),
		"KHR_materials_transmission": onMaterial(func(c *checker, o *obj, m *material) {
			o.numIn("transmissionFactor", false, unit01)
			c.parseTexInfo(o, "transmissionTexture", "textureInfo", m)
		}),
		"KHR_materials_volume": onMaterial(func(c *checker, o *obj, m *material) {
			m.volumePtr = o.ptr
			m.volumeThickness, _ = o.numIn("thicknessFactor", false, nonNeg)
			c.parseTexInfo(o, "thicknessTexture", "textureInfo", m)
			o.numIn("attenuationDistance", false, positive)
			o.numbers("attenuationColor", false, unit01, 3)
		}),
		"KHR_materials_clearcoat": onMaterial(func(c *checker, o *obj, m *material) {
			o.numIn("clearcoatFactor", false, unit01)
			c.parseTexInfo(o, "clearcoatTexture", "textureInfo", m)
			o.numIn("clearcoatRoughnessFactor", false, unit01)
			c.parseTexInfo(o, "clearcoatRoughnessTexture", "textureInfo", m)
			m.clearcoatNormal = c.parseTexInfo(o, "clearcoatNormalTexture", "material.normalTextureInfo", m)
		}),
		"KHR_materials_sheen": onMaterial(func(c *checker, o *obj, m *material) {
			o.numbers("sheenColorFactor", false, unit01, 3)
			c.parseTexInfo(o, "sheenColorTexture", "textureInfo", m)
			o.numIn("sheenRoughnessFactor", false, unit01)
			c.parseTexInfo(o, "sheenRoughnessTexture", "textureInfo", m)
		}),
		"KHR_materials_specular": onMaterial(func(c *checker, o *obj, m *material) {
			o.numIn("specularFactor", false, unit01)
			c.parseTexInfo(o, "specularTexture", "textureInfo", m)
			o.numbers("specularColorFactor", false, nonNeg, 3)
			c.parseTexInfo(o, "specularColorTexture", "textureInfo", m)
		}),
		"KHR_materials_anisotropy": onMaterial(func(c *checker, o *obj, m *material) {
			m.hasAnisotropy = true
			o.numIn("anisotropyStrength", false, unit01)
			o.number("anisotropyRotation", false)
			m.anisotropy = c.parseTexInfo(o, "anisotropyTexture", "textureInfo", m)
		}),
		"KHR_materials_diffuse_transmission": onMaterial(func(c *checker, o *obj, m *material) {
			o.numIn("diffuseTransmissionFactor", false, unit01)
			c.parseTexInfo(o, "diffuseTransmissionTexture", "textureInfo", m)
			o.numbers("diffuseTransmissionColorFactor", false, unit01, 3)
			c.parseTexInfo(o, "diffuseTransmissionColorTexture", "textureInfo", m)
		}),
		"KHR_texture_transform":   transform,
		"KHR_texture_basisu":      onTexture("image/ktx2"),
		"EXT_texture_webp":        onTexture("image/webp"),
		"EXT_texture_avif":        onTexture("image/avif"),
		"EXT_meshopt_compression": meshopt("NONE", "OCTAHEDRAL", "QUATERNION", "EXPONENTIAL"),
		"KHR_meshopt_compression": meshopt("NONE", "OCTAHEDRAL", "QUATERNION", "EXPONENTIAL", "COLOR"),
		"KHR_draco_mesh_compression": {
			"primitive": func(c *checker, o *obj, owner any) {
				owner.(*primitive).draco = true
				c.dracoRefs = append(c.dracoRefs, ref{ptr: o.p("bufferView"), index: o.index("bufferView", true)})
				if ao := o.child("attributes", true); ao != nil {
					for _, k := range ao.v.keys {
						c.indexValue(ao.take(k, false), ao.p(k))
					}
				}
			},
		},
		"MSFT_lod": {
			"node": func(c *checker, o *obj, owner any) {
				n := owner.(*node)
				n.lodIDs, _ = o.indices("ids", true, true)
				n.lodPtr = o.p("ids")
			},
			"material": func(c *checker, o *obj, owner any) {
				ids, _ := o.indices("ids", true, true)
				for i, id := range ids {
					c.materialLODRefs = append(c.materialLODRefs, ref{ptr: o.p("ids") + "/" + strconv.Itoa(i), index: id})
				}
			},
		},
		"EXT_mesh_gpu_instancing": {
			"node": func(c *checker, o *obj, owner any) {
				n := owner.(*node)
				n.inst = &instancing{ptr: o.p("attributes"), attributes: c.parseAttributes(o.child("attributes", true))}
			},
		},
		"KHR_animation_pointer": {
			"animation.channel.target": func(c *checker, o *obj, owner any) {
				if p, ok := o.str("pointer", true); ok {
					owner.(*channel).pointer = p
				}
			},
		},
	}
}

func (c *checker) parseLight(o *obj) *light {
	if o == nil {
		return nil
	}
	l := &light{ptr: o.ptr}
	typ, _ := o.enum("type", true, "directional", "point", "spot")
	o.numbers("color", false, unit01, 3)
	o.numIn("intensity", false, nonNeg)
	if o.has("range") {
		o.numIn("range", false, positive)
		if typ == "directional" {
			c.add("EXTRA_PROPERTY", o.p("range"))
		}
	}
	if so := o.child("spot", typ == "spot"); so != nil {
		inner, iok := so.numIn("innerConeAngle", false, rng{lo: 0, hi: math.Pi / 2, hiOpen: true})
		outer, ook := so.numIn("outerConeAngle", false, rng{lo: 0, hi: math.Pi / 2, loOpen: true})
		if !so.has("outerConeAngle") {
			outer, ook = math.Pi/4, true
		}
		if !so.has("innerConeAngle") {
			iok = true
		}
		so.finish("KHR_lights_punctual.light.spot", l)
		if iok && ook && outer <= inner {
			c.add("KHR_LIGHTS_PUNCTUAL_LIGHT_SPOT_ANGLES", so.ptr, fmtNum(outer), fmtNum(inner))
		}
		if typ != "spot" && typ != "" {
			c.add("EXTRA_PROPERTY", so.ptr)
		}
	}
	o.finish("KHR_lights_punctual.light", l)
	return l
}
