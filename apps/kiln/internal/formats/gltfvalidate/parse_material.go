package gltfvalidate

func (c *checker) parseMaterial(o *obj) *material {
	if o == nil {
		return nil
	}
	m := &material{ptr: o.ptr, alphaMode: "OPAQUE", ext: map[string]bool{}}
	if pbr := o.child("pbrMetallicRoughness", false); pbr != nil {
		pbr.numbers("baseColorFactor", false, unit01, 4)
		c.parseTexInfo(pbr, "baseColorTexture", "textureInfo", m)
		pbr.numIn("metallicFactor", false, unit01)
		pbr.numIn("roughnessFactor", false, unit01)
		c.parseTexInfo(pbr, "metallicRoughnessTexture", "textureInfo", m)
		pbr.finish("material.pbrMetallicRoughness", m)
	}
	m.normal = c.parseTexInfo(o, "normalTexture", "material.normalTextureInfo", m)
	c.parseTexInfo(o, "occlusionTexture", "material.occlusionTextureInfo", m)
	c.parseTexInfo(o, "emissiveTexture", "textureInfo", m)
	if o.has("emissiveFactor") {
		m.emissiveFactor = o.numbers("emissiveFactor", false, unit01, 3)
	}
	if mode, ok := o.enum("alphaMode", false, "OPAQUE", "MASK", "BLEND"); ok {
		m.alphaMode = mode
	}
	if _, ok := o.numIn("alphaCutoff", false, nonNeg); ok || o.has("alphaCutoff") {
		m.alphaCutoffPtr = o.p("alphaCutoff")
	}
	m.doubleSided, _ = o.boolean("doubleSided")
	if ev := o.v.vals["extensions"]; ev != nil && ev.kind == kindObject {
		for _, k := range ev.keys {
			m.ext[k] = true
		}
	}
	o.finish("material", m)

	if m.alphaCutoffPtr != "" && m.alphaMode != "MASK" {
		c.add("MATERIAL_ALPHA_CUTOFF_INVALID_MODE", m.alphaCutoffPtr)
	}
	if m.emissiveStrength && (m.emissiveFactor == nil || (m.emissiveFactor[0] == 0 && m.emissiveFactor[1] == 0 && m.emissiveFactor[2] == 0)) {
		c.add("KHR_MATERIALS_EMISSIVE_STRENGTH_ZERO_FACTOR", m.emissivePtr)
	}
	if m.volumePtr != "" {
		if !m.ext["KHR_materials_transmission"] && !m.ext["KHR_materials_diffuse_transmission"] {
			c.add("KHR_MATERIALS_VOLUME_NO_TRANSMISSION", m.volumePtr)
		}
		if m.doubleSided && m.volumeThickness > 0 {
			c.add("KHR_MATERIALS_VOLUME_DOUBLE_SIDED", m.volumePtr)
		}
	}
	if m.normal != nil && m.clearcoatNormal != nil && m.normal.uv() != m.clearcoatNormal.uv() {
		c.add("KHR_MATERIALS_CLEARCOAT_CLEARCOAT_NORMAL_TEXTURE_TEXCOORD", m.clearcoatNormal.ptr)
	}
	if m.normal != nil && m.anisotropy != nil && m.normal.uv() != m.anisotropy.uv() {
		c.add("KHR_MATERIALS_ANISOTROPY_ANISOTROPY_TEXTURE_TEXCOORD", m.anisotropy.ptr)
	}
	if m.unlitPtr != "" {
		for _, other := range shadingExtensions {
			if m.ext[other] {
				c.add("MULTIPLE_EXTENSIONS", m.unlitPtr)
				break
			}
		}
	}
	return m
}

// shadingExtensions are the material extensions that change shading, which an unlit material ignores.
var shadingExtensions = []string{
	"KHR_materials_anisotropy", "KHR_materials_clearcoat", "KHR_materials_diffuse_transmission", "KHR_materials_dispersion", "KHR_materials_ior", "KHR_materials_iridescence", "KHR_materials_pbrSpecularGlossiness", "KHR_materials_sheen", "KHR_materials_specular", "KHR_materials_transmission", "KHR_materials_volume",
}

// parseTexInfo reads the texture binding o[key] of a material, adding it to the material's bindings.
func (c *checker) parseTexInfo(o *obj, key, kind string, m *material) *texInfo {
	to := o.child(key, false)
	if to == nil {
		return nil
	}
	t := &texInfo{ptr: to.ptr, name: key, index: to.index("index", true), transformTexCoord: -1}
	if tc, ok := to.intMin("texCoord", false, 0); ok {
		t.texCoord = int(tc)
	}
	switch kind {
	case "material.normalTextureInfo":
		to.number("scale", false)
	case "material.occlusionTextureInfo":
		to.numIn("strength", false, unit01)
	}
	to.finish(kind, t)
	m.textures = append(m.textures, t)
	return t
}
