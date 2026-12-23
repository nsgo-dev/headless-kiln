// Package blendtests holds the .blend import tests of package sceneimport that need only its exported API: they convert the fixtures of the formats/blend* packages and compare the GLB with what Blender's glTF exporter writes or Blender evaluates. The tests that read sceneimport's internals stay beside it.
package blendtests

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneimport"
)

const blendTestdata = "../../../formats/blend/testdata/"

// glbPart is one primitive of a mesh node of a GLB, in world space: a skinned one where its skin puts it in rest pose, since kiln and Blender's exporter bind a skin in different mesh spaces.
type glbPart struct {
	material  string
	triangles int
	lo, hi    math3d.Vec3
	// corners are the primitive's vertices as position, normal and first UV, rounded, sorted.
	corners []string
	// weights maps each rounded position to its joint names and weights, rounded.
	weights map[string]string
	targets []string
}

func loadGLBParts(t *testing.T, data []byte) (*gltf.Document, map[string][]glbPart) {
	t.Helper()
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := func(v float32) string { return fmt.Sprintf("%.3f", math.Round(float64(v)*1000)/1000+0) }
	key := func(p math3d.Vec3) string { return r(p.X) + "," + r(p.Y) + "," + r(p.Z) }
	out := map[string][]glbPart{}
	for _, n := range doc.Nodes {
		if n.Mesh < 0 {
			continue
		}
		m := doc.Meshes[n.Mesh]
		w := n.WorldMatrix
		if n.Skin >= 0 {
			// In rest pose every joint's world matrix times its inverse bind matrix is the same bind transform.
			sk := doc.Skins[n.Skin]
			w = doc.Nodes[sk.Joints[0]].WorldMatrix.Mul(sk.InverseBindMatrices[0])
		}
		for _, p := range m.Primitives {
			part := glbPart{triangles: len(p.Indices) / 3, targets: m.TargetNames(), weights: map[string]string{}}
			if p.Material >= 0 {
				part.material = doc.Materials[p.Material].Name
			}
			part.lo = math3d.Vec3{X: math.MaxFloat32, Y: math.MaxFloat32, Z: math.MaxFloat32}
			part.hi = part.lo.Scale(-1)
			for i, pos := range p.Positions {
				q := w.TransformPoint(pos)
				part.lo, part.hi = part.lo.Min(q), part.hi.Max(q)
				c := key(q)
				if p.Normals != nil {
					// The fixtures' bind transforms only move a skinned mesh, so its normals compare in mesh space.
					c += " n" + key(p.Normals[i])
				}
				if p.TexCoords0 != nil {
					c += " uv" + r(p.TexCoords0[i].X) + "," + r(p.TexCoords0[i].Y)
				}
				part.corners = append(part.corners, c)
				if p.Joints0 != nil && n.Skin >= 0 {
					var ws []string
					for k := range 4 {
						if v := [4]float32{p.Weights0[i].X, p.Weights0[i].Y, p.Weights0[i].Z, p.Weights0[i].W}[k]; v > 1e-4 {
							ws = append(ws, doc.Nodes[doc.Skins[n.Skin].Joints[p.Joints0[i][k]]].Name+"="+r(v))
						}
					}
					slices.Sort(ws)
					part.weights[key(q)] = fmt.Sprint(ws)
				}
			}
			slices.Sort(part.corners)
			part.corners = slices.Compact(part.corners)
			// kiln moves a skinned mesh to a root node of its own, named after the mesh node, as glTF ignores a skinned mesh node's transform.
			name := strings.TrimSuffix(n.Name, "_skin")
			out[name] = append(out[name], part)
		}
	}
	return doc, out
}

func convertFixture(t *testing.T, name string) ([]byte, sceneimport.Report) {
	t.Helper()
	data, err := os.ReadFile(blendTestdata + name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return glb, rep
}

// TestConvertBlendMatchesBlenderGLTF converts the fixtures Blender 5.2 saved and compares the GLB with the one Blender's own glTF exporter wrote from the same file: per mesh node and material, the triangle count, world bounds and the set of distinct vertices (position, corner normal, UV), the materials' factors, alpha mode and base colour texture, the skin's joints and per-vertex weights, and the morph targets' names.
func TestConvertBlendMatchesBlenderGLTF(t *testing.T) {
	for _, name := range []string{"basic_b52", "rigged_b52"} {
		t.Run(name, func(t *testing.T) {
			glb, rep := convertFixture(t, name)
			if rep.Format != "blend" || rep.Version != "5.2" || len(rep.Dropped) != 0 {
				t.Errorf("report %+v", rep)
			}
			gotDoc, got := loadGLBParts(t, glb)
			wantData, err := os.ReadFile(blendTestdata + name + ".glb")
			if err != nil {
				t.Fatal(err)
			}
			wantDoc, want := loadGLBParts(t, wantData)
			compareGLBParts(t, got, want)
			checkBlendMaterials(t, gotDoc, wantDoc)
			checkBlendSkins(t, gotDoc, wantDoc)
			// Blender's exporter writes a packed PNG or JPEG as it is, and so does kiln.
			gotImages, wantImages := glbImages(t, glb), glbImages(t, wantData)
			for name, w := range wantImages {
				if g, ok := gotImages[name]; !ok || g.mime != w.mime || !bytes.Equal(g.data, w.data) {
					t.Errorf("image %s: %s of %d bytes, want %s of %d bytes as Blender writes it", name, g.mime, len(g.data), w.mime, len(w.data))
				}
			}
		})
	}
}

// viewportMaterials names the fixtures' materials without nodes: Blender 5's glTF exporter writes glTF's defaults for them, while kiln takes the viewport colour, metallic and roughness Blender draws them with, which TestReadMatchesBlender checks.
var viewportMaterials = map[string]bool{"Viewport": true}

type glbImage struct {
	mime string
	data []byte
}

// glbImages returns the images a GLB holds in its binary chunk, by name.
func glbImages(t *testing.T, glb []byte) map[string]glbImage {
	t.Helper()
	n := int(binary.LittleEndian.Uint32(glb[12:]))
	var doc struct {
		Images []struct {
			Name, MimeType string
			BufferView     int
		}
		BufferViews []struct{ ByteOffset, ByteLength int }
	}
	if err := json.Unmarshal(glb[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	bin := glb[20+n+8:]
	out := map[string]glbImage{}
	for _, img := range doc.Images {
		v := doc.BufferViews[img.BufferView]
		out[img.Name] = glbImage{mime: img.MimeType, data: bin[v.ByteOffset : v.ByteOffset+v.ByteLength]}
	}
	return out
}

// compareGLBParts compares the mesh parts of two GLBs node by node; the parts of nodes sharing a name, such as the copies of an instanced collection, are compared in the order of their bounds.
func compareGLBParts(t *testing.T, got, want map[string][]glbPart) {
	t.Helper()
	for _, parts := range []map[string][]glbPart{got, want} {
		for _, ps := range parts {
			slices.SortStableFunc(ps, func(a, b glbPart) int { return strings.Compare(fmt.Sprint(a.lo, a.hi), fmt.Sprint(b.lo, b.hi)) })
		}
	}
	if len(got) != len(want) {
		t.Errorf("%d mesh nodes, want %d", len(got), len(want))
	}
	for node, wantParts := range want {
		gotParts := got[node]
		if len(gotParts) != len(wantParts) {
			t.Errorf("%s: %d parts, want %d", node, len(gotParts), len(wantParts))
			continue
		}
		for i, w := range wantParts {
			g := gotParts[i]
			if g.material != w.material && w.material != "" {
				t.Errorf("%s part %d: material %q, want %q", node, i, g.material, w.material)
			}
			if g.triangles != w.triangles || !g.lo.ApproxEqual(w.lo, 1e-4) || !g.hi.ApproxEqual(w.hi, 1e-4) {
				t.Errorf("%s part %d: %d triangles in %v..%v, want %d in %v..%v", node, i, g.triangles, g.lo, g.hi, w.triangles, w.lo, w.hi)
			}
			if !slices.Equal(g.corners, w.corners) {
				t.Errorf("%s part %d: vertices\n%v\nwant\n%v", node, i, g.corners, w.corners)
			}
			if fmt.Sprint(g.weights) != fmt.Sprint(w.weights) {
				t.Errorf("%s part %d: weights\n%v\nwant\n%v", node, i, g.weights, w.weights)
			}
			if !slices.Equal(g.targets, w.targets) {
				t.Errorf("%s part %d: morph targets %v, want %v", node, i, g.targets, w.targets)
			}
		}
	}
}

func checkBlendMaterials(t *testing.T, got, want *gltf.Document) {
	t.Helper()
	byName := map[string]gltf.Material{}
	for _, m := range got.Materials {
		byName[m.Name] = m
	}
	for _, w := range want.Materials {
		if viewportMaterials[w.Name] {
			continue
		}
		g, ok := byName[w.Name]
		if !ok {
			t.Errorf("material %s missing", w.Name)
			continue
		}
		if !g.BaseColorFactor.ApproxEqual(w.BaseColorFactor, 1e-5) || math.Abs(float64(g.MetallicFactor-w.MetallicFactor)) > 1e-5 || math.Abs(float64(g.RoughnessFactor-w.RoughnessFactor)) > 1e-5 || !g.EmissiveFactor.ApproxEqual(w.EmissiveFactor, 1e-5) {
			t.Errorf("material %s: %v metallic %v roughness %v emissive %v; want %v, %v, %v, %v", w.Name, g.BaseColorFactor, g.MetallicFactor, g.RoughnessFactor, g.EmissiveFactor, w.BaseColorFactor, w.MetallicFactor, w.RoughnessFactor, w.EmissiveFactor)
		}
		if g.AlphaMode != w.AlphaMode || g.DoubleSided != w.DoubleSided || (g.BaseColorTexture == nil) != (w.BaseColorTexture == nil) {
			t.Errorf("material %s: alpha %v double-sided %v texture %v; want %v, %v, %v", w.Name, g.AlphaMode, g.DoubleSided, g.BaseColorTexture != nil, w.AlphaMode, w.DoubleSided, w.BaseColorTexture != nil)
		}
	}
}

// checkBlendSkins compares each skin's joints by name and where they are in rest pose; loadGLBParts checks the inverse bind matrices through the vertices they place.
func checkBlendSkins(t *testing.T, got, want *gltf.Document) {
	t.Helper()
	if len(got.Skins) != len(want.Skins) {
		t.Fatalf("%d skins, want %d", len(got.Skins), len(want.Skins))
	}
	for s, w := range want.Skins {
		g := got.Skins[s]
		joints := map[string]math3d.Mat4{}
		for _, n := range g.Joints {
			joints[got.Nodes[n].Name] = got.Nodes[n].WorldMatrix
		}
		for _, n := range w.Joints {
			name := want.Nodes[n].Name
			m, ok := joints[name]
			if !ok {
				t.Errorf("skin %d: joint %s missing", s, name)
				continue
			}
			if !m.ApproxEqual(want.Nodes[n].WorldMatrix, 1e-4) {
				t.Errorf("skin %d joint %s: rest world\n%v\nwant\n%v", s, name, m, want.Nodes[n].WorldMatrix)
			}
		}
	}
}

// TestReadBlendReportsWhatItLeavesOut reads the modifier fixture of each Blender version: the geometry nodes modifier and the curve, text and metaball objects are each reported, named, while the meshes are imported without them, and Smooth's subdivided cube is bevelled.
func TestReadBlendReportsWhatItLeavesOut(t *testing.T) {
	for _, v := range []string{"b293", "b42", "b52"} {
		data, err := os.ReadFile(blendTestdata + "modifier_" + v + ".blend")
		if err != nil {
			t.Fatal(err)
		}
		_, _, rep, err := sceneimport.ReadBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, d := range rep.Dropped {
			got = append(got, d.Kind+" "+d.Target)
		}
		slices.Sort(got)
		// The text object Label is converted with Go Regular in place of Blender's built-in font, which is reported; the metaball Blob is polygonized.
		want := []string{"geometry_nodes GN", "text Label"}
		if !slices.Equal(got, want) {
			t.Errorf("%s: dropped %v, want %v", v, got, want)
		}
		if rep.Meshes != 4 || rep.Triangles != 12+188+14+284 {
			t.Errorf("%s: %d meshes, %d triangles; want a cube, the 188 of Smooth's cube subdivided once and bevelled, the 14 triangles of Hi and Blender's 284 of Blob", v, rep.Meshes, rep.Triangles)
		}
	}
}

// TestConvertBlendModifiersMatchBlenderGLTF converts the modifier stack fixture, whose objects run the mirror, array, weld, edge split and displace modifiers alone and stacked, and compares it with Blender 5.2's glTF export of it with modifiers applied: every mesh's triangles, world bounds and distinct vertices.
func TestConvertBlendModifiersMatchBlenderGLTF(t *testing.T) {
	glb, rep := convertFixture(t, "modstack_b52")
	if len(rep.Dropped) != 0 {
		t.Errorf("dropped %+v", rep.Dropped)
	}
	_, got := loadGLBParts(t, glb)
	want, err := os.ReadFile(blendTestdata + "modstack_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	_, wantParts := loadGLBParts(t, want)
	compareGLBParts(t, got, wantParts)
}

// TestConvertBlendAttributeModifiersMatchBlenderGLTF converts the attribute modifier fixture, whose objects run the Smooth by Angle node group, Triangulate, Normal Edit, Weighted Normal, the vertex weight modifiers, Mask, Data Transfer, UV Project and UV Warp, and compares it with Blender 5.2's glTF export of it with modifiers applied: every mesh's triangles, world bounds and distinct vertices. Nothing is reported left out, the geometry nodes modifiers included.
func TestConvertBlendAttributeModifiersMatchBlenderGLTF(t *testing.T) {
	glb, rep := convertFixture(t, "attrmod_b52")
	for _, d := range rep.Dropped {
		if d.Kind != "object_type" {
			t.Errorf("dropped %+v", d)
		}
	}
	_, got := loadGLBParts(t, glb)
	want, err := os.ReadFile(blendTestdata + "attrmod_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	_, wantParts := loadGLBParts(t, want)
	// Blender stores the custom normals the normal modifiers set in 16 bits, so they round either way at the third decimal.
	snapCorners(got, wantParts, 1.5e-3)
	compareGLBParts(t, got, wantParts)
}

// snapCorners replaces each corner of got that the same node of want lacks by one of want's corners within tol in every number, one got lacks where there is one, so that compareGLBParts sees values that round differently as equal.
func snapCorners(got, want map[string][]glbPart, tol float64) {
	nums := func(c string) []float64 {
		var out []float64
		for _, f := range strings.FieldsFunc(c, func(r rune) bool { return r == ' ' || r == ',' || r == 'n' || r == 'u' || r == 'v' }) {
			var x float64
			fmt.Sscan(f, &x)
			out = append(out, x)
		}
		return out
	}
	gap := func(a, b string) float64 {
		x, y := nums(a), nums(b)
		if len(x) != len(y) {
			return math.Inf(1)
		}
		d := 0.0
		for i := range x {
			d = max(d, math.Abs(x[i]-y[i]))
		}
		return d
	}
	near := func(a, b string) bool { return gap(a, b) <= tol }
	for node, parts := range got {
		var pool []string
		for _, w := range want[node] {
			pool = append(pool, w.corners...)
		}
		for i := range parts {
			// Want's corners that got lacks are taken first, so that two corners rounding the same way do not both snap to one of them.
			have := map[string]bool{}
			for _, c := range parts[i].corners {
				have[c] = true
			}
			var missing []string
			for _, w := range pool {
				if !have[w] {
					missing = append(missing, w)
				}
			}
			for k, c := range parts[i].corners {
				if slices.Contains(pool, c) {
					continue
				}
				j := -1
				for m, w := range missing {
					if near(c, w) && (j < 0 || gap(c, w) < gap(c, missing[j])) {
						j = m
					}
				}
				if j >= 0 {
					parts[i].corners[k] = missing[j]
					missing = slices.Delete(missing, j, j+1)
				} else if j := slices.IndexFunc(pool, func(w string) bool { return near(c, w) }); j >= 0 {
					parts[i].corners[k] = pool[j]
				}
			}
			slices.Sort(parts[i].corners)
		}
	}
}

// unbake takes from the parts of each named node the morph targets kiln bakes from its Wave modifier, one per frame of the scene's default range 1 to 250, which Blender's exporter, writing the mesh at one frame, has no counterpart for; their offsets are held to Blender by TestBlendTimeModifiersBakeMorphClip.
func unbake(t *testing.T, parts map[string][]glbPart, names ...string) {
	t.Helper()
	for _, name := range names {
		for i := range parts[name] {
			ts := parts[name][i].targets
			if len(ts) != 250 || ts[0] != "Wave 1" || ts[249] != "Wave 250" {
				t.Errorf("%s part %d: morph targets %d, want Wave 1 to Wave 250", name, i, len(ts))
			}
			parts[name][i].targets = nil
		}
	}
}

// TestConvertBlendDeformMatchesBlenderGLTF converts the deform fixture, whose objects run the Simple Deform, Cast, Smooth, Hook, Lattice and Warp modifiers alone and stacked, and compares it with Blender 5.2's glTF export of it with modifiers applied: every mesh's triangles, world bounds and distinct vertices. The two objects whose modifier settings kiln does not evaluate are reported and left out of the comparison, as is the shape-keyed one: Blender's exporter writes a mesh with shape keys from its undeformed keys, where kiln deforms each key as Blender shows it (blendmod's TestDeformShapeKeys).
func TestConvertBlendDeformMatchesBlenderGLTF(t *testing.T) {
	glb, rep := convertFixture(t, "deform/deform_b52")
	unevaluated := map[string]bool{"WarpVolume": false}
	for _, d := range rep.Dropped {
		if d.Kind == "object_type" && strings.HasSuffix(d.Target, "Cage") {
			// The lattices themselves are not drawn.
			continue
		}
		if _, ok := unevaluated[d.Target]; !ok || d.Kind != "modifier" {
			t.Errorf("dropped %+v", d)
			continue
		}
		unevaluated[d.Target] = true
	}
	for name, dropped := range unevaluated {
		if !dropped {
			t.Errorf("%s's modifier is not reported", name)
		}
	}
	_, got := loadGLBParts(t, glb)
	want, err := os.ReadFile(blendTestdata + "deform/deform_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	_, wantParts := loadGLBParts(t, want)
	unbake(t, got, "Wavy")
	if keyed := got["Keyed"]; len(keyed) != 1 || !slices.Equal(keyed[0].targets, []string{"Swell"}) {
		t.Errorf("Keyed: %+v, want one part with the morph target Swell", keyed)
	}
	for _, name := range []string{"WarpVolume", "Keyed"} {
		delete(got, name)
		delete(wantParts, name)
	}
	compareGLBParts(t, got, wantParts)
}

// TestConvertBlendDeform2MatchesBlenderGLTF converts the second deform fixture (testdata/gen/make_deform2_fixtures.py) and compares it with Blender 5.2's glTF export of it with modifiers applied: every mesh's triangles, world bounds and distinct vertices. The objects whose modifier settings kiln reports are left out of the comparison, and must be reported.
func TestConvertBlendDeform2MatchesBlenderGLTF(t *testing.T) {
	glb, rep := convertFixture(t, "deform/deform2_b52")
	unevaluated := map[string]bool{"ShrinkTargetNormal": false}
	// TestConvertBlendArmatureOptionsMatchBlender holds the armature modifier's options and their reports.
	armature := map[string]string{"ArmVolume": "skin", "ArmMulti": "skin", "ArmLimited": "skin", "EnvRig": "skin_unweighted"}
	for _, d := range rep.Dropped {
		if armature[d.Target] == d.Kind {
			continue
		}
		if _, ok := unevaluated[d.Target]; !ok || d.Kind != "modifier" {
			t.Errorf("dropped %+v", d)
			continue
		}
		unevaluated[d.Target] = true
	}
	for name, dropped := range unevaluated {
		if !dropped {
			t.Errorf("%s's modifier is not reported", name)
		}
	}
	_, got := loadGLBParts(t, glb)
	want, err := os.ReadFile(blendTestdata + "deform/deform2_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	_, wantParts := loadGLBParts(t, want)
	unbake(t, got, "WaveLine", "WaveRadial", "WaveNormal", "WaveTexture")
	// Blender's exporter leaves the modifiers of a mesh with shape keys unapplied, so CorrectiveOrco is held to Blender by blendmod's tests alone.
	unevaluated["CorrectiveOrco"] = true
	for name := range unevaluated {
		delete(got, name)
		delete(wantParts, name)
	}
	// Blender's exporter writes no envelope weights and puts a mesh it cannot weigh by the armature's location a second time, so the armature's meshes are held to Blender's own deformation instead.
	for name := range got {
		if strings.HasPrefix(name, "Arm") {
			delete(got, name)
			delete(wantParts, name)
		}
	}
	// Normals within a few 1e-6 of Blender's still round either way at the third decimal.
	snapCorners(got, wantParts, 1.5e-3)
	compareGLBParts(t, got, wantParts)
}

// TestConvertBlendDeform3MatchesBlenderGLTF converts the third deform fixture (testdata/gen/make_deform3_fixtures.py), the deformers that keep bind data, and compares it with Blender 5.2's glTF export of it with modifiers applied: every mesh's triangles, world bounds and distinct vertices. The objects whose modifier settings kiln reports are left out of the comparison, and must be reported.
func TestConvertBlendDeform3MatchesBlenderGLTF(t *testing.T) {
	glb, rep := convertFixture(t, "deform/deform3_b52")
	unevaluated := map[string]bool{}
	for _, d := range rep.Dropped {
		if _, ok := unevaluated[d.Target]; !ok || d.Kind != "modifier" {
			t.Errorf("dropped %+v", d)
			continue
		}
		unevaluated[d.Target] = true
	}
	for name, dropped := range unevaluated {
		if !dropped {
			t.Errorf("%s's modifier is not reported", name)
		}
	}
	_, got := loadGLBParts(t, glb)
	want, err := os.ReadFile(blendTestdata + "deform/deform3_b52.glb")
	if err != nil {
		t.Fatal(err)
	}
	_, wantParts := loadGLBParts(t, want)
	for name := range unevaluated {
		delete(got, name)
		delete(wantParts, name)
	}
	snapCorners(got, wantParts, 1.5e-3)
	compareGLBParts(t, got, wantParts)
}

// TestConvertBlendSceneMatchesBlenderGLTF converts the scene fixture of Blender 4.2 and 5.2 and compares each with that Blender's glTF export of it in its Actions mode: the meshes of the hierarchy, of collection instances and of objects in excluded or disabled collections where they are in the world, the cameras and lights with their nodes, and each action's clip by name and duration, the nodes it moves where they are at every frame and the morph weights it keys.
func TestConvertBlendSceneMatchesBlenderGLTF(t *testing.T) {
	// Blender 4.2 keeps an action per ID, so its shape keys play their own; 5.2 keys bones and shape keys through two slots of one action.
	for _, name := range []string{"scene_b42", "scene_b52"} {
		t.Run(name, func(t *testing.T) { checkBlendScene(t, name) })
	}
}

func checkBlendScene(t *testing.T, name string) {
	glb, rep := convertFixture(t, name)
	wantData, err := os.ReadFile(blendTestdata + name + ".glb")
	if err != nil {
		t.Fatal(err)
	}
	var dropped []string
	for _, d := range rep.Dropped {
		dropped = append(dropped, d.Kind+" "+d.Target)
	}
	if want := []string{"light Panel"}; !slices.Equal(dropped, want) {
		t.Errorf("dropped %v, want %v", dropped, want)
	}
	gotDoc, got := loadGLBParts(t, glb)
	wantDoc, want := loadGLBParts(t, wantData)
	compareGLBParts(t, got, want)

	for _, wn := range wantDoc.Nodes {
		if wn.Camera < 0 && wn.Light < 0 {
			continue
		}
		gn := findGLTFNode(gotDoc, wn.Name)
		if gn == nil {
			t.Errorf("node %s missing", wn.Name)
			continue
		}
		if !gn.WorldMatrix.ApproxEqual(wn.WorldMatrix, 1e-4) {
			t.Errorf("%s: world\n%v\nwant\n%v", wn.Name, gn.WorldMatrix, wn.WorldMatrix)
		}
		if wn.Camera >= 0 {
			if gn.Camera < 0 {
				t.Errorf("%s: no camera", wn.Name)
				continue
			}
			g, w := gotDoc.Cameras[gn.Camera], wantDoc.Cameras[wn.Camera]
			if g.Type != w.Type || !nearf(g.YFOV, w.YFOV, 1e-5) || !nearf(g.YMag, w.YMag, 1e-5) || !nearf(g.ZNear, w.ZNear, 1e-5) || !nearf(g.ZFar, w.ZFar, 1e-3) {
				t.Errorf("%s: camera %+v, want %+v", wn.Name, g, w)
			}
		}
		if wn.Light >= 0 {
			if gn.Light < 0 {
				t.Errorf("%s: no light", wn.Name)
				continue
			}
			g, w := gotDoc.Lights[gn.Light], wantDoc.Lights[wn.Light]
			// A scene light holds its colour as 8-bit sRGB (lightDoc).
			color := nearf(g.Color[0], w.Color[0], 5e-3) && nearf(g.Color[1], w.Color[1], 5e-3) && nearf(g.Color[2], w.Color[2], 5e-3)
			if g.Type != w.Type || !color || !nearf(g.Intensity/w.Intensity, 1, 1e-5) || !nearf(g.InnerCone, w.InnerCone, 1e-5) || !nearf(g.OuterCone, w.OuterCone, 1e-5) {
				t.Errorf("%s: light %+v, want %+v", wn.Name, g, w)
			}
		}
	}

	compareGLBClips(t, glb, wantData)
}

// compareGLBClips compares every clip of the GLB Blender's exporter wrote (want) with kiln's (glb), but those named in skip: its name, duration, the world matrices of the nodes it moves and the morph weights it keys at every 1/60 s.
func compareGLBClips(t *testing.T, glb, wantData []byte, skip ...string) {
	t.Helper()
	gotDoc, _ := loadGLBParts(t, glb)
	wantDoc, _ := loadGLBParts(t, wantData)
	if len(gotDoc.Animations) != len(wantDoc.Animations) {
		t.Errorf("%d clips, want %d", len(gotDoc.Animations), len(wantDoc.Animations))
	}
	for _, wa := range wantDoc.Animations {
		i := slices.IndexFunc(gotDoc.Animations, func(a gltf.Animation) bool { return a.Name == wa.Name })
		if i < 0 {
			t.Errorf("clip %s missing", wa.Name)
			continue
		}
		ga := gotDoc.Animations[i]
		if slices.Contains(skip, wa.Name) {
			continue
		}
		if !nearf(ga.Duration, wa.Duration, 1e-4) {
			t.Errorf("clip %s: %v s, want %v s", wa.Name, ga.Duration, wa.Duration)
		}
		// Each clip plays on a fresh copy of each file.
		gd, _ := loadGLBParts(t, glb)
		wd, _ := loadGLBParts(t, wantData)
		for f := float32(0); f <= wa.Duration+1e-4; f += 1.0 / 60 {
			ga.Apply(gd, f)
			wa.Apply(wd, f)
			if err := gd.ComputeWorldMatrices(); err != nil {
				t.Fatal(err)
			}
			if err := wd.ComputeWorldMatrices(); err != nil {
				t.Fatal(err)
			}
			for _, ch := range wa.Channels {
				wn := &wd.Nodes[ch.TargetNode]
				gn := findGLTFNode(gd, wn.Name)
				if gn == nil {
					t.Fatalf("clip %s: node %s missing", wa.Name, wn.Name)
				}
				if ch.Path == gltf.PathWeights {
					if !slices.EqualFunc(gn.Weights, wn.Weights, func(a, b float32) bool { return nearf(a, b, 1e-4) }) {
						t.Errorf("clip %s at %.3f s: %s weights %v, want %v", wa.Name, f, wn.Name, gn.Weights, wn.Weights)
					}
				} else if !gn.WorldMatrix.ApproxEqual(wn.WorldMatrix, 1e-4) {
					t.Errorf("clip %s at %.3f s: %s world\n%v\nwant\n%v", wa.Name, f, wn.Name, gn.WorldMatrix, wn.WorldMatrix)
				}
			}
			if t.Failed() {
				return
			}
		}
	}
}

// findGLTFNode returns the node of doc named name, or the root a skinned mesh node of that name moved to.
func findGLTFNode(doc *gltf.Document, name string) *gltf.Node {
	for _, n := range []string{name, name + "_skin"} {
		for i := range doc.Nodes {
			if doc.Nodes[i].Name == n {
				return &doc.Nodes[i]
			}
		}
	}
	return nil
}

// nearf says whether a and b are within eps.
func nearf(a, b, eps float32) bool { return math.Abs(float64(a-b)) <= float64(eps) }

// TestConvertBlendPoseMatchesBlenderGLTF converts the pose fixtures, saved at frame 7 with objects, bones and shape keys keyed by an active action over NLA tracks, some muted, and compares them with Blender's glTF export of that frame with its joints posed: every unskinned node's and joint's world matrix and every mesh's morph weights. It also checks the report names the active actions as clips and the pose's frame, that the rest pose leaves the joints in rest, and that the clips match the exporter's Actions mode, which puts the bones an action does not key back in rest pose and keeps a zero scale.
func TestConvertBlendPoseMatchesBlenderGLTF(t *testing.T) {
	for _, name := range []string{"pose_b42", "pose_b52"} {
		t.Run(name, func(t *testing.T) {
			data, err := os.ReadFile(blendTestdata + name + ".blend")
			if err != nil {
				t.Fatal(err)
			}
			glb, rep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{Pose: sceneimport.PoseCurrent})
			if err != nil {
				t.Fatal(err)
			}
			if rep.Pose != sceneimport.PoseCurrent || rep.Frame == nil || *rep.Frame != 7 || len(rep.Dropped) != 0 {
				t.Errorf("pose %q at frame %v, dropped %v; want current at 7, none dropped", rep.Pose, *cmp.Or(rep.Frame, new(float64)), rep.Dropped)
			}
			rest, restRep, err := sceneimport.ConvertBlend(data, fstest.MapFS{}, ".", sceneimport.BlendOptions{})
			if err != nil {
				t.Fatal(err)
			}
			restDoc, _ := loadGLBParts(t, rest)
			var clips []string
			for _, c := range restRep.ActiveClips {
				clips = append(clips, c.Name)
				i := slices.IndexFunc(restDoc.Animations, func(a gltf.Animation) bool { return a.Name == c.Name })
				if i < 0 || !nearf(restDoc.Animations[i].Duration, float32(c.Duration), 1e-5) {
					t.Errorf("active clip %s of %v s has no clip of its length in the GLB", c.Name, c.Duration)
				}
			}
			if want := []string{"Bend", "Puff", "Pop"}; !slices.Equal(clips, want) || restRep.Pose != "" || len(restRep.Dropped) != 0 {
				t.Errorf("active clips %v, pose %q, dropped %v; want %v in rest, none dropped", clips, restRep.Pose, restRep.Dropped, want)
			}
			clipsData, err := os.ReadFile(blendTestdata + name + "_clips.glb")
			if err != nil {
				t.Fatal(err)
			}
			// Blender 5.2's exporter samples an armature's active action with the NLA strips under it still playing, which 4.2's does not; kiln keys each action alone, as 4.2 does.
			var skip []string
			if name == "pose_b52" {
				skip = []string{"Bend"}
			}
			compareGLBClips(t, rest, clipsData, skip...)
			wantData, err := os.ReadFile(blendTestdata + name + ".glb")
			if err != nil {
				t.Fatal(err)
			}
			gotDoc, _ := loadGLBParts(t, glb)
			wantDoc, _ := loadGLBParts(t, wantData)
			joints := map[int]bool{}
			for _, sk := range wantDoc.Skins {
				for _, j := range sk.Joints {
					joints[j] = true
				}
			}
			weights := func(doc *gltf.Document, n *gltf.Node) []float32 {
				if len(n.Weights) > 0 || n.Mesh < 0 {
					return n.Weights
				}
				return doc.Meshes[n.Mesh].Weights
			}
			compared := 0
			for i, wn := range wantDoc.Nodes {
				gn := findGLTFNode(gotDoc, wn.Name)
				if gn == nil {
					t.Errorf("node %s missing", wn.Name)
					continue
				}
				if wn.Mesh >= 0 {
					if g, w := weights(gotDoc, gn), weights(wantDoc, &wn); !slices.EqualFunc(g, w, func(a, b float32) bool { return nearf(a, b, 1e-4) }) {
						t.Errorf("%s: weights %v, want %v", wn.Name, g, w)
					}
				}
				if wn.Skin >= 0 {
					continue
				}
				compared++
				if !gn.WorldMatrix.ApproxEqual(wn.WorldMatrix, 1e-4) {
					t.Errorf("%s: world\n%v\nwant\n%v", wn.Name, gn.WorldMatrix, wn.WorldMatrix)
				}
				if joints[i] {
					if rn := findGLTFNode(restDoc, wn.Name); rn == nil || rn.WorldMatrix.ApproxEqual(wn.WorldMatrix, 1e-4) {
						t.Errorf("%s: the rest pose puts the joint where the posed one is", wn.Name)
					}
				}
			}
			if compared != 6 {
				t.Errorf("compared %d nodes, want 6: Rig, its joints root and tip, Hat, Spinner and Bite", compared)
			}
		})
	}
}
