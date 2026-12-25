package cmdt

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/tilemap3d"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/tilemap3d/mapspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Tilemap3dCommand turns a Tiled or LDtk tile map into a 3D level scene.
var Tilemap3dCommand = &clikit.Command{
	Name:    "tilemap3d",
	Args:    "<map.tmx | map.tmj | map.ldtk>",
	Summary: "Turn a Tiled (.tmx, .tmj) or LDtk (.ldtk) tile map into a 3D level: extruded textured blocks, ramps, cross and billboard sprites and modular kit pieces by a *.tilemap3d.yaml mapping, merged into chunked .glb models with box or mesh colliders and the map's objects as scene nodes, written as an NSGo Game scene, its kit pieces optionally as an NSGo Game grid map",
	Define:  defineTilemap3d,
}

// Tilemap3dResult is kiln tilemap3d's -json document.
type Tilemap3dResult struct {
	clikit.Result
	Scene   string `json:"scene"`
	Mapping string `json:"mapping"`
	// Files are the chunk models, billboard textures and, with -format gridmap, the grid map and mesh library written beside the scene.
	Files []string `json:"files"`
	tilemap3d.Report
}

func defineTilemap3d(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var mapping, out, level, format string
	var asJSON bool
	fs.StringVar(&mapping, "mapping", "", "the `file` (*.tilemap3d.yaml, see kiln spec tilemap3d) mapping layers, tiles and objects to 3D content (default <map>.tilemap3d.yaml beside the map)")
	fs.StringVar(&out, "o", "", "output scene `file` (*.scene.yaml); its models and textures go in <name>_chunks/ beside it (required)")
	fs.StringVar(&level, "level", "", "LDtk level `identifier` to build, overriding the mapping file's level (default the first)")
	fs.StringVar(&format, "format", "scene", "the `format` kit pieces are placed in: scene (an object each) or gridmap (an NSGo Game grid map, <name>_chunks/kit.gridmap.yaml, of cells and boxes at the 48 orientations, mirrored ones included, naming the kit.meshlib.glb mesh library beside it)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("tilemap3d takes one map file, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("tilemap3d needs -o <scene.yaml>")
		}
		if format != "scene" && format != "gridmap" {
			return clikit.Usagef("-format must be scene or gridmap, got %q", format)
		}
		mapFile := args[0]
		if mapping == "" {
			mapping = strings.TrimSuffix(mapFile, filepath.Ext(mapFile)) + ".tilemap3d.yaml"
		}
		data, err := os.ReadFile(mapping)
		if err != nil {
			return clikit.Usagef("-mapping: %v", err)
		}
		f, err := mapspec.Parse(data)
		if err != nil {
			return clikit.Usagef("-mapping %s: %v", mapping, err)
		}
		if level != "" {
			f.Level = level
		}
		src, err := tilemap3d.Load(mapFile, f.Level)
		if err != nil {
			return err
		}
		name := filepath.Base(out)
		for _, ext := range []string{".yaml", ".yml", ".scene"} {
			name = strings.TrimSuffix(name, ext)
		}
		sceneDir := filepath.Dir(out)
		res, err := tilemap3d.Build(src, f, tilemap3d.Options{MappingDir: filepath.Dir(mapping), SceneDir: sceneDir, Name: name, GridMap: format == "gridmap"})
		if err != nil {
			return fmt.Errorf("%s: %w", mapping, err)
		}
		doc := Tilemap3dResult{
			Result:  clikit.Result{Version: clikit.JSONVersion, Command: "tilemap3d", Diagnostics: []diag.Diagnostic{}},
			Scene:   out,
			Mapping: mapping,
			Files:   []string{},
			Report:  res.Report,
		}
		for _, file := range res.Files {
			p := filepath.Join(sceneDir, filepath.FromSlash(file.Path))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(p, file.Data); err != nil {
				return err
			}
			doc.Files = append(doc.Files, p)
		}
		enc, err := sceneformat.Encode(res.Scene)
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, enc); err != nil {
			return err
		}
		r := res.Report
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "built %s (%dx%d, %d tiles, %d unmapped kinds) -> %s (%d blocks, %d flat, %d ramps, %d sprites, %d kit pieces, %d chunks, %d triangles, %d collider boxes, %d nodes)\n",
				mapFile, r.Width, r.Height, r.Tiles, len(r.Unmapped), out, r.Blocks, r.FlatTiles, r.Ramps, r.Crosses+r.Billboards, r.KitPieces, len(r.Chunks), r.Triangles, r.Colliders.Boxes, r.Nodes.Objects)
			for _, u := range r.Unmapped {
				what := ""
				switch {
				case u.Tile != nil:
					what = fmt.Sprintf("tile %d of %s", *u.Tile, u.Tileset)
				case u.IntGrid != nil:
					what = fmt.Sprintf("IntGrid value %d", *u.IntGrid)
				}
				fmt.Fprintf(w, "unmapped: layer %s, %s, %d cells\n", u.Layer, what, u.Count)
			}
		})
	}
}
