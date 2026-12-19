package gltfvalidate

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

// attributeName is a semantic the core specification defines, an application-specific one starting with an underscore, or an extension's in the <extension>:<attribute> form.
var attributeName = regexp.MustCompile(`^(?:POSITION|NORMAL|TANGENT|(?:TEXCOORD|COLOR|JOINTS|WEIGHTS)_(?:0|[1-9][0-9]{0,8})|_.*|[A-Z0-9]+_[A-Za-z0-9_]+:.+)$`)

// parseAttributes reads an attributes or morph target object: semantic names mapped to accessor indices.
func (c *checker) parseAttributes(o *obj) []attribute {
	if o == nil {
		return nil
	}
	if len(o.v.keys) == 0 {
		c.add("EMPTY_ENTITY", o.ptr)
	}
	var out []attribute
	for _, name := range o.v.keys {
		ptr := o.p(name)
		idx := c.indexValue(o.take(name, false), ptr)
		if !attributeName.MatchString(name) {
			c.add("MESH_PRIMITIVE_INVALID_ATTRIBUTE", ptr)
			continue
		}
		if ext, _, ok := strings.Cut(name, ":"); ok && !c.extUsed[ext] {
			c.add("MESH_PRIMITIVE_INVALID_ATTRIBUTE", ptr)
			continue
		}
		out = append(out, attribute{name: name, accessor: idx, ptr: ptr})
	}
	return out
}

// checkSemanticContinuity reports an indexed semantic, such as TEXCOORD_n, whose indices do not run 0, 1, ... without a gap.
func (c *checker) checkSemanticContinuity(ptr string, attrs []attribute) {
	for _, sem := range []string{"TEXCOORD", "COLOR", "JOINTS", "WEIGHTS"} {
		maxIdx, n := -1, 0
		for _, a := range attrs {
			if rest, ok := strings.CutPrefix(a.name, sem+"_"); ok {
				i, _ := strconv.Atoi(rest)
				n++
				maxIdx = max(maxIdx, i)
			}
		}
		if n > 0 && maxIdx+1 != n {
			c.add("MESH_PRIMITIVE_INDEXED_SEMANTIC_CONTINUITY", ptr, sem, maxIdx+1, n)
		}
	}
}

func countSemantic(attrs []attribute, sem string) int {
	n := 0
	for _, a := range attrs {
		if strings.HasPrefix(a.name, sem+"_") {
			n++
		}
	}
	return n
}

func (c *checker) parseMesh(o *obj) *mesh {
	if o == nil {
		return nil
	}
	m := &mesh{ptr: o.ptr, numTargets: -1}
	for _, po := range o.objects("primitives", true, 1) {
		m.primitives = append(m.primitives, c.parsePrimitive(po))
	}
	if o.has("weights") {
		m.weights = o.numbers("weights", false, anyNumber)
		m.hasWeights = true
	}
	o.finish("mesh", m)
	for _, p := range m.primitives {
		if p == nil || p.targets == nil {
			continue
		}
		if m.numTargets < 0 {
			m.numTargets = len(p.targets)
		} else if len(p.targets) != m.numTargets {
			c.add("MESH_PRIMITIVES_UNEQUAL_TARGETS_COUNT", p.targetsPtr)
		}
	}
	if m.numTargets < 0 {
		m.numTargets = 0
	}
	if m.hasWeights && m.weights != nil && len(m.weights) != m.numTargets {
		c.add("MESH_INVALID_WEIGHTS_COUNT", o.p("weights"), len(m.weights), m.numTargets)
	}
	return m
}

func (c *checker) parsePrimitive(o *obj) *primitive {
	if o == nil {
		return nil
	}
	p := &primitive{ptr: o.ptr, mode: 4}
	p.attributes = c.parseAttributes(o.child("attributes", true))
	p.indices = o.index("indices", false)
	p.material = o.index("material", false)
	if mode, ok := o.intEnum("mode", false, 0, 1, 2, 3, 4, 5, 6); ok {
		p.mode = int(mode)
	} else if o.has("mode") {
		p.mode = -1
	}
	if o.has("targets") {
		p.targetsPtr = o.p("targets")
		p.targets = [][]attribute{}
		for _, to := range o.objects("targets", false, 1) {
			if to == nil {
				p.targets = append(p.targets, nil)
				continue
			}
			var attrs []attribute
			for _, name := range to.v.keys {
				ptr := to.p(name)
				idx := c.indexValue(to.take(name, false), ptr)
				attrs = append(attrs, attribute{name: name, accessor: idx, ptr: ptr})
			}
			p.targets = append(p.targets, attrs)
		}
	}
	o.finish("primitive", p)
	c.checkSemanticContinuity(o.p("attributes"), p.attributes)
	if nj, nw := countSemantic(p.attributes, "JOINTS"), countSemantic(p.attributes, "WEIGHTS"); nj != nw {
		c.add("MESH_PRIMITIVE_JOINTS_WEIGHTS_MISMATCH", o.p("attributes"), nj, nw)
	}
	if !hasAttr(p.attributes, "POSITION") {
		c.add("MESH_PRIMITIVE_NO_POSITION", o.p("attributes"))
	}
	if hasAttr(p.attributes, "TANGENT") && !hasAttr(p.attributes, "NORMAL") {
		c.add("MESH_PRIMITIVE_TANGENT_WITHOUT_NORMAL", o.p("attributes"))
	}
	for _, t := range p.targets {
		for _, a := range t {
			if !hasAttr(p.attributes, a.name) {
				c.add("MESH_PRIMITIVE_MORPH_TARGET_NO_BASE_ACCESSOR", a.ptr)
			}
		}
	}
	return p
}

func hasAttr(attrs []attribute, name string) bool {
	for _, a := range attrs {
		if a.name == name {
			return true
		}
	}
	return false
}

var unitRange = rng{lo: -1, hi: 1}

func (c *checker) parseNode(o *obj) *node {
	if o == nil {
		return nil
	}
	n := &node{ptr: o.ptr, light: -1, parent: -1}
	n.camera = o.index("camera", false)
	n.children, _ = o.indices("children", false, true)
	n.skin = o.index("skin", false)
	n.mesh = o.index("mesh", false)
	if o.has("matrix") {
		n.matrix = o.numbers("matrix", false, anyNumber, 16)
	}
	if o.has("rotation") {
		n.r = o.numbers("rotation", false, unitRange, 4)
	}
	if o.has("scale") {
		n.s = o.numbers("scale", false, anyNumber, 3)
	}
	if o.has("translation") {
		n.t = o.numbers("translation", false, anyNumber, 3)
	}
	n.hasTRS = o.has("rotation") || o.has("scale") || o.has("translation")
	n.hasData = o.has("extras") || o.has("extensions")
	if o.has("weights") {
		n.weights = o.numbers("weights", false, anyNumber)
	}
	o.finish("node", n)

	if o.has("matrix") && n.hasTRS {
		c.add("NODE_MATRIX_TRS", o.p("matrix"))
	} else if n.matrix != nil {
		if isIdentity(n.matrix) {
			c.add("NODE_MATRIX_DEFAULT", o.p("matrix"))
		} else if !decomposable(n.matrix) {
			c.add("NODE_MATRIX_NON_TRS", o.p("matrix"))
		}
	}
	if n.r != nil && math.Abs(math.Sqrt(n.r[0]*n.r[0]+n.r[1]*n.r[1]+n.r[2]*n.r[2]+n.r[3]*n.r[3])-1) > unitTolerance {
		c.add("ROTATION_NON_UNIT", o.p("rotation"))
	}
	if o.has("skin") && !o.has("mesh") {
		c.add("UNSATISFIED_DEPENDENCY", o.p("skin"), "mesh")
	}
	if o.has("weights") && !o.has("mesh") {
		c.add("UNSATISFIED_DEPENDENCY", o.p("weights"), "mesh")
	}
	return n
}

// unitTolerance is how far the length of a vector that must be unit, a normal, a tangent or a rotation, may be from 1: about the error of storing a unit vector in signed bytes.
const unitTolerance = 0.00769

func isIdentity(m []float64) bool {
	for i, v := range m {
		want := 0.0
		if i%5 == 0 {
			want = 1
		}
		if v != want {
			return false
		}
	}
	return true
}

// decomposable reports whether a column-major 4x4 matrix is a translation, a rotation and a scale: an affine last row, and upper 3x3 columns at right angles.
func decomposable(m []float64) bool {
	if m[3] != 0 || m[7] != 0 || m[11] != 0 || m[15] != 1 {
		return false
	}
	cols := [3][3]float64{{m[0], m[1], m[2]}, {m[4], m[5], m[6]}, {m[8], m[9], m[10]}}
	var lens [3]float64
	for i, col := range cols {
		lens[i] = math.Sqrt(col[0]*col[0] + col[1]*col[1] + col[2]*col[2])
	}
	for i := range 3 {
		for j := i + 1; j < 3; j++ {
			d := cols[i][0]*cols[j][0] + cols[i][1]*cols[j][1] + cols[i][2]*cols[j][2]
			if math.Abs(d) > 1e-4*lens[i]*lens[j] {
				return false
			}
		}
	}
	return true
}

func (c *checker) parseSkin(o *obj) *skin {
	if o == nil {
		return nil
	}
	s := &skin{ptr: o.ptr}
	s.ibm = o.index("inverseBindMatrices", false)
	s.skeleton = o.index("skeleton", false)
	s.joints, _ = o.indices("joints", true, true)
	o.finish("skin", s)
	return s
}

func (c *checker) parseAnimation(o *obj) *animation {
	if o == nil {
		return nil
	}
	a := &animation{ptr: o.ptr}
	paths := []string{"translation", "rotation", "scale", "weights"}
	pointerExt := c.extUsed["KHR_animation_pointer"]
	if pointerExt {
		paths = append(paths, "pointer")
	}
	for _, co := range o.objects("channels", true, 1) {
		if co == nil {
			a.channels = append(a.channels, nil)
			continue
		}
		ch := &channel{ptr: co.ptr, sampler: co.index("sampler", true), node: -1}
		if to := co.child("target", true); to != nil {
			ch.targetPtr = to.ptr
			ch.node = to.index("node", false)
			ch.path, _ = to.enum("path", true, paths...)
			to.finish("animation.channel.target", ch)
			if ch.pointer != "" {
				if ch.path != "pointer" {
					c.add("KHR_ANIMATION_POINTER_ANIMATION_CHANNEL_TARGET_PATH", to.p("path"), ch.path)
				}
				if to.has("node") {
					c.add("KHR_ANIMATION_POINTER_ANIMATION_CHANNEL_TARGET_NODE", to.p("node"))
				}
			}
		}
		co.finish("animation.channel", ch)
		a.channels = append(a.channels, ch)
	}
	for _, so := range o.objects("samplers", true, 1) {
		if so == nil {
			a.samplers = append(a.samplers, nil)
			continue
		}
		s := &animSampler{ptr: so.ptr, interp: "LINEAR"}
		s.input = so.index("input", true)
		if interp, ok := so.enum("interpolation", false, "LINEAR", "STEP", "CUBICSPLINE"); ok {
			s.interp = interp
		} else if so.has("interpolation") {
			s.interp = ""
		}
		s.output = so.index("output", true)
		so.finish("animation.sampler", s)
		a.samplers = append(a.samplers, s)
	}
	o.finish("animation", a)
	return a
}

func (c *checker) parseCamera(o *obj) *camera {
	if o == nil {
		return nil
	}
	cam := &camera{ptr: o.ptr}
	cam.typ, _ = o.enum("type", true, "perspective", "orthographic")
	if o.has("perspective") && o.has("orthographic") {
		c.add("ONE_OF_MISMATCH", o.ptr, "'orthographic', 'perspective'")
	}
	if cam.typ != "" && !o.has(cam.typ) {
		c.add("UNDEFINED_PROPERTY", o.ptr, cam.typ)
	}
	if po := o.child("perspective", false); po != nil {
		po.numIn("aspectRatio", false, positive)
		yfov, yok := po.numIn("yfov", true, positive)
		znear, nok := po.numIn("znear", true, positive)
		zfar, fok := po.numIn("zfar", false, positive)
		po.finish("camera.perspective", cam)
		if yok && yfov >= math.Pi {
			c.add("CAMERA_YFOV_GEQUAL_PI", po.p("yfov"))
		}
		if nok && fok && zfar <= znear {
			c.add("CAMERA_ZFAR_LEQUAL_ZNEAR", po.p("zfar"))
		}
	}
	if oo := o.child("orthographic", false); oo != nil {
		xmag, xok := oo.number("xmag", true)
		ymag, yok := oo.number("ymag", true)
		zfar, fok := oo.numIn("zfar", true, positive)
		znear, nok := oo.numIn("znear", true, nonNeg)
		oo.finish("camera.orthographic", cam)
		if xok && yok {
			if xmag == 0 || ymag == 0 {
				c.add("CAMERA_XMAG_YMAG_ZERO", oo.ptr)
			} else if xmag < 0 || ymag < 0 {
				c.add("CAMERA_XMAG_YMAG_NEGATIVE", oo.ptr)
			}
		}
		if fok && nok && zfar <= znear {
			c.add("CAMERA_ZFAR_LEQUAL_ZNEAR", oo.p("zfar"))
		}
	}
	o.finish("camera", cam)
	return cam
}
