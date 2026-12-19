package cmdt

import (
	"flag"
	"fmt"
	"math"
	"strings"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshuvcopy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
)

var TrussCommand = &clikit.Command{
	Name:    "truss",
	Args:    "<input.glb>",
	Summary: "Convert mesh edges into structural truss struts, cages and joint nodes",
	Define:  trssDefine,
}

type trssResult struct {
	clikit.Result
	authormeshuvcopy.TrussReport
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
	fs.Float64Var(&radius, "radius", authormeshuvcopy.DefaultTrussRadius, "strut cylinder radius in `metres` (> 0)")
	fs.IntVar(&sides, "sides", authormeshuvcopy.DefaultTrussSides, fmt.Sprintf("radial segments `N` per strut (%d-%d)", authormeshuvcopy.MinTrussSides, authormeshuvcopy.MaxTrussSides))
	fs.Float64Var(&featureAngle, "feature-angle", authormeshuvcopy.DefaultTrussFeatureAngleDeg, "dihedral angle threshold in `degrees` (0-180); when > 0, skips interior edges between faces flatter than this angle")
	fs.BoolVar(&nodes, "nodes", true, "place spherical/octahedral joint connector nodes at vertices incident to kept edges")
	fs.Float64Var(&nodeScale, "node-scale", authormeshuvcopy.DefaultTrussNodeScale, fmt.Sprintf("joint node radius multiplier `f` relative to -radius (%.1f-%.1f)", authormeshuvcopy.MinTrussNodeScale, authormeshuvcopy.MaxTrussNodeScale))
	fs.BoolVar(&keepOriginal, "keep-original", false, "retain the original solid mesh underneath the generated truss frame")
	fs.StringVar(&colorHex, "color", authormeshuvcopy.DefaultTrussColor, "strut material sRGB hex colour `#RRGGBB`")
	fs.Float64Var(&metallic, "metallic", authormeshuvcopy.DefaultTrussMetallic, "strut material PBR metallic factor `f` in [0, 1]")
	fs.Float64Var(&roughness, "roughness", authormeshuvcopy.DefaultTrussRoughness, "strut material PBR roughness factor `f` in [0, 1]")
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
		if sides < authormeshuvcopy.MinTrussSides || sides > authormeshuvcopy.MaxTrussSides {
			return clikit.Usagef("-sides must be between %d and %d, got %d", authormeshuvcopy.MinTrussSides, authormeshuvcopy.MaxTrussSides, sides)
		}
		if math.IsNaN(featureAngle) || math.IsInf(featureAngle, 0) || featureAngle < 0 || featureAngle > 180 {
			return clikit.Usagef("-feature-angle must be in [0, 180], got %v", featureAngle)
		}
		if math.IsNaN(nodeScale) || math.IsInf(nodeScale, 0) || nodeScale < authormeshuvcopy.MinTrussNodeScale || nodeScale > authormeshuvcopy.MaxTrussNodeScale {
			return clikit.Usagef("-node-scale must be in [%.1f, %.1f], got %v", authormeshuvcopy.MinTrussNodeScale, authormeshuvcopy.MaxTrussNodeScale, nodeScale)
		}
		if math.IsNaN(metallic) || math.IsInf(metallic, 0) || metallic < 0 || metallic > 1 {
			return clikit.Usagef("-metallic must be in [0, 1], got %v", metallic)
		}
		if math.IsNaN(roughness) || math.IsInf(roughness, 0) || roughness < 0 || roughness > 1 {
			return clikit.Usagef("-roughness must be in [0, 1], got %v", roughness)
		}
		if _, err := authormeshuvcopy.ParseTrussColor(colorHex); err != nil {
			return clikit.Usagef("-color %q must be a 6-digit hex colour (#RRGGBB)", colorHex)
		}

		rep, err := authormeshuvcopy.BuildTrussGLB(args[0], strings.TrimSpace(out), authormeshuvcopy.TrussOptions{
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
