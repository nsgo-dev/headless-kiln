// Package gnstring evaluates the text nodes of Blender's geometry nodes: the String and Special Characters inputs, Value to String, String to Value and Format String, String Length, Slice, Reverse, Find in String, Match String, Replace String, Trim String, Set String Case, Split String, Join Strings and Tag Filter. Strings are sequences of Unicode code points, which positions, lengths and slices count.
//
// Written from the Blender manual and the values Blender 5.2 evaluates for testdata/gen/make_string_fixtures.py, without reference to Blender's source code.
package gnstring

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// Nodes returns the node types the package evaluates.
func Nodes() gn.Registry {
	return gn.Registry{
		"FunctionNodeInputString":            {Exec: inputString},
		"FunctionNodeInputSpecialCharacters": {Exec: specialCharacters},
		"FunctionNodeValueToString":          {Exec: valueToString},
		"FunctionNodeStringToValue":          {Exec: stringToValue},
		"FunctionNodeFormatString":           {Exec: formatString},
		"FunctionNodeStringLength":           {Exec: stringLength},
		"FunctionNodeSliceString":            {Exec: sliceString},
		"FunctionNodeReverseString":          {Exec: reverseString},
		"FunctionNodeFindInString":           {Exec: findInString},
		"FunctionNodeMatchString":            {Exec: matchString},
		"FunctionNodeReplaceString":          {Exec: replaceString},
		"FunctionNodeTrimString":             {Exec: trimString},
		"FunctionNodeSetStringCase":          {Exec: setStringCase},
		"FunctionNodeSplitString":            {Exec: splitString},
		"GeometryNodeStringJoin":             {Exec: stringJoin},
		"GeometryNodeTagFilter":              {Exec: tagFilter},
	}
}

func inputString(x *gn.Exec) error {
	x.SetField("String", gn.Single(gn.StringValue(x.Storage().CString("string"))))
	return nil
}

func specialCharacters(x *gn.Exec) error {
	x.SetField("Line Break", gn.Single(gn.StringValue("\n")))
	x.SetField("Tab", gn.Single(gn.StringValue("\t")))
	return nil
}

func stringLength(x *gn.Exec) error {
	s, err := x.Field("String", gn.TString)
	if err != nil {
		return err
	}
	x.SetField("Length", gn.Map("string length", []*gn.Field{s}, gn.TInt, func(c *gn.Call, i int) {
		c.Out(0).SetInt(i, int32(utf8.RuneCountInString(c.Str(0, i))))
	}))
	return nil
}

// sliceString is the code points of String from Position to Position plus Length, those of them inside the string.
func sliceString(x *gn.Exec) error {
	s, err := x.Field("String", gn.TString)
	if err != nil {
		return err
	}
	pl, err := x.Fields(gn.TInt, "Position", "Length")
	if err != nil {
		return err
	}
	x.SetField("String", gn.Map("slice string", []*gn.Field{s, pl[0], pl[1]}, gn.TString, func(c *gn.Call, i int) {
		r := []rune(c.Str(0, i))
		pos, n := int64(c.Int(1, i)), int64(c.Int(2, i))
		start, end := max(pos, 0), min(pos+n, int64(len(r)))
		if end > start {
			c.Out(0).SetStr(i, string(r[start:end]))
		}
	}))
	return nil
}

func reverseString(x *gn.Exec) error {
	s, err := x.Field("String", gn.TString)
	if err != nil {
		return err
	}
	x.SetField("String", gn.Map("reverse string", []*gn.Field{s}, gn.TString, func(c *gn.Call, i int) {
		r := []rune(c.Str(0, i))
		for a, b := 0, len(r)-1; a < b; a, b = a+1, b-1 {
			r[a], r[b] = r[b], r[a]
		}
		c.Out(0).SetStr(i, string(r))
	}))
	return nil
}

// findInString is the code point position of Search in String, the first from the start or the last from the end by Mode, and how many times it occurs without overlapping; 0 and 0 when it does not occur or is empty.
func findInString(x *gn.Exec) error {
	ss, err := x.Fields(gn.TString, "String", "Search")
	if err != nil {
		return err
	}
	mode, err := x.Field("Mode", gn.TMenu)
	if err != nil {
		return err
	}
	outs := gn.Function("find in string", []*gn.Field{ss[0], ss[1], mode}, []gn.Type{gn.TInt, gn.TInt}, func(c *gn.Call, i int) {
		s, sub := c.Str(0, i), c.Str(1, i)
		if sub == "" {
			return
		}
		count := strings.Count(s, sub)
		if count == 0 {
			return
		}
		at := strings.Index(s, sub)
		if c.Int(2, i) == 1 {
			at = strings.LastIndex(s, sub)
		}
		c.Out(0).SetInt(i, int32(utf8.RuneCountInString(s[:at])))
		c.Out(1).SetInt(i, int32(count))
	})
	x.SetField("First Found", outs[0])
	x.SetField("Count", outs[1])
	return nil
}

// matchString reports whether String starts with, ends with or contains Key, by Operation; an empty key matches.
func matchString(x *gn.Exec) error {
	ss, err := x.Fields(gn.TString, "String", "Key")
	if err != nil {
		return err
	}
	op, err := x.Field("Operation", gn.TMenu)
	if err != nil {
		return err
	}
	x.SetField("Result", gn.Map("match string", []*gn.Field{ss[0], ss[1], op}, gn.TBool, func(c *gn.Call, i int) {
		s, key := c.Str(0, i), c.Str(1, i)
		var ok bool
		switch c.Int(2, i) {
		case 0:
			ok = strings.HasPrefix(s, key)
		case 1:
			ok = strings.HasSuffix(s, key)
		default:
			ok = strings.Contains(s, key)
		}
		c.Out(0).SetBool(i, ok)
	}))
	return nil
}

// replaceString replaces every occurrence of Find in String, left to right without overlapping, by Replace; an empty Find replaces nothing.
func replaceString(x *gn.Exec) error {
	ss, err := x.Fields(gn.TString, "String", "Find", "Replace")
	if err != nil {
		return err
	}
	x.SetField("String", gn.Map("replace string", ss, gn.TString, func(c *gn.Call, i int) {
		s, find := c.Str(0, i), c.Str(1, i)
		if find != "" {
			s = strings.ReplaceAll(s, find, c.Str(2, i))
		}
		c.Out(0).SetStr(i, s)
	}))
	return nil
}

// whitespace is what Trim String's Whitespace option removes.
const whitespace = " \t\n\r"

// trimString removes the code points of Characters, and the whitespace when Whitespace is on, from the start and the end of String, as Start and End say.
func trimString(x *gn.Exec) error {
	ss, err := x.Fields(gn.TString, "String", "Characters")
	if err != nil {
		return err
	}
	bs, err := x.Fields(gn.TBool, "Whitespace", "Start", "End")
	if err != nil {
		return err
	}
	x.SetField("String", gn.Map("trim string", []*gn.Field{ss[0], ss[1], bs[0], bs[1], bs[2]}, gn.TString, func(c *gn.Call, i int) {
		s, cut := c.Str(0, i), c.Str(1, i)
		if c.Bool(2, i) {
			cut += whitespace
		}
		if cut != "" {
			if c.Bool(3, i) {
				s = strings.TrimLeft(s, cut)
			}
			if c.Bool(4, i) {
				s = strings.TrimRight(s, cut)
			}
		}
		c.Out(0).SetStr(i, s)
	}))
	return nil
}

// setStringCase maps every code point of String to its upper or lower case, by Case, one code point for one.
func setStringCase(x *gn.Exec) error {
	s, err := x.Field("String", gn.TString)
	if err != nil {
		return err
	}
	mode, err := x.Field("Case", gn.TMenu)
	if err != nil {
		return err
	}
	x.SetField("String", gn.Map("set string case", []*gn.Field{s, mode}, gn.TString, func(c *gn.Call, i int) {
		to := unicode.ToUpper
		if c.Int(1, i) == 1 {
			to = unicode.ToLower
		}
		c.Out(0).SetStr(i, strings.Map(to, c.Str(0, i)))
	}))
	return nil
}

// splitString is the list of the parts of String between its Separators, empty parts kept; String itself with no separator.
func splitString(x *gn.Exec) error {
	s, err := single(x, "String")
	if err != nil {
		return err
	}
	sep, err := single(x, "Separator")
	if err != nil {
		return err
	}
	parts := []string{s}
	if sep != "" {
		parts = strings.Split(s, sep)
	}
	list := gn.NewArray(gn.TString, len(parts))
	copy(list.S, parts)
	x.Set("List", gn.ListValue(list))
	return nil
}

// stringJoin joins the strings linked to Strings, in their order, with Delimiter between them. A list, or a string or delimiter that varies, joins as an empty string, as Blender takes such links as invalid.
func stringJoin(x *gn.Exec) error {
	delim, err := single(x, "Delimiter")
	if err != nil {
		return err
	}
	vs, err := x.Ins("Strings")
	if err != nil {
		return err
	}
	parts := make([]string, len(vs))
	for k, v := range vs {
		if v.Field != nil && v.Field.IsSingle() {
			if c, ok := gn.Convert(v.Field, gn.TString); ok {
				parts[k] = c.Value().Str(0)
			}
		}
	}
	x.SetField("String", gn.Single(gn.StringValue(strings.Join(parts, delim))))
	return nil
}

// tagFilter reports whether any of the comma-separated names of Tag Filter, each without the whitespace around it, is one of the list of Tags; an empty filter matches anything. Tags that are not a list are an empty list.
func tagFilter(x *gn.Exec) error {
	filter, err := single(x, "Tag Filter")
	if err != nil {
		return err
	}
	match := filter == ""
	if !match {
		tags, err := x.In("Tags")
		if err != nil {
			return err
		}
		if tags.List != nil && tags.List.Type == gn.TString {
			for _, name := range strings.Split(filter, ",") {
				name = strings.Trim(name, whitespace)
				for _, tag := range tags.List.S {
					match = match || tag == name
				}
			}
		}
	}
	x.SetField("Match", gn.Single(gn.BoolValue(match)))
	return nil
}

// single is string input key as a single value, empty for a field that varies, which Blender takes as an invalid link.
func single(x *gn.Exec, key string) (string, error) {
	f, err := x.Field(key, gn.TString)
	if err != nil {
		return "", err
	}
	if !f.IsSingle() {
		return "", nil
	}
	return f.Value().Str(0), nil
}
