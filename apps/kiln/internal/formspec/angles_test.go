package formspec

import (
	"strings"
	"testing"
)

// TestAngleUnits checks that angles written in degrees are told from those in radians, on their own line, with the same value as the format takes it.
func TestAngleUnits(t *testing.T) {
	const src = `version: 1
parts:
  - rot: [0, 90, -45]
  - rot: [0, 1.5708, 6.2832]
  - {rot: "a, b", angle: 45}
  - {angle: 12.5, startAngle: 1.5}
  - {rotDeg: [90, 0, 0], angleDeg: 180}
  - {rot: [0, $turn, 90], texture: {layers: [{pattern: stripes, angle: 45}]}}
`
	for _, tc := range []struct {
		format string
		want   []string
	}{
		{"sculpt", []string{"write rot: [0, 1.5708, -0.7854], the same in radians", "write angleDeg: 45"}},
		{"cad", []string{"write rotDeg: [0, 90, -45]", "write angleDeg: 45"}},
	} {
		ds := AngleUnits("a.cad.yaml", []byte(src), tc.format)
		if len(ds) != 2 || ds[0].Fix != tc.want[0] || ds[1].Fix != tc.want[1] || ds[0].Line != 3 || ds[1].Line != 5 {
			t.Errorf("AngleUnits(%s) = %+v, want %q", tc.format, ds, tc.want)
		}
	}
	if ds := AngleUnits("a.assembly.yaml", []byte("parts: [{rot: [0, 90, 0], modifiers: [{type: bevel, angle: 30}]}]"), "assembly"); len(ds) != 1 || ds[0].Fix != "write rot: [0, 1.5708, 0], the same in radians" {
		t.Errorf("assembly: %+v", ds)
	}
	if ds := AngleUnits("a.yaml", []byte("rot: ["), "cad"); len(ds) != 0 {
		t.Errorf("a file that is not YAML has %s", strings.TrimSpace(ds[0].Message))
	}
}
