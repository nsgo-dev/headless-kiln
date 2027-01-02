package partnodes

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"testing"
)

// partsGLB is a .glb with a node for each of names, a triangle one metre further along x than the last, whose materials take turns, with one image.
func partsGLB(t *testing.T, names ...string) []byte {
	t.Helper()
	b := &buffer{}
	f := &file{doc: map[string]json.RawMessage{"asset": json.RawMessage(`{"version":"2.0"}`)}}
	var meshes []mesh
	s := scene{}
	for i, name := range names {
		x := float32(i)
		pos := b.writeFloats("VEC3", [][]float32{{x, 0, 0}, {x + 0.5, 0, 0}, {x, 0.25, 0}}, true)
		uv := b.writeFloats("VEC2", [][]float32{{0, 0}, {1, 0}, {0, 1}}, false)
		ids, mat := b.writeIndices([]uint32{0, 1, 2}, 3), i%2
		meshes = append(meshes, mesh{Name: name, Primitives: []primitive{{
			Attributes: map[string]int{"POSITION": pos, "TEXCOORD_0": uv, "TEXCOORD_1": uv}, Indices: &ids, Material: &mat,
			Extras: json.RawMessage(`{"nsgo_faces":[3,1]}`),
		}}})
		k := i
		f.nodes = append(f.nodes, node{Name: name, Mesh: &k})
		s.Nodes = append(s.Nodes, i)
	}
	b.to = append(b.to, "image bytes."...)
	b.viewed = append(b.viewed, view{ByteOffset: len(b.to) - 12, ByteLength: 12})
	f.scenes, f.bin = []scene{s}, b.to
	for key, v := range map[string]any{"meshes": meshes, "accessors": b.accessed, "bufferViews": b.viewed, "materials": []map[string]string{{"name": "red"}, {"name": "blue"}}, "images": []map[string]any{{"bufferView": len(b.viewed) - 1, "mimeType": "image/png"}}} {
		if err := f.set(key, v, 1); err != nil {
			t.Fatal(err)
		}
	}
	glb, err := f.bytes()
	if err != nil {
		t.Fatal(err)
	}
	return glb
}

func TestGroup(t *testing.T) {
	glb := partsGLB(t, "a", "b", "c", "d")
	if out, ok, err := Group(glb); err != nil || ok || !bytes.Equal(out, glb) {
		t.Fatalf("a file without a plan: %t, %v, or changed", ok, err)
	}
	plan := &Plan{
		Nodes: []Node{{Name: "box", Parent: -1, Origin: [3]float64{1, 2, 3}, Parts: []string{"a", "c"}}, {Name: "lid", Parent: 0, Origin: [3]float64{3, 0, 0}, Parts: []string{"b", "d"}}},
		Clips: []Clip{{Name: "play", Seconds: 2, Tracks: []Track{{Node: "lid", Kind: Turn, Axis: [3]float64{0, 1, 0}, By: 90}}}},
	}
	staged, err := Stage(glb, plan)
	if err != nil {
		t.Fatal(err)
	}
	out, ok, err := Group(staged)
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	f, err := open(out)
	if err != nil {
		t.Fatal(err)
	}
	var meshes []mesh
	var images []struct{ BufferView int }
	b := &buffer{from: f.bin}
	if err := errors.Join(f.get("meshes", &meshes), f.get("images", &images), f.get("accessors", &b.accessors), f.get("bufferViews", &b.views)); err != nil {
		t.Fatal(err)
	}
	if len(f.nodes) != 2 || f.nodes[1].Name != "lid" || !slices.Equal(f.nodes[1].Translation, []float32{2, -2, -3}) || !slices.Equal(f.nodes[0].Children, []int{1}) {
		t.Errorf("nodes %+v, want lid below box and 2, -2, -3 from it", f.nodes)
	}
	// The two parts of a node share a material, so they are one primitive of two triangles and two polygons.
	p := meshes[*f.nodes[1].Mesh].Primitives
	if len(p) != 1 || string(p[0].Extras) != `{"nsgo_faces":[3,2]}` {
		t.Fatalf("primitives %+v of lid, want one with the polygons of both parts", p)
	}
	if p[0].Attributes["TEXCOORD_0"] != p[0].Attributes["TEXCOORD_1"] {
		t.Error("the UVs that two attributes shared are written twice")
	}
	if pos := b.accessors[p[0].Attributes["POSITION"]]; pos.Count != 6 || !slices.Equal(pos.Min, []float32{-2, 0, 0}) || !slices.Equal(pos.Max, []float32{0.5, 0.25, 0}) {
		t.Errorf("positions %+v, want the six about the origin of lid", pos)
	}
	if ids, err := b.indices(&p[0]); err != nil || !slices.Equal(ids, []uint32{0, 1, 2, 3, 4, 5}) {
		t.Errorf("indices %v, %v", ids, err)
	}
	if v := b.views[images[0].BufferView]; string(f.bin[v.ByteOffset:v.ByteOffset+v.ByteLength]) != "image bytes." {
		t.Error("the image is not kept")
	}
	if got := PartsOf(f.nodes[1].Extras); len(got) != 2 || got[1].Name != "d" || got[1].Min != [3]float64{0, 0, 0} {
		t.Errorf("lid names %+v in it, want b and d with their bounds about its origin", got)
	}
	if again, ok, err := Group(out); ok || err != nil || !bytes.Equal(again, out) {
		t.Error("a second Group changes the file")
	}
	if c, err := CountOf(out); err != nil || c != (Count{Nodes: 2, DrawCalls: 2}) {
		t.Errorf("counts %+v, %v", c, err)
	}

	// What the plan does not know keeps the file as it is.
	plan.Nodes[1].Parts = []string{"b"}
	if staged, err = Stage(glb, plan); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := Group(staged); ok || err != nil {
		t.Errorf("a file with a part the plan lacks is grouped: %t, %v", ok, err)
	}
}

func TestCourse(t *testing.T) {
	loop, once := &Clip{Seconds: 6, Loop: true}, &Clip{Seconds: 6}
	for _, tc := range []struct {
		name   string
		clip   *Clip
		track  Track
		at, by float64
	}{
		{"a spin is even", loop, Track{Kind: Spin, By: 2}, 1.5, 180},
		{"and starts at its phase", loop, Track{Kind: Spin, By: 1, Phase: 0.25}, 0, 90},
		{"a swing starts at rest", loop, Track{Kind: Swing, By: 10, Times: 1}, 0, 0},
		{"and is furthest after a quarter", loop, Track{Kind: Swing, By: 10, Times: 1}, 1.5, 10},
		{"a turn in a loop is there after a third", loop, Track{Kind: Turn, By: 90}, 2, 90},
		{"stays", loop, Track{Kind: Turn, By: 90}, 4, 90},
		{"and comes back", loop, Track{Kind: Turn, By: 90}, 6, 0},
		{"a turn that does not loop ends there", once, Track{Kind: Turn, By: 90}, 6, 90},
		{"a slide waits for its time", once, Track{Kind: Slide, By: 3, From: 2, To: 4}, 2, 0},
		{"and goes half the way in half of it", once, Track{Kind: Slide, By: 3, From: 2, To: 4, Ease: "linear"}, 3, 1.5},
	} {
		times, by := tc.clip.course(&tc.track)
		i := slices.IndexFunc(times, func(s float64) bool { return math.Abs(s-tc.at) < 1e-9 })
		if i < 0 {
			t.Errorf("%s: there is no key at %g s in %v", tc.name, tc.at, times)
		} else if math.Abs(by[i]-tc.by) > 1e-9 {
			t.Errorf("%s: at %g s it has gone %g, want %g", tc.name, tc.at, by[i], tc.by)
		}
		if !slices.IsSorted(times) || times[0] != 0 || times[len(times)-1] != tc.clip.Seconds {
			t.Errorf("%s: keys at %v", tc.name, times)
		}
	}
}
