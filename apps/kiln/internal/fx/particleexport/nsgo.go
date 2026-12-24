package particleexport

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/particles"
)

// NSGo writes e.Config as NSGo Game's versioned particles3d YAML (particles.MarshalConfig3DYAML), which a scene object's particles3d field loads, with e.Burst as a burst at the start, and the notes on what that format has no field for.
func NSGo(e *Effect) ([]byte, []string, error) {
	cfg := e.Config
	if e.Burst > 0 {
		cfg.Bursts = append(slices.Clone(cfg.Bursts), particles.Burst{Count: e.Burst})
	}
	data, err := particles.MarshalConfig3DYAML(cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("particleexport: %s: %w", e.Name, err)
	}
	notes := append([]string(nil), e.Notes...)
	note := func(format string, a ...any) { notes = append(notes, e.Name+": "+fmt.Sprintf(format, a...)) }
	if !e.Looping {
		note("NSGo Game's emitters run until stopped; stop this one after %ss", fnum(e.duration()))
	}
	if e.Emissive > 1 {
		note("NSGo Game's particle colours have no emissive strength; the %s is not carried", fnum(e.Emissive))
	}
	if a := e.Aspect; a > 0 && a != 1 && e.Config.Billboard != particles.BillboardStretched {
		note("NSGo Game's billboards are square; the %s-tall quads are not carried", fnum(a))
	}
	if e.Texture != "" {
		note("the texture %s is not part of the particles3d file; give the scene object a material with it as the base colour texture", e.Texture)
	}
	return data, notes, nil
}
