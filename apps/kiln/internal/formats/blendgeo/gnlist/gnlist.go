// Package gnlist evaluates the list nodes of Blender's geometry nodes: Field to List, Closure to List, List Length, Get List Item, Filter List and Sort List. Lists of a data type flow through function nodes as package gn evaluates them; lists of other types, such as geometry, are carried as values.
//
// Written from the Blender manual and the values Blender 5.2 evaluates for testdata/gen/make_list_fixtures.py, without reference to Blender's source code.
package gnlist

import (
	"cmp"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Nodes returns the node types the package evaluates.
func Nodes() gn.Registry {
	return gn.Registry{
		"GeometryNodeFieldToList":   {Exec: fieldToList},
		"GeometryNodeClosureToList": {Exec: closureToList},
		"GeometryNodeListLength":    {Exec: listLength},
		"GeometryNodeListGetItem":   {Exec: listGetItem},
		"GeometryNodeFilterList":    {Exec: filterList},
		"GeometryNodeSortList":      {Exec: sortList},
	}
}

// count is the node's Count input, no fewer than zero items.
func count(x *gn.Exec) (int, error) {
	c, err := x.Single("Count", gn.TInt)
	if err != nil {
		return 0, err
	}
	n := max(int(c.Int(0)), 0)
	return n, blend.CheckSize("items", n)
}

// fieldToList evaluates each item's field for Count items, the item's index the field's index, with no geometry to read, so other field inputs read zero.
func fieldToList(x *gn.Exec) error {
	n, err := count(x)
	if err != nil {
		return err
	}
	outs := gn.ItemSockets(x.Node.Outputs)
	c := gn.ListContext(n)
	for k, in := range gn.ItemSockets(x.Node.Inputs[1:]) {
		if k >= len(outs) || !in.Type.Data() {
			continue
		}
		f, err := x.Field(in.Identifier, in.Type)
		if err != nil {
			return err
		}
		a, err := c.EvalFull(f)
		if err != nil {
			return err
		}
		x.Set(outs[k].Identifier, gn.ListValue(a))
	}
	return nil
}

// closureToList calls its closure Count times, with its input Index the call's number (no times when nothing is linked), and makes each item's list of the closure's outputs of that name; an output the closure does not have, that does not convert or that is a field that varies gives zero items.
func closureToList(x *gn.Exec) error {
	n, err := count(x)
	if err != nil {
		return err
	}
	cv, err := x.In("Closure")
	if err != nil {
		return err
	}
	outs := gn.ItemSockets(x.Node.Outputs)
	if cv.Closure == nil {
		// With no closure the lists are empty.
		n = 0
	}
	items := make([][]gn.Value, len(outs))
	for i := range n {
		res, err := x.CallClosure(cv.Closure, map[string]gn.Value{"Index": gn.FieldValue(gn.Single(gn.IntValue(int32(i))))})
		if err != nil {
			return err
		}
		for k, o := range outs {
			v, ok := res[o.Name]
			if ok {
				v, ok = v.Convert(o.Type)
			}
			if !ok {
				v = gn.ZeroValue(o.Type)
			}
			items[k] = append(items[k], v)
		}
	}
	for k, o := range outs {
		if !o.Type.Data() {
			x.Set(o.Identifier, gn.ItemsValue(o.Type, items[k]))
			continue
		}
		a := gn.NewArray(o.Type, n)
		for i, v := range items[k] {
			// An item takes a single value; a field that varies gives zero.
			if v.Field != nil && v.Field.IsSingle() {
				a.Copy(i, v.Field.Value(), 0)
			}
		}
		x.Set(o.Identifier, gn.ListValue(a))
	}
	return nil
}

// listLength is the number of items in its List input, zero for a value that is not a list.
func listLength(x *gn.Exec) error {
	v, err := x.In("List")
	if err != nil {
		return err
	}
	x.SetField("Length", gn.Single(gn.IntValue(int32(v.Len()))))
	return nil
}

// listGetItem reads item Index of its List input, a field when the index is one, and zero for an index outside the list or a value that is not a list. A list of a type that is not data, such as geometry, takes a single index.
func listGetItem(x *gn.Exec) error {
	out := x.Node.Out("Value")
	if out == nil {
		return nil
	}
	v, err := x.In("List")
	if err != nil {
		return err
	}
	if !out.Type.Data() {
		idx, err := x.Single("Index", gn.TInt)
		if err != nil {
			return err
		}
		if k := int(idx.Int(0)); k >= 0 && k < len(v.Items) {
			x.Set("Value", v.Items[k])
		} else {
			x.Set("Value", gn.ZeroValue(out.Type))
		}
		return nil
	}
	list := gn.NewArray(out.Type, 0)
	if v.List != nil && v.List.Type == out.Type {
		list = v.List
	}
	idx, err := x.Field("Index", gn.TInt)
	if err != nil {
		return err
	}
	n := list.Len()
	x.SetField("Value", gn.Map("list item", []*gn.Field{idx}, out.Type, func(c *gn.Call, i int) {
		if k := int(c.Int(0, i)); k >= 0 && k < n {
			c.Out(0).Copy(i, list, k)
		} else {
			c.Out(0).Copy(i, gn.Zero(out.Type), 0)
		}
	}))
	return nil
}

// list is the node's List input as a list of its socket's type, an empty one for a value that is not a list.
func list(x *gn.Exec) (gn.Value, error) {
	s := x.Node.In("List")
	v, err := x.In("List")
	if err != nil {
		return gn.Value{}, err
	}
	if v.IsList() {
		return v, nil
	}
	if s.Type.Data() {
		return gn.ListValue(gn.NewArray(s.Type, 0)), nil
	}
	return gn.ItemsValue(s.Type, nil), nil
}

// pick is the list of the items of l at indices idx, in that order.
func pick(l gn.Value, idx []int) gn.Value {
	if l.List == nil {
		items := make([]gn.Value, len(idx))
		for i, k := range idx {
			items[i] = l.Items[k]
		}
		return gn.ItemsValue(l.Type, items)
	}
	a := gn.NewArray(l.Type, len(idx))
	for i, k := range idx {
		a.Copy(i, l.List, k)
	}
	return gn.ListValue(a)
}

// eval evaluates the node's fields keys, of types ts, for each item of a list of n items, with the item's index the field's index.
func eval(x *gn.Exec, n int, keys []string, ts []gn.Type) ([]*gn.Array, error) {
	c := gn.ListContext(n)
	out := make([]*gn.Array, len(keys))
	for k, key := range keys {
		f, err := x.Field(key, ts[k])
		if err != nil {
			return nil, err
		}
		if out[k], err = c.EvalFull(f); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// filterList splits its list by its Selection field, evaluated on the list's items: the selected items in order to Selection, the others to Inverted.
func filterList(x *gn.Exec) error {
	l, err := list(x)
	if err != nil {
		return err
	}
	n := l.Len()
	sel, err := eval(x, n, []string{"Selection"}, []gn.Type{gn.TBool})
	if err != nil {
		return err
	}
	var in, out []int
	for i := range n {
		if sel[0].Bool(i) {
			in = append(in, i)
		} else {
			out = append(out, i)
		}
	}
	x.Set("Selection", pick(l, in))
	x.Set("Inverted", pick(l, out))
	return nil
}

// sortList reorders the selected items of its list among the places they hold, by Group ID and then Sort Weight, both increasing, items that tie keeping their order; items not selected stay where they are.
func sortList(x *gn.Exec) error {
	l, err := list(x)
	if err != nil {
		return err
	}
	n := l.Len()
	fs, err := eval(x, n, []string{"Selection", "Group ID", "Sort Weight"}, []gn.Type{gn.TBool, gn.TInt, gn.TFloat})
	if err != nil {
		return err
	}
	var places []int
	for i := range n {
		if fs[0].Bool(i) {
			places = append(places, i)
		}
	}
	sorted := slices.Clone(places)
	slices.SortStableFunc(sorted, func(a, b int) int {
		return cmp.Or(cmp.Compare(fs[1].Int(a), fs[1].Int(b)), cmp.Compare(fs[2].Float(a), fs[2].Float(b)))
	})
	idx := make([]int, n)
	for i := range idx {
		idx[i] = i
	}
	for k, p := range places {
		idx[p] = sorted[k]
	}
	x.Set("List", pick(l, idx))
	return nil
}
