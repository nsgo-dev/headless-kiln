package cmdw

import (
	"flag"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/procgen"
	"github.com/nsgo-dev/nsgo-game/pkg/rooms"
	"github.com/nsgo-dev/nsgo-game/pkg/worldmap"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tilemap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/world"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

// WorldCommand generates a metroidvania or Zelda-like world of connected rooms with a lock-and-key progression.
var WorldCommand = &clikit.Command{
	Name:    "world",
	Summary: "Generate a metroidvania or Zelda-like world of connected rooms, as lock-and-key and cyclic dungeon generators (Dormans, Unexplored) do: NSGo Game's progression graph with keys and abilities before their locks and loops within a zone, rooms of one to two by two screens on a grid with doors on their shared walls, each room's tiles planned by kiln tilemap's generators in its zone's theme, and a solver proving every key and room is reachable, written as an NSGo Game room map and minimap, a Tiled world of per-room maps and an LDtk world, with an overview PNG",
	Define:  worldDefine,
}

// World output file names inside -o.
const (
	worldRoomsFile    = "world.rooms.yaml"
	worldMapFile      = "world.worldmap.yaml"
	worldTiledFile    = "world.world"
	worldLDtkFile     = "world.ldtk"
	worldRoomMapsDir  = "rooms"
	worldTilesetUsage = "a tileset `file` to paint each room with, as kiln tilemap -tileset reads: the .json kiln tileset writes beside its sheet or a Tiled .tsx, of square blob or wang-edge tiles; it adds the Tiled world, a Tiled map per room and the LDtk project"
)

type worldResult struct {
	clikit.Result
	Dir       string   `json:"dir"`
	RoomsFile string   `json:"roomsFile,omitempty"`
	WorldMap  string   `json:"worldmap,omitempty"`
	Tiled     string   `json:"tiledWorld,omitempty"`
	Maps      []string `json:"maps,omitempty"`
	LDtk      string   `json:"ldtk,omitempty"`
	Preview   string   `json:"preview,omitempty"`
	Templates string   `json:"roomTemplates,omitempty"`
	Tileset   string   `json:"tileset,omitempty"`
	*world.Data
	Notes []string `json:"notes,omitempty"`
}

// parseCell reads a WxH size in tiles.
func parseCell(s string) (int, int, error) {
	a, b, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	w, err1 := strconv.Atoi(a)
	h, err2 := strconv.Atoi(b)
	if !ok || err1 != nil || err2 != nil {
		return 0, 0, fmt.Errorf("-cell wants WxH in tiles, such as 20x12, got %q", s)
	}
	return w, h, nil
}

func worldDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		seed                                uint64
		roomCount, keys, loops, attempts    int
		itemsStr, cell, tilesetPath, outDir string
		preview, templates                  string
		scale                               int
		asJSON                              bool
	)
	fs.Uint64Var(&seed, "seed", 1, "random `seed`; the same flags and seed write the same bytes")
	fs.IntVar(&roomCount, "rooms", world.DefaultRooms, fmt.Sprintf("`number` of rooms, 2..%d: about half on the critical path from the start to the goal, the rest on branches", world.MaxRooms))
	fs.IntVar(&keys, "keys", world.DefaultKeys, fmt.Sprintf("`number` of locked doors on the critical path, 0..%d and at most -rooms minus 2, each opened by a key or ability found in an earlier zone", world.MaxKeys))
	fs.StringVar(&itemsStr, "items", "", "comma-separated `names` of the keys in lock order, which also sets -keys (default "+strings.Join(world.DefaultItems[:3], ", ")+", ... as many as -keys)")
	fs.IntVar(&loops, "loops", world.DefaultLoops, fmt.Sprintf("`number` of extra doors, 0..%d, closing cycles within a zone, so the world is not a tree", world.MaxLoops))
	fs.StringVar(&cell, "cell", fmt.Sprintf("%dx%d", world.DefaultCellW, world.DefaultCellH), fmt.Sprintf("screen cell `WxH` in tiles, %dx%d..%dx%d; a room is one to two by two cells", world.MinCellW, world.MinCellH, world.MaxCell, world.MaxCell))
	fs.IntVar(&attempts, "attempts", world.DefaultAttempts, fmt.Sprintf("`number` of worlds to try, 1..%d, each from the seed and its attempt number, until one lays out and solves", world.MaxAttempts))
	fs.StringVar(&tilesetPath, "tileset", "", worldTilesetUsage)
	fs.StringVar(&outDir, "o", "out/world", "output `dir` for "+worldRoomsFile+" and "+worldMapFile+", and with -tileset "+worldTiledFile+", "+worldRoomMapsDir+"/<room>.tmj and "+worldLDtkFile)
	fs.StringVar(&preview, "preview", "", "also write an overview PNG `file` of the rooms, doors, locks and keys in their colours and the critical path")
	fs.IntVar(&scale, "preview-scale", world.DefaultPreviewScale, fmt.Sprintf("overview `pixels` per tile, 1..%d; with -tileset the tiles are drawn sampled down", world.MaxPreviewScale))
	fs.StringVar(&templates, "room-templates", "", "also write the rooms as an NSGo Game room templates `file` (.yaml, as procgen.ParseRoomTemplates reads), so a game lays out new dungeons of them with procgen.GenerateRooms: a template per room with its tiles inline (# solid, . open), its role and theme as tags and a door socket where each of its doors opens")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("world takes no arguments, got %q", args)
		}
		cw, ch, err := parseCell(cell)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		o := world.Options{Seed: seed, Rooms: roomCount, Keys: keys, Loops: loops, Attempts: attempts, CellW: cw, CellH: ch, TileSize: world.DefaultTileSize}
		if itemsStr != "" {
			for _, it := range strings.Split(itemsStr, ",") {
				o.Items = append(o.Items, strings.TrimSpace(it))
			}
			keysSet := false
			fs.Visit(func(f *flag.Flag) { keysSet = keysSet || f.Name == "keys" })
			if !keysSet {
				o.Keys = len(o.Items)
			}
		}
		if scale < 1 || scale > world.MaxPreviewScale {
			return clikit.Usagef("-preview-scale must be 1..%d, got %d", world.MaxPreviewScale, scale)
		}
		if preview != "" && !strings.EqualFold(filepath.Ext(preview), ".png") {
			return clikit.Usagef("-preview must name a .png file, got %q", preview)
		}
		if templates != "" && !strings.EqualFold(filepath.Ext(templates), ".yaml") {
			return clikit.Usagef("-room-templates must name a .yaml file, got %q", templates)
		}
		var ts *tilemap.Tileset
		if tilesetPath != "" {
			if ts, err = tilemap.LoadTileset(tilesetPath); err != nil {
				return clikit.Usagef("-tileset: %v", err)
			}
			if ts.Shape != tilemap.Square || ts.TileWidth != ts.TileHeight || (ts.Layout != tileset.Blob && ts.Layout != tileset.WangEdge) {
				return clikit.Usagef("-tileset must have square %s or %s tiles, since the rooms are orthogonal and a door's tiles line up in both rooms; %s has %s %dx%d tiles", tileset.Blob, tileset.WangEdge, tilesetPath, ts.Layout, ts.TileWidth, ts.TileHeight)
			}
			o.TileSize = ts.TileWidth
		}
		if err := o.Validate(); err != nil {
			return clikit.Usagef("-%v", err)
		}

		doc := worldResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "world", Diagnostics: []diag.Diagnostic{}}, Dir: outDir, Tileset: tilesetPath}
		w, sol, ds, err := world.Generate(o)
		if err != nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) {
			for i := range doc.Diagnostics {
				doc.Diagnostics[i].File = filepath.Join(outDir, worldRoomsFile)
			}
			return a.FinishReport(asJSON, &doc, &doc.Result, nil)
		}
		data := w.Data(sol)
		doc.Data = &data
		if len(w.Rooms) != roomCount {
			doc.Notes = append(doc.Notes, fmt.Sprintf("the world has %d rooms, not %d: the progression graph adds a room for a key no branch of its zone can hold", len(w.Rooms), roomCount))
		}
		if w.Attempt > 0 {
			doc.Notes = append(doc.Notes, fmt.Sprintf("attempt %d made the world; the earlier ones found no layout or did not solve", w.Attempt))
		}
		if pw, ph := w.PreviewSize(scale); preview != "" && max(pw, ph) > world.MaxPreviewEdge {
			return clikit.Usagef("-preview: a %dx%d overview is larger than %d pixels a side; lower -preview-scale", pw, ph, world.MaxPreviewEdge)
		}
		if err := writeWorld(&doc, w, ts, outDir, preview, scale); err != nil {
			return err
		}
		if templates != "" {
			data, err := procgen.EncodeRoomTemplates(w.RoomTemplates())
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(templates), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(templates, data); err != nil {
				return err
			}
			doc.Templates = templates
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(out io.Writer) {
			cols, rows := w.Size()
			fmt.Fprintf(out, "%s: %d rooms on %dx%d screens, %d doors, %d locks, critical path %s\n", outDir, len(w.Rooms), cols, rows, len(w.Doors), len(w.Keys), strings.Join(data.CriticalPath, " > "))
			for _, l := range data.Locks {
				k := data.Keys[slices.IndexFunc(data.Keys, func(k world.KeyData) bool { return k.Item == l.Item })]
				fmt.Fprintf(out, "  %s: key in %s, opens %s > %s\n", l.Item, k.Room, l.From, l.To)
			}
			if len(data.Order) > 0 {
				fmt.Fprintf(out, "solved: picks up %s and reaches all %d rooms\n", strings.Join(data.Order, ", "), sol.Reached)
			} else {
				fmt.Fprintf(out, "solved: reaches all %d rooms\n", sol.Reached)
			}
			for _, f := range append([]string{doc.RoomsFile, doc.WorldMap, doc.Tiled, doc.LDtk, doc.Preview, doc.Templates}, doc.Maps...) {
				if f != "" {
					fmt.Fprintln(out, "wrote:", f)
				}
			}
			for _, n := range doc.Notes {
				fmt.Fprintln(out, "note:", n)
			}
		})
	}
}

// writeWorld writes the world's files into dir and records them in doc.
func writeWorld(doc *worldResult, w *world.World, ts *tilemap.Tileset, dir, preview string, scale int) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	rm, err := rooms.Encode(w.RoomsMap())
	if err != nil {
		return err
	}
	doc.RoomsFile = filepath.Join(dir, worldRoomsFile)
	if err := mediaexr.WriteFile(doc.RoomsFile, rm); err != nil {
		return err
	}
	wm, err := worldmap.Encode(w.WorldMap())
	if err != nil {
		return err
	}
	doc.WorldMap = filepath.Join(dir, worldMapFile)
	if err := mediaexr.WriteFile(doc.WorldMap, wm); err != nil {
		return err
	}
	var (
		maps  []*tilemap.Map
		sheet image.Image
	)
	if ts != nil {
		if maps, err = w.TileMaps(ts); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Join(dir, worldRoomMapsDir), 0o755); err != nil {
			return err
		}
		files := make([]string, len(maps))
		for ri, m := range maps {
			path := filepath.Join(dir, worldRoomMapsDir, w.Rooms[ri].ID+".tmj")
			var tsRef, imgRef string
			if ts.TSX {
				tsRef, err = relRef(path, ts.Path)
			} else {
				imgRef, err = relRef(path, ts.Image)
			}
			if err != nil {
				return err
			}
			data, err := m.TMJ(tsRef, imgRef)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(path, data); err != nil {
				return err
			}
			files[ri] = worldRoomMapsDir + "/" + w.Rooms[ri].ID + ".tmj"
			doc.Maps = append(doc.Maps, path)
		}
		tw, err := w.TiledWorld(files)
		if err != nil {
			return err
		}
		doc.Tiled = filepath.Join(dir, worldTiledFile)
		if err := mediaexr.WriteFile(doc.Tiled, tw); err != nil {
			return err
		}
		doc.LDtk = filepath.Join(dir, worldLDtkFile)
		imgRef, err := relRef(doc.LDtk, ts.Image)
		if err != nil {
			return err
		}
		ld, err := w.LDtk(maps, imgRef)
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(doc.LDtk, ld); err != nil {
			return err
		}
		if preview != "" {
			if sheet, err = loadSheet(ts.Image); err != nil {
				return err
			}
		}
	}
	if preview != "" {
		img, err := w.Preview(scale, maps, sheet)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(preview), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(preview, img); err != nil {
			return err
		}
		doc.Preview = preview
	}
	return nil
}

// relRef is target's slash-separated path from file's directory, as a map names its tileset and sheet.
func relRef(file, target string) (string, error) {
	fa, err := filepath.Abs(file)
	if err != nil {
		return "", err
	}
	ta, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(filepath.Dir(fa), ta)
	if err != nil {
		return "", err
	}
	return filepath.ToSlash(rel), nil
}

func loadSheet(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("tileset sheet: %w", err)
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return nil, fmt.Errorf("tileset sheet %s: %w", path, err)
	}
	return img, nil
}
