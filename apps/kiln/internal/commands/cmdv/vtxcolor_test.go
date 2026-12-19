package cmdv

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func vtxcolWriteTestBoxGLB(t *testing.T, path string) {
	t.Helper()
	type face struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 2, Z: 1}, {X: 0, Y: 2, Z: 1}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 1, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 0, Y: 2, Z: 0}, {X: 1, Y: 2, Z: 0}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 1, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 2, Z: 0}, {X: 1, Y: 2, Z: 1}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 2, Z: 1}, {X: 0, Y: 2, Z: 0}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: 0, Y: 2, Z: 1}, {X: 1, Y: 2, Z: 1}, {X: 1, Y: 2, Z: 0}, {X: 0, Y: 2, Z: 0}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}}},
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
	node := scene3d.NewNode("box")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "box",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat0",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.5,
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
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write box glb: %v", err)
	}
}

func TestVtxColorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	pass1Path := filepath.Join(dir, "box-r.glb")
	pass2Path := filepath.Join(dir, "box-rg.glb")
	vtxcolWriteTestBoxGLB(t, inPath)

	// Pass 1: paint height into R channel with JSON report.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"vtxcolor", inPath,
		"-mode", "height",
		"-channel", "r",
		"-axis", "y",
		"-json",
		"-o", pass1Path,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("vtxcolor pass1 exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc vtxcolResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "vtxcolor" || doc.Output != pass1Path ||
		doc.Vertices != 24 || doc.Primitives != 1 || doc.Mode != "height" || doc.Channel != "r" {
		t.Fatalf("unexpected json report: %+v", doc)
	}
	if math.Abs(doc.MinRGBA[0]-0) > 1e-5 || math.Abs(doc.MaxRGBA[0]-1) > 1e-5 {
		t.Fatalf("expected R range [0,1], got [%v,%v]", doc.MinRGBA[0], doc.MaxRGBA[0])
	}

	// Pass 2: paint slope into G channel and verify R is preserved on disk.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"vtxcolor", pass1Path,
		"-mode", "slope",
		"-channel", "g",
		"-blend", "replace",
		"-opacity", "1",
		"-o", pass2Path,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("vtxcolor pass2 exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	outBytes, err := os.ReadFile(pass2Path)
	if err != nil {
		t.Fatalf("read pass2: %v", err)
	}
	loaded, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load pass2: %v", err)
	}
	prim := loaded.Meshes[0].Primitives[0]
	if len(prim.Colors0) != 24 {
		t.Fatalf("COLOR_0 len = %d, want 24", len(prim.Colors0))
	}
	for i, pos := range prim.Positions {
		c := prim.Colors0[i]
		wantR := float64(pos.Y) / 2.0
		if math.Abs(float64(c.X)-wantR) > 1e-4 {
			t.Fatalf("v[%d] preserved R = %v, want %v", i, c.X, wantR)
		}
	}
}

func TestVtxColorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outPath := filepath.Join(dir, "out.glb")
	vtxcolWriteTestBoxGLB(t, inPath)

	cases := [][]string{
		{"vtxcolor"},
		{"vtxcolor", inPath},
		{"vtxcolor", inPath, "-mode", "invalid", "-o", outPath},
		{"vtxcolor", inPath, "-channel", "invalid", "-o", outPath},
		{"vtxcolor", inPath, "-blend", "invalid", "-o", outPath},
		{"vtxcolor", inPath, "-opacity", "2.0", "-o", outPath},
		{"vtxcolor", inPath, "-color-a", "nothex", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}
}
