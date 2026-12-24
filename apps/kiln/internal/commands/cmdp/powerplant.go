package cmdp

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenepreflight"
)

// powerplantCommand generates procedural industrial power plant, electrical substation,
// and energy facility props (cooling towers, transformer banks, turbine generators,
// pylon towers, control panels, pipe manifolds, solar arrays, and substation yards).
var PowerplantCommand = &clikit.Command{
	Name:    "powerplant",
	Summary: "Generate procedural industrial power plant, electrical substation and energy facility props (cooling towers, transformer banks, turbine generators, pylon towers, control panels, pipe manifolds, solar arrays and substation yards)",
	Define:  pwplDefineCommand,
}

type pwplResult struct {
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

func pwplDefineCommand(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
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

	fs.StringVar(&assetType, "type", scenepreflight.DefaultPowerplantType,
		fmt.Sprintf("powerplant `preset`: %s", strings.Join(scenepreflight.PowerplantTypes(), ", ")))
	fs.StringVar(&style, "finish", scenepreflight.DefaultPowerplantStyle,
		fmt.Sprintf("material and atmosphere `finish`: %s", strings.Join(scenepreflight.PowerplantStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "optional width override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "optional depth override in `metres` (> 0; 0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "optional height override in `metres` (> 0; 0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional companion `.scene.yaml` path with industrial lighting and hero framing")
	fs.Int64Var(&seed, "seed", scenepreflight.DefaultPowerplantSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("powerplant takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("powerplant needs -o <out.glb>")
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

		opts := scenepreflight.PowerplantOptions{
			Type:   assetType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		built, pwplRep, err := scenepreflight.BuildPowerplant(opts)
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
			sceneYAML, err := scenepreflight.BuildPowerplantSceneYAML(filepath.ToSlash(relGLB), pwplRep)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneFile, sceneYAML); err != nil {
				return err
			}
		}

		doc := pwplResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "powerplant",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        pwplRep.Type,
			Style:       pwplRep.Style,
			Width:       pwplRep.Width,
			Depth:       pwplRep.Depth,
			Height:      pwplRep.Height,
			Seed:        pwplRep.Seed,
			Output:      out,
			File:        out,
			SceneFile:   sceneFile,
			Bytes:       len(glbBytes),
			Meshes:      expRep.Meshes,
			Materials:   pwplRep.Materials,
			Vertices:    pwplRep.Vertices,
			Triangles:   pwplRep.Triangles,
			Bounds:      pwplRep.Bounds,
			HasUVs:      pwplRep.HasUVs,
			HasTangents: pwplRep.HasTangents,
			HasEmissive: pwplRep.HasEmissive,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneFile != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneFile)
			}
			fmt.Fprintf(w, "generated powerplant %s [%s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				pwplRep.Type, pwplRep.Style, pwplRep.Width, pwplRep.Depth, pwplRep.Height, pwplRep.Seed, pwplRep.Vertices, pwplRep.Triangles, out, len(glbBytes), extra)
		})
	}
}
