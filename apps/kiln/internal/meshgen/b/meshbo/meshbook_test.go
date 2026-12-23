package meshbo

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

func TestMeshBookCLIOperations(t *testing.T) {
	dir := t.TempDir()

	// Grimoire with default glow (auto-enabled for grimoire) and -json output.
	grimOut := filepath.Join(dir, "grimoire.glb")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "book",
		"-style", "grimoire",
		"-width", "0.20",
		"-height", "0.28",
		"-thickness", "0.055",
		"-cover-color", "#2b1638",
		"-page-color", "#e8dcc4",
		"-trim-color", "#d4a84f",
		"-json",
		"-o", grimOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh book grimoire exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbokResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != grimOut {
		t.Fatalf("unexpected result header: %+v", doc)
	}
	if doc.Style != "grimoire" || !doc.Glow || !doc.HasEmissive || doc.Submeshes != 4 || doc.Triangles == 0 {
		t.Fatalf("unexpected grimoire report: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("grimoire not grounded: BoundsMin=%v", doc.BoundsMin)
	}

	glbBytes, err := os.ReadFile(grimOut)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	gdoc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load(%s) failed: %v", grimOut, err)
	}
	if len(gdoc.Materials) != 4 {
		t.Fatalf("expected 4 materials in grimoire GLB, got %d", len(gdoc.Materials))
	}

	// Explicit -glow=false override on grimoire.
	grimDarkOut := filepath.Join(dir, "grimoire_dark.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "book",
		"-style", "grimoire",
		"-glow=false",
		"-json",
		"-o", grimDarkOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh book grimoire -glow=false exit %d, stderr=%s", code, stderr.String())
	}
	var darkDoc mbokResult
	if err := json.Unmarshal(stdout.Bytes(), &darkDoc); err != nil {
		t.Fatalf("unmarshal dark json: %v", err)
	}
	if darkDoc.Glow || darkDoc.HasEmissive {
		t.Fatalf("expected glow=false override to disable emissive: %+v", darkDoc)
	}

	// Stack style with -count and -seed.
	stackOut := filepath.Join(dir, "stack.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "book",
		"-style", "stack",
		"-count", "6",
		"-seed", "42",
		"-json",
		"-o", stackOut,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh book stack exit %d, stderr=%s", code, stderr.String())
	}
	var stackDoc mbokResult
	if err := json.Unmarshal(stdout.Bytes(), &stackDoc); err != nil {
		t.Fatalf("unmarshal stack json: %v", err)
	}
	if stackDoc.Style != "stack" || stackDoc.Count != 6 || stackDoc.Seed != 42 || stackDoc.Submeshes != 3 {
		t.Fatalf("unexpected stack report: %+v", stackDoc)
	}

	// Plain text output for open and scroll styles.
	for _, style := range []string{"open", "scroll"} {
		outPath := filepath.Join(dir, style+".glb")
		stdout.Reset()
		stderr.Reset()
		if code := Run([]string{
			"gen", "mesh", "book",
			"-style", style,
			"-o", outPath,
		}, nil, &stdout, &stderr); code != ExitOK {
			t.Fatalf("gen mesh book %s exit %d, stderr=%s", style, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "style="+style) {
			t.Fatalf("unexpected plain output for %s: %q", style, stdout.String())
		}
	}
}

func TestMeshBookCLIErrors(t *testing.T) {
	dir := t.TempDir()
	outPath := filepath.Join(dir, "bad.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"missing output", []string{"gen", "mesh", "book", "-style", "tome"}},
		{"extra positional arg", []string{"gen", "mesh", "book", "extra.glb", "-o", outPath}},
		{"unknown style", []string{"gen", "mesh", "book", "-style", "pamphlet", "-o", outPath}},
		{"count out of range", []string{"gen", "mesh", "book", "-style", "stack", "-count", "12", "-o", outPath}},
		{"non-positive width", []string{"gen", "mesh", "book", "-width", "0", "-o", outPath}},
		{"bad cover color", []string{"gen", "mesh", "book", "-cover-color", "brown", "-o", outPath}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("%s: exit %d, want ExitUsage (%d); stderr=%s", tc.name, code, ExitUsage, stderr.String())
			}
		})
	}
}
