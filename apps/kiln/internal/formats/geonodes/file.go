package geonodes

import (
	"encoding/binary"
	"fmt"
	"math"
	"strings"
)

// record is one struct of the .blend file a graph compiles to: its struct type and its fields in order. The file declares the layout of every struct it holds, so a record needs only the fields the reader looks for.
type record struct {
	typ string
	// code is the two-letter code of an ID, such as OB, whose first field is its header id, or GLOB; "" for data that belongs to an ID.
	code  string
	cells []cell
	// linked says the record is an element of a list, which starts with the pointers to its neighbours.
	linked bool

	block *block
}

// cell is one field of a record. val is a float64, an []float64, a string (a fixed array of size bytes), or one of the pointer and nesting kinds below.
type cell struct {
	name, ctype string
	size        int
	val         any
}

type (
	// pointTo is a pointer to a record, nil for a null one.
	pointTo struct{ to *record }
	// inside is a struct within the record, insides an array of them.
	inside  struct{ rec *record }
	insides struct{ recs []*record }
	// listOf is a linked list, rowOf a pointer to structs stored in a row, and pointersTo a pointer to an array of pointers.
	listOf     struct{ recs []*record }
	rowOf      struct{ recs []*record }
	pointersTo struct{ recs []*record }
	// text is a pointer to a string.
	text struct{ s string }
)

func (r *record) set(name, ctype string, val any) *record {
	r.cells = append(r.cells, cell{name: name, ctype: ctype, val: val})
	return r
}

// str adds a string kept in the record, in size bytes.
func (r *record) str(name, s string, size int) *record {
	r.cells = append(r.cells, cell{name: name, ctype: "char", size: size, val: s})
	return r
}

func (r *record) num(name, ctype string, v ...float64) *record {
	if len(v) == 1 {
		return r.set(name, ctype, v[0])
	}
	return r.set(name, ctype, v)
}

// newID returns an ID record of struct type typ.
func newID(typ, code, name string) *record {
	id := (&record{typ: "ID"}).str("name", code+name, 258)
	return (&record{typ: typ, code: code}).set("id", "ID", inside{id})
}

func item(typ string) *record { return &record{typ: typ, linked: true} }

// at sets the field at a dotted path below r, making the structs on the way.
func (r *record) at(path string, c cell) error {
	head, rest, nested := strings.Cut(path, ".")
	for i := range r.cells {
		if r.cells[i].name != head {
			continue
		}
		if !nested {
			c.name = head
			if r.cells[i].size > c.size {
				c.size = r.cells[i].size
			}
			r.cells[i] = c
			return nil
		}
		in, ok := r.cells[i].val.(inside)
		if !ok {
			return fmt.Errorf("geonodes: field %s of %s is not a struct", head, r.typ)
		}
		return in.rec.at(rest, c)
	}
	if !nested {
		c.name = head
		r.cells = append(r.cells, c)
		return nil
	}
	typ := r.typ + "_" + head
	in := &record{typ: typ}
	r.set(head, typ, inside{in})
	return in.at(rest, c)
}

// sizes are the sizes of the number types a record may use.
var sizes = map[string]int{"char": 1, "uchar": 1, "int8_t": 1, "short": 2, "ushort": 2, "int": 4, "float": 4}

// layout is the struct type every record of one name shares: the fields of all of them.
type layout struct {
	name   string
	fields []*slot
	size   int
	linked bool
}

type slot struct {
	name, ctype string
	// stars counts the pointers of the declaration, count its elements, 0 for a scalar.
	stars, count int
	offset, size int
}

type block struct {
	code string
	typ  int
	n    int
	ptr  uint64
	data []byte
}

// encoder writes records as a .blend file.
type encoder struct {
	layouts map[string]*layout
	order   []*layout
	index   map[string]int
	seen    map[*record]bool
	ids     []*record
	blocks  []*block
	next    uint64
}

// version is the Blender version the file says it is from: the one the node catalogue was made with.
const version = 502

// encode writes the ID records roots, and those they name, as the bytes of a .blend file.
func encode(roots []*record) ([]byte, error) {
	e := &encoder{layouts: map[string]*layout{}, index: map[string]int{}, seen: map[*record]bool{}, next: 0x1000}
	// Data without a type of its own is written as the first struct, as Blender writes it.
	e.layout(&record{typ: "Link", linked: true})
	e.layout(&record{typ: "ListBase", cells: []cell{{name: "first", ctype: "void", val: pointTo{}}, {name: "last", ctype: "void", val: pointTo{}}}})
	for _, r := range roots {
		if err := e.declare(r); err != nil {
			return nil, err
		}
	}
	for _, l := range e.order {
		if _, err := e.measure(l, 0); err != nil {
			return nil, err
		}
	}
	for i := 0; i < len(e.ids); i++ {
		if err := e.write(e.ids[i]); err != nil {
			return nil, err
		}
	}
	out := []byte(fmt.Sprintf("BLENDER-v%d", version))
	le := binary.LittleEndian
	head := func(b *block) {
		out = append(out, b.code...)
		out = le.AppendUint32(out, uint32(len(b.data)))
		out = le.AppendUint64(out, b.ptr)
		out = le.AppendUint32(out, uint32(b.typ))
		out = le.AppendUint32(out, uint32(b.n))
		out = append(out, b.data...)
	}
	for _, b := range e.blocks {
		head(b)
	}
	head(&block{code: "DNA1", n: 1, ptr: 8, data: e.sdna()})
	head(&block{code: "ENDB"})
	return out, nil
}

// layout adds the fields of r to its struct type.
func (e *encoder) layout(r *record) (*layout, error) {
	l := e.layouts[r.typ]
	if l == nil {
		l = &layout{name: r.typ, linked: r.linked}
		e.layouts[r.typ] = l
		e.index[r.typ] = len(e.order)
		e.order = append(e.order, l)
		if r.linked {
			l.fields = []*slot{{name: "next", ctype: "void", stars: 1}, {name: "prev", ctype: "void", stars: 1}}
		}
	}
	if l.linked != r.linked {
		return nil, fmt.Errorf("geonodes: %s is both a list element and not", r.typ)
	}
	for i := range r.cells {
		c := &r.cells[i]
		s := slot{name: c.name, ctype: c.ctype}
		switch v := c.val.(type) {
		case float64:
		case []float64:
			s.count = len(v)
		case string:
			s.count = max(c.size, len(v)+1)
		case pointTo, rowOf, text:
			s.stars = 1
		case pointersTo:
			s.stars = 2
		case inside:
			s.ctype = v.rec.typ
		case insides:
			s.count = len(v.recs)
		case listOf:
			s.ctype = "ListBase"
		default:
			return nil, fmt.Errorf("geonodes: field %s.%s holds a %T", r.typ, c.name, c.val)
		}
		found := false
		for _, f := range l.fields {
			if f.name != s.name {
				continue
			}
			if f.ctype != s.ctype || f.stars != s.stars || (f.count == 0) != (s.count == 0) {
				return nil, fmt.Errorf("geonodes: field %s of %s is declared twice", s.name, r.typ)
			}
			f.count = max(f.count, s.count)
			found = true
		}
		if !found {
			l.fields = append(l.fields, &s)
		}
	}
	return l, nil
}

// refs calls f with every record r holds or names.
func (r *record) refs(f func(*record) error) error {
	for i := range r.cells {
		var recs []*record
		switch v := r.cells[i].val.(type) {
		case pointTo:
			if v.to != nil {
				recs = []*record{v.to}
			}
		case inside:
			recs = []*record{v.rec}
		case insides:
			recs = v.recs
		case listOf:
			recs = v.recs
		case rowOf:
			recs = v.recs
		case pointersTo:
			recs = v.recs
		}
		for _, x := range recs {
			if err := f(x); err != nil {
				return err
			}
		}
	}
	return nil
}

func (e *encoder) declare(r *record) error {
	if e.seen[r] {
		return nil
	}
	e.seen[r] = true
	if r.code != "" {
		e.ids = append(e.ids, r)
	}
	if _, err := e.layout(r); err != nil {
		return err
	}
	return r.refs(e.declare)
}

// measure sets the offsets of l's fields and returns its size.
func (e *encoder) measure(l *layout, depth int) (int, error) {
	if l.size > 0 {
		return l.size, nil
	}
	if depth > 32 {
		return 0, fmt.Errorf("geonodes: %s holds itself", l.name)
	}
	if len(l.fields) == 0 {
		l.fields = []*slot{{name: "_pad", ctype: "char"}}
	}
	at := 0
	for _, f := range l.fields {
		size := 8
		if f.stars == 0 {
			if n, ok := sizes[f.ctype]; ok {
				size = n
			} else if in := e.layouts[f.ctype]; in != nil {
				var err error
				if size, err = e.measure(in, depth+1); err != nil {
					return 0, err
				}
			} else {
				return 0, fmt.Errorf("geonodes: %s.%s has the unknown type %s", l.name, f.name, f.ctype)
			}
		}
		f.offset, f.size = at, size
		at += size * max(1, f.count)
	}
	if at > math.MaxUint16 {
		return 0, fmt.Errorf("geonodes: %s takes %d bytes, more than a .blend file's structs can", l.name, at)
	}
	l.size = at
	return at, nil
}

func (e *encoder) address() uint64 {
	e.next += 16
	return e.next
}

func (e *encoder) blockOf(r *record) *block {
	if r.block == nil {
		code := "DATA"
		if r.code != "" {
			code = (r.code + "\x00\x00")[:4]
		}
		r.block = &block{code: code, typ: e.index[r.typ], n: 1, ptr: e.address()}
	}
	return r.block
}

// write adds the block of ID or data record r, and those of the data it names, to the file.
func (e *encoder) write(r *record) error {
	b := e.blockOf(r)
	if b.data != nil {
		return nil
	}
	e.blocks = append(e.blocks, b)
	b.data = make([]byte, max(1, e.layouts[r.typ].size))
	return e.fill(r, b.data)
}

func (e *encoder) raw(data []byte) uint64 {
	b := &block{code: "DATA", n: 1, ptr: e.address(), data: data}
	e.blocks = append(e.blocks, b)
	return b.ptr
}

func putNumber(d []byte, ctype string, v float64) {
	switch ctype {
	case "float":
		binary.LittleEndian.PutUint32(d, math.Float32bits(float32(v)))
	case "int":
		binary.LittleEndian.PutUint32(d, uint32(int64(v)))
	case "short", "ushort":
		binary.LittleEndian.PutUint16(d, uint16(int64(v)))
	default:
		d[0] = byte(int64(v))
	}
}

// fill writes r's fields into d.
func (e *encoder) fill(r *record, d []byte) error {
	l := e.layouts[r.typ]
	slots := make(map[string]*slot, len(l.fields))
	for _, f := range l.fields {
		slots[f.name] = f
	}
	ptr := func(at int, p uint64) { binary.LittleEndian.PutUint64(d[at:], p) }
	// follow writes the data record x names; an ID has its own place in the file.
	follow := func(x *record) (uint64, error) {
		if x.code != "" {
			return e.blockOf(x).ptr, nil
		}
		return e.blockOf(x).ptr, e.write(x)
	}
	for i := range r.cells {
		c := &r.cells[i]
		f := slots[c.name]
		switch v := c.val.(type) {
		case float64:
			putNumber(d[f.offset:], f.ctype, v)
		case []float64:
			for k, x := range v {
				putNumber(d[f.offset+k*f.size:], f.ctype, x)
			}
		case string:
			copy(d[f.offset:f.offset+f.count-1], v)
		case text:
			ptr(f.offset, e.raw(append([]byte(v.s), 0)))
		case pointTo:
			if v.to == nil {
				continue
			}
			p, err := follow(v.to)
			if err != nil {
				return err
			}
			ptr(f.offset, p)
		case inside:
			if err := e.fill(v.rec, d[f.offset:f.offset+f.size]); err != nil {
				return err
			}
		case insides:
			for k, x := range v.recs {
				if err := e.fill(x, d[f.offset+k*f.size:f.offset+(k+1)*f.size]); err != nil {
					return err
				}
			}
		case rowOf:
			if len(v.recs) == 0 {
				continue
			}
			size := e.layouts[v.recs[0].typ].size
			b := &block{code: "DATA", typ: e.index[v.recs[0].typ], n: len(v.recs), ptr: e.address(), data: make([]byte, size*len(v.recs))}
			e.blocks = append(e.blocks, b)
			for k, x := range v.recs {
				if err := e.fill(x, b.data[k*size:(k+1)*size]); err != nil {
					return err
				}
			}
			ptr(f.offset, b.ptr)
		case pointersTo:
			if len(v.recs) == 0 {
				continue
			}
			var data []byte
			for _, x := range v.recs {
				p, err := follow(x)
				if err != nil {
					return err
				}
				data = binary.LittleEndian.AppendUint64(data, p)
			}
			ptr(f.offset, e.raw(data))
		case listOf:
			for k, x := range v.recs {
				p, err := follow(x)
				if err != nil {
					return err
				}
				if k > 0 {
					binary.LittleEndian.PutUint64(v.recs[k-1].block.data, p)
					binary.LittleEndian.PutUint64(x.block.data[8:], v.recs[k-1].block.ptr)
				} else {
					ptr(f.offset, p)
				}
				ptr(f.offset+8, p)
			}
		}
	}
	return nil
}

// sdna writes the catalogue of the structs the file holds.
func (e *encoder) sdna() []byte {
	le := binary.LittleEndian
	var names, types []string
	nameAt, typeAt := map[string]int{}, map[string]int{}
	add := func(list *[]string, at map[string]int, s string) int {
		i, ok := at[s]
		if !ok {
			i = len(*list)
			at[s] = i
			*list = append(*list, s)
		}
		return i
	}
	// The number types come first, in a fixed order.
	for _, t := range []string{"char", "uchar", "short", "ushort", "int", "float", "int8_t", "void"} {
		add(&types, typeAt, t)
	}
	var strc []byte
	for _, l := range e.order {
		strc = le.AppendUint16(strc, uint16(add(&types, typeAt, l.name)))
		strc = le.AppendUint16(strc, uint16(len(l.fields)))
		for _, f := range l.fields {
			decl := strings.Repeat("*", f.stars) + f.name
			if f.count > 0 {
				decl += fmt.Sprintf("[%d]", f.count)
			}
			strc = le.AppendUint16(strc, uint16(add(&types, typeAt, f.ctype)))
			strc = le.AppendUint16(strc, uint16(add(&names, nameAt, decl)))
		}
	}
	pad := func(d []byte) []byte {
		for len(d)%4 != 0 {
			d = append(d, 0)
		}
		return d
	}
	strs := func(d []byte, list []string) []byte {
		d = le.AppendUint32(d, uint32(len(list)))
		for _, s := range list {
			d = append(append(d, s...), 0)
		}
		return pad(d)
	}
	d := strs([]byte("SDNANAME"), names)
	d = strs(append(d, "TYPE"...), types)
	d = append(d, "TLEN"...)
	for _, t := range types {
		n := sizes[t]
		if l := e.layouts[t]; l != nil {
			n = l.size
		}
		d = le.AppendUint16(d, uint16(n))
	}
	d = append(pad(d), "STRC"...)
	d = le.AppendUint32(d, uint32(len(e.order)))
	return append(d, strc...)
}
