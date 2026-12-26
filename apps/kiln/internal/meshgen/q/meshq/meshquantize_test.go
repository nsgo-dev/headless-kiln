package meshq

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mqntWriteTestSphereGLB(t *testing.T, path string) {
	t.Helper()
	const (
		rings    = 10
		segments = 20
	)
	var positions []math3d.Vec3
	var normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sinP := math.Sin(phi)
		cosP := math.Cos(phi)
		for s := 0; s <= segments; s++ {
			u := float64(s) / float64(segments)
			theta := u * 2.0 * math.Pi
			nx := sinP * math.Cos(theta)
			ny := cosP
			nz := sinP * math.Sin(theta)
			positions = append(positions, math3d.Vec3{
				X: float32(nx),
				Y: float32(ny),
				Z: float32(nz),
			})
			normals = append(normals, math3d.Vec3{
				X: float32(nx),
				Y: float32(ny),
				Z: float32(nz),
			})
			uvs = append(uvs, math3d.Vec2{
				X: float32(u),
				Y: float32(v),
			})
		}
	}

	stride := uint32(segments + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < segments; s++ {
			a := uint32(r)*stride + uint32(s)
			b := a + 1
			c := a + stride
			d := c + 1
			if r != 0 {
				indices = append(indices, a, c, b)
			}
			if r != rings-1 {
				indices = append(indices, b, c, d)
			}
		}
	}

	m := render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("sphere")
	root.AddChild(node)
	node.LocalBounds = m.Bounds()
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"sphere": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "sphere",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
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
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func TestMeshQuantizeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	outPath := filepath.Join(dir, "sphere-q.glb")
	mqntWriteTestSphereGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshquantize", inPath,
		"-pos-bits", "5",
		"-uv-bits", "8",
		"-drop-degenerate",
		"-recalc-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshquantize exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mqntResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshquantize" || doc.Output != outPath ||
		doc.PosBits != 5 || doc.UVBits != 8 || doc.Vertices == 0 || doc.OutputTriangles == 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MaxPosError <= 0 || doc.RMSPosError <= 0 {
		t.Fatalf("expected non-zero quantization error, got max=%g rms=%g", doc.MaxPosError, doc.RMSPosError)
	}
	if doc.MaxUVError > 0.5/255.0+1e-6 {
		t.Fatalf("unexpected MaxUVError %g", doc.MaxUVError)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	loaded, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(loaded.Meshes) == 0 || len(loaded.Meshes[0].Primitives) == 0 {
		t.Fatalf("reloaded GLB missing mesh primitives")
	}

	// Plain text run with explicit world grid step.
	outGrid := filepath.Join(dir, "sphere-grid.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshquantize", inPath,
		"-grid", "0.25",
		"-o", outGrid,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshquantize grid exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outGrid) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
}

func TestMeshQuantizeCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sphere.glb")
	outPath := filepath.Join(dir, "out.glb")
	mqntWriteTestSphereGLB(t, inPath)

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"missing input", []string{"meshquantize", "-o", outPath}, ExitUsage},
		{"missing -o", []string{"meshquantize", inPath}, ExitUsage},
		{"pos-bits out of range", []string{"meshquantize", inPath, "-pos-bits", "17", "-o", outPath}, ExitUsage},
		{"negative grid", []string{"meshquantize", inPath, "-grid", "-0.5", "-o", outPath}, ExitUsage},
		{"uv-bits out of range", []string{"meshquantize", inPath, "-uv-bits", "-1", "-o", outPath}, ExitUsage},
		{"axes without grid", []string{"meshquantize", inPath, "-axes", "xz", "-o", outPath}, ExitUsage},
		{"unknown axis", []string{"meshquantize", inPath, "-grid", "0.1", "-axes", "xw", "-o", outPath}, ExitUsage},
		{"mode without a step", []string{"meshquantize", inPath, "-mode", "floor", "-o", outPath}, ExitUsage},
		{"unknown mode", []string{"meshquantize", inPath, "-grid", "0.1", "-mode", "up", "-o", outPath}, ExitUsage},
		{"uv-grid with texel-size", []string{"meshquantize", inPath, "-uv-grid", "0.1", "-texel-size", "64", "-o", outPath}, ExitUsage},
		{"uv-grid with uv-bits", []string{"meshquantize", inPath, "-uv-grid", "0.1", "-uv-bits", "8", "-o", outPath}, ExitUsage},
		{"negative texel-size", []string{"meshquantize", inPath, "-texel-size", "-64", "-o", outPath}, ExitUsage},
		{"smooth-seams without recalc-normals", []string{"meshquantize", inPath, "-smooth-seams", "-o", outPath}, ExitUsage},
		{"not a mesh format", []string{"meshquantize", inPath, "-o", filepath.Join(dir, "out.png")}, ExitUsage},
		{"missing file", []string{"meshquantize", filepath.Join(dir, "nope.glb"), "-o", outPath}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != tc.want {
				t.Fatalf("args=%v exit %d, want %d (stderr=%s)", tc.args, code, tc.want, stderr.String())
			}
		})
	}
}
