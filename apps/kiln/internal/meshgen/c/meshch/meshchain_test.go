package meshch

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshChainCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// JSON catenary run with custom length, sag, colors, and seed.
	outCat := filepath.Join(dir, "bridge_chain.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "chain",
		"-style", "catenary",
		"-length", "2.6",
		"-link-size", "0.14",
		"-thickness", "0.018",
		"-sag", "0.55",
		"-mounts=true",
		"-chain-color", "#525860",
		"-mount-color", "#2b241f",
		"-seed", "9",
		"-json",
		"-o", outCat,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh chain catenary exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mchnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outCat ||
		doc.Style != "catenary" || doc.LinkCount < 10 || doc.Materials != 2 ||
		doc.Vertices == 0 || doc.Triangles == 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outCat)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) != 2 {
		t.Fatalf("expected 2 glTF materials, got %d", len(g.Materials))
	}
	if len(g.Meshes) == 0 {
		t.Fatalf("expected non-empty glTF meshes")
	}

	// Plain text runs across remaining styles.
	for _, tc := range []struct {
		style  string
		extra  []string
		expect string
	}{
		{"hanging", []string{"-mounts=false"}, "materials=1"},
		{"anchor", []string{"-length", "1.5"}, "style=anchor"},
		{"shackle", []string{"-length", "1.2"}, "style=shackle"},
		{"coiled", []string{"-length", "2.0"}, "style=coiled"},
	} {
		outPath := filepath.Join(dir, tc.style+".glb")
		stdout.Reset()
		stderr.Reset()
		args := append([]string{"gen", "mesh", "chain", "-style", tc.style, "-o", outPath}, tc.extra...)
		if code := Run(args, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh chain %s exit %d, stderr=%s", tc.style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outPath) || !strings.Contains(stdout.String(), tc.expect) {
			t.Fatalf("unexpected stdout for %s: %q", tc.style, stdout.String())
		}
	}
}

func TestMeshChainCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing_output", []string{"gen", "mesh", "chain"}},
		{"non_glb_output", []string{"gen", "mesh", "chain", "-o", filepath.Join(dir, "bad.obj")}},
		{"positional_arg", []string{"gen", "mesh", "chain", "-o", out, "extra"}},
		{"bad_style", []string{"gen", "mesh", "chain", "-style", "rope", "-o", out}},
		{"zero_length", []string{"gen", "mesh", "chain", "-length", "0", "-o", out}},
		{"zero_link_size", []string{"gen", "mesh", "chain", "-link-size", "0", "-o", out}},
		{"too_thick", []string{"gen", "mesh", "chain", "-link-size", "0.10", "-thickness", "0.03", "-o", out}},
		{"neg_sag", []string{"gen", "mesh", "chain", "-sag", "-0.2", "-o", out}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}
}
