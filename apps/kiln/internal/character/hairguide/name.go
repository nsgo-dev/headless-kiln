package hairguide

import (
	"slices"
	"strings"
	"unicode"
)

// Named reports whether name, a node's, a mesh's or a material's, is that of hair that may swing: Hair, hair_back or PonytailMesh, but no hairband, beard or eyebrow.
func Named(name string) bool {
	var words []string
	var w []rune
	flush := func() {
		if len(w) > 0 {
			words = append(words, strings.ToLower(string(w)))
			w = w[:0]
		}
	}
	lower := false
	for _, r := range name {
		if !unicode.IsLetter(r) {
			flush()
			lower = false
			continue
		}
		if unicode.IsUpper(r) && lower {
			flush()
		}
		lower = unicode.IsLower(r)
		w = append(w, r)
	}
	flush()
	is := func(list ...string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return slices.Contains(list, w) })
	}
	return is("hair", "hairs", "hairstyle", "ponytail", "ponytails", "pigtail", "pigtails", "twintail", "twintails", "braid", "braids", "tress", "tresses", "dreads", "dreadlocks", "wig") &&
		!is("band", "pin", "clip", "tie", "ribbon", "bow", "flower", "brow", "brows", "lash", "lashes", "beard", "moustache", "mustache", "facial", "body", "chest", "brush", "net", "line", "piece")
}
