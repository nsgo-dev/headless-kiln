package meshde

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mdcmWriteTestSphereGLB(t *testing.T, path string) {
	t.Helper()
	built := mdcmTestCube()
	if _, err := authormeshdecimate.SubdivBuilt(built, authormeshdecimate.SubdivOptions{Scheme: authormeshdecimate.SubdivLoop, Levels: 2, CreaseAngleDeg: 180}); err != nil {
		t.Fatalf("subdivide test cube: %v", err)
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func TestMeshDecimateCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	outLOD1 := filepath.Join(dir, "sphere-lod1.glb")
	mdcmWriteTestSphereGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshdecimate", inPath,
		"-ratio", "0.5",
		"-pin-boundaries",
		"-recalc-normals",
		"-json",
		"-o", outLOD1,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdecimate ratio exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdcmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshdecimate" || doc.Output != outLOD1 ||
		doc.PrimitivesProcessed != 1 || doc.TrianglesBefore != 192 ||
		doc.TrianglesAfter > 96 || doc.TrianglesAfter < 1 ||
		doc.EdgesCollapsed <= 0 || doc.ReductionRatio <= 0 || doc.ReductionRatio > 0.5+1e-9 {
		t.Fatalf("unexpected json report: %+v", doc)
	}

	// Verify output GLB parses cleanly and preserves materials.
	outBytes, err := os.ReadFile(outLOD1)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	parsed, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load output glb: %v", err)
	}
	if len(parsed.Meshes) != 1 || len(parsed.Materials) != 1 {
		t.Fatalf("expected 1 mesh and 1 material, got meshes=%d materials=%d", len(parsed.Meshes), len(parsed.Materials))
	}

	// Plain-text mode with explicit -target-tris.
	outLOD2 := filepath.Join(dir, "sphere-lod2.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshdecimate", inPath,
		"-target-tris", "40",
		"-o", outLOD2,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdecimate target-tris exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLOD2) || !strings.Contains(stdout.String(), "tris=192->") || !strings.Contains(stdout.String(), "collapsed=") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestMeshDecimateCLICollapseOptions(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	mdcmWriteTestSphereGLB(t, inPath)
	out := filepath.Join(dir, "out.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshdecimate", inPath, "-ratio", "0.4", "-symmetry", "x", "-vgroup", "color:r", "-vgroup-factor", "3", "-invert-vgroup", "-attr-weight", "1", "-json", "-o", out}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc mdcmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.OK || doc.TrianglesAfter >= doc.TrianglesBefore || doc.LockedVertices == 0 {
		t.Fatalf("unexpected report: %+v", doc)
	}
}

func TestMeshDecimateCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	outPath := filepath.Join(dir, "out.glb")
	mdcmWriteTestSphereGLB(t, inPath)

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no_args", []string{"meshdecimate"}, ExitUsage},
		{"missing_output", []string{"meshdecimate", inPath}, ExitUsage},
		{"ratio_too_low", []string{"meshdecimate", inPath, "-ratio", "0.001", "-o", outPath}, ExitUsage},
		{"ratio_too_high", []string{"meshdecimate", inPath, "-ratio", "1.5", "-o", outPath}, ExitUsage},
		{"negative_target_tris", []string{"meshdecimate", inPath, "-target-tris", "-10", "-o", outPath}, ExitUsage},
		{"negative_max_error", []string{"meshdecimate", inPath, "-max-error", "-0.5", "-o", outPath}, ExitUsage},
		{"bad_symmetry", []string{"meshdecimate", inPath, "-symmetry", "w", "-o", outPath}, ExitUsage},
		{"bad_vgroup", []string{"meshdecimate", inPath, "-vgroup", "bone:spine", "-o", outPath}, ExitUsage},
		{"bad_vgroup_color", []string{"meshdecimate", inPath, "-vgroup", "color:q", "-o", outPath}, ExitUsage},
		{"factor_without_vgroup", []string{"meshdecimate", inPath, "-vgroup-factor", "2", "-o", outPath}, ExitUsage},
		{"invert_without_vgroup", []string{"meshdecimate", inPath, "-invert-vgroup", "-o", outPath}, ExitUsage},
		{"factor_out_of_range", []string{"meshdecimate", inPath, "-vgroup", "color:r", "-vgroup-factor", "2000", "-o", outPath}, ExitUsage},
		{"negative_attr_weight", []string{"meshdecimate", inPath, "-attr-weight", "-1", "-o", outPath}, ExitUsage},
		{"allow_seams_without_attr", []string{"meshdecimate", inPath, "-allow-seams", "-o", outPath}, ExitUsage},
		{"missing_joint", []string{"meshdecimate", inPath, "-vgroup", "joint:nope", "-o", outPath}, ExitFailed},
		{"missing_input", []string{"meshdecimate", filepath.Join(dir, "nope.glb"), "-o", outPath}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != tc.want {
				t.Fatalf("args=%v: got exit %d, want %d (stderr=%s)", tc.args, code, tc.want, stderr.String())
			}
		})
	}
}

// mdcmTestCube is a unit cube of 24 vertices with hard-edge normals and per-face UVs.
func mdcmTestCube() *scenemodel.Built {
	type faceDef struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []faceDef{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: 0.5}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 0.5, Y: -0.5, Z: -0.5}, {X: -0.5, Y: -0.5, Z: -0.5}, {X: -0.5, Y: 0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: -0.5}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: 0.5}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -0.5, Y: -0.5, Z: -0.5}, {X: -0.5, Y: -0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: -0.5}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -0.5, Y: 0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: -0.5}, {X: -0.5, Y: 0.5, Z: -0.5}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: -0.5, Z: 0.5}, {X: -0.5, Y: -0.5, Z: 0.5}}},
	}
	uvQuad := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	uvs := make([]math3d.Vec2, 0, 24)
	indices := make([]uint32, 0, 36)
	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.verts[i])
			normals = append(normals, f.n)
			uvs = append(uvs, uvQuad[i])
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("box")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "box",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "box_mat",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.5, Z: 0.3, W: 1},
							Roughness: 0.4,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
	return built
}

// TestMeshDecimateWarnsOfMissedTarget decimates an open sheet whose locked border holds more triangles than asked for, and the same sheet with the border free.
func TestMeshDecimateWarnsOfMissedTarget(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "sheet.glb")
	const n = 12
	var m render3d.Mesh
	for y := range n + 1 {
		for x := range n + 1 {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Z: float32(y)})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			if x < n && y < n {
				i := uint32(y*(n+1) + x)
				m.Indices = append(m.Indices, i, i+n+1, i+1, i+1, i+n+1, i+n+2)
			}
		}
	}
	root, node := scene3d.NewNode("root"), scene3d.NewNode("sheet")
	root.AddChild(node)
	glb, _, err := sceneexportglb.ExportGLB(&scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"sheet": node}, Drawables: []*scenemodel.Drawable{{Object: "sheet", Node: node, Parts: []scenemodel.Part{{Mesh: m}}}}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(in, glb, 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		flags []string
		warn  bool
	}{
		{[]string{"-target-tris", "10"}, true},
		{[]string{"-ratio", "0.05"}, true},
		{[]string{"-target-tris", "10", "-pin-boundaries=false"}, false},
		{[]string{"-target-tris", "200"}, false},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(append([]string{"meshdecimate", in, "-o", filepath.Join(dir, "out.glb"), "-json"}, tc.flags...), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%v: exit %d %s", tc.flags, code, stderr.String())
		}
		var doc mdcmResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatal(err)
		}
		warned := len(doc.Diagnostics) == 1 && doc.Diagnostics[0].Code == diag.CodeLODTargetMissed && strings.Contains(doc.Diagnostics[0].Fix, "-pin-boundaries=false")
		if warned != tc.warn {
			t.Errorf("%v: %d triangles, diagnostics %+v; want a warning: %v", tc.flags, doc.TrianglesAfter, doc.Diagnostics, tc.warn)
		}
	}
}
