package meshtr

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mtrnWriteTestBoxGLB(t *testing.T, path string) {
	t.Helper()
	minP := math3d.Vec3{X: 0, Y: 0, Z: 0}
	maxP := math3d.Vec3{X: 100, Y: 200, Z: 50}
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
	_ = m.GenerateTangents()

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

func TestMeshTransformCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop-cm.glb")
	outPath := filepath.Join(dir, "prop-out.glb")
	mtrnWriteTestBoxGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshtransform", inPath,
		"-units", "cm-to-m",
		"-axis-convert", "z-up-to-y-up",
		"-scale", "-1,1,1",
		"-rotate", "0,90,0",
		"-translate", "1,5,2",
		"-ground",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtransform exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtrnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshtransform" || doc.Output != outPath ||
		!doc.WindingFlipped || doc.Vertices != 24 || doc.Triangles != 12 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.Determinant+1e-6) > 1e-12 {
		t.Fatalf("unexpected determinant: %g", doc.Determinant)
	}
	if math.Abs(doc.BoundsAfterMin[1]) > 1e-5 {
		t.Fatalf("expected grounded BoundsAfterMin[1]==0, got %+v", doc.BoundsAfterMin)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with single uniform float scale.
	outPlain := filepath.Join(dir, "prop-uniform.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshtransform", inPath,
		"-scale", "0.01",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtransform plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "windingFlipped=false") || strings.Contains(stdout.String(), "pivot=") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	// Feet to metres about the bottom center, turned a quarter by the cardinal preset: X and Z swap and shrink by 0.3048 around X=50, Z=25, and the box still rests on Y=0.
	outPivot := filepath.Join(dir, "prop-pivot.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshtransform", inPath,
		"-units", "ft-to-m",
		"-axis-convert", "quarter-y",
		"-pivot", "bottom-center",
		"-json",
		"-o", outPivot,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtransform pivot exit %d, stderr=%s", code, stderr.String())
	}
	doc = mtrnResult{}
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if doc.Pivot != "bottom-center" || doc.PivotPoint == nil || *doc.PivotPoint != [3]float64{50, 0, 25} {
		t.Fatalf("unexpected pivot in %+v", doc)
	}
	ft := 0.3048
	wantMin := [3]float64{50 - 25*ft, 0, 25 - 50*ft}
	wantMax := [3]float64{50 + 25*ft, 200 * ft, 25 + 50*ft}
	for k := range 3 {
		if math.Abs(doc.BoundsAfterMin[k]-wantMin[k]) > 1e-4 || math.Abs(doc.BoundsAfterMax[k]-wantMax[k]) > 1e-4 {
			t.Fatalf("bounds after %v..%v, want %v..%v", doc.BoundsAfterMin, doc.BoundsAfterMax, wantMin, wantMax)
		}
	}
	stdout.Reset()
	if code := Run([]string{"meshtransform", inPath, "-pivot", "center", "-scale", "2", "-o", outPivot}, nil, &stdout, &stderr); code != ExitOK || !strings.Contains(stdout.String(), "pivot=center") {
		t.Fatalf("meshtransform -pivot center exit %d, stdout=%q", code, stdout.String())
	}
}

func TestMeshTransformCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "out.glb")
	mtrnWriteTestBoxGLB(t, inPath)

	cases := [][]string{
		{"meshtransform"},
		{"meshtransform", inPath},
		{"meshtransform", inPath, "-axis-convert", "invalid", "-o", outPath},
		{"meshtransform", inPath, "-units", "km-to-m", "-o", outPath},
		{"meshtransform", inPath, "-scale", "0", "-o", outPath},
		{"meshtransform", inPath, "-scale", "1,0,1", "-o", outPath},
		{"meshtransform", inPath, "-scale", "1,2", "-o", outPath},
		{"meshtransform", inPath, "-scale", "NaN", "-o", outPath},
		{"meshtransform", inPath, "-translate", "1,2", "-o", outPath},
		{"meshtransform", inPath, "-rotate", "0,Inf,0", "-o", outPath},
		{"meshtransform", inPath, "-pivot", "top-center", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
