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

func TestMeshBeehiveCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// JSON run for langstroth style with explicit flags.
	outLang := filepath.Join(dir, "langstroth.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "beehive",
		"-style", "langstroth",
		"-boxes", "3",
		"-honey=true",
		"-body-color", "#f2e8d5",
		"-roof-color", "#6e7a82",
		"-honey-color", "#eb9e14",
		"-seed", "17",
		"-json",
		"-o", outLang,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh beehive langstroth exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbhvResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outLang ||
		doc.Style != "langstroth" || doc.Boxes != 3 || !doc.Honey ||
		doc.Seed != 17 || doc.Vertices == 0 || doc.Triangles == 0 ||
		len(doc.Materials) != 3 {
		t.Fatalf("unexpected langstroth doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded langstroth hive at Y=0, got boundsMin=%v", doc.BoundsMin)
	}

	data, err := os.ReadFile(outLang)
	if err != nil {
		t.Fatalf("read langstroth glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load langstroth failed: %v", err)
	}
	if len(g.Materials) != 3 {
		t.Fatalf("expected 3 glTF materials, got %d", len(g.Materials))
	}

	// Verify all remaining styles via CLI JSON and GLB round-trip.
	for _, st := range []string{"skep", "wild", "log", "hotel"} {
		outFile := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "beehive",
			"-style", st,
			"-json",
			"-o", outFile,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh beehive %s exit %d, stderr=%s", st, code, stderr.String())
		}
		var stDoc mbhvResult
		if err := json.Unmarshal(stdout.Bytes(), &stDoc); err != nil {
			t.Fatalf("unmarshal %s json: %v", st, err)
		}
		if !stDoc.OK || stDoc.Style != st || !stDoc.Honey || stDoc.Triangles == 0 || len(stDoc.Materials) != 3 {
			t.Fatalf("unexpected %s doc: %+v", st, stDoc)
		}
		if math.Abs(stDoc.BoundsMin[1]) > 1e-5 {
			t.Fatalf("expected grounded %s hive at Y=0, got boundsMin=%v", st, stDoc.BoundsMin)
		}
		raw, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatalf("read %s glb: %v", st, err)
		}
		if _, err := gltf.Load(raw, nil); err != nil {
			t.Fatalf("gltf.Load %s failed: %v", st, err)
		}
	}

	// Plain text run toggling -honey=false.
	outPlain := filepath.Join(dir, "plain_skep.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "beehive",
		"-style", "skep",
		"-honey=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh beehive plain exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPlain) || !strings.Contains(outText, "style=skep") ||
		!strings.Contains(outText, "honey=false") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshBeehiveCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "beehive"},
		{"gen", "mesh", "beehive", "extra.glb", "-o", outPath},
		{"gen", "mesh", "beehive", "-style", "anthill", "-o", outPath},
		{"gen", "mesh", "beehive", "-boxes", "0", "-o", outPath},
		{"gen", "mesh", "beehive", "-boxes", "5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, flagName := range []string{"-body-color", "-roof-color", "-honey-color"} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "beehive", flagName, "not-hex", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("%s bad hex: got exit %d, want ExitFailed (%d); stderr=%s", flagName, code, ExitFailed, stderr.String())
		}
	}
}
