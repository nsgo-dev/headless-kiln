package cmdg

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/project/sceneproject"
)

// gymCommand generates procedural gym, fitness studio, and boxing ring props.
var GymCommand = &clikit.Command{
	Name:    "gym",
	Summary: "Generate procedural boxing rings, squat racks, treadmills, dumbbell racks, punching bags, bench presses, locker banks and fitness studio vignettes",
	Define:  gymkDefine,
}

type gymkResult struct {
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
	HasEmissive bool           `json:"hasEmissive"`
}

func gymkDefine(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		gymType  string
		style    string
		width    float64
		depth    float64
		height   float64
		sceneOut string
		seed     int64
		out      string
		asJSON   bool
	)

	fs.StringVar(&gymType, "type", sceneproject.DefaultGymType,
		fmt.Sprintf("gym `preset`: %s; kiln gen kit boxing makes a boxing gym, with a ring, heavy and speed bags and a bell desk", strings.Join(sceneproject.GymTypes(), ", ")))
	fs.StringVar(&style, "finish", sceneproject.DefaultGymStyle,
		fmt.Sprintf("visual `finish`: %s", strings.Join(sceneproject.GymStyles(), ", ")))
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional NSGo Game v4 `.scene.yaml` path with finish-matched gym lighting")
	fs.Int64Var(&seed, "seed", sceneproject.DefaultGymSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gym takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("gym needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		var (
			widthExplicit  bool
			depthExplicit  bool
			heightExplicit bool
		)
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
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

		opts := sceneproject.GymOptions{
			Type:   gymType,
			Style:  style,
			Width:  width,
			Depth:  depth,
			Height: height,
			Seed:   seed,
		}

		built, gymRep, err := sceneproject.BuildGym(opts)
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

		if sceneOut != "" {
			if err := os.MkdirAll(filepath.Dir(sceneOut), 0o755); err != nil {
				return err
			}
			relGLB, err := filepath.Rel(filepath.Dir(sceneOut), out)
			if err != nil {
				relGLB = out
			}
			sceneYAML, err := sceneproject.BuildGymSceneYAML(filepath.ToSlash(relGLB), gymRep)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		doc := gymkResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "gym",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        gymRep.Type,
			Style:       gymRep.Style,
			Width:       gymRep.Width,
			Depth:       gymRep.Depth,
			Height:      gymRep.Height,
			Seed:        gymRep.Seed,
			File:        out,
			SceneFile:   sceneOut,
			Bytes:       len(glbBytes),
			Meshes:      expRep.Meshes,
			Materials:   gymRep.Materials,
			Vertices:    gymRep.Vertices,
			Triangles:   gymRep.Triangles,
			Bounds:      gymRep.Bounds,
			HasUVs:      gymRep.HasUVs,
			HasTangents: gymRep.HasTangents,
			HasEmissive: gymRep.HasEmissive,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			extra := ""
			if sceneOut != "" {
				extra = fmt.Sprintf(", scene -> %s", sceneOut)
			}
			fmt.Fprintf(w, "generated %s gym asset [%s] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				gymRep.Type, gymRep.Style, gymRep.Width, gymRep.Depth, gymRep.Height, gymRep.Seed, gymRep.Vertices, gymRep.Triangles, out, len(glbBytes), extra)
		})
	}
}
