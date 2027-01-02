package sceneparams

import (
	"fmt"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// faceSrc is a head 0.2 across whose mouth, a line 5 mm wide, is drawn gap in front of its skin, or behind it below 0, with more appended.
func faceSrc(gap float64, more string) string {
	z := func(x, y float64) float64 { return math.Sqrt(0.01-x*x-y*y) + gap }
	return fmt.Sprintf(`version: 1
name: face
resolution: 64
color: '#e0b090'
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.1}
  - shape: tube
    op: paint
    color: '#801020'
    points:
      - {pos: [-0.03, -0.03, %.5f], radius: 0.0025}
      - {pos: [0, -0.036, %.5f], radius: 0.0025}
      - {pos: [0.03, -0.03, %.5f], radius: 0.0025}
%s`, z(0.03, 0.03), z(0, 0.036), z(0.03, 0.03), more)
}

// mouthShown is the share of the mouth's length, looked for along rays from the middle of the head, that the paint colours fully.
func mouthShown(f *sceneclothedit2.SculptField) float64 {
	w := make([]float64, f.Primitives())
	const n = 60
	shown := 0
	for k := range n {
		x := -0.028 + 0.056*float64(k)/(n-1)
		best := 0.0
		for y := -0.045; y < -0.02; y += 0.0005 {
			l := 0.1 / math.Sqrt(x*x+y*y+0.0088)
			f.Blend(x*l, y*l, math.Sqrt(0.0088)*l, 0, w, nil, false)
			best = max(best, w[1])
		}
		if best > 0.99 {
			shown++
		}
	}
	return float64(shown) / n
}

// TestSculptPaintLaysLines checks that a mouth drawn 1 cm in front of the skin of a head 20 cm across or 8 mm behind it comes out whole and as thin as it was drawn, that one on the skin stays where it is, and that snap: false keeps any of them in place.
func TestSculptPaintLaysLines(t *testing.T) {
	for _, gap := range []float64{0.01, 0.004, 0, -0.004, -0.008} {
		f := compilePaintSrc(t, faceSrc(gap, ""))
		if got := mouthShown(f); got < 1 {
			t.Errorf("%+.3f m off the skin: %.0f%% of the mouth shows, want all", gap, 100*got)
		}
		w := make([]float64, f.Primitives())
		tall := 0
		for y := -0.06; y < 0; y += 0.0005 {
			f.Blend(0, y, math.Sqrt(0.01-y*y), 0, w, nil, false)
			if w[1] > 0.5 {
				tall++
			}
		}
		if h := float64(tall) * 0.0005; h < 0.003 || h > 0.007 {
			t.Errorf("%+.3f m off the skin: the mouth is %.4f m tall, want about 0.005", gap, h)
		}
		mesh := faceMesh(t, f)
		use, err := f.PaintCoverage(t.Context(), mesh.Positions, math3d.Mat4Identity())
		if err != nil {
			t.Fatal(err)
		}
		if gap == 0 && f.Prims[1].Tube.Length() == 0 {
			t.Error("a mouth on the skin lost its tube")
		}
		if off := math.Abs(gap); off > 0.003 && (use[0].Moved < off-0.003 || use[0].Moved > off) {
			t.Errorf("%+.3f m off the skin: moved %.4f m", gap, use[0].Moved)
		}
	}
	for _, gap := range []float64{0.01, -0.01} {
		if got := mouthShown(compilePaintSrc(t, faceSrc(gap, "    snap: false\n"))); got > 0 {
			t.Errorf("%+.3f m off the skin with snap: false: %.0f%% of the mouth shows, want none", gap, 100*got)
		}
	}
}

// TestSculptPaintRunsThrough checks that a line drawn from inside a head out through its skin colours only where it crosses, on the head alone and with something long beside it, which lets a line be laid from farther off.
func TestSculptPaintRunsThrough(t *testing.T) {
	src := func(more string) string {
		return `version: 1
name: face
resolution: 64
color: '#e0b090'
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.1}
  - {shape: capsule, op: paint, color: '#101010', a: [0.03, 0.02, 0.085], b: [0.03, 0.02, 0.11], radius: 0.005}
` + more
	}
	for name, more := range map[string]string{"alone": "", "beside a tail": "  - {shape: capsule, a: [0, 0, -0.1], b: [0, 0, -1.2], radius: 0.02}\n"} {
		f := compilePaintSrc(t, src(more))
		use, err := f.PaintCoverage(t.Context(), faceMesh(t, f).Positions, math3d.Mat4Identity())
		if err != nil {
			t.Fatal(err)
		}
		if use[0].Moved != 0 || use[0].Reach != 0 {
			t.Errorf("%s: the line moved by %.4f m with a reach of %.4f m, want it where it was drawn", name, use[0].Moved, use[0].Reach)
		}
	}
}

func TestSculptPaintFillsGap(t *testing.T) {
	// The rim of an eye is drawn a little wider than the opening it lies in.
	f := compilePaintSrc(t, `version: 1
name: face
resolution: 96
color: '#e0b090'
primitives:
  - {shape: sphere, pos: [0, 0.02, 0], radius: 0.04}
  - {shape: capsule, a: [0, 0.02, -0.03], b: [0, 0.02, -0.45], radius: 0.01}
  - {shape: tube, op: paint, color: '#101010', section: lens, edge: 0.3, up: [-0.337, 0.936, 0.104], points: [{pos: [0.0157, 0.0226, 0.0204], radius: 0.0061, width: 0.0037}, {pos: [0.0225, 0.0223, 0.0445], radius: 0.0061, width: 0.0037}]}
  - {shape: tube, op: subtract, k: 0.0008, section: lens, edge: 0.3, up: [-0.337, 0.936, 0.104], points: [{pos: [0.0158, 0.0224, 0.0204], radius: 0.0054, width: 0.003}, {pos: [0.0226, 0.0221, 0.0445], radius: 0.0054, width: 0.003}]}
`)
	use, err := f.PaintCoverage(t.Context(), faceMesh(t, f).Positions, math3d.Mat4Identity())
	if err != nil {
		t.Fatal(err)
	}
	if use[0].Moved != 0 {
		t.Errorf("the line moved by %.4f m, want it where it was drawn", use[0].Moved)
	}
}

func faceMesh(t *testing.T, f *sceneclothedit2.SculptField) render3d.Mesh {
	t.Helper()
	m, _, err := f.Polygonize()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestSculptPaintLaysShapes checks that an eye that hangs in front of the head moves onto it, and that one that touches the head, however little, stays.
func TestSculptPaintLaysShapes(t *testing.T) {
	src := func(z float64) string {
		return faceSrc(0, fmt.Sprintf("  - {shape: ellipsoid, op: paint, color: '#ffffff', pos: [0, 0, %v], radii: [0.01, 0.008, 0.004]}\n", z))
	}
	if f := compilePaintSrc(t, src(0.107)); math.Abs(f.Prims[2].Pos[2]-0.1) > 1e-4 {
		t.Errorf("an eye 7 mm in front of the head stands at z %v, want on it at 0.1", f.Prims[2].Pos[2])
	}
	if f := compilePaintSrc(t, src(0.103)); f.Prims[2].Pos[2] != 0.103 {
		t.Errorf("an eye that touches the head moved from z 0.103 to %v", f.Prims[2].Pos[2])
	}
}

// TestSculptPaintKeepsRings checks that a tube wide enough to hold a limb, which colours a ring round it, stays where it is.
func TestSculptPaintKeepsRings(t *testing.T) {
	src := strings.Replace(paintOpSrc, "  - shape: ellipsoid\n    op: paint\n    pos: [0.5, 0, 0]\n    radii: [0.2, 0.2, 0.2]\n", "  - {shape: capsule, a: [0, 0, 0], b: [0, 2, 0], radius: 0.05}\n  - shape: capsule\n    op: paint\n    a: [0, 1, 0]\n    b: [0, 1.2, 0]\n    radius: 0.08\n", 1)
	f := compilePaintSrc(t, src)
	if cp := &f.Prims[2]; cp.Shape != "capsule" || cp.A != [3]float64{0, 1, 0} || cp.B != [3]float64{0, 1.2, 0} {
		t.Errorf("the ring became a %s from %v to %v", cp.Shape, cp.A, cp.B)
	}
}

// TestSculptPaintLaysOnShells checks that a stripe drawn over a separate cap lies on the cap rather than on the head under it, and that a paint declared before the cap stays on the head.
func TestSculptPaintLaysOnShells(t *testing.T) {
	src := `version: 1
resolution: 48
color: '#e0b090'
groups: [{name: cap, surface: separate}]
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.1}
%s  - {group: cap, shape: ellipsoid, pos: [0, 0.03, 0], radii: [0.12, 0.1, 0.12], color: '#203080'}
%s`
	stripe := "  - {shape: capsule, op: paint, color: '#ffffff', a: [-0.03, 0.03, 0.127], b: [0.03, 0.03, 0.127], radius: 0.002}\n"
	f := compilePaintSrc(t, fmt.Sprintf(src, "", stripe))
	hat := f.SurfaceField(1)
	if d := hat.SDF(0, 0.03, 0.12); math.Abs(d) > 0.001 {
		t.Fatalf("the cap's surface is %v m from (0, 0.03, 0.12)", d)
	}
	if d := f.PrimDistanceOf(2, nil, 0, 0.03, 0.12); d > 0 {
		t.Errorf("a stripe 7 mm in front of the cap stands %v m off it", d)
	}
	stripe = strings.ReplaceAll(stripe, "0.127", "0.099")
	f = compilePaintSrc(t, fmt.Sprintf(src, stripe, ""))
	if d := f.PrimDistanceOf(1, nil, 0, 0.03, 0.0954); d > 0 {
		t.Errorf("a stripe declared before the cap stands %v m off the head", d)
	}
}

// TestSculptPaintWarnings checks which paints are warned about: none that shows, one between the vertices only without a colour texture, a line partly too far off, and one wholly so, with how far off it is.
func TestSculptPaintWarnings(t *testing.T) {
	warn := func(src string, textured bool) []diag.Diagnostic {
		t.Helper()
		_, paint := paintSculptSrc(t, src)
		paint.Textured = textured
		return scenesculpt.SculptPaintDiagnostics("face.sculpt.yaml", []byte(src), paint)
	}
	for _, gap := range []float64{0.01, 0, -0.01} {
		if ds := warn(faceSrc(gap, ""), true); len(ds) != 0 {
			t.Errorf("a mouth %+.2f m off the skin: %v", gap, ds)
		}
	}
	dot := faceSrc(0, "  - {shape: sphere, op: paint, color: '#ffffff', pos: [0.0003, 0.0002, 0.1], radius: 0.0002}\n")
	if ds := warn(dot, true); len(ds) != 0 {
		t.Errorf("a dot between the vertices, in a texture: %v", ds)
	}
	if ds := warn(dot, false); len(ds) != 1 || ds[0].Code != diag.CodeSculptPaintUnused || !strings.Contains(ds[0].Message, "between the mesh's vertices") {
		t.Errorf("a dot between the vertices, in vertex colours: %v", ds)
	}
	line := func(x float64) string {
		return faceSrc(0, fmt.Sprintf("  - {shape: capsule, op: paint, color: '#ffffff', a: [%v, 0, 0.1], b: [%v, 0, 0.1], radius: 0.002}\n", x, x+0.2))
	}
	if ds := warn(line(-0.02), true); len(ds) != 1 || ds[0].Code != diag.CodeSculptPaintGap || ds[0].Field != "primitives[2]" || !strings.Contains(ds[0].Fix, "snap: false") {
		t.Errorf("a line that runs off the head: %v", ds)
	}
	if ds := warn(strings.Replace(line(-0.02), "radius: 0.002}", "radius: 0.002, snap: false}", 1), true); len(ds) != 0 {
		t.Errorf("a line that runs off the head on purpose: %v", ds)
	}
	if ds := warn(line(0.3), true); len(ds) != 1 || ds[0].Code != diag.CodeSculptPaintUnused || !strings.Contains(ds[0].Message, "0.31 m outside") {
		t.Errorf("a line far from the head: %v", ds)
	}
}

// TestSculptMirroredShellVoxel checks that a pair of separate ears close to the middle is sampled as finely as a pair farther out, and that the resolution they report stays the file's.
func TestSculptMirroredShellVoxel(t *testing.T) {
	voxel := func(x float64) (float64, int) {
		f := compilePaintSrc(t, fmt.Sprintf(`version: 1
resolution: 64
mirror: x
groups: [{name: ears, surface: separate}]
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.1, mirror: false}
  - {group: ears, shape: ellipsoid, pos: [%v, 0.12, 0], radii: [0.03, 0.01, 0.01]}
`, x))
		s := f.SurfaceField(1)
		return s.Voxel(), s.Resolution()
	}
	near, res := voxel(0.032)
	far, _ := voxel(0.1)
	if near > far*1.001 || near < far*0.9 {
		t.Errorf("ears 2 mm from the plane have voxels of %.3g m, those farther out %.3g m", near, far)
	}
	if res != 64 {
		t.Errorf("the ears' resolution is %d, want the file's 64", res)
	}
}

// TestSculptMapTubesTurnSmoothly checks that the normals a map reads along a bent lock of hair turn a little at a time: the straight pieces the mesh samples turn by degrees at their ends, which shows as ribs.
func TestSculptMapTubesTurnSmoothly(t *testing.T) {
	src := `version: 1
resolution: 64
primitives:
  - shape: tube
    points:
      - {pos: [0, 0, 0], radius: 0.01, width: 0.02}
      - {pos: [0.05, -0.1, 0.05], radius: 0.01, width: 0.025}
      - {pos: [0, -0.2, 0.1], radius: 0.008, width: 0.02}
      - {pos: [0.05, -0.3, 0.05], radius: 0.003, width: 0.005}
`
	f := compilePaintSrc(t, src)
	turn := func(f *sceneclothedit2.SculptField) float64 {
		worst := 0.0
		var last [3]float64
		const n = 2000
		for k := range n {
			// The front of the lock, found by marching towards it.
			y := -0.03 - 0.22*float64(k)/n
			p := [3]float64{0.025, y, 0.2}
			for range 200 {
				d := f.SDF(p[0], p[1], p[2])
				if d < 1e-7 {
					break
				}
				p[2] -= d
			}
			if p[2] < -0.05 {
				last = [3]float64{}
				continue
			}
			const h = 1e-5
			g := scenesculpt.Unit3([3]float64{f.SDF(p[0]+h, p[1], p[2]) - f.SDF(p[0]-h, p[1], p[2]), f.SDF(p[0], p[1]+h, p[2]) - f.SDF(p[0], p[1]-h, p[2]), f.SDF(p[0], p[1], p[2]+h) - f.SDF(p[0], p[1], p[2]-h)})
			if last != ([3]float64{}) {
				worst = max(worst, math.Acos(min(g[0]*last[0]+g[1]*last[1]+g[2]*last[2], 1))*180/math.Pi)
			}
			last = g
		}
		return worst
	}
	coarse, fine := turn(f), turn(f.SmoothTubes())
	if fine > coarse/2 {
		t.Errorf("the normal turns by up to %.2f degrees between neighbouring points in a map, %.2f on the mesh's field, want at most half", fine, coarse)
	}
	t.Logf("largest turn: map %.3f degrees, mesh %.3f", fine, coarse)
}

// TestSculptUnknownShape checks that a shape no sculpt knows is one error on its line that says how to write it, and that a key a known shape does not take names the ones it does.
func TestSculptUnknownShape(t *testing.T) {
	src := "version: 1\nprimitives:\n  - {shape: sphere, pos: [0, 0, 0], radius: 1}\n  - shape: cylinder\n    pos: [0, 1, 0]\n    height: 2\n    radius: 0.1\n"
	_, ds := ParseSculpt("c.sculpt.yaml", []byte(src))
	if len(ds) != 1 || ds[0].Field != "primitives[1].shape" || ds[0].Line != 4 || !strings.Contains(ds[0].Message, "ellipsoid, capsule") || !strings.Contains(ds[0].Fix, "shape: capsule with radius") {
		t.Errorf("a cylinder: %v", ds)
	}
	_, ds = ParseSculpt("c.sculpt.yaml", []byte(strings.Replace(src, "cylinder", "capsule", 1)))
	if len(ds) != 1 || ds[0].Field != "primitives[1].height" || !strings.Contains(ds[0].Fix, "a capsule runs from a") {
		t.Errorf("a capsule with a height: %v", ds)
	}
	_, ds = ParseSculpt("c.sculpt.yaml", []byte(strings.NewReplacer("cylinder", "capsule", "height", "wobble").Replace(src)))
	if len(ds) != 1 || ds[0].Field != "primitives[1].wobble" || !strings.Contains(ds[0].Fix, "a, b (its two ends)") {
		t.Errorf("a capsule with a key no shape takes: %v", ds)
	}
}

// TestSculptPaintLaysOnTheOutside checks that a zip drawn at the lining of a jacket over a body lies on the outside, where it shows, and that one drawn at the inside of an open bowl stays inside.
func TestSculptPaintLaysOnTheOutside(t *testing.T) {
	f := compilePaintSrc(t, `version: 1
resolution: 96
smoothness: 0
groups: [{name: jacket, surface: separate}]
primitives:
  - {shape: capsule, a: [0, 0, 0], b: [0, 0.4, 0], radius: 0.1}
  - {group: jacket, shape: capsule, a: [0, 0.05, 0], b: [0, 0.3, 0], radius: 0.12, color: '#304060'}
  - {group: jacket, op: subtract, shape: capsule, a: [0, -0.2, 0], b: [0, 0.6, 0], radius: 0.11}
  - {shape: capsule, op: paint, color: '#ffd040', a: [0, 0.1, 0.112], b: [0, 0.25, 0.112], radius: 0.002}
  - {shape: tube, op: paint, color: '#ffffff', closed: true, points: [{pos: [0.12, 0.2, 0], radius: 0.007}, {pos: [0, 0.2, 0.12], radius: 0.007}, {pos: [-0.12, 0.2, 0], radius: 0.007}, {pos: [0, 0.2, -0.12], radius: 0.007}]}
`)
	if d := f.PrimDistanceOf(3, nil, 0, 0.18, 0.12); d > 0 {
		t.Errorf("the zip lies %v m off the jacket's outside", d)
	}
	// A stripe through four points round the jacket cuts its corners down to the body, which it would colour there.
	for k := range 16 {
		s, c := math.Sincos(float64(k) * math.Pi / 8)
		if d := f.PrimDistanceOf(4, nil, 0.12*c, 0.2, 0.12*s); d > 0 {
			t.Errorf("the stripe lies %v m off the jacket's outside at %v degrees", d, 22.5*float64(k))
		}
	}
	f = compilePaintSrc(t, `version: 1
resolution: 64
smoothness: 0
primitives:
  - {shape: sphere, pos: [0, 0, 0], radius: 0.2}
  - {op: subtract, shape: sphere, pos: [0, 0, 0], radius: 0.19}
  - {op: subtract, shape: box, pos: [0, 0.2, 0], size: [0.5, 0.4, 0.5]}
  - {shape: capsule, op: paint, color: '#ffd040', a: [-0.03, -0.05, 0.18], b: [0.03, -0.05, 0.18], radius: 0.002}
`)
	if d := f.PrimDistanceOf(3, nil, 0, -0.05, math.Sqrt(0.19*0.19-0.05*0.05)); d > 0 {
		t.Errorf("a line drawn inside a bowl lies %v m off its inside", d)
	}
}
