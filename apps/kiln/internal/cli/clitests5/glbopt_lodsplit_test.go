package clitests5

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// lodTestLevel is one level of a test LOD chain: its mesh and, on a skinned chain, its influences on the chain's skin.
type lodTestLevel struct {
	mesh render3d.Mesh
	skin *scenemodel.PartSkin
}

// skinnedStripLevel is a strip up Y of rows segments, each step tall, skinned to a chain of joints joints one unit apart, a vertex at height y weighing on joints y-1 and y.
func skinnedStripLevel(rows, step, joints int) lodTestLevel {
	var lv lodTestLevel
	lv.skin = &scenemodel.PartSkin{}
	for r := 0; r <= rows; r++ {
		y := r * step
		for c := range 2 {
			lv.mesh.Positions = append(lv.mesh.Positions, math3d.Vec3{X: float32(c), Y: float32(y)})
			lv.mesh.Normals = append(lv.mesh.Normals, math3d.Vec3{Z: 1})
			lv.mesh.UVs = append(lv.mesh.UVs, math3d.Vec2{X: float32(c), Y: float32(y) / float32(rows*step)})
			a, b := min(max(y-1, 0), joints-1), min(y, joints-1)
			lv.skin.Joints = append(lv.skin.Joints, [4]uint16{uint16(a), uint16(b)})
			if a == b {
				lv.skin.Weights = append(lv.skin.Weights, math3d.Vec4{X: 1})
			} else {
				lv.skin.Weights = append(lv.skin.Weights, math3d.Vec4{X: 0.5, Y: 0.5})
			}
		}
	}
	for r := range rows {
		v := uint32(2 * r)
		lv.mesh.Indices = append(lv.mesh.Indices, v, v+1, v+2, v+2, v+1, v+3)
	}
	return lv
}

// writeLODChainGLB writes a GLB whose node body draws levels as a LOD chain in layout msft or siblings, as kiln mesh -lods writes one, skinned to a chain of joints joints when the levels are skinned, beside a rigid box no chain holds.
func writeLODChainGLB(t *testing.T, path, layout string, joints int, levels []lodTestLevel) {
	t.Helper()
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	var skin *scenemodel.Skin
	if joints > 0 {
		skin = &scenemodel.Skin{Name: "rig"}
		parent := root
		for i := range joints {
			j := scene3d.NewNode(fmt.Sprintf("j%d", i))
			if i > 0 {
				j.SetLocal(math3d.Transform{Pos: math3d.Vec3{Y: 1}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
			}
			j.SetParent(parent, false)
			parent = j
			inv, _ := j.WorldMatrix().Inverse()
			skin.Joints = append(skin.Joints, j)
			skin.InverseBind = append(skin.InverseBind, inv)
		}
	}
	mat := scenemodel.Material{Name: "body", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}}
	for k, lv := range levels {
		name := "body"
		if k > 0 {
			name = fmt.Sprintf("body_LOD%d", k)
		}
		n := scene3d.NewNode(name)
		n.SetParent(root, false)
		b.Objects[name] = n
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{
			Node: n, Object: name, Skin: skin,
			Parts: []scenemodel.Part{{Mesh: lv.mesh, MeshID: uint32(k + 1), MaterialID: 1, Material: mat, Skin: lv.skin}},
		})
	}
	box := scene3d.NewNode("box")
	box.SetLocal(math3d.Transform{Pos: math3d.Vec3{X: 5}, Rot: math3d.QuatIdentity(), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}})
	box.SetParent(root, false)
	b.Objects["box"] = box
	b.Drawables = append(b.Drawables, &scenemodel.Drawable{
		Node: box, Object: "box",
		Parts: []scenemodel.Part{{Mesh: clitest1.MaxVertsTestGrid(2, 2), MeshID: uint32(len(levels) + 1), MaterialID: 2, Material: scenemodel.Material{Name: "box", BaseColor: math3d.Vec4{X: 0.2, Y: 0.4, Z: 0.8, W: 1}}}},
	})
	if skin != nil {
		b.Skins = []*scenemodel.Skin{skin}
	}
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export LOD chain: %v", err)
	}
	if layout == "msft" {
		cov := make([]float32, len(levels))
		for i := range cov {
			cov[i] = scenemodel.DefaultLODScreenRatio(i, len(levels))
		}
		if data, _, err = sceneface.WriteGLBMSFTLOD(data, []string{"body"}, len(levels), cov); err != nil {
			t.Fatalf("MSFT_lod: %v", err)
		}
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// lodChainNode is what a level of a written LOD chain draws: each primitive's vertex and triangle count and the joints of the node's skin, nil when rigid.
type lodChainNode struct {
	verts, tris []int
	joints      []int
}

// readLODChains returns, for every finest-level node of the .glb at path with coarser levels, what each level draws, finest first, under either layout, and whether the file uses MSFT_lod.
func readLODChains(t *testing.T, path string) (map[string][]lodChainNode, bool) {
	t.Helper()
	data := clitest1.MustRead(t, path)
	jLen := binary.LittleEndian.Uint32(data[12:16])
	var doc struct {
		ExtensionsUsed []string `json:"extensionsUsed"`
		Nodes          []struct {
			Name       string `json:"name"`
			Mesh       *int   `json:"mesh"`
			Skin       *int   `json:"skin"`
			Extensions struct {
				MSFTLOD *struct {
					IDs []int `json:"ids"`
				} `json:"MSFT_lod"`
			} `json:"extensions"`
		} `json:"nodes"`
		Meshes []struct {
			Primitives []struct {
				Attributes map[string]int `json:"attributes"`
				Indices    int            `json:"indices"`
			} `json:"primitives"`
		} `json:"meshes"`
		Accessors []struct {
			Count int `json:"count"`
		} `json:"accessors"`
		Skins []struct {
			Joints []int `json:"joints"`
		} `json:"skins"`
	}
	if err := json.Unmarshal(data[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	node := func(ni int) lodChainNode {
		var out lodChainNode
		n := doc.Nodes[ni]
		if n.Mesh != nil {
			for _, p := range doc.Meshes[*n.Mesh].Primitives {
				out.verts = append(out.verts, doc.Accessors[p.Attributes["POSITION"]].Count)
				out.tris = append(out.tris, doc.Accessors[p.Indices].Count/3)
			}
		}
		if n.Skin != nil {
			out.joints = doc.Skins[*n.Skin].Joints
		}
		return out
	}
	chains := map[string][]lodChainNode{}
	if slices.Contains(doc.ExtensionsUsed, "MSFT_lod") {
		for i, n := range doc.Nodes {
			if n.Extensions.MSFTLOD == nil {
				continue
			}
			levels := []lodChainNode{node(i)}
			for _, id := range n.Extensions.MSFTLOD.IDs {
				levels = append(levels, node(id))
			}
			chains[n.Name] = levels
		}
		return chains, true
	}
	byName := map[string]int{}
	for i, n := range doc.Nodes {
		byName[n.Name] = i
	}
	for i, n := range doc.Nodes {
		if n.Mesh == nil {
			continue
		}
		if _, _, ok := gltf.ParseLODNodeName(n.Name); ok {
			continue
		}
		levels := []lodChainNode{node(i)}
		for k := 1; ; k++ {
			li, ok := byName[fmt.Sprintf("%s_LOD%d", n.Name, k)]
			if !ok {
				break
			}
			levels = append(levels, node(li))
		}
		if len(levels) > 1 {
			chains[n.Name] = levels
		}
	}
	return chains, false
}

// TestGLBOptMaxVertsKeepsLODChains splits every level of a LOD chain under -max-verts and checks that each level's primitives fit the limit, every level is still in the chain and draws its triangles, and the chain's layout is kept.
func TestGLBOptMaxVertsKeepsLODChains(t *testing.T) {
	const maxVerts = 300
	levels := []lodTestLevel{{mesh: clitest1.MaxVertsTestGrid(40, 40)}, {mesh: clitest1.MaxVertsTestGrid(20, 20)}, {mesh: clitest1.MaxVertsTestGrid(10, 10)}}
	for _, layout := range []string{"msft", "siblings"} {
		t.Run(layout, func(t *testing.T) {
			dir := t.TempDir()
			in := filepath.Join(dir, "chain.glb")
			writeLODChainGLB(t, in, layout, 0, levels)
			out := filepath.Join(dir, "out.glb")
			doc := clitest1.RunGLBOpt(t, in, "-o", out, "-max-verts", fmt.Sprint(maxVerts))
			if doc.SplitPrimitives < 2 || doc.MaxPrimitiveVerts > maxVerts {
				t.Fatalf("splitPrimitives=%d maxPrimitiveVertices=%d, want >= 2 and <= %d", doc.SplitPrimitives, doc.MaxPrimitiveVerts, maxVerts)
			}
			chains, msft := readLODChains(t, out)
			if msft != (layout == "msft") || len(chains) != 1 || len(chains["body"]) != len(levels) {
				t.Fatalf("chains %v (MSFT_lod %v), want body with %d levels", chains, msft, len(levels))
			}
			for k, lv := range chains["body"] {
				tris := 0
				for pi, n := range lv.verts {
					if n > maxVerts {
						t.Errorf("level %d primitive %d has %d vertices, want <= %d", k, pi, n, maxVerts)
					}
					tris += lv.tris[pi]
				}
				if want := len(levels[k].mesh.Indices) / 3; tris != want {
					t.Errorf("level %d draws %d triangles, want %d", k, tris, want)
				}
				if wantPieces := len(levels[k].mesh.Positions) > maxVerts; wantPieces != (len(lv.verts) > 1) {
					t.Errorf("level %d has %d primitives for %d vertices", k, len(lv.verts), len(levels[k].mesh.Positions))
				}
			}
			again := filepath.Join(dir, "again.glb")
			clitest1.RunGLBOpt(t, in, "-o", again, "-max-verts", fmt.Sprint(maxVerts))
			if !bytes.Equal(clitest1.MustRead(t, out), clitest1.MustRead(t, again)) {
				t.Error("-max-verts output of a LOD chain differs between runs")
			}
		})
	}
}

// TestGLBOptMaxJointsKeepsLevelPlace checks that each palette -max-joints splits off a chain draws a coarser level that has a transform of its own there, and that only the first keeps its extras.
func TestGLBOptMaxJointsKeepsLevelPlace(t *testing.T) {
	const joints = 8
	levels := []lodTestLevel{skinnedStripLevel(8, 1, joints), skinnedStripLevel(4, 2, joints), skinnedStripLevel(2, 4, joints)}
	for _, layout := range []string{"msft", "siblings"} {
		t.Run(layout, func(t *testing.T) {
			dir := t.TempDir()
			in, out := filepath.Join(dir, "chain.glb"), filepath.Join(dir, "out.glb")
			writeLODChainGLB(t, in, layout, joints, levels)
			editGLB(t, in, func(n map[string]map[string]any, _ map[string]any) {
				n["body_LOD1"]["translation"] = []float64{3, 0, 0}
				n["body_LOD1"]["extras"] = map[string]any{"tag": 1}
			})
			clitest1.RunGLBOpt(t, in, "-o", out, "-max-joints", "6")
			moved, tagged := 0, 0
			for _, l := range lodLevelLines(t, out) {
				if !strings.HasPrefix(l, "body") {
					continue
				}
				if strings.Contains(l, "moved (3 0 0)") != strings.Contains(l, "_LOD1 in") {
					t.Errorf("%s: want level 1 of each palette, and no other, moved by 3", l)
				}
				if strings.Contains(l, "moved") {
					moved++
				}
				if strings.Contains(l, `"tag"`) {
					tagged++
				}
			}
			if chains, _ := readLODChains(t, out); moved != len(chains) || moved < 2 || tagged != 1 {
				t.Errorf("%d palettes, %d with level 1 moved and %d with its extras, want all and one", len(chains), moved, tagged)
			}
		})
	}
}

// TestGLBOptMaxJointsKeepsLODChains splits a skinned LOD chain into joint palettes under -max-joints and checks that every palette is a chain of its own with every level, each level's skin within the limit and the same as its finest level's, every level drawing all its triangles across the palettes, NSGo Game reading each palette's levels back, and a limit the levels cannot share palettes under being refused.
func TestGLBOptMaxJointsKeepsLODChains(t *testing.T) {
	const joints, maxJoints = 8, 6
	levels := []lodTestLevel{skinnedStripLevel(8, 1, joints), skinnedStripLevel(4, 2, joints), skinnedStripLevel(2, 4, joints)}
	for _, layout := range []string{"msft", "siblings"} {
		t.Run(layout, func(t *testing.T) {
			dir := t.TempDir()
			in := filepath.Join(dir, "chain.glb")
			writeLODChainGLB(t, in, layout, joints, levels)
			out := filepath.Join(dir, "out.glb")
			doc := clitest1.RunGLBOpt(t, in, "-o", out, "-max-joints", fmt.Sprint(maxJoints))
			if doc.SkinsSplit == 0 || len(doc.UnboundJoints) != 0 {
				t.Fatalf("skinsSplit=%d unboundJoints=%v", doc.SkinsSplit, doc.UnboundJoints)
			}
			chains, msft := readLODChains(t, out)
			if msft != (layout == "msft") || len(chains) < 2 {
				t.Fatalf("chains %v (MSFT_lod %v), want one per joint palette", chains, msft)
			}
			tris := make([]int, len(levels))
			for base, chain := range chains {
				if len(chain) != len(levels) {
					t.Errorf("%s: %d levels, want %d", base, len(chain), len(levels))
					continue
				}
				for k, lv := range chain {
					if len(lv.joints) == 0 || len(lv.joints) > maxJoints {
						t.Errorf("%s level %d: skin of %d joints, want 1..%d", base, k, len(lv.joints), maxJoints)
					}
					if !slices.Equal(lv.joints, chain[0].joints) {
						t.Errorf("%s level %d: skin joints %v, want its finest level's %v", base, k, lv.joints, chain[0].joints)
					}
					for _, n := range lv.tris {
						tris[k] += n
					}
				}
			}
			for k := range levels {
				if want := len(levels[k].mesh.Indices) / 3; tris[k] != want {
					t.Errorf("level %d draws %d triangles across palettes, want %d", k, tris[k], want)
				}
			}
			if layout == "siblings" {
				sc, _, err := climesh.LoadMeshInput(out)
				if err != nil {
					t.Fatal(err)
				}
				paired := 0
				for _, d := range sc.Built.Drawables {
					if d.Skin == nil {
						continue
					}
					for _, p := range d.Parts {
						// Part.LODs lists the finest level first.
						if len(p.LODs) != len(levels) {
							t.Errorf("NSGo Game reads %d levels on %s, want %d", len(p.LODs), d.Node.Name, len(levels))
						}
					}
					paired++
				}
				if paired != len(chains) {
					t.Errorf("NSGo Game reads %d skinned drawables, want one per palette (%d)", paired, len(chains))
				}
			}
			again := filepath.Join(dir, "again.glb")
			clitest1.RunGLBOpt(t, in, "-o", again, "-max-joints", fmt.Sprint(maxJoints))
			if !bytes.Equal(clitest1.MustRead(t, out), clitest1.MustRead(t, again)) {
				t.Error("-max-joints output of a LOD chain differs between runs")
			}
			// Under 4 joints the finest level's palettes leave the coarser levels' wider triangles no room.
			var stdout, stderr bytes.Buffer
			if code := cliassetgraph.Run([]string{"glbopt", in, "-o", filepath.Join(dir, "tight.glb"), "-max-joints", "4"}, nil, &stdout, &stderr); code == clicore.ExitOK || !strings.Contains(stderr.String(), "LOD level") {
				t.Errorf("-max-joints 4 exit=%d stderr=%q, want a refusal naming the LOD level", code, stderr.String())
			}
		})
	}
}

// writeGLTFFromGLB writes the .glb at glbPath as a .gltf at path with its buffer inline.
func writeGLTFFromGLB(t *testing.T, glbPath, path string) {
	t.Helper()
	data := clitest1.MustRead(t, glbPath)
	jLen := binary.LittleEndian.Uint32(data[12:16])
	var doc map[string]any
	if err := json.Unmarshal(data[20:20+jLen], &doc); err != nil {
		t.Fatal(err)
	}
	bin := data[20+jLen+8:]
	buffers := doc["buffers"].([]any)
	buffers[0].(map[string]any)["uri"] = "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(bin)
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestGLBOptKeepsGLTFLODChains optimizes a .gltf whose _LOD<n> nodes NSGo Game loads as one drawable's levels and checks that kiln glbopt writes every level as a _LOD<n> node again, also when -max-verts and -max-joints split the levels, each level within the limits.
func TestGLBOptKeepsGLTFLODChains(t *testing.T) {
	cases := []struct {
		name   string
		joints int
		levels []lodTestLevel
		args   []string
		check  func(t *testing.T, base string, k int, lv lodChainNode)
	}{
		{name: "plain", levels: []lodTestLevel{{mesh: clitest1.MaxVertsTestGrid(8, 8)}, {mesh: clitest1.MaxVertsTestGrid(4, 4)}}},
		{
			name: "max-verts", levels: []lodTestLevel{{mesh: clitest1.MaxVertsTestGrid(40, 40)}, {mesh: clitest1.MaxVertsTestGrid(20, 20)}, {mesh: clitest1.MaxVertsTestGrid(10, 10)}}, args: []string{"-max-verts", "300"},
			check: func(t *testing.T, base string, k int, lv lodChainNode) {
				for pi, n := range lv.verts {
					if n > 300 {
						t.Errorf("%s level %d primitive %d has %d vertices, want <= 300", base, k, pi, n)
					}
				}
			},
		},
		{
			name: "max-joints", joints: 8, levels: []lodTestLevel{skinnedStripLevel(8, 1, 8), skinnedStripLevel(4, 2, 8), skinnedStripLevel(2, 4, 8)}, args: []string{"-max-joints", "6"},
			check: func(t *testing.T, base string, k int, lv lodChainNode) {
				if len(lv.joints) == 0 || len(lv.joints) > 6 {
					t.Errorf("%s level %d: skin of %d joints, want 1..6", base, k, len(lv.joints))
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			glb := filepath.Join(dir, "chain.glb")
			writeLODChainGLB(t, glb, "siblings", tc.joints, tc.levels)
			in := filepath.Join(dir, "chain.gltf")
			writeGLTFFromGLB(t, glb, in)
			out := filepath.Join(dir, "out.glb")
			clitest1.RunGLBOpt(t, append([]string{in, "-o", out}, tc.args...)...)
			chains, msft := readLODChains(t, out)
			if msft || len(chains) == 0 {
				t.Fatalf("chains %v (MSFT_lod %v), want _LOD<n> nodes", chains, msft)
			}
			tris := make([]int, len(tc.levels))
			for base, chain := range chains {
				if len(chain) != len(tc.levels) {
					t.Errorf("%s: %d levels, want %d", base, len(chain), len(tc.levels))
					continue
				}
				for k, lv := range chain {
					for _, n := range lv.tris {
						tris[k] += n
					}
					if tc.check != nil {
						tc.check(t, base, k, lv)
					}
				}
			}
			for k := range tc.levels {
				if want := len(tc.levels[k].mesh.Indices) / 3; tris[k] != want {
					t.Errorf("level %d draws %d triangles, want %d", k, tris[k], want)
				}
			}
		})
	}
}
