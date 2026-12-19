package gltfvalidate

import "strconv"

// ancestors returns a node and its ancestors, nearest first; a node in a loop has none past the loop.
func (c *checker) ancestors(i int) []int {
	var out []int
	seen := map[int]bool{}
	for i >= 0 && !seen[i] {
		seen[i] = true
		out = append(out, i)
		n := c.doc.nodes[i]
		if n == nil {
			break
		}
		i = n.parent
	}
	return out
}

func (c *checker) rootOf(i int) int {
	a := c.ancestors(i)
	return a[len(a)-1]
}

var ibmFormat = []format{{"MAT4", ctFloat, false}}

func (c *checker) linkSkin(s *skin) {
	s.root = -1
	if s.ibm >= 0 {
		ptr := s.ptr + "/inverseBindMatrices"
		if a := c.accessorAt(ptr, s.ibm); a != nil {
			c.useAccessor(a, ptr, useIBM)
			if bv := c.accessorView(a); bv != nil {
				c.useView(bv, viewOther)
				if bv.byteStride != 0 {
					c.add("SKIN_IBM_ACCESSOR_WITH_BYTESTRIDE", ptr)
				}
			}
			if a.valid {
				if !formatAllowed(a, ibmFormat) {
					c.add("SKIN_IBM_INVALID_FORMAT", ptr, accessorFormat(a), formatList(ibmFormat))
				} else {
					if a.count < int64(len(s.joints)) {
						c.add("INVALID_IBM_ACCESSOR_COUNT", ptr, len(s.joints), a.count)
					}
					c.ibmJoints[s.ibm] = max(c.ibmJoints[s.ibm], len(s.joints))
				}
			}
		}
	}
	var joints []int
	for i, j := range s.joints {
		if n := c.nodeAt(s.ptr+"/joints/"+strconv.Itoa(i), j); n != nil {
			n.used, n.joint = true, true
			joints = append(joints, j)
		}
	}
	if len(joints) == 0 {
		return
	}
	root := c.rootOf(joints[0])
	for _, j := range joints[1:] {
		if c.rootOf(j) != root {
			c.add("SKIN_NO_COMMON_ROOT", s.ptr+"/joints")
			return
		}
	}
	s.root = root
	// The closest common ancestor is the deepest node every joint's chain of ancestors holds.
	common := c.ancestors(joints[0])
	for _, j := range joints[1:] {
		chain := map[int]bool{}
		for _, a := range c.ancestors(j) {
			chain[a] = true
		}
		for len(common) > 0 && !chain[common[0]] {
			common = common[1:]
		}
	}
	if s.skeleton >= 0 {
		ptr := s.ptr + "/skeleton"
		if n := c.nodeAt(ptr, s.skeleton); n != nil {
			n.used = true
			ok := false
			for _, a := range common {
				ok = ok || a == s.skeleton
			}
			if !ok {
				c.add("SKIN_SKELETON_INVALID", ptr)
			}
		}
	}
}

// linkScenes resolves the scenes' root nodes and marks every node they reach as used.
func (c *checker) linkScenes() {
	d := c.doc
	for _, s := range d.scenes {
		if s == nil {
			continue
		}
		for j, ni := range s.nodes {
			ptr := s.ptr + "/nodes/" + strconv.Itoa(j)
			n := c.nodeAt(ptr, ni)
			if n == nil {
				continue
			}
			if n.parent >= 0 {
				c.add("SCENE_NON_ROOT_NODE", ptr, ni)
			}
			c.markTree(ni, map[int]bool{})
		}
	}
	c.resolve(d.scenePtr, d.scene, len(d.scenes))
}

func (c *checker) markTree(i int, seen map[int]bool) {
	if seen[i] || i < 0 || i >= len(c.doc.nodes) || c.doc.nodes[i] == nil {
		return
	}
	seen[i] = true
	n := c.doc.nodes[i]
	n.used = true
	for _, ch := range n.children {
		c.markTree(ch, seen)
	}
}

// hasTransform reports whether a node moves what it holds: a matrix other than the identity, or a translation, rotation or scale other than the default.
func hasTransform(n *node) bool {
	if n.matrix != nil && !isIdentity(n.matrix) {
		return true
	}
	if n.t != nil && (n.t[0] != 0 || n.t[1] != 0 || n.t[2] != 0) {
		return true
	}
	if n.r != nil && (n.r[0] != 0 || n.r[1] != 0 || n.r[2] != 0 || n.r[3] != 1) {
		return true
	}
	return n.s != nil && (n.s[0] != 1 || n.s[1] != 1 || n.s[2] != 1)
}

// linkNodeSkins checks the nodes that instance skinned meshes: the transforms that do not affect them and the scene their joints must share.
func (c *checker) linkNodeSkins() {
	d := c.doc
	for i, n := range d.nodes {
		if n == nil || n.skin < 0 || n.mesh < 0 {
			continue
		}
		if hasTransform(n) {
			c.add("NODE_SKINNED_MESH_LOCAL_TRANSFORMS", n.ptr)
		}
		if n.parent >= 0 {
			moved := false
			for _, a := range c.ancestors(n.parent) {
				if p := d.nodes[a]; p != nil && hasTransform(p) {
					moved = true
				}
			}
			if moved {
				c.add("NODE_SKINNED_MESH_PARENT_TRANSFORMS", n.ptr)
			} else {
				c.add("NODE_SKINNED_MESH_NON_ROOT", n.ptr)
			}
		}
		sk := d.skins[n.skin]
		if sk == nil || sk.root < 0 {
			continue
		}
		root := c.rootOf(i)
		for _, s := range d.scenes {
			if s == nil || !containsInt(s.nodes, root) {
				continue
			}
			if !containsInt(s.nodes, sk.root) {
				c.add("NODE_SKIN_NO_SCENE", n.ptr)
				break
			}
		}
	}
}

var inputFormat = []format{{"SCALAR", ctFloat, false}}

var outputFormats = map[string][]format{
	"translation": {{"VEC3", ctFloat, false}},
	"scale":       {{"VEC3", ctFloat, false}},
	"rotation":    append([]format{{"VEC4", ctFloat, false}}, formats("VEC4", allIntegers, true)...),
	"weights":     append([]format{{"SCALAR", ctFloat, false}}, formats("SCALAR", allIntegers, true)...),
}

// animationAccessor resolves a sampler's input or output accessor and records its use.
func (c *checker) animationAccessor(ptr string, i int, usage string) *accessor {
	a := c.accessorAt(ptr, i)
	if a == nil {
		return nil
	}
	c.useAccessor(a, ptr, usage)
	if bv := c.accessorView(a); bv != nil {
		c.useView(bv, viewOther)
		if bv.byteStride != 0 {
			c.add("ANIMATION_SAMPLER_ACCESSOR_WITH_BYTESTRIDE", ptr)
		}
	}
	if !a.valid {
		return nil
	}
	return a
}

func (c *checker) linkAnimation(an *animation) {
	d := c.doc
	inputs := make([]*accessor, len(an.samplers))
	outputs := make([]*accessor, len(an.samplers))
	for i, s := range an.samplers {
		if s == nil {
			continue
		}
		inPtr := s.ptr + "/input"
		in := c.animationAccessor(inPtr, s.input, useAnimInput)
		if in != nil {
			inputs[i] = in
			if !formatAllowed(in, inputFormat) {
				c.add("ANIMATION_SAMPLER_INPUT_ACCESSOR_INVALID_FORMAT", inPtr, accessorFormat(in), formatList(inputFormat))
				inputs[i] = nil
			} else {
				c.animInputs[s.input] = true
			}
			if !in.hasMin || !in.hasMax {
				c.add("ANIMATION_SAMPLER_INPUT_ACCESSOR_WITHOUT_BOUNDS", inPtr)
			}
			if s.interp == "CUBICSPLINE" && in.count < 2 {
				c.add("ANIMATION_SAMPLER_INPUT_ACCESSOR_TOO_FEW_ELEMENTS", inPtr, s.interp, 2, in.count)
			}
		}
		outputs[i] = c.animationAccessor(s.ptr+"/output", s.output, useAnimOutput)
	}

	type target struct {
		node          int
		path, pointer string
	}
	seen := map[target]int{}
	for ci, ch := range an.channels {
		if ch == nil {
			continue
		}
		si := -1
		if c.resolve(ch.ptr+"/sampler", ch.sampler, len(an.samplers)) && an.samplers[ch.sampler] != nil {
			si = ch.sampler
			an.samplers[si].used = true
		}
		var n *node
		if ch.node >= 0 {
			if n = c.nodeAt(ch.targetPtr+"/node", ch.node); n != nil {
				n.used = true
				c.animated[ch.node] = true
			}
		}
		if ch.path != "" && (n != nil || ch.pointer != "") {
			k := target{ch.node, ch.path, ch.pointer}
			if prev, dup := seen[k]; dup {
				c.add("ANIMATION_DUPLICATE_TARGETS", ch.ptr, prev)
			} else {
				seen[k] = ci
			}
		}
		perKey := int64(1)
		if n != nil {
			switch ch.path {
			case "weights":
				targets := 0
				if n.mesh >= 0 && d.meshes[n.mesh] != nil {
					targets = d.meshes[n.mesh].numTargets
				}
				if targets == 0 {
					c.add("ANIMATION_CHANNEL_TARGET_NODE_WEIGHTS_NO_MORPHS", ch.targetPtr+"/path")
					continue
				}
				perKey = int64(targets)
			case "translation", "rotation", "scale":
				if n.matrix != nil {
					c.add("ANIMATION_CHANNEL_TARGET_NODE_MATRIX", ch.targetPtr+"/path")
				}
				if n.skin >= 0 && n.mesh >= 0 {
					c.add("ANIMATION_CHANNEL_TARGET_NODE_SKIN", ch.targetPtr+"/path")
				}
			}
		}
		if si < 0 || outputs[si] == nil {
			continue
		}
		s, out := an.samplers[si], outputs[si]
		allowed := outputFormats[ch.path]
		if allowed == nil {
			continue
		}
		if !formatAllowed(out, allowed) {
			c.add("ANIMATION_SAMPLER_OUTPUT_ACCESSOR_INVALID_FORMAT", s.ptr+"/output", accessorFormat(out), ch.path, formatList(allowed))
			continue
		}
		if ch.path == "rotation" {
			c.quatOutputs[s.output] = s.interp
		}
		if in := inputs[si]; in != nil && n != nil && perKey > 0 {
			want := in.count * perKey
			if s.interp == "CUBICSPLINE" {
				want *= 3
			}
			if out.count != want {
				c.add("ANIMATION_SAMPLER_OUTPUT_ACCESSOR_INVALID_COUNT", s.ptr+"/output", want, out.count)
			}
		}
	}
}
