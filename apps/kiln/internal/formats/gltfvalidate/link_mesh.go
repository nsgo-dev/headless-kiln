package gltfvalidate

import (
	"strconv"
	"strings"
)

// format is an accessor type with its component type and normalization, as the attribute semantics list what they allow.
type format struct {
	typ        string
	ct         int
	normalized bool
}

func (f format) String() string {
	s := "{" + f.typ + ", " + componentTypeNames[f.ct]
	if f.normalized {
		s += " normalized"
	}
	return s + "}"
}

func accessorFormat(a *accessor) string {
	return format{a.typ, a.componentType, a.normalized}.String()
}

func formatAllowed(a *accessor, allowed []format) bool {
	for _, f := range allowed {
		if f.typ == a.typ && f.ct == a.componentType && f.normalized == a.normalized {
			return true
		}
	}
	return false
}

func formatList(fs []format) string {
	s := make([]string, len(fs))
	for i, f := range fs {
		s[i] = "'" + f.String() + "'"
	}
	return strings.Join(s, ", ")
}

func formats(typ string, cts []int, normalized bool) []format {
	out := make([]format, len(cts))
	for i, ct := range cts {
		out[i] = format{typ, ct, normalized}
	}
	return out
}

var (
	signed      = []int{ctByte, ctShort}
	unsigned    = []int{ctUnsignedByte, ctUnsignedShort}
	allIntegers = []int{ctByte, ctUnsignedByte, ctShort, ctUnsignedShort}
)

// semantic is the attribute semantic of a name without its set index: TEXCOORD for TEXCOORD_1.
func semantic(name string) string {
	for _, s := range []string{"TEXCOORD", "COLOR", "JOINTS", "WEIGHTS"} {
		if strings.HasPrefix(name, s+"_") {
			return s
		}
	}
	return name
}

// attributeFormats returns what a vertex attribute semantic allows, widened by KHR_mesh_quantization when it is used; nil means the semantic is application- or extension-defined and allows any format.
func (c *checker) attributeFormats(name string, morph bool) []format {
	q := c.extUsed["KHR_mesh_quantization"]
	f32 := func(typ string) []format { return []format{{typ, ctFloat, false}} }
	switch semantic(name) {
	case "POSITION":
		out := f32("VEC3")
		if q && morph {
			out = append(append(out, formats("VEC3", signed, false)...), formats("VEC3", signed, true)...)
		} else if q {
			out = append(append(out, formats("VEC3", allIntegers, false)...), formats("VEC3", allIntegers, true)...)
		}
		return out
	case "NORMAL":
		return append(f32("VEC3"), quantized(q, formats("VEC3", signed, true))...)
	case "TANGENT":
		if morph {
			return append(f32("VEC3"), quantized(q, formats("VEC3", signed, true))...)
		}
		return append(f32("VEC4"), quantized(q, formats("VEC4", signed, true))...)
	case "TEXCOORD":
		if morph {
			return append(append(f32("VEC2"), formats("VEC2", allIntegers, true)...), quantized(q, formats("VEC2", signed, false))...)
		}
		out := append(f32("VEC2"), formats("VEC2", unsigned, true)...)
		return append(out, quantized(q, append(formats("VEC2", allIntegers, false), formats("VEC2", signed, true)...))...)
	case "COLOR":
		ints := unsigned
		if morph {
			ints = allIntegers
		}
		out := append(f32("VEC3"), f32("VEC4")...)
		return append(append(out, formats("VEC3", ints, true)...), formats("VEC4", ints, true)...)
	case "JOINTS":
		if morph {
			return []format{}
		}
		return formats("VEC4", unsigned, false)
	case "WEIGHTS":
		if morph {
			return []format{}
		}
		return append(f32("VEC4"), formats("VEC4", unsigned, true)...)
	}
	return nil
}

func quantized(on bool, fs []format) []format {
	if on {
		return fs
	}
	return nil
}

// checkAttributeFormat reports an accessor whose format its semantic does not allow.
func (c *checker) checkAttributeFormat(a *accessor, at attribute, morph bool) {
	allowed := c.attributeFormats(at.name, morph)
	if allowed == nil || formatAllowed(a, allowed) {
		return
	}
	if a.componentType == ctUnsignedInt && !morph {
		c.add("MESH_PRIMITIVE_ATTRIBUTES_ACCESSOR_UNSIGNED_INT", at.ptr)
		return
	}
	c.add("MESH_PRIMITIVE_ATTRIBUTES_ACCESSOR_INVALID_FORMAT", at.ptr, accessorFormat(a), formatList(allowed))
}

var modeNames = []string{"POINTS", "LINES", "LINE_LOOP", "LINE_STRIP", "TRIANGLES", "TRIANGLE_STRIP", "TRIANGLE_FAN"}

func modeCompatible(mode int, n int64) bool {
	switch mode {
	case 0:
		return n >= 1
	case 1:
		return n >= 2 && n%2 == 0
	case 2, 3:
		return n >= 2
	case 4:
		return n >= 3 && n%3 == 0
	}
	return n >= 3
}

var indexFormats = []format{{"SCALAR", ctUnsignedByte, false}, {"SCALAR", ctUnsignedShort, false}, {"SCALAR", ctUnsignedInt, false}}

func (c *checker) linkPrimitive(p *primitive) {
	d := c.doc
	vertexCount := int64(-1)
	base := map[string]*accessor{}
	for _, at := range p.attributes {
		a := c.linkVertexAccessor(p, at)
		if a == nil || !a.valid {
			continue
		}
		base[at.name] = a
		c.checkAttributeFormat(a, at, false)
		if at.name == "POSITION" && (!a.hasMin || !a.hasMax) {
			c.add("MESH_PRIMITIVE_POSITION_ACCESSOR_WITHOUT_BOUNDS", at.ptr)
		}
		if vertexCount >= 0 && a.count != vertexCount {
			c.add("MESH_PRIMITIVE_UNEQUAL_ACCESSOR_COUNT", at.ptr)
		}
		if vertexCount < 0 {
			vertexCount = a.count
		}
	}

	n := vertexCount
	if p.indices >= 0 {
		n = -1
		ptr := p.ptr + "/indices"
		if a := c.accessorAt(ptr, p.indices); a != nil {
			c.useAccessor(a, ptr, useIndex)
			if bv := c.accessorView(a); bv != nil {
				c.useView(bv, viewIndex)
				if bv.byteStride != 0 {
					c.add("MESH_PRIMITIVE_INDICES_ACCESSOR_WITH_BYTESTRIDE", ptr)
				}
			}
			if p.draco {
				c.noData[p.indices] = true
			}
			if a.valid {
				if !formatAllowed(a, indexFormats) {
					c.add("MESH_PRIMITIVE_INDICES_ACCESSOR_INVALID_FORMAT", ptr, accessorFormat(a), formatList(indexFormats))
				}
				n = a.count
			}
		}
	}
	if n > 0 && p.mode >= 0 && !modeCompatible(p.mode, n) {
		c.add("MESH_PRIMITIVE_INCOMPATIBLE_MODE", p.ptr, n, modeNames[p.mode])
	}

	var m *material
	if c.resolve(p.ptr+"/material", p.material, len(d.materials)) {
		m = d.materials[p.material]
		if m != nil {
			m.used = true
		}
	}
	if m != nil {
		for _, ti := range m.textures {
			if !hasAttr(p.attributes, "TEXCOORD_"+strconv.Itoa(ti.uv())) {
				c.add("MESH_PRIMITIVE_TOO_FEW_TEXCOORDS", p.ptr+"/material", ti.name, ti.uv())
			}
		}
	}
	hasTangent := hasAttr(p.attributes, "TANGENT")
	switch {
	case m != nil && m.hasAnisotropy && !hasTangent && m.normal != nil:
		c.add("MESH_PRIMITIVE_GENERATED_TANGENT_SPACE", p.ptr+"/material")
	case m != nil && m.hasAnisotropy && !hasTangent:
		c.add("MESH_PRIMITIVE_NO_TANGENT_SPACE", p.ptr+"/material")
	case hasTangent && (m == nil || (m.normal == nil && m.clearcoatNormal == nil && !m.hasAnisotropy)):
		for _, at := range p.attributes {
			if at.name == "TANGENT" {
				c.add("UNUSED_MESH_TANGENT", at.ptr)
			}
		}
	}

	for _, t := range p.targets {
		for _, at := range t {
			a := c.linkVertexAccessor(p, at)
			if a == nil || !a.valid {
				continue
			}
			c.checkAttributeFormat(a, at, true)
			if at.name == "POSITION" && (!a.hasMin || !a.hasMax) {
				c.add("MESH_PRIMITIVE_POSITION_ACCESSOR_WITHOUT_BOUNDS", at.ptr)
			}
			if b := base[at.name]; b != nil && b.count != a.count {
				c.add("MESH_PRIMITIVE_MORPH_TARGET_INVALID_ATTRIBUTE_COUNT", at.ptr)
			}
		}
	}
	for _, vm := range p.mappings {
		for i, v := range vm.variants {
			c.resolve(vm.ptr+"/variants/"+strconv.Itoa(i), v, len(d.variants))
		}
		if c.resolve(vm.ptr+"/material", vm.material, len(d.materials)) && d.materials[vm.material] != nil {
			d.materials[vm.material].used = true
		}
	}
}

// linkVertexAccessor resolves a vertex attribute or morph target accessor and records its use and its buffer view's.
func (c *checker) linkVertexAccessor(p *primitive, at attribute) *accessor {
	a := c.accessorAt(at.ptr, at.accessor)
	if a == nil {
		return nil
	}
	c.useAccessor(a, at.ptr, useVertex)
	if p.draco {
		c.noData[at.accessor] = true
	}
	bv := c.accessorView(a)
	if bv == nil {
		return a
	}
	c.useView(bv, viewVertex)
	if !a.valid || !bv.valid {
		return a
	}
	bv.attrUsers[at.accessor] = true
	if (bv.byteOffset+a.byteOffset)%4 != 0 || (bv.byteStride == 0 && elementSize(a.typ, a.componentType)%4 != 0) {
		c.add("MESH_PRIMITIVE_ACCESSOR_UNALIGNED", at.ptr)
	}
	return a
}
