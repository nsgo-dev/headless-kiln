package partnodes

import (
	"cmp"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
)

// file is a .glb whose document is decoded as far as it is changed.
type file struct {
	doc    map[string]json.RawMessage
	bin    []byte
	nodes  []node
	scenes []scene
}

type node struct {
	Name        string          `json:"name,omitempty"`
	Mesh        *int            `json:"mesh,omitempty"`
	Skin        *int            `json:"skin,omitempty"`
	Camera      *int            `json:"camera,omitempty"`
	Children    []int           `json:"children,omitempty"`
	Matrix      []float32       `json:"matrix,omitempty"`
	Translation []float32       `json:"translation,omitempty"`
	Rotation    []float32       `json:"rotation,omitempty"`
	Scale       []float32       `json:"scale,omitempty"`
	Weights     []float32       `json:"weights,omitempty"`
	Extensions  json.RawMessage `json:"extensions,omitempty"`
	Extras      json.RawMessage `json:"extras,omitempty"`
}

type scene struct {
	Name       string          `json:"name,omitempty"`
	Nodes      []int           `json:"nodes,omitempty"`
	Extensions json.RawMessage `json:"extensions,omitempty"`
	Extras     json.RawMessage `json:"extras,omitempty"`
}

type mesh struct {
	Name       string          `json:"name,omitempty"`
	Primitives []primitive     `json:"primitives"`
	Weights    json.RawMessage `json:"weights,omitempty"`
	Extensions json.RawMessage `json:"extensions,omitempty"`
	Extras     json.RawMessage `json:"extras,omitempty"`
}

type primitive struct {
	Attributes map[string]int  `json:"attributes"`
	Indices    *int            `json:"indices,omitempty"`
	Material   *int            `json:"material,omitempty"`
	Mode       *int            `json:"mode,omitempty"`
	Targets    json.RawMessage `json:"targets,omitempty"`
	Extensions json.RawMessage `json:"extensions,omitempty"`
	Extras     json.RawMessage `json:"extras,omitempty"`
}

type accessor struct {
	BufferView    *int            `json:"bufferView,omitempty"`
	ByteOffset    int             `json:"byteOffset,omitempty"`
	ComponentType int             `json:"componentType"`
	Normalized    bool            `json:"normalized,omitempty"`
	Count         int             `json:"count"`
	Type          string          `json:"type"`
	Min           []float32       `json:"min,omitempty"`
	Max           []float32       `json:"max,omitempty"`
	Sparse        json.RawMessage `json:"sparse,omitempty"`
}

type view struct {
	Buffer     int             `json:"buffer"`
	ByteOffset int             `json:"byteOffset,omitempty"`
	ByteLength int             `json:"byteLength"`
	ByteStride int             `json:"byteStride,omitempty"`
	Target     int             `json:"target,omitempty"`
	Extensions json.RawMessage `json:"extensions,omitempty"`
}

const (
	typeFloat  = 5126
	typeUint32 = 5125
	typeUint16 = 5123
	typeUint8  = 5121

	targetVertices = 34962
	targetIndices  = 34963
)

func open(glb []byte) (*file, error) {
	le := binary.LittleEndian
	if len(glb) < 20 || string(glb[:4]) != "glTF" {
		return nil, errors.New("not a binary glTF file")
	}
	n := int(le.Uint32(glb[12:]))
	if n < 0 || 20+n > len(glb) {
		return nil, errors.New("the glTF document is cut off")
	}
	f := &file{}
	if err := json.Unmarshal(glb[20:20+n], &f.doc); err != nil {
		return nil, fmt.Errorf("reading the glTF document: %w", err)
	}
	if rest := glb[20+n:]; len(rest) >= 8 {
		f.bin = rest[8:min(len(rest), 8+int(le.Uint32(rest)))]
	}
	if err := f.get("nodes", &f.nodes); err != nil {
		return nil, err
	}
	return f, f.get("scenes", &f.scenes)
}

func (f *file) get(key string, to any) error {
	if f.doc[key] == nil {
		return nil
	}
	if err := json.Unmarshal(f.doc[key], to); err != nil {
		return fmt.Errorf("reading the %s of the glTF document: %w", key, err)
	}
	return nil
}

// set writes v under key, or takes the key away when there is nothing.
func (f *file) set(key string, v any, n int) error {
	if n == 0 {
		delete(f.doc, key)
		return nil
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f.doc[key] = raw
	return nil
}

func (f *file) bytes() ([]byte, error) {
	if err := errors.Join(f.set("nodes", f.nodes, len(f.nodes)), f.set("scenes", f.scenes, len(f.scenes))); err != nil {
		return nil, err
	}
	if len(f.bin) > 0 {
		if err := f.set("buffers", []map[string]int{{"byteLength": len(f.bin)}}, 1); err != nil {
			return nil, err
		}
	}
	doc, err := json.Marshal(f.doc)
	if err != nil {
		return nil, err
	}
	for len(doc)%4 != 0 {
		doc = append(doc, ' ')
	}
	bin := f.bin
	for len(bin)%4 != 0 {
		bin = append(bin[:len(bin):len(bin)], 0)
	}
	le := binary.LittleEndian
	size := 20 + len(doc)
	if len(bin) > 0 {
		size += 8 + len(bin)
	}
	out := make([]byte, 0, size)
	out = append(out, "glTF"...)
	out = le.AppendUint32(out, 2)
	out = le.AppendUint32(out, uint32(size))
	out = le.AppendUint32(out, uint32(len(doc)))
	out = append(append(out, "JSON"...), doc...)
	if len(bin) > 0 {
		out = le.AppendUint32(out, uint32(len(bin)))
		out = append(append(out, "BIN\x00"...), bin...)
	}
	return out, nil
}

func components(typ string) int {
	return map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4, "MAT2": 4, "MAT3": 9, "MAT4": 16}[typ]
}

func componentSize(t int) int {
	return map[int]int{5120: 1, typeUint8: 1, 5122: 2, typeUint16: 2, typeUint32: 4, typeFloat: 4}[t]
}

// buffer is the geometry of a file to read and the one to write in its place.
type buffer struct {
	from      []byte
	accessors []accessor
	views     []view

	to       []byte
	accessed []accessor
	viewed   []view
}

// elements are the packed bytes of the accessor i and the size of one of its elements.
func (b *buffer) elements(i int) ([]byte, int, error) {
	if i < 0 || i >= len(b.accessors) {
		return nil, 0, fmt.Errorf("there is no accessor %d", i)
	}
	a := &b.accessors[i]
	size := components(a.Type) * componentSize(a.ComponentType)
	if a.Sparse != nil || a.BufferView == nil || *a.BufferView < 0 || *a.BufferView >= len(b.views) || size == 0 || a.Count < 0 {
		return nil, 0, fmt.Errorf("accessor %d is not plain data", i)
	}
	v := &b.views[*a.BufferView]
	at, stride := v.ByteOffset+a.ByteOffset, cmp.Or(v.ByteStride, size)
	if v.Buffer != 0 || v.Extensions != nil || at < 0 || a.Count > 0 && at+(a.Count-1)*stride+size > len(b.from) {
		return nil, 0, fmt.Errorf("accessor %d lies outside the buffer", i)
	}
	if stride == size {
		return b.from[at : at+a.Count*size], size, nil
	}
	out := make([]byte, 0, a.Count*size)
	for k := range a.Count {
		out = append(out, b.from[at+k*stride:at+k*stride+size]...)
	}
	return out, size, nil
}

func (b *buffer) indices(p *primitive) ([]uint32, error) {
	if p.Indices == nil {
		n := b.accessors[p.Attributes["POSITION"]].Count
		out := make([]uint32, n)
		for i := range out {
			out[i] = uint32(i)
		}
		return out, nil
	}
	raw, size, err := b.elements(*p.Indices)
	if err != nil {
		return nil, err
	}
	out := make([]uint32, len(raw)/size)
	for i := range out {
		switch size {
		case 1:
			out[i] = uint32(raw[i])
		case 2:
			out[i] = uint32(binary.LittleEndian.Uint16(raw[2*i:]))
		default:
			out[i] = binary.LittleEndian.Uint32(raw[4*i:])
		}
	}
	return out, nil
}

// write adds data, elements of size bytes, as an accessor like a and returns its number.
func (b *buffer) write(a accessor, data []byte, size, target int) int {
	for len(b.to)%4 != 0 {
		b.to = append(b.to, 0)
	}
	v := view{ByteOffset: len(b.to), Target: target}
	if target == targetVertices && size%4 != 0 {
		// Vertex data begins at multiples of four bytes.
		v.ByteStride = (size + 3) / 4 * 4
		for i := 0; i < len(data); i += size {
			b.to = append(b.to, data[i:i+size]...)
			b.to = append(b.to, make([]byte, v.ByteStride-size)...)
		}
	} else {
		b.to = append(b.to, data...)
	}
	v.ByteLength = len(b.to) - v.ByteOffset
	n := len(b.viewed)
	a.BufferView, a.ByteOffset, a.Sparse, a.Count = &n, 0, nil, len(data)/size
	b.viewed, b.accessed = append(b.viewed, v), append(b.accessed, a)
	return len(b.accessed) - 1
}

// writeFloats adds rows of numbers as an accessor of the type and returns its number.
func (b *buffer) writeFloats(typ string, rows [][]float32, bounds bool) int {
	a := accessor{ComponentType: typeFloat, Type: typ}
	var data []byte
	for _, r := range rows {
		for _, x := range r {
			data = binary.LittleEndian.AppendUint32(data, math.Float32bits(x))
		}
	}
	if bounds && len(rows) > 0 {
		a.Min, a.Max = slices.Clone(rows[0]), slices.Clone(rows[0])
		for _, r := range rows {
			for k, x := range r {
				a.Min[k], a.Max[k] = min(a.Min[k], x), max(a.Max[k], x)
			}
		}
	}
	return b.write(a, data, 4*components(typ), 0)
}

// writeIndices adds the indices in the smallest type that holds n vertices.
func (b *buffer) writeIndices(ids []uint32, n int) int {
	a, size := accessor{ComponentType: typeUint16, Type: "SCALAR"}, 2
	if n > math.MaxUint16 {
		a.ComponentType, size = typeUint32, 4
	}
	data := make([]byte, 0, size*len(ids))
	for _, i := range ids {
		if size == 2 {
			data = binary.LittleEndian.AppendUint16(data, uint16(i))
		} else {
			data = binary.LittleEndian.AppendUint32(data, i)
		}
	}
	return b.write(a, data, size, targetIndices)
}

// keep copies the view i of the old buffer, such as an image, and returns its number in the new one.
func (b *buffer) keep(i int) (int, error) {
	if i < 0 || i >= len(b.views) {
		return 0, fmt.Errorf("there is no buffer view %d", i)
	}
	v := b.views[i]
	if v.Buffer != 0 || v.ByteOffset < 0 || v.ByteOffset+v.ByteLength > len(b.from) {
		return 0, fmt.Errorf("buffer view %d lies outside the buffer", i)
	}
	for len(b.to)%4 != 0 {
		b.to = append(b.to, 0)
	}
	at := len(b.to)
	b.to = append(b.to, b.from[v.ByteOffset:v.ByteOffset+v.ByteLength]...)
	v.ByteOffset = at
	b.viewed = append(b.viewed, v)
	return len(b.viewed) - 1, nil
}

// merge writes the primitives ps, which share a material and the kinds of their attributes, as one whose vertices lie about origin.
func (b *buffer) merge(ps []primitive, origin [3]float32) (primitive, error) {
	out := ps[0]
	out.Attributes = map[string]int{}
	var ids, faces []uint32
	count, polygons := 0, false
	for i := range ps {
		own, err := b.indices(&ps[i])
		if err != nil {
			return out, err
		}
		for _, id := range own {
			ids = append(ids, uint32(count)+id)
		}
		runs, rest := facesOf(ps[i].Extras)
		out.Extras = rest
		if runs == nil {
			runs = []uint32{3, uint32(len(own) / 3)}
		} else {
			polygons = true
		}
		for k := 0; k+1 < len(runs); k += 2 {
			if n := len(faces); n > 0 && faces[n-2] == runs[k] {
				faces[n-1] += runs[k+1]
			} else {
				faces = append(faces, runs[k], runs[k+1])
			}
		}
		count += b.accessors[ps[i].Attributes["POSITION"]].Count
	}
	// Two attributes of one accessor, such as the UVs of the colours and of an occlusion map, stay one.
	written := map[string]int{}
	for _, name := range slices.Sorted(maps.Keys(ps[0].Attributes)) {
		from := ""
		for i := range ps {
			from += fmt.Sprintf("%d ", ps[i].Attributes[name])
		}
		if at, ok := written[from]; ok && name != "POSITION" {
			out.Attributes[name] = at
			continue
		}
		a := b.accessors[ps[0].Attributes[name]]
		a.Min, a.Max = nil, nil
		var data []byte
		size := 0
		for i := range ps {
			raw, s, err := b.elements(ps[i].Attributes[name])
			if err != nil {
				return out, err
			}
			data, size = append(data, raw...), s
		}
		if name == "POSITION" {
			a.Min, a.Max = about(data, origin)
		}
		out.Attributes[name] = b.write(a, data, size, targetVertices)
		if name != "POSITION" {
			written[from] = out.Attributes[name]
		}
	}
	at := b.writeIndices(ids, count)
	out.Indices = &at
	if polygons {
		rest := map[string]json.RawMessage{}
		if out.Extras != nil {
			if err := json.Unmarshal(out.Extras, &rest); err != nil {
				return out, err
			}
		}
		raw, err := json.Marshal(faces)
		if err != nil {
			return out, err
		}
		rest[facesKey] = raw
		if out.Extras, err = json.Marshal(rest); err != nil {
			return out, err
		}
	}
	return out, nil
}

// facesKey is gltf.ExtrasFaces, the runs of polygons a primitive's triangles make.
const facesKey = "nsgo_faces"

// facesOf takes the polygon runs out of the extras of a primitive.
func facesOf(extras json.RawMessage) (runs []uint32, rest json.RawMessage) {
	var fields map[string]json.RawMessage
	if len(extras) == 0 || json.Unmarshal(extras, &fields) != nil || fields[facesKey] == nil {
		return nil, extras
	}
	if json.Unmarshal(fields[facesKey], &runs) != nil || len(runs)%2 != 0 {
		return nil, extras
	}
	delete(fields, facesKey)
	if len(fields) > 0 {
		rest, _ = json.Marshal(fields)
	}
	return runs, rest
}

// about moves the positions in data so that origin is their zero, and returns their bounds.
func about(data []byte, origin [3]float32) (lo, hi []float32) {
	le := binary.LittleEndian
	lo, hi = []float32{float32(math.Inf(1)), float32(math.Inf(1)), float32(math.Inf(1))}, []float32{float32(math.Inf(-1)), float32(math.Inf(-1)), float32(math.Inf(-1))}
	for i := 0; i+12 <= len(data); i += 12 {
		for a := range 3 {
			x := math.Float32frombits(le.Uint32(data[i+4*a:])) - origin[a]
			le.PutUint32(data[i+4*a:], math.Float32bits(x))
			lo[a], hi[a] = min(lo[a], x), max(hi[a], x)
		}
	}
	return lo, hi
}
