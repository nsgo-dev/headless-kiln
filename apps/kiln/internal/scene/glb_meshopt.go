package scene

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/meshopt"
)

// The two names of the meshopt buffer view compression extension: EXT_meshopt_compression, which most readers support, and its ratified successor KHR_meshopt_compression, which adds version 1 of the attribute codec and the COLOR filter.
const (
	ExtMeshoptEXT = "EXT_meshopt_compression"
	ExtMeshoptKHR = "KHR_meshopt_compression"
)

// MeshoptReport summarizes MeshoptCompressGLB. The counts are buffer views.
type MeshoptReport struct {
	Extension string `json:"extension"`
	// Attributes, Triangles and Indices count the views compressed in each mode.
	Attributes int `json:"attributes"`
	Triangles  int `json:"triangles"`
	Indices    int `json:"indices"`
	// Octahedral, Quaternion and Color count the views a lossy filter re-encoded: quantized normals and tangents, quantized rotation keys and, with KHR_meshopt_compression, quantized RGBA colours.
	Octahedral int `json:"octahedral,omitempty"`
	Quaternion int `json:"quaternion,omitempty"`
	Color      int `json:"color,omitempty"`
	// Stored counts the views left uncompressed: images, sparse data, 8-bit indices and data the codecs cannot shrink.
	Stored      int `json:"stored"`
	BytesBefore int `json:"bytesBefore"`
	BytesAfter  int `json:"bytesAfter"`
}

// MeshoptCompressGLB compresses the accessor data of glb with meshopt as gltfpack does: vertex attributes, animation keys and skin matrices in the attribute codec, triangle list indices in the triangle codec and other 16- and 32-bit indices in the index sequence codec. Integer normals and tangents (KHR_mesh_quantization) take the octahedral filter, int16 rotation keys the quaternion filter and, with khr, unsigned RGBA colours the color filter, which re-quantize them at their own precision; float data is compressed exactly, without a filter.
//
// The compressed streams replace the views' data in the binary chunk, and the views point at a fallback buffer without data, so the extension is listed in extensionsRequired as well as extensionsUsed. khr writes KHR_meshopt_compression with version 1 of the attribute codec, otherwise EXT_meshopt_compression with version 0. When no view shrinks glb is returned unchanged.
func MeshoptCompressGLB(glb []byte, khr bool) ([]byte, MeshoptReport, error) {
	rep := MeshoptReport{Extension: ExtMeshoptEXT, BytesBefore: len(glb), BytesAfter: len(glb)}
	version := 0
	if khr {
		rep.Extension, version = ExtMeshoptKHR, 1
	}
	doc, bin, err := moOpen(glb)
	if err != nil {
		return nil, rep, err
	}
	buffers := qzObjects(doc["buffers"])
	if len(buffers) == 0 {
		return glb, rep, nil
	}
	if len(buffers) != 1 || buffers[0]["uri"] != nil {
		return nil, rep, errors.New("meshopt glb: needs one buffer, the binary chunk")
	}
	views := qzObjects(doc["bufferViews"])
	accessors := qzObjects(doc["accessors"])
	roles := moAccessorRoles(doc)

	// Views something besides an accessor reads, images, sparse data and extensions, stay as they are.
	other := map[int]bool{}
	saved := doc["accessors"]
	delete(doc, "accessors")
	qzWalkViews(doc, func(i int) int { other[i] = true; return i })
	doc["accessors"] = saved
	byView := map[int][]int{}
	for ai, a := range accessors {
		if sp, ok := a["sparse"].(map[string]any); ok {
			for _, k := range []string{"indices", "values"} {
				if m, ok := sp[k].(map[string]any); ok {
					if vi, ok := qzInt(m["bufferView"]); ok {
						other[vi] = true
					}
				}
			}
		}
		if vi, ok := qzInt(a["bufferView"]); ok {
			byView[vi] = append(byView[vi], ai)
		}
	}

	var newBin []byte
	fallback := 0
	for vi, v := range views {
		off, _ := qzInt(v["byteOffset"])
		n, _ := qzInt(v["byteLength"])
		if b, _ := qzInt(v["buffer"]); b != 0 || off < 0 || n < 0 || off+n > len(bin) {
			return nil, rep, fmt.Errorf("meshopt glb: buffer view %d is outside the binary chunk", vi)
		}
		data := bin[off : off+n]
		for len(newBin)%4 != 0 {
			newBin = append(newBin, 0)
		}
		var plan moPlan
		if !other[vi] && n > 0 {
			plan = moPlanView(v, n, byView[vi], accessors, roles, khr)
		}
		var stream []byte
		if plan.mode != "" {
			stream = plan.encode(data, version)
		}
		if stream == nil || len(stream) >= n {
			v["byteOffset"] = len(newBin)
			newBin = append(newBin, data...)
			rep.Stored++
			continue
		}
		ext := map[string]any{"buffer": 0, "byteOffset": len(newBin), "byteLength": len(stream), "byteStride": plan.stride, "count": n / plan.stride, "mode": plan.mode}
		if plan.filter != "" {
			ext["filter"] = plan.filter
		}
		newBin = append(newBin, stream...)
		exts, _ := v["extensions"].(map[string]any)
		if exts == nil {
			exts = map[string]any{}
		}
		exts[rep.Extension] = ext
		v["extensions"] = exts
		v["buffer"] = 1
		v["byteOffset"] = fallback
		fallback += (n + 3) &^ 3
		switch plan.mode {
		case "ATTRIBUTES":
			rep.Attributes++
		case "TRIANGLES":
			rep.Triangles++
		case "INDICES":
			rep.Indices++
		}
		switch plan.filter {
		case "OCTAHEDRAL":
			rep.Octahedral++
		case "QUATERNION":
			rep.Quaternion++
		case "COLOR":
			rep.Color++
		}
	}
	if fallback == 0 {
		return glb, MeshoptReport{Extension: rep.Extension, Stored: len(views), BytesBefore: len(glb), BytesAfter: len(glb)}, nil
	}
	buffers[0]["byteLength"] = len(newBin)
	doc["buffers"] = []any{buffers[0], map[string]any{
		"byteLength": fallback,
		"extensions": map[string]any{rep.Extension: map[string]any{"fallback": true}},
	}}
	doc["bufferViews"] = views
	// The fallback buffer has no data, so a reader must decode the extension.
	for _, key := range []string{"extensionsUsed", "extensionsRequired"} {
		list := qzStrings(doc[key])
		if !slices.Contains(list, rep.Extension) {
			list = append(list, rep.Extension)
		}
		doc[key] = list
	}
	js, err := json.Marshal(doc)
	if err != nil {
		return nil, rep, fmt.Errorf("meshopt glb: %w", err)
	}
	out := packGLB(js, newBin)
	rep.BytesAfter = len(out)
	return out, rep, nil
}

// moOpen splits glb into its document, with numbers kept as written, and its binary chunk.
func moOpen(glb []byte) (map[string]any, []byte, error) {
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != 0x46546C67 || binary.LittleEndian.Uint32(glb[16:20]) != 0x4E4F534A {
		return nil, nil, errors.New("meshopt glb: not a binary glTF with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, nil, errors.New("meshopt glb: truncated JSON chunk")
	}
	var bin []byte
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != 0x004E4942 {
			return nil, nil, errors.New("meshopt glb: malformed BIN chunk")
		}
		bin = rest[8 : 8+bLen]
	}
	dec := json.NewDecoder(bytes.NewReader(glb[20 : 20+jLen]))
	dec.UseNumber()
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return nil, nil, fmt.Errorf("meshopt glb: %w", err)
	}
	for _, e := range qzStrings(doc["extensionsUsed"]) {
		if e == "KHR_draco_mesh_compression" || e == ExtMeshoptEXT || e == ExtMeshoptKHR {
			return nil, nil, fmt.Errorf("meshopt glb: the model already uses %s", e)
		}
	}
	return doc, bin, nil
}

// moAccessorRoles lists what reads each accessor: "index:<primitive mode>", "attribute:<semantic>", "target" for a morph target, "rotation" for linear or step rotation keys, and "animation" for other animation data.
func moAccessorRoles(doc map[string]any) map[int][]string {
	roles := map[int][]string{}
	add := func(v any, role string) {
		if i, ok := qzInt(v); ok {
			roles[i] = append(roles[i], role)
		}
	}
	for _, m := range qzObjects(doc["meshes"]) {
		for _, p := range qzObjects(m["primitives"]) {
			mode := 4
			if md, ok := qzInt(p["mode"]); ok {
				mode = md
			}
			add(p["indices"], fmt.Sprintf("index:%d", mode))
			if attrs, ok := p["attributes"].(map[string]any); ok {
				for _, k := range qzSortedKeys(attrs) {
					add(attrs[k], "attribute:"+k)
				}
			}
			for _, t := range qzObjects(p["targets"]) {
				for _, k := range qzSortedKeys(t) {
					add(t[k], "target")
				}
			}
		}
	}
	for _, an := range qzObjects(doc["animations"]) {
		samplers := qzObjects(an["samplers"])
		rotation := map[int]bool{}
		for _, ch := range qzObjects(an["channels"]) {
			if t, ok := ch["target"].(map[string]any); ok && t["path"] == "rotation" {
				if si, ok := qzInt(ch["sampler"]); ok {
					rotation[si] = true
				}
			}
		}
		for si, s := range samplers {
			add(s["input"], "animation")
			if rotation[si] && s["interpolation"] != "CUBICSPLINE" {
				add(s["output"], "rotation")
			} else {
				add(s["output"], "animation")
			}
		}
	}
	return roles
}

// moPlan is how one buffer view is compressed: its mode, element stride and filter.
type moPlan struct {
	mode, filter string
	stride       int
	// filterIn converts the view's data to the floats the filter encoder takes; bits is the filter's precision.
	filterIn func(data []byte) []float32
	bits     int
}

func moPlanView(v map[string]any, n int, accs []int, accessors []map[string]any, roles map[int][]string, khr bool) moPlan {
	if len(accs) == 0 {
		return moPlan{}
	}
	index := 0
	for _, ai := range accs {
		for _, r := range roles[ai] {
			if strings.HasPrefix(r, "index:") {
				index++
				break
			}
		}
	}
	single := len(accs) == 1
	var a map[string]any
	var count, ct int
	if single {
		a = accessors[accs[0]]
		count, _ = qzInt(a["count"])
		ct, _ = qzInt(a["componentType"])
		if off, _ := qzInt(a["byteOffset"]); off != 0 {
			single = false
		}
	}
	if index > 0 {
		if index != len(accs) || !single || (ct != qzUnsignedShort && ct != 5125) {
			return moPlan{}
		}
		size := 2
		if ct == 5125 {
			size = 4
		}
		if count*size != n {
			return moPlan{}
		}
		triangles := count%3 == 0
		for _, r := range roles[accs[0]] {
			if r != "index:4" {
				triangles = false
			}
		}
		if triangles {
			return moPlan{mode: "TRIANGLES", stride: size}
		}
		return moPlan{mode: "INDICES", stride: size}
	}

	stride, _ := qzInt(v["byteStride"])
	if stride == 0 {
		for _, ai := range accs {
			s := moElementSize(accessors[ai])
			if stride == 0 {
				stride = s
			} else if s != stride {
				stride = -1
			}
		}
	}
	if stride <= 0 || stride%4 != 0 || stride > 256 || n%stride != 0 {
		if n%4 != 0 {
			return moPlan{}
		}
		stride = 4
	}
	plan := moPlan{mode: "ATTRIBUTES", stride: stride}
	if !single || count*stride != n || a["normalized"] != true || a["sparse"] != nil {
		return plan
	}
	typ := fmt.Sprint(a["type"])
	only := func(match func(string) bool) bool {
		rs := roles[accs[0]]
		for _, r := range rs {
			if !match(r) {
				return false
			}
		}
		return len(rs) > 0
	}
	switch {
	case only(func(r string) bool {
		return r == "attribute:NORMAL" && typ == "VEC3" || r == "attribute:TANGENT" && typ == "VEC4"
	}) &&
		(ct == qzByte && stride == 4 || ct == qzShort && stride == 8):
		plan.filter, plan.bits = "OCTAHEDRAL", 4*stride/2
		plan.filterIn = func(data []byte) []float32 { return moSnorm(data, count, stride) }
	case only(func(r string) bool { return r == "rotation" }) && typ == "VEC4" && ct == qzShort && stride == 8:
		plan.filter, plan.bits = "QUATERNION", 16
		plan.filterIn = func(data []byte) []float32 { return moSnorm(data, count, stride) }
	case khr && only(func(r string) bool { return strings.HasPrefix(r, "attribute:COLOR_") }) && typ == "VEC4" &&
		(ct == 5121 && stride == 4 || ct == qzUnsignedShort && stride == 8):
		plan.filter, plan.bits = "COLOR", 4*stride/2
		plan.filterIn = func(data []byte) []float32 { return moUnorm(data, count, stride) }
	}
	return plan
}

// encode returns the compressed stream of data, the view's bytes, filtered first when the plan has a filter.
func (p moPlan) encode(data []byte, version int) []byte {
	switch p.mode {
	case "TRIANGLES", "INDICES":
		idx := make([]uint32, len(data)/p.stride)
		for i := range idx {
			if p.stride == 2 {
				idx[i] = uint32(binary.LittleEndian.Uint16(data[2*i:]))
			} else {
				idx[i] = binary.LittleEndian.Uint32(data[4*i:])
			}
		}
		if p.mode == "TRIANGLES" {
			return meshopt.EncodeIndexBuffer(idx)
		}
		return meshopt.EncodeIndexSequence(idx)
	}
	count := len(data) / p.stride
	if p.filter != "" {
		in := p.filterIn(data)
		filtered := make([]byte, len(data))
		switch p.filter {
		case "OCTAHEDRAL":
			meshopt.EncodeFilterOct(filtered, count, p.stride, p.bits, in)
		case "QUATERNION":
			meshopt.EncodeFilterQuat(filtered, count, p.stride, p.bits, in)
		case "COLOR":
			meshopt.EncodeFilterColor(filtered, count, p.stride, p.bits, in)
		}
		data = filtered
	}
	return meshopt.EncodeVertexBuffer(data, count, p.stride, version)
}

// moElementSize is the tightly packed size of one element of accessor a.
func moElementSize(a map[string]any) int {
	ct, _ := qzInt(a["componentType"])
	size := map[int]int{5120: 1, 5121: 1, 5122: 2, 5123: 2, 5125: 4, 5126: 4}[ct]
	comps := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4, "MAT2": 4, "MAT3": 9, "MAT4": 16}[fmt.Sprint(a["type"])]
	return size * comps
}

// moSnorm reads 4 signed normalized components of each of count elements, bytes for stride 4 and 16-bit integers for stride 8, as floats; a padding fourth component reads as written.
func moSnorm(data []byte, count, stride int) []float32 {
	out := make([]float32, 4*count)
	for i := range out {
		e := data[i/4*stride:]
		if stride == 4 {
			out[i] = float32(int8(e[i%4])) / 127
		} else {
			out[i] = float32(int16(binary.LittleEndian.Uint16(e[2*(i%4):]))) / 32767
		}
	}
	return out
}

// moUnorm reads 4 unsigned normalized components of each of count elements as floats.
func moUnorm(data []byte, count, stride int) []float32 {
	out := make([]float32, 4*count)
	for i := range out {
		e := data[i/4*stride:]
		if stride == 4 {
			out[i] = float32(e[i%4]) / 255
		} else {
			out[i] = float32(binary.LittleEndian.Uint16(e[2*(i%4):])) / 65535
		}
	}
	return out
}
