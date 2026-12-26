package cmdf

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/f/meshfe"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenewaterbody"
)

// FenceCommand generates a fence with one of two builders: along a path with corners and gates, or a straight modular run.
var FenceCommand = &clikit.Command{
	Name:    "fence",
	Summary: "Generate fences, walls and railings: around a path with corners and gates, or a straight run of picket, iron, ranch-rail, stone or roadblock bays",
	Define:  defineFence,
}

// fencePath builds perimeter fences, walls and railings along a polyline or closed shape.
var fencePath = &clikit.Command{Name: "fence", Define: defineFencePath}

func defineFence(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	path, straight := strings.Join(scenewaterbody.FenceStyles(), ", "), strings.Join(meshfe.MeshfenceStyles, ", ")
	style := fs.String("style", "", fmt.Sprintf("fence `style`: along -points, -rect or -circle %s; a straight run %s (default %s with a path, %s without)", path, straight, scenewaterbody.DefaultFenceStyle, meshfe.MeshfenceStyles[0]))
	builders := clikit.JoinBuilders(a, fs, clikit.Builder{Command: fencePath, For: "the styles along a path"}, clikit.Builder{Command: meshfe.MeshfenceCommand, For: "the straight styles"})
	fs.Lookup("height").Usage = "fence or wall height in `metres` (>= 0.3; 1.2 for the straight styles)"
	return func(args []string) error {
		s := strings.ToLower(strings.TrimSpace(*style))
		if s == "" {
			s = meshfe.MeshfenceStyles[0]
			fs.Visit(func(f *flag.Flag) {
				if f.Name == "points" || f.Name == "rect" || f.Name == "circle" {
					s = scenewaterbody.DefaultFenceStyle
				}
			})
		}
		i := 0
		if slices.Contains(meshfe.MeshfenceStyles, s) {
			i = 1
		} else if !slices.Contains(scenewaterbody.FenceStyles(), s) {
			return clikit.Usagef("-style must be one of %s, %s, got %q", path, straight, *style)
		}
		return builders.Run(i, "-style "+s, map[string]string{"style": s}, args)
	}
}

type fenceResult struct {
	clikit.Result
	Style       string          `json:"style"`
	Closed      bool            `json:"closed"`
	Height      float64         `json:"height"`
	SegmentLen  float64         `json:"segmentLen"`
	Thickness   float64         `json:"thickness"`
	Perimeter   float64         `json:"perimeter"`
	CornerPosts int             `json:"cornerPosts"`
	HasGate     bool            `json:"hasGate"`
	GateAt      float64         `json:"gateAt,omitempty"`
	GateWidth   float64         `json:"gateWidth,omitempty"`
	Damage      float64         `json:"damage,omitempty"`
	Seed        int64           `json:"seed"`
	File        string          `json:"file"`
	Bytes       int             `json:"bytes"`
	Meshes      int             `json:"meshes"`
	Materials   []string        `json:"materials"`
	Vertices    int             `json:"vertices"`
	Triangles   int             `json:"triangles"`
	Bounds      *scenecore4.Box `json:"bounds,omitempty"`
	HasTangents bool            `json:"hasTangents"`
}

func defineFencePath(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		style      string
		pointsStr  string
		rectStr    string
		circleR    float64
		closed     bool
		height     float64
		segmentLen float64
		thickness  float64
		gateAt     float64
		gateWidth  float64
		damage     float64
		seed       int64
		out        string
		asJSON     bool
	)

	fs.StringVar(&style, "style", scenewaterbody.DefaultFenceStyle, fmt.Sprintf("fence `style`: %s", strings.Join(scenewaterbody.FenceStyles(), ", ")))
	fs.StringVar(&pointsStr, "points", "", "semicolon-separated 2D x,z or 3D x,y,z polyline path `points`")
	fs.StringVar(&rectStr, "rect", "", "rectangular closed perimeter `W,D` in metres centered at origin")
	fs.Float64Var(&circleR, "circle", 0, "circular closed perimeter `radius` in metres centered at origin")
	fs.BoolVar(&closed, "closed", false, "close a -points polyline loop back to the first vertex")
	fs.Float64Var(&height, "height", scenewaterbody.DefaultFenceHeight, "fence or wall height in `metres` (>= 0.3)")
	fs.Float64Var(&segmentLen, "segment-len", scenewaterbody.DefaultFenceSegmentLen, "target post/pillar spacing in `metres` (>= 0.4)")
	fs.Float64Var(&thickness, "thickness", scenewaterbody.DefaultFenceThickness, "wall or post thickness in `metres` (>= 0.04)")
	fs.Float64Var(&gateAt, "gate-at", -1, "carve a gate opening at normalized perimeter `fraction` in [0, 1] (-1 disables)")
	fs.Float64Var(&gateWidth, "gate-width", scenewaterbody.DefaultFenceGateWidth, "clear gate opening width in `metres` (>= 0.4, used with -gate-at)")
	fs.Float64Var(&damage, "damage", 0, "weathering and missing/tilted element `amount` in [0, 1]")
	fs.Int64Var(&seed, "seed", scenewaterbody.DefaultFenceSeed, "deterministic RNG `seed` for procedural variations")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 0 {
			return clikit.Usagef("gen mesh fence takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("gen mesh fence needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		shapeCount := 0
		if set["points"] && strings.TrimSpace(pointsStr) != "" {
			shapeCount++
		}
		if set["rect"] && strings.TrimSpace(rectStr) != "" {
			shapeCount++
		}
		if set["circle"] {
			shapeCount++
		}
		if shapeCount == 0 {
			return clikit.Usagef("-style %s needs one of -points \"x,z;...\", -rect W,D, or -circle R", style)
		}
		if shapeCount > 1 {
			return clikit.Usagef("-points, -rect, and -circle are mutually exclusive")
		}

		var pts [][3]float64
		var err error
		isClosed := closed
		switch {
		case set["points"] && strings.TrimSpace(pointsStr) != "":
			pts, err = scenewaterbody.ParseFencePointsFlag(pointsStr)
			if err != nil {
				return clikit.Usagef("-points: %v", err)
			}
		case set["rect"] && strings.TrimSpace(rectStr) != "":
			w, d, err := scenewaterbody.ParseFenceRectFlag(rectStr)
			if err != nil {
				return clikit.Usagef("-rect: %v", err)
			}
			pts = scenewaterbody.FenceRectPoints(w, d)
			isClosed = true
		default:
			if circleR <= 0 {
				return clikit.Usagef("-circle radius must be positive, got %v", circleR)
			}
			pts = scenewaterbody.FenceCirclePoints(circleR, segmentLen)
			isClosed = true
		}

		if set["gate-width"] && !set["gate-at"] {
			return clikit.Usagef("-gate-width requires -gate-at <0..1>")
		}

		spec := scenewaterbody.FenceSpec{
			Style:      style,
			Points:     pts,
			Closed:     isClosed,
			Height:     height,
			SegmentLen: segmentLen,
			Thickness:  thickness,
			GateWidth:  gateWidth,
			Damage:     damage,
			Seed:       seed,
		}
		if set["gate-at"] {
			g := gateAt
			spec.GateAt = &g
		}

		builtScene, stats, err := scenewaterbody.BuildFence(spec)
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

		bounds := stats.Bounds
		doc := fenceResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "fence",
				Diagnostics: []diag.Diagnostic{},
			},
			Style:       stats.Style,
			Closed:      stats.Closed,
			Height:      stats.Height,
			SegmentLen:  stats.SegmentLen,
			Thickness:   stats.Thickness,
			Perimeter:   stats.Perimeter,
			CornerPosts: stats.CornerPosts,
			HasGate:     stats.HasGate,
			GateAt:      stats.GateAt,
			GateWidth:   stats.GateWidth,
			Damage:      stats.Damage,
			Seed:        stats.Seed,
			File:        out,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   stats.Materials,
			Vertices:    stats.Vertices,
			Triangles:   stats.Triangles,
			Bounds:      &bounds,
			HasTangents: stats.HasTangents,
		}
		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			fmt.Fprintf(w, "generated fence %s (%.2fm perimeter, height %.2fm, %d tris, materials: %s) -> %s (%d bytes)\n",
				stats.Style, stats.Perimeter, stats.Height, stats.Triangles, strings.Join(stats.Materials, ","), out, len(glbBytes))
		})
	}
}
