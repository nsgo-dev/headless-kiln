// Package mediababble synthesizes the non-verbal character voices of `kiln babble`: a short blip per revealed character, or a vowel-formant syllable per vowel group with consonant bursts at onsets, timed to the reveal of NSGo Game's typewriter (pkg/text.Typewriter) so a game without voice actors plays speech sounds in sync with its text.
package mediababble

import (
	"strings"
	"unicode/utf8"

	"github.com/nsgo-dev/nsgo-game/pkg/text"
)

// Glyph is one unit NSGo Game's typewriter reveals: a grapheme cluster of the line's text, or an inline icon. Index is the glyphIndex Typewriter.OnReveal passes for it.
type Glyph struct {
	Index int
	// Text is the grapheme cluster; empty for an icon.
	Text string
	// Rune is the cluster's first rune, which the typewriter's punctuation pauses look up; 0 for an icon.
	Rune rune
	Icon bool
	// PauseBefore is the [pause=seconds] markup in front of the glyph.
	PauseBefore float64
	// Reveal is the time in seconds after the typewriter starts at which the glyph appears.
	Reveal float64
	// Gap is the time from this glyph's reveal to the next one's, or one step after the last glyph.
	Gap float64
}

// DefaultPauses returns the punctuation pauses of NSGo Game's text.DefaultPunctuationPause: a step multiplier after each listed rune.
func DefaultPauses() map[rune]float32 {
	return text.DefaultPunctuationPause()
}

// Plain returns the text the typewriter shows for markup: its glyphs' text, with a space for each icon.
func Plain(glyphs []Glyph) string {
	var b strings.Builder
	for _, g := range glyphs {
		if g.Icon {
			b.WriteByte(' ')
			continue
		}
		b.WriteString(g.Text)
	}
	return b.String()
}

// Glyphs splits markup into the units text.NewTypewriterString reveals and times each as a typewriter at speed characters per second with the given punctuation pauses does: the first glyph appears one step (1/speed seconds) after the start, each further glyph one step after the one before, plus (multiplier-1) steps after a rune of pauses with a multiplier above 1 and any [pause] markup in front of it. Line breaks are not units. The splitting and the times follow pkg/text/typewriter.go's buildTypewriterUnitsInto and Update.
func Glyphs(markup string, speed float64, pauses map[rune]float32) []Glyph {
	rt := text.ParseRich(markup)
	var out []Glyph
	var pending float32
	add := func(g Glyph) {
		g.Index = len(out)
		g.PauseBefore = float64(pending)
		pending = 0
		out = append(out, g)
	}
	toks := rt.Tokens
	for i := 0; i < len(toks); i++ {
		tok := toks[i]
		switch tok.Kind {
		case text.TokenPause:
			if tok.PauseSeconds > 0 {
				pending += tok.PauseSeconds
			}
		case text.TokenIcon:
			add(Glyph{Icon: true})
		case text.TokenGlyph:
			if tok.Rune == '\r' || tok.Rune == '\n' {
				continue
			}
			j := i
			ascii := true
			for j < len(toks) && toks[j].Kind == text.TokenGlyph && toks[j].Rune != '\r' && toks[j].Rune != '\n' {
				if toks[j].Rune >= utf8.RuneSelf {
					ascii = false
				}
				j++
			}
			if ascii {
				for k := i; k < j; k++ {
					add(Glyph{Text: string(toks[k].Rune), Rune: toks[k].Rune})
				}
			} else {
				var b strings.Builder
				for k := i; k < j; k++ {
					b.WriteRune(toks[k].Rune)
				}
				for _, c := range text.GraphemeClusters(b.String()) {
					r, _ := utf8.DecodeRuneInString(c)
					add(Glyph{Text: c, Rune: r})
				}
			}
			i = j - 1
		}
	}
	// The typewriter steps at the float32 rate a game passes to text.NewTypewriter.
	step := 1 / float64(float32(speed))
	t := step
	if len(out) > 0 {
		t += out[0].PauseBefore
	}
	for i := range out {
		out[i].Reveal = t
		gap := step
		if i+1 < len(out) {
			var wait float64
			if !out[i].Icon {
				if mult, ok := pauses[out[i].Rune]; ok && mult > 1 {
					wait += float64(mult-1) * step
				}
			}
			wait += out[i+1].PauseBefore
			gap += wait
		}
		out[i].Gap = gap
		t += gap
	}
	return out
}

// RevealEnd is when the last glyph appears, or 0 for none.
func RevealEnd(glyphs []Glyph) float64 {
	if len(glyphs) == 0 {
		return 0
	}
	return glyphs[len(glyphs)-1].Reveal
}
