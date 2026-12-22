package gngeom

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// storeNamedAttribute stores Value on the selected elements of its domain of every component that has that domain, as its data type.
func storeNamedAttribute(x *gn.Exec) error {
	st := x.Storage()
	dt, ok := gn.DataTypeStored(st.Int("data_type"))
	if !ok {
		return fmt.Errorf("its data type %d is not known", st.Int("data_type"))
	}
	d := gn.Domain(st.Int("domain"))
	name, err := x.Single("Name", gn.TString)
	if err != nil {
		return err
	}
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	value, err := x.Field("Value", dt.Type())
	if err != nil {
		return err
	}
	return geometryNode(x, "Geometry", func(c gn.Component) (gn.Component, error) {
		if name.S[0] == "" {
			return c, nil
		}
		return write(c, name.S[0], d, dt, sel, value)
	})
}

// setter returns the node that writes field input key, of type t, to attribute name on domain d of the components it applies to (of every kind when it is nil), through geometry input geo; a nil d is each component's point domain.
func setter(geo, key, name string, dt gn.DataType, d *gn.Domain, applies func(gn.Component) bool) gn.NodeFunc {
	return func(x *gn.Exec) error {
		sel, err := x.Field("Selection", gn.TBool)
		if err != nil {
			return err
		}
		value, err := x.Field(key, dt.Type())
		if err != nil {
			return err
		}
		return geometryNode(x, geo, func(c gn.Component) (gn.Component, error) {
			if applies != nil && !applies(c) {
				return c, nil
			}
			dom := pointDomain(c)
			if d != nil {
				dom = *d
			}
			return write(c, name, dom, dt, sel, value)
		})
	}
}

func isMesh(c gn.Component) bool   { _, ok := c.(*gn.Mesh); return ok }
func isPoints(c gn.Component) bool { _, ok := c.(*gn.PointCloud); return ok }

func domainPtr(d gn.Domain) *gn.Domain { return &d }

var (
	setID            = setter("Geometry", "ID", "id", gn.DInt, nil, nil)
	setMaterialIndex = setter("Geometry", "Material Index", "material_index", gn.DInt, domainPtr(gn.Face), isMesh)
	setPointRadius   = setter("Points", "Radius", "radius", gn.DFloat, domainPtr(gn.Point), isPoints)
)

// setShadeSmooth marks the selected faces or edges, as its domain setting picks, smooth or sharp, through the sharp_face or sharp_edge attribute.
func setShadeSmooth(x *gn.Exec) error {
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	smooth, err := x.Field("Shade Smooth", gn.TBool)
	if err != nil {
		return err
	}
	sharp := gn.Map("Set Shade Smooth", []*gn.Field{smooth}, gn.TBool, func(c *gn.Call, i int) { c.Out(0).SetBool(i, !c.Bool(0, i)) })
	name, d := "sharp_face", gn.Face
	if x.Prop("custom1") == 1 {
		name, d = "sharp_edge", gn.Edge
	}
	return geometryNode(x, "Geometry", func(c gn.Component) (gn.Component, error) {
		if !isMesh(c) {
			return c, nil
		}
		return write(c, name, d, gn.DBool, sel, sharp)
	})
}

func setGeometryName(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	name, err := x.Single("Name", gn.TString)
	if err != nil {
		return err
	}
	out := g.Copy()
	out.Name = name.S[0]
	x.Set("Geometry", gn.GeometryValue(out))
	return nil
}

// captureAttribute evaluates each item's value, and the selection, on its domain of every component that has it and keeps them in anonymous attributes, whose fields its outputs are: what the values were at this point, read later even after the geometry changes. Unselected elements keep the zero value.
func captureAttribute(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	d := gn.Domain(x.Storage().Int("domain"))
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	type item struct {
		out   string
		dt    gn.DataType
		name  string
		value *gn.Field
	}
	all := gn.Single(gn.BoolValue(true))
	captured := []item{{out: "Selection", dt: gn.DBool, name: gn.NewAnonymous("Selection"), value: sel}}
	for k, in := range x.Node.Inputs {
		if k < 2 || in.Identifier == "__extend__" || in.Type == gn.TNone || k >= len(x.Node.Outputs) {
			continue
		}
		v, err := x.Field(in.Identifier, in.Type)
		if err != nil {
			return err
		}
		captured = append(captured, item{out: x.Node.Outputs[k].Identifier, dt: gn.DataTypeOf(in.Type), name: gn.NewAnonymous(in.Name), value: v})
	}
	out, err := eachComponent(g, func(c gn.Component) (gn.Component, error) {
		for _, it := range captured {
			s := sel
			if it.out == "Selection" {
				s = all
			}
			var err error
			if c, err = write(c, it.name, d, it.dt, s, it.value); err != nil {
				return nil, err
			}
		}
		return c, nil
	})
	if err != nil {
		return err
	}
	x.Set("Geometry", gn.GeometryValue(out))
	for _, it := range captured {
		t := it.dt.Type()
		x.SetField(it.out, gn.FromInput(t, gn.NamedInput{Name: it.name, Type: t}))
	}
	return nil
}

// removable reports whether attribute name of component c can be removed or renamed: one nodes can see that is not required.
func removable(c gn.Component, name string) bool {
	if strings.HasPrefix(name, ".") {
		return false
	}
	b, ok := gn.Builtin(c, name)
	return !ok || !b.Required
}

// removeAttribute removes the attributes Name matches, exactly or, in wildcard mode, as a pattern whose first * stands for any run of characters.
func removeAttribute(x *gn.Exec) error {
	mode, err := x.Single("Pattern Mode", gn.TMenu)
	if err != nil {
		return err
	}
	pat, err := x.Single("Name", gn.TString)
	if err != nil {
		return err
	}
	match := func(name string) bool { return name == pat.S[0] }
	if mode.I[0] == 1 {
		if pre, suf, ok := strings.Cut(pat.S[0], "*"); ok {
			match = func(name string) bool {
				return len(name) >= len(pre)+len(suf) && strings.HasPrefix(name, pre) && strings.HasSuffix(name, suf)
			}
		}
	}
	return geometryNode(x, "Geometry", func(c gn.Component) (gn.Component, error) {
		var names []string
		for _, a := range c.Attrs().List {
			if match(a.Name) && removable(c, a.Name) {
				names = append(names, a.Name)
			}
		}
		if len(names) == 0 {
			return c, nil
		}
		out := gn.CopyComponent(c)
		for _, n := range names {
			out.Attrs().Remove(n)
		}
		return out, nil
	})
}

// renameAttribute renames attribute Old to New or, in prefix mode, every attribute starting with Old to start with New instead. An attribute New already names is replaced only with Overwrite on, and a built-in one only by an attribute of its domain and type.
func renameAttribute(x *gn.Exec) error {
	mode, err := x.Single("Mode", gn.TMenu)
	if err != nil {
		return err
	}
	ins, err := x.Fields(gn.TString, "Old", "New")
	if err != nil {
		return err
	}
	overwrite, err := x.Single("Overwrite", gn.TBool)
	if err != nil {
		return err
	}
	if !ins[0].IsSingle() || !ins[1].IsSingle() {
		return fmt.Errorf("the names take single values")
	}
	old, repl := ins[0].Value().S[0], ins[1].Value().S[0]
	return geometryNode(x, "Geometry", func(c gn.Component) (gn.Component, error) {
		type rename struct{ from, to string }
		var renames []rename
		for _, a := range c.Attrs().List {
			switch {
			case old == "":
			case mode.I[0] == 0 && a.Name == old:
				renames = append(renames, rename{a.Name, repl})
			case mode.I[0] == 1 && strings.HasPrefix(a.Name, old):
				renames = append(renames, rename{a.Name, repl + strings.TrimPrefix(a.Name, old)})
			}
		}
		if len(renames) == 0 {
			return c, nil
		}
		out := gn.CopyComponent(c)
		attrs := out.Attrs()
		for _, r := range renames {
			from, to := r.from, r.to
			a := attrs.Get(from)
			if a == nil || from == to || to == "" || !removable(c, from) || !removable(c, to) {
				continue
			}
			if b, ok := gn.Builtin(c, to); ok {
				if b.Domain != a.Domain || b.DataType != a.DataType {
					continue
				}
			} else if attrs.Get(to) != nil && !overwrite.B[0] {
				continue
			}
			attrs.Remove(to)
			for i, b := range attrs.List {
				if b == a {
					renamed := *a
					renamed.Name = to
					attrs.List[i] = &renamed
				}
			}
		}
		return out, nil
	})
}
