package clidraw

import (
	"cmp"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/gen/sceneterraingen"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenespline"
)

// curveSplines are the interpolations -spline takes, of kiln curve and of kiln splineik.
var curveSplines = []string{scenescatter.CurveSplineCatmullRom, scenescatter.CurveSplineBezier, scenescatter.CurveSplinePolyline, scenescatter.CurveSplineNURBS}

// curveCommand sweeps a 3D spline with a bevel profile or deforms/arrays a mesh along a spline into a game-ready GLB.
var CurveCommand = &cliassemble2.Command{
	Name:    "curve",
	Args:    "[curve.yaml]",
	Summary: "Sweep a pipe, strip, curb, guardrail, rail track, trench, tunnel, molding or custom profile along a spline curve, or deform/array a 3D mesh along it",
	Define:  defineCurve,
}

type CurveResult struct {
	clicore.JSONResult
	Input       string                         `json:"input,omitempty"`
	DeformInput string                         `json:"deformInput,omitempty"`
	File        string                         `json:"file"`
	Bytes       int                            `json:"bytes"`
	Meshes      int                            `json:"meshes"`
	Materials   int                            `json:"materials"`
	Stats       scenescatter.CurveMeshStats    `json:"stats"`
	DeformStats *scenescatter.CurveDeformStats `json:"deformStats,omitempty"`
	// Section describes a profile that comes with its own materials, such as curb or guardrail, or one of -profile-points.
	Section *scenespline.SplineExtrudeStats `json:"section,omitempty"`
}

func defineCurve(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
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
		taperCurve      string
		order           int
		endpoint        bool
		twist           float64
		sag             float64
		closed          bool
		caps            bool
		doubleSided     bool
		uvScale         float64
		vertexColorT    bool
		color           string
		material        string
		metallic        float64
		roughness       float64
		preset          string
		deformPath      string
		deformAxis      string
		deformOffset    float64
		stretchToFit    bool
		arrayFitCurve   bool
		arrayCount      int
		arrayGap        float64
		rigidInstances  bool
		out             string
		asJSON          bool
	)
	fs.StringVar(&pointsStr, "points", "", "semicolon-separated `x,y,z` control points (e.g. \"0,0,0;1,0.5,0;2,0,0\")")
	fs.StringVar(&preset, "preset", "", "use the control points of a built-in pipe path `name` instead of -points: "+strings.Join(scenescatter.CurvePresets, ", "))
	fs.StringVar(&profile, "profile", scenescatter.CurveProfileCircle, "cross-section `profile`: circle, rect, ribbon or custom (the profilePoints of a curve file, or -profile-points), or one with its own size and materials along a Catmull-Rom spline: "+strings.Join(curveSections, ", "))
	fs.StringVar(&spline, "spline", scenescatter.CurveSplineCatmullRom, "spline interpolation `type`: catmull-rom, bezier, polyline or nurbs")
	fs.Float64Var(&radius, "radius", scenescatter.DefaultCurveRadius, "tube radius in `metres` for -profile circle")
	fs.Float64Var(&width, "width", scenescatter.DefaultCurveWidth, "cross-section width in `metres` for -profile rect or ribbon, or instead of the size of -profile curb and the like")
	fs.Float64Var(&height, "height", scenescatter.DefaultCurveHeight, "cross-section height in `metres` for -profile rect, or instead of the size of -profile curb and the like")
	fs.IntVar(&segments, "segments", scenescatter.DefaultCurveSegments, "subdivisions `N` per control-point span ("+fmt.Sprint(scenespline.DefaultSplineSubdiv)+" by default for -profile curb and the like)")
	fs.IntVar(&profileSegments, "profile-segments", scenescatter.DefaultCurveProfileSegments, "radial segments `N` for -profile circle")
	fs.Float64Var(&taper, "taper", 1, "end profile scale `factor` linearly interpolated from 1 at start to factor at end")
	fs.StringVar(&taperCurve, "taper-curve", "", "semicolon-separated `t,scale` keys of a smooth taper curve over normalized arc length, multiplying -taper and point radius (e.g. \"0,0.2;0.3,1;1,0\")")
	fs.IntVar(&order, "order", scenescatter.DefaultCurveNURBSOrder, "NURBS `order` 2-6, one more than the degree (with -spline nurbs)")
	fs.BoolVar(&endpoint, "endpoint", false, "clamp an open NURBS curve to reach its first and last control points (with -spline nurbs)")
	fs.Float64Var(&twist, "twist", 0, "total axial twist in `degrees` from start to end of the curve")
	fs.Float64Var(&sag, "sag", 0, "catenary gravity droop in `metres` along -Y between control points")
	fs.BoolVar(&closed, "closed", false, "close the curve into a seamless loop")
	fs.BoolVar(&caps, "caps", true, "cap the start and end of closed profiles on open curves")
	fs.BoolVar(&doubleSided, "double-sided", false, "mark the material double-sided (defaults to true for -profile ribbon)")
	fs.Float64Var(&uvScale, "uv-scale", 1, "V texture tiling `repeats` per metre of cumulative arc length")
	fs.BoolVar(&vertexColorT, "vertex-color-t", false, "write normalized arc-length t in [0,1] to vertex color R (and profile u to G)")
	fs.StringVar(&color, "color", scenescatter.DefaultCurveColor, "material base sRGB `#rrggbb` color")
	fs.Float64Var(&metallic, "metallic", 0, "material metallic `factor` in [0, 1]")
	fs.Float64Var(&roughness, "roughness", scenescatter.DefaultCurveRoughness, "material roughness `factor` in [0, 1]")
	fs.StringVar(&material, "material", "", "material `name` written to the .glb (default unnamed)")
	fs.StringVar(&deformPath, "deform", "", "deform an input .glb/.gltf/.obj/.stl mesh `file` along the curve instead of sweeping a profile")
	fs.StringVar(&deformAxis, "deform-axis", scenescatter.CurveDeformAxisZ, "source mesh forward `axis` mapped along curve arc length: x, y or z (with -deform)")
	fs.Float64Var(&deformOffset, "deform-offset", 0, "starting arc-length `offset` in metres along the curve (with -deform)")
	fs.BoolVar(&stretchToFit, "stretch-to-fit", false, "stretch the deformed mesh or tiled array to span the full curve arc length (with -deform)")
	fs.BoolVar(&arrayFitCurve, "array-fit-curve", false, "repeat the mesh along the curve to fill its arc length (with -deform)")
	fs.IntVar(&arrayCount, "array-count", 0, "repeat the mesh `N` times along the curve, overriding -array-fit-curve (with -deform)")
	fs.Float64Var(&arrayGap, "array-gap", 0, "spacing gap in `metres` between tiled instances along the curve (with -deform)")
	fs.BoolVar(&rigidInstances, "rigid-instances", false, "place rigid unbent instances oriented along the curve tangent instead of bending vertices (with -deform); to place an asset along a path as separate scene objects use kiln pathplace")
	fs.StringVar(&out, "o", "", "output `.glb` file (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")
	fromMesh := defineCurveFromMesh(fs)
	section := defineCurveSection(fs)

	return func(args []string) error {
		if len(args) > 1 {
			return clicore.Usagef("curve takes at most one YAML file, got %d arguments", len(args))
		}
		if out == "" {
			return clicore.Usagef("curve needs -o <out.glb>")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o must end in .glb, got %q", out)
		}

		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

		profile = strings.ToLower(strings.TrimSpace(profile))
		if section.asked(set, profile) {
			var pts [][3]float64
			switch {
			case set["points"] && set["preset"]:
				return clicore.Usagef("-points and -preset both give the control points; use one")
			case set["points"]:
				var err error
				if pts, err = scenespline.ParseSplinePointsFlag(pointsStr); err != nil {
					return clicore.Usagef("-points: %v", err)
				}
			case set["preset"]:
				ctrl, ok := scenescatter.CurvePresetPoints(preset)
				if !ok {
					return clicore.Usagef("-preset must be one of %s", strings.Join(scenescatter.CurvePresets, ", "))
				}
				for _, p := range ctrl {
					pts = append(pts, p.Pos)
				}
			case len(args) == 0:
				return clicore.Usagef("curve -profile %s needs -points \"x,y,z;...\" or -preset <name>", profile)
			}
			spec := scenespline.SplineExtrudeSpec{Profile: profile, Points: pts, Closed: closed, Cap: &caps, UVScale: uvScale}
			if set["segments"] {
				spec.Subdiv = segments
			}
			if set["width"] {
				spec.Width = width
			}
			if set["height"] {
				spec.Height = height
			}
			return section.run(a, set, args, spec, out, asJSON)
		}
		if err := clikit.CheckValue("profile", cmp.Or(profile, scenescatter.CurveProfileCircle), append([]string{scenescatter.CurveProfileCircle, scenescatter.CurveProfileRect, scenescatter.CurveProfileRibbon, scenescatter.CurveProfileCustom}, curveSections...)...); err != nil {
			return err
		}
		if err := clikit.CheckValue("spline", cmp.Or(spline, curveSplines[0]), curveSplines...); err != nil {
			return err
		}
		if set["bank"] {
			return clicore.Usagef("-bank rolls -profile %s or a profile of -profile-points; -twist turns the others", strings.Join(curveSections, ", "))
		}

		var spec scenescatter.CurveMeshSpec
		var inputPath string
		if len(args) == 1 {
			inputPath = args[0]
			data, err := os.ReadFile(inputPath)
			if err != nil {
				return err
			}
			spec, err = scenescatter.ParseCurveSpec(data)
			if err != nil {
				return err
			}
			if spec.Name == "" {
				base := filepath.Base(inputPath)
				spec.Name = strings.TrimSuffix(strings.TrimSuffix(base, ".yaml"), ".curve")
			}
		} else if !set["points"] && !set["preset"] && !set["from-mesh"] {
			return clicore.Usagef("curve needs a curve YAML file, -points \"x,y,z;...\", -preset <name> or -from-mesh <model>")
		}

		if set["points"] {
			if set["preset"] {
				return clicore.Usagef("-points and -preset both give the control points; use one")
			}
			pts, err := scenescatter.ParseCurvePointsFlag(pointsStr)
			if err != nil {
				return clicore.Usagef("-points: %v", err)
			}
			spec.Points = pts
		}
		if set["preset"] {
			if set["from-mesh"] {
				return clicore.Usagef("-preset cannot be combined with -from-mesh, which takes points from the mesh edges")
			}
			pts, ok := scenescatter.CurvePresetPoints(preset)
			if !ok {
				return clicore.Usagef("-preset must be one of %s, got %q", strings.Join(scenescatter.CurvePresets, ", "), preset)
			}
			spec.Points = pts
		}
		if set["profile"] || spec.Profile == "" {
			spec.Profile = profile
		}
		if set["spline"] || spec.Spline == "" {
			spec.Spline = spline
			if !set["spline"] && set["from-mesh"] {
				spec.Spline = scenescatter.CurveSplinePolyline
			}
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
		if set["taper-curve"] {
			keys, err := scenescatter.ParseCurveTaperFlag(taperCurve)
			if err != nil {
				return clicore.Usagef("-taper-curve: %v", err)
			}
			spec.TaperCurve = keys
		}
		if set["order"] {
			spec.Order = order
		}
		if set["endpoint"] {
			spec.Endpoint = endpoint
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
		if set["metallic"] {
			v := metallic
			spec.Metallic = &v
		}
		if set["roughness"] {
			v := roughness
			spec.Roughness = &v
		}
		if set["material"] {
			spec.Material = material
		}

		if handled, err := fromMesh.Run(a, set, spec, inputPath, out, asJSON); handled || err != nil {
			return err
		}

		if deformPath != "" {
			for _, mf := range []string{"material", "metallic", "roughness"} {
				if set[mf] {
					return clicore.Usagef("-%s sets the swept profile's material; -deform keeps the mesh's own materials", mf)
				}
			}
		}
		if deformPath == "" {
			for _, df := range []string{"deform-axis", "deform-offset", "stretch-to-fit", "array-fit-curve", "array-count", "array-gap", "rigid-instances"} {
				if set[df] {
					return clicore.Usagef("-%s requires -deform <mesh>", df)
				}
			}

			builtScene, stats, err := sceneterraingen.BuildCurveMesh(spec)
			if err != nil {
				return err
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

			doc := CurveResult{
				JSONResult: clicore.JSONResult{
					Version:     clicore.JsonVersion,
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
			return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
				fmt.Fprintf(w, "generated %s %s curve (%d verts, %d tris, len %.3f m) -> %s (%d bytes)\n",
					stats.Spline, stats.Profile, stats.Vertices, stats.Triangles, stats.ArcLength, out, len(glbBytes))
			})
		}

		ax := strings.ToLower(strings.TrimSpace(deformAxis))
		if ax != scenescatter.CurveDeformAxisX && ax != scenescatter.CurveDeformAxisY && ax != scenescatter.CurveDeformAxisZ {
			return clicore.Usagef("-deform-axis must be x, y or z, got %q", deformAxis)
		}
		if arrayCount < 0 {
			return clicore.Usagef("-array-count must be >= 0, got %d", arrayCount)
		}

		srcScene, err := scenespline.LoadDeformMesh(deformPath)
		if err != nil {
			return err
		}
		builtScene, dStats, err := scenespline.DeformMeshAlongCurve(srcScene, spec, scenescatter.CurveDeformOptions{
			Axis:           ax,
			Offset:         deformOffset,
			StretchToFit:   stretchToFit,
			ArrayFitCurve:  arrayFitCurve,
			ArrayCount:     arrayCount,
			ArrayGap:       arrayGap,
			RigidInstances: rigidInstances,
		})
		if err != nil {
			return err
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

		stats := scenescatter.CurveMeshStats{
			Spline:        dStats.Spline,
			Profile:       "deform",
			ControlPoints: dStats.ControlPoints,
			SamplePoints:  dStats.SamplePoints,
			ArcLength:     dStats.ArcLength,
			Vertices:      dStats.Vertices,
			Triangles:     dStats.Triangles,
			Closed:        dStats.Closed,
			HasTangents:   dStats.HasTangents,
		}
		doc := CurveResult{
			JSONResult: clicore.JSONResult{
				Version:     clicore.JsonVersion,
				Command:     "curve",
				Diagnostics: []diag.Diagnostic{},
			},
			Input:       inputPath,
			DeformInput: deformPath,
			File:        out,
			Bytes:       len(glbBytes),
			Meshes:      report.Meshes,
			Materials:   report.Materials,
			Stats:       stats,
			DeformStats: &dStats,
		}
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			mode := "deformed"
			if dStats.RigidInstances {
				mode = "instanced"
			}
			fmt.Fprintf(w, "%s %s along %s curve (%dx, axis %s, %d verts, %d tris, len %.3f m) -> %s (%d bytes)\n",
				mode, filepath.Base(deformPath), dStats.Spline, dStats.ArrayCount, dStats.DeformAxis,
				dStats.Vertices, dStats.Triangles, dStats.ArcLength, out, len(glbBytes))
		})
	}
}
