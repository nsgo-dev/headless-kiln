package cmdt

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/level/landscape"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit/timber"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/t/meshtr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// TreeCommand generates a tree with one of two builders: leaf cards on branching bark tubes, or solid low-poly foliage.
var TreeCommand = &clikit.Command{
	Name:    "tree",
	Summary: "Generate a tree with optional wind weights, its foliage leaf cards on branching bark (oak, pine, birch, dead, bush) or solid low-poly crowns (palm, deadwood, pine, oak, birch)",
	Define:  defineTree,
}

// treeCards builds a tree of bark tubes and double-sided leaf cards with outward spherical canopy normals and optional wind-sway vertex colors, in two materials.
var treeCards = &clikit.Command{Name: "tree", Define: defineTreeCards}

// Builds of a tree, in the order of its builders.
var treeBuilds = []string{"cards", "solid"}

// treeCardStyles are the styles treeCards builds; meshtr.MeshtreeStyles are those of the solid builder.
var treeCardStyles = []string{scenevfx.TreePresetOak, scenevfx.TreePresetPine, scenevfx.TreePresetBirch, scenevfx.TreePresetDead, scenevfx.TreePresetBush}

func defineTree(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	style := fs.String("style", scenevfx.TreePresetOak, "tree `style`: "+strings.Join(treeCardStyles, ", ")+", or with solid foliage "+strings.Join(meshtr.MeshtreeStyles, ", ")+"; pine is a spruce with boughs of needles down to the ground, or with -levels, -branches, -gnarl, -leaf-density or -leaf-size a pine of bare branches and tufts; kiln gen mesh bush makes berry bushes, ferns and other shrubs")
	build := fs.String("build", "", "foliage `build`: cards, leaf cards on branches, or solid, closed low-poly crowns (default cards where the style has them)")
	builders := clikit.JoinBuilders(a, fs, clikit.Builder{Command: treeCards, For: "-build cards"}, clikit.Builder{Command: meshtr.MeshtreeCommand, For: "-build solid"})
	fs.Lookup("height").Usage = "tree height in `metres` (0 uses the style's default; 5 for -build solid)"
	fs.Lookup("wind-colors").Usage = "write wind-sway weights into COLOR_0 (R=height, G=branch bend, B=flutter phase; R=height, G=flutter for -build solid), which viewers multiply into the base color"
	fs.Lookup("trunk-radius").Usage = "base trunk radius in `metres` (0 scales with style and height; 0.2 for -build solid)"
	return func(args []string) error {
		s := strings.ToLower(strings.TrimSpace(*style))
		cards, solid := slices.Contains(treeCardStyles, s), slices.Contains(meshtr.MeshtreeStyles, s)
		if !cards && !solid {
			return clikit.Usagef("-style must be one of %s, palm or deadwood, got %q", strings.Join(treeCardStyles, ", "), *style)
		}
		i := 0
		if !cards {
			i = 1
		}
		if *build != "" {
			if i = slices.Index(treeBuilds, *build); i < 0 {
				return clikit.Usagef("-build must be cards or solid, got %q", *build)
			}
			if i == 0 && !cards || i == 1 && !solid {
				return clikit.Usagef("-style %s has no -build %s; %s has", s, *build, strings.Join([][]string{treeCardStyles, meshtr.MeshtreeStyles}[i], ", "))
			}
		}
		return builders.Run(i, "-build "+treeBuilds[i]+" of "+s, map[string]string{"style": s}, args)
	}
}

type treeResult struct {
	clikit.Result
	Style         string         `json:"style"`
	Build         string         `json:"build"`
	File          string         `json:"file"`
	Bytes         int            `json:"bytes"`
	Meshes        int            `json:"meshes"`
	Materials     int            `json:"materials"`
	Preset        string         `json:"preset"`
	Seed          int64          `json:"seed"`
	Levels        int            `json:"levels"`
	Branches      int            `json:"branches"`
	LeafCards     int            `json:"leafCards"`
	BarkVertices  int            `json:"barkVertices"`
	BarkTriangles int            `json:"barkTriangles"`
	LeafVertices  int            `json:"leafVertices"`
	LeafTriangles int            `json:"leafTriangles"`
	Bounds        scenecore4.Box `json:"bounds"`
	HasTangents   bool           `json:"hasTangents"`
	HasWindColors bool           `json:"hasWindColors"`
}

func defineTreeCards(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		preset      string
		seed        int64
		height      float64
		trunkRadius float64
		levels      int
		branches    int
		gnarl       float64
		leafDensity float64
		leafSize    float64
		barkColor   string
		leafColor   string
		windColors  bool
		plain       bool
		out         string
		asJSON      bool
	)
	fs.StringVar(&preset, "style", scenevfx.TreePresetOak, "tree `style`: "+strings.Join(treeCardStyles, ", "))
	fs.Int64Var(&seed, "seed", scenevfx.DefaultTreeSeed, "deterministic RNG `seed`")
	fs.Float64Var(&height, "height", 0, "target tree height in `metres` (0 uses style default)")
	fs.Float64Var(&trunkRadius, "trunk-radius", 0, "base trunk radius in `metres` (0 scales with style and height)")
	fs.IntVar(&levels, "levels", 0, fmt.Sprintf("branching recursion depth `N` (%d-%d; 0 uses style default)", scenevfx.MinTreeLevels, scenevfx.MaxTreeLevels))
	fs.IntVar(&branches, "branches", 0, "primary child branch count `N` (1-64; 0 uses style default)")
	fs.Float64Var(&gnarl, "gnarl", 0, "branch curvature and organic jitter `factor` (>= 0; omit for style default)")
	fs.Float64Var(&leafDensity, "leaf-density", 0, "foliage leaf-card density `multiplier` (>= 0, 0 strips leaves; omit for style default)")
	fs.Float64Var(&leafSize, "leaf-size", 0, "leaf card size in `metres` (0 scales with style and height)")
	fs.StringVar(&barkColor, "bark-color", "", "bark material base sRGB `#rrggbb` color (empty uses style default)")
	fs.StringVar(&leafColor, "leaf-color", "", "foliage material base sRGB `#rrggbb` color (empty uses style default)")
	fs.BoolVar(&windColors, "wind-colors", false, "write wind-sway weights into COLOR_0 (R=height, G=branch bend, B=flutter phase, A=1), which viewers multiply into the base color")
	fs.BoolVar(&plain, "plain", false, "flat colours and full leaf cards for maps of your own, without the bark and leaf images")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh tree takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("gen mesh tree needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		spec := scenevfx.TreeSpec{
			Preset:      preset,
			Seed:        seed,
			Height:      height,
			TrunkRadius: trunkRadius,
			Levels:      levels,
			Branches:    branches,
			LeafSize:    leafSize,
			BarkColor:   barkColor,
			LeafColor:   leafColor,
			WindColors:  windColors,
			Textured:    !plain,
		}
		if set["gnarl"] {
			v := gnarl
			spec.Gnarl = &v
		}
		if set["leaf-density"] {
			v := leafDensity
			spec.LeafDensity = &v
		}

		// It checks the flags for the spruce too.
		builtScene, stats, err := scenevfx.BuildTree(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		branched := slices.ContainsFunc([]string{"levels", "branches", "gnarl", "leaf-density", "leaf-size"}, func(name string) bool { return set[name] })
		switch {
		case plain:
		case stats.Preset == scenevfx.TreePresetPine && !branched:
			if builtScene, stats, err = landscape.Tree(spec); err != nil {
				return err
			}
		default:
			if err := timber.DressTree(builtScene.Built, stats.Preset, barkColor, leafColor, seed); err != nil {
				return err
			}
		}
		glbBytes, report, err := sceneexportglb.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc := treeResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "tree",
				Diagnostics: []diag.Diagnostic{},
			},
			File:          out,
			Bytes:         len(glbBytes),
			Meshes:        report.Meshes,
			Materials:     report.Materials,
			Style:         stats.Preset,
			Build:         "cards",
			Preset:        stats.Preset,
			Seed:          stats.Seed,
			Levels:        stats.Levels,
			Branches:      stats.Branches,
			LeafCards:     stats.LeafCards,
			BarkVertices:  stats.BarkVertices,
			BarkTriangles: stats.BarkTriangles,
			LeafVertices:  stats.LeafVertices,
			LeafTriangles: stats.LeafTriangles,
			Bounds:        stats.Bounds,
			HasTangents:   stats.HasTangents,
			HasWindColors: stats.HasWindColors,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s tree (seed %d, %d branches, %d leaf cards, %d bark tris, %d leaf tris) -> %s (%d bytes)\n",
				stats.Preset, stats.Seed, stats.Branches, stats.LeafCards, stats.BarkTriangles, stats.LeafTriangles, out, len(glbBytes))
		})
	}
}
