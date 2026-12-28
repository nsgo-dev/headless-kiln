package clitexpack

import (
	"flag"
	"fmt"
	"io"
	"math"
	"path"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

var VbakeCommand = &cliassemble2.Command{
	Name:    "vbake",
	Args:    "<scene.yaml|model>",
	Summary: "Blender-style bake of a scene's lights and sky (combined, diffuse, direct, indirect, AO or shadow) into vertex colors, COLOR_0 or a named attribute, leaving materials as they are",
	Note:    "For lightmaps and light probes of a scene's lights use kiln bake; for a lightmap PNG of a model under a sun and a sky set by flags use kiln lightbake.",
	Define:  vbakeDefine,
}

type VbakeResult struct {
	clicore.JSONResult
	Input  string `json:"input"`
	Output string `json:"output,omitempty"`
	scenevertex.VertexBakeReport
}

func vbakeDefine(a *cliassemble2.App, fs *flag.FlagSet) func(args []string) error {
	d := scenevertex.DefaultVertexBakeOptions()
	var (
		opts             = d
		typeStr, modeStr string
		objects, exclude string
		outPath          string
		asJSON           bool
	)
	fs.StringVar(&typeStr, "type", string(d.Type), "bake `type`: combined (lit albedo plus emission), diffuse (direct plus indirect light), direct, indirect, ao or shadow")
	fs.IntVar(&opts.Samples, "samples", d.Samples, fmt.Sprintf("hemisphere rays per vertex `N` (1-%d)", scenevertex.MaxVertexBakeSamples))
	fs.IntVar(&opts.Bounces, "bounces", d.Bounces, fmt.Sprintf("diffuse `bounces` of indirect light (0-%d)", scenevertex.MaxVertexBakeBounces))
	fs.Float64Var(&opts.Distance, "distance", 0, "ao: ray `length` in scene units (0 = a quarter of the scene's bounding diagonal)")
	fs.StringVar(&objects, "objects", "", "comma-separated object id `patterns` (*, ?) to bake; every visible object still shadows and bounces light (default all)")
	fs.StringVar(&exclude, "exclude", "", "comma-separated object id `patterns` (*, ?) to leave unbaked")
	fs.StringVar(&modeStr, "mode", string(d.Mode), "combine `mode` with existing COLOR_0: replace, multiply (lightmap over painted albedo) or add")
	fs.BoolVar(&opts.Albedo, "albedo", false, "diffuse, direct, indirect: multiply by the surface's diffuse albedo (Cycles' Color toggle); off bakes pure light for -mode multiply")
	fs.StringVar(&opts.Attr, "attr", "", "write the bake as this VEC4 vertex attribute `name` (COLOR_1 and up, with white in the lower sets a part lacks, or a leading underscore) and keep COLOR_0")
	fs.Float64Var(&opts.SubdivideMaxEdge, "subdivide-max-edge", 0, "first split baked edges longer than this `length` in scene units so lighting resolves (0 = off)")
	fs.Int64Var(&opts.Seed, "seed", d.Seed, "deterministic sampling `seed`")
	fs.StringVar(&outPath, "o", "", "output GLB `file` (required)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("vbake takes one scene or model file, got %d arguments", len(args))
		}
		outPath = strings.TrimSpace(outPath)
		if outPath == "" {
			return clicore.Usagef("vbake needs -o <output.glb>")
		}
		if !strings.EqualFold(filepath.Ext(outPath), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", outPath)
		}
		var err error
		if opts.Type, err = scenevertex.ParseVertexBakeType(typeStr); err != nil {
			return clicore.Usagef("-type: %v", err)
		}
		if opts.Mode, err = scenevertex.ParseVertexBakeMode(modeStr); err != nil {
			return clicore.Usagef("-mode: %v", err)
		}
		set := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
		opts.Objects, opts.Exclude = splitPatterns(objects), splitPatterns(exclude)
		opts.Attr = strings.TrimSpace(opts.Attr)
		lightOnly := opts.Type == scenevertex.VertexBakeDiffuse || opts.Type == scenevertex.VertexBakeDirect || opts.Type == scenevertex.VertexBakeIndirect
		switch {
		case opts.Samples < 1 || opts.Samples > scenevertex.MaxVertexBakeSamples:
			return clicore.Usagef("-samples must be between 1 and %d, got %d", scenevertex.MaxVertexBakeSamples, opts.Samples)
		case opts.Bounces < 0 || opts.Bounces > scenevertex.MaxVertexBakeBounces:
			return clicore.Usagef("-bounces must be between 0 and %d, got %d", scenevertex.MaxVertexBakeBounces, opts.Bounces)
		case math.IsNaN(opts.Distance) || math.IsInf(opts.Distance, 0) || opts.Distance < 0:
			return clicore.Usagef("-distance must be a non-negative number, got %v", opts.Distance)
		case set["distance"] && opts.Type != scenevertex.VertexBakeAO:
			return clicore.Usagef("-distance applies to -type ao only")
		case math.IsNaN(opts.SubdivideMaxEdge) || math.IsInf(opts.SubdivideMaxEdge, 0) || opts.SubdivideMaxEdge < 0:
			return clicore.Usagef("-subdivide-max-edge must be a non-negative number, got %v", opts.SubdivideMaxEdge)
		case opts.Albedo && !lightOnly:
			return clicore.Usagef("-albedo applies to -type diffuse, direct and indirect; combined always includes albedo")
		case opts.Attr != "" && opts.Mode != scenevertex.VertexBakeReplace:
			return clicore.Usagef("-mode %s combines with COLOR_0; drop -attr or use -mode replace", opts.Mode)
		}
		if opts.Attr != "" {
			if err := scenecore4.ValidateVertexColorAttribute(opts.Attr); err != nil {
				return clicore.Usagef("-attr: %v", err)
			}
		}
		for _, p := range append(append([]string{}, opts.Objects...), opts.Exclude...) {
			if _, err := path.Match(p, ""); err != nil {
				return clicore.Usagef("bad object pattern %q: %v", p, err)
			}
		}

		inPath := args[0]
		doc := VbakeResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "vbake"}, Input: inPath}
		sc, ds, err := climesh.LoadMeshInput(inPath)
		if err != nil && sc == nil {
			return err
		}
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		data, rep, err := scenevertex.BakeVertexLightingGLB(sc.Built, opts)
		if err != nil {
			return err
		}
		if err := mediaexr.WriteFile(outPath, data); err != nil {
			return err
		}
		doc.Output, doc.VertexBakeReport = outPath, rep
		return a.FinishReport(asJSON, &doc, &doc.JSONResult, func(w io.Writer) {
			target := "COLOR_0"
			if rep.Attr != "" {
				target = rep.Attr
			}
			fmt.Fprintf(w, "%s (%s %s %s, %d objects, %d verts, %d lights, value %.3f/%.3f/%.3f)\n",
				doc.Output, rep.Type, target, rep.Mode, rep.Objects, rep.Vertices, rep.Lights, rep.MinValue, rep.MeanValue, rep.MaxValue)
		})
	}
}

// splitPatterns splits a comma-separated pattern list, dropping empty entries.
func splitPatterns(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
