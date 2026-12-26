package cmdw

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshweld"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func mwldWriteSmoothBoxGLB(t *testing.T, path string) {
	t.Helper()
	corners := [8]math3d.Vec3{
		{X: -0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: -0.5, Z: -0.5},
		{X: 0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: 0.5, Z: -0.5},
		{X: -0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: -0.5, Z: 0.5},
		{X: 0.5, Y: 0.5, Z: 0.5},
		{X: -0.5, Y: 0.5, Z: 0.5},
	}
	invSqrt3 := float32(1.0 / math.Sqrt(3))
	tris := [12][3]int{
		{4, 5, 6}, {4, 6, 7},
		{1, 0, 3}, {1, 3, 2},
		{5, 1, 2}, {5, 2, 6},
		{0, 4, 7}, {0, 7, 3},
		{7, 6, 2}, {7, 2, 3},
		{0, 1, 5}, {0, 5, 4},
	}
	var m render3d.Mesh
	for _, tri := range tris {
		for _, ci := range tri {
			p := corners[ci]
			m.Positions = append(m.Positions, p)
			m.Normals = append(m.Normals, math3d.Vec3{X: p.X * 2 * invSqrt3, Y: p.Y * 2 * invSqrt3, Z: p.Z * 2 * invSqrt3})
			m.UVs = append(m.UVs, math3d.Vec2{X: p.X + 0.5, Y: p.Y + 0.5})
			m.Indices = append(m.Indices, uint32(len(m.Positions)-1))
		}
	}
	mwldExportMeshGLB(t, path, m)
}

func mwldWriteHardBoxGLB(t *testing.T, path string) {
	t.Helper()
	type face struct {
		n  math3d.Vec3
		p  [4]math3d.Vec3
		uv [4]math3d.Vec2
	}
	h := float32(0.5)
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: h}, {X: h, Y: -h, Z: h}, {X: h, Y: h, Z: h}, {X: -h, Y: h, Z: h}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: -h}, {X: -h, Y: h, Z: -h}, {X: h, Y: h, Z: -h}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: h, Y: -h, Z: h}, {X: h, Y: -h, Z: -h}, {X: h, Y: h, Z: -h}, {X: h, Y: h, Z: h}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: h}, {X: -h, Y: h, Z: h}, {X: -h, Y: h, Z: -h}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -h, Y: h, Z: h}, {X: h, Y: h, Z: h}, {X: h, Y: h, Z: -h}, {X: -h, Y: h, Z: -h}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: h, Y: -h, Z: -h}, {X: h, Y: -h, Z: h}, {X: -h, Y: -h, Z: h}}, [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}},
	}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, f.uv[i])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	mwldExportMeshGLB(t, path, m)
}

func mwldExportMeshGLB(t *testing.T, path string, m render3d.Mesh) {
	t.Helper()
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("box")
	n.SetParent(root, false)
	mat := scenemodel.Material{Name: "default", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "box",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material:   mat,
				Mesh:       m,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glbBytes, 0o644); err != nil {
		t.Fatalf("write test GLB: %v", err)
	}
}

func TestWeldCLI(t *testing.T) {
	dir := t.TempDir()
	smoothIn := filepath.Join(dir, "smooth.glb")
	hardIn := filepath.Join(dir, "hard.glb")
	mwldWriteSmoothBoxGLB(t, smoothIn)
	mwldWriteHardBoxGLB(t, hardIn)

	// 1. Smooth 36-vertex box -> welded to 8 vertices with -json.
	{
		outPath := filepath.Join(dir, "smooth_out.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"weld", smoothIn, "-o", outPath, "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("weld smooth failed (code=%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var res struct {
			OK      bool   `json:"ok"`
			Command string `json:"command"`
			authormeshweld.WeldReport
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal json: %v\nstdout=%s", err, stdout.String())
		}
		if !res.OK || res.Command != "weld" {
			t.Fatalf("unexpected envelope: %+v", res)
		}
		if res.VerticesBefore != 36 || res.VerticesAfter != 8 || res.VerticesMerged != 28 {
			t.Fatalf("unexpected smooth weld counts: %+v", res.WeldReport)
		}
		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read output: %v", err)
		}
		doc, err := gltf.Load(raw, nil)
		if err != nil {
			t.Fatalf("gltf.Load: %v", err)
		}
		if got := len(doc.Meshes[0].Primitives[0].Positions); got != 8 {
			t.Fatalf("loaded POSITION count = %d, want 8", got)
		}
	}

	// 2. Hard 24-vertex box with -normal-angle 180 -ignore-uv -recalc-normals -> 8 vertices.
	{
		outPath := filepath.Join(dir, "hard_merged.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"weld", hardIn, "-normal-angle", "180", "-ignore-uv", "-recalc-normals", "-o", outPath}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("weld hard failed (code=%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		if !strings.Contains(stdout.String(), "verts 24->8") {
			t.Fatalf("unexpected stdout: %s", stdout.String())
		}
	}

	// 2b. Connected mode only merges along edges, so the hard box's split corners, which no edge joins, stay apart.
	{
		var stdout, stderr bytes.Buffer
		code := Run([]string{"weld", hardIn, "-mode", "connected", "-normal-angle", "180", "-ignore-uv", "-o", filepath.Join(dir, "hard_connected.glb")}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK || !strings.Contains(stdout.String(), "verts 24->24") {
			t.Fatalf("weld -mode connected (code=%d): stdout=%s stderr=%s", code, stdout.String(), stderr.String())
		}
		stdout.Reset()
		if code := Run([]string{"weld", hardIn, "-mode", "loose", "-o", filepath.Join(dir, "x.glb")}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("-mode loose exit code = %d, want %d", code, ExitUsage)
		}
	}

	// 3. Usage errors: missing -o and invalid -weld-tol.
	{
		var stdout, stderr bytes.Buffer
		code := Run([]string{"weld", smoothIn}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("missing -o exit code = %d, want %d", code, ExitUsage)
		}
	}
	{
		var stdout, stderr bytes.Buffer
		code := Run([]string{"weld", smoothIn, "-o", filepath.Join(dir, "x.glb"), "-weld-tol", "0"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("dist=0 exit code = %d, want %d", code, ExitUsage)
		}
	}
}

// TestWeldCLIKeepDegenerates welds a whole box into one point: -keep-degenerates keeps every collapsed triangle where the default drops them.
func TestWeldCLIKeepDegenerates(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "sliver.glb")
	// A unit triangle beside a sliver 1 mm across, which a 1 cm weld collapses to one point.
	var m render3d.Mesh
	for _, p := range []math3d.Vec3{{}, {X: 1}, {Y: 1}, {X: 2}, {X: 2.001}, {X: 2, Y: 0.001}} {
		m.Positions = append(m.Positions, p)
		m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
		m.UVs = append(m.UVs, math3d.Vec2{X: p.X / 3, Y: p.Y})
	}
	m.Indices = []uint32{0, 1, 2, 3, 4, 5}
	mwldExportMeshGLB(t, in, m)
	for _, keep := range []bool{false, true} {
		args := []string{"weld", in, "-weld-tol", "0.01", "-normal-angle", "180", "-ignore-uv", "-recalc-tangents=false", "-o", filepath.Join(dir, "out.glb"), "-json"}
		if keep {
			args = append(args, "-keep-degenerates")
		}
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitOK {
			t.Fatalf("%v exit=%d stderr=%s", args, code, stderr.String())
		}
		var rep authormeshweld.WeldReport
		if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
			t.Fatal(err)
		}
		if keep && (rep.DegeneratesRemoved != 0 || rep.TrianglesAfter != rep.TrianglesBefore) {
			t.Fatalf("-keep-degenerates: %+v", rep)
		}
		if !keep && (rep.DegeneratesRemoved != 1 || rep.TrianglesAfter != 1) {
			t.Fatalf("default weld: %+v", rep)
		}
	}
}
