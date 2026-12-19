package cliuv

import (
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// forceFieldUsage describes the -field flag shared by rigidbody, softbody and boids.
var ForceFieldUsage = "Blender force field `spec` type[:key=value,...], repeatable: type " + strings.Join(scenesculpt.ForceFieldTypes, ", ") +
	"; keys shape (point, plane), origin=x,y,z, direction=x,y,z (the axis, default +y), strength (N on 1 kg; positive force repels), noise, seed, size (turbulence), linear and quadratic (drag), damping (harmonic), falloff (none, sphere, tube), power, minDistance, maxDistance"

// forceFieldFlags collects repeatable -field flags in order.
type ForceFieldFlags []string

func (f *ForceFieldFlags) String() string { return strings.Join(*f, " ") }

func (f *ForceFieldFlags) Set(v string) error {
	*f = append(*f, v)
	return nil
}

// parse returns the fields, or nil when no -field was given.
func (f ForceFieldFlags) Parse() ([]scenesculpt.ForceField, error) {
	var out []scenesculpt.ForceField
	for _, s := range f {
		ff, err := scenesculpt.ParseForceField(s)
		if err != nil {
			return nil, clicore.Usagef("-field: %v", err)
		}
		out = append(out, ff)
	}
	return out, nil
}
