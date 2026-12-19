package scenecore7

import (
	"encoding/binary"
	"fmt"
	"math"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// targetUses lists, per accessor, "SEMANTIC" for each morph target attribute reading it and "" for any other use.
func (q *Quantizer) TargetUses() map[int][]string {
	out := map[int][]string{}
	add := func(v any, sem string) {
		if i, ok := scenecore2.QzInt(v); ok {
			out[i] = append(out[i], sem)
		}
	}
	for _, m := range q.Meshes {
		for _, p := range scenecore4.QzObjects(m["primitives"]) {
			attrs, _ := p["attributes"].(map[string]any)
			for _, v := range attrs {
				add(v, "")
			}
			add(p["indices"], "")
			for _, t := range scenecore4.QzObjects(p["targets"]) {
				for _, sem := range scenecore2.QzSortedKeys(t) {
					add(t[sem], sem)
				}
			}
		}
	}
	for _, a := range scenecore4.QzObjects(q.Doc["animations"]) {
		for _, s := range scenecore4.QzObjects(a["samplers"]) {
			add(s["input"], "")
			add(s["output"], "")
		}
	}
	for _, s := range scenecore4.QzObjects(q.Doc["skins"]) {
		add(s["inverseBindMatrices"], "")
	}
	return out
}

// vec3s decodes VEC3 accessor ai of float, (normalized) 8- or 16-bit integers, a zero or buffer-view base and sparse substitutions, as the glTF loader does.
func (q *Quantizer) Vec3s(ai int) ([]float64, bool) {
	a := q.Accessors[ai]
	if fmt.Sprint(a["type"]) != "VEC3" {
		return nil, false
	}
	ct, _ := scenecore2.QzInt(a["componentType"])
	cs := map[int]int{scenecore2.QzByte: 1, scenecore2.McUnsignedByte: 1, scenecore2.QzShort: 2, scenecore2.QzUnsignedShort: 2, scenecore2.QzFloat: 4}[ct]
	count, okc := scenecore2.QzInt(a["count"])
	if cs == 0 || !okc || count < 0 {
		return nil, false
	}
	norm := a["normalized"] == true
	vals := make([]float64, 3*count)
	view := func(v any, off int, n int) ([]byte, int, bool) {
		vi, ok := scenecore2.QzInt(v)
		if !ok || vi < 0 || vi >= len(q.Views) {
			return nil, 0, false
		}
		bv := q.Views[vi]
		if b, _ := scenecore2.QzInt(bv["buffer"]); b != 0 {
			return nil, 0, false
		}
		vOff, _ := scenecore2.QzInt(bv["byteOffset"])
		vLen, _ := scenecore2.QzInt(bv["byteLength"])
		stride, _ := scenecore2.QzInt(bv["byteStride"])
		if vOff < 0 || vLen < 0 || vOff+vLen > len(q.Bin) || off < 0 || off+n > vLen {
			return nil, 0, false
		}
		return q.Bin[vOff+off : vOff+vLen], stride, true
	}
	elem := 3 * cs
	if vb, ok := a["bufferView"]; ok {
		off, _ := scenecore2.QzInt(a["byteOffset"])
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
				vals[3*e+c] = scenecore4.McDecode(data[e*stride+c*cs:], ct, norm)
			}
		}
	}
	if sp, ok := a["sparse"].(map[string]any); ok {
		n, _ := scenecore2.QzInt(sp["count"])
		ix, _ := sp["indices"].(map[string]any)
		vx, _ := sp["values"].(map[string]any)
		if n < 0 || n > count || ix == nil || vx == nil {
			return nil, false
		}
		ict, _ := scenecore2.QzInt(ix["componentType"])
		is := map[int]int{scenecore2.McUnsignedByte: 1, scenecore2.QzUnsignedShort: 2, scenecore2.McUnsignedInt: 4}[ict]
		iOff, _ := scenecore2.QzInt(ix["byteOffset"])
		vOff, _ := scenecore2.QzInt(vx["byteOffset"])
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
				vals[3*idx+c] = scenecore4.McDecode(vdata[k*elem+c*cs:], ct, norm)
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
func (q *Quantizer) AccessorBytes(ai int) int {
	a := q.Accessors[ai]
	ct, _ := scenecore2.QzInt(a["componentType"])
	count, _ := scenecore2.QzInt(a["count"])
	elem := 3 * scenecore4.McSize(ct)
	n := 0
	if _, ok := a["bufferView"]; ok {
		n += count * elem
	}
	if sp, ok := a["sparse"].(map[string]any); ok {
		sc, _ := scenecore2.QzInt(sp["count"])
		ix, _ := sp["indices"].(map[string]any)
		ict, _ := scenecore2.QzInt(ix["componentType"])
		n += sc * (map[int]int{scenecore2.McUnsignedByte: 1, scenecore2.QzUnsignedShort: 2, scenecore2.McUnsignedInt: 4}[ict] + elem)
	}
	return n
}

// writeSparseDeltas rewrites accessor ai as a sparse accessor over a zero base holding the deltas longer than tol, in the first of allowed whose rounding stays within tol, and returns what it wrote, the bytes it takes (an index view shared with an earlier accessor counts once) and the kept vertices.
func (q *Quantizer) WriteSparseDeltas(ai int, sem string, vals []float64, tol float64, allowed []int, indexViews map[string]int) (scenecore2.MorphAttributeCompression, int, []int) {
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
	ct, qerr := scenecore2.QzFloat, 0.0
	for _, cand := range allowed {
		if e, ok := scenecore6.McQuantizeError(vals, kept, cand); ok && (cand == scenecore2.QzFloat || e <= tol) {
			ct, qerr = cand, e
			break
		}
	}
	ac := scenecore2.MorphAttributeCompression{Semantic: sem, Kept: len(kept), Type: scenecore4.McTypeName(ct), MaxError: max(maxDropped, qerr)}

	a := q.Accessors[ai]
	delete(a, "bufferView")
	delete(a, "byteOffset")
	delete(a, "sparse")
	delete(a, "min")
	delete(a, "max")
	a["componentType"] = ct
	if ct == scenecore2.QzFloat {
		delete(a, "normalized")
	} else {
		a["normalized"] = true
		q.NeedExt = true
	}
	lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
	hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	if len(kept) < count {
		lo, hi = [3]float64{}, [3]float64{}
	}
	ict, is := scenecore2.QzUnsignedShort, 2
	if len(kept) > 0 {
		switch last := kept[len(kept)-1]; {
		case last <= math.MaxUint8:
			ict, is = scenecore2.McUnsignedByte, 1
		case last > math.MaxUint16:
			ict, is = scenecore2.McUnsignedInt, 4
		}
	}
	// A target moving most vertices is smaller dense, each element padded to 4 bytes as vertex attributes are; dense data stores every vertex, so its error is the rounding alone.
	stride := (3*scenecore4.McSize(ct) + 3) &^ 3
	written := 0
	switch {
	case len(kept)*(is+3*scenecore4.McSize(ct)) >= count*stride:
		all := make([]int, count)
		for v := range all {
			all[v] = v
		}
		e, _ := scenecore6.McQuantizeError(vals, all, ct)
		ac.MaxError, ac.Dense = e, true
		data := make([]byte, 0, count*stride)
		lo, hi = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for v := range count {
			for c := range 3 {
				raw := scenecore4.McEncode(vals[3*v+c], ct)
				data = scenecore4.McAppend(data, raw, ct)
				lo[c], hi[c] = min(lo[c], raw), max(hi[c], raw)
			}
			for range stride - 3*scenecore4.McSize(ct) {
				data = append(data, 0)
			}
		}
		view := map[string]any{"buffer": 0, "byteLength": len(data), "target": scenecore2.QzArrayBuffer}
		if stride != 3*scenecore4.McSize(ct) {
			view["byteStride"] = stride
		}
		q.Views = append(q.Views, view)
		q.NewData[len(q.Views)-1] = data
		a["bufferView"] = len(q.Views) - 1
		written = len(data)
	case len(kept) > 0:
		idx := make([]byte, 0, len(kept)*is)
		values := make([]byte, 0, len(kept)*3*scenecore4.McSize(ct))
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
				raw := scenecore4.McEncode(vals[3*v+c], ct)
				values = scenecore4.McAppend(values, raw, ct)
				lo[c], hi[c] = min(lo[c], raw), max(hi[c], raw)
			}
		}
		key := strconv.Itoa(ict) + ":" + string(idx)
		iv, shared := indexViews[key]
		if !shared {
			q.Views = append(q.Views, map[string]any{"buffer": 0, "byteLength": len(idx)})
			iv = len(q.Views) - 1
			q.NewData[iv] = idx
			indexViews[key] = iv
			written += len(idx)
		}
		q.Views = append(q.Views, map[string]any{"buffer": 0, "byteLength": len(values)})
		q.NewData[len(q.Views)-1] = values
		written += len(values)
		a["sparse"] = map[string]any{
			"count":   len(kept),
			"indices": map[string]any{"bufferView": iv, "componentType": ict},
			"values":  map[string]any{"bufferView": len(q.Views) - 1},
		}
	}
	// glTF requires bounds on POSITION accessors, morph targets included; integer types keep them in stored units, as QuantizeGLB does.
	if sem == "POSITION" {
		if ct == scenecore2.QzFloat {
			a["min"], a["max"] = scenecore2.McFloat32s(lo), scenecore2.McFloat32s(hi)
		} else {
			a["min"], a["max"] = scenecore2.McInts(lo), scenecore2.McInts(hi)
		}
	}
	return ac, written, kept
}
