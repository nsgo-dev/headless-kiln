package cmdst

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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneobject"
)

// stairsCommand generates procedural game stairs, spiral staircases, ramps, ladders and landings.
var StairsCommand = &clikit.Command{
	Name:    "stairs",
	Summary: "Generate procedural game stairs, spiral staircases, ramps, ladders and landings",
	Define:  defineStairs,
}

type stairsResult struct {
	clikit.Result
	Type               string          `json:"type"`
	Style              string          `json:"style"`
	Height             float64         `json:"height"`
	Width              float64         `json:"width"`
	StepCount          int             `json:"stepCount"`
	RiserHeight        float64         `json:"riserHeight"`
	TreadDepth         float64         `json:"treadDepth"`
	SlopeAngleDeg      float64         `json:"slopeAngleDeg"`
	Railings           string          `json:"railings"`
	RailingHeight      float64         `json:"railingHeight"`
	Turn               string          `json:"turn,omitempty"`
	Turns              float64         `json:"turns,omitempty"`
	Radius             float64         `json:"radius,omitempty"`
	Support            string          `json:"support,omitempty"`
	Length             float64         `json:"length,omitempty"`
	TiltDeg            float64         `json:"tiltDeg,omitempty"`
	BottomLanding      float64         `json:"bottomLanding,omitempty"`
	TopLanding         float64         `json:"topLanding,omitempty"`
	EntryAnchor        [3]float64      `json:"entryAnchor"`
	ExitAnchor         [3]float64      `json:"exitAnchor"`
	File               string          `json:"file"`
	Bytes              int             `json:"bytes"`
	Meshes             int             `json:"meshes"`
	Materials          []string        `json:"materials"`
	Vertices           int             `json:"vertices"`
	Triangles          int             `json:"triangles"`
	Bounds             *scenecore4.Box `json:"bounds"`
	HasTangents        bool            `json:"hasTangents"`
	CollisionFile      string          `json:"collisionFile,omitempty"`
	CollisionBytes     int             `json:"collisionBytes,omitempty"`
	CollisionVertices  int             `json:"collisionVertices,omitempty"`
	CollisionTriangles int             `json:"collisionTriangles,omitempty"`
}

func defineStairs(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
	var (
		stairsType    string
		style         string
		height        float64
		width         float64
		stepHeight    float64
		stepDepth     float64
		railings      string
		railingHeight float64
		turn          string
		turns         float64
		radius        float64
		length        float64
		tiltDeg       float64
		bottomLanding float64
		topLanding    float64
		collisionOut  string
		out           string
		asJSON        bool

		steps                int
		support              string
		baseColor, railColor string
	)
	fs.StringVar(&stairsType, "type", sceneobject.DefaultStairsType, "traversal `type`: straight, l-shaped, u-shaped, spiral, ramp, or ladder; kiln gen mesh ladder is the full version of ladder")
	fs.StringVar(&style, "finish", sceneobject.DefaultStairsStyle, "material `finish`: stone, wood, metal, scifi, or concrete")
	fs.Float64Var(&height, "height", sceneobject.DefaultStairsHeight, "total floor-to-floor rise in `metres`")
	fs.Float64Var(&width, "width", sceneobject.DefaultStairsWidth, "flight, ramp, or ladder width in `metres` (0.55m default for ladders unless set)")
	fs.Float64Var(&stepHeight, "step-height", sceneobject.DefaultStairsStepHeight, "maximum riser height in `metres` for character-controller step-up compliance")
	fs.Float64Var(&stepDepth, "step-depth", sceneobject.DefaultStairsStepDepth, "tread run depth in `metres`")
	fs.IntVar(&steps, "steps", 0, fmt.Sprintf("exact number of `steps` or rungs up to %d, instead of the fewest that -step-height allows", sceneobject.MaxStairsSteps))
	fs.StringVar(&support, "support", sceneobject.StairsSupportFrame, "`support` of the steps: frame (side stringers and risers, or a spiral's struts), solid (filled down to the ground) or none (floating treads)")
	fs.StringVar(&baseColor, "base-color", "", "hex `color` of the treads and structure instead of the finish's")
	fs.StringVar(&railColor, "rail-color", "", "hex `color` of the railings instead of the finish's")
	fs.StringVar(&railings, "railings", sceneobject.DefaultStairsRailings, "railing placement `mode`: both, left, right, or none")
	fs.Float64Var(&railingHeight, "railing-height", sceneobject.DefaultStairsRailingHeight, "handrail height above tread or landing surface in `metres`")
	fs.StringVar(&turn, "turn", sceneobject.DefaultStairsTurn, "turn `direction` for l-shaped, u-shaped, and spiral stairs: left or right")
	fs.Float64Var(&turns, "turns", sceneobject.DefaultStairsSpiralTurns, "number of full 360-degree `revolutions` for spiral stairs")
	fs.Float64Var(&radius, "radius", sceneobject.DefaultStairsSpiralRadius, "outer `radius` in metres for spiral stairs")
	fs.Float64Var(&length, "length", 0, "horizontal run `length` in metres for ramps (0 uses ~12 degree accessible slope)")
	fs.Float64Var(&tiltDeg, "tilt", 0, "tilt angle from vertical in `degrees` for ladders (0-25)")
	fs.Float64Var(&bottomLanding, "bottom-landing", 0, "optional bottom landing depth in `metres`")
	fs.Float64Var(&topLanding, "top-landing", 0, "optional top landing depth in `metres`")
	fs.StringVar(&collisionOut, "collision", "", "optional output `.glb` path for simplified smooth-slope collision proxy mesh")
	fs.StringVar(&out, "o", "", "output `.glb` file")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		// The former generator's -railings was a switch, so a script's "-railings -o x.glb" gives it the next flag as its value.
		if mode := strings.ToLower(strings.TrimSpace(railings)); mode != "" && !slices.Contains(sceneobject.StairsRailingModes(), mode) {
			return clikit.Usagef("-railings takes both, left, right or none, got %q; the former switch -railings is -railings both", railings)
		}
		if len(args) > 0 {
			return clikit.Usagef("gen mesh stairs takes no positional arguments, got %d", len(args))
		}
		if out == "" {
			return clikit.Usagef("gen mesh stairs needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clikit.Usagef("-o must end in .glb, got %q", out)
		}
		if collisionOut != "" && !strings.EqualFold(filepath.Ext(collisionOut), ".glb") {
			return clikit.Usagef("-collision must end in .glb, got %q", collisionOut)
		}

		setFlags := make(map[string]bool)
		fs.Visit(func(f *flag.Flag) {
			setFlags[f.Name] = true
		})

		// StairsSpec takes 0 for the default, which a flag given as 0 does not ask for.
		for _, size := range []struct {
			name  string
			value float64
		}{{"height", height}, {"width", width}, {"step-height", stepHeight}, {"step-depth", stepDepth}, {"railing-height", railingHeight}, {"turns", turns}, {"radius", radius}} {
			if size.value == 0 {
				return clikit.Usagef("-%s must be above 0", size.name)
			}
		}
		if setFlags["steps"] {
			if setFlags["step-height"] {
				return clikit.Usagef("give -steps or -step-height, not both")
			}
			if steps < 1 {
				return clikit.Usagef("-steps must be at least 1, got %d", steps)
			}
		}

		specWidth := width
		specStepHeight := stepHeight
		if strings.EqualFold(strings.TrimSpace(stairsType), sceneobject.StairsTypeLadder) {
			if !setFlags["width"] {
				specWidth = 0 // let scene default to DefaultLadderWidth
			}
			if !setFlags["step-height"] {
				specStepHeight = 0 // let scene default to DefaultLadderRungSpacing
			}
		}

		spec := sceneobject.StairsSpec{
			Type:          stairsType,
			Style:         style,
			Height:        height,
			Width:         specWidth,
			StepHeight:    specStepHeight,
			StepDepth:     stepDepth,
			Railings:      railings,
			RailingHeight: railingHeight,
			Turn:          turn,
			Turns:         turns,
			Radius:        radius,
			Length:        length,
			TiltDeg:       tiltDeg,
			BottomLanding: bottomLanding,
			TopLanding:    topLanding,
			Steps:         steps,
			Support:       support,
			BaseColor:     baseColor,
			RailColor:     railColor,
		}

		visualScene, colScene, stats, err := sceneobject.BuildStairs(spec)
		if err != nil {
			return clikit.Usagef("%v", err)
		}

		glbBytes, report, err := sceneexportglb.ExportGLB(visualScene.Built, nil)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		if err := mediaexr.WriteFile(out, glbBytes); err != nil {
			return err
		}

		var colBytes int
		if collisionOut != "" {
			colGLB, _, err := sceneexportglb.ExportGLB(colScene.Built, nil)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(collisionOut), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(collisionOut, colGLB); err != nil {
				return err
			}
			colBytes = len(colGLB)
		}

		bounds := stats.Bounds
		doc := stairsResult{
			Result: clikit.Result{
				Version:     clikit.JSONVersion,
				Command:     "stairs",
				Diagnostics: []diag.Diagnostic{},
			},
			Type:          stats.Type,
			Style:         stats.Style,
			Height:        stats.Height,
			Width:         stats.Width,
			StepCount:     stats.StepCount,
			RiserHeight:   stats.RiserHeight,
			TreadDepth:    stats.TreadDepth,
			SlopeAngleDeg: stats.SlopeAngleDeg,
			Railings:      stats.Railings,
			RailingHeight: stats.RailingHeight,
			Turn:          stats.Turn,
			Turns:         stats.Turns,
			Radius:        stats.Radius,
			Support:       stats.Support,
			Length:        stats.Length,
			TiltDeg:       stats.TiltDeg,
			BottomLanding: stats.BottomLanding,
			TopLanding:    stats.TopLanding,
			EntryAnchor:   stats.EntryAnchor,
			ExitAnchor:    stats.ExitAnchor,
			File:          out,
			Bytes:         len(glbBytes),
			Meshes:        report.Meshes,
			Materials:     stats.Materials,
			Vertices:      stats.Vertices,
			Triangles:     stats.Triangles,
			Bounds:        &bounds,
			HasTangents:   stats.HasTangents,
		}
		if collisionOut != "" {
			doc.CollisionFile = collisionOut
			doc.CollisionBytes = colBytes
			doc.CollisionVertices = stats.CollisionVertices
			doc.CollisionTriangles = stats.CollisionTriangles
		}

		return a.FinishReport(asJSON, &doc, &doc.Result, func(w io.Writer) {
			if collisionOut != "" {
				fmt.Fprintf(w, "generated %s %s (rise %.2fm, %d steps, slope %.1f deg, %d tris) -> %s (%d bytes); collision (%d tris) -> %s (%d bytes)\n",
					stats.Style, stats.Type, stats.Height, stats.StepCount, stats.SlopeAngleDeg, stats.Triangles, out, len(glbBytes),
					stats.CollisionTriangles, collisionOut, colBytes)
				return
			}
			fmt.Fprintf(w, "generated %s %s (rise %.2fm, %d steps, slope %.1f deg, %d tris) -> %s (%d bytes)\n",
				stats.Style, stats.Type, stats.Height, stats.StepCount, stats.SlopeAngleDeg, stats.Triangles, out, len(glbBytes))
		})
	}
}
