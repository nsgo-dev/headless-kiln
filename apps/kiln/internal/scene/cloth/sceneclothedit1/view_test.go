package sceneclothedit1

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestSubjectBoundsLeavesOutTheStage(t *testing.T) {
	load := func(objects string) *Scene {
		t.Helper()
		path := filepath.Join(t.TempDir(), "s.scene.yaml")
		if err := os.WriteFile(path, []byte("version: 4\nname: Stage\nlayers:\n  - name: main\n    objects:\n"+objects), 0o644); err != nil {
			t.Fatal(err)
		}
		s, ds, err := Load(path, scenecore2.LoadOptions{})
		if err != nil || diag.HasErrors(ds) {
			t.Fatalf("load: %v %v", err, ds)
		}
		return s
	}
	const floor = "      - id: floor\n        scaleX: 12\n        scaleZ: 12\n        mesh: plane\n"
	const backdrop = "      - id: backdrop\n        \"y\": 3\n        posZ: -4\n        rotX: 1.5707963\n        scaleX: 12\n        scaleZ: 6\n        mesh: plane\n"
	const hero = "      - id: hero\n        \"y\": 0.9\n        scaleX: 0.5\n        scaleY: 1.8\n        scaleZ: 0.3\n        mesh: box\n"

	staged := load(floor + backdrop + hero)
	got, ok, err := scenescatter.SubjectBounds(staged.Built, "")
	if err != nil || !ok {
		t.Fatalf("SubjectBounds: ok=%v err=%v", ok, err)
	}
	want, _, _ := scenecore8.TargetBounds(staged.Built, "hero")
	if !aabbNear(got, want, 1e-4) {
		t.Errorf("SubjectBounds of a staged scene = %+v, want the hero's %+v", got, want)
	}
	if all, _, _ := scenecore8.TargetBounds(staged.Built, ""); aabbNear(all, want, 1e-4) {
		t.Fatalf("TargetBounds already ignores the stage, so the test proves nothing")
	}
	// -target names exactly what to frame, stage included.
	if got, _, _ := scenescatter.SubjectBounds(staged.Built, "floor"); got.Size().X < 11 {
		t.Errorf("SubjectBounds(floor) = %+v, want the floor itself", got)
	}

	bare := load(floor)
	got, ok, _ = scenescatter.SubjectBounds(bare.Built, "")
	if want, _, _ := scenecore8.TargetBounds(bare.Built, ""); !ok || !aabbNear(got, want, 1e-4) {
		t.Errorf("a scene holding only a floor frames %+v, want the floor %+v", got, want)
	}
}

func aabbNear(a, b math3d.AABB, eps float32) bool {
	d := func(x, y float32) bool { return math.Abs(float64(x-y)) <= float64(eps) }
	return d(a.Min.X, b.Min.X) && d(a.Min.Y, b.Min.Y) && d(a.Min.Z, b.Min.Z) && d(a.Max.X, b.Max.X) && d(a.Max.Y, b.Max.Y) && d(a.Max.Z, b.Max.Z)
}
