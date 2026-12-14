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

// curveCommand sweeps a 3D spline with a bevel profile into a game-ready GLB mesh.
var curveCommand = &command{
	name:    "curve",
	args:    "[curve.yaml]",
	summary: "Generate a 3D mesh by sweeping a bevel profile along a spline curve",
	define:  defineCurve,
}

type curveResult struct {
	result
	Input     string               `json:"input,omitempty"`
	File      string               `json:"file"`
	Bytes     int                  `json:"bytes"`
	Meshes    int                  `json:"meshes"`
	Materials int                  `json:"materials"`
	Stats     scene.CurveMeshStats `json:"stats"`
}

func defineCurve(a *app, fs *flag.FlagSet) func([]string) error {
	var (
		pointsStr       string
		profile         string
		spline          string
		radius          float64
		width           float64
		height          float64
		segments        int
		profileSegments int
		taper           float64
		twist           float64
		sag             float64
		closed          bool
		caps            bool
		doubleSided     bool
		uvScale         float64
		vertexColorT    bool
		color           string
		out             string
		asJSON          bool
	)
	fs.StringVar(&pointsStr, "points", "", "semicolon-separated `x,y,z` control points (e.g. \"0,0,0;1,0.5,0;2,0,0\")")
	fs.StringVar(&profile, "profile", scene.CurveProfileCircle, "bevel cross-section `profile`: circle, rect, ribbon or custom")
	fs.StringVar(&spline, "spline", scene.CurveSplineCatmullRom, "spline interpolation `type`: catmull-rom, bezier or polyline")
	fs.Float64Var(&radius, "radius", scene.DefaultCurveRadius, "tube radius in `metres` for -profile circle")
	fs.Float64Var(&width, "width", scene.DefaultCurveWidth, "cross-section width in `metres` for -profile rect or ribbon")
	fs.Float64Var(&height, "height", scene.DefaultCurveHeight, "cross-section height in `metres` for -profile rect")
	fs.IntVar(&segments, "segments", scene.DefaultCurveSegments, "subdivisions `N` per control-point span")
	fs.IntVar(&profileSegments, "profile-segments", scene.DefaultCurveProfileSegments, "radial segments `N` for -profile circle")
	fs.Float64Var(&taper, "taper", 1, "end profile scale `factor` linearly interpolated from 1 at start to factor at end")
	fs.Float64Var(&twist, "twist", 0, "total axial twist in `degrees` from start to end of the curve")
	fs.Float64Var(&sag, "sag", 0, "catenary gravity droop in `metres` along -Y between control points")
	fs.BoolVar(&closed, "closed", false, "close the curve into a seamless loop")
	fs.BoolVar(&caps, "caps", true, "cap the start and end of closed profiles on open curves")
	fs.BoolVar(&doubleSided, "double-sided", false, "mark the material double-sided (defaults to true for -profile ribbon)")
	fs.Float64Var(&uvScale, "uv-scale", 1, "V texture tiling `repeats` per metre of cumulative arc length")
	fs.BoolVar(&vertexColorT, "vertex-color-t", false, "write normalized arc-length t in [0,1] to vertex color R (and profile u to G)")
	fs.StringVar(&color, "color", scene.DefaultCurveColor, "material base sRGB `#rrggbb` color")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) > 1 {
			return usagef("curve takes at most one YAML file, got %d arguments", len(args))
		}
		if out == "" {
			return usagef("curve needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return usagef("-o must end in .glb, got %q", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		var spec scene.CurveMeshSpec
		var inputPath string
		if len(args) == 1 {
			inputPath = args[0]
			data, err := os.ReadFile(inputPath)
			if err != nil {
				return err
			}
			spec, err = scene.ParseCurveSpec(data)
			if err != nil {
				return err
			}
			if spec.Name == "" {
				base := filepath.Base(inputPath)
				spec.Name = strings.TrimSuffix(strings.TrimSuffix(base, ".yaml"), ".curve")
			}
		} else if !set["points"] {
			return usagef("curve needs either a curve YAML file or -points \"x,y,z;...\"")
		}

		if set["points"] {
			pts, err := scene.ParseCurvePointsFlag(pointsStr)
			if err != nil {
				return usagef("-points: %v", err)
			}
			spec.Points = pts
		}
		if set["profile"] || spec.Profile == "" {
			spec.Profile = profile
		}
		if set["spline"] || spec.Spline == "" {
			spec.Spline = spline
		}
		if set["radius"] {
			spec.Radius = radius
		}
		if set["width"] {
			spec.Width = width
		}
		if set["height"] {
			spec.Height = height
		}
		if set["segments"] {
			spec.Segments = segments
		}
		if set["profile-segments"] {
			spec.ProfileSegments = profileSegments
		}
		if set["taper"] {
			v := taper
			spec.Taper = &v
		}
		if set["twist"] {
			spec.TwistDeg = twist
		}
		if set["sag"] {
			spec.Sag = sag
		}
		if set["closed"] {
			spec.Closed = closed
		}
		if set["caps"] {
			v := caps
			spec.Caps = &v
		}
		if set["double-sided"] {
			v := doubleSided
			spec.DoubleSided = &v
		}
		if set["uv-scale"] {
			v := uvScale
			spec.UVScale = &v
		}
		if set["vertex-color-t"] {
			spec.VertexColorT = vertexColorT
		}
		if set["color"] {
			spec.Color = color
		}

		builtScene, stats, err := scene.BuildCurveMesh(spec)
		if err != nil {
			return err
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

		doc := curveResult{
			result: result{
				Version:     jsonVersion,
				Command:     "curve",
				Diagnostics: []diag.Diagnostic{},
			},
			Input:     inputPath,
			File:      out,
			Bytes:     len(glbBytes),
			Meshes:    report.Meshes,
			Materials: report.Materials,
			Stats:     stats,
		}
		return a.finishReport(asJSON, &doc, &doc.result, func(w io.Writer) {
			fmt.Fprintf(w, "generated %s %s curve (%d verts, %d tris, len %.3f m) -> %s (%d bytes)\n",
				stats.Spline, stats.Profile, stats.Vertices, stats.Triangles, stats.ArcLength, out, len(glbBytes))
		})
	}
}
