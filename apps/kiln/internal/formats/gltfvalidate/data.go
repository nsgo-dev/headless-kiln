package gltfvalidate

import (
	"encoding/binary"
	"math"
	"strconv"
)

// maxComponents bounds the components one accessor is decoded into, so a hostile count cannot exhaust memory; larger accessors skip the data checks.
const maxComponents = 1 << 27

// maxImplicitComponents bounds an accessor without a buffer view, whose zeros take no bytes in the file: a few bytes of JSON must not cost gigabytes of memory.
const maxImplicitComponents = 1 << 22

func readComponent(b []byte, ct int) float64 {
	switch ct {
	case ctByte:
		return float64(int8(b[0]))
	case ctUnsignedByte:
		return float64(b[0])
	case ctShort:
		return float64(int16(binary.LittleEndian.Uint16(b)))
	case ctUnsignedShort:
		return float64(binary.LittleEndian.Uint16(b))
	case ctUnsignedInt:
		return float64(binary.LittleEndian.Uint32(b))
	}
	return float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
}

// dequantize returns a stored component as the value a client reads: normalized integers become [0, 1] or [-1, 1], other values are unchanged.
func dequantize(v float64, ct int, normalized bool) float64 {
	if !normalized {
		return v
	}
	switch ct {
	case ctByte:
		return math.Max(v/127, -1)
	case ctUnsignedByte:
		return v / 255
	case ctShort:
		return math.Max(v/32767, -1)
	case ctUnsignedShort:
		return v / 65535
	}
	return v
}

// viewBytes returns the bytes of a buffer view, or nil when its buffer's data is unavailable.
func (c *checker) viewBytes(i int) []byte {
	if i < 0 || i >= len(c.doc.bufferViews) {
		return nil
	}
	bv := c.doc.bufferViews[i]
	if bv == nil || !bv.valid || bv.meshopt || bv.buffer < 0 || bv.buffer >= len(c.doc.buffers) {
		return nil
	}
	b := c.doc.buffers[bv.buffer]
	if b == nil || !b.loaded || bv.byteOffset+bv.byteLength > int64(len(b.data)) {
		return nil
	}
	return b.data[bv.byteOffset : bv.byteOffset+bv.byteLength]
}

// data returns an accessor's components as stored, count times the type's component count, with sparse substitution applied; nil when they cannot be read. It reports bad sparse indices as it applies them.
func (c *checker) data(i int) []float64 {
	if v, ok := c.decoded[i]; ok {
		return v
	}
	c.decoded[i] = nil
	a := c.doc.accessors[i]
	if a == nil || !a.valid || c.noData[i] {
		return nil
	}
	n := int64(typeComponents[a.typ])
	if a.count*n > maxComponents || a.bufferView < 0 && a.count*n > maxImplicitComponents {
		return nil
	}
	out := make([]float64, a.count*n)
	offs := componentOffsets(a.typ, a.componentType)
	elem := int64(elementSize(a.typ, a.componentType))
	if a.bufferView >= 0 {
		buf := c.viewBytes(a.bufferView)
		if buf == nil {
			return nil
		}
		stride := elem
		if s := c.doc.bufferViews[a.bufferView].byteStride; s != 0 {
			stride = int64(s)
		}
		for e := int64(0); e < a.count; e++ {
			base := a.byteOffset + e*stride
			for k, o := range offs {
				out[e*n+int64(k)] = readComponent(buf[base+int64(o):], a.componentType)
			}
		}
	}
	if s := a.sparse; s != nil {
		ib, vb := c.viewBytes(s.idxView), c.viewBytes(s.valView)
		if ib == nil || vb == nil {
			return nil
		}
		ics := int64(componentSize(s.idxComponent))
		prev := int64(-1)
		ptr := s.ptr + "/indices"
		for j := int64(0); j < s.count; j++ {
			idx := int64(readComponent(ib[s.idxOffset+j*ics:], s.idxComponent))
			if idx <= prev {
				c.once(ptr, "ACCESSOR_SPARSE_INDICES_NON_INCREASING", ptr, j, idx, prev)
			}
			if idx >= a.count {
				c.once(ptr, "ACCESSOR_SPARSE_INDEX_OOB", ptr, j, idx, a.count)
				continue
			}
			prev = idx
			for k, o := range offs {
				out[idx*n+int64(k)] = readComponent(vb[s.valOffset+j*elem+int64(o):], a.componentType)
			}
		}
	}
	c.decoded[i] = out
	return out
}

// checkData checks what the accessors hold: every accessor's floats and bounds, then what each use of an accessor requires of its values.
func (c *checker) checkData() {
	d := c.doc
	for i, a := range d.accessors {
		if a == nil {
			continue
		}
		if v := c.data(i); v != nil {
			c.checkBounds(i, a, v)
		}
	}
	for mi, m := range d.meshes {
		if m == nil {
			continue
		}
		for _, p := range m.primitives {
			if p != nil {
				c.checkPrimitiveData(mi, p)
			}
		}
	}
	for i := range d.accessors {
		if c.animInputs[i] {
			c.checkAnimationInput(i)
		}
		if interp, ok := c.quatOutputs[i]; ok {
			c.checkQuaternions(i, interp)
		}
		if joints, ok := c.ibmJoints[i]; ok {
			c.checkIBM(i, joints)
		}
	}
}

func accKey(i int) string { return "accessor " + strconv.Itoa(i) }

func (c *checker) checkBounds(i int, a *accessor, v []float64) {
	n := typeComponents[a.typ]
	isFloat := a.componentType == ctFloat
	if isFloat {
		for k, f := range v {
			if math.IsNaN(f) || math.IsInf(f, 0) {
				c.once(accKey(i), "ACCESSOR_INVALID_FLOAT", a.ptr, k/n, strconv.FormatFloat(f, 'g', -1, 64))
				break
			}
		}
	}
	show := func(f float64) string {
		if isFloat {
			return fmtF32(f)
		}
		return fmtNum(f)
	}
	for comp := 0; comp < n; comp++ {
		lo, hi := math.Inf(1), math.Inf(-1)
		for e := comp; e < len(v); e += n {
			if f := v[e]; !math.IsNaN(f) {
				lo, hi = math.Min(lo, f), math.Max(hi, f)
			}
		}
		if a.hasMin {
			declared := a.min[comp]
			if isFloat {
				declared = float64(float32(declared))
			}
			below := 0
			for e := comp; e < len(v); e += n {
				if v[e] < declared {
					below++
				}
			}
			ptr := a.ptr + "/min/" + strconv.Itoa(comp)
			if below > 0 {
				c.add("ACCESSOR_ELEMENT_OUT_OF_MIN_BOUND", ptr, below, show(declared))
			} else if lo != declared && !math.IsInf(lo, 0) {
				c.add("ACCESSOR_MIN_MISMATCH", ptr, show(declared), show(lo))
			}
		}
		if a.hasMax {
			declared := a.max[comp]
			if isFloat {
				declared = float64(float32(declared))
			}
			above := 0
			for e := comp; e < len(v); e += n {
				if v[e] > declared {
					above++
				}
			}
			ptr := a.ptr + "/max/" + strconv.Itoa(comp)
			if above > 0 {
				c.add("ACCESSOR_ELEMENT_OUT_OF_MAX_BOUND", ptr, above, show(declared))
			} else if hi != declared && !math.IsInf(hi, 0) {
				c.add("ACCESSOR_MAX_MISMATCH", ptr, show(declared), show(hi))
			}
		}
	}
}

// values returns an accessor's components as a client reads them, normalized integers dequantized.
func (c *checker) values(i int) []float64 {
	v := c.data(i)
	if v == nil {
		return nil
	}
	a := c.doc.accessors[i]
	if !a.normalized {
		return v
	}
	out := make([]float64, len(v))
	for k, f := range v {
		out[k] = dequantize(f, a.componentType, true)
	}
	return out
}

func (c *checker) checkPrimitiveData(meshIndex int, p *primitive) {
	d := c.doc
	vertexCount := int64(-1)
	for _, at := range p.attributes {
		if at.accessor < 0 || at.accessor >= len(d.accessors) || d.accessors[at.accessor] == nil {
			continue
		}
		a := d.accessors[at.accessor]
		if vertexCount < 0 && a.valid {
			vertexCount = a.count
		}
		switch at.name {
		case "NORMAL":
			c.checkUnitVectors(at.accessor, 3)
		case "TANGENT":
			c.checkUnitVectors(at.accessor, 4)
		case "COLOR_0":
			if a.componentType == ctFloat {
				for k, f := range c.data(at.accessor) {
					if f < 0 || f > 1 {
						c.once(accKey(at.accessor), "ACCESSOR_NON_CLAMPED", a.ptr, k, fmtF32(f))
						break
					}
				}
			}
		}
	}
	c.checkSkinData(meshIndex, p)
	if p.indices < 0 || p.indices >= len(d.accessors) || d.accessors[p.indices] == nil || vertexCount < 0 {
		return
	}
	idx := c.data(p.indices)
	ia := d.accessors[p.indices]
	if idx == nil || ia.typ != "SCALAR" {
		return
	}
	restart := map[int]float64{ctUnsignedByte: 255, ctUnsignedShort: 65535, ctUnsignedInt: 4294967295}[ia.componentType]
	for k, f := range idx {
		switch {
		case restart != 0 && f == restart:
			c.once(accKey(p.indices), "ACCESSOR_INDEX_PRIMITIVE_RESTART", ia.ptr, int64(f), k)
		case f >= float64(vertexCount):
			c.once(accKey(p.indices), "ACCESSOR_INDEX_OOB", ia.ptr, k, int64(f), vertexCount-1)
		}
	}
	if p.mode == 4 && len(idx)%3 == 0 {
		degenerate := 0
		for t := 0; t+2 < len(idx); t += 3 {
			if idx[t] == idx[t+1] || idx[t+1] == idx[t+2] || idx[t] == idx[t+2] {
				degenerate++
			}
		}
		if degenerate > 0 {
			c.once(p.ptr, "ACCESSOR_INDEX_TRIANGLE_DEGENERATE", ia.ptr, degenerate, len(idx)/3)
		}
	}
}

// checkUnitVectors checks that the first three components of each element are a unit vector, and with four components that the fourth is a sign, +1 or -1.
func (c *checker) checkUnitVectors(i, n int) {
	a := c.doc.accessors[i]
	v := c.values(i)
	if v == nil || typeComponents[a.typ] != n {
		return
	}
	for e := 0; e+n <= len(v); e += n {
		x, y, z := v[e], v[e+1], v[e+2]
		if l := math.Sqrt(x*x + y*y + z*z); math.Abs(l-1) > unitTolerance {
			c.once(accKey(i), "ACCESSOR_VECTOR3_NON_UNIT", a.ptr, e, e+2, fmtNum(round6(l)))
		}
		if n == 4 && math.Abs(v[e+3]) != 1 {
			c.once(accKey(i), "ACCESSOR_INVALID_SIGN", a.ptr, e, e+3, fmtNum(v[e+3]))
		}
	}
}

func round6(f float64) float64 { return math.Round(f*1e6) / 1e6 }

// checkSkinData checks each vertex's joint influences across all JOINTS_n and WEIGHTS_n sets: non-negative weights summing to one, unique joints with weight, unused joints zero, and joint indices every skin the mesh is bound to has.
func (c *checker) checkSkinData(meshIndex int, p *primitive) {
	d := c.doc
	sets := countSemantic(p.attributes, "WEIGHTS")
	if sets == 0 || sets != countSemantic(p.attributes, "JOINTS") {
		return
	}
	weights := make([][]float64, sets)
	joints := make([][]float64, sets)
	wAcc := make([]int, sets)
	jAcc := make([]int, sets)
	quantized := true
	count := int64(-1)
	for s := 0; s < sets; s++ {
		w, j := p.attr("WEIGHTS_"+strconv.Itoa(s)), p.attr("JOINTS_"+strconv.Itoa(s))
		if w < 0 || j < 0 || w >= len(d.accessors) || j >= len(d.accessors) || d.accessors[w] == nil || d.accessors[j] == nil {
			return
		}
		wa, ja := d.accessors[w], d.accessors[j]
		if wa.typ != "VEC4" || ja.typ != "VEC4" || wa.count != ja.count || (count >= 0 && wa.count != count) {
			return
		}
		count = wa.count
		weights[s], joints[s] = c.data(w), c.data(j)
		if weights[s] == nil || joints[s] == nil {
			return
		}
		wAcc[s], jAcc[s] = w, j
		quantized = quantized && wa.normalized && (wa.componentType == ctUnsignedByte || wa.componentType == ctUnsignedShort)
	}
	var skinJoints []int
	for _, si := range c.meshSkins[meshIndex] {
		if si >= 0 && si < len(d.skins) && d.skins[si] != nil {
			skinJoints = append(skinJoints, si)
		}
	}
	for e := int64(0); e < count; e++ {
		sum := 0.0
		var sum16 int64
		nonZero := 0
		used := map[float64]bool{}
		prevW := math.Inf(1)
		for s := 0; s < sets; s++ {
			wa, ja := d.accessors[wAcc[s]], d.accessors[jAcc[s]]
			for k := int64(0); k < 4; k++ {
				raw := weights[s][e*4+k]
				w := dequantize(raw, wa.componentType, wa.normalized)
				j := joints[s][e*4+k]
				comp := int(k)
				if w < 0 {
					c.once(accKey(wAcc[s]), "ACCESSOR_WEIGHTS_NEGATIVE", wa.ptr, e*4+k, comp, fmtNum(w))
				}
				if w > prevW {
					c.once(accKey(wAcc[s]), "ACCESSOR_WEIGHTS_UNSORTED", wa.ptr, e)
				}
				prevW = w
				sum += w
				if wa.componentType == ctUnsignedByte {
					sum16 += int64(raw) * 257
				} else {
					sum16 += int64(raw)
				}
				if w != 0 {
					nonZero++
					if used[j] {
						c.once(accKey(jAcc[s]), "ACCESSOR_JOINTS_INDEX_DUPLICATE", ja.ptr, e*4+k, comp, int64(j))
					}
					used[j] = true
				} else if j != 0 {
					c.once(accKey(jAcc[s]), "ACCESSOR_JOINTS_USED_ZERO_WEIGHT", ja.ptr, e*4+k, comp, int64(j))
				}
				for _, si := range skinJoints {
					if n := len(d.skins[si].joints); j >= float64(n) {
						c.once(accKey(jAcc[s])+" skin "+strconv.Itoa(si), "ACCESSOR_JOINTS_INDEX_OOB", ja.ptr, e*4+k, comp, int64(j), n-1, si)
					}
				}
			}
		}
		bad := false
		if quantized {
			bad = sum16 != 65535
		} else {
			bad = math.Abs(sum-1) > 2e-7*float64(max(nonZero, 1))
		}
		if bad {
			c.once(accKey(wAcc[0]), "ACCESSOR_WEIGHTS_NON_NORMALIZED", d.accessors[wAcc[0]].ptr, e*4, e*4+3, fmtNum(sum))
		}
	}
}

func (c *checker) checkAnimationInput(i int) {
	a := c.doc.accessors[i]
	v := c.data(i)
	if v == nil {
		return
	}
	for k, f := range v {
		if f < 0 {
			c.once(accKey(i), "ACCESSOR_ANIMATION_INPUT_NEGATIVE", a.ptr, k, fmtF32(f))
		}
		if k > 0 && f <= v[k-1] {
			c.once(accKey(i), "ACCESSOR_ANIMATION_INPUT_NON_INCREASING", a.ptr, k, fmtF32(f), fmtF32(v[k-1]))
		}
	}
}

// checkQuaternions checks that rotation keyframes are unit quaternions; a cubic spline's tangents, the first and third of each key's three elements, are not.
func (c *checker) checkQuaternions(i int, interp string) {
	a := c.doc.accessors[i]
	v := c.values(i)
	if v == nil || a.typ != "VEC4" {
		return
	}
	for e := 0; e*4+3 < len(v); e++ {
		if interp == "CUBICSPLINE" && e%3 != 1 {
			continue
		}
		q := v[e*4 : e*4+4]
		if l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3]); math.Abs(l-1) > unitTolerance {
			c.once(accKey(i), "ACCESSOR_ANIMATION_SAMPLER_OUTPUT_NON_NORMALIZED_QUATERNION", a.ptr, e*4, e*4+3, fmtNum(round6(l)))
		}
	}
}

// checkIBM checks that the inverse bind matrices of a skin's joints have the affine last row (0, 0, 0, 1).
func (c *checker) checkIBM(i, joints int) {
	a := c.doc.accessors[i]
	v := c.data(i)
	if v == nil {
		return
	}
	for e := 0; e < joints && e*16+15 < len(v); e++ {
		m := v[e*16 : e*16+16]
		for _, k := range []int{3, 7, 11, 15} {
			want := 0.0
			if k == 15 {
				want = 1
			}
			if m[k] != want {
				c.once(accKey(i), "ACCESSOR_INVALID_IBM", a.ptr, e, k, fmtF32(m[k]))
			}
		}
	}
}
