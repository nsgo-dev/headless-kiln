package rig2d

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

// figure draws a w x h canvas with an upright torso ellipse and an arm reaching right from its shoulder, both scaled from a 96 x 96 design.
func figure(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	sx, sy := float64(w)/96, float64(h)/96
	for y := range h {
		for x := range w {
			px, py := (float64(x)+0.5)/sx, (float64(y)+0.5)/sy
			torso := math.Pow((px-40)/14, 2)+math.Pow((py-55)/30, 2) <= 1
			arm := px >= 40 && px <= 88 && py >= 30 && py <= 40
			if torso || arm {
				img.SetNRGBA(x, y, color.NRGBA{uint8(150 + x%60), 90, uint8(60 + y%80), 255})
			}
		}
	}
	return img
}

const figureSkeleton = `
bones:
  - name: root
    head: [40, 82]
    tail: [40, 55]
  - name: chest
    parent: root
    head: [40, 55]
    tail: [40, 32]
  - name: arm
    parent: chest
    head: [48, 35]
    tail: [66, 35]
  - name: forearm
    parent: arm
    head: [66, 35]
    tail: [86, 35]
`

func buildFigure(t *testing.T, opts Options) *Rig {
	t.Helper()
	sk, err := ParseSkeleton([]byte(figureSkeleton))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Build([]Part{{Name: "body", Image: figure(96, 96)}}, sk, opts)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func triArea(a, b, c Vec) float64 { return cross(a, b, c) / 2 }

// TestMeshCoversOutline holds the mesh to the outline it was traced from: the triangles tile the outlines' area exactly, every one inside, none degenerate, and the hull is the outline in order.
func TestMeshCoversOutline(t *testing.T) {
	r := buildFigure(t, DefaultOptions())
	m := r.Meshes[0]
	want := 0.0
	for _, l := range m.Loops {
		want += loopArea(l)
	}
	got := 0.0
	sgn := 0.0
	for _, tr := range m.Triangles {
		a := triArea(m.Vertices[tr[0]], m.Vertices[tr[1]], m.Vertices[tr[2]])
		if math.Abs(a) < 1e-6 {
			t.Fatalf("degenerate triangle %v", tr)
		}
		if sgn == 0 {
			sgn = math.Copysign(1, a)
		}
		if math.Copysign(1, a) != sgn {
			t.Fatalf("triangle %v winds the other way", tr)
		}
		got += math.Abs(a)
	}
	if math.Abs(got-want) > 1e-6*want {
		t.Fatalf("triangles cover %v square pixels, outline %v", got, want)
	}
	if m.Hull != len(m.Loops[0]) || m.Hull < 3 {
		t.Fatalf("hull %d, outline %d", m.Hull, len(m.Loops[0]))
	}
	for i := range m.Hull {
		if m.Vertices[i] != m.Loops[0][i] {
			t.Fatalf("hull vertex %d %v, outline %v", i, m.Vertices[i], m.Loops[0][i])
		}
	}
	if len(m.Vertices) <= m.Hull {
		t.Fatal("no interior vertices")
	}
}

// TestMeshHole meshes a ring: the hole stays empty.
func TestMeshHole(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 48, 48))
	for y := range 48 {
		for x := range 48 {
			d := math.Hypot(float64(x)+0.5-24, float64(y)+0.5-24)
			if d <= 20 && d >= 9 {
				img.SetNRGBA(x, y, color.NRGBA{200, 200, 200, 255})
			}
		}
	}
	sk := &Skeleton{Bones: []SkeletonBone{{Name: "root", Head: [2]float64{24, 44}, Tail: [2]float64{24, 4}}}}
	r, err := Build([]Part{{Name: "ring", Image: img}}, sk, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	m := r.Meshes[0]
	if len(m.Loops) != 2 {
		t.Fatalf("%d loops, want outer and hole", len(m.Loops))
	}
	got := 0.0
	for _, tr := range m.Triangles {
		a, b, c := m.Vertices[tr[0]], m.Vertices[tr[1]], m.Vertices[tr[2]]
		got += math.Abs(triArea(a, b, c))
		if math.Hypot((a[0]+b[0]+c[0])/3-24, (a[1]+b[1]+c[1])/3-24) < 8 {
			t.Fatalf("triangle %v inside the hole", tr)
		}
	}
	want := loopArea(m.Loops[0]) + loopArea(m.Loops[1])
	if math.Abs(got-want) > 1e-6*want {
		t.Fatalf("triangles cover %v, ring %v", got, want)
	}
	for _, w := range m.Weights {
		if len(w) != 1 || w[0].Bone != 0 || w[0].Weight != 1 {
			t.Fatalf("one bone should take every vertex whole, got %v", w)
		}
	}
}

// TestWeights checks the weights are a partition of unity within the influence cap and follow the bones.
func TestWeights(t *testing.T) {
	for _, limit := range []int{1, 2, 4} {
		o := DefaultOptions()
		o.Influences = limit
		r := buildFigure(t, o)
		m := r.Meshes[0]
		for vi, ws := range m.Weights {
			if len(ws) == 0 || len(ws) > limit {
				t.Fatalf("vertex %d has %d influences, limit %d", vi, len(ws), limit)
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
	r := buildFigure(t, DefaultOptions())
	m := r.Meshes[0]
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
	for _, c := range []struct {
		p    Vec
		bone string
		min  float64
	}{{Vec{88, 35}, "forearm", 0.9}, {Vec{40, 85}, "root", 0.9}, {Vec{56, 30}, "arm", 0.5}, {Vec{40, 27}, "chest", 0.5}} {
		if w := weightAt(c.p, c.bone); w < c.min {
			t.Errorf("vertex near %v: %s weight %v, want at least %v", c.p, c.bone, w, c.min)
		}
	}
	if r.Bones[m.Bone].Name != "chest" && r.Bones[m.Bone].Name != "root" {
		t.Errorf("slot bone %q", r.Bones[m.Bone].Name)
	}
}

// pose returns the mesh's vertices skinned with each named bone turned by the given radians in its parent's space, y down.
func pose(r *Rig, m Mesh, turn map[string]float64) []Vec {
	fr := r.frames(false)
	type xf struct{ x, y, a float64 }
	posed := make([]xf, len(r.Bones))
	for i, b := range r.Bones {
		f := fr[i]
		la := f.la + turn[b.Name]
		if b.Parent < 0 {
			posed[i] = xf{f.lx, f.ly, la}
			continue
		}
		p := posed[b.Parent]
		x, y := rotate(f.lx, f.ly, p.a)
		posed[i] = xf{p.x + x, p.y + y, p.a + la}
	}
	o := r.Origin()
	out := make([]Vec, len(m.Vertices))
	for vi, v := range m.Vertices {
		for _, w := range m.Weights[vi] {
			f, p := fr[w.Bone], posed[w.Bone]
			bx, by := rotate(v[0]-o[0]-f.wx, v[1]-o[1]-f.wy, -f.wa)
			x, y := rotate(bx, by, p.a)
			out[vi][0] += w.Weight * (p.x + x + o[0])
			out[vi][1] += w.Weight * (p.y + y + o[1])
		}
	}
	return out
}

// TestDeform bends the forearm a quarter turn: its tip swings down while the hips stay put.
func TestDeform(t *testing.T) {
	r := buildFigure(t, DefaultOptions())
	m := r.Meshes[0]
	rest := pose(r, m, nil)
	for i, v := range rest {
		if math.Hypot(v[0]-m.Vertices[i][0], v[1]-m.Vertices[i][1]) > 1e-9 {
			t.Fatalf("setup pose moves vertex %d", i)
		}
	}
	bent := pose(r, m, map[string]float64{"forearm": math.Pi / 2})
	moved := func(p Vec) float64 {
		best, bi := math.Inf(1), 0
		for i, v := range m.Vertices {
			if d := math.Hypot(v[0]-p[0], v[1]-p[1]); d < best {
				best, bi = d, i
			}
		}
		return math.Hypot(bent[bi][0]-m.Vertices[bi][0], bent[bi][1]-m.Vertices[bi][1])
	}
	if d := moved(Vec{88, 35}); d < 15 {
		t.Errorf("forearm tip moved %v pixels", d)
	}
	if d := moved(Vec{40, 85}); d > 0.5 {
		t.Errorf("hips moved %v pixels", d)
	}
}

// TestSpineJSON rebuilds every vertex from its weighted bind positions and the bones' local setup transforms, as a Spine runtime does, and finds the mesh again.
func TestSpineJSON(t *testing.T) {
	r := buildFigure(t, DefaultOptions())
	data, err := r.SpineJSON()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Skeleton struct{ Spine string }
		Bones    []struct {
			Name, Parent   string
			X, Y, Rotation float64
			Length         float64
		}
		Slots []struct{ Name, Bone, Attachment string }
		Skins []struct {
			Name        string
			Attachments map[string]map[string]struct {
				Type      string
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
	if doc.Skeleton.Spine != SpineVersion || len(doc.Bones) != 4 || doc.Bones[0].Parent != "" || len(doc.Slots) != 1 || len(doc.Skins) != 1 {
		t.Fatalf("skeleton %+v", doc)
	}
	type world struct{ x, y, a float64 }
	ws := map[string]world{}
	var order []world
	for _, b := range doc.Bones {
		a := b.Rotation * math.Pi / 180
		w := world{b.X, b.Y, a}
		if b.Parent != "" {
			p := ws[b.Parent]
			x, y := rotate(b.X, b.Y, p.a)
			w = world{p.x + x, p.y + y, p.a + a}
		}
		ws[b.Name] = w
		order = append(order, w)
	}
	at := doc.Skins[0].Attachments["body"]["body"]
	m := r.Meshes[0]
	if at.Type != "mesh" || at.Hull != m.Hull || len(at.UVs) != 2*len(m.Vertices) || len(at.Triangles) != 3*len(m.Triangles) {
		t.Fatalf("attachment type %q hull %d uvs %d triangles %d", at.Type, at.Hull, len(at.UVs), len(at.Triangles))
	}
	o := r.Origin()
	v := at.Vertices
	for vi := range m.Vertices {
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
		want := Vec{m.Vertices[vi][0] - o[0], o[1] - m.Vertices[vi][1]}
		if math.Hypot(x-want[0], y-want[1]) > 2e-3 {
			t.Fatalf("vertex %d skins to %v,%v, want %v", vi, x, y, want)
		}
		u, vv := at.UVs[2*vi], at.UVs[2*vi+1]
		if u < 0 || u > 1 || vv < 0 || vv > 1 {
			t.Fatalf("vertex %d uv %v,%v", vi, u, vv)
		}
	}
	if len(v) != 0 {
		t.Fatalf("%d vertex values left over", len(v))
	}
}

// TestGodotScene checks the scene's bones, polygon and per-bone weights line up with the mesh.
func TestGodotScene(t *testing.T) {
	r := buildFigure(t, DefaultOptions())
	page := r.Pack()
	s := string(r.GodotScene(page, "figure", "figure.png"))
	for _, want := range []string{
		`[ext_resource type="Texture2D" path="figure.png" id="1_page"]`,
		`[node name="forearm" type="Bone2D" parent="Skeleton2D/root/chest/arm"]`,
		`[node name="body" type="Polygon2D" parent="."]`,
		`skeleton = NodePath("../Skeleton2D")`,
		`NodePath("root/chest/arm/forearm"), PackedFloat32Array(`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("scene lacks %s", want)
		}
	}
	m := r.Meshes[0]
	for _, line := range strings.Split(s, "\n") {
		if rest, ok := strings.CutPrefix(line, "polygon = PackedVector2Array("); ok {
			if n := strings.Count(rest, ",") + 1; n != 2*len(m.Vertices) {
				t.Errorf("polygon has %d numbers for %d vertices", n, len(m.Vertices))
			}
		}
		if rest, ok := strings.CutPrefix(line, "internal_vertex_count = "); ok && rest != strconv.Itoa(len(m.Vertices)-m.Hull) {
			t.Errorf("internal_vertex_count %s", rest)
		}
	}
	if n := strings.Count(s, "PackedFloat32Array("); n != len(r.Bones) {
		t.Errorf("%d weight arrays for %d bones", n, len(r.Bones))
	}
}

// TestDeterministic builds twice and gets the same bytes.
func TestDeterministic(t *testing.T) {
	a, err := buildFigure(t, DefaultOptions()).SpineJSON()
	if err != nil {
		t.Fatal(err)
	}
	b, err := buildFigure(t, DefaultOptions()).SpineJSON()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a, b) {
		t.Fatal("two builds differ")
	}
}

// TestLayeredParts limits a part to its own bones and gives it its slot bone.
func TestLayeredParts(t *testing.T) {
	full := figure(96, 96)
	body := image.NewNRGBA(full.Rect)
	arm := image.NewNRGBA(full.Rect)
	for y := range 96 {
		for x := range 96 {
			c := full.NRGBAAt(x, y)
			if x >= 54 {
				arm.SetNRGBA(x, y, c)
			} else {
				body.SetNRGBA(x, y, c)
			}
		}
	}
	sk, err := ParseSkeleton([]byte(figureSkeleton + "parts:\n  arm:\n    bones: [arm, forearm]\n    bone: arm\n"))
	if err != nil {
		t.Fatal(err)
	}
	empty := image.NewNRGBA(full.Rect)
	r, err := Build([]Part{{Name: "body", Image: body}, {Name: "arm", Image: arm}, {Name: "blank", Image: empty}}, sk, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Meshes) != 2 || len(r.Skipped) != 1 || r.Skipped[0] != "blank" {
		t.Fatalf("meshes %d skipped %v", len(r.Meshes), r.Skipped)
	}
	m := r.Meshes[1]
	if r.Bones[m.Bone].Name != "arm" {
		t.Fatalf("slot bone %q", r.Bones[m.Bone].Name)
	}
	for _, ws := range m.Weights {
		for _, w := range ws {
			if n := r.Bones[w.Bone].Name; n != "arm" && n != "forearm" {
				t.Fatalf("arm vertex weighted to %s", n)
			}
		}
	}
	page := r.Pack()
	for i, g := range page.Regions {
		for j, h := range page.Regions[:i] {
			if image.Rect(g[0], g[1], g[0]+g[2], g[1]+g[3]).Overlaps(image.Rect(h[0], h[1], h[0]+h[2], h[1]+h[3])) {
				t.Fatalf("regions %d and %d overlap", i, j)
			}
		}
	}
	atlas := string(r.SpineAtlas(page, "fig.png"))
	if !strings.HasPrefix(atlas, "fig.png\n") || !strings.Contains(atlas, "\narm\nbounds:") {
		t.Fatalf("atlas %q", atlas)
	}
}

func TestSkeletonErrors(t *testing.T) {
	for _, c := range []struct{ yaml, want string }{
		{"bones: []", "no bones"},
		{"bones:\n  - {name: a, head: [0, 0], tail: [0, 9], colour: red}", "colour"},
		{"bones:\n  - {name: a, head: [0, 0], tail: [0, 9]}\n  - {name: b, head: [0, 0], tail: [0, 9]}", "exactly one root"},
		{"bones:\n  - {name: a, head: [0, 0], tail: [0, 9]}\n  - {name: b, parent: c, head: [0, 0], tail: [0, 9]}", `no parent bone named "c"`},
		{"bones:\n  - {name: a, head: [0, 0], tail: [0, 9]}\n  - {name: a, parent: a, head: [0, 0], tail: [0, 9]}", "two bones"},
		{"bones:\n  - {name: a, head: [0, 0], tail: [0, 0]}", "half a pixel"},
		{"bones:\n  - {name: r, head: [0, 0], tail: [0, 9]}\n  - {name: a, parent: b, head: [0, 0], tail: [0, 9]}\n  - {name: b, parent: a, head: [0, 0], tail: [0, 9]}", "cycle"},
		{"bones:\n  - {name: a, head: [0, 0], tail: [0, 9]}\nparts:\n  p: {bones: [z]}", `no bone named "z"`},
	} {
		_, err := ParseSkeleton([]byte(c.yaml))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%q: got %v, want %q", c.yaml, err, c.want)
		}
	}
}

// TestInCircleExact checks the predicate on cocircular points, where floating point alone cannot decide.
func TestInCircleExact(t *testing.T) {
	a, b, c := ipt{0, 0}, ipt{1 << 20, 0}, ipt{1 << 20, 1 << 20}
	if got := inCircle(a, b, c, ipt{0, 1 << 20}); got != 0 {
		t.Fatalf("square corner: %d", got)
	}
	if inCircle(a, b, c, ipt{1, 1}) <= 0 || inCircle(a, b, c, ipt{-1, -1}) >= 0 {
		t.Fatal("inside or outside misjudged")
	}
}

// TestPreviewGolden draws a small rig's preview against a tolerant golden.
func TestPreviewGolden(t *testing.T) {
	sk := &Skeleton{Bones: []SkeletonBone{
		{Name: "root", Head: [2]float64{7, 15}, Tail: [2]float64{7, 9}},
		{Name: "arm", Parent: "root", Head: [2]float64{8, 6}, Tail: [2]float64{15, 6}},
	}}
	img := figure(32, 18)
	parts := []Part{{Name: "body", Image: img}}
	o := DefaultOptions()
	o.Spacing = 4
	r, err := Build(parts, sk, o)
	if err != nil {
		t.Fatal(err)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "preview.png"), r.Preview(parts, 2), gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

// TestUnityJSON checks each sprite's rectangle lies on the page, its pivot is the root's head, and its mesh and weights line up.
func TestUnityJSON(t *testing.T) {
	r := buildFigure(t, DefaultOptions())
	page := r.Pack()
	data, err := r.UnityJSON(page, "figure.png")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Image   string
		Sprites []struct {
			Name  string
			Rect  [4]int
			Pivot [2]float64
			Bones []struct {
				Name     string
				Parent   int
				Position [2]float64
			}
			Vertices []float64
			Indices  []int
			Edges    []int
			Weights  []float64
		}
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Image != "figure.png" || len(doc.Sprites) != 1 {
		t.Fatalf("doc %+v", doc)
	}
	s, m := doc.Sprites[0], r.Meshes[0]
	pb := page.Image.Bounds()
	if s.Rect[0] < 0 || s.Rect[1] < 0 || s.Rect[0]+s.Rect[2] > pb.Dx() || s.Rect[1]+s.Rect[3] > pb.Dy() {
		t.Fatalf("rect %v outside the %v page", s.Rect, pb)
	}
	root := s.Bones[0].Position
	if math.Abs(root[0]-s.Pivot[0]*float64(s.Rect[2])) > 1e-2 || math.Abs(root[1]-s.Pivot[1]*float64(s.Rect[3])) > 1e-2 {
		t.Fatalf("root %v, pivot %v", root, s.Pivot)
	}
	if len(s.Vertices) != 2*len(m.Vertices) || len(s.Weights) != 8*len(m.Vertices) || len(s.Indices) != 3*len(m.Triangles) || len(s.Edges) != 2*m.Hull {
		t.Fatalf("sizes %d %d %d %d", len(s.Vertices), len(s.Weights), len(s.Indices), len(s.Edges))
	}
	for i := 0; i < len(s.Vertices); i += 2 {
		if s.Vertices[i] < 0 || s.Vertices[i] > float64(s.Rect[2]) || s.Vertices[i+1] < 0 || s.Vertices[i+1] > float64(s.Rect[3]) {
			t.Fatalf("vertex %d at %v,%v outside the sprite", i/2, s.Vertices[i], s.Vertices[i+1])
		}
	}
	if !strings.Contains(UnityScript, "ISpriteMeshDataProvider") || !strings.Contains(UnityScript, "ISpriteBoneDataProvider") {
		t.Fatal("script lacks the data providers")
	}
}

// TestAutoSkeleton guesses the figure's skeleton: one root near its middle, a chain out to the hand and one down toward the hips, which rig and round-trip through the file format.
func TestAutoSkeleton(t *testing.T) {
	img := figure(96, 96)
	sk, err := AutoSkeleton(img, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	data, err := sk.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	back, err := ParseSkeleton(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if len(back.Bones) != len(sk.Bones) || back.Bones[0].Name != "root" || back.Bones[0].Parent != "" {
		t.Fatalf("round trip %+v", back.Bones)
	}
	reaches := func(p Vec, within float64) bool {
		for _, b := range sk.Bones {
			if math.Hypot(b.Tail[0]-p[0], b.Tail[1]-p[1]) <= within {
				return true
			}
		}
		return false
	}
	if !reaches(Vec{86, 35}, 6) {
		t.Errorf("no bone reaches the hand: %+v", sk.Bones)
	}
	// The medial axis of the torso's ellipse ends a curvature radius short of its tip, at y 78.5, and thinning ends it a little earlier still.
	if !reaches(Vec{40, 74}, 6) {
		t.Errorf("no bone reaches the hips: %+v", sk.Bones)
	}
	if len(sk.Bones) > 12 {
		t.Errorf("%d bones for a torso and an arm", len(sk.Bones))
	}
	if _, err := Build([]Part{{Name: "body", Image: img}}, sk, DefaultOptions()); err != nil {
		t.Fatal(err)
	}
	again, err := AutoSkeleton(img, 0.5)
	if err != nil {
		t.Fatal(err)
	}
	if d2, _ := again.Marshal(); !bytes.Equal(d2, data) {
		t.Fatal("two guesses differ")
	}
	if _, err := AutoSkeleton(image.NewNRGBA(image.Rect(0, 0, 8, 8)), 0.5); err == nil {
		t.Fatal("an empty sprite has no skeleton")
	}
}
