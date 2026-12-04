package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gametest"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/render"
)

// update rewrites the goldens under testdata/golden. It is the package's one -update flag; every golden test in package cli reads it.
var update = flag.Bool("update", false, "rewrite the goldens in testdata/golden")

// The pelican example: a pelican pedalling a bicycle, a 2 s cutscene that loops, 24 frames at the default 12 fps.
const (
	pelicanScene = "../../examples/pelican/pelican.scene.yaml"
	pelicanAnim  = "../../examples/pelican/pelican.cutscene.yaml"
)

// Tolerances of the example goldens: poses carry the cross-architecture guarantee at 1e-4; the tiny renders follow the render package's tolerant pixel policy.
const (
	poseTol      = 1e-4
	pixelTol     = 3
	pixelBadFrac = 0.005
)

// TestPelicanCheck runs kiln check over every frame of the example and requires a clean result: no errors and no warnings, so in particular no floating parts, nothing outside the view, no IK findings and no loop seam.
func TestPelicanCheck(t *testing.T) {
	code, stdout, stderr := runApp(t, nil, "check", pelicanScene, "-anim", pelicanAnim, "-loop", "-json")
	var doc checkResult
	decodeOne(t, stdout, &doc)
	if code != ExitOK || !doc.OK || doc.Error != "" {
		t.Fatalf("exit %d, ok %v, error %q, stderr %q", code, doc.OK, doc.Error, stderr)
	}
	for _, d := range doc.Diagnostics {
		if d.Severity != diag.Info {
			t.Errorf("%s", d.String())
		}
	}
}

// TestPelicanBrokenAnimNoCascade checks that when the cutscene does not parse, check and inspect report it without the framing findings of the unposed rest pose: at rest the ankles float off the pedals that IK puts them on, and a fix moving them would damage the scene.
func TestPelicanBrokenAnimNoCascade(t *testing.T) {
	data, err := os.ReadFile(pelicanAnim)
	if err != nil {
		t.Fatal(err)
	}
	broken := filepath.Join(t.TempDir(), "broken.cutscene.yaml")
	if err := os.WriteFile(broken, []byte(strings.Replace(string(data), "version: 2\n", "version: 3\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"check", "inspect"} {
		code, stdout, stderr := runApp(t, nil, cmd, pelicanScene, "-anim", broken, "-json")
		var doc result
		decodeOne(t, stdout, &doc)
		if code != ExitFailed || doc.OK || !hasCode(doc.Diagnostics, diag.CodeAnimParse) {
			t.Fatalf("%s: exit %d, ok %v, stderr %q, diagnostics %v", cmd, code, doc.OK, stderr, doc.Diagnostics)
		}
		if hasCode(doc.Diagnostics, diag.CodeFloatingPart) {
			t.Errorf("%s: floating-part reported at the rest pose of a cutscene that failed: %v", cmd, doc.Diagnostics)
		}
	}
}

// TestPelicanFeetOnPedals poses the example at eight frames spread over the clip and checks that each ankle sits on its pedal's foot target.
func TestPelicanFeetOnPedals(t *testing.T) {
	in := loadPelican(t)
	for _, n := range []int{1, 4, 7, 10, 13, 16, 19, 22} {
		in.clip.Pose(in.clip.Time(n))
		for _, side := range []string{"r", "l"} {
			ankle, foot := in.sc.Built.Objects["ankle_"+side], in.sc.Built.Objects["pedal_"+side+"_foot"]
			if ankle == nil || foot == nil {
				t.Fatalf("ankle_%s or pedal_%s_foot was not built", side, side)
			}
			a, p := ankle.WorldTransform().Pos, foot.WorldTransform().Pos
			if d := a.Sub(p).Len(); d >= 1e-3 {
				t.Errorf("frame %d: ankle_%s is %.6f m from pedal_%s_foot, want under 1 mm", n, side, d, side)
			}
		}
	}
}

// TestPelicanPedalsLevel checks that the counter-spun pedals keep their rest orientation in the world at every frame while the crank turns.
func TestPelicanPedalsLevel(t *testing.T) {
	in := loadPelican(t)
	in.clip.Pose(0)
	rest := map[string]math3d.Quat{}
	for _, id := range []string{"pedal_r", "pedal_l", "crank"} {
		rest[id] = in.sc.Built.Objects[id].WorldTransform().Rot
	}
	for n := 2; n <= in.clip.Frames; n++ {
		in.clip.Pose(in.clip.Time(n))
		for _, id := range []string{"pedal_r", "pedal_l"} {
			if deg := angleDeg(rest[id], in.sc.Built.Objects[id].WorldTransform().Rot); deg > 0.01 {
				t.Errorf("frame %d: %s turned %.4f degrees from level", n, id, deg)
			}
		}
		// 12 fps at -360 degrees a second: the crank is 30 degrees on per frame.
		want := math.Mod(float64(n-1)*30, 360)
		if want > 180 {
			want = 360 - want
		}
		if deg := angleDeg(rest["crank"], in.sc.Built.Objects["crank"].WorldTransform().Rot); math.Abs(deg-want) > 0.01 {
			t.Errorf("frame %d: crank turned %.4f degrees, want %.4f", n, deg, want)
		}
	}
}

// angleDeg is the angle in degrees of the rotation that takes a to b.
func angleDeg(a, b math3d.Quat) float64 {
	dot := math.Abs(float64(a.X*b.X + a.Y*b.Y + a.Z*b.Z + a.W*b.W))
	return 2 * math.Acos(min(1, dot)) * 180 / math.Pi
}

// loadPelican loads the example scene and binds its cutscene at 12 fps, looping, failing on any error diagnostic.
func loadPelican(t *testing.T) *renderInputs {
	t.Helper()
	in, err := loadRenderInputs(pelicanScene, &common{anim: pelicanAnim, fps: 12, loop: true, size: size{960, 540}})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range in.ds {
		if d.Severity == diag.Error {
			t.Fatalf("%s", d.String())
		}
	}
	if in.clip == nil {
		t.Fatal("the example's cutscene did not load")
	}
	return in
}

// pelicanPose is the JSON form of testdata/golden/pelican.pose.json: the world transform of every built object, in document order, at a few times.
type pelicanPose struct {
	Scene string           `json:"scene"`
	Anim  string           `json:"anim"`
	Poses []pelicanPoseAtT `json:"poses"`
}

type pelicanPoseAtT struct {
	T     float64           `json:"t"`
	Nodes []pelicanNodePose `json:"nodes"`
}

type pelicanNodePose struct {
	ID    string     `json:"id"`
	Pos   [3]float32 `json:"pos"`
	Rot   [4]float32 `json:"rot"` // x, y, z, w with w >= 0
	Scale [3]float32 `json:"scale"`
}

// TestPelicanPoseGolden compares the world transform of every object at frames 1, 4, 7, 13 and 19 with testdata/golden/pelican.pose.json at 1e-4. Regenerate with go test ./internal/cli -run TestPelicanPoseGolden -update.
func TestPelicanPoseGolden(t *testing.T) {
	in := loadPelican(t)
	got := pelicanPose{Scene: filepath.Base(pelicanScene), Anim: filepath.Base(pelicanAnim)}
	for _, n := range []int{1, 4, 7, 13, 19} {
		tt := in.clip.Time(n)
		in.clip.Pose(tt)
		p := pelicanPoseAtT{T: tt.Seconds()}
		for _, id := range in.sc.Order {
			node := in.sc.Built.Objects[id]
			if node == nil {
				continue
			}
			w := node.WorldTransform()
			q := w.Rot
			if q.W < 0 {
				q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
			}
			p.Nodes = append(p.Nodes, pelicanNodePose{
				ID:    id,
				Pos:   [3]float32{w.Pos.X + 0, w.Pos.Y + 0, w.Pos.Z + 0}, // +0 turns -0 into 0
				Rot:   [4]float32{q.X + 0, q.Y + 0, q.Z + 0, q.W + 0},
				Scale: [3]float32{w.Scale.X, w.Scale.Y, w.Scale.Z},
			})
		}
		got.Poses = append(got.Poses, p)
	}
	path := filepath.Join("testdata", "golden", "pelican.pose.json")
	if *update {
		if err := os.WriteFile(path, encodePelicanPose(t, got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (go test ./internal/cli -run %s -update writes it)", err, t.Name())
	}
	var want pelicanPose
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	if bad := comparePelicanPoses(got, want, poseTol); len(bad) > 0 {
		t.Errorf("%d differences from %s beyond %g (rerun with -update if the change is intended):\n%s", len(bad), path, poseTol, strings.Join(bad, "\n"))
	}
}

// comparePelicanPoses returns every difference between got and want larger than tol. A rotation matches its negation, the same rotation.
func comparePelicanPoses(got, want pelicanPose, tol float64) []string {
	if got.Scene != want.Scene || got.Anim != want.Anim || len(got.Poses) != len(want.Poses) {
		return []string{fmt.Sprintf("header %s %s %d poses, want %s %s %d", got.Scene, got.Anim, len(got.Poses), want.Scene, want.Anim, len(want.Poses))}
	}
	near := func(a, b []float32) bool {
		for i := range a {
			if math.Abs(float64(a[i]-b[i])) > tol {
				return false
			}
		}
		return true
	}
	var bad []string
	for i, gp := range got.Poses {
		wp := want.Poses[i]
		if math.Abs(gp.T-wp.T) > 1e-12 || len(gp.Nodes) != len(wp.Nodes) {
			bad = append(bad, fmt.Sprintf("pose %d: t=%v with %d nodes, want t=%v with %d", i, gp.T, len(gp.Nodes), wp.T, len(wp.Nodes)))
			continue
		}
		for j, g := range gp.Nodes {
			w := wp.Nodes[j]
			neg := [4]float32{-w.Rot[0], -w.Rot[1], -w.Rot[2], -w.Rot[3]}
			if g.ID != w.ID || !near(g.Pos[:], w.Pos[:]) || !near(g.Scale[:], w.Scale[:]) || !near(g.Rot[:], w.Rot[:]) && !near(g.Rot[:], neg[:]) {
				bad = append(bad, fmt.Sprintf("t=%v %s: got %+v, want %+v", gp.T, g.ID, g, w))
			}
		}
	}
	return bad
}

// encodePelicanPose writes g as JSON with one node per line, so a golden diff shows which nodes moved.
func encodePelicanPose(t *testing.T, g pelicanPose) []byte {
	t.Helper()
	enc := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "{\n  \"scene\": %s,\n  \"anim\": %s,\n  \"poses\": [\n", enc(g.Scene), enc(g.Anim))
	for i, p := range g.Poses {
		fmt.Fprintf(&b, "    {\"t\": %s, \"nodes\": [\n", enc(p.T))
		for j, n := range p.Nodes {
			b.WriteString("      " + enc(n))
			if j < len(p.Nodes)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString("    ]}")
		if i < len(g.Poses)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString("  ]\n}\n")
	return []byte(b.String())
}

// TestPelicanRenderGoldens renders frames 1 and 7 of the example at 64x36 with kiln render and compares them with testdata/golden/pelican-f1.png and pelican-f7.png: per channel within 3, at most 0.5% of pixels off. On a mismatch it writes <name>.got.png and <name>.diff.png next to the golden (gitignored).
func TestPelicanRenderGoldens(t *testing.T) {
	for _, frame := range []int{1, 7} {
		name := fmt.Sprintf("pelican-f%d", frame)
		t.Run(name, func(t *testing.T) {
			out := filepath.Join(t.TempDir(), name+".png")
			code, _, stderr := runApp(t, nil, "render", pelicanScene, "-anim", pelicanAnim, "-frame", fmt.Sprint(frame), "-size", "64x36", "-o", out)
			if code != ExitOK {
				t.Fatalf("kiln render exit %d: %s", code, stderr)
			}
			got := readPNG(t, out)
			dir := filepath.Join("testdata", "golden")
			path := filepath.Join(dir, name+".png")
			gotPath, diffPath := filepath.Join(dir, name+".got.png"), filepath.Join(dir, name+".diff.png")
			if *update {
				if err := gametest.WritePNG(path, got); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := os.Stat(path); err != nil {
				t.Fatalf("%v (go test ./internal/cli -run TestPelicanRenderGoldens -update writes it)", err)
			}
			want := readPNG(t, path)
			bad, ok := render.Compare(got, want, pixelTol, pixelBadFrac)
			if ok {
				_ = os.Remove(gotPath)
				_ = os.Remove(diffPath)
				return
			}
			diff, _ := gametest.DiffImage(got, want)
			if err := gametest.WritePNG(gotPath, got); err != nil {
				t.Error(err)
			}
			if err := gametest.WritePNG(diffPath, diff); err != nil {
				t.Error(err)
			}
			t.Fatalf("%s: %d of %d pixels differ by more than %d (limit %.1f%%); wrote %s and %s", name, bad, got.Bounds().Dx()*got.Bounds().Dy(), pixelTol, pixelBadFrac*100, gotPath, diffPath)
		})
	}
}
