package clitexpack

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/procgen"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/kitgridmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/wfc"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var WfcCommand = &cliassemble2.Command{
	Name:    "wfc",
	OutExts: []string{".scene.yaml"},
	Summary: "Lay out a level from a modular kit by wave function collapse: one tile, piece or nothing per grid cell, neighbours meeting only as the kit's tile sockets, its connectors or an example level allow, with pinned cells, per-piece weights and turns, the same level for the same seed, and the contradicting cells reported when there is none; writes a scene kiln export -level takes, or an NSGo Game grid map with its mesh library",
	Define:  defineWFC,
}

type WfcResult struct {
	clicore.JSONResult
	Kit     string       `json:"kit"`
	Rules   string       `json:"rules"`
	Size    [3]int       `json:"size"`
	Seed    int64        `json:"seed"`
	Border  string       `json:"border"`
	Budget  int          `json:"budget"`
	Grid    float64      `json:"grid"`
	Height  float64      `json:"wallHeight"`
	Example *wfc.Example `json:"example,omitempty"`
	// Variants are what a cell may hold: each tile or piece at each turn, and the empty cell.
	Variants       []wfc.Variant       `json:"variants"`
	Solved         bool                `json:"solved"`
	Reason         string              `json:"reason,omitempty"`
	Decisions      int                 `json:"decisions"`
	Backtracks     int                 `json:"backtracks"`
	Placed         int                 `json:"placed"`
	Pieces         []wfc.PieceCount    `json:"pieces"`
	File           string              `json:"file,omitempty"`
	NSGoRules      *wfc.NSGoRulesFile  `json:"nsgoRules,omitempty"`
	Format         string              `json:"format"`
	GridMap        *GridMapFiles       `json:"gridMap,omitempty"`
	Contradictions []wfc.Contradiction `json:"contradictions,omitempty"`
}

// GridMapFiles are the grid map and mesh library -format gridmap writes beside the scene, and how many boxes and single cells the grid map holds.
type GridMapFiles struct {
	GridMap     string `json:"gridMap"`
	MeshLibrary string `json:"meshLibrary"`
	Items       int    `json:"items"`
	Boxes       int    `json:"boxes"`
	Cells       int    `json:"cells"`
}

// Level output formats.
const (
	FormatScene   = "scene"
	FormatGridMap = "gridmap"
)

// GridMapPaths are the grid map and mesh library written beside scene, an output path ending in .scene.yaml.
func GridMapPaths(scene string) (gridMap, meshLibrary string) {
	stem := scene[:len(scene)-len(".scene.yaml")]
	return stem + ".gridmap.yaml", stem + ".meshlib.glb"
}

func defineWFC(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	var (
		kitPath, size, example, weights, rotations, border, out, format string
		rulesOut                                                        string
		fixed                                                           clicore.MultiFlag
		seed                                                            int64
		budget                                                          int
		asJSON, connectors                                              bool
	)
	fs.StringVar(&kitPath, "kit", "", "modular kit: a `directory` holding kit.json, as kiln modular writes it, or the kit.json file")
	fs.StringVar(&size, "size", "8x1x8", "grid in cells, `WxHxD`: W along X, H storeys up Y, D along Z; a cell is the kit's grid by its wallHeight")
	fs.Int64Var(&seed, "seed", 1, "random `seed`; the same kit, flags and seed give the same level")
	fs.StringVar(&example, "example", "", "learn adjacency from an example level `scene` placing the kit's pieces on its grid, instead of from the kit's tiles or connectors")
	fs.BoolVar(&connectors, "connectors", false, "place the kit's pieces by their connectors even when kit.json lists tiles, as for a kit that lists none")
	fs.Var(&fixed, "fixed", "pin a cell before the search, `x,y,z=piece[@rot]` in cells from 0 with rot 0, 90, 180 or 270 (any turn when left out) or piece empty, naming a tile when the kit's tiles lay out the level; repeatable")
	fs.StringVar(&weights, "weights", "", "comma-separated `piece=weight` draw weights of tiles or pieces relative to the rest (default each tile's kit.json weight, 1 per piece by connectors, or how often the example places it); 0 leaves one out unless pinned; the name empty weighs empty cells")
	fs.StringVar(&rotations, "rotations", "", "comma-separated `piece=rot/rot` turns a tile or piece may take, such as floor=0,wall=0/90 (default all four); not with -example, whose turns are those it places")
	fs.StringVar(&border, "border", wfc.BorderAny, "what lies past the grid's X and Z edges: any (faces there are free) or empty (only faces that may meet nothing face out); below and above the grid stay free")
	fs.IntVar(&budget, "budget", wfc.DefaultBudget, "how many choices the search may take back before it gives up and reports the contradiction")
	fs.StringVar(&out, "o", "", "output level `scene`; with -format scene in or above the kit's directory, since a scene names its models by path from its own directory (default <kit dir>-level.scene.yaml beside the kit's directory)")
	fs.StringVar(&format, "format", FormatScene, "the `format` to write: scene (one object per piece, placing the kit's own files) or gridmap (an NSGo Game <name>.gridmap.yaml of cells and boxes at the 24 orientations, the <name>.meshlib.glb mesh library it names, and a scene placing it)")
	fs.StringVar(&rulesOut, "rules", "", "also write the adjacency as an NSGo Game WFC rule set `file` (.yaml, as procgen.ParseRules reads), so a game lays out new levels of the kit with procgen.WFC: a tile per tile or piece at each turn and the empty cell, named as -fixed names them (piece@rot or empty) and weighted as here, those of weight 0 left out, paired left and right along +X and up and down along +Z; a level one storey high only, since NSGo Game's rules are 2D, and without pins or a border, which procgen.WFC does not take")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 0 {
			return clicore.Usagef("wfc takes no positional arguments, got %d", len(args))
		}
		if kitPath == "" {
			return clicore.Usagef("wfc needs -kit <dir|kit.json>")
		}
		dims, err := parseWFCSize(size)
		if err != nil {
			return err
		}
		if budget < 1 {
			return clicore.Usagef("-budget must be at least 1, got %d", budget)
		}
		if format != FormatScene && format != FormatGridMap {
			return clicore.Usagef("-format must be scene or gridmap, got %q", format)
		}
		if border != wfc.BorderAny && border != wfc.BorderEmpty {
			return clicore.Usagef("-border must be any or empty, got %q", border)
		}
		if example != "" && rotations != "" {
			return clicore.Usagef("-rotations applies to the kit's tiles or connectors; with -example the turns are those it places")
		}
		if example != "" && connectors {
			return clicore.Usagef("-connectors and -example each choose where adjacency comes from; give one")
		}
		ropts := wfc.RuleOptions{}
		if ropts.Weights, err = parseWFCWeights(weights); err != nil {
			return err
		}
		if ropts.Rotations, err = parseWFCRotations(rotations); err != nil {
			return err
		}
		var pins []wfc.Pin
		for _, f := range fixed {
			p, err := parseWFCPin(f)
			if err != nil {
				return err
			}
			pins = append(pins, p)
		}
		if out == "" {
			kd := kitPath
			if strings.EqualFold(filepath.Ext(kd), ".json") {
				kd = filepath.Dir(kd)
			}
			kd = filepath.Clean(kd)
			out = filepath.Join(filepath.Dir(kd), clicore.SanitizeFilePart(filepath.Base(kd))+"-level.scene.yaml")
		}
		if !strings.HasSuffix(strings.ToLower(out), ".scene.yaml") {
			return clicore.Usagef("-o %q must end with .scene.yaml", out)
		}
		if rulesOut != "" && !strings.HasSuffix(strings.ToLower(rulesOut), ".yaml") {
			return clicore.Usagef("-rules %q must end with .yaml", rulesOut)
		}
		if rulesOut != "" && dims[1] != 1 {
			// NSGo Game's WFC rules pair cells left and right or up and down on one 2D grid (pkg/procgen/rules.go:35 in NSGo Game v0.7.0), so they cannot say which pieces stack.
			return clicore.Usagef("-rules writes NSGo Game's 2D WFC rules, which pair cells left and right or up and down only and cannot stack storeys; a %d-storey -size %s needs a height of 1, such as %dx1x%d", dims[1], size, dims[0], dims[2])
		}

		doc := WfcResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "wfc", Diagnostics: []diag.Diagnostic{}}, Kit: kitPath, Size: dims, Seed: seed, Border: border, Budget: budget, Format: format, Variants: []wfc.Variant{}, Pieces: []wfc.PieceCount{}}
		fail := func(err error) error {
			return a.Fail(asJSON, &doc, &doc.JSONResult, err)
		}
		kit, err := wfc.LoadKit(kitPath)
		if err != nil {
			return fail(err)
		}
		doc.Grid, doc.Height = kit.Manifest.Grid, kit.Manifest.WallHeight
		var rules *wfc.Rules
		if example != "" {
			var ex wfc.Example
			rules, ex, err = wfc.LearnRules(kit, example, ropts)
			doc.Example = &ex
		} else if kit.HasTiles() && !connectors {
			rules, err = wfc.TileRules(kit, ropts)
		} else {
			rules, err = wfc.KitRules(kit, ropts)
		}
		if err != nil {
			return fail(err)
		}
		doc.Rules, doc.Variants = rules.Source, rules.Variants
		var rulesData []byte
		if rulesOut != "" {
			nr, err := wfc.KitNSGoRules(rules)
			if err != nil {
				return fail(err)
			}
			if rulesData, err = procgen.EncodeRules(nr); err != nil {
				return fail(err)
			}
			doc.NSGoRules = &wfc.NSGoRulesFile{File: rulesOut, Tiles: len(nr.Tiles), Neighbors: len(nr.Neighbors)}
		}
		res, err := wfc.Solve(rules, wfc.Options{Size: dims, Seed: seed, Pins: pins, Border: border, Budget: budget})
		if err != nil {
			return fail(err)
		}
		doc.Solved, doc.Reason, doc.Decisions, doc.Backtracks, doc.Contradictions = res.Solved, res.Reason, res.Decisions, res.Backtracks, res.Contradictions
		if !res.Solved {
			what := "the pins, border and rules leave no layout"
			if res.Reason == wfc.ReasonBudget {
				what = fmt.Sprintf("no layout within %d backtracks; raise -budget, change -seed or loosen the pins", budget)
			}
			if !asJSON {
				for _, c := range res.Contradictions {
					fmt.Fprintf(a.Stderr, "contradiction at %d,%d,%d%s\n", c.Cell[0], c.Cell[1], c.Cell[2], pinnedNote(c.Pinned))
					for _, n := range c.Neighbours {
						fmt.Fprintf(a.Stderr, "  %s: %s%s\n", n.Dir, strings.Join(n.Options, " "), moreNote(n.More))
					}
				}
			}
			return fail(errors.New(what))
		}
		pls := wfc.Placements(rules, res)
		var data []byte
		type file struct {
			path string
			data []byte
		}
		var extra []file
		if format == FormatGridMap {
			gm, lib := GridMapPaths(out)
			m, err := kitgridmap.FromPlacements(kit, pls, rules.Source == wfc.SourceTiles, clicore.SceneBase(out))
			if err != nil {
				return fail(err)
			}
			libData, err := kitgridmap.LibraryGLB(m.Items)
			if err != nil {
				return fail(err)
			}
			// A grid map names its mesh library, and a scene its grid map, by path from the project root, the scene's directory, where all three are written.
			gmData, gdoc, err := m.Encode(filepath.Base(lib))
			if err != nil {
				return fail(err)
			}
			if data, err = kitgridmap.Scene(clicore.SceneBase(out), "level", filepath.Base(gm)); err != nil {
				return fail(err)
			}
			extra = []file{{lib, libData}, {gm, gmData}}
			doc.GridMap = &GridMapFiles{GridMap: gm, MeshLibrary: lib, Items: len(m.Items), Boxes: len(gdoc.Boxes), Cells: len(gdoc.Cells)}
		} else if data, err = wfc.LevelScene(kit, pls, out, clicore.SceneBase(out)); err != nil {
			return fail(err)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		for _, f := range extra {
			if err := mediaexr.WriteFile(f.path, f.data); err != nil {
				return err
			}
		}
		if err := mediaexr.WriteFile(out, data); err != nil {
			return err
		}
		if rulesOut != "" {
			if err := os.MkdirAll(filepath.Dir(rulesOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(rulesOut, rulesData); err != nil {
				return err
			}
		}
		doc.File, doc.Placed, doc.Pieces = out, len(pls), wfc.Counts(kit, pls)
		if !asJSON {
			fmt.Fprintf(a.Stdout, "%s: %d %s(s) in %dx%dx%d cells (%s rules, seed %d, %d backtracks)\n", out, len(pls), placedNoun(rules), dims[0], dims[1], dims[2], rules.Source, seed, res.Backtracks)
			for _, p := range doc.Pieces {
				fmt.Fprintf(a.Stdout, "  %s x%d\n", p.Piece, p.Count)
			}
			if g := doc.GridMap; g != nil {
				fmt.Fprintf(a.Stdout, "%s: %d boxes and %d cells of %s (%d items)\n", g.GridMap, g.Boxes, g.Cells, g.MeshLibrary, g.Items)
			}
			if r := doc.NSGoRules; r != nil {
				fmt.Fprintf(a.Stdout, "%s: NSGo Game WFC rules of %d tiles and %d neighbour pairs\n", r.File, r.Tiles, r.Neighbors)
			}
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func placedNoun(r *wfc.Rules) string {
	if r.Source == wfc.SourceTiles {
		return "tile"
	}
	return "piece"
}

func pinnedNote(p string) string {
	if p == "" {
		return ""
	}
	return " (pinned " + p + ")"
}

func moreNote(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf(" and %d more", n)
}

func parseWFCSize(s string) ([3]int, error) {
	var out [3]int
	parts := strings.Split(strings.ToLower(strings.TrimSpace(s)), "x")
	if len(parts) != 3 {
		return out, clicore.Usagef("-size %q: want WxHxD, such as 8x1x8", s)
	}
	for i, p := range parts {
		n, err := strconv.Atoi(strings.TrimSpace(p))
		if err != nil || n < 1 {
			return out, clicore.Usagef("-size %q: each of W, H and D must be a whole number of cells, at least 1", s)
		}
		out[i] = n
	}
	if out[0]*out[1]*out[2] > wfc.MaxCells {
		return out, clicore.Usagef("-size %q is more than %d cells", s, wfc.MaxCells)
	}
	return out, nil
}

func parseWFCWeights(s string) (map[string]float64, error) {
	out := map[string]float64{}
	for _, part := range clicore.SplitClipList(s) {
		name, val, ok := strings.Cut(part, "=")
		w, err := strconv.ParseFloat(strings.TrimSpace(val), 64)
		if !ok || strings.TrimSpace(name) == "" || err != nil {
			return nil, clicore.Usagef("-weights %q: want piece=weight", part)
		}
		out[strings.TrimSpace(name)] = w
	}
	return out, nil
}

func parseWFCRotations(s string) (map[string][]int, error) {
	out := map[string][]int{}
	for _, part := range clicore.SplitClipList(s) {
		name, val, ok := strings.Cut(part, "=")
		if !ok || strings.TrimSpace(name) == "" {
			return nil, clicore.Usagef("-rotations %q: want piece=rot/rot", part)
		}
		for _, r := range strings.Split(val, "/") {
			n, err := strconv.Atoi(strings.TrimSpace(r))
			if err != nil {
				return nil, clicore.Usagef("-rotations %q: %q is no turn in degrees", part, r)
			}
			out[strings.TrimSpace(name)] = append(out[strings.TrimSpace(name)], n)
		}
	}
	return out, nil
}

func parseWFCPin(s string) (wfc.Pin, error) {
	p := wfc.Pin{Rot: -1}
	cell, what, ok := strings.Cut(s, "=")
	coords := strings.Split(cell, ",")
	if !ok || len(coords) != 3 {
		return p, clicore.Usagef("-fixed %q: want x,y,z=piece[@rot]", s)
	}
	for i, c := range coords {
		n, err := strconv.Atoi(strings.TrimSpace(c))
		if err != nil {
			return p, clicore.Usagef("-fixed %q: %q is no cell index", s, c)
		}
		p.Cell[i] = n
	}
	piece, rot, hasRot := strings.Cut(strings.TrimSpace(what), "@")
	p.Piece = strings.TrimSpace(piece)
	if p.Piece == "" {
		return p, clicore.Usagef("-fixed %q names no piece", s)
	}
	if hasRot {
		n, err := strconv.Atoi(strings.TrimSpace(rot))
		if err != nil || (n != 0 && n != 90 && n != 180 && n != 270) {
			return p, clicore.Usagef("-fixed %q: rot must be 0, 90, 180 or 270", s)
		}
		p.Rot = n
	}
	return p, nil
}
