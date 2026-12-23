package meshbi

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

func TestMeshBirdhouseCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// JSON run for cottage style with explicit flags.
	outCottage := filepath.Join(dir, "cottage.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "birdhouse",
		"-style", "cottage",
		"-height", "1.6",
		"-post=true",
		"-body-color", "#e8dfd1",
		"-roof-color", "#6c412d",
		"-post-color", "#8a5e38",
		"-seed", "7",
		"-json",
		"-o", outCottage,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh birdhouse cottage exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbrdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCottage ||
		doc.Style != "cottage" || !doc.Post || doc.Seed != 7 ||
		doc.Vertices == 0 || doc.Triangles == 0 || len(doc.Materials) != 4 {
		t.Fatalf("unexpected cottage doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 || math.Abs(doc.BoundsMax[1]-1.6) > 1e-3 {
		t.Fatalf("unexpected cottage bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outCottage)
	if err != nil {
		t.Fatalf("read cottage glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load cottage failed: %v", err)
	}
	if len(g.Materials) != 4 {
		t.Fatalf("expected 4 glTF materials, got %d", len(g.Materials))
	}

	// Verify all remaining styles via CLI JSON output and GLB load.
	for _, st := range []string{"dovecote", "feeder", "birdbath", "gourd"} {
		outFile := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "birdhouse",
			"-style", st,
			"-json",
			"-o", outFile,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh birdhouse %s exit %d, stderr=%s", st, code, stderr.String())
		}
		var stDoc mbrdResult
		if err := json.Unmarshal(stdout.Bytes(), &stDoc); err != nil {
			t.Fatalf("unmarshal %s json: %v", st, err)
		}
		if !stDoc.OK || stDoc.Style != st || stDoc.Triangles == 0 || len(stDoc.Materials) != 4 {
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

	// Plain text run toggling -post=false on cottage.
	outPlain := filepath.Join(dir, "hanging_cottage.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "birdhouse",
		"-style", "cottage",
		"-post=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh birdhouse plain exit %d, stderr=%s", code, stderr.String())
	}
	outText := stdout.String()
	if !strings.Contains(outText, outPlain) || !strings.Contains(outText, "style=cottage") ||
		!strings.Contains(outText, "post=false") || !strings.Contains(outText, "height=0.36m") {
		t.Fatalf("unexpected plain stdout: %q", outText)
	}
}

func TestMeshBirdhouseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"gen", "mesh", "birdhouse"},
		{"gen", "mesh", "birdhouse", "extra.glb", "-o", outPath},
		{"gen", "mesh", "birdhouse", "-style", "castle", "-o", outPath},
		{"gen", "mesh", "birdhouse", "-height", "-1.0", "-o", outPath},
		{"gen", "mesh", "birdhouse", "-height", "0.05", "-o", outPath},
		{"gen", "mesh", "birdhouse", "-height", "20.0", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Invalid hex colors fail in author layer (ExitFailed).
	for _, flagName := range []string{"-body-color", "-roof-color", "-post-color"} {
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"gen", "mesh", "birdhouse", flagName, "not-hex", "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("%s bad hex: got exit %d, want ExitFailed (%d); stderr=%s", flagName, code, ExitFailed, stderr.String())
		}
	}
}
