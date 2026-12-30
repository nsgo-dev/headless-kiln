package sceneclothedit2

import (
	"math"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// bruteSilhouette samples the whole field along every pixel's ray at a fine fixed step, and reports for each pixel whether it hit and how close to 0 the field's minimum along the ray came, so a test can skip the rays that only graze the surface.
func bruteSilhouette(f *SculptField, cam *scene3d.Camera, w, h int, step float64) (mask []bool, graze []float64) {
	box := f.Bounds()
	lo, hi := scenecore3.V64(box.Min), scenecore3.V64(box.Max)
	mask, graze = make([]bool, w*h), make([]float64, w*h)
	for y := range h {
		for x := range w {
			o, d := scenecore5.OrthoPixelRay(cam, w, h, float64(x)+0.5, float64(y)+0.5)
			best := math.Inf(1)
			if a, b, ok := scenesculpt.RayBox(o, d, lo, hi); ok {
				for t := a; t <= b; t += step {
					v := f.SDF(o[0]+d[0]*t, o[1]+d[1]*t, o[2]+d[2]*t)
					best = min(best, v)
				}
			}
			mask[y*w+x] = best <= 0
			graze[y*w+x] = math.Abs(best)
		}
	}
	return mask, graze
}

func TestSculptSilhouetteMatchesBruteForce(t *testing.T) {
	cases := []struct{ name, src string }{
		{"sphere", "primitives:\n  - {shape: sphere, pos: [0.05, -0.1, 0], radius: 0.4}\n"},
		{"rotated ellipsoid", "primitives:\n  - {shape: ellipsoid, pos: [0, 0, 0], radii: [0.5, 0.2, 0.3], rot: [0.4, 0.7, 0.3]}\n"},
		{"tapered capsule", "primitives:\n  - {shape: capsule, a: [-0.4, -0.3, 0.1], b: [0.3, 0.35, -0.2], radius: 0.18, radiusB: 0.06}\n"},
		{"tube", "primitives:\n  - shape: tube\n    points:\n      - {pos: [-0.5, -0.2, 0], radius: 0.1}\n      - {pos: [0, 0.3, 0.2], radius: 0.14, width: 0.06}\n      - {pos: [0.45, -0.1, -0.1], radius: 0.05}\n"},
		{"subtract", "primitives:\n  - {shape: box, pos: [0, 0, 0], size: [0.8, 0.6, 0.5], round: 0.04}\n  - {shape: sphere, op: subtract, pos: [0.3, 0.2, 0], radius: 0.3, k: 0.05}\n"},
		{"intersect", "primitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.5}\n  - {shape: box, op: intersect, pos: [0.1, 0, 0], size: [0.6, 0.7, 2], k: 0.03}\n"},
		{"mirror", "mirror: x\nsmoothness: 0.05\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 0.2}\n  - {shape: ellipsoid, pos: [0.3, 0.1, 0], radii: [0.15, 0.25, 0.1], rot: [0, 0, 0.5]}\n"},
		{"blend group", "smoothness: 0.02\ngroups:\n  - {name: g, k: 0.1}\nprimitives:\n  - {shape: sphere, pos: [-0.2, 0, 0], radius: 0.3}\n  - {shape: sphere, pos: [0.25, 0.1, 0], radius: 0.2, group: g}\n  - {shape: sphere, op: subtract, pos: [0.35, 0.2, 0.1], radius: 0.12, group: g, k: 0.02}\n"},
	}
	const w, h = 32, 32
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := compileTestSculpt(t, "version: 1\nresolution: 48\n"+c.src)
			for _, view := range []string{scenecore4.ViewFront, scenecore4.ViewRight, scenecore4.ViewTop} {
				cam, err := scenecore6.ReferenceCamera(view, w, h, 0.04, [2]float64{16, 16}, math3d.Vec3{}, f.Bounds())
				if err != nil {
					t.Fatal(err)
				}
				mask, _ := f.Silhouette(cam, w, h)
				want, graze := bruteSilhouette(f, cam, w, h, f.Voxel()/16)
				covered := 0
				for i := range mask {
					if mask[i] {
						covered++
					}
					// A ray whose field only dips to within a millimetre of 0 crosses the surface over less than the half-voxel sampling step can resolve.
					if mask[i] != want[i] && graze[i] > 1e-3 {
						t.Errorf("%s: pixel %d,%d is %v, brute force %v (field minimum %g along the ray)", view, i%w, i/w, mask[i], want[i], graze[i])
					}
				}
				if covered == 0 {
					t.Errorf("%s: the silhouette is empty", view)
				}
			}
		})
	}
}

func TestSculptSilhouetteSphereArea(t *testing.T) {
	f := compileTestSculpt(t, "version: 1\nresolution: 64\nprimitives:\n  - {shape: sphere, radius: 0.3}\n")
	const w, h, mpp = 128, 128, 0.006
	cam, err := scenecore6.ReferenceCamera(scenecore4.ViewTop, w, h, mpp, [2]float64{64, 64}, math3d.Vec3{}, f.Bounds())
	if err != nil {
		t.Fatal(err)
	}
	mask, _ := f.Silhouette(cam, w, h)
	n := 0
	for _, b := range mask {
		if b {
			n++
		}
	}
	want := math.Pi * 0.3 * 0.3 / (mpp * mpp)
	if math.Abs(float64(n)-want) > 0.02*want {
		t.Errorf("the sphere covers %d pixels, want %.0f within 2%%", n, want)
	}
}

func TestSculptSilhouetteSchedulingIndependent(t *testing.T) {
	data, err := os.ReadFile("../../project/sceneprojectbake/testdata/creature.sculpt.yaml")
	if err != nil {
		t.Fatal(err)
	}
	doc, ds := sceneparams.ParseSculpt("creature.sculpt.yaml", data)
	if len(ds) > 0 {
		t.Fatal(ds)
	}
	f, err := CompileSculpt(doc, 96)
	if err != nil {
		t.Fatal(err)
	}
	cam := creatureCamera(t, f, scenecore4.ViewFront, 96)
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	one, oneDepth := f.Silhouette(cam, 96, 96)
	runtime.GOMAXPROCS(4)
	four, fourDepth := f.Silhouette(cam, 96, 96)
	for i := range one {
		if one[i] != four[i] || (oneDepth[i] != fourDepth[i] && !(math.IsNaN(oneDepth[i]) && math.IsNaN(fourDepth[i]))) {
			t.Fatalf("pixel %d differs between GOMAXPROCS 1 and 4", i)
		}
	}
}

// creatureCamera frames the whole sampled box of f in a size x size view.
func creatureCamera(tb testing.TB, f *SculptField, view string, size int) *scene3d.Camera {
	tb.Helper()
	b := f.Bounds()
	span := float64(max(b.Max.X-b.Min.X, b.Max.Y-b.Min.Y, b.Max.Z-b.Min.Z))
	half := float64(size) / 2
	cam, err := scenecore6.ReferenceCamera(view, size, size, span/float64(size), [2]float64{half, half}, b.Center(), b)
	if err != nil {
		tb.Fatal(err)
	}
	return cam
}

// BenchmarkSculptSilhouette measures one 128x128 view of a sculpt of 57 primitives, 35 of them tubes, at its own resolution of 300: the work of one view of one kiln fit evaluation, whose budget is about 30 ms on 8 cores.
func BenchmarkSculptSilhouette(b *testing.B) {
	data, err := os.ReadFile("../../project/sceneprojectbake/testdata/creature.sculpt.yaml")
	if err != nil {
		b.Fatal(err)
	}
	doc, ds := sceneparams.ParseSculpt("creature.sculpt.yaml", data)
	if len(ds) > 0 {
		b.Fatal(ds)
	}
	f, err := CompileSculpt(doc, 0)
	if err != nil {
		b.Fatal(err)
	}
	cam := creatureCamera(b, f, scenecore4.ViewFront, 128)
	for b.Loop() {
		f.Silhouette(cam, 128, 128)
	}
}

// TestSculptSilhouetteSteepDetail checks the silhouette of a field whose detail changes faster than 1 per metre, steep cracks along a tube: crests narrower than the half voxel the tracer samples poke out of the surface at its outline, and sampling every half voxel alone (a Lipschitz bound of 1) misses several of them, while the tracer, halving each stretch the field's Lipschitz bound cannot clear, misses none deeper than a thousandth of a voxel.
func TestSculptSilhouetteSteepDetail(t *testing.T) {
	for _, c := range []struct{ name, src string }{
		{"cracks along a tube", "resolution: 24\nprimitives:\n  - shape: tube\n    from: [-0.4, -0.2, 0]\n    to: [0.4, 0.2, 0]\n    bend: [0, 0.15, 0.1]\n    radius: 0.15\n    detail:\n      - {type: cracks, amplitude: 0.012, scale: 0.03, flow: {tube: true}, stretch: 2}\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := compileTestSculpt(t, "version: 1\n"+c.src)
			if l := f.Lipschitz(); l < 2 {
				t.Fatalf("Lipschitz bound %v, want the steep detail's", l)
			}
			const w, h = 64, 64
			cam, err := scenecore6.ReferenceCamera(scenecore4.ViewFront, w, h, 0.016, [2]float64{32, 32}, math3d.Vec3{}, f.Bounds())
			if err != nil {
				t.Fatal(err)
			}
			want, graze := bruteSilhouette(f, cam, w, h, f.Voxel()/200)
			got, _ := f.Silhouette(cam, w, h)
			old, _ := f.silhouette(cam, w, h, 1)
			// A ray whose deepest sample lies within a thousandth of a voxel of the surface only grazes it, which neither tracer promises to see.
			tol := f.Voxel() / 1000
			missed, oldMissed := 0, 0
			for i := range want {
				if got[i] && !want[i] && graze[i] > tol {
					t.Fatalf("pixel %d is in the silhouette, but the field is positive along its whole ray", i)
				}
				if want[i] && graze[i] > tol {
					if !got[i] {
						missed++
					}
					if !old[i] {
						oldMissed++
					}
				}
			}
			if oldMissed < 5 || missed > 0 {
				t.Fatalf("sampling every half voxel misses %d crests, the tracer %d; want several and none", oldMissed, missed)
			}
		})
	}
}

// TestSculptSilhouetteSeesShells checks that a sculpt's silhouette and bounds hold its separate shells, on both sides of the mirror plane, and that a ray's depth is that of the nearest surface.
func TestSculptSilhouetteSeesShells(t *testing.T) {
	const text = `version: 1
resolution: 48
mirror: x
groups:
  - {name: hair, surface: separate, resolution: 40}
  - {name: studs, surface: separate, shells: member, resolution: 32}
primitives:
%s  - {shape: sphere, pos: [0, 0.5, 0.05], radius: 0.12, group: hair}
  - {shape: sphere, pos: [0.4, 0, 0], radius: 0.05, group: studs}
  - {shape: sphere, pos: [0.4, 0.2, 0], radius: 0.05, group: studs}
`
	const w, h, mpp = 100, 100, 0.012
	at := func(x, y float64) int { return int(50-y/mpp)*w + int(50+x/mpp) }
	for _, main := range []string{"  - {shape: sphere, radius: 0.2}\n", ""} {
		doc, ds := sceneparams.ParseSculpt("s.sculpt.yaml", []byte(strings.Replace(text, "%s", main, 1)))
		if doc == nil {
			t.Fatal(ds)
		}
		f, err := CompileSculpt(doc, 0)
		if err != nil {
			t.Fatal(err)
		}
		if b := f.Bounds(); b.Max.Y < 0.62 || b.Min.X > -0.45 || b.Max.X < 0.45 {
			t.Errorf("bounds %+v leave a shell out", b)
		}
		cam, err := scenecore6.ReferenceCamera(scenecore4.ViewFront, w, h, mpp, [2]float64{50, 50}, math3d.Vec3{}, f.Bounds())
		if err != nil {
			t.Fatal(err)
		}
		persp := *cam
		persp.Pos = math3d.Vec3{Z: 3}
		persp.Projection = scene3d.Projection{Kind: scene3d.ProjectionPerspective, FOVY: 0.4, Aspect: 1, Near: 0.1, Far: 10}
		for _, c := range []*scene3d.Camera{cam, &persp} {
			mask, depth := f.Silhouette(c, w, h)
			scale := 1.0
			if c == &persp {
				scale = mpp * h / 2 / (3 * math.Tan(0.2))
			}
			for _, p := range [][2]float64{{0, 0.5}, {0.4, 0}, {-0.4, 0}, {0.4, 0.2}, {-0.4, 0.2}} {
				if i := at(p[0]*scale, p[1]*scale); !mask[i] || math.IsNaN(depth[i]) {
					t.Errorf("main %q, perspective %v: the shell at %v is missing", main, c == &persp, p)
				}
			}
			if i := at(0, 0); mask[i] != (main != "") {
				t.Errorf("main %q, perspective %v: the body's pixel is %v", main, c == &persp, mask[i])
			}
		}
		if main != "" {
			// The hair's front is at z 0.17 and the body's at 0.2.
			if d := f.SurfaceDepth(cam, w, h, 50, 8) - f.SurfaceDepth(cam, w, h, 50, 50); math.Abs(d-0.03) > 0.01 {
				t.Errorf("the hair is %.3f m behind the body's front, want 0.03", d)
			}
			if d := f.SurfaceDepth(cam, w, h, 2, 2); !math.IsNaN(d) {
				t.Errorf("a ray past everything has depth %v", d)
			}
		}
	}
}
