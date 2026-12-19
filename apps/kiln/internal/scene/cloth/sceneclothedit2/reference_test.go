package sceneclothedit2

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func compileTestSculpt(t *testing.T, src string) *SculptField {
	t.Helper()
	doc, ds := sceneparams.ParseSculpt("t.sculpt.yaml", []byte(src))
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func TestSculptNearestPrimitives(t *testing.T) {
	f := compileTestSculpt(t, `version: 1
resolution: 32
mirror: x
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.5}
  - {shape: sphere, pos: [1, 0, 0], radius: 0.3}
  - shape: sphere
    pos: [0, 1, 0]
    radius: 0.1
    repeat: {count: 3, offset: [0, 0, 1]}
  - {shape: sphere, op: paint, pos: [0, 0.5, 0], radius: 0.2, color: '#ff0000'}
`)
	got := f.NearestPrimitives([3]float64{0.5, 0, 0}, 2)
	if len(got) != 2 || got[0].Path != "primitives[0]" || got[0].Distance != 0 || got[1].Path != "primitives[1]" {
		t.Fatalf("at the first sphere's surface: %+v", got)
	}
	// The mirrored reflection of primitives[1] is at x = -1.
	got = f.NearestPrimitives([3]float64{-1.3, 0, 0}, 1)
	if len(got) != 1 || got[0].Path != "primitives[1]" || !got[0].Mirrored || math.Abs(got[0].Distance) > 1e-12 {
		t.Fatalf("at the mirrored sphere: %+v", got)
	}
	// The repeat's last copy sits at (0, 1, 1); a paint never ranks, though the point is inside its shape.
	got = f.NearestPrimitives([3]float64{0, 1, 1.1}, 3)
	if got[0].Path != "primitives[2]#2" {
		t.Fatalf("at the last repeated copy: %+v", got)
	}
	for _, n := range f.NearestPrimitives([3]float64{0, 0.5, 0}, 10) {
		if n.Path == "primitives[3]" {
			t.Fatalf("a paint primitive ranks: %+v", n)
		}
	}
	data := []byte("version: 1\nprimitives:\n  - {shape: sphere, radius: 1}\n  - shape: sphere\n    radius: 1\n    repeat: {count: 2, offset: [1, 0, 0]}\n")
	if line, _ := scenesculpt.SculptFieldLine(data, "primitives[1]#1"); line != 6 {
		t.Errorf("a repeated copy is placed on line %d, want its repeat's 6", line)
	}
}

// TestSculptSilhouetteSphere checks the field silhouette of a sphere against the analytic disc, and the depth of its first hit.
func TestSculptSilhouetteSphere(t *testing.T) {
	f := compileTestSculpt(t, "version: 1\nresolution: 40\nprimitives:\n  - {shape: sphere, pos: [0.1, 0.2, 0], radius: 0.5}\n")
	const w, h, mpp = 96, 80, 0.0125
	cam, err := scenecore6.ReferenceCamera(scenecore4.ViewFront, w, h, mpp, [2]float64{48, 40}, math3d.Vec3{}, f.Bounds())
	if err != nil {
		t.Fatal(err)
	}
	mask, depth := f.Silhouette(cam, w, h)
	wrong := 0
	for y := range h {
		for x := range w {
			// Pixel centre in world x, y.
			wx := (float64(x)+0.5-48)*mpp - 0.1
			wy := (40-float64(y)-0.5)*mpp - 0.2
			r := math.Hypot(wx, wy)
			in := r < 0.5
			if math.Abs(r-0.5) < 1e-3 {
				continue
			}
			if mask[y*w+x] != in {
				wrong++
			}
			if in {
				o, d := scenecore5.OrthoPixelRay(cam, w, h, float64(x)+0.5, float64(y)+0.5)
				z := o[2] + d[2]*depth[y*w+x]
				if want := math.Sqrt(0.25 - r*r); math.Abs(z-want) > 1e-4 {
					t.Fatalf("pixel %d,%d hits at z %v, want %v", x, y, z, want)
				}
			} else if !math.IsNaN(depth[y*w+x]) {
				t.Fatalf("pixel %d,%d misses but has depth %v", x, y, depth[y*w+x])
			}
		}
	}
	if wrong != 0 {
		t.Errorf("%d pixels differ from the analytic disc", wrong)
	}
	// The same call twice gives the same mask and depths.
	mask2, depth2 := f.Silhouette(cam, w, h)
	for i := range mask {
		if mask[i] != mask2[i] || (depth[i] != depth2[i] && !(math.IsNaN(depth[i]) && math.IsNaN(depth2[i]))) {
			t.Fatalf("pixel %d differs between runs", i)
		}
	}
}
