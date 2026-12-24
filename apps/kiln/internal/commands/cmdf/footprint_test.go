package cmdf

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorcrowd"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/placement"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// footprintBoxes adds closed boxes, each from lo to hi, to a mesh.
func footprintBoxes(boxes ...[2]math3d.Vec3) render3d.Mesh {
	var m render3d.Mesh
	for _, b := range boxes {
		lo, hi := b[0], b[1]
		corner := func(x, y, z bool) math3d.Vec3 {
			v := lo
			if x {
				v.X = hi.X
			}
			if y {
				v.Y = hi.Y
			}
			if z {
				v.Z = hi.Z
			}
			return v
		}
		quads := [][4][3]bool{
			{{false, false, false}, {true, false, false}, {true, false, true}, {false, false, true}},
			{{false, true, false}, {false, true, true}, {true, true, true}, {true, true, false}},
			{{false, false, false}, {false, true, false}, {true, true, false}, {true, false, false}},
			{{false, false, true}, {true, false, true}, {true, true, true}, {false, true, true}},
			{{false, false, false}, {false, false, true}, {false, true, true}, {false, true, false}},
			{{true, false, false}, {true, true, false}, {true, true, true}, {true, false, true}},
		}
		for _, q := range quads {
			base := uint32(len(m.Positions))
			for _, c := range q {
				m.Positions = append(m.Positions, corner(c[0], c[1], c[2]))
				m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			}
			m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
		}
	}
	return m
}

// footprintGLB writes a model of mesh to dir/name.glb, with a socket empty node as kiln socket adds one at each door position, facing +Z.
func footprintGLB(t *testing.T, dir, name string, mesh render3d.Mesh, doors map[string]math3d.Vec3) string {
	t.Helper()
	root := scene3d.NewNode("root")
	n := scene3d.NewNode(name)
	if err := n.SetParent(root, false); err != nil {
		t.Fatal(err)
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: n},
		Drawables: []*scenemodel.Drawable{{Node: n, Object: name, Parts: []scenemodel.Part{{
			MeshID: 1, MaterialID: 1, Mesh: mesh,
			Material: scenemodel.Material{Name: "wall", BaseColor: math3d.Vec4{X: 0.8, Y: 0.7, Z: 0.6, W: 1}, Roughness: 0.8},
		}}}},
		Meshes: 1, Materials: 1,
	}
	b, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	var specs []authormeshislands.SocketSpec
	for id, pos := range doors {
		specs = append(specs, authormeshislands.SocketSpec{Name: id, LocalPosition: [3]float64{float64(pos.X), float64(pos.Y), float64(pos.Z)}})
	}
	if len(specs) > 0 {
		if b, _, err = authorcrowd.UpsertSockets(b, specs); err != nil {
			t.Fatal(err)
		}
	}
	p := filepath.Join(dir, name+".glb")
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func runFootprint(t *testing.T, wantCode int, args ...string) footprintResult {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"footprint", "-json"}, args...), strings.NewReader(""), &stdout, &stderr)
	var doc footprintResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("footprint %v: %v\n%s\n%s", args, err, stdout.String(), stderr.String())
	}
	if code != wantCode {
		t.Fatalf("footprint %v: exit %d, want %d: %s %+v\n%s", args, code, wantCode, doc.Error, doc.Diagnostics, stderr.String())
	}
	return doc
}

func TestFootprintModelsMergeIntoDocument(t *testing.T) {
	dir := t.TempDir()
	house := footprintGLB(t, dir, "house", footprintBoxes([2]math3d.Vec3{{X: -1.5, Z: -1.5}, {X: 1.5, Y: 2, Z: 0.5}}), map[string]math3d.Vec3{"Door_Front": {Z: 0.5}})
	corner := footprintGLB(t, dir, "corner", footprintBoxes(
		[2]math3d.Vec3{{}, {X: 2, Y: 1, Z: 1}},
		[2]math3d.Vec3{{Z: 1}, {X: 1, Y: 1, Z: 2}},
	), nil)
	out := filepath.Join(dir, "out", "footprints.yaml")
	preview := filepath.Join(dir, "out", "preview.png")

	doc := runFootprint(t, ExitOK, house, "-o", out, "-forbids", "water", "-preview", preview)
	if len(doc.Footprints) != 1 {
		t.Fatalf("footprints %+v", doc.Footprints)
	}
	f := doc.Footprints[0]
	if !slices.Equal(f.Mask, []string{"xxx", "xxx"}) || f.Pivot != [2]int{1, 1} || len(f.Adjacent) != 0 || !reflect.DeepEqual(f.Entrances, []footprintGate{{Cell: [2]int{1, 2}, Requires: []string{"road"}}}) || !slices.Equal(f.Forbids, []string{"water"}) {
		t.Fatalf("house footprint %+v", f)
	}
	if len(f.Doors) != 1 || f.Doors[0].Name != "Door_Front" || f.Doors[0].Front != [2]int{0, 1} {
		t.Fatalf("house doors %+v, want Door_Front opening onto (0,1)", f.Doors)
	}
	if !slices.Equal(f.Rotations, []int{0, 1, 2, 3}) {
		t.Fatalf("house rotations %v", f.Rotations)
	}
	if img, err := os.Open(preview); err != nil {
		t.Fatal(err)
	} else {
		cfg, err := png.DecodeConfig(img)
		img.Close()
		if err != nil || cfg.Width != 4*24 || cfg.Height != 4*24 {
			t.Fatalf("preview %+v %v, want 96x96", cfg, err)
		}
	}

	doc = runFootprint(t, ExitOK, corner, "-o", out, "-align", "corner", "-pivot", "bottom-center")
	if f := doc.Footprints[0]; !slices.Equal(f.Mask, []string{"xx", "x."}) || f.Pivot != [2]int{0, 1} || len(f.Doors) != 0 || len(f.Adjacent) != 0 {
		t.Fatalf("corner footprint %+v", f)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := placement.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(parsed.Footprints) != 2 || parsed.Footprints[0].Name != "corner" || parsed.Footprints[1].Name != "house" {
		t.Fatalf("document footprints %+v, want corner and house kept, sorted", parsed.Footprints)
	}

	tags := filepath.Join(dir, "tags.yaml")
	if err := os.WriteFile(tags, []byte("house: {requires: [grass]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc = runFootprint(t, ExitOK, house, "-o", out, "-tags", tags)
	if !slices.Equal(doc.Replaced, []string{"house"}) || !slices.Equal(doc.Footprints[0].Requires, []string{"grass"}) {
		t.Fatalf("rerun replaced %v requires %v", doc.Replaced, doc.Footprints[0].Requires)
	}
	again, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc = runFootprint(t, ExitOK, house, "-o", out, "-tags", tags)
	if third, _ := os.ReadFile(out); string(third) != string(again) {
		t.Fatalf("rerunning changed the document:\n%s\n%s", again, third)
	}
}

func TestFootprintSpriteAndRefusals(t *testing.T) {
	dir := t.TempDir()
	img := image.NewNRGBA(image.Rect(0, 0, 32, 48))
	for y := 16; y < 48; y++ {
		for x := range 32 {
			img.SetNRGBA(x, y, color.NRGBA{90, 140, 60, 255})
		}
	}
	sprite := filepath.Join(dir, "hedge.png")
	f, err := os.Create(sprite)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	f.Close()
	doc := runFootprint(t, ExitOK, "-sprite", "-sprite-cell", "16", "-sprite-base", "16", sprite)
	if fp := doc.Footprints[0]; fp.Name != "hedge" || !slices.Equal(fp.Mask, []string{"xx"}) || !strings.Contains(doc.Document, "name: hedge") {
		t.Fatalf("sprite footprint %+v document %q", fp, doc.Document)
	}
	runFootprint(t, ExitUsage, sprite)
	runFootprint(t, ExitUsage, "-sprite", "-cell", "2", sprite)

	empty := footprintGLB(t, dir, "post", footprintBoxes([2]math3d.Vec3{{X: -0.05, Z: -0.05}, {X: 0.05, Y: 3, Z: 0.05}}), nil)
	out := filepath.Join(dir, "never.yaml")
	doc = runFootprint(t, ExitFailed, empty, "-o", out)
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeFootprintEmpty || doc.Diagnostics[0].File != empty {
		t.Fatalf("diagnostics %+v", doc.Diagnostics)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("a failed run wrote the document: %v", err)
	}
}
