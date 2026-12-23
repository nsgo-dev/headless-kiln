package clitests7

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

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

func writeDirtyMeshCleanGLB(t *testing.T, path string) {
	t.Helper()
	// Inverted 8-vertex cube + 1 duplicated vertex + 1 degenerate tri + 1 duplicate tri + 3 loose vertices.
	pos := []math3d.Vec3{
		{X: -1, Y: -1, Z: -1}, // 0
		{X: 1, Y: -1, Z: -1},  // 1
		{X: 1, Y: 1, Z: -1},   // 2
		{X: -1, Y: 1, Z: -1},  // 3
		{X: -1, Y: -1, Z: 1},  // 4
		{X: 1, Y: -1, Z: 1},   // 5
		{X: 1, Y: 1, Z: 1},    // 6
		{X: -1, Y: 1, Z: 1},   // 7
		{X: -1, Y: -1, Z: 1},  // 8 (duplicate of 4)
		{X: 10, Y: 0, Z: 0},   // 9 (loose)
		{X: 12, Y: 0, Z: 0},   // 10 (loose)
		{X: 14, Y: 0, Z: 0},   // 11 (loose)
	}
	// Inverted (CW) cube faces using vertex 8 on one triangle.
	idx := []uint32{
		8, 6, 5, 4, 7, 6, // +Z (inverted)
		1, 3, 0, 1, 2, 3, // -Z (inverted)
		5, 2, 1, 5, 6, 2, // +X (inverted)
		0, 7, 4, 0, 3, 7, // -X (inverted)
		7, 2, 6, 7, 3, 2, // +Y (inverted)
		0, 5, 1, 0, 4, 5, // -Y (inverted)
		0, 0, 1, // degenerate repeated index
		4, 7, 6, // duplicate triangle
	}
	nrm := make([]math3d.Vec3, len(pos))
	uvs := make([]math3d.Vec2, len(pos))
	for i := range pos {
		nrm[i] = math3d.Vec3{Y: 1}
		uvs[i] = math3d.Vec2{X: 0.5, Y: 0.5}
	}

	root := scene3d.NewNode("root")
	n := scene3d.NewNode("dirty_cube")
	n.SetParent(root, false)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"dirty_cube": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "dirty_cube",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "used_mat", BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}},
				Mesh:       render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx},
			}},
		}},
	}

	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}

	// Inject 2 unused materials into the GLB JSON chunk so total materials = 3 (1 used, 2 unused).
	jLen := int(binary.LittleEndian.Uint32(glbBytes[12:16]))
	jsonRaw := bytes.TrimRight(glbBytes[20:20+jLen], " \x00")
	binRest := glbBytes[20+jLen:]

	var doc map[string]any
	if err := json.Unmarshal(jsonRaw, &doc); err != nil {
		t.Fatalf("unmarshal GLB JSON: %v", err)
	}
	mats, _ := doc["materials"].([]any)
	mats = append(mats, map[string]any{"name": "unused_1"}, map[string]any{"name": "unused_2"})
	doc["materials"] = mats
	newJSON, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal GLB JSON: %v", err)
	}
	for len(newJSON)%4 != 0 {
		newJSON = append(newJSON, ' ')
	}
	total := 12 + 8 + len(newJSON) + len(binRest)
	out := make([]byte, 0, total)
	var hdr [12]byte
	binary.LittleEndian.PutUint32(hdr[0:4], 0x46546C67)
	binary.LittleEndian.PutUint32(hdr[4:8], 2)
	binary.LittleEndian.PutUint32(hdr[8:12], uint32(total))
	out = append(out, hdr[:]...)
	var ch [8]byte
	binary.LittleEndian.PutUint32(ch[0:4], uint32(len(newJSON)))
	binary.LittleEndian.PutUint32(ch[4:8], 0x4E4F534A)
	out = append(out, ch[:]...)
	out = append(out, newJSON...)
	out = append(out, binRest...)

	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatalf("write dirty GLB: %v", err)
	}
}

func TestMeshCleanCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "dirty.glb")
	outPath := filepath.Join(dir, "cleaned.glb")
	writeDirtyMeshCleanGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"meshclean", inPath, "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln meshclean exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var got clipose.MeshcleanResult
	if err := json.Unmarshal(stdout.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal JSON: %v\nstdout=%s", err, stdout.String())
	}
	if !got.OK || got.Command != "meshclean" {
		t.Fatalf("unexpected header: ok=%v cmd=%q", got.OK, got.Command)
	}
	if got.File != outPath || got.Bytes == 0 {
		t.Fatalf("unexpected file/bytes: file=%q bytes=%d", got.File, got.Bytes)
	}
	if got.VerticesWelded != 1 {
		t.Fatalf("verticesWelded = %d, want 1", got.VerticesWelded)
	}
	if got.LooseVerticesRemoved != 3 {
		t.Fatalf("looseVerticesRemoved = %d, want 3", got.LooseVerticesRemoved)
	}
	if got.DegenerateRemoved != 1 || got.DuplicatesRemoved != 1 {
		t.Fatalf("degen=%d dups=%d, want 1 and 1", got.DegenerateRemoved, got.DuplicatesRemoved)
	}
	if got.ShellsFlipped != 1 {
		t.Fatalf("shellsFlipped = %d, want 1", got.ShellsFlipped)
	}
	if got.MaterialsBefore != 3 || got.MaterialsAfter != 1 {
		t.Fatalf("materials = %d -> %d, want 3 -> 1", got.MaterialsBefore, got.MaterialsAfter)
	}
	if got.VerticesBefore != 12 || got.VerticesAfter != 8 {
		t.Fatalf("verts = %d -> %d, want 12 -> 8", got.VerticesBefore, got.VerticesAfter)
	}
	if got.TrianglesBefore != 14 || got.TrianglesAfter != 12 {
		t.Fatalf("tris = %d -> %d, want 14 -> 12", got.TrianglesBefore, got.TrianglesAfter)
	}

	// Verify output GLB round-trips cleanly via gltf.Load with 1 material.
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output GLB: %v", err)
	}
	if len(doc.Materials) != 1 {
		t.Fatalf("output GLB materials = %d, want 1", len(doc.Materials))
	}

	// Non-JSON text output mode.
	outText := filepath.Join(dir, "cleaned-text.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"meshclean", inPath, "-o", outText}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln meshclean text mode exited %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "shells-flipped=1") || strings.Contains(stdout.String(), "nans-fixed") {
		t.Fatalf("unexpected text output: %s", stdout.String())
	}

	// -fix-nan and -fix-tangents, off by default, leave a clean mesh's output as it was and report their counts.
	outFixed := filepath.Join(dir, "cleaned-fixed.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"meshclean", inPath, "-fix-nan", "-fix-tangents", "-o", outFixed}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln meshclean -fix-nan -fix-tangents exited %d: stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), ", nans-fixed=0, tangents-fixed=") {
		t.Fatalf("unexpected -fix-nan -fix-tangents text output: %s", stdout.String())
	}
	plain, _ := os.ReadFile(outText)
	if fixed, _ := os.ReadFile(outFixed); !bytes.Equal(plain, fixed) {
		t.Fatal("-fix-nan -fix-tangents changed the output of a mesh without NaNs or crooked tangents")
	}
}

func TestMeshCleanCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"no_args", []string{"meshclean"}},
		{"too_many_args", []string{"meshclean", "a.glb", "b.glb"}},
		{"neg_weld", []string{"meshclean", "-weld-tol", "-1", inPath}},
		{"bad_normal_angle", []string{"meshclean", "-normal-angle", "200", inPath}},
		{"bad_output_ext", []string{"meshclean", "-o", filepath.Join(dir, "out.obj"), inPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr); code != clicore.ExitUsage {
				t.Fatalf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", tc.args, code, clicore.ExitUsage, stderr.String())
			}
		})
	}
}
