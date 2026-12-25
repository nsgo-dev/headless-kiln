package gn

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Bakes of simulation zones and Bake nodes, as files saved from Blender 5.2 store them, read from what Blender writes rather than from its source: one state per baked frame, a JSON meta file named <frame>_<subframe>.json, five digits each, holding each item by its identifier, and blob files the meta's arrays point into by name, offset and size. A modifier's bakes are packed in the .blend or written to disk, in <directory>/<bake id>/meta and /blobs.

// bakeMeta is a meta file: its items by identifier.
type bakeMeta struct {
	Items map[string]bakeItem `json:"items"`
}

// bakeItem is one baked item: a value of a data type (Data), an attribute of the first geometry item (Name, for a field), or a geometry set.
type bakeItem struct {
	ValueName string          `json:"value_name"`
	Type      string          `json:"type"`
	Data      json.RawMessage `json:"data"`
	Name      string          `json:"name"`
	DataType  string          `json:"data_type"`
}

// bakeGeometry is a baked geometry set.
type bakeGeometry struct {
	Mesh *struct {
		Vertices    int        `json:"num_vertices"`
		Polygons    int        `json:"num_polygons"`
		PolyOffsets *bakeBlob  `json:"poly_offsets"`
		Materials   []*string  `json:"materials"`
		Attributes  []bakeAttr `json:"attributes"`
	} `json:"mesh"`
	PointCloud *struct {
		Attributes []bakeAttr `json:"attributes"`
	} `json:"pointcloud"`
	Curves *struct {
		Curves       int        `json:"num_curves"`
		CurveOffsets *bakeBlob  `json:"curve_offsets"`
		Attributes   []bakeAttr `json:"attributes"`
	} `json:"curves"`
	Instances *struct {
		Instances  int            `json:"num_instances"`
		References []bakeGeometry `json:"references"`
		Attributes []bakeAttr     `json:"attributes"`
	} `json:"instances"`
}

// bakeAttr is a baked attribute; a single value stands for every element.
type bakeAttr struct {
	Name    string   `json:"name"`
	Domain  string   `json:"domain"`
	Type    string   `json:"type"`
	Storage string   `json:"storage_type"`
	Data    bakeBlob `json:"data"`
}

// bakeBlob is a run of bytes in a blob file.
type bakeBlob struct {
	Name  string `json:"name"`
	Start int    `json:"start"`
	Size  int    `json:"size"`
}

// Bake is one bake of a modifier: a simulation zone's or a Bake node's states by frame.
type Bake struct {
	ID int32
	// Still is set for a Bake node baked at one frame, whose state stands for every frame.
	Still bool
	// Start and End are the frames a simulation runs over when the bake sets its own range, set by Custom.
	Start, End int
	Custom     bool
	packed     map[string][]byte
	dir        string
	open       func(path string) ([]byte, error)
	blobs      map[string][]byte
	// memo holds which frames the bakes on disk have a file for, by bakeFrame, for all modifiers of an import; owner is the modifier the bake is of.
	memo  map[any]any
	owner simKey
}

// bakeFrame is frame of the bake id of owner.
type bakeFrame struct {
	owner simKey
	id    int32
	frame int
}

// maxBakeGap is how many frames in a row a bake on disk may lack a file for before kiln stops looking for more: over an hour at 24 frames a second.
const maxBakeGap = 100000

// has reports whether the bake holds a state for frame.
func (b *Bake) has(frame int) bool {
	name := bakeName(frame) + ".json"
	if _, ok := b.packed["meta_files/"+name]; ok || b.dir == "" || b.open == nil {
		return ok
	}
	key := bakeFrame{b.owner, b.ID, frame}
	if ok, seen := b.memo[key].(bool); seen {
		return ok
	}
	_, ok := b.file("meta", name)
	b.memo[key] = ok
	return ok
}

// Bake flags, as files saved from Blender 5.2 store them.
const (
	bakeCustomRange = 1
	bakeCustomPath  = 2
)

// readBakes reads the bakes of o's geometry nodes modifier md by id.
func readBakes(o *blend.Object, md blend.Modifier) map[int32]*Bake {
	out := map[int32]*Bake{}
	memo := md.Memo
	if memo == nil {
		memo = map[any]any{}
	}
	target := md.Value.Int("bake_target")
	for _, b := range md.Value.Elems("bakes") {
		k := &Bake{ID: int32(b.Int("id")), Still: b.Int("bake_mode") == 1, Start: int(max(b.Int("frame_start"), -blend.MaxFrame)), End: int(min(b.Int("frame_end"), blend.MaxFrame)), Custom: b.Int("flag")&bakeCustomRange != 0, open: md.Open, blobs: map[string][]byte{}, memo: memo, owner: simKey{o, md.Name}}
		if p := b.Get("packed"); p.Valid() {
			k.packed = map[string][]byte{}
			for _, kind := range []string{"meta_files", "blob_files"} {
				for _, f := range p.Elems(kind) {
					pf := f.Get("packed_file")
					if d := pf.Deref("data"); d != nil && int(pf.Int("size")) <= len(d.Data) {
						k.packed[kind+"/"+f.CString("name")] = d.Data[:pf.Int("size")]
					}
				}
			}
		}
		if t := b.Int("bake_target"); t == 2 || t == 0 && target == 2 || len(k.packed) == 0 {
			dir := md.Value.CString("simulation_bake_directory")
			if b.Int("flag")&bakeCustomPath != 0 {
				dir = b.CString("directory")
			} else if dir != "" {
				dir += "/" + strconv.Itoa(int(k.ID))
			}
			if dir != "" {
				k.dir = strings.TrimSuffix(dir, "/")
			}
		}
		out[k.ID] = k
	}
	return out
}

func bakeName(frame int) string { return fmt.Sprintf("%05d_%05d", frame, 0) }

// file reads the bake's meta or blob file name.
func (b *Bake) file(kind, name string) ([]byte, bool) {
	if d, ok := b.packed[kind+"_files/"+name]; ok {
		return d, true
	}
	if b.dir == "" || b.open == nil {
		return nil, false
	}
	sub := map[string]string{"meta": "meta", "blob": "blobs"}[kind]
	d, err := b.open(b.dir + "/" + sub + "/" + name)
	return d, err == nil
}

// frames lists the packed frames in order, false for a bake with none packed, which is read from disk.
func (b *Bake) frames() ([]int, bool) {
	var out []int
	for name := range b.packed {
		if n, ok := strings.CutPrefix(name, "meta_files/"); ok {
			if f, err := strconv.Atoi(strings.SplitN(n, "_", 2)[0]); err == nil {
				out = append(out, f)
			}
		}
	}
	slices.Sort(out)
	return out, len(out) > 0
}

// State returns the bake's state at frame: the last baked frame at or before it, the first for a frame before any when first is set (as a Bake node reads its bake), and none for a frame before the bake otherwise (as a simulation zone passes its inputs through there); lo and hi bound the frames searched on disk, where files cannot be listed. ok is false for a frame with no state, and the bake is missing when nothing at all is found.
func (b *Bake) State(frame float64, first bool, lo, hi int) (m *bakeMeta, ok, missing bool, err error) {
	f := int(math.Floor(frame))
	var name string
	if fs, ok := b.frames(); ok {
		switch k, _ := slices.BinarySearch(fs, f+1); {
		case b.Still:
			name = bakeName(fs[0])
		case k > 0:
			name = bakeName(fs[k-1])
		case first:
			name = bakeName(fs[0])
		default:
			return nil, false, false, nil
		}
	} else {
		try := func(g int) bool {
			ok := b.has(g)
			if ok {
				name = bakeName(g)
			}
			return ok
		}
		found := false
		switch {
		case b.Still:
			found = try(f)
			for g := lo; g <= min(hi, lo+maxBakeGap) && !found; g++ {
				found = try(g)
			}
		default:
			for g := min(f, hi); g >= max(lo, min(f, hi)-maxBakeGap) && !found; g-- {
				found = try(g)
			}
			if !found && f < lo {
				if !try(lo) {
					return nil, false, true, nil
				}
				if !first {
					return nil, false, false, nil
				}
				found = true
			}
		}
		if !found {
			return nil, false, true, nil
		}
	}
	data, _ := b.file("meta", name+".json")
	m = &bakeMeta{}
	if err := json.Unmarshal(data, m); err != nil {
		return nil, false, false, fmt.Errorf("the bake %d frame %s: %w", b.ID, name, err)
	}
	return m, true, false, nil
}

// blob returns the bytes r points to.
func (b *Bake) blob(r bakeBlob) ([]byte, error) {
	d, ok := b.blobs[r.Name]
	if !ok {
		if d, ok = b.file("blob", r.Name); !ok {
			return nil, fmt.Errorf("the bake %d has no blob %s", b.ID, r.Name)
		}
		b.blobs[r.Name] = d
	}
	if r.Start < 0 || r.Size < 0 || r.Start+r.Size > len(d) {
		return nil, fmt.Errorf("the bake %d blob %s is shorter than its data", b.ID, r.Name)
	}
	return d[r.Start : r.Start+r.Size], nil
}

// Values returns the state's items by socket identifier (Item_<identifier>), typed as the sockets ss take them; a field item is an attribute of the first geometry item.
func (b *Bake) Values(m *bakeMeta, ss []*Socket, mats []*blend.Material) (map[string]Value, error) {
	out := map[string]Value{}
	for _, s := range ss {
		key, ok := strings.CutPrefix(s.Identifier, "Item_")
		if !ok {
			continue
		}
		it, ok := m.Items[key]
		if !ok {
			continue
		}
		var v Value
		switch it.Type {
		case "GEOMETRY":
			var bg bakeGeometry
			if err := json.Unmarshal(it.Data, &bg); err != nil {
				return nil, err
			}
			g, err := b.geometry(&bg, mats)
			if err != nil {
				return nil, err
			}
			v = GeometryValue(g)
		case "ATTRIBUTE":
			dt, ok := DataTypeByName(it.DataType)
			if !ok {
				continue
			}
			v = FieldValue(FromInput(dt.Type(), NamedInput{Name: b.attrName(it.Name), Type: dt.Type()}))
		default:
			dt, ok := DataTypeByName(it.Type)
			if !ok {
				continue
			}
			a, err := jsonValue(dt, it.Data)
			if err != nil {
				return nil, err
			}
			v = FieldValue(Single(a))
		}
		if c, ok := v.Convert(s.Type); ok {
			out[s.Identifier] = c
		}
	}
	return out, nil
}

// jsonValue is a single value of data type dt as a meta file writes it: a number, a boolean, a string or a list of numbers.
func jsonValue(dt DataType, raw json.RawMessage) (*Array, error) {
	t := dt.Type()
	out := NewArray(t, 1)
	var err error
	switch t {
	case TBool:
		err = json.Unmarshal(raw, &out.B[0])
	case TString:
		err = json.Unmarshal(raw, &out.S[0])
	default:
		var nums []float64
		if len(raw) > 0 && raw[0] == '[' {
			err = json.Unmarshal(raw, &nums)
		} else {
			var x float64
			err = json.Unmarshal(raw, &x)
			nums = []float64{x}
		}
		for i, x := range nums {
			switch {
			case len(out.F) > i:
				out.F[i] = float32(x)
			case len(out.I) > i:
				out.I[i] = int32(x)
			}
		}
	}
	return out, err
}

// geometry builds a baked geometry set; materials named in a mesh's slots are looked up among mats by name.
func (b *Bake) geometry(bg *bakeGeometry, mats []*blend.Material) (*Geometry, error) {
	g := &Geometry{}
	if m := bg.Mesh; m != nil {
		me := &Mesh{FaceOffsets: []int32{0}}
		if m.PolyOffsets != nil {
			d, err := b.blob(*m.PolyOffsets)
			if err != nil {
				return nil, err
			}
			me.FaceOffsets = int32s(d)
		}
		for _, a := range m.Attributes {
			switch a.Name {
			case ".edge_verts":
				d, err := b.blob(a.Data)
				if err != nil {
					return nil, err
				}
				v := int32s(d)
				me.Edges = make([][2]int32, len(v)/2)
				for i := range me.Edges {
					me.Edges[i] = [2]int32{v[2*i], v[2*i+1]}
				}
			case ".corner_vert", ".corner_edge":
				d, err := b.blob(a.Data)
				if err != nil {
					return nil, err
				}
				if a.Name == ".corner_vert" {
					me.CornerVerts = int32s(d)
				} else {
					me.CornerEdges = int32s(d)
				}
			}
		}
		if err := checkBakedMesh(me, m.Vertices, m.Polygons); err != nil {
			return nil, fmt.Errorf("the bake %d holds a damaged mesh: %w", b.ID, err)
		}
		sizes := map[string]int{"POINT": m.Vertices, "EDGE": len(me.Edges), "FACE": m.Polygons, "CORNER": len(me.CornerVerts)}
		for _, a := range m.Attributes {
			if err := b.attribute(&me.Attributes, a, sizes[a.Domain]); err != nil {
				return nil, err
			}
		}
		if me.Verts() != m.Vertices {
			return nil, fmt.Errorf("the bake %d holds a damaged mesh: it has no positions for its %d vertices", b.ID, m.Vertices)
		}
		fixSizes(me)
		if len(m.Materials) > 0 {
			src := &blend.Mesh{}
			for _, name := range m.Materials {
				var mat *blend.Material
				if name != nil {
					for _, x := range mats {
						if x != nil && x.Name == *name {
							mat = x
						}
					}
				}
				src.Materials = append(src.Materials, mat)
			}
			me.Src = src
		}
		g.Mesh = me
	}
	if p := bg.PointCloud; p != nil {
		pc := &PointCloud{}
		// The positions, first, give the number of points.
		n := -1
		for _, positions := range []bool{true, false} {
			for _, a := range p.Attributes {
				if (a.Name == "position") != positions {
					continue
				}
				if err := b.attribute(&pc.Attributes, a, n); err != nil {
					return nil, err
				}
			}
			n = pc.Size(Point)
		}
		g.Points = pc
	}
	if c := bg.Curves; c != nil {
		cv := &Curves{CurveOffsets: []int32{0}}
		if c.CurveOffsets != nil {
			d, err := b.blob(*c.CurveOffsets)
			if err != nil {
				return nil, err
			}
			cv.CurveOffsets = int32s(d)
			if err := checkOffsets(cv.CurveOffsets, cv.Size(Point)); err != nil {
				return nil, fmt.Errorf("the bake %d holds damaged curves: %w", b.ID, err)
			}
		}
		for _, a := range c.Attributes {
			n := cv.Size(Point)
			if a.Domain == "CURVE" {
				n = cv.Size(Curve)
			}
			if err := b.attribute(&cv.Attributes, a, n); err != nil {
				return nil, err
			}
		}
		g.Curves = cv
	}
	if in := bg.Instances; in != nil {
		inst := &Instances{}
		if in.Instances < 0 {
			return nil, fmt.Errorf("the bake %d holds %d instances", b.ID, in.Instances)
		}
		for i := range in.References {
			rg, err := b.geometry(&in.References[i], mats)
			if err != nil {
				return nil, err
			}
			inst.References = append(inst.References, &Reference{Geometry: rg})
		}
		for _, a := range in.Attributes {
			if a.Name == ".reference_index" {
				d, err := b.blob(a.Data)
				if err != nil {
					return nil, err
				}
				inst.Refs = expandInts(int32s(d), in.Instances)
				continue
			}
			if err := b.attribute(&inst.Attributes, a, in.Instances); err != nil {
				return nil, err
			}
		}
		if inst.Refs == nil {
			inst.Refs = make([]int32, in.Instances)
		}
		if err := checkIndices(inst.Refs, len(inst.References)); err != nil || len(inst.Refs) != in.Instances {
			return nil, fmt.Errorf("the bake %d holds damaged instances: %d references for %d instances of %d geometries", b.ID, len(inst.Refs), in.Instances, len(inst.References))
		}
		g.Instances = inst
	}
	return g, nil
}

// checkBakedMesh reports what of a mesh read from a bake, of verts vertices and faces faces, does not fit the rest, as in a damaged file.
func checkBakedMesh(m *Mesh, verts, faces int) error {
	if verts < 0 || faces < 0 || m.Faces() != faces {
		return fmt.Errorf("it counts %d vertices and %d faces and holds %d faces", verts, faces, m.Faces())
	}
	if err := checkOffsets(m.FaceOffsets, len(m.CornerVerts)); err != nil {
		return err
	}
	if err := checkIndices(m.CornerVerts, verts); err != nil {
		return fmt.Errorf("a corner's vertex: %w", err)
	}
	for i, e := range m.Edges {
		if err := checkIndices(e[:], verts); err != nil {
			return fmt.Errorf("edge %d: %w", i, err)
		}
	}
	if m.CornerEdges == nil {
		return nil
	}
	if len(m.CornerEdges) != len(m.CornerVerts) {
		return fmt.Errorf("it has edges for %d of its %d corners", len(m.CornerEdges), len(m.CornerVerts))
	}
	if err := checkIndices(m.CornerEdges, len(m.Edges)); err != nil {
		return fmt.Errorf("a corner's edge: %w", err)
	}
	return nil
}

// checkOffsets reports offsets that do not rise from 0 to n.
func checkOffsets(offsets []int32, n int) error {
	if len(offsets) == 0 || offsets[0] != 0 || int(offsets[len(offsets)-1]) != n || !slices.IsSorted(offsets) {
		return fmt.Errorf("its offsets do not rise from 0 to %d", n)
	}
	return nil
}

// checkIndices reports the first index that is not one of n elements.
func checkIndices(is []int32, n int) error {
	for _, i := range is {
		if i < 0 || int(i) >= n {
			return fmt.Errorf("the index %d is not one of %d elements", i, n)
		}
	}
	return nil
}

// fixSizes leaves a mesh read from a bake with every builtin array, the position first, as long as its domain.
func fixSizes(m *Mesh) {
	if m.CornerEdges == nil && len(m.CornerVerts) > 0 {
		m.CornerEdges = MeshCornerEdges(m)
	}
}

// attribute adds the baked attribute a to as, unless it is internal (a name starting with a dot, such as a selection); it holds n values, a single one being repeated, or any number when n is negative.
func (b *Bake) attribute(as *Attributes, a bakeAttr, n int) error {
	if strings.HasPrefix(a.Name, ".") && !strings.HasPrefix(a.Name, ".bake") {
		return nil
	}
	d, ok := DomainByName(strings.ToLower(a.Domain))
	dt, ok2 := DataTypeByName(a.Type)
	// Byte colours are left out: how their bytes map to colours has not been observed.
	if !ok || !ok2 || dt == DString || dt == DByteColor {
		return nil
	}
	raw, err := b.blob(a.Data)
	if err != nil {
		return err
	}
	arr := blobArray(dt, raw)
	if a.Storage == "SINGLE" {
		if arr.Len() == 0 {
			return fmt.Errorf("the bake %d has no value for the attribute %s", b.ID, a.Name)
		}
		arr = arr.Expand(max(n, 0))
	}
	if n >= 0 && arr.Len() != n {
		return fmt.Errorf("the bake %d has %d values of the attribute %s for %d elements", b.ID, arr.Len(), a.Name, n)
	}
	as.Set(&Attribute{Name: b.attrName(a.Name), Domain: d, DataType: dt, Data: arr})
	return nil
}

// attrName is the name an attribute of the bake is read as: an attribute the bake made to hold a field item (.bake_<n>) becomes anonymous, so it does not reach the output.
func (b *Bake) attrName(name string) string {
	if strings.HasPrefix(name, ".bake") {
		return fmt.Sprintf("%sbake%d%s", AnonymousPrefix, b.ID, name)
	}
	return name
}

// blobArray reads little-endian values of data type dt.
func blobArray(dt DataType, raw []byte) *Array {
	le := binary.LittleEndian
	var vals []float32
	switch dt {
	case DBool, DInt8:
		for _, c := range raw {
			if dt == DInt8 {
				vals = append(vals, float32(int8(c)))
			} else if c != 0 {
				vals = append(vals, 1)
			} else {
				vals = append(vals, 0)
			}
		}
	case DInt16x2:
		for i := 0; i+2 <= len(raw); i += 2 {
			vals = append(vals, float32(int16(le.Uint16(raw[i:]))))
		}
	case DInt, DInt2:
		ints := int32s(raw)
		out := NewArray(dt.Type(), len(ints)/dt.Components())
		if dt == DInt {
			copy(out.I, ints)
			return out
		}
		for i := range out.Len() {
			out.I[i*3], out.I[i*3+1] = ints[2*i], ints[2*i+1]
		}
		return out
	default:
		for i := 0; i+4 <= len(raw); i += 4 {
			vals = append(vals, math.Float32frombits(le.Uint32(raw[i:])))
		}
	}
	return fromValues(dt, vals)
}

func int32s(raw []byte) []int32 {
	out := make([]int32, len(raw)/4)
	for i := range out {
		out[i] = int32(binary.LittleEndian.Uint32(raw[4*i:]))
	}
	return out
}

// expandInts repeats a single value n times.
func expandInts(v []int32, n int) []int32 {
	if len(v) == 1 && n != 1 {
		out := make([]int32, n)
		for i := range out {
			out[i] = v[0]
		}
		return out
	}
	return v
}
