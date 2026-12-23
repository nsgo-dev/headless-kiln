package meshpa

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshPagodaCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outJP := filepath.Join(dir, "gojunoto.glb")

	// JSON Japanese pagoda with custom tiers, dimensions, and colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "pagoda",
		"-style", "japanese",
		"-tiers", "5",
		"-width", "6.4",
		"-height", "17.5",
		"-lit=true",
		"-wall-color", "#ede5d6",
		"-roof-color", "#2b323a",
		"-trim-color", "#b8291e",
		"-json",
		"-o", outJP,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pagoda japanese exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpgdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outJP ||
		doc.Style != "japanese" || doc.Tiers != 5 || !doc.Lit || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	raw, err := os.ReadFile(outJP)
	if err != nil {
		t.Fatalf("read glb: %v", err)
	}
	g, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected multi-material pagoda GLB, got %d materials", len(g.Materials))
	}

	// Plain text stone stupa (auto-scaled compact defaults) with -lit=false.
	outStone := filepath.Join(dir, "stupa.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "pagoda",
		"-style", "stone",
		"-lit=false",
		"-o", outStone,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh pagoda stone exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outStone) ||
		!strings.Contains(stdout.String(), "style=stone") ||
		!strings.Contains(stdout.String(), "tiers=3") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Remaining styles via JSON: chinese, castle, belltower.
	for _, tc := range []struct {
		style     string
		wantTiers int
	}{
		{"chinese", 5},
		{"castle", 3},
		{"belltower", 2},
	} {
		out := filepath.Join(dir, tc.style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "pagoda",
			"-style", tc.style,
			"-json",
			"-o", out,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh pagoda %s exit %d, stderr=%s", tc.style, code, stderr.String())
		}
		var sdoc mpgdResult
		if err := json.Unmarshal(stdout.Bytes(), &sdoc); err != nil {
			t.Fatalf("unmarshal %s json: %v", tc.style, err)
		}
		if !sdoc.OK || sdoc.Style != tc.style || sdoc.Tiers != tc.wantTiers || sdoc.Triangles <= 0 {
			t.Fatalf("unexpected %s doc: %+v", tc.style, sdoc)
		}
	}
}

func TestMeshPagodaCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "pagoda"}},
		{"extra positional arg", []string{"gen", "mesh", "pagoda", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "pagoda", "-style", "gothic", "-o", out}},
		{"tiers too low", []string{"gen", "mesh", "pagoda", "-tiers", "1", "-o", out}},
		{"tiers zero explicit", []string{"gen", "mesh", "pagoda", "-tiers", "0", "-o", out}},
		{"tiers too high", []string{"gen", "mesh", "pagoda", "-tiers", "9", "-o", out}},
		{"width too small", []string{"gen", "mesh", "pagoda", "-width", "0.1", "-o", out}},
		{"height too large", []string{"gen", "mesh", "pagoda", "-height", "120", "-o", out}},
		{"bad wall color", []string{"gen", "mesh", "pagoda", "-wall-color", "nothex", "-o", out}},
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
