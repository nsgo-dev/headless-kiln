package clitests11

import (
	"encoding/json"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/softraster"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo/core"
)

// tilesetAnimPart is one node of a test kit piece: boxes of one colour, and whether a clip scales it.
type tilesetAnimPart struct {
	name   string
	boxes  [][2]math3d.Vec3
	color  math3d.Vec4
	ripple bool
}

// writeTilesetPiece writes the parts as one model file; a part with ripple gets the clip ripple, which shrinks it to 40% across X and Z at 0.5 s and back at 1 s.
func writeTilesetPiece(t *testing.T, path string, parts []tilesetAnimPart) {
	t.Helper()
	root := scene3d.NewNode("main")
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{}}
	var anims []scenemodel.GLBAnimation
	for _, p := range parts {
		var m render3d.Mesh
		for _, bx := range p.boxes {
			tilesetBox(&m, bx[0], bx[1])
		}
		n := scene3d.NewNode(p.name)
		_ = root.AddChild(n)
		b.Objects[p.name] = n
		b.Drawables = append(b.Drawables, &scenemodel.Drawable{Node: n, Object: p.name, Parts: []scenemodel.Part{{Mesh: m, MaterialID: uint32(b.Materials), MeshID: uint32(b.Meshes), Material: scenemodel.Material{BaseColor: p.color, Roughness: 0.8}}}})
		b.Meshes++
		b.Materials++
		if p.ripple {
			anims = append(anims, scenemodel.GLBAnimation{Name: "ripple", Times: []float32{0, 0.5, 1}, Channels: []scenemodel.GLBChannel{{Node: n, Path: scenemodel.GLBPathScale, Scales: []math3d.Vec3{{X: 1, Y: 1, Z: 1}, {X: 0.4, Y: 1, Z: 0.4}, {X: 1, Y: 1, Z: 1}}}}})
		}
	}
	data, _, err := sceneexportglb.ExportGLB(b, anims)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestTilesetNSGoAnimationVariants renders the slab kit's blob set with an outer piece whose water plate ripples and two center variants, writes it with -nsgo, and loads it with NSGo Game's tileset loader: every tile drawing the outer piece plays two frames of 500 ms, the variants carry their weights beside the open-terrain tile and stay out of the terrain, and a 64x32 map drawn at 0 and 500 ms changes exactly in its animated cells. With KILN_TILESET_ANIM_PREVIEW set to a directory it writes the sheet and the map at both times there.
func TestTilesetNSGoAnimationVariants(t *testing.T) {
	dir := t.TempDir()
	kit := filepath.Join(dir, "kit")
	if err := os.Mkdir(kit, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTilesetKit(t, kit)
	const h, e = 0.5, 0.5 - tilesetInset
	box := func(x0, z0, x1, z1, y0, y1 float32) [2]math3d.Vec3 {
		return [2]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z1}}
	}
	grass := math3d.Vec4{X: 0.3, Y: 0.6, Z: 0.2, W: 1}
	writeTilesetPiece(t, filepath.Join(kit, "outer.glb"), []tilesetAnimPart{
		{name: "outer", boxes: [][2]math3d.Vec3{box(-h, -e, e, h, 0, 0.2)}, color: grass},
		{name: "water", boxes: [][2]math3d.Vec3{box(-h, -e+0.1, e-0.1, h, 0.2, 0.22)}, color: math3d.Vec4{X: 0.15, Y: 0.35, Z: 0.9, W: 1}, ripple: true},
	})
	slab := tilesetAnimPart{name: "slab", boxes: [][2]math3d.Vec3{box(-h, -h, h, h, 0, 0.2)}, color: grass}
	writeTilesetPiece(t, filepath.Join(kit, "center-flowers.glb"), []tilesetAnimPart{slab, {name: "flowers", boxes: [][2]math3d.Vec3{box(0.05, 0.05, 0.3, 0.3, 0.2, 0.25), box(-0.3, -0.25, -0.1, -0.05, 0.2, 0.25)}, color: math3d.Vec4{X: 0.95, Y: 0.85, Z: 0.2, W: 1}}})
	writeTilesetPiece(t, filepath.Join(kit, "center-rocks.glb"), []tilesetAnimPart{slab, {name: "rocks", boxes: [][2]math3d.Vec3{box(-0.3, 0.05, 0.05, 0.35, 0.2, 0.3)}, color: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.52, W: 1}}})

	sheetPath := filepath.Join(dir, "tiles", "ground.png")
	nsgoPath := filepath.Join(dir, "tiles", "ground.tileset.yaml")
	code, stdout, stderr := clitest1.RunCapture(t, "tileset", "-size", "16x16", "-ss", "1", "-frames", "2", "-weight", "center=4", "-weight", "center-flowers=0.5", "-nsgo", nsgoPath, "-json", "-o", sheetPath, kit)
	if code != clicore.ExitOK {
		t.Fatalf("tileset failed (%d): %s\n%s", code, stderr, stdout)
	}
	var doc clibakemaps.TilesetResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	tiles := tileset.Tiles(tileset.Blob)
	animated := func(i int) bool {
		return slices.ContainsFunc(tileset.Compose(tileset.Blob, tiles[i]), func(p tileset.Placement) bool { return p.Piece == tileset.Outer })
	}
	nAnimated := 0
	for i := range tiles {
		if animated(i) {
			nAnimated++
		}
	}
	cells := len(tiles) + 2 + nAnimated
	if doc.Count != 47 || doc.FrameMs != 500 || doc.Rows != (cells+7)/8 || len(doc.Variants) != 2 {
		t.Fatalf("report: count %d, frameMs %d, rows %d, variants %+v", doc.Count, doc.FrameMs, doc.Rows, doc.Variants)
	}
	if v := doc.Variants; v[0].ID != 47 || v[0].Name != "center-flowers" || v[0].Weight != 0.5 || v[1].ID != 48 || v[1].Name != "center-rocks" || v[1].Weight != 1 || v[0].Coverage < 0.99 || len(v[0].Frames) != 0 {
		t.Fatalf("variants %+v", v)
	}
	for i, td := range doc.Tiles {
		if animated(i) != (len(td.Frames) == 2) || len(td.Frames) == 2 && (td.Frames[0] != i || td.Frames[1] < 49 || td.Frames[1] >= cells) {
			t.Fatalf("tile %d (mask %d): frames %v", i, td.Mask, td.Frames)
		}
	}

	data, err := os.ReadFile(nsgoPath)
	if err != nil {
		t.Fatal(err)
	}
	tsDoc, err := gametilemap.ParseTileset(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if tsDoc.TileCount != cells {
		t.Fatalf("tile count %d, want %d", tsDoc.TileCount, cells)
	}
	byID := map[int]gametilemap.TileDoc{}
	for _, td := range tsDoc.Tiles {
		byID[td.ID] = td
	}
	center := slices.IndexFunc(tiles, func(t tileset.Tile) bool { return t.Mask == 0xff })
	if c := byID[center]; c.Name != "center" || c.Weight == nil || *c.Weight != 4 || c.Terrain != "ground" || len(c.Animation) != 0 {
		t.Fatalf("center tile %d: %+v", center, c)
	}
	for id, want := range map[int]float64{47: 0.5, 48: 1} {
		if v := byID[id]; v.Weight == nil || *v.Weight != want || v.Terrain != "" || len(v.Physics[tileset.NSGoPhysicsLayer].Shapes) == 0 {
			t.Fatalf("variant %d: %+v", id, v)
		}
	}
	for i, td := range doc.Tiles {
		got := byID[i].Animation
		if !animated(i) {
			if len(got) != 0 {
				t.Fatalf("still tile %d animates: %+v", i, got)
			}
			continue
		}
		want := []gametilemap.TileFrameDoc{{Tile: i, Duration: 500 * time.Millisecond}, {Tile: td.Frames[1], Duration: 500 * time.Millisecond}}
		if !slices.Equal(got, want) {
			t.Fatalf("tile %d animation %+v, want %+v", i, got, want)
		}
		if f := byID[td.Frames[1]]; f.Terrain != "" || len(f.Shapes) != 0 {
			t.Fatalf("frame tile %d joins the terrain or collides: %+v", td.Frames[1], f)
		}
	}

	f, err := os.Open(sheetPath)
	if err != nil {
		t.Fatal(err)
	}
	src, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	sheet := image.NewRGBA(src.Bounds())
	draw.Draw(sheet, sheet.Rect, src, image.Point{}, draw.Src)
	m := gametilemap.New(4, 2, 16, 16)
	ts, err := m.AddTilesetDoc(tsDoc, 1, gametilemap.TilesetAssets{Image: func(string) (core.ImageSource, error) { return core.ImageSource{Pixels: sheet}, nil }})
	if err != nil {
		t.Fatal(err)
	}
	if ts.TileProbability(47) != 0.5 || ts.TileProbability(48) != 1 || ts.TileProbability(uint32(center)) != 4 || len(ts.Animations) != nAnimated {
		t.Fatalf("loaded tileset: probabilities %v, %d animations", ts.TileProbabilities, len(ts.Animations))
	}
	inner := slices.IndexFunc(tiles, func(t tileset.Tile) bool { return t.Mask == tileset.BitN|tileset.BitE|tileset.BitS|tileset.BitW })
	edge := slices.IndexFunc(tiles, func(t tileset.Tile) bool { return t.Mask == tileset.BitN|tileset.BitS })
	tip := slices.IndexFunc(tiles, func(t tileset.Tile) bool { return t.Mask == tileset.BitN })
	ids := []int{0, center, 47, 48, edge, inner, tip, 0}
	gids := make([]uint32, len(ids))
	for i, id := range ids {
		gids[i] = uint32(id + 1)
	}
	m.Layers = append(m.Layers, gametilemap.NewTileLayer("ground", 4, 2, gids))
	frame := func() *image.RGBA {
		var d core.Drawing
		m.Draw(&d, nil)
		return softraster.RenderOps(64, 32, &d, softraster.Options{})
	}
	at0 := frame()
	m.Update(500 * time.Millisecond)
	at500 := frame()
	for k, id := range ids {
		r := image.Rect(k%4*16, k/4*16, k%4*16+16, k/4*16+16)
		changed, opaque := false, false
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				a, b := at0.RGBAAt(x, y), at500.RGBAAt(x, y)
				changed = changed || a != b
				opaque = opaque || a.A > 0
			}
		}
		if want := id < len(tiles) && animated(id); !opaque || changed != want {
			t.Errorf("cell %d (tile %d): drawn %v, changed %v between 0 and 500 ms", k, id, opaque, changed)
		}
	}

	if out := os.Getenv("KILN_TILESET_ANIM_PREVIEW"); out != "" {
		// Each image is drawn scale times larger on a dark ground, side by side with a gap of four of its pixels.
		const scale = 6
		enlarge := func(imgs ...*image.RGBA) *image.RGBA {
			w, h := imgs[0].Rect.Dx(), imgs[0].Rect.Dy()
			out := image.NewRGBA(image.Rect(0, 0, len(imgs)*(w+4)*scale-4*scale, h*scale))
			draw.Draw(out, out.Rect, &image.Uniform{color.RGBA{24, 26, 34, 255}}, image.Point{}, draw.Src)
			for i, img := range imgs {
				for y := range h * scale {
					for x := range w * scale {
						if c := img.RGBAAt(x/scale, y/scale); c.A > 0 {
							out.SetRGBA(i*(w+4)*scale+x, y, c)
						}
					}
				}
			}
			return out
		}
		for name, img := range map[string]*image.RGBA{"map-0ms-500ms.png": enlarge(at0, at500), "sheet.png": enlarge(sheet)} {
			w, err := os.Create(filepath.Join(out, name))
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(w, img); err != nil {
				t.Fatal(err)
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
		}
	}
}
