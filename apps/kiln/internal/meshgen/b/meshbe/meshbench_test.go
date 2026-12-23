package meshbe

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

func TestMeshBenchCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// JSON run for park style with explicit flags.
	outPark := filepath.Join(dir, "park_bench.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "bench",
		"-style", "park",
		"-length", "2.0",
		"-seat-height", "0.46",
		"-slats", "5",
		"-wood-color", "#9e6330",
		"-frame-color", "#1f2428",
		"-seed", "11",
		"-json",
		"-o", outPark,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bench park exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbncResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outPark ||
		doc.Style != "park" || !doc.Backrest || !doc.Armrests ||
		doc.Slats != 5 || doc.Seed != 11 || doc.Vertices == 0 || doc.Triangles == 0 ||
		len(doc.Materials) != 2 {
		t.Fatalf("unexpected park doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded park bench at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outPark)
	if err != nil {
		t.Fatalf("read park glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load park failed: %v", err)
	}
	if len(g.Materials) != 2 {
		t.Fatalf("expected 2 glTF materials, got %d", len(g.Materials))
	}

	// Verify all remaining styles via CLI (plain text + JSON) and style-dependent defaults.
	for _, st := range []string{"tavern", "stone", "picnic", "modern"} {
		outFile := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "bench",
			"-style", st,
			"-json",
			"-o", outFile,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh bench %s exit %d, stderr=%s", st, code, stderr.String())
		}
		var stDoc mbncResult
		if err := json.Unmarshal(stdout.Bytes(), &stDoc); err != nil {
			t.Fatalf("unmarshal %s json: %v", st, err)
		}
		if !stDoc.OK || stDoc.Style != st || stDoc.Backrest || stDoc.Armrests || stDoc.Triangles == 0 {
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

	// Plain text run toggling backrest=false and armrests=false on park.
	outPlain := filepath.Join(dir, "plain_bench.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "bench",
		"-style", "park",
		"-backrest=false",
		"-armrests=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bench plain exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPlain) || !strings.Contains(outText, "style=park") ||
		!strings.Contains(outText, "backrest=false") || !strings.Contains(outText, "armrests=false") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshBenchCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "bench"},
		{"gen", "mesh", "bench", "extra.glb", "-o", outPath},
		{"gen", "mesh", "bench", "-style", "sofa", "-o", outPath},
		{"gen", "mesh", "bench", "-length", "0.1", "-o", outPath},
		{"gen", "mesh", "bench", "-length", "10.0", "-o", outPath},
		{"gen", "mesh", "bench", "-seat-height", "0.1", "-o", outPath},
		{"gen", "mesh", "bench", "-seat-height", "1.2", "-o", outPath},
		{"gen", "mesh", "bench", "-slats", "0", "-o", outPath},
		{"gen", "mesh", "bench", "-slats", "15", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, flagName := range []string{"-wood-color", "-frame-color"} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "bench", flagName, "not-hex", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("%s bad hex: got exit %d, want ExitFailed (%d); stderr=%s", flagName, code, ExitFailed, stderr.String())
		}
	}
}
