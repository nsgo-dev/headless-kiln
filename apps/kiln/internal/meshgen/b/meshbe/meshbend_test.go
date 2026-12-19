package meshbe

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

func mbndWriteTestBridgeGLB(t *testing.T, path string) {
	t.Helper()
	const (
		segs   = 24
		length = 4.0
		thick  = 0.2
	)
	halfL := 0.5 * length
	halfT := 0.5 * thick

	positions := make([]math3d.Vec3, 0, (segs+1)*4)
	for s := 0; s <= segs; s++ {
		x := float32(-halfL + (float64(s)/float64(segs))*length)
		ht := float32(halfT)
		positions = append(positions,
			math3d.Vec3{X: x, Y: -ht, Z: -ht},
			math3d.Vec3{X: x, Y: +ht, Z: -ht},
			math3d.Vec3{X: x, Y: +ht, Z: +ht},
			math3d.Vec3{X: x, Y: -ht, Z: +ht},
		)
	}
	var indices []uint32
	for s := 0; s < segs; s++ {
		b0 := uint32(s * 4)
		b1 := uint32((s + 1) * 4)
		for side := uint32(0); side < 4; side++ {
			next := (side + 1) % 4
			indices = append(indices, b0+side, b1+side, b1+next, b0+side, b1+next, b0+next)
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("bridge")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"bridge": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "bridge",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "stone",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1},
							Roughness: 0.85,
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

func TestMeshBendCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "bridge.glb")
	outPath := filepath.Join(dir, "bridge-bent.glb")
	mbndWriteTestBridgeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshbend", inPath,
		"-axis", "x",
		"-bend-axis", "y",
		"-angle", "90",
		"-limit-min", "0.1",
		"-limit-max", "0.9",
		"-recompute-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbend exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbndArcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshbend" {
		t.Fatalf("unexpected envelope: %+v", doc.Result)
	}
	if doc.PrimitivesProcessed != 1 || doc.VerticesProcessed < 25*4 {
		t.Fatalf("unexpected counts: %+v", doc.MeshBendReport)
	}
	if doc.Axis != "x" || doc.BendAxis != "y" || doc.AngleDeg != 90 {
		t.Fatalf("unexpected axis/angle: %+v", doc.MeshBendReport)
	}
	if math.Abs(doc.LimitMin-0.1) > 1e-9 || math.Abs(doc.LimitMax-0.9) > 1e-9 {
		t.Fatalf("unexpected limits: %+v", doc.MeshBendReport)
	}
	wantRadius := (4.0 * 0.8) / (math.Pi / 2.0)
	if math.Abs(doc.Radius-wantRadius) > 1e-3 {
		t.Fatalf("radius got %.4f want %.4f", doc.Radius, wantRadius)
	}
	if doc.MaxDisplacement <= 0.1 {
		t.Fatalf("expected significant maxDisplacement, got %.4f", doc.MaxDisplacement)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	gdoc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(gdoc.Meshes) == 0 || len(gdoc.Meshes[0].Primitives) == 0 {
		t.Fatalf("output GLB missing mesh primitives")
	}
}

func TestMeshBendCLIPlainOutput(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "bridge.glb")
	outPath := filepath.Join(dir, "bridge-arc.glb")
	mbndWriteTestBridgeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshbend", inPath,
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbend plain exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "axis=x->y") || !strings.Contains(stdout.String(), "angle=90deg") {
		t.Fatalf("unexpected plain output: %q", stdout.String())
	}
}

func TestMeshBendCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "bridge.glb")
	outPath := filepath.Join(dir, "out.glb")
	mbndWriteTestBridgeGLB(t, inPath)

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{
			name:     "missing input",
			args:     []string{"meshbend", "-o", outPath},
			wantCode: ExitUsage,
		},
		{
			name:     "missing output",
			args:     []string{"meshbend", inPath},
			wantCode: ExitUsage,
		},
		{
			name:     "same axis and bend-axis",
			args:     []string{"meshbend", inPath, "-axis", "x", "-bend-axis", "x", "-o", outPath},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid axis",
			args:     []string{"meshbend", inPath, "-axis", "q", "-o", outPath},
			wantCode: ExitUsage,
		},
		{
			name:     "angle out of range",
			args:     []string{"meshbend", inPath, "-angle", "400", "-o", outPath},
			wantCode: ExitUsage,
		},
		{
			name:     "invalid limits",
			args:     []string{"meshbend", inPath, "-limit-min", "0.8", "-limit-max", "0.2", "-o", outPath},
			wantCode: ExitUsage,
		},
		{
			name:     "missing file with json",
			args:     []string{"meshbend", filepath.Join(dir, "missing.glb"), "-o", outPath, "-json"},
			wantCode: ExitFailed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Fatalf("code=%d want=%d stderr=%s stdout=%s", code, tc.wantCode, stderr.String(), stdout.String())
			}
			for _, a := range tc.args {
				if a == "-json" {
					var env clikit.Result
					if err := json.Unmarshal(stdout.Bytes(), &env); err != nil {
						t.Fatalf("expected valid json failure envelope, got %q (%v)", stdout.String(), err)
					}
					if env.OK || env.Command != "meshbend" || env.Error == "" {
						t.Fatalf("unexpected json failure envelope: %+v", env)
					}
				}
			}
		})
	}
}
