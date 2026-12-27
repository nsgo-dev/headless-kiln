package scenepagoda

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"math"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/quakemap"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// testMap is a Valve 220 level: TrenchBroom's default 128x128x32 brush as worldspawn, a door brush, a player start facing north, a light, and a spot light aimed at a target.
const testMap = `// Game: Quake
// Format: Valve
{
"classname" "worldspawn"
"mapversion" "220"
"message" "Test level"
{
( -64 -64 -16 ) ( -64 -63 -16 ) ( -64 -64 -15 ) wall [ 0 -1 0 -0 ] [ 0 0 -1 -0 ] -0 1 1
( -64 -64 -16 ) ( -64 -64 -15 ) ( -63 -64 -16 ) wall [ 1 0 0 -0 ] [ 0 0 -1 -0 ] -0 1 1
( -64 -64 -16 ) ( -63 -64 -16 ) ( -64 -63 -16 ) wall [ -1 0 0 -0 ] [ 0 -1 0 -0 ] -0 1 1
( 64 64 16 ) ( 64 65 16 ) ( 65 64 16 ) floor [ 1 0 0 8 ] [ 0 -1 0 16 ] 0 0.5 0.25
( 64 64 16 ) ( 65 64 16 ) ( 64 64 17 ) wall [ -1 0 0 -0 ] [ 0 0 -1 -0 ] -0 1 1
( 64 64 16 ) ( 64 64 17 ) ( 64 65 16 ) wall [ 0 1 0 -0 ] [ 0 0 -1 -0 ] -0 1 1
}
}
{
"classname" "func_door"
"speed" "100"
"targetname" "door1"
{
( 0 -8 16 ) ( 0 -7 16 ) ( 0 -8 17 ) door 0 0 0 1 1
( 0 -8 16 ) ( 0 -8 17 ) ( 1 -8 16 ) door 0 0 0 1 1
( 0 -8 16 ) ( 1 -8 16 ) ( 0 -7 16 ) door 0 0 0 1 1
( 8 8 112 ) ( 8 9 112 ) ( 9 8 112 ) door 0 0 0 1 1
( 8 8 112 ) ( 9 8 112 ) ( 8 8 113 ) door 0 0 0 1 1
( 8 8 112 ) ( 8 8 113 ) ( 8 9 112 ) clip 0 0 0 1 1
}
}
{
"classname" "info_player_start"
"origin" "32 0 40"
"angle" "90"
}
{
"classname" "light"
"origin" "0 0 96"
"light" "600"
"_color" "1 0.4 0"
}
{
"classname" "light"
"origin" "-32 0 96"
"target" "spot1"
"angle" "60"
}
{
"classname" "info_null"
"targetname" "spot1"
"origin" "-32 0 16"
}
`

func mapNear(a, b, eps float64) bool { return math.Abs(a-b) <= eps }

func TestReadMap(t *testing.T) {
	b, rep, err := ReadMap([]byte(testMap), MapOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Format != "mixed" || rep.Entities != 6 || rep.BrushEntities != 1 || rep.Brushes != 2 || rep.Faces != 12 || rep.Triangles != 24 || rep.Lights != 2 || rep.Materials != 4 {
		t.Fatalf("report %+v", rep)
	}
	// 128 x 32 x 128 units at 1/32 m, and the door reaching up to z 112.
	if !mapNear(rep.Size[0], 4, 1e-9) || !mapNear(rep.Size[1], 4, 1e-9) || !mapNear(rep.Size[2], 4, 1e-9) {
		t.Fatalf("size %v", rep.Size)
	}
	if len(rep.Nodes) != 2 || rep.Nodes[0].Name != "worldspawn" || rep.Nodes[1].Name != "func_door" || rep.Nodes[1].Properties[1] != (MapProperty{"speed", "100"}) {
		t.Fatalf("nodes %+v", rep.Nodes)
	}
	world := b.Drawables[0]
	if world.Object != "worldspawn" || world.Node.Name != "worldspawn_brush_0" || world.Node.Parent() != b.Objects["worldspawn"] {
		t.Fatalf("world drawable %q on %q", world.Object, world.Node.Name)
	}
	if len(world.Parts) != 2 || world.Parts[0].Material.Name != "wall" || world.Parts[1].Material.Name != "floor" {
		t.Fatalf("world parts %d", len(world.Parts))
	}
	// Six quads, each four corners with the face's outward normal, turned to Y up: Quake's +Z is +Y, its +Y is -Z.
	wantNormals := map[[3]float32]bool{{-1, 0, 0}: true, {0, 0, 1}: true, {0, -1, 0}: true, {0, 1, 0}: true, {0, 0, -1}: true, {1, 0, 0}: true}
	quads := 0
	for _, p := range world.Parts {
		m := p.Mesh
		if len(m.Positions) != len(m.Normals) || len(m.UVs) != len(m.Positions) || len(m.Indices) != len(m.Positions)/4*6 {
			t.Fatalf("part %s: %d positions, %d indices", p.Material.Name, len(m.Positions), len(m.Indices))
		}
		for q := 0; q < len(m.Positions); q += 4 {
			n := m.Normals[q]
			if !wantNormals[[3]float32{n.X, n.Y, n.Z}] {
				t.Fatalf("normal %v", n)
			}
			delete(wantNormals, [3]float32{n.X, n.Y, n.Z})
			quads++
		}
		for i := 0; i < len(m.Indices); i += 3 {
			a, bb, c := m.Positions[m.Indices[i]], m.Positions[m.Indices[i+1]], m.Positions[m.Indices[i+2]]
			if bb.Sub(a).Cross(c.Sub(a)).Dot(m.Normals[m.Indices[i]]) <= 0 {
				t.Fatalf("triangle %d of %s winds clockwise seen from outside", i/3, p.Material.Name)
			}
		}
	}
	if quads != 6 {
		t.Fatalf("%d quads", quads)
	}
	// The floor (Quake's top face, +Y here) maps (x, y) to ((x / 0.5 + 8) / 64, (-y / 0.25 + 16) / 64).
	floor := world.Parts[1].Mesh
	for i, p := range floor.Positions {
		qx, qy := float64(p.X)*32, -float64(p.Z)*32
		if !mapNear(float64(floor.UVs[i].X), (qx/0.5+8)/64, 1e-6) || !mapNear(float64(floor.UVs[i].Y), (-qy/0.25+16)/64, 1e-6) || !mapNear(float64(p.Y), 0.5, 1e-6) {
			t.Fatalf("floor corner %v uv %v", p, floor.UVs[i])
		}
	}
	door := b.Drawables[1]
	if door.Object != "func_door" || door.Parts[1].Material.Name != "clip" || door.Parts[1].Material.AlphaMode != render3d.AlphaBlend {
		t.Fatalf("door %q parts %d", door.Object, len(door.Parts))
	}
	if len(rep.Points) != 4 {
		t.Fatalf("points %+v", rep.Points)
	}
	start := rep.Points[0]
	if start.Name != "info_player_start" || start.Kind != quakemap.KindSpawn || start.Position != [3]float64{1, 1.25, 0} || !mapNear(start.Yaw, math.Pi, 1e-9) {
		t.Fatalf("player start %+v", start)
	}
	l := rep.Points[1].Light
	if rep.Points[1].Name != "light" || l == nil || l.Kind != "point" || l.Color != "#ff6600" || l.Intensity != 2 || l.Range != 18.75 {
		t.Fatalf("light %+v %+v", rep.Points[1], l)
	}
	spot := rep.Points[2]
	if spot.Name != "light_2" || spot.Light.Kind != "spot" || !mapNear(spot.Light.RotX, -math.Pi/2, 1e-9) || spot.Light.OuterCone != 30 {
		t.Fatalf("spot %+v %+v", spot, spot.Light)
	}
	if rep.Points[3].Kind != quakemap.KindMarker || len(b.Lights) != 2 || b.Lights[1].Doc.OuterCone == nil {
		t.Fatalf("marker %+v, %d lights", rep.Points[3], len(b.Lights))
	}
	// The spot shines straight down: its node turns -Z to -Y.
	if d := b.Lights[1].Node.WorldTransform().Rot.RotateVec3(math3d.Vec3{Z: -1}); !mapNear(float64(d.Y), -1, 1e-6) {
		t.Fatalf("spot direction %v", d)
	}
}

func TestConvertMapGLB(t *testing.T) {
	glb, rep, err := ConvertMap([]byte(testMap), MapOptions{Scale: 0.05})
	if err != nil {
		t.Fatal(err)
	}
	again, _, _ := ConvertMap([]byte(testMap), MapOptions{Scale: 0.05})
	if !bytes.Equal(glb, again) {
		t.Fatal("ConvertMap is not deterministic")
	}
	if rep.Scale != 0.05 || !mapNear(rep.Size[0], 6.4, 1e-9) {
		t.Fatalf("report %+v", rep)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, n := range doc.Nodes {
		names[n.Name] = true
	}
	for _, n := range []string{"worldspawn", "worldspawn_brush_0", "func_door", "func_door_brush_0", "light", "light_2"} {
		if !names[n] {
			t.Fatalf("GLB lacks node %q, has %v", n, names)
		}
	}
	if len(doc.Lights) != 2 || len(doc.Materials) != 4 {
		t.Fatalf("%d lights, %d materials", len(doc.Lights), len(doc.Materials))
	}
}

func TestReadMapTextures(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 32, 16))); err != nil {
		t.Fatal(err)
	}
	fsys := fstest.MapFS{"textures/floor.png": {Data: buf.Bytes()}}
	b, rep, err := ReadMap([]byte(testMap), MapOptions{Textures: fsys})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Textures[1] != (MapTexture{Name: "floor", Width: 32, Height: 16, Image: true}) || rep.Textures[0].Image {
		t.Fatalf("textures %+v", rep.Textures)
	}
	floor := b.Drawables[0].Parts[1]
	if floor.Material.BaseColorTexture == nil {
		t.Fatal("floor has no texture")
	}
	p, uv := floor.Mesh.Positions[0], floor.Mesh.UVs[0]
	if qx := float64(p.X) * 32; !mapNear(float64(uv.X), (qx/0.5+8)/32, 1e-6) {
		t.Fatalf("uv %v at %v for a 32-texel-wide texture", uv, p)
	}
}

func TestReadMapErrors(t *testing.T) {
	_, _, err := ReadMap([]byte("{\n\"classname\" \"worldspawn\"\n{\n( 0 0 0 ) ( 0 1 0 ) ( 1 0 0 ) tex 0 0 x 1 1\n}\n}\n"), MapOptions{})
	if err == nil || !strings.Contains(err.Error(), "line 4") {
		t.Fatalf("malformed map: %v", err)
	}
	if _, _, err := ReadMap([]byte(testMap), MapOptions{Scale: -1}); err == nil {
		t.Fatal("negative scale accepted")
	}
	if _, _, err := ReadMap([]byte("{\n\"classname\" \"worldspawn\"\n}\n"), MapOptions{}); err == nil {
		t.Fatal("a map without brushes converted")
	}
}

// mapProperties are the entity records kiln import writes beside the objects a converted map makes.
func mapObjects(rep MapReport) []MapObject {
	var objs []MapObject
	for _, n := range rep.Nodes {
		objs = append(objs, MapObject{ID: n.Name, Properties: n.Properties})
	}
	for _, p := range rep.Points {
		objs = append(objs, MapObject{ID: p.Name, Properties: p.Properties})
	}
	return objs
}

// TestMapRoundTrip reads the map into a scene and writes it back, checking every brush keeps its planes and textures, every entity its properties, and the output its bytes from run to run.
func TestMapRoundTrip(t *testing.T) {
	b, rep, err := ReadMap([]byte(testMap), MapOptions{})
	if err != nil {
		t.Fatal(err)
	}
	out, xrep, err := ExportMap(b, MapExportOptions{Objects: mapObjects(rep)})
	if err != nil {
		t.Fatal(err)
	}
	b2, _, _ := ReadMap([]byte(testMap), MapOptions{})
	again, _, _ := ExportMap(b2, MapExportOptions{Objects: mapObjects(rep)})
	if !bytes.Equal(out, again) {
		t.Fatal("ExportMap is not deterministic")
	}
	if xrep.Entities != 6 || xrep.BrushEntities != 1 || xrep.PointEntities != 4 || xrep.Brushes != 2 || xrep.Faces != 12 {
		t.Fatalf("export report %+v", xrep)
	}
	src, _ := quakemap.Parse([]byte(testMap))
	got, err := quakemap.Parse(out)
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if got.Format() != "valve220" || len(got.Entities) != len(src.Entities) {
		t.Fatalf("wrote %d entities in %s:\n%s", len(got.Entities), got.Format(), out)
	}
	for ei := range src.Entities {
		se, ge := &src.Entities[ei], &got.Entities[ei]
		for _, kv := range se.Props {
			if v, ok := ge.Get(kv.Key); !ok || v != kv.Value {
				t.Fatalf("entity %d %q = %q, want %q", ei, kv.Key, v, kv.Value)
			}
		}
		if len(se.Brushes) != len(ge.Brushes) {
			t.Fatalf("entity %d has %d brushes, want %d", ei, len(ge.Brushes), len(se.Brushes))
		}
		for bi := range se.Brushes {
			sp, _ := se.Brushes[bi].Polygons()
			if len(ge.Brushes[bi].Faces) != len(sp) {
				t.Fatalf("entity %d brush %d has %d faces, want %d", ei, bi, len(ge.Brushes[bi].Faces), len(sp))
			}
			for _, p := range sp {
				sf := se.Brushes[bi].Faces[p.Face]
				var match *quakemap.Face
				for fi := range ge.Brushes[bi].Faces {
					f := &ge.Brushes[bi].Faces[fi]
					if q, _ := f.Plane(); q.Normal.Sub(p.Plane.Normal).Len() < 1e-6 && mapNear(q.Dist, p.Plane.Dist, 1e-3) {
						match = f
					}
				}
				if match == nil || match.Texture != sf.Texture {
					t.Fatalf("entity %d brush %d lost plane %v (%s):\n%s", ei, bi, p.Plane, sf.Texture, out)
				}
				for _, v := range p.Points {
					s1, t1 := sf.Texel(v)
					s2, t2 := match.Texel(v)
					if !mapNear(s1, s2, 1e-2) || !mapNear(t1, t2, 1e-2) {
						t.Fatalf("texel at %v (%v, %v) became (%v, %v)", v, s1, t1, s2, t2)
					}
				}
			}
		}
	}
}

// lMesh is one mesh of two boxes in an L, sharing corners: not convex.
func lMesh() render3d.Mesh {
	var m render3d.Mesh
	box := func(lo, hi math3d.Vec3) {
		c := func(x, y, z int) math3d.Vec3 {
			return math3d.Vec3{X: []float32{lo.X, hi.X}[x], Y: []float32{lo.Y, hi.Y}[y], Z: []float32{lo.Z, hi.Z}[z]}
		}
		quads := [][4]math3d.Vec3{
			{c(0, 0, 0), c(0, 0, 1), c(0, 1, 1), c(0, 1, 0)},
			{c(1, 0, 0), c(1, 1, 0), c(1, 1, 1), c(1, 0, 1)},
			{c(0, 0, 0), c(1, 0, 0), c(1, 0, 1), c(0, 0, 1)},
			{c(0, 1, 0), c(0, 1, 1), c(1, 1, 1), c(1, 1, 0)},
			{c(0, 0, 0), c(0, 1, 0), c(1, 1, 0), c(1, 0, 0)},
			{c(0, 0, 1), c(1, 0, 1), c(1, 1, 1), c(0, 1, 1)},
		}
		for _, q := range quads {
			base := uint32(len(m.Positions))
			m.Positions = append(m.Positions, q[:]...)
			m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
		}
	}
	box(math3d.Vec3{}, math3d.Vec3{X: 2, Y: 1, Z: 1})
	box(math3d.Vec3{Y: 1}, math3d.Vec3{X: 1, Y: 2, Z: 1})
	return m
}

func TestExportMapRejectsNonConvex(t *testing.T) {
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ell")
	if err := root.AddChild(node); err != nil {
		t.Fatal(err)
	}
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: node, Object: "ell", Parts: []scenemodel.Part{{Mesh: lMesh(), Material: scenemodel.Material{Name: "brick"}}}}}}
	b.Layers = map[string]*scene3d.Node{"main": root}
	b.Objects = map[string]*scene3d.Node{"ell": node}
	_, _, err := ExportMap(b, MapExportOptions{})
	var me *MapMeshError
	if !errors.As(err, &me) || me.Object != "ell" || !errors.Is(err, quakemap.ErrNotConvex) {
		t.Fatalf("non-convex mesh: %v", err)
	}
	// A decomposition that splits the L at its corner writes two brushes, the texture kept.
	split := func(tris []quakemap.Tri) ([][]quakemap.Tri, error) {
		return [][]quakemap.Tri{tris[:12], tris[12:]}, nil
	}
	out, rep, err := ExportMap(b, MapExportOptions{Decompose: split})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Brushes != 2 || rep.Pieces != 2 || len(rep.Decomposed) != 1 || !strings.Contains(string(out), " brick [ ") {
		t.Fatalf("decomposed %+v\n%s", rep, out)
	}
}

// TestReadMapSocketClass reads a brush entity whose class is named like a socket, below which NSGo Game would draw nothing.
func TestReadMapSocketClass(t *testing.T) {
	b, _, err := ReadMap([]byte(strings.Replace(testMap, `"func_door"`, `"socket_door"`, 1)), MapOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Objects["socket-door"] == nil || b.Objects["socket_door"] != nil {
		t.Errorf("objects %v, want the door as socket-door", b.Objects)
	}
}
