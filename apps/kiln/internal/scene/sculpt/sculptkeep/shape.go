// Package sculptkeep names and holds what one build of a sculpt leaves to the next: the surfaces it extracted and what its bake measured on them, none of which an edit of colours, materials or paints changes.
package sculptkeep

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"math"
	"reflect"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// Shape names the surfaces of f, the field of doc: two builds with the same name extract the same ones. It covers all of doc but the fields in looks and the primitives that only paint, and the grid of every surface. ok is false for a document it cannot read in full, and for one with feathers, which are laid for the budget as the surfaces are extracted and asked again by the bake.
func Shape(doc *scenesculpt.SculptDoc, f *sceneclothedit2.SculptField) (name string, ok bool) {
	w := &writer{h: sha256.New()}
	w.value(reflect.ValueOf(doc).Elem(), 0)
	grid := func(sf *sceneclothedit2.SculptField) {
		w.ints(sf.Res, sf.Nx, sf.Ny, sf.Nz, sf.MirAx, sf.Half, sf.Clip)
		w.floats(sf.InternalVoxel, sf.MinB[0], sf.MinB[1], sf.MinB[2])
	}
	grid(f)
	w.ints(len(f.Shells))
	for i := range f.Shells {
		grid(f.Shells[i].Field)
		w.failed = w.failed || f.Vanes(int32(i+1)) != nil
	}
	return hex.EncodeToString(w.h.Sum(nil)), !w.failed
}

// looks are, by type, the fields that say what a surface looks like and nothing of where it is. Whether a primitive sets one of its own stays in the name (writer.primitives).
var looks = map[reflect.Type][]string{
	reflect.TypeFor[scenesculpt.SculptDoc]():       {"Name", "Palette", "Params", "Color", "Roughness", "Metallic", "Surface", "SurfaceScale", "SurfaceRelief", "Variation", "Coats", "Fur", "AORadius", "AOStrength", "AODarken", "CurvatureRoughness", "Materials", "SkinBlend"},
	reflect.TypeFor[scenesculpt.SculptPrimitive](): {"Material", "Color", "Gradient", "Glow", "keys"},
}

// maxDepth bounds how deep writer.value follows pointers, past any a document nests.
const maxDepth = 64

type writer struct {
	h      hash.Hash
	failed bool
}

func (w *writer) word(v uint64) {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], v)
	w.h.Write(b[:])
}

func (w *writer) ints(vs ...int) {
	for _, v := range vs {
		w.word(uint64(v))
	}
}

func (w *writer) floats(vs ...float64) {
	for _, v := range vs {
		w.word(math.Float64bits(v))
	}
}

func (w *writer) str(s string) {
	w.ints(len(s))
	w.h.Write([]byte(s))
}

func (w *writer) bool(b bool) {
	if b {
		w.ints(1)
	} else {
		w.ints(0)
	}
}

// value writes v and all it points to. Of a colour it writes only that it is one.
func (w *writer) value(v reflect.Value, depth int) {
	if depth > maxDepth {
		w.failed = true
		return
	}
	w.ints(int(v.Kind()))
	switch v.Kind() {
	case reflect.Bool:
		w.bool(v.Bool())
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		w.word(uint64(v.Int()))
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		w.word(v.Uint())
	case reflect.Float32, reflect.Float64:
		w.floats(v.Float())
	case reflect.String:
		if isColor(v.String()) {
			w.ints(-1)
		} else {
			w.str(v.String())
		}
	case reflect.Pointer, reflect.Interface:
		w.bool(!v.IsNil())
		if !v.IsNil() {
			w.value(v.Elem(), depth+1)
		}
	case reflect.Slice, reflect.Array:
		w.ints(v.Len())
		for i := range v.Len() {
			w.value(v.Index(i), depth+1)
		}
	case reflect.Map:
		w.mapping(v, depth)
	case reflect.Struct:
		w.fields(v, depth)
	default:
		// A function or a channel says nothing of what it does.
		w.failed = w.failed || v.Kind() != reflect.Func || !v.IsNil()
	}
}

// mapping writes the map v in the order of its keys, which are strings or whole numbers.
func (w *writer) mapping(v reflect.Value, depth int) {
	keys := v.MapKeys()
	if k := v.Type().Key().Kind(); k == reflect.String {
		slices.SortFunc(keys, func(a, b reflect.Value) int { return strings.Compare(a.String(), b.String()) })
	} else if k == reflect.Int {
		slices.SortFunc(keys, func(a, b reflect.Value) int { return int(a.Int() - b.Int()) })
	} else {
		w.failed = true
		return
	}
	w.ints(len(keys))
	for _, k := range keys {
		w.value(k, depth+1)
		w.value(v.MapIndex(k), depth+1)
	}
}

// fields writes the struct v without its looks.
func (w *writer) fields(v reflect.Value, depth int) {
	skip := looks[v.Type()]
	for i := range v.NumField() {
		switch name := v.Type().Field(i).Name; {
		case slices.Contains(skip, name):
		case name == "Primitives" && v.Type() == reflect.TypeFor[scenesculpt.SculptDoc]():
			w.primitives(v.Field(i), depth)
		default:
			w.str(name)
			w.value(v.Field(i), depth+1)
		}
	}
}

// primitives writes each primitive that shapes the surface with its place in the list, by which the file's random numbers and the reports know it, and nothing of those that only colour it.
func (w *writer) primitives(list reflect.Value, depth int) {
	for i := range list.Len() {
		p := list.Index(i)
		if strings.TrimSpace(p.FieldByName("Op").String()) == "paint" {
			continue
		}
		w.ints(i)
		for _, name := range []string{"Material", "Color", "Gradient", "Glow"} {
			w.bool(p.FieldByName(name).IsZero())
		}
		w.fields(p, depth)
	}
}

// isColor reports whether s is a colour as a file writes one, '#rrggbb'.
func isColor(s string) bool {
	return len(s) == 7 && s[0] == '#' && strings.Trim(s[1:], "0123456789abcdefABCDEF") == ""
}
