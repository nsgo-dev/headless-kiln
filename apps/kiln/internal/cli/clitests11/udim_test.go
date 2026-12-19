package clitests11

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeTwoMaterialTestGLB(t *testing.T, dir, name string) string {
	t.Helper()
	makePart := func(matName string, id uint32, sz, z float32) scenemodel.Part {
		m := render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: z},
				{X: sz, Y: 0, Z: z},
				{X: sz, Y: sz, Z: z},
				{X: 0, Y: sz, Z: z},
			},
			Normals: []math3d.Vec3{
				{X: 0, Y: 0, Z: 1},
				{X: 0, Y: 0, Z: 1},
				{X: 0, Y: 0, Z: 1},
				{X: 0, Y: 0, Z: 1},
			},
			UVs: []math3d.Vec2{
				{X: 0.0, Y: 0.0},
				{X: 1.0, Y: 0.0},
				{X: 1.0, Y: 1.0},
				{X: 0.0, Y: 1.0},
			},
			Indices: []uint32{0, 1, 2, 0, 2, 3},
		}
		return scenemodel.Part{
			Mesh:       m,
			MeshID:     id,
			Material:   scenemodel.Material{Name: matName},
			MaterialID: id,
		}
	}
	node := scene3d.NewNode("hero")
	built := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{
			Objects: map[string]*scene3d.Node{"hero": node},
		},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "hero",
				Node:   node,
				Parts: []scenemodel.Part{
					makePart("head", 0, 2.0, 0.0),
					makePart("body", 1, 1.0, 1.0),
				},
			},
		},
		Meshes:    2,
		Materials: 2,
	}
	data, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB(%s): %v", name, err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func writeCrossingUDIMTestGLB(t *testing.T, dir, name string) string {
	t.Helper()
	node := scene3d.NewNode("crossing")
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0.5, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0.8, Y: 0.2},
			{X: 1.2, Y: 0.2},
			{X: 1.0, Y: 0.8},
		},
		Indices: []uint32{0, 1, 2},
	}
	built := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{
			Objects: map[string]*scene3d.Node{"crossing": node},
		},
		Drawables: []*scenemodel.Drawable{
			{
				Object: "crossing",
				Node:   node,
				Parts: []scenemodel.Part{{
					Mesh:       m,
					MeshID:     0,
					Material:   scenemodel.Material{Name: "mat"},
					MaterialID: 0,
				}},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
	data, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB(%s): %v", name, err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

func TestCLIUDIMPackAuditSplitCollapseRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inGLB := writeTwoMaterialTestGLB(t, dir, "hero.glb")
	packedGLB := filepath.Join(dir, "hero-udim.glb")

	// 1. Pack 2-material GLB into UDIM 1001 & 1002 with equalized texel density.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"udim", "-pack", "-split-by", "material", "-max-tiles", "4", "-margin", "0.01", "-equalize-td",
		"-o", packedGLB, "-json", inGLB,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("udim -pack failed (code %d): stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	var packDoc cliuv.UdimResult
	if err := json.Unmarshal(stdout.Bytes(), &packDoc); err != nil {
		t.Fatalf("unmarshal pack json: %v\n%s", err, stdout.String())
	}
	if !packDoc.OK || packDoc.Pack == nil {
		t.Fatalf("expected OK pack result, got %+v", packDoc)
	}
	if !reflect.DeepEqual(packDoc.Pack.TileIDs, []int{1001, 1002}) {
		t.Fatalf("pack tileIds = %v, want [1001 1002]", packDoc.Pack.TileIDs)
	}
	if packDoc.Bytes == 0 {
		t.Fatalf("expected non-empty output GLB")
	}

	// 2. Audit the packed GLB round-trip: must pass with zero boundary crossings and tiles [1001, 1002].
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"udim", "-audit", "-json", packedGLB}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("udim -audit on packed GLB failed (code %d): stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	var auditDoc cliuv.UdimResult
	if err := json.Unmarshal(stdout.Bytes(), &auditDoc); err != nil {
		t.Fatalf("unmarshal audit json: %v\n%s", err, stdout.String())
	}
	if !auditDoc.OK || auditDoc.Audit == nil || !auditDoc.Audit.Passed {
		t.Fatalf("expected passing audit, got %+v", auditDoc)
	}
	if auditDoc.Audit.CrossingTriangles != 0 || !reflect.DeepEqual(auditDoc.Audit.TileIDs, []int{1001, 1002}) {
		t.Fatalf("unexpected audit report: %+v", auditDoc.Audit)
	}

	// 3. Split multi-UDIM GLB into per-tile meshes normalized to [0,1]^2.
	splitGLB := filepath.Join(dir, "hero-split.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"udim", "-split-meshes", "-o", splitGLB, "-json", packedGLB}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("udim -split-meshes failed (code %d): stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	var splitDoc cliuv.UdimResult
	if err := json.Unmarshal(stdout.Bytes(), &splitDoc); err != nil {
		t.Fatalf("unmarshal split json: %v", err)
	}
	if !splitDoc.OK || splitDoc.Split == nil || len(splitDoc.Split.Tiles) != 2 {
		t.Fatalf("expected 2 split tile meshes, got %+v", splitDoc)
	}
	// Reload and audit split GLB: all UVs normalized to [0,1]^2 (tile 1001 only).
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"udim", "-audit", "-json", splitGLB}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("udim -audit on split GLB failed (code %d): %s", code, stderr.String())
	}
	var splitAuditDoc cliuv.UdimResult
	if err := json.Unmarshal(stdout.Bytes(), &splitAuditDoc); err != nil {
		t.Fatalf("unmarshal split audit json: %v", err)
	}
	if !splitAuditDoc.Audit.Passed || !reflect.DeepEqual(splitAuditDoc.Audit.TileIDs, []int{1001}) {
		t.Fatalf("expected split GLB to normalize all tiles to 1001, got %+v", splitAuditDoc.Audit)
	}

	// 4. Collapse single tile 1002 into [0,1]^2.
	tile1002GLB := filepath.Join(dir, "tile-1002.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"udim", "-collapse-tile", "1002", "-o", tile1002GLB, "-json", packedGLB}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("udim -collapse-tile 1002 failed (code %d): stdout=%s stderr=%s", code, stdout.String(), stderr.String())
	}
	var colDoc cliuv.UdimResult
	if err := json.Unmarshal(stdout.Bytes(), &colDoc); err != nil {
		t.Fatalf("unmarshal collapse json: %v", err)
	}
	if !colDoc.OK || colDoc.Collapse == nil || colDoc.Collapse.Tile != 1002 || colDoc.Collapse.Triangles != 2 {
		t.Fatalf("unexpected collapse doc: %+v", colDoc)
	}
	// Audit collapsed GLB: must have 2 triangles cleanly inside tile 1001.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"udim", "-audit", "-json", tile1002GLB}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("udim -audit on collapsed GLB failed (code %d): %s", code, stderr.String())
	}
	var colAuditDoc cliuv.UdimResult
	if err := json.Unmarshal(stdout.Bytes(), &colAuditDoc); err != nil {
		t.Fatalf("unmarshal collapsed audit json: %v", err)
	}
	if !colAuditDoc.Audit.Passed || colAuditDoc.Audit.TotalTriangles != 2 || !reflect.DeepEqual(colAuditDoc.Audit.TileIDs, []int{1001}) {
		t.Fatalf("expected collapsed tile 1002 to audit as 2 tris in 1001, got %+v", colAuditDoc.Audit)
	}
}

func TestCLIUDIMAuditFailsOnBoundaryCrossing(t *testing.T) {
	dir := t.TempDir()
	badGLB := writeCrossingUDIMTestGLB(t, dir, "crossing.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"udim", "-audit", "-json", badGLB}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitFailed {
		t.Fatalf("expected ExitFailed (%d) on crossing triangle, got %d (stdout=%s stderr=%s)", clicore.ExitFailed, code, stdout.String(), stderr.String())
	}
	var doc cliuv.UdimResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if doc.OK {
		t.Fatalf("expected doc.OK == false on crossing audit")
	}
	if doc.Audit == nil || doc.Audit.Passed || doc.Audit.CrossingTriangles != 1 {
		t.Fatalf("expected passed=false & crossingTriangles=1, got %+v", doc.Audit)
	}
}

func TestCLIUDIMDeterminism(t *testing.T) {
	dir := t.TempDir()
	inGLB := writeTwoMaterialTestGLB(t, dir, "det.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	for _, out := range []string{out1, out2} {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run([]string{"udim", "-pack", "-split-by", "material", "-margin", "0.01", "-equalize-td", "-o", out, inGLB}, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitOK {
			t.Fatalf("udim -pack to %s failed: %s", out, stderr.String())
		}
	}
	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("UDIM pack GLB output is not byte-deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestCLIUDIMUsageErrors(t *testing.T) {
	cases := [][]string{
		{"udim"},
		{"udim", "-split-by", "bogus", "a.glb"},
		{"udim", "-margin", "0.3", "a.glb"},
		{"udim", "-collapse-tile", "999", "a.glb"},
		{"udim", "-split-meshes", "-collapse-tile", "1001", "a.glb"},
		{"udim", "-audit", "-o", "out.glb", "a.glb"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
