package blendshader

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"image"
	_ "image/png"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/surface/scenesurfacequery"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// goldenFile is what testdata/gen/make_fixtures.py records from Cycles for each case of testdata/shader_b52.blend.
type goldenFile struct {
	Blender string       `json:"blender"`
	Cases   []goldenCase `json:"cases"`
}

type goldenCase struct {
	Object   string       `json:"object"`
	Material string       `json:"material"`
	Width    int          `json:"width"`
	Height   int          `json:"height"`
	Bakes    []goldenBake `json:"bakes"`
}

// goldenBake is one Cycles bake: per texel, rows bottom up, RGB or null where the bake left the texel empty.
type goldenBake struct {
	Kind   string      `json:"kind"`
	Input  string      `json:"input"`
	Type   string      `json:"type"`
	Texels [][]float32 `json:"texels"`
}

// inputChannels are the channels the Principled inputs the fixtures route into an emission bake to.
var inputChannels = map[string]int{"Base Color": chBase, "Metallic": chMetal, "Roughness": chRough, "Emission Color": chEmit, "Specular Tint": chSpecTint, "Sheen Tint": chSheen}

func loadShaderFixture(t *testing.T) (*blend.Scene, goldenFile) {
	t.Helper()
	data, err := os.ReadFile("testdata/shader_b52.blend")
	if err != nil {
		t.Fatal(err)
	}
	sc, err := blend.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Open("testdata/golden.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var g goldenFile
	if err := json.NewDecoder(zr).Decode(&g); err != nil {
		t.Fatal(err)
	}
	return sc, g
}

// decodePacked decodes a packed image as the importer does, an HDR or OpenEXR one into floats.
func decodePacked(img *blend.Image) (image.Image, error) {
	if img.Packed == nil {
		return nil, nil
	}
	pix, _, err := image.Decode(bytes.NewReader(img.Packed))
	if err == nil {
		return pix, nil
	}
	hdr, herr := render3d.DecodeHDR(bytes.NewReader(img.Packed))
	if herr != nil {
		return nil, err
	}
	fi := &FloatImage{W: hdr.Width, H: hdr.Height, Pix: make([]float32, hdr.Width*hdr.Height*4)}
	for i, c := range hdr.RGB {
		fi.Pix[i*4], fi.Pix[i*4+1], fi.Pix[i*4+2], fi.Pix[i*4+3] = c[0], c[1], c[2], 1
	}
	return fi, nil
}

// testTangents gives Surface.Tangents what the importer gives it: NSGo Game's MikkTSpace over the triangles, each corner its own vertex so every corner keeps its own frame.
func testTangents(positions, normals [][3]float32, uvs [][2]float32) [][4]float32 {
	m := render3d.Mesh{Positions: make([]math3d.Vec3, len(positions)), Normals: make([]math3d.Vec3, len(positions)), UVs: make([]math3d.Vec2, len(positions))}
	for i := range positions {
		p, n := positions[i], normals[i]
		m.Positions[i], m.Normals[i], m.UVs[i] = math3d.Vec3{X: p[0], Y: p[1], Z: p[2]}, math3d.Vec3{X: n[0], Y: n[1], Z: n[2]}, math3d.Vec2{X: uvs[i][0], Y: uvs[i][1]}
	}
	if m.GenerateMikkTSpaceTangents() != nil {
		return nil
	}
	out := make([][4]float32, len(m.Tangents))
	for i, t := range m.Tangents {
		out[i] = [4]float32{t.X, t.Y, t.Z, t.W}
	}
	return out
}

func encodeSRGB(v float32) float32 {
	v = clamp01(v)
	if v <= 0.0031308 {
		return v * 12.92
	}
	return float32(1.055*math.Pow(float64(v), 1/2.4) - 0.055)
}

// testRays traces rays with kiln's surface query, as the importer does.
func testRays(tris [][3][3]float64) func(o, d [3]float64, maxT float64, hit func(tri int, t float64) bool) {
	return scenesurfacequery.NewSurfaceQuery(tris).Hits
}

// rayTraced are the cases whose nodes trace rays, which Cycles samples at random; issue #2805 allows them 5/255.
var rayTraced = map[string]bool{"ambient_occlusion": true, "bevel": true}

// TestBakeMatchesCycles bakes each fixture's material over its object and compares every texel Cycles baked with what kiln reads there, in the encoding glTF stores the map in: sRGB for colours, linear for the rest. The mean error must stay within 2/255, as issues #2804 and #2805 ask, or 5/255 for ray-traced ambient occlusion and bevel.
func TestBakeMatchesCycles(t *testing.T) {
	sc, g := loadShaderFixture(t)
	objects := map[string]*blend.Object{}
	for _, o := range sc.Objects {
		objects[o.Name] = o
	}
	for _, c := range g.Cases {
		t.Run(c.Object, func(t *testing.T) {
			o := objects[c.Object]
			if o == nil || o.Mesh == nil || len(o.Materials) == 0 || o.Materials[0] == nil {
				t.Fatalf("object %s with a material missing", c.Object)
			}
			sh := Compile(o.Materials[0], Options{Image: decodePacked, Warn: func(kind, detail string) { t.Logf("%s: %s", kind, detail) }})
			surf := &Surface{Name: o.Name, Mesh: o.Mesh, Normals: o.Mesh.CornerNormals(sc.Version), World: o.World, Slots: 1, Tangents: testTangents, Object: o, Rays: testRays}
			if sh.Displaces() {
				// Cycles moves the vertices before it bakes, as the importer does.
				d := DisplaceMesh(*surf, []*Shader{sh})
				if d == nil {
					t.Fatal("the material displaces but moved nothing")
				}
				moved := *o.Mesh
				moved.Positions = d.Positions
				surf.Mesh, surf.Normals, surf.Undisplaced = &moved, d.Normals, o.Mesh.Positions
			}
			var varying [numChannels]bool
			for i := range varying {
				varying[i] = true
			}
			b := sh.bake(surf, c.Width, c.Height, varying, [numChannels]*Map{})
			if b == nil {
				t.Fatal("nothing baked")
			}
			for _, gb := range c.Bakes {
				name := gb.Kind
				if gb.Input != "" {
					name += " " + gb.Input
				}
				color := gb.Type == "RGBA" || gb.Kind == "base_alpha" || gb.Kind == "emission"
				var sum, worst float64
				n := 0
				for y := range c.Height {
					for x := range c.Width {
						want := gb.Texels[y*c.Width+x]
						i := (c.Height-1-y)*c.Width + x
						if want == nil || !b.covered[i] {
							continue
						}
						got := kilnTexel(b, gb, i)
						k := 3
						if gb.Kind == "alpha" || (gb.Kind == "input" && channelWidth[inputChannels[gb.Input]] == 1) {
							k = 1
						}
						for j := range k {
							gv, wv := got[j], want[j]
							if color {
								gv, wv = encodeSRGB(gv), encodeSRGB(wv)
							} else if gb.Kind == "input" {
								// The Principled BSDF clamps its factors, and glTF stores them within [0, 1].
								gv, wv = clamp01(gv), clamp01(wv)
							}
							d := math.Abs(float64(gv - wv))
							sum += d
							worst = max(worst, d)
							n++
						}
					}
				}
				if n == 0 {
					t.Errorf("%s: no texel both baked", name)
					continue
				}
				mean := sum / float64(n)
				t.Logf("%s: mean error %.5f (%.2f/255), max %.4f over %d values", name, mean, mean*255, worst, n)
				limit := 2.0
				if rayTraced[c.Object] {
					limit = 5
				}
				if mean > limit/255 {
					t.Errorf("%s: mean error %.2f/255 exceeds %g/255 (max %.4f)", name, mean*255, limit, worst)
				}
			}
		})
	}
}

// kilnTexel is what kiln baked at texel i for the Cycles bake gb.
func kilnTexel(b *baked, gb goldenBake, i int) [3]float32 {
	read := func(ch int) [3]float32 {
		k := channelWidth[ch]
		c := b.ch[ch][i*k : i*k+k]
		if k == 1 {
			return [3]float32{c[0], c[0], c[0]}
		}
		return [3]float32{c[0], c[1], c[2]}
	}
	switch gb.Kind {
	case "normal":
		v := read(chNormal)
		return [3]float32{v[0]*0.5 + 0.5, v[1]*0.5 + 0.5, v[2]*0.5 + 0.5}
	case "base_alpha":
		v, a := read(chBase), read(chAlpha)[0]
		return [3]float32{v[0] * a, v[1] * a, v[2] * a}
	case "alpha":
		return read(chAlpha)
	case "emission":
		return read(chEmit)
	}
	return read(inputChannels[gb.Input])
}

// TestNormalMapBaseUndisplaced checks that a Normal Map node on Blender's default base, the displaced mesh's normal, reports nothing on a material that does not displace its mesh, where the displaced and the original normals are one.
func TestNormalMapBaseUndisplaced(t *testing.T) {
	sc, _ := loadShaderFixture(t)
	seen := 0
	for _, o := range sc.Objects {
		switch o.Name {
		case "normal_bump", "normal_sphere", "normal_mirror":
		default:
			continue
		}
		seen++
		sh := Compile(o.Materials[0], Options{Image: decodePacked, Warn: func(kind, detail string) {
			if strings.Contains(detail, "base normal") {
				t.Errorf("%s: %s: %s", o.Name, kind, detail)
			}
		}})
		if sh.Displaces() {
			t.Errorf("%s: the material displaces its mesh", o.Name)
		}
	}
	if seen != 3 {
		t.Fatalf("found %d of the 3 normal map materials", seen)
	}
}
