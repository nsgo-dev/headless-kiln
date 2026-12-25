package scenecore6

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf/meshopt"
)

// MeshoptCompressGLB compresses the accessor data of glb with meshopt as gltfpack does: vertex attributes, animation keys and skin matrices in the attribute codec, triangle list indices in the triangle codec and other 16- and 32-bit indices in the index sequence codec. Integer normals and tangents (KHR_mesh_quantization) take the octahedral filter, int16 rotation keys the quaternion filter and, with khr, unsigned RGBA colours the color filter, which re-quantize them at their own precision; float data is compressed exactly, without a filter.
//
// The compressed streams replace the views' data in the binary chunk, and the views point at a fallback buffer without data, so the extension is listed in extensionsRequired as well as extensionsUsed. khr writes KHR_meshopt_compression with version 1 of the attribute codec, otherwise EXT_meshopt_compression with version 0. A view stays uncompressed unless its stream saves more than the extension adds to the JSON, and when none does glb is returned unchanged.
func MeshoptCompressGLB(glb []byte, khr bool) ([]byte, scenecore2.MeshoptReport, error) {
	rep := scenecore2.MeshoptReport{BytesBefore: len(glb), BytesAfter: len(glb)}
	name, version := scenecore2.ExtMeshoptEXT, 0
	if khr {
		name, version = scenecore2.ExtMeshoptKHR, 1
	}
	doc, bin, err := moOpen(glb)
	if err != nil {
		return nil, rep, err
	}
	buffers := scenecore4.QzObjects(doc["buffers"])
	if len(buffers) == 0 {
		return glb, rep, nil
	}
	if len(buffers) != 1 || buffers[0]["uri"] != nil {
		return nil, rep, errors.New("meshopt glb: needs one buffer, the binary chunk")
	}
	views := scenecore4.QzObjects(doc["bufferViews"])
	accessors := scenecore4.QzObjects(doc["accessors"])
	roles := moAccessorRoles(doc)

	// Views something besides an accessor reads, images, sparse data and extensions, stay as they are.
	other := map[int]bool{}
	saved := doc["accessors"]
	delete(doc, "accessors")
	scenecore4.QzWalkViews(doc, func(i int) int { other[i] = true; return i })
	doc["accessors"] = saved
	byView := map[int][]int{}
	for ai, a := range accessors {
		if sp, ok := a["sparse"].(map[string]any); ok {
			for _, k := range []string{"indices", "values"} {
				if m, ok := sp[k].(map[string]any); ok {
					if vi, ok := scenecore2.QzInt(m["bufferView"]); ok {
						other[vi] = true
					}
				}
			}
		}
		if vi, ok := scenecore2.QzInt(a["bufferView"]); ok {
			byView[vi] = append(byView[vi], ai)
		}
	}

	var newBin []byte
	fallback := 0
	for vi, v := range views {
		off, _ := scenecore2.QzInt(v["byteOffset"])
		n, _ := scenecore2.QzInt(v["byteLength"])
		if b, _ := scenecore2.QzInt(v["buffer"]); b != 0 || off < 0 || n < 0 || off+n > len(bin) {
			return nil, rep, fmt.Errorf("meshopt glb: buffer view %d is outside the binary chunk", vi)
		}
		data := bin[off : off+n]
		for len(newBin)%4 != 0 {
			newBin = append(newBin, 0)
		}
		var plan scenecore2.MoPlan
		if !other[vi] && n > 0 {
			plan = moPlanView(v, n, byView[vi], accessors, roles, khr)
		}
		var stream []byte
		if plan.Mode != "" {
			stream, err = plan.Encode(data, version)
			// The index sequence codec cannot hold indices far apart; such a view stays uncompressed.
			if err != nil && !(plan.Mode == "INDICES" && errors.Is(err, meshopt.ErrLayout)) {
				return nil, rep, fmt.Errorf("meshopt glb: buffer view %d: %w", vi, err)
			}
		}
		raw := maps.Clone(v)
		raw["byteOffset"] = len(newBin)
		var packed map[string]any
		if stream != nil {
			ext := map[string]any{"buffer": 0, "byteOffset": len(newBin), "byteLength": len(stream), "byteStride": plan.Stride, "count": n / plan.Stride, "mode": plan.Mode}
			if plan.Filter != "" {
				ext["filter"] = plan.Filter
			}
			exts := map[string]any{}
			if old, ok := v["extensions"].(map[string]any); ok {
				maps.Copy(exts, old)
			}
			exts[name] = ext
			packed = maps.Clone(v)
			packed["extensions"], packed["buffer"], packed["byteOffset"] = exts, 1, fallback
			rawSize, err := moViewSize(raw, n)
			if err != nil {
				return nil, rep, fmt.Errorf("meshopt glb: buffer view %d: %w", vi, err)
			}
			packedSize, err := moViewSize(packed, len(stream))
			if err != nil {
				return nil, rep, fmt.Errorf("meshopt glb: buffer view %d: %w", vi, err)
			}
			if packedSize >= rawSize {
				packed = nil
			}
		}
		if packed == nil {
			views[vi] = raw
			newBin = append(newBin, data...)
			rep.Stored++
			continue
		}
		views[vi] = packed
		newBin = append(newBin, stream...)
		fallback += (n + 3) &^ 3
		switch plan.Mode {
		case "ATTRIBUTES":
			rep.Attributes++
		case "TRIANGLES":
			rep.Triangles++
		case "INDICES":
			rep.Indices++
		}
		switch plan.Filter {
		case "OCTAHEDRAL":
			rep.Octahedral++
		case "QUATERNION":
			rep.Quaternion++
		case "COLOR":
			rep.Color++
		}
	}
	unused := scenecore2.MeshoptReport{Stored: len(views), BytesBefore: len(glb), BytesAfter: len(glb)}
	if fallback == 0 {
		return glb, unused, nil
	}
	rep.Extension = name
	buffers[0]["byteLength"] = len(newBin)
	doc["buffers"] = []any{buffers[0], map[string]any{
		"byteLength": fallback,
		"extensions": map[string]any{rep.Extension: map[string]any{"fallback": true}},
	}}
	doc["bufferViews"] = views
	// The fallback buffer has no data, so a reader must decode the extension.
	for _, key := range []string{"extensionsUsed", "extensionsRequired"} {
		list := scenecore4.QzStrings(doc[key])
		if !slices.Contains(list, rep.Extension) {
			list = append(list, rep.Extension)
		}
		doc[key] = list
	}
	js, err := json.Marshal(doc)
	if err != nil {
		return nil, rep, fmt.Errorf("meshopt glb: %w", err)
	}
	out := scenecore1.PackGLB(js, newBin)
	// The views save bytes, but fewer than the fallback buffer and the extension's name in the lists take.
	if len(out) >= len(glb) {
		return glb, unused, nil
	}
	rep.BytesAfter = len(out)
	return out, rep, nil
}

// moViewSize is what buffer view v and its n bytes take in a .glb: its JSON and the bytes, padded to the next view.
func moViewSize(v map[string]any, n int) (int, error) {
	js, err := json.Marshal(v)
	return len(js) + (n+3)&^3, err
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
	for _, e := range scenecore4.QzStrings(doc["extensionsUsed"]) {
		if e == "KHR_draco_mesh_compression" || e == scenecore2.ExtMeshoptEXT || e == scenecore2.ExtMeshoptKHR {
			return nil, nil, fmt.Errorf("meshopt glb: the model already uses %s", e)
		}
	}
	return doc, bin, nil
}

// moAccessorRoles lists what reads each accessor: "index:<primitive mode>", "attribute:<semantic>", "target" for a morph target, "rotation" for linear or step rotation keys, and "animation" for other animation data.
func moAccessorRoles(doc map[string]any) map[int][]string {
	roles := map[int][]string{}
	add := func(v any, role string) {
		if i, ok := scenecore2.QzInt(v); ok {
			roles[i] = append(roles[i], role)
		}
	}
	for _, m := range scenecore4.QzObjects(doc["meshes"]) {
		for _, p := range scenecore4.QzObjects(m["primitives"]) {
			mode := 4
			if md, ok := scenecore2.QzInt(p["mode"]); ok {
				mode = md
			}
			add(p["indices"], fmt.Sprintf("index:%d", mode))
			if attrs, ok := p["attributes"].(map[string]any); ok {
				for _, k := range scenecore2.QzSortedKeys(attrs) {
					add(attrs[k], "attribute:"+k)
				}
			}
			for _, t := range scenecore4.QzObjects(p["targets"]) {
				for _, k := range scenecore2.QzSortedKeys(t) {
					add(t[k], "target")
				}
			}
		}
	}
	for _, an := range scenecore4.QzObjects(doc["animations"]) {
		samplers := scenecore4.QzObjects(an["samplers"])
		rotation := map[int]bool{}
		for _, ch := range scenecore4.QzObjects(an["channels"]) {
			if t, ok := ch["target"].(map[string]any); ok && t["path"] == "rotation" {
				if si, ok := scenecore2.QzInt(ch["sampler"]); ok {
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

func moPlanView(v map[string]any, n int, accs []int, accessors []map[string]any, roles map[int][]string, khr bool) scenecore2.MoPlan {
	if len(accs) == 0 {
		return scenecore2.MoPlan{}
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
		count, _ = scenecore2.QzInt(a["count"])
		ct, _ = scenecore2.QzInt(a["componentType"])
		if off, _ := scenecore2.QzInt(a["byteOffset"]); off != 0 {
			single = false
		}
	}
	if index > 0 {
		if index != len(accs) || !single || (ct != scenecore2.QzUnsignedShort && ct != 5125) {
			return scenecore2.MoPlan{}
		}
		size := 2
		if ct == 5125 {
			size = 4
		}
		if count*size != n {
			return scenecore2.MoPlan{}
		}
		triangles := count%3 == 0
		for _, r := range roles[accs[0]] {
			if r != "index:4" {
				triangles = false
			}
		}
		if triangles {
			return scenecore2.MoPlan{Mode: "TRIANGLES", Stride: size}
		}
		return scenecore2.MoPlan{Mode: "INDICES", Stride: size}
	}

	stride, _ := scenecore2.QzInt(v["byteStride"])
	if stride == 0 {
		for _, ai := range accs {
			s := scenecore4.MoElementSize(accessors[ai])
			if stride == 0 {
				stride = s
			} else if s != stride {
				stride = -1
			}
		}
	}
	if stride <= 0 || stride%4 != 0 || stride > 256 || n%stride != 0 {
		if n%4 != 0 {
			return scenecore2.MoPlan{}
		}
		stride = 4
	}
	plan := scenecore2.MoPlan{Mode: "ATTRIBUTES", Stride: stride}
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
		(ct == scenecore2.QzByte && stride == 4 || ct == scenecore2.QzShort && stride == 8):
		plan.Filter, plan.Bits = "OCTAHEDRAL", 4*stride/2
		plan.FilterIn = func(data []byte) []float32 { return scenecore2.MoSnorm(data, count, stride) }
	case only(func(r string) bool { return r == "rotation" }) && typ == "VEC4" && ct == scenecore2.QzShort && stride == 8:
		plan.Filter, plan.Bits = "QUATERNION", 16
		plan.FilterIn = func(data []byte) []float32 { return scenecore2.MoSnorm(data, count, stride) }
	case khr && only(func(r string) bool { return strings.HasPrefix(r, "attribute:COLOR_") }) && typ == "VEC4" &&
		(ct == 5121 && stride == 4 || ct == scenecore2.QzUnsignedShort && stride == 8):
		plan.Filter, plan.Bits = "COLOR", 4*stride/2
		plan.FilterIn = func(data []byte) []float32 { return scenecore2.MoUnorm(data, count, stride) }
	}
	return plan
}
