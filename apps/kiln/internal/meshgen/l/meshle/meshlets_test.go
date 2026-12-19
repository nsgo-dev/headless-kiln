package meshle

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// meshletsWriteGrid writes a 12 x 12 quad grid as a GLB.
func meshletsWriteGrid(t *testing.T, path string) {
	t.Helper()
	const n = 12
	var m render3d.Mesh
	for z := 0; z <= n; z++ {
		for x := 0; x <= n; x++ {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x), Z: float32(z)})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
		}
	}
	for z := range uint32(n) {
		for x := range uint32(n) {
			a, b, c, d := z*(n+1)+x, z*(n+1)+x+1, (z+1)*(n+1)+x, (z+1)*(n+1)+x+1
			m.Indices = append(m.Indices, a, c, b, b, c, d)
		}
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("grid")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"grid": node},
		Drawables: []*scenemodel.Drawable{{
			Node: node, Object: "grid",
			Parts: []scenemodel.Part{{Mesh: m, Material: scenemodel.Material{Name: "mat", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, Roughness: 0.5}}},
		}},
		Meshes: 1, Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestMeshletsCLI(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "grid.glb")
	meshletsWriteGrid(t, in)
	colors := filepath.Join(dir, "grid.colors.glb")

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshlets", in, "-max-vertices", "32", "-max-triangles", "48", "-lod", "-colors", colors, "-json"}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshlets exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc meshletsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	want := filepath.Join(dir, "grid.meshlets.json")
	if !doc.OK || doc.Command != "meshlets" || doc.Output != want || doc.Triangles != 12*12*2 || doc.Meshlets < 288/48 || doc.LOD == nil || doc.Colors != colors {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	for _, p := range []string{want, colors} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}

	stdout.Reset()
	if code := Run([]string{"meshlets", in, "-max-triangles", "126"}, nil, &stdout, &stderr); code == ExitOK {
		t.Fatal("-max-triangles 126 accepted")
	}
}
