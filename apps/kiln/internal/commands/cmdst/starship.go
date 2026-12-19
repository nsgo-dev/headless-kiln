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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

// starshipCommand generates procedural sci-fi starships, dropships, drones, and spaceport
// hangar kit assets with faction liveries, landing-gear toggle, and optional .scene.yaml.
var StarshipCommand = &clikit.Command{
	Name:    "starship",
	Summary: "Generate procedural sci-fi starships, dropships, drones, landing pads and spaceport hangar bays",
	Define:  defineStarship,
}

type starshipResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Faction     string         `json:"faction"`
	Length      float64        `json:"length"`
	Landed      bool           `json:"landed"`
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
	HasEmissive bool           `json:"hasEmissive"`
}

func defineStarship(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		shipType string
		faction  string
		length   float64
		landed   bool
		sceneOut string
		seed     int64
		out      string
		asJSON   bool
	)

	fs.StringVar(&shipType, "type", scenewaterbody.DefaultStarshipType,
		"starship `preset`: "+strings.Join(scenewaterbody.StarshipTypes(), ", "))
	fs.StringVar(&faction, "faction", scenewaterbody.DefaultStarshipFaction,
		"faction hull and emissive `livery`: "+strings.Join(scenewaterbody.StarshipFactions(), ", "))
	fs.Float64Var(&length, "length", 0,
		"optional overall length override in `metres` (0 uses preset default)")
	fs.BoolVar(&landed, "landed", scenewaterbody.DefaultStarshipLanded,
		"deploy landing gear/skids grounded at y=0 (false retracts gear for in-flight spawns)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional companion NSGo Game v4 `.scene.yaml` path with orbital/hangar lighting")
	fs.Int64Var(&seed, "seed", scenewaterbody.DefaultStarshipSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("starship takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("starship needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		lengthExplicit := false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "length" {
				lengthExplicit = true
			}
		})
		if lengthExplicit && length <= 0 {
			return clikit.Usagef("-length must be positive, got %v", length)
		}

		landedVal := landed
		spec := scenewaterbody.StarshipSpec{
			Type:    shipType,
			Faction: faction,
			Length:  length,
			Landed:  &landedVal,
			Seed:    seed,
		}
		builtScene, stats, err := scenewaterbody.BuildStarship(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		glbBytes, report, err := scenewaterbody.ExportStarshipGLB(builtScene, stats)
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
			sceneBytes, err := scenewaterbody.BuildStarshipSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneBytes); err != nil {
				return err
			}
		}

		doc := starshipResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "starship",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Faction:     stats.Faction,
			Length:      stats.Length,
			Landed:      stats.Landed,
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
			HasEmissive: stats.HasEmissive,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			mode := "landed"
			if !stats.Landed {
				mode = "in-flight"
			}
			fmt.Fprintf(w, "generated starship %s [%s/%s] (length %.2fm, %d tris) -> %s (%d bytes)%s\n",
				stats.Type, stats.Faction, mode, stats.Length, stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
