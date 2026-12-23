package meshde

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshDeskCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// JSON run for executive style with explicit dimensions and colors.
	outExec := filepath.Join(dir, "executive_desk.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "desk",
		"-style", "executive",
		"-width", "1.65",
		"-depth", "0.82",
		"-height", "0.78",
		"-body-color", "#5a2d1a",
		"-trim-color", "#c5a049",
		"-accent-color", "#1e4632",
		"-seed", "7",
		"-json",
		"-o", outExec,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh desk executive exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdskResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outExec ||
		doc.Style != "executive" || !doc.Drawers || doc.Monitors ||
		doc.Seed != 7 || doc.Vertices == 0 || doc.Triangles == 0 ||
		len(doc.Materials) != 3 {
		t.Fatalf("unexpected executive doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded executive desk at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outExec)
	if err != nil {
		t.Fatalf("read executive glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load executive failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}

	// Verify all remaining styles and their style-dependent monitor defaults.
	cases := []struct {
		style        string
		wantMonitors bool
	}{
		{"scholar", false},
		{"school", false},
		{"computer", true},
		{"console", true},
	}
	for _, tc := range cases {
		outFile := filepath.Join(dir, tc.style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "desk",
			"-style", tc.style,
			"-json",
			"-o", outFile,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh desk %s exit %d, stderr=%s", tc.style, code, stderr.String())
		}
		var stDoc mdskResult
		if err := json.Unmarshal(stdout.Bytes(), &stDoc); err != nil {
			t.Fatalf("unmarshal %s json: %v", tc.style, err)
		}
		if !stDoc.OK || stDoc.Style != tc.style || !stDoc.Drawers ||
			stDoc.Monitors != tc.wantMonitors || stDoc.Triangles == 0 {
			t.Fatalf("unexpected %s doc: %+v", tc.style, stDoc)
		}
		raw, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatalf("read %s glb: %v", tc.style, err)
		}
		if _, err := gltf.Load(raw, nil); err != nil {
			t.Fatalf("gltf.Load %s failed: %v", tc.style, err)
		}
	}

	// Plain text run toggling drawers=false and monitors=false on computer.
	outPlain := filepath.Join(dir, "plain_desk.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "desk",
		"-style", "computer",
		"-drawers=false",
		"-monitors=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh desk plain exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPlain) || !strings.Contains(outText, "style=computer") ||
		!strings.Contains(outText, "drawers=false") || !strings.Contains(outText, "monitors=false") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshDeskCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "desk"},
		{"gen", "mesh", "desk", "extra.glb", "-o", outPath},
		{"gen", "mesh", "desk", "-style", "dining", "-o", outPath},
		{"gen", "mesh", "desk", "-width", "0.2", "-o", outPath},
		{"gen", "mesh", "desk", "-width", "6.0", "-o", outPath},
		{"gen", "mesh", "desk", "-depth", "0.1", "-o", outPath},
		{"gen", "mesh", "desk", "-depth", "3.0", "-o", outPath},
		{"gen", "mesh", "desk", "-height", "0.1", "-o", outPath},
		{"gen", "mesh", "desk", "-height", "2.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, flagName := range []string{"-body-color", "-trim-color", "-accent-color"} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "desk", flagName, "not-hex", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("%s bad hex: got exit %d, want ExitFailed (%d); stderr=%s", flagName, code, ExitFailed, stderr.String())
		}
	}
}
