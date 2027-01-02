package formspec

import (
	"strconv"
	"strings"
)

// Spec returns the format's language reference: its conventions, one line per object listing every key as name[|alias][!]:type[=default][ unit][ (note)], one line per variant listing the keys it reads, and a minimal example. ! marks a required key.
func Spec(f *Format) string {
	var b strings.Builder
	b.WriteString(Head(f))
	for _, o := range f.Objects() {
		b.WriteString(ObjectText(o))
	}
	if f.Example != "" {
		b.WriteString("Example:\n")
		b.WriteString(f.Example)
		if !strings.HasSuffix(f.Example, "\n") {
			b.WriteByte('\n')
		}
	}
	return b.String()
}

// Head returns the lines the reference starts with: the format's title, its conventions and what the file is when it is not one Root object.
func Head(f *Format) string {
	var b strings.Builder
	b.WriteString(f.Title)
	b.WriteByte('\n')
	for _, n := range f.Notes {
		b.WriteString(n)
		b.WriteByte('\n')
	}
	switch {
	case f.List:
		b.WriteString("The file is a list of " + f.Root.Name + ".\n")
	case f.BareKey != "":
		b.WriteString("The file may also be its " + f.BareKey + " list alone.\n")
	case f.Map:
		b.WriteString("The file maps names to " + f.Root.Name + ".\n")
	}
	return b.String()
}

// ObjectText returns o's part of the reference: its line of keys and a line for each variant.
func ObjectText(o *Object) string {
	var b strings.Builder
	b.WriteString(o.Name)
	b.WriteString(": ")
	if o.Doc != "" {
		b.WriteString(o.Doc)
		b.WriteByte(' ')
	}
	// Keys a variant reads are listed on its line rather than the object's.
	inVariant := map[string]bool{}
	for _, v := range o.Variants {
		for _, p := range v.Params {
			for _, n := range strings.Split(p.Name, "|") {
				inVariant[n] = true
			}
		}
	}
	var names, suffixes []string
	for _, fd := range o.Fields {
		if inVariant[fd.Name] || fd.Old {
			continue
		}
		name, suffix := fieldText(o, fd)
		// Consecutive keys of one type, default, unit and note share it: minX,maxX:e.
		if n := len(names); n > 0 && suffix == suffixes[n-1] && len(fd.Aliases) == 0 && !strings.ContainsAny(names[n-1], "|!") && !fd.Required {
			names[n-1] += "," + name
			continue
		}
		names, suffixes = append(names, name), append(suffixes, suffix)
	}
	for i := range names {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(names[i])
		b.WriteString(suffixes[i])
	}
	b.WriteByte('\n')
	for _, v := range o.Variants {
		b.WriteString(" ")
		b.WriteString(VariantText(o, v))
		b.WriteByte('\n')
	}
	return b.String()
}

// Tokens estimates the tokens of s as its characters divided by four.
func Tokens(s string) int { return (len(s) + 3) / 4 }

// fieldText returns a field's name with its aliases and required mark, and the rest of its entry: :type, =default, unit and (note).
func fieldText(o *Object, fd Field) (string, string) {
	name := strings.Join(append([]string{fd.Name}, fd.Aliases...), "|")
	if fd.Required {
		name += "!"
	}
	var b strings.Builder
	b.WriteByte(':')
	if fd.Name == o.Tag && len(o.Variants) > 0 && fd.Type.Kind == KString && fd.Type.Enum == nil && fd.Type.Label == "" {
		b.WriteString("variant")
	} else {
		b.WriteString(Label(fd.Type))
	}
	writeSuffix(&b, fd.Default, fd.Unit, fd.Doc)
	return name, b.String()
}

func writeSuffix(b *strings.Builder, def, unit, doc string) {
	if def != "" {
		b.WriteByte('=')
		b.WriteString(def)
	}
	if unit != "" {
		b.WriteByte(' ')
		b.WriteString(unit)
	}
	if doc != "" {
		b.WriteString(" (")
		b.WriteString(doc)
		b.WriteByte(')')
	}
}

// VariantText is a variant's line in the reference: its name and aliases, then each key it reads with the type of o's field of that name (left out for a plain number or expression), its default here, unit and note.
func VariantText(o *Object, v Variant) string {
	var b strings.Builder
	b.WriteString(strings.Join(append([]string{v.Name}, v.Aliases...), "|"))
	b.WriteString(":")
	for i, p := range v.Params {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteByte(' ')
		b.WriteString(p.Name)
		fd, ok := o.Field(strings.Split(p.Name, "|")[0])
		if ok && !strings.Contains(p.Name, "|") {
			for _, a := range fd.Aliases {
				b.WriteByte('|')
				b.WriteString(a)
			}
		}
		if p.Required {
			b.WriteByte('!')
		}
		unit := ""
		if ok {
			t := fd.Type
			if p.Type != nil {
				t = p.Type
			}
			if k := t.Kind; k != KExpr && k != KNumber || t.Label != "" {
				b.WriteByte(':')
				b.WriteString(Label(t))
			}
			if !strings.Contains(p.Name, "|") {
				unit = fd.Unit
			}
		}
		writeSuffix(&b, p.Default, unit, p.Doc)
	}
	if v.Doc != "" {
		if len(v.Params) > 0 {
			b.WriteByte(';')
		}
		b.WriteByte(' ')
		b.WriteString(v.Doc)
	}
	return b.String()
}

// Label is the short name the reference gives t: s, n, i, b and e for a string, number, integer, boolean and expression, a|b for one of several values or types, vN for a vector of N values, [t] for a list, {name:t} for a mapping and an object's name.
func Label(t *Type) string {
	if t.Label != "" {
		return t.Label
	}
	switch t.Kind {
	case KString:
		if len(t.Enum) > 0 {
			return strings.Join(t.Enum, "|")
		}
		return "s"
	case KNumber:
		return "n"
	case KInteger:
		return "i"
	case KBool:
		return "b"
	case KExpr:
		return "e"
	case KList:
		if t.Len > 0 {
			return "v" + strconv.Itoa(t.Len)
		}
		return "[" + Label(t.Elem) + "]"
	case KTuple:
		ls := make([]string, len(t.Items))
		for i, it := range t.Items {
			ls[i] = Label(it)
		}
		return "[" + strings.Join(ls, ",") + "]"
	case KMap:
		return "{name:" + Label(t.Elem) + "}"
	case KObject:
		return t.Obj.Name
	case KAny:
		return "any"
	case KAnyOf:
		ls := make([]string, len(t.Alts))
		for i, a := range t.Alts {
			ls[i] = Label(a)
		}
		return strings.Join(ls, "|")
	}
	return "?"
}
