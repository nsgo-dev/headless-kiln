package levelscene

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func vec(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}

// TestNewHoldsTheLevelInView parses the scene with NSGo Game's reader and projects the level's corners through its camera, for a wide flat level, a tower and one off the origin.
func TestNewHoldsTheLevelInView(t *testing.T) {
	for _, b := range [][2][3]float64{
		{{-16, 0, -16}, {16, 3, 16}},
		{{-1, 0, -1}, {1, 40, 1}},
		{{200, -5, -900}, {1200, 60, -300}},
		{{0, 0, 0}, {0.2, 0.1, 0.2}},
	} {
		doc := New("level", "level.glb", math3d.AABB{Min: vec(b[0]), Max: vec(b[1])})
		data, err := sceneformat.Encode(doc)
		if err != nil {
			t.Fatal(err)
		}
		parsed, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: "level.scene.yaml"})
		if err != nil {
			t.Fatal(err)
		}
		var cam *sceneformat.ObjectDoc
		lit := false
		for i := range parsed.Layers[0].Objects {
			o := &parsed.Layers[0].Objects[i]
			if o.Camera != nil && o.Camera.Current {
				cam = o
			}
			lit = lit || o.Light != nil
		}
		if cam == nil || !lit {
			t.Fatalf("%v: camera %v, lit %v", b, cam, lit)
		}
		// The camera looks along -Z, turned by RotX and then RotY.
		sx, cx := math.Sincos(float64(cam.RotX))
		sy, cy := math.Sincos(float64(cam.RotY))
		tan := math.Tan(float64(*cam.Camera.FOV) / 2 * math.Pi / 180)
		most := 0.0
		for i := range 8 {
			p := [3]float64{b[i&1][0] - float64(cam.X), b[i>>1&1][1] - float64(cam.Y), b[i>>2&1][2] - float64(cam.PosZ)}
			x, z := cy*p[0]-sy*p[2], sy*p[0]+cy*p[2]
			y, z := cx*p[1]+sx*z, -sx*p[1]+cx*z
			depth := -z
			if depth < float64(*cam.Camera.Near) || depth > float64(*cam.Camera.Far) {
				t.Errorf("%v: corner %d at depth %.3f is outside %.3f to %.3f", b, i, depth, *cam.Camera.Near, *cam.Camera.Far)
			}
			most = max(most, math.Abs(y)/(depth*tan), math.Abs(x)/(depth*tan*16/9))
		}
		if most > 1 || most < 0.8 && b[1][0]-b[0][0] > 1 {
			t.Errorf("%v: the level fills %.2f of the view, want 0.8 to 1", b, most)
		}
	}
}
