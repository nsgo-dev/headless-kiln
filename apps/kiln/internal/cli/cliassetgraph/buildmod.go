package cliassetgraph

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorbuild"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var buildmodCommand = &cliassemble2.Command{
	Name:    "buildmod",
	Args:    "<model.glb|.gltf|.obj|.stl|scene.yaml>",
	Summary: "Apply a Blender-style Build modifier: faces or islands appear (or disappear) one by one, as a per-face build-time attribute for dissolve shaders and/or a baked morph-target clip",
	Define:  defineBuildMod,
}

type BuildModResult struct {
	clicore.JSONResult
	Input string `json:"input"`
	File  string `json:"file,omitempty"`
	Bytes int    `json:"bytes,omitempty"`
	*authorbuild.BuildModReport
}

func defineBuildMod(a *cliassemble2.App, fs *flag.FlagSet) func([]string) error {
	o := authorbuild.DefaultBuildModOptions()
	var (
		randomize bool
		fromStr   string
		out       string
		asJSON    bool
	)
	fs.Float64Var(&o.Start, "start", o.Start, "first `frame` of the build")
	fs.Float64Var(&o.Length, "length", o.Length, "build span in `frames`")
	fs.BoolVar(&o.Reverse, "reverse", false, "remove the pieces over the span instead, last built first")
	fs.StringVar(&o.Order, "order", o.Order, "build `order`: index, random, distance (from -from) or axis (along -axis)")
	fs.BoolVar(&randomize, "randomize", false, "shuffle the order with -seed, as -order random")
	fs.Int64Var(&o.Seed, "seed", 0, "random order `seed`")
	fs.StringVar(&fromStr, "from", "", "distance order origin `x,y,z` in world space (default the model's bounds centre)")
	fs.StringVar(&o.Axis, "axis", o.Axis, "axis order sweep `axis`: x, y or z, signed (-y sweeps top to bottom)")
	fs.StringVar(&o.Per, "per", o.Per, "build `unit`: face, or island to build each connected piece at once")
	fs.StringVar(&o.Attr, "attr", "", "write each face's 0..1 build time to `channel` uv1 (TEXCOORD_1.x) or alpha (COLOR_0 alpha) for a dissolve shader")
	fs.BoolVar(&o.Anim, "bake-morphs", false, "bake the build into morph targets and a weights clip that plays without custom shaders")
	fs.StringVar(&o.Clip, "clip", o.Clip, "baked animation `name`")
	fs.StringVar(&o.Grow, "grow", o.Grow, "how -bake-morphs hides an unbuilt piece: `mode` collapse (faces to their centroids), scale (pieces from zero) or drop (pieces raised by -drop-height)")
	fs.Float64Var(&o.DropHeight, "drop-height", o.DropHeight, "height in `metres` -grow drop slides pieces in from")
	fs.Float64Var(&o.FPS, "fps", o.FPS, "clip `fps` that converts frames to seconds")
	fs.IntVar(&o.MaxTargets, "max-targets", o.MaxTargets, fmt.Sprintf("most morph `targets` -bake-morphs writes, each a slice of the build order (1-%d)", authorbuild.MaxBuildModTargets))
	fs.StringVar(&out, "o", "", "output `.glb` file (default out/<name>-build.glb)")
	fs.BoolVar(&asJSON, "json", false, "write one JSON document to stdout, also on failure")

	return func(args []string) error {
		if len(args) != 1 {
			return clicore.Usagef("buildmod takes one model or scene file, got %d arguments", len(args))
		}
		if o.Attr == "" && !o.Anim {
			return clicore.Usagef("buildmod needs -attr uv1|alpha, -bake-morphs or both")
		}
		visited := map[string]bool{}
		fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })
		if randomize {
			if visited["order"] && strings.ToLower(strings.TrimSpace(o.Order)) != "random" {
				return clicore.Usagef("-randomize is -order random; it cannot be combined with -order %s", o.Order)
			}
			o.Order = "random"
		}
		if fromStr != "" {
			from, err := clispatial.ParseVec3CSV(fromStr)
			if err != nil {
				return clicore.Usagef("-from: %v", err)
			}
			o.From = &from
		}
		if !o.Anim {
			for _, name := range []string{"grow", "drop-height", "max-targets", "clip"} {
				if visited[name] {
					return clicore.Usagef("-%s needs -bake-morphs", name)
				}
			}
		}

		if err := authorbuild.NormalizeBuildModOptions(&o); err != nil {
			return clicore.Usagef("%v", err)
		}

		inPath := args[0]
		stem := strings.TrimSuffix(filepath.Base(inPath), filepath.Ext(inPath))
		if !clicore.IsMeshModel(inPath) {
			stem = clicore.SceneBase(inPath)
		}
		if out == "" {
			out = filepath.Join("out", stem+"-build.glb")
		}
		if !strings.EqualFold(filepath.Ext(out), ".glb") {
			return clicore.Usagef("-o %q must end with .glb", out)
		}

		doc := BuildModResult{JSONResult: clicore.JSONResult{Version: clicore.JsonVersion, Command: "buildmod"}, Input: inPath}
		fail := func(err error) error {
			doc.Error = err.Error()
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}
		sc, ds, err := climesh.LoadMeshInput(inPath)
		doc.Diagnostics = append(doc.Diagnostics, ds...)
		if err != nil && sc == nil {
			return fail(err)
		}
		if diag.HasErrors(ds) || sc == nil || sc.Built == nil {
			return a.Finish(asJSON, &doc, &doc.JSONResult)
		}

		glb, rep, err := authorbuild.BuildModGLB(sc.Built, o)
		if err != nil {
			return fail(err)
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return fail(err)
		}
		if err := mediaexr.WriteFile(out, glb); err != nil {
			return fail(err)
		}
		doc.File, doc.Bytes, doc.BuildModReport = out, len(glb), &rep
		if !asJSON {
			fmt.Fprintf(a.Stdout, "buildmod: wrote %s (%d bytes, %d faces, %d islands, %d %ss by %s order", out, len(glb), rep.Faces, rep.Islands, rep.Pieces, rep.Per, rep.Order)
			if rep.Reverse {
				fmt.Fprint(a.Stdout, ", reversed")
			}
			fmt.Fprintf(a.Stdout, ", frames %g-%g = %.3f-%.3fs @ %g fps", rep.StartFrame, rep.EndFrame, rep.StartTime, rep.EndTime, rep.FPS)
			if rep.Attr != "" {
				fmt.Fprintf(a.Stdout, ", attr %s", rep.Attr)
			}
			if rep.Anim {
				fmt.Fprintf(a.Stdout, ", clip %q with %d morph targets (%s)", rep.Clip, rep.MorphTargets, rep.Grow)
			}
			fmt.Fprintln(a.Stdout, ")")
		}
		return a.Finish(asJSON, &doc, &doc.JSONResult)
	}
}
