package clitests5

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/sceneface"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// lodCharacterCoverage is the screen coverage of the levels of the MSFT_lod chains writeLODCharacter writes.
var lodCharacterCoverage = []float32{0.4, 0.15, 0}

// writeLODCharacter writes a skinned character with face decals, whose meshes all have the morph targets smile and blink, as a .glb with levels levels in layout msft, siblings or gltf, with a clip that turns its head and smiles. The body draws a skin and a cloth part; its coarsest level binds one joint fewer and draws both parts with a material of its own.
func writeLODCharacter(t *testing.T, path, layout string, levels int) {
	t.Helper()
	root := scene3d.NewNode("root")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	rig := &scenemodel.Skin{Name: "rig"}
	parent := root
	for i, name := range []string{"hips", "spine", "head"} {
		j := scene3d.NewNode(name)
		if i > 0 {
			j.SetPosition(math3d.Vec3{Y: 0.5})
		}
		j.SetParent(parent, false)
		parent = j
		inv, _ := j.WorldMatrix().Inverse()
		rig.Joints, rig.InverseBind = append(rig.Joints, j), append(rig.InverseBind, inv)
	}
	far := &scenemodel.Skin{Name: "rig_LOD2", Joints: rig.Joints[:2], InverseBind: rig.InverseBind[:2]}
	b.Skins = []*scenemodel.Skin{rig, far}
	material := func(name string, c math3d.Vec4) scenemodel.Material {
		return scenemodel.Material{Name: name, BaseColor: c, Roughness: 0.5}
	}
	mats := []scenemodel.Material{{}, material("Skin", math3d.Vec4{X: 1, Y: 0.8, Z: 0.7, W: 1}), material("Cloth", math3d.Vec4{Z: 1, W: 1}), material("Face", math3d.Vec4{X: 0.2, W: 1}), material("Far", math3d.Vec4{Y: 1, W: 1})}
	// sheet is a curved grid of n by 2n quads from height y0 to y1 at depth z, weighted between the joints of skin by height, with its two targets.
	sheet := func(n int, x0, x1, y0, y1, z float32, skin *scenemodel.Skin) (render3d.Mesh, *scenemodel.PartSkin, []scenemodel.MorphTarget) {
		m := clitest1.AtlasLODGrid(n, 2*n, 1)
		ps := &scenemodel.PartSkin{}
		targets := []scenemodel.MorphTarget{{Name: "smile"}, {Name: "blink"}}
		for i, p := range m.Positions {
			y := y0 + p.Y*(y1-y0)
			m.Positions[i] = math3d.Vec3{X: x0 + p.X*(x1-x0), Y: y, Z: z + 0.2*p.X*p.X}
			at := min(y/0.5, float32(len(skin.Joints)-1))
			j := min(int(at), len(skin.Joints)-2)
			ps.Joints = append(ps.Joints, [4]uint16{uint16(j), uint16(j + 1)})
			ps.Weights = append(ps.Weights, math3d.Vec4{X: 1 - (at - float32(j)), Y: at - float32(j)})
			targets[0].Positions = append(targets[0].Positions, math3d.Vec3{X: 0.1 * p.X, Y: 0.05})
			targets[1].Positions = append(targets[1].Positions, math3d.Vec3{Z: 0.02 * (1 + p.Y)})
		}
		return m, ps, targets
	}
	mesh := uint32(1)
	draw := func(name string, level int, skin *scenemodel.Skin, parts []scenemodel.Part, targets [][]scenemodel.MorphTarget) *scene3d.Node {
		if level > 0 {
			name = fmt.Sprintf("%s_LOD%d", name, level)
		}
		n := scene3d.NewNode(name)
		n.SetParent(root, false)
		b.Objects[name] = n
		d := &scenemodel.Drawable{Node: n, Object: name, MeshName: name, Skin: skin, Parts: parts}
		for pi := range parts {
			if err := d.SetMorphTargets(pi, targets[pi]); err != nil {
				t.Fatal(err)
			}
		}
		b.Drawables = append(b.Drawables, d)
		return n
	}
	var drawn []*scene3d.Node
	for k := range levels {
		skin, ids := rig, []uint32{1, 2}
		if k == 2 {
			skin, ids = far, []uint32{4, 4}
		}
		var parts []scenemodel.Part
		var targets [][]scenemodel.MorphTarget
		for pi, y := range []float32{0, 0.6} {
			m, ps, ts := sheet(8>>k, 0, 1, y, y+0.6, float32(pi), skin)
			parts = append(parts, scenemodel.Part{Mesh: m, MeshID: mesh, Skin: ps, MaterialID: ids[pi], Material: mats[ids[pi]]})
			targets = append(targets, ts)
			mesh++
		}
		n := draw("body", k, skin, parts, targets)
		if k == 0 {
			drawn = append(drawn, n)
		}
	}
	decals, decalSkin, decalTargets := sheet(3, 0.3, 0.7, 1, 1.2, 0.3, rig)
	for k := range levels {
		n := draw("FaceDecals", k, rig, []scenemodel.Part{{Mesh: decals, MeshID: mesh, Skin: decalSkin, MaterialID: 3, Material: mats[3]}}, [][]scenemodel.MorphTarget{decalTargets})
		if k == 0 {
			drawn = append(drawn, n)
		}
	}
	clip := scenemodel.GLBAnimation{Name: "nod", Times: []float32{0, 1}, Channels: []scenemodel.GLBChannel{{Node: rig.Joints[2], Path: scenemodel.GLBPathRotation, Rotations: []math3d.Quat{math3d.QuatIdentity(), math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, 0.4)}}}}
	for _, n := range drawn {
		clip.Channels = append(clip.Channels, scenemodel.GLBChannel{Node: n, Path: scenemodel.GLBPathWeights, Weights: [][]float32{{0, 0}, {1, 0.5}}})
	}
	data, _, err := sceneexportglb.ExportGLB(b, []scenemodel.GLBAnimation{clip})
	if err != nil {
		t.Fatal(err)
	}
	if layout == "msft" && levels > 1 {
		if data, _, err = sceneface.WriteGLBMSFTLOD(data, []string{"body", "FaceDecals"}, levels, lodCharacterCoverage[:levels]); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// lodLevelLines describes every mesh node of the glTF at path, one line each and sorted: its name, parent and MSFT_lod chain with its coverage, its mesh's name, triangles, vertices and material by primitive, the joints of its skin, its morph targets with the sum of each one's deltas over all primitives, and the clip channels that target it. Sums stand for the geometry, whose order kiln glbopt changes.
func lodLevelLines(t *testing.T, path string) []string {
	t.Helper()
	g, err := gltf.Load(clitest1.MustRead(t, path), nil)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	name := func(i int) string {
		if i < 0 {
			return "-"
		}
		return g.Nodes[i].Name
	}
	var lines []string
	for i, n := range g.Nodes {
		if n.Mesh < 0 {
			continue
		}
		var s strings.Builder
		fmt.Fprintf(&s, "%s in %s", n.Name, name(n.Parent))
		if len(n.LODs) > 0 {
			var ids []string
			for _, id := range n.LODs {
				ids = append(ids, name(id))
			}
			fmt.Fprintf(&s, " lods %v at %v", ids, n.LODScreenCoverage)
		}
		if at := (math3d.Vec3{X: n.LocalMatrix[12], Y: n.LocalMatrix[13], Z: n.LocalMatrix[14]}); at != (math3d.Vec3{}) {
			fmt.Fprintf(&s, ", moved %s", roundVec(at))
		}
		if len(n.Extras) > 0 && len(n.LODs) == 0 {
			fmt.Fprintf(&s, ", extras %s", n.Extras)
		}
		m := &g.Meshes[n.Mesh]
		fmt.Fprintf(&s, ", mesh %s", m.Name)
		var at math3d.Vec3
		for _, p := range m.Primitives {
			mat := "-"
			if p.Material >= 0 {
				mat = g.Materials[p.Material].Name
			}
			fmt.Fprintf(&s, " %s:%d/%d", mat, len(p.Indices)/3, len(p.Positions))
			if len(p.VariantMappings) > 0 {
				for _, v := range slices.Sorted(maps.Keys(p.VariantMappings)) {
					fmt.Fprintf(&s, " variant %d draws %s", v, g.Materials[p.VariantMappings[v]].Name)
				}
			}
			for _, v := range p.Positions {
				at = at.Add(v)
			}
		}
		fmt.Fprintf(&s, " sum %s", roundVec(at))
		if n.Skin >= 0 {
			var joints []string
			for _, j := range g.Skins[n.Skin].Joints {
				joints = append(joints, name(j))
			}
			fmt.Fprintf(&s, ", skin %v", joints)
		}
		names := m.TargetNames()
		for ti := range m.Primitives[0].Targets {
			var sum math3d.Vec3
			for _, p := range m.Primitives {
				for _, v := range p.Targets[ti].Positions {
					sum = sum.Add(v)
				}
			}
			target := fmt.Sprint(ti)
			if ti < len(names) {
				target = names[ti]
			}
			fmt.Fprintf(&s, ", %s %s", target, roundVec(sum))
		}
		for _, a := range g.Animations {
			for _, ch := range a.Channels {
				if ch.TargetNode == i {
					fmt.Fprintf(&s, ", %s %s", a.Name, ch.Path)
				}
			}
		}
		lines = append(lines, s.String())
	}
	slices.Sort(lines)
	return lines
}

// roundVec writes v to two decimals, off by a little so the sums above, multiples of 0.005, do not lie where rounding turns.
func roundVec(v math3d.Vec3) string {
	r := func(f float32) float64 { return math.Round((float64(f)+0.0013)*100)/100 + 0 }
	return fmt.Sprintf("(%g %g %g)", r(v.X), r(v.Y), r(v.Z))
}

// engineLevels describes the detail levels NSGo Game loads the model at path with, one line for each level of each drawable: its triangles, vertices, material, joints, morph targets and material variants by part, and what LODNodes says the level has of its own. The meshes below a level, which are drawables of that level alone, are told apart by it.
func engineLevels(t *testing.T, path string) []string {
	t.Helper()
	sc, ds, _, err := climesh.LoadLODInput(path, nil, true)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v %v", path, err, ds)
	}
	describe := func(targets []scenemodel.MorphTarget, variants []scenemodel.PartVariant) string {
		var names []string
		for _, mt := range targets {
			var sum math3d.Vec3
			for _, v := range mt.Positions {
				sum = sum.Add(v)
			}
			names = append(names, mt.Name+roundVec(sum))
		}
		s := fmt.Sprintf("targets %v", names)
		for _, v := range variants {
			s += fmt.Sprintf(", %s draws %s", sc.Built.Variants[v.Variant].Name, v.Material.Name)
		}
		return s
	}
	var lines []string
	for _, d := range sc.Built.Drawables {
		at := roundVec(d.Node.WorldTransform().Pos)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.LODs) == 0 {
				lines = append(lines, fmt.Sprintf("%s part %d, at level %d alone: %d/%d %s at %s, %s", d.Node.Name, pi, d.LODLevel(), len(p.Mesh.Indices)/3, len(p.Mesh.Positions), p.SourceMaterialName(), at, describe(d.MorphTargets(pi), p.Variants)))
				continue
			}
			for k, lv := range p.LODs {
				mat, _ := p.LODMaterial(k)
				targets, variants := d.LODMorphTargets(pi, k), lv.Variants
				if k == 0 {
					targets = d.MorphTargets(pi)
				}
				if variants == nil {
					variants = p.Variants
				}
				s := fmt.Sprintf("%s part %d level %d: %d/%d %s above %g, joints %v, %d extra, %s", d.Node.Name, pi, k, lv.Triangles, lv.Vertices, mat.Name, lv.MinScreenRatio, lv.SkinJoints, len(lv.Extra), describe(targets, variants))
				if k < len(d.LODNodes) {
					n := d.LODNodes[k]
					if n.Node != nil {
						s += ", at " + roundVec(n.Node.WorldTransform().Pos)
					}
					s += fmt.Sprintf(", extras %s, mesh %q, skin %q, weights %v", n.Extras, n.MeshName, n.SkinName, d.LODMorphWeights(k))
				}
				lines = append(lines, s)
			}
		}
	}
	slices.Sort(lines)
	return lines
}

// TestLODToolsKeepCharacter runs kiln glbopt on a skinned character with a face decal and morph targets on every level, in both layouts and as kiln lodgen writes it, and checks that every level comes out with its node name, geometry, materials, skin, morph targets, screen coverage and layout, and that NSGo Game loads the same levels as before.
func TestLODToolsKeepCharacter(t *testing.T) {
	check := func(t *testing.T, in, out string) {
		t.Helper()
		clitest1.RunGLBOpt(t, in, "-o", out)
		for _, c := range []struct {
			what      string
			got, want []string
		}{{"file", lodLevelLines(t, out), lodLevelLines(t, in)}, {"NSGo Game", engineLevels(t, out), engineLevels(t, in)}} {
			if len(c.want) == 0 || !slices.Equal(c.got, c.want) {
				t.Errorf("%s holds after glbopt\n%s\nwant\n%s", c.what, strings.Join(c.got, "\n"), strings.Join(c.want, "\n"))
			}
		}
	}
	// Under msft the levels of the decals are children of the body's, which NSGo Game loads as a drawable for each.
	for _, layout := range []string{"msft", "siblings"} {
		t.Run(layout, func(t *testing.T) {
			dir := t.TempDir()
			in, out := filepath.Join(dir, "in.glb"), filepath.Join(dir, "out.glb")
			writeLODCharacter(t, in, layout, 3)
			if n := len(engineLevels(t, in)); n != 9 {
				t.Fatalf("NSGo Game loads %d levels of the character's parts, want 9", n)
			}
			check(t, in, out)
		})
	}
	t.Run("lodgen", func(t *testing.T) {
		dir := t.TempDir()
		in, lods, out := filepath.Join(dir, "in.glb"), filepath.Join(dir, "lods.glb"), filepath.Join(dir, "out.glb")
		writeLODCharacter(t, in, "siblings", 1)
		if code, stdout, stderr := clitest1.RunCapture(t, "lodgen", in, "-ratios", "1,0.5,0.25", "-bone-lod", "2:hea*", "-o", lods, "-json"); code != clicore.ExitOK {
			t.Fatalf("lodgen: exit %d\n%s\n%s", code, stdout, stderr)
		}
		for _, lv := range engineLevels(t, lods) {
			if !strings.Contains(lv, "smile(") || !strings.Contains(lv, "blink(") {
				t.Errorf("lodgen left targets off: %s", lv)
			}
		}
		check(t, lods, out)
	})
	t.Run("lodgen far card", func(t *testing.T) {
		dir := t.TempDir()
		in, lods, out := filepath.Join(dir, "in.glb"), filepath.Join(dir, "lods.glb"), filepath.Join(dir, "out.glb")
		writeLODCharacter(t, in, "siblings", 1)
		if code, stdout, stderr := clitest1.RunCapture(t, "lodgen", in, "-ratios", "1,0.5", "-far-lod", "tri", "-far-size", "64", "-o", lods, "-json"); code != clicore.ExitOK {
			t.Fatalf("lodgen: exit %d\n%s\n%s", code, stdout, stderr)
		}
		// The card is a level of the body, alone at its distance, and NSGo Game draws it although the body is skinned and it is not.
		sc, _, chains, err := climesh.LoadLODInput(lods, nil, true)
		if err != nil {
			t.Fatal(err)
		}
		if chains.Levels != 3 {
			t.Fatalf("NSGo Game loads chains %+v, want 3 levels", chains)
		}
		cards := 0
		for _, d := range sc.Built.Drawables {
			for pi := range d.Parts {
				if lvs := d.Parts[pi].LODs; len(lvs) == 3 && len(lvs[2].Mesh.Positions) > 0 {
					cards++
					if d.Skin == nil || lvs[2].Skin != nil || lvs[2].Material == nil || lvs[2].Triangles != 6 {
						t.Errorf("%s has card %+v, want 6 rigid triangles in a material of their own on a skinned drawable", d.Node.Name, lvs[2])
					}
				}
			}
		}
		if cards != 1 {
			t.Errorf("%d parts have a card, want 1", cards)
		}
		check(t, lods, out)
		// The levels the model came with leave it, so the card alone follows the finest one.
		alone := filepath.Join(dir, "alone.glb")
		if code, stdout, stderr := clitest1.RunCapture(t, "lodgen", lods, "-ratios", "1", "-far-lod", "tri", "-far-size", "64", "-o", alone, "-json"); code != clicore.ExitOK {
			t.Fatalf("lodgen with levels: exit %d\n%s\n%s", code, stdout, stderr)
		}
		if _, _, chains, err = climesh.LoadLODInput(alone, nil, true); err != nil || chains.Levels != 2 {
			t.Fatalf("NSGo Game loads chains %+v, %v, want the finest level and the card", chains, err)
		}
	})
	t.Run("check", func(t *testing.T) {
		in := filepath.Join(t.TempDir(), "in.glb")
		writeLODCharacter(t, in, "msft", 3)
		// The decals of the coarser bodies lie where the finest one's do, and are never drawn beside them.
		if code, stdout, stderr := clitest1.RunCapture(t, "check", in, "-json"); code != clicore.ExitOK || strings.Contains(stdout, "coplanar-overlap") {
			t.Errorf("check: exit %d\n%s\n%s", code, stdout, stderr)
		}
	})
	t.Run("lodpack", func(t *testing.T) {
		dir := t.TempDir()
		in, pack := filepath.Join(dir, "in.glb"), filepath.Join(dir, "pack")
		writeLODCharacter(t, in, "msft", 3)
		if code, stdout, stderr := clitest1.RunCapture(t, "lodpack", in, "-out-dir", pack, "-ratios", "1,0.5", "-repair=false", "-skip-icon", "-collider", "none", "-json"); code != clicore.ExitOK {
			t.Fatalf("lodpack: exit %d\n%s\n%s", code, stdout, stderr)
		}
		for _, f := range []string{"mesh_lod0.glb", "mesh_lod1.glb"} {
			lines := lodLevelLines(t, filepath.Join(pack, f))
			if len(lines) != 2 {
				t.Fatalf("%s holds %q, want the body and its decals at one level", f, lines)
			}
			for _, l := range lines {
				if !strings.Contains(l, "skin [hips spine head]") || !strings.Contains(l, "smile (") || !strings.Contains(l, "blink (") {
					t.Errorf("%s: %s, want the whole skin and both targets", f, l)
				}
			}
		}
		// The finest level is written as it came, its node named without the levels.
		_, want, _ := strings.Cut(lodLevelLines(t, in)[3], ", mesh ")
		if got := lodLevelLines(t, filepath.Join(pack, "mesh_lod0.glb"))[1]; !strings.HasPrefix(got, "body in") || !strings.HasSuffix(got, want) {
			t.Errorf("mesh_lod0.glb holds %s, want the finest body, %s", got, want)
		}
	})
}

// oddLODLevels are edits of a character writeLODCharacter wrote that give level 1 of its body something of its own.
var oddLODLevels = []struct {
	name string
	edit func(n map[string]map[string]any, doc map[string]any)
}{
	{"transform", func(n map[string]map[string]any, _ map[string]any) {
		n["body_LOD1"]["translation"] = []float64{3, 0, 0}
	}},
	{"extras", func(n map[string]map[string]any, _ map[string]any) {
		n["body_LOD1"]["extras"] = map[string]any{"tag": 1}
	}},
	{"mesh name", func(n map[string]map[string]any, doc map[string]any) {
		glbMesh(n["body_LOD1"], doc)["name"] = "Cube.003"
	}},
	{"child", func(n map[string]map[string]any, doc map[string]any) {
		nodes := doc["nodes"].([]any)
		far := n["body_LOD2"]
		children, _ := n["body_LOD1"]["children"].([]any)
		n["body_LOD1"]["children"] = append(children, len(nodes))
		doc["nodes"] = append(nodes, map[string]any{"name": "hat", "mesh": far["mesh"], "skin": far["skin"]})
	}},
	{"animated weights", func(n map[string]map[string]any, doc map[string]any) {
		clip := doc["animations"].([]any)[0].(map[string]any)
		channels := clip["channels"].([]any)
		at := slices.IndexFunc(channels, func(ch any) bool { return ch.(map[string]any)["target"].(map[string]any)["path"] == "weights" })
		level := slices.IndexFunc(doc["nodes"].([]any), func(n any) bool { return n.(map[string]any)["name"] == "body_LOD1" })
		clip["channels"] = append(channels, map[string]any{"sampler": channels[at].(map[string]any)["sampler"], "target": map[string]any{"path": "weights", "node": level}})
	}},
	{"variants", func(n map[string]map[string]any, doc map[string]any) {
		doc["extensions"] = map[string]any{"KHR_materials_variants": map[string]any{"variants": []any{map[string]any{"name": "red"}}}}
		used, _ := doc["extensionsUsed"].([]any)
		doc["extensionsUsed"] = append(used, "KHR_materials_variants")
		for _, p := range glbMesh(n["body_LOD1"], doc)["primitives"].([]any) {
			p.(map[string]any)["extensions"] = map[string]any{"KHR_materials_variants": map[string]any{"mappings": []any{map[string]any{"material": 2, "variants": []int{0}}}}}
		}
	}},
}

// glbMesh returns the mesh of node n of doc.
func glbMesh(n, doc map[string]any) map[string]any {
	return doc["meshes"].([]any)[int(n["mesh"].(float64))].(map[string]any)
}

// TestGLBOptKeepsOddLODChains runs kiln glbopt, in both layouts, on chains whose level 1 has something of its own, and checks that every level comes out of the file and of NSGo Game as it was.
func TestGLBOptKeepsOddLODChains(t *testing.T) {
	for _, layout := range []string{"siblings", "msft"} {
		for _, c := range oddLODLevels {
			t.Run(layout+" "+c.name, func(t *testing.T) {
				dir := t.TempDir()
				in, out := filepath.Join(dir, "in.glb"), filepath.Join(dir, "out.glb")
				writeLODCharacter(t, in, layout, 3)
				plain := engineLevels(t, in)
				editGLB(t, in, c.edit)
				if slices.Equal(engineLevels(t, in), plain) {
					t.Fatal("NSGo Game loads the level without what it has of its own")
				}
				clitest1.RunGLBOpt(t, in, "-o", out)
				if got, want := lodLevelLines(t, out), lodLevelLines(t, in); !slices.Equal(got, want) {
					t.Errorf("file holds after glbopt\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
				}
				if got, want := engineLevels(t, out), engineLevels(t, in); !slices.Equal(got, want) {
					t.Errorf("NSGo Game loads after glbopt\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
				}
			})
		}
	}
}

// TestGLBOptWarnsOfLODLevel checks that kiln glbopt says what it leaves out of a chain: a level NSGo Game cannot pose with the finest one's skin, and the morph targets of a level that has another number of them.
func TestGLBOptWarnsOfLODLevel(t *testing.T) {
	for name, tc := range map[string]struct {
		edit func(n map[string]map[string]any, doc map[string]any)
		want string
	}{
		"skin": {func(n map[string]map[string]any, doc map[string]any) {
			nodes := doc["nodes"].([]any)
			n["hips"]["children"] = append(n["hips"]["children"].([]any), len(nodes))
			doc["nodes"] = append(nodes, map[string]any{"name": "tail"})
			skins := doc["skins"].([]any)
			skin := maps.Clone(skins[int(n["body"]["skin"].(float64))].(map[string]any))
			joints := slices.Clone(skin["joints"].([]any))
			joints[2] = len(nodes)
			skin["name"], skin["joints"] = "tail rig", joints
			n["body_LOD1"]["skin"] = len(skins)
			doc["skins"] = append(skins, skin)
		}, "so it is left out"},
		"morph targets": {func(n map[string]map[string]any, doc map[string]any) {
			mesh := glbMesh(n["body_LOD1"], doc)
			delete(mesh, "weights")
			delete(mesh, "extras")
			for _, p := range mesh["primitives"].([]any) {
				p := p.(map[string]any)
				targets := p["targets"].([]any)
				p["targets"] = append(slices.Clone(targets), targets[0])
			}
		}, "so they are left out"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			in, out := filepath.Join(dir, "in.glb"), filepath.Join(dir, "out.glb")
			writeLODCharacter(t, in, "siblings", 3)
			editGLB(t, in, tc.edit)
			code, stdout, stderr := clitest1.RunCapture(t, "glbopt", in, "-o", out, "-json")
			if code != clicore.ExitOK {
				t.Fatalf("glbopt: exit %d\n%s\n%s", code, stdout, stderr)
			}
			if !strings.Contains(stdout, string(diag.CodeLODSkipped)) || !strings.Contains(stdout, "body_LOD1") || !strings.Contains(stdout, tc.want) || strings.Contains(stdout, "body_LOD2") {
				t.Errorf("glbopt reports\n%s\nwant a warning about body_LOD1 alone, %s", stdout, tc.want)
			}
		})
	}
}

// TestGLBOptNamesMSFTAlternates checks that kiln glbopt keeps the MSFT_lod chain of a node whose alternates have names of their own, under names that follow the finest node's.
func TestGLBOptNamesMSFTAlternates(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.glb"), filepath.Join(dir, "out.glb")
	writeLODCharacter(t, in, "msft", 3)
	want, levels := lodLevelLines(t, in), engineLevels(t, in)
	editGLB(t, in, func(n map[string]map[string]any, _ map[string]any) {
		n["body_LOD1"]["name"], n["body_LOD2"]["name"] = "near", "far"
	})
	clitest1.RunGLBOpt(t, in, "-o", out)
	if got := lodLevelLines(t, out); !slices.Equal(got, want) {
		t.Errorf("file holds after glbopt\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if got := engineLevels(t, out); !slices.Equal(got, levels) {
		t.Errorf("NSGo Game loads\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(levels, "\n"))
	}
}

// editGLB rewrites the JSON of the .glb at path with edit, which gets its nodes and the whole document.
func editGLB(t *testing.T, path string, edit func(nodes map[string]map[string]any, doc map[string]any)) {
	t.Helper()
	parts, bin, err := scenelod.GlbParts(clitest1.MustRead(t, path))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(parts)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	nodes := map[string]map[string]any{}
	for _, n := range doc["nodes"].([]any) {
		n := n.(map[string]any)
		if name, ok := n["name"].(string); ok {
			nodes[name] = n
		}
	}
	edit(nodes, doc)
	if raw, err = json.Marshal(doc); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, scenecore1.PackGLB(raw, bin), 0o644); err != nil {
		t.Fatal(err)
	}
}
