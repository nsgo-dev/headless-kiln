package sceneimport

import (
	"bytes"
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
)

const blendTestdata = "../../formats/blend/testdata/"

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

func convertFixture(t *testing.T, name string) ([]byte, Report) {
	t.Helper()
	data, err := os.ReadFile(blendTestdata + name + ".blend")
	if err != nil {
		t.Fatal(err)
	}
	glb, rep, err := ConvertBlend(data, fstest.MapFS{}, ".")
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

// TestReadBlendReportsWhatItLeavesOut reads the modifier fixture of each Blender version: modifiers kiln does not evaluate yet, the geometry nodes modifier and the curve, text and metaball objects are each reported, named, while the meshes are imported without them.
func TestReadBlendReportsWhatItLeavesOut(t *testing.T) {
	for _, v := range []string{"b293", "b42", "b52"} {
		data, err := os.ReadFile(blendTestdata + "modifier_" + v + ".blend")
		if err != nil {
			t.Fatal(err)
		}
		_, _, rep, err := ReadBlend(data, fstest.MapFS{}, ".")
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, d := range rep.Dropped {
			got = append(got, d.Kind+" "+d.Target)
		}
		slices.Sort(got)
		want := []string{"geometry_nodes GN", "modifier Smooth", "modifier Smooth", "object_type Blob", "object_type Label", "object_type Path"}
		if !slices.Equal(got, want) {
			t.Errorf("%s: dropped %v, want %v", v, got, want)
		}
		if rep.Meshes != 2 || rep.Triangles != 24 {
			t.Errorf("%s: %d meshes, %d triangles; want 2 cubes", v, rep.Meshes, rep.Triangles)
		}
	}
}
