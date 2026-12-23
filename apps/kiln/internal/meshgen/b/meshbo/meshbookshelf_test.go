package meshbo

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestMeshBookshelfCLIOperations(t *testing.T) {
	dir := t.TempDir()
	outLibrary := filepath.Join(dir, "library.glb")
	outEmpty := filepath.Join(dir, "empty.glb")
	outModern := filepath.Join(dir, "modern.glb")

	// JSON library run with custom dimensions, colors, fill, and seed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"gen", "mesh", "bookshelf",
		"-style", "library",
		"-width", "1.4",
		"-depth", "0.4",
		"-height", "2.2",
		"-shelves", "6",
		"-fill", "0.8",
		"-wood-color", "#5a3820",
		"-book-color1", "#8c1d18",
		"-book-color2", "#1e3f5a",
		"-seed", "17",
		"-json",
		"-o", outLibrary,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bookshelf exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbksResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "gen" || doc.Output != outLibrary ||
		doc.Style != "library" || doc.Shelves != 6 || doc.Books <= 0 ||
		doc.Materials < 4 || doc.Triangles <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outLibrary)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(g.Materials) < 4 {
		t.Fatalf("expected >= 4 glTF materials, got %d", len(g.Materials))
	}

	// Empty shelf run (-fill 0) should have fewer triangles and 0 books.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "bookshelf",
		"-style", "library",
		"-width", "1.4",
		"-depth", "0.4",
		"-height", "2.2",
		"-shelves", "6",
		"-fill", "0",
		"-json",
		"-o", outEmpty,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bookshelf empty exit %d, stderr=%s", code, stderr.String())
	}
	var emptyDoc mbksResult
	if err := json.Unmarshal(stdout.Bytes(), &emptyDoc); err != nil {
		t.Fatalf("unmarshal empty json: %v", err)
	}
	if emptyDoc.Books != 0 || emptyDoc.Triangles >= doc.Triangles {
		t.Fatalf("expected empty shelf (books=0, tris<%d), got %+v", doc.Triangles, emptyDoc)
	}

	// Non-JSON text output run.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"gen", "mesh", "bookshelf",
		"-style", "modern",
		"-shelves", "4",
		"-o", outModern,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("gen mesh bookshelf modern exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outModern) || !strings.Contains(stdout.String(), "style=modern") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestMeshBookshelfCLIValidation(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"missing output", []string{"gen", "mesh", "bookshelf"}, ExitUsage},
		{"unexpected positional", []string{"gen", "mesh", "bookshelf", "-o", out, "extra.glb"}, ExitUsage},
		{"bad style", []string{"gen", "mesh", "bookshelf", "-style", "rococo", "-o", out}, ExitUsage},
		{"shelves out of range", []string{"gen", "mesh", "bookshelf", "-shelves", "10", "-o", out}, ExitUsage},
		{"fill out of range", []string{"gen", "mesh", "bookshelf", "-fill", "1.5", "-o", out}, ExitUsage},
		{"bad width", []string{"gen", "mesh", "bookshelf", "-width", "0", "-o", out}, ExitUsage},
		{"bad hex color", []string{"gen", "mesh", "bookshelf", "-wood-color", "nothex", "-o", out}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != tc.want {
				t.Fatalf("args=%v: expected exit %d, got %d (stderr=%s)", tc.args, tc.want, code, stderr.String())
			}
		})
	}
}
