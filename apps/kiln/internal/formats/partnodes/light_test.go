package partnodes

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// corner is a vertex as a picture of it needs it: where it is, its normal and its colour times that of its material.
type corner struct {
	pos, normal [3]float64
	colour      [3]float64
}

// drawn are the corners of the triangles of glb in the order they are drawn in, by node, with the names of the materials that draw them.
func drawn(t *testing.T, glb []byte) (map[string][]corner, []string) {
	t.Helper()
	f, err := open(glb)
	if err != nil {
		t.Fatal(err)
	}
	var meshes []mesh
	var materials []map[string]json.RawMessage
	b := &buffer{from: f.bin}
	for key, to := range map[string]any{"meshes": &meshes, "accessors": &b.accessors, "bufferViews": &b.views, "materials": &materials} {
		if err := f.get(key, to); err != nil {
			t.Fatal(err)
		}
	}
	out := map[string][]corner{}
	var names []string
	for _, m := range materials {
		name, _, _, err := looks(m)
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	for _, n := range f.nodes {
		if n.Mesh == nil {
			continue
		}
		for _, p := range meshes[*n.Mesh].Primitives {
			_, factor, _, err := looks(materials[*p.Material])
			if err != nil {
				t.Fatal(err)
			}
			ids, err := b.indices(&p)
			if err != nil {
				t.Fatal(err)
			}
			read := func(name string) []float64 {
				if _, ok := p.Attributes[name]; !ok {
					return nil
				}
				rows, err := b.numbers(p.Attributes[name])
				if err != nil {
					t.Fatal(err)
				}
				return rows
			}
			pos, normal, colour := read("POSITION"), read("NORMAL"), read("COLOR_0")
			for _, i := range ids {
				c := corner{colour: [3]float64{factor[0], factor[1], factor[2]}}
				for a := range 3 {
					c.pos[a], c.normal[a] = pos[3*int(i)+a], normal[3*int(i)+a]
					if colour != nil {
						c.colour[a] *= colour[4*int(i)+a]
					}
				}
				out[n.Name] = append(out[n.Name], c)
			}
		}
	}
	return out, names
}

// wallGLB is a node wall of four squares, each of four materials in turn, and a node lamp of one, whose vertices stand in the file once for each triangle corner. Turned turns the tangents by that many degrees from the computed ones.
func wallGLB(t *testing.T, materials []string, turned float64) []byte {
	t.Helper()
	b := &buffer{}
	f := &file{doc: map[string]json.RawMessage{"asset": json.RawMessage(`{"version":"2.0"}`)}}
	square := func(x float32, material int) primitive {
		m := render3d.Mesh{}
		for _, c := range [][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 0}, {1, 1}, {0, 1}} {
			m.Positions = append(m.Positions, math3d.Vec3{X: x + c[0], Y: c[1]})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: c[0], Y: 1 - c[1]})
			m.Indices = append(m.Indices, uint32(len(m.Indices)))
		}
		if err := m.GenerateMikkTSpaceTangents(); err != nil {
			t.Fatal(err)
		}
		sin, cos := math.Sincos(turned * math.Pi / 180)
		var pos, normal, uv, tangent [][]float32
		for i, p := range m.Positions {
			g := m.Tangents[i]
			pos, normal, uv = append(pos, []float32{p.X, p.Y, p.Z}), append(normal, []float32{0, 0, 1}), append(uv, []float32{m.UVs[i].X, m.UVs[i].Y})
			tangent = append(tangent, []float32{g.X*float32(cos) - g.Y*float32(sin), g.X*float32(sin) + g.Y*float32(cos), g.Z, g.W})
		}
		ids := b.writeIndices(m.Indices, len(pos))
		return primitive{Attributes: map[string]int{
			"POSITION": b.writeFloats("VEC3", pos, true), "NORMAL": b.writeFloats("VEC3", normal, false), "TEXCOORD_0": b.writeFloats("VEC2", uv, false), "TANGENT": b.writeFloats("VEC4", tangent, false),
		}, Indices: &ids, Material: &material, Extras: json.RawMessage(`{"nsgo_faces":[4,1]}`)}
	}
	wall := mesh{Name: "wall"}
	for i := range 4 {
		wall.Primitives = append(wall.Primitives, square(float32(i), i%len(materials)))
	}
	zero, one := 0, 1
	f.nodes = []node{{Name: "wall", Mesh: &zero, Children: []int{1}, Extras: json.RawMessage(`{"kiln_parts":[{"name":"brick"}]}`)}, {Name: "lamp", Mesh: &one, Translation: []float32{0, 2, 0}}}
	f.scenes = []scene{{Nodes: []int{0}}}
	input, output := b.writeFloats("SCALAR", [][]float32{{0}, {1}}, true), b.writeFloats("VEC3", [][]float32{{0, 2, 0}, {0, 3, 0}}, false)
	b.to = append(b.to, "image bytes."...)
	b.viewed = append(b.viewed, view{ByteOffset: len(b.to) - 12, ByteLength: 12})
	f.doc["materials"] = json.RawMessage("[" + strings.Join(materials, ",") + "]")
	for key, v := range map[string]any{
		"meshes": []mesh{wall, {Name: "lamp", Primitives: []primitive{square(0, 0)}}}, "images": []map[string]any{{"bufferView": len(b.viewed) - 1, "mimeType": "image/png"}},
		"animations": []any{map[string]any{"name": "rise", "samplers": []any{map[string]int{"input": input, "output": output}}, "channels": []any{map[string]any{"sampler": 0, "target": map[string]any{"node": 1, "path": "translation"}}}}},
		"accessors":  b.accessed, "bufferViews": b.viewed,
	} {
		if err := f.set(key, v, 1); err != nil {
			t.Fatal(err)
		}
	}
	f.bin = b.to
	glb, err := f.bytes()
	if err != nil {
		t.Fatal(err)
	}
	return glb
}

const bumps = `"normalTexture":{"index":0}`

// walls are two stones that differ in colour, one of another roughness, and a glass.
var walls = []string{
	`{"name":"grey_stone","pbrMetallicRoughness":{"baseColorFactor":[0.2,0.21,0.22,1],"roughnessFactor":0.9},` + bumps + `}`,
	`{"name":"warm_stone","pbrMetallicRoughness":{"roughnessFactor":0.9,"baseColorFactor":[0.3,0.2,0.0123,1]},` + bumps + `}`,
	`{"name":"wet_stone","pbrMetallicRoughness":{"baseColorFactor":[0.2,0.21,0.22,1],"roughnessFactor":0.2},` + bumps + `}`,
	`{"name":"pane","alphaMode":"BLEND","pbrMetallicRoughness":{"baseColorFactor":[0.2,0.21,0.22,0.5],"roughnessFactor":0.9},` + bumps + `}`,
}

func TestLight(t *testing.T) {
	glb := wallGLB(t, walls, 0)
	before, _ := drawn(t, glb)
	out, w, err := Light(bytes.Clone(glb), true)
	if err != nil {
		t.Fatal(err)
	}
	if w.Materials != 3 || w.Shared != 1 || w.DrawCalls != 4 || w.Saved != len(glb)-len(out) {
		t.Errorf("weight %+v of %d bytes from %d", w, len(out), len(glb))
	}
	after, names := drawn(t, out)
	if got := strings.Join(names, " "); got != "grey_stone+warm_stone wet_stone pane" {
		t.Errorf("materials %q", got)
	}
	for name, want := range before {
		got := after[name]
		if len(got) != len(want) {
			t.Fatalf("%s draws %d corners, want %d", name, len(got), len(want))
		}
		for i := range want {
			for a := range 3 {
				if got[i].pos != want[i].pos || got[i].normal != want[i].normal || math.Abs(got[i].colour[a]-want[i].colour[a]) > 1e-5 {
					t.Fatalf("%s, corner %d: %+v, want %+v", name, i, got[i], want[i])
				}
			}
		}
	}
	f, err := open(out)
	if err != nil {
		t.Fatal(err)
	}
	var meshes []mesh
	var accessors []accessor
	if err := f.get("meshes", &meshes); err != nil {
		t.Fatal(err)
	}
	if err := f.get("accessors", &accessors); err != nil {
		t.Fatal(err)
	}
	// The two stones are eight vertices of two squares without tangents. The glass, whose triangles are sorted, stays as it is.
	for i, want := range []struct {
		vertices int
		tangents bool
		faces    string
	}{{8, false, `{"nsgo_faces":[4,2]}`}, {4, false, `{"nsgo_faces":[4,1]}`}, {6, true, `{"nsgo_faces":[4,1]}`}} {
		p := meshes[0].Primitives[i]
		_, tangents := p.Attributes["TANGENT"]
		if n := accessors[p.Attributes["POSITION"]].Count; n != want.vertices || tangents != want.tangents || string(p.Extras) != want.faces {
			t.Errorf("primitive %d has %d vertices, tangents %t, extras %s, want %+v", i, n, tangents, p.Extras, want)
		}
	}
	if got := materialsOf(f.nodes[0].Extras); len(got) != 2 || got[1].Name != "warm_stone" || got[1].In != "grey_stone+warm_stone" || len(got[1].Colour) != 3 || got[1].Min != [3]float64{1, 0, 0} || got[1].Max != [3]float64{2, 1, 0} {
		t.Errorf("the wall says its materials were %+v", got)
	}
	if got := PartsOf(f.nodes[0].Extras); len(got) != 1 || got[0].Name != "brick" {
		t.Errorf("the wall says its parts were %+v", got)
	}
	if f.nodes[1].Name != "lamp" || len(f.nodes[0].Children) != 1 || f.nodes[1].Translation[1] != 2 || !bytes.Contains(f.doc["animations"], []byte(`"rise"`)) {
		t.Errorf("the nodes or the clip changed: %+v, %s", f.nodes, f.doc["animations"])
	}
	again, w, err := Light(out, true)
	if err != nil || w.Shared != 0 || !bytes.Equal(again, out) {
		t.Errorf("a light file changed again: %+v, %v", w, err)
	}
}

// TestLightKeeps leaves alone what it must: materials it was not asked to share, tangents that are not the computed ones, and files it does not understand.
func TestLightKeeps(t *testing.T) {
	out, w, err := Light(wallGLB(t, walls, 0), false)
	if err != nil || w.Materials != 4 || w.Shared != 0 {
		t.Errorf("without sharing: %+v, %v", w, err)
	}
	if _, names := drawn(t, out); names[0] != "grey_stone" {
		t.Errorf("materials %q", names)
	}
	out, _, err = Light(wallGLB(t, walls[:1], 3), true)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte(`"TANGENT"`)) {
		t.Error("tangents three degrees from the computed ones are gone")
	}
	strange := wallGLB(t, []string{strings.Replace(walls[0], `{"name"`, `{"extensions":{"NOT_known":{"bufferView":0}},"name"`, 1)}, 0)
	if out, w, err := Light(strange, true); err != nil || !bytes.Equal(out, strange) || w.DrawCalls != 5 || w.Materials != 1 {
		t.Errorf("a file with an unknown use of the buffer: %+v, %v, or changed", w, err)
	}
}
