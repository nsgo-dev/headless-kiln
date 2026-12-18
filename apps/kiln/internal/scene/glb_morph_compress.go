package scene

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"strconv"
)

// Default tolerances of CompressMorphTargetsGLB.
const (
	DefaultMorphPositionTolerance = 1e-4
	DefaultMorphNormalTolerance   = 0.01
)

// Morph delta storage types, the values of MorphCompressOptions.Quantize and MorphAttributeCompression.Type.
const (
	MorphDeltaFloat = "float"
	MorphDeltaInt16 = "int16"
	MorphDeltaInt8  = "int8"
)

// MorphCompressOptions sets how CompressMorphTargetsGLB stores morph target deltas.
type MorphCompressOptions struct {
	// PositionTolerance is the most, in metres, a decoded POSITION delta may differ from the source: deltas no longer than it are dropped, and a quantized type is used only when its rounding stays within it.
	PositionTolerance float64
	// NormalTolerance is the same for NORMAL and TANGENT deltas, in unit lengths (radians, for small turns).
	NormalTolerance float64
	// Quantize is the smallest type deltas may be stored as: "" or MorphDeltaFloat keeps float, MorphDeltaInt16 allows KHR_mesh_quantization's normalized int16 and MorphDeltaInt8 normalized int8 too.
	Quantize string
}

// MorphCompressReport summarizes CompressMorphTargetsGLB.
type MorphCompressReport struct {
	Targets []MorphTargetCompression `json:"targets"`
	// Skipped lists the target accessors left as they were, as "mesh/target/SEMANTIC: reason".
	Skipped     []string `json:"skipped,omitempty"`
	BytesBefore int      `json:"bytesBefore"`
	BytesAfter  int      `json:"bytesAfter"`
}

// MorphTargetCompression is what one morph target of one mesh became, summed over the mesh's primitives.
type MorphTargetCompression struct {
	Mesh     string `json:"mesh"`
	Name     string `json:"name"`
	Vertices int    `json:"vertices"`
	// Moved counts the vertices with a delta longer than its tolerance; 0 leaves the target in place with no data, so its weight keeps its index.
	Moved      int                         `json:"moved"`
	Attributes []MorphAttributeCompression `json:"attributes"`
	// BytesBefore and BytesAfter are the binary data of the target's accessors, without padding or JSON.
	BytesBefore int `json:"bytesBefore"`
	BytesAfter  int `json:"bytesAfter"`
}

// MorphAttributeCompression is one attribute of a morph target.
type MorphAttributeCompression struct {
	Semantic string `json:"semantic"`
	// Kept counts the vertices whose delta is longer than the tolerance, the ones a sparse accessor stores.
	Kept int    `json:"kept"`
	Type string `json:"type"`
	// Dense is set when storing every vertex takes fewer bytes than the sparse indices and values.
	Dense bool `json:"dense,omitempty"`
	// MaxError is the longest difference between a decoded delta and the source, over every vertex.
	MaxError float64 `json:"maxError"`
}

// glTF sparse index component types.
const (
	mcUnsignedByte = 5121
	mcUnsignedInt  = 5125
)

// CompressMorphTargetsGLB stores the POSITION, NORMAL and TANGENT deltas of every morph target of glb as glTF sparse accessors over a zero base: only the vertices whose delta is longer than the tolerance are written (all of them, densely, when that is smaller), and, when opts.Quantize allows it, as KHR_mesh_quantization normalized integers. glTF has no per-target scale for normalized deltas, which decode to [-1, 1], so each attribute takes the smallest allowed type whose rounding of the kept deltas stays within the tolerance, and float otherwise. A target that moves nothing keeps its place, with no data, so mesh weights and weights animation channels, which are not touched, still line up. KHR_mesh_quantization is added to extensionsUsed and extensionsRequired when an integer type is written.
func CompressMorphTargetsGLB(glb []byte, opts MorphCompressOptions) ([]byte, MorphCompressReport, error) {
	rep := MorphCompressReport{Targets: []MorphTargetCompression{}, BytesBefore: len(glb), BytesAfter: len(glb)}
	allowed := []int{qzFloat}
	switch opts.Quantize {
	case "", MorphDeltaFloat:
	case MorphDeltaInt16:
		allowed = []int{qzShort, qzFloat}
	case MorphDeltaInt8:
		allowed = []int{qzByte, qzShort, qzFloat}
	default:
		return nil, rep, fmt.Errorf("compress morph targets: quantize must be float, int16 or int8, got %q", opts.Quantize)
	}
	for _, tol := range []float64{opts.PositionTolerance, opts.NormalTolerance} {
		if math.IsNaN(tol) || math.IsInf(tol, 0) || tol < 0 {
			return nil, rep, fmt.Errorf("compress morph targets: tolerances must be finite and >= 0, got %v", tol)
		}
	}
	q, err := qzOpen(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("compress morph targets: %w", err)
	}
	if q == nil {
		return glb, rep, nil
	}
	uses := q.targetUses()
	done := map[int]bool{}
	indexViews := map[string]int{}
	changed := false
	for mi, m := range q.meshes {
		meshName := fmt.Sprint(m["name"])
		if m["name"] == nil {
			meshName = "mesh " + strconv.Itoa(mi)
		}
		var names []string
		if ex, _ := m["extras"].(map[string]any); ex != nil {
			names = qzStrings(ex["targetNames"])
		}
		prims := qzObjects(m["primitives"])
		nt := 0
		for _, p := range prims {
			nt = max(nt, len(qzSlice(p["targets"])))
		}
		for ti := range nt {
			tc := MorphTargetCompression{Mesh: meshName, Name: "target " + strconv.Itoa(ti), Attributes: []MorphAttributeCompression{}}
			if ti < len(names) {
				tc.Name = names[ti]
			}
			for _, p := range prims {
				targets := qzObjects(p["targets"])
				if ti >= len(targets) {
					continue
				}
				t := targets[ti]
				moved := map[int]bool{}
				primVerts := 0
				for _, sem := range []string{"POSITION", "NORMAL", "TANGENT"} {
					ai, ok := qzInt(t[sem])
					if !ok {
						continue
					}
					if ai < 0 || ai >= len(q.accessors) {
						return nil, rep, fmt.Errorf("compress morph targets: %s/%s/%s: accessor %d out of range", meshName, tc.Name, sem, ai)
					}
					count, _ := qzInt(q.accessors[ai]["count"])
					primVerts = max(primVerts, count)
					if done[ai] {
						continue
					}
					done[ai] = true
					if !slices.Equal(uses[ai], []string{sem}) {
						rep.Skipped = append(rep.Skipped, fmt.Sprintf("%s/%s/%s: another attribute or target slot reads its accessor", meshName, tc.Name, sem))
						continue
					}
					vals, ok := q.vec3s(ai)
					if !ok {
						rep.Skipped = append(rep.Skipped, fmt.Sprintf("%s/%s/%s: its accessor is not VEC3 data in the binary chunk", meshName, tc.Name, sem))
						continue
					}
					tol := opts.PositionTolerance
					if sem != "POSITION" {
						tol = opts.NormalTolerance
					}
					before := q.accessorBytes(ai)
					ac, after, kept := q.writeSparseDeltas(ai, sem, vals, tol, allowed, indexViews)
					for _, v := range kept {
						moved[v] = true
					}
					tc.Attributes = append(tc.Attributes, ac)
					tc.BytesBefore += before
					tc.BytesAfter += after
					changed = true
				}
				tc.Vertices += primVerts
				tc.Moved += len(moved)
			}
			rep.Targets = append(rep.Targets, tc)
		}
	}
	if !changed {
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
		return nil, rep, fmt.Errorf("compress morph targets: %w", err)
	}
	rep.BytesAfter = len(out)
	return out, rep, nil
}

// targetUses lists, per accessor, "SEMANTIC" for each morph target attribute reading it and "" for any other use.
func (q *quantizer) targetUses() map[int][]string {
	out := map[int][]string{}
	add := func(v any, sem string) {
		if i, ok := qzInt(v); ok {
			out[i] = append(out[i], sem)
		}
	}
	for _, m := range q.meshes {
		for _, p := range qzObjects(m["primitives"]) {
			attrs, _ := p["attributes"].(map[string]any)
			for _, v := range attrs {
				add(v, "")
			}
			add(p["indices"], "")
			for _, t := range qzObjects(p["targets"]) {
				for _, sem := range qzSortedKeys(t) {
					add(t[sem], sem)
				}
			}
		}
	}
	for _, a := range qzObjects(q.doc["animations"]) {
		for _, s := range qzObjects(a["samplers"]) {
			add(s["input"], "")
			add(s["output"], "")
		}
	}
	for _, s := range qzObjects(q.doc["skins"]) {
		add(s["inverseBindMatrices"], "")
	}
	return out
}

// vec3s decodes VEC3 accessor ai of float, (normalized) 8- or 16-bit integers, a zero or buffer-view base and sparse substitutions, as the glTF loader does.
func (q *quantizer) vec3s(ai int) ([]float64, bool) {
	a := q.accessors[ai]
	if fmt.Sprint(a["type"]) != "VEC3" {
		return nil, false
	}
	ct, _ := qzInt(a["componentType"])
	cs := map[int]int{qzByte: 1, mcUnsignedByte: 1, qzShort: 2, qzUnsignedShort: 2, qzFloat: 4}[ct]
	count, okc := qzInt(a["count"])
	if cs == 0 || !okc || count < 0 {
		return nil, false
	}
	norm := a["normalized"] == true
	vals := make([]float64, 3*count)
	view := func(v any, off int, n int) ([]byte, int, bool) {
		vi, ok := qzInt(v)
		if !ok || vi < 0 || vi >= len(q.views) {
			return nil, 0, false
		}
		bv := q.views[vi]
		if b, _ := qzInt(bv["buffer"]); b != 0 {
			return nil, 0, false
		}
		vOff, _ := qzInt(bv["byteOffset"])
		vLen, _ := qzInt(bv["byteLength"])
		stride, _ := qzInt(bv["byteStride"])
		if vOff < 0 || vLen < 0 || vOff+vLen > len(q.bin) || off < 0 || off+n > vLen {
			return nil, 0, false
		}
		return q.bin[vOff+off : vOff+vLen], stride, true
	}
	elem := 3 * cs
	if vb, ok := a["bufferView"]; ok {
		off, _ := qzInt(a["byteOffset"])
		data, stride, ok := view(vb, off, 0)
		if !ok {
			return nil, false
		}
		if stride == 0 {
			stride = elem
		}
		if count > 0 && (count-1)*stride+elem > len(data) {
			return nil, false
		}
		for e := range count {
			for c := range 3 {
				vals[3*e+c] = mcDecode(data[e*stride+c*cs:], ct, norm)
			}
		}
	}
	if sp, ok := a["sparse"].(map[string]any); ok {
		n, _ := qzInt(sp["count"])
		ix, _ := sp["indices"].(map[string]any)
		vx, _ := sp["values"].(map[string]any)
		if n < 0 || n > count || ix == nil || vx == nil {
			return nil, false
		}
		ict, _ := qzInt(ix["componentType"])
		is := map[int]int{mcUnsignedByte: 1, qzUnsignedShort: 2, mcUnsignedInt: 4}[ict]
		iOff, _ := qzInt(ix["byteOffset"])
		vOff, _ := qzInt(vx["byteOffset"])
		idata, _, ok1 := view(ix["bufferView"], iOff, n*is)
		vdata, _, ok2 := view(vx["bufferView"], vOff, n*elem)
		if is == 0 || !ok1 || !ok2 {
			return nil, false
		}
		for k := range n {
			var idx int
			switch is {
			case 1:
				idx = int(idata[k])
			case 2:
				idx = int(binary.LittleEndian.Uint16(idata[2*k:]))
			default:
				idx = int(binary.LittleEndian.Uint32(idata[4*k:]))
			}
			if idx >= count {
				return nil, false
			}
			for c := range 3 {
				vals[3*idx+c] = mcDecode(vdata[k*elem+c*cs:], ct, norm)
			}
		}
	}
	for _, v := range vals {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, false
		}
	}
	return vals, true
}

// accessorBytes is the binary data accessor ai reads: its elements and any sparse indices and values.
func (q *quantizer) accessorBytes(ai int) int {
	a := q.accessors[ai]
	ct, _ := qzInt(a["componentType"])
	count, _ := qzInt(a["count"])
	elem := 3 * mcSize(ct)
	n := 0
	if _, ok := a["bufferView"]; ok {
		n += count * elem
	}
	if sp, ok := a["sparse"].(map[string]any); ok {
		sc, _ := qzInt(sp["count"])
		ix, _ := sp["indices"].(map[string]any)
		ict, _ := qzInt(ix["componentType"])
		n += sc * (map[int]int{mcUnsignedByte: 1, qzUnsignedShort: 2, mcUnsignedInt: 4}[ict] + elem)
	}
	return n
}

// writeSparseDeltas rewrites accessor ai as a sparse accessor over a zero base holding the deltas longer than tol, in the first of allowed whose rounding stays within tol, and returns what it wrote, the bytes it takes (an index view shared with an earlier accessor counts once) and the kept vertices.
func (q *quantizer) writeSparseDeltas(ai int, sem string, vals []float64, tol float64, allowed []int, indexViews map[string]int) (MorphAttributeCompression, int, []int) {
	count := len(vals) / 3
	var kept []int
	maxDropped := 0.0
	for v := range count {
		l := math.Sqrt(vals[3*v]*vals[3*v] + vals[3*v+1]*vals[3*v+1] + vals[3*v+2]*vals[3*v+2])
		if l > tol {
			kept = append(kept, v)
		} else {
			maxDropped = max(maxDropped, l)
		}
	}
	ct, qerr := qzFloat, 0.0
	for _, cand := range allowed {
		if e, ok := mcQuantizeError(vals, kept, cand); ok && (cand == qzFloat || e <= tol) {
			ct, qerr = cand, e
			break
		}
	}
	ac := MorphAttributeCompression{Semantic: sem, Kept: len(kept), Type: mcTypeName(ct), MaxError: max(maxDropped, qerr)}

	a := q.accessors[ai]
	delete(a, "bufferView")
	delete(a, "byteOffset")
	delete(a, "sparse")
	delete(a, "min")
	delete(a, "max")
	a["componentType"] = ct
	if ct == qzFloat {
		delete(a, "normalized")
	} else {
		a["normalized"] = true
		q.needExt = true
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	if len(kept) < count {
		lo, hi = [3]float64{}, [3]float64{}
	}
	ict, is := qzUnsignedShort, 2
	if len(kept) > 0 {
		switch last := kept[len(kept)-1]; {
		case last <= math.MaxUint8:
			ict, is = mcUnsignedByte, 1
		case last > math.MaxUint16:
			ict, is = mcUnsignedInt, 4
		}
	}
	// A target moving most vertices is smaller dense, each element padded to 4 bytes as vertex attributes are; dense data stores every vertex, so its error is the rounding alone.
	stride := (3*mcSize(ct) + 3) &^ 3
	written := 0
	switch {
	case len(kept)*(is+3*mcSize(ct)) >= count*stride:
		all := make([]int, count)
		for v := range all {
			all[v] = v
		}
		e, _ := mcQuantizeError(vals, all, ct)
		ac.MaxError, ac.Dense = e, true
		data := make([]byte, 0, count*stride)
		lo, hi = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for v := range count {
			for c := range 3 {
				raw := mcEncode(vals[3*v+c], ct)
				data = mcAppend(data, raw, ct)
				lo[c], hi[c] = min(lo[c], raw), max(hi[c], raw)
			}
			for range stride - 3*mcSize(ct) {
				data = append(data, 0)
			}
		}
		view := map[string]any{"buffer": 0, "byteLength": len(data), "target": qzArrayBuffer}
		if stride != 3*mcSize(ct) {
			view["byteStride"] = stride
		}
		q.views = append(q.views, view)
		q.newData[len(q.views)-1] = data
		a["bufferView"] = len(q.views) - 1
		written = len(data)
	case len(kept) > 0:
		idx := make([]byte, 0, len(kept)*is)
		values := make([]byte, 0, len(kept)*3*mcSize(ct))
		for _, v := range kept {
			switch is {
			case 1:
				idx = append(idx, byte(v))
			case 2:
				idx = binary.LittleEndian.AppendUint16(idx, uint16(v))
			default:
				idx = binary.LittleEndian.AppendUint32(idx, uint32(v))
			}
			for c := range 3 {
				raw := mcEncode(vals[3*v+c], ct)
				values = mcAppend(values, raw, ct)
				lo[c], hi[c] = min(lo[c], raw), max(hi[c], raw)
			}
		}
		key := strconv.Itoa(ict) + ":" + string(idx)
		iv, shared := indexViews[key]
		if !shared {
			q.views = append(q.views, map[string]any{"buffer": 0, "byteLength": len(idx)})
			iv = len(q.views) - 1
			q.newData[iv] = idx
			indexViews[key] = iv
			written += len(idx)
		}
		q.views = append(q.views, map[string]any{"buffer": 0, "byteLength": len(values)})
		q.newData[len(q.views)-1] = values
		written += len(values)
		a["sparse"] = map[string]any{
			"count":   len(kept),
			"indices": map[string]any{"bufferView": iv, "componentType": ict},
			"values":  map[string]any{"bufferView": len(q.views) - 1},
		}
	}
	// glTF requires bounds on POSITION accessors, morph targets included; integer types keep them in stored units, as QuantizeGLB does.
	if sem == "POSITION" {
		if ct == qzFloat {
			a["min"], a["max"] = mcFloat32s(lo), mcFloat32s(hi)
		} else {
			a["min"], a["max"] = mcInts(lo), mcInts(hi)
		}
	}
	return ac, written, kept
}

// mcQuantizeError is the longest rounding error of the kept deltas stored as component type ct, or ok false when a component is outside its range.
func mcQuantizeError(vals []float64, kept []int, ct int) (float64, bool) {
	worst := 0.0
	for _, v := range kept {
		s := 0.0
		for c := range 3 {
			x := vals[3*v+c]
			if ct != qzFloat && math.Abs(x) > 1 {
				return 0, false
			}
			d := mcDequant(mcEncode(x, ct), ct) - x
			s += d * d
		}
		worst = max(worst, math.Sqrt(s))
	}
	return worst, true
}

// mcEncode stores x as component type ct: a float32 value, or a normalized signed integer.
func mcEncode(x float64, ct int) float64 {
	switch ct {
	case qzShort:
		return float64(qzRound(x*32767, -32767, 32767))
	case qzByte:
		return float64(qzRound(x*127, -127, 127))
	}
	return float64(float32(x))
}

// mcDequant decodes a value mcEncode stored, with the float32 arithmetic of the loader.
func mcDequant(raw float64, ct int) float64 {
	switch ct {
	case qzShort:
		return float64(max(float32(raw)/32767, -1))
	case qzByte:
		return float64(max(float32(raw)/127, -1))
	}
	return raw
}

func mcAppend(b []byte, raw float64, ct int) []byte {
	switch ct {
	case qzShort:
		return binary.LittleEndian.AppendUint16(b, uint16(int16(raw)))
	case qzByte:
		return append(b, byte(int8(raw)))
	}
	return binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(raw)))
}

// mcDecode reads one component of type ct as the glTF loader does.
func mcDecode(b []byte, ct int, norm bool) float64 {
	var v float32
	switch ct {
	case qzFloat:
		return float64(math.Float32frombits(binary.LittleEndian.Uint32(b)))
	case qzByte:
		v = float32(int8(b[0]))
		if norm {
			v = max(v/127, -1)
		}
	case mcUnsignedByte:
		v = float32(b[0])
		if norm {
			v /= 255
		}
	case qzShort:
		v = float32(int16(binary.LittleEndian.Uint16(b)))
		if norm {
			v = max(v/32767, -1)
		}
	case qzUnsignedShort:
		v = float32(binary.LittleEndian.Uint16(b))
		if norm {
			v /= 65535
		}
	}
	return float64(v)
}

func mcSize(ct int) int {
	switch ct {
	case qzByte, mcUnsignedByte:
		return 1
	case qzShort, qzUnsignedShort:
		return 2
	}
	return 4
}

func mcTypeName(ct int) string {
	switch ct {
	case qzShort:
		return MorphDeltaInt16
	case qzByte:
		return MorphDeltaInt8
	}
	return MorphDeltaFloat
}

func mcFloat32s(v [3]float64) []float32 {
	return []float32{float32(v[0]), float32(v[1]), float32(v[2])}
}

func mcInts(v [3]float64) []int {
	return []int{int(v[0]), int(v[1]), int(v[2])}
}
