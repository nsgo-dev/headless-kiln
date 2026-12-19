package cmdm

import (
	"bytes"
	"encoding/json"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModularGenerateAndValidateCLI(t *testing.T) {
	outDir := filepath.Join(t.TempDir(), "scifi-kit")

	// 1. Generate kit with -json.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"modular",
		"-theme", "scifi",
		"-grid", "4.0",
		"-wall-height", "3.0",
		"-out-dir", outDir,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln modular generate failed: exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var genDoc modularResult
	if err := json.Unmarshal(stdout.Bytes(), &genDoc); err != nil {
		t.Fatalf("unmarshal generate JSON: %v\n%s", err, stdout.String())
	}
	if !genDoc.OK || genDoc.Mode != "generate" || genDoc.Theme != "scifi" {
		t.Fatalf("unexpected generate result: ok=%v mode=%q theme=%q", genDoc.OK, genDoc.Mode, genDoc.Theme)
	}
	if len(genDoc.Pieces) != 8 {
		t.Fatalf("got %d pieces, want 8", len(genDoc.Pieces))
	}

	// Verify all 8 GLBs and kit.json exist on disk.
	for _, name := range scenevertex.ModularKitPieces() {
		p := filepath.Join(outDir, name+".glb")
		st, err := os.Stat(p)
		if err != nil || st.Size() == 0 {
			t.Fatalf("expected non-empty %s, err=%v", p, err)
		}
	}
	manifestBytes, err := os.ReadFile(filepath.Join(outDir, "kit.json"))
	if err != nil {
		t.Fatalf("read kit.json: %v", err)
	}
	var manifest scenevertex.ModularKitManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatalf("unmarshal kit.json: %v", err)
	}
	if len(manifest.Pieces) != 8 || manifest.Grid != 4.0 || manifest.WallHeight != 3.0 {
		t.Fatalf("unexpected kit.json manifest: %+v", manifest)
	}

	// 2. Validate generated kit -> ExitOK and passed: true.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"modular",
		"-validate", outDir,
		"-grid", "4.0",
		"-tolerance", "0.01",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln modular -validate failed: exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var valDoc modularResult
	if err := json.Unmarshal(stdout.Bytes(), &valDoc); err != nil {
		t.Fatalf("unmarshal validate JSON: %v\n%s", err, stdout.String())
	}
	if !valDoc.OK || valDoc.Passed == nil || !*valDoc.Passed {
		t.Fatalf("expected validate ok=true passed=true, got %+v", valDoc)
	}

	// 3. Validate generated kit against a mismatched grid (2.0m instead of 4.0m) -> ExitFailed and passed: false.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"modular",
		"-validate", outDir,
		"-grid", "2.0",
		"-tolerance", "0.01",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("expected ExitFailed on grid mismatch, got exit=%d stdout=%s", code, stdout.String())
	}
	var failDoc modularResult
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failed validate JSON: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Passed == nil || *failDoc.Passed {
		t.Fatalf("expected ok=false passed=false on grid mismatch, got %+v", failDoc)
	}
	if failDoc.Validation == nil || failDoc.Validation.Errors == 0 {
		t.Fatalf("expected validation errors > 0, got %+v", failDoc.Validation)
	}
}

func TestModularCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"modular"},
		{"modular", "-out-dir", "/tmp/a", "-validate", "/tmp/b"},
		{"modular", "-theme", "unknown", "-out-dir", "/tmp/a"},
		{"modular", "extra-arg", "-out-dir", "/tmp/a"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, strings.NewReader(""), &stdout, &stderr)
		if code != ExitUsage {
			t.Errorf("args %v: got exit=%d, want ExitUsage (%d)", args, code, ExitUsage)
		}
	}
}
