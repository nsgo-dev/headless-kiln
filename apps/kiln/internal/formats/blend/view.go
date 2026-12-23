package blend

import (
	"math"
	"slices"
)

// Value is a typed view of one struct in a block: its bytes read through the SDNA struct the file gives it, so fields are found by name rather than by an offset fixed to one Blender version. The zero Value is invalid; every read of it, or of a field it lacks, returns the zero value.
type Value struct {
	f     *File
	block *Block
	st    *Struct
	data  []byte
	// reads, when set, records the fields reads through the value find (Recording).
	reads map[string]bool
}

// Recording returns v recording in reads the name of each of its fields a read through it finds, as an evaluator reads a modifier's settings; the values its accessors return, such as Sub's and Get's, do not record.
func (v Value) Recording(reads map[string]bool) Value {
	v.reads = reads
	return v
}

// View returns the first struct of block b; Elems returns all of them.
func (f *File) View(b *Block) Value {
	if b == nil {
		return Value{}
	}
	if g := f.of(b); g != f {
		return g.View(b)
	}
	st := f.Struct(b)
	if st == nil || st.Size == 0 || len(b.Data) < st.Size {
		return Value{f: f, block: b}
	}
	return Value{f: f, block: b, st: st, data: b.Data[:st.Size]}
}

// Elems returns every struct the block holds, as many as fit in its data.
func (f *File) Elems(b *Block) []Value {
	if b == nil {
		return nil
	}
	if g := f.of(b); g != f {
		return g.Elems(b)
	}
	st := f.Struct(b)
	if st == nil || st.Size == 0 {
		return nil
	}
	n := len(b.Data) / st.Size
	out := make([]Value, n)
	for i := range out {
		out[i] = Value{f: f, block: b, st: st, data: b.Data[i*st.Size : (i+1)*st.Size]}
	}
	return out
}

// ElemsAs returns every struct named name that fits in block b, laid over its data whatever struct the block's header names, for arrays whose type the pointer to them implies.
func (f *File) ElemsAs(b *Block, name string) []Value {
	if g := f.of(b); g != f {
		return g.ElemsAs(b, name)
	}
	st := f.SDNA.Lookup(name)
	if b == nil || st == nil || st.Size == 0 {
		return nil
	}
	if own := f.Struct(b); own == st {
		return f.Elems(b)
	}
	n := len(b.Data) / st.Size
	out := make([]Value, n)
	for i := range out {
		out[i] = Value{f: f, block: b, st: st, data: b.Data[i*st.Size : (i+1)*st.Size]}
	}
	return out
}

// ViewAs returns the struct named name laid over the start of block b, for data written raw whose type the pointer to it implies.
func (f *File) ViewAs(b *Block, name string) Value {
	if g := f.of(b); g != f {
		return g.ViewAs(b, name)
	}
	st := f.SDNA.Lookup(name)
	if b == nil || st == nil || len(b.Data) < st.Size {
		return Value{}
	}
	return Value{f: f, block: b, st: st, data: b.Data[:st.Size]}
}

// As returns the value's block viewed as the struct named name, for a value that starts its block and begins a larger struct, such as a node tree interface item that is a socket or a panel.
func (v Value) As(name string) Value {
	if v.f == nil {
		return Value{}
	}
	return v.f.ViewAs(v.block, name)
}

// File is the file the value was read from, nil for the zero Value.
func (v Value) File() *File { return v.f }

// Valid reports whether the value views a struct.
func (v Value) Valid() bool { return v.st != nil }

// Type is the SDNA struct name of the value, such as Object.
func (v Value) Type() string {
	if v.st == nil {
		return ""
	}
	return v.st.Name
}

// Block is the block the value lies in.
func (v Value) Block() *Block { return v.block }

// Has reports whether the struct has a field with any of the names.
func (v Value) Has(names ...string) bool { return v.st.Field(names...) != nil }

func (v Value) field(names []string) *Field {
	if v.st == nil {
		return nil
	}
	fd := v.st.Field(names...)
	if fd != nil && v.reads != nil {
		v.reads[fd.Name] = true
	}
	return fd
}

// Int reads the first element of an integer, char or floating field, truncated.
func (v Value) Int(names ...string) int64 {
	fd := v.field(names)
	if fd == nil || fd.Pointer {
		return 0
	}
	_, i := v.f.num(fd.Type, v.data[fd.Offset:fd.Offset+fd.Elem])
	return i
}

// Float reads the first element of a numeric field.
func (v Value) Float(names ...string) float64 {
	fd := v.field(names)
	if fd == nil || fd.Pointer {
		return 0
	}
	x, _ := v.f.num(fd.Type, v.data[fd.Offset:fd.Offset+fd.Elem])
	return x
}

// Floats reads every element of a numeric array field, such as loc[3] or obmat[4][4] in memory order.
func (v Value) Floats(names ...string) []float64 {
	fd := v.field(names)
	if fd == nil || fd.Pointer {
		return nil
	}
	out := make([]float64, fd.Count())
	for i := range out {
		o := fd.Offset + i*fd.Elem
		out[i], _ = v.f.num(fd.Type, v.data[o:o+fd.Elem])
	}
	return out
}

// WithNumber returns a copy of v whose numeric field name, element i of it for an array, holds x, truncated toward zero for an integer type as Blender sets an integer property from an F-curve or driver, as an animated property sets a value at a frame over what the file saved; v and the file are left as they are. It returns v unchanged when v has no such numeric field.
func (v Value) WithNumber(name string, i int, x float64) Value {
	if v.st == nil {
		return v
	}
	fd := v.st.Field(name)
	if fd == nil || fd.Pointer || i < 0 || i >= fd.Count() {
		return v
	}
	data := slices.Clone(v.data)
	b, o, n := data[fd.Offset+i*fd.Elem:], v.f.Order, math.Trunc(x)
	switch fd.Type {
	case "float":
		o.PutUint32(b, math.Float32bits(float32(x)))
	case "double":
		o.PutUint64(b, math.Float64bits(x))
	case "char", "uchar", "int8_t", "uint8_t", "bool":
		b[0] = byte(int64(n))
	case "short", "ushort", "int16_t", "uint16_t":
		o.PutUint16(b, uint16(int64(n)))
	case "int", "uint", "int32_t", "uint32_t":
		o.PutUint32(b, uint32(int64(n)))
	default:
		return v
	}
	v.data = data
	return v
}

// WithBits returns a copy of v whose integer field name holds bits in the bits mask covers and keeps the rest, as an animated boolean or enum property sets the bits of a flag field it is saved in; v and the file are left as they are. It returns v unchanged when v has no such field of one integer.
func (v Value) WithBits(name string, mask, bits uint64) Value {
	if v.st == nil {
		return v
	}
	fd := v.st.Field(name)
	if fd == nil || fd.Pointer || fd.Count() != 1 || fd.Type == "float" || fd.Type == "double" {
		return v
	}
	data := slices.Clone(v.data)
	b, o := data[fd.Offset:fd.Offset+fd.Elem], v.f.Order
	set := func(x uint64) uint64 { return x&^mask | bits&mask }
	switch fd.Elem {
	case 1:
		b[0] = byte(set(uint64(b[0])))
	case 2:
		o.PutUint16(b, uint16(set(uint64(o.Uint16(b)))))
	case 4:
		o.PutUint32(b, uint32(set(uint64(o.Uint32(b)))))
	case 8:
		o.PutUint64(b, set(o.Uint64(b)))
	default:
		return v
	}
	v.data = data
	return v
}

// String reads a char array field up to its first zero byte.
func (v Value) String(names ...string) string {
	fd := v.field(names)
	if fd == nil || fd.Pointer {
		return ""
	}
	return cString(v.data[fd.Offset : fd.Offset+fd.Size])
}

func cString(b []byte) string {
	for i, c := range b {
		if c == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

// Ptr reads the first pointer of a pointer field.
func (v Value) Ptr(names ...string) uint64 {
	fd := v.field(names)
	if fd == nil || !fd.Pointer {
		return 0
	}
	return v.f.ptr(v.data[fd.Offset:])
}

// Deref returns the block the pointer field names, nil for a null or dangling pointer. A pointer to an ID (a struct that starts with one) is looked up among the file's IDs first, any other among the data blocks of the value's own ID first.
func (v Value) Deref(names ...string) *Block {
	fd := v.field(names)
	if fd == nil || !fd.Pointer {
		return nil
	}
	p := v.f.ptr(v.data[fd.Offset:])
	if v.f.isID(fd.Type) {
		return v.f.ResolveID(p)
	}
	return v.f.Resolve(v.block, p)
}

// DerefAt returns the block element i of the pointer array field names points to, such as one of a point cache frame's data arrays (void *data[8]); nil for a null or dangling pointer or an index out of range.
func (v Value) DerefAt(i int, names ...string) *Block {
	fd := v.field(names)
	if fd == nil || !fd.Pointer || i < 0 || i >= fd.Count() {
		return nil
	}
	p := v.f.ptr(v.data[fd.Offset+i*fd.Elem:])
	if v.f.isID(fd.Type) {
		return v.f.ResolveID(p)
	}
	return v.f.Resolve(v.block, p)
}

// Get returns the struct the pointer field names, viewed as the block's own struct or, for raw data, as the field's type.
func (v Value) Get(names ...string) Value {
	b := v.Deref(names...)
	if b == nil {
		return Value{}
	}
	if out := v.f.View(b); out.Valid() {
		return out
	}
	return v.f.ViewAs(b, v.field(names).Type)
}

// Sub returns an embedded struct field, such as an Object's id, as a value of its own.
func (v Value) Sub(names ...string) Value {
	fd := v.field(names)
	if fd == nil || fd.Pointer {
		return Value{}
	}
	st := v.f.SDNA.Lookup(fd.Type)
	if st == nil || st.Size > fd.Size {
		return Value{}
	}
	return Value{f: v.f, block: v.block, st: st, data: v.data[fd.Offset : fd.Offset+st.Size]}
}

// Index returns element i of an embedded struct array field, such as a CustomData's layers when stored inline.
func (v Value) Index(i int, names ...string) Value {
	fd := v.field(names)
	if fd == nil || fd.Pointer || i < 0 || i >= fd.Count() {
		return Value{}
	}
	st := v.f.SDNA.Lookup(fd.Type)
	if st == nil {
		return Value{}
	}
	o := fd.Offset + i*st.Size
	return Value{f: v.f, block: v.block, st: st, data: v.data[o : o+st.Size]}
}

// List returns the structs of the ListBase field, following each one's next pointer from first, as Blender links them: every list element starts with its next and prev pointers, so next is read at the element's start, embedded header struct or not.
func (v Value) List(names ...string) []Value {
	lb := v.Sub(names...)
	if !lb.Valid() {
		return nil
	}
	var out []Value
	seen := map[*Block]bool{}
	for b := lb.Deref("first"); b != nil && !seen[b]; {
		seen[b] = true
		el := v.f.View(b)
		if !el.Valid() || len(el.data) < v.f.PointerSize {
			break
		}
		out = append(out, el)
		b = v.f.Resolve(b, v.f.ptr(el.data))
	}
	return out
}

// Elems returns every struct of the block the pointer field names, each viewed as the field's type, such as a lattice's points.
func (v Value) Elems(names ...string) []Value {
	b := v.Deref(names...)
	if b == nil {
		return nil
	}
	return v.f.ElemsAs(b, v.field(names).Type)
}

// Int32s reads the block the pointer field names as int32s, such as a hook's vertex indices.
func (v Value) Int32s(names ...string) []int32 {
	return v.f.Int32s(v.Deref(names...))
}

// Float32s reads the block the pointer field names as float32s, such as a Corrective Smooth modifier's bind positions.
func (v Value) Float32s(names ...string) []float32 {
	return v.f.Float32s(v.Deref(names...))
}

// CString returns the string a char pointer field points to, such as an F-curve's rna_path.
func (v Value) CString(names ...string) string {
	fd := v.field(names)
	if fd == nil || !fd.Pointer {
		return ""
	}
	b := v.f.Resolve(v.block, v.f.ptr(v.data[fd.Offset:]))
	if b == nil {
		return ""
	}
	return cString(b.Data)
}

// Array returns the structs a pointer array field points to, as Blender 4.4 and later store an action's layers, slots and channel bags: field is a T **name, a block of count pointers each naming a T.
func (v Value) Array(field, count string) []Value {
	fd := v.field([]string{field})
	arr := v.Deref(field)
	if fd == nil || arr == nil {
		return nil
	}
	ptrs := v.f.Pointers(arr)
	ptrs = ptrs[:min(len(ptrs), max(0, int(v.Int(count))))]
	out := make([]Value, 0, len(ptrs))
	for _, p := range ptrs {
		var b *Block
		if v.f.isID(fd.Type) {
			b = v.f.ResolveID(p)
		} else {
			b = v.f.Resolve(arr, p)
		}
		if b == nil {
			continue
		}
		el := v.f.View(b)
		if !el.Valid() || el.Type() != fd.Type {
			el = v.f.ViewAs(b, fd.Type)
		}
		if el.Valid() {
			out = append(out, el)
		}
	}
	return out
}

// IDName returns the name of the ID a value holds, without its two-letter code: Cube for OBCube.
func (v Value) IDName() string {
	id := v.Sub("id")
	if !id.Valid() {
		return ""
	}
	n := id.String("name")
	if len(n) < 2 {
		return n
	}
	return n[2:]
}

// Pointers reads block b as an array of pointers, as a Mesh's mat array is written.
func (f *File) Pointers(b *Block) []uint64 {
	if b == nil {
		return nil
	}
	if g := f.of(b); g != f {
		return g.Pointers(b)
	}
	n := len(b.Data) / f.PointerSize
	out := make([]uint64, n)
	for i := range out {
		out[i] = f.ptr(b.Data[i*f.PointerSize:])
	}
	return out
}

func (f *File) ptr(b []byte) uint64 {
	if f.PointerSize == 8 {
		return f.Order.Uint64(b)
	}
	return uint64(f.Order.Uint32(b))
}

// num reads one number of an SDNA primitive type.
func (f *File) num(typ string, b []byte) (float64, int64) {
	o := f.Order
	switch typ {
	case "char", "int8_t":
		v := int64(int8(b[0]))
		if typ == "char" {
			v = int64(b[0])
		}
		return float64(v), v
	case "uchar", "uint8_t", "bool":
		return float64(b[0]), int64(b[0])
	case "short", "int16_t":
		v := int64(int16(o.Uint16(b)))
		return float64(v), v
	case "ushort", "uint16_t":
		v := int64(o.Uint16(b))
		return float64(v), v
	case "int", "int32_t", "long":
		if len(b) >= 8 && typ == "long" {
			v := int64(o.Uint64(b))
			return float64(v), v
		}
		v := int64(int32(o.Uint32(b)))
		return float64(v), v
	case "uint", "uint32_t", "ulong":
		if len(b) >= 8 && typ == "ulong" {
			v := o.Uint64(b)
			return float64(v), int64(v)
		}
		v := int64(o.Uint32(b))
		return float64(v), v
	case "int64_t":
		v := int64(o.Uint64(b))
		return float64(v), v
	case "uint64_t":
		v := o.Uint64(b)
		return float64(v), int64(v)
	case "float":
		x := float64(math.Float32frombits(o.Uint32(b)))
		return x, int64(x)
	case "double":
		x := math.Float64frombits(o.Uint64(b))
		return x, int64(x)
	}
	return 0, 0
}

// Float32s reads block b's data as float32s, as raw arrays such as positions are written.
func (f *File) Float32s(b *Block) []float32 {
	if b == nil {
		return nil
	}
	if g := f.of(b); g != f {
		return g.Float32s(b)
	}
	out := make([]float32, len(b.Data)/4)
	for i := range out {
		out[i] = math.Float32frombits(f.Order.Uint32(b.Data[i*4:]))
	}
	return out
}

// Int32s reads block b's data as int32s.
func (f *File) Int32s(b *Block) []int32 {
	if b == nil {
		return nil
	}
	if g := f.of(b); g != f {
		return g.Int32s(b)
	}
	out := make([]int32, len(b.Data)/4)
	for i := range out {
		out[i] = int32(f.Order.Uint32(b.Data[i*4:]))
	}
	return out
}
