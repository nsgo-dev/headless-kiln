package spriteshape

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/unitypackage"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/spriteshape/shapespec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scene2d"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/physics"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// sprite draws a w by h sprite whose pixel colour is f of its position.
func sprite(w, h int, f func(x, y int) color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, f(x, y))
		}
	}
	return img
}

// kit is a procedural platformer kit: a checkered dirt fill, grass with a darker lip, two rock variants, and corner pieces.
func kit() map[string]image.Image {
	return map[string]image.Image{
		"dirt.png": sprite(4, 4, func(x, y int) color.NRGBA {
			if (x/2+y/2)%2 == 0 {
				return color.NRGBA{120, 80, 50, 255}
			}
			return color.NRGBA{100, 66, 40, 255}
		}),
		"grass.png": sprite(8, 4, func(x, y int) color.NRGBA {
			if y == 0 && x%3 == 0 {
				return color.NRGBA{}
			}
			if y >= 3 {
				return color.NRGBA{40, 120, 40, 255}
			}
			return color.NRGBA{80, 180, 60, 255}
		}),
		"rock.png":  sprite(4, 4, func(x, y int) color.NRGBA { return color.NRGBA{130, 130, 140, 255} }),
		"rock2.png": sprite(4, 4, func(x, y int) color.NRGBA { return color.NRGBA{110, 110, 125, 255} }),
		"corner.png": sprite(4, 4, func(x, y int) color.NRGBA {
			return color.NRGBA{230, 200, 60, 255}
		}),
		"inner.png": sprite(4, 4, func(x, y int) color.NRGBA { return color.NRGBA{60, 200, 230, 255} }),
	}
}

const platform = `version: 1
pixelsPerUnit: 8
seed: 3
fill: {texture: dirt.png}
edges:
  - {name: top, angles: [45, 135], sprites: [grass.png]}
  - {name: side, angles: [-45, 45], sprites: [rock.png, rock2.png], fit: stretch}
  - {name: left, angles: [135, 225], sprites: [rock.png]}
corners: {outer: corner.png, inner: inner.png}
splines:
  - name: hill
    closed: true
    points:
      - {pos: [0, 0]}
      - {pos: [0, 1.5]}
      - {pos: [3, 2.5], mode: continuous}
      - {pos: [6, 1.5]}
      - {pos: [6, 0]}
`

func build(t *testing.T, src string) *Result {
	t.Helper()
	s, err := shapespec.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Build(s, kit())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// TestFillCoversPolygon triangulates closed outlines, a convex hill, a counter-clockwise one and a concave pit, and checks the triangles share the outline's winding, add up to its area and cover every interior grid point exactly once.
func TestFillCoversPolygon(t *testing.T) {
	pit := `version: 1
pixelsPerUnit: 8
fill: {texture: dirt.png, scale: 2}
splines:
  - name: pit
    closed: true
    points:
      - {pos: [0, 0]}
      - {pos: [6, 0]}
      - {pos: [6, 3]}
      - {pos: [4, 3]}
      - {pos: [3, 1], mode: broken, in: [0.5, 0], out: [-0.5, 0.3]}
      - {pos: [2, 3]}
      - {pos: [0, 3]}
`
	for _, src := range []string{platform, strings.Replace(platform, "      - {pos: [6, 0]}\n", "", 1), pit} {
		r := build(t, src)
		b := r.Splines[0]
		f := b.Fill
		if f == nil {
			t.Fatal("no fill")
		}
		if signedArea(b.Outline) >= 0 {
			t.Errorf("%s: outline is not clockwise", b.Name)
		}
		poly := signedArea(f.Points)
		sum := 0.0
		for _, tri := range f.Triangles {
			a := signedArea([]Vec{f.Points[tri[0]], f.Points[tri[1]], f.Points[tri[2]]})
			if a*poly <= 0 {
				t.Errorf("%s: triangle %v winds against the outline", b.Name, tri)
			}
			sum += a
		}
		if math.Abs(sum-poly) > 1e-9*math.Abs(poly) {
			t.Errorf("%s: triangles cover %v, the polygon %v", b.Name, sum, poly)
		}
		for y := r.Min[1]; y <= r.Max[1]; y += 0.13 {
			for x := r.Min[0]; x <= r.Max[0]; x += 0.13 {
				p := Vec{x, y}
				if nearOutline(p, f.Points, 1e-6) || onDiagonal(p, f, 1e-9) {
					continue
				}
				n := 0
				for _, tri := range f.Triangles {
					if inTriangle(p, f.Points[tri[0]], f.Points[tri[1]], f.Points[tri[2]]) {
						n++
					}
				}
				want := 0
				if inPolygon(p, f.Points) {
					want = 1
				}
				if n != want {
					t.Fatalf("%s: %v is covered %d times, want %d", b.Name, p, n, want)
				}
			}
		}
	}
}

func nearOutline(p Vec, pts []Vec, eps float64) bool {
	for i := range pts {
		if segDist(p, pts[i], pts[(i+1)%len(pts)]) < eps {
			return true
		}
	}
	return false
}

// onDiagonal reports whether p lies on an edge of one of the fill's triangles, which the strict inside test gives to neither.
func onDiagonal(p Vec, f *Fill, eps float64) bool {
	for _, tri := range f.Triangles {
		for k := range 3 {
			if segDist(p, f.Points[tri[k]], f.Points[tri[(k+1)%3]]) < eps {
				return true
			}
		}
	}
	return false
}

func inTriangle(p, a, b, c Vec) bool {
	d1, d2, d3 := b.sub(a).cross(p.sub(a)), c.sub(b).cross(p.sub(b)), a.sub(c).cross(p.sub(c))
	return d1 > 0 && d2 > 0 && d3 > 0 || d1 < 0 && d2 < 0 && d3 < 0
}

func inPolygon(p Vec, pts []Vec) bool {
	in := false
	for i := range pts {
		a, b := pts[i], pts[(i+1)%len(pts)]
		if (a[1] > p[1]) != (b[1] > p[1]) && p[0] < a[0]+(p[1]-a[1])*(b[0]-a[0])/(b[1]-a[1]) {
			in = !in
		}
	}
	return in
}

// TestSegmentsByNormal checks every outline edge lands in the segment of the first edge set whose range holds its outward normal, or a bare one, that the tiles cover each segment end to end, and that corners sit at the sharp points only.
func TestSegmentsByNormal(t *testing.T) {
	s, err := shapespec.Parse([]byte(platform))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Build(s, kit())
	if err != nil {
		t.Fatal(err)
	}
	b := r.Splines[0]
	n := len(b.Outline)
	names := map[string]bool{}
	for _, sg := range b.Segments {
		names[sg.Edge] = true
		for k := range sg.Count {
			e := (sg.First + k) % n
			deg := NormalAngle(b.Outline[(e+1)%n].sub(b.Outline[e]).unit().left())
			want := ""
			for i := range s.Edges {
				es := edgeSet{Edge: s.Edges[i]}
				if es.holds(deg) {
					want = s.Edges[i].Name
					break
				}
			}
			if sg.Edge != want {
				t.Errorf("edge %d with normal %.1f° is in segment %q, want %q", e, deg, sg.Edge, want)
			}
		}
		if sg.Edge == "" {
			if len(sg.Tiles) != 0 {
				t.Errorf("bare segment has %d tiles", len(sg.Tiles))
			}
			continue
		}
		if len(sg.Tiles) == 0 {
			t.Fatalf("segment %q has no tiles", sg.Edge)
		}
		first, last := sg.Tiles[0], sg.Tiles[len(sg.Tiles)-1]
		if first.U[0] != 0 || last.U[len(last.U)-1] != 1 {
			t.Errorf("segment %q tiles do not run 0 to 1", sg.Edge)
		}
		for i := 1; i < len(sg.Tiles); i++ {
			prev := sg.Tiles[i-1]
			if prev.Outer[len(prev.Outer)-1].sub(sg.Tiles[i].Outer[0]).len() > 1e-9 {
				t.Errorf("segment %q: tile %d does not start where tile %d ends", sg.Edge, i, i-1)
			}
		}
	}
	for _, want := range []string{"top", "side", "left", ""} {
		if !names[want] {
			t.Errorf("no %q segment among %v", want, names)
		}
	}
	// Four sharp corners: the hill's shoulders and the base, all convex.
	if len(b.Corners) != 4 {
		t.Errorf("%d corners, want 4", len(b.Corners))
	}
	for _, q := range b.Corners {
		if q.Inner {
			t.Error("a convex corner took the inner sprite")
		}
	}
}

// TestFitModes checks fit tiles a whole number of equal sprites and stretch keeps the sprite's width but for the last tile.
func TestFitModes(t *testing.T) {
	src := `version: 1
pixelsPerUnit: 8
edges:
  - {name: top, angles: [0, 180], sprites: [grass.png], fit: FIT}
splines:
  - name: line
    points: [{pos: [0, 0]}, {pos: [3.3, 0]}]
`
	// grass.png is 8 by 4 pixels: one unit wide, half a unit high.
	for fit, want := range map[string][]float64{"fit": {1.1, 1.1, 1.1}, "stretch": {1, 1, 1.3}} {
		r := build(t, strings.Replace(src, "FIT", fit, 1))
		tiles := r.Splines[0].Segments[0].Tiles
		if len(tiles) != len(want) {
			t.Fatalf("%s: %d tiles, want %d", fit, len(tiles), len(want))
		}
		for i, tl := range tiles {
			if got := tl.Outer[len(tl.Outer)-1][0] - tl.Outer[0][0]; math.Abs(got-want[i]) > 1e-9 {
				t.Errorf("%s: tile %d is %v long, want %v", fit, i, got, want[i])
			}
			if h := tl.Outer[0][1] - tl.Inner[0][1]; math.Abs(h-0.5) > 1e-9 {
				t.Errorf("%s: tile %d is %v high, want 0.5", fit, i, h)
			}
		}
	}
}

// dense samples the spline far finer than any tolerance, straight from its Bezier spans.
func dense(sp *shapespec.Spline) []Vec {
	in, out := handles(sp)
	n := len(sp.Points)
	spans := n - 1
	if sp.Closed {
		spans = n
	}
	var pts []Vec
	for i := range spans {
		j := (i + 1) % n
		p0, p3 := Vec(sp.Points[i].Pos), Vec(sp.Points[j].Pos)
		p1, p2 := p0.add(out[i]), p3.add(in[j])
		for k := range 2000 {
			u := float64(k) / 2000
			v := 1 - u
			pts = append(pts, p0.scale(v*v*v).add(p1.scale(3*v*v*u)).add(p2.scale(3*v*u*u)).add(p3.scale(u*u*u)))
		}
	}
	return append(pts, Vec(sp.Points[spans%n].Pos))
}

func distTo(p Vec, pts []Vec) float64 {
	d := math.Inf(1)
	for i := 0; i+1 < len(pts); i++ {
		d = min(d, segDist(p, pts[i], pts[i+1]))
	}
	return d
}

// TestColliderFollowsSpline checks every collider point and the middle of every collider edge lie within the collider and sampling tolerances of the spline, for an open curve and a closed shape, and that an offset collider lies that far out.
func TestColliderFollowsSpline(t *testing.T) {
	open := `version: 1
pixelsPerUnit: 32
splines:
  - name: road
    points:
      - {pos: [0, 0]}
      - {pos: [4, 2], mode: continuous, out: [2, 0]}
      - {pos: [9, -1], mode: broken, in: [-1, 1], out: [1, 2]}
      - {pos: [12, 0]}
`
	for _, src := range []string{open, platform} {
		s, err := shapespec.Parse([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		r, err := Build(s, kit())
		if err != nil {
			t.Fatal(err)
		}
		sp := &s.Splines[0]
		ref := dense(sp)
		tol := s.Collider.Tolerance + s.Tolerance + 1e-6
		b := r.Splines[0]
		col := b.Collider
		if b.Closed {
			col = append(col, col[0])
		}
		for i, p := range col {
			if d := distTo(p, ref); d > tol {
				t.Errorf("%s: collider point %d is %v from the spline, over %v", sp.Name, i, d, tol)
			}
			if i > 0 {
				if d := distTo(lerp(col[i-1], p, 0.5), ref); d > tol {
					t.Errorf("%s: collider edge %d's middle is %v from the spline, over %v", sp.Name, i, d, tol)
				}
			}
		}
		if len(b.Collider) >= len(b.Outline) {
			t.Errorf("%s: collider kept %d of %d outline points", sp.Name, len(b.Collider), len(b.Outline))
		}
	}
	r := build(t, strings.Replace(platform, "corners:", "collider: {offset: 0.25}\ncorners:", 1))
	b := r.Splines[0]
	for i, p := range b.Collider {
		if inPolygon(p, b.Outline) || nearOutline(p, b.Outline, 0.2) {
			t.Errorf("offset collider point %d %v is not outside the outline", i, p)
		}
	}
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestPreview builds and draws the platform twice to the same bytes, and holds the small preview to a tolerant golden.
func TestPreview(t *testing.T) {
	a := encodePNG(t, build(t, platform).Preview(PreviewOptions{Collider: true}))
	b := encodePNG(t, build(t, platform).Preview(PreviewOptions{Collider: true}))
	if !bytes.Equal(a, b) {
		t.Fatal("two previews differ")
	}
	img := build(t, platform).Preview(PreviewOptions{Background: color.NRGBA{140, 190, 230, 255}})
	if w, h := img.Rect.Dx(), img.Rect.Dy(); w > 64 || h > 36 {
		t.Fatalf("preview is %dx%d, over the 64x36 golden limit", w, h)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "platform.png"), img, gametest.GoldenTolerance{Channel: 3, MaxRatio: 0.005})
}

var (
	gdNode = regexp.MustCompile(`(?m)^\[node name="([^"]+)" type="([^"]+)"(?: parent="([^"]+)")?\]$`)
	gdExt  = regexp.MustCompile(`(?m)^\[ext_resource type="Texture2D" path="([^"]+)" id="([^"]+)"\]$`)
)

// TestGodotScene checks the scene's resources, the fill, an edge Polygon2D per sprite listing every tile, corners, and a CollisionPolygon2D for a closed spline and segment shape for an open one.
func TestGodotScene(t *testing.T) {
	src := platform + `  - name: ledge
    points: [{pos: [8, 2]}, {pos: [11, 2]}]
`
	r := build(t, src)
	tex := func(i int) string { return r.Textures[i].Path }
	data := string(r.Godot("level", tex))
	if !strings.HasPrefix(data, "[gd_scene load_steps=") {
		t.Fatalf("not a scene:\n%s", data)
	}
	exts := gdExt.FindAllStringSubmatch(data, -1)
	subs := strings.Count(data, "[sub_resource ")
	m := regexp.MustCompile(`load_steps=(\d+)`).FindStringSubmatch(data)
	if steps, err := strconv.Atoi(m[1]); err != nil || steps != len(exts)+subs+1 {
		t.Errorf("load_steps %d, want %d ext and %d sub resources plus one", steps, len(exts), subs)
	}
	for _, e := range exts {
		if !strings.Contains(data, `ExtResource("`+e[2]+`")`) {
			t.Errorf("%s is never used", e[1])
		}
	}
	types := map[string]int{}
	for _, m := range gdNode.FindAllStringSubmatch(data, -1) {
		types[m[2]]++
	}
	if types["CollisionPolygon2D"] != 1 || types["CollisionShape2D"] != 1 || types["StaticBody2D"] != 2 || subs != 1 {
		t.Errorf("collision nodes %v, sub resources %d", types, subs)
	}
	tiles := 0
	for _, b := range r.Splines {
		for _, sg := range b.Segments {
			tiles += len(sg.Tiles)
		}
	}
	if got := strings.Count(data, "PackedInt32Array(") - 4; got != tiles {
		// Four more for the corners.
		t.Errorf("%d tile polygons, want %d", got, tiles)
	}
	if !strings.Contains(data, "[node name=\"Fill\" type=\"Polygon2D\" parent=\"hill\"]\ntexture_repeat = 2\n") {
		t.Error("the fill does not repeat its texture")
	}
	if !strings.Contains(data, `[node name="Edge_grass" type="Polygon2D" parent="hill"]`) || !strings.Contains(data, `[node name="Corner_corner" type="Polygon2D" parent="hill"]`) {
		t.Errorf("no grass edge or corner Polygon2D:\n%s", data)
	}
	// Every Polygon2D has as many UVs as points.
	for _, blk := range strings.Split(data, "\n\n") {
		if !strings.Contains(blk, `type="Polygon2D"`) {
			continue
		}
		pts, uvs := packedLen(blk, "polygon = "), packedLen(blk, "uv = ")
		if pts == 0 || pts != uvs {
			t.Errorf("Polygon2D with %d points and %d UVs:\n%s", pts, uvs, blk)
		}
	}
}

func packedLen(blk, key string) int {
	i := strings.Index(blk, key+"PackedVector2Array(")
	if i < 0 {
		return 0
	}
	rest := blk[i+len(key)+len("PackedVector2Array("):]
	rest = rest[:strings.Index(rest, ")")]
	return (strings.Count(rest, ",") + 1) / 2
}

// TestUnity checks the script keeps UnityEditor inside #if UNITY_EDITOR and the sidecar's meshes index their own vertices with a UV each.
func TestUnity(t *testing.T) {
	if lines := unitypackage.UnguardedEditorLines([]byte(UnityScript)); len(lines) > 0 {
		t.Errorf("UnityEditor outside #if UNITY_EDITOR on lines %v", lines)
	}
	for _, want := range []string{"PolygonCollider2D", "EdgeCollider2D", "MeshFilter", "TextureWrapMode.Repeat", "SaveAsPrefabAssetAndConnect"} {
		if !strings.Contains(UnityScript, want) {
			t.Errorf("the script never uses %s", want)
		}
	}
	r := build(t, platform+"  - name: ledge\n    points: [{pos: [8, 2]}, {pos: [11, 2]}]\n")
	data, err := r.Unity("level", func(i int) string { return r.Textures[i].Path })
	if err != nil {
		t.Fatal(err)
	}
	var doc unityDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Splines) != 2 || !doc.Splines[0].Closed || doc.Splines[1].Closed || !doc.Textures[0].Repeat {
		t.Fatalf("sidecar %s", data)
	}
	for _, s := range doc.Splines {
		if len(s.Collider) < 4 || len(s.Collider)%2 != 0 {
			t.Errorf("%s: collider %v", s.Name, s.Collider)
		}
		for _, p := range s.Parts {
			if len(p.Vertices) != len(p.UVs) || len(p.Triangles)%3 != 0 || len(p.Triangles) == 0 {
				t.Errorf("%s %s: %d vertex and %d uv numbers, %d indices", s.Name, p.Name, len(p.Vertices), len(p.UVs), len(p.Triangles))
			}
			for _, i := range p.Triangles {
				if i < 0 || 2*i >= len(p.Vertices) {
					t.Errorf("%s %s: index %d out of range", s.Name, p.Name, i)
				}
			}
		}
	}
}

// TestNSGoSceneLoads writes the shape as an NSGo Game scene beside its sprites, loads it through kiln's 2D loader, builds its physics with NSGo Game, one chain body per collider outline, and drops a ball on the flat top of a block, which must come to rest on it.
func TestNSGoSceneLoads(t *testing.T) {
	src := strings.Replace(platform, "splines:\n", `splines:
  - name: block
    closed: true
    points: [{pos: [10, 0]}, {pos: [10, 2]}, {pos: [16, 2]}, {pos: [16, 0]}]
`, 1)
	r := build(t, src)
	dir := t.TempDir()
	for name, img := range kit() {
		if err := os.WriteFile(filepath.Join(dir, name), encodePNG(t, img), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	data, err := r.NSGo("level", func(i int) string { return r.Textures[i].Path })
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "level.scene.yaml")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	s, ds, err := scene2d.Load2D(path)
	if err != nil {
		t.Fatalf("%v\n%v\n%s", err, ds, data)
	}
	if s.Built2D == nil {
		t.Fatalf("not loaded as a 2D scene: %v", ds)
	}
	polys, tiles := 0, 0
	for _, l := range s.Built2D.Layers {
		for _, o := range l.Objects {
			if o.Polygon != nil {
				polys++
				if o.Polygon.Texture.Empty() {
					t.Errorf("%s has no texture", o.ID)
				}
			}
		}
	}
	for _, b := range r.Splines {
		tiles += 1 + len(b.Corners)
		for _, sg := range b.Segments {
			tiles += len(sg.Tiles)
		}
	}
	if polys != tiles {
		t.Errorf("%d polygons, want %d", polys, tiles)
	}
	doc, err := sceneformat.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	built, err := sceneformat.Build(doc, nil)
	if err != nil {
		t.Fatal(err)
	}
	ps, err := sceneformat.BuildPhysics(built, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Each collider outline is one chain, which collider2d takes since NSGo Game 4116.
	if len(ps.RigidBodies2D) != len(r.Splines) {
		t.Fatalf("%d bodies, want one per spline, %d", len(ps.RigidBodies2D), len(r.Splines))
	}
	for id, rb := range ps.RigidBodies2D {
		if rb.Shape.Kind != physics.ShapeChain {
			t.Errorf("%s is a %v, want a chain", id, rb.Shape.Kind)
		}
	}
	ppu := r.PixelsPerUnit
	ox, oy := -r.Min[0]*ppu, r.Max[1]*ppu
	top := oy - 2*ppu
	ps.Rigid2D.GravityY = 600
	ball := physics.NewRigidCircle(float32(ox+13*ppu), float32(top-20), 3, 1)
	ps.Rigid2D.AddBody(ball)
	for range 240 {
		ps.Rigid2D.Step(time.Second / 60)
	}
	if got := float64(ball.Y); math.Abs(got-(top-3)) > 1 {
		t.Errorf("ball rests at y %v, want %v on the block's top", got, top-3)
	}
}
