package clitests7

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// writeVisibleLevel writes a level of a plaza and, at its +Z edge, a building 4 x 3 x 4 m of 0.2 m box walls, floor and roof with an interior wall across it at x = 2 and no door, so nothing inside is ever seen from the plaza.
func writeVisibleLevel(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	b.WriteString("version: 4\nname: Visible level\nlayers:\n  - name: main\n    objects:\n")
	b.WriteString("      - id: sun\n        \"y\": 10\n        rotX: -0.9\n        rotY: 0.4\n        light:\n          kind: directional\n")
	if err := os.MkdirAll(filepath.Join(dir, "materials"), 0o755); err != nil {
		t.Fatal(err)
	}
	box := func(id string, lo, hi [3]float64, color string) {
		mat := filepath.Join(dir, "materials", id+".material.yaml")
		if err := os.WriteFile(mat, []byte(fmt.Sprintf("type: material\nversion: 1\nbaseColor: '%s'\nroughness: 0.8\n", color)), 0o644); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&b, "      - id: %s\n        x: %g\n        \"y\": %g\n        posZ: %g\n        scaleX: %g\n        scaleY: %g\n        scaleZ: %g\n        mesh: box\n        material: materials/%s.material.yaml\n",
			id, (lo[0]+hi[0])/2, (lo[1]+hi[1])/2, (lo[2]+hi[2])/2, hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2], id)
	}
	box("plaza", [3]float64{-8, -0.1, -10}, [3]float64{12, 0, -0.5}, "#8a8a80")
	box("near_wall", [3]float64{0, 0, 0}, [3]float64{4, 3, 0.2}, "#c0704a")
	box("far_wall", [3]float64{0, 0, 3.8}, [3]float64{4, 3, 4}, "#c0704a")
	box("left_wall", [3]float64{0, 0, 0.2}, [3]float64{0.2, 3, 3.8}, "#b06a48")
	box("right_wall", [3]float64{3.8, 0, 0.2}, [3]float64{4, 3, 3.8}, "#b06a48")
	box("floor", [3]float64{0.2, 0, 0.2}, [3]float64{3.8, 0.2, 3.8}, "#6a5a40")
	box("roof", [3]float64{0, 2.8, 0}, [3]float64{4, 3, 4}, "#505a66")
	box("inner_wall", [3]float64{1.95, 0.2, 0.2}, [3]float64{2.05, 2.8, 3.8}, "#e0d8c0")
	path := filepath.Join(dir, "visible.scene.yaml")
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// plazaViews are cameras standing on the plaza, looking at the building.
var plazaViews = [][3]float64{{-5, 1.7, -6}, {2, 1.7, -4}, {9, 1.7, -7}}

// worldTris loads a model or scene and returns its triangles in world space.
func worldTris(t *testing.T, path string) [][3][3]float64 {
	t.Helper()
	sc, ds, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil || diag.HasErrors(ds) {
		t.Fatalf("load %s: %v %v", path, err, ds)
	}
	tris, _, _, _, _, _ := scenemesh.CollectRemeshSource(sc.Built)
	return tris
}

func triNormalCentre(tr [3][3]float64) (n, c [3]float64) {
	u := [3]float64{tr[1][0] - tr[0][0], tr[1][1] - tr[0][1], tr[1][2] - tr[0][2]}
	v := [3]float64{tr[2][0] - tr[0][0], tr[2][1] - tr[0][1], tr[2][2] - tr[0][2]}
	n = [3]float64{u[1]*v[2] - u[2]*v[1], u[2]*v[0] - u[0]*v[2], u[0]*v[1] - u[1]*v[0]}
	l := math.Sqrt(n[0]*n[0] + n[1]*n[1] + n[2]*n[2])
	for a := range 3 {
		n[a] /= l
		c[a] = (tr[0][a] + tr[1][a] + tr[2][a]) / 3
	}
	return n, c
}

// countFaces counts the triangles whose unit normal is n and whose centre satisfies at.
func countFaces(tris [][3][3]float64, n [3]float64, at func(c [3]float64) bool) int {
	k := 0
	for _, tr := range tris {
		tn, c := triNormalCentre(tr)
		if tn[0]*n[0]+tn[1]*n[1]+tn[2]*n[2] > 0.99 && at(c) {
			k++
		}
	}
	return k
}

// inRoom reports whether c lies inside the building's walls.
func inRoom(c [3]float64) bool {
	return c[0] > 0.19 && c[0] < 3.81 && c[1] > 0.19 && c[1] < 2.81 && c[2] > 0.19 && c[2] < 3.81
}

// renderViews renders the model at path, 64 x 36 on the CPU, from each of views looking at the building.
func renderViews(t *testing.T, path string, views [][3]float64) []*image.RGBA {
	t.Helper()
	sc, ds, err := climesh.LoadMeshInput(path)
	if err != nil || sc == nil || sc.Built == nil || diag.HasErrors(ds) {
		t.Fatalf("load %s: %v %v", path, err, ds)
	}
	sess, err := renderanime.NewSession(sc.Built, rendercore.Options{W: 64, H: 36, MSAA: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer sess.Close()
	var out []*image.RGBA
	for _, v := range views {
		cam := scene3d.NewPerspectiveCamera(math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}, 70*math.Pi/180, 64.0/36, 0.05, 200)
		cam.LookAt(math3d.Vec3{X: 2, Y: 1.5, Z: 2}, math3d.Vec3{Y: 1})
		img, _, err := sess.Frame(cam)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, img)
	}
	return out
}

// sameViews holds b to a's pixels under the tolerant golden policy: within 3 per channel, at most 0.5% of the pixels off.
func sameViews(t *testing.T, what string, a, b []*image.RGBA) {
	t.Helper()
	for i := range a {
		// The view must show the model, not only the background, for the comparison to hold anything.
		shown := 0
		for p := 0; p < len(a[i].Pix); p += 4 {
			if !bytes.Equal(a[i].Pix[p:p+3], a[i].Pix[0:3]) {
				shown++
			}
		}
		if shown < len(a[i].Pix)/4/50 {
			t.Fatalf("%s: view %d shows the model in %d pixels", what, i, shown)
		}
		off := 0
		for p := 0; p < len(a[i].Pix); p += 4 {
			for c := range 3 {
				if d := int(a[i].Pix[p+c]) - int(b[i].Pix[p+c]); d > 3 || d < -3 {
					off++
					break
				}
			}
		}
		if n := len(a[i].Pix) / 4; float64(off) > 0.005*float64(n) {
			t.Errorf("%s: view %d differs in %d of %d pixels", what, i, off, n)
		}
	}
}

func eyesFlag(views [][3]float64) string {
	parts := make([]string, len(views))
	for i, v := range views {
		parts[i] = fmt.Sprintf("%g,%g,%g", v[0], v[1], v[2])
	}
	return strings.Join(parts, ";")
}

// TestMeshVisibleFromPlaza holds kiln mesh -visible-from playbounds to removing what no one on the plaza sees, which is everything inside the building, its far side, roof and undersides, while keeping the walls facing the plaza; renders from the plaza to match the full model's; the result to be the same on a second run; and the JSON and warnings to say what it did.
func TestMeshVisibleFromPlaza(t *testing.T) {
	dir := t.TempDir()
	level := writeVisibleLevel(t, dir)
	full := filepath.Join(dir, "full.glb")
	runMeshJSON(t, level, "-o", full)
	culled := filepath.Join(dir, "culled.glb")
	doc := runMeshJSON(t, level, "-visible-from", "playbounds", "-visible-spacing", "1", "-o", culled)

	v := doc.Cleanup.Visible
	if v == nil || v.Viewpoints == 0 || v.KeptTriangles == 0 || v.RemovedTriangles == 0 || !(v.RemovedArea > 0) {
		t.Fatalf("visible report %+v", v)
	}
	if doc.AfterTriangles != v.KeptTriangles || doc.BeforeTriangles != v.KeptTriangles+v.RemovedTriangles {
		t.Errorf("%d -> %d triangles, report %+v", doc.BeforeTriangles, doc.AfterTriangles, v)
	}
	before, after := worldTris(t, full), worldTris(t, culled)
	if n := countFaces(after, [3]float64{0, 0, -1}, func(c [3]float64) bool { return math.Abs(c[2]) < 1e-3 }); n == 0 {
		t.Error("the near wall's face toward the plaza was removed")
	}
	if n := countFaces(after, [3]float64{0, 0, 1}, func(c [3]float64) bool { return math.Abs(c[2]-4) < 1e-3 }); n != 0 {
		t.Errorf("%d triangles of the far wall's outside face kept", n)
	}
	if n := countFaces(after, [3]float64{0, -1, 0}, func([3]float64) bool { return true }); n != 0 {
		t.Errorf("%d undersides kept", n)
	}
	if n := countFaces(after, [3]float64{0, 1, 0}, func(c [3]float64) bool { return math.Abs(c[1]-3) < 1e-3 }); n != 0 {
		t.Errorf("%d roof triangles kept above eye height", n)
	}
	// Viewpoints a metre from the near wall at whole metres look along its triangles' shared edges through pixel centres, where a crack between them once showed the room.
	for _, tr := range after {
		if _, c := triNormalCentre(tr); inRoom(c) {
			t.Fatalf("a triangle inside the building was kept at %v", c)
		}
	}
	if countFaces(before, [3]float64{0, 0, 1}, func(c [3]float64) bool { return math.Abs(c[2]-0.2) < 1e-3 }) == 0 {
		t.Fatal("the full model has no inside of the near wall to remove")
	}
	sameViews(t, "plaza", renderViews(t, full, plazaViews), renderViews(t, culled, plazaViews))

	again := filepath.Join(dir, "again.glb")
	runMeshJSON(t, level, "-visible-from", "playbounds", "-visible-spacing", "1", "-o", again)
	a, _ := os.ReadFile(culled)
	b, _ := os.ReadFile(again)
	if !bytes.Equal(a, b) {
		t.Error("a second run wrote a different model")
	}

	// Seen from behind the far wall too, the far side stays; seen from inside, nothing is removed but what is enclosed by the room's walls on the other side of the inner wall.
	both := runMeshJSON(t, level, "-visible-from", eyesFlag(plazaViews), "-visible-from", "2,1.7,9", "-o", filepath.Join(dir, "both.glb"))
	if both.Cleanup.Visible.Viewpoints != 4 {
		t.Errorf("%d viewpoints, want 4", both.Cleanup.Visible.Viewpoints)
	}
	if n := countFaces(worldTris(t, filepath.Join(dir, "both.glb")), [3]float64{0, 0, 1}, func(c [3]float64) bool { return math.Abs(c[2]-4) < 1e-3 }); n == 0 {
		t.Error("the far wall's outside face was removed though a viewpoint faces it")
	}
}

// TestMeshVisibleFromRoomAndGround holds a viewpoint inside the left half of the room to keeping that half's inside, and ground mode to removing the undersides alone.
func TestMeshVisibleFromRoomAndGround(t *testing.T) {
	dir := t.TempDir()
	level := writeVisibleLevel(t, dir)
	room := filepath.Join(dir, "room.glb")
	runMeshJSON(t, level, "-visible-from", "1,1.5,2", "-o", room)
	tris := worldTris(t, room)
	for _, f := range []struct {
		what string
		n    [3]float64
		at   func(c [3]float64) bool
	}{
		{"left wall's inside", [3]float64{1, 0, 0}, func(c [3]float64) bool { return math.Abs(c[0]-0.2) < 1e-3 }},
		{"inner wall's face toward the viewpoint", [3]float64{-1, 0, 0}, func(c [3]float64) bool { return math.Abs(c[0]-1.95) < 1e-3 }},
		{"floor", [3]float64{0, 1, 0}, func(c [3]float64) bool { return math.Abs(c[1]-0.2) < 1e-3 }},
	} {
		if countFaces(tris, f.n, f.at) == 0 {
			t.Errorf("the %s was removed", f.what)
		}
	}
	if n := countFaces(tris, [3]float64{-1, 0, 0}, func(c [3]float64) bool { return math.Abs(c[0]-3.8) < 1e-3 }); n != 0 {
		t.Errorf("%d triangles of the right wall's inside, behind the inner wall, kept", n)
	}
	if n := countFaces(tris, [3]float64{0, 0, -1}, func(c [3]float64) bool { return math.Abs(c[2]) < 1e-3 }); n != 0 {
		t.Errorf("%d triangles of the outside kept", n)
	}

	full := worldTris(t, level)
	ground := runMeshJSON(t, level, "-visible-from", "ground:0", "-o", filepath.Join(dir, "ground.glb"))
	low := func(c [3]float64) bool { return c[1] < 1e-3 }
	want := countFaces(full, [3]float64{0, -1, 0}, low)
	if v := ground.Cleanup.Visible; v == nil || v.RemovedTriangles != want || want == 0 || v.Viewpoints != 0 || v.Ground == nil || *v.Ground != 0 {
		t.Fatalf("ground report %+v, want the %d undersides at or below 0 removed", v, want)
	}
	got := worldTris(t, filepath.Join(dir, "ground.glb"))
	if countFaces(got, [3]float64{0, -1, 0}, low) != 0 || countFaces(got, [3]float64{0, -1, 0}, func(c [3]float64) bool { return c[1] > 2 }) == 0 {
		t.Error("ground:0 kept an underside on the ground or removed the roof's")
	}
}

// TestMeshVisibleFromWarnsAndRefuses holds -visible-from to warning when it would remove everything, keeping the model, or nothing, and its flags to usage errors.
func TestMeshVisibleFromWarnsAndRefuses(t *testing.T) {
	dir := t.TempDir()
	level := writeVisibleLevel(t, dir)
	codes := func(d climesh.MeshResult) map[string]bool {
		out := map[string]bool{}
		for _, x := range d.Diagnostics {
			out[x.Code] = true
		}
		return out
	}
	// Inside the near wall every face is turned away.
	inWall := runMeshJSON(t, level, "-only", "near_wall", "-visible-from", "2,1.5,0.1", "-o", filepath.Join(dir, "a.glb"))
	if !codes(inWall)[diag.CodeVisibleNoneSeen] || inWall.AfterTriangles != inWall.BeforeTriangles {
		t.Errorf("inside a wall: %+v, want %s and the model kept", inWall.Diagnostics, diag.CodeVisibleNoneSeen)
	}
	// Orbiting the lone near wall, every face of it is seen.
	var around []string
	for _, p := range [][3]float64{{2, 1.5, -5}, {2, 1.5, 5}, {-5, 1.5, 0.1}, {9, 1.5, 0.1}, {2, 8, 0.1}, {2, -5, 0.1}} {
		around = append(around, fmt.Sprintf("%g,%g,%g", p[0], p[1], p[2]))
	}
	seen := runMeshJSON(t, level, "-only", "near_wall", "-visible-from", strings.Join(around, ";"), "-o", filepath.Join(dir, "b.glb"))
	if !codes(seen)[diag.CodeVisibleAllSeen] {
		t.Errorf("orbit: %+v, want %s", seen.Diagnostics, diag.CodeVisibleAllSeen)
	}
	for _, bad := range [][]string{
		{level, "-visible-res", "64"},
		{level, "-visible-from", "1,2,3", "-visible-spacing", "1"},
		{level, "-visible-from", "ground:high"},
		{level, "-visible-from", "playbounds", "-visible-eyes", "1.7,-1"},
		{level, "-visible-from", "1,2,3", "-visible-grow", "99"},
		{level, "-visible-from", "cameras"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"mesh"}, append(bad, "-o", filepath.Join(dir, "bad.glb"))...)...); code != clicore.ExitUsage {
			t.Errorf("mesh %v: exit %d, want ExitUsage", bad, code)
		}
	}
}

// TestHLODVisibleFrom holds kiln hlod -visible-from to building a proxy with fewer triangles that draws the same from the plaza.
func TestHLODVisibleFrom(t *testing.T) {
	dir := t.TempDir()
	level := writeVisibleLevel(t, dir)
	run := func(out string, extra ...string) cliuv.HlodResult {
		args := append([]string{"hlod", "-json", level, "-cell", "64", "-tex-size", "128", "-o", filepath.Join(dir, out)}, extra...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("hlod %v: exit %d\n%s\n%s", extra, code, stdout, stderr)
		}
		var res cliuv.HlodResult
		if err := json.Unmarshal([]byte(stdout), &res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	// The plaza and the building fall in cells of their own.
	full, culled := run("full").Cells, run("culled", "-visible-from", eyesFlag(plazaViews)).Cells
	if len(full) != 2 || len(culled) != 2 {
		t.Fatalf("%d and %d proxies, want 2 each", len(full), len(culled))
	}
	for i, c := range culled {
		f := full[i]
		if c.Visible == nil || c.Visible.RemovedTriangles == 0 || c.Triangles >= f.Triangles || c.SourceTriangles != f.SourceTriangles {
			t.Errorf("%s: culled proxy %d triangles of %d (report %+v), full %d", c.ID, c.Triangles, c.SourceTriangles, c.Visible, f.Triangles)
		}
		sameViews(t, "hlod "+c.ID, renderViews(t, f.File, plazaViews), renderViews(t, c.File, plazaViews))
	}
}

// TestLODGenVisibleFrom holds kiln lodgen -visible-from to a LOD0 with fewer triangles that draws the same from the plaza, and to coarser levels decimated from it.
func TestLODGenVisibleFrom(t *testing.T) {
	dir := t.TempDir()
	level := writeVisibleLevel(t, dir)
	run := func(out string, extra ...string) cliuv.LodgenResult {
		args := append([]string{"lodgen", "-json", level, "-ratios", "1,0.5", "-out-dir", filepath.Join(dir, out)}, extra...)
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("lodgen %v: exit %d\n%s\n%s", extra, code, stdout, stderr)
		}
		var res cliuv.LodgenResult
		if err := json.Unmarshal([]byte(stdout), &res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	full := run("full")
	culled := run("culled", "-visible-from", eyesFlag(plazaViews))
	if culled.Visible == nil || culled.Visible.RemovedTriangles == 0 || culled.Levels[0].Triangles != culled.Visible.KeptTriangles || culled.Levels[0].Triangles >= full.Levels[0].Triangles {
		t.Fatalf("culled LOD0 %d triangles (report %+v), full %d", culled.Levels[0].Triangles, culled.Visible, full.Levels[0].Triangles)
	}
	if culled.Levels[1].Triangles > culled.Levels[0].Triangles {
		t.Errorf("LOD1 %d triangles, more than LOD0's %d", culled.Levels[1].Triangles, culled.Levels[0].Triangles)
	}
	sameViews(t, "lodgen", renderViews(t, full.Levels[0].File, plazaViews), renderViews(t, culled.Levels[0].File, plazaViews))
}
