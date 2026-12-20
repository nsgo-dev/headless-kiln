package clitests11

import (
	"encoding/json"
	"encoding/xml"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// tilesetInset is how far the test kit pulls the terrain's border in from a cell's side.
const tilesetInset = 0.2

// tilesetBox appends an axis-aligned box from lo to hi to m.
func tilesetBox(m *render3d.Mesh, lo, hi math3d.Vec3) {
	faces := []struct {
		n math3d.Vec3
		v [4]math3d.Vec3
	}{
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: hi.X, Y: lo.Y, Z: hi.Z}, {X: hi.X, Y: lo.Y, Z: lo.Z}, {X: hi.X, Y: hi.Y, Z: lo.Z}, {X: hi.X, Y: hi.Y, Z: hi.Z}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: lo.X, Y: lo.Y, Z: lo.Z}, {X: lo.X, Y: lo.Y, Z: hi.Z}, {X: lo.X, Y: hi.Y, Z: hi.Z}, {X: lo.X, Y: hi.Y, Z: lo.Z}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: lo.X, Y: hi.Y, Z: hi.Z}, {X: hi.X, Y: hi.Y, Z: hi.Z}, {X: hi.X, Y: hi.Y, Z: lo.Z}, {X: lo.X, Y: hi.Y, Z: lo.Z}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: lo.X, Y: lo.Y, Z: lo.Z}, {X: hi.X, Y: lo.Y, Z: lo.Z}, {X: hi.X, Y: lo.Y, Z: hi.Z}, {X: lo.X, Y: lo.Y, Z: hi.Z}}},
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: lo.X, Y: lo.Y, Z: hi.Z}, {X: hi.X, Y: lo.Y, Z: hi.Z}, {X: hi.X, Y: hi.Y, Z: hi.Z}, {X: lo.X, Y: hi.Y, Z: hi.Z}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: hi.X, Y: lo.Y, Z: lo.Z}, {X: lo.X, Y: lo.Y, Z: lo.Z}, {X: lo.X, Y: hi.Y, Z: lo.Z}, {X: hi.X, Y: hi.Y, Z: lo.Z}}},
	}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for _, v := range f.v {
			m.Positions = append(m.Positions, v)
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
}

// writeTilesetKit writes a raised-slab kit, each piece the terrain eroded by tilesetInset where its neighbours are outside, into dir.
func writeTilesetKit(t *testing.T, dir string) {
	t.Helper()
	const h, e = 0.5, 0.5 - tilesetInset
	box := func(x0, z0, x1, z1 float32) [2]math3d.Vec3 {
		return [2]math3d.Vec3{{X: x0, Z: z0}, {X: x1, Y: 0.2, Z: z1}}
	}
	pieces := map[string][][2]math3d.Vec3{
		"center": {box(-h, -h, h, h)},
		"edge":   {box(-h, -e, h, h)},
		"outer":  {box(-h, -e, e, h)},
		"inner":  {box(-h, -e, h, h), box(-h, -h, e, -e)},
	}
	for name, boxes := range pieces {
		var m render3d.Mesh
		for _, b := range boxes {
			tilesetBox(&m, b[0], b[1])
		}
		root := scene3d.NewNode("main")
		n := scene3d.NewNode(name)
		_ = root.AddChild(n)
		b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: n, Object: name, Parts: []scenemodel.Part{{
			Mesh:     m,
			Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 0.3, Y: 0.6, Z: 0.2, W: 1}, Roughness: 0.8},
		}}}}, Meshes: 1, Materials: 1}
		b.Layers = map[string]*scene3d.Node{"main": root}
		b.Objects = map[string]*scene3d.Node{name: n}
		data, _, err := sceneexportglb.ExportGLB(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".glb"), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// tilesetTruth erodes the terrain around a blob tile by tilesetInset: (x, z) is terrain when every cell the square of half-size tilesetInset around it touches is terrain.
func tilesetTruth(mask int, x, z float64) bool {
	dirs := [8][2]int{{0, -1}, {1, -1}, {1, 0}, {1, 1}, {0, 1}, {-1, 1}, {-1, 0}, {-1, -1}}
	for _, dx := range []float64{-tilesetInset, tilesetInset} {
		for _, dz := range []float64{-tilesetInset, tilesetInset} {
			i, j := int(math.Floor(x+dx+0.5)), int(math.Floor(z+dz+0.5))
			if i == 0 && j == 0 {
				continue
			}
			for b, d := range dirs {
				if d == [2]int{i, j} && mask&(1<<b) == 0 {
					return false
				}
			}
		}
	}
	return true
}

func decodeTilesetSheet(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	n := image.NewNRGBA(img.Bounds())
	for y := range img.Bounds().Dy() {
		for x := range img.Bounds().Dx() {
			n.Set(x, y, img.At(x, y))
		}
	}
	return n
}

// TestTilesetBlobTopDown renders the 47-tile blob set of the slab kit straight down and holds every pixel of every cell to the terrain its neighbour mask stands for, then reads the Godot and Tiled files back.
func TestTilesetBlobTopDown(t *testing.T) {
	dir := t.TempDir()
	kit := filepath.Join(dir, "kit")
	if err := os.Mkdir(kit, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTilesetKit(t, kit)
	out := filepath.Join(dir, "sheet", "ground.png")
	tres := filepath.Join(dir, "godot", "ground.tres")
	tsxPath := filepath.Join(dir, "sheet", "ground.tsx")
	code, stdout, stderr := clitest1.RunCapture(t, "tileset", "-size", "16x16", "-ss", "1", "-godot", tres, "-tiled", tsxPath, "-json", "-o", out, kit)
	if code != clicore.ExitOK {
		t.Fatalf("tileset failed (%d): %s\n%s", code, stderr, stdout)
	}
	var doc clibakemaps.TilesetResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout)
	}
	if !doc.OK || doc.Count != 47 || doc.Columns != 8 || doc.Rows != 6 || len(doc.Tiles) != 47 || doc.Device != "cpu" {
		t.Fatalf("unexpected report: ok=%v count=%d %dx%d tiles=%d device=%q", doc.OK, doc.Count, doc.Columns, doc.Rows, len(doc.Tiles), doc.Device)
	}

	sheet := decodeTilesetSheet(t, out)
	if got := sheet.Bounds().Size(); got != (image.Point{X: 128, Y: 96}) {
		t.Fatalf("sheet is %v, want 128x96", got)
	}
	tiles := tileset.Tiles(tileset.Blob)
	for i, tile := range tiles {
		td := doc.Tiles[i]
		if td.Mask != tile.Mask || td.Col != i%8 || td.Row != i/8 || td.Coverage <= 0 {
			t.Errorf("tile %d report = %+v", i, td)
		}
		bad := 0
		for py := range 16 {
			for px := range 16 {
				x, z := (float64(px)+0.5)/16-0.5, (float64(py)+0.5)/16-0.5
				opaque := sheet.NRGBAAt(td.Col*16+px, td.Row*16+py).A >= 128
				if opaque != tilesetTruth(tile.Mask, x, z) {
					bad++
				}
			}
		}
		if bad > 0 {
			t.Errorf("tile %d (mask %d, %s): %d of 256 pixels differ from its neighbours", i, tile.Mask, td.Pieces, bad)
		}
	}

	var meta clibakemaps.TilesetMeta
	data, err := os.ReadFile(doc.Metadata)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &meta); err != nil || len(meta.Tiles) != 47 || meta.Image != "ground.png" {
		t.Fatalf("metadata %s: %v, %d tiles, image %q", doc.Metadata, err, len(meta.Tiles), meta.Image)
	}

	godot, err := os.ReadFile(tres)
	if err != nil {
		t.Fatal(err)
	}
	gs := string(godot)
	if !strings.Contains(gs, `path="../sheet/ground.png"`) || strings.Count(gs, "/terrain_set = 0\n") != 47 || !strings.Contains(gs, "terrain_set_0/mode = 0\n") {
		t.Errorf("unexpected Godot TileSet:\n%s", gs)
	}
	var tsx struct {
		TileCount int `xml:"tilecount,attr"`
		Image     struct {
			Source string `xml:"source,attr"`
		} `xml:"image"`
		Wangsets []struct {
			Type  string `xml:"type,attr"`
			Tiles []struct {
				WangID string `xml:"wangid,attr"`
			} `xml:"wangtile"`
		} `xml:"wangsets>wangset"`
	}
	data, err = os.ReadFile(tsxPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := xml.Unmarshal(data, &tsx); err != nil {
		t.Fatal(err)
	}
	if tsx.TileCount != 47 || tsx.Image.Source != "ground.png" || len(tsx.Wangsets) != 1 || tsx.Wangsets[0].Type != "mixed" || len(tsx.Wangsets[0].Tiles) != 47 {
		t.Errorf("unexpected Tiled tileset: %+v", tsx)
	}
}

// TestTilesetWangCornerIso renders the 16-tile corner set in 2:1 isometric: the tile with no terrain stays empty, the full tile's floor diamond sits along the bottom of its cell, and each tile covers more as it gains corners.
func TestTilesetWangCornerIso(t *testing.T) {
	dir := t.TempDir()
	writeTilesetKit(t, dir)
	out := filepath.Join(dir, "iso.png")
	code, stdout, stderr := clitest1.RunCapture(t, "tileset", "-layout", "wang-corner", "-view", "iso", "-size", "32x24", "-ss", "1", "-json", "-o", out, dir)
	if code != clicore.ExitOK {
		t.Fatalf("tileset failed (%d): %s\n%s", code, stderr, stdout)
	}
	var doc clibakemaps.TilesetResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Count != 16 || doc.Columns != 4 || doc.Rows != 4 {
		t.Fatalf("unexpected report: %+v", doc.TilesetMeta)
	}
	sheet := decodeTilesetSheet(t, out)
	if got := sheet.Bounds().Size(); got != (image.Point{X: 128, Y: 96}) {
		t.Fatalf("sheet is %v, want 128x96", got)
	}
	if c := doc.Tiles[0].Coverage; c != 0 {
		t.Errorf("empty tile coverage = %v", c)
	}
	full := doc.Tiles[15]
	if full.Corners != "ne,se,sw,nw" {
		t.Fatalf("tile 15 corners = %q", full.Corners)
	}
	x0, y0 := full.Col*32, full.Row*24
	alpha := func(x, y int) uint8 { return sheet.NRGBAAt(x0+x, y0+y).A }
	var ascii strings.Builder
	for y := range 24 {
		for x := range 32 {
			ascii.WriteByte(".#"[min(alpha(x, y)/128, 1)])
		}
		ascii.WriteByte('\n')
	}
	// The floor diamond spans the cell's width with its centre at (16, 24-8); the slab's top, 0.2 m up, draws the same diamond about 4 pixels higher, and a tile that its neighbours continue on every side shows no walls below it.
	if alpha(16, 12) < 128 || alpha(1, 12) < 128 || alpha(30, 12) < 128 || alpha(16, 4) < 128 || alpha(16, 19) < 128 || alpha(16, 21) != 0 {
		t.Errorf("full tile's diamond is not drawn across the cell at its centre row:\n%s", ascii.String())
	}
	if alpha(1, 1) != 0 || alpha(30, 1) != 0 || alpha(1, 23) != 0 || alpha(30, 23) != 0 {
		t.Errorf("full tile draws outside its diamond:\n%s", ascii.String())
	}
	for _, td := range doc.Tiles[1:] {
		n := strings.Count(td.Corners, ",") + 1
		if td.Coverage <= 0 || (n < 4 && td.Coverage >= full.Coverage) {
			t.Errorf("tile %d (%s) coverage %v against the full tile's %v", td.ID, td.Corners, td.Coverage, full.Coverage)
		}
	}
}

func TestTilesetRejectsBadInput(t *testing.T) {
	dir := t.TempDir()
	kit := filepath.Join(t.TempDir(), "kit")
	if err := os.Mkdir(kit, 0o755); err != nil {
		t.Fatal(err)
	}
	writeTilesetKit(t, kit)
	for _, tt := range []struct {
		args []string
		want string
	}{
		{[]string{"-view", "top", "-size", "32x16", dir}, "square"},
		{[]string{"-view", "iso", "-size", "30x30", dir}, "divisible by 4"},
		{[]string{"-layout", "hex", dir}, "unknown layout"},
		{[]string{dir}, "has no center piece"},
		{[]string{"-frames", "1", dir}, "-frames must be 0 or between 2"},
		{[]string{"-weight", "flowers", dir}, "want name=weight"},
		{[]string{"-weight", "center=-1", dir}, "finite number 0 or more"},
		{[]string{"-weight", "center=2", kit}, "has none"},
	} {
		code, _, stderr := clitest1.RunCapture(t, append([]string{"tileset"}, tt.args...)...)
		if code == clicore.ExitOK || !strings.Contains(stderr, tt.want) {
			t.Errorf("%v: exit %d, %q, want %q", tt.args, code, stderr, tt.want)
		}
	}
}
