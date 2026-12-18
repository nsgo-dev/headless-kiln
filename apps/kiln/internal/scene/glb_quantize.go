package scene

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// QuantizeReport summarizes QuantizeGLB. The counts are accessors rewritten as integers.
type QuantizeReport struct {
	Positions int `json:"positions"`
	Normals   int `json:"normals"`
	Tangents  int `json:"tangents"`
	TexCoords int `json:"texCoords"`
	Colors    int `json:"colors"`
	// MorphDeltas counts the morph target POSITION, NORMAL and TANGENT accessors rewritten as integers.
	MorphDeltas int `json:"morphDeltas"`
	// FloatPositions lists each mesh whose positions stay float, as "mesh: reason", naming the node whose transform cannot dequantize them; a mesh drawn by several objects is named after the first.
	FloatPositions []string `json:"floatPositions,omitempty"`
	// FloatTexCoords counts texture coordinate accessors left float because they reach outside [-1, 1].
	FloatTexCoords int `json:"floatTexCoords,omitempty"`
	BytesBefore    int `json:"bytesBefore"`
	BytesAfter     int `json:"bytesAfter"`
}

const extMeshQuantization = "KHR_mesh_quantization"

// glTF component types and the vertex buffer target.
const (
	qzByte          = 5120
	qzShort         = 5122
	qzUnsignedShort = 5123
	qzFloat         = 5126
	qzArrayBuffer   = 34962
)

// QuantizeGLB stores the vertex attributes of glb as KHR_mesh_quantization integers, as gltfpack does and as Blender's exporter has no option for: positions as normalized int16 over each mesh's bounding cube, with the dequantizing offset and uniform scale folded into the transform of the nodes drawing the mesh, normals and tangents as normalized int8, and texture coordinates and colours as normalized uint16 (int16 for coordinates in [-1, 1]). Morph target deltas, which KHR_mesh_quantization allows only as normalized integers decoding to [-1, 1] with no scale, are stored as normalized int16 positions and int8 normals and tangents when every component fits that range. The old float data is dropped from the binary chunk.
//
// Positions stay float where a node transform cannot carry the dequantization: skinned meshes, whose node transform glTF ignores, meshes with morph targets, whose deltas would need the same scale, and meshes drawn by a node that has children, is animated, is a joint, or holds a camera or extension. Texture coordinates and morph target deltas outside [-1, 1] stay float too. Joints and weights are left as they are. When nothing is rewritten glb is returned unchanged; KHR_mesh_quantization is added to extensionsUsed and extensionsRequired only when a written type needs it.
func QuantizeGLB(glb []byte) ([]byte, QuantizeReport, error) {
	rep := QuantizeReport{BytesBefore: len(glb), BytesAfter: len(glb)}
	q, err := qzOpen(glb)
	if err != nil {
		return nil, rep, err
	}
	if q == nil {
		return glb, rep, nil
	}
	q.collectUses()
	q.quantizeAttributes(&rep)
	q.quantizeMorphDeltas(&rep)
	q.quantizePositions(&rep)
	if len(q.newData) == 0 {
		return glb, rep, nil
	}
	if q.needExt {
		for _, key := range []string{"extensionsUsed", "extensionsRequired"} {
			list := qzStrings(q.doc[key])
			if !slices.Contains(list, extMeshQuantization) {
				list = append(list, extMeshQuantization)
			}
			q.doc[key] = list
		}
	}
	out, err := q.pack()
	if err != nil {
		return nil, rep, err
	}
	rep.BytesAfter = len(out)
	return out, rep, nil
}

// qzOpen parses glb for quantizing, or returns a nil quantizer when the model has no binary data.
func qzOpen(glb []byte) (*quantizer, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, errors.New("quantize glb: not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("quantize glb: truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, errors.New("quantize glb: malformed BIN chunk")
		}
		bin = rest[8 : 8+bLen]
	}
	dec := json.NewDecoder(bytes.NewReader(glb[20 : 20+jLen]))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("quantize glb: %w", err)
	}
	for _, e := range qzStrings(doc["extensionsUsed"]) {
		if e == "KHR_draco_mesh_compression" || e == "EXT_meshopt_compression" || e == "KHR_meshopt_compression" {
			return nil, fmt.Errorf("quantize glb: the model already uses %s", e)
		}
	}
	buffers := qzObjects(doc["buffers"])
	if len(buffers) == 0 {
		return nil, nil
	}
	if len(buffers) != 1 || buffers[0]["uri"] != nil {
		return nil, errors.New("quantize glb: needs one buffer, the binary chunk")
	}
	return &quantizer{
		doc:       doc,
		bin:       bin,
		buffer:    buffers[0],
		nodes:     qzObjects(doc["nodes"]),
		meshes:    qzObjects(doc["meshes"]),
		accessors: qzObjects(doc["accessors"]),
		views:     qzObjects(doc["bufferViews"]),
		newData:   map[int][]byte{},
	}, nil
}

// pack compacts the binary chunk and writes the document back as a .glb.
func (q *quantizer) pack() ([]byte, error) {
	newBin, err := q.compact()
	if err != nil {
		return nil, err
	}
	q.buffer["byteLength"] = len(newBin)
	js, err := json.Marshal(q.doc)
	if err != nil {
		return nil, fmt.Errorf("quantize glb: %w", err)
	}
	return packGLB(js, newBin), nil
}

type quantizer struct {
	doc       map[string]any
	bin       []byte
	buffer    map[string]any
	nodes     []map[string]any
	meshes    []map[string]any
	accessors []map[string]any
	views     []map[string]any
	// newData holds the bytes of the buffer views appended for rewritten accessors, by view index.
	newData map[int][]byte
	// uses lists, per accessor, the attribute semantic and mesh of each primitive use, or "" for any other use.
	uses    map[int][]qzUse
	needExt bool
}

type qzUse struct {
	semantic string
	mesh     int
}

func (q *quantizer) collectUses() {
	q.uses = map[int][]qzUse{}
	add := func(v any, u qzUse) {
		if i, ok := qzInt(v); ok {
			q.uses[i] = append(q.uses[i], u)
		}
	}
	for mi, m := range q.meshes {
		for _, p := range qzObjects(m["primitives"]) {
			attrs, _ := p["attributes"].(map[string]any)
			for sem, v := range attrs {
				add(v, qzUse{semantic: sem, mesh: mi})
			}
			add(p["indices"], qzUse{mesh: mi})
			for _, t := range qzObjects(p["targets"]) {
				for _, v := range t {
					add(v, qzUse{mesh: mi})
				}
			}
		}
	}
	for _, a := range qzObjects(q.doc["animations"]) {
		for _, s := range qzObjects(a["samplers"]) {
			add(s["input"], qzUse{mesh: -1})
			add(s["output"], qzUse{mesh: -1})
		}
	}
	for _, s := range qzObjects(q.doc["skins"]) {
		add(s["inverseBindMatrices"], qzUse{mesh: -1})
	}
}

// onlyUsedAs reports whether every use of accessor ai is an attribute whose semantic starts with prefix, and, when mesh >= 0, sits in that mesh.
func (q *quantizer) onlyUsedAs(ai int, prefix string, mesh int) bool {
	us := q.uses[ai]
	if len(us) == 0 {
		return false
	}
	for _, u := range us {
		if !strings.HasPrefix(u.semantic, prefix) || (mesh >= 0 && u.mesh != mesh) {
			return false
		}
	}
	return true
}

// floats returns the components of a float accessor without sparse data and its component count, or ok false.
func (q *quantizer) floats(ai int) (vals []float64, comps int, ok bool) {
	if ai < 0 || ai >= len(q.accessors) {
		return nil, 0, false
	}
	a := q.accessors[ai]
	if ct, _ := qzInt(a["componentType"]); ct != qzFloat || a["sparse"] != nil || a["normalized"] == true {
		return nil, 0, false
	}
	comps = map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}[fmt.Sprint(a["type"])]
	vi, okv := qzInt(a["bufferView"])
	count, okc := qzInt(a["count"])
	if comps == 0 || !okv || !okc || vi < 0 || vi >= len(q.views) {
		return nil, 0, false
	}
	v := q.views[vi]
	if b, _ := qzInt(v["buffer"]); b != 0 {
		return nil, 0, false
	}
	vOff, _ := qzInt(v["byteOffset"])
	aOff, _ := qzInt(a["byteOffset"])
	stride, _ := qzInt(v["byteStride"])
	if stride == 0 {
		stride = 4 * comps
	}
	vals = make([]float64, 0, count*comps)
	for e := range count {
		base := vOff + aOff + e*stride
		if base < 0 || base+4*comps > len(q.bin) {
			return nil, 0, false
		}
		for c := range comps {
			f := float64(math.Float32frombits(binary.LittleEndian.Uint32(q.bin[base+4*c:])))
			if math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, 0, false
			}
			vals = append(vals, f)
		}
	}
	return vals, comps, true
}

// replace points accessor ai at a new buffer view holding data, elements stride bytes apart, as normalized integers of componentType.
func (q *quantizer) replace(ai int, data []byte, componentType, stride int) {
	view := map[string]any{"buffer": 0, "byteLength": len(data), "target": qzArrayBuffer}
	if size := q.elementSize(ai, componentType); stride != size {
		view["byteStride"] = stride
	}
	q.views = append(q.views, view)
	q.newData[len(q.views)-1] = data
	a := q.accessors[ai]
	a["bufferView"] = len(q.views) - 1
	delete(a, "byteOffset")
	delete(a, "min")
	delete(a, "max")
	a["componentType"] = componentType
	a["normalized"] = true
}

func (q *quantizer) elementSize(ai, componentType int) int {
	comps := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}[fmt.Sprint(q.accessors[ai]["type"])]
	if componentType == qzByte {
		return comps
	}
	return 2 * comps
}

func (q *quantizer) quantizeAttributes(rep *QuantizeReport) {
	done := map[int]bool{}
	for _, m := range q.meshes {
		for _, p := range qzObjects(m["primitives"]) {
			attrs, _ := p["attributes"].(map[string]any)
			for _, sem := range qzSortedKeys(attrs) {
				ai, ok := qzInt(attrs[sem])
				if !ok || done[ai] {
					continue
				}
				done[ai] = true
				switch {
				case sem == "NORMAL" && q.onlyUsedAs(ai, "NORMAL", -1):
					if vals, comps, ok := q.floats(ai); ok && comps == 3 {
						q.replace(ai, qzPackUnitBytes(vals, 3), qzByte, 4)
						q.needExt = true
						rep.Normals++
					}
				case sem == "TANGENT" && q.onlyUsedAs(ai, "TANGENT", -1):
					if vals, comps, ok := q.floats(ai); ok && comps == 4 {
						q.replace(ai, qzPackUnitBytes(vals, 4), qzByte, 4)
						q.needExt = true
						rep.Tangents++
					}
				case strings.HasPrefix(sem, "TEXCOORD_") && q.onlyUsedAs(ai, "TEXCOORD_", -1):
					vals, comps, ok := q.floats(ai)
					if !ok || comps != 2 {
						continue
					}
					lo, hi := slices.Min(vals), slices.Max(vals)
					switch {
					case lo >= 0 && hi <= 1:
						q.replace(ai, qzPackUnorm16(vals, 2, 2), qzUnsignedShort, 4)
					case lo >= -1 && hi <= 1:
						q.replace(ai, qzPackSnorm16(vals, 2, 2), qzShort, 4)
						q.needExt = true
					default:
						rep.FloatTexCoords++
						continue
					}
					rep.TexCoords++
				case strings.HasPrefix(sem, "COLOR_") && q.onlyUsedAs(ai, "COLOR_", -1):
					if vals, comps, ok := q.floats(ai); ok && (comps == 3 || comps == 4) {
						padded := 4
						q.replace(ai, qzPackUnorm16(vals, comps, padded), qzUnsignedShort, 2*padded)
						rep.Colors++
					}
				}
			}
		}
	}
}

// quantizeMorphDeltas rewrites the float morph target deltas only their target slot reads, positions as normalized int16 and normals and tangents as normalized int8, when every component lies in [-1, 1].
func (q *quantizer) quantizeMorphDeltas(rep *QuantizeReport) {
	uses := q.targetUses()
	for _, m := range q.meshes {
		for _, p := range qzObjects(m["primitives"]) {
			for _, t := range qzObjects(p["targets"]) {
				for _, sem := range []string{"POSITION", "NORMAL", "TANGENT"} {
					ai, ok := qzInt(t[sem])
					if !ok || !slices.Equal(uses[ai], []string{sem}) {
						continue
					}
					vals, comps, ok := q.floats(ai)
					if !ok || comps != 3 || slices.ContainsFunc(vals, func(v float64) bool { return math.Abs(v) > 1 }) {
						continue
					}
					ct, stride := qzByte, 4
					if sem == "POSITION" {
						ct, stride = qzShort, 8
					}
					data := make([]byte, 0, len(vals)/3*stride)
					lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
					hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
					for i := 0; i+2 < len(vals); i += 3 {
						for c := range 3 {
							raw := mcEncode(vals[i+c], ct)
							lo[c], hi[c] = min(lo[c], raw), max(hi[c], raw)
							data = mcAppend(data, raw, ct)
						}
						for range stride - 3*mcSize(ct) {
							data = append(data, 0)
						}
					}
					q.replace(ai, data, ct, stride)
					if sem == "POSITION" && len(vals) > 0 {
						q.accessors[ai]["min"], q.accessors[ai]["max"] = mcInts(lo), mcInts(hi)
					}
					q.needExt = true
					rep.MorphDeltas++
				}
			}
		}
	}
}

// quantizePositions rewrites the positions of each mesh whose every drawing node can fold the dequantization into its transform.
func (q *quantizer) quantizePositions(rep *QuantizeReport) {
	meshNodes := map[int][]int{}
	for ni, n := range q.nodes {
		if mi, ok := qzInt(n["mesh"]); ok {
			meshNodes[mi] = append(meshNodes[mi], ni)
		}
	}
	joint := map[int]bool{}
	for _, s := range qzObjects(q.doc["skins"]) {
		for _, j := range qzSlice(s["joints"]) {
			if i, ok := qzInt(j); ok {
				joint[i] = true
			}
		}
	}
	animated := map[int]bool{}
	for _, a := range qzObjects(q.doc["animations"]) {
		for _, c := range qzObjects(a["channels"]) {
			t, _ := c["target"].(map[string]any)
			if t == nil {
				continue
			}
			if ni, ok := qzInt(t["node"]); ok && t["path"] != "weights" {
				animated[ni] = true
			}
			if exts, _ := t["extensions"].(map[string]any); exts != nil {
				if ptr, _ := exts["KHR_animation_pointer"].(map[string]any); ptr != nil {
					var ni int
					if _, err := fmt.Sscanf(fmt.Sprint(ptr["pointer"]), "/nodes/%d/", &ni); err == nil {
						animated[ni] = true
					}
				}
			}
		}
	}
	for mi, m := range q.meshes {
		name := fmt.Sprint(m["name"])
		if m["name"] == nil {
			name = "mesh " + strconv.Itoa(mi)
		}
		reason := q.positionBlocker(mi, meshNodes[mi], joint, animated)
		var accs []int
		var vals [][]float64
		if reason == "" {
			for _, p := range qzObjects(m["primitives"]) {
				attrs, _ := p["attributes"].(map[string]any)
				ai, ok := qzInt(attrs["POSITION"])
				if !ok {
					continue
				}
				if slices.Contains(accs, ai) {
					continue
				}
				v, comps, ok := q.floats(ai)
				if !ok || comps != 3 || !q.onlyUsedAs(ai, "POSITION", mi) {
					reason = "its positions are not plain floats only it uses"
					break
				}
				accs, vals = append(accs, ai), append(vals, v)
			}
		}
		if reason != "" {
			rep.FloatPositions = append(rep.FloatPositions, name+": "+reason)
			continue
		}
		if len(accs) == 0 {
			continue
		}
		lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for _, v := range vals {
			for i := 0; i+2 < len(v); i += 3 {
				for c := range 3 {
					lo[c], hi[c] = min(lo[c], v[i+c]), max(hi[c], v[i+c])
				}
			}
		}
		if math.IsInf(lo[0], 0) {
			continue
		}
		var center [3]float64
		scale := 0.0
		for c := range 3 {
			center[c] = (lo[c] + hi[c]) / 2
			scale = max(scale, (hi[c]-lo[c])/2)
		}
		if scale == 0 {
			scale = 1
		}
		for k, ai := range accs {
			data := make([]byte, 0, len(vals[k])/3*8)
			qlo := [3]int{math.MaxInt16, math.MaxInt16, math.MaxInt16}
			qhi := [3]int{math.MinInt16, math.MinInt16, math.MinInt16}
			for i := 0; i+2 < len(vals[k]); i += 3 {
				for c := range 3 {
					iv := qzRound((vals[k][i+c]-center[c])/scale*32767, -32767, 32767)
					qlo[c], qhi[c] = min(qlo[c], iv), max(qhi[c], iv)
					data = binary.LittleEndian.AppendUint16(data, uint16(int16(iv)))
				}
				data = append(data, 0, 0)
			}
			q.replace(ai, data, qzShort, 8)
			q.accessors[ai]["min"] = qlo[:]
			q.accessors[ai]["max"] = qhi[:]
			rep.Positions++
		}
		for _, ni := range meshNodes[mi] {
			q.foldDequantization(q.nodes[ni], center, scale)
		}
		q.needExt = true
	}
}

// positionBlocker says why the nodes drawing mesh mi cannot dequantize its positions, or "" when they all can.
func (q *quantizer) positionBlocker(mi int, nodes []int, joint, animated map[int]bool) string {
	for _, p := range qzObjects(q.meshes[mi]["primitives"]) {
		if len(qzSlice(p["targets"])) > 0 {
			return "it has morph targets"
		}
	}
	if len(nodes) == 0 {
		return "no node draws it"
	}
	for _, ni := range nodes {
		n := q.nodes[ni]
		node := fmt.Sprint(n["name"])
		if n["name"] == nil {
			node = "node " + strconv.Itoa(ni)
		}
		switch {
		case n["skin"] != nil:
			return node + " skins it"
		case len(qzSlice(n["children"])) > 0:
			return node + " has children"
		case animated[ni]:
			return node + " is animated"
		case joint[ni]:
			return node + " is a joint"
		case n["camera"] != nil || n["extensions"] != nil:
			return node + " holds a camera or extension"
		}
	}
	return ""
}

// foldDequantization makes node n's transform apply the dequantization translate(center) * scale(s) before its own.
func (q *quantizer) foldDequantization(n map[string]any, center [3]float64, s float64) {
	if m := qzSlice(n["matrix"]); len(m) == 16 {
		var mm [16]float64
		for i, v := range m {
			mm[i], _ = qzNum(v)
		}
		// Column-major: columns 0-2 scale by s, column 3 moves by the upper 3x3 times center.
		out := make([]float64, 16)
		for col := range 3 {
			for row := range 4 {
				out[col*4+row] = mm[col*4+row] * s
			}
		}
		for row := range 4 {
			out[12+row] = mm[12+row] + mm[row]*center[0] + mm[4+row]*center[1] + mm[8+row]*center[2]
		}
		n["matrix"] = out
		return
	}
	t := qzVec(n["translation"], [3]float64{})
	sc := qzVec(n["scale"], [3]float64{1, 1, 1})
	r := [4]float64{0, 0, 0, 1}
	if rs := qzSlice(n["rotation"]); len(rs) == 4 {
		for i, v := range rs {
			r[i], _ = qzNum(v)
		}
	}
	off := qzRotate(r, [3]float64{sc[0] * center[0], sc[1] * center[1], sc[2] * center[2]})
	n["translation"] = []float64{t[0] + off[0], t[1] + off[1], t[2] + off[2]}
	n["scale"] = []float64{sc[0] * s, sc[1] * s, sc[2] * s}
}

// compact rebuilds the binary chunk from the buffer views still referenced, dropping the float data rewritten accessors left behind, and renumbers the references.
func (q *quantizer) compact() ([]byte, error) {
	live := map[int]bool{}
	qzWalkViews(q.doc, func(i int) int { live[i] = true; return i })
	remap := map[int]int{}
	var bin []byte
	var views []map[string]any
	for i, v := range q.views {
		if !live[i] {
			continue
		}
		data, ok := q.newData[i]
		if !ok {
			off, _ := qzInt(v["byteOffset"])
			n, _ := qzInt(v["byteLength"])
			if off < 0 || n < 0 || off+n > len(q.bin) {
				return nil, fmt.Errorf("quantize glb: buffer view %d is outside the binary chunk", i)
			}
			data = q.bin[off : off+n]
		}
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		v["byteOffset"] = len(bin)
		bin = append(bin, data...)
		remap[i] = len(views)
		views = append(views, v)
	}
	qzWalkViews(q.doc, func(i int) int { return remap[i] })
	q.doc["bufferViews"] = views
	q.doc["accessors"] = q.accessors
	return bin, nil
}

// qzWalkViews calls f on every "bufferView" reference in the document, accessors and their sparse data, images and extensions alike, replacing it with the result.
func qzWalkViews(doc map[string]any, f func(int) int) {
	var walk func(v any)
	walk = func(v any) {
		switch t := v.(type) {
		case map[string]any:
			for k, c := range t {
				if k == "bufferView" {
					if i, ok := qzInt(c); ok {
						t[k] = f(i)
						continue
					}
				}
				walk(c)
			}
		case []any:
			for _, c := range t {
				walk(c)
			}
		case []map[string]any:
			for _, c := range t {
				walk(c)
			}
		}
	}
	for k, v := range doc {
		if k != "bufferViews" {
			walk(v)
		}
	}
}

// qzPackUnitBytes writes vectors of comps components as normalized int8, the first three renormalized to unit length, each padded to 4 bytes.
func qzPackUnitBytes(vals []float64, comps int) []byte {
	out := make([]byte, 0, len(vals)/comps*4)
	for i := 0; i+comps <= len(vals); i += comps {
		l := math.Sqrt(vals[i]*vals[i] + vals[i+1]*vals[i+1] + vals[i+2]*vals[i+2])
		if l == 0 {
			l = 1
		}
		for c := range comps {
			v := vals[i+c]
			if c < 3 {
				v /= l
			} else if v < 0 {
				v = -1
			} else {
				v = 1
			}
			out = append(out, byte(int8(qzRound(v*127, -127, 127))))
		}
		for range 4 - comps {
			out = append(out, 0)
		}
	}
	return out
}

// qzPackUnorm16 writes vectors of comps components clamped to [0, 1] as normalized uint16, each padded to padded components.
func qzPackUnorm16(vals []float64, comps, padded int) []byte {
	out := make([]byte, 0, len(vals)/comps*2*padded)
	for i := 0; i+comps <= len(vals); i += comps {
		for c := range comps {
			out = binary.LittleEndian.AppendUint16(out, uint16(qzRound(vals[i+c]*65535, 0, 65535)))
		}
		for range padded - comps {
			out = append(out, 0, 0)
		}
	}
	return out
}

// qzPackSnorm16 writes vectors of comps components in [-1, 1] as normalized int16, each padded to padded components.
func qzPackSnorm16(vals []float64, comps, padded int) []byte {
	out := make([]byte, 0, len(vals)/comps*2*padded)
	for i := 0; i+comps <= len(vals); i += comps {
		for c := range comps {
			out = binary.LittleEndian.AppendUint16(out, uint16(int16(qzRound(vals[i+c]*32767, -32767, 32767))))
		}
		for range padded - comps {
			out = append(out, 0, 0)
		}
	}
	return out
}

func qzRound(v float64, lo, hi int) int {
	return min(max(int(math.Round(v)), lo), hi)
}

// qzRotate rotates v by the unit quaternion r (x, y, z, w).
func qzRotate(r [4]float64, v [3]float64) [3]float64 {
	x, y, z, w := r[0], r[1], r[2], r[3]
	tx := 2 * (y*v[2] - z*v[1])
	ty := 2 * (z*v[0] - x*v[2])
	tz := 2 * (x*v[1] - y*v[0])
	return [3]float64{
		v[0] + w*tx + (y*tz - z*ty),
		v[1] + w*ty + (z*tx - x*tz),
		v[2] + w*tz + (x*ty - y*tx),
	}
}

func qzInt(v any) (int, bool) {
	switch t := v.(type) {
	case json.Number:
		i, err := t.Int64()
		return int(i), err == nil
	case int:
		return t, true
	}
	return 0, false
}

func qzNum(v any) (float64, bool) {
	switch t := v.(type) {
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case float64:
		return t, true
	case int:
		return float64(t), true
	}
	return 0, false
}

func qzVec(v any, def [3]float64) [3]float64 {
	s := qzSlice(v)
	if len(s) != 3 {
		return def
	}
	for i, c := range s {
		def[i], _ = qzNum(c)
	}
	return def
}

func qzSlice(v any) []any {
	switch t := v.(type) {
	case []any:
		return t
	case []float64:
		out := make([]any, len(t))
		for i, f := range t {
			out[i] = f
		}
		return out
	}
	return nil
}

// qzObjects returns the objects of a JSON array, writing the typed slice back is the caller's job.
func qzObjects(v any) []map[string]any {
	var out []map[string]any
	for _, e := range qzSlice(v) {
		if m, ok := e.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func qzStrings(v any) []string {
	var out []string
	switch t := v.(type) {
	case []string:
		return t
	default:
		for _, e := range qzSlice(v) {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
	}
	return out
}

func qzSortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
