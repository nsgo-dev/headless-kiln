package clitests14

import (
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
)

// TestMadeFacesReadUnmirrored runs the commands that lay out UVs of their own, for a whole model or for the faces they add to one whose UVs read right, and has kiln meshuvcheck look for faces that show a texture mirrored.
func TestMadeFacesReadUnmirrored(t *testing.T) {
	dir := t.TempDir()
	file := func(name string) string { return filepath.Join(dir, name) }
	run := func(args ...string) string {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln %v: exit %d: %s", args, code, stderr)
		}
		return stdout
	}
	crate, barrel, cup, cups, half, block, post := file("crate.glb"), file("barrel.glb"), file("cup.glb"), file("cups.glb"), file("half.glb"), file("block.glb"), file("post.glb")
	run("gen", "mesh", "crate", "-o", crate)
	run("gen", "mesh", "barrel", "-o", barrel)
	run("bisect", crate, "-offset", "0.3", "-fill=false", "-o", half)
	lower := clitest2.MbrgCLIMakeHalfCylinder(0, 0, 0.5, 0, 1, 8)
	clitest2.MuvcWriteTestGLB(t, file("raw.glb"), lower)
	run("uv", file("raw.glb"), "-project", "smart", "-o", cup)
	upper := clitest2.MbrgCLIMakeHalfCylinder(0, 0, 0.5, 3, 2, 8)
	for _, i := range upper.Indices {
		lower.Indices = append(lower.Indices, i+uint32(len(lower.Positions)))
	}
	lower.Positions = slices.Concat(lower.Positions, upper.Positions)
	lower.Normals = slices.Concat(lower.Normals, upper.Normals)
	lower.UVs = slices.Concat(lower.UVs, upper.UVs)
	clitest2.MuvcWriteTestGLB(t, file("raws.glb"), lower)
	run("uv", file("raws.glb"), "-project", "smart", "-o", cups)
	for out, size := range map[string]string{block: "[80, 80, 80]", post: "[20, 20, 200]"} {
		src := out + ".cad.yaml"
		if err := os.WriteFile(src, []byte("version: 1\nname: part\nunits: mm\nmaterials:\n  steel: { color: '#999999' }\nparts:\n  - { name: part, material: steel, primitive: box, size: "+size+" }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		run("cad", src, "-o", out)
	}
	// The same barrel under a node that mirrors it.
	mirrored := file("mirrored.glb")
	data, err := os.ReadFile(barrel)
	if err != nil {
		t.Fatal(err)
	}
	end := 20 + binary.LittleEndian.Uint32(data[12:])
	var root map[string]any
	if err := json.Unmarshal(data[20:end], &root); err != nil {
		t.Fatal(err)
	}
	top := root["scenes"].([]any)[0].(map[string]any)["nodes"].([]any)[0].(float64)
	root["nodes"].([]any)[int(top)].(map[string]any)["scale"] = []float64{-1, 1, 1}
	head, err := json.Marshal(root)
	if err != nil {
		t.Fatal(err)
	}
	for len(head)%4 != 0 {
		head = append(head, ' ')
	}
	glb := binary.LittleEndian.AppendUint32(slices.Clone(data[:8]), uint32(20+len(head)+len(data[end:])))
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(head)))
	glb = slices.Concat(glb, []byte("JSON"), head, data[end:])
	if err := os.WriteFile(mirrored, glb, 0o644); err != nil {
		t.Fatal(err)
	}

	cases := map[string][]string{
		"boolean":               {"boolean", block, post, "-op", "subtract"},
		"boolean of parts":      {"boolean", crate, barrel},
		"boolean union":         {"boolean", crate, barrel, "-op", "union", "-auto-uv=false"},
		"bisect":                {"bisect", crate, "-offset", "0.3"},
		"cap":                   {"cap", half},
		"cap fan":               {"cap", half, "-mode", "fan"},
		"cap flip":              {"cap", half, "-flip"},
		"gridfill":              {"gridfill", cup, "-span", "2"},
		"meshbridge":            {"meshbridge", cups},
		"wire flat":             {"wire", crate, "-sides", "4"},
		"wire smooth":           {"wire", crate, "-sides", "8"},
		"voxelize":              {"voxelize", crate, "-resolution", "16"},
		"voxelize kept":         {"voxelize", crate, "-resolution", "16", "-keep-materials"},
		"meshdirtskirt":         {"meshdirtskirt", crate},
		"mesh unwrap":           {"mesh", crate, "-unwrap-uv"},
		"cad":                   {"mesh", block},
		"mesh as it was":        {"mesh", crate},
		"mirrored node, unwrap": {"mesh", mirrored, "-unwrap-uv"},
	}
	for _, mode := range []string{"smart", "box", "lscm", "abf", "slim", "unfold", "follow-quads"} {
		cases["mirrored node, "+mode] = []string{"uv", mirrored, "-project", mode}
	}
	for name, args := range cases {
		out := file("out.glb")
		run(append(args, "-o", out)...)
		var doc clipose.MuvcResult
		if err := json.Unmarshal([]byte(run("meshuvcheck", out, "-check-overlaps=false", "-json")), &doc); err != nil {
			t.Fatal(err)
		}
		if !doc.HasUVs || doc.Triangles-doc.DegenerateUVTris < 4 || doc.FlippedTriangles > 0 {
			t.Errorf("%s: %d of %d triangles are mirrored, %d have no UV area", name, doc.FlippedTriangles, doc.Triangles, doc.DegenerateUVTris)
		}
	}
}
