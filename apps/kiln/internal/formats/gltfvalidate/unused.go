package gltfvalidate

// checkUnused reports the objects nothing references, and the nodes that hold nothing.
func (c *checker) checkUnused() {
	d := c.doc
	report := func(ptr string, used bool) {
		if !used {
			c.add("UNUSED_OBJECT", ptr)
		}
	}
	for _, a := range d.accessors {
		if a != nil {
			report(a.ptr, a.used)
		}
	}
	for _, b := range d.buffers {
		if b != nil {
			report(b.ptr, b.used)
		}
	}
	for _, bv := range d.bufferViews {
		if bv != nil {
			report(bv.ptr, bv.used)
		}
	}
	for _, cam := range d.cameras {
		if cam != nil {
			report(cam.ptr, cam.used)
		}
	}
	for _, im := range d.images {
		if im != nil {
			report(im.ptr, im.used)
		}
	}
	for _, m := range d.materials {
		if m != nil {
			report(m.ptr, m.used)
		}
	}
	for _, m := range d.meshes {
		if m != nil {
			report(m.ptr, m.used)
		}
	}
	for i, n := range d.nodes {
		if n == nil {
			continue
		}
		report(n.ptr, n.used || n.parent >= 0)
		if n.used && len(n.children) == 0 && n.mesh < 0 && n.camera < 0 && n.light < 0 && n.inst == nil && !n.joint && !n.hasData && !c.animated[i] {
			c.add("NODE_EMPTY", n.ptr)
		}
	}
	for _, s := range d.samplers {
		if s != nil {
			report(s.ptr, s.used)
		}
	}
	for _, s := range d.skins {
		if s != nil {
			report(s.ptr, s.used)
		}
	}
	for _, t := range d.textures {
		if t != nil {
			report(t.ptr, t.used)
		}
	}
	for _, l := range d.lights {
		if l != nil {
			report(l.ptr, l.used)
		}
	}
	for _, an := range d.animations {
		if an == nil {
			continue
		}
		for _, s := range an.samplers {
			if s != nil {
				report(s.ptr, s.used)
			}
		}
	}
}
