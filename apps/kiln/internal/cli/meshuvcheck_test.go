package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func muvcWriteTestGLB(t *testing.T, path string, m render3d.Mesh) {
	t.Helper()
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("panel")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"panel": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "panel",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func muvcCleanQuadMesh() render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 1, Y: 0},
			{X: 1, Y: 1},
			{X: 0, Y: 1},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
}

func TestMeshUVCheckCLIOperations(t *testing.T) {
	dir := t.TempDir()
	cleanPath := filepath.Join(dir, "clean.glb")
	muvcWriteTestGLB(t, cleanPath, muvcCleanQuadMesh())

	// 1. Passing JSON check with all gates enabled.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshuvcheck", cleanPath,
		"-tex-size", "1024",
		"-require-unit-box",
		"-no-overlaps",
		"-no-flipped",
		"-no-degenerate",
		"-min-coverage", "0.9",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshuvcheck json exit=%d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc muvcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshuvcheck" || !doc.Pass || !doc.HasUVs {
		t.Fatalf("unexpected doc status: %+v", doc)
	}
	if doc.Vertices != 4 || doc.Triangles != 2 || doc.OverlappingPairs != 0 || doc.FlippedTriangles != 0 {
		t.Fatalf("unexpected counts: %+v", doc)
	}
	if math.Abs(doc.TexelDensityAvg-1024.0) > 1e-2 {
		t.Fatalf("TexelDensityAvg = %.4f, want ~1024", doc.TexelDensityAvg)
	}

	// 2. Human-readable plain text output.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshuvcheck", cleanPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshuvcheck plain exit=%d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "PASS") || !strings.Contains(out, "Texel density") {
		t.Fatalf("unexpected plain output:\n%s", out)
	}

	// 3. Failing gate with -json prints full report and exits ExitFailed.
	badMesh := muvcCleanQuadMesh()
	badMesh.UVs[1] = math3d.Vec2{X: 1.5, Y: 0.5}
	badPath := filepath.Join(dir, "bad.glb")
	muvcWriteTestGLB(t, badPath, badMesh)

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshuvcheck", "-require-unit-box", "-json", badPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("meshuvcheck failing gate exit=%d, want %d (stderr=%s)", code, ExitFailed, stderr.String())
	}
	var failDoc muvcResult
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal fail json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Pass || failDoc.OutOfUnitBoxVerts < 1 || len(failDoc.Violations) == 0 {
		t.Fatalf("unexpected failing doc: %+v", failDoc)
	}

	// 4. Usage error cases.
	for _, args := range [][]string{
		{"meshuvcheck"},
		{"meshuvcheck", "-uv-channel", "2", cleanPath},
		{"meshuvcheck", "-tex-size", "8", cleanPath},
		{"meshuvcheck", "-min-coverage", "1.5", cleanPath},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit=%d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}

// TestMeshUVCheckCLIOutputUnchanged pins the text and JSON output without lightmap flags to what kiln printed before -lightmap-res existed.
func TestMeshUVCheckCLIOutputUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "quad.glb")
	muvcWriteTestGLB(t, path, muvcCleanQuadMesh())
	const wantText = `meshuvcheck: PASS — quad.glb (uv0, 4 verts, 2 tris, hasUVs=true)
  UV bounds:               min=[0 0]           max=[1 1]     outOfUnitBox=0
  Quality:                 flipped=0           degenerate=0  overlaps=0
  Coverage:                totalUVArea=1.0000  coverage=1.0000
  Texel density (1024px):  min=1024.00         max=1024.00  avg=1024.00  ratio=1.000
`
	const wantJSON = `{
  "version": 1,
  "command": "meshuvcheck",
  "ok": true,
  "diagnostics": [],
  "input": "quad.glb",
  "uvChannel": 0,
  "textureSize": 1024,
  "hasUVs": true,
  "vertices": 4,
  "triangles": 2,
  "uvMin": [
    0,
    0
  ],
  "uvMax": [
    1,
    1
  ],
  "outOfUnitBoxVerts": 0,
  "flippedTriangles": 0,
  "degenerateUVTris": 0,
  "overlappingPairs": 0,
  "totalUVArea": 1,
  "coverage": 1,
  "texelDensityMin": 1024,
  "texelDensityMax": 1024,
  "texelDensityAvg": 1024,
  "texelDensityRatio": 1,
  "pass": true
}
`
	for _, tc := range []struct {
		args []string
		want string
	}{{nil, wantText}, {[]string{"-json"}, wantJSON}} {
		var stdout, stderr bytes.Buffer
		if code := Run(append(append([]string{"meshuvcheck"}, tc.args...), path), nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("%v: exit %d: %s", tc.args, code, stderr.String())
		}
		// The JSON report escapes the backslashes of a Windows path, so the path is replaced in that form too.
		quoted, err := json.Marshal(path)
		if err != nil {
			t.Fatal(err)
		}
		got := strings.ReplaceAll(stdout.String(), path, "quad.glb")
		got = strings.ReplaceAll(got, string(quoted[1:len(quoted)-1]), "quad.glb")
		if got != tc.want {
			t.Errorf("%v output changed:\n%s\nwant\n%s", tc.args, got, tc.want)
		}
	}
}

// muvcTwoChartMesh has two UV2 charts one texel apart at 64 px.
func muvcTwoChartMesh() render3d.Mesh {
	m := render3d.Mesh{}
	for i, u := range [][2]float32{{8.0 / 64, 24.0 / 64}, {25.0 / 64, 40.0 / 64}} {
		base := uint32(len(m.Positions))
		z := float32(i)
		m.Positions = append(m.Positions, math3d.Vec3{Z: z}, math3d.Vec3{X: 1, Z: z}, math3d.Vec3{X: 1, Y: 1, Z: z}, math3d.Vec3{Y: 1, Z: z})
		m.Normals = append(m.Normals, math3d.Vec3{Z: 1}, math3d.Vec3{Z: 1}, math3d.Vec3{Z: 1}, math3d.Vec3{Z: 1})
		m.UVs = append(m.UVs, math3d.Vec2{}, math3d.Vec2{X: 1}, math3d.Vec2{X: 1, Y: 1}, math3d.Vec2{Y: 1})
		v0, v1 := float32(8.0/64), float32(24.0/64)
		m.UV2s = append(m.UV2s, math3d.Vec2{X: u[0], Y: v0}, math3d.Vec2{X: u[1], Y: v0}, math3d.Vec2{X: u[1], Y: v1}, math3d.Vec2{X: u[0], Y: v1})
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func TestMeshUVCheckCLILightmap(t *testing.T) {
	path := filepath.Join(t.TempDir(), "two.glb")
	muvcWriteTestGLB(t, path, muvcTwoChartMesh())

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshuvcheck", "-lightmap-res", "64", "-json", path}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("1 px gutter at 64: exit %d, want %d: %s", code, ExitFailed, stderr.String())
	}
	var doc muvcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.UVChannel != 1 || doc.LightmapRes != 64 || doc.MinGutterPx != 2 || len(doc.Lightmap) != 1 {
		t.Fatalf("lightmap doc = %+v", doc)
	}
	lm := doc.Lightmap[0]
	if lm.Mesh != "panel" || lm.Charts != 2 || lm.WorstGutterPx == nil || *lm.WorstGutterPx != 0 || lm.MinResolution != 256 || lm.Pass {
		t.Fatalf("lightmap report = %+v", lm)
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshuvcheck", "-lightmap-res", "256", path}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("4 px gutter at 256: exit %d: %s%s", code, stdout.String(), stderr.String())
	}
	if want := "panel:  charts=2  worstGutter=2px  overlaps=0  small=0  outside=0  unsnapped=0  minRes=256px"; !strings.Contains(stdout.String(), want) {
		t.Errorf("text output lacks %q:\n%s", want, stdout.String())
	}

	for _, args := range [][]string{
		{"meshuvcheck", "-lightmap-res", "4", path},
		{"meshuvcheck", "-lightmap-res", "8192", path},
		{"meshuvcheck", "-min-gutter-px", "3", path},
		{"meshuvcheck", "-require-texel-snap", path},
		{"meshuvcheck", "-lightmap-res", "64", "-min-gutter-px", "-1", path},
	} {
		stdout.Reset()
		stderr.Reset()
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("%v: exit %d, want %d", args, code, ExitUsage)
		}
	}
}

func TestCheckLightmapGate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "two.glb")
	muvcWriteTestGLB(t, path, muvcTwoChartMesh())
	codes := func(args ...string) ([]string, int) {
		var stdout, stderr bytes.Buffer
		code := Run(append([]string{"check", "-json"}, args...), nil, &stdout, &stderr)
		var doc struct {
			Diagnostics []struct{ Code, Severity string }
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("%v: %v\n%s%s", args, err, stdout.String(), stderr.String())
		}
		var out []string
		for _, d := range doc.Diagnostics {
			if strings.HasPrefix(d.Code, "lightmap-uv-") {
				out = append(out, d.Severity+" "+d.Code)
			}
		}
		return out, code
	}
	if got, _ := codes(path); len(got) != 0 {
		t.Errorf("gate off by default, got %v", got)
	}
	if got, code := codes("-lightmap-res", "64", path); code != ExitFailed || strings.Join(got, ",") != "error lightmap-uv-gutter" {
		t.Errorf("-lightmap-res 64 = %v exit %d", got, code)
	}
	if got, _ := codes("-lightmap-res", "256", path); len(got) != 0 {
		t.Errorf("-lightmap-res 256 = %v", got)
	}
	if got, _ := codes("-lightmap-res", "256", "-min-gutter-px", "3", path); strings.Join(got, ",") != "error lightmap-uv-gutter" {
		t.Errorf("-lightmap-res 256 -min-gutter-px 3 = %v", got)
	}

	// A scene checks only the objects kiln bake lightmaps, and a missing TEXCOORD_1 there is a warning since the bake unwraps one.
	scenePath := filepath.Join(filepath.Dir(path), "room.scene.yaml")
	writeTestFile(t, scenePath, `version: 4
name: Room
layers:
  - name: main
    objects:
      - id: baked
        model: two.glb
        lightmap:
          static: true
      - id: moving
        model: two.glb
        "x": 3
      - id: floor
        mesh: plane
        lightmap:
          static: true
`)
	if got, code := codes("-lightmap-res", "64", scenePath); code != ExitFailed || strings.Join(got, ",") != "error lightmap-uv-gutter,warning lightmap-uv-missing" {
		t.Errorf("scene -lightmap-res 64 = %v exit %d", got, code)
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"check", "-min-gutter-px", "3", path}, nil, &stdout, &stderr); code != ExitUsage {
		t.Errorf("-min-gutter-px without -lightmap-res: exit %d, want %d", code, ExitUsage)
	}
}
