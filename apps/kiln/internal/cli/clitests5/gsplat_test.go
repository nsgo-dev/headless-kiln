package clitests5

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/gsplat"
)

// writeTestSplats writes a ball of opaque splats and one faint floater far off as an INRIA .ply.
func writeTestSplats(t *testing.T, path string) {
	t.Helper()
	c := &gsplat.Cloud{}
	for x := -5; x <= 5; x++ {
		for y := -5; y <= 5; y++ {
			for z := -5; z <= 5; z++ {
				if x*x+y*y+z*z > 25 {
					continue
				}
				c.Splats = append(c.Splats, gsplat.Splat{Pos: [3]float32{float32(x) / 10, float32(y) / 10, float32(z) / 10}, Scale: [3]float32{0.06, 0.06, 0.06}, Rot: [4]float32{1, 0, 0, 0}, Opacity: 0.9, DC: [3]float32{1, -1, -1}})
			}
		}
	}
	c.Splats = append(c.Splats, gsplat.Splat{Pos: [3]float32{4, 4, 4}, Scale: [3]float32{0.05, 0.05, 0.05}, Rot: [4]float32{1, 0, 0, 0}, Opacity: 0.02})
	if err := gsplat.Save(path, c); err != nil {
		t.Fatal(err)
	}
}

func TestGsplatCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "ball.ply")
	writeTestSplats(t, in)
	out, mesh := filepath.Join(dir, "out", "ball.splat"), filepath.Join(dir, "out", "ball.glb")
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"gsplat", "-json", "-min-opacity", "0.1", "-up", "z", "-center", "-o", out, "-mesh", mesh, "-mesh-res", "24", in}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc cliuv.GsplatResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Before.Splats != 516 || doc.Removed.Transparent != 1 || doc.After == nil || doc.After.Splats != 515 || doc.Output != out || doc.Mesh != mesh || doc.MeshOf == nil || doc.MeshOf.Triangles == 0 {
		t.Fatalf("doc = %s", stdout.String())
	}
	if st, err := os.Stat(out); err != nil || st.Size() != 515*32 {
		t.Fatalf("splat file: %v %v", st, err)
	}
	// The mesh is a model every command reads.
	stdout.Reset()
	if code := cliassetgraph.Run([]string{"inspect", "-json", mesh}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("inspect exit %d: %s %s", code, stderr.String(), stdout.String())
	}

	stdout.Reset()
	if code := cliassetgraph.Run([]string{"gsplat", out}, nil, &stdout, &stderr); code != clicore.ExitOK || !strings.Contains(stdout.String(), "515 splats, degree 0") {
		t.Fatalf("report exit %d:\n%s%s", code, stdout.String(), stderr.String())
	}

	for _, bad := range [][]string{
		{"gsplat", filepath.Join(dir, "ball.obj")},
		{"gsplat", "-o", in, in},
		{"gsplat", "-mesh", "x.obj", in},
		{"gsplat", "-up", "w", in},
		{"gsplat", "-crop", "1,2,3", in},
		{"gsplat", "-crop", "1,0,0,0,1,1", in},
		{"gsplat", "-max-scale", "0.5", in},
		{"gsplat", "-mesh-res", "4", in},
	} {
		if code := cliassetgraph.Run(bad, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d", bad, code, clicore.ExitUsage)
		}
	}
	// A crop that keeps nothing fails rather than writing an empty cloud.
	stdout.Reset()
	if code := cliassetgraph.Run([]string{"gsplat", "-json", "-crop", "10,10,10,11,11,11", "-o", filepath.Join(dir, "none.ply"), in}, nil, &stdout, &stderr); code != clicore.ExitFailed || !strings.Contains(stdout.String(), "no splats are left") {
		t.Fatalf("empty crop exit %d: %s", code, stdout.String())
	}
}

func TestConvertPLY(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "tri.ply")
	src := "ply\nformat ascii 1.0\nelement vertex 4\nproperty float x\nproperty float y\nproperty float z\nproperty uchar red\nproperty uchar green\nproperty uchar blue\nelement face 1\nproperty list uchar int vertex_indices\nend_header\n0 0 0 255 0 0\n1 0 0 0 255 0\n1 1 0 0 0 255\n0 1 0 255 255 255\n4 0 1 2 3\n"
	if err := os.WriteFile(in, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"convert", "-json", in}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("exit %d: %s %s", code, stdout.String(), stderr.String())
	}
	var doc cliassemble3.ConvertResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil || doc.PLY == nil || doc.PLY.Triangles != 2 || !doc.PLY.Colors || doc.Output != filepath.Join(dir, "tri.glb") {
		t.Fatalf("doc %s err %v", stdout.String(), err)
	}
	// kiln mesh reads it as any model.
	stdout.Reset()
	if code := cliassetgraph.Run([]string{"mesh", "-json", "-o", filepath.Join(dir, "tri.obj"), in}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("mesh exit %d: %s %s", code, stdout.String(), stderr.String())
	}

	// A point cloud is refused with the reason.
	cloud := filepath.Join(dir, "cloud.ply")
	writeTestSplats(t, cloud)
	stdout.Reset()
	if code := cliassetgraph.Run([]string{"convert", "-json", cloud}, nil, &stdout, &stderr); code != clicore.ExitFailed || !strings.Contains(stdout.String(), "kiln gsplat -mesh") {
		t.Fatalf("splat convert exit %d: %s", code, stdout.String())
	}
}
