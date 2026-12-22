package gngeom

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The switches pass on one of their inputs. A single selector reads only the input it picks, so the others are never evaluated; a selector that is a field picks per element, which only inputs of a field type can.

// pick sets output out to input keys[k] when sel is a single value k, and otherwise to the field of each element's pick among the inputs, the zero value where k is out of range.
func pick(x *gn.Exec, sel *gn.Field, keys []string, out string) error {
	s := x.Node.Out(out)
	if s == nil {
		return nil
	}
	if sel.IsSingle() {
		k := int(sel.Value().Int(0))
		if k < 0 || k >= len(keys) {
			return nil
		}
		v, err := x.In(keys[k])
		if err != nil {
			return err
		}
		x.Set(out, v)
		return nil
	}
	t := s.Type
	if !t.Data() {
		return fmt.Errorf("a field picks between %s inputs", t)
	}
	ins, err := x.Fields(t, keys...)
	if err != nil {
		return err
	}
	zero := gn.Single(gn.Zero(t))
	fields := append([]*gn.Field{sel}, append(ins, zero)...)
	x.SetField(out, gn.Map(x.Node.Label(), fields, t, func(c *gn.Call, i int) {
		k := int(c.Int(0, i))
		if k < 0 || k >= len(keys) {
			k = len(keys)
		}
		c.Out(0).Copy(i, c.In(k+1), i)
	}))
	return nil
}

// switchNode passes on True where Switch is on, else False.
func switchNode(x *gn.Exec) error {
	sw, err := x.Field("Switch", gn.TBool)
	if err != nil {
		return err
	}
	sel := gn.Map("Switch", []*gn.Field{sw}, gn.TInt, func(c *gn.Call, i int) {
		if c.Bool(0, i) {
			c.Out(0).SetInt(i, 1)
		}
	})
	return pick(x, sel, []string{"False", "True"}, "Output")
}

// items returns the identifiers of the node's inputs after the first, up to its extend socket: the items of an index or menu switch.
func items(x *gn.Exec) []string {
	var out []string
	for _, s := range x.Node.Inputs[1:] {
		if s.Identifier == "__extend__" || s.Type == gn.TNone {
			break
		}
		out = append(out, s.Identifier)
	}
	return out
}

// indexSwitch passes on the item Index picks, the zero value for an index out of range.
func indexSwitch(x *gn.Exec) error {
	idx, err := x.Field("Index", gn.TInt)
	if err != nil {
		return err
	}
	return pick(x, idx, items(x), "Output")
}

// menuSwitch passes on the item the Menu value names, an item's identifier, and gives each item's boolean output whether it is the one.
func menuSwitch(x *gn.Exec) error {
	menu, err := x.Field("Menu", gn.TMenu)
	if err != nil {
		return err
	}
	keys := items(x)
	ids := make([]int32, len(keys))
	for k, key := range keys {
		if _, err := fmt.Sscanf(key, "Item_%d", &ids[k]); err != nil {
			return fmt.Errorf("its item %s has no identifier", key)
		}
	}
	sel := gn.Map("Menu Switch", []*gn.Field{menu}, gn.TInt, func(c *gn.Call, i int) {
		c.Out(0).SetInt(i, -1)
		for k, id := range ids {
			if c.Int(0, i) == id {
				c.Out(0).SetInt(i, int32(k))
			}
		}
	})
	if err := pick(x, sel, keys, "Output"); err != nil {
		return err
	}
	for _, id := range ids {
		key := fmt.Sprintf("Item_%d", id)
		x.SetField(key, gn.Map("Menu Switch", []*gn.Field{menu}, gn.TBool, func(c *gn.Call, i int) {
			c.Out(0).SetBool(i, c.Int(0, i) == id)
		}))
	}
	return nil
}
