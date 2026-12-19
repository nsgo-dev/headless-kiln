package sceneassembly

import (
	"strings"
	"testing"
)

// TestParseTextureDiagnostics checks a malformed stack is reported key by key on its line, with nothing synthesized.
func TestParseTextureDiagnostics(t *testing.T) {
	for _, tc := range []struct{ src, want string }{
		{"version: 2\nlayers: [{pattern: fbm}]\n", "texture version must be 1"},
		{"version: 1\nlayers: []\n", "at least one layer"},
		{"version: 1\nlayers:\n  - {pattern: marble}\n", "unknown pattern \"marble\""},
		{"version: 1\nlayers:\n  - {pattern: fbm, mask: later}\n  - {name: later, pattern: fbm}\n", "mask \"later\" names no earlier layer"},
		{"version: 1\nlayers:\n  - {pattern: voronoi, output: height}\n", "pattern voronoi has no output \"height\""},
		{"version: 1\nlayers:\n  - {pattern: fbm, colour: '#fff'}\n", "unknown key \"colour\""},
		{"version: 1\nlayers:\n  - {pattern: fbm, color: red}\n", "invalid hex color"},
		{"version: 1\nlayers:\n  - {pattern: voronoi, period: [2, 4]}\n", "one period for both axes"},
		{"version: 1\nlayers:\n  - {pattern: sum}\n", "sum needs of"},
		{"version: 1\nlayers:\n  - {name: a, pattern: fbm}\n  - {name: a, pattern: fbm}\n", "used twice"},
		{"version: 1\nlayers:\n  - {name: slope, pattern: fbm}\n", "derived field"},
		{"version: 1\nlayers:\n  - {name: a, pattern: fbm}\n  - {pattern: sum, of: [a], weights: [1, 2]}\n", "weights has 2 values"},
		{"version: 1\nlayers:\n  - {pattern: fbm, roughness: [0.2, 1.5]}\n", "roughness values must be in [0, 1]"},
		{"version: 1\nlayers:\n  - {pattern: fbm, blend: dodge}\n", "unknown blend"},
		{"version: 1\nlayers:\n  - {pattern: fbm, steps: 1}\n", "steps must be in 2..64"},
		{"version: 1\ntone: nope\nlayers:\n  - {pattern: fbm}\n", "tone \"nope\" names no layer"},
	} {
		st, ds := ParseTexture("bad.texture.yaml", []byte(tc.src))
		if st != nil || len(ds) == 0 {
			t.Errorf("%q: no diagnostic", tc.src)
			continue
		}
		var msgs []string
		found := false
		for _, d := range ds {
			msgs = append(msgs, d.Message)
			found = found || strings.Contains(d.Message, tc.want)
		}
		if !found {
			t.Errorf("%q: diagnostics %q do not mention %q", tc.src, msgs, tc.want)
		}
		if strings.Contains(tc.src, "  - ") && ds[0].Line == 0 && !strings.Contains(tc.want, "tone") {
			t.Errorf("%q: diagnostic %q has no line", tc.src, ds[0].Message)
		}
	}
}
