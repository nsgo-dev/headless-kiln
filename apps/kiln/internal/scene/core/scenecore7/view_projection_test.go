package scenecore7

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// TestProjectionPresetsUnitCube holds the isometric and dimetric views to the patterns a unit cube makes under them: three axes of equal length 120 degrees apart, and ground axes that rise one pixel every two.
func TestProjectionPresetsUnitCube(t *testing.T) {
	cube := math3d.AABB{Max: math3d.Vec3{X: 1, Y: 1, Z: 1}}
	const size = 512
	screen := func(cam *scene3d.Camera, p math3d.Vec3) [2]float64 {
		s, _, ok := cam.WorldToScreen(p, size, size)
		if !ok {
			t.Fatalf("%v is not in front of the camera", p)
		}
		return [2]float64{float64(s.X), float64(s.Y)}
	}
	// axes returns the screen vectors of the cube's X, Y and Z edges from its origin corner.
	axes := func(view string) [3][2]float64 {
		cam, err := ViewCamera(cube, view, 1)
		if err != nil {
			t.Fatal(err)
		}
		if cam.Projection.Kind != scene3d.ProjectionOrthographic {
			t.Fatalf("view %s is not orthographic", view)
		}
		o := screen(cam, math3d.Vec3{})
		var out [3][2]float64
		for i, p := range []math3d.Vec3{{X: 1}, {Y: 1}, {Z: 1}} {
			s := screen(cam, p)
			out[i] = [2]float64{s[0] - o[0], s[1] - o[1]}
		}
		return out
	}
	length := func(v [2]float64) float64 { return math.Hypot(v[0], v[1]) }
	angle := func(a, b [2]float64) float64 {
		return math.Acos((a[0]*b[0]+a[1]*b[1])/(length(a)*length(b))) * 180 / math.Pi
	}

	iso := axes(scenecore4.ViewIsometric)
	for i := range 3 {
		if r := length(iso[i]) / length(iso[0]); math.Abs(r-1) > 1e-4 {
			t.Errorf("isometric axis %d is %.6f times as long as X, want 1", i, r)
		}
		if a := angle(iso[i], iso[(i+1)%3]); math.Abs(a-120) > 1e-2 {
			t.Errorf("isometric axes %d and %d are %.4f degrees apart, want 120", i, (i+1)%3, a)
		}
	}
	if math.Abs(iso[1][0]) > 1e-3 || iso[1][1] >= 0 {
		t.Errorf("isometric Y axis projects to %v, want straight up the screen", iso[1])
	}

	di := axes(scenecore4.ViewDimetric)
	for _, i := range []int{0, 2} {
		slope := math.Abs(di[i][1] / di[i][0])
		if math.Abs(slope-0.5) > 1e-4 {
			t.Errorf("dimetric ground axis %d has slope %.6f, want 0.5 (2:1)", i, slope)
		}
		if a := math.Atan(slope) * 180 / math.Pi; math.Abs(a-26.565) > 1e-3 {
			t.Errorf("dimetric ground axis %d is at %.4f degrees, want 26.565", i, a)
		}
	}
	if math.Abs(length(di[0])-length(di[2])) > 1e-3 {
		t.Errorf("dimetric X and Z axes are %.4f and %.4f pixels long, want equal", length(di[0]), length(di[2]))
	}
	if math.Abs(di[1][0]) > 1e-3 || di[1][1] >= 0 {
		t.Errorf("dimetric Y axis projects to %v, want straight up the screen", di[1])
	}
	// Both look from the same corner as the iso perspective preset: +X to the right of +Z on screen.
	for name, ax := range map[string][3][2]float64{"isometric": iso, "dimetric": di} {
		if ax[0][0] <= 0 || ax[2][0] >= 0 {
			t.Errorf("%s: X projects to %v and Z to %v, want X right and Z left", name, ax[0], ax[2])
		}
	}

	for _, name := range []string{scenecore4.ViewIsometric, scenecore4.ViewDimetric} {
		el, ok := scenecore4.ProjectionElevation(name)
		want := map[string]float64{scenecore4.ViewIsometric: 35.264, scenecore4.ViewDimetric: 30}[name]
		if !ok || math.Abs(el-want) > 1e-3 {
			t.Errorf("ProjectionElevation(%s) = %v, %v; want %v", name, el, ok, want)
		}
	}
	if _, ok := scenecore4.ProjectionElevation(scenecore4.ViewIso); ok {
		t.Error("ProjectionElevation(iso) is a projection preset; iso is the perspective three-quarter view")
	}
}
