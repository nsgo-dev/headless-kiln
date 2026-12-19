package clitests7

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authornormal"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func msclWriteTestBoxGLB(t *testing.T, path string) {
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

func TestMeshScaleCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop-cm.glb")
	outPath := filepath.Join(dir, "prop-m.glb")
	msclWriteTestBoxGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{
		"meshscale", inPath,
		"-unit", "cm-to-m",
		"-sx", "-1",
		"-pivot", "origin",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("meshscale exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clipose.MsclResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshscale" || doc.Output != outPath ||
		doc.Unit != authornormal.MeshScaleUnitCMToM || doc.Pivot != authornormal.MeshScalePivotOrigin ||
		!doc.WindingFlipped || doc.Vertices != 24 || doc.Triangles != 12 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.AppliedScale[0]+0.01) > 1e-9 || math.Abs(doc.AppliedScale[1]-0.01) > 1e-9 || math.Abs(doc.AppliedScale[2]-0.01) > 1e-9 {
		t.Fatalf("unexpected appliedScale: %+v", doc.AppliedScale)
	}
	if math.Abs(doc.BoundsAfter[0][0]+1) > 1e-5 || math.Abs(doc.BoundsAfter[1][1]-2) > 1e-5 || math.Abs(doc.BoundsAfter[1][2]-0.5) > 1e-5 {
		t.Fatalf("unexpected boundsAfter: %+v", doc.BoundsAfter)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with center pivot and uniform scale.
	outPlain := filepath.Join(dir, "prop-scaled.glb")
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{
		"meshscale", inPath,
		"-scale", "0.5",
		"-pivot", "center",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("meshscale plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "pivot=center") || !strings.Contains(stdout.String(), "windingFlipped=false") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshScaleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "out.glb")
	msclWriteTestBoxGLB(t, inPath)

	cases := [][]string{
		{"meshscale"},
		{"meshscale", inPath},
		{"meshscale", inPath, "-unit", "invalid", "-o", outPath},
		{"meshscale", inPath, "-pivot", "top-center", "-o", outPath},
		{"meshscale", inPath, "-scale", "0", "-o", outPath},
		{"meshscale", inPath, "-sx", "0", "-o", outPath},
		{"meshscale", inPath, "-sy", "NaN", "-o", outPath},
		{"meshscale", inPath, "-sz", "Inf", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
