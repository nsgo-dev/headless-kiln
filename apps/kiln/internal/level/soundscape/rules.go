// Package soundscape places a level's ambient sound emitters for `kiln soundscape`: one looping bed per acoustic room that `kiln acoustics` finds, sized by the room, and point emitters where a rule's object names, material names or `kiln surfacetype` surfaces find a source, held apart by the rule's spacing, written into the scene as NSGo Game sound emitters.
package soundscape

import (
	"path"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/soundscape/soundscaperules"
)

// The rules file format lives in soundscaperules, which kiln spec describes without importing placement; these names keep it part of this package's API.
type (
	Rules   = soundscaperules.Rules
	Beds    = soundscaperules.Beds
	BedSize = soundscaperules.BedSize
	Rule    = soundscaperules.Rule
)

// RulesVersion is the version of the rules file format.
const RulesVersion = soundscaperules.RulesVersion

// DefaultRulesYAML returns the built-in rules as `kiln soundscape -print-rules` prints them.
func DefaultRulesYAML() []byte { return soundscaperules.DefaultRulesYAML() }

// DefaultRules returns the built-in rules.
func DefaultRules() *Rules { return soundscaperules.DefaultRules() }

// ParseRules parses and checks a rules file, rejecting unknown keys.
func ParseRules(data []byte) (*Rules, error) { return soundscaperules.ParseRules(data) }

// globMatch reports whether any glob matches one of names, ignoring case.
func globMatch(globs []string, names ...string) string {
	for _, g := range globs {
		lg := strings.ToLower(g)
		for _, n := range names {
			if n == "" {
				continue
			}
			if ok, _ := path.Match(lg, strings.ToLower(n)); ok {
				return g
			}
		}
	}
	return ""
}
