package meshwa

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

func mwavWriteTestGridGLB(t *testing.T, path string) {
	t.Helper()
	nx, nz := 8, 8
	cols, rows := nx+1, nz+1
	positions := make([]math3d.Vec3, 0, cols*rows)
	normals := make([]math3d.Vec3, 0, cols*rows)
	uvs := make([]math3d.Vec2, 0, cols*rows)
	for iz := range rows {
		fz := float64(iz) / float64(nz)
		z := (fz - 0.5) * 4.0
		for ix := range cols {
			fx := float64(ix) / float64(nx)
			x := (fx - 0.5) * 4.0
			positions = append(positions, math3d.Vec3{X: float32(x), Y: 0, Z: float32(z)})
			normals = append(normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
			uvs = append(uvs, math3d.Vec2{X: float32(fx), Y: float32(fz)})
		}
	}
	indices := make([]uint32, 0, nx*nz*6)
	for iz := range nz {
		for ix := range nx {
			i0 := uint32(iz*cols + ix)
			i1 := i0 + 1
			i2 := i0 + uint32(cols)
			i3 := i2 + 1
			indices = append(indices, i0, i2, i1, i1, i2, i3)
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("ocean")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ocean": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "ocean",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "ocean_mat",
							BaseColor: math3d.Vec4{X: 0.1, Y: 0.35, Z: 0.65, W: 1},
							Roughness: 0.25,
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

func TestMeshWaveCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "ocean.glb")
	outPath := filepath.Join(dir, "ocean-wave.glb")
	mwavWriteTestGridGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshwave", inPath,
		"-mode", "radial",
		"-axis", "y",
		"-amplitude", "0.25",
		"-wavelength", "2.0",
		"-phase", "0",
		"-falloff", "2.5",
		"-pin-borders",
		"-recompute-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshwave exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwavResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshwave" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.VerticesProcessed != 81 ||
		doc.VerticesPinned != 32 || doc.Mode != "radial" || doc.Axis != "y" ||
		math.Abs(doc.Amplitude-0.25) > 1e-9 || math.Abs(doc.Wavelength-2.0) > 1e-9 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MaxDisplacement < 0.24 || doc.MaxDisplacement > 0.26 {
		t.Fatalf("unexpected MaxDisplacement=%v, want ~0.25", doc.MaxDisplacement)
	}
	if doc.BoundsMax[1] < 0.24 {
		t.Fatalf("expected positive Y wave crest in BoundsMax[1], got %v", doc.BoundsMax[1])
	}

	// Verify output GLB parses cleanly and preserves materials and updated accessor bounds.
	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	parsed, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load output glb: %v", err)
	}
	if len(parsed.Meshes) != 1 || len(parsed.Materials) != 1 {
		t.Fatalf("expected 1 mesh and 1 material, got meshes=%d materials=%d", len(parsed.Meshes), len(parsed.Materials))
	}

	// Plain-text mode smoke check with linear mode.
	outLinear := filepath.Join(dir, "ocean-linear.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshwave", inPath,
		"-mode", "linear",
		"-axis", "y",
		"-wave-axis", "z",
		"-amplitude", "0.15",
		"-wavelength", "1.5",
		"-o", outLinear,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshwave linear exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLinear) || !strings.Contains(stdout.String(), "mode=linear") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestMeshWaveCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	mwavWriteTestGridGLB(t, inPath)
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshwave"},
		{"meshwave", inPath},
		{"meshwave", inPath, "-mode", "vortex", "-o", outPath},
		{"meshwave", inPath, "-axis", "w", "-o", outPath},
		{"meshwave", inPath, "-mode", "linear", "-axis", "y", "-wave-axis", "y", "-o", outPath},
		{"meshwave", inPath, "-wavelength", "0", "-o", outPath},
		{"meshwave", inPath, "-falloff", "-1", "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file should return a non-zero non-usage exit code.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshwave", filepath.Join(dir, "missing.glb"), "-o", outPath}, nil, &stdout, &stderr); code == ExitOK || code == ExitUsage {
		t.Fatalf("missing input: got exit %d, want runtime failure", code)
	}
}
