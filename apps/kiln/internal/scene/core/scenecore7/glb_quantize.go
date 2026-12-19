package scenecore7

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
)

// pack compacts the binary chunk and writes the document back as a .glb.
func (q *Quantizer) Pack() ([]byte, error) {
	newBin, err := q.compact()
	if err != nil {
		return nil, err
	}
	q.Buffer["byteLength"] = len(newBin)
	js, err := json.Marshal(q.Doc)
	if err != nil {
		return nil, fmt.Errorf("quantize glb: %w", err)
	}
	return scenecore1.PackGLB(js, newBin), nil
}

type Quantizer struct {
	Doc       map[string]any `json:"-" yaml:"-" xml:"-"`
	Bin       []byte         `json:"-" yaml:"-" xml:"-"`
	Buffer    map[string]any
	Nodes     []map[string]any `json:"-" yaml:"-" xml:"-"`
	Meshes    []map[string]any `json:"-" yaml:"-" xml:"-"`
	Accessors []map[string]any
	Views     []map[string]any `json:"-" yaml:"-" xml:"-"`
	// newData holds the bytes of the buffer views appended for rewritten accessors, by view index.
	NewData map[int][]byte `json:"-" yaml:"-" xml:"-"`
	// uses lists, per accessor, the attribute semantic and mesh of each primitive use, or "" for any other use.
	Uses    map[int][]scenecore2.QzUse `json:"-" yaml:"-" xml:"-"`
	NeedExt bool
}

func (q *Quantizer) CollectUses() {
	q.Uses = map[int][]scenecore2.QzUse{}
	add := func(v any, u scenecore2.QzUse) {
		if i, ok := scenecore2.QzInt(v); ok {
			q.Uses[i] = append(q.Uses[i], u)
		}
	}
	for mi, m := range q.Meshes {
		for _, p := range scenecore4.QzObjects(m["primitives"]) {
			attrs, _ := p["attributes"].(map[string]any)
			for sem, v := range attrs {
				add(v, scenecore2.QzUse{Semantic: sem, Mesh: mi})
			}
			add(p["indices"], scenecore2.QzUse{Mesh: mi})
			for _, t := range scenecore4.QzObjects(p["targets"]) {
				for _, v := range t {
					add(v, scenecore2.QzUse{Mesh: mi})
				}
			}
		}
	}
	for _, a := range scenecore4.QzObjects(q.Doc["animations"]) {
		for _, s := range scenecore4.QzObjects(a["samplers"]) {
			add(s["input"], scenecore2.QzUse{Mesh: -1})
			add(s["output"], scenecore2.QzUse{Mesh: -1})
		}
	}
	for _, s := range scenecore4.QzObjects(q.Doc["skins"]) {
		add(s["inverseBindMatrices"], scenecore2.QzUse{Mesh: -1})
	}
}

// onlyUsedAs reports whether every use of accessor ai is an attribute whose semantic starts with prefix, and, when mesh >= 0, sits in that mesh.
func (q *Quantizer) onlyUsedAs(ai int, prefix string, mesh int) bool {
	us := q.Uses[ai]
	if len(us) == 0 {
		return false
	}
	for _, u := range us {
		if !strings.HasPrefix(u.Semantic, prefix) || (mesh >= 0 && u.Mesh != mesh) {
			return false
		}
	}
	return true
}

// floats returns the components of a float accessor without sparse data and its component count, or ok false.
func (q *Quantizer) Floats(ai int) (vals []float64, comps int, ok bool) {
	if ai < 0 || ai >= len(q.Accessors) {
		return nil, 0, false
	}
	a := q.Accessors[ai]
	if ct, _ := scenecore2.QzInt(a["componentType"]); ct != scenecore2.QzFloat || a["sparse"] != nil || a["normalized"] == true {
		return nil, 0, false
	}
	comps = map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}[fmt.Sprint(a["type"])]
	vi, okv := scenecore2.QzInt(a["bufferView"])
	count, okc := scenecore2.QzInt(a["count"])
	if comps == 0 || !okv || !okc || vi < 0 || vi >= len(q.Views) {
		return nil, 0, false
	}
	v := q.Views[vi]
	if b, _ := scenecore2.QzInt(v["buffer"]); b != 0 {
		return nil, 0, false
	}
	vOff, _ := scenecore2.QzInt(v["byteOffset"])
	aOff, _ := scenecore2.QzInt(a["byteOffset"])
	stride, _ := scenecore2.QzInt(v["byteStride"])
	if stride == 0 {
		stride = 4 * comps
	}
	vals = make([]float64, 0, count*comps)
	for e := range count {
		base := vOff + aOff + e*stride
		if base < 0 || base+4*comps > len(q.Bin) {
			return nil, 0, false
		}
		for c := range comps {
			f := float64(math.Float32frombits(binary.LittleEndian.Uint32(q.Bin[base+4*c:])))
			if math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, 0, false
			}
			vals = append(vals, f)
		}
	}
	return vals, comps, true
}

// replace points accessor ai at a new buffer view holding data, elements stride bytes apart, as normalized integers of componentType.
func (q *Quantizer) replace(ai int, data []byte, componentType, stride int) {
	view := map[string]any{"buffer": 0, "byteLength": len(data), "target": scenecore2.QzArrayBuffer}
	if size := q.elementSize(ai, componentType); stride != size {
		view["byteStride"] = stride
	}
	q.Views = append(q.Views, view)
	q.NewData[len(q.Views)-1] = data
	a := q.Accessors[ai]
	a["bufferView"] = len(q.Views) - 1
	delete(a, "byteOffset")
	delete(a, "min")
	delete(a, "max")
	a["componentType"] = componentType
	a["normalized"] = true
}

func (q *Quantizer) elementSize(ai, componentType int) int {
	comps := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}[fmt.Sprint(q.Accessors[ai]["type"])]
	if componentType == scenecore2.QzByte {
		return comps
	}
	return 2 * comps
}

func (q *Quantizer) QuantizeAttributes(rep *scenecore2.QuantizeReport) {
	done := map[int]bool{}
	for _, m := range q.Meshes {
		for _, p := range scenecore4.QzObjects(m["primitives"]) {
			attrs, _ := p["attributes"].(map[string]any)
			for _, sem := range scenecore2.QzSortedKeys(attrs) {
				ai, ok := scenecore2.QzInt(attrs[sem])
				if !ok || done[ai] {
					continue
				}
				done[ai] = true
				switch {
				case sem == "NORMAL" && q.onlyUsedAs(ai, "NORMAL", -1):
					if vals, comps, ok := q.Floats(ai); ok && comps == 3 {
						q.replace(ai, scenecore4.QzPackUnitBytes(vals, 3), scenecore2.QzByte, 4)
						q.NeedExt = true
						rep.Normals++
					}
				case sem == "TANGENT" && q.onlyUsedAs(ai, "TANGENT", -1):
					if vals, comps, ok := q.Floats(ai); ok && comps == 4 {
						q.replace(ai, scenecore4.QzPackUnitBytes(vals, 4), scenecore2.QzByte, 4)
						q.NeedExt = true
						rep.Tangents++
					}
				case strings.HasPrefix(sem, "TEXCOORD_") && q.onlyUsedAs(ai, "TEXCOORD_", -1):
					vals, comps, ok := q.Floats(ai)
					if !ok || comps != 2 {
						continue
					}
					lo, hi := slices.Min(vals), slices.Max(vals)
					switch {
					case lo >= 0 && hi <= 1:
						q.replace(ai, scenecore4.QzPackUnorm16(vals, 2, 2), scenecore2.QzUnsignedShort, 4)
					case lo >= -1 && hi <= 1:
						q.replace(ai, scenecore4.QzPackSnorm16(vals, 2, 2), scenecore2.QzShort, 4)
						q.NeedExt = true
					default:
						rep.FloatTexCoords++
						continue
					}
					rep.TexCoords++
				case strings.HasPrefix(sem, "COLOR_") && q.onlyUsedAs(ai, "COLOR_", -1):
					if vals, comps, ok := q.Floats(ai); ok && (comps == 3 || comps == 4) {
						padded := 4
						q.replace(ai, scenecore4.QzPackUnorm16(vals, comps, padded), scenecore2.QzUnsignedShort, 2*padded)
						rep.Colors++
					}
				}
			}
		}
	}
}

// quantizeMorphDeltas rewrites the float morph target deltas only their target slot reads, positions as normalized int16 and normals and tangents as normalized int8, when every component lies in [-1, 1].
func (q *Quantizer) QuantizeMorphDeltas(rep *scenecore2.QuantizeReport) {
	uses := q.TargetUses()
	for _, m := range q.Meshes {
		for _, p := range scenecore4.QzObjects(m["primitives"]) {
			for _, t := range scenecore4.QzObjects(p["targets"]) {
				for _, sem := range []string{"POSITION", "NORMAL", "TANGENT"} {
					ai, ok := scenecore2.QzInt(t[sem])
					if !ok || !slices.Equal(uses[ai], []string{sem}) {
						continue
					}
					vals, comps, ok := q.Floats(ai)
					if !ok || comps != 3 || slices.ContainsFunc(vals, func(v float64) bool { return math.Abs(v) > 1 }) {
						continue
					}
					ct, stride := scenecore2.QzByte, 4
					if sem == "POSITION" {
						ct, stride = scenecore2.QzShort, 8
					}
					data := make([]byte, 0, len(vals)/3*stride)
					lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
					hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
					for i := 0; i+2 < len(vals); i += 3 {
						for c := range 3 {
							raw := scenecore4.McEncode(vals[i+c], ct)
							lo[c], hi[c] = min(lo[c], raw), max(hi[c], raw)
							data = scenecore4.McAppend(data, raw, ct)
						}
						for range stride - 3*scenecore4.McSize(ct) {
							data = append(data, 0)
						}
					}
					q.replace(ai, data, ct, stride)
					if sem == "POSITION" && len(vals) > 0 {
						q.Accessors[ai]["min"], q.Accessors[ai]["max"] = scenecore2.McInts(lo), scenecore2.McInts(hi)
					}
					q.NeedExt = true
					rep.MorphDeltas++
				}
			}
		}
	}
}

// quantizePositions rewrites the positions of each mesh whose every drawing node can fold the dequantization into its transform.
func (q *Quantizer) QuantizePositions(rep *scenecore2.QuantizeReport) {
	meshNodes := map[int][]int{}
	for ni, n := range q.Nodes {
		if mi, ok := scenecore2.QzInt(n["mesh"]); ok {
			meshNodes[mi] = append(meshNodes[mi], ni)
		}
	}
	joint := map[int]bool{}
	for _, s := range scenecore4.QzObjects(q.Doc["skins"]) {
		for _, j := range scenecore2.QzSlice(s["joints"]) {
			if i, ok := scenecore2.QzInt(j); ok {
				joint[i] = true
			}
		}
	}
	animated := map[int]bool{}
	for _, a := range scenecore4.QzObjects(q.Doc["animations"]) {
		for _, c := range scenecore4.QzObjects(a["channels"]) {
			t, _ := c["target"].(map[string]any)
			if t == nil {
				continue
			}
			if ni, ok := scenecore2.QzInt(t["node"]); ok && t["path"] != "weights" {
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
	for mi, m := range q.Meshes {
		name := fmt.Sprint(m["name"])
		if m["name"] == nil {
			name = "mesh " + strconv.Itoa(mi)
		}
		reason := q.positionBlocker(mi, meshNodes[mi], joint, animated)
		var accs []int
		var vals [][]float64
		if reason == "" {
			for _, p := range scenecore4.QzObjects(m["primitives"]) {
				attrs, _ := p["attributes"].(map[string]any)
				ai, ok := scenecore2.QzInt(attrs["POSITION"])
				if !ok {
					continue
				}
				if slices.Contains(accs, ai) {
					continue
				}
				v, comps, ok := q.Floats(ai)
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
					iv := scenecore2.QzRound((vals[k][i+c]-center[c])/scale*32767, -32767, 32767)
					qlo[c], qhi[c] = min(qlo[c], iv), max(qhi[c], iv)
					data = binary.LittleEndian.AppendUint16(data, uint16(int16(iv)))
				}
				data = append(data, 0, 0)
			}
			q.replace(ai, data, scenecore2.QzShort, 8)
			q.Accessors[ai]["min"] = qlo[:]
			q.Accessors[ai]["max"] = qhi[:]
			rep.Positions++
		}
		for _, ni := range meshNodes[mi] {
			q.foldDequantization(q.Nodes[ni], center, scale)
		}
		q.NeedExt = true
	}
}

// positionBlocker says why the nodes drawing mesh mi cannot dequantize its positions, or "" when they all can.
func (q *Quantizer) positionBlocker(mi int, nodes []int, joint, animated map[int]bool) string {
	for _, p := range scenecore4.QzObjects(q.Meshes[mi]["primitives"]) {
		if len(scenecore2.QzSlice(p["targets"])) > 0 {
			return "it has morph targets"
		}
	}
	if len(nodes) == 0 {
		return "no node draws it"
	}
	for _, ni := range nodes {
		n := q.Nodes[ni]
		node := fmt.Sprint(n["name"])
		if n["name"] == nil {
			node = "node " + strconv.Itoa(ni)
		}
		switch {
		case n["skin"] != nil:
			return node + " skins it"
		case len(scenecore2.QzSlice(n["children"])) > 0:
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
func (q *Quantizer) foldDequantization(n map[string]any, center [3]float64, s float64) {
	if m := scenecore2.QzSlice(n["matrix"]); len(m) == 16 {
		var mm [16]float64
		for i, v := range m {
			mm[i], _ = scenecore2.QzNum(v)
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
	t := scenecore4.QzVec(n["translation"], [3]float64{})
	sc := scenecore4.QzVec(n["scale"], [3]float64{1, 1, 1})
	r := [4]float64{0, 0, 0, 1}
	if rs := scenecore2.QzSlice(n["rotation"]); len(rs) == 4 {
		for i, v := range rs {
			r[i], _ = scenecore2.QzNum(v)
		}
	}
	off := scenecore2.QzRotate(r, [3]float64{sc[0] * center[0], sc[1] * center[1], sc[2] * center[2]})
	n["translation"] = []float64{t[0] + off[0], t[1] + off[1], t[2] + off[2]}
	n["scale"] = []float64{sc[0] * s, sc[1] * s, sc[2] * s}
}

// compact rebuilds the binary chunk from the buffer views still referenced, dropping the float data rewritten accessors left behind, and renumbers the references.
func (q *Quantizer) compact() ([]byte, error) {
	live := map[int]bool{}
	scenecore4.QzWalkViews(q.Doc, func(i int) int { live[i] = true; return i })
	remap := map[int]int{}
	var bin []byte
	var views []map[string]any
	for i, v := range q.Views {
		if !live[i] {
			continue
		}
		data, ok := q.NewData[i]
		if !ok {
			off, _ := scenecore2.QzInt(v["byteOffset"])
			n, _ := scenecore2.QzInt(v["byteLength"])
			if off < 0 || n < 0 || off+n > len(q.Bin) {
				return nil, fmt.Errorf("quantize glb: buffer view %d is outside the binary chunk", i)
			}
			data = q.Bin[off : off+n]
		}
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		v["byteOffset"] = len(bin)
		bin = append(bin, data...)
		remap[i] = len(views)
		views = append(views, v)
	}
	scenecore4.QzWalkViews(q.Doc, func(i int) int { return remap[i] })
	q.Doc["bufferViews"] = views
	q.Doc["accessors"] = q.Accessors
	return bin, nil
}
