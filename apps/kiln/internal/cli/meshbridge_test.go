package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func mbrgCLIMakeHalfCylinder(cx, cz, radius, capY, openY float64, sides int) render3d.Mesh {
	var pos []math3d.Vec3
	var norm []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	for i := 0; i < sides; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(sides)
		c, s := math.Cos(theta), math.Sin(theta)
		pos = append(pos, math3d.Vec3{X: float32(cx + radius*c), Y: float32(capY), Z: float32(cz + radius*s)})
		norm = append(norm, math3d.Vec3{X: float32(c), Y: 0, Z: float32(s)})
		uvs = append(uvs, math3d.Vec2{X: float32(i) / float32(sides), Y: 0})
	}
	for i := 0; i < sides; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(sides)
		c, s := math.Cos(theta), math.Sin(theta)
		pos = append(pos, math3d.Vec3{X: float32(cx + radius*c), Y: float32(openY), Z: float32(cz + radius*s)})
		norm = append(norm, math3d.Vec3{X: float32(c), Y: 0, Z: float32(s)})
		uvs = append(uvs, math3d.Vec2{X: float32(i) / float32(sides), Y: 1})
	}

	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		c0, c1 := uint32(i), uint32(next)
		o0, o1 := uint32(sides+i), uint32(sides+next)
		if openY > capY {
			indices = append(indices, c0, o0, o1, c0, o1, c1)
		} else {
			indices = append(indices, c0, o1, o0, c0, c1, o1)
		}
	}

	capCenter := uint32(len(pos))
	capNY := float32(-1)
	if openY < capY {
		capNY = 1
	}
	pos = append(pos, math3d.Vec3{X: float32(cx), Y: float32(capY), Z: float32(cz)})
	norm = append(norm, math3d.Vec3{X: 0, Y: capNY, Z: 0})
	uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 0.5})

	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		c0, c1 := uint32(i), uint32(next)
		if openY > capY {
			indices = append(indices, capCenter, c0, c1)
		} else {
			indices = append(indices, capCenter, c1, c0)
		}
	}

	return render3d.Mesh{
		Positions: pos,
		Normals:   norm,
		UVs:       uvs,
		Indices:   indices,
	}
}

func mbrgCLIWriteTwoRingsGLB(t *testing.T, path string, sides int) {
	t.Helper()
	bot := mbrgCLIMakeHalfCylinder(0, 0, 1.0, -1.0, 0.0, sides)
	top := mbrgCLIMakeHalfCylinder(0, 0, 1.0, 3.0, 2.0, sides)

	merged := bot
	base := uint32(len(merged.Positions))
	merged.Positions = append(merged.Positions, top.Positions...)
	merged.Normals = append(merged.Normals, top.Normals...)
	merged.UVs = append(merged.UVs, top.UVs...)
	for _, idx := range top.Indices {
		merged.Indices = append(merged.Indices, base+idx)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("pipes")
	root.AddChild(node)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pipes": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "pipes",
				Parts: []scenemodel.Part{
					{
						Mesh:       merged,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "pipe",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.65, W: 1},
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
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func TestMeshBridgeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rings.glb")
	outPath := filepath.Join(dir, "bridged.glb")
	mbrgCLIWriteTwoRingsGLB(t, inPath, 12)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshbridge", inPath,
		"-segments", "4",
		"-smooth", "0.5",
		"-twist", "1",
		"-recompute-normals=true",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbridge exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbrgResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshbridge" || doc.Output != outPath ||
		doc.DetectedLoops != 2 || doc.BridgedPairs != 1 || doc.AddedTriangles != 96 ||
		doc.OutputTriangles != doc.InputTriangles+96 || doc.Segments != 4 ||
		math.Abs(doc.Smooth-0.5) > 1e-6 || doc.Twist != 1 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run.
	outPlain := filepath.Join(dir, "bridged-plain.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshbridge", inPath,
		"-segments", "1",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbridge plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "+24 tris") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBridgeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rings.glb")
	outPath := filepath.Join(dir, "out.glb")
	mbrgCLIWriteTwoRingsGLB(t, inPath, 12)

	cases := [][]string{
		{"meshbridge"},
		{"meshbridge", inPath},
		{"meshbridge", inPath, "-segments", "0", "-o", outPath},
		{"meshbridge", inPath, "-segments", "65", "-o", outPath},
		{"meshbridge", inPath, "-smooth", "1.5", "-o", outPath},
		{"meshbridge", inPath, "-smooth", "-1.5", "-o", outPath},
		{"meshbridge", inPath, "-smooth", "NaN", "-o", outPath},
	}
	for i, args := range cases {
		var stdout, stderr bytes.Buffer
		code := Run(args, nil, &stdout, &stderr)
		if code != ExitUsage {
			t.Fatalf("case %d (%v): expected ExitUsage (%d), got %d (stderr=%s)", i, args, ExitUsage, code, stderr.String())
		}
	}

	// Missing input file should return ExitFailed and valid JSON failure envelope with -json.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"meshbridge", filepath.Join(dir, "missing.glb"), "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing file: expected ExitFailed, got %d", code)
	}
	var doc result
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if doc.OK || doc.Command != "meshbridge" || doc.Error == "" {
		t.Fatalf("unexpected failure json doc: %+v", doc)
	}
}
