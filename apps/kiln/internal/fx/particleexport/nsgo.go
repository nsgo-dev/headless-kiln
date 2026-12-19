package particleexport

import (
	"fmt"

	"github.com/nsgo-dev/nsgo-game/pkg/particles"
)

// NSGo writes e.Config as NSGo Game's versioned particles3d YAML (particles.MarshalConfig3DYAML), which a scene object's particles3d field loads, and the notes on what that format has no field for.
func NSGo(e *Effect) ([]byte, []string, error) {
	data, err := particles.MarshalConfig3DYAML(e.Config)
	if err != nil {
		return nil, nil, fmt.Errorf("particleexport: %s: %w", e.Name, err)
	}
	notes := append([]string(nil), e.Notes...)
	note := func(format string, a ...any) { notes = append(notes, e.Name+": "+fmt.Sprintf(format, a...)) }
	// A particles3d file holds neither a ring's inner radius nor a burst yet (https://github.com/nsgo-dev/nsgo-game/issues/4115).
	if sh := e.Shape; sh.Kind == "ring" && sh.InnerRadius < sh.Radius {
		note("NSGo Game's ring emits on its outer circle only, not across the band from %s m", fnum(sh.InnerRadius))
	}
	if e.Burst > 0 {
		note("NSGo Game's particles3d file has no burst; call Emitter3D.Burst(%d) when the effect starts", e.Burst)
	}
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
