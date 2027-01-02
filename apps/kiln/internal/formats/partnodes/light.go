package partnodes

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// materialsKey is the key of the node extras that name the materials Light made one of, each with the bounds of what it covered in the space of the node, and with its colour.
const materialsKey = "kiln_materials"

// Weight is what Light found and left of a model.
type Weight struct {
	Materials int `json:"materials"`
	// Shared is how many materials became one with another.
	Shared    int `json:"shared,omitempty"`
	DrawCalls int `json:"drawCalls"`
	// Saved is how many bytes the file lost.
	Saved int `json:"savedBytes,omitempty"`
}

// covered is a material that Light made one of with others, with what it covers.
type covered struct {
	Part
	// In is the name of the material it became.
	In string `json:"in"`
	// Colour is what the vertices it covers took on, or nil when all of In have one colour.
	Colour []float64 `json:"colour,omitempty"`
}

// materialsOf are the materials the extras of a node name.
func materialsOf(extras json.RawMessage) []covered {
	var has struct {
		Materials []covered `json:"kiln_materials"`
	}
	if len(extras) == 0 || json.Unmarshal(extras, &has) != nil {
		return nil
	}
	return has.Materials
}

// coveredOf are the names and bounds of materialsOf.
func coveredOf(extras json.RawMessage) []Part {
	var parts []Part
	for _, c := range materialsOf(extras) {
		parts = append(parts, c.Part)
	}
	return parts
}

// errStrange says that a file holds something Light does not know how to keep.
var errStrange = errors.New("the file holds something that is not plain")

// Light is glb with less in it for the same picture: every vertex once, and no tangents where those a reader computes are the same. With share, opaque materials that differ only in name and colour become one whose colour is in the vertices, and what it covers in a node is one primitive; the node's extras then say where each old material was. A file with something in it that could not be kept comes back as it is.
func Light(glb []byte, share bool) ([]byte, Weight, error) {
	out, w, err := light(glb, share)
	if errors.Is(err, errStrange) {
		f, err := open(glb)
		if err != nil {
			return nil, Weight{}, err
		}
		w, err = f.weigh()
		return glb, w, err
	}
	if err != nil {
		return nil, Weight{}, err
	}
	w.Saved = len(glb) - len(out)
	return out, w, nil
}

// weigh counts the materials that f draws with and its draw calls.
func (f *file) weigh() (Weight, error) {
	var meshes []mesh
	if err := f.get("meshes", &meshes); err != nil {
		return Weight{}, err
	}
	used, w := map[int]bool{}, Weight{}
	for _, n := range f.nodes {
		if n.Mesh == nil || *n.Mesh < 0 || *n.Mesh >= len(meshes) {
			continue
		}
		w.DrawCalls += len(meshes[*n.Mesh].Primitives)
		for _, p := range meshes[*n.Mesh].Primitives {
			if p.Material != nil {
				used[*p.Material] = true
			}
		}
	}
	w.Materials = len(used)
	return w, nil
}

func light(glb []byte, share bool) ([]byte, Weight, error) {
	f, err := open(glb)
	if err != nil {
		return nil, Weight{}, err
	}
	l := &lighter{file: f, b: &buffer{from: slices.Clip(f.bin)}}
	if err := errors.Join(f.get("meshes", &l.meshes), f.get("accessors", &l.b.accessors), f.get("bufferViews", &l.b.views), f.get("materials", &l.materials)); err != nil {
		return nil, Weight{}, err
	}
	if !l.plain() {
		return nil, Weight{}, errStrange
	}
	shared := 0
	// Variants, levels of detail and animations name materials by their numbers.
	if share && !bytes.Contains(f.doc["extensionsUsed"], []byte(`"KHR_materials_variants"`)) && !bytes.Contains(f.doc["materials"], []byte(`"MSFT_lod"`)) && !bytes.Contains(f.doc["animations"], []byte(`/materials/`)) {
		if shared, err = l.share(); err != nil {
			return nil, Weight{}, err
		}
	}
	if err := l.rewrite(); err != nil {
		return nil, Weight{}, err
	}
	w, err := f.weigh()
	if err != nil {
		return nil, Weight{}, err
	}
	w.Shared = shared
	out, err := f.bytes()
	return out, w, err
}

// lighter is a file on its way through Light.
type lighter struct {
	*file
	b         *buffer
	meshes    []mesh
	materials []map[string]json.RawMessage
}

// plain reports whether only meshes, animations, skins and images reach into the buffer, which are what rewrite takes along.
func (l *lighter) plain() bool {
	reach := func(raw json.RawMessage) bool {
		return slices.ContainsFunc([]string{`"bufferView"`, `"attributes"`, `"accessor"`, `"input"`}, func(k string) bool { return bytes.Contains(raw, []byte(k)) })
	}
	for key, raw := range l.doc {
		switch key {
		case "meshes", "accessors", "bufferViews", "images", "animations", "skins", "nodes", "scenes":
		default:
			if reach(raw) {
				return false
			}
		}
	}
	for i := range l.nodes {
		if reach(l.nodes[i].Extensions) {
			return false
		}
	}
	for i := range l.meshes {
		if reach(l.meshes[i].Extensions) {
			return false
		}
		for _, p := range l.meshes[i].Primitives {
			if reach(p.Extensions) {
				return false
			}
		}
	}
	return true
}

// material is the material of p as it is written, or nil.
func (l *lighter) material(p *primitive) map[string]json.RawMessage {
	if p.Material == nil || *p.Material < 0 || *p.Material >= len(l.materials) {
		return nil
	}
	return l.materials[*p.Material]
}

// opaque reports whether p is plain triangles with a material that hides what is behind it, so neither the order nor the number of its vertices means anything.
func (l *lighter) opaque(p *primitive) bool {
	m := l.material(p)
	return m != nil && (m["alphaMode"] == nil || string(m["alphaMode"]) == `"OPAQUE"`) && p.Targets == nil && (p.Mode == nil || *p.Mode == 4)
}

// looks splits a material into its name, its colour and the rest of it.
func looks(m map[string]json.RawMessage) (name string, colour [4]float64, rest string, err error) {
	var pbr map[string]json.RawMessage
	colour = [4]float64{1, 1, 1, 1}
	if m["name"] != nil {
		err = json.Unmarshal(m["name"], &name)
	}
	if m["pbrMetallicRoughness"] != nil {
		err = errors.Join(err, json.Unmarshal(m["pbrMetallicRoughness"], &pbr))
	}
	if pbr["baseColorFactor"] != nil {
		err = errors.Join(err, json.Unmarshal(pbr["baseColorFactor"], &colour))
	}
	if err != nil {
		return "", colour, "", fmt.Errorf("reading a material of the glTF document: %w", err)
	}
	pbr = maps.Clone(pbr)
	delete(pbr, "baseColorFactor")
	m = maps.Clone(m)
	delete(m, "name")
	delete(m, "pbrMetallicRoughness")
	a, errA := canonical(pbr)
	b, errB := canonical(m)
	return name, colour, a + b, errors.Join(errA, errB)
}

// canonical is v with its keys in order, whatever the order they were written in.
func canonical(v map[string]json.RawMessage) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	var any any
	if err := json.Unmarshal(raw, &any); err != nil {
		return "", err
	}
	raw, err = json.Marshal(any)
	return string(raw), err
}

// share makes one material of each set of opaque ones that differ only in name and colour, and one primitive of what it covers in a mesh. It returns how many materials that took away.
func (l *lighter) share() (int, error) {
	type set struct {
		of      []int
		names   []string
		colours [][4]float64
		differ  bool
	}
	blocked := map[int]bool{}
	var used []int
	for i := range l.meshes {
		for k := range l.meshes[i].Primitives {
			p := &l.meshes[i].Primitives[k]
			if l.material(p) == nil {
				continue
			}
			if !slices.Contains(used, *p.Material) {
				used = append(used, *p.Material)
			}
			if !l.opaque(p) || p.Extensions != nil || !l.colourable(p) {
				blocked[*p.Material] = true
			}
		}
	}
	slices.Sort(used)
	sets := map[string]*set{}
	var order []*set
	for _, i := range used {
		if blocked[i] {
			continue
		}
		name, colour, rest, err := looks(l.materials[i])
		if err != nil {
			return 0, err
		}
		s := sets[rest]
		if s == nil {
			s = &set{}
			sets[rest], order = s, append(order, s)
		}
		s.differ = s.differ || len(s.of) > 0 && colour != s.colours[0]
		s.of, s.colours = append(s.of, i), append(s.colours, colour)
		if name != "" && !slices.Contains(s.names, name) {
			s.names = append(s.names, name)
		}
	}
	type was struct {
		into   *set
		name   string
		colour [4]float64
	}
	gone := map[int]was{}
	shared := 0
	for _, s := range order {
		if len(s.of) < 2 {
			continue
		}
		shared += len(s.of) - 1
		for k, i := range s.of {
			name, _, _, err := looks(l.materials[i])
			if err != nil {
				return 0, err
			}
			gone[i] = was{s, name, s.colours[k]}
		}
	}
	if shared == 0 {
		return 0, nil
	}
	boxes := make([][]covered, len(l.meshes))
	for i := range l.meshes {
		m := &l.meshes[i]
		groups, index := [][]primitive{}, map[string]int{}
		for _, p := range m.Primitives {
			old, ok := gone[deref(p.Material)]
			if p.Material == nil || !ok {
				groups = append(groups, []primitive{p})
				continue
			}
			if old.name != "" && len(old.into.names) > 1 {
				c := covered{Part: Part{Name: old.name}, In: sharedName(old.into.names)}
				if old.into.differ {
					c.Colour = old.colour[:3]
				}
				boxes[i] = l.cover(boxes[i], c, &p)
			}
			if old.into.differ {
				if err := l.tint(&p, old.colour); err != nil {
					return 0, err
				}
			}
			at := old.into.of[0]
			p.Material = &at
			key, err := l.b.kind(&p)
			if err != nil {
				return 0, errStrange
			}
			g, ok := index[key]
			if !ok {
				g = len(groups)
				index[key], groups = g, append(groups, nil)
			}
			groups[g] = append(groups[g], p)
		}
		m.Primitives = m.Primitives[:0:0]
		for _, g := range groups {
			p := g[0]
			if len(g) > 1 {
				var err error
				if p, err = l.join(g); err != nil {
					return 0, err
				}
			}
			m.Primitives = append(m.Primitives, p)
		}
	}
	for i := range l.nodes {
		n := &l.nodes[i]
		// The bounds of a mesh on a skin are not where the skin takes it.
		if n.Mesh == nil || n.Skin != nil || *n.Mesh < 0 || *n.Mesh >= len(boxes) || len(boxes[*n.Mesh]) == 0 {
			continue
		}
		extras := map[string]json.RawMessage{}
		if n.Extras != nil && json.Unmarshal(n.Extras, &extras) != nil {
			continue
		}
		raw, err := json.Marshal(boxes[*n.Mesh])
		if err != nil {
			return 0, err
		}
		extras[materialsKey] = raw
		if n.Extras, err = json.Marshal(extras); err != nil {
			return 0, err
		}
	}
	return shared, l.unite(func(yield func(to int, of []int, name string, white bool) bool) {
		for _, s := range order {
			if len(s.of) > 1 && !yield(s.of[0], s.of[1:], sharedName(s.names), s.differ) {
				return
			}
		}
	})
}

func deref(i *int) int {
	if i == nil {
		return -1
	}
	return *i
}

// sharedName is the name of the material that those of names became: all of them as long as they are few.
func sharedName(names []string) string {
	const many = 4
	if len(names) <= many {
		return strings.Join(names, "+")
	}
	return fmt.Sprintf("%s+%d more", strings.Join(names[:many-1], "+"), len(names)-many+1)
}

// unite gives the materials that stay their new names and colours, and takes those that went out of the list.
func (l *lighter) unite(sets func(func(to int, of []int, name string, white bool) bool)) error {
	dead := map[int]bool{}
	var failed error
	sets(func(to int, of []int, name string, white bool) bool {
		for _, i := range of {
			dead[i] = true
		}
		m := maps.Clone(l.materials[to])
		if name != "" {
			if m["name"], failed = json.Marshal(name); failed != nil {
				return false
			}
		}
		if white && m["pbrMetallicRoughness"] != nil {
			var pbr map[string]json.RawMessage
			if failed = json.Unmarshal(m["pbrMetallicRoughness"], &pbr); failed != nil {
				return false
			}
			delete(pbr, "baseColorFactor")
			if m["pbrMetallicRoughness"], failed = json.Marshal(pbr); failed != nil {
				return false
			}
		}
		l.materials[to] = m
		return true
	})
	if failed != nil {
		return failed
	}
	now := make([]int, len(l.materials))
	var kept []map[string]json.RawMessage
	for i, m := range l.materials {
		if now[i] = len(kept); !dead[i] {
			kept = append(kept, m)
		}
	}
	for i := range l.meshes {
		for k := range l.meshes[i].Primitives {
			if p := &l.meshes[i].Primitives[k]; l.material(p) != nil {
				at := now[*p.Material]
				p.Material = &at
			}
		}
	}
	l.materials = kept
	return l.set("materials", kept, len(kept))
}

// cover adds the bounds of p to those of the material c.
func (l *lighter) cover(boxes []covered, c covered, p *primitive) []covered {
	a := &l.b.accessors[p.Attributes["POSITION"]]
	if len(a.Min) != 3 || len(a.Max) != 3 {
		return boxes
	}
	i := slices.IndexFunc(boxes, func(b covered) bool { return b.Name == c.Name && b.In == c.In && slices.Equal(b.Colour, c.Colour) })
	if i < 0 {
		i = len(boxes)
		c.Min, c.Max = [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		boxes = append(boxes, c)
	}
	for k := range 3 {
		boxes[i].Min[k], boxes[i].Max[k] = min(boxes[i].Min[k], round(a.Min[k])), max(boxes[i].Max[k], round(a.Max[k]))
	}
	return boxes
}

// join makes one primitive of ps, whose data then lie at the end of the buffer that is read.
func (l *lighter) join(ps []primitive) (primitive, error) {
	w := &buffer{from: l.b.from, accessors: l.b.accessors, views: l.b.views}
	p, err := w.merge(ps, [3]float32{})
	if err != nil {
		return p, errStrange
	}
	for k, i := range p.Attributes {
		p.Attributes[k] = l.source(w, i)
	}
	at := l.source(w, *p.Indices)
	p.Indices = &at
	return p, nil
}

// source puts the accessor i that w wrote among those that are read.
func (l *lighter) source(w *buffer, i int) int {
	a, v := w.accessed[i], w.viewed[*w.accessed[i].BufferView]
	return l.add(a, w.to[v.ByteOffset:v.ByteOffset+v.ByteLength], v.ByteStride)
}

// add puts data among those that are read and returns the number of their accessor.
func (l *lighter) add(a accessor, data []byte, stride int) int {
	for len(l.b.from)%4 != 0 {
		l.b.from = append(l.b.from, 0)
	}
	n := len(l.b.views)
	l.b.views = append(l.b.views, view{ByteOffset: len(l.b.from), ByteLength: len(data), ByteStride: stride, Target: targetVertices})
	l.b.from = append(l.b.from, data...)
	a.BufferView, a.ByteOffset = &n, 0
	l.b.accessors = append(l.b.accessors, a)
	return len(l.b.accessors) - 1
}

// colourable reports whether the colours of the vertices of p, if it has any, can take another colour on.
func (l *lighter) colourable(p *primitive) bool {
	i, ok := p.Attributes["COLOR_0"]
	if !ok {
		return true
	}
	rows, err := l.b.numbers(i)
	if err != nil {
		return false
	}
	return !slices.ContainsFunc(rows, func(x float64) bool { return !(x >= 0 && x <= 1) })
}

// tint multiplies the colours of the vertices of p, which are white where it has none, by colour. What a vertex lets through is left as it is, since an opaque material does not ask.
func (l *lighter) tint(p *primitive, colour [4]float64) error {
	pos := p.Attributes["POSITION"]
	if pos < 0 || pos >= len(l.b.accessors) {
		return errStrange
	}
	n := l.b.accessors[pos].Count
	var own []float64
	each := 0
	if i, ok := p.Attributes["COLOR_0"]; ok {
		var err error
		if own, err = l.b.numbers(i); err != nil {
			return errStrange
		}
		if each = components(l.b.accessors[i].Type); len(own) != n*each || each < 3 {
			return errStrange
		}
	}
	data := make([]byte, 0, 8*n)
	for k := range n {
		for c := range 4 {
			x := colour[c]
			if c == 3 {
				x = 1
			}
			if c < each {
				x *= own[k*each+c]
			}
			data = binary.LittleEndian.AppendUint16(data, uint16(math.Round(x*math.MaxUint16)))
		}
	}
	p.Attributes = maps.Clone(p.Attributes)
	p.Attributes["COLOR_0"] = l.add(accessor{ComponentType: typeUint16, Normalized: true, Type: "VEC4", Count: n}, data, 0)
	return nil
}

// numbers are the values of the accessor i, of a normalized one as the shares they stand for.
func (b *buffer) numbers(i int) ([]float64, error) {
	raw, _, err := b.elements(i)
	if err != nil {
		return nil, err
	}
	a := &b.accessors[i]
	size := componentSize(a.ComponentType)
	if a.ComponentType != typeFloat && !(a.Normalized && (a.ComponentType == typeUint8 || a.ComponentType == typeUint16)) {
		return nil, fmt.Errorf("accessor %d holds neither floats nor shares", i)
	}
	out := make([]float64, len(raw)/size)
	for k := range out {
		switch a.ComponentType {
		case typeFloat:
			out[k] = float64(math.Float32frombits(binary.LittleEndian.Uint32(raw[4*k:])))
		case typeUint8:
			out[k] = float64(raw[k]) / math.MaxUint8
		default:
			out[k] = float64(binary.LittleEndian.Uint16(raw[2*k:])) / math.MaxUint16
		}
	}
	return out, nil
}

// rewrite writes the buffer anew with what the document still needs, each vertex of an opaque primitive once.
func (l *lighter) rewrite() error {
	// Primitives that draw with the same vertices keep them together.
	users := map[int]int{}
	for i := range l.meshes {
		for _, p := range l.meshes[i].Primitives {
			for _, a := range p.Attributes {
				users[a]++
			}
		}
	}
	moved := map[int]int{}
	take := func(i, target int) (int, error) {
		if at, ok := moved[i]; ok {
			return at, nil
		}
		raw, size, err := l.b.elements(i)
		if err != nil {
			return 0, errStrange
		}
		moved[i] = l.b.write(l.b.accessors[i], raw, size, target)
		return moved[i], nil
	}
	for i := range l.meshes {
		for k := range l.meshes[i].Primitives {
			p := &l.meshes[i].Primitives[k]
			if l.opaque(p) && p.Extensions == nil && p.Indices != nil && users[p.Attributes["POSITION"]] == 1 {
				if err := l.slim(p); err != nil {
					return err
				}
				continue
			}
			p.Attributes = maps.Clone(p.Attributes)
			for _, name := range slices.Sorted(maps.Keys(p.Attributes)) {
				at, err := take(p.Attributes[name], targetVertices)
				if err != nil {
					return err
				}
				p.Attributes[name] = at
			}
			if p.Indices != nil {
				at, err := take(*p.Indices, targetIndices)
				if err != nil {
					return err
				}
				p.Indices = &at
			}
			if p.Targets == nil {
				continue
			}
			var targets []map[string]int
			if err := json.Unmarshal(p.Targets, &targets); err != nil {
				return errStrange
			}
			for _, t := range targets {
				for _, name := range slices.Sorted(maps.Keys(t)) {
					at, err := take(t[name], targetVertices)
					if err != nil {
						return err
					}
					t[name] = at
				}
			}
			var err error
			if p.Targets, err = json.Marshal(targets); err != nil {
				return err
			}
		}
	}
	plain := func(i int) (int, error) { return take(i, 0) }
	for _, err := range []error{
		l.each("skins", func(s map[string]json.RawMessage) error { return follow(s, "inverseBindMatrices", plain) }),
		l.each("animations", func(a map[string]json.RawMessage) error {
			var samplers []map[string]json.RawMessage
			if err := json.Unmarshal(a["samplers"], &samplers); err != nil {
				return errStrange
			}
			for _, s := range samplers {
				if err := errors.Join(follow(s, "input", plain), follow(s, "output", plain)); err != nil {
					return err
				}
			}
			var err error
			a["samplers"], err = json.Marshal(samplers)
			return err
		}),
		l.each("images", func(m map[string]json.RawMessage) error { return follow(m, "bufferView", l.b.keep) }),
	} {
		if err != nil {
			return err
		}
	}
	l.bin = l.b.to
	return errors.Join(l.set("meshes", l.meshes, len(l.meshes)), l.set("accessors", l.b.accessed, len(l.b.accessed)), l.set("bufferViews", l.b.viewed, len(l.b.viewed)))
}

// each changes every object of the list under key.
func (l *lighter) each(key string, change func(map[string]json.RawMessage) error) error {
	var list []map[string]json.RawMessage
	if err := l.get(key, &list); err != nil {
		return err
	}
	for _, o := range list {
		if err := change(o); err != nil {
			return err
		}
	}
	return l.set(key, list, len(list))
}

// follow changes the number under key, if there is one.
func follow(o map[string]json.RawMessage, key string, to func(int) (int, error)) error {
	if o[key] == nil {
		return nil
	}
	var i int
	if err := json.Unmarshal(o[key], &i); err != nil {
		return errStrange
	}
	i, err := to(i)
	if err != nil {
		return errStrange
	}
	o[key], err = json.Marshal(i)
	return err
}

// slim writes p with each of its vertices once, without the tangents if a reader computes the same.
func (l *lighter) slim(p *primitive) error {
	ids, err := l.b.indices(p)
	if err != nil {
		return errStrange
	}
	names := slices.Sorted(maps.Keys(p.Attributes))
	raw, size := map[string][]byte{}, map[string]int{}
	n := -1
	for _, name := range names {
		if raw[name], size[name], err = l.b.elements(p.Attributes[name]); err != nil {
			return errStrange
		}
		if count := len(raw[name]) / size[name]; n < 0 {
			n = count
		} else if n != count {
			return errStrange
		}
	}
	if slices.ContainsFunc(ids, func(i uint32) bool { return int(i) >= n }) {
		return errStrange
	}
	once := func(names []string) (first []uint32, at []uint32) {
		at = make([]uint32, n)
		seen := make(map[string]uint32, n)
		var key []byte
		for i := range n {
			key = key[:0]
			for _, name := range names {
				key = append(key, raw[name][i*size[name]:(i+1)*size[name]]...)
			}
			k, ok := seen[string(key)]
			if !ok {
				k = uint32(len(first))
				seen[string(key)], first = k, append(first, uint32(i))
			}
			at[i] = k
		}
		return first, at
	}
	first, at := once(names)
	if size["TANGENT"] == 16 {
		if set, ok := l.normalSet(p); ok {
			rest := slices.DeleteFunc(slices.Clone(names), func(s string) bool { return s == "TANGENT" })
			f, a := once(rest)
			if computed(raw, size, set, ids, f, a) {
				names, first, at = rest, f, a
			}
		}
	}
	written := map[int]int{}
	attributes := map[string]int{}
	for _, name := range names {
		i := p.Attributes[name]
		if k, ok := written[i]; ok {
			attributes[name] = k
			continue
		}
		data := make([]byte, 0, len(first)*size[name])
		for _, v := range first {
			data = append(data, raw[name][int(v)*size[name]:(int(v)+1)*size[name]]...)
		}
		written[i] = l.b.write(l.b.accessors[i], data, size[name], targetVertices)
		attributes[name] = written[i]
	}
	now := make([]uint32, len(ids))
	for i, id := range ids {
		now[i] = at[id]
	}
	k := l.b.writeIndices(now, len(first))
	p.Attributes, p.Indices = attributes, &k
	return nil
}

// normalSet is the UV set of the normal map of p's material. A material that bends its highlights along the tangents has none.
func (l *lighter) normalSet(p *primitive) (string, bool) {
	m := l.material(p)
	if m == nil || m["normalTexture"] == nil || bytes.Contains(m["extensions"], []byte(`"KHR_materials_anisotropy"`)) {
		return "", false
	}
	var t struct {
		TexCoord   int `json:"texCoord"`
		Extensions struct {
			Transform struct {
				TexCoord *int `json:"texCoord"`
			} `json:"KHR_texture_transform"`
		} `json:"extensions"`
	}
	if json.Unmarshal(m["normalTexture"], &t) != nil {
		return "", false
	}
	if t.Extensions.Transform.TexCoord != nil {
		t.TexCoord = *t.Extensions.Transform.TexCoord
	}
	return fmt.Sprintf("TEXCOORD_%d", t.TexCoord), true
}

// sameTangent is the cosine of how far a computed tangent may lie from the written one, half a degree, which turns a bump of a normal map by less than its 8 bits do.
const sameTangent = 0.99996

// computed reports whether the tangents a reader computes for the vertices first, where the old vertices are now at, are those that are written.
func computed(raw map[string][]byte, size map[string]int, set string, ids, first, at []uint32) bool {
	if size["POSITION"] != 12 || size["NORMAL"] != 12 || size[set] != 8 {
		return false
	}
	num := func(name string, v uint32, c int) float32 {
		return math.Float32frombits(binary.LittleEndian.Uint32(raw[name][int(v)*size[name]+4*c:]))
	}
	m := render3d.Mesh{Indices: make([]uint32, len(ids))}
	for _, v := range first {
		m.Positions = append(m.Positions, math3d.Vec3{X: num("POSITION", v, 0), Y: num("POSITION", v, 1), Z: num("POSITION", v, 2)})
		m.Normals = append(m.Normals, math3d.Vec3{X: num("NORMAL", v, 0), Y: num("NORMAL", v, 1), Z: num("NORMAL", v, 2)})
		m.UVs = append(m.UVs, math3d.Vec2{X: num(set, v, 0), Y: num(set, v, 1)})
	}
	for i, id := range ids {
		m.Indices[i] = at[id]
	}
	free, err := m.GenerateMikkTSpaceTangentsReport()
	if err != nil {
		return false
	}
	loose := make(map[uint32]bool, len(free))
	for _, v := range free {
		loose[v] = true
	}
	for i, k := range at {
		if loose[k] {
			continue
		}
		v, t := uint32(i), m.Tangents[k]
		x, y, z, w := num("TANGENT", v, 0), num("TANGENT", v, 1), num("TANGENT", v, 2), num("TANGENT", v, 3)
		long := math.Sqrt(float64(x*x + y*y + z*z))
		if w*t.W <= 0 || !(float64(x*t.X+y*t.Y+z*t.Z) >= sameTangent*long) {
			return false
		}
	}
	return true
}
