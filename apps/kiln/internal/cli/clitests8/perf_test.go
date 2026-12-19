package clitests8

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneperf"
)

func TestPerfCLISceneAndJSONReport(t *testing.T) {
	scenePath := filepath.Join("..", "..", "examples", "pelican", "pelican.scene.yaml")
	reportPath := filepath.Join(t.TempDir(), "report.json")

	// Human-readable run.
	var out, errBuf bytes.Buffer
	code := cliassetgraph.Run([]string{"perf", scenePath, "-target", "desktop"}, nil, &out, &errBuf)
	if code != clicore.ExitOK {
		t.Fatalf("kiln perf exited %d, stderr: %s", code, errBuf.String())
	}
	if !strings.Contains(out.String(), "perf (desktop, scene):") {
		t.Fatalf("unexpected stdout: %s", out.String())
	}

	// JSON + -o report.json run.
	out.Reset()
	errBuf.Reset()
	code = cliassetgraph.Run([]string{"perf", scenePath, "-target", "mobile", "-json", "-o", reportPath}, nil, &out, &errBuf)
	if code != clicore.ExitOK {
		t.Fatalf("kiln perf -json exited %d, stderr: %s", code, errBuf.String())
	}

	var doc struct {
		Version   int                           `json:"version"`
		Command   string                        `json:"command"`
		OK        bool                          `json:"ok"`
		File      string                        `json:"file"`
		InputKind string                        `json:"inputKind"`
		Target    sceneperf.PerfTarget          `json:"target"`
		Geometry  sceneperf.PerfGeometryMetrics `json:"geometry"`
		Lighting  sceneperf.PerfLightingMetrics `json:"lighting"`
	}
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal stdout JSON: %v\n%s", err, out.String())
	}
	if !doc.OK || doc.Command != "perf" || doc.InputKind != "scene" || doc.Target != sceneperf.PerfTargetMobile {
		t.Fatalf("unexpected JSON doc: %+v", doc)
	}
	if doc.File != reportPath {
		t.Fatalf("doc.File = %q, want %q", doc.File, reportPath)
	}
	if doc.Geometry.TotalTriangles == 0 || doc.Geometry.DrawCalls == 0 {
		t.Fatalf("expected non-zero geometry on pelican scene, got %+v", doc.Geometry)
	}
	if doc.Lighting.ShadowCastingLights != 1 {
		t.Fatalf("expected 1 shadow-casting light on pelican scene, got %+v", doc.Lighting)
	}

	// Verify -o report.json was written and parses cleanly.
	raw, err := os.ReadFile(reportPath)
	if err != nil {
		t.Fatalf("read report.json: %v", err)
	}
	var saved sceneperf.PerfReport
	if err := json.Unmarshal(raw, &saved); err != nil {
		t.Fatalf("unmarshal report.json: %v", err)
	}
	if saved.Geometry.TotalTriangles != doc.Geometry.TotalTriangles {
		t.Fatalf("saved triangles = %d, want %d", saved.Geometry.TotalTriangles, doc.Geometry.TotalTriangles)
	}
}

func TestPerfCLIStrictBudgetGate(t *testing.T) {
	scenePath := filepath.Join("..", "..", "examples", "pelican", "pelican.scene.yaml")

	// Exceeding budget without -strict still exits 0.
	var out, errBuf bytes.Buffer
	code := cliassetgraph.Run([]string{"perf", scenePath, "-max-tris", "1", "-json"}, nil, &out, &errBuf)
	if code != clicore.ExitOK {
		t.Fatalf("expected ExitOK without -strict, got %d (stderr: %s)", code, errBuf.String())
	}
	var nonStrict struct {
		OK     bool                 `json:"ok"`
		Status sceneperf.PerfStatus `json:"status"`
		Passed bool                 `json:"passed"`
	}
	if err := json.Unmarshal(out.Bytes(), &nonStrict); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !nonStrict.OK || nonStrict.Status != sceneperf.PerfStatusFail || nonStrict.Passed {
		t.Fatalf("unexpected non-strict result: %+v", nonStrict)
	}

	// Exceeding budget WITH -strict exits non-zero (ExitFailed) and emits ok: false JSON.
	out.Reset()
	errBuf.Reset()
	code = cliassetgraph.Run([]string{"perf", scenePath, "-max-tris", "1", "-strict", "-json"}, nil, &out, &errBuf)
	if code != clicore.ExitFailed {
		t.Fatalf("expected ExitFailed with -strict on budget violation, got %d", code)
	}
	var strictDoc struct {
		OK     bool                 `json:"ok"`
		Error  string               `json:"error"`
		Status sceneperf.PerfStatus `json:"status"`
	}
	if err := json.Unmarshal(out.Bytes(), &strictDoc); err != nil {
		t.Fatalf("unmarshal strict JSON: %v\n%s", err, out.String())
	}
	if strictDoc.OK || strictDoc.Status != sceneperf.PerfStatusFail || !strings.Contains(strictDoc.Error, "performance budget exceeded") {
		t.Fatalf("unexpected strict JSON doc: %+v", strictDoc)
	}
}

func TestPerfCLIErrors(t *testing.T) {
	var out, errBuf bytes.Buffer
	// Missing argument -> ExitUsage.
	if code := cliassetgraph.Run([]string{"perf"}, nil, &out, &errBuf); code != clicore.ExitUsage {
		t.Fatalf("missing args: got exit %d, want %d", code, clicore.ExitUsage)
	}

	// Invalid target -> ExitUsage.
	out.Reset()
	errBuf.Reset()
	if code := cliassetgraph.Run([]string{"perf", "scene.yaml", "-target", "invalid"}, nil, &out, &errBuf); code != clicore.ExitUsage {
		t.Fatalf("invalid target: got exit %d, want %d", code, clicore.ExitUsage)
	}

	// Missing input file -> ExitFailed.
	out.Reset()
	errBuf.Reset()
	if code := cliassetgraph.Run([]string{"perf", filepath.Join(t.TempDir(), "nope.glb")}, nil, &out, &errBuf); code != clicore.ExitFailed {
		t.Fatalf("missing file: got exit %d, want %d", code, clicore.ExitFailed)
	}
}
