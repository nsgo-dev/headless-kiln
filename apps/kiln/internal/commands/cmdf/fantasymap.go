package cmdf

import (
	"flag"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/fantasymap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/nsgo-game/pkg/worldmap"
)

// FantasymapCommand draws an illustrated fantasy world map with its kingdoms, settlements and rivers as data.
var FantasymapCommand = &clikit.Command{
	Name:    "fantasymap",
	Summary: "Generate an illustrated fantasy world map, as Azgaar's Fantasy Map Generator and Wonderdraft do: continents from kiln terrain's generators or a heightmap, rivers draining to the sea, biomes, kingdoms with dashed borders and named settlements, drawn as parchment, atlas or ink with coastline ripples, mountain and tree glyphs, a compass rose and a scale bar, with the kingdoms, settlements and rivers as JSON and optional data layers and an NSGo Game worldmap file",
	Define:  fantasymapDefine,
}

type fantasymapResult struct {
	clikit.Result
	Output   string   `json:"output"`
	Style    string   `json:"style"`
	From     string   `json:"from,omitempty"`
	Layers   []string `json:"layers,omitempty"`
	WorldMap string   `json:"worldmap,omitempty"`
	fantasymap.Data
	Notes []string `json:"notes,omitempty"`
}

// parseSize reads a WxH size.
func parseSize(s string) (int, int, error) {
	a, b, ok := strings.Cut(strings.ToLower(strings.TrimSpace(s)), "x")
	if !ok {
		b = a
	}
	w, err1 := strconv.Atoi(a)
	h, err2 := strconv.Atoi(b)
	if err1 != nil || err2 != nil {
		return 0, 0, fmt.Errorf("-size wants N or WxH in pixels, such as 1024 or 1536x1024, got %q", s)
	}
	return w, h, nil
}

func fantasymapDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		seed      uint64
		size      string
		from      string
		sea       float64
		kingdoms  int
		towns     int
		style     string
		out       string
		layersDir string
		worldPath string
		asJSON    bool
	)
	fs.Uint64Var(&seed, "seed", 1, "random `seed`; the same flags and seed write the same bytes")
	fs.StringVar(&size, "size", fmt.Sprintf("%dx%d", fantasymap.DefaultWidth, fantasymap.DefaultHeight), "image size `N|WxH` in pixels; with -from and no -size, the heightmap's aspect at 1536 pixels across its longer side")
	fs.StringVar(&from, "from", "", "heightmap `file` to draw instead of generating one: a 8- or 16-bit PNG, such as kiln terrain's, or an elevation grid kiln terrain -heightmap reads")
	fs.Float64Var(&sea, "sea", fantasymap.DefaultSea, "`share` of the map under water, which sets the sea level")
	fs.IntVar(&kingdoms, "kingdoms", fantasymap.DefaultKingdoms, fmt.Sprintf("`number` of kingdoms, each grown from a capital (1..%d)", fantasymap.MaxKingdoms))
	fs.IntVar(&towns, "towns", fantasymap.DefaultTowns, fmt.Sprintf("`number` of towns and villages besides the capitals (0..%d)", fantasymap.MaxTowns))
	fs.StringVar(&style, "style", string(fantasymap.StyleParchment), "drawing `style`: "+strings.Join(fantasymap.Styles(), ", "))
	fs.StringVar(&out, "o", "fantasymap.png", "output PNG `file`")
	fs.StringVar(&layersDir, "layers", "", "`dir` to also write land.png, biome.png, region.png (16-bit kingdom ID + 1), height.png and labels.png aligned with the map")
	fs.StringVar(&worldPath, "worldmap", "", "also write the settlements as an NSGo Game worldmap YAML `file`: one room and marker per settlement")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("fantasymap takes no arguments, got %q; give a heightmap with -from", args)
		}
		st, err := fantasymap.ParseStyle(style)
		if err != nil {
			return clikit.Usagef("-style: %v", err)
		}
		w, h, err := parseSize(size)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		sizeSet := false
		fs.Visit(func(f *flag.Flag) { sizeSet = sizeSet || f.Name == "size" })
		o := fantasymap.Options{Seed: seed, Width: w, Height: h, Sea: sea, Kingdoms: kingdoms, Towns: towns}
		if from != "" {
			img, _, err := sceneterraingen.LoadTerrainHeightmap(from, 0, 0)
			if err != nil {
				return clikit.Usagef("-from: %v", err)
			}
			o.From = img
			if !sizeSet {
				o.Width, o.Height = aspectSize(img.Bounds())
			}
		}
		if err := o.Validate(); err != nil {
			return clikit.Usagef("-%v", err)
		}
		if filepath.Ext(out) != ".png" {
			return clikit.Usagef("-o must name a .png file, got %q", out)
		}

		m, err := fantasymap.Generate(o)
		if err != nil {
			return err
		}
		r := fantasymap.Draw(m, st)
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WritePNG(out, r.Image); err != nil {
			return err
		}
		doc := fantasymapResult{Result: clikit.Result{Version: clikit.JSONVersion, Command: "fantasymap", Diagnostics: []diag.Diagnostic{}}, Output: out, Style: string(st), From: from, Data: m.Data(r)}
		if layersDir != "" {
			if err := os.MkdirAll(layersDir, 0o755); err != nil {
				return err
			}
			l := m.Layers(r)
			for _, f := range []struct {
				name string
				img  image.Image
			}{{"land.png", l.Land}, {"biome.png", l.Biome}, {"region.png", l.Region}, {"height.png", l.Height}, {"labels.png", l.Labels}} {
				p := filepath.Join(layersDir, f.name)
				if err := mediaexr.WritePNG(p, f.img); err != nil {
					return err
				}
				doc.Layers = append(doc.Layers, p)
			}
		}
		if worldPath != "" {
			wd, err := m.WorldMap()
			if err != nil {
				return err
			}
			data, err := worldmap.Encode(wd)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(worldPath, data); err != nil {
				return err
			}
			doc.WorldMap = worldPath
		}
		if len(m.Kingdoms) < kingdoms {
			doc.Notes = append(doc.Notes, fmt.Sprintf("only %d of %d kingdoms found room for a capital; lower -sea or -kingdoms", len(m.Kingdoms), kingdoms))
		}
		if got := len(m.Settlements) - len(m.Kingdoms); got < towns {
			doc.Notes = append(doc.Notes, fmt.Sprintf("placed %d of %d towns; lower -towns or -sea, or raise -size", got, towns))
		}
		unlabelled := 0
		for _, s := range doc.Settlements {
			if s.Label == nil {
				unlabelled++
			}
		}
		if unlabelled > 0 && min(o.Width, o.Height) >= 160 {
			doc.Notes = append(doc.Notes, fmt.Sprintf("%d settlement labels found no free place and were left out", unlabelled))
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "%s: %dx%d %s map, %.0f%% land, %d kingdoms, %d settlements, %d rivers\n", out, o.Width, o.Height, st, 100*doc.LandShare, len(doc.Kingdoms), len(doc.Settlements), len(doc.Rivers))
			for _, k := range doc.Kingdoms {
				fmt.Fprintf(w, "  %s (%s): capital %s, %.0f%% of the land\n", k.Name, k.Color, doc.Settlements[k.Capital].Name, 100*k.LandShare)
			}
			for _, p := range doc.Layers {
				fmt.Fprintln(w, "layer:", p)
			}
			if doc.WorldMap != "" {
				fmt.Fprintln(w, "worldmap:", doc.WorldMap)
			}
			for _, n := range doc.Notes {
				fmt.Fprintln(w, "note:", n)
			}
		})
	}
}

// aspectSize is the default image size for a heightmap of bounds b: its aspect at the default width along its longer side.
func aspectSize(b image.Rectangle) (int, int) {
	w, h := float64(b.Dx()), float64(b.Dy())
	long := float64(fantasymap.DefaultWidth)
	if w >= h {
		return int(long), max(fantasymap.MinSide, int(math.Round(long*h/w)))
	}
	return max(fantasymap.MinSide, int(math.Round(long*w/h))), int(long)
}
