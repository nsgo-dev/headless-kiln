package cmdt

import (
	"flag"
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/author"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"
)

var TrussCommand = &clikit.Command{
	Name:    "truss",
	Args:    "<input.glb>",
	Summary: "Convert mesh edges into structural truss struts, cages and joint nodes",
	Define:  trssDefine,
}

type trssResult struct {
	clikit.Result
	author.TrussReport
}

func trssDefine(a *clikit.IO, fs *flag.FlagSet) func(args []string) error {
	var (
		radius       float64
		sides        int
		featureAngle float64
		nodes        bool
		nodeScale    float64
		keepOriginal bool
		colorHex     string
		metallic     float64
		roughness    float64
		out          string
		asJSON       bool
	)
	fs.Float64Var(&radius, "radius", author.DefaultTrussRadius, "strut cylinder radius in `metres` (> 0)")
	fs.IntVar(&sides, "sides", author.DefaultTrussSides, fmt.Sprintf("radial segments `N` per strut (%d-%d)", author.MinTrussSides, author.MaxTrussSides))
	fs.Float64Var(&featureAngle, "feature-angle", author.DefaultTrussFeatureAngleDeg, "dihedral angle threshold in `degrees` (0-180); when > 0, skips interior edges between faces flatter than this angle")
	fs.BoolVar(&nodes, "nodes", true, "place spherical/octahedral joint connector nodes at vertices incident to kept edges")
	fs.Float64Var(&nodeScale, "node-scale", author.DefaultTrussNodeScale, fmt.Sprintf("joint node radius multiplier `f` relative to -radius (%.1f-%.1f)", author.MinTrussNodeScale, author.MaxTrussNodeScale))
	fs.BoolVar(&keepOriginal, "keep-original", false, "retain the original solid mesh underneath the generated truss frame")
	fs.StringVar(&colorHex, "color", author.DefaultTrussColor, "strut material sRGB hex colour `#RRGGBB`")
	fs.Float64Var(&metallic, "metallic", author.DefaultTrussMetallic, "strut material PBR metallic factor `f` in [0, 1]")
	fs.Float64Var(&roughness, "roughness", author.DefaultTrussRoughness, "strut material PBR roughness factor `f` in [0, 1]")
	fs.StringVar(&out, "o", "", "output `.glb` file path (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clikit.Usagef("truss takes one <input.glb> file, got %d arguments", len(args))
		}
		if strings.TrimSpace(out) == "" {
			return clikit.Usagef("-o is required")
		}
		if math.IsNaN(radius) || math.IsInf(radius, 0) || radius <= 0 {
			return clikit.Usagef("-radius must be > 0, got %v", radius)
		}
		if sides < author.MinTrussSides || sides > author.MaxTrussSides {
			return clikit.Usagef("-sides must be between %d and %d, got %d", author.MinTrussSides, author.MaxTrussSides, sides)
		}
		if math.IsNaN(featureAngle) || math.IsInf(featureAngle, 0) || featureAngle < 0 || featureAngle > 180 {
			return clikit.Usagef("-feature-angle must be in [0, 180], got %v", featureAngle)
		}
		if math.IsNaN(nodeScale) || math.IsInf(nodeScale, 0) || nodeScale < author.MinTrussNodeScale || nodeScale > author.MaxTrussNodeScale {
			return clikit.Usagef("-node-scale must be in [%.1f, %.1f], got %v", author.MinTrussNodeScale, author.MaxTrussNodeScale, nodeScale)
		}
		if math.IsNaN(metallic) || math.IsInf(metallic, 0) || metallic < 0 || metallic > 1 {
			return clikit.Usagef("-metallic must be in [0, 1], got %v", metallic)
		}
		if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1 {
			return clikit.Usagef("-roughness must be in [0, 1], got %v", roughness)
		}
		if _, err := author.ParseTrussColor(colorHex); err != nil {
			return clikit.Usagef("-color %q must be a 6-digit hex colour (#RRGGBB)", colorHex)
		}

		rep, err := author.BuildTrussGLB(args[0], strings.TrimSpace(out), author.TrussOptions{
			Radius:          radius,
			Sides:           sides,
			FeatureAngleDeg: featureAngle,
			Nodes:           nodes,
			NodeScale:       nodeScale,
			KeepOriginal:    keepOriginal,
			Color:           colorHex,
			Metallic:        metallic,
			Roughness:       roughness,
		})
		if err != nil {
			return err
		}

		doc := trssResult{
			Result:      clikit.Result{Version: clikit.JSONVersion, Command: "truss"},
			TrussReport: rep,
		}
		if !asJSON {
			fmt.Fprintf(a.Stdout,
				"%s (edges %d kept/%d unique, skipped-flat %d, nodes %d, tris %d->%d)\n",
				rep.Output,
				rep.KeptEdges, rep.UniqueEdges, rep.SkippedFlatEdges,
				rep.JointNodes, rep.TrianglesBefore, rep.TrianglesAfter)
		}
		return a.Finish(asJSON, &doc, &doc.Result)
	}
}
