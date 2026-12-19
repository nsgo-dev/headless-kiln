package meshbu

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

func TestMeshBusCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "city-bus.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshbus",
		"-style", "city",
		"-length", "12.5",
		"-lit=true",
		"-body-color", "#1f5fa8",
		"-glass-color", "#1b2d3d",
		"-trim-color", "#2e343b",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbus exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbusResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshbus" || doc.Output != outPath ||
		doc.Style != "city" || math.Abs(doc.Length-12.5) > 1e-6 || !doc.Lit ||
		doc.BodyColor != "#1f5fa8" || doc.GlassColor != "#1b2d3d" || doc.TrimColor != "#2e343b" ||
		doc.Vertices == 0 || doc.Triangles == 0 || doc.Materials != 7 ||
		math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("unexpected json doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	gdoc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}
	if len(gdoc.Materials) != 7 {
		t.Fatalf("expected 7 materials in GLB, got %d", len(gdoc.Materials))
	}

	// Plain text runs across remaining styles with style-default dimensions and -lit=false.
	for _, style := range []string{"doubledecker", "school", "coach", "shuttle"} {
		outStyle := filepath.Join(dir, style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"meshbus",
			"-style", style,
			"-lit=false",
			"-o", outStyle,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("meshbus %s exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), outStyle) || !strings.Contains(stdout.String(), style) {
			t.Fatalf("unexpected plain stdout for %s: %q", style, stdout.String())
		}
	}
}

func TestMeshBusCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshbus"},
		{"meshbus", "extra.glb", "-o", outPath},
		{"meshbus", "-style", "bogus", "-o", outPath},
		{"meshbus", "-length", "0", "-o", outPath},
		{"meshbus", "-length", "-5", "-o", outPath},
		{"meshbus", "-length", "50", "-o", outPath},
		{"meshbus", "-body-color", "bad", "-o", outPath},
		{"meshbus", "-glass-color", "#12345z", "-o", outPath},
		{"meshbus", "-trim-color", "#fff", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
