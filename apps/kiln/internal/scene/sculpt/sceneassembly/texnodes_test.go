package sceneassembly

import (
	"strings"
	"testing"
)

func TestTexNodesValidationErrors(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		{"version: 1\nlayers:\n  - {pattern: voronoi, metric: bogus}\n", "unknown metric"},
		{"version: 1\nlayers:\n  - {pattern: wave, wave: square}\n", "does not support"},
		{"version: 1\nlayers:\n  - {pattern: perlin, lacunarity: 0}\n", "lacunarity"},
		{"version: 1\nlayers:\n  - {pattern: musgrave, gain: -1}\n", "gain"},
		{"version: 1\nlayers:\n  - {pattern: checker, scale: 0}\n", "scale"},
		{"version: 1\nlayers:\n  - {pattern: fbm, mapInterp: cubic}\n", "unknown mapInterp"},
		{"version: 1\nlayers:\n  - {pattern: fbm, math: divide}\n", "unknown math"},
		{"version: 1\nlayers:\n  - {pattern: fbm, rampInterp: cubic}\n", "unknown rampInterp"},
		{"version: 1\nlayers:\n  - {pattern: fbm, blend: bogus}\n", "unknown blend"},
		{"version: 1\nlayers:\n  - {pattern: fbm, hsv: [0, -0.5, 1]}\n", "non-negative"},
		{"version: 1\nlayers:\n  - {pattern: fbm, color: [{pos: 1.5, color: '#ffffff'}]}\n", "pos must be in"},
		{"version: 1\nlayers:\n  - {pattern: fbm, color: [{bogus: 1, color: '#ffffff'}]}\n", "unknown colour stop key"},
	}
	for _, tc := range cases {
		st, ds := ParseTexture("bad.texture.yaml", []byte(tc.src))
		if st != nil || len(ds) == 0 {
			t.Errorf("%q: expected error containing %q, got none", tc.src, tc.want)
			continue
		}
		found := false
		for _, d := range ds {
			if strings.Contains(d.Message, tc.want) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("%q: diagnostics %v do not mention %q", tc.src, ds, tc.want)
		}
	}
}
