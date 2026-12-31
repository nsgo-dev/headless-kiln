package usdread

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

// crateWriter collects the tables of a crate, its values written to buf as they come.
type crateWriter struct {
	buf []byte
	err error

	tokens   []string
	tokenAt  map[string]uint32
	strings  []uint32
	stringAt map[uint32]uint32 // by token
	fields   []crateWriteField
	fieldAt  map[crateWriteField]uint32
	sets     []uint32
	setAt    map[string]uint32
	nodes    []crateWriteNode
	specs    [3][]int32
	// valueAt finds a value written before by the hash of its type and bytes.
	valueAt map[[sha256.Size]byte]uint64
}

type crateWriteField struct {
	name uint32
	rep  uint64
}

// crateWriteNode is a path: the element it adds to its parent and the paths below it.
type crateWriteNode struct {
	text string
	prop bool
	kids []int
	at   map[string]int
}

// EncodeCrate writes l as a binary USD layer of version 0.8.0, which every OpenUSD since 2018 reads. It writes what a Layer holds, which is all Kiln's exporters write as text, and fails on composition arcs and metadata it has no type for. The same layer always gives the same bytes.
func EncodeCrate(l *Layer) ([]byte, error) {
	w := newCrateWriter(l)
	if w.err != nil {
		return nil, fmt.Errorf("binary USD: %w", w.err)
	}
	w.sections()
	return w.buf, nil
}

// newCrateWriter returns a writer that has written l's values and collected its tables.
func newCrateWriter(l *Layer) *crateWriter {
	w := &crateWriter{
		buf:      make([]byte, 88),
		tokenAt:  map[string]uint32{},
		stringAt: map[uint32]uint32{},
		fieldAt:  map[crateWriteField]uint32{},
		setAt:    map[string]uint32{},
		valueAt:  map[[sha256.Size]byte]uint64{},
		nodes:    []crateWriteNode{{at: map[string]int{}}},
	}
	copy(w.buf, crateMagic)
	copy(w.buf[8:], []byte{0, 8, 0})
	// A property's name is written as its token's index negated, so the first token must be none's; OpenUSD writes this one.
	w.token(";-)")
	var fs []uint32
	w.meta(&fs, "the layer", l.Meta)
	if subs := l.Meta["subLayers"]; len(subs.Items) > 0 {
		body := binary.LittleEndian.AppendUint64(nil, uint64(len(subs.Items)))
		offsets := slices.Clone(body)
		for _, s := range subs.Items {
			body = binary.LittleEndian.AppendUint32(body, w.str(s.Str))
			offsets = appendLayerOffset(offsets)
		}
		w.field(&fs, "subLayers", w.store(ctStringVector, body, 1))
		w.field(&fs, "subLayerOffsets", w.store(ctLayerOffsets, offsets, 1))
	}
	w.children(&fs, l.Prims)
	w.spec(0, specPseudoRoot, fs)
	for _, p := range l.Prims {
		w.prim(0, p)
	}
	return w
}

func (w *crateWriter) fail(format string, args ...any) {
	if w.err == nil {
		w.err = fmt.Errorf(format, args...)
	}
}

func (w *crateWriter) token(s string) uint32 {
	i, ok := w.tokenAt[s]
	if !ok {
		if strings.IndexByte(s, 0) >= 0 {
			w.fail("%q holds a zero byte", s)
		}
		i = uint32(len(w.tokens))
		w.tokenAt[s] = i
		w.tokens = append(w.tokens, s)
	}
	return i
}

func (w *crateWriter) str(s string) uint32 {
	t := w.token(s)
	i, ok := w.stringAt[t]
	if !ok {
		i = uint32(len(w.strings))
		w.stringAt[t] = i
		w.strings = append(w.strings, t)
	}
	return i
}

func inlined(t crateType, x uint32) uint64 {
	return repInlined | uint64(t)<<48 | uint64(x)
}

func (w *crateWriter) tokenRep(s string) uint64 { return inlined(ctToken, w.token(s)) }

// store writes body as a value of type t at a multiple of align bytes, once for all equal ones, and returns its rep.
func (w *crateWriter) store(t crateType, body []byte, align int, flags ...uint64) uint64 {
	rep := uint64(t) << 48
	for _, f := range flags {
		rep |= f
	}
	h := sha256.New()
	h.Write(binary.LittleEndian.AppendUint64(nil, rep))
	h.Write(body)
	key := [sha256.Size]byte(h.Sum(nil))
	if r, ok := w.valueAt[key]; ok {
		return r
	}
	for len(w.buf)%align != 0 {
		w.buf = append(w.buf, 0)
	}
	rep |= uint64(len(w.buf))
	w.buf = append(w.buf, body...)
	w.valueAt[key] = rep
	return rep
}

func (w *crateWriter) field(fs *[]uint32, name string, rep uint64) {
	f := crateWriteField{w.token(name), rep}
	i, ok := w.fieldAt[f]
	if !ok {
		i = uint32(len(w.fields))
		w.fieldAt[f] = i
		w.fields = append(w.fields, f)
	}
	*fs = append(*fs, i)
}

// node returns the path that element text adds to parent.
func (w *crateWriter) node(parent int, text string, prop bool) int {
	key := text
	if prop {
		key = "." + text
	}
	if i, ok := w.nodes[parent].at[key]; ok {
		return i
	}
	i := len(w.nodes)
	w.nodes = append(w.nodes, crateWriteNode{text: text, prop: prop, at: map[string]int{}})
	w.nodes[parent].at[key] = i
	w.nodes[parent].kids = append(w.nodes[parent].kids, i)
	return i
}

// path returns the index of the absolute prim or property path p.
func (w *crateWriter) path(p string) uint32 {
	prim, prop := splitProp(p)
	if !strings.HasPrefix(prim, "/") || strings.ContainsAny(p, "[]{}") {
		w.fail("%q is not the path of a prim or property", p)
		return 0
	}
	at := 0
	for _, s := range strings.Split(strings.Trim(prim, "/"), "/") {
		if s != "" {
			at = w.node(at, s, false)
		}
	}
	if prop != "" {
		at = w.node(at, prop, true)
	}
	return uint32(at)
}

func (w *crateWriter) spec(path int, kind int32, fields []uint32) {
	var key []byte
	for _, f := range fields {
		key = binary.LittleEndian.AppendUint32(key, f)
	}
	set, ok := w.setAt[string(key)]
	if !ok {
		set = uint32(len(w.sets))
		w.setAt[string(key)] = set
		w.sets = append(append(w.sets, fields...), crateNoIndex)
	}
	w.specs[0] = append(w.specs[0], int32(path))
	w.specs[1] = append(w.specs[1], int32(set))
	w.specs[2] = append(w.specs[2], kind)
}

// tokenVector writes names as field name, unless there are none.
func (w *crateWriter) tokenVector(fs *[]uint32, name string, names []string) {
	if len(names) > 0 {
		w.field(fs, name, w.store(ctTokenVector, w.indexList(names, w.token), 1))
	}
}

// indexList is the count of names and the index each has.
func (w *crateWriter) indexList(names []string, index func(string) uint32) []byte {
	body := binary.LittleEndian.AppendUint64(nil, uint64(len(names)))
	for _, n := range names {
		body = binary.LittleEndian.AppendUint32(body, index(n))
	}
	return body
}

func (w *crateWriter) children(fs *[]uint32, prims []*Prim) {
	names := make([]string, len(prims))
	for i, p := range prims {
		names[i] = p.Name
	}
	w.tokenVector(fs, "primChildren", names)
}

// prim writes p under the path parent, a prim's or a variant's.
func (w *crateWriter) prim(parent int, p *Prim) {
	at := w.node(parent, p.Name, false)
	specifier := slices.Index([]string{"def", "over", "class"}, p.Specifier)
	if specifier < 0 {
		w.fail("prim %s has the specifier %q", p.Name, p.Specifier)
		return
	}
	var fs []uint32
	w.field(&fs, "specifier", inlined(ctSpecifier, uint32(specifier)))
	if p.Type != "" {
		w.field(&fs, "typeName", w.tokenRep(p.Type))
	}
	w.primBody(at, specPrim, fs, p)
}

// primBody writes what p, a prim or a variant, holds as the spec of kind at path at, after the fields fs.
func (w *crateWriter) primBody(at int, kind int32, fs []uint32, p *Prim) {
	if len(p.Arcs) > 0 {
		w.fail("prim %s has %s arcs, which are not written", p.Name, p.Arcs[0])
	}
	w.meta(&fs, "prim "+p.Name, p.Meta)
	w.refs(&fs, "references", ctReferenceListOp, p.Refs, false)
	w.refs(&fs, "payload", ctPayloadListOp, p.Refs, true)
	w.tokenVector(&fs, "properties", p.AttrOrder)
	w.children(&fs, p.Children)
	w.tokenVector(&fs, "variantSetChildren", p.VariantOrder)
	w.spec(at, kind, fs)
	for _, name := range p.AttrOrder {
		w.attr(w.node(at, name, true), p.Attrs[name])
	}
	for _, set := range p.VariantOrder {
		names := slices.Sorted(maps.Keys(p.Variants[set]))
		var fs []uint32
		w.tokenVector(&fs, "variantChildren", names)
		w.spec(w.node(at, "{"+set+"=}", false), specVariantSet, fs)
		for _, n := range names {
			var fs []uint32
			w.field(&fs, "specifier", inlined(ctSpecifier, 1))
			w.primBody(w.node(at, "{"+set+"="+n+"}", false), specVariant, fs, p.Variants[set][n])
		}
	}
	for _, c := range p.Children {
		w.prim(at, c)
	}
}

func appendLayerOffset(b []byte) []byte {
	b = binary.LittleEndian.AppendUint64(b, math.Float64bits(0))
	return binary.LittleEndian.AppendUint64(b, math.Float64bits(1))
}

// listOps maps the list operations the text format names to the bits a crate marks their items with; a list without one replaces every weaker one.
var listOps = map[string]byte{"": 1 | 1<<1, "add": 1 << 2, "prepend": 1 << 5, "append": 1 << 6}

// listOpHeader starts a list operation's body, false for one that is not written.
func (w *crateWriter) listOpHeader(what, op string) []byte {
	bit, ok := listOps[op]
	if !ok {
		w.fail("%s is written with %s, which is not written", what, op)
	}
	return []byte{bit}
}

// refs writes the references, or payloads, among refs.
func (w *crateWriter) refs(fs *[]uint32, name string, t crateType, refs []Ref, payload bool) {
	var body []byte
	n := 0
	op := ""
	for _, r := range refs {
		if r.Payload != payload {
			continue
		}
		if n++; n == 1 {
			op = r.Op
			body = append(w.listOpHeader(name, op), make([]byte, 8)...)
		} else if r.Op != op {
			w.fail("%s are written with both %q and %q", name, op, r.Op)
		}
		body = binary.LittleEndian.AppendUint32(body, w.str(r.Raw))
		target := uint32(crateNoIndex)
		if r.Target != "" {
			target = w.path(r.Target)
		}
		body = binary.LittleEndian.AppendUint32(body, target)
		body = appendLayerOffset(body)
		if !payload {
			body = binary.LittleEndian.AppendUint64(body, 0) // no custom data
		}
	}
	if n > 0 {
		binary.LittleEndian.PutUint64(body[1:], uint64(n))
		w.field(fs, name, w.store(t, body, 1))
	}
}

// metaTypes gives the type of each metadata field that is written.
var metaTypes = map[string]string{
	"active": "bool", "instanceable": "bool", "hidden": "bool",
	"kind": "token", "interpolation": "token", "colorSpace": "token", "connectability": "token", "renderType": "token", "bindMaterialAs": "token", "defaultPrim": "token", "upAxis": "token",
	"doc": "string", "comment": "string", "displayName": "string", "displayGroup": "string",
	"elementSize": "int", "unauthoredValuesIndex": "int",
	"metersPerUnit": "double", "kilogramsPerUnit": "double", "startTimeCode": "double", "endTimeCode": "double", "timeCodesPerSecond": "double", "framesPerSecond": "double",
	"customData": "dictionary", "customLayerData": "dictionary", "assetInfo": "dictionary",
	"allowedTokens": "token[]",
}

// meta writes the metadata m of what, in the order of its names.
func (w *crateWriter) meta(fs *[]uint32, what string, m map[string]Value) {
	for _, name := range slices.Sorted(maps.Keys(m)) {
		v := m[name]
		switch name {
		case "subLayers":
		case "apiSchemas", "variantSets":
			t, field, index := ctTokenListOp, name, w.token
			if name == "variantSets" {
				t, field, index = ctStringListOp, "variantSetNames", w.str
			}
			w.field(fs, field, w.store(t, append(w.listOpHeader(name, v.Op), w.indexList(tokens(&v), index)...), 1))
		case "variants":
			body := binary.LittleEndian.AppendUint64(nil, uint64(len(v.Dict)))
			for _, set := range slices.Sorted(maps.Keys(v.Dict)) {
				sel := v.Dict[set]
				body = binary.LittleEndian.AppendUint32(body, w.str(set))
				body = binary.LittleEndian.AppendUint32(body, w.str(sel.Text()))
			}
			w.field(fs, "variantSelection", w.store(ctVariantSelections, body, 1))
		default:
			typ, ok := metaTypes[name]
			if !ok {
				w.fail("%s has metadata %s, whose type is not known", what, name)
				continue
			}
			if name == "doc" {
				name = "documentation"
			}
			w.field(fs, name, w.value(what+" metadata "+name, typ, &v))
		}
	}
}

func (w *crateWriter) attr(at int, a *Attr) {
	var fs []uint32
	custom, uniform := uint32(0), uint32(0)
	if a.Custom {
		custom = 1
	}
	// A relationship is always uniform.
	if a.Uniform || a.Rel {
		uniform = 1
	}
	if !a.Rel {
		typ := a.Type
		if a.Array {
			typ += "[]"
		}
		w.field(&fs, "typeName", w.tokenRep(typ))
		if a.Default != nil {
			w.field(&fs, "default", w.value(a.Name, typ, a.Default))
		}
		if a.Samples != nil {
			w.field(&fs, "timeSamples", w.timeSamples(a.Name, typ, a.Samples))
		}
	}
	w.field(&fs, "custom", inlined(ctBool, custom))
	w.field(&fs, "variability", inlined(ctVariability, uniform))
	w.meta(&fs, a.Name, a.Meta)
	w.pathList(&fs, "connectionPaths", a.Connect)
	w.pathList(&fs, "targetPaths", a.Targets)
	kind := int32(specAttribute)
	if a.Rel {
		kind = specRelationship
	}
	w.spec(at, kind, fs)
}

func (w *crateWriter) pathList(fs *[]uint32, name string, paths []string) {
	if len(paths) > 0 {
		w.field(fs, name, w.store(ctPathListOp, append(w.listOpHeader(name, ""), w.indexList(paths, w.path)...), 1))
	}
}

func (w *crateWriter) timeSamples(what, typ string, s *Value) uint64 {
	times := binary.LittleEndian.AppendUint64(nil, uint64(len(s.Times)))
	for _, t := range s.Times {
		times = binary.LittleEndian.AppendUint64(times, math.Float64bits(t))
	}
	// Each of the two offsets leads past itself, to the rep of the times and to the values' count and reps.
	body := binary.LittleEndian.AppendUint64(nil, 8)
	body = binary.LittleEndian.AppendUint64(body, w.store(ctDoubleVector, times, 1))
	body = binary.LittleEndian.AppendUint64(body, 8)
	body = binary.LittleEndian.AppendUint64(body, uint64(len(s.Items)))
	for i := range s.Items {
		body = binary.LittleEndian.AppendUint64(body, w.value(what, typ, &s.Items[i]))
	}
	return w.store(ctTimeSamples, body, 1)
}

// crateTypes gives the type of the values of each value type the text format names, the roles of a vector (point3f, color3f) sharing theirs.
var crateTypes = map[string]crateType{
	"bool": ctBool, "uchar": ctUChar, "int": ctInt, "uint": ctUInt, "int64": ctInt64, "uint64": ctUInt64, "half": ctHalf, "float": ctFloat, "double": ctDouble,
	"string": ctString, "token": ctToken, "asset": ctAsset, "matrix2d": ctMatrix2d, "matrix3d": ctMatrix3d, "matrix4d": ctMatrix4d, "frame4d": ctMatrix4d, "quatd": ctQuatd, "quatf": ctQuatf, "quath": ctQuath,
	"int2": ctVec2i, "int3": ctVec3i, "int4": ctVec4i, "dictionary": ctDictionary,
}

// crateTypeNames names each type as a dictionary entry's declaration does.
var crateTypeNames = map[crateType]string{}

func init() {
	defer func() {
		for _, n := range slices.Sorted(maps.Keys(crateTypes)) {
			// The plain name of a vector or matrix comes before those of its roles.
			if t := crateTypes[n]; crateTypeNames[t] == "" || strings.HasPrefix(n, "double") || strings.HasPrefix(n, "float") || strings.HasPrefix(n, "half") || strings.HasPrefix(n, "matrix") {
				crateTypeNames[t] = n
			}
		}
	}()
	for _, p := range []struct {
		suffix  string
		vectors [3]crateType
		names   [3]string
	}{
		{"d", [3]crateType{ctVec2d, ctVec3d, ctVec4d}, [3]string{"double2", "double3", "double4"}},
		{"f", [3]crateType{ctVec2f, ctVec3f, ctVec4f}, [3]string{"float2", "float3", "float4"}},
		{"h", [3]crateType{ctVec2h, ctVec3h, ctVec4h}, [3]string{"half2", "half3", "half4"}},
	} {
		for i, n := range p.names {
			crateTypes[n] = p.vectors[i]
		}
		crateTypes["texCoord2"+p.suffix] = p.vectors[0]
		for _, role := range []string{"point3", "vector3", "normal3", "color3", "texCoord3"} {
			crateTypes[role+p.suffix] = p.vectors[1]
		}
		crateTypes["color4"+p.suffix] = p.vectors[2]
	}
}

// value writes v as a value of type typ of attribute or field what and returns its rep.
func (w *crateWriter) value(what, typ string, v *Value) uint64 {
	elem, array := strings.CutSuffix(typ, "[]")
	t, ok := crateTypes[elem]
	if !ok {
		w.fail("%s has type %s, which is not written", what, typ)
		return 0
	}
	if v.Kind == KindToken && v.Str == "None" {
		return inlined(ctValueBlock, 0)
	}
	switch {
	case t == ctDictionary:
		return w.dict(what, v)
	case t == ctString || t == ctToken || t == ctAsset:
		if array {
			if len(v.Items) == 0 {
				return repArray | uint64(t)<<48
			}
			index := w.str
			if t == ctToken {
				index = w.token
			}
			return w.store(t, w.indexList(tokens(v), index), 8, repArray)
		}
		if t == ctString {
			return inlined(t, w.str(v.Text()))
		}
		return inlined(t, w.token(v.Text()))
	}
	nm, _ := crateNumeric(t)
	ns := v.Floats()
	if t == ctBool && !array && v.Kind == KindToken {
		ns = []float64{0}
		if v.Str == "true" {
			ns[0] = 1
		}
	}
	if len(ns)%nm.width != 0 || !array && len(ns) != nm.width || ns == nil && v.Kind != KindList {
		w.fail("%s holds %d numbers, not %ss", what, len(ns), typ)
		return 0
	}
	if array {
		if len(ns) == 0 {
			return repArray | uint64(t)<<48
		}
		return w.array(t, nm, ns)
	}
	if x, ok := inlineNumbers(t, nm, ns); ok {
		return inlined(t, x)
	}
	return w.store(t, appendNumbers(nil, nm, ns), 1)
}

// inlineNumbers returns the bits value ns of type t takes in a rep, false when it does not fit there.
func inlineNumbers(t crateType, nm crateNumbers, ns []float64) (uint32, bool) {
	if alwaysInline(t) {
		return binary.LittleEndian.Uint32(append(appendNumbers(nil, nm, ns), 0, 0, 0)), true
	}
	if nm.width == 1 {
		v := ns[0]
		switch nm.scalar {
		case ctDouble:
			return math.Float32bits(float32(v)), float64(float32(v)) == v
		case ctInt64:
			return uint32(int32(v)), v >= math.MinInt32 && v <= math.MaxInt32
		}
		return uint32(v), v >= 0 && v <= math.MaxUint32
	}
	if nm.quat {
		return 0, false
	}
	small := func(v float64) (byte, bool) {
		return byte(int8(v)), v >= math.MinInt8 && v <= math.MaxInt8 && v == math.Trunc(v)
	}
	var b [4]byte
	if t >= ctMatrix2d && t <= ctMatrix4d {
		side := int(t-ctMatrix2d) + 2
		for i, v := range ns {
			ok := v == 0
			if i%(side+1) == 0 {
				b[i/(side+1)], ok = small(v)
			}
			if !ok {
				return 0, false
			}
		}
		return binary.LittleEndian.Uint32(b[:]), true
	}
	for i, v := range ns {
		var ok bool
		if b[i], ok = small(v); !ok {
			return 0, false
		}
	}
	return binary.LittleEndian.Uint32(b[:]), true
}

// floatToHalf rounds v to the nearest IEEE 754 half, ties to even.
func floatToHalf(v float64) uint16 {
	var sign uint16
	if math.Signbit(v) {
		sign, v = 0x8000, -v
	}
	switch {
	case math.IsNaN(v):
		return sign | 0x7E00
	case v >= 65520:
		return sign | 0x7C00
	case v < 0x1p-14:
		return sign | uint16(math.RoundToEven(math.Ldexp(v, 24)))
	}
	f, e := math.Frexp(v) // v = f·2^e, f in [0.5, 1), whose leading bit carries into the exponent
	return sign | uint16((e+13)<<10+int(math.RoundToEven(math.Ldexp(f, 11))))
}

// appendNumbers appends ns as nm stores them.
func appendNumbers(b []byte, nm crateNumbers, ns []float64) []byte {
	put := func(v float64) {
		switch nm.scalar {
		case ctBool, ctUChar:
			b = append(b, byte(v))
		case ctInt:
			b = binary.LittleEndian.AppendUint32(b, uint32(int32(v)))
		case ctUInt:
			b = binary.LittleEndian.AppendUint32(b, uint32(v))
		case ctInt64:
			b = binary.LittleEndian.AppendUint64(b, uint64(int64(v)))
		case ctUInt64:
			b = binary.LittleEndian.AppendUint64(b, uint64(v))
		case ctHalf:
			b = binary.LittleEndian.AppendUint16(b, floatToHalf(v))
		case ctFloat:
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(v)))
		default:
			b = binary.LittleEndian.AppendUint64(b, math.Float64bits(v))
		}
	}
	for i := range ns {
		if nm.quat {
			// The real part goes last.
			put(ns[i&^3|(i+1)&3])
			continue
		}
		put(ns[i])
	}
	return b
}

// array writes a numeric array, as OpenUSD does: integers coded and packed, single floating point numbers as integers when they all are, or as indices of the few values they take, and the rest as they are.
func (w *crateWriter) array(t crateType, nm crateNumbers, ns []float64) uint64 {
	const (
		minCompressed = 16
		maxTable      = 1024
	)
	count := binary.LittleEndian.AppendUint64(nil, uint64(len(ns)/nm.width))
	coded := func(head []byte, ints []int32) uint64 {
		b := encodeInts(ints)
		return w.store(t, append(binary.LittleEndian.AppendUint64(head, uint64(len(b))), b...), 1, repArray, repCompressed)
	}
	whole := nm.width == 1 && len(ns) >= minCompressed
	switch nm.scalar {
	case ctInt, ctUInt:
		if whole {
			ints := make([]int32, len(ns))
			for i, v := range ns {
				if ints[i] = int32(v); nm.scalar == ctUInt {
					ints[i] = int32(uint32(v))
				}
			}
			return coded(count, ints)
		}
	case ctHalf, ctFloat, ctDouble:
		if !whole {
			break
		}
		ints := make([]int32, 0, len(ns))
		for _, v := range ns {
			if !(v >= math.MinInt32 && v <= math.MaxInt32 && v == math.Trunc(v)) || v == 0 && math.Signbit(v) {
				break
			}
			ints = append(ints, int32(v))
		}
		if len(ints) == len(ns) {
			return coded(append(count, 'i'), ints)
		}
		at := map[float64]int32{}
		var table []float64
		ints = ints[:0]
		for _, v := range ns {
			i, ok := at[v]
			if !ok || math.IsNaN(v) {
				if len(table) == min(len(ns)/4, maxTable) {
					break
				}
				i = int32(len(table))
				at[v] = i
				table = append(table, v)
			}
			ints = append(ints, i)
		}
		if len(ints) == len(ns) {
			head := binary.LittleEndian.AppendUint32(append(count, 't'), uint32(len(table)))
			return coded(appendNumbers(head, nm, table), ints)
		}
	}
	return w.store(t, appendNumbers(slices.Grow(count, len(ns)*nm.size), nm, ns), 8, repArray)
}

func (w *crateWriter) dict(what string, v *Value) uint64 {
	if len(v.Dict) == 0 {
		return inlined(ctDictionary, 0)
	}
	body := binary.LittleEndian.AppendUint64(nil, uint64(len(v.Dict)))
	for _, k := range slices.Sorted(maps.Keys(v.Dict)) {
		it := v.Dict[k]
		body = binary.LittleEndian.AppendUint32(body, w.str(k))
		body = binary.LittleEndian.AppendUint64(body, 8) // the offset to the rep, which follows
		body = binary.LittleEndian.AppendUint64(body, w.value(what+"."+k, it.Type, &it))
	}
	return w.store(ctDictionary, body, 1)
}

// sections writes the tables and their table of contents.
func (w *crateWriter) sections() {
	le := binary.LittleEndian
	var toc []byte
	section := func(name string, body ...[]byte) {
		toc = append(append(toc, name...), make([]byte, 16-len(name))...)
		toc = le.AppendUint64(toc, uint64(len(w.buf)))
		n := 0
		for _, b := range body {
			w.buf = append(w.buf, b...)
			n += len(b)
		}
		toc = le.AppendUint64(toc, uint64(n))
	}
	u64 := func(n int) []byte { return le.AppendUint64(nil, uint64(n)) }
	block := func(b []byte) []byte { return append(u64(len(b)), b...) }
	signed := func(v []uint32) []int32 {
		out := make([]int32, len(v))
		for i, x := range v {
			out[i] = int32(x)
		}
		return out
	}

	// The paths go depth first, each telling where the next one is: jump -1 for a child, 0 for a sibling, both for a child with the sibling that many further on, -2 for neither.
	var index, elem, jump []int32
	var walk func(i int, sibling bool)
	walk = func(i int, sibling bool) {
		n := &w.nodes[i]
		at := len(index)
		tok := int32(0)
		if i > 0 {
			tok = int32(w.token(n.text))
		}
		if n.prop {
			tok = -tok
		}
		index, elem, jump = append(index, int32(i)), append(elem, tok), append(jump, -2)
		for k, c := range n.kids {
			walk(c, k < len(n.kids)-1)
		}
		switch {
		case sibling && len(n.kids) > 0:
			jump[at] = int32(len(index) - at)
		case sibling:
			jump[at] = 0
		case len(n.kids) > 0:
			jump[at] = -1
		}
	}
	walk(0, false)

	var text []byte
	for _, t := range w.tokens {
		text = append(append(text, t...), 0)
	}
	section("TOKENS", u64(len(w.tokens)), u64(len(text)), block(fastCompress(text)))
	strs := u64(len(w.strings))
	for _, s := range w.strings {
		strs = le.AppendUint32(strs, s)
	}
	section("STRINGS", strs)
	names := make([]int32, len(w.fields))
	var reps []byte
	for i, f := range w.fields {
		names[i] = int32(f.name)
		reps = le.AppendUint64(reps, f.rep)
	}
	section("FIELDS", u64(len(w.fields)), block(encodeInts(names)), block(fastCompress(reps)))
	section("FIELDSETS", u64(len(w.sets)), block(encodeInts(signed(w.sets))))
	section("PATHS", u64(len(w.nodes)), u64(len(index)), block(encodeInts(index)), block(encodeInts(elem)), block(encodeInts(jump)))
	section("SPECS", u64(len(w.specs[0])), block(encodeInts(w.specs[0])), block(encodeInts(w.specs[1])), block(encodeInts(w.specs[2])))
	le.PutUint64(w.buf[16:], uint64(len(w.buf)))
	w.buf = append(append(w.buf, u64(len(toc)/32)...), toc...)
}
