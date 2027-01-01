package formspec

import (
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Off reports whether n, the value of key, switches the key off, as in mirror: false or edges: none, which then reads like a key that is not there. It does not where the key must be given, where false or none is a value of its own, or for a plain number, whose default is not nothing.
func (o *Object) Off(key string, n *yaml.Node) bool {
	f, ok := o.Field(key)
	if !ok || f.Required || n.Kind != yaml.ScalarNode {
		return false
	}
	word := strings.ToLower(strings.TrimSpace(n.Value))
	if n.ShortTag() == "!!null" {
		return takesMore(f.Type, "")
	}
	return slices.Contains([]string{"false", "none", "off"}, word) && takesMore(f.Type, word)
}

// takesMore reports whether t takes other values than plain numbers and word is none of them, where free text takes every word but false.
func takesMore(t *Type, word string) bool {
	switch t.Kind {
	case KBool, KAny:
		return false
	case KNumber, KInteger, KExpr:
		return false
	case KString:
		if len(t.Enum) == 0 {
			return word == "" || word == "false"
		}
		return !slices.Contains(t.Enum, word)
	case KAnyOf:
		more := false
		for _, a := range t.Alts {
			switch a.Kind {
			case KNumber, KInteger, KExpr:
				continue
			}
			if !takesMore(a, word) {
				return false
			}
			more = true
		}
		return more
	}
	return true
}
