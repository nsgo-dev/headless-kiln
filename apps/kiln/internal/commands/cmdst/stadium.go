package cmdst

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

// stadiumCommand generates procedural sports stadium, field, and arena props:
// regulation soccer goals, basketball hoops, tiered grandstand bleachers,
// twin-pylon LED scoreboards, lattice floodlight towers, covered dugouts,
// championship trophy podiums, and miniature sports stadium dioramas.
var StadiumCommand = &clikit.Command{
	Name:    "stadium",
	Summary: "Generate procedural sports stadium props: soccer goals, basketball hoops, bleachers, scoreboards, floodlight towers, dugouts, trophy podiums and mini stadiums",
	Define:  defineStadium,
}

type stadiumResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Palette     string         `json:"palette"`
	Tiers       int            `json:"tiers"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	File        string         `json:"file"`
	SceneFile   string         `json:"sceneFile,omitempty"`
	Bytes       int            `json:"bytes"`
	Meshes      int            `json:"meshes"`
	Materials   []string       `json:"materials"`
	Vertices    int            `json:"vertices"`
	Triangles   int            `json:"triangles"`
	Bounds      scenecore4.Box `json:"bounds"`
	HasUVs      bool           `json:"hasUVs"`
	HasTangents bool           `json:"hasTangents"`
}

func defineStadium(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		stadiumType string
		palette     string
		tiers       int
		width       float64
		depth       float64
		height      float64
		sceneOut    string
		seed        int64
		out         string
		asJSON      bool
	)

	fs.StringVar(&stadiumType, "type", sceneobject.DefaultStadiumType,
		fmt.Sprintf("sports stadium prop `preset`: %s", strings.Join(sceneobject.StadiumTypes(), ", ")))
	fs.StringVar(&palette, "palette", sceneobject.DefaultStadiumPalette,
		fmt.Sprintf("team color and lighting `palette`: %s", strings.Join(sceneobject.StadiumPalettes(), ", ")))
	fs.IntVar(&tiers, "tiers", sceneobject.DefaultStadiumTiers,
		fmt.Sprintf("seating `rows` for bleachers and mini-stadium (%d..%d)", sceneobject.MinStadiumTiers, sceneobject.MaxStadiumTiers))
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional NSGo Game v4 `.scene.yaml` path with stadium floodlight/daylight lighting")
	fs.Int64Var(&seed, "seed", sceneobject.DefaultStadiumSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("stadium takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("stadium needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		var (
			tiersExplicit  bool
			widthExplicit  bool
			depthExplicit  bool
			heightExplicit bool
		)
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "tiers":
				tiersExplicit = true
			case "width":
				widthExplicit = true
			case "depth":
				depthExplicit = true
			case "height":
				heightExplicit = true
			}
		})
		if widthExplicit && width <= 0 {
			return clikit.Usagef("-width must be positive, got %v", width)
		}
		if depthExplicit && depth <= 0 {
			return clikit.Usagef("-depth must be positive, got %v", depth)
		}
		if heightExplicit && height <= 0 {
			return clikit.Usagef("-height must be positive, got %v", height)
		}

		spec := sceneobject.StadiumSpec{
			Type:          stadiumType,
			Palette:       palette,
			Tiers:         tiers,
			TiersExplicit: tiersExplicit,
			Width:         width,
			Depth:         depth,
			Height:        height,
			Seed:          seed,
		}

		builtScene, stats, err := sceneobject.BuildStadium(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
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

		if sceneOut != "" {
			if err := os.MkdirAll(filepath.Dir(sceneOut), 0o755); err != nil {
				return err
			}
			relGLB, err := filepath.Rel(filepath.Dir(sceneOut), out)
			if err != nil {
				relGLB = out
			}
			sceneYAML, err := sceneobject.BuildStadiumSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		doc := stadiumResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "stadium",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Palette:     stats.Palette,
			Tiers:       stats.Tiers,
			Width:       stats.Width,
			Depth:       stats.Depth,
			Height:      stats.Height,
			Seed:        stats.Seed,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      stats.Bounds,
			HasUVs:      stats.HasUVs,
			HasTangents: stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s stadium asset [palette %s, tiers %d] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				stats.Type, stats.Palette, stats.Tiers, stats.Width, stats.Depth, stats.Height, stats.Seed, stats.Vertices, stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
