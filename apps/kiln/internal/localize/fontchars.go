package localize

import (
	"fmt"
	"slices"
	"unicode"

	"github.com/nsgo-dev/nsgo-game/pkg/l10n"
	"github.com/nsgo-dev/nsgo-game/pkg/text"
)

// FontChars returns the distinct characters of every string the table holds in locales, merged with extra, sorted by code point: the set an NSGo Game font target bakes to draw those strings. Each string loses its {placeholders} and rich-text markup and its control characters first, as NSGo Game's own charsFrom collection (assetbuild.ExtractTextChars) does, since the game draws neither.
func (t *Table) FontChars(locales []string, extra string) string {
	seen := map[rune]bool{}
	add := func(s string) {
		for _, r := range s {
			if !unicode.IsControl(r) {
				seen[r] = true
			}
		}
	}
	for _, loc := range locales {
		for _, s := range t.Strings[loc] {
			add(text.ParseRich(l10n.StripPlaceholders(s)).PlainText())
		}
	}
	add(extra)
	runes := make([]rune, 0, len(seen))
	for r := range seen {
		runes = append(runes, r)
	}
	slices.Sort(runes)
	return string(runes)
}

// MissingGlyphs lists the characters of chars that f has no glyph for, as "U+4E2D Han", skipping the space and format characters that are drawn without one.
func MissingGlyphs(f *Font, chars string) ([]string, error) {
	c, err := NewChain(f)
	if err != nil {
		return nil, err
	}
	var missing []string
	for _, r := range chars {
		if invisible(r) || unicode.IsSpace(r) || c.Has(r) {
			continue
		}
		missing = append(missing, fmt.Sprintf("%s %s", quoteRune(r), Script(r)))
	}
	return missing, nil
}
