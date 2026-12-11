package scene

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

func TestTurntableDistance(t *testing.T) {
	// A figure 1.7 m tall on a 0.6 m base.
	bounds := math3d.AABB{Min: math3d.Vec3{X: -0.3, Z: -0.3}, Max: math3d.Vec3{X: 0.3, Y: 1.7, Z: 0.3}}
	const frames, aspect, fov = 8, float32(16.0 / 9.0), float32(40)
	elev := math3d.DegToRad(20)

	sphere := TurntableDistance(bounds, elev, fov, aspect, TurntableMargin, false, frames)
	for i := range frames {
		angle := float32(2*math.Pi*float64(i)) / frames
		if got, want := *TurntableCameraAt(bounds, angle, elev, fov, aspect, sphere), *TurntableCamera(bounds, angle, elev, fov, aspect); got != want {
			t.Fatalf("frame %d: the sphere distance gives %+v, TurntableCamera %+v", i, got, want)
		}
	}

	box := TurntableDistance(bounds, elev, fov, aspect, 1, true, frames)
	if box >= sphere/TurntableMargin {
		t.Errorf("box fit %v m is no closer than the sphere fit %v m", box, sphere/TurntableMargin)
	}
	// With margin 1 every corner stays in the frame from every angle, and one touches its edge.
	tanV := math.Tan(float64(math3d.DegToRad(fov)) / 2)
	tanH := tanV * float64(aspect)
	widest := 0.0
	for i := range frames {
		cam := TurntableCameraAt(bounds, float32(2*math.Pi*float64(i))/frames, elev, fov, aspect, box)
		for _, c := range boxCorners(bounds) {
			rel := c.Sub(cam.Pos)
			depth := float64(rel.Dot(cam.Forward()))
			x := math.Abs(float64(rel.Dot(cam.Right()))) / (depth * tanH)
			y := math.Abs(float64(rel.Dot(cam.Up()))) / (depth * tanV)
			widest = max(widest, x, y)
		}
	}
	if widest > 1+1e-4 || widest < 1-1e-3 {
		t.Errorf("box fit with margin 1: the farthest corner is at %v of the half frame, want 1", widest)
	}

	if a, b := TurntableDistance(bounds, elev, 20, aspect, 1, true, frames), TurntableDistance(bounds, elev, 60, aspect, 1, true, frames); a <= b {
		t.Errorf("a narrower field of view should stand farther back: 20 degrees %v m, 60 degrees %v m", a, b)
	}
}

func TestSubjectBoundsLeavesOutTheStage(t *testing.T) {
	load := func(objects string) *Scene {
		t.Helper()
		path := filepath.Join(t.TempDir(), "s.scene.yaml")
		if err := os.WriteFile(path, []byte("version: 4\nname: Stage\nlayers:\n  - name: main\n    objects:\n"+objects), 0o644); err != nil {
			t.Fatal(err)
		}
		s, ds, err := Load(path, LoadOptions{})
		if err != nil || diag.HasErrors(ds) {
			t.Fatalf("load: %v %v", err, ds)
		}
		return s
	}
	const floor = "      - id: floor\n        scaleX: 12\n        scaleZ: 12\n        mesh: plane\n"
	const backdrop = "      - id: backdrop\n        \"y\": 3\n        posZ: -4\n        rotX: 1.5707963\n        scaleX: 12\n        scaleZ: 6\n        mesh: plane\n"
	const hero = "      - id: hero\n        \"y\": 0.9\n        scaleX: 0.5\n        scaleY: 1.8\n        scaleZ: 0.3\n        mesh: box\n"

	staged := load(floor + backdrop + hero)
	got, ok, err := SubjectBounds(staged.Built, "")
	if err != nil || !ok {
		t.Fatalf("SubjectBounds: ok=%v err=%v", ok, err)
	}
	want, _, _ := TargetBounds(staged.Built, "hero")
	if !aabbNear(got, want, 1e-4) {
		t.Errorf("SubjectBounds of a staged scene = %+v, want the hero's %+v", got, want)
	}
	if all, _, _ := TargetBounds(staged.Built, ""); aabbNear(all, want, 1e-4) {
		t.Fatalf("TargetBounds already ignores the stage, so the test proves nothing")
	}
	// -target names exactly what to frame, stage included.
	if got, _, _ := SubjectBounds(staged.Built, "floor"); got.Size().X < 11 {
		t.Errorf("SubjectBounds(floor) = %+v, want the floor itself", got)
	}

	bare := load(floor)
	got, ok, _ = SubjectBounds(bare.Built, "")
	if want, _, _ := TargetBounds(bare.Built, ""); !ok || !aabbNear(got, want, 1e-4) {
		t.Errorf("a scene holding only a floor frames %+v, want the floor %+v", got, want)
	}
}

func aabbNear(a, b math3d.AABB, eps float32) bool {
	d := func(x, y float32) bool { return math.Abs(float64(x-y)) <= float64(eps) }
	return d(a.Min.X, b.Min.X) && d(a.Min.Y, b.Min.Y) && d(a.Min.Z, b.Min.Z) && d(a.Max.X, b.Max.X) && d(a.Max.Y, b.Max.Y) && d(a.Max.Z, b.Max.Z)
}
