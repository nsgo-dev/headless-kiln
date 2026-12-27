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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
)

// cyberCommand generates procedural cyberpunk urban street and rooftop assets:
// neon billboards, vending kiosks, HVAC units, holo terminals, cyber barricades,
// rooftop relay dishes, noodle bars, and complete neon alley dioramas.
var CyberCommand = clikit.WithStyles(&clikit.Command{
	Name:    "cyber",
	Summary: "Generate procedural cyberpunk neon billboards, vending kiosks, HVAC units, holo terminals, barricades, rooftop dishes, noodle bars and neon alleys, and cyberpunk bar props (noodle kiosk, synth bar counter, neon sign rig, holo vending machine, chrome barstool, steam vent, alley booth and a whole alley bar)",
	Define:  defineCyber,
}, clikit.Builder{
	Styles:  clikit.SameNames(scenelighting.CyberbarTypes()),
	Command: cybrCommand,
})

type cyberResult struct {
	clikit.Result
	Type        string         `json:"type"`
	Neon        string         `json:"neon"`
	Glow        float64        `json:"glow"`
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

func defineCyber(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		cyberType string
		neon      string
		glow      float64
		width     float64
		depth     float64
		height    float64
		sceneOut  string
		seed      int64
		out       string
		asJSON    bool
	)

	fs.StringVar(&cyberType, "type", scenelighting.DefaultCyberType,
		fmt.Sprintf("cyberpunk asset `preset`: %s", strings.Join(scenelighting.CyberTypes(), ", ")))
	fs.StringVar(&neon, "neon", scenelighting.DefaultCyberNeon,
		fmt.Sprintf("emissive neon accent `palette`: %s", strings.Join(scenelighting.CyberNeons(), ", ")))
	fs.Float64Var(&glow, "glow", scenelighting.DefaultCyberGlow,
		"emissive strength `multiplier` for neon tubes and holograms (0..4)")
	fs.Float64Var(&width, "width", 0, "override prop width in `metres` (0 uses preset default)")
	fs.Float64Var(&depth, "depth", 0, "override prop depth in `metres` (0 uses preset default)")
	fs.Float64Var(&height, "height", 0, "override prop height in `metres` (0 uses preset default)")
	fs.StringVar(&sceneOut, "scene", "",
		"optional NSGo Game v4 `.scene.yaml` path with dark neon-night cyber lighting")
	fs.Int64Var(&seed, "seed", scenelighting.DefaultCyberSeed,
		"deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("cyber takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("cyber needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		var (
			glowExplicit   bool
			widthExplicit  bool
			depthExplicit  bool
			heightExplicit bool
		)
		fs.Visit(func(f *flag.Flag) {
			switch f.Name {
			case "glow":
				glowExplicit = true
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

		spec := scenelighting.CyberSpec{
			Type:         cyberType,
			Neon:         neon,
			Glow:         glow,
			GlowExplicit: glowExplicit,
			Width:        width,
			Depth:        depth,
			Height:       height,
			Seed:         seed,
		}

		builtScene, stats, err := scenelighting.BuildCyber(spec)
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
			sceneYAML, err := scenelighting.BuildCyberSceneYAML(filepath.ToSlash(relGLB), stats)
			if err != nil {
				return err
			}
			if err := mediaexr.WriteFile(sceneOut, sceneYAML); err != nil {
				return err
			}
		}

		doc := cyberResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "cyber",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:        stats.Type,
			Neon:        stats.Neon,
			Glow:        stats.Glow,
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
			fmt.Fprintf(w, "generated %s cyber asset [neon %s, glow %.2f] (%.2fx%.2fx%.2fm, seed %d, %d verts, %d tris) -> %s (%d bytes)%s\n",
				stats.Type, stats.Neon, stats.Glow, stats.Width, stats.Depth, stats.Height, stats.Seed, stats.Vertices, stats.Triangles, out, len(glbBytes), extra)
		})
	}
}
