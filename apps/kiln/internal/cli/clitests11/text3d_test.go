package clitests11

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
)

func TestText3DCLI(t *testing.T) {
	dir := t.TempDir()
	run := func(out string, extra ...string) clitintmask.Text3dResult {
		t.Helper()
		var stdout, stderr bytes.Buffer
		args := append([]string{"gen", "mesh", "text3d", "-text", `Kiln\nO8漢`, "-resolution", "3", "-bevel-depth", "0.01", "-bevel-resolution", "1", "-json", "-o", out}, extra...)
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("text3d exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var doc clitintmask.Text3dResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
		}
		return doc
	}
	a := filepath.Join(dir, "a.glb")
	doc := run(a)
	if !doc.OK || doc.File != a || doc.Lines != 2 || doc.Glyphs != 6 || len(doc.MissingGlyphs) != 1 || doc.MissingGlyphs[0] != "漢" || doc.Triangles == 0 || len(doc.Materials) != 2 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	b := filepath.Join(dir, "b.glb")
	run(b)
	da, _ := os.ReadFile(a)
	db, _ := os.ReadFile(b)
	if len(da) == 0 || !bytes.Equal(da, db) {
		t.Fatalf("two runs wrote different .glb files (%d and %d bytes)", len(da), len(db))
	}
	obj := run(filepath.Join(dir, "t.obj"), "-font", "bold")
	if obj.Format != "obj" || obj.Font != "bold" || len(obj.Sidecars) == 0 {
		t.Fatalf("obj doc: %+v", obj)
	}
}

func TestText3DCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")
	cases := [][]string{
		{"gen", "mesh", "text3d", "-o", out},
		{"gen", "mesh", "text3d", "-text", "A", "extra", "-o", out},
		{"gen", "mesh", "text3d", "-text", "A", "-o", filepath.Join(dir, "out.txt")},
		{"gen", "mesh", "text3d", "-text", "A", "-size", "0", "-o", out},
		{"gen", "mesh", "text3d", "-text", "A", "-extrude", "-1", "-o", out},
		{"gen", "mesh", "text3d", "-text", "A", "-bevel-depth", "NaN", "-o", out},
		{"gen", "mesh", "text3d", "-text", "A", "-bevel-resolution", "33", "-o", out},
		{"gen", "mesh", "text3d", "-text", "A", "-fill", "sides", "-o", out},
		{"gen", "mesh", "text3d", "-text", "A", "-align", "middle", "-o", out},
		{"gen", "mesh", "text3d", "-text", "A", "-valign", "middle", "-o", out},
		{"gen", "mesh", "text3d", "-text", "A", "-line-spacing", "0", "-o", out},
		{"gen", "mesh", "text3d", "-text", "A", "-resolution", "0", "-o", out},
		{"gen", "mesh", "text3d", "-text", "A", "-color", "red", "-o", out},
		{"gen", "mesh", "text3d", "-text", "A", "-fill", "none", "-extrude", "0", "-o", out},
		{"gen", "mesh", "text3d", "-text", "漢", "-o", out},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("%v: exit %d, want %d; stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"gen", "mesh", "text3d", "-text", "A", "-font", filepath.Join(dir, "missing.ttf"), "-o", out}, nil, &stdout, &stderr); code != clicore.ExitFailed || !strings.Contains(stderr.String(), "-font: ") {
		t.Errorf("missing -font file: exit %d, want %d; stderr=%s", code, clicore.ExitFailed, stderr.String())
	}
}
