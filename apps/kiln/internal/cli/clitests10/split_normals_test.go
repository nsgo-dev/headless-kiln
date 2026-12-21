package clitests10

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshsplit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// A unit cube bevelled with one segment has faces, chamfer strips at 45 degrees to them and corner triangles about 35.26 degrees from the strips, so each -angle picks a different grouping.
func TestSplitCLIByNormalsBevelledCube(t *testing.T) {
	dir := t.TempDir()
	cube := filepath.Join(dir, "cube.glb")
	bevelled := filepath.Join(dir, "bevelled.glb")
	clitest2.MbvlModWriteTestCubeGLB(t, cube)
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"bevel", cube, "-width", "0.1", "-angle", "30", "-flat-normals", "-o", bevelled}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("bevel exit %d: %s", code, stderr.String())
	}

	cases := []struct {
		angle string
		tris  []int // part triangle counts, largest first
	}{
		// Faces, strips and corners all apart.
		{"30", append(slices.Repeat([]int{2}, 18), slices.Repeat([]int{1}, 8)...)},
		// Corners join the strips into one frame; the faces stay apart.
		{"40", append([]int{32}, slices.Repeat([]int{2}, 6)...)},
		// Nothing is sharper than 45 degrees, so the cube stays whole.
		{"60", []int{44}},
	}
	for _, tc := range cases {
		t.Run(tc.angle, func(t *testing.T) {
			out := filepath.Join(dir, "split-"+tc.angle)
			stdout.Reset()
			stderr.Reset()
			if code := cliassetgraph.Run([]string{"split", bevelled, "-by", "normals", "-angle", tc.angle, "-out-dir", out, "-json"}, nil, &stdout, &stderr); code != clicore.ExitOK {
				t.Fatalf("split exit %d: %s %s", code, stderr.String(), stdout.String())
			}
			var doc clidraw.SplitResult
			if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
				t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
			}
			if doc.Mode != authormeshsplit.MeshSplitNormals || doc.PartsCount != len(tc.tris) {
				t.Fatalf("mode=%q parts=%d, want normals, %d", doc.Mode, doc.PartsCount, len(tc.tris))
			}
			got := make([]int, 0, len(doc.Parts))
			total := 0
			for _, p := range doc.Parts {
				got = append(got, p.Triangles)
				total += p.Triangles
				if _, err := os.Stat(filepath.Join(out, p.File)); err != nil {
					t.Fatalf("part file: %v", err)
				}
			}
			if !slices.Equal(got, tc.tris) || total != 44 {
				t.Fatalf("part triangles %v, want %v", got, tc.tris)
			}
		})
	}

	// Identical runs write identical parts.
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	again := filepath.Join(dir, "again")
	if code := cliassetgraph.Run([]string{"split", bevelled, "-by", "normals", "-angle", "30", "-out-dir", again}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("split rerun exit %d", code)
	}
	for _, f := range []string{"manifest.json", "bevelled_001.glb", "bevelled_026.glb"} {
		if !bytes.Equal(read(filepath.Join("split-30", f)), read(filepath.Join("again", f))) {
			t.Fatalf("%s differs between identical runs", f)
		}
	}

	// The default mode keeps its manifest free of the angle.
	loose := filepath.Join(dir, "loose")
	if code := cliassetgraph.Run([]string{"split", bevelled, "-out-dir", loose}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("split loose exit %d", code)
	}
	if m := read(filepath.Join("loose", "manifest.json")); bytes.Contains(m, []byte("angleDeg")) {
		t.Fatalf("loose manifest records an angle: %s", m)
	}

	for _, args := range [][]string{
		{"split", bevelled, "-angle", "20"},
		{"split", bevelled, "-by", "normals", "-angle", "190"},
		{"split", bevelled, "-by", "normals", "-angle", "-1"},
	} {
		stderr.Reset()
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("%v: exit %d, want usage error", args, code)
		}
		if !strings.Contains(stderr.String(), "-angle") {
			t.Fatalf("%v: stderr %q does not name -angle", args, stderr.String())
		}
	}
}
