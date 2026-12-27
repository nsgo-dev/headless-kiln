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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneprop"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

// cableCommand generates procedural hanging catenary cables, powerlines, chains,
// ropes, industrial pipes, and festival bunting with optional wind-sway vertex colors.
var CableCommand = &clikit.Command{
	Name:    "cable",
	Summary: "Generate procedural hanging catenary cables, powerlines, chains, ropes, pipes and bunting",
	Define:  defineCable,
}

type cableResult struct {
	clikit.Result
	Style           string         `json:"style"`
	Anchors         [][3]float64   `json:"anchors"`
	Spans           int            `json:"spans"`
	Sag             float64        `json:"sag"`
	Radius          float64        `json:"radius"`
	Segments        int            `json:"segments"`
	Count           int            `json:"count"`
	Wind            float64        `json:"wind"`
	Seed            int64          `json:"seed"`
	ArcLength       float64        `json:"arcLength"`
	File            string         `json:"file"`
	Bytes           int            `json:"bytes"`
	Meshes          int            `json:"meshes"`
	Materials       []string       `json:"materials"`
	Vertices        int            `json:"vertices"`
	Triangles       int            `json:"triangles"`
	Bounds          scenecore4.Box `json:"bounds"`
	HasTangents     bool           `json:"hasTangents"`
	HasVertexColors bool           `json:"hasVertexColors"`
}

func defineCable(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		style      string
		anchors    string
		sag        float64
		radius     float64
		segments   int
		count      int
		wind       float64
		seed       int64
		windColors bool
		out        string
		asJSON     bool
	)
	fs.StringVar(&style, "style", sceneprop.CableStyleCable, "cable `style`: cable, powerline, chain, rope, pipe, or bunting; kiln gen mesh powerline is the full version of powerline and kiln gen mesh chain of chain")
	fs.StringVar(&anchors, "anchors", sceneprop.DefaultCableAnchors, "semicolon-separated `x,y,z` anchor points for one or more spans")
	fs.Float64Var(&sag, "sag", sceneprop.DefaultCableSag, "catenary mid-span droop in `metres` (0 for taut)")
	fs.Float64Var(&radius, "radius", sceneprop.DefaultCableRadius, "wire, rope, pipe or chain cross-section radius in `metres`")
	fs.IntVar(&segments, "segments", sceneprop.DefaultCableSegments, "catenary subdivision segments `N` per span (2-512)")
	fs.IntVar(&count, "count", sceneprop.DefaultCableCount, "parallel bundled strand count `N` (1-16)")
	fs.Float64Var(&wind, "wind", sceneprop.DefaultCableWind, "lateral wind sway displacement at mid-span in `metres`")
	fs.Int64Var(&seed, "seed", sceneprop.DefaultCableSeed, "deterministic RNG `seed` for bundle phase variations")
	fs.BoolVar(&windColors, "wind-colors", false, "write wind weights into COLOR_0 (R=sway, 0 at the anchors to 1 mid-span, G=position along the span, B=strand phase, A=1), which viewers multiply into the base color")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("cable takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("cable needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		anchorPts, err := sceneprop.ParseCableAnchorsFlag(anchors)
		if err != nil {
			return clikit.Usagef("-anchors: %v", err)
		}
		if radius <= 0 {
			return clikit.Usagef("-radius must be > 0, got %v", radius)
		}
		if segments < 2 || segments > 512 {
			return clikit.Usagef("-segments must be between 2 and 512, got %d", segments)
		}
		if count < 1 || count > 16 {
			return clikit.Usagef("-count must be between 1 and 16, got %d", count)
		}

		spec := sceneprop.CableSpec{
			Style:      style,
			Anchors:    anchorPts,
			Sag:        sag,
			Radius:     radius,
			Segments:   segments,
			Count:      count,
			Wind:       wind,
			Seed:       seed,
			WindColors: windColors,
		}
		builtScene, stats, err := sceneprop.BuildCable(spec)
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

		doc := cableResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "cable",
				Diagnostics: []diag.Diagnostic{},
			},
			Style:           stats.Style,
			Anchors:         stats.Anchors,
			Spans:           stats.Spans,
			Sag:             stats.Sag,
			Radius:          stats.Radius,
			Segments:        stats.Segments,
			Count:           stats.Count,
			Wind:            stats.Wind,
			Seed:            stats.Seed,
			ArcLength:       stats.ArcLength,
			File:            out,
			Bytes:           len(glbBytes),
			Meshes:          report.Meshes,
			Materials:       stats.Materials,
			Vertices:        stats.Vertices,
			Triangles:       stats.Triangles,
			Bounds:          stats.Bounds,
			HasTangents:     stats.HasTangents,
			HasVertexColors: stats.HasVertexColors,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s (%d span(s), %d strand(s), %.2fm arc, sag %.2fm, %d tris) -> %s (%d bytes)\n",
				stats.Style, stats.Spans, stats.Count, stats.ArcLength, stats.Sag, stats.Triangles, out, len(glbBytes))
		})
	}
}
