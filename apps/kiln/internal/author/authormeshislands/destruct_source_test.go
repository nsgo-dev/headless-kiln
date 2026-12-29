package authormeshislands

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func destructTestImage() *scenemodel.Texture {
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for i := range 16 {
		img.SetRGBA(i%4, i/4, color.RGBA{R: uint8(i * 16), G: 90, B: 40, A: 255})
	}
	return &scenemodel.Texture{Name: "grain", Image: img}
}

// The UVs and colours of the test prop are linear in the position, so any point of its surface says what they must be there.
func destructTestWoodUV(p math3d.Vec3) math3d.Vec2 {
	return math3d.Vec2{X: 0.7*p.X + 0.2*p.Y + 0.4*p.Z + 0.3, Y: 0.3*p.X - 0.5*p.Y + 0.6*p.Z + 0.1}
}

func destructTestIronUV(p math3d.Vec3) math3d.Vec2 {
	return math3d.Vec2{X: 2*p.X - p.Z, Y: p.X + 3*p.Y + 0.5}
}

func destructTestColor(p math3d.Vec3) math3d.Vec4 {
	return math3d.Vec4{X: 0.5 + 0.3*p.X, Y: 0.5 + 0.3*p.Y, Z: 0.5 + 0.3*p.Z, W: 1}
}

func destructTestBox(t *testing.T, x, y, z float64) render3d.Mesh {
	t.Helper()
	box, err := cadcore.Box(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	return box.Triangulate("m")[0].Mesh
}

func writeDestructTestGLB(t *testing.T, parts ...scenemodel.Part) string {
	t.Helper()
	main, node := scene3d.NewNode("main"), scene3d.NewNode("prop")
	if err := main.AddChild(node); err != nil {
		t.Fatal(err)
	}
	for i := range parts {
		parts[i].MeshID, parts[i].MaterialID = uint32(i+1), uint32(i+1)
	}
	data, err := sceneexportglb.EncodeGLBFull(&scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": main},
		Objects:   map[string]*scene3d.Node{"prop": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "prop", Parts: parts}},
		Meshes:    len(parts) + 1, Materials: len(parts) + 1,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "prop.glb")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func loadDestructTestGLB(t *testing.T, data []byte) *sceneclothedit3.MeshSurface {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "kit.glb"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := sceneclothedit3.LoadMeshSurfaceFS(os.DirFS(dir), "kit.glb")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

// TestDestructKeepsMaterials fractures a textured wooden box inside an iron hoop with vertex colours: the intact mesh and the chunks of both kinds of kit show each source face's material, UVs and colours, and the cut faces alone the inner material.
func TestDestructKeepsMaterials(t *testing.T) {
	wood := scenemodel.Part{Mesh: destructTestBox(t, 1, 1, 1), Material: scenemodel.Material{Name: "wood", BaseColor: math3d.Vec4{X: 1, Y: 0.9, Z: 0.8, W: 1}, Roughness: 0.8, BaseColorTexture: destructTestImage(), DoubleSided: true}}
	iron := scenemodel.Part{Mesh: destructTestBox(t, 1.2, 0.25, 1.2), Material: scenemodel.Material{Name: "iron", BaseColor: math3d.Vec4{X: 0.2, Y: 0.2, Z: 0.25, W: 1}, Metallic: 0.9, Roughness: 0.4}}
	wood.Mesh.UVs = nil
	for _, p := range wood.Mesh.Positions {
		wood.Mesh.UVs = append(wood.Mesh.UVs, destructTestWoodUV(p))
		wood.Mesh.UV2s = append(wood.Mesh.UV2s, destructTestIronUV(p))
	}
	iron.Mesh.UVs = nil
	for _, p := range iron.Mesh.Positions {
		iron.Mesh.UVs = append(iron.Mesh.UVs, destructTestIronUV(p))
		iron.VertexColors = append(iron.VertexColors, destructTestColor(p))
	}
	in := writeDestructTestGLB(t, wood, iron)
	for name, opts := range map[string]DestructKitOptions{"flat": {Chunks: 7}, "levels": {LevelPieces: []int{4, 3}, Exports: []string{"unity"}}} {
		t.Run(name, func(t *testing.T) {
			opts.Seed, opts.Repair = 3, true
			kit, err := BuildDestructibleKitFromFile(in, opts)
			if err != nil {
				t.Fatal(err)
			}
			if !kit.Manifest.Watertight || kit.PartsNotUnited {
				t.Fatalf("watertight %v, parts not united %v", kit.Manifest.Watertight, kit.PartsNotUnited)
			}
			files := map[string][]byte{"intact": kit.IntactGLB, "fractured": kit.FracturedGLB}
			for _, f := range kit.Exports {
				if filepath.Ext(f.Name) == ".glb" {
					files["exported"] = f.Data
				}
			}
			areas := map[string]map[string]float64{}
			for file, data := range files {
				m := loadDestructTestGLB(t, data)
				area := map[string]float64{}
				areas[file] = area
				for i, p := range m.Parts {
					mat := p.SourceMaterialName()
					c := m.Corners[i]
					a, b, d := p.Mesh.Positions[c[0]], p.Mesh.Positions[c[1]], p.Mesh.Positions[c[2]]
					area[mat] += float64(b.Sub(a).Cross(d.Sub(a)).Len()) / 2
					for k, v := range m.Tris[i] {
						at := math3d.Vec3{X: float32(m.Verts[v][0]), Y: float32(m.Verts[v][1]), Z: float32(m.Verts[v][2])}
						uv := p.Mesh.UVs[c[k]]
						near := func(got, want math3d.Vec2) bool {
							return math.Abs(float64(got.X-want.X)) < 1e-3 && math.Abs(float64(got.Y-want.Y)) < 1e-3
						}
						switch mat {
						case "wood":
							if !near(uv, destructTestWoodUV(at)) || !near(p.Mesh.UV2s[c[k]], destructTestIronUV(at)) || len(p.VertexColors) > 0 {
								t.Fatalf("%s: wood at %v has UVs %v and %v, want %v and %v", file, at, uv, p.Mesh.UV2s[c[k]], destructTestWoodUV(at), destructTestIronUV(at))
							}
						case "iron":
							got, want := p.VertexColors[c[k]], destructTestColor(at)
							if !near(uv, destructTestIronUV(at)) || got.Sub(want).Len() > 0.01 {
								t.Fatalf("%s: iron at %v has UV %v and colour %v, want %v and %v", file, at, uv, got, destructTestIronUV(at), want)
							}
						case DestructInnerMaterialName:
							if file == "intact" {
								t.Fatal("the intact mesh has inner faces")
							}
						default:
							t.Fatalf("%s: material %q", file, mat)
						}
					}
					if mat == "wood" && (p.Material.BaseColorTexture == nil || !p.Material.DoubleSided) || mat == "iron" && math.Abs(float64(p.Material.Metallic)-0.9) > 1e-3 {
						t.Fatalf("%s: material %s is %+v", file, mat, p.Material)
					}
				}
			}
			// The wood shows above and below the hoop and the iron on all its sides but where the wood passes through.
			for file, area := range areas {
				for mat, want := range map[string]float64{"wood": 2 + 4*0.75, "iron": 4*1.2*0.25 + 2*(1.44-1)} {
					if math.Abs(area[mat]-want) > 1e-3 {
						t.Errorf("%s: %s covers %v m2, want %v", file, mat, area[mat], want)
					}
				}
				if file != "intact" && area[DestructInnerMaterialName] <= 0 {
					t.Errorf("%s has no inner faces", file)
				}
			}
		})
	}
}

// TestDestructOnePlainMaterial holds the kit of a prop of one material without textures or vertex colours to what a given outer material makes: planar UVs and the slot destruct_outer.
func TestDestructOnePlainMaterial(t *testing.T) {
	mat := scenemodel.Material{Name: "clay", BaseColor: math3d.Vec4{X: 0.6, Y: 0.3, Z: 0.2, W: 1}, Metallic: 0.25, Roughness: 0.5}
	mesh := destructTestBox(t, 1, 1.5, 1)
	mesh.UVs = nil
	for _, p := range mesh.Positions {
		mesh.UVs = append(mesh.UVs, destructTestWoodUV(p))
	}
	in := writeDestructTestGLB(t, scenemodel.Part{Mesh: mesh, Material: mat})
	for _, opts := range []DestructKitOptions{{Chunks: 6, Seed: 2}, {LevelPieces: []int{3, 2}, Seed: 2}} {
		got, err := BuildDestructibleKitFromFile(in, opts)
		if err != nil {
			t.Fatal(err)
		}
		opts.OuterMaterial = &scenemodel.Material{BaseColor: mat.BaseColor, Metallic: mat.Metallic, Roughness: mat.Roughness}
		want, err := BuildDestructibleKitFromFile(in, opts)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got.IntactGLB, want.IntactGLB) || !bytes.Equal(got.FracturedGLB, want.FracturedGLB) || !bytes.Equal(got.ManifestJSON, want.ManifestJSON) {
			t.Error("the kit of a plain prop differs from the one with its material given")
		}
		if names := got.FracturedScene.MaterialNames; len(names) != 2 || names[1] != DestructOuterMaterialName || names[2] != DestructInnerMaterialName {
			t.Errorf("materials %v", names)
		}
	}
}

// TestDestructOneTexturedMaterial keeps the texture and UVs of a prop of one material under the slot destruct_outer, and gives a face that closes a hole of the prop UVs of its own instead of its neighbour's smeared across it.
func TestDestructOneTexturedMaterial(t *testing.T) {
	mesh := destructTestBox(t, 1, 1, 1)
	mesh.UVs = nil
	for _, p := range mesh.Positions {
		mesh.UVs = append(mesh.UVs, destructTestWoodUV(p))
	}
	var open []uint32
	for tri := range slices.Chunk(mesh.Indices, 3) {
		if mesh.Normals[tri[0]].Y < 0.5 {
			open = append(open, tri...)
		}
	}
	mesh.Indices = open
	in := writeDestructTestGLB(t, scenemodel.Part{Mesh: mesh, Material: scenemodel.Material{Name: "wood", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, BaseColorTexture: destructTestImage()}})
	kit, err := BuildDestructibleKitFromFile(in, DestructKitOptions{Chunks: 5, Seed: 1, Repair: true})
	if err != nil {
		t.Fatal(err)
	}
	m := loadDestructTestGLB(t, kit.IntactGLB)
	top := 0
	for i, p := range m.Parts {
		if p.SourceMaterialName() != DestructOuterMaterialName || p.Material.BaseColorTexture == nil {
			t.Fatalf("material %q, texture %v", p.SourceMaterialName(), p.Material.BaseColorTexture)
		}
		c := m.Corners[i]
		a, b, d := p.Mesh.UVs[c[0]], p.Mesh.UVs[c[1]], p.Mesh.UVs[c[2]]
		if p.Mesh.Normals[c[0]].Y > 0.5 {
			top++
			if area := math.Abs(float64((b.X-a.X)*(d.Y-a.Y) - (b.Y-a.Y)*(d.X-a.X))); area < 1e-3 {
				t.Errorf("the face closing the top has UVs %v %v %v", a, b, d)
			}
			continue
		}
		if want := destructTestWoodUV(p.Mesh.Positions[c[0]]); math.Abs(float64(a.X-want.X)) > 1e-3 || math.Abs(float64(a.Y-want.Y)) > 1e-3 {
			t.Errorf("UV %v, want %v", a, want)
		}
	}
	if top == 0 {
		t.Error("the open top was not closed")
	}
}
