package meshme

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

func mmrgModCLIWriteBoxGLB(t *testing.T, path, matName string, baseColor math3d.Vec4, minX, minY, minZ, maxX, maxY, maxZ float32) {
	t.Helper()
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: minX, Y: minY, Z: minZ},
			{X: maxX, Y: minY, Z: minZ},
			{X: maxX, Y: maxY, Z: minZ},
			{X: minX, Y: maxY, Z: minZ},
			{X: minX, Y: minY, Z: maxZ},
			{X: maxX, Y: minY, Z: maxZ},
			{X: maxX, Y: maxY, Z: maxZ},
			{X: minX, Y: maxY, Z: maxZ},
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
		},
		Indices: []uint32{
			0, 1, 2, 0, 2, 3,
			4, 6, 5, 4, 7, 6,
		},
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("piece")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"piece": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "piece",
			Parts: []scenemodel.Part{{
				Mesh:       m,
				MeshID:     0,
				MaterialID: 0,
				Material: scenemodel.Material{
					Name:      matName,
					BaseColor: baseColor,
					Roughness: 0.6,
				},
			}},
		}},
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

func TestMeshMergeCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inA := filepath.Join(dir, "wall_a.glb")
	inB := filepath.Join(dir, "wall_b.glb")
	inC := filepath.Join(dir, "trim_c.glb")
	outBatched := filepath.Join(dir, "batched.glb")
	outSeparate := filepath.Join(dir, "separate.glb")

	stone := math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.68, W: 1}
	gold := math3d.Vec4{X: 0.9, Y: 0.75, Z: 0.2, W: 1}
	mmrgModCLIWriteBoxGLB(t, inA, "stone", stone, 0, 1, 0, 1, 2, 1)
	mmrgModCLIWriteBoxGLB(t, inB, "stone", stone, 0, 1, 0, 1, 2, 1)
	mmrgModCLIWriteBoxGLB(t, inC, "gold", gold, 0, 1, 0, 1, 2, 1)

	// 1. Batched merge with spacing, recenter, dedup-verts, recompute-normals and -json.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshmerge", inA, inB, inC,
		"-spacing", "0.5",
		"-recenter",
		"-dedup-verts",
		"-recompute-normals",
		"-json",
		"-o", outBatched,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmerge batched exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mmrgModResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshmerge" || doc.Output != outBatched {
		t.Fatalf("unexpected envelope: %+v", doc)
	}
	if doc.InputFiles != 3 || doc.InputSubmeshes != 3 || doc.OutputSubmeshes != 2 || doc.DrawCallsSaved != 1 || doc.TotalTriangles != 12 || !doc.BatchByMaterial {
		t.Fatalf("unexpected batched report: %+v", doc.MeshMergeModReport)
	}
	cx := (doc.BoundsMin[0] + doc.BoundsMax[0]) * 0.5
	cz := (doc.BoundsMin[2] + doc.BoundsMax[2]) * 0.5
	if math.Abs(cx) > 1e-5 || math.Abs(cz) > 1e-5 || math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected recentered bounds, got min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	raw, err := os.ReadFile(outBatched)
	if err != nil {
		t.Fatalf("read batched glb: %v", err)
	}
	parsed, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load batched glb: %v", err)
	}
	if len(parsed.Meshes) == 0 {
		t.Fatal("expected meshes in output GLB")
	}

	// 2. Non-batched merge with -batch-by-material=false and plain text output.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshmerge", inA, inB,
		"-batch-by-material=false",
		"-o", outSeparate,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshmerge separate exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "2 -> 2 submeshes") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestMeshMergeCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inA := filepath.Join(dir, "a.glb")
	out := filepath.Join(dir, "out.glb")
	mmrgModCLIWriteBoxGLB(t, inA, "stone", math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, 0, 0, 0, 1, 1, 1)

	cases := []struct {
		name string
		args []string
		want int
	}{
		{
			name: "no inputs",
			args: []string{"meshmerge", "-o", out},
			want: ExitUsage,
		},
		{
			name: "missing -o",
			args: []string{"meshmerge", inA},
			want: ExitUsage,
		},
		{
			name: "negative spacing",
			args: []string{"meshmerge", inA, "-spacing", "-1", "-o", out},
			want: ExitUsage,
		},
		{
			name: "missing input file with -json",
			args: []string{"meshmerge", filepath.Join(dir, "nope.glb"), "-o", out, "-json"},
			want: ExitFailed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != tc.want {
				t.Fatalf("Run(%v) = %d, want %d (stderr=%s stdout=%s)", tc.args, code, tc.want, stderr.String(), stdout.String())
			}
		})
	}
}
