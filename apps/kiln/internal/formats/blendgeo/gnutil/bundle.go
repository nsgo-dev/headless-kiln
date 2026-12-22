package gnutil

import (
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Bundles, as files saved from Blender 5.2 evaluate them. Items are matched by name, case and spaces included. An item read as another type converts when a link between the two types would, and is missing otherwise. A path names a nested item by the names of the bundles it is in, joined by slashes; one trailing slash is allowed, and a path with an empty name in it names nothing.

// combineBundle makes a bundle of its item inputs, each under its socket's name.
func combineBundle(x *gn.Exec) error {
	b := &gn.Bundle{}
	for _, s := range gn.ItemSockets(x.Node.Inputs) {
		v, err := x.In(s.Identifier)
		if err != nil {
			return err
		}
		b = b.With(s.Name, v)
	}
	x.Set("Bundle", gn.Value{Type: gn.TBundle, Bundle: b})
	return nil
}

// separateBundle sets each item output to the bundle's item of its name, zero when there is none or it does not convert.
func separateBundle(x *gn.Exec) error {
	b, err := bundleIn(x)
	if err != nil {
		return err
	}
	for _, s := range gn.ItemSockets(x.Node.Outputs) {
		if v, ok := b.Get(s.Name); ok {
			if c, ok := v.Convert(s.Type); ok {
				x.Set(s.Identifier, c)
			}
		}
	}
	return nil
}

// joinBundle joins the bundles linked to it into one; of items with the same name, the one from the link drawn highest, the last linked, is kept. Nested bundles are not merged.
func joinBundle(x *gn.Exec) error {
	vs, err := x.Ins("Bundle")
	if err != nil {
		return err
	}
	out := &gn.Bundle{}
	for _, v := range vs {
		if v.Bundle == nil {
			continue
		}
		for _, it := range v.Bundle.Items {
			if _, ok := out.Get(it.Name); !ok {
				out.Items = append(out.Items, it)
			}
		}
	}
	x.Set("Bundle", gn.Value{Type: gn.TBundle, Bundle: out})
	return nil
}

// getBundleItem reads the item at Path as the type of its Item output, and with Remove on passes the bundle on without it.
func getBundleItem(x *gn.Exec) error {
	b, err := bundleIn(x)
	if err != nil {
		return err
	}
	path, err := pathIn(x)
	if err != nil {
		return err
	}
	rm, err := x.Single("Remove", gn.TBool)
	if err != nil {
		return err
	}
	item := x.Node.Out("Item")
	v, ok := lookup(b, path)
	if ok && item != nil {
		v, ok = v.Convert(item.Type)
	}
	if ok {
		x.Set("Item", v)
		if rm.B[0] {
			b = remove(b, path)
		}
	}
	x.Set("Exists", gn.FieldValue(gn.Single(gn.BoolValue(ok))))
	x.Set("Bundle", gn.Value{Type: gn.TBundle, Bundle: b})
	return nil
}

// storeBundleItem sets the item at Path to its Item input, making the bundles the path goes through, in place of any item that is not one.
func storeBundleItem(x *gn.Exec) error {
	b, err := bundleIn(x)
	if err != nil {
		return err
	}
	path, err := pathIn(x)
	if err != nil {
		return err
	}
	if path != nil {
		v, err := x.In("Item")
		if err != nil {
			return err
		}
		b = store(b, path, v)
	}
	x.Set("Bundle", gn.Value{Type: gn.TBundle, Bundle: b})
	return nil
}

// bundleIn returns the node's Bundle input, an empty bundle when nothing is linked.
func bundleIn(x *gn.Exec) (*gn.Bundle, error) {
	v, err := x.In("Bundle")
	if err != nil {
		return nil, err
	}
	if v.Bundle == nil {
		return &gn.Bundle{}, nil
	}
	return v.Bundle, nil
}

// pathIn returns the names the node's Path input goes through, nil for a path that names nothing.
func pathIn(x *gn.Exec) ([]string, error) {
	p, err := x.Single("Path", gn.TString)
	if err != nil {
		return nil, err
	}
	return splitPath(p.S[0]), nil
}

// splitPath splits path p into names, nil for an empty path or one with an empty name.
func splitPath(p string) []string {
	p = strings.TrimSuffix(p, "/")
	if p == "" {
		return nil
	}
	names := strings.Split(p, "/")
	for _, n := range names {
		if n == "" {
			return nil
		}
	}
	return names
}

// lookup returns the item of b at path, false when there is none.
func lookup(b *gn.Bundle, path []string) (gn.Value, bool) {
	if len(path) == 0 {
		return gn.Value{}, false
	}
	for _, name := range path[:len(path)-1] {
		v, ok := b.Get(name)
		if !ok || v.Bundle == nil {
			return gn.Value{}, false
		}
		b = v.Bundle
	}
	return b.Get(path[len(path)-1])
}

// remove returns b without the item at path, which exists.
func remove(b *gn.Bundle, path []string) *gn.Bundle {
	out := &gn.Bundle{}
	for _, it := range b.Items {
		switch {
		case it.Name != path[0]:
		case len(path) == 1:
			continue
		default:
			it.Value = gn.Value{Type: gn.TBundle, Bundle: remove(it.Value.Bundle, path[1:])}
		}
		out.Items = append(out.Items, it)
	}
	return out
}

// store returns b with the item at path set to v.
func store(b *gn.Bundle, path []string, v gn.Value) *gn.Bundle {
	if len(path) == 1 {
		return b.With(path[0], v)
	}
	inner, ok := b.Get(path[0])
	if !ok || inner.Bundle == nil {
		inner = gn.Value{Type: gn.TBundle, Bundle: &gn.Bundle{}}
	}
	return b.With(path[0], gn.Value{Type: gn.TBundle, Bundle: store(inner.Bundle, path[1:], v)})
}
