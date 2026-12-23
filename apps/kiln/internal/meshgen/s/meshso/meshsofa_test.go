package meshso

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

func TestMeshSofaCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// JSON run for modern style with explicit flags.
	outModern := filepath.Join(dir, "modern_sofa.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "sofa",
		"-style", "modern",
		"-length", "2.2",
		"-depth", "0.92",
		"-height", "0.86",
		"-seats", "3",
		"-pillows", "2",
		"-fabric-color", "#6e757d",
		"-pillow-color", "#c97b4b",
		"-leg-color", "#8c6239",
		"-seed", "7",
		"-json",
		"-o", outModern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh sofa modern exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msfaResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outModern ||
		doc.Style != "modern" || doc.Seats != 3 || doc.Pillows != 2 ||
		doc.Seed != 7 || doc.Vertices == 0 || doc.Triangles == 0 ||
		len(doc.Materials) != 3 {
		t.Fatalf("unexpected modern doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded modern sofa at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outModern)
	if err != nil {
		t.Fatalf("read modern glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load modern failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}

	// Verify all remaining styles via CLI JSON output and GLB round-trip.
	for _, st := range []string{"chesterfield", "sectional", "loveseat", "daybed"} {
		outFile := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "sofa",
			"-style", st,
			"-json",
			"-o", outFile,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh sofa %s exit %d, stderr=%s", st, code, stderr.String())
		}
		var stDoc msfaResult
		if err := json.Unmarshal(stdout.Bytes(), &stDoc); err != nil {
			t.Fatalf("unmarshal %s json: %v", st, err)
		}
		if !stDoc.OK || stDoc.Style != st || stDoc.Triangles == 0 || len(stDoc.Materials) != 3 {
			t.Fatalf("unexpected %s doc: %+v", st, stDoc)
		}
		raw, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatalf("read %s glb: %v", st, err)
		}
		if _, err := gltf.Load(raw, nil); err != nil {
			t.Fatalf("gltf.Load %s failed: %v", st, err)
		}
	}

	// Plain text run with -pillows 0 and -seats 2.
	outPlain := filepath.Join(dir, "plain_loveseat.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "sofa",
		"-style", "loveseat",
		"-seats", "2",
		"-pillows", "0",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh sofa plain exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPlain) || !strings.Contains(outText, "style=loveseat") ||
		!strings.Contains(outText, "seats=2") || !strings.Contains(outText, "pillows=0") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshSofaCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "sofa"},
		{"gen", "mesh", "sofa", "extra.glb", "-o", outPath},
		{"gen", "mesh", "sofa", "-style", "beanbag", "-o", outPath},
		{"gen", "mesh", "sofa", "-length", "0.4", "-o", outPath},
		{"gen", "mesh", "sofa", "-length", "8.0", "-o", outPath},
		{"gen", "mesh", "sofa", "-depth", "0.2", "-o", outPath},
		{"gen", "mesh", "sofa", "-depth", "4.0", "-o", outPath},
		{"gen", "mesh", "sofa", "-height", "0.2", "-o", outPath},
		{"gen", "mesh", "sofa", "-height", "2.5", "-o", outPath},
		{"gen", "mesh", "sofa", "-seats", "1", "-o", outPath},
		{"gen", "mesh", "sofa", "-seats", "6", "-o", outPath},
		{"gen", "mesh", "sofa", "-pillows", "-1", "-o", outPath},
		{"gen", "mesh", "sofa", "-pillows", "5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, flagName := range []string{"-fabric-color", "-pillow-color", "-leg-color"} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "sofa", flagName, "not-hex", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("%s bad hex: got exit %d, want ExitFailed (%d); stderr=%s", flagName, code, ExitFailed, stderr.String())
		}
	}
}
