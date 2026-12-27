package cmdj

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculptgrid"
)

// jungleCommand generates procedural Mesoamerican jungle temple, overgrown ziggurat, and ancient relic prop assets.
var JungleCommand = clikit.WithStyles(&clikit.Command{
	Name:    "jungle",
	Summary: "Generate procedural Mesoamerican jungle temple, overgrown ziggurat and ancient relic prop assets (step ziggurats, jaguar statues, vine pillars, sun altars, rope bridges, stone totems, cenote pools and jungle sanctum vignettes), and jungle ruin sanctuary props (idol altar, mossy stele, ruined archway, brazier plinth, offering basin, totem pillar, stepped dais and a whole sanctuary)",
	Define:  jnglDefineCommand,
}, clikit.Builder{
	Styles:  sameNames(scenesculptgrid.SanctuaryTypes()),
	Command: snctCommand,
})

// sameNames pairs each of names with itself, for a clikit.Builder whose styles keep their names.
func sameNames(names []string) [][2]string {
	var pairs [][2]string
	for _, n := range names {
		pairs = append(pairs, [2]string{n, n})
	}
	return pairs
}

type jnglResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Style       string         `json:"style"`
	Width       float64        `json:"width"`
	Depth       float64        `json:"depth"`
	Height      float64        `json:"height"`
	Seed        int64          `json:"seed"`
	Output      string         `json:"output"`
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
	HasEmissive bool           `json:"hasEmissive"`
}

func jnglDefineCommand(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		assetType string
		style     string
		width     float64
		depth     float64
		height    float64
		sceneOut  string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&assetType, "type", scenevertex.DefaultJungleType,
		fmt.Sprintf("jungle temple `preset`: %s", strings.Join(scenevertex.JungleTypes(), ", ")))
	fs.StringVar(&style, "finish", scenevertex.DefaultJungleStyle,
		fmt.Sprintf("atmospheric material `finish`: %s", strings.Join(scenevertex.JungleStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional companion `.scene.yaml` path with jungle canopy sky and temple brazier lighting")
	fs.Int64Var(&seed, "seed", scenevertex.DefaultJungleSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("jungle takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("jungle needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if set["width"] && width <= 0 {
			return clikit.Usagef("-width must be positive, got %v", width)
		}
		if set["depth"] && depth <= 0 {
			return clikit.Usagef("-depth must be positive, got %v", depth)
		}
		if set["height"] && height <= 0 {
			return clikit.Usagef("-height must be positive, got %v", height)
		}

		opts := scenevertex.JungleOptions{
			Type:   assetType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		built, jnglRep, err := scenevertex.BuildJungle(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, expRep, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		sceneFile := strings.TrimSpace(sceneOut)
		if sceneFile != "" {
			if err := os.MkdirAll(filepath.Dir(sceneFile), 0o755); err != nil {
				return err
			}
			relGLB, relErr := filepath.Rel(filepath.Dir(sceneFile), out)
			if relErr != nil || relGLB == "" {
				relGLB = filepath.Base(out)
			}
			sceneYAML, err := scenevertex.BuildJungleSceneYAML(filepath.ToSlash(relGLB), jnglRep)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneFile, sceneYAML); err != nil {
				return err
			}
		}

		doc := jnglResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "jungle",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        jnglRep.Type,
			Style:       jnglRep.Style,
			Width:       jnglRep.Width,
			Depth:       jnglRep.Depth,
			Height:      jnglRep.Height,
			Seed:        jnglRep.Seed,
			Output:      out,
			File:        out,
			SceneFile:   sceneFile,
			Bytes:       len(glbBytes),
			Meshes:      expRep.Meshes,
			Materials:   jnglRep.Materials,
			Vertices:    jnglRep.Vertices,
			Triangles:   jnglRep.Triangles,
			Bounds:      jnglRep.Bounds,
			HasUVs:      jnglRep.HasUVs,
			HasTangents: jnglRep.HasTangents,
			HasEmissive: jnglRep.HasEmissive,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneFile != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneFile)
			}
			fmt.Fprintf(w, "generated jungle %s [%s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				jnglRep.Type, jnglRep.Style, jnglRep.Width, jnglRep.Depth, jnglRep.Height, jnglRep.Seed, jnglRep.Vertices, jnglRep.Triangles, out, len(glbBytes), extra)
		})
	}
}
