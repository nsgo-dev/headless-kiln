package cliassemble3

import (
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/draw"
	"maps"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/tileset"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderanime"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	gametilemap "github.com/nsgo-dev/nsgo-game/pkg/tilemap"
)

// tilesetCommand renders a 2D autotile sheet from the four base pieces of a modular 3D kit.
var TilesetCommand = &cliassemble2.Command{
	Name:    "tileset",
	Args:    "<kit dir>",
	Summary: "Render a 2D autotile sheet (blob 47, Wang corner or edge 16) from a 3D kit's center, edge, outer and inner pieces, with Godot 4 and Tiled terrain files and an NSGo Game tileset of traced collision, terrain and navigation",
	Note:    "The kit dir holds model files named center, edge, outer and inner, each one cell of terrain centred on its origin with its floor at y = 0 and the terrain's border to the north (-Z): " + clibakemaps.TilesetFacings() + ". A piece modelled facing another way still renders, as a sheet whose borders do not meet.",
	Define:  defineTileset,
}

func defineTileset(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		out, godotOut, tiledOut string
		nsgoOut                 string
		oneWay                  bool
		layoutStr, view         string
		cell                    clicore.Size
		cellMetres              float64
		columns                 int
		terrain                 string
		studioPreset            string
		studioRotate            float64
		ss, msaa                int
		device                  string
		jsonOut                 bool
		frames                  int
		weights                 tilesetWeights
	)
	fs.StringVar(&out, "o", "", "output sheet PNG `file` (default out/<kit>-tileset.png); the tile metadata is written beside it as .json")
	fs.StringVar(&layoutStr, "layout", string(tileset.Blob), "autotile `layout`: blob (47 tiles matching sides and corners), wang-corner (16 tiles matching corners) or wang-edge (16 tiles matching sides)")
	fs.StringVar(&view, "view", "top", "camera `view`: top (orthographic, straight down, north up) or iso (2:1 isometric from the south-east, the floor diamond along the bottom of each cell)")
	fs.Var(&cell, "size", "cell `N|WxH` in pixels (default 32x32 for top, 64x64 for iso); top needs a square cell, iso a width divisible by 4 and a height of at least half the width")
	fs.Float64Var(&cellMetres, "cell", 1, "the kit's cell edge in `metres`: each piece covers -cell/2..cell/2 in X and Z around its origin, its floor at y = 0")
	fs.IntVar(&columns, "cols", 0, "tiles per sheet row (default 8 for blob, 4 for the Wang layouts)")
	fs.StringVar(&terrain, "terrain", "ground", "terrain `name` in the Godot and Tiled files")
	fs.StringVar(&godotOut, "godot", "", "also write a Godot 4 TileSet `file` (.tres) with terrain peering bits")
	fs.StringVar(&tiledOut, "tiled", "", "also write a Tiled tileset `file` (.tsx) with a wangset and each tile's collision polygons, traced from its alpha, as Tiled's collision editor saves them")
	fs.StringVar(&nsgoOut, "nsgo", "", "also write a version 2 NSGo Game YAML tileset `file` (.tileset.yaml) naming the sheet by its path from the project (the nearest directory above holding game.yaml): each tile's collision polygons traced from its alpha on physics layer collision, a terrain NSGo Game's ApplyAutotile places by its neighbours, carrying it past the map's edge (blob, cardinal for wang-edge or corner for wang-corner), every island of a tile as navigation polygons on layer walk for -view top, a surface custom data layer of -terrain, the -frames of every animated tile as its animation, and the -weight of the open-terrain tile and each center variant, which stay out of the terrain since it holds one tile per neighbourhood")
	fs.BoolVar(&oneWay, "one-way", false, "make the ledge tiles, one tile thick with the terrain on neither their north nor south side, one-way platforms for a side-view game in the -nsgo and -tiled files; blob and wang-edge layouts")
	fs.StringVar(&studioPreset, "studio-preset", scenecore3.StudioPresetOutdoor, "studio lighting `preset`, the same for every tile: product, 3-point, rembrandt, rim, outdoor, dramatic or flat")
	fs.Float64Var(&studioRotate, "studio-rotate", 0, "rotate the studio lighting rig around world Y in `degrees`")
	fs.IntVar(&ss, "ss", 2, fmt.Sprintf("supersampling factor `N` (1-%d); it smooths edges without letting the transparent background into a tile's border pixels", clicore.MaxSS))
	fs.IntVar(&msaa, "msaa", 0, "multisample count `N`, 0 (4 for a model file, the scene's own for a scene), 1 or 4")
	fs.IntVar(&frames, "frames", 8, fmt.Sprintf("`N` frames (2-%d) of every tile drawn from an animated piece, one whose file has a glTF clip (the first; it moves nodes, not skins or morph targets), sampled evenly over the longest clip with each looping over its own: the first frame in the tile's cell, the others in cells after the layout's and the variants', which the -nsgo file plays as the tile's animation; 0 renders every piece at rest", maxTilesetFrames))
	fs.Var(&weights, "weight", "relative weight `name=W` (W 0 or more, default 1) in the -nsgo file of a center variant, a center-<name> piece beside the base pieces that renders as a tile of its own after the layout's, or of center, the layout's tile of open terrain; repeat for each, such as -weight center=4 -weight center-flowers=1")
	clicore.AddAssetDeviceFlag(fs, &device)
	fs.BoolVar(&jsonOut, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("tileset takes one kit directory, got %d arguments", len(args))
		}
		layout, err := tileset.ParseLayout(layoutStr)
		if err != nil {
			return clicore.Usagef("-layout: %v", err)
		}
		iso := false
		switch view {
		case "top":
			if cell.W == 0 {
				cell = clicore.Size{W: 32, H: 32}
			}
			if cell.W != cell.H {
				return clicore.Usagef("-size must be square with -view top, got %dx%d", cell.W, cell.H)
			}
		case "iso":
			iso = true
			if cell.W == 0 {
				cell = clicore.Size{W: 64, H: 64}
			}
			if cell.W%4 != 0 || cell.H%2 != 0 || cell.H < cell.W/2 {
				return clicore.Usagef("-size with -view iso needs a width divisible by 4 and an even height of at least half the width, got %dx%d", cell.W, cell.H)
			}
		default:
			return clicore.Usagef("-view must be top or iso, got %q", view)
		}
		if math.IsNaN(cellMetres) || math.IsInf(cellMetres, 0) || cellMetres <= 0 {
			return clicore.Usagef("-cell must be a positive length, got %v", cellMetres)
		}
		tiles := tileset.Tiles(layout)
		if columns == 0 {
			columns = 4
			if layout == tileset.Blob {
				columns = 8
			}
		}
		if columns < 1 || columns > len(tiles) {
			return clicore.Usagef("-cols must be between 1 and %d, got %d", len(tiles), columns)
		}
		rows := (len(tiles) + columns - 1) / columns
		if ss < 1 || ss > clicore.MaxSS {
			return clicore.Usagef("-ss must be between 1 and %d, got %d", clicore.MaxSS, ss)
		}
		if cell.W*ss > clicore.MaxEdge || cell.H*ss > clicore.MaxEdge || cell.W*columns > clicore.MaxEdge || cell.H*rows > clicore.MaxEdge {
			return clicore.Usagef("-size %dx%d makes a sheet or supersampled cell larger than %d pixels", cell.W, cell.H, clicore.MaxEdge)
		}
		if frames != 0 && (frames < 2 || frames > maxTilesetFrames) {
			return clicore.Usagef("-frames must be 0 or between 2 and %d, got %d", maxTilesetFrames, frames)
		}
		if msaa != 0 && msaa != 1 && msaa != 4 {
			return clicore.Usagef("-msaa must be 0, 1 or 4, got %d", msaa)
		}
		if oneWay && layout == tileset.WangCorner {
			return clicore.Usagef("-one-way finds ledges by their sides, which wang-corner tiles do not match; use -layout blob or wang-edge")
		}
		if oneWay && nsgoOut == "" && tiledOut == "" {
			return clicore.Usagef("-one-way marks ledges in the -nsgo or -tiled file; name one of them")
		}
		if nsgoOut != "" && !strings.HasSuffix(strings.ToLower(nsgoOut), ".tileset.yaml") {
			return clicore.Usagef("-nsgo %q must end with .tileset.yaml", nsgoOut)
		}
		if strings.TrimSpace(terrain) == "" {
			return clicore.Usagef("-terrain must not be empty")
		}
		preset, err := scenecore6.ParseStudioPreset(studioPreset)
		if err != nil {
			return clicore.Usagef("-studio-preset: %v", err)
		}
		parsedDevice, err := clicore.ParseDeviceFlag(device)
		if err != nil {
			return err
		}

		kitDir := args[0]
		if out == "" {
			out = filepath.Join("out", filepath.Base(filepath.Clean(kitDir))+"-tileset.png")
		}
		metaPath := strings.TrimSuffix(out, filepath.Ext(out)) + ".json"
		doc := clibakemaps.TilesetResult{
			JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "tileset", Diagnostics: []diag.Diagnostic{}},
			Kit:        kitDir,
			TilesetMeta: clibakemaps.TilesetMeta{
				Layout: string(layout), View: view, TileWidth: cell.W, TileHeight: cell.H,
				Columns: columns, Rows: rows, Terrain: terrain,
			},
			GOARCH: runtime.GOARCH,
		}

		kit, ds, err := clibakemaps.LoadTilesetKit(kitDir, cellMetres)
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if err != nil {
			return err
		}
		if diag.HasErrors(ds) {
			diag.Sort(doc.Diagnostics)
			return a.Finish(jsonOut, &doc, &doc.JSONResult)
		}

		// The sheet holds the layout's tiles, then one tile per center variant, then the further frames of every animated tile in that order.
		cells := make([]tilesetCell, 0, len(tiles)+len(kit.Variants))
		centerTile := -1
		for i, t := range tiles {
			ps := tileset.Compose(layout, t)
			tc := tilesetCell{ps: ps, empty: t.Empty(layout), variant: -1}
			allCenter := len(ps) == 4
			for _, pl := range ps {
				tc.animated = tc.animated || kit.PieceAnimated(pl.Piece)
				allCenter = allCenter && pl.Piece == tileset.Center
			}
			if allCenter && centerTile < 0 {
				centerTile = i
			}
			cells = append(cells, tc)
		}
		names := make([]string, len(tiles)+len(kit.Variants))
		nsgoWeights := map[int]float64{}
		if len(kit.Variants) > 0 {
			group := map[string]int{}
			if centerTile >= 0 {
				group[tileset.Center.String()] = centerTile
			}
			for j, v := range kit.Variants {
				var ps []tileset.Placement
				for k := range 4 {
					ps = append(ps, tileset.Placement{Piece: tileset.Center, Quadrant: k})
				}
				cells = append(cells, tilesetCell{ps: ps, variant: j, animated: kit.VariantAnimated(j)})
				group[v.Name] = len(tiles) + j
			}
			for name, id := range group {
				names[id], nsgoWeights[id] = name, 1
			}
			for _, w := range weights {
				id, ok := group[w.name]
				if !ok {
					return clicore.Usagef("-weight %s: the kit's center variants and the layout's open-terrain tile are %s", w.name, strings.Join(slices.Sorted(maps.Keys(group)), ", "))
				}
				nsgoWeights[id] = w.weight
			}
		} else if len(weights) > 0 {
			return clicore.Usagef("-weight weighs center variants, center-<name> pieces beside the base pieces, and %s has none", kitDir)
		}
		var frameDur time.Duration
		if frames > 0 && kit.Animated() {
			if frameDur, err = kit.SampleFrames(frames); err != nil {
				return err
			}
		}
		frameIDs := map[int][]int{}
		total := len(cells)
		if frameDur > 0 {
			for id, tc := range cells {
				if tc.animated && !tc.empty {
					ids := []int{id}
					for range frames - 1 {
						ids = append(ids, total)
						total++
					}
					frameIDs[id] = ids
				}
			}
			doc.FrameMs = int(frameDur / time.Millisecond)
		}
		rows = (total + columns - 1) / columns
		if cell.H*rows > clicore.MaxEdge {
			return clicore.Usagef("the sheet's %d tiles, variants and animation frames make it %d pixels tall, more than %d; lower -frames or -size, or raise -cols", total, cell.H*rows, clicore.MaxEdge)
		}
		doc.Rows = rows

		workDir, err := os.MkdirTemp("", "kiln-tileset-*")
		if err != nil {
			return err
		}
		defer os.RemoveAll(workDir)
		c := &clicore.Common{Size: cell, Ss: ss, Msaa: msaa, FxaaMode: rendercore.FXAAOff, Device: parsedDevice, Json: jsonOut, Renders: true}
		cam := clibakemaps.TilesetCamera(kit, iso, cellMetres, cell)
		sheet := image.NewRGBA(image.Rect(0, 0, cell.W*columns, cell.H*rows))
		render := func(id int, tc tilesetCell, frame int) (*image.RGBA, error) {
			pieces := kit.Pieces(frame)
			if tc.variant >= 0 {
				pieces = kit.VariantPieces(tc.variant, frame)
			}
			img, err := a.RenderTilesetTile(pieces, tc.ps, cellMetres, workDir, c, cam, preset, studioRotate)
			if err != nil {
				return nil, err
			}
			col, row := id%columns, id/columns
			draw.Draw(sheet, image.Rect(col*cell.W, row*cell.H, (col+1)*cell.W, (row+1)*cell.H), img, image.Point{}, draw.Src)
			return img, nil
		}
		for id, tc := range cells {
			var img *image.RGBA
			if !tc.empty {
				frame := -1
				if frameIDs[id] != nil {
					frame = 0
				}
				if img, err = render(id, tc, frame); err != nil {
					if tc.variant >= 0 {
						return fmt.Errorf("variant %s: %w", kit.Variants[tc.variant].Name, err)
					}
					return fmt.Errorf("tile %d (mask %d): %w", id, tiles[id].Mask, err)
				}
				for f, fid := range frameIDs[id][min(1, len(frameIDs[id])):] {
					if _, err := render(fid, tc, f+1); err != nil {
						return fmt.Errorf("tile %d frame %d: %w", id, f+1, err)
					}
				}
			}
			col, row := id%columns, id/columns
			if tc.variant >= 0 {
				doc.Variants = append(doc.Variants, clibakemaps.TilesetVariantDoc{ID: id, Col: col, Row: row, Name: names[id], Weight: nsgoWeights[id], Coverage: clibakemaps.TilesetCoverage(img), Frames: frameIDs[id]})
				continue
			}
			td := clibakemaps.TilesetTileDoc(layout, id, col, row, tiles[id], tc.ps, img)
			td.Frames = frameIDs[id]
			doc.Tiles = append(doc.Tiles, td)
		}
		if c.Pinned != nil {
			doc.DeviceDoc = clicore.DeviceDocOf(*c.Pinned)
		}

		if err := climesh.WritePNGFile(out, sheet); err != nil {
			return err
		}
		doc.Output, doc.Count, doc.PixelHash = out, len(tiles), renderanime.PixelHash(sheet)
		doc.Image = filepath.Base(out)
		meta, err := json.MarshalIndent(doc.TilesetMeta, "", "  ")
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(metaPath, append(meta, '\n')); err != nil {
			return err
		}
		doc.Metadata = metaPath

		sh := tileset.Sheet{
			Layout: layout, Iso: iso, TileWidth: cell.W, TileHeight: cell.H, Columns: columns, Tiles: tiles,
			ImageWidth: sheet.Rect.Dx(), ImageHeight: sheet.Rect.Dy(), Terrain: terrain, OneWay: oneWay,
		}
		if tiledOut != "" || nsgoOut != "" {
			if sh.Shapes, err = tileset.TraceShapes(sheet, cell.W, cell.H, columns, len(cells)); err != nil {
				return err
			}
		}
		if nsgoOut != "" {
			img, err := projectPath(tilemapProjectRoot(filepath.Dir(nsgoOut)), out)
			if err != nil {
				return clicore.Usagef("-nsgo: the sheet: %v", err)
			}
			masks := sh.SheetMasks()
			for len(masks) < total {
				masks = append(masks, -1)
			}
			tsDoc, err := tileset.NSGoTileset(tileset.NSGoSpec{
				Name: terrain, Layout: layout, Image: img, TileWidth: cell.W, TileHeight: cell.H, Columns: columns,
				Masks: masks, Shapes: sh.Shapes, TopDown: !iso, OneWay: oneWay,
				Names: names, Weights: nsgoWeights, Animations: frameIDs, FrameDuration: frameDur,
			})
			if err != nil {
				return err
			}
			data, err := gametilemap.EncodeTileset(tsDoc)
			if err != nil {
				return err
			}
			if err := clibakemaps.WriteTilesetFile(nsgoOut, data); err != nil {
				return err
			}
			doc.NSGo = nsgoOut
		}
		if godotOut != "" {
			if sh.Image, err = clibakemaps.TilesetImageRef(godotOut, out); err != nil {
				return err
			}
			if err := clibakemaps.WriteTilesetFile(godotOut, sh.Godot()); err != nil {
				return err
			}
			doc.Godot = godotOut
		}
		if tiledOut != "" {
			if sh.Image, err = clibakemaps.TilesetImageRef(tiledOut, out); err != nil {
				return err
			}
			data, err := sh.Tiled()
			if err != nil {
				return err
			}
			if err := clibakemaps.WriteTilesetFile(tiledOut, data); err != nil {
				return err
			}
			doc.Tiled = tiledOut
		}
		if !jsonOut {
			for _, p := range []string{out, metaPath, doc.Godot, doc.Tiled, doc.NSGo} {
				if p != "" {
					fmt.Fprintln(a.Stdout, p)
				}
			}
		}
		diag.Sort(doc.Diagnostics)
		return a.Finish(jsonOut, &doc, &doc.JSONResult)
	}
}

// maxTilesetFrames is the most frames -frames renders of an animated tile.
const maxTilesetFrames = 64

// tilesetCell is one tile of the sheet before its animation frames: its placements, whether it is the empty tile, the center variant it draws in place of center (-1 for a layout tile) and whether a piece it draws is animated.
type tilesetCell struct {
	ps       []tileset.Placement
	empty    bool
	variant  int
	animated bool
}

// tilesetWeight is one -weight name=W.
type tilesetWeight struct {
	name   string
	weight float64
}

// tilesetWeights collects -weight, in the order given.
type tilesetWeights []tilesetWeight

func (w *tilesetWeights) String() string {
	var parts []string
	for _, e := range *w {
		parts = append(parts, fmt.Sprintf("%s=%g", e.name, e.weight))
	}
	return strings.Join(parts, ",")
}

func (w *tilesetWeights) Set(v string) error {
	name, num, ok := strings.Cut(v, "=")
	name = strings.TrimSpace(name)
	if !ok || name == "" {
		return fmt.Errorf("want name=weight, such as center-flowers=0.5, got %q", v)
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(num), 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
		return fmt.Errorf("%s: the weight must be a finite number 0 or more, got %q", name, num)
	}
	for _, e := range *w {
		if e.name == name {
			return fmt.Errorf("%s is weighed twice", name)
		}
	}
	*w = append(*w, tilesetWeight{name: name, weight: f})
	return nil
}
