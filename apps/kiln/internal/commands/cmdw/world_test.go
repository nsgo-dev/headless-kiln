package cmdw

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
	"github.com/nsgo-dev/nsgo-game/pkg/random"
	"github.com/nsgo-dev/nsgo-game/pkg/rooms"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
	"github.com/nsgo-dev/nsgo-game/pkg/worldmap"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
)

func runWorld(t *testing.T, args ...string) (int, worldResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"world", "-json"}, args...), bytes.NewReader(nil), &out, &errBuf)
	var doc worldResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s\n%s", err, out.String(), errBuf.String())
	}
	return code, doc, errBuf.String()
}

// writeTileset writes a blob tileset of 8-pixel tiles, one per neighbourhood, as kiln tileset's sheet and metadata, and returns the metadata's path.
func writeTileset(t *testing.T, dir string, layout tileset.Layout) string {
	t.Helper()
	tiles := tileset.Tiles(layout)
	cols, rows := 8, (len(tiles)+7)/8
	img := image.NewRGBA(image.Rect(0, 0, cols*8, rows*8))
	for i := range tiles {
		c := color.RGBA{uint8(40 + 4*i), 120, uint8(200 - 3*i), 255}
		for y := range 8 {
			for x := range 8 {
				img.SetRGBA(i%cols*8+x, i/cols*8+y, c)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sheet.png"), buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	var ts []string
	for i, tl := range tiles {
		ts = append(ts, fmt.Sprintf(`{"id": %d, "mask": %d}`, i, tl.Mask))
	}
	meta := fmt.Sprintf(`{"layout": %q, "image": "sheet.png", "tileWidth": 8, "tileHeight": 8, "columns": %d, "rows": %d, "terrain": "ground", "tiles": [%s]}`, layout, cols, rows, strings.Join(ts, ", "))
	path := filepath.Join(dir, "ground.json")
	if err := os.WriteFile(path, []byte(meta), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestWorldCLI generates a world with a tileset and an overview, reads every file back with NSGo Game, and writes the same bytes on a rerun.
func TestWorldCLI(t *testing.T) {
	dir := t.TempDir()
	ts := writeTileset(t, filepath.Join(dir), tileset.Blob)
	run := func(name string) worldResult {
		code, doc, stderr := runWorld(t, "-seed", "4", "-rooms", "9", "-items", "dash,red-key", "-loops", "1", "-cell", "12x8", "-tileset", ts, "-o", filepath.Join(dir, name), "-preview", filepath.Join(dir, name+".png"), "-preview-scale", "2")
		if code != ExitOK || !doc.OK {
			t.Fatalf("world exited %d: %+v\n%s", code, doc.Result, stderr)
		}
		return doc
	}
	doc := run("a")
	if len(doc.Locks) != 2 || doc.Locks[0].Item != "dash" || doc.Locks[1].Item != "red-key" || strings.Join(doc.Order, ",") != "dash,red-key" {
		t.Fatalf("locks %+v, order %v", doc.Locks, doc.Order)
	}
	if doc.TileSize != 8 || doc.Cell != [2]int{12, 8} || len(doc.Data.Rooms) < 9 || len(doc.Maps) != len(doc.Data.Rooms) || doc.CriticalPath[0] != "room0" {
		t.Fatalf("unexpected report: %+v", doc.Data)
	}

	read := func(p string) []byte {
		t.Helper()
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	rm, err := rooms.Parse(read(doc.RoomsFile))
	if err != nil || len(rm.Rooms) != len(doc.Data.Rooms) {
		t.Fatalf("room map: %v", err)
	}
	wm, err := worldmap.Parse(read(doc.WorldMap))
	if err != nil || len(wm.Rooms) != len(doc.Data.Rooms) {
		t.Fatalf("worldmap: %v", err)
	}
	world := filepath.Join(dir, "a")
	lw, err := gametilemap.LoadTiledWorld(read(doc.Tiled), gametilemap.TiledWorldLoader{LoadMap: func(name string) ([]byte, error) {
		return os.ReadFile(filepath.Join(world, filepath.FromSlash(name)))
	}})
	if err != nil {
		t.Fatal(err)
	}
	if maps, err := lw.LoadAll(); err != nil || len(maps) != len(doc.Data.Rooms) {
		t.Fatalf("Tiled world: %d maps, %v", len(maps), err)
	}
	if !strings.Contains(string(read(doc.Maps[0])), `"image": "../../sheet.png"`) {
		t.Fatalf("room map does not name the sheet from its directory:\n%s", read(doc.Maps[0]))
	}
	lr, err := rooms.FromLDtk(read(doc.LDtk), "")
	if err != nil || len(lr) != len(doc.Data.Rooms) || lr[0].ID != "room0" {
		t.Fatalf("LDtk: %v %+v", err, lr)
	}
	f, err := os.Open(doc.Preview)
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(f)
	f.Close()
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != doc.Width/8*2+8 || img.Bounds().Dy() != doc.Height/8*2+8 {
		t.Fatalf("overview is %v for a %dx%d world", img.Bounds(), doc.Width, doc.Height)
	}

	again := run("b")
	for _, pair := range [][2]string{{doc.RoomsFile, again.RoomsFile}, {doc.WorldMap, again.WorldMap}, {doc.Tiled, again.Tiled}, {doc.LDtk, again.LDtk}, {doc.Maps[1], again.Maps[1]}, {doc.Preview, again.Preview}} {
		if !bytes.Equal(read(pair[0]), read(pair[1])) {
			t.Fatalf("%s and %s differ", pair[0], pair[1])
		}
	}

	// Without a tileset only the room map and the minimap are written.
	code, plain, stderr := runWorld(t, "-seed", "4", "-rooms", "6", "-keys", "1", "-o", filepath.Join(dir, "plain"))
	if code != ExitOK || plain.RoomsFile == "" || plain.WorldMap == "" || plain.Tiled != "" || plain.LDtk != "" || plain.Maps != nil || plain.Preview != "" {
		t.Fatalf("plain world exited %d: %+v\n%s", code, plain, stderr)
	}
}

// TestWorldCLIText prints the summary without -json.
func TestWorldCLIText(t *testing.T) {
	var out, errBuf bytes.Buffer
	dir := t.TempDir()
	if code := Run([]string{"world", "-rooms", "6", "-keys", "1", "-o", dir}, bytes.NewReader(nil), &out, &errBuf); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errBuf.String())
	}
	s := out.String()
	for _, want := range []string{" rooms on ", "double-jump: key in room", "solved: picks up double-jump and reaches all ", "wrote: " + filepath.Join(dir, "world.rooms.yaml")} {
		if !strings.Contains(s, want) {
			t.Fatalf("summary lacks %q:\n%s", want, s)
		}
	}
}

// TestWorldCLIRoomTemplates writes the rooms as NSGo Game room templates with -room-templates: NSGo Game parses them, each room's template has its size and a socket per door matching the socket past it, and its GenerateRooms lays out a dungeon of them from a fixed seed.
func TestWorldCLIRoomTemplates(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "nsgo", "rooms.templates.yaml")
	code, doc, stderr := runWorld(t, "-seed", "2", "-rooms", "8", "-keys", "2", "-cell", "12x8", "-o", filepath.Join(dir, "w"), "-room-templates", file)
	if code != ExitOK || !doc.OK || doc.Templates != file {
		t.Fatalf("world exited %d: %+v %q\n%s", code, doc.Result, doc.Templates, stderr)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	rt, err := procgen.ParseRoomTemplates(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(rt.Rooms) != len(doc.Rooms) {
		t.Fatalf("%d templates for %d rooms", len(rt.Rooms), len(doc.Rooms))
	}
	sockets := 0
	for _, r := range rt.Rooms {
		if w, h := r.Size(); w%12 != 0 || h%8 != 0 || len(r.Doors) == 0 {
			t.Fatalf("room %s is %dx%d with %d doors", r.ID, w, h, len(r.Doors))
		}
		sockets += len(r.Doors)
	}
	if sockets != 2*len(doc.Doors) {
		t.Fatalf("%d sockets for %d doors", sockets, len(doc.Doors))
	}
	if _, err := procgen.GenerateRooms(random.New(3), procgen.RoomsConfig{Templates: rt, Graph: procgen.GraphConfig{CriticalPath: 4, Branches: 1}}); err != nil {
		t.Fatalf("GenerateRooms: %v", err)
	}
}

func TestWorldFlagErrors(t *testing.T) {
	dir := t.TempDir()
	corner := writeTileset(t, dir, tileset.WangCorner)
	for _, args := range [][]string{
		{"extra"},
		{"-rooms", "1"},
		{"-rooms", "65"},
		{"-rooms", "5", "-keys", "4"},
		{"-keys", "13"},
		{"-items", "a,a"},
		{"-items", "a,b", "-keys", "3"},
		{"-loops", "9"},
		{"-cell", "4x4"},
		{"-cell", "wide"},
		{"-attempts", "0"},
		{"-preview", "out.jpg"},
		{"-preview-scale", "0"},
		{"-room-templates", "rooms.json"},
		{"-tileset", corner},
	} {
		code, doc, _ := runWorld(t, append(args, "-o", filepath.Join(dir, "out"))...)
		if code != ExitUsage || doc.OK || doc.Error == "" {
			t.Errorf("%v: exit %d, %+v", args, code, doc.Result)
		}
	}
	if code, doc, _ := runWorld(t, "-tileset", filepath.Join(dir, "missing.json"), "-o", filepath.Join(dir, "out")); code != ExitFailed || !strings.Contains(doc.Error, "-tileset: ") {
		t.Errorf("missing -tileset file: exit %d, %+v", code, doc.Result)
	}
	if _, err := os.Stat(filepath.Join(dir, "out")); !os.IsNotExist(err) {
		t.Fatalf("a refused run wrote its output directory: %v", err)
	}
}
