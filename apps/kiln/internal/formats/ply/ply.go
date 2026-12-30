// Package ply reads and writes Stanford PLY files in ASCII and in little- and big-endian binary, element by element and row by row, so a mesh, a point cloud or a Gaussian splat file of millions of rows is never held twice. It knows the file layout only; what the elements mean is for scene (meshes) and gsplat (splats) to decide.
package ply

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// Format is how the body of a PLY file is stored.
type Format int

const (
	ASCII Format = iota
	BinaryLittleEndian
	BinaryBigEndian
)

func (f Format) String() string {
	switch f {
	case BinaryLittleEndian:
		return "binary_little_endian"
	case BinaryBigEndian:
		return "binary_big_endian"
	}
	return "ascii"
}

// Type is a PLY scalar type.
type Type uint8

const (
	None Type = iota
	Int8
	Uint8
	Int16
	Uint16
	Int32
	Uint32
	Float32
	Float64
)

var typeNames = map[string]Type{
	"char": Int8, "int8": Int8,
	"uchar": Uint8, "uint8": Uint8,
	"short": Int16, "int16": Int16,
	"ushort": Uint16, "uint16": Uint16,
	"int": Int32, "int32": Int32,
	"uint": Uint32, "uint32": Uint32,
	"float": Float32, "float32": Float32,
	"double": Float64, "float64": Float64,
}

func (t Type) String() string {
	return [...]string{"", "char", "uchar", "short", "ushort", "int", "uint", "float", "double"}[t]
}

// Size is the width of t in bytes in a binary body.
func (t Type) Size() int { return [...]int{0, 1, 1, 2, 2, 4, 4, 4, 8}[t] }

// Float reports whether t is a floating-point type, whose colour channels run 0 to 1 rather than over the integer range.
func (t Type) Float() bool { return t == Float32 || t == Float64 }

// Property is one column of an element: a scalar of Type, or, when CountType is set, a list of Type values preceded by its length as CountType.
type Property struct {
	Name      string
	Type      Type
	CountType Type
}

// List reports whether p is a list property.
func (p Property) List() bool { return p.CountType != None }

// Element is a named block of Count rows of the same properties, such as vertex or face.
type Element struct {
	Name  string
	Count int
	Props []Property
}

// Prop returns the index of the property named name, or -1.
func (e Element) Prop(name string) int {
	for i, p := range e.Props {
		if p.Name == name {
			return i
		}
	}
	return -1
}

// Header is everything before end_header.
type Header struct {
	Format   Format
	Comments []string
	Elements []Element
}

// Element returns the element named name.
func (h Header) Element(name string) (Element, bool) {
	for _, e := range h.Elements {
		if e.Name == name {
			return e, true
		}
	}
	return Element{}, false
}

// Row is one row of an element: Values[i] holds scalar property i and Lists[i] list property i. Both are reused from row to row, so a visitor must copy what it keeps.
type Row struct {
	Values []float64
	Lists  [][]float64
}

// maxRows bounds an element's declared count, and maxList a list's length, so a corrupt header fails instead of allocating without end.
const (
	maxRows = 1 << 30
	maxList = 1 << 16
)

// ReadHeader reads the header of a PLY file from r, leaving r at the start of the body.
func ReadHeader(r *bufio.Reader) (Header, error) {
	var h Header
	line, err := readLine(r)
	if err != nil {
		return h, fmt.Errorf("ply: %w", err)
	}
	if line != "ply" {
		return h, errors.New("ply: not a PLY file: it does not start with \"ply\"")
	}
	sawFormat := false
	for {
		line, err := readLine(r)
		if err != nil {
			if errors.Is(err, io.EOF) {
				return h, errors.New("ply: the header has no end_header")
			}
			return h, fmt.Errorf("ply: %w", err)
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		switch f[0] {
		case "format":
			if len(f) != 3 {
				return h, fmt.Errorf("ply: malformed format line %q", line)
			}
			switch f[1] {
			case "ascii":
				h.Format = ASCII
			case "binary_little_endian":
				h.Format = BinaryLittleEndian
			case "binary_big_endian":
				h.Format = BinaryBigEndian
			default:
				return h, fmt.Errorf("ply: unknown format %q", f[1])
			}
			if f[2] != "1.0" {
				return h, fmt.Errorf("ply: unsupported version %q, want 1.0", f[2])
			}
			sawFormat = true
		case "comment", "obj_info":
			h.Comments = append(h.Comments, strings.TrimSpace(strings.TrimPrefix(line, f[0])))
		case "element":
			if len(f) != 3 {
				return h, fmt.Errorf("ply: malformed element line %q", line)
			}
			n, err := strconv.Atoi(f[2])
			if err != nil || n < 0 || n > maxRows {
				return h, fmt.Errorf("ply: element %s has count %q, want 0 to %d", f[1], f[2], maxRows)
			}
			h.Elements = append(h.Elements, Element{Name: f[1], Count: n})
		case "property":
			if len(h.Elements) == 0 {
				return h, fmt.Errorf("ply: property before any element: %q", line)
			}
			var p Property
			switch {
			case len(f) == 5 && f[1] == "list":
				ct, ok1 := typeNames[f[2]]
				it, ok2 := typeNames[f[3]]
				if !ok1 || !ok2 || ct.Float() {
					return h, fmt.Errorf("ply: malformed list property %q", line)
				}
				p = Property{Name: f[4], Type: it, CountType: ct}
			case len(f) == 3:
				t, ok := typeNames[f[1]]
				if !ok {
					return h, fmt.Errorf("ply: unknown property type %q", f[1])
				}
				p = Property{Name: f[2], Type: t}
			default:
				return h, fmt.Errorf("ply: malformed property line %q", line)
			}
			e := &h.Elements[len(h.Elements)-1]
			e.Props = append(e.Props, p)
		case "end_header":
			if !sawFormat {
				return h, errors.New("ply: the header has no format line")
			}
			return h, nil
		default:
			return h, fmt.Errorf("ply: unknown header line %q", line)
		}
	}
}

// readLine reads one header line without its line ending.
func readLine(r *bufio.Reader) (string, error) {
	s, err := r.ReadString('\n')
	if err != nil && (err != io.EOF || s == "") {
		return "", err
	}
	if len(s) > 4096 {
		return "", errors.New("header line longer than 4096 bytes")
	}
	return strings.TrimRight(s, "\r\n"), nil
}

// Read reads the PLY file in r and calls visit for every row of every element, in file order, with e the element the row belongs to and i its index; a non-nil error from visit stops the read and is returned.
func Read(r io.Reader, visit func(e *Element, i int, row *Row) error) (Header, error) {
	br, ok := r.(*bufio.Reader)
	if !ok {
		br = bufio.NewReaderSize(r, 1<<16)
	}
	h, err := ReadHeader(br)
	if err != nil {
		return h, err
	}
	var next func(Type) (float64, error)
	switch h.Format {
	case ASCII:
		next = asciiReader(br)
	case BinaryLittleEndian:
		next = binaryReader(br, binary.LittleEndian)
	default:
		next = binaryReader(br, binary.BigEndian)
	}
	for ei := range h.Elements {
		e := &h.Elements[ei]
		row := Row{Values: make([]float64, len(e.Props)), Lists: make([][]float64, len(e.Props))}
		for i := range e.Count {
			for pi, p := range e.Props {
				if !p.List() {
					v, err := next(p.Type)
					if err != nil {
						return h, rowError(e, i, p, err)
					}
					row.Values[pi] = v
					continue
				}
				n, err := next(p.CountType)
				if err != nil {
					return h, rowError(e, i, p, err)
				}
				if n < 0 || n > maxList {
					return h, fmt.Errorf("ply: %s %d: list %s has %v entries, want 0 to %d", e.Name, i, p.Name, n, maxList)
				}
				l := row.Lists[pi][:0]
				for range int(n) {
					v, err := next(p.Type)
					if err != nil {
						return h, rowError(e, i, p, err)
					}
					l = append(l, v)
				}
				row.Lists[pi] = l
			}
			if err := visit(e, i, &row); err != nil {
				return h, err
			}
		}
	}
	return h, nil
}

func rowError(e *Element, i int, p Property, err error) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("ply: the file ends inside %s %d of %d (property %s)", e.Name, i, e.Count, p.Name)
	}
	return fmt.Errorf("ply: %s %d, property %s: %w", e.Name, i, p.Name, err)
}

func asciiReader(r *bufio.Reader) func(Type) (float64, error) {
	var tok []byte
	return func(t Type) (float64, error) {
		tok = tok[:0]
		for {
			c, err := r.ReadByte()
			if err != nil {
				if err == io.EOF && len(tok) > 0 {
					break
				}
				return 0, err
			}
			if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
				if len(tok) > 0 {
					break
				}
				continue
			}
			tok = append(tok, c)
		}
		v, err := strconv.ParseFloat(string(tok), 64)
		if err != nil {
			return 0, fmt.Errorf("bad %s value %q", t, tok)
		}
		return v, nil
	}
}

func binaryReader(r *bufio.Reader, order binary.ByteOrder) func(Type) (float64, error) {
	var buf [8]byte
	return func(t Type) (float64, error) {
		b := buf[:t.Size()]
		if _, err := io.ReadFull(r, b); err != nil {
			return 0, err
		}
		switch t {
		case Int8:
			return float64(int8(b[0])), nil
		case Uint8:
			return float64(b[0]), nil
		case Int16:
			return float64(int16(order.Uint16(b))), nil
		case Uint16:
			return float64(order.Uint16(b)), nil
		case Int32:
			return float64(int32(order.Uint32(b))), nil
		case Uint32:
			return float64(order.Uint32(b)), nil
		case Float32:
			return float64(math.Float32frombits(order.Uint32(b))), nil
		}
		return math.Float64frombits(order.Uint64(b)), nil
	}
}

// Append appends the header of h, up to and with end_header, to b, for a caller that lays out the body itself.
func (h Header) Append(b []byte) []byte {
	b = fmt.Appendf(b, "ply\nformat %s 1.0\n", h.Format)
	for _, c := range h.Comments {
		b = fmt.Appendf(b, "comment %s\n", c)
	}
	for _, e := range h.Elements {
		b = fmt.Appendf(b, "element %s %d\n", e.Name, e.Count)
		for _, p := range e.Props {
			if p.List() {
				b = fmt.Appendf(b, "property list %s %s %s\n", p.CountType, p.Type, p.Name)
			} else {
				b = fmt.Appendf(b, "property %s %s\n", p.Type, p.Name)
			}
		}
	}
	return append(b, "end_header\n"...)
}

// Write writes a PLY file of header h to w, filling every row through fill, which sets row.Values for scalar properties and row.Lists for list properties of element e's row i.
func Write(w io.Writer, h Header, fill func(e *Element, i int, row *Row)) error {
	bw := bufio.NewWriterSize(w, 1<<16)
	bw.Write(h.Append(nil))
	var order binary.ByteOrder = binary.LittleEndian
	if h.Format == BinaryBigEndian {
		order = binary.BigEndian
	}
	var num []byte
	put := func(t Type, v float64) {
		if h.Format == ASCII {
			num = num[:0]
			if t.Float() {
				num = strconv.AppendFloat(num, v, 'g', -1, t.Size()*8)
			} else {
				num = strconv.AppendInt(num, int64(v), 10)
			}
			bw.Write(num)
			return
		}
		var b [8]byte
		switch t {
		case Int8, Uint8:
			b[0] = byte(int64(v))
		case Int16, Uint16:
			order.PutUint16(b[:], uint16(int64(v)))
		case Int32, Uint32:
			order.PutUint32(b[:], uint32(int64(v)))
		case Float32:
			order.PutUint32(b[:], math.Float32bits(float32(v)))
		case Float64:
			order.PutUint64(b[:], math.Float64bits(v))
		}
		bw.Write(b[:t.Size()])
	}
	for ei := range h.Elements {
		e := &h.Elements[ei]
		row := Row{Values: make([]float64, len(e.Props)), Lists: make([][]float64, len(e.Props))}
		for i := range e.Count {
			fill(e, i, &row)
			for pi, p := range e.Props {
				if pi > 0 && h.Format == ASCII {
					bw.WriteByte(' ')
				}
				if !p.List() {
					put(p.Type, row.Values[pi])
					continue
				}
				put(p.CountType, float64(len(row.Lists[pi])))
				for _, v := range row.Lists[pi] {
					if h.Format == ASCII {
						bw.WriteByte(' ')
					}
					put(p.Type, v)
				}
			}
			if h.Format == ASCII {
				bw.WriteByte('\n')
			}
		}
	}
	return bw.Flush()
}
