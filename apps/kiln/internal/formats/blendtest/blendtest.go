// Package blendtest damages .blend files in memory, for tests that kiln refuses a damaged file or reports what of it is left out.
package blendtest

import (
	"bytes"
	"compress/gzip"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// File is a .blend file whose structs a test changes in place.
type File struct {
	*blend.File
	// Raw is the file's bytes, decompressed, with every change made to it.
	Raw []byte
}

// Elem is one struct of a File.
type Elem struct {
	blend.Value
	f    *File
	data []byte
}

// Open reads the .blend file at path, decompressing it.
func Open(t testing.TB, path string) *File {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	switch {
	case bytes.HasPrefix(raw, []byte{0x28, 0xb5, 0x2f, 0xfd}):
		raw, err = blend.DecompressZstd(raw, 1<<30)
	case bytes.HasPrefix(raw, []byte{0x1f, 0x8b}):
		var zr *gzip.Reader
		if zr, err = gzip.NewReader(bytes.NewReader(raw)); err == nil {
			raw, err = io.ReadAll(zr)
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	f, err := blend.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return &File{File: f, Raw: raw}
}

// All returns the file's structs of type name in the file's order.
func (f *File) All(name string) []Elem {
	var out []Elem
	for _, b := range f.Blocks {
		st := f.Struct(b)
		if st == nil || st.Name != name || st.Size == 0 {
			continue
		}
		for i, v := range f.Elems(b) {
			out = append(out, Elem{Value: v, f: f, data: b.Data[i*st.Size:]})
		}
	}
	return out
}

// First returns the first struct of type name that match accepts, any when it is nil.
func (f *File) First(t testing.TB, name string, match func(v blend.Value) bool) Elem {
	t.Helper()
	for _, e := range f.All(name) {
		if match == nil || match(e.Value) {
			return e
		}
	}
	t.Fatalf("the file has no such %s", name)
	return Elem{}
}

var step = regexp.MustCompile(`^(\w+)(?:\[(\d+)\])?$`)

// Set writes v to the field at path, such as rect.xmin or targets[1].transChan: a float field takes v as it is, a pointer the address v and any other field v's whole number.
func (e Elem) Set(t testing.TB, path string, v float64) {
	t.Helper()
	b, fd := e.field(t, path)
	order := e.f.Order
	switch {
	case !fd.Pointer && fd.Type == "float":
		order.PutUint32(b, math.Float32bits(float32(v)))
	case !fd.Pointer && fd.Type == "double":
		order.PutUint64(b, math.Float64bits(v))
	case fd.Elem == 1:
		b[0] = byte(int64(v))
	case fd.Elem == 2:
		order.PutUint16(b, uint16(int64(v)))
	case fd.Elem == 4:
		order.PutUint32(b, uint32(int64(v)))
	default:
		order.PutUint64(b, uint64(int64(v)))
	}
}

// Point makes the pointer field at path name the block that holds to, nil for none.
func (e Elem) Point(t testing.TB, path string, to *blend.Block) {
	t.Helper()
	b, fd := e.field(t, path)
	if !fd.Pointer || fd.Elem != 8 {
		t.Fatalf("%s is not an 8-byte pointer", path)
	}
	var addr uint64
	if to != nil {
		addr = to.OldPtr
	}
	e.f.Order.PutUint64(b, addr)
}

// field returns the bytes from the field at path on, and the field.
func (e Elem) field(t testing.TB, path string) ([]byte, *blend.Field) {
	t.Helper()
	b, st := e.data, e.f.SDNA.Lookup(e.Type())
	var fd *blend.Field
	for _, s := range strings.Split(path, ".") {
		m := step.FindStringSubmatch(s)
		if m == nil || st.Field(m[1]) == nil {
			t.Fatalf("%s has no field %s", e.Type(), path)
		}
		fd = st.Field(m[1])
		i := 0
		if m[2] != "" {
			i, _ = strconv.Atoi(m[2])
		}
		b = b[fd.Offset+i*fd.Elem:]
		st = e.f.SDNA.Lookup(fd.Type)
	}
	return b, fd
}

// Inputs returns the values of the unlinked inputs with identifier id of the nodes of type idname.
func (f *File) Inputs(t testing.TB, idname, id string) []Elem {
	t.Helper()
	var out []Elem
	for _, n := range f.All("bNode") {
		if n.String("idname") != idname {
			continue
		}
		for _, s := range n.List("inputs") {
			if b := s.Deref("default_value"); b != nil && s.String("identifier") == id {
				out = append(out, Elem{Value: f.View(b), f: f, data: b.Data})
			}
		}
	}
	if len(out) == 0 {
		t.Fatalf("the file has no %s with an input %s", idname, id)
	}
	return out
}
