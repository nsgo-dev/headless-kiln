package clitests4

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// writeEngineNamesGLB writes a GLB of one triangle mesh drawn by every node of nodes that has a mesh, the first node holding the rest as children.
func writeEngineNamesGLB(t *testing.T, path string, nodes []map[string]any) {
	t.Helper()
	var bin []byte
	for _, c := range []float32{0, 0, 0, 1, 0, 0, 0, 1, 0} {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(c))
	}
	children := make([]int, 0, len(nodes)-1)
	for i := 1; i < len(nodes); i++ {
		children = append(children, i)
	}
	nodes[0]["children"] = children
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": []map[string]any{{"buffer": 0, "byteLength": len(bin)}},
		"accessors":   []map[string]any{{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []float32{0, 0, 0}, "max": []float32{1, 1, 0}}},
		"meshes":      []map[string]any{{"primitives": []map[string]any{{"attributes": map[string]int{"POSITION": 0}}}}},
		"nodes":       nodes,
		"scenes":      []map[string]any{{"nodes": []int{0}}},
		"scene":       0,
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	var glb []byte
	glb = binary.LittleEndian.AppendUint32(glb, 0x46546C67)
	glb = binary.LittleEndian.AppendUint32(glb, 2)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(12+8+len(jb)+8+len(bin)))
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(jb)))
	glb = binary.LittleEndian.AppendUint32(glb, 0x4E4F534A)
	glb = append(glb, jb...)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(bin)))
	glb = binary.LittleEndian.AppendUint32(glb, 0x004E4942)
	glb = append(glb, bin...)
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

// engineNamesNodes loads path and returns its node names and, by name, each node's parent index.
func engineNamesNodes(t *testing.T, path string) ([]string, map[string]int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("load %s: %v", path, err)
	}
	names := make([]string, len(doc.Nodes))
	parent := map[string]int{}
	for i, n := range doc.Nodes {
		names[i] = n.Name
		if _, ok := parent[n.Name]; !ok {
			parent[n.Name] = -1
		}
		for _, c := range n.Children {
			parent[doc.Nodes[c].Name] = i
		}
	}
	return names, parent
}

func TestEngineNamesUnrealAndBack(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "crate.glb")
	writeEngineNamesGLB(t, in, []map[string]any{
		{"name": "Crate", "mesh": 0},
		{"name": "Crate-convcolonly", "mesh": 0},
		{"name": "Crate-convcolonly.001", "mesh": 0, "translation": []float64{1, 0, 0}},
		{"name": "Lid-boxcol", "mesh": 0, "translation": []float64{0, 1, 0}},
		{"name": "Floor-colonly", "mesh": 0},
		{"name": "Ball-spherecolonly", "mesh": 0},
		{"name": "Handle-capsulecolonly", "mesh": 0},
		{"name": "muzzle"},
		{"name": "SOCKET_grip"},
	})

	unreal := filepath.Join(dir, "crate-unreal.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "enginenames", "-engine", "unreal", "-o", unreal, "-json", in)
	if code != clicore.ExitOK {
		t.Fatalf("enginenames unreal: exit %d, stderr=%s", code, stderr)
	}
	var res climatops.EnginenamesResult
	clitest1.DecodeOne(t, stdout, &res)
	if res.Colliders != 6 || res.Sockets != 2 || len(res.Added) != 1 {
		t.Errorf("unreal report: %d colliders, %d sockets, %d added; want 6, 2, 1", res.Colliders, res.Sockets, len(res.Added))
	}
	if len(res.Diagnostics) != 1 || res.Diagnostics[0].Code != "export-attribute-dropped" {
		t.Errorf("unreal diagnostics = %+v, want one export-attribute-dropped for the triangle-mesh Floor", res.Diagnostics)
	}
	names, parent := engineNamesNodes(t, unreal)
	want := []string{"Crate", "UCX_Crate_00", "UCX_Crate_01", "Lid", "UCX_Floor_00", "USP_Ball_00", "UCP_Handle_00", "SOCKET_muzzle", "SOCKET_grip", "UBX_Lid_00"}
	if !slices.Equal(names, want) {
		t.Fatalf("unreal names = %q, want %q", names, want)
	}
	// The drawn Lid keeps drawing, and its collision-only copy sits beside it with its transform and mesh.
	if parent["UBX_Lid_00"] != parent["Lid"] {
		t.Errorf("UBX_Lid_00 parent %d, Lid parent %d: want siblings", parent["UBX_Lid_00"], parent["Lid"])
	}
	data, _ := os.ReadFile(unreal)
	doc, _ := gltf.Load(data, nil)
	if lid := doc.Nodes[9]; lid.Mesh != 0 || lid.Translation.Y != 1 {
		t.Errorf("UBX_Lid_00 = mesh %d at %v, want mesh 0 at (0, 1, 0)", lid.Mesh, lid.Translation)
	}

	// -asset names every collision mesh after the one combined static mesh.
	asset := filepath.Join(dir, "crate-asset.glb")
	if code, _, stderr := clitest1.RunCapture(t, "enginenames", "-engine", "unreal", "-asset", "SM_Crate", "-o", asset, in); code != clicore.ExitOK {
		t.Fatalf("enginenames -asset: exit %d, stderr=%s", code, stderr)
	}
	names, _ = engineNamesNodes(t, asset)
	if !slices.Contains(names, "UCX_SM_Crate_00") || !slices.Contains(names, "UCX_SM_Crate_01") || !slices.Contains(names, "UBX_SM_Crate_02") {
		t.Errorf("-asset names = %q, want UCX_SM_Crate_00, UCX_SM_Crate_01 and UBX_SM_Crate_02", names)
	}

	// Godot reads the Unreal file back as NSGo Game's collider suffixes.
	godot := filepath.Join(dir, "crate-godot.glb")
	if code, _, stderr := clitest1.RunCapture(t, "enginenames", "-engine", "godot", "-o", godot, unreal); code != clicore.ExitOK {
		t.Fatalf("enginenames godot: exit %d, stderr=%s", code, stderr)
	}
	names, _ = engineNamesNodes(t, godot)
	want = []string{"Crate", "Crate-convcolonly", "Crate-convcolonly.001", "Lid", "Floor-convcolonly", "Ball-spherecolonly", "Handle-capsulecolonly", "SOCKET_muzzle", "SOCKET_grip", "Lid-boxcolonly"}
	if !slices.Equal(names, want) {
		t.Fatalf("godot names = %q, want %q", names, want)
	}
	data, _ = os.ReadFile(godot)
	doc, _ = gltf.Load(data, nil)
	kinds := map[string]gltf.ColliderKind{}
	for _, n := range doc.Nodes {
		if info, ok, err := gltf.ParseNodeCollider(n); err == nil && ok {
			kinds[n.Name] = info.Kind
		}
	}
	if kinds["Crate-convcolonly.001"] != gltf.ColliderConvex || kinds["Lid-boxcolonly"] != gltf.ColliderBox || kinds["Handle-capsulecolonly"] != gltf.ColliderCapsule || len(kinds) != 6 {
		t.Errorf("NSGo Game colliders = %v, want six, Crate-convcolonly.001 convex, Lid-boxcolonly box", kinds)
	}

	// A second pass changes nothing.
	again := filepath.Join(dir, "crate-unreal2.glb")
	code, stdout, _ = clitest1.RunCapture(t, "enginenames", "-engine", "unreal", "-o", again, "-json", unreal)
	if code != clicore.ExitOK {
		t.Fatalf("second unreal pass: exit %d", code)
	}
	res = climatops.EnginenamesResult{}
	clitest1.DecodeOne(t, stdout, &res)
	if len(res.Renamed) != 0 || len(res.Added) != 0 || res.Colliders != 6 {
		t.Errorf("second unreal pass renamed %d, added %d, counted %d colliders; want 0, 0, 6", len(res.Renamed), len(res.Added), res.Colliders)
	}
}

func TestEngineNamesUsage(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "m.glb")
	writeEngineNamesGLB(t, in, []map[string]any{{"name": "M", "mesh": 0}})
	for _, args := range [][]string{
		{in},
		{"-engine", "unity", in},
		{"-engine", "godot", "-asset", "SM_M", in},
		{"-engine", "unreal", "-o", filepath.Join(dir, "m.fbx"), in},
		{"-engine", "unreal", filepath.Join(dir, "m.obj")},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"enginenames"}, args...)...); code != clicore.ExitUsage {
			t.Errorf("enginenames %q: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
