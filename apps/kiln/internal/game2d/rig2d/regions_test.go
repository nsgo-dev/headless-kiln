package rig2d

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/skeletal"
	"github.com/nsgo-dev/nsgo-game/pkg/sprite"
	"github.com/nsgo-dev/nsgo/core"
)

// blobs draws a 96 x 64 canvas with two separate ellipses, a large one on the left and a smaller one on the right, and a one-pixel speck below them.
func blobs() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 96, 64))
	for y := range 64 {
		for x := range 96 {
			px, py := float64(x)+0.5, float64(y)+0.5
			if math.Pow((px-28)/18, 2)+math.Pow((py-30)/22, 2) <= 1 || math.Pow((px-74)/12, 2)+math.Pow((py-30)/14, 2) <= 1 {
				img.SetNRGBA(x, y, color.NRGBA{uint8(120 + x), 80, uint8(60 + 2*y), 255})
			}
		}
	}
	img.SetNRGBA(50, 60, color.NRGBA{255, 255, 255, 255})
	return img
}

// blobsSkeleton runs a root bone up the left blob and a child bone across the right one.
const blobsSkeleton = `
bones:
  - name: root
    head: [28, 50]
    tail: [28, 12]
  - name: right
    parent: root
    head: [64, 30]
    tail: [84, 30]
`

// buildBlobs rigs the blobs as one part, with a second part holding only the speck.
func buildBlobs(t *testing.T) *Rig {
	t.Helper()
	sk, err := ParseSkeleton([]byte(blobsSkeleton))
	if err != nil {
		t.Fatal(err)
	}
	dust := image.NewNRGBA(image.Rect(0, 0, 96, 64))
	dust.SetNRGBA(10, 5, color.NRGBA{255, 255, 255, 255})
	r, err := Build([]Part{{Name: "blobs", Image: blobs()}, {Name: "dust", Image: dust}}, sk, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// trisArea sums the unsigned areas of the triangles idx draws over pos, three indices each.
func trisArea(pos []Vec, idx []int) float64 {
	s := 0.0
	for i := 0; i+2 < len(idx); i += 3 {
		s += math.Abs(triArea(pos[idx[i]], pos[idx[i+1]], pos[idx[i+2]]))
	}
	return s
}

func within(a, b, tol float64) bool { return math.Abs(a-b) <= tol*max(1, math.Abs(b)) }

// regionsArea is the area every region of the mesh covers.
func regionsArea(m Mesh) float64 {
	s := 0.0
	for _, rg := range m.Regions {
		s += rg.Area
	}
	return s
}

// TestRegions meshes both blobs of one part as regions of their own, each tiled exactly by its own triangles, its outline its hull and its weights following its own bone, and leaves the specks out with a warning.
func TestRegions(t *testing.T) {
	r := buildBlobs(t)
	if len(r.Meshes) != 1 || len(r.Skipped) != 1 || r.Skipped[0] != "dust" {
		t.Fatalf("meshes %d skipped %v", len(r.Meshes), r.Skipped)
	}
	if len(r.Warnings) != 2 || !strings.Contains(r.Warnings[0], `part "blobs"`) || !strings.Contains(r.Warnings[0], "around (50.5, 60.5)") || !strings.Contains(r.Warnings[1], `part "dust"`) {
		t.Fatalf("warnings %q", r.Warnings)
	}
	m := r.Meshes[0]
	if len(m.Regions) != 2 || m.Hull != m.Regions[0].Hull {
		t.Fatalf("%d regions, hull %d", len(m.Regions), m.Hull)
	}
	big, small := math.Pi*18*22, math.Pi*12*14
	for ri, rg := range m.Regions {
		if want := []float64{big, small}[ri]; math.Abs(rg.Area-want) > 0.08*want {
			t.Errorf("region %d area %v, want about %v", ri, rg.Area, want)
		}
		if ri > 0 && rg.First != m.Regions[ri-1].End || rg.TriFirst != 0 && rg.TriFirst != m.Regions[ri-1].TriEnd {
			t.Fatalf("region %d %+v does not follow the last", ri, rg)
		}
		var idx []int
		for _, tr := range m.Triangles[rg.TriFirst:rg.TriEnd] {
			for _, v := range tr {
				if v < rg.First || v >= rg.End {
					t.Fatalf("region %d triangle %v uses vertex outside %d-%d", ri, tr, rg.First, rg.End)
				}
			}
			idx = append(idx, tr[:]...)
		}
		if got := trisArea(m.Vertices, idx); !within(got, rg.Area, 1e-6) {
			t.Errorf("region %d triangles cover %v, outline %v", ri, got, rg.Area)
		}
		if rg.Hull != len(rg.Loops[0]) {
			t.Fatalf("region %d hull %d, outline %d", ri, rg.Hull, len(rg.Loops[0]))
		}
		for i := range rg.Hull {
			if m.Vertices[rg.First+i] != rg.Loops[0][i] {
				t.Fatalf("region %d hull vertex %d off its outline", ri, i)
			}
		}
	}
	if m.Regions[len(m.Regions)-1].End != len(m.Vertices) || m.Regions[len(m.Regions)-1].TriEnd != len(m.Triangles) {
		t.Fatal("regions leave vertices or triangles over")
	}
	checkWeights(t, m.Weights, DefaultInfluences)
	weightAt := func(p Vec, bone string) float64 {
		best, bi := math.Inf(1), 0
		for i, v := range m.Vertices {
			if d := math.Hypot(v[0]-p[0], v[1]-p[1]); d < best {
				best, bi = d, i
			}
		}
		for _, w := range m.Weights[bi] {
			if r.Bones[w.Bone].Name == bone {
				return w.Weight
			}
		}
		return 0
	}
	if w := weightAt(Vec{80, 30}, "right"); w < 0.9 {
		t.Errorf("right blob's tip: right weight %v", w)
	}
	if w := weightAt(Vec{20, 30}, "root"); w < 0.9 {
		t.Errorf("left blob: root weight %v", w)
	}
}

func checkWeights(t *testing.T, weights [][]Influence, limit int) {
	t.Helper()
	for vi, ws := range weights {
		if len(ws) == 0 || len(ws) > limit {
			t.Fatalf("vertex %d has %d influences", vi, len(ws))
		}
		sum := 0.0
		for _, w := range ws {
			if !(w.Weight > 0 && w.Weight <= 1) {
				t.Fatalf("vertex %d weight %v", vi, w)
			}
			sum += w.Weight
		}
		if math.Abs(sum-1) > 1e-9 {
			t.Fatalf("vertex %d weights sum to %v", vi, sum)
		}
	}
}

// TestRegionsSpine gives the right blob a slot and mesh of its own, textured from the part's region, whose vertices skin back onto the mesh and whose triangles cover it.
func TestRegionsSpine(t *testing.T) {
	r := buildBlobs(t)
	m := r.Meshes[0]
	data, err := r.SpineJSON()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Bones []struct {
			Name, Parent   string
			X, Y, Rotation float64
		}
		Slots []struct{ Name, Bone, Attachment string }
		Skins []struct {
			Attachments map[string]map[string]struct {
				Path      string
				UVs       []float64
				Triangles []int
				Vertices  []float64
				Hull      int
			}
		}
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Slots) != 2 || doc.Slots[0].Name != "blobs" || doc.Slots[1].Name != "blobs-2" || doc.Slots[1].Bone != doc.Slots[0].Bone {
		t.Fatalf("slots %+v", doc.Slots)
	}
	type world struct{ x, y, a float64 }
	ws := map[string]world{}
	var order []world
	for _, b := range doc.Bones {
		w := world{b.X, b.Y, b.Rotation * math.Pi / 180}
		if b.Parent != "" {
			p := ws[b.Parent]
			x, y := rotate(b.X, b.Y, p.a)
			w = world{p.x + x, p.y + y, p.a + w.a}
		}
		ws[b.Name] = w
		order = append(order, w)
	}
	o := r.Origin()
	for ri, rg := range m.Regions {
		name := doc.Slots[ri].Name
		at := doc.Skins[0].Attachments[name][name]
		if wantPath := map[bool]string{true: "", false: "blobs"}[ri == 0]; at.Path != wantPath || at.Hull != rg.Hull || len(at.UVs) != 2*(rg.End-rg.First) {
			t.Fatalf("region %d attachment path %q hull %d uvs %d", ri, at.Path, at.Hull, len(at.UVs))
		}
		var pos []Vec
		v := at.Vertices
		for vi := rg.First; vi < rg.End; vi++ {
			n := int(v[0])
			v = v[1:]
			var x, y float64
			for range n {
				b := order[int(v[0])]
				bx, by := rotate(v[1], v[2], b.a)
				x += v[3] * (b.x + bx)
				y += v[3] * (b.y + by)
				v = v[4:]
			}
			if want := (Vec{m.Vertices[vi][0] - o[0], o[1] - m.Vertices[vi][1]}); math.Hypot(x-want[0], y-want[1]) > 2e-3 {
				t.Fatalf("region %d vertex %d skins to %v,%v, want %v", ri, vi, x, y, want)
			}
			pos = append(pos, Vec{x, y})
		}
		if got := trisArea(pos, at.Triangles); !within(got, rg.Area, 1e-3) {
			t.Errorf("region %d triangles cover %v, want %v", ri, got, rg.Area)
		}
	}
}

var numRE = regexp.MustCompile(`-?\d+(\.\d+)?`)

func numbers(s string) []float64 {
	var out []float64
	for _, f := range numRE.FindAllString(s, -1) {
		v, _ := strconv.ParseFloat(f, 64)
		out = append(out, v)
	}
	return out
}

// TestRegionsGodotUnity keeps both blobs in one Polygon2D and one Unity sprite, whose triangles cover them both, with each blob's outline among the Unity edges and every vertex's Godot weights summing to 1.
func TestRegionsGodotUnity(t *testing.T) {
	r := buildBlobs(t)
	m := r.Meshes[0]
	page := r.Pack()
	var poly []Vec
	var idx []int
	var weights [][]float64
	for _, line := range strings.Split(string(r.GodotScene(page, "blobs", "blobs.png")), "\n") {
		switch {
		case strings.HasPrefix(line, "polygon = "):
			n := numbers(strings.TrimPrefix(line, "polygon = PackedVector2Array"))
			for i := 0; i+1 < len(n); i += 2 {
				poly = append(poly, Vec{n[i], n[i+1]})
			}
		case strings.HasPrefix(line, "polygons = "):
			for _, v := range numbers(strings.ReplaceAll(line, "PackedInt32Array", "")) {
				idx = append(idx, int(v))
			}
		case strings.HasPrefix(line, "bones = "):
			for _, arr := range strings.Split(line, "PackedFloat32Array(")[1:] {
				weights = append(weights, numbers(arr[:strings.Index(arr, ")")]))
			}
		}
	}
	if len(poly) != len(m.Vertices) || len(idx) != 3*len(m.Triangles) || len(weights) != len(r.Bones) {
		t.Fatalf("godot polygon %d, indices %d, weight arrays %d", len(poly), len(idx), len(weights))
	}
	if got, want := trisArea(poly, idx), regionsArea(m); !within(got, want, 1e-4) {
		t.Errorf("godot triangles cover %v, want %v", got, want)
	}
	for vi := range m.Vertices {
		sum := 0.0
		for _, w := range weights {
			sum += w[vi]
		}
		if math.Abs(sum-1) > 1e-3 {
			t.Fatalf("godot vertex %d weights sum to %v", vi, sum)
		}
	}

	data, err := r.UnityJSON(page, "blobs.png")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Sprites []struct {
			Vertices []float64
			Indices  []int
			Edges    []int
			Weights  []float64
		}
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	s := doc.Sprites[0]
	var verts []Vec
	for i := 0; i+1 < len(s.Vertices); i += 2 {
		verts = append(verts, Vec{s.Vertices[i], s.Vertices[i+1]})
	}
	if got, want := trisArea(verts, s.Indices), regionsArea(m); !within(got, want, 1e-4) {
		t.Errorf("unity triangles cover %v, want %v", got, want)
	}
	if len(s.Edges) != 2*(m.Regions[0].Hull+m.Regions[1].Hull) || s.Edges[2*m.Regions[0].Hull] != m.Regions[1].First {
		t.Fatalf("unity edges %d for hulls %d and %d", len(s.Edges)/2, m.Regions[0].Hull, m.Regions[1].Hull)
	}
	for vi := range m.Vertices {
		w := s.Weights[8*vi : 8*vi+8]
		if sum := w[1] + w[3] + w[5] + w[7]; math.Abs(sum-1) > 1e-9 {
			t.Fatalf("unity vertex %d weights sum to %v", vi, sum)
		}
	}
}

// loadNSGo loads the rig's NSGo Game files through NSGo Game's own loaders, after appending extra YAML to the rig.
func loadNSGo(t *testing.T, r *Rig, extra string) (*skeletal.SkeletonData, *sprite.Atlas) {
	t.Helper()
	skel, err := r.NSGoSkel()
	if err != nil {
		t.Fatal(err)
	}
	sd, err := skeletal.Load(append(skel, extra...))
	if err != nil {
		t.Fatalf("skeletal.Load: %v\n%s", err, skel)
	}
	page := r.Pack()
	var buf bytes.Buffer
	if err := png.Encode(&buf, page.Image); err != nil {
		t.Fatal(err)
	}
	tp, err := r.TexturePackerJSON(page, "blobs.png")
	if err != nil {
		t.Fatal(err)
	}
	atlas, err := sprite.LoadAtlas(core.ImageSource{Data: buf.Bytes()}, tp)
	if err != nil {
		t.Fatalf("sprite.LoadAtlas: %v", err)
	}
	return sd, atlas
}

// TestNSGoSkel loads the NSGo Game rig and its atlas with NSGo Game's loaders: its bones are the rig's, each part's weights are the mesh's by bone name, its frame is on the atlas, and NSGo Game's skinning puts both blobs back on the mesh at rest and moves the right one with its bone.
func TestNSGoSkel(t *testing.T) {
	r := buildBlobs(t)
	m := r.Meshes[0]
	const bend = "animations:\n  bend:\n    duration: 1\n    bones:\n      right:\n        rotate:\n          - {time: 0, angle: 1.5707964}\n          - {time: 1, angle: 1.5707964}\n"
	sd, atlas := loadNSGo(t, r, bend)
	if len(sd.Bones) != len(r.Bones) || len(sd.Slots) != 1 || sd.Slots[0].Name != "blobs" || sd.Slots[0].Bone != r.Bones[m.Bone].Name {
		t.Fatalf("bones %+v slots %+v", sd.Bones, sd.Slots)
	}
	for i, b := range sd.Bones {
		if b.Name != r.Bones[i].Name || b.Parent != r.Bones[i].ParentName {
			t.Fatalf("bone %d %+v, want %+v", i, b, r.Bones[i])
		}
	}
	att := sd.Skins["default"]["blobs"]
	if _, ok := atlas.Frames[att.Frame]; !ok || att.Mesh == nil {
		t.Fatalf("attachment %+v: frame on the atlas %v", att, ok)
	}
	if len(att.Mesh.Weights) != len(m.Vertices) || len(att.Mesh.Triangles) != 3*len(m.Triangles) {
		t.Fatalf("mesh %d weights, %d indices", len(att.Mesh.Weights), len(att.Mesh.Triangles))
	}
	for vi, ws := range att.Mesh.Weights {
		if len(ws) != len(m.Weights[vi]) {
			t.Fatalf("vertex %d: %d weights, want %d", vi, len(ws), len(m.Weights[vi]))
		}
		for k, w := range ws {
			if want := m.Weights[vi][k]; w.Bone != r.Bones[want.Bone].Name || math.Abs(float64(w.Weight)-want.Weight) > 1e-6 {
				t.Fatalf("vertex %d weight %d %+v, want %s %v", vi, k, w, r.Bones[want.Bone].Name, want.Weight)
			}
		}
	}
	o := r.Origin()
	deformed := func(sk *skeletal.Skeleton) ([]Vec, []int) {
		xy, tris, ok := sk.DeformedMesh("blobs", nil)
		if !ok {
			t.Fatal("no mesh on slot blobs")
		}
		var pos []Vec
		for i := 0; i+1 < len(xy); i += 2 {
			pos = append(pos, Vec{float64(xy[i]) + o[0], float64(xy[i+1]) + o[1]})
		}
		idx := make([]int, len(tris))
		for i, v := range tris {
			idx[i] = int(v)
		}
		return pos, idx
	}
	sk := skeletal.NewSkeleton(sd, atlas)
	sk.UpdateWorldTransforms()
	rest, idx := deformed(sk)
	for vi, v := range rest {
		if math.Hypot(v[0]-m.Vertices[vi][0], v[1]-m.Vertices[vi][1]) > 1e-2 {
			t.Fatalf("rest vertex %d at %v, mesh %v", vi, v, m.Vertices[vi])
		}
	}
	if got, want := trisArea(rest, idx), regionsArea(m); !within(got, want, 1e-4) {
		t.Errorf("NSGo triangles cover %v, want %v", got, want)
	}
	if err := sk.Play("bend", false); err != nil {
		t.Fatal(err)
	}
	bent, _ := deformed(sk)
	want := pose(r, m, map[string]float64{"right": math.Pi / 2})
	for vi, v := range bent {
		if math.Hypot(v[0]-want[vi][0], v[1]-want[vi][1]) > 2e-2 {
			t.Fatalf("bent vertex %d at %v, want %v", vi, v, want[vi])
		}
	}
	if rg := m.Regions[1]; math.Hypot(bent[rg.First][0]-m.Vertices[rg.First][0], bent[rg.First][1]-m.Vertices[rg.First][1]) < 5 {
		t.Error("the right blob stayed put when its bone turned")
	}
}

// TestNSGoSkelFigure exports the one-region figure too, deterministically.
func TestNSGoSkelFigure(t *testing.T) {
	a, err := buildFigure(t, DefaultOptions()).NSGoSkel()
	if err != nil {
		t.Fatal(err)
	}
	b, err := buildFigure(t, DefaultOptions()).NSGoSkel()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("two builds differ")
	}
	if _, err := skeletal.Load(a); err != nil {
		t.Fatal(err)
	}
}

// TestNSGoSkelEventPayload checks that an event's payload reaches NSGo Game's skeletal.Load as the event's string, as it does Spine's.
func TestNSGoSkelEventPayload(t *testing.T) {
	r := buildBlobs(t)
	keys := make([]Offset, len(r.Bones))
	for i := range keys {
		keys[i] = NoOffset
	}
	r.Animations = []Animation{{Name: "walk", Duration: 1, Times: []float64{0, 1}, Keys: [][]Offset{keys, keys}, Events: []Event{{Time: 0.5, Name: "footstep", Payload: "left"}}}}
	sd, _ := loadNSGo(t, r, "")
	a := sd.Animations["walk"]
	if a == nil || len(a.Events) != 1 {
		t.Fatalf("animation %+v", a)
	}
	if e := a.Events[0]; e.Name != "footstep" || e.String != "left" || e.Time != 500*time.Millisecond {
		t.Fatalf("event %+v", e)
	}
}
