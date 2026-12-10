package cli

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/pkg/kiln"
)

// glbSummary is the part of a .glb's JSON the material tests read.
type glbSummary struct {
	Materials []struct {
		Name string `json:"name"`
	} `json:"materials"`
	Meshes []struct {
		Primitives []struct {
			Material   int            `json:"material"`
			Attributes map[string]int `json:"attributes"`
		} `json:"primitives"`
	} `json:"meshes"`
	Nodes []struct {
		Name string `json:"name"`
		Mesh *int   `json:"mesh"`
	} `json:"nodes"`
}

func readGLBSummary(t *testing.T, path string) glbSummary {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	jsonLen := binary.LittleEndian.Uint32(data[12:16])
	var doc glbSummary
	if err := json.Unmarshal(data[20:20+jsonLen], &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func (g glbSummary) materialNames() []string {
	var out []string
	for _, m := range g.Materials {
		out = append(out, m.Name)
	}
	return out
}

func (g glbSummary) primitives() int {
	n := 0
	for _, m := range g.Meshes {
		n += len(m.Primitives)
	}
	return n
}

func (g glbSummary) hasNode(name string) bool {
	for _, n := range g.Nodes {
		if n.Name == name {
			return true
		}
	}
	return false
}

const materialMergeCAD = `version: 1
name: fittings
units: m
materials:
  brass:
    color: '#d4a23e'
    roughness: 0.3
    metallic: 0.9
  leather:
    color: '#5a3a22'
    roughness: 0.8
parts:
  - name: ring
    material: brass
    primitive: cylinder
    radius: 0.05
    height: 0.01
  - name: stud
    material: brass
    primitive: box
    size: [0.02, 0.02, 0.02]
    move: [0.1, 0, 0]
  - name: strap
    material: leather
    primitive: box
    size: [0.2, 0.01, 0.04]
    move: [0, 0.05, 0]
`

// A second file declaring the same brass, which the assembly shares with the first's.
const materialMergeRivetCAD = `version: 1
name: rivet
units: m
materials:
  brass:
    color: '#d4a23e'
    roughness: 0.3
    metallic: 0.9
parts:
  - name: head
    material: brass
    primitive: sphere
    radius: 0.01
`

// TestCADKeepsMaterialNames checks that kiln cad names each glTF material after the material the file declares.
func TestCADKeepsMaterialNames(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "fittings.cad.yaml")
	if err := os.WriteFile(in, []byte(materialMergeCAD), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "fittings.glb")
	if code, stdout, stderr := runCLIForTest(t, "cad", "-o", out, in); code != ExitOK {
		t.Fatalf("kiln cad exit %d: %s %s", code, stdout, stderr)
	}
	g := readGLBSummary(t, out)
	if names := g.materialNames(); !slices.Equal(names, []string{"brass", "leather"}) {
		t.Errorf("materials = %v, want [brass leather]", names)
	}
	if !g.hasNode("ring") || !g.hasNode("stud") || !g.hasNode("strap") {
		t.Errorf("kiln cad must keep its part nodes, got %+v", g.Nodes)
	}
}

// TestAssembleMergesByMaterial checks that an assembly shares identical materials across parts under their source names, merges a cad part's static sub-parts into one primitive per material on the part's node, keeps a sub-part a later part attaches to, gives every primitive UVs, and keeps every node with mergeByMaterial: false.
func TestAssembleMergesByMaterial(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"fittings.cad.yaml": materialMergeCAD, "rivet.cad.yaml": materialMergeRivetCAD} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	build := func(asm string) glbSummary {
		t.Helper()
		in := filepath.Join(dir, "kit.assembly.yaml")
		if err := os.WriteFile(in, []byte(asm), 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, "kit.glb")
		if code, stdout, stderr := runCLIForTest(t, "assemble", "-o", out, in); code != ExitOK {
			t.Fatalf("kiln assemble exit %d: %s %s", code, stdout, stderr)
		}
		return readGLBSummary(t, out)
	}

	merged := build(`version: 1
name: kit
parts:
  - id: fittings
    cad: fittings.cad.yaml
  - id: rivet
    cad: rivet.cad.yaml
    pos: [0, 0.2, 0]
`)
	if names := merged.materialNames(); !slices.Equal(names, []string{"brass", "leather"}) {
		t.Errorf("merged materials = %v, want the two declared ones, brass shared", names)
	}
	// fittings: brass (ring and stud) and leather; rivet: its one sub-part stays as it is.
	if p := merged.primitives(); p != 3 {
		t.Errorf("merged primitives = %d, want 3", p)
	}
	// cad parts carry UVs, so the assembly passes check -require-uv.
	for _, m := range merged.Meshes {
		for _, p := range m.Primitives {
			if _, ok := p.Attributes["TEXCOORD_0"]; !ok {
				t.Errorf("merged primitive %v has no TEXCOORD_0", p.Attributes)
			}
		}
	}
	for _, sub := range []string{"ring", "stud", "strap"} {
		if merged.hasNode(sub) {
			t.Errorf("sub-part node %q survived the merge", sub)
		}
	}
	if !merged.hasNode("fittings") || !merged.hasNode("head") {
		t.Errorf("nodes = %+v, want the fittings part node and the rivet's lone sub-part", merged.Nodes)
	}

	attached := build(`version: 1
name: kit
parts:
  - id: fittings
    cad: fittings.cad.yaml
  - id: rivet
    cad: rivet.cad.yaml
    attachTo: stud
`)
	if !attached.hasNode("stud") || attached.hasNode("ring") || attached.primitives() != 4 {
		t.Errorf("with a part attached to stud: nodes %+v, %d primitives; want stud kept, ring merged, 4 primitives", attached.Nodes, attached.primitives())
	}

	kept := build(`version: 1
name: kit
parts:
  - id: fittings
    cad: fittings.cad.yaml
    mergeByMaterial: false
`)
	if !kept.hasNode("ring") || !kept.hasNode("stud") || !kept.hasNode("strap") || kept.primitives() != 3 {
		t.Errorf("mergeByMaterial: false: nodes %+v, %d primitives; want every sub-part node", kept.Nodes, kept.primitives())
	}
	if names := kept.materialNames(); !slices.Equal(names, []string{"brass", "leather"}) {
		t.Errorf("mergeByMaterial: false materials = %v, want [brass leather]", names)
	}
}

// TestAssembleMergeByMaterialOnlyCAD checks that mergeByMaterial is refused on a part that is not cad.
func TestAssembleMergeByMaterialOnlyCAD(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "bad.assembly.yaml")
	if err := os.WriteFile(in, []byte("version: 1\nparts:\n  - id: m\n    model: m.glb\n    mergeByMaterial: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout, _ := runCLIForTest(t, "assemble", "-json", "-o", filepath.Join(dir, "bad.glb"), in)
	var r assembleResult
	if err := json.Unmarshal([]byte(stdout), &r); err != nil {
		t.Fatalf("exit %d: %v\n%s", code, err, stdout)
	}
	if code == ExitOK || len(r.Diagnostics) != 1 || r.Diagnostics[0].Message != `parts[0] (m): mergeByMaterial is only supported on cad parts` {
		t.Errorf("exit %d, diagnostics %+v; want the cad-only error", code, r.Diagnostics)
	}
}

// TestAssembleTextureMaterial puts a *.texture.yaml material on a CAD part at a world tile size through kiln assemble and the library build, which records the texture file as a dependency, and rejects mixing it with a preset.
func TestAssembleTextureMaterial(t *testing.T) {
	dir := t.TempDir()
	write := func(name, src string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write("wall.cad.yaml", "version: 1\nparts:\n  - {name: wall, primitive: box, size: [2, 1, 0.01]}\n")
	tex := write("trim.texture.yaml", "version: 1\nsize: [128, 64]\ncolor: '#7a6a5a'\nlayers:\n  - {pattern: bricks, height: 1}\n")
	in := write("kit.assembly.yaml", `version: 1
materials:
  trim: {texture: trim.texture.yaml, tileSize: 0.5}
parts:
  - {id: wall, cad: wall.cad.yaml, material: trim}
`)
	out := filepath.Join(dir, "kit.glb")
	if code, stdout, stderr := runCLIForTest(t, "assemble", "-o", out, in); code != ExitOK {
		t.Fatalf("kiln assemble: exit %d\n%s\n%s", code, stdout, stderr)
	}
	if du, dv := glbUVSpan(t, out); math.Abs(float64(du-4)) > 0.05 || math.Abs(float64(dv-4)) > 0.05 {
		t.Errorf("assembled wall spans %v x %v repeats, want 4 x 4", du, dv)
	}
	res, err := kiln.Build(context.Background(), in, kiln.BuildOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(res.Dependencies, tex) {
		t.Errorf("dependencies %v leave out %s", res.Dependencies, tex)
	}

	bad := write("bad.assembly.yaml", `version: 1
materials:
  a: {texture: trim.texture.yaml, preset: brick}
  b: {texture: trim.texture.yaml, color: '#ff0000'}
  c: {texture: trim.png}
  d: {preset: stone, tileSize: -1}
parts:
  - {id: wall, cad: wall.cad.yaml, material: a}
`)
	code, stdout, _ := runCLIForTest(t, "assemble", "-json", "-o", filepath.Join(dir, "bad.glb"), bad)
	var doc struct {
		Diagnostics []struct{ Message string } `json:"diagnostics"`
	}
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if code == ExitOK || len(doc.Diagnostics) != 4 {
		t.Errorf("bad materials: exit %d, %+v", code, doc.Diagnostics)
	}
}
