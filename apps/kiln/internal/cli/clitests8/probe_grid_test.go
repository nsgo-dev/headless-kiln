package clitests8

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepyramid"
)

func TestProbesGridCLIExportAndDebugGLB(t *testing.T) {
	dir := t.TempDir()
	scenePath := clitest2.WriteProbesFixture(t, dir)
	outJSON := filepath.Join(dir, "probes.json")
	debugGLB := filepath.Join(dir, "probes.glb")

	code, stdout, stderr := clitest2.RunWithProbeOpts(t, nil,
		"probes", scenePath,
		"-o", outJSON,
		"-debug-glb", debugGLB,
		"-spacing", "2",
		"-samples", "64",
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("kiln probes failed: exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}

	var doc climesh.ProbesResult
	clitest1.DecodeOne(t, stdout, &doc)
	if !doc.OK || doc.Command != "probes" {
		t.Fatalf("unexpected result envelope: %+v", doc)
	}
	if doc.Probes == 0 || doc.ProbeGrid == nil || len(doc.ProbeGrid.Probes) != doc.Probes {
		t.Fatalf("expected non-empty baked probes, got %+v", doc)
	}
	if doc.Samples != 64 || doc.Bounces != 1 {
		t.Fatalf("expected samples=64 bounces=1, got samples=%d bounces=%d", doc.Samples, doc.Bounces)
	}

	// Verify written probes.json payload matches engine-ready schema.
	raw, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read %s: %v", outJSON, err)
	}
	var exported scenepyramid.ProbeGridData
	if err := json.Unmarshal(raw, &exported); err != nil {
		t.Fatalf("unmarshal probes.json: %v", err)
	}
	if len(exported.Probes) != doc.Probes {
		t.Fatalf("probes.json count %d != stdout count %d", len(exported.Probes), doc.Probes)
	}
	if exported.Spacing != 2 {
		t.Fatalf("expected spacing 2, got %v", exported.Spacing)
	}
	// Verify emissive red/blue walls in writeProbesFixture produced non-zero SH9 DC irradiance.
	hasColor := false
	for _, p := range exported.Probes {
		if p.SH9[0][0] > 0.05 || p.SH9[0][2] > 0.05 {
			hasColor = true
			break
		}
	}
	if !hasColor {
		t.Fatalf("expected non-zero SH9 irradiance from emissive walls in fixture")
	}

	// Verify debug .glb was written with valid glTF binary header.
	glbBytes, err := os.ReadFile(debugGLB)
	if err != nil {
		t.Fatalf("read %s: %v", debugGLB, err)
	}
	if len(glbBytes) < 20 || binary.LittleEndian.Uint32(glbBytes[0:4]) != 0x46546C67 {
		t.Fatalf("invalid debug GLB header (len=%d)", len(glbBytes))
	}
}

func TestProbesGridCLISkyPresetAndGLBLevel(t *testing.T) {
	dir := t.TempDir()
	// Create a simple level .glb by exporting the fixture scene first.
	scenePath := clitest2.WriteProbesFixture(t, dir)
	levelGLB := filepath.Join(dir, "level.glb")
	code, _, stderr := clitest2.RunWithProbeOpts(t, nil, "export", scenePath, "-o", levelGLB)
	if code != clicore.ExitOK {
		t.Fatalf("export level.glb failed: exit=%d stderr=%s", code, stderr)
	}

	outJSON := filepath.Join(dir, "sky_probes.json")
	code, stdout, stderr := clitest2.RunWithProbeOpts(t, nil,
		"probes", levelGLB,
		"-o", outJSON,
		"-sky-preset", "golden-hour",
		"-grid", "3,2,3",
		"-samples", "32",
		"-bounces", "2",
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("kiln probes on .glb with -sky-preset failed: exit=%d stderr=%s stdout=%s", code, stderr, stdout)
	}
	var doc climesh.ProbesResult
	clitest1.DecodeOne(t, stdout, &doc)
	if !doc.OK || doc.SkyPreset != "golden-hour" {
		t.Fatalf("unexpected sky preset result: %+v", doc)
	}
	if doc.Probes == 0 || doc.Bounces != 2 {
		t.Fatalf("expected non-empty 2-bounce probes, got probes=%d bounces=%d", doc.Probes, doc.Bounces)
	}
	// Golden-hour Nishita sky should produce warm positive SH9 DC radiance.
	hasWarm := false
	for _, p := range doc.ProbeGrid.Probes {
		if p.SH9[0][0] > 0.1 && p.SkyVisibility > 0 {
			hasWarm = true
			break
		}
	}
	if !hasWarm {
		t.Fatalf("expected positive sky-lit SH9 DC radiance from golden-hour Nishita sky")
	}
}

func TestProbesGridCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	scenePath := clitest2.WriteProbesFixture(t, dir)

	cases := [][]string{
		{"probes"},
		{"probes", scenePath, "-spacing", "0"},
		{"probes", scenePath, "-grid", "2,2"},
		{"probes", scenePath, "-samples", "0"},
		{"probes", scenePath, "-bounces", "-1"},
		{"probes", scenePath, "-sky-preset", "martian"},
		{"probes", scenePath, "-debug-glb", filepath.Join(dir, "bad.obj")},
	}
	for _, args := range cases {
		code, _, _ := clitest2.RunWithProbeOpts(t, nil, args...)
		if code != clicore.ExitUsage {
			t.Errorf("args %v: expected ExitUsage (%d), got %d", args, clicore.ExitUsage, code)
		}
	}
}
