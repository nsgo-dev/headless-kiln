package gltfvalidate

import "strconv"

// resolve checks that index refers to one of n objects, reporting UNRESOLVED_REFERENCE when it does not; -1, an absent or already reported reference, is false without a report.
func (c *checker) resolve(ptr string, index, n int) bool {
	if index < 0 {
		return false
	}
	if index >= n {
		c.add("UNRESOLVED_REFERENCE", ptr, index)
		return false
	}
	return true
}

func (c *checker) bufferAt(ptr string, i int) *buffer {
	if c.resolve(ptr, i, len(c.doc.buffers)) {
		return c.doc.buffers[i]
	}
	return nil
}

func (c *checker) viewAt(ptr string, i int) *bufferView {
	if c.resolve(ptr, i, len(c.doc.bufferViews)) {
		return c.doc.bufferViews[i]
	}
	return nil
}

func (c *checker) accessorAt(ptr string, i int) *accessor {
	if c.resolve(ptr, i, len(c.doc.accessors)) {
		return c.doc.accessors[i]
	}
	return nil
}

func (c *checker) nodeAt(ptr string, i int) *node {
	if c.resolve(ptr, i, len(c.doc.nodes)) {
		return c.doc.nodes[i]
	}
	return nil
}

// Accessor usages, for ACCESSOR_USAGE_OVERRIDE: one accessor serves one purpose.
const (
	useVertex     = "VertexAttribute"
	useIndex      = "Index"
	useIBM        = "IBM"
	useAnimInput  = "AnimationInput"
	useAnimOutput = "AnimationOutput"
	useInstancing = "Instancing"
)

func (c *checker) useAccessor(a *accessor, ptr, usage string) {
	a.used = true
	if a.usage == "" {
		a.usage = usage
	} else if a.usage != usage {
		c.add("ACCESSOR_USAGE_OVERRIDE", ptr, a.usage, usage)
	}
}

// Buffer view usages: vertex attributes, indices, or anything else (images, inverse bind matrices, animation keys), which must leave target undefined.
const (
	viewVertex = "ARRAY_BUFFER"
	viewIndex  = "ELEMENT_ARRAY_BUFFER"
	viewOther  = "OTHER"
)

func targetUsage(t int) string {
	switch t {
	case targetArrayBuffer:
		return viewVertex
	case targetElementArrayBuffer:
		return viewIndex
	}
	return ""
}

// useView records what a buffer view holds, reporting a target that disagrees with it or a second, different use.
func (c *checker) useView(bv *bufferView, usage string) {
	if bv == nil {
		return
	}
	if bv.usage == "" {
		bv.usage = usage
		if t := targetUsage(bv.target); t != "" && t != usage {
			c.add("BUFFER_VIEW_TARGET_OVERRIDE", bv.ptr, t, usage)
		} else if bv.target == 0 && usage != viewOther && !bv.meshopt {
			c.add("BUFFER_VIEW_TARGET_MISSING", bv.ptr)
		}
		return
	}
	if bv.usage != usage {
		c.add("BUFFER_VIEW_TARGET_OVERRIDE", bv.ptr, bv.usage, usage)
	}
}

// accessorView returns the buffer view an accessor reads, when it has one.
func (c *checker) accessorView(a *accessor) *bufferView {
	if a == nil || a.bufferView < 0 || a.bufferView >= len(c.doc.bufferViews) {
		return nil
	}
	return c.doc.bufferViews[a.bufferView]
}

// link checks references and the rules that relate objects to each other.
func (c *checker) link() {
	d := c.doc
	for _, bv := range d.bufferViews {
		if bv == nil {
			continue
		}
		if b := c.bufferAt(bv.ptr+"/buffer", bv.buffer); b != nil {
			b.used = true
			if bv.valid && b.byteLength > 0 && bv.byteOffset+bv.byteLength > b.byteLength {
				c.add("BUFFER_VIEW_TOO_LONG", bv.ptr, bv.buffer, b.byteLength)
				bv.valid = false
			}
		} else {
			bv.valid = false
		}
	}
	for _, r := range c.meshoptRefs {
		if b := c.bufferAt(r.ptr, r.index); b != nil {
			b.used = true
		}
	}
	for _, a := range d.accessors {
		c.linkAccessor(a)
	}
	for _, im := range d.images {
		if im == nil || im.bufferView < 0 {
			continue
		}
		if bv := c.viewAt(im.ptr+"/bufferView", im.bufferView); bv != nil {
			bv.used = true
			c.useView(bv, viewOther)
			if bv.byteStride != 0 {
				c.add("IMAGE_BUFFER_VIEW_WITH_BYTESTRIDE", im.ptr+"/bufferView")
			}
		}
	}
	for _, t := range d.textures {
		if t == nil {
			continue
		}
		if c.resolve(t.ptr+"/sampler", t.sampler, len(d.samplers)) && d.samplers[t.sampler] != nil {
			d.samplers[t.sampler].used = true
		}
		for _, s := range t.sources {
			if c.resolve(s.ptr, s.image, len(d.images)) && d.images[s.image] != nil {
				d.images[s.image].used = true
			}
		}
	}
	for _, m := range d.materials {
		if m == nil {
			continue
		}
		for _, ti := range m.textures {
			if c.resolve(ti.ptr+"/index", ti.index, len(d.textures)) && d.textures[ti.index] != nil {
				d.textures[ti.index].used = true
			}
		}
	}
	for _, r := range c.materialLODRefs {
		if c.resolve(r.ptr, r.index, len(d.materials)) && d.materials[r.index] != nil {
			d.materials[r.index].used = true
		}
	}
	for _, r := range c.dracoRefs {
		if bv := c.viewAt(r.ptr, r.index); bv != nil {
			bv.used = true
		}
	}
	for _, m := range d.meshes {
		if m == nil {
			continue
		}
		for _, p := range m.primitives {
			if p != nil {
				c.linkPrimitive(p)
			}
		}
	}
	for _, bv := range d.bufferViews {
		if bv != nil && len(bv.attrUsers) > 1 && bv.byteStride == 0 {
			c.add("MESH_PRIMITIVE_ACCESSOR_WITHOUT_BYTESTRIDE", bv.ptr)
		}
	}
	c.linkNodes()
	for _, s := range d.skins {
		if s != nil {
			c.linkSkin(s)
		}
	}
	c.linkScenes()
	c.linkNodeSkins()
	for _, a := range d.animations {
		if a != nil {
			c.linkAnimation(a)
		}
	}
}

func (c *checker) linkAccessor(a *accessor) {
	if a == nil {
		return
	}
	if a.bufferView >= 0 {
		bv := c.viewAt(a.ptr+"/bufferView", a.bufferView)
		if bv == nil {
			a.valid = false
		} else {
			bv.used = true
			if a.valid && bv.valid {
				c.checkAccessorFits(a, bv)
			}
		}
	}
	if s := a.sparse; s != nil {
		iv := c.viewAt(s.ptr+"/indices/bufferView", s.idxView)
		vv := c.viewAt(s.ptr+"/values/bufferView", s.valView)
		if iv != nil {
			iv.used = true
			c.useView(iv, viewOther)
			if a.valid && iv.valid && s.idxOffset+s.count*int64(componentSize(s.idxComponent)) > iv.byteLength {
				c.add("ACCESSOR_TOO_LONG", s.ptr+"/indices", s.idxOffset, s.count*int64(componentSize(s.idxComponent)), s.idxView, iv.byteLength)
				a.sparse = nil
			}
		}
		if vv != nil {
			vv.used = true
			if a.valid && vv.valid && s.valOffset+s.count*int64(elementSize(a.typ, a.componentType)) > vv.byteLength {
				c.add("ACCESSOR_TOO_LONG", s.ptr+"/values", s.valOffset, s.count*int64(elementSize(a.typ, a.componentType)), s.valView, vv.byteLength)
				a.sparse = nil
			}
		}
		if iv == nil || vv == nil {
			a.sparse = nil
		}
	}
}

// checkAccessorFits checks an accessor's layout inside its buffer view: stride, length and alignment.
func (c *checker) checkAccessorFits(a *accessor, bv *bufferView) {
	elem := int64(elementSize(a.typ, a.componentType))
	stride := elem
	if bv.byteStride != 0 {
		stride = int64(bv.byteStride)
		if stride < elem {
			c.add("ACCESSOR_SMALL_BYTESTRIDE", a.ptr, bv.byteStride, elem)
			a.valid = false
			return
		}
	}
	length := stride*(a.count-1) + elem
	if a.byteOffset+length > bv.byteLength {
		c.add("ACCESSOR_TOO_LONG", a.ptr, a.byteOffset, length, a.bufferView, bv.byteLength)
		a.valid = false
	}
	cs := int64(componentSize(a.componentType))
	if total := bv.byteOffset + a.byteOffset; total%cs != 0 {
		c.add("ACCESSOR_TOTAL_OFFSET_ALIGNMENT", a.ptr, total, cs)
		a.valid = false
	}
}

func (c *checker) linkNodes() {
	d := c.doc
	for i, n := range d.nodes {
		if n == nil {
			continue
		}
		if c.resolve(n.ptr+"/camera", n.camera, len(d.cameras)) && d.cameras[n.camera] != nil {
			d.cameras[n.camera].used = true
		}
		if c.resolve(n.ptr+"/mesh", n.mesh, len(d.meshes)) && d.meshes[n.mesh] != nil {
			d.meshes[n.mesh].used = true
		} else {
			n.mesh = -1
		}
		if c.resolve(n.ptr+"/skin", n.skin, len(d.skins)) && d.skins[n.skin] != nil {
			d.skins[n.skin].used = true
		} else {
			n.skin = -1
		}
		if n.light >= 0 {
			if c.resolve(n.ptr+"/extensions/KHR_lights_punctual/light", n.light, len(d.lights)) && d.lights[n.light] != nil {
				d.lights[n.light].used = true
			}
		}
		for j, ch := range n.children {
			ptr := n.ptr + "/children/" + strconv.Itoa(j)
			child := c.nodeAt(ptr, ch)
			if child == nil {
				continue
			}
			if child.parent >= 0 && child.parent != i {
				c.add("NODE_PARENT_OVERRIDE", ptr, ch)
				continue
			}
			child.parent = i
		}
		for j, id := range n.lodIDs {
			if lod := c.nodeAt(n.lodPtr+"/"+strconv.Itoa(j), id); lod != nil {
				lod.used = true
			}
		}
		if n.inst != nil {
			c.linkInstancing(n.inst)
		}
		if n.mesh >= 0 && n.skin >= 0 {
			c.meshSkins[n.mesh] = append(c.meshSkins[n.mesh], n.skin)
		}
	}
	// A node that is its own ancestor is in a loop; its children chain never reaches a root.
	for i, n := range d.nodes {
		if n == nil {
			continue
		}
		seen := map[int]bool{i: true}
		for p := n.parent; p >= 0; p = d.nodes[p].parent {
			if seen[p] {
				c.add("NODE_LOOP", n.ptr)
				n.parent = -2
				break
			}
			seen[p] = true
		}
	}
	instances := map[int][]*node{}
	for _, n := range d.nodes {
		if n == nil || n.mesh < 0 {
			continue
		}
		m := d.meshes[n.mesh]
		if m == nil {
			continue
		}
		if n.weights != nil && len(n.weights) != m.numTargets {
			c.add("NODE_WEIGHTS_INVALID", n.ptr+"/weights", len(n.weights), m.numTargets)
		}
		instances[n.mesh] = append(instances[n.mesh], n)
		skinned := meshSkinned(m)
		switch {
		case n.skin >= 0 && !skinned:
			c.add("NODE_SKIN_WITH_NON_SKINNED_MESH", n.ptr)
		case n.skin < 0 && skinned:
			c.add("NODE_SKINNED_MESH_WITHOUT_SKIN", n.ptr)
		}
	}
	// A mesh's default weights matter only to a node that instances it without weights of its own.
	for mi, m := range d.meshes {
		if m == nil || !m.hasWeights || len(instances[mi]) == 0 {
			continue
		}
		overridden := true
		for _, n := range instances[mi] {
			overridden = overridden && n.weights != nil
		}
		if overridden {
			c.add("UNUSED_MESH_WEIGHTS", m.ptr+"/weights")
		}
	}
}

// meshSkinned reports whether every primitive of a mesh has skinning attributes.
func meshSkinned(m *mesh) bool {
	found := false
	for _, p := range m.primitives {
		if p == nil {
			continue
		}
		if !hasAttr(p.attributes, "JOINTS_0") || !hasAttr(p.attributes, "WEIGHTS_0") {
			return false
		}
		found = true
	}
	return found
}

func (c *checker) linkInstancing(in *instancing) {
	var count int64 = -1
	for _, at := range in.attributes {
		a := c.accessorAt(at.ptr, at.accessor)
		if a == nil {
			continue
		}
		c.useAccessor(a, at.ptr, useInstancing)
		if bv := c.accessorView(a); bv != nil {
			c.useView(bv, viewOther)
		}
		if !a.valid {
			continue
		}
		var allowed []format
		switch at.name {
		case "TRANSLATION", "SCALE":
			allowed = []format{{"VEC3", ctFloat, false}}
			if c.extUsed["KHR_mesh_quantization"] {
				allowed = append(allowed, format{"VEC3", ctByte, true}, format{"VEC3", ctShort, true}, format{"VEC3", ctUnsignedByte, true}, format{"VEC3", ctUnsignedShort, true})
			}
		case "ROTATION":
			allowed = []format{{"VEC4", ctFloat, false}, {"VEC4", ctByte, true}, {"VEC4", ctShort, true}}
		}
		if allowed != nil && !formatAllowed(a, allowed) {
			c.add("MESH_PRIMITIVE_ATTRIBUTES_ACCESSOR_INVALID_FORMAT", at.ptr, accessorFormat(a), formatList(allowed))
		}
		if count >= 0 && a.count != count {
			c.add("MESH_PRIMITIVE_UNEQUAL_ACCESSOR_COUNT", at.ptr)
		}
		count = a.count
	}
}
