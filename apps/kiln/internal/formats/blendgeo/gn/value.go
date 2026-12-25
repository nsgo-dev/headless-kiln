package gn

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Value is what a socket carries: a field for a data type, a geometry set, a bundle, a closure, a data-block for an ID type, a list, or a volume grid.
type Value struct {
	Type     Type
	Field    *Field
	Geometry *Geometry
	Bundle   *Bundle
	Closure  *Closure
	ID       blend.Value
	// List is set for a list of a data type, one element per value, as the socket's list structure carries it.
	List *Array
	// Items is set for a list of another type, such as geometry or objects, one value per item; it is non-nil, if empty, for such a list.
	Items []Value
	// Grid is set for a volume grid of the type, as a grid socket carries it.
	Grid *Grid
}

// ListValue returns the value that is list a.
func ListValue(a *Array) Value { return Value{Type: a.Type, List: a} }

// ItemsValue returns the list of type t, not a data type, of the values items.
func ItemsValue(t Type, items []Value) Value {
	if items == nil {
		items = []Value{}
	}
	return Value{Type: t, Items: items}
}

// IsList reports whether v is a list.
func (v Value) IsList() bool { return v.List != nil || v.Items != nil }

// Len is the number of items of list v, 0 for a value that is not a list.
func (v Value) Len() int {
	if v.List != nil {
		return v.List.Len()
	}
	return len(v.Items)
}

// FieldValue returns the value that is field f.
func FieldValue(f *Field) Value { return Value{Type: f.Type, Field: f} }

// GeometryValue returns the value that is geometry g.
func GeometryValue(g *Geometry) Value { return Value{Type: TGeometry, Geometry: g} }

// ZeroValue returns the value of type t a socket holds when nothing sets it: a zero single value, an empty geometry set or bundle, or no closure or data-block.
func ZeroValue(t Type) Value {
	switch {
	case t.Data():
		return FieldValue(Single(Zero(t)))
	case t == TGeometry:
		return GeometryValue(&Geometry{})
	case t == TBundle:
		return Value{Type: TBundle, Bundle: &Bundle{}}
	}
	return Value{Type: t}
}

// Convert returns v converted to type to, as a link between sockets of the two types converts it, false when they do not convert.
func (v Value) Convert(to Type) (Value, bool) {
	if v.Type == to {
		return v, true
	}
	if v.List != nil && to.Data() {
		if !CanConvert(v.Type, to) {
			return Value{}, false
		}
		return ListValue(ConvertArray(v.List, to)), true
	}
	if v.Field == nil && v.Type.Data() && to.Data() {
		// A grid converts value by value, as a field does; a grid socket that holds no grid stays empty.
		if _, ok := GridTypeOf(int64(to)); !ok || !CanConvert(v.Type, to) {
			return Value{}, false
		}
		if v.Grid == nil {
			return GridSocketValue(to, nil), true
		}
		return GridSocketValue(to, ConvertGrid(v.Grid, v.Type, to)), true
	}
	if v.Field != nil && to.Data() {
		f, ok := Convert(v.Field, to)
		if !ok {
			return Value{}, false
		}
		return FieldValue(f), true
	}
	return Value{}, false
}

func (v Value) String() string {
	switch {
	case v.Field != nil && v.Field.IsSingle():
		return v.Field.single.String()
	case v.Field != nil:
		return fmt.Sprintf("%s field", v.Type)
	case v.IsList():
		return fmt.Sprintf("%s list of %d", v.Type, v.Len())
	case v.Grid != nil:
		return fmt.Sprintf("%s grid", v.Type)
	}
	return v.Type.String()
}

// Bundle is a bundle: items in order, each with a name and a value, a bundle among them for nesting.
type Bundle struct {
	Items []BundleItem
}

// BundleItem is one named item of a bundle.
type BundleItem struct {
	Name  string
	Value Value
}

// Get returns the item named name, false for none.
func (b *Bundle) Get(name string) (Value, bool) {
	if b == nil {
		return Value{}, false
	}
	for _, it := range b.Items {
		if it.Name == name {
			return it.Value, true
		}
	}
	return Value{}, false
}

// With returns a copy of b with item name set to v, replacing an item of that name in place or adding it last.
func (b *Bundle) With(name string, v Value) *Bundle {
	out := &Bundle{}
	if b != nil {
		out.Items = append(out.Items, b.Items...)
	}
	for i, it := range out.Items {
		if it.Name == name {
			out.Items[i].Value = v
			return out
		}
	}
	out.Items = append(out.Items, BundleItem{Name: name, Value: v})
	return out
}

// Closure is a closure: the zone between a Closure Input and a Closure Output node, which Evaluate Closure runs with the inputs it is given, in the frame of the tree that made it.
type Closure struct {
	Zone *Zone
	// frame is where the closure was made, whose values outside the zone it reads.
	frame *frame
}

// Zone is a closure or repeat zone: its input and output nodes and its signature, the inputs and outputs by name and type.
type Zone struct {
	In, Out         *Node
	Inputs, Outputs []ZoneItem
	// inside holds the nodes a closure evaluates anew for each call, and a repeat zone for each iteration: those downstream of its input node, up to its output node. The rest it reads from the frame that made it or runs the zone.
	inside map[*Node]bool
}

// ZoneItem is one input or output of a closure's signature.
type ZoneItem struct {
	Name string
	Type Type
}
