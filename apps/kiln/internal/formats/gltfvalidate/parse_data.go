package gltfvalidate

import "strconv"

// Component types and the accessor types, with their sizes.
const (
	ctByte          = 5120
	ctUnsignedByte  = 5121
	ctShort         = 5122
	ctUnsignedShort = 5123
	ctUnsignedInt   = 5125
	ctFloat         = 5126

	targetArrayBuffer        = 34962
	targetElementArrayBuffer = 34963
)

var componentTypeNames = map[int]string{
	ctByte: "BYTE", ctUnsignedByte: "UNSIGNED_BYTE", ctShort: "SHORT", ctUnsignedShort: "UNSIGNED_SHORT", ctUnsignedInt: "UNSIGNED_INT", ctFloat: "FLOAT",
}

var typeComponents = map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4, "MAT2": 4, "MAT3": 9, "MAT4": 16}

func componentSize(ct int) int {
	switch ct {
	case ctByte, ctUnsignedByte:
		return 1
	case ctShort, ctUnsignedShort:
		return 2
	case ctUnsignedInt, ctFloat:
		return 4
	}
	return 0
}

// elementSize is the byte size of one accessor element, with the column padding matrices of 1- and 2-byte components carry.
func elementSize(typ string, ct int) int {
	cs := componentSize(ct)
	switch typ {
	case "MAT2":
		if cs == 1 {
			return 8
		}
	case "MAT3":
		if cs == 1 {
			return 12
		}
		if cs == 2 {
			return 24
		}
	}
	return typeComponents[typ] * cs
}

// componentOffsets are the byte offsets of an element's components within it, column padding included.
func componentOffsets(typ string, ct int) []int {
	n := typeComponents[typ]
	cs := componentSize(ct)
	out := make([]int, n)
	rows := 0
	switch typ {
	case "MAT2":
		rows = 2
	case "MAT3":
		rows = 3
	case "MAT4":
		rows = 4
	}
	if rows == 0 {
		for i := range out {
			out[i] = i * cs
		}
		return out
	}
	col := rows * cs
	if col%4 != 0 {
		col += 4 - col%4
	}
	for i := range out {
		out[i] = (i/rows)*col + (i%rows)*cs
	}
	return out
}

func (c *checker) parseBuffer(o *obj) *buffer {
	if o == nil {
		return nil
	}
	b := &buffer{ptr: o.ptr, byteLength: -1}
	b.uri, b.hasURI = o.str("uri", false)
	if n, ok := o.intMin("byteLength", true, 1); ok {
		b.byteLength = n
	}
	o.finish("buffer", b)
	return b
}

func (c *checker) parseBufferView(o *obj) *bufferView {
	if o == nil {
		return nil
	}
	bv := &bufferView{ptr: o.ptr, buffer: o.index("buffer", true), byteLength: -1, valid: true, attrUsers: map[int]bool{}}
	if n, ok := o.intMin("byteOffset", false, 0); ok {
		bv.byteOffset = n
	} else if o.has("byteOffset") {
		bv.valid = false
	}
	if n, ok := o.intMin("byteLength", true, 1); ok {
		bv.byteLength = n
	} else {
		bv.valid = false
	}
	if s, ok := o.integer("byteStride", false); ok {
		switch {
		case s < 4 || s > 252:
			c.add("VALUE_NOT_IN_RANGE", o.p("byteStride"), strconv.FormatInt(s, 10))
		case s%4 != 0:
			c.add("VALUE_MULTIPLE_OF", o.p("byteStride"), strconv.FormatInt(s, 10), 4)
		default:
			bv.byteStride = int(s)
		}
		if bv.byteStride == 0 {
			bv.valid = false
		}
	}
	if t, ok := o.intEnum("target", false, targetArrayBuffer, targetElementArrayBuffer); ok {
		bv.target = int(t)
	}
	if bv.buffer < 0 {
		bv.valid = false
	}
	o.finish("bufferView", bv)
	if bv.byteStride > 0 && bv.byteLength > 0 && int64(bv.byteStride) > bv.byteLength {
		c.add("BUFFER_VIEW_TOO_BIG_BYTE_STRIDE", o.p("byteStride"), bv.byteStride, bv.byteLength)
	}
	if bv.byteStride > 0 && bv.target == targetElementArrayBuffer {
		c.add("BUFFER_VIEW_INVALID_BYTE_STRIDE", o.p("byteStride"))
	}
	return bv
}

var accessorTypes = []string{"SCALAR", "VEC2", "VEC3", "VEC4", "MAT2", "MAT3", "MAT4"}

func (c *checker) parseAccessor(o *obj) *accessor {
	if o == nil {
		return nil
	}
	a := &accessor{ptr: o.ptr, bufferView: o.index("bufferView", false), valid: true}
	if n, ok := o.intMin("byteOffset", false, 0); ok {
		a.byteOffset = n
		if !o.has("bufferView") {
			c.add("UNSATISFIED_DEPENDENCY", o.p("byteOffset"), "bufferView")
		}
	} else if o.has("byteOffset") {
		a.valid = false
	}
	if ct, ok := o.intEnum("componentType", true, ctByte, ctUnsignedByte, ctShort, ctUnsignedShort, ctUnsignedInt, ctFloat); ok {
		a.componentType = int(ct)
	} else {
		a.valid = false
	}
	a.normalized, _ = o.boolean("normalized")
	if n, ok := o.intMin("count", true, 1); ok {
		a.count = n
	} else {
		a.valid = false
	}
	if t, ok := o.enum("type", true, accessorTypes...); ok {
		a.typ = t
	} else {
		a.valid = false
	}
	var lengths []int
	if a.typ != "" {
		lengths = []int{typeComponents[a.typ]}
	}
	if o.has("min") {
		a.min = o.numbers("min", false, anyNumber, lengths...)
		a.hasMin = a.min != nil
	}
	if o.has("max") {
		a.max = o.numbers("max", false, anyNumber, lengths...)
		a.hasMax = a.max != nil
	}
	if so := o.child("sparse", false); so != nil {
		a.sparse = c.parseSparse(so)
	}
	o.finish("accessor", a)

	if !a.valid {
		return a
	}
	cs := componentSize(a.componentType)
	if a.normalized && (a.componentType == ctFloat || a.componentType == ctUnsignedInt) {
		c.add("ACCESSOR_NORMALIZED_INVALID", o.p("normalized"))
	}
	if a.byteOffset%int64(cs) != 0 {
		c.add("ACCESSOR_OFFSET_ALIGNMENT", o.p("byteOffset"), a.byteOffset, cs)
		a.valid = false
	}
	if a.typ[0] == 'M' && a.byteOffset%4 != 0 {
		c.add("ACCESSOR_MATRIX_ALIGNMENT", o.p("byteOffset"))
	}
	if a.sparse != nil && a.sparse.count > a.count {
		c.add("ACCESSOR_SPARSE_COUNT_OUT_OF_RANGE", a.sparse.ptr+"/count", a.sparse.count, a.count)
		a.sparse = nil
	}
	return a
}

func (c *checker) parseSparse(o *obj) *sparse {
	s := &sparse{ptr: o.ptr, idxView: -1, valView: -1}
	n, cok := o.intMin("count", true, 1)
	s.count = n
	ok := cok
	if io := o.child("indices", true); io != nil {
		s.idxView = io.index("bufferView", true)
		if off, k := io.intMin("byteOffset", false, 0); k {
			s.idxOffset = off
		}
		if ct, k := io.intEnum("componentType", true, ctUnsignedByte, ctUnsignedShort, ctUnsignedInt); k {
			s.idxComponent = int(ct)
		} else {
			ok = false
		}
		io.finish("accessor.sparse.indices", s)
	} else {
		ok = false
	}
	if vo := o.child("values", true); vo != nil {
		s.valView = vo.index("bufferView", true)
		if off, k := vo.intMin("byteOffset", false, 0); k {
			s.valOffset = off
		}
		vo.finish("accessor.sparse.values", s)
	} else {
		ok = false
	}
	o.finish("accessor.sparse", s)
	if !ok || s.idxView < 0 || s.valView < 0 {
		return nil
	}
	return s
}

func (c *checker) parseImage(o *obj) *image {
	if o == nil {
		return nil
	}
	im := &image{ptr: o.ptr}
	im.uri, im.hasURI = o.str("uri", false)
	im.bufferView = o.index("bufferView", false)
	if mt, ok := o.str("mimeType", false); ok {
		im.mimeType = mt
		known := map[string]bool{"image/jpeg": true, "image/png": true}
		if !known[mt] && !extensionMimeTypes[mt] {
			c.add("VALUE_NOT_IN_LIST", o.p("mimeType"), strconv.Quote(mt), "'image/jpeg', 'image/png'")
		}
	}
	switch {
	case o.has("uri") == o.has("bufferView"):
		c.add("ONE_OF_MISMATCH", o.ptr, "'bufferView', 'uri'")
	case o.has("bufferView") && !o.has("mimeType"):
		c.add("UNSATISFIED_DEPENDENCY", o.p("bufferView"), "mimeType")
	}
	o.finish("image", im)
	return im
}

func (c *checker) parseTexture(o *obj) *texture {
	if o == nil {
		return nil
	}
	t := &texture{ptr: o.ptr, sampler: o.index("sampler", false)}
	if src := o.index("source", false); src >= 0 {
		t.sources = append(t.sources, textureSource{ptr: o.p("source"), image: src, allowed: []string{"image/jpeg", "image/png"}})
	}
	o.finish("texture", t)
	return t
}
