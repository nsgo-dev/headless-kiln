package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

// maxVertsTestGrid is a cols x rows quad grid of shared vertices in the XZ plane with normals and UVs.
func maxVertsTestGrid(cols, rows int) render3d.Mesh {
	var m render3d.Mesh
	for r := 0; r <= rows; r++ {
		for c := 0; c <= cols; c++ {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(c) * 0.01, Z: float32(r) * 0.01})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(c) / float32(cols), Y: float32(r) / float32(rows)})
		}
	}
	w := uint32(cols + 1)
	for r := range uint32(rows) {
		for c := range uint32(cols) {
			i := r*w + c
			m.Indices = append(m.Indices, i, i+w, i+1, i+1, i+w, i+w+1)
		}
	}
	return m
}

// writeMaxVertsTestGLB writes a GLB with one drawable, offset from the origin so its triangles are compared in world space, drawing mesh; skinned adds a two-joint skin and a morph target.
func writeMaxVertsTestGLB(t *testing.T, path string, mesh render3d.Mesh, skinned bool) {
	t.Helper()
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{},
	}
	n := scene3d.NewNode("grid")
	n.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: 2, Y: 0.5, Z: -1}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	n.SetParent(root, false)
	b.Objects["grid"] = n
	d := &scenemodel.Drawable{
		Node:   n,
		Object: "grid",
		Parts: []scenemodel.Part{{
			MeshID:   1,
			Material: scenemodel.Material{Name: "grid", BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}, Roughness: 0.5},
			Mesh:     mesh,
		}},
	}
	if skinned {
		j0, j1 := scene3d.NewNode("j0"), scene3d.NewNode("j1")
		j0.SetParent(root, false)
		j1.SetParent(j0, false)
		d.Skin = &scenemodel.Skin{
			Name:        "rig",
			Joints:      []*scene3d.Node{j0, j1},
			InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Mat4Identity()},
		}
		b.Skins = append(b.Skins, d.Skin)
		nv := len(mesh.Positions)
		ps := &scenemodel.PartSkin{Joints: make([][4]uint16, nv), Weights: make([]math3d.Vec4, nv)}
		morph := make([]math3d.Vec3, nv)
		for i, p := range mesh.Positions {
			w := float32(math.Mod(float64(p.X)*7, 1))
			ps.Joints[i] = [4]uint16{0, 1, 0, 0}
			ps.Weights[i] = math3d.Vec4{X: 1 - w, Y: w}
			morph[i] = math3d.Vec3{Y: p.X * p.Z}
		}
		d.Parts[0].Skin = ps
		if err := d.SetMorphTargets(0, []scenemodel.MorphTarget{{Name: "bulge", Positions: morph}}); err != nil {
			t.Fatal(err)
		}
	}
	b.Drawables = append(b.Drawables, d)
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export test GLB: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

type maxVertsGLTF struct {
	Meshes []struct {
		Primitives []struct {
			Attributes map[string]int   `json:"attributes"`
			Indices    int              `json:"indices"`
			Material   int              `json:"material"`
			Targets    []map[string]int `json:"targets"`
		} `json:"primitives"`
	} `json:"meshes"`
	Accessors []struct {
		ComponentType int `json:"componentType"`
		Count         int `json:"count"`
	} `json:"accessors"`
	Nodes []struct {
		Mesh *int `json:"mesh"`
		Skin *int `json:"skin"`
	} `json:"nodes"`
}

func readMaxVertsGLTF(t *testing.T, path string) maxVertsGLTF {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := binary.LittleEndian.Uint32(data[12:16])
	var doc maxVertsGLTF
	if err := json.Unmarshal(data[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

// worldTriangles returns every triangle path draws as its world-space corners at rest, each rotated to start at its smallest corner so winding is kept, sorted.
func worldTriangles(t *testing.T, path string) []string {
	t.Helper()
	sc, _, err := loadMeshInput(path)
	if err != nil || sc == nil {
		t.Fatalf("load %s: %v", path, err)
	}
	var out []string
	for _, d := range sc.Built.Drawables {
		world := d.Node.WorldMatrix()
		for _, p := range d.Parts {
			key := func(v uint32) string {
				w := world.TransformPoint(p.Mesh.Positions[v])
				return fmt.Sprintf("%.5f,%.5f,%.5f", w.X, w.Y, w.Z)
			}
			for i := 0; i+3 <= len(p.Mesh.Indices); i += 3 {
				c := []string{key(p.Mesh.Indices[i]), key(p.Mesh.Indices[i+1]), key(p.Mesh.Indices[i+2])}
				k := 0
				for j := 1; j < 3; j++ {
					if c[j] < c[k] {
						k = j
					}
				}
				out = append(out, c[k]+"|"+c[(k+1)%3]+"|"+c[(k+2)%3])
			}
		}
	}
	slices.Sort(out)
	return out
}

func runGLBOpt(t *testing.T, args ...string) glboptResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(append([]string{"glbopt"}, append(args, "-json")...), nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("kiln glbopt %v exit=%d stderr=%s stdout=%s", args, code, stderr.String(), stdout.String())
	}
	var doc glboptResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	return doc
}

func TestGLBOptMaxVertsSplitsInto16BitPrimitives(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "grid.glb")
	// 316x316 quads: 100489 vertices, 199712 triangles.
	writeMaxVertsTestGLB(t, in, maxVertsTestGrid(316, 316), false)
	before := readMaxVertsGLTF(t, in)
	if ct := before.Accessors[before.Meshes[0].Primitives[0].Indices].ComponentType; ct != 5125 {
		t.Fatalf("input indices componentType = %d, want 32-bit 5125", ct)
	}

	out := filepath.Join(dir, "opt.glb")
	doc := runGLBOpt(t, in, "-o", out)
	if doc.SplitPrimitives != 1 || doc.DrawCallsAfter < 2 || doc.MaxPrimitiveVerts > 65535 {
		t.Fatalf("splitPrimitives=%d drawCalls=%d maxPrimitiveVertices=%d, want 1, >=2, <=65535", doc.SplitPrimitives, doc.DrawCallsAfter, doc.MaxPrimitiveVerts)
	}
	got := readMaxVertsGLTF(t, out)
	if len(got.Meshes) != 1 || len(got.Meshes[0].Primitives) < 2 {
		t.Fatalf("got %d meshes, want 1 mesh with >= 2 primitives", len(got.Meshes))
	}
	for i, p := range got.Meshes[0].Primitives {
		if ct := got.Accessors[p.Indices].ComponentType; ct != 5123 {
			t.Errorf("primitive %d indices componentType = %d, want 16-bit 5123", i, ct)
		}
		if n := got.Accessors[p.Attributes["POSITION"]].Count; n > 65535 {
			t.Errorf("primitive %d has %d vertices", i, n)
		}
		for _, a := range []string{"NORMAL", "TEXCOORD_0"} {
			if _, ok := p.Attributes[a]; !ok {
				t.Errorf("primitive %d lost %s", i, a)
			}
		}
		if p.Material != got.Meshes[0].Primitives[0].Material {
			t.Errorf("primitive %d material %d, want %d", i, p.Material, got.Meshes[0].Primitives[0].Material)
		}
	}
	if a, b := worldTriangles(t, in), worldTriangles(t, out); !slices.Equal(a, b) {
		t.Fatalf("world-space triangle sets differ: %d before, %d after", len(a), len(b))
	}
	// Pieces are coherent patches: their bounds barely overlap, so culling still works on them.
	sc, _, err := loadMeshInput(out)
	if err != nil {
		t.Fatal(err)
	}
	var area float64
	for _, p := range sc.Built.Drawables[0].Parts {
		bb := math3d.AABBEmpty()
		for _, v := range p.Mesh.Positions {
			bb = bb.ExpandPoint(v)
		}
		area += float64(bb.Max.X-bb.Min.X) * float64(bb.Max.Z-bb.Min.Z)
	}
	t.Logf("%d pieces, bounds %.2f m²", len(sc.Built.Drawables[0].Parts), area)
	if whole := 3.16 * 3.16; area > 1.1*whole {
		t.Errorf("piece bounds cover %.2f m², %.1fx the grid's %.2f m²", area, area/whole, whole)
	}

	again := filepath.Join(dir, "again.glb")
	runGLBOpt(t, in, "-o", again)
	b1, _ := os.ReadFile(out)
	b2, _ := os.ReadFile(again)
	if !bytes.Equal(b1, b2) {
		t.Fatal("split output differs between runs")
	}

	whole := filepath.Join(dir, "whole.glb")
	runGLBOpt(t, in, "-o", whole, "-max-verts", "0")
	if w := readMaxVertsGLTF(t, whole); len(w.Meshes[0].Primitives) != 1 {
		t.Fatalf("-max-verts 0 wrote %d primitives, want 1", len(w.Meshes[0].Primitives))
	}
}

func TestGLBOptMaxVertsKeepsSkinAndMorphs(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "skinned.glb")
	writeMaxVertsTestGLB(t, in, maxVertsTestGrid(40, 40), true)
	out := filepath.Join(dir, "opt.glb")
	doc := runGLBOpt(t, in, "-o", out, "-max-verts", "500")
	if doc.SplitPrimitives != 1 || doc.MaxPrimitiveVerts > 500 {
		t.Fatalf("splitPrimitives=%d maxPrimitiveVertices=%d", doc.SplitPrimitives, doc.MaxPrimitiveVerts)
	}
	got := readMaxVertsGLTF(t, out)
	prims := got.Meshes[0].Primitives
	if len(prims) < 4 {
		t.Fatalf("got %d primitives, want >= 4 for 1681 vertices under 500", len(prims))
	}
	for i, p := range prims {
		n := got.Accessors[p.Attributes["POSITION"]].Count
		for _, a := range []string{"JOINTS_0", "WEIGHTS_0"} {
			if ai, ok := p.Attributes[a]; !ok || got.Accessors[ai].Count != n {
				t.Errorf("primitive %d %s missing or not one per vertex", i, a)
			}
		}
		if len(p.Targets) != 1 || got.Accessors[p.Targets[0]["POSITION"]].Count != n {
			t.Errorf("primitive %d morph targets = %v, want one with %d deltas", i, p.Targets, n)
		}
	}
	skinned := false
	for _, nd := range got.Nodes {
		skinned = skinned || (nd.Mesh != nil && nd.Skin != nil)
	}
	if !skinned {
		t.Fatal("split mesh node lost its skin")
	}

	// Each vertex keeps its weights and morph delta: compare per position.
	type attrs struct {
		w     math3d.Vec4
		morph math3d.Vec3
	}
	collect := func(path string) map[math3d.Vec3]attrs {
		sc, _, err := loadMeshInput(path)
		if err != nil {
			t.Fatal(err)
		}
		m := map[math3d.Vec3]attrs{}
		for _, d := range sc.Built.Drawables {
			for pi, p := range d.Parts {
				targets := d.MorphTargets(pi)
				if p.Skin == nil || len(targets) != 1 || targets[0].Name != "bulge" {
					t.Fatalf("%s part %d: skin %v, targets %d", path, pi, p.Skin != nil, len(targets))
				}
				for vi, pos := range p.Mesh.Positions {
					m[pos] = attrs{p.Skin.Weights[vi], targets[0].Positions[vi]}
				}
			}
		}
		return m
	}
	want, have := collect(in), collect(out)
	if len(want) != len(have) {
		t.Fatalf("distinct positions %d -> %d", len(want), len(have))
	}
	for pos, a := range want {
		if have[pos] != a {
			t.Fatalf("vertex %v: weights/morph %v -> %v", pos, a, have[pos])
		}
	}
	if a, b := worldTriangles(t, in), worldTriangles(t, out); !slices.Equal(a, b) {
		t.Fatal("world-space triangle sets differ")
	}
}

func TestGLBOptMaxVertsLeavesSmallMeshesByteIdentical(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "scene.glb")
	writeMultiPartTestGLB(t, in, false)
	def, off := filepath.Join(dir, "default.glb"), filepath.Join(dir, "off.glb")
	if doc := runGLBOpt(t, in, "-o", def); doc.SplitPrimitives != 0 {
		t.Fatalf("splitPrimitives = %d, want 0", doc.SplitPrimitives)
	}
	runGLBOpt(t, in, "-o", off, "-max-verts", "0")
	b1, _ := os.ReadFile(def)
	b2, _ := os.ReadFile(off)
	if !bytes.Equal(b1, b2) {
		t.Fatal("meshes under the limit changed with -max-verts")
	}
}
