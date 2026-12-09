package formspec

import "testing"

func TestUnknownKeyFix(t *testing.T) {
	scene := []string{"id", "x", "y", "posZ", "rotX", "rotY", "rotZ", "scaleX", "scaleY", "scaleZ"}
	sculpt := []string{"shape", "pos", "rot", "radius", "size"}
	for _, tc := range []struct {
		key    string
		known  []string
		format string
		want   string
	}{
		{"position", scene, "scene", "write x, y, posZ instead"},
		{"Rotation", scene, "scene", "write rotX, rotY, rotZ instead"},
		{"position", sculpt, "sculpt", "write pos instead"},
		{"radus", sculpt, "sculpt", `did you mean "radius"?`},
		{"RADIUS", sculpt, "sculpt", `did you mean "radius"?`},
		{"zzzzzzzz", sculpt, "sculpt", "kiln spec sculpt lists the keys"},
		{"zzzzzzzz", []string{"version", "views"}, "", "use one of: version, views"},
	} {
		if got := UnknownKeyFix(tc.key, tc.known, tc.format); got != tc.want {
			t.Errorf("UnknownKeyFix(%q, %s) = %q, want %q", tc.key, tc.format, got, tc.want)
		}
	}
}
