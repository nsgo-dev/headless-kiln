package clitests8

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepreflight"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeBrokenPreflightTestGLB(t *testing.T, path string) {
	t.Helper()
	positions := []math3d.Vec3{
		{X: -0.5, Y: 0, Z: 0.5},
		{X: 0.5, Y: 0, Z: 0.5},
		{X: 0.5, Y: 1, Z: 0.5},
		{X: -0.5, Y: 1, Z: 0.5},
		{X: -0.5, Y: 0, Z: -0.5},
		{X: 0.5, Y: 0, Z: -0.5},
		{X: 0.5, Y: 1, Z: -0.5},
		{X: -0.5, Y: 1, Z: -0.5},
	}
	indices := []uint32{
		0, 1, 2, 0, 2, 3,
		5, 4, 7, 5, 7, 6,
		4, 0, 3, 4, 3, 7,
		1, 5, 6, 1, 6, 2,
		3, 2, 6, 3, 6, 7,
		4, 5, 1, 4, 1, 0,
	}
	normals := make([]math3d.Vec3, len(positions))
	for i, p := range positions {
		normals[i] = math3d.Vec3{X: p.X, Y: p.Y - 0.5, Z: p.Z}.Norm()
	}
	meshNoUV := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		Indices:   indices,
	}

	root := scene3d.NewNode("root")
	n1 := scene3d.NewNode("box_a")
	n1.SetScale(math3d.Vec3{X: -2, Y: 2, Z: 2})
	root.AddChild(n1)

	n2 := scene3d.NewNode("box_b")
	n2.SetPosition(math3d.Vec3{X: 3, Y: 0, Z: 0})
	root.AddChild(n2)

	mat1 := scenemodel.Material{
		Name:      "Paint_A",
		BaseColor: math3d.Vec4{X: 0.4, Y: 0.6, Z: 0.8, W: 1},
		Roughness: 0.5,
	}
	mat2 := mat1
	mat2.Name = "Paint_B"

	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box_a": n1, "box_b": n2},
		Drawables: []*scenemodel.Drawable{
			{Object: "box_a", Node: n1, Parts: []scenemodel.Part{{MeshID: 1, MaterialID: 1, Mesh: meshNoUV, Material: mat1}}},
			{Object: "box_b", Node: n2, Parts: []scenemodel.Part{{MeshID: 2, MaterialID: 2, Mesh: meshNoUV, Material: mat2}}},
		},
	}

	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func TestPreflightCLIJSONAndFix(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "broken.glb")
	outPath := filepath.Join(dir, "fixed.glb")
	writeBrokenPreflightTestGLB(t, inPath)

	// 1. Run preflight report in -json mode.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"preflight", inPath, "-profile", "mobile", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("preflight -json exit=%d stderr=%s", code, stderr.String())
	}
	var rep cliuv.PreflightResult
	if err := json.Unmarshal(stdout.Bytes(), &rep); err != nil {
		t.Fatalf("unmarshal preflight json: %v\n%s", err, stdout.String())
	}
	if !rep.OK || rep.Command != "preflight" {
		t.Fatalf("unexpected envelope: ok=%v command=%q", rep.OK, rep.Command)
	}
	if rep.PreflightReport == nil {
		t.Fatal("expected PreflightReport in JSON")
	}
	if rep.Profile != scenepreflight.PreflightProfileMobile {
		t.Errorf("profile = %q, want mobile", rep.Profile)
	}
	if rep.Passed {
		t.Fatal("expected broken.glb to fail preflight before fix")
	}

	// 2. Run preflight -fix -o fixed.glb -json.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"preflight", inPath, "-profile", "mobile", "-fix", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("preflight -fix exit=%d stderr=%s", code, stderr.String())
	}
	var fixRes cliuv.PreflightFixResult
	if err := json.Unmarshal(stdout.Bytes(), &fixRes); err != nil {
		t.Fatalf("unmarshal preflight fix json: %v\n%s", err, stdout.String())
	}
	if !fixRes.OK || !fixRes.Passed {
		t.Fatalf("expected fixed model to pass: ok=%v passed=%v after=%+v", fixRes.OK, fixRes.Passed, fixRes.After.Checks)
	}
	if fixRes.After.Score <= fixRes.Before.Score {
		t.Errorf("expected score increase: before=%d after=%d", fixRes.Before.Score, fixRes.After.Score)
	}
	if len(fixRes.FixedChecks) == 0 {
		t.Error("expected non-empty fixedChecks")
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected fixed GLB at %s: %v", outPath, err)
	}

	// 3. Re-run preflight on the exported fixed.glb to verify persistence across GLB round-trip.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"preflight", outPath, "-profile", "mobile", "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("preflight fixed.glb exit=%d stderr=%s", code, stderr.String())
	}
	var afterRep cliuv.PreflightResult
	if err := json.Unmarshal(stdout.Bytes(), &afterRep); err != nil {
		t.Fatalf("unmarshal fixed.glb preflight json: %v", err)
	}
	if !afterRep.Passed {
		t.Fatalf("expected re-loaded fixed.glb to pass preflight, checks: %+v", afterRep.Checks)
	}
}

func TestPreflightCLIUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"preflight"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("no args exit=%d, want %d", code, clicore.ExitUsage)
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"preflight", "a.glb", "-profile", "bogus"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("bad profile exit=%d, want %d", code, clicore.ExitUsage)
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"preflight", "a.glb", "-o", "out.glb"}, nil, &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("-o without -fix exit=%d, want %d", code, clicore.ExitUsage)
	}
}
