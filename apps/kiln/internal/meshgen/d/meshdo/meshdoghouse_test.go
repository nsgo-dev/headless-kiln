package meshdo

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshDoghouseCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outClassic := filepath.Join(dir, "classic_doghouse.glb")

	// JSON classic run with custom dimensions, colors, and seed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "doghouse",
		"-style", "classic",
		"-width", "1.05",
		"-depth", "1.25",
		"-height", "1.15",
		"-wall-color", "#c45b38",
		"-roof-color", "#43342e",
		"-trim-color", "#f2eadc",
		"-seed", "7",
		"-json",
		"-o", outClassic,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh doghouse classic exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdghResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outClassic ||
		doc.Style != "classic" || !doc.Bowl ||
		doc.Width != 1.05 || doc.Depth != 1.25 || doc.Height != 1.15 ||
		doc.Seed != 7 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outClassic)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 6 {
		t.Fatalf("expected multi-material classic doghouse GLB, got %d materials", len(g.Materials))
	}

	// Plain text hutch run with -bowl=false.
	outHutch := filepath.Join(dir, "hutch_plain.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "doghouse",
		"-style", "hutch",
		"-bowl=false",
		"-o", outHutch,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh doghouse hutch exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outHutch) ||
		!strings.Contains(stdout.String(), "style=hutch") ||
		!strings.Contains(stdout.String(), "bowl=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// The coop style moved to kiln gen mesh henhouse; asking for it names that generator.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"gen", "mesh", "doghouse", "-style", "coop", "-o", filepath.Join(dir, "coop.glb")}, nil, &stdout, &stderr); code != ExitUsage || !strings.Contains(stderr.String(), "kiln gen mesh henhouse") {
		t.Fatalf("doghouse -style coop: exit %d, stderr=%q, want a usage error naming henhouse", code, stderr.String())
	}

	// Remaining styles via JSON to confirm CLI dispatch for all 4 archetypes.
	for _, st := range []string{"cottage", "hutch", "modern"} {
		outPath := filepath.Join(dir, st+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "doghouse",
			"-style", st,
			"-json",
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh doghouse %s exit %d, stderr=%s", st, code, stderr.String())
		}
		var stDoc mdghResult
		if err := json.Unmarshal(stdout.Bytes(), &stDoc); err != nil {
			t.Fatalf("unmarshal %s json: %v", st, err)
		}
		if !stDoc.OK || stDoc.Style != st || !stDoc.Bowl || stDoc.Triangles <= 0 {
			t.Fatalf("unexpected %s doc: %+v", st, stDoc)
		}
	}
}

func TestMeshDoghouseCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "doghouse"}},
		{"extra positional arg", []string{"gen", "mesh", "doghouse", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "doghouse", "-style", "castle", "-o", out}},
		{"width too small", []string{"gen", "mesh", "doghouse", "-width", "0.1", "-o", out}},
		{"depth too large", []string{"gen", "mesh", "doghouse", "-depth", "9.5", "-o", out}},
		{"height negative", []string{"gen", "mesh", "doghouse", "-height", "-1", "-o", out}},
		{"bad wall color", []string{"gen", "mesh", "doghouse", "-wall-color", "nothex", "-o", out}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code == ExitOK {
				t.Fatalf("expected non-zero exit for %s, got ExitOK (stdout=%s)", tc.name, stdout.String())
			}
		})
	}
}
