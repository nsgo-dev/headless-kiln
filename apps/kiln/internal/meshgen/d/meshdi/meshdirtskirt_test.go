package meshdi

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

// mdirtWriteBoxGLB writes a box from (x0, y0, z0) to (x1, y1, z1) as a .glb.
func mdirtWriteBoxGLB(t *testing.T, path string, x0, y0, z0, x1, y1, z1 float32) {
	t.Helper()
	pos := []math3d.Vec3{
		{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0},
		{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1},
	}
	idx := []uint32{0, 1, 5, 0, 5, 4, 3, 7, 6, 3, 6, 2, 4, 5, 6, 4, 6, 7, 1, 0, 3, 1, 3, 2, 5, 1, 2, 5, 2, 6, 0, 4, 7, 0, 7, 3}
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("box")
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "box",
			Parts: []scenemodel.Part{{
				Mesh:     render3d.Mesh{Positions: pos, Indices: idx},
				Material: scenemodel.Material{Name: "stone", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Roughness: 0.8},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMeshDirtSkirtCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "rock.glb")
	out := filepath.Join(dir, "rock-skirt.glb")
	mdirtWriteBoxGLB(t, in, -0.5, -0.1, -0.5, 0.5, 1, 0.5)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshdirtskirt", "-width", "0.4", "-segments", "3", "-json", "-o", out, in}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr %s, stdout %s", code, stderr.String(), stdout.String())
	}
	var doc mdirtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshdirtskirt" || doc.Output != out || doc.GroundKind != "plane" || doc.Contours != 1 ||
		doc.ClosedStrips != 1 || doc.Segments != 3 || doc.Width != 0.4 || doc.Triangles == 0 || len(doc.Diagnostics) != 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatal(err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshdirtskirt", "-only", "-uv", "world", "-o", filepath.Join(dir, "only.glb"), in}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "only.glb") || !strings.Contains(stdout.String(), "strips=1") {
		t.Fatalf("stdout %q", stdout.String())
	}

	// Lifted off the ground: a warning, exit 0 and no file.
	stdout.Reset()
	stderr.Reset()
	none := filepath.Join(dir, "none.glb")
	if code := Run([]string{"meshdirtskirt", "-y", "-1", "-json", "-o", none, in}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	doc = mdirtResult{}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.OK || doc.Output != "" || len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeSkirtNoContact {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if _, err := os.Stat(none); !os.IsNotExist(err) {
		t.Fatalf("wrote %s for an object off the ground", none)
	}
}

func TestMeshDirtSkirtCLIErrors(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "rock.glb")
	mdirtWriteBoxGLB(t, in, -0.5, -0.1, -0.5, 0.5, 1, 0.5)
	out := filepath.Join(dir, "out.glb")
	for _, args := range [][]string{
		{"meshdirtskirt", in},
		{"meshdirtskirt", "-o", out},
		{"meshdirtskirt", "-width", "0", "-o", out, in},
		{"meshdirtskirt", "-segments", "0", "-o", out, in},
		{"meshdirtskirt", "-contact", "-1", "-o", out, in},
		{"meshdirtskirt", "-lift", "-0.1", "-o", out, in},
		{"meshdirtskirt", "-uv", "box", "-o", out, in},
		{"meshdirtskirt", "-color", "brown", "-o", out, in},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("%v: exit %d, want usage; stderr %s", args, code, stderr.String())
		}
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshdirtskirt", "-ground", filepath.Join(dir, "missing.glb"), "-o", out, in}, nil, &stdout, &stderr); code != ExitFailed {
		t.Errorf("missing ground: exit %d, want failure; stderr %s", code, stderr.String())
	}
}
