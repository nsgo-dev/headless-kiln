package cli

import (
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// forceFieldUsage describes the -field flag shared by rigidbody, softbody and boids.
var forceFieldUsage = "Blender force field `spec` type[:key=value,...], repeatable: type " + strings.Join(scene.ForceFieldTypes, ", ") +
	"; keys shape (point, plane), origin=x,y,z, direction=x,y,z (the axis, default +y), strength (N on 1 kg; positive force repels), noise, seed, size (turbulence), linear and quadratic (drag), damping (harmonic), falloff (none, sphere, tube), power, minDistance, maxDistance"

// forceFieldFlags collects repeatable -field flags in order.
type forceFieldFlags []string

func (f *forceFieldFlags) String() string { return strings.Join(*f, " ") }

func (f *forceFieldFlags) Set(v string) error {
	*f = append(*f, v)
	return nil
}

// parse returns the fields, or nil when no -field was given.
func (f forceFieldFlags) parse() ([]scene.ForceField, error) {
	var out []scene.ForceField
	for _, s := range f {
		ff, err := scene.ParseForceField(s)
		if err != nil {
			return nil, usagef("-field: %v", err)
		}
		out = append(out, ff)
	}
	return out, nil
}
