package clitests7

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/pathfind3d/navbake3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// navcollideLevel is floor_a.glb, a dense 10 x 10 m grid at y 0 for x in [-10, 0], then a 0.5 m gap, then a 9.5 m slab whose four 0.2 m steps climb to a landing 1 m up. Four crates and a ball under 0.3 m clutter floor a, beside a 1 m crate; a dynamic body, a spinning fan and a trigger stay out of the collision mesh.
const navcollideLevel = `version: 4
name: level
layers:
  - name: main
    objects:
      - id: floor_a
        model: floor_a.glb
      - id: floor_b
        mesh: box
        x: 5.25
        "y": -0.1
        scaleX: 9.5
        scaleY: 0.2
        scaleZ: 10
      - id: step1
        mesh: box
        x: 3.2
        "y": 0.1
        scaleX: 0.4
        scaleY: 0.2
        scaleZ: 2
      - id: step2
        mesh: box
        x: 3.6
        "y": 0.2
        scaleX: 0.4
        scaleY: 0.4
        scaleZ: 2
      - id: step3
        mesh: box
        x: 4
        "y": 0.3
        scaleX: 0.4
        scaleY: 0.6
        scaleZ: 2
      - id: step4
        mesh: box
        x: 4.4
        "y": 0.4
        scaleX: 0.4
        scaleY: 0.8
        scaleZ: 2
      - id: landing
        mesh: box
        x: 6.1
        "y": 0.5
        scaleX: 3
        scaleY: 1
        scaleZ: 2
      - id: crate_big
        mesh: box
        x: -6
        "y": 0.5
        posZ: -3
      - id: crate1
        mesh: box
        x: -3
        "y": 0.1
        posZ: 2
        scaleX: 0.2
        scaleY: 0.2
        scaleZ: 0.2
      - id: crate2
        mesh: box
        x: -5
        "y": 0.1
        posZ: -1
        scaleX: 0.2
        scaleY: 0.2
        scaleZ: 0.2
      - id: crate3
        mesh: box
        x: -8
        "y": 0.1
        posZ: 3
        scaleX: 0.2
        scaleY: 0.2
        scaleZ: 0.2
      - id: ball
        mesh: sphere
        x: -2
        "y": 0.125
        posZ: -3
        scaleX: 0.25
        scaleY: 0.25
        scaleZ: 0.25
      - id: barrel
        mesh: box
        x: -1
        "y": 0.5
        posZ: 3
        components:
          body3d:
            kind: dynamic
          collider3d:
            shape: box
      - id: fan
        mesh: box
        x: -4
        "y": 2
        components:
          rotate:
            speed: 90
      - id: zone
        mesh: box
        x: -8
        "y": 1
        posZ: -3
        components:
          trigger3d:
            shape: box
`

// writeNavcollideLevel writes the level and its floor model into a new directory and returns the scene path.
func writeNavcollideLevel(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	const n = 40
	var mesh render3d.Mesh
	for k := 0; k <= n; k++ {
		for i := 0; i <= n; i++ {
			mesh.Positions = append(mesh.Positions, math3d.Vec3{X: -10 + 10*float32(i)/n, Z: -5 + 10*float32(k)/n})
			mesh.Normals = append(mesh.Normals, math3d.Vec3{Y: 1})
		}
	}
	for k := range n {
		for i := range n {
			a := uint32(i + (n+1)*k)
			b, c, d := a+uint32(n+1), a+uint32(n+2), a+1
			mesh.Indices = append(mesh.Indices, a, b, c, a, c, d)
		}
	}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("floor")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"floor": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "floor", Parts: []scenemodel.Part{{Mesh: mesh, MeshID: 1, MaterialID: 1}}}},
		Meshes:    1,
		Materials: 1,
	}
	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "floor_a.glb"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "level.scene.yaml")
	if err := os.WriteFile(path, []byte(navcollideLevel), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func runNavcollide(t *testing.T, args ...string) clipose.NavcollideResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run(append([]string{"navcollide"}, append(args, "-json")...), nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("kiln navcollide %v: exit %d, stderr %s, stdout %s", args, code, stderr.String(), stdout.String())
	}
	var res clipose.NavcollideResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("decode %s: %v", stdout.String(), err)
	}
	if !res.OK {
		t.Fatalf("kiln navcollide %v: not ok: %s", args, stdout.String())
	}
	return res
}

// navcollideTris reads the triangles of the collision model at path.
func navcollideTris(t *testing.T, path string) [][3]math3d.Vec3 {
	t.Helper()
	doc, err := gltf.LoadModelFS(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil {
		t.Fatal(err)
	}
	var out [][3]math3d.Vec3
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			for i := 0; i+2 < len(p.Indices); i += 3 {
				out = append(out, [3]math3d.Vec3{p.Positions[p.Indices[i]], p.Positions[p.Indices[i+1]], p.Positions[p.Indices[i+2]]})
			}
		}
	}
	return out
}

// surfacesAt returns the heights of the upward-facing triangles over (x, z).
func surfacesAt(tris [][3]math3d.Vec3, x, z float32) []float32 {
	var hs []float32
	for _, t := range tris {
		a, b, c := t[0], t[1], t[2]
		d := (b.X-a.X)*(c.Z-a.Z) - (b.Z-a.Z)*(c.X-a.X)
		if d >= 0 { // an upward face has d < 0
			continue
		}
		w1 := ((x-a.X)*(c.Z-a.Z) - (z-a.Z)*(c.X-a.X)) / d
		w2 := ((b.X-a.X)*(z-a.Z) - (b.Z-a.Z)*(x-a.X)) / d
		w0 := 1 - w1 - w2
		if w0 < -1e-5 || w1 < -1e-5 || w2 < -1e-5 {
			continue
		}
		hs = append(hs, w0*a.Y+w1*b.Y+w2*c.Y)
	}
	return hs
}

func hasSurface(hs []float32, y, tol float32) bool {
	for _, h := range hs {
		if float32(math.Abs(float64(h-y))) <= tol {
			return true
		}
	}
	return false
}

func bakePath(t *testing.T, tris [][3]math3d.Vec3, from, to math3d.Vec3) bool {
	t.Helper()
	var g navbake3d.Geometry
	var pos []math3d.Vec3
	for _, tr := range tris {
		pos = append(pos, tr[0], tr[1], tr[2])
	}
	g.AddMesh(pos, nil, math3d.Mat4Identity(), 1)
	file, err := navbake3d.Bake(&g, navbake3d.Settings{CellSize: 0.1, CellHeight: 0.05}, []navbake3d.AgentType{{Name: "agent", Radius: 0.4, Height: 1.8, MaxSlope: 45, MaxClimb: 0.4}})
	if err != nil {
		t.Fatalf("bake: %v", err)
	}
	m, ok := file.Mesh("agent")
	if !ok || len(m.Polygons) == 0 {
		t.Fatal("bake made no navigation mesh")
	}
	_, found := m.NavMesh().FindPath(from, to)
	return found
}

func TestNavcollideCLILevel(t *testing.T) {
	path := writeNavcollideLevel(t)
	dir := filepath.Dir(path)
	out := filepath.Join(dir, "level.collision.glb")
	res := runNavcollide(t, path, "-agent-radius", "0.4", "-agent-height", "1.8", "-max-step", "0.4", "-drop-smaller-than", "0.3", "-max-error", "0.05", "-close-gaps", "-o", out, "-write-scene")

	skipped := map[string]string{}
	for _, s := range res.Skipped {
		skipped[s.Object] = s.Reason
	}
	if skipped["barrel"] != "dynamic body" || skipped["fan"] != "animated (rotate)" || skipped["zone"] != "trigger" || len(skipped) != 3 {
		t.Errorf("skipped %v", skipped)
	}
	if res.PiecesDropped != 4 {
		t.Errorf("dropped %d pieces, want the 3 small crates and the ball", res.PiecesDropped)
	}
	if res.TrianglesAfter*4 > res.TrianglesBefore {
		t.Errorf("%d -> %d triangles, want at least 4x fewer", res.TrianglesBefore, res.TrianglesAfter)
	}
	if res.GapArea < 0.5*10*0.8 || res.GapArea > 0.9*10 {
		t.Errorf("bridged %.2f m2 for a 0.5 x 10 m gap", res.GapArea)
	}
	if d := math.Abs(res.WalkableAreaAfter-res.WalkableAreaBefore) / res.WalkableAreaBefore; d > 0.05 {
		t.Errorf("walkable area %.2f -> %.2f m2 (%.1f%%)", res.WalkableAreaBefore, res.WalkableAreaAfter, d*100)
	}

	tris := navcollideTris(t, out)
	if len(tris) != res.TrianglesAfter {
		t.Fatalf("model has %d triangles, report %d", len(tris), res.TrianglesAfter)
	}
	// The gap is bridged at floor height.
	for _, z := range []float32{-4, 0, 4} {
		if !hasSurface(surfacesAt(tris, 0.25, z), 0, 0.05) {
			t.Errorf("no floor over the gap at z %v: %v", z, surfacesAt(tris, 0.25, z))
		}
	}
	// The clutter is gone; the big crate stays.
	for _, c := range [][2]float32{{-3, 2}, {-5, -1}, {-8, 3}, {-2, -3}} {
		for _, h := range surfacesAt(tris, c[0], c[1]) {
			if h > 0.05 {
				t.Errorf("clutter left at %v: surface at %v", c, h)
			}
		}
	}
	if !hasSurface(surfacesAt(tris, -6, -3), 1, 0.05) {
		t.Errorf("the 1 m crate lost its top")
	}
	// Each step keeps its tread within -max-error, so no rise exceeds -max-step.
	prev := float32(0)
	for i, x := range []float32{3.2, 3.6, 4.0, 4.4, 6.1} {
		want := 0.2 * float32(i+1)
		if !hasSurface(surfacesAt(tris, x, 0.5), want, 0.05) {
			t.Fatalf("step %d: no tread at %v: %v", i+1, want, surfacesAt(tris, x, 0.5))
		}
		if want-prev > 0.4 {
			t.Fatalf("step %d rises %v", i+1, want-prev)
		}
		prev = want
	}

	// navbake3d bakes the result, and an agent walks from floor a across the bridged gap and up the stairs.
	if !bakePath(t, tris, math3d.Vec3{X: -8, Z: 0}, math3d.Vec3{X: 7, Y: 1, Z: 0}) {
		t.Error("no path from floor a to the landing")
	}

	// The scene declares the collider and NSGo Game builds it.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"id: navcollide", authormeshdecimate.NavCollideGroup, "model: level.collision.glb", "shape: trimesh", "kind: static"} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("scene lacks %q:\n%s", want, raw)
		}
	}
	if res.Object != "navcollide" || res.Scene != path {
		t.Errorf("object %q scene %q", res.Object, res.Scene)
	}
	sc, ds, err := sceneclothedit1.Load(path, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("load: %v %v", err, ds)
	}
	phys, err := scenemodel.BuildPhysics(sc.Built, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if tm := phys.TriMeshes["navcollide"]; tm == nil || len(tm.Triangles) != res.TrianglesAfter {
		t.Fatalf("trimesh collider %+v", tm)
	}

	// A second run leaves its own object out, writes the same model and replaces the object in place.
	glb, _ := os.ReadFile(out)
	again := runNavcollide(t, path, "-close-gaps", "-o", out, "-write-scene")
	againSkipped := map[string]string{}
	for _, s := range again.Skipped {
		againSkipped[s.Object] = s.Reason
	}
	if again.TrianglesBefore != res.TrianglesBefore || againSkipped["navcollide"] != "navcollide output" {
		t.Errorf("second run gathered %d triangles, first %d; skipped %v", again.TrianglesBefore, res.TrianglesBefore, again.Skipped)
	}
	glb2, _ := os.ReadFile(out)
	raw2, _ := os.ReadFile(path)
	if !bytes.Equal(glb, glb2) {
		t.Error("second run wrote a different model")
	}
	if !bytes.Equal(raw, raw2) {
		t.Errorf("second run changed the scene:\n%s", raw2)
	}
}

func TestNavcollideCLIGapStaysOpen(t *testing.T) {
	path := writeNavcollideLevel(t)
	out := filepath.Join(filepath.Dir(path), "open.glb")
	res := runNavcollide(t, path, "-o", out)
	if res.GapArea != 0 || res.Scene != "" {
		t.Fatalf("gap area %v, scene %q", res.GapArea, res.Scene)
	}
	tris := navcollideTris(t, out)
	if hasSurface(surfacesAt(tris, 0.25, 0), 0, 0.05) {
		t.Fatal("the gap was bridged without -close-gaps")
	}
	if bakePath(t, tris, math3d.Vec3{X: -8, Z: 0}, math3d.Vec3{X: 7, Y: 1, Z: 0}) {
		t.Error("an agent crossed the 0.5 m gap")
	}
}

func TestNavcollideCLIUsage(t *testing.T) {
	path := writeNavcollideLevel(t)
	for _, args := range [][]string{
		{path, "-agent-radius", "0"},
		{path, "-max-error", "-1"},
		{path, "-max-slope", "90"},
		{path, "-o", "x.obj"},
		{filepath.Join(filepath.Dir(path), "floor_a.glb"), "-write-scene"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"navcollide"}, args...), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage; %s", args, code, stderr.String())
		}
	}
}
