package meshtu

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshTunnelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outMine := filepath.Join(dir, "mine_tunnel.glb")

	// JSON mine run with custom dimensions, ribs, and colors.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "tunnel",
		"-style", "mine",
		"-length", "8.0",
		"-width", "4.0",
		"-height", "3.4",
		"-ribs", "5",
		"-wall-color", "#60554a",
		"-rib-color", "#704c2c",
		"-glow-color", "#ffc266",
		"-json",
		"-o", outMine,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tunnel mine exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtnlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outMine ||
		doc.Style != "mine" || doc.Ribs != 5 || !doc.Lit || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outMine)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(g.Materials) < 5 {
		t.Fatalf("expected multi-material mine tunnel GLB, got %d materials", len(g.Materials))
	}

	// Plain text sewer run with -lit=false.
	outSewer := filepath.Join(dir, "sewer_tunnel.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "tunnel",
		"-style", "sewer",
		"-ribs", "3",
		"-lit=false",
		"-o", outSewer,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh tunnel sewer exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSewer) ||
		!strings.Contains(stdout.String(), "style=sewer") ||
		!strings.Contains(stdout.String(), "ribs=3") ||
		!strings.Contains(stdout.String(), "lit=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// JSON runs for metro, highway, and scifi.
	for _, st := range []string{"metro", "highway", "scifi"} {
		outPath := filepath.Join(dir, st+"_tunnel.glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "tunnel",
			"-style", st,
			"-json",
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh tunnel %s exit %d, stderr=%s", st, code, stderr.String())
		}
		var stDoc mtnlResult
		if err := json.Unmarshal(stdout.Bytes(), &stDoc); err != nil {
			t.Fatalf("unmarshal %s json: %v", st, err)
		}
		if !stDoc.OK || stDoc.Style != st || !stDoc.Lit || stDoc.Triangles <= 0 {
			t.Fatalf("unexpected %s doc: %+v", st, stDoc)
		}
	}
}

func TestMeshTunnelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "err.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing -o", []string{"gen", "mesh", "tunnel"}},
		{"extra positional arg", []string{"gen", "mesh", "tunnel", "-o", out, "extra"}},
		{"bad style", []string{"gen", "mesh", "tunnel", "-style", "cavern", "-o", out}},
		{"length too small", []string{"gen", "mesh", "tunnel", "-length", "0.5", "-o", out}},
		{"width too large", []string{"gen", "mesh", "tunnel", "-width", "25", "-o", out}},
		{"height too small", []string{"gen", "mesh", "tunnel", "-height", "1.0", "-o", out}},
		{"ribs too low", []string{"gen", "mesh", "tunnel", "-ribs", "1", "-o", out}},
		{"ribs too high", []string{"gen", "mesh", "tunnel", "-ribs", "15", "-o", out}},
		{"bad wall color", []string{"gen", "mesh", "tunnel", "-wall-color", "nothex", "-o", out}},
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
