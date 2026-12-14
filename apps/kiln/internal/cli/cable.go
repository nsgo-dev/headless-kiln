package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/media"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// cableCommand generates procedural hanging catenary cables, powerlines, chains,
// ropes, industrial pipes, and festival bunting with baked wind-sway vertex colors.
var cableCommand = &command{
	name:    "cable",
	summary: "Generate procedural hanging catenary cables, powerlines, chains, ropes, pipes and bunting",
	define:  defineCable,
}

type cableResult struct {
	result
	Style           string       `json:"style"`
	Anchors         [][3]float64 `json:"anchors"`
	Spans           int          `json:"spans"`
	Sag             float64      `json:"sag"`
	Radius          float64      `json:"radius"`
	Segments        int          `json:"segments"`
	Count           int          `json:"count"`
	Wind            float64      `json:"wind"`
	Seed            int64        `json:"seed"`
	ArcLength       float64      `json:"arcLength"`
	File            string       `json:"file"`
	Bytes           int          `json:"bytes"`
	Meshes          int          `json:"meshes"`
	Materials       []string     `json:"materials"`
	Vertices        int          `json:"vertices"`
	Triangles       int          `json:"triangles"`
	Bounds          scene.Box    `json:"bounds"`
	HasTangents     bool         `json:"hasTangents"`
	HasVertexColors bool         `json:"hasVertexColors"`
}

func defineCable(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		style    string
		anchors  string
		sag      float64
		radius   float64
		segments int
		count    int
		wind     float64
		seed     int64
		out      string
		asJSON   bool
	)
	fs.StringVar(&style, "style", scene.CableStyleCable, "cable `style`: cable, powerline, chain, rope, pipe, or bunting")
	fs.StringVar(&anchors, "anchors", scene.DefaultCableAnchors, "semicolon-separated `x,y,z` anchor points for one or more spans")
	fs.Float64Var(&sag, "sag", scene.DefaultCableSag, "catenary mid-span droop in `metres` (0 for taut)")
	fs.Float64Var(&radius, "radius", scene.DefaultCableRadius, "wire, rope, pipe or chain cross-section radius in `metres`")
	fs.IntVar(&segments, "segments", scene.DefaultCableSegments, "catenary subdivision segments `N` per span (2-512)")
	fs.IntVar(&count, "count", scene.DefaultCableCount, "parallel bundled strand count `N` (1-16)")
	fs.Float64Var(&wind, "wind", scene.DefaultCableWind, "lateral wind sway displacement at mid-span in `metres`")
	fs.Int64Var(&seed, "seed", scene.DefaultCableSeed, "deterministic RNG `seed` for bundle phase variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return usagef("cable takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return usagef("cable needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}

		anchorPts, err := scene.ParseCableAnchorsFlag(anchors)
		if err != nil {
			return usagef("-anchors: %v", err)
		}
		if radius <= 0 {
			return usagef("-radius must be > 0, got %v", radius)
		}
		if segments < 2 || segments > 512 {
			return usagef("-segments must be between 2 and 512, got %d", segments)
		}
		if count < 1 || count > 16 {
			return usagef("-count must be between 1 and 16, got %d", count)
		}

		spec := scene.CableSpec{
			Style:    style,
			Anchors:  anchorPts,
			Sag:      sag,
			Radius:   radius,
			Segments: segments,
			Count:    count,
			Wind:     wind,
			Seed:     seed,
		}
		builtScene, stats, err := scene.BuildCable(spec)
		if err != nil {
			return usagef("%v", err)
		}

		glbBytes, report, err := scene.ExportGLB(builtScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := media.WriteFile(out, glbBytes); err != nil {
			return err
		}

		doc := cableResult{
			result: result{
				Version:     jsonVersion,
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
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s (%d span(s), %d strand(s), %.2fm arc, sag %.2fm, %d tris) -> %s (%d bytes)\n",
				stats.Style, stats.Spans, stats.Count, stats.ArcLength, stats.Sag, stats.Triangles, out, len(glbBytes))
		})
	}
}
