package clitests10

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestStackCLIGLBAndJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quad.glb")
	stackPath := filepath.Join(dir, "pipe.modifiers.yaml")
	outGLB := filepath.Join(dir, "out.glb")
	outOBJ := filepath.Join(dir, "out.obj")
	outSTL := filepath.Join(dir, "out.stl")

	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0.2, Y: 0, Z: 0},
			{X: 0.2, Y: 0, Z: 1},
			{X: 1.2, Y: 0, Z: 1},
			{X: 1.2, Y: 0, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	clitest3.WriteTestGLB(t, inPath, "quad", mesh, nil)

	stackYAML := `
vertexGroups:
  upper:
    type: height
    minY: 0.4
    maxY: 1.0
modifiers:
  - type: weld
    distance: 0.001
  - type: mirror
    axis: x
  - type: solidify
    thickness: 0.2
    offset: 0
  - type: displace
    kind: fbm
    strength: 0.05
    scale: 2.0
    mask: upper
  - type: smooth
    iterations: 2
    enabled: false
  - type: array
    count: 2
    offset: [3.0, 0, 0]
  - type: weighted_normal
    mode: area-angle
`
	if err := os.WriteFile(stackPath, []byte(stackYAML), 0o644); err != nil {
		t.Fatalf("write stack yaml: %v", err)
	}

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"stack", inPath, "-stack", stackPath, "-o", outGLB, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("stack exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var res clitintmask.StackResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !res.OK || res.Command != "stack" || res.Format != "glb" || res.Bytes == 0 {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(res.Steps) != 7 {
		t.Fatalf("steps len = %d, want 7", len(res.Steps))
	}
	if res.Steps[3].Mask != "upper" || !res.Steps[3].Enabled {
		t.Fatalf("step 3 = %+v, want enabled with mask=upper", res.Steps[3])
	}
	if res.Steps[4].Enabled {
		t.Fatalf("step 4 should be disabled: %+v", res.Steps[4])
	}
	if res.Steps[5].Triangles != res.Steps[4].Triangles*2 {
		t.Fatalf("array step 5 triangles = %d, want %d", res.Steps[5].Triangles, res.Steps[4].Triangles*2)
	}

	// Reload exported GLB.
	reloaded, ds, err := climesh.LoadMeshInput(outGLB)
	if err != nil || (len(ds) > 0 && reloaded == nil) {
		t.Fatalf("reload output glb: %v", err)
	}
	if gotV := len(reloaded.Built.Drawables[0].Parts[0].Mesh.Positions); gotV != res.AfterVertices {
		t.Fatalf("reloaded vertices = %d, want %d", gotV, res.AfterVertices)
	}

	// Export to OBJ and STL.
	for _, outPath := range []string{outOBJ, outSTL} {
		stdout.Reset()
		stderr.Reset()
		if code := cliassetgraph.Run([]string{"stack", inPath, "-stack", stackPath, "-o", outPath}, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("stack %s exit=%d stderr=%s", outPath, code, stderr.String())
		}
		info, err := os.Stat(outPath)
		if err != nil || info.Size() == 0 {
			t.Fatalf("expected non-empty output %s: err=%v", outPath, err)
		}
	}
}

func TestStackCLIValidationErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	clitest3.WriteTestGLB(t, inPath, "box", render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
		Indices:   []uint32{0, 1, 2},
	}, nil)

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"stack", inPath}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Fatalf("missing -stack: exit=%d, want %d", code, clicore.ExitUsage)
	}

	badStack := filepath.Join(dir, "bad.modifiers.yaml")
	if err := os.WriteFile(badStack, []byte("modifiers:\n  - type: smooth\n    mask: nope\n"), 0o644); err != nil {
		t.Fatalf("write bad stack: %v", err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"stack", inPath, "-stack", badStack, "-json"}, nil, &stdout, &stderr); code != clicore.ExitFailed {
		t.Fatalf("bad stack: exit=%d, want %d", code, clicore.ExitFailed)
	}
	var res clicore.JSONResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil || res.OK {
		t.Fatalf("expected JSON failure envelope, got err=%v body=%s", err, stdout.String())
	}
}

// TestStackEngineStepsMatchCommands runs each engine step alone and checks that kiln stack writes the same .glb bytes as its standalone command with the same parameters.
func TestStackEngineStepsMatchCommands(t *testing.T) {
	dir := t.TempDir()
	cube := filepath.Join(dir, "cube.glb")
	cutter := filepath.Join(dir, "cutter.glb")
	ground := filepath.Join(dir, "ground.glb")
	clitest3.WriteTestGLB(t, cube, "cube", clitest1.MakeCLISharpCube(1), nil)
	clitest3.WriteTestGLB(t, cutter, "cutter", clitest1.MakeCLISharpCube(0.6), nil)
	// A cube with tangents, which the engines regenerate themselves.
	tcube := filepath.Join(dir, "tcube.glb")
	tm := clitest1.MakeCLISharpCube(1)
	if err := scenemesh.GltfTangents(&tm); err != nil {
		t.Fatal(err)
	}
	clitest3.WriteTestGLB(t, tcube, "tcube", tm, nil)
	clitest3.WriteTestGLB(t, ground, "ground", render3d.Mesh{
		Positions: []math3d.Vec3{{X: -2, Z: -2}, {X: -2, Z: 2}, {X: 2, Z: 2}, {X: 2, Z: -2}},
		Normals:   []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}, nil)

	for _, tc := range []struct {
		name  string
		cmd   []string
		input string
		step  string
	}{
		{"boolean", []string{"boolean", cube, cutter, "-op", "difference", "-offset", "0.4,0.4,0.4", "-cut-color", "#cc3322"}, cube,
			"type: boolean\n    boolean: {cutter: cutter.glb, op: difference, offset: [0.4, 0.4, 0.4], cutColor: '#cc3322'}"},
		{"boolean-defaults", []string{"boolean", cube, cutter}, cube, "type: boolean\n    boolean: {cutter: cutter.glb}"},
		{"bevel", []string{"bevel", cube, "-width", "0.05", "-segments", "3"}, cube, "type: bevel\n    bevel: {width: 0.05, segments: 3}"},
		{"bevel-defaults", []string{"bevel", cube}, cube, "type: bevel"},
		{"bevel-tangents", []string{"bevel", tcube, "-segments", "2"}, tcube, "type: bevel\n    bevel: {segments: 2}"},
		{"catmull_clark-tangents", []string{"subdiv", tcube, "-scheme", "catmull"}, tcube, "type: catmull_clark"},
		{"wireframe-tangents", []string{"wire", tcube, "-replace=false"}, tcube, "type: wireframe\n    wireframe: {replace: false}"},
		{"remesh", []string{"remesh", cube, "-resolution", "16", "-smooth", "1"}, cube, "type: remesh\n    remesh: {resolution: 16, smooth: 1}"},
		{"remesh-defaults", []string{"remesh", cube}, cube, "type: remesh"},
		{"remesh-sharp", []string{"remesh", cube, "-mode", "sharp", "-octree-depth", "3", "-octree-scale", "0.7", "-remove-disconnected", "0.5"}, cube,
			"type: remesh\n    remesh: {mode: sharp, octreeDepth: 3, octreeScale: 0.7, removeDisconnected: 0.5}"},
		{"remesh-blocks-defaults", []string{"remesh", cube, "-mode", "blocks"}, cube, "type: remesh\n    remesh: {mode: blocks}"},
		{"wireframe", []string{"wire", cube, "-thickness", "0.02", "-sides", "4", "-replace=false"}, cube, "type: wireframe\n    wireframe: {thickness: 0.02, sides: 4, replace: false}"},
		{"wireframe-defaults", []string{"wire", cube}, cube, "type: wireframe"},
		{"catmull_clark", []string{"subdiv", cube, "-scheme", "catmull", "-levels", "2", "-crease-angle", "60"}, cube, "type: catmull_clark\n    catmullClark: {levels: 2, creaseAngle: 60}"},
		{"catmull_clark-defaults", []string{"subdiv", cube, "-scheme", "catmull"}, cube, "type: catmull_clark"},
		{"scatter", []string{"scatter", ground, "-instance", cutter, "-count", "12", "-seed", "5", "-scale-range", "0.5,1.5", "-include-surface"}, ground,
			"type: scatter\n    scatter: {instances: [cutter.glb], count: 12, seed: 5, scaleRange: [0.5, 1.5], includeSurface: true}"},
		{"scatter-defaults", []string{"scatter", ground, "-instance", cutter}, ground, "type: scatter\n    scatter: {instances: [cutter.glb]}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := filepath.Join(dir, tc.name+"-command.glb")
			got := filepath.Join(dir, tc.name+"-stack.glb")
			stackPath := filepath.Join(dir, tc.name+".modifiers.yaml")
			if err := os.WriteFile(stackPath, []byte("modifiers:\n  - "+tc.step+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			if code := cliassetgraph.Run(append(tc.cmd, "-o", want), nil, &stdout, &stderr); code != clicore.ExitOK {
				t.Fatalf("%v exit=%d stderr=%s stdout=%s", tc.cmd, code, stderr.String(), stdout.String())
			}
			stdout.Reset()
			stderr.Reset()
			if code := cliassetgraph.Run([]string{"stack", tc.input, "-stack", stackPath, "-o", got}, nil, &stdout, &stderr); code != clicore.ExitOK {
				t.Fatalf("stack exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
			}
			wantBytes, err := os.ReadFile(want)
			if err != nil {
				t.Fatal(err)
			}
			gotBytes, err := os.ReadFile(got)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(wantBytes, gotBytes) {
				t.Fatalf("stack wrote %d bytes that differ from the %d bytes kiln %s writes", len(gotBytes), len(wantBytes), tc.cmd[0])
			}
		})
	}
}

// TestStackAttributeAndEngineDeterminism runs a stack that mixes attributes, masks and engine steps twice and checks that it writes the same bytes, and that its JSON reports the attribute.
func TestStackAttributeAndEngineDeterminism(t *testing.T) {
	dir := t.TempDir()
	cube := filepath.Join(dir, "cube.glb")
	clitest3.WriteTestGLB(t, cube, "cube", clitest1.MakeCLISharpCube(1), nil)
	stackPath := filepath.Join(dir, "mix.modifiers.yaml")
	stackYAML := `modifiers:
  - type: catmull_clark
    catmullClark: {levels: 2}
  - type: attribute
    attribute: {name: wear, op: curvature}
  - type: attribute
    attribute: {name: grit, op: noise, scale: 4, seed: 3}
  - type: attribute
    attribute: {name: mix, op: math, math: multiply, a: wear, b: grit}
  - type: displace
    mask: attr:mix
    strength: 0.05
    scale: 3
  - type: bevel
    bevel: {width: 0.01}
`
	if err := os.WriteFile(stackPath, []byte(stackYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	var outs [2][]byte
	for i := range outs {
		out := filepath.Join(dir, "mix.glb")
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"stack", cube, "-stack", stackPath, "-o", out, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("stack exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var res clitintmask.StackResult
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
		}
		if len(res.Steps) != 6 || res.Steps[3].Attribute == nil || res.Steps[3].Attribute.Name != "mix" || res.Steps[4].Mask != "attr:mix" {
			t.Fatalf("steps = %+v", res.Steps)
		}
		var err error
		if outs[i], err = os.ReadFile(out); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(outs[0], outs[1]) {
		t.Fatal("two runs of the same stack wrote different bytes")
	}
}

func TestStackEngineStepValidation(t *testing.T) {
	dir := t.TempDir()
	cube := filepath.Join(dir, "cube.glb")
	clitest3.WriteTestGLB(t, cube, "cube", clitest1.MakeCLISharpCube(1), nil)
	for _, tc := range []struct {
		step, want string
	}{
		{"type: bevel\n    bevel: {segments: 17}", "segments must be between"},
		{"type: remesh\n    remesh: {resolution: 32, voxelSize: 0.1}", "mutually exclusive"},
		{"type: remesh\n    remesh: {mode: isotropic}", "mode must be voxel, blocks, smooth or sharp"},
		{"type: remesh\n    remesh: {mode: smooth, resolution: 32}", "not the voxel mode's fields"},
		{"type: remesh\n    remesh: {octreeDepth: 5}", "need mode blocks, smooth or sharp"},
		{"type: remesh\n    remesh: {mode: sharp, octreeScale: 0}", "octreeScale must be above 0"},
		{"type: wireframe\n    wireframe: {color: red}", "hex colour"},
		{"type: catmull_clark\n    catmullClark: {levels: 9}", "levels must be between"},
		{"type: boolean\n    boolean: {cutter: cutter.glb, op: xor}", "unknown boolean op"},
		{"type: scatter\n    scatter: {instances: [a.glb], count: 3, density: 1}", "mutually exclusive"},
		{"type: boolean\n    boolean: {cutter: missing.glb}", "missing.glb"},
	} {
		stackPath := filepath.Join(dir, "bad.modifiers.yaml")
		if err := os.WriteFile(stackPath, []byte("modifiers:\n  - "+tc.step+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run([]string{"stack", cube, "-stack", stackPath, "-o", filepath.Join(dir, "bad.glb")}, nil, &stdout, &stderr); code != clicore.ExitFailed || !strings.Contains(stderr.String(), tc.want) {
			t.Errorf("%q: exit=%d stderr=%s, want %q", tc.step, code, stderr.String(), tc.want)
		}
	}
}

// TestStackCLIUVWarp runs a uv_warp step through kiln stack and checks the written UVs moved by its offset and scale about its centre.
func TestStackCLIUVWarp(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quad.glb")
	stackPath := filepath.Join(dir, "uv.modifiers.yaml")
	outGLB := filepath.Join(dir, "out.glb")
	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 0, Z: 0}, {X: 0, Z: 1}, {X: 1, Z: 1}, {X: 1, Z: 0}},
		Normals:   []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 0, Y: 1}, {X: 1, Y: 1}, {X: 1, Y: 0}},
		Indices:   []uint32{0, 1, 2, 0, 2, 3},
	}
	clitest3.WriteTestGLB(t, inPath, "quad", mesh, nil)
	if err := os.WriteFile(stackPath, []byte("modifiers:\n  - type: uv_warp\n    uvWarp: {center: [0, 0], offset: [0.25, 0], scale: [2, 1]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"stack", inPath, "-stack", stackPath, "-o", outGLB}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("stack exit=%d stderr=%s", code, stderr.String())
	}
	reloaded, _, err := climesh.LoadMeshInput(outGLB)
	if err != nil {
		t.Fatal(err)
	}
	got := reloaded.Built.Drawables[0].Parts[0].Mesh
	for i, p := range got.Positions {
		for j, q := range mesh.Positions {
			if p.Sub(q).Len() > 1e-6 {
				continue
			}
			// U moves by the offset, then doubles about U = 0; V stays.
			want := math3d.Vec2{X: (mesh.UVs[j].X + 0.25) * 2, Y: mesh.UVs[j].Y}
			if got.UVs[i].Sub(want).Len() > 1e-6 {
				t.Errorf("vertex at %v: uv %v, want %v", p, got.UVs[i], want)
			}
		}
	}
}
