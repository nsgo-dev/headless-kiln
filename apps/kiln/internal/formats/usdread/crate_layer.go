package usdread

import (
	"cmp"
	"errors"
	"slices"
	"strings"
)

// interpolated reports whether Read evaluates attribute name over time; of any other sampled attribute, such as a deforming mesh's points, it keeps the first sample, so the rest are not unpacked.
func interpolated(name string) bool {
	switch name {
	case "translations", "rotations", "scales", "blendShapeWeights":
		return true
	}
	return strings.HasPrefix(name, "xformOp:")
}

// fieldNames maps the fields the text format writes under another name.
var fieldNames = map[string]string{"documentation": "doc", "variantSelection": "variants", "variantSetNames": "variantSets"}

func newPrim(specifier, name string) *Prim {
	return &Prim{Specifier: specifier, Name: name, Meta: map[string]Value{}, Attrs: map[string]*Attr{}}
}

// layer builds the layer the specs describe, as the text parser does from the same layer's text.
func (c *crate) layer() (*Layer, error) {
	l := &Layer{Path: c.name, Meta: map[string]Value{}}
	// prims holds each prim and variant by its path, order the names its primChildren, properties and variantSetChildren give the order of.
	prims := make([]*Prim, len(c.nodes))
	type order struct{ prims, props, sets []string }
	orders := make([]order, len(c.nodes))
	var made []uint32
	for _, s := range c.specs {
		if uint64(s.path) >= uint64(len(c.nodes)) || c.nodes[s.path].kind == nodeNone {
			return nil, errors.New("a spec has no path")
		}
		n := &c.nodes[s.path]
		if prims[s.path] != nil {
			continue
		}
		switch {
		case s.kind == specPseudoRoot && n.kind == nodeRoot:
			prims[s.path] = newPrim("def", "")
		case s.kind == specPrim && n.kind == nodePrim:
			prims[s.path] = newPrim("over", n.text)
		case s.kind == specVariant && n.kind == nodeVariant:
			_, variant, _ := strings.Cut(strings.Trim(n.text, "{}"), "=")
			prims[s.path] = newPrim("over", variant)
		default:
			continue
		}
		if err := c.spend(400); err != nil {
			return nil, err
		}
		made = append(made, s.path)
	}
	for _, s := range c.specs {
		n := &c.nodes[s.path]
		var err error
		switch s.kind {
		case specPseudoRoot:
			if n.kind == nodeRoot {
				err = c.eachField(s, func(f crateField) error { return c.layerField(l, &orders[s.path].prims, f) })
			}
		case specPrim, specVariant:
			if p := prims[s.path]; p != nil && n.kind != nodeRoot {
				o := &orders[s.path]
				err = c.eachField(s, func(f crateField) error { return c.primField(p, &o.prims, &o.props, &o.sets, f) })
			}
		case specAttribute, specRelationship:
			if n.kind != nodeProp || prims[n.parent] == nil || c.nodes[n.parent].kind == nodeRoot {
				continue
			}
			p := prims[n.parent]
			a := &Attr{Name: n.text, Rel: s.kind == specRelationship}
			if err = c.eachField(s, func(f crateField) error { return c.attrField(a, f) }); err != nil {
				return nil, err
			}
			if _, ok := p.Attrs[a.Name]; !ok {
				p.AttrOrder = append(p.AttrOrder, a.Name)
			}
			p.Attrs[a.Name] = a
		}
		if err != nil {
			return nil, err
		}
	}
	for _, i := range made {
		n := &c.nodes[i]
		if n.kind == nodeRoot || prims[n.parent] == nil {
			continue
		}
		up := prims[n.parent]
		if n.kind == nodePrim {
			up.Children = append(up.Children, prims[i])
			continue
		}
		set, _, _ := strings.Cut(strings.Trim(n.text, "{}"), "=")
		if up.Variants == nil {
			up.Variants = map[string]map[string]*Prim{}
		}
		if up.Variants[set] == nil {
			up.Variants[set] = map[string]*Prim{}
			up.VariantOrder = append(up.VariantOrder, set)
		}
		up.Variants[set][prims[i].Name] = prims[i]
	}
	for _, i := range made {
		p, o := prims[i], &orders[i]
		sortAs(p.Children, o.prims, func(ch *Prim) string { return ch.Name })
		sortAs(p.AttrOrder, o.props, func(s string) string { return s })
		sortAs(p.VariantOrder, o.sets, func(s string) string { return s })
		if c.nodes[i].kind == nodeRoot {
			l.Prims = p.Children
		}
	}
	return l, nil
}

// sortAs sorts items into the order their names have in names, those it lacks last as they stand.
func sortAs[T any](items []T, names []string, name func(T) string) {
	if len(items) < 2 || len(names) == 0 {
		return
	}
	at := make(map[string]int, len(names))
	for i, n := range names {
		if _, dup := at[n]; !dup {
			at[n] = i
		}
	}
	pos := func(it T) int {
		if i, ok := at[name(it)]; ok {
			return i
		}
		return len(names)
	}
	slices.SortStableFunc(items, func(a, b T) int { return cmp.Compare(pos(a), pos(b)) })
}

// eachField calls f with every field of s's field set.
func (c *crate) eachField(s crateSpec, f func(crateField) error) error {
	for i := uint64(s.fields); i < uint64(len(c.fieldSets)) && c.fieldSets[i] != crateNoIndex; i++ {
		// Specs share field sets, so a long one can be walked many times.
		if err := c.spend(64); err != nil {
			return err
		}
		if err := f(c.fields[c.fieldSets[i]]); err != nil {
			return err
		}
	}
	return nil
}

func (c *crate) tokensOf(f crateField, dst *[]string) error {
	v, err := c.value(f.rep)
	*dst = tokens(&v)
	return err
}

// meta records field f in m under the name the text format gives it.
func (c *crate) meta(m map[string]Value, f crateField) error {
	v, err := c.value(f.rep)
	if err != nil || v.Kind == KindNone {
		return err
	}
	name := f.name
	if n, ok := fieldNames[name]; ok {
		name = n
	}
	m[name] = v
	return nil
}

func (c *crate) layerField(l *Layer, children *[]string, f crateField) error {
	switch f.name {
	case "primChildren":
		return c.tokensOf(f, children)
	case "subLayerOffsets":
		return nil
	case "subLayers":
		var subs []string
		if err := c.tokensOf(f, &subs); err != nil {
			return err
		}
		v := Value{Kind: KindList}
		for _, s := range subs {
			it := c.asset(s)
			l.SubLayers = append(l.SubLayers, it.Asset)
			v.Items = append(v.Items, it)
		}
		l.Meta[f.name] = v
		return nil
	}
	return c.meta(l.Meta, f)
}

func (c *crate) primField(p *Prim, children, props, sets *[]string, f crateField) error {
	switch f.name {
	case "primChildren":
		return c.tokensOf(f, children)
	case "properties":
		return c.tokensOf(f, props)
	case "variantSetChildren":
		return c.tokensOf(f, sets)
	case "variantChildren":
		return nil
	case "specifier":
		v, err := c.value(f.rep)
		if err == nil && v.Kind == KindNumber && v.Num >= 0 && v.Num <= 2 {
			p.Specifier = [3]string{"def", "over", "class"}[int(v.Num)]
		}
		return err
	case "typeName":
		v, err := c.value(f.rep)
		p.Type = v.Text()
		return err
	case "references", "payload":
		v, err := c.value(f.rep)
		if err == nil {
			primMeta(p, c.name, v.Op, f.name, v)
		}
		return err
	case "inheritPaths", "specializes":
		v, err := c.value(f.rep)
		if len(v.Items) > 0 {
			arc := "inherits"
			if f.name == "specializes" {
				arc = f.name
			}
			primMeta(p, c.name, v.Op, arc, v)
		}
		return err
	}
	return c.meta(p.Meta, f)
}

func (c *crate) attrField(a *Attr, f crateField) error {
	switch f.name {
	case "connectionChildren", "targetChildren", "spline":
		return nil
	case "timeSamples":
		var err error
		a.Samples, err = c.samples(f.rep, !interpolated(a.Name))
		return err
	}
	v, err := c.value(f.rep)
	if err != nil {
		return err
	}
	switch f.name {
	case "typeName":
		a.Type, a.Array = strings.CutSuffix(v.Text(), "[]")
	case "custom":
		a.Custom = v.Num != 0
	case "variability":
		a.Uniform = !a.Rel && v.Num != 0
	case "default":
		if v.Kind != KindNone && !(v.Kind == KindToken && v.Str == "None") {
			a.Default = &v
		}
	case "connectionPaths":
		for _, it := range v.Items {
			a.Connect = append(a.Connect, it.Str)
		}
	case "targetPaths":
		for _, it := range v.Items {
			a.Targets = append(a.Targets, it.Str)
		}
	default:
		if a.Meta == nil {
			a.Meta = map[string]Value{}
		}
		return c.meta(a.Meta, f)
	}
	return nil
}
