package blend

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

// SDNA is the struct catalogue a .blend file carries in its DNA1 block: every type's name and size and every struct's fields, in the order and with the names of the Blender that wrote it.
type SDNA struct {
	Structs []*Struct
	byName  map[string]*Struct
	// TypeSize is the size in bytes of every type the catalogue names.
	TypeSize map[string]int
}

// Struct is one SDNA struct: its name, size and fields at their offsets.
type Struct struct {
	Name   string
	Size   int
	Fields []Field
	byName map[string]*Field
}

// Field is one member of a struct as SDNA names it: Type such as float or Object, Decl the declarator such as *next or co[3], Name the bare name (next, co), and the field's offset, size, pointer depth and array dimensions.
type Field struct {
	Type   string
	Decl   string
	Name   string
	Offset int
	Size   int
	// Pointer is true for a pointer or function pointer field, whose elements are PointerSize bytes each.
	Pointer bool
	// Dims are the array dimensions, nil for a scalar.
	Dims []int
	// Elem is the size of one element: the pointer size or the type's size.
	Elem int
}

// Count is the number of elements the field holds: the product of its dimensions, 1 for a scalar.
func (fd *Field) Count() int {
	n := 1
	for _, d := range fd.Dims {
		n *= d
	}
	return n
}

// Lookup returns the struct named name, nil if the file has none.
func (s *SDNA) Lookup(name string) *Struct { return s.byName[name] }

// Field returns the field with the bare name, trying each name in turn, so a field Blender renamed between versions can be asked for by its names; nil if the struct has none of them.
func (st *Struct) Field(names ...string) *Field {
	if st == nil {
		return nil
	}
	for _, n := range names {
		if f := st.byName[n]; f != nil {
			return f
		}
	}
	return nil
}

func parseSDNA(d []byte, order binary.ByteOrder, ptrSize int) (*SDNA, error) {
	if len(d) < 8 || string(d[:4]) != "SDNA" || string(d[4:8]) != "NAME" {
		return nil, fmt.Errorf("blend: the DNA1 block does not start with SDNA NAME")
	}
	p := 8
	bad := func(what string) error { return fmt.Errorf("blend: the DNA1 block is cut short in its %s", what) }
	readInt := func() (int, bool) {
		if p+4 > len(d) {
			return 0, false
		}
		v := int(int32(order.Uint32(d[p:])))
		p += 4
		return v, v >= 0
	}
	readStrings := func(what string) ([]string, error) {
		n, ok := readInt()
		if !ok || n > len(d) {
			return nil, bad(what)
		}
		out := make([]string, n)
		for i := range out {
			end := p
			for end < len(d) && d[end] != 0 {
				end++
			}
			if end >= len(d) {
				return nil, bad(what)
			}
			out[i] = string(d[p:end])
			p = end + 1
		}
		p = (p + 3) &^ 3
		return out, nil
	}
	expect := func(tag string) error {
		if p+4 > len(d) || string(d[p:p+4]) != tag {
			return fmt.Errorf("blend: the DNA1 block has no %s section where expected", tag)
		}
		p += 4
		return nil
	}
	names, err := readStrings("names")
	if err != nil {
		return nil, err
	}
	if err := expect("TYPE"); err != nil {
		return nil, err
	}
	types, err := readStrings("types")
	if err != nil {
		return nil, err
	}
	if err := expect("TLEN"); err != nil {
		return nil, err
	}
	if p+2*len(types) > len(d) {
		return nil, bad("type sizes")
	}
	s := &SDNA{byName: map[string]*Struct{}, TypeSize: map[string]int{}}
	sizes := make([]int, len(types))
	for i := range types {
		sizes[i] = int(order.Uint16(d[p:]))
		s.TypeSize[types[i]] = sizes[i]
		p += 2
	}
	p = (p + 3) &^ 3
	if err := expect("STRC"); err != nil {
		return nil, err
	}
	n, ok := readInt()
	if !ok {
		return nil, bad("structs")
	}
	for range n {
		if p+4 > len(d) {
			return nil, bad("structs")
		}
		ti, nf := int(int16(order.Uint16(d[p:]))), int(int16(order.Uint16(d[p+2:])))
		p += 4
		if ti < 0 || ti >= len(types) || nf < 0 || p+4*nf > len(d) {
			return nil, bad("structs")
		}
		st := &Struct{Name: types[ti], Size: sizes[ti], byName: map[string]*Field{}}
		off := 0
		for range nf {
			ft, fn := int(int16(order.Uint16(d[p:]))), int(int16(order.Uint16(d[p+2:])))
			p += 4
			if ft < 0 || ft >= len(types) || fn < 0 || fn >= len(names) {
				return nil, bad("struct fields")
			}
			fd := field(types[ft], names[fn], sizes[ft], ptrSize)
			fd.Offset = off
			off += fd.Size
			st.Fields = append(st.Fields, fd)
		}
		for i := range st.Fields {
			if _, dup := st.byName[st.Fields[i].Name]; !dup {
				st.byName[st.Fields[i].Name] = &st.Fields[i]
			}
		}
		if off != st.Size {
			return nil, fmt.Errorf("blend: SDNA struct %s's fields take %d bytes, but its size is %d", st.Name, off, st.Size)
		}
		s.Structs = append(s.Structs, st)
		if _, dup := s.byName[st.Name]; !dup {
			s.byName[st.Name] = st
		}
	}
	return s, nil
}

// field parses a declarator such as *next, mat[4][4] or (*func)() of type typ.
func field(typ, decl string, typeSize, ptrSize int) Field {
	fd := Field{Type: typ, Decl: decl}
	name := decl
	if strings.HasPrefix(name, "(*") {
		fd.Pointer = true
		name = strings.TrimPrefix(name, "(*")
		if i := strings.IndexByte(name, ')'); i >= 0 {
			// A function pointer, or a pointer to an array such as (*vec)[3]: one pointer either way.
			name = name[:i]
		}
	} else if strings.HasPrefix(name, "*") {
		fd.Pointer = true
		name = strings.TrimLeft(name, "*")
	}
	rest := ""
	if i := strings.IndexByte(name, '['); i >= 0 {
		name, rest = name[:i], name[i:]
	}
	for strings.HasPrefix(rest, "[") {
		end := strings.IndexByte(rest, ']')
		if end < 0 {
			break
		}
		if v, err := strconv.Atoi(rest[1:end]); err == nil {
			fd.Dims = append(fd.Dims, v)
		}
		rest = rest[end+1:]
	}
	fd.Name = name
	fd.Elem = typeSize
	if fd.Pointer {
		fd.Elem = ptrSize
	}
	fd.Size = fd.Elem * fd.Count()
	return fd
}
