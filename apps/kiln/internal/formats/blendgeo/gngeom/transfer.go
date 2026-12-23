package gngeom

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// transferIDs are the domains Transfer Attributes matches elements on and the names of their ID inputs, after Target or Source.
var transferIDs = []struct {
	domain gn.Domain
	name   string
}{{gn.Point, "Point ID"}, {gn.Edge, "Edge ID"}, {gn.Face, "Face ID"}, {gn.Corner, "Corner ID"}, {gn.Curve, "Curve ID"}, {gn.Instance, "Instance ID"}}

// transferImplicit gives every ID input of Transfer Attributes the index.
func transferImplicit() map[string]gn.Implicit {
	out := map[string]gn.Implicit{}
	for _, id := range transferIDs {
		out["Target "+id.name] = gn.ImplicitIndex
		out["Source "+id.name] = gn.ImplicitIndex
	}
	return out
}

// transferAttributes is Transfer Attributes: each attribute of a component of Source whose name Attribute Names matches, or with Exclude Names each one it does not, exactly or in Wildcard mode as a pattern whose first * stands for any run of characters, is copied onto the component of its kind of Target, on the attribute's domain and as its data type. A target element takes the value of the first source element whose ID is its own; the others keep the target's own values of an attribute of that name, converted, or zero. The attributes starting with a dot and anonymous ones are left out; Transferred Names lists the names copied, each once, in the order the source components hold them, where Blender's order is its own. Nested instances are not reached.
func transferAttributes(x *gn.Exec) error {
	tgt, err := x.Geometry("Target")
	if err != nil {
		return err
	}
	src, err := x.Geometry("Source")
	if err != nil {
		return err
	}
	mode, err := x.Single("Pattern Mode", gn.TMenu)
	if err != nil {
		return err
	}
	exclude, err := x.Single("Exclude Names", gn.TBool)
	if err != nil {
		return err
	}
	names, err := x.In("Attribute Names")
	if err != nil {
		return err
	}
	var pats []string
	switch {
	case names.List != nil:
		l := gn.ConvertArray(names.List, gn.TString)
		for i := range l.Len() {
			pats = append(pats, l.Str(i))
		}
	case names.Field != nil && names.Field.IsSingle():
		pats = append(pats, gn.ConvertArray(names.Field.Value(), gn.TString).Str(0))
	}
	match := func(name string) bool {
		for _, p := range pats {
			if pre, suf, ok := strings.Cut(p, "*"); ok && mode.I[0] == 1 {
				if len(name) >= len(pre)+len(suf) && strings.HasPrefix(name, pre) && strings.HasSuffix(name, suf) {
					return true
				}
			} else if name == p {
				return true
			}
		}
		return false
	}
	ids := map[gn.Domain][2]*gn.Field{}
	for _, id := range transferIDs {
		t, err := x.Field("Target "+id.name, gn.TInt)
		if err != nil {
			return err
		}
		s, err := x.Field("Source "+id.name, gn.TInt)
		if err != nil {
			return err
		}
		ids[id.domain] = [2]*gn.Field{t, s}
	}
	out := tgt
	var done []string
	seen := map[string]bool{}
	for _, tc := range tgt.Components() {
		var sc gn.Component
		for _, c := range src.Components() {
			if fmt.Sprintf("%T", c) == fmt.Sprintf("%T", tc) {
				sc = c
			}
		}
		if sc == nil {
			continue
		}
		// look holds, for each domain, the source element each target element takes its values from, -1 for none.
		look := map[gn.Domain][]int{}
		lookup := func(d gn.Domain) ([]int, error) {
			if l, ok := look[d]; ok {
				return l, nil
			}
			sid, err := gn.NewContext(sc, d).EvalFull(ids[d][1])
			if err != nil {
				return nil, err
			}
			tid, err := gn.NewContext(tc, d).EvalFull(ids[d][0])
			if err != nil {
				return nil, err
			}
			first := make(map[int32]int, sid.Len())
			for j := range sid.Len() {
				if _, ok := first[sid.Int(j)]; !ok {
					first[sid.Int(j)] = j
				}
			}
			l := make([]int, tid.Len())
			for i := range l {
				l[i] = -1
				if j, ok := first[tid.Int(i)]; ok {
					l[i] = j
				}
			}
			look[d] = l
			return l, nil
		}
		var nc gn.Component
		for _, a := range sc.Attrs().List {
			if strings.HasPrefix(a.Name, ".") || gn.IsAnonymous(a.Name) || match(a.Name) == exclude.B[0] {
				continue
			}
			l, err := lookup(a.Domain)
			if err != nil {
				return err
			}
			data := gn.NewArray(a.Data.Type, len(l))
			own, ok, err := gn.Read(tc, a.Name, a.Domain)
			if err != nil {
				return err
			}
			if ok {
				own = gn.ConvertArray(own, a.Data.Type)
				for i := range l {
					data.Copy(i, own, i)
				}
			}
			for i, j := range l {
				if j >= 0 {
					data.Copy(i, a.Data, j)
				}
			}
			if nc == nil {
				nc = gn.CopyComponent(tc)
			}
			nc.Attrs().Set(&gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: data})
			if !seen[a.Name] {
				seen[a.Name] = true
				done = append(done, a.Name)
			}
		}
		if nc != nil {
			out = out.Replace(nc)
		}
	}
	list := gn.NewArray(gn.TString, len(done))
	copy(list.S, done)
	x.Set("Target", gn.GeometryValue(out))
	x.Set("Transferred Names", gn.ListValue(list))
	return nil
}
