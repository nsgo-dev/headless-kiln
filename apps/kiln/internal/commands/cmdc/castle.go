package cmdc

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/scenebiome"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

// castleCommand generates procedural castle throne room and banquet hall interior props kits.
var CastleCommand = &clikit.Command{
	Name:    "castle",
	Summary: "Generate procedural castle throne room and banquet hall interior props (royal thrones, banquet tables, heraldic banners, iron chandeliers, armor stands, great hearths, war tables and throne halls)",
	Define:  cstlDefine,
}

type cstlResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Style       string         `json:"style"`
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

func cstlDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		preset   string
		style    string
		width    float64
		depth    float64
		height   float64
		sceneOut string
		seed     int64
		out      string
		asJSON   bool
	)

	fs.StringVar(&preset, "type", scenebiome.DefaultCastleType,
		fmt.Sprintf("castle interior `preset`: %s; kiln gen kit fortress makes castle walls, towers and keeps", strings.Join(scenebiome.CastleTypes(), ", ")))
	fs.StringVar(&style, "finish", scenebiome.DefaultCastleStyle,
		fmt.Sprintf("castle material `finish`: %s", strings.Join(scenebiome.CastleStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "override asset width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override asset depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override asset height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional NSGo Game v4 `.scene.yaml` path with torchlit hall lighting")
	fs.Int64Var(&seed, "seed", scenebiome.DefaultCastleSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("castle takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("castle needs -o <out.glb>")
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

		opts := scenebiome.CastleOptions{
			Type:   preset,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}
		built, rep, err := scenebiome.BuildCastle(opts)
		if err != nil {
			return clikit.Usagef("%v", err)
		}
		glbBytes, glbRep, err := sceneexportglb.ExportGLB(built, nil)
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
			sceneYAML, err := scenebiome.BuildCastleSceneYAML(filepath.ToSlash(relGLB), rep)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneFile, sceneYAML); err != nil {
				return err
			}
		}

		doc := cstlResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "castle",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        rep.Type,
			Style:       rep.Style,
			Width:       rep.Width,
			Depth:       rep.Depth,
			Height:      rep.Height,
			Seed:        rep.Seed,
			File:        out,
			SceneFile:   sceneFile,
			Bytes:       len(glbBytes),
			Meshes:      glbRep.Meshes,
			Materials:   rep.Materials,
			Vertices:    rep.Vertices,
			Triangles:   rep.Triangles,
			Bounds:      rep.Bounds,
			HasUVs:      rep.HasUVs,
			HasTangents: rep.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneFile != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneFile)
			}
			fmt.Fprintf(w, "generated %s %s castle asset (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				rep.Style, rep.Type, rep.Width, rep.Depth, rep.Height, rep.Seed, rep.Vertices, rep.Triangles, out, len(glbBytes), extra)
		})
	}
}
