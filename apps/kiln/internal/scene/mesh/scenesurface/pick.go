package scenesurface

import (
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// picker tells which surface each material gets under a Dress call's Options.
type picker struct {
	o Options
	// names are the model's materials and unused the pairs of o.As that none of them takes.
	names  []string
	unused []As
}

// newPicker checks o's names against the materials of b, so that a misspelt one is an error that lists them and no silent miss.
func newPicker(b *scenemodel.Built, o Options, name func(*scenemodel.Part) string) (*picker, error) {
	var names []string
	bare := map[string]bool{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			n := name(&d.Parts[i])
			if !slices.Contains(names, n) {
				names = append(names, n)
			}
			m := &d.Parts[i].Material
			bare[n] = bare[n] || !textured(m) || o.Wear > 0 && carried(*m)
		}
	}
	check := func(flag string, patterns []string, change bool) error {
		for _, p := range patterns {
			if _, err := path.Match(p, ""); err != nil {
				return diag.Usagef("%s: bad glob %q", flag, p)
			}
			found, free := false, false
			for _, n := range names {
				if matches(p, n) {
					found, free = true, free || bare[n]
				}
			}
			if !found {
				return diag.Usagef("%s: no material %q; the model has %s", flag, p, strings.Join(names, ", "))
			}
			if change && !free {
				return diag.Usagef("%s: %q has textures already, which -auto keeps", flag, p)
			}
		}
		return nil
	}
	var as []string
	var unused []As
	for _, a := range o.As {
		// One list of pairs serves every model of a set, so a name this one lacks is no mistake by itself.
		if _, err := path.Match(a.Material, ""); err == nil && !slices.ContainsFunc(names, func(n string) bool { return matches(a.Material, n) }) {
			unused = append(unused, a)
		} else {
			as = append(as, a.Material)
		}
		if !slices.Contains(Surfaces, a.Surface) {
			return nil, diag.Usagef("-as %s=%s: no such surface; they are %s", a.Material, a.Surface, joinSurfaces())
		}
	}
	for _, err := range []error{check("-only", o.Only, true), check("-skip", o.Skip, false), check("-as", as, true)} {
		if err != nil {
			return nil, err
		}
	}
	return &picker{o: o, names: names, unused: unused}, nil
}

func joinSurfaces() string {
	s := make([]string, len(Surfaces))
	for i, v := range Surfaces {
		s[i] = string(v)
	}
	return strings.Join(s, ", ")
}

// Matches reports whether a name or glob of Options names the material called name.
func Matches(pattern, name string) bool { return matches(pattern, name) }

func matches(pattern, name string) bool {
	ok, _ := path.Match(strings.ToLower(pattern), strings.ToLower(name))
	return ok || strings.EqualFold(pattern, name)
}

func (p *picker) surface(m *scenemodel.Material) Surface {
	named := func(patterns []string) bool {
		return slices.ContainsFunc(patterns, func(q string) bool { return matches(q, m.Name) })
	}
	if len(p.o.Only) > 0 && !named(p.o.Only) || named(p.o.Skip) {
		return Kept
	}
	if textured(m) {
		if p.o.Wear <= 0 || !carried(*m) {
			return Plain
		}
		m = averaged(m)
	}
	s := Classify(m)
	// The last -as that names a material counts, as with any flag given twice.
	for _, a := range p.o.As {
		if matches(a.Material, m.Name) {
			s = a.Surface
		}
	}
	if s == Metal {
		s = Finish(m)
	}
	return s
}
