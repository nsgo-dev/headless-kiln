package scenecore7

import (
	"fmt"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// ParsePointerTarget parses "<kind>:<name>.<property>". The property is matched from the end, so names may contain dots, as Blender's "Material.001" does.
func ParsePointerTarget(s string) (scenecore2.PointerTarget, error) {
	s = strings.TrimSpace(s)
	kind, rest, ok := strings.Cut(s, ":")
	kind = strings.ToLower(strings.TrimSpace(kind))
	props, known := scenecore4.PointerProps[kind]
	if !ok || !known {
		return scenecore2.PointerTarget{}, fmt.Errorf("target %q: want material:<name>.<property>, light:<node>.<property> or camera:<node>.<property>", s)
	}
	best := ""
	for p := range props {
		if strings.HasSuffix(rest, "."+p) && len(p) > len(best) {
			best = p
		}
	}
	if best == "" {
		return scenecore2.PointerTarget{}, fmt.Errorf("target %q: unknown %s property (want one of %s)", s, kind, strings.Join(scenecore6.PointerProperties(kind), ", "))
	}
	name := strings.TrimSuffix(rest, "."+best)
	if name == "" {
		return scenecore2.PointerTarget{}, fmt.Errorf("target %q: missing %s name before .%s", s, kind, best)
	}
	return scenecore2.PointerTarget{Kind: kind, Name: name, Property: best, Width: props[best].Width}, nil
}
