package climesh

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

const ProtectUsage = "semicolon-separated `regions` whose detail decimation keeps finer, each a preset or x,y,z,radius in metres in world coordinates after -repair, -subdivide, -mirror, -smooth, -taper, -twist and -bend have moved the geometry, optionally followed by :weight above 1 (default 3), the factor the region's quadric error is stretched by. Presets: head, a sphere around the top of an upright character; and, from the humanoid landmarks kiln rig fits (a character standing along +Y, facing +Z or -Z), face, hands (both, wrist to fingertips) and character (head, face and hands). E.g. character, head:4;0,0.9,0.1,0.15"

// parseProtectFlag parses the -protect value of kiln mesh.
func ParseProtectFlag(s string) ([]scenemesh.ProtectRegion, error) {
	var out []scenemesh.ProtectRegion
	for _, raw := range strings.Split(s, ";") {
		tok := strings.TrimSpace(raw)
		if tok == "" {
			continue
		}
		r := scenemesh.ProtectRegion{Weight: scenemesh.DefaultProtectWeight}
		spec, weight, hasWeight := strings.Cut(tok, ":")
		if hasWeight {
			w, err := strconv.ParseFloat(strings.TrimSpace(weight), 32)
			if err != nil || math.IsNaN(w) || math.IsInf(w, 0) || w <= 1 || w > 100 {
				return nil, clicore.Usagef("-protect weight must be a number above 1 and at most 100, got %q", weight)
			}
			r.Weight = float32(w)
		}
		spec = strings.TrimSpace(spec)
		if p := strings.ToLower(spec); slices.Contains(scenemesh.ProtectPresets, p) {
			r.Preset = p
			out = append(out, r)
			continue
		}
		parts := strings.Split(spec, ",")
		if len(parts) != 4 {
			return nil, clicore.Usagef("-protect region %q must be %s or x,y,z,radius", tok, strings.Join(scenemesh.ProtectPresets, ", "))
		}
		var v [4]float64
		for i, p := range parts {
			f, err := strconv.ParseFloat(strings.TrimSpace(p), 64)
			if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
				return nil, clicore.Usagef("-protect region %q must be a preset or x,y,z,radius with finite numbers", tok)
			}
			v[i] = f
		}
		if v[3] <= 0 {
			return nil, clicore.Usagef("-protect radius must be positive, got %v", v[3])
		}
		r.Center = math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
		r.Radius = float32(v[3])
		out = append(out, r)
	}
	return out, nil
}
