package clipose

import (
	"flag"
	"fmt"
	"image"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshcolorbake"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/renderlookdev"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
)

var MeshanalysisCommand = &cliassemble2.Command{
	Name:    "meshanalysis",
	Args:    "<input.glb|.gltf|.obj|.stl>",
	Summary: "Run Blender's Mesh Analysis on each mesh part: overhang, wall thickness, self-intersections, quad distortion and sharp edges, with an optional heatmap preview",
	Define:  manDefine,
}

type ManResult struct {
	clicore.JSONResult
	authormeshcolorbake.MeshAnalysisReport
	Preview string `json:"preview,omitempty"`
	Show    string `json:"show,omitempty"`
}

func manDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	opts := authormeshcolorbake.DefaultMeshAnalysisOptions()
	var (
		analyses = strings.Join(authormeshcolorbake.MeshAnalyses, ",")
		failOn   string
		out      string
		show     string
		sz       = clicore.Size{W: 640, H: 360}
		az, el   float64
		asJSON   bool
	)
	fs.StringVar(&analyses, "analyses", analyses, "comma-separated `list` of analyses to run: "+strings.Join(authormeshcolorbake.MeshAnalyses, ", "))
	fs.StringVar(&opts.OverhangAxis, "axis", opts.OverhangAxis, "overhang `axis`, such as -y (faces looking down) or +x")
	fs.Float64Var(&opts.OverhangMin, "overhang-min", opts.OverhangMin, "flag faces whose normal is at least this many `degrees` from the axis")
	fs.Float64Var(&opts.OverhangMax, "overhang-max", opts.OverhangMax, "and at most this many `degrees`")
	fs.Float64Var(&opts.ThicknessMin, "thickness-min", opts.ThicknessMin, "flag walls at least this thick, in `metres`")
	fs.Float64Var(&opts.ThicknessMax, "thickness-max", opts.ThicknessMax, "and at most this thick, in `metres`")
	fs.IntVar(&opts.ThicknessSamples, "thickness-samples", opts.ThicknessSamples, "thickness rays cast per face, `N` in [1, 64]; the thinnest wins")
	fs.Float64Var(&opts.DistortMin, "distort-min", opts.DistortMin, "flag quads whose two triangles bend at least this many `degrees`")
	fs.Float64Var(&opts.DistortMax, "distort-max", opts.DistortMax, "and at most this many `degrees`")
	fs.Float64Var(&opts.SharpMin, "sharp-min", opts.SharpMin, "flag edges whose faces meet at least this many `degrees` apart")
	fs.Float64Var(&opts.SharpMax, "sharp-max", opts.SharpMax, "and at most this many `degrees`")
	fs.StringVar(&failOn, "fail-on", "", "comma-separated `list` of analyses that fail the command when they flag anything")
	fs.StringVar(&out, "o", "", "write a heatmap preview PNG `file` of one analysis, flagged faces blue (mild) to red (worst), the rest grey")
	fs.StringVar(&show, "show", "", "`analysis` the preview colours (default the first one run; needs -o)")
	fs.Var(&sz, "size", "preview size `N|WxH` (needs -o)")
	fs.Float64Var(&az, "az", 35, "preview camera azimuth in `degrees` (needs -o)")
	fs.Float64Var(&el, "el", 25, "preview camera elevation in `degrees`, negative to look from below (needs -o)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("meshanalysis takes one input model file, got %d arguments", len(args))
		}
		opts.Analyses = manSplit(analyses)
		opts.FailOn = manSplit(failOn)
		if len(opts.Analyses) == 0 {
			return clicore.Usagef("-analyses must name at least one analysis")
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		if out == "" {
			for _, name := range []string{"show", "size", "az", "el"} {
				if set[name] {
					return clicore.Usagef("-%s needs -o", name)
				}
			}
		}
		if show == "" {
			show = opts.Analyses[0]
		} else if !slices.Contains(opts.Analyses, show) {
			return clicore.Usagef("-show %s must be one of the analyses run (%s)", show, strings.Join(opts.Analyses, ", "))
		}
		if el < -89 || el > 89 {
			return clicore.Usagef("-el must be in [-89, 89], got %v", el)
		}
		if sz.W < 16 || sz.H < 16 || sz.W > 4096 || sz.H > 4096 {
			return clicore.Usagef("-size must be between 16x16 and 4096x4096, got %dx%d", sz.W, sz.H)
		}

		if err := authormeshcolorbake.ValidateMeshAnalysisOptions(opts); err != nil {
			return clicore.Usagef("%s", strings.TrimPrefix(err.Error(), "meshanalysis: "))
		}
		rep, heat, built, err := authormeshcolorbake.AnalyzeMeshGLB(args[0], opts)
		if err != nil {
			return err
		}
		doc := ManResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "meshanalysis"}, MeshAnalysisReport: rep}
		if out != "" {
			bounds, ok := scenemesh.RestWorldBounds(built)
			if !ok {
				return fmt.Errorf("meshanalysis: %s has no visible geometry to preview", args[0])
			}
			cam := scenecore7.OrbitCamera(bounds, float32(az), float32(el), 0, 40, float32(sz.W)/float32(sz.H))
			img, _ := renderlookdev.RenderTriangleHeat(built, cam, sz.W, sz.H, image.Rectangle{}, heat.Heat(show))
			if err := mediaexr.WritePNG(out, img); err != nil {
				return fmt.Errorf("meshanalysis: %w", err)
			}
			doc.Preview, doc.Show = out, show
		}
		if !rep.Pass {
			doc.Error = "mesh analysis failed: " + strings.Join(rep.Violations, "; ")
		}
		if !asJSON {
			manPrint(a, &doc)
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}

func manSplit(s string) []string {
	var out []string
	for _, f := range strings.Split(s, ",") {
		if f = strings.TrimSpace(strings.ToLower(f)); f != "" && !slices.Contains(out, f) {
			out = append(out, f)
		}
	}
	return out
}

func manPrint(a *cliassemble2.App, doc *ManResult) {
	status := "PASS"
	if !doc.Pass {
		status = "FAIL"
	}
	fmt.Fprintf(a.Stdout, "meshanalysis: %s — %s (%d parts)\n", status, doc.Input, len(doc.Parts))
	tw := tabwriter.NewWriter(a.Stdout, 0, 0, 2, ' ', 0)
	rng := func(name, unit string, r *authormeshcolorbake.MeshAnalysisRange) {
		if r == nil {
			return
		}
		line := fmt.Sprintf("    %s:\tflagged=%d\trange=%.4g..%.4g%s", name, r.Flagged, r.Min, r.Max, unit)
		if r.Worst != nil {
			line += fmt.Sprintf("\tworst=%.4g%s at [%.4g %.4g %.4g]", *r.Worst, unit, r.At[0], r.At[1], r.At[2])
		}
		fmt.Fprintln(tw, line)
	}
	for _, p := range doc.Parts {
		fmt.Fprintf(tw, "  %s#%d (%d tris)\n", p.Node, p.Part, p.Triangles)
		rng("overhang", "°", p.Overhang)
		rng("thickness", "m", p.Thickness)
		if in := p.Intersect; in != nil {
			line := fmt.Sprintf("    intersect:\tpairs=%d\ttriangles=%d", in.Pairs, in.Triangles)
			if len(in.Points) > 0 {
				line += fmt.Sprintf("\tat [%.4g %.4g %.4g]", in.Points[0][0], in.Points[0][1], in.Points[0][2])
			}
			fmt.Fprintln(tw, line)
		}
		rng("distortion", "°", p.Distortion)
		rng("sharp edges", "°", p.Sharp)
	}
	_ = tw.Flush()
	if doc.Preview != "" {
		fmt.Fprintf(a.Stdout, "  preview (%s): %s\n", doc.Show, doc.Preview)
	}
	for _, v := range doc.Violations {
		fmt.Fprintf(a.Stdout, "  - %s\n", v)
	}
}
