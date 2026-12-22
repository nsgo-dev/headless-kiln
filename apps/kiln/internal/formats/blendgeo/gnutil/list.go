package gnutil

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"

// The list nodes Get Nested Bundle Paths needs to be read, on lists of a data type, as files saved from Blender 5.2 evaluate them. A list input given anything but a list reads as an empty list.

// listLength is the number of items in its List input.
func listLength(x *gn.Exec) error {
	v, err := x.In("List")
	if err != nil {
		return err
	}
	n := 0
	if v.List != nil {
		n = v.List.Len()
	}
	x.SetField("Length", gn.Single(gn.IntValue(int32(n))))
	return nil
}

// listGetItem reads item Index of its List input, a field when the index is one, and zero for an index outside the list.
func listGetItem(x *gn.Exec) error {
	out := x.Node.Out("Value")
	if out == nil || !out.Type.Data() {
		return nil
	}
	v, err := x.In("List")
	if err != nil {
		return err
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
