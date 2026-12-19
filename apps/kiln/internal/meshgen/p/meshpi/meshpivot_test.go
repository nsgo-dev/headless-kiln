package meshpi

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshpotion"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

func mpvtWriteTestBoxGLB(t *testing.T, path string) {
	t.Helper()
	minP := math3d.Vec3{X: 2, Y: 1, Z: -3}
	maxP := math3d.Vec3{X: 4, Y: 5, Z: -1}
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: maxP.Z}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: minP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: minP.X, Y: maxP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: minP.X, Y: minP.Y, Z: maxP.Z}}},
	}
	m := render3d.Mesh{}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i % 2), Y: float32(i / 2)})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("prop")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "prop",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "crate",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.5, Z: 0.4, W: 1},
							Roughness: 0.6,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func TestMeshPivotCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "prop-grounded.glb")
	mpvtWriteTestBoxGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshpivot", inPath,
		"-preset", "bottom-center",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshpivot exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mpvtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshpivot" || doc.Output != outPath ||
		doc.Preset != authormeshpotion.MeshPivotBottomCenter || doc.Vertices != 24 || doc.Primitives != 1 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.MinAfter[1]) > 1e-5 || math.Abs(doc.Delta[0]+3) > 1e-5 || math.Abs(doc.Delta[1]+1) > 1e-5 || math.Abs(doc.Delta[2]-2) > 1e-5 {
		t.Fatalf("unexpected bounds/delta: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with custom pivot and fine offset.
	outCustom := filepath.Join(dir, "prop-custom.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshpivot", inPath,
		"-preset", "custom",
		"-x", "2", "-y", "1", "-z", "-3",
		"-offset-y", "0.5",
		"-o", outCustom,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshpivot custom exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCustom) || !strings.Contains(stdout.String(), "preset=custom") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshPivotCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "out.glb")
	mpvtWriteTestBoxGLB(t, inPath)

	cases := [][]string{
		{"meshpivot"},
		{"meshpivot", inPath},
		{"meshpivot", inPath, "-preset", "invalid", "-o", outPath},
		{"meshpivot", inPath, "-preset", "", "-o", outPath},
		{"meshpivot", inPath, "-x", "NaN", "-o", outPath},
		{"meshpivot", inPath, "-offset-z", "Inf", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
