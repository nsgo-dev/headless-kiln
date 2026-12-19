package clitests8

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/quakemap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/spawns"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// testQuakeMap is a small TrenchBroom level: a Valve 220 floor slab, a classic-format door, a player start facing north, a light and a monster.
const testQuakeMap = `// Game: Quake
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
{
( 0 -8 16 ) ( 0 -7 16 ) ( 0 -8 17 ) door 0 0 0 1 1
( 0 -8 16 ) ( 0 -8 17 ) ( 1 -8 16 ) door 0 0 0 1 1
( 0 -8 16 ) ( 1 -8 16 ) ( 0 -7 16 ) door 0 0 0 1 1
( 8 8 112 ) ( 8 9 112 ) ( 9 8 112 ) door 0 0 0 1 1
( 8 8 112 ) ( 9 8 112 ) ( 8 8 113 ) door 0 0 0 1 1
( 8 8 112 ) ( 8 8 113 ) ( 8 9 112 ) door 15 0 0 1 1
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
"light" "450"
}
{
"classname" "monster_ogre"
"origin" "-32 -32 40"
"angle" "180"
"spawnflags" "256"
}
`

// sameBrushes fails t unless every entity of got holds the brushes of want in order, each plane within tolerance with its texture, and every property of want.
func sameBrushes(t *testing.T, want, got *quakemap.Map, out []byte) {
	t.Helper()
	if len(got.Entities) != len(want.Entities) {
		t.Fatalf("%d entities, want %d:\n%s", len(got.Entities), len(want.Entities), out)
	}
	for ei := range want.Entities {
		we, ge := &want.Entities[ei], &got.Entities[ei]
		for _, kv := range we.Props {
			if v, _ := ge.Get(kv.Key); v != kv.Value {
				t.Fatalf("entity %d %q = %q, want %q:\n%s", ei, kv.Key, v, kv.Value, out)
			}
		}
		if len(ge.Brushes) != len(we.Brushes) {
			t.Fatalf("entity %d: %d brushes, want %d", ei, len(ge.Brushes), len(we.Brushes))
		}
		for bi := range we.Brushes {
			polys, _ := we.Brushes[bi].Polygons()
			if len(ge.Brushes[bi].Faces) != len(polys) {
				t.Fatalf("entity %d brush %d: %d faces, want %d", ei, bi, len(ge.Brushes[bi].Faces), len(polys))
			}
			for _, p := range polys {
				found := false
				for _, f := range ge.Brushes[bi].Faces {
					q, _ := f.Plane()
					if q.Normal.Sub(p.Plane.Normal).Len() < 1e-6 && math.Abs(q.Dist-p.Plane.Dist) < 1e-3 && f.Texture == we.Brushes[bi].Faces[p.Face].Texture {
						found = true
					}
				}
				if !found {
					t.Fatalf("entity %d brush %d lost plane %v:\n%s", ei, bi, p.Plane, out)
				}
			}
		}
	}
}

// TestQuakeMapConvertImportExport converts a .map to a .glb, imports it into a scene and exports the scene back to a .map with the same brushes and entities, byte for byte the same each time.
func TestQuakeMapConvertImportExport(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "e1m0.map")
	if err := os.WriteFile(in, []byte(testQuakeMap), 0o644); err != nil {
		t.Fatal(err)
	}
	code, st, stderr := clitest1.RunCapture(t, "convert", in, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("convert: exit %d\n%s\n%s", code, st, stderr)
	}
	var conv cliassemble3.ConvertResult
	clitest1.DecodeOne(t, st, &conv)
	if r := conv.Map; r == nil || r.Brushes != 2 || r.BrushEntities != 1 || r.Lights != 1 || len(r.Points) != 3 || r.Format != "mixed" {
		t.Fatalf("convert report %+v", conv.Map)
	}
	if r := conv.Map; r.Points[0].Kind != string(spawns.KindSpawn) || r.Points[2].Kind != quakemap.KindMarker {
		t.Fatalf("point kinds %+v", r.Points)
	}
	data, err := os.ReadFile(conv.Output)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, n := range doc.Nodes {
		names = append(names, n.Name)
	}
	for _, n := range []string{"worldspawn", "func_door", "info_player_start", "light", "monster_ogre"} {
		if !slices.Contains(names, n) {
			t.Fatalf("GLB nodes %v lack %q", names, n)
		}
	}
	if len(doc.Lights) != 1 {
		t.Fatalf("%d lights", len(doc.Lights))
	}

	// The scene import writes draws the level where the map puts it, with an object per entity.
	scenePath := filepath.Join(dir, "e1m0.scene.yaml")
	code, st, stderr = clitest1.RunCapture(t, "import", in, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("import: exit %d\n%s\n%s", code, st, stderr)
	}
	var imp clibakemaps.ImportResult
	clitest1.DecodeOne(t, st, &imp)
	if imp.Map == nil || imp.Offset != (scenecore2.Vec{}) || imp.Bounds == nil || math.Abs(float64(imp.Bounds.Min[1])+0.5) > 1e-4 {
		t.Fatalf("import %+v bounds %+v", imp.Map, imp.Bounds)
	}
	yaml, _ := os.ReadFile(scenePath)
	for _, want := range []string{"modelNode: \"func_door\"", "groups: [\"kiln_spawn\"]", "\"speed\": \"100\"", "kind: point", "id: monster_ogre"} {
		if !strings.Contains(string(yaml), want) {
			t.Fatalf("scene lacks %q:\n%s", want, yaml)
		}
	}
	if strings.Contains(string(yaml), "id: ground") {
		t.Fatalf("a .map import added a floor:\n%s", yaml)
	}
	sc, ds, err := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{})
	if err != nil || sc.Built == nil {
		t.Fatalf("load imported scene: %v %v", err, ds)
	}
	if n := sc.Built.Objects["info_player_start"]; n == nil || math.Abs(float64(n.WorldTransform().Pos.Y)-1.25) > 1e-6 {
		t.Fatalf("player start node %v", n)
	}

	out := filepath.Join(dir, "back.map")
	code, st, stderr = clitest1.RunCapture(t, "export", scenePath, "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export: exit %d\n%s\n%s", code, st, stderr)
	}
	var exp clibakemaps.ExportResult
	clitest1.DecodeOne(t, st, &exp)
	if exp.Format != "map" || exp.Map == nil || exp.Map.Brushes != 2 || exp.Map.PointEntities != 3 {
		t.Fatalf("export %+v", exp.Map)
	}
	back, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	src, _ := quakemap.Parse([]byte(testQuakeMap))
	got, err := quakemap.Parse(back)
	if err != nil {
		t.Fatalf("%v\n%s", err, back)
	}
	sameBrushes(t, src, got, back)
	again := filepath.Join(dir, "again.map")
	if code, st, stderr = clitest1.RunCapture(t, "export", scenePath, "-o", again); code != clicore.ExitOK {
		t.Fatalf("export again: exit %d\n%s\n%s", code, st, stderr)
	}
	if b, _ := os.ReadFile(again); !bytes.Equal(b, back) {
		t.Fatal("export -o .map is not deterministic")
	}
}

func TestQuakeMapFlagsAndErrors(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.map")
	if err := os.WriteFile(bad, []byte("{\n\"classname\" \"worldspawn\"\n{\n( 0 0 0 ) ( 0 1 0 ) ( 1 0 0 ) tex 0 0 0 1\n}\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, st, _ := clitest1.RunCapture(t, "convert", bad, "-json")
	if code == clicore.ExitOK || !strings.Contains(st, "line 5") {
		t.Fatalf("malformed map: exit %d\n%s", code, st)
	}
	if code, _, stderr := clitest1.RunCapture(t, "convert", filepath.Join(dir, "x.glb"), "-map-scale", "0.1"); code != clicore.ExitUsage || !strings.Contains(stderr, "-map-scale applies only") {
		t.Fatalf("-map-scale on a .glb: exit %d %s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "convert", bad, "-map-scale", "-1"); code != clicore.ExitUsage {
		t.Fatalf("negative -map-scale: exit %d %s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "import", bad, "-unit", "cm"); code != clicore.ExitUsage || !strings.Contains(stderr, "-unit and -up do not apply to a .map") {
		t.Fatalf("-unit on a .map: exit %d %s", code, stderr)
	}
}

// TestExportGreyboxMap exports box and cylinder primitives as brushes, rejects a non-convex model without -decompose and splits it with it.
func TestExportGreyboxMap(t *testing.T) {
	dir := t.TempDir()
	// An L of two unit boxes in one OBJ mesh.
	obj := "v 0 0 0\nv 2 0 0\nv 2 1 0\nv 1 1 0\nv 1 2 0\nv 0 2 0\nv 0 0 1\nv 2 0 1\nv 2 1 1\nv 1 1 1\nv 1 2 1\nv 0 2 1\n" +
		"f 1 6 5 4\nf 1 4 3 2\nf 7 8 9 10\nf 7 10 11 12\nf 1 2 8 7\nf 2 3 9 8\nf 3 4 10 9\nf 4 5 11 10\nf 5 6 12 11\nf 6 1 7 12\n"
	if err := os.WriteFile(filepath.Join(dir, "ell.obj"), []byte(obj), 0o644); err != nil {
		t.Fatal(err)
	}
	box := `version: 4
name: Greybox
layers:
  - name: main
    objects:
      - id: slab
        "y": -0.25
        scaleX: 8
        scaleY: 0.5
        scaleZ: 8
        mesh: box
      - id: pillar
        x: 2
        "y": 1
        mesh: cylinder
      - id: tilted
        x: -2
        "y": 1
        rotY: 0.4
        mesh: box
`
	scenePath := filepath.Join(dir, "greybox.scene.yaml")
	if err := os.WriteFile(scenePath, []byte(box), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "greybox.map")
	code, st, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", out, "-map-scale", "0.0625", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export: exit %d\n%s\n%s", code, st, stderr)
	}
	var exp clibakemaps.ExportResult
	clitest1.DecodeOne(t, st, &exp)
	data, _ := os.ReadFile(out)
	m, err := quakemap.Parse(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if exp.Map.Brushes != 3 || len(m.Entities) != 1 || len(m.Entities[0].Brushes) != 3 || len(m.Entities[0].Brushes[0].Faces) != 6 || len(m.Entities[0].Brushes[2].Faces) != 6 {
		t.Fatalf("export %+v:\n%s", exp.Map, data)
	}
	// The slab spans 8 x 0.5 x 8 m, 128 x 128 x 8 units at 1/16 m, its top at z 0.
	polys, err := m.Entities[0].Brushes[0].Polygons()
	if err != nil {
		t.Fatal(err)
	}
	lo, hi := quakemap.Vec3{1e9, 1e9, 1e9}, quakemap.Vec3{-1e9, -1e9, -1e9}
	for _, p := range polys {
		for _, v := range p.Points {
			for k := range 3 {
				lo[k], hi[k] = math.Min(lo[k], v[k]), math.Max(hi[k], v[k])
			}
		}
	}
	if lo.Sub(quakemap.Vec3{-64, -64, -8}).Len() > 1e-3 || hi.Sub(quakemap.Vec3{64, 64, 0}).Len() > 1e-3 {
		t.Fatalf("slab spans %v..%v", lo, hi)
	}

	ell := strings.Replace(box, "        mesh: cylinder\n", "        model: ell.obj\n", 1)
	if err := os.WriteFile(scenePath, []byte(ell), 0o644); err != nil {
		t.Fatal(err)
	}
	code, st, _ = clitest1.RunCapture(t, "export", scenePath, "-o", out, "-json")
	if code == clicore.ExitOK || !strings.Contains(st, "pillar") || !strings.Contains(st, "-decompose") {
		t.Fatalf("non-convex export: exit %d\n%s", code, st)
	}
	code, st, stderr = clitest1.RunCapture(t, "export", scenePath, "-o", out, "-decompose", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("export -decompose: exit %d\n%s\n%s", code, st, stderr)
	}
	exp = clibakemaps.ExportResult{}
	clitest1.DecodeOne(t, st, &exp)
	if exp.Map.Pieces < 2 || !slices.Equal(exp.Map.Decomposed, []string{"pillar"}) {
		t.Fatalf("decomposed %+v", exp.Map)
	}
	if code, _, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", filepath.Join(dir, "x.glb"), "-decompose"); code != clicore.ExitUsage || !strings.Contains(stderr, "apply only to a .map") {
		t.Fatalf("-decompose with a .glb: exit %d %s", code, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "export", scenePath, "-o", out, "-fps", "24"); code != clicore.ExitUsage || !strings.Contains(stderr, "does not apply to a .map") {
		t.Fatalf("-fps with a .map: exit %d %s", code, stderr)
	}
}
